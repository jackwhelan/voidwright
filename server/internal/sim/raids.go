package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Drone raids on what pilots hold outside the Core. A raid only ever takes ore and slows work for a
// while. Enough defence points, or pilots who fight it off, keep a holding safe.

const raidSalt int32 = 20717

// raidState is saved with its pilot.
type raidState struct {
	Clock   float64              `json:"clock,omitempty"`   // seconds until the next warning, at full speed
	Number  int                  `json:"number,omitempty"`  // raids so far. The first takes nothing.
	Away    int                  `json:"away,omitempty"`    // raids in this absence
	Last    string               `json:"last,omitempty"`    // holding ID of the last target
	Unkept  map[string]float64   `json:"unkept,omitempty"`  // by holding, seconds since its defences were looked after
	Warned  map[string]bool      `json:"warned,omitempty"`  // systems whose owner knows that they are about to be unsafe
	Peace   float64              `json:"peace,omitempty"`   // seconds without raids, from helping to beat a stronghold
	PaidDay int64                `json:"paidDay,omitempty"` // the day after the one they were last paid on
	SafeDay int64                `json:"safeDay,omitempty"` // the same for the share their defences earned
	SafeHaz int                  `json:"safeHaz,omitempty"` // hazard of the raid that earned it
	Now     *raid                `json:"now,omitempty"`
	Reports []catalog.RaidReport `json:"reports,omitempty"` // newest first

	kept     map[string]float64 // by colony, for how many more seconds its governor looks after its defences
	points   map[string]int     // by holding, what its defences were worth at full strength a moment ago
	keptWait float64            // until that is worked out again
}

type raid struct {
	ID         string             `json:"id"`
	HoldingID  string             `json:"holdingId"`
	Name       string             `json:"name"`
	PlaceID    string             `json:"placeId"`
	SystemID   string             `json:"systemId"`
	Number     int                `json:"number"`
	Hazard     int                `json:"hazard"`
	Free       bool               `json:"free,omitempty"`
	Arrived    bool               `json:"arrived,omitempty"`
	SecLeft    float64            `json:"secLeft"`           // of the warning, then of the fight
	Empty      float64            `json:"empty,omitempty"`   // seconds without a pilot since it arrived
	Wave       int                `json:"-"`                 // the last that came
	Cleared    int                `json:"cleared,omitempty"` // waves destroyed
	NextWaveIn float64            `json:"-"`
	Shot       float64            `json:"-"`                // seconds of fire that the place took from drones
	Down       int                `json:"-"`                // turrets and shields shot down. They are back after the fight.
	Damage     map[string]float64 `json:"damage,omitempty"` // by pilot
	Heard      map[string]bool    `json:"heard,omitempty"`  // pilots called to help
}

// restFromRaidsLocked keeps raids away from a pilot who has just come back. A connection that was only lost for a
// moment doesn't count, or raids could be put off for ever.
func (w *World) restFromRaidsLocked(ps *PlayerSession) {
	least, s := catalog.Encounters.Raid.LoginMin*60, &ps.Raids
	if s.Clock > 0 && ps.OfflineSec >= least {
		s.Clock = math.Max(s.Clock, least*raidRate(len(w.raidableLocked(ps))))
	}
}

func (r *raid) level() catalog.RaidLevel { return catalog.Encounters.Raid.Levels[r.Hazard-1] }

// raidNeed is the defence points that keep what a pilot owns safe from a raid of a hazard level.
func raidNeed(owner *PlayerSession, hazard int, left float64) int {
	return int(math.Ceil(float64(catalog.Encounters.Raid.Levels[hazard-1].Strength)*left*owner.effect("raidStrength") - 1e-9))
}

// strength is what is left of a raid. Each wave destroyed takes its share.
func (r *raid) strength(owner *PlayerSession) int {
	waves := len(r.level().Waves)
	return raidNeed(owner, r.Hazard, float64(max(0, waves-r.Cleared))/float64(waves))
}

func (r *raid) beaten() bool { return r.Cleared >= len(r.level().Waves) }

// loss is what a raid does to a holding defended by some points, or nil if they drive it off.
func (r *raid) loss(owner *PlayerSession, points int) *catalog.RaidLoss {
	rules, need := &catalog.Encounters.Raid, r.strength(owner)
	switch {
	case points >= need || r.beaten():
		return nil
	case points*2 >= need:
		return &rules.Light
	}
	return &rules.Heavy
}

// holding is an outpost, colony or station of a pilot.
type holding struct {
	id, name, placeID, sysID string
	levels                   int
	storage                  map[catalog.ResourceID]int
	damage                   *catalog.RaidDamage
	op                       *catalog.OutpostState
	st                       *catalog.SharedModularStructure
}

func outpostHolding(op *catalog.OutpostState) holding {
	h := holding{id: op.ID, name: op.PlanetName, placeID: op.PlanetID, sysID: op.SystemID, storage: op.Storage, damage: &op.Raided, op: op,
		levels: op.ExtractorLevel + op.RefineryLevel + op.DefenseLevel}
	if op.Tier == catalog.OutpostTierColony {
		h.levels = op.Works.Levels
	}
	return h
}

func stationHolding(st *catalog.SharedModularStructure) holding {
	return holding{id: st.ID, name: st.Name, placeID: st.ID, sysID: st.SystemID, storage: st.Storage, damage: &st.Raided, st: st, levels: len(st.Grid)}
}

// raidableLocked are a pilot's holdings outside the Core.
func (w *World) raidableLocked(ps *PlayerSession) (out []holding) {
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; w.stars[op.SystemID].Security != catalog.SecurityCore {
			out = append(out, outpostHolding(op))
		}
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.OwnerID == ps.ID && w.stars[st.SystemID].Security != catalog.SecurityCore {
			out = append(out, stationHolding(st))
		}
	}
	return out
}

// raidRate is how fast the raid clock of a pilot with some places runs while they play. More places draw more raids.
func raidRate(places int) float64 {
	rules := &catalog.Encounters.Raid
	return float64(min(rules.MostRaids, max(1, (places+rules.PerPlaces-1)/rules.PerPlaces)))
}

