package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/net"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func TestGiveCredits(t *testing.T) {
	const secret = "test-secret-0123456789"
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := w.RegisterNewPlayer("p1", "Ace")
	w.AcceptRules("p1", catalog.Rules.ConductVersion)
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p1", Callsign: "Ace", CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	svc := auth.NewService(secret)
	ts := httptest.NewServer(net.NewServer(w, st, svc, "Test", "*", nil).Handler())
	defer ts.Close()

	run := func(secret string, args ...string) (string, error) {
		var out bytes.Buffer
		err := runCommand(append([]string{"give-credits"}, args...), ts.URL, secret, &out)
		return out.String(), err
	}
	// New players start with 120 cr.
	if out, err := run(secret, "aCE", "5000"); err != nil || !strings.Contains(out, "to Ace. New balance: 5120 cr") {
		t.Fatalf("grant = %q, %v", out, err)
	}
	for name, args := range map[string][]string{
		"unknown player": {"Nobody", "5"}, "zero": {"Ace", "0"}, "negative": {"Ace", "-5"},
		"too much": {"Ace", "1000000001"}, "fraction": {"Ace", "1.5"}, "missing amount": {"Ace"},
	} {
		if out, err := run(secret, args...); err == nil {
			t.Errorf("%s: accepted: %s", name, out)
		}
	}
	report := func(secret string, args ...string) (string, error) {
		var out bytes.Buffer
		err := runCommand(append([]string{"economy-report"}, args...), ts.URL, secret, &out)
		return out.String(), err
	}
	if out, err := report(secret); err != nil || !strings.Contains(out, "Operator grants  5,000") {
		t.Errorf("economy report = %q, %v", out, err)
	}
	for _, days := range []string{"0", "91", "x"} {
		if out, err := report(secret, days); err == nil {
			t.Errorf("report for %s days: %s", days, out)
		}
	}
	if _, err := report("another-secret-0123456789"); err == nil {
		t.Error("gave the economy report to a caller with the wrong secret")
	}
	if _, err := run("another-secret-0123456789", "Ace", "5"); err == nil {
		t.Error("accepted a request signed with the wrong secret")
	}

	other := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := runCommand(args, ts.URL, secret, &out)
		return out.String(), err
	}
	for _, c := range []struct {
		want string
		args []string
	}{ // in order, as the second fills the hold
		{"Ace got 5 Ferrite Ore.", []string{"give-item", "ace", "ferrite", "5"}},
		{"warehouse at Cradle Prime", []string{"give-item", "Ace", "SILICATE", "900"}},
		{"Ace now sees the whole map.", []string{"reveal-map", "ace"}},
		{"railgun_t4", []string{"list-items", "railgun"}},
		{"Ace now jumps instantly", []string{"instant-jump", "Ace", "on"}},
		{"Ace now jumps as normal.", []string{"instant-jump", "Ace", "off"}},
		{"The exchange buys up to 12,000 cr from each player, refilling by 3,000 an hour: 50% of normal, fixed by an operator.", []string{"exchange-allowance", "50"}},
		{"50% of normal, fixed by an operator.", []string{"economy-report"}},
		{"50% of normal, adjusted automatically.", []string{"exchange-allowance", "auto"}},
	} {
		if out, err := other(c.args...); err != nil || !strings.Contains(out, c.want) {
			t.Errorf("%v = %q, %v", c.args, out, err)
		}
	}
	for _, args := range [][]string{{"give-item", "Ace", "nothing"}, {"give-item", "Nobody", "ferrite"}, {"give-item", "Ace", "meridian", "2"},
		{"give-item", "Ace", "ferrite", "0"}, {"give-item", "Ace", "ferrite", "1000001"}, {"give-item", "Ace"}, {"reveal-map", "Nobody"}, {"reveal-map", "Ace", "maybe"}, {"exchange-allowance", "49"}, {"exchange-allowance", "201"}, {"exchange-allowance", "0"}, {"exchange-allowance"}, {"list-items", "zzz"}} {
		if out, err := other(args...); err == nil {
			t.Errorf("%v: accepted: %s", args, out)
		}
	}

	js, _ = w.RegisterNewPlayer("p2", "Rude")
	w.AcceptRules("p2", catalog.Rules.ConductVersion)
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p2", Callsign: "Rude", CurrentSystemID: "core-0", StateJSON: js}); err != nil {
		t.Fatal(err)
	}
	if out, err := other("chat-reports"); err != nil || !strings.Contains(out, "No open reports") {
		t.Errorf("chat-reports = %q, %v", out, err)
	}
	if err := w.Dispatch("p2", []byte(`{"type":"SEND_CHAT","channel":"global","text":"rubbish\u001b[2J"}`)); err != nil {
		t.Fatal(err)
	}
	var message string
	_ = w.WithSnapshot("p1", false, func(s *catalog.SimStateSnapshot) { message = s.Multiplayer.Chat[0].ID })
	if err := w.Dispatch("p1", []byte(`{"type":"REPORT_CHAT","reason":"abuse","messageId":"`+message+`"}`)); err != nil {
		t.Fatal(err)
	}
	// What a player wrote is quoted, so that it cannot control the operator's terminal.
	if out, err := other("chat-reports"); err != nil || !strings.Contains(out, `Rude, message in global chat: "rubbish\x1b[2J"`) || !strings.Contains(out, "abuse, reported by Ace") {
		t.Errorf("chat-reports = %q, %v", out, err)
	}
	for _, c := range []struct {
		want string
		args []string
	}{
		{"Rude cannot chat for 1 hour.", []string{"mute", "rude", "1"}},
		{"Rude can chat again.", []string{"mute", "rude", "off"}},
		{"Rude is banned for 1 hour.", []string{"ban", "rude", "1", "spam", "and", "more"}},
		{"Rude is banned for good.", []string{"ban", "rude", "forever"}},
		{"Rude can play again.", []string{"ban", "rude", "off"}},
		{"Chat is closed for everyone.", []string{"chat", "off"}},
		{"Chat is open.", []string{"chat", "on"}},
		{"Removed the message from Rude.", []string{"remove-chat", message, "because", "it", "is", "rude"}},
		{"Deleted Rude and everything they had.", []string{"delete-account", "rude", "yes"}},
	} {
		if out, err := other(c.args...); err != nil || !strings.Contains(out, c.want) {
			t.Errorf("%v = %q, %v", c.args, out, err)
		}
	}
	for _, args := range [][]string{{"mute", "Ace"}, {"mute", "Ace", "0"}, {"mute", "Ace", "9000"}, {"mute", "Nobody", "1"}, {"remove-chat", "chat-0"}, {"ban", "Ace"}, {"ban", "Ace", "0"}, {"ban", "Nobody", "off"}, {"chat"}, {"chat", "maybe"},
		{"close-report", "report-0"}, {"rename-station", "nope"}, {"rename-contract", "nope"}, {"rename-pilot", "Nobody"},
		{"delete-account", "Ace"}, {"delete-account", "Ace", "no"}, {"delete-account", "Rude", "yes"}} {
		if out, err := other(args...); err == nil {
			t.Errorf("%v: accepted: %s", args, out)
		}
	}

	// A restart must keep the grant, and nothing refused may have been applied.
	w2, err := sim.NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if _, balance, err := w2.GrantCredits("Ace", 1); err != nil || balance != 5121 {
		t.Fatalf("balance after restart = %d (%v), want 5121", balance, err)
	}
}

func TestSimulateEconomyCommand(t *testing.T) {
	var out bytes.Buffer
	if err := runCommand([]string{"simulate-economy", "2", "1"}, "", "", &out); err != nil || !strings.Contains(out.String(), "2 players for 1 days") {
		t.Fatalf("simulate = %q, %v", out.String(), err)
	}
}

func TestDocsListEveryItem(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/DEPLOYMENT.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range catalog.Items() {
		if row := "| " + it.Name + " | `" + it.ID + "` |"; !strings.Contains(string(doc), row) {
			t.Errorf("docs/DEPLOYMENT.md needs the row %s", row)
		}
	}
}
