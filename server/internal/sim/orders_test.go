package sim

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

const (
	cradleDock = "station-cradle-exchange"
	ferrite    = catalog.ResourceFerrite
)

func marketWorld(t *testing.T) *World {
	t.Helper()
	w := newContractWorld(t)
	for _, id := range []string{"issuer", "worker"} {
		dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
	}
	return w
}

func dockAt(w *World, who, sys, station string) {
	ps := w.players[who]
	ps.CurrentSystemID = sys
	ps.Player.DockedStationID = nil
	if station != "" {
		ps.Player.DockedStationID = &station
	}
}

func setCargo(w *World, who string, qty int) {
	w.players[who].Player.Cargo = map[catalog.ResourceID]int{ferrite: qty}
}

func wantCargo(t *testing.T, w *World, who string, want int) {
	t.Helper()
	if got := w.players[who].Player.Cargo[ferrite]; got != want {
		t.Fatalf("%s ferrite = %d, want %d", who, got, want)
	}
}

func orderCmd(kind string, w *World, extra string) string {
	return `{"type":"` + kind + `","orderId":"` + w.orders[len(w.orders)-1].ID + `"` + extra + `}`
}

func TestHugeTradeAmountsAreRefused(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "worker", 5)
	for _, amt := range []string{"4000000000000000000", "1e30", "1e13", "-5", "1.5", "0"} {
		refuse(t, w, "worker", `{"type":"PLACE_MARKET_ORDER","side":"buy","resourceId":"ferrite","price":`+amt+`,"quantity":3}`)
		refuse(t, w, "worker", `{"type":"PLACE_MARKET_ORDER","side":"sell","resourceId":"ferrite","price":3,"quantity":`+amt+`}`)
		refuse(t, w, "worker", `{"type":"P2P_TRANSFER","targetCallsign":"issuer","credits":`+amt+`}`)
		refuse(t, w, "worker", `{"type":"P2P_TRANSFER","targetCallsign":"issuer","resourceId":"ferrite","quantity":`+amt+`}`)
	}
	credits(t, w, 1000, 1000)
	wantCargo(t, w, "worker", 5)
}

// stored is what a player keeps in the warehouse of the system they are in.
func stored(w *World, who string) int {
	ps := w.players[who]
	return ps.Warehouses[ps.CurrentSystemID][ferrite]
}

func wantStored(t *testing.T, w *World, who string, want int) {
	t.Helper()
	if got := stored(w, who); got != want {
		t.Fatalf("%s has %d ferrite stored, want %d", who, got, want)
	}
}

func order(side string, price, qty int, extra string) string {
	return fmt.Sprintf(`{"type":"PLACE_MARKET_ORDER","side":"%s","resourceId":"ferrite","price":%d,"quantity":%d%s}`, side, price, qty, extra)
}

func TestOrdersMatchBestPriceThenOldest(t *testing.T) {
	w := marketWorld(t)
	_, _ = w.RegisterNewPlayer("third", "Third")
	dockAt(w, "third", catalog.CoreHomeSystemID, cradleDock)
	setCargo(w, "issuer", 30)
	setCargo(w, "third", 10)
	do(t, w, "issuer", order("sell", 12, 10, ""))
	do(t, w, "issuer", order("sell", 10, 10, ""))
	do(t, w, "third", order("sell", 10, 10, ""))
	w.orders[1].CreatedAtMs -= 1000 // the issuer's 10 cr offer came first
	w.players["worker"].Player.Credits = 1000

	// 10 from the issuer, then 5 from the third player; nothing at 12.
	do(t, w, "worker", order("buy", 11, 15, ""))
	wantStored(t, w, "worker", 15)
	wantCargo(t, w, "worker", 0)
	if len(w.orders) != 2 || w.orders[0].Price != 12 || w.orders[1].Remaining != 5 {
		t.Fatalf("orders left: %+v", w.orders)
	}
	if got := w.players["worker"].Player.Credits; got != 850 {
		t.Fatalf("buyer has %d, want 850: waiting orders set the price", got)
	}
	// Sold 100 cr of goods less a 3 cr fee, after listing fees of 2 and 1.
	if got := w.players["issuer"].Player.Credits; got != 1000-2-1+97 {
		t.Fatalf("seller has %d", got)
	}
	// What cannot be matched waits, and costs 1% to list.
	do(t, w, "worker", order("buy", 11, 25, ""))
	if o := w.orders[len(w.orders)-1]; o.Side != "buy" || o.Remaining != 20 {
		t.Fatalf("rest did not wait: %+v", o)
	}
	if got := w.players["worker"].Player.Credits; got != 850-50-220-3 {
		t.Fatalf("buyer has %d", got)
	}
	refuse(t, w, "worker", order("sell", 11, 1, "")) // their own order is in the way
}

