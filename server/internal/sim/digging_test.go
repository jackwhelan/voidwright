package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// digger is a starter ship beside a large vein of Ferrite, with nobody else around.
func digger(t *testing.T, way, more string) (*World, *PlayerSession, catalog.AsteroidNode) {
	t.Helper()
	w := newContractWorld(t)
	ps := w.players["worker"]
	ps.Online, ps.Connections = true, 1
	inst := w.ensureSystem("core-0")
	rock := &inst.State.Asteroids[0]
	rock.Amount, rock.MaxAmount = 75, 75
	ps.Player.X, ps.Player.Y = rock.X, rock.Y+50
	do(t, w, "worker", fmt.Sprintf(`{"type":"MINE","targetId":%q,"way":%q%s}`, rock.ID, way, more))
	return w, ps, *rock
}

// dig plays until the hold is full or the time is up, and returns the seconds it took.
func playDig(w *World, ps *PlayerSession, most float64, each func(sec float64)) float64 {
	sec := 0.0
	for ; sec < most && ps.Player.Order.Type == "MINE"; sec += 0.05 {
		w.Step(0.05)
		if ps.Player.Dig != nil {
			each(sec)
		}
	}
	return sec
}

func crackWell(t *testing.T, w *World, ps *PlayerSession, rest float64) func(float64) {
	rested := true
	return func(float64) {
		d := ps.dig
		if d.Core {
			if d.Ring <= catalog.Rules.Digging.Crack.RingAt {
				do(t, w, "worker", fmt.Sprintf(`{"type":"CRACK_CORE","ring":%g}`, d.Ring))
			}
			return
		}
		if d.Heat > 0.85 {
			rested = false
		} else if d.Heat < rest {
			rested = true
		}
		r, a := spotOn(&d.Veins[0], d.T)
		do(t, w, "worker", fmt.Sprintf(`{"type":"AIM_LASER","on":%v,"distance":%g,"angle":%g}`, rested, r, a+d.Turn))
	}
}

// chase flies to the nearest piece of ore, or round the nearest rock.
func chase(t *testing.T, w *World, ps *PlayerSession) func(float64) {
	return func(float64) {
		d, p := ps.dig, &ps.Player
		if !d.Near {
			return
		}
		best, tx, ty := math.Inf(1), p.X, p.Y
		for _, b := range d.Bits {
			if away := math.Hypot(b.X-p.X, b.Y-p.Y); away < best {
				best, tx, ty = away, b.X+b.VX*0.3, b.Y+b.VY*0.3
			}
		}
		if len(d.Bits) == 0 {
			for _, k := range d.Rocks {
				for _, s := range k.Weak {
					a := k.Turn + s.Angle
					x, y := k.X+math.Cos(a)*(k.Radius+25), k.Y+math.Sin(a)*(k.Radius+25)
					if away := math.Hypot(x-p.X, y-p.Y); away < best {
						best, tx, ty = away, x, y
					}
				}
			}
		}
		dx, dy := tx-p.X, ty-p.Y
		l := math.Max(20, math.Hypot(dx, dy))
		do(t, w, "worker", fmt.Sprintf(`{"type":"MANUAL_THRUST","x":%g,"y":%g}`, dx/l, dy/l))
	}
}

// chaseAiming does the same, and points the laser at the nearest spot that it can burn.
func chaseAiming(t *testing.T, w *World, ps *PlayerSession) func(float64) {
	fly := chase(t, w, ps)
	return func(sec float64) {
		fly(sec)
		p, best, aim := &ps.Player, catalog.Rules.Digging.Break.Reach, 0.0
		for _, k := range ps.dig.Rocks {
			for _, s := range k.Weak {
				a := k.Turn + s.Angle
				x, y := k.X+math.Cos(a)*k.Radius*0.86, k.Y+math.Sin(a)*k.Radius*0.86
				if away := math.Hypot(x-p.X, y-p.Y); away < best && math.Cos(a-math.Atan2(p.Y-k.Y, p.X-k.X)) > 0.12 {
					best, aim = away, math.Atan2(y-p.Y, x-p.X)
				}
			}
		}
		do(t, w, "worker", fmt.Sprintf(`{"type":"AIM_LASER","on":true,"angle":%g}`, aim))
	}
}

