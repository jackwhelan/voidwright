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
)

// Colonies that are joined to Cradle by relays get supplies by themselves, for freight: from their
// owner's warehouses elsewhere and, if the owner wants, bought at the price NPC colonies ask.

// deliveryRetrySec is how long a colony that could not get what it needs waits before it looks again.
const deliveryRetrySec = 60

func deliveryPlan(op *catalog.OutpostState) catalog.DeliveryPlan {
	if op.Delivery != nil {
		return *op.Delivery
	}
	return catalog.DeliveryPlan{Own: true, Keep: catalog.Town.Delivery.Keeps[0]}
}

func setDeliveryLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		All       bool   `json:"all"` // for every colony that the governor of this one runs
		catalog.DeliveryPlan
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	if json.Unmarshal(raw, &c) != nil || !slices.Contains(catalog.Town.Delivery.Keeps, c.Keep) {
		return bad
	}
	op := ps.outpost(c.OutpostID)
	if op == nil || op.Hex == nil {
		return bad
	}
	team := []*catalog.OutpostState{op}
	if home := ps.homeOf(op); c.All && op.Governor != nil && home != nil {
		team = append(ps.alsoRuns(home), home)
	}
	for _, o := range team {
		plan := c.DeliveryPlan
		o.Delivery, o.DeliveryWaitSec, o.PartsWaitSec = &plan, 0, 0
	}
	return nil
}

// freightShare is what carrying goods costs, as a share of their value.
func freightShare(ly float64) float64 {
	d := catalog.Town.Delivery
	return d.Freight + d.FreightPer100LY*ly/100
}

// want is a good that a colony uses, and how much of it deliveries keep there.
type want struct {
	id   catalog.ResourceID
	use  float64
	most int
	own  bool // never bought
}

// deliverSuppliesLocked fills up a colony with what its people use in SupplyHours.
func (w *World) deliverSuppliesLocked(ps *PlayerSession, op *catalog.OutpostState, dt float64) {
	if op.DeliveryWaitSec -= dt; op.DeliveryWaitSec > 0 {
		return
	}
	op.DeliveryWaitSec = deliveryRetrySec
	var wants []want
	for _, n := range planet.Needs(op) {
		use := planet.PerHour(op, n)
		if n.ID == catalog.ResourceFood {
			use -= planet.Grows(op)
		}
		wants = append(wants, want{id: n.ID, use: use, most: int(math.Ceil(use * catalog.Town.SupplyHours))})
	}
	for _, c := range planet.Comforts(op) {
		if ps.Player.Credits < int64(deliveryPlan(op).Keep) {
			break // the freight of what people need comes first
		}
		use := planet.ComfortPerHour(op, c)
		wants = append(wants, want{id: c.ID, use: use, most: int(math.Ceil(use * catalog.Town.SupplyHours)), own: true})
	}
	w.deliverLocked(ps, op, wants)
}

// deliverLocked sends a good once there is less than half of what should be there. There is always room
// for it, or a colony full of ore would starve. Nothing smaller than a quarter of that is sent, or a
// pilot short of credits would hear of every single unit.
func (w *World) deliverLocked(ps *PlayerSession, op *catalog.OutpostState, wants []want) {
	plan := deliveryPlan(op)
	if !plan.Own && !plan.Buy {
		return
	}
	var joined map[string]bool // worked out only if something may be sent
	reaches := func(sysID string) bool {
		if joined == nil {
			joined = w.relayNetworkLocked(ps.ID)
		}
		return w.stars[sysID].Security == catalog.SecurityCore || joined[sysID]
	}
	here := w.stars[op.SystemID]
	for _, n := range wants {
		most := n.most
		want := most - op.Storage[n.id] - ps.Warehouses[op.SystemID][n.id]
		if n.use <= 0 || want*2 <= most {
			continue
		}
		least := (most + 3) / 4
		value := float64(catalog.Resources[n.id].BasePrice)
		if plan.Own {
			var from []string
			for _, sysID := range slices.Sorted(maps.Keys(ps.Warehouses)) {
				if sysID != op.SystemID && ps.Warehouses[sysID][n.id] > 0 {
					from = append(from, sysID)
				}
			}
			slices.SortStableFunc(from, func(a, b string) int {
				return cmp.Compare(starDist(w.stars[a], here), starDist(w.stars[b], here))
			})
			for _, sysID := range from {
				each := value * freightShare(starDist(w.stars[sysID], here))
				units := min(want, w.spareSuppliesLocked(ps, sysID, n.id), int(float64(ps.Player.Credits)/each))
				if want <= 0 || units < min(want, least) || !reaches(op.SystemID) || !reaches(sysID) {
					continue
				}
				ps.takeFromWarehouse(sysID, n.id, units)
				w.landDeliveryLocked(ps, op, n.id, units, each, "player:"+ps.ID, "from "+w.stars[sysID].Name)
				want -= units
			}
		}
		if plan.Buy && !n.own && want > 0 {
			each := value * (catalog.Town.Delivery.BuysAt + freightShare(starDist(w.stars[catalog.CoreHomeSystemID], here)))
			if units := min(want, int(float64(ps.Player.Credits-plan.Keep)/each)); units >= min(want, least) && reaches(op.SystemID) {
				w.landDeliveryLocked(ps, op, n.id, units, each, "npc:exchange", "bought")
			}
		}
	}
}

// spareSuppliesLocked is what a warehouse holds beyond what its owner's colonies in that system need.
func (w *World) spareSuppliesLocked(ps *PlayerSession, sysID string, rid catalog.ResourceID) int {
	spare := ps.Warehouses[sysID][rid]
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.SystemID == sysID && op.Hex != nil {
			keep := planet.Reserve(op, rid)
			if rid == catalog.Town.Care.Part {
				keep = int(math.Ceil(planet.PartsPerDay(op) * catalog.Town.Care.StockDays))
			}
			spare -= max(0, keep-op.Storage[rid])
		}
	}
	return max(0, spare)
}

func (w *World) landDeliveryLocked(ps *PlayerSession, op *catalog.OutpostState, rid catalog.ResourceID, units int, each float64, from, how string) {
	cost := min(int64(math.Ceil(float64(units)*each)), ps.Player.Credits)
	ps.Player.Credits -= cost
	ps.Dirty = true
	op.Storage[rid] += units
	// As with goods unloaded by hand, collecting them credits them from the same account.
	w.recordLedger(context.Background(), "colony_delivery", append(
		moveEntries("player:"+ps.ID, "npc:treasury", "credits", cost), moveEntries(from, "world:salvage", string(rid), int64(units))...))
	w.pushEvent(ps, "info", fmt.Sprintf("%s got %d %s, %s, for %d cr.", op.PlanetName, units, catalog.Resources[rid].Name, how, cost))
}
