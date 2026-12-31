package sim

import (
	"math"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

const partID catalog.ResourceID = "maintenance_parts"

// The table in docs/plans/maintenance.md: when a colony left in perfect order starts to decline, and when it would be lost.
func TestHowLongColoniesLast(t *testing.T) {
	for _, c := range []struct {
		governor      string
		parts         int
		decline, lost float64
	}{
		{"", 0, 0, 50}, {"", 1000, 14, 64}, {"tycoon", 1000, 3, 23}, {"steward", 1000, 30, 80}, {"caretaker", 1000, 45, 95},
	} {
		for _, step := range []float64{60, 3600, 6 * 3600} {
			w, ps, op, _ := town(t)
			ps.Online, op.Stocked, op.Storage = false, true, map[catalog.ResourceID]int{partID: c.parts}
			if c.governor != "" {
				op.Governor = &catalog.Governor{Type: c.governor, Name: "A"}
			}
			decline, lost := -1.0, -1.0
			for sec := 0.0; sec < 100*testDay && lost < 0; sec += step {
				ps.OfflineSec += step
				w.stepGovernorsLocked(ps, step)
				w.stepCareLocked(ps, step)
				if len(ps.Outposts) == 0 {
					lost = math.Round(sec / testDay)
				} else if decline < 0 && op.Neglect > 0 {
					decline = math.Round(sec / testDay)
				}
			}
			if decline != c.decline || lost != c.lost {
				t.Errorf("%q with %d parts in steps of %.0f s: declines on day %.0f and is lost on day %.0f, want %.0f and %.0f", c.governor, c.parts, step, decline, lost, c.decline, c.lost)
			}
		}
	}
}

func TestMaintenanceParts(t *testing.T) {
	w, ps, op, _ := town(t)
	ps.Online = true
	op.Storage, op.Works.Levels = nil, 79 // two parts a day
	w.stepCareLocked(ps, 1)
	if n := op.Storage[partID]; n != 59 || op.PartLeft <= 0 { // 30 days, less the one in use
		t.Fatalf("starts with %d parts", n)
	}

	// They come out of its store, then out of the warehouse there.
	op.Storage[partID] = 1
	ps.Warehouses[op.SystemID] = map[catalog.ResourceID]int{partID: 4}
	op.PartLeft = 0
	for range 24 * 2 {
		w.stepCareLocked(ps, 3600)
	}
	if left := float64(op.Storage[partID]+ps.Warehouses[op.SystemID][partID]) + op.PartLeft; math.Abs(left-1) > 0.05 || op.Neglect != 0 {
		t.Fatalf("%.2f parts left after two days, neglect %.1f", left, op.Neglect)
	}
	delete(ps.Warehouses, op.SystemID)
	op.PartLeft = 0
	for range 24 * 20 {
		w.stepCareLocked(ps, 3600)
	}
	if stage := planet.Care(op); !op.NoParts || op.NoLeader || stage.Name != "Worn" || planet.WorkMult(op) != 0.9 {
		t.Fatalf("condition %.1f, %s, no parts %v", planet.Condition(op), stage.Name, op.NoParts)
	}
	told := 0
	for _, e := range ps.Events {
		if strings.Contains(e.Message, "run out of Maintenance Parts, and") {
			told++
		}
	}
	if told != 1 {
		t.Errorf("told %d times that parts ran out", told)
	}

	for range 24*17 + 12 {
		w.stepCareLocked(ps, 3600)
	}
	op.Neglect = math.Round(op.Neglect)
	if planet.Condition(op) != 25 || !planet.Care(op).Stuck {
		t.Fatalf("condition %.1f", planet.Condition(op))
	}

	// Repairs take what there is: a day's parts for each 10 points.
	repair := func() *CmdError {
		return w.Dispatch("p", []byte(`{"type":"REPAIR_COLONY","outpostId":"outpost-1"}`))
	}
	if repair() == nil {
		t.Fatal("repaired without parts")
	}
	ps.Player.Cargo[partID] = 5
	if err := repair(); err != nil || planet.Condition(op) != 50 || ps.Player.Cargo[partID] != 0 {
		t.Fatal(err, planet.Condition(op), ps.Player.Cargo)
	}
	op.Storage[partID] = 40
	if err := repair(); err != nil || op.Neglect != 0 || op.Storage[partID] != 30 {
		t.Fatal(err, op.Neglect, op.Storage)
	}
	if repair() == nil || op.Storage[partID] != 30 {
		t.Fatal("repaired a colony in good order")
	}

	// It recovers by itself, too, and collecting ore leaves the parts there.
	op.Neglect = 50
	for range 24 * 3 {
		w.stepCareLocked(ps, 3600)
	}
	if math.Abs(op.Neglect-20) > 0.1 {
		t.Fatalf("neglect %.1f after three good days", op.Neglect)
	}
	n := op.Storage[partID]
	if err := w.Dispatch("p", []byte(`{"type":"COLLECT_OUTPOST","outpostId":"outpost-1"}`)); err != nil || op.Storage[partID] != n || n == 0 {
		t.Fatal(err, op.Storage)
	}
}

// A governor has parts sent while the owner is away. Nobody else does.
func TestPartsWhileAway(t *testing.T) {
	for _, governor := range []string{"", "steward"} {
		w, ps, op, _ := town(t)
		ps.Online, ps.OfflineSec, op.Works.Levels = false, 9*3600, 39
		op.Stocked, op.Storage = true, map[catalog.ResourceID]int{}
		op.Delivery = &catalog.DeliveryPlan{Buy: true}
		if governor != "" {
			op.Governor = &catalog.Governor{Type: governor, Name: "A"}
		}
		credits := ps.Player.Credits
		for range 24 * 10 {
			w.stepCareLocked(ps, 3600)
		}
		if bought := credits > ps.Player.Credits; bought != (governor != "") || op.NoParts == bought {
			t.Errorf("governor %q: bought %v, no parts %v", governor, bought, op.NoParts)
		}
	}
}

// Real days count in solo too, though its production stops after 8 hours.
func TestSoloNeglect(t *testing.T) {
	w, ps, op, _ := town(t)
	w.solo = true
	op.Stocked, op.Storage = true, map[catalog.ResourceID]int{partID: 1000}
	ps.Online = false
	w.catchUpSoloLocked(ps, 24*testDay)
	if c := planet.Condition(op); math.Abs(c-80) > 0.2 || !op.NoLeader {
		t.Errorf("condition %.1f after 24 days", c)
	}
	ps.Online, ps.OfflineSec = true, 0
	if w.stepCareLocked(ps, 3600); op.NoLeader {
		t.Error("the owner is back, but nobody is in charge")
	}
	op.Neglect, ps.Online = 0, false
	w.catchUpSoloLocked(ps, 13*testDay)
	if op.Neglect > 0 {
		t.Errorf("neglect %.1f after 13 days", op.Neglect)
	}
	w.catchUpSoloLocked(ps, 1e12) // a wrong clock
}

// What a long absence must not do: save the player at every step, or count a shared warehouse twice.
func TestNeglectedForGood(t *testing.T) {
	w, ps, op, _ := town(t)
	ps.Online, ps.OfflineSec, op.Stocked, op.Storage = false, 100*testDay, true, nil
	op.Neglect, op.NoParts, op.NoLeader = 75, true, true
	ps.Dirty = false
	for range 100 {
		w.stepCareLocked(ps, 1)
	}
	if ps.Dirty {
		t.Error("a colony at its worst is saved again and again")
	}

	ps.Outposts = append(ps.Outposts, *op)
	ps.Outposts[1].ID, ps.Outposts[1].Storage = "outpost-2", nil
	if one, both := planet.PartsPerDay(&ps.Outposts[0]), partsUsedIn(ps, ps.Outposts[0].SystemID); both != 2*one {
		t.Errorf("two colonies use %.3f, one %.3f", both, one)
	}
}

// Others see roughly how a colony is doing, and are told when that changes.
func TestLookOfAColony(t *testing.T) {
	w, ps, op, _ := town(t)
	op.Population, op.Morale, op.Neglect, op.Supplied, op.Short = 40, 70, 0, nil, nil
	look := func(want int, when string) {
		t.Helper()
		if got := planet.Look(op); got != want {
			t.Errorf("%s: look %d, want %d", when, got, want)
		}
	}
	look(0, "a young camp that needs nothing yet")
	op.Morale = 49
	look(1, "unhappy")
	op.Morale, op.Population = 70, 90
	op.Short = map[catalog.ResourceID]float64{"life_support": 2}
	look(1, "short of a supply")
	op.Supplied = map[catalog.ResourceID]float64{"life_support": 5}
	look(0, "supplied again")
	for neglect, want := range map[float64]int{25: 0, 26: 1, 51: 2, 76: 3, 100: 3} {
		op.Neglect = neglect
		look(want, "neglected")
	}

	op.Neglect = 0
	sent := 0
	w.broadcastFn = func(ev BroadcastEvent) {
		if strings.HasPrefix(ev.Type, "surface") {
			sent++
		}
	}
	ps.Online, ps.ViewedPlanet, ps.sentSurface = true, op.PlanetID, nil
	w.sendSurfaceLocked(ps)
	w.showLooksLocked(ps)
	op.Neglect = 60
	w.showLooksLocked(ps)
	w.showLooksLocked(ps)
	if s := ps.sentSurface.Settlements; sent != 2 || len(s) != 1 || s[0].Look != 2 {
		t.Errorf("sent %d times, and shows %+v", sent, s)
	}
	info := w.planetInfoLocked(w.newDefaultSession("q", "q"), w.ensureSystem(op.SystemID))
	if towns := info[op.PlanetID].Towns; len(towns) != 1 || towns[0].Look != 2 {
		t.Errorf("another pilot sees %+v from orbit", towns)
	}
}
