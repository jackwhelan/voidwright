package sim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// empire is a pilot with so many Towns near Cradle, without governors, and credits.
func empire(t *testing.T, towns int) (*World, *PlayerSession) {
	t.Helper()
	w, ps := holder(t, 0, 0)
	ps.NextOutpostID = 1
	ps.UnlockedResearch = []catalog.ResearchID{"colony_specialisation"}
	for len(ps.Outposts) < towns {
		if _, err := w.empireForTestLocked(ps); err != nil {
			t.Fatal(err)
		}
	}
	for len(ps.Outposts) > towns {
		w.removeOutpostForTest(ps)
	}
	ps.Player.Credits = 1e6
	w.orderColoniesLocked(ps)
	return w, ps
}

func (w *World) removeOutpostForTest(ps *PlayerSession) {
	last := ps.Outposts[len(ps.Outposts)-1]
	ps.Outposts = ps.Outposts[:len(ps.Outposts)-1]
	w.settleLocked(last.PlanetID, ps)
}

func appointCmd(at int, kind, more string) string {
	return fmt.Sprintf(`{"type":"APPOINT_GOVERNOR","outpostId":"outpost-%d","governor":%q%s}`, at, kind, more)
}

func joinCmd(at, home int) string {
	return fmt.Sprintf(`{"type":"JOIN_GOVERNOR","outpostId":"outpost-%d","home":"outpost-%d"}`, at, home)
}

func council(op *catalog.OutpostState, pick func(c catalog.CouncilChoice) bool) string {
	var choices []string
	for _, id := range op.Governor.Agenda {
		choices = append(choices, fmt.Sprint(max(0, slices.IndexFunc(catalog.Councils[id].Choices, pick))))
	}
	return fmt.Sprintf(`{"type":"HOLD_COUNCIL","outpostId":%q,"choices":[%s]}`, op.ID, strings.Join(choices, ","))
}

func free(c catalog.CouncilChoice) bool { return c.Credits == 0 && c.Ore == 0 }

