package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

const governorDaySec = 24 * 3600

// stepGovernorsLocked runs the governors' clocks. Unlike the colonies, they don't pause for a pilot who is away.
func (w *World) stepGovernorsLocked(ps *PlayerSession, dt float64) {
	w.orderColoniesLocked(ps)
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		w.stepSpecialityLocked(ps, op, dt)
		if op.Governor == nil || op.Governor.Home != "" {
			continue
		}
		more := ps.alsoRuns(op)
		day := math.Floor(op.Governor.Served)
		if msg := planet.StepGovernor(op, w.planetLocked(op.PlanetID).profile, dt/governorDaySec, more...); msg != "" {
			w.pushEvent(ps, "warn", msg)
			ps.Dirty = true
		}
		if math.Floor(op.Governor.Served) != day {
			ps.Dirty = true // nothing else may change while its owner is away
		}
		op.Margin = planet.Margin(op, false)
		for _, o := range more {
			o.Governor.Served += dt / governorDaySec
			planet.Follow(o, op)
			o.Margin = op.Margin
		}
	}
}

// alsoRuns are the other colonies of the governor who lives in op.
func (ps *PlayerSession) alsoRuns(op *catalog.OutpostState) (out []*catalog.OutpostState) {
	for i := range ps.Outposts {
		if o := &ps.Outposts[i]; o.Governor != nil && o.Governor.Home == op.ID && o.StandIn == nil {
			out = append(out, o)
		}
	}
	return out
}

// homeOf is the colony where the governor of op lives, or nil if they have lost it.
func (ps *PlayerSession) homeOf(op *catalog.OutpostState) *catalog.OutpostState {
	g := op.Governor
	if g == nil || g.Home == "" {
		return op
	}
	h := ps.outpost(g.Home)
	if h == nil || h == op || h.StandIn != nil || h.Governor == nil || h.Governor.Home != "" || h.Governor.Type != g.Type || h.Governor.Name != g.Name {
		return nil
	}
	return h
}

// orderColoniesLocked keeps what colonies share up to date: who lives where, and what their region and their
// owner's research do for them.
func (w *World) orderColoniesLocked(ps *PlayerSession) {
	systems := hasResearch(ps, catalog.Colonies.Systems.Research)
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.Tier != catalog.OutpostTierColony {
			continue
		}
		op.Systems = systems
		if trait := w.stars[op.SystemID].Trait; op.Region != trait && op.Hex != nil {
			was := catalog.Colonies.Regions[op.Region].Power
			op.Region = trait
			if catalog.Colonies.Regions[trait].Power != was { // its generators make something else now
				planet.Rebuild(op, w.surfaceLocked(w.planetLocked(op.PlanetID)))
			}
			ps.Dirty = true
		}
		if op.StandIn == nil && ps.homeOf(op) == nil {
			ps.moveGovernor(op, op)
			ps.Dirty = true
		}
	}
	// Colonies gain morale from what the others of their governor are for.
	for i := range ps.Outposts {
		home := &ps.Outposts[i]
		if home.Governor == nil {
			home.Variety = 0
		} else if home.Governor.Home == "" {
			team := append(ps.alsoRuns(home), home)
			kinds := 0
			for _, s := range catalog.Colonies.Specialities {
				if slices.ContainsFunc(team, func(o *catalog.OutpostState) bool { return o.Speciality == s.ID }) {
					kinds++
				}
			}
			for _, o := range team {
				o.Variety = catalog.Variety(kinds)
			}
		}
	}
}

// moveGovernor makes one colony of a governor the home of all that had the same. from is where they lived, or
// any other of their colonies if that one is gone. Their clock and their questions move with them.
func (ps *PlayerSession) moveGovernor(from, to *catalog.OutpostState) {
	old := *from.Governor
	before := old.Home
	if before == "" {
		before = from.ID
	}
	old.Home, old.Served = "", to.Governor.Served
	to.Governor = &old
	for i := range ps.Outposts {
		if o := &ps.Outposts[i]; o != to && o != from && o.Governor != nil && o.Governor.Home == before && o.StandIn == nil {
			planet.Follow(o, to)
		}
	}
}

// leaveHome lets a governor move out of a colony that someone else will run, if they have others.
func (ps *PlayerSession) leaveHome(op *catalog.OutpostState) {
	if op.Governor == nil || op.StandIn != nil {
		return
	}
	if more := ps.alsoRuns(op); len(more) > 0 {
		ps.moveGovernor(op, more[0])
	}
}

