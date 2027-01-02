package net

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/sim"
)

func TestBannedPilotIsShutOut(t *testing.T) {
	srv, post := gateway(t)
	srv.signIns = auth.NewTokenBucket(1000, 1000)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	_, tok := post("/api/auth/register", `{"callsign":"Rude","password":"secret-1"}`, "")
	dial := func() *websocket.Conn {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws?p=2&token="+tok, nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
		return c
	}
	closedWith := func(c *websocket.Conn) error {
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return err
			}
		}
	}
	conn := dial()
	defer conn.Close()
	if _, _, err := conn.ReadMessage(); err != nil { // the welcome
		t.Fatal(err)
	}
	admin := srv.authSvc.IssueAdminToken(time.Now())
	reason := strings.Repeat("ü", 60)
	if code, _ := post("/api/admin/ban", `{"callsign":"rude","hours":24,"reason":"`+reason+`"}`, tok); code != 403 {
		t.Errorf("a player banned someone: %d", code)
	}
	if code, _ := post("/api/admin/ban", `{"callsign":"rude","hours":24,"reason":"`+reason+`"}`, admin); code != 200 {
		t.Fatalf("ban: %d", code)
	}
	again := dial()
	defer again.Close()
	for what, c := range map[string]*websocket.Conn{"open game": conn, "new connection": again} {
		if err := closedWith(c); !websocket.IsCloseError(err, closeBanned) || !strings.Contains(err.Error(), "banned for another 24 hours. Reason: ü") {
			t.Errorf("%s closed with %v", what, err)
		}
	}
	if code, _ := post("/api/auth/login", `{"callsign":"Rude","password":"secret-1"}`, ""); code != 403 {
		t.Errorf("login: %d", code)
	}
	if code, _ := post("/api/auth/login", `{"callsign":"Rude","password":"wrong11"}`, ""); code != 401 {
		t.Errorf("login with a wrong password: %d", code)
	}
	if code, _ := post("/api/admin/ban", `{"callsign":"rude","hours":0}`, admin); code != 200 {
		t.Fatalf("letting back in: %d", code)
	}
	if code, _ := post("/api/auth/login", `{"callsign":"Rude","password":"secret-1"}`, ""); code != 200 {
		t.Errorf("login after the ban: %d", code)
	}
}

func TestRenamedPilotChoosesAgain(t *testing.T) {
	srv, post := gateway(t)
	srv.signIns = auth.NewTokenBucket(1000, 1000)
	srv.world.SetTextRule(func(text string, _ sim.TextUse) string {
		if strings.Contains(text, "Bad") {
			return "No."
		}
		return ""
	})
	for _, path := range []string{"/api/auth/register", "/api/auth/guest"} {
		if code, _ := post(path, `{"callsign":"Bad","password":"secret-1"}`, ""); code != 400 {
			t.Errorf("a bad callsign at %s: %d", path, code)
		}
	}
	_, tok := post("/api/auth/register", `{"callsign":"Rude","password":"secret-1"}`, "")
	post("/api/auth/register", `{"callsign":"Other","password":"secret-1"}`, "")
	choose := func(name string, want int) string {
		t.Helper()
		code, tok := post("/api/auth/callsign", `{"callsign":"`+name+`"}`, tok)
		if code != want {
			t.Errorf("choosing %s: %d, want %d", name, code, want)
		}
		return tok
	}
	choose("Nice", 409) // nobody took theirs
	if code, _ := post("/api/admin/rename", `{"kind":"pilot","id":"Rude"}`, srv.authSvc.IssueAdminToken(time.Now())); code != 200 {
		t.Fatalf("rename: %d", code)
	}
	if code, _ := post("/api/auth/login", `{"callsign":"Rude","password":"secret-1"}`, ""); code != 200 {
		t.Errorf("signing in with the old callsign: %d", code)
	}
	if code, _ := post("/api/auth/register", `{"callsign":"Rude","password":"secret-2"}`, ""); code != 409 {
		t.Errorf("another took the old callsign: %d", code)
	}
	choose("Bad", 400)
	choose("Rude", 409)
	choose("Other", 409)
	if choose("Nice", 200) == "" {
		t.Error("no new login")
	}
	choose("Nicer", 409) // only once
	if code, _ := post("/api/auth/login", `{"callsign":"Nice","password":"secret-1"}`, ""); code != 200 {
		t.Errorf("signing in with the new callsign: %d", code)
	}
}
