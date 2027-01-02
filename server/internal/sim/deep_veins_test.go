package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

func (d *deepSites) of(ore catalog.ResourceID) (out []*deepSite) {
	for _, s := range d.list {
		if s.vein.ResourceID == ore {
			out = append(out, s)
		}
	}
	return out
}

// everythingSent is all that a pilot's app gets to see, as text.
func everythingSent(t *testing.T, w *World, id string) string {
	t.Helper()
	out := ""
	if err := w.WithSnapshot(id, true, func(s *catalog.SimStateSnapshot) {
		js, _ := json.Marshal(s)
		out = string(js)
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func readings(t *testing.T, w *World, id string) (out []catalog.DeepReading) {
	t.Helper()
	_ = w.WithSnapshot(id, true, func(s *catalog.SimStateSnapshot) { out = slices.Clone(s.Readings) })
	return out
}

func arrive(w *World, ps *PlayerSession, star catalog.StarSystemDef) {
	ps.Player.DockedStationID = nil
	ps.Player.JumpTransit = &catalog.JumpTransitState{FromSystemID: ps.CurrentSystemID, TargetSystemID: star.ID, TargetSystemName: star.Name, Duration: 1, Elapsed: 1}
	w.completeTransitArrivalLocked(ps)
}

// beside is a system near a vein, in the Deep Void, without one of its own.
func beside(t *testing.T, w *World, s *deepSite, within float64) catalog.StarSystemDef {
	t.Helper()
	best, far := catalog.StarSystemDef{}, 0.0
	w.starIndex.Near(s.star.X, s.star.Y, within, func(o catalog.StarSystemDef, ly float64) {
		if ly > far && o.Security == catalog.SecurityDeepVoid && len(w.deepLocked().bySystem[o.ID]) == 0 {
			best, far = o, ly
		}
	})
	if best.ID == "" {
		t.Skip("nothing beside " + s.star.ID)
	}
	return best
}

func TestVeryRareOreIsPlacedWithTheSecret(t *testing.T) {
	w := newContractWorld(t)
	places := func(secret string) string {
		w.SetSurfaceSecret(secret)
		ids := []string{}
		for _, s := range w.deepLocked().list {
			ids = append(ids, fmt.Sprint(s.vein.ID, s.vein.Amount, s.name))
		}
		return strings.Join(ids, " ")
	}
	one, two := places("one"), places("two")
	clear(madeDeep)
	if one == two || places("one") != one {
		t.Error("the places depend on something else than the secret")
	}
}

// Chance alone places the ore, so somebody could get stuck. This tells when a change makes that likely: a Meridian
// should reach what each ward is made of with the ward before it, in almost every galaxy.
func TestVeryRareOreIsInReach(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	w := newContractWorld(t)
	reach := map[int]map[string]bool{3: wardReach(w.starList, w.starIndex, 3), 4: wardReach(w.starList, w.starIndex, 4)}
	stuck := 0
	for i := range 40 {
		d := makeDeep(deepKey{w.worldSeed, fmt.Sprint("secret ", i), int64(i), ""}, w.starList, w.starIndex)
		for ore, hazard := range map[catalog.ResourceID]int{catalog.ResourceVoidglass: 3, catalog.ResourceChronite: 4, catalog.ResourceNeutronium: 4} {
			if !slices.ContainsFunc(d.of(ore), func(s *deepSite) bool { return reach[hazard][s.star.ID] }) {
				stuck++
			}
		}
	}
	if stuck > 1 {
		t.Errorf("an ore is out of reach %d times in 40 galaxies", stuck)
	}
}

// wardReach is where a Meridian with a tier III drive gets to by way of systems within a hazard level.
func wardReach(stars []catalog.StarSystemDef, index universe.StarIndex, hazard int) map[string]bool {
	ly := math.Round(catalog.Modules["drive_t3"].JumpRangeLY*catalog.Hulls[catalog.HullMeridian].JumpRangeMult*10) / 10
	at := slices.IndexFunc(stars, func(s catalog.StarSystemDef) bool { return s.ID == catalog.CoreHomeSystemID })
	seen, queue := map[string]bool{stars[at].ID: true}, []catalog.StarSystemDef{stars[at]}
	for i := 0; i < len(queue); i++ {
		index.Near(queue[i].X, queue[i].Y, ly, func(o catalog.StarSystemDef, _ float64) {
			if o.HazardLevel <= hazard && !seen[o.ID] {
				seen[o.ID] = true
				queue = append(queue, o)
			}
		})
	}
	return seen
}

func TestPingNarrowsDownVeryRareOre(t *testing.T) {
	w := newContractWorld(t)
	w.SetSurfaceSecret("test")
	ps := w.players["worker"]
	s := w.deepLocked().of(catalog.ResourceVoidglass)[0]
	hides := func(when string) {
		t.Helper()
		sent := everythingSent(t, w, "worker")
		for _, x := range []string{s.vein.ID, "-deep-"} {
			if strings.Contains(sent, x) {
				t.Errorf("%s: the app was sent %q", when, x)
			}
		}
	}
	from := beside(t, w, s, 40)
	ps.CurrentSystemID, ps.Charted[from.ID] = from.ID, true

	w.deepPingLocked(ps, from, 100)
	hides("after a ping")
	first := map[string]catalog.DeepReading{}
	for _, r := range readings(t, w, "worker") {
		if r.SystemID != "" || r.Ore != "" || r.RadiusLY == 0 {
			t.Errorf("a plain ping told too much: %+v", r)
		}
		first[r.ID] = r
	}
	r, ok := first[s.name]
	if !ok {
		t.Fatal("no reading of a vein in range")
	}
	if off := math.Hypot(r.X-s.star.X, r.Y-s.star.Y); off > r.RadiusLY {
		t.Errorf("the vein is %.1f LY from the middle of a circle of %.1f", off, r.RadiusLY)
	}
	w.deepPingLocked(ps, from, 100)
	if again := readings(t, w, "worker"); again[slices.IndexFunc(again, func(x catalog.DeepReading) bool { return x.ID == s.name })] != r {
		t.Error("the same ping drew another circle")
	}

	near := beside(t, w, s, 12)
	w.deepPingLocked(ps, near, 100)
	n := ps.DeepNotes[s.vein.ID]
	if n.RadiusLY > r.RadiusLY || math.Hypot(n.X-s.star.X, n.Y-s.star.Y) > n.RadiusLY {
		t.Errorf("a ping from nearer gave %+v after %+v", n, r)
	}

	// Anomaly Mapping halves the circle, and does not name the system.
	delete(ps.DeepNotes, s.vein.ID)
	w.deepPingLocked(ps, from, 100)
	plain := ps.DeepNotes[s.vein.ID]
	ps.UnlockedResearch = append(ps.UnlockedResearch, catalog.ResearchAnomalyMapping)
	w.deepPingLocked(ps, from, 100)
	m := ps.DeepNotes[s.vein.ID]
	if off := math.Hypot(m.X-s.star.X, m.Y-s.star.Y); m.RadiusLY == 0 || m.RadiusLY > plain.RadiusLY*0.7 || off > m.RadiusLY {
		t.Errorf("Anomaly Mapping gave %+v after %+v", m, plain)
	}
	// Nor do the two circles together: with the same draw, the system would lie as far beyond the second as that from the first.
	if grow := m.RadiusLY / plain.RadiusLY; math.Hypot((m.X-grow*plain.X)/(1-grow)-s.star.X, (m.Y-grow*plain.Y)/(1-grow)-s.star.Y) < 0.5 {
		t.Error("two circles give the system away")
	}
	hides("with Anomaly Mapping")

	arrive(w, ps, s.star)
	sent := everythingSent(t, w, "worker")
	if !strings.Contains(sent, s.vein.ID) || ps.DeepNotes[s.vein.ID].Left != s.vein.Amount {
		t.Errorf("arriving does not show the vein: %+v", ps.DeepNotes[s.vein.ID])
	}
}

func TestVeryRareOreIsMinedByHandAndGrowsBack(t *testing.T) {
	w := newContractWorld(t)
	now := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return now }
	s := w.deepLocked().of(catalog.ResourceVoidglass)[0]
	ps := w.players["worker"]
	arrive(w, ps, s.star)
	inst := w.ensureSystem(s.star.ID)
	ps.Player.X, ps.Player.Y, ps.Player.Fuel = s.vein.X, s.vein.Y, 100
	at := func(world *World) int {
		for _, a := range world.ensureSystem(s.star.ID).State.Asteroids {
			if a.ID == s.vein.ID {
				return a.Amount
			}
		}
		return 0
	}
	if at(w) != s.vein.Amount {
		t.Fatalf("%d units, want %d", at(w), s.vein.Amount)
	}
	do(t, w, "worker", fmt.Sprintf(`{"type":"MINE","targetId":%q}`, s.vein.ID))
	stats := w.computeStats(ps)
	stats.CargoCapacity = 1000
	seconds := 0.0
	for ps.Player.Cargo[catalog.ResourceVoidglass] < s.vein.Amount && seconds < 2000 {
		w.execOrderLocked(ps, inst, stats, 0.1)
		ps.Player.AmbushIn, ps.Player.AmbushRisk = 0, 0
		seconds += 0.1
	}
	if want := float64(s.vein.Amount) / stats.MiningYieldPerSec / catalog.Rules.DeepVeins.MineShare; math.Abs(seconds-want) > want*0.2 {
		t.Errorf("the vein took %.0f s, want about %.0f", seconds, want)
	}
	if !slices.Contains(w.saveSoon, ps) {
		t.Error("the hold is not saved with the vein")
	}
	if at(w) != 0 || ps.DeepNotes[s.vein.ID].Left != 0 {
		t.Errorf("%d units left, noted %+v", at(w), ps.DeepNotes[s.vein.ID])
	}

	// It stays empty over a restart, and is full again after a week.
	refill := time.Duration(catalog.Resources[catalog.ResourceVoidglass].RefillHours * float64(time.Hour))
	now = now.Add(refill / 2)
	w.growDeepLocked()
	half := at(w)
	if want := s.vein.Amount / 2; half < want-1 || half > want+1 {
		t.Errorf("%d of %d units after half the time", half, s.vein.Amount)
	}
	w.WaitForSaves()
	other, err := NewWorld(w.worldSeed, 20, w.store)
	if err != nil {
		t.Fatal(err)
	}
	other.now = w.now
	for _, inst := range other.systems {
		inst.deep = nil // the real clock opened it
	}
	if at(other) != half {
		t.Errorf("%d units after a restart, want %d", at(other), half)
	}
	now = now.Add(refill)
	w.growDeepLocked()
	if at(w) != s.vein.Amount || len(w.deepLeft) != 0 {
		t.Errorf("%d of %d units after all the time, %v", at(w), s.vein.Amount, w.deepLeft)
	}
}

func TestNeutroniumMoves(t *testing.T) {
	w := newContractWorld(t)
	now := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return now }
	ps := w.players["worker"]
	s := w.deepLocked().of(movingOre)[0]
	still := w.deepLocked().of(catalog.ResourceVoidglass)[0]
	arrive(w, ps, s.star)
	w.deepLeft[s.vein.ID] = deepLeft{Units: 1, AtMs: now.UnixMilli()}
	has := func() bool {
		return slices.ContainsFunc(w.ensureSystem(s.star.ID).State.Asteroids, func(a catalog.AsteroidNode) bool { return a.ID == s.vein.ID })
	}
	if !has() || len(readings(t, w, "worker")) == 0 {
		t.Fatal("the vein is not there")
	}
	now = now.Add(time.Duration(catalog.Rules.DeepVeins.MoveDays) * 24 * time.Hour)
	w.growDeepLocked()
	if has() || w.deepLocked().byID[s.vein.ID] != nil || len(w.deepLeft) != 0 {
		t.Error("the old vein is still there")
	}
	for _, r := range readings(t, w, "worker") {
		if r.ID == s.name {
			t.Error("the old vein is still on the map")
		}
	}
	if now := w.deepLocked().byID[still.vein.ID]; now == nil || now.vein != still.vein || now.name != still.name {
		t.Error("Voidglass moved or changed too")
	}
}

func TestEveryShipCanLiveEverywhereWithTheBestWard(t *testing.T) {
	for id, hull := range catalog.Hulls {
		shield := "shield_t3"
		if hull.Heavy {
			shield = "shield_h"
		}
		ship := newShip(1, id)
		ship.Core["shield"] = shield
		for ward, want := range map[string]int{"ward_t2": 3 + hull.InnateHazardRating, "ward_t3": catalog.WorstHazard} {
			ship.Bays[0] = ward
			if got := ship.HazardRating(); got != want {
				t.Errorf("%s with %s: hazard rating %d, want %d", id, ward, got, want)
			}
		}
	}
}

func TestWardsOpenTheDeepHazards(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	ps.Player.Ships, ps.Player.ShipID = []catalog.Ship{newShip(1, catalog.HullMeridian)}, 1
	ship := ps.Player.Flown()
	ship.Core["shield"] = "shield_t3"
	hurt := func(hazard int, bays ...string) bool {
		clear(ship.Bays)
		copy(ship.Bays, bays)
		i := slices.IndexFunc(w.starList, func(s catalog.StarSystemDef) bool { return s.HazardLevel == hazard })
		arrive(w, ps, w.starList[i])
		w.ensureSystem(ps.CurrentSystemID).State.Drones = nil
		w.stepPlayerPhysicsLocked(ps, w.ensureSystem(ps.CurrentSystemID), w.computeStats(ps), 0.05)
		return ps.Player.HazardDamageRate > 0
	}
	for _, c := range []struct {
		hazard int
		bays   []string
		hurt   bool
	}{
		{3, nil, false}, {4, nil, true}, {4, []string{"ward_t2"}, false}, {5, []string{"ward_t2"}, true},
		{5, []string{"ward_t2", "ward_t2"}, true}, // only the best one counts
		{5, []string{"ward_t2", "ward_t3"}, false},
	} {
		if got := hurt(c.hazard, c.bays...); got != c.hurt {
			t.Errorf("hazard %d with %v: hurt is %v", c.hazard, c.bays, got)
		}
	}
}

func TestReloadingDoesNotRefillAVein(t *testing.T) {
	w := newContractWorld(t)
	s := w.deepLocked().of(catalog.ResourceVoidglass)[0]
	ps := w.players["worker"]
	arrive(w, ps, s.star)
	w.ensureSystem(s.star.ID)
	w.deepMinedLocked(ps, s.vein.ID, s.vein.MaxAmount)
	w.savePlayerLocked(t.Context(), ps)
	w.WaitForSaves()
	other, err := NewWorld(w.worldSeed, 20, w.store)
	if err != nil {
		t.Fatal(err)
	}
	if other.players["worker"].CurrentSystemID != s.star.ID {
		t.Fatal("the pilot is elsewhere")
	}
	for _, a := range other.ensureSystem(s.star.ID).State.Asteroids {
		if a.ID == s.vein.ID {
			t.Errorf("%d units are back", a.Amount)
		}
	}
}

func TestCommonOreDoesNotSpeedUpAVein(t *testing.T) {
	w := newContractWorld(t)
	s := w.deepLocked().of(catalog.ResourceVoidglass)[0]
	ps := w.players["worker"]
	arrive(w, ps, s.star)
	inst := w.ensureSystem(s.star.ID)
	near := s.vein
	near.ID, near.ResourceID, near.Amount = "near", catalog.ResourceCarbon, 1000
	inst.State.Asteroids = append(inst.State.Asteroids, near)
	ps.Player.X, ps.Player.Y, ps.Player.Fuel = s.vein.X, s.vein.Y, 100
	stats := w.computeStats(ps)
	stats.CargoCapacity = 1000
	ps.Player.Order = catalog.ShipOrder{Type: "MINE", TargetID: "near"}
	for ps.Player.MiningRemainder < 0.9 {
		w.execOrderLocked(ps, inst, stats, 0.05)
	}
	ps.Player.Order.TargetID = s.vein.ID
	w.execOrderLocked(ps, inst, stats, 0.05)
	if ps.Player.MiningRemainder > 0.1 {
		t.Errorf("%.2f of a unit came along", ps.Player.MiningRemainder)
	}
}

func TestPilotNoticesOreThatMovesIn(t *testing.T) {
	w := newContractWorld(t)
	now := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return now }
	month := time.Duration(catalog.Rules.DeepVeins.MoveDays) * 24 * time.Hour
	now = now.Add(month)
	s := w.deepLocked().of(catalog.ResourceNeutronium)[0]
	now = now.Add(-month)
	ps := w.players["worker"]
	arrive(w, ps, s.star)
	ps.Online = true
	if ps.DeepNotes[s.vein.ID].Found {
		t.Fatal("it is here early")
	}
	now = now.Add(month)
	w.growDeepLocked()
	if !ps.DeepNotes[s.vein.ID].Found {
		t.Error("nobody told the pilot")
	}
}