func TestMiningByHandIsQuicker(t *testing.T) {
	plain := 60 / 0.65
	for name, c := range map[string]struct {
		way       string
		from, to  float64
		play      func(*testing.T, *World, *PlayerSession) func(float64)
		countCore bool
	}{
		"crack, played well": {catalog.DigCrack, 30, plain * 0.55, func(t *testing.T, w *World, ps *PlayerSession) func(float64) { return crackWell(t, w, ps, 0.1) }, true},
		"crack, hands off":   {catalog.DigCrack, plain * 0.85, plain * 1.3, func(*testing.T, *World, *PlayerSession) func(float64) { return func(float64) {} }, false},
		"break, played well": {catalog.DigBreak, 25, plain * 0.75, chase, true},
	} {
		t.Run(name, func(t *testing.T) {
			w, ps, rock := digger(t, c.way, "")
			sec := playDig(w, ps, 200, c.play(t, w, ps))
			got := ps.Player.Cargo[rock.ResourceID]
			if w.cargoFitLocked(ps, rock.ResourceID) > 0 || got < 55 {
				t.Fatalf("%d units after %.0f s, order %v", got, sec, ps.Player.Order)
			}
			if sec < c.from || sec > c.to {
				t.Errorf("a hold took %.1f s, want %.0f to %.0f", sec, c.from, c.to)
			}
			t.Logf("%.1f s", sec)
			if ps.Player.Dig != nil || ps.dig != nil {
				t.Error("the work goes on with a full hold")
			}
			if left := w.ensureSystem("core-0").State.Asteroids[0].Amount; left != 75-got {
				t.Errorf("%d left in the vein of 75", left)
			}
		})
	}
}

// Played equally well, both ways are as fast while the ship aims, and aiming yourself is a little faster.
func TestBothWaysAreAsFast(t *testing.T) {
	average := func(way, more string, play func(*testing.T, *World, *PlayerSession) func(float64)) float64 {
		sum := 0.0
		for seed := range uint32(10) {
			w, ps, _ := digger(t, way, more)
			w.ensureSystem("core-0").State.Star.Seed += seed * 7919
			sum += playDig(w, ps, 200, play(t, w, ps))
		}
		return sum / 10
	}
	crack := average(catalog.DigCrack, "", func(t *testing.T, w *World, ps *PlayerSession) func(float64) { return crackWell(t, w, ps, 0.1) })
	ship := average(catalog.DigBreak, "", chase)
	self := average(catalog.DigBreak, `,"manual":true`, chaseAiming)
	t.Logf("crack %.1f s, break %.1f s, aiming too %.1f s", crack, ship, self)
	if math.Abs(ship/crack-1) > 0.05 {
		t.Errorf("with the ship aiming, a hold takes %.1f s against %.1f s", ship, crack)
	}
	if gain := 1 - self/ship; gain < 0.04 || gain > 0.15 {
		t.Errorf("aiming yourself is %.0f%% faster", gain*100)
	}
}

func TestAVeinIsEmptiedExactly(t *testing.T) {
	for _, way := range []string{catalog.DigCrack, catalog.DigBreak} {
		w, ps, rock := digger(t, way, "")
		w.ensureSystem("core-0").State.Asteroids[0].Amount = 23
		play := crackWell(t, w, ps, 0.1)
		if way == catalog.DigBreak {
			play = chase(t, w, ps)
		}
		sec := playDig(w, ps, 120, play)
		if got := ps.Player.Cargo[rock.ResourceID]; got != 23 || sec >= 120 {
			t.Errorf("%s: %d of 23 after %.0f s", way, got, sec)
		}
		for _, a := range w.ensureSystem("core-0").State.Asteroids {
			if a.ID == rock.ID {
				t.Errorf("%s: %d left", way, a.Amount)
			}
		}
	}
}

func TestTheLaserOverheats(t *testing.T) {
	w, ps, _ := digger(t, catalog.DigCrack, "")
	hot := false
	playDig(w, ps, 8, func(float64) {
		do(t, w, "worker", `{"type":"AIM_LASER","on":true,"distance":0.95,"angle":1}`)
		hot = hot || ps.dig.Cut > 2
	})
	if !hot {
		t.Error("never overheated while held for 8 seconds")
	}
}

func TestATapOnTheCore(t *testing.T) {
	for _, c := range []struct {
		ring float64 // how the client saw it, against the server's
		late float64
		good bool
	}{{0.3, 0, true}, {0.3, 0.4, true}, {0.3, 2, false}, {0.3, -0.5, false}, {0.8, 0, false}} {
		w, ps, _ := digger(t, catalog.DigCrack, "")
		for !(ps.dig != nil && ps.dig.Core) {
			w.Step(0.05)
		}
		d := ps.dig
		d.Ring = c.ring - c.late*catalog.Rules.Digging.Crack.RingSpeed
		do(t, w, "worker", fmt.Sprintf(`{"type":"CRACK_CORE","ring":%g}`, c.ring))
		if (d.Cracks == 1) != c.good || d.Cores != 1 {
			t.Errorf("%+v: %d good of %d", c, d.Cracks, d.Cores)
		}
		do(t, w, "worker", `{"type":"CRACK_CORE","ring":0.3}`)
		if d.Cores != 1 {
			t.Error("one core was opened twice")
		}
	}
}

