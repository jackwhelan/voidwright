package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
)

const (
	maxStructureName   = 48
	maxBlueprintCopies = 20
	chatBurst          = 5 // messages in a row, then one every chatEverySec
	chatEverySec       = 3.0
)

func (w *World) dispatchMultiplayerLocked(ps *PlayerSession, cmdType string, raw json.RawMessage) (bool, *CmdError) {
	ctx := context.Background()
	now := time.Now().UnixMilli()

	if did, err := w.friendCommandLocked(ctx, ps, cmdType, raw); did {
		return true, err
	}
	if did, err := w.partyCommandLocked(ps, cmdType, raw); did {
		return true, err
	}
	switch cmdType {
	case "SEND_CHAT":
		var c struct {
			Channel string `json:"channel"`
			Text    string `json:"text"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid chat message."}
		}
		text := strings.TrimSpace(c.Text)
		if text == "" || utf8.RuneCountInString(text) > 280 {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Chat message must be 1-280 chars."}
		}
		if w.chatClosed {
			return true, &CmdError{Code: "FORBIDDEN", Message: "Chat is closed for now."}
		}
		if ps.MutedUntilMs > now {
			return true, &CmdError{Code: "FORBIDDEN", Message: "You are muted in chat for another " + hoursLeft(ps.MutedUntilMs-now) + "."}
		}
		if w.pausedLocked(ps, now) {
			return true, &CmdError{Code: "FORBIDDEN", Message: "You cannot write in chat until we have looked at your messages that others reported."}
		}
		if err := w.mayWriteLocked(ps, text, TextChat); err != nil {
			return true, err
		}
		if c.Channel == catalog.ChannelWing && ps.party == nil {
			return true, &CmdError{Code: "FORBIDDEN", Message: "You are not in a wing any more."}
		}
		free := math.Max(ps.chatFreeAt, w.simTime)
		if free > w.simTime+(chatBurst-1)*chatEverySec {
			return true, &CmdError{Code: "RATE_LIMITED", Message: "You are sending messages too fast. Wait a moment."}
		}
		ps.chatFreeAt = free + chatEverySec
		ch := "system"
		if c.Channel == "global" {
			ch = "global"
		}
		msg := catalog.ChatMessage{
			ID: w.genID("chat"), Channel: ch, SystemID: ps.CurrentSystemID,
			FromPlayerID: ps.ID, FromCallsign: ps.Callsign, Text: text, TS: now,
		}
		if c.Channel == catalog.ChannelWing {
			w.partyChatLocked(ctx, ps.party, msg)
			return true, nil
		}
		w.chat = append(w.chat, msg)
		if len(w.chat) > 100 {
			w.chat = w.chat[len(w.chat)-100:]
		}
		if w.store != nil {
			w.saved("chat", w.store.AppendChat(ctx, msg))
		}
		if w.broadcastFn != nil {
			recipients := make(map[string]bool)
			for id, p := range w.players {
				if p.Online && (ch == "global" || p.CurrentSystemID == ps.CurrentSystemID) && !p.blocks(ps.ID) {
					recipients[id] = true
				}
			}
			w.broadcastFn(BroadcastEvent{Type: "chat", Recipients: recipients, Payload: msg})
		}
		return true, nil

	case "REPORT_CHAT":
		return true, w.reportChatLocked(ctx, ps, raw, now)
	case "ACCEPT_RULES":
		var c struct {
			Version int `json:"version"`
		}
		if json.Unmarshal(raw, &c) != nil || !w.acceptRulesLocked(ps, c.Version) {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "The rules have changed. Update the game to read the new ones."}
		}
		return true, nil
	case "REPORT":
		return true, w.reportNameLocked(ctx, ps, raw, now)
	case "DISMISS_NOTICES":
		var c struct {
			ThroughMs int64 `json:"throughMs"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid time."}
		}
		ps.dismissNoticesLocked(c.ThroughMs)
		return true, nil
	case "BLOCK_PLAYER":
		return true, w.blockPlayerLocked(ps, raw)

	case "SET_PHONE":
		return true, w.setPhoneLocked(ps, raw)
	case "TRY_PHONE":
		return true, w.tryPhoneLocked(ps)

	case "PLACE_MARKET_ORDER":
		ps.trades++
		now := w.now().UnixMilli()
		w.expireOrdersLocked(ctx, now) // or it could trade with one that the next sweep takes away
		return true, w.placeMarketOrderLocked(ctx, ps, raw, now)
	case "CANCEL_MARKET_ORDER":
		ps.trades++
		return true, w.cancelMarketOrderLocked(ctx, ps, raw)
	case "SET_MARKET_TAX":
		return true, w.setMarketTaxLocked(ctx, ps, raw)

	case "P2P_TRANSFER":
		var c struct {
			TargetCallsign string             `json:"targetCallsign"`
			Credits        float64            `json:"credits"`
			ResourceID     catalog.ResourceID `json:"resourceId"`
			Quantity       float64            `json:"quantity"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid transfer."}
		}
		var target *PlayerSession
		for _, p := range w.players {
			if strings.EqualFold(p.Callsign, strings.TrimSpace(c.TargetCallsign)) {
				target = p
				break
			}
		}
		if target == nil || target.ID == ps.ID {
			return true, &CmdError{Code: "NOT_FOUND", Message: "Recipient not found."}
		}
		if ps.CurrentSystemID != target.CurrentSystemID || ps.Player.DockedStationID == nil || target.Player.DockedStationID == nil {
			return true, &CmdError{Code: "NOT_DOCKED", Message: "Both pilots must be docked in the same system."}
		}
		if !isWholeInRange(c.Credits, 0, maxTradeCredits) || !isWholeInRange(c.Quantity, 0, maxOrderQuantity) {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid transfer amount."}
		}
		amt, q := int64(c.Credits), int(c.Quantity)
		if amt == 0 && q == 0 {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Nothing to transfer."}
		}
		if err := w.mayGiveLocked(ps); err != nil {
			return true, err
		}
		if ps.Player.Credits < amt {
			return true, &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
		}
		if q > 0 {
			if ps.Player.Cargo[c.ResourceID] < q {
				return true, &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient cargo."}
			}
			if w.cargoFitLocked(target, c.ResourceID) < q {
				return true, &CmdError{Code: "CARGO_FULL", Message: target.Callsign + " doesn't have enough cargo space."}
			}
			removeCargo(ps, c.ResourceID, q)
			target.Player.Cargo[c.ResourceID] += q
		}
		ps.Player.Credits -= amt
		target.Player.Credits += amt
		entries := append(
			moveEntries("player:"+ps.ID, "player:"+target.ID, "credits", amt),
			moveEntries("player:"+ps.ID, "player:"+target.ID, string(c.ResourceID), int64(q))...,
		)
		w.recordLedger(ctx, "p2p_transfer", entries)
		w.savePlayerLocked(ctx, target)
		return true, nil

	case "CREATE_CONTRACT":
		return true, w.createContractLocked(ctx, ps, raw)
	case "ACCEPT_CONTRACT":
		return true, w.acceptContractLocked(ctx, ps, raw)
	case "COMPLETE_CONTRACT":
		return true, w.completeContractLocked(ctx, ps, raw)
	case "CANCEL_CONTRACT":
		return true, w.cancelContractLocked(ctx, ps, raw)

	case "MINT_BPC":
		var c struct {
			Name string                          `json:"name"`
			Grid map[string]catalog.GridTileType `json:"grid"`
			Runs int                             `json:"runs"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid BPC payload."}
		}
		unlocked := make(map[catalog.ResearchID]bool, len(ps.UnlockedResearch))
		for _, r := range ps.UnlockedResearch {
			unlocked[r] = true
		}
		val := modular.ValidateModularGrid(c.Grid, unlocked)
		if !val.Valid {
			return true, &CmdError{Code: "GRID_INVALID", Message: val.Errors[0]}
		}
		if utf8.RuneCountInString(strings.TrimSpace(c.Name)) > maxStructureName {
			return true, &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("Names are up to %d characters.", maxStructureName)}
		}
		if len(w.bpcs[ps.ID]) >= maxBlueprintCopies {
			return true, &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can keep %d blueprint copies. Build from one first.", maxBlueprintCopies)}
		}
		runs := c.Runs
		if runs <= 0 || runs > 10 {
			runs = 3
		}
		bpc := catalog.BlueprintCopy{
			ID: w.genID("bpc"), Hash: modular.HashBlueprintGrid(c.Grid),
			Name: strings.TrimSpace(c.Name), CreatorCallsign: ps.Callsign,
			Grid: c.Grid, RunsRemaining: runs, MaxRuns: runs,
		}
		if bpc.Name == "" {
			bpc.Name = "Modular BPC"
		}
		w.bpcs[ps.ID] = append(w.bpcs[ps.ID], bpc)
		if w.store != nil {
			js, _ := json.Marshal(bpc.Grid)
			w.saved("blueprint", w.store.SaveBPC(ctx, ps.ID, bpc, string(js), now))
		}
		return true, nil

	case "BUILD_FROM_BPC":
		var c struct {
			BPCID string `json:"bpcId"`
			Name  string `json:"name"`
		}
		_ = json.Unmarshal(raw, &c)
		list := w.bpcs[ps.ID]
		for i := range list {
			if list[i].ID != c.BPCID || list[i].RunsRemaining <= 0 {
				continue
			}
			nm := strings.TrimSpace(c.Name)
			if nm == "" {
				nm = list[i].Name
			}
			if err := w.buildStructureLocked(ps, nm, list[i].Grid); err != nil {
				return true, err
			}
			list[i].RunsRemaining--
			if w.store != nil {
				js, _ := json.Marshal(list[i].Grid)
				w.saved("blueprint", w.store.SaveBPC(ctx, ps.ID, list[i], string(js), now))
			}
			if list[i].RunsRemaining <= 0 {
				w.bpcs[ps.ID] = append(list[:i], list[i+1:]...)
			}
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "BPC not found."}

	case "SET_RELAY_ACCESS":
		var c struct {
			StructureID string             `json:"structureId"`
			AccessMode  catalog.AccessMode `json:"accessMode"`
			TollCredits float64            `json:"tollCredits"`
		}
		if json.Unmarshal(raw, &c) != nil || !slices.Contains([]catalog.AccessMode{catalog.AccessPublic, catalog.AccessFriends, catalog.AccessPrivate}, c.AccessMode) {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid relay access mode."}
		}
		if !isFinite(c.TollCredits) || c.TollCredits < 0 || c.TollCredits > 50000 {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid toll amount."}
		}
		if isPort(c.StructureID) {
			return true, w.changePortLocked(ps, c.StructureID, func(p *catalog.Port) { p.Access = c.AccessMode })
		}
		for i := range w.sharedStructures {
			st := &w.sharedStructures[i]
			if st.ID != c.StructureID {
				continue
			}
			if st.OwnerID != ps.ID {
				return true, &CmdError{Code: "FORBIDDEN", Message: "Only structure owner may configure relay tolls."}
			}
			st.AccessMode = c.AccessMode
			st.TollCredits = int64(math.Round(c.TollCredits))
			if w.store != nil {
				js, _ := json.Marshal(st.ModularStructure)
				w.saved("station", w.store.SaveSharedStructure(ctx, *st, string(js)))
			}
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "Structure not found."}
	}

	return false, nil
}
