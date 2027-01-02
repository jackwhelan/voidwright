package sim

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Governors build on their colonies by a plan, out of a daily budget that their owner allows. Nothing is
// spent without one. They need nobody there, and take goods from where deliveries do.

// careEscrow holds the credits that owners put aside for maintenance parts.
const careEscrow = "escrow:care"

// setPlanLocked chooses what a governor builds, and for how much a day.
func (w *World) setPlanLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		Plan      string `json:"plan"` // empty for none
		Budget    int64  `json:"budget"`
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	if json.Unmarshal(raw, &c) != nil || !slices.Contains(catalog.Colonies.Building.Budgets, c.Budget) {
		return bad
	}
	op := ps.outpost(c.OutpostID)
	_, known := catalog.Plans[c.Plan]
	if op == nil || op.Hex == nil || !known && c.Plan != "" {
		return bad
	}
	if c.Plan == "" {
		op.Plan = nil
		return nil
	}
	if op.Governor == nil {
		return &CmdError{Code: "FORBIDDEN", Message: "Choose a governor first. They do the building."}
	}
	next := catalog.BuildPlan{ID: c.Plan, Budget: c.Budget}
	if old := op.Plan; old != nil {
		next.Saved = old.Saved
		// A higher budget counts at once, for what it adds to today.
		next.Saved = math.Min(next.Saved+float64(max(0, c.Budget-old.Budget)), math.Max(next.Saved, float64(c.Budget)))
		if c.Budget < old.Budget {
			next.Saved = math.Min(next.Saved, float64(c.Budget))
		}
	} else {
		next.Saved = float64(c.Budget)
	}
	op.Plan, op.PlanWaitSec = &next, 0
	return nil
}

// stepPlansLocked lets budgets fill, and governors build.
func (w *World) stepPlansLocked(ps *PlayerSession, dt float64) {
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.Plan == nil || op.Governor == nil || op.Hex == nil {
			continue
		}
		plan := *op.Plan // the one before stays as it was, as it may be on its way to a client
		day := float64(plan.Budget)
		// What a dear building costs is saved up for, but no more than that.
		if most := math.Max(day, float64(plan.Cost)); plan.Saved < most {
			plan.Saved = math.Min(most, plan.Saved+day*dt/daySec)
		}
		op.Plan = &plan
		if op.PlanWaitSec -= dt; op.PlanWaitSec > 0 {
			continue
		}
		op.PlanWaitSec = catalog.Colonies.Building.RetrySec
		if plan.Budget > 0 && plan.State == catalog.PlanSaving && plan.Saved < float64(plan.Cost) {
			continue // nothing has changed
		}
		if w.buildOnLocked(ps, op, &plan) {
			op.PlanWaitSec = math.Min(op.PlanWaitSec, 60)
		}
	}
}

