package sim

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func TestMultiplayerLedgerOrdersContractsAndRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mp.db")
	st, err := store.OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}

	js1, _ := w.RegisterNewPlayer("p1", "Alpha")
	js2, _ := w.RegisterNewPlayer("p2", "Beta")
	_ = st.CreatePlayer(context.Background(), store.PlayerRecord{ID: "p1", Callsign: "Alpha", CurrentSystemID: "core-0", StateJSON: js1, UpdatedAtMs: 1})
	_ = st.CreatePlayer(context.Background(), store.PlayerRecord{ID: "p2", Callsign: "Beta", CurrentSystemID: "core-0", StateJSON: js2, UpdatedAtMs: 1})
	w.SetPlayerOnline("p1", true)
	w.SetPlayerOnline("p2", true)

	// Grant starting test funds & dock both in core-0
	w.mu.Lock()
	dockID := "station-cradle-exchange"
	w.players["p1"].Player.Credits = 5000
	w.players["p1"].Player.DockedStationID = &dockID
	w.players["p1"].Player.Cargo[catalog.ResourceFerrite] = 20
	w.players["p2"].Player.Credits = 5000
	w.players["p2"].Player.DockedStationID = &dockID
	w.mu.Unlock()

	// Verify peer presence & pause disabled
	snap, _ := w.BuildSnapshot("p1")
	if snap.Multiplayer.OnlineCount != 2 || len(snap.Multiplayer.Peers) != 1 {
		t.Fatalf("expected 2 online & 1 peer, got %+v", snap.Multiplayer)
	}
	if err := w.Dispatch("p1", json.RawMessage(`{"type":"TOGGLE_PAUSE"}`)); err == nil {
		t.Fatalf("expected TOGGLE_PAUSE rejected in MP")
	}

	// Buy relic rejected
	if err := w.Dispatch("p1", json.RawMessage(`{"type":"BUY_CARGO","resourceId":"relic","units":1}`)); err == nil {
		t.Fatalf("expected buying relic rejected")
	}

	// Order book sell -> fill
	if err := w.Dispatch("p1", json.RawMessage(`{"type":"PLACE_MARKET_ORDER","side":"sell","resourceId":"ferrite","price":12,"quantity":10}`)); err != nil {
		t.Fatalf("place order: %v", err)
	}
	snap2, _ := w.BuildSnapshot("p2")
	if len(snap2.Multiplayer.MarketOrders) != 1 {
		t.Fatalf("expected 1 open order")
	}
	oid := snap2.Multiplayer.MarketOrders[0].ID
	if err := w.Dispatch("p2", json.RawMessage(`{"type":"FILL_MARKET_ORDER","orderId":"`+oid+`","quantity":10}`)); err != nil {
		t.Fatalf("fill order: %v", err)
	}

	// Contract create -> accept -> complete
	if err := w.Dispatch("p1", json.RawMessage(`{"type":"CREATE_CONTRACT","kind":"haul","targetSystemId":"core-1","rewardCredits":400,"title":"Haul Ore"}`)); err != nil {
		t.Fatalf("create contract: %v", err)
	}
	s1, _ := w.BuildSnapshot("p1")
	cid := s1.Multiplayer.Contracts[0].ID
	if err := w.Dispatch("p2", json.RawMessage(`{"type":"ACCEPT_CONTRACT","contractId":"`+cid+`"}`)); err != nil {
		t.Fatalf("accept contract: %v", err)
	}
	if err := w.Dispatch("p2", json.RawMessage(`{"type":"COMPLETE_CONTRACT","contractId":"`+cid+`"}`)); err != nil {
		t.Fatalf("complete contract: %v", err)
	}

	// Mint BPC
	bpcGrid, _ := json.Marshal(catalog.StarterStationGrid())
	if err := w.Dispatch("p1", json.RawMessage(`{"type":"MINT_BPC","name":"Hub BP","grid":`+string(bpcGrid)+`,"runs":2}`)); err != nil {
		t.Fatalf("mint bpc: %v", err)
	}

	// Initiate IN_TRANSIT jump for p1 and flush to SQLite
	if err := w.Dispatch("p1", json.RawMessage(`{"type":"JUMP_SYSTEM","targetSystemId":"core-1"}`)); err != nil {
		t.Fatalf("jump: %v", err)
	}
	for i := 0; i < 40; i++ {
		w.Step(0.05)
	}
	w.FlushAll()
	_ = st.Close()

	// Reopen server from SQLite and complete IN_TRANSIT jump cleanly
	st2, _ := store.OpenSQLite(dbPath)
	defer st2.Close()
	w2, err := NewWorld(42077, 20, st2)
	if err != nil {
		t.Fatalf("reload NewWorld: %v", err)
	}
	w2.SetPlayerOnline("p1", true)
	for i := 0; i < 200; i++ {
		w2.Step(0.05)
	}
	after, _ := w2.BuildSnapshot("p1")
	if after.CurrentSystemID != "core-1" || after.Player.JumpTransit != nil {
		t.Fatalf("expected p1 arrived at core-1 after restart, got %s transit=%v", after.CurrentSystemID, after.Player.JumpTransit)
	}
	if n, _ := st2.LedgerCount(context.Background()); n == 0 {
		t.Fatalf("expected ledger entries recorded")
	}
}
