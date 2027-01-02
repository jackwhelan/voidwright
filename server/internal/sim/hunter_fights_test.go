package sim

import (
	"encoding/json"
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// hunterCase is a hunter to fight, and the pilot who fights it.
type hunterCase struct {
	slot     int
	look     string
	habits   []string
	weakness string
	scar     bool
	wise     bool // the pilot knows its weakness
	turn     float64
}

var hunterGear = []struct {
	chassis catalog.HullID
	tier    int
}{{catalog.HullKestrel, 1}, {catalog.HullAegis, 2}, {catalog.HullAegis, 3}, {catalog.HullHalberd, 3}, {catalog.HullHalberd, 3}}

// hunterGuns are some of each kind, or only those that hurt it most.
func hunterGuns(c hunterCase, n int) []string {
	ids := map[string][3]string{"cannon": {"weapon_t1", "autocannon_t2", "autocannon_t3"}, "rail": {"railgun_t1", "weapon_t2", "railgun_t3"},
		"lance": {"lance_t1", "lance_t2", "weapon_t3"}, "missiles": {"missiles_t1", "missiles_t2", "missiles_t3"}}
	kinds := []string{"rail", "cannon", "missiles", "lance"}
	if best := map[string][]string{catalog.WeakMetal: {"rail", "cannon"}, catalog.WeakFire: {"lance", "missiles"}, catalog.WeakAfar: {"rail", "missiles"}}[c.weakness]; c.wise && best != nil {
		kinds = best
	}
	out := make([]string, n)
	for i := range out {
		out[i] = ids[kinds[i%len(kinds)]][hunterGear[c.slot].tier-1]
	}
	return out
}

// fightHunter is a fight by a script that aims and dodges well. It can't die, but taken is how many times it should have.
func fightHunter(t *testing.T, c hunterCase) (sec, taken float64, won bool) {
	t.Helper()
	w, ps, inst := pack(t)
	h := w.named[c.slot]
	h.Look, h.Habits, h.Weakness = c.look, c.habits, c.weakness
	if c.scar {
		h.State = catalog.HunterLair
	}
	g, p := hunterGear[c.slot], &ps.Player
	s := armed(w, ps, g.chassis, hunterGuns(c, catalog.Hulls[g.chassis].Mounts))
	tier := []string{"t1", "t2", "t3"}[g.tier-1]
	p.Flown().Core[catalog.SlotShield] = "shield_" + tier
	for i := range p.Flown().Bays {
		p.Flown().Bays[i] = []string{"armour_", "booster_", "thrusters_"}[i%3] + tier
	}
	syncOwned(p)
	stats := w.computeStats(ps)
	p.Hull, p.Shield, p.Missiles = 1e6, stats.MaxShield, stats.Magazine
	w.learnsLocked(ps, h).Traces = catalog.Hunters.Traces
	w.startHuntLocked(h, ps, p.X+460*math.Cos(c.turn), p.Y+460*math.Sin(c.turn), false)
	reach := stats.WeaponRange
	for _, g := range stats.Guns {
		reach = math.Min(reach, g.Range)
	}
	reach *= 0.75
	if c.wise {
		switch c.weakness {
		case catalog.WeakClose:
			reach = 130
		case catalog.WeakAfar:
			reach = stats.WeaponRange * 0.92
		case catalog.WeakBehind:
			reach = 110
		}
	}
	for ; sec < 600; sec += 0.05 {
		f := h.fight
		if f == nil || f.flees > 0 {
			return sec, taken / stats.MaxHull, h.State != catalog.HunterRoams
		}
		var main, target *catalog.DroneEntity
		for i := range inst.State.Drones {
			switch d := &inst.State.Drones[i]; {
			case d.ID == f.ship:
				main = d
			case d.Variant == "mender" && d.Hunter == nil, d.Variant == "swarm" && target == nil && math.Hypot(d.X-p.X, d.Y-p.Y) < 130:
				target = d
			}
		}
		if main == nil {
			w.Step(0.05)
			continue
		}
		if target == nil {
			target = main
		}
		dx, dy := target.X-p.X, target.Y-p.Y
		dist := math.Max(1, math.Hypot(dx, dy))
		side := math.Copysign(0.8, math.Sin(sec*0.9+c.turn))
		if c.wise && c.weakness == catalog.WeakBehind {
			side = 1.5
		}
		in := clamp((dist-reach)/60, -1, 1)
		mx, my := dx/dist*in-dy/dist*side, dy/dist*in+dx/dist*side
		if main.Beam != nil && main.Beam.SecLeft < 0.8 || main.Hunter.Glow { // step aside
			a := math.Atan2(p.Y-main.Y, p.X-main.X)
			mx, my = -math.Sin(a)*math.Copysign(1, side), math.Cos(a)*math.Copysign(1, side)
		} else if r := math.Hypot(p.X, p.Y); c.wise && c.weakness == catalog.WeakSun && r > inst.State.Star.StarRadius+190 {
			mx, my = mx*0.5-p.X/r*1.2, my*0.5-p.Y/r*1.2
		}
		n := math.Max(1, math.Hypot(mx, my))
		raw, _ := json.Marshal(map[string]any{"type": "MANUAL_THRUST", "x": mx / n, "y": my / n})
		do(t, w, ps.ID, string(raw))
		if s.resting = p.WeaponHeat > 0.85 || s.resting && p.WeaponHeat > 0.1; c.wise && (f.recoil > 0 || f.still > 0) && p.WeaponHeat < 0.7 {
			s.resting = false
		}
		aimAt(t, w, ps, *target, !s.resting && dist < stats.WeaponRange*1.05)
		before := p.Hull
		w.Step(0.05)
		taken += math.Max(0, before-p.Hull)
	}
	return sec, taken / stats.MaxHull, false
}

// Every hunter can be beaten in a ship that suits it, whatever its habits, and it pays to know its weakness.
func TestMeasuredNamedHunters(t *testing.T) {
	t.Parallel()
	d := &catalog.Hunters
	type sum struct{ sec, lost, n float64 }
	var mu sync.Mutex
	var wg sync.WaitGroup
	sums, room := map[[2]int]*sum{}, make(chan bool, 4)
	for i := range 90 {
		look := d.Looks[i%len(d.Looks)]
		var habits, weak []string
		for j := range d.Habits {
			if h := d.Habits[(i*5+j)%len(d.Habits)]; h.Fits(look) {
				habits = append(habits, h.ID)
			}
		}
		for j := range d.Weaknesses {
			if x := d.Weaknesses[(i/3+j)%len(d.Weaknesses)]; x.Fits(look) {
				weak = append(weak, x.ID)
			}
		}
		for _, wise := range []bool{false, true} {
			c := hunterCase{slot: i % len(d.Slots), look: look.ID, habits: []string{habits[0], habits[1+i%3]}, weakness: weak[0], scar: true, wise: wise, turn: float64(i) * 1.3}
			wg.Add(1)
			go func() {
				defer wg.Done()
				room <- true
				defer func() { <-room }()
				sec, taken, won := fightHunter(t, c)
				if !won || sec > 400 {
					t.Errorf("%+v: won %v after %.0f s", c, won, sec)
				}
				mu.Lock()
				defer mu.Unlock()
				key := [2]int{c.slot, 0}
				if wise {
					key[1] = 1
				}
				if sums[key] == nil {
					sums[key] = &sum{}
				}
				sums[key].sec += sec
				sums[key].n++
				if taken >= 1 {
					sums[key].lost++
				}
			}()
		}
	}
	wg.Wait()
	lost := [2]float64{}
	for slot := range d.Slots {
		for wise := range 2 {
			s := sums[[2]int{slot, wise}]
			t.Logf("hazard %d, knows its weakness %v: %.0f s, lost %.0f%% of %.0f", slot+1, wise == 1, s.sec/s.n, 100*s.lost/s.n, s.n)
			lost[wise] += s.lost / s.n / float64(len(d.Slots))
			if s.sec/s.n < 60 || s.sec/s.n > 240 {
				t.Errorf("a fight takes %.0f s", s.sec/s.n)
			}
		}
	}
	if lost[1] > 0.3 || lost[0] < lost[1]+0.05 || lost[0] > 0.6 {
		t.Errorf("pilots lose %.0f%% without knowing the weakness, and %.0f%% with it", 100*lost[0], 100*lost[1])
	}
}

// awake is a hunter with one habit at 200 from a pilot who can't die.
func awake(t *testing.T, look, habit, weakness string) (*World, *PlayerSession, *namedHunter, func() *catalog.DroneEntity) {
	t.Helper()
	w, ps, inst := pack(t)
	ps.Player.WeaponHeat, ps.Player.CoolDelay = 0.5, 1e6 // or it returns fire
	h := w.named[1]
	h.Look, h.Habits, h.Weakness = look, []string{habit}, weakness
	w.learnsLocked(ps, h).Traces = catalog.Hunters.ComesAt
	w.startHuntLocked(h, ps, ps.Player.X+200, ps.Player.Y, false)
	return w, ps, h, func() *catalog.DroneEntity {
		at := slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.ID == h.fight.ship })
		return &inst.State.Drones[at]
	}
}

