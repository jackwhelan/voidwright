package sim

import (
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func TestProtectionFitsTheHazard(t *testing.T) {
	all := make(map[catalog.ResearchID]bool)
	for id := range catalog.ResearchTree {
		all[id] = true
	}
	relay := map[string]catalog.GridTileType{"2,2": catalog.TileCore, "2,1": catalog.TileReactor, "2,3": catalog.TileRelay, "1,2": catalog.TileMarket}
	full := map[string]catalog.GridTileType{}
	for x := range 5 {
		for y := range 5 {
			full[modular.GridKey(x, y)] = catalog.TileReactor
		}
	}
	full["2,2"] = catalog.TileCore
	for hazard, want := range catalog.NPCs.StationDefence {
		st := catalog.ModularStructure{Grid: relay, HasJumpRelay: true, HasMarket: true}
		protectStation(&st, hazard)
		v := modular.ValidateModularGrid(st.Grid, all)
		if !v.Valid || !v.HasJumpRelay || !v.HasMarket || v.TurretDPS != 28*float64(want.Turrets) || v.MaxShield != 200+280*float64(want.Shields) {
			t.Errorf("hazard %d: %v (%v)", hazard, st.Grid, v.Errors)
		}
		if hazard > 0 && (st.TurretDPS != v.TurretDPS || st.MaxShield != v.MaxShield) {
			t.Errorf("hazard %d: the station does not have what its tiles give", hazard)
		}
		crowded := catalog.ModularStructure{Grid: full}
		protectStation(&crowded, hazard)
		if len(crowded.Grid) != 25 {
			t.Errorf("a full station has %d tiles", len(crowded.Grid))
		}
	}
	if len(relay) != 4 {
		t.Error("protecting a station changed the grid it started from")
	}
}

func npcRelay(w *World, id, sysID string) {
	w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{OwnerCallsign: "Former pilot",
		ModularStructure: catalog.ModularStructure{ID: id, SystemID: sysID, HasJumpRelay: true, HasMarket: true, MarketTaxPercent: 5, X: 700,
			Grid: map[string]catalog.GridTileType{"2,2": catalog.TileCore, "2,1": catalog.TileReactor, "2,3": catalog.TileRelay}}})
}

// Every way of paying an NPC takes the credits out of the game.
func TestPayingAnNPC(t *testing.T) {
	w := marketWorld(t)
	npcRelay(w, "s1", "cluster-vela-0")
	w.adoptOwnerlessLocked()
	st := &w.sharedStructures[len(w.sharedStructures)-1]
	if st.OwnerID != catalog.NPCs.Settlers.ID || st.TollCredits != 40 || st.MarketTaxPercent != 0 {
		t.Fatalf("the settlers got %+v", st)
	}
	ps := w.players["worker"]
	ps.Player.Credits = 1000
	if !w.payRelayTollsLocked(ps, "core-0", "cluster-vela-0", 40) || ps.Player.Credits != 960 {
		t.Fatalf("after a toll of 40 the pilot has %d cr", ps.Player.Credits)
	}
	w.WaitForSaves()
	flows, err := w.store.CreditFlows(t.Context(), 0, time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range flows {
		if f.Reason == "relay_toll" && f.Destroyed == 40 && f.ToPlayers == 0 {
			return
		}
	}
	t.Fatalf("the toll is not recorded as leaving the game: %+v", flows)
}

func TestUnusedNPCStationsClose(t *testing.T) {
	open := storetest.New(t)
	st := open()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	w.now = func() time.Time { return now }
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	npcRelay(w, "unused", "core-1")
	npcRelay(w, "docked", "core-2")
	npcRelay(w, "visited", "core-3")
	npcRelay(w, "owned", "core-4")
	w.sharedStructures[3].OwnerID = "p"
	npcRelay(w, "served", "core-5")
	w.players["p"].FleetShips = []catalog.AutomatedShip{{ID: "a", HomeSystemID: "core-5", TargetSystemID: "core-5", State: "mining"}, {ID: "b", HomeSystemID: "core-1", TargetSystemID: "core-1", State: "parked"}}
	w.adoptOwnerlessLocked()
	id := "docked"
	w.players["p"].Player.DockedStationID = &id
	now = now.AddDate(0, 0, 59)
	w.closeUnusedStationsLocked()
	if len(w.sharedStructures) != 5 {
		t.Fatal("a station closed too early")
	}
	w.useStationLocked(&w.sharedStructures[2])
	w.sharedStructures[1].LastUsedMs = 0
	now = now.AddDate(0, 0, 2)
	w.closeUnusedStationsLocked()
	w.players["p"].Player.DockedStationID = nil
	w.closeUnusedStationsLocked() // a pilot who leaves after a long stay must not close it
	w.WaitForSaves()
	_ = st.Close()

	w, err = NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]bool{}
	for _, s := range w.sharedStructures {
		left[s.ID] = true
	}
	if len(left) != 3 || !left["docked"] || !left["served"] || !left["visited"] { // "owned" was never saved
		t.Fatalf("left after 61 days: %v", left)
	}
	_ = w.store.Close()
}
