package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Some heavy ships take friends aboard. To be aboard is to be docked: DockedStationID names the ship by its captain.
// Whoever is aboard goes where the captain goes, jumps included, and can leave whenever the ship is not in a jump.

const aboardPrefix = "aboard-"

const (
	maxInvites    = 50
	aboardRepair  = 0.02 // of a guest's hull, each second
	captainsShare = 0.25 // of the tank that stays the captain's own
)

// captainLocked is the pilot whose ship an ID names, or nil if nobody flies one that takes guests.
func (w *World) captainLocked(id string) *PlayerSession {
	who, ok := strings.CutPrefix(id, aboardPrefix)
	if !ok {
		return nil
	}
	if c := w.players[who]; c != nil && catalog.Hulls[c.Player.HullID].Docks > 0 {
		return c
	}
	return nil
}

func isAboard(p *catalog.PlayerState) bool {
	return p.DockedStationID != nil && strings.HasPrefix(*p.DockedStationID, aboardPrefix)
}

// hostHullLocked is the kind of ship that a pilot is a guest aboard, or "".
func (w *World) hostHullLocked(ps *PlayerSession) catalog.HullID {
	if isAboard(&ps.Player) {
		if c := w.captainLocked(*ps.Player.DockedStationID); c != nil {
			return c.Player.HullID
		}
	}
	return ""
}

func (w *World) guestsLocked(captain *PlayerSession) int {
	n := 0
	for _, ps := range w.players {
		if at := ps.Player.DockedStationID; at != nil && *at == aboardPrefix+captain.ID {
			n++
		}
	}
	return n
}

// guestsAboardLocked lists everyone aboard a pilot's ship, also those who are offline.
func (w *World) guestsAboardLocked(captain *PlayerSession) []catalog.GuestAboard {
	out := []catalog.GuestAboard{}
	if catalog.Hulls[captain.Player.HullID].Docks == 0 {
		return out
	}
	for _, ps := range w.players {
		if at := ps.Player.DockedStationID; at != nil && *at == aboardPrefix+captain.ID {
			out = append(out, catalog.GuestAboard{PlayerID: ps.ID, Callsign: ps.Callsign, Online: ps.Online})
		}
	}
	slices.SortFunc(out, func(a, b catalog.GuestAboard) int { return strings.Compare(a.PlayerID, b.PlayerID) })
	return out
}

// sendOffLocked launches a guest from a captain's ship, where that does not harm them.
func (w *World) sendOffLocked(captain *PlayerSession, id string) *CmdError {
	guest := w.players[id]
	if guest == nil || !isAboard(&guest.Player) || w.captainLocked(*guest.Player.DockedStationID) != captain {
		return &CmdError{Code: "INVALID_INPUT", Message: "That pilot is not aboard."}
	}
	star := w.stars[captain.CurrentSystemID]
	switch {
	case captain.Player.JumpTransit != nil || guest.Player.JumpTransit != nil:
		return &CmdError{Code: "IN_TRANSIT", Message: "Wait until the jump is over."}
	case captain.inCombat():
		return &CmdError{Code: "IN_COMBAT", Message: "Not in a fight."}
	case star.HazardLevel > w.computeStats(guest).HazardRating:
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("%s's ship can't survive in this system. Take them somewhere safer first.", guest.Callsign)}
	}
	p, name := &guest.Player, catalog.Hulls[captain.Player.HullID].Name
	p.DockedStationID, p.VX, p.VY = nil, 0, 0
	captain.Player.Invited = slices.DeleteFunc(slices.Clone(captain.Player.Invited), func(x string) bool { return x == id })
	w.pushEvent(guest, "warn", fmt.Sprintf("%s sent you off their %s. You are in %s.", captain.Callsign, name, star.Name))
	w.pushEvent(captain, "info", fmt.Sprintf("%s is no longer aboard.", guest.Callsign))
	w.savePlayerLocked(context.Background(), guest)
	return nil
}

