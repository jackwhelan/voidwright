package sim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

func TestUndockOnlyMovesDockedShips(t *testing.T) {
	w := newContractWorld(t)
	p := &w.players["worker"].Player
	x := p.X
	do(t, w, "worker", `{"type":"UNDOCK"}`)
	if p.X != x {
		t.Fatalf("undocking in open space moved the ship %.0f units", p.X-x)
	}
	dockAt(w, "worker", "core-0", cradleDock)
	do(t, w, "worker", `{"type":"UNDOCK"}`)
	if p.DockedStationID != nil || p.X == x {
		t.Fatal("a docked ship did not leave the station")
	}
}

func TestChangingHullIsNotARepair(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	dockAt(w, "worker", "core-0", cradleDock)
	ps.Player.Credits = 1e6
	ps.Player.Hull = 30 // a quarter of a Vesper's
	do(t, w, "worker", `{"type":"EQUIP_HULL","hullId":"vesper"}`)
	if ps.Player.Hull != 30 {
		t.Fatalf("boarding the ship already flown repaired it to %.0f", ps.Player.Hull)
	}
	do(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel"}`)
	if ps.Player.Hull != w.computeStats(ps).MaxHull {
		t.Fatal("a new ship was delivered damaged")
	}
	ps.Player.Hull /= 4
	do(t, w, "worker", `{"type":"EQUIP_HULL","hullId":"vesper"}`)
	if math.Abs(ps.Player.Hull-30) > 1e-9 {
		t.Fatalf("swapping hulls left %.1f hull, want 30", ps.Player.Hull)
	}
}

func TestBuyHullTakesNothingWhenCargoDoesNotFit(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	dockAt(w, "worker", "core-0", cradleDock)
	ps.Player.Credits = 1e6
	ps.Player.Cargo[catalog.ResourceFerrite] = 5000
	refuse(t, w, "worker", `{"type":"BUY_HULL","hullId":"kestrel"}`)
	if len(ps.Player.OwnedHulls) != 1 {
		t.Fatalf("refused, but owns %v", ps.Player.OwnedHulls)
	}
}

func TestRefuelBuysWhatIsAffordable(t *testing.T) {
	w := newContractWorld(t)
	p := &w.players["worker"].Player
	dockAt(w, "worker", "core-0", cradleDock)
	p.Fuel, p.Credits = 0, 21
	do(t, w, "worker", `{"type":"REFUEL"}`)
	if p.Fuel != 10 || p.Credits != 1 {
		t.Fatalf("fuel %.0f credits %d, want 10 and 1", p.Fuel, p.Credits)
	}
	refuse(t, w, "worker", `{"type":"REFUEL"}`)
	p.Hull = 1
	refuse(t, w, "worker", `{"type":"REPAIR_HULL"}`)
}

func TestSellingExoticsCompletesTheMilestone(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	dockAt(w, "worker", "core-0", cradleDock)
	ps.Player.Cargo[catalog.ResourceHelion3] = 1
	do(t, w, "worker", `{"type":"SELL_CARGO"}`)
	if !ps.MilestonesFlags["m5"] {
		t.Fatal("selling a Frontier exotic did not count")
	}
}

func TestStationsDoNotOverlap(t *testing.T) {
	w := newContractWorld(t)
	ps := w.players["worker"]
	grid := `{"2,2":"core","2,1":"reactor"}`
	for i := range 12 {
		ps.Player.Credits = 1e6
		ps.Player.Cargo = map[catalog.ResourceID]int{catalog.ResourceFerrite: 500, catalog.ResourceSilicate: 500}
		do(t, w, "worker", fmt.Sprintf(`{"type":"BUILD_STRUCTURE","name":"S%d","grid":%s}`, i, grid))
	}
	for i, a := range w.sharedStructures {
		for _, b := range w.sharedStructures[:i] {
			if d := math.Hypot(a.X-b.X, a.Y-b.Y); d < 100 {
				t.Errorf("%s and %s are %.0f apart", a.Name, b.Name, d)
			}
		}
	}
}

func TestBlueprintCopiesAreLimited(t *testing.T) {
	w := newContractWorld(t)
	mint := func(name string) string {
		return fmt.Sprintf(`{"type":"MINT_BPC","name":%q,"runs":3,"grid":{"2,2":"core","2,1":"reactor"}}`, name)
	}
	refuse(t, w, "worker", mint(strings.Repeat("x", 49)))
	for range maxBlueprintCopies {
		do(t, w, "worker", mint("Hub"))
	}
	refuse(t, w, "worker", mint("Hub"))
}

func TestFinishedContractsLeaveTheBoard(t *testing.T) {
	open := storetest.New(t)
	st := open()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := w.RegisterNewPlayer("issuer", "issuer")
	_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "issuer", Callsign: "issuer", CurrentSystemID: "core-0", StateJSON: js})
	w.players["issuer"].Player.Credits = 1e6
	create := `{"type":"CREATE_CONTRACT","kind":"escort","targetSystemId":"core-1","rewardCredits":1}`
	for range maxOpenContracts {
		do(t, w, "issuer", create)
	}
	refuse(t, w, "issuer", create)
	do(t, w, "issuer", fmt.Sprintf(`{"type":"CANCEL_CONTRACT","contractId":%q}`, w.contracts[0].ID))
	if len(w.contracts) != maxOpenContracts-1 {
		t.Fatalf("%d contracts are still sent to players", len(w.contracts))
	}
	do(t, w, "issuer", create)
	w.WaitForSaves()
	_ = st.Close()
	st = open()
	defer st.Close()
	if w, err = NewWorld(42077, 20, st); err != nil || len(w.contracts) != maxOpenContracts {
		t.Fatalf("after a restart: %d contracts, %v", len(w.contracts), err)
	}
}

