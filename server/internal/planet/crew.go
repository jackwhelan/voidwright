package planet

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Expeditions with a crew. They use the rover's ground, moves and sites, and add their own.

// fit is the member with a role who can use it, or nil.
func fit(e *catalog.Expedition, role string) *catalog.CrewMember {
	var best *catalog.CrewMember
	for i := range e.Crew {
		if m := &e.Crew[i]; m.Role == role && !m.Hurt && (best == nil || m.Skill > best.Skill) {
			best = m
		}
	}
	return best
}

func habits(e *catalog.Expedition, of func(catalog.CrewHabit) int) int {
	n := 0
	for _, m := range e.Crew {
		for _, h := range m.Habits() {
			n += of(h)
		}
	}
	return n
}

// luck seeds one thing that chance decides, and never gives the same twice in a trip.
func luck(g *Ground, e *catalog.Expedition) *prng.SeededRng {
	e.Turn++
	return prng.NewSeededRng(g.Luck(fmt.Sprintf("crew:%d:%d", e.Trip, e.Turn)))
}

func moveCost(g *Ground, e *catalog.Expedition, hex int) int { return MoveCost(e, g.terrain(hex)) }

// MoveCost is what ground takes a crew to cross. src/sim-core/crew.ts works out the same, as it does
// for Odds, HurtOdds and ChoiceCost.
func MoveCost(e *catalog.Expedition, t catalog.Terrain) int {
	cost := t.Cost
	if cost > 2 && fit(e, catalog.RolePilot) != nil {
		cost--
	}
	if t.ID == "mountains" && e.Items[catalog.ItemClimb] > 0 {
		cost = min(cost, catalog.Expeditions.Rules.ClimbCost)
	}
	return cost
}

// CheckPack returns the slots a pack takes, or why it cannot go.
func CheckPack(items map[string]int, slots, camps int) string {
	used := 0
	for id, n := range items {
		def, ok := catalog.CrewItems[id]
		most := def.Most
		if id == catalog.ItemCamp {
			most = camps
		}
		if !ok || n < 0 || n > most {
			return "That cannot be packed."
		}
		used += n * def.Slots
	}
	if used > slots {
		return fmt.Sprintf("That takes %d slots, and the lander has %d.", used, slots)
	}
	return ""
}

// StartCrew lands a crew. The caller has checked that they are free, and the pack.
func StartCrew(g *Ground, hex int, strain float64, crew []catalog.CrewMember, items map[string]int, goal string, trip int) (*catalog.Expedition, Result) {
	r := catalog.Expeditions.Rules
	if _, ok := catalog.CrewGoals[goal]; !ok {
		return nil, refuse("Choose a goal first.")
	}
	if goal == catalog.GoalUnder && !hasWays(g) {
		return nil, refuse("There is nothing to go down into here.")
	}
	e, res := land(g, hex, strain, r.Power)
	if e == nil {
		return nil, res
	}
	e.Crew, e.Goal, e.Trip = crew, goal, trip
	e.Hull, e.MaxHull, e.Capacity = r.Hull, r.Hull, r.Capacity
	e.Packed, e.Items, e.Stored = map[string]int{}, map[string]int{}, map[catalog.ResourceID]int{}
	extra := habits(e, func(h catalog.CrewHabit) int { return h.Power })
	for id, n := range items {
		if n <= 0 {
			continue
		}
		def := catalog.CrewItems[id]
		e.Packed[id], e.Items[id] = n, n*max(1, def.Uses)
		extra += n * def.Power
		e.Capacity += float64(n * def.Capacity)
	}
	e.Capacity += float64(habits(e, func(h catalog.CrewHabit) int { return h.Capacity }))
	e.Power += extra
	e.MaxPower = e.Power
	e.Log = "The ramp comes down. " + firstName(e.Crew[0]) + " is the first one out."
	arrive(g, e)
	e.Done = 0 // what they see from the ramp does not count
	return e, Result{Message: "Your crew landed on " + g.Planet.Name + ".", Severity: "info"}
}

// hasWays tells whether there is anything to go down into.
func hasWays(g *Ground) bool {
	for _, site := range g.Sites {
		if catalog.CrewPlaces[site].Leads != "" {
			return true
		}
	}
	return false
}

