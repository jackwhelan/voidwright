package sim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Heavy ships are somewhere. When a pilot changes ships, a heavy one waits where it was left, with its fuel and
// hold, and is boarded there. Nothing harms it, unless it
// was left in the middle of a fight (left.go). Ordinary ships have no place.

// boardReach is how near a pilot must fly to a heavy ship that waits in open space.
const boardReach = 150

// berthLocked says whether a station still stands in a system and lets a pilot dock. If not, their ship there is in open space.
func (w *World) berthLocked(pilotID, sysID, stationID string) bool {
	if st := w.portLocked(stationID); st != nil {
		return st.AccessMode != catalog.AccessPrivate || st.OwnerID == pilotID
	}
	return slices.ContainsFunc(w.ensureSystem(sysID).State.Stations, func(s catalog.StationEntity) bool { return s.ID == stationID }) ||
		slices.ContainsFunc(w.sharedStructures, func(s catalog.SharedModularStructure) bool {
			return s.ID == stationID && w.mayUseLocked(&s, pilotID)
		})
}

// carrierOf is the ship that has another in its hangar, or nil.
func carrierOf(p *catalog.PlayerState, id int) *catalog.Ship {
	if i := slices.IndexFunc(p.Ships, func(s catalog.Ship) bool { return slices.Contains(s.Carries, id) }); i >= 0 {
		return &p.Ships[i]
	}
	return nil
}

// leaveHangar takes a ship out of the one it is in, if any.
func leaveHangar(p *catalog.PlayerState, id int) {
	if c := carrierOf(p, id); c != nil {
		c.Carries = slices.DeleteFunc(slices.Clone(c.Carries), func(s int) bool { return s == id })
	}
}

// roomInHangar refuses unless there is room in a hangar for one more ship, or the one named in out can make some. That
// is a ship inside, or the one that wants in, which then stays at the shipyard.
func roomInHangar(p *catalog.PlayerState, into *catalog.Ship, id, out int) *CmdError {
	if len(into.Carries) < catalog.Hulls[into.Chassis].Hangar || slices.Contains(into.Carries, id) || out == id {
		return nil
	}
	if !slices.Contains(into.Carries, out) {
		return &CmdError{Code: "HANGAR_FULL", Message: fmt.Sprintf("The hangar of your %s is full. Choose which ship to take out.", catalog.Hulls[into.Chassis].Name)}
	}
	return awayErr(p.ShipByID(out))
}

// enterHangar puts a ship in another, and takes out the one that makes room. It stays out if there is none.
func enterHangar(p *catalog.PlayerState, into *catalog.Ship, id, out int) {
	leaveHangar(p, id)
	if most := catalog.Hulls[into.Chassis].Hangar; len(into.Carries) >= most && out != id {
		leaveHangar(p, out)
	}
	if len(into.Carries) < catalog.Hulls[into.Chassis].Hangar {
		into.Carries = append(slices.Clone(into.Carries), id)
	}
}

// awayErr refuses what can't be done with a ship that is out with a crew.
func awayErr(s *catalog.Ship) *CmdError {
	if s == nil || !s.Away {
		return nil
	}
	return &CmdError{Code: "CONFLICT", Message: fmt.Sprintf("Your %s is out with your crew. Call them back first.", catalog.Hulls[s.Chassis].Name)}
}

// reachLocked refuses unless the pilot is where a ship waits. An ordinary ship can be reached from anywhere.
func (w *World) reachLocked(ps *PlayerSession, s *catalog.Ship) *CmdError {
	p := &ps.Player
	if c := carrierOf(p, s.ID); c != nil && c.ID != p.ShipID {
		if w.reachLocked(ps, c) != nil {
			return &CmdError{Code: "TOO_FAR", Message: fmt.Sprintf("Your %s is in the hangar of your %s.", catalog.Hulls[s.Chassis].Name, catalog.Hulls[c.Chassis].Name)}
		}
	}
	at := s.Place
	if at == nil || w.stars[at.SystemID].ID == "" { // or in a system from another map
		return nil
	}
	name := catalog.Hulls[s.Chassis].Name
	if at.SystemID != ps.CurrentSystemID || p.JumpTransit != nil {
		return &CmdError{Code: "TOO_FAR", Message: fmt.Sprintf("Your %s waits in %s. Travel there first.", name, w.stars[at.SystemID].Name)}
	}
	if at.StationID != "" && w.berthLocked(ps.ID, at.SystemID, at.StationID) {
		if p.DockedStationID == nil || *p.DockedStationID != at.StationID {
			return &CmdError{Code: "NOT_DOCKED", Message: fmt.Sprintf("Dock at the station where your %s is moored.", name)}
		}
	} else if math.Hypot(p.X-at.X, p.Y-at.Y) > boardReach+catalog.Hulls[s.Chassis].HitLine {
		return &CmdError{Code: "TOO_FAR", Message: fmt.Sprintf("Fly to your %s first.", name)}
	}
	return nil
}

