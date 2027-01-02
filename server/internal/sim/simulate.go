package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// The economy simulator plays scripted players against the real rules. Prices, AI fleets,
// colonies, orders and research are the server's own code, reached through the commands a
// client sends. Flying, mining and fighting take the time they would take instead of being
// flown, and pilots never lose a fight, so repair and loss costs are understated.

const (
	simStepSec        = 10
	simDaySec         = 24 * 3600
	simPlayDelay      = 4   // seconds a player spends on each menu action
	simExpeditionSec  = 240 // driving a rover around and back
	simExpeditionData = 6   // survey data brought home from that
	simApproachSec    = 20  // flying to an asteroid, a station or a wreck
	simLaserUnits     = 5
	simFightSec       = 90 // clearing the drones around a derelict
	simRelicPrice     = 1500
	simPocketMoney    = 3000 // credits for fuel, tolls and fees
	simHomeDock       = "station-cradle-exchange"
)

type SimulateOptions struct {
	Players int
	Days    int
	Seed    uint32
	// FleetSize is how many AI ships a player buys before they stop bothering.
	FleetSize int
	// Stop has idle owners buy a laser, three projects and AI ships, and then only save. Not with a plan.
	Stop bool
	// Monuments has those idle owners save up for monuments, and nothing else.
	Monuments bool
	// NoWards leaves the wards out of everyone's plans, to see what they change.
	NoWards bool
	// NoPorts has nobody build a spaceport.
	NoPorts bool
	// Veterans gives every AI ship a captain who knows everything.
	Veterans bool
	// Run gives another set of dice and other hours of play in the same galaxy.
	Run int
	// Plan makes the pilots live by the prices in docs/plans/. Only SimulatePlans sets it, because the rules must match.
	Plan *SimPlan
}

type SimulateResult struct {
	Options SimulateOptions
	Report  EconomyReport
	Days    []SimDay
	// DriveMinutes is each player's playing time before owning a tier 2 drive, for those who got one.
	DriveMinutes []float64
	// MeridianHours is the same for a Meridian, and Drive3Hours is from there to a tier 3 drive.
	MeridianHours []float64
	Drive3Hours   []float64
	WardHours     [2][]float64 // from there to a Voidglass Ward, and on to a Neutronium Ward
	RelicsLeft    int
	RelicsAtStart int
	RelicsFound   int // relics return, so this can be more than the difference
	// Unexplained is any change in credits that the ledger does not account for. It must be 0.
	Unexplained int64
	Wealth      []SimWealth
	Months      []SimMonth
	Pilots      []SimPilot // only with a plan
}

// SimDay is the state of the game at the end of a day.
type SimDay struct {
	Supply     int64 `json:"supply"` // every credit in the game
	FleetShips int   `json:"fleetShips"`
	Colonies   int   `json:"colonies"`
	Cities     int   `json:"cities"`
	Ports      int   `json:"ports"`
	Allowance  int   `json:"allowance"` // percent of normal
	Research   int   `json:"research"`  // projects finished by everyone
}

// SimMonth is 28 days of credits. The last month ends with the simulation.
type SimMonth struct {
	Created, Destroyed []ReasonTotal
	Held               map[string]int64 // by each kind of pilot at the end of it
}

type SimWealth struct {
	Kind          string
	Players       int
	MedianCredits int64
}

type simKind struct {
	name        string
	hoursPerDay float64
	plan        []simGoal
	invest      func(s *simulation, b *simPlayer) bool
}

// later is what a kind of player goes on to in today's game, after their plan. Planned pilots have aims instead.
func (k simKind) later(opts SimulateOptions) []simGoal {
	stop, wards, afterWards := opts.Stop, wards, afterWards
	if opts.NoWards {
		wards, afterWards = nil, frigates
	}
	switch {
	case k.name == "builder":
		return farColonies
	case k.name != "idle owner":
		return slices.Concat(wards, afterWards)
	case stop && opts.Monuments:
		return monumentGoods
	case stop:
		return nil
	}
	return slices.Concat([]simGoal{hull(catalog.HullKestrel)}, expeditionKit, lateUpgrades, wards, afterWards)
}

// simGoal is one thing a player saves up for.
type simGoal struct {
	module   string
	hull     catalog.HullID
	research catalog.ResearchID
	big      *planProject
}

func mod(id string) simGoal                 { return simGoal{module: id} }
func hull(id catalog.HullID) simGoal        { return simGoal{hull: id} }
func project(id catalog.ResearchID) simGoal { return simGoal{research: id} }

var (
	expeditionKit = []simGoal{mod("drive_t2"), mod("tank_t2"), mod("scanner_t2"), mod("shield_t2")}
	lateUpgrades  = []simGoal{
		project("basic_refining"), project("component_assembly"), project("fusion_assembly"), project("light_hull_yards"), project("heavy_hull_yards"), project("explorer_hull_yards"),
		mod("shield_t3"), hull(catalog.HullMeridian), project("grav_forging"), mod("drive_t3"), mod("mining_t3"), mod("tank_t3"), mod("scanner_t3"),
		project("deep_refining"), project("signal_triangulation"), project("brokerage"), project("jump_relay_tech"), project("colony_habitats"),
		project("survey_probes"), project("quiet_running"), project("target_analysis"), project("point_defence"),
		project("patrol_escorts"), project("damage_types"), project("field_repairs"), project("module_tuning"), project("auxiliary_slot"),
		project("surface_engineering"), project("hostile_suits"), project("precursor_overdrive"), mod("weapon_t2"), mod("weapon_t3"), hull(catalog.HullAegis),
	}
	wards = []simGoal{project("anomaly_mapping"), project("voidglass_wards"), mod("ward_t2")}
	// monumentGoods is what it takes to fetch the ore for a monument and make its goods.
	monumentGoods = slices.Concat([]simGoal{hull(catalog.HullKestrel)}, expeditionKit, []simGoal{project("basic_refining"), project("component_assembly"), project("fusion_assembly")})
	// Neutronium takes long to find, and meanwhile a player saves up for something else.
	afterWards = slices.Concat(frigates, []simGoal{project("neutronium_wards"), mod("ward_t3")})
	frigates   = []simGoal{project("freight_hull_yards"), project("sectional_hulls"), project("frigate_keels"), hull("auger"), hull("halberd")}
	// farColonies is what it takes to live with the storms past 60 LY, where a third colony has to go.
	farColonies = []simGoal{project("explorer_hull_yards"), mod("shield_t3"), project("hostile_suits"), project("extreme_habitats"), hull(catalog.HullMeridian), project("colony_specialisation")}
	fleetFirst  = []simGoal{project("deposit_analysis"), project("outpost_automation"), project("fleet_ai")}

	simKinds = map[string]simKind{
		"miner": {"miner", 2, slices.Concat(
			[]simGoal{mod("mining_t2"), hull(catalog.HullKestrel)}, expeditionKit, fleetFirst, lateUpgrades), (*simulation).buyMiner},
		"builder": {"builder", 1.5, slices.Concat(
			[]simGoal{mod("mining_t2")}, expeditionKit,
			[]simGoal{project("outpost_automation"), project("basic_refining"), project("component_assembly"), project("colony_habitats"), project("brokerage"), project("jump_relay_tech"), project("surface_engineering"),
				project("fusion_assembly"), project("light_hull_yards"), project("heavy_hull_yards")}), (*simulation).growColonies},
		"hauler": {"hauler", 2, slices.Concat(
			[]simGoal{mod("mining_t2"), hull(catalog.HullKestrel)}, expeditionKit, fleetFirst, []simGoal{project("brokerage"), project("automated_freight")}, lateUpgrades), (*simulation).buyHaulRoute},
		"idle": {"idle owner", 0.33, slices.Concat([]simGoal{mod("mining_t2")}, fleetFirst), (*simulation).buyMiner},
	}
	// simRoster repeats to fill the player count: 40% miners and 20% each of the rest.
	simRoster = []string{"miner", "builder", "idle", "hauler", "miner"}
)

