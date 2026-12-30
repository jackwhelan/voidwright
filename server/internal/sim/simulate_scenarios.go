package sim

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// SimPlan is one question about the planned economy.
type SimPlan struct {
	Name, About   string
	Players, Days int
	// Aims has a letter for each pilot, repeated: s builds big ships, e expands, b does both and n neither.
	Aims string
	// Governors run colonies from the third on: t, s or c for each pilot, repeated. Empty is all stewards.
	Governors string
	// Gaps are the days from one session to the next, one digit for each pilot, repeated. Empty is every day.
	Gaps        string
	Quality     float64 // of every colony: 1 is ordinary, 1.55 the best there can be
	HomeParts   float64 // share of maintenance parts made at home
	Extras      bool    // public works, monuments and showing off
	MaxColonies int     // where pilots stop by choice
	Auger       bool    // the first big ship is the mining frigate, and fetches ore for the others
	ShipOre     float64 // share of the planned goods in hulls from the cruiser up, 0 for all of them
	RisingPrice bool    // each monument costs 1.5 times the last, as first planned
	Allowance   int     // fixed percentage, 0 for automatic
}

type simAim struct {
	letter        string
	ships, expand bool
	governor      byte
}

func (p *SimPlan) aim(i int) simAim {
	a, g := p.Aims[i%len(p.Aims)], byte(steward)
	if p.Governors != "" {
		g = p.Governors[i%len(p.Governors)]
	}
	return simAim{letter: string(a), ships: a == 's' || a == 'b', expand: a == 'e' || a == 'b', governor: g}
}

func (p *SimPlan) quality() float64 { return max(p.Quality, 1) }

// gap is how many days pass between this player's sessions.
func (o SimulateOptions) gap(i int) int {
	if o.Plan == nil || o.Plan.Gaps == "" {
		return 1
	}
	return int(o.Plan.Gaps[(i+o.Run)%len(o.Plan.Gaps)] - '0')
}

// SimPlans are the questions docs/plans/ledger.md asks.
var SimPlans = []SimPlan{
	{Name: "captain", About: "1 pilot builds up to the flagship, automatic limit", Players: 1, Days: 150, Aims: "s", HomeParts: 0.5},
	{Name: "captain-auger", About: "the same with the mining frigate", Players: 1, Days: 150, Aims: "s", HomeParts: 0.5, Auger: true},
	{Name: "captain-half", About: "the fighting frigate, with half the goods in cruisers and larger", Players: 1, Days: 150, Aims: "s", HomeParts: 0.5, ShipOre: 0.5},
	{Name: "captain-auger-lighter", About: "the mining frigate, with three quarters of the goods", Players: 1, Days: 150, Aims: "s", HomeParts: 0.5, Auger: true, ShipOre: 0.75},
	{Name: "captain-solo", About: "the same at the normal limit, as in solo", Players: 1, Days: 150, Aims: "s", HomeParts: 0.5, Allowance: 100},
	{Name: "captain-low", About: "the same at the lowest limit", Players: 1, Days: 150, Aims: "s", HomeParts: 0.5, Allowance: 50},
	{Name: "captain-empire", About: "1 pilot builds big ships and colonies", Players: 1, Days: 150, Aims: "b", HomeParts: 0.5},
	{Name: "expand", About: "5 pilots, all expanding", Players: 5, Days: 90, Aims: "e", HomeParts: 0.5},
	{Name: "expand-20", About: "20 pilots, all expanding", Players: 20, Days: 90, Aims: "e", HomeParts: 0.5},
	{Name: "ships", About: "5 pilots, all building big ships", Players: 5, Days: 90, Aims: "s", HomeParts: 0.5},
	{Name: "both", About: "5 pilots, all doing both", Players: 5, Days: 90, Aims: "b", HomeParts: 0.5},
	{Name: "mixed", About: "5 pilots: 1 ships, 1 colonies, 2 both, 1 neither", Players: 5, Days: 90, Aims: "sebbn", HomeParts: 0.5},
	{Name: "mixed-extras", About: "the same with public works, monuments and showing off", Players: 5, Days: 90, Aims: "sebbn", HomeParts: 0.5, Extras: true},
	{Name: "stop", About: "5 pilots, 2 of them doing neither", Players: 5, Days: 90, Aims: "eeenn", HomeParts: 0.5},
	{Name: "stop-extras", About: "the same with the extras", Players: 5, Days: 90, Aims: "eeenn", HomeParts: 0.5, Extras: true},
	{Name: "stop-rising", About: "the same, with monuments that get 1.5 times dearer each time", Players: 5, Days: 90, Aims: "eeenn", HomeParts: 0.5, Extras: true, RisingPrice: true},
	{Name: "eight", About: "5 attentive pilots with the best cities, stopping at 8", Players: 5, Days: 90, Aims: "e", Governors: "t", Quality: 1.55, HomeParts: 0.5, MaxColonies: 8},
	{Name: "eight-extras", About: "the same with the extras", Players: 5, Days: 90, Aims: "e", Governors: "t", Quality: 1.55, HomeParts: 0.5, MaxColonies: 8, Extras: true},
	{Name: "parts-bought", About: "5 expanding pilots who buy every part at Cradle", Players: 5, Days: 90, Aims: "e"},
	{Name: "parts-made", About: "5 expanding pilots who make every part", Players: 5, Days: 90, Aims: "e", HomeParts: 1},
	{Name: "away", About: "5 expanding pilots who play every 1, 1, 3, 3 and 7 days", Players: 5, Days: 90, Aims: "e", Gaps: "11337", HomeParts: 0.5},
	{Name: "away-tycoons", About: "the same, all with the demanding governor", Players: 5, Days: 90, Aims: "e", Governors: "t", Gaps: "11337", HomeParts: 0.5},
}

