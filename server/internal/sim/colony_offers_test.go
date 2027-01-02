package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

const farDock = "st-far"

// exchangeWorld has two pilots, a market in the Frontier too, and the offers of NPC colonies if asked for.
func exchangeWorld(t *testing.T, colonies bool) *World {
	t.Helper()
	w := marketWorld(t)
	st := catalog.SharedModularStructure{OwnerID: "issuer", AccessMode: catalog.AccessPublic}
	st.ID, st.SystemID, st.HasMarket = farDock, frontierSys, true
	w.sharedStructures = append(w.sharedStructures, st)
	at := time.UnixMilli(20_000*dayMs + dayMs/2)
	w.now = func() time.Time { return at }
	if colonies {
		w.PlaceNPCs()
	}
	return w
}

func tradeCmd(side string, rid catalog.ResourceID, price int64, units int, now bool) string {
	return fmt.Sprintf(`{"type":"PLACE_MARKET_ORDER","side":%q,"resourceId":%q,"price":%d,"quantity":%d,"immediate":%t}`, side, rid, price, units, now)
}

func TestOneExchangeWithDelivery(t *testing.T) {
	w := exchangeWorld(t, false)
	seller, buyer := w.players["issuer"], w.players["worker"]
	setCargo(w, "issuer", 10)
	dockAt(w, "issuer", frontierSys, farDock)
	do(t, w, "issuer", order("sell", 10, 10, ""))
	each := w.deliveryPerUnit(ferrite, frontierSys, catalog.CoreHomeSystemID)
	if each <= 0 || each != w.deliveryPerUnit(ferrite, catalog.CoreHomeSystemID, frontierSys) {
		t.Fatalf("delivery costs %v", each)
	}
	if seen := w.offersSeenLocked(buyer).offers[ferrite].Sell; len(seen) != 1 || seen[0].Delivery != each || seen[0].SystemID != frontierSys {
		t.Fatalf("seen from Cradle: %+v", seen)
	}
	// The pilot's price includes delivery.
	refuse(t, w, "worker", order("buy", 10, 10, `,"immediate":true`))
	most := int(math.Ceil(10 + each))
	got, had := seller.Player.Credits, buyer.Player.Credits
	do(t, w, "worker", order("buy", most, 10, `,"immediate":true`))
	delivery := int64(math.Ceil(each*10 - 1e-6))
	if paid := had - buyer.Player.Credits; paid != 100+delivery {
		t.Errorf("paid %d, want 100 and %d for delivery", paid, delivery)
	}
	if seller.Player.Credits-got != 97 {
		t.Errorf("the seller got %d", seller.Player.Credits-got)
	}
	wantStored(t, w, "worker", 10)

	// A seller far away gets less, and nothing is charged to whoever flew there.
	do(t, w, "worker", order("buy", 30, 10, ""))
	setCargo(w, "issuer", 10)
	refuse(t, w, "issuer", order("sell", 30, 5, `,"immediate":true`))
	dockAt(w, "issuer", catalog.CoreHomeSystemID, cradleDock)
	got = seller.Player.Credits
	do(t, w, "issuer", order("sell", 30, 5, `,"immediate":true`))
	if seller.Player.Credits-got != 150-5 {
		t.Errorf("the seller got %d after flying there", seller.Player.Credits-got)
	}
	dockAt(w, "worker", frontierSys, "")
	if len(w.offersSeenLocked(buyer).offers) != 0 {
		t.Error("offers are shown in space")
	}
}

