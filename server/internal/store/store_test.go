package store_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func TestStoreLedgerAndPersistence(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	ctx := context.Background()

	// Reject unbalanced ledger tx
	err := st.RecordLedgerTx(ctx, "tx-bad", "exploit", []store.LedgerEntry{
		{Account: "player:1", Asset: "credits", Credit: 100},
	}, 1000)
	if err == nil {
		t.Fatalf("expected unbalanced ledger tx rejection")
	}

	// Accept balanced double-entry tx
	err = st.RecordLedgerTx(ctx, "tx-ok", "trade", []store.LedgerEntry{
		{Account: "npc:exchange", Asset: "credits", Debit: 500},
		{Account: "player:1", Asset: "credits", Credit: 500},
	}, 1001)
	if err != nil {
		t.Fatalf("RecordLedgerTx ok: %v", err)
	}
	if n, _ := st.LedgerCount(ctx); n != 2 {
		t.Fatalf("LedgerCount = %d, want 2", n)
	}

	// Discovery uniqueness
	first, err := st.RecordDiscovery(ctx, catalog.SystemDiscovery{SystemID: "cluster-vela-0", FirstChartedBy: "Alpha", FirstChartedAt: 1})
	if err != nil || !first {
		t.Fatalf("first discovery failed: %v %v", first, err)
	}
	second, _ := st.RecordDiscovery(ctx, catalog.SystemDiscovery{SystemID: "cluster-vela-0", FirstChartedBy: "Beta", FirstChartedAt: 2})
	if second {
		t.Fatalf("expected duplicate discovery rejected")
	}
	_ = st.Close()

	// Reopen persistence check
	st2 := openStore()
	defer st2.Close()
	disc, _ := st2.LoadDiscoveries(ctx)
	if disc["cluster-vela-0"].FirstChartedBy != "Alpha" {
		t.Fatalf("discovery did not persist across reopen: %+v", disc)
	}
}

func TestStoreDeleteSharedStructure(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	ctx := context.Background()

	ss := catalog.SharedModularStructure{
		ModularStructure: catalog.ModularStructure{
			ID:       "struct-del-1",
			Name:     "Temp Yard",
			SystemID: "core-0",
			Grid:     map[string]catalog.GridTileType{"2,2": catalog.TileCore},
			Storage:  map[catalog.ResourceID]int{},
		},
		OwnerID:       "p1",
		OwnerCallsign: "Alpha",
		AccessMode:    catalog.AccessPublic,
	}
	if err := st.SaveSharedStructure(ctx, ss, `{"id":"struct-del-1","name":"Temp Yard","systemId":"core-0","grid":{"2,2":"core"},"storage":{}}`); err != nil {
		t.Fatalf("SaveSharedStructure: %v", err)
	}
	loaded, err := st.LoadSharedStructures(ctx)
	if err != nil || len(loaded) != 1 {
		t.Fatalf("expected 1 structure before delete, got %d (err=%v)", len(loaded), err)
	}
	if err := st.DeleteSharedStructure(ctx, ss.ID); err != nil {
		t.Fatalf("DeleteSharedStructure: %v", err)
	}
	_ = st.Close()

	st2 := openStore()
	defer st2.Close()
	loaded2, err := st2.LoadSharedStructures(ctx)
	if err != nil || len(loaded2) != 0 {
		t.Fatalf("expected 0 structures after reopen, got %d (err=%v)", len(loaded2), err)
	}
}

