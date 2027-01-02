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
			return Occupied(o, hex, s.Width) || o.Hex != nil && Distance(*o.Hex, hex, s.Width, true) < catalog.Planets.Settlement.MinDistance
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
			AddPort(op, s, others)
			return true
		}
	}
	return false
}

// townBuilder adds buildings to a colony, the nearest to its Hub first.
type townBuilder struct {
	op     *catalog.OutpostState
	s      *Surface
	others []*catalog.OutpostState
	near   []int
	best   int // the highest level that its stage builds homes and generators at
}

func newTownBuilder(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) *townBuilder {
	near := Borders(op, s)
	slices.SortStableFunc(near, func(a, b int) int {
		return cmp.Compare(Distance(*op.Hex, a, s.Width, true), Distance(*op.Hex, b, s.Width, true))
	})
	return &townBuilder{op, s, others, near, min(op.Stage+1, catalog.BuildingLevels)}
}

func (t *townBuilder) place(kind string, level int, ok func(hex int) bool) bool {
	for _, h := range t.near {
		if ok != nil && !ok(h) || CheckSpot(t.op, t.s, t.others, h) != "" {
			continue
		}
		t.op.Buildings = append(t.op.Buildings, catalog.Building{Hex: h, Kind: kind, Level: level})
		if TryTown(t.op, t.s) == "" {
			return true
		}
		t.op.Buildings = t.op.Buildings[:len(t.op.Buildings)-1]
	}
	return false
}

// free is whether a hex has no deposit. Those are kept for mines.
func (t *townBuilder) free(hex int) bool { return t.s.Deposits[hex].Size == 0 }

// build adds a generator first if it needs one.
func (t *townBuilder) build(kind string, level int, ok func(hex int) bool) bool {
	return t.place(kind, level, ok) || t.place("generator", t.best, t.free) && t.place(kind, level, ok)
}

// improve raises one building of a kind, or of any kind, that is below a level.
func (t *townBuilder) improve(kind string, level int) bool {
	for i := range t.op.Buildings {
		b := &t.op.Buildings[i]
		if b.Level >= level || kind != "" && b.Kind != kind {
			continue
		}
		was := b.Level
		b.Level = level
		if TryTown(t.op, t.s) == "" || kind != "generator" && t.place("generator", t.best, t.free) && TryTown(t.op, t.s) == "" {
			return true
		}
		t.op.Buildings[i].Level = was // adding one may have moved them
	}
	return false
}

// extras are what a colony has besides homes and protection.
func (t *townBuilder) extras() {
	level := max(1, t.op.Stage)
	count := func(kind string) (n int) {
		for _, b := range t.op.Buildings {
			if b.Kind == kind {
				n++
			}
		}
		return n
	}
	if count("farm") == 0 {
		t.build("farm", level, func(h int) bool { return t.free(h) && t.s.Fertile[h] })
	}
	for range catalog.Town.Stages[t.op.Stage].Mines - count(catalog.BuildingMine) {
		t.build(catalog.BuildingMine, level, nil)
	}
	for _, kind := range []string{"farm", "warehouse", "clinic", "park", "lab"} {
		if count(kind) == 0 {
			t.build(kind, level, t.free)
		}
	}
}

// layOut places a colony's buildings, and reports whether its people have homes.
func layOut(op *catalog.OutpostState, s *Surface, hazard int, others []*catalog.OutpostState) bool {
	t := newTownBuilder(op, s, others)
	defence := min(hazard, catalog.BuildingLevels)
	if defence > 0 && !(t.build("storm_shield", defence, t.free) && t.build("turret", defence, t.free)) {
		return false
	}
	for float64(TownWorks(op, s).Homes) < math.Ceil(op.Population) {
		if !t.build("habitat", t.best, t.free) {
			return false
		}
	}
	t.extras()
	return true
}

// AddHomes gives a colony that no player owns one more or one better Habitat, on free land within its
// borders. False means there is no room.
func AddHomes(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) bool {
	next := copyTown(op)
	t := newTownBuilder(&next, s, others)
	if !t.improve("habitat", t.best) && !t.build("habitat", t.best, t.free) {
		return false
	}
	op.Buildings = next.Buildings
	rebuildProtected(op, s)
	return true
}

// RaiseStage takes a colony that no player owns to its next stage, with what that adds.
func RaiseStage(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) {
	next := copyTown(op)
	next.Stage++
	t := newTownBuilder(&next, s, others)
	for t.improve("generator", t.best) {
	}
	t.extras()
	for t.improve("", min(next.Stage, catalog.BuildingLevels)) {
	}
	op.Stage, op.Buildings = next.Stage, next.Buildings
	rebuildProtected(op, s)
	AddPort(op, s, others)
}

// rebuildProtected keeps the protection that one taken over from a player got without buildings.
func rebuildProtected(op *catalog.OutpostState, s *Surface) {
	had := op.DefenseLevel
	Rebuild(op, s)
	op.DefenseLevel = max(op.DefenseLevel, had)
}

func copyTown(op *catalog.OutpostState) catalog.OutpostState {
	next := *op
	next.Buildings = slices.Clone(op.Buildings)
	return next
}
