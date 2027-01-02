package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// A ship that is a home can send a crew down to a planet in one of the ships from its hangar, while its pilot stays at the
// helm. It is the one expedition a pilot can have, but these people work by themselves until their pilot takes over. The
// small ship keeps its place in the hangar. Nothing shoots at it.

// boatSlots is the room for equipment that a ship's hold adds to that of a lander.
func boatSlots(s *catalog.Ship) int {
	if s == nil {
		return 0
	}
	r := catalog.Expeditions.Boat
	return min(r.MostSlots, int(parkedHold(s)/r.HoldPerSlot))
}

func boatSpeed(s *catalog.Ship) float64 {
	return catalog.Hulls[s.Chassis].BaseSpeed * s.BayEffects().Speed * tuneBy(s.Tuning, "maxSpeed")
}

// boats are the ships in the hangar that could take a crew down.
func (ps *PlayerSession) boats() []catalog.CrewBoat {
	p := &ps.Player
	if !catalog.Hulls[p.HullID].Home {
		return nil
	}
	var out []catalog.CrewBoat
	for _, id := range p.Flown().Carries {
		if s := p.ShipByID(id); s != nil && !s.Away {
			out = append(out, catalog.CrewBoat{ShipID: id, Slots: ps.crewSlots() + boatSlots(s), Speed: math.Round(boatSpeed(s))})
		}
	}
	return out
}

// sendBoatLocked sends a crew down in a ship from the hangar. Without a hex, they pick a place themselves, and a planet that
// nobody has scanned they scan on the way.
func (w *World) sendBoatLocked(ps *PlayerSession, planetID string, hex int, pack catalog.CrewPack) *CmdError {
	p := &ps.Player
	s := p.ShipByID(pack.Boat)
	switch {
	case !catalog.Hulls[p.HullID].Home:
		return &CmdError{Code: "FORBIDDEN", Message: "Only from the helm of a Haven or a Leviathan."}
	case s == nil || !slices.Contains(p.Flown().Carries, s.ID):
		return &CmdError{Code: "INVALID_INPUT", Message: "That ship is not in your hangar."}
	case p.JumpTransit != nil:
		return &CmdError{Code: "IN_TRANSIT", Message: "Wait until the jump is over."}
	case ps.inCombat():
		return &CmdError{Code: "IN_COMBAT", Message: "Not in a fight."}
	}
	rec := ps.PlanetRecords[planetID]
	g := w.groundLocked(ps, planetID, true)
	if g == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid planet command."}
	}
	fresh := planet.Survey(g, "", 0, 0).Err == ""
	if hex < 0 {
		hex = planet.Spot(g)
	}
	err := w.startCrewLocked(ps, g, hex, pack)
	if err != nil && fresh { // nobody went, so nobody scanned
		if rec == nil {
			delete(ps.PlanetRecords, planetID)
		} else {
			unscanned := planet.NewRecord(g.Profile, rec.Epoch)
			*rec = *unscanned
		}
	}
	return err
}

// launchBoatLocked puts a crew that is ready to go in a ship, and returns what to tell the pilot.
func (w *World) launchBoatLocked(ps *PlayerSession, id int) planet.Result {
	p, e := &ps.Player, ps.Expedition
	s := p.ShipByID(id)
	s.Away, ps.workWait = true, 0
	e.Ship, e.Flying, e.Alone, e.Log = id, catalog.FlyingDown, true, ""
	p.Boat = &catalog.Boat{HullID: s.Chassis, X: p.X, Y: p.Y, Angle: p.Angle}
	return planet.Result{Severity: "info", Message: fmt.Sprintf("Your %s takes your crew down to %s.", catalog.Hulls[s.Chassis].Name, w.planetLocked(e.PlanetID).body.Name)}
}

// boatHome is for a trip that is over, however it ended.
func (ps *PlayerSession) boatHome(e *catalog.Expedition) {
	ps.Player.Boat = nil
	if s := ps.Player.ShipByID(e.Ship); s != nil {
		s.Away = false
	}
}

// busyInside refuses while a crew is where it can't be left to itself.
func busyInside(e *catalog.Expedition) *CmdError {
	if e.Under == nil && e.Vault == nil {
		return nil
	}
	return &CmdError{Code: "CONFLICT", Message: "Your crew is underground. Bring them out first."}
}

func (w *World) planetAtLocked(planetID string) (x, y, radius float64) {
	d := w.planetLocked(planetID)
	pl := d.body
	if inst := w.systems[d.star.ID]; inst != nil {
		if i := slices.IndexFunc(inst.State.Planets, func(o catalog.PlanetBody) bool { return o.ID == planetID }); i >= 0 {
			pl = inst.State.Planets[i]
		}
	}
	return math.Cos(pl.OrbitAngle) * pl.OrbitRadius, math.Sin(pl.OrbitAngle) * pl.OrbitRadius, pl.Radius
}

// liftOffLocked starts the flight back, or has them wait at their ship while their pilot is away.
func (w *World) liftOffLocked(ps *PlayerSession) {
	e := ps.Expedition
	e.Alone, e.Homeward, e.Site, e.Hex = true, true, nil, e.Landing
	if e.UntilMs > 0 {
		return
	}
	s := ps.Player.ShipByID(e.Ship)
	x, y, _ := w.planetAtLocked(e.PlanetID)
	e.Flying, e.Log = catalog.FlyingUp, ""
	ps.Player.Boat = &catalog.Boat{HullID: s.Chassis, X: x, Y: y}
	w.pushEvent(ps, "info", fmt.Sprintf("Your %s leaves %s with your crew.", catalog.Hulls[s.Chassis].Name, w.planetLocked(e.PlanetID).body.Name))
}

