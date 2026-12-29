package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
)

// Limits on player-supplied amounts. They keep price*quantity far from overflowing int64.
const (
	maxTradeCredits  = 1e12
	maxOrderPrice    = 1e9
	maxOrderQuantity = 100_000
	orderEscrow      = "escrow:orders"
)

func removeCargo(ps *PlayerSession, rid catalog.ResourceID, qty int) {
	ps.Player.Cargo[rid] -= qty
	if ps.Player.Cargo[rid] <= 0 {
		delete(ps.Player.Cargo, rid)
	}
}

// cargoFitLocked is how many more units of rid the player's hold can take.
func (w *World) cargoFitLocked(ps *PlayerSession, rid catalog.ResourceID) int {
	res, ok := catalog.Resources[rid]
	if !ok {
		return 0
	}
	free := w.computeStats(ps).CargoCapacity - modular.ComputeStorageVolume(ps.Player.Cargo)
	return max(0, int(math.Floor((free+1e-9)/res.VolumePerUnit)))
}

func (w *World) placeMarketOrderLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage, now int64) *CmdError {
	var c struct {
		Side       string             `json:"side"`
		ResourceID catalog.ResourceID `json:"resourceId"`
		Price      float64            `json:"price"`
		Quantity   float64            `json:"quantity"`
	}
	if json.Unmarshal(raw, &c) != nil || (c.Side != "buy" && c.Side != "sell") {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid order parameters."}
	}
	if !isWholeInRange(c.Price, 1, maxOrderPrice) || !isWholeInRange(c.Quantity, 1, maxOrderQuantity) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Price must be 1-1,000,000,000 cr and quantity 1-100,000."}
	}
	if _, ok := catalog.Resources[c.ResourceID]; !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown resource."}
	}
	if !w.hasDockedMarket(ps, w.ensureSystem(ps.CurrentSystemID)) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to place orders."}
	}
	price, qty := int64(c.Price), int(c.Quantity)
	if c.Side == "buy" {
		escrow := price * int64(qty)
		if ps.Player.Credits < escrow {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits for buy escrow."}
		}
		ps.Player.Credits -= escrow
		w.recordLedger(ctx, "order_escrow_buy", moveEntries("player:"+ps.ID, orderEscrow, "credits", escrow))
	} else {
		if ps.Player.Cargo[c.ResourceID] < qty {
			return &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient cargo for sell escrow."}
		}
		removeCargo(ps, c.ResourceID, qty)
		w.recordLedger(ctx, "order_escrow_sell", moveEntries("player:"+ps.ID, orderEscrow, string(c.ResourceID), int64(qty)))
	}
	w.orders = append(w.orders, catalog.MarketOrder{
		ID: w.genID("ord"), SystemID: ps.CurrentSystemID,
		OwnerID: ps.ID, OwnerCallsign: ps.Callsign, Side: c.Side,
		ResourceID: c.ResourceID, Price: price, Quantity: qty, Remaining: qty, CreatedAtMs: now,
	})
	w.settleOrderLocked(ctx, len(w.orders)-1)
	return nil
}

// cancelMarketOrderLocked works from anywhere: credits are refunded at once, while goods
// stay in the order's system until the owner collects them there.
func (w *World) cancelMarketOrderLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	i, err := w.findOrderLocked(raw)
	if err != nil {
		return err
	}
	o := &w.orders[i]
	if o.OwnerID != ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "You do not own this order."}
	}
	if o.Side == "buy" {
		refund := o.Price * int64(o.Remaining)
		ps.Player.Credits += refund
		w.recordLedger(ctx, "order_cancel_buy", moveEntries(orderEscrow, "player:"+ps.ID, "credits", refund))
	} else {
		o.Uncollected += o.Remaining
	}
	o.Remaining = 0
	if w.canCollectLocked(ps, o.SystemID) {
		w.takeOrderGoodsLocked(ctx, ps, o)
	}
	if o.Uncollected > 0 {
		w.pushEvent(ps, "info", fmt.Sprintf("%d %s waiting for you in %s.", o.Uncollected, catalog.Resources[o.ResourceID].Name, w.stars[o.SystemID].Name))
	}
	w.settleOrderLocked(ctx, i)
	return nil
}

