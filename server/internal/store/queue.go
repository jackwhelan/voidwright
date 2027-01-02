package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

const (
	// maxQueued is how many writes may wait for a failing database before the world should pause.
	maxQueued = 4096
	// writeTime is how long one attempt may take, so that a dead connection is noticed.
	writeTime = time.Minute
	// lastBatchKey names the world state that says which group was saved last. It is part of the
	// group, so after an unclear failure it tells whether the group was saved after all.
	lastBatchKey = "lastBatch"
	probeKey     = "saveTest" // written to see whether the database takes anything
)

// Queue makes the writes of a running world return at once. The world makes them while
// it holds its lock, so waiting for the disk there would stop the game for everyone.
//
// Writes collect until Commit, which the world calls as it lets go of its lock. They are then saved
// together or not at all, so a crash can never keep one half of a trade. One goroutine saves the
// groups in the order they were made. While the database is down it keeps trying, and nothing is lost.
//
// A write that the database refuses, while it takes others, is logged and given up, unless it came with a
// trade. Then the queue holds that group and all later ones until the database takes it whole, as Jack chose:
// saving the rest would leave somebody without what they paid for.
//
// Reads and the other writes go straight to the store: call Commit and Wait first to see queued ones.
type Queue struct {
	Store
	mu      sync.Mutex
	changed sync.Cond      // a group finished
	open    []*queuedWrite // made since the last Commit
	pending [][]*queuedWrite
	waiting int   // writes committed but not saved yet
	added   int64 // groups
	done    int64
	lost    int64 // writes that were given up
	running bool
	refused bool                    // the database takes other writes, but not the trade that is next
	failing bool                    // the last attempt failed
	failed  map[string]bool         // players whose save was given up
	unsaved map[string][]PlayerPart // parts from those saves, which that player's next save takes along
	started int64
	errAt   time.Time // when a failure was last logged
}

type queuedWrite struct {
	what       string
	trade      bool // moves credits or goods, so what was written with it belongs to it
	alone      bool // belongs to nothing else
	do         func(context.Context, Store) error
	player     string // whose save this is, if it is one
	parts      []PlayerPart
	doneLocked func(error) // hears once whether it was saved
}

func NewQueue(st Store) *Queue {
	q := &Queue{Store: st, failed: make(map[string]bool), unsaved: make(map[string][]PlayerPart), started: time.Now().UnixNano()}
	q.changed.L = &q.mu
	return q
}

func (q *Queue) addWrite(w *queuedWrite) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.open = append(q.open, w)
}

func (q *Queue) add(what string, do func(context.Context, Store) error) error {
	q.addWrite(&queuedWrite{what: what, do: do})
	return nil
}

func (q *Queue) addTrade(what string, do func(context.Context, Store) error) error {
	q.addWrite(&queuedWrite{what: what, do: do, trade: true})
	return nil
}

func (q *Queue) addAlone(what string, do func(context.Context, Store) error) error {
	q.addWrite(&queuedWrite{what: what, do: do, alone: true})
	return nil
}

// Commit has everything written since the last call saved as one.
func (q *Queue) Commit() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.open) == 0 {
		return
	}
	q.pending = append(q.pending, q.open)
	q.waiting += len(q.open)
	q.open = nil
	q.added++
	if !q.running {
		q.running = true
		go q.run()
	}
}

// Wait returns once everything committed before the call has been dealt with.
func (q *Queue) Wait() { _ = q.wait(0) }

// WaitAtMost is Wait with a limit. It returns an error unless everything was saved.
func (q *Queue) WaitAtMost(limit time.Duration) error { return q.wait(limit) }

func (q *Queue) wait(limit time.Duration) error {
	late := false
	if limit > 0 {
		timer := time.AfterFunc(limit, func() {
			q.mu.Lock()
			defer q.mu.Unlock()
			late = true
			q.changed.Broadcast()
		})
		defer timer.Stop()
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	lost := q.lost
	for target := q.added; q.done < target; {
		if late {
			return fmt.Errorf("the database has not taken %d changes in %v", q.waiting, limit)
		}
		q.changed.Wait()
	}
	if n := q.lost - lost; n > 0 {
		return fmt.Errorf("the database refused %d changes", n)
	}
	return nil
}

// Stuck reports whether the database is failing and so much waits for it that the world should pause.
func (q *Queue) Stuck() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.failing && q.waiting >= maxQueued
}

