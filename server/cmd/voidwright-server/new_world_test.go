package main

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/net"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// A world from an older map is never opened, and only the new-world command clears it.
func TestNewWorld(t *testing.T) {
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "old.db"))
	open := func() store.Store {
		st, err := configuredStore(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := open()
	if err := st.CreatePlayer(t.Context(), store.PlayerRecord{ID: "p1", Callsign: "Ace", CurrentSystemID: "core-0", StateJSON: "{}"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sim.NewWorld(42077, 20, st); !errors.Is(err, sim.ErrOldMap) {
		t.Fatalf("opened an old world: %v", err)
	}
	running, err := sim.NewWorld(42077, 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(net.NewServer(running, st, auth.NewService("test-secret-0123456789"), "Test", "*", nil).Handler())
	const nobody = "http://127.0.0.1:1"
	var out bytes.Buffer
	for _, try := range []struct {
		url  string
		args []string
	}{{nobody, []string{"new-world"}}, {nobody, []string{"new-world", "no"}}, {ts.URL, []string{"new-world", "yes"}}} {
		if err := runCommand(try.args, try.url, "", &out); err == nil {
			t.Errorf("%v on %s went ahead", try.args, try.url)
		}
	}
	ts.Close()
	if ps, err := st.ListPlayers(t.Context()); err != nil || len(ps) != 1 {
		t.Fatalf("a refused command left %d players, %v", len(ps), err)
	}
	_ = st.Close()

	if err := runCommand([]string{"new-world", "yes"}, nobody, "", &out); err != nil || !strings.Contains(out.String(), "Deleted 1 accounts") {
		t.Fatalf("%q, %v", out.String(), err)
	}
	for range 2 { // and it opens again after a restart
		st = open()
		w, err := sim.NewWorld(42077, 20, st)
		if err != nil {
			t.Fatal(err)
		}
		w.FlushAll()
		_ = st.Close()
	}
}
