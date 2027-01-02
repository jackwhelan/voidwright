package sim

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const maxReportDays = 90

var ErrInvalidReportDays = fmt.Errorf("days must be between 1 and %d", maxReportDays)

// Reasons that make up trade, including those only found in older ledgers.
var (
	playerTradeReasons = []string{"order_trade", "order_fill_buy", "order_fill_sell", "relay_toll", "contract_payout"}
	npcTradeReasons    = []string{"market_sell", "market_buy", "npc_colony", "npc_haul", "npc_order", "trader_sale", "fleet_miner_sell", "fleet_hauler_sell"}
)

type ReasonTotal struct {
	Reason  string `json:"reason"`
	Credits int64  `json:"credits"`
}

type DayTotal struct {
	Date      string `json:"date"`
	Created   int64  `json:"created"`
	Destroyed int64  `json:"destroyed"`
}

// EconomyReport says where credits came from and went. Today counts as one of the days.
type EconomyReport struct {
	Players int `json:"players"`
	Online  int `json:"online"`
	// Supply is every credit players hold, plus those locked in orders and contracts.
	Supply       int64         `json:"supply"`
	Escrow       int64         `json:"escrow"`
	MedianWallet int64         `json:"medianWallet"`
	TopTenth     float64       `json:"topTenthShare"` // richest 10% of players' share of wallets
	Created      []ReasonTotal `json:"created"`
	Destroyed    []ReasonTotal `json:"destroyed"`
	Days         []DayTotal    `json:"days"`
	PlayerTrade  int64         `json:"playerTrade"`
	NPCTrade     int64         `json:"npcTrade"`
	Exchange     string        `json:"exchange"` // its allowance, in words
	// Givers sent other pilots more than half of what they earned in the last week. Someone who
	// feeds one pilot from many shows up here.
	Givers []GiverTotal `json:"givers"`
	// Colonies counts those of players, and InnerColonies those in the Core and Frontier, where new pilots need room.
	Colonies      int `json:"colonies"`
	InnerColonies int `json:"innerColonies"`
}

type GiverTotal struct {
	Callsign string `json:"callsign"`
	Gave     int64  `json:"gave"`
	Earned   int64  `json:"earned"`
}

// leastGiven keeps small gifts between friends out of the report.
const leastGiven = 1000

func (r EconomyReport) TotalCreated() int64   { return sumTotals(r.Created) }
func (r EconomyReport) TotalDestroyed() int64 { return sumTotals(r.Destroyed) }

// PlayerTradeShare is the share of trade value that was between players, from 0 to 1.
func (r EconomyReport) PlayerTradeShare() float64 {
	return share(r.PlayerTrade, r.PlayerTrade+r.NPCTrade)
}

// EconomyReport covers the last days UTC days, up to now.
func (w *World) EconomyReport(ctx context.Context, days int, now time.Time) (EconomyReport, error) {
	if days < 1 || days > maxReportDays {
		return EconomyReport{}, ErrInvalidReportDays
	}
	if w.store == nil {
		return EconomyReport{}, errors.New("no ledger")
	}
	w.WaitForSaves()
	first := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	flows := make([][]store.CreditFlow, days)
	dates := make([]string, days)
	// One day at a time, so the game can write to the ledger in between.
	for i := range days {
		from := first.AddDate(0, 0, i)
		f, err := w.store.CreditFlows(ctx, from.UnixMilli(), from.AddDate(0, 0, 1).UnixMilli())
		if err != nil {
			return EconomyReport{}, err
		}
		flows[i], dates[i] = f, from.Format(time.DateOnly)
	}
	givers, err := w.store.BigGivers(ctx, now.AddDate(0, 0, -7).UnixMilli(), now.UnixMilli()+1, leastGiven)
	if err != nil {
		return EconomyReport{}, err
	}
	r := sumFlows(dates, flows)
	w.mu.RLock()
	defer w.mu.RUnlock()
	for _, g := range givers {
		if ps := w.players[g.PlayerID]; ps != nil {
			r.Givers = append(r.Givers, GiverTotal{ps.Callsign, g.Gave, g.Earned})
		}
	}
	for _, ps := range w.players {
		for i := range ps.Outposts {
			if op := &ps.Outposts[i]; op.Tier == catalog.OutpostTierColony {
				r.Colonies++
				if innerSystem(w.stars[op.SystemID]) {
					r.InnerColonies++
				}
			}
		}
	}
	w.addWalletsLocked(&r)
	r.Exchange = w.allowanceTextLocked()
	return r, nil
}

