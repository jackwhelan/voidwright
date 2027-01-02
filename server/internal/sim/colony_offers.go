package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// The exchange is one book of offers for the whole galaxy. NPC colonies post some too, so that there is
// always somebody to trade with. They pay less and ask more than pilots need to, so any pilot can
// do better. There are a fixed number of colonies, and they want less as more pilots play.

const offersTakenKey = "colony_offers"

// colonyOffers are those of the current minute. Only what was taken is saved: the seed makes the rest.
type colonyOffers struct {
	minute int64
	solo   bool
	byGood map[catalog.ResourceID][]*catalog.MarketOrder
	taken  map[string]takenOffer // by offer ID
}

// takenOffer is what pilots used of an offer. It stays what it was for the rest of its day, or a colony would ask for
// something else as soon as it got some, and then for the first good again.
type takenOffer struct {
	Units    int `json:"units"`
	Quantity int `json:"quantity"` // that it began with. 0 in older saves.
}

func (t *takenOffer) UnmarshalJSON(raw []byte) error {
	if *t = (takenOffer{}); json.Unmarshal(raw, &t.Units) == nil {
		return nil // as it used to be saved
	}
	type plain takenOffer
	return json.Unmarshal(raw, (*plain)(t))
}

func colonyOfferID(day int64, sysID string, slot int, rid catalog.ResourceID) string {
	return fmt.Sprintf("colony:%d:%s:%d:%s", day, sysID, slot, rid)
}

// offerView is the exchange as seen from one system, with each good encoded for the frames.
type offerView struct {
	offers map[catalog.ResourceID]catalog.OfferBook
	js     map[catalog.ResourceID][]byte
	owners map[string]bool // whose offers are among those shown
}

// offersShown is how many offers a pilot sees on each side of a good.
const offersShown = 5

func (w *World) loadOffersTakenLocked(ctx context.Context) error {
	js, err := w.store.LoadWorldState(ctx, offersTakenKey)
	if err != nil || js == "" {
		return err
	}
	if err := json.Unmarshal([]byte(js), &w.colonyOffers.taken); err != nil {
		return fmt.Errorf("offers of colonies: %w", err)
	}
	return nil
}

// colonyScaleLocked is how much more colonies trade while few pilots do.
func (w *World) colonyScaleLocked() float64 {
	o := catalog.NPCs.Offers
	active := 0
	for _, ps := range w.players {
		if ps.activeWithin(catalog.Rules.Market.Balance.Days) {
			active++
		}
	}
	if w.solo {
		active = 1
	}
	return 1 + (o.Alone-1)*max(0, float64(o.Crowd-max(1, active)))/float64(o.Crowd-1)
}

// colonyOffersLocked lists what colonies want and have to spare right now. Each offer stays for a day, and
// they begin at different times of the day.
func (w *World) colonyOffersLocked() map[catalog.ResourceID][]*catalog.MarketOrder {
	now, c := w.now().UnixMilli(), &w.colonyOffers
	if c.byGood != nil && c.minute == now/60_000 && c.solo == w.solo {
		return c.byGood
	}
	scale := w.colonyScaleLocked()
	c.minute, c.solo, c.byGood = now/60_000, w.solo, map[catalog.ResourceID][]*catalog.MarketOrder{}
	taken := map[string]takenOffer{}
	for _, sysID := range slices.Sorted(maps.Keys(w.npcColonies)) {
		if w.systems[sysID] != nil && w.colonyThereLocked(sysID) == nil {
			continue // there was no room for it, or it has closed
		}
		for slot := range catalog.NPCs.Offers.Slots {
			o := w.colonyOfferLocked(sysID, slot, now, scale)
			if o == nil {
				continue
			}
			if t, ok := c.taken[o.ID]; ok {
				taken[o.ID] = t
				o.Remaining = max(0, o.Quantity-t.Units)
			}
			c.byGood[o.ResourceID] = append(c.byGood[o.ResourceID], o)
		}
	}
	c.taken, w.offersChanged = taken, true
	return c.byGood
}