func TestOneGovernorForSeveralColonies(t *testing.T) {
	w, ps := empire(t, 7)
	at := func(n int) *catalog.OutpostState { return ps.outpost(fmt.Sprintf("outpost-%d", n)) }
	days := func(n float64) {
		for ; n > 1e-9; n -= 0.25 {
			w.stepGovernorsLocked(ps, 0.25*testDay)
		}
	}
	refuse(t, w, "p", joinCmd(2, 1)) // nobody runs the first yet
	do(t, w, "p", appointCmd(1, "tycoon", ""))
	refuse(t, w, "p", joinCmd(2, 1)) // a Tycoon runs one
	days(7)
	do(t, w, "p", council(at(1), free))
	do(t, w, "p", appointCmd(1, "steward", ""))
	for n := 2; n <= 5; n++ {
		credits := ps.Player.Credits
		do(t, w, "p", joinCmd(n, 1))
		if g := at(n).Governor; ps.Player.Credits != credits || g.Home != "outpost-1" || g.Name != at(1).Governor.Name || at(n).Margin != at(1).Margin {
			t.Fatalf("colony %d has %+v", n, g)
		}
	}
	refuse(t, w, "p", joinCmd(6, 1)) // five at most
	refuse(t, w, "p", joinCmd(2, 1)) // is there already
	refuse(t, w, "p", joinCmd(1, 1))
	refuse(t, w, "p", joinCmd(6, 2)) // not where they live

	// One council for all of them, paid for each.
	days(6)
	if len(at(1).Governor.Agenda) != 2 || len(at(3).Governor.Agenda) != 0 || at(3).Governor.Since != at(1).Governor.Since {
		t.Fatalf("%+v and %+v", at(1).Governor, at(3).Governor)
	}
	paid := func(c catalog.CouncilChoice) bool { return c.Credits > 0 && c.Ore == 0 }
	at(1).Governor.Agenda = []string{at(1).Governor.Agenda[0], "anniversary"}
	each, _, _ := planet.CouncilCost(at(1).Governor, choicesOf(at(1), paid))
	credits := ps.Player.Credits
	do(t, w, "p", strings.Replace(council(at(1), paid), "outpost-1", "outpost-4", 1)) // from any of them
	if got := credits - ps.Player.Credits; each == 0 || got != 5*each {
		t.Errorf("paid %d for a council of %d each", got, each)
	}
	for n := 1; n <= 5; n++ {
		if g := at(n).Governor; g.Since != 0 || g.Trust != at(1).Governor.Trust || len(at(1).Governor.Agenda) != 0 {
			t.Errorf("colony %d after the council: %+v", n, g)
		}
	}

	// A council that is late can't be escaped.
	days(catalog.GovernorTypes["steward"].EveryDays + 1)
	refuse(t, w, "p", joinCmd(6, 1))
	do(t, w, "p", appointCmd(6, "steward", ""))
	refuse(t, w, "p", joinCmd(2, 6))
	refuse(t, w, "p", appointCmd(2, "steward", ""))
	do(t, w, "p", council(at(1), free))
	do(t, w, "p", joinCmd(2, 6))
	do(t, w, "p", appointCmd(3, "steward", "")) // one of their own, of the same kind
	if at(3).Governor.Home != "" || len(ps.alsoRuns(at(1))) != 2 || len(ps.alsoRuns(at(6))) != 1 {
		t.Errorf("%d and %d colonies, %+v", len(ps.alsoRuns(at(1))), len(ps.alsoRuns(at(6))), at(3).Governor)
	}

	// Two that run others become one: whoever had the home moves out first.
	do(t, w, "p", joinCmd(1, 6))
	if g := at(4).Governor; g.Home != "" || at(5).Governor.Home != "outpost-4" {
		t.Errorf("those left behind have %+v and %+v", g, at(5).Governor)
	}

	// The whole team changes at once, for a fee each.
	days(8)
	credits = ps.Player.Credits
	do(t, w, "p", appointCmd(2, "caretaker", `,"all":true`))
	if at(2).Governor.Home != "" || at(1).Governor.Home != "outpost-2" || at(6).Governor.Home != "outpost-2" || at(6).Governor.Type != "caretaker" || ps.Player.Credits != credits {
		t.Errorf("%+v, %+v, %+v", at(1).Governor, at(2).Governor, at(6).Governor)
	}
	refuse(t, w, "p", appointCmd(2, "tycoon", `,"all":true`))
	days(8)
	refuse(t, w, "p", appointCmd(2, "tycoon", `,"all":true`)) // runs only one
	do(t, w, "p", appointCmd(2, "steward", `,"all":true`))
	if got := credits - ps.Player.Credits; got != 3*catalog.GovernorTypes["steward"].Credits {
		t.Errorf("paid %d for three", got)
	}

	// Who loses their home moves to another of their colonies, and takes their questions along.
	days(4.5)
	asked := slices.Clone(at(2).Governor.Agenda)
	i := slices.IndexFunc(ps.Outposts, func(o catalog.OutpostState) bool { return o.ID == "outpost-2" })
	w.releaseColonyLocked(ps, i, ps.ID)
	homes := 0
	for _, n := range []int{1, 6} {
		if at(n).Governor.Home == "" {
			homes++
			if !slices.Equal(at(n).Governor.Agenda, asked) || len(asked) == 0 {
				t.Errorf("asks %v, asked %v", at(n).Governor.Agenda, asked)
			}
		}
	}
	if homes != 1 {
		t.Errorf("%d homes", homes)
	}
}

func choicesOf(op *catalog.OutpostState, pick func(c catalog.CouncilChoice) bool) (out []int) {
	for _, id := range op.Governor.Agenda {
		out = append(out, max(0, slices.IndexFunc(catalog.Councils[id].Choices, pick)))
	}
	return out
}

func TestGovernorsAreTooFarForSome(t *testing.T) {
	w, ps := empire(t, 3)
	do(t, w, "p", appointCmd(1, "steward", ""))
	star := w.stars[ps.Outposts[1].SystemID]
	star.X += 200
	w.stars[star.ID] = star
	if err := w.Dispatch("p", []byte(joinCmd(2, 1))); err == nil || !strings.Contains(err.Message, "LY") {
		t.Error(err)
	}
}

