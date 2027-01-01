package sim

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// town founds a colony on open ground, with a deposit two hexes away, for a pilot with plenty of everything.
func town(t *testing.T) (*World, *PlayerSession, *catalog.OutpostState, *planet.Surface) {
	w, ps := holder(t, 1, 0)
	op := &ps.Outposts[0]
	s := w.surfaceLocked(w.planetLocked(op.PlanetID))
	for hex := range s.Terrain {
		clear := true
		for _, h := range planet.Within(hex, 2, s.Width, s.Height) {
			_, deposit := s.Deposits[h]
			clear = clear && catalog.TerrainByChar[s.Terrain[h]].Buildable && !deposit
		}
		if row := hex / s.Width; clear && row > 3 && row < s.Height-4 {
			op.Hex = &hex
			break
		}
	}
	if op.Hex == nil {
		t.Fatal("no open ground")
	}
	s.Deposits[*op.Hex+2] = catalog.Deposit{ResourceID: ferrite, Size: 2}
	op.SiteGrowth, op.StorageCapacity = 100, 300
	planet.Rebuild(op, s)
	w.settleLocked(op.PlanetID, ps)
	ps.Player.Credits = 1e6
	stock(ps)
	return w, ps, op, s
}

func stock(ps *PlayerSession) {
	ps.Warehouses[catalog.CoreHomeSystemID] = map[catalog.ResourceID]int{"plate": 500, "glass": 500, "circuitry": 100, "hull_frame": 20, "coolant": 100}
}

func orderTown(w *World, kind string, hex int, more string) error {
	if err := w.Dispatch("p", fmt.Appendf(nil, `{"type":%q,"outpostId":"outpost-1","hex":%d%s}`, kind, hex, more)); err != nil {
		return err
	}
	return nil
}

