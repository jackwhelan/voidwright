package sim

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// With Fleet Command, AI escorts can leave their post and fly with their pilot, through every jump. A ship that
// has been called is in the state "joining" until it gets there, and in "wing" from then on. Its TargetSystemID is
// where the pilot is.

const (
	fleetJoining = "joining"
	fleetWing    = "wing"

	wingSpacing = 75.0
)

// onPost reports whether an AI escort protects the system it was sent to.
func onPost(ship *catalog.AutomatedShip) bool {
	return ship.Role == catalog.RoleEscort && !isRecalled(ship) && !withPilot(ship)
}

func withPilot(ship *catalog.AutomatedShip) bool {
	return ship.State == fleetWing || ship.State == fleetJoining
}

// callEscortLocked sends an AI escort to fly with its pilot, from wherever it is.
func (w *World) callEscortLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		ShipID string `json:"shipId"`
	}
	_ = json.Unmarshal(raw, &c)
	if !hasResearch(ps, catalog.ResearchFleetCommand) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Research %s first.", catalog.ResearchTree[catalog.ResearchFleetCommand].Name)}
	}
	var ship *catalog.AutomatedShip
	along := 0
	for i := range ps.FleetShips {
		if s := &ps.FleetShips[i]; s.ID == c.ShipID {
			ship = s
		} else if withPilot(s) {
			along++
		}
	}
	switch {
	case ship == nil:
		return &CmdError{Code: "INVALID_INPUT", Message: "Fleet ship not found."}
	case ship.Role != catalog.RoleEscort:
		return &CmdError{Code: "INVALID_INPUT", Message: "Only escorts can fly with you."}
	case withPilot(ship):
		return &CmdError{Code: "INVALID_STATE", Message: fmt.Sprintf("%s is with you already.", ship.Name)}
	case along >= catalog.Rules.Fleet.WingMost:
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("%d escorts can fly with you. Call one home first.", catalog.Rules.Fleet.WingMost)}
	}
	from := ship.TargetSystemID
	left := legLeft(ship)
	if isRecalled(ship) {
		from = ship.HomeSystemID
	}
	if from != ps.CurrentSystemID {
		left += w.legSecondsLocked(ps, w.stars[from], w.stars[ps.CurrentSystemID])
	}
	if left == 0 {
		joinWing(ps, ship)
	} else {
		ship.TargetSystemID = from
		ship.State, ship.CycleProgress, ship.CycleDuration = fleetJoining, 0, left
		w.pushEvent(ps, "info", fmt.Sprintf("%s is on its way to you.", ship.Name))
	}
	return nil
}

func joinWing(ps *PlayerSession, ship *catalog.AutomatedShip) {
	ship.State, ship.CycleProgress, ship.CycleDuration = fleetWing, 0, 0
	ship.TargetSystemID = ps.CurrentSystemID
}

// stepWingLocked brings a called escort to its pilot, and keeps it with them through their jumps.
func (w *World) stepWingLocked(ps *PlayerSession, ship *catalog.AutomatedShip, dt float64) {
	if ship.State == fleetWing {
		ship.TargetSystemID = ps.CurrentSystemID
		return
	}
	if left := (1-ship.CycleProgress)*ship.CycleDuration - dt; left > cycleEps {
		ship.CycleProgress = 1 - left/ship.CycleDuration
		return
	}
	joinWing(ps, ship)
	w.pushEvent(ps, "success", fmt.Sprintf("%s flies with you.", ship.Name))
}

// wingTargetLocked is what an escort attacks: what its pilot does, or else the nearest drone that hunts.
func wingTarget(ps *PlayerSession, sys *catalog.ActiveSystemState, ship *catalog.AutomatedShip) int {
	p := &ps.Player
	chosen := ""
	if p.Aim != nil {
		chosen = p.Aim.TargetID
	}
	if chosen == "" && p.Order.Type == "ATTACK" {
		chosen = p.Order.TargetID
	}
	best, nearest := -1, math.Inf(1)
	for i := range sys.Drones {
		dr := &sys.Drones[i]
		hx, hy := nearestOnHull(p, dr.X, dr.Y)
		if dr.Hull <= 0 || dr.Covered || math.Hypot(hx-dr.X, hy-dr.Y) > catalog.Rules.Fleet.WingReach {
			continue
		}
		if dr.ID == chosen {
			return i
		}
		if d := math.Hypot(dr.X-ship.X, dr.Y-ship.Y); dr.Hunting && d < nearest {
			best, nearest = i, d
		}
	}
	return best
}

// flyWingLocked moves one escort beside its pilot's ship, and lets it fight. Its hits count as the pilot's.
func (w *World) flyWingLocked(inst *SystemInstance, ps *PlayerSession, ship *catalog.AutomatedShip, slot int, dt float64) {
	p, r, def := &ps.Player, catalog.Rules.Fleet, catalog.FleetShipDefs[catalog.RoleEscort]
	hull := catalog.Hulls[p.HullID]
	// A place beside the ship, two on either side, the second pair further back.
	side, back := 1.0, float64(slot/2)
	if slot%2 == 1 {
		side = -1
	}
	out, along := side*(hull.HitRadius+wingSpacing), hull.HitLine*0.5-wingSpacing*back
	c, s := math.Cos(p.Angle), math.Sin(p.Angle)
	tx, ty := p.X+c*along-s*out, p.Y+s*along+c*out
	if math.Hypot(tx-ship.X, ty-ship.Y) > 3*r.WingReach { // it jumped with them
		ship.X, ship.Y, ship.Angle = tx, ty, p.Angle
		return
	}
	at := -1
	if p.DockedStationID == nil && p.JumpTransit == nil && !ps.FleetUnpaid {
		at = wingTarget(ps, &inst.State, ship)
	}
	face := p.Angle
	if at >= 0 {
		dr := &inst.State.Drones[at]
		dx, dy := dr.X-ship.X, dr.Y-ship.Y
		dist := math.Max(1, math.Hypot(dx, dy))
		face = math.Atan2(dy, dx)
		stand := droneHitRadius(dr) + 150
		// It circles what it shoots at.
		tx, ty = dr.X-dx/dist*stand-dy/dist*45, dr.Y-dy/dist*stand+dx/dist*45
		if dist <= def.WeaponRange {
			inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "laser", X1: ship.X, Y1: ship.Y, X2: dr.X, Y2: dr.Y, Color: "#4cc9c0"})
			left := len(inst.State.Drones)
			w.hitDroneLocked(inst, at, ps.ID, catalog.WeaponAutocannon, def.WeaponDPS*dt, 1, 1)
			if len(inst.State.Drones) < left {
				ship.TotalUnitsMoved++
				ps.Dirty = true
			}
		}
	}
	dx, dy := tx-ship.X, ty-ship.Y
	if d := math.Hypot(dx, dy); d > 1e-3 {
		step := math.Min(d, math.Min(r.WingSpeed, 20+d*2.5)*dt)
		ship.X += dx / d * step
		ship.Y += dy / d * step
		if at < 0 && d > 60 {
			face = math.Atan2(dy, dx)
		}
	}
	ship.Angle = normalizeAngle(ship.Angle + clamp(normalizeAngle(face-ship.Angle), -5*dt, 5*dt))
}
