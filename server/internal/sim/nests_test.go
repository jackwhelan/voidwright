package sim

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// atNest puts a tough pilot beside a nest.
func atNest(w *World, id string, n *hiveNest) *PlayerSession {
	ps, _ := away(w, id, n.SystemID)
	ps.Player.X, ps.Player.Y = n.X+300, n.Y
	return ps
}

func killNestDrones(w *World, n *hiveNest, by string) {
	inst := w.ensureSystem(n.SystemID)
	for {
		i := slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.CallID == n.ID })
		if i < 0 {
			return
		}
		w.hitDroneLocked(inst, i, by, catalog.WeaponRailgun, 1e6, 1, 1)
	}
}

func TestNestIsFoundByPingAndCallsEveryoneWhenWoken(t *testing.T) {
	w := newContractWorld(t)
	n := w.nests[0]
	star := w.stars[n.SystemID]
	finder, _ := away(w, "worker", n.SystemID)
	other := w.players["issuer"]
	other.Online = true
	if len(w.nestsKnownLocked(finder)) != 0 {
		t.Fatal("a nest is known before anyone looked for it")
	}
	w.scanForNestsLocked(other, w.stars["core-0"], math.Hypot(star.X, star.Y)-1)
	if len(w.nestsKnownLocked(other)) != 0 {
		t.Fatal("a ping found a nest out of range")
	}
	w.scanForNestsLocked(finder, star, 1)
	if known := w.nestsKnownLocked(finder); len(known) != 1 || known[0].ID != n.ID {
		t.Fatalf("a ping did not find the nest: %v", known)
	}

	finder.Player.X = n.X + catalog.Encounters.Nest.WakeRange + 100
	if w.wakeNestLocked(finder) == nil {
		t.Fatal("woke a nest from too far away")
	}
	atNest(w, "worker", n)
	do(t, w, "worker", `{"type":"WAKE_NEST"}`)
	if n.SecLeft != catalog.Encounters.Nest.GatherSec || !other.Charted[n.SystemID] || len(w.nestsKnownLocked(other)) != 1 {
		t.Fatal("waking a nest must call every pilot online, and give them time")
	}
	if w.wakeNestLocked(finder) == nil {
		t.Fatal("woke a nest twice")
	}
	steps(w, 10)
	if len(w.ensureSystem(n.SystemID).State.Drones) != 0 {
		t.Fatal("the fight began before pilots could gather")
	}
}

