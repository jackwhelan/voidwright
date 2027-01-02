package sim

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// cruiserAmong puts a pilot with a fitted Rampart among a group of drones.
func cruiserAmong(t *testing.T, group ...string) (*World, *PlayerSession, *SystemInstance) {
	t.Helper()
	w, ps, inst := pack(t, group...)
	if err := w.UseTestTool(ps.ID, ToolCruiser); err != nil {
		t.Fatal(err)
	}
	if ps.Player.HullID != catalog.HullRampart {
		t.Fatalf("flies a %s", ps.Player.HullID)
	}
	return w, ps, inst
}

func stepFor(w *World, sec float64, each func()) {
	for ; sec > 0; sec -= 0.05 {
		w.Step(0.05)
		if each != nil {
			each()
		}
	}
}

func TestACruiserHoldsItsCourse(t *testing.T) {
	w, ps, _ := cruiserAmong(t)
	p, stats := &ps.Player, w.computeStats(ps)
	p.X, p.Y, p.VX, p.VY, p.Angle = 600, 600, 0, 0, 0
	do(t, w, ps.ID, `{"type":"MANUAL_THRUST","x":0,"y":1}`)
	was, took := p.Angle, 0.0
	stepFor(w, 6, func() {
		if turned := math.Abs(normalizeAngle(p.Angle - was)); turned > stats.TurnRate*0.05+1e-9 {
			t.Fatalf("turned %.3f in one step", turned)
		}
		if was = p.Angle; math.Abs(was-math.Pi/2) > 0.1 && took >= 0 {
			took += 0.05
		}
	})
	if took < 1.2 || took > 3 {
		t.Errorf("a quarter turn took %.1f s", took)
	}
	if math.Abs(p.VX) > 5 || p.VY < stats.MaxSpeed*0.9 {
		t.Errorf("after 6 s it flies %.0f, %.0f, of %.0f", p.VX, p.VY, stats.MaxSpeed)
	}
	do(t, w, ps.ID, `{"type":"MANUAL_THRUST","x":0,"y":0}`)
	stepFor(w, 5, nil)
	if v := math.Hypot(p.VX, p.VY); v > 2 || p.Helm != nil {
		t.Errorf("still flies %.1f after stopping", v)
	}
	// Other orders take over the helm, and it finds its way to a station.
	do(t, w, ps.ID, `{"type":"MANUAL_THRUST","x":-1,"y":0}`)
	stepFor(w, 3, nil)
	x, y := p.X+300, p.Y-200
	do(t, w, ps.ID, `{"type":"MOVE_TO","x":`+fmt.Sprint(x)+`,"y":`+fmt.Sprint(y)+`}`)
	stepFor(w, 30, nil)
	if away := math.Hypot(p.X-x, p.Y-y); away > 25 || p.Order.Type != "IDLE" {
		t.Errorf("%.0f from where it was sent, order %s", away, p.Order.Type)
	}
	if err := w.Dispatch(ps.ID, []byte(`{"type":"MINE","targetId":"x"}`)); err == nil {
		t.Error("a cruiser mines")
	}
}

func TestACruisersGunsTurnByThemselves(t *testing.T) {
	w, ps, inst := cruiserAmong(t, "sentinel", "scout")
	p, r := &ps.Player, catalog.Rules.Combat.Heavy
	target := inst.State.Drones[0].ID
	p.GunAngle = normalizeAngle(math.Atan2(inst.State.Drones[0].Y-p.Y, inst.State.Drones[0].X-p.X) + math.Pi)
	do(t, w, ps.ID, `{"type":"AIM","angle":0,"firing":true,"targetId":"`+target+`"}`)
	bow, was, first, sec := p.Angle, p.GunAngle, 0.0, 0.0
	stepFor(w, 6, func() {
		sec += 0.05
		if turned := math.Abs(normalizeAngle(p.GunAngle - was)); turned > r.GunTurn*0.05+1e-9 {
			t.Fatalf("the guns turned %.3f in one step", turned)
		}
		was = p.GunAngle
		if first == 0 && p.WeaponHeat > 0 {
			first = sec
		}
	})
	if p.Angle != bow {
		t.Error("the ship turned with its guns")
	}
	if first < 3 {
		t.Errorf("fired after %.1f s, before the guns could point there", first)
	}
	// It goes on to the next drone by itself.
	for i := range inst.State.Drones {
		if inst.State.Drones[i].ID == target {
			w.destroyDroneLocked(inst, i, ps)
			break
		}
	}
	p.X, p.Y = inst.State.Drones[0].X+150, inst.State.Drones[0].Y
	stepFor(w, 0.2, nil)
	if p.Aim == nil || p.Aim.TargetID != inst.State.Drones[0].ID {
		t.Errorf("follows %+v", p.Aim)
	}
}