// stowShipLocked puts an ordinary ship in the hangar of the one the pilot flies. If it is full, the one named in out makes room.
func (w *World) stowShipLocked(ps *PlayerSession, id, out int) *CmdError {
	p := &ps.Player
	into, s := p.Flown(), p.ShipByID(id)
	switch {
	case s == nil:
		return &CmdError{Code: "FORBIDDEN", Message: "Ship not owned."}
	case catalog.Hulls[into.Chassis].Hangar == 0:
		return &CmdError{Code: "FORBIDDEN", Message: "The ship you fly has no hangar."}
	case s == into || catalog.Hulls[s.Chassis].Heavy:
		return &CmdError{Code: "FORBIDDEN", Message: "That ship is too big for the hangar."}
	}
	if err := w.reachLocked(ps, s); err != nil {
		return err
	}
	if out == id {
		out = 0
	}
	if err := roomInHangar(p, into, id, out); err != nil {
		return err
	}
	enterHangar(p, into, id, out)
	return nil
}

// partWaysLocked shares out the hold and the tank when a pilot goes from one ship to another, and returns where the one
// left behind waits, or nil for an ordinary ship. A heavy ship keeps what it carries. Between ordinary ships
// everything comes along, as it always has.
func (w *World) partWaysLocked(ps *PlayerSession, from, to *catalog.Ship) *catalog.ShipPlace {
	p := &ps.Player
	var left *catalog.ShipPlace
	if catalog.Hulls[from.Chassis].Heavy {
		left = &catalog.ShipPlace{SystemID: ps.CurrentSystemID, X: p.X, Y: p.Y, Angle: p.Angle, Fuel: p.Fuel, Cargo: p.Cargo}
		if p.DockedStationID != nil {
			left.StationID = *p.DockedStationID
		}
		p.Cargo, p.Fuel = map[catalog.ResourceID]int{}, 0
	}
	if at := to.Place; at != nil {
		p.Cargo = maps.Clone(p.Cargo)
		for id, n := range at.Cargo {
			p.Cargo[id] += n
		}
		p.Fuel += at.Fuel
	} else if left != nil { // an ordinary ship fills its tank from the big one, up to what it holds
		p.Fuel = math.Min(left.Fuel, to.FuelCapacity())
		left.Fuel -= p.Fuel
	}
	return left
}

// vesselsLocked lists the heavy ships that wait in a system. They are looked up for all systems at once, a few times a second.
func (w *World) vesselsLocked(sysID string) []catalog.Vessel {
	if w.vessels == nil || w.frameNo-w.vesselsAt >= slowEvery || w.frameNo < w.vesselsAt {
		w.vessels, w.vesselsAt = map[string][]catalog.Vessel{}, w.frameNo
		for _, ps := range w.players {
			for i := range ps.Player.Ships {
				s := &ps.Player.Ships[i]
				at := s.Place
				if at == nil || w.stars[at.SystemID].ID == "" {
					continue
				}
				v := catalog.Vessel{
					ID: fmt.Sprintf("vessel-%s-%d", ps.ID, s.ID), OwnerID: ps.ID, Callsign: ps.Callsign, ShipID: s.ID, HullID: s.Chassis,
					X: at.X, Y: at.Y, Angle: at.Angle, Mounts: slices.Clone(s.Mounts), Bays: slices.Clone(s.Bays), Crippled: s.Crippled,
				}
				if at.StationID != "" && w.berthLocked(ps.ID, at.SystemID, at.StationID) {
					v.StationID = at.StationID
				}
				if at.Fight != nil {
					v.Hull = math.Ceil(100*(1-s.Damage)) / 100
				}
				w.vessels[at.SystemID] = append(w.vessels[at.SystemID], v)
			}
			for i := range ps.Player.Sites {
				s := &ps.Player.Sites[i]
				if w.stars[s.SystemID].ID == "" || catalog.Hulls[s.Chassis].Yard == nil {
					continue
				}
				v := catalog.Vessel{
					ID: fmt.Sprintf("site-%s-%d", ps.ID, s.ID), OwnerID: ps.ID, Callsign: ps.Callsign, HullID: s.Chassis, X: s.X, Y: s.Y,
					Mounts: []string{}, Bays: []string{}, SiteID: s.ID, Stage: s.Stage, Open: s.Open, Missing: siteMissing(s),
				}
				if w.berthLocked(ps.ID, s.SystemID, s.StationID) {
					v.StationID = s.StationID
				}
				w.vessels[s.SystemID] = append(w.vessels[s.SystemID], v)
			}
		}
		for _, list := range w.vessels {
			slices.SortFunc(list, func(a, b catalog.Vessel) int { return strings.Compare(a.ID, b.ID) })
		}
	}
	if list := w.vessels[sysID]; list != nil {
		return list
	}
	return []catalog.Vessel{}
}
