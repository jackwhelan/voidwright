package planet

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// What a player knows about a hex, as bits added to '0' and kept as one char for each hex.
const (
	knowRough = 1 << iota
	knowTerrain
	knowDeposits
	knowSites // until sites move
	explored
)

// passCovers is what each kind of detailed scan shows.
var passCovers = map[string]byte{"minerals": knowDeposits, "terrain": knowTerrain, "signals": knowSites}

// Ground is one planet as one player finds it.
type Ground struct {
	Planet  catalog.PlanetBody
	Profile *Profile
	Surface *Surface
	Sites   map[int]string
	Record  *catalog.PlanetRecord
	Luck    func(what string) uint32 // seeds what choices lead to, and differs for each player
}

// Result of an action. Ended is "home", or "lost" when the haul stays behind.
type Result struct {
	Err         string
	Message     string
	Severity    string
	Ended       string
	VaultOpened bool
	HallOpened  bool
	Dead        []catalog.CrewMember
}

func refuse(format string, args ...any) Result { return Result{Err: fmt.Sprintf(format, args...)} }

func knows(rec *catalog.PlanetRecord, hex int, bit byte) bool { return (rec.Known[hex]-'0')&bit != 0 }

func learn(rec *catalog.PlanetRecord, hexes []int, bits byte) {
	known := []byte(rec.Known)
	for _, h := range hexes {
		known[h] = '0' + ((known[h] - '0') | bits)
	}
	rec.Known = string(known)
}

func NewRecord(p *Profile, epoch int) *catalog.PlanetRecord {
	return &catalog.PlanetRecord{Known: strings.Repeat("0", p.Width*p.Height), Epoch: epoch, Passes: []string{}, Used: []int{}, TraitsKnown: 1}
}

// Refresh clears what was known about sites once they have moved, and allows new scans.
func Refresh(rec *catalog.PlanetRecord, epoch int) {
	if rec.Epoch == epoch {
		return
	}
	rec.Epoch, rec.Passes, rec.Used = epoch, []string{}, []int{}
	known := []byte(rec.Known)
	for i := range known {
		known[i] = '0' + ((known[i] - '0') &^ knowSites)
	}
	rec.Known = string(known)
}

// Survey without a focus is the first rough scan. After that, each pass covers one thing in
// one region.
func Survey(g *Ground, focus string, sector, extraPasses int) Result {
	// A small planet has only so much to scan.
	rec, passes := g.Record, min(g.Profile.Passes+extraPasses, len(passCovers)*len(g.Surface.Regions))
	hasRough := knows(rec, 0, knowRough)
	if focus == "" {
		if hasRough {
			return refuse("You already have a rough map of this planet.")
		}
		all := make([]int, len(rec.Known))
		for i := range all {
			all[i] = i
		}
		learn(rec, all, knowRough)
		return Result{Message: "Rough map of " + g.Planet.Name + " complete. Choose what to look at closely.", Severity: "success"}
	}
	covers, ok := passCovers[focus]
	if !ok || sector < 0 || sector >= len(g.Surface.Regions) {
		return refuse("Unknown survey pass.")
	}
	if !hasRough {
		return refuse("Make a rough scan first.")
	}
	if len(rec.Passes) >= passes {
		return refuse("No detailed passes left until the sites change.")
	}
	key := fmt.Sprintf("%s:%d", focus, sector)
	if slices.Contains(rec.Passes, key) {
		return refuse("You have already scanned that.")
	}
	rec.Passes = append(rec.Passes, key)
	var hexes []int
	for i := range len(rec.Known) {
		if int(g.Surface.RegionOf[i]) == sector {
			hexes = append(hexes, i)
		}
	}
	learn(rec, hexes, covers)
	if focus == "terrain" {
		rec.TraitsKnown = min(len(g.Profile.Traits), rec.TraitsKnown+1)
	}
	return Result{Message: fmt.Sprintf("Detailed %s pass complete. %d left.", focus, passes-len(rec.Passes)), Severity: "success"}
}

func (g *Ground) terrain(hex int) catalog.Terrain {
	return catalog.TerrainByChar[g.Surface.Terrain[hex]]
}

// Start lands the rover. strain is how much of the usual power radiation and storms cost.
func Start(g *Ground, hex int, strain float64) (*catalog.Expedition, Result) {
	e, res := land(g, hex, strain, catalog.Planets.Rover.Power)
	if e != nil {
		arrive(g, e)
	}
	return e, res
}

