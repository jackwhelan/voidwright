package sim

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// atStronghold puts a tough pilot beside a stronghold.
func atStronghold(w *World, id string, h *stronghold) *PlayerSession {
	ps, _ := away(w, id, h.SystemID)
	ps.Player.X, ps.Player.Y = h.X+450, h.Y
	return ps
}

// besiege is how a cruiser fights here: it circles, shoots at drones while there are many, and otherwise at an open part, each until it is
// gone.
func besiege(t *testing.T, w *World, ps *PlayerSession, inst *SystemInstance) {
	t.Helper()
	p := &ps.Player
	p.Hull = math.Max(p.Hull, 1e5) // never dies
	var target *catalog.DroneEntity
	// Those that hit hardest from afar first, then whatever is near.
	first := map[string]float64{"marksman": 2000, "sentinel": 1000, "mender": 500}
	worth := func(d *catalog.DroneEntity) float64 { return math.Hypot(d.X-p.X, d.Y-p.Y) - first[d.Variant] }
	crew, way := 0, 0.7
	for _, d := range inst.State.Drones {
		if d.Beam != nil && d.Beam.SecLeft > 0 && catalog.DroneTypes[d.Variant].Fixed {
			way = -0.7 // out of its path
		}
		if d.Beam != nil && d.Beam.SecLeft > 0 && d.Beam.SecLeft < 0.5 {
			do(t, w, ps.ID, `{"type":"BRACE"}`)
		}
		if !catalog.DroneTypes[d.Variant].Fixed {
			crew++
		}
	}
	for i := range inst.State.Drones {
		d := &inst.State.Drones[i]
		if catalog.DroneTypes[d.Variant].Fixed != (crew > 2) && !d.Covered && (target == nil || worth(d) < worth(target)) {
			target = d
		}
		if p.Aim != nil && p.Aim.TargetID == d.ID {
			target = d
			break
		}
	}
	if target == nil {
		return
	}
	dx, dy := target.X-p.X, target.Y-p.Y
	dist := math.Hypot(dx, dy)
	in := clamp((dist-380)/150, -1, 1)
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"MANUAL_THRUST","x":%f,"y":%f}`, dx/dist*in-dy/dist*way, dy/dist*in+dx/dist*way))
	do(t, w, ps.ID, fmt.Sprintf(`{"type":"AIM","angle":%f,"firing":%t,"targetId":"%s"}`, math.Atan2(dy, dx), p.WeaponHeat < 0.9, target.ID))
}

// siegeTime is how long a fleet takes to beat a stronghold, or limit, and the damage each ship takes in a minute.
func siegeTime(t *testing.T, level int, limit float64, fleet ...catalog.HullID) (sec, hurt float64) {
	t.Helper()
	w := newContractWorld(t)
	h := w.strongholds[level-1]
	inst := w.ensureSystem(h.SystemID)
	inst.State.Derelicts = nil
	guns := []string{"railgun", "weapon", "autocannon", "railgun"}
	var pilots []*scriptedPilot
	for i, chassis := range fleet {
		id := fmt.Sprintf("pilot-%d", i)
		_, _ = w.RegisterNewPlayer(id, id)
		ps := atStronghold(w, id, h)
		if catalog.Hulls[chassis].Heavy {
			if err := w.UseTestTool(id, ToolCruiser); err != nil {
				t.Fatal(err)
			}
			ps.Player.X, ps.Player.Y = h.X+450, h.Y+float64(i)*60
			pilots = append(pilots, &scriptedPilot{ps: ps})
			continue
		}
		pilots = append(pilots, armed(w, ps, chassis, repeat(guns[i%len(guns)]+"_t3", catalog.Hulls[chassis].Mounts)))
	}
	w.openStrongholdLocked(h)
	for ; sec < limit && h.State == catalog.StrongholdFight; sec += 0.05 {
		before := 0.0
		for _, s := range pilots {
			if isHeavy(&s.ps.Player) {
				besiege(t, w, s.ps, inst)
			} else {
				s.act(t, w, inst, sec)
			}
			before += vitality(s.ps)
		}
		w.Step(0.05)
		for _, s := range pilots {
			before -= vitality(s.ps)
		}
		hurt += math.Max(0, before)
	}
	return sec, hurt / float64(len(fleet)) / (sec / 60)
}

func TestMeasuredSieges(t *testing.T) {
	aegis, halberd, rampart := catalog.HullAegis, catalog.HullHalberd, catalog.HullRampart
	for _, tc := range []struct {
		level int
		fleet []catalog.HullID
	}{
		{1, []catalog.HullID{aegis}}, {1, []catalog.HullID{rampart}}, {1, slices.Repeat([]catalog.HullID{aegis}, 4)}, {1, slices.Repeat([]catalog.HullID{halberd}, 2)},
		{2, []catalog.HullID{rampart}}, {2, slices.Repeat([]catalog.HullID{rampart}, 2)}, {2, slices.Repeat([]catalog.HullID{aegis}, 6)},
		{3, []catalog.HullID{rampart}}, {3, slices.Repeat([]catalog.HullID{rampart}, 3)}, {3, slices.Repeat([]catalog.HullID{aegis}, 8)},
	} {
		t.Run(fmt.Sprintf("%d/%d %s", tc.level, len(tc.fleet), tc.fleet[0]), func(t *testing.T) {
			t.Parallel()
			sec, hurt := siegeTime(t, tc.level, 2400, tc.fleet...)
			t.Logf("level %d, %d %s: %.1f min, each takes %.0f damage a minute", tc.level, len(tc.fleet), tc.fleet[0], sec/60, hurt)
		})
	}
}
