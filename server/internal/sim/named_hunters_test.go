package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func TestFiveHuntersOneForEachHazard(t *testing.T) {
	w := newContractWorld(t)
	if len(w.named) != 5 {
		t.Fatalf("there are %d hunters", len(w.named))
	}
	names, looks, places := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, h := range w.named {
		names[h.Name], looks[h.Look], places[h.SystemID] = true, true, true
		star := w.stars[h.SystemID]
		if h.State != catalog.HunterRoams || star.HazardLevel != i+1 || star.HasCoreStation || !w.inRegion(h, h.SystemID) || len(h.Habits) != 2 || h.Habits[0] == h.Habits[1] {
			t.Errorf("hunter %d is %+v at hazard %d", i+1, h, star.HazardLevel)
		}
		look := catalog.HunterLooks[h.Look]
		for _, id := range h.Habits {
			if !catalog.HunterHabits[id].Fits(look) {
				t.Errorf("%s can't have %s", h.Look, id)
			}
		}
		if !catalog.HunterWeaknesses[h.Weakness].Fits(look) {
			t.Errorf("%s can't have %s", h.Look, h.Weakness)
		}
	}
	if len(names) != 5 || len(looks) != 5 || len(places) != 5 {
		t.Errorf("some are alike: %v %v %v", names, looks, places)
	}
}

// atHunter puts a pilot who knows all about a hunter beside the place where it waits.
func atHunter(w *World, id string, h *namedHunter) *PlayerSession {
	ps, _ := away(w, id, h.SystemID)
	w.learnsLocked(ps, h).Traces = catalog.Hunters.Traces
	ps.Player.X, ps.Player.Y = w.hunterSpotLocked(h)
	ps.Player.X += 100
	return ps
}

// strike does a share of a hunter's strength.
func strike(w *World, ps *PlayerSession, h *namedHunter, share float64) {
	inst := w.ensureSystem(h.fight.sysID)
	at := slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.ID == h.fight.ship })
	dr := &inst.State.Drones[at]
	dr.Shield = 0
	before := dr.Hull
	damageDrone(inst.State.Drones, dr, dr.MaxHull*share, 1, 1, 1)
	h.fight.damage[ps.ID] += before - dr.Hull
	if dr.Hull <= 0 {
		w.destroyDroneLocked(inst, at, ps)
	}
}

func TestHunterFleesOnceThenDies(t *testing.T) {
	w := newContractWorld(t)
	now := w.now()
	w.now = func() time.Time { return now }
	h := w.named[2]
	first, id := h.SystemID, h.id()
	ps := atHunter(w, "worker", h)
	other, _ := away(w, "issuer", first)
	other.Player.X, other.Player.Y = ps.Player.X+50, ps.Player.Y
	w.Step(0.05)
	if h.fight == nil {
		t.Fatal("it doesn't wake for a pilot who found it")
	}
	strike(w, ps, h, 2)
	w.Step(0.05)
	if h.State != catalog.HunterLair || h.SystemID == first || h.ScarBy[0].Name != ps.Callsign || !ps.hunt(h).Fought || !ps.Charted[h.SystemID] {
		t.Fatalf("after its first fight it is %+v, and the pilot knows %+v", h, ps.hunt(h))
	}
	if other.hunt(h).Fought || h.Earned[other.ID] {
		t.Fatal("a pilot who did nothing has a part")
	}
	inst := w.ensureSystem(first)
	if dr := inst.State.Drones[0]; !dr.Covered || !dr.Hunter.Flees || !dr.Hunter.Scar {
		t.Fatalf("it flees as %+v", dr)
	}
	if steps(w, 3); len(inst.State.Drones) != 0 || h.fight != nil {
		t.Fatal("it is still there")
	}
	if len(inst.State.Wrecks) != 1 || inst.State.Wrecks[0].Cargo[catalog.ResourceDataCombat] == 0 {
		t.Fatalf("it left %+v", inst.State.Wrecks)
	}

	// In its lair it has company, and no longer runs. Who was there the first time shares in it.
	other = atHunter(w, "issuer", h)
	w.Step(0.05)
	lair := w.ensureSystem(h.SystemID)
	if n := len(lair.State.Drones); n != 1+len(h.def().Pack) || !lair.State.Drones[0].Hunter.Scar {
		t.Fatalf("%d are in the lair", n)
	}
	strike(w, other, h, 2)
	w.Step(0.05)
	if h.State != catalog.HunterGone || h.fight != nil || len(lair.State.Drones) != 0 {
		t.Fatalf("after its second fight it is %+v, with %d left", h, len(lair.State.Drones))
	}
	for _, p := range []*PlayerSession{ps, other} {
		store := p.Warehouses[catalog.CoreHomeSystemID]
		if store[catalog.ResourceHiveCore] != h.def().Cores || store[catalog.ResourceDataCombat] != h.def().Data || len(p.Trophies) != 1 || p.Trophies[0].Name != h.Name || p.Story.Did["nests"] != 1 {
			t.Errorf("%s has %v and %v", p.Callsign, store, p.Trophies)
		}
	}
	if len(lair.State.Wrecks) != 1 {
		t.Errorf("there are %d wrecks", len(lair.State.Wrecks))
	}

	// Another comes after five days.
	old := *h
	if steps(w, 2); w.named[2] != h || w.huntViewLocked(ps).Hunters[2].BackSec < 4*86400 {
		t.Fatal("the next came too early")
	}
	now = now.Add(5*24*time.Hour + time.Second)
	steps(w, 2)
	if next := w.named[2]; next.id() == id || next.State != catalog.HunterRoams || next.Name == old.Name || next.Look == old.Look || ps.hunt(next).Traces != 0 {
		t.Fatalf("the next is %+v", next)
	}
}