// SimPilot is what became of one pilot.
type SimPilot struct {
	Aim, Kind              string
	Hours                  float64
	Daily                  []int64
	Reached                map[string]float64
	Spent                  map[string]float64 // hours by what they did
	Colonies, Cities, Lost int
}

// average is the mean of what a pilot held at the start of each of the last days.
func (p SimPilot) average(days int) (sum float64) {
	last := p.Daily[max(0, len(p.Daily)-days):]
	for _, c := range last {
		sum += float64(c)
	}
	return sum / float64(max(1, len(last)))
}

// MonthlyGrowth is the growth in credits a week, from the average of one 28-day period to the next.
func (r *SimulateResult) MonthlyGrowth() (float64, bool) {
	n := len(r.Days)
	if n < 56 {
		return 0, false
	}
	mean := func(days []SimDay) (sum float64) {
		for _, d := range days {
			sum += float64(d.Supply)
		}
		return sum / float64(len(days))
	}
	return math.Pow(mean(r.Days[n-28:])/math.Max(1, mean(r.Days[n-56:n-28])), 0.25) - 1, true
}

// SimulatePlans plays the named scenarios several times each and prints a summary. "all" is every scenario.
// It changes the rules of this process while it runs, so it must never run inside a game server.
func SimulatePlans(names []string, runs int, seed uint32, out io.Writer) error {
	var plans []SimPlan
	for _, p := range SimPlans {
		if slices.Contains(names, p.Name) || slices.Contains(names, "all") {
			plans = append(plans, p)
		}
	}
	if len(plans) < len(names) || runs < 1 || runs > 20 {
		return errors.New("name scenarios from this list, or all, and 1 to 20 runs:\n" + planList())
	}
	defer usePlannedRules()()
	results, errs := make([][]*SimulateResult, len(plans)), make([][]error, len(plans))
	var wg sync.WaitGroup
	free := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range plans {
		results[i], errs[i] = make([]*SimulateResult, runs), make([]error, runs)
		for run := range runs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				free <- struct{}{}
				defer func() { <-free }()
				p := &plans[i]
				results[i][run], errs[i][run] = Simulate(SimulateOptions{Players: p.Players, Days: p.Days, Seed: seed, FleetSize: 6, Run: run, Plan: p})
			}()
		}
	}
	wg.Wait()
	for i, p := range plans {
		if err := errors.Join(errs[i]...); err != nil {
			return err
		}
		printPlan(out, p, results[i])
	}
	return nil
}

