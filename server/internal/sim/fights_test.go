package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// The fights that docs/plans/combat.md and docs/plans/shipyard.md give numbers for. `go test -v -run Measured`
// prints them.

// scriptedPilot circles its target within reach of all its guns, leads its shots, and stops before it overheats.
type scriptedPilot struct {
	ps      *PlayerSession
	resting bool
}

// armed puts a pilot in a new ship with tier III shields and the guns given.
func armed(w *World, ps *PlayerSession, chassis catalog.HullID, mounts []string) *scriptedPilot {
	p := &ps.Player
	p.ShipID = addShip(p, chassis)
	copy(p.Flown().Mounts, mounts)
	p.Flown().Core[catalog.SlotShield] = "shield_t3"
	syncOwned(p)
	stats := w.computeStats(ps)
	p.Hull, p.Shield, p.Missiles = stats.MaxHull, stats.MaxShield, stats.Magazine
	return &scriptedPilot{ps: ps}
}

func (s *scriptedPilot) act(t *testing.T, w *World, inst *SystemInstance, sec float64) {
	t.Helper()
	ps, p, stats := s.ps, &s.ps.Player, w.computeStats(s.ps)
	reach := stats.WeaponRange
	for _, g := range stats.Guns {
		reach = math.Min(reach, g.Range)
	}
	reach *= 0.75
	order := map[string]int{"warden": 3, "mender": 2, "carrier": 2, "sentinel": 1, catalog.DronePylon: -1, catalog.DroneHangar: -1, catalog.DroneHeart: -1}
	away := func(d *catalog.DroneEntity) float64 { return math.Hypot(d.X-p.X, d.Y-p.Y) }
	var target *catalog.DroneEntity
	for i := range inst.State.Drones {
		d := &inst.State.Drones[i]
		if closedTo(ps, d) {
			continue
		}
		if target == nil || order[d.Variant] > order[target.Variant] || order[d.Variant] == order[target.Variant] && away(d) < away(target) {
			target = d
		}
	}
	if target == nil {
		return
	}
	dx, dy, dist := target.X-p.X, target.Y-p.Y, away(target)
	side := math.Copysign(0.8, math.Sin(sec*0.9)) // changes direction every few seconds
	in := clamp((dist-reach)/60, -1, 1)
	mx, my := dx/dist*in-dy/dist*side, dy/dist*in+dx/dist*side
	n := math.Max(1, math.Hypot(mx, my))
	raw, _ := json.Marshal(map[string]any{"type": "MANUAL_THRUST", "x": mx / n, "y": my / n})
	do(t, w, ps.ID, string(raw))
	s.resting = p.WeaponHeat > 0.85 || s.resting && p.WeaponHeat > 0
	aimAt(t, w, ps, *target, !s.resting && dist < stats.WeaponRange*1.05)
	p.Hull = math.Max(p.Hull, 5000) // never dies
}

// clearTime is how long a pilot takes to destroy a group, or limit if some are left.
func clearTime(t *testing.T, chassis catalog.HullID, mounts []string, limit float64, group ...string) (sec float64) {
	t.Helper()
	w, ps, inst := pack(t, group...)
	pilot := armed(w, ps, chassis, mounts)
	for ; sec < limit && len(inst.State.Drones) > 0; sec += 0.05 {
		pilot.act(t, w, inst, sec)
		w.Step(0.05)
	}
	return sec
}

// nestTime is how long pilots with these guns take to beat a nest, or limit.
func nestTime(t *testing.T, chassis catalog.HullID, slot int, limit float64, crews ...[]string) float64 {
	t.Helper()
	w := newContractWorld(t)
	n := w.nests[slot]
	var pilots []*scriptedPilot
	for i, mounts := range crews {
		id := fmt.Sprintf("pilot-%d", i)
		_, _ = w.RegisterNewPlayer(id, id)
		pilots = append(pilots, armed(w, atNest(w, id, n), chassis, mounts))
	}
	inst := w.ensureSystem(n.SystemID)
	n.State = catalog.NestWaves
	sec := 0.0
	for ; sec < limit && w.nests[slot] == n && n.awake(); sec += 0.05 {
		for _, s := range pilots {
			s.act(t, w, inst, sec)
		}
		w.Step(0.05)
	}
	return sec
}

func repeat(id string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = id
	}
	return out
}

