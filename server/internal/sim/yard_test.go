package sim

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// yardWorld has p1 docked at their own station with a Dry Dock, and p2 in the same system.
func yardWorld(t *testing.T) (reload func() *World, w *World, at catalog.SharedModularStructure) {
	t.Helper()
	open := storetest.New(t)
	st := open()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p1", "p2"} {
		js, _ := w.RegisterNewPlayer(id, "Pilot "+id)
		if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: "Pilot " + id, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
			t.Fatal(err)
		}
		w.players[id].CurrentSystemID = "core-1"
		w.players[id].Player.DockedStationID = nil
	}
	w.ensureSystem("core-1")
	at = catalog.SharedModularStructure{OwnerID: "p1", OwnerCallsign: "Pilot p1", AccessMode: catalog.AccessPublic}
	at.ID, at.Name, at.SystemID, at.X, at.Y = "yard-1", "The Yard", "core-1", 500, 500
	at.Grid = map[string]catalog.GridTileType{"5,5": catalog.TileCore, "5,6": catalog.TileDryDock}
	at.HasMarket = true
	w.sharedStructures = append(w.sharedStructures, at)
	p := &w.players["p1"].Player
	p.DockedStationID, p.X, p.Y = &at.ID, at.X, at.Y
	reload = func() *World {
		w.WaitForSaves()
		w.saveAll()
		w.WaitForSaves()
		next, err := NewWorld(42077, 20, open())
		if err != nil {
			t.Fatal(err)
		}
		next.sharedStructures = append(next.sharedStructures[:0], at)
		w = next
		return next
	}
	return reload, w, at
}

