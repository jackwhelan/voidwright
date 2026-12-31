package store

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// maxQueued bounds the memory a stuck database can cost. Past it, writers wait.
const maxQueued = 4096

// Queue makes the writes of a running world return at once. The world makes them while
// it holds its lock, so waiting for the disk there would stop the game for everyone.
// One goroutine does them in the order they were made. Failures are logged, at most every
// ten seconds, because a database that is down fails many times a second.
// Reads and the other writes go straight to the store: call Wait first to see queued ones.
type Queue struct {
	Store
	mu      sync.Mutex
	changed sync.Cond // a write finished
	pending []queuedWrite
	added   int64
	done    int64
	running bool
	failed  map[string]bool         // players whose save failed
	unsaved map[string][]PlayerPart // parts from failed saves, which that player's next save takes along
	errAt   time.Time               // when run last logged a failure
}

type queuedWrite struct {
	what string
	do   func() error
}

func NewQueue(st Store) *Queue {
	q := &Queue{Store: st, failed: make(map[string]bool), unsaved: make(map[string][]PlayerPart)}
	q.changed.L = &q.mu
	return q
}

// Wait returns once every write made before the call has been done.
func (q *Queue) Wait() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for target := q.added; q.done < target; {
		q.changed.Wait()
	}
}

// TakeFailedPlayers returns the players whose save has failed since the last call, to be saved again.
func (q *Queue) TakeFailedPlayers() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	ids := make([]string, 0, len(q.failed))
	for id := range q.failed {
		ids = append(ids, id)
	}
	clear(q.failed)
	return ids
}

func (q *Queue) add(what string, do func() error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.pending) >= maxQueued {
		q.changed.Wait()
	}
	q.pending = append(q.pending, queuedWrite{what, do})
	q.added++
	if !q.running {
		q.running = true
		go q.run()
	}
}

// run does the pending writes, and ends when there are none left.
func (q *Queue) run() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.pending) > 0 {
		next := q.pending[0]
		q.pending[0] = queuedWrite{}
		q.pending = q.pending[1:]
		q.mu.Unlock()
		err := next.do()
		q.mu.Lock()
		if err != nil && time.Since(q.errAt) > 10*time.Second {
			q.errAt = time.Now()
			slog.Error("could not save to the database", "what", next.what, "err", err)
		}
		q.done++
		q.changed.Broadcast()
	}
	q.running = false
}

// The arguments must not change after these calls. The structs hold shared maps and
// slices, but the stores read only their plain fields and take the rest as JSON.

func (q *Queue) SavePlayerState(ctx context.Context, id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64, parts ...PlayerPart) error {
	ctx = context.WithoutCancel(ctx)
	q.add("player", func() error {
		q.mu.Lock()
		all := newestParts(q.unsaved[id], parts)
		q.mu.Unlock()
		err := q.Store.SavePlayerState(ctx, id, currentSystemID, stateJSON, inTransitJSON, updatedAtMs, all...)
		q.mu.Lock()
		defer q.mu.Unlock()
		delete(q.unsaved, id)
		if err != nil {
			q.failed[id], q.unsaved[id] = true, all
		}
		return err
	})
	return nil
}

// newestParts joins two lists. Where both have a part, the later list's counts.
func newestParts(before, after []PlayerPart) []PlayerPart {
	out := slices.DeleteFunc(slices.Clone(before), func(old PlayerPart) bool {
		return slices.ContainsFunc(after, func(p PlayerPart) bool { return p.Kind == old.Kind && p.ID == old.ID })
	})
	return append(out, after...)
}

// RecordLedgerTx still refuses an unbalanced batch at once.
func (q *Queue) RecordLedgerTx(ctx context.Context, txID, reason string, entries []LedgerEntry, createdAtMs int64) error {
	if err := ValidateLedgerBatch(entries); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	q.add("ledger", func() error { return q.Store.RecordLedgerTx(ctx, txID, reason, entries, createdAtMs) })
	return nil
}

func (q *Queue) SaveSystemDelta(ctx context.Context, systemID, deltaJSON string, updatedAtMs int64) error {
	ctx = context.WithoutCancel(ctx)
	q.add("system", func() error { return q.Store.SaveSystemDelta(ctx, systemID, deltaJSON, updatedAtMs) })
	return nil
}

// RecordDiscovery always reports a new discovery: the world knows the earlier ones.
func (q *Queue) RecordDiscovery(ctx context.Context, d catalog.SystemDiscovery) (bool, error) {
	ctx = context.WithoutCancel(ctx)
	q.add("discovery", func() error {
		_, err := q.Store.RecordDiscovery(ctx, d)
		return err
	})
	return true, nil
}

func (q *Queue) SaveWorldState(ctx context.Context, key, valueJSON string) error {
	ctx = context.WithoutCancel(ctx)
	q.add("world state", func() error { return q.Store.SaveWorldState(ctx, key, valueJSON) })
	return nil
}

func (q *Queue) SaveSharedStructure(ctx context.Context, s catalog.SharedModularStructure, stateJSON string) error {
	ctx = context.WithoutCancel(ctx)
	q.add("structure", func() error { return q.Store.SaveSharedStructure(ctx, s, stateJSON) })
	return nil
}

func (q *Queue) DeleteSharedStructure(ctx context.Context, id string) error {
	ctx = context.WithoutCancel(ctx)
	q.add("structure removal", func() error { return q.Store.DeleteSharedStructure(ctx, id) })
	return nil
}

func (q *Queue) SaveMarketOrder(ctx context.Context, o catalog.MarketOrder, status string) error {
	ctx = context.WithoutCancel(ctx)
	q.add("market order", func() error { return q.Store.SaveMarketOrder(ctx, o, status) })
	return nil
}

func (q *Queue) SaveTradeDay(ctx context.Context, r TradeDayRow) error {
	ctx = context.WithoutCancel(ctx)
	q.add("trade day", func() error { return q.Store.SaveTradeDay(ctx, r) })
	return nil
}

func (q *Queue) SaveContract(ctx context.Context, c catalog.ContractItem) error {
	ctx = context.WithoutCancel(ctx)
	q.add("contract", func() error { return q.Store.SaveContract(ctx, c) })
	return nil
}

func (q *Queue) SaveBPC(ctx context.Context, ownerID string, b catalog.BlueprintCopy, gridJSON string, createdAtMs int64) error {
	ctx = context.WithoutCancel(ctx)
	q.add("blueprint", func() error { return q.Store.SaveBPC(ctx, ownerID, b, gridJSON, createdAtMs) })
	return nil
}

func (q *Queue) AppendChat(ctx context.Context, m catalog.ChatMessage) error {
	ctx = context.WithoutCancel(ctx)
	q.add("chat", func() error { return q.Store.AppendChat(ctx, m) })
	return nil
}
