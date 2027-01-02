package net

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/auth"
	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// Each problem gives one message when it starts and one when it is over, however often it is looked at.
func TestWatchTellsOnce(t *testing.T) {
	fine := reading{updates: 20, disk: 0.5}
	failing, refused, stalled, slow, full := fine, fine, fine, fine, fine
	refused.saves.Failing, refused.saves.Refused = true, true
	failing.saves.Failing = true
	stalled.stalled, stalled.updates = true, 0
	slow.updates = 14.9
	full.disk = 0.81
	for _, c := range []struct {
		name       string
		bad        reading
		after      time.Duration
		start, end string
		trouble    string
	}{
		{"saves", failing, time.Minute, "cannot save", "saves again", "the game cannot save"},
		{"refused trade", refused, 0, "refuses part of a trade", "took the trade", "the game cannot save"},
		{"freeze", stalled, 0, "frozen", "runs again", "the game has stopped"},
		{"speed", slow, 2 * time.Minute, "slowly", "full speed", ""},
		{"disk", full, 0, "80% full", "room again", ""},
	} {
		w, now := newWatch(20), time.Unix(1_800_000_000, 0)
		run := func(r reading, d time.Duration) (out []string) {
			for end := now.Add(d); now.Before(end); now = now.Add(watchEvery) {
				out = append(out, w.check(now, r)...)
			}
			return out
		}
		if got := run(fine, time.Hour); len(got) > 0 {
			t.Errorf("%s: %q while all is well", c.name, got)
		}
		if got := run(c.bad, c.after); len(got) > 0 {
			t.Errorf("%s: %q too early", c.name, got)
		}
		if got := run(c.bad, 3*time.Hour); len(got) != 1 || !strings.Contains(got[0], c.start) {
			t.Errorf("%s: %q", c.name, got)
		}
		if w.trouble() != c.trouble {
			t.Errorf("%s: unhealthy because %q", c.name, w.trouble())
		}
		if got := append(run(fine, calmTime/2), run(c.bad, calmTime)...); len(got) > 0 {
			t.Errorf("%s: %q after a short break", c.name, got)
		}
		if got := run(fine, time.Hour); len(got) != 1 || !strings.Contains(got[0], c.end) || !strings.Contains(got[0], "3 hours") {
			t.Errorf("%s: %q at the end", c.name, got)
		}
		if w.trouble() != "" {
			t.Errorf("%s: still unhealthy", c.name)
		}
	}
	w, now := newWatch(20), time.Unix(1_800_000_000, 0)
	w.check(now, failing)
	w.check(now.Add(saveTime), failing)
	for i := range 100 {
		for _, m := range w.check(now.Add(saveTime+time.Duration(i)*watchEvery), refused) {
			if strings.Contains(m, "saves again") {
				t.Errorf("%q while a trade is refused", m)
			}
		}
	}
	w = newWatch(20)
	lost := fine
	lost.saves.Lost = 3
	if got := w.check(now, lost); len(got) != 1 || !strings.Contains(got[0], "refused 3 changes") {
		t.Errorf("lost changes: %q", got)
	}
	if got := w.check(now.Add(2*time.Hour), lost); len(got) > 0 {
		t.Errorf("told twice about the same: %q", got)
	}
}

func TestHealthCheck(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test", "*", nil)
	health := func() (int, string) {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := health(); code != 200 || !strings.Contains(body, `"ok":true`) {
		t.Errorf("%d %s", code, body)
	}
	trouble := "the game cannot save"
	s.trouble.Store(&trouble)
	if code, body := health(); code != 503 || !strings.Contains(body, `"ok":false`) || !strings.Contains(body, trouble) {
		t.Errorf("%d %s", code, body)
	}
}

func TestLastRun(t *testing.T) {
	st := storetest.Open(t)
	open := func() (*sim.World, string) {
		t.Helper()
		w, err := sim.NewWorld(42077, 20, st)
		if err != nil {
			t.Fatal(err)
		}
		last, err := w.LastRun(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return w, StartMessage(last, time.Now().Add(3*time.Minute))
	}
	var said []string
	w, m := open()
	said = append(said, m)
	w.MarkRunning()
	w.WaitForSaves()
	w, m = open()
	said = append(said, m)
	w.MarkStopped()
	w.WaitForSaves()
	_, m = open()
	said = append(said, m)
	want := []string{"in a new world", "without warning about 3 minutes ago", "was stopped 3 minutes ago"}
	if !slices.EqualFunc(said, want, strings.Contains) {
		t.Errorf("%q", said)
	}
}

func TestWatchRuns(t *testing.T) {
	st := storetest.Open(t)
	w, err := sim.NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(w, st, auth.NewService("test-secret-0123456789"), "Test", "*", nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got := make(chan string, 9)
	s.StartTickLoop(ctx)
	s.StartWatch(ctx, func(m string) { got <- m }, func() float64 { return 0.9 })
	select {
	case m := <-got:
		if !strings.Contains(m, "80% full") {
			t.Error(m)
		}
	case <-time.After(20 * time.Second):
		t.Error("no alert")
	}
}

func TestReportMessages(t *testing.T) {
	w, now := &reportWatch{}, time.Unix(1_800_000_000, 0)
	report := func(kind, about string, ago time.Duration) store.Report {
		return store.Report{Kind: kind, MessageID: about, Text: "secret", ReportedCallsign: "secret", CreatedAtMs: now.Add(-ago).UnixMilli()}
	}
	open := []store.Report{}
	step := func(d time.Duration, want ...string) {
		t.Helper()
		now = now.Add(d)
		got := w.check(now, open)
		if len(got) != len(want) {
			t.Fatalf("said %q, want %q", got, want)
		}
		for i := range got {
			if !strings.Contains(got[i], want[i]) || strings.Contains(got[i], "secret") {
				t.Errorf("said %q, want %q", got[i], want[i])
			}
		}
	}
	step(0)
	open = append(open, report(store.ReportChat, "a", 0), report(store.ReportChat, "a", 0), report(store.ReportStation, "b", 0))
	step(time.Minute, "1 chat message, 1 station name.")
	open = append(open, report(store.ReportChat, "c", 0))
	step(time.Minute) // too soon after the last
	step(5*time.Minute, "2 chat messages, 1 station name.")
	open = append(open, report(store.ReportChat, "d", 0))
	open[len(open)-1].Reason = store.ReasonDanger
	step(time.Second, "danger to someone: 1 chat message.")
	step(12*time.Hour, "danger to someone: 1 chat message.")
	open = open[:len(open)-1]
	step(35 * time.Hour)
	open = open[2:] // the first was dealt with
	step(time.Hour, "Waiting for over 48 hours: 1 chat message, 1 station name. Players are promised an answer within 72.")
	step(time.Hour)
	step(23*time.Hour, "Waiting for over 48 hours")
	open = nil
	step(48 * time.Hour)
}