func firstName(m catalog.CrewMember) string {
	first, _, _ := strings.Cut(m.Name, " ")
	return first
}

// store puts the haul where it is safe.
func store(e *catalog.Expedition) bool {
	if len(e.Haul) == 0 {
		return false
	}
	if e.Stored == nil {
		e.Stored = map[catalog.ResourceID]int{}
	}
	for id, n := range e.Haul {
		e.Stored[id] += n
	}
	clear(e.Haul)
	return true
}

func (g *Ground) atCamp(e *catalog.Expedition) bool {
	return e.Hex == e.Landing || slices.Contains(e.Camps, e.Hex)
}

// AtCamp tells whether a crew stands at a camp of theirs with nothing else going on, so that their ship can leave.
func AtCamp(e *catalog.Expedition) bool {
	return len(e.Crew) > 0 && e.Under == nil && e.Vault == nil && slices.Contains(e.Camps, e.Hex)
}

func reach(e *catalog.Expedition, goal string, n int) {
	if e.Goal == goal {
		e.Done = min(catalog.CrewGoals[goal].Need, e.Done+n)
	}
}

// GoalReached tells whether they did what they came for.
func GoalReached(e *catalog.Expedition) bool {
	g, ok := catalog.CrewGoals[e.Goal]
	return ok && e.Done >= g.Need
}

// GoalData is the Survey Data a trip earns for its goal.
func GoalData(e *catalog.Expedition) int {
	if !GoalReached(e) {
		return 0
	}
	return catalog.CrewGoals[e.Goal].Data + habits(e, func(h catalog.CrewHabit) int { return h.Data })
}

// Odds is how likely a choice is to go well, in percent. The client shows the same number.
func Odds(e *catalog.Expedition, c catalog.CrewChoice) int {
	r := catalog.Expeditions.Rules
	if c.Bad == nil {
		return 100
	}
	odds := c.Odds + habits(e, func(h catalog.CrewHabit) int { return h.Odds })
	if m := fit(e, c.Role); m != nil {
		odds += r.RoleOdds + r.SkillOdds*m.Skill
	}
	if c.Danger && fit(e, catalog.RoleGuard) != nil {
		odds += r.GuardOdds
	}
	if catalog.FriendsAlong(e.Crew) {
		odds += catalog.Lives.FriendOdds
	}
	return min(r.MostOdds, odds)
}

// crewOre keeps a planet of iridium from paying ten times what a planet of iron does.
func crewOre(id catalog.ResourceID, n int) int {
	def, most := catalog.Resources[id], catalog.Expeditions.Rules.OreWorth
	if n <= 0 || def.Group != "ore" || float64(def.BasePrice) <= most {
		return n
	}
	return max(1, int(math.Round(float64(n)*most/float64(def.BasePrice))))
}

// ChoiceCost is the power or air a choice takes.
func ChoiceCost(e *catalog.Expedition, c catalog.CrewChoice) int {
	if c.Role == catalog.RoleEngineer && fit(e, catalog.RoleEngineer) != nil {
		return max(0, c.Power-catalog.Expeditions.Rules.EngineerSaves)
	}
	return c.Power
}

// CrewChoices are those a crew has where it stands, on top of what a rover could do.
func CrewChoices(site string) []catalog.CrewChoice {
	if p, ok := catalog.CrewPlaces[site]; ok {
		return p.Choices
	}
	if c, ok := catalog.Expeditions.Extra[site]; ok {
		return []catalog.CrewChoice{c}
	}
	return nil
}

