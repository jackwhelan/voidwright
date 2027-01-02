package sim

import (
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// longShip gives a pilot a ship with a frigate's outline, pointing along the x axis.
func longShip(t *testing.T, ps *PlayerSession) (line, radius float64) {
	t.Helper()
	old := catalog.Hulls[ps.Player.HullID]
	t.Cleanup(func() { catalog.Hulls[old.ID] = old })
	long := old
	long.Length, long.HitLine, long.HitRadius, long.Pilots = 74, 19, 18, 1.5
	catalog.Hulls[old.ID] = long
	ps.Player.Hull, ps.Player.Angle = 1e6, 0
	return long.HitLine, long.HitRadius
}

func TestShotsHitAllAlongALongHull(t *testing.T) {
	for _, dt := range []float64{0.05, 0.016} {
		w, ps, inst := duel(t, 300)
		line, radius := longShip(t, ps)
		inst.State.Drones = nil
		p := &ps.Player
		p.ShipID = p.Flown().ID
		for name, c := range map[string]struct {
			x, y, angle float64 // where the shot crosses, from the ship's centre, and its course
			hit         bool
		}{
			"bow":                      {line, 0, math.Pi / 2, true},
			"stern":                    {-line, 0, math.Pi / 2, true},
			"just before the bow":      {line + radius - 2, 0, math.Pi / 2, true},
			"past the bow":             {line + radius + 2, 0, math.Pi / 2, false},
			"along the side":           {0, radius - 2, 0, true},
			"past the side":            {0, radius + 2, 0, false},
			"through at a small angle": {10, 0, 0.3, true},
		} {
			for _, dir := range []float64{1, -1} {
				speed := 700.0 * dir
				vx, vy := math.Cos(c.angle)*speed, math.Sin(c.angle)*speed
				p.VX, p.VY, p.Angle = 0, 0, 0
				before := vitality(ps)
				inst.State.Projectiles = []catalog.ProjectileEntity{{ID: "s", X: p.X + c.x - vx*0.2, Y: p.Y + c.y - vy*0.2, VX: vx, VY: vy, Life: 0.4, Damage: 500}}
				for range int(0.35 / dt) {
					w.stepSystemProjectiles(inst, dt)
				}
				if hit := vitality(ps) < before-100; hit != c.hit {
					t.Errorf("%s, step %v, direction %v: hit = %v", name, dt, dir, hit)
				}
			}
		}
	}
}

func TestALongShipTurnsItsOutline(t *testing.T) {
	_, ps, _ := duel(t, 300)
	line, _ := longShip(t, ps)
	p := &ps.Player
	p.Angle = math.Pi / 2
	if x, y := nearestOnHull(p, p.X, p.Y+500); math.Abs(x-p.X) > 1e-9 || math.Abs(y-p.Y-line) > 1e-9 {
		t.Fatalf("the bow is at %.1f, %.1f from the centre", x-p.X, y-p.Y)
	}
	if d := hullDistance(p, p.X-50, p.Y+line-1, p.X+50, p.Y+line-1); d != 0 {
		t.Fatalf("a line across the bow is %.1f away", d)
	}
}

// A drone keeps its distance from the hull, wherever it comes from.
func TestDronesKeepTheirDistanceFromALongHull(t *testing.T) {
	for _, kind := range []string{"scout", "swarm", "warden"} {
		if _, ok := catalog.DroneTypes[kind]; !ok {
			t.Fatalf("no drone %q", kind)
		}
		def := catalog.DroneTypes[kind]
		w, ps, inst := duel(t, 120)
		longShip(t, ps)
		d := &inst.State.Drones[0]
		d.Variant, d.DPS, d.Hull, d.Slot = kind, 0, 1e6, 1
		closest := math.Inf(1)
		run(w, 4, 0.05)
		for range 200 {
			ps.Player.Hull = 1e6
			w.Step(0.05)
			hx, hy := nearestOnHull(&ps.Player, d.X, d.Y)
			closest = math.Min(closest, math.Hypot(d.X-hx, d.Y-hy))
		}
		if closest < def.Standoff*0.6 {
			t.Errorf("%s came within %.0f of the hull, its distance is %.0f", kind, closest, def.Standoff)
		}
	}
}

// A mine and a beam that would miss the centre hit the bow.
func TestMinesAndBeamsFindTheBow(t *testing.T) {
	w, ps, inst := duel(t, 300)
	line, _ := longShip(t, ps)
	p, m := &ps.Player, mineRules
	mine := catalog.ProjectileEntity{ID: "m", Kind: catalog.ShotMine, X: p.X + line + m.Radius - 2, Y: p.Y, Life: 1, Damage: m.Damage}
	if !w.stepMineLocked(inst, mine, nil) {
		t.Error("a mine by the bow did nothing")
	}
	mine.X += 4
	if w.stepMineLocked(inst, mine, nil) {
		t.Error("a mine out of reach went off")
	}
	dr := catalog.DroneEntity{Variant: "sentinel", X: p.X + line, Y: p.Y + 200, Beam: &catalog.DroneBeam{Angle: -math.Pi / 2, SecLeft: 0.01}}
	before := vitality(ps)
	w.stepDroneBeamLocked(&inst.State, &dr, nil, 0.05)
	if before-vitality(ps) < 50 {
		t.Error("a beam across the bow did nothing")
	}
}

func TestBigShipsCountForMorePilots(t *testing.T) {
	w := newContractWorld(t)
	n := w.nests[0]
	a, b := atNest(w, "worker", n), atNest(w, "issuer", n)
	longShip(t, a) // both fly the same kind
	if got := strengthOfAll([]*PlayerSession{a, b}); got != 3 {
		t.Fatalf("two frigates count for %v pilots, want 3", got)
	}
	n.damage[a.ID], n.damage["gone"] = n.DamageNeed, n.DamageNeed
	if got := w.helpStrengthLocked(n); got != 2.5 {
		t.Fatalf("helpers count for %v, want 2.5", got)
	}
	d := catalog.Encounters.Nest
	n.Wave = 1
	base := len(nestWave(&n.HiveNest, float64(d.Pilots)))
	if got := len(nestWave(&n.HiveNest, float64(d.Pilots)+1.5)) - base; got != int(1.5*float64(d.ExtraDrones)) {
		t.Fatalf("%d extra drones for a frigate more", got)
	}
}
