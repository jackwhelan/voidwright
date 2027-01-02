package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// A party is what players know as a wing: up to six pilots who fly together for an evening. (In code a wing is the AI
// escorts of one pilot, see wing.go.) They see where the others are, can jump after whoever leads, and count as one when
// it is decided who earned a reward. Parties are never saved, so they end when the server starts again.

const (
	partyEverySec  = 0.25
	maxPartyChat   = 50
	maxTrail       = 12 // jumps of the leader that are remembered
	maxPartyAsks   = 6  // that wait for an answer from one pilot
	partyAskBurst  = 10
	partyAskWait   = 10.0 // seconds until another one is free
	callBurst      = 4
	callWaitSec    = 2.0
	maxCourseStops = 60
)

type party struct {
	id      string
	members []*partyMember // the longest in it first
	leader  string
	course  string // where whoever leads is going, a system ID
	trail   []hop  // the latest last
	next    *hop   // for which the leader's drive charges
	at      string // where the leader was last seen outside a jump
	calls   []partyCall
	nCalls  int
	chat    []catalog.ChatMessage
}

type partyMember struct {
	ps       *PlayerSession
	joinedMs int64
	away     float64 // seconds offline
	follows  bool
	waits    string // why they do not jump after the leader yet
	charging string // the system that they charge their drive for because the leader goes there
}

// pastWing is what a pilot could read in a wing that they are no longer in. Otherwise somebody could write something
// harmful and leave, and nobody could report it.
type pastWing struct {
	chat  []catalog.ChatMessage
	until float64 // simTime
}

// hop is one trip of the leader: a jump, or several relays in a row.
type hop struct {
	from  string
	route []string
}

type partyCall struct {
	catalog.WingCall
	until float64 // simTime
}

type partyAsk struct {
	from    string
	until   float64 // simTime
	refused bool
}

func (g *party) member(id string) *partyMember {
	for _, m := range g.members {
		if m.ps.ID == id {
			return m
		}
	}
	return nil
}

func (g *party) leading() *partyMember { return g.member(g.leader) }

// touch has everyone see at once what changed.
func (g *party) touch() {
	for _, m := range g.members {
		m.ps.commands++
	}
}

func (w *World) tellPartyLocked(g *party, except *PlayerSession, severity, msg string) {
	for _, m := range g.members {
		if m.ps != except {
			w.pushEvent(m.ps, severity, msg)
		}
	}
}

// matesLocked are the others in a pilot's wing.
func (w *World) matesLocked(ps *PlayerSession) []*PlayerSession {
	if ps.party == nil {
		return nil
	}
	var out []*PlayerSession
	for _, m := range ps.party.members {
		if m.ps != ps {
			out = append(out, m.ps)
		}
	}
	return out
}

