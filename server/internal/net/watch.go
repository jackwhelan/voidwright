package net

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/sim"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	watchEvery = 5 * time.Second
	stallTime  = 10 * time.Second // without an update to players, the game counts as frozen
	saveTime   = time.Minute      // of failed saves before the server counts as unhealthy
	slowTime   = 2 * time.Minute
	slowShare  = 0.75 // of the usual updates a second
	diskFull   = 0.80
	diskFine   = 0.77 // so that a disk at the limit does not raise one alert after another
	calmTime   = time.Minute
	lostPause  = time.Hour
)

// problem turns readings that go up and down into one message when it starts and one when it is over.
type problem struct {
	begins, ends string
	after        time.Duration // how long it must last to count
	since        time.Time     // when it was first seen, zero while all is well
	well         time.Time     // since when all is well again
	told         bool
}

func (p *problem) check(now time.Time, bad bool) (message string) {
	if bad {
		p.well = time.Time{}
		if p.since.IsZero() {
			p.since = now
		}
		if !p.told && now.Sub(p.since) >= p.after {
			p.told = true
			return p.begins
		}
		return ""
	}
	if !p.told {
		p.since = time.Time{}
		return ""
	}
	if p.well.IsZero() {
		p.well = now
	}
	if now.Sub(p.well) < calmTime {
		return ""
	}
	message = fmt.Sprintf("%s It lasted %s.", p.ends, roughly(p.well.Sub(p.since)))
	p.since, p.well, p.told = time.Time{}, time.Time{}, false
	return message
}