func TestTownRules(t *testing.T) {
	w, ps, op, s := town(t)
	hub := *op.Hex
	place := func(hex int, kind string) error {
		return orderTown(w, "PLACE_BUILDING", hex, fmt.Sprintf(`,"kind":%q`, kind))
	}
	refused := func(err error, says string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Fatalf("got %v, want a refusal with %q", err, says)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	refused(place(hub+3, "habitat"), "outside your borders")
	refused(place(hub+2, "mine"), "must touch")
	refused(place(hub+1, "mine"), "needs a deposit")
	refused(place(hub, "habitat"), "stands there")
	refused(place(hub+1, "hub"), "Invalid")
	must(orderTown(w, "BUILD_ROAD", hub+1, ""))
	must(place(hub+2, "mine"))
	refused(orderTown(w, "REMOVE_BUILDING", hub+1, ""), "must touch")
	must(place(hub-1, "lab"))
	must(place(hub-2, "lab")) // 6 of 6 power
	refused(place(hub+1-s.Width, "habitat"), "Not enough power")
	if op.Works.Mines[ferrite] != 24 || op.Works.Data != 2 || op.Works.Jobs != 120 {
		t.Fatalf("it works out as %+v", op.Works)
	}
	op.Population = 99
	refused(orderTown(w, "ADVANCE_STAGE", 0, ""), "100 people")
	op.Population = 100
	must(orderTown(w, "ADVANCE_STAGE", 0, ""))
	if op.Stage != 1 {
		t.Fatalf("stage %d", op.Stage)
	}
	if seen := w.planetInfoLocked(w.newDefaultSession("q", "q"), w.ensureSystem(op.SystemID))[op.PlanetID].Towns; len(seen) != 1 || seen[0].Hex != hub || seen[0].Stage != 1 {
		t.Errorf("another pilot sees %v from orbit", seen)
	}

	// People at work: 60 for 120 jobs, so everything runs at half speed.
	op.Morale, op.NextEventSec = 50, 1e9
	before := planet.OutputBonus(op, w.planetLocked(op.PlanetID).profile) * planet.Staffed(op) * 24
	op.Storage = map[catalog.ResourceID]int{}
	for range 60 {
		w.stepPilotMacroLocked(ps, 60, 0, 0)
	}
	if got := float64(op.Storage[ferrite]); math.Abs(got-before) > 1.5 || got == 0 {
		t.Errorf("an hour dug %v, want about %v", got, before)
	}
	if op.Storage[catalog.ResourceData] != 1 {
		t.Errorf("an hour made %d Survey Data", op.Storage[catalog.ResourceData])
	}
}

// Building and pulling down again never pays, in credits or in goods.
func TestTownRefundsLoseMoney(t *testing.T) {
	w, ps, op, _ := town(t)
	hub := *op.Hex
	for _, def := range catalog.Town.Buildings {
		if def.ID == catalog.BuildingHub || def.ID == catalog.BuildingMine {
			continue
		}
		stock(ps)
		op.Works.PowerMade = 100
		credits, goods := ps.Player.Credits, ps.Warehouses[catalog.CoreHomeSystemID]["glass"]+ps.Warehouses[catalog.CoreHomeSystemID]["plate"]
		if err := orderTown(w, "PLACE_BUILDING", hub+1, fmt.Sprintf(`,"kind":%q`, def.ID)); err != nil {
			t.Fatalf("%s: %v", def.ID, err)
		}
		_ = orderTown(w, "UPGRADE_BUILDING", hub+1, "")
		if err := orderTown(w, "MOVE_BUILDING", hub+1, fmt.Sprintf(`,"to":%d`, hub-1)); err != nil {
			t.Fatalf("%s: %v", def.ID, err)
		}
		if err := orderTown(w, "REMOVE_BUILDING", hub-1, ""); err != nil {
			t.Fatalf("%s: %v", def.ID, err)
		}
		if ps.Player.Credits >= credits || ps.Warehouses[catalog.CoreHomeSystemID]["glass"]+ps.Warehouses[catalog.CoreHomeSystemID]["plate"] >= goods {
			t.Errorf("%s came back in full", def.ID)
		}
	}
	if len(op.Buildings) != 0 || op.Works.Levels != 0 {
		t.Errorf("left over: %+v", op.Buildings)
	}
}

// What cannot be paid for changes nothing.
func TestTownCosts(t *testing.T) {
	w, ps, op, _ := town(t)
	at := fmt.Sprintf(`,"kind":"habitat"`)
	ps.Player.Credits = 10
	if orderTown(w, "PLACE_BUILDING", *op.Hex+1, at) == nil || len(op.Buildings) != 0 {
		t.Fatal("built without credits")
	}
	ps.Player.Credits, ps.Warehouses[catalog.CoreHomeSystemID] = 1e6, nil
	if orderTown(w, "PLACE_BUILDING", *op.Hex+1, at) == nil || len(op.Buildings) != 0 || ps.Player.Credits != 1e6 {
		t.Fatal("built without goods")
	}
	stock(ps)
	ps.CurrentSystemID = "core-1"
	if orderTown(w, "PLACE_BUILDING", *op.Hex+1, at) == nil {
		t.Fatal("built from another system")
	}
}

// Land between two colonies belongs to the nearer Hub.
func TestTownBorders(t *testing.T) {
	w, _, op, s := town(t)
	if _, err := w.RegisterNewPlayer("q", "Other"); err != nil {
		t.Fatal(err)
	}
	hub := *op.Hex + 3
	w.players["q"].Outposts = []catalog.OutpostState{{ID: "outpost-1", PlanetID: op.PlanetID, SystemID: op.SystemID, Tier: catalog.OutpostTierColony, Hex: &hub}}
	w.settleLocked(op.PlanetID, w.players["q"])
	others := []*catalog.OutpostState{&w.players["q"].Outposts[0]}
	if why := planet.CheckSpot(op, s, others, *op.Hex+2); !strings.Contains(why, "next door") {
		t.Errorf("their side: %q", why)
	}
	if why := planet.CheckSpot(op, s, others, *op.Hex+1); why != "" {
		t.Errorf("our side: %q", why)
	}
	if err := orderTown(w, "BUILD_ROAD", *op.Hex+2, ""); err == nil {
		t.Error("built on their side")
	}
}

func TestHardWorldsNeedResearch(t *testing.T) {
	op := &catalog.OutpostState{Stage: 1, Population: 500}
	if why := planet.CheckStage(op, &planet.Profile{Gravity: 200}, false); !strings.Contains(why, "Extreme Habitats") {
		t.Errorf("without it: %q", why)
	}
	if why := planet.CheckStage(op, &planet.Profile{Gravity: 200}, true); why != "" {
		t.Errorf("with it: %q", why)
	}
	op.Stage = 0
	if why := planet.CheckStage(op, &planet.Profile{Gravity: 200}, false); why != "" {
		t.Errorf("a camp: %q", why)
	}
}

// A camp that is looked after fills a town of 1,500 within days, long before it could be a city.
func TestTownGrowsInDays(t *testing.T) {
	op := &catalog.OutpostState{Tier: catalog.OutpostTierColony, Population: catalog.Rules.Colony.StartPopulation, Morale: 60, SiteGrowth: 100}
	op.Works.Homes = 2000
	op.Supplied = map[catalog.ResourceID]float64{"life_support": 0, "food": 0, "consumer_goods": 0}
	p := &planet.Profile{}
	p.Effects.Growth, p.Effects.Output, p.Effects.Wages = 100, 100, 100
	hours := 0
	for ; op.Population < 1499 && hours < 1000; hours++ {
		planet.StepPeople(op, p, 3600)
		if planet.CheckStage(op, p, true) == "" {
			op.Stage++
		}
	}
	if days := float64(hours) / 24; days < 3 || days > 14 {
		t.Errorf("it took %.1f days", days)
	} else {
		t.Logf("%.1f days", days)
	}
}

func TestParksCountDoubleOnlyBesideHomesOrWater(t *testing.T) {
	hub := 70
	s := &planet.Surface{Width: 16, Height: 10, Terrain: strings.Repeat("p", 160)}
	op := &catalog.OutpostState{Hex: &hub, Stage: 1, Buildings: []catalog.Building{{Hex: 71, Kind: "park", Level: 1}, {Hex: 72, Kind: "park", Level: 1}}}
	if got := planet.TownWorks(op, s).Morale; got != 4 {
		t.Errorf("two parks side by side add %v morale, want 4", got)
	}
	op.Buildings[1].Kind = "habitat"
	if got := planet.TownWorks(op, s).Morale; got != 4+catalog.Town.MoraleBesideGreen {
		t.Errorf("a park beside a habitat adds %v morale", got)
	}
}

// Supplies come from the farms, the colony's store and the owner's warehouse, in that order, and
// make people happier. Going without costs nothing else.
func TestSupplies(t *testing.T) {
	w, ps, op, s := town(t)
	home := ps.Warehouses[catalog.CoreHomeSystemID]
	op.Stage, op.Population, op.Morale, op.NextEventSec, op.Storage = 1, 100, 40, 1e9, map[catalog.ResourceID]int{}
	hours := func(n int) {
		for range n * 60 {
			w.stepPilotMacroLocked(ps, 60, 0, 0)
			op.Population = 100
		}
	}
	rest := planet.RestingMorale(op)
	hours(10)
	if op.Morale != 40 || len(op.Supplied) != 0 || op.Population != 100 {
		t.Fatalf("without supplies: morale %v, supplied %v", op.Morale, op.Supplied)
	}
	op.Storage["food"], home["life_support"], home["food"] = 2, 2, 1
	hours(30) // food for 36 hours, life support for 200
	if op.Storage["food"] != 0 || home["life_support"] != 1 || len(op.Supplied) != 2 || planet.RestingMorale(op) != rest+catalog.Town.NeedsMorale {
		t.Fatalf("store %v, warehouse %v, supplied %v", op.Storage, home, op.Supplied)
	}
	if op.Morale < 65 {
		t.Errorf("morale is %v after 30 good hours", op.Morale)
	}
	hours(10)
	if _, ok := op.Supplied["food"]; ok || planet.RestingMorale(op) != rest+catalog.Town.NeedsMorale/2 {
		t.Errorf("food lasts too long: %v", op.Supplied)
	}

	// A farm with two thirds of its hands beats what 100 people eat. Fertile ground helps.
	s.Fertile = map[int]bool{*op.Hex + 1: true}
	op.Buildings = []catalog.Building{{Hex: *op.Hex + 1, Kind: "farm", Level: 1}}
	planet.Rebuild(op, s)
	op.Storage = map[catalog.ResourceID]int{}
	hours(10)
	defer func() {
		if hours(100); op.Storage["food"] < 74 || op.Storage["food"] > 80 {
			t.Errorf("%d food is stored, want a quarter of 300 m³", op.Storage["food"])
		}
	}()
	grown := op.Works.Food * 10
	if eaten := 10.0 / 12; op.Works.Food < 3 || math.Abs(float64(op.Storage["food"])-(grown-eaten)) > 1 || op.Supplied["food"] < 0 {
		t.Errorf("a farm of %v left %v", op.Works.Food, op.Storage)
	}
}

// Without supplies a colony stops growing, and after 12 hours shrinks to what it can hold without them.
func TestShortages(t *testing.T) {
	w, ps, op, _ := town(t)
	delete(ps.Warehouses, catalog.CoreHomeSystemID)
	off := catalog.DeliveryPlan{}
	op.Delivery, op.NextEventSec, op.Works.Homes, op.Works.Food = &off, 1e9, 2000, 0
	op.Stage, op.Population, op.Morale = 2, 600, 70
	op.Storage = map[catalog.ResourceID]int{"life_support": 1000, "food": 55}
	op.Supplied = map[catalog.ResourceID]float64{"consumer_goods": 0.001}
	told := func(text string) (n int) {
		for _, e := range ps.Events {
			if strings.Contains(e.Message, text) {
				n++
			}
		}
		return n
	}
	hours := func(n int) {
		for range n * 60 {
			w.stepPilotMacroLocked(ps, 60, 0, 0)
		}
	}
	hours(11)
	before := op.Population
	if before < 600 || before > 602 || told("has run out of Consumer Goods") != 1 || told("in less than 10 hours") != 1 {
		t.Fatalf("%v people after 11 hours, told %v", before, ps.Events)
	}
	if view := outpostView(op); view.Short["consumer_goods"] != 10 {
		t.Errorf("shows %v hours without", view.Short)
	}
	hours(11)
	if op.Population > before*0.92 || op.Population < before*0.89 || told("People are leaving") != 1 {
		t.Errorf("%v people of %v after 10 more hours, told %v", op.Population, before, ps.Events)
	}
	hours(300) // food is gone too
	if math.Abs(op.Population-100) > 0.01 || op.Stage != 2 {
		t.Errorf("%v people stay without food, want 100", op.Population)
	}
	op.Storage = map[catalog.ResourceID]int{}
	hours(600)
	if math.Abs(op.Population-50) > 0.01 {
		t.Errorf("%v people stay without anything, want 50", op.Population)
	}
	// Farms that feed nearly everyone lose hardly anyone.
	op.Population, op.Works.Food = 500, 0.97*500/1200
	op.Supplied, op.Short = nil, map[catalog.ResourceID]float64{"food": 12}
	op.Storage = map[catalog.ResourceID]int{"life_support": 1000, "consumer_goods": 1000}
	if hours(10); op.Population < 498 || op.Population >= 500 {
		t.Errorf("%v of 500 people stay with 97%% of their food", op.Population)
	}
	op.Works.Food = 0

	op.Storage = map[catalog.ResourceID]int{"life_support": 1000, "food": 1000}
	op.Supplied = nil
	if hours(100); op.Population != 500 || op.Short["food"] != 0 {
		t.Errorf("%v people without Consumer Goods, want 500. Short of %v", op.Population, op.Short)
	}
}

// Collect leaves what people need soon, and only supplies can be unloaded into a colony.
func TestSupplyAndCollect(t *testing.T) {
	w, ps, op, _ := town(t)
	op.Population, op.Storage = 100, map[catalog.ResourceID]int{ferrite: 10, "food": 20}
	ps.Player.Cargo = map[catalog.ResourceID]int{"life_support": 3, ferrite: 5}
	send := func(raw string) error {
		if err := w.Dispatch("p", []byte(raw)); err != nil {
			return err
		}
		return nil
	}
	if err := send(`{"type":"SUPPLY_COLONY","outpostId":"outpost-1","resourceId":"life_support"}`); err != nil || op.Storage["life_support"] != 3 || ps.Player.Cargo["life_support"] != 0 {
		t.Fatalf("%v, store %v", err, op.Storage)
	}
	for _, raw := range []string{
		`{"type":"SUPPLY_COLONY","outpostId":"outpost-1","resourceId":"ferrite"}`,
		`{"type":"SUPPLY_COLONY","outpostId":"outpost-1","resourceId":"food"}`,
		`{"type":"SUPPLY_COLONY","outpostId":"outpost-1","resourceId":"life_support","units":-1}`,
		`{"type":"SUPPLY_COLONY","outpostId":"none","resourceId":"life_support"}`,
	} {
		if send(raw) == nil {
			t.Errorf("%s was accepted", raw)
		}
	}
	if err := send(`{"type":"COLLECT_OUTPOST","outpostId":"outpost-1"}`); err != nil {
		t.Fatal(err)
	}
	if op.Storage["life_support"] != 1 || op.Storage[ferrite] != 0 || ps.Player.Cargo["food"] != 20 {
		t.Errorf("a camp keeps %v and hands over %v", op.Storage, ps.Player.Cargo)
	}
	// Collecting that moves nothing says why.
	if send(`{"type":"COLLECT_OUTPOST","outpostId":"outpost-1"}`) == nil || op.Storage["life_support"] != 1 {
		t.Errorf("collected from the %v its people keep", op.Storage)
	}
	op.Storage[ferrite] = 5
	ps.Player.Cargo = map[catalog.ResourceID]int{ferrite: 10000}
	if send(`{"type":"COLLECT_OUTPOST","outpostId":"outpost-1"}`) == nil || op.Storage[ferrite] != 5 || op.Storage["life_support"] != 1 {
		t.Errorf("collected into a full hold, which leaves %v", op.Storage)
	}
}

// A finished city fits in its borders, feeds its people and has power and mines for all its places.
func TestCity(t *testing.T) {
	w, ps, op, s := town(t)
	stages := catalog.Town.Stages
	last := len(stages) - 1
	for _, h := range planet.Within(*op.Hex, stages[last].Border, s.Width, s.Height) {
		terrain := []byte(s.Terrain)
		terrain[h] = 'p'
		s.Terrain = string(terrain)
		delete(s.Deposits, h)
		delete(s.Fertile, h)
	}
	op.Stage, op.Population = last-1, stages[last-1].People
	ps.Player.Credits = 1e6
	ps.Warehouses[catalog.CoreHomeSystemID] = map[catalog.ResourceID]int{"heavy_frame": 20, "power_unit": 10}
	op.Supplied = map[catalog.ResourceID]float64{"life_support": 1, "food": 1}
	advance := func() *CmdError {
		return w.Dispatch("p", []byte(`{"type":"ADVANCE_STAGE","outpostId":"outpost-1"}`))
	}
	if err := advance(); err == nil || !strings.Contains(err.Message, "Consumer Goods") {
		t.Fatalf("became a city without Consumer Goods: %v", err)
	}
	op.Supplied["consumer_goods"] = 1
	if err := advance(); err != nil || op.Stage != last || ps.Player.Credits != 1e6-stages[last].Credits || ps.Warehouses[catalog.CoreHomeSystemID]["heavy_frame"] != 0 {
		t.Fatalf("%v, stage %d, %d cr", err, op.Stage, ps.Player.Credits)
	}
	if err := advance(); err == nil {
		t.Error("grew past the last stage")
	}

	hexes := planet.Borders(op, s)
	var kinds []string
	for _, k := range []struct {
		kind string
		n    int
	}{{"generator", 4}, {"habitat", 11}, {"farm", 1}, {"mine", 4}, {"clinic", 2}, {"park", 6}, {"warehouse", 1}, {"lab", 5}, {"turret", 2}} {
		for range k.n {
			kinds = append(kinds, k.kind)
		}
	}
	slices.SortFunc(hexes, func(a, b int) int {
		return cmp.Or(cmp.Compare(planet.Distance(*op.Hex, a, s.Width, true), planet.Distance(*op.Hex, b, s.Width, true)), cmp.Compare(a, b))
	})
	op.Buildings, op.Roads = nil, nil
	for i, kind := range kinds {
		hex := hexes[i+1] // the first is the Hub
		if kind == "mine" {
			s.Deposits[hex] = catalog.Deposit{ResourceID: ferrite, Size: 2}
		}
		op.Buildings = append(op.Buildings, catalog.Building{Hex: hex, Kind: kind, Level: 3})
	}
	if why := planet.TryTown(op, s); why != "" || len(kinds) != stages[last].Places {
		t.Fatalf("%d of %d buildings: %s", len(kinds), stages[last].Places, why)
	}
	planet.Rebuild(op, s)
	op.Population = stages[last].People
	if eats := op.Population / 100 / 12; planet.PopulationCap(op) != op.Population || planet.Staffed(op) != 1 || op.Works.Food < eats {
		t.Errorf("room for %v, %v of jobs filled, %v food for %v", planet.PopulationCap(op), planet.Staffed(op), op.Works.Food, eats)
	}
}
