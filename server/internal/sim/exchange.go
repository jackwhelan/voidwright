package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// The exchange is the NPC side of every market: it buys below what players would pay and
// sells above it. How much it pays each player is capped by an allowance that refills over
// time, which limits how fast new credits enter the game. See balance.go for its size.

// saleValueLocked prices a sale one unit at a time as the price falls, stopping when the
// allowance runs out. It returns the units bought, their price and the resulting multiplier.
func (w *World) saleValueLocked(sysID string, rid catalog.ResourceID, units int, allowance float64) (int, int64, float64) {
	m := catalog.Rules.Market
	mult := w.marketLocked(sysID)[rid]
	base := float64(catalog.Resources[rid].BasePrice) * m.ExchangeBuys[rid]
	total, sold := 0.0, 0
	for sold < units && total+base*mult <= allowance {
		total += base * mult
		mult = catalog.ClampMarketMultiplier(mult - m.ImpactPerUnit)
		sold++
	}
	return sold, int64(math.Floor(total)), mult
}

func (w *World) purchaseCostLocked(sysID string, rid catalog.ResourceID, units int) (int64, float64) {
	m := catalog.Rules.Market
	mult := w.marketLocked(sysID)[rid]
	base := float64(catalog.Resources[rid].BasePrice) * m.ExchangeSells
	total := 0.0
	for range units {
		total += base * mult
		mult = catalog.ClampMarketMultiplier(mult + m.ImpactPerUnit)
	}
	return int64(math.Ceil(total)), mult
}

// sellToExchangeLocked sells one resource, or everything but relics, research data and the goods of haul jobs when resID
// is empty, from the hold or from the player's warehouse here. It sells at most that many units of each.
func (w *World) sellToExchangeLocked(ps *PlayerSession, resID catalog.ResourceID, fromWarehouse bool, units int) *CmdError {
	if !w.hasDockedMarket(ps, w.ensureSystem(ps.CurrentSystemID)) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to sell cargo."}
	}
	goods := ps.Player.Cargo
	if fromWarehouse {
		goods = ps.Warehouses[ps.CurrentSystemID]
	}
	if catalog.Resources[resID].Made() {
		return &CmdError{Code: "INVALID_INPUT", Message: "The exchange does not buy things you make." + w.onServer(" Sell them to other pilots.")}
	}
	keys := catalog.TradedOrder
	if resID != "" {
		keys = []catalog.ResourceID{resID}
	}
	var notTheirs map[catalog.ResourceID]int
	if resID == "" && !fromWarehouse {
		notTheirs = w.haulGoodsLocked(ps)
	}
	var total int64
	left := 0
	entries := make([]store.LedgerEntry, 0)
	for _, rid := range keys {
		have := min(goods[rid]-notTheirs[rid], units)
		if have <= 0 || (resID == "" && catalog.Resources[rid].Keep) {
			continue
		}
		sold, paid, mult := w.saleValueLocked(ps.CurrentSystemID, rid, have, ps.ExchangeAllowance)
		left += have - sold
		if sold == 0 {
			continue
		}
		if fromWarehouse {
			ps.takeFromWarehouse(ps.CurrentSystemID, rid, sold)
		} else {
			removeCargo(ps, rid, sold)
		}
		w.marketLocked(ps.CurrentSystemID)[rid] = mult
		ps.ExchangeAllowance = math.Max(0, ps.ExchangeAllowance-float64(paid))
		total += paid
		ps.soldGoods(rid)
		entries = append(entries, moveEntries("player:"+ps.ID, "npc:exchange", string(rid), int64(sold))...)
	}
	if total > 0 {
		ps.Player.Credits += total
		ps.StatsTracker.TotalCreditsEarned += total
		w.recordLedger(context.Background(), "market_sell", append(entries, moveEntries("npc:exchange", "player:"+ps.ID, "credits", total)...))
		w.pushEvent(ps, "success", fmt.Sprintf("Sold cargo for +%d cr.", total))
	}
	if total == 0 && left == 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is nothing to sell. Relics, research data and the goods of a haul job must be sold on their own."}
	}
	if left > 0 {
		if total == 0 {
			return &CmdError{Code: "EXCHANGE_LIMIT", Message: "The exchange has bought all it can from you for now. Sell to other players, or come back later."}
		}
		w.pushEvent(ps, "warn", fmt.Sprintf("The exchange reached its limit for you: %d units unsold.", left))
	}
	return nil
}

// soldGoods counts a sale towards the pilot's goals, whoever paid for it.
func (ps *PlayerSession) soldGoods(rid catalog.ResourceID) {
	ps.MilestonesFlags["m1"] = true
	if catalog.Resources[rid].Tier >= 2 {
		ps.MilestonesFlags["m5"] = true
	}
}

