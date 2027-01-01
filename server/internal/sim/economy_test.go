package sim

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

func TestEconomyReport(t *testing.T) {
	w := marketWorld(t) // two players with 1,000 cr each
	now := time.Now()
	setCargo(w, "worker", 50)
	do(t, w, "worker", `{"type":"SELL_CARGO","resourceId":"ferrite"}`)
	sold := w.players["worker"].Player.Credits - 1000
	w.players["worker"].Player.Credits += 400                        // set-up, not in the ledger
	do(t, w, "worker", `{"type":"BUY_MODULE","moduleId":"tank_t2"}`) // 1,400 cr
	setCargo(w, "worker", 5)
	do(t, w, "issuer", `{"type":"PLACE_MARKET_ORDER","side":"buy","resourceId":"ferrite","price":20,"quantity":10}`)
	do(t, w, "worker", order("sell", 20, 5, ""))
	const fees = 2 + 3 // listing 200 cr, then selling 100 cr
	// Last week's sale must not appear in a one-day report.
	old := now.AddDate(0, 0, -5).UnixMilli()
	if err := w.store.RecordLedgerTx(t.Context(), "old", "market_sell", moveEntries("npc:exchange", "player:worker", "credits", 7), old); err != nil {
		t.Fatal(err)
	}

	r, err := w.EconomyReport(t.Context(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.TotalCreated() != sold || r.TotalDestroyed() != 1400+fees || r.PlayerTrade != 100-3 || r.NPCTrade != sold {
		t.Errorf("created %d destroyed %d player trade %d npc trade %d", r.TotalCreated(), r.TotalDestroyed(), r.PlayerTrade, r.NPCTrade)
	}
	// 2,400 at the start. 100 of it is still held for the open order.
	if r.Players != 2 || r.Supply != 1000+sold-fees || r.Escrow != 100 || r.MedianWallet != 798 {
		t.Errorf("supply: %+v", r)
	}
	week, err := w.EconomyReport(t.Context(), 7, now)
	if err != nil || week.TotalCreated() != sold+7 || len(week.Days) != 7 || week.Days[1].Created != 7 {
		t.Errorf("week: %+v, %v", week.Days, err)
	}
	var out bytes.Buffer
	week.Print(&out)
	if !strings.Contains(out.String(), "Sold to exchange") {
		t.Errorf("report:\n%s", out.String())
	}
	for _, days := range []int{0, -1, maxReportDays + 1} {
		if _, err := w.EconomyReport(t.Context(), days, now); !errors.Is(err, ErrInvalidReportDays) {
			t.Errorf("%d days: %v", days, err)
		}
	}
}

func TestContractCollateralIsNotTrade(t *testing.T) {
	w := newContractWorld(t)
	cmd := post(t, w, `"kind":"haul","targetSystemId":"core-0","resourceId":"ferrite","quantity":10,"collateralCredits":100`)
	if got := w.contractEscrowLocked(); got != 500 {
		t.Fatalf("escrow = %d, want 400 reward + 100 collateral", got)
	}
	dockAt(w, "worker", "core-0", cradleDock)
	setCargo(w, "worker", 10)
	do(t, w, "worker", cmd("COMPLETE_CONTRACT"))
	r, err := w.EconomyReport(t.Context(), 1, time.Now())
	if err != nil || r.PlayerTrade != 400 || r.Escrow != 0 || r.Supply != 2000 {
		t.Fatalf("report %+v, %v", r, err)
	}
}

// Every credit in a simulated game must be explained by the ledger.
func TestSimulationAccountsForEveryCredit(t *testing.T) {
	t.Parallel() // long, and only reads the rules
	for _, run := range []struct {
		players int
		stop    bool
	}{{1, false}, {5, false}, {5, true}} {
		players := run.players
		r, err := Simulate(SimulateOptions{Players: players, Days: 10, Seed: 42077, FleetSize: 5, Stop: run.stop})
		if err != nil {
			t.Fatal(err)
		}
		if r.Unexplained != 0 {
			t.Errorf("%d players: %d credits unexplained", players, r.Unexplained)
		}
		// Ships and research come first, and AI ships later, except for idle owners who want nothing else.
		if (run.stop && r.Days[9].FleetShips == 0) || len(r.MeridianHours) == 0 || len(r.DriveMinutes) == 0 || r.Report.TotalDestroyed() == 0 || len(r.Days) != 10 {
			t.Errorf("%d players did not play: %+v", players, r)
		}
		if players == 5 && r.RelicsFound == 0 {
			t.Errorf("nobody explored: %+v", r)
		}
	}
	for _, opts := range []SimulateOptions{{Players: 0, Days: 1}, {Players: 1, Days: 0}, {Players: 201, Days: 1}, {Players: 1, Days: maxSimDays + 1}, {Players: 1, Days: 1, FleetSize: -1}} {
		if _, err := Simulate(opts); err == nil {
			t.Errorf("accepted %+v", opts)
		}
	}
}

// The same with the planned prices: nothing the plans charge or pay may bypass the ledger, and the game's own rules come back.
func TestPlannedEconomyAccountsForEveryCredit(t *testing.T) {
	upkeep := catalog.Rules.Fleet.UpkeepPerShipHour
	restore := usePlannedRules()
	r, err := Simulate(SimulateOptions{Players: 3, Days: 30, Seed: 42077, FleetSize: 6, Plan: &SimPlan{Aims: "bes", HomeParts: 0.5, Extras: true}})
	restore()
	if err != nil {
		t.Fatal(err)
	}
	colonies := 0
	for _, p := range r.Pilots {
		colonies += p.Colonies
	}
	if r.Unexplained != 0 || colonies == 0 {
		t.Errorf("%d credits unexplained, %d colonies", r.Unexplained, colonies)
	}
	if catalog.Rules.Fleet.UpkeepPerShipHour != upkeep || catalog.ResearchTree["leviathan"].Name == "leviathan" {
		t.Error("the planned rules stayed in place")
	}
}

var _ store.Store = (*simStore)(nil)