// buildOnLocked takes one step of a plan, or notes why not.
func (w *World) buildOnLocked(ps *PlayerSession, op *catalog.OutpostState, plan *catalog.BuildPlan) bool {
	plan.State, plan.Kind, plan.Level, plan.Cost, plan.Lacks = "", "", 0, 0, nil
	if planet.Care(op).Stuck {
		plan.State = catalog.PlanWorn
		return false
	}
	ground := w.surfaceLocked(w.planetLocked(op.PlanetID))
	step, waits, lacks := planet.NextStep(op, ground, w.hazardLocked(op.SystemID), w.othersOnLocked(op), catalog.Plans[plan.ID])
	if step == nil {
		switch {
		case waits:
			plan.State = catalog.PlanWaiting
		case lacks != "":
			plan.State, plan.Kind = catalog.PlanNoRoom, lacks
		default:
			plan.State = catalog.PlanDone
		}
		return false
	}
	def, costMult := catalog.BuildingsByID[step.Kind], ps.effect("buildCost")
	credits, goods := catalog.BuildingCost(def, step.Level, op.BuildPercent, costMult)
	credits += int64(len(step.Roads)) * catalog.RoadCost(op.BuildPercent, costMult)
	sent := w.findGoodsLocked(ps, op, goods)
	plan.Kind, plan.Level, plan.Cost, plan.Lacks = step.Kind, step.Level, credits+sent.cost, sent.lacks
	switch {
	case len(sent.lacks) > 0:
		plan.State = catalog.PlanGoods
		return false
	case float64(plan.Cost) > plan.Saved:
		plan.State = catalog.PlanSaving
		return false
	case ps.Player.Credits < plan.Cost+max(catalog.Colonies.Building.Leaves, deliveryPlan(op).Keep):
		plan.State = catalog.PlanCredits
		return false
	}
	entries := sent.take()
	ps.Player.Credits -= plan.Cost
	plan.Saved -= float64(plan.Cost)
	w.recordLedger(context.Background(), "colony_building", append(moveEntries("player:"+ps.ID, "npc:treasury", "credits", plan.Cost), entries...))
	op.Roads = append(slices.Clone(op.Roads), step.Roads...)
	op.Buildings = slices.Clone(op.Buildings)
	said := def.Name + " built"
	if b := planet.BuildingAt(op, step.Hex); b != nil {
		b.Level = step.Level
		said = fmt.Sprintf("%s raised to level %d", def.Name, step.Level)
	} else {
		op.Buildings = append(op.Buildings, catalog.Building{Hex: step.Hex, Kind: step.Kind, Level: step.Level})
	}
	planet.Rebuild(op, ground)
	ps.Dirty = true
	w.pushEvent(ps, "info", fmt.Sprintf("%s on %s: %s, for %d cr.", op.Governor.Name, op.PlanetName, said, plan.Cost))
	w.sendGroundLocked(op.PlanetID)
	plan.Kind, plan.Level, plan.Cost = "", 0, 0
	return true
}

// sentGoods are the goods for a building: what they cost to send or buy, and what can't be had.
type sentGoods struct {
	cost  int64
	lacks map[catalog.ResourceID]int
	take  func() []store.LedgerEntry // takes them from where they are
}

// findGoodsLocked looks for goods in a colony and the warehouse of its system, then where its deliveries come from.
func (w *World) findGoodsLocked(ps *PlayerSession, op *catalog.OutpostState, goods map[catalog.ResourceID]int) sentGoods {
	type source struct {
		rid    catalog.ResourceID
		units  int
		sysID  string // a warehouse
		bought bool
	}
	var from []source
	out := sentGoods{}
	plan, here, cost := deliveryPlan(op), w.stars[op.SystemID], 0.0
	joined := w.joinedLocked(ps, op.SystemID)
	for _, rid := range slices.Sorted(maps.Keys(goods)) {
		left, value := goods[rid], float64(catalog.Resources[rid].BasePrice)
		add := func(s source, have int, each float64) {
			if s.units = min(left, have); s.units > 0 {
				s.rid = rid
				from = append(from, s)
				left -= s.units
				cost += float64(s.units) * each
			}
		}
		add(source{}, op.Storage[rid], 0)
		add(source{sysID: op.SystemID}, ps.Warehouses[op.SystemID][rid], 0)
		if plan.Own && joined && left > 0 {
			var others []string
			for sysID, store := range ps.Warehouses {
				if sysID != op.SystemID && store[rid] > 0 && w.joinedLocked(ps, sysID) {
					others = append(others, sysID)
				}
			}
			slices.SortFunc(others, func(a, b string) int {
				return cmp.Or(cmp.Compare(starDist(w.stars[a], here), starDist(w.stars[b], here)), cmp.Compare(a, b))
			})
			for _, sysID := range others {
				add(source{sysID: sysID}, ps.Warehouses[sysID][rid], value*freightShare(starDist(w.stars[sysID], here)))
			}
		}
		if plan.Buy && joined {
			add(source{bought: true}, left, value*(catalog.Town.Delivery.BuysAt+freightShare(starDist(w.stars[catalog.CoreHomeSystemID], here))))
		}
		if left > 0 {
			if out.lacks == nil {
				out.lacks = map[catalog.ResourceID]int{}
			}
			out.lacks[rid] = left
		}
	}
	out.cost = int64(math.Ceil(cost))
	out.take = func() (entries []store.LedgerEntry) {
		for _, s := range from {
			switch {
			case s.bought:
				entries = append(entries, moveEntries("npc:exchange", "npc:treasury", string(s.rid), int64(s.units))...)
			case s.sysID != "":
				ps.takeFromWarehouse(s.sysID, s.rid, s.units)
				entries = append(entries, moveEntries("player:"+ps.ID, "npc:treasury", string(s.rid), int64(s.units))...)
			default: // what a colony stores is not in its owner's account until they collect it
				if op.Storage[s.rid] -= s.units; op.Storage[s.rid] <= 0 {
					delete(op.Storage, s.rid)
				}
			}
		}
		return entries
	}
	return out
}