func (w *World) canBeRaidedLocked(ps *PlayerSession) bool {
	return slices.ContainsFunc(ps.Outposts, func(op catalog.OutpostState) bool { return w.stars[op.SystemID].Security != catalog.SecurityCore }) ||
		slices.ContainsFunc(w.sharedStructures, func(st catalog.SharedModularStructure) bool {
			return st.OwnerID == ps.ID && w.stars[st.SystemID].Security != catalog.SecurityCore
		})
}

func (w *World) holdingLocked(ps *PlayerSession, id string) *holding {
	if op := ps.outpost(id); op != nil {
		h := outpostHolding(op)
		return &h
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.ID == id && st.OwnerID == ps.ID {
			h := stationHolding(st)
			return &h
		}
	}
	return nil
}

// guard is what one place, or the escorts of a system, adds to the defences of its system.
type guard struct {
	id     string // of the holding, or nothing for an escort
	sysID  string
	points int
	hold   float64 // seconds it stays at full strength
	since  float64 // seconds since somebody looked after it
	kept   float64 // seconds from now that a governor goes on doing so
	spire  bool
}

// left is its share of its points some seconds from now. A governor looks after it whenever it begins to wane.
func (g *guard) left(in float64) float64 {
	since := g.since + in
	if first, last := math.Max(0, g.hold-g.since), math.Min(in, g.kept); g.kept > 0 && first <= last {
		since = in - first - math.Floor((last-first)/g.hold)*g.hold
	}
	return min(1, max(0, 1-math.Max(0, since-g.hold)/daySec*catalog.Encounters.Raid.Wane.PerDay))
}

// parts is how many maintenance parts bring it back to full strength.
func (g *guard) parts() int {
	each := catalog.Encounters.Raid.Wane.PointsPerPart
	return (g.points + each - 1) / each
}

// guardsLocked lists what defends a pilot's holdings. In one system they defend each other.
func (w *World) guardsLocked(ps *PlayerSession) (out []guard) {
	rules := &catalog.Encounters.Raid
	p, each := rules.Points, rules.Points.Defence+ps.bonus("defencePoints")
	add := func(id, sysID string, points int, spire bool) {
		out = append(out, guard{id: id, kept: ps.Raids.kept[id], sysID: sysID, points: points, spire: spire, since: ps.Raids.Unkept[id],
			hold: (rules.Wane.Days + rules.Wane.PerPoint*float64(points)) * daySec})
	}
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		points, spire := each*op.DefenseLevel+p.Wards[op.Ward], op.Project.Works().Hazard > 0
		if spire {
			points += p.Spire
		}
		add(op.ID, op.SystemID, points, spire)
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.OwnerID != ps.ID {
			continue
		}
		points := 0
		for _, tile := range st.Grid {
			switch tile {
			case catalog.TileTurret:
				points += p.Turret
			case catalog.TileShield:
				points += p.Shield
			}
		}
		add(st.ID, st.SystemID, points, false)
	}
	// Escorts are as ready as the best kept place they guard.
	places := len(out)
	for i := range ps.FleetShips {
		s := &ps.FleetShips[i]
		if !onPost(s) {
			continue
		}
		g := guard{sysID: s.TargetSystemID, points: p.Escort, hold: math.Inf(1)}
		best := math.Inf(-1)
		for _, h := range out[:places] {
			if h.sysID == g.sysID && h.hold-h.since > best {
				best = h.hold - h.since
				g.hold, g.since, g.kept = h.hold, h.since, h.kept
			}
		}
		out = append(out, g)
	}
	return out
}

// pointsIn adds up guards by system, as they will be some seconds from now. A second Aegis Spire adds nothing.
func pointsIn(guards []guard, in float64) map[string]int {
	sum, spires, out := map[string]float64{}, map[string]float64{}, map[string]int{}
	spire := float64(catalog.Encounters.Raid.Points.Spire)
	for i := range guards {
		g := &guards[i]
		left := g.left(in)
		points := float64(g.points)
		if g.spire {
			points -= spire
			spires[g.sysID] = math.Max(spires[g.sysID], spire*left)
		}
		sum[g.sysID] += points * left
	}
	for sysID, points := range sum {
		out[sysID] = int(math.Floor(points + spires[sysID] + 1e-9))
	}
	return out
}

// defencePointsLocked adds up what defends a pilot's holdings now, by system.
func (w *World) defencePointsLocked(ps *PlayerSession) map[string]int {
	return pointsIn(w.guardsLocked(ps), 0)
}

// mostSafeDays is as far as anyone needs to know.
const mostSafeDays = 60

// safeDays is how many whole days each system of a pilot stays at or above a number of points.
func safeDays(guards []guard, needs map[string]int) map[string]int {
	out, going := map[string]int{}, maps.Clone(needs)
	for day := 0; day <= mostSafeDays && len(going) > 0; day++ {
		points := pointsIn(guards, float64(day)*daySec)
		for sysID, need := range going {
			if points[sysID] < need {
				delete(going, sysID)
			} else {
				out[sysID] = day
			}
		}
	}
	return out
}

// needsLocked is the defence points that keep all a pilot has in each system safe.
func (w *World) needsLocked(ps *PlayerSession, all []holding) map[string]int {
	out := map[string]int{}
	for i := range all {
		out[all[i].sysID] = max(out[all[i].sysID], raidNeed(ps, w.raidHazard(&all[i]), 1))
	}
	return out
}

// keptEverySec is how often it is worked out how long governors can go on.
const keptEverySec = 300

// governorCanLocked is whether a governor can restore the defences of a colony, from its own store or with their
// owner's warehouse in the system. That has to leave enough to keep the colonies there in order for some days.
func (w *World) governorCanLocked(ps *PlayerSession, op *catalog.OutpostState, g *guard) bool {
	c := catalog.Town.Care
	if op.Hex == nil || op.Governor == nil || !planet.Led(op, 0) {
		return false
	}
	left, stock := op.Storage[c.Part]-g.parts(), ps.Warehouses[op.SystemID][c.Part]
	return left >= int(math.Ceil(planet.PartsPerDay(op)*c.WarnDays)) || stock > 0 && left+stock >= int(math.Ceil(partsUsedIn(ps, op.SystemID)*c.WarnDays))
}

