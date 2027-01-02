package sim

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// crashStore is a database whose server dies after some number of writes.
type crashStore struct {
	store.Store
	left *atomic.Int64
	gone *atomic.Bool // nobody needs it any more
}

// abandon ends a queue that would go on trying to save for as long as the tests run. Nothing it still
// holds is written.
func (s crashStore) abandon(q *store.Queue) {
	s.gone.Store(true)
	q.Wait()
}

var errCrashed = errors.New("crashed")

func (s crashStore) write() error {
	if s.left.Add(-1) < 0 {
		return errCrashed
	}
	return nil
}

func (s crashStore) Atomically(ctx context.Context, fn func(store.Store) error) error {
	if s.gone.Load() {
		return nil
	}
	if s.left.Load() < 0 {
		return errCrashed
	}
	return s.Store.Atomically(ctx, func(tx store.Store) error { return fn(crashStore{tx, s.left, s.gone}) })
}

func (s crashStore) LoadWorldState(ctx context.Context, key string) (string, error) {
	if s.gone.Load() {
		return "", nil
	}
	if s.left.Load() < 0 {
		return "", errCrashed
	}
	return s.Store.LoadWorldState(ctx, key)
}

func (s crashStore) SavePlayerState(ctx context.Context, id, sys, js, transit string, at int64, parts ...store.PlayerPart) error {
	return errors.Join(s.write(), s.Store.SavePlayerState(ctx, id, sys, js, transit, at, parts...))
}

func (s crashStore) RecordLedgerTx(ctx context.Context, id, reason string, entries []store.LedgerEntry, at int64) error {
	return errors.Join(s.write(), s.Store.RecordLedgerTx(ctx, id, reason, entries, at))
}

func (s crashStore) SaveMarketOrder(ctx context.Context, o catalog.MarketOrder, status string) error {
	return errors.Join(s.write(), s.Store.SaveMarketOrder(ctx, o, status))
}

func (s crashStore) SaveContract(ctx context.Context, c catalog.ContractItem) error {
	return errors.Join(s.write(), s.Store.SaveContract(ctx, c))
}

// wealth is every credit, those paid to the game included, and every unit of ferrite.
func wealth(t *testing.T, w *World, st store.Store) (credits int64, goods int) {
	t.Helper()
	for _, ps := range w.players {
		credits += ps.Player.Credits
		goods += ps.Player.Cargo[ferrite]
		for _, stock := range ps.Warehouses {
			goods += stock[ferrite]
		}
	}
	for _, o := range w.orders {
		if o.Side == "buy" {
			credits += o.Price * int64(o.Remaining)
		} else {
			goods += o.Remaining
		}
	}
	credits += w.contractEscrowLocked()
	flows, err := st.CreditFlows(t.Context(), 0, 1<<62)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range flows {
		credits += f.Destroyed - f.Created
	}
	return credits, goods
}

// Wherever a crash cuts off the saving, a restart finds each trade and contract done fully or not at all.
func TestCrashNeverSplitsATrade(t *testing.T) {
	for writes := int64(0); ; writes++ {
		open := storetest.New(t)
		db := open()
		w, err := NewWorld(42077, 20, db)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"issuer", "worker", "owner"} {
			js, _ := w.RegisterNewPlayer(id, id)
			if err := db.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
				t.Fatal(err)
			}
			w.players[id].Player.Credits = 1000
			setCargo(w, id, 50)
			dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
		}
		w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{
			ModularStructure: catalog.ModularStructure{ID: "st-1", SystemID: catalog.CoreHomeSystemID, HasMarket: true, MarketTaxPercent: 10},
			OwnerID:          "owner", OwnerCallsign: "owner", AccessMode: catalog.AccessPublic,
		})
		dockAt(w, "worker", catalog.CoreHomeSystemID, "st-1")
		if err := w.FlushAll(); err != nil {
			t.Fatal(err)
		}
		wantCredits, wantGoods := wealth(t, w, db)

		left := &atomic.Int64{}
		left.Store(writes)
		crashing := crashStore{db, left, &atomic.Bool{}}
		w.store = store.NewQueue(crashing)
		do(t, w, "issuer", order("sell", 20, 10, ""))
		do(t, w, "issuer", order("sell", 21, 10, ""))
		do(t, w, "worker", order("buy", 21, 15, "")) // fills one and part of the other, and pays tax to the owner
		do(t, w, "issuer", orderCmd("CANCEL_MARKET_ORDER", w, ""))
		do(t, w, "worker", order("buy", 5, 20, ""))
		do(t, w, "worker", orderCmd("CANCEL_MARKET_ORDER", w, ""))
		cmd := post(t, w, `"kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":10,"collateralCredits":100`)
		do(t, w, "worker", cmd("CANCEL_CONTRACT"))
		do(t, w, "worker", cmd("ACCEPT_CONTRACT"))
		do(t, w, "worker", cmd("COMPLETE_CONTRACT"))
		cmd = post(t, w, `"kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":10,"collateralCredits":100`)
		do(t, w, "issuer", cmd("CANCEL_CONTRACT"))
		for w.store.State().Waiting > 0 && !w.store.State().Failing {
			w.store.WaitAtMost(time.Millisecond)
		}
		finished := left.Load() >= 0
		crashing.abandon(w.store)
		_ = db.Close()

		db = open()
		w2, err := NewWorld(42077, 20, db)
		if err != nil {
			t.Fatal(err)
		}
		if c, g := wealth(t, w2, db); c != wantCredits || g != wantGoods {
			t.Errorf("a crash after %d writes left %d cr and %d ferrite, want %d and %d", writes, c, g, wantCredits, wantGoods)
		}
		_ = db.Close()
		if finished {
			if live, _ := json.Marshal(w2.players["worker"].Player.Credits); string(live) == "1000" {
				t.Error("nothing was saved")
			}
			return
		}
	}
}

