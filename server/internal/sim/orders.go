package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Limits on player-supplied amounts. They keep price*quantity far from overflowing int64.
const (
	maxTradeCredits  = 1e12
	maxOrderPrice    = 1e9
	maxOrderQuantity = 100_000
	orderEscrow      = "escrow:orders"
	historyDays      = 7
	dayMs            = 24 * 60 * 60 * 1000
)

func removeCargo(ps *PlayerSession, rid catalog.ResourceID, qty int) {
	takeGoods(ps.Player.Cargo, rid, qty)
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

// feeOn rounds up, so splitting a trade into tiny ones can't avoid the fee.
func feeOn(value int64, share float64) int64 {
	return int64(math.Ceil(float64(value)*share - 1e-9))
}

type orderFill struct{ index, units int }

// placeMarketOrderLocked trades at once with the best orders on the other side, oldest
// first, always at the waiting order's price. What is left waits in the book, unless the
// player asked for an immediate trade only.
func (w *World) placeMarketOrderLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage, now int64) *CmdError {
	var c struct {
		Side       string             `json:"side"`
		ResourceID catalog.ResourceID `json:"resourceId"`
		Price      float64            `json:"price"`
		Quantity   float64            `json:"quantity"`
		Immediate  bool               `json:"immediate"`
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
	sysID := ps.CurrentSystemID
	if !w.hasDockedMarket(ps, w.ensureSystem(sysID)) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to place orders."}
	}
	price, qty := int64(c.Price), int(c.Quantity)
	fills, err := w.matchOrderLocked(ps, c.Side, c.ResourceID, price, qty)
	if err != nil {
		return err
	}
	rest := qty
	var traded, received int64
	for _, f := range fills {
		value := w.orders[f.index].Price * int64(f.units)
		rest -= f.units
		traded += value
		received += value - feeOn(value, catalog.Rules.Market.SaleFeeShare) - w.marketTaxLocked(ps, value)
	}
	if c.Immediate {
		if len(fills) == 0 {
			return &CmdError{Code: "NOT_FOUND", Message: "That offer is gone."}
		}
		rest = 0
	}
	if rest > 0 {
		open := 0
		for _, o := range w.orders {
			if o.OwnerID == ps.ID {
				open++
			}
		}
		if limit := catalog.Rules.Market.MaxOpenOrders + ps.bonus("marketOrders"); open >= limit {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can have %d open orders. Cancel one first.", limit)}
		}
	}
	fee := feeOn(price*int64(rest), catalog.Rules.Market.ListingFeeShare)
	escrow := price * int64(rest)
	if c.Side == "buy" {
		if ps.Player.Credits < traded+escrow+fee {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("This needs %d cr, including a %d cr listing fee.", traded+escrow+fee, fee)}
		}
	} else {
		if ps.Player.Cargo[c.ResourceID]+ps.Warehouses[sysID][c.ResourceID] < qtySum(fills)+rest {
			return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You don't have that many in your hold and warehouse here."}
		}
		if ps.Player.Credits+received < fee {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("The listing fee is %d cr.", fee)}
		}
	}

	for _, f := range fills {
		w.tradeLocked(ctx, ps, &w.orders[f.index], f.units, now)
	}
	w.dropFinishedOrdersLocked(ctx, fills)
	if rest == 0 {
		return nil
	}
	if c.Side == "buy" {
		ps.Player.Credits -= escrow
		w.recordLedger(ctx, "order_escrow_buy", moveEntries("player:"+ps.ID, orderEscrow, "credits", escrow))
	} else {
		w.takeForSaleLocked(ps, c.ResourceID, rest)
		w.recordLedger(ctx, "order_escrow_sell", moveEntries("player:"+ps.ID, orderEscrow, string(c.ResourceID), int64(rest)))
	}
	ps.Player.Credits -= fee
	w.recordLedger(ctx, "listing_fee", moveEntries("player:"+ps.ID, "npc:market_fee", "credits", fee))
	o := catalog.MarketOrder{
		ID: w.genID("ord"), SystemID: sysID, OwnerID: ps.ID, OwnerCallsign: ps.Callsign, Side: c.Side,
		ResourceID: c.ResourceID, Price: price, Quantity: rest, Remaining: rest, CreatedAtMs: now,
	}
	w.orders = append(w.orders, o)
	w.saveOrderLocked(ctx, o, "open")
	return nil
}

