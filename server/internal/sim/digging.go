package sim

import (
	"encoding/json"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Mining by hand, in two ways. With "crack" the pilot keeps the laser on bright spots that run along
// the veins, watches the heat, and cracks a core with one well-timed tap. With "break" they fly round
// the asteroid, burn its weak spots, and pick up what drifts away. Both take ore from the same vein as
// plain mining. What lies in pieces still counts as the vein's until somebody picks it up, so nothing is lost.

const (
	digSalt    int32 = 21319
	digViewSec       = 0.1
	// A client says again where its laser points, at least this often.
	laserHeldSec = 2.5
	// Less ore than this is not worth a core of its own.
	crumb = 0.2
)

// dig is the work of one pilot on one asteroid. It is not saved: after a restart it begins anew.
type dig struct {
	catalog.DigState
	rng    *prng.SeededRng
	viewIn float64
	nextID int

	held     float64 // seconds the aim stays good
	aimR     float64 // in radii of the asteroid
	aimAngle float64
	atX, atY float64 // where the laser is, as it follows the aim

	part, core float64 // ore left to dig before the core, and in the core
	pieces     int
	size       float64 // of the portion, 1 for a whole one
	again      float64 // seconds until the asteroid can be broken again
}

// digSpeed is how fast a ship flies under its pilot's hand: slowly among the pieces, unless it is being shot at.
func (ps *PlayerSession) digSpeed(top float64) float64 {
	if d := ps.dig; d != nil && d.Near && ps.Player.Order.Way == catalog.DigBreak && ps.Player.HitDelay == 0 {
		return math.Min(top, catalog.Rules.Digging.Break.MaxSpeed)
	}
	return top
}

func aimLaserLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		On       bool    `json:"on"`
		Distance float64 `json:"distance"`
		Angle    float64 `json:"angle"`
	}
	if json.Unmarshal(raw, &c) != nil || !isFinite(c.Angle) || !isFinite(c.Distance) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid aim."}
	}
	if d := ps.dig; d != nil {
		d.held, d.aimR, d.aimAngle = 0, clamp(c.Distance, 0, 1), math.Remainder(c.Angle, 2*math.Pi)
		if c.On {
			d.held = laserHeldSec
		}
	}
	return nil
}

// stepDigLocked does a moment of mining by hand, and flies the ship where its pilot does not.
func (w *World) stepDigLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, dt float64) {
	p := &ps.Player
	i := slices.IndexFunc(inst.State.Asteroids, func(a catalog.AsteroidNode) bool { return a.ID == p.Order.TargetID })
	if i < 0 || stats.MiningYieldPerSec <= 0 {
		w.endDigLocked(ps)
		return
	}
	ast := &inst.State.Asteroids[i]
	d := ps.dig
	if d == nil || d.TargetID != ast.ID || d.Way != p.Order.Way {
		at := int32(math.Mod(w.simTime*20, 1<<30))
		d = &dig{DigState: catalog.DigState{TargetID: ast.ID, Way: p.Order.Way}, rng: prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, at, int32(hashShipID(ps.ID)), digSalt))}
		ps.dig = d
		if ps.minedLast != ast.ID {
			ps.minedLast, p.MiningRemainder = ast.ID, 0
		}
		if d.Way == catalog.DigCrack {
			d.openVeins()
			d.part, d.core = portions(d.Way, ast, stats, float64(ast.Amount)-p.MiningRemainder)
		}
	}
	d.T += dt
	d.held = math.Max(0, d.held-dt)
	if w.cargoFitLocked(ps, ast.ResourceID) == 0 {
		w.endDigLocked(ps)
		w.pushEvent(ps, "warn", "Cargo hold full.")
		return
	}
	near := math.Hypot(ast.X-p.X, ast.Y-p.Y) <= stats.MiningRange
	if d.Way == catalog.DigBreak {
		near = d.Near
	}
	if near {
		risk := dt
		if catalog.Resources[ast.ResourceID].Hidden {
			risk *= catalog.Rules.DeepVeins.AmbushMult
		}
		w.raiseAmbushRiskLocked(ps, inst.State.Star, risk)
	}
	var won float64
	if d.Way == catalog.DigCrack {
		won = d.stepCrack(ps, inst, ast, stats, dt)
	} else {
		won = d.stepBreak(ps, inst, ast, stats, dt)
	}
	if ps.Player.Order.Type != "MINE" {
		w.endDigLocked(ps)
		return
	}
	if w.takeOreLocked(ps, inst, i, won) {
		w.endDigLocked(ps)
		return
	}
	if d.viewIn -= dt; d.viewIn <= 0 || p.Dig == nil {
		d.viewIn += digViewSec
		p.Dig = d.view()
	}
}

