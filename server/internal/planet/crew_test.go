package planet

import (
	"flag"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

var tripReport = flag.Bool("trips", false, "print what the scripted explorer brings home")

func someone(id int, role string) catalog.CrewMember {
	return catalog.CrewMember{ID: id, Name: role + " Test", Role: role, Habit: "none", Skill: 1}
}

func crewOf(roles ...string) (out []catalog.CrewMember) {
	for i, r := range roles {
		out = append(out, someone(i+1, r))
	}
	return out
}

func worth(goods map[catalog.ResourceID]int) (cr float64) {
	for id, n := range goods {
		cr += float64(n) * float64(catalog.Resources[id].BasePrice)
	}
	return cr
}

type pathStep struct {
	cost int
	from int
}

// ways is the cheapest way from a hex to every other within reach, over what may be crossed.
func ways(from, width, height, most int, wrap bool, cost func(int) int) map[int]pathStep {
	out, open := map[int]pathStep{from: {0, -1}}, make([][]int, most+1)
	open[0] = []int{from}
	for spent := range open {
		for i := 0; i < len(open[spent]); i++ {
			at := open[spent][i]
			if out[at].cost != spent {
				continue
			}
			for _, h := range Neighbors(at, width, height, wrap) {
				c := cost(h)
				if c < 0 || spent+c > most {
					continue
				}
				if old, seen := out[h]; !seen || spent+c < old.cost {
					out[h] = pathStep{spent + c, at}
					open[spent+c] = append(open[spent+c], h)
				}
			}
		}
	}
	return out
}

func firstStep(w map[int]pathStep, to int) int {
	for w[to].from >= 0 && w[w[to].from].from >= 0 {
		to = w[to].from
	}
	return to
}

type tally struct {
	worth, supplies            float64
	choices, steps, caves      int
	injuries, dead, lost, goal int
}

// explore plays one trip as a sensible player would: near places first, a camp far out, and home in time.
func explore(t *testing.T, g *Ground, crew []catalog.CrewMember, items map[string]int, goal string, trip int, rng *prng.SeededRng) tally {
	var out tally
	landing := -1
	for landing < 0 {
		if h := rng.Int(0, len(g.Record.Known)-1); g.terrain(h).Rough == "L" {
			landing = h
		}
	}
	e, r := StartCrew(g, landing, 1, crew, maps.Clone(items), goal, trip)
	if r.Err != "" {
		t.Fatal(r.Err)
	}
	count := func(r Result) Result {
		out.dead += len(r.Dead)
		return r
	}
	hurt := func() (n int) {
		for _, m := range e.Crew {
			if m.Hurt {
				n++
			}
		}
		return n
	}
	w, h := g.Surface.Width, g.Surface.Height
	var known map[int]pathStep // the ways home, which change only with who can fly
	pilots := false
	home := func() map[int]pathStep {
		if now := fit(e, catalog.RolePilot) != nil; known == nil || now != pilots {
			known, pilots = ways(e.Landing, w, h, 60, true, func(h int) int { return moveCost(g, e, h) }), now
		}
		return known
	}
	far := func(hex int) int {
		if p, ok := home()[hex]; ok {
			return p.cost
		}
		return 1000
	}
	for turn := 0; r.Ended == ""; turn++ {
		if turn > 2000 {
			t.Fatalf("a trip never ends: %+v", e)
		}
		if r.Err != "" {
			t.Fatalf("%s: %+v", r.Err, e)
		}
		if e.Hull < 0 || len(e.Crew) == 0 {
			t.Fatalf("a finished trip goes on: %+v", e)
		}
		if e.Site != nil {
			out.choices++
			pick := -1
			before := hurt()
			if def := catalog.CrewPlaces[*e.Site]; def.Leads != "" || *e.Site == "vault" {
				if def.Leads != "" && e.Power > catalog.Expeditions.Rules.EntryPower {
					pick = 0
					out.caves++
				}
			} else {
				plain, more := catalog.Sites[*e.Site].Choices, CrewChoices(*e.Site)
				have, best := e.Power-far(e.Hex), 0.0
				if e.Under != nil {
					have = e.Under.Air - under(e).wayOut()
				}
				value := func(loot []catalog.LootRange) (cr float64) {
					for _, l := range loot {
						id := catalog.ResourceID(l.Item)
						if l.Item == "primary" {
							id = g.Planet.PrimaryResource
						} else if l.Item == "secondary" {
							id = g.Planet.SecondaryResource
						}
						cr += float64(crewOre(id, (l.Min+l.Max)/2)) * float64(catalog.Resources[id].BasePrice)
					}
					return cr
				}
				for i, c := range plain {
					v, total := 0.0, 0
					for _, o := range c.Outcomes {
						v += float64(o.Weight) * (value(o.Loot) + float64(10*o.Power-120*o.Damage))
						total += o.Weight
					}
					if v = v/float64(total) - float64(10*c.Power); c.Power < have && (pick < 0 || v > best) {
						pick, best = i, v
					}
				}
				for i, c := range more {
					odds := float64(Odds(e, c)) / 100
					v := odds*(value(c.Good.Loot)+float64(10*c.Good.Power)) - float64(10*ChoiceCost(e, c))
					if c.Bad != nil {
						v += (1 - odds) * (value(c.Bad.Loot) + float64(10*c.Bad.Power-120*c.Bad.Damage))
					}
					if c.Danger {
						v -= (1 - odds) * 150
					}
					if ChoiceCost(e, c) < have && (pick < 0 || v > best) {
						pick, best = len(plain)+i, v
					}
				}
			}
			r = count(ResolveSite(g, e, pick, false, false))
			out.injuries += max(0, hurt()-before) + len(r.Dead)
			continue
		}
		if e.Under != nil {
			u, l := under(e), under(e).level()
			v := CaveView(e)
			to := ways(u.Hex, caveWidth, caveHeight, 60, false, func(h int) int {
				if c := v.Tiles[h]; c == '#' || c == '?' || c == 'D' && u.Cells == 0 && fit(e, catalog.RoleEngineer) == nil {
					return -1
				}
				if slices.Contains(v.Creatures, h) {
					return 7
				}
				return tileAir(l.Tiles[h])
			})
			spare, want, near := u.Air-v.WayOut, -1, 1000
			for h, p := range to {
				c := v.Tiles[h]
				good := strings.IndexByte("facXD", c) >= 0 || c == '>' && spare > 24 || c == '.' && caveRoom(h) < 0 && roomsAt(h)&^l.Seen != 0
				if c == '>' {
					p.cost += 8 // the rest of the level first
				}
				if good && h != u.Hex && 2*p.cost+3 < spare && (p.cost < near || p.cost == near && h < want) {
					want, near = h, p.cost
				}
			}
			if want < 0 {
				want = indexByte(l.Tiles, 'E')
				if u.Hex == want { // just came down, with nothing left to do
					want = Neighbors(want, caveWidth, caveHeight, false)[0]
					for _, h := range caveNear(u.Hex) {
						if l.Tiles[h] != '#' && l.Tiles[h] != 'D' {
							want = h
						}
					}
				}
			}
			if want < 0 {
				t.Fatalf("stuck underground: %+v", v)
			}
			next := firstStep(to, want)
			r = count(MoveCrew(g, e, next, false))
			out.steps++
			continue
		}
		cost := func(h int) int { return moveCost(g, e, h) }
		to := ways(e.Hex, w, h, e.Power, true, cost)
		if e.Items[catalog.ItemMedkit] > 0 && hurt() > 0 {
			r = UseItem(g, e, catalog.ItemMedkit)
			continue
		}
		if d, ok := g.Surface.Deposits[e.Hex]; ok && d.Size > 0 && e.Items[catalog.ItemDrill] > 0 && !slices.Contains(e.Dug, e.Hex) && e.Power-far(e.Hex) > 5 {
			r = count(UseItem(g, e, catalog.ItemDrill))
			continue
		}
		if e.Items[catalog.ItemCamp] > 0 && e.MaxPower-e.Power >= 24 && canCamp(g, e) == "" {
			r = count(UseItem(g, e, catalog.ItemCamp))
			continue
		}
		want, near := -1, 1000
		for hex := range to {
			d, ore := g.Surface.Deposits[hex]
			_, site := g.Sites[hex]
			site = site && knows(g.Record, hex, knowSites) && !slices.Contains(g.Record.Used, hex)
			good := site || ore && d.Size > 0 && knows(g.Record, hex, knowDeposits) && e.Items[catalog.ItemDrill] > 0 && !slices.Contains(e.Dug, hex)
			if at := g.Sites[hex]; goal == catalog.GoalUnder && site && catalog.CrewPlaces[at].Leads != "" {
				if p, ok := to[hex]; ok && p.cost+far(hex)+8 <= e.Power {
					want, near = hex, 0
				}
			}
			if p, ok := to[hex]; ok && good && hex != e.Hex && p.cost+far(hex)+4 <= e.Power && (p.cost < near || p.cost == near && hex < want) {
				want, near = hex, p.cost
			}
		}
		if want < 0 { // new ground
			for hex, p := range to {
				if !knows(g.Record, hex, explored) && p.cost+far(hex)+6 <= e.Power && (p.cost < near || p.cost == near && hex < want) {
					want, near = hex, p.cost
				}
			}
		}
		if want < 0 {
			if e.Hex == e.Landing {
				break
			}
			want = e.Landing
		}
		next := want
		if _, ok := to[want]; ok {
			next = firstStep(to, want)
		}
		if _, ok := to[want]; !ok || cost(next) > e.Power { // calls for a rescue
			r.Ended = "lost"
			break
		}
		r = count(Move(g, e, next))
		out.steps++
	}
	if r.Ended == "lost" {
		out.lost = 1
	} else {
		store(e)
	}
	if GoalReached(e) {
		out.goal = 1
		e.Stored[catalog.ResourceData] += GoalData(e)
	}
	out.worth = worth(e.Stored)
	left := Unused(e)
	for id, n := range e.Packed {
		out.supplies += float64((n - left[id]) * int(catalog.CrewItems[id].Credits))
	}
	return out
}

func packFor(goal string, slots int) map[string]int {
	out := map[string]int{}
	for _, id := range catalog.CrewGoals[goal].Pack {
		if d := catalog.CrewItems[id]; d.Slots <= slots && out[id] < d.Most {
			out[id]++
			slots -= d.Slots
		}
	}
	return out
}

func TestExplorersComeHome(t *testing.T) {
	teams := [][]string{
		{"geologist", "engineer", "medic"}, {"geologist", "guard", "medic"}, {"engineer", "guard", "pilot"},
		{"geologist", "engineer", "pilot"}, {"medic", "medic", "guard"}, {"geologist", "geologist", "geologist"},
	}
	type group struct {
		n   int
		sum tally
	}
	sums := map[string]*group{}
	add := func(key string, x tally) {
		if sums[key] == nil {
			sums[key] = &group{}
		}
		s := sums[key]
		s.n++
		s.sum.worth += x.worth
		s.sum.supplies += x.supplies
		s.sum.choices += x.choices
		s.sum.steps += x.steps
		s.sum.caves += x.caves
		s.sum.injuries += x.injuries
		s.sum.dead += x.dead
		s.sum.lost += x.lost
		s.sum.goal += x.goal
	}
	trip := 0
	rng := prng.NewSeededRng(7)
	for i, p := range everyPlanet() {
		if i%12 != 0 && (!*tripReport || i%4 != 0) {
			continue
		}
		for _, goal := range catalog.Expeditions.Goals {
			g := groundOf(p)
			Survey(g, "", 0, 0)
			for r := range g.Profile.Passes { // what a player would have scanned first
				Survey(g, "signals", r, 0)
			}
			if goal.ID == catalog.GoalUnder && !hasWays(g) {
				continue
			}
			trip++
			team := teams[trip%len(teams)]
			x := explore(t, g, crewOf(team...), packFor(goal.ID, catalog.Expeditions.Rules.Slots), goal.ID, trip, rng)
			add("all", x)
			add("zone "+string(p.star.Security), x)
			add("goal "+goal.ID, x)
			add("team "+strings.Join(team, " "), x)
			add("world "+p.profile.World, x)
		}
	}
	all := sums["all"]
	n := float64(all.n)
	if all.sum.caves == 0 || float64(all.sum.lost)/n > 0.1 || float64(all.sum.goal)/n < 0.4 {
		t.Errorf("%d trips: %d caves, %d lost, %d reached their goal", all.n, all.sum.caves, all.sum.lost, all.sum.goal)
	}
	if injuries := float64(all.sum.injuries) / n; injuries < 0.1 || injuries > 1.5 {
		t.Errorf("%.2f injuries a trip", injuries)
	}
	if *tripReport {
		for _, k := range slices.Sorted(maps.Keys(sums)) {
			s := sums[k]
			n := float64(s.n)
			fmt.Printf("%-32s %5d trips: %5.0f cr of finds, %4.0f used up, %4.1f choices, %4.1f steps, %.2f caves, %.2f hurt, %.3f dead, %.2f lost, %.2f goal\n", k, s.n,
				s.sum.worth/n, s.sum.supplies/n, float64(s.sum.choices)/n, float64(s.sum.steps)/n, float64(s.sum.caves)/n, float64(s.sum.injuries)/n, float64(s.sum.dead)/n, float64(s.sum.lost)/n, float64(s.sum.goal)/n)
		}
	}
}

// crewTrip is a crew that has just landed on the first planet with ground to go under.
func crewTrip(t *testing.T, items map[string]int, roles ...string) (*Ground, *catalog.Expedition) {
	t.Helper()
	for _, p := range everyPlanet() {
		g := groundOf(p)
		if !hasWays(g) {
			if p.profile.World != "Gas Dwarf" {
				t.Errorf("nothing to go down into on %s", p.planet.Name)
			}
			continue
		}
		Survey(g, "", 0, 0)
		landing := strings.IndexFunc(g.Surface.Terrain, func(c rune) bool { return catalog.TerrainByChar[byte(c)].Rough == "L" })
		e, r := StartCrew(g, landing, 1, crewOf(roles...), items, catalog.GoalUnder, 1)
		if r.Err != "" {
			t.Fatal(r.Err)
		}
		return g, e
	}
	t.Fatal("no planet")
	return nil, nil
}

func TestThereIsAWayDown(t *testing.T) {
	for i, p := range everyPlanet() {
		if i%7 == 0 && p.profile.World != "Gas Dwarf" && !hasWays(groundOf(p)) {
			t.Errorf("nothing to go down into on %s, %s", p.planet.Name, p.profile.World)
		}
	}
}

// Every level can be left, and has its finds, cells, way down and core within reach.
func TestCavesCanBeFinished(t *testing.T) {
	for _, kind := range catalog.Expeditions.Under {
		for seed := range 400 {
			c := newCave(kind.ID, uint32(seed*7919+1))
			for n, l := range c.Levels {
				start := indexByte(l.Tiles, 'E')
				seen, open, cells := map[int]bool{start: true}, []int{start}, 0
				for pass := 0; pass < 2; pass++ { // the second with the doors open
					for len(open) > 0 {
						at := open[len(open)-1]
						open = open[:len(open)-1]
						for _, h := range caveNear(at) {
							if ch := l.Tiles[h]; seen[h] || ch == '#' || ch == 'D' && pass == 0 {
								continue
							}
							seen[h] = true
							open = append(open, h)
							if l.Tiles[h] == 'c' {
								cells++
							}
						}
					}
					if pass == 0 && cells < strings.Count(l.Tiles, "D") {
						t.Fatalf("%s %d level %d: %d cells for %d doors\n%s", kind.ID, seed, n, cells, strings.Count(l.Tiles, "D"), l.Tiles)
					}
					for h := range seen {
						open = append(open, h)
					}
				}
				for h, ch := range l.Tiles {
					if strings.ContainsRune("f>Xcam", ch) && !seen[h] {
						t.Fatalf("%s %d level %d: %c cannot be reached\n%s", kind.ID, seed, n, ch, l.Tiles)
					}
				}
				if last := n == len(c.Levels)-1; strings.Contains(l.Tiles, ">") == last || strings.Contains(l.Tiles, "X") != (last && len(kind.Core) > 0) {
					t.Fatalf("%s %d level %d: no way on\n%s", kind.ID, seed, n, l.Tiles)
				}
			}
		}
	}
}

func TestInjuriesMatchTheOdds(t *testing.T) {
	r := catalog.Expeditions.Rules
	for _, c := range []struct {
		name  string
		roles []string
		kit   int
		hurt  bool
		harm  int // of injuries for 100 dangerous choices that went wrong
		death int // of deaths for 100 injuries
	}{
		{"nobody to help", []string{"guard", "pilot"}, 0, false, r.HurtPercent, r.Death},
		{"a medic", []string{"medic", "guard"}, 0, false, r.HurtPercent * r.MedicPercent / 100, r.DeathSafe},
		{"a medical kit", []string{"guard", "pilot"}, 1, false, r.HurtPercent, r.DeathSafe},
		{"hurt already", []string{"guard"}, 0, true, r.HurtPercent, r.DeathHurt},
	} {
		g, e := crewTrip(t, map[string]int{"medkit": c.kit}, c.roles...)
		hurt, dead := 0, 0
		const times = 40_000
		for range times {
			e.Crew = crewOf(c.roles...)
			e.Crew[0].Hurt = c.hurt
			log := e.Log
			var res Result
			injure(g, e, luck(g, e), &res)
			dead += len(res.Dead)
			if e.Log != log {
				hurt++
			}
			e.Log = ""
		}
		harm, death := 100*float64(hurt)/times, 100*float64(dead)/float64(hurt)
		if math.Abs(harm-float64(c.harm)) > 1.5 || math.Abs(death-float64(c.death)) > 0.8 {
			t.Errorf("%s: %.1f%% hurt and %.1f%% of them dead, not %d%% and %d%%", c.name, harm, death, c.harm, c.death)
		}
	}
}

// Whatever is not marked as dangerous can hurt nobody, and what the client shows as odds is what happens.
func TestOddsAreHonest(t *testing.T) {
	g, e := crewTrip(t, nil, "geologist", "engineer", "medic")
	for _, p := range catalog.Expeditions.Sites {
		for i, c := range p.Choices {
			well := 0
			const times = 3000
			odds := Odds(e, c)
			for range times {
				e.Crew, e.Power, e.Hull, e.Site, e.Haul, e.Log = crewOf("geologist", "engineer", "medic"), 50, 5, &p.ID, map[catalog.ResourceID]int{}, ""
				g.Record.Used = nil
				resolveCrew(g, e, c)
				if strings.HasPrefix(e.Log, c.Good.Text) {
					well++
				}
				if !c.Danger && (len(e.Crew) < 3 || slices.ContainsFunc(e.Crew, func(m catalog.CrewMember) bool { return m.Hurt })) {
					t.Fatalf("%s, choice %d hurt somebody without a warning", p.ID, i)
				}
			}
			if got := 100 * float64(well) / times; math.Abs(got-float64(odds)) > 4 {
				t.Errorf("%s, choice %d went well %.0f%% of the time, not %d%%", p.ID, i, got, odds)
			}
		}
	}
}

// A crew in a dead end, with a creature in front of them and hardly any air, still gets out.
func TestACrewIsNeverStuckUnderground(t *testing.T) {
	g, e := crewTrip(t, nil, "geologist")
	enterCave(g, e, "cave")
	u := under(e)
	l := u.level()
	l.Tiles = strings.Repeat("#", len(l.Tiles))
	u.Hex = 30
	at := caveNear(30)[0]
	l.set(30, '.')
	l.set(at, '.')
	l.Creatures, u.Air = []catalog.CaveCreature{{Hex: at}}, 2
	if r := MoveCrew(g, e, at, false); r.Err != "" || e.Under != nil {
		t.Errorf("%q, still underground: %v", r.Err, e.Under != nil)
	}
}

// Whatever lies under the lander itself is stored, and tires the crew.
func TestLandingOnAPlaceCounts(t *testing.T) {
	g, e := crewTrip(t, nil, "geologist", "engineer")
	site := "strongroom"
	e.Site = &site
	e.Stored = nil // as a save from before anything was stored
	for i := 0; e.Site != nil && i < 3; i++ {
		ResolveSite(g, e, 0, false, false)
	}
	if e.Steps == 0 || len(e.Stored) == 0 || len(e.Haul) != 0 {
		t.Errorf("%d steps, stored %v, carrying %v", e.Steps, e.Stored, e.Haul)
	}
	hall := catalog.WayHall
	e.Site = &hall
	if ResolveSite(g, e, 0, false, true).Err == "" {
		t.Error("an emptied hall was entered")
	}
}

// With no power left, a Pilot can still bring the lander, as a camp can still be made.
func TestALanderComesForACrewWithoutPower(t *testing.T) {
	for _, role := range []string{"pilot", "guard"} {
		g, e := crewTrip(t, nil, role)
		for _, h := range Neighbors(e.Hex, g.Surface.Width, g.Surface.Height, true) {
			if g.terrain(h).Rough == "L" {
				e.Power = moveCost(g, e, h)
				res := Move(g, e, h)
				if e.Site != nil {
					res = ResolveSite(g, e, -1, false, false)
				}
				if res.Ended == "lost" != (role == "guard") {
					t.Fatalf("with a %s: %+v", role, res)
				}
				break
			}
		}
		if role == "guard" {
			continue
		}
		e.Haul["ferrite"] = 3
		if res := MoveLander(g, e); res.Err != "" || e.Stored["ferrite"] != 3 || e.Hex != e.Landing {
			t.Fatalf("%+v, %+v", res, e)
		}
	}
}
