package sim

import (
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

// stepTownLocked runs a colony's buildings and people. mult is what research, hazards and the number
// of colonies do to what it makes.
func (w *World) stepTownLocked(ps *PlayerSession, op *catalog.OutpostState, p *planet.Profile, dt, mult float64) {
	hours, staffed := dt/3600, planet.Staffed(op)*planet.DigMult(op)
	if planet.Unrest(op) {
		staffed = 0
	}
	if len(op.Works.Mines) > 0 && staffed > 0 {
		dig := planet.OutputBonus(op, p) * staffed * mult * hours
		if op.MineAccum == nil {
			op.MineAccum = make(map[catalog.ResourceID]float64)
		}
		for _, rid := range catalog.ResourceOrder { // always in turn, as they share what room there is
			perHour, mined := op.Works.Mines[rid]
			if !mined {
				continue
			}
			left := op.MineAccum[rid]
			stepOutpostExtraction(op, rid, &left, perHour*dig)
			op.MineAccum[rid] = left
		}
	}
	region := catalog.Colonies.Regions[op.Region]
	// aside is what a colony makes beside its ore.
	aside := func(rid catalog.ResourceID, n float64) {
		if op.MineAccum == nil {
			op.MineAccum = make(map[catalog.ResourceID]float64)
		}
		left := op.MineAccum[rid]
		stepOutpostExtraction(op, rid, &left, n)
		op.MineAccum[rid] = left
	}
	if op.Works.Data > 0 && staffed > 0 {
		data := op.Works.Data * staffed * hours * catalog.SpecialityMult(op.Speciality, catalog.WorkLabs)
		if found := region.Precursor / 100; found > 0 {
			aside(catalog.ResourceDataPrecursor, data*found)
			data *= 1 - found
		}
		stepOutpostExtraction(op, catalog.ResourceData, &op.DataAccum, data)
	}
	if region.CombatHours > 0 && op.DefenseLevel > 0 {
		aside(catalog.ResourceDataCombat, float64(op.DefenseLevel)/region.CombatHours*hours)
	}
	w.stepSuppliesLocked(ps, op, hours, planet.Grows(op)*hours)
	planet.StepPeople(op, p, dt)
	op.TaxPoolCredits += planet.Wages(op, p) * hours
	if op.TaxPoolCredits >= catalog.Rules.Colony.TaxPayoutCredits {
		payout := int64(math.Floor(op.TaxPoolCredits))
		op.TaxPoolCredits -= float64(payout)
		ps.Player.Credits += payout
		ps.StatsTracker.TotalCreditsEarned += payout
		w.recordLedger(context.Background(), "colony_tax", moveEntries("npc:treasury", "player:"+ps.ID, "credits", payout))
	}
}

// stepSuppliesLocked lets people use what they need: what the farms just grew, then what the colony
// stores, then the owner's warehouse in the system. Going without makes them less happy, and in time they leave.
func (w *World) stepSuppliesLocked(ps *PlayerSession, op *catalog.OutpostState, hours, grown float64) {
	w.deliverSuppliesLocked(ps, op, hours*3600)
	for _, n := range planet.Needs(op) {
		use := planet.PerHour(op, n) * hours
		if n.ID == catalog.ResourceFood {
			eaten := math.Min(use, grown)
			use, grown = use-eaten, grown-eaten
		}
		left, met := op.Supplied[n.ID]
		if left -= use; left < 0 || !met {
			short := int(math.Ceil(-left))
			if !met {
				short = max(1, short)
			}
			if use == 0 {
				short = 0 // the farms feed everyone
			}
			got := w.useStoredLocked(ps, op, n.ID, short)
			if got < short {
				if met {
					delete(op.Supplied, n.ID)
					w.pushEvent(ps, "warn", fmt.Sprintf("%s has run out of %s.", op.PlanetName, catalog.Resources[n.ID].Name))
				}
				if op.Short == nil {
					op.Short = make(map[catalog.ResourceID]float64)
				}
				before, limit := op.Short[n.ID], catalog.Town.ShortHours
				op.Short[n.ID] = math.Min(limit, before+hours)
				if before < limit && before+hours >= limit && op.Population > n.Without {
					w.pushEvent(ps, "warn", fmt.Sprintf("People are leaving %s, because it has no %s.", op.PlanetName, catalog.Resources[n.ID].Name))
				}
				continue
			}
			left = math.Max(0, left+float64(got))
		}
		if op.Supplied == nil {
			op.Supplied = make(map[catalog.ResourceID]float64)
		}
		op.Supplied[n.ID] = left
		if op.Short[n.ID] > hours {
			op.Short[n.ID] -= hours // so a unit now and then is not enough
		} else {
			delete(op.Short, n.ID)
		}
		if use > 0 {
			w.warnLowLocked(ps, op, n.ID, (left+float64(op.Storage[n.ID]+ps.Warehouses[op.SystemID][n.ID]))/use*hours)
		}
	}
	for _, c := range planet.Comforts(op) {
		left, has := op.Supplied[c.ID]
		if left -= planet.ComfortPerHour(op, c) * hours; has && left >= 0 {
			op.Supplied[c.ID] = left
			continue
		}
		short := max(1, int(math.Ceil(-left)))
		if got := w.useStoredLocked(ps, op, c.ID, short); got == short {
			if op.Supplied == nil {
				op.Supplied = make(map[catalog.ResourceID]float64)
			}
			op.Supplied[c.ID] = left + float64(got)
		} else if has {
			delete(op.Supplied, c.ID)
		}
	}
	// What people leave is stored, but never so much that there is no room for ore.
	if most := op.StorageCapacity * catalog.Town.FoodShare; op.Works.Food > 0 && float64(op.Storage[catalog.ResourceFood])*catalog.Resources[catalog.ResourceFood].VolumePerUnit < most {
		stepOutpostExtraction(op, catalog.ResourceFood, &op.FoodAccum, grown)
	}
}

// useStoredLocked takes up to units of a supply from what the colony stores, then from its owner's warehouse there.
func (w *World) useStoredLocked(ps *PlayerSession, op *catalog.OutpostState, rid catalog.ResourceID, units int) int {
	got := min(units, op.Storage[rid])
	if op.Storage[rid] -= got; op.Storage[rid] <= 0 {
		delete(op.Storage, rid)
	}
	if store := ps.Warehouses[op.SystemID]; got < units && store[rid] > 0 {
		more := min(units-got, store[rid])
		if store[rid] -= more; store[rid] <= 0 {
			delete(store, rid)
		}
		got += more
		// What a colony stores is not in its owner's account until they collect it.
		w.recordLedger(context.Background(), "colony_supplies", moveEntries("player:"+ps.ID, "npc:treasury", string(rid), int64(more)))
	}
	return got
}

// warnLowLocked tells the owner once that a supply is about to run out.
func (w *World) warnLowLocked(ps *PlayerSession, op *catalog.OutpostState, rid catalog.ResourceID, hoursLeft float64) {
	limit := catalog.Town.WarnHours
	switch {
	case hoursLeft >= limit*1.2:
		delete(op.ToldLow, rid)
	case hoursLeft < limit && !op.ToldLow[rid]:
		if op.ToldLow == nil {
			op.ToldLow = make(map[catalog.ResourceID]bool)
		}
		op.ToldLow[rid] = true
		w.pushEvent(ps, "warn", fmt.Sprintf("%s will run out of %s in less than %.0f hours.", op.PlanetName, catalog.Resources[rid].Name, limit))
	}
}

// supplyColonyLocked moves goods from the hold into a colony's store.
func (w *World) supplyColonyLocked(ps *PlayerSession, outpostID string, rid catalog.ResourceID, units int) *CmdError {
	op := ps.outpost(outpostID)
	if op == nil || op.Hex == nil || catalog.Resources[rid].Group != "supply" || units < 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Colony not found."}
	}
	if op.SystemID != ps.CurrentSystemID {
		return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + op.SystemName + " to unload there."}
	}
	have := ps.Player.Cargo[rid]
	if units == 0 {
		units = have
	}
	if units = min(units, have, roomFor(op, rid)); units <= 0 {
		return &CmdError{Code: "CARGO_FULL", Message: "There is nothing to unload, or no room for it."}
	}
	if ps.Player.Cargo[rid] -= units; ps.Player.Cargo[rid] <= 0 {
		delete(ps.Player.Cargo, rid)
	}
	op.Storage[rid] += units
	// Collecting them again credits them from the same account.
	w.recordLedger(context.Background(), "colony_supplies", moveEntries("player:"+ps.ID, "world:salvage", string(rid), int64(units)))
	w.pushEvent(ps, "success", fmt.Sprintf("%d %s unloaded at %s.", units, catalog.Resources[rid].Name, op.PlanetName))
	return nil
}