// Governors who are left alone hold all their colonies for as long as one.
func TestAwayWithASharedCaretaker(t *testing.T) {
	w, ps := empire(t, 3)
	do(t, w, "p", appointCmd(1, "caretaker", ""))
	do(t, w, "p", joinCmd(2, 1))
	do(t, w, "p", joinCmd(3, 1))
	ps.UnlockedResearch = append(ps.UnlockedResearch, "caretaker_systems")
	ps.Online = false
	for range 58 * 24 {
		ps.OfflineSec += 3600
		w.stepGovernorsLocked(ps, 3600)
	}
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; !planet.Led(op, 58) || planet.Asleep(op) {
			t.Errorf("%s has no leader after 58 days: %+v", op.PlanetName, op.Governor)
		}
	}
	for range 3 * 24 {
		ps.OfflineSec += 3600
		w.stepGovernorsLocked(ps, 3600)
	}
	if !planet.Asleep(&ps.Outposts[2]) {
		t.Error("a Caretaker never minds")
	}
}

func TestSpecialities(t *testing.T) {
	w, ps := empire(t, 3)
	set := func(at int, to string) string {
		return fmt.Sprintf(`{"type":"SET_SPECIALITY","outpostId":"outpost-%d","speciality":%q}`, at, to)
	}
	op := &ps.Outposts[0]
	p := w.planetLocked(op.PlanetID).profile
	op.Works.Food = 10
	food, dug, wages := planet.Grows(op), planet.OutputBonus(op, p), planet.Wages(op, p)
	refuse(t, w, "p", set(1, "war"))
	op.Stage = 1
	refuse(t, w, "p", set(1, "mining"))
	op.Stage = 2
	credits := ps.Player.Credits
	do(t, w, "p", set(1, "farming"))
	if ps.Player.Credits != credits || math.Abs(planet.Grows(op)/food-1.25) > 1e-9 || math.Abs(planet.OutputBonus(op, p)/dug-0.9) > 1e-9 || planet.Wages(op, p) >= wages {
		t.Errorf("food %.1f from %.1f, mines %.2f from %.2f", planet.Grows(op), food, planet.OutputBonus(op, p), dug)
	}
	refuse(t, w, "p", set(1, "farming"))
	do(t, w, "p", set(1, "mining"))
	if credits-ps.Player.Credits != 5000 || op.Speciality != "farming" {
		t.Errorf("paid %d, is %s", credits-ps.Player.Credits, op.Speciality)
	}
	refuse(t, w, "p", set(1, "trade"))
	w.stepGovernorsLocked(ps, 0.9*testDay)
	if op.Speciality != "farming" {
		t.Error("changed too early")
	}
	w.stepGovernorsLocked(ps, 0.2*testDay)
	if op.Speciality != "mining" || op.NextSpeciality != "" {
		t.Errorf("is %s, then %s", op.Speciality, op.NextSpeciality)
	}

	// With everything that helps, the mines still give no more than the limit.
	op.Region, op.Morale, op.BoostPercent, op.BoostSec = "rich", 100, 200, 1e6
	if got := planet.OutputBonus(op, p); got != 1+catalog.Town.MostBonus/100 {
		t.Errorf("mines give %.2f times as much", got)
	}

	// Colonies for different things cheer each other up, if the same governor runs them.
	do(t, w, "p", set(2, "farming"))
	do(t, w, "p", set(3, "trade"))
	alone := planet.RestingMorale(&ps.Outposts[1])
	do(t, w, "p", appointCmd(1, "steward", ""))
	for i, want := range []float64{0, 4, 6} {
		if i > 0 {
			do(t, w, "p", joinCmd(i+1, 1))
		}
		if ps.Outposts[i].Variety != want || ps.Outposts[0].Variety != want {
			t.Errorf("with %d colonies, morale gains %.0f and %.0f", i+1, ps.Outposts[i].Variety, ps.Outposts[0].Variety)
		}
	}
	if got := planet.RestingMorale(&ps.Outposts[1]) - alone; got != 6 {
		t.Errorf("rests %.1f higher", got)
	}
	w.stepGovernorsLocked(ps, 5*testDay)
	do(t, w, "p", council(&ps.Outposts[0], free))
	w.stepGovernorsLocked(ps, 3*testDay)
	do(t, w, "p", appointCmd(3, "steward", "")) // leaves the others
	if ps.Outposts[0].Variety != 4 || ps.Outposts[2].Variety != 0 {
		t.Errorf("%.0f and %.0f after one left", ps.Outposts[0].Variety, ps.Outposts[2].Variety)
	}
}

