package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// How named Hive hunters fight. Each flies like a common kind of Hive ship, and adds two habits and a weakness to that.

const (
	hunterRushSec  = 0.7
	hunterRushHit  = 1.5  // seconds of its damage
	hunterFanAngle = 0.16 // between shots
	hunterWeakSec  = 0.5  // how long a weak spot glows after a hit
	hunterStrength = 0.02 // share of its strength that a pilot takes before it gets stronger for them
)

// hunterFight is a hunter that is awake. Its own ship, and whatever it called, have its ID as their CallID.
type hunterFight struct {
	sysID, ship string
	damage      map[string]float64 // by pilot
	found       map[string]float64 // what its weakness added to that
	pilots      float64            // its strength is for this many
	hull        float64            // share
	empty, calm float64            // seconds without pilots, and with nobody to hunt
	half        bool               // it is past the middle of the fight
	wait        map[string]float64 // until it does a habit again
	veil        float64
	glow, rush  float64
	dirX, dirY  float64
	struck      bool // by this charge
	still       float64
	recoil      float64
	weak        float64
	streak      float64 // seconds of hits without a break
	streakLeft  float64
	flees       float64
	double      float64
	firing      bool // its beam
	shielded    bool
	facing      float64
}

// stepNamedHuntersLocked runs the fights in a system with pilots, and wakes the hunters that wait there.
func (w *World) stepNamedHuntersLocked(inst *SystemInstance, dt float64) {
	id := inst.State.Star.ID
	for _, h := range w.named {
		switch {
		case h.fight == nil:
			if h.lives() && h.SystemID == id {
				w.wakeHunterLocked(h)
			}
		case h.fight.sysID == id:
			w.stepHunterFightLocked(inst, h, dt)
		}
	}
}

// wakeHunterLocked starts the fight once a pilot who knows of a hunter comes close. It lets others pass.
func (w *World) wakeHunterLocked(h *namedHunter) {
	for _, ps := range w.pilotsAtLocked(h.SystemID) {
		if !combatTarget(ps, h.SystemID) || !ps.hunt(h).placed() {
			continue
		}
		if x, y := w.hunterSpotLocked(h); math.Hypot(ps.Player.X-x, ps.Player.Y-y) <= catalog.Hunters.WakeRange {
			w.startHuntLocked(h, ps, x, y, h.State == catalog.HunterLair)
			return
		}
	}
}

// comesForLocked is the hunter that comes in place of an ambush, if one does.
func (w *World) comesForLocked(ps *PlayerSession, rng *prng.SeededRng) *namedHunter {
	for _, h := range w.named {
		if h.State == catalog.HunterRoams && h.fight == nil && w.inRegion(h, ps.CurrentSystemID) && ps.hunt(h).Traces >= catalog.Hunters.ComesAt && !w.hiveAwakeLocked(ps.CurrentSystemID) {
			if rng.Chance(catalog.Hunters.ComeChance) {
				return h
			}
		}
	}
	return nil
}

func (w *World) comeForLocked(h *namedHunter, ps *PlayerSession, from float64) {
	away := catalog.Encounters.Ambush.Distance
	w.startHuntLocked(h, ps, ps.Player.X+math.Cos(from)*away, ps.Player.Y+math.Sin(from)*away, false)
}