func land(g *Ground, hex int, strain float64, power int) (*catalog.Expedition, Result) {
	r := catalog.Planets.Rover
	if hex < 0 || hex >= len(g.Record.Known) {
		return nil, refuse("Pick a place to land.")
	}
	if !knows(g.Record, hex, knowRough) {
		return nil, refuse("Scan the planet before landing.")
	}
	if g.terrain(hex).Rough != "L" {
		return nil, refuse("The lander needs flat, solid ground.")
	}
	lost := g.Profile.Radiation * r.PowerPerRadiation
	if slices.Contains(g.Profile.Traits, "magnetic_storms") {
		lost += r.StormPower
	}
	power -= int(math.Round(float64(lost) * strain))
	e := &catalog.Expedition{PlanetID: g.Planet.ID, Landing: hex, Hex: hex, Power: power, MaxPower: power, Hull: r.Hull,
		Haul: map[catalog.ResourceID]int{}, Log: "The rover rolls off the ramp."}
	return e, Result{Message: "Rover landed on " + g.Planet.Name + ".", Severity: "info"}
}

func arrive(g *Ground, e *catalog.Expedition) {
	radius := 1
	if g.terrain(e.Hex).Rough == "H" {
		radius = 2
	}
	seesNow := Within(e.Hex, radius, g.Surface.Width, g.Surface.Height)
	if isCrew(e) {
		fresh := 0
		for _, h := range seesNow {
			if !knows(g.Record, h, explored) {
				fresh++
			}
		}
		reach(e, catalog.GoalFar, fresh)
		if fit(e, catalog.RoleGeologist) != nil {
			learn(g.Record, Within(e.Hex, radius+1, g.Surface.Width, g.Surface.Height), knowRough|knowDeposits|knowSites)
		}
	}
	learn(g.Record, seesNow, knowRough|knowTerrain|knowDeposits|knowSites|explored)
	seen := 0
	for i := range len(g.Record.Known) {
		if knows(g.Record, i, explored) {
			seen++
		}
	}
	if seen >= catalog.Planets.Rules.TraitsKnownAfterHexes {
		g.Record.TraitsKnown = len(g.Profile.Traits)
	}
	e.Site = nil
	if site, ok := g.Sites[e.Hex]; ok && !slices.Contains(g.Record.Used, e.Hex) && (isCrew(e) || catalog.CrewPlaces[site].ID == "") {
		e.Site = &site
	}
}

// isCrew tells an expedition with people from a rover on its own.
func isCrew(e *catalog.Expedition) bool { return e.MaxHull > 0 }

// checkRover ends the expedition if the rover is wrecked, or out of power away from the lander.
func checkRover(g *Ground, e *catalog.Expedition) Result {
	if isCrew(e) {
		return checkCrew(g, e, Result{})
	}
	if e.Hull <= 0 {
		return Result{Ended: "lost", Severity: "danger", Message: "The rover is wrecked. A recovery drone brings back the shell, not the haul."}
	}
	if e.Hex == e.Landing || e.Site != nil || e.Vault != nil {
		return Result{}
	}
	for _, h := range Neighbors(e.Hex, g.Surface.Width, g.Surface.Height, true) {
		if e.Power >= g.terrain(h).Cost {
			return Result{}
		}
	}
	return Result{Ended: "lost", Severity: "danger", Message: "The rover is out of power. A recovery drone lifts it out, but the haul stays behind."}
}

func Move(g *Ground, e *catalog.Expedition, hex int) Result {
	if e.Vault != nil {
		return refuse("The rover is inside a vault.")
	}
	if e.Under != nil {
		return refuse("Your crew is underground.")
	}
	if !slices.Contains(Neighbors(e.Hex, g.Surface.Width, g.Surface.Height, true), hex) {
		return refuse("The rover moves one hex at a time.")
	}
	t := g.terrain(hex)
	cost := t.Cost
	if isCrew(e) {
		cost = moveCost(g, e, hex)
	}
	if e.Power < cost {
		return refuse("Not enough power to cross %s.", strings.ToLower(t.Name))
	}
	e.Power -= cost
	e.Hex, e.Log = hex, ""
	arrive(g, e)
	if isCrew(e) {
		e.Steps++
		if g.atCamp(e) && store(e) {
			e.Log = "Your finds are stored here."
		}
	}
	return checkRover(g, e)
}

// load takes what fits and returns what that was, in words.
func load(e *catalog.Expedition, loot []goods) string {
	var got []string
	room := catalog.Planets.Rover.Capacity
	if isCrew(e) {
		room = e.Capacity
	}
	for _, l := range loot {
		if isCrew(e) {
			l.n = crewOre(l.id, l.n)
		}
		res := catalog.Resources[l.id]
		free := room - modular.ComputeStorageVolume(e.Haul)
		take := min(l.n, int(math.Floor((free+1e-9)/res.VolumePerUnit)))
		if take <= 0 {
			continue
		}
		e.Haul[l.id] += take
		got = append(got, fmt.Sprintf("%d %s", take, res.Name))
	}
	switch {
	case len(got) > 0:
		return " Loaded " + strings.Join(got, ", ") + "."
	case len(loot) > 0:
		return " The rover is full."
	}
	return ""
}

