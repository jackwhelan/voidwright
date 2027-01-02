package universe

import (
	"cmp"
	"math"
	"slices"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func TestArchipelagoParityGolden(t *testing.T) {
	uni := GenerateArchipelago(42077, 1)
	if len(uni.Clusters) != 10 {
		t.Fatalf("clusters = %d, want 10", len(uni.Clusters))
	}
	if len(uni.Stars) != 48 {
		t.Fatalf("stars = %d, want 48", len(uni.Stars))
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
	if len(hVela.Planets) != 5 || len(hVela.Derelicts) != 1 || len(hVela.Drones) != 2 {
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

func TestReplenishSystemAsteroidsFrontierAndSkipMining(t *testing.T) {
	uni := GenerateArchipelago(42077, 1)
	vela0 := uni.Stars["cluster-vela-0"]
	h := HydrateStarSystem(vela0, nil)
	if len(h.Asteroids) < 3 {
		t.Fatalf("expected >= 3 asteroids in vela-0, got %d", len(h.Asteroids))
	}

	slices.SortStableFunc(h.Asteroids, func(a, b catalog.AsteroidNode) int { // ore that grows back in minutes first
		return cmp.Compare(catalog.Resources[a.ResourceID].RefillHours, catalog.Resources[b.ResourceID].RefillHours)
	})
	depletedID := h.Asteroids[0].ID
	partialID := h.Asteroids[1].ID
	minedID := h.Asteroids[2].ID
	h.Asteroids[1].Amount = 10
	h.Asteroids[2].Amount = 10
	origLen := len(h.Asteroids)
	// Remove depleted asteroid
	h.Asteroids = h.Asteroids[1:]

	changed, _ := ReplenishSystemAsteroids(&h, HydrateStarSystem(h.Star, nil).Asteroids, map[string]bool{minedID: true}, 1)
	if !changed {
		t.Fatalf("expected ReplenishSystemAsteroids to report changed=true")
	}
	if len(h.Asteroids) != origLen {
		t.Fatalf("expected depleted Frontier asteroid respawned, len=%d want=%d", len(h.Asteroids), origLen)
	}
	foundDepleted, foundPartial, foundMined := false, false, false
	for _, a := range h.Asteroids {
		if a.ID == depletedID {
			foundDepleted = true
			if a.Amount < 12 {
				t.Fatalf("expected respawned amount >= 12, got %d", a.Amount)
			}
		}
		if a.ID == partialID {
			foundPartial = true
			if a.Amount <= 10 {
				t.Fatalf("expected partial vein topped up above 10, got %d", a.Amount)
			}
		}
		if a.ID == minedID {
			foundMined = true
			if a.Amount != 10 {
				t.Fatalf("expected actively mined vein skipped (still 10), got %d", a.Amount)
			}
		}
	}
	if !foundDepleted || !foundPartial || !foundMined {
		t.Fatalf("missing asteroid flags: depleted=%v partial=%v mined=%v", foundDepleted, foundPartial, foundMined)
	}
}

// Every open system must be reachable, and relics must be few enough to stay valuable.
func TestOpenMap(t *testing.T) {
	uni := GenerateArchipelago(42077, catalog.Rules.Map.CellRadius)
	relics, frontier := 0, 0
	for _, star := range uni.Stars {
		h := HydrateStarSystem(star, nil)
		n := RelicsIn(&h)
		relics += n
		switch star.Security {
		case catalog.SecurityCore:
			if n > 0 {
				t.Errorf("%s: relics in core space", star.ID)
			}
		case catalog.SecurityFrontier:
			frontier += n
		}
	}
	if len(uni.Stars) != 393 || relics < 60 || relics > 140 || frontier == 0 {
		t.Errorf("%d systems with %d relics, %d in the frontier", len(uni.Stars), relics, frontier)
	}

	const bestRangeLY = 63 // Meridian, tier 3 drive and all research
	seen, queue := map[string]bool{catalog.CoreHomeSystemID: true}, []string{catalog.CoreHomeSystemID}
	for len(queue) > 0 {
		here := uni.Stars[queue[0]]
		queue = queue[1:]
		for id, star := range uni.Stars {
			if !seen[id] && math.Hypot(star.X-here.X, star.Y-here.Y) <= bestRangeLY {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	if len(seen) != len(uni.Stars) {
		t.Errorf("only %d of %d systems can be reached", len(seen), len(uni.Stars))
	}
}

// Rare veins take a day to grow back, whether or not anyone is there.
func TestRareVeinsGrowBackInADay(t *testing.T) {
	var star catalog.StarSystemDef
	for _, s := range GenerateGalaxy(42077).List {
		if s.Security == catalog.SecurityDeepVoid && slices.Contains(OresIn(s), "aetherite") {
			star = s
			break
		}
	}
	amount := func(sys catalog.ActiveSystemState) (n int) {
		for _, a := range sys.Asteroids {
			if a.ResourceID == "aetherite" {
				n += a.Amount
			}
		}
		return n
	}
	fresh := HydrateStarSystem(star, nil)
	full := amount(fresh)
	emptied := func() *catalog.SystemDelta {
		d := &catalog.SystemDelta{Charted: true, AsteroidAmounts: map[string]int{}, AsteroidsAt: 1e12}
		for _, a := range fresh.Asteroids {
			d.AsteroidAmounts[a.ID] = 0
		}
		return d
	}
	check := func(what string, sys catalog.ActiveSystemState, want float64) {
		t.Helper()
		if got := float64(amount(sys)) / float64(full); math.Abs(got-want) > 0.05 {
			t.Errorf("%s: %.2f of the vein is back, want %.2f", what, got, want)
		}
	}
	sys := HydrateStarSystem(star, emptied())
	for cycle := 1; cycle <= 2900; cycle++ {
		ReplenishSystemAsteroids(&sys, HydrateStarSystem(sys.Star, nil).Asteroids, nil, cycle)
		if cycle == 1440 {
			check("watched for half a day", sys, 0.5)
		}
	}
	check("watched for a day", sys, 1)
	delta := emptied()
	CatchUpBelts(star, delta, 1e12+12*3600_000)
	check("away for half a day", HydrateStarSystem(star, delta), 0.5)
	CatchUpBelts(star, delta, 1e12+25*3600_000)
	check("away for a day", HydrateStarSystem(star, delta), 1)
}
