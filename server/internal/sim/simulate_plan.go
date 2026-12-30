package sim

import (
	"context"
	"maps"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// What the plans in docs/plans/ want to charge and pay, for the simulator only. Nothing in the game
// reads this file. When a step of the ledger plan is built, its numbers move to rules.json and go from here.

const (
	planPartPrice      = 210 // a maintenance part at Cradle
	planPartUnits      = 15  // units of ore dug for one that is made at home
	planPartFee        = 7   // credits in job fees for the same, at the pilot's own station
	planOwnFeeShare    = 0.025
	planAIHoursPerPart = 4
	planOutpostsFree   = 2
	planOutpostHour    = 60
	planMaxOutposts    = 6 // what a sensible pilot builds once each costs credits
	planFloorCredits   = 60000
	planEnoughCredits  = 100000 // a pilot with this much digs for what they are building instead of selling
	planNPCDay         = 2500   // the pot of NPC colonies and simulated traders, for each pilot
	planRaidDay        = 400
	planWearPartsHour  = 1.0  // a small ship with five worn parts
	planHeavyPartsHour = 10.0 // a cruiser or larger
	planFlagshipShare  = 0.5  // of a captain's time spent flying the big ship

	planFoundCredits = 3800
	planFoundGrowth  = 1.15
	planAdminStep    = 30
	planAdminMax     = 180
	planAdminCut     = 0.85 // for each of two projects
	planGovernorHour = 40
	planWagePer100   = 4
	planSupplyFee    = 0.04 // market fees on the supplies a colony buys

	// Guesses, because neither can be flown to in the simulator.
	planVeinHours = 1.5 // to find and dig one vein of very rare ore
	planCoreHours = 1.0 / 3
	planCoreData  = 40 // combat data that comes with each Hive core, as nests give today
)

// planNeeds are the recipes from the plans that the game does not have yet.
var planNeeds = map[catalog.ResourceID]map[catalog.ResourceID]int{
	"keel_section":    {"heavy_frame": 12, "reactor_cell": 2, "circuitry": 6},
	"main_reactor":    {"reactor_cell": 8, "grav_coil": 2, "coolant": 10},
	"armour_belt":     {"alloy": 36, "heavy_frame": 4},
	"heavy_drive":     {"packed_drive_t3": 3, "main_reactor": 1},
	"heavy_shield":    {"packed_shield_t3": 3, "main_reactor": 1},
	"battery":         {"packed_railgun_t3": 3, "main_reactor": 1},
	"heavy_bay":       {"packed_tank_t3": 4, "circuitry": 4}, // the tank, which costs about what the other bay parts do
	"ward_voidglass":  {"grav_coil": 4, "heavy_frame": 6},
	"ward_neutronium": {"grav_coil": 8, "reactor_cell": 6},
}

// planProject is something big a pilot pays for once and then brings ore to.
type planProject struct {
	name     string
	requires catalog.ResearchID
	hull     map[catalog.ResourceID]int // no fee on the last step, which these go into
	parts    map[catalog.ResourceID]int
	credits  float64 // tiles, crew and building costs, besides job fees
	hours    float64 // in the yard once everything is there
	veins    float64 // of very rare ore
	class    int
	wage     float64 // an hour in flight
	fuel     float64 // credits for the one full jump an hour
}

// planShips are in the order a captain builds them. Heavy parts move on to the next ship, so each lists only what is new.
var planShips = []*planProject{
	{name: "Frigate", requires: "frigate_keels", hours: 12, class: 3,
		hull:  map[catalog.ResourceID]int{"keel_section": 4, "main_reactor": 1, "alloy": 50},
		parts: map[catalog.ResourceID]int{"packed_railgun_t3": 5, "packed_drive_t3": 1, "packed_shield_t3": 1, "packed_scanner_t3": 1, "packed_tank_t3": 6}},
	{name: "Wards", requires: "deep_wards", veins: 5,
		parts: map[catalog.ResourceID]int{"ward_voidglass": 1, "ward_neutronium": 1}},
	{name: "Cruiser", requires: "cruiser_keels", hours: 36, class: 4, wage: 150, fuel: 924,
		credits: 25000 + 40*50, // Dry Dock and crew
		hull:    map[catalog.ResourceID]int{"keel_section": 12, "main_reactor": 3, "alloy": 160},
		parts:   map[catalog.ResourceID]int{"heavy_drive": 1, "heavy_shield": 1, "battery": 2, "heavy_bay": 6}},
	{name: "Capital ship", requires: "capital_keels", hours: 96, class: 5, wage: 400, fuel: 1848, veins: 1,
		credits: 40000 + 250*50, // Great Slip and crew
		hull:    map[catalog.ResourceID]int{"keel_section": 36, "main_reactor": 10, "armour_belt": 16},
		parts:   map[catalog.ResourceID]int{"battery": 1, "heavy_bay": 2}},
	{name: "Flagship", requires: "leviathan", hours: 240, class: 6, wage: 900, fuel: 2772, veins: 3,
		credits: 600 * 50,
		hull:    map[catalog.ResourceID]int{"keel_section": 120, "main_reactor": 36, "armour_belt": 50},
		parts:   map[catalog.ResourceID]int{"battery": 2, "heavy_bay": 6}},
}

// Goods for buildings add up to what the colony plan says: 24,000 cr for a town and 100,000 for a city.
var (
	planTown = &planProject{name: "Town", credits: 57000,
		parts: map[catalog.ResourceID]int{"plate": 250, "glass": 140, "circuitry": 40, "coolant": 25}}
	planCity = &planProject{name: "City", credits: 178000,
		parts: map[catalog.ResourceID]int{"plate": 620, "glass": 350, "circuitry": 100, "coolant": 50, "heavy_frame": 20, "power_unit": 10}}
)

// bill is the ore a project takes, and the value of every step made on the way, which job fees are a share of.
func (p *planProject) bill() (ore map[catalog.ResourceID]int, steps float64) {
	ore = map[catalog.ResourceID]int{}
	var value func(id catalog.ResourceID) float64
	needs := func(id catalog.ResourceID) map[catalog.ResourceID]int {
		if n := planNeeds[id]; n != nil {
			return n
		}
		return catalog.Recipes[id].Needs
	}
	value = func(id catalog.ResourceID) float64 {
		if planNeeds[id] == nil {
			return float64(catalog.Resources[id].BasePrice)
		}
		v := 0.0
		for need, n := range planNeeds[id] {
			v += value(need) * float64(n)
		}
		return v
	}
	var add func(id catalog.ResourceID, n int)
	add = func(id catalog.ResourceID, n int) {
		if len(needs(id)) == 0 {
			ore[id] += n
			return
		}
		steps += value(id) * float64(n)
		for need, k := range needs(id) {
			add(need, k*n)
		}
	}
	for _, goods := range []map[catalog.ResourceID]int{p.hull, p.parts} {
		for id, n := range goods {
			add(id, n)
		}
	}
	return ore, steps
}

func oreValue(ore map[catalog.ResourceID]int) (v float64) {
	for id, n := range ore {
		v += float64(catalog.Resources[id].BasePrice) * float64(n)
	}
	return v
}

// planResearch is what the ship, ward and defence plans add on the way to a flagship.
func planResearch() []catalog.ResearchDef {
	def := func(id catalog.ResearchID, credits int64, hours float64, relics, industrial, survey, combat, precursor, cores int, requires ...catalog.ResearchID) catalog.ResearchDef {
		data := map[catalog.ResourceID]int{}
		for rid, n := range map[catalog.ResourceID]int{catalog.ResourceDataIndustrial: industrial, catalog.ResourceData: survey,
			catalog.ResourceDataCombat: combat, catalog.ResourceDataPrecursor: precursor, catalog.ResourceHiveCore: cores} {
			if n > 0 {
				data[rid] = n
			}
		}
		return catalog.ResearchDef{ID: id, Name: string(id), CostCredits: credits, CostRelics: relics, Seconds: hours * 3600, Data: data, Requires: requires}
	}
	return []catalog.ResearchDef{
		def("freight_yards", 14000, 2, 0, 60, 0, 0, 0, 0, "heavy_hull_yards"),
		def("sectional_hulls", 30000, 8, 0, 300, 0, 0, 0, 0, "freight_yards", "grav_forging", "explorer_hull_yards"),
		def("frigate_keels", 40000, 8, 0, 200, 0, 200, 0, 0, "sectional_hulls"),
		def("deep_wards", 45000, 8, 1, 340, 0, 0, 60, 0, "grav_forging"),
		def("dry_docks", 30000, 8, 0, 400, 0, 0, 0, 0, "frigate_keels"),
		def("heavy_drives", 35000, 8, 0, 100, 300, 0, 0, 0, "frigate_keels"),
		def("heavy_batteries", 35000, 8, 0, 0, 0, 400, 0, 0, "frigate_keels"),
		def("cruiser_keels", 70000, 16, 1, 500, 0, 200, 0, 0, "dry_docks", "heavy_drives", "heavy_batteries", "deep_wards"),
		def("fortified_outposts", 14000, 2, 0, 0, 0, 160, 0, 0, "patrol_escorts"),
		def("siege_shielding", 45000, 8, 1, 0, 0, 340, 60, 0, "fortified_outposts"),
		def("hangar_decks", 60000, 16, 0, 300, 300, 0, 0, 0, "cruiser_keels"),
		def("great_slips", 60000, 16, 0, 600, 0, 0, 0, 0, "cruiser_keels"),
		def("belt_armour", 60000, 16, 0, 0, 0, 300, 100, 0, "cruiser_keels"),
		def("capital_keels", 110000, 24, 2, 900, 0, 0, 60, 4, "hangar_decks", "great_slips", "belt_armour", "siege_shielding"),
		def("grand_reactors", 90000, 24, 0, 600, 0, 0, 60, 0, "capital_keels"),
		def("fleet_command", 80000, 24, 0, 0, 0, 800, 0, 0, "capital_keels"),
		def("leviathan", 180000, 72, 2, 1500, 0, 0, 150, 12, "grand_reactors", "fleet_command", "precursor_overdrive"),
	}
}

// plannedResearch marks those projects. The game's own are not in it.
var plannedResearch = func() map[catalog.ResearchID]bool {
	out := map[catalog.ResearchID]bool{}
	for _, def := range planResearch() {
		out[def.ID] = true
	}
	return out
}()

// planGoals is the way to a flagship, each ship as soon as it can be built.
func planGoals() []simGoal {
	var out []simGoal
	for _, def := range planResearch() {
		out = append(out, project(def.ID))
		for _, ship := range planShips {
			if ship.requires == def.ID {
				out = append(out, simGoal{big: ship})
			}
		}
	}
	return out
}

// usePlannedRules switches this process to the planned prices, until the function it returns is called.
// They are shared by every world in the process, so a running server must never call it.
func usePlannedRules() (restore func()) {
	rules, tree, cycle := catalog.Rules, catalog.ResearchTree, minerCycleSec
	r := &catalog.Rules
	r.Map.RelicsPerPlayerWeek = 2
	r.Outpost.PrimaryPerSec, r.Outpost.SecondaryPerSec = 0.0111, 0.0045
	r.Outpost.OutputPerExtractorLevel, r.Outpost.OutputPerRefineryLevel = 0.3, 0.1
	r.Fleet.UpkeepPerShipHour = 60
	minerCycleSec = 360
	catalog.ResearchTree = maps.Clone(tree)
	forging := tree[catalog.ResearchID("grav_forging")]
	forging.Data = map[catalog.ResourceID]int{catalog.ResourceDataIndustrial: 120, catalog.ResourceDataPrecursor: 20}
	catalog.ResearchTree[forging.ID] = forging
	for _, def := range planResearch() {
		catalog.ResearchTree[def.ID] = def
	}
	return func() { catalog.Rules, catalog.ResearchTree, minerCycleSec = rules, tree, cycle }
}

// simSite is a project being built. The credits are paid and the ore arrives a load at a time.
type simSite struct {
	project *planProject
	goal    *planProject // the same as the pilot's plan lists it
	need    map[catalog.ResourceID]int
	readyAt float64 // when the yard is done, once nothing is needed
	colony  *simColony
}

// open pays for a project and starts its site. It is nil if the pilot has to save up first.
func (s *simulation) open(b *simPlayer, p *planProject, reason string) *simSite {
	goal := p
	if share := s.opts.Plan.ShipOre; share > 0 && p.class >= 4 {
		lighter := *p
		lighter.hull = map[catalog.ResourceID]int{}
		for id, n := range p.hull {
			lighter.hull[id] = int(math.Round(float64(n) * share))
		}
		p = &lighter
	}
	ore, steps := p.bill()
	cost := p.credits + steps*planOwnFeeShare
	if float64(b.ps.Player.Credits) < cost+5000 {
		return nil
	}
	s.pay(b, "plan_job_fees", steps*planOwnFeeShare)
	s.pay(b, reason, p.credits)
	b.debt += p.veins * planVeinHours * 3600
	return &simSite{project: p, goal: goal, need: ore}
}

// buildBig takes the next step towards a big ship, with the same answers as build.
func (s *simulation) buildBig(b *simPlayer, p *planProject) (acted, waiting bool) {
	if !hasResearch(b.ps, p.requires) {
		return false, true
	}
	if b.yard == nil {
		b.yard = s.open(b, p, "plan_ships")
		return b.yard != nil, false
	}
	return s.digFor(b, b.yard), true
}

// digFor fetches ore for a site, once the exchange has bought what it will or there are credits to spare.
func (s *simulation) digFor(b *simPlayer, site *simSite) bool {
	if len(site.need) == 0 || b.ps.ExchangeAllowance > catalog.Rules.Market.AllowancePerHour && b.ps.Player.Credits < planEnoughCredits {
		return false
	}
	b.hauling = s.fetchOre(b, site.need)
	return b.hauling
}

// fillSites moves one ore from the hold, the warehouse and the pilot's colonies into whatever is being built.
func (s *simulation) fillSites(b *simPlayer, rid catalog.ResourceID) {
	for _, site := range []*simSite{b.ground, b.yard} {
		if site == nil || site.need[rid] == 0 {
			continue
		}
		cargo, stored := b.ps.Player.Cargo, b.ps.Warehouses[b.ps.CurrentSystemID]
		dug := &b.dug[catalog.Resources[rid].Tier-1]
		fromHold := min(cargo[rid], site.need[rid])
		fromStore := min(stored[rid], site.need[rid]-fromHold)
		if fromHold > 0 {
			removeCargo(b.ps, rid, fromHold)
			if s.opts.Plan.Auger && b.hauling && len(b.ships) > 0 {
				fromHold = min(2*fromHold, site.need[rid]) // twice the hold, filled twice as fast
				fromStore = min(fromStore, site.need[rid]-fromHold)
			}
		}
		if fromStore > 0 {
			b.ps.takeFromWarehouse(b.ps.CurrentSystemID, rid, fromStore)
		}
		fromColonies := min(int(*dug), site.need[rid]-fromHold-fromStore)
		*dug -= float64(fromColonies)
		if site.need[rid] -= fromHold + fromStore + fromColonies; site.need[rid] == 0 {
			delete(site.need, rid)
		}
		if len(site.need) == 0 {
			site.readyAt = s.now + site.project.hours*3600
		}
	}
}

// launch finishes the sites whose time is up.
func (s *simulation) launch(b *simPlayer) {
	done := func(site *simSite) bool { return site != nil && len(site.need) == 0 && s.now >= site.readyAt }
	if done(b.yard) {
		b.ships = append(b.ships, b.yard.goal)
		b.reach(b.yard.project.name)
		b.yard = nil
	}
	if done(b.ground) {
		b.ground.colony.stage++
		b.reach("First " + b.ground.project.name)
		b.ground = nil
	}
}

// reach notes the playing time at which a pilot first got somewhere.
func (b *simPlayer) reach(what string) {
	if _, ok := b.reached[what]; !ok {
		b.reached[what] = b.playedSec / 3600
	}
}

// pay takes credits out of a wallet, never below zero, and reports whether it was all there.
func (s *simulation) pay(b *simPlayer, reason string, amount float64) bool {
	b.owed[reason] += amount
	want := int64(b.owed[reason])
	if want < 1 {
		return true
	}
	b.owed[reason] -= float64(want) // what cannot be paid is let go: there is no debt
	paid := min(want, b.ps.Player.Credits)
	if paid > 0 {
		b.ps.Player.Credits -= paid
		s.w.recordLedger(context.Background(), reason, moveEntries("player:"+b.ps.ID, "npc:plan", "credits", paid))
	}
	return paid == want
}

func (s *simulation) earn(b *simPlayer, reason string, amount float64) {
	b.owed[reason] += amount
	n := int64(b.owed[reason])
	if n < 1 {
		return
	}
	b.owed[reason] -= float64(n)
	b.ps.Player.Credits += n
	s.w.recordLedger(context.Background(), reason, moveEntries("npc:plan", "player:"+b.ps.ID, "credits", n))
}

// useParts pays for maintenance parts. Those made at home take digging instead of most of the credits.
func (s *simulation) useParts(b *simPlayer, reason string, n float64) bool {
	home := s.opts.Plan.HomeParts
	b.debt += n * home * planPartUnits / s.w.computeStats(b.ps).MiningYieldPerSec
	return s.pay(b, reason, n*((1-home)*planPartPrice+home*planPartFee))
}

// planTick is ten minutes of everything the plans add that runs by itself.
func (s *simulation) planTick(sec int) {
	const hours = 1.0 / 6
	share := float64(s.w.balance.Percent) / 100
	if day := int(s.now) / simDaySec; sec == 0 && day%7 == 0 {
		s.works = float64(s.w.activeSupplyLocked().Credits) * 0.025
	}
	for i, b := range s.players {
		if sec == 0 {
			b.daily = append(b.daily, b.ps.Player.Credits)
			b.greeted = false
		}
		s.launch(b)
		if b.ps.Online && !b.greeted { // the first ten minutes of the day's session
			b.greeted = true
			s.goodMorning(i, b, share)
		}
		running := b.ps.Online || b.ps.OfflineSec < catalog.Rules.Player.OfflineHours*3600
		if running {
			s.useParts(b, "plan_ai_parts", float64(len(b.ps.FleetShips))*hours/planAIHoursPerPart)
			s.pay(b, "plan_outposts", float64(max(0, len(b.ps.Outposts)-planOutpostsFree))*planOutpostHour*hours)
		}
		if b.ps.Online {
			parts, big := planWearPartsHour, (*planProject)(nil)
			for _, ship := range b.ships {
				if ship.class >= 4 {
					big = ship
				}
			}
			if big != nil {
				parts = parts*(1-planFlagshipShare) + planHeavyPartsHour*planFlagshipShare
				s.pay(b, "plan_ship_running", (big.wage+big.fuel)*planFlagshipShare*hours)
			}
			if b.ps.Player.Credits > 0 {
				s.useParts(b, "plan_wear", parts*hours)
			}
		}
		s.stepColonies(b, hours, running, share)
	}
}

// goodMorning is what happens once in a day's session.
func (s *simulation) goodMorning(i int, b *simPlayer, share float64) {
	if b.playedSec > 10*3600 {
		s.earn(b, "plan_npc_pot", planNPCDay*share)
		s.earn(b, "plan_raids", planRaidDay)
	}
	for _, c := range b.colonies {
		if c.visit(s.now/simDaySec, float64(s.opts.gap(i))) {
			b.debt += 60
		}
	}
	if s.opts.Plan.Extras {
		s.buyExtras(b)
	}
}

// planShowing is what paint, trails, styles and titles might cost, bought once each.
var planShowing = []float64{2000, 5000, 10000, 25000, 50000, 100000, 250000}

// buyExtras spends on public works, monuments and showing off, with credits a pilot has no other use for.
func (s *simulation) buyExtras(b *simPlayer) {
	if spare := float64(b.ps.Player.Credits) - planFloorCredits; spare > 0 && s.works > 0 {
		give := math.Min(spare*0.1, s.works)
		s.works -= give
		s.pay(b, "plan_public_works", give)
	}
	if !s.satisfied(b) {
		return
	}
	if n := b.shown; n < len(planShowing) && float64(b.ps.Player.Credits) > 3*planShowing[n] {
		s.pay(b, "plan_showing_off", planShowing[n])
		b.shown++
	}
	price := 100000 * math.Pow(1.5, float64(b.monuments))
	if s.opts.Plan.FlatPrice {
		price = 100000
	}
	if float64(b.ps.Player.Credits) > 1.5*price {
		s.pay(b, "plan_monuments", price)
		b.monuments++
	}
}

// satisfied is true for pilots with nothing useful left to save for.
func (s *simulation) satisfied(b *simPlayer) bool {
	if b.aim.expand && !b.full {
		return false
	}
	return b.goal >= len(b.kind.plan)-3 || !b.aim.ships && b.ps.Player.Credits > 300000
}

// balance runs the daily rule of the exchange with the planned floor: while pilots hold little, it never tightens.
func (s *simulation) balance() {
	st := &s.w.balance
	before, days := st.Percent, len(st.Samples)
	last := int64(-1)
	if days > 0 {
		last = st.Samples[days-1].Day
	}
	s.w.balanceEconomyLocked()
	if s.opts.Plan == nil || st.Fixed || len(st.Samples) == 0 || st.Samples[len(st.Samples)-1].Day == last {
		return
	}
	if st.Samples[len(st.Samples)-1].perPlayer() < planFloorCredits {
		st.Percent = before
		if before < 100 {
			st.Percent += catalog.Rules.Market.Balance.StepPercent
		}
	}
}

// dedupeGoals drops goals that are already in the list.
func dedupeGoals(list []simGoal) []simGoal {
	var out []simGoal
	for _, g := range list {
		if !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}
