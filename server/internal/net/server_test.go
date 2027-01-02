package net

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

func TestHTTPAndWebSocketGateway(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 10, st)
	if err != nil {
		t.Fatalf("world: %v", err)
	}
	srv := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Check /healthz
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("healthz failed: %v %v", resp, err)
	}
	_ = resp.Body.Close()

	// Guest auth
	ar, err := http.Post(ts.URL+"/api/auth/guest", "application/json", bytes.NewBufferString(`{"callsign":"Nav_One"}`))
	if err != nil || ar.StatusCode != 201 {
		t.Fatalf("guest auth failed: %v %v", ar, err)
	}
	var authBody struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(ar.Body).Decode(&authBody)
	_ = ar.Body.Close()

	// Start tick loop
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.StartTickLoop(ctx)

	// Connect WS
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws?p=2&token=" + authBody.Token
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("welcome read: %v", err)
	}
	var env Envelope
	if json.Unmarshal(msg, &env) != nil || env.Type != "welcome" {
		t.Fatalf("expected welcome envelope, got %s", string(msg))
	}

	// Send ping
	_ = conn.WriteJSON(map[string]interface{}{
		"v": 1, "type": "ping", "seq": 1, "ts": time.Now().UnixMilli(),
		"payload": map[string]int64{"clientTimeMs": 12345},
	})
	gotPong := false
	for i := 0; i < 15; i++ {
		_, m, rerr := conn.ReadMessage()
		if rerr != nil {
			break
		}
		var e Envelope
		if json.Unmarshal(m, &e) == nil && e.Type == "pong" {
			gotPong = true
			break
		}
	}
	if !gotPong {
		t.Fatalf("did not receive pong over WS")
	}
}

// Regression: a system-channel message used to deadlock the world mutex.
func TestSystemChatIsDeliveredAndServerStaysLive(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 10, st)
	if err != nil {
		t.Fatalf("world: %v", err)
	}
	srv := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	dial := func(callsign string) *websocket.Conn {
		resp, err := http.Post(ts.URL+"/api/auth/register", "application/json", strings.NewReader(`{"callsign":"`+callsign+`","password":"secret-1","rulesAccepted":1}`))
		if err != nil {
			t.Fatalf("guest auth: %v", err)
		}
		defer resp.Body.Close()
		var body struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws?p=2&token="+body.Token, nil)
		if err != nil {
			t.Fatalf("ws dial: %v", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		return conn
	}
	await := func(conn *websocket.Conn, want string) {
		t.Helper()
		for {
			_, m, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("waiting for %q: %v", want, err)
			}
			var e Envelope
			if json.Unmarshal(m, &e) == nil && e.Type == want {
				return
			}
		}
	}

	sender, listener := dial("Sender"), dial("Listener")
	defer sender.Close()
	defer listener.Close()
	await(sender, "welcome")
	await(listener, "welcome")

	_ = sender.WriteJSON(map[string]interface{}{
		"v": 1, "type": "cmd",
		"payload": map[string]interface{}{
			"clientSeq": 1,
			"command":   map[string]string{"type": "SEND_CHAT", "channel": "system", "text": "hello"},
		},
	})
	await(sender, "chat")
	await(listener, "chat")

	// World must still accept ticks and serve snapshots.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.StartTickLoop(ctx)
	await(listener, "snapshot")
}

// One pilot on two devices, with another planet open on each.
func TestTwoDevicesOnTwoPlanets(t *testing.T) {
	srv, call := gateway(t)
	_, token := call("/api/auth/guest", `{"callsign":"Twice"}`, "")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	dial := func() *websocket.Conn {
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws?p=2&token="+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		return conn
	}
	view := func(conn *websocket.Conn, planet string) {
		_ = conn.WriteJSON(map[string]any{"v": 1, "type": "cmd", "payload": map[string]any{"command": map[string]string{"type": "VIEW_PLANET", "planetId": planet}}})
	}
	// next is the planet of the next message about one.
	next := func(conn *websocket.Conn) string {
		t.Helper()
		for {
			var e Envelope
			if err := conn.ReadJSON(&e); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(e.Type, "surface") {
				var p struct{ PlanetID string }
				_ = json.Unmarshal(e.Payload, &p)
				return e.Type + " " + p.PlanetID
			}
		}
	}
	one, two := dial(), dial()
	defer one.Close()
	view(one, "core-0-p0")
	if got := next(one); got != "surface core-0-p0" {
		t.Fatal(got)
	}
	view(two, "core-0-p1")
	if got := next(two); got != "surface core-0-p1" {
		t.Fatal(got)
	}
	_ = two.Close()
	// Had the first been sent the other planet, that would come before this.
	view(one, "core-0-p0")
	if got := next(one); got != "surface core-0-p0" {
		t.Fatal(got)
	}
}

