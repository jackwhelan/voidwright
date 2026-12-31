package planet

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Region is one part of a planet, with a character of its own. The smallest planets are a single
// one without a character, whose Def is nil.
type Region struct {
	Def  *catalog.RegionDef
	Name string
}

// much is how much of a terrain there is here, in percent of what the planet usually has.
func (r Region) much(terrain string) int {
	if r.Def == nil {
		return 100
	}
	if terrain == "forest" && r.Def.Forest > 0 {
		return r.Def.Forest
	}
	switch catalog.TerrainByID[terrain].Rough {
	case "H":
		return r.Def.High
	case "W":
		return r.Def.Liquid
	}
	return r.Def.Land
}

// regionsOn lists the kinds of region a world can have.
func regionsOn(world catalog.WorldDef) (out []*catalog.RegionDef) {
	for i := range catalog.Planets.Regions {
		def := &catalog.Planets.Regions[i]
		has := def.Needs == ""
		for _, s := range world.Shares {
			t := catalog.TerrainByID[s.Terrain]
			has = has || def.Needs == t.Rough || def.Needs == t.Char
		}
		if has && def.Gas == (world.Name == "Gas Dwarf") {
			out = append(out, def)
		}
	}
	return out
}

// newRegions divides a planet into regions, and says which one each hex is in.
func newRegions(p *Profile) ([]Region, []uint8) {
	r := catalog.Planets.Rules
	regionOf := make([]uint8, p.Width*p.Height)
	cols, rows := p.Width/r.RegionWidth, p.Height/r.RegionHeight
	if cols*rows < 2 {
		return []Region{{}}, regionOf
	}
	// Its own random numbers, so that regions can change without moving anything else.
	rng := prng.NewSeededRng(prng.HashString(fmt.Sprintf("%d:regions", p.Seed)))
	kinds := regionsOn(catalog.Worlds[p.World])
	names := slices.Clone(catalog.Planets.RegionNames)
	regions, centers := make([]Region, cols*rows), make([]int, cols*rows)
	for i := range regions {
		row, col := i/cols, i%cols
		// Seldom the same as the one to the west or north, or it would not feel like another place.
		choice := slices.DeleteFunc(slices.Clone(kinds), func(d *catalog.RegionDef) bool {
			same := col > 0 && regions[i-1].Def == d || row > 0 && regions[i-cols].Def == d || col == cols-1 && cols > 2 && regions[row*cols].Def == d
			return same && rng.Int(1, 4) > 1
		})
		if len(choice) == 0 {
			choice = kinds
		}
		def := prng.Pick(rng, choice)
		at := rng.Int(0, len(names)-1)
		regions[i] = Region{Def: def, Name: names[at] + " " + nameOf(def, p.World)}
		names = slices.Delete(names, at, at+1)
		centers[i] = (row*r.RegionHeight+r.RegionHeight/2+rng.Int(-3, 3))*p.Width + col*r.RegionWidth + r.RegionWidth/2 + rng.Int(-2, 2)
	}
	// Each hex belongs to the nearest centre, give or take a little.
	for hex := range regionOf {
		row, col := min(rows-1, hex/p.Width/r.RegionHeight), min(cols-1, hex%p.Width/r.RegionWidth)
		best := 1 << 30
		for dr := -1; dr <= 1; dr++ {
			for dc := -1; dc <= 1; dc++ {
				if row+dr < 0 || row+dr >= rows {
					continue
				}
				i := (row+dr)*cols + (col+dc+cols)%cols
				if d := Distance(hex, centers[i], p.Width, true)*4 + rng.Int(0, 5); d < best {
					best, regionOf[hex] = d, uint8(i)
				}
			}
		}
	}
	return regions, regionOf
}

func nameOf(def *catalog.RegionDef, world string) string {
	if def.ID == "sea" && (world == "Volcanic World" || world == "Iron Core") {
		return "Lava Field"
	}
	return def.Name
}

// ensureDeposit makes sure that a planet has something worth mining.
func (s *Surface) ensureDeposit(primary catalog.ResourceID) {
	hexes := slices.SortedFunc(maps.Keys(s.Deposits), cmp.Compare[int])
	for _, h := range hexes {
		if s.Deposits[h].Size >= 2 && catalog.TerrainByChar[s.Terrain[h]].Buildable {
			return
		}
	}
	for h := range s.Terrain {
		if catalog.TerrainByChar[s.Terrain[h]].Buildable && !s.Vents[h] && !s.Fertile[h] {
			s.Deposits[h] = catalog.Deposit{ResourceID: primary, Size: 2}
			return
		}
	}
}