// getsPartsLocked is whether anything brings a colony parts by itself.
func (w *World) getsPartsLocked(ps *PlayerSession, op *catalog.OutpostState) bool {
	if op == nil {
		return false
	}
	plan := deliveryPlan(op)
	return plan.Own || plan.Buy || ps.CareFund > 0
}

// guardStockLocked is how many parts a colony with a governor keeps for its defences.
func (w *World) guardStockLocked(ps *PlayerSession, op *catalog.OutpostState) int {
	if op.Governor == nil || w.stars[op.SystemID].Security == catalog.SecurityCore {
		return 0
	}
	for _, g := range w.guardsLocked(ps) {
		if g.id == op.ID {
			return g.parts()
		}
	}
	return 0
}

// wornLocked are the places whose defences can be restored now, those that need it most first. A governor's own are
// not among them while the governor can manage.
func (w *World) wornLocked(ps *PlayerSession) (out []guard) {
	for _, g := range w.guardsLocked(ps) {
		if g.id != "" && g.points > 0 && w.stars[g.sysID].Security != catalog.SecurityCore && (g.since > g.hold || g.kept <= 0 && g.since >= g.hold/2) {
			out = append(out, g)
		}
	}
	slices.SortStableFunc(out, func(a, b guard) int { return cmp.Compare(b.since-b.hold, a.since-a.hold) })
	return out
}

// partPrice is what a maintenance part costs that has to be bought on the spot.
func partPrice() float64 {
	return float64(catalog.Resources[catalog.Town.Care.Part].BasePrice) * catalog.Town.Delivery.BuysAt
}

// restoreCostLocked is what it takes to restore some defences.
func (w *World) restoreCostLocked(ps *PlayerSession, worn []guard) catalog.DefenceUpkeep {
	v := catalog.DefenceUpkeep{Places: len(worn)}
	for i := range worn {
		v.Parts += worn[i].parts()
	}
	v.BoughtParts = v.Parts - w.sparePartsLocked(ps, v.Parts)
	v.Credits = int64(math.Ceil(float64(v.BoughtParts) * partPrice()))
	return v
}

// restoreDefencesLocked brings worn defences back to full strength from anywhere. If the pilot can't pay for all
// of them, it does those that need it most.
func (w *World) restoreDefencesLocked(ps *PlayerSession) *CmdError {
	worn := w.wornLocked(ps)
	if len(worn) == 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Your defences need no supplies yet."}
	}
	all, cost := len(worn), w.restoreCostLocked(ps, worn)
	for ps.Player.Credits < cost.Credits {
		if worn = worn[:len(worn)-1]; len(worn) == 0 {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "You have no Maintenance Parts to spare, and not enough credits to buy any."}
		}
		cost = w.restoreCostLocked(ps, worn)
	}
	w.spendPartsLocked(ps, "defence_upkeep", cost.Credits, cost.Parts-cost.BoughtParts)
	for i := range worn {
		ps.Raids.Unkept[worn[i].id] = 0
	}
	ps.Dirty = true
	what := fmt.Sprintf("The defences of %d places are", len(worn))
	switch {
	case len(worn) < all:
		what = fmt.Sprintf("The defences of %d of %d places are", len(worn), all)
	case all == 1:
		what = "The defences of one place are"
	}
	price := make([]string, 0, 2)
	if cost.Credits > 0 {
		price = append(price, commas(cost.Credits)+" cr")
	}
	if own := cost.Parts - cost.BoughtParts; own > 0 {
		word := "Parts"
		if own == 1 {
			word = "Part"
		}
		price = append(price, fmt.Sprintf("%d Maintenance %s", own, word))
	}
	w.pushEvent(ps, "success", fmt.Sprintf("%s at full strength again, for %s.", what, strings.Join(price, " and ")))
	return nil
}

// spendPartsLocked takes credits, and parts from the hold and the warehouses.
func (w *World) spendPartsLocked(ps *PlayerSession, reason string, credits int64, own int) {
	part := catalog.Town.Care.Part
	ps.Player.Credits -= credits
	entries := append(moveEntries("player:"+ps.ID, "npc:treasury", "credits", credits), moveEntries("player:"+ps.ID, "npc:treasury", string(part), int64(own))...)
	if n := min(own, ps.Player.Cargo[part]); n > 0 {
		removeCargo(ps, part, n)
		own -= n
	}
	for _, sysID := range slices.Sorted(maps.Keys(ps.Warehouses)) {
		if n := min(own, w.spareSuppliesLocked(ps, sysID, part)); n > 0 {
			ps.takeFromWarehouse(sysID, part, n)
			own -= n
		}
	}
	w.recordLedger(context.Background(), reason, entries)
}

