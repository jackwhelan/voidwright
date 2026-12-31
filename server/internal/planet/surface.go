// Package planet works out what a planet is like, runs rovers on its surface and looks after
// colonies. The client works out NewProfile itself, for the map: src/sim-core/planets.ts must draw
// its random numbers in the same order.
package planet

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

type Profile struct {
	Seed         uint32
	World        string
	Gravity      int // hundredths of a g
	Temperature  int // °C
	Water        int // percent
	Atmosphere   string
	Radiation    int      // 0..3
	Stability    int      // 1 (restless) .. 5 (calm)
	Habitability int      // 5..100
	Traits       []string // the first is plain to see, the others must be found
	Width        int
	Height       int
	Passes       int // close scans until sites move
	HexesPerSite int
	Effects      catalog.GroundEffects
	Risk         int // percent change in how often colony events come
}

type Surface struct {
	Width, Height int
	Terrain       string // one char for each hex, row by row
	Deposits      map[int]catalog.Deposit
	Vents         map[int]bool
	Fertile       map[int]bool
	VaultHex      int // -1 if none
	Regions       []Region
	RegionOf      []uint8
}

// pickWeighted takes a weight function because the definitions are different types.
func pickWeighted[T any](rng *prng.SeededRng, items []T, weight func(T) int) T {
	total := 0
	for _, i := range items {
		total += weight(i)
	}
	roll := rng.Int(1, total)
	for _, i := range items {
		if roll -= weight(i); roll <= 0 {
			return i
		}
	}
	return items[len(items)-1]
}

type goods struct {
	id catalog.ResourceID
	n  int
}

func rollLoot(rng *prng.SeededRng, loot []catalog.LootRange, pl catalog.PlanetBody) []goods {
	out := make([]goods, 0, len(loot))
	for _, l := range loot {
		id := catalog.ResourceID(l.Item)
		switch l.Item {
		case "primary":
			id = pl.PrimaryResource
		case "secondary":
			id = pl.SecondaryResource
		}
		out = append(out, goods{id, rng.Int(l.Min, l.Max)})
	}
	return out
}

// Seed is what solo uses. A server mixes in a secret instead, since its players know the star's seed.
func Seed(starSeed uint32, planetID string) uint32 {
	return prng.HashString(fmt.Sprintf("%d:%s:surface", starSeed, planetID))
}

// percentOf rounds halves up, as Math.round does. Neither number is negative.
func percentOf(a, percent int) int { return (a*percent + 50) / 100 }

func abs(n int) int { return max(n, -n) }

func NewProfile(seed uint32, pl catalog.PlanetBody, zone catalog.SecurityZone) *Profile {
	rng := prng.NewSeededRng(seed)
	world := catalog.Worlds[pl.Classification]
	rare := rng.Int(1, catalog.Planets.Rules.RareWorldOneIn) == 1
	var rares []catalog.WorldDef
	for _, w := range catalog.Planets.Worlds {
		if w.Rare {
			rares = append(rares, w)
		}
	}
	if pick := prng.Pick(rng, rares); rare {
		world = pick
	}
	p := &Profile{Seed: seed, World: world.Name}
	p.Gravity = rng.Int(world.Gravity[0], world.Gravity[1])
	p.Temperature = rng.Int(world.Temperature[0], world.Temperature[1])
	p.Water = rng.Int(world.Water[0], world.Water[1])
	p.Atmosphere = prng.Pick(rng, world.Atmosphere)
	if zone == catalog.SecurityCore {
		p.Radiation = rng.Int(0, 1)
	} else {
		p.Radiation = rng.Int(0, 3)
	}
	p.Stability = rng.Int(1, 5)

	count := rng.Int(1, 3)
	if world.Name == "Precursor World" {
		p.Traits = append(p.Traits, "ruins")
	}
	for len(p.Traits) < count {
		left := slices.DeleteFunc(slices.Clone(catalog.Planets.Traits), func(t catalog.TraitDef) bool { return slices.Contains(p.Traits, t.ID) })
		p.Traits = append(p.Traits, pickWeighted(rng, left, func(t catalog.TraitDef) int { return t.Weight }).ID)
	}

	comfort := 100 - min(50, abs(p.Temperature-15)/2) - map[string]int{"none": 25, "toxic": 35, "thin": 10}[p.Atmosphere] - p.Radiation*5
	if p.Water < 10 {
		comfort -= 15
	}
	p.Habitability = max(5, min(100, comfort))

	e := world.Effects
	p.Risk = (3 - p.Stability) * 10
	for _, id := range p.Traits {
		t := catalog.Traits[id]
		e.Output = percentOf(e.Output, t.Effects.Output)
		e.Growth = percentOf(e.Growth, t.Effects.Growth)
		e.Build = percentOf(e.Build, t.Effects.Build)
		e.Wages = percentOf(e.Wages, t.Effects.Wages)
		p.Risk += t.Risk
	}
	e.Growth = percentOf(e.Growth, 50+p.Habitability)
	e.Build += max(0, (p.Gravity-100)/4)
	p.Effects = e

	for _, s := range catalog.Planets.Rules.Sizes {
		if pl.Radius < s.MaxRadius {
			p.Width, p.Height, p.Passes, p.HexesPerSite = s.Width, s.Height, s.Passes, s.HexesPerSite
			break
		}
	}
	return p
}

