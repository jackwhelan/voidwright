package planet

import (
	"cmp"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Governors build a colony by a plan, by the rules that players build by. They add buildings and raise
// them. What stands there already counts, and nothing is ever moved or taken down.

// PlanStep is the next thing to build: a new building, with the roads to it, or a level more for one.
type PlanStep struct {
	Kind  string
	Hex   int
	Level int // that it has afterwards
	Roads []int
}

// NextStep is what a plan builds next in a colony. Without one, waits is whether there will be more to do
// once more people live there, and lacks the building that there is no place for.
func NextStep(op *catalog.OutpostState, s *Surface, hazard int, others []*catalog.OutpostState, plan catalog.PlanDef) (step *PlanStep, waits bool, lacks string) {
	next := copyTown(op)
	next.Roads = slices.Clone(op.Roads)
	b := &planner{newTownBuilder(&next, s, others)}
	stage, rules := stageOf(op), catalog.Colonies.Building
	try := func(kind string) bool {
		if step != nil {
			return true
		}
		if step = b.add(kind); step == nil && lacks == "" {
			lacks = kind
		}
		return step != nil
	}
	raise := func(kind string, most int) bool {
		if step == nil {
			step = b.raise(kind, min(most, catalog.BuildingLevels))
		}
		return step != nil
	}
	homes, works := float64(op.Works.Homes), b.works()

	// Homes come first once people look for them, and protection before anything that it protects.
	if homes < stage.People {
		if op.Population >= homes*rules.HomesFull {
			if raise("habitat", b.best) || try("habitat") {
				return step, false, ""
			}
		} else {
			waits = true
		}
	}
	if hazard > 0 && works > 0 {
		if b.count("storm_shield") == 0 && try("storm_shield") || raise("storm_shield", min(hazard, b.best)) {
			return step, false, ""
		}
	}
	// What the plan wants, as far as there will be people for the work. Room is kept for the homes and the
	// power that are still to come.
	for _, want := range plan.Wants {
		most := want.Count[op.Stage]
		if want.Kind == catalog.BuildingMine {
			most = min(most, stage.Mines)
		}
		if b.count(want.Kind) >= most || !b.staffed(want.Kind, 1) || !b.roomBeside(want.Kind) {
			continue
		}
		if try(want.Kind) {
			return step, false, ""
		}
	}
	// Then levels: what the plan is about, and the rest from the lowest.
	if b.staffed(plan.Focus, 0) && raise(plan.Focus, b.best) || raise("", b.best) {
		return step, false, ""
	}
	return nil, waits, lacks
}

type planner struct{ *townBuilder }

func (b *planner) count(kind string) (n int) {
	for _, o := range b.op.Buildings {
		if o.Kind == kind {
			n++
		}
	}
	return n
}

// works is how many buildings there are where people work.
func (b *planner) works() (n int) {
	for _, o := range b.op.Buildings {
		if len(catalog.BuildingsByID[o.Kind].Jobs) > 0 {
			n++
		}
	}
	return n
}

// staffed is whether the people of this stage, once all have come, are enough for one more level of a kind of
// building, or for a new one.
func (b *planner) staffed(kind string, level int) bool {
	jobs := TownWorks(b.op, b.s).Jobs
	def := catalog.BuildingsByID[kind]
	if level > 0 {
		jobs += catalog.At(def.Jobs, level)
	}
	return len(def.Jobs) == 0 || float64(jobs)*catalog.Colonies.Building.Workers <= stageOf(b.op).People*catalog.Town.WorkersShare
}

// roomBeside is whether a building leaves enough places for the homes of everyone who will live there, and
// for the power they use.
func (b *planner) roomBeside(kind string) bool {
	stage := stageOf(b.op)
	habitat, generator := catalog.BuildingsByID["habitat"], catalog.BuildingsByID["generator"]
	lacking := stage.People - float64(catalog.At(catalog.BuildingsByID[catalog.BuildingHub].Homes, 1))
	power := 0.0
	for _, o := range b.op.Buildings {
		level := o.Level
		if o.Kind == "habitat" {
			level = max(level, b.best)
			lacking -= float64(catalog.At(habitat.Homes, level))
		}
		if o.Kind == "generator" {
			level = max(level, b.best)
		}
		power += float64(catalog.At(catalog.BuildingsByID[o.Kind].Power, level))
	}
	homes := math.Ceil(math.Max(0, lacking) / float64(catalog.At(habitat.Homes, b.best)))
	power += homes*float64(catalog.At(habitat.Power, b.best)) + float64(catalog.At(catalog.BuildingsByID[kind].Power, 1)) +
		float64(catalog.At(catalog.BuildingsByID[catalog.BuildingHub].Power, 1))
	generators := math.Ceil(math.Max(0, -power) / float64(catalog.At(generator.Power, b.best)))
	return len(b.op.Buildings)+1+int(homes+generators) <= stage.Places
}

// add is the step to one more building of a kind, or to the generator that it needs first. Nil means that
// there is no place for it.
func (b *planner) add(kind string) *PlanStep {
	if len(b.op.Buildings) >= stageOf(b.op).Places {
		return nil
	}
	short := false // of power
	spots := b.spots(kind)
	for _, hex := range spots {
		if CheckSpot(b.op, b.s, b.others, hex) != "" {
			continue
		}
		roads, ok := b.way(hex)
		if !ok {
			continue
		}
		next := copyTown(b.op)
		next.Roads = append(slices.Clone(b.op.Roads), roads...)
		next.Buildings = append(next.Buildings, catalog.Building{Hex: hex, Kind: kind, Level: 1})
		if TryTown(&next, b.s) == "" {
			return &PlanStep{Kind: kind, Hex: hex, Level: 1, Roads: roads}
		}
		if w := TownWorks(&next, b.s); w.PowerUsed > w.PowerMade {
			short = true
			break // as it would be anywhere else
		}
	}
	if short && kind != "generator" {
		return b.power()
	}
	return nil
}

// power is the step to more of it.
func (b *planner) power() *PlanStep {
	if step := b.raise("generator", b.best); step != nil {
		return step
	}
	return b.add("generator")
}

// raise is the step to one level more for the lowest building of a kind, or of any kind.
func (b *planner) raise(kind string, most int) *PlanStep {
	order := make([]int, 0, len(b.op.Buildings))
	for i, o := range b.op.Buildings {
		if o.Level < most && (kind == "" && o.Kind != "generator" && o.Kind != "habitat" && o.Kind != "storm_shield" || o.Kind == kind) {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(x, y int) int { return cmp.Compare(b.op.Buildings[x].Level, b.op.Buildings[y].Level) })
	workers := stageOf(b.op).People * catalog.Town.WorkersShare
	for _, i := range order {
		next := copyTown(b.op)
		o := &next.Buildings[i]
		def := catalog.BuildingsByID[o.Kind]
		o.Level++
		jobs := TownWorks(&next, b.s).Jobs
		if o.Kind != "storm_shield" && len(def.Jobs) > 0 && float64(jobs)*catalog.Colonies.Building.Workers > workers {
			continue
		}
		if TryTown(&next, b.s) == "" {
			return &PlanStep{Kind: o.Kind, Hex: o.Hex, Level: o.Level}
		}
		if kind != "generator" {
			if step := b.power(); step != nil {
				return step
			}
		}
	}
	return nil
}

// spots are the hexes for a kind of building, the best first. Deposits are kept for mines.
func (b *planner) spots(kind string) []int {
	worth := func(hex int) float64 {
		beside := func(what func(h int) bool) bool {
			return slices.ContainsFunc(append(Neighbors(hex, b.s.Width, b.s.Height, true), hex), what)
		}
		at := func(kind string) func(h int) bool {
			return func(h int) bool { o := BuildingAt(b.op, h); return o != nil && o.Kind == kind }
		}
		w := 0.0
		switch kind {
		case catalog.BuildingMine:
			dep := b.s.Deposits[hex]
			tier := catalog.Resources[dep.ResourceID].Tier
			return float64(dep.Size) * catalog.Town.MinePerHour[tier-1] * float64(catalog.Resources[dep.ResourceID].BasePrice)
		case "farm":
			if beside(func(h int) bool { return b.s.Fertile[h] }) {
				w += catalog.Town.FarmFertile
			}
			if beside(func(h int) bool { return b.s.Terrain[h] == 'w' }) {
				w += catalog.Town.FarmBesideWater
			}
		case "generator":
			if b.s.Vents[hex] {
				w++
			}
		case "habitat":
			if beside(at(catalog.BuildingMine)) {
				w--
			}
			if beside(at("park")) {
				w++
			}
		case "park":
			if beside(at("habitat")) || beside(func(h int) bool { return b.s.Terrain[h] == 'w' }) {
				w++
			}
		}
		return w
	}
	out := slices.DeleteFunc(slices.Clone(b.near), func(h int) bool { return b.free(h) == (kind == catalog.BuildingMine) })
	slices.SortStableFunc(out, func(x, y int) int { return cmp.Compare(worth(y), worth(x)) })
	return out
}

// way lists the roads that would join a hex to the colony, none if it touches it already.
func (b *planner) way(to int) ([]int, bool) {
	from := map[int]int{to: -1}
	for next := []int{to}; len(next) > 0; next = next[1:] {
		for _, h := range Neighbors(next[0], b.s.Width, b.s.Height, true) {
			if _, seen := from[h]; seen {
				continue
			}
			if Occupied(b.op, h, b.s.Width) {
				var roads []int
				for at := next[0]; at != to; at = from[at] {
					roads = append(roads, at)
				}
				return roads, true
			}
			if from[h] = next[0]; b.free(h) && CheckSpot(b.op, b.s, b.others, h) == "" {
				next = append(next, h)
			}
		}
	}
	return nil, false
}