func (w *World) buyFromExchangeLocked(ps *PlayerSession, resID catalog.ResourceID, units int) *CmdError {
	if !w.hasDockedMarket(ps, w.ensureSystem(ps.CurrentSystemID)) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to buy cargo."}
	}
	if res, ok := catalog.Resources[resID]; !ok || !res.Buyable {
		return &CmdError{Code: "INVALID_INPUT", Message: "The exchange does not sell this. Mine it, or buy it from another player."}
	}
	if units > w.cargoFitLocked(ps, resID) {
		return &CmdError{Code: "CARGO_FULL", Message: "Insufficient cargo capacity."}
	}
	cost, mult := w.purchaseCostLocked(ps.CurrentSystemID, resID, units)
	if ps.Player.Credits < cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
	}
	ps.Player.Credits -= cost
	ps.Player.Cargo[resID] += units
	w.marketLocked(ps.CurrentSystemID)[resID] = mult
	w.recordLedger(context.Background(), "market_buy", append(
		moveEntries("player:"+ps.ID, "npc:exchange", "credits", cost),
		moveEntries("npc:exchange", "player:"+ps.ID, string(resID), int64(units))...))
	return nil
}

func takeGoods(goods map[catalog.ResourceID]int, rid catalog.ResourceID, qty int) {
	goods[rid] -= qty
	if goods[rid] <= 0 {
		delete(goods, rid)
	}
}

// Warehouses hold a player's goods in one system. They belong to the player's own save, so
// goods and credits that move between the two are always stored together.

func (ps *PlayerSession) addToWarehouse(sysID string, rid catalog.ResourceID, qty int) {
	if qty <= 0 {
		return
	}
	if ps.Warehouses[sysID] == nil {
		ps.Warehouses[sysID] = map[catalog.ResourceID]int{}
	}
	ps.Warehouses[sysID][rid] += qty
	ps.Dirty = true
}

func (ps *PlayerSession) takeFromWarehouse(sysID string, rid catalog.ResourceID, qty int) {
	takeGoods(ps.Warehouses[sysID], rid, qty)
	if len(ps.Warehouses[sysID]) == 0 {
		delete(ps.Warehouses, sysID)
	}
	ps.Dirty = true
}

// fillWarehouse stores what fits and returns how much that was. Only deposits are limited:
// goods bought or returned from an order are always kept.
func (ps *PlayerSession) fillWarehouse(sysID string, rid catalog.ResourceID, qty int) int {
	free := ps.warehouseSize(sysID) - modular.ComputeStorageVolume(ps.Warehouses[sysID])
	fit := max(0, min(qty, int(math.Floor((free+1e-9)/catalog.Resources[rid].VolumePerUnit))))
	ps.addToWarehouse(sysID, rid, fit)
	return fit
}

func (w *World) moveWarehouseGoodsLocked(ps *PlayerSession, raw json.RawMessage, deposit bool) *CmdError {
	var c struct {
		ResourceID catalog.ResourceID `json:"resourceId"`
		Units      *float64           `json:"units"` // everything that fits if absent
	}
	if json.Unmarshal(raw, &c) != nil || (c.Units != nil && !isWholeInRange(*c.Units, 1, maxOrderQuantity)) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Units must be a whole number from 1 to 100,000."}
	}
	if _, ok := catalog.Resources[c.ResourceID]; !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown resource."}
	}
	sysID := ps.CurrentSystemID
	have := ps.Warehouses[sysID][c.ResourceID]
	if deposit {
		if !w.hasDockedMarket(ps, w.ensureSystem(sysID)) {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to use its warehouse."}
		}
		have = ps.Player.Cargo[c.ResourceID]
	} else if !w.canCollectLocked(ps, sysID) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to use its warehouse."}
	}
	want := have
	if c.Units != nil {
		want = min(want, int(*c.Units))
	}
	if want <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is none to move."}
	}
	if deposit {
		n := ps.fillWarehouse(sysID, c.ResourceID, want)
		if n == 0 {
			return &CmdError{Code: "STORAGE_FULL", Message: "Your warehouse here is full."}
		}
		takeGoods(ps.Player.Cargo, c.ResourceID, n)
		return nil
	}
	if w.withdrawLocked(ps, c.ResourceID, want) == 0 {
		return &CmdError{Code: "CARGO_FULL", Message: "Insufficient cargo capacity."}
	}
	return nil
}

// withdrawLocked moves as much as fits from the warehouse here into the hold.
func (w *World) withdrawLocked(ps *PlayerSession, rid catalog.ResourceID, want int) int {
	n := min(want, w.cargoFitLocked(ps, rid))
	if n > 0 {
		ps.takeFromWarehouse(ps.CurrentSystemID, rid, n)
		ps.Player.Cargo[rid] += n
	}
	return n
}

// canCollectLocked needs the player docked at a market in the system, or merely present when it
// no longer has a market they can use, so closing a station can't strand their goods.
func (w *World) canCollectLocked(ps *PlayerSession, sysID string) bool {
	if ps.CurrentSystemID != sysID || ps.Player.JumpTransit != nil {
		return false
	}
	return w.hasDockedMarket(ps, w.ensureSystem(sysID)) || !w.hasSystemMarket(ps, sysID)
}