// hit is a shot of the pilot at a hunter.
func hit(w *World, ps *PlayerSession, dr *catalog.DroneEntity, weapon catalog.WeaponType, amt float64) float64 {
	inst := w.ensureSystem(ps.CurrentSystemID)
	before := dr.Hull + dr.Shield
	at := slices.IndexFunc(inst.State.Drones, func(d catalog.DroneEntity) bool { return d.ID == dr.ID })
	w.hitDroneLocked(inst, at, ps.ID, weapon, amt, 1, 1)
	return before - dr.Hull - dr.Shield
}

func TestHunterHabits(t *testing.T) {
	// seen runs until something is so.
	seen := func(t *testing.T, w *World, limit float64, is func() bool) {
		t.Helper()
		for range int(limit * 20) {
			if w.Step(0.05); is() {
				return
			}
		}
		t.Fatalf("it did not happen in %v s", limit)
	}
	half := func(w *World, ps *PlayerSession, dr *catalog.DroneEntity) {
		dr.Shield, dr.Hull = 0, dr.MaxHull*0.6
		w.Step(0.05)
	}
	count := func(w *World, ps *PlayerSession, variant string) (n int) {
		for _, d := range w.ensureSystem(ps.CurrentSystemID).State.Drones {
			if d.Variant == variant && d.Hunter == nil {
				n++
			}
		}
		return n
	}
	shots := func(w *World, ps *PlayerSession) []catalog.ProjectileEntity {
		return w.ensureSystem(ps.CurrentSystemID).State.Projectiles
	}
	tests := map[string]func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity){
		catalog.HabitVeil: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			h.fight.wait[catalog.HabitVeil] = 0
			hit(w, ps, ship(), catalog.WeaponRailgun, 10)
			w.Step(0.05)
			inst := w.ensureSystem(ps.CurrentSystemID)
			if !ship().Hunter.Veil || w.returnTargetLocked(ps, inst, 1000) != nil {
				t.Fatal("it is still easy to see")
			}
			missile := catalog.ProjectileEntity{X: ship().X - 100, Y: ship().Y + 50, VX: 400}
			if steerMissile(&missile, ps, inst.State.Drones, 0.05); missile.VY != 0 {
				t.Fatal("a missile still follows it")
			}
			seen(t, w, 4, func() bool { return !ship().Hunter.Veil })
		},
		catalog.HabitBrood: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			half(w, ps, ship())
			if n := count(w, ps, "swarm"); n != 5 {
				t.Fatalf("%d came", n)
			}
			steps(w, 1)
			if n := count(w, ps, "swarm"); n != 5 {
				t.Fatalf("it called them again: %d", n)
			}
		},
		catalog.HabitRage: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			ship().FireCooldown = 10
			steps(w, 2)
			calm := 10 - ship().FireCooldown
			half(w, ps, ship())
			ship().FireCooldown = 10
			if steps(w, 2); 10-ship().FireCooldown < calm*1.2 {
				t.Fatalf("it is no faster: %v s and %v", calm, 10-ship().FireCooldown)
			}
		},
		catalog.HabitRush: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			ship().DPS = 0
			seen(t, w, 6, func() bool { return ship().Hunter.Glow })
			was := vitality(ps)
			seen(t, w, 2, func() bool { return ship().Hunter.Rush })
			if seen(t, w, 2, func() bool { return !ship().Hunter.Rush }); was-vitality(ps) < 30 {
				t.Fatalf("a ship that stays takes %v", was-vitality(ps))
			}
		},
		catalog.HabitFan: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			seen(t, w, 3, func() bool { return len(shots(w, ps)) > 0 })
			if s := shots(w, ps); len(s) != 3 || s[0].VY == s[1].VY {
				t.Fatalf("%d shots", len(s))
			}
		},
		catalog.HabitMines: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			seen(t, w, 5, func() bool {
				return slices.ContainsFunc(shots(w, ps), func(p catalog.ProjectileEntity) bool { return p.Kind == catalog.ShotMine })
			})
		},
		catalog.HabitMend: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			hit(w, ps, ship(), catalog.WeaponRailgun, 3000)
			was := ship().Hull
			if steps(w, 3); ship().Hull != was {
				t.Fatal("it heals right after a hit")
			}
			if steps(w, 3); ship().Hull <= was {
				t.Fatal("it doesn't heal")
			}
		},
		catalog.HabitBlink: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			x := ship().X
			seen(t, w, 8, func() bool { gone := math.Abs(ship().X-x) > 100; x = ship().X; return gone })
		},
		catalog.HabitSkin: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			if half(w, ps, ship()); ship().Shield != ship().MaxShield {
				t.Fatal("its shield did not return")
			}
			ship().Shield = 0
			if w.Step(0.05); ship().Shield > ship().MaxShield/2 {
				t.Fatal("its shield returned twice")
			}
		},
		catalog.HabitBurst: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			seen(t, w, 6, func() bool { return len(shots(w, ps)) >= 10 })
		},
		catalog.HabitReach: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			if ship().WeaponRange <= catalog.DroneTypes[ship().Variant].WeaponRange {
				t.Fatal("it reaches no further")
			}
		},
		catalog.HabitDouble: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			inst := w.ensureSystem(ps.CurrentSystemID)
			seen(t, w, 9, func() bool { return len(inst.State.Drones) == 2 })
			image := &inst.State.Drones[1]
			if !image.Hunter.Double || image.Name != h.Name || image.DPS != 0 {
				t.Fatalf("the image is %+v", image)
			}
			hull := ship().Hull
			w.hitDroneLocked(inst, 1, ps.ID, catalog.WeaponAutocannon, 1, 1, 1)
			if len(inst.State.Drones) != 1 || ship().Hull != hull || h.fight.damage[ps.ID] != 0 || len(inst.State.Wrecks) > 0 {
				t.Fatal("one hit must end the image, and nothing else")
			}
		},
		catalog.HabitNurse: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			if half(w, ps, ship()); count(w, ps, "mender") != 1 {
				t.Fatal("no Mender came")
			}
		},
		catalog.HabitDance: func(t *testing.T, w *World, ps *PlayerSession, h *namedHunter, ship func() *catalog.DroneEntity) {
			if ship().Hunter.Dance <= 1 {
				t.Fatal("it weaves like the others")
			}
		},
	}
	for _, habit := range catalog.Hunters.Habits {
		t.Run(habit.ID, func(t *testing.T) {
			if tests[habit.ID] == nil {
				t.Fatal("this habit has no test")
			}
			w, ps, h, ship := awake(t, "hook", habit.ID, catalog.WeakMetal)
			tests[habit.ID](t, w, ps, h, ship)
		})
	}
}