func sumFlows(dates []string, flows [][]store.CreditFlow) EconomyReport {
	r := EconomyReport{Days: make([]DayTotal, len(dates))}
	created, destroyed := map[string]int64{}, map[string]int64{}
	for i, day := range flows {
		r.Days[i].Date = dates[i]
		for _, f := range day {
			r.Days[i].Created += f.Created
			r.Days[i].Destroyed += f.Destroyed
			created[f.Reason] += f.Created
			destroyed[f.Reason] += f.Destroyed
			switch {
			case slices.Contains(playerTradeReasons, f.Reason):
				r.PlayerTrade += f.ToPlayers
			case slices.Contains(npcTradeReasons, f.Reason):
				r.NPCTrade += f.Created + f.Destroyed
			}
		}
	}
	r.Created, r.Destroyed = sortTotals(created), sortTotals(destroyed)
	return r
}

func (w *World) addWalletsLocked(r *EconomyReport) {
	wallets := make([]int64, 0, len(w.players))
	var held int64
	for _, ps := range w.players {
		if ps.Online {
			r.Online++
		}
		wallets = append(wallets, ps.Player.Credits)
		held += ps.Player.Credits
		r.Escrow += ps.CareFund
	}
	r.Players = len(wallets)
	for _, o := range w.orders {
		if o.Side == "buy" {
			r.Escrow += o.Price * int64(o.Remaining)
		}
	}
	r.Escrow += w.contractEscrowLocked()
	r.Supply = held + r.Escrow
	if len(wallets) == 0 {
		return
	}
	slices.Sort(wallets)
	r.MedianWallet = wallets[len(wallets)/2]
	var top int64
	for _, c := range wallets[len(wallets)-(len(wallets)+9)/10:] {
		top += c
	}
	r.TopTenth = share(top, held)
}

func share(part, whole int64) float64 {
	if whole <= 0 {
		return 0
	}
	return float64(part) / float64(whole)
}

func sumTotals(list []ReasonTotal) int64 {
	var n int64
	for _, t := range list {
		n += t.Credits
	}
	return n
}

