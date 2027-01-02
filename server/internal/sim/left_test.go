package sim

import (
	"fmt"
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// leaves puts a pilot in the middle of a fight, who then gets away in a Vesper.
func leaves(t *testing.T, group ...string) (*World, *PlayerSession, *SystemInstance, *catalog.Ship) {
	t.Helper()
	w, ps, inst := cruiserAmong(t, group...)
	p := &ps.Player
	vesper, big := p.ShipOf(catalog.HullVesper).ID, p.ShipID
	p.Flown().Carries = catalog.Hangar{vesper}
	p.X, p.Y = inst.State.Drones[0].X+150, inst.State.Drones[0].Y
	p.Hull = w.computeStats(ps).MaxHull
	p.Cargo = map[catalog.ResourceID]int{"silicate": 20}
	stepFor(w, 0.2, nil)
	if !ps.inCombat() {
		t.Fatal("no fight")
	}
	p.Shield = 40
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, vesper))
	s := p.ShipByID(big)
	if p.HullID != catalog.HullVesper || s.Place == nil || s.Place.Fight == nil || s.Place.Fight.Shield != 40 {
		t.Fatalf("flies a %s, and left %+v", p.HullID, s.Place)
	}
	return w, ps, inst, s
}

func TestALeftCruiserIsCrippledInItsFight(t *testing.T) {
	w, ps, inst, s := leaves(t, "sentinel", "sentinel")
	refuse(t, w, ps.ID, fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, s.ID))
	sys, id := ps.CurrentSystemID, s.ID
	// The pilot jumps away, and even goes offline. The drones stay at it.
	ps.CurrentSystemID = catalog.CoreHomeSystemID
	ps.CombatLeft, ps.Online, ps.Connections = 0, false, 0
	stepFor(w, 5, nil)
	s = ps.Player.ShipByID(id)
	if s.Place.Fight == nil || s.Place.Fight.Shield >= 40 && s.Damage == 0 {
		t.Fatalf("nothing hit it: %+v", s.Place.Fight)
	}
	w.vessels = nil
	if v := w.vesselsLocked(sys); len(v) != 1 || v[0].Hull == 0 || v[0].Crippled {
		t.Errorf("others see %+v", v)
	}
	sec := 5.0
	for ; sec < 1800 && !s.Crippled; sec += 0.05 {
		w.Step(0.05)
		s = ps.Player.ShipByID(id)
	}
	if !s.Crippled || s.Place.Fight != nil || s.Damage != 1-repairedHull || s.Place.SystemID != sys {
		t.Fatalf("after %.0f s %+v, %+v", sec, s, s.Place)
	}
	t.Logf("crippled after %.0f s", sec)
	if n := len(inst.State.Wrecks); n == 0 || inst.State.Wrecks[n-1].Cargo["silicate"] != 20 || len(s.Place.Cargo) != 0 {
		t.Errorf("its cargo went nowhere: %+v", inst.State.Wrecks)
	}
	if p := &ps.Player; p.HullID != catalog.HullVesper || p.Hull <= 0 || ps.CurrentSystemID != catalog.CoreHomeSystemID {
		t.Error("its pilot was harmed as well")
	}
}

func TestALeftCruiserIsSafeOnceTheFightIsOver(t *testing.T) {
	w, ps, inst, s := leaves(t, "scout")
	id := s.ID
	// Its small guns beat a scout by themselves.
	stepFor(w, 120, nil)
	s = ps.Player.ShipByID(id)
	if len(inst.State.Drones) != 0 || s.Place.Fight != nil || s.Crippled {
		t.Fatalf("%d drones left, %+v", len(inst.State.Drones), s.Place.Fight)
	}
	// From then on nothing harms it, as with any ship that waits.
	dr := catalog.DroneTypes["sentinel"]
	inst.State.Drones = append(inst.State.Drones, catalog.DroneEntity{ID: "x", Variant: "sentinel", X: s.Place.X + 100, Y: s.Place.Y, AnchorX: s.Place.X, AnchorY: s.Place.Y,
		Hull: dr.Hull, MaxHull: dr.Hull, AggroRange: dr.AggroRange, DPS: dr.DPS, WeaponRange: dr.WeaponRange, Speed: dr.Speed})
	was := s.Damage
	ps.Player.X, ps.Player.Y = s.Place.X+5000, s.Place.Y
	stepFor(w, 20, nil)
	if s = ps.Player.ShipByID(id); s.Damage != was {
		t.Error("harmed outside a fight")
	}
	inst.State.Drones, ps.CombatLeft = nil, 0
	ps.Player.X, ps.Player.Y = s.Place.X, s.Place.Y
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, id))
	if p := &ps.Player; p.ShipID != id || math.Abs(p.Hull/w.computeStats(ps).MaxHull-(1-was)) > 1e-9 {
		t.Errorf("back at the helm with hull %.0f", p.Hull)
	}
}