// ResolveSite acts on the site the rover stands at. Choice -1 leaves it alone.
func ResolveSite(g *Ground, e *catalog.Expedition, choice int, vaultOpen, hallOpen bool) Result {
	if e.Site == nil || e.Vault != nil {
		return refuse("There is nothing to decide here.")
	}
	if choice == -1 {
		e.Site, e.Log = nil, "You leave it alone."
		return checkRover(g, e)
	}
	if *e.Site == "vault" {
		if choice != 0 {
			return refuse("Unknown choice.")
		}
		if vaultOpen {
			return refuse("This vault has already been emptied.")
		}
		if e.Power < catalog.Planets.Vault.EntryPower {
			return refuse("Not enough power to open the outer door.")
		}
		e.Power -= catalog.Planets.Vault.EntryPower
		e.Vault = NewVault(g.Luck("vault"))
		e.Log = "The outer door grinds shut behind the rover."
		return Result{}
	}
	if def := catalog.CrewPlaces[*e.Site]; def.Leads != "" {
		if choice != 0 {
			return refuse("Unknown choice.")
		}
		if def.ID == catalog.WayHall && hallOpen {
			return refuse("This hall has already been emptied.")
		}
		return enterCave(g, e, def.Leads)
	}
	choices := catalog.Sites[*e.Site].Choices
	if more := CrewChoices(*e.Site); isCrew(e) && choice >= len(choices) && choice < len(choices)+len(more) {
		return resolveCrew(g, e, more[choice-len(choices)])
	}
	if choice < 0 || choice >= len(choices) {
		return refuse("Unknown choice.")
	}
	option := choices[choice]
	if e.Power < option.Power {
		return refuse("That takes %d power.", option.Power)
	}
	if isCrew(e) {
		e.Steps++
	}
	rng := prng.NewSeededRng(g.Luck(fmt.Sprintf("site:%d:%d:%d", g.Record.Epoch, e.Hex, choice)))
	out := pickWeighted(rng, option.Outcomes, func(o catalog.SiteOutcome) int { return o.Weight })
	e.Power = min(e.MaxPower, e.Power-option.Power+out.Power)
	e.Hull -= out.Damage
	e.Log = out.Text + load(e, rollLoot(rng, out.Loot, g.Planet))
	g.Record.Used = append(g.Record.Used, e.Hex)
	e.Site = nil
	if isCrew(e) {
		reach(e, catalog.GoalSites, 1)
		if g.atCamp(e) {
			store(e)
		}
	}
	return checkRover(g, e)
}

func PlayVault(g *Ground, e *catalog.Expedition, action string, hex int, vaultOpen, inCore bool) Result {
	if e.Vault == nil {
		return refuse("The rover is not in a vault.")
	}
	if action == "leave" {
		e.Vault, e.Log = nil, "You back out. The vault resets itself."
		return checkRover(g, e)
	}
	if action != "move" && action != "power" && action != "wait" {
		return refuse("Unknown action.")
	}
	r := stepVault(e.Vault, action, hex)
	if r.err != "" {
		return Result{Err: r.err}
	}
	if r.won {
		e.Vault, e.Site = nil, nil
		if vaultOpen {
			e.Log = "Someone reached the core before you. It is empty."
			return checkRover(g, e)
		}
		d := catalog.Planets.Vault
		loot := d.OuterLoot
		if inCore {
			loot = d.CoreLoot
		}
		e.Log = "The core opens." + load(e, rollLoot(prng.NewSeededRng(g.Luck("vault-loot")), slices.Concat(loot, d.Loot), g.Planet))
		if isCrew(e) && g.atCamp(e) {
			store(e)
		}
		res := checkRover(g, e)
		res.VaultOpened = true
		return res
	}
	e.Log = ""
	if r.hits > 0 {
		e.Log = "A guard strikes the rover."
	}
	if e.Hull -= r.hits; e.Hull > 0 && r.closed {
		e.Vault, e.Site = nil, nil
		e.Log = "Out of time. The vault pushes the rover out and locks itself."
	}
	return checkRover(g, e)
}

// Info is what a player knows about a planet. rec is nil if they have never scanned it.
func Info(p *Profile, rec *catalog.PlanetRecord) catalog.PlanetInfo {
	known := 1
	if rec != nil {
		known = min(len(p.Traits), rec.TraitsKnown)
	}
	return catalog.PlanetInfo{
		World: p.World, Gravity: p.Gravity, Temperature: p.Temperature, Water: p.Water, Atmosphere: p.Atmosphere,
		Radiation: p.Radiation, Stability: p.Stability, Habitability: p.Habitability,
		Traits: p.Traits[:known], HiddenTraits: len(p.Traits) - known, Surveyed: rec != nil && knows(rec, 0, knowRough),
	}
}