// townCommandLocked changes what stands in a colony. The owner must be in its system, where the goods
// come out of their hold and stores.
func (w *World) townCommandLocked(ps *PlayerSession, command string, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		Kind      string `json:"kind"`
		Hex       *int   `json:"hex"`
		To        *int   `json:"to"`
	}
	bad := &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	if json.Unmarshal(raw, &c) != nil || command != "ADVANCE_STAGE" && c.Hex == nil || command == "MOVE_BUILDING" && c.To == nil {
		return bad
	}
	op := ps.outpost(c.OutpostID)
	if op == nil || op.Hex == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Colony not found."}
	}
	if op.SystemID != ps.CurrentSystemID {
		return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + op.SystemName + " to build there."}
	}
	d := w.planetLocked(op.PlanetID)
	ground, costMult := w.surfaceLocked(d), ps.effect("buildCost")
	var others []*catalog.OutpostState
	w.holdingsOnLocked(op.PlanetID, func(_ *PlayerSession, o *catalog.OutpostState) {
		if o != op {
			others = append(others, o)
		}
	})
	// The change is made to a copy, and only kept if everything still works and is paid for.
	next := *op
	next.Buildings, next.Roads = slices.Clone(op.Buildings), slices.Clone(op.Roads)
	var credits int64 // what it costs, or gives back if below 0
	var goods map[catalog.ResourceID]int
	reason, said := "colony_building", ""
	building := func() (*catalog.Building, catalog.BuildingDef) {
		b := planet.BuildingAt(&next, *c.Hex)
		if b == nil {
			return nil, catalog.BuildingDef{}
		}
		return b, catalog.BuildingsByID[b.Kind]
	}

	switch command {
	case "PLACE_BUILDING":
		if port := catalog.Ports.Building; c.Kind == port.ID {
			if why := planet.CheckPort(op, ground, others, *c.Hex); why != "" {
				return &CmdError{Code: "FORBIDDEN", Message: why}
			}
			next.Port = &catalog.Port{Hex: *c.Hex, Level: 1}
			credits, goods = catalog.BuildingCost(port, 1, op.BuildPercent, costMult)
			said = port.Name + " built. Ships can land on " + op.PlanetName + " now."
			break
		}
		def, ok := catalog.BuildingsByID[c.Kind]
		if !ok || c.Kind == catalog.BuildingHub {
			return bad
		}
		if why := planet.CheckSpot(op, ground, others, *c.Hex); why != "" {
			return &CmdError{Code: "FORBIDDEN", Message: why}
		}
		next.Buildings = append(next.Buildings, catalog.Building{Hex: *c.Hex, Kind: c.Kind, Level: 1})
		credits, goods = catalog.BuildingCost(def, 1, op.BuildPercent, costMult)
		said = def.Name + " built."
	case "BUILD_ROAD":
		if why := planet.CheckSpot(op, ground, others, *c.Hex); why != "" {
			return &CmdError{Code: "FORBIDDEN", Message: why}
		}
		next.Roads = append(next.Roads, *c.Hex)
		credits = catalog.RoadCost(op.BuildPercent, costMult)
	case "UPGRADE_BUILDING":
		if op.Port != nil && op.Port.Hex == *c.Hex && op.Port.Level < catalog.BuildingLevels {
			up := *op.Port
			up.Level++
			next.Port = &up
			credits, goods = catalog.BuildingCost(catalog.Ports.Building, up.Level, op.BuildPercent, costMult)
			said = fmt.Sprintf("%s is now level %d.", catalog.Ports.Building.Name, up.Level)
			break
		}
		b, def := building()
		if b == nil || b.Level >= catalog.BuildingLevels {
			return &CmdError{Code: "INVALID_INPUT", Message: "There is nothing to upgrade there."}
		}
		b.Level++
		credits, goods = catalog.BuildingCost(def, b.Level, op.BuildPercent, costMult)
		said = fmt.Sprintf("%s is now level %d.", def.Name, b.Level)
	case "MOVE_BUILDING":
		b, def := building()
		if b == nil {
			return bad
		}
		if why := planet.CheckSpot(op, ground, others, *c.To); why != "" {
			return &CmdError{Code: "FORBIDDEN", Message: why}
		}
		b.Hex = *c.To
		credits = catalog.MoveCost(def, b.Level, op.BuildPercent, costMult)
		said = def.Name + " moved."
	case "REMOVE_BUILDING":
		if at := slices.Index(next.Roads, *c.Hex); at >= 0 {
			next.Roads = slices.Delete(next.Roads, at, at+1)
			break
		}
		b, def := building()
		if op.Port != nil && op.Port.Hex == *c.Hex {
			b, def = &catalog.Building{Level: op.Port.Level}, catalog.Ports.Building
			next.Port = nil
		}
		if b == nil {
			return bad
		}
		goods = make(map[catalog.ResourceID]int)
		for rid, n := range goodsBack(def, b.Level) {
			goods[rid] = -n
		}
		credits = -catalog.BuildingRefund(def, b.Level, op.BuildPercent, costMult)
		reason, said = "colony_removal", def.Name+" removed. Half of what it cost is back, and the goods are in your warehouse here."
		next.Buildings = slices.DeleteFunc(next.Buildings, func(o catalog.Building) bool { return o.Hex == *c.Hex })
	case "ADVANCE_STAGE":
		if why := planet.CheckStage(op, d.profile, hasResearch(ps, catalog.ResearchExtremeHabitats)); why != "" {
			return &CmdError{Code: "FORBIDDEN", Message: why}
		}
		next.Stage++
		credits, goods = catalog.StageCost(next.Stage, op.BuildPercent, costMult), maps.Clone(catalog.Town.Stages[next.Stage].Goods)
		reason, said = "colony_stage", op.PlanetName+" is now a "+catalog.Town.Stages[next.Stage].Name+"."
	}
	if why := planet.TryTown(&next, ground); why != "" {
		return &CmdError{Code: "FORBIDDEN", Message: why}
	}
	if ps.Player.Credits < credits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("That costs %d cr.", credits)}
	}
	for _, rid := range catalog.ResourceOrder {
		if n := goods[rid] - w.pooledLocked(ps, rid, true); goods[rid] > 0 && n > 0 {
			return &CmdError{Code: "INSUFFICIENT_ORE", Message: fmt.Sprintf("That needs %d more %s in your hold or stores here.", n, catalog.Resources[rid].Name)}
		}
	}

	ps.Player.Credits -= credits
	var entries []store.LedgerEntry
	if credits > 0 {
		entries = moveEntries("player:"+ps.ID, "npc:treasury", "credits", credits)
	} else if credits < 0 {
		entries = moveEntries("npc:treasury", "player:"+ps.ID, "credits", -credits)
	}
	if command == "REMOVE_BUILDING" {
		for _, rid := range slices.Sorted(maps.Keys(goods)) {
			if n := -goods[rid]; n > 0 {
				ps.addToWarehouse(op.SystemID, rid, n)
				entries = append(entries, moveEntries("npc:treasury", "player:"+ps.ID, string(rid), int64(n))...)
			}
		}
	} else if len(goods) > 0 {
		entries = append(entries, w.consumePooledLocked(ps, goods, true, "npc:treasury")...)
	}
	if len(entries) > 0 {
		w.recordLedger(context.Background(), reason, entries)
	}
	// Not the whole copy: paying may have taken goods out of the colony's own store.
	op.Buildings, op.Roads, op.Stage, op.Port = next.Buildings, next.Roads, next.Stage, next.Port
	if planet.WardShield(op) == nil {
		w.takeWardLocked(ps, op)
	}
	planet.Rebuild(op, ground)
	if command == "ADVANCE_STAGE" {
		if g := w.groundLocked(ps, op.PlanetID, false); g != nil {
			planet.Settle(g, *op.Hex) // colonies from before there were cities have not seen all of it
		}
		w.nudgeMarketTowardDemandLocked(op.SystemID)
	}
	if said != "" {
		w.pushEvent(ps, "success", said)
	}
	w.sendGroundLocked(op.PlanetID)
	return nil
}

// sendGroundLocked shows everyone looking at a planet what changed there.
func (w *World) sendGroundLocked(planetID string) {
	for _, ps := range w.players {
		for _, v := range ps.views {
			if v.planetID == planetID {
				w.sendSurfaceLocked(ps, v)
			}
		}
	}
}
