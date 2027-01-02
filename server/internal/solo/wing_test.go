package solo

import (
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Two pilots who only pretend fly with a solo pilot, follow and lead, and leave nothing in the save.
func TestToolBringsAWing(t *testing.T) {
	g, err := Open(42077, nil)
	if err != nil {
		t.Fatal(err)
	}
	g.TakeMessages()
	snapshot := func() (s catalog.SimStateSnapshot) {
		_ = g.world.WithSnapshot(pilotID, false, func(now *catalog.SimStateSnapshot) { s = *now })
		return s
	}
	cmd := func(js string) {
		t.Helper()
		command(g, js)
		for _, m := range g.TakeMessages() {
			if strings.Contains(m, `"cmd_error"`) {
				t.Fatalf("%s: %s", js, m)
			}
		}
	}
	play := func(sec int) {
		for range sec {
			g.Tick(1)
		}
		g.TakeMessages()
	}
	where := func() (here string, others []string) {
		v := snapshot()
		for _, m := range v.Multiplayer.Wing.Members {
			if m.PlayerID != pilotID {
				others = append(others, m.SystemID)
			}
		}
		return v.CurrentSystemID, others
	}
	cmd(`{"type":"TEST_TOOL","tool":"wing"}`)
	if asks := snapshot().Multiplayer.WingAsks; len(asks) != 1 || len(asks[0].With) != 1 {
		t.Fatalf("asked: %+v", asks)
	}
	cmd(`{"type":"UNDOCK"}`)
	cmd(`{"type":"ANSWER_WING","playerId":"test-0","yes":true}`)
	cmd(`{"type":"FOLLOW_WING","on":true}`)
	start, _ := where()
	first, others := start, []string(nil)
	for range 60 {
		play(1)
		if first, others = where(); first != start && others[0] == first && others[1] == first {
			break
		}
	}
	if first == start || len(others) != 2 || others[0] != first || others[1] != first {
		t.Fatalf("they lead: from %s to %s, and they are in %v", start, first, others)
	}
	cmd(`{"type":"TEST_TOOL","tool":"wing"}`) // the pilot leads
	cmd(`{"type":"JUMP_SYSTEM","targetSystemId":"` + start + `"}`)
	play(40)
	if here, others := where(); here != start || others[0] != start || others[1] != start {
		t.Fatalf("the pilot leads: in %s, and they are in %v", here, others)
	}
	g.Save()
	for key := range g.TakeChanges() {
		if strings.Contains(key, "test-") {
			t.Errorf("saved: %s", key)
		}
	}
	cmd(`{"type":"LEAVE_WING"}`)
	play(2)
	if mp := snapshot().Multiplayer; mp.Wing != nil || len(mp.Peers) != 0 {
		t.Errorf("still there: %+v", mp.Peers)
	}
}