// leaveBoatLocked is for a pilot who leaves the system: the crew goes on by itself, and then waits at its ship.
func (w *World) leaveBoatLocked(ps *PlayerSession, days int) {
	e := ps.Expedition
	e.Alone = true
	if e.Flying == catalog.FlyingUp {
		e.Flying, e.Hex, ps.Player.Boat = "", e.Landing, nil
	}
	w.pushEvent(ps, "info", fmt.Sprintf("Your crew on %s goes on without you, and waits at their ship for up to %d days.", w.planetLocked(e.PlanetID).body.Name, days))
}

// boatComesAfterLocked ends a trip whose pilot is in another system. Nothing is lost.
func (w *World) boatComesAfterLocked(ps *PlayerSession) {
	e := ps.Expedition
	planet.Strand(e)
	w.pushEvent(ps, "success", fmt.Sprintf("Your crew flew after you from %s, and is back aboard.", w.planetLocked(e.PlanetID).body.Name))
	w.bringCrewHomeLocked(ps, 0)
	ps.Dirty = true
}

// dispatchBoatLocked handles commands to a crew that came in a ship, and reports whether there is nothing more to do.
func (w *World) dispatchBoatLocked(ps *PlayerSession, head string, on bool) (bool, *CmdError) {
	e := ps.Expedition
	refuse := func(why string) (bool, *CmdError) { return true, &CmdError{Code: "FORBIDDEN", Message: why} }
	if e.UntilMs > 0 {
		if head != "END_EXPEDITION" {
			return refuse("Fly back to " + w.planetLocked(e.PlanetID).body.Name + " to go on.")
		}
		w.boatComesAfterLocked(ps)
		return true, nil
	}
	if e.Flying != "" {
		if head != "END_EXPEDITION" {
			return refuse("Your crew is still in the air.")
		}
		if e.Flying == catalog.FlyingDown { // they turn round, and have lost nothing but their supplies
			e.Flying, e.Homeward = catalog.FlyingUp, true
		}
		return true, nil
	}
	switch head {
	case "CREW_ALONE":
		if err := busyInside(e); err != nil {
			return true, err
		}
		e.Alone, e.Homeward, ps.workWait = on, false, 0
		return true, nil
	case "END_EXPEDITION":
		if err := busyInside(e); err != nil {
			return true, err
		}
		if e.Alone, e.Homeward = true, true; e.Hex == e.Landing {
			w.liftOffLocked(ps)
		}
		return true, nil
	}
	if e.Alone {
		return refuse("They work by themselves. Take over to tell them what to do.")
	}
	return false, nil
}

// stepBoatLocked flies the ship with a crew, and has them do their work on the ground.
func (w *World) stepBoatLocked(ps *PlayerSession, dt float64) {
	p, e := &ps.Player, ps.Expedition
	if e == nil || e.Ship == 0 {
		return
	}
	s := p.ShipByID(e.Ship)
	if s == nil || s.ID == p.ShipID || carrierOf(p, s.ID) == nil { // its pilot lost everything else, and needs it
		w.bringCrewHomeLocked(ps, 0)
		return
	}
	if e.Flying == "" {
		if !e.Alone {
			return
		}
		if ps.workWait += dt; ps.workWait >= catalog.Expeditions.Boat.WorkSec {
			ps.workWait = 0
			w.workAloneLocked(ps)
		}
		return
	}
	x, y, reach := w.planetAtLocked(e.PlanetID)
	b := p.Boat
	if b == nil { // from a save that has none
		b = &catalog.Boat{HullID: s.Chassis, X: x, Y: y}
		p.Boat = b
	}
	waits := false
	if e.Flying == catalog.FlyingUp {
		if waits = ps.inCombat(); !waits { // otherwise they stay near the planet until the fight is over
			x, y, reach = p.X, p.Y, catalog.Hulls[p.HullID].HitRadius+30
			if c := carrierOf(p, s.ID); c.Place != nil && c.Place.SystemID == ps.CurrentSystemID {
				x, y, reach = c.Place.X, c.Place.Y, catalog.Hulls[c.Chassis].HitRadius+30
			}
		}
	}
	dx, dy := x-b.X, y-b.Y
	left, step := math.Hypot(dx, dy), boatSpeed(s)*dt
	if left > step+reach {
		next := *b
		next.Angle = math.Atan2(dy, dx)
		next.X, next.Y = b.X+dx/left*step, b.Y+dy/left*step
		p.Boat = &next
		return
	}
	switch {
	case waits:
	case e.Flying == catalog.FlyingDown:
		e.Flying, p.Boat, ps.workWait = "", nil, 0
		e.Log = "The ramp comes down, and everyone is out."
		w.pushEvent(ps, "info", fmt.Sprintf("Your crew landed on %s, and goes to work.", w.planetLocked(e.PlanetID).body.Name))
	default:
		w.pushEvent(ps, "success", fmt.Sprintf("Your %s is back with your crew from %s.", catalog.Hulls[s.Chassis].Name, w.planetLocked(e.PlanetID).body.Name))
		w.bringCrewHomeLocked(ps, 0)
	}
	ps.Dirty = true
}

// workAloneLocked has a crew do one thing.
func (w *World) workAloneLocked(ps *PlayerSession) {
	e := ps.Expedition
	r, done := planet.Work(w.groundLocked(ps, e.PlanetID, true), e)
	ps.Dirty = true
	if done {
		w.liftOffLocked(ps) // or they wait for their pilot
		return
	}
	_ = w.finishGroundLocked(ps, r)
}