// colonyOfferLocked is what one colony wants or sells today in one of its slots, or nil.
func (w *World) colonyOfferLocked(sysID string, slot int, now int64, scale float64) *catalog.MarketOrder {
	c, def := w.npcColonies[sysID], catalog.NPCs.Offers.Slots[slot]
	place := fmt.Sprintf("%d:%s:offer:%d", w.worldSeed, sysID, slot)
	begins := int64(prng.HashString(place)) % dayMs
	day := (now - begins) / dayMs
	rng := prng.NewSeededRng(prng.HashString(place + ":" + strconv.FormatInt(day, 10)))
	town, stock := w.townNeedsLocked(sysID)
	if town.Stage < def.Stage || rng.Range(0, 1) >= def.Chance {
		return nil
	}
	worth := rng.Range(def.Worth[0], def.Worth[1]) * float64(c.stage) * scale
	var rid catalog.ResourceID
	most := math.Inf(1)
	switch def.What {
	case "supply":
		id, units := shortestSupply(town, stock, rng)
		rid, most = id, units*scale
		for _, n := range catalog.Town.Needs {
			if _, ok := w.colonyOffers.taken[colonyOfferID(day, sysID, slot, n.ID)]; ok {
				rid = n.ID
				break
			}
		}
	case "comfort":
		rid = catalog.Town.Comforts[rng.Int(0, len(catalog.Town.Comforts)-1)].ID
	case "ore":
		rid = catalog.NPCs.Offers.Ore[rng.Int(0, len(catalog.NPCs.Offers.Ore)-1)]
	default:
		rid = catalog.NPCs.Offers.Made[rng.Int(0, len(catalog.NPCs.Offers.Made)-1)]
	}
	res := catalog.Resources[rid]
	price := int64(math.Max(1, math.Round(rng.Range(def.Pays[0], def.Pays[1])*float64(res.BasePrice))))
	units := int(math.Ceil(math.Min(most, worth/float64(max(1, res.BasePrice)))))
	id := colonyOfferID(day, sysID, slot, rid)
	if t := w.colonyOffers.taken[id]; t.Quantity > 0 {
		units = t.Quantity
	}
	if rid == "" || units < 1 {
		return nil
	}
	return &catalog.MarketOrder{
		ID: id, SystemID: sysID, OwnerID: c.owner.ID, OwnerCallsign: c.name, Side: def.Side,
		ResourceID: rid, Price: price, Quantity: units, Remaining: units, CreatedAtMs: day*dayMs + begins,
	}
}

// takeFromColonyLocked remembers that an offer was used.
func (w *World) takeFromColonyLocked(ctx context.Context, o *catalog.MarketOrder, units int) {
	c := &w.colonyOffers
	if c.taken == nil {
		c.taken = map[string]takenOffer{}
	}
	c.taken[o.ID] = takenOffer{Units: c.taken[o.ID].Units + units, Quantity: o.Quantity}
	if w.store != nil {
		js, _ := json.Marshal(c.taken)
		w.saved("offers of colonies", w.store.SaveWorldState(ctx, offersTakenKey, string(js)))
	}
}

// paidByColonyLocked counts what a colony pays a pilot towards the limit on new credits, and stores supplies for its people.
func (w *World) paidByColonyLocked(ps *PlayerSession, o *catalog.MarketOrder, units int) {
	ps.ExchangeAllowance = math.Max(0, ps.ExchangeAllowance-float64(o.Price*int64(units)))
	if catalog.Resources[o.ResourceID].Group != "supply" {
		return
	}
	w.ensureSystem(o.SystemID)
	if op := w.colonyThereLocked(o.SystemID); op != nil {
		w.stockTownLocked(ps, op, o.ResourceID, units)
	}
}

// coloniesAcceptLocked lets colonies accept orders of pilots that wait, online or not, when those suit them
// better than waiting. The order sets the price, and the colony pays for delivery.
func (w *World) coloniesAcceptLocked(ctx context.Context) {
	offers := w.colonyOffersLocked()
	var touched []orderFill
	for i := range w.orders {
		o := &w.orders[i]
		owner := w.players[o.OwnerID]
		if owner == nil {
			continue
		}
		for _, n := range offers[o.ResourceID] {
			if n.Side == o.Side || n.Remaining <= 0 || o.Remaining <= 0 {
				continue
			}
			units := min(o.Remaining, n.Remaining)
			if o.Side == "sell" {
				if float64(n.Price)-w.deliveryPerUnit(o.ResourceID, o.SystemID, n.SystemID) < float64(o.Price) {
					continue
				}
				units = min(units, int(owner.ExchangeAllowance/float64(o.Price)))
			} else if float64(n.Price)+w.deliveryPerUnit(o.ResourceID, n.SystemID, o.SystemID) > float64(o.Price) {
				continue
			}
			if units > 0 {
				w.colonyAcceptsLocked(ctx, owner, o, n, units)
				touched = append(touched, orderFill{order: o, units: units})
			}
		}
	}
	w.dropFinishedOrdersLocked(ctx, touched)
}

