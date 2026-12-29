package sim

import (
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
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

func TestOversizedOldOrderCanOnlyBeCancelled(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "worker", 5)
	w.orders = append(w.orders, catalog.MarketOrder{ID: "old", SystemID: catalog.CoreHomeSystemID, OwnerID: "issuer", Side: "buy", ResourceID: ferrite, Price: 4e18, Quantity: 3, Remaining: 3})
	refuse(t, w, "worker", orderCmd("FILL_MARKET_ORDER", w, `,"quantity":1`))
	wantCargo(t, w, "worker", 5)
}

func TestCancelledSaleStaysInItsSystem(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "worker", 50)
	do(t, w, "worker", `{"type":"PLACE_MARKET_ORDER","side":"sell","resourceId":"ferrite","price":9,"quantity":50}`)
	dockAt(w, "worker", frontierSys, "")
	do(t, w, "worker", orderCmd("CANCEL_MARKET_ORDER", w, ""))
	wantCargo(t, w, "worker", 0)
	refuse(t, w, "worker", orderCmd("COLLECT_MARKET_ORDER", w, ""))
	refuse(t, w, "issuer", orderCmd("COLLECT_MARKET_ORDER", w, ""))
	refuse(t, w, "issuer", orderCmd("FILL_MARKET_ORDER", w, `,"quantity":1`))

	dockAt(w, "worker", catalog.CoreHomeSystemID, "")
	refuse(t, w, "worker", orderCmd("COLLECT_MARKET_ORDER", w, ""))
	dockAt(w, "worker", catalog.CoreHomeSystemID, cradleDock)
	setCargo(w, "worker", 20) // 60 m³ hold: only 40 more fit
	do(t, w, "worker", orderCmd("COLLECT_MARKET_ORDER", w, ""))
	wantCargo(t, w, "worker", 60)
	setCargo(w, "worker", 0)
	do(t, w, "worker", orderCmd("COLLECT_MARKET_ORDER", w, ""))
	wantCargo(t, w, "worker", 10)
	if len(w.orders) != 0 {
		t.Fatalf("collected order not closed: %+v", w.orders)
	}
}

func TestBoughtGoodsWaitForTheBuyer(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"issuer", "worker"} {
		_, _ = w.RegisterNewPlayer(id, id)
		w.players[id].Player.Credits = 1000
		dockAt(w, id, catalog.CoreHomeSystemID, cradleDock)
	}
	do(t, w, "issuer", `{"type":"PLACE_MARKET_ORDER","side":"buy","resourceId":"ferrite","price":10,"quantity":30}`)
	dockAt(w, "issuer", frontierSys, "")
	setCargo(w, "worker", 30)
	do(t, w, "worker", orderCmd("FILL_MARKET_ORDER", w, `,"quantity":30`))
	credits(t, w, 700, 1300)
	wantCargo(t, w, "issuer", 0)
	if s, _ := w.BuildSnapshot("issuer"); len(s.Multiplayer.MarketOrders) != 1 || s.Multiplayer.MarketOrders[0].Uncollected != 30 {
		t.Fatalf("buyer should see waiting goods from another system: %+v", s.Multiplayer.MarketOrders)
	}
	if s, _ := w.BuildSnapshot("worker"); len(s.Multiplayer.MarketOrders) != 0 {
		t.Fatalf("others should not see waiting goods: %+v", s.Multiplayer.MarketOrders)
	}
	_ = st.Close()

	st = openStore()
	defer st.Close()
	w2, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(w2.orders) != 1 || w2.orders[0].Uncollected != 30 {
		t.Fatalf("waiting goods lost on restart: %+v", w2.orders)
	}
}

func TestTradesRespectDockingAndHoldSpace(t *testing.T) {
	w := marketWorld(t)
	setCargo(w, "issuer", 50)
	do(t, w, "issuer", `{"type":"PLACE_MARKET_ORDER","side":"sell","resourceId":"ferrite","price":2,"quantity":50}`)
	setCargo(w, "worker", 20)
	refuse(t, w, "worker", orderCmd("FILL_MARKET_ORDER", w, `,"quantity":41`))
	refuse(t, w, "issuer", orderCmd("FILL_MARKET_ORDER", w, `,"quantity":1`))
	dockAt(w, "worker", catalog.CoreHomeSystemID, "")
	refuse(t, w, "worker", orderCmd("FILL_MARKET_ORDER", w, `,"quantity":1`))
	dockAt(w, "worker", catalog.CoreHomeSystemID, cradleDock)
	do(t, w, "worker", orderCmd("FILL_MARKET_ORDER", w, `,"quantity":40`))
	wantCargo(t, w, "worker", 60)
	credits(t, w, 1080, 920)

	setCargo(w, "issuer", 5)
	refuse(t, w, "issuer", `{"type":"P2P_TRANSFER","targetCallsign":"worker","resourceId":"ferrite","quantity":1}`)
	wantCargo(t, w, "issuer", 5)
	setCargo(w, "worker", 0)
	do(t, w, "issuer", `{"type":"P2P_TRANSFER","targetCallsign":"worker","credits":80,"resourceId":"ferrite","quantity":5}`)
	wantCargo(t, w, "worker", 5)
	credits(t, w, 1000, 1000)
}