func (w *World) fillMarketOrderLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		Quantity float64 `json:"quantity"`
	}
	if json.Unmarshal(raw, &c) != nil || !isWholeInRange(c.Quantity, 1, maxOrderQuantity) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Quantity must be a whole number from 1 to 100,000."}
	}
	i, err := w.findOrderLocked(raw)
	if err != nil {
		return err
	}
	o := &w.orders[i]
	if o.Remaining <= 0 {
		return &CmdError{Code: "NOT_FOUND", Message: "Order not found."}
	}
	if o.OwnerID == ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "This is your own order. Cancel it instead."}
	}
	if o.SystemID != ps.CurrentSystemID {
		return &CmdError{Code: "FORBIDDEN", Message: "Must be in same system to fill order."}
	}
	if !w.hasDockedMarket(ps, w.ensureSystem(ps.CurrentSystemID)) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to trade."}
	}
	if o.Price > maxOrderPrice || o.Quantity > maxOrderQuantity {
		// Placed before the limits existed, so its escrow may never have been paid.
		return &CmdError{Code: "FORBIDDEN", Message: "This order is above the trading limits and can only be cancelled."}
	}
	fill := min(int(c.Quantity), o.Remaining)
	total := o.Price * int64(fill)
	owner := w.players[o.OwnerID]
	res := string(o.ResourceID)
	me, them := "player:"+ps.ID, "player:"+o.OwnerID
	if o.Side == "sell" {
		if ps.Player.Credits < total {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
		}
		if w.cargoFitLocked(ps, o.ResourceID) < fill {
			return &CmdError{Code: "CARGO_FULL", Message: "Insufficient cargo capacity."}
		}
		ps.Player.Credits -= total
		ps.Player.Cargo[o.ResourceID] += fill
		if owner != nil {
			owner.Player.Credits += total
		}
		w.recordLedger(ctx, "order_fill_sell", append(
			moveEntries(me, them, "credits", total),
			moveEntries(orderEscrow, me, res, int64(fill))...))
	} else {
		if ps.Player.Cargo[o.ResourceID] < fill {
			return &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient cargo to fill buy order."}
		}
		removeCargo(ps, o.ResourceID, fill)
		ps.Player.Credits += total
		o.Uncollected += fill
		w.recordLedger(ctx, "order_fill_buy", append(
			moveEntries(orderEscrow, me, "credits", total),
			moveEntries(me, orderEscrow, res, int64(fill))...))
	}
	o.Remaining -= fill
	if owner != nil {
		if o.Side == "sell" {
			w.pushEvent(owner, "success", fmt.Sprintf("%s bought %d %s from you (+%d cr).", ps.Callsign, fill, catalog.Resources[o.ResourceID].Name, total))
		} else {
			if w.canCollectLocked(owner, o.SystemID) {
				w.takeOrderGoodsLocked(ctx, owner, o)
			}
			where := "They are in your hold."
			if o.Uncollected > 0 {
				where = "Collect them in " + w.stars[o.SystemID].Name + "."
			}
			w.pushEvent(owner, "success", fmt.Sprintf("%s sold you %d %s. %s", ps.Callsign, fill, catalog.Resources[o.ResourceID].Name, where))
		}
		w.savePlayerLocked(ctx, owner)
	}
	w.settleOrderLocked(ctx, i)
	return nil
}

func (w *World) collectMarketOrderLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	i, err := w.findOrderLocked(raw)
	if err != nil {
		return err
	}
	o := &w.orders[i]
	if o.OwnerID != ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "You do not own this order."}
	}
	if o.Uncollected <= 0 {
		return &CmdError{Code: "NOT_FOUND", Message: "Nothing to collect from this order."}
	}
	if !w.canCollectLocked(ps, o.SystemID) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange in " + w.stars[o.SystemID].Name + " to collect these goods."}
	}
	if w.takeOrderGoodsLocked(ctx, ps, o) == 0 {
		return &CmdError{Code: "CARGO_FULL", Message: "Insufficient cargo capacity."}
	}
	w.settleOrderLocked(ctx, i)
	return nil
}

func (w *World) findOrderLocked(raw json.RawMessage) (int, *CmdError) {
	var c struct {
		OrderID string `json:"orderId"`
	}
	_ = json.Unmarshal(raw, &c)
	for i := range w.orders {
		if w.orders[i].ID == c.OrderID {
			return i, nil
		}
	}
	return 0, &CmdError{Code: "NOT_FOUND", Message: "Order not found."}
}

// canCollectLocked needs the player docked at a market in the system, or merely present when it
// no longer has a market they can use, so closing a station can't strand their goods.
func (w *World) canCollectLocked(ps *PlayerSession, sysID string) bool {
	if ps.CurrentSystemID != sysID || ps.Player.JumpTransit != nil {
		return false
	}
	return w.hasDockedMarket(ps, w.ensureSystem(sysID)) || !w.hasSystemMarket(ps, sysID)
}

// takeOrderGoodsLocked moves as many waiting goods as fit into the owner's hold.
func (w *World) takeOrderGoodsLocked(ctx context.Context, ps *PlayerSession, o *catalog.MarketOrder) int {
	take := min(o.Uncollected, w.cargoFitLocked(ps, o.ResourceID))
	if take <= 0 {
		return 0
	}
	o.Uncollected -= take
	ps.Player.Cargo[o.ResourceID] += take
	w.recordLedger(ctx, "order_collect", moveEntries(orderEscrow, "player:"+ps.ID, string(o.ResourceID), int64(take)))
	return take
}

// collectStrandedGoodsLocked hands over goods on arrival where there is no market left to dock at.
func (w *World) collectStrandedGoodsLocked(ps *PlayerSession) {
	if w.hasSystemMarket(ps, ps.CurrentSystemID) {
		return
	}
	ctx := context.Background()
	for i := len(w.orders) - 1; i >= 0; i-- {
		o := &w.orders[i]
		if o.OwnerID != ps.ID || o.SystemID != ps.CurrentSystemID || o.Uncollected <= 0 {
			continue
		}
		if n := w.takeOrderGoodsLocked(ctx, ps, o); n > 0 {
			w.pushEvent(ps, "success", fmt.Sprintf("Recovered %d %s left here by a closed market.", n, catalog.Resources[o.ResourceID].Name))
			w.settleOrderLocked(ctx, i)
		}
	}
}

// settleOrderLocked saves order i, and drops it once nothing is left to trade or collect.
func (w *World) settleOrderLocked(ctx context.Context, i int) {
	o := w.orders[i]
	status := "open"
	if o.Remaining <= 0 && o.Uncollected <= 0 {
		status = "closed"
		w.orders = append(w.orders[:i], w.orders[i+1:]...)
	}
	if w.store != nil {
		_ = w.store.SaveMarketOrder(ctx, o, status)
	}
}