func TestOwnOrderOnlyBlocksWhatReachesIt(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "issuer", 10)
	setCargo(w, "worker", 20)
	do(t, w, "worker", order("sell", 12, 10, ""))
	do(t, w, "issuer", order("sell", 10, 10, ""))
	refuse(t, w, "worker", order("buy", 12, 11, "")) // ten from the other pilot, then one from themselves
	if w.orders[1].Remaining != 10 {
		t.Fatal("the refused order traded")
	}
	do(t, w, "worker", order("buy", 12, 10, ""))
	wantStored(t, w, "worker", 10)
	if len(w.orders) != 1 || w.orders[0].OwnerID != "worker" {
		t.Fatalf("left in the book: %+v", w.orders)
	}
}

func TestImmediateOrdersNeverWait(t *testing.T) {
	w := marketWorld(t)
	refuse(t, w, "worker", order("buy", 10, 5, `,"immediate":true`))
	setCargo(w, "issuer", 5)
	do(t, w, "issuer", order("sell", 10, 5, ""))
	do(t, w, "worker", order("buy", 10, 9, `,"immediate":true`))
	wantStored(t, w, "worker", 5)
	if len(w.orders) != 0 {
		t.Fatalf("something waits: %+v", w.orders)
	}
}

func TestSellingTakesFromHoldThenWarehouse(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "worker", 10)
	do(t, w, "worker", `{"type":"DEPOSIT_GOODS","resourceId":"ferrite","units":6}`)
	refuse(t, w, "worker", order("sell", 5, 11, ""))
	do(t, w, "worker", order("sell", 5, 8, ""))
	wantStored(t, w, "worker", 2)
	wantCargo(t, w, "worker", 0)
	dockAt(w, "worker", catalog.CoreHomeSystemID, "")
	refuse(t, w, "worker", order("sell", 5, 1, ""))
	refuse(t, w, "worker", `{"type":"DEPOSIT_GOODS","resourceId":"ferrite"}`)
	dockAt(w, "worker", catalog.CoreHomeSystemID, cradleDock)
	for _, bad := range []string{"-1", "0", "1.5", "1e30"} {
		refuse(t, w, "worker", `{"type":"DEPOSIT_GOODS","resourceId":"ferrite","units":`+bad+`}`)
	}
	refuse(t, w, "worker", `{"type":"DEPOSIT_GOODS","resourceId":"gold"}`)
	refuse(t, w, "worker", `{"type":"WITHDRAW_GOODS","resourceId":"silicate"}`)
}

func TestWarehouseLimitsDepositsNotPurchases(t *testing.T) {
	w := marketWorld(t)
	ps := w.players["worker"]
	volume := catalog.Resources[ferrite].VolumePerUnit
	full := int(catalog.Rules.Market.WarehouseCapacity / volume)
	ps.addToWarehouse(ps.CurrentSystemID, ferrite, full-3)
	setCargo(w, "worker", 10)
	do(t, w, "worker", `{"type":"DEPOSIT_GOODS","resourceId":"ferrite"}`)
	wantCargo(t, w, "worker", 7)
	refuse(t, w, "worker", `{"type":"DEPOSIT_GOODS","resourceId":"ferrite"}`)
	setCargo(w, "issuer", 5)
	do(t, w, "issuer", order("sell", 1, 5, ""))
	do(t, w, "worker", order("buy", 1, 5, ""))
	wantStored(t, w, "worker", full+5)
	do(t, w, "worker", `{"type":"WITHDRAW_GOODS","resourceId":"ferrite"}`)
	wantCargo(t, w, "worker", 60) // 60 m3 hold
}

func TestCancelledSaleStaysInItsSystem(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "worker", 50)
	do(t, w, "worker", order("sell", 9, 50, ""))
	dockAt(w, "worker", frontierSys, "")
	refuse(t, w, "issuer", orderCmd("CANCEL_MARKET_ORDER", w, ""))
	do(t, w, "worker", orderCmd("CANCEL_MARKET_ORDER", w, ""))
	wantCargo(t, w, "worker", 0)
	refuse(t, w, "worker", `{"type":"WITHDRAW_GOODS","resourceId":"ferrite"}`)
	dockAt(w, "worker", catalog.CoreHomeSystemID, cradleDock)
	wantStored(t, w, "worker", 50)
}