// stepGuardLocked lets defences wane. It runs on however long their owner is away.
func (w *World) stepGuardLocked(ps *PlayerSession, dt float64) {
	all, s := w.raidableLocked(ps), &ps.Raids
	if len(all) == 0 {
		s.Unkept, s.Warned = nil, nil
		return
	}
	now := make(map[string]int, len(all))
	for _, g := range w.guardsLocked(ps) {
		now[g.id] = g.points
	}
	old, before := s.Unkept, s.points
	s.Unkept, s.points = make(map[string]float64, len(all)), now
	for i := range all {
		id := all[i].id
		if now[id] == 0 {
			continue // it has nothing yet that could wane
		}
		sec := old[id]
		if had, known := before[id]; known && had < now[id] {
			sec *= float64(had) / float64(now[id]) // what was added is new
		}
		s.Unkept[id] = sec + dt
		if math.Floor(sec/3600) != math.Floor((sec+dt)/3600) {
			ps.Dirty = true // nothing else may change while their owner is away
		}
	}
	if s.keptWait -= dt; s.keptWait <= 0 || s.kept == nil {
		s.keptWait, s.kept = keptEverySec, map[string]float64{}
		perDay := map[string]float64{} // parts that go into defences
		for _, g := range w.guardsLocked(ps) {
			perDay[g.id] = float64(g.parts()) / (g.hold / daySec)
		}
		for _, d := range w.declinesLocked(ps) {
			if use := planet.PartsPerDay(d.op); d.op.Governor != nil {
				lasts := d.stock*use/(use+perDay[d.op.ID]) - catalog.Town.Care.WarnDays
				s.kept[d.op.ID] = math.Max(0, math.Min(d.lead, lasts)) * daySec
			}
		}
	}
	guards := w.guardsLocked(ps)
	for i := range guards {
		g := &guards[i]
		if g.points == 0 || g.id == "" || g.kept <= 0 && g.since < g.hold {
			continue
		}
		op := ps.outpost(g.id)
		switch can := op != nil && w.governorCanLocked(ps, op, g); {
		case can && g.since >= g.hold:
			w.takePartsLocked(ps, op, g.parts(), false)
			s.Unkept[g.id], ps.Dirty = 0, true
		case !can && (g.since >= g.hold || !w.getsPartsLocked(ps, op)):
			s.kept[g.id] = 0
		}
	}
	if s.Warned = maps.Clone(s.Warned); s.Warned == nil {
		s.Warned = map[string]bool{}
	}
	left := safeDays(w.guardsLocked(ps), w.needsLocked(ps, all))
	for i := range all {
		h := &all[i]
		days, safe := left[h.sysID]
		warn := catalog.Encounters.Raid.Wane.WarnDays
		switch {
		case !safe || float64(days) >= warn+1:
			delete(s.Warned, h.sysID)
		case float64(days) < warn && !s.Warned[h.sysID]:
			s.Warned[h.sysID] = true
			w.pushEvent(ps, "warn", fmt.Sprintf("The defences of %s are wearing out. In %d days they no longer stop a raid.", h.name, days+1))
		}
	}
}

// raidHazard is how strong raids on a holding are. Drones that hold a region come in greater numbers for colonies.
func (w *World) raidHazard(h *holding) int {
	star, more := w.stars[h.sysID], 0
	if h.op != nil && h.op.Tier == catalog.OutpostTierColony {
		more = catalog.Colonies.Regions[star.Trait].RaidLevels
	}
	return min(max(star.HazardLevel, 1)+more, len(catalog.Encounters.Raid.Levels))
}

// oreTaken is what a raid that takes a share of the ore finds in a store.
func oreTaken(storage map[catalog.ResourceID]int, share float64) (lost map[catalog.ResourceID]int, units int) {
	for _, rid := range catalog.ResourceOrder {
		if n := int(math.Floor(float64(storage[rid]) * share)); n > 0 && catalog.Resources[rid].Group == "ore" {
			if lost == nil {
				lost = map[catalog.ResourceID]int{}
			}
			lost[rid] = n
			units += n
		}
	}
	return lost, units
}

// stepRaidClockLocked runs a pilot's raids for a while, however long, except for the fight itself.
func (w *World) stepRaidClockLocked(ps *PlayerSession, dt float64) {
	rules, s := &catalog.Encounters.Raid, &ps.Raids
	w.stepGuardLocked(ps, dt)
	if s.Peace > 0 {
		calm := min(dt, s.Peace)
		if s.Peace, dt = s.Peace-calm, dt-calm; s.Peace <= 0 {
			w.pushEvent(ps, "warn", "Your time without drone raids is over.")
		}
	}
	for dt > 0 {
		r := s.Now
		if r == nil {
			rate := raidRate(len(w.raidableLocked(ps)))
			if !ps.Online {
				if rate = rules.AwayRate; s.Away >= rules.MostAway {
					return
				}
			}
			if !w.canBeRaidedLocked(ps) {
				return
			}
			if s.Clock <= 0 {
				s.Clock = rules.EveryHours * 3600
			}
			if s.Clock -= dt * rate; s.Clock > 0 {
				return
			}
			dt, s.Clock = -s.Clock/rate, 0
			if target := w.raidTargetLocked(ps); target != nil {
				w.startRaidLocked(ps, target, rules.WarnMin*60*ps.effect("raidWarning"))
				s.Clock = rules.EveryHours * 3600
			} else {
				s.Clock = rules.RetrySec
			}
			continue
		}
		if w.holdingLocked(ps, r.HoldingID) == nil {
			w.dropRaidLocked(ps)
			if r.Free {
				s.Number = 0 // it never happened, so the next one is free
			}
			w.pushEvent(ps, "info", "The drones on their way to "+r.Name+" turned around.")
			continue
		}
		if !r.Arrived {
			if r.SecLeft -= dt; r.SecLeft > 0 {
				return
			}
			dt = -r.SecLeft
			r.Arrived, r.SecLeft, ps.Dirty = true, rules.FightSec, true
			if ps.Online {
				w.pushEvent(ps, "danger", "Drones are raiding "+r.Name+" in "+w.stars[r.SystemID].Name+"!")
			}
			continue
		}
		left := r.SecLeft
		if len(w.pilotsAtLocked(r.SystemID)) > 0 {
			r.Empty = 0
		} else {
			left = min(left, rules.EmptySec-r.Empty)
			r.Empty += dt
		}
		if r.SecLeft -= dt; left > dt {
			return
		}
		dt -= max(0, left)
		w.endRaidLocked(ps)
	}
}

