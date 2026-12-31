package sim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	chatDays       = 30 // how long messages and reports are kept
	maxBlocked     = 200
	reportBurst    = 5 // reports in a row, then one every reportEverySec
	reportEverySec = 60.0
	// MaxMuteHours is a year.
	MaxMuteHours = 24 * 365
)

var (
	reportReasons   = []string{"abuse", "spam", "other"}
	ErrInvalidMute  = fmt.Errorf("hours must be between 1 and %d", MaxMuteHours)
	ErrChatNotFound = errors.New("no message with that ID is shown to players any more")
)

func hoursLeft(ms int64) string {
	if h := int64(math.Ceil(float64(ms) / 3_600_000)); h > 1 {
		return fmt.Sprintf("%d hours", h)
	}
	return "hour"
}

// blocks reports whether a player has blocked another.
func (ps *PlayerSession) blocks(id string) bool {
	return slices.ContainsFunc(ps.Blocked, func(b catalog.BlockedPilot) bool { return b.PlayerID == id })
}

// reportChatLocked files a complaint about a message the player can read, for the operator.
func (w *World) reportChatLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage, now int64) *CmdError {
	var c struct {
		MessageID string `json:"messageId"`
		Reason    string `json:"reason"`
	}
	if json.Unmarshal(raw, &c) != nil || !slices.Contains(reportReasons, c.Reason) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid report."}
	}
	i := slices.IndexFunc(w.chat, func(m catalog.ChatMessage) bool {
		return m.ID == c.MessageID && (m.Channel == "global" || m.SystemID == ps.CurrentSystemID)
	})
	if i < 0 {
		return &CmdError{Code: "NOT_FOUND", Message: "That message is gone."}
	}
	m := w.chat[i]
	if m.FromPlayerID == ps.ID {
		return &CmdError{Code: "INVALID_INPUT", Message: "You cannot report yourself."}
	}
	free := math.Max(ps.reportFreeAt, w.simTime)
	if free > w.simTime+(reportBurst-1)*reportEverySec {
		return &CmdError{Code: "RATE_LIMITED", Message: "You are reporting too fast. Wait a minute."}
	}
	ps.reportFreeAt = free + reportEverySec
	if w.store != nil {
		w.saved("chat report", w.store.SaveChatReport(ctx, store.ChatReport{
			ID: w.genID("report"), MessageID: m.ID, Channel: m.Channel, Text: m.Text, SentAtMs: m.TS,
			ReportedID: m.FromPlayerID, ReportedCallsign: m.FromCallsign,
			ReporterID: ps.ID, ReporterCallsign: ps.Callsign, Reason: c.Reason, CreatedAtMs: now,
		}))
	}
	slog.Info("a chat message was reported: see chat-reports", "message", m.ID, "reason", c.Reason)
	w.pushEvent(ps, "success", "Report sent. The server's operator will look at the message.")
	return nil
}

func (w *World) blockPlayerLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		PlayerID string `json:"playerId"`
		On       bool   `json:"on"`
	}
	if json.Unmarshal(raw, &c) != nil || c.PlayerID == ps.ID {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid pilot to block."}
	}
	if !c.On {
		ps.Blocked = slices.DeleteFunc(ps.Blocked, func(b catalog.BlockedPilot) bool { return b.PlayerID == c.PlayerID })
		return nil
	}
	other := w.players[c.PlayerID]
	if other == nil {
		return &CmdError{Code: "NOT_FOUND", Message: "That pilot no longer exists."}
	}
	if ps.blocks(other.ID) {
		return nil
	}
	if len(ps.Blocked) >= maxBlocked {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can block %d pilots. Unblock one first.", maxBlocked)}
	}
	ps.Blocked = append(ps.Blocked, catalog.BlockedPilot{PlayerID: other.ID, Callsign: other.Callsign})
	return nil
}

// ChatReports returns the reports of the last chatDays days, newest first.
func (w *World) ChatReports(ctx context.Context) ([]store.ChatReport, error) {
	if w.store == nil {
		return nil, nil
	}
	w.WaitForSaves()
	all, err := w.store.LoadChatReports(ctx)
	oldest := w.now().AddDate(0, 0, -chatDays).UnixMilli()
	return slices.DeleteFunc(all, func(r store.ChatReport) bool { return r.CreatedAtMs < oldest }), err
}

