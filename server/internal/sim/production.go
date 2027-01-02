package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

// Production turns goods into better goods over time. A job is paid for when it starts, and what
// it makes waits in the player's warehouse in that system. The menus preview jobs with src/sim-core/production.ts.

// workshopLocked is the station ps is docked at. The station is nil at Cradle, which makes everything.
func (w *World) workshopLocked(ps *PlayerSession, inst *SystemInstance) (string, *catalog.SharedModularStructure, bool) {
	if ps.Player.DockedStationID == nil {
		return "", nil, false
	}
	id := *ps.Player.DockedStationID
	if st := w.portLocked(id); st != nil {
		return id, st, true
	}
	for _, s := range inst.State.Stations {
		if s.ID == id {
			return id, nil, true
		}
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.ID == id {
			return id, st, true
		}
	}
	return "", nil, false
}

func (w *World) startJobLocked(ps *PlayerSession, inst *SystemInstance, makes catalog.ResourceID, count int, deep bool) *CmdError {
	r := catalog.Rules.Production
	recipe, ok := catalog.Recipes[makes]
	if !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "Nobody knows how to make that."}
	}
	place, st, docked := w.workshopLocked(ps, inst)
	// A flying factory works at the speed of a station's tiles, so it goes before Cradle.
	if ship, makes := w.factoryLocked(ps); slices.Contains(makes, string(recipe.At)) && (st == nil || !st.HasTile(recipe.At)) {
		place, st, docked = ship, &catalog.SharedModularStructure{}, true
		st.OwnerID, st.Grid = ps.ID, map[string]catalog.GridTileType{} // no tax
		for _, tile := range makes {
			st.Grid[tile] = catalog.GridTileType(tile)
		}
	}
	if !docked {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at Cradle, or at a station with the right tile, to make things."}
	}
	if !hasResearch(ps, recipe.Requires) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Research %s first.", catalog.ResearchTree[recipe.Requires].Name)}
	}
	hasTile := func(def catalog.RecipeDef) bool { return st == nil || st.HasTile(def.At) }
	if !hasTile(recipe) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("This station has no %s.", catalog.GridTiles[recipe.At].Name)}
	}
	waiting := 0
	for _, j := range ps.Jobs {
		if j.Place == place {
			waiting++
		}
	}
	if waiting >= r.LineSize {
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("Your line here is full (%d jobs).", r.LineSize)}
	}
	name := catalog.Resources[makes].Name
	plan := catalog.PlanJob(makes, count, deep, func(rid catalog.ResourceID) int { return w.pooledLocked(ps, rid, true) },
		func(def catalog.RecipeDef) bool { return hasTile(def) && hasResearch(ps, def.Requires) })
	if len(plan.Missing) > 0 {
		for _, rid := range catalog.ResourceOrder {
			if n := plan.Missing[rid]; n > 0 {
				return &CmdError{Code: "INSUFFICIENT_ORE", Message: fmt.Sprintf("%s needs %d more %s in your hold or stores here.", name, n, catalog.Resources[rid].Name)}
			}
		}
	}
	fee, tax := plan.Fee(), int64(0)
	if st != nil && st.OwnerID != ps.ID {
		tax = int64(math.Floor(float64(catalog.Resources[makes].BasePrice*int64(count)) * st.MarketTaxPercent / 100))
	}
	if ps.Player.Credits < fee+tax {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("This job costs %d cr.", fee+tax)}
	}
	ps.Player.Credits -= fee + tax
	var owner *PlayerSession
	entries := moveEntries("player:"+ps.ID, "npc:workshop", "credits", fee)
	if tax > 0 {
		var account string
		account, owner = w.payOwnerLocked(st.OwnerID, tax)
		entries = append(entries, moveEntries("player:"+ps.ID, account, "credits", tax)...)
	}
	w.recordLedger(context.Background(), "production", append(entries, w.consumePooledLocked(ps, plan.Take, true, "npc:workshop")...))
	if owner != nil {
		w.savePlayerLocked(context.Background(), owner)
	}
	id := 1
	for _, j := range ps.Jobs {
		id = max(id, j.ID+1)
	}
	sec := plan.Seconds
	if st == nil {
		sec *= r.CradleTimeMult
	}
	ps.Jobs = append(ps.Jobs, catalog.ProductionJob{ID: id, Makes: makes, Count: count, Place: place, SystemID: ps.CurrentSystemID, Seconds: sec, SecLeft: sec, Used: plan.Take})
	return nil
}