// raidTargetLocked picks a holding where nothing else is going on. Big ones, and those with much ore, are
// picked more often, and none twice in a row unless there is no other.
func (w *World) raidTargetLocked(ps *PlayerSession) *holding {
	all := w.raidableLocked(ps)
	busy := map[string]bool{}
	for sysID := range w.raids {
		busy[sysID] = true
	}
	for _, c := range w.calls {
		busy[c.SystemID] = true
	}
	for _, n := range w.nests {
		busy[n.SystemID] = busy[n.SystemID] || n.awake()
	}
	for _, h := range w.strongholds {
		busy[h.SystemID] = busy[h.SystemID] || h.awake()
	}
	if w.sky.Now != nil {
		busy[w.sky.Now.sys()] = true
	}
	if len(all) > 1 {
		all = slices.DeleteFunc(all, func(h holding) bool { return h.id == ps.Raids.Last })
	}
	all = slices.DeleteFunc(all, func(h holding) bool { return busy[h.sysID] })
	if len(all) == 0 {
		return nil
	}
	weights, total := make([]float64, len(all)), 0.0
	for i, h := range all {
		ore := 0.0
		for rid, n := range h.storage {
			if catalog.Resources[rid].Group == "ore" {
				ore += float64(n) * catalog.Resources[rid].VolumePerUnit
			}
		}
		weights[i] = 1 + float64(h.levels) + ore/100*catalog.Encounters.Raid.PerHundredM3
		total += weights[i]
	}
	roll := prng.NewSeededRng(prng.HashCoords(w.worldSeed^prng.HashString(ps.ID), int32(ps.Raids.Number), 0, raidSalt)).Range(0, total)
	for i := range all {
		if roll -= weights[i]; roll < 0 {
			return &all[i]
		}
	}
	return &all[len(all)-1]
}

func (w *World) startRaidLocked(ps *PlayerSession, h *holding, warnSec float64) {
	rules, s, star := &catalog.Encounters.Raid, &ps.Raids, w.stars[h.sysID]
	r := &raid{ID: fmt.Sprintf("raid-%s-%d", h.id, s.Number), HoldingID: h.id, Name: h.name, PlaceID: h.placeID, SystemID: h.sysID,
		Number: s.Number, Hazard: w.raidHazard(h), SecLeft: warnSec, Damage: map[string]float64{}, Heard: map[string]bool{}}
	if s.Number == 0 {
		r.Free, r.Hazard = true, 1
	}
	s.Now, s.Last = r, h.id
	s.Number++
	w.raids[h.sysID] = ps
	ps.Dirty = true
	points := w.defencePointsLocked(ps)[h.sysID]
	in := fmt.Sprintf("%.0f minutes", math.Ceil(warnSec/60))
	if warnSec <= 60 {
		in = fmt.Sprintf("%.0f seconds", warnSec)
	}
	msg, severity := fmt.Sprintf("Drones will raid %s in %s in %s. ", h.name, star.Name, in), "danger"
	switch loss := r.loss(ps, points); {
	case r.Free:
		msg += "This first raid takes nothing, whatever happens."
	case loss == nil:
		msg, severity = msg+fmt.Sprintf("Your defences, %d of %d, are enough.", points, r.strength(ps)), "warn"
	default:
		msg += fmt.Sprintf("Your defences are %d of %d. Fight the drones off, or it loses %.0f%% of its ore.", points, r.strength(ps), loss.Ore*100)
	}
	w.pushEvent(ps, severity, msg)
	if r.Free || r.loss(ps, points) == nil {
		return
	}
	for _, o := range w.players {
		if o != ps && o.Online && starDist(w.stars[o.CurrentSystemID], star) <= rules.RangeLY {
			r.Heard[o.ID], o.Charted[star.ID], o.Dirty = true, true, true
			w.pushEvent(o, "warn", fmt.Sprintf("%s needs help: drones will raid %s in %s in %s.", ps.Callsign, h.name, star.Name, in))
		}
	}
}

// dropRaidLocked ends a raid with nothing done to anyone.
func (w *World) dropRaidLocked(ps *PlayerSession) {
	r := ps.Raids.Now
	if r == nil {
		return
	}
	if inst := w.systems[r.SystemID]; inst != nil {
		for i := range inst.State.Drones {
			if dr := &inst.State.Drones[i]; dr.CallID == r.ID {
				dr.CallID, dr.LeaveIn = "", catalog.Encounters.Ambush.LeaveSec
			}
		}
	}
	delete(w.raids, r.SystemID)
	ps.Raids.Now, ps.Dirty = nil, true
}

// endRaidLocked compares what is left of a raid with the defences, and takes what they don't protect.
func (w *World) endRaidLocked(ps *PlayerSession) {
	r, h, rules := ps.Raids.Now, w.holdingLocked(ps, ps.Raids.Now.HoldingID), &catalog.Encounters.Raid
	w.dropRaidLocked(ps)
	if !ps.Online {
		ps.Raids.Away++
	}
	if h == nil {
		return
	}
	points := w.defencePointsLocked(ps)[r.SystemID]
	rep := catalog.RaidReport{Name: h.name, SystemID: h.sysID, SystemName: w.stars[h.sysID].Name, HoldingID: h.id, Away: !ps.Online,
		Points: points, Need: r.strength(ps), Free: r.Free, Beaten: r.beaten()}
	loss := r.loss(ps, points)
	switch {
	case r.beaten():
		w.pushEvent(ps, "success", "The raid on "+h.name+" was beaten.")
	case loss == nil:
		what := fmt.Sprintf("The defences of %s drove off a raid. Nothing was lost", h.name)
		if points >= raidNeed(ps, r.Hazard, 1) && !w.raidPaidLocked(ps) && !w.safePaidLocked(ps) {
			ps.Raids.SafeDay, ps.Raids.SafeHaz = w.raidDay()+1, r.Hazard
			credits, goods := safeReward(r.Hazard)
			rep.Paid = credits
			w.rewardLocked(ps, credits, goods, what)
		} else {
			w.pushEvent(ps, "success", what+".")
		}
	case r.Free:
		w.pushEvent(ps, "warn", fmt.Sprintf("Drones raided %s, but took nothing this first time. The next raid will: build defences there.", h.name))
	default:
		lost, units := oreTaken(h.storage, loss.Ore)
		for rid, n := range lost {
			takeGoods(h.storage, rid, n)
			if h.st != nil { // what outposts store is on nobody's account yet
				w.recordLedger(context.Background(), "raid", moveEntries("player:"+ps.ID, "npc:hive", string(rid), int64(n)))
			}
		}
		h.damage.Slower, h.damage.RepairSec = max(h.damage.Slower, loss.Slower), rules.RepairHours*3600
		if h.st != nil {
			w.raidedStations[h.id] = true
			w.saveStationLocked(h.st)
		}
		rep.Lost, rep.Slower = lost, h.damage.Slower
		w.pushEvent(ps, "danger", fmt.Sprintf("Drones raided %s. It lost %d ore and works %d%% slower until repaired.", h.name, units, h.damage.Slower))
	}
	ps.Raids.Reports = append([]catalog.RaidReport{rep}, ps.Raids.Reports[:min(len(ps.Raids.Reports), rules.MaxReports-1)]...)
	if r.beaten() {
		for _, id := range slices.Sorted(maps.Keys(r.Damage)) {
			w.payRaiderLocked(w.players[id], r)
		}
	}
	w.clueFromRaidLocked(ps, r)
	w.savePlayerLocked(context.Background(), ps)
}