// earnedLocked is who did enough damage for a reward, always in the same order. Members of a wing count as one, and
// each gets the whole reward, if they did at least a part (least) of what would have been enough alone.
func (w *World) earnedLocked(damage map[string]float64, need, least float64) []*PlayerSession {
	wings := map[*party]float64{}
	for id, dealt := range damage {
		if ps := w.players[id]; ps != nil && ps.party != nil {
			wings[ps.party] += dealt
		}
	}
	var out []*PlayerSession
	for id, dealt := range damage {
		ps := w.players[id]
		if ps != nil && (dealt >= need || dealt > 0 && dealt >= need*least && ps.party != nil && wings[ps.party] >= need) {
			out = append(out, ps)
		}
	}
	slices.SortFunc(out, func(a, b *PlayerSession) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// countedLocked is the damage that counts for a pilot so far: that of the whole wing once their own part is enough for a
// reward with it.
func (w *World) countedLocked(damage map[string]float64, ps *PlayerSession, need float64) float64 {
	own := damage[ps.ID]
	if ps.party == nil || own <= 0 || own < need*catalog.Rules.Wing.LeastShare {
		return own
	}
	sum := 0.0
	for id, dealt := range damage {
		if o := w.players[id]; o != nil && o.party == ps.party {
			sum += dealt
		}
	}
	return sum
}

// partyCommandLocked handles the commands about wings, and reports whether head is one.
func (w *World) partyCommandLocked(ps *PlayerSession, head string, raw json.RawMessage) (bool, *CmdError) {
	switch head {
	case "ASK_WING", "ANSWER_WING", "LEAVE_WING", "DROP_FROM_WING", "LEAD_WING", "FOLLOW_WING", "WING_COURSE", "WING_CALL":
	default:
		return false, nil
	}
	var c struct {
		PlayerID string   `json:"playerId"`
		Yes      bool     `json:"yes"`
		On       bool     `json:"on"`
		Route    []string `json:"route"`
		Call     string   `json:"call"`
		TargetID string   `json:"targetId"`
	}
	if json.Unmarshal(raw, &c) != nil || len(c.PlayerID) > maxTargetID || len(c.TargetID) > maxTargetID || len(c.Route) > maxCourseStops {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid command."}
	}
	switch head {
	case "ASK_WING":
		return true, w.askPartyLocked(ps, c.PlayerID)
	case "ANSWER_WING":
		return true, w.answerPartyLocked(ps, c.PlayerID, c.Yes)
	}
	g := ps.party
	if g == nil {
		return true, &CmdError{Code: "NOT_FOUND", Message: "You are not in a wing any more."}
	}
	switch head {
	case "LEAVE_WING":
		w.leavePartyLocked(ps, "You left the wing.", ps.Callsign+" left the wing.")
		return true, nil
	case "FOLLOW_WING":
		return true, w.followLocked(g, g.member(ps.ID), c.On)
	case "WING_CALL":
		return true, w.callLocked(ps, c.Call, c.TargetID)
	}
	if g.leader != ps.ID {
		return true, &CmdError{Code: "FORBIDDEN", Message: "Only whoever leads the wing can do that."}
	}
	if head == "WING_COURSE" {
		return true, w.courseLocked(g, c.Route)
	}
	other := g.member(c.PlayerID)
	if other == nil || other.ps == ps {
		return true, &CmdError{Code: "NOT_FOUND", Message: "That pilot is not in your wing."}
	}
	if head == "DROP_FROM_WING" {
		w.leavePartyLocked(other.ps, ps.Callsign+" took you out of the wing.", other.ps.Callsign+" is no longer in the wing.")
		return true, nil
	}
	if !other.ps.Online {
		return true, &CmdError{Code: "FORBIDDEN", Message: other.ps.Callsign + " is offline."}
	}
	w.leadLocked(g, other.ps)
	return true, nil
}

// avoids reports whether anyone in a wing and a pilot have blocked each other.
func avoids(ps *PlayerSession, others []*PlayerSession) bool {
	return slices.ContainsFunc(others, func(o *PlayerSession) bool { return o.blocks(ps.ID) || ps.blocks(o.ID) })
}

func (w *World) askPartyLocked(ps *PlayerSession, id string) *CmdError {
	r := &catalog.Rules.Wing
	free := max(ps.partyAskFreeAt, w.simTime)
	if free > w.simTime+(partyAskBurst-1)*partyAskWait {
		return &CmdError{Code: "RATE_LIMITED", Message: "You are asking too many pilots. Wait a moment."}
	}
	ps.partyAskFreeAt = free + partyAskWait
	other := w.players[id]
	// A friend who does not show that they are online gets the same answer as one who isn't.
	seen := other != nil && (other.visibleIn(ps.CurrentSystemID) || ps.isFriend(id) && other.Online && other.ShowWhere)
	switch {
	case other == ps:
		return &CmdError{Code: "INVALID_INPUT", Message: "That is you."}
	case !seen:
		return &CmdError{Code: "NOT_FOUND", Message: "You can ask pilots in your system, and friends who show that they are online."}
	case ps.blocks(id):
		return &CmdError{Code: "FORBIDDEN", Message: "You blocked " + other.Callsign + ". Unblock them in Chat first."}
	case ps.party != nil && ps.party == other.party:
		return &CmdError{Code: "INVALID_INPUT", Message: other.Callsign + " flies with you already."}
	case ps.party != nil && len(ps.party.members) >= r.Most:
		return partyFull()
	}
	if slices.ContainsFunc(ps.partyAsks, func(a partyAsk) bool { return a.from == id && !a.refused && a.until > w.simTime }) {
		return w.answerPartyLocked(ps, id, true) // both asked
	}
	w.dropOldAsksLocked(other)
	known := slices.ContainsFunc(other.partyAsks, func(a partyAsk) bool { return a.from == ps.ID })
	// Whoever was refused or blocked is not told.
	if !known && !other.blocks(ps.ID) {
		if other.party != nil {
			return &CmdError{Code: "FORBIDDEN", Message: other.Callsign + " flies in another wing."}
		}
		if len(other.partyAsks) >= maxPartyAsks || avoids(other, w.matesLocked(ps)) {
			return &CmdError{Code: "LIMIT", Message: other.Callsign + " can't join you right now."}
		}
		other.partyAsks = append(other.partyAsks, partyAsk{from: ps.ID, until: w.simTime + r.AskSec})
		w.pushEvent(other, "info", ps.Callsign+" asks you to fly together.")
		other.commands++
	}
	w.pushEvent(ps, "success", "Asked "+other.Callsign+" to fly with you.")
	return nil
}

func partyFull() *CmdError {
	return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("A wing has at most %d pilots.", catalog.Rules.Wing.Most)}
}

func (w *World) dropOldAsksLocked(ps *PlayerSession) {
	ps.partyAsks = slices.DeleteFunc(ps.partyAsks, func(a partyAsk) bool { return a.until <= w.simTime })
}

func (w *World) answerPartyLocked(ps *PlayerSession, id string, yes bool) *CmdError {
	w.dropOldAsksLocked(ps)
	i := slices.IndexFunc(ps.partyAsks, func(a partyAsk) bool { return a.from == id && !a.refused })
	other := w.players[id]
	if i < 0 || other == nil || !other.Online {
		ps.partyAsks = slices.DeleteFunc(ps.partyAsks, func(a partyAsk) bool { return a.from == id && !a.refused })
		return &CmdError{Code: "NOT_FOUND", Message: "That pilot no longer asks."}
	}
	if !yes {
		ps.partyAsks[i].refused, ps.partyAsks[i].until = true, w.simTime+catalog.Rules.Wing.AskAgainSec
		return nil
	}
	if other.party != nil {
		if len(other.party.members) >= catalog.Rules.Wing.Most {
			return partyFull()
		}
		if avoids(ps, append(w.matesLocked(other), other)) {
			return &CmdError{Code: "FORBIDDEN", Message: "You can't join this wing right now."}
		}
	}
	ps.partyAsks = slices.Delete(ps.partyAsks, i, i+1)
	if ps.party != nil {
		w.leavePartyLocked(ps, "You left your wing.", ps.Callsign+" left the wing.")
	}
	if other.party == nil {
		g := &party{id: w.genID("wing"), leader: other.ID, at: other.CurrentSystemID}
		w.parties = append(w.parties, g)
		w.joinPartyLocked(g, other)
	}
	g := other.party
	w.tellPartyLocked(g, nil, "success", ps.Callsign+" flies with you now.")
	w.joinPartyLocked(g, ps)
	w.pushEvent(ps, "success", fmt.Sprintf("You fly with %s now. They see where you are until you leave.", names(w.matesLocked(ps))))
	return nil
}

func names(list []*PlayerSession) string {
	out := make([]string, len(list))
	for i, ps := range list {
		out[i] = ps.Callsign
	}
	if n := len(out); n > 1 {
		return strings.Join(out[:n-1], ", ") + " and " + out[n-1]
	}
	return strings.Join(out, "")
}

func (w *World) joinPartyLocked(g *party, ps *PlayerSession) {
	g.members = append(g.members, &partyMember{ps: ps, joinedMs: w.now().UnixMilli()})
	ps.party = g
	g.touch()
}

// leavePartyLocked takes a pilot out of their wing. It ends when one is left.
func (w *World) leavePartyLocked(ps *PlayerSession, toThem, toOthers string) {
	g := ps.party
	if g == nil {
		return
	}
	m := g.member(ps.ID)
	w.keepPartyChatLocked(ps)
	w.stopChargingLocked(m)
	g.touch()
	g.members = slices.DeleteFunc(g.members, func(o *partyMember) bool { return o == m })
	ps.party = nil
	g.calls = slices.DeleteFunc(g.calls, func(c partyCall) bool { return c.PlayerID == ps.ID })
	if toThem != "" {
		w.pushEvent(ps, "info", toThem)
	}
	if len(g.members) > 1 {
		w.tellPartyLocked(g, nil, "info", toOthers)
		if g.leader == ps.ID {
			w.passLeadLocked(g)
		}
		return
	}
	for _, last := range g.members {
		w.stopChargingLocked(last)
		w.keepPartyChatLocked(last.ps)
		last.ps.party = nil
		w.pushEvent(last.ps, "info", toOthers+" You fly alone again.")
	}
	w.parties = slices.DeleteFunc(w.parties, func(o *party) bool { return o == g })
}

// passLeadLocked gives the lead to who has been in the wing longest, those online first.
func (w *World) passLeadLocked(g *party) {
	to := g.members[0]
	for _, m := range g.members {
		if m.ps.Online {
			to = m
			break
		}
	}
	w.leadLocked(g, to.ps)
}

func (w *World) leadLocked(g *party, ps *PlayerSession) {
	if g.leader == ps.ID {
		return
	}
	for _, m := range g.members { // they chose to go where somebody else went
		w.stopChargingLocked(m)
		m.follows, m.waits = false, ""
	}
	g.leader, g.course, g.trail, g.next, g.at = ps.ID, "", nil, nil, ps.CurrentSystemID
	w.pushEvent(ps, "info", "You lead the wing now.")
	w.tellPartyLocked(g, ps, "info", ps.Callsign+" leads the wing now. Press Follow to go along.")
	g.touch()
}

// blockPartyLocked takes a pilot out of a wing in which they blocked somebody.
func (w *World) blockPartyLocked(ps, other *PlayerSession) {
	from := func(id string) func(partyAsk) bool {
		return func(a partyAsk) bool { return a.from == id && !a.refused }
	}
	ps.partyAsks, other.partyAsks = slices.DeleteFunc(ps.partyAsks, from(other.ID)), slices.DeleteFunc(other.partyAsks, from(ps.ID))
	if ps.party != nil && ps.party == other.party {
		w.leavePartyLocked(ps, "You left the wing, as you blocked "+other.Callsign+".", ps.Callsign+" left the wing.")
	}
}

// forgetPartyLocked is for a pilot who is being deleted.
func (w *World) forgetPartyLocked(ps *PlayerSession) {
	w.leavePartyLocked(ps, "", "A pilot left the wing.")
	for _, g := range w.parties {
		g.chat = slices.DeleteFunc(g.chat, func(m catalog.ChatMessage) bool { return m.FromPlayerID == ps.ID })
	}
	for _, other := range w.players {
		other.partyAsks = slices.DeleteFunc(other.partyAsks, func(a partyAsk) bool { return a.from == ps.ID })
	}
}

// partyChatLocked sends a message to a wing. It is stored like other messages, without the system its writer is in.
func (w *World) partyChatLocked(ctx context.Context, g *party, msg catalog.ChatMessage) {
	msg.Channel, msg.SystemID = catalog.ChannelWing, ""
	if g.chat = append(g.chat, msg); len(g.chat) > maxPartyChat {
		g.chat = g.chat[len(g.chat)-maxPartyChat:]
	}
	if w.store != nil {
		w.saved("chat", w.store.AppendChat(ctx, msg))
	}
	g.touch()
}

// keepPartyChatLocked keeps what a pilot can read in their wing for a while after they leave it.
func (w *World) keepPartyChatLocked(ps *PlayerSession) {
	since := ps.party.member(ps.ID).joinedMs
	var chat []catalog.ChatMessage
	for _, m := range ps.party.chat {
		if m.TS >= since {
			chat = append(chat, m)
		}
	}
	ps.pastWings = slices.DeleteFunc(ps.pastWings, func(o pastWing) bool { return o.until <= w.simTime })
	if slices.ContainsFunc(chat, func(m catalog.ChatMessage) bool { return m.FromPlayerID != ps.ID }) {
		ps.pastWings = append(ps.pastWings, pastWing{chat, w.simTime + catalog.Rules.Wing.PastChatSec})
	}
}

// pastMessagesLocked are those from wings that a pilot left a short while ago.
func (w *World) pastMessagesLocked(ps *PlayerSession) (out []catalog.ChatMessage) {
	for _, o := range ps.pastWings {
		for _, m := range o.chat {
			if o.until > w.simTime && !w.hiddenLocked(m.ID) {
				out = append(out, m)
			}
		}
	}
	return out
}

// chatsLocked are all lists that hold messages.
func (w *World) chatsLocked() []*[]catalog.ChatMessage {
	lists := []*[]catalog.ChatMessage{&w.chat}
	for _, g := range w.parties {
		lists = append(lists, &g.chat)
	}
	for _, ps := range w.players {
		for i := range ps.pastWings {
			lists = append(lists, &ps.pastWings[i].chat)
		}
	}
	return lists
}

// partyMessagesLocked are those that a pilot can read: none from before they joined.
func (w *World) partyMessagesLocked(ps *PlayerSession) []catalog.ChatMessage {
	out := []catalog.ChatMessage{}
	if ps.party == nil {
		return out
	}
	since := ps.party.member(ps.ID).joinedMs
	for _, m := range ps.party.chat {
		if m.TS >= since && !w.hiddenLocked(m.ID) {
			out = append(out, m)
		}
	}
	return out
}

func (w *World) partyMessageLocked(ps *PlayerSession, id string) (catalog.ChatMessage, bool) {
	for _, m := range append(w.partyMessagesLocked(ps), w.pastMessagesLocked(ps)...) {
		if m.ID == id {
			return m, true
		}
	}
	return catalog.ChatMessage{}, false
}

var callTexts = map[string]string{
	catalog.WingCallHelp: "Help me!", catalog.WingCallTarget: "This one.", catalog.WingCallWait: "Wait.",
	catalog.WingCallDock: "Dock.", catalog.WingCallGo: "Go!", catalog.WingCallThanks: "Thanks!",
}

// callLocked sends one of the calls that need no typing.
func (w *World) callLocked(ps *PlayerSession, call, targetID string) *CmdError {
	text, r := callTexts[call], &catalog.Rules.Wing
	if text == "" {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown call."}
	}
	g, c := ps.party, partyCall{WingCall: catalog.WingCall{PlayerID: ps.ID, Call: call, SystemID: ps.CurrentSystemID}, until: w.simTime + r.CallSec}
	if call == catalog.WingCallTarget {
		if targetID == "" && ps.Player.SelectedTargetID != nil {
			targetID = *ps.Player.SelectedTargetID
		}
		_, _, ok := w.findEntityPosLocked(w.ensureSystem(ps.CurrentSystemID), targetID)
		if !ok || ps.Player.JumpTransit != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Select what you mean first."}
		}
		c.TargetID, c.until = targetID, w.simTime+r.TargetSec
	}
	free := max(ps.callFreeAt, w.simTime)
	if free > w.simTime+(callBurst-1)*callWaitSec {
		return &CmdError{Code: "RATE_LIMITED", Message: "That was a lot of calls. Wait a moment."}
	}
	ps.callFreeAt = free + callWaitSec
	// One at a time from each pilot, but what they pointed at stays.
	g.calls = slices.DeleteFunc(g.calls, func(o partyCall) bool {
		return o.PlayerID == ps.ID && (o.Call != catalog.WingCallTarget || call == catalog.WingCallTarget)
	})
	g.nCalls++
	c.N = g.nCalls
	g.calls = append(g.calls, c)
	severity := "info"
	if call == catalog.WingCallHelp {
		severity = "warn"
		text += " (" + w.stars[ps.CurrentSystemID].Name + ")"
	}
	w.tellPartyLocked(g, ps, severity, ps.Callsign+": "+text)
	g.touch()
	return nil
}

