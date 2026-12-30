package sim

import (
	"math"
	"testing"
)

// The bills must match what docs/plans/ledger.md and capital-ships.md worked out by hand.
func TestPlannedBills(t *testing.T) {
	hulls, hullFees, parts, partFees := 0.0, 0.0, 0.0, 0.0
	for _, p := range planShips {
		if p.name == "Wards" {
			continue
		}
		ore, steps := (&planProject{hull: p.hull}).bill()
		hulls, hullFees = hulls+oreValue(ore), hullFees+steps*0.05
		ore, steps = (&planProject{parts: p.parts}).bill()
		parts, partFees = parts+oreValue(ore), partFees+steps*0.05
	}
	near := func(what string, got, want, within float64) {
		if math.Abs(got/want-1) > within {
			t.Errorf("%s: %.0f, the plan says %.0f", what, got, want)
		}
	}
	near("ore in the hulls", hulls, 2875000-64000, 0.02) // Neutronium is counted as time
	near("fees on them", hullFees, 427000, 0.05)
	near("ore in their parts", parts, 629000, 0.1)
	near("fees on them", partFees, 122000, 0.1)
	for p, want := range map[*planProject]float64{planTown: 24000, planCity: 76000} {
		ore, _ := p.bill()
		near(p.name, oreValue(ore), want, 0.05)
	}
}
