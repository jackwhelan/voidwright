package net

import (
	"encoding/json"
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

func TestDeleteAccount(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 10, st)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil)
	srv.signIns = auth.NewTokenBucket(1000, 1000)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	post := func(path, body, token string) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	_, ace := post("/api/auth/register", `{"callsign":"Ace","password":"secret-1"}`, "")
	_, guest := post("/api/auth/guest", `{"callsign":"Guest"}`, "")
	aceToken, guestToken := ace["token"].(string), guest["token"].(string)

	for name, c := range map[string]struct {
		body, token string
		want        int
	}{
		"wrong password":                 {`{"callsign":"Ace","password":"nope99"}`, "", 401},
		"signed in, but no password":     {`{"callsign":"Ace"}`, aceToken, 401},
		"nobody":                         {`{"callsign":"Nobody","password":"secret-1"}`, "", 401},
		"a guest without their token":    {`{"callsign":"Guest"}`, "", 403},
		"a guest with another's token":   {`{"callsign":"Guest"}`, aceToken, 403},
		"a guest with a password, as if": {`{"callsign":"Guest","password":"secret-1"}`, "", 403},
	} {
		if code, out := post("/api/auth/delete", c.body, c.token); code != c.want {
			t.Errorf("%s: %d %v, want %d", name, code, out, c.want)
		}
	}
	if resp, err := http.Get(ts.URL + "/api/auth/delete"); err != nil || resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET: %v %v", resp, err)
	}
	if w.PlayerCount() != 2 {
		t.Fatalf("%d players after refused deletions", w.PlayerCount())
	}

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws?p=2&token="
	conn, _, err := websocket.DefaultDialer.Dial(wsURL+aceToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, _, err := conn.ReadMessage(); err != nil { // the welcome
		t.Fatal(err)
	}
	if code, out := post("/api/auth/delete", `{"callsign":"aCE","password":"secret-1"}`, ""); code != 200 {
		t.Fatalf("delete: %d %v", code, out)
	}
	for err = nil; err == nil; {
		_, _, err = conn.ReadMessage()
	}
	if !websocket.IsCloseError(err, closeSignInAgain) {
		t.Errorf("their open game closed with %v, want %d", err, closeSignInAgain)
	}
	if code, _ := post("/api/auth/login", `{"callsign":"Ace","password":"secret-1"}`, ""); code != 401 {
		t.Errorf("signing in afterwards: %d", code)
	}
	again, _, err := websocket.DefaultDialer.Dial(wsURL+aceToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if _, _, err := again.ReadMessage(); !websocket.IsCloseError(err, closeSignInAgain) {
		t.Errorf("the old token: %v", err)
	}
	if code, _ := post("/api/auth/delete", `{"callsign":"Guest"}`, guestToken); code != 200 {
		t.Errorf("a guest on their own device: %d", code)
	}
	// The callsign is free, and whoever takes it starts afresh.
	if code, out := post("/api/auth/register", `{"callsign":"Ace","password":"another-1"}`, ""); code != 201 || out["playerId"] == ace["playerId"] {
		t.Errorf("taking the callsign: %d %v", code, out)
	}
}