// courseLocked notes where the leader is going, and tells the wing whose ship can't make every jump of it.
func (w *World) courseLocked(g *party, route []string) *CmdError {
	g.touch()
	if len(route) == 0 {
		g.course = ""
		return nil
	}
	leader := g.leading().ps
	for _, id := range route {
		if _, ok := w.stars[id]; !ok || !leader.knows(id) {
			return &CmdError{Code: "INVALID_INPUT", Message: "That system is not on your map."}
		}
	}
	end := route[len(route)-1]
	if g.course == end {
		return nil
	}
	g.course = end
	for _, m := range g.members {
		if !m.follows || m.ps == leader || m.ps.CurrentSystemID != leader.CurrentSystemID || isAboard(&m.ps.Player) {
			continue
		}
		reach := w.computeStats(m.ps).JumpRangeLY
		from := w.stars[leader.CurrentSystemID]
		for _, id := range route {
			to := w.stars[id]
			if d := starDist(from, to); d > reach && !m.ps.InstantJump && !w.isRelayLinkedLocked(m.ps.ID, from.ID, id) {
				w.pushEvent(m.ps, "warn", fmt.Sprintf("%s flies to %s, but your ship can't follow all the way: %s is %.0f LY from %s, and you can jump %.0f.",
					leader.Callsign, w.stars[end].Name, to.Name, d, from.Name, reach))
				w.pushEvent(leader, "warn", fmt.Sprintf("%s's ship can't make the jump from %s to %s.", m.ps.Callsign, from.Name, to.Name))
				break
			}
			from = to
		}
	}
	return nil
}