func TestChatLimitCountsCharacters(t *testing.T) {
	w := newContractWorld(t)
	do(t, w, "worker", fmt.Sprintf(`{"type":"SEND_CHAT","channel":"global","text":%q}`, strings.Repeat("é", 280)))
	refuse(t, w, "worker", fmt.Sprintf(`{"type":"SEND_CHAT","channel":"global","text":%q}`, strings.Repeat("é", 281)))
}

// A save that cannot be read must stay as it is, so that it can be repaired.
func TestUnreadablePlayerIsNotReset(t *testing.T) {
	open := storetest.New(t)
	st := open()
	_ = st.SaveWorldState(t.Context(), "mapVersion", strconv.Itoa(universe.MapVersion))
	broken := `{"player": {"credits": "lots"}}`
	_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p1", Callsign: "Broken", CurrentSystemID: "core-0", StateJSON: broken})
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if w.HasPlayer("p1") {
		t.Error("an unreadable player joined the world as a beginner")
	}
	w.FlushAll()
	if rec, _ := st.GetPlayerByID(t.Context(), "p1"); rec == nil || rec.StateJSON != broken {
		t.Error("the unreadable save was overwritten")
	}
	_ = st.Close()
}

// failingStore stands in for a database that has gone away.
type failingStore struct {
	store.Store
	down *atomic.Bool
}

var errDown = errors.New("database is down")

func (f *failingStore) Atomically(ctx context.Context, fn func(store.Store) error) error {
	return f.Store.Atomically(ctx, func(tx store.Store) error { return fn(&failingStore{tx, f.down}) })
}

func (f *failingStore) SavePlayerState(ctx context.Context, id, sys, js, transit string, at int64, parts ...store.PlayerPart) error {
	if f.down.Load() {
		return errDown
	}
	return f.Store.SavePlayerState(ctx, id, sys, js, transit, at, parts...)
}

func (f *failingStore) LoadContracts(ctx context.Context) ([]catalog.ContractItem, error) {
	if f.down.Load() {
		return nil, errDown
	}
	return f.Store.LoadContracts(ctx)
}