func TestRegionsChangeColonies(t *testing.T) {
	w, ps := empire(t, 1)
	op := &ps.Outposts[0]
	p := w.planetLocked(op.PlanetID).profile
	in := func(trait catalog.RegionTrait) {
		star := w.stars[op.SystemID]
		star.Trait = trait
		w.stars[op.SystemID] = star
		w.orderColoniesLocked(ps)
		if op.Region != trait {
			t.Fatalf("in %q, not %q", op.Region, trait)
		}
	}
	in("")
	power, mines, morale := op.Works.PowerMade, planet.OutputBonus(op, p), planet.RestingMorale(op)
	hub := catalog.At(catalog.BuildingsByID[catalog.BuildingHub].Power, 1)
	in("stormy")
	if power <= hub || op.Works.PowerMade <= power || op.Works.PowerMade > hub+(power-hub)*3/2 {
		t.Errorf("power %d from %d", op.Works.PowerMade, power)
	}
	in("rich")
	if got := planet.OutputBonus(op, p) - mines; op.Works.PowerMade != power || math.Abs(got-0.15) > 1e-9 {
		t.Errorf("mines give %.2f more, power %d", got, op.Works.PowerMade)
	}
	in("calm")
	if got := planet.RestingMorale(op) - morale; got != 5 {
		t.Errorf("morale rests %.0f higher", got)
	}
	in("hive")
	h := holding{op: op, sysID: op.SystemID}
	if got, plain := w.raidHazard(&h), w.raidHazard(&holding{sysID: op.SystemID}); got != min(plain+1, 5) {
		t.Errorf("raids of level %d on the colony, %d on others", got, plain)
	}
	op.Storage, op.DefenseLevel, op.StorageCapacity = map[catalog.ResourceID]int{}, 3, 1e6
	w.stepTownLocked(ps, op, p, 3*3600, 1)
	if op.Storage[catalog.ResourceDataCombat] != 3 {
		t.Errorf("%v from the drones", op.Storage)
	}
	in("ruins")
	op.Storage, op.DataAccum, op.MineAccum, op.Works.Data, op.Works.Jobs = map[catalog.ResourceID]int{}, 0, nil, 20, 1
	w.stepTownLocked(ps, op, p, 20*3600, 1)
	if all, old := op.Storage[catalog.ResourceData], op.Storage[catalog.ResourceDataPrecursor]; old == 0 || math.Abs(float64(old)/float64(all+old)-0.1) > 0.02 {
		t.Errorf("%d data and %d from the ruins", all, old)
	}
}

