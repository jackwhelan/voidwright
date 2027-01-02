package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Flying drones, guns, shots, and what happens when a ship is lost.

const (
	combatTimeoutSec = 15.0 // since last being targeted, hit or firing
	combatLingerSec  = 15.0 // how long a ship stays after its pilot disconnects mid-combat
)

// mineRules are the same for every mine.
var mineRules = catalog.DroneTypes["minelayer"].Mines

func droneHitRadius(dr *catalog.DroneEntity) float64 {
	if dr.Hunter != nil {
		return catalog.Hunters.Radius
	}
	return catalog.DroneTypes[dr.Variant].Radius
}

// interceptAngle leads a moving target, falling back to line of sight if it cannot be caught.
func interceptAngle(sx, sy, tx, ty, tvx, tvy, speed float64) float64 {
	rx, ry := tx-sx, ty-sy
	a := tvx*tvx + tvy*tvy - speed*speed
	b := 2 * (rx*tvx + ry*tvy)
	c := rx*rx + ry*ry
	t := 0.0
	if math.Abs(a) < 1e-4 {
		if math.Abs(b) > 1e-4 {
			t = -c / b
		}
	} else if disc := b*b - 4*a*c; disc >= 0 {
		sq := math.Sqrt(disc)
		t1, t2 := (-b-sq)/(2*a), (-b+sq)/(2*a)
		switch {
		case t1 > 0 && t2 > 0:
			t = math.Min(t1, t2)
		case t1 > 0:
			t = t1
		case t2 > 0:
			t = t2
		}
	}
	if t <= 0 || t > 2.5 {
		return math.Atan2(ry, rx)
	}
	return math.Atan2(ry+tvy*t, rx+tvx*t)
}

// segmentDistance is the distance from point p to the segment a-b. Shots cover more
// ground per server tick than a hit radius, so testing only end points would miss.
func segmentDistance(ax, ay, bx, by, px, py float64) float64 {
	dx, dy := bx-ax, by-ay
	t := 0.0
	if l2 := dx*dx + dy*dy; l2 > 0 {
		t = clamp(((px-ax)*dx+(py-ay)*dy)/l2, 0, 1)
	}
	return math.Hypot(ax+dx*t-px, ay+dy*t-py)
}

// hullLine is the line along a ship that hits and distances are measured to. For small ships it is only
// their centre.
func hullLine(p *catalog.PlayerState) (ax, ay, bx, by float64) {
	reach := catalog.Hulls[p.HullID].HitLine
	dx, dy := math.Cos(p.Angle)*reach, math.Sin(p.Angle)*reach
	return p.X - dx, p.Y - dy, p.X + dx, p.Y + dy
}

// nearestOnHull is the point of a ship's line nearest to x, y.
func nearestOnHull(p *catalog.PlayerState, x, y float64) (float64, float64) {
	reach := catalog.Hulls[p.HullID].HitLine
	if reach == 0 {
		return p.X, p.Y
	}
	dx, dy := math.Cos(p.Angle), math.Sin(p.Angle)
	at := clamp((x-p.X)*dx+(y-p.Y)*dy, -reach, reach)
	return p.X + dx*at, p.Y + dy*at
}

// hullDistance is how far a ship's line is from the segment a-b.
func hullDistance(p *catalog.PlayerState, ax, ay, bx, by float64) float64 {
	if catalog.Hulls[p.HullID].HitLine == 0 {
		return segmentDistance(ax, ay, bx, by, p.X, p.Y)
	}
	cx, cy, dx, dy := hullLine(p)
	side := func(ox, oy, px, py, qx, qy float64) float64 { return (px-ox)*(qy-oy) - (py-oy)*(qx-ox) }
	if side(ax, ay, bx, by, cx, cy)*side(ax, ay, bx, by, dx, dy) < 0 && side(cx, cy, dx, dy, ax, ay)*side(cx, cy, dx, dy, bx, by) < 0 {
		return 0 // they cross
	}
	return min(segmentDistance(ax, ay, bx, by, cx, cy), segmentDistance(ax, ay, bx, by, dx, dy),
		segmentDistance(cx, cy, dx, dy, ax, ay), segmentDistance(cx, cy, dx, dy, bx, by))
}

// damageDrone hurts one of a system's drones. The multipliers are the weapon's against shields
// and hull, and pierce is the share of armour it ignores. A Warden's cover keeps out part of it.
func damageDrone(drones []catalog.DroneEntity, dr *catalog.DroneEntity, amt, shieldMult, hullMult, pierce float64) {
	if dr.Covered || dr.Sealed {
		return
	}
	dr.HitDelay = catalog.Rules.Combat.HitDelaySec
	if w := wardenOver(drones, dr); w != nil {
		amt *= 1 - catalog.DroneTypes[w.Variant].Ward.Share
	}
	if dr.Shield > 0 {
		a := math.Min(dr.Shield, amt*shieldMult)
		dr.Shield -= a
		amt -= a / shieldMult
	}
	dr.Hull -= amt * hullMult * (1 - catalog.DroneTypes[dr.Variant].Armour*(1-pierce))
	if m := dr.Hunter; m != nil && m.Double {
		dr.Hull = 0 // only an image
	} else if m != nil && !m.Scar { // it runs before this kills it
		dr.Hull = math.Max(dr.Hull, dr.MaxHull*catalog.Hunters.FleeAt)
	}
}

// closedTo says whether a pilot's shots can't harm a part of a stronghold now, so that their guns look for something else.
func closedTo(ps *PlayerSession, dr *catalog.DroneEntity) bool {
	return dr.Covered || dr.Sealed && !flyingCapital(ps)
}

// flyingCapital says whether a pilot is in a ship that only a Great Slip builds.
func flyingCapital(ps *PlayerSession) bool {
	if ps == nil {
		return false
	}
	yard := catalog.Hulls[ps.Player.HullID].Yard
	return yard != nil && yard.At == catalog.TileSlip
}

// wardenOver is a Warden whose shield still holds and covers a drone. It never covers a Warden.
func wardenOver(drones []catalog.DroneEntity, dr *catalog.DroneEntity) *catalog.DroneEntity {
	if def := catalog.DroneTypes[dr.Variant]; def.Ward != nil || def.Fixed {
		return nil
	}
	for i := range drones {
		w := &drones[i]
		if ward := catalog.DroneTypes[w.Variant].Ward; ward != nil && w.Shield > 0 && math.Hypot(w.X-dr.X, w.Y-dr.Y) <= ward.Radius {
			return w
		}
	}
	return nil
}

