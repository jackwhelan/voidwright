package sim

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func TestColoniesRevolt(t *testing.T) {
	w, ps, op, s := town(t)
	st := store.NewLocalStore(nil)
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p", Callsign: "P", CurrentSystemID: "core-0", StateJSON: "{}"}); err != nil {
		t.Fatal(err)
	}
	w.store = store.NewQueue(st)
	planetID, hub := op.PlanetID, *op.Hex
	op.Population, op.Stage, op.Neglect, op.NoParts = 400, 1, 99.9, true
	op.Buildings = []catalog.Building{{Hex: hub + 1, Kind: "habitat", Level: 1}}
	planet.Rebuild(op, s)
	op.Stocked, op.Storage, op.Governor = true, map[catalog.ResourceID]int{ferrite: 50}, &catalog.Governor{Type: "steward", Name: "A"}
	op.Delivery = &catalog.DeliveryPlan{} // no parts
	w.stepCareLocked(ps, 3600*2)
	if len(ps.Outposts) != 0 || len(w.lost) != 1 {
		t.Fatalf("%d colonies left, %d lost", len(ps.Outposts), len(w.lost))
	}
	l := w.lost[0]
	if l.ruin() || l.Former != "p" || l.Colony.Population != 400 || l.Colony.Governor != nil || len(l.Colony.Storage) != 0 {
		t.Fatalf("%+v", l)
	}
	seen := func(w *World) {
		t.Helper()
		found := w.settlementsLocked(planetID)
		if len(found) != 1 || found[0].Name != l.Name || found[0].Owner != "Free Settlers" || found[0].Hex != hub || len(found[0].Buildings) != 1 {
			t.Fatalf("on the ground: %+v", found)
		}
	}
	seen(w)
	if out := w.lostByLocked(ps); len(out) != 1 || out[0].Name != l.Name {
		t.Fatalf("the former owner sees %+v", out)
	}
	if countColonies(ps) != 0 {
		t.Error("it still counts")
	}
	// It buys supplies, as colonies run by NPCs do.
	ps.Player.Cargo["life_support"] = 1
	do(t, w, "p", `{"type":"SELL_TO_COLONY","planetId":"`+planetID+`","resourceId":"life_support"}`)

	// It is there again after a restart, and nothing says who had it once they are deleted.
	w.WaitForSaves()
	w2, err := NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	w2.store = store.NewQueue(st)
	if err := w2.loadLostLocked(t.Context()); err != nil {
		t.Fatal(err)
	}
	w2.placeLostLocked()
	seen(w2)
	if err := w.DeletePlayer(t.Context(), "p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	w.WaitForSaves()
	if js, _ := st.LoadWorldState(t.Context(), lostStateKey); strings.Contains(js, `"former"`) || js == "" {
		t.Error(js)
	}
	seen(w)
}

func TestColoniesCollapse(t *testing.T) {
	w, ps, op, _ := town(t)
	now := time.Now()
	w.now = func() time.Time { return now }
	planetID, hub := op.PlanetID, *op.Hex
	op.Population, op.Neglect, op.NoParts, op.Stocked, op.Delivery = 90, 99.9, true, true, &catalog.DeliveryPlan{}
	op.Roads = []int{hub + 1}
	w.stepCareLocked(ps, 3600*2)
	if len(w.lost) != 1 || !w.lost[0].ruin() || len(w.settlementsLocked(planetID)) != 0 {
		t.Fatalf("lost %+v", w.lost)
	}
	mine := w.ruinsOnLocked(ps, planetID)
	if len(mine) != 1 || !mine[0].Mine || mine[0].Claim != 30 || len(mine[0].Roads) != 1 {
		t.Fatalf("%+v", mine)
	}

	// For 30 days only its former owner may settle there again, for half the price.
	other := w.players["p"]
	if _, err := w.RegisterNewPlayer("q", "Other"); err != nil {
		t.Fatal(err)
	}
	other = w.players["q"]
	settle := func(ps *PlayerSession) (int64, *CmdError) {
		ps.UnlockedResearch = append(ps.UnlockedResearch, catalog.ResearchColonyHabitats)
		ps.Player.Credits = 1e6
		pl := w.ensureSystem(catalog.CoreHomeSystemID).State.Planets[0]
		ps.Outposts = []catalog.OutpostState{{ID: "outpost-9", PlanetID: pl.ID, PlanetName: pl.Name, SystemID: catalog.CoreHomeSystemID, Tier: catalog.OutpostTierOutpost,
			Storage: map[catalog.ResourceID]int{}, BuildPercent: 100, SiteGrowth: 100}}
		planet.Reveal(w.groundLocked(ps, planetID, true))
		err := w.foundSettlementLocked(ps, "outpost-9", hub)
		return 1e6 - ps.Player.Credits, err
	}
	if _, err := settle(other); err == nil {
		t.Fatal("someone else took the ruins at once")
	}
	paid, err := settle(ps)
	if err != nil || len(w.lost) != 0 {
		t.Fatal(err, w.lost)
	}
	ps.Outposts[0].Tier = catalog.OutpostTierOutpost
	if full := w.foundingCostLocked(ps, &ps.Outposts[0]); paid != int64(math.Round(float64(full)/2)) {
		t.Errorf("paid %d of %d", paid, full)
	}

	// Later anyone may, at the full price, and in the end only an outline is left.
	w.unsettleLocked(ps)
	ps.Outposts = nil
	l := &lostColony{Colony: catalog.OutpostState{PlanetID: planetID, Hex: &hub, Roads: []int{hub + 1}}, Former: "p", AtMs: now.UnixMilli()}
	w.lost = []*lostColony{l}
	now = now.Add(31 * 24 * time.Hour)
	if out := w.ruinsOnLocked(ps, planetID); out[0].Claim != 0 || out[0].Days != 31 || len(w.lostByLocked(ps)) != 0 {
		t.Fatalf("%+v", out)
	}
	if _, err := settle(other); err != nil {
		t.Fatal(err)
	}
	w.lost = []*lostColony{l}
	now = now.Add(60 * 24 * time.Hour)
	if out := w.ruinsOnLocked(ps, planetID); len(out[0].Roads) != 0 {
		t.Fatalf("%+v", out)
	}
}