// startHuntLocked puts a hunter in space, where it can be shot at.
func (w *World) startHuntLocked(h *namedHunter, ps *PlayerSession, x, y float64, pack bool) {
	d, def, look := &catalog.Hunters, h.def(), catalog.HunterLooks[h.Look]
	inst := w.ensureSystem(ps.CurrentSystemID)
	rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed^prng.HashString(h.id()), int32(w.simTime), 2, hunterSalt))
	group := []string{look.Flies}
	if pack {
		group = append(group, def.Pack...)
	}
	crew := w.addVisitorsLocked(inst, rng, group, x, y, x, y, h.id())
	dr, kind := crew[0], catalog.DroneTypes[look.Flies]
	mark := &catalog.HunterMark{Look: h.Look, Scar: h.State == catalog.HunterLair, Harm: def.Harm * look.Beam}
	dr.Hunter, dr.Name = mark, h.Name
	dr.X, dr.Y = x, y
	dr.MaxHull, dr.MaxShield = math.Round(def.Hull*(1-kind.Armour*0.6)), def.Shield
	dr.Hull, dr.Shield = dr.MaxHull, dr.MaxShield
	dr.DPS, dr.Speed, dr.AggroRange = def.DPS*look.Guns, def.Speed, d.Sight
	if h.has(catalog.HabitFan) {
		mark.Fan = catalog.HunterHabits[catalog.HabitFan].By
	}
	if h.has(catalog.HabitReach) {
		mark.Reach = catalog.HunterHabits[catalog.HabitReach].By
		dr.WeaponRange *= mark.Reach
	}
	if h.has(catalog.HabitDance) {
		mark.Dance = catalog.HunterHabits[catalog.HabitDance].By
	}
	for i, other := range crew {
		if i > 0 { // worth nothing, or pilots could come back for more
			other.Launched = true
		}
		other.AlertLeft, other.AlertedBy = catalog.Encounters.Ambush.AlertSec, ps.ID
	}
	h.fight = &hunterFight{sysID: ps.CurrentSystemID, ship: dr.ID, damage: map[string]float64{}, found: map[string]float64{}, pilots: 1, hull: 1, shielded: true,
		wait: map[string]float64{}, facing: math.Atan2(ps.Player.Y-y, ps.Player.X-x)}
	for _, id := range h.Habits { // not all at once as it arrives
		h.fight.wait[id] = catalog.HunterHabits[id].EverySec * 0.5
	}
	h.fight.wait[catalog.WeakTired] = catalog.HunterWeaknesses[catalog.WeakTired].EverySec
	said := h.Name + " has found you."
	if h.State == catalog.HunterLair {
		said = h.Name + " is at home, and it remembers the scar."
	}
	w.tellLocked(w.pilotsAtLocked(ps.CurrentSystemID), "danger", said)
}

// endHuntLocked takes a hunter and all it called out of space.
func (w *World) endHuntLocked(h *namedHunter) {
	if h.fight == nil {
		return
	}
	st := &w.ensureSystem(h.fight.sysID).State
	st.Drones = slices.DeleteFunc(st.Drones, func(dr catalog.DroneEntity) bool { return dr.CallID == h.id() })
	h.fight = nil
}

func (w *World) hunterOfLocked(dr *catalog.DroneEntity) *namedHunter {
	for _, h := range w.named {
		if h.fight != nil && h.fight.ship == dr.ID {
			return h
		}
	}
	return nil
}

// mindsLocked says whether a hunter hunts a pilot. It lets those pass who know nothing of it and have done nothing to it.
func (w *World) mindsLocked(dr *catalog.DroneEntity, ps *PlayerSession) bool {
	for _, h := range w.named {
		if h.id() == dr.CallID {
			k := ps.hunt(h)
			return k.Fought || k.Traces >= catalog.Hunters.ComesAt || h.fight != nil && h.fight.damage[ps.ID] > 0
		}
	}
	return true
}

