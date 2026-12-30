package net

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

func gateway(t *testing.T) (*Server, func(path, body, token string) (int, string)) {
	t.Helper()
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 10, st)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil)
	return srv, func(path, body, token string) (int, string) {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, r)
		_, tok, _ := strings.Cut(rec.Body.String(), `"token":"`)
		tok, _, _ = strings.Cut(tok, `"`)
		return rec.Code, tok
	}
}

func TestRefusedSignUpLeavesNoPlayer(t *testing.T) {
	srv, post := gateway(t)
	if code, _ := post("/api/auth/register", `{"callsign":"Ann","password":"secret1"}`, ""); code != 201 {
		t.Fatalf("register: %d", code)
	}
	if code, _ := post("/api/auth/register", `{"callsign":"ann","password":"secret2"}`, ""); code != 409 {
		t.Fatalf("second register: %d", code)
	}
	if n := srv.world.PlayerCount(); n != 1 {
		t.Fatalf("%d players in the world, want 1", n)
	}
}

func TestSignUpRules(t *testing.T) {
	_, post := gateway(t)
	_, guest := post("/api/auth/guest", `{"callsign":"Bo"}`, "")
	if code, _ := post("/api/auth/register", `{"callsign":"Bo","password":"`+strings.Repeat("x", 73)+`"}`, guest); code != 400 {
		t.Errorf("73 byte password: %d", code)
	}
	code, tok := post("/api/auth/register", `{"callsign":"Bo","password":"secret1"}`, guest)
	if code != 201 {
		t.Fatalf("guest sets a password: %d", code)
	}
	if code, _ := post("/api/auth/register", `{"callsign":"Bo","password":"stolen1"}`, tok); code != 409 {
		t.Errorf("a session replaced the password: %d", code)
	}
	if code, _ := post("/api/auth/login", `{"callsign":"Bo","password":"secret1"}`, ""); code != 200 {
		t.Errorf("the first password stopped working: %d", code)
	}
}

func TestSignInAttemptsAreLimited(t *testing.T) {
	_, post := gateway(t)
	post("/api/auth/register", `{"callsign":"Cy","password":"secret1"}`, "")
	for range 100 {
		if code, _ := post("/api/auth/login", `{"callsign":"Cy","password":"guess12"}`, ""); code == http.StatusTooManyRequests {
			return
		}
	}
	t.Error("100 passwords were tried in a row")
}

func TestAddressOf(t *testing.T) {
	for _, c := range []struct{ remote, forwarded, want string }{
		{"203.0.113.9:1234", "", "203.0.113.9"},
		{"203.0.113.9:1234", "198.51.100.1", "203.0.113.9"}, // not our proxy, so not believed
		{"172.18.0.1:1234", "6.6.6.6, 198.51.100.1", "198.51.100.1"},
		{"127.0.0.1:1234", "", "127.0.0.1"},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.RemoteAddr = c.remote
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := addressOf(r); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestSilentConnectionsAreClosed(t *testing.T) {
	defer func(d time.Duration) { idleTimeout = d }(idleTimeout)
	idleTimeout = 300 * time.Millisecond
	srv, post := gateway(t)
	_, tok := post("/api/auth/guest", `{"callsign":"Di"}`, "")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	dial := func() *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws?token="+tok, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	online := func(want int) bool {
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if srv.world.GetOnlineCount() == want {
				return true
			}
		}
		return false
	}

	// Reading is what answers pings, as every browser does by itself.
	alive := dial()
	go func() {
		for {
			if _, _, err := alive.ReadMessage(); err != nil {
				return
			}
		}
	}()
	if !online(1) {
		t.Fatal("never came online")
	}
	time.Sleep(4 * idleTimeout)
	if !online(1) || srv.world.GetOnlineCount() != 1 {
		t.Fatal("a live connection was closed")
	}
	_ = alive.Close()
	if !online(0) {
		t.Fatal("still online after leaving")
	}

	dial() // never reads, like a phone that lost its signal
	online(1)
	if !online(0) {
		t.Error("a dead connection stayed online")
	}
}

// A guest's login is all they have, so it must survive a save that cannot be read.
func TestUnreadablePilotKeepsTheirLogin(t *testing.T) {
	srv, post := gateway(t)
	_, tok := post("/api/auth/guest", `{"callsign":"Eve"}`, "")
	pid, _, _ := srv.authSvc.VerifyToken(tok)
	srv.world.DropNewPlayer(pid)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	for token, want := range map[string]int{tok: websocket.CloseTryAgainLater, "nonsense": closeSignInAgain} {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws?token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = c.ReadMessage()
		if !websocket.IsCloseError(err, want) {
			t.Errorf("closed with %v, want %d", err, want)
		}
		_ = c.Close()
	}
}