func TestGuestCallsignCannotBeTakenOver(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 10, st)
	if err != nil {
		t.Fatalf("world: %v", err)
	}
	h := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil).Handler()

	guest := func(callsign, token string) (int, map[string]string) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/guest", strings.NewReader(`{"callsign":"`+callsign+`"}`))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		body := map[string]string{}
		_ = json.NewDecoder(rec.Body).Decode(&body)
		return rec.Code, body
	}

	code, victim := guest("Victim", "")
	if code != http.StatusCreated {
		t.Fatalf("create guest: %d %v", code, victim)
	}
	_, other := guest("Other", "")

	for name, tok := range map[string]string{"no token": "", "garbage token": "x.y", "another player's token": other["token"]} {
		for _, cs := range []string{"Victim", "vICTIM"} {
			if code, body := guest(cs, tok); code != http.StatusConflict || body["token"] != "" {
				t.Fatalf("%s as %s: got %d %v, want 409 and no token", name, cs, code, body)
			}
		}
	}
	if code, body := guest("Victim", victim["token"]); code != http.StatusCreated || body["playerId"] != victim["playerId"] {
		t.Fatalf("owner resume: got %d %v", code, body)
	}
}

func TestAppsCanSignInAndCompress(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 10, st)
	if err != nil {
		t.Fatalf("world: %v", err)
	}
	authSvc := auth.NewService("test-secret-0123456789")
	ts := httptest.NewServer(NewServer(w, st, authSvc, "Test Shard", "https://site.example", nil).Handler())
	defer ts.Close()

	post := func(path, body, token, origin string) (*http.Response, map[string]string) {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out := map[string]string{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}

	resp, guest := post("/api/auth/guest", `{"callsign":"Phone"}`, "", "https://localhost")
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "https://localhost" {
		t.Fatalf("the app is not allowed to sign in: %q", got)
	}
	if resp, _ := post("/api/auth/guest", `{"callsign":"Evil"}`, "", "https://evil.example"); resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("other websites must not be allowed")
	}

	// A guest keeps their pilot when creating an account, but only under their own callsign.
	if _, out := post("/api/auth/register", `{"callsign":"Someone","password":"secret-1"}`, guest["token"], ""); out["playerId"] == guest["playerId"] {
		t.Fatal("a guest was upgraded under another callsign")
	}
	if _, out := post("/api/auth/register", `{"callsign":"phone","password":"secret-1"}`, guest["token"], ""); out["playerId"] != guest["playerId"] || out["callsign"] != "Phone" {
		t.Fatalf("guest upgrade: %v", out)
	}
	_, in := post("/api/auth/login", `{"callsign":"Phone","password":"secret-1"}`, "", "")
	if in["playerId"] != guest["playerId"] {
		t.Fatalf("login after upgrade: %v", in)
	}

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws?p=2&token="
	dialer := websocket.Dialer{EnableCompression: true}
	for query, want := range map[string]bool{"": false, "&z=1": true} {
		conn, resp, err := dialer.Dial(wsURL+in["token"]+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(resp.Header.Get("Sec-WebSocket-Extensions"), "permessage-deflate"); got != want {
			t.Fatalf("compression with %q: %v, want %v", query, got, want)
		}
		if _, data, err := conn.ReadMessage(); err != nil || !strings.Contains(string(data), `"type":"welcome"`) {
			t.Fatalf("welcome with %q: %v", query, err)
		}
		_ = conn.Close()
	}

	// A client that makes this version of the map is not sent it.
	for query, want := range map[string]bool{"": true, "&map=0": true, fmt.Sprintf("&map=%d", universe.MapVersion): false} {
		conn, _, err := dialer.Dial(wsURL+in["token"]+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, data, err := conn.ReadMessage(); err != nil || strings.Contains(string(data), `"knownStars"`) != want {
			t.Fatalf("map with %q: %v, want sent %v", query, err, want)
		}
		_ = conn.Close()
	}

	for name, token := range map[string]string{"forged": "x.y", "unknown player": authSvc.IssueToken("p-gone", "Gone", 0, time.Now())} {
		conn, _, err := dialer.Dial(wsURL+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := conn.ReadMessage(); !websocket.IsCloseError(err, closeSignInAgain) {
			t.Fatalf("%s login: got %v, want close code %d", name, err, closeSignInAgain)
		}
		_ = conn.Close()
	}
}