type simPlayer struct {
	kind                       simKind
	ps                         *PlayerSession
	startSec                   int // when in the day they sit down to play
	busyUntil                  float64
	settled                    int // colonies founded
	playedSec                  float64
	driveMinutes               float64
	meridianHours, drive3Hours float64            // playing time when they got each
	wardHours                  [2]float64         // the same for both wards
	deepScanned                map[string]float64 // when they last looked for very rare ore from a system
	saving                     catalog.ResourceID // the crate they are gathering ore for
	oreAgain                   float64            // when to look for ore again after finding none
	hiddenAgain                float64            // the same for very rare ore
	wish                       *simWish           // what they build next in a colony
	goal                       int
	noneInReach                bool    // no relics left that this ship can get to
	searchAgain                float64 // when to look for relics again after finding none
	scoutAgain                 float64 // the same for places to build
	scanned                    map[string]bool

	// Only used with a plan.
	aim          simAim
	yard, ground *simSite // the big ship and the colony being built
	doing        string   // what the last action was, and the hours each kind has taken
	spent        map[string]float64
	hauling      bool // the hold was filled for one of them
	ships        []*planProject
	colonies     []*simColony
	most, lost   int // colonies held at once, and lost to neglect
	full         bool
	shown        int // things bought to show off
	monuments    int
	statue       string     // the monument they are making the goods for
	dug          [3]float64 // ore from colonies by tier
	debt         float64    // seconds of play that went into something the simulator does not act out
	owed         map[string]float64
	reached      map[string]float64 // hours played at each milestone
	daily        []int64            // credits at the start of each day
	greeted      bool
}

type simulation struct {
	w        *World
	ledger   *simStore
	opts     SimulateOptions
	now      float64
	players  []*simPlayer
	refilled map[string]int // the last 30-second refill each system has had
	rng      *rand.Rand
	found    int     // relics brought home
	works    float64 // credits this week's public works still need
}

const (
	maxSimDays = 180
	simMonth   = 28 // days
)

// Simulate runs the whole period and reports on it.
func Simulate(opts SimulateOptions) (*SimulateResult, error) {
	if opts.Players < 1 || opts.Players > 200 || opts.Days < 1 || opts.Days > maxSimDays {
		return nil, fmt.Errorf("simulate 1-200 players for 1-%d days", maxSimDays)
	}
	if opts.FleetSize < 0 {
		return nil, errors.New("fleet size cannot be negative")
	}
	ledger := &simStore{days: make([]map[string]*store.CreditFlow, opts.Days)}
	for i := range ledger.days {
		ledger.days[i] = map[string]*store.CreditFlow{}
	}
	w, err := NewWorld(opts.Seed, 20, ledger)
	if err != nil {
		return nil, err
	}
	w.simulated, w.veterans = true, opts.Veterans
	// Nobody in a simulation goes past the Deep Void, and looking through the whole galaxy is slow.
	w.starList = slices.DeleteFunc(slices.Clone(w.starList), func(st catalog.StarSystemDef) bool { return st.DistanceLY > catalog.Rules.Galaxy.OuterLY })
	w.PlaceNPCs()
	s := &simulation{w: w, ledger: ledger, opts: opts, refilled: map[string]int{}, rng: rand.New(rand.NewSource(int64(opts.Seed) + int64(opts.Run)))}
	w.now = func() time.Time { return time.Unix(int64(s.now), 0) }
	for i := range opts.Players {
		id := fmt.Sprintf("p%03d", i+1)
		if _, err := w.RegisterNewPlayer(id, id); err != nil {
			return nil, err
		}
		b := &simPlayer{kind: simKinds[simRoster[i%len(simRoster)]], ps: w.players[id], scanned: map[string]bool{}, deepScanned: map[string]float64{},
			owed: map[string]float64{}, reached: map[string]float64{}, spent: map[string]float64{}}
		if opts.Plan == nil {
			b.kind.plan = slices.Concat(b.kind.plan, b.kind.later(opts))
		} else {
			b.aim = opts.Plan.aim(i + opts.Run)
			if b.aim.expand {
				b.kind.plan = dedupeGoals(slices.Concat(b.kind.plan, []simGoal{project(catalog.ResearchColonyHabitats)}, expeditionKit))
			}
			if b.aim.ships {
				b.kind.plan = dedupeGoals(slices.Concat(b.kind.plan, fleetFirst, lateUpgrades, planGoals()))
			}
		}
		b.startSec = ((i + 3*opts.Run) * 7919 * 60) % (simDaySec - int(b.kind.hoursPerDay*3600)) // spread over the day
		b.dock()
		s.players = append(s.players, b)
	}
	if opts.Plan != nil && opts.Plan.Allowance > 0 {
		w.balance.Percent, w.balance.Fixed = opts.Plan.Allowance, true
	}
	res := &SimulateResult{Options: opts, RelicsAtStart: s.relicsLeft()}
	for day := range opts.Days {
		ledger.day = day
		for sec := 0; sec < simDaySec; sec += simStepSec {
			s.step(day, sec)
		}
		w.WaitForSaves() // the ledger files entries under its current day
		var r EconomyReport
		w.addWalletsLocked(&r)
		end := SimDay{Supply: r.Supply, Allowance: w.balance.Percent}
		for _, b := range s.players {
			end.FleetShips += len(b.ps.FleetShips)
			end.Research += len(b.ps.UnlockedResearch)
			for _, op := range b.ps.Outposts {
				if op.Tier == catalog.OutpostTierColony {
					end.Colonies++
					if op.Port != nil {
						end.Ports++
					}
					if op.Stage == len(catalog.Town.Stages)-1 {
						end.Cities++
					}
				}
			}
		}
		res.Days = append(res.Days, end)
		if (opts.Days-1-day)%simMonth == 0 && day+1 >= simMonth {
			res.Months = append(res.Months, s.month(day))
		}
	}
	s.finish(res)
	return res, nil
}

func (s *simulation) step(day, sec int) {
	s.now = float64(day*simDaySec + sec)
	s.w.simTime = s.now
	s.w.stepMacroLocked(simStepSec)
	if sec%60 == 0 {
		s.w.returnRelicLocked(60, s.rng.Float64())
		s.w.returnDronesLocked(60, s.rng.Float64)
		s.balance()
	}
	if s.opts.Plan != nil && sec%600 == 0 {
		s.planTick(sec)
	}
	for i, b := range s.players {
		b.ps.Online = (day+i)%s.opts.gap(i) == 0 && sec >= b.startSec && float64(sec) < float64(b.startSec)+b.kind.hoursPerDay*3600
		if !b.ps.Online {
			continue
		}
		b.ps.OfflineSec = 0
		b.playedSec += simStepSec
		for i := 0; b.busyUntil <= s.now && i < 50; i++ {
			from := s.now
			b.doing = "other"
			s.act(b)
			b.spent[b.doing] += (b.busyUntil - from) / 3600
		}
	}
}

// act does the next thing this player would do.
func (s *simulation) act(b *simPlayer) {
	b.busyUntil = math.Max(b.busyUntil, s.now)
	if b.debt > 0 {
		b.doing = "hive cores, very rare ore, parts and councils"
		b.spend(b.debt)
		b.debt = 0
		return
	}
	if !b.docked() {
		s.goHome(b)
		return
	}
	s.unload(b)
	if s.shop(b) {
		b.spend(simPlayDelay)
		return
	}
	// Without fuel money an expedition cannot leave, so go and earn some.
	if !s.broke(b) && s.now >= b.searchAgain && (s.wantsRelics(b) || s.wantsCombatData(b)) && b.ps.Player.Fuel >= 0.95*s.w.computeStats(b.ps).MaxFuel {
		found := s.expedition(b)
		b.noneInReach = !found
		if found {
			return
		}
		b.searchAgain = s.now + 3600
	}
	if s.dayTrips(b) {
		return
	}
	if s.canInvest(b) {
		if s.expand(b) || s.showOff(b, true) || b.kind.invest(s, b) || s.showOff(b, false) {
			b.spend(simPlayDelay)
			return
		}
	}
	if s.fullOfOre(b) {
		if b.has(catalog.ResourceDataIndustrial) >= s.neededEver(b, catalog.ResourceDataIndustrial) {
			b.spend(60) // more ore could not be sold or stored
			return
		}
		s.do(b, "UNDOCK", nil) // mining still brings in research data
		for _, rid := range catalog.ResourceOrder {
			if n := b.ps.Player.Cargo[rid]; n > 0 && !catalog.Resources[rid].Keep {
				s.do(b, "DUMP_CARGO", map[string]any{"resourceId": rid, "units": n})
			}
		}
	}
	s.mineTrip(b)
}

// broke is true for a pilot short of credits while the exchange would still pay them for ore. They sell some
// before they go looking for anything else.
func (s *simulation) broke(b *simPlayer) bool {
	return b.ps.Player.Credits < simPocketMoney && b.ps.ExchangeAllowance > simPocketMoney
}

// fullOfOre is true when the exchange has reached its limit for this player and their
// warehouse already holds more than it will buy for hours.
func (s *simulation) fullOfOre(b *simPlayer) bool {
	return b.ps.ExchangeAllowance < simPocketMoney && modular.ComputeStorageVolume(b.ps.Warehouses[b.ps.CurrentSystemID]) > catalog.Rules.Market.WarehouseCapacity*b.ps.effect("warehouse")/2
}