func sortTotals(m map[string]int64) []ReasonTotal {
	out := make([]ReasonTotal, 0, len(m))
	for reason, n := range m {
		if n > 0 {
			out = append(out, ReasonTotal{reason, n})
		}
	}
	slices.SortFunc(out, func(a, b ReasonTotal) int {
		return cmp.Or(cmp.Compare(b.Credits, a.Credits), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

// Print writes the report as plain text.
func (r EconomyReport) Print(out io.Writer) {
	created, destroyed := r.TotalCreated(), r.TotalDestroyed()
	fmt.Fprintf(out, "Economy, %s to %s (UTC)\n\n", r.Days[0].Date, r.Days[len(r.Days)-1].Date)
	table(out, func(p func(cells ...string)) {
		p("Players", commas(int64(r.Players)), fmt.Sprintf("(%d online)", r.Online))
		p("Credits in circulation", commas(r.Supply), fmt.Sprintf("(%s in open orders, contracts and reserve funds)", commas(r.Escrow)))
		p("Median wallet", commas(r.MedianWallet))
		p("Held by richest 10%", percent(r.TopTenth))
		p("Created", commas(created))
		p("Destroyed", commas(destroyed), fmt.Sprintf("(%s of created)", percent(share(destroyed, created))))
		p("Traded between players", commas(r.PlayerTrade), fmt.Sprintf("(%s of all trade)", percent(r.PlayerTradeShare())))
	})
	if r.Colonies > 0 {
		fmt.Fprintf(out, "\nPlayers have %s colonies, %s of them in the Core and Frontier.\n", commas(int64(r.Colonies)), commas(int64(r.InnerColonies)))
	}
	if len(r.Givers) > 0 {
		fmt.Fprintln(out, "\nGave other pilots more than half of what they earned in the last 7 days")
		table(out, func(p func(cells ...string)) {
			for _, g := range r.Givers {
				p("  "+g.Callsign, commas(g.Gave), "earned "+commas(g.Earned))
			}
		})
	}
	if r.Exchange != "" {
		fmt.Fprintf(out, "\nThe exchange %s.\n", r.Exchange)
	}
	for _, side := range []struct {
		title string
		list  []ReasonTotal
		total int64
	}{{"Where credits came from", r.Created, created}, {"Where credits went", r.Destroyed, destroyed}} {
		fmt.Fprintf(out, "\n%s\n", side.title)
		if len(side.list) == 0 {
			fmt.Fprintln(out, "  nothing")
			continue
		}
		table(out, func(p func(cells ...string)) {
			for _, t := range side.list {
				p("  "+reasonName(t.Reason), commas(t.Credits), percent(share(t.Credits, side.total)))
			}
		})
	}
	fmt.Fprintln(out, "\nBy day")
	table(out, func(p func(cells ...string)) {
		p("  Date", "Created", "Destroyed", "Change")
		for _, d := range r.Days {
			p("  "+d.Date, commas(d.Created), commas(d.Destroyed), commas(d.Created-d.Destroyed))
		}
	})
}

var reasonNames = map[string]string{
	"fleet_miner_sell": "AI miner sales", "fleet_hauler_sell": "AI hauler sales", "fleet_escort_patrol": "AI escort patrols",
	"fleet_escort_bounty": "AI escort kills", "fleet_upkeep": "AI ship upkeep", "administration": "Colony administration", "outpost_upkeep": "Outpost upkeep", "listing_fee": "Market listing fees", "order_trade": "Market sale fees",
	"colony_tax": "Colony taxes", "market_sell": "Sold to exchange", "npc_colony": "Trade with NPC colonies", "npc_haul": "Haul jobs for NPC colonies", "npc_order": "Exchange offers of NPC colonies", "trader_sale": "Sold to lone traders", "delivery": "Exchange deliveries",
	"market_buy": "Bought from exchange", "defense_bounty": "Turret kills", "admin_grant": "Operator grants", "account_deleted": "Deleted accounts",
	"commission_fleet": "AI ships", "decommission_fleet": "AI ships scrapped", "deploy_outpost": "Outposts",
	"upgrade_outpost": "Outpost upgrades", "evolve_colony": "Colonies founded", "colony_building": "Colony buildings", "colony_stage": "Colony stages", "colony_speciality": "Colony specialities", "governor": "Governors", "grand_project": "Grand projects", "colony_removal": "Colony buildings removed", "colony_supplies": "Colony supplies", "colony_delivery": "Colony deliveries", "raid_repair": "Raid repairs", "defence_upkeep": "Upkeep of defences", "sky_reward": "Comets and supernovas", "star_shield": "Shields against supernovas", "build_structure": "Stations",
	"upgrade_structure": "Station upgrades", "decommission_structure": "Stations recycled", "buy_module": "Modules",
	"buy_hull": "Hulls", "buy_insurance": "Insurance", "insurance_payout": "Insurance payouts", "insurance_refund": "Insurance refunds", "research": "Research", "refuel": "Fuel", "repair": "Repairs",
}

func reasonName(reason string) string {
	if n, ok := reasonNames[reason]; ok {
		return n
	}
	return reason
}

func table(out io.Writer, rows func(p func(cells ...string))) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	rows(func(cells ...string) { fmt.Fprintln(tw, strings.Join(cells, "\t")) })
	_ = tw.Flush()
}

func percent(v float64) string { return strconv.FormatFloat(v*100, 'f', 0, 64) + "%" }

func commas(n int64) string {
	s := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
		sign, s = "-", s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}