func (w *World) stepHunterFightLocked(inst *SystemInstance, h *namedHunter, dt float64) {
	d, f, sys := &catalog.Hunters, h.fight, &inst.State
	at := slices.IndexFunc(sys.Drones, func(dr catalog.DroneEntity) bool { return dr.ID == f.ship })
	if at < 0 {
		w.beatHunterLocked(h)
		return
	}
	dr := &sys.Drones[at]
	mark := dr.Hunter
	if f.flees > 0 {
		dr.X += dr.VX * dt
		dr.Y += dr.VY * dt
		if f.flees -= dt; f.flees <= 0 {
			w.endHuntLocked(h)
		}
		return
	}
	pilots := w.pilotsAtLocked(f.sysID)
	f.hull = dr.Hull / dr.MaxHull
	if !mark.Scar && f.hull <= d.FleeAt+1e-6 {
		w.fleeLocked(inst, h, at)
		return
	}
	f.empty = 0

	// With nobody to hunt it heals, and then goes its way.
	if dr.Hunting {
		f.calm = 0
	} else if f.calm += dt; f.calm >= d.CalmSec {
		dr.Hull = math.Min(dr.MaxHull, dr.Hull+dr.MaxHull*d.HealPerSec*dt)
		dr.Shield = math.Min(dr.MaxShield, dr.Shield+dr.MaxShield*d.HealPerSec*dt)
		if dr.Hull == dr.MaxHull && len(f.damage) > 0 {
			f.damage, f.found, f.half = map[string]float64{}, map[string]float64{}, false
			w.tellLocked(pilots, "warn", h.Name+" has healed. You will have to start again.")
		}
		if f.calm >= d.CalmSec+d.EmptySec {
			w.tellLocked(pilots, "info", h.Name+" has lost interest.")
			w.endHuntLocked(h)
			return
		}
	}

	// Stronger for every pilot who takes part, and more so for a big ship.
	strength := 0.0
	for id, dealt := range f.damage {
		if dealt >= (h.def().Hull+h.def().Shield)*hunterStrength {
			strength += strengthOf(w.players[id])
		}
	}
	if s := math.Min(strength, d.MaxPilots); s > f.pilots {
		more := (1 + d.Growth*(s-1)) / (1 + d.Growth*(f.pilots-1))
		f.pilots = s
		dr.Hull, dr.MaxHull, dr.MaxShield = dr.Hull*more, dr.MaxHull*more, dr.MaxShield*more
	}

	var prey *catalog.PlayerState
	near := math.Inf(1)
	for _, ps := range pilots {
		if r := math.Hypot(ps.Player.X-dr.X, ps.Player.Y-dr.Y); combatTarget(ps, f.sysID) && w.mindsLocked(dr, ps) && r < near {
			prey, near = &ps.Player, r
		}
	}
	if prey != nil && dr.Hunting { // so that a whole group that guards or circles a place comes along
		ax, ay := dr.AnchorX+(prey.X-dr.AnchorX)*math.Min(1, dt*0.5), dr.AnchorY+(prey.Y-dr.AnchorY)*math.Min(1, dt*0.5)
		for i := range sys.Drones {
			if o := &sys.Drones[i]; o.CallID == dr.CallID {
				o.AnchorX, o.AnchorY = ax, ay
			}
		}
	}

	w.stepWeaknessLocked(h, dr, dt)
	if prey != nil && dr.Hunting {
		w.stepHabitsLocked(inst, h, at, prey, near, dt)
	}
}

// stepWeaknessLocked keeps track of when it is easy to hurt.
func (w *World) stepWeaknessLocked(h *namedHunter, dr *catalog.DroneEntity, dt float64) {
	f, mark := h.fight, dr.Hunter
	t := catalog.HunterWeaknesses[h.Weakness]
	f.weak, f.still = math.Max(0, f.weak-dt), math.Max(0, f.still-dt)
	f.recoil = math.Max(0, f.recoil-dt)
	if f.streakLeft = math.Max(0, f.streakLeft-dt); f.streakLeft > 0 {
		f.streak += dt
	} else {
		f.streak = 0
	}
	switch t.ID {
	case catalog.WeakBehind:
		if f.still == 0 {
			turn := normalizeAngle(dr.Angle - f.facing)
			f.facing = normalizeAngle(f.facing + clamp(turn, -catalog.Hunters.TurnRate*dt, catalog.Hunters.TurnRate*dt))
			if math.Abs(turn) > 0.9 { // it can't shoot backwards
				dr.FireCooldown = math.Max(dr.FireCooldown, 0.1)
			}
		}
		dr.Angle = f.facing
	case catalog.WeakRecoil:
		if f.firing && dr.Beam == nil {
			f.recoil = t.ForSec
		}
	case catalog.WeakTired:
		if dr.Hunting && dr.Beam == nil && f.glow == 0 && f.rush == 0 {
			if f.wait[t.ID] -= dt; f.wait[t.ID] <= 0 {
				f.wait[t.ID], f.still = t.EverySec+t.ForSec, t.ForSec
			}
		}
	case catalog.WeakStun:
		if f.shielded && dr.Shield <= 0 {
			f.still, f.wait[t.ID] = t.ForSec, t.EverySec
			dr.Beam = nil
		} else if f.wait[t.ID] > 0 {
			if f.wait[t.ID] -= dt; f.wait[t.ID] <= 0 {
				dr.Shield = dr.MaxShield / 2
			}
		}
	}
	f.firing, f.shielded = dr.Beam != nil, dr.Shield > 0
	mark.Weak, mark.Still = f.weak > 0, f.still > 0
}