// stepWeaponLocked fires the player's guns: by hand while they hold fire, otherwise back at whatever
// hunts them, slowly and only once the guns have cooled. Each type of gun keeps its own rate.
func (w *World) stepWeaponLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, dt float64) {
	p, r := &ps.Player, catalog.Rules.Combat
	p.CoolDelay = math.Max(0, p.CoolDelay-dt)
	if p.CoolDelay == 0 {
		p.WeaponHeat = math.Max(0, p.WeaponHeat-r.CoolPerSec*dt)
		if p.WeaponHeat == 0 {
			p.Overheated = false
		}
	}
	p.Missiles = math.Min(stats.Magazine, p.Missiles+dt/r.Missile.ReloadSec)
	byHand := p.Aim != nil && p.Aim.Firing && p.Brace == 0
	ready, ang := true, 0.0
	if p.Aim != nil {
		ang = p.Aim.Angle
	}
	if isHeavy(p) {
		ready = w.turnGunsLocked(ps, inst, stats, dt)
		ang = p.GunAngle
	}
	burning := byHand && ready && !p.Overheated
	returning := !byHand && ready && !p.Overheated && p.WeaponHeat == 0
	quickest := math.Inf(1)
	for _, g := range stats.Guns {
		wait, interval := &ps.gunWait[slices.Index(catalog.WeaponTypes[:], g.Type)], g.FireInterval
		// Time past zero carries over, so the rate of fire does not depend on the length of a step.
		*wait = math.Max(-dt, *wait-dt)
		if byHand { // the long wait after returning fire does not apply
			*wait = math.Min(*wait, interval)
		}
		lance := g.Type == catalog.WeaponLance
		if lance {
			interval = dt
			if !burning {
				p.LanceFocus = math.Max(0, p.LanceFocus-2*dt/r.Lance.FocusSec)
			}
		}
		if (lance || *wait <= 0) && (g.Magazine == 0 || p.Missiles >= 1) {
			if burning {
				p.CoolDelay = math.Max(p.CoolDelay, interval+r.CoolDelaySec)
				// The heat of all guns together is their average, weighed by the damage they do.
				p.WeaponHeat = math.Min(1, p.WeaponHeat+r.HeatPerSec[g.Type]*interval*g.DPS/stats.WeaponDPS)
				if !lance {
					*wait += interval
					w.shootLocked(ps, inst, g, ang)
				} else if w.lanceLocked(ps, inst, g, ang, dt*(1+p.LanceFocus*(r.Lance.FocusMult-1))) {
					p.LanceFocus = math.Min(1, p.LanceFocus+dt/r.Lance.FocusSec)
				} else {
					p.LanceFocus = math.Max(0, p.LanceFocus-2*dt/r.Lance.FocusSec)
				}
			} else if returning {
				target := w.returnTargetLocked(ps, inst, g.Range)
				if isHeavy(p) && p.Aim != nil { // only at what its guns follow
					if target = w.followedLocked(ps, inst, g.Range); target != nil && math.Hypot(target.X-p.X, target.Y-p.Y) > g.Range {
						target = nil
					}
				}
				at := ang
				if target != nil && !isHeavy(p) {
					at = math.Atan2(target.Y-p.Y, target.X-p.X)
					if !lance {
						at = interceptAngle(p.X, p.Y, target.X, target.Y, target.VX, target.VY, r.ShotSpeed[g.Type])
					}
				}
				if target != nil && lance {
					w.lanceLocked(ps, inst, g, at, dt*r.ReturnFireShare)
				} else if target != nil {
					*wait += interval / r.ReturnFireShare
					w.shootLocked(ps, inst, g, at)
				}
			}
		}
		if !lance && g.FireInterval < quickest && (g.Magazine == 0 || p.Missiles >= 1) {
			quickest, p.WeaponCooldown = g.FireInterval, *wait
		}
	}
	p.Overheated = p.Overheated || p.WeaponHeat >= 1
}

// returnTargetLocked is the drone a ship shoots back at: the one it was sent to attack, or else the nearest
// that has noticed it. It is nil if there is none in range, or if nobody is at a heavy ship's helm.
func (w *World) returnTargetLocked(ps *PlayerSession, inst *SystemInstance, reach float64) *catalog.DroneEntity {
	p := &ps.Player
	var target *catalog.DroneEntity
	best := reach
	if isHeavy(p) && p.Aim == nil {
		best = -1 // its batteries need an order or someone at the helm
	}
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		d := math.Hypot(dr.X-p.X, dr.Y-p.Y)
		if d > reach || closedTo(ps, dr) || dr.Hunter != nil && dr.Hunter.Veil {
			continue
		}
		if p.Order.Type == "ATTACK" && p.Order.TargetID == dr.ID {
			return dr
		}
		if d <= best && d <= w.sightOf(dr, ps) {
			target, best = dr, d
		}
	}
	return target
}

// sightOf is how far a drone notices a player: further once that player has shot it.
func (w *World) sightOf(dr *catalog.DroneEntity, ps *PlayerSession) float64 {
	if dr.Hunter != nil && !w.mindsLocked(dr, ps) {
		return -1
	}
	return w.sightIn(dr, ps, ps.CurrentSystemID)
}

// sightIn is how far it notices a ship of theirs in a system they may have left.
func (w *World) sightIn(dr *catalog.DroneEntity, ps *PlayerSession, sysID string) float64 {
	sight := dr.AggroRange * ps.effect("droneSight")
	if dr.AlertLeft > 0 && dr.AlertedBy == ps.ID {
		sight *= catalog.Rules.Combat.AlertSight
	}
	if w.inNebulaLocked(sysID) {
		sight *= catalog.Landmarks.Nebula.SightMult
	}
	return sight
}

func (w *World) shootLocked(ps *PlayerSession, inst *SystemInstance, g catalog.Gun, ang float64) {
	p, r := &ps.Player, catalog.Rules.Combat
	speed := r.ShotSpeed[g.Type]
	ps.CombatLeft = combatTimeoutSec
	if g.Magazine > 0 {
		p.Missiles--
	}
	w.nextProjID++
	x, y := gunsAt(p)
	inst.State.Projectiles = append(inst.State.Projectiles, catalog.ProjectileEntity{
		ID: fmt.Sprintf("proj-%d", w.nextProjID), Kind: g.Type, Heavy: isHeavy(p), FromPlayer: true, OwnerID: ps.ID,
		X: x + math.Cos(ang)*14, Y: y + math.Sin(ang)*14,
		VX: math.Cos(ang) * speed, VY: math.Sin(ang) * speed,
		Life: (g.Range / speed) * 1.25, Color: "#5de0d6", Barrels: barrels(g),
		Damage:     g.DPS * g.FireInterval,
		ShieldMult: tune(p, "shieldDamage") * r.ShieldMult[g.Type], HullMult: tune(p, "hullDamage") * r.HullMult[g.Type],
	})
}

// barrels is what a shot says about how many weapons fired it: nothing for one, as most ships have.
func barrels(g catalog.Gun) int {
	if g.Count > 1 {
		return g.Count
	}
	return 0
}

