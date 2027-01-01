package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// NPC colonies buy the supplies their people need, and near the Core also sell them. What they pay is
// limited for each pilot, by the day and by the same allowance as the exchange, so they never let more
// new credits into the game than the exchange could.

type npcTrade struct {
	Day  int64   `json:"day"`
	Paid float64 `json:"paid"`
}

// paidTodayLocked is what NPC colonies have paid a pilot since midnight, UTC.
func (w *World) paidTodayLocked(ps *PlayerSession) float64 {
	if ps.NPCTrade.Day != w.now().UnixMilli()/dayMs {
		return 0
	}
	return ps.NPCTrade.Paid
}

func (w *World) npcTradeLeftLocked(ps *PlayerSession) float64 {
	return math.Max(0, math.Min(catalog.NPCs.Trade.CreditsPerDay-w.paidTodayLocked(ps), ps.ExchangeAllowance))
}

// colonyPays prices supplies one by one, as the price falls with what was paid today, and stops at
// left. priceColonySale in src/sim-core/buildings.ts does the same.
func colonyPays(rid catalog.ResourceID, units int, paid, left float64) (sold int, total int64) {
	t, sum := catalog.NPCs.Trade, 0.0
	for ; sold < units; sold++ {
		price := float64(catalog.Resources[rid].BasePrice) * (t.PaysMost - (t.PaysMost-t.PaysLeast)*(paid+sum)/t.CreditsPerDay)
		if sum+price > left {
			break
		}
		sum += price
	}
	return sold, int64(math.Floor(sum))
}

// colonyTradeLocked sells supplies from the hold to an NPC colony in the pilot's system, or buys some.
func (w *World) colonyTradeLocked(ps *PlayerSession, selling bool, raw json.RawMessage) *CmdError {
	var c struct {
		PlanetID   string             `json:"planetId"`
		Hex        *int               `json:"hex"` // of the colony. The first there without it.
		ResourceID catalog.ResourceID `json:"resourceId"`
		Units      int                `json:"units"`
	}
	if json.Unmarshal(raw, &c) != nil || c.Units < 0 || c.Units > maxOrderQuantity {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid trade."}
	}
	var town *catalog.OutpostState
	w.holdingsOnLocked(c.PlanetID, func(owner *PlayerSession, op *catalog.OutpostState) {
		if town == nil && isNPC(owner.ID) && op.SystemID == ps.CurrentSystemID && (c.Hex == nil || *op.Hex == *c.Hex) {
			town = op
		}
	})
	res := catalog.Resources[c.ResourceID]
	if town != nil && selling {
		if left := w.worksLocked(town).left[c.ResourceID]; left > 0 {
			return w.sellToWorksLocked(ps, town, c.ResourceID, c.Units, left)
		}
	}
	if town == nil || res.Group != "supply" {
		return &CmdError{Code: "INVALID_INPUT", Message: "No colony here trades in that."}
	}
	name, account := w.npcColonyNameLocked(town), "player:"+ps.ID
	if !selling {
		basic := c.ResourceID == catalog.Town.Care.Part || slices.ContainsFunc(catalog.Town.Needs, func(n catalog.NeedDef) bool { return n.ID == c.ResourceID })
		if !basic || !w.sellsSupplies(town.SystemID) {
			return &CmdError{Code: "FORBIDDEN", Message: name + " has nothing to spare."}
		}
		if c.Units == 0 || c.Units > w.cargoFitLocked(ps, c.ResourceID) {
			return &CmdError{Code: "CARGO_FULL", Message: "Insufficient cargo capacity."}
		}
		cost := int64(math.Ceil(float64(res.BasePrice)*catalog.NPCs.Trade.SellsAt)) * int64(c.Units)
		if ps.Player.Credits < cost {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr.", cost)}
		}
		ps.Player.Credits -= cost
		ps.Player.Cargo[c.ResourceID] += c.Units
		if ps.boughtFrom == nil {
			ps.boughtFrom = map[string]int{}
		}
		ps.boughtFrom[town.ID+":"+string(c.ResourceID)] += c.Units
		w.recordLedger(context.Background(), "npc_colony", append(
			moveEntries(account, "npc:exchange", "credits", cost), moveEntries("npc:exchange", account, string(c.ResourceID), int64(c.Units))...))
		w.pushEvent(ps, "success", fmt.Sprintf("Bought %d %s from %s for %d cr.", c.Units, res.Name, name, cost))
		return nil
	}
	wanted := false
	for _, n := range planet.Needs(town) {
		wanted = wanted || n.ID == c.ResourceID
	}
	if !wanted {
		return &CmdError{Code: "FORBIDDEN", Message: name + " has no use for " + res.Name + " yet."}
	}
	have := ps.Player.Cargo[c.ResourceID]
	if have <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There is none in your hold."}
	}
	if c.Units > 0 {
		have = min(have, c.Units)
	}
	paid := w.paidTodayLocked(ps)
	sold, total := colonyPays(c.ResourceID, have, paid, w.npcTradeLeftLocked(ps))
	if sold == 0 {
		return &CmdError{Code: "EXCHANGE_LIMIT", Message: "Colonies have bought all they can from you for now. Come back tomorrow" + w.onServer(", or sell to other pilots.", ".")}
	}
	removeCargo(ps, c.ResourceID, sold)
	w.stockTownLocked(ps, town, c.ResourceID, sold)
	w.payForColonyLocked(ps, name, c.ResourceID, sold, total)
	return nil
}

// payForColonyLocked pays a pilot for goods that a colony has taken from their hold.
func (w *World) payForColonyLocked(ps *PlayerSession, name string, rid catalog.ResourceID, sold int, total int64) {
	account := "player:" + ps.ID
	ps.NPCTrade = npcTrade{Day: w.now().UnixMilli() / dayMs, Paid: w.paidTodayLocked(ps) + float64(total)}
	ps.ExchangeAllowance = math.Max(0, ps.ExchangeAllowance-float64(total))
	ps.Player.Credits += total
	ps.StatsTracker.TotalCreditsEarned += total
	ps.soldGoods(rid)
	w.recordLedger(context.Background(), "npc_colony", append(
		moveEntries(account, "npc:exchange", string(rid), int64(sold)), moveEntries("npc:exchange", account, "credits", total)...))
	w.pushEvent(ps, "success", fmt.Sprintf("%s bought %d %s for %d cr.", name, sold, catalog.Resources[rid].Name, total))
}

// sellsSupplies is true in the Core and Frontier, where new pilots start their first colonies.
func (w *World) sellsSupplies(sysID string) bool {
	return w.stars[sysID].Security == catalog.SecurityCore || universe.RingOf(w.stars[sysID]) == catalog.RingFrontier
}