// QueueState is for watching a server.
type QueueState struct {
	Waiting int   // changes not saved yet
	Failing bool  // the last attempt to save failed
	Refused bool  // because of a trade that the database does not take, although it works
	Lost    int64 // changes the database refused, since the start
}

func (q *Queue) State() QueueState {
	q.mu.Lock()
	defer q.mu.Unlock()
	return QueueState{Waiting: q.waiting, Failing: q.failing, Refused: q.refused, Lost: q.lost}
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

// run saves the pending groups, and ends when there are none left.
func (q *Queue) run() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.pending) > 0 {
		group := q.pending[0]
		q.pending[0] = nil
		q.pending = q.pending[1:]
		id := fmt.Sprintf("%d-%d", q.started, q.done)
		q.mu.Unlock()
		q.write(id, group)
		q.mu.Lock()
		q.waiting -= len(group)
		q.done++
		q.changed.Broadcast()
	}
	q.running = false
}

// write saves a group, however long that takes. If the database refuses it but takes other writes,
// it saves what it can one by one, but never a part of a trade.
func (q *Queue) write(id string, group []*queuedWrite) {
	q.mu.Lock()
	for _, w := range group {
		if w.player != "" {
			w.parts = newestParts(q.unsaved[w.player], w.parts)
			delete(q.unsaved, w.player)
		}
	}
	q.mu.Unlock()
	pause, refused := 50*time.Millisecond, 0
	for try := 1; ; try++ {
		err := q.attempt(id, group, try > 1)
		q.mu.Lock()
		q.failing = err != nil
		q.refused = q.refused && err != nil
		if err != nil && time.Since(q.errAt) > 10*time.Second {
			q.errAt = time.Now()
			slog.Error("could not save to the database", "what", group[0].what, "try", try, "waiting", q.waiting, "err", err)
		}
		q.mu.Unlock()
		if err == nil {
			q.finish(group, nil)
			return
		}
		// The database may have come back just now, so being refused counts only while it works.
		if try >= 3 && q.takesWrites() {
			refused++
			pause = 50 * time.Millisecond
		} else {
			refused = 0
		}
		if refused >= 3 {
			if saved, lastErr := q.saved(id); saved {
				q.finish(group, nil)
				return
			} else if lastErr != nil {
				refused = 0
				continue
			}
			if len(group) == 1 {
				slog.Error("gave up saving a change", "what", group[0].what, "err", err)
				q.finish(group, err)
				return
			}
			if slices.ContainsFunc(group, func(w *queuedWrite) bool { return w.trade }) {
				var trade []*queuedWrite
				for i, w := range group {
					if w.alone {
						q.write(fmt.Sprintf("%s-%d", id, i), []*queuedWrite{w})
					} else {
						trade = append(trade, w)
					}
				}
				if len(trade) < len(group) { // it may have been one of the others
					q.write(id, trade)
					return
				}
				q.mu.Lock()
				if !q.refused {
					q.refused = true
					slog.Error("the database refuses part of a trade, so nothing more is saved until it takes it", "err", err)
				}
				q.mu.Unlock()
				pause = 5 * time.Second
			} else {
				for i, w := range group {
					q.write(fmt.Sprintf("%s-%d", id, i), []*queuedWrite{w})
				}
				return
			}
		}
		time.Sleep(pause)
		pause = min(2*pause, 5*time.Second)
	}
}

func (q *Queue) attempt(id string, group []*queuedWrite, again bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), writeTime)
	defer cancel()
	if again {
		if saved, err := q.saved(id); saved || err != nil {
			return err
		}
	}
	return q.Store.Atomically(ctx, func(st Store) error {
		for _, w := range group {
			if err := w.do(ctx, st); err != nil {
				return fmt.Errorf("%s: %w", w.what, err)
			}
		}
		return st.SaveWorldState(ctx, lastBatchKey, id)
	})
}

// saved reports whether a group was saved although only an error came back.
func (q *Queue) saved(id string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTime)
	defer cancel()
	last, err := q.Store.LoadWorldState(ctx, lastBatchKey)
	return err == nil && last == id, err
}

