package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

// Friends are pairs of pilots who both said yes. They can show where they are, and open stations, docks and relays to
// each other. Each pilot's save holds the IDs of their friends, never a name, so that nothing is left of somebody who is renamed or deleted.

const (
	maxFriends       = 50
	maxFriendAsks    = 30                  // that wait for an answer from one pilot
	friendAskKept    = 30 * 24 * time.Hour // also how long a "no" holds
	friendAskBurst   = 10                  // in a row, then one every friendAskWaitSec
	friendAskWaitSec = 60.0
)

// friendAsk waits for an answer in the save of the pilot who was asked.
type friendAsk struct {
	PlayerID string `json:"playerId"`
	AtMs     int64  `json:"atMs"`
	Refused  bool   `json:"refused,omitempty"` // kept, so that asking again does nothing
}

func (ps *PlayerSession) isFriend(id string) bool { return slices.Contains(ps.Friends, id) }

// mayUseLocked says whether a pilot may dock at a station of another and use its relay. An empty ID stands for a stranger.
func (w *World) mayUseLocked(st *catalog.SharedModularStructure, playerID string) bool {
	switch st.AccessMode {
	case catalog.AccessPublic:
		return true
	case catalog.AccessFriends:
		return st.OwnerID == playerID || w.friendsLocked(st.OwnerID, playerID)
	}
	return st.OwnerID == playerID
}

func (w *World) friendsLocked(a, b string) bool {
	ps := w.players[a]
	return ps != nil && ps.isFriend(b)
}

func (ps *PlayerSession) dropAsk(id string) bool {
	n := len(ps.FriendAsks)
	ps.FriendAsks = slices.DeleteFunc(ps.FriendAsks, func(a friendAsk) bool { return a.PlayerID == id })
	return len(ps.FriendAsks) < n
}

// friendCommandLocked handles the commands about friends, and reports whether head is one.
func (w *World) friendCommandLocked(ctx context.Context, ps *PlayerSession, head string, raw json.RawMessage) (bool, *CmdError) {
	switch head {
	case "ASK_FRIEND", "ANSWER_FRIEND", "DROP_FRIEND", "HIDE_WHERE":
	default:
		return false, nil
	}
	var c struct {
		Callsign string `json:"callsign"`
		PlayerID string `json:"playerId"`
		Yes      bool   `json:"yes"`
		On       bool   `json:"on"`
	}
	if json.Unmarshal(raw, &c) != nil || len(c.PlayerID) > maxTargetID || len(c.Callsign) > maxTargetID {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid command."}
	}
	switch head {
	case "ASK_FRIEND":
		return true, w.askFriendLocked(ctx, ps, strings.TrimSpace(c.Callsign))
	case "ANSWER_FRIEND":
		return true, w.answerFriendLocked(ctx, ps, c.PlayerID, c.Yes)
	case "DROP_FRIEND":
		w.unfriendLocked(ctx, ps, c.PlayerID)
	case "HIDE_WHERE":
		ps.ShowWhere = !c.On
	}
	return true, nil
}

func (w *World) askFriendLocked(ctx context.Context, ps *PlayerSession, callsign string) *CmdError {
	if ps.Guest {
		return &CmdError{Code: "FORBIDDEN", Message: "Guests can't have friends yet. Open settings and set a password first."}
	}
	free := max(ps.askFreeAt, w.simTime)
	if free > w.simTime+(friendAskBurst-1)*friendAskWaitSec {
		return &CmdError{Code: "RATE_LIMITED", Message: "You are asking too many pilots. Wait a minute."}
	}
	ps.askFreeAt = free + friendAskWaitSec
	var other *PlayerSession
	for _, p := range w.players {
		if strings.EqualFold(p.Callsign, callsign) {
			other = p
			break
		}
	}
	switch {
	case other == nil:
		return &CmdError{Code: "NOT_FOUND", Message: "No pilot has that name. Check how it is written."}
	case other == ps:
		return &CmdError{Code: "INVALID_INPUT", Message: "That is you."}
	case ps.isFriend(other.ID):
		return &CmdError{Code: "INVALID_INPUT", Message: other.Callsign + " is your friend already."}
	case ps.blocks(other.ID):
		return &CmdError{Code: "FORBIDDEN", Message: "You blocked " + other.Callsign + ". Unblock them in Chat first."}
	case other.Guest:
		return &CmdError{Code: "FORBIDDEN", Message: other.Callsign + " plays without a password, and needs one to have friends."}
	case len(ps.Friends) >= maxFriends:
		return tooManyFriends()
	}
	now := w.now().UnixMilli()
	if i := slices.IndexFunc(ps.FriendAsks, func(a friendAsk) bool { return a.PlayerID == other.ID }); i >= 0 && !ps.FriendAsks[i].Refused {
		return w.answerFriendLocked(ctx, ps, other.ID, true) // both asked
	}
	ps.dropAsk(other.ID)
	other.FriendAsks = slices.DeleteFunc(other.FriendAsks, func(a friendAsk) bool { return now-a.AtMs > friendAskKept.Milliseconds() })
	waiting := 0
	for _, a := range other.FriendAsks {
		if !a.Refused {
			waiting++
		}
	}
	known := slices.ContainsFunc(other.FriendAsks, func(a friendAsk) bool { return a.PlayerID == ps.ID })
	// Whoever was refused or blocked is not told.
	if !known && !other.blocks(ps.ID) {
		if waiting >= maxFriendAsks || len(other.Friends) >= maxFriends {
			return &CmdError{Code: "LIMIT", Message: other.Callsign + " can't take more friends right now."}
		}
		other.FriendAsks = append(other.FriendAsks, friendAsk{PlayerID: ps.ID, AtMs: now})
		w.pushEvent(other, "info", ps.Callsign+" wants to be your friend. Open Chat, then Friends, to answer.")
		w.savePlayerLocked(ctx, other)
		other.commands++
	}
	w.pushEvent(ps, "success", "Asked "+other.Callsign+". You are friends once they say yes.")
	return nil
}

