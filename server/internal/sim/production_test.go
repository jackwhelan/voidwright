package sim

import (
	"context"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func startJob(makes string) string {
	return `{"type":"START_JOB","deep":true,"count":1,"makes":"` + makes + `"}`
}

// Jobs keep going while the server is down, each place works through its own line, and nothing is lost.
func TestJobsSurviveRestart(t *testing.T) {
	ctx, st := context.Background(), storetest.Open(t)
	start := func() *World {
		w, err := NewWorld(42077, 20, st)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	w := start()
	js, _ := w.RegisterNewPlayer("p1", "Alpha")
	if err := st.CreatePlayer(ctx, store.PlayerRecord{ID: "p1", Callsign: "Alpha", CurrentSystemID: "core-0", StateJSON: js, UpdatedAtMs: 1}); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p1"]
	ps.Jobs = []catalog.ProductionJob{
		{ID: 1, Makes: "plate", Count: 3, Place: "a", SystemID: "core-0", Seconds: 400, SecLeft: 400},
		{ID: 2, Makes: "glass", Count: 2, Place: "a", SystemID: "core-0", Seconds: 700, SecLeft: 700},
		{ID: 3, Makes: "coolant", Count: 1, Place: "b", SystemID: "core-1", Seconds: 900, SecLeft: 900},
	}
	w.now = func() time.Time { return time.Now().Add(-1000 * time.Second) } // saved a while ago
	w.FlushAll()

	ps = start().players["p1"]
	if len(ps.Jobs) != 1 || ps.Jobs[0].Makes != "glass" || ps.Jobs[0].SecLeft < 90 || ps.Jobs[0].SecLeft > 105 {
		t.Fatalf("after 1,000 seconds: %+v", ps.Jobs)
	}
	if ps.Warehouses["core-0"]["plate"] != 3 || ps.Warehouses["core-1"]["coolant"] != 1 {
		t.Fatalf("finished goods are missing: %v", ps.Warehouses)
	}
}

// Anyone can use a public station's workshops. They need the tile, and the owner gets the station's tax.
func TestWorkshopOnAnotherPlayersStation(t *testing.T) {
	w := newContractWorld(t)
	ps, owner := w.players["worker"], w.players["issuer"]
	id := "forge"
	w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{OwnerID: owner.ID, AccessMode: catalog.AccessPublic,
		ModularStructure: catalog.ModularStructure{ID: id, SystemID: "core-1", HasMarket: true, MarketTaxPercent: 10,
			Grid: map[string]catalog.GridTileType{"2,2": catalog.TileCore, "2,1": catalog.TileAssembly}}})
	ps.CurrentSystemID, ps.Player.DockedStationID = "core-1", &id
	ps.UnlockedResearch = []catalog.ResearchID{"basic_refining", "component_assembly"}
	ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceFerrite: 16, catalog.ResourceCarbon: 4, "plate": 3, "glass": 1}
	ps.Player.Credits, owner.Player.Credits = 1000, 0

	refuse(t, w, "worker", startJob("plate"))      // no refinery here
	refuse(t, w, "worker", startJob("hull_frame")) // so the missing plate cannot be made on the way
	ps.Player.Cargo["plate"] = 4
	do(t, w, "worker", startJob("hull_frame"))
	// 224 of goods: a fee of 5% and a tax of 10%, both of it.
	if owner.Player.Credits != 22 || ps.Player.Credits != 1000-12-22 {
		t.Fatalf("owner has %d, maker has %d", owner.Player.Credits, ps.Player.Credits)
	}
	if len(ps.Player.Cargo) != 1 || ps.Player.Cargo[catalog.ResourceFerrite] != 16 {
		t.Fatalf("took the wrong goods: %v", ps.Player.Cargo)
	}
	w.sharedStructures = nil // taken down: the job still finishes
	w.stepJobsLocked(ps, 90)
	if len(ps.Jobs) != 0 || ps.Warehouses["core-1"]["hull_frame"] != 1 {
		t.Fatalf("not finished: %+v %v", ps.Jobs, ps.Warehouses)
	}
}
