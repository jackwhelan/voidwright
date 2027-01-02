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

// orderFill is a part of an order that trades. Only offers of NPC colonies have npc set.
type orderFill struct {
	order    *catalog.MarketOrder
	npc      bool
	units    int
	delivery int64
}

func (f orderFill) value() int64 { return f.order.Price * int64(f.units) }

// deliveryPerUnit is what bringing goods from one system to another costs. Whoever accepts an offer pays it.
func (w *World) deliveryPerUnit(rid catalog.ResourceID, from, to string) float64 {
	if from == to {
		return 0
	}
	h, a, b := catalog.Rules.Haul, w.stars[from], w.stars[to]
	trip := (h.Credits + h.PerLY*starDist(a, b)) * (1 + h.PerHazard*float64(max(a.HazardLevel, b.HazardLevel)))
	return roundTo(catalog.Rules.Market.DeliveryShare*trip/h.Load*catalog.Resources[rid].VolumePerUnit, 100)
}

// placeMarketOrderLocked trades at once with the best orders on the other side, wherever they are,
// always at the waiting order's price. The pilot's price includes delivery. What is left waits in
// the book, unless the player asked for an immediate trade only.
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
	fills, limited, unfair, err := w.matchOrderLocked(ps, c.Side, c.ResourceID, price, qty, c.Immediate)
	if err != nil {
		return err
	}
	rest := qty - qtySum(fills)
	tooGenerous := newGuestErr("trade with other pilots so far from the usual price")
	if !c.Immediate && rest > 0 && w.givesAwayLocked(ps, c.Side, c.ResourceID, price) {
		return tooGenerous
	}
	var spent, received int64
	for _, f := range fills {
		value, tax := f.value(), w.marketTaxLocked(ps, f.value())
		spent += value + f.delivery + tax
		received += value - feeOn(value, catalog.Rules.Market.SaleFeeShare) - tax - f.delivery
	}
	if c.Immediate {
		if len(fills) == 0 && limited {
			return &CmdError{Code: "EXCHANGE_LIMIT", Message: "Colonies have bought all they can from you for now." + w.onServer(" Sell to other pilots, or come back later.", " Come back later.")}
		}
		if len(fills) == 0 && unfair {
			return tooGenerous
		}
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
		if ps.Player.Credits < spent+escrow+fee {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("This needs %d cr, including fees and delivery.", spent+escrow+fee)}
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
		w.acceptLocked(ctx, ps, f, now)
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

// bookEntry is an offer with its price as seen from one system: with delivery added, or taken off for a seller.
type bookEntry struct {
	order *catalog.MarketOrder
	npc   bool
	each  float64 // delivery for one unit
	price float64
}

// bookLocked lists what someone in a system can accept, best first. At the same price, pilots come
// before colonies and then older orders before newer ones. Side is what the accepting pilot does.
func (w *World) bookLocked(side string, rid catalog.ResourceID, sysID string) []bookEntry {
	var book []bookEntry
	add := func(o *catalog.MarketOrder, npc bool) {
		if o.ResourceID != rid || o.Side == side || o.Remaining <= 0 {
			return
		}
		e := bookEntry{order: o, npc: npc}
		if side == "buy" {
			e.each = w.deliveryPerUnit(rid, o.SystemID, sysID)
			e.price = float64(o.Price) + e.each
		} else {
			e.each = w.deliveryPerUnit(rid, sysID, o.SystemID)
			e.price = float64(o.Price) - e.each
		}
		book = append(book, e)
	}
	now := w.now().UnixMilli()
	for i := range w.orders {
		if !orderExpired(&w.orders[i], now) {
			add(&w.orders[i], false)
		}
	}
	for _, o := range w.colonyOffersLocked()[rid] {
		add(o, true)
	}
	slices.SortStableFunc(book, func(x, y bookEntry) int {
		best := cmp.Compare(x.price, y.price)
		if side == "sell" {
			best = -best
		}
		if best == 0 && x.npc != y.npc {
			if y.npc {
				return -1
			}
			return 1
		}
		return cmp.Or(best, cmp.Compare(x.order.CreatedAtMs, y.order.CreatedAtMs))
	})
	return book
}

// matchOrderLocked picks the orders a new one trades with. It refuses a new order that
// would reach the player's own, once better offers are used up. An immediate trade passes those by.
// It also says if colonies wanted more than their limit for this pilot allows, and if it passed by offers
// of pilots that would take too much from a new guest.
func (w *World) matchOrderLocked(ps *PlayerSession, side string, rid catalog.ResourceID, price int64, qty int, immediate bool) (fills []orderFill, limited, unfair bool, err *CmdError) {
	allowance := ps.ExchangeAllowance
	for _, e := range w.bookLocked(side, rid, ps.CurrentSystemID) {
		if qty == 0 || side == "buy" && e.price > float64(price)+1e-9 || side == "sell" && e.price < float64(price)-1e-9 {
			break
		}
		if e.order.OwnerID == ps.ID {
			if immediate {
				continue
			}
			return nil, false, false, &CmdError{Code: "FORBIDDEN", Message: "This would trade with your own order. Cancel that one first, or trade less."}
		}
		if !e.npc && w.givesAwayLocked(ps, side, rid, e.order.Price) {
			unfair = true
			continue
		}
		n := min(qty, e.order.Remaining)
		if e.npc && side == "sell" {
			if most := int(allowance / float64(e.order.Price)); most < n {
				n, limited = most, true
			}
			allowance -= float64(e.order.Price * int64(n))
		}
		if n <= 0 {
			continue
		}
		fills = append(fills, orderFill{e.order, e.npc, n, int64(math.Ceil(e.each*float64(n) - 1e-6))})
		qty -= n
	}
	return fills, limited, unfair, nil
}

// acceptLocked trades units between ps and a waiting offer. The seller pays the sale fee. Whoever accepts
// pays for delivery, and the tax set by the owner of the station they are docked at, which others can't see coming.
func (w *World) acceptLocked(ctx context.Context, ps *PlayerSession, f orderFill, now int64) {
	o, value, me, owner := f.order, f.value(), "player:"+ps.ID, w.players[f.order.OwnerID]
	theirs := orderEscrow
	if f.npc {
		theirs = "npc:exchange"
	}
	fee, tax := feeOn(value, catalog.Rules.Market.SaleFeeShare), w.marketTaxLocked(ps, value)
	if f.npc && o.Side == "sell" {
		fee = 0 // all of it leaves the game
	}
	var entries []store.LedgerEntry
	var taxed *PlayerSession
	if tax > 0 {
		var account string
		account, taxed = w.payOwnerLocked(w.dockedMarketStationLocked(ps).OwnerID, tax)
		entries = append(entries, moveEntries(me, account, "credits", tax)...)
	}
	if o.Side == "buy" { // ps sells
		w.takeForSaleLocked(ps, o.ResourceID, f.units)
		ps.soldGoods(o.ResourceID)
		got := value - fee - tax - f.delivery
		ps.Player.Credits += got
		ps.StatsTracker.TotalCreditsEarned += max(0, got)
		entries = append(entries, moveEntries(theirs, me, "credits", value-fee)...)
		entries = append(entries, moveEntries(theirs, "npc:market_fee", "credits", fee)...)
		to := "player:" + o.OwnerID
		if f.npc {
			to = theirs
			w.paidByColonyLocked(ps, o, f.units)
		}
		entries = append(entries, moveEntries(me, to, string(o.ResourceID), int64(f.units))...)
		w.tellSoldLocked(ps, o, f.units, got)
		w.deliverOrderLocked(owner, o, o.SystemID, f.units)
	} else {
		ps.Player.Credits -= value + tax + f.delivery
		to := "player:" + o.OwnerID
		if f.npc {
			to = theirs
		}
		entries = append(entries, moveEntries(me, to, "credits", value-fee)...)
		entries = append(entries, moveEntries(me, "npc:market_fee", "credits", fee)...)
		entries = append(entries, moveEntries(theirs, me, string(o.ResourceID), int64(f.units))...)
		if owner != nil {
			owner.Player.Credits += value - fee
			owner.StatsTracker.TotalCreditsEarned += value - fee
			w.tellSoldLocked(owner, o, f.units, value-fee)
		}
		w.deliverOrderLocked(ps, o, ps.CurrentSystemID, f.units)
	}
	w.finishTradeLocked(ctx, o, f.npc, f.units, entries, now)
	w.recordLedger(ctx, "delivery", moveEntries(me, "npc:delivery", "credits", f.delivery))
	for _, p := range []*PlayerSession{owner, taxed} {
		if p != nil {
			w.savePlayerLocked(ctx, p)
		}
	}
}

func (w *World) tellSoldLocked(ps *PlayerSession, o *catalog.MarketOrder, units int, got int64) {
	w.pushEvent(ps, "success", fmt.Sprintf("Sold %d %s at %d cr each (%s cr after fees).", units, catalog.Resources[o.ResourceID].Name, o.Price, signed(got)))
}

// deliverOrderLocked puts bought goods into the buyer's warehouse. NPCs have none.
func (w *World) deliverOrderLocked(buyer *PlayerSession, o *catalog.MarketOrder, sysID string, units int) {
	if buyer == nil {
		return
	}
	buyer.addToWarehouse(sysID, o.ResourceID, units)
	w.pushEvent(buyer, "success", fmt.Sprintf("Bought %d %s at %d cr each. They are in your warehouse in %s.", units, catalog.Resources[o.ResourceID].Name, o.Price, w.stars[sysID].Name))
}

// finishTradeLocked counts a trade off an offer and records it. Only trades between pilots make the price history.
func (w *World) finishTradeLocked(ctx context.Context, o *catalog.MarketOrder, npc bool, units int, entries []store.LedgerEntry, now int64) {
	o.Remaining -= units
	w.offersChanged = true
	w.tellFilledLocked(o)
	if npc {
		w.takeFromColonyLocked(ctx, o, units)
		w.recordLedger(ctx, "npc_order", entries)
		return
	}
	w.recordLedger(ctx, "order_trade", entries)
	w.recordTradeLocked(ctx, o.ResourceID, units, o.Price*int64(units), now)
}

// takeForSaleLocked takes goods from the hold first, then the warehouse here.
func (w *World) takeForSaleLocked(ps *PlayerSession, rid catalog.ResourceID, qty int) {
	n := min(qty, ps.Player.Cargo[rid])
	if n > 0 {
		removeCargo(ps, rid, n)
	}
	if qty > n {
		ps.takeFromWarehouse(ps.CurrentSystemID, rid, qty-n)
	}
}

func (w *World) dockedMarketStationLocked(ps *PlayerSession) *catalog.SharedModularStructure {
	if ps.Player.DockedStationID == nil {
		return nil
	}
	if st := w.portLocked(*ps.Player.DockedStationID); st != nil {
		return st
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
	if isPort(c.StructureID) {
		return w.changePortLocked(ps, c.StructureID, func(p *catalog.Port) { p.Tax = c.Percent })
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

func orderExpired(o *catalog.MarketOrder, now int64) bool {
	return now-o.CreatedAtMs >= catalog.Rules.Market.OrderDays*dayMs
}

func (w *World) expireOrdersLocked(ctx context.Context, now int64) {
	for i := len(w.orders) - 1; i >= 0; i-- {
		o := w.orders[i]
		if !orderExpired(&o, now) {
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
		if f.npc {
			continue
		}
		status := "open"
		if f.order.Remaining <= 0 {
			status = "closed"
		}
		w.saveOrderLocked(ctx, *f.order, status)
	}
	w.orders = slices.DeleteFunc(w.orders, func(o catalog.MarketOrder) bool { return o.Remaining <= 0 })
}

func (w *World) saveOrderLocked(ctx context.Context, o catalog.MarketOrder, status string) {
	w.offersChanged = true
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

// historyPlace stands in for a system: there is one exchange, but days were once kept for each system.
const historyPlace = "galaxy"

// recordTradeLocked adds a trade between pilots to the day's total for the price history.
func (w *World) recordTradeLocked(ctx context.Context, rid catalog.ResourceID, units int, value, now int64) {
	days, day := w.history[rid], now-now%dayMs
	if len(days) == 0 || days[len(days)-1].DayMs != day {
		days = append(days, catalog.TradeDay{DayMs: day})
		days = days[max(0, len(days)-historyDays):]
	}
	d := &days[len(days)-1]
	d.Units += int64(units)
	d.Value += value
	w.history[rid] = days
	if w.store != nil {
		w.saved("trade history", w.store.SaveTradeDay(ctx, store.TradeDayRow{SystemID: historyPlace, ResourceID: string(rid), TradeDay: *d}))
	}
}

func (w *World) loadHistory(ctx context.Context) error {
	rows, err := w.store.LoadTradeDays(ctx, time.Now().UnixMilli()-historyDays*dayMs)
	for _, r := range rows {
		if r.SystemID == historyPlace {
			rid := catalog.ResourceID(r.ResourceID)
			w.history[rid] = append(w.history[rid], r.TradeDay)
		}
	}
	return err
}