// lanceLocked burns the first drone in line for some seconds' worth of damage, and reports whether it hit.
func (w *World) lanceLocked(ps *PlayerSession, inst *SystemInstance, g catalog.Gun, ang, seconds float64) bool {
	p := &ps.Player
	ps.CombatLeft = combatTimeoutSec
	x, y := gunsAt(p)
	ex, ey := x+math.Cos(ang)*g.Range, y+math.Sin(ang)*g.Range
	hit, best := -1, math.Inf(1)
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		d := math.Hypot(dr.X-x, dr.Y-y)
		if d < best && !dr.Covered && segmentDistance(x, y, ex, ey, dr.X, dr.Y) <= droneHitRadius(dr)+catalog.Rules.Combat.Lance.Width/2 {
			hit, best = i, d
		}
	}
	if hit >= 0 {
		best = math.Min(best, g.Range)
		ex, ey = x+math.Cos(ang)*best, y+math.Sin(ang)*best
		r := catalog.Rules.Combat
		w.hitDroneLocked(inst, hit, ps.ID, g.Type, g.DPS*seconds*batteryShare(isHeavy(p), &inst.State.Drones[hit]), tune(p, "shieldDamage")*r.ShieldMult[g.Type], tune(p, "hullDamage")*r.HullMult[g.Type])
	} else if w.cometHitLocked(inst.State.Star.ID, x, y, ex, ey) {
		cx, cy := w.skySpotLocked()
		best = math.Max(0, math.Hypot(cx-x, cy-y)-catalog.Sky.Comet.Radius)
		ex, ey = x+math.Cos(ang)*best, y+math.Sin(ang)*best
		w.shootCometLocked(ps.ID, g.DPS*seconds)
	}
	inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "lance", X1: x, Y1: y, X2: ex, Y2: ey, Color: "#5de0d6", Barrels: barrels(g)})
	return hit >= 0
}

// hitDroneLocked is damage from a player's weapon, which draws the attention of the whole group.
func (w *World) hitDroneLocked(inst *SystemInstance, idx int, owner string, weapon catalog.WeaponType, amt, shieldMult, hullMult float64) {
	dr := &inst.State.Drones[idx]
	before, weak, sealed := dr.Hull+dr.Shield, 1.0, dr.Sealed
	if dr.Hunter != nil && !dr.Hunter.Double {
		weak = w.weakSpotLocked(dr, owner, weapon)
	}
	dr.Sealed = sealed && !flyingCapital(w.players[owner])
	damageDrone(inst.State.Drones, dr, amt*weak, shieldMult, hullMult, catalog.Rules.Combat.Pierce[weapon])
	dr.Sealed = sealed && dr.Shield > 0
	dealt := before - math.Max(0, dr.Hull) - dr.Shield
	w.recordHitLocked(dr, owner, dealt)
	if dr.Hunter != nil {
		w.hitHunterLocked(dr, owner, dealt, weak)
	}
	for i := range inst.State.Drones {
		if o := &inst.State.Drones[i]; o.AnchorX == dr.AnchorX && o.AnchorY == dr.AnchorY {
			o.AlertLeft, o.AlertedBy = math.Max(o.AlertLeft, catalog.Rules.Combat.AlertSec), owner
		}
	}
	if dr.Hull > 0 {
		return
	}
	killer := w.players[owner]
	if killer != nil {
		if dr.Hunter != nil && dr.Hunter.Double {
			w.pushEvent(killer, "info", "That was only an image of "+dr.Name+".")
		} else if dr.Launched {
			w.pushEvent(killer, "success", dr.Name+" neutralized!")
		} else {
			w.pushEvent(killer, "success", dr.Name+" neutralized! Salvageable wreck drifting nearby.")
		}
	}
	w.destroyDroneLocked(inst, idx, killer)
}

// steerMissile turns a missile towards the nearest drone ahead of it.
func steerMissile(pr *catalog.ProjectileEntity, owner *PlayerSession, drones []catalog.DroneEntity, dt float64) {
	r := catalog.Rules.Combat.Missile
	best, want := r.SeekRange, math.NaN()
	for i := range drones {
		dx, dy := drones[i].X-pr.X, drones[i].Y-pr.Y
		if d := math.Hypot(dx, dy); d <= best && !closedTo(owner, &drones[i]) && (drones[i].Hunter == nil || !drones[i].Hunter.Veil) && dx*pr.VX+dy*pr.VY > 0 {
			best, want = d, math.Atan2(dy, dx)
		}
	}
	if math.IsNaN(want) {
		return
	}
	speed, ang := math.Hypot(pr.VX, pr.VY), math.Atan2(pr.VY, pr.VX)
	ang += clamp(normalizeAngle(want-ang), -r.TurnRate*dt, r.TurnRate*dt)
	pr.VX, pr.VY = math.Cos(ang)*speed, math.Sin(ang)*speed
}

// aimLocked enters combat mode, aims and fires, or leaves it when angle is null. It does nothing
// while docked or in transit, where a late message is no mistake of the player's.
func aimLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		Angle    *float64 `json:"angle"`
		Firing   bool     `json:"firing"`
		TargetID string   `json:"targetId"`
	}
	if json.Unmarshal(raw, &c) != nil || (c.Angle != nil && !isFinite(*c.Angle)) || len(c.TargetID) > maxTargetID {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid aim."}
	}
	ps.Player.Aim = nil
	if c.Angle != nil && ps.Player.DockedStationID == nil && ps.Player.JumpTransit == nil {
		ps.Player.Aim = &catalog.AimState{Angle: math.Remainder(*c.Angle, 2*math.Pi), Firing: c.Firing}
		if isHeavy(&ps.Player) {
			ps.Player.Aim.TargetID = c.TargetID
		}
	}
	return nil
}

// stepDroneBeamLocked charges and fires a drone's beam, and reports whether it is busy with one.
// The beam follows its target, if there still is one, until it locks.
func (w *World) stepDroneBeamLocked(sys *catalog.ActiveSystemState, dr *catalog.DroneEntity, target *catalog.PlayerState, dt float64) bool {
	if dr.Beam == nil {
		return false
	}
	r, before := catalog.DroneTypes[dr.Variant].Beam, dr.Beam.SecLeft
	damage := r.Damage
	if dr.Hunter != nil {
		damage *= dr.Hunter.Harm
	}
	dr.Beam.SecLeft -= dt
	if target != nil && dr.Beam.SecLeft >= r.LockSec {
		dr.Beam.Angle = leadAngle(dr, target, dr.Beam.SecLeft)
		dr.Angle = dr.Beam.Angle
	}
	if before > 0 && dr.Beam.SecLeft <= 0 {
		ex, ey := dr.X+math.Cos(dr.Beam.Angle)*r.Length, dr.Y+math.Sin(dr.Beam.Angle)*r.Length
		for _, ps := range w.players {
			if combatTarget(ps, sys.Star.ID) {
				if hullDistance(&ps.Player, dr.X, dr.Y, ex, ey) <= r.Width/2 {
					w.hitPlayerLocked(ps, damage)
				}
				w.hitWingLocked(ps, dr.X, dr.Y, ex, ey, r.Width/2, damage, true)
			}
		}
		for _, l := range w.leftInFightsLocked()[sys.Star.ID] {
			if s := l.ship(); s != nil && hullDistance(bodyOf(s), dr.X, dr.Y, ex, ey) <= r.Width/2 {
				w.hitLeftLocked(l, damage)
			}
		}
	}
	if dr.Beam.SecLeft <= -0.25 {
		dr.Beam, dr.BeamCooldown = nil, r.CooldownSec
	}
	return true
}