func TestNestFightPaysHelpersAndMovesOn(t *testing.T) {
	open := storetest.New(t)
	w, err := NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1_800_000_000, 0)
	w.now = func() time.Time { return at }
	for _, id := range []string{"worker", "issuer"} {
		_, _ = w.RegisterNewPlayer(id, id)
	}
	d, n := catalog.Encounters.Nest, w.nests[1]
	level := d.Levels[n.Level-1]
	helper, idle := atNest(w, "worker", n), atNest(w, "issuer", n)
	inst := w.ensureSystem(n.SystemID)
	n.State = catalog.NestWaves
	for wave := 1; wave <= n.Waves; wave++ {
		steps(w, d.WaveGapSec+1)
		if n.Wave != wave || len(inst.State.Drones) != len(level.Waves[wave-1]) {
			t.Fatalf("wave %d has %d drones, want wave %d", n.Wave, len(inst.State.Drones), wave)
		}
		killNestDrones(w, n, helper.ID)
	}
	wrecks := len(inst.State.Wrecks)
	steps(w, d.WaveGapSec+1)
	boss := func() *catalog.DroneEntity {
		i := slices.IndexFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.Variant == d.Boss })
		return &inst.State.Drones[i]
	}
	if n.State != catalog.NestBoss || boss().MaxHull != level.BossHull || len(inst.State.Drones) != 1+len(d.Stages[0].Launch) {
		t.Fatalf("no carrier with its first swarm: %v, %d drones", n.State, len(inst.State.Drones))
	}
	// What it launches is worth nothing.
	i := slices.IndexFunc(inst.State.Drones, func(dr catalog.DroneEntity) bool { return dr.Launched })
	w.hitDroneLocked(inst, i, helper.ID, catalog.WeaponRailgun, 1e6, 1, 1)
	if len(inst.State.Wrecks) != wrecks {
		t.Fatal("a launched drone left a wreck")
	}
	boss().Hull = boss().MaxHull * 0.5
	steps(w, 1)
	if n.Stage != 2 {
		t.Fatalf("stage %d at half hull, want 2", n.Stage)
	}
	// More helpers than it is built for make it stronger, once each.
	for _, id := range []string{"a", "b", "c", "d"} {
		n.damage[id] = n.DamageNeed
	}
	steps(w, 1)
	if got, want := boss().MaxHull, level.BossHull*(1+2*d.BossGrowth); math.Abs(got-want) > 1e-6 {
		t.Fatalf("carrier hull %v for 5 helpers, want %v", got, want)
	}

	credits, idleCredits, was := helper.Player.Credits, idle.Player.Credits, n.SystemID
	killNestDrones(w, n, helper.ID)
	steps(w, 1)
	if helper.Player.Credits < credits+level.Credits || helper.Warehouses["core-0"][catalog.ResourceHiveCore] != level.Cores {
		t.Fatalf("helper was not paid: %d credits, %v", helper.Player.Credits, helper.Warehouses)
	}
	if idle.Player.Credits != idleCredits || idle.Warehouses["core-0"][catalog.ResourceHiveCore] != 0 {
		t.Fatal("a pilot who did nothing was paid")
	}
	if n.SystemID == was || w.nestInLocked(was) != nil || len(w.nestsKnownLocked(helper)) != 0 {
		t.Fatal("the nest did not leave")
	}

	// A restart remembers that it is gone, and it returns on time as a new nest.
	w.WaitForSaves()
	w, err = NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	w.now = func() time.Time { return at }
	back := w.nests[1]
	if back.State != catalog.NestReturning || back.SystemID != n.SystemID || back.number != 1 {
		t.Fatalf("after a restart: %+v", back.HiveNest)
	}
	at = at.Add(time.Duration(d.ReturnHours*float64(time.Hour)) - time.Minute)
	w.stepNestsElsewhereLocked(1)
	if w.nests[1].State != catalog.NestReturning {
		t.Fatal("the nest returned early")
	}
	at = at.Add(2 * time.Minute)
	w.stepNestsElsewhereLocked(1)
	if w.nests[1].State != catalog.NestAsleep {
		t.Fatal("the nest did not return")
	}
}

func TestAbandonedNestSleepsAgain(t *testing.T) {
	w := newContractWorld(t)
	d, n := catalog.Encounters.Nest, w.nests[0]
	ps := atNest(w, "worker", n)
	n.State = catalog.NestWaves
	steps(w, 2)
	if n.Wave != 1 {
		t.Fatalf("wave %d, want 1", n.Wave)
	}
	n.damage[ps.ID] = 300
	ps.Online = false
	steps(w, d.EmptySec-5)
	if n.State != catalog.NestWaves {
		t.Fatal("the nest gave up on its pilots too soon")
	}
	steps(w, 10)
	if n.State != catalog.NestAsleep || len(n.damage) != 0 || len(w.ensureSystem(n.SystemID).State.Drones) != 0 {
		t.Fatalf("still %v with %d drones", n.State, len(w.ensureSystem(n.SystemID).State.Drones))
	}
	atNest(w, "worker", n)
	if w.wakeNestLocked(ps) == nil {
		t.Fatal("a nest can be woken again at once")
	}
	steps(w, d.RestSec)
	if err := w.wakeNestLocked(ps); err != nil || n.SecLeft != d.AloneSec {
		t.Fatalf("a lone pilot waits %v seconds: %v", n.SecLeft, err)
	}
}