func TestBracingHalvesDamage(t *testing.T) {
	w, ps, _ := cruiserAmong(t)
	p, r := &ps.Player, catalog.Rules.Combat.Heavy
	hit := func() float64 {
		before := p.Hull + p.Shield
		w.hitPlayerLocked(ps, 100)
		return before - p.Hull - p.Shield
	}
	full := hit()
	do(t, w, ps.ID, `{"type":"BRACE"}`)
	if half := hit(); math.Abs(half-full/2) > 1e-6 {
		t.Errorf("took %.0f, and %.0f braced", full, half)
	}
	do(t, w, ps.ID, `{"type":"AIM","angle":0,"firing":true}`)
	p.GunAngle = 0
	stepFor(w, r.BraceSec-0.2, func() {
		if p.WeaponHeat > 0 {
			t.Fatal("fired while bracing")
		}
	})
	stepFor(w, 1, nil)
	if p.Brace != 0 || p.WeaponHeat == 0 {
		t.Errorf("still braced for %.1f s", p.Brace)
	}
	do(t, w, ps.ID, `{"type":"BRACE"}`)
	if p.Brace != 0 {
		t.Error("braced again at once")
	}
	stepFor(w, r.BraceWaitSec, nil)
	if do(t, w, ps.ID, `{"type":"BRACE"}`); p.Brace == 0 {
		t.Error("can't brace again")
	}
}

func TestPointDefenceShootsMinesAndSwarms(t *testing.T) {
	w, ps, inst := cruiserAmong(t, "swarm")
	p := &ps.Player
	inst.State.Projectiles = append(inst.State.Projectiles, catalog.ProjectileEntity{ID: "m", Kind: catalog.ShotMine, X: p.X + 150, Y: p.Y, Life: 16, Damage: 55})
	stepFor(w, 0.1, nil)
	for _, pr := range inst.State.Projectiles {
		if pr.ID == "m" {
			t.Error("the mine is still there")
		}
	}
	stepFor(w, 12, nil)
	if len(inst.State.Drones) > 0 {
		t.Error("a swarm drone outlived 12 s near a cruiser")
	}
}