func TestHunterLetsStrangersPass(t *testing.T) {
	w := newContractWorld(t)
	h := w.named[1]
	ps, _ := away(w, "worker", h.SystemID)
	ps.Player.X, ps.Player.Y = w.hunterSpotLocked(h)
	if steps(w, 1); h.fight != nil {
		t.Fatal("it woke for a pilot who knows nothing of it")
	}
	friend := atHunter(w, "issuer", h)
	steps(w, 1)
	dr := &w.ensureSystem(h.SystemID).State.Drones[0]
	if h.fight == nil || w.sightOf(dr, ps) > 0 || w.sightOf(dr, friend) <= 0 {
		t.Fatal("it hunts the wrong pilot")
	}
	hit(w, ps, dr, catalog.WeaponRailgun, 50)
	if w.sightOf(dr, ps) <= 0 {
		t.Fatal("it doesn't mind being shot")
	}
}

func TestTracesOfHunters(t *testing.T) {
	w := newContractWorld(t)
	h := w.named[0]
	ps, inst := away(w, "worker", h.AroundID)
	if v := w.huntViewLocked(ps); len(v.Hunters) != 0 {
		t.Fatal("a new pilot has heard of hunters")
	}
	search := func() {
		inst.State.Wrecks = []catalog.WreckEntity{{ID: "w", Origin: "drone", X: ps.Player.X, Y: ps.Player.Y, Search: true}}
		ps.Player.SalvageSec = catalog.Drones.Salvage.PartSec
		w.searchWreckLocked(ps, inst, w.computeStats(ps), 0, 0.05)
	}
	view := func() catalog.HunterView { return w.huntViewLocked(ps).Hunters[0] }
	search()
	if v := view(); v.Traces != 1 || v.Look == "" || len(v.Habits) != 1 || v.SystemID != "" || v.Weakness != "" {
		t.Fatalf("after one trace: %+v", v)
	}
	w.scanForHuntersLocked(ps)
	if v := view(); v.Traces != 1 {
		t.Fatal("a ping gives more than the first trace")
	}
	search()
	if v := view(); len(v.Habits) != 2 || v.SystemID != "" {
		t.Fatalf("after two traces: %+v", v)
	}
	search()
	if v := view(); v.SystemID != h.SystemID || v.Weakness != h.Weakness || !ps.Charted[h.SystemID] {
		t.Fatalf("after three traces: %+v", v)
	}
	if search(); view().Traces != 3 {
		t.Fatal("there is a fourth trace")
	}
	if v := w.huntViewLocked(ps); v.Hunters[4].Traces != 0 || v.Hunters[4].Look != "" || v.Seen {
		t.Fatalf("a hunter far away: %+v", v.Hunters[4])
	}
	do(t, w, "worker", `{"type":"READ_HUNTERS"}`)
	if !ps.HuntSeen {
		t.Fatal("the page does not count as read")
	}
}

func TestHunterComesInPlaceOfAnAmbush(t *testing.T) {
	w := newContractWorld(t)
	h := w.named[0]
	ps, inst := away(w, "worker", h.AroundID)
	came := func() int {
		n := 0
		for i := range 60 {
			w.endHuntLocked(h)
			inst.State.Drones = nil
			w.simTime += float64(10 + i)
			if w.ambushLocked(ps, inst, 0.1); h.fight != nil {
				n++
			}
		}
		return n
	}
	if n := came(); n != 0 {
		t.Fatalf("it came %d times for a pilot it doesn't know", n)
	}
	w.learnsLocked(ps, h).Traces = catalog.Hunters.ComesAt
	if n := came(); n < 10 || n > 35 {
		t.Fatalf("it came %d times of 60", n)
	}
	h.State = catalog.HunterLair
	if n := came(); n != 0 {
		t.Fatalf("it left its lair %d times", n)
	}
}