// payRaiderLocked rewards a pilot who helped to destroy a raid, once a day.
func (w *World) payRaiderLocked(ps *PlayerSession, r *raid) {
	if ps == nil || r.Damage[ps.ID] < catalog.Encounters.Raid.MinDamage {
		return
	}
	ps.did("raids")
	if w.raidPaidLocked(ps) {
		w.pushEvent(ps, "info", "You were already paid for a raid today. Wrecks are still yours to salvage.")
		return
	}
	ps.Raids.PaidDay = w.raidDay() + 1
	credits, goods := w.raidRewardLocked(ps, r)
	w.rewardLocked(ps, credits, goods, "You helped to save "+r.Name)
}

// safeReward is what an owner earns when their defences stop a raid without any help.
func safeReward(hazard int) (int64, map[catalog.ResourceID]int) {
	level := &catalog.Encounters.Raid.Levels[hazard-1]
	share, goods := catalog.Encounters.Raid.SafeShare, map[catalog.ResourceID]int{}
	for rid, n := range level.Goods {
		goods[rid] = int(float64(n) * share)
	}
	return int64(float64(level.Credits) * share), goods
}

// raidRewardLocked is what a pilot earns today for destroying a raid: all of it, less what their own defences earned.
func (w *World) raidRewardLocked(ps *PlayerSession, r *raid) (int64, map[catalog.ResourceID]int) {
	credits, goods := r.level().Credits, maps.Clone(r.level().Goods)
	if w.safePaidLocked(ps) {
		had, hadGoods := safeReward(max(1, min(ps.Raids.SafeHaz, r.Hazard)))
		credits -= had
		for rid, n := range hadGoods {
			goods[rid] -= n
		}
	}
	return credits, goods
}

// raidDay is the day that counts for rewards. While a solo game catches up, it is the one being caught up on.
func (w *World) raidDay() int64 {
	return (w.now().UnixMilli() - int64(w.behindSec*1000)) / (int64(catalog.Encounters.Board.Hours) * 3_600_000)
}

func (w *World) raidPaidLocked(ps *PlayerSession) bool { return ps.Raids.PaidDay == w.raidDay()+1 }
func (w *World) safePaidLocked(ps *PlayerSession) bool { return ps.Raids.SafeDay == w.raidDay()+1 }

// turretsOf counts what drones can shoot down at a place.
func turretsOf(h *holding) (n int) {
	if h.op != nil {
		return h.op.DefenseLevel
	}
	for _, tile := range h.st.Grid {
		if tile == catalog.TileTurret || tile == catalog.TileShield {
			n++
		}
	}
	return n
}

// shootDownLocked takes out turrets and shields under fire. It changes the fight, never how the raid ends: that is
// up to the defence points. Where those are enough, some always keep standing.
func (w *World) shootDownLocked(owner *PlayerSession, r *raid, sec float64, pilots []*PlayerSession) {
	rules, h := &catalog.Encounters.Raid, w.holdingLocked(owner, r.HoldingID)
	if h == nil || sec <= 0 {
		return
	}
	all := turretsOf(h)
	most := all
	if r.loss(owner, w.defencePointsLocked(owner)[r.SystemID]) == nil {
		most = int(float64(all) * rules.DownWhenSafe)
	}
	r.Shot += sec
	if r.Down >= most || r.Shot < rules.DownSec {
		r.Shot = min(r.Shot, rules.DownSec)
		return
	}
	r.Shot, r.Down = 0, r.Down+1
	for _, ps := range pilots {
		w.pushEvent(ps, "warn", fmt.Sprintf("Drones shot down one of the defences of %s. %d of %d still stand.", r.Name, all-r.Down, all))
	}
}

// standingLocked is the share of a place's turrets that no raid has shot down.
func (w *World) standingLocked(sysID, holdingID string) float64 {
	owner := w.raids[sysID]
	if owner == nil || owner.Raids.Now.HoldingID != holdingID || owner.Raids.Now.Down == 0 {
		return 1
	}
	h := w.holdingLocked(owner, holdingID)
	if h == nil {
		return 1
	}
	all := turretsOf(h)
	return float64(max(0, all-owner.Raids.Now.Down)) / float64(max(1, all))
}

// stepRaidFightLocked brings in the waves while pilots are in the system.
func (w *World) stepRaidFightLocked(inst *SystemInstance, dt float64) {
	owner := w.raids[inst.State.Star.ID]
	if owner == nil || !owner.Raids.Now.Arrived {
		return
	}
	r, rules := owner.Raids.Now, &catalog.Encounters.Raid
	pilots := w.pilotsAtLocked(r.SystemID)
	x, y, ok := w.findEntityPosLocked(inst, r.PlaceID)
	if len(pilots) == 0 || !ok {
		return
	}
	alive, fire := false, 0.0
	for i := range inst.State.Drones {
		dr := &inst.State.Drones[i]
		if dr.CallID != r.ID {
			continue
		}
		alive = true
		dr.AnchorX, dr.AnchorY = x, y // planets move
		if dr.Hunting || math.Hypot(dr.X-x, dr.Y-y) > rules.AttackRange {
			continue
		}
		fire += dt
		if math.Sin(w.simTime*5+float64(dr.Slot)*2) > 0.6 {
			inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "laser", X1: dr.X, Y1: dr.Y, X2: x, Y2: y, Color: "#e05a4f"})
		}
	}
	w.shootDownLocked(owner, r, fire, pilots)
	if alive {
		return
	}
	waves := r.level().Waves
	if r.Wave > r.Cleared {
		r.Cleared, r.NextWaveIn, owner.Dirty = r.Wave, rules.WaveGapSec, true
		if r.beaten() {
			w.endRaidLocked(owner)
			return
		}
	}
	if r.NextWaveIn -= dt; r.NextWaveIn > 0 {
		return
	}
	r.Wave++
	rng := prng.NewSeededRng(prng.HashCoords(inst.State.Star.Seed, int32(r.Number), int32(r.Wave), raidSalt))
	choices := waves[r.Wave-1]
	group := slices.Clone(choices[rng.Int(0, len(choices)-1)])
	for range min(int(strengthOfAll(pilots)-1), rules.MaxExtra) {
		group = append(group, rules.ExtraDrone)
	}
	from := rng.Range(0, math.Pi*2)
	w.addVisitorsLocked(inst, rng, group, x+math.Cos(from)*rules.WaveDistance, y+math.Sin(from)*rules.WaveDistance, x, y, r.ID)
	for _, ps := range pilots {
		w.pushEvent(ps, "warn", fmt.Sprintf("Raid on %s: wave %d of %d.", r.Name, r.Wave, len(waves)))
	}
}