// joinGovernorLocked puts a colony under a governor the player already has.
func (w *World) joinGovernorLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		Home      string `json:"home"`
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	if json.Unmarshal(raw, &c) != nil {
		return bad
	}
	op, home := ps.outpost(c.OutpostID), ps.outpost(c.Home)
	if op == nil || op.Hex == nil || home == nil || home == op || home.Governor == nil || home.Governor.Home != "" {
		return bad
	}
	g, now := home.Governor, op.Governor
	def, team := catalog.GovernorTypes[g.Type], catalog.Colonies.Team
	switch far := starDist(w.stars[op.SystemID], w.stars[home.SystemID]); {
	case op.StandIn != nil || home.StandIn != nil:
		return &CmdError{Code: "FORBIDDEN", Message: "Caretakers stand in while you are away. Press \"I'm back\" first."}
	case now != nil && now.Home == home.ID:
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing would change."}
	case 1+len(ps.alsoRuns(home)) >= def.Runs:
		if def.Runs == 1 {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("A %s runs one colony only.", def.Name)}
		}
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("A %s can run %d colonies at most.", def.Name, def.Runs)}
	case far > team.WithinLY:
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("%s is %.0f LY from %s. A governor can run colonies up to %.0f LY from where they live.", op.PlanetName, far, home.PlanetName, team.WithinLY)}
	// A change must never make a council that is late go away.
	case now != nil && now.Since > catalog.GovernorTypes[now.Type].EveryDays:
		return &CmdError{Code: "FORBIDDEN", Message: now.Name + " waits for a council. Hold it first."}
	case g.Since > def.EveryDays:
		return &CmdError{Code: "FORBIDDEN", Message: g.Name + " waits for a council. Hold it first."}
	case now != nil && now.Type != g.Type && now.Served < catalog.Governors.ServeDays && def.Credits > 0:
		return tooSoon()
	}
	ps.leaveHome(op)
	planet.Join(op, home)
	op.Margin = planet.Margin(op, false)
	w.orderColoniesLocked(ps)
	w.pushEvent(ps, "success", fmt.Sprintf("%s now runs %s too: %d colonies, and one council for all of them.", g.Name, op.PlanetName, 1+len(ps.alsoRuns(home))))
	return nil
}

func tooSoon() *CmdError {
	return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("A governor stays for at least %.0f days. Only a Caretaker can take over sooner.", catalog.Governors.ServeDays)}
}

// stepSpecialityLocked brings a change of what a colony is for to its end.
func (w *World) stepSpecialityLocked(ps *PlayerSession, op *catalog.OutpostState, dt float64) {
	if op.NextSpeciality == "" {
		return
	}
	if op.SpecialitySec -= dt; op.SpecialitySec > 0 {
		return
	}
	op.Speciality, op.NextSpeciality, op.SpecialitySec = op.NextSpeciality, "", 0
	ps.Dirty = true
	w.pushEvent(ps, "success", op.PlanetName+" has changed. Its speciality is "+catalog.Specialities[op.Speciality].Name+" now.")
}

// setSpecialityLocked says what a colony is for. The first choice is free and at once.
func (w *World) setSpecialityLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID  string `json:"outpostId"`
		Speciality string `json:"speciality"`
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	if json.Unmarshal(raw, &c) != nil {
		return bad
	}
	rules, op := catalog.Colonies.Speciality, ps.outpost(c.OutpostID)
	def, known := catalog.Specialities[c.Speciality]
	switch {
	case op == nil || op.Hex == nil || !known:
		return bad
	case !hasResearch(ps, rules.Research):
		return &CmdError{Code: "FORBIDDEN", Message: "Research " + catalog.ResearchTree[rules.Research].Name + " first."}
	case op.Stage < rules.Stage:
		return &CmdError{Code: "FORBIDDEN", Message: "Only a " + catalog.Town.Stages[rules.Stage].Name + " or a larger colony has a speciality."}
	case op.NextSpeciality != "":
		return &CmdError{Code: "FORBIDDEN", Message: op.PlanetName + " is changing already."}
	case op.Speciality == c.Speciality:
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing would change."}
	case op.Speciality == "":
		op.Speciality = c.Speciality
		w.orderColoniesLocked(ps)
		w.pushEvent(ps, "success", "The speciality of "+op.PlanetName+" is "+def.Name+" now.")
		return nil
	case ps.Player.Credits < rules.Credits:
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("That costs %d cr.", rules.Credits)}
	}
	ps.Player.Credits -= rules.Credits
	w.recordLedger(context.Background(), "colony_speciality", moveEntries("player:"+ps.ID, "npc:treasury", "credits", rules.Credits))
	op.NextSpeciality, op.SpecialitySec = c.Speciality, rules.Days*governorDaySec
	w.pushEvent(ps, "success", fmt.Sprintf("%s changes its speciality to %s. It takes a day.", op.PlanetName, def.Name))
	return nil
}