func (w *World) followLocked(g *party, m *partyMember, on bool) *CmdError {
	if !on {
		w.stopChargingLocked(m)
		m.follows, m.waits = false, ""
		g.touch()
		return nil
	}
	if g.leader == m.ps.ID {
		return &CmdError{Code: "INVALID_INPUT", Message: "You lead the wing, so the others follow you."}
	}
	m.follows = true
	w.pushEvent(m.ps, "success", fmt.Sprintf("You jump when %s does. Steer or cancel while your drive charges, and you stay.", g.leading().ps.Callsign))
	g.touch()
	return nil
}

// stopChargingLocked stops a jump that a pilot makes only because they follow.
func (w *World) stopChargingLocked(m *partyMember) {
	if sp := m.ps.Player.JumpSpool; m.charging != "" && sp != nil && sp.TargetSystemID == m.charging {
		m.ps.Player.JumpSpool = nil
		m.ps.commands++
	}
	m.charging = ""
}

func (w *World) stepPartiesLocked() {
	if len(w.parties) == 0 || w.simTime < w.partiesDue {
		return
	}
	dt := partyEverySec + math.Min(w.simTime-w.partiesDue, partyEverySec)
	if w.partiesDue == 0 {
		dt = partyEverySec
	}
	w.partiesDue = w.simTime + partyEverySec
	for _, g := range slices.Clone(w.parties) {
		w.stepPartyLocked(g, dt)
	}
}

