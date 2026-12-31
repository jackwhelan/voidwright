package planet

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

type place struct {
	star    catalog.StarSystemDef
	planet  catalog.PlanetBody
	profile *Profile
}

func everyPlanet() (all []place) {
	stars := universe.GenerateArchipelago(42077, catalog.Rules.Map.CellRadius).Stars
	for _, id := range slices.Sorted(maps.Keys(stars)) { // the same order every time
		star := stars[id]
		for _, pl := range universe.HydrateStarSystem(star, nil).Planets {
			all = append(all, place{star, pl, NewProfile(Seed(star.Seed, pl.ID), pl, star.Security)})
		}
	}
	return all
}

func groundOf(p place) *Ground {
	s := NewSurface(p.profile, p.planet, p.star.Security)
	return &Ground{Planet: p.planet, Profile: p.profile, Surface: s, Sites: Sites(p.profile, s, 1000), Record: NewRecord(p.profile, 1000),
		Luck: func(what string) uint32 { return HashLuck(p.profile.Seed, what) }}
}

func TestEveryPlanetCanBeLandedOnAndSettled(t *testing.T) {
	worlds, ruins := map[string]bool{}, 0
	for _, p := range everyPlanet() {
		worlds[p.profile.World] = true
		if p.star.Security != catalog.SecurityCore && slices.Contains(p.profile.Traits, "ruins") {
			ruins++
		}
		land, build := 0, 0
		s := NewSurface(p.profile, p.planet, p.star.Security)
		for _, c := range []byte(s.Terrain) {
			if catalog.TerrainByChar[c].Rough == "L" {
				land++
			}
			if catalog.TerrainByChar[c].Buildable {
				build++
			}
		}
		if len(s.Terrain) != s.Width*s.Height || land <= 10 || build <= 10 {
			t.Errorf("%s has %d hexes to land on and %d to build on", p.planet.ID, land, build)
		}
	}
	if len(worlds) != 10 {
		t.Errorf("%d kinds of world, want 10", len(worlds))
	}
	if ruins <= 20 || ruins >= 140 {
		t.Errorf("%d vaults outside the Core: they must be rare", ruins)
	}
}

func TestSitesMove(t *testing.T) {
	p := everyPlanet()[0]
	s := NewSurface(p.profile, p.planet, p.star.Security)
	if fmt.Sprint(Sites(p.profile, s, 1)) == fmt.Sprint(Sites(p.profile, s, 2)) {
		t.Fatal("the same sites after they should have moved")
	}
}

func TestHexesWrapEastToWest(t *testing.T) {
	for _, hex := range []int{0, 15, 16, 31, 85, 159} {
		for _, n := range Neighbors(hex, 16, 10, true) {
			if Distance(hex, n, 16, true) != 1 || !slices.Contains(Neighbors(n, 16, 10, true), hex) {
				t.Errorf("%d and %d disagree on being neighbours", hex, n)
			}
		}
	}
}

func copyVault(v *catalog.VaultState) *catalog.VaultState {
	c := *v
	c.Guards = slices.Clone(v.Guards)
	return &c
}

// solveVault counts the turns of the shortest way to the core that no guard strikes on. 0 means there is none.
func solveVault(start *catalog.VaultState) int {
	key := func(v *catalog.VaultState) string {
		return fmt.Sprint(v.Hex, v.Cells, v.Tiles, v.TurnsLeft%2, v.Guards)
	}
	seen, layer := map[string]bool{key(start): true}, []*catalog.VaultState{start}
	for turn := 1; len(layer) > 0; turn++ {
		var next []*catalog.VaultState
		for _, v := range layer {
			if v.TurnsLeft <= 1 {
				continue
			}
			try := func(action string, hex int) bool {
				c := copyVault(v)
				r := stepVault(c, action, hex)
				if r.won {
					return true
				}
				if k := key(c); r.err == "" && r.hits == 0 && !seen[k] {
					seen[k] = true
					next = append(next, c)
				}
				return false
			}
			try("wait", -1)
			for _, h := range Neighbors(v.Hex, v.Width, v.Height, false) {
				if try("move", h) {
					return turn
				}
				try("power", h)
			}
		}
		layer = next
	}
	return 0
}

func TestVaultsCanBeWonWithoutAScratch(t *testing.T) {
	for seed := range uint32(4) {
		turns := solveVault(NewVault((seed + 1) * 104729))
		if turns <= 10 || turns >= catalog.Planets.Vault.Turns { // possible, but not a walk in the park
			t.Errorf("vault %d takes %d turns", seed+1, turns)
		}
	}
}

