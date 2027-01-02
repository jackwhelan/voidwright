package sim

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	askWing   = `{"type":"ASK_WING","playerId":"%s"}`
	yesWing   = `{"type":"ANSWER_WING","playerId":"%s","yes":true}`
	followCmd = `{"type":"FOLLOW_WING","on":true}`
)

// wingWorld has a few pilots in one quiet system, with full tanks.
func wingWorld(t *testing.T, names ...string) (*World, string, string) {
	t.Helper()
	w := newContractWorld(t)
	here := w.stars[catalog.CoreHomeSystemID]
	var near []catalog.StarSystemDef
	for _, s := range w.starList {
		if s.ID != here.ID && s.Security == catalog.SecurityCore && starDist(here, s) < 20 {
			near = append(near, s)
		}
	}
	if len(near) < 2 {
		t.Fatal("no systems near Cradle")
	}
	for _, id := range append([]string{"issuer", "worker"}, names...) {
		if w.players[id] == nil {
			_, _ = w.RegisterNewPlayer(id, id)
			w.AcceptRules(id, catalog.Rules.ConductVersion)
		}
		ps, _ := away(w, id, here.ID)
		ps.Player.Fuel = w.computeStats(ps).MaxFuel
		ps.Player.Hull = w.computeStats(ps).MaxHull
	}
	return w, near[0].ID, near[1].ID
}

func flyTogether(t *testing.T, w *World, leader string, others ...string) *party {
	t.Helper()
	for _, id := range others {
		do(t, w, leader, fmt.Sprintf(askWing, id))
		do(t, w, id, fmt.Sprintf(yesWing, leader))
	}
	g := w.players[leader].party
	if g == nil || g.leader != leader || len(g.members) != len(others)+1 {
		t.Fatalf("no wing: %+v", g)
	}
	return g
}

func jumpTo(id string) string { return `{"type":"JUMP_SYSTEM","targetSystemId":"` + id + `"}` }

func said(ps *PlayerSession, text string) bool {
	return slices.ContainsFunc(ps.Events, func(e catalog.TelemetryEvent) bool { return strings.Contains(e.Message, text) })
}

func TestAskingForAWing(t *testing.T) {
	w, far, _ := wingWorld(t, "c", "d", "e", "f", "g")
	refused(t, w, "issuer", fmt.Sprintf(askWing, "issuer"), "INVALID_INPUT")
	refused(t, w, "issuer", fmt.Sprintf(askWing, "nobody"), "NOT_FOUND")
	refused(t, w, "worker", fmt.Sprintf(yesWing, "issuer"), "NOT_FOUND")
	refused(t, w, "worker", followCmd, "NOT_FOUND")

	// Somewhere else, only friends who show that they are online can be asked.
	w.players["c"].CurrentSystemID = far
	refused(t, w, "issuer", fmt.Sprintf(askWing, "c"), "NOT_FOUND")
	befriend(t, w, "issuer", "c")
	refused(t, w, "issuer", fmt.Sprintf(askWing, "c"), "NOT_FOUND")
	w.players["c"].ShowWhere = true
	w.players["c"].Guest = true // who can fly along
	flyTogether(t, w, "issuer", "worker", "c")
	if v := seen(t, w, "worker").Wing; len(v.Members) != 3 || v.Members[2].SystemID != far || v.LeaderID != "issuer" {
		t.Errorf("seen: %+v", v)
	}
	if seen(t, w, "d").Wing != nil {
		t.Error("a stranger sees a wing")
	}

	// A "no" holds without a word to whoever asked.
	do(t, w, "issuer", fmt.Sprintf(askWing, "d"))
	if asks := seen(t, w, "d").WingAsks; len(asks) != 1 || len(asks[0].With) != 2 {
		t.Errorf("asked: %+v", asks)
	}
	do(t, w, "d", `{"type":"ANSWER_WING","playerId":"issuer"}`)
	do(t, w, "issuer", fmt.Sprintf(askWing, "d"))
	if len(seen(t, w, "d").WingAsks) != 0 {
		t.Error("asked again after a no")
	}
	refused(t, w, "d", fmt.Sprintf(askWing, "worker"), "FORBIDDEN") // who is in a wing

	// Nobody ends up in a wing with somebody they blocked, or who blocked them.
	do(t, w, "e", `{"type":"BLOCK_PLAYER","playerId":"worker","on":true}`)
	refused(t, w, "issuer", fmt.Sprintf(askWing, "e"), "LIMIT")
	do(t, w, "f", `{"type":"BLOCK_PLAYER","playerId":"issuer","on":true}`)
	do(t, w, "issuer", fmt.Sprintf(askWing, "f")) // who is not told of it
	if len(seen(t, w, "f").WingAsks) != 0 {
		t.Error("a blocked pilot could ask")
	}
	do(t, w, "worker", fmt.Sprintf(askWing, "g"))
	do(t, w, "issuer", `{"type":"BLOCK_PLAYER","playerId":"g","on":true}`)
	refused(t, w, "g", fmt.Sprintf(yesWing, "worker"), "FORBIDDEN")

	do(t, w, "c", `{"type":"BLOCK_PLAYER","playerId":"worker","on":true}`)
	if w.players["c"].party != nil || len(w.players["issuer"].party.members) != 2 {
		t.Error("still in a wing with somebody they blocked")
	}
	do(t, w, "issuer", `{"type":"LEAVE_WING"}`)
	if w.players["worker"].party != nil || len(w.parties) != 0 {
		t.Error("a wing of one")
	}
}

