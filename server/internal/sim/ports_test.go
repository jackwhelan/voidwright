package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// portCity is a City in the home system with a Spaceport of level 1, and a friend beside it.
func portCity(t *testing.T) (w *World, ps, friend *PlayerSession, op *catalog.OutpostState, id string) {
	t.Helper()
	w, ps, op, _ = city(t)
	s := w.surfaceLocked(w.planetLocked(op.PlanetID))
	hex := planet.PortSpot(op, s, w.othersOnLocked(op))
	if hex < 0 {
		t.Fatal("no room for a spaceport")
	}
	for rid, n := range catalog.Ports.Building.Goods {
		ps.addToWarehouse(op.SystemID, rid, n*6)
	}
	before := ps.Player.Credits
	if err := send(w, "p", `{"type":"PLACE_BUILDING","outpostId":%q,"kind":"spaceport","hex":%d}`, op.ID, hex); err != nil {
		t.Fatal(err)
	}
	cost, _ := catalog.BuildingCost(catalog.Ports.Building, 1, op.BuildPercent, ps.effect("buildCost"))
	if op.Port == nil || op.Port.Level != 1 || before-ps.Player.Credits != cost || ps.Warehouses[op.SystemID]["hull_frame"] != 100 {
		t.Fatalf("port %+v for %d cr, %v left", op.Port, before-ps.Player.Credits, ps.Warehouses)
	}
	if _, err := w.RegisterNewPlayer("q", "Friend"); err != nil {
		t.Fatal(err)
	}
	friend = w.players["q"]
	friend.CurrentSystemID = op.SystemID
	return w, ps, friend, op, portID(op)
}

func landAt(t *testing.T, w *World, who, id string) {
	t.Helper()
	ps := w.players[who]
	w.SetPlayerOnline(who, true)
	ps.Player.DockedStationID = nil
	ps.Player.X, ps.Player.Y = 600, 600
	if err := send(w, who, `{"type":"DOCK","targetId":%q}`, id); err != nil {
		t.Fatal(err)
	}
	for range 60 * 20 {
		if landedAt(&ps.Player) == id {
			return
		}
		w.Step(0.05)
	}
	t.Fatalf("%s never landed: %+v", who, ps.Player.Order)
}