func (w *World) endDigLocked(ps *PlayerSession) {
	ps.dig, ps.Player.Dig, ps.Player.Order = nil, nil, catalog.ShipOrder{Type: "IDLE"}
}

// takeOreLocked puts ore in the hold, in whole units, and reports whether the asteroid is used up.
func (w *World) takeOreLocked(ps *PlayerSession, inst *SystemInstance, i int, ore float64) bool {
	p := &ps.Player
	p.MiningRemainder += ore
	whole := int(math.Floor(p.MiningRemainder + 1e-6))
	if whole < 1 {
		return false
	}
	p.MiningRemainder = math.Max(0, p.MiningRemainder-float64(whole))
	return w.mineAsteroidLocked(ps, inst, i, min(whole, w.cargoFitLocked(ps, inst.State.Asteroids[i].ResourceID)))
}

// portions are how much ore comes loose next, and how much of that is in the core: less when the vein is nearly empty.
func portions(way string, ast *catalog.AsteroidNode, stats catalog.ComputedShipStats, have float64) (part, core float64) {
	r := &catalog.Rules.Digging
	speed := stats.MiningYieldPerSec * miningSpeed(ast.ResourceID)
	if way == catalog.DigBreak {
		speed *= r.Break.Share
	}
	part, core = r.PartSec*speed, r.CoreSec*speed
	if catalog.Resources[ast.ResourceID].Hidden {
		core *= r.HiddenCore
	}
	share := math.Max(0, have) / (part + core)
	// What would be left for a little portion of its own comes along, as flying round for it takes as long as for a whole one.
	if share > 1 && (way != catalog.DigBreak || share > 1+r.Break.Rest) {
		share = 1
	}
	return part * share, core * share
}

// view is what the client is told, rounded to what can be seen.
func (d *dig) view() *catalog.DigState {
	v := d.DigState
	v.T, v.Turn, v.Heat, v.Cut, v.Ring = roundTo(v.T, 1000), roundTo(v.Turn, 1000), roundTo(v.Heat, 100), roundTo(v.Cut, 10), roundTo(v.Ring, 1000)
	v.Rocks = slices.Clone(v.Rocks)
	for i := range v.Rocks {
		k := &v.Rocks[i]
		k.X, k.Y, k.VX, k.VY, k.Turn = roundTo(k.X, 10), roundTo(k.Y, 10), roundTo(k.VX, 10), roundTo(k.VY, 10), roundTo(k.Turn, 100)
		k.Weak = slices.Clone(k.Weak)
		if k.Weak == nil {
			k.Weak = []catalog.DigWeak{}
		}
		for j := range k.Weak {
			k.Weak[j].Left = roundTo(k.Weak[j].Left, 100)
		}
	}
	v.Bits = slices.Clone(v.Bits)
	for i := range v.Bits {
		b := &v.Bits[i]
		b.X, b.Y, b.VX, b.VY, b.Left = roundTo(b.X, 10), roundTo(b.Y, 10), roundTo(b.VX, 10), roundTo(b.VY, 10), roundTo(b.Left, 10)
	}
	return &v
}

