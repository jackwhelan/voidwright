package sim

import (
	"encoding/json"
	"maps"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// supplied brings a colony all it can store.
func supplied(w *World, ps *PlayerSession, op *catalog.OutpostState) {
	for _, n := range planet.Needs(op) {
		w.stockTownLocked(ps, op, n.ID, 100_000)
	}
}

// Every NPC colony can grow into a City that keeps to the rules, and those left alone never change.
func TestNPCColoniesGrow(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	w, err := NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.PlaceNPCs()
	now := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return now }
	ps, err := w.RegisterNewPlayer("p", "Pilot")
	_ = ps
	if err != nil {
		t.Fatal(err)
	}
	npcTowns(w)
	var towns []*catalog.OutpostState
	for id := range w.settlers {
		w.holdingsOnLocked(id, func(o *PlayerSession, op *catalog.OutpostState) {
			if isNPC(o.ID) && len(towns) < 40 {
				towns = append(towns, op)
			}
		})
	}
	alone := towns[0]
	before, _ := json.Marshal(alone)
	start := map[string]int{}
	for _, op := range towns[1:] {
		start[op.ID] = op.Stage
	}
	var slowest time.Duration
	days, cities := map[int]int{}, 0
	for day := 0; day < 240; day += 3 {
		for _, op := range towns[1:] {
			supplied(w, w.players["p"], op)
		}
		now = now.Add(72 * time.Hour)
		at := time.Now()
		w.stepTownsLocked(math.MaxInt)
		slowest = max(slowest, time.Since(at))
		for _, op := range towns[1:] {
			if op.Stage == 3 && days[op.Stage] == 0 {
				days[op.Stage] = day
			}
		}
	}
	for _, op := range towns[1:] {
		s := w.surfaceLocked(w.planetLocked(op.PlanetID))
		if bad := planet.TryTown(op, s); bad != "" {
			t.Errorf("%s: %s", op.ID, bad)
		}
		if op.Stage == 3 {
			cities++
		}
		if op.Stage < start[op.ID] || op.Population > planet.PopulationCap(op)+1e-6 || len(op.Buildings) > catalog.Town.Stages[op.Stage].Places {
			t.Errorf("%s: stage %d, %.0f people, %d buildings", op.ID, op.Stage, op.Population, len(op.Buildings))
		}
	}
	t.Logf("%d of %d are cities, the first after %d days; all of them step in %v", cities, len(towns)-1, days[3], slowest)
	if cities < len(towns)*8/10 {
		t.Error("too few became cities")
	}
	if after, _ := json.Marshal(alone); string(after) != string(before) || w.towns[alone.ID] != nil {
		t.Error("one that nobody supplied has changed")
	}
	if f := w.towns[towns[1].ID].Founders; len(f) == 0 || f[len(f)-1].By[0].Name != "Pilot" {
		t.Errorf("founders %+v", f)
	}
}

