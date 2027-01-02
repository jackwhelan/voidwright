package net

import (
	"strings"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/sim"
)

// closing returns the code and reason a connection is closed with.
func (a *accounts) closing(query string) *websocket.CloseError {
	a.Helper()
	_, _, err := a.dial(query).ReadMessage()
	closed, _ := err.(*websocket.CloseError)
	if closed == nil {
		a.Fatalf("not closed but %v", err)
	}
	return closed
}

func TestFullServerTurnsPilotsAway(t *testing.T) {
	a := newAccounts(t)
	join := func(name string) string {
		return a.post("/api/auth/guest", "", 201, map[string]any{"callsign": name})["token"].(string)
	}
	first, second := join("First"), join("Second")
	a.srv.SetMaxPlayers(1)
	if a.welcome(first) == nil {
		t.Fatal("no place for the first")
	}
	got := a.post("/api/auth/guest", "", 503, map[string]any{"callsign": "Third"})["error"]
	if got != fullNotice {
		t.Errorf("a new guest reads %q", got)
	}
	a.post("/api/auth/register", "", 503, map[string]any{"callsign": "Third", "password": "secret-12"})
	// A password for the guest who is here makes no new pilot, but signs them in again.
	first = a.post("/api/auth/register", first, 201, map[string]any{"callsign": "First", "password": "secret-12"})["token"].(string)
	if a.welcome(first) == nil {
		t.Fatal("no place for the first any more")
	}

	// Away for long, so that no place is kept for them.
	kept := sim.KeepsPlace
	sim.KeepsPlace = 0
	defer func() { sim.KeepsPlace = kept }()
	if c := a.closing(second); c.Code != closeFull || c.Text != fullNotice {
		t.Errorf("closed with %v", c)
	}
	a.srv.SetMaxPlayers(0)
	if a.welcome(second) == nil {
		t.Error("turned away without a limit")
	}
}

func TestOldClientsAreToldToUpdate(t *testing.T) {
	a := newAccounts(t)
	token := a.post("/api/auth/guest", "", 201, map[string]any{"callsign": "First"})["token"].(string)
	if a.welcome(token) == nil {
		t.Error("an app from before versions can no longer play")
	}
	a.srv.minClient = 2
	// Apps from before versions only know the code for a ban, and show its reason.
	if c := a.closing(token); c.Code != closeBanned || !strings.HasPrefix(c.Text, "Update the game") {
		t.Errorf("an old app is closed with %v", c)
	}
	if c := a.closing(token + "&p=1"); c.Code != closeUpdate || c.Text != updateNotice {
		t.Errorf("a newer one is closed with %v", c)
	}
	if a.welcome(token+"&p=2") == nil {
		t.Error("the newest is refused")
	}
}