// collectStrandedGoodsLocked hands over goods where there is no market to dock at, on arrival or when a
// colony there is let go.
func (w *World) collectStrandedGoodsLocked(ps *PlayerSession) {
	if w.hasSystemMarket(ps, ps.CurrentSystemID) {
		return
	}
	var got []string
	left := 0
	for _, rid := range catalog.ResourceOrder {
		if n := w.withdrawLocked(ps, rid, ps.Warehouses[ps.CurrentSystemID][rid]); n > 0 {
			got = append(got, fmt.Sprintf("%d %s", n, catalog.Resources[rid].Name))
		}
		left += ps.Warehouses[ps.CurrentSystemID][rid]
	}
	if len(got) > 0 {
		w.pushEvent(ps, "success", "You took aboard what you had stored here: "+strings.Join(got, ", ")+".")
	}
	if left > 0 {
		w.pushEvent(ps, "info", fmt.Sprintf("You have %d units more stored here. Without a market here, you get them each time you arrive with room in your hold.", left))
	}
}

// Reserves are the deep deposits AI miners work. They are separate from the asteroids
// players mine by hand, so AI fleets cannot strip a belt bare, and refill slowly.

func (w *World) reserveLocked(sysID string, rid catalog.ResourceID) *catalog.OreReserve {
	if w.reserves[sysID] == nil {
		found := map[catalog.ResourceID]*catalog.OreReserve{}
		for _, a := range universe.HydrateStarSystem(w.stars[sysID], nil).Asteroids {
			if found[a.ResourceID] == nil {
				found[a.ResourceID] = &catalog.OreReserve{}
			}
			found[a.ResourceID].Max += float64(a.MaxAmount) * catalog.Rules.Fleet.ReservePerBeltUnit
		}
		for _, r := range found {
			r.Left = r.Max
		}
		w.reserves[sysID] = found
	}
	return w.reserves[sysID][rid]
}

func (w *World) refillReservesLocked(dt float64) {
	for _, sys := range w.reserves {
		for _, r := range sys {
			r.Left = math.Min(r.Max, r.Left+r.Max*catalog.Rules.Fleet.ReserveRefillPerHour*dt/3600)
		}
	}
}

// fleetReservesLocked is what the player's miners have left to dig, for the client.
func (w *World) fleetReservesLocked(ps *PlayerSession) map[string]map[catalog.ResourceID]catalog.OreReserve {
	out := map[string]map[catalog.ResourceID]catalog.OreReserve{}
	for i := range ps.FleetShips {
		s := &ps.FleetShips[i]
		if s.Role != catalog.RoleMiner || w.stars[s.TargetSystemID].ID == "" {
			continue
		}
		if r := w.reserveLocked(s.TargetSystemID, s.ResourceID); r != nil {
			if out[s.TargetSystemID] == nil {
				out[s.TargetSystemID] = map[catalog.ResourceID]catalog.OreReserve{}
			}
			out[s.TargetSystemID][s.ResourceID] = *r
		}
	}
	return out
}

func fleetLimit(ps *PlayerSession) int {
	return catalog.Rules.Fleet.BaseLimit + ps.bonus("fleetSlots")
}

// payFleetUpkeepLocked charges for the fleet at intervals and reports whether it may work.
// A fleet that cannot be paid for stops until it can, without building up debt.
func (w *World) payFleetUpkeepLocked(ps *PlayerSession, dt float64) bool {
	f := catalog.Rules.Fleet
	if len(ps.FleetShips) == 0 {
		ps.UpkeepAccum, ps.FleetUnpaid = 0, false
		return false
	}
	ps.UpkeepAccum += dt
	if ps.UpkeepAccum < f.UpkeepIntervalSec {
		return !ps.FleetUnpaid
	}
	fee := int64(math.Round(float64(len(ps.FleetShips)) * f.UpkeepPerShipHour * f.UpkeepIntervalSec / 3600))
	if ps.Player.Credits < fee {
		if !ps.FleetUnpaid {
			w.pushEvent(ps, "warn", fmt.Sprintf("Your AI fleet has stopped: %d cr of upkeep is due.", fee))
		}
		ps.UpkeepAccum, ps.FleetUnpaid = f.UpkeepIntervalSec, true
		return false
	}
	ps.UpkeepAccum -= f.UpkeepIntervalSec
	if ps.FleetUnpaid {
		ps.UpkeepAccum, ps.FleetUnpaid = 0, false
	}
	ps.Player.Credits -= fee
	ps.Dirty = true
	w.recordLedger(context.Background(), "fleet_upkeep", moveEntries("player:"+ps.ID, "npc:upkeep", "credits", fee))
	return true
}