func TestAWingHasSixPilots(t *testing.T) {
	w, _, _ := wingWorld(t, "c", "d", "e", "f", "g")
	flyTogether(t, w, "issuer", "worker", "c", "d", "e")
	w.players["f"].partyAskFreeAt = 0
	do(t, w, "worker", fmt.Sprintf(askWing, "f"))
	do(t, w, "issuer", fmt.Sprintf(askWing, "g"))
	do(t, w, "f", fmt.Sprintf(yesWing, "worker"))
	refused(t, w, "g", fmt.Sprintf(yesWing, "issuer"), "LIMIT")
	refused(t, w, "issuer", fmt.Sprintf(askWing, "g"), "LIMIT")
}

func TestFollowingTheLeader(t *testing.T) {
	w, first, second := wingWorld(t, "c")
	g := flyTogether(t, w, "issuer", "worker", "c")
	lead, ps, c := w.players["issuer"], w.players["worker"], w.players["c"]
	w.players["worker"].Charted = map[string]bool{catalog.CoreHomeSystemID: true} // the leader knows the way
	refused(t, w, "issuer", followCmd, "INVALID_INPUT")
	do(t, w, "worker", followCmd)

	do(t, w, "issuer", jumpTo(first))
	steps(w, 1)
	if sp := ps.Player.JumpSpool; sp == nil || sp.TargetSystemID != first || sp.Remaining < 1 {
		t.Fatalf("does not follow: %+v", sp)
	}
	if c.Player.JumpSpool != nil {
		t.Error("somebody who does not follow jumps")
	}
	steps(w, 40)
	if lead.CurrentSystemID != first || ps.CurrentSystemID != first {
		t.Fatalf("leader in %s, follower in %s", lead.CurrentSystemID, ps.CurrentSystemID)
	}

	// Who is docked waits, and then goes the same way although the leader is two jumps ahead.
	lead.Player.Fuel, ps.Player.Fuel = 1e3, 1e3
	lead.Player.Hull, ps.Player.Hull = 1e6, 1e6
	dock := "somewhere"
	ps.Player.DockedStationID = &dock
	lead.Charted[second], lead.Charted[first] = true, true
	do(t, w, "issuer", jumpTo(catalog.CoreHomeSystemID))
	steps(w, 30)
	do(t, w, "issuer", jumpTo(second))
	steps(w, 30)
	if m := g.member("worker"); m.waits != catalog.WingWaitsDocked || !m.follows || ps.CurrentSystemID != first {
		t.Fatalf("docked: waits %q, follows %v, in %s", m.waits, m.follows, ps.CurrentSystemID)
	}
	ps.Player.DockedStationID = nil
	ps.CombatLeft = 2
	steps(w, 1)
	if m := g.member("worker"); m.waits != catalog.WingWaitsFight || ps.Player.JumpSpool != nil {
		t.Errorf("fighting: waits %q", m.waits)
	}
	steps(w, 60)
	if lead.CurrentSystemID != second || ps.CurrentSystemID != second {
		t.Fatalf("leader in %s, follower in %s: %v", lead.CurrentSystemID, ps.CurrentSystemID, ps.Events[0])
	}

	// The leader thinks better of it.
	ps.Player.Fuel, lead.Player.Fuel = 1e3, 1e3
	lead.Player.HullID, ps.Player.Order = ps.Player.HullID, catalog.ShipOrder{Type: "IDLE"}
	do(t, w, "issuer", jumpTo(catalog.CoreHomeSystemID))
	steps(w, 0.5)
	do(t, w, "issuer", `{"type":"CANCEL_JUMP"}`)
	steps(w, 0.5)
	if ps.Player.JumpSpool != nil || !g.member("worker").follows {
		t.Errorf("the leader stopped, and the follower has %+v", ps.Player.JumpSpool)
	}
	// Steering while the drive charges is a no.
	do(t, w, "issuer", jumpTo(catalog.CoreHomeSystemID))
	steps(w, 1)
	do(t, w, "worker", `{"type":"MANUAL_THRUST","x":1,"y":0}`)
	steps(w, 20)
	if g.member("worker").follows || ps.CurrentSystemID != second {
		t.Error("followed against their will")
	}
}