func qtySum(fills []orderFill) int {
	n := 0
	for _, f := range fills {
		n += f.units
	}
	return n
}

// matchOrderLocked picks the orders a new one trades with. It refuses a new order that
// would reach the player's own, once better offers are used up.
func (w *World) matchOrderLocked(ps *PlayerSession, side string, rid catalog.ResourceID, price int64, qty int) ([]orderFill, *CmdError) {
	var book []int
	for i, o := range w.orders {
		if o.SystemID != ps.CurrentSystemID || o.ResourceID != rid || o.Side == side || o.Remaining <= 0 ||
			(side == "buy" && o.Price > price) || (side == "sell" && o.Price < price) {
			continue
		}
		book = append(book, i)
	}
	slices.SortStableFunc(book, func(a, b int) int {
		x, y := &w.orders[a], &w.orders[b]
		best := cmp.Compare(x.Price, y.Price)
		if side == "sell" {
			best = -best
		}
		return cmp.Or(best, cmp.Compare(x.CreatedAtMs, y.CreatedAtMs))
	})
	var fills []orderFill
	for _, i := range book {
		if qty == 0 {
			break
		}
		if w.orders[i].OwnerID == ps.ID {
			return nil, &CmdError{Code: "FORBIDDEN", Message: "This would trade with your own order. Cancel that one first, or trade less."}
		}
		n := min(qty, w.orders[i].Remaining)
		fills = append(fills, orderFill{i, n})
		qty -= n
	}
	return fills, nil
}

// tradeLocked trades units between ps and a waiting order. The seller pays the sale fee and
// any tax set by the owner of the station ps is docked at. Goods go to the buyer's warehouse.
func (w *World) tradeLocked(ctx context.Context, ps *PlayerSession, o *catalog.MarketOrder, units int, now int64) {
	value := o.Price * int64(units)
	owner := w.players[o.OwnerID]
	buyer, seller := ps, owner
	pays, gives := "player:"+ps.ID, orderEscrow
	if o.Side == "buy" {
		buyer, seller = owner, ps
		pays, gives = orderEscrow, "player:"+ps.ID
		w.takeForSaleLocked(ps, o.ResourceID, units)
	} else {
		ps.Player.Credits -= value
	}
	fee, tax := feeOn(value, catalog.Rules.Market.SaleFeeShare), w.marketTaxLocked(ps, value)
	entries := moveEntries(pays, "npc:market_fee", "credits", fee)
	var taxed *PlayerSession
	if tax > 0 {
		var account string
		account, taxed = w.payOwnerLocked(w.dockedMarketStationLocked(ps).OwnerID, tax)
		entries = append(entries, moveEntries(pays, account, "credits", tax)...)
	}
	sellerID, buyerID := o.OwnerID, ps.ID
	if o.Side == "buy" {
		sellerID, buyerID = ps.ID, o.OwnerID
	}
	entries = append(entries, moveEntries(pays, "player:"+sellerID, "credits", value-fee-tax)...)
	entries = append(entries, moveEntries(gives, "player:"+buyerID, string(o.ResourceID), int64(units))...)
	w.recordLedger(ctx, "order_trade", entries)
	name := catalog.Resources[o.ResourceID].Name
	if seller != nil {
		seller.Player.Credits += value - fee - tax
		seller.StatsTracker.TotalCreditsEarned += value - fee - tax
		w.pushEvent(seller, "success", fmt.Sprintf("Sold %d %s at %d cr each (+%d cr after fees).", units, name, o.Price, value-fee-tax))
	}
	if buyer != nil {
		buyer.addToWarehouse(o.SystemID, o.ResourceID, units)
		w.pushEvent(buyer, "success", fmt.Sprintf("Bought %d %s at %d cr each. They are in your warehouse in %s.", units, name, o.Price, w.stars[o.SystemID].Name))
	}
	o.Remaining -= units
	w.recordTradeLocked(ctx, o.SystemID, o.ResourceID, units, value, now)
	for _, p := range []*PlayerSession{owner, taxed} {
		if p != nil {
			w.savePlayerLocked(ctx, p)
		}
	}
}