func TestACruiserIsBuiltInStages(t *testing.T) {
	reload, w, _ := yardWorld(t)
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"rampart"}`) // no research
	ps := w.players["p1"]
	ps.UnlockedResearch = append(ps.UnlockedResearch, "cruiser_keels")
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"kestrel"}`)
	do(t, w, "p1", `{"type":"LAY_KEEL","chassis":"rampart"}`)
	refuse(t, w, "p1", `{"type":"LAY_KEEL","chassis":"caravan"}`) // the dock is busy
	refuse(t, w, "p1", `{"type":"GIVE_PARTS","siteId":1}`)        // nothing to give

	// Nothing happens until the first quarter of the keel is there.
	w.stepSitesLocked(ps, 1e6)
	if s := ps.Player.Sites[0]; s.Stage != 0 || s.SecLeft != 32400 {
		t.Fatalf("built without parts: %+v", s)
	}
	ps.Player.Cargo = map[catalog.ResourceID]int{"keel_section": 3}
	do(t, w, "p1", `{"type":"GIVE_PARTS","siteId":1}`)
	w.stepSitesLocked(ps, 1e6)
	if s := ps.Player.Sites[0]; s.Stage != 1 || s.SecLeft != 45360 || ps.Player.Cargo["keel_section"] != 0 {
		t.Fatalf("after the keel: %+v, hold %v", s, ps.Player.Cargo)
	}

	// Friends may help once the owner says so, and two giving the last parts give no more than it needs.
	friend := w.players["p2"]
	give := `{"type":"GIVE_PARTS","ownerId":"p1","siteId":1}`
	friend.Player.Cargo = map[catalog.ResourceID]int{"keel_section": 12, "main_reactor": 2}
	refuse(t, w, "p2", give)
	do(t, w, "p1", `{"type":"OPEN_SITE","siteId":1,"open":true}`)
	do(t, w, "p2", give)
	ps.Warehouses["core-1"] = map[catalog.ResourceID]int{"keel_section": 5, "main_reactor": 2, "alloy": 200}
	do(t, w, "p1", `{"type":"GIVE_PARTS","siteId":1}`)
	refuse(t, w, "p2", give)
	if left := friend.Player.Cargo["keel_section"]; left != 3 {
		t.Errorf("the friend keeps %d keel sections, want 3", left)
	}
	if left := ps.Warehouses["core-1"]; left["keel_section"] != 5 || left["main_reactor"] != 1 || left["alloy"] != 40 {
		t.Errorf("the owner keeps %v", left)
	}
	vessel := func() catalog.Vessel {
		w.vessels = nil
		list := w.vesselsLocked("core-1")
		if len(list) != 1 {
			t.Fatalf("others see %+v", list)
		}
		return list[0]
	}
	if v := vessel(); v.SiteID != 1 || v.Stage != 1 || !v.Open || len(v.Missing) != 0 || v.StationID != "yard-1" {
		t.Errorf("others see %+v", v)
	}

	// A restart in the middle changes nothing.
	w.stepSitesLocked(ps, 45360+100)
	was := ps.Player.Sites[0]
	w = reload()
	ps = w.players["p1"]
	if s := ps.Player.Sites[0]; s.Stage != 2 || was.SecLeft-s.SecLeft > 1 || !maps.Equal(s.Given, was.Given) || len(s.Helpers) != 1 {
		t.Fatalf("after a restart %+v, was %+v", s, was)
	}
	w.stepSitesLocked(ps, 129600)
	p := &ps.Player
	ship := p.ShipOf("rampart")
	if len(p.Sites) != 0 || ship == nil || ship.Place == nil || ship.Place.StationID != "yard-1" || ship.Helpers[0].Name != "Pilot p2" {
		t.Fatalf("not launched: sites %+v, ship %+v", p.Sites, ship)
	}
	if v := vessel(); v.ShipID != ship.ID || v.SiteID != 0 {
		t.Errorf("others see %+v", v)
	}

	// It needs its crew before anyone flies it.
	p.DockedStationID = &ship.Place.StationID
	board, crew := fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, ship.ID), fmt.Sprintf(`{"type":"CREW_SHIP","shipId":%d}`, ship.ID)
	refuse(t, w, "p1", board)
	refuse(t, w, "p1", fmt.Sprintf(`{"type":"CREW_SHIP","shipId":%d,"colony":true}`, ship.ID))
	p.Credits = 1999
	refuse(t, w, "p1", crew)
	p.Credits = 2000
	do(t, w, "p1", crew)
	do(t, w, "p1", board)
	if p.Credits != 0 || p.HullID != "rampart" {
		t.Errorf("flying a %s with %d cr left", p.HullID, p.Credits)
	}
	if _, deeds, _ := w.ExportPilot("p2"); !slices.Contains(deeds, Deed{What: "helped build a Rampart", Units: p.Flown().Helpers[0].Units}) {
		t.Errorf("the helper's data has %+v", deeds)
	}
	w.renameYardHelperLocked("p2", "", store.FormerPilot)
	if h := p.Flown().Helpers[0]; h.ID != "" || strings.Contains(h.Name, "p2") {
		t.Errorf("a deleted helper stays as %+v", h)
	}
}

func TestATakenDownSiteLosesAQuarterOfItsParts(t *testing.T) {
	_, w, _ := yardWorld(t)
	ps := w.players["p1"]
	ps.UnlockedResearch = append(ps.UnlockedResearch, "cruiser_keels")
	do(t, w, "p1", `{"type":"LAY_KEEL","chassis":"caravan"}`)
	ps.Player.Cargo = map[catalog.ResourceID]int{"keel_section": 14, "main_reactor": 2, "circuitry": 40}
	do(t, w, "p1", `{"type":"GIVE_PARTS","siteId":1}`)
	w.sharedStructures = nil // it goes on without the station
	w.stepSitesLocked(ps, 129600*0.99)
	if s := ps.Player.Sites[0]; s.Stage != 4 {
		t.Fatalf("%+v", s)
	}
	do(t, w, "p1", `{"type":"SCRAP_SITE","siteId":1}`)
	if got := ps.Warehouses["core-1"]; got["keel_section"] != 10 || got["main_reactor"] != 1 || got["circuitry"] != 30 || len(ps.Player.Sites) != 0 {
		t.Errorf("back came %v", got)
	}
}