// One that was at 0 already has to wait for its owner too.
func TestNothingIsLostSoonAfterLeaving(t *testing.T) {
	w, ps, op, _ := town(t)
	op.Stocked, op.Neglect, op.Storage, op.Delivery = true, 100, nil, &catalog.DeliveryPlan{}
	ps.LossWaitSec = 3600
	ps.Online, ps.OfflineSec = false, 0
	for range 14*24 - 1 {
		ps.OfflineSec += 3600
		w.stepCareLocked(ps, 3600)
	}
	if len(ps.Outposts) != 1 {
		t.Fatal("lost within two weeks")
	}
	ps.OfflineSec += 3600
	if w.stepCareLocked(ps, 3600); len(ps.Outposts) != 0 {
		t.Error("not lost after two weeks")
	}
}

// Going away and back neither gets rid of an event nor makes room for another Tycoon.
func TestGoingAwayChangesNothing(t *testing.T) {
	w, ps, op, _ := town(t)
	ps.UnlockedResearch = append(ps.UnlockedResearch, "colony_specialisation")
	op.Governor, op.Event, op.OwnHand, op.NextEventSec = nil, &catalog.ColonyEvent{ID: "storm", SecLeft: 500}, true, 77
	do(t, w, "p", `{"type":"GO_AWAY"}`)
	do(t, w, "p", `{"type":"COME_BACK"}`)
	if op.Governor != nil || op.Event == nil || op.Event.SecLeft != 500 || !op.OwnHand || op.NextEventSec != 77 {
		t.Errorf("%+v", op)
	}
	first := *op
	for i := range 3 {
		o := first
		o.ID, o.Event, o.Governor = fmt.Sprint("outpost-", i+5), nil, &catalog.Governor{Type: "tycoon", Name: "A"}
		ps.Outposts = append(ps.Outposts, o)
	}
	ps.Player.Credits = 1e6
	do(t, w, "p", `{"type":"GO_AWAY"}`)
	refuse(t, w, "p", `{"type":"APPOINT_GOVERNOR","outpostId":"outpost-1","governor":"tycoon"}`)
}

// Two weeks away never cost a colony, whatever its state, and coming back leaves time to save it.
func TestTwoWeeksAwayAreSafe(t *testing.T) {
	for _, neglect := range []float64{0, 60, 99.5} {
		w, ps, op, _ := town(t)
		op.Stocked, op.Neglect, op.Governor = true, neglect, &catalog.Governor{Type: "tycoon", Name: "A", Since: 40}
		ps.Online, ps.OfflineSec = false, 0
		for range 14*24 - 1 {
			ps.OfflineSec += 3600
			w.stepCareLocked(ps, 3600)
		}
		if len(ps.Outposts) != 1 {
			t.Fatalf("lost one with neglect %.1f in two weeks", neglect)
		}
		w.SetPlayerOnline("p", true)
		if c := planet.Condition(op); c < 10 {
			t.Errorf("finds it at %.1f", c)
		}
		for range 47 { // two days more, even under a Tycoon
			w.stepCareLocked(ps, 3600)
		}
		if len(ps.Outposts) != 1 {
			t.Error("lost it right after coming back")
		}
	}
}

