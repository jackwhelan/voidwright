package sim

import (
	"fmt"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func TestBookShowsTheBestOffersAndAllOfYourOwn(t *testing.T) {
	w, all, _ := oldWorld(t, 2)
	me, other := all[0], all[1]
	sys := me.CurrentSystemID
	w.orders = nil
	for i := range 30 {
		w.orders = append(w.orders,
			catalog.MarketOrder{ID: fmt.Sprint("sell", i), SystemID: sys, OwnerID: other.ID, Side: "sell", ResourceID: ferrite, Price: int64(100 + i), Quantity: 1, Remaining: 1},
			catalog.MarketOrder{ID: fmt.Sprint("buy", i), SystemID: sys, OwnerID: other.ID, Side: "buy", ResourceID: ferrite, Price: int64(10 + i), Quantity: 1, Remaining: 1})
	}
	w.orders = append(w.orders, catalog.MarketOrder{ID: "mine", SystemID: sys, OwnerID: me.ID, Side: "sell", ResourceID: ferrite, Price: 999, Quantity: 1, Remaining: 1})
	clear(w.books)
	seen := func(ps *PlayerSession) map[string]bool {
		snap, err := w.BuildSnapshot(ps.ID)
		if err != nil {
			t.Fatal(err)
		}
		ids := map[string]bool{}
		for _, o := range snap.Multiplayer.MarketOrders {
			ids[o.ID] = true
		}
		return ids
	}
	got := seen(me)
	if len(got) != 2*bookDepth+1 || !got["mine"] || !got["sell0"] || got["sell20"] || !got["buy29"] || got["buy9"] {
		t.Errorf("sees %v", got)
	}
	w.mu.Lock()
	w.closeOrderLocked(t.Context(), 0) // sell0, so the next one moves up
	w.mu.Unlock()
	if got := seen(me); got["sell0"] || !got["sell20"] {
		t.Errorf("after the best one went, sees %v", got)
	}
}
