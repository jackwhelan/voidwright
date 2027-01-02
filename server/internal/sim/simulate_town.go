package sim

import (
	"maps"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// Scripted players grow their colonies one building at a time: they make the goods at Cradle, bring
// them over and place them.

// simWish is what a pilot wants to build next in one of their colonies.
type simWish struct {
	outpost string
	kind    string // empty for the next stage
	upgrade bool
	goods   map[catalog.ResourceID]int
}

// growTown takes the next step towards a pilot's oldest unfinished colony, and is false if there was
// nothing to do or it takes something they have to wait for.
func (s *simulation) growTown(b *simPlayer) bool {
	if b.wish == nil {
		for i := range b.ps.Outposts {
			if op := &b.ps.Outposts[i]; op.Tier == catalog.OutpostTierColony {
				if b.wish = s.nextWish(b, op); b.wish != nil {
					break
				}
			}
		}
		if b.wish == nil {
			return false
		}
	}
	op := b.ps.outpost(b.wish.outpost)
	if op == nil {
		b.wish = nil
		return false
	}
	if credits := s.wishCredits(b, op); b.ps.Player.Credits < credits*3/2 {
		return false
	}
	if ready, acted := s.makeGoods(b, b.wish.goods); !ready {
		return acted
	}
	s.carryWish(b, op)
	return true
}

func (s *simulation) planGoods(b *simPlayer, rid catalog.ResourceID, n int, stock func(catalog.ResourceID) int) catalog.JobPlan {
	return catalog.PlanJob(rid, n, true, stock, func(r catalog.RecipeDef) bool { return hasResearch(b.ps, r.Requires) })
}

// wished is how much of something a pilot keeps for the building they are working towards, and for a monument.
func (s *simulation) wished(b *simPlayer, rid catalog.ResourceID) int {
	keep := 0
	if b.wish != nil {
		keep = s.keepFor(b, b.wish.goods, rid)
	}
	if b.statue != "" {
		keep += s.keepFor(b, catalog.MonumentsByID[b.statue].Goods, rid)
	}
	return keep
}

func (s *simulation) wishCredits(b *simPlayer, op *catalog.OutpostState) int64 {
	w := b.wish
	if w.kind == "" {
		return catalog.StageCost(op.Stage+1, op.BuildPercent, b.ps.effect("buildCost"))
	}
	if w.kind == simSupplies || w.kind == simProject {
		return 0
	}
	if def := catalog.Ports.Building; w.kind == def.ID {
		level := 1
		if op.Port != nil {
			level = min(op.Port.Level+1, catalog.BuildingLevels)
		}
		credits, _ := catalog.BuildingCost(def, level, op.BuildPercent, b.ps.effect("buildCost"))
		return credits
	}
	level := 1
	if at := lowest(op, w.kind); w.upgrade && at >= 0 {
		level = op.Buildings[at].Level + 1
	}
	credits, _ := catalog.BuildingCost(catalog.BuildingsByID[w.kind], level, op.BuildPercent, b.ps.effect("buildCost"))
	return credits
}

// nextWish is what a colony needs most: supplies, or else something to build.
func (s *simulation) nextWish(b *simPlayer, op *catalog.OutpostState) *simWish {
	goods := map[catalog.ResourceID]int{}
	for _, n := range planet.Needs(op) {
		if _, met := op.Supplied[n.ID]; !met && !catalog.Resources[n.ID].Grown {
			goods[n.ID] = planet.Reserve(op, n.ID)
		}
	}
	if len(goods) == 0 {
		// A project and the rest of the city take turns.
		first, wish := s.projectWish(b, op), s.nextBuilding(b, op)
		if wish == nil || first != nil && s.rng.Intn(2) == 0 {
			return first
		}
		return wish
	}
	return &simWish{outpost: op.ID, kind: simSupplies, goods: goods}
}

const simSupplies = "supplies"

// nextBuilding is the next stage, power, homes, work or morale.
func (s *simulation) nextBuilding(b *simPlayer, op *catalog.OutpostState) *simWish {
	d := s.w.planetLocked(op.PlanetID)
	if planet.CheckStage(op, d.profile, hasResearch(b.ps, catalog.ResearchExtremeHabitats)) == "" && s.canMake(b, catalog.Town.Stages[op.Stage+1].Goods) {
		return &simWish{outpost: op.ID, goods: catalog.Town.Stages[op.Stage+1].Goods}
	}
	count, stage := map[string]int{}, catalog.Town.Stages[op.Stage]
	for _, bd := range op.Buildings {
		count[bd.Kind]++
	}
	ground := s.w.surfaceLocked(d)
	build := func(kind string) *simWish {
		_, goods := catalog.BuildingCost(catalog.BuildingsByID[kind], 1, 100, 1)
		return &simWish{outpost: op.ID, kind: kind, goods: goods}
	}
	upgrade := func(kind string) *simWish {
		at := lowest(op, kind)
		if at < 0 {
			return nil
		}
		_, goods := catalog.BuildingCost(catalog.BuildingsByID[kind], op.Buildings[at].Level+1, 100, 1)
		return &simWish{outpost: op.ID, kind: kind, upgrade: true, goods: goods}
	}
	full := len(op.Buildings) >= stage.Places
	if op.Stage > 0 && s.needsTurret(b, op) && op.Works.PowerMade-op.Works.PowerUsed > 0 {
		if !full {
			return build("turret")
		}
		if wish := upgrade("turret"); wish != nil {
			return wish
		}
	}
	if wish := s.portWish(b, op, ground); wish != nil {
		return wish
	}
	if op.Stage == len(catalog.Town.Stages)-1 {
		return s.nextInCity(op, ground, count, build, upgrade)
	}
	if op.Works.PowerMade-op.Works.PowerUsed < 3 {
		if !full {
			return build("generator")
		}
		return upgrade("generator")
	}
	if full {
		if planet.PopulationCap(op) < stage.People {
			return upgrade("habitat")
		}
		return nil
	}
	if count[catalog.BuildingMine] < stage.Mines && s.mineSpot(op, ground) != nil {
		return build(catalog.BuildingMine)
	}
	if planet.PopulationCap(op) < stage.People {
		return build("habitat")
	}
	if op.Population < stage.People/2 {
		return nil // no hands for more yet
	}
	if op.Stage > 0 && count["farm"] == 0 {
		return build("farm")
	}
	for _, kind := range []string{"clinic", "park", "warehouse", "lab"} {
		if count[kind] <= op.Stage/2 {
			return build(kind)
		}
	}
	return nil
}

// portWish is a spaceport, or its next level, once there is power and there are people for it.
func (s *simulation) portWish(b *simPlayer, op *catalog.OutpostState, ground *planet.Surface) *simWish {
	def, level, uses := catalog.Ports.Building, 1, 0
	if s.opts.NoPorts || op.Stage < catalog.Ports.Stage || planet.Staffed(op) < 0.9 {
		return nil
	}
	if op.Port != nil {
		if level = op.Port.Level + 1; level > catalog.BuildingLevels {
			return nil
		}
		uses = -def.Power[op.Port.Level-1]
	} else if planet.PortSpot(op, ground, s.w.othersOnLocked(op)) < 0 {
		return nil
	}
	if op.Works.PowerMade-op.Works.PowerUsed < -def.Power[level-1]-uses {
		return nil
	}
	_, goods := catalog.BuildingCost(def, level, 100, 1)
	if !s.canMake(b, goods) {
		return nil
	}
	return &simWish{outpost: op.ID, kind: def.ID, upgrade: level > 1, goods: goods}
}

// lowest is the building of a kind with the fewest levels, or -1 if none can be upgraded.
func lowest(op *catalog.OutpostState, kind string) int {
	at := -1
	for i, b := range op.Buildings {
		if b.Kind == kind && b.Level < catalog.BuildingLevels && (at < 0 || b.Level < op.Buildings[at].Level) {
			at = i
		}
	}
	return at
}

// canMake is whether a pilot has the research for some goods and all their parts.
func (s *simulation) canMake(b *simPlayer, goods map[catalog.ResourceID]int) bool {
	for rid, n := range goods {
		if !hasResearch(b.ps, catalog.Recipes[rid].Requires) {
			return false
		}
		for missing := range s.planGoods(b, rid, n, func(catalog.ResourceID) int { return 0 }).Missing {
			if _, made := catalog.Recipes[missing]; made {
				return false
			}
		}
	}
	return true
}

// nextInCity is power, food, homes, mines or morale. A city has room for all of them only if most
// buildings are upgraded.
func (s *simulation) nextInCity(op *catalog.OutpostState, ground *planet.Surface, count map[string]int, build, upgrade func(string) *simWish) *simWish {
	// About what 5,000 people need, with 4 mines and every building upgraded.
	most := map[string]int{"generator": 5, "habitat": 11, "farm": 2, catalog.BuildingMine: 4, "clinic": 2, "park": 4, "warehouse": 2, "lab": 4}
	more := func(kind string) *simWish {
		if count[kind] < most[kind] && len(op.Buildings) < catalog.Town.Stages[op.Stage].Places {
			return build(kind)
		}
		return upgrade(kind)
	}
	if op.Works.PowerMade-op.Works.PowerUsed < 4 {
		return more("generator")
	}
	// Count the farms as if all their hands were there, or a city would build ever more of them.
	if op.Works.Food < op.Population/100/catalog.Town.Needs[1].HoursPer100 {
		if wish := more("farm"); wish != nil {
			return wish
		}
	}
	if op.Population > planet.PopulationCap(op)*0.9 && planet.PopulationCap(op) < catalog.Town.Stages[op.Stage].People {
		return more("habitat")
	}
	if count[catalog.BuildingMine] < catalog.Town.Stages[op.Stage].Mines && s.mineSpot(op, ground) != nil {
		return build(catalog.BuildingMine)
	}
	if planet.Staffed(op) < 0.9 {
		return nil // no hands for more yet
	}
	for _, kind := range []string{"clinic", "park", "warehouse", "lab", catalog.BuildingMine} {
		if kind == catalog.BuildingMine && count[kind] == 0 {
			continue
		}
		if wish := more(kind); wish != nil {
			return wish
		}
	}
	return nil
}

// path is the shortest way over free ground from a colony to a hex, without the colony but with the hex.
func (s *simulation) path(op *catalog.OutpostState, ground *planet.Surface, to int) []int {
	free := func(hex int) bool { return planet.CheckSpot(op, ground, s.neighbours(op), hex) == "" }
	if !free(to) {
		return nil
	}
	from := map[int]int{to: -1}
	for next := []int{to}; len(next) > 0; next = next[1:] {
		for _, h := range planet.Neighbors(next[0], ground.Width, ground.Height, true) {
			if _, seen := from[h]; seen {
				continue
			}
			if h == *op.Hex || planet.BuildingAt(op, h) != nil || slices.Contains(op.Roads, h) {
				var out []int
				for at := next[0]; at >= 0; at = from[at] {
					out = append(out, at)
				}
				return out
			}
			if from[h] = next[0]; free(h) {
				next = append(next, h)
			}
		}
	}
	return nil
}

func (s *simulation) neighbours(op *catalog.OutpostState) (out []*catalog.OutpostState) {
	s.w.holdingsOnLocked(op.PlanetID, func(_ *PlayerSession, o *catalog.OutpostState) {
		if o != op {
			out = append(out, o)
		}
	})
	return out
}

// mineSpot is the way to the deposit in a colony's borders that is worth most.
func (s *simulation) mineSpot(op *catalog.OutpostState, ground *planet.Surface) (best []int) {
	worth, rare := 0.0, slices.ContainsFunc(op.Buildings, func(b catalog.Building) bool {
		return b.Kind == catalog.BuildingMine && catalog.Resources[ground.Deposits[b.Hex].ResourceID].Tier == 3
	})
	for _, hex := range planet.Borders(op, ground) {
		dep, ok := ground.Deposits[hex]
		if !ok || rare && catalog.Resources[dep.ResourceID].Tier == 3 {
			continue
		}
		value := float64(dep.Size) * catalog.Town.MinePerHour[catalog.Resources[dep.ResourceID].Tier-1] * float64(catalog.Resources[dep.ResourceID].BasePrice)
		if value > worth {
			if way := s.path(op, ground, hex); way != nil {
				best, worth = way, value
			}
		}
	}
	return best
}

// carryWish brings the goods to the colony and builds.
func (s *simulation) carryWish(b *simPlayer, op *catalog.OutpostState) {
	wish := b.wish
	b.wish = nil // whatever happens, think again next time
	for _, rid := range catalog.ResourceOrder {
		if n := wish.goods[rid] - b.ps.Player.Cargo[rid]; n > 0 && op.SystemID != catalog.CoreHomeSystemID {
			s.do(b, "WITHDRAW_GOODS", map[string]any{"resourceId": rid, "units": n})
		}
	}
	if op.SystemID != b.ps.CurrentSystemID && !s.jump(b, op.SystemID) {
		return
	}
	defer func() {
		if op.SystemID != catalog.CoreHomeSystemID {
			s.goHome(b)
		}
	}()
	b.spend(60)
	ground := s.w.surfaceLocked(s.w.planetLocked(op.PlanetID))
	switch {
	case wish.kind == simSupplies:
		for _, rid := range slices.Sorted(maps.Keys(wish.goods)) {
			s.do(b, "SUPPLY_COLONY", map[string]any{"outpostId": op.ID, "resourceId": rid, "units": wish.goods[rid]})
		}
	case wish.kind == simProject:
		for rid, n := range wish.goods {
			s.do(b, "GIVE_TO_PROJECT", map[string]any{"planetId": op.PlanetID, "hex": *op.Hex, "resourceId": rid, "units": n})
		}
	case wish.kind == catalog.Ports.Building.ID:
		if op.Port != nil {
			s.do(b, "UPGRADE_BUILDING", map[string]any{"outpostId": op.ID, "hex": op.Port.Hex})
		} else if hex := planet.PortSpot(op, ground, s.w.othersOnLocked(op)); hex >= 0 {
			s.do(b, "PLACE_BUILDING", map[string]any{"outpostId": op.ID, "kind": wish.kind, "hex": hex})
		}
	case wish.kind == "":
		s.do(b, "ADVANCE_STAGE", map[string]any{"outpostId": op.ID})
	case wish.upgrade:
		if at := lowest(op, wish.kind); at >= 0 {
			s.do(b, "UPGRADE_BUILDING", map[string]any{"outpostId": op.ID, "hex": op.Buildings[at].Hex})
		}
	case wish.kind == catalog.BuildingMine:
		if way := s.mineSpot(op, ground); way != nil {
			for _, hex := range way[:len(way)-1] {
				s.do(b, "BUILD_ROAD", map[string]any{"outpostId": op.ID, "hex": hex})
			}
			s.do(b, "PLACE_BUILDING", map[string]any{"outpostId": op.ID, "kind": wish.kind, "hex": way[len(way)-1]})
		}
	default:
		for _, hex := range planet.Borders(op, ground) {
			if _, deposit := ground.Deposits[hex]; deposit {
				continue // for a mine
			}
			if s.do(b, "PLACE_BUILDING", map[string]any{"outpostId": op.ID, "kind": wish.kind, "hex": hex}) {
				return
			}
		}
	}
}