// resolveCrew carries out one of the crew's own choices.
func resolveCrew(g *Ground, e *catalog.Expedition, c catalog.CrewChoice) Result {
	r := catalog.Expeditions.Rules
	cost, isCamp := ChoiceCost(e, c), slices.ContainsFunc(catalog.Expeditions.Camp, func(p catalog.CrewPlace) bool { return p.ID == *e.Site })
	if e.Under != nil && e.Under.Air < cost {
		return refuse("That takes %d air.", cost)
	}
	if e.Under == nil && e.Power < cost {
		return refuse("That takes %d power.", cost)
	}
	e.Steps++ // enough to tire them
	rng := luck(g, e)
	out, well := c.Good, rng.Int(1, 100) <= Odds(e, c)
	if !well {
		out = *c.Bad
	}
	loot := rollLoot(rng, out.Loot, g.Planet)
	for i := range loot {
		switch {
		case catalog.Resources[loot[i].id].Group == "ore" && fit(e, catalog.RoleGeologist) != nil:
			loot[i].n = percentOf(loot[i].n, r.GeologistPercent)
		case loot[i].id == catalog.ResourceBiosample && fit(e, catalog.RoleMedic) != nil:
			loot[i].n++
		}
		if e.Under != nil {
			loot[i].n = percentOf(loot[i].n, 100+e.Under.Level*catalog.Expeditions.Cave.FindGrowth)
		}
	}
	e.Log = out.Text + load(e, loot)
	if u := e.Under; u != nil {
		u.Air = min(u.MaxAir, u.Air-cost+out.Power-out.Damage*catalog.Expeditions.Cave.DamageAir)
		under(e).level().set(u.Hex, '.')
	} else {
		e.Power = min(e.MaxPower, e.Power-cost+out.Power)
		e.Hull -= out.Damage
		if !isCamp {
			g.Record.Used = append(g.Record.Used, e.Hex)
			reach(e, catalog.GoalSites, 1)
		}
	}
	e.Site = nil
	if out.Heal {
		healOne(e)
	}
	var res Result
	if !well && c.Danger {
		injure(g, e, rng, &res)
	}
	if g.atCamp(e) && e.Under == nil {
		store(e)
	}
	if e.Under != nil {
		return surfaceIfOutOfAir(g, e, res)
	}
	return checkCrew(g, e, res)
}

func healOne(e *catalog.Expedition) bool {
	for i := range e.Crew {
		if e.Crew[i].Hurt {
			e.Crew[i].Hurt = false
			e.Log += " " + firstName(e.Crew[i]) + " is back on their feet."
			return true
		}
	}
	return false
}

// DeathOdds is how often an injury to somebody kills, in percent.
func DeathOdds(e *catalog.Expedition, m catalog.CrewMember) int {
	r := catalog.Expeditions.Rules
	switch {
	case m.Hurt:
		return r.DeathHurt
	case fit(e, catalog.RoleMedic) != nil || e.Items[catalog.ItemMedkit] > 0:
		return r.DeathSafe
	}
	return r.Death
}

// HurtOdds is how often a dangerous choice that goes wrong hurts somebody, in percent.
func HurtOdds(e *catalog.Expedition) int {
	r := catalog.Expeditions.Rules
	if fit(e, catalog.RoleMedic) != nil {
		return percentOf(r.HurtPercent, r.MedicPercent)
	}
	return r.HurtPercent
}

func injure(g *Ground, e *catalog.Expedition, rng *prng.SeededRng, res *Result) {
	if len(e.Crew) == 0 {
		return
	}
	who, spared, fatal := rng.Int(0, len(e.Crew)-1), rng.Int(1, 100), rng.Int(1, 100)
	if spared > HurtOdds(e) {
		return
	}
	m := e.Crew[who]
	if fatal <= DeathOdds(e, m) {
		e.Crew = slices.Delete(e.Crew, who, who+1)
		res.Dead = append(res.Dead, m)
		res.Severity, res.Message = "danger", m.Name+" died on "+g.Planet.Name+"."
		e.Log += " " + m.Name + " did not make it."
		return
	}
	e.Crew[who].Hurt = true
	e.Log += " " + firstName(m) + " is hurt."
}

// checkCrew ends a trip that cannot go on. What is stored comes home in any case.
func checkCrew(g *Ground, e *catalog.Expedition, res Result) Result {
	rescue := "A rescue ship brings your crew home."
	if e.Ship != 0 {
		rescue = "Their ship picks them up, but not what they carried."
	}
	lost := func(why string) Result {
		res.Ended = "lost"
		if res.Severity == "" {
			res.Severity = "danger"
		}
		res.Message = strings.TrimSpace(res.Message + " " + why)
		return res
	}
	switch {
	case len(e.Crew) == 0:
		return lost("Nobody is left on the ground.")
	case e.Hull <= 0:
		return lost("The rover is wrecked. " + rescue)
	case e.Hex == e.Landing || e.Site != nil || e.Vault != nil || e.Under != nil || slices.Contains(e.Camps, e.Hex):
		return res
	case e.Items[catalog.ItemCamp] > 0 && canCamp(g, e) == "", whyNoLander(g, e) == "":
		return res
	}
	for _, h := range Neighbors(e.Hex, g.Surface.Width, g.Surface.Height, true) {
		if e.Power >= moveCost(g, e, h) {
			return res
		}
	}
	return lost("The rover is out of power. " + rescue)
}