func (w *World) stepPartyLocked(g *party, dt float64) {
	if w.solo && w.dropPretendLocked(g) {
		return
	}
	r := &catalog.Rules.Wing
	n := len(g.calls)
	if g.calls = slices.DeleteFunc(g.calls, func(c partyCall) bool { return c.until <= w.simTime }); len(g.calls) < n {
		g.touch()
	}
	for _, m := range slices.Clone(g.members) {
		if m.ps.Online {
			m.away = 0
		} else if m.away += dt; m.away >= r.AwaySec {
			w.leavePartyLocked(m.ps, "You were offline for a while, and left the wing.", m.ps.Callsign+" went offline and left the wing.")
			if len(g.members) < 2 {
				return
			}
		}
	}
	if l := g.leading(); l.away >= r.LeadAwaySec && slices.ContainsFunc(g.members, func(m *partyMember) bool { return m.ps.Online }) {
		w.passLeadLocked(g)
	}
	for _, m := range g.members {
		if m.ps.pretend {
			w.stepPretendLocked(g, m, dt)
		}
	}
	w.watchLeaderLocked(g)
	for _, m := range g.members {
		if m.ps.ID != g.leader && m.ps.Online && m.follows {
			w.stepFollowerLocked(g, m)
		}
	}
}

// watchLeaderLocked notes the jumps of the leader, so that those who are slower or busy can still go the same way.
func (w *World) watchLeaderLocked(g *party) {
	ps := g.leading().ps
	sp, jt := ps.Player.JumpSpool, ps.Player.JumpTransit
	g.next = nil
	went := func(h hop) {
		if n := len(g.trail); n > 0 && g.trail[n-1].from == h.from && slices.Equal(g.trail[n-1].route, h.route) {
			return
		}
		if g.trail = append(g.trail, h); len(g.trail) > maxTrail {
			g.trail = g.trail[1:]
		}
	}
	switch {
	case jt != nil:
		went(hop{jt.FromSystemID, routeOf(jt.TargetSystemID, jt.Stops)})
		g.at = jt.TargetSystemID
		return
	case sp != nil:
		g.next = &hop{ps.CurrentSystemID, routeOf(sp.TargetSystemID, sp.Stops)}
	}
	if ps.CurrentSystemID != g.at { // without being seen on the way
		went(hop{g.at, []string{ps.CurrentSystemID}})
		g.at = ps.CurrentSystemID
	}
	if g.course == ps.CurrentSystemID {
		g.course = ""
		g.touch()
	}
}

