package sim

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// Reports hide the worst messages until the operator has time to look.
func TestReportsHideMessages(t *testing.T) {
	st := storetest.Open(t)
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.WaitForSaves() })
	rude := join(t, w, st, "rude", "Rude")
	for _, id := range []string{"a", "b", "c", "guest"} {
		join(t, w, st, id, "Pilot-"+id)
	}
	w.players["guest"].Guest = true
	report := func(who, id, reason string) {
		t.Helper()
		w.players[who].reportFreeAt = 0
		do(t, w, who, fmt.Sprintf(`{"type":"REPORT_CHAT","messageId":%q,"reason":%q}`, id, reason))
	}
	shown := func(id string) bool {
		t.Helper()
		snap, _ := w.BuildSnapshot("a")
		return slices.ContainsFunc(snap.Multiplayer.Chat, func(m catalog.ChatMessage) bool { return m.ID == id })
	}
	write := func(text string) string {
		rude.chatFreeAt = 0
		return say(t, w, "rude", text)
	}

	plain, threat := write("plain"), write("threat")
	report("guest", threat, "danger")
	report("a", plain, "abuse")
	report("b", plain, "abuse")
	report("a", threat, "abuse")
	if !shown(plain) || !shown(threat) {
		t.Fatal("hidden by a guest or too few pilots")
	}
	report("a", threat, "danger") // the same pilot finds it worse
	report("c", plain, "spam")
	if shown(plain) || shown(threat) {
		t.Fatal("still shown")
	}
	refuse(t, w, "b", fmt.Sprintf(`{"type":"REPORT_CHAT","messageId":%q,"reason":"abuse"}`, threat)) // gone for them
	if n := len(rude.Notices); n != 2 || !strings.Contains(rude.Notices[1].Text, "hidden until we look at it") {
		t.Errorf("the author reads %v", rude.Notices)
	}

	// One pilot cannot silence another alone, and two can until the operator looks.
	other := join(t, w, st, "other", "Other")
	for range 3 {
		report("a", say(t, w, "other", "hello"), "danger")
	}
	now := w.now().UnixMilli()
	if w.pausedLocked(other, now) || w.pausedLocked(rude, now) {
		t.Error("paused too soon")
	}
	report("b", write("more"), "danger")
	refuse(t, w, "rude", `{"type":"SEND_CHAT","channel":"global","text":"and more"}`)
	if w.pausedLocked(rude, now+PromiseHours*3_600_000+60_000) {
		t.Error("paused for longer than promised")
	}

	// It holds after a restart.
	w.FlushAll()
	w.WaitForSaves()
	w, err = NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	rude = w.players["rude"]
	if shown(plain) || shown(threat) || !w.pausedLocked(rude, now) {
		t.Error("forgotten in a restart")
	}

	// What the operator leaves as it is comes back, and reports do not hide it again.
	reports, err := w.OpenReports(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reports {
		if r.TargetID == threat {
			if _, err := w.CloseReport(t.Context(), r.ID); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if !shown(threat) || w.pausedLocked(rude, now) {
		t.Error("closing the report changed nothing")
	}
	report("b", threat, "danger")
	if !shown(threat) {
		t.Error("hidden again after the operator looked")
	}
	if last := rude.Notices[len(rude.Notices)-1].Text; !strings.Contains(last, "Everyone can read it again") {
		t.Errorf("the author reads %q", last)
	}
}