// Without FlushAll, only what was saved as it happened survives.
func TestCrashNeverDoublesSalvageOrAIShipCargo(t *testing.T) {
	open := storetest.New(t)
	db := open()
	w, err := NewWorld(42077, 20, db)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := w.RegisterNewPlayer("p", "Pilot")
	if err := db.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p", Callsign: "Pilot", CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	ps := w.players["p"]
	w.SetPlayerOnline("p", true)
	ps.Player.DockedStationID, ps.Player.Cargo = nil, map[catalog.ResourceID]int{}
	inst := w.ensureSystem(ps.CurrentSystemID)
	inst.State.Wrecks = append(inst.State.Wrecks, catalog.WreckEntity{ID: "wr", X: ps.Player.X, Y: ps.Player.Y, Cargo: map[catalog.ResourceID]int{ferrite: 5}})
	if err := w.FlushAll(); err != nil {
		t.Fatal(err)
	}
	ps.Player.Order = catalog.ShipOrder{Type: "SALVAGE", TargetID: "wr"}
	w.flushAccum = 0
	w.Step(0.05)

	w.sharedStructures = append(w.sharedStructures, catalog.SharedModularStructure{
		ModularStructure: catalog.ModularStructure{ID: "st-1", SystemID: ps.CurrentSystemID, StorageCapacity: 1000}, OwnerID: "p",
	})
	w.mu.Lock()
	w.depositToPlayerDepotsLocked(ps, ps.CurrentSystemID, ferrite, 3)
	ps.Player.Cargo[ferrite] -= 3 // standing in for the ship's cargo, which the caller takes from
	w.mu.Unlock()
	w.Step(0.05)
	w.WaitForSaves()
	_ = db.Close()

	db = open()
	defer db.Close()
	w2, err := NewWorld(42077, 20, db)
	if err != nil {
		t.Fatal(err)
	}
	if got := w2.players["p"].Player.Cargo[ferrite]; got != 2 {
		t.Errorf("%d ferrite in the hold, want 2", got)
	}
	for _, wr := range w2.ensureSystem("core-0").State.Wrecks {
		if wr.ID == "wr" {
			t.Error("the wreck came back")
		}
	}
	if len(w2.sharedStructures) == 0 || w2.sharedStructures[len(w2.sharedStructures)-1].Storage[ferrite] != 3 {
		t.Error("the station's goods are missing")
	}
}

func TestNewWorldIsMarkedBeforeAnyoneJoins(t *testing.T) {
	st := storetest.New(t)()
	dead := noQueueStore{st, &atomic.Bool{}}
	w, err := NewWorld(42077, 20, dead)
	if err != nil {
		t.Fatal(err)
	}
	dead.gone.Store(true) // or the queue would go on trying
	w.store.Wait()
	if v, err := st.LoadWorldState(t.Context(), "mapVersion"); err != nil || v == "" {
		t.Fatalf("map version %q, %v", v, err)
	}
}

// noQueueStore never saves what is queued.
type noQueueStore struct {
	store.Store
	gone *atomic.Bool
}

func (s noQueueStore) Atomically(context.Context, func(store.Store) error) error {
	if s.gone.Load() {
		return nil
	}
	return errCrashed
}

