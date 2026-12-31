package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func TestMultiplayerLedgerOrdersContractsAndRestart(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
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
	if err := w.Dispatch("p2", json.RawMessage(`{"type":"PLACE_MARKET_ORDER","side":"buy","resourceId":"ferrite","price":12,"quantity":10}`)); err != nil {
		t.Fatalf("buy: %v", err)
	}
	if err := w.Dispatch("p2", json.RawMessage(`{"type":"WITHDRAW_GOODS","resourceId":"ferrite"}`)); err != nil {
		t.Fatalf("collect: %v", err)
	}

	// Contract create -> accept -> complete
	if err := w.Dispatch("p1", json.RawMessage(`{"type":"CREATE_CONTRACT","kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":10,"rewardCredits":400,"title":"Haul Ore"}`)); err != nil {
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
	st2 := openStore()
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

func TestTickSnapshotAndDirtyFlush(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	defer st.Close()

	w, err := NewWorld(42077, 0, st)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	if w.GetTickHz() != 20 {
		t.Fatalf("expected default tickHz 20, got %d", w.GetTickHz())
	}

	js, _ := w.RegisterNewPlayer("p1", "Smooth")
	_ = st.CreatePlayer(context.Background(), store.PlayerRecord{ID: "p1", Callsign: "Smooth", CurrentSystemID: "core-0", StateJSON: js, UpdatedAtMs: 1})
	w.SetPlayerOnline("p1", true)

	full, err := w.BuildSnapshot("p1")
	if err != nil || len(full.KnownStars) == 0 || len(full.Clusters) == 0 {
		t.Fatalf("expected BuildSnapshot to include KnownStars and Clusters, err=%v", err)
	}

	tick, err := w.BuildTickSnapshot("p1")
	if err != nil || len(tick.KnownStars) != 0 || len(tick.Clusters) != 0 {
		t.Fatalf("expected BuildTickSnapshot to omit KnownStars and Clusters, err=%v", err)
	}

	if cerr := w.Dispatch("p1", json.RawMessage(`{"type":"MANUAL_THRUST","x":1,"y":0}`)); cerr != nil {
		t.Fatalf("MANUAL_THRUST failed: %v", cerr)
	}
	w.mu.RLock()
	dirty := w.players["p1"].Dirty
	w.mu.RUnlock()
	if !dirty {
		t.Fatalf("expected MANUAL_THRUST to mark session Dirty instead of flushing immediately")
	}

	w.FlushAll()
	w.mu.RLock()
	dirtyAfter := w.players["p1"].Dirty
	w.mu.RUnlock()
	if dirtyAfter {
		t.Fatalf("expected FlushAll to clear Dirty flag")
	}
}

func TestDecommissionSharedStructure(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	ctx := context.Background()

	js1, _ := w.RegisterNewPlayer("p1", "Alpha")
	js2, _ := w.RegisterNewPlayer("p2", "Beta")
	_ = st.CreatePlayer(ctx, store.PlayerRecord{ID: "p1", Callsign: "Alpha", CurrentSystemID: "core-0", StateJSON: js1, UpdatedAtMs: 1})
	_ = st.CreatePlayer(ctx, store.PlayerRecord{ID: "p2", Callsign: "Beta", CurrentSystemID: "core-0", StateJSON: js2, UpdatedAtMs: 1})
	w.SetPlayerOnline("p1", true)
	w.SetPlayerOnline("p2", true)

	w.mu.Lock()
	w.players["p1"].UnlockedResearch = append(w.players["p1"].UnlockedResearch, catalog.ResearchFleetAI, catalog.ResearchPatrolEscorts, catalog.ResearchAutomatedFreight)
	w.players["p1"].Player.Credits = 20000
	w.players["p1"].Player.Cargo[catalog.ResourceFerrite] = 40
	w.players["p1"].Player.Cargo[catalog.ResourceSilicate] = 20
	w.mu.Unlock()

	buildCmd := `{"type":"BUILD_STRUCTURE","name":"Extra Shipyard","grid":{"2,2":"core","2,1":"reactor","3,2":"shipyard"}}`
	if cerr := w.Dispatch("p1", json.RawMessage(buildCmd)); cerr != nil {
		t.Fatalf("BUILD_STRUCTURE failed: %v", cerr)
	}

	w.mu.RLock()
	if len(w.sharedStructures) != 1 {
		w.mu.RUnlock()
		t.Fatalf("expected 1 shared structure, got %d", len(w.sharedStructures))
	}
	structID := w.sharedStructures[0].ID
	postBuildCr := w.players["p1"].Player.Credits
	w.mu.RUnlock()

	// Another player cannot recycle it
	if cerr := w.Dispatch("p2", json.RawMessage(`{"type":"DECOMMISSION_STRUCTURE","structureId":"`+structID+`"}`)); cerr == nil || cerr.Code != "FORBIDDEN" {
		t.Fatalf("expected FORBIDDEN for non-owner dismantle, got %v", cerr)
	}

	// Dock peer at public structure and verify safe undock upon recycle
	w.mu.Lock()
	dockID := structID
	w.players["p2"].Player.DockedStationID = &dockID
	w.players["p1"].Player.SelectedTargetID = &dockID
	w.mu.Unlock()

	// Guard non-empty vault
	w.mu.Lock()
	w.sharedStructures[0].Storage[catalog.ResourceFerrite] = 5
	w.mu.Unlock()
	if cerr := w.Dispatch("p1", json.RawMessage(`{"type":"DECOMMISSION_STRUCTURE","structureId":"`+structID+`"}`)); cerr == nil {
		t.Fatalf("expected non-empty vault dismantle rejected")
	}
	w.mu.Lock()
	delete(w.sharedStructures[0].Storage, catalog.ResourceFerrite)
	w.mu.Unlock()

	// Empty cargo so 50% ore fits in ship cargo cleanly
	w.mu.Lock()
	w.players["p1"].Player.Cargo = map[catalog.ResourceID]int{}
	w.mu.Unlock()

	if cerr := w.Dispatch("p1", json.RawMessage(`{"type":"DECOMMISSION_STRUCTURE","structureId":"`+structID+`"}`)); cerr != nil {
		t.Fatalf("owner DECOMMISSION_STRUCTURE failed: %v", cerr)
	}

	w.mu.RLock()
	if len(w.sharedStructures) != 0 {
		w.mu.RUnlock()
		t.Fatalf("expected 0 shared structures after recycle, got %d", len(w.sharedStructures))
	}
	if w.players["p2"].Player.DockedStationID != nil {
		w.mu.RUnlock()
		t.Fatalf("expected docked peer to be safely undocked")
	}
	if w.players["p1"].Player.SelectedTargetID != nil {
		w.mu.RUnlock()
		t.Fatalf("expected owner selectedTargetId cleared")
	}
	if w.players["p1"].Player.Credits <= postBuildCr {
		w.mu.RUnlock()
		t.Fatalf("expected credit refund > 0, before=%d after=%d", postBuildCr, w.players["p1"].Player.Credits)
	}
	totalOre := 0
	for _, q := range w.players["p1"].Player.Cargo {
		totalOre += q
	}
	w.mu.RUnlock()
	if totalOre <= 0 {
		t.Fatalf("expected salvaged ore refunded into cargo, got 0")
	}

	// Reopen DB in a fresh World and confirm deletion persisted
	w.WaitForSaves()
	_ = st.Close()
	st2 := openStore()
	defer st2.Close()
	w2, err := NewWorld(42077, 20, st2)
	if err != nil {
		t.Fatalf("reopen NewWorld: %v", err)
	}
	w2.mu.RLock()
	remaining := len(w2.sharedStructures)
	w2.mu.RUnlock()
	if remaining != 0 {
		t.Fatalf("expected 0 structures after reload, got %d", remaining)
	}
}

func TestAIFleetSimulationAndFrontierAsteroidRespawn(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	ctx := context.Background()

	js1, _ := w.RegisterNewPlayer("p1", "Alpha")
	_ = st.CreatePlayer(ctx, store.PlayerRecord{ID: "p1", Callsign: "Alpha", CurrentSystemID: "cluster-vela-0", StateJSON: js1, UpdatedAtMs: 1})
	w.SetPlayerOnline("p1", true)

	w.mu.Lock()
	ps := w.players["p1"]
	ps.CurrentSystemID = "cluster-vela-0"
	ps.Charted["cluster-vela-0"] = true
	ps.UnlockedResearch = append(ps.UnlockedResearch, catalog.ResearchFleetAI, catalog.ResearchPatrolEscorts, catalog.ResearchAutomatedFreight)
	ps.Player.Credits = 25000
	ps.Player.Cargo[catalog.ResourceFerrite] = 60
	ps.Player.Cargo[catalog.ResourceSilicate] = 40
	inst := w.ensureSystem("cluster-vela-0")
	if len(inst.State.Asteroids) < 2 {
		w.mu.Unlock()
		t.Fatalf("expected >= 2 asteroids in cluster-vela-0")
	}
	slices.SortStableFunc(inst.State.Asteroids, func(a, b catalog.AsteroidNode) int { // ore that grows back in minutes first
		return cmp.Compare(catalog.Resources[a.ResourceID].RefillHours, catalog.Resources[b.ResourceID].RefillHours)
	})
	depletedID := inst.State.Asteroids[0].ID
	origAstCount := len(inst.State.Asteroids)
	// Deplete first asteroid completely
	inst.State.Asteroids = inst.State.Asteroids[1:]
	resChoice := catalog.ResourceDeuterium // every system has some
	w.mu.Unlock()

	buildCmd := `{"type":"BUILD_STRUCTURE","name":"Vela Yard","grid":{"2,2":"core","2,1":"reactor","2,3":"reactor","3,2":"shipyard","1,2":"market"}}`
	if cerr := w.Dispatch("p1", json.RawMessage(buildCmd)); cerr != nil {
		t.Fatalf("BUILD_STRUCTURE failed: %v", cerr)
	}
	w.mu.Lock()
	structID := w.sharedStructures[0].ID
	w.players["p1"].Player.DockedStationID = &structID
	postBuildCr := w.players["p1"].Player.Credits
	w.mu.Unlock()

	commCmd := `{"type":"COMMISSION_FLEET_SHIP","role":"miner","homeSystemId":"cluster-vela-0","targetSystemId":"cluster-vela-0","resourceId":"` + string(resChoice) + `"}`
	if cerr := w.Dispatch("p1", json.RawMessage(commCmd)); cerr != nil {
		t.Fatalf("COMMISSION_FLEET_SHIP failed: %v", cerr)
	}

	w.mu.RLock()
	if len(w.players["p1"].FleetShips) != 1 {
		w.mu.RUnlock()
		t.Fatalf("expected 1 fleet ship")
	}
	ship := w.players["p1"].FleetShips[0]
	if ship.X == 0 && ship.Y == 0 {
		w.mu.RUnlock()
		t.Fatalf("expected newly commissioned AI miner to spawn at non-zero coords")
	}
	postCommCr := w.players["p1"].Player.Credits
	if postCommCr >= postBuildCr {
		w.mu.RUnlock()
		t.Fatalf("expected commission cost deducted")
	}
	initX, initY := ship.X, ship.Y
	w.mu.RUnlock()

	// Step past one mining cycle while player remains docked
	for i := 0; i < 2000; i++ {
		w.Step(0.05)
	}

	w.mu.RLock()
	shipAfter := w.players["p1"].FleetShips[0]
	instAfter := w.systems["cluster-vela-0"]
	vaultUnits := w.sharedStructures[0].Storage[resChoice]
	foundRespawn := false
	for _, a := range instAfter.State.Asteroids {
		if a.ID == depletedID && a.Amount >= 12 {
			foundRespawn = true
			break
		}
	}
	astCountAfter := len(instAfter.State.Asteroids)
	w.mu.RUnlock()

	if shipAfter.X == initX && shipAfter.Y == initY {
		t.Fatalf("expected AI miner position to animate while docked, stayed at (%f,%f)", initX, initY)
	}
	if shipAfter.TotalUnitsMoved <= 0 || vaultUnits <= 0 {
		t.Fatalf("expected AI miner to deposit ore into local station vault, moved=%d vault=%d state=%s prog=%f", shipAfter.TotalUnitsMoved, vaultUnits, shipAfter.State, shipAfter.CycleProgress)
	}
	if !foundRespawn || astCountAfter != origAstCount {
		t.Fatalf("expected depleted Frontier asteroid %s to respawn (found=%v count=%d want=%d)", depletedID, foundRespawn, astCountAfter, origAstCount)
	}

	// With the vault full, the next batch goes to the owner's warehouse. It earns nothing by itself.
	w.mu.Lock()
	resDef := catalog.Resources[resChoice]
	w.sharedStructures[0].Storage[resChoice] = int(w.sharedStructures[0].StorageCapacity/resDef.VolumePerUnit) + 10
	w.mu.Unlock()
	for i := 0; i < 2000; i++ {
		w.Step(0.05)
	}
	w.mu.RLock()
	stored := w.players["p1"].Warehouses["cluster-vela-0"][resChoice]
	creditsAfter := w.players["p1"].Player.Credits
	w.mu.RUnlock()
	if stored <= 0 || creditsAfter > postCommCr {
		t.Fatalf("expected ore in the warehouse and no income, stored=%d before=%d after=%d", stored, postCommCr, creditsAfter)
	}

	// Confirm asteroid delta persisted in SQLite
	w.WaitForSaves()
	deltas, err := st.LoadAllSystemDeltas(ctx)
	if err != nil {
		t.Fatalf("LoadAllSystemDeltas: %v", err)
	}
	if deltas["cluster-vela-0"] == "" {
		t.Fatalf("expected Frontier system delta persisted after asteroid respawn")
	}
	_ = st.Close()
}

func TestChatBroadcastRecipients(t *testing.T) {
	w, err := NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	for _, id := range []string{"sender", "near", "far", "offline"} {
		_, _ = w.RegisterNewPlayer(id, id)
		w.AcceptRules(id, catalog.Rules.ConductVersion)
		w.SetPlayerOnline(id, id != "offline")
	}
	w.mu.Lock()
	w.players["far"].CurrentSystemID = "cluster-vela-0"
	w.mu.Unlock()

	var got BroadcastEvent
	w.SetBroadcast(func(ev BroadcastEvent) { got = ev })

	if cerr := w.Dispatch("sender", json.RawMessage(`{"type":"SEND_CHAT","channel":"system","text":"hi"}`)); cerr != nil {
		t.Fatalf("system chat: %v", cerr)
	}
	if len(got.Recipients) != 2 || !got.Recipients["sender"] || !got.Recipients["near"] {
		t.Fatalf("system chat recipients = %v, want sender and near", got.Recipients)
	}
	if cerr := w.Dispatch("sender", json.RawMessage(`{"type":"SEND_CHAT","channel":"global","text":"hi"}`)); cerr != nil {
		t.Fatalf("global chat: %v", cerr)
	}
	if len(got.Recipients) != 3 || got.Recipients["offline"] {
		t.Fatalf("global chat recipients = %v, want everyone online", got.Recipients)
	}
}
