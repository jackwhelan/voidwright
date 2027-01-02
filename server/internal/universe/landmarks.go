package universe

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Landmarks mirror src/sim-core/landmarks.ts. Keep them in step.

const (
	holeSalt   int32 = 50021
	relaySalt  int32 = 50023
	traderSalt int32 = 50033
	nebulaSalt int32 = 50047
	spotSalt   int32 = 50051
	offerSalt  int32 = 50053
)

// Landmarks is every landmark in the galaxy. It is shared, so do not change it.
type Landmarks struct {
	Sites   map[string]catalog.LandmarkKind // by system ID
	Nebulae []catalog.Nebula
	Clouded map[string]int // system ID -> the nebula it lies in
}

// eachPoint calls back for each point of a loose grid over the galaxy.
func eachPoint(worldSeed uint32, s catalog.Spread, salt int32, fn func(x, y float64, rng *prng.SeededRng)) {
	n := int(math.Ceil(catalog.Rules.Galaxy.RadiusLY / s.EveryLY))
	for gx := -n; gx <= n; gx++ {
		for gy := -n; gy <= n; gy++ {
			if gx == 0 && gy == 0 && s.Offset == 0 {
				continue // Cradle Prime is there
			}
			rng := prng.NewSeededRng(prng.HashCoords(worldSeed, int32(gx), int32(gy), salt))
			x := (float64(gx)+s.Offset)*s.EveryLY + rng.Range(-s.JitterLY, s.JitterLY)
			y := (float64(gy)+s.Offset)*s.EveryLY + rng.Range(-s.JitterLY, s.JitterLY)
			fn(x, y, rng)
		}
	}
}

var (
	landmarksMu   sync.Mutex
	madeLandmarks = map[uint32]*Landmarks{}
)

func LandmarksOf(worldSeed uint32) *Landmarks {
	landmarksMu.Lock()
	defer landmarksMu.Unlock()
	if l, ok := madeLandmarks[worldSeed]; ok {
		return l
	}
	index := GenerateGalaxy(worldSeed).Index
	l := &Landmarks{Sites: map[string]catalog.LandmarkKind{}, Clouded: map[string]int{}}
	place := func(kind catalog.LandmarkKind, s catalog.Spread, salt int32) {
		eachPoint(worldSeed, s, salt, func(x, y float64, _ *prng.SeededRng) {
			best, near := "", math.Inf(1)
			index.Near(x, y, catalog.Landmarks.SiteReachLY, func(star catalog.StarSystemDef, ly float64) {
				if _, taken := l.Sites[star.ID]; !taken && star.Security == catalog.SecurityDeepVoid && ly < near {
					best, near = star.ID, ly
				}
			})
			if best != "" {
				l.Sites[best] = kind
			}
		})
	}
	c := catalog.Landmarks
	place(catalog.LandmarkBlackHole, c.BlackHole.Spread, holeSalt)
	place(catalog.LandmarkRelay, c.Relay.Spread, relaySalt)
	place(catalog.LandmarkTrader, c.Trader.Spread, traderSalt)

	eachPoint(worldSeed, c.Nebula.Spread, nebulaSalt, func(x, y float64, rng *prng.SeededRng) {
		there := rng.Next() < c.Nebula.Chance
		name := prng.Pick(rng, c.Nebula.First) + " " + prng.Pick(rng, c.Nebula.Last)
		n := catalog.Nebula{Name: name, X: x, Y: y, RadiusLY: rng.Range(c.Nebula.MinLY, c.Nebula.MaxLY)}
		if !there {
			return
		}
		inside := []string{}
		index.Near(x, y, n.RadiusLY, func(star catalog.StarSystemDef, _ float64) {
			if _, taken := l.Clouded[star.ID]; !taken && star.Security == catalog.SecurityDeepVoid {
				inside = append(inside, star.ID)
			}
		})
		if len(inside) == 0 {
			return
		}
		for _, id := range inside {
			l.Clouded[id] = len(l.Nebulae)
		}
		l.Nebulae = append(l.Nebulae, n)
	})
	madeLandmarks[worldSeed] = l
	return l
}

