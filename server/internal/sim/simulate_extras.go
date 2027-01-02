package sim

import (
	"maps"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// What scripted players do besides mining, building and growing: trips with a crew, jobs for NPC colonies,
// repairs after raids, grand projects and monuments.

const (
	simProject  = "project" // a wish to bring goods for a grand project
	simCrew     = 3
	simTripSec  = 400  // about 85 steps and 16 choices
	simTripCost = 1560 // supplies for three, and equipment that is used up
	simTripDead = 0.017
	simGiveMost = 5000 // the worth of goods brought to a project at a time
	simGiveBack = 5000 // credits that are worth a flight to a project
)

// simTripFinds is what the scripted explorer in internal/planet/crew_test.go brings home from a trip, on average.
var simTripFinds = map[catalog.ResourceID]float64{
	"deuterium": 31.4, "data": 22.1, "helion3": 11.9, "titanite": 10.1, "ferrite": 6.1, "silicate": 5.9, "cobalt": 5.7, "carbon": 4.9,
	"biosample": 4, "maintenance_parts": 3.5, "food": 2.5, "circuitry": 2.5, "aetherite": 2.2, "glass": 1.3, "alloy": 1, "data_precursor": 0.6,
	"iridium": 0.5, "thorium": 0.5, "hull_frame": 0.4, "consumer_goods": 0.3, "life_support": 0.2, "relic": 0.03,
}

// stopped is true for idle owners who buy nothing more after their first purchases.
func (s *simulation) stopped(b *simPlayer) bool { return s.opts.Stop && b.kind.name == "idle owner" }

// dayTrips is what a pilot does once a day: jobs for colonies if they are a hauler, and a trip with a crew.
func (s *simulation) dayTrips(b *simPlayer) bool {
	if s.opts.Plan != nil || s.stopped(b) || s.broke(b) {
		return false
	}
	return b.kind.name == "hauler" && s.haulJob(b) || s.crewTrip(b)
}

// crewTrip sends three people down to a planet near Cradle. The trip itself is not acted out.
func (s *simulation) crewTrip(b *simPlayer) bool {
	hire := catalog.Expeditions.Rules.HireCredits
	if !s.canExplore(b) || b.ps.Player.Credits < simPocketMoney+simTripCost+simCrew*hire {
		return false
	}
	now := s.w.now().UnixMilli()
	for _, m := range s.w.crewForHireLocked(b.ps) {
		if len(b.ps.Crew.Members) < simCrew {
			s.do(b, "HIRE_CREW", map[string]any{"crewId": m.ID})
		}
	}
	crew := b.ps.Crew.Members
	if len(crew) < simCrew || slices.ContainsFunc(crew, func(m catalog.CrewMember) bool { return m.ReadyMs > now }) {
		return false
	}
	b.doing = "trips with a crew"
	s.do(b, "UNDOCK", nil)
	s.w.payForCrewLocked(b.ps, simTripCost, "expedition_supplies")
	b.spend(2*simApproachSec + simTripSec)
	for i := range crew {
		crew[i].ReadyMs = now + int64(catalog.Expeditions.Rules.RestHours)*3600_000
	}
	if s.rng.Float64() < simTripDead {
		b.ps.Crew.Members = slices.Delete(crew, 0, 1)
	}
	finds := map[catalog.ResourceID]int{}
	for _, rid := range catalog.ResourceOrder {
		if n := int(simTripFinds[rid] + s.rng.Float64()); n > 0 {
			finds[rid] = n
		}
	}
	s.w.landFindsLocked(b.ps, finds)
	b.dock()
	return true
}

// haulJob does the job on Cradle's board that pays best after fuel, if there is one this ship can do in three jumps.
func (s *simulation) haulJob(b *simPlayer) bool {
	stats, home := s.w.computeStats(b.ps), s.w.stars[catalog.CoreHomeSystemID]
	if b.ps.Player.Fuel < 0.95*stats.MaxFuel {
		return false
	}
	var best catalog.HaulJob
	most := 0.0
	for _, j := range s.w.haulOffersLocked(b.ps) {
		from, to := s.w.stars[j.FromSystemID], s.w.stars[j.ToSystemID]
		if max(from.HazardLevel, to.HazardLevel) > stats.HazardRating || float64(j.Quantity)*catalog.Resources[j.ResourceID].VolumePerUnit > stats.CargoCapacity {
			continue
		}
		fuel, reach := 0.0, true
		for _, leg := range [][2]catalog.StarSystemDef{{home, from}, {from, to}, {to, home}} {
			ly := starDist(leg[0], leg[1])
			reach = reach && ly <= stats.JumpRangeLY
			fuel += float64(catalog.JumpFuelCost(ly, stats.FuelPerLY, leg[0].ClusterID != leg[1].ClusterID, false))
		}
		if gain := float64(j.RewardCredits) - fuel*catalog.Rules.Services.FuelPricePerUnit; reach && fuel <= stats.MaxFuel && gain > most {
			best, most = j, gain
		}
	}
	if most == 0 || !s.do(b, "TAKE_HAUL", map[string]any{"jobId": best.ID}) {
		return false
	}
	b.doing = "jobs for colonies"
	s.store(b)
	job := map[string]any{"jobId": best.ID}
	for _, stop := range []struct{ system, what string }{{best.FromSystemID, "LOAD_HAUL"}, {best.ToSystemID, "DELIVER_HAUL"}} {
		there := b.ps.CurrentSystemID == stop.system || s.jump(b, stop.system)
		b.spend(simApproachSec)
		b.dock() // wherever the colony loads: pilots here do not fly within a system
		if !there || !s.do(b, stop.what, job) {
			s.do(b, "DROP_HAUL", job)
			break
		}
	}
	s.goHome(b)
	return true
}

// mendRaided repairs what raids damaged.
func (s *simulation) mendRaided(b *simPlayer) (done bool) {
	for _, h := range s.w.raidableLocked(b.ps) {
		if cost, _, _ := s.w.repairCostLocked(b.ps, &h); h.damage.Slower > 0 && b.ps.Player.Credits > 4*cost {
			done = s.do(b, "REPAIR_HOLDING", map[string]any{"holdingId": h.id}) || done
		}
	}
	if len(s.w.wornLocked(b.ps)) > 0 {
		done = s.do(b, "RESTORE_DEFENCES", nil) || done
	}
	return done
}

// needsTurret is true for a colony that raids would take something from, while more turrets would help.
func (s *simulation) needsTurret(b *simPlayer, op *catalog.OutpostState) bool {
	star, h := s.w.stars[op.SystemID], outpostHolding(op)
	return star.Security != catalog.SecurityCore && op.DefenseLevel < catalog.OutpostUpgradeMaxLevel(catalog.UpgradeDefense) &&
		s.w.defencePointsLocked(b.ps)[op.SystemID] < raidNeed(b.ps, s.w.raidHazard(&h), 1)
}

// giveToProject begins a grand project in a city, and pays for it with what the pilot has over their savings.
func (s *simulation) giveToProject(b *simPlayer) bool {
	spare := b.ps.Player.Credits - planFloorCredits
	if spare < simGiveBack {
		return false
	}
	for i := range b.ps.Outposts {
		op := &b.ps.Outposts[i]
		if op.Stage < catalog.Projects.Stage || op.Hex == nil || op.Project != nil && (op.Project.Done || op.Project.Credits >= catalog.Projects.Credits) {
			continue
		}
		kind, spot := "", -1
		if op.Project == nil {
			if kind = s.nextProject(b); kind == "" {
				return false
			}
			if spot = planet.ProjectSpot(op, s.w.surfaceLocked(s.w.planetLocked(op.PlanetID)), s.w.othersOnLocked(op)); spot < 0 {
				continue
			}
		}
		if op.SystemID != b.ps.CurrentSystemID && !s.jump(b, op.SystemID) {
			return false
		}
		b.spend(60)
		ok := kind == "" || s.do(b, "START_PROJECT", map[string]any{"outpostId": op.ID, "kind": kind, "hex": spot})
		ok = ok && s.do(b, "GIVE_TO_PROJECT", map[string]any{"planetId": op.PlanetID, "hex": *op.Hex, "credits": min(spare, catalog.Projects.Credits-op.Project.Credits)})
		if op.SystemID != catalog.CoreHomeSystemID {
			s.goHome(b)
		}
		return ok
	}
	return false
}

// nextProject is a grand project that a pilot doesn't have yet and can make the goods for.
func (s *simulation) nextProject(b *simPlayer) string {
	for _, def := range catalog.Projects.Projects {
		if s.canMake(b, def.Goods) && !slices.ContainsFunc(b.ps.Outposts, func(op catalog.OutpostState) bool { return op.Project != nil && op.Project.Kind == def.ID }) {
			return def.ID
		}
	}
	return ""
}

// projectWish is the next load of goods for a project that was begun.
func (s *simulation) projectWish(b *simPlayer, op *catalog.OutpostState) *simWish {
	if op.Project == nil || op.Project.Done {
		return nil
	}
	for _, rid := range catalog.ResourceOrder {
		if left := catalog.ProjectsByID[op.Project.Kind].Goods[rid] - op.Project.Given[rid]; left > 0 {
			res := catalog.Resources[rid]
			fits := min(simGiveMost/int(res.BasePrice), int(s.w.computeStats(b.ps).CargoCapacity/res.VolumePerUnit))
			return &simWish{outpost: op.ID, kind: simProject, goods: map[catalog.ResourceID]int{rid: min(left, max(1, fits))}}
		}
	}
	return nil
}

// raiseMonument is what pilots with credits to spare do for show: one in every system of the Core, nearest first.
func (s *simulation) raiseMonument(b *simPlayer) bool {
	cost := catalog.Monuments.Credits
	if b.statue == "" {
		if b.ps.Player.Credits < cost+planFloorCredits {
			return false
		}
		for i := range catalog.Monuments.Monuments {
			def := catalog.Monuments.Monuments[(len(b.ps.Monuments)+i)%len(catalog.Monuments.Monuments)]
			if def.Space && s.canMake(b, def.Goods) { // these pilots build them in space
				b.statue = def.ID
				break
			}
		}
		if b.statue == "" {
			return false
		}
	}
	goods := catalog.MonumentsByID[b.statue].Goods
	if ready, acted := s.makeGoods(b, goods); !ready {
		return acted
	}
	if b.ps.Player.Credits < cost {
		return false
	}
	stats, home := s.w.computeStats(b.ps), s.w.stars[catalog.CoreHomeSystemID]
	for _, star := range s.coreByDistance() {
		if starDist(home, star) > stats.JumpRangeLY || s.w.monumentsInLocked(star.ID) >= catalog.Monuments.Spots {
			continue
		}
		if mine, _ := monumentHere(b.ps, star.ID); mine != nil {
			continue
		}
		b.doing = "monuments"
		if star.ID != home.ID && !s.carryAll(b, star.ID, goods) {
			return true
		}
		if s.do(b, "BUILD_MONUMENT", map[string]any{"kind": b.statue}) {
			b.statue = ""
			b.monuments++
		}
		s.goHome(b)
		return true
	}
	return false
}

// carryAll brings goods from Cradle to another system in as many flights as their volume takes, and leaves the
// pilot there. Only Cradle has a warehouse, so a real pilot would do it at once in a Freighter.
func (s *simulation) carryAll(b *simPlayer, to string, goods map[catalog.ResourceID]int) bool {
	s.store(b)
	if !s.jump(b, to) {
		return false
	}
	flights := math.Ceil(modular.ComputeStorageVolume(goods) / s.w.computeStats(b.ps).CargoCapacity)
	leg := float64(catalog.ComputeJumpDurationSec(starDist(s.w.stars[catalog.CoreHomeSystemID], s.w.stars[to]), false, false))
	b.spend(simApproachSec + 2*(flights-1)*(leg+catalog.Rules.Travel.SpoolSec+simApproachSec))
	for rid, n := range goods {
		b.ps.takeFromWarehouse(catalog.CoreHomeSystemID, rid, n)
		b.ps.addToWarehouse(to, rid, n)
	}
	return true
}

// store empties the hold into the warehouse here, as far as there is room.
func (s *simulation) store(b *simPlayer) {
	for rid := range maps.Clone(b.ps.Player.Cargo) {
		s.do(b, "DEPOSIT_GOODS", map[string]any{"resourceId": rid})
	}
}

// makeGoods takes the next step towards having goods at Cradle. Without one it takes something they have to wait for.
func (s *simulation) makeGoods(b *simPlayer, goods map[catalog.ResourceID]int) (ready, acted bool) {
	for _, rid := range catalog.ResourceOrder {
		n := goods[rid] - b.has(rid)
		if n <= 0 {
			continue
		}
		if slices.ContainsFunc(b.ps.Jobs, func(j catalog.ProductionJob) bool { return j.Makes == rid }) {
			return false, false
		}
		if plan := s.planGoods(b, rid, n, b.has); len(plan.Missing) > 0 {
			return false, s.makeSome(b, goods) || s.fetchOre(b, plan.Missing)
		}
		return false, s.do(b, "START_JOB", map[string]any{"makes": rid, "count": min(n, 100), "deep": true})
	}
	return true, false
}

// keepFor is how much of something it takes to have goods, as ore and as what is made of it.
func (s *simulation) keepFor(b *simPlayer, goods map[catalog.ResourceID]int, rid catalog.ResourceID) int {
	keep := goods[rid]
	for made, n := range goods {
		if n -= b.made(made); n > 0 {
			keep += s.planGoods(b, made, n, func(catalog.ResourceID) int { return 0 }).Missing[rid]
		}
	}
	return keep
}

// showOff spends what a pilot has over their savings on grand projects and monuments. Making the goods for a
// monument waits until there is nothing to expand with, but rich pilots do half of each.
func (s *simulation) showOff(b *simPlayer, first bool) bool {
	if s.opts.Plan != nil || s.stopped(b) && !s.opts.Monuments {
		return false
	}
	if !first {
		return s.raiseMonument(b)
	}
	rich := b.ps.Player.Credits >= catalog.Monuments.Credits+planFloorCredits
	return !s.stopped(b) && s.giveToProject(b) || rich && s.rng.Intn(2) == 0 && s.raiseMonument(b)
}