// stepHabitsLocked is what it does besides flying and shooting.
func (w *World) stepHabitsLocked(inst *SystemInstance, h *namedHunter, at int, prey *catalog.PlayerState, near, dt float64) {
	f, sys := h.fight, &inst.State
	dr := &sys.Drones[at]
	mark := dr.Hunter
	busy := f.still > 0 || dr.Beam != nil || f.glow > 0 || f.rush > 0
	// ready counts down to a habit that returns.
	ready := func(id string) bool {
		if !h.has(id) {
			return false
		}
		f.wait[id] = math.Max(0, f.wait[id]-dt)
		if f.wait[id] > 0 || busy {
			return false
		}
		f.wait[id] = catalog.HunterHabits[id].EverySec
		return true
	}
	shot := func(ang, damage float64) {
		def := catalog.DroneTypes["scout"]
		w.nextProjID++
		sys.Projectiles = append(sys.Projectiles, catalog.ProjectileEntity{
			ID: fmt.Sprintf("proj-%d", w.nextProjID), X: dr.X + math.Cos(ang)*14, Y: dr.Y + math.Sin(ang)*14,
			VX: math.Cos(ang) * def.ShotSpeed * 0.7, VY: math.Sin(ang) * def.ShotSpeed * 0.7, Life: 1.6, Color: "#e05a4f", Damage: damage,
		})
	}

	if h.has(catalog.HabitVeil) {
		f.wait[catalog.HabitVeil] = math.Max(0, f.wait[catalog.HabitVeil]-dt)
		f.veil = math.Max(0, f.veil-dt)
		mark.Veil = f.veil > 0
	}
	if ready(catalog.HabitRush) && near < 460 {
		f.glow = catalog.HunterHabits[catalog.HabitRush].ForSec
	}
	mark.Glow, mark.Rush = f.glow > 0, f.rush > 0
	if h.has(catalog.HabitMines) && ready(catalog.HabitMines) {
		t := catalog.HunterHabits[catalog.HabitMines]
		w.nextProjID++
		sys.Projectiles = append(sys.Projectiles, catalog.ProjectileEntity{ID: fmt.Sprintf("proj-%d", w.nextProjID), Kind: catalog.ShotMine,
			X: dr.X, Y: dr.Y, Life: mineRules.LifeSec, Color: "#e05a4f", Damage: mineRules.Damage * h.def().Harm * t.By})
	}
	if ready(catalog.HabitBurst) {
		t := catalog.HunterHabits[catalog.HabitBurst]
		for i := range t.N {
			shot(math.Atan2(prey.Y-dr.Y, prey.X-dr.X)+math.Pi*2*float64(i)/float64(t.N), h.def().DPS*t.By)
		}
	}
	if ready(catalog.HabitBlink) && near > 60 {
		dr.X, dr.Y = prey.X+(prey.X-dr.X), prey.Y+(prey.Y-dr.Y)
		dr.VX, dr.VY = 0, 0
		dr.FireCooldown = math.Max(dr.FireCooldown, 0.7)
	}
	if t := catalog.HunterHabits[catalog.HabitMend]; h.has(t.ID) && dr.HitDelay == 0 {
		dr.Hull = math.Min(dr.MaxHull, dr.Hull+dr.MaxHull*t.By*dt)
	}
	if f.half && h.has(catalog.HabitRage) {
		faster := dt * (catalog.HunterHabits[catalog.HabitRage].By - 1)
		dr.FireCooldown -= faster
		dr.BeamCooldown = math.Max(0, dr.BeamCooldown-faster)
		dr.MineCooldown = math.Max(0, dr.MineCooldown-faster)
	}

	// From here on ships are added and removed, and dr may point to the wrong one.
	if h.has(catalog.HabitDouble) {
		if f.double > 0 {
			if f.double -= dt; f.double <= 0 {
				sys.Drones = slices.DeleteFunc(sys.Drones, func(o catalog.DroneEntity) bool { return o.CallID == h.id() && o.Hunter != nil && o.Hunter.Double })
				return
			}
		} else if ready(catalog.HabitDouble) {
			w.castDoubleLocked(inst, h, at, prey)
			return
		}
	}
	middle := 0.5
	if !mark.Scar {
		middle = (1 + catalog.Hunters.FleeAt) / 2
	}
	if f.half || f.hull > middle {
		return
	}
	f.half = true
	if h.has(catalog.HabitSkin) {
		dr.Shield = dr.MaxShield
		f.shielded = true
		w.tellLocked(w.pilotsAtLocked(f.sysID), "warn", h.Name+" has a second skin. Its shield is whole again.")
	}
	if h.has(catalog.HabitRage) {
		w.tellLocked(w.pilotsAtLocked(f.sysID), "warn", h.Name+" is angry now.")
	}
	rng := prng.NewSeededRng(prng.HashCoords(w.worldSeed^prng.HashString(h.id()), int32(w.simTime), 3, hunterSalt))
	x, y, ax, ay := dr.X, dr.Y, dr.AnchorX, dr.AnchorY
	call := func(group []string, strength float64) {
		for _, o := range w.addVisitorsLocked(inst, rng, group, x, y, ax, ay, h.id()) {
			o.Launched, o.AlertLeft = true, catalog.Rules.Combat.AlertSec
			o.Hull, o.MaxHull, o.Shield, o.MaxShield = o.Hull*strength, o.MaxHull*strength, o.Shield*strength, o.MaxShield*strength
		}
	}
	if h.has(catalog.HabitBrood) {
		w.tellLocked(w.pilotsAtLocked(f.sysID), "warn", h.Name+" calls its young.")
		call(slices.Repeat([]string{"swarm"}, catalog.HunterHabits[catalog.HabitBrood].N), 1)
	}
	if h.has(catalog.HabitNurse) {
		w.tellLocked(w.pilotsAtLocked(f.sysID), "warn", h.Name+" calls its nurse. Shoot the Mender first.")
		call([]string{"mender"}, 1)
	}
}