// takeForSaleLocked takes goods from the warehouse here first, then the hold.
func (w *World) takeForSaleLocked(ps *PlayerSession, rid catalog.ResourceID, qty int) {
	n := min(qty, ps.Warehouses[ps.CurrentSystemID][rid])
	if n > 0 {
		ps.takeFromWarehouse(ps.CurrentSystemID, rid, n)
	}
	if qty > n {
		removeCargo(ps, rid, qty-n)
	}
}

func (w *World) dockedMarketStationLocked(ps *PlayerSession) *catalog.SharedModularStructure {
	if ps.Player.DockedStationID == nil {
		return nil
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.ID == *ps.Player.DockedStationID && st.HasMarket {
			return st
		}
	}
	return nil
}

func (w *World) marketTaxLocked(ps *PlayerSession, value int64) int64 {
	st := w.dockedMarketStationLocked(ps)
	if st == nil {
		return 0
	}
	return int64(math.Floor(float64(value) * st.MarketTaxPercent / 100))
}

func (w *World) setMarketTaxLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		StructureID string  `json:"structureId"`
		Percent     float64 `json:"percent"`
	}
	if limit := catalog.Rules.Market.MaxTaxPercent; json.Unmarshal(raw, &c) != nil || !isWholeInRange(c.Percent, 0, limit) {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("Tax must be a whole number from 0 to %.0f%%.", limit)}
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.ID != c.StructureID {
			continue
		}
		if st.OwnerID != ps.ID {
			return &CmdError{Code: "FORBIDDEN", Message: "Only the owner may set a station's tax."}
		}
		if !st.HasMarket {
			return &CmdError{Code: "INVALID_INPUT", Message: "This station has no market."}
		}
		st.MarketTaxPercent = c.Percent
		if w.store != nil {
			js, _ := json.Marshal(st.ModularStructure)
			w.saved("station", w.store.SaveSharedStructure(ctx, *st, string(js)))
		}
		return nil
	}
	return &CmdError{Code: "NOT_FOUND", Message: "Structure not found."}
}

func (w *World) cancelMarketOrderLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OrderID string `json:"orderId"`
	}
	_ = json.Unmarshal(raw, &c)
	i := slices.IndexFunc(w.orders, func(o catalog.MarketOrder) bool { return o.ID == c.OrderID })
	if i < 0 {
		return &CmdError{Code: "NOT_FOUND", Message: "Order not found."}
	}
	if w.orders[i].OwnerID != ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "You do not own this order."}
	}
	w.closeOrderLocked(ctx, i)
	return nil
}

// closeOrderLocked refunds credits to the owner's wallet and goods to their warehouse. It
// works wherever they are.
func (w *World) closeOrderLocked(ctx context.Context, i int) {
	o := w.orders[i]
	if ps := w.players[o.OwnerID]; ps != nil {
		if o.Side == "buy" {
			refund := o.Price * int64(o.Remaining)
			ps.Player.Credits += refund
			w.recordLedger(ctx, "order_cancel_buy", moveEntries(orderEscrow, "player:"+ps.ID, "credits", refund))
		} else {
			ps.addToWarehouse(o.SystemID, o.ResourceID, o.Remaining)
			w.recordLedger(ctx, "order_cancel_sell", moveEntries(orderEscrow, "player:"+ps.ID, string(o.ResourceID), int64(o.Remaining)))
			w.pushEvent(ps, "info", fmt.Sprintf("%d %s returned to your warehouse in %s.", o.Remaining, catalog.Resources[o.ResourceID].Name, w.stars[o.SystemID].Name))
		}
		w.savePlayerLocked(ctx, ps)
	}
	o.Remaining = 0
	w.orders = slices.Delete(w.orders, i, i+1)
	w.saveOrderLocked(ctx, o, "closed")
}