func TestWhatKeepsAPilotFromFollowing(t *testing.T) {
	w, first, _ := wingWorld(t)
	g := flyTogether(t, w, "issuer", "worker")
	lead, ps := w.players["issuer"], w.players["worker"]
	try := func(why string) {
		t.Helper()
		ps.Events, lead.Events = nil, nil
		do(t, w, "worker", followCmd)
		do(t, w, "issuer", jumpTo(first))
		steps(w, 1)
		if g.member("worker").follows || ps.Player.JumpSpool != nil || !said(ps, why) || !said(lead, "can't follow you") {
			t.Errorf("want %q, got %+v", why, ps.Events)
		}
		do(t, w, "issuer", `{"type":"CANCEL_JUMP"}`)
	}
	ps.Player.Fuel = 0
	try("fuel")
	ps.Player.Fuel = 100
	relay(w, "a", catalog.CoreHomeSystemID, "third", 0)
	relay(w, "b", first, "third", 2000)
	ps.Player.Credits, lead.Player.Credits = 9000, 9000
	try("tolls")
	if ps.Player.Credits != 9000 {
		t.Error("paid a toll without being asked")
	}
}

// A course is checked for everyone before the first jump.
func TestACourseSaysWhoCannotComeAlong(t *testing.T) {
	w, first, _ := wingWorld(t)
	flyTogether(t, w, "issuer", "worker")
	lead, ps := w.players["issuer"], w.players["worker"]
	do(t, w, "worker", followCmd)
	refused(t, w, "worker", `{"type":"WING_COURSE","route":["`+first+`"]}`, "FORBIDDEN")
	lead.AllCharted = true
	do(t, w, "issuer", `{"type":"WING_COURSE","route":["`+first+`","`+frontierSys+`"]}`)
	if !said(ps, "can't follow all the way") || !said(lead, "can't make the jump") || seen(t, w, "worker").Wing.Course != frontierSys {
		t.Errorf("%+v", ps.Events)
	}
}

func TestTheLeadAndPilotsWhoAreGone(t *testing.T) {
	w, _, _ := wingWorld(t, "c")
	g := flyTogether(t, w, "issuer", "worker", "c")
	do(t, w, "issuer", `{"type":"LEAD_WING","playerId":"c"}`)
	refused(t, w, "issuer", `{"type":"DROP_FROM_WING","playerId":"worker"}`, "FORBIDDEN")
	w.SetPlayerOnline("c", false)
	steps(w, 30)
	if g.leader != "c" {
		t.Error("the lead passed on after a short break")
	}
	steps(w, 40)
	if g.leader != "issuer" {
		t.Errorf("%s leads", g.leader)
	}
	g.member("c").away = catalog.Rules.Wing.AwaySec - 1
	steps(w, 2)
	if len(g.members) != 2 || w.players["c"].party != nil {
		t.Error("still waits for who is gone")
	}
	w.SetPlayerOnline("issuer", false)
	w.SetPlayerOnline("worker", false)
	steps(w, 1)
	for _, m := range g.members {
		m.away = catalog.Rules.Wing.AwaySec
	}
	steps(w, 1)
	if len(w.parties) != 0 || w.players["worker"].party != nil {
		t.Error("a wing without anybody")
	}
}

