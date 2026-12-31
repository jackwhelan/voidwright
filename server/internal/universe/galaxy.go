package universe

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// MapVersion is the version of the map this code makes. Raise it, here and in galaxy.ts, with any
// change to what is generated: clients that would make a different map are sent the stars instead.
const MapVersion = 3

const (
	regionSalt int32 = 40427
	cellSalt   int32 = 40429
)

var (
	regionFirst  = []string{"Ember", "Hollow", "Silent", "Gilded", "Broken", "Pale", "Drowned", "Iron", "Glass", "Wandering", "Sunless", "Amber", "Forgotten", "Burning"}
	regionLast   = []string{"Reaches", "Marches", "Shoals", "Veil", "Expanse", "Wilds", "Deeps", "Span", "Coil", "Fields", "Narrows"}
	regionTraits = []catalog.RegionTrait{catalog.TraitRich, catalog.TraitHive, catalog.TraitRuins, catalog.TraitStormy, catalog.TraitCalm, catalog.TraitQuiet}
	hazardTypes  = []catalog.HazardType{catalog.HazardRadiation, catalog.HazardGravShear, catalog.HazardIonStorm}
)

type region struct {
	name       string
	trait      catalog.RegionTrait
	hazardType catalog.HazardType
}

func regionAt(worldSeed uint32, gx, gy int) region {
	n := float64(catalog.Rules.Galaxy.RegionCells)
	rng := prng.NewSeededRng(prng.HashCoords(worldSeed, int32(math.Floor(float64(gx+1)/n)), int32(math.Floor(float64(gy+1)/n)), regionSalt))
	name := prng.Pick(rng, regionFirst) + " " + prng.Pick(rng, regionLast)
	return region{name, prng.Pick(rng, regionTraits), prng.Pick(rng, hazardTypes)}
}

// galaxyDensity is how crowded the galaxy is at a point, from 0 between the arms to 1 in an arm or the middle.
func galaxyDensity(x, y float64) float64 {
	g := catalog.Rules.Galaxy
	r := math.Max(1, math.Hypot(x, y))
	// How far around from an arm: 0 on it, 0.5 halfway to the next.
	turn := g.Arms * (math.Atan2(y, x) - g.Twist*math.Log(r/g.BulgeLY)) / (2 * math.Pi)
	wave := 0.5 + 0.5*math.Cos(2*math.Pi*turn)
	bulge := math.Max(0, math.Min(1, (g.BulgeEndLY-r)/(g.BulgeEndLY-g.BulgeLY)))
	// One thin string of clusters across each gap, by the shortest way.
	arms := int(g.Arms)
	gap := (int(math.Floor(turn))%arms + arms) % arms
	middle := g.CrossingsLY[gap] * math.Exp(-g.CrossingSlant*(turn-math.Floor(turn)-0.5))
	if math.Abs(r-middle) < g.CrossingLY/2 {
		return 1
	}
	// Close in, the arms would be too thin to follow.
	return math.Max(bulge, math.Pow(wave, g.ArmPower*math.Min(1, r/g.ArmFullLY)))
}

// bend shifts places in slow waves, so that clusters do not stand in rows.
func bend(x, y float64) (float64, float64) {
	g := catalog.Rules.Galaxy
	most, scale := g.BendLY*math.Max(0, math.Min(1, (math.Hypot(x, y)-g.BulgeLY)/200)), g.BendScaleLY
	return x + most*math.Sin(y/scale+x/(3*scale)), y + most*math.Sin(x/scale-y/(3*scale))
}

type spot struct {
	x, y, ly, density float64
	rng               *prng.SeededRng // continues the cell's random sequence
}

// clusterSpot is the middle of the cluster in a map cell, or nil if the cell is empty.
func clusterSpot(worldSeed uint32, gx, gy int) *spot {
	g := catalog.Rules.Galaxy
	rng := prng.NewSeededRng(prng.HashCoords(worldSeed, int32(gx), int32(gy), cellSalt))
	x := float64(gx)*g.CellLY + rng.Range(-g.JitterLY, g.JitterLY)
	y := float64(gy)*g.CellLY + rng.Range(-g.JitterLY, g.JitterLY)
	x, y = bend(x, y)
	ly := math.Hypot(x, y)
	if ly < 48 || ly > g.RadiusLY { // the first clusters stand in the middle, with a Void Gulf around them
		return nil
	}
	density := galaxyDensity(x, y)
	if rng.Next() > g.GapChance+(1-g.GapChance)*density {
		return nil
	}
	return &spot{x, y, ly, density, rng}
}

// ringHazard is the hazard at a distance from Cradle: 3 in the Deep Void, 4 in the outer arms, 5 in the far reaches.
func ringHazard(ly float64) int {
	switch g := catalog.Rules.Galaxy; {
	case ly < g.OuterLY:
		return 3
	case ly < g.FarLY:
		return 4
	}
	return 5
}

var (
	madeMu sync.Mutex
	made   = map[uint32]Galaxy{}
)

// Galaxy is every system there is, and ways to find them. Only Stars is the caller's own.
type Galaxy struct {
	Stars    map[string]catalog.StarSystemDef
	List     []catalog.StarSystemDef // ordered by ID
	Clusters []catalog.ClusterSummary
	Index    StarIndex
}

// rareOres are what tier III is made of that the Core and Frontier do not have.
var rareOres = []catalog.ResourceID{catalog.ResourceAetherite, "iridium", "thorium"}

