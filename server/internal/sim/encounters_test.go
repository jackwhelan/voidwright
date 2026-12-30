package sim

import (
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// away puts a tough pilot in a Frontier system with no drones.
func away(w *World, id, sysID string) (*PlayerSession, *SystemInstance) {
	ps, inst := w.players[id], w.ensureSystem(sysID)
	ps.Online, ps.Connections, ps.CurrentSystemID = true, 1, sysID
	ps.Player.DockedStationID, ps.Player.Hull, ps.Player.X, ps.Player.Y = nil, 1e6, 2500, 0
	ps.Player.Order = catalog.ShipOrder{Type: "IDLE"}
	inst.State.Drones = nil
	return ps, inst
}

func steps(w *World, seconds float64) {
	for range int(seconds * 20) {
		w.Step(0.05)
	}
}

func TestMiningBringsAnAmbush(t *testing.T) {
	w := newContractWorld(t)
	ps, inst := away(w, "worker", "cluster-vela-1")
	ast := &inst.State.Asteroids[0]
	ast.Amount, ast.MaxAmount = 1e6, 1e6
	p := &ps.Player
	p.X, p.Y = ast.X+50, ast.Y
	mine := func() {
		p.Order, p.Cargo = catalog.ShipOrder{Type: "MINE", TargetID: ast.ID}, map[catalog.ResourceID]int{}
	}
	mine()
	steps(w, 5)
	if p.AmbushRisk <= 0 || p.AmbushIn != 0 {
		t.Fatalf("risk %v, arriving in %v after 5 seconds of mining", p.AmbushRisk, p.AmbushIn)
	}
	before := p.AmbushRisk
	p.Order = catalog.ShipOrder{Type: "IDLE"}
	steps(w, 2)
	if p.AmbushRisk != before {
		t.Fatal("risk changed while the pilot did nothing")
	}

	p.AmbushRisk = 0.9999
	mine()
	steps(w, 1)
	if p.AmbushIn < 15 || len(inst.State.Drones) != 0 {
		t.Fatalf("no warning: %v seconds, %d drones", p.AmbushIn, len(inst.State.Drones))
	}
	// Docking in time avoids it.
	id := "anywhere"
	p.DockedStationID = &id
	steps(w, 1)
	p.DockedStationID = nil
	steps(w, 25)
	if len(inst.State.Drones) != 0 || p.AmbushIn != 0 {
		t.Fatal("drones came although the pilot docked")
	}

	p.AmbushRisk = 0.9999
	mine()
	steps(w, 1)
	steps(w, catalog.Encounters.Ambush.WarnSec+1)
	if len(inst.State.Drones) == 0 || !inst.State.Drones[0].Hunting {
		t.Fatalf("no ambush: %+v", inst.State.Drones)
	}
	// They go home once nobody is there, and are not remembered as this system's drones.
	ps.Online = false
	steps(w, catalog.Encounters.Ambush.LeaveSec+3)
	if len(inst.State.Drones) != 0 || len(inst.dead) != 0 {
		t.Fatalf("%d ambushers stayed, %d remembered", len(inst.State.Drones), len(inst.dead))
	}
}

func TestDistressCallReachesPilotsInRangeAndPaysHelpers(t *testing.T) {
	w := newContractWorld(t)
	helper, _ := away(w, "worker", "cluster-vela-1")
	far, _ := away(w, "issuer", "cell_-5_-5-0")
	c := w.startCallLocked("cluster-vela-2", 7)
	if !w.hearsLocked(helper, c) || !helper.Charted["cluster-vela-2"] || w.hearsLocked(far, c) || far.Charted["cluster-vela-2"] {
		t.Fatal("the call must reach and chart its system for exactly the pilots in range")
	}

	away(w, "worker", "cluster-vela-2")
	idle, inst := away(w, "issuer", "cluster-vela-2")
	credits, idleCredits := helper.Player.Credits, idle.Player.Credits
	for wave := 1; wave <= c.Waves; wave++ {
		steps(w, catalog.Encounters.Distress.WaveGapSec+1)
		crew := 0
		for _, d := range inst.State.Drones {
			if d.CallID == c.ID {
				crew++
			}
		}
		if c.Wave != wave || crew == 0 {
			t.Fatalf("wave %d has %d drones, want wave %d", c.Wave, crew, wave)
		}
		for len(inst.State.Drones) > 0 {
			w.hitDroneLocked(inst, 0, helper.ID, catalog.WeaponRailgun, 1000, 1, 1)
		}
	}
	steps(w, 1)
	reward := catalog.Encounters.Distress.Levels[0]
	if len(w.calls) != 0 || helper.Player.Credits < credits+reward.Credits || helper.Warehouses["core-0"]["helion3"] < reward.Goods["helion3"] {
		t.Fatalf("helper was not paid: %d calls, %d credits, %v", len(w.calls), helper.Player.Credits, helper.Warehouses)
	}
	if idle.Player.Credits != idleCredits {
		t.Fatal("a pilot who did nothing was paid")
	}
}

func TestDistressCallsRunOut(t *testing.T) {
	w := newContractWorld(t)
	ps, _ := away(w, "worker", "cluster-vela-1")
	ps.CallWait = 0.5
	steps(w, 3)
	if len(w.calls) != 1 || w.calls[0].SystemID == ps.CurrentSystemID {
		t.Fatalf("want one call elsewhere, got %d", len(w.calls))
	}
	w.calls[0].SecLeft = 1
	steps(w, 3)
	if len(w.calls) != 0 {
		t.Fatal("the call did not run out")
	}

	// Left alone, drones destroy the convoy.
	c := w.startCallLocked("cluster-vela-2", 7)
	away(w, "worker", "cluster-vela-2")
	ps.Player.X = 9000
	for range 400 {
		if steps(w, 1); len(w.calls) == 0 {
			break
		}
	}
	if len(w.calls) != 0 || c.Hull > 0 {
		t.Fatalf("the convoy survived with %v hull", c.Hull)
	}
}

func TestBountyBoardPaysOnceADay(t *testing.T) {
	w := newContractWorld(t)
	now := time.UnixMilli(20000 * 86_400_000)
	w.now = func() time.Time { return now }
	ps := w.players["worker"]
	jobs := boardJobs(w.worldSeed, w.boardDay())
	i := slices.IndexFunc(jobs, func(j catalog.Bounty) bool { return j.Zone == catalog.SecurityFrontier })
	job, variant := jobs[i], "scout"
	if len(job.Variants) > 0 {
		variant = job.Variants[0]
	}
	kill := func(dealt float64) {
		dr := catalog.DroneEntity{Variant: variant, MaxHull: 100, HitBy: map[string]float64{ps.ID: dealt}}
		w.creditDroneHitsLocked(&dr, w.stars["cluster-vela-1"])
	}
	kill(5) // too small a part
	if w.boardLocked(ps).Jobs[i].Kills != 0 {
		t.Fatal("a scratch counted as a kill")
	}
	for range job.Count * 3 {
		kill(100)
	}
	stock := ps.Warehouses["core-0"]["data_combat"]
	if w.boardLocked(ps).Jobs[i].Kills != job.Count || stock < job.Goods["data_combat"] {
		t.Fatalf("board %+v, stock %d", w.boardLocked(ps).Jobs[i], stock)
	}

	now = now.Add(24 * time.Hour)
	if w.boardLocked(ps).Jobs[0].Kills != 0 {
		t.Fatal("the next day's board starts with kills")
	}
}