func TestPilotsComeBeforeColonies(t *testing.T) {
	w := exchangeWorld(t, true)
	offers := w.colonyOffersLocked()
	if len(offers) < 15 {
		t.Fatalf("colonies trade %d goods", len(offers))
	}
	ps := w.players["worker"]
	rid, best := catalog.ResourceID(""), bookEntry{}
	for id := range offers {
		for _, e := range w.bookLocked("sell", id, catalog.CoreHomeSystemID) {
			if e.price == math.Floor(e.price) && e.price > 1 || e.price > 20 {
				rid, best = id, e
			}
			break
		}
	}
	if rid == "" {
		t.Fatal("no colony pays well at Cradle")
	}
	// A pilot at Cradle who offers the same, or a little more, is first.
	price := int64(math.Ceil(best.price))
	w.players["issuer"].Player.Credits = 1_000_000
	w.orders = append(w.orders, catalog.MarketOrder{ID: "mine", SystemID: catalog.CoreHomeSystemID, OwnerID: "issuer", Side: "buy", ResourceID: rid, Price: price, Quantity: 1, Remaining: 1, CreatedAtMs: w.now().UnixMilli()})
	if first := w.bookLocked("sell", rid, catalog.CoreHomeSystemID)[0]; first.npc {
		t.Fatalf("%+v comes before a pilot at %d", first.order, price)
	}
	w.orders = nil

	// What colonies pay counts towards the limit on new credits, and an offer runs out.
	ps.Player.Cargo = map[catalog.ResourceID]int{rid: 500}
	o := best.order
	ps.ExchangeAllowance = float64(o.Price) + 0.5
	do(t, w, "worker", tradeCmd("sell", rid, int64(best.price), 500, true))
	if left := ps.Player.Cargo[rid]; left != 499 {
		t.Fatalf("%d left with an allowance for one", left)
	}
	if err := w.Dispatch("worker", []byte(tradeCmd("sell", rid, int64(best.price), 500, true))); err == nil || err.Code != "EXCHANGE_LIMIT" {
		t.Fatalf("past the limit: %v", err)
	}
	ps.ExchangeAllowance = 1e9
	ps.Player.Cargo[rid] = 100_000
	do(t, w, "worker", tradeCmd("sell", rid, int64(best.price), 100_000, true))
	if o.Remaining != 0 {
		t.Errorf("%d are still wanted", o.Remaining)
	}
	w.colonyOffers.byGood = nil // as in the next minute
	for _, again := range w.colonyOffersLocked()[rid] {
		if again.ID == o.ID && again.Remaining != 0 {
			t.Errorf("the offer came back with %d", again.Remaining)
		}
	}
}

// A colony that got some of a supply is shortest of another, and used to ask for that within a minute, then for the
// first again, and so on for as long as a pilot kept selling.
func TestAnOfferStaysForItsDay(t *testing.T) {
	w := exchangeWorld(t, true)
	ps, now := w.players["worker"], w.now()
	supplies := func(sysID string) (out []*catalog.MarketOrder) {
		for _, list := range w.colonyOffersLocked() {
			for _, o := range list {
				if o.Side == "buy" && strings.HasPrefix(o.ID, colonyOfferID((o.CreatedAtMs-o.CreatedAtMs%dayMs)/dayMs, o.SystemID, 0, "")) && (sysID == "" || sysID == o.SystemID) {
					out = append(out, o)
				}
			}
		}
		slices.SortFunc(out, func(a, b *catalog.MarketOrder) int { return strings.Compare(a.ID, b.ID) })
		return out
	}
	first := *supplies("")[0]
	sell := func(units int) {
		o := supplies(first.SystemID)[0]
		w.takeFromColonyLocked(t.Context(), o, units)
		w.paidByColonyLocked(ps, o, units)
		now = now.Add(time.Minute)
	}
	w.now = func() time.Time { return now }
	sell(first.Quantity / 2)
	if left := supplies(first.SystemID)[0]; left.ID != first.ID || left.Quantity != first.Quantity || left.Remaining != first.Quantity-first.Quantity/2 {
		t.Fatalf("half of %+v was taken, and now it is %+v", first, *left)
	}
	sell(first.Quantity - first.Quantity/2)
	if left := supplies(first.SystemID)[0]; left.ID != first.ID || left.Remaining != 0 {
		t.Errorf("after all was taken it is %+v", *left)
	}
	js, _ := json.Marshal(w.colonyOffers.taken)
	w.colonyOffers = colonyOffers{}
	if err := json.Unmarshal(js, &w.colonyOffers.taken); err != nil || supplies(first.SystemID)[0].Remaining != 0 {
		t.Errorf("after a restart it is %+v, %v", *supplies(first.SystemID)[0], err)
	}
	var old takenOffer
	if err := json.Unmarshal([]byte("7"), &old); err != nil || old.Units != 7 {
		t.Errorf("an older save: %+v, %v", old, err)
	}
}