func TestDetailedScansRunOutUntilSitesMove(t *testing.T) {
	g := groundOf(everyPlanet()[0])
	if Survey(g, "terrain", 0, 0).Err == "" {
		t.Fatal("a detailed scan before the rough one")
	}
	Survey(g, "", 0, 0)
	if view := View(g, false, nil); strings.Trim(view.Tiles, "LHW") != "" || len(view.Features) != 0 {
		t.Fatalf("a rough scan shows %q and %v", view.Tiles, view.Features)
	}
	for sector := range catalog.Planets.Rules.SurveyPasses {
		if r := Survey(g, "signals", sector, 0); r.Err != "" {
			t.Fatal(r.Err)
		}
	}
	if Survey(g, "terrain", 0, 0).Err == "" {
		t.Fatal("more scans than allowed")
	}
	found := View(g, false, nil).Features
	if len(found) == 0 {
		t.Fatal("no signals")
	}
	for _, f := range found {
		if f.Site != "signal" || f.Deposit != nil { // what a site is stays hidden
			t.Fatalf("a signal scan shows %+v", f)
		}
	}
	Refresh(g.Record, 1001)
	if len(g.Record.Passes) != 0 || len(View(g, false, nil).Features) != 0 {
		t.Fatal("old signals and scans are left after the sites moved")
	}
}

func TestRoverOutOfPowerLosesItsHaul(t *testing.T) {
	for i, p := range everyPlanet() {
		if i%10 != 0 {
			continue
		}
		g := groundOf(p)
		Survey(g, "", 0, 0)
		landing := slices.IndexFunc([]byte(g.Surface.Terrain), func(c byte) bool { return catalog.TerrainByChar[c].Rough == "L" })
		e, r := Start(g, landing, 1)
		if r.Err != "" {
			t.Fatal(r.Err)
		}
		if Move(g, e, landing).Err == "" {
			t.Fatal("the rover moved to where it already was")
		}
		away := func(h int) int { return Distance(landing, h, g.Surface.Width, true) }
		for r.Ended == "" { // drive away from the lander until the power is gone
			e.Site = nil
			to := -1
			for _, h := range Neighbors(e.Hex, g.Surface.Width, g.Surface.Height, true) {
				if g.terrain(h).Cost <= e.Power && (to < 0 || away(h) > away(to)) {
					to = h
				}
			}
			if to < 0 { // out of power on a site: it ends once the site is dealt with
				r = checkRover(g, e)
				break
			}
			if r = Move(g, e, to); r.Err != "" {
				t.Fatal(r.Err)
			}
		}
		if r.Ended != "lost" || !strings.ContainsFunc(g.Record.Known, func(c rune) bool { return byte(c-'0')&explored != 0 }) {
			t.Errorf("%s: ended %q with %d power: the haul must be lost, and the map kept", p.planet.ID, r.Ended, e.Power)
		}
	}
}

func TestColonyLeftAloneMakesFreeChoicesAndIsUnhappy(t *testing.T) {
	for _, e := range catalog.Planets.Events {
		if safe := e.Choices[e.Safe]; safe.Credits != 0 || safe.Ore != 0 {
			t.Errorf("%s costs a player who is away %d credits and %d ore", e.ID, safe.Credits, safe.Ore)
		}
	}
	p := everyPlanet()[0]
	op := &catalog.OutpostState{ID: "o", PlanetName: "P", Tier: "colony", Morale: 90, Population: 100, PrimaryResource: p.planet.PrimaryResource,
		Storage: map[catalog.ResourceID]int{p.planet.PrimaryResource: 200}}
	ScheduleEvent(op, p.profile)
	wait := func(done func() bool) {
		for range 100 * 3600 {
			if done() {
				return
			}
			StepColony(op, p.profile, p.planet, 1)
		}
		t.Fatal("nothing happened in 100 hours")
	}
	wait(func() bool { return op.Event != nil })
	if r := AnswerEvent(op, p.profile, p.planet, 0); r.Err != "" || op.Event != nil {
		t.Fatalf("an answer did not settle it: %+v", r)
	}
	wait(func() bool { return op.Event != nil })
	op.Morale = 90
	wait(func() bool { return op.Event == nil })
	if op.Morale >= 90-12 {
		t.Fatalf("morale is still %.0f after nobody answered", op.Morale)
	}
}

// The quick way must find what checking the whole map does, also across the edges.
func TestWithinFindsEveryHexNearby(t *testing.T) {
	for _, size := range [][2]int{{16, 10}, {5, 4}, {78, 48}} {
		width, height := size[0], size[1]
		for _, hex := range []int{0, width - 1, width, width*height/2 + 3, width*height - 1} {
			for radius := range 5 {
				var want []int
				for i := range width * height {
					if Distance(hex, i, width, true) <= radius {
						want = append(want, i)
					}
				}
				if got := Within(hex, radius, width, height); !slices.Equal(got, want) {
					t.Fatalf("%dx%d, %d from %d: got %v, want %v", width, height, radius, hex, got, want)
				}
			}
		}
	}
}
