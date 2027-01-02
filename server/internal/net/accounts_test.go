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
	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// accounts is a server with its requests and connections.
type accounts struct {
	*testing.T
	srv *Server
	st  store.Store
	url string
}

func newAccounts(t *testing.T) *accounts {
	t.Helper()
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 10, st)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test Shard", "*", nil)
	srv.signIns = auth.NewTokenBucket(1000, 1000)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &accounts{t, srv, st, ts.URL}
}

func (a *accounts) post(path, token string, want int, body map[string]any) map[string]any {
	a.Helper()
	js, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, a.url+path, strings.NewReader(string(js)))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != want {
		a.Errorf("%s %v: %d %v, want %d", path, body, resp.StatusCode, out, want)
	}
	return out
}

func (a *accounts) dial(token string) *websocket.Conn {
	a.Helper()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(a.url, "http")+"/ws?token="+token+"&p=2", nil)
	if err != nil {
		a.Fatal(err)
	}
	a.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	return conn
}

// welcome returns what a connection is welcomed with, or nil if it must sign in again.
func (a *accounts) welcome(token string) map[string]any {
	a.Helper()
	var env struct{ Payload map[string]any }
	if err := a.dial(token).ReadJSON(&env); err != nil {
		if !websocket.IsCloseError(err, closeSignInAgain) {
			a.Errorf("closed with %v", err)
		}
		return nil
	}
	return env.Payload
}

func TestNewPasswordEndsOlderSignIns(t *testing.T) {
	a := newAccounts(t)
	ace := a.post("/api/auth/register", "", 201, map[string]any{"callsign": "Ace", "password": "password-1"})
	old := ace["token"].(string)
	open := a.dial(old)
	if _, _, err := open.ReadMessage(); err != nil {
		t.Fatal(err)
	}

	a.post("/api/auth/password", old, 401, map[string]any{"callsign": "Ace", "password": "wrong-one", "newPassword": "password-2"})
	a.post("/api/auth/password", old, 400, map[string]any{"callsign": "Ace", "password": "password-1", "newPassword": "short"})
	if a.welcome(old) == nil {
		t.Fatal("a refused change signed them out")
	}
	next := a.post("/api/auth/password", "", 200, map[string]any{"callsign": "ace", "password": "password-1", "newPassword": "password-2"})
	if next["playerId"] != ace["playerId"] || next["recoveryCode"] == ace["recoveryCode"] {
		t.Errorf("changed: %v", next)
	}
	var err error
	for err == nil {
		_, _, err = open.ReadMessage()
	}
	if !websocket.IsCloseError(err, closeSignInAgain) {
		t.Errorf("the other device closed with %v", err)
	}
	if a.welcome(old) != nil {
		t.Error("the old sign-in still works")
	}
	a.post("/api/auth/export", old, 401, map[string]any{})
	if a.welcome(next["token"].(string)) == nil {
		t.Error("the new sign-in does not work")
	}
	a.post("/api/auth/login", "", 401, map[string]any{"callsign": "Ace", "password": "password-1"})
	a.post("/api/auth/login", "", 200, map[string]any{"callsign": "Ace", "password": "password-2"})

	// A restart remembers it.
	w, err := sim.NewWorld(42077, 10, a.st)
	if err != nil {
		t.Fatal(err)
	}
	if guest, epoch, known := w.SignInOf(ace["playerId"].(string)); guest || epoch != 1 || !known {
		t.Errorf("after a restart: %v %d %v", guest, epoch, known)
	}
}

func TestRecoveringAnAccount(t *testing.T) {
	a := newAccounts(t)
	first := a.post("/api/auth/register", "", 201, map[string]any{"callsign": "Ace", "password": "password-1"})
	code := first["recoveryCode"]
	recover := func(want int, callsign string, code any, password string) map[string]any {
		t.Helper()
		return a.post("/api/auth/recover", "", want, map[string]any{"callsign": callsign, "code": code, "newPassword": password})
	}
	a.post("/api/auth/guest", "", 201, map[string]any{"callsign": "Guest"})
	recover(401, "Guest", "", "password-2")
	recover(401, "Ace", "", "password-2")
	recover(401, "Ace", "0000-0000-0000-0000", "password-2")
	recover(401, "Nobody", code, "password-2")
	recover(400, "Ace", code, "short") // and the code still works

	second := recover(200, "Ace", strings.ToLower(code.(string)), "password-2")
	if second["playerId"] != first["playerId"] || a.welcome(first["token"].(string)) != nil || a.welcome(second["token"].(string)) == nil {
		t.Errorf("recovered: %v", second)
	}
	a.post("/api/auth/login", "", 200, map[string]any{"callsign": "Ace", "password": "password-2"})
	recover(401, "Ace", code, "password-3") // used up

	a.post("/api/auth/recovery-code", second["token"].(string), 401, map[string]any{"callsign": "Ace", "password": "nope-nope"})
	third := a.post("/api/auth/recovery-code", "", 200, map[string]any{"callsign": "Ace", "password": "password-2"})
	if a.welcome(second["token"].(string)) == nil {
		t.Error("a new code signed them out")
	}
	recover(401, "Ace", second["recoveryCode"], "password-3")
	recover(200, "Ace", third["recoveryCode"], "password-3")
}