func TestABeatenCruiserIsRepaired(t *testing.T) {
	reload, w, _ := yardWorld(t)
	ps := w.players["p1"]
	p := &ps.Player
	if err := w.UseTestTool("p1", ToolCaravan); err != nil {
		t.Fatal(err)
	}
	away := ""
	for id, s := range w.stars {
		if s.Security != catalog.SecurityCore && (away == "" || id < away) {
			away = id
		}
	}
	p.DockedStationID, ps.CurrentSystemID, p.X, p.Y = nil, away, 700, 300
	ship := p.ShipID
	fitted := len(p.Flown().Fitted())
	p.Cargo, p.Credits, p.InsuranceTier = map[catalog.ResourceID]int{"ferrite": 50}, 10_000, catalog.InsuranceDeepFrontier
	w.destroyPlayerShipLocked(ps, "test")
	s := p.ShipByID(ship)
	if s == nil || !s.Crippled || s.Place.SystemID != away || len(s.Fitted()) != fitted || p.Credits != 10_000 {
		t.Fatalf("beaten: %+v, %d cr", s, p.Credits)
	}
	// The small ship from its hangar gets away on the spot.
	if p.HullID != catalog.HullVesper || ps.CurrentSystemID != away || p.DockedStationID != nil || len(s.Carries) != 0 || p.Hull <= 0 {
		t.Fatalf("in a %s in %s", p.HullID, ps.CurrentSystemID)
	}
	wrecks := w.ensureSystem(away).State.Wrecks
	if n := len(wrecks); n == 0 || wrecks[n-1].Cargo["ferrite"] != 50 {
		t.Error("its cargo is not in a wreck")
	}
	w = reload()
	ps = w.players["p1"]
	p = &ps.Player
	board, repair := fmt.Sprintf(`{"type":"BOARD_SHIP","shipId":%d}`, ship), fmt.Sprintf(`{"type":"REPAIR_SHIP","shipId":%d}`, ship)
	refuse(t, w, "p1", board)
	refuse(t, w, "p1", repair) // without parts
	p.Credits = 10_000_000
	tow := fmt.Sprintf(`{"type":"TOW_SHIP","shipId":%d}`, ship)
	do(t, w, "p1", tow)
	refuse(t, w, "p1", tow)
	if at := p.ShipByID(ship).Place; at.StationID != "yard-1" || p.Credits >= 10_000_000 {
		t.Fatalf("towed to %+v", at)
	}
	goods := repairGoods("caravan")
	value := int64(0)
	for id, n := range goods {
		value += int64(n) * catalog.Resources[id].BasePrice
	}
	if share := float64(value) / float64(catalog.GearValue("caravan")); share < 0.1 || share > 0.2 {
		t.Errorf("a repair takes %.0f%% of the parts", share*100)
	}
	ps.CurrentSystemID, p.Cargo = "core-1", maps.Clone(goods)
	refuse(t, w, "p1", repair) // not docked where it lies
	yard := "yard-1"
	p.DockedStationID = &yard
	do(t, w, "p1", repair)
	do(t, w, "p1", board)
	if stats := w.computeStats(ps); p.HullID != "caravan" || p.Hull != stats.MaxHull*repairedHull || len(p.Cargo) != 0 {
		t.Errorf("a %s with %.0f hull and %v", p.HullID, p.Hull, p.Cargo)
	}
	refuse(t, w, "p1", `{"type":"BUY_INSURANCE","tierId":"near_gulf"}`)
}

func TestSoloBuildsOnceForTimeAway(t *testing.T) {
	w, err := NewWorld(42077, 20, store.NewLocalStore(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.EnterSolo("me", "Me"); err != nil {
		t.Fatal(err)
	}
	p := &w.players["me"].Player
	need := map[catalog.ResourceID]int{}
	for id, n := range catalog.Hulls["caravan"].Yard.Goods {
		need[id] = n
	}
	p.Sites = []catalog.Site{{ID: 1, Chassis: "caravan", SystemID: "core-0", SecLeft: 30000, Given: need}}
	w.ResumeSolo("me", 3600)
	if got := p.Sites[0].SecLeft; got != 30000-3600 {
		t.Errorf("%.0f s left after an hour away, want 26400", got)
	}
	if err := w.UseTestTool("me", ToolShift); err != nil {
		t.Fatal(err)
	}
	if s := p.Sites[0]; s.Stage != 1 {
		t.Errorf("after 8 hours more: %+v", s)
	}
}