// stepRepairsLocked mends damage while holdings work.
func (w *World) stepRepairsLocked(ps *PlayerSession, dt float64) {
	mend := func(h holding) (done bool) {
		if h.damage.Slower == 0 {
			return false
		}
		if h.damage.RepairSec -= dt; h.damage.RepairSec > 0 {
			return false
		}
		*h.damage = catalog.RaidDamage{}
		w.pushEvent(ps, "success", h.name+" has repaired the damage from the raid.")
		ps.Dirty = true
		return true
	}
	for i := range ps.Outposts {
		mend(outpostHolding(&ps.Outposts[i]))
	}
	if len(w.raidedStations) == 0 {
		return
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.OwnerID != ps.ID || !w.raidedStations[st.ID] {
			continue
		}
		before := math.Ceil(st.Raided.RepairSec / 3600)
		if mend(stationHolding(st)) {
			delete(w.raidedStations, st.ID)
		}
		if math.Ceil(st.Raided.RepairSec/3600) != before {
			w.saveStationLocked(st)
		}
	}
}

// stationWorkLocked is the speed of a pilot's own workshop jobs at a station of theirs.
func (w *World) stationWorkLocked(ps *PlayerSession, id string) float64 {
	if w.raidedStations[id] {
		if h := w.holdingLocked(ps, id); h != nil {
			return h.damage.Work()
		}
	}
	return 1
}

// repairPrice is what light damage to a holding costs to repair at once, without parts.
func repairPrice(h *holding) (credits int64) {
	price := &catalog.Encounters.Raid.Repair
	switch {
	case h.st != nil:
		for _, tile := range h.st.Grid {
			if catalog.GridTiles[tile].CostCredits > 0 {
				credits += price.Module
			}
		}
		return credits
	case h.op.Tier == catalog.OutpostTierColony:
		return price.Stages[h.op.Stage]
	}
	return price.Outpost
}

// sparePartsLocked is how many maintenance parts a pilot has for repairs, up to most. What their colonies
// live on is not among them.
func (w *World) sparePartsLocked(ps *PlayerSession, most int) int {
	part := catalog.Town.Care.Part
	have := ps.Player.Cargo[part]
	for sysID := range ps.Warehouses {
		if have >= most {
			break
		}
		have += w.spareSuppliesLocked(ps, sysID, part)
	}
	return min(have, most)
}

// repairCostLocked is what repairs a holding at once. The credits include parts that have to be bought.
func (w *World) repairCostLocked(ps *PlayerSession, h *holding) (credits int64, parts, bought int) {
	rules := &catalog.Encounters.Raid
	if h.damage.Slower == 0 {
		return 0, 0, 0
	}
	loss := &rules.Light
	if h.damage.Slower >= rules.Heavy.Slower {
		loss = &rules.Heavy
	}
	parts = loss.Parts
	bought = parts - w.sparePartsLocked(ps, parts)
	credits = repairPrice(h)*loss.Repair + int64(math.Ceil(float64(bought)*partPrice()))
	return credits, parts, bought
}

// repairHoldingLocked works from anywhere.
func (w *World) repairHoldingLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		HoldingID string `json:"holdingId"`
	}
	_ = json.Unmarshal(raw, &c)
	h := w.holdingLocked(ps, c.HoldingID)
	if h == nil || h.damage.Slower == 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is no raid damage to repair there."}
	}
	credits, parts, bought := w.repairCostLocked(ps, h)
	if ps.Player.Credits < credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %s cr to repair %s. It also repairs itself in time.", commas(credits), h.name)}
	}
	w.spendPartsLocked(ps, "raid_repair", credits, parts-bought)
	*h.damage = catalog.RaidDamage{}
	if h.st != nil {
		delete(w.raidedStations, h.id)
		w.saveStationLocked(h.st)
	} else {
		w.sendGroundLocked(h.placeID)
	}
	w.pushEvent(ps, "success", fmt.Sprintf("%s is repaired, for %s cr and %d Maintenance Parts.", h.name, commas(credits), parts-bought))
	return nil
}

// loadRaidsLocked picks up a raid where the world was closed. Its drones were not saved, so the last wave comes again.
func (w *World) loadRaidsLocked(ps *PlayerSession, saved raidState) {
	ps.Raids = saved
	if r := saved.Now; r != nil {
		if _, ok := w.stars[r.SystemID]; !ok || r.Hazard < 1 || r.Hazard > len(catalog.Encounters.Raid.Levels) || w.raids[r.SystemID] != nil {
			if r.Free {
				ps.Raids.Number = 0
			}
			ps.Raids.Now = nil
			return
		}
		r.Cleared = min(r.Cleared, len(r.level().Waves)-1) // there may be fewer waves than there were
		r.Wave = r.Cleared
		if r.Damage == nil {
			r.Damage = map[string]float64{}
		}
		if r.Heard == nil {
			r.Heard = map[string]bool{}
		}
		w.raids[r.SystemID] = ps
	}
}