func TestHunterMovesWhileNobodyLooks(t *testing.T) {
	w := newContractWorld(t)
	now := w.now()
	w.now = func() time.Time { return now }
	h := w.named[3]
	at := h.SystemID
	ps, _ := away(w, "worker", h.AroundID)
	now = now.Add(25 * time.Hour)
	if steps(w, 2); h.SystemID != at {
		t.Fatal("it moved while a pilot was near")
	}
	ps.Online = false
	if steps(w, 2); h.SystemID == at || !w.inRegion(h, h.SystemID) {
		t.Fatalf("it is at %s, and was at %s", h.SystemID, at)
	}
}

func TestHuntersAfterARestart(t *testing.T) {
	open := storetest.New(t)
	w, err := NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	h := w.named[1]
	h.State, h.ScarBy, h.Earned = catalog.HunterLair, []founder{{"gone", "Old Name"}}, map[string]bool{"gone": true}
	w.moveOnLocked(h)
	w.renameHunterPilotLocked("gone", "gone", "New Name")
	w.WaitForSaves()
	w, err = NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	if got := w.named[1]; got.State != catalog.HunterLair || got.SystemID != h.SystemID || got.Name != h.Name || got.ScarBy[0].Name != "New Name" || !got.Earned["gone"] || got.fight != nil {
		t.Fatalf("after a restart it is %+v", got)
	}
	w.forgetHunterPilotLocked("gone")
	if got := w.named[1]; got.ScarBy[0].ID != "" || got.ScarBy[0].Name == "New Name" || len(got.Earned) != 0 {
		t.Fatalf("it remembers a deleted pilot: %+v", got)
	}
}

func TestHunterTools(t *testing.T) {
	w := newContractWorld(t)
	ps, _ := away(w, "worker", "cluster-vela-1")
	use := func(tool string) {
		t.Helper()
		if err := w.UseTestTool("worker", tool); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		use(ToolTrace)
	}
	if n := slices.IndexFunc(w.named, func(h *namedHunter) bool { return ps.hunt(h).Traces == 3 }); n != 0 {
		t.Fatalf("the traces are of hunter %d", n)
	}
	for i := range 2 {
		for round := range 2 {
			use(ToolNamed)
			h := w.named[i]
			if h.fight == nil || h.fight.sysID != ps.CurrentSystemID {
				t.Fatalf("hunter %d did not come for round %d", i, round)
			}
			if err := w.UseTestTool("worker", ToolNamed); err == nil || !strings.Contains(err.Message, "already") {
				t.Fatal("two at once")
			}
			strike(w, ps, h, 2)
			steps(w, 3)
		}
		if w.named[i].State != catalog.HunterGone {
			t.Fatalf("hunter %d is %s", i, w.named[i].State)
		}
	}
	if len(ps.Trophies) != 2 {
		t.Fatalf("the trophies are %v", ps.Trophies)
	}
	use(ToolAway)
	steps(w, 2)
	if w.named[0].State != catalog.HunterRoams {
		t.Fatal("no other came while the pilot was away")
	}
}

// Parts of tier IV come from hunters alone, and seldom.
func TestHunterWrecksHoldTheBestParts(t *testing.T) {
	w := newContractWorld(t)
	star := w.stars[w.named[0].SystemID]
	found := [catalog.PartTiers]int{}
	for i := range 4000 {
		dr := catalog.DroneEntity{ID: fmt.Sprint(i), Variant: "scout", Hunter: &catalog.HunterMark{}}
		if part := w.hiddenPart(star, &dr); part != "" {
			found[catalog.PartTier(part)]++
		}
		dr.Hunter, dr.Variant = nil, "carrier"
		if part := w.hiddenPart(star, &dr); part != "" && catalog.PartTier(part) == catalog.PartTiers-1 {
			t.Fatal("a carrier holds a part of the highest tier")
		}
	}
	for tier, chance := range catalog.DroneClasses[catalog.Hunters.Class].Chance {
		if got := float64(found[tier]) / 4000; math.Abs(got-chance) > 0.03 {
			t.Errorf("tier %d: %.3f of the wrecks, not %.3f", tier, got, chance)
		}
	}
}