// takesWrites tells a database that is down from one that refuses what it was given.
func (q *Queue) takesWrites() bool {
	ctx, cancel := context.WithTimeout(context.Background(), writeTime)
	defer cancel()
	return q.Store.Atomically(ctx, func(st Store) error { return st.SaveWorldState(ctx, probeKey, "") }) == nil
}

func (q *Queue) finish(group []*queuedWrite, err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, w := range group {
		if err != nil {
			q.lost++
			if w.player != "" {
				q.failed[w.player], q.unsaved[w.player] = true, w.parts
			}
		}
		if w.doneLocked != nil {
			w.doneLocked(err)
		}
	}
}

// The arguments must not change after these calls. The structs hold shared maps and
// slices, but the stores read only their plain fields and take the rest as JSON.

func (q *Queue) SavePlayerState(_ context.Context, id, currentSystemID, stateJSON, inTransitJSON string, updatedAtMs int64, parts ...PlayerPart) error {
	w := &queuedWrite{what: "player", player: id, parts: parts}
	w.do = func(ctx context.Context, st Store) error {
		return st.SavePlayerState(ctx, id, currentSystemID, stateJSON, inTransitJSON, updatedAtMs, w.parts...)
	}
	q.addWrite(w)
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
func (q *Queue) RecordLedgerTx(_ context.Context, txID, reason string, entries []LedgerEntry, createdAtMs int64) error {
	if err := ValidateLedgerBatch(entries); err != nil {
		return err
	}
	return q.addTrade("ledger", func(ctx context.Context, st Store) error {
		return st.RecordLedgerTx(ctx, txID, reason, entries, createdAtMs)
	})
}

func (q *Queue) SaveSystemDelta(_ context.Context, systemID, deltaJSON string, updatedAtMs int64) error {
	return q.add("system", func(ctx context.Context, st Store) error {
		return st.SaveSystemDelta(ctx, systemID, deltaJSON, updatedAtMs)
	})
}

// RecordDiscovery always reports a new discovery: the world knows the earlier ones.
func (q *Queue) RecordDiscovery(_ context.Context, d catalog.SystemDiscovery) (bool, error) {
	return true, q.addAlone("discovery", func(ctx context.Context, st Store) error {
		_, err := st.RecordDiscovery(ctx, d)
		return err
	})
}

func (q *Queue) SaveWorldState(_ context.Context, key, valueJSON string) error {
	return q.add("world state", func(ctx context.Context, st Store) error { return st.SaveWorldState(ctx, key, valueJSON) })
}

func (q *Queue) SaveSharedStructure(_ context.Context, s catalog.SharedModularStructure, stateJSON string) error {
	return q.addTrade("structure", func(ctx context.Context, st Store) error { return st.SaveSharedStructure(ctx, s, stateJSON) })
}

func (q *Queue) DeleteSharedStructure(_ context.Context, id string) error {
	return q.addTrade("structure removal", func(ctx context.Context, st Store) error { return st.DeleteSharedStructure(ctx, id) })
}

func (q *Queue) SaveMarketOrder(_ context.Context, o catalog.MarketOrder, status string) error {
	return q.addTrade("market order", func(ctx context.Context, st Store) error { return st.SaveMarketOrder(ctx, o, status) })
}

func (q *Queue) SaveTradeDay(_ context.Context, r TradeDayRow) error {
	return q.addTrade("trade day", func(ctx context.Context, st Store) error { return st.SaveTradeDay(ctx, r) })
}

func (q *Queue) SaveContract(_ context.Context, c catalog.ContractItem) error {
	return q.addTrade("contract", func(ctx context.Context, st Store) error { return st.SaveContract(ctx, c) })
}

func (q *Queue) SaveBPC(_ context.Context, ownerID string, b catalog.BlueprintCopy, gridJSON string, createdAtMs int64) error {
	return q.addTrade("blueprint", func(ctx context.Context, st Store) error { return st.SaveBPC(ctx, ownerID, b, gridJSON, createdAtMs) })
}

func (q *Queue) AppendChat(_ context.Context, m catalog.ChatMessage) error {
	return q.addAlone("chat", func(ctx context.Context, st Store) error { return st.AppendChat(ctx, m) })
}

// Atomically would skip the queue, so writes that go through one use Commit instead.
func (q *Queue) Atomically(context.Context, func(Store) error) error {
	return errors.New("store: a queue groups its writes with Commit")
}