// Aim and crack

func (d *dig) openVeins() {
	rng := d.rng
	d.Veins = nil
	for i := range 3 {
		a := float64(i)/3*2*math.Pi + rng.Range(-0.3, 0.3)
		v := catalog.DigVein{At: roundTo(rng.Range(0, 1), 1000), Speed: roundTo(rng.Range(0.16, 0.24), 1000), Points: [][2]float64{{0.18, roundTo(a+0.5, 1000)}}}
		for k := 1; k < 6; k++ {
			v.Points = append(v.Points, [2]float64{0.18 + float64(k)*0.13, roundTo(a+math.Sin(float64(k)*1.1+float64(i))*0.35, 1000)})
		}
		d.Veins = append(d.Veins, v)
	}
	if d.Spin = roundTo(rng.Range(0.1, 0.17), 1000); rng.Chance(0.5) {
		d.Spin = -d.Spin
	}
	d.Core, d.Ring = false, 0
}

// spotOn is where the bright spot of a vein is, before the asteroid's turn. `spotOn` in
// src/client-view/dig-view.ts must give the same.
func spotOn(v *catalog.DigVein, t float64) (r, angle float64) {
	s := math.Mod(v.At+v.Speed*t, 2)
	u := (1 - math.Abs(1-s)) * float64(len(v.Points)-1)
	i := min(len(v.Points)-2, int(u))
	f := u - float64(i)
	a, b := v.Points[i], v.Points[i+1]
	return a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f
}

func (d *dig) stepCrack(ps *PlayerSession, inst *SystemInstance, ast *catalog.AsteroidNode, stats catalog.ComputedShipStats, dt float64) float64 {
	p, r := &ps.Player, &catalog.Rules.Digging.Crack
	// The ship lies still below the asteroid, out of the way of the finger.
	hold := math.Min(ast.Radius+30, stats.MiningRange*0.6)
	if steerTowards(p, ast.X, ast.Y+hold, 5, dt, stats) {
		p.Angle = normalizeAngle(p.Angle + normalizeAngle(math.Atan2(ast.Y-p.Y, ast.X-p.X)-p.Angle)*math.Min(1, stats.TurnRate*dt))
	}
	d.Turn = normalizeAngle(d.Turn + d.Spin*dt)
	d.OnVein = false
	if math.Hypot(ast.X-p.X, ast.Y-p.Y) > stats.MiningRange {
		return 0
	}
	if d.Core {
		if d.Ring -= dt * r.RingSpeed; d.Ring < -r.RingLate*r.RingSpeed {
			return d.openCore(p, ast, stats, false)
		}
		d.Heat = math.Max(0, d.Heat-dt/r.CoolSec)
		return 0
	}
	if d.Cut > 0 {
		d.Cut = math.Max(0, d.Cut-dt)
		d.Heat = d.Cut / r.CutSec
		return 0
	}
	// Without a finger on it, the laser works as in plain mining.
	x, y, mult := math.Sin(d.T*0.7)*0.25, 0.45, 1.0
	if d.held > 0 {
		x, y, mult = math.Cos(d.aimAngle)*d.aimR, math.Sin(d.aimAngle)*d.aimR, r.HoldMult
	}
	k := math.Min(1, dt*18)
	d.atX, d.atY = d.atX+(x-d.atX)*k, d.atY+(y-d.atY)*k
	if d.held > 0 {
		for i := range d.Veins {
			sr, sa := spotOn(&d.Veins[i], d.T)
			if math.Hypot(math.Cos(sa+d.Turn)*sr-d.atX, math.Sin(sa+d.Turn)*sr-d.atY) <= r.SpotReach {
				d.OnVein, mult = true, r.VeinMult
			}
		}
		if d.OnVein {
			d.Heat += dt / r.VeinHeatSec
		} else {
			d.Heat += dt / r.HeatSec
		}
		if d.Heat >= 1 {
			d.Heat, d.Cut = 1, r.CutSec
		}
	} else {
		d.Heat = math.Max(0, d.Heat-dt/r.CoolSec)
	}
	inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "mining", X1: p.X, Y1: p.Y, X2: ast.X + d.atX*ast.Radius, Y2: ast.Y + d.atY*ast.Radius, Color: catalog.Resources[ast.ResourceID].Color})
	won := math.Min(d.part, stats.MiningYieldPerSec*miningSpeed(ast.ResourceID)*mult*dt)
	if d.part -= won; d.part <= 1e-6 {
		d.Core, d.Ring, d.held = true, r.RingFrom, 0
	}
	return won
}

