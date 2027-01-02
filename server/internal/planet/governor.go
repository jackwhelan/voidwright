package planet

import (
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Governors run colonies for their owners. Instead of events, they ask for a council now and then:
// a few questions, answered in one go. The more often one wants a council, the more it earns.

// Margin is the percent that whoever runs a colony adds to what it makes. byHand is for the first
// few colonies, which reward an owner who runs them without a governor.
func Margin(op *catalog.OutpostState, byHand bool) int {
	g := op.Governor
	if g == nil {
		if byHand && op.OwnHand {
			return catalog.Governors.OwnHand
		}
		return 0
	}
	def := catalog.GovernorTypes[g.Type]
	late := g.Since - def.EveryDays
	switch {
	case def.TrustStep > 0 && (late > 0 || g.Missed):
		return 0
	case late > 0 && def.LateStep > 0:
		return def.Margin - min(def.LateMost, def.LateStep*int(math.Ceil(late/7)))
	}
	return def.Margin + g.Trust
}

func MarginMult(op *catalog.OutpostState) float64 { return 1 + float64(op.Margin)/100 }

// WorkMult is what a colony's people make, by who is in charge and the state everything is in.
func WorkMult(op *catalog.OutpostState) float64 { return MarginMult(op) * Care(op).Output }

// DigMult is the same for ore and data, which raid damage slows too. Of damage and neglect only the worse
// counts. Food never suffers from a raid, and gains nothing from medicine: running out of an extra must not
// leave people hungry.
func DigMult(op *catalog.OutpostState) float64 {
	work, _ := Comfort(op)
	return MarginMult(op) * work * math.Min(Care(op).Output, op.Raided.Work())
}

// Unrest is when nobody works in the mines and Labs, because a demanding governor was left alone.
func Unrest(op *catalog.OutpostState) bool {
	g := op.Governor
	if g == nil {
		return false
	}
	limit := catalog.GovernorTypes[g.Type].UnrestDays
	return limit > 0 && g.Since > limit
}

// Asleep is when nobody moves to a colony any more, because a quiet governor was left alone.
func Asleep(op *catalog.OutpostState) bool {
	g := op.Governor
	if g == nil {
		return false
	}
	limit := catalog.GovernorTypes[g.Type].SleepDays
	if limit > 0 && op.Systems {
		limit += catalog.Colonies.Systems.CaretakerDays
	}
	return limit > 0 && g.Since > limit
}

// StepGovernor runs a governor's clock. It returns a message when the owner should know something. more are
// the other colonies that the governor of op runs.
func StepGovernor(op *catalog.OutpostState, p *Profile, days float64, more ...*catalog.OutpostState) string {
	g := op.Governor
	def := catalog.GovernorTypes[g.Type]
	before, restless, asleep := g.Since, Unrest(op), Asleep(op)
	g.Since += days
	g.Served += days
	who, where, earn := g.Name+" on "+op.PlanetName, op.PlanetName, "the colony earns"
	if len(more) > 0 {
		who, where, earn = g.Name, fmt.Sprintf("any of the %d colonies of %s", len(more)+1, g.Name), "all their colonies earn"
	}
	late := before <= def.EveryDays && g.Since > def.EveryDays && (def.TrustStep > 0 || def.LateStep > 0)
	if late && def.TrustStep > 0 {
		g.Missed, g.Trust = true, 0
	}
	// A release may drop questions that somebody was about to answer.
	if slices.ContainsFunc(g.Agenda, func(id string) bool { return catalog.Councils[id].ID == "" }) {
		g.Agenda = nil
	}
	switch {
	case Unrest(op) && !restless:
		return "Unrest on " + op.PlanetName + ": the mines and Labs have stopped. Hold a council with " + g.Name + "."
	case Asleep(op) && !asleep:
		return "Nobody moves to " + where + " any more. Hold a council with " + g.Name + "."
	case late:
		return who + " waited for you in vain, and " + earn + " less for it. Hold the council soon."
	case len(g.Agenda) == 0 && g.Since >= def.EveryDays/2:
		g.Agenda = agenda(op, p, more)
		return who + " would like to hold a council."
	}
	return ""
}

// goingOn is whether a question fits what is going on in a colony.
func goingOn(op *catalog.OutpostState, when string) bool {
	switch when {
	case "short":
		return slices.ContainsFunc(Needs(op), func(n catalog.NeedDef) bool {
			_, met := op.Supplied[n.ID]
			return !met
		})
	case "unhappy":
		return op.Morale < 50
	case "crowded":
		return op.Population >= 0.95*PopulationCap(op) && float64(op.Works.Homes) < stageOf(op).People
	case "idle":
		return Staffed(op) < 0.75
	}
	return true
}

// agenda picks the questions for the next council: first what is going on in any of the colonies, then the rest.
func agenda(op *catalog.OutpostState, p *Profile, more []*catalog.OutpostState) []string {
	op.EventCount++
	rng, g := eventRng(op, p, "council"), op.Governor
	happens := func(when string) bool {
		return goingOn(op, when) || slices.ContainsFunc(more, func(o *catalog.OutpostState) bool { return goingOn(o, when) })
	}
	var out []string
	for _, urgent := range []bool{true, false} {
		var fit []string
		for _, c := range catalog.Governors.Councils {
			if (c.When != "") == urgent && !slices.Contains(g.Recent, c.ID) && happens(c.When) &&
				(len(c.Governors) == 0 || slices.Contains(c.Governors, g.Type)) {
				fit = append(fit, c.ID)
			}
		}
		most := catalog.Governors.Questions
		if urgent {
			most = 1 // a council is never only about what is wrong
		}
		for len(fit) > 0 && len(out) < most {
			i := rng.Int(0, len(fit)-1)
			out = append(out, fit[i])
			fit = slices.Delete(fit, i, i+1)
		}
	}
	return out
}

// CouncilCost is what the choices cost for each colony, and false if they don't answer the questions.
func CouncilCost(g *catalog.Governor, choices []int) (credits int64, ore int, ok bool) {
	if g == nil || len(g.Agenda) == 0 || len(choices) != len(g.Agenda) {
		return 0, 0, false
	}
	for i, id := range g.Agenda {
		options := catalog.Councils[id].Choices
		if choices[i] < 0 || choices[i] >= len(options) {
			return 0, 0, false
		}
		credits += options[choices[i]].Credits
		ore += options[choices[i]].Ore
	}
	return credits, ore, true
}

// takeOre takes units of ore from each colony, of what it has most of. Those with more help out those with
// less. It returns false, and takes nothing, if all together have too little.
func takeOre(team []*catalog.OutpostState, each int) bool {
	need := each * len(team)
	have := 0
	for _, op := range team {
		have += op.Storage[mostOre(op)]
	}
	if have < need {
		return false
	}
	for _, most := range []int{each, need} { // first everyone their own share
		for _, op := range team {
			if rid := mostOre(op); rid != "" {
				n := min(need, most, op.Storage[rid])
				op.Storage[rid] -= n
				need -= n
			}
		}
	}
	return true
}

// HoldCouncil acts on choices that CouncilCost allows, in every colony that the governor of op runs. more
// are the others. The caller takes the credits; ore comes out of their storage. daySec is how long a day is.
func HoldCouncil(op *catalog.OutpostState, choices []int, daySec float64, more ...*catalog.OutpostState) Result {
	g, team := op.Governor, append([]*catalog.OutpostState{op}, more...)
	_, ore, ok := CouncilCost(g, choices)
	if !ok {
		return refuse("There is no such council to hold.")
	}
	if ore > 0 && !takeOre(team, ore) {
		if len(more) > 0 {
			return refuse("Their colonies need %d units of ore in storage for that.", ore*len(team))
		}
		return refuse("The colony needs %d units of one ore in storage for that.", ore)
	}
	r, boost, boosts := Result{Severity: "success"}, 0, false
	for i, id := range g.Agenda {
		c := catalog.Councils[id].Choices[choices[i]]
		for _, op := range team {
			op.Morale = math.Max(0, math.Min(100, op.Morale+c.Morale))
			op.Population = math.Max(1, op.Population*(100+c.Population)/100)
			if c.Data > 0 {
				op.Storage[catalog.ResourceData] += c.Data
			}
		}
		boost += c.Boost
		boosts = boosts || c.Boost != 0
		if i > 0 {
			r.Message += " "
		}
		r.Message += c.Text
	}
	for _, op := range team {
		if boosts { // in place of any that is running
			op.BoostPercent, op.BoostSec = boost, catalog.Governors.BoostDays*daySec
		}
		if op.BoostPercent == 0 {
			op.BoostSec = 0
		}
	}
	def := catalog.GovernorTypes[g.Type]
	switch {
	case def.TrustStep == 0:
	case g.Since > def.EveryDays: // late, and Missed stays until the next
	case g.Missed:
		g.Missed = false
	default:
		g.Trust = min(def.TrustMost, g.Trust+def.TrustStep)
	}
	recent := slices.Concat(g.Recent, g.Agenda)
	g.Recent = recent[max(0, len(recent)-catalog.Governors.Recent):]
	g.Agenda, g.Since = nil, 0
	for _, o := range more {
		Follow(o, op)
	}
	return r
}

// Follow copies the governor of a colony to another that they run too. How long they have served there stays.
func Follow(op, home *catalog.OutpostState) {
	g, served := *home.Governor, 0.0
	if op.Governor != nil {
		served = op.Governor.Served
	}
	g.Served, g.Agenda, g.Recent, g.Home = served, nil, nil, home.ID
	op.Governor = &g
}

// Join puts a colony under a governor who lives in another.
func Join(op, home *catalog.OutpostState) {
	op.Governor = nil
	Follow(op, home)
	op.Event, op.OwnHand, op.StandIn = nil, false, nil
}

// Appoint puts a new governor in charge.
func Appoint(op *catalog.OutpostState, p *Profile, kind string) {
	op.EventCount++
	names := catalog.Governors.Names
	op.Governor = &catalog.Governor{Type: kind, Name: names[eventRng(op, p, "governor").Int(0, len(names)-1)]}
	op.Event, op.OwnHand, op.StandIn = nil, false, nil
}

// Dismiss leaves a colony to its owner again.
func Dismiss(op *catalog.OutpostState, p *Profile) {
	op.Governor, op.OwnHand, op.StandIn = nil, false, nil
	ScheduleEvent(op, p)
}

// StandIn puts a Caretaker in charge for as long as the owner is away.
func StandIn(op *catalog.OutpostState, p *Profile) {
	before := &catalog.StandIn{Governor: op.Governor, Event: op.Event, NextSec: op.NextEventSec, OwnHand: op.OwnHand}
	Appoint(op, p, catalog.GovernorCaretaker)
	op.StandIn = before
}

// StandDown runs a colony as before StandIn, as if no time had passed.
func StandDown(op *catalog.OutpostState) {
	b := op.StandIn
	op.Governor, op.Event, op.NextEventSec, op.OwnHand, op.StandIn = b.Governor, b.Event, b.NextSec, b.OwnHand, nil
}