func (b *simPlayer) spend(sec float64) { b.busyUntil += sec }
func (b *simPlayer) docked() bool      { return b.ps.Player.DockedStationID != nil }
func (b *simPlayer) dock() {
	id := simHomeDock
	b.ps.Player.DockedStationID = &id
}

// do sends a command and reports whether the server accepted it.
func (s *simulation) do(b *simPlayer, kind string, fields map[string]any) bool {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["type"] = kind
	raw, _ := json.Marshal(fields)
	return s.w.Dispatch(b.ps.ID, raw) == nil
}

// unload sells what the exchange will take, stores the rest, and services the ship.
func (s *simulation) unload(b *simPlayer) {
	for _, rid := range slices.Backward(catalog.ResourceOrder) { // the most valuable first
		if catalog.Resources[rid].Keep {
			s.do(b, "DEPOSIT_GOODS", map[string]any{"resourceId": rid})
			if !catalog.Resources[rid].Hidden {
				s.offerSpare(b, rid)
			}
			continue
		}
		if keep := s.reserved(b, rid); keep > 0 {
			s.do(b, "DEPOSIT_GOODS", map[string]any{"resourceId": rid})
			if spare := b.has(rid) - keep; spare > 0 {
				s.sellOnExchange(b, rid, spare)
			}
			if spare := b.has(rid) - keep; spare > 0 {
				s.do(b, "SELL_CARGO", map[string]any{"resourceId": rid, "from": "warehouse", "units": spare})
				s.do(b, "DEPOSIT_GOODS", map[string]any{"resourceId": rid})
			}
			if s.broke(b) { // what the warehouse has no room for
				s.do(b, "SELL_CARGO", map[string]any{"resourceId": rid})
			}
			continue
		}
		if b.hauling || catalog.Resources[rid].Tier > 1 {
			s.fillSites(b, rid) // fetched for it, or too rare to sell first
		}
		s.sellOnExchange(b, rid, b.has(rid))
		s.do(b, "SELL_CARGO", map[string]any{"resourceId": rid})
		s.do(b, "SELL_CARGO", map[string]any{"resourceId": rid, "from": "warehouse"})
		s.fillSites(b, rid)
		s.do(b, "DEPOSIT_GOODS", map[string]any{"resourceId": rid})
	}
	b.hauling = false
	s.do(b, "REFUEL", nil)
	s.do(b, "REPAIR_HULL", nil)
}

// sellOnExchange accepts every offer that pays better than the station does.
func (s *simulation) sellOnExchange(b *simPlayer, rid catalog.ResourceID, units int) {
	if units > 0 {
		price := s.w.quoteLocked(b.ps.CurrentSystemID, rid).SellPrice + 1
		s.do(b, "PLACE_MARKET_ORDER", map[string]any{"side": "sell", "resourceId": rid, "price": price, "quantity": min(units, maxOrderQuantity), "immediate": true})
	}
}

// has is how much of something this player keeps at home.
func (b *simPlayer) has(rid catalog.ResourceID) int {
	return b.ps.Player.Cargo[rid] + b.ps.Warehouses[catalog.CoreHomeSystemID][rid]
}

func simPrice(rid catalog.ResourceID) int64 {
	if rid == catalog.ResourceRelic {
		return simRelicPrice
	}
	return int64(catalog.Resources[rid].BasePrice)
}

// openOrder is true if this player already has an order for something.
func (s *simulation) openOrder(b *simPlayer, rid catalog.ResourceID) bool {
	return slices.ContainsFunc(s.w.orders, func(o catalog.MarketOrder) bool { return o.OwnerID == b.ps.ID && o.ResourceID == rid })
}

// offerSpare offers relics and data this player's own research does not need to other players.
func (s *simulation) offerSpare(b *simPlayer, rid catalog.ResourceID) {
	spare := b.has(rid) - s.needed(b, rid)
	if rid == catalog.ResourceDataIndustrial {
		spare = b.has(rid) - s.neededEver(b, rid) // hours of mining, so keep it for later
	}
	if spare < 1 || (rid != catalog.ResourceRelic && spare < 20) || s.openOrder(b, rid) {
		return
	}
	s.do(b, "WITHDRAW_GOODS", map[string]any{"resourceId": rid, "units": spare})
	s.do(b, "PLACE_MARKET_ORDER", map[string]any{"side": "sell", "resourceId": rid, "price": simPrice(rid), "quantity": spare})
	s.do(b, "DEPOSIT_GOODS", map[string]any{"resourceId": rid})
}

// fillMounts buys another of the mining laser a pilot has for an empty mount, once it is a small expense.
// It leaves a mount for a weapon, which the pilot could not buy otherwise.
func (s *simulation) fillMounts(b *simPlayer) bool {
	ship := b.ps.Player.Flown()
	i, m := slices.Index(ship.Mounts, ""), catalog.Modules[b.ps.Player.Equipped[catalog.SlotMining]]
	empty := 0
	for _, id := range ship.Mounts {
		if id == "" {
			empty++
		}
	}
	if !slices.ContainsFunc(ship.Mounts, func(id string) bool { return catalog.Modules[id].Slot == catalog.SlotWeapon }) {
		empty--
	}
	if empty < 1 || m.Tier != 2 || b.ps.Player.Credits < 3*m.Cost {
		return false
	}
	return s.do(b, "BUY_MODULE", map[string]any{"moduleId": m.ID, "slot": placeMount, "index": i})
}

// fillBays buys cargo holds for the bays that the first tank leaves, once they are a small expense.
func (s *simulation) fillBays(b *simPlayer) bool {
	ship, m := b.ps.Player.Flown(), catalog.Modules["hold_t2"]
	i := slices.Index(ship.Bays, "")
	if i < 0 || b.ps.Player.Credits < 3*m.Cost || !slices.ContainsFunc(ship.Bays, func(id string) bool { return catalog.Modules[id].Slot == catalog.SlotTank }) {
		return false
	}
	return s.do(b, "BUY_MODULE", map[string]any{"moduleId": m.ID, "slot": placeBay, "index": i})
}

// shop buys the next goal if it can be afforded.
func (s *simulation) shop(b *simPlayer) bool {
	if s.fillMounts(b) || s.fillBays(b) {
		return true
	}
	for b.goal < len(b.kind.plan) && s.owns(b, b.kind.plan[b.goal]) {
		b.goal++
	}
	for i := b.goal; i < len(b.kind.plan); i++ {
		g := b.kind.plan[i]
		if s.owns(b, g) {
			continue
		}
		crate, built := crateOf(g)
		switch {
		case g.big != nil:
			acted, waiting := s.buildBig(b, g.big)
			if acted {
				return true
			}
			if waiting {
				continue
			}
		case built:
			acted, waiting := s.build(b, g, crate)
			if acted {
				return true
			}
			if waiting {
				continue
			}
		case g.module != "":
			if s.do(b, "BUY_MODULE", map[string]any{"moduleId": g.module}) {
				if g.module == "drive_t2" {
					b.driveMinutes = b.playedSec / 60
				}
				return true
			}
		case g.hull != "":
			if s.do(b, "BUY_HULL", map[string]any{"hullId": g.hull}) {
				return true
			}
		case g.research != "":
			if s.do(b, "QUEUE_RESEARCH", map[string]any{"researchId": g.research}) || s.gatherFor(b, g.research) {
				return true
			}
			// Short of something other than credits: buy other things meanwhile.
			if b.ps.Player.Credits >= catalog.ResearchTree[g.research].CostCredits {
				s.orderMissing(b, g.research)
				continue
			}
		}
		return false // saving up for this one
	}
	return false
}

func (s *simulation) owns(b *simPlayer, g simGoal) bool {
	switch {
	case g.big != nil:
		return slices.Contains(b.ships, g.big)
	case g.module != "":
		return slices.Contains(b.ps.Player.OwnedModules, g.module)
	case g.hull != "":
		return slices.Contains(b.ps.Player.OwnedHulls, g.hull)
	}
	return hasResearch(b.ps, g.research) || b.ps.queued(g.research)
}

// orderMissing keeps buy orders open for what a project needs and this player cannot fetch.
func (s *simulation) orderMissing(b *simPlayer, id catalog.ResearchID) {
	want := maps.Clone(catalog.ResearchTree[id].Data)
	want[catalog.ResourceRelic] = s.needed(b, catalog.ResourceRelic)
	delete(want, catalog.ResourceDataPrecursor) // they buy relics and study them
	for _, rid := range catalog.ResourceOrder {
		missing := want[rid] - b.has(rid)
		if missing <= 0 || s.openOrder(b, rid) || (rid == catalog.ResourceRelic && !b.noneInReach && s.canExplore(b)) {
			continue
		}
		s.do(b, "PLACE_MARKET_ORDER", map[string]any{"side": "buy", "resourceId": rid, "price": simPrice(rid), "quantity": missing})
	}
}

