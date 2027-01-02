package sim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Pilots who only pretend, so that a wing can be tried in solo. They are in the world like anybody else, but are never
// saved, so they are gone once the game is opened again.

const (
	pretendSight = 1100.0
	pretendNear  = 170.0
	pretendLead  = 15.0 // seconds in a system before one who leads flies on
)

var pretendNames = []string{"Ana (test)", "Ben (test)"}

// partyForTestLocked brings two such pilots, one of whom asks to fly together. Used in a wing, it changes who leads.
func (w *World) partyForTestLocked(ps *PlayerSession) string {
	if ps.party == nil {
		ps.partyAsks = nil
		for _, g := range slices.Clone(w.parties) { // from the last time
			w.dropPretendLocked(g)
		}
		first := "test-0"
		g := &party{id: w.genID("wing"), leader: first, at: ps.CurrentSystemID}
		w.parties = append(w.parties, g)
		for i, name := range pretendNames {
			o := w.newDefaultSession(fmt.Sprintf("test-%d", i), name)
			o.pretend, o.Online, o.Connections = true, true, 1
			w.players[o.ID] = o
			w.bringPretendLocked(o, ps, float64(i))
			w.joinPartyLocked(g, o)
		}
		ps.partyAsks = []partyAsk{{from: first, until: w.simTime + catalog.Rules.Wing.AskSec}}
		return strings.Join(pretendNames, " and ") + " are here, and ask you to fly together. Close this page and say yes. Tap this again to change who leads."
	}
	g := ps.party
	if g.leader != ps.ID {
		w.leadLocked(g, ps)
		for _, m := range g.members {
			m.follows = m.ps.pretend
		}
		return "You lead now, and both follow you. Jump somewhere, or look for a fight."
	}
	for _, m := range g.members {
		if m.ps.pretend {
			w.leadLocked(g, m.ps)
			break
		}
	}
	for _, m := range g.members {
		m.follows = m.ps.pretend && m.ps.ID != g.leader
	}
	return g.leading().ps.Callsign + " leads now, and flies to the next system after a while. Press Follow to go along."
}

// bringPretendLocked puts one beside a pilot, with a ship that can keep up.
func (w *World) bringPretendLocked(o, ps *PlayerSession, turn float64) {
	o.CurrentSystemID = ps.CurrentSystemID
	o.pretendFor = 0
	p := &o.Player
	p.DockedStationID, p.JumpSpool, p.JumpTransit = nil, nil, nil
	p.X, p.Y = ps.Player.X+pretendNear*math.Cos(2+turn*2), ps.Player.Y+pretendNear*math.Sin(2+turn*2)
	p.Order = catalog.ShipOrder{Type: "IDLE"}
	w.restoreShipLocked(o)
}

// stepPretendLocked does what such a pilot would do: fight beside the others, stay near them, and fly on when leading.
func (w *World) stepPretendLocked(g *party, m *partyMember, dt float64) {
	ps, p := m.ps, &m.ps.Player
	var real *PlayerSession
	for _, o := range g.members {
		if !o.ps.pretend {
			real = o.ps
		}
	}
	ps.Online = true
	p.Fuel = w.computeStats(ps).MaxFuel
	if real == nil || p.JumpTransit != nil || p.JumpSpool != nil {
		return
	}
	if stats := w.computeStats(ps); p.Hull < stats.MaxHull*0.3 { // they have no time to be repaired
		w.restoreShipLocked(ps)
	}
	if p.DockedStationID != nil || ps.CurrentSystemID != real.CurrentSystemID && g.leader != ps.ID && !m.follows {
		w.bringPretendLocked(ps, real, 0) // they lost a ship, or the way
	}
	m.follows = g.leader != ps.ID
	if ps.CurrentSystemID != real.CurrentSystemID {
		ps.pretendFor = 0
		return // the others catch up
	}
	inst := w.ensureSystem(ps.CurrentSystemID)
	target, best := (*catalog.DroneEntity)(nil), pretendSight
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		d := math.Hypot(dr.X-p.X, dr.Y-p.Y)
		for _, c := range g.calls {
			if c.TargetID == dr.ID {
				d = 0
			}
		}
		if (dr.Hunting || d == 0) && !dr.Covered && d < best {
			target, best = dr, d
		}
	}
	if target != nil {
		ps.pretendFor = 0
		id := target.ID
		p.SelectedTargetID = &id
		if math.Hypot(target.X-p.X, target.Y-p.Y) > pretendNear {
			x, y := target.X, target.Y
			p.Order = catalog.ShipOrder{Type: "MOVE_TO", X: &x, Y: &y}
		} else {
			p.Order = catalog.ShipOrder{Type: "ATTACK", TargetID: id}
		}
		return
	}
	if math.Hypot(real.Player.X-p.X, real.Player.Y-p.Y) > 2*pretendNear {
		turn := float64(hashShipID(ps.ID) % 6)
		x, y := real.Player.X+pretendNear*math.Cos(turn), real.Player.Y+pretendNear*math.Sin(turn)
		p.Order = catalog.ShipOrder{Type: "MOVE_TO", X: &x, Y: &y}
	}
	if g.leader != ps.ID || real.Player.JumpTransit != nil {
		return
	}
	if ps.pretendFor += dt; ps.pretendFor < pretendLead {
		return
	}
	ps.pretendFor = 0
	// To the nearest system that the pilot's ship reaches too, other than the one they came from.
	here, reach := w.stars[ps.CurrentSystemID], math.Min(w.computeStats(ps).JumpRangeLY, w.computeStats(real).JumpRangeLY)
	to, far := "", math.Inf(1)
	for _, s := range w.starList {
		if d := starDist(here, s); s.ID != here.ID && d <= reach && d < far && s.HazardLevel <= w.computeStats(real).HazardRating && !wentTo(g, s.ID) {
			to, far = s.ID, d
		}
	}
	if to == "" {
		g.trail = nil
		return
	}
	ps.Charted[to] = true
	if w.initiateJumpLocked(ps, w.computeStats(ps), to, nil) == nil {
		_ = w.courseLocked(g, []string{to})
		g.touch()
	}
}

func wentTo(g *party, id string) bool {
	for _, h := range g.trail {
		if h.from == id {
			return true
		}
	}
	return false
}

// dropPretendLocked takes the pilots of a wing out of the world if only these are left in it and nobody may still join.
func (w *World) dropPretendLocked(g *party) bool {
	for _, m := range g.members {
		if !m.ps.pretend {
			return false
		}
	}
	for _, ps := range w.players {
		for _, a := range ps.partyAsks {
			if g.member(a.from) != nil && !a.refused && a.until > w.simTime {
				return false
			}
		}
	}
	for _, m := range slices.Clone(g.members) {
		w.forgetPartyLocked(m.ps)
		delete(w.players, m.ps.ID)
	}
	w.fleetsSeen = nil
	return true
}
