package net

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// Snapshots, commands, queries and disconnects all overlap on a live server.
// Unsynchronised access here kills the process: the runtime aborts on concurrent
// map use, and sending to a departed client's closed channel panics.
func TestConcurrentSnapshotsCommandsAndDisconnects(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 20, st)
	if err != nil {
		t.Fatalf("world: %v", err)
	}
	srv := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	var clients, ticker sync.WaitGroup
	stop := make(chan struct{})
	ticker.Add(1)
	go func() {
		defer ticker.Done()
		for {
			select {
			case <-stop:
				return
			default:
				w.Step(0.05)
				srv.BroadcastSnapshots()
			}
		}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for i := 0; i < 6; i++ {
		clients.Add(1)
		go func() {
			defer clients.Done()
			resp, err := http.Post(ts.URL+"/api/auth/guest", "application/json", strings.NewReader(fmt.Sprintf(`{"callsign":"Stress_%d"}`, i)))
			if err != nil {
				t.Errorf("auth: %v", err)
				return
			}
			var body struct {
				Token string `json:"token"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)
			_ = resp.Body.Close()
			for time.Now().Before(deadline) {
				conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws?token="+body.Token+fmt.Sprintf("&d=%d&z=%d", i%2, i/2%2), nil)
				if err != nil {
					t.Errorf("dial: %v", err)
					return
				}
				for _, msg := range []string{
					`{"v":1,"type":"cmd","payload":{"command":{"type":"SCAN_DEEP_SPACE"}}}`,
					`{"v":1,"type":"cmd","payload":{"command":{"type":"MINE","targetId":"core-0-ast0"}}}`,
					`{"v":1,"type":"cmd","payload":{"command":{"type":"SEND_CHAT","channel":"system","text":"hi"}}}`,
					`{"v":1,"type":"query","payload":{"topic":"contracts"}}`,
				} {
					_ = conn.WriteMessage(websocket.TextMessage, []byte(msg))
				}
				_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
				for n := 0; n < 5; n++ {
					if _, _, err := conn.ReadMessage(); err != nil {
						t.Errorf("read: %v", err)
						break
					}
				}
				_ = conn.Close()
			}
		}()
	}
	clients.Wait()
	close(stop)
	ticker.Wait()
}

func TestGameTimeCatchesUpAfterADelay(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil)
	simTime := func(hold time.Duration) (now float64) {
		if err := w.WithSnapshot("p", false, func(s *catalog.SimStateSnapshot) {
			now = s.SimTime
			time.Sleep(hold) // the world cannot step meanwhile
		}); err != nil {
			t.Fatal(err)
		}
		return now
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.StartTickLoop(ctx)
	time.Sleep(100 * time.Millisecond)
	start, from := time.Now(), simTime(0)
	for range 4 {
		simTime(150 * time.Millisecond)
		time.Sleep(250 * time.Millisecond)
	}
	if real, game := time.Since(start).Seconds(), simTime(0)-from; game < real-0.2 || game > real+0.2 {
		t.Fatalf("%.2f seconds passed in the game in %.2f", game, real)
	}
}
