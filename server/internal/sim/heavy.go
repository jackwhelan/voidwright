package sim

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Heavy ships, from the cruisers up. They hold their course, turn their guns by themselves and can brace.
// docs/plans/capital-ships.md explains the choices made.

func isHeavy(p *catalog.PlayerState) bool { return catalog.Hulls[p.HullID].Heavy }

// setHelm gives a heavy ship the course x, y, whose length is the share of full speed. It keeps that until
// it gets another, and stops by itself at none.
func setHelm(p *catalog.PlayerState, x, y float64) {
	p.Helm = nil
	if speed := math.Hypot(x, y); speed > 0.01 {
		p.Helm = &catalog.Helm{Angle: math.Atan2(y, x), Speed: math.Min(1, speed)}
	}
	if p.Order.Type != "ATTACK" { // the guns still follow that
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	}
}

// stepHelm turns the bow of a heavy ship towards an angle, and lets its speed follow the bow.
func stepHelm(p *catalog.PlayerState, angle, speed, dt float64, stats catalog.ComputedShipStats) {
	r := catalog.Rules.Combat.Heavy
	want := clamp(normalizeAngle(angle-p.Angle)*r.TurnEase, -stats.TurnRate, stats.TurnRate)
	p.Spin += clamp(want-p.Spin, -r.SpinUp*dt, r.SpinUp*dt)
	p.Angle = normalizeAngle(p.Angle + p.Spin*dt)
	k := math.Min(1, r.Push*dt)
	p.VX += (math.Cos(p.Angle)*speed - p.VX) * k
	p.VY += (math.Sin(p.Angle)*speed - p.VY) * k
}

// steerHeavy brings a heavy ship to a place, slowing down to turn, and reports whether it is there.
func steerHeavy(p *catalog.PlayerState, tx, ty, stopR, dt float64, stats catalog.ComputedShipStats) bool {
	dx, dy := tx-p.X, ty-p.Y
	dist := math.Hypot(dx, dy)
	if dist <= stopR {
		drift(p, dt)
		return true
	}
	angle := math.Atan2(dy, dx)
	speed := math.Min(stats.MaxSpeed, math.Max(20, dist*0.5)) * math.Max(0.1, math.Cos(normalizeAngle(angle-p.Angle)))
	stepHelm(p, angle, speed, dt, stats)
	return false
}

// drift slows a heavy ship down, along with any turn it was in.
func drift(p *catalog.PlayerState, dt float64) {
	r := catalog.Rules.Combat.Heavy
	p.Spin -= clamp(p.Spin, -r.SpinUp*dt, r.SpinUp*dt)
	p.Angle = normalizeAngle(p.Angle + p.Spin*dt)
	p.VX *= math.Pow(0.3, dt)
	p.VY *= math.Pow(0.3, dt)
}

// gunsAt is where a ship's shots come from.
func gunsAt(p *catalog.PlayerState) (float64, float64) {
	ahead := catalog.Hulls[p.HullID].GunAt
	return p.X + math.Cos(p.Angle)*ahead, p.Y + math.Sin(p.Angle)*ahead
}

// followedLocked is the drone that the guns of a heavy ship follow. When it is gone they take the nearest that
// hunts, so that a pilot on a phone need not pick each one.
func (w *World) followedLocked(ps *PlayerSession, inst *SystemInstance, reach float64) *catalog.DroneEntity {
	aim := ps.Player.Aim
	if aim.TargetID == "" {
		return nil
	}
	at := slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.ID == aim.TargetID && !closedTo(ps, &d) })
	if at >= 0 {
		return &inst.State.Drones[at]
	}
	next := w.returnTargetLocked(ps, inst, reach)
	aim.TargetID = ""
	if next != nil {
		aim.TargetID = next.ID
	}
	return next
}

// turnGunsLocked turns the guns of a heavy ship, and reports whether they point where they should.
func (w *World) turnGunsLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, dt float64) bool {
	p, r := &ps.Player, catalog.Rules.Combat
	want, target := p.Angle, (*catalog.DroneEntity)(nil)
	if p.Aim != nil {
		if target = w.followedLocked(ps, inst, stats.WeaponRange); target == nil {
			want = p.Aim.Angle
		}
	} else {
		target = w.returnTargetLocked(ps, inst, stats.WeaponRange)
	}
	if target != nil {
		x, y := gunsAt(p)
		if speed := r.ShotSpeed[stats.WeaponType]; speed > 0 {
			want = interceptAngle(x, y, target.X, target.Y, target.VX, target.VY, speed)
		} else { // a lance hits at once
			want = math.Atan2(target.Y-y, target.X-x)
		}
		if p.Aim != nil {
			p.Aim.Angle = want
		}
	}
	off := normalizeAngle(want - p.GunAngle)
	p.GunAngle = normalizeAngle(p.GunAngle + clamp(off, -r.Heavy.GunTurn*dt, r.Heavy.GunTurn*dt))
	return math.Abs(normalizeAngle(want-p.GunAngle)) <= r.Heavy.GunAlign
}