func routeOf(first string, rest []catalog.RelayStop) []string {
	route := []string{first}
	for _, s := range rest {
		route = append(route, s.SystemID)
	}
	return route
}

// wayAfterLeaderLocked is the next trip for a pilot who follows, or nil if they are where the leader is.
func (w *World) wayAfterLeaderLocked(g *party, ps *PlayerSession) []string {
	leader, here := g.leading().ps, ps.CurrentSystemID
	if leader.Player.JumpTransit == nil && leader.CurrentSystemID == here {
		if g.next != nil {
			return g.next.route
		}
		return nil
	}
	for _, h := range slices.Backward(g.trail) {
		if h.from == here {
			return h.route
		}
	}
	return []string{g.at} // they were elsewhere, so straight there if their ship can
}

func (w *World) stepFollowerLocked(g *party, m *partyMember) {
	ps, p := m.ps, &m.ps.Player
	if p.JumpTransit != nil {
		m.charging, m.waits = "", ""
		return
	}
	way := w.wayAfterLeaderLocked(g, ps)
	if m.charging != "" {
		switch {
		case ps.CurrentSystemID == m.charging: // there already
			m.charging = ""
		case p.JumpSpool == nil:
			m.charging = ""
			w.stopFollowingLocked(g, m, "You no longer follow "+g.leading().ps.Callsign+".")
		case way == nil || way[0] != m.charging: // the leader thought better of it
			w.stopChargingLocked(m)
		}
		return
	}
	if way == nil || way[0] == ps.CurrentSystemID || p.JumpSpool != nil {
		w.waitLocked(m, "")
		return
	}
	switch {
	case isAboard(p): // they go where their captain goes
		w.waitLocked(m, "")
		return
	case p.DockedStationID != nil:
		w.waitLocked(m, catalog.WingWaitsDocked)
		return
	case ps.Expedition != nil && ps.Expedition.UntilMs == 0:
		w.waitLocked(m, catalog.WingWaitsGround)
		return
	case ps.inCombat() || w.heldLocked(ps):
		w.waitLocked(m, catalog.WingWaitsFight)
		return
	}
	w.waitLocked(m, "")
	if err := w.jumpAfterLocked(ps, way); err != nil {
		w.stopFollowingLocked(g, m, fmt.Sprintf("You can't follow %s to %s: %s", g.leading().ps.Callsign, w.stars[way[len(way)-1]].Name, err.Message))
		w.pushEvent(g.leading().ps, "warn", ps.Callsign+" can't follow you, and stays in "+w.stars[ps.CurrentSystemID].Name+".")
		return
	}
	m.charging = way[0]
	ps.commands++
}