// welcomeLocked refuses a pilot who may not dock with a captain's ship, or for whom there is no room.
func (w *World) welcomeLocked(ps, captain *PlayerSession) *CmdError {
	h := catalog.Hulls[captain.Player.HullID]
	switch {
	case captain == ps || !captain.Online || captain.CurrentSystemID != ps.CurrentSystemID || captain.Player.JumpTransit != nil:
		return &CmdError{Code: "TOO_FAR", Message: "That ship is not here."}
	case isHeavy(&ps.Player):
		return &CmdError{Code: "FORBIDDEN", Message: "Your ship is too big to dock with another."}
	case captain.blocks(ps.ID), !captain.Player.OpenDocks && !(captain.Player.FriendsDock && captain.isFriend(ps.ID)) && !slices.Contains(captain.Player.Invited, ps.ID):
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("%s has not invited you aboard.", captain.Callsign)}
	case w.guestsLocked(captain) >= h.Docks:
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("The %s has no free dock.", h.Name)}
	}
	return nil
}

// approachLocked flies a pilot to a captain's ship and docks there.
func (w *World) approachLocked(ps, captain *PlayerSession, dt float64, stats catalog.ComputedShipStats) {
	p, c := &ps.Player, &captain.Player
	if err := w.welcomeLocked(ps, captain); err != nil {
		p.Order = catalog.ShipOrder{Type: "IDLE"}
		w.pushEvent(ps, "warn", err.Message)
		return
	}
	if hullDistance(c, p.X, p.Y, p.X, p.Y) > catalog.Hulls[c.HullID].HitRadius+30 || w.heldLocked(ps) {
		steerTowards(p, c.X, c.Y, 10, dt, stats)
		return
	}
	id := aboardPrefix + captain.ID
	p.DockedStationID, p.Order = &id, catalog.ShipOrder{Type: "IDLE"}
	name := catalog.Hulls[c.HullID].Name
	w.pushEvent(ps, "success", fmt.Sprintf("Aboard %s's %s.", captain.Callsign, name))
	w.pushEvent(captain, "info", fmt.Sprintf("%s docked with your %s.", ps.Callsign, name))
}

// rideLocked moves a guest along with the ship they are aboard, and reports whether they are aboard one.
// When the ship is gone they are launched where they are.
func (w *World) rideLocked(ps *PlayerSession, dt float64) bool {
	p := &ps.Player
	if !isAboard(p) {
		return false
	}
	captain := w.captainLocked(*p.DockedStationID)
	launch := func() {
		p.DockedStationID, p.JumpTransit, p.VX, p.VY = nil, nil, 0, 0
		w.pushEvent(ps, "warn", "You were launched, as the ship that carried you is gone.")
	}
	if captain == nil {
		launch()
		return false
	}
	c := &captain.Player
	if c.JumpTransit != nil {
		if p.JumpTransit == nil && w.groundHoldsShipLocked(ps) != nil {
			launch() // to their crew or rover on the ground
			return false
		}
		if p.JumpTransit == nil {
			w.leaveCrewLocked(ps)
		}
		jt := *c.JumpTransit
		p.JumpTransit = &jt
	} else if captain.CurrentSystemID != ps.CurrentSystemID {
		at := p.DockedStationID
		if p.JumpTransit == nil { // towed off without a jump
			if w.groundHoldsShipLocked(ps) != nil {
				launch()
				return false
			}
			w.leaveCrewLocked(ps)
		}
		if p.JumpTransit == nil || p.JumpTransit.TargetSystemID != captain.CurrentSystemID {
			p.JumpTransit = newTransit(w.stars[ps.CurrentSystemID], w.stars[captain.CurrentSystemID], 1, false, nil)
		}
		w.completeTransitArrivalLocked(ps)
		p.DockedStationID = at
	} else {
		p.JumpTransit = nil
	}
	stats := w.computeStats(ps)
	p.X, p.Y, p.VX, p.VY, p.Angle = c.X, c.Y, 0, 0, c.Angle
	before := p.Shield + p.Hull
	p.Shield = math.Min(stats.MaxShield, p.Shield+stats.ShieldRegen*4*dt)
	p.Hull = math.Min(stats.MaxHull, p.Hull+stats.MaxHull*aboardRepair*dt)
	w.mendedLocked(captain, ps, p.Shield+p.Hull-before)
	p.Missiles, p.HazardDamageRate = stats.Magazine, 0
	return true
}