func TestColoniesAcceptWaitingOrders(t *testing.T) {
	w := exchangeWorld(t, true)
	ps := w.players["worker"]
	ps.Player.Credits, ps.ExchangeAllowance = 1_000_000, 24_000
	ps.addToWarehouse(ps.CurrentSystemID, "cobalt", 5)
	do(t, w, "worker", tradeCmd("sell", "cobalt", 54, 5, false)) // more than any colony pays
	w.coloniesAcceptLocked(t.Context())
	if len(w.orders) != 1 {
		t.Fatal("a colony paid too much")
	}
	var n *catalog.MarketOrder
	for _, o := range w.colonyOffersLocked()["cobalt"] {
		if o.Side == "buy" && float64(o.Price)-w.deliveryPerUnit("cobalt", ps.CurrentSystemID, o.SystemID) >= 2 {
			n = o
		}
	}
	if n == nil {
		t.Skip("no colony near Cradle wants cobalt with this seed")
	}
	w.orders[0].Price = 2
	before, allowance := ps.Player.Credits, ps.ExchangeAllowance
	w.coloniesAcceptLocked(t.Context())
	if len(w.orders) != 0 || ps.Player.Credits != before+9 || ps.ExchangeAllowance != allowance-10 {
		t.Errorf("%d orders left, earned %d, allowance %v", len(w.orders), ps.Player.Credits-before, ps.ExchangeAllowance)
	}
}

// Nobody may earn by buying from one NPC and selling to another.
func TestColoniesCannotBeMilked(t *testing.T) {
	w := exchangeWorld(t, true)
	for day := range 30 {
		w.now = func() time.Time { return time.UnixMilli(int64(21_000+day) * dayMs) }
		for rid, list := range w.colonyOffersLocked() {
			ask, bid := math.Inf(1), 0.0
			if catalog.Resources[rid].Buyable {
				ask = float64(catalog.Resources[rid].BasePrice) * catalog.Rules.Market.ExchangeSells
			}
			for _, o := range list {
				if o.Side == "sell" {
					ask = min(ask, float64(o.Price))
				} else {
					bid = max(bid, float64(o.Price)*(1-catalog.Rules.Market.SaleFeeShare))
				}
			}
			if bid >= ask {
				t.Errorf("day %d: %s is sold for %v and bought for %v", day, rid, ask, bid)
			}
		}
	}
}

func TestColoniesWantLessWhenPilotsCome(t *testing.T) {
	w := exchangeWorld(t, true)
	few := w.colonyScaleLocked()
	for i := range 10 {
		_, _ = w.RegisterNewPlayer(fmt.Sprint("more", i), fmt.Sprint("More", i))
	}
	if many := w.colonyScaleLocked(); few <= many || many != 1 {
		t.Errorf("%v times as much for 2 pilots, %v for 12", few, many)
	}
	w.solo = true
	if alone := w.colonyScaleLocked(); alone != catalog.NPCs.Offers.Alone {
		t.Errorf("%v times as much in solo", alone)
	}
}

func TestTradersBuyUntilTheirPurseIsEmpty(t *testing.T) {
	w := marketWorld(t)
	atSite(w, "worker", testTrader)
	ps, purse := w.players["worker"], catalog.Landmarks.Trader.Purse
	ps.Player.Cargo = map[catalog.ResourceID]int{"iridium": 100, "plate": 5}
	ps.ExchangeAllowance = 24_000
	before := ps.Player.Credits
	refuse(t, w, "worker", `{"type":"SELL_TO_TRADER","resourceId":"plate","units":5}`)
	do(t, w, "worker", `{"type":"SELL_TO_TRADER","resourceId":"iridium","units":100}`)
	got := ps.Player.Credits - before
	if got > purse || got < purse-108 || ps.Player.Cargo["iridium"] != 100-int(got/108) {
		t.Errorf("earned %d of %d, %d left", got, purse, ps.Player.Cargo["iridium"])
	}
	if ps.ExchangeAllowance != 24_000-float64(got) || w.landmarkViewLocked(testTrader).Purse != purse-got {
		t.Error("the sale was not counted")
	}
	refuse(t, w, "worker", `{"type":"SELL_TO_TRADER","resourceId":"iridium","units":1}`)
}