func TestWingsEarnTogether(t *testing.T) {
	w, _, _ := wingWorld(t, "c", "d")
	flyTogether(t, w, "issuer", "worker", "c")
	got := func(damage map[string]float64, least float64) (ids string) {
		for _, ps := range w.earnedLocked(damage, 100, least) {
			ids += ps.ID + " "
		}
		return ids
	}
	hits := map[string]float64{"issuer": 90, "worker": 10, "c": 0, "d": 90, "gone": 500}
	if ids := got(hits, 0); ids != "issuer worker " {
		t.Errorf("for a drone: %s", ids)
	}
	if ids := got(hits, 0.2); ids != "issuer " {
		t.Errorf("for a nest: %s", ids)
	}
	// The screens say that a reward is certain exactly when it is.
	for id, worker := range map[string]float64{"worker": 20, "c": 5} {
		hits := map[string]float64{"issuer": 90, id: worker}
		if all := strings.Contains(got(hits, 0.2), id); all != (w.countedLocked(hits, w.players[id], 100) >= 100) {
			t.Errorf("%s with %v: paid %v, and shown otherwise", id, worker, all)
		}
	}
	h := &namedHunter{Earned: map[string]bool{}, fight: &hunterFight{}}
	h.fight.damage = map[string]float64{"issuer": h.need() * 0.9, "worker": h.need() * 0.25, "c": h.need() * 0.1}
	if by := h.earnersLocked(w); len(by) != 2 || by[0].ID != "issuer" || by[1].ID != "worker" {
		t.Errorf("%d earn the reward for a hunter", len(by))
	}
	hits["issuer"] = 89
	if ids := got(hits, 0); ids != "" {
		t.Errorf("not enough together: %s", ids)
	}
	hits["d"] = 100
	if ids := got(hits, 0); ids != "d " {
		t.Errorf("alone: %s", ids)
	}
}

func TestWingChatStaysInTheWing(t *testing.T) {
	w, _, _ := wingWorld(t, "c", "d")
	flyTogether(t, w, "issuer", "worker")
	const say = `{"type":"SEND_CHAT","channel":"wing","text":"meet me there"}`
	refused(t, w, "d", say, "FORBIDDEN")
	do(t, w, "issuer", say)
	id := seen(t, w, "worker").Wing.Chat[0].ID
	flyTogetherAlso := func() {
		do(t, w, "issuer", fmt.Sprintf(askWing, "c"))
		do(t, w, "c", fmt.Sprintf(yesWing, "issuer"))
	}
	w.parties[0].chat[0].TS -= 5000
	w.parties[0].members[1].joinedMs -= 6000
	flyTogetherAlso()
	if n := len(seen(t, w, "c").Wing.Chat); n != 0 {
		t.Error("somebody who joined later reads what was said before")
	}
	if n := len(seen(t, w, "d").Chat); n != 0 {
		t.Error("a stranger in the same system reads it")
	}
	report := `{"type":"REPORT_CHAT","messageId":"` + id + `","reason":"danger"}`
	refused(t, w, "d", report, "NOT_FOUND")
	do(t, w, "worker", report)
	if n := len(seen(t, w, "issuer").Wing.Chat); n != 0 {
		t.Error("a message about danger still shows")
	}
	w.WaitForSaves()
	old, err := w.store.LoadRecentChat(t.Context(), 50)
	if err != nil || len(old) != 0 {
		t.Errorf("a server that starts again would show it to everyone: %+v, %v", old, err)
	}
	if _, err := w.RemoveChat(id, "test"); err != nil || len(w.parties[0].chat) != 0 {
		t.Errorf("not removed: %v", err)
	}
	w.players["worker"].Guest = true
	refused(t, w, "worker", say, "FORBIDDEN")
	do(t, w, "worker", `{"type":"WING_CALL","call":"thanks"}`) // which guests can
}