// openCore takes the core, all of it after a good tap, and looks for the next one.
func (d *dig) openCore(p *catalog.PlayerState, ast *catalog.AsteroidNode, stats catalog.ComputedShipStats, good bool) float64 {
	won := d.core
	d.Cores++
	if good {
		d.Cracks++
	} else {
		won *= catalog.Rules.Digging.Crack.MissShare
	}
	left := float64(ast.Amount) - p.MiningRemainder - won
	if left < crumb {
		won, left = won+math.Max(0, left), 0
	}
	d.openVeins()
	d.part, d.core = portions(d.Way, ast, stats, left)
	return won
}

// crackCoreLocked is a tap on the core. The client says how large the ring was when the finger came down,
// which the server saw a moment ago, so that a slow connection costs nobody their core.
func (w *World) crackCoreLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, raw json.RawMessage) *CmdError {
	var c struct {
		Ring float64 `json:"ring"`
	}
	if json.Unmarshal(raw, &c) != nil || !isFinite(c.Ring) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid tap."}
	}
	d, r := ps.dig, &catalog.Rules.Digging.Crack
	i := slices.IndexFunc(inst.State.Asteroids, func(a catalog.AsteroidNode) bool { return d != nil && a.ID == d.TargetID })
	if i < 0 || !d.Core || ps.Player.Order.Way != catalog.DigCrack {
		return nil // it came too late
	}
	good := math.Abs(c.Ring-r.RingAt) <= r.RingOff && c.Ring >= d.Ring-0.1 && c.Ring-d.Ring <= r.RingLate*r.RingSpeed
	won := d.openCore(&ps.Player, &inst.State.Asteroids[i], stats, good)
	d.viewIn = 0
	if w.takeOreLocked(ps, inst, i, won) {
		w.endDigLocked(ps)
	}
	ps.Dirty = true
	return nil
}

// Break and chase

// openRock gives an asteroid its weak spots, with what its pieces will hold.
// The last crumb of a vein needs no breaking, so it is given at once.
func (d *dig) openRock(p *catalog.PlayerState, ast *catalog.AsteroidNode, stats catalog.ComputedShipStats) float64 {
	r := &catalog.Rules.Digging
	loose := 0.0
	for _, k := range d.Rocks {
		loose += k.Ore
	}
	for _, b := range d.Bits {
		loose += b.Ore
	}
	have := float64(ast.Amount) - loose - p.MiningRemainder
	if have < crumb {
		if loose == 0 {
			return math.Max(0, have)
		}
		return 0
	}
	d.part, d.core = portions(d.Way, ast, stats, have)
	// A small portion, such as all of a vein for a strong laser, breaks sooner and into fewer pieces.
	d.size = math.Min(1, d.part/(r.PartSec*r.Break.Share*stats.MiningYieldPerSec*miningSpeed(ast.ResourceID)))
	d.pieces = max(1, int(math.Round(float64(r.Break.Pieces)*d.size)))
	d.Rocks = append(d.Rocks, d.rock(0, ast.X, ast.Y, 0, 0, ast.Radius, d.pieces, d.part+d.core))
	return 0
}