// castDoubleLocked puts an image of a hunter on the other side of its prey.
func (w *World) castDoubleLocked(inst *SystemInstance, h *namedHunter, at int, prey *catalog.PlayerState) {
	dr := inst.State.Drones[at]
	mark := *dr.Hunter
	w.nextVisitID++
	mark.Double, mark.Harm = true, 0
	mark.Veil, mark.Glow, mark.Rush, mark.Still, mark.Weak = false, false, false, false, false
	// What it shows of itself is what the other has, but one hit is enough.
	dr.ID, dr.Hunter, dr.Launched, dr.HitBy, dr.Beam, dr.DPS, dr.Loot = fmt.Sprintf("visit-%d-0", w.nextVisitID), &mark, true, nil, nil, 0, nil
	dr.Slot++
	dx, dy := dr.X-prey.X, dr.Y-prey.Y
	dr.X, dr.Y = prey.X-dy, prey.Y+dx
	inst.State.Drones = append(inst.State.Drones, dr)
	h.fight.double = catalog.HunterHabits[catalog.HabitDouble].ForSec
}

// moveHunterLocked is for what a hunter does in place of flying and shooting, and reports whether it does.
func (w *World) moveHunterLocked(sys *catalog.ActiveSystemState, dr *catalog.DroneEntity, target *catalog.PlayerState, dt float64) bool {
	h := w.hunterOfLocked(dr)
	if h == nil || target == nil {
		return false
	}
	f := h.fight
	switch {
	case f.rush > 0:
		f.rush = math.Max(0, f.rush-dt)
		speed := dr.Speed * catalog.HunterHabits[catalog.HabitRush].By
		dr.VX, dr.VY = f.dirX*speed, f.dirY*speed
		ox, oy := dr.X, dr.Y
		dr.X += dr.VX * dt
		dr.Y += dr.VY * dt
		for _, ps := range w.pilotsAtLocked(sys.Star.ID) {
			if !f.struck && combatTarget(ps, sys.Star.ID) && hullDistance(&ps.Player, ox, oy, dr.X, dr.Y) <= catalog.Hunters.Radius+catalog.Hulls[ps.Player.HullID].HitRadius {
				f.struck = true
				w.hitPlayerLocked(ps, h.def().DPS*hunterRushHit)
			}
		}
	case f.glow > 0:
		dr.VX, dr.VY = 0, 0
		dr.Angle = math.Atan2(target.Y-dr.Y, target.X-dr.X)
		if f.glow -= dt; f.glow <= 0 {
			f.glow, f.rush, f.struck = 0, hunterRushSec, false
			f.dirX, f.dirY = math.Cos(dr.Angle), math.Sin(dr.Angle)
		}
	case f.still > 0:
		k := math.Min(1, 3.8*dt)
		dr.VX -= dr.VX * k
		dr.VY -= dr.VY * k
		dr.X += dr.VX * dt
		dr.Y += dr.VY * dt
	default:
		return false
	}
	return true
}

