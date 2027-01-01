package sim

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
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
	if came < 150 || came > 250 {
		t.Errorf("%d of 400 ambushes had a Snare", came)
	}
	inst.State.Drones = nil
	w.sendHunterLocked(ps)
	if snares(inst) != 1 {
		t.Errorf("%d Snares with the carrier", snares(inst))
	}
}

// A small ship that can't win gets away from any ambush with a Snare, if it runs within 6 seconds of its arrival, after a warning of 20.
func TestSmallShipsOutrunASnare(t *testing.T) {
	t.Parallel()
	const waits = 6.0
	hold := catalog.DroneTypes[catalog.DroneSnare].Hold.Radius
	for _, hull := range []catalog.HullID{"vesper", "kestrel", "aegis", "meridian", "freighter", "halberd", "auger"} {
		slowest, worst := 0.0, 1.0
		for _, group := range catalog.Encounters.Ambush.Groups {
			w, ps, inst := flying(t, ToolCruiser)
			p, shield := &ps.Player, fmt.Sprintf("shield_t%d", group.Hazard)
			p.ShipID = addShip(p, hull)
			if !catalog.Hulls[hull].Heavy {
				p.Flown().Core[catalog.SlotShield] = shield
			}
			p.Flown().Mounts = make([]string, len(p.Flown().Mounts)) // it does not fight back
			syncOwned(p)
			stats := w.computeStats(ps)
			p.X, p.Y, p.DockedStationID, p.Hull, p.Shield = 3000, 0, nil, stats.MaxHull, stats.MaxShield
			ship := p.ShipID
			rng := prng.NewSeededRng(7)
			for _, dr := range w.addVisitorsLocked(inst, rng, append(slices.Clone(group.Drones), catalog.DroneSnare), p.X-catalog.Encounters.Ambush.Distance, 0, p.X, 0, "") {
				dr.AlertLeft, dr.AlertedBy = catalog.Encounters.Ambush.AlertSec, ps.ID
			}
			snare := func() *catalog.DroneEntity { return &inst.State.Drones[len(inst.State.Drones)-1] }
			steps(w, waits)
			held, sec := w.heldLocked(ps), 0.0
			for ; sec < 60 && p.ShipID == ship && math.Hypot(snare().X-p.X, snare().Y-p.Y) < hold+120; sec += 0.05 {
				x, y := p.X+500, 0.0
				p.Order = catalog.ShipOrder{Type: "MOVE_TO", X: &x, Y: &y}
				w.Step(0.05)
			}
			slowest, worst = math.Max(slowest, sec), math.Min(worst, p.Hull/stats.MaxHull)
			if !held || p.ShipID != ship || sec > 30 {
				t.Errorf("%s, held %v, did not get away from %v: %.1f s", hull, held, group.Drones, sec)
			}
		}
		t.Logf("%-9s gets away in at most %4.1f s, with at least %3.0f%% of its hull", hull, slowest, worst*100)
	}
}

// Inside its circle nobody docks. A ship that was told to waits beside the station, and docks once it is free.
func TestASnareStopsDocking(t *testing.T) {
	w, ps, inst := flying(t, ToolCruiser, catalog.DroneSnare)
	inst.State.Stations = append(inst.State.Stations, catalog.StationEntity{ID: "pier", Name: "Pier", X: 2500, DockRadius: 90})
	p, st := &ps.Player, &inst.State.Stations[len(inst.State.Stations)-1]
	p.DockedStationID = nil
	p.X, p.Y = st.X+30, st.Y
	dr := &inst.State.Drones[0]
	keep := func() { dr.X, dr.Y, dr.VX, dr.VY, dr.Hull = st.X+400, st.Y, 0, 0, dr.MaxHull }
	keep()
	do(t, w, ps.ID, `{"type":"DOCK","targetId":"`+st.ID+`"}`)
	if !heard(ps, "keeps you from docking") {
		t.Error("not told")
	}
	stepFor(w, 3, keep)
	if p.DockedStationID != nil || p.Order.Type != "DOCK" {
		t.Fatalf("docked %v, order %+v", p.DockedStationID, p.Order)
	}
	inst.State.Drones = nil
	steps(w, 1)
	if p.DockedStationID == nil {
		t.Error("did not dock once it was gone")
	}
}

// It stays behind the strongest drone of its group, from where its circle still reaches the pilot.
func TestASnareHidesBehindTheStrongest(t *testing.T) {
	w, ps, inst := flying(t, ToolMonolith)
	ps.Player.X, ps.Player.Y, ps.Player.DockedStationID = 2500, 0, nil
	ps.Player.Flown().Mounts = make([]string, len(ps.Player.Flown().Mounts))
	w.sendHunterLocked(ps)
	steps(w, 25)
	away := map[string]float64{}
	for _, dr := range inst.State.Drones {
		away[dr.Variant] = math.Hypot(dr.X-ps.Player.X, dr.Y-ps.Player.Y)
	}
	if away[catalog.DroneSnare] < away["carrier"]+80 || !w.heldLocked(ps) {
		t.Errorf("%v, held %v", away, w.heldLocked(ps))
	}
}