// Ore that is in a saved hold is not in the belt any more, however soon the server dies.
func TestCrashNeverGivesMinedOreBack(t *testing.T) {
	for name, ahead := range map[string]time.Duration{"at once": time.Hour, "a day later": -24 * time.Hour} {
		open := storetest.New(t)
		db := open()
		w, err := NewWorld(42077, 20, db)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(ahead) // from which the world that opens again looks back, or doesn't
		w.now = func() time.Time { return at }
		for _, id := range []string{"a", "b"} {
			js, _ := w.RegisterNewPlayer(id, id)
			if err := db.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
				t.Fatal(err)
			}
			w.SetPlayerOnline(id, true)
			w.players[id].Player.Cargo = map[catalog.ResourceID]int{}
		}
		if err := w.FlushAll(); err != nil {
			t.Fatal(err)
		}
		inst := w.ensureSystem("core-0")
		part, all := inst.State.Asteroids[0], inst.State.Asteroids[1]
		w.mu.Lock()
		w.mineAsteroidLocked(w.players["a"], inst, 0, 3)
		w.mineAsteroidLocked(w.players["b"], inst, 0, 2)
		w.mineAsteroidLocked(w.players["b"], inst, 1, all.Amount)
		w.mu.Unlock()
		for _, id := range []string{"a", "b"} {
			w.SetPlayerOnline(id, false) // saves the pilot
		}
		w.WaitForSaves()
		_ = db.Close()

		db = open()
		w2, err := NewWorld(42077, 20, db)
		if err != nil {
			t.Fatal(err)
		}
		held := 0
		for _, ps := range w2.players {
			for _, n := range ps.Player.Cargo {
				held += n
			}
		}
		if held != 5+all.Amount {
			t.Fatalf("%d units in the holds, want %d", held, 5+all.Amount)
		}
		left := map[string]int{}
		for _, a := range w2.ensureSystem("core-0").State.Asteroids {
			left[a.ID] = a.Amount
		}
		want := map[string]int{part.ID: part.Amount - 5, all.ID: 0}
		if ahead < 0 {
			want = map[string]int{part.ID: part.MaxAmount, all.ID: all.MaxAmount}
		}
		for id, n := range want {
			if left[id] != n {
				t.Errorf("%s: %s has %d left, want %d", name, id, left[id], n)
			}
		}
		_ = db.Close()
	}
}

// refusingStore takes everything but orders and contracts, until nobody needs it any more.
type refusingStore struct {
	store.Store
	gone *atomic.Bool
}

func (s refusingStore) Atomically(ctx context.Context, fn func(store.Store) error) error {
	if s.gone.Load() {
		return nil
	}
	return s.Store.Atomically(ctx, func(tx store.Store) error { return fn(refusingStore{tx, s.gone}) })
}

func (s refusingStore) SaveMarketOrder(context.Context, catalog.MarketOrder, string) error {
	return errors.New("refused")
}

func (s refusingStore) SaveContract(context.Context, catalog.ContractItem) error {
	return errors.New("refused")
}

// When the database refuses an order or a contract, a restart goes back to before it: nobody has paid for nothing.
func TestRefusedTradeIsSavedWholeOrNotAtAll(t *testing.T) {
	for _, what := range []string{"order", "contract"} {
		open := storetest.New(t)
		db := open()
		w, err := NewWorld(42077, 20, db)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"issuer", "worker"} {
			js, _ := w.RegisterNewPlayer(id, id)
			if err := db.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
				t.Fatal(err)
			}
			w.players[id].Player.Credits = 1000
			setCargo(w, id, 50)
			dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
		}
		var cmd func(string) string
		if what == "contract" {
			cmd = post(t, w, `"kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":10,"collateralCredits":100`)
		}
		if err := w.FlushAll(); err != nil {
			t.Fatal(err)
		}
		wantCredits, wantGoods := wealth(t, w, db)
		refusing := refusingStore{db, &atomic.Bool{}}
		w.store = store.NewQueue(refusing)
		if what == "contract" {
			do(t, w, "worker", cmd("COMPLETE_CONTRACT"))
		} else {
			do(t, w, "issuer", order("buy", 20, 10, ""))
		}
		for id := range w.players { // later saves must not bring in one side of it
			w.SetPlayerOnline(id, true)
			w.SetPlayerOnline(id, false)
		}
		for start := time.Now(); !w.SaveState().Refused; time.Sleep(5 * time.Millisecond) {
			if time.Since(start) > 20*time.Second {
				t.Fatal("never held")
			}
		}
		refusing.gone.Store(true)
		w.store.Wait()
		_ = db.Close()

		db = open()
		w2, err := NewWorld(42077, 20, db)
		if err != nil {
			t.Fatal(err)
		}
		if c, g := wealth(t, w2, db); c != wantCredits || g != wantGoods {
			t.Errorf("%s: %d cr and %d ferrite after a restart, want %d and %d", what, c, g, wantCredits, wantGoods)
		}
		_ = db.Close()
	}
}