// With returns the landmarks together with what events left in the sky. skyLandmarks in src/sim-core/landmarks.ts
// does the same.
func (l *Landmarks) With(changes []catalog.SkyChange, stars map[string]catalog.StarSystemDef, index StarIndex) *Landmarks {
	out := &Landmarks{Sites: maps.Clone(l.Sites), Nebulae: slices.Clone(l.Nebulae), Clouded: maps.Clone(l.Clouded)}
	for _, c := range changes {
		star, ok := stars[c.SystemID]
		if !ok {
			continue
		}
		switch c.Kind {
		case catalog.SkyHole:
			out.Sites[star.ID] = catalog.LandmarkBlackHole
		case catalog.SkyNebula:
			index.Near(star.X, star.Y, c.RadiusLY, func(s catalog.StarSystemDef, _ float64) {
				if _, taken := out.Clouded[s.ID]; !taken && s.Security == catalog.SecurityDeepVoid {
					out.Clouded[s.ID] = len(out.Nebulae)
				}
			})
			out.Nebulae = append(out.Nebulae, catalog.Nebula{Name: c.Name, X: star.X, Y: star.Y, RadiusLY: c.RadiusLY})
		}
	}
	return out
}

// LandmarkSpot is where a relay or trader floats in its system.
func LandmarkSpot(star catalog.StarSystemDef) (x, y float64) {
	rng := prng.NewSeededRng(prng.HashCoords(star.Seed, 0, 0, spotSalt))
	angle := rng.Range(0, math.Pi*2)
	r := rng.Range(300, 360) * SystemScale(star)
	return math.Cos(angle) * r, math.Sin(angle) * r
}

// RelayGoods is what it takes to repair the dead relay in a system.
func RelayGoods(star catalog.StarSystemDef) map[catalog.ResourceID]int {
	mult, out := catalog.Landmarks.Relay.RingMult[RingOf(star)], map[catalog.ResourceID]int{}
	for id, n := range catalog.Landmarks.Relay.Goods {
		out[id] = int(math.Round(float64(n) * mult))
	}
	return out
}

func TraderName(star catalog.StarSystemDef) string {
	names := catalog.Landmarks.Trader.Names
	return names[star.Seed%uint32(len(names))]
}

// TraderOffers is what a trader swaps on a day, counted from 1970 in UTC.
func TraderOffers(star catalog.StarSystemDef, day int64) []catalog.TraderOffer {
	rng := prng.NewSeededRng(prng.HashCoords(star.Seed, int32(day), 0, offerSalt))
	left := append([]catalog.TraderSwap{}, catalog.Landmarks.Trader.Swaps...)
	offers := []catalog.TraderOffer{}
	for len(offers) < catalog.Landmarks.Trader.Offers {
		total := 0.0
		for _, s := range left {
			total += s.Weight
		}
		roll, at := rng.Next()*total, len(left)-1
		for i, s := range left {
			if roll -= s.Weight; roll < 0 {
				at = i
				break
			}
		}
		s := left[at]
		left = append(left[:at], left[at+1:]...)
		offers = append(offers, catalog.TraderOffer{Give: s.Give, Units: s.Units, Get: s.Get, Gets: s.Gets, Left: s.Stock})
	}
	return offers
}

// IceField is what a comet left in a system's belt: more deuterium and helion-3, in asteroids of their own.
func IceField(star catalog.StarSystemDef, delta *catalog.SystemDelta) []catalog.AsteroidNode {
	star.Iced = false
	belt := HydrateStarSystem(star, nil).Asteroids // full, whatever is left of it now
	f, out := &catalog.Sky.Comet.Field, []catalog.AsteroidNode{}
	rng := prng.NewSeededRng(prng.HashString(star.ID + ":ice"))
	for _, ore := range slices.Sorted(maps.Keys(f.Least)) {
		had := 0
		for _, a := range belt {
			if a.ResourceID == ore {
				had += a.MaxAmount
			}
		}
		units := max(f.Least[ore], int(math.Round(float64(had)*f.Share)))
		for i := range f.Pieces {
			angle, r := rng.Range(0, math.Pi*2), rng.Range(300, 720)*SystemScale(star)
			a := catalog.AsteroidNode{
				ID: fmt.Sprintf("%s-ice-%s%d", star.ID, ore, i), Name: "Comet ice, " + catalog.Resources[ore].Name, ResourceID: ore,
				X: math.Cos(angle) * r, Y: math.Sin(angle) * r, Radius: rng.Range(13, 19), MaxAmount: units*(i+1)/f.Pieces - units*i/f.Pieces,
			}
			a.Amount = a.MaxAmount
			if delta != nil {
				if left, ok := delta.AsteroidAmounts[a.ID]; ok {
					a.Amount = min(left, a.MaxAmount)
				}
			}
			if a.Amount > 0 {
				out = append(out, a)
			}
		}
	}
	return out
}