func (w *World) colonyAcceptsLocked(ctx context.Context, owner *PlayerSession, o, n *catalog.MarketOrder, units int) {
	value, who := o.Price*int64(units), "player:"+owner.ID
	n.Remaining -= units
	w.takeFromColonyLocked(ctx, n, units)
	if o.Side == "sell" {
		fee := feeOn(value, catalog.Rules.Market.SaleFeeShare)
		owner.Player.Credits += value - fee
		owner.StatsTracker.TotalCreditsEarned += value - fee
		paid := *n
		paid.Price = o.Price
		w.paidByColonyLocked(owner, &paid, units)
		entries := append(moveEntries("npc:exchange", who, "credits", value-fee), moveEntries("npc:exchange", "npc:market_fee", "credits", fee)...)
		w.recordLedger(ctx, "npc_order", append(entries, moveEntries(orderEscrow, "npc:exchange", string(o.ResourceID), int64(units))...))
		w.tellSoldLocked(owner, o, units, value-fee)
	} else {
		w.recordLedger(ctx, "npc_order", append(moveEntries(orderEscrow, "npc:exchange", "credits", value), moveEntries("npc:exchange", who, string(o.ResourceID), int64(units))...))
		w.deliverOrderLocked(owner, o, o.SystemID, units)
	}
	o.Remaining -= units
	w.tellFilledLocked(o)
	w.savePlayerLocked(ctx, owner)
}

func (w *World) ownOrdersLocked(ps *PlayerSession) []catalog.MarketOrder {
	out := []catalog.MarketOrder{}
	for _, o := range w.orders {
		if o.OwnerID == ps.ID {
			out = append(out, o)
		}
	}
	return out
}

// offersSeenLocked is the exchange for a pilot docked at a market, and empty for others. It is made once for
// everyone in a system, until an offer changes. Only pilots whose own offers would be shown get another,
// without those, as they can't accept them and would miss the ones behind.
func (w *World) offersSeenLocked(ps *PlayerSession) offerView {
	if ps.Player.DockedStationID == nil || !w.hasDockedMarket(ps, w.ensureSystem(ps.CurrentSystemID)) {
		return offerView{offers: map[catalog.ResourceID]catalog.OfferBook{}}
	}
	colony, sysID := w.colonyOffersLocked(), ps.CurrentSystemID
	if w.offersChanged {
		w.offerViews, w.offersChanged = map[string]offerView{}, false
	}
	v, ok := w.offerViews[sysID]
	if !ok {
		v = w.makeOfferViewLocked(colony, sysID, "")
		w.offerViews[sysID] = v
	}
	if !v.owners[ps.ID] {
		return v
	}
	key := sysID + " " + ps.ID
	own, ok := w.offerViews[key]
	if !ok {
		own = w.makeOfferViewLocked(colony, sysID, ps.ID)
		w.offerViews[key] = own
	}
	return own
}

// makeOfferViewLocked leaves out the offers of one pilot.
func (w *World) makeOfferViewLocked(colony map[catalog.ResourceID][]*catalog.MarketOrder, sysID, without string) offerView {
	goods := map[catalog.ResourceID]bool{}
	for rid := range colony {
		goods[rid] = true
	}
	for i := range w.orders {
		goods[w.orders[i].ResourceID] = true
	}
	v := offerView{map[catalog.ResourceID]catalog.OfferBook{}, map[catalog.ResourceID][]byte{}, map[string]bool{}}
	best := func(side string, rid catalog.ResourceID) (out []catalog.ExchangeOffer) {
		for _, e := range w.bookLocked(side, rid, sysID) {
			if len(out) == offersShown || side == "sell" && e.price < 1 {
				break
			}
			o := e.order
			if !e.npc {
				if o.OwnerID == without {
					continue
				}
				v.owners[o.OwnerID] = true
			}
			out = append(out, catalog.ExchangeOffer{ID: o.ID, SystemID: o.SystemID, SystemName: w.stars[o.SystemID].Name, OwnerID: o.OwnerID, Owner: o.OwnerCallsign,
				Price: o.Price, Units: o.Remaining, Delivery: e.each})
		}
		return out
	}
	for rid := range goods {
		if b := (catalog.OfferBook{Buy: best("sell", rid), Sell: best("buy", rid)}); len(b.Buy)+len(b.Sell) > 0 {
			v.offers[rid], v.js[rid] = b, encode(b)
		}
	}
	return v
}

// appendOffersLocked adds the goods whose offers changed, and null for those without any left.
func (w *World) appendOffersLocked(out []byte, start int, sent map[string][]byte, ps *PlayerSession) []byte {
	js := w.offersSeenLocked(ps).js
	for _, rid := range catalog.ResourceOrder {
		path := "offers." + string(rid)
		if val, ok := js[rid]; ok {
			out = appendChanged(out, start, sent, path, val)
		} else if _, had := sent[path]; had {
			delete(sent, path)
			out = appendField(out, start, path, []byte("null"))
		}
	}
	return out
}