func TestEmpiresFallApartSlowly(t *testing.T) {
	w, ps, _, _ := town(t)
	first := ps.Outposts[0]
	ps.Outposts = nil
	for i, people := range []float64{3000, 700, 1500} {
		o := first
		o.ID, o.Population, o.Stocked, o.Neglect, o.NoParts, o.Delivery, o.Storage = "outpost-"+string(rune('1'+i)), people, true, 100, true, &catalog.DeliveryPlan{}, nil
		ps.Outposts = append(ps.Outposts, o)
	}
	var lost []float64
	for hour := 0; hour < 24*10; hour++ {
		n := len(w.lost)
		if w.stepCareLocked(ps, 3600); len(w.lost) > n {
			lost = append(lost, w.lost[n].Colony.Population, float64(hour/24))
		}
	}
	if len(lost) != 6 || lost[0] != 700 || lost[2] != 1500 || lost[4] != 3000 || lost[3]-lost[1] < 2 || lost[5]-lost[3] < 2 {
		t.Errorf("lost people and days: %v", lost)
	}
}

func TestLettingGoAndGoingAway(t *testing.T) {
	w, ps, op, s := town(t)
	hub := *op.Hex
	op.Governor = &catalog.Governor{Type: "tycoon", Name: "A", Trust: 10, Since: 1}
	op.Population = 600
	op.Buildings = []catalog.Building{{Hex: hub + 1, Kind: "habitat", Level: 2}}
	planet.Rebuild(op, s)
	refuse(t, w, "p", `{"type":"COME_BACK"}`)
	ps.UnlockedResearch = nil
	refuse(t, w, "p", `{"type":"GO_AWAY"}`)
	ps.UnlockedResearch = append(ps.UnlockedResearch, "colony_specialisation")
	do(t, w, "p", `{"type":"GO_AWAY"}`)
	if op.Governor.Type != "caretaker" || op.Margin != -25 || op.StandIn == nil {
		t.Fatalf("%+v", op.Governor)
	}
	refuse(t, w, "p", `{"type":"GO_AWAY"}`)
	w.stepGovernorsLocked(ps, 20*testDay)
	do(t, w, "p", `{"type":"COME_BACK"}`)
	if g := op.Governor; g.Type != "tycoon" || g.Trust != 10 || g.Since != 1 || op.StandIn != nil || op.Margin != 20 {
		t.Fatalf("%+v, margin %d", g, op.Margin)
	}

	clear(ps.Warehouses)
	do(t, w, "p", `{"type":"LET_GO","outpostId":"outpost-1"}`)
	if len(ps.Outposts) != 0 || w.lost[0].ruin() || w.lost[0].Former != "" || len(w.lostByLocked(ps)) != 0 {
		t.Fatalf("%+v", w.lost[0])
	}
	if got := ps.Warehouses[catalog.CoreHomeSystemID]; got["plate"] != 9 || got["glass"] != 6 { // half of 6 and 4, for one level and then twice that
		t.Errorf("got back %v", got)
	}
}

// Where there is no market to collect them at, the goods go to a pilot who is there.
func TestLetGoWithoutMarket(t *testing.T) {
	for _, here := range []bool{true, false} {
		w, ps, op, _ := town(t)
		op.SystemID, op.Storage = frontierSys, map[catalog.ResourceID]int{"food": 1000}
		if here {
			ps.CurrentSystemID = frontierSys
		}
		ps.Player.Cargo = map[catalog.ResourceID]int{}
		room := w.cargoFitLocked(ps, "food")
		do(t, w, "p", `{"type":"LET_GO","outpostId":"outpost-1"}`)
		want := 0
		if here {
			want = room
		}
		if aboard, left := ps.Player.Cargo["food"], ps.Warehouses[frontierSys]["food"]; aboard != want || left != 1000-want {
			t.Errorf("here %v: %d aboard, %d stored, want %d aboard", here, aboard, left, want)
		}
		last := ps.Events[0].Message
		if told := strings.Contains(last, fmt.Sprintf("%d units more", 1000-room)); told != here {
			t.Errorf("here %v: %s", here, last)
		}
	}
}

// Nobody can build in the way of someone whose ruins are kept for them.
func TestRuinsKeepTheirSurroundings(t *testing.T) {
	w, ps, op, _ := town(t)
	op.Population = 50
	planetID, hub := op.PlanetID, *op.Hex
	w.releaseColonyLocked(ps, 0, "p")
	width := w.planetLocked(planetID).profile.Width
	if near := w.ruinsNearLocked(planetID, hub+1, width); len(near) != 1 {
		t.Error("a colony may stand right beside them")
	}
	if far := w.ruinsNearLocked(planetID, hub+catalog.Planets.Settlement.MinDistance, width); len(far) != 0 {
		t.Error("they keep too much ground")
	}
}