func TestDatabaseTroubleLosesNothing(t *testing.T) {
	st := &failingStore{storetest.Open(t), &atomic.Bool{}}
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := w.RegisterNewPlayer("p1", "Ann")
	w.AcceptRules("p1", catalog.Rules.ConductVersion)
	_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p1", Callsign: "Ann", CurrentSystemID: "core-0", StateJSON: js})
	st.down.Store(true)
	w.players["p1"].Player.Credits = 777
	w.players["p1"].Dirty = true
	run(w, 4, 0.05)
	w.WaitForSaves()
	st.down.Store(false)
	run(w, 4, 0.05)
	w.WaitForSaves()
	if rec, _ := st.GetPlayerByID(t.Context(), "p1"); !strings.Contains(rec.StateJSON, `"credits":777`) {
		t.Error("a save that failed was not tried again")
	}
	st.down.Store(true)
	if _, err := NewWorld(42077, 20, st); err == nil {
		t.Error("the world opened without its contracts")
	}
}

func TestChatIsLimited(t *testing.T) {
	w := marketWorld(t)
	say := func(who string) error {
		if err := w.Dispatch(who, json.RawMessage(`{"type":"SEND_CHAT","channel":"global","text":"buy my ore"}`)); err != nil {
			return err
		}
		return nil
	}
	for i := range 2 * chatBurst {
		if err := say("worker"); (err == nil) != (i < chatBurst) {
			t.Fatalf("message %d: %v", i+1, err)
		}
	}
	if err := say("issuer"); err != nil {
		t.Fatalf("one player's flood silenced another: %v", err)
	}
	run(w, chatEverySec+0.1, 0.05)
	if err := say("worker"); err != nil {
		t.Fatalf("still silent after a pause: %v", err)
	}
	if len(w.chat) != chatBurst+2 {
		t.Fatalf("%d messages were kept", len(w.chat))
	}
}

// What a player selects is saved and sent back to them, so it must not be a place to store things.
func TestEndlessTargetIDsAreRefused(t *testing.T) {
	w := marketWorld(t)
	id := strings.Repeat("x", 5000)
	for _, cmd := range []string{"SELECT_TARGET", "ORBIT", "DOCK"} {
		refuse(t, w, "worker", fmt.Sprintf(`{"type":%q,"targetId":%q}`, cmd, id))
	}
}

func TestOthersCannotSeeWhatIsInAStation(t *testing.T) {
	w := marketWorld(t)
	st := catalog.SharedModularStructure{OwnerID: "issuer", AccessMode: catalog.AccessPublic}
	st.ID, st.SystemID, st.Storage = "s1", "core-0", map[catalog.ResourceID]int{ferrite: 7}
	w.sharedStructures = append(w.sharedStructures, st)
	for who, want := range map[string]int{"issuer": 7, "worker": 0} {
		snap, err := w.BuildSnapshot(who)
		if err != nil {
			t.Fatal(err)
		}
		if got := snap.Multiplayer.SharedStructures[0].Storage[ferrite]; got != want {
			t.Errorf("%s sees %d ferrite, want %d", who, got, want)
		}
		if hidden := !strings.Contains(string(w.encodeStructuresLocked(w.players[who])), `"ferrite":7`); hidden != (want == 0) {
			t.Errorf("%s: hidden from frames: %v", who, hidden)
		}
	}
	if w.sharedStructures[0].Storage[ferrite] != 7 {
		t.Error("looking at the station emptied it")
	}
}

// A guest keeps a station in sight when its owner closes it, until they undock.
func TestAGuestCanLeaveAClosedStation(t *testing.T) {
	w := newContractWorld(t)
	st := catalog.SharedModularStructure{OwnerID: "issuer", AccessMode: catalog.AccessPrivate}
	st.ID, st.SystemID = "closed", "core-0"
	w.sharedStructures = []catalog.SharedModularStructure{st}
	ps := w.players["worker"]
	sees := func() bool {
		inFull := false
		_ = w.WithSnapshot("worker", true, func(s *catalog.SimStateSnapshot) { inFull = len(s.Multiplayer.SharedStructures) == 1 })
		if inFrame := strings.Contains(string(w.encodeStructuresLocked(ps)), `"closed"`); inFrame != inFull {
			t.Fatalf("frames and snapshots differ: %v, %v", inFrame, inFull)
		}
		return inFull
	}
	ps.Player.DockedStationID = &st.ID
	if !sees() {
		t.Error("a docked guest no longer sees the station")
	}
	ps.Player.DockedStationID = nil
	if sees() {
		t.Error("a pilot in space sees a private station")
	}
}