func TestOrdersExpireAndAreLimited(t *testing.T) {
	w := marketWorld(t)
	for range catalog.Rules.Market.MaxOpenOrders {
		do(t, w, "worker", order("buy", 1, 1, ""))
	}
	refuse(t, w, "worker", order("buy", 1, 1, ""))
	day := int64(dayMs)
	placed := w.orders[0].CreatedAtMs
	w.expireOrdersLocked(t.Context(), placed+catalog.Rules.Market.OrderDays*day-1)
	if len(w.orders) != catalog.Rules.Market.MaxOpenOrders {
		t.Fatal("expired early")
	}
	w.expireOrdersLocked(t.Context(), w.orders[len(w.orders)-1].CreatedAtMs+catalog.Rules.Market.OrderDays*day)
	if len(w.orders) != 0 {
		t.Fatalf("%d orders never expired", len(w.orders))
	}
	// Escrow comes back; the listing fees do not.
	credits(t, w, 1000, 1000-int64(catalog.Rules.Market.MaxOpenOrders))
}

func TestStationOwnerTaxesTrades(t *testing.T) {
	w := marketWorld(t)
	_, _ = w.RegisterNewPlayer("owner", "Owner")
	owner := w.players["owner"]
	owner.Player.Credits = 0
	st := catalog.SharedModularStructure{OwnerID: "owner", AccessMode: "PUBLIC"}
	st.ID, st.SystemID, st.HasMarket = "st-1", catalog.CoreHomeSystemID, true
	w.sharedStructures = append(w.sharedStructures, st)
	refuse(t, w, "worker", `{"type":"SET_MARKET_TAX","structureId":"st-1","percent":5}`)
	for _, bad := range []string{"-1", "11", "2.5"} {
		refuse(t, w, "owner", `{"type":"SET_MARKET_TAX","structureId":"st-1","percent":`+bad+`}`)
	}
	do(t, w, "owner", `{"type":"SET_MARKET_TAX","structureId":"st-1","percent":10}`)

	setCargo(w, "issuer", 10)
	do(t, w, "issuer", order("sell", 20, 10, ""))
	dockAt(w, "worker", catalog.CoreHomeSystemID, "st-1")
	do(t, w, "worker", order("buy", 20, 10, ""))
	// 200 cr: 6 in fees and 2 paid earlier to list. The tax is for whoever chose the station.
	credits(t, w, 1000-2+194, 780)
	if owner.Player.Credits != 20 {
		t.Fatalf("owner got %d, want 20", owner.Player.Credits)
	}
}

func TestBoughtGoodsAndHistorySurviveRestart(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"issuer", "worker"} {
		js, _ := w.RegisterNewPlayer(id, id)
		_ = st.CreatePlayer(t.Context(), store.PlayerRecord{ID: id, Callsign: id, CurrentSystemID: catalog.CoreHomeSystemID, StateJSON: js})
		w.players[id].Player.Credits = 1000
		dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
	}
	do(t, w, "issuer", order("buy", 10, 40, ""))
	dockAt(w, "issuer", frontierSys, "")
	setCargo(w, "worker", 30)
	do(t, w, "worker", order("sell", 9, 30, ""))
	credits(t, w, 1000-400-4, 1000+300-9)
	w.players["worker"].ExchangeAllowance = 123
	w.players["worker"].Dirty = true
	w.FlushAll()
	_ = st.Close()

	st = openStore()
	defer st.Close()
	w2, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(w2.orders) != 1 || w2.orders[0].Remaining != 10 {
		t.Fatalf("orders after restart: %+v", w2.orders)
	}
	if got := w2.players["issuer"].Warehouses[catalog.CoreHomeSystemID][ferrite]; got != 30 {
		t.Fatalf("bought goods lost on restart: %d", got)
	}
	if got := w2.players["worker"].ExchangeAllowance; got != 123 {
		t.Fatalf("restarting refilled the exchange allowance: %v", got)
	}
	h := w2.history[ferrite]
	if len(h) != 1 || h[0].Units != 30 || h[0].Value != 300 {
		t.Fatalf("price history after restart: %+v", h)
	}
}