func TestSignInsExpire(t *testing.T) {
	a := newAccounts(t)
	ace := a.post("/api/auth/register", "", 201, map[string]any{"callsign": "Ace", "password": "password-1"})
	guest := a.post("/api/auth/guest", "", 201, map[string]any{"callsign": "Guest"})
	from := func(who map[string]any, age time.Duration) string {
		return a.srv.authSvc.IssueToken(who["playerId"].(string), who["callsign"].(string), 0, time.Now().Add(-age))
	}
	const day = 24 * time.Hour
	if got := a.welcome(from(ace, time.Hour)); got == nil || got["token"] != nil {
		t.Errorf("an hour old: %v", got["token"])
	}
	got := a.welcome(from(ace, 89*day))
	if got == nil || got["token"] == nil {
		t.Fatal("89 days old: no new sign-in")
	}
	if c, err := a.srv.authSvc.VerifyToken(got["token"].(string)); err != nil || time.Since(c.IssuedAt) > time.Minute || c.PlayerID != ace["playerId"] {
		t.Errorf("renewed: %+v %v", c, err)
	}
	if a.welcome(from(ace, 91*day)) != nil {
		t.Error("91 days old still works")
	}
	a.post("/api/auth/export", from(ace, 91*day), 401, map[string]any{})
	if a.welcome(from(guest, 1000*day)) == nil {
		t.Error("a guest was locked out for good")
	}
	a.post("/api/auth/guest", from(guest, 1000*day), 201, map[string]any{"callsign": "Guest"})

	// The sign-in of a guest ends once they set a password.
	a.post("/api/auth/register", guest["token"].(string), 201, map[string]any{"callsign": "Guest", "password": "password-1"})
	if a.welcome(guest["token"].(string)) != nil {
		t.Error("the guest's sign-in still works")
	}
}

func TestExportingYourData(t *testing.T) {
	a := newAccounts(t)
	ace := a.post("/api/auth/register", "", 201, map[string]any{"callsign": "Ace", "password": "password-1"})
	bob := a.post("/api/auth/register", "", 201, map[string]any{"callsign": "Bob", "password": "password-1"})
	id, other := ace["playerId"].(string), bob["playerId"].(string)
	ctx, now := t.Context(), time.Now().UnixMilli()
	for _, m := range []catalog.ChatMessage{{ID: "m1", Channel: "global", FromPlayerID: id, FromCallsign: "Ace", Text: "mine", TS: now}, {ID: "m2", Channel: "global", FromPlayerID: other, FromCallsign: "Bob", Text: "not-mine", TS: now}} {
		if err := a.st.AppendChat(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.st.SaveReport(ctx, store.Report{ID: "r1", Kind: "chat", TargetID: "m1", MessageID: "m1", Text: "mine", ReportedID: id, ReportedCallsign: "Ace", ReporterID: other, ReporterCallsign: "Bob", Reason: "spam", CreatedAtMs: now}); err != nil {
		t.Fatal(err)
	}

	if err := a.st.SaveContract(ctx, catalog.ContractItem{ID: "c1", Kind: "move", IssuerID: other, IssuerCallsign: "Bob", AssigneeID: &id, Status: "accepted", Quantity: 40, Loaded: 30, Delivered: 10, CollateralCredits: 250, LeastKept: 80, DueAtMs: now}); err != nil {
		t.Fatal(err)
	}

	link := a.post("/api/auth/export", ace["token"].(string), 200, map[string]any{})
	get := func(path string) (int, string, http.Header) {
		resp, err := http.Get(a.url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&raw)
		return resp.StatusCode, string(raw), resp.Header
	}
	code, text, head := get(link["path"].(string))
	if code != 200 || !strings.Contains(head.Get("Content-Disposition"), "attachment") || !strings.Contains(text, `"text":"mine"`) || !strings.Contains(text, `"credits"`) {
		t.Errorf("export: %d %v %.400s", code, head, text)
	}
	for _, field := range []string{`"loaded":30`, `"delivered":10`, `"depositCredits":250`, `"dueAt":"20`, `"leastKept":80`} {
		if !strings.Contains(text, field) {
			t.Errorf("the export has no %s", field)
		}
	}
	rec, _ := a.st.GetPlayerByID(ctx, id)
	for _, secret := range []string{"not-mine", "Bob", other, rec.PasswordHash, rec.RecoveryHash, store.ReportsAbout} {
		if strings.Contains(text, secret) {
			t.Errorf("the export has %q", secret)
		}
	}
	if code, _, _ := get("/api/auth/export?ticket=" + ace["token"].(string)); code != 401 {
		t.Errorf("a sign-in as a ticket: %d", code)
	}
	a.post("/api/auth/export", "", 401, map[string]any{})

	a.post("/api/admin/export", ace["token"].(string), 403, map[string]any{"callsign": "Ace"})
	admin := a.srv.authSvc.IssueAdminToken(time.Now())
	a.post("/api/admin/export", admin, 404, map[string]any{"callsign": "Nobody"})
	full, _ := json.Marshal(a.post("/api/admin/export", admin, 200, map[string]any{"callsign": "ace"}))
	if !strings.Contains(string(full), "spam") || strings.Contains(string(full), "Bob") || strings.Contains(string(full), other) {
		t.Errorf("for the operator: %.600s", full)
	}
}
