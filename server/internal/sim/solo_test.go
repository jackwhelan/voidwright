package sim

import (
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func TestSoloCatchesUpOnTimeAway(t *testing.T) {
	st := store.NewLocalStore(nil)
	open := func(away time.Duration) (*World, *PlayerSession) {
		t.Helper()
		w, err := NewWorld(42077, 20, st)
		if err != nil {
			t.Fatal(err)
		}
		w.now = func() time.Time { return time.Now().Add(away) }
		if err := w.EnterSolo("me", "Me"); err != nil {
			t.Fatal(err)
		}
		return w, w.players["me"]
	}
	w, ps := open(0)
	pl := w.ensureSystem(ps.CurrentSystemID).State.Planets[0]
	op := catalog.OutpostState{ID: "op-1", PlanetID: pl.ID, PlanetName: pl.Name, SystemID: ps.CurrentSystemID, Tier: catalog.OutpostTierOutpost,
		PrimaryResource: pl.PrimaryResource, SecondaryResource: pl.SecondaryResource, Richness: 1, ExtractorLevel: 1,
		Storage: map[catalog.ResourceID]int{}, StorageCapacity: 1e9}
	planet.InitOutpost(&op, w.planetLocked(pl.ID).profile)
	ps.Outposts = append(ps.Outposts, op)
	w.markets["core-0"] = map[catalog.ResourceID]float64{catalog.ResourceFerrite: 0.5}
	w.SaveSolo("me")

	mined := func(away time.Duration) int {
		_, ps := open(away)
		return ps.Outposts[0].Storage[pl.PrimaryResource]
	}
	hour, limit, week := mined(time.Hour), mined(8*time.Hour), mined(7*24*time.Hour)
	if hour == 0 || limit < 7*hour {
		t.Errorf("an outpost mined %d in an hour away and %d in 8", hour, limit)
	}
	if week != limit {
		t.Errorf("an outpost mined %d in a week away, want the 8 hour limit of %d", week, limit)
	}
	if w, _ = open(0); w.markets["core-0"][catalog.ResourceFerrite] > 0.9 {
		t.Error("closing the game reset the market")
	}
	if most, _ := w.allowanceLocked(); most != catalog.Rules.Market.AllowanceMax || !w.balance.Fixed {
		t.Error("solo's allowance should stay at the normal amount")
	}
}