// View leaves out ground the player has not seen, so a modified client cannot show it.
func View(g *Ground, vaultOpen, hallOpen bool, settlements []catalog.SurfaceSettlement) *catalog.SurfaceView {
	s, rec := g.Surface, g.Record
	tiles := make([]byte, len(rec.Known))
	features := map[int]catalog.SurfaceFeature{}
	for i := range tiles {
		switch {
		case knows(rec, i, knowTerrain):
			tiles[i] = s.Terrain[i]
		case knows(rec, i, knowRough):
			tiles[i] = g.terrain(i).Rough[0]
		default:
			tiles[i] = '?'
		}
		var f catalog.SurfaceFeature
		if d, ok := s.Deposits[i]; ok && knows(rec, i, knowDeposits) {
			f.Deposit = &d
		}
		f.Vent = s.Vents[i] && knows(rec, i, knowTerrain)
		f.Fertile = s.Fertile[i] && knows(rec, i, knowTerrain)
		// Vaults stay where they are, so whoever saw one still knows it when the other sites have moved.
		if site, ok := g.Sites[i]; ok && (knows(rec, i, knowSites) || (i == s.VaultHex || site == catalog.WayHall) && knows(rec, i, explored)) {
			f.Site = "signal"
			if catalog.CrewPlaces[site].Leads != "" {
				f.Site = "way"
			}
			if knows(rec, i, explored) {
				f.Site = site
			}
			f.Used = slices.Contains(rec.Used, i) || (site == "vault" && vaultOpen) || (site == catalog.WayHall && hallOpen)
		}
		if f != (catalog.SurfaceFeature{}) {
			features[i] = f
		}
	}
	// The first scan shows what others have built, and so does landing there, but not before.
	if !knows(rec, 0, knowRough) {
		for i := range settlements {
			if !settlements[i].Mine && !knows(rec, settlements[i].Hex, knowTerrain) {
				settlements[i].Buildings, settlements[i].Roads, settlements[i].Project, settlements[i].Monument, settlements[i].Port = nil, nil, nil, nil, nil
			}
		}
	}
	view := &catalog.SurfaceView{PlanetID: g.Planet.ID, Width: s.Width, Height: s.Height, Known: rec.Known, Tiles: string(tiles),
		Features: features, Passes: rec.Passes, Epoch: rec.Epoch, Settlements: settlements, NoWays: !hasWays(g)}
	if knows(rec, 0, knowRough) {
		view.Regions, view.RegionOf = regionsSeen(s)
	}
	return view
}

func regionsSeen(s *Surface) ([]catalog.SurfaceRegion, string) {
	out := make([]catalog.SurfaceRegion, len(s.Regions))
	for i, r := range s.Regions {
		if r.Def != nil {
			out[i] = catalog.SurfaceRegion{Kind: r.Def.ID, Name: r.Name}
		}
	}
	of := make([]byte, len(s.RegionOf))
	for i, r := range s.RegionOf {
		of[i] = 'a' + r
	}
	return out, string(of)
}

// Changes is what differs between two views of one planet.
func Changes(old, now *catalog.SurfaceView) *catalog.SurfaceChange {
	c := &catalog.SurfaceChange{PlanetID: now.PlanetID, Rev: now.Rev, Hexes: []catalog.SurfaceHex{},
		Passes: now.Passes, Epoch: now.Epoch, Settlements: now.Settlements, Ruins: now.Ruins}
	if len(old.Regions) == 0 {
		c.Regions, c.RegionOf = now.Regions, now.RegionOf
	}
	for i := range len(now.Tiles) {
		was, isNow := old.Features[i], now.Features[i]
		same := was.Vent == isNow.Vent && was.Fertile == isNow.Fertile && was.Site == isNow.Site && was.Used == isNow.Used &&
			(was.Deposit == nil) == (isNow.Deposit == nil)
		if same && old.Known[i] == now.Known[i] && old.Tiles[i] == now.Tiles[i] {
			continue
		}
		h := catalog.SurfaceHex{Hex: i, Known: now.Known[i : i+1], Tile: now.Tiles[i : i+1]}
		if isNow != (catalog.SurfaceFeature{}) {
			h.Feature = &isNow
		}
		c.Hexes = append(c.Hexes, h)
	}
	return c
}

// HashLuck seeds an outcome from the planet alone, as solo does.
func HashLuck(seed uint32, what string) uint32 {
	return prng.HashString(fmt.Sprintf("%d:%s", seed, what))
}
