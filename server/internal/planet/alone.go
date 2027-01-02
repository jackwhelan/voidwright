package planet

import (
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// A crew that works by itself. It knows no more than its pilot would, takes no risk with anybody's life, and stays out of
// vaults and away from ways down.

// Spot is where a crew lands that may choose: flat ground near what it knows of, or else near ground that nobody has seen.
// It is -1 if there is none.
func Spot(g *Ground) int {
	width, height := g.Surface.Width, g.Surface.Height
	var goals []int
	for h := range len(g.Record.Known) {
		if g.worth(nil, h) > 0 {
			goals = append(goals, h)
		}
	}
	best, most := []int{}, math.Inf(-1)
	for h := range len(g.Record.Known) {
		if g.terrain(h).Rough != "L" {
			continue
		}
		score := 0.0
		for _, at := range goals {
			score += math.Max(0, float64(9-Distance(h, at, width, true)))
		}
		for _, near := range Within(h, 2, width, height) {
			if !knows(g.Record, near, explored) {
				score += 0.5
			}
		}
		if score > most {
			best, most = best[:0], score
		}
		if score == most {
			best = append(best, h)
		}
	}
	if len(best) == 0 {
		return -1
	}
	return best[g.Luck("spot")%uint32(len(best))]
}

// worth is what a crew expects of a hex, apart from seeing new ground. Without an expedition it has a drill.
func (g *Ground) worth(e *catalog.Expedition, hex int) float64 {
	r, sum := catalog.Expeditions.Boat, 0.0
	times := func(goal string) float64 {
		if e != nil && e.Goal == goal {
			return r.GoalWorth
		}
		return 1
	}
	if site, ok := g.Sites[hex]; ok && knows(g.Record, hex, knowSites) && !slices.Contains(g.Record.Used, hex) && (e == nil || !slices.Contains(e.Passed, hex)) &&
		!(knows(g.Record, hex, explored) && goesInside(site)) {
		sum += r.SiteWorth * times(catalog.GoalSites)
	}
	if _, ok := g.Surface.Deposits[hex]; ok && knows(g.Record, hex, knowDeposits) &&
		(e == nil || e.Items[catalog.ItemDrill] > 0 && !slices.Contains(e.Dug, hex)) {
		sum += r.OreWorth * times(catalog.GoalOre)
	}
	return sum
}

func goesInside(site string) bool { return site == "vault" || catalog.CrewPlaces[site].Leads != "" }

// guess is what a hex seems to cost. Of ground that only a rough scan has shown, a crew knows no more than its height.
func (g *Ground) guess(e *catalog.Expedition, hex int) int {
	if knows(g.Record, hex, knowTerrain) {
		return moveCost(g, e, hex)
	}
	if g.terrain(hex).Rough == "L" {
		return 2
	}
	return 4
}

// reachable finds the cheapest way from a hex to all others within a budget, or from all others to it. Via has the hex
// before each on that way.
func (g *Ground) reachable(e *catalog.Expedition, from, budget int, towards bool) (cost, via map[int]int) {
	cost, via = map[int]int{from: 0}, map[int]int{}
	byCost := make([][]int, budget+1)
	byCost[0] = []int{from}
	for c := 0; c <= budget; c++ {
		for i := 0; i < len(byCost[c]); i++ {
			at := byCost[c][i]
			if cost[at] != c {
				continue
			}
			for _, next := range Neighbors(at, g.Surface.Width, g.Surface.Height, true) {
				step := g.guess(e, next)
				if towards {
					step = g.guess(e, at)
				}
				if old, ok := cost[next]; c+step <= budget && (!ok || c+step < old) {
					cost[next], via[next] = c+step, at
					byCost[c+step] = append(byCost[c+step], next)
				}
			}
		}
	}
	return cost, via
}

// Work has a crew that is by itself do one thing. It reports true once they are at their ship with nothing left to do.
func Work(g *Ground, e *catalog.Expedition) (Result, bool) {
	rules := catalog.Expeditions.Rules
	if e.Items[catalog.ItemMedkit] > 0 && slices.ContainsFunc(e.Crew, func(m catalog.CrewMember) bool { return m.Hurt }) {
		return UseItem(g, e, catalog.ItemMedkit), false
	}
	back, home := g.reachable(e, e.Landing, max(e.Power, 1), true)
	wayBack, canReturn := back[e.Hex]
	if e.Site != nil {
		choice := -1
		if !e.Homeward && canReturn {
			choice = g.safest(e, e.Power-wayBack)
		}
		if choice < 0 {
			e.Passed = append(e.Passed, e.Hex)
		}
		return ResolveSite(g, e, choice, false, false), false
	}
	if !e.Homeward {
		if _, ore := g.Surface.Deposits[e.Hex]; ore && canReturn && e.Items[catalog.ItemDrill] > 0 && !slices.Contains(e.Dug, e.Hex) && e.Power-rules.DrillPower >= wayBack {
			return UseItem(g, e, catalog.ItemDrill), false
		}
		if next := g.next(e, back); next >= 0 {
			return Move(g, e, next), false
		}
		if e.Items[catalog.ItemCamp] > 0 && canCamp(g, e) == "" && e.Power+rules.CampPower <= e.MaxPower {
			return UseItem(g, e, catalog.ItemCamp), false
		}
		e.Homeward = true
	}
	if e.Hex == e.Landing {
		return Result{}, true
	}
	to, ok := home[e.Hex]
	if !ok || e.Power < moveCost(g, e, to) { // the ground was worse than it looked
		if e.Items[catalog.ItemCamp] > 0 && canCamp(g, e) == "" {
			return UseItem(g, e, catalog.ItemCamp), false
		}
		return Result{Ended: "lost", Severity: "warn", Message: "Your crew is out of power on " + g.Planet.Name + ". Their ship picks them up, but not what they carried."}, false
	}
	return Move(g, e, to), false
}

// next is the first step towards what seems the best use of their power, or -1.
func (g *Ground) next(e *catalog.Expedition, back map[int]int) int {
	r := catalog.Expeditions.Boat
	ways, via := g.reachable(e, e.Hex, e.Power, false)
	best, most := -1, 0.0
	for hex, cost := range ways {
		home, ok := back[hex]
		if hex == e.Hex || !ok || cost+home+r.Reserve > e.Power {
			continue
		}
		worth := g.worth(e, hex)
		for _, near := range Within(hex, 1, g.Surface.Width, g.Surface.Height) {
			if !knows(g.Record, near, explored) {
				if worth += r.HexWorth; e.Goal == catalog.GoalFar {
					worth += r.HexWorth * (r.GoalWorth - 1)
				}
			}
		}
		// The order of a map is never the same, so the hex decides between equals.
		if worth /= float64(cost) + 1.5; worth > most || worth == most && worth > 0 && hex < best {
			best, most = hex, worth
		}
	}
	for best >= 0 && via[best] != e.Hex {
		best = via[best]
	}
	return best
}

// safest is the choice that promises most at the place where they stand, among those that hurt nobody, can hardly wreck the
// rover and take no more power than there is to spare. It is -1 if none does.
func (g *Ground) safest(e *catalog.Expedition, spare int) int {
	site, best, most := *e.Site, -1, 0.0
	if goesInside(site) {
		return -1
	}
	value := func(loot []catalog.LootRange) (sum float64) {
		for _, l := range loot {
			sum += float64(l.Min+l.Max) / 2
		}
		return sum
	}
	consider := func(i, power int, damage, worth float64) {
		if worth = worth + 1 - float64(power)*0.5; power <= spare && damage < float64(e.Hull-1) && worth-damage*4 > most {
			best, most = i, worth-damage*4
		}
	}
	plain := catalog.Sites[site].Choices
	for i, c := range plain {
		all, damage, worth := 0.0, 0.0, 0.0
		for _, o := range c.Outcomes {
			all += float64(o.Weight)
			damage = math.Max(damage, float64(o.Damage))
			worth += float64(o.Weight) * (value(o.Loot) + float64(o.Power)*0.5)
		}
		consider(i, c.Power, damage, worth/math.Max(all, 1))
	}
	for i, c := range CrewChoices(site) {
		if c.Danger {
			continue
		}
		odds, worth, damage := float64(Odds(e, c))/100, value(c.Good.Loot)+float64(c.Good.Power)*0.5, 0.0
		if worth *= odds; c.Bad != nil {
			worth += (1 - odds) * (value(c.Bad.Loot) + float64(c.Bad.Power)*0.5)
			damage = float64(c.Bad.Damage)
		}
		consider(len(plain)+i, ChoiceCost(e, c), damage, worth)
	}
	return best
}
