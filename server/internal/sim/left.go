package sim

import (
	"context"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// A pilot can leave a big ship in the middle of a fight, in a ship from its hangar. The one left behind stays in that fight, even
// if its pilot jumps away or goes offline: it lies still, its shield does not come back, and only the small guns along its
// hull shoot. It is crippled there, or safe again once no drone has seen it for a while. In the Core nothing harms it.

// leftShip names a ship rather than pointing to it, as its owner's list of ships can move while drones shoot.
type leftShip struct {
	ps *PlayerSession
	id int
}

// ship is nil once the fight is over for it.
func (l leftShip) ship() *catalog.Ship {
	if s := l.ps.Player.ShipByID(l.id); s != nil && s.Place != nil && s.Place.Fight != nil {
		return s
	}
	return nil
}

// bodyOf is what drones aim at.
func bodyOf(s *catalog.Ship) *catalog.PlayerState {
	return &catalog.PlayerState{HullID: s.Chassis, X: s.Place.X, Y: s.Place.Y, Angle: s.Place.Angle}
}

// leftInFightsLocked lists the ships that were left in a fight, by system.
func (w *World) leftInFightsLocked() map[string][]leftShip {
	var out map[string][]leftShip
	for _, ps := range w.players {
		for i := range ps.Player.Ships {
			if s := &ps.Player.Ships[i]; s.Place != nil && s.Place.Fight != nil {
				if out == nil {
					out = map[string][]leftShip{}
				}
				out[s.Place.SystemID] = append(out[s.Place.SystemID], leftShip{ps, s.ID})
			}
		}
	}
	return out
}

// stepLeftLocked lets the small guns of ships left in a fight shoot, and ends the fight for those that no drone sees any more.
func (w *World) stepLeftLocked(inst *SystemInstance, left []leftShip, dt float64) {
	for _, l := range left {
		s := l.ship()
		if s == nil {
			continue
		}
		f := s.Place.Fight
		w.pointDefenceLocked(inst, bodyOf(s), l.ps.ID, &f.DefenceWait, dt)
		if f.Left -= dt; f.Left <= 0 {
			s.Place.Fight = nil
			w.pushEvent(l.ps, "success", fmt.Sprintf("Your %s came through the fight, with %.0f%% of its hull. It waits for you in %s.",
				catalog.Hulls[s.Chassis].Name, 100*(1-s.Damage), w.stars[s.Place.SystemID].Name))
			w.savePlayerLocked(context.Background(), l.ps)
		}
	}
}

// hitLeftLocked is damage from a drone to a ship left in a fight.
func (w *World) hitLeftLocked(l leftShip, damage float64) {
	s := l.ship()
	if s == nil {
		return
	}
	f := s.Place.Fight
	f.Left = combatTimeoutSec
	damage *= w.nestHarmTo(s.Place.SystemID, s.Chassis) * l.ps.effect("damageTaken")
	absorbed := math.Min(f.Shield, damage)
	f.Shield -= absorbed
	l.ps.Dirty = true
	if s.Damage += (damage - absorbed) / f.MaxHull; s.Damage < 1 {
		return
	}
	at := *s.Place
	w.spillCargoLocked(l.ps, at.SystemID, at.X, at.Y, at.Cargo)
	at.Cargo, at.Fuel, at.Fight = map[catalog.ResourceID]int{}, 0, nil
	s.Place, s.Crippled, s.Damage = &at, true, 1-repairedHull
	w.pushEvent(l.ps, "danger", fmt.Sprintf("Your %s is crippled in %s (Rogue Drone fire). It waits there until you repair it.", catalog.Hulls[s.Chassis].Name, w.stars[at.SystemID].Name))
	w.saveSystemDeltaLocked(context.Background(), at.SystemID)
	w.savePlayerLocked(context.Background(), l.ps)
}