func TestHunterWeaknesses(t *testing.T) {
	look := map[string]string{catalog.WeakRecoil: "widow"}
	for _, x := range catalog.Hunters.Weaknesses {
		t.Run(x.ID, func(t *testing.T) {
			l := look[x.ID]
			if l == "" {
				l = "hook"
			}
			w, ps, h, ship := awake(t, l, catalog.HabitVeil, x.ID)
			p, star := &ps.Player, w.stars[ps.CurrentSystemID]
			steps(w, 0.5)
			ship().Shield = 0
			h.fight.shielded = false
			gun, other := catalog.WeaponRailgun, catalog.WeaponRailgun
			closed, open := func() {}, func() {}
			beside := func(far float64) func() {
				return func() { p.X, p.Y = ship().X-far, ship().Y }
			}
			switch x.ID {
			case catalog.WeakBehind:
				closed = func() { beside(150)(); ship().Angle = math.Pi }
				open = func() { ship().Angle = 0 }
			case catalog.WeakClose:
				closed, open = beside(220), beside(120)
			case catalog.WeakAfar:
				closed, open = beside(200), beside(300)
			case catalog.WeakMetal:
				other = catalog.WeaponLance
			case catalog.WeakFire:
				gun = catalog.WeaponLance
			case catalog.WeakRecoil:
				open = func() {
					for range 200 {
						if w.Step(0.05); h.fight.recoil > 0 {
							return
						}
					}
				}
			case catalog.WeakTired:
				open = func() { h.fight.wait[x.ID] = 0; w.Step(0.05) }
			case catalog.WeakSun:
				open = func() { ship().X, ship().Y = star.StarRadius+200, 0 }
			case catalog.WeakStun:
				open = func() {
					ship().Shield = 1
					w.Step(0.05)
					hit(w, ps, ship(), gun, 20)
					w.Step(0.05)
				}
			case catalog.WeakSteady:
				open = func() {
					for range 20 {
						hit(w, ps, ship(), gun, 1)
						steps(w, 0.5)
					}
				}
			}
			closed()
			plain := hit(w, ps, ship(), other, 10)
			open()
			ship().Shield = 0
			more := hit(w, ps, ship(), gun, 10)
			if gun != other || x.ID == catalog.WeakMetal { // without what the kind of gun does to armour
				plain = 10 * (1 - catalog.DroneTypes[ship().Variant].Armour)
			}
			if want := x.Mult * 0.8; more < plain*want {
				t.Fatalf("a hit does %v, and %v where it hurts", plain, more)
			}
			if w.Step(0.05); !ship().Hunter.Weak {
				t.Fatal("nothing shows that it was hit where it hurts")
			}
			if ps.hunt(h).Weak {
				t.Fatal("the pilot knows its weakness at once")
			}
			for range 400 {
				if open(); ps.hunt(h).Weak {
					break
				}
				ship().Shield = 0
				hit(w, ps, ship(), gun, 60)
				ship().Hull = ship().MaxHull
			}
			if !ps.hunt(h).Weak {
				t.Fatal("the pilot never learns its weakness")
			}
		})
	}
}