func (w *World) waitLocked(m *partyMember, why string) {
	if m.waits != why {
		m.waits = why
		if m.ps.party != nil {
			m.ps.party.touch()
		}
	}
}

func (w *World) stopFollowingLocked(g *party, m *partyMember, why string) {
	m.follows, m.waits = false, ""
	w.pushEvent(m.ps, "warn", why)
	g.touch()
}

// jumpAfterLocked starts the same trip for somebody who follows. It may lead where they have no chart of, as the leader
// knows the way, but never costs more than a few credits or any of their hull without being asked.
func (w *World) jumpAfterLocked(ps *PlayerSession, route []string) *CmdError {
	ps.led = true
	defer func() { ps.led = false }()
	p, stats := &ps.Player, w.computeStats(ps)
	order := p.Order
	var err *CmdError
	toll := catalog.Rules.Wing.FollowToll
	if len(route) > 1 && !ps.InstantJump {
		err = w.startRelayRoadLocked(ps, stats, route, "", &toll)
	} else {
		err = w.initiateJumpLocked(ps, stats, route[len(route)-1], &toll)
	}
	if err != nil {
		if err.Code == "CONFLICT" {
			err = &CmdError{Code: err.Code, Message: fmt.Sprintf("The tolls are more than %d cr. Jump yourself if you want to pay them.", catalog.Rules.Wing.FollowToll)}
		}
		return err
	}
	if p.JumpSpool.HullCost > 0 {
		p.JumpSpool, p.Order = nil, order
		return &CmdError{Code: "FORBIDDEN", Message: "The black hole would damage your ship. Jump yourself if you want to."}
	}
	wait := math.Max(p.JumpSpool.Duration, catalog.Rules.Wing.FollowSec)
	p.JumpSpool.Duration, p.JumpSpool.Remaining = wait, wait
	w.pushEvent(ps, "info", "You follow to "+w.stars[route[len(route)-1]].Name+".")
	return nil
}

