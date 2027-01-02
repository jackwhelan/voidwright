package sim

import (
	"maps"
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

func TestMonumentsAreWorthTheSame(t *testing.T) {
	for _, m := range catalog.Monuments.Monuments {
		worth := 0
		for id, n := range m.Goods {
			worth += n * int(catalog.Resources[id].BasePrice)
		}
		if math.Abs(float64(worth)-50000) > 1000 {
			t.Errorf("%s takes goods worth %d", m.ID, worth)
		}
	}
}

func TestMonumentInSpace(t *testing.T) {
	w, ps := holder(t, 0, 0)
	here, def := ps.CurrentSystemID, catalog.MonumentsByID["halo"]
	ps.Player.Cargo, ps.Player.Credits = map[catalog.ResourceID]int{}, 150000
	const build = `{"type":"BUILD_MONUMENT","kind":"halo"}`
	if send(w, "p", build) == nil || ps.Player.Credits != 150000 {
		t.Fatal("built without goods")
	}
	for id, n := range def.Goods { // some in the hold and the rest in the warehouse
		ps.Player.Cargo[id] = 10
		ps.addToWarehouse(here, id, n-10)
	}
	if err := send(w, "p", build); err != nil {
		t.Fatal(err)
	}
	if ps.Player.Credits != 50000 || len(ps.Player.Cargo) != 0 {
		t.Errorf("%d cr and %v left", ps.Player.Credits, ps.Player.Cargo)
	}
	m := ps.Monuments[0]
	for _, s := range w.ensureSystem(here).State.Stations {
		if math.Hypot(s.X-m.X, s.Y-m.Y) < monumentGap {
			t.Error("it stands on a station")
		}
	}
	if seen := w.ownSnapshotLocked(ps).Monuments; len(seen) != 1 || seen[0].By != ps.Callsign || seen[0].X != m.X {
		t.Errorf("the map shows %+v", seen)
	}
	if send(w, "p", build) == nil {
		t.Error("a second one in the system")
	}
	if w.landStatuesLocked(ps); len(ps.Monuments) != 1 {
		t.Error("a ring was taken out of space")
	}

	clear(ps.Warehouses)
	if err := send(w, "p", `{"type":"REMOVE_MONUMENT"}`); err != nil {
		t.Fatal(err)
	}
	if ps.Player.Credits != 100000 || ps.Warehouses[here]["circuitry"] != 50 || len(ps.Monuments) != 0 || len(w.monumentsLocked()) != 0 {
		t.Errorf("taking it down left %d cr, %v", ps.Player.Credits, ps.Warehouses[here])
	}
	if send(w, "p", `{"type":"REMOVE_MONUMENT"}`) == nil {
		t.Error("taken down twice")
	}

	// Others can fill the space of a system, but not that of colonies. No two stand on each other.
	other := &PlayerSession{ID: "q", CurrentSystemID: here}
	w.players["q"] = other
	for range catalog.Monuments.Spots {
		w.placeMonumentLocked(other, "beacon")
	}
	for i, a := range other.Monuments {
		for _, b := range other.Monuments[:i] {
			if math.Hypot(a.X-b.X, a.Y-b.Y) < monumentGap {
				t.Error("two stand on each other")
			}
		}
	}
	ps.Player.Credits = 1e6
	fillStoreLocked(ps)
	if send(w, "p", build) == nil {
		t.Error("built in a full system")
	}
}

// A statue that floats in space from before is taken down when the server starts, for all it cost.
func TestStatuesComeDownFromSpace(t *testing.T) {
	w, ps := holder(t, 0, 0)
	here, was := ps.CurrentSystemID, ps.Player.Credits
	fillStoreLocked(ps)
	if send(w, "p", `{"type":"BUILD_MONUMENT","kind":"colossus"}`) == nil {
		t.Error("a statue was built in space")
	}
	clear(ps.Warehouses)
	ps.Monuments = []catalog.SpaceMonument{{Kind: "colossus", SystemID: here}, {Kind: "beacon", SystemID: here}}
	ps.Player.Credits = was
	w.landStatuesLocked(ps)
	w.landStatuesLocked(ps)
	if len(ps.Monuments) != 1 || ps.Player.Credits != was+catalog.Monuments.Credits || !maps.Equal(ps.Warehouses[here], catalog.MonumentsByID["colossus"].Goods) || len(ps.Notices) != 1 {
		t.Errorf("left %+v, %d cr, %v, %d notices", ps.Monuments, ps.Player.Credits-was, ps.Warehouses[here], len(ps.Notices))
	}
}

func TestMonumentInColony(t *testing.T) {
	w, ps, op, _ := city(t)
	fillStoreLocked(ps)
	places := len(op.Buildings)
	spot := monumentSpot(w, op)
	if spot < 0 {
		t.Fatal("no room for a monument")
	}
	const build = `{"type":"BUILD_MONUMENT","kind":"colossus","outpostId":%q,"hex":%d}`
	if send(w, "p", build, op.ID, *op.Hex) == nil {
		t.Error("built on the Hub")
	}
	if err := send(w, "p", build, op.ID, spot); err != nil {
		t.Fatal(err)
	}
	if send(w, "p", `{"type":"BUILD_ROAD","outpostId":%q,"hex":%d}`, op.ID, spot) == nil {
		t.Error("a road was built through it")
	}
	if len(op.Buildings) != places || send(w, "p", `{"type":"BUILD_MONUMENT","kind":"halo"}`) == nil {
		t.Error("it took a place, or a second one was built in space")
	}
	if m := w.monumentsLocked(); len(m) != 1 || m[0].PlanetID != op.PlanetID || m[0].By != ps.Callsign {
		t.Errorf("the map shows %+v", m)
	}
	// The tool shows every kind where it fits, and comes round to the first.
	for _, def := range append(catalog.Monuments.Monuments[2:], catalog.Monuments.Monuments[:2]...) {
		if err := w.UseTestTool("p", ToolMonument); err != nil {
			t.Fatal(err)
		}
		space, city := monumentHere(ps, ps.CurrentSystemID)
		if def.Space && (space == nil || space.Kind != def.ID || op.Monument != nil) || !def.Space && (city != op || city.Monument.Kind != def.ID || len(ps.Monuments) != 0) {
			t.Errorf("the tool left %+v and %+v, want %s", space, op.Monument, def.ID)
		}
	}

	// A colony that is won back may bring a second one. Each is taken down by itself.
	w.placeMonumentLocked(ps, "beacon")
	if err := send(w, "p", `{"type":"REMOVE_MONUMENT","outpostId":%q}`, op.ID); err != nil || op.Monument != nil || len(ps.Monuments) != 1 {
		t.Errorf("taking down the colony's: %v, %+v", err, op.Monument)
	}
	ps.Monuments, op.Monument = nil, &catalog.Monument{Kind: "halo", Hex: spot}

	// It stays when its owner loses the colony, without their name on the map.
	l := w.releaseAsLocked(ps, 0, ps.ID, false, 0)
	w.simTime += monumentListSecs
	if l == nil || l.Colony.Monument == nil || len(w.monumentsLocked()) != 0 {
		t.Errorf("a lost colony has %+v", l)
	}
}

// monumentSpot is the place for a monument nearest to a colony's Hub, or -1.
func monumentSpot(w *World, op *catalog.OutpostState) int {
	ground := w.surfaceLocked(w.planetLocked(op.PlanetID))
	spot, far := -1, 0
	for h := range ground.Terrain {
		if d := planet.Distance(*op.Hex, h, ground.Width, true); (spot < 0 || d < far) && planet.CheckMonument(op, ground, w.othersOnLocked(op), h) == "" {
			spot, far = h, d
		}
	}
	return spot
}