// cancelJobLocked gives back what went in. The fee and the time are lost.
func (w *World) cancelJobLocked(ps *PlayerSession, id int) *CmdError {
	at := slices.IndexFunc(ps.Jobs, func(j catalog.ProductionJob) bool { return j.ID == id })
	if at < 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "That job is not in your line."}
	}
	job := ps.Jobs[at]
	// From the workshop of their own ship it goes back in the hold, as it may fly where no market opens a warehouse.
	where := "your warehouse in " + w.stars[job.SystemID].Name
	ship, _ := w.factoryLocked(ps)
	inHold := job.Place == ship && !isAboard(&ps.Player) &&
		modular.ComputeStorageVolume(ps.Player.Cargo)+modular.ComputeStorageVolume(job.Used) <= w.computeStats(ps).CargoCapacity+1e-9
	if inHold {
		where = "your hold"
	}
	entries := []store.LedgerEntry{}
	for _, rid := range slices.Sorted(maps.Keys(job.Used)) {
		if inHold {
			ps.Player.Cargo[rid] += job.Used[rid]
		} else {
			ps.addToWarehouse(job.SystemID, rid, job.Used[rid])
		}
		entries = append(entries, moveEntries("npc:workshop", "player:"+ps.ID, string(rid), int64(job.Used[rid]))...)
	}
	w.recordLedger(context.Background(), "production", entries)
	ps.Jobs = slices.Delete(ps.Jobs, at, at+1)
	w.pushEvent(ps, "info", fmt.Sprintf("Cancelled %d %s. What went in is in %s.", job.Count, catalog.Resources[job.Makes].Name, where))
	return nil
}

// stepJobsLocked works through the line at each place. It runs whether or not the player is here,
// and goes on if the station is taken down. The waits for the next insurance claims run along with it.
func (w *World) stepJobsLocked(ps *PlayerSession, dt float64) {
	for id, sec := range ps.Player.ClaimWaits {
		if sec -= dt; sec > 0 {
			ps.Player.ClaimWaits[id] = sec
		} else {
			delete(ps.Player.ClaimWaits, id)
		}
	}
	ps.Player.ClaimWaitSec = ps.Player.ClaimWaits[ps.Player.HullID]
	if len(ps.Jobs) == 0 {
		return
	}
	hold := 0.0 // free in the ship flown
	if _, makes := w.factoryLocked(ps); len(makes) > 0 && !isAboard(&ps.Player) {
		hold = w.computeStats(ps).CargoCapacity - modular.ComputeStorageVolume(ps.Player.Cargo)
	}
	spent, speed := map[string]float64{}, map[string]float64{}
	kept := ps.Jobs[:0]
	for _, job := range ps.Jobs {
		if speed[job.Place] == 0 {
			speed[job.Place] = w.stationWorkLocked(ps, job.Place)
		}
		if left := dt*speed[job.Place] - spent[job.Place]; job.SecLeft > left {
			job.SecLeft -= left
			spent[job.Place] = dt * speed[job.Place]
			kept = append(kept, job)
			continue
		}
		inHold := false
		if strings.HasPrefix(job.Place, aboardPrefix) {
			at, there := w.factoryAtLocked(job.Place)
			if !there { // it hands over what it made when it arrives
				spent[job.Place] += job.SecLeft
				job.SecLeft = 0
				kept = append(kept, job)
				continue
			}
			if at != "" {
				job.SystemID = at
			}
			size := catalog.Resources[job.Makes].VolumePerUnit * float64(job.Count)
			if inHold = job.Place == aboardPrefix+ps.ID && size <= hold; inHold {
				hold -= size
			}
		}
		spent[job.Place] += job.SecLeft
		if inHold {
			ps.Player.Cargo[job.Makes] += job.Count
		} else {
			ps.addToWarehouse(job.SystemID, job.Makes, job.Count)
		}
		w.recordLedger(context.Background(), "production", moveEntries("npc:workshop", "player:"+ps.ID, string(job.Makes), int64(job.Count)))
		where := "your warehouse in " + w.stars[job.SystemID].Name
		if inHold {
			where = "your hold"
		}
		w.pushEvent(ps, "success", fmt.Sprintf("Finished %d %s. In %s.", job.Count, catalog.Resources[job.Makes].Name, where))
	}
	ps.Jobs = kept
}