// EnsureRareOres makes sure that a Meridian with tier II modules can reach each rare ore, or nobody
// could ever build a tier III drive. An ore that chance left out goes to one of the furthest systems
// it can reach. It mirrors ensureRareOres in src/sim-core/galaxy.ts.
func EnsureRareOres(stars map[string]catalog.StarSystemDef) {
	hull := catalog.Hulls[catalog.HullMeridian]
	ly := math.Round(catalog.Modules["drive_t2"].JumpRangeLY*hull.JumpRangeMult*10) / 10
	hazard := catalog.Modules["shield_t2"].HazardRating + hull.InnateHazardRating
	near := []catalog.StarSystemDef{stars[catalog.CoreHomeSystemID]}
	seen := map[string]bool{near[0].ID: true}
	for i := 0; i < len(near); i++ {
		for id, o := range stars {
			if !seen[id] && o.HazardLevel <= hazard && math.Hypot(o.X-near[i].X, o.Y-near[i].Y) <= ly {
				seen[id] = true
				near = append(near, o)
			}
		}
	}
	slices.SortFunc(near, func(a, b catalog.StarSystemDef) int {
		return cmp.Or(cmp.Compare(b.DistanceLY, a.DistanceLY), cmp.Compare(a.ID, b.ID))
	})
	next := 0
	for _, ore := range rareOres {
		if !slices.ContainsFunc(near, func(s catalog.StarSystemDef) bool { return slices.Contains(OresIn(s), ore) }) {
			s := near[next]
			s.ExtraOres = []catalog.ResourceID{ore}
			stars[s.ID] = s
			next++
		}
	}
}

// GenerateGalaxy makes the whole galaxy: the archipelago around Cradle, and a disc of spiral arms
// around that. It matches generateGalaxy in src/sim-core/galaxy.ts.
func GenerateGalaxy(worldSeed uint32) Galaxy {
	madeMu.Lock()
	defer madeMu.Unlock()
	g, ok := made[worldSeed]
	if !ok {
		uni := makeGalaxy(worldSeed)
		list := slices.SortedFunc(maps.Values(uni.Stars), func(a, b catalog.StarSystemDef) int { return strings.Compare(a.ID, b.ID) })
		g = Galaxy{Stars: uni.Stars, List: list, Clusters: uni.Clusters, Index: IndexStars(list)}
		made[worldSeed] = g
	}
	g.Stars = maps.Clone(g.Stars)
	return g
}

func makeGalaxy(worldSeed uint32) GeneratedUniverse {
	g, inner := catalog.Rules.Galaxy, catalog.Rules.Map.CellRadius
	uni := GenerateArchipelago(worldSeed, inner)
	EnsureRareOres(uni.Stars)
	reach := int(math.Ceil(g.RadiusLY / g.CellLY))
	for gx := -reach; gx <= reach; gx++ {
		for gy := -reach; gy <= reach; gy++ {
			if max(absInt(gx), absInt(gy)) <= inner {
				continue
			}
			at := clusterSpot(worldSeed, gx, gy)
			if at == nil {
				continue
			}
			reg := regionAt(worldSeed, gx, gy)
			hazard := ringHazard(at.ly)
			switch reg.trait {
			case catalog.TraitStormy:
				hazard = min(5, hazard+1)
			case catalog.TraitCalm:
				hazard--
			}
			// The sector number is the same for a cluster and its stars, and no two clusters share one.
			sector := (gx+reach)*(2*reach+1) + gy + reach + 1
			name := fmt.Sprintf("%s %d", clusterNames[prng.HashCoords(worldSeed, int32(gx), int32(gy), 31)%uint32(len(clusterNames))], sector)
			count := 0
			if at.density > 0.6 {
				count = at.rng.Int(5, 10)
			} else {
				count = at.rng.Int(3, 6)
			}
			stars, summary := generateClusterAt(worldSeed, fmt.Sprintf("cell_%d_%d", gx, gy), name, gx, gy, at.x, at.y,
				count, catalog.SecurityDeepVoid, hazard, reg.hazardType)
			for _, s := range stars {
				s.Name = fmt.Sprintf("%s %d", s.Name, sector)
				s.Region, s.Trait = reg.name, reg.trait
				uni.Stars[s.ID] = s
			}
			summary.Region, summary.Trait = reg.name, reg.trait
			uni.Clusters = append(uni.Clusters, summary)
		}
	}
	return uni
}

// StarIndex finds systems by place without searching all of them.
type StarIndex map[[2]int][]catalog.StarSystemDef

func cellOf(v float64) int { return int(math.Floor(v / catalog.Rules.Galaxy.CellLY)) }

func IndexStars(stars []catalog.StarSystemDef) StarIndex {
	idx := StarIndex{}
	for _, s := range stars {
		c := [2]int{cellOf(s.X), cellOf(s.Y)}
		idx[c] = append(idx[c], s)
	}
	return idx
}

// Near calls fn with each system within a distance and how far it is, in no particular order.
func (idx StarIndex) Near(x, y, ly float64, fn func(star catalog.StarSystemDef, ly float64)) {
	for cx := cellOf(x - ly); cx <= cellOf(x+ly); cx++ {
		for cy := cellOf(y - ly); cy <= cellOf(y+ly); cy++ {
			for _, s := range idx[[2]int{cx, cy}] {
				if d := math.Hypot(s.X-x, s.Y-y); d <= ly {
					fn(s, d)
				}
			}
		}
	}
}