// leadAngle points at where a player will be, so that flying straight on is no escape.
func leadAngle(dr *catalog.DroneEntity, target *catalog.PlayerState, sec float64) float64 {
	return math.Atan2(target.Y-dr.Y+target.VY*sec, target.X-dr.X+target.VX*sec)
}

// hitPlayerLocked is damage from a drone, which also holds back shield recharge.
func (w *World) hitPlayerLocked(ps *PlayerSession, damage float64) {
	if damage <= 0 { // from the image of a hunter
		return
	}
	ps.CombatLeft = combatTimeoutSec
	ps.Player.HitDelay = catalog.Rules.Combat.HitDelaySec
	w.stopSearchLocked(ps)
	if ps.Player.Brace > 0 {
		damage *= catalog.Rules.Combat.Heavy.BraceShare
	}
	damage *= w.nestHarmLocked(ps) * ps.effect("damageTaken")
	if h := w.strongholdInLocked(ps.CurrentSystemID); h != nil && h.State == catalog.StrongholdFight {
		h.soaked[ps.ID] += math.Min(damage, ps.Player.Shield+ps.Player.Hull)
	}
	w.damagePlayerLocked(ps, damage, "Rogue Drone fire")
}

func nearestDrone(sys *catalog.ActiveSystemState, x, y, maxRange float64) int {
	best, bestDist := -1, maxRange
	for i := range sys.Drones {
		if d := math.Hypot(sys.Drones[i].X-x, sys.Drones[i].Y-y); d <= bestDist && !sys.Drones[i].Covered && !sys.Drones[i].Sealed {
			best, bestDist = i, d
		}
	}
	return best
}

// bury remembers a destroyed drone, as good as new, for returnDronesLocked.
func (inst *SystemInstance) bury(d catalog.DroneEntity) {
	d.X, d.Y, d.VX, d.VY = d.AnchorX+d.PatrolRadius, d.AnchorY, 0, 0
	d.Hull, d.Shield, d.HitBy = d.MaxHull, d.MaxShield, nil
	d.Beam, d.BeamCooldown, d.HitDelay, d.AlertLeft, d.MineCooldown, d.DefenceCooldown = nil, 0, 0, 0, 0, 0
	inst.dead = append(inst.dead, d)
}

// destroyDroneLocked replaces a drone with a salvageable wreck, or adds it to one close by, and credits the kill to killer (may be nil).
func (w *World) destroyDroneLocked(inst *SystemInstance, idx int, killer *PlayerSession) {
	dr := inst.State.Drones[idx]
	inst.State.Drones = append(inst.State.Drones[:idx], inst.State.Drones[idx+1:]...)
	if !dr.Visitor {
		inst.bury(dr)
	}
	if dr.Launched { // a carrier makes them without end, so they are worth nothing
		for _, p := range w.players {
			if p.Player.SelectedTargetID != nil && *p.Player.SelectedTargetID == dr.ID {
				p.Player.SelectedTargetID = nil
			}
		}
		return
	}
	w.creditDroneHitsLocked(&dr, inst.State.Star)
	loot := maps.Clone(dr.Loot)
	if loot == nil {
		loot = map[catalog.ResourceID]int{}
	}
	loot[catalog.ResourceDataCombat] += catalog.DroneTypes[dr.Variant].Data
	near := slices.IndexFunc(inst.State.Wrecks, func(wr catalog.WreckEntity) bool {
		return wr.Origin == "drone" && math.Hypot(wr.X-dr.X, wr.Y-dr.Y) <= catalog.Drones.WreckMergeRange
	})
	if near < 0 {
		near = len(inst.State.Wrecks)
		inst.State.Wrecks = append(inst.State.Wrecks, catalog.WreckEntity{
			ID: w.genID("wreck"), Name: dr.Name + " Wreck",
			Origin: "drone", X: dr.X, Y: dr.Y, Cargo: loot, CreatedAt: w.simTime,
		})
	} else {
		wr := &inst.State.Wrecks[near]
		wr.Name, wr.Cargo = "Drone Wreckage", maps.Clone(wr.Cargo)
		for id, n := range loot {
			wr.Cargo[id] += n
		}
	}
	w.hidePartLocked(inst.State.Star, &inst.State.Wrecks[near], &dr)
	wreckID := inst.State.Wrecks[near].ID
	for _, p := range w.players {
		if p.Player.SelectedTargetID != nil && *p.Player.SelectedTargetID == dr.ID {
			id := wreckID
			p.Player.SelectedTargetID = &id
		}
	}
	if killer != nil {
		killer.StatsTracker.DronesDestroyed++
		killer.Dirty = true
		w.creditDroneKillLocked(killer.ID, inst.State.Star.ID)
		for _, mate := range w.matesLocked(killer) {
			if dr.HitBy[mate.ID] > 0 {
				w.creditDroneKillLocked(mate.ID, inst.State.Star.ID)
			}
		}
	}
}

// inCombat is false once docked or in transit: those are legitimate escapes.
func (ps *PlayerSession) inCombat() bool {
	return ps.CombatLeft > 0 && ps.Player.DockedStationID == nil && ps.Player.JumpTransit == nil
}

// stepCombatTimersLocked expires combat and removes ships whose pilots have gone.
func (w *World) stepCombatTimersLocked(ps *PlayerSession, dt float64) {
	ps.CombatLeft = math.Max(0, ps.CombatLeft-dt)
	if ps.Player.DockedStationID != nil || ps.Player.JumpTransit != nil {
		ps.CombatLeft = 0
	}
	if !ps.Online || ps.Connections > 0 {
		return
	}
	// Escaping ends the linger early; more fighting never extends it.
	ps.LingerLeft -= dt
	if ps.LingerLeft <= 0 || ps.Player.DockedStationID != nil || ps.Player.JumpTransit != nil {
		ps.LingerLeft = 0
		ps.Online = false
		w.savePlayerLocked(context.Background(), ps)
	}
}

// combatTarget reports whether drones may target or hit this player in sysID.
func combatTarget(ps *PlayerSession, sysID string) bool {
	return ps.Online && ps.CurrentSystemID == sysID && ps.Player.DockedStationID == nil && ps.Player.JumpTransit == nil
}

