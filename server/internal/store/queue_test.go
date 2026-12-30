package store_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/store"
)

// stuckStore holds every write until gate closes.
type stuckStore struct {
	store.Store
	gate   chan struct{}
	writes []string
}

func (s *stuckStore) SaveWorldState(ctx context.Context, key, _ string) error {
	<-s.gate
	if ctx.Err() != nil {
		key = "cancelled"
	}
	s.writes = append(s.writes, key)
	return nil
}

func TestQueueKeepsOrderAndWaits(t *testing.T) {
	st := &stuckStore{gate: make(chan struct{})}
	q := store.NewQueue(st)
	ctx, cancel := context.WithCancel(t.Context())
	var want []string
	for i := range 100 {
		want = append(want, fmt.Sprint(i))
		_ = q.SaveWorldState(ctx, want[i], "") // returns although the store is stuck
	}
	cancel() // the request that caused a write may end before it is done
	waited := make(chan struct{})
	go func() { q.Wait(); close(waited) }()
	select {
	case <-waited:
		t.Fatal("Wait returned before the writes were done")
	case <-time.After(50 * time.Millisecond):
	}
	close(st.gate)
	<-waited
	if !slices.Equal(st.writes, want) {
		t.Fatalf("wrote %v", st.writes)
	}
}

func TestQueueRefusesUnbalancedLedger(t *testing.T) {
	q := store.NewQueue(&stuckStore{})
	if q.RecordLedgerTx(t.Context(), "tx", "test", []store.LedgerEntry{{Account: "a", Asset: "credits", Debit: 1}}, 0) == nil {
		t.Fatal("accepted a debit without a credit")
	}
}
