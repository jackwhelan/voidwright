package sim

import (
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Nobody jumps from inside a Snare's circle, and a jump that was charging waits.
func TestASnareStopsJumps(t *testing.T) {
	w, ps, inst := flying(t, ToolCruiser, catalog.DroneSnare)
	p, dr := &ps.Player, &inst.State.Drones[0]
	hold := catalog.DroneTypes[catalog.DroneSnare].Hold.Radius
	to, near := "", 1e9
	for id, s := range w.stars {
		if d := starDist(w.stars[ps.CurrentSystemID], s); d > 0 && d < near {
			to, near = id, d
		}
	}
	ps.Charted[to] = true
	jump := `{"type":"JUMP_SYSTEM","targetSystemId":"` + to + `"}`
	p.DockedStationID = nil

	p.X, p.Y = dr.X+hold+60, dr.Y
	do(t, w, ps.ID, jump)
	p.X = dr.X + hold - 60
	left := p.JumpSpool.Remaining
	steps(w, 1)
	if p.JumpSpool == nil || p.JumpSpool.Remaining != left {
		t.Fatalf("the jump went on charging: %+v", p.JumpSpool)
	}
	do(t, w, ps.ID, `{"type":"CANCEL_JUMP"}`)
	refuse(t, w, ps.ID, jump)
	ps.InstantJump = true
	refuse(t, w, ps.ID, jump)
	ps.InstantJump = false

	inst.State.Drones = nil // destroyed
	do(t, w, ps.ID, jump)
	steps(w, p.JumpSpool.Remaining+1)
	if p.JumpTransit == nil && ps.CurrentSystemID != to {
		t.Error("still held")
	}
}

// Any ambush can bring one, and the carrier that hunts big ships always does.
func TestSnaresComeWithAmbushesAndHunters(t *testing.T) {
	snares := func(inst *SystemInstance) (n int) {
		for _, dr := range inst.State.Drones {
			if dr.Variant == catalog.DroneSnare {
				n++
			}
		}
		return n
	}
	w, ps, inst := flying(t, ToolMonolith)
	ps.Player.DockedStationID = nil
	came := 0
	for i := range 400 {
		w.simTime, inst.State.Drones = float64(i), nil
		w.ambushLocked(ps, inst, catalog.Encounters.Ambush.SnareChance)
		came += snares(inst)
	}
	if came < 60 || came > 140 {
		t.Errorf("%d of 400 ambushes had a Snare", came)
	}
	inst.State.Drones = nil
	w.sendHunterLocked(ps)
	if snares(inst) != 1 {
		t.Errorf("%d Snares with the carrier", snares(inst))
	}
}