func TestAimingByHand(t *testing.T) {
	w, ps, _ := digger(t, catalog.DigBreak, `,"manual":true`)
	playDig(w, ps, 5, func(float64) {})
	if len(ps.dig.Rocks) != 1 || len(ps.dig.Rocks[0].Weak) != 3 {
		t.Fatalf("rocks %+v", ps.dig.Rocks)
	}
	for _, s := range ps.dig.Rocks[0].Weak {
		if s.Left != 1 {
			t.Fatal("the laser fired by itself")
		}
	}
	playDig(w, ps, 15, func(float64) {
		k := ps.dig.Rocks[0]
		do(t, w, "worker", fmt.Sprintf(`{"type":"AIM_LASER","on":true,"angle":%g}`, math.Atan2(k.Y-ps.Player.Y, k.X-ps.Player.X)))
	})
	if len(ps.dig.Rocks) == 1 && len(ps.dig.Rocks[0].Weak) == 3 {
		t.Error("aiming at the asteroid burnt nothing in 15 seconds")
	}
}

func TestMiningByHandEnds(t *testing.T) {
	for _, cmd := range []string{`{"type":"STOP"}`, `{"type":"MOVE_TO","x":900,"y":900}`, fmt.Sprintf(`{"type":"DOCK","targetId":%q}`, cradleDock)} {
		w, ps, _ := digger(t, catalog.DigBreak, "")
		steps(w, 3)
		if ps.Player.Dig == nil || !ps.Player.Dig.Near {
			t.Fatal("not at work")
		}
		do(t, w, "worker", cmd)
		w.Step(0.05)
		if ps.Player.Dig != nil || ps.dig != nil {
			t.Errorf("%s: still at work", cmd)
		}
	}
	// Plain mining of the same asteroid takes over, and the other way round.
	w, ps, rock := digger(t, catalog.DigCrack, "")
	steps(w, 2)
	do(t, w, "worker", fmt.Sprintf(`{"type":"MINE","targetId":%q}`, rock.ID))
	w.Step(0.05)
	if ps.Player.Dig != nil || ps.Player.Order.Type != "MINE" {
		t.Error("plain mining kept the work by hand")
	}
	refuse(t, w, "worker", fmt.Sprintf(`{"type":"MINE","targetId":%q,"way":"magic"}`, rock.ID))
	refuse(t, w, "worker", fmt.Sprintf(`{"type":"SALVAGE","targetId":%q,"way":"crack"}`, rock.ID))
	// Aiming with nothing to aim at does no harm.
	do(t, w, "worker", `{"type":"AIM_LASER","on":true,"distance":1e300,"angle":1e300}`)
	do(t, w, "worker", `{"type":"CRACK_CORE","ring":0.3}`)
}

// Two pilots on one vein never get more than it holds.
func TestTwoDiggersShareAVein(t *testing.T) {
	w, ps, rock := digger(t, catalog.DigBreak, "")
	other := w.players["issuer"]
	other.Online, other.Connections, other.CurrentSystemID = true, 1, "core-0"
	other.Player.DockedStationID = nil
	other.Player.X, other.Player.Y = rock.X-50, rock.Y
	w.ensureSystem("core-0").State.Asteroids[0].Amount = 30
	had := other.Player.Cargo[rock.ResourceID]
	do(t, w, "issuer", fmt.Sprintf(`{"type":"MINE","targetId":%q,"way":"crack"}`, rock.ID))
	playDig(w, ps, 120, chase(t, w, ps))
	steps(w, 60)
	if got := ps.Player.Cargo[rock.ResourceID] + other.Player.Cargo[rock.ResourceID] - had; got != 30 {
		t.Errorf("%d units came out of a vein of 30", got)
	}
}

// What a client hears each second while ore drifts about.
func TestDigViewIsSmall(t *testing.T) {
	w, ps, _ := digger(t, catalog.DigBreak, "")
	most := 0
	playDig(w, ps, 60, func(float64) {
		b, _ := json.Marshal(ps.Player.Dig)
		most = max(most, len(b))
	})
	if most > 2500 {
		t.Errorf("one view is %d bytes", most)
	}
}

// tests/digging.test.ts holds the client to the same places.
func TestWhereTheBrightSpotIs(t *testing.T) {
	v := &catalog.DigVein{Points: [][2]float64{{0.2, 0}, {0.5, 0.3}, {0.8, -0.1}}, At: 0.25, Speed: 0.1}
	for _, c := range []struct{ t, r, angle float64 }{{0, 0.35, 0.15}, {5, 0.65, 0.1}, {7.5, 0.8, -0.1}, {12.5, 0.5, 0.3}, {20, 0.35, 0.15}} {
		r, angle := spotOn(v, c.t)
		if math.Abs(r-c.r) > 1e-9 || math.Abs(angle-c.angle) > 1e-9 {
			t.Errorf("after %v s the spot is at %v, %v, not %v, %v", c.t, r, angle, c.r, c.angle)
		}
	}
}