// needed is how much of something this player's research takes. The planned ship line is so long that only
// projects they could start now count, or they would gather for months ahead.
func (s *simulation) needed(b *simPlayer, rid catalog.ResourceID) int {
	return s.neededBy(b, rid, true)
}

// neededEver counts every project still to come, to decide what to keep.
func (s *simulation) neededEver(b *simPlayer, rid catalog.ResourceID) int {
	return s.neededBy(b, rid, false)
}

func (s *simulation) neededBy(b *simPlayer, rid catalog.ResourceID, soon bool) int {
	n, precursor := 0, 0
	for _, g := range b.kind.plan {
		if g.research == "" || s.owns(b, g) {
			continue
		}
		def := catalog.ResearchTree[g.research]
		if soon && plannedResearch[g.research] && slices.ContainsFunc(def.Requires, func(id catalog.ResearchID) bool { return !s.owns(b, project(id)) }) {
			continue
		}
		precursor += def.Data[catalog.ResourceDataPrecursor]
		if rid == catalog.ResourceRelic {
			n += def.CostRelics
		} else {
			n += def.Data[rid]
		}
	}
	if missing := precursor - b.has(catalog.ResourceDataPrecursor); rid == catalog.ResourceRelic && missing > 0 {
		per := catalog.Rules.Research.DataPerRelic
		n += (missing + per - 1) / per
	}
	return n
}

// gatherFor goes and gets research data a project is short of, if this player can afford the
// project and knows how. Mining brings in industrial data by itself.
func (s *simulation) gatherFor(b *simPlayer, id catalog.ResearchID) bool {
	def := catalog.ResearchTree[id]
	if b.ps.Player.Credits < def.CostCredits {
		return false
	}
	if b.has(catalog.ResourceDataPrecursor) < def.Data[catalog.ResourceDataPrecursor] && b.has(catalog.ResourceRelic) > def.CostRelics {
		s.do(b, "WITHDRAW_GOODS", map[string]any{"resourceId": catalog.ResourceRelic, "units": 1})
		return s.do(b, "STUDY_RELIC", nil)
	}
	if cores := catalog.ResourceHiveCore; b.has(cores) < def.Data[cores] {
		s.w.addDataLocked(b.ps, cores, 1, "world:nests")
		s.w.addDataLocked(b.ps, catalog.ResourceDataCombat, planCoreData, "world:nests")
		b.debt += planCoreHours * 3600
		return true
	}
	return b.has(catalog.ResourceData) < def.Data[catalog.ResourceData] && s.surveyTrip(b)
}

// surveyTrip scans the nearest core planet with scans left and drives a rover around it.
func (s *simulation) surveyTrip(b *simPlayer) bool {
	b.doing = "surveying"
	home, stats := s.w.stars[catalog.CoreHomeSystemID], s.w.computeStats(b.ps)
	for _, star := range s.coreByDistance() {
		if starDist(home, star) > stats.JumpRangeLY {
			break
		}
		for _, pl := range s.w.ensureSystem(star.ID).State.Planets {
			if rec := b.ps.PlanetRecords[pl.ID]; rec != nil && rec.Epoch == s.w.siteEpoch() && len(rec.Passes) > 0 {
				continue
			}
			if star.ID != b.ps.CurrentSystemID && !s.jump(b, star.ID) {
				return false
			}
			b.ps.Player.X, b.ps.Player.Y = math.Cos(pl.OrbitAngle)*pl.OrbitRadius, math.Sin(pl.OrbitAngle)*pl.OrbitRadius
			s.do(b, "SURVEY_PLANET", map[string]any{"planetId": pl.ID})
			for i := range s.w.planetLocked(pl.ID).profile.Passes {
				s.do(b, "SURVEY_PLANET", map[string]any{"planetId": pl.ID, "focus": []string{"signals", "minerals", "terrain"}[i%3], "sector": i / 3})
			}
			b.spend(simApproachSec + simPlayDelay*4 + simExpeditionSec)
			s.w.addDataLocked(b.ps, catalog.ResourceData, simExpeditionData, "world:sites")
			s.goHome(b)
			return true
		}
	}
	return false
}

func (s *simulation) coreByDistance() []catalog.StarSystemDef {
	home := s.w.stars[catalog.CoreHomeSystemID]
	stars := slices.DeleteFunc(slices.Clone(s.w.starList), func(st catalog.StarSystemDef) bool { return st.Security != catalog.SecurityCore })
	slices.SortFunc(stars, func(x, y catalog.StarSystemDef) int {
		return cmp.Or(cmp.Compare(starDist(home, x), starDist(home, y)), cmp.Compare(x.ID, y.ID))
	})
	return stars
}

// canInvest is true once the plan is finished, or while something other than credits holds
// up the next project and there is enough set aside to pay for it.
func (s *simulation) canInvest(b *simPlayer) bool {
	if b.goal >= len(b.kind.plan) {
		return true
	}
	if b.yard != nil && b.kind.plan[b.goal].big == b.yard.goal {
		return b.ps.Player.Credits > planFloorCredits // the ship is paid for
	}
	if _, built := crateOf(b.kind.plan[b.goal]); built {
		return b.ps.Player.Credits > planFloorCredits // it takes ore, not credits
	}
	def, ok := catalog.ResearchTree[b.kind.plan[b.goal].research]
	missing := max(0, s.needed(b, catalog.ResourceRelic)-b.has(catalog.ResourceRelic))
	return ok && b.ps.Player.Credits > 2*(def.CostCredits+int64(missing)*simRelicPrice)
}

func (s *simulation) canExplore(b *simPlayer) bool {
	return !slices.ContainsFunc(expeditionKit, func(g simGoal) bool { return !s.owns(b, g) })
}

// wants is true for explorers short of something found out there, or with a buyer waiting.
func (s *simulation) wants(b *simPlayer, rid catalog.ResourceID) bool {
	if !s.canExplore(b) {
		return false
	}
	enough := s.needed(b, rid) // and what can be sold on top, see offerSpare
	if rid != catalog.ResourceRelic {
		enough += 20
	}
	if s.opts.Plan != nil && b.has(rid) > enough {
		return false
	}
	return s.needed(b, rid) > b.has(rid) || slices.ContainsFunc(s.w.orders, func(o catalog.MarketOrder) bool {
		return o.Side == "buy" && o.ResourceID == rid && o.OwnerID != b.ps.ID && o.Remaining > 0
	})
}

func (s *simulation) wantsRelics(b *simPlayer) bool { return s.wants(b, catalog.ResourceRelic) }
func (s *simulation) wantsCombatData(b *simPlayer) bool {
	return s.wants(b, catalog.ResourceDataCombat)
}

// expedition finds a derelict worth opening or drones worth shooting, or scans somewhere new to look for one.
// It hops between systems, topping up on ice, and comes home the way it went.
func (s *simulation) expedition(b *simPlayer) bool {
	b.doing = "relics and drones"
	s.scan(b)
	relics, drones := s.wantsRelics(b), s.wantsCombatData(b)
	stats := s.w.computeStats(b.ps)
	route := s.routeTo(b, stats, func(id string) bool {
		return s.w.stars[id].Security != catalog.SecurityCore &&
			(relics && s.relicsIn(id) > 0 || drones && len(s.w.ensureSystem(id).State.Drones) > 0)
	})
	if route == nil {
		route = s.routeTo(b, stats, func(id string) bool { return !b.scanned[id] })
	}
	if route == nil {
		return false
	}
	for i, id := range route {
		if !s.jump(b, id) {
			route = route[:i]
			break
		}
		s.scan(b)
		s.refuelFromIce(b, stats)
	}
	if len(route) > 0 {
		inst := s.w.ensureSystem(b.ps.CurrentSystemID)
		for i := range inst.State.Derelicts {
			der := &inst.State.Derelicts[i]
			if der.Salvaged {
				continue
			}
			b.spend(simApproachSec + simFightSec)
			s.found += der.Loot[catalog.ResourceRelic]
			s.w.transferLootLocked(b.ps, stats, der.Loot)
			der.Salvaged, der.Loot = true, map[catalog.ResourceID]int{}
		}
		fought, found := map[[2]float64]bool{}, map[[2]float64]catalog.ResourceID{}
		inst.State.Drones = slices.DeleteFunc(inst.State.Drones, func(d catalog.DroneEntity) bool {
			if d.Loot[catalog.ResourceRelic] == 0 && !drones {
				return false
			}
			inst.bury(d)
			s.found += d.Loot[catalog.ResourceRelic]
			at := [2]float64{d.AnchorX, d.AnchorY}
			if !fought[at] { // a group is one fight, and leaves one wreck to search
				fought[at] = true
				b.spend(simApproachSec + simFightSec + catalog.Drones.Salvage.PartSec)
			}
			found[at] = betterPart(found[at], s.w.hiddenPart(inst.State.Star, &d))
			s.w.transferLootLocked(b.ps, stats, d.Loot)
			s.w.addDataLocked(b.ps, catalog.ResourceDataCombat, catalog.DroneTypes[d.Variant].Data, "world:salvage")
			return true
		})
		for _, part := range found {
			if part != "" {
				s.w.transferLootLocked(b.ps, stats, map[catalog.ResourceID]int{part: 1})
			}
		}
	}
	for i := len(route) - 2; i >= 0; i-- {
		if !s.jump(b, route[i]) {
			break
		}
		s.refuelFromIce(b, stats)
	}
	s.goHome(b)
	return len(route) > 0 // without credits for the relay toll they never left, and must earn some first
}

