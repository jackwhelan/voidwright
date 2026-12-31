package sim

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func join(t *testing.T, w *World, st store.Store, id, callsign string) *PlayerSession {
	t.Helper()
	js, _ := w.RegisterNewPlayer(id, callsign)
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: callsign, CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	ps := w.players[id]
	ps.Player.Credits = 10_000
	return ps
}

func say(t *testing.T, w *World, who, text string) string {
	t.Helper()
	do(t, w, who, fmt.Sprintf(`{"type":"SEND_CHAT","channel":"global","text":%q}`, text))
	return w.chat[len(w.chat)-1].ID
}

// Everything a deleted player shared with others is settled, and no trace of them is left anywhere.
func TestDeletePlayerLeavesNoTrace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	st, err := store.OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	const id, name = "p-zorblax", "Zorblax"
	gone, other := join(t, w, st, id, name), join(t, w, st, "p-other", "Other")
	gone.Player.Cargo["ferrite"] = 40
	for _, who := range []string{id, "p-other"} {
		dockAt(w, who, "core-0", w.systems["core-0"].State.Stations[0].ID)
	}

	// Orders: one waiting, and one the other player traded with.
	do(t, w, id, order("sell", 10, 20, ""))
	do(t, w, "p-other", order("buy", 10, 5, ""))
	do(t, w, id, order("buy", 3, 5, ""))
	// A contract each way, both accepted with collateral.
	contract := func(issuer, worker, title string) {
		do(t, w, issuer, `{"type":"CREATE_CONTRACT","kind":"escort","targetSystemId":"cluster-vela-0","rewardCredits":400,"collateralCredits":100,"title":"`+title+`"}`)
		do(t, w, worker, fmt.Sprintf(`{"type":"ACCEPT_CONTRACT","contractId":%q}`, w.contracts[len(w.contracts)-1].ID))
	}
	contract(id, "p-other", "Zorblax needs help")
	contract("p-other", id, "Help Other")
	do(t, w, id, `{"type":"P2P_TRANSFER","targetCallsign":"Other","credits":50}`)
	do(t, w, id, `{"type":"MINT_BPC","name":"Zorblax plan","grid":{"2,2":"core","2,1":"reactor"}}`)

	station := catalog.SharedModularStructure{
		ModularStructure: catalog.ModularStructure{ID: "struct-z", Name: "Zorblax Base", SystemID: "core-0", HasMarket: true, HasJumpRelay: true,
			Storage: map[catalog.ResourceID]int{"ferrite": 9}, MarketTaxPercent: 5},
		OwnerID: id, OwnerCallsign: name, AccessMode: catalog.AccessPrivate, TollCredits: 70,
	}
	w.sharedStructures = append(w.sharedStructures, station)
	js, _ := json.Marshal(station.ModularStructure)
	_ = w.store.SaveSharedStructure(t.Context(), station, string(js))
	found := catalog.SystemDiscovery{SystemID: "cluster-vela-0", FirstChartedBy: name, FirstChartedAt: 1}
	w.discoveries[found.SystemID] = found
	_, _ = w.store.RecordDiscovery(t.Context(), found)
	w.landmarkState.Relays["cluster-vela-0"] = &relayRepair{Helpers: []catalog.RelayHelper{{ID: id, Name: name, Units: 3}}}
	w.saveLandmarksLocked()
	w.ensureSystem("cluster-vela-0").State.Wrecks = []catalog.WreckEntity{{ID: "wreck-1", Name: playerWreckName(name), Cargo: map[catalog.ResourceID]int{"ferrite": 1}}}
	w.saveSystemDeltaLocked(t.Context(), "cluster-vela-0")

	theirs, mine := say(t, w, id, "hi"), say(t, w, "p-other", "hello")
	do(t, w, "p-other", fmt.Sprintf(`{"type":"REPORT_CHAT","messageId":%q,"reason":"abuse"}`, theirs))
	do(t, w, id, fmt.Sprintf(`{"type":"REPORT_CHAT","messageId":%q,"reason":"spam"}`, mine))
	do(t, w, "p-other", `{"type":"BLOCK_PLAYER","playerId":"p-zorblax","on":true}`)
	w.FlushAll()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if n := len(traces(t, db)); n < 9 { // or the check at the end would prove little
		t.Fatalf("only %d tables mention them before: %v", n, traces(t, db))
	}

	before := other.Player.Credits
	if err := w.DeletePlayer(t.Context(), id, name); err != nil {
		t.Fatal(err)
	}
	// Other gets both collaterals, theirs back and the one forfeited to them. Their own contract is open again.
	if got := other.Player.Credits - before; got != 200 {
		t.Errorf("Other got %d cr from the contracts, want 200", got)
	}
	if len(w.contracts) != 1 || w.contracts[0].Status != "open" || w.contracts[0].AssigneeID != nil {
		t.Errorf("contracts left: %+v", w.contracts)
	}
	if len(w.orders) != 0 || w.HasPlayer(id) || len(w.bpcs) != 0 || other.blocks(id) {
		t.Errorf("left in the world: orders %v, blocked %v", w.orders, other.Blocked)
	}
	w.Step(1) // nothing in a running world needs them
	w.FlushAll()
	if left := traces(t, db); len(left) > 0 {
		t.Errorf("they are still in the database: %v", left)
	}

	// The same after a restart, with the station open to all and the callsign free.
	w2, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(w2.sharedStructures) != 1 {
		t.Fatalf("stations: %v", w2.sharedStructures)
	}
	s := w2.sharedStructures[0]
	if s.OwnerID != catalog.NPCs.Settlers.ID || s.OwnerCallsign != "Free Settlers" || s.Name != npcName(s.ID) || s.AccessMode != catalog.AccessPublic || s.TollCredits != 40 || s.MarketTaxPercent != 0 || len(s.Storage) != 0 {
		t.Errorf("station after the deletion: %+v", s)
	}
	if d := w2.discoveries["cluster-vela-0"].FirstChartedBy; d != store.FormerPilot {
		t.Errorf("first charted by %q", d)
	}
	reports, err := w2.ChatReports(t.Context())
	if err != nil || len(reports) != 1 || reports[0].ReportedCallsign != "Other" || reports[0].ReporterCallsign != store.FormerPilot {
		t.Errorf("reports: %+v, %v", reports, err)
	}
	join(t, w2, st, "p-new", name)
	w2.WaitForSaves()

	// Again, for one who is not in the world: harmless.
	if err := w2.DeletePlayer(t.Context(), id, name); err != nil {
		t.Errorf("deleting twice: %v", err)
	}
}