func tooManyFriends() *CmdError {
	return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("You can have %d friends. Remove one first.", maxFriends)}
}

func (w *World) answerFriendLocked(ctx context.Context, ps *PlayerSession, id string, yes bool) *CmdError {
	i := slices.IndexFunc(ps.FriendAsks, func(a friendAsk) bool { return a.PlayerID == id && !a.Refused })
	other := w.players[id]
	if i < 0 || other == nil {
		return &CmdError{Code: "NOT_FOUND", Message: "That pilot no longer asks."}
	}
	if !yes {
		ps.FriendAsks[i].Refused, ps.FriendAsks[i].AtMs = true, w.now().UnixMilli()
		return nil
	}
	if ps.Guest {
		return &CmdError{Code: "FORBIDDEN", Message: "Guests can't have friends yet. Open settings and set a password first."}
	}
	if len(ps.Friends) >= maxFriends {
		return tooManyFriends()
	}
	if len(other.Friends) >= maxFriends {
		return &CmdError{Code: "LIMIT", Message: other.Callsign + " can't take more friends right now."}
	}
	ps.dropAsk(id)
	other.dropAsk(ps.ID)
	ps.Friends, other.Friends = append(ps.Friends, id), append(other.Friends, ps.ID)
	w.pushEvent(ps, "success", "You and "+other.Callsign+" are friends now.")
	w.pushEvent(other, "success", ps.Callsign+" said yes. You are friends now.")
	w.savePlayerLocked(ctx, ps)
	w.savePlayerLocked(ctx, other)
	other.commands++
	return nil
}

// unfriendLocked ends a friendship and tells nobody.
func (w *World) unfriendLocked(ctx context.Context, ps *PlayerSession, id string) {
	other := w.players[id]
	if other == nil || !ps.isFriend(id) {
		return
	}
	ps.Friends = slices.DeleteFunc(ps.Friends, func(x string) bool { return x == id })
	other.Friends = slices.DeleteFunc(other.Friends, func(x string) bool { return x == ps.ID })
	for _, p := range []*PlayerSession{ps, other} {
		p.commands++
		w.savePlayerLocked(ctx, p)
	}
}

// blockFriendLocked ends a friendship, and what the two asked each other. A "no" of the other's still holds.
func (w *World) blockFriendLocked(ctx context.Context, ps, other *PlayerSession) {
	w.unfriendLocked(ctx, ps, other.ID)
	ps.dropAsk(other.ID)
	if slices.ContainsFunc(other.FriendAsks, func(a friendAsk) bool { return a.PlayerID == ps.ID && !a.Refused }) {
		other.dropAsk(ps.ID)
		other.commands++
		w.savePlayerLocked(ctx, other)
	}
}

// forgetFriendLocked takes a pilot who is being deleted out of everyone else's save.
func (w *World) forgetFriendLocked(ctx context.Context, id string) {
	for _, other := range w.players {
		w.unfriendLocked(ctx, other, id)
		if other.dropAsk(id) {
			other.commands++
			w.savePlayerLocked(ctx, other)
		}
	}
}

// friendsExportLocked names a pilot's friends, who asked them, and whom they asked. That somebody said no is left out.
func (w *World) friendsExportLocked(ps *PlayerSession) map[string]any {
	names := func(list []catalog.Friend) []string {
		out := make([]string, len(list))
		for i, f := range list {
			out[i] = f.Callsign
		}
		return out
	}
	asked := []string{}
	for _, other := range w.players {
		if slices.ContainsFunc(other.FriendAsks, func(a friendAsk) bool { return a.PlayerID == ps.ID }) {
			asked = append(asked, other.Callsign)
		}
	}
	slices.Sort(asked)
	return map[string]any{"friends": names(w.friendsViewLocked(ps)), "askedYou": names(w.friendAsksViewLocked(ps)), "youAsked": asked}
}

// mendFriendsLocked drops friendships that only one of the two saves holds, once everyone is loaded.
func (w *World) mendFriendsLocked() {
	for _, ps := range w.players {
		ps.Friends = slices.DeleteFunc(ps.Friends, func(id string) bool { return !w.friendsLocked(id, ps.ID) })
		ps.FriendAsks = slices.DeleteFunc(ps.FriendAsks, func(a friendAsk) bool { return w.players[a.PlayerID] == nil })
	}
}

// friendsViewLocked lists a pilot's friends by name, those online first. Whoever has not chosen to show it looks offline.
func (w *World) friendsViewLocked(ps *PlayerSession) []catalog.Friend {
	out := make([]catalog.Friend, 0, len(ps.Friends))
	for _, id := range ps.Friends {
		other := w.players[id]
		if other == nil {
			continue
		}
		f := catalog.Friend{PlayerID: id, Callsign: other.Callsign}
		if other.Online && other.ShowWhere {
			f.Online, f.SystemID = true, other.CurrentSystemID
		}
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b catalog.Friend) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Callsign), strings.ToLower(b.Callsign))
	})
	return out
}

// friendAsksViewLocked lists who waits for this pilot's answer.
func (w *World) friendAsksViewLocked(ps *PlayerSession) []catalog.Friend {
	out := []catalog.Friend{}
	oldest := w.now().Add(-friendAskKept).UnixMilli()
	for _, a := range ps.FriendAsks {
		if other := w.players[a.PlayerID]; other != nil && !a.Refused && a.AtMs >= oldest {
			out = append(out, catalog.Friend{PlayerID: a.PlayerID, Callsign: other.Callsign})
		}
	}
	return out
}