// Whoever writes something harmful and leaves, or is blocked for it, can still be reported.
func TestReportingAfterTheWing(t *testing.T) {
	for how, command := range map[string][2]string{
		"the writer leaves":         {"issuer", `{"type":"LEAVE_WING"}`},
		"the writer takes them out": {"issuer", `{"type":"DROP_FROM_WING","playerId":"worker"}`},
		"the reader blocks":         {"worker", `{"type":"BLOCK_PLAYER","playerId":"issuer","on":true}`},
	} {
		t.Run(how, func(t *testing.T) {
			w, _, _ := wingWorld(t, "c", "d")
			flyTogether(t, w, "issuer", "worker")
			do(t, w, "issuer", `{"type":"SEND_CHAT","channel":"wing","text":"something harmful"}`)
			do(t, w, command[0], command[1])
			past := seen(t, w, "worker").WingPast
			if seen(t, w, "worker").Wing != nil || len(past) != 1 {
				t.Fatalf("left to report: %+v", past)
			}
			if n := len(seen(t, w, "issuer").WingPast); n != 0 {
				t.Error("a pilot's own words are kept for them to report")
			}
			report := `{"type":"REPORT_CHAT","messageId":"` + past[0].ID + `","reason":"danger"}`
			refused(t, w, "d", report, "NOT_FOUND")
			do(t, w, "worker", report)
			if n := len(seen(t, w, "worker").WingPast); n != 0 {
				t.Error("a message about danger still shows")
			}
			if len(w.openReports) != 1 {
				t.Errorf("%d reports reach the operator", len(w.openReports))
			}
		})
	}
	w, _, _ := wingWorld(t)
	flyTogether(t, w, "issuer", "worker")
	do(t, w, "issuer", `{"type":"SEND_CHAT","channel":"wing","text":"hello"}`)
	do(t, w, "issuer", `{"type":"LEAVE_WING"}`)
	id := seen(t, w, "worker").WingPast[0].ID
	w.simTime += catalog.Rules.Wing.PastChatSec + 1
	if n := len(seen(t, w, "worker").WingPast); n != 0 {
		t.Error("kept for too long")
	}
	refused(t, w, "worker", `{"type":"REPORT_CHAT","messageId":"`+id+`","reason":"spam"}`, "NOT_FOUND")
	w.simTime = 0
	if _, err := w.RemoveChat(id, "test"); err != nil || len(seen(t, w, "worker").WingPast) != 0 {
		t.Errorf("the operator can't remove it after the wing: %v", err)
	}
}

func TestCalls(t *testing.T) {
	w, _, _ := wingWorld(t)
	flyTogether(t, w, "issuer", "worker")
	refused(t, w, "issuer", `{"type":"WING_CALL","call":"rude words"}`, "INVALID_INPUT")
	refused(t, w, "issuer", `{"type":"WING_CALL","call":"target","targetId":"nothing"}`, "INVALID_INPUT")
	ast := w.ensureSystem(catalog.CoreHomeSystemID).State.Asteroids[0].ID
	do(t, w, "issuer", `{"type":"WING_CALL","call":"target","targetId":"`+ast+`"}`)
	do(t, w, "issuer", `{"type":"WING_CALL","call":"help"}`)
	calls := seen(t, w, "worker").Wing.Calls
	if len(calls) != 2 || calls[0].TargetID != ast || calls[1].Call != "help" || !said(w.players["worker"], "issuer: Help me!") {
		t.Errorf("%+v", calls)
	}
	do(t, w, "issuer", `{"type":"WING_CALL","call":"go"}`)
	do(t, w, "issuer", `{"type":"WING_CALL","call":"go"}`)
	refused(t, w, "issuer", `{"type":"WING_CALL","call":"go"}`, "RATE_LIMITED")
	steps(w, catalog.Rules.Wing.CallSec+1)
	if calls := seen(t, w, "worker").Wing.Calls; len(calls) != 1 || calls[0].Call != "target" {
		t.Errorf("later: %+v", calls)
	}
}

func TestADeletedPilotLeavesTheirWing(t *testing.T) {
	w, _, _ := wingWorld(t, "c")
	_ = w.store.CreatePlayer(t.Context(), store.PlayerRecord{ID: "c", Callsign: "c", CurrentSystemID: "core-0", StateJSON: "{}"})
	g := flyTogether(t, w, "c", "issuer", "worker")
	do(t, w, "c", `{"type":"SEND_CHAT","channel":"wing","text":"bye"}`)
	if err := w.DeletePlayer(t.Context(), "c", "c"); err != nil {
		t.Fatal(err)
	}
	if len(g.members) != 2 || g.leader != "issuer" || len(g.chat) != 0 {
		t.Errorf("%d members, %s leads, %d messages", len(g.members), g.leader, len(g.chat))
	}
	steps(w, 1)
}
