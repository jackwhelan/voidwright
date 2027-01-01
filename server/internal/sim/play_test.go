package sim

import (
	"fmt"
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// The first thing every pilot does: mine by hand, dock and sell.
func TestMineDockAndSell(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	ps.Online, ps.Connections = true, 1
	inst := w.ensureSystem("core-0")
	rock := inst.State.Asteroids[0]
	ps.StatsTracker.OreMined = catalog.Rules.Research.OrePerData - 1
	do(t, w, "worker", fmt.Sprintf(`{"type":"MINE","targetId":%q}`, rock.ID))
	steps(w, 12)
	if ps.Player.Cargo[rock.ResourceID] == 0 {
		t.Fatal("mined nothing in 12 seconds")
	}
	if ps.Player.Cargo[catalog.ResourceDataIndustrial] != 1 {
		t.Fatalf("no data from the ore: %v", ps.Player.Cargo)
	}
	if d := math.Hypot(ps.Player.X-rock.X, ps.Player.Y-rock.Y); d < 25 || d > 80 {
		t.Fatalf("the ship drifted to %.0f from the asteroid", d)
	}
	do(t, w, "worker", fmt.Sprintf(`{"type":"DOCK","targetId":%q}`, cradleDock))
	steps(w, 10)
	if ps.Player.DockedStationID == nil {
		t.Fatal("not docked after 10 seconds")
	}
	before := ps.Player.Credits
	do(t, w, "worker", `{"type":"SELL_CARGO"}`)
	if ps.Player.Credits <= before || ps.Player.Cargo[rock.ResourceID] != 0 || ps.Player.Cargo[catalog.ResourceDataIndustrial] != 1 {
		t.Fatalf("sold for %d, and kept %v: the ore must go and the data stay", ps.Player.Credits-before, ps.Player.Cargo)
	}
}

// A starter ship neither sees nor reaches the Frontier. Shop gear does both, and space there bites.
func TestGearOpensTheFrontier(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	ps.Online, ps.Connections = true, 1
	vela := w.stars["cluster-vela-0"]
	charted := func() string {
		for _, s := range w.starList {
			if s.ClusterID == vela.ClusterID && ps.Charted[s.ID] {
				return s.ID
			}
		}
		return ""
	}
	edge := ""
	for _, s := range w.starList {
		if far := math.Hypot(s.X-vela.X, s.Y-vela.Y); s.Security == catalog.SecurityCore && s.ID != "core-0" &&
			(edge == "" || far < math.Hypot(w.stars[edge].X-vela.X, w.stars[edge].Y-vela.Y)) {
			edge = s.ID
		}
	}
	jump := func(id string) {
		t.Helper()
		do(t, w, "worker", fmt.Sprintf(`{"type":"JUMP_SYSTEM","targetSystemId":%q}`, id))
		for range 20 * 120 {
			if w.Step(0.05); ps.CurrentSystemID == id && ps.Player.JumpTransit == nil {
				return
			}
		}
		t.Fatalf("did not arrive at %s", id)
	}
	do(t, w, "worker", `{"type":"SCAN_DEEP_SPACE"}`)
	if charted() != "" {
		t.Fatal("a starter scanner charted the Frontier from home")
	}
	refuse(t, w, "worker", `{"type":"JUMP_SYSTEM","targetSystemId":"cluster-vela-0"}`)

	dockAt(w, "worker", "core-0", cradleDock)
	ps.Player.Credits = 12_000
	for _, id := range []string{"scanner_t2", "drive_t2", "tank_t2"} {
		do(t, w, "worker", fmt.Sprintf(`{"type":"BUY_MODULE","moduleId":%q}`, id))
	}
	do(t, w, "worker", `{"type":"REFUEL"}`)
	do(t, w, "worker", `{"type":"UNDOCK"}`)
	jump(edge)
	do(t, w, "worker", `{"type":"SCAN_DEEP_SPACE"}`)
	there := charted()
	if there == "" {
		t.Fatal("a better scanner at the edge of the Core still sees no Frontier")
	}
	fuel := ps.Player.Fuel
	jump(there)
	if ps.Player.Fuel >= fuel || ps.StatsTracker.GulfsCrossed != 1 {
		t.Fatalf("fuel %.0f of %.0f, %d gulfs crossed", ps.Player.Fuel, fuel, ps.StatsTracker.GulfsCrossed)
	}
	w.ensureSystem(there).State.Drones = nil
	shield := ps.Player.Shield
	steps(w, 2)
	if ps.Player.HazardDamageRate <= 0 || ps.Player.Shield >= shield {
		t.Fatal("the storm does not touch a starter shield")
	} // On the way out nothing bites any more, so the alarm must stop.
	ps.Player.JumpTransit = &catalog.JumpTransitState{FromSystemID: there, TargetSystemID: "core-0", Duration: 1e9}
	steps(w, 1)
	if ps.Player.HazardDamageRate != 0 {
		t.Fatalf("still losing %.0f a second during a jump", ps.Player.HazardDamageRate)
	}

}

func TestDeuteriumRefinesIntoFuel(t *testing.T) {
	w := newContractWorld(t)
	p := &w.players["worker"].Player
	p.Fuel, p.Cargo = 40, map[catalog.ResourceID]int{catalog.ResourceDeuterium: 3}
	do(t, w, "worker", `{"type":"REFINE_DEUTERIUM","units":2}`)
	if p.Fuel != 76 || p.Cargo[catalog.ResourceDeuterium] != 1 {
		t.Fatalf("fuel %.0f with %d ice left, want 76 and 1", p.Fuel, p.Cargo[catalog.ResourceDeuterium])
	}
	p.Fuel = w.computeStats(w.players["worker"]).MaxFuel
	if err := w.Dispatch("worker", []byte(`{"type":"REFINE_DEUTERIUM","units":1}`)); err == nil || p.Cargo[catalog.ResourceDeuterium] != 1 {
		t.Errorf("a full tank took ice: %v", err)
	}
}

func TestStationStorageCannotShrinkBelowWhatItHolds(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	ps.Player.Credits, ps.Player.Cargo = 100_000, map[catalog.ResourceID]int{"ferrite": 500, "silicate": 500}
	do(t, w, "worker", `{"type":"BUILD_STRUCTURE","name":"Hub","grid":{"2,2":"core","2,1":"reactor","1,2":"vault"}}`)
	st := w.sharedStructures[0]
	st.Storage[ferrite] = 200
	small := fmt.Sprintf(`{"type":"UPDATE_STRUCTURE_GRID","structureId":%q,"grid":{"2,2":"core","2,1":"reactor"}}`, st.ID)
	refuse(t, w, "worker", small)
	st.Storage[ferrite] = 0
	do(t, w, "worker", small)
}

func TestHaulersLeaveGoodsWorthKeeping(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	ps.Online, ps.Connections = true, 1
	ps.UnlockedResearch = []catalog.ResearchID{"outpost_automation", "fleet_ai", "automated_freight"}
	ps.Player.Credits, ps.Player.Cargo = 100_000, map[catalog.ResourceID]int{"ferrite": 500, "silicate": 500}
	do(t, w, "worker", `{"type":"BUILD_STRUCTURE","name":"Hub","grid":{"2,2":"core","2,1":"reactor"}}`)
	st := w.sharedStructures[0]
	st.Storage["silicate"] = 5
	kept := 0
	for id, r := range catalog.Resources {
		if r.Keep {
			st.Storage[id], kept = 5, kept+1
		}
	}
	dockAt(w, "worker", "core-0", cradleDock)
	do(t, w, "worker", `{"type":"COMMISSION_FLEET_SHIP","role":"hauler","homeSystemId":"core-0","targetSystemId":"core-0","resourceId":"ferrite"}`)
	pass(w, 200)
	if kept < 2 || st.Storage["silicate"] != 0 {
		t.Fatalf("the hauler left %d silicate, and %d goods are worth keeping", st.Storage["silicate"], kept)
	}
	for id, r := range catalog.Resources {
		if r.Keep && st.Storage[id] != 5 {
			t.Errorf("the hauler took %s", id)
		}
	}
}