func (w *World) stepDronesLocked(inst *SystemInstance, dt float64) {
	sys := &inst.State
	left := w.leftInFightsLocked()[sys.Star.ID]
	for i := range sys.Drones {
		dr := &sys.Drones[i]
		if dr.Covered {
			continue // a closed part of a stronghold holds its fire
		}
		def := catalog.DroneTypes[dr.Variant]
		if dr.Hunter != nil && dr.Hunter.Reach > 0 {
			def.Standoff *= dr.Hunter.Reach
		}
		dr.FireCooldown = math.Max(0, dr.FireCooldown-dt)
		dr.HitDelay = math.Max(0, dr.HitDelay-dt)
		dr.AlertLeft = math.Max(0, dr.AlertLeft-dt)
		if dr.HitDelay == 0 {
			dr.Shield = math.Min(dr.MaxShield, dr.Shield+def.ShieldRegen*dt)
		}
		stepDroneSupport(sys, dr, &def, dt)

		var target *catalog.PlayerState
		var targetPS *PlayerSession
		dist := math.Inf(1)
		for _, ps := range w.players {
			if !combatTarget(ps, sys.Star.ID) {
				continue
			}
			hx, hy := nearestOnHull(&ps.Player, dr.X, dr.Y)
			if d := math.Hypot(hx-dr.X, hy-dr.Y); d <= dist && d <= w.sightOf(dr, ps) {
				target, targetPS, dist = &ps.Player, ps, d
			}
		}
		for _, l := range left {
			s := l.ship()
			if s == nil {
				continue
			}
			body := bodyOf(s)
			hx, hy := nearestOnHull(body, dr.X, dr.Y)
			if d := math.Hypot(hx-dr.X, hy-dr.Y); d <= w.sightIn(dr, l.ps, sys.Star.ID) {
				s.Place.Fight.Left = combatTimeoutSec
				if d <= dist {
					target, targetPS, dist = body, nil, d
				}
			}
		}
		dr.Hunting = target != nil
		if targetPS != nil {
			targetPS.CombatLeft = combatTimeoutSec
		}
		// It always moves against the pilot, so that escorts can't lead it away, but it may aim at one of them.
		aim, far := target, dist
		if targetPS != nil {
			reach := dr.WeaponRange
			if def.Beam != nil {
				reach = def.Beam.Length * 0.9
			}
			if escort := drawnTo(targetPS, dr, reach); escort != nil {
				aim, far = escort, math.Hypot(escort.X-dr.X, escort.Y-dr.Y)
			}
		}
		if dr.Hunter != nil && w.moveHunterLocked(sys, dr, target, dt) {
			continue
		}
		if w.stepDroneBeamLocked(sys, dr, aim, dt) {
			k := math.Min(1, 3.8*dt)
			dr.VX -= dr.VX * k
			dr.VY -= dr.VY * k
			dr.X += dr.VX * dt
			dr.Y += dr.VY * dt
			continue
		}

		if target != nil {
			dvx, dvy := huntVelocity(sys, dr, &def, target, dist, w.simTime)
			k := math.Min(1, 3.8*dt)
			dr.VX += (dvx - dr.VX) * k
			dr.VY += (dvy - dr.VY) * k
			dr.Angle = math.Atan2(aim.Y-dr.Y, aim.X-dr.X)
			if m := def.Mines; m != nil {
				dr.MineCooldown = math.Max(0, dr.MineCooldown-dt)
				if dr.MineCooldown == 0 {
					dr.MineCooldown = m.EverySec
					damage := m.Damage
					if dr.Hunter != nil {
						damage *= dr.Hunter.Harm
					}
					w.nextProjID++
					sys.Projectiles = append(sys.Projectiles, catalog.ProjectileEntity{
						ID: fmt.Sprintf("proj-%d", w.nextProjID), Kind: catalog.ShotMine,
						X: dr.X, Y: dr.Y, Life: m.LifeSec, Color: "#e05a4f", Damage: damage,
					})
				}
			}
			dr.BeamCooldown = math.Max(0, dr.BeamCooldown-dt)
			if beam := def.Beam; beam != nil && dr.BeamCooldown == 0 && far <= beam.Length*0.9 {
				ang := leadAngle(dr, aim, beam.ChargeSec)
				dr.Beam, dr.Angle = &catalog.DroneBeam{Angle: ang, SecLeft: beam.ChargeSec}, ang
			} else if def.DPS > 0 && far <= dr.WeaponRange && dr.FireCooldown <= 0 {
				droneShotSpeed := def.ShotSpeed
				dr.FireCooldown = def.FireInterval
				ang := interceptAngle(dr.X, dr.Y, aim.X, aim.Y, aim.VX, aim.VY, droneShotSpeed)
				shots, each := 1, dr.DPS*dr.FireCooldown
				if dr.Hunter != nil && dr.Hunter.Fan > 0 {
					shots, each = 3, each*dr.Hunter.Fan
				}
				for i := range shots {
					ang := ang + (float64(i)-float64(shots-1)/2)*hunterFanAngle
					w.nextProjID++
					sys.Projectiles = append(sys.Projectiles, catalog.ProjectileEntity{
						ID: fmt.Sprintf("proj-%d", w.nextProjID),
						X:  dr.X + math.Cos(ang)*14, Y: dr.Y + math.Sin(ang)*14,
						VX: math.Cos(ang) * droneShotSpeed, VY: math.Sin(ang) * droneShotSpeed,
						Life: (dr.WeaponRange / droneShotSpeed) * 1.25, Color: "#e05a4f",
						Damage: each,
					})
				}
			}
		} else {
			dx, dy := dr.AnchorX-dr.X, dr.AnchorY-dr.Y
			d := math.Hypot(dx, dy)
			if d == 0 {
				d = 1
			}
			radial := clamp((d-math.Min(dr.PatrolRadius, 82))/30, -1.4, 1.4)
			tx := (dx/d)*radial - (dy/d)*0.6
			ty := (dy/d)*radial + (dx/d)*0.6
			l := math.Hypot(tx, ty)
			if l == 0 {
				l = 1
			}
			k := math.Min(1, 3.5*dt)
			dr.VX += ((tx/l)*dr.Speed*0.42 - dr.VX) * k
			dr.VY += ((ty/l)*dr.Speed*0.42 - dr.VY) * k
			dr.Angle = math.Atan2(dr.VY, dr.VX)
		}
		dr.X += dr.VX * dt
		dr.Y += dr.VY * dt
	}
}

// stepDroneSupport repairs the most damaged drone in reach, and shoots down a missile.
func stepDroneSupport(sys *catalog.ActiveSystemState, dr *catalog.DroneEntity, def *catalog.DroneDef, dt float64) {
	if r := def.Repair; r != nil {
		var worst *catalog.DroneEntity
		share := 1.0
		for i := range sys.Drones {
			o := &sys.Drones[i]
			if s := o.Hull / o.MaxHull; o.ID != dr.ID && s < share && !catalog.DroneTypes[o.Variant].Fixed && math.Hypot(o.X-dr.X, o.Y-dr.Y) <= r.Range {
				worst, share = o, s
			}
		}
		if worst != nil {
			worst.Hull = math.Min(worst.MaxHull, worst.Hull+r.HullPerSec*dt)
			sys.Beams = append(sys.Beams, catalog.BeamEffect{Kind: "repair", X1: dr.X, Y1: dr.Y, X2: worst.X, Y2: worst.Y, Color: "#8fd694"})
		}
	}
	if r := def.PointDefence; r != nil {
		dr.DefenceCooldown = math.Max(0, dr.DefenceCooldown-dt)
		if dr.DefenceCooldown > 0 {
			return
		}
		for i, pr := range sys.Projectiles {
			if pr.FromPlayer && pr.Kind == catalog.WeaponMissiles && math.Hypot(pr.X-dr.X, pr.Y-dr.Y) <= r.Range {
				dr.DefenceCooldown = r.EverySec
				sys.Beams = append(sys.Beams, catalog.BeamEffect{Kind: "laser", X1: dr.X, Y1: dr.Y, X2: pr.X, Y2: pr.Y, Color: "#e05a4f"})
				sys.Projectiles = slices.Delete(sys.Projectiles, i, i+1)
				return
			}
		}
	}
}