func TestSpaceport(t *testing.T) {
	w, ps, friend, op, id := portCity(t)
	s := w.surfaceLocked(w.planetLocked(op.PlanetID))
	if send(w, "p", `{"type":"PLACE_BUILDING","outpostId":%q,"kind":"spaceport","hex":%d}`, op.ID, op.Port.Hex) == nil {
		t.Error("two in one city")
	}
	if spot := planet.ProjectSpot(op, s, nil); spot < 0 {
		t.Error("no room for a grand project beside it")
	}
	for _, h := range append(planet.Neighbors(op.Port.Hex, s.Width, s.Height, true), op.Port.Hex) {
		if send(w, "p", `{"type":"BUILD_ROAD","outpostId":%q,"hex":%d}`, op.ID, h) == nil {
			t.Errorf("a road was built through it at %d", h)
		}
	}

	landAt(t, w, "q", id)
	p := &friend.Player
	x, y, _, _ := w.planetNowLocked(op.SystemID, op.PlanetID)
	if math.Hypot(p.X-x, p.Y-y) > 6 {
		t.Errorf("landed at %v, %v, and the planet is at %v, %v", p.X, p.Y, x, y)
	}
	for range 20 * 60 {
		w.Step(0.05)
	}
	if x, y, _, _ = w.planetNowLocked(op.SystemID, op.PlanetID); math.Hypot(p.X-x, p.Y-y) > 6 {
		t.Error("the ship did not stay with the planet")
	}
	if !w.hasDockedMarket(friend, w.ensureSystem(op.SystemID)) || w.hasDockedShipyard(friend, w.ensureSystem(op.SystemID)) {
		t.Error("it must have a market and no shipyard")
	}
	p.Cargo = map[catalog.ResourceID]int{ferrite: 10}
	do(t, w, "q", `{"type":"SELL_CARGO","resourceId":"ferrite","units":5}`)
	refuse(t, w, "q", `{"type":"MOVE_AT_PORT","resourceId":"ferrite","toCity":true}`)
	refuse(t, w, "q", `{"type":"SET_MARKET_TAX","structureId":"`+id+`","percent":3}`)

	// Everyone sees it among the stations, and nobody as one of their own.
	var seen *catalog.SharedModularStructure
	if err := w.WithSnapshot("q", false, func(snap *catalog.SimStateSnapshot) {
		for i, st := range snap.Multiplayer.SharedStructures {
			if st.ID == id {
				seen = &snap.Multiplayer.SharedStructures[i]
			}
		}
	}); err != nil || seen == nil || seen.PlanetID != op.PlanetID || seen.Level != 1 {
		t.Fatalf("%v: seen as %+v", err, seen)
	}
	if n := len(w.ownSnapshotLocked(ps).Structures); n != 0 {
		t.Errorf("%d stations of their own", n)
	}
	if w.holdingLocked(ps, id) != nil {
		t.Error("it can be raided by itself")
	}

	// Its owner can close it. Who is there may stay, and nobody else can come.
	do(t, w, "p", `{"type":"SET_MARKET_TAX","structureId":"`+id+`","percent":3}`)
	do(t, w, "p", `{"type":"SET_RELAY_ACCESS","structureId":"`+id+`","accessMode":"PRIVATE","tollCredits":0}`)
	if w.marketTaxLocked(friend, 100) != 3 || op.Port.Access != catalog.AccessPrivate || landedAt(p) != id {
		t.Errorf("port %+v", op.Port)
	}
	do(t, w, "q", `{"type":"UNDOCK"}`)
	if _, _, r, _ := w.planetNowLocked(op.SystemID, op.PlanetID); p.DockedStationID != nil || math.Hypot(p.X-x, p.Y-y) < r+100 {
		t.Error("did not take off beside the planet")
	}
	do(t, w, "q", `{"type":"DOCK","targetId":"`+id+`"}`)
	w.Step(0.05)
	if p.Order.Type != "IDLE" {
		t.Error("a stranger may land at a closed port")
	}

	// Or open it to friends.
	do(t, w, "p", `{"type":"SET_RELAY_ACCESS","structureId":"`+id+`","accessMode":"FRIENDS","tollCredits":0}`)
	if w.hasPortLocked(friend, op.SystemID) {
		t.Error("a stranger has a port that is for friends")
	}
	ps.Friends, friend.Friends = []string{friend.ID}, []string{ps.ID}
	landAt(t, w, "q", id)
	do(t, w, "q", `{"type":"UNDOCK"}`)

	// Its owner moves goods both ways, then raises it and takes it down.
	landAt(t, w, "p", id)
	op.Storage = map[catalog.ResourceID]int{ferrite: 30}
	do(t, w, "p", `{"type":"MOVE_AT_PORT","resourceId":"ferrite","units":20}`)
	do(t, w, "p", `{"type":"MOVE_AT_PORT","resourceId":"ferrite","units":5,"toCity":true}`)
	if op.Storage[ferrite] != 15 || ps.Warehouses[op.SystemID][ferrite] != 15 {
		t.Errorf("%v in the city, %v in the warehouse", op.Storage, ps.Warehouses[op.SystemID])
	}
	if err := send(w, "p", `{"type":"UPGRADE_BUILDING","outpostId":%q,"hex":%d}`, op.ID, op.Port.Hex); err != nil || op.Port.Level != 2 || op.Port.Access != catalog.AccessFriends || op.Port.Tax != 3 {
		t.Fatalf("%v: %+v", err, op.Port)
	}
	if err := send(w, "p", `{"type":"REMOVE_BUILDING","outpostId":%q,"hex":%d}`, op.ID, op.Port.Hex); err != nil || op.Port != nil {
		t.Fatalf("%v: %+v", err, op.Port)
	}
	w.Step(0.05)
	if ps.Player.DockedStationID != nil {
		t.Error("still landed at a port that is gone")
	}
}

func TestVisitorsNeedACityInOrder(t *testing.T) {
	w, _, _, op, _ := portCity(t)
	p := w.planetLocked(op.PlanetID).profile
	if planet.Visitors(op) != 1 {
		t.Fatal("no visitors")
	}
	with := planet.Wages(op, p)
	for id := range op.Supplied {
		delete(op.Supplied, id)
		break
	}
	if planet.Visitors(op) != 0 || planet.Wages(op, p) >= with {
		t.Error("they come without supplies")
	}
	for _, n := range planet.Needs(op) {
		op.Supplied[n.ID] = 1
	}
	op.Neglect = 51
	if planet.Visitors(op) != 0 {
		t.Error("they come to a run-down city")
	}
}

