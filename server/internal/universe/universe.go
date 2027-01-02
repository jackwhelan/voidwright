package universe

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

var (
	starPrefixes = []string{
		"Vela", "Kestrel", "Aurelia", "Sable", "Cinder", "Orrery", "Helios",
		"Marrow", "Vespera", "Caldera", "Nadir", "Tarsus", "Boreal", "Thule",
		"Kessler", "Arctis", "Cygnus", "Pyre", "Draco", "Solace", "Verge", "Omen",
	}
	starSuffixes = []string{
		"Prime", "Reach", "Drift", "Gate", "Basin", "Hollow", "Spire",
		"Crossing", "Shallows", "Cairn", "Relay", "Vault", "Rift", "Skerry",
		"Anchor", "Point", "Vigil", "Step", "Crown", "Watch",
	}
	clusterNames = []string{
		"Vela Reach", "Ashen Drift", "Kestrel Rim", "Orrery Shoals",
		"Sable Expanse", "Caldera Verge", "Nadir Archipelago", "Boreal Shallows",
		"Kessler Margin", "Thule Basin", "Cygnus Hollow", "Pyre Crown",
	}
	starColors    = []string{"#f4d58d", "#f6b36b", "#d9e6f2", "#9ec5e8", "#e88b6d"}
	planetColors  = []string{"#7c8fa3", "#b8865b", "#56787e", "#9c6654", "#5c7c9e", "#8f7d64"}
	planetClasses = []string{"Rocky Barren", "Silicate Rim", "Cryo-Crust", "Gas Dwarf", "Iron Core", "Tidal Arid"}
)