// leadOf is the drone of its group that another one hides behind: a Warden, or for a Snare the strongest that is
// stronger than itself. It is nil if there is none.
func leadOf(sys *catalog.ActiveSystemState, dr *catalog.DroneEntity, def *catalog.DroneDef) *catalog.DroneEntity {
	var lead *catalog.DroneEntity
	most := dr.MaxHull + dr.MaxShield
	for i := range sys.Drones {
		o := &sys.Drones[i]
		if o.AnchorX != dr.AnchorX || o.AnchorY != dr.AnchorY {
			continue
		}
		if def.Hold == nil {
			if catalog.DroneTypes[o.Variant].Ward != nil {
				return o
			}
		} else if s := o.MaxHull + o.MaxShield; s > most {
			lead, most = o, s
		}
	}
	return lead
}

// huntVelocity is where a drone wants to go while it hunts a player whose hull is dist away.
func huntVelocity(sys *catalog.ActiveSystemState, dr *catalog.DroneEntity, def *catalog.DroneDef, target *catalog.PlayerState, dist, now float64) (float64, float64) {
	d := math.Max(1, dist)
	hx, hy := nearestOnHull(target, dr.X, dr.Y)
	ux, uy := (hx-dr.X)/d, (hy-dr.Y)/d
	side := 1.0
	if dr.Slot%2 == 1 {
		side = -1
	}
	goTo := func(x, y float64) (float64, float64) {
		gx, gy := x-dr.X, y-dr.Y
		g := math.Max(1, math.Hypot(gx, gy))
		speed := math.Min(dr.Speed, g*3)
		return gx / g * speed, gy / g * speed
	}
	switch def.Move {
	case catalog.MoveSurround:
		a := float64(dr.Slot)*math.Pi/3 + now*0.6
		// Round a long ship the circle is stretched along the hull.
		along := catalog.Hulls[target.HullID].HitLine * math.Cos(a-target.Angle)
		return goTo(target.X+math.Cos(a)*def.Standoff+math.Cos(target.Angle)*along, target.Y+math.Sin(a)*def.Standoff+math.Sin(target.Angle)*along)
	case catalog.MoveCircuit:
		a := math.Atan2(dr.Y-dr.AnchorY, dr.X-dr.AnchorX) + side*0.5
		return goTo(dr.AnchorX+math.Cos(a)*def.Standoff, dr.AnchorY+math.Sin(a)*def.Standoff)
	case catalog.MoveSupport:
		if lead := leadOf(sys, dr, def); lead != nil {
			wx, wy := lead.X-target.X, lead.Y-target.Y
			l := math.Max(1, math.Hypot(wx, wy))
			wx, wy = wx/l, wy/l
			back := catalog.Drones.CoverDistance
			if def.Hold != nil {
				back = def.Hold.Behind
			}
			return goTo(lead.X+wx*back-wy*side*40, lead.Y+wy*back+wx*side*40)
		}
	}
	if d > def.Standoff+26 {
		return ux * dr.Speed, uy * dr.Speed
	}
	if d < def.Standoff-30 {
		return -ux * dr.Speed * 0.65, -uy * dr.Speed * 0.65
	}
	// Weave from side to side, so that shots have to be aimed.
	strafe := dr.Speed * catalog.Rules.Combat.DroneStrafeShare
	if dr.Hunter != nil && dr.Hunter.Dance > 0 {
		strafe *= dr.Hunter.Dance
		now *= dr.Hunter.Dance
	}
	if math.Sin(now*1.3+dr.AnchorX+float64(dr.Slot)*2) < 0 {
		strafe = -strafe
	}
	return -uy * strafe, ux * strafe
}

func (w *World) stepSystemProjectiles(inst *SystemInstance, dt float64) {
	if len(inst.State.Projectiles) == 0 {
		return
	}
	left := w.leftInFightsLocked()[inst.State.Star.ID]
	rem := inst.State.Projectiles[:0]
	for _, pr := range inst.State.Projectiles {
		if pr.Kind == catalog.WeaponMissiles {
			steerMissile(&pr, w.players[pr.OwnerID], inst.State.Drones, dt)
		}
		ox, oy := pr.X, pr.Y
		pr.X += pr.VX * dt
		pr.Y += pr.VY * dt
		pr.Life -= dt
		if pr.Life <= 0 {
			continue
		}
		hit := false
		if pr.FromPlayer {
			for i := range inst.State.Drones {
				dr := &inst.State.Drones[i]
				if dr.Covered || segmentDistance(ox, oy, pr.X, pr.Y, dr.X, dr.Y) > droneHitRadius(dr) {
					continue
				}
				hit = true
				if pr.Kind != catalog.WeaponMissiles {
					w.hitDroneLocked(inst, i, pr.OwnerID, pr.Kind, pr.Damage*batteryShare(pr.Heavy, dr), pr.ShieldMult, pr.HullMult)
					break
				}
				x, y, blast := dr.X, dr.Y, catalog.Rules.Combat.Missile
				for j := len(inst.State.Drones) - 1; j >= 0; j-- {
					if j == i {
						w.hitDroneLocked(inst, j, pr.OwnerID, pr.Kind, pr.Damage*batteryShare(pr.Heavy, dr), pr.ShieldMult, pr.HullMult)
					} else if o := &inst.State.Drones[j]; math.Hypot(o.X-x, o.Y-y) <= blast.BlastRadius {
						w.hitDroneLocked(inst, j, pr.OwnerID, pr.Kind, pr.Damage*blast.BlastShare*batteryShare(pr.Heavy, o), pr.ShieldMult, pr.HullMult)
					}
				}
				break
			}
			if !hit && w.cometHitLocked(inst.State.Star.ID, ox, oy, pr.X, pr.Y) {
				hit = true
				w.shootCometLocked(pr.OwnerID, pr.Damage)
			}
		} else if pr.Kind == catalog.ShotMine {
			hit = w.stepMineLocked(inst, pr, left)
		} else {
			for _, ps := range w.players {
				if !combatTarget(ps, inst.State.Star.ID) {
					continue
				}
				if hullDistance(&ps.Player, ox, oy, pr.X, pr.Y) <= catalog.Hulls[ps.Player.HullID].HitRadius {
					hit = true
					w.hitPlayerLocked(ps, pr.Damage)
					break
				}
				if w.hitWingLocked(ps, ox, oy, pr.X, pr.Y, wingHitRadius, pr.Damage, false) {
					hit = true
					break
				}
			}
			for _, l := range left {
				if s := l.ship(); !hit && s != nil && hullDistance(bodyOf(s), ox, oy, pr.X, pr.Y) <= catalog.Hulls[s.Chassis].HitRadius {
					hit = true
					w.hitLeftLocked(l, pr.Damage)
				}
			}
		}
		if !hit {
			rem = append(rem, pr)
		}
	}
	inst.State.Projectiles = rem
}