// wakeAboardLocked saves a pilot who lost a small ship from waking at Cradle, if a ship that is a home lies in the same system: their
// own, whose helm they then take, or a friend's that lets them dock. It returns what to tell them, or nothing if there was none.
func (w *World) wakeAboardLocked(ps *PlayerSession) string {
	p := &ps.Player
	if isHeavy(p) {
		return ""
	}
	p.Hull = w.computeStats(ps).MaxHull
	for i := range p.Ships {
		s := &p.Ships[i]
		if !catalog.Hulls[s.Chassis].Home || s.Place == nil || s.Place.SystemID != ps.CurrentSystemID || s.Crippled {
			continue
		}
		at, name := *s.Place, catalog.Hulls[s.Chassis].Name
		p.DockedStationID = nil
		if p.X, p.Y = at.X, at.Y; at.StationID != "" {
			p.DockedStationID = &at.StationID
		}
		if w.boardShipLocked(ps, s.ID, false) != nil {
			continue
		}
		outOfFight(ps)
		w.meetCrewLocked(ps)
		return fmt.Sprintf(" The crew of your %s picked you up, and you are at its helm.", name)
	}
	p.DockedStationID = nil
	for _, captain := range w.players {
		c := &captain.Player
		if h := catalog.Hulls[c.HullID]; !h.Home || w.welcomeLocked(ps, captain) != nil {
			continue
		}
		id := aboardPrefix + captain.ID
		p.DockedStationID, p.X, p.Y = &id, c.X, c.Y
		stats := w.computeStats(ps)
		p.Hull, p.Shield, p.Fuel = stats.MaxHull, stats.MaxShield, min(max(p.Fuel, stats.MaxFuel*0.5), stats.MaxFuel)
		outOfFight(ps)
		w.meetCrewLocked(ps)
		return fmt.Sprintf(" The crew of %s's %s picked you up, and you are aboard in your %s.", captain.Callsign, catalog.Hulls[c.HullID].Name, catalog.Hulls[p.HullID].Name)
	}
	return ""
}

// refitsAboardLocked says whether a pilot can change the parts of a ship where they are because they are aboard a ship
// that is a home. Its own parts can't be changed there, nor those of any other big ship.
func (w *World) refitsAboardLocked(ps *PlayerSession, shipID int) bool {
	p := &ps.Player
	if s := p.ShipByID(shipID); s == nil || catalog.Hulls[s.Chassis].Heavy {
		return false
	}
	if isAboard(p) {
		captain := w.captainLocked(*p.DockedStationID)
		return captain != nil && shipID == p.ShipID && catalog.Hulls[captain.Player.HullID].Home
	}
	return catalog.Hulls[p.HullID].Home && p.JumpTransit == nil && slices.Contains(p.Flown().Carries, shipID)
}

const (
	hangarRepairSec   = 10
	hangarRepairShare = 0.05 // of the hull, each time
)

// mendHangarLocked repairs the ships in the hangar of the one a pilot flies, a little at a time.
func (w *World) mendHangarLocked(ps *PlayerSession, dt float64) {
	in := ps.Player.Flown().Carries
	if len(in) == 0 || ps.bonus("hangarRepair") == 0 {
		ps.mendWait = 0
		return
	}
	if ps.mendWait += dt; ps.mendWait < hangarRepairSec {
		return
	}
	ps.mendWait = 0
	for _, id := range in {
		if s := ps.Player.ShipByID(id); s != nil && s.Damage > 0 {
			if s.Damage = max(0, s.Damage-hangarRepairShare); s.Damage < 1e-9 {
				s.Damage = 0
			}
		}
	}
}