// batteryShare is how much of a heavy gun's damage a drone takes. Small ones get under it, and what cannot move takes more.
func batteryShare(heavy bool, dr *catalog.DroneEntity) float64 {
	if heavy && catalog.DroneTypes[dr.Variant].Fixed {
		return catalog.Rules.Combat.Heavy.SiegeShare
	}
	if r := catalog.Rules.Combat.Heavy; heavy && droneHitRadius(dr) < r.SmallRadius {
		return r.SmallShare
	}
	return 1
}

// pointDefenceLocked fires a heavy ship's small guns, by themselves, at mines and at small drones that hunt, also while it braces.
// Against bigger ones they do nothing, so a ship left alone can lose. wait counts down to when they can shoot another mine.
func (w *World) pointDefenceLocked(inst *SystemInstance, p *catalog.PlayerState, owner string, wait *float64, dt float64) {
	r := catalog.Rules.Combat.Heavy
	dps := catalog.Hulls[p.HullID].PointDefence
	if dps == 0 {
		return
	}
	reach := func(x, y float64) float64 {
		hx, hy := nearestOnHull(p, x, y)
		return math.Hypot(hx-x, hy-y)
	}
	beam := func(x, y float64) {
		hx, hy := nearestOnHull(p, x, y)
		inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "laser", X1: hx, Y1: hy, X2: x, Y2: y, Color: "#5de0d6"})
	}
	*wait = math.Max(0, *wait-dt)
	for i, pr := range inst.State.Projectiles {
		if pr.Kind == catalog.ShotMine && reach(pr.X, pr.Y) <= r.DefenceRange {
			beam(pr.X, pr.Y)
			if *wait == 0 {
				*wait = pr.Damage / dps
				inst.State.Projectiles = slices.Delete(inst.State.Projectiles, i, i+1)
			}
			return
		}
	}
	hit, best := -1, r.DefenceRange
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		if d := reach(dr.X, dr.Y); dr.Hunting && droneHitRadius(dr) < r.SmallRadius && d <= best {
			hit, best = i, d
		}
	}
	if hit >= 0 {
		beam(inst.State.Drones[hit].X, inst.State.Drones[hit].Y)
		w.hitDroneLocked(inst, hit, owner, catalog.WeaponAutocannon, dps*dt, 1, 1)
	}
}

// brace halves the damage a heavy ship takes for a few seconds. Meanwhile its pilot cannot fire, but what
// shoots by itself goes on: the small guns, and the batteries at the slow rate at which they return fire.
func brace(p *catalog.PlayerState) *CmdError {
	r := catalog.Rules.Combat.Heavy
	if !isHeavy(p) {
		return &CmdError{Code: "FORBIDDEN", Message: "This ship cannot brace."}
	}
	if p.DockedStationID == nil && p.JumpTransit == nil && p.BraceWait == 0 {
		p.Brace, p.BraceWait = r.BraceSec, r.BraceSec+r.BraceWaitSec
	}
	return nil
}

// standDown forgets what a heavy ship was doing, when it docks, jumps or is left.
func standDown(p *catalog.PlayerState) {
	p.Helm, p.Spin, p.Brace, p.GunAngle = nil, 0, 0, p.Angle
}

// spoolSec is how long a ship charges a jump.
func spoolSec(ps *PlayerSession) float64 {
	if sec := catalog.Hulls[ps.Player.HullID].SpoolSec; sec > 0 {
		return sec * ps.effect("heavySpool")
	}
	return catalog.Rules.Travel.SpoolSec
}

// wageRound is how many credits a crew is paid at a time.
const wageRound = 10

// payCrewLocked pays the crew of a heavy ship for its time in flight, in small rounds. A crew that can't be paid works
// less until it is, but never runs up a debt.
func (w *World) payCrewLocked(ps *PlayerSession, dt float64) {
	p := &ps.Player
	wage := catalog.Hulls[p.HullID].WagePerHour
	if wage == 0 {
		p.Unpaid = false
		return
	}
	if p.DockedStationID == nil {
		p.WageDue = math.Min(wageRound, p.WageDue+wage*dt/3600)
	}
	if p.WageDue < wageRound {
		return
	}
	if p.Credits < wageRound {
		if !p.Unpaid {
			p.Unpaid = true
			w.pushEvent(ps, "warn", fmt.Sprintf("You can't pay your crew. Speed, damage and shield recharge fall to %.0f%% until you have %d cr.", 100*catalog.Rules.Combat.Heavy.UnpaidShare, wageRound))
		}
		return
	}
	p.Credits -= wageRound
	p.WageDue = 0
	w.recordLedger(context.Background(), "crew_wages", moveEntries("player:"+ps.ID, "npc:crew", "credits", wageRound))
	if p.Unpaid {
		p.Unpaid = false
		w.pushEvent(ps, "success", "Your crew is paid and back to work.")
	}
}
