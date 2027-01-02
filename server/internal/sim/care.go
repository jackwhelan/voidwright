package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
)

// stepCareLocked lets colonies use maintenance parts, and wear down without them or without anyone in
// charge. Like the governors' clocks it runs on however long the owner is away.
func (w *World) stepCareLocked(ps *PlayerSession, dt float64) {
	c := catalog.Town.Care
	running := ps.OfflineSec <= catalog.Rules.Player.OfflineHours*3600
	// So long away costs nobody a colony, whatever state it was in.
	safe := !ps.Online && ps.OfflineSec < c.SafeDays*24*3600
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.Tier != catalog.OutpostTierColony || op.Hex == nil {
			continue
		}
		if op.Storage == nil {
			op.Storage = make(map[catalog.ResourceID]int)
		}
		perDay := planet.PartsPerDay(op)
		if !op.Stocked {
			op.Stocked = true
			op.Storage[c.Part] += max(c.FirstLeast, int(math.Ceil(perDay*c.FirstDays)))
		}
		if op.PartsWaitSec -= dt; op.PartsWaitSec <= 0 && (running || op.Governor != nil) {
			op.PartsWaitSec = deliveryRetrySec
			most, low := int(math.Ceil(perDay*c.StockDays)), 0
			if guard := w.guardStockLocked(ps, op); guard > 0 {
				most, low = most+guard, int(math.Ceil(perDay*c.WarnDays))+guard
			}
			w.deliverLocked(ps, op, []want{{id: c.Part, use: perDay, most: most, low: low}})
			w.buyFromFundLocked(ps, op, most, low)
		}
		op.PartLeft -= perDay * dt / (24 * 3600)
		if op.PartLeft <= 0 {
			if got := w.takePartsLocked(ps, op, int(math.Floor(-op.PartLeft))+1, false); got > 0 {
				op.PartLeft += float64(got)
				ps.Dirty = true
			}
		}
		noParts := op.PartLeft <= 0
		op.PartLeft = math.Max(0, op.PartLeft)
		if noParts && !op.NoParts {
			w.pushEvent(ps, "warn", op.PlanetName+" has run out of Maintenance Parts, and starts to fall apart.")
		}
		noLeader := !planet.Led(op, ps.OfflineSec/(24*3600))
		ps.Dirty = ps.Dirty || noParts != op.NoParts || noLeader != op.NoLeader
		op.NoParts, op.NoLeader = noParts, noLeader
		point := math.Floor(op.Neglect)
		if msg := planet.StepCare(op, dt, safe); msg != "" {
			w.pushEvent(ps, "warn", msg)
		}
		if math.Floor(op.Neglect) != point {
			ps.Dirty = true // nothing else may change while its owner is away
		}
		days := (op.PartLeft + float64(op.Storage[c.Part])) / perDay
		if stock := ps.Warehouses[op.SystemID][c.Part]; stock > 0 {
			days += float64(stock) / partsUsedIn(ps, op.SystemID)
		}
		switch {
		case days >= c.WarnDays*1.2:
			op.ToldParts = false
		case days < c.WarnDays && !noParts && !op.ToldParts:
			op.ToldParts = true
			w.pushEvent(ps, "warn", fmt.Sprintf("%s will run out of Maintenance Parts in less than %.0f days.", op.PlanetName, c.WarnDays))
		}
	}
	ps.LossWaitSec = math.Max(0, ps.LossWaitSec-dt)
	if ps.LossWaitSec == 0 && !safe {
		w.loseColonyLocked(ps)
	}
}

// partsUsedIn is how many parts a day a pilot's colonies in a system use together, as they share its warehouse.
func partsUsedIn(ps *PlayerSession, sysID string) (perDay float64) {
	for i := range ps.Outposts {
		if op := &ps.Outposts[i]; op.SystemID == sysID && op.Hex != nil {
			perDay += planet.PartsPerDay(op)
		}
	}
	return perDay
}

// takePartsLocked takes maintenance parts from a colony's store, then from its owner's warehouse in the
// system and, if the owner is there, from the hold. It returns how many it got.
func (w *World) takePartsLocked(ps *PlayerSession, op *catalog.OutpostState, units int, hold bool) int {
	part := catalog.Town.Care.Part
	got := min(units, op.Storage[part])
	if op.Storage[part] -= got; op.Storage[part] <= 0 {
		delete(op.Storage, part)
	}
	bought := min(units-got, ps.Warehouses[op.SystemID][part])
	if bought > 0 {
		ps.takeFromWarehouse(op.SystemID, part, bought)
	}
	if hold && op.SystemID == ps.CurrentSystemID {
		if n := min(units-got-bought, ps.Player.Cargo[part]); n > 0 {
			removeCargo(ps, part, n)
			bought += n
		}
	}
	// What a colony stores is not in its owner's account until they collect it.
	if bought > 0 {
		w.recordLedger(context.Background(), "colony_supplies", moveEntries("player:"+ps.ID, "npc:treasury", string(part), int64(bought)))
	}
	return got + bought
}

// repairColonyLocked spends parts to restore a colony's condition at once, as far as they go.
func (w *World) repairColonyLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	}
	op := ps.outpost(c.OutpostID)
	if op == nil || op.Hex == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Colony not found."}
	}
	cost := planet.RepairCost(op)
	if cost == 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: op.PlanetName + " is in good order."}
	}
	got := w.takePartsLocked(ps, op, cost, true)
	if got == 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "There are no Maintenance Parts in the colony, or in your warehouse there."}
	}
	planet.Repair(op, got)
	w.pushEvent(ps, "success", fmt.Sprintf("%s repaired with %d Maintenance Parts. Its condition is %.0f.", op.PlanetName, got, math.Floor(planet.Condition(op))))
	return nil
}

// roomFor is how many units fit in a colony's store. What people or repairs need soon always fits.
func roomFor(op *catalog.OutpostState, rid catalog.ResourceID) int {
	fit := int(math.Floor((op.StorageCapacity - modular.ComputeStorageVolume(op.Storage) + 1e-9) / catalog.Resources[rid].VolumePerUnit))
	need := planet.Reserve(op, rid)
	if rid == catalog.Town.Care.Part {
		need = int(math.Ceil(planet.PartsPerDay(op) * catalog.Town.Care.FirstDays))
	}
	return max(fit, need-op.Storage[rid])
}