// stepMineLocked sets off a mine that has armed, if a player or a ship left in a fight is near, and reports whether it did.
func (w *World) stepMineLocked(inst *SystemInstance, pr catalog.ProjectileEntity, left []leftShip) bool {
	m, hit := mineRules, false
	if pr.Life > m.LifeSec-m.ArmSec {
		return false
	}
	for _, ps := range w.players {
		if combatTarget(ps, inst.State.Star.ID) && hullDistance(&ps.Player, pr.X, pr.Y, pr.X, pr.Y) <= m.Radius {
			hit = true
			w.hitPlayerLocked(ps, pr.Damage)
		}
	}
	for _, l := range left {
		if s := l.ship(); s != nil && hullDistance(bodyOf(s), pr.X, pr.Y, pr.X, pr.Y) <= m.Radius {
			hit = true
			w.hitLeftLocked(l, pr.Damage)
		}
	}
	return hit
}

// stepSystemDefensesLocked runs outpost batteries, station shield regen and station turrets.
func (w *World) stepSystemDefensesLocked(inst *SystemInstance, dt float64) {
	sys := &inst.State
	fire := func(x, y, dps, rng float64, color string, owner *PlayerSession, wreck bool) {
		idx := nearestDrone(sys, x, y, rng)
		if idx < 0 || dps <= 0 {
			return
		}
		dr := &sys.Drones[idx]
		damageDrone(sys.Drones, dr, dps*dt, 1, 1, catalog.Rules.Combat.TurretPierce)
		sys.Beams = append(sys.Beams, catalog.BeamEffect{Kind: "laser", X1: x, Y1: y, X2: dr.X, Y2: dr.Y, Color: color})
		if dr.Hull > 0 {
			return
		}
		if owner != nil {
			w.pushEvent(owner, "success", dr.Name+" neutralized by orbital defense!")
		}
		dr.Launched = dr.Launched || !wreck && len(dr.HitBy) == 0
		w.destroyDroneLocked(inst, idx, owner)
	}

	for _, pl := range sys.Planets {
		w.holdingsOnLocked(pl.ID, func(owner *PlayerSession, op *catalog.OutpostState) {
			x, y := math.Cos(pl.OrbitAngle)*pl.OrbitRadius, math.Sin(pl.OrbitAngle)*pl.OrbitRadius
			if great := op.Project.Works(); great.Damage > 0 {
				fire(x, y, great.Damage, great.Range, "#b79bff", w.players[owner.ID], !isNPC(owner.ID))
			}
			if op.DefenseLevel <= 0 {
				return
			}
			r, lvl := catalog.Rules.Outpost, float64(min(op.DefenseLevel, catalog.OutpostUpgradeMaxLevel(catalog.UpgradeDefense)))
			// An NPC's turrets leave a wreck only if a pilot helped, so nobody can wait there to be fed.
			fire(x, y,
				lvl*r.TurretDpsPerDefenseLevel*w.standingLocked(op.SystemID, op.ID), r.TurretBaseRange+lvl*r.TurretRangePerDefenseLevel, "#4cc9c0", w.players[owner.ID], !isNPC(owner.ID))
		})
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.SystemID != sys.Star.ID {
			continue
		}
		if st.Shield < st.MaxShield {
			st.Shield = math.Min(st.MaxShield, st.Shield+st.MaxShield*catalog.Rules.Structure.ShieldRegenShare*dt)
		}
		if dps := st.TurretDPS * w.standingLocked(st.SystemID, st.ID); dps > 0 {
			fire(st.X, st.Y, dps, catalog.Rules.Structure.TurretRange, "#e5a445", w.players[st.OwnerID], true)
		}
	}
}

// damagePlayerLocked applies damage and reports whether it destroyed the ship.
func (w *World) damagePlayerLocked(ps *PlayerSession, amt float64, source string) bool {
	p := &ps.Player
	if p.Shield > 0 {
		a := math.Min(p.Shield, amt)
		p.Shield -= a
		amt -= a
	}
	p.Hull -= amt
	if p.Hull > 0 {
		return false
	}
	w.destroyPlayerShipLocked(ps, source)
	return true
}

