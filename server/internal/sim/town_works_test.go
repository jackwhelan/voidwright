package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// A colony asks for two goods a week. They pay more than their value within the limit of the day, and a
// colony that gets everything is closer to its next stage.
func TestTownWorks(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	w, err := NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.PlaceNPCs()
	now := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return now }
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	var op *catalog.OutpostState
	for _, o := range npcTowns(w) {
		if o.Stage == 1 && (op == nil || o.ID < op.ID) {
			op = w.colonyThereLocked(o.SystemID)
		}
	}
	ps.CurrentSystemID = op.SystemID
	first := w.worksLocked(op)
	if len(first.left) != 2 || first.daysLeft < 1 || first.daysLeft > 7 {
		t.Fatalf("it asks for %+v", first)
	}
	give := func(rid catalog.ResourceID, units int) *CmdError {
		return w.Dispatch("p", []byte(fmt.Sprintf(`{"type":"SELL_TO_COLONY","planetId":%q,"hex":%d,"resourceId":%q,"units":%d}`, op.PlanetID, *op.Hex, rid, units)))
	}
	ids := slices.Sorted(maps.Keys(first.left))
	if give(ids[0], 1) == nil || give("relic", 1) == nil || len(w.towns) != 0 {
		t.Error("took what is not there")
	}
	for _, rid := range ids {
		need := first.left[rid]
		ps.Player.Cargo = map[catalog.ResourceID]int{rid: need + 5}
		before, paid := ps.Player.Credits, w.paidTodayLocked(ps)
		if err := give(rid, 0); err != nil {
			t.Fatal(err)
		}
		want := int64(math.Floor(float64(need) * float64(catalog.Resources[rid].BasePrice) * catalog.NPCs.Works.Pays))
		if got := ps.Player.Credits - before; got != want || ps.Player.Cargo[rid] != 5 || w.paidTodayLocked(ps) != paid+float64(want) {
			t.Errorf("%d %s paid %d, not %d, and left %d", need, rid, got, want, ps.Player.Cargo[rid])
		}
		if give(rid, 0) == nil {
			t.Error("took more than it asked for")
		}
	}
	town := w.towns[op.ID]
	if town.Supplied != catalog.NPCs.Works.Supplied || town.Given["p"] <= 0 {
		t.Errorf("it counts as %v days, and %v", town.Supplied, town.Given)
	}
	for _, s := range w.settledLocked() {
		if s.SystemID == op.SystemID && len(s.Wants) != 0 {
			t.Errorf("the map still says %v", s.Wants)
		}
	}
	// It is saved, and the next week brings something new.
	js, _ := json.Marshal(town)
	var saved npcTown
	if json.Unmarshal(js, &saved) != nil || saved.Works.Week != first.week || len(saved.Works.Given) != 2 {
		t.Errorf("saved as %s", js)
	}
	now = now.Add(7 * 24 * time.Hour)
	if next := w.worksLocked(op); len(next.left) != 2 || next.week != first.week+1 {
		t.Errorf("a week later it asks for %+v", next)
	}
	// Nobody earns more than the limit of the day.
	rid := slices.Sorted(maps.Keys(w.worksLocked(op).left))[0]
	ps.NPCTrade = npcTrade{Day: now.UnixMilli() / dayMs, Paid: catalog.NPCs.Trade.CreditsPerDay - 1}
	ps.Player.Cargo = map[catalog.ResourceID]int{rid: 5}
	if give(rid, 0) == nil {
		t.Error("paid past the limit of the day")
	}
}

func TestSettledList(t *testing.T) {
	w, _ := NewWorld(42077, 20, nil)
	w.PlaceNPCs()
	list := w.settledLocked()
	if len(list) < 50 {
		t.Fatalf("%d colonies", len(list))
	}
	for _, s := range list {
		if s.Name == "" || w.stars[s.SystemID].ID == "" || s.Stage < 0 || s.Stage >= len(catalog.Town.Stages) || len(s.Wants) != 2 {
			t.Errorf("bad colony %+v", s)
		}
	}
}

// Extras help while there are some, and nothing happens when they run out.
func TestComforts(t *testing.T) {
	w, ps, op, _ := town(t)
	op.Stage, op.Population, op.NextEventSec = 3, 3000, 1e9
	for _, n := range planet.Needs(op) {
		op.Storage[n.ID] = 1000
	}
	p := w.planetLocked(op.PlanetID).profile
	hour := func() {
		for range 60 {
			w.stepPilotMacroLocked(ps, 60, 0, 0)
			op.Population, op.Morale = 3000, 90
		}
	}
	hour()
	grown := planet.Grows(op)
	plain, rest, wants := planet.Wages(op, p), planet.RestingMorale(op), len(op.Supplied)
	if work, pay := planet.Comfort(op); work != 1 || pay != 1 || len(op.Short) != 0 {
		t.Errorf("without any: %v, %v, short of %v", work, pay, op.Short)
	}
	op.Storage["medicine"], op.Storage["luxuries"] = 1, 1
	hour()
	work, pay := planet.Comfort(op)
	if work <= 1 || pay <= 1 || planet.Wages(op, p) <= plain || planet.RestingMorale(op) != rest || planet.Grows(op) != grown || op.Storage["luxuries"] != 0 {
		t.Errorf("with some: %v, %v, wages %v of %v, stored %v", work, pay, planet.Wages(op, p), plain, op.Storage)
	}
	for range 24 {
		hour()
	}
	if work, pay := planet.Comfort(op); work != 1 || pay != 1 || len(op.Supplied) != wants || len(op.Short) != 0 || planet.RestingMorale(op) != rest {
		t.Errorf("once used up: %v, %v, supplied %v, short of %v", work, pay, op.Supplied, op.Short)
	}
	op.Stage = 1
	op.Storage["medicine"] = 5
	hour()
	if op.Storage["medicine"] != 5 {
		t.Error("a Settlement used medicine")
	}
}

// Medicine and luxuries come from players alone, and colonies that have grown enough ask for them.
func TestComfortTrade(t *testing.T) {
	w, _ := NewWorld(42077, 20, nil)
	w.PlaceNPCs()
	now := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return now }
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	for sys, op := range npcTowns(w) {
		if !w.sellsSupplies(sys) {
			continue
		}
		ps.CurrentSystemID, ps.Player.Credits = sys, 100_000
		for rid, sells := range map[string]bool{"medicine": false, "luxuries": false, "food": true, "maintenance_parts": true} {
			err := w.Dispatch("p", []byte(fmt.Sprintf(`{"type":"BUY_FROM_COLONY","planetId":%q,"resourceId":%q,"units":1}`, op.PlanetID, rid)))
			if (err == nil) != sells {
				t.Errorf("buying %s: %v", rid, err)
			}
		}
		// A Settlement asks for none until it has grown.
		if op.Stage != 1 {
			continue
		}
		slot := -1
		for i, s := range catalog.NPCs.Offers.Slots {
			if s.What == "comfort" {
				slot = i
			}
		}
		asks := func() (n int) {
			for day := range int64(20) {
				if w.colonyOfferLocked(sys, slot, now.UnixMilli()+day*dayMs, 1) != nil {
					n++
				}
			}
			return n
		}
		there := w.colonyThereLocked(sys)
		before := asks()
		w.newTownLocked(there, 100)
		there.Stage = 2
		if after := asks(); before != 0 || after == 0 {
			t.Errorf("asked %d times as a Settlement and %d as a Town", before, after)
		}
		return
	}
	t.Error("no colony to try")
}
