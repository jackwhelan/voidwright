package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func (w *World) dispatchMultiplayerLocked(ps *PlayerSession, cmdType string, raw json.RawMessage) (bool, *CmdError) {
	ctx := context.Background()
	now := time.Now().UnixMilli()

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
		if len(text) == 0 || len(text) > 280 {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Chat message must be 1-280 chars."}
		}
		ch := "system"
		if c.Channel == "global" {
			ch = "global"
		}
		msg := catalog.ChatMessage{
			ID: w.genID("chat"), Channel: ch, SystemID: ps.CurrentSystemID,
			FromPlayerID: ps.ID, FromCallsign: ps.Callsign, Text: text, TS: now,
		}
		w.chat = append(w.chat, msg)
		if len(w.chat) > 100 {
			w.chat = w.chat[len(w.chat)-100:]
		}
		if w.store != nil {
			_ = w.store.AppendChat(ctx, msg)
		}
		if w.broadcastFn != nil {
			var recipients map[string]bool
			if ch == "system" {
				recipients = make(map[string]bool)
				for id, p := range w.players {
					if p.Online && p.CurrentSystemID == ps.CurrentSystemID {
						recipients[id] = true
					}
				}
			}
			w.broadcastFn(BroadcastEvent{Type: "chat", Recipients: recipients, Payload: msg})
		}
		return true, nil

	case "PLACE_MARKET_ORDER":
		var c struct {
			Side       string             `json:"side"`
			ResourceID catalog.ResourceID `json:"resourceId"`
			Price      float64            `json:"price"`
			Quantity   float64            `json:"quantity"`
		}
		if json.Unmarshal(raw, &c) != nil || (c.Side != "buy" && c.Side != "sell") ||
			!isFinite(c.Price) || c.Price <= 0 || math.Floor(c.Price) != c.Price ||
			!isFinite(c.Quantity) || c.Quantity <= 0 || math.Floor(c.Quantity) != c.Quantity {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid order parameters."}
		}
		if _, ok := catalog.Resources[c.ResourceID]; !ok {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Unknown resource."}
		}
		inst := w.ensureSystem(ps.CurrentSystemID)
		if !w.hasDockedMarket(ps, inst) {
			return true, &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to place orders."}
		}
		price, qty := int64(c.Price), int(c.Quantity)
		escrowCr := price * int64(qty)
		if c.Side == "buy" {
			if ps.Player.Credits < escrowCr {
				return true, &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits for buy escrow."}
			}
			ps.Player.Credits -= escrowCr
			w.recordLedger(ctx, "order_escrow_buy", []store.LedgerEntry{
				{Account: "player:" + ps.ID, Asset: "credits", Debit: escrowCr},
				{Account: "escrow:orders", Asset: "credits", Credit: escrowCr},
			})
		} else {
			if ps.Player.Cargo[c.ResourceID] < qty {
				return true, &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient cargo for sell escrow."}
			}
			ps.Player.Cargo[c.ResourceID] -= qty
			if ps.Player.Cargo[c.ResourceID] <= 0 {
				delete(ps.Player.Cargo, c.ResourceID)
			}
			w.recordLedger(ctx, "order_escrow_sell", []store.LedgerEntry{
				{Account: "player:" + ps.ID, Asset: string(c.ResourceID), Debit: int64(qty)},
				{Account: "escrow:orders", Asset: string(c.ResourceID), Credit: int64(qty)},
			})
		}
		ord := catalog.MarketOrder{
			ID: w.genID("ord"), SystemID: ps.CurrentSystemID,
			OwnerID: ps.ID, OwnerCallsign: ps.Callsign, Side: c.Side,
			ResourceID: c.ResourceID, Price: price, Quantity: qty, Remaining: qty, CreatedAtMs: now,
		}
		w.orders = append(w.orders, ord)
		if w.store != nil {
			_ = w.store.SaveMarketOrder(ctx, ord, "open")
		}
		return true, nil

	case "CANCEL_MARKET_ORDER":
		var c struct {
			OrderID string `json:"orderId"`
		}
		_ = json.Unmarshal(raw, &c)
		for i := range w.orders {
			o := &w.orders[i]
			if o.ID != c.OrderID {
				continue
			}
			if o.OwnerID != ps.ID {
				return true, &CmdError{Code: "FORBIDDEN", Message: "You do not own this order."}
			}
			rem := o.Remaining
			o.Remaining = 0
			if o.Side == "buy" {
				refund := o.Price * int64(rem)
				ps.Player.Credits += refund
				w.recordLedger(ctx, "order_cancel_buy", []store.LedgerEntry{
					{Account: "escrow:orders", Asset: "credits", Debit: refund},
					{Account: "player:" + ps.ID, Asset: "credits", Credit: refund},
				})
			} else {
				ps.Player.Cargo[o.ResourceID] += rem
				w.recordLedger(ctx, "order_cancel_sell", []store.LedgerEntry{
					{Account: "escrow:orders", Asset: string(o.ResourceID), Debit: int64(rem)},
					{Account: "player:" + ps.ID, Asset: string(o.ResourceID), Credit: int64(rem)},
				})
			}
			if w.store != nil {
				_ = w.store.SaveMarketOrder(ctx, *o, "cancelled")
			}
			w.orders = append(w.orders[:i], w.orders[i+1:]...)
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "Order not found."}

	case "FILL_MARKET_ORDER":
		var c struct {
			OrderID  string  `json:"orderId"`
			Quantity float64 `json:"quantity"`
		}
		if json.Unmarshal(raw, &c) != nil || !isFinite(c.Quantity) || c.Quantity <= 0 || math.Floor(c.Quantity) != c.Quantity {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Quantity must be a positive integer."}
		}
		for i := range w.orders {
			o := &w.orders[i]
			if o.ID != c.OrderID || o.Remaining <= 0 {
				continue
			}
			if o.SystemID != ps.CurrentSystemID {
				return true, &CmdError{Code: "FORBIDDEN", Message: "Must be in same system to fill order."}
			}
			fill := int(c.Quantity)
			if fill > o.Remaining {
				fill = o.Remaining
			}
			totalCr := o.Price * int64(fill)
			owner := w.players[o.OwnerID]
			if o.Side == "sell" {
				if ps.Player.Credits < totalCr {
					return true, &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
				}
				ps.Player.Credits -= totalCr
				ps.Player.Cargo[o.ResourceID] += fill
				if owner != nil {
					owner.Player.Credits += totalCr
					w.savePlayerLocked(ctx, owner)
				}
				w.recordLedger(ctx, "order_fill_sell", []store.LedgerEntry{
					{Account: "player:" + ps.ID, Asset: "credits", Debit: totalCr},
					{Account: "player:" + o.OwnerID, Asset: "credits", Credit: totalCr},
					{Account: "escrow:orders", Asset: string(o.ResourceID), Debit: int64(fill)},
					{Account: "player:" + ps.ID, Asset: string(o.ResourceID), Credit: int64(fill)},
				})
			} else {
				if ps.Player.Cargo[o.ResourceID] < fill {
					return true, &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient cargo to fill buy order."}
				}
				ps.Player.Cargo[o.ResourceID] -= fill
				if ps.Player.Cargo[o.ResourceID] <= 0 {
					delete(ps.Player.Cargo, o.ResourceID)
				}
				ps.Player.Credits += totalCr
				if owner != nil {
					owner.Player.Cargo[o.ResourceID] += fill
					w.savePlayerLocked(ctx, owner)
				}
				w.recordLedger(ctx, "order_fill_buy", []store.LedgerEntry{
					{Account: "escrow:orders", Asset: "credits", Debit: totalCr},
					{Account: "player:" + ps.ID, Asset: "credits", Credit: totalCr},
					{Account: "player:" + ps.ID, Asset: string(o.ResourceID), Debit: int64(fill)},
					{Account: "player:" + o.OwnerID, Asset: string(o.ResourceID), Credit: int64(fill)},
				})
			}
			o.Remaining -= fill
			status := "open"
			if o.Remaining <= 0 {
				status = "filled"
			}
			if w.store != nil {
				_ = w.store.SaveMarketOrder(ctx, *o, status)
			}
			if o.Remaining <= 0 {
				w.orders = append(w.orders[:i], w.orders[i+1:]...)
			}
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "Order not found."}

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
		entries := make([]store.LedgerEntry, 0)
		if c.Credits > 0 && isFinite(c.Credits) && math.Floor(c.Credits) == c.Credits {
			amt := int64(c.Credits)
			if ps.Player.Credits < amt {
				return true, &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
			}
			ps.Player.Credits -= amt
			target.Player.Credits += amt
			entries = append(entries,
				store.LedgerEntry{Account: "player:" + ps.ID, Asset: "credits", Debit: amt},
				store.LedgerEntry{Account: "player:" + target.ID, Asset: "credits", Credit: amt},
			)
		}
		if c.Quantity > 0 && isFinite(c.Quantity) && math.Floor(c.Quantity) == c.Quantity && c.ResourceID != "" {
			q := int(c.Quantity)
			if ps.Player.Cargo[c.ResourceID] < q {
				return true, &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient cargo."}
			}
			ps.Player.Cargo[c.ResourceID] -= q
			if ps.Player.Cargo[c.ResourceID] <= 0 {
				delete(ps.Player.Cargo, c.ResourceID)
			}
			target.Player.Cargo[c.ResourceID] += q
			entries = append(entries,
				store.LedgerEntry{Account: "player:" + ps.ID, Asset: string(c.ResourceID), Debit: int64(q)},
				store.LedgerEntry{Account: "player:" + target.ID, Asset: string(c.ResourceID), Credit: int64(q)},
			)
		}
		if len(entries) == 0 {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Nothing to transfer."}
		}
		w.recordLedger(ctx, "p2p_transfer", entries)
		w.savePlayerLocked(ctx, target)
		return true, nil

	case "CREATE_CONTRACT":
		var c struct {
			Kind              string             `json:"kind"`
			TargetSystemID    string             `json:"targetSystemId"`
			RewardCredits     float64            `json:"rewardCredits"`
			CollateralCredits float64            `json:"collateralCredits"`
			ResourceID        catalog.ResourceID `json:"resourceId"`
			Quantity          int                `json:"quantity"`
			Title             string             `json:"title"`
		}
		if json.Unmarshal(raw, &c) != nil || !isFinite(c.RewardCredits) || c.RewardCredits <= 0 || math.Floor(c.RewardCredits) != c.RewardCredits {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid contract reward."}
		}
		reward := int64(c.RewardCredits)
		if ps.Player.Credits < reward {
			return true, &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits for contract escrow."}
		}
		title := strings.TrimSpace(c.Title)
		if len(title) == 0 || len(title) > 64 {
			title = fmt.Sprintf("%s Contract", strings.ToUpper(c.Kind))
		}
		ps.Player.Credits -= reward
		w.recordLedger(ctx, "contract_escrow", []store.LedgerEntry{
			{Account: "player:" + ps.ID, Asset: "credits", Debit: reward},
			{Account: "escrow:contracts", Asset: "credits", Credit: reward},
		})
		ct := catalog.ContractItem{
			ID: w.genID("ctr"), Kind: c.Kind, IssuerID: ps.ID, IssuerCallsign: ps.Callsign,
			OriginSystemID: ps.CurrentSystemID, TargetSystemID: c.TargetSystemID,
			ResourceID: c.ResourceID, Quantity: c.Quantity, RewardCredits: reward,
			CollateralCredits: int64(math.Max(0, c.CollateralCredits)),
			Status:            "open", Title: title, CreatedAtMs: now,
		}
		w.contracts = append(w.contracts, ct)
		if w.store != nil {
			_ = w.store.SaveContract(ctx, ct)
		}
		return true, nil

	case "ACCEPT_CONTRACT":
		var c struct {
			ContractID string `json:"contractId"`
		}
		_ = json.Unmarshal(raw, &c)
		for i := range w.contracts {
			ct := &w.contracts[i]
			if ct.ID != c.ContractID {
				continue
			}
			if ct.Status != "open" || ct.IssuerID == ps.ID {
				return true, &CmdError{Code: "FORBIDDEN", Message: "Contract cannot be accepted."}
			}
			aid, acs := ps.ID, ps.Callsign
			ct.AssigneeID, ct.AssigneeCallsign, ct.Status = &aid, &acs, "accepted"
			if w.store != nil {
				_ = w.store.SaveContract(ctx, *ct)
			}
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "Contract not found."}

	case "COMPLETE_CONTRACT":
		var c struct {
			ContractID string `json:"contractId"`
		}
		_ = json.Unmarshal(raw, &c)
		for i := range w.contracts {
			ct := &w.contracts[i]
			if ct.ID != c.ContractID {
				continue
			}
			if ct.Status != "accepted" || ct.AssigneeID == nil || *ct.AssigneeID != ps.ID {
				return true, &CmdError{Code: "FORBIDDEN", Message: "Not assigned to this contract."}
			}
			ct.Status = "completed"
			ps.Player.Credits += ct.RewardCredits
			w.recordLedger(ctx, "contract_payout", []store.LedgerEntry{
				{Account: "escrow:contracts", Asset: "credits", Debit: ct.RewardCredits},
				{Account: "player:" + ps.ID, Asset: "credits", Credit: ct.RewardCredits},
			})
			if w.store != nil {
				_ = w.store.SaveContract(ctx, *ct)
			}
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "Contract not found."}

	case "CANCEL_CONTRACT":
		var c struct {
			ContractID string `json:"contractId"`
		}
		_ = json.Unmarshal(raw, &c)
		for i := range w.contracts {
			ct := &w.contracts[i]
			if ct.ID != c.ContractID {
				continue
			}
			if ct.Status != "open" || ct.IssuerID != ps.ID {
				return true, &CmdError{Code: "FORBIDDEN", Message: "Only open contracts can be cancelled by issuer."}
			}
			ct.Status = "cancelled"
			ps.Player.Credits += ct.RewardCredits
			w.recordLedger(ctx, "contract_refund", []store.LedgerEntry{
				{Account: "escrow:contracts", Asset: "credits", Debit: ct.RewardCredits},
				{Account: "player:" + ps.ID, Asset: "credits", Credit: ct.RewardCredits},
			})
			if w.store != nil {
				_ = w.store.SaveContract(ctx, *ct)
			}
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "Contract not found."}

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
			_ = w.store.SaveBPC(ctx, ps.ID, bpc, string(js), now)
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
				_ = w.store.SaveBPC(ctx, ps.ID, list[i], string(js), now)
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
		if json.Unmarshal(raw, &c) != nil || (c.AccessMode != catalog.AccessPublic && c.AccessMode != catalog.AccessPrivate) {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid relay access mode."}
		}
		if !isFinite(c.TollCredits) || c.TollCredits < 0 || c.TollCredits > 50000 {
			return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid toll amount."}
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
				_ = w.store.SaveSharedStructure(ctx, *st, string(js))
			}
			return true, nil
		}
		return true, &CmdError{Code: "NOT_FOUND", Message: "Structure not found."}
	}

	return false, nil
}