func canCamp(g *Ground, e *catalog.Expedition) string {
	switch {
	case g.atCamp(e):
		return "You already have a camp here."
	case g.terrain(e.Hex).Rough == "W":
		return "A camp needs solid ground."
	}
	return ""
}

// UseItem uses a camp kit, drill, medical kit, flare or scanner.
func UseItem(g *Ground, e *catalog.Expedition, item string) Result {
	r := catalog.Expeditions.Rules
	if len(e.Crew) == 0 || e.Items[item] <= 0 {
		return refuse("You have none left.")
	}
	if e.Vault != nil {
		return refuse("Not inside a vault.")
	}
	if e.Site != nil && item != catalog.ItemMedkit {
		return refuse("Decide what to do here first.")
	}
	if e.Under != nil && (item == catalog.ItemCamp || item == catalog.ItemDrill) {
		return refuse("Not underground.")
	}
	switch item {
	case catalog.ItemCamp:
		if why := canCamp(g, e); why != "" {
			return Result{Err: why}
		}
		e.Camps = append(e.Camps, e.Hex)
		e.Power = min(e.MaxPower, e.Power+r.CampPower+habits(e, func(h catalog.CrewHabit) int { return h.Camp }))
		if fit(e, catalog.RoleEngineer) != nil {
			e.Hull = min(e.MaxHull, e.Hull+1)
		}
		e.Log = "The tent stands."
		if store(e) {
			e.Log += " Your finds are safe here."
		}
		if rng := luck(g, e); rng.Int(1, 100) <= r.CampEventPercent {
			id := pickWeighted(rng, catalog.Expeditions.Camp, func(p catalog.CrewPlace) int { return p.Weight }).ID
			e.Site = &id
		}
	case catalog.ItemDrill:
		d, ok := g.Surface.Deposits[e.Hex]
		switch {
		case !ok:
			return refuse("There is no deposit here to drill.")
		case slices.Contains(e.Dug, e.Hex):
			return refuse("You have drilled this deposit already.")
		case e.Power < r.DrillPower:
			return refuse("That takes %d power.", r.DrillPower)
		}
		e.Power -= r.DrillPower
		e.Dug = append(e.Dug, e.Hex)
		e.Steps++
		n := luck(g, e).Int(r.DrillMin, r.DrillMax)
		if fit(e, catalog.RoleGeologist) != nil {
			n = percentOf(n, r.GeologistPercent)
		}
		e.Log = "The drill goes in." + load(e, []goods{{d.ResourceID, n}})
		reach(e, catalog.GoalOre, 1)
		if g.atCamp(e) {
			store(e)
		}
		return checkCrew(g, e, Result{}) // a drill stays
	case catalog.ItemMedkit:
		if !healOne(e) {
			return refuse("Nobody is hurt.")
		}
	case catalog.ItemFlares:
		if e.Under == nil {
			return refuse("Flares are for underground.")
		}
		under(e).flare()
		e.Log = "Red light, and a lot of running feet."
	case catalog.ItemScanner:
		if e.Under != nil {
			under(e).level().Seen = 1<<roomCount - 1
			e.Log = "The whole level shows on the screen."
			break
		}
		learn(g.Record, Within(e.Hex, r.ScanRadius, g.Surface.Width, g.Surface.Height), knowRough|knowTerrain|knowDeposits|knowSites)
		e.Log = "The scanner draws everything nearby."
	default:
		return refuse("That works by itself.")
	}
	e.Items[item]--
	if e.Under != nil {
		return Result{}
	}
	return checkCrew(g, e, Result{})
}