// factoryLocked is the flying factory that a pilot can use: that of the ship they fly, or are aboard.
func (w *World) factoryLocked(ps *PlayerSession) (place string, makes []string) {
	captain := ps
	if isAboard(&ps.Player) {
		captain = w.captainLocked(*ps.Player.DockedStationID)
	}
	if captain == nil || len(catalog.Hulls[captain.Player.HullID].Makes) == 0 {
		return "", nil
	}
	return aboardPrefix + captain.ID, catalog.Hulls[captain.Player.HullID].Makes
}

// factoryAtLocked says in which system the flying factory of a job is now, and whether it can hand over goods there.
func (w *World) factoryAtLocked(place string) (sysID string, there bool) {
	captain := w.players[strings.TrimPrefix(place, aboardPrefix)]
	if captain == nil {
		return "", true
	}
	if len(catalog.Hulls[captain.Player.HullID].Makes) > 0 {
		return captain.CurrentSystemID, captain.Player.JumpTransit == nil
	}
	for _, s := range captain.Player.Ships {
		if s.Place != nil && len(catalog.Hulls[s.Chassis].Makes) > 0 {
			return s.Place.SystemID, true
		}
	}
	return "", true
}

// dispatchAboardLocked handles what captains and their guests ask for, and reports whether head was one of those commands.
func (w *World) dispatchAboardLocked(ps *PlayerSession, head string, raw json.RawMessage) (bool, *CmdError) {
	switch head {
	case "OPEN_DOCKS", "INVITE_ABOARD", "SEND_OFF", "FUEL_ABOARD":
	default:
		return false, nil
	}
	var c struct {
		Open     bool   `json:"open"`
		Friends  bool   `json:"friends"`
		Invite   bool   `json:"invite"`
		PlayerID string `json:"playerId"`
	}
	if json.Unmarshal(raw, &c) != nil || len(c.PlayerID) > maxTargetID {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid command."}
	}
	p := &ps.Player
	switch head {
	case "OPEN_DOCKS":
		p.OpenDocks, p.FriendsDock = c.Open, c.Friends && !c.Open
	case "SEND_OFF":
		return true, w.sendOffLocked(ps, c.PlayerID)
	case "INVITE_ABOARD":
		p.Invited = slices.DeleteFunc(slices.Clone(p.Invited), func(id string) bool { return id == c.PlayerID || w.players[id] == nil })
		if !c.Invite {
			return true, nil
		}
		other := w.players[c.PlayerID]
		if other == nil || other == ps {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "No such pilot."}
		}
		if len(p.Invited) >= maxInvites {
			return true, &CmdError{Code: "LIMIT", Message: fmt.Sprintf("You can invite %d pilots. Take one off your list first.", maxInvites)}
		}
		p.Invited = append(p.Invited, other.ID)
		if h := catalog.Hulls[p.HullID]; h.Docks > 0 && !other.blocks(ps.ID) && other.CurrentSystemID == ps.CurrentSystemID {
			w.pushEvent(other, "info", fmt.Sprintf("%s invites you aboard their %s. Tap it to dock.", ps.Callsign, h.Name))
		}
	case "FUEL_ABOARD":
		captain := (*PlayerSession)(nil)
		if isAboard(p) {
			captain = w.captainLocked(*p.DockedStationID)
		}
		if captain == nil {
			return true, &CmdError{Code: "NOT_DOCKED", Message: "Dock with a friend's ship first."}
		}
		give := math.Min(w.computeStats(ps).MaxFuel-p.Fuel, captain.Player.Fuel-captainsShare*w.computeStats(captain).MaxFuel)
		if give < 1 {
			return true, &CmdError{Code: "FORBIDDEN", Message: "Your tank is full, or the ship has no fuel to spare."}
		}
		captain.Player.Fuel -= give
		p.Fuel += give
		w.savePlayerLocked(context.Background(), captain)
	}
	return true, nil
}