// Neighbors of a hex. Rows wrap from east to west if wrap is set, and every odd row sits half
// a hex to the right.
func Neighbors(hex, width, height int, wrap bool) []int {
	row, col := hex/width, hex%width
	shift := row % 2
	out := make([]int, 0, 6)
	for _, d := range [6][2]int{{1, 0}, {shift, -1}, {shift - 1, -1}, {-1, 0}, {shift - 1, 1}, {shift, 1}} {
		r, c := row+d[1], col+d[0]
		if r < 0 || r >= height || (!wrap && (c < 0 || c >= width)) {
			continue
		}
		out = append(out, r*width+(c+width)%width)
	}
	return out
}

func Distance(a, b, width int, wrap bool) int {
	ar, br := a/width, b/width
	ax := a%width - (ar-ar%2)/2
	turns := []int{0}
	if wrap {
		turns = []int{-width, 0, width}
	}
	best := 1 << 30
	for _, turn := range turns {
		dx, dz := ax-(b%width+turn-(br-br%2)/2), ar-br
		best = min(best, (abs(dx)+abs(dz)+abs(dx+dz))/2)
	}
	return best
}

// Within lists the hexes at most radius away, lowest first. It looks only at the rows and columns
// nearby, because the biggest maps have thousands of hexes.
func Within(hex, radius, width, height int) []int {
	row, col := hex/width, hex%width
	from, span := col-radius, min(width, 2*radius+1)
	out := make([]int, 0, 3*radius*(radius+1)+1)
	for r := max(0, row-radius); r <= min(height-1, row+radius); r++ {
		start := len(out)
		for c := from; c < from+span; c++ {
			if i := r*width + ((c%width)+width)%width; Distance(hex, i, width, true) <= radius {
				out = append(out, i)
			}
		}
		slices.Sort(out[start:])
	}
	return out
}