// whyNoLander tells why the pilot cannot bring the lander to where the crew is, if they cannot.
func whyNoLander(g *Ground, e *catalog.Expedition) string {
	switch {
	case fit(e, catalog.RolePilot) == nil:
		return "You need a Pilot who is not hurt."
	case e.Flown:
		return "The lander has flown once already."
	case e.Under != nil || e.Vault != nil || e.Site != nil:
		return "Decide what to do here first."
	case e.Hex == e.Landing:
		return "The lander is here."
	case g.terrain(e.Hex).Rough != "L":
		return "The lander needs flat, solid ground."
	}
	return ""
}

// MoveLander has the pilot bring the lander to where the crew is, once.
func MoveLander(g *Ground, e *catalog.Expedition) Result {
	if why := whyNoLander(g, e); why != "" {
		return Result{Err: why}
	}
	e.Flown, e.Landing = true, e.Hex
	e.Log = "The lander comes in low, and settles beside you."
	store(e)
	return Result{}
}

// Strand puts a crew whose ship is gone at their last camp, or at the lander.
func Strand(e *catalog.Expedition) {
	e.Under, e.Vault, e.Site = nil, nil, nil
	e.Hex = e.Landing
	if len(e.Camps) > 0 {
		e.Hex = e.Camps[len(e.Camps)-1]
	}
	store(e)
	e.Log = "Your crew waits for you."
}

// Unused is the equipment that comes home.
func Unused(e *catalog.Expedition) map[string]int {
	out := map[string]int{}
	for id, n := range e.Packed {
		if def := catalog.CrewItems[id]; def.Spent {
			n = min(n, e.Items[id]/def.Uses)
		}
		if n > 0 {
			out[id] = n
		}
	}
	return out
}

// crewSites adds the places only a crew can deal with. They have luck of their own, so that a
// rover's sites stay where they are, except under a hall.
func crewSites(p *Profile, s *Surface, epoch int, out map[int]string) {
	r := catalog.Expeditions.Rules
	rng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:crew-sites:%d", p.Seed, epoch)))
	n := s.Width * s.Height
	if slices.Contains(p.Traits, "ruins") { // like a vault, it stays where it is
		if hex := hallHex(p, s); hex >= 0 {
			out[hex] = catalog.WayHall // in place of anything a rover could have found there
		}
	}
	alive := slices.Contains(p.Traits, "native_life") || p.World == "Garden World" || p.World == "Ocean World"
	fits := func(d catalog.CrewPlace, hex int) bool {
		t, region := s.Terrain[hex], s.Regions[s.RegionOf[hex]].Def
		in := func(kind string) bool { return region != nil && region.ID == kind }
		if d.On == "" && catalog.TerrainByChar[t].Rough == "W" || d.On != "" && !strings.Contains(d.On, string(t)) {
			return false
		}
		if d.Near != "" {
			return in(d.Near) || slices.Contains(p.Traits, d.Trait)
		}
		if d.Life && !alive && !in("wilds") {
			return false
		}
		return d.Trait == "" || slices.Contains(p.Traits, d.Trait)
	}
	left := max(r.LeastSites, int(math.Round(float64(n)/(float64(p.HexesPerSite)*r.HexesPerSite))))
	ways := 0 // at least one way down, wherever there is ground to go under
	for tries := 0; left > 0 && tries < 20*n; tries++ {
		hex, way := rng.Int(0, n-1), rng.Int(1, 100) <= r.WayPercent || ways == 0 && tries < 4*n
		if _, taken := out[hex]; taken {
			continue
		}
		var defs []catalog.CrewPlace
		for _, d := range catalog.Expeditions.Sites {
			if d.Weight > 0 && (d.Leads != "") == way && fits(d, hex) {
				defs = append(defs, d)
			}
		}
		if len(defs) == 0 {
			continue
		}
		if way {
			ways++
		}
		out[hex] = pickWeighted(rng, defs, func(d catalog.CrewPlace) int { return d.Weight }).ID
		left--
	}
}

func hallHex(p *Profile, s *Surface) int {
	n := s.Width * s.Height
	start := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:hall", p.Seed))).Int(0, n-1)
	for i := range n {
		hex := (start + i) % n
		if hex != s.VaultHex && catalog.TerrainByChar[s.Terrain[hex]].Buildable {
			return hex
		}
	}
	return -1
}