// Every value the server relies on after a restart must survive the round trip on both databases.
func TestStoreRoundTrip(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const ms = int64(1_798_000_000_000) // wider than 32 bits
	pl := store.PlayerRecord{ID: "p1", Callsign: "Ace", PasswordHash: "h", CurrentSystemID: "core-0", StateJSON: `{"a":"é"}`, UpdatedAtMs: ms}
	must(st.CreatePlayer(ctx, pl))
	must(st.SavePlayerState(ctx, "p1", "core-1", `{"b":2}`, `{"t":1}`, ms+1))
	must(st.ChangeSignIn(ctx, &pl, store.SignIn{PasswordHash: "h2", RecoveryHash: "r2", Epoch: 1}))
	if err := st.ChangeSignIn(ctx, &pl, store.SignIn{PasswordHash: "h3"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a change based on an old password: %v", err)
	}
	must(st.SaveSystemDelta(ctx, "core-0", "old", ms))
	must(st.SaveSystemDelta(ctx, "core-0", "new", ms))

	order := catalog.MarketOrder{ID: "o1", SystemID: "core-0", OwnerID: "p1", OwnerCallsign: "Ace", Side: "sell", ResourceID: catalog.ResourceFerrite, Price: 1 << 40, Quantity: 9, Remaining: 9, CreatedAtMs: ms}
	must(st.SaveMarketOrder(ctx, order, "open"))
	order.Remaining = 4
	must(st.SaveMarketOrder(ctx, order, "open"))
	pickup := order
	pickup.ID, pickup.Remaining, pickup.Uncollected = "o3", 0, 5
	must(st.SaveMarketOrder(ctx, pickup, "open"))
	gone := order
	gone.ID = "o2"
	must(st.SaveMarketOrder(ctx, gone, "cancelled"))

	open := catalog.ContractItem{ID: "c1", Kind: "haul", IssuerID: "p1", IssuerCallsign: "Ace", OriginSystemID: "core-0", TargetSystemID: "core-1", RewardCredits: 1 << 40, Status: "open", Title: "Run", CreatedAtMs: ms}
	must(st.SaveContract(ctx, open))
	taken, who := open, "p2"
	taken.ID, taken.LeastDone, taken.LeastKept = "c2", 10, 80
	must(st.SaveContract(ctx, taken))
	taken.AssigneeID, taken.AssigneeCallsign, taken.Status = &who, &who, "accepted"
	taken.Loaded, taken.Delivered, taken.DueAtMs = 5, 3, ms
	must(st.SaveContract(ctx, taken))

	must(st.SaveBPC(ctx, "p1", catalog.BlueprintCopy{ID: "b1", Hash: "x", Name: "Yard", CreatorCallsign: "Ace", RunsRemaining: 2, MaxRuns: 3}, `{"2,2":"core"}`, ms))
	for i, id := range []string{"m1", "m2", "m3"} {
		must(st.AppendChat(ctx, catalog.ChatMessage{ID: id, Channel: "global", SystemID: "core-0", FromPlayerID: "p1", FromCallsign: "Ace", Text: id, TS: ms + int64(i)}))
	}
	must(st.Close())

	st = openStore()
	defer st.Close()
	got, err := st.GetPlayerByCallsign(ctx, "aCE")
	must(err)
	want := store.PlayerRecord{ID: "p1", Callsign: "Ace", PasswordHash: "h2", RecoveryHash: "r2", Epoch: 1, CurrentSystemID: "core-1", StateJSON: `{"b":2}`, InTransitJSON: `{"t":1}`, UpdatedAtMs: ms + 1}
	if *got != want {
		t.Fatalf("player = %+v, want %+v", *got, want)
	}
	for _, id := range []string{"missing", ""} {
		if _, err := st.GetPlayerByID(ctx, id); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("missing player error = %v", err)
		}
	}
	if d, err := st.LoadAllSystemDeltas(ctx); err != nil || d["core-0"] != "new" {
		t.Fatalf("deltas = %v (%v)", d, err)
	}
	if o, err := st.LoadOpenMarketOrders(ctx); err != nil || len(o) != 2 || o[0] != order || o[1] != pickup {
		t.Fatalf("orders = %+v (%v)", o, err)
	}
	cs, err := st.LoadContracts(ctx)
	must(err)
	byID := map[string]catalog.ContractItem{}
	for _, c := range cs {
		byID[c.ID] = c
	}
	if !reflect.DeepEqual(byID, map[string]catalog.ContractItem{"c1": open, "c2": taken}) {
		t.Fatalf("contracts = %+v", byID)
	}
	if b, err := st.LoadBPCs(ctx); err != nil || len(b["p1"]) != 1 || b["p1"][0].Grid["2,2"] != catalog.TileCore || b["p1"][0].RunsRemaining != 2 {
		t.Fatalf("bpcs = %+v (%v)", b, err)
	}
	if m, err := st.LoadRecentChat(ctx, 2); err != nil || len(m) != 2 || m[0].ID != "m2" || m[1].ID != "m3" {
		t.Fatalf("chat = %+v (%v)", m, err)
	}
	must(st.PruneChat(ctx, ms+2))
	if m, err := st.LoadRecentChat(ctx, 9); err != nil || len(m) != 1 || m[0].ID != "m3" {
		t.Fatalf("chat after pruning = %+v (%v)", m, err)
	}
}

func TestStoreCallsignsAreUniqueIgnoringCase(t *testing.T) {
	st := storetest.Open(t)
	ctx := context.Background()
	if err := st.CreatePlayer(ctx, store.PlayerRecord{ID: "p1", Callsign: "Ace", CurrentSystemID: "core-0", StateJSON: "{}"}); err != nil {
		t.Fatal(err)
	}
	for _, cs := range []string{"Ace", "aCE"} {
		err := st.CreatePlayer(ctx, store.PlayerRecord{ID: "p-" + cs, Callsign: cs, CurrentSystemID: "core-0", StateJSON: "{}"})
		if !errors.Is(err, store.ErrAlreadyExists) {
			t.Fatalf("creating %q = %v, want ErrAlreadyExists", cs, err)
		}
	}
}

func TestClearWorld(t *testing.T) {
	st := storetest.Open(t)
	ctx := t.Context()
	if err := errors.Join(
		st.CreatePlayer(ctx, store.PlayerRecord{ID: "p1", Callsign: "Ace", CurrentSystemID: "core-0", StateJSON: "{}"}),
		st.SaveSystemDelta(ctx, "core-0", "{}", 1),
		st.SaveWorldState(ctx, "mapVersion", "1"),
		st.ClearWorld(ctx),
	); err != nil {
		t.Fatal(err)
	}
	players, err := st.ListPlayers(ctx)
	deltas, err2 := st.LoadAllSystemDeltas(ctx)
	state, err3 := st.LoadWorldState(ctx, "mapVersion")
	if err := errors.Join(err, err2, err3); err != nil || len(players)+len(deltas)+len(state) != 0 {
		t.Fatalf("left %v, %v, %q (%v)", players, deltas, state, err)
	}
}
