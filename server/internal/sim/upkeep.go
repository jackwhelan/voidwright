package sim

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// There is no limit to what a pilot can hold. Instead each colony past the first two costs
// administration by the hour, which rises with their number and with distance, and each outpost
// past the first two costs a fee.

// distanceFactor makes founding and administration dearer far from Cradle.
func distanceFactor(star catalog.StarSystemDef) float64 {
	return 1 + star.DistanceLY/catalog.Rules.Colony.DistanceLY
}

// administration is what the colony with this place in line costs an hour near Cradle, counted from 0.
func administration(place int) float64 {
	c := catalog.Rules.Colony
	return math.Min(c.AdminMaxPerHour, c.AdminPerHourStep*math.Max(0, float64(place-c.FreeCount+1)))
}

func countColonies(ps *PlayerSession) (n int) {
	for i := range ps.Outposts {
		if ps.Outposts[i].Tier == catalog.OutpostTierColony {
			n++
		}
	}
	return n
}

// colonyPlace is a colony's place in line, counted from 0, by when it was founded. An outpost has the
// place it would get. Colonies from before that was noted come first.
func colonyPlace(ps *PlayerSession, at int) (place int) {
	me := &ps.Outposts[at]
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.Tier == catalog.OutpostTierColony && (me.Tier != catalog.OutpostTierColony ||
			op.Founded < me.Founded || op.Founded == me.Founded && i < at) {
			place++
		}
	}
	return place
}

// nextFounding is the number the next colony gets.
func nextFounding(ps *PlayerSession) int {
	last := 0
	for i := range ps.Outposts {
		last = max(last, ps.Outposts[i].Founded)
	}
	return last + 1
}

func (w *World) foundingCostLocked(ps *PlayerSession, op *catalog.OutpostState) int64 {
	return catalog.SettlementCost(op.BuildPercent, ps.effect("buildCost"), countColonies(ps), w.stars[op.SystemID].DistanceLY)
}

func (w *World) holdingCostsLocked(ps *PlayerSession) catalog.HoldingCosts {
	out := catalog.HoldingCosts{Lost: w.lostByLocked(ps), Unpaid: ps.HoldingsUnpaid, NoRoom: w.roomForColonyLocked(ps, ps.CurrentSystemID), Fund: ps.CareFund}
	share := float64(w.balance.Percent) / 100 * ps.effect("administration")
	colonies, outposts := 0, 0
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.Tier == catalog.OutpostTierColony {
			out.Administration += administration(colonyPlace(ps, i)) * share * distanceFactor(w.stars[op.SystemID])
			colonies++
		} else {
			outposts++
		}
	}
	out.NextColony = administration(colonies) * share
	out.Outposts = float64(max(0, outposts-catalog.Rules.Outpost.FreeCount)) * catalog.Rules.Outpost.UpkeepPerHour
	return out
}

// payHoldingsLocked charges for colonies and outposts at intervals and reports whether all of them
// may work. If a pilot cannot pay, those that cost something stop until they can, without debt.
func (w *World) payHoldingsLocked(ps *PlayerSession, dt float64) bool {
	const interval = 600
	costs := w.holdingCostsLocked(ps)
	perHour := costs.Administration + costs.Outposts
	if perHour == 0 {
		ps.HoldingsAccum, ps.HoldingsUnpaid = 0, false
		return true
	}
	if ps.HoldingsAccum += dt; ps.HoldingsAccum < interval {
		return !ps.HoldingsUnpaid
	}
	fee := int64(math.Round(perHour * interval / 3600))
	if ps.Player.Credits < fee {
		// Small earnings can pay for ten minutes at a time, so say it once an hour at most.
		if now := w.now(); !ps.HoldingsUnpaid && now.Sub(ps.holdingsWarned) >= time.Hour {
			ps.holdingsWarned = now
			w.pushEvent(ps, "warn", fmt.Sprintf("You cannot pay %d cr for your colonies and outposts. Those beyond your first two of each have stopped.", fee))
		}
		ps.HoldingsAccum, ps.HoldingsUnpaid = interval, true
		return false
	}
	ps.HoldingsAccum -= interval
	if ps.HoldingsUnpaid {
		ps.HoldingsAccum, ps.HoldingsUnpaid = 0, false
	}
	ps.Player.Credits -= fee
	ps.Dirty = true
	admin := int64(math.Round(float64(fee) * costs.Administration / perHour))
	if admin > 0 {
		w.recordLedger(context.Background(), "administration", moveEntries("player:"+ps.ID, "npc:upkeep", "credits", admin))
	}
	if fee > admin {
		w.recordLedger(context.Background(), "outpost_upkeep", moveEntries("player:"+ps.ID, "npc:upkeep", "credits", fee-admin))
	}
	return true
}

// keptForNewLocked says if the rest of a planet near Cradle is kept for pilots without a colony. Half of
// the land there is theirs, so once colonies have taken the other half, nobody else can settle.
func (w *World) keptForNewLocked(ps *PlayerSession, planetID string) bool {
	d := w.planetLocked(planetID)
	if w.solo || d == nil || !innerSystem(d.star) || countColonies(ps) == 0 {
		return false
	}
	var hubs []int
	w.holdingsOnLocked(planetID, func(_ *PlayerSession, op *catalog.OutpostState) {
		if op.Hex != nil {
			hubs = append(hubs, *op.Hex)
		}
	})
	slices.Sort(hubs)
	if !slices.Equal(hubs, d.hubs) { // the land is counted again only when a colony comes or goes
		d.hubs, d.taken = hubs, planet.TakenShare(w.surfaceLocked(d), hubs)
	}
	return d.taken >= catalog.Rules.Colony.InnerKept
}

func innerSystem(s catalog.StarSystemDef) bool {
	return s.Security == catalog.SecurityCore || s.Security == catalog.SecurityFrontier
}

// roomForColonyLocked says why a pilot cannot found another colony in a system, or "". The land near
// Cradle is where everyone starts, so nobody may take much of it.
func (w *World) roomForColonyLocked(ps *PlayerSession, sysID string) string {
	c := catalog.Rules.Colony
	if countColonies(ps) >= c.MaxCount {
		return fmt.Sprintf("You already run %d colonies.", c.MaxCount)
	}
	here := w.stars[sysID]
	near, taken := 0, 0
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.Tier == catalog.OutpostTierColony {
			s := w.stars[op.SystemID]
			if s.DistanceLY <= c.NearLY {
				near++
			}
			if innerSystem(s) {
				taken++
			}
		}
	}
	if innerSystem(here) && taken >= c.MaxInner {
		return fmt.Sprintf("You can have %d colony in the Core and Frontier, so that new pilots find room. Go further out for the next.", c.MaxInner)
	}
	if here.DistanceLY <= c.NearLY && near >= c.MaxNear {
		return fmt.Sprintf("You can have %d colonies within %.0f LY of Cradle, so that new pilots find room. Go further out for the next.", c.MaxNear, c.NearLY)
	}
	return ""
}
