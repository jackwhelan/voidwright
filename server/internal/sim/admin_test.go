package sim

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func TestItemsHaveTheirOwnIDs(t *testing.T) {
	seen := map[string]bool{}
	for _, it := range catalog.Items() {
		if seen[it.ID] || it.Name == "" {
			t.Errorf("%+v", it)
		}
		seen[it.ID] = true
	}
	planned := 0 // not in the game yet, so nobody can be given one
	for id, m := range catalog.Modules {
		if m.Planned {
			planned++
			if seen[id] {
				t.Errorf("%s is only planned", id)
			}
		}
	}
	for id, h := range catalog.Hulls {
		if h.Planned {
			planned++
			if seen[string(id)] {
				t.Errorf("%s is only planned", id)
			}
		}
	}
	if len(seen) != len(catalog.Resources)+len(catalog.Modules)+len(catalog.Hulls)-planned {
		t.Errorf("%d items", len(seen))
	}
}

func TestOperatorGiftsLast(t *testing.T) {
	open := storetest.New(t)
	st := open()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := w.RegisterNewPlayer("p1", "Ace")
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p1", Callsign: "Ace", CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	before := w.players["p1"].Player.Cargo[catalog.ResourceFerrite]
	ships := 0
	for _, it := range catalog.Items() {
		if it.Kind == catalog.ItemShip {
			ships++
		}
		_, err := w.GrantItem("ACE", it.ID, 1)
		if catalog.IsStarter(it.ID) || it.ID == string(catalog.HullVesper) {
			if err == nil {
				t.Errorf("gave a second free %s", it.ID)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", it.ID, err)
		}
		if _, ship := catalog.Hulls[catalog.HullID(it.ID)]; ship && it.ID != string(catalog.HullKestrel) {
			continue // two of each would not fit in the hangar
		}
		if _, err := w.GrantItem("Ace", it.ID, 1); err != nil {
			t.Errorf("a second %s: %v", it.ID, err)
		}
	}
	if _, err := w.GrantItem("Ace", "ferrite", 5000); err != nil {
		t.Fatal(err)
	}
	const far = "cell_-3_4-2"
	jump := json.RawMessage(`{"type":"JUMP_SYSTEM","targetSystemId":"` + far + `"}`)
	code := func() string {
		if err := w.Dispatch("p1", jump); err != nil {
			return err.Code
		}
		return ""
	}
	set := func(name string, on bool) {
		if _, err := w.SetSwitch("ace", name, on); err != nil {
			t.Fatal(err)
		}
	}
	ps := w.players["p1"]
	w.SetPlayerOnline("p1", true)
	if set(SwitchJump, true); code() != "FORBIDDEN" {
		t.Error("jumped to a system that is not on the map")
	}
	set(SwitchJump, false)
	if set(SwitchMap, true); code() != "OUT_OF_RANGE" {
		t.Error("jumped too far")
	}
	set(SwitchJump, true)
	ps.Player.Fuel = 0
	if got := code(); got != "" {
		t.Fatalf("an instant jump: %s", got)
	}
	w.Step(0.05)
	if ps.CurrentSystemID != far || ps.Player.JumpTransit != nil || ps.Player.JumpSpool != nil || !ps.Charted[far] {
		t.Errorf("after one step in %s, transit %v", ps.CurrentSystemID, ps.Player.JumpTransit)
	}

	w.WaitForSaves()
	if w, err = NewWorld(42077, 20, open()); err != nil {
		t.Fatal(err)
	}
	ps = w.players["p1"]
	total := ps.Player.Cargo[catalog.ResourceFerrite] + ps.Warehouses[catalog.CoreHomeSystemID][catalog.ResourceFerrite]
	if total != before+5002 || !ps.AllCharted || !ps.InstantJump || len(ps.Player.OwnedHulls) != ships || !slices.Contains(ps.Player.OwnedModules, "railgun_t4") {
		t.Errorf("after a restart: %d ferrite, switches %v %v, ships %v", total, ps.AllCharted, ps.InstantJump, ps.Player.OwnedHulls)
	}
}