func TestNPCColonyKeepsWhatItGrew(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	st := store.NewLocalStore(nil)
	open := func(now *time.Time) *World {
		w, err := NewWorld(42077, 20, st)
		if err != nil {
			t.Fatal(err)
		}
		w.PlaceNPCs()
		w.now = func() time.Time { return *now }
		return w
	}
	now := time.UnixMilli(1_800_000_000_000)
	w := open(&now)
	for _, name := range []string{"Helper", "Trader", "Passer"} {
		if _, err := w.RegisterNewPlayer(name, name); err != nil {
			t.Fatal(err)
		}
	}
	var op *catalog.OutpostState
	npcTowns(w)
	for sys := range w.npcColonies {
		for _, pl := range w.ensureSystem(sys).State.Planets {
			w.holdingsOnLocked(pl.ID, func(_ *PlayerSession, o *catalog.OutpostState) {
				if o.Stage == 1 && (op == nil || o.ID < op.ID) {
					op = o
				}
			})
		}
	}
	base := op.Population
	op.DefenseLevel++ // as one taken over from a player has
	defence := op.DefenseLevel
	// Going back on what a pilot bought there does not count.
	w.players["Helper"].boughtFrom = map[string]int{op.ID + ":food": 5}
	w.stockTownLocked(w.players["Helper"], op, "food", 5)
	if w.towns[op.ID] != nil {
		t.Error("it counts its own goods")
	}
	for op.Stage == 1 {
		w.stockTownLocked(w.players["Passer"], op, "food", 1)
		w.stockTownLocked(w.players["Trader"], op, "food", int(op.Population/50))
		supplied(w, w.players["Helper"], op)
		now = now.Add(48 * time.Hour)
		w.stepTownsLocked(math.MaxInt)
		if now.UnixMilli() > 1_800_000_000_000+100*dayMs {
			t.Fatalf("still a Settlement of %.0f: %+v", op.Population, w.towns[op.ID])
		}
	}
	if op.DefenseLevel < defence {
		t.Error("it lost its protection")
	}
	if len(w.towns) != 1 || op.Population > 330 && base < 300 {
		t.Errorf("a stage at %.0f people, from %.0f", op.Population, base)
	}
	var seen catalog.TownLights
	w.showTownLocked(op.ID, &seen)
	if len(seen.Founders) != 1 || seen.Founders[0].Stage != 2 || strings.Join(seen.Founders[0].Names, " ") != "Helper Trader" {
		t.Errorf("founders %+v", seen.Founders)
	}

	w.FlushAll()
	w2 := open(&now)
	w2.ensureSystem(op.SystemID)
	found := w2.settlementsLocked(op.PlanetID)
	if len(found) != 1 || found[0].Stage != 2 || found[0].Name == "" {
		t.Fatalf("after a restart: %+v", found)
	}
	if err := w2.DeletePlayer(t.Context(), "Helper", "Helper"); err != nil {
		t.Fatal(err)
	}
	w2.WaitForSaves()
	js, _ := st.LoadWorldState(t.Context(), townsStateKey)
	if strings.Contains(js, "Helper") || !strings.Contains(js, store.FormerPilot) || !strings.Contains(js, "Trader") {
		t.Error(js)
	}
	// Left alone it shrinks to what it was, and no further. Everyone can see that while it lasts.
	look := func(want int, when string) {
		t.Helper()
		w2.stepTownsLocked(math.MaxInt)
		if got := w2.settlementsLocked(op.PlanetID)[0].Look; got != want {
			t.Errorf("%s: look %d, want %d, with %.1f people of %.1f", when, got, want, w2.towns[op.ID].op.Population, base)
		}
	}
	if _, err := w2.RegisterNewPlayer("Late", "Late"); err != nil {
		t.Fatal(err)
	}
	supplied(w2, w2.players["Late"], w2.towns[op.ID].op)
	look(0, "supplied")
	now = now.Add(time.Duration(catalog.NPCs.Growth.StockDays+2) * 24 * time.Hour)
	look(1, "out of supplies")
	now = now.Add(300 * 24 * time.Hour)
	look(0, "as it was")
	if got := w2.towns[op.ID].op; got.Population != base || got.Stage != 2 {
		t.Errorf("%.0f people of %.0f, stage %d", got.Population, base, got.Stage)
	}
}

func TestDeletedPilotsColonies(t *testing.T) {
	for _, people := range []float64{400, 100} {
		w, ps, op, s := town(t)
		now := time.UnixMilli(1_800_000_000_000)
		w.now = func() time.Time { return now }
		planetID, hub := op.PlanetID, *op.Hex
		op.Population, op.Stage = people, 1
		op.Buildings = []catalog.Building{{Hex: hub + 1, Kind: "habitat", Level: 1}}
		op.Governor = &catalog.Governor{Type: "steward", Name: "Zorblax"}
		planet.Rebuild(op, s)
		if err := w.DeletePlayer(t.Context(), ps.ID, ps.Callsign); err != nil {
			t.Fatal(err)
		}
		found := w.settlementsLocked(planetID)
		if people <= 100 {
			if len(found)+len(w.lost)+len(w.towns) != 0 {
				t.Errorf("a small one stays: %+v", found)
			}
			continue
		}
		if len(found) != 1 || found[0].Hex != hub || found[0].Owner != "Free Settlers" || w.lost[0].Former != "" {
			t.Fatalf("%+v", found)
		}
		if js, _ := json.Marshal([]any{w.lost, w.towns}); strings.Contains(string(js), "Zorblax") || strings.Contains(string(js), ps.Callsign) {
			t.Error(string(js))
		}
		// Nobody supplies it, so in the end its land is free again.
		now = now.Add(150 * 24 * time.Hour)
		w.stepTownsLocked(math.MaxInt)
		if n := len(w.settlementsLocked(planetID)) + len(w.lost) + len(w.towns); n != 0 {
			t.Error("it did not close")
		}
	}
}

// What a pilot bought at a colony does not count there after a restart either, while they still have it.
func TestBoughtGoodsAfterRestart(t *testing.T) {
	st := store.NewLocalStore(nil)
	open := func() *World {
		w, err := NewWorld(42077, 20, st)
		if err != nil {
			t.Fatal(err)
		}
		w.PlaceNPCs()
		return w
	}
	w := open()
	js, err := w.RegisterNewPlayer("p", "Pilot")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p", Callsign: "Pilot", CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	ps.boughtFrom = map[string]int{"npc-colony-a:food": 30, "npc-colony-a:life_support": 30, "npc-colony-b:food": 5}
	ps.Player.Cargo["food"] = 4
	ps.addToWarehouse("core-1", "food", 3)
	ps.Outposts = []catalog.OutpostState{{ID: "o", Storage: map[catalog.ResourceID]int{"food": 2}}}
	w.FlushAll()
	w.WaitForSaves()
	got := open().players["p"].boughtFrom
	want := map[string]int{"npc-colony-a:food": 9, "npc-colony-b:food": 5}
	if !maps.Equal(got, want) {
		t.Errorf("after a restart %v, want %v", got, want)
	}
}
