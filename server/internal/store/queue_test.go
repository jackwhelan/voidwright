package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// trickyStore is a real database that can be slow, down or unclear about what it did.
type trickyStore struct {
	store.Store
	attempt func(n int, save func() error) error // n counts from 1
	n       int
}

func (s *trickyStore) Atomically(ctx context.Context, fn func(store.Store) error) error {
	s.n++
	return s.attempt(s.n, func() error { return s.Store.Atomically(ctx, fn) })
}

func pay(t *testing.T, q *store.Queue, id string) {
	t.Helper()
	if err := q.RecordLedgerTx(t.Context(), id, "test", []store.LedgerEntry{
		{Account: "a", Asset: "credits", Debit: 1}, {Account: "b", Asset: "credits", Credit: 1},
	}, 0); err != nil {
		t.Fatal(err)
	}
}

func ledgerCount(t *testing.T, st store.Store) int64 {
	t.Helper()
	n, err := st.LedgerCount(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestQueueKeepsOrderAndWaits(t *testing.T) {
	gate := make(chan struct{})
	st := &trickyStore{Store: storetest.Open(t), attempt: func(_ int, save func() error) error {
		<-gate
		return save()
	}}
	q := store.NewQueue(st)
	ctx, cancel := context.WithCancel(t.Context())
	for i := range 100 {
		_ = q.SaveWorldState(ctx, "k", fmt.Sprint(i)) // returns although the store is stuck
		q.Commit()
	}
	cancel() // the request that caused a write may end before it is done
	if q.WaitAtMost(50*time.Millisecond) == nil {
		t.Fatal("reported everything saved before it was")
	}
	close(gate)
	q.Wait()
	if v, err := st.LoadWorldState(t.Context(), "k"); v != "99" || err != nil {
		t.Fatalf("the last write is %q, %v", v, err)
	}
}

func TestQueueRefusesUnbalancedLedger(t *testing.T) {
	q := store.NewQueue(nil)
	if q.RecordLedgerTx(t.Context(), "tx", "test", []store.LedgerEntry{{Account: "a", Asset: "credits", Debit: 1}}, 0) == nil {
		t.Fatal("accepted a debit without a credit")
	}
}

func TestQueueOutlastsAnOutage(t *testing.T) {
	st := &trickyStore{Store: storetest.Open(t), attempt: func(n int, save func() error) error {
		if n <= 5 { // long enough that the queue also checks whether the database takes anything
			return errors.New("down")
		}
		return save()
	}}
	q := store.NewQueue(st)
	pay(t, q, "tx-1")
	_ = q.SaveWorldState(t.Context(), "k", "1")
	q.Commit()
	_ = q.SaveWorldState(t.Context(), "k", "2")
	q.Commit()
	if err := q.WaitAtMost(20 * time.Second); err != nil {
		t.Fatal(err)
	}
	if v, _ := st.LoadWorldState(t.Context(), "k"); v != "2" || ledgerCount(t, st) != 2 {
		t.Fatalf("saved %q and %d ledger entries", v, ledgerCount(t, st))
	}
}

func TestQueueSavesOnceWhenTheAnswerIsLost(t *testing.T) {
	st := &trickyStore{Store: storetest.Open(t), attempt: func(n int, save func() error) error {
		err := save()
		if n == 1 && err == nil {
			err = errors.New("connection lost")
		}
		return err
	}}
	q := store.NewQueue(st)
	pay(t, q, "tx-1")
	q.Commit()
	if err := q.WaitAtMost(20 * time.Second); err != nil {
		t.Fatal(err)
	}
	if n := ledgerCount(t, st); n != 2 {
		t.Fatalf("%d ledger entries, want 2", n)
	}
}

// The answer is lost on an attempt after which the queue doubts whether the database refuses the group.
func TestQueueSavesOnceWhenALaterAnswerIsLost(t *testing.T) {
	t.Parallel()
	for lost := range 9 {
		st := &trickyStore{Store: storetest.Open(t)}
		groups := 0
		st.attempt = func(_ int, save func() error) error {
			if groups++; groups <= lost {
				return errors.New("down")
			} else if groups == lost+1 {
				_ = save()
				return errors.New("connection lost")
			}
			return save()
		}
		q := store.NewQueue(st)
		pay(t, q, "tx-1")
		pay(t, q, "tx-2")
		q.Commit()
		if err := q.WaitAtMost(20 * time.Second); err != nil {
			t.Fatal(lost, err)
		}
		if n := ledgerCount(t, st); n != 4 {
			t.Fatalf("%d failures first: %d ledger entries, want 4", lost, n)
		}
	}
}

// The database comes back after any number of failed attempts, also between one and the check that follows.
func TestQueueLosesNothingWhenTheDatabaseComesBack(t *testing.T) {
	t.Parallel()
	for failures := range 9 {
		st := &trickyStore{Store: storetest.Open(t), attempt: func(n int, save func() error) error {
			if n <= failures {
				return errors.New("down")
			}
			return save()
		}}
		q := store.NewQueue(st)
		pay(t, q, "tx-1")
		q.Commit()
		if err := q.WaitAtMost(20 * time.Second); err != nil {
			t.Fatal(failures, err)
		}
		if n := ledgerCount(t, st); n != 2 {
			t.Fatalf("%d failures: %d ledger entries, want 2", failures, n)
		}
	}
}

func TestQueueGivesUpOnlyWhatIsRefused(t *testing.T) {
	st := storetest.Open(t)
	q := store.NewQueue(st)
	chat := []string{"m1", "m1", "m2"} // the second has an ID that is taken
	for _, id := range chat {
		_ = q.AppendChat(t.Context(), chatMessage(id))
	}
	_ = q.SaveWorldState(t.Context(), "k", "1")
	q.Commit()
	if q.WaitAtMost(20*time.Second) == nil {
		t.Error("did not report the refused write")
	}
	if s := q.State(); s.Lost != 1 || s.Waiting != 0 {
		t.Errorf("state %+v", s)
	}
	got, _ := st.LoadRecentChat(t.Context(), 10)
	var ids []string
	for _, m := range got {
		ids = append(ids, m.ID)
	}
	slices.Sort(ids)
	if v, _ := st.LoadWorldState(t.Context(), "k"); v != "1" || !slices.Equal(ids, []string{"m1", "m2"}) {
		t.Errorf("saved %v and %q", ids, v)
	}
}

func TestQueueSaysWhenTooMuchWaits(t *testing.T) {
	down := make(chan struct{})
	st := &trickyStore{Store: storetest.Open(t), attempt: func(_ int, save func() error) error {
		select {
		case <-down:
			return save()
		default:
			return errors.New("down")
		}
	}}
	q := store.NewQueue(st)
	for range 5000 {
		_ = q.SaveWorldState(t.Context(), "k", "1")
	}
	q.Commit()
	for start := time.Now(); !q.Stuck(); time.Sleep(time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("never stuck")
		}
	}
	close(down)
	if err := q.WaitAtMost(30 * time.Second); err != nil || q.Stuck() {
		t.Fatal("still stuck", err)
	}
}

func chatMessage(id string) catalog.ChatMessage {
	return catalog.ChatMessage{ID: id, Channel: "global", FromPlayerID: "p", FromCallsign: "P", Text: "hi", TS: 1}
}

// refusing takes everything but market orders, as long as it is told to.
type refusing struct {
	store.Store
	orders *atomic.Bool
}

func (s refusing) Atomically(ctx context.Context, fn func(store.Store) error) error {
	return s.Store.Atomically(ctx, func(tx store.Store) error { return fn(refusing{tx, s.orders}) })
}

func (s refusing) SaveMarketOrder(ctx context.Context, o catalog.MarketOrder, status string) error {
	if s.orders.Load() {
		return errors.New("refused")
	}
	return s.Store.SaveMarketOrder(ctx, o, status)
}

// A trade is saved whole or not at all, and nothing that came after it is saved before it.
func TestQueueHoldsARefusedTrade(t *testing.T) {
	st := refusing{storetest.Open(t), &atomic.Bool{}}
	st.orders.Store(true)
	q := store.NewQueue(st)
	_ = q.AppendChat(t.Context(), chatMessage("m1"))
	pay(t, q, "tx-1")
	_ = q.SaveMarketOrder(t.Context(), catalog.MarketOrder{ID: "o1", SystemID: "core-0", OwnerID: "p", Side: "buy", ResourceID: "ferrite", Price: 1, Quantity: 1, Remaining: 1}, "open")
	_ = q.SaveWorldState(t.Context(), "k", "with the trade")
	q.Commit()
	_ = q.SaveWorldState(t.Context(), "k", "later")
	q.Commit()
	for start := time.Now(); !q.State().Refused; time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > 20*time.Second {
			t.Fatal("never said that a trade is refused")
		}
	}
	got, _ := st.LoadRecentChat(t.Context(), 10)
	k, _ := st.LoadWorldState(t.Context(), "k")
	if n := ledgerCount(t, st); n != 0 || k != "" || len(got) != 1 {
		t.Errorf("saved %d ledger entries, %q and %d messages, want only the message", n, k, len(got))
	}
	if s := q.State(); !s.Failing || s.Lost != 0 || s.Waiting == 0 {
		t.Errorf("state %+v", s)
	}

	st.orders.Store(false) // repaired
	if err := q.WaitAtMost(20 * time.Second); err != nil {
		t.Fatal(err)
	}
	k, _ = st.LoadWorldState(t.Context(), "k")
	orders, _ := st.LoadOpenMarketOrders(t.Context())
	if n := ledgerCount(t, st); n != 2 || k != "later" || len(orders) != 1 || q.State().Refused {
		t.Errorf("after the repair: %d ledger entries, %q, %d orders, %+v", n, k, len(orders), q.State())
	}
}
