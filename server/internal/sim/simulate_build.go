package sim

import (
	"maps"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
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
			s.store(b)
			s.do(b, "EQUIP_HULL", map[string]any{"hullId": g.hull})
		}
		switch {
		case g.hull == catalog.HullMeridian:
			b.meridianHours = b.playedSec / 3600
			b.reach("Meridian")
		case g.module == "drive_t3":
			b.drive3Hours = b.playedSec / 3600
			b.reach("Drive III")
		case catalog.Modules[g.module].Slot == catalog.SlotWard:
			s.fitWard(b, g.module)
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
	parts := catalog.Recipes[crate].Needs
	if slices.ContainsFunc(b.ps.Jobs, func(j catalog.ProductionJob) bool { return parts[j.Makes] > 0 }) {
		return false, true
	}
	short := s.planCrate(b, crate, b.has).Missing
	if s.now < b.hiddenAgain && slices.ContainsFunc(hiddenOres, func(rid catalog.ResourceID) bool { return short[rid] > 0 }) {
		b.saving = "" // they build something else until it is worth looking again
		return false, true
	}
	if len(short) > 0 {
		return s.makeSome(b, parts) || s.fetchOre(b, short), true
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

// made is how much this player has of what comes out of a workshop.
func (b *simPlayer) made(rid catalog.ResourceID) int {
	if !catalog.Resources[rid].Made() {
		return 0
	}
	return b.has(rid)
}

// makeSome makes what it can of some goods while there is not enough ore for all of them, once the ore fills
// most of the warehouse.
func (s *simulation) makeSome(b *simPlayer, goods map[catalog.ResourceID]int) bool {
	home := catalog.CoreHomeSystemID
	if modular.ComputeStorageVolume(b.ps.Warehouses[home]) < 0.6*b.ps.warehouseSize(home) {
		return false
	}
	for _, rid := range catalog.ResourceOrder {
		if _, ok := catalog.Recipes[rid]; !ok {
			continue
		}
		for n := min(goods[rid]-b.has(rid), 100); n > 0; n /= 2 {
			if len(s.planGoods(b, rid, n, b.has).Missing) == 0 {
				return s.do(b, "START_JOB", map[string]any{"makes": rid, "count": n, "deep": true})
			}
		}
	}
	return false
}

// reserved is the ore this player keeps for what they are saving up to build.
func (s *simulation) reserved(b *simPlayer, rid catalog.ResourceID) int {
	if b.saving == "" {
		return s.wished(b, rid)
	}
	return s.wished(b, rid) + s.planCrate(b, b.saving, b.made).Missing[rid]
}

// fetchOre flies to the nearest known system with ore that is short and fills the hold with it, or
// looks for one. It is false if there is nowhere left to look.
func (s *simulation) fetchOre(b *simPlayer, short map[catalog.ResourceID]int) bool {
	if s.now < b.oreAgain || s.broke(b) {
		return false
	}
	for _, rid := range hiddenOres {
		if short[rid] > 0 {
			return s.fetchHidden(b, rid, short)
		}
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
	mined, left := 0, maps.Clone(short) // short already allows for what is in the hold
	inst := s.system(at)
	for i := len(inst.State.Asteroids) - 1; i >= 0; i-- {
		a := inst.State.Asteroids[i]
		units := min(a.Amount, left[a.ResourceID], s.w.cargoFitLocked(b.ps, a.ResourceID))
		if units <= 0 {
			continue
		}
		b.spend(simApproachSec + float64(units)/stats.MiningYieldPerSec)
		s.w.mineAsteroidLocked(b.ps, inst, i, units)
		mined += units
		left[a.ResourceID] -= units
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

// fitWard puts a new ward in the last bay of the pilot's Meridian, the one ship that gets everywhere with it.
func (s *simulation) fitWard(b *simPlayer, id string) {
	ship := b.ps.Player.ShipOf(catalog.HullMeridian)
	if ship == nil {
		return
	}
	s.do(b, "FIT_PART", map[string]any{"shipId": ship.ID, "slot": "bay", "index": len(ship.Bays) - 1, "partId": id})
	at := 0
	if id == "ward_t3" {
		at = 1
	}
	b.wardHours[at] = b.playedSec / 3600
	b.reach(catalog.Modules[id].Name)
}

var hiddenOres = []catalog.ResourceID{catalog.ResourceVoidglass, catalog.ResourceChronite, catalog.ResourceNeutronium}

// boardWithParts changes ships. The new one takes over the parts of the old, but keeps what is in its last bay.
func (s *simulation) boardWithParts(b *simPlayer, to *catalog.Ship) {
	was := b.ps.Player.Flown()
	core, mounts, bays := maps.Clone(was.Core), slices.Clone(was.Mounts), slices.Clone(was.Bays)
	id, places, last := to.ID, len(to.Mounts), len(to.Bays)-1
	if !s.do(b, "BOARD_SHIP", map[string]any{"shipId": id}) {
		return
	}
	fit := func(slot string, index int, part string) {
		if part != "" && catalog.Modules[part].Slot != catalog.SlotWard {
			s.do(b, "FIT_PART", map[string]any{"shipId": id, "slot": slot, "index": index, "partId": part})
		}
	}
	for _, slot := range []catalog.ModuleSlot{catalog.SlotDrive, catalog.SlotShield, catalog.SlotScanner} {
		fit(string(slot), 0, core[slot])
	}
	for i, part := range mounts[:min(len(mounts), places)] {
		fit("mount", i, part)
	}
	for i, part := range bays[:min(len(bays), last)] {
		fit("bay", i, part)
	}
}

// fetchHidden looks for a very rare ore as a pilot does: they ping from system to system, visit the systems in a
// circle until one has a vein, and mine it. They keep what they come across for the same ward.
func (s *simulation) fetchHidden(b *simPlayer, rid catalog.ResourceID, short map[catalog.ResourceID]int) bool {
	if s.now < b.oreAgain || s.broke(b) {
		return false
	}
	p := &b.ps.Player
	if best := p.ShipOf(catalog.HullMeridian); best != nil && best.ID != p.ShipID {
		s.store(b)
		home := p.ShipID
		s.boardWithParts(b, best)
		defer func() {
			if old := slices.IndexFunc(p.Ships, func(sh catalog.Ship) bool { return sh.ID == home }); old >= 0 && p.DockedStationID != nil {
				s.boardWithParts(b, &p.Ships[old])
			}
		}()
	}
	s.do(b, "REFUEL", nil)
	stats := s.w.computeStats(b.ps)
	if p.Fuel < 0.95*stats.MaxFuel {
		return false
	}
	b.doing = "very rare ore"
	safe := func(id string) bool { return s.w.stars[id].HazardLevel <= stats.HazardRating }
	// The app shows these: circles with systems to visit, and veins of this ore that had some left.
	left := maps.Clone(short)
	wanted := func() func(id string) bool {
		marked := map[string]bool{}
		for _, r := range s.w.readingsLocked(b.ps) {
			old := s.now*1000-float64(r.SeenAtMs) > catalog.Resources[rid].RefillHours*3600_000/2
			if r.SystemID == "" {
				s.w.starIndex.Near(r.X, r.Y, r.RadiusLY, func(st catalog.StarSystemDef, _ float64) {
					at, been := b.deepScanned[st.ID]
					if st.Security == catalog.SecurityDeepVoid && !(been && s.now-at < 7*simDaySec) {
						marked[st.ID] = true
					}
				})
			} else if r.Ore == "" || r.Ore == rid && (r.Left > 0 || old) {
				marked[r.SystemID] = true
			}
		}
		return func(id string) bool { return safe(id) && marked[id] }
	}
	route := s.routeTo(b, stats, wanted())
	if route == nil {
		// The next place to ping from is half a ping away from the last ones.
		reach := stats.ScanRangeLY * catalog.Rules.DeepVeins.PingShare
		route = s.routeTo(b, stats, func(id string) bool {
			// They know from the wiki how far out an ore begins.
			if !safe(id) || catalog.Resources[rid].Spread[universe.RingOf(s.w.stars[id])] <= 0 {
				return false
			}
			for other, at := range b.deepScanned {
				if s.now-at < 7*simDaySec && starDist(s.w.stars[id], s.w.stars[other]) < reach/2 {
					return false
				}
			}
			return true
		})
	}
	if route == nil {
		// Nothing on their map is that far out yet, so they scan their way there.
		var edge *catalog.StarSystemDef
		for id := range b.ps.Charted {
			st := s.w.stars[id]
			if _, been := b.deepScanned[id]; !been && safe(id) && (edge == nil || st.DistanceLY > edge.DistanceLY || st.DistanceLY == edge.DistanceLY && id < edge.ID) &&
				s.iceIn(id) >= 0 {
				edge = &st
			}
		}
		if edge != nil {
			route = s.routeTo(b, stats, func(id string) bool { return id == edge.ID })
		}
	}
	if route == nil {
		b.hiddenAgain = s.now + 6*3600
		return false
	}
	moved, flying := false, true
	for leg := 0; len(route) > 0 && flying; leg++ {
		for i, id := range route {
			if !s.jump(b, id) {
				flying = false
				break
			}
			moved = true
			s.scan(b)
			b.deepScanned[id] = s.now
			if i == len(route)-1 || len(s.w.deepLocked().bySystem[id]) > 0 {
				s.mineHidden(b, stats, left)
			}
			s.refuelFromIce(b, stats)
		}
		if left[rid] <= 0 || leg == simSearchLegs {
			break
		}
		// On to the next system of the circle, as long as it is close by.
		if route = s.routeFrom(b, b.ps.CurrentSystemID, stats, wanted()); len(route) > 3 {
			break
		}
	}
	back := s.routeTo(b, stats, func(id string) bool { return id == b.ps.CurrentSystemID })
	for i := len(back) - 2; i >= 0; i-- {
		if !s.jump(b, back[i]) {
			break
		}
		s.refuelFromIce(b, stats)
	}
	s.goHome(b)
	if !moved {
		b.oreAgain = s.now + 1800
	}
	return true
}

// simSearchLegs is how many more places a scripted pilot goes to on one search.
const simSearchLegs = 8

// mineHidden takes what is left to fetch of the ores in this system.
func (s *simulation) mineHidden(b *simPlayer, stats catalog.ComputedShipStats, left map[catalog.ResourceID]int) {
	inst := s.system(b.ps.CurrentSystemID)
	for i := len(inst.State.Asteroids) - 1; i >= 0; i-- {
		a := inst.State.Asteroids[i]
		units := min(a.Amount, left[a.ResourceID], s.w.cargoFitLocked(b.ps, a.ResourceID))
		if units <= 0 {
			continue
		}
		sec := float64(units) / stats.MiningYieldPerSec / miningSpeed(a.ResourceID)
		if catalog.Resources[a.ResourceID].Hidden {
			sec += simFightSec // drones come before it is done
		}
		b.spend(simApproachSec + sec)
		s.w.mineAsteroidLocked(b.ps, inst, i, units)
		left[a.ResourceID] -= units
	}
}