// unpackGearLocked turns a crate into a module or a ship. The first module of its type is fitted, any
// other becomes a spare. A ship is boarded at a shipyard.
func (w *World) unpackGearLocked(ps *PlayerSession, inst *SystemInstance, rid catalog.ResourceID) *CmdError {
	if !w.hasDockedMarket(ps, inst) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to unpack a crate."}
	}
	res := catalog.Resources[rid]
	if res.Unpacks == "" {
		return &CmdError{Code: "INVALID_INPUT", Message: "There is nothing to unpack."}
	}
	m, isModule := catalog.Modules[res.Unpacks]
	hull, name := catalog.HullID(res.Unpacks), m.Name
	if !isModule {
		name = catalog.Hulls[hull].Name
	}
	if !isModule && len(ps.Player.Ships) >= catalog.Rules.Fitting.MaxShips {
		return hangarFull()
	}
	one := map[catalog.ResourceID]int{rid: 1}
	if !w.canAffordPooledLocked(ps, one, true) {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You have no such crate here."}
	}
	w.recordLedger(context.Background(), "unpack", w.consumePooledLocked(ps, one, true, "npc:workshop"))
	ps.MilestonesFlags["m2"] = true
	if !isModule {
		addShip(&ps.Player, hull)
		w.pushEvent(ps, "success", fmt.Sprintf("Your new %s is ready. Board it at a shipyard.", name))
		return nil
	}
	again := containsStr(ps.Player.OwnedModules, m.ID)
	ps.Player.Parts[m.ID]++
	// The first of a kind that every ship needs goes straight in. Other bay parts are the pilot's choice.
	fitted := false
	if !again && slices.Contains(catalog.SlotOrder, m.Slot) {
		_ = w.refitLocked(ps, func() { fitted = fitInPlaceOf(&ps.Player, m) }) // never a cargo hold, so it always fits
	}
	if !fitted {
		syncOwned(&ps.Player)
		w.pushEvent(ps, "success", "Unpacked "+name+". It is with your spare parts.")
		return nil
	}
	w.pushEvent(ps, "success", "Unpacked and fitted "+name+".")
	return nil
}

// dispatchProductionLocked handles workshop commands, and reports whether head was one of them.
func (w *World) dispatchProductionLocked(ps *PlayerSession, inst *SystemInstance, head string, raw json.RawMessage) (bool, *CmdError) {
	switch head {
	case "START_JOB", "CANCEL_JOB", "UNPACK_GEAR":
	default:
		return false, nil
	}
	var c struct {
		Makes      catalog.ResourceID `json:"makes"`
		Count      float64            `json:"count"`
		Deep       bool               `json:"deep"`
		JobID      int                `json:"jobId"`
		ResourceID catalog.ResourceID `json:"resourceId"`
	}
	if json.Unmarshal(raw, &c) != nil {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid workshop command."}
	}
	switch head {
	case "START_JOB":
		if limit := catalog.Rules.Production.MaxBatch; !isWholeInRange(c.Count, 1, float64(limit)) {
			return true, &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("Make a whole number from 1 to %d at a time.", limit)}
		}
		return true, w.startJobLocked(ps, inst, c.Makes, int(c.Count), c.Deep)
	case "CANCEL_JOB":
		return true, w.cancelJobLocked(ps, c.JobID)
	}
	return true, w.unpackGearLocked(ps, inst, c.ResourceID)
}
