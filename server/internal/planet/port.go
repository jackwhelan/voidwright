package planet

import (
	"fmt"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// CheckPort returns why a spaceport cannot have its middle on a hex, or "". The rule is that of grand
// projects, but it may lie further out. A City can have both.
func CheckPort(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState, hex int) string {
	return checkPort(op, s, others, hex, 1)
}

func checkPort(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState, hex, level int) string {
	d := catalog.Ports
	if op.Stage < d.Stage {
		return fmt.Sprintf("Only a %s or a larger colony can build a Spaceport.", catalog.Town.Stages[d.Stage].Name)
	}
	if op.Port != nil {
		return "A colony can have one Spaceport."
	}
	if why := checkSeven(op, s, others, hex, d.Past); why != "" {
		return why
	}
	next := *op
	next.Port = &catalog.Port{Hex: hex, Level: level}
	return TryTown(&next, s)
}

// PortSpot is the nearest place to the Hub for a spaceport, or -1.
func PortSpot(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) int {
	return nearestSpot(op, s, catalog.Ports.Past, func(hex int) bool { return CheckPort(op, s, others, hex) == "" })
}

// Visitors is the level of a colony's spaceport while ships of the game come there, or 0. They stay
// away from a colony that lacks a supply or is run-down.
func Visitors(op *catalog.OutpostState) int {
	if op.Port == nil || Condition(op) < catalog.Ports.LeastCondition {
		return 0
	}
	for _, n := range Needs(op) {
		if _, met := op.Supplied[n.ID]; !met {
			return 0
		}
	}
	return op.Port.Level
}

// AddPort gives a colony that no player owns a spaceport if its stage has one and there is room, or
// raises the one it has. It builds a generator or two first if it must.
func AddPort(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) {
	level := catalog.Ports.NPCLevels[op.Stage]
	if level == 0 || op.Port != nil && op.Port.Level >= level {
		return
	}
	next := copyTown(op)
	t := newTownBuilder(&next, s, others)
	for range 3 {
		if next.Port != nil {
			next.Port = &catalog.Port{Hex: op.Port.Hex, Level: level}
			if TryTown(&next, s) == "" {
				break
			}
			next.Port = op.Port
		} else if hex := nearestSpot(&next, s, catalog.Ports.Past, func(hex int) bool { return checkPort(&next, s, others, hex, level) == "" }); hex >= 0 {
			next.Port = &catalog.Port{Hex: hex, Level: level}
			break
		}
		if !t.improve("generator", catalog.BuildingLevels) && !t.place("generator", t.best, t.free) {
			return
		}
	}
	if next.Port != op.Port {
		op.Port, op.Buildings = next.Port, next.Buildings
		rebuildProtected(op, s)
	}
}
