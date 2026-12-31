package sim

import (
	"math"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store/storetest"
)

// balanceWorld has two players with 1,000 cr each, and a clock the test moves a day at a time.
func balanceWorld(t *testing.T) (*World, func(credits int64)) {
	w := marketWorld(t)
	day := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return day }
	return w, func(credits int64) {
		for _, ps := range w.players {
			ps.Player.Credits = credits
		}
		day = day.AddDate(0, 0, 1)
		w.balanceEconomyLocked()
		w.balanceEconomyLocked() // only once a day
	}
}

func TestAllowanceFollowsTheMoneySupply(t *testing.T) {
	w, nextDay := balanceWorld(t)
	want := func(when string, percent int) {
		t.Helper()
		if w.balance.Percent != percent {
			t.Fatalf("%s: %d%%, want %d%%", when, w.balance.Percent, percent)
		}
	}
	for range 7 {
		nextDay(1000)
	}
	nextDay(1050)
	want("5% growth", 100)
	nextDay(1060)
	want("6% growth", 90)
	for range 10 {
		nextDay(w.players["worker"].Player.Credits * 2)
	}
	want("runaway growth", 50)
	if n := len(w.balance.Samples); n != 8 {
		t.Errorf("kept %d samples, want 8", n)
	}
	w.players["worker"].ExchangeAllowance = 24000
	grown := w.players["worker"].Player.Credits
	w.players["worker"].Player.Credits = 1000 // rich pilots get less, see below
	w.stepMacroLocked(1)
	if got := w.players["worker"].ExchangeAllowance; got != 12000 {
		t.Errorf("allowance at 50%% = %v", got)
	}
	w.players["worker"].ExchangeAllowance = 0
	w.stepMacroLocked(3600)
	if got := w.players["worker"].ExchangeAllowance; got != 3000 {
		t.Errorf("an hour's refill at 50%% = %v", got)
	}
	w.players["worker"].Player.Credits = grown
	if got := w.newDefaultSession("new", "new").ExchangeAllowance; got != 12000 {
		t.Errorf("a new player starts with %v", got)
	}
	for range 40 {
		nextDay(w.players["worker"].Player.Credits * 9 / 10)
	}
	want("long decline", 200)
}

func TestExchangeBuysLessFromPilotsWhoHoldALot(t *testing.T) {
	w := marketWorld(t)
	ps := w.players["worker"]
	for _, c := range []struct {
		credits    int64
		fixed      bool
		most, hour float64
	}{{100_000, false, 24000, 6000}, {200_000, false, 12000, 3000}, {400_000, false, 6000, 1500}, {400_000, true, 24000, 6000}} {
		ps.Player.Credits, w.balance.Fixed = c.credits, c.fixed
		ps.ExchangeAllowance = 24000
		w.stepMacroLocked(1)
		if got := ps.ExchangeAllowance; got != c.most {
			t.Errorf("%+v: can sell for %v", c, got)
		}
		ps.ExchangeAllowance = 0
		w.stepMacroLocked(3600)
		if got := ps.ExchangeAllowance; math.Abs(got-c.hour) > 1e-6 {
			t.Errorf("%+v: %v returned in an hour", c, got)
		}
		if s := w.ownSnapshotLocked(ps); s.AllowanceMax != c.most || s.AllowanceShare != c.most/24000 {
			t.Errorf("%+v: shown %v, share %v", c, s.AllowanceMax, s.AllowanceShare)
		}
	}
}

func TestWhatCountsAsGrowth(t *testing.T) {
	w, nextDay := balanceWorld(t)
	for range 7 {
		nextDay(1000)
	}
	// Locking credits in an order is not a loss, and a gift from an operator is not growth.
	do(t, w, "issuer", order("buy", 10, 50, ""))
	if s := w.activeSupplyLocked(); s.Credits != 2000-5 || s.Players != 2 { // 5 cr listing fee
		t.Fatalf("supply %+v", s)
	}
	w.orders = nil
	if _, _, err := w.GrantCredits("worker", 1_000_000); err != nil {
		t.Fatal(err)
	}
	if first := w.balance.Samples[0]; first.Credits != 1_002_000 {
		t.Fatalf("sample after a gift: %+v", first)
	}
	// Someone who stopped playing no longer counts.
	w.players["worker"].Online = false
	w.players["worker"].OfflineSec = float64(catalog.Rules.Market.Balance.Days+1) * daySec
	if s := w.activeSupplyLocked(); s.Players != 1 {
		t.Fatalf("counted an absent player: %+v", s)
	}
}

func TestOperatorFixesTheAllowance(t *testing.T) {
	w, nextDay := balanceWorld(t)
	if _, err := w.SetAllowance(150); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		nextDay(1000 * int64(i+1))
	}
	if w.balance.Percent != 150 {
		t.Fatalf("moved a fixed allowance to %d%%", w.balance.Percent)
	}
	if _, err := w.SetAllowance(0); err != nil {
		t.Fatal(err)
	}
	nextDay(20_000)
	if w.balance.Percent != 140 {
		t.Fatalf("automatic again: %d%%, want 140%%", w.balance.Percent)
	}
	for _, bad := range []int{-10, 49, 201} {
		if _, err := w.SetAllowance(bad); err == nil {
			t.Errorf("accepted %d%%", bad)
		}
	}
}

func TestBalanceSurvivesRestart(t *testing.T) {
	openStore := storetest.New(t)
	st := openStore()
	w, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.RegisterNewPlayer("p1", "Ace"); err != nil {
		t.Fatal(err)
	}
	w.balanceEconomyLocked()
	if _, err := w.SetAllowance(70); err != nil {
		t.Fatal(err)
	}
	w.WaitForSaves()
	_ = st.Close()
	st = openStore()
	defer st.Close()
	w2, err := NewWorld(42077, 20, st)
	if err != nil {
		t.Fatal(err)
	}
	if b := w2.balance; b.Percent != 70 || !b.Fixed || len(b.Samples) != 1 {
		t.Fatalf("after a restart: %+v", b)
	}
}