// Orders saved by an older server hold goods for collection, or amounts no longer allowed.
func TestOldOrdersAreUpgraded(t *testing.T) {
	w := marketWorld(t)
	old := func(id, side string, price int64, qty, left, waiting int) catalog.MarketOrder {
		return catalog.MarketOrder{ID: id, SystemID: catalog.CoreHomeSystemID, OwnerID: "worker", Side: side, ResourceID: ferrite,
			Price: price, Quantity: qty, Remaining: left, Uncollected: waiting}
	}
	w.orders = append(w.orders,
		old("bought", "buy", 10, 30, 0, 30),
		old("part", "buy", 10, 30, 20, 10),
		old("huge", "buy", 4e18, 3, 3, 0))
	w.upgradeOrdersLocked(t.Context())
	wantStored(t, w, "worker", 40)
	if len(w.orders) != 1 || w.orders[0].ID != "part" {
		t.Fatalf("orders kept: %+v", w.orders)
	}
	credits(t, w, 1000, 1000)
}

func TestTransfersRespectHoldSpace(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "issuer", 5)
	setCargo(w, "worker", 60)
	refuse(t, w, "issuer", `{"type":"P2P_TRANSFER","targetCallsign":"worker","resourceId":"ferrite","quantity":1}`)
	wantCargo(t, w, "issuer", 5)
	setCargo(w, "worker", 0)
	do(t, w, "issuer", `{"type":"P2P_TRANSFER","targetCallsign":"worker","credits":80,"resourceId":"ferrite","quantity":5}`)
	wantCargo(t, w, "worker", 5)
	credits(t, w, 920, 1080)
}

func TestGoodsRecoveredWhereMarketClosed(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "worker", 0)
	ps := w.players["worker"]
	ps.addToWarehouse(frontierSys, ferrite, 80)
	ps.Player.JumpTransit = &catalog.JumpTransitState{TargetSystemID: frontierSys}
	ps.Player.DockedStationID = nil
	w.completeTransitArrivalLocked(ps)
	wantCargo(t, w, "worker", 60)
	wantStored(t, w, "worker", 20)
}

// Random trading must never create or destroy credits or goods.
func TestRandomTradingConservesEverything(t *testing.T) {
	w := marketWorld(t)
	rng := rand.New(rand.NewSource(7))
	setCargo(w, "issuer", 60)
	setCargo(w, "worker", 60)
	who := []string{"issuer", "worker"}
	pick := func(list ...string) string { return list[rng.Intn(len(list))] }
	amount := func() string { return pick("1", "7", "25", "60", "4e18", "1e30", "-3") }
	accepted, granted := 0, int64(0)
	start := totals(t, w, who)
	for i := 1; i <= 5000; i++ {
		p := pick(who...)
		if rng.Intn(10) == 0 {
			if rng.Intn(2) == 0 {
				dockAt(w, p, frontierSys, "")
			} else {
				dockAt(w, p, catalog.CoreHomeSystemID, cradleDock)
			}
		}
		for _, id := range who { // fees would soon leave nobody able to trade
			w.players[id].Player.Credits += 5
			granted += 5
		}
		id := "none"
		if len(w.orders) > 0 {
			id = w.orders[rng.Intn(len(w.orders))].ID
		}
		cmd := pick(
			`{"type":"PLACE_MARKET_ORDER","side":"SIDE","resourceId":"ferrite","price":AMT,"quantity":QTY,"immediate":NOW}`,
			`{"type":"PLACE_MARKET_ORDER","side":"SIDE","resourceId":"ferrite","price":AMT,"quantity":QTY}`,
			`{"type":"CANCEL_MARKET_ORDER","orderId":"ID"}`,
			`{"type":"DEPOSIT_GOODS","resourceId":"ferrite","units":QTY}`,
			`{"type":"WITHDRAW_GOODS","resourceId":"ferrite","units":QTY}`,
			`{"type":"P2P_TRANSFER","targetCallsign":"WHO","credits":AMT,"resourceId":"ferrite","quantity":QTY}`,
		)
		cmd = strings.NewReplacer("SIDE", pick("buy", "sell"), "AMT", amount(), "QTY", amount(), "NOW", pick("true", "false"), "ID", id, "WHO", pick(who...)).Replace(cmd)
		if w.Dispatch(p, []byte(cmd)) == nil {
			accepted++
		}
		after := totals(t, w, who)
		if after.goods != 120 {
			t.Fatalf("step %d: %s by %s left %d ferrite", i, cmd, p, after.goods)
		}
		if i%250 != 0 {
			continue // reading the ledger is slow
		}
		if fees, _ := feesPaid(t, w); after.credits != start.credits+granted-fees {
			t.Fatalf("by step %d there are %d cr, want %d + %d - %d in fees", i, after.credits, start.credits, granted, fees)
		}
	}
	if _, trades := feesPaid(t, w); accepted < 500 || trades < 1000 {
		t.Fatalf("only %d commands accepted; the test isn't exercising much", accepted)
	}
}

