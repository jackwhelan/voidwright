package sim

import (
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// Scripted players build what no shop sells: they fetch the ore, make everything at Cradle and unpack it.

// crateOf is the crate a goal comes in, if it has to be built.
func crateOf(g simGoal) (catalog.ResourceID, bool) {
	inside := g.module + string(g.hull)
	if !catalog.Modules[g.module].BuiltOnly && !catalog.Hulls[g.hull].BuiltOnly {
		return "", false
	}
	for _, rid := range catalog.ResourceOrder {
		if catalog.Resources[rid].Unpacks == inside {
			return rid, true
		}
	}
	return "", false
}

// build takes the next step towards a crate, and reports whether there was one to take. When there
// is not, waiting is true if other goals can go on meanwhile, and false if it only takes credits.
func (s *simulation) build(b *simPlayer, g simGoal, crate catalog.ResourceID) (acted, waiting bool) {
	if b.has(crate) > 0 {
		if !s.do(b, "UNPACK_GEAR", map[string]any{"resourceId": crate}) {
			return false, true
		}
		if g.hull != "" {
			s.do(b, "DEPOSIT_GOODS", nil)
			s.do(b, "EQUIP_HULL", map[string]any{"hullId": g.hull})
		}
		switch {
		case g.hull == catalog.HullMeridian:
			b.meridianHours = b.playedSec / 3600
			b.reach("Meridian")
		case g.module == "drive_t3":
			b.drive3Hours = b.playedSec / 3600
			b.reach("Drive III")
		}
		return true, false
	}
	if !hasResearch(b.ps, catalog.Recipes[crate].Requires) || slices.ContainsFunc(b.ps.Jobs, func(j catalog.ProductionJob) bool { return j.Makes == crate }) {
		return false, true
	}
	if b.saving != crate {
		if b.saving != "" {
			return false, true // one thing at a time
		}
		b.saving = crate
	}
	short := s.planCrate(b, crate, b.has).Missing
	if len(short) > 0 {
		return s.fetchOre(b, short), true
	}
	if !s.do(b, "START_JOB", map[string]any{"makes": crate, "count": 1, "deep": true}) {
		return false, false
	}
	b.saving = ""
	return true, false
}

func (s *simulation) planCrate(b *simPlayer, crate catalog.ResourceID, stock func(catalog.ResourceID) int) catalog.JobPlan {
	return catalog.PlanJob(crate, 1, true, stock, func(r catalog.RecipeDef) bool { return hasResearch(b.ps, r.Requires) })
}

// reserved is the ore this player keeps for what they are saving up to build.
func (s *simulation) reserved(b *simPlayer, rid catalog.ResourceID) int {
	if b.saving == "" {
		return s.wished(b, rid)
	}
	return s.wished(b, rid) + s.planCrate(b, b.saving, func(catalog.ResourceID) int { return 0 }).Missing[rid]
}

// fetchOre flies to the nearest known system with ore that is short and fills the hold with it, or
// looks for one. It is false if there is nowhere left to look.
func (s *simulation) fetchOre(b *simPlayer, short map[catalog.ResourceID]int) bool {
	if s.now < b.oreAgain || s.broke(b) {
		return false
	}
	stats := s.w.computeStats(b.ps)
	if b.ps.Player.Fuel < 0.95*stats.MaxFuel {
		return false // earn some fuel money first
	}
	safe := func(id string) bool { return s.w.stars[id].HazardLevel <= stats.HazardRating }
	var route []string
	for _, rid := range slices.Backward(catalog.ResourceOrder) {
		if short[rid] == 0 {
			continue
		}
		vein := func(a catalog.AsteroidNode) bool { return a.ResourceID == rid && a.Amount >= min(10, short[rid]) }
		if slices.ContainsFunc(s.system(catalog.CoreHomeSystemID).State.Asteroids, vein) {
			break // right outside
		}
		route = s.routeTo(b, stats, func(id string) bool {
			return safe(id) && slices.Contains(universe.OresIn(s.w.stars[id]), rid) && slices.ContainsFunc(s.system(id).State.Asteroids, vein)
		})
		if route == nil {
			s.scan(b)
			route = s.routeTo(b, stats, func(id string) bool { return safe(id) && !b.scanned[id] })
		}
		if route != nil {
			break
		}
	}
	at := catalog.CoreHomeSystemID
	for i, id := range route {
		if !s.jump(b, id) {
			route = route[:i]
			break
		}
		at = id
		s.scan(b)
		s.refuelFromIce(b, stats)
	}
	if b.docked() {
		s.do(b, "UNDOCK", nil)
	}
	b.doing = "ore to build with"
	mined := 0
	inst := s.system(at)
	for i := len(inst.State.Asteroids) - 1; i >= 0; i-- {
		a := inst.State.Asteroids[i]
		units := min(a.Amount, short[a.ResourceID]-b.ps.Player.Cargo[a.ResourceID], s.w.cargoFitLocked(b.ps, a.ResourceID))
		if units <= 0 {
			continue
		}
		b.spend(simApproachSec + float64(units)/stats.MiningYieldPerSec)
		s.w.mineAsteroidLocked(b.ps, inst, i, units)
		mined += units
	}
	for i := len(route) - 2; i >= 0; i-- {
		if !s.jump(b, route[i]) {
			break
		}
		s.refuelFromIce(b, stats)
	}
	s.goHome(b)
	if mined == 0 && len(route) == 0 {
		b.oreAgain = s.now + 1800
	}
	return true
}