// traces lists the tables with a row that names Zorblax.
func traces(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var tables []string
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		tables = append(tables, n)
	}
	_ = rows.Close()
	var found []string
	for _, table := range tables {
		rows, err := db.Query("SELECT * FROM " + table)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ToLower(fmt.Sprint(vals)), "zorblax") {
				found = append(found, table)
				break
			}
		}
		_ = rows.Close()
	}
	return found
}

func TestReportBlockAndMute(t *testing.T) {
	st := storetest.Open(t)
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.WaitForSaves)
	join(t, w, st, "rude", "Rude")
	calm := join(t, w, st, "calm", "Calm")
	for id := range w.players {
		w.SetPlayerOnline(id, true)
	}
	heard := map[string]bool{}
	w.SetBroadcast(func(ev BroadcastEvent) {
		if ev.Type == "chat" {
			heard = ev.Recipients
		}
	})

	id := say(t, w, "rude", "something nasty")
	if !heard["calm"] || !heard["rude"] {
		t.Fatalf("heard by %v", heard)
	}
	report := func(who, msg, reason string) *CmdError {
		return w.Dispatch(who, json.RawMessage(fmt.Sprintf(`{"type":"REPORT_CHAT","messageId":%q,"reason":%q}`, msg, reason)))
	}
	for range 2 { // the second is ignored
		if err := report("calm", id, "abuse"); err != nil {
			t.Fatal(err)
		}
	}
	for what, err := range map[string]*CmdError{
		"own message": report("rude", id, "abuse"), "no such message": report("calm", "chat-0", "abuse"), "bad reason": report("calm", id, "nope"),
	} {
		if err == nil {
			t.Errorf("accepted a report of: %s", what)
		}
	}
	// A message in another system's channel cannot be read, so it cannot be reported.
	do(t, w, "rude", `{"type":"SEND_CHAT","channel":"system","text":"local"}`)
	local := w.chat[len(w.chat)-1].ID
	calm.CurrentSystemID = "cluster-vela-0"
	if report("calm", local, "spam") == nil {
		t.Error("reported a message from another system")
	}
	calm.CurrentSystemID = "core-0"
	for range reportBurst - 2 {
		_ = report("calm", local, "spam")
	}
	if err := report("calm", local, "spam"); err == nil || err.Code != "RATE_LIMITED" {
		t.Errorf("a flood of reports: %v", err)
	}
	reports, err := w.ChatReports(t.Context())
	if err != nil || len(reports) != 2 {
		t.Fatalf("reports: %+v, %v", reports, err)
	}
	if r := reports[1]; r.Text != "something nasty" || r.ReportedCallsign != "Rude" || r.ReporterCallsign != "Calm" || r.Reason != "abuse" {
		t.Errorf("report: %+v", r)
	}

	do(t, w, "calm", `{"type":"BLOCK_PLAYER","playerId":"rude","on":true}`)
	say(t, w, "rude", "again")
	if heard["calm"] || !heard["rude"] {
		t.Errorf("after blocking, heard by %v", heard)
	}
	refuse(t, w, "calm", `{"type":"BLOCK_PLAYER","playerId":"calm","on":true}`)
	refuse(t, w, "calm", `{"type":"BLOCK_PLAYER","playerId":"nobody","on":true}`)
	if snap, _ := w.BuildSnapshot("calm"); len(snap.Multiplayer.Blocked) != 1 || snap.Multiplayer.Blocked[0].Callsign != "Rude" {
		t.Errorf("blocked: %+v", snap.Multiplayer.Blocked)
	}

	if _, err := w.Mute("rude", 24); err != nil {
		t.Fatal(err)
	}
	refuse(t, w, "rude", `{"type":"SEND_CHAT","channel":"global","text":"let me talk"}`)
	if _, err := w.Mute("rude", MaxMuteHours+1); !errors.Is(err, ErrInvalidMute) {
		t.Errorf("a mute of over a year: %v", err)
	}
	if _, err := w.RemoveChat(id); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RemoveChat(id); !errors.Is(err, ErrChatNotFound) {
		t.Errorf("removing it twice: %v", err)
	}

	// All of it outlasts a restart.
	w.FlushAll()
	w2, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w2.WaitForSaves)
	refuse(t, w2, "rude", `{"type":"SEND_CHAT","channel":"global","text":"let me talk"}`)
	if !w2.players["calm"].blocks("rude") {
		t.Error("the block is gone after a restart")
	}
	for _, m := range w2.chat {
		if m.ID == id {
			t.Error("the removed message is back after a restart")
		}
	}
	if _, err := w2.Mute("Rude", 0); err != nil {
		t.Fatal(err)
	}
	say(t, w2, "rude", "sorry")
	do(t, w2, "calm", `{"type":"BLOCK_PLAYER","playerId":"rude","on":false}`)
	if w2.players["calm"].blocks("rude") {
		t.Error("still blocked")
	}
}