func TestMeasuredFightsWithSeveralGuns(t *testing.T) {
	groups := map[string][]string{
		"sentinel":             {"sentinel"},
		"sentinel and helpers": {"sentinel", "warden", "mender", "scout", "scout"},
		"sentinel and swarm":   {"sentinel", "mender", "swarm", "swarm", "swarm", "swarm", "swarm", "swarm"},
	}
	saved, fights := 0.0, 0.0
	for name, group := range groups {
		for _, gun := range []string{"autocannon_t3", "railgun_t3", "weapon_t3", "missiles_t3"} {
			one := clearTime(t, catalog.HullAegis, []string{gun}, 300, group...)
			four := clearTime(t, catalog.HullAegis, repeat(gun, 4), 300, group...)
			t.Logf("%-21s %-14s 1 gun %5.1f s, 4 guns %5.1f s, %3.0f%% less time", name, gun, one, four, 100*(1-four/one))
			saved, fights = saved+1-four/one, fights+1
		}
		mix := clearTime(t, catalog.HullAegis, []string{"weapon_t3", "autocannon_t3", "railgun_t3", "missiles_t3"}, 300, group...)
		t.Logf("%-21s one of each %.1f s", name, mix)
	}
	if saved /= fights; saved < 0.25 || saved > 0.4 {
		t.Errorf("four guns save %.0f%% of the time of one, not the planned 25 to 40%%", saved*100)
	} else {
		t.Logf("four guns save %.0f%% of the time", saved*100)
	}
}

// Another weapon must never make a long fight longer.
func TestAnotherWeaponNeverHurts(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	for _, tc := range [][2]string{{"autocannon_t2", "missiles_t2"}, {"railgun_t1", "missiles_t1"}, {"weapon_t2", "missiles_t2"}, {"railgun_t3", "missiles_t3"}, {"weapon_t1", "missiles_t2"}, {"autocannon_t2", "railgun_t1"}} {
		gun := tc[0]
		one := clearTime(t, catalog.HullAegis, []string{gun}, 400, "sentinel", "warden", "mender", "scout", "scout")
		for _, both := range [][]string{{gun, tc[1]}, {tc[1], gun}} {
			if two := clearTime(t, catalog.HullAegis, both, 400, "sentinel", "warden", "mender", "scout", "scout"); two > one*1.05 {
				t.Errorf("%v take %.0f s, and %s alone %.0f", both, two, gun, one)
			}
		}
	}
}

// Pilots who dodge and fall back take about half as long again as these, who cannot die.
func TestMeasuredNests(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	for _, n := range []int{1, 2, 4} {
		crew := [][]string{repeat("railgun_t3", n), repeat("weapon_t3", n), repeat("autocannon_t3", n)}
		for slot := range 2 {
			sec := nestTime(t, catalog.HullAegis, slot, 600, crew...)
			t.Logf("nest %d, 3 pilots with %d guns each: %.0f s", slot, n, sec)
			if sec < 115 || sec > 300 {
				t.Errorf("nest %d falls in %.0f s to 3 pilots with %d guns each", slot, sec, n)
			}
		}
	}
}

// What a frigate adds over the Aegis before it, for docs/plans/capital-ships.md.
func TestMeasuredFrigateFights(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	groups := map[string][]string{
		"4 swarm drones":     {"swarm", "swarm", "swarm", "swarm"},
		"warden and 2":       {"warden", "marksman", "mender"},
		"sentinel and wards": {"sentinel", "warden", "mender", "scout", "scout"},
	}
	for name, group := range groups {
		aegis := clearTime(t, catalog.HullAegis, repeat("railgun_t3", 4), 120, group...)
		halberd := clearTime(t, catalog.HullHalberd, repeat("railgun_t3", 5), 120, group...)
		t.Logf("%s: Aegis %.1f s, Halberd %.1f s", name, aegis, halberd)
		if halberd > aegis*1.15 {
			t.Errorf("%s takes a Halberd %.1f s and an Aegis %.1f s", name, halberd, aegis)
		}
	}
	// A nest counts a frigate as 1.5 pilots, so it lasts about as long against either.
	guns := []string{"railgun_t3", "weapon_t3", "autocannon_t3"}
	for slot := range 2 {
		for _, pilots := range []int{2, 3} {
			var small, big [][]string
			for _, gun := range guns[:pilots] {
				small, big = append(small, repeat(gun, 4)), append(big, repeat(gun, 5))
			}
			aegis := nestTime(t, catalog.HullAegis, slot, 600, small...)
			halberd := nestTime(t, catalog.HullHalberd, slot, 600, big...)
			t.Logf("nest %d, %d pilots: Aegis %.0f s, Halberd %.0f s", slot, pilots, aegis, halberd)
			if halberd < 0.7*aegis || halberd > 1.3*aegis {
				t.Errorf("nest %d falls to %d Halberds in %.0f s and to as many Aegises in %.0f s", slot, pilots, halberd, aegis)
			}
		}
	}
}
