package sim

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func befriend(t *testing.T, w *World, a, b string) {
	t.Helper()
	do(t, w, a, `{"type":"ASK_FRIEND","callsign":"`+strings.ToUpper(w.players[b].Callsign)+`"}`)
	do(t, w, b, `{"type":"ANSWER_FRIEND","playerId":"`+a+`","yes":true}`)
	if !w.players[a].isFriend(b) || !w.players[b].isFriend(a) {
		t.Fatalf("not friends: %v, %v", w.players[a].Friends, w.players[b].Friends)
	}
}

func refused(t *testing.T, w *World, who, command, code string) {
	t.Helper()
	if err := w.Dispatch(who, []byte(command)); err == nil || err.Code != code {
		t.Errorf("%s by %s: %v, want %s", command, who, err, code)
	}
}

func seen(t *testing.T, w *World, id string) *catalog.MultiplayerSnapshotExt {
	t.Helper()
	snap, err := w.BuildSnapshot(id)
	if err != nil {
		t.Fatal(err)
	}
	return snap.Multiplayer
}

func TestBecomingFriends(t *testing.T) {
	w := tollWorld(t)
	ask := `{"type":"ASK_FRIEND","callsign":"issuer"}`
	w.players["worker"].Guest = true
	refused(t, w, "worker", ask, "FORBIDDEN")
	refused(t, w, "issuer", `{"type":"ASK_FRIEND","callsign":"worker"}`, "FORBIDDEN")
	w.players["worker"].Guest = false
	refused(t, w, "worker", `{"type":"ASK_FRIEND","callsign":"worker"}`, "INVALID_INPUT")
	refused(t, w, "worker", `{"type":"ASK_FRIEND","callsign":"nobody"}`, "NOT_FOUND")
	refused(t, w, "worker", `{"type":"ANSWER_FRIEND","playerId":"issuer","yes":true}`, "NOT_FOUND")

	do(t, w, "worker", ask)
	do(t, w, "worker", ask) // asked twice, and there is one to answer
	if asks := seen(t, w, "issuer").FriendAsks; len(asks) != 1 || asks[0].Callsign != w.players["worker"].Callsign {
		t.Fatalf("asked: %v", asks)
	}
	// After a no, asking again does nothing, and says nothing of it.
	do(t, w, "issuer", `{"type":"ANSWER_FRIEND","playerId":"worker","yes":false}`)
	do(t, w, "worker", `{"type":"DROP_FRIEND","playerId":"issuer"}`)
	do(t, w, "worker", ask)
	if asks := seen(t, w, "issuer").FriendAsks; len(asks) != 0 {
		t.Errorf("asked again after a no: %v", asks)
	}
	// Whoever said no can still ask, and then it is the other's turn.
	do(t, w, "issuer", `{"type":"ASK_FRIEND","callsign":"worker"}`)
	do(t, w, "worker", ask) // the same as a yes
	where := func(shown bool) {
		t.Helper()
		f := seen(t, w, "issuer").Friends
		if len(f) != 1 || f[0].Online != shown || (f[0].SystemID == frontierSys) != shown || seen(t, w, "worker").HideWhere == shown {
			t.Errorf("friends: %+v, want shown %v", f, shown)
		}
	}
	where(false) // until they turn it on
	do(t, w, "worker", `{"type":"HIDE_WHERE","on":false}`)
	where(true)
	do(t, w, "worker", `{"type":"HIDE_WHERE","on":true}`)
	where(false)
	do(t, w, "issuer", `{"type":"DROP_FRIEND","playerId":"worker"}`)
	if len(seen(t, w, "worker").Friends)+len(seen(t, w, "issuer").Friends) != 0 {
		t.Error("still friends")
	}

	w.players["worker"].Friends = make([]string, maxFriends)
	refused(t, w, "worker", ask, "LIMIT")
	w.players["worker"].Friends = nil
	for range friendAskBurst {
		_ = w.Dispatch("third", []byte(`{"type":"ASK_FRIEND","callsign":"nobody"}`))
	}
	refused(t, w, "third", `{"type":"ASK_FRIEND","callsign":"worker"}`, "RATE_LIMITED")
}

