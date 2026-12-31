package planet

import (
	"cmp"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// BuildNPCTown finds the best place on a planet for a colony that no player owns, and builds it there
// by the rules players build by. op comes with its stage and people. It must keep its distance from
// the others there. False means there is no room.
func BuildNPCTown(op *catalog.OutpostState, s *Surface, hazard int, others []*catalog.OutpostState) bool {
	type spot struct{ hex, worth int }
	var spots []spot
	for hex := range len(s.Terrain) {
		if s.VaultHex == hex || !catalog.TerrainByChar[s.Terrain[hex]].Buildable {
			continue
		}
		if slices.ContainsFunc(others, func(o *catalog.OutpostState) bool {
			return o.Hex != nil && Distance(*o.Hex, hex, s.Width, true) < catalog.Planets.Settlement.MinDistance
		}) {
			continue
		}
		worth := GroundGrowth(s, hex)
		for _, h := range Within(hex, stageOf(op).Border, s.Width, s.Height) {
			if s.Deposits[h].Size > 0 {
				worth += 10
			}
			if catalog.TerrainByChar[s.Terrain[h]].Buildable {
				worth += 4
			}
		}
		spots = append(spots, spot{hex, worth})
	}
	slices.SortStableFunc(spots, func(a, b spot) int { return cmp.Compare(b.worth, a.worth) })
	for _, at := range spots[:min(len(spots), 10)] {
		op.Hex, op.Buildings, op.Roads = &at.hex, nil, nil
		if op.SiteGrowth = GroundGrowth(s, at.hex); layOut(op, s, hazard, others) {
			Rebuild(op, s)
			return true
		}
	}
	return false
}

// layOut places a colony's buildings, and reports whether its people have homes.
func layOut(op *catalog.OutpostState, s *Surface, hazard int, others []*catalog.OutpostState) bool {
	level, best := max(1, op.Stage), min(op.Stage+1, catalog.BuildingLevels)
	near := Borders(op, s)
	slices.SortStableFunc(near, func(a, b int) int {
		return cmp.Compare(Distance(*op.Hex, a, s.Width, true), Distance(*op.Hex, b, s.Width, true))
	})
	place := func(kind string, level int, ok func(hex int) bool) bool {
		for _, h := range near {
			if ok != nil && !ok(h) || CheckSpot(op, s, others, h) != "" {
				continue
			}
			op.Buildings = append(op.Buildings, catalog.Building{Hex: h, Kind: kind, Level: level})
			if TryTown(op, s) == "" {
				return true
			}
			op.Buildings = op.Buildings[:len(op.Buildings)-1]
		}
		return false
	}
	// Deposits are kept for mines, and everything gets a generator first if it needs one.
	free := func(hex int) bool { return s.Deposits[hex].Size == 0 }
	build := func(kind string, level int, ok func(hex int) bool) bool {
		return place(kind, level, ok) || place("generator", best, free) && place(kind, level, ok)
	}
	defence := min(hazard, catalog.BuildingLevels)
	if defence > 0 && !(build("storm_shield", defence, free) && build("turret", defence, free)) {
		return false
	}
	for float64(TownWorks(op, s).Homes) < math.Ceil(op.Population) {
		if !build("habitat", best, free) {
			return false
		}
	}
	build("farm", level, func(h int) bool { return free(h) && s.Fertile[h] })
	for range catalog.Town.Stages[op.Stage].Mines {
		build(catalog.BuildingMine, level, nil)
	}
	for _, kind := range []string{"farm", "warehouse", "clinic", "park", "lab"} {
		if !slices.ContainsFunc(op.Buildings, func(b catalog.Building) bool { return b.Kind == kind }) {
			build(kind, level, free)
		}
	}
	return true
}
