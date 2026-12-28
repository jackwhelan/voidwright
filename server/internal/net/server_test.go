package net

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func TestHTTPAndWebSocketGateway(t *testing.T) {
	st, err := store.OpenSQLite(filepath.Join(t.TempDir(), "gw.db"))
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	defer st.Close()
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
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws?token=" + authBody.Token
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