func (s *simulation) scan(b *simPlayer) {
	s.do(b, "SCAN_DEEP_SPACE", nil)
	b.scanned[b.ps.CurrentSystemID] = true
}

// routeTo is the shortest chain of jumps from home to a charted system that is wanted and
// survivable, through systems where the tank can be filled. It is nil if there is none.
func (s *simulation) routeTo(b *simPlayer, stats catalog.ComputedShipStats, wanted func(id string) bool) []string {
	return s.routeFrom(b, catalog.CoreHomeSystemID, stats, wanted)
}

func (s *simulation) routeFrom(b *simPlayer, start string, stats catalog.ComputedShipStats, wanted func(id string) bool) []string {
	dist, from, done := map[string]float64{start: 0}, map[string]string{}, map[string]bool{}
	edge := []string{start} // reached but not done, always few
	for len(edge) > 0 {
		n := 0
		for i, id := range edge {
			if dist[id] < dist[edge[n]] || dist[id] == dist[edge[n]] && id < edge[n] {
				n = i
			}
		}
		at := edge[n]
		edge = slices.Delete(edge, n, n+1)
		if at != start && wanted(at) {
			var route []string
			for id := at; id != start; id = from[id] {
				route = append(route, id)
			}
			slices.Reverse(route)
			return route
		}
		done[at] = true
		here := s.w.stars[at]
		s.w.starIndex.Near(here.X, here.Y, stats.JumpRangeLY, func(st catalog.StarSystemDef, leg float64) {
			if done[st.ID] || !b.ps.Charted[st.ID] || st.HazardLevel > stats.HazardRating+1 || s.iceIn(st.ID) < 0 ||
				float64(catalog.JumpFuelCost(leg, stats.FuelPerLY, here.ClusterID != st.ClusterID, false)) > stats.MaxFuel {
				return
			}
			d, seen := dist[st.ID]
			if !seen {
				edge = append(edge, st.ID)
			}
			if !seen || dist[at]+leg < d {
				dist[st.ID], from[st.ID] = dist[at]+leg, at
			}
		})
	}
	return nil
}

// system catches a belt up with the refill the server gives every system each 30 seconds.
func (s *simulation) system(id string) *SystemInstance {
	inst, cycle := s.w.ensureSystem(id), int(s.now/30)
	if inst.deep != nil && len(inst.deep.bySystem[id]) > 0 {
		s.w.placeDeepLocked(inst) // very rare ore grows back too
	}
	for i := s.refilled[id]; i < cycle; i++ {
		if _, full := universe.ReplenishSystemAsteroids(&inst.State, inst.untouchedBelt(), nil, i+1); full {
			break
		}
	}
	s.refilled[id] = cycle
	return inst
}

// iceIn is the index of a deuterium asteroid in the system, or -1.
func (s *simulation) iceIn(sysID string) int {
	return slices.IndexFunc(s.system(sysID).State.Asteroids, func(a catalog.AsteroidNode) bool {
		return a.ResourceID == catalog.ResourceDeuterium
	})
}

// refuelFromIce mines and refines ice where there is no station, to be sure of getting home.
func (s *simulation) refuelFromIce(b *simPlayer, stats catalog.ComputedShipStats) {
	need := int(math.Ceil((stats.MaxFuel - b.ps.Player.Fuel) / catalog.Rules.Services.DeuteriumFuelYield))
	for need > 0 {
		i := s.iceIn(b.ps.CurrentSystemID)
		units := min(need, s.w.cargoFitLocked(b.ps, catalog.ResourceDeuterium))
		if i < 0 || units <= 0 {
			return
		}
		inst := s.system(b.ps.CurrentSystemID)
		units = min(units, inst.State.Asteroids[i].Amount)
		b.spend(simApproachSec + float64(units)/stats.MiningYieldPerSec)
		s.w.mineAsteroidLocked(b.ps, inst, i, units)
		s.do(b, "REFINE_DEUTERIUM", map[string]any{"units": units})
		need -= units
	}
}

func starDist(a, b catalog.StarSystemDef) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

func (s *simulation) relicsIn(sysID string) int {
	return universe.RelicsIn(&s.w.ensureSystem(sysID).State)
}

func (s *simulation) relicsLeft() int {
	n := 0
	for _, st := range s.w.starList {
		n += s.relicsIn(st.ID)
	}
	return n
}

func (s *simulation) jump(b *simPlayer, to string) bool {
	if b.docked() {
		s.do(b, "UNDOCK", nil)
	}
	if !s.do(b, "JUMP_SYSTEM", map[string]any{"targetSystemId": to}) {
		return false
	}
	s.w.enterJumpTransitLocked(b.ps)
	if b.ps.Player.JumpTransit == nil {
		return false
	}
	b.spend(catalog.Rules.Travel.SpoolSec + b.ps.Player.JumpTransit.Duration)
	s.w.completeTransitArrivalLocked(b.ps)
	return true
}

func (s *simulation) goHome(b *simPlayer) {
	if b.ps.CurrentSystemID != catalog.CoreHomeSystemID && !s.jump(b, catalog.CoreHomeSystemID) {
		// Out of fuel: refine any ice aboard, or wait for a tow.
		if !s.do(b, "REFINE_DEUTERIUM", map[string]any{"units": 100}) {
			b.spend(600)
			b.ps.CurrentSystemID = catalog.CoreHomeSystemID
		}
		return
	}
	b.spend(simApproachSec)
	b.dock()
}

// mineTrip fills the hold from the best belt in reach and brings it home.
func (s *simulation) mineTrip(b *simPlayer) {
	b.doing = "mining to sell and for data"
	sys := s.bestBelt(b)
	if sys == "" {
		b.spend(30)
		return
	}
	if sys != b.ps.CurrentSystemID && !s.jump(b, sys) {
		b.spend(30)
		return
	}
	if b.docked() {
		s.do(b, "UNDOCK", nil)
	}
	stats := s.w.computeStats(b.ps)
	inst := s.system(sys)
	for {
		best, value := -1, 0.0
		for i, a := range inst.State.Asteroids {
			units := min(a.Amount, s.w.cargoFitLocked(b.ps, a.ResourceID))
			v := s.homePrice(a.ResourceID) * float64(units) / (simApproachSec + float64(units)/stats.MiningYieldPerSec)
			if units > 0 && v > value {
				best, value = i, v
			}
		}
		if best < 0 {
			break
		}
		a := inst.State.Asteroids[best]
		units := min(a.Amount, s.w.cargoFitLocked(b.ps, a.ResourceID))
		b.spend(simApproachSec + float64(units)/stats.MiningYieldPerSec)
		// A little at a time, as a laser does, so research data gets into the hold along the way.
		for id := a.ID; units > 0; units -= simLaserUnits {
			i := slices.IndexFunc(inst.State.Asteroids, func(x catalog.AsteroidNode) bool { return x.ID == id })
			if n := min(units, simLaserUnits, s.w.cargoFitLocked(b.ps, a.ResourceID)); i >= 0 && n > 0 {
				s.w.mineAsteroidLocked(b.ps, inst, i, n)
			}
		}
	}
	s.goHome(b)
}

func (s *simulation) homePrice(rid catalog.ResourceID) float64 {
	return float64(s.w.quoteLocked(catalog.CoreHomeSystemID, rid).SellPrice)
}

// bestBelt is the core system whose ore is worth most per hold, preferring home.
func (s *simulation) bestBelt(b *simPlayer) string {
	stats := s.w.computeStats(b.ps)
	home := s.w.stars[catalog.CoreHomeSystemID]
	best, value := "", 0.0
	for _, star := range s.w.starList {
		if star.Security != catalog.SecurityCore || starDist(home, star) > stats.JumpRangeLY {
			continue
		}
		total, ore := 0.0, 0.0
		for _, a := range s.system(star.ID).State.Asteroids {
			total += float64(a.Amount) * s.homePrice(a.ResourceID)
			ore += float64(a.Amount)
		}
		if ore == 0 {
			continue
		}
		hold := math.Min(ore, stats.CargoCapacity)
		sec := hold/stats.MiningYieldPerSec + 3*simApproachSec
		if star.ID != home.ID {
			sec += 2 * (catalog.Rules.Travel.SpoolSec + float64(catalog.ComputeJumpDurationSec(starDist(home, star), false, false)))
		}
		if v := hold * total / ore / sec; v > value || (v == value && star.ID < best) {
			best, value = star.ID, v
		}
	}
	return best
}

