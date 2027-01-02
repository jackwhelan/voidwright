package sim

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

const (
	queueDeposits = `{"type":"QUEUE_RESEARCH","researchId":"deposit_analysis"}`
	queueFleet    = `{"type":"QUEUE_RESEARCH","researchId":"fleet_ai"}`
)

// Research keeps going while the server is down, and saves from before it took time are upgraded.
func TestResearchSurvivesRestart(t *testing.T) {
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
	ps.Player.Credits = 5000
	ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceDataIndustrial: 80}
	do(t, w, "p1", queueDeposits)
	do(t, w, "p1", queueFleet)
	if ps.Player.Credits != 0 || ps.Player.Cargo[catalog.ResourceDataIndustrial] != 0 {
		t.Fatalf("not paid up front: %+v", ps.Player.Cargo)
	}
	w.now = func() time.Time { return time.Now().Add(-1000 * time.Second) } // saved a while ago
	w.FlushAll()

	ps = start().players["p1"]
	if !slices.Equal(ps.UnlockedResearch, []catalog.ResearchID{"deposit_analysis"}) || len(ps.ResearchQueue) != 1 || math.Abs(ps.ResearchQueue[0].SecLeft-1100) > 5 {
		t.Fatalf("after 1,000 seconds: %v, queue %v", ps.UnlockedResearch, ps.ResearchQueue)
	}

	old := `{"currentSystemId":"core-0","unlockedResearch":["fleet_ai"]}`
	if err := st.SavePlayerState(ctx, "p1", "core-0", old, "", 2); err != nil {
		t.Fatal(err)
	}
	w = start()
	want := []catalog.ResearchID{"fleet_ai", "patrol_escorts", "automated_freight"}
	if got := w.players["p1"].UnlockedResearch; !slices.Equal(got, want) {
		t.Fatalf("old save has %v, want %v", got, want)
	}

	for old, want := range map[string]struct {
		done  []catalog.ResearchID
		queue []catalog.ResearchJob
	}{
		`"unlockedResearch":["deep_wards","fleet_ai"],"researchQueue":[]`: {[]catalog.ResearchID{"voidglass_wards", "neutronium_wards", "fleet_ai"}, []catalog.ResearchJob{}},
		`"unlockedResearch":[],"researchQueue":[{"id":"deep_wards","secLeft":1e9}]`: {[]catalog.ResearchID{},
			[]catalog.ResearchJob{{ID: "voidglass_wards", SecLeft: 1e9}, {ID: "neutronium_wards"}}},
	} {
		if err := st.SavePlayerState(ctx, "p1", "core-0", `{"currentSystemId":"core-0",`+old+`}`, "", 2); err != nil {
			t.Fatal(err)
		}
		ps := start().players["p1"]
		if len(ps.ResearchQueue) > 0 {
			ps.ResearchQueue[0].SecLeft = math.Round(ps.ResearchQueue[0].SecLeft/1e6) * 1e6 // some time has passed
		}
		if !slices.Equal(ps.UnlockedResearch, want.done) || !slices.Equal(ps.ResearchQueue, want.queue) {
			t.Errorf("%s became %v and %v", old, ps.UnlockedResearch, ps.ResearchQueue)
		}
	}
}

func TestResearchRunsWhileOfflineAndLabsSpeedItUp(t *testing.T) {
	w := marketWorld(t)
	ps := w.players["worker"]
	ps.Player.Credits = 10_000
	ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceDataIndustrial: 20}
	w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{OwnerID: "worker",
		ModularStructure: catalog.ModularStructure{ID: "s", SystemID: "core-1", Grid: map[string]catalog.GridTileType{"2,2": "core", "2,1": catalog.TileLab}}})
	do(t, w, "worker", queueDeposits)
	refuse(t, w, "worker", queueFleet) // no data left
	ps.Online, ps.OfflineSec = false, 100*3600
	pass(w, 272)
	if hasResearch(ps, "deposit_analysis") {
		t.Fatal("finished early")
	}
	pass(w, 1) // 300 seconds at 1.1 speed
	if !hasResearch(ps, "deposit_analysis") {
		t.Fatalf("still going: %v", ps.ResearchQueue)
	}
}

func TestAmmunitionChangesDamage(t *testing.T) {
	dr := catalog.DroneEntity{Variant: "scout", Shield: 30, Hull: 100}
	damageDrone(nil, &dr, 40, 1.5, 0.8, 0) // 20 breaks the shield, 20 hit the hull
	if dr.Shield != 0 || dr.Hull != 84 {
		t.Fatalf("shield %v, hull %v", dr.Shield, dr.Hull)
	}
}
