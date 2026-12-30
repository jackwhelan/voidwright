package sim

import (
	"fmt"
	"maps"
	"math"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

const (
	testHole   = "cell_-3_4-2"
	testRelay  = "cell_-3_0-3"
	testTrader = "cell_-2_2-4"
	testCloud  = "cell_1_2-5"
)

func atSite(w *World, who, sysID string) *PlayerSession {
	ps := w.players[who]
	ps.CurrentSystemID, ps.Online, ps.Player.DockedStationID = sysID, true, nil
	ps.Player.X, ps.Player.Y = universe.LandmarkSpot(w.stars[sysID])
	w.ensureSystem(sysID).State.Drones = nil
	return ps
}

func TestPlayersRepairARelayTogether(t *testing.T) {
	open := storetest.New(t)
	w, err := NewWorld(42077, 20, open())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"ann", "bob", "cat"} {
		w.RegisterNewPlayer(id, id)
	}
	need := universe.RelayGoods(w.stars[testRelay])
	ann, bob := atSite(w, "ann", testRelay), atSite(w, "bob", testRelay)
	ann.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceFerrite: need[catalog.ResourceFerrite] + 7}
	do(t, w, "ann", `{"type":"REPAIR_RELAY"}`)
	if ann.Player.Cargo[catalog.ResourceFerrite] != 7 {
		t.Fatalf("ann has %v left", ann.Player.Cargo)
	}
	refuse(t, w, "ann", `{"type":"REPAIR_RELAY"}`) // only ferrite, and that is done
	if w.isRelayLinkedLocked("cat", testRelay, "core-0") {
		t.Fatal("half a relay works")
	}
	bob.Player.Cargo = maps.Clone(need)
	do(t, w, "bob", `{"type":"REPAIR_RELAY"}`)

	// It works for everyone, costs nothing, and lasts.
	if w, err = NewWorld(42077, 20, open()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RegisterNewPlayer("dee", "dee"); err != nil {
		t.Fatal("no player")
	}
	if !w.isRelayLinkedLocked("dee", testRelay, "core-0") || len(w.relayTollsLocked("dee", testRelay, "core-0")) != 0 {
		t.Fatal("the relay does not work for a stranger")
	}
	v := w.landmarkViewLocked(testRelay)
	if !v.Repaired || len(v.Helpers) != 2 || v.Helpers[0].Name != "bob" && v.Helpers[0].Name != "ann" || v.Helpers[0].Units < v.Helpers[1].Units {
		t.Fatalf("view = %+v", v)
	}
}

func TestBlackHoleFlings(t *testing.T) {
	w := newContractWorld(t)
	ps := atSite(w, "worker", testHole)
	hole, far, best := w.stars[testHole], "", 0.0
	w.starIndex.Near(hole.X, hole.Y, catalog.Landmarks.BlackHole.FlingLY, func(s catalog.StarSystemDef, ly float64) {
		if ly > best {
			far, best = s.ID, ly
		}
	})
	jump := fmt.Sprintf(`{"type":"JUMP_SYSTEM","targetSystemId":%q}`, far)
	stats := w.computeStats(ps)
	cost := math.Round(stats.MaxHull * catalog.Landmarks.BlackHole.HullShare)
	ps.Player.Hull = cost
	refuse(t, w, "worker", jump)
	ps.Player.Hull = stats.MaxHull
	do(t, w, "worker", jump)

	// Damage taken while the drive charges can leave too little hull.
	ps.Player.Hull = cost
	w.enterJumpTransitLocked(ps)
	if ps.Player.JumpTransit != nil || ps.Player.Hull != cost {
		t.Fatal("the black hole destroyed a ship")
	}
	ps.Player.Hull = stats.MaxHull
	do(t, w, "worker", jump)
	w.enterJumpTransitLocked(ps)
	if ps.Player.JumpTransit == nil || ps.Player.Hull != stats.MaxHull-cost {
		t.Fatalf("hull %v, transit %v", ps.Player.Hull, ps.Player.JumpTransit)
	}
	w.completeTransitArrivalLocked(ps)
	if ps.CurrentSystemID != far || !ps.Charted[far] {
		t.Fatal("did not arrive, or did not chart the system")
	}
	// Anywhere else, the same distance is out of range.
	ps.CurrentSystemID = far
	refuse(t, w, "worker", fmt.Sprintf(`{"type":"JUMP_SYSTEM","targetSystemId":%q}`, testHole))
}

func TestTraderStockIsSharedAndDaily(t *testing.T) {
	w := newContractWorld(t)
	at := time.UnixMilli(1_800_000_000_000)
	w.now = func() time.Time { return at }
	atSite(w, "worker", testTrader)
	atSite(w, "issuer", testTrader)
	o := w.offersLocked(w.stars[testTrader])[0]
	swap := fmt.Sprintf(`{"type":"TRADER_SWAP","offer":0,"give":%q,"get":%q}`, o.Give, o.Get)
	for i := range o.Left {
		who := []string{"worker", "issuer"}[i%2]
		w.players[who].Player.Cargo = map[catalog.ResourceID]int{o.Give: o.Units}
		do(t, w, who, swap)
		if c := w.players[who].Player.Cargo; c[o.Get] != o.Gets || c[o.Give] != 0 {
			t.Fatalf("cargo %v", c)
		}
	}
	w.players["worker"].Player.Cargo = map[catalog.ResourceID]int{o.Give: o.Units}
	refuse(t, w, "worker", swap)
	at = at.Add(24 * time.Hour)
	for _, o := range w.offersLocked(w.stars[testTrader]) {
		if o.Left == 0 {
			t.Fatal("no fresh stock the next day")
		}
	}

	p := &w.players["worker"].Player
	p.Fuel, p.Credits = 0, 60
	do(t, w, "worker", `{"type":"TRADER_FUEL"}`)
	if p.Credits != 0 || p.Fuel != 60/catalog.Landmarks.Trader.FuelPrice {
		t.Fatalf("fuel %v, credits %d", p.Fuel, p.Credits)
	}
	p.X += 1000
	p.Credits = 60
	refuse(t, w, "worker", `{"type":"TRADER_FUEL"}`)
}

func TestNebulaHidesPilots(t *testing.T) {
	w := newContractWorld(t)
	ps, n := atSite(w, "worker", testCloud), catalog.Landmarks.Nebula
	dr := &catalog.DroneEntity{AggroRange: 200}
	if got := w.sightOf(dr, ps); got != 200*n.SightMult {
		t.Fatalf("drones see %v", got)
	}
	stats := w.computeStats(ps)
	if got := w.scanRangeLocked(ps, stats); got != stats.ScanRangeLY*n.ScanMult {
		t.Fatalf("ping reaches %v", got)
	}
	w.raiseAmbushRiskLocked(ps, w.stars[testCloud], 10)
	inside := ps.Player.AmbushRisk
	clear := w.stars["cell_-5_-5-0"]
	w.raiseAmbushRiskLocked(ps, clear, 10)
	if inside <= 0 || math.Abs(inside-ps.Player.AmbushRisk*n.AmbushMult) > 1e-9 {
		t.Fatalf("risk %v inside, %v outside", inside, ps.Player.AmbushRisk)
	}
}