func (s *simulation) commission(b *simPlayer, role catalog.AutomatedShipRole, target string, rid catalog.ResourceID) bool {
	return len(b.ps.FleetShips) < s.opts.FleetSize && s.do(b, "COMMISSION_FLEET_SHIP", map[string]any{
		"role": role, "homeSystemId": catalog.CoreHomeSystemID, "targetSystemId": target, "resourceId": rid})
}

// buyMiner puts another AI miner on the home system's deposit with the most value per miner.
func (s *simulation) buyMiner(b *simPlayer) bool {
	best, value := catalog.ResourceID(""), 0.0
	for _, rid := range catalog.ResourceOrder {
		r := s.w.reserveLocked(catalog.CoreHomeSystemID, rid)
		if r == nil {
			continue
		}
		miners := 1
		for _, other := range s.players {
			for _, f := range other.ps.FleetShips {
				if f.Role == catalog.RoleMiner && f.ResourceID == rid {
					miners++
				}
			}
		}
		if v := r.Max * s.homePrice(rid) / float64(miners); v > value {
			best, value = rid, v
		}
	}
	if best != "" && s.commission(b, catalog.RoleMiner, catalog.CoreHomeSystemID, best) {
		return true
	}
	// With a full fleet and nothing left on their list, pilots found colonies.
	return s.opts.Plan == nil && b.goal >= len(b.kind.plan) && !(s.opts.Stop && b.kind.name == "idle owner") && s.growColonies(b)
}

// growColonies builds outposts across the core, settles and upgrades them, and answers what
// their people ask.
func (s *simulation) growColonies(b *simPlayer) bool {
	// Colonies come first, so save up for them once there is an outpost to settle.
	settles := s.opts.Plan == nil // planned colonies are separate, see expand
	if n := len(b.ps.Outposts); settles && n > b.settled && s.canSettle(b, &b.ps.Outposts[n-1]) &&
		b.ps.Player.Credits < s.w.foundingCostLocked(b.ps, &b.ps.Outposts[n-1]) {
		return false
	}
	for i := range b.ps.Outposts {
		op := &b.ps.Outposts[i]
		if op.Event != nil {
			b.spend(20)
			if !s.do(b, "RESOLVE_COLONY_EVENT", map[string]any{"outpostId": op.ID, "choice": 0}) {
				s.do(b, "RESOLVE_COLONY_EVENT", map[string]any{"outpostId": op.ID, "choice": catalog.ColonyEvents[op.Event.ID].Safe})
			}
		}
		s.govern(b, op, i)
		if settles && op.Tier != catalog.OutpostTierColony && s.settle(b, op) {
			return true
		}
		for _, track := range []catalog.OutpostUpgradeTrack{catalog.UpgradeExtractor, catalog.UpgradeDefense, catalog.UpgradeRefinery} {
			if s.do(b, "UPGRADE_OUTPOST", map[string]any{"outpostId": op.ID, "upgrade": track}) {
				return true
			}
		}
	}
	if s.mendRaided(b) || s.growTown(b) {
		return true
	}
	// More outposts than are free cost more than they dig, so they are only for the next colony.
	if settles && (b.wish != nil || len(b.ps.Outposts) > b.settled || !s.wantsColony(b)) {
		return false
	}
	if settles && !slices.ContainsFunc(s.placesToBuild(b), func(star catalog.StarSystemDef) bool { return s.w.roomForColonyLocked(b.ps, star.ID) == "" }) {
		return s.scout(b)
	}
	return s.deployOutpost(b)
}

// govern keeps the first colonies in the pilot's own hand, which pays extra, and gives the others
// a Tycoon or else a Steward, who may run others already. It says what each is for, and holds the councils that
// are due.
func (s *simulation) govern(b *simPlayer, op *catalog.OutpostState, at int) {
	if op.Tier != catalog.OutpostTierColony {
		return
	}
	if op.Governor == nil && colonyPlace(b.ps, at) >= catalog.Rules.Colony.FreeCount {
		_ = s.do(b, "APPOINT_GOVERNOR", map[string]any{"outpostId": op.ID, "governor": "tycoon"}) || s.share(b, op) ||
			s.do(b, "APPOINT_GOVERNOR", map[string]any{"outpostId": op.ID, "governor": "steward"})
	}
	if op.Speciality == "" && op.Stage >= catalog.Colonies.Speciality.Stage && hasResearch(b.ps, catalog.Colonies.Speciality.Research) {
		// Whatever it makes most of already, in credits.
		ore := 0.0
		for rid, perHour := range op.Works.Mines {
			ore += perHour * s.homePrice(rid)
		}
		best := "mining"
		if planet.Wages(op, s.w.planetLocked(op.PlanetID).profile) > ore {
			best = "trade"
		}
		s.do(b, "SET_SPECIALITY", map[string]any{"outpostId": op.ID, "speciality": best})
	}
	if op.Governor == nil || len(op.Governor.Agenda) == 0 {
		return
	}
	b.spend(30)
	first, free := make([]int, len(op.Governor.Agenda)), make([]int, len(op.Governor.Agenda))
	for i, id := range op.Governor.Agenda {
		free[i] = slices.IndexFunc(catalog.Councils[id].Choices, func(c catalog.CouncilChoice) bool { return c.Credits == 0 && c.Ore == 0 })
	}
	if !s.do(b, "HOLD_COUNCIL", map[string]any{"outpostId": op.ID, "choices": first}) {
		s.do(b, "HOLD_COUNCIL", map[string]any{"outpostId": op.ID, "choices": free})
	}
}

// share lets a governor who runs other colonies of the pilot run this one too.
func (s *simulation) share(b *simPlayer, op *catalog.OutpostState) bool {
	for i := range b.ps.Outposts {
		home := &b.ps.Outposts[i]
		if g := home.Governor; g != nil && g.Home == "" && catalog.GovernorTypes[g.Type].Runs > 1 &&
			s.do(b, "JOIN_GOVERNOR", map[string]any{"outpostId": op.ID, "home": home.ID}) {
			return true
		}
	}
	return false
}

// wantsColony is false once administration would take more than half of what a pilot can sell in a day.
func (s *simulation) wantsColony(b *simPlayer) bool {
	most, perHour := s.w.allowanceLocked()
	costs := s.w.holdingCostsLocked(b.ps)
	return (costs.Administration+costs.NextColony)*(b.kind.hoursPerDay+catalog.Rules.Player.OfflineHours) < (most+perHour*b.kind.hoursPerDay)/2
}

// settles is true for pilots who only build where they can found a colony.
func (s *simulation) settles(b *simPlayer) bool {
	return b.kind.name == "builder" || b.goal >= len(b.kind.plan)
}

func (s *simulation) canSettle(b *simPlayer, op *catalog.OutpostState) bool {
	return op.Tier != catalog.OutpostTierColony && s.wantsColony(b) && s.w.roomForColonyLocked(b.ps, op.SystemID) == ""
}

// scout charts systems further out, to find a place for the next colony along the relays.
func (s *simulation) scout(b *simPlayer) bool {
	stats := s.w.computeStats(b.ps)
	if s.now < b.scoutAgain || s.broke(b) || b.ps.Player.Fuel < 0.95*stats.MaxFuel {
		return false
	}
	route := s.routeTo(b, stats, func(id string) bool { return !b.scanned[id] })
	if route == nil {
		b.scoutAgain = s.now + simDaySec
		return false
	}
	b.doing = "scouting"
	for i, id := range route {
		if !s.jump(b, id) {
			route = route[:i]
			break
		}
		s.scan(b)
		s.refuelFromIce(b, stats)
	}
	for i := len(route) - 2; i >= 0; i-- {
		if !s.jump(b, route[i]) {
			break
		}
		s.refuelFromIce(b, stats)
	}
	s.goHome(b)
	return len(route) > 0
}

// placesToBuild are the core systems, and those that pilots know along the relays, nearest first.
func (s *simulation) placesToBuild(b *simPlayer) []catalog.StarSystemDef {
	out := s.coreByDistance()
	if b.settled == 0 {
		return out
	}
	var far []catalog.StarSystemDef
	for id := range s.w.relayNetworkLocked(b.ps.ID) {
		if star := s.w.stars[id]; star.Security == catalog.SecurityDeepVoid && b.ps.knows(id) {
			far = append(far, star)
		}
	}
	slices.SortFunc(far, func(x, y catalog.StarSystemDef) int { return cmp.Compare(x.DistanceLY, y.DistanceLY) })
	return append(far, out...)
}