func (d *dig) rock(id int, x, y, vx, vy, radius float64, weak int, ore float64) catalog.DigRock {
	k := catalog.DigRock{ID: id, X: x, Y: y, VX: vx, VY: vy, Radius: radius, Spin: roundTo(d.rng.Range(0.15, 0.4), 100), Ore: ore}
	if id > 0 {
		k.Spin *= 2
	}
	if d.rng.Chance(0.5) {
		k.Spin = -k.Spin
	}
	from := d.rng.Range(0, 2*math.Pi)
	for i := range weak {
		k.Weak = append(k.Weak, catalog.DigWeak{Angle: roundTo(from+float64(i)/float64(weak)*2*math.Pi+d.rng.Range(-0.3, 0.3), 100), Left: 1})
	}
	return k
}

func (d *dig) bit(k *catalog.DigRock, angle, speed, ore float64, core bool) {
	d.nextID++
	d.Bits = append(d.Bits, catalog.DigBit{ID: d.nextID, X: k.X + math.Cos(angle)*k.Radius*0.3, Y: k.Y + math.Sin(angle)*k.Radius*0.3,
		VX: k.VX + math.Cos(angle)*speed, VY: k.VY + math.Sin(angle)*speed, Ore: ore, Core: core, Left: catalog.Rules.Digging.Break.BitSec})
}

// burst breaks a rock: the asteroid into pieces and a core, a piece into ore.
func (d *dig) burst(i int) {
	r, k := &catalog.Rules.Digging.Break, d.Rocks[i]
	d.Rocks = slices.Delete(d.Rocks, i, i+1)
	from := d.rng.Range(0, 2*math.Pi)
	if k.ID > 0 {
		for j := range r.Bits {
			d.bit(&k, from+float64(j)/float64(r.Bits)*2*math.Pi, d.rng.Range(0.5, 1.3)*r.BitSpeed, k.Ore/float64(r.Bits), false)
		}
		return
	}
	for j := range d.pieces {
		a := from + float64(j)/float64(d.pieces)*2*math.Pi
		d.nextID++
		d.Rocks = append(d.Rocks, d.rock(d.nextID, k.X+math.Cos(a)*k.Radius*0.6, k.Y+math.Sin(a)*k.Radius*0.6, math.Cos(a)*r.PieceSpeed, math.Sin(a)*r.PieceSpeed, math.Max(8, k.Radius*0.5), 1, d.part/float64(d.pieces)))
	}
	d.bit(&k, d.rng.Range(0, 2*math.Pi), r.CoreSpeed, d.core, true)
	d.again = 1.5
}

