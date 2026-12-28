package universe

import (
	"math"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func TestArchipelagoParityGolden(t *testing.T) {
	uni := GenerateArchipelago(42077, 1)
	if len(uni.Clusters) != 10 {
		t.Fatalf("clusters = %d, want 10", len(uni.Clusters))
	}
	if len(uni.Stars) != 53 {
		t.Fatalf("stars = %d, want 53", len(uni.Stars))
	}

	core0, ok := uni.Stars["core-0"]
	if !ok || core0.Name != "Cradle Prime" || !core0.HasCoreStation || core0.Seed != 3530566329 {
		t.Fatalf("unexpected core-0: %+v", core0)
	}
	vela0 := uni.Stars["cluster-vela-0"]
	if math.Abs(vela0.X-22.05410164810052) > 1e-9 || math.Abs(vela0.Y-(-17.682422602211197)) > 1e-9 {
		t.Fatalf("vela0 coords drift: (%f, %f)", vela0.X, vela0.Y)
	}
	if len(core0.Neighbors) != 4 || core0.Neighbors[0] != "core-1" || core0.Neighbors[3] != "core-2" {
		t.Fatalf("core-0 neighbors mismatch: %v", core0.Neighbors)
	}

	hCore := HydrateStarSystem(core0, nil)
	if len(hCore.Planets) != 2 || len(hCore.Asteroids) != 6 || len(hCore.Stations) != 1 {
		t.Fatalf("core-0 hydration counts wrong: p=%d a=%d s=%d", len(hCore.Planets), len(hCore.Asteroids), len(hCore.Stations))
	}
	if hCore.Planets[0].PrimaryResource != catalog.ResourceDeuterium || hCore.Planets[0].Richness != 1.18 {
		t.Fatalf("core-0 planet 0 mismatch: %+v", hCore.Planets[0])
	}
	if hCore.Asteroids[0].Name != "Ferrite Vein 1" || hCore.Asteroids[0].Amount != 57 {
		t.Fatalf("core-0 asteroid 0 mismatch: %+v", hCore.Asteroids[0])
	}

	hVela := HydrateStarSystem(vela0, nil)
	if len(hVela.Planets) != 4 || len(hVela.Derelicts) != 1 || len(hVela.Drones) != 3 {
		t.Fatalf("vela-0 counts wrong: p=%d der=%d drn=%d", len(hVela.Planets), len(hVela.Derelicts), len(hVela.Drones))
	}
	if hVela.Derelicts[0].Loot[catalog.ResourceRelic] != 1 {
		t.Fatalf("vela-0 derelict missing relic: %+v", hVela.Derelicts[0].Loot)
	}
	// Verify depleted asteroid delta = 0 is respected
	delta := &catalog.SystemDelta{
		Charted:         true,
		AsteroidAmounts: map[string]int{"core-0-ast0": 0},
	}
	hDepleted := HydrateStarSystem(core0, delta)
	if len(hDepleted.Asteroids) != 5 {
		t.Fatalf("expected depleted ast0 omitted, got %d asteroids", len(hDepleted.Asteroids))
	}
}