// settle scans an outpost's planet, explores part of it and founds a colony on the best spot found.
func (s *simulation) settle(b *simPlayer, op *catalog.OutpostState) bool {
	if !hasResearch(b.ps, catalog.ResearchColonyHabitats) || b.ps.Player.Credits < s.w.foundingCostLocked(b.ps, op) || !s.canSettle(b, op) {
		return false
	}
	if op.SystemID != b.ps.CurrentSystemID && !s.jump(b, op.SystemID) {
		return false
	}
	defer func() {
		if op.SystemID != catalog.CoreHomeSystemID {
			s.goHome(b)
		}
	}()
	for _, pl := range s.w.ensureSystem(op.SystemID).State.Planets {
		if pl.ID == op.PlanetID {
			b.ps.Player.X, b.ps.Player.Y = math.Cos(pl.OrbitAngle)*pl.OrbitRadius, math.Sin(pl.OrbitAngle)*pl.OrbitRadius
		}
	}
	s.do(b, "SURVEY_PLANET", map[string]any{"planetId": op.PlanetID})
	ground := s.w.surfaceLocked(s.w.planetLocked(op.PlanetID))
	for range 6 { // a few landings before giving up on a crowded planet
		hex := s.rng.Intn(len(ground.Terrain))
		if !s.do(b, "START_EXPEDITION", map[string]any{"planetId": op.PlanetID, "hex": hex}) {
			continue
		}
		b.spend(simExpeditionSec)
		s.do(b, "END_EXPEDITION", nil)
		best, value := -1, 0
		for _, h := range planet.Within(hex, 1, ground.Width, ground.Height) {
			worth := planet.GroundGrowth(ground, h)
			for _, near := range planet.Within(h, 2, ground.Width, ground.Height) {
				worth += 20 * ground.Deposits[near].Size
			}
			if worth > value {
				best, value = h, worth
			}
		}
		if s.do(b, "FOUND_SETTLEMENT", map[string]any{"outpostId": op.ID, "hex": best}) {
			b.settled++
			s.do(b, "SET_DELIVERY", map[string]any{"outpostId": op.ID, "own": true, "buy": true, "keep": 10000})
			return true
		}
	}
	return false
}

// deployOutpost flies to the nearest core planet this player has not built on.
func (s *simulation) deployOutpost(b *simPlayer) bool {
	if !hasResearch(b.ps, catalog.ResearchOutpostAutomation) || b.ps.Player.Credits < catalog.OutpostDeployCost(catalog.SecurityCore) {
		return false
	}
	if s.opts.Plan != nil && len(b.ps.Outposts) >= planMaxOutposts {
		return false
	}
	for _, star := range s.placesToBuild(b) {
		if s.opts.Plan == nil && s.settles(b) && s.w.roomForColonyLocked(b.ps, star.ID) != "" {
			continue
		}
		for _, pl := range s.w.ensureSystem(star.ID).State.Planets {
			if slices.ContainsFunc(b.ps.Outposts, func(o catalog.OutpostState) bool { return o.PlanetID == pl.ID }) {
				continue
			}
			if star.ID != b.ps.CurrentSystemID && !s.jump(b, star.ID) {
				return false
			}
			ok := s.do(b, "DEPLOY_OUTPOST", map[string]any{"planetId": pl.ID})
			if star.ID != catalog.CoreHomeSystemID {
				s.goHome(b)
			}
			return ok
		}
	}
	return false
}

// buyHaulRoute pairs an outpost with a hauler to empty it, then falls back to miners.
func (s *simulation) buyHaulRoute(b *simPlayer) bool {
	served := map[string]bool{}
	for _, f := range b.ps.FleetShips {
		if f.Role == catalog.RoleHauler {
			served[f.TargetSystemID] = true
		}
	}
	for _, op := range b.ps.Outposts {
		if !served[op.SystemID] {
			return s.commission(b, catalog.RoleHauler, op.SystemID, op.PrimaryResource)
		}
	}
	if len(b.ps.Outposts) < catalog.Rules.Outpost.FreeCount {
		return s.deployOutpost(b)
	}
	return s.buyMiner(b)
}

func (s *simulation) month(last int) SimMonth {
	flows := make([][]store.CreditFlow, simMonth)
	for i := range flows {
		for _, f := range s.ledger.days[last-i] {
			flows[i] = append(flows[i], *f)
		}
	}
	rep := sumFlows(make([]string, simMonth), flows)
	m := SimMonth{Created: rep.Created, Destroyed: rep.Destroyed, Held: map[string]int64{}}
	for _, b := range s.players {
		m.Held[b.kind.name] += b.ps.Player.Credits
	}
	return m
}

func (s *simulation) finish(res *SimulateResult) {
	dates := make([]string, len(s.ledger.days))
	flows := make([][]store.CreditFlow, len(s.ledger.days))
	for i, day := range s.ledger.days {
		dates[i] = fmt.Sprintf("Day %d", i+1)
		for _, f := range day {
			flows[i] = append(flows[i], *f)
		}
	}
	res.Report = sumFlows(dates, flows)
	s.w.addWalletsLocked(&res.Report)
	starting := catalog.Rules.Player.StarterCredits * int64(len(s.players))
	res.Unexplained = res.Report.Supply - starting - res.Report.TotalCreated() + res.Report.TotalDestroyed()
	res.RelicsLeft, res.RelicsFound = s.relicsLeft(), s.found
	wallets := map[string][]int64{}
	for _, b := range s.players {
		if s.opts.Plan != nil {
			res.Pilots = append(res.Pilots, SimPilot{Aim: b.aim.letter, Kind: b.kind.name, Hours: b.playedSec / 3600, Daily: b.daily, Reached: b.reached, Spent: b.spent,
				Colonies: len(b.colonies), Cities: b.stageCount(stageCity), Lost: b.lost})
		}
		if b.driveMinutes > 0 {
			res.DriveMinutes = append(res.DriveMinutes, b.driveMinutes)
		}
		if b.meridianHours > 0 {
			res.MeridianHours = append(res.MeridianHours, b.meridianHours)
		}
		if b.meridianHours > 0 && b.drive3Hours > 0 {
			res.Drive3Hours = append(res.Drive3Hours, b.drive3Hours-b.meridianHours)
		}
		since := b.drive3Hours
		for i, h := range b.wardHours {
			if h > 0 && since > 0 {
				res.WardHours[i] = append(res.WardHours[i], h-since)
			}
			since = h
		}
		wallets[b.kind.name] = append(wallets[b.kind.name], b.ps.Player.Credits)
	}
	slices.Sort(res.DriveMinutes)
	slices.Sort(res.MeridianHours)
	slices.Sort(res.Drive3Hours)
	slices.Sort(res.WardHours[0])
	slices.Sort(res.WardHours[1])
	for kind, list := range wallets {
		slices.Sort(list)
		res.Wealth = append(res.Wealth, SimWealth{kind, len(list), list[len(list)/2]})
	}
	slices.SortFunc(res.Wealth, func(a, b SimWealth) int { return cmp.Compare(b.MedianCredits, a.MedianCredits) })
}

// WeeklyGrowth is how much credits grew over the last week, or 0 before there are two weeks.
func (r *SimulateResult) WeeklyGrowth() (float64, bool) {
	n := len(r.Days)
	if n < 14 {
		return 0, false
	}
	before := r.Days[n-8].Supply
	return float64(r.Days[n-1].Supply-before) / math.Max(1, float64(before)), true
}