func (w *World) appointGovernorLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		Governor  string `json:"governor"` // empty for none
		All       bool   `json:"all"`      // in every colony that the governor of this one runs
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	if json.Unmarshal(raw, &c) != nil {
		return bad
	}
	op := ps.outpost(c.OutpostID)
	def, known := catalog.GovernorTypes[c.Governor]
	if op == nil || op.Hex == nil || !known && c.Governor != "" {
		return bad
	}
	now := op.Governor
	// One who runs other colonies too can leave just this one, for another of the same kind.
	home := ps.homeOf(op)
	shares := now != nil && op.StandIn == nil && home != nil && (home != op || len(ps.alsoRuns(op)) > 0)
	if now == nil && !known || now != nil && now.Type == c.Governor && (!shares || c.All) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing would change."}
	}
	if now != nil && now.Type == c.Governor && now.Since > def.EveryDays {
		return &CmdError{Code: "FORBIDDEN", Message: now.Name + " waits for a council. Hold it first."}
	}
	var team []*catalog.OutpostState // that change with this one
	if c.All && shares {
		if home != op {
			team = append(team, home)
		}
		for _, o := range ps.alsoRuns(home) {
			if o != op {
				team = append(team, o)
			}
		}
		if known && 1+len(team) > def.Runs {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("A %s can run %d of them at most.", def.Name, def.Runs)}
		}
	}
	// Whoever is free to appoint can always take over, so nobody is stuck with too much to do.
	if now != nil && (!known || def.Credits > 0) {
		for _, o := range append([]*catalog.OutpostState{op}, team...) {
			if o.Governor.Served < catalog.Governors.ServeDays {
				return tooSoon()
			}
		}
	}
	d := w.planetLocked(op.PlanetID)
	if !known {
		if len(team) > 0 {
			return bad
		}
		ps.leaveHome(op)
		planet.Dismiss(op, d.profile)
		op.Margin = 0
		w.pushEvent(ps, "success", now.Name+" has left. "+op.PlanetName+" is yours to run.")
		return nil
	}
	if def.Research != "" && !hasResearch(ps, def.Research) {
		return &CmdError{Code: "FORBIDDEN", Message: "Research " + catalog.ResearchTree[def.Research].Name + " first."}
	}
	if countColonies(ps) < def.Colonies {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("A %s comes once you have %d colonies.", def.Name, def.Colonies)}
	}
	if def.TrustStep > 0 {
		n := 0
		for i := range ps.Outposts {
			g := ps.Outposts[i].Governor
			if s := ps.Outposts[i].StandIn; s != nil {
				g = s.Governor // who comes back
			}
			if g != nil && g.Type == def.ID {
				n++
			}
		}
		if n >= catalog.Governors.MostDemanding {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can have %d Tycoons at most.", n)}
		}
	}
	cost := def.Credits * int64(1+len(team))
	if ps.Player.Credits < cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("That costs %d cr.", cost)}
	}
	if cost > 0 {
		ps.Player.Credits -= cost
		w.recordLedger(context.Background(), "governor", moveEntries("player:"+ps.ID, "npc:treasury", "credits", cost))
	}
	if len(team) == 0 {
		ps.leaveHome(op)
	}
	planet.Appoint(op, d.profile, def.ID)
	op.Margin = planet.Margin(op, false)
	for _, o := range team {
		planet.Join(o, op)
		o.Margin = op.Margin
	}
	w.orderColoniesLocked(ps)
	if len(team) > 0 {
		w.pushEvent(ps, "success", fmt.Sprintf("%s now runs %d colonies as their %s.", op.Governor.Name, 1+len(team), def.Name))
		return nil
	}
	w.pushEvent(ps, "success", fmt.Sprintf("%s now runs %s as its %s.", op.Governor.Name, op.PlanetName, def.Name))
	return nil
}

func (w *World) holdCouncilLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		Choices   []int  `json:"choices"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	}
	op := ps.outpost(c.OutpostID)
	if op == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Colony not found."}
	}
	if op = ps.homeOf(op); op == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is no such council to hold."}
	}
	more := ps.alsoRuns(op)
	credits, _, ok := planet.CouncilCost(op.Governor, c.Choices)
	credits *= int64(1 + len(more))
	if !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is no such council to hold."}
	}
	if ps.Player.Credits < credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("That costs %d cr.", credits)}
	}
	r := planet.HoldCouncil(op, c.Choices, governorDaySec, more...)
	if r.Err != "" {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: r.Err}
	}
	if credits > 0 {
		ps.Player.Credits -= credits
		w.recordLedger(context.Background(), "colony_event", moveEntries("player:"+ps.ID, "npc:treasury", "credits", credits))
	}
	for _, o := range append(more, op) {
		o.Margin = planet.Margin(o, false)
	}
	where := op.PlanetName
	if len(more) > 0 {
		where = fmt.Sprintf("All %d colonies of %s", 1+len(more), op.Governor.Name)
	}
	w.pushEvent(ps, r.Severity, where+": "+r.Message)
	return nil
}
