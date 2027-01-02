package sim

import (
	"context"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// bookedGoods adds up what the ledger says came to a pilot, or left.
type bookedGoods struct {
	store.Store
	sum map[string]int64
}

func (s *bookedGoods) Atomically(ctx context.Context, fn func(store.Store) error) error {
	return s.Store.Atomically(ctx, func(tx store.Store) error { return fn(&bookedGoods{tx, s.sum}) })
}

func (s *bookedGoods) RecordLedgerTx(ctx context.Context, id, reason string, entries []store.LedgerEntry, at int64) error {
	for _, e := range entries {
		if e.Account == "player:p" {
			s.sum[e.Asset] += e.Credit - e.Debit
		} else if e.Account == careEscrow {
			s.sum["fund"] += e.Credit - e.Debit
		}
	}
	return s.Store.RecordLedgerTx(ctx, id, reason, entries, at)
}

// Ice that became fuel, and what was in a ship that was lost, have left the pilot's account.
func TestGoodsThatAreGoneLeaveTheLedger(t *testing.T) {
	db := &bookedGoods{storetest.New(t)(), map[string]int64{}}
	w, err := NewWorld(42077, 20, db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	w.SetPlayerOnline("p", true)
	ps := w.players["p"]
	ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceDeuterium: 5, "ferrite": 7}
	ps.Player.Fuel = 1
	do(t, w, "p", `{"type":"REFINE_DEUTERIUM","units":2}`)
	for id, star := range w.stars {
		if star.Security != catalog.SecurityCore { // the hold stays full there
			ps.CurrentSystemID = id
			break
		}
	}
	w.destroyPlayerShipLocked(ps, "test")
	w.WaitForSaves()
	if db.sum[string(catalog.ResourceDeuterium)] != -5 || db.sum["ferrite"] != -7 {
		t.Errorf("the ledger says %v, want 5 ice and 7 ferrite gone", db.sum)
	}
}