func (w *World) expireOrdersLocked(ctx context.Context, now int64) {
	for i := len(w.orders) - 1; i >= 0; i-- {
		o := w.orders[i]
		if now-o.CreatedAtMs < catalog.Rules.Market.OrderDays*dayMs {
			continue
		}
		if ps := w.players[o.OwnerID]; ps != nil {
			w.pushEvent(ps, "info", fmt.Sprintf("Your order to %s %d %s expired.", o.Side, o.Remaining, catalog.Resources[o.ResourceID].Name))
		}
		w.closeOrderLocked(ctx, i)
	}
}

func (w *World) dropFinishedOrdersLocked(ctx context.Context, touched []orderFill) {
	for _, f := range touched {
		status := "open"
		if w.orders[f.index].Remaining <= 0 {
			status = "closed"
		}
		w.saveOrderLocked(ctx, w.orders[f.index], status)
	}
	w.orders = slices.DeleteFunc(w.orders, func(o catalog.MarketOrder) bool { return o.Remaining <= 0 })
}

func (w *World) saveOrderLocked(ctx context.Context, o catalog.MarketOrder, status string) {
	delete(w.books, o.SystemID)
	if w.store != nil {
		w.saved("order", w.store.SaveMarketOrder(ctx, o, status))
	}
}

// upgradeOrdersLocked moves goods that used to wait on orders into warehouses, and drops
// orders placed before amounts were limited, whose escrow may never have been paid.
func (w *World) upgradeOrdersLocked(ctx context.Context) {
	keep := w.orders[:0]
	for _, o := range w.orders {
		if o.Price > maxOrderPrice || o.Quantity > maxOrderQuantity {
			if o.Side == "sell" {
				o.Uncollected += o.Remaining
			}
			o.Remaining = 0
		}
		if ps := w.players[o.OwnerID]; ps != nil && o.Uncollected > 0 {
			ps.addToWarehouse(o.SystemID, o.ResourceID, o.Uncollected)
			w.recordLedger(ctx, "order_collect", moveEntries(orderEscrow, "player:"+ps.ID, string(o.ResourceID), int64(o.Uncollected)))
			w.savePlayerLocked(ctx, ps)
			o.Uncollected = 0
			status := "open"
			if o.Remaining <= 0 {
				status = "closed"
			}
			w.saveOrderLocked(ctx, o, status)
		}
		if o.Remaining > 0 {
			keep = append(keep, o)
		}
	}
	w.orders = keep
}

// recordTradeLocked adds a trade to the day's total for the price history.
func (w *World) recordTradeLocked(ctx context.Context, sysID string, rid catalog.ResourceID, units int, value, now int64) {
	if w.history[sysID] == nil {
		w.history[sysID] = map[catalog.ResourceID][]catalog.TradeDay{}
	}
	days, day := w.history[sysID][rid], now-now%dayMs
	if len(days) == 0 || days[len(days)-1].DayMs != day {
		days = append(days, catalog.TradeDay{DayMs: day})
		days = days[max(0, len(days)-historyDays):]
	}
	d := &days[len(days)-1]
	d.Units += int64(units)
	d.Value += value
	w.history[sysID][rid] = days
	if w.store != nil {
		w.saved("trade history", w.store.SaveTradeDay(ctx, store.TradeDayRow{SystemID: sysID, ResourceID: string(rid), TradeDay: *d}))
	}
}

func (w *World) loadHistory(ctx context.Context) error {
	rows, err := w.store.LoadTradeDays(ctx, time.Now().UnixMilli()-historyDays*dayMs)
	for _, r := range rows {
		if w.history[r.SystemID] == nil {
			w.history[r.SystemID] = map[catalog.ResourceID][]catalog.TradeDay{}
		}
		rid := catalog.ResourceID(r.ResourceID)
		w.history[r.SystemID][rid] = append(w.history[r.SystemID][rid], r.TradeDay)
	}
	return err
}
