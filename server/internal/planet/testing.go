package planet

import (
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// What solo's test tools need, see internal/sim/testing_tools.go.

// Reveal makes a pilot know the whole planet, as if a rover had been everywhere.
func Reveal(g *Ground) {
	all := make([]int, len(g.Record.Known))
	for hex := range all {
		all[hex] = hex
	}
	learn(g.Record, all, knowRough|knowTerrain|knowDeposits|knowSites|explored)
}

// BestSpot is where people do best among the places where the pilot may settle, or -1.
func BestSpot(g *Ground, others []int) int {
	best := -1
	for hex := range g.Record.Known {
		if CheckSettlement(g, hex, others) == "" && (best < 0 || GroundGrowth(g.Surface, hex) > GroundGrowth(g.Surface, best)) {
			best = hex
		}
	}
	return best
}

// GrowTown moves a colony up a stage, if there is one, and gives it homes, people and supplies for it.
// It builds around what stands there, or in place of it if that leaves too little room.
func GrowTown(op *catalog.OutpostState, s *Surface, hazard int, others []*catalog.OutpostState) bool {
	next := *op
	next.Stage = min(op.Stage+1, len(catalog.Town.Stages)-1)
	if op.Works.Hazard > 0 {
		hazard = 0 // it has its storm shield
	}
	for _, clear := range []bool{false, true} {
		for _, share := range []float64{1, 0.75, 0.5} {
			next.Population = stageOf(&next).People * share
			next.Buildings, next.Roads = slices.Clone(op.Buildings), slices.Clone(op.Roads)
			if clear {
				next.Buildings, next.Roads, next.Port = nil, nil, nil
				if op.Monument != nil { // beside the Hub, or nothing would join it
					next.Monument = nil
					for _, hex := range Neighbors(*op.Hex, s.Width, s.Height, true) {
						if CheckMonument(&next, s, others, hex) == "" {
							next.Monument = &catalog.Monument{Kind: op.Monument.Kind, Hex: hex}
							break
						}
					}
				}
			}
			if !layOut(&next, s, hazard, others) {
				continue
			}
			if op.Port != nil && next.Port == nil { // it stood where it is cut off now
				if hex := PortSpot(&next, s, others); hex >= 0 {
					next.Port = &catalog.Port{Hex: hex, Level: 1, Access: op.Port.Access, Tax: op.Port.Tax}
				}
			}
			*op = next
			Rebuild(op, s)
			op.Morale, op.Short, op.ToldLow, op.Neglect = 100, nil, nil, 0
			op.Supplied = map[catalog.ResourceID]float64{}
			if op.Storage == nil {
				op.Storage = map[catalog.ResourceID]int{}
			}
			for _, n := range Needs(op) {
				op.Storage[n.ID], op.Supplied[n.ID] = max(op.Storage[n.ID], Reserve(op, n.ID)), 1
			}
			part := catalog.Town.Care.Part
			op.Stocked = true
			op.Storage[part] = max(op.Storage[part], int(math.Ceil(PartsPerDay(op)*catalog.Town.Care.FirstDays)))
			return true
		}
	}
	return false
}

// Fortify gives a colony the highest level of Storm Shield, and the power for it. It is for the test tools.
func Fortify(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) bool {
	next := copyTown(op)
	next.Roads = slices.Clone(op.Roads)
	b := &planner{newTownBuilder(&next, s, others)}
	b.best = catalog.BuildingLevels
	for range 30 {
		if WardShield(&next) != nil {
			op.Buildings, op.Roads = next.Buildings, next.Roads
			Rebuild(op, s)
			return true
		}
		step := b.raise("storm_shield", catalog.BuildingLevels)
		if b.count("storm_shield") == 0 {
			step = b.add("storm_shield")
		}
		if step == nil {
			return false
		}
		next.Roads = append(next.Roads, step.Roads...)
		if o := BuildingAt(&next, step.Hex); o != nil {
			o.Level = step.Level
		} else {
			next.Buildings = append(next.Buildings, catalog.Building{Hex: step.Hex, Kind: step.Kind, Level: step.Level})
		}
	}
	return false
}