// Every plan fills every stage, one step at a time, within its budget and by the rules for players.
func TestBuildingPlans(t *testing.T) {
	for _, plan := range catalog.Colonies.Building.Plans {
		t.Run(plan.ID, func(t *testing.T) {
			w, ps, op, s := town(t)
			op.Plan = nil
			order := func(budget int) string {
				return fmt.Sprintf(`{"type":"SET_PLAN","outpostId":"outpost-1","plan":%q,"budget":%d}`, plan.ID, budget)
			}
			op.Governor = nil
			refuse(t, w, "p", order(1000)) // needs somebody who builds
			op.Governor = &catalog.Governor{Type: "steward", Name: "A"}
			refuse(t, w, "p", order(1234))
			do(t, w, "p", order(0))
			w.stepPlansLocked(ps, testDay)
			if len(op.Buildings) != 0 || op.Plan.Saved != 0 {
				t.Fatalf("built %v without a budget", op.Buildings)
			}
			do(t, w, "p", order(5000))
			allowed, spent, last := 5000.0, 0.0, ps.Player.Credits
			for stage := range catalog.Town.Stages {
				op.Stage = stage
				op.Population = catalog.Town.Stages[stage].People
				planet.Rebuild(op, s)
				done := false
				for range 24 * 400 {
					op.Neglect = 0
					stock(ps)
					w.stepPlansLocked(ps, 3600)
					allowed += 5000.0 / 24
					spent += float64(last - ps.Player.Credits)
					ps.Player.Credits = 1e6
					last = ps.Player.Credits
					if spent > allowed+1 {
						t.Fatalf("spent %.0f of %.0f", spent, allowed)
					}
					if why := planet.TryTown(op, s); why != "" {
						t.Fatal(why)
					}
					if done = op.Plan.State == catalog.PlanDone || op.Plan.State == catalog.PlanNoRoom; done {
						break
					}
				}
				count := map[string]int{}
				for _, b := range op.Buildings {
					count[b.Kind]++
				}
				t.Logf("%s: %d of %d places, homes %d for %.0f, jobs %d, power %d of %d, %v, %s %s",
					catalog.Town.Stages[stage].Name, len(op.Buildings), catalog.Town.Stages[stage].Places, op.Works.Homes, catalog.Town.Stages[stage].People,
					op.Works.Jobs, op.Works.PowerUsed, op.Works.PowerMade, count, op.Plan.State, op.Plan.Kind)
				if !done {
					t.Errorf("not done with stage %d: %+v", stage, op.Plan)
				}
				if float64(op.Works.Homes) < catalog.Town.Stages[stage].People {
					t.Errorf("homes for %d of %.0f people", op.Works.Homes, catalog.Town.Stages[stage].People)
				}
			}
		})
	}
}

// A plan says what it waits for.
func TestPlansWait(t *testing.T) {
	w, ps, op, _ := town(t)
	op.Governor = &catalog.Governor{Type: "steward", Name: "A"}
	set := func(budget int) {
		t.Helper()
		do(t, w, "p", fmt.Sprintf(`{"type":"SET_PLAN","outpostId":"outpost-1","plan":"mining","budget":%d}`, budget))
	}
	state := func() catalog.PlanState {
		op.PlanWaitSec = 0
		w.stepPlansLocked(ps, 1)
		return op.Plan.State
	}
	set(1000)
	op.Delivery = &catalog.DeliveryPlan{}
	ps.Warehouses = map[string]map[catalog.ResourceID]int{}
	op.Storage = map[catalog.ResourceID]int{}
	if got := state(); got != catalog.PlanGoods || len(op.Plan.Lacks) == 0 {
		t.Errorf("%s without goods: %+v", got, op.Plan)
	}
	// The colony's own store counts, and what is lacking is bought if its deliveries may.
	op.Delivery = &catalog.DeliveryPlan{Buy: true, Keep: 1e6}
	if got := state(); got == catalog.PlanGoods {
		t.Errorf("does not buy: %+v", op.Plan)
	}
	set(25000)
	if got := state(); got != catalog.PlanCredits {
		t.Errorf("%s below what its owner keeps", got)
	}
	op.Delivery.Keep = 0
	ps.Player.Credits = 10500
	if got := state(); got != catalog.PlanCredits {
		t.Errorf("%s with too little left for anything else", got)
	}
	ps.Player.Credits = 1e6
	before := ps.Player.Credits
	op.Neglect = 100
	if got := state(); got != catalog.PlanWorn || ps.Player.Credits != before {
		t.Errorf("%s when worn out", got)
	}
	op.Neglect = 0
	if state(); ps.Player.Credits >= before || len(op.Buildings) != 1 {
		t.Errorf("built %v for %d", op.Buildings, before-ps.Player.Credits)
	}
	w.stepPlansLocked(ps, 30)
	saved := op.Plan.Saved
	if saved > 25000-float64(before-ps.Player.Credits)+10 {
		t.Errorf("has %.0f left after paying %d", saved, before-ps.Player.Credits)
	}
}