type GeneratedUniverse struct {
	Stars    map[string]catalog.StarSystemDef
	Clusters []catalog.ClusterSummary
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// GenerateArchipelago matches src/sim-core/universe.ts generateArchipelago deterministically.
func GenerateArchipelago(worldSeed uint32, cellRadius int) GeneratedUniverse {
	stars := make(map[string]catalog.StarSystemDef)
	clusters := make([]catalog.ClusterSummary, 0)

	coreStars, coreSummary := generateCoreCluster(worldSeed)
	clusters = append(clusters, coreSummary)
	for _, s := range coreStars {
		stars[s.ID] = s
	}

	ringRng := prng.NewSeededRng(prng.HashCoords(worldSeed, 11, 23, 7))
	baseAngle := ringRng.Range(0, math.Pi*2)

	innerRingSpecs := []struct {
		id          string
		name        string
		angleOffset float64
		distLY      float64
		starCount   int
		hazardLevel int
		hazardType  catalog.HazardType
		security    catalog.SecurityZone
	}{
		{"cluster-vela", "Vela Reach", 0.15, 27.5, 5, 1, catalog.HazardRadiation, catalog.SecurityFrontier},
		{"cluster-ashen", "Ashen Drift", 2.25, 38.5, 5, 2, catalog.HazardGravShear, catalog.SecurityDeepVoid},
		{"cluster-kestrel", "Kestrel Rim", 4.35, 30.5, 5, 1, catalog.HazardRadiation, catalog.SecurityFrontier},
	}

	for i, spec := range innerRingSpecs {
		angle := baseAngle + spec.angleOffset + ringRng.Range(-0.16, 0.16)
		cx := math.Cos(angle) * spec.distLY
		cy := math.Sin(angle) * spec.distLY
		genStars, genSummary := generateClusterAt(
			worldSeed, spec.id, spec.name, i+1, 0, cx, cy,
			spec.starCount, spec.security, spec.hazardLevel, spec.hazardType,
		)
		clusters = append(clusters, genSummary)
		for _, s := range genStars {
			stars[s.ID] = s
		}
	}

	for gx := -cellRadius; gx <= cellRadius; gx++ {
		for gy := -cellRadius; gy <= cellRadius; gy++ {
			at := clusterSpot(worldSeed, gx, gy)
			if at == nil {
				continue
			}
			cid := fmt.Sprintf("cell_%d_%d", gx, gy)
			nameIdx := int(prng.HashCoords(worldSeed, int32(gx), int32(gy), 31) % uint32(len(clusterNames)))
			cname := fmt.Sprintf("%s %d", clusterNames[nameIdx], absInt(gx*3+gy*7)+1)
			hazardLevel := 2
			hazardType := catalog.HazardGravShear
			if at.ly > 62 {
				hazardLevel = 3
				hazardType = catalog.HazardIonStorm
			}
			genStars, genSummary := generateClusterAt(
				worldSeed, cid, cname, gx, gy, at.x, at.y,
				at.rng.Int(4, 6), catalog.SecurityDeepVoid, hazardLevel, hazardType,
			)
			clusters = append(clusters, genSummary)
			for _, s := range genStars {
				stars[s.ID] = s
			}
		}
	}

	return GeneratedUniverse{Stars: stars, Clusters: clusters}
}

func generateCoreCluster(worldSeed uint32) ([]catalog.StarSystemDef, catalog.ClusterSummary) {
	rng := prng.NewSeededRng(prng.HashCoords(worldSeed, 0, 0, 1))
	coreNames := []string{
		"Cradle Prime", "Anvil Belt", "Ochre Gate", "Loom Reach", "Skerry Watch", "Meridian Edge",
	}

	stars := make([]catalog.StarSystemDef, 0, len(coreNames))
	stars = append(stars, catalog.StarSystemDef{
		ID: catalog.CoreHomeSystemID, Name: coreNames[0], ClusterID: "cluster-core", ClusterName: "Cradle Core",
		X: 0, Y: 0, DistanceLY: 0, StarColor: "#f4d58d", StarRadius: 34,
		Security: catalog.SecurityCore, HazardType: catalog.HazardNone, HazardLevel: 0,
		HasCoreStation: true, Neighbors: make([]string, 0),
		Seed: prng.HashString(fmt.Sprintf("%d:core-0", worldSeed)),
	})

	for i := 1; i < len(coreNames); i++ {
		angle := (float64(i-1)/float64(len(coreNames)-1))*math.Pi*2 + rng.Range(-0.22, 0.22)
		radius := rng.Range(6.4, 8.6)
		x := math.Cos(angle) * radius
		y := math.Sin(angle) * radius
		id := fmt.Sprintf("core-%d", i)
		stars = append(stars, catalog.StarSystemDef{
			ID: id, Name: coreNames[i], ClusterID: "cluster-core", ClusterName: "Cradle Core",
			X: x, Y: y, DistanceLY: math.Hypot(x, y),
			StarColor: prng.Pick(rng, starColors), StarRadius: rng.Range(26, 33),
			Security: catalog.SecurityCore, HazardType: catalog.HazardNone, HazardLevel: 0,
			HasCoreStation: false, Neighbors: make([]string, 0),
			Seed: prng.HashString(fmt.Sprintf("%d:%s", worldSeed, id)),
		})
	}

	connectClusterStars(stars)
	starIDs := make([]string, len(stars))
	for i, s := range stars {
		starIDs[i] = s.ID
	}
	return stars, catalog.ClusterSummary{
		ID: "cluster-core", Name: "Cradle Core", CX: 0, CY: 0, CenterX: 0, CenterY: 0,
		DistanceLY: 0, Security: catalog.SecurityCore, HazardLevel: 0, StarIDs: starIDs,
	}
}

func generateClusterAt(
	worldSeed uint32, clusterID, clusterName string, cx, cy int, centerX, centerY float64,
	starCount int, security catalog.SecurityZone, hazardLevel int, hazardType catalog.HazardType,
) ([]catalog.StarSystemDef, catalog.ClusterSummary) {
	rng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:%s", worldSeed, clusterID)))
	stars := make([]catalog.StarSystemDef, 0, starCount)
	usedNames := make(map[string]bool)

	for i := 0; i < starCount; i++ {
		angle := (float64(i)/float64(starCount))*math.Pi*2 + rng.Range(-0.35, 0.35)
		var spread float64
		if i == 0 {
			spread = rng.Range(0.5, 2.0)
		} else {
			spread = rng.Range(3.8, 6.8)
		}
		x := centerX + math.Cos(angle)*spread
		y := centerY + math.Sin(angle)*spread

		name := ""
		for attempt := 0; attempt < 8; attempt++ {
			candidate := prng.Pick(rng, starPrefixes) + " " + prng.Pick(rng, starSuffixes)
			if !usedNames[candidate] {
				name = candidate
				break
			}
		}
		if name == "" {
			name = fmt.Sprintf("%s %d", clusterName, i+1)
		}
		usedNames[name] = true

		id := fmt.Sprintf("%s-%d", clusterID, i)
		stars = append(stars, catalog.StarSystemDef{
			ID: id, Name: name, ClusterID: clusterID, ClusterName: clusterName,
			X: x, Y: y, DistanceLY: math.Hypot(x, y),
			StarColor: prng.Pick(rng, starColors), StarRadius: rng.Range(26, 36),
			Security: security, HazardType: hazardType, HazardLevel: hazardLevel,
			HasCoreStation: false, Neighbors: make([]string, 0),
			Seed: prng.HashString(fmt.Sprintf("%d:%s", worldSeed, id)),
		})
	}

	connectClusterStars(stars)
	starIDs := make([]string, len(stars))
	for i, s := range stars {
		starIDs[i] = s.ID
	}
	return stars, catalog.ClusterSummary{
		ID: clusterID, Name: clusterName, CX: cx, CY: cy, CenterX: centerX, CenterY: centerY,
		DistanceLY: math.Hypot(centerX, centerY), Security: security, HazardLevel: hazardLevel, StarIDs: starIDs,
	}
}

func containsString(slice []string, s string) bool {
	for _, x := range slice {
		if x == s {
			return true
		}
	}
	return false
}

// connectClusterStars uses insertion-order slice (not Go map iteration) to match JS Set determinism.
func connectClusterStars(stars []catalog.StarSystemDef) {
	if len(stars) <= 1 {
		return
	}
	connectedOrder := []int{0}
	connected := make([]bool, len(stars))
	connected[0] = true

	addLink := func(aIdx, bIdx int) {
		a := &stars[aIdx]
		b := &stars[bIdx]
		if !containsString(a.Neighbors, b.ID) {
			a.Neighbors = append(a.Neighbors, b.ID)
		}
		if !containsString(b.Neighbors, a.ID) {
			b.Neighbors = append(b.Neighbors, a.ID)
		}
	}

	for len(connectedOrder) < len(stars) {
		bestA, bestB := -1, -1
		bestDist := math.Inf(1)
		for _, aIdx := range connectedOrder {
			for bIdx := 0; bIdx < len(stars); bIdx++ {
				if connected[bIdx] {
					continue
				}
				d := math.Hypot(stars[aIdx].X-stars[bIdx].X, stars[aIdx].Y-stars[bIdx].Y)
				if d < bestDist {
					bestDist = d
					bestA = aIdx
					bestB = bIdx
				}
			}
		}
		if bestA >= 0 && bestB >= 0 {
			addLink(bestA, bestB)
			connected[bestB] = true
			connectedOrder = append(connectedOrder, bestB)
		} else {
			break
		}
	}

	if len(stars) >= 4 {
		bestA, bestB := -1, -1
		bestDist := math.Inf(1)
		for i := 0; i < len(stars); i++ {
			for j := i + 1; j < len(stars); j++ {
				if containsString(stars[i].Neighbors, stars[j].ID) {
					continue
				}
				d := math.Hypot(stars[i].X-stars[j].X, stars[i].Y-stars[j].Y)
				if d < bestDist {
					bestDist = d
					bestA = i
					bestB = j
				}
			}
		}
		if bestA >= 0 && bestB >= 0 {
			addLink(bestA, bestB)
		}
	}
}

func derivePlanetResources(
	security catalog.SecurityZone,
	classification string,
	planetRng *prng.SeededRng,
) (catalog.ResourceID, catalog.ResourceID, float64) {
	var primary, secondary catalog.ResourceID
	switch security {
	case catalog.SecurityCore:
		switch classification {
		case "Iron Core":
			primary, secondary = catalog.ResourceFerrite, catalog.ResourceSilicate
		case "Rocky Barren":
			primary, secondary = catalog.ResourceFerrite, catalog.ResourceDeuterium
		case "Silicate Rim":
			primary, secondary = catalog.ResourceSilicate, catalog.ResourceFerrite
		case "Tidal Arid":
			primary, secondary = catalog.ResourceSilicate, catalog.ResourceDeuterium
		case "Cryo-Crust":
			primary, secondary = catalog.ResourceDeuterium, catalog.ResourceSilicate
		default:
			primary, secondary = catalog.ResourceDeuterium, catalog.ResourceFerrite
		}
	case catalog.SecurityFrontier:
		switch classification {
		case "Gas Dwarf", "Rocky Barren":
			primary, secondary = catalog.ResourceHelion3, catalog.ResourceDeuterium
		case "Tidal Arid", "Iron Core":
			primary, secondary = catalog.ResourceHelion3, catalog.ResourceSilicate
		case "Silicate Rim":
			primary, secondary = catalog.ResourceSilicate, catalog.ResourceHelion3
		default:
			primary, secondary = catalog.ResourceDeuterium, catalog.ResourceHelion3
		}
	default:
		switch classification {
		case "Rocky Barren":
			primary, secondary = catalog.ResourceAetherite, catalog.ResourceDeuterium
		case "Gas Dwarf":
			primary, secondary = catalog.ResourceHelion3, catalog.ResourceAetherite
		case "Cryo-Crust":
			primary, secondary = catalog.ResourceDeuterium, catalog.ResourceAetherite
		default:
			primary, secondary = catalog.ResourceAetherite, catalog.ResourceHelion3
		}
	}
	richness := math.Round(planetRng.Range(0.85, 1.45)*100) / 100
	return primary, secondary, richness
}

const oreSalt int32 = 7720

// RingOf is the band of the galaxy a system outside the Core lies in.
func RingOf(star catalog.StarSystemDef) catalog.Ring {
	switch g := catalog.Rules.Galaxy; {
	case star.Security == catalog.SecurityFrontier:
		return catalog.RingFrontier
	case star.DistanceLY < g.OuterLY:
		return catalog.RingDeepVoid
	case star.DistanceLY < g.FarLY:
		return catalog.RingOuterArms
	}
	return catalog.RingFarReaches
}

// maxOres is how many kinds of ore a system can hold, so that each has an asteroid of its own.
const maxOres = 5

// OresIn lists the ores in a system's belts, dearest first, without the hidden ones. Each has its own roll, which leaves
// the system's random sequence alone.
func OresIn(star catalog.StarSystemDef) []catalog.ResourceID {
	if star.HasCoreStation {
		return []catalog.ResourceID{catalog.ResourceDeuterium, catalog.ResourceSilicate, catalog.ResourceFerrite}
	}
	ring := RingOf(star)
	if star.Security == catalog.SecurityCore {
		ring = catalog.RingCore
	}
	var ores []catalog.ResourceID
	for i, id := range catalog.ResourceOrder {
		def := catalog.Resources[id]
		if def.Hidden {
			continue
		}
		chance := def.Spread[ring]
		if star.Trait == catalog.TraitRich && def.RefillHours > 0 {
			chance *= catalog.Rules.Map.RichVeinMult
		}
		if slices.Contains(star.ExtraOres, id) || float64(prng.HashCoords(star.Seed, int32(i), 0, oreSalt))/4294967296 < chance {
			ores = append(ores, id)
		}
	}
	slices.SortStableFunc(ores, func(a, b catalog.ResourceID) int {
		return int(catalog.Resources[b].BasePrice - catalog.Resources[a].BasePrice)
	})
	// The cheapest give way, but never Deuterium, which keeps anyone from being stranded.
	for i := len(ores) - 1; len(ores) > maxOres; i-- {
		if ores[i] != catalog.ResourceDeuterium {
			ores = slices.Delete(ores, i, i+1)
		}
	}
	return ores
}

// groundOres replaces what a planet would hold with ores its system has.
func groundOres(star catalog.StarSystemDef, planet int, first, second catalog.ResourceID) (catalog.ResourceID, catalog.ResourceID) {
	ores := OresIn(star)
	if len(ores) == 1 {
		ores = append(ores, catalog.ResourceFerrite) // the ground holds iron anywhere
	}
	pick := func(id, other catalog.ResourceID, slot int32) catalog.ResourceID {
		if slices.Contains(ores, id) && id != other {
			return id
		}
		choice := slices.DeleteFunc(slices.Clone(ores), func(o catalog.ResourceID) bool { return o == other })
		return choice[prng.HashCoords(star.Seed, int32(planet), slot, oreSalt+1)%uint32(len(choice))]
	}
	first = pick(first, "", 0)
	return first, pick(second, first, 1)
}

var romanNumerals = []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"}

const (
	systemScaleSalt int32 = 7719
	planetCountSalt int32 = 7830
)

// PlanetCount says how many planets a system has, from 1 to 10. Cradle Prime has 2.
func PlanetCount(star catalog.StarSystemDef) int {
	if star.HasCoreStation {
		return 2
	}
	weights, sum := catalog.Rules.Map.PlanetWeights, 0.0
	for _, w := range weights {
		sum += w
	}
	roll := float64(prng.HashCoords(star.Seed, 0, 0, planetCountSalt)) / 4294967296 * sum
	for i, w := range weights {
		if roll -= w; roll < 0 {
			return i + 1
		}
	}
	return len(weights)
}

// SystemScale says how far apart things are in a system. Cradle Prime stays at 1, and many planets
// keep a system from being stretched.
func SystemScale(star catalog.StarSystemDef) float64 {
	if star.HasCoreStation {
		return 1
	}
	m := catalog.Rules.Map
	most := math.Min(m.MaxSystemScale, m.MaxReach/(m.FirstOrbit+float64(PlanetCount(star)-1)*m.OrbitStep))
	return m.MinSystemScale + (most-m.MinSystemScale)*float64(prng.HashCoords(star.Seed, 0, 0, systemScaleSalt))/4294967296
}

// planetReach is how far a planet or its rings stretch from its centre.
func planetReach(radius float64, ringed bool) float64 {
	if ringed {
		radius *= 2
	}
	return radius * catalog.Rules.Map.PlanetSize
}

// HydrateStarSystem matches src/sim-core/universe.ts hydrateStarSystem bit-for-bit.
func HydrateStarSystem(star catalog.StarSystemDef, delta *catalog.SystemDelta) catalog.ActiveSystemState {
	rng := prng.NewSeededRng(star.Seed)
	planets := make([]catalog.PlanetBody, 0)
	stations := make([]catalog.StationEntity, 0)
	asteroids := make([]catalog.AsteroidNode, 0)
	drones := make([]catalog.DroneEntity, 0)
	derelicts := make([]catalog.DerelictEntity, 0)

	scale := SystemScale(star)
	rng.Next() // was the number of planets, and keeps Cradle Prime as it always was
	for i := range PlanetCount(star) {
		orbitRadius := (catalog.Rules.Map.FirstOrbit + float64(i)*catalog.Rules.Map.OrbitStep + rng.Range(-25, 25)) * scale
		orbitAngle := rng.Range(0, math.Pi*2)
		orbitSpeed := rng.Range(0.012, 0.032) / float64(i+1)
		radius := rng.Range(14, 28)
		color := prng.Pick(rng, planetColors)
		ringed := rng.Next() > 0.72
		classification := prng.Pick(rng, planetClasses)
		if i > 0 {
			before := planets[i-1]
			orbitRadius = math.Max(orbitRadius, before.OrbitRadius+planetReach(before.Radius, before.Ringed)+planetReach(radius, ringed)+catalog.Rules.Map.PlanetGap)
		}

		pRng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:planet:%d", star.Seed, i)))
		prim, sec, rich := derivePlanetResources(star.Security, classification, pRng)
		prim, sec = groundOres(star, i, prim, sec)

		planets = append(planets, catalog.PlanetBody{
			ID:                fmt.Sprintf("%s-p%d", star.ID, i),
			Name:              fmt.Sprintf("%s %s", star.Name, romanNumerals[i]),
			OrbitRadius:       orbitRadius,
			OrbitAngle:        orbitAngle,
			OrbitSpeed:        orbitSpeed,
			Radius:            radius,
			Color:             color,
			Ringed:            ringed,
			Classification:    classification,
			PrimaryResource:   prim,
			SecondaryResource: sec,
			Richness:          rich,
		})
	}

	if star.HasCoreStation {
		stations = append(stations, catalog.StationEntity{
			ID: "station-cradle-exchange", Name: "Cradle Exchange",
			X: 260, Y: -115, DockRadius: 86, Role: "Core Trade Hub, Shipyard & Insurer",
		})
	}

	ores := OresIn(star)
	beltResources := ores
	if star.HasCoreStation {
		beltResources = []catalog.ResourceID{catalog.ResourceFerrite, catalog.ResourceFerrite, catalog.ResourceSilicate, catalog.ResourceDeuterium, catalog.ResourceSilicate}
	} else if star.Security == catalog.SecurityCore {
		beltResources = []catalog.ResourceID{catalog.ResourceFerrite, catalog.ResourceSilicate, catalog.ResourceDeuterium, catalog.ResourceCarbon, catalog.ResourceSilicate}
		if ores[0] == catalog.ResourceTitanite {
			beltResources[4] = catalog.ResourceTitanite
		}
	}

	asteroidCount := 6
	if !star.HasCoreStation {
		asteroidCount = rng.Int(5, 8)
	}
	for i := 0; i < asteroidCount; i++ {
		aid := fmt.Sprintf("%s-ast%d", star.ID, i)
		var beltRadius, angle float64
		if star.HasCoreStation && i < 3 {
			beltRadius = rng.Range(360, 480)
			angle = -0.45 + float64(i-1)*0.42
		} else {
			beltRadius = rng.Range(260, 760) * scale
			angle = (float64(i)/float64(asteroidCount))*math.Pi*2 + rng.Range(-0.3, 0.3)
		}

		resID := beltResources[i%len(beltResources)]
		vein := catalog.Resources[resID].Vein
		if star.Security == catalog.SecurityDeepVoid {
			vein = catalog.Resources[resID].FarVein
		}
		maxAmount := rng.Int(vein[0], vein[1])
		if star.Trait == catalog.TraitRich {
			maxAmount = int(math.Round(float64(maxAmount) * catalog.Rules.Map.RichVeinMult))
		}

		amount := maxAmount
		if delta != nil && delta.AsteroidAmounts != nil {
			if persisted, ok := delta.AsteroidAmounts[aid]; ok {
				amount = min(persisted, maxAmount)
			}
		}
		radius := rng.Range(13, 21) // drawn for empty veins too, so that nothing after them moves
		if amount > 0 {
			resStr := string(resID)
			capName := strings.ToUpper(resStr[:1]) + resStr[1:]
			asteroids = append(asteroids, catalog.AsteroidNode{
				ID: aid, Name: fmt.Sprintf("%s Vein %d", capName, i+1), ResourceID: resID,
				X: math.Cos(angle) * beltRadius, Y: math.Sin(angle) * beltRadius,
				Radius: radius, Amount: amount, MaxAmount: maxAmount,
			})
		}
	}

	if star.Iced {
		asteroids = append(asteroids, IceField(star, delta)...)
	}

	if star.Security != catalog.SecurityCore {
		derelictCount := 0
		if star.Security == catalog.SecurityDeepVoid {
			derelictCount = rng.Int(1, 2)
		} else if rng.Next() > 0.25 {
			derelictCount = 1
		}
		type pt struct{ x, y float64 }
		derelictAnchors := make([]pt, 0, derelictCount)

		for i := 0; i < derelictCount; i++ {
			did := fmt.Sprintf("%s-der%d", star.ID, i)
			angle := rng.Range(0, math.Pi*2)
			dist := rng.Range(420, 680) * scale
			dx := math.Cos(angle) * dist
			dy := math.Sin(angle) * dist
			derelictAnchors = append(derelictAnchors, pt{dx, dy})

			alreadySalvaged := delta != nil && containsString(delta.SalvagedDerelictIDs, did)
			loot := make(map[catalog.ResourceID]int)
			if star.Security == catalog.SecurityDeepVoid {
				loot[catalog.ResourceRelic] = rng.Int(2, 3)
				loot[catalog.ResourceAetherite] = rng.Int(6, 12)
			} else {
				loot[catalog.ResourceRelic] = 1
				loot[catalog.ResourceHelion3] = rng.Int(8, 14)
			}
			dName := fmt.Sprintf("Derelict Relay Hull %d", i+1)
			if star.Security == catalog.SecurityDeepVoid {
				dName = fmt.Sprintf("Precursor Vault %d", i+1)
			}
			if !holdsRelics(star, i, relicSaltDerelict) {
				delete(loot, catalog.ResourceRelic)
			}
			returned := delta != nil && containsString(delta.ReturnedDerelictIDs, did)
			if returned {
				alreadySalvaged, loot = false, map[catalog.ResourceID]int{catalog.ResourceRelic: 1}
			}
			if alreadySalvaged {
				loot = make(map[catalog.ResourceID]int)
			}
			salvProg := 0.0
			if alreadySalvaged {
				salvProg = 1.0
			}
			derelicts = append(derelicts, catalog.DerelictEntity{
				ID: did, Name: dName, X: dx, Y: dy, Radius: 26,
				Salvaged: alreadySalvaged, SalvageProgress: salvProg, Loot: loot, Returned: returned,
			})
		}

		if len(derelictAnchors) == 0 {
			ang, dist := rng.Range(0, math.Pi*2), rng.Range(420, 620)*scale
			derelictAnchors = append(derelictAnchors, pt{math.Cos(ang) * dist, math.Sin(ang) * dist})
		}
		for g, anchor := range derelictAnchors {
			drones = append(drones, guards(star, delta, g, len(drones), anchor.x, anchor.y)...)
		}
		drones = slices.DeleteFunc(drones, func(d catalog.DroneEntity) bool {
			return delta != nil && containsString(delta.DestroyedDroneIDs, d.ID)
		})
	}

	wrecks := make([]catalog.WreckEntity, 0)
	if delta != nil {
		for _, w := range delta.Wrecks {
			cc := make(map[catalog.ResourceID]int, len(w.Cargo))
			for k, v := range w.Cargo {
				cc[k] = v
			}
			wc := w
			wc.Cargo = cc
			wrecks = append(wrecks, wc)
		}
	}

	return catalog.ActiveSystemState{
		Star: star, Planets: planets, Stations: stations, Asteroids: asteroids,
		Drones: drones, Derelicts: derelicts, Wrecks: wrecks,
		Projectiles: make([]catalog.ProjectileEntity, 0),
		Beams:       make([]catalog.BeamEffect, 0),
	}
}

const (
	relicSaltDerelict = 7717
	relicSaltSentinel = 7718
	guardSalt         = 11055
)

// guards are the drones around the g-th derelict: the worst of the system at the first, and
// a Frontier patrol at any other. Destroyed ones are included, so that the rest never change.
func guards(star catalog.StarSystemDef, delta *catalog.SystemDelta, g, firstID int, x, y float64) []catalog.DroneEntity {
	rng := prng.NewSeededRng(prng.HashCoords(star.Seed, int32(g), 0, guardSalt))
	hazard := 1
	if g == 0 || star.Trait == catalog.TraitHive {
		hazard = max(star.HazardLevel, 1)
	}
	if g == 0 && star.Trait == catalog.TraitHive {
		hazard++
	}
	hazard = min(hazard, 5)
	out := Crew(rng, PickGroup(rng, catalog.Drones.Groups, hazard), star.ID+"-drn", firstID, x, y, x, y)
	for i := range out {
		dr := &out[i]
		dr.Returned = delta != nil && containsString(delta.ReturnedDroneIDs, dr.ID)
		if dr.Variant == catalog.DroneSentinel && !dr.Returned && holdsRelics(star, firstID+i, relicSaltSentinel) {
			dr.Loot[catalog.ResourceRelic] = 1
		}
	}
	return out
}

// PickGroup draws one of the groups of a hazard level.
func PickGroup(rng *prng.SeededRng, all []catalog.DroneGroup, hazard int) []string {
	var groups []catalog.DroneGroup
	total := 0
	for _, gr := range all {
		if gr.Hazard == hazard {
			groups, total = append(groups, gr), total+gr.Weight
		}
	}
	roll, pick := rng.Int(0, total-1), 0
	for roll >= groups[pick].Weight {
		roll -= groups[pick].Weight
		pick++
	}
	return groups[pick].Drones
}

// Crew makes new drones in a ring around x, y that belong to the group anchored at ax, ay.
func Crew(rng *prng.SeededRng, members []string, idPrefix string, firstID int, x, y, ax, ay float64) []catalog.DroneEntity {
	var out []catalog.DroneEntity
	turn := rng.Range(0, math.Pi*2)
	for slot, variant := range members {
		def, n := catalog.DroneTypes[variant], firstID+slot
		id := fmt.Sprintf("%s%d", idPrefix, n)
		angle := turn + float64(slot)/float64(len(members))*math.Pi*2
		cooldown := rng.Range(0.2, 0.8)
		loot := make(map[catalog.ResourceID]int)
		for _, l := range def.Loot {
			loot[l.ID] = rng.Int(l.Min, l.Max)
		}
		out = append(out, catalog.DroneEntity{
			ID: id, Name: fmt.Sprintf("%s %d", def.Name, n+1), Variant: variant, Slot: slot,
			X: x + math.Cos(angle)*110, Y: y + math.Sin(angle)*110, Angle: angle, AnchorX: ax, AnchorY: ay,
			PatrolRadius: 135, AggroRange: def.AggroRange,
			Hull: def.Hull, MaxHull: def.Hull, Shield: def.Shield, MaxShield: def.Shield,
			DPS: def.DPS, WeaponRange: def.WeaponRange, FireCooldown: cooldown, Speed: def.Speed, Loot: loot,
		})
	}
	return out
}

// holdsRelics uses its own hash rather than the system's random sequence, so changing the
// chance moves nothing else on the map.
func holdsRelics(star catalog.StarSystemDef, i int, salt int32) bool {
	chance := catalog.Rules.Map.RelicChance[star.Security]
	if star.Trait == catalog.TraitRuins {
		chance = catalog.Rules.Map.RegionRelicChance.Ruins
	} else if star.Trait != "" {
		chance = catalog.Rules.Map.RegionRelicChance.Other
	}
	return float64(prng.HashCoords(star.Seed, int32(i), 0, salt))/4294967296 < chance
}

// RelicsIn counts the relics left to find in a system.
func RelicsIn(sys *catalog.ActiveSystemState) int {
	n := 0
	for _, d := range sys.Derelicts {
		n += d.Loot[catalog.ResourceRelic]
	}
	for _, d := range sys.Drones {
		n += d.Loot[catalog.ResourceRelic]
	}
	return n
}

const refillSec = 30

// grown is how much of a slow vein comes back between two moments, in seconds. Short steps add up
// to the same as one long one.
func grown(maxAmount int, hours, from, to float64) int {
	perSec := float64(maxAmount) / (hours * 3600)
	return max(0, int(math.Floor(to*perSec)-math.Floor(from*perSec)))
}

// ReplenishSystemAsteroids grows belts back, and is called every 30 seconds; cycle counts the calls.
// Common ore comes back in a few minutes, up to two empty veins at a time, and dearer ore slowly.
// Any asteroid in activeMiningIDs is skipped, so that a miner's estimate stays right. untouched is the belt
// as it was made. It reports whether anything changed, and whether everything is full.
func ReplenishSystemAsteroids(sys *catalog.ActiveSystemState, untouched []catalog.AsteroidNode, activeMiningIDs map[string]bool, cycle int) (changed, full bool) {
	full = true
	existing := make(map[string]bool, len(sys.Asteroids))
	slow := func(a catalog.AsteroidNode) (int, bool) {
		hours := catalog.Resources[a.ResourceID].RefillHours
		if hours == 0 {
			return 0, false
		}
		return grown(a.MaxAmount, hours, float64(cycle-1)*refillSec, float64(cycle)*refillSec), true
	}
	for i := range sys.Asteroids {
		a := &sys.Asteroids[i]
		if catalog.Resources[a.ResourceID].Hidden {
			continue // see internal/sim/deep_veins.go
		}
		existing[a.ID] = true
		if a.Amount >= a.MaxAmount {
			continue
		}
		full = false
		if activeMiningIDs[a.ID] {
			continue
		}
		add, isSlow := slow(*a)
		if !isSlow {
			add = max(2, int(math.Round(float64(a.MaxAmount)*catalog.Rules.Map.BeltRefillShare)))
		}
		if add > 0 {
			a.Amount = min(a.MaxAmount, a.Amount+add)
			changed = true
		}
	}
	respawned := 0
	for _, fa := range untouched {
		if existing[fa.ID] {
			continue
		}
		full = false
		amt, isSlow := slow(fa)
		if !isSlow {
			if respawned >= 2 {
				continue
			}
			respawned++
			amt = min(fa.MaxAmount, max(12, int(math.Round(float64(fa.MaxAmount)*0.45))))
		}
		if amt > 0 {
			fa.Amount = amt
			sys.Asteroids = append(sys.Asteroids, fa)
			changed = true
		}
	}
	return changed, full
}

// CatchUpBelts adds what grew back while nobody kept count, to a system about to be loaded.
func CatchUpBelts(star catalog.StarSystemDef, delta *catalog.SystemDelta, nowMs int64) {
	if delta.AsteroidsAt == 0 || nowMs <= delta.AsteroidsAt {
		return
	}
	from, to := float64(delta.AsteroidsAt)/1000, float64(nowMs)/1000
	for _, a := range HydrateStarSystem(star, nil).Asteroids {
		left, ok := delta.AsteroidAmounts[a.ID]
		if !ok {
			continue
		}
		add := 0
		if hours := catalog.Resources[a.ResourceID].RefillHours; hours > 0 {
			add = grown(a.MaxAmount, hours, from, to)
		} else {
			add = int(math.Round(float64(a.MaxAmount) * catalog.Rules.Map.BeltRefillShare * math.Floor((to-from)/refillSec)))
		}
		delta.AsteroidAmounts[a.ID] = min(a.MaxAmount, left+add)
	}
	delta.AsteroidsAt = nowMs
}