func TestSnareKeepsFromLanding(t *testing.T) {
	w, _, friend, op, id := portCity(t)
	friend.Player.X, friend.Player.Y, _, _ = w.planetNowLocked(op.SystemID, op.PlanetID)
	friend.Player.Order = catalog.ShipOrder{Type: "DOCK", TargetID: id}
	w.landLocked(friend, true, 0.05, w.computeStats(friend))
	if friend.Player.DockedStationID != nil {
		t.Error("landed while held")
	}
}

func TestPassengers(t *testing.T) {
	w, ps, _, op, id := portCity(t)
	w.PlaceNPCs()
	op = &ps.Outposts[0]
	for _, s := range w.starList {
		ps.Charted[s.ID] = true
	}
	landAt(t, w, "p", id)
	var trips []catalog.HaulJob
	for _, j := range w.haulOffersLocked(ps) {
		if isPassengers(&j) {
			trips = append(trips, j)
		}
	}
	if len(trips) != catalog.Ports.Passengers.Jobs {
		t.Fatalf("%d groups wait", len(trips))
	}
	hold := w.computeStats(ps).CargoCapacity
	j := trips[0]
	take := func(j catalog.HaulJob) error { return send(w, "p", `{"type":"TAKE_HAUL","jobId":%q}`, j.ID) }
	room := float64(j.Quantity) * catalog.Ports.Passengers.Volume
	if room > hold {
		t.Fatalf("%d people do not fit in %v m³", j.Quantity, hold)
	}
	ps.Player.Cargo = map[catalog.ResourceID]int{ferrite: int((hold - room + 2) / catalog.Resources[ferrite].VolumePerUnit)}
	if take(j) == nil {
		t.Error("they came aboard a full ship")
	}
	ps.Player.Cargo = map[catalog.ResourceID]int{}
	if err := take(j); err != nil {
		t.Fatal(err)
	}
	if got := w.computeStats(ps).CargoCapacity; got != hold-room {
		t.Errorf("hold of %v, want %v", got, hold-room)
	}
	// They can't be squeezed into a smaller ship.
	small := *ps.Player.Flown()
	small.ID = 99
	ps.Player.Ships = append(ps.Player.Ships, small)
	n := ps.Haul.Taken[0].Quantity
	ps.Haul.Taken[0].Quantity = int(hold/catalog.Ports.Passengers.Volume) + 1 // as if this were a larger one
	flying := ps.Player.ShipID
	if err := send(w, "p", `{"type":"BOARD_SHIP","shipId":99}`); err == nil || ps.Player.ShipID != flying {
		t.Error("passengers moved into a ship that is too small for them")
	}
	ps.Haul.Taken[0].Quantity = n
	// Changing their mind at once is fine, but the group of the day is gone.
	do(t, w, "p", `{"type":"DROP_HAUL","jobId":"`+j.ID+`"}`)
	if len(ps.Haul.Taken) != 0 || ps.Haul.Record.Missed != 0 || take(j) == nil {
		t.Errorf("%+v", ps.Haul)
	}
	// Bring the next to a port of the game.
	j = trips[1]
	if float64(j.Quantity)*catalog.Ports.Passengers.Volume > hold {
		j = trips[2]
	}
	if err := take(j); err != nil {
		t.Fatal(err)
	}
	to := ps.Haul.Taken[0].ToStationID
	before := ps.Player.Credits
	ps.CurrentSystemID = j.ToSystemID
	landAt(t, w, "p", to)
	if got := ps.Player.Credits - before; got != j.RewardCredits || ps.Haul.Record.Done != 1 || len(ps.Haul.Taken) != 0 || w.computeStats(ps).CargoCapacity != hold {
		t.Errorf("paid %d of %d, %+v", got, j.RewardCredits, ps.Haul)
	}
	// Settlers stay in a colony of whoever brings them.
	op.Population -= 100
	people := op.Population
	ps.Haul.Taken = []catalog.HaulJob{{ID: "s", Group: "Settlers", Settle: true, Quantity: 10, Loaded: 10, ToStationID: id, ToSystemID: op.SystemID, FromSystemID: j.ToSystemID, RewardCredits: 5, DueAtMs: math.MaxInt64}}
	ps.CurrentSystemID = op.SystemID
	landAt(t, w, "p", id)
	if op.Population < people+10 || op.Population > people+15 {
		t.Errorf("%v people, were %v", op.Population, people)
	}
	// A lost ship loses them, but nobody dies.
	ps.Haul.Taken = []catalog.HaulJob{{ID: "s", Group: "Settlers", Quantity: 10, Loaded: 10, ToStationID: id, ToSystemID: op.SystemID, RewardCredits: 5, DueAtMs: math.MaxInt64}}
	ps.CurrentSystemID = frontierSys
	ps.Player.DockedStationID = nil
	w.destroyPlayerShipLocked(ps, "test")
	if len(ps.Haul.Taken) != 0 || ps.Haul.Record.Missed != 1 {
		t.Errorf("%+v", ps.Haul)
	}
}