// setCareFundLocked puts credits aside for maintenance parts, or takes them back.
func (w *World) setCareFundLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		Credits int64 `json:"credits"` // that the fund holds afterwards
	}
	rules := catalog.Colonies.Systems
	if json.Unmarshal(raw, &c) != nil || c.Credits < 0 || c.Credits > max(rules.FundMost, ps.CareFund) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	}
	more := c.Credits - ps.CareFund
	switch {
	case more > 0 && !hasResearch(ps, rules.Research):
		return &CmdError{Code: "FORBIDDEN", Message: "Research " + catalog.ResearchTree[rules.Research].Name + " first."}
	case more > ps.Player.Credits:
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("You need %d cr.", more)}
	case more == 0:
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing would change."}
	}
	ps.CareFund, ps.Player.Credits = c.Credits, ps.Player.Credits-more
	if more > 0 {
		w.recordLedger(context.Background(), "care_fund", moveEntries("player:"+ps.ID, careEscrow, "credits", more))
	} else {
		w.recordLedger(context.Background(), "care_fund", moveEntries(careEscrow, "player:"+ps.ID, "credits", -more))
	}
	return nil
}

// fundPrice is what a maintenance part costs the fund in a colony.
func (w *World) fundPrice(op *catalog.OutpostState) float64 {
	far := starDist(w.stars[catalog.CoreHomeSystemID], w.stars[op.SystemID])
	return float64(catalog.Resources[catalog.Town.Care.Part].BasePrice) * (catalog.Town.Delivery.BuysAt + freightShare(far))
}

// buyFromFundLocked lets a governor buy parts while the owner is away, once half of what should be there is gone.
func (w *World) buyFromFundLocked(ps *PlayerSession, op *catalog.OutpostState, most, low int) {
	part := catalog.Town.Care.Part
	if ps.Online || ps.CareFund <= 0 || op.Governor == nil || !hasResearch(ps, catalog.Colonies.Systems.Research) {
		return
	}
	want := most - op.Storage[part] - ps.Warehouses[op.SystemID][part]
	if want*2 <= most && most-want >= low || !w.joinedLocked(ps, op.SystemID) {
		return
	}
	each := w.fundPrice(op)
	units := min(want, int(float64(ps.CareFund)/each))
	if units <= 0 {
		return
	}
	cost := min(ps.CareFund, int64(math.Ceil(float64(units)*each)))
	ps.CareFund -= cost
	ps.Dirty = true
	op.Storage[part] += units
	w.recordLedger(context.Background(), "colony_delivery", append(
		moveEntries(careEscrow, "npc:treasury", "credits", cost), moveEntries("npc:exchange", "world:salvage", string(part), int64(units))...))
	w.pushEvent(ps, "info", fmt.Sprintf("%s got %d %s for %d cr of your reserve fund.", op.PlanetName, units, catalog.Resources[part].Name, cost))
}