// Random trading between systems and with colonies must match the ledger to the credit.
func TestExchangeMatchesTheLedger(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	st := storetest.New(t)()
	defer st.Close()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	w.PlaceNPCs()
	who := []string{"a", "b"}
	goods := []catalog.ResourceID{"cobalt", "titanite", "plate", "life_support"}
	far := catalog.SharedModularStructure{OwnerID: "a", AccessMode: catalog.AccessPublic}
	far.ID, far.SystemID, far.HasMarket, far.MarketTaxPercent = farDock, frontierSys, true, 7
	w.sharedStructures = append(w.sharedStructures, far)
	start := int64(0)
	for _, id := range who {
		js, _ := w.RegisterNewPlayer(id, id)
		_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: catalog.CoreHomeSystemID, StateJSON: js})
		ps := w.players[id]
		ps.Player.Credits, ps.ExchangeAllowance = 200_000, 50_000
		start += 200_000
		for _, rid := range goods {
			ps.addToWarehouse(catalog.CoreHomeSystemID, rid, 300)
			ps.addToWarehouse(frontierSys, rid, 300)
		}
		dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
	}
	rng, accepted := rand.New(rand.NewSource(5)), 0
	for i := range 1500 {
		id := who[rng.Intn(2)]
		if rng.Intn(3) == 0 {
			dockAt(w, id, frontierSys, farDock)
		} else {
			dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
		}
		rid := goods[rng.Intn(len(goods))]
		price := int64(float64(catalog.Resources[rid].BasePrice) * (0.2 + 2*rng.Float64()))
		if w.Dispatch(id, []byte(tradeCmd([]string{"buy", "sell"}[rng.Intn(2)], rid, price, 1+rng.Intn(20), rng.Intn(3) > 0))) == nil {
			accepted++
		}
		if i%20 == 0 {
			w.coloniesAcceptLocked(t.Context())
		}
		for _, id := range who {
			if w.players[id].Player.Credits < 0 {
				t.Fatalf("step %d: %s has %d cr", i, id, w.players[id].Player.Credits)
			}
		}
	}
	w.WaitForSaves()
	r, err := w.EconomyReport(t.Context(), 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var end int64
	for _, id := range who {
		end += w.players[id].Player.Credits
	}
	for _, o := range w.orders {
		if o.Side == "buy" {
			end += o.Price * int64(o.Remaining)
		}
	}
	if accepted < 300 || r.NPCTrade == 0 || r.PlayerTrade == 0 {
		t.Fatalf("only %d trades accepted, %d cr with colonies and %d between pilots", accepted, r.NPCTrade, r.PlayerTrade)
	}
	if end-start != r.TotalCreated()-r.TotalDestroyed() {
		t.Errorf("credits changed by %d, the ledger says %d", end-start, r.TotalCreated()-r.TotalDestroyed())
	}
}

// "Sell everything" takes the best price, which for Helion-3 is nearly always that of a colony.
func TestSalesToColoniesCountForGoals(t *testing.T) {
	w := exchangeWorld(t, true)
	ps := w.players["worker"]
	ps.Player.Cargo["helion3"] = 1
	do(t, w, "worker", tradeCmd("sell", "helion3", 1, 1, true))
	if !ps.MilestonesFlags["m1"] || !ps.MilestonesFlags["m5"] {
		t.Errorf("sold Helion-3 to a colony, goals %v", ps.MilestonesFlags)
	}
}

// Pilots can't accept their own offers, so those must not hide the ones they can.
func TestOwnOffersHideNoOthers(t *testing.T) {
	for _, side := range []string{"sell", "buy"} {
		w := exchangeWorld(t, false)
		issuer, worker := w.players["issuer"], w.players["worker"]
		dockAt(w, "issuer", catalog.CoreHomeSystemID, cradleDock)
		dockAt(w, "worker", catalog.CoreHomeSystemID, cradleDock)
		setCargo(w, "issuer", 10)
		setCargo(w, "worker", 10)
		for range offersShown {
			do(t, w, "issuer", order(side, 20, 1, ""))
		}
		worse := map[string]int{"sell": 21, "buy": 19}[side]
		do(t, w, "worker", order(side, worse, 1, ""))
		seen := func(ps *PlayerSession) []catalog.ExchangeOffer {
			b := w.offersSeenLocked(ps).offers[ferrite]
			return map[string][]catalog.ExchangeOffer{"sell": b.Sell, "buy": b.Buy}[side]
		}
		if o := seen(issuer); len(o) != 1 || o[0].OwnerID != "worker" {
			t.Errorf("%s: the owner of the best offers sees %+v", side, o)
		}
		if o := seen(worker); len(o) != offersShown || o[0].OwnerID != "issuer" {
			t.Errorf("%s: another pilot sees %+v", side, o)
		}
		do(t, w, "issuer", fmt.Sprintf(`{"type":"CANCEL_MARKET_ORDER","orderId":%q}`, w.orders[0].ID))
		if a, b := seen(issuer), seen(worker); len(a) != 1 || len(b) != offersShown-1 {
			t.Errorf("%s: after removing one, %d and %d offers", side, len(a), len(b))
		}
	}
}