// Print compares the outcome with the targets in docs/plans/economy.md.
func (r *SimulateResult) Print(out io.Writer) {
	rep := r.Report
	stop := ""
	if r.Options.Stop {
		stop = ", idle owners stop spending"
		if r.Options.Monuments {
			stop = ", idle owners only buy monuments"
		}
	}
	fmt.Fprintf(out, "%d players for %d days, up to %d AI ships each%s\n\n", r.Options.Players, r.Options.Days, r.Options.FleetSize, stop)
	table(out, func(p func(cells ...string)) {
		p("Measure", "Result", "Target", "")
		row := func(name, got, target string, ok bool) {
			verdict := "MISS"
			if ok {
				verdict = "ok"
			}
			p(name, got, target, verdict)
		}
		if g, ok := r.WeeklyGrowth(); ok {
			row("Growth in credits, last week", percent(g), "under 5%", g < 0.05)
		}
		if g, ok := r.MonthlyGrowth(); ok {
			row("Growth a week, over 28 days", fmt.Sprintf("%.1f%%", g*100), "under 5%", g < 0.05)
		}
		sunk := share(rep.TotalDestroyed(), rep.TotalCreated())
		row("Credits destroyed vs created", percent(sunk), "70-100%", sunk >= 0.7 && sunk <= 1)
		if r.Options.Players >= 20 {
			row("Trade between players", percent(rep.PlayerTradeShare()), "over 60%", rep.PlayerTradeShare() > 0.6)
		}
		if r.Options.Players >= 10 {
			row("Held by richest 10%", percent(rep.TopTenth), "under 50%", rep.TopTenth < 0.5)
		}
		if n := len(r.DriveMinutes); n > 0 {
			m := r.DriveMinutes[n/2]
			row("Playing time to a tier 2 drive", fmt.Sprintf("%.0f min", m), "45-90 min", m >= 45 && m <= 90)
		} else {
			row("Playing time to a tier 2 drive", "never", "45-90 min", false)
		}
		if n := len(r.MeridianHours); n > 0 {
			h := math.Round(r.MeridianHours[n/2]*10) / 10
			row("Playing time to a Meridian", fmt.Sprintf("%.1f h", h), "8-12 h", h >= 8 && h <= 12)
		}
		if n := len(r.Drive3Hours); n > 0 {
			h := math.Round(r.Drive3Hours[n/2]*10) / 10
			row("From there to a tier 3 drive", fmt.Sprintf("%.1f h", h), "4-6 h", h >= 4 && h <= 6)
		}
		for i, step := range []struct {
			name     string
			from, to float64
		}{{"From there to a Voidglass Ward", 8, 15}, {"From there to a Neutronium Ward", 15, 25}} {
			if n := len(r.WardHours[i]); n > 0 {
				h := math.Round(r.WardHours[i][n/2]*10) / 10
				row(fmt.Sprintf("%s (%d pilots)", step.name, n), fmt.Sprintf("%.1f h", h), fmt.Sprintf("%.0f-%.0f h", step.from, step.to), h >= step.from && h <= step.to)
			}
		}
	})
	fmt.Fprintln(out)
	table(out, func(p func(cells ...string)) {
		end := r.Days[len(r.Days)-1]
		p("Credits in the game", commas(rep.Supply))
		p("Exchange allowance", fmt.Sprintf("%d%% of normal", end.Allowance))
		p("Relics left to find", fmt.Sprintf("%d of %d", r.RelicsLeft, r.RelicsAtStart))
		p("Relics found", fmt.Sprint(r.RelicsFound))
		p("projects per player", fmt.Sprintf("%.1f of %d", float64(end.Research)/float64(r.Options.Players), len(catalog.ResearchTree)))
		p("AI ships / colonies", fmt.Sprintf("%d / %d, %d of them cities, %d with a Spaceport", end.FleetShips, end.Colonies, end.Cities, end.Ports))
		for _, w := range r.Wealth {
			p("Median "+w.Kind, commas(w.MedianCredits)+" cr", fmt.Sprintf("(%d)", w.Players))
		}
		for i, t := range rep.Created {
			if i == 5 {
				break
			}
			p("From "+reasonName(t.Reason), commas(t.Credits), percent(share(t.Credits, rep.TotalCreated())))
		}
		for i, t := range rep.Destroyed {
			if i == 5 {
				break
			}
			p("Spent on "+reasonName(t.Reason), commas(t.Credits), percent(share(t.Credits, rep.TotalDestroyed())))
		}
	})
	r.printMonths(out)
	if r.Unexplained != 0 {
		fmt.Fprintf(out, "\nWARNING: %s credits changed hands without a ledger entry.\n", commas(r.Unexplained))
	}
}

// printMonths shows what brought in and took out credits in each 28 days, for each pilot and day.
func (r *SimulateResult) printMonths(out io.Writer) {
	if len(r.Months) == 0 {
		return
	}
	each := int64(simMonth * r.Options.Players)
	rows := func(p func(...string), sign string, pick func(SimMonth) []ReasonTotal) {
		totals := map[string][]int64{}
		for i, m := range r.Months {
			for _, t := range pick(m) {
				if totals[t.Reason] == nil {
					totals[t.Reason] = make([]int64, len(r.Months))
				}
				totals[t.Reason][i] = t.Credits / each
			}
		}
		most := func(reason string) int64 { return slices.Max(totals[reason]) }
		order := slices.SortedFunc(maps.Keys(totals), func(a, b string) int { return cmp.Or(cmp.Compare(most(b), most(a)), cmp.Compare(a, b)) })
		for _, reason := range order {
			if most(reason) < 50 {
				continue
			}
			cells := []string{sign + " " + reasonName(reason)}
			for _, n := range totals[reason] {
				cells = append(cells, commas(n))
			}
			p(cells...)
		}
	}
	fmt.Fprintln(out, "\nCredits for each pilot and day, by month")
	table(out, func(p func(cells ...string)) {
		head := []string{"Up to day"}
		for i := range r.Months {
			head = append(head, fmt.Sprint(r.Options.Days-simMonth*(len(r.Months)-1-i)))
		}
		p(head...)
		rows(p, "+", func(m SimMonth) []ReasonTotal { return m.Created })
		rows(p, "-", func(m SimMonth) []ReasonTotal { return m.Destroyed })
		for _, kind := range slices.Sorted(maps.Keys(r.Months[0].Held)) {
			cells := []string{"Held by every " + kind + " together"}
			for _, m := range r.Months {
				cells = append(cells, commas(m.Held[kind]))
			}
			p(cells...)
		}
	})
}

// simStore keeps the ledger totals and discards everything else.
type simStore struct {
	store.Store
	day  int
	days []map[string]*store.CreditFlow
}

func (s *simStore) Atomically(_ context.Context, fn func(store.Store) error) error { return fn(s) }

func (s *simStore) RecordLedgerTx(_ context.Context, _, reason string, entries []store.LedgerEntry, _ int64) error {
	if err := store.ValidateLedgerBatch(entries); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Asset != "credits" {
			continue
		}
		f := s.days[s.day][reason]
		if f == nil {
			f = &store.CreditFlow{Reason: reason}
			s.days[s.day][reason] = f
		}
		switch {
		case len(e.Account) > 4 && e.Account[:4] == "npc:":
			f.Created += e.Debit
			f.Destroyed += e.Credit
		case len(e.Account) > 7 && e.Account[:7] == "player:":
			f.ToPlayers += e.Credit
		}
	}
	return nil
}

func (s *simStore) SavePlayerState(context.Context, string, string, string, string, int64, ...store.PlayerPart) error {
	return nil
}
func (s *simStore) LoadPlayerParts(context.Context) ([]store.PlayerPart, error)        { return nil, nil }
func (s *simStore) SaveSystemDelta(context.Context, string, string, int64) error       { return nil }
func (s *simStore) SaveMarketOrder(context.Context, catalog.MarketOrder, string) error { return nil }
func (s *simStore) SaveSharedStructure(context.Context, catalog.SharedModularStructure, string) error {
	return nil
}
func (s *simStore) RecordDiscovery(context.Context, catalog.SystemDiscovery) (bool, error) {
	return true, nil
}
func (s *simStore) ListPlayers(context.Context) ([]store.PlayerRecord, error)      { return nil, nil }
func (s *simStore) LoadAllSystemDeltas(context.Context) (map[string]string, error) { return nil, nil }
func (s *simStore) LoadDiscoveries(context.Context) (map[string]catalog.SystemDiscovery, error) {
	return map[string]catalog.SystemDiscovery{}, nil
}
func (s *simStore) LoadSharedStructures(context.Context) ([]catalog.SharedModularStructure, error) {
	return nil, nil
}
func (s *simStore) LoadOpenMarketOrders(context.Context) ([]catalog.MarketOrder, error) {
	return nil, nil
}
func (s *simStore) SaveWorldState(context.Context, string, string) error   { return nil }
func (s *simStore) LoadWorldState(context.Context, string) (string, error) { return "", nil }
func (s *simStore) SaveTradeDay(context.Context, store.TradeDayRow) error  { return nil }
func (s *simStore) LoadTradeDays(context.Context, int64) ([]store.TradeDayRow, error) {
	return nil, nil
}
func (s *simStore) LoadContracts(context.Context) ([]catalog.ContractItem, error) { return nil, nil }
func (s *simStore) LoadBPCs(context.Context) (map[string][]catalog.BlueprintCopy, error) {
	return map[string][]catalog.BlueprintCopy{}, nil
}
func (s *simStore) LoadReports(context.Context) ([]store.Report, error) { return nil, nil }
func (s *simStore) PruneChat(context.Context, int64) error              { return nil }
func (s *simStore) LoadRecentChat(context.Context, int) ([]catalog.ChatMessage, error) {
	return nil, nil
}
