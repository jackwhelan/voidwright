package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// councilDaySec is how long a governor's day is. Solo has short ones, that pass only while playing.
func (w *World) councilDaySec() float64 {
	if w.solo {
		return catalog.Governors.SoloDayHours * 3600
	}
	return 24 * 3600
}

// stepGovernorsLocked runs the governors' clocks. Unlike the colonies, they don't pause for a pilot who is away.
func (w *World) stepGovernorsLocked(ps *PlayerSession, dt float64) {
	if w.solo && !ps.Online {
		return // the game was closed
	}
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.Governor == nil {
			continue
		}
		day := math.Floor(op.Governor.Served)
		if msg := planet.StepGovernor(op, w.planetLocked(op.PlanetID).profile, dt/w.councilDaySec()); msg != "" {
			w.pushEvent(ps, "warn", msg)
			ps.Dirty = true
		}
		if math.Floor(op.Governor.Served) != day {
			ps.Dirty = true // nothing else may change while its owner is away
		}
		op.Margin = planet.Margin(op, false)
	}
}

func (w *World) appointGovernorLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		Governor  string `json:"governor"` // empty for none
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
	if now == nil && !known || now != nil && now.Type == c.Governor {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing would change."}
	}
	// Whoever is free to appoint can always take over, so nobody is stuck with too much to do.
	if now != nil && now.Served < catalog.Governors.ServeDays && (!known || def.Credits > 0) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("A governor stays for at least %.0f days. Only a Caretaker can take over sooner.", catalog.Governors.ServeDays)}
	}
	d := w.planetLocked(op.PlanetID)
	if !known {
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
			if g := ps.Outposts[i].Governor; g != nil && g.Type == def.ID {
				n++
			}
		}
		if n >= catalog.Governors.MostDemanding {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can have %d Tycoons at most.", n)}
		}
	}
	if ps.Player.Credits < def.Credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("That costs %d cr.", def.Credits)}
	}
	if def.Credits > 0 {
		ps.Player.Credits -= def.Credits
		w.recordLedger(context.Background(), "governor", moveEntries("player:"+ps.ID, "npc:treasury", "credits", def.Credits))
	}
	planet.Appoint(op, d.profile, def.ID)
	op.Margin = planet.Margin(op, false)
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
	credits, _, ok := planet.CouncilCost(op.Governor, c.Choices)
	if !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is no such council to hold."}
	}
	if ps.Player.Credits < credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("That costs %d cr.", credits)}
	}
	r := planet.HoldCouncil(op, c.Choices, w.councilDaySec())
	if r.Err != "" {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: r.Err}
	}
	if credits > 0 {
		ps.Player.Credits -= credits
		w.recordLedger(context.Background(), "colony_event", moveEntries("player:"+ps.ID, "npc:treasury", "credits", credits))
	}
	op.Margin = planet.Margin(op, false)
	w.pushEvent(ps, r.Severity, op.PlanetName+": "+r.Message)
	return nil
}