func TestReserveFund(t *testing.T) {
	w, ps, op, _ := town(t)
	set := func(n int) string { return fmt.Sprintf(`{"type":"SET_CARE_FUND","credits":%d}`, n) }
	refuse(t, w, "p", set(5000))
	ps.UnlockedResearch = append(ps.UnlockedResearch, "caretaker_systems")
	refuse(t, w, "p", set(-1))
	refuse(t, w, "p", set(2_000_000_000))
	ps.Player.Credits = 10000
	refuse(t, w, "p", set(10001))
	do(t, w, "p", set(8000))
	do(t, w, "p", set(6000))
	if ps.CareFund != 6000 || ps.Player.Credits != 4000 {
		t.Fatalf("%d in the fund, %d left", ps.CareFund, ps.Player.Credits)
	}
	part := catalog.Town.Care.Part
	op.Governor, op.Stocked, op.Delivery = &catalog.Governor{Type: "caretaker", Name: "A"}, true, &catalog.DeliveryPlan{}
	op.Storage, ps.Warehouses, op.Neglect = map[catalog.ResourceID]int{}, map[string]map[catalog.ResourceID]int{}, 0
	w.stepCareLocked(ps, 1)
	if ps.CareFund != 6000 {
		t.Error("the fund pays while its owner is there")
	}
	ps.Online, ps.Player.Credits = false, 0
	op.PartsWaitSec = 0
	w.stepCareLocked(ps, 1)
	if ps.CareFund >= 6000 || op.PartLeft+float64(op.Storage[part]) == 0 || ps.Player.Credits != 0 {
		t.Errorf("%d in the fund, %d parts", ps.CareFund, op.Storage[part])
	}
	for range 60 * 24 {
		w.stepCareLocked(ps, 3600)
	}
	if left := ps.CareFund; left >= 6000 || left < 0 || op.NoParts {
		t.Errorf("%d in the fund after 60 days, without parts %v", left, op.NoParts)
	}
	ps.CareFund = 1 // not enough for a part
	for range 60 * 24 {
		w.stepCareLocked(ps, 3600)
	}
	if ps.CareFund != 1 || !op.NoParts {
		t.Errorf("%d in the fund, without parts %v", ps.CareFund, op.NoParts)
	}
}

// What the plan promises: 20 colonies, five minutes a day, and nothing is lost in 90 days.
func TestTwentyColoniesInFiveMinutesADay(t *testing.T) {
	w, ps := empire(t, 20)
	homes := 0
	for n := 1; n <= 20; n++ {
		joined := false
		for h := 1; h < n && !joined; h++ {
			if g := ps.Outposts[h-1].Governor; g.Home == "" {
				joined = w.Dispatch("p", []byte(joinCmd(n, h))) == nil
			}
		}
		if !joined {
			do(t, w, "p", appointCmd(n, "steward", ""))
			homes++
		}
		do(t, w, "p", fmt.Sprintf(`{"type":"SET_PLAN","outpostId":"outpost-%d","plan":"city","budget":1000}`, n))
	}
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.Governor.Home == "" { // one setting for all of a governor's colonies
			do(t, w, "p", fmt.Sprintf(`{"type":"SET_DELIVERY","outpostId":%q,"own":true,"buy":true,"keep":0,"all":true}`, op.ID))
		}
	}
	for _, o := range ps.Outposts { // a pilot who owns this much has relays for deliveries
		w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{
			ModularStructure: catalog.ModularStructure{ID: "relay-" + o.ID, SystemID: o.SystemID, HasJumpRelay: true}, OwnerID: "p", AccessMode: catalog.AccessPrivate})
	}
	before := ps.Player.Credits
	most, spent := 0, int64(0)
	for range 90 {
		// Online for five minutes: the councils that are due, and nothing else.
		w.SetPlayerOnline("p", true)
		w.stepMacroLocked(300)
		taps := 0
		for i := range ps.Outposts {
			if op := &ps.Outposts[i]; op.Governor != nil && len(op.Governor.Agenda) > 0 {
				do(t, w, "p", council(op, free))
				taps++
			}
		}
		most = max(most, taps)
		w.SetPlayerOnline("p", false)
		for range 24 {
			w.stepMacroLocked(3600)
		}
		// Their ore pays for it. Selling that is not what this is about.
		spent += before - ps.Player.Credits
		ps.Player.Credits = before
	}
	worst := 100
	for i := range ps.Outposts {
		worst = min(worst, int(planet.Condition(&ps.Outposts[i])))
	}
	t.Logf("%d governors, at most %d councils a day, worst condition %d, %d cr a day, %d buildings", homes, most, worst, spent/90, func() (n int) {
		for _, o := range ps.Outposts {
			n += len(o.Buildings)
		}
		return
	}())
	if len(ps.Outposts) != 20 || worst < 70 || homes > 5 || most > homes {
		t.Errorf("%d colonies, worst condition %d, %d governors, %d councils in a day", len(ps.Outposts), worst, homes, most)
	}
}