func (w *World) destroyPlayerShipLocked(ps *PlayerSession, source string) {
	ctx := context.Background()
	p := &ps.Player
	lostIn := w.stars[ps.CurrentSystemID]
	policy, ok := catalog.InsurancePolicies[p.InsuranceTier]
	if !ok {
		policy = catalog.InsurancePolicies[catalog.InsuranceNone]
	}
	inCore := lostIn.Security == catalog.SecurityCore
	w.dropSettlersLocked(ps)
	if !inCore {
		w.losePassengersLocked(ps)
	}

	if !inCore {
		w.spillCargoLocked(ps, lostIn.ID, p.X, p.Y, p.Cargo)
		p.Cargo = make(map[catalog.ResourceID]int)
	}

	if e := ps.Expedition; e != nil && len(e.Crew) > 0 {
		if e.UntilMs == 0 {
			planet.Strand(e)
			w.leaveCrewLocked(ps)
		}
	} else if e != nil {
		ps.Expedition = nil
		w.pushEvent(ps, "warn", "Your rover and its haul were left behind.")
	}
	if isHeavy(p) && !inCore {
		w.crippleLocked(ps, source)
		w.saveSystemDeltaLocked(ctx, lostIn.ID)
		w.savePlayerLocked(ctx, ps)
		return
	}
	home := w.stars[catalog.CoreHomeSystemID]
	station := w.ensureSystem(home.ID).State.Stations[0]
	pay, lost := insurancePayout(p, w.computeStats(ps).TotalAssetValue), p.HullID
	covered := policy.CoversDistance(lostIn.DistanceLY)
	kind, said := "", ""
	switch {
	case inCore:
		kind, said = "warn", fmt.Sprintf("Hull critical in Core (%s). Emergency Core Tow recovered your ship & cargo.", source)
	case covered && (policy.PremiumRate == 0 || p.InsuredFor == 0):
		// The free tow, or a policy from when they gave back the whole ship.
		kind, said = "warn", fmt.Sprintf("Ship destroyed in %s (%s)! %s reprinted your hull & fittings. Cargo left in your wreck!",
			lostIn.Name, source, policy.Name)
		p.InsuranceTier = catalog.InsuranceNone
	case covered && pay == 0: // only a Vesper without parts, which is not lost
		loseShip(p)
		kind, said = "warn", fmt.Sprintf("Ship destroyed in %s (%s)! It had no value, so you keep your %s. Cargo left in your wreck!",
			lostIn.Name, source, policy.Name)
	case covered && p.ClaimWaits[lost] > 0:
		// Losing ships must not become a trade, so a second one of a kind only gives back the premium.
		paid := premium(policy, p.InsuredFor)
		p.InsuranceTier, p.InsuredFor = catalog.InsuranceNone, 0
		loseShip(p)
		p.Credits += paid
		w.recordLedger(ctx, "insurance_refund", moveEntries("npc:insurance", "player:"+ps.ID, "credits", paid))
		kind, said = "danger", fmt.Sprintf("Ship destroyed in %s (%s)! Insurance already paid for a %s today, so %s gave you back its price of %d cr. Cargo left in your wreck!",
			lostIn.Name, source, catalog.Hulls[lost].Name, policy.Name, paid)
	case covered:
		p.InsuranceTier, p.InsuredFor, p.ClaimWaits[lost] = catalog.InsuranceNone, 0, catalog.Rules.Insurance.ClaimHours*3600
		loseShip(p)
		p.Credits += pay
		w.recordLedger(ctx, "insurance_payout", moveEntries("npc:insurance", "player:"+ps.ID, "credits", pay))
		kind, said = "warn", fmt.Sprintf("Ship destroyed in %s (%s)! %s paid you %d cr. Cargo left in your wreck!",
			lostIn.Name, source, policy.Name, pay)
	default:
		loseShip(p)
		kind, said = "danger", fmt.Sprintf("Uninsured hull loss in %s (%s)! Your ship and its fittings are lost. Your cargo wreck remains out in %s.",
			lostIn.Name, source, lostIn.Name)
	}

	if inCore {
		w.wakeAtHomeLocked(ps)
	} else if woke := w.wakeAboardLocked(ps); woke != "" {
		said += woke
	} else {
		w.wakeAtHomeLocked(ps)
		said += fmt.Sprintf(" You are in your %s at %s.", catalog.Hulls[p.HullID].Name, station.Name)
	}
	w.pushEvent(ps, kind, said)

	// Persist both sides together so a restart cannot duplicate or lose the cargo.
	w.saveSystemDeltaLocked(ctx, lostIn.ID)
	w.savePlayerLocked(ctx, ps)
}

// spillCargoLocked leaves the cargo of a lost ship where it was as a wreck, less what Shielded Holds save. The wreck keeps the map.
func (w *World) spillCargoLocked(ps *PlayerSession, sysID string, x, y float64, cargo map[catalog.ResourceID]int) {
	w.saveCargoLocked(ps, cargo)
	if len(cargo) == 0 {
		return
	}
	inst := w.ensureSystem(sysID)
	inst.State.Wrecks = append(inst.State.Wrecks, catalog.WreckEntity{
		ID: w.genID("wreck-player"), Name: playerWreckName(ps.Callsign),
		Origin: "player", X: x, Y: y, Cargo: cargo, CreatedAt: w.simTime,
	})
	var lost []store.LedgerEntry
	for _, rid := range slices.Sorted(maps.Keys(cargo)) {
		lost = append(lost, moveEntries("player:"+ps.ID, "world:salvage", string(rid), int64(cargo[rid]))...)
	}
	w.recordLedger(context.Background(), "ship_lost", lost)
}

// wakeAtHomeLocked puts a pilot who lost a fight back at Cradle.
func (w *World) wakeAtHomeLocked(ps *PlayerSession) {
	p := &ps.Player
	station := w.ensureSystem(catalog.CoreHomeSystemID).State.Stations[0]
	ps.CurrentSystemID = catalog.CoreHomeSystemID
	w.meetCrewLocked(ps)
	id := station.ID
	p.DockedStationID = &id
	p.X, p.Y = station.X, station.Y
	stats := w.computeStats(ps)
	p.Hull, p.Shield, p.Fuel = stats.MaxHull, stats.MaxShield, min(max(p.Fuel, stats.MaxFuel*0.5), stats.MaxFuel)
	outOfFight(ps)
}

func outOfFight(ps *PlayerSession) {
	p := &ps.Player
	p.VX, p.VY = 0, 0
	p.Order = catalog.ShipOrder{Type: "IDLE"}
	p.JumpSpool, p.JumpTransit, p.SelectedTargetID = nil, nil, nil
	p.EmergenceFlash, p.HazardDamageRate, p.AmbushRisk, p.AmbushIn = 0, 0, 0, 0
	p.Notice, p.NoticeIn, p.SalvageSec = 0, 0, 0
	p.Aim, p.WeaponHeat, p.Overheated, p.HitDelay, p.LanceFocus = nil, 0, false, 0, 0
	ps.CombatLeft = 0
	standDown(p)
}

// quoteInsurance is what a policy costs now, and the ship value it will cover. What was paid for the
// same policy counts towards a bigger one. It mirrors quoteInsurance in src/sim-core/queries.ts.
func quoteInsurance(p *catalog.PlayerState, pol catalog.InsurancePolicyDef, value int64) (cost, insured int64) {
	if pol.PremiumRate == 0 {
		return 0, 0
	}
	if p.InsuranceTier != pol.ID {
		return premium(pol, value), value
	}
	insured = max(value, p.InsuredFor)
	return premium(pol, insured) - premium(pol, p.InsuredFor), insured
}

// premium is what cover for a ship value costs.
func premium(pol catalog.InsurancePolicyDef, value int64) int64 {
	return int64(math.Round(float64(value) * pol.PremiumRate))
}

// insurancePayout is a share of the ship's value, up to the value that was insured.
func insurancePayout(p *catalog.PlayerState, value int64) int64 {
	return int64(math.Floor(float64(min(value, p.InsuredFor)) * catalog.Rules.Insurance.PayShare))
}

// loseShip permanently removes the ship flown and everything fitted to it. The pilot wakes in the free
// Vesper, with what is fitted to that. Other ships and spares are kept.
// A policy goes with its ship, but the Vesper keeps the one it has.
func loseShip(p *catalog.PlayerState) {
	ship := p.Flown()
	if ship.Chassis == catalog.HullVesper {
		*ship = newShip(ship.ID, catalog.HullVesper)
		p.Tuning = map[string]string{}
	} else {
		lost := ship.ID
		p.Ships = slices.DeleteFunc(p.Ships, func(s catalog.Ship) bool { return s.ID == lost })
		vesper := p.ShipOf(catalog.HullVesper)
		p.ShipID, p.Tuning, vesper.Tuning, vesper.Damage = vesper.ID, vesper.Tuning, nil, 0
		leaveHangar(p, vesper.ID)
		takePolicy(p, vesper)
		if p.Tuning == nil {
			p.Tuning = map[string]string{}
		}
	}
	syncOwned(p)
}

func hazardSource(star catalog.StarSystemDef) string {
	return strings.Replace(string(star.HazardType), "_", " ", 1) + " hazard"
}
