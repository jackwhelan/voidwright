package sim

import (
	"fmt"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func holder(t *testing.T, colonies, outposts int) (*World, *PlayerSession) {
	w, err := NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	ps.Online = true
	planets := w.ensureSystem(catalog.CoreHomeSystemID).State.Planets
	for i := range colonies + outposts {
		pl := planets[0]
		op := catalog.OutpostState{ID: fmt.Sprintf("outpost-%d", i+1), PlanetID: pl.ID, PlanetName: pl.Name, SystemID: catalog.CoreHomeSystemID, Tier: catalog.OutpostTierOutpost,
			PrimaryResource: pl.PrimaryResource, SecondaryResource: pl.SecondaryResource, Richness: 1, ExtractorLevel: 1, StorageCapacity: 1e6, Storage: map[catalog.ResourceID]int{},
			BuildPercent: 100, SiteGrowth: 100, Morale: 70, NextEventSec: 1e9}
		if i < colonies {
			op.Tier, op.Population = catalog.OutpostTierColony, 100
			op.Works.Mines = map[catalog.ResourceID]float64{pl.PrimaryResource: 24}
		}
		ps.Outposts = append(ps.Outposts, op)
	}
	return w, ps
}

func TestAdministration(t *testing.T) {
	for _, c := range []struct {
		colonies, outposts int
		admin, fee, next   float64
	}{{0, 2, 0, 0, 0}, {2, 3, 0, 60, 30}, {3, 0, 30, 0, 60}, {8, 5, 30 + 60 + 90 + 120 + 150 + 180, 180, 180}, {10, 0, 630 + 360, 0, 180}} {
		w, ps := holder(t, c.colonies, c.outposts)
		if got := w.holdingCostsLocked(ps); got.Administration != c.admin || got.Outposts != c.fee || got.NextColony != c.next {
			t.Errorf("%d colonies and %d outposts cost %+v", c.colonies, c.outposts, got)
		}
	}
	w, ps := holder(t, 3, 0)
	w.balance.Percent = 50
	ps.UnlockedResearch = []catalog.ResearchID{"deep_refining"}
	if got := w.holdingCostsLocked(ps).Administration; got != 30*0.5*0.85 {
		t.Errorf("with research and a tight exchange it costs %v", got)
	}
	star := w.stars[catalog.CoreHomeSystemID]
	star.DistanceLY = 1000
	w.stars[catalog.CoreHomeSystemID] = star
	if got := w.holdingCostsLocked(ps).Administration; got != 30*0.85 {
		t.Errorf("1,000 LY out it costs %v", got)
	}
}

// The place in line goes by when a colony was founded, not by when its outpost was built.
func TestColoniesKeepTheirPlace(t *testing.T) {
	w, ps := holder(t, 3, 1)
	for i, founded := range []int{0, 0, 2, 1} { // the first two are from before it was noted
		ps.Outposts[i].Founded = founded
	}
	if place := colonyPlace(ps, 3); place != 3 {
		t.Errorf("a new colony would have place %d", place)
	}
	ps.Outposts[3].Tier = catalog.OutpostTierColony
	for i, want := range []int{0, 1, 3, 2} {
		if got := colonyPlace(ps, i); got != want {
			t.Errorf("colony %d has place %d, want %d", i, got, want)
		}
	}
	if n := nextFounding(ps); n != 3 {
		t.Errorf("the next is number %d", n)
	}
	if got := w.holdingCostsLocked(ps).Administration; got != 90 {
		t.Errorf("four colonies cost %v", got)
	}
}

// Those that cost nothing work on, and what is unpaid is no debt.
func TestUnpaidHoldingsStop(t *testing.T) {
	w, ps := holder(t, 3, 3)
	ps.Player.Credits = 0
	for i := range ps.Outposts {
		ps.Outposts[i].TaxPoolCredits = -1e6 // no income
	}
	dug := func() (out []int) {
		for i := range ps.Outposts {
			out = append(out, ps.Outposts[i].Storage[ps.Outposts[i].PrimaryResource])
			ps.Outposts[i].Storage = map[catalog.ResourceID]int{}
		}
		return out
	}
	hour := func() {
		for range 60 {
			w.stepPilotMacroLocked(ps, 60, 0, 0)
		}
	}
	hour()
	dug()
	hour()
	for i, n := range dug() {
		if stopped := i == 2 || i == 5; (n == 0) != stopped {
			t.Errorf("holding %d dug %d", i+1, n)
		}
	}
	if !ps.HoldingsUnpaid || ps.Player.Credits != 0 {
		t.Fatalf("unpaid %v with %d cr", ps.HoldingsUnpaid, ps.Player.Credits)
	}
	ps.Player.Credits = 90
	hour()
	if ps.HoldingsUnpaid || ps.Player.Credits != 0 && ps.Player.Credits != 15 {
		t.Errorf("after an hour that can be paid: unpaid %v, %d cr left", ps.HoldingsUnpaid, ps.Player.Credits)
	}
	if n := dug(); n[2] == 0 || n[5] == 0 {
		t.Errorf("nothing resumed: %v", n)
	}
}

func TestLaterColoniesDigHalf(t *testing.T) {
	w, ps := holder(t, 7, 0)
	ps.Player.Credits = 1e6
	for range 60 {
		w.stepPilotMacroLocked(ps, 60, 0, 0)
	}
	first, last := ps.Outposts[5], ps.Outposts[6]
	if a, b := first.Storage[first.PrimaryResource], last.Storage[last.PrimaryResource]; a < 2*b-2 || a > 2*b+2 || b == 0 {
		t.Errorf("the sixth dug %d and the seventh %d", a, b)
	}
}

func TestRoomForNewPilots(t *testing.T) {
	w, ps := holder(t, 0, 1)
	var vela, void, far string
	for _, s := range w.starList {
		switch {
		case s.Security == catalog.SecurityFrontier:
			vela = s.ID
		case s.Security == catalog.SecurityDeepVoid && s.DistanceLY < 60:
			void = s.ID
		case s.DistanceLY > 60 && s.DistanceLY < 100:
			far = s.ID
		}
	}
	free := func(where string) bool { return w.roomForColonyLocked(ps, where) == "" }
	found := func(where string) {
		ps.Outposts = append(ps.Outposts, catalog.OutpostState{ID: "outpost-9", SystemID: where, Tier: catalog.OutpostTierColony})
	}
	if !free(vela) || !free(catalog.CoreHomeSystemID) {
		t.Error("there is no room for a first colony")
	}
	found(vela)
	if free(catalog.CoreHomeSystemID) || !free(void) || !free(far) {
		t.Error("a second colony must go outside the Core and Frontier")
	}
	found(void)
	if free(void) || !free(far) {
		t.Error("a third colony must go further out")
	}
	for range 50 {
		found(far)
	}
	if !free(far) {
		t.Error("there is a limit far from Cradle")
	}
}