// Everything a pilot can open to others, tried by a friend, a stranger and somebody who was blocked.
func TestWhatIsOpenToFriends(t *testing.T) {
	w := tollWorld(t)
	befriend(t, w, "worker", "issuer")
	befriend(t, w, "third", "issuer")
	do(t, w, "issuer", `{"type":"BLOCK_PLAYER","playerId":"third","on":true}`)
	if w.players["third"].isFriend("issuer") || w.players["issuer"].isFriend("third") {
		t.Fatal("friends with somebody they blocked")
	}
	do(t, w, "third", `{"type":"ASK_FRIEND","callsign":"issuer"}`) // not told of the block
	if asks := seen(t, w, "issuer").FriendAsks; len(asks) != 0 {
		t.Errorf("asked by somebody they blocked: %v", asks)
	}
	_, _ = w.RegisterNewPlayer("stranger", "stranger")
	st := &w.sharedStructures[0] // the issuer's relay, with a toll of 100
	st.HasMarket = true
	w.sharedStructures = w.sharedStructures[:1]

	everyone := []string{"issuer", "worker", "stranger", "third"}
	for _, c := range []struct {
		mode string
		open int // how many of everyone, in that order
		toll [4]int64
	}{{"PUBLIC", 4, [4]int64{0, 0, 100, 100}}, {"FRIENDS", 2, [4]int64{}}, {"PRIVATE", 1, [4]int64{}}} {
		do(t, w, "issuer", `{"type":"SET_RELAY_ACCESS","structureId":"a","accessMode":"`+c.mode+`","tollCredits":100}`)
		for i, id := range everyone {
			ps := w.players[id]
			w.SetPlayerOnline(id, true)
			ps.CurrentSystemID, ps.Player.DockedStationID = frontierSys, nil
			ps.Player.X, ps.Player.Y = st.X, st.Y
			if got := w.totalFor(id); got != c.toll[i] {
				t.Errorf("%s: %s pays %d cr, want %d", c.mode, id, got, c.toll[i])
			}
			open := i < c.open
			sees := false
			for _, s := range seen(t, w, id).SharedStructures {
				sees = sees || s.ID == "a"
			}
			linked := w.isRelayLinkedLocked(id, frontierSys, "core-0")
			_, ends := w.relayEndsLocked(id)[frontierSys]
			if sees != open || linked != open || ends != open || w.hasSystemMarket(ps, frontierSys) != open || w.berthLocked(id, frontierSys, "a") != open {
				t.Errorf("%s: %s sees it %v, linked %v %v, want %v", c.mode, id, sees, linked, ends, open)
			}
			do(t, w, id, `{"type":"DOCK","targetId":"a"}`)
			stepFor(w, 0.2, nil)
			if docked := ps.Player.DockedStationID != nil; docked != open {
				t.Errorf("%s: %s docked %v, want %v, order %+v at %.0f %.0f, station %.0f %.0f", c.mode, id, docked, open, ps.Player.Order, ps.Player.X, ps.Player.Y, st.X, st.Y)
			}
			ps.Player.DockedStationID = nil
		}
		if public := w.hasPublicDockLocked(frontierSys); public != (c.mode == "PUBLIC") {
			t.Errorf("%s: jobs for everyone can go there: %v", c.mode, public)
		}
	}
}

func (w *World) totalFor(id string) int64 {
	return totalToll(w.relayTollsLocked(id, frontierSys, "core-0"))
}

func TestFriendsDockWithAShip(t *testing.T) {
	w, captain, friend := aCaravan(t)
	try := func() bool { return w.welcomeLocked(friend, captain) == nil }
	do(t, w, captain.ID, `{"type":"OPEN_DOCKS","open":false,"friends":true}`)
	if try() {
		t.Error("a stranger may dock")
	}
	befriend(t, w, captain.ID, friend.ID)
	if !try() {
		t.Error("a friend may not dock")
	}
	do(t, w, captain.ID, `{"type":"INVITE_ABOARD","playerId":"friend","invite":true}`)
	do(t, w, captain.ID, `{"type":"BLOCK_PLAYER","playerId":"friend","on":true}`)
	do(t, w, captain.ID, `{"type":"BLOCK_PLAYER","playerId":"friend","on":false}`)
	if try() {
		t.Error("somebody who was blocked may dock")
	}
	befriend(t, w, captain.ID, friend.ID)
	do(t, w, captain.ID, `{"type":"OPEN_DOCKS","open":false}`) // as an older app says it
	if try() {
		t.Error("a friend may dock with a closed ship")
	}
}

func TestFriendsAfterARestart(t *testing.T) {
	st, err := store.OpenSQLite(filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p-a", "p-b", "p-c"} {
		join(t, w, st, id, strings.ToUpper(id[2:])+"-pilot")
	}
	befriend(t, w, "p-a", "p-b")
	do(t, w, "p-c", `{"type":"ASK_FRIEND","callsign":"A-pilot"}`)
	w.players["p-a"].ShowWhere = true
	w.players["p-c"].Friends = []string{"p-b"} // only one of the two saves has it
	w.FlushAll()
	w.WaitForSaves()

	w2, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	a := seen(t, w2, "p-a")
	if len(a.Friends) != 1 || a.Friends[0].Callsign != "B-pilot" || len(a.FriendAsks) != 1 || a.HideWhere || !seen(t, w2, "p-b").HideWhere {
		t.Errorf("after a restart: %+v, asked by %+v, hides %v", a.Friends, a.FriendAsks, a.HideWhere)
	}
	if c := seen(t, w2, "p-c").Friends; len(c) != 0 {
		t.Errorf("half a friendship stayed: %+v", c)
	}
	pilot, _, err := w2.ExportPilot("p-c")
	if text := fmt.Sprint(pilot["friends"]); err != nil || !strings.Contains(text, "youAsked:[A-pilot]") {
		t.Errorf("export: %s, %v", text, err)
	}
}

// What JSON leaves out when it is empty must not stay with a client that had it.
func TestFramesClearWhatBecomesEmpty(t *testing.T) {
	w := newContractWorld(t)
	w.SetPlayerOnline("worker", true)
	c := &frameClient{feed: Feed{PlayerID: "worker"}}
	for _, hide := range []bool{true, false, true} {
		if err := w.Dispatch("worker", fmt.Appendf(nil, `{"type":"HIDE_WHERE","on":%v}`, hide)); err != nil {
			t.Fatal(err)
		}
		w.BeginFrame()
		c.apply(t, w.EncodeFrame(&c.feed))
		if got := c.tree["multiplayer"].(map[string]any)["hideWhere"] == true; got != hide {
			t.Errorf("the client has %v, want %v", got, hide)
		}
	}
}
