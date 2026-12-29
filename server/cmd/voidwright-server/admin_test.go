package main

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/auth"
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
