package sim

import (
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Colonies as docs/plans/ has them, for the simulator only: stages, wages, upkeep, parts, governors and decline.

const (
	stageCamp = iota
	stageTown
	stageCity
)

var (
	stageHomes  = [...]float64{100, 1500, 5000}
	stageLevels = [...]float64{4, 40, 108}
	stageSupply = [...]float64{2, 6, 9} // value an hour for each 100 people
	// Units of common, uncommon and rare ore an hour.
	stageOre = [...][3]float64{{24}, {77, 10}, {106, 13, 4.4}}
)

// governor is who runs a colony: 0 for its owner, or one of three types.
type governor byte

const (
	noGovernor governor = 0
	tycoon     governor = 't'
	steward    governor = 's'
	caretaker  governor = 'c'
)

// limits are the days between councils, and the days without one before condition falls, and how fast.
func (g governor) limits() (every, grace, fall float64) {
	switch g {
	case tycoon:
		return 2, 3, 5
	case steward:
		return 7, 30, 2
	case caretaker:
		return 30, 45, 2
	}
	return 14, 14, 2
}

type simColony struct {
	governor  governor
	stage     int
	distance  float64 // light years from Cradle
	quality   float64 // how good the planet, morale and market are: 1 is ordinary
	people    float64
	condition float64
	council   float64 // the day of the last one
	trust     float64 // what a tycoon adds to the usual 10%, or takes away after a late council
	unpaid    bool    // parts or administration are missing
}

func newColony(g governor, day, distance, quality float64) *simColony {
	return &simColony{governor: g, distance: distance, quality: quality, people: 50, condition: 100, council: day}
}

// visit holds a council if it is due, or would be before the owner's next visit in gap days.
func (c *simColony) visit(day, gap float64) bool {
	every, _, _ := c.governor.limits()
	since := day - c.council
	if c.governor != noGovernor && (since < every/2 || since+gap <= every) {
		return false
	}
	if c.governor == tycoon {
		if since <= every+0.01 {
			c.trust = math.Min(0.2, c.trust+0.05)
		} else {
			c.trust = -0.1 // no bonus until a council is held on time
		}
	}
	c.council = day
	return c.governor != noGovernor
}

// margin is what the governor adds to everything the colony earns. ownHand is for an owner's first two colonies.
func (c *simColony) margin(day float64, ownHand bool) float64 {
	every, _, _ := c.governor.limits()
	late := day - c.council - every
	switch c.governor {
	case tycoon:
		if late > 0 {
			return 1
		}
		return 1.1 + c.trust
	case steward:
		if late > 0 {
			return 1 - math.Min(0.15, 0.05*math.Ceil(late/7))
		}
		return 1
	case caretaker:
		return 0.75
	}
	if ownHand {
		return 1.1
	}
	return 1
}

func (c *simColony) works() float64 {
	switch {
	case c.governor == tycoon && c.condition < 50:
		return 0 // unrest
	case c.condition >= 75:
		return 1
	case c.condition >= 50:
		return 0.9
	case c.condition >= 25:
		return 0.75
	}
	return 0.5
}

type colonyHours struct {
	wages, upkeep, parts, supplies float64
	ore                            [3]float64
}

// run is some hours of one colony. share is the exchange's allowance, which wages and upkeep follow.
func (c *simColony) run(day, hours float64, running, ownHand bool, share float64) (out colonyHours) {
	_, grace, fall := c.governor.limits()
	if day-c.council > grace || c.unpaid {
		c.condition = math.Max(0, c.condition-fall*hours/24)
	} else {
		c.condition = math.Min(100, c.condition+10*hours/24)
	}
	out.parts = stageLevels[c.stage] / 40 * hours / 24
	if c.governor == tycoon {
		out.parts *= 1.5
		if c.condition < 50 {
			out.parts *= 2
		}
	}
	if !running {
		return out
	}
	homes := stageHomes[c.stage]
	if c.people < homes && c.condition >= 50 {
		c.people = math.Min(homes, c.people+math.Max(5, c.people*0.04)*hours)
	}
	work := c.works() * c.margin(day, ownHand)
	if c.condition >= 25 {
		out.wages = c.people / 100 * planWagePer100 * c.quality * work * share * hours
	}
	upkeep := stageLevels[c.stage]
	if c.governor != noGovernor {
		upkeep += planGovernorHour
	}
	out.upkeep = math.Min(out.wages, upkeep*share*hours)
	out.supplies = c.people / 100 * stageSupply[c.stage] * hours
	for i, units := range stageOre[c.stage] {
		out.ore[i] = units * work * math.Min(1, c.people/homes) * hours
	}
	return out
}

// planAdministration is what holding colonies costs an hour, from the third on.
func planAdministration(colonies []*simColony) (perHour float64) {
	for i, c := range colonies {
		perHour += math.Min(planAdminMax, planAdminStep*math.Max(0, float64(i-1))) * (1 + c.distance/1000)
	}
	return perHour
}

// adminCut is what research takes off administration.
func adminCut(ps *PlayerSession) float64 {
	cut := 1.0
	for _, id := range []catalog.ResearchID{"deep_refining", "precursor_overdrive"} {
		if hasResearch(ps, id) {
			cut *= planAdminCut
		}
	}
	return cut
}

func (s *simulation) stepColonies(b *simPlayer, hours float64, running bool, share float64) {
	if len(b.colonies) == 0 {
		return
	}
	day, paid := s.now/simDaySec, true
	if running {
		paid = s.pay(b, "plan_administration", planAdministration(b.colonies)*adminCut(b.ps)*share*hours)
	}
	for i, c := range b.colonies {
		out := c.run(day, hours, running, i < 2, share)
		s.earn(b, "plan_colony_wages", out.wages)
		s.pay(b, "plan_colony_upkeep", out.upkeep)
		s.pay(b, "plan_supply_fees", out.supplies*planSupplyFee)
		stocked := s.useParts(b, "plan_colony_parts", out.parts)
		if running || !stocked {
			c.unpaid = !stocked || !paid && i == len(b.colonies)-1
		}
		for t, units := range out.ore {
			if i >= 6 {
				units /= 2
			}
			// Stores hold a few days of it. The rest is for other pilots, and brings in no new credits.
			b.dug[t] = math.Min(b.dug[t]+units, 5000)
		}
	}
	b.colonies = slices.DeleteFunc(b.colonies, func(c *simColony) bool {
		if c.condition > 0 || c.stage == stageCamp && b.ground != nil && b.ground.colony == c {
			return false
		}
		b.lost++
		return true
	})
}

func colonyDistance(n int) float64 {
	if n < 2 {
		return 40
	}
	return math.Min(340, 60+20*float64(n-1))
}

func (b *simPlayer) stageCount(stage int) (n int) {
	for _, c := range b.colonies {
		if c.stage >= stage {
			n++
		}
	}
	return n
}

// expand founds colonies and builds them up, for as long as holding one more takes under 60% of what the pilot makes.
func (s *simulation) expand(b *simPlayer) bool {
	if !b.aim.expand || !hasResearch(b.ps, catalog.ResearchColonyHabitats) {
		return false
	}
	if b.ground != nil {
		return s.digFor(b, b.ground)
	}
	raise := func(from int, p *planProject) bool {
		i := slices.IndexFunc(b.colonies, func(c *simColony) bool { return c.stage == from })
		if site := s.open(b, p, "plan_colony_buildings"); site != nil {
			site.colony, b.ground = b.colonies[i], site
		}
		return b.ground != nil
	}
	n := len(b.colonies)
	if b.stageCount(stageTown) < n {
		return raise(stageCamp, planTown)
	}
	running := catalog.Rules.Player.OfflineHours + b.kind.hoursPerDay
	share := float64(s.w.balance.Percent) / 100
	income := (catalog.Rules.Market.AllowanceMax + catalog.Rules.Market.AllowancePerHour*b.kind.hoursPerDay) * share
	next := newColony(governor(b.aim.governor), s.now/simDaySec, colonyDistance(n), s.opts.Plan.quality())
	if n < 2 {
		next.governor = noGovernor
	}
	most := s.opts.Plan.MaxColonies
	more := planAdministration(append(slices.Clone(b.colonies), next))*adminCut(b.ps)*share*running < 0.6*income && (most == 0 || n < most)
	cities := b.stageCount(stageCity)
	b.full = !more && cities == n
	switch {
	case cities < n && (cities < n/2 || !more):
		return raise(stageTown, planCity)
	case !more:
		return false
	}
	cost := planFoundCredits * math.Pow(planFoundGrowth, float64(n)) * (1 + next.distance/1000)
	if float64(b.ps.Player.Credits) < cost+5000 {
		return false
	}
	s.pay(b, "plan_founding", cost)
	b.colonies = append(b.colonies, next)
	b.most = max(b.most, len(b.colonies))
	return true
}
