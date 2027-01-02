package planet

import (
	"fmt"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// CheckProject returns why a grand project cannot have its middle on a hex, or "". Only the middle needs
// ground to build on: whatever lies around it is levelled. It may reach past the border, as the ground
// near the Hub of a City is mostly taken.
func CheckProject(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState, hex int) string {
	d := catalog.Projects
	if op.Stage < d.Stage {
		return fmt.Sprintf("Only a %s can build a grand project.", catalog.Town.Stages[d.Stage].Name)
	}
	if op.Project != nil {
		return "A city can have one grand project."
	}
	if why := checkSeven(op, s, others, hex, d.Past); why != "" {
		return why
	}
	next := *op
	next.Project = &catalog.Project{Hex: hex}
	return TryTown(&next, s)
}

// checkSeven is whether there is room for something that takes a hex and the six around it.
func checkSeven(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState, hex, past int) string {
	if hex < 0 || hex >= len(s.Terrain) || Distance(*op.Hex, hex, s.Width, true) > stageOf(op).Border+past {
		return "That is too far from the Hub."
	}
	if t := catalog.TerrainByChar[s.Terrain[hex]]; !t.Buildable {
		return "Its middle cannot stand on " + strings.ToLower(t.Name) + "."
	}
	ring := append(Neighbors(hex, s.Width, s.Height, true), hex)
	if len(ring) < catalog.ProjectHexes {
		return "It needs free ground all around it."
	}
	for _, h := range ring {
		if s.VaultHex == h {
			return "A vault is in the way."
		}
		if why := checkFree(op, s, others, h); why != "" {
			return "It needs a hex and all six around it. " + why
		}
	}
	return ""
}

// ProjectSpot is the nearest place to the Hub for a grand project, or -1.
func ProjectSpot(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) int {
	return nearestSpot(op, s, catalog.Projects.Past, func(hex int) bool { return CheckProject(op, s, others, hex) == "" })
}

func nearestSpot(op *catalog.OutpostState, s *Surface, past int, ok func(hex int) bool) int {
	if op.Hex == nil {
		return -1
	}
	best, least := -1, 0
	for _, h := range Within(*op.Hex, stageOf(op).Border+past, s.Width, s.Height) {
		away := Distance(*op.Hex, h, s.Width, true)
		if (best < 0 || away < least) && ok(h) {
			best, least = h, away
		}
	}
	return best
}

// CheckMonument returns why a monument cannot stand on a hex of a colony, or "". It needs no building place.
func CheckMonument(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState, hex int) string {
	if why := CheckSpot(op, s, others, hex); why != "" {
		return why
	}
	next := *op
	next.Monument = &catalog.Monument{Hex: hex}
	return TryTown(&next, s)
}

// MonumentSpot is the nearest place to the Hub for a monument, or -1.
func MonumentSpot(op *catalog.OutpostState, s *Surface, others []*catalog.OutpostState) int {
	return nearestSpot(op, s, 0, func(hex int) bool { return CheckMonument(op, s, others, hex) == "" })
}