// Mute keeps a player out of chat for some hours. 0 lets them back in.
func (w *World) Mute(callsign string, hours int) (string, error) {
	if hours < 0 || hours > MaxMuteHours {
		return "", ErrInvalidMute
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.playerNamedLocked(callsign)
	if ps == nil {
		return "", ErrPlayerNotFound
	}
	result := ps.Callsign + " can chat again"
	ps.MutedUntilMs = 0
	if hours > 0 {
		ps.MutedUntilMs = w.now().Add(time.Duration(hours) * time.Hour).UnixMilli()
		result = fmt.Sprintf("%s cannot chat for %s", ps.Callsign, plainHours(hours))
		w.pushEvent(ps, "warn", "Shard operator muted you in chat for "+plainHours(hours)+".")
	} else {
		w.pushEvent(ps, "info", "Shard operator let you chat again.")
	}
	w.savePlayerLocked(context.Background(), ps)
	return result, nil
}

func plainHours(n int) string {
	if n == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", n)
}

// RemoveChat takes a message away from everyone. Reports keep their copy of it.
func (w *World) RemoveChat(id string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	i := slices.IndexFunc(w.chat, func(m catalog.ChatMessage) bool { return m.ID == id })
	if i < 0 {
		return "", ErrChatNotFound
	}
	from := w.chat[i].FromCallsign
	w.chat = slices.Delete(w.chat, i, i+1)
	if w.store != nil {
		w.saved("chat removal", w.store.DeleteChat(context.Background(), id))
	}
	return "Removed the message from " + from, nil
}

// DeletePlayer erases a player for good and returns once that is in the database. Their open
// business with others is settled first, as if they had cancelled it. Their stations pass to
// the Free Settlers. If the database fails, it can be called again.
func (w *World) DeletePlayer(ctx context.Context, id, callsign string) error {
	w.mu.Lock()
	w.settleDeletedLocked(ctx, id, callsign)
	var result <-chan error
	if w.store != nil {
		result = w.store.DeletePlayerSoon(id, callsign)
	}
	w.mu.Unlock()
	if result == nil {
		return nil
	}
	select {
	case err := <-result:
		return err
	case <-time.After(20 * time.Second): // it still happens once the database is back
		return errors.New("the database does not answer")
	}
}

func (w *World) settleDeletedLocked(ctx context.Context, id, callsign string) {
	ps := w.players[id]
	if ps == nil { // their save could not be read, or deleting them failed before
		ps = w.newDefaultSession(id, callsign)
		ps.Player.Credits = 0
		w.players[id] = ps
	}
	for i := len(w.orders) - 1; i >= 0; i-- {
		if w.orders[i].OwnerID == id {
			w.closeOrderLocked(ctx, i)
		}
	}
	for _, ct := range slices.Clone(w.contracts) {
		if ct.Kind == "move" {
			w.leaveMoveLocked(ctx, id, ct.ID)
		} else if ct.IssuerID == id || ct.AssigneeID != nil && *ct.AssigneeID == id {
			raw, _ := json.Marshal(map[string]string{"contractId": ct.ID})
			w.cancelContractLocked(ctx, ps, raw)
		}
	}
	w.recordLedger(ctx, "account_deleted", moveEntries("player:"+id, "npc:deleted", "credits", ps.Player.Credits))

	w.releaseHoldingsLocked(id)
	w.forgetFormerLocked(id)
	for sysID, d := range w.discoveries {
		if d.FirstChartedBy == callsign {
			d.FirstChartedBy = store.FormerPilot
			w.discoveries[sysID] = d
		}
	}
	helped := false
	for _, r := range w.landmarkState.Relays {
		for i := range r.Helpers {
			if h := &r.Helpers[i]; h.ID == id {
				h.ID, h.Name, helped = "", store.FormerPilot, true
			}
		}
	}
	if helped {
		w.saveLandmarksLocked()
	}
	for sysID, inst := range w.systems {
		renamed := false
		for i := range inst.State.Wrecks {
			if wr := &inst.State.Wrecks[i]; wr.Name == playerWreckName(callsign) {
				wr.Name, renamed = playerWreckName(store.FormerPilot), true
			}
		}
		if renamed {
			w.saveSystemDeltaLocked(ctx, sysID)
		}
	}
	w.chat = slices.DeleteFunc(w.chat, func(m catalog.ChatMessage) bool { return m.FromPlayerID == id })
	delete(w.bpcs, id)
	w.unsettleLocked(ps)
	delete(w.players, id)
	for _, other := range w.players {
		if other.blocks(id) {
			other.Blocked = slices.DeleteFunc(other.Blocked, func(b catalog.BlockedPilot) bool { return b.PlayerID == id })
			w.savePlayerLocked(ctx, other)
		}
	}
}

// releaseHoldingsLocked decides what becomes of what a deleted player built. Stations and relays, which
// others use, pass to the Free Settlers, and so do colonies with enough people. The rest goes with the player.
func (w *World) releaseHoldingsLocked(id string) {
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.OwnerID != id {
			continue
		}
		w.giveToSettlersLocked(st)
	}
	ps := w.players[id]
	for at := len(ps.Outposts) - 1; at >= 0; at-- {
		if op := &ps.Outposts[at]; op.Hex != nil && op.Population > catalog.NPCs.Growth.ClosesAt {
			w.releaseAsLocked(ps, at, "", false, 0)
		}
	}
}

func playerWreckName(callsign string) string { return callsign + " Wreck" }