// roughly is a length of time as people say it.
func roughly(d time.Duration) string {
	n, unit := int(d.Round(time.Second)/time.Second), "second"
	switch {
	case d >= 48*time.Hour:
		n, unit = int(d/(24*time.Hour)), "day"
	case d >= 2*time.Hour:
		n, unit = int(d/time.Hour), "hour"
	case d >= 2*time.Minute:
		n, unit = int(d/time.Minute), "minute"
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

// reading is how the server does at one moment.
type reading struct {
	saves   store.QueueState
	stalled bool
	updates float64 // a second, since the last reading
	disk    float64 // how full, or -1
}

type watch struct {
	usual              float64 // updates a second
	saving, refused    problem
	stalled, slow, big problem
	lost               int64 // changes already told about
	lostAt             time.Time
}

func newWatch(hz int) *watch {
	return &watch{
		usual: float64(hz),
		saving: problem{after: saveTime, begins: "🔴 The game cannot save. Nothing is lost while the server keeps running, so do not restart it. Check the database and the disk first.",
			ends: "🟢 The game saves again."},
		refused: problem{begins: "🔴 The database refuses part of a trade, so the server saves nothing more. The game goes on for now, and pauses for everyone when too much waits. The server log says what was refused. See \"When the Database Fails\" in the deployment guide before you restart.",
			ends: "🟢 The database took the trade, and the game saves again."},
		stalled: problem{begins: "🔴 The game has frozen for everyone. If it does not recover within a few minutes, restart the server.", ends: "🟢 The game runs again."},
		slow:    problem{after: slowTime, begins: "🟠 The game is running slowly for everyone. The server is too busy.", ends: "🟢 The game runs at full speed again."},
		big:     problem{begins: "🟠 The server's disk is more than 80% full. Saving stops when it is full.", ends: "🟢 The server's disk has room again."},
	}
}

func (w *watch) check(now time.Time, r reading) (messages []string) {
	add := func(m string) {
		if m != "" {
			messages = append(messages, m)
		}
	}
	add(w.refused.check(now, r.saves.Refused))
	// One message is enough, but an outage that turns into this is not over.
	add(w.saving.check(now, r.saves.Failing && (!r.saves.Refused || w.saving.told)))
	add(w.stalled.check(now, r.stalled))
	add(w.slow.check(now, !r.stalled && r.updates < slowShare*w.usual))
	add(w.big.check(now, r.disk > diskFull || w.big.told && r.disk > diskFine))
	if n := r.saves.Lost - w.lost; n > 0 && now.Sub(w.lostAt) >= lostPause {
		w.lost, w.lostAt = r.saves.Lost, now
		add(fmt.Sprintf("🔴 The database refused %d changes, which are lost. The server log says which.", n))
	}
	return messages
}

// trouble is why the server counts as unhealthy, or "".
func (w *watch) trouble() string {
	switch {
	case w.stalled.told:
		return "the game has stopped"
	case w.saving.told, w.refused.told:
		return "the game cannot save"
	}
	return ""
}

// StartWatch keeps an eye on the running server. It passes what the operator should know to send, and
// has /healthz tell an outside service. disk returns how full the server's disk is, or -1.
func (s *Server) StartWatch(ctx context.Context, send func(string), disk func() float64) {
	// Apart from the rest, which must go on when the world does not.
	go func() {
		for ; ctx.Err() == nil; wait(ctx, time.Minute) {
			s.world.MarkRunning()
		}
	}()
	go s.watchReports(ctx, send)
	go func() {
		for ; ctx.Err() == nil; wait(ctx, time.Hour) {
			if err := s.world.PruneChat(ctx); err != nil && ctx.Err() == nil {
				s.logger.Error("could not delete old chat and reports", "err", err)
			}
		}
	}()
	go func() {
		w := newWatch(s.world.GetTickHz())
		s.updatedAt.Store(time.Now().UnixNano())
		last, count := time.Now(), s.updates.Load()
		for wait(ctx, watchEvery); ctx.Err() == nil; wait(ctx, watchEvery) {
			now, n := time.Now(), s.updates.Load()
			messages := w.check(now, reading{
				saves:   s.world.SaveState(),
				stalled: now.Sub(time.Unix(0, s.updatedAt.Load())) > stallTime,
				updates: float64(n-count) / now.Sub(last).Seconds(),
				disk:    disk(),
			})
			last, count = now, n
			trouble := w.trouble()
			s.trouble.Store(&trouble)
			for _, m := range messages {
				s.logger.Warn("told the operator", "message", m)
				send(m)
			}
		}
	}()
}

const (
	reportPause    = 5 * time.Minute // between two messages about new reports
	reportLook     = time.Minute
	reportReminder = (sim.PromiseHours - 24) * time.Hour // while there is a day left
	dangerReminder = 12 * time.Hour
)

// reportWatch tells the operator about reports. The messages say how many there are, and nothing
// about players, as they leave the server.
type reportWatch struct {
	newest   int64 // when the newest report that the operator knows of was made
	toldAt   time.Time
	reminded map[string]time.Time // text reported -> when the operator was last reminded
	urgent   map[string]time.Time // the same, for danger
}

func (w *reportWatch) check(now time.Time, open []store.Report) (messages []string) {
	danger, urgent, tell := map[string]store.Report{}, map[string]time.Time{}, false
	for _, r := range open {
		if r.Reason == store.ReasonDanger {
			danger[r.MessageID] = r
			urgent[r.MessageID] = w.urgent[r.MessageID]
			tell = tell || now.Sub(w.urgent[r.MessageID]) >= dangerReminder
		}
	}
	if tell {
		messages = append(messages, "🚨 Players reported danger to someone: "+countReports(danger)+". Look as soon as you can: run voidwright-server reports")
		for about := range urgent {
			urgent[about] = now
		}
	}
	w.urgent = urgent

	first := map[string]store.Report{} // of each other text
	newest := w.newest
	for _, r := range open {
		if _, ok := danger[r.MessageID]; ok {
			continue
		}
		if f, ok := first[r.MessageID]; !ok || r.CreatedAtMs < f.CreatedAtMs {
			first[r.MessageID] = r
		}
		newest = max(newest, r.CreatedAtMs)
	}
	if newest > w.newest && now.Sub(w.toldAt) >= reportPause {
		w.newest, w.toldAt = newest, now
		messages = append(messages, "📨 Reports from players are waiting for you: "+countReports(first)+". To see them, run voidwright-server reports")
	}
	late, due := map[string]store.Report{}, false
	for about, r := range first {
		if now.Sub(time.UnixMilli(r.CreatedAtMs)) >= reportReminder {
			late[about] = r
			due = due || now.Sub(w.reminded[about]) >= 24*time.Hour
		}
	}
	if due {
		messages = append(messages, fmt.Sprintf("⏰ Waiting for over %d hours: %s. Players are promised an answer within %d.", int(reportReminder.Hours()), countReports(late), sim.PromiseHours))
		w.reminded = map[string]time.Time{}
		for about := range late {
			w.reminded[about] = now
		}
	}
	return messages
}

func countReports(by map[string]store.Report) string {
	kinds := map[string]int{}
	for _, r := range by {
		kinds[r.Kind]++
	}
	var parts []string
	for _, k := range [][2]string{{store.ReportChat, "chat message"}, {store.ReportStation, "station name"}, {store.ReportContract, "contract title"}, {store.ReportPilot, "callsign"}} {
		if n := kinds[k[0]]; n > 1 {
			parts = append(parts, fmt.Sprintf("%d %ss", n, k[1]))
		} else if n == 1 {
			parts = append(parts, "1 "+k[1])
		}
	}
	return strings.Join(parts, ", ")
}

// watchReports runs apart from the rest, as it waits for the database.
func (s *Server) watchReports(ctx context.Context, send func(string)) {
	w := &reportWatch{}
	for ; ctx.Err() == nil; wait(ctx, reportLook) {
		open, err := s.world.OpenReports(ctx)
		if err != nil {
			continue // that saving fails is a message of its own
		}
		for _, m := range w.check(time.Now(), open) {
			send(m)
		}
	}
}

func wait(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// StartMessage says that the server runs, and how it stopped the last time.
func StartMessage(last sim.LastRun, now time.Time) string {
	if last.AtMs == 0 {
		return "🟢 Voidwright is running, in a new world."
	}
	ago := roughly(max(0, now.Sub(time.UnixMilli(last.AtMs))))
	if last.Stopped {
		return "🟢 Voidwright is running again. It was stopped " + ago + " ago."
	}
	return "🟠 Voidwright is running again. It went down without warning about " + ago + " ago, so check the server log."
}
