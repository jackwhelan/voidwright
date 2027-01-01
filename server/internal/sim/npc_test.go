package sim

import (
	"reflect"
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

func TestNPCRelays(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	place := func(seed uint32) *World {
		w, err := NewWorld(seed, 20, nil)
		if err != nil {
			t.Fatal(err)
		}
		w.PlaceNPCs()
		return w
	}
	for _, seed := range []uint32{42077, 1, 99} {
		w := place(seed)
		zones, names, zoneOf := [6]int{}, map[string]bool{}, map[string]int{}
		for zone, stars := range w.zonesLocked() {
			for _, s := range stars {
				zoneOf[s.ID] = zone
			}
		}
		for _, st := range w.sharedStructures {
			star := w.stars[st.SystemID]
			zones[zoneOf[star.ID]]++
			names[st.Name] = true
			toll := catalog.NPCs.TollByHazard[star.HazardLevel]
			if star.Security == catalog.SecurityCore {
				toll = 0
			}
			if !st.HasJumpRelay || !st.HasMarket || st.TollCredits != toll || w.landmarks.Sites[star.ID] != "" {
				t.Errorf("a relay at hazard %d: %+v", star.HazardLevel, st)
			}
		}
		if zones[0] < 2 || zones[0] > 3 || zones[1] != 3 || zones[2] < 6 || zones[2] > 7 || zones[3] < 8 || zones[3] > 20 || zones[4] < 5 || zones[4] > 25 || zones[5] < 5 || zones[5] > 25 {
			t.Errorf("seed %d has relays by zone: %v", seed, zones)
		}
		if len(names) != len(w.sharedStructures) {
			t.Error("two relays share a name")
		}
		// Those near the Core are one network from the start.
		joined := w.relayNetworkLocked("nobody")
		for _, st := range w.sharedStructures {
			if zoneOf[st.SystemID] < 3 && !joined[st.SystemID] {
				t.Errorf("%s does not reach Cradle", st.SystemID)
			}
		}
		if again := place(seed); !reflect.DeepEqual(again.sharedStructures, w.sharedStructures) {
			t.Error("the relays moved")
		}
	}
}

// A relay's spot depends on the stations already there, so a docked pilot goes with it.
func TestPilotsStayWithAMovedRelay(t *testing.T) {
	w, _ := NewWorld(42077, 20, nil)
	w.PlaceNPCs()
	st := w.sharedStructures[0]
	w.sharedStructures = nil
	if _, err := w.RegisterNewPlayer("p1", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p1"]
	ps.Player.DockedStationID, ps.Player.X, ps.Player.Y = &st.ID, 1, 2
	w.PlaceNPCs()
	if ps.Player.X != st.X || ps.Player.Y != st.Y {
		t.Errorf("the pilot is at %v, %v and the relay at %v, %v", ps.Player.X, ps.Player.Y, st.X, st.Y)
	}
}