func TestHeavyPartsOnlyFitHeavyShips(t *testing.T) {
	w, ps, _ := cruiserAmong(t)
	p := &ps.Player
	small := p.ShipOf(catalog.HullVesper)
	p.Parts["railgun_h"], p.Parts["weapon_t2"], p.Parts["drive_t3"], p.Parts["scanner_t3"] = 1, 1, 1, 1
	if w.fitPartLocked(ps, small.ID, partPlace{Slot: placeMount}, "railgun_h") == nil {
		t.Error("a Vesper took a battery")
	}
	if w.fitPartLocked(ps, p.ShipID, partPlace{Slot: placeMount}, "weapon_t2") == nil || w.fitPartLocked(ps, p.ShipID, partPlace{Slot: "drive"}, "drive_t3") == nil {
		t.Error("a Rampart took small parts")
	}
	if err := w.fitPartLocked(ps, p.ShipID, partPlace{Slot: "scanner"}, "scanner_t3"); err != nil {
		t.Error(err)
	}
	// Its parts stay with it, even when asked for.
	cruiser := *p.Flown()
	if err := w.boardShipLocked(ps, small.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := p.ShipByID(cruiser.ID).Mounts; got[0] != cruiser.Mounts[0] || len(p.Flown().Fitted()) > 0 {
		t.Errorf("the guns went along: %v, %v", got, p.Flown().Fitted())
	}
}

func TestMeasuredCruiser(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	groups := map[string][]string{
		"4 swarm drones":              repeat("swarm", 4),
		"warden, marksman and mender": {"warden", "marksman", "mender"},
		"sentinel with 4 helpers":     {"sentinel", "warden", "mender", "scout", "scout"},
		"hazard 3 group":              {"sentinel", "scout", "scout"}, "3 sentinels": repeat("sentinel", 3), "hazard 3 with swarm": {"sentinel", "swarm", "swarm", "swarm", "swarm"},
		"hazard 4 group": {"sentinel", "sentinel", "warden", "mender"},
	}
	for name, group := range groups {
		t.Logf("%-28s Aegis %5.1f s, Halberd %5.1f s", name, clearTime(t, catalog.HullAegis, repeat("railgun_t3", 4), 120, group...), clearTime(t, catalog.HullHalberd, repeat("railgun_t3", 5), 120, group...))
		for _, guns := range [][]string{{"railgun_h", "railgun_h"}, {"autocannon_h", "railgun_h"}, {"lance_h", "lance_h"}, {"missiles_h", "missiles_h"}} {
			w, ps, inst := cruiserAmong(t, group...)
			copy(ps.Player.Flown().Mounts, guns)
			pilot, sec := &scriptedPilot{ps: ps}, 0.0
			for ; sec < 180 && len(inst.State.Drones) > 0; sec += 0.05 {
				if sec > 1 {
					ps.Player.Aim.TargetID = inst.State.Drones[0].ID
				}
				pilot.act(t, w, inst, sec)
				w.Step(0.05)
			}
			t.Logf("%-28s Rampart %v %5.1f s", name, guns, sec)
		}
		w, ps, inst := cruiserAmong(t, group...)
		sec := 0.0
		for ; sec < 300 && len(inst.State.Drones) > 0 && ps.Player.HullID == catalog.HullRampart; sec += 0.05 {
			w.Step(0.05)
		}
		if strings.HasPrefix(name, "hazard") != (ps.Player.HullID != catalog.HullRampart || ps.Player.Hull <= 0) && name != "sentinel with 4 helpers" && name != "3 sentinels" {
			t.Errorf("left alone against %s: %d drones left after %.0f s, flying a %s", name, len(inst.State.Drones), sec, ps.Player.HullID)
		}
		t.Logf("%-28s idle: %d drones and %.0f hull left after %.0f s", name, len(inst.State.Drones), ps.Player.Hull, sec)
	}
}

func TestAnUnaimedCruiserHoldsItsFire(t *testing.T) {
	w, ps, inst := cruiserAmong(t, "sentinel")
	do(t, w, ps.ID, `{"type":"ATTACK","targetId":"`+inst.State.Drones[0].ID+`"}`)
	do(t, w, ps.ID, `{"type":"AIM","angle":2,"firing":false}`)
	stepFor(w, 5, nil)
	if d := inst.State.Drones[0]; d.HitBy != nil || ps.Player.WeaponCooldown > 0 {
		t.Error("fired where nothing was")
	}
	do(t, w, ps.ID, `{"type":"AIM","angle":2,"firing":false,"targetId":"`+inst.State.Drones[0].ID+`"}`)
	stepFor(w, 12, nil)
	if d := inst.State.Drones[0]; d.Shield+d.Hull >= d.MaxShield+d.MaxHull {
		t.Error("never shot back at the drone it follows")
	}
}

func TestCrewWages(t *testing.T) {
	w, ps, _ := cruiserAmong(t)
	p := &ps.Player
	p.Credits = 25
	speed := w.computeStats(ps).MaxSpeed
	hours := func(h float64) {
		for ; h > 0; h -= 1.0 / 60 {
			w.payCrewLocked(ps, 60)
		}
	}
	hours(0.1)
	if p.Credits != 15 || p.Unpaid {
		t.Errorf("%d cr after 6 minutes", p.Credits)
	}
	hours(5)
	if s := w.computeStats(ps); p.Credits != 5 || !p.Unpaid || math.Abs(s.MaxSpeed-speed*0.7) > 1e-9 {
		t.Errorf("%d cr, unpaid %v, speed %.0f of %.0f", p.Credits, p.Unpaid, s.MaxSpeed, speed)
	}
	p.Credits = 1000
	dock := "somewhere"
	p.DockedStationID = &dock
	hours(3) // moored: only what was due
	if p.Credits != 990 || p.Unpaid {
		t.Errorf("%d cr after 3 hours moored", p.Credits)
	}
	p.DockedStationID = nil
	hours(2)
	if p.Credits != 690 {
		t.Errorf("%d cr after 2 hours in flight", p.Credits)
	}
	p.ShipID, p.HullID, p.Unpaid = p.ShipOf(catalog.HullVesper).ID, catalog.HullVesper, true
	hours(1)
	if p.Credits != 690 || p.Unpaid {
		t.Error("a Vesper pays wages")
	}
}

// Whoever braces cannot fire, but what shoots by itself goes on.
func TestBracedShipsShootByThemselves(t *testing.T) {
	w, ps, inst := cruiserAmong(t, "sentinel", "swarm")
	p := &ps.Player
	big, small := &inst.State.Drones[0], &inst.State.Drones[1]
	p.X, p.Y = big.X+150, big.Y
	small.X, small.Y = p.X+60, p.Y
	p.GunAngle = math.Pi
	do(t, w, ps.ID, `{"type":"BRACE"}`)
	do(t, w, ps.ID, `{"type":"AIM","angle":0,"firing":true,"targetId":"`+big.ID+`"}`)
	before, smallBefore, shots := big.Hull+big.Shield, small.Hull+small.Shield, 0
	hurt := false
	stepFor(w, 4, func() {
		if p.WeaponHeat > 0 {
			t.Fatal("fired by hand while bracing")
		}
		for _, pr := range inst.State.Projectiles {
			if pr.FromPlayer {
				shots++
			}
		}
		hurt = hurt || len(inst.State.Drones) < 2 || inst.State.Drones[1].Hull+inst.State.Drones[1].Shield < smallBefore
	})
	if !hurt {
		t.Error("the small guns were silent")
	}
	if shots == 0 || inst.State.Drones[0].Hull+inst.State.Drones[0].Shield >= before {
		t.Error("the batteries did not return fire")
	}
}