func planList() string {
	var sb strings.Builder
	table(&sb, func(p func(cells ...string)) {
		for _, plan := range SimPlans {
			p("  "+plan.Name, plan.About)
		}
	})
	return sb.String()
}

// spread is the middle of several runs, with the lowest and highest.
func spread(list []float64, show func(float64) string) string {
	slices.Sort(list)
	switch n := len(list); n {
	case 0:
		return "never"
	case 1:
		return show(list[0])
	default:
		return fmt.Sprintf("%s (%s to %s)", show((list[n/2]+list[(n-1)/2])/2), show(list[0]), show(list[n-1]))
	}
}

func printPlan(out io.Writer, plan SimPlan, runs []*SimulateResult) {
	fmt.Fprintf(out, "\n== %s: %s, %d days, %d runs\n", plan.Name, plan.About, plan.Days, len(runs))
	each := func(f func(r *SimulateResult) float64) (list []float64) {
		for _, r := range runs {
			list = append(list, f(r))
		}
		return list
	}
	credits := func(v float64) string { return commas(int64(math.Round(v))) }
	exact := func(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }
	hours := func(v float64) string { return fmt.Sprintf("%.0f h", v) }
	last := func(r *SimulateResult) []DayTotal { return r.Report.Days[max(0, len(r.Report.Days)-28):] }
	perDay := func(r *SimulateResult) float64 { return float64(len(last(r)) * r.Options.Players) }
	table(out, func(p func(cells ...string)) {
		if plan.Days >= 56 {
			p("Growth a week, over 28 days (target under 5%)", spread(each(func(r *SimulateResult) float64 { g, _ := r.MonthlyGrowth(); return g }), exact))
		}
		p("Credits destroyed vs created, last 28 days", spread(each(func(r *SimulateResult) float64 {
			var in, gone int64
			for _, d := range last(r) {
				in, gone = in+d.Created, gone+d.Destroyed
			}
			return share(gone, in)
		}), percent))
		p("Created for each pilot a day, last 28 days", spread(each(func(r *SimulateResult) (v float64) {
			for _, d := range last(r) {
				v += float64(d.Created)
			}
			return v / perDay(r)
		}), credits))
		p("Exchange limit, average", spread(each(func(r *SimulateResult) (v float64) {
			for _, d := range r.Days {
				v += float64(d.Allowance) / 100
			}
			return v / float64(len(r.Days))
		}), percent))
		aims := map[string][]SimPilot{}
		milestones := map[string][]float64{}
		pilots := 0
		for _, r := range runs {
			for _, b := range r.Pilots {
				pilots++
				aims[b.Aim] = append(aims[b.Aim], b)
				for name, h := range b.Reached {
					milestones[name] = append(milestones[name], h)
				}
			}
		}
		names := map[string]string{"s": "ships", "e": "colonies", "b": "both", "n": "neither"}
		for _, aim := range slices.Sorted(maps.Keys(aims)) {
			var held, colonies, cities []float64
			lost, rich := 0, 0
			for _, b := range aims[aim] {
				held, colonies, cities = append(held, b.average(28)), append(colonies, float64(b.Colonies)), append(cities, float64(b.Cities))
				lost += b.Lost
				if b.average(28) > 500000 {
					rich++
				}
			}
			p("Held by those after "+names[aim]+", last 28 days", spread(held, credits), fmt.Sprintf("%d of %d over 500,000", rich, len(held)))
			if aim == "e" || aim == "b" {
				p("  their colonies, and cities among them", spread(colonies, credits), spread(cities, credits), fmt.Sprintf("%d lost", lost))
			}
		}
		for _, name := range []string{"Meridian", "Drive III", "Frigate", "Wards", "Cruiser", "Capital ship", "Flagship", "First Town", "First City"} {
			if list := milestones[name]; len(list) > 0 {
				p(name+" after", spread(list, hours), fmt.Sprintf("%d of %d pilots", len(list), pilots))
			}
		}
		spent, hours := map[string]float64{}, 0.0
		for _, r := range runs {
			for _, b := range r.Pilots {
				for what, h := range b.Spent {
					spent[what], hours = spent[what]+h, hours+h
				}
			}
		}
		title := "Playing time"
		for _, what := range slices.SortedFunc(maps.Keys(spent), func(a, b string) int { return cmp.Compare(spent[b], spent[a]) }) {
			p(title, percent(spent[what]/hours)+" "+what)
			title = ""
		}
		flows := map[string]float64{}
		for _, r := range runs {
			for _, t := range r.Report.Created {
				flows[t.Reason] += float64(t.Credits) / float64(plan.Days*plan.Players*len(runs))
			}
			for _, t := range r.Report.Destroyed {
				flows[t.Reason] -= float64(t.Credits) / float64(plan.Days*plan.Players*len(runs))
			}
			if r.Unexplained != 0 {
				p("WARNING: credits without a ledger entry", commas(r.Unexplained))
			}
		}
		var parts []string
		for _, reason := range slices.SortedFunc(maps.Keys(flows), func(a, b string) int { return cmp.Compare(math.Abs(flows[b]), math.Abs(flows[a])) }) {
			if math.Abs(flows[reason]) >= 50 {
				parts = append(parts, fmt.Sprintf("%s %+.0f", strings.ToLower(reasonName(reason)), flows[reason]))
			}
		}
		for i := 0; i < len(parts); i += 5 {
			p([]string{"Credits for each pilot a day", ""}[min(i, 1)], strings.Join(parts[i:min(i+5, len(parts))], ", "))
		}
	})
}