// A pilot who leaves gives it time to heal, and then it goes.
func TestHunterHealsAndLeaves(t *testing.T) {
	w, ps, h, ship := awake(t, "hook", catalog.HabitVeil, catalog.WeakSun)
	hit(w, ps, ship(), catalog.WeaponRailgun, 4000)
	ps.Player.X += 1e5
	steps(w, 40)
	if h.fight == nil || ship().Hull != ship().MaxHull || len(h.fight.damage) != 0 {
		t.Fatal("it has not healed")
	}
	steps(w, 60)
	if h.fight != nil || h.State != catalog.HunterRoams || len(w.ensureSystem(ps.CurrentSystemID).State.Drones) != 0 {
		t.Fatal("it is still there")
	}
}

// Big ships make a hunter stronger, and never by itself what it has lost.
func TestHunterGrowsForBigShips(t *testing.T) {
	w, ps, _, ship := awake(t, "hook", catalog.HabitVeil, catalog.WeakSun)
	full := ship().MaxHull
	armed(w, ps, catalog.HullLeviathan, nil)
	hit(w, ps, ship(), catalog.WeaponRailgun, 2000)
	share := ship().Hull / ship().MaxHull
	w.Step(0.05)
	if got := ship().MaxHull / full; math.Abs(got-3.5) > 0.01 || math.Abs(ship().Hull/ship().MaxHull-share) > 0.01 {
		t.Fatalf("it is %.2f times as strong, with %.2f of its hull", got, ship().Hull/ship().MaxHull)
	}
}
