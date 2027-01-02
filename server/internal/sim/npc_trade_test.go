package sim

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

func TestTradeWithNPCColonies(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	// tests/buildings.test.ts expects the same.
	if n, total := colonyPays("life_support", 8, 3500, 1500); n != 7 || total != 1388 {
		t.Errorf("%d sold for %d", n, total)
	}

	w, _ := NewWorld(42077, 20, nil)
	w.PlaceNPCs()
	if _, err := w.RegisterNewPlayer("p", "Pilot"); err != nil {
		t.Fatal(err)
	}
	ps, day := w.players["p"], time.UnixMilli(20_000*dayMs)
	w.now = func() time.Time { return day }
	var town, far catalog.OutpostState
	for sys, op := range npcTowns(w) {
		if w.stars[sys].Security == catalog.SecurityCore {
			town = op
		} else if op.Stage == 1 && !w.sellsSupplies(sys) {
			far = op
		}
	}
	send := func(kind string, op catalog.OutpostState, rid string, units int) *CmdError {
		return w.Dispatch("p", []byte(fmt.Sprintf(`{"type":%q,"planetId":%q,"resourceId":%q,"units":%d}`, kind, op.PlanetID, rid, units)))
	}
	ps.Player.Cargo = map[catalog.ResourceID]int{"life_support": 40}
	if send("SELL_TO_COLONY", town, "life_support", 0) == nil {
		t.Fatal("sold from another system")
	}
	ps.CurrentSystemID = town.SystemID
	before := ps.Player.Credits
	if err := send("SELL_TO_COLONY", town, "life_support", 0); err != nil {
		t.Fatal(err)
	}
	earned := ps.Player.Credits - before
	if left := ps.Player.Cargo["life_support"]; earned < 4700 || earned > 5000 || left == 0 || float64(earned) != w.paidTodayLocked(ps) {
		t.Errorf("earned %d with %d left over", earned, left)
	}
	if ps.ExchangeAllowance > catalog.Rules.Market.AllowanceMax-float64(earned) {
		t.Error("the exchange does not count it")
	}
	if send("SELL_TO_COLONY", town, "life_support", 0) == nil {
		t.Error("sold past the limit of the day")
	}
	day = day.Add(24 * time.Hour)
	ps.ExchangeAllowance = 100
	if send("SELL_TO_COLONY", town, "life_support", 1) == nil {
		t.Error("sold past the allowance")
	}
	ps.ExchangeAllowance = 5000
	if err := send("SELL_TO_COLONY", town, "life_support", 1); err != nil {
		t.Errorf("the next day: %v", err)
	}

	ps.Player.Cargo = map[catalog.ResourceID]int{}
	ps.Player.Credits = 60
	if err := send("BUY_FROM_COLONY", town, "food", 1); err != nil || ps.Player.Credits != 10 || ps.Player.Cargo["food"] != 1 {
		t.Errorf("%v, %d cr, %v", err, ps.Player.Credits, ps.Player.Cargo)
	}
	ps.Player.Credits = 1e6
	for _, bad := range []func() *CmdError{
		func() *CmdError { return send("BUY_FROM_COLONY", town, "food", 0) },
		func() *CmdError { return send("BUY_FROM_COLONY", town, "food", -5) },
		func() *CmdError { return send("BUY_FROM_COLONY", town, "food", 90_000) },
		func() *CmdError { return send("BUY_FROM_COLONY", town, "ferrite", 1) },
		func() *CmdError { return send("SELL_TO_COLONY", town, "food", -1) },
		func() *CmdError { ps.CurrentSystemID = far.SystemID; return send("BUY_FROM_COLONY", far, "food", 1) },
		func() *CmdError {
			ps.Player.Cargo["consumer_goods"] = 1
			return send("SELL_TO_COLONY", far, "consumer_goods", 1)
		},
	} {
		if bad() == nil {
			t.Error("a bad trade went through")
		}
	}
}