// GovernorDay is what one full, ordinary city leaves on average, for an owner who plays every so many days.
type GovernorDay struct {
	Governor     string
	Gap          int
	Credits, Ore float64 // for each 10 hours it ran, at the normal limit and with bought parts
	Lost         bool
}

// CompareGovernors runs one city under each governor for 180 days, for owners who play 2 hours every so many days.
func CompareGovernors(gaps ...int) (out []GovernorDay) {
	for _, g := range []struct {
		name string
		kind governor
	}{{"none, your own hand", noGovernor}, {"Tycoon", tycoon}, {"Steward", steward}, {"Caretaker", caretaker}} {
		for _, gap := range gaps {
			c := newColony(g.kind, 0, 0, 1)
			c.stage, c.people = stageCity, stageHomes[stageCity]
			row, ran := GovernorDay{Governor: g.name, Gap: gap}, 0.0
			for hour := range 180 * 24 {
				day := float64(hour) / 24
				since := hour % (gap * 24)
				if since == 0 {
					c.visit(day, float64(gap))
				}
				running := since < 10 // 2 hours of play and 8 after
				h := c.run(day, 1, running, true, 1)
				if running {
					ran++
				}
				row.Credits += h.wages - h.upkeep - h.supplies*planSupplyFee - h.parts*planPartPrice
				for t, price := range []float64{13, 57, 184} { // the ledger's ordinary mix
					row.Ore += h.ore[t] * price
				}
				row.Lost = row.Lost || c.condition == 0
			}
			row.Credits, row.Ore = row.Credits/ran*10, row.Ore/ran*10
			out = append(out, row)
		}
	}
	return out
}

// PrintGovernors prints that comparison.
func PrintGovernors(out io.Writer) {
	fmt.Fprintln(out, "\n== governors: one ordinary city for 180 days, for each 10 hours it runs")
	table(out, func(p func(cells ...string)) {
		p("Governor", "Owner plays every", "Credits left", "Ore value")
		for _, r := range CompareGovernors(1, 3, 7, 30) {
			state := ""
			if r.Lost {
				state = "lost"
			}
			p(r.Governor, fmt.Sprintf("%d days", r.Gap), commas(int64(r.Credits)), commas(int64(r.Ore)), state)
		}
	})
}