type tradeTotals struct {
	credits int64
	goods   int
}

func totals(t *testing.T, w *World, who []string) (sum tradeTotals) {
	t.Helper()
	for _, id := range who {
		ps := w.players[id]
		if ps.Player.Credits < 0 || ps.Player.Cargo[ferrite] < 0 || ps.Player.Cargo[ferrite] > 60 {
			t.Fatalf("%s has %d cr, %d ferrite", id, ps.Player.Credits, ps.Player.Cargo[ferrite])
		}
		sum.credits += ps.Player.Credits
		sum.goods += ps.Player.Cargo[ferrite]
		for _, goods := range ps.Warehouses {
			sum.goods += goods[ferrite]
		}
	}
	for _, o := range w.orders {
		if o.Side == "buy" {
			sum.credits += o.Price * int64(o.Remaining)
		} else {
			sum.goods += o.Remaining
		}
	}
	return sum
}

// feesPaid is what the ledger says was destroyed in fees and what sellers were paid.
func feesPaid(t *testing.T, w *World) (fees, sales int64) {
	t.Helper()
	r, err := w.EconomyReport(t.Context(), 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return r.TotalDestroyed(), r.PlayerTrade
}

func TestOutpostProducesBothResources(t *testing.T) {
	w := marketWorld(t)
	ps := w.players["worker"]
	ps.Outposts = []catalog.OutpostState{{
		SystemID: catalog.CoreHomeSystemID, PlanetID: "core-0-p0", PrimaryResource: ferrite, SecondaryResource: catalog.ResourceSilicate,
		Richness: 1, ExtractorLevel: 1, StorageCapacity: 100, Storage: map[catalog.ResourceID]int{},
	}}
	op := &ps.Outposts[0]
	ground := float64(w.planetLocked(op.PlanetID).profile.Effects.Output) / 100
	for i := 0; i < 3600; i++ {
		w.stepMacroLocked(1)
	}
	for rid, rate := range map[catalog.ResourceID]float64{ferrite: 20, catalog.ResourceSilicate: 20 * 0.41} {
		if got := float64(op.Storage[rid]); math.Abs(got-rate*ground) > 1.01 {
			t.Fatalf("%s after an hour = %v, want about %v", rid, got, rate*ground)
		}
	}
	for i := 0; i < 3600*8; i++ {
		w.stepMacroLocked(1)
	}
	if total := op.Storage[ferrite] + op.Storage[catalog.ResourceSilicate]; total != 100 {
		t.Fatalf("storage = %d, want it full at 100", total)
	}
}

// Orders that are too old don't trade, also when the sweep that returns them has not come yet.
func TestExpiredOrdersDoNotTrade(t *testing.T) {
	for _, side := range []string{"buy", "sell"} {
		w := marketWorld(t)
		now := time.UnixMilli(20_000 * dayMs)
		w.now = func() time.Time { return now }
		other := map[string]string{"buy": "sell", "sell": "buy"}[side]
		setCargo(w, "worker", 10)
		setCargo(w, "issuer", 10)
		had, goods := w.players["worker"].Player.Credits, 10
		if side == "buy" {
			goods = 0 // bought units come back as credits
		}
		do(t, w, "worker", order(side, 20, 10, ""))
		do(t, w, "issuer", order(other, 20, 4, `,"immediate":true`))
		fee := feeOn(200, catalog.Rules.Market.ListingFeeShare)
		now = now.Add(time.Duration(catalog.Rules.Market.OrderDays) * 24 * time.Hour)
		if len(w.bookLocked(other, ferrite, catalog.CoreHomeSystemID)) != 0 {
			t.Error("an expired order is shown")
		}
		if err := w.Dispatch("issuer", []byte(order(other, 20, 6, `,"immediate":true`))); err == nil {
			t.Error("traded with an expired order")
		}
		w.expireOrdersLocked(t.Context(), now.UnixMilli())
		ps := w.players["worker"]
		want, stored := had-fee-80, 4
		if side == "sell" {
			want, stored = had-fee+80-feeOn(80, catalog.Rules.Market.SaleFeeShare), goods-4
		}
		if ps.Player.Credits != want || ps.Warehouses[catalog.CoreHomeSystemID][ferrite] != stored || len(w.orders) != 0 {
			t.Errorf("%s: %d cr, want %d; %v stored, want %d; %d orders", side, ps.Player.Credits, want, ps.Warehouses, stored, len(w.orders))
		}
	}
}