// weakSpotLocked is how much harder a shot hits a hunter than it should, because its pilot knows, or guesses, where to
// aim. They learn of it once it has added enough.
func (w *World) weakSpotLocked(dr *catalog.DroneEntity, owner string, weapon catalog.WeaponType) float64 {
	h, ps := w.hunterOfLocked(dr), w.players[owner]
	if h == nil || ps == nil {
		return 1
	}
	f, t := h.fight, catalog.HunterWeaknesses[h.Weakness]
	px, py := nearestOnHull(&ps.Player, dr.X, dr.Y)
	far := math.Hypot(px-dr.X, py-dr.Y)
	open, mult := false, t.Mult
	switch t.ID {
	case catalog.WeakBehind:
		open = math.Abs(normalizeAngle(math.Atan2(py-dr.Y, px-dr.X)-dr.Angle)) > math.Pi*0.55
	case catalog.WeakClose:
		open = far <= t.Within
	case catalog.WeakAfar:
		open = far >= t.Within
	case catalog.WeakMetal:
		open = weapon == catalog.WeaponAutocannon || weapon == catalog.WeaponRailgun
	case catalog.WeakFire:
		open = weapon == catalog.WeaponLance || weapon == catalog.WeaponMissiles
	case catalog.WeakRecoil:
		open = f.recoil > 0
	case catalog.WeakTired, catalog.WeakStun:
		open = f.still > 0
	case catalog.WeakSun:
		star := w.stars[f.sysID]
		open = math.Hypot(dr.X, dr.Y) <= star.StarRadius+t.Within
	case catalog.WeakSteady:
		mult = math.Min(t.Mult, 1+f.streak*t.By)
		open = mult > 1.3
		f.streakLeft = t.ForSec
		if !open {
			return mult
		}
	}
	if !open {
		return 1
	}
	f.weak = hunterWeakSec
	return mult
}

// hitHunterLocked is for what a hit does to a hunter besides its damage.
func (w *World) hitHunterLocked(dr *catalog.DroneEntity, owner string, dealt, mult float64) {
	h, ps := w.hunterOfLocked(dr), w.players[owner]
	if h == nil || ps == nil {
		return
	}
	f := h.fight
	f.damage[owner] += dealt
	if t := catalog.HunterHabits[catalog.HabitVeil]; h.has(t.ID) && f.wait[t.ID] <= 0 {
		f.wait[t.ID], f.veil = t.EverySec, t.ForSec
	}
	if mult <= 1 || ps.hunt(h).weakness() {
		return
	}
	if f.found[owner] += dealt * (1 - 1/mult); f.found[owner] >= dr.MaxHull*catalog.Hunters.LearnShare {
		w.learnsLocked(ps, h).Weak = true
		w.pushEvent(ps, "success", fmt.Sprintf("You found what hurts %s. %s", h.Name, catalog.HunterWeaknesses[h.Weakness].Text))
	}
}

// fleeLocked is when a hunter has had enough. It can't be hit any more, and leaves some of itself behind.
func (w *World) fleeLocked(inst *SystemInstance, h *namedHunter, at int) {
	d, f, sys := &catalog.Hunters, h.fight, &inst.State
	dr := &sys.Drones[at]
	w.scarHunterLocked(h)
	f.flees, f.hull = d.FleeSec, d.FleeAt
	dr.Hunter.Scar, dr.Hunter.Flees, dr.Covered, dr.Beam, dr.Hunting = true, true, true, nil, false
	dr.Hunter.Veil, dr.Hunter.Glow, dr.Hunter.Rush, dr.Hunter.Still, dr.Hunter.Weak = false, false, false, false, false
	away := dr.Angle + math.Pi
	if near := w.pilotsAtLocked(f.sysID); len(near) > 0 {
		away = math.Atan2(dr.Y-near[0].Player.Y, dr.X-near[0].Player.X)
	}
	dr.Angle, dr.VX, dr.VY = away, math.Cos(away)*d.FleeSpeed, math.Sin(away)*d.FleeSpeed
	wreck := catalog.WreckEntity{ID: w.genID("wreck"), Name: "Piece of " + h.Name, Origin: "drone", X: dr.X, Y: dr.Y,
		Cargo: map[catalog.ResourceID]int{catalog.ResourceDataCombat: (h.def().Data + 2) / 3}, CreatedAt: w.simTime}
	sys.Wrecks = append(sys.Wrecks, wreck)
	ship := dr.ID
	sys.Drones = slices.DeleteFunc(sys.Drones, func(o catalog.DroneEntity) bool { return o.CallID == h.id() && o.ID != ship })
}
