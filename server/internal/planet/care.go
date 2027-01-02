package planet

import (
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Every colony has a condition from 0 to 100. It falls while the colony has no maintenance parts or
// nobody is in charge, and rises again once it has both.

const careDaySec = 24 * 3600

func Condition(op *catalog.OutpostState) float64 { return 100 - op.Neglect }

// Care is what a colony's condition means for it.
func Care(op *catalog.OutpostState) catalog.CareStage {
	stages := catalog.Town.Care.Stages
	for _, s := range stages {
		if Condition(op) >= s.Least {
			return s
		}
	}
	return stages[len(stages)-1]
}

// unhappy is the morale under which a colony no longer looks like a happy one. Supplies and a few
// buildings for the people lift it above this.
const unhappy = 50

// Look is what anyone can see of how a colony is doing: 0 if it is in order, supplied and happy, 1 if it
// is worn, unhappy or people go without something, 2 if it is neglected and 3 if it will soon be lost.
// Raid damage shows as 1 or 2.
func Look(op *catalog.OutpostState) int {
	look := careLook(op)
	if op.Raided.Slower >= catalog.Encounters.Raid.Heavy.Slower {
		return max(look, 2)
	} else if op.Raided.Slower > 0 {
		return max(look, 1)
	}
	return look
}

func careLook(op *catalog.OutpostState) int {
	stages := catalog.Town.Care.Stages
	for i, s := range stages {
		if Condition(op) >= s.Least {
			if i == 0 && (op.Morale < unhappy || goesWithout(op)) {
				return 1
			}
			return i
		}
	}
	return len(stages) - 1
}

// goesWithout is whether more people live there than can without a supply that has been missing for an hour.
func goesWithout(op *catalog.OutpostState) bool {
	for _, n := range Needs(op) {
		if _, met := op.Supplied[n.ID]; !met && op.Short[n.ID] >= 1 && op.Population > n.Without+0.5 {
			return true
		}
	}
	return false
}

// PartsPerDay is how many maintenance parts a colony uses. The Hub counts as one level.
func PartsPerDay(op *catalog.OutpostState) float64 {
	share := 1.0
	if op.Governor != nil {
		if more := catalog.GovernorTypes[op.Governor.Type].Parts; more > 0 {
			share = more
		}
	}
	if op.Systems {
		share *= catalog.Colonies.Systems.Parts
	}
	return float64(op.Works.Levels+1) / catalog.Town.Care.LevelsPerPart * share
}

// LeadDays is how long the governor of a colony leads it without a council.
func LeadDays(op *catalog.OutpostState) float64 {
	days := catalog.GovernorTypes[op.Governor.Type].LeadDays
	if op.Systems && op.Governor.Type == catalog.GovernorCaretaker {
		days += catalog.Colonies.Systems.CaretakerDays
	}
	return days
}

// Led is whether somebody is in charge: a governor who had a council lately, or an owner who played lately.
func Led(op *catalog.OutpostState, awayDays float64) bool {
	if g := op.Governor; g != nil {
		return g.Since <= LeadDays(op)
	}
	return awayDays <= catalog.Town.Care.LeaderDays
}

// StepCare moves a colony's condition. NoParts and NoLeader say what it lacks. It returns a message
// when it falls into a worse stage. While it is safe, its condition stays above 0.
func StepCare(op *catalog.OutpostState, dt float64, safe bool) string {
	c := catalog.Town.Care
	before, days := Care(op), dt/careDaySec
	if !op.NoParts && !op.NoLeader {
		op.Neglect = math.Max(0, op.Neglect-c.RisePerDay*days)
		return ""
	}
	fall := c.FallPerDay
	if op.Governor != nil {
		if faster := catalog.GovernorTypes[op.Governor.Type].FallPerDay; faster > 0 {
			fall = faster
		}
	}
	most := 100.0
	if safe {
		most = math.Max(op.Neglect, 99)
	}
	op.Neglect = math.Min(most, op.Neglect+fall*days)
	if now := Care(op); now.Name != before.Name {
		return op.PlanetName + " is " + careWords[now.Name] + ". " + CareAdvice(op)
	}
	return ""
}

var careWords = map[string]string{"Worn": "getting worn, and makes less", "Neglected": "neglected, and nobody moves there", "Disarray": "in disarray, and will soon be lost"}

// CareAdvice says what would stop a colony's decline.
func CareAdvice(op *catalog.OutpostState) string {
	parts := "It needs " + catalog.Resources[catalog.Town.Care.Part].Name + "."
	switch {
	case !op.NoLeader:
		return parts
	case op.Governor != nil && op.NoParts:
		return parts + " " + op.Governor.Name + " also waits for a council."
	case op.Governor != nil:
		return op.Governor.Name + " waits for a council."
	case op.NoParts:
		return parts + " Nobody is in charge either."
	}
	return "Nobody is in charge."
}

// Collapses is whether a colony that is lost falls into ruin instead of running itself. joined is
// whether relays join it to Cradle. Those under a Tycoon don't need any to revolt.
func Collapses(op *catalog.OutpostState, joined bool) bool {
	c := catalog.Town.Care
	if op.Governor != nil && catalog.GovernorTypes[op.Governor.Type].TrustStep > 0 {
		joined = true
	}
	return op.Population <= c.CollapsePeople || op.Population <= c.RevoltPeople && !joined
}

// RepairCost is how many parts bring a colony back into perfect order at once.
func RepairCost(op *catalog.OutpostState) int {
	if op.Neglect < 0.5 {
		return 0
	}
	return max(1, int(math.Ceil(PartsPerDay(op)*op.Neglect/catalog.Town.Care.RisePerDay-1e-9)))
}

// Repair uses up to that many parts.
func Repair(op *catalog.OutpostState, parts int) {
	if parts >= RepairCost(op) {
		op.Neglect = 0
		return
	}
	op.Neglect = math.Max(0, op.Neglect-float64(parts)/PartsPerDay(op)*catalog.Town.Care.RisePerDay)
}