// partyViewLocked is a pilot's wing as they see it, or nil.
func (w *World) partyViewLocked(ps *PlayerSession) *catalog.Wing {
	g := ps.party
	if g == nil {
		return nil
	}
	v := &catalog.Wing{ID: g.id, LeaderID: g.leader, Course: g.course, Chat: w.partyMessagesLocked(ps), Calls: make([]catalog.WingCall, len(g.calls))}
	for i, c := range g.calls {
		v.Calls[i] = c.WingCall
	}
	for _, m := range g.members {
		p, stats := &m.ps.Player, w.computeStats(m.ps)
		share := func(x, most float64) float64 { // in steps, so that it is not sent over and over
			if most <= 0 {
				return 0
			}
			return math.Ceil(clamp(x/most, 0, 1)*25) / 25
		}
		one := catalog.WingMember{
			PlayerID: m.ps.ID, Callsign: m.ps.Callsign, Online: m.ps.Online, SystemID: m.ps.CurrentSystemID, HullID: p.HullID,
			Hull: share(p.Hull, stats.MaxHull), Shield: share(p.Shield, stats.MaxShield), Docked: p.DockedStationID != nil,
			Fighting: m.ps.inCombat(), Follows: m.follows, Waits: m.waits,
		}
		if p.JumpTransit != nil {
			one.JumpingTo = p.JumpTransit.TargetSystemID
		}
		v.Members = append(v.Members, one)
	}
	return v
}

func (w *World) partyAsksViewLocked(ps *PlayerSession) []catalog.WingAsk {
	out := []catalog.WingAsk{}
	for _, a := range ps.partyAsks {
		if other := w.players[a.from]; other != nil && other.Online && !a.refused && a.until > w.simTime {
			with := make([]string, 0, 5)
			for _, mate := range w.matesLocked(other) {
				with = append(with, mate.Callsign)
			}
			out = append(out, catalog.WingAsk{PlayerID: a.from, Callsign: other.Callsign, With: with})
		}
	}
	return out
}
