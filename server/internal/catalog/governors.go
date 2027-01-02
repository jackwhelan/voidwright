package catalog

import (
	"fmt"
	"slices"
)

// GovernorDef is a type of governor. Those who earn more want their owner more often. Margins are
// percent of ore, food, research data and wages, and days are real ones.
type GovernorDef struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Word      string     `json:"word"`
	Text      string     `json:"text"`
	Research  ResearchID `json:"research"` // needed, if any
	Colonies  int        `json:"colonies"` // that the owner must have, if any
	Credits   int64      `json:"credits"`  // to appoint one
	EveryDays float64    `json:"everyDays"`
	Margin    int        `json:"margin"`
	// A demanding governor has trust: more margin for each council held on time. One that is late
	// takes the whole margin, until another is held on time.
	TrustStep int `json:"trustStep"`
	TrustMost int `json:"trustMost"`
	// LateStep is what a late council costs each week, up to LateMost.
	LateStep   int     `json:"lateStep"`
	LateMost   int     `json:"lateMost"`
	UnrestDays float64 `json:"unrestDays"` // without a council until mines and Labs stop
	SleepDays  float64 `json:"sleepDays"`  // the same, until nobody moves in any more
	LeadDays   float64 `json:"leadDays"`   // the same, until the colony starts to decline
	FallPerDay float64 `json:"fallPerDay"` // how fast its condition falls then, if not as usual
	Parts      float64 `json:"parts"`      // maintenance parts it uses, as a share of the usual, if not that
	Runs       int     `json:"runs"`       // colonies that one can run
}

type CouncilChoice struct {
	Label      string  `json:"label"`
	Text       string  `json:"text"`
	Credits    int64   `json:"credits"`
	Ore        int     `json:"ore"`
	Morale     float64 `json:"morale"`
	Population float64 `json:"population"` // percent
	Boost      int     `json:"boost"`      // percent of the mines' output, for BoostDays
	Data       int     `json:"data"`
}

// CouncilDef is something a governor asks. Nothing about it is left to chance.
type CouncilDef struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	Governors []string        `json:"governors"` // who asks this, or everyone
	When      string          `json:"when"`      // what must be going on in the colony. These come first.
	Choices   []CouncilChoice `json:"choices"`
}

type governorData struct {
	PayPerHour    float64       `json:"payPerHour"`
	ServeDays     float64       `json:"serveDays"` // before another can take over, unless it is a free one
	BoostDays     float64       `json:"boostDays"`
	MostDemanding int           `json:"mostDemanding"` // governors with trust that one pilot can have
	OwnHand       int           `json:"ownHand"`       // margin for owners who answer their first colonies' events
	Questions     int           `json:"questions"`     // in a council
	Recent        int           `json:"recent"`        // questions that are not asked again yet
	Types         []GovernorDef `json:"types"`
	Names         []string      `json:"names"`
	Councils      []CouncilDef  `json:"councils"`
}

var (
	Governors     = mustLoad[governorData]("governors.json")
	GovernorTypes = index(Governors.Types, func(g GovernorDef) string { return g.ID })
	Councils      = index(Governors.Councils, func(c CouncilDef) string { return c.ID })
)

// GovernorCaretaker is the one who stands in for an owner who is going away.
const GovernorCaretaker = "caretaker"

// CouncilNeeds are what CouncilDef.When can be.
var CouncilNeeds = []string{"", "short", "unhappy", "crowded", "idle"}

func validateGovernors() error {
	d := Governors
	if d.PayPerHour <= 0 || d.ServeDays <= 0 || d.BoostDays <= 0 || d.Questions < 1 || len(d.Names) == 0 {
		return fmt.Errorf("governors.json lacks a rule")
	}
	if _, ok := GovernorTypes[GovernorCaretaker]; !ok {
		return fmt.Errorf("governors.json needs a caretaker")
	}
	for _, g := range d.Types {
		if g.Name == "" || g.EveryDays <= 0 || g.Runs < 1 || g.LeadDays < g.EveryDays {
			return fmt.Errorf("governor %q needs a name, colonies to run, days between councils and no fewer until it stops leading", g.ID)
		}
		if _, ok := ResearchTree[g.Research]; g.Research != "" && !ok {
			return fmt.Errorf("governor %q needs unknown research", g.ID)
		}
		always := 0
		for _, c := range d.Councils {
			if c.When == "" && (len(c.Governors) == 0 || slices.Contains(c.Governors, g.ID)) {
				always++
			}
		}
		if always < d.Recent+d.Questions {
			return fmt.Errorf("governor %q runs out of questions", g.ID)
		}
	}
	for _, c := range d.Councils {
		free := slices.ContainsFunc(c.Choices, func(o CouncilChoice) bool { return o.Credits == 0 && o.Ore == 0 })
		if c.Name == "" || len(c.Choices) < 2 || !free || !slices.Contains(CouncilNeeds, c.When) {
			return fmt.Errorf("council question %q needs a name, two choices and a free one", c.ID)
		}
	}
	return nil
}