// An old save, and one from a pilot who lost the governor's home, both open with sound governors.
func TestHomelessGovernors(t *testing.T) {
	w, ps := empire(t, 3)
	for i := range ps.Outposts {
		ps.Outposts[i].Governor = &catalog.Governor{Type: "steward", Name: "A", Home: "outpost-99", Since: 2}
	}
	w.stepGovernorsLocked(ps, 60)
	homes := map[string]int{}
	for _, o := range ps.Outposts {
		homes[o.Governor.Home]++
	}
	if !maps.Equal(homes, map[string]int{"": 1, "outpost-1": 2}) {
		t.Errorf("%v", homes)
	}
}

// A restart gives a plan no more to spend, and keeps what a pilot shares out among colonies.
func TestEmpiresAfterARestart(t *testing.T) {
	open := storetest.New(t)
	st := open()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := w.RegisterNewPlayer("p", "Pilot")
	_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p", Callsign: "Pilot", CurrentSystemID: "core-0", StateJSON: js})
	ps := w.players["p"]
	ps.UnlockedResearch = []catalog.ResearchID{"colony_specialisation", "caretaker_systems"}
	if _, err := w.empireForTestLocked(ps); err != nil {
		t.Fatal(err)
	}
	ps.Player.Credits = 20000
	a, b := ps.Outposts[0].ID, ps.Outposts[1].ID
	do(t, w, "p", fmt.Sprintf(`{"type":"APPOINT_GOVERNOR","outpostId":%q,"governor":"steward"}`, a))
	do(t, w, "p", fmt.Sprintf(`{"type":"JOIN_GOVERNOR","outpostId":%q,"home":%q}`, b, a))
	do(t, w, "p", fmt.Sprintf(`{"type":"SET_SPECIALITY","outpostId":%q,"speciality":"trade"}`, b))
	do(t, w, "p", fmt.Sprintf(`{"type":"SET_PLAN","outpostId":%q,"plan":"city","budget":5000}`, b))
	do(t, w, "p", `{"type":"SET_CARE_FUND","credits":7000}`)
	ps.Outposts[1].Plan.Saved = 123
	w.savePlayerLocked(t.Context(), ps)
	w.WaitForSaves()
	_ = st.Close()
	booked := &bookedGoods{open(), map[string]int64{"fund": 7000}}
	defer booked.Close()
	if w, err = NewWorld(42077, 20, booked); err != nil {
		t.Fatal(err)
	}
	ps = w.players["p"]
	op := &ps.Outposts[1]
	if ps.CareFund != 7000 || op.Plan == nil || op.Plan.Saved != 123 || op.Speciality != "trade" || op.Governor.Home != a {
		t.Errorf("fund %d, plan %+v, %s, %+v", ps.CareFund, op.Plan, op.Speciality, op.Governor)
	}
	if err := w.DeletePlayer(t.Context(), "p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	w.WaitForSaves()
	if booked.sum["fund"] != 0 {
		t.Errorf("%d cr stay in the fund of a deleted account", booked.sum["fund"])
	}
}