func (d *dig) stepBreak(ps *PlayerSession, inst *SystemInstance, ast *catalog.AsteroidNode, stats catalog.ComputedShipStats, dt float64) float64 {
	p, r := &ps.Player, &catalog.Rules.Digging.Break
	away := math.Hypot(ast.X-p.X, ast.Y-p.Y)
	steering := math.Hypot(p.ManualThrust.X, p.ManualThrust.Y) > 0.01
	if !d.Near {
		if away > r.Near {
			if !steering {
				steerTowards(p, ast.X, ast.Y, r.Near-10, dt, stats)
			}
			return 0
		}
		d.Near = true
	}
	if away > r.Far {
		p.Order = catalog.ShipOrder{Type: "IDLE"} // which ends the work
		return 0
	}
	if !steering {
		p.VX *= math.Pow(0.06, dt)
		p.VY *= math.Pow(0.06, dt)
		if sp, top := math.Hypot(p.VX, p.VY), ps.digSpeed(stats.MaxSpeed); sp > top {
			p.VX, p.VY = p.VX/sp*top, p.VY/sp*top
		}
	}
	won := 0.0
	if d.again = math.Max(0, d.again-dt); len(d.Rocks) == 0 && len(d.Bits) < r.Bits && d.again == 0 {
		won += d.openRock(p, ast, stats)
	}
	for i := range d.Rocks {
		k := &d.Rocks[i]
		k.X, k.Y, k.Turn = k.X+k.VX*dt, k.Y+k.VY*dt, normalizeAngle(k.Turn+k.Spin*dt)
		k.VX, k.VY = k.VX*(1-0.5*dt), k.VY*(1-0.5*dt)
		// Rocks are solid to the ship that breaks them.
		if away, room := math.Hypot(p.X-k.X, p.Y-k.Y), k.Radius+9; away < room && away > 0.01 {
			ux, uy := (p.X-k.X)/away, (p.Y-k.Y)/away
			p.X, p.Y = k.X+ux*room, k.Y+uy*room
			if v := p.VX*ux + p.VY*uy; v < 0 {
				p.VX, p.VY = p.VX-ux*v*1.4, p.VY-uy*v*1.4
			}
		}
	}
	d.burn(p, inst, ast, dt)
	for i := range d.Bits {
		b := &d.Bits[i]
		b.Left -= dt
		drag := 0.55
		if b.Core {
			drag = 0.25
		}
		b.VX, b.VY = b.VX*(1-drag*dt), b.VY*(1-drag*dt)
		away := math.Max(0.1, math.Hypot(p.X-b.X, p.Y-b.Y))
		if away < r.PullRange {
			f := (r.Pull*(1-away/r.PullRange) + r.Pull*0.18) * dt / away
			b.VX, b.VY = b.VX+(p.X-b.X)*f, b.VY+(p.Y-b.Y)*f
		}
		b.X, b.Y = b.X+b.VX*dt, b.Y+b.VY*dt
		if away < r.Scoop {
			won += b.Ore
			b.Left = -1
			if d.Got++; b.Core {
				d.GotC++
			}
		}
	}
	d.Bits = slices.DeleteFunc(d.Bits, func(b catalog.DigBit) bool { return b.Left <= 0 })
	return won
}

// burn points the laser at the nearest weak spot in reach that faces the ship, or at the one the pilot aims at.
func (d *dig) burn(p *catalog.PlayerState, inst *SystemInstance, ast *catalog.AsteroidNode, dt float64) {
	r := &catalog.Rules.Digging.Break
	rock, weak, best := -1, -1, r.Reach
	var hitX, hitY float64
	for i := range d.Rocks {
		k := &d.Rocks[i]
		for j := range k.Weak {
			a := k.Turn + k.Weak[j].Angle
			x, y := k.X+math.Cos(a)*k.Radius*0.86, k.Y+math.Sin(a)*k.Radius*0.86
			away := math.Hypot(x-p.X, y-p.Y)
			if away > best || math.Cos(a-math.Atan2(p.Y-k.Y, p.X-k.X)) < 0.12 {
				continue
			}
			if p.Order.Manual && (d.held == 0 || math.Abs(normalizeAngle(math.Atan2(y-p.Y, x-p.X)-d.aimAngle)) > r.AimOff) {
				continue
			}
			rock, weak, best, hitX, hitY = i, j, away, x, y
		}
	}
	color := catalog.Resources[ast.ResourceID].Color
	if rock < 0 {
		if p.Order.Manual && d.held > 0 {
			inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "mining", X1: p.X, Y1: p.Y, X2: p.X + math.Cos(d.aimAngle)*r.Reach, Y2: p.Y + math.Sin(d.aimAngle)*r.Reach, Color: color})
		}
		return
	}
	inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "mining", X1: p.X, Y1: p.Y, X2: hitX, Y2: hitY, Color: color})
	k, sec := &d.Rocks[rock], r.PieceSec
	if k.ID == 0 {
		sec = r.BurnSec
	}
	if p.Order.Manual {
		sec /= r.ByHand
	}
	if k.Weak[weak].Left -= dt / (sec * d.size); k.Weak[weak].Left > 0 {
		return
	}
	if k.Weak = slices.Delete(k.Weak, weak, weak+1); len(k.Weak) == 0 {
		d.burst(rock)
	}
}