func NewSurface(p *Profile, pl catalog.PlanetBody, zone catalog.SecurityZone) *Surface {
	n := p.Width * p.Height
	world := catalog.Worlds[p.World]
	rng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:map", p.Seed)))

	// Smoothed noise, then the lowest ground gets the first terrain on the list, and so on up.
	heights := make([]int, n)
	for i := range heights {
		heights[i] = rng.Int(0, 999)
	}
	for range 2 {
		next := make([]int, n)
		for i, h := range heights {
			near := Neighbors(i, p.Width, p.Height, true)
			next[i] = h * (8 - len(near))
			for _, j := range near {
				next[i] += heights[j]
			}
		}
		heights = next
	}
	regions, regionOf := newRegions(p)
	terrain := make([]byte, n)
	order := make([][]int, len(regions))
	for i := range n {
		order[regionOf[i]] = append(order[regionOf[i]], i)
	}
	for r, hexes := range order {
		slices.SortFunc(hexes, func(a, b int) int { return cmp.Or(cmp.Compare(heights[a], heights[b]), cmp.Compare(a, b)) })
		total := 0
		for _, s := range world.Shares {
			total += s.Share * regions[r].much(s.Terrain)
		}
		for rank, hex := range hexes {
			upTo := 0
			for _, s := range world.Shares {
				if upTo += s.Share * regions[r].much(s.Terrain); rank*total < upTo*len(hexes) {
					terrain[hex] = catalog.TerrainByID[s.Terrain].Char[0]
					break
				}
			}
		}
	}

	var extra []catalog.ResourceID
	for _, id := range catalog.ResourceOrder {
		if slices.Contains(catalog.Resources[id].GroundIn, zone) {
			extra = append(extra, id)
		}
	}
	ventPercent, fertilePercent := world.VentPercent, world.FertilePercent
	for _, id := range p.Traits {
		ventPercent += catalog.Traits[id].VentPercent
		fertilePercent += catalog.Traits[id].FertilePercent
	}
	s := &Surface{Width: p.Width, Height: p.Height, Terrain: string(terrain), VaultHex: -1, Regions: regions, RegionOf: regionOf,
		Deposits: map[int]catalog.Deposit{}, Vents: map[int]bool{}, Fertile: map[int]bool{}}
	for i := range n {
		deposits, vents, fertile := catalog.Planets.Rules.DepositPercent, ventPercent, fertilePercent
		here := regions[regionOf[i]].Def
		if here != nil {
			deposits, vents, fertile = here.DepositPercent, vents+here.VentPercent, fertile+here.FertilePercent
		}
		hasDeposit := rng.Int(1, 100) <= deposits
		kind := rng.Int(1, 100)
		id := prng.Pick(rng, extra)
		size := rng.Int(1, 3)
		if here != nil && here.LargeDeposits {
			size = max(size, rng.Int(1, 3))
		}
		hasVent := rng.Int(1, 100) <= vents
		isFertile := rng.Int(1, 100) <= fertile
		rough := catalog.TerrainByChar[terrain[i]].Rough
		switch {
		case hasDeposit:
			if kind <= 60 {
				id = pl.PrimaryResource
			} else if kind <= 85 {
				id = pl.SecondaryResource
			}
			s.Deposits[i] = catalog.Deposit{ResourceID: id, Size: size}
		case hasVent && rough != "W":
			s.Vents[i] = true
		case isFertile && rough == "L":
			s.Fertile[i] = true
		}
	}
	s.ensureDeposit(pl.PrimaryResource)
	if slices.Contains(p.Traits, "ruins") {
		s.VaultHex = rng.Int(0, n-1)
		for !catalog.TerrainByChar[terrain[s.VaultHex]].Buildable {
			s.VaultHex = (s.VaultHex + 1) % n
		}
	}
	return s
}

// Sites are places worth stopping at. They move every few days, so a planet stays worth visiting.
func Sites(p *Profile, s *Surface, epoch int) map[int]string {
	rng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:sites:%d", p.Seed, epoch)))
	n := s.Width * s.Height
	defs := make([]catalog.SiteDef, 0, len(catalog.Planets.Sites))
	for _, d := range catalog.Planets.Sites {
		if d.Trait == "" || slices.Contains(p.Traits, d.Trait) {
			defs = append(defs, d)
		}
	}
	out := map[int]string{}
	if s.VaultHex >= 0 {
		out[s.VaultHex] = "vault"
	}
	for left, tries := n/p.HexesPerSite, 0; left > 0 && tries < 20*n; tries++ {
		hex := rng.Int(0, n-1)
		if r := s.Regions[s.RegionOf[hex]].Def; r != nil && rng.Int(1, 100) > r.SitePercent {
			continue
		}
		left--
		def := pickWeighted(rng, defs, func(d catalog.SiteDef) int { return d.Weight })
		if _, taken := out[hex]; !taken {
			out[hex] = def.ID
		}
	}
	crewSites(p, s, epoch, out)
	return out
}

// GroundGrowth is how fast people come to live on a spot, in percent, from soil and water nearby. It
// counts what its owner has not found yet.
func GroundGrowth(s *Surface, hex int) int {
	r := catalog.Planets.Settlement
	growth := 100
	for _, h := range Within(hex, r.BorderRadius, s.Width, s.Height) {
		if s.Fertile[h] {
			growth += r.FertileGrowth
		}
		if s.Terrain[h] == 'w' {
			growth += r.WaterGrowth
		}
	}
	return min(r.MaxGrowth, growth)
}