// about rounds a time so that it is not sent again all the time.
func about(sec, step float64) float64 { return math.Ceil(sec/step) * step }

func (w *World) raidsViewLocked(ps *PlayerSession) catalog.RaidsView {
	rules, guards := &catalog.Encounters.Raid, w.guardsLocked(ps)
	points, full := pointsIn(guards, 0), pointsIn(guards, math.Inf(-1))
	v := catalog.RaidsView{Raids: []catalog.Raid{}, Holdings: map[string]catalog.HoldingDefence{}, Reports: append([]catalog.RaidReport{}, ps.Raids.Reports...)}
	all := w.raidableLocked(ps)
	left := safeDays(guards, w.needsLocked(ps, all))
	for i := range all {
		h := &all[i]
		d := catalog.HoldingDefence{Points: points[h.sysID], Need: raidNeed(ps, w.raidHazard(h), 1), Full: full[h.sysID], SafeDays: left[h.sysID], Kept: ps.Raids.kept[h.id] > 0}
		d.Credits, d.Parts, d.BoughtParts = w.repairCostLocked(ps, h)
		v.Holdings[h.id] = d
	}
	if worn := w.wornLocked(ps); len(worn) > 0 {
		cost := w.restoreCostLocked(ps, worn)
		v.Upkeep = &cost
	}
	if len(all) > 0 && ps.Raids.Now == nil {
		clock := ps.Raids.Clock
		if clock <= 0 {
			clock = rules.EveryHours * 3600
		}
		v.NextMin = int(about(clock/60/raidRate(len(all)), 30))
		v.AwayMin = int(about(clock/60/rules.AwayRate, 120))
	}
	v.PeaceHours = int(math.Ceil(ps.Raids.Peace / 3600))
	for _, owner := range w.raids {
		r := owner.Raids.Now
		mine := owner == ps
		if !mine && (r.Free || !r.Heard[ps.ID] && starDist(w.stars[ps.CurrentSystemID], w.stars[r.SystemID]) > rules.RangeLY) {
			continue
		}
		h := w.holdingLocked(owner, r.HoldingID)
		if h == nil {
			continue
		}
		p := points
		if !mine {
			p = w.defencePointsLocked(owner)
		}
		loss := r.loss(owner, p[r.SystemID])
		if !mine && !r.Arrived && loss == nil {
			continue
		}
		credits, _ := w.raidRewardLocked(ps, r)
		one := catalog.Raid{ID: r.ID, HoldingID: r.HoldingID, Name: h.name, PlaceID: r.PlaceID, SystemID: r.SystemID, Owner: owner.Callsign, Mine: mine, Hazard: r.Hazard,
			Need: r.strength(owner), Points: p[r.SystemID], Free: r.Free, Arrived: r.Arrived, SecLeft: math.Ceil(r.SecLeft), Wave: r.Wave, Waves: len(r.level().Waves),
			Turrets: turretsOf(h), Down: r.Down, Credits: credits, Paid: w.raidPaidLocked(ps), DamageDone: math.Floor(r.Damage[ps.ID]), DamageNeed: rules.MinDamage}
		if !r.Arrived && r.SecLeft > 120 {
			one.SecLeft = about(r.SecLeft, 60)
		}
		if mine && loss != nil && !r.Free { // what others store is their business
			one.Slower = max(loss.Slower, h.damage.Slower)
			_, one.OreAtRisk = oreTaken(h.storage, loss.Ore)
		}
		v.Raids = append(v.Raids, one)
	}
	slices.SortFunc(v.Raids, func(a, b catalog.Raid) int { return strings.Compare(a.ID, b.ID) })
	return v
}

// raidForTestLocked starts a raid here or nearby, or brings on the one that is on its way.
func (w *World) raidForTestLocked(ps *PlayerSession) (string, *CmdError) {
	if r := ps.Raids.Now; r != nil {
		if r.Arrived {
			return "", &CmdError{Code: "FORBIDDEN", Message: "Drones are raiding " + r.Name + " in " + w.stars[r.SystemID].Name + " already."}
		}
		r.SecLeft = 0.01
		return "The drones arrive at " + r.Name + " now.", nil
	}
	here := w.stars[ps.CurrentSystemID]
	all := w.raidableLocked(ps)
	if len(all) == 0 && here.Security != catalog.SecurityCore {
		if w.foundForTestLocked(ps, ps.CurrentSystemID) == nil {
			return "", &CmdError{Code: "FORBIDDEN", Message: "No planet here has room for a colony."}
		}
		all = w.raidableLocked(ps)
	}
	ps.Raids.Peace = 0
	if len(all) == 0 {
		return "", &CmdError{Code: "FORBIDDEN", Message: "Drones never raid the Core. Jump to a system outside it and use this tool again: it founds a colony there."}
	}
	slices.SortStableFunc(all, func(a, b holding) int {
		if d := starDist(here, w.stars[a.sysID]) - starDist(here, w.stars[b.sysID]); d != 0 {
			return int(math.Copysign(1, d))
		}
		return len(b.storage) - len(a.storage)
	})
	h := &all[0]
	if w.raids[h.sysID] != nil {
		return "", &CmdError{Code: "FORBIDDEN", Message: "Another raid is under way in " + w.stars[h.sysID].Name + "."}
	}
	ps.Raids.Number = max(ps.Raids.Number, 1) // not the first one, which takes nothing
	// So that there is something to lose.
	if ore := h.oreFor(); ore != "" {
		if h.op != nil {
			if h.op.Storage == nil {
				h.op.Storage = map[catalog.ResourceID]int{}
			}
			h.storage = h.op.Storage
			free := int((h.op.StorageCapacity/2 - modular.ComputeStorageVolume(h.storage)) / catalog.Resources[ore].VolumePerUnit)
			if free > 0 {
				h.storage[ore] += free
			}
		}
	}
	w.startRaidLocked(ps, h, 60)
	return "Drones are on their way to " + h.name + " in " + w.stars[h.sysID].Name + ". Use this tool again to bring them at once.", nil
}

func (h *holding) oreFor() catalog.ResourceID {
	if h.op == nil {
		return ""
	}
	return h.op.PrimaryResource
}