func TestNPCTownsHaveSpaceports(t *testing.T) {
	w, err := NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.PlaceNPCs()
	towns, ports := 0, 0
	for _, op := range npcTowns(w) {
		if op.Stage < catalog.Ports.Stage {
			if op.Port != nil {
				t.Errorf("a %s has one", catalog.Town.Stages[op.Stage].Name)
			}
			continue
		}
		towns++
		if op.Port != nil {
			ports++
			if why := planet.TryTown(&op, w.surfaceLocked(w.planetLocked(op.PlanetID))); why != "" {
				t.Errorf("%s: %s", op.PlanetID, why)
			}
			if st := w.portLocked(portID(&op)); st == nil || st.AccessMode != catalog.AccessPublic || !w.hasPublicDockLocked(op.SystemID) {
				t.Errorf("%s: %+v", op.PlanetID, st)
			}
		}
	}
	t.Logf("%d of %d towns", ports, towns)
	if towns == 0 || ports < towns*95/100 {
		t.Errorf("%d of %d towns have one", ports, towns)
	}
}

func TestPortStaysAfterARevolt(t *testing.T) {
	w, ps, friend, op, id := portCity(t)
	op.Port = &catalog.Port{Hex: op.Port.Hex, Level: 1, Access: catalog.AccessPrivate, Tax: 5}
	landAt(t, w, "p", id)
	hex := op.Port.Hex
	l := w.releaseAsLocked(ps, 0, "p", false, 0.5)
	st := w.portLocked(id)
	if st == nil || st.OwnerID != catalog.NPCs.Settlers.ID || st.AccessMode != catalog.AccessPublic || st.MarketTaxPercent != 0 || !strings.HasPrefix(st.Name, l.Name) {
		t.Fatalf("after the revolt: %+v", st)
	}
	if town := w.towns[l.Colony.ID]; town.op.Port.Hex != hex {
		t.Error("it moved")
	}
	w.Step(0.05)
	if landedAt(&ps.Player) != id {
		t.Error("its former owner was thrown out")
	}
	landAt(t, w, "q", id)
	w.closeTownLocked(w.towns[l.Colony.ID])
	w.Step(0.05)
	if friend.Player.DockedStationID != nil || w.portLocked(id) != nil {
		t.Error("open in an empty colony")
	}
}

// A pilot who is landed at a port of the game is still there when the world is opened again.
func TestPortIsSaved(t *testing.T) {
	_, _, _, op, _ := portCity(t)
	js, err := json.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	var back catalog.OutpostState
	if err := json.Unmarshal(js, &back); err != nil || *back.Port != *op.Port {
		t.Errorf("%v: %+v", err, back.Port)
	}
}

// Who lands in a city sees it, without having scanned the planet, but not what lies in the ground.
func TestLandingShowsTheCity(t *testing.T) {
	w, _, friend, op, id := portCity(t)
	// Their game opens the planet on the way down, before they know anything of it.
	var shown *catalog.SurfaceChange
	w.broadcastFn = func(ev BroadcastEvent) {
		if c, ok := ev.Payload.(*catalog.SurfaceChange); ok && ev.Recipients["q"] {
			shown = c
		}
	}
	do(t, w, "q", fmt.Sprintf(`{"type":"VIEW_PLANET","planetId":%q}`, op.PlanetID))
	landAt(t, w, "q", id)
	if shown == nil || len(shown.Hexes) == 0 || shown.Settlements[0].Port == nil {
		t.Errorf("the open planet stays dark: %+v", shown)
	}
	g := w.groundLocked(friend, op.PlanetID, false)
	if g == nil {
		t.Fatal("knows nothing of the planet")
	}
	v := planet.View(g, false, false, []catalog.SurfaceSettlement{{Hex: *op.Hex, Buildings: op.Buildings, Port: &catalog.PortView{Hex: op.Port.Hex, Level: 1}}})
	if len(v.Settlements[0].Buildings) == 0 || v.Settlements[0].Port == nil || v.Tiles[op.Port.Hex] == '?' {
		t.Errorf("the city is hidden: %+v", v.Settlements[0])
	}
	if f, ok := v.Features[op.Port.Hex]; ok && f.Deposit != nil {
		t.Error("sees what lies in the ground")
	}
}