func TestGoodsRecoveredWhereMarketClosed(t *testing.T) {
	w := marketWorld(t)
	w.orders = append(w.orders, catalog.MarketOrder{ID: "o", SystemID: frontierSys, OwnerID: "worker", Side: "sell", ResourceID: ferrite, Price: 5, Quantity: 80, Uncollected: 80})
	setCargo(w, "worker", 0)
	ps := w.players["worker"]
	ps.Player.JumpTransit = &catalog.JumpTransitState{TargetSystemID: frontierSys}
	ps.Player.DockedStationID = nil
	w.completeTransitArrivalLocked(ps)
	wantCargo(t, w, "worker", 60)
	if w.orders[0].Uncollected != 20 {
		t.Fatalf("left behind = %d, want 20", w.orders[0].Uncollected)
	}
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
	accepted := 0
	for i := 0; i < 5000; i++ {
		p := pick(who...)
		if rng.Intn(10) == 0 {
			if rng.Intn(2) == 0 {
				dockAt(w, p, frontierSys, "")
			} else {
				dockAt(w, p, catalog.CoreHomeSystemID, cradleDock)
			}
		}
		id := "none"
		if len(w.orders) > 0 {
			id = w.orders[rng.Intn(len(w.orders))].ID
		}
		cmd := pick(
			`{"type":"PLACE_MARKET_ORDER","side":"SIDE","resourceId":"ferrite","price":AMT,"quantity":QTY}`,
			`{"type":"FILL_MARKET_ORDER","orderId":"ID","quantity":QTY}`,
			`{"type":"CANCEL_MARKET_ORDER","orderId":"ID"}`,
			`{"type":"COLLECT_MARKET_ORDER","orderId":"ID"}`,
			`{"type":"P2P_TRANSFER","targetCallsign":"WHO","credits":AMT,"resourceId":"ferrite","quantity":QTY}`,
		)
		cmd = strings.NewReplacer("SIDE", pick("buy", "sell"), "AMT", amount(), "QTY", amount(), "ID", id, "WHO", pick(who...)).Replace(cmd)
		if w.Dispatch(p, []byte(cmd)) == nil {
			accepted++
		}
		var cr int64
		goods := 0
		for _, id := range who {
			pl := w.players[id].Player
			if pl.Credits < 0 || pl.Cargo[ferrite] < 0 || pl.Cargo[ferrite] > 60 {
				t.Fatalf("step %d %s: %s has %d cr, %d ferrite", i, cmd, id, pl.Credits, pl.Cargo[ferrite])
			}
			cr += pl.Credits
			goods += pl.Cargo[ferrite]
		}
		for _, o := range w.orders {
			goods += o.Uncollected
			if o.Side == "buy" {
				cr += o.Price * int64(o.Remaining)
			} else {
				goods += o.Remaining
			}
		}
		if cr != 2000 || goods != 120 {
			t.Fatalf("step %d: %s by %s left %d cr and %d ferrite", i, cmd, p, cr, goods)
		}
	}
	if accepted < 500 {
		t.Fatalf("only %d trades accepted; the test isn't exercising much", accepted)
	}
}

// Rates match stepEmpireMacro in src/sim-core/empire.ts.
func TestOutpostProducesBothResources(t *testing.T) {
	w := marketWorld(t)
	ps := w.players["worker"]
	ps.Outposts = []catalog.OutpostState{{
		SystemID: catalog.CoreHomeSystemID, PrimaryResource: ferrite, SecondaryResource: catalog.ResourceSilicate,
		Richness: 1, ExtractorLevel: 1, StorageCapacity: 100, Storage: map[catalog.ResourceID]int{},
	}}
	op := &ps.Outposts[0]
	for i := 0; i < 600; i++ {
		w.stepMacroLocked(1)
	}
	for rid, rate := range map[catalog.ResourceID]float64{ferrite: 0.085, catalog.ResourceSilicate: 0.035} {
		if got := float64(op.Storage[rid]); math.Abs(got-rate*600) > 1.01 {
			t.Fatalf("%s after 10 min = %v, want about %v", rid, got, rate*600)
		}
	}
	for i := 0; i < 3600; i++ {
		w.stepMacroLocked(1)
	}
	if total := op.Storage[ferrite] + op.Storage[catalog.ResourceSilicate]; total != 100 {
		t.Fatalf("storage = %d, want it full at 100", total)
	}
}
