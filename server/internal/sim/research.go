package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
)

// effect and bonus are what a player's finished research does.
func (ps *PlayerSession) effect(key string) float64 {
	return catalog.Effect(ps.UnlockedResearch, key)
}
func (ps *PlayerSession) bonus(key string) int { return catalog.Bonus(ps.UnlockedResearch, key) }

func (ps *PlayerSession) queued(id catalog.ResearchID) bool {
	return slices.ContainsFunc(ps.ResearchQueue, func(j catalog.ResearchJob) bool { return j.ID == id })
}

// upgradeResearch gives owners of Autonomous Fleet Cores the two projects that were split from it.
func upgradeResearch(done []catalog.ResearchID) []catalog.ResearchID {
	if !slices.Contains(done, catalog.ResearchFleetAI) {
		return done
	}
	for _, id := range []catalog.ResearchID{catalog.ResearchPatrolEscorts, catalog.ResearchAutomatedFreight} {
		if !slices.Contains(done, id) {
			done = append(done, id)
		}
	}
	return done
}

// splitWards replaces Deep Wards, which opened both wards, by the two projects it became. Who paid for it gets both.
func splitWards(done []catalog.ResearchID, queue []catalog.ResearchJob) ([]catalog.ResearchID, []catalog.ResearchJob) {
	const old = "deep_wards"
	if i := slices.Index(done, old); i >= 0 {
		done = slices.Replace(done, i, i+1, catalog.ResearchVoidglassWards, catalog.ResearchNeutroniumWards)
	}
	if i := slices.IndexFunc(queue, func(j catalog.ResearchJob) bool { return j.ID == old }); i >= 0 {
		queue[i].ID = catalog.ResearchVoidglassWards
		queue = slices.Insert(queue, i+1, catalog.ResearchJob{ID: catalog.ResearchNeutroniumWards}) // done right after
	}
	return done, queue
}

func (w *World) queueResearchLocked(ps *PlayerSession, id catalog.ResearchID) *CmdError {
	def, ok := catalog.ResearchTree[id]
	if !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown research project."}
	}
	if hasResearch(ps, id) || ps.queued(id) {
		return nil
	}
	for _, need := range def.Requires {
		if !hasResearch(ps, need) && !ps.queued(need) {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Research %s first.", catalog.ResearchTree[need].Name)}
		}
	}
	if size := catalog.Rules.Research.QueueSize; len(ps.ResearchQueue) >= size {
		return &CmdError{Code: "LIMIT", Message: fmt.Sprintf("Your research queue is full (%d projects).", size)}
	}
	if ps.Player.Credits < def.CostCredits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("%s costs %d cr.", def.Name, def.CostCredits)}
	}
	goods, allowLocal := researchGoods(def), ps.Player.JumpTransit == nil
	if !w.canAffordPooledLocked(ps, goods, allowLocal) {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "Not enough research data or relics in your hold and stores here for " + def.Name + "."}
	}
	ps.Player.Credits -= def.CostCredits
	entries := append(moveEntries("player:"+ps.ID, "npc:research", "credits", def.CostCredits),
		w.consumePooledLocked(ps, goods, allowLocal, "npc:research")...)
	w.recordLedger(context.Background(), "research", entries)
	ps.ResearchQueue = append(ps.ResearchQueue, catalog.ResearchJob{ID: id, SecLeft: def.Seconds})
	return nil
}

func researchGoods(def catalog.ResearchDef) map[catalog.ResourceID]int {
	goods := map[catalog.ResourceID]int{}
	for rid, n := range def.Data {
		goods[rid] = n
	}
	if def.CostRelics > 0 {
		goods[catalog.ResourceRelic] = def.CostRelics
	}
	return goods
}

// cancelResearchLocked refunds everything a project cost. Time already spent on it is lost.
func (w *World) cancelResearchLocked(ps *PlayerSession, id catalog.ResearchID) *CmdError {
	at := slices.IndexFunc(ps.ResearchQueue, func(j catalog.ResearchJob) bool { return j.ID == id })
	if at < 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "That project is not in your queue."}
	}
	for _, j := range ps.ResearchQueue {
		if other := catalog.ResearchTree[j.ID]; slices.Contains(other.Requires, id) {
			return &CmdError{Code: "FORBIDDEN", Message: "Cancel " + other.Name + " first. It needs this project."}
		}
	}
	def := catalog.ResearchTree[id]
	goods := researchGoods(def)
	if modular.ComputeStorageVolume(ps.Player.Cargo)+modular.ComputeStorageVolume(goods) > w.computeStats(ps).CargoCapacity+1e-9 {
		return &CmdError{Code: "CARGO_FULL", Message: "Make room in your hold for the data you get back."}
	}
	ps.Player.Credits += def.CostCredits
	entries := moveEntries("npc:research", "player:"+ps.ID, "credits", def.CostCredits)
	for rid, n := range goods {
		ps.Player.Cargo[rid] += n
		entries = append(entries, moveEntries("npc:research", "player:"+ps.ID, string(rid), int64(n))...)
	}
	w.recordLedger(context.Background(), "research", entries)
	ps.ResearchQueue = slices.Delete(ps.ResearchQueue, at, at+1)
	return nil
}

func (w *World) labsLocked(playerID string) int {
	n := 0
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.OwnerID == playerID && st.HasLab() {
			n++
		}
	}
	return min(n, catalog.Rules.Research.MaxLabs)
}

func (w *World) researchSpeedLocked(ps *PlayerSession) float64 {
	return 1 + float64(w.labsLocked(ps.ID))*catalog.Rules.Research.LabSpeed + schooling(ps)
}

// stepResearchLocked works through the queue. It runs whether or not the player is here.
func (w *World) stepResearchLocked(ps *PlayerSession, dt float64) {
	if len(ps.ResearchQueue) == 0 {
		return
	}
	left := dt * w.researchSpeedLocked(ps)
	for left > 0 && len(ps.ResearchQueue) > 0 {
		job := &ps.ResearchQueue[0]
		if job.SecLeft > left {
			job.SecLeft -= left
			return
		}
		left -= job.SecLeft
		def := catalog.ResearchTree[job.ID]
		ps.ResearchQueue = slices.Delete(ps.ResearchQueue, 0, 1)
		ps.UnlockedResearch = append(ps.UnlockedResearch, def.ID)
		ps.MilestonesFlags["m6"] = true
		ps.Dirty = true
		w.pushEvent(ps, "success", fmt.Sprintf("Research finished: %s. %s.", def.Name, def.EffectLabel))
	}
}

// catchUpTimersLocked covers the time since the player was last saved, when the server was down.
func (w *World) catchUpTimersLocked(ps *PlayerSession, savedAtMs int64) {
	if sec := time.Duration(w.now().UnixMilli()-savedAtMs) * time.Millisecond; savedAtMs > 0 && sec > 0 {
		w.stepResearchLocked(ps, sec.Seconds())
		w.stepJobsLocked(ps, sec.Seconds())
		w.stepSitesLocked(ps, sec.Seconds())
	}
}

// addDataLocked puts research data in the hold, or as much of it as fits.
func (w *World) addDataLocked(ps *PlayerSession, rid catalog.ResourceID, n int, source string) {
	if n = min(n, w.cargoFitLocked(ps, rid)); n <= 0 {
		return
	}
	ps.Player.Cargo[rid] += n
	w.recordLedger(context.Background(), "research_data", moveEntries(source, "player:"+ps.ID, string(rid), int64(n)))
}

// studyRelicLocked takes a relic apart for its data.
func (w *World) studyRelicLocked(ps *PlayerSession) *CmdError {
	if ps.Player.Cargo[catalog.ResourceRelic] < 1 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You need a relic in your hold."}
	}
	takeGoods(ps.Player.Cargo, catalog.ResourceRelic, 1)
	w.recordLedger(context.Background(), "study_relic", moveEntries("player:"+ps.ID, "npc:research", string(catalog.ResourceRelic), 1))
	w.addDataLocked(ps, catalog.ResourceDataPrecursor, catalog.Rules.Research.DataPerRelic, "npc:research")
	w.pushEvent(ps, "success", fmt.Sprintf("You take the relic apart and record +%d Precursor Data.", catalog.Rules.Research.DataPerRelic))
	return nil
}

// tuneShipLocked sets up one slot, or clears it when id is empty.
func (w *World) tuneShipLocked(ps *PlayerSession, inst *SystemInstance, slot, id string) *CmdError {
	if !w.hasDockedMarket(ps, inst) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to tune your ship."}
	}
	def, ok := catalog.Tunings[id]
	if id != "" && (!ok || def.Slot != slot) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown tuning."}
	}
	old := ps.Player.Tuning[slot]
	if old == id {
		return nil
	}
	cost := int64(0)
	if id != "" {
		cost = catalog.Rules.Research.TuneCredits
		if !hasResearch(ps, def.Requires) {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Research %s first.", catalog.ResearchTree[def.Requires].Name)}
		}
		if ps.Player.Credits < cost {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Tuning costs %d cr.", cost)}
		}
	}
	setTuning(&ps.Player, slot, id)
	ns := w.computeStats(ps)
	if err := passengersFitErr(ps, wholeHold(ps.Player.Flown(), ps.Player.Tuning)); err != nil {
		setTuning(&ps.Player, slot, old)
		return err
	}
	if modular.ComputeStorageVolume(ps.Player.Cargo) > ns.CargoCapacity+1e-9 {
		setTuning(&ps.Player, slot, old)
		return &CmdError{Code: "CARGO_FULL", Message: fmt.Sprintf("Empty your hold to %.0f m³ first.", ns.CargoCapacity)}
	}
	p := &ps.Player
	p.Hull, p.Shield, p.Fuel = math.Min(p.Hull, ns.MaxHull), math.Min(p.Shield, ns.MaxShield), math.Min(p.Fuel, ns.MaxFuel)
	if cost > 0 {
		p.Credits -= cost
		w.recordLedger(context.Background(), "tune_ship", moveEntries("player:"+ps.ID, "npc:exchange", "credits", cost))
	}
	return nil
}

func setTuning(p *catalog.PlayerState, slot, id string) {
	if id == "" {
		delete(p.Tuning, slot)
		return
	}
	if p.Tuning == nil {
		p.Tuning = map[string]string{}
	}
	p.Tuning[slot] = id
}

// tune multiplies together what the ship's tunings do to one stat.
func tune(p *catalog.PlayerState, stat string) float64 { return tuneBy(p.Tuning, stat) }

func tuneBy(tuning map[string]string, stat string) float64 {
	m := 1.0
	for _, slot := range catalog.TuningSlots {
		if v, ok := catalog.Tunings[tuning[slot]].Effects[stat]; ok {
			m *= v
		}
	}
	return m
}

// fieldRepairLocked patches the hull with ferrite, away from any station.
func (w *World) fieldRepairLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats) *CmdError {
	p := &ps.Player
	if !hasResearch(ps, catalog.ResearchFieldRepairs) {
		return &CmdError{Code: "FORBIDDEN", Message: "Research Field Repairs first."}
	}
	hunted := slices.ContainsFunc(inst.State.Drones, func(d catalog.DroneEntity) bool {
		return math.Hypot(d.X-p.X, d.Y-p.Y) <= d.AggroRange
	})
	if hunted || p.HazardDamageRate > 0 {
		return &CmdError{Code: "FORBIDDEN", Message: "Get clear of drones and hazards before making repairs."}
	}
	per := catalog.Rules.Research.HullPerFerrite
	n := min(p.Cargo[catalog.ResourceFerrite], int(math.Ceil((stats.MaxHull-p.Hull)/per)))
	if n <= 0 {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "You need damage to repair, and Ferrite in your hold."}
	}
	takeGoods(p.Cargo, catalog.ResourceFerrite, n)
	p.Hull = math.Min(stats.MaxHull, p.Hull+float64(n)*per)
	w.recordLedger(context.Background(), "field_repair", moveEntries("player:"+ps.ID, "world:repairs", string(catalog.ResourceFerrite), int64(n)))
	w.pushEvent(ps, "success", fmt.Sprintf("Patched the hull with %d Ferrite.", n))
	return nil
}

// dispatchResearchLocked handles research and tuning, and reports whether head was one of them.
func (w *World) dispatchResearchLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, head string, raw json.RawMessage) (bool, *CmdError) {
	var c struct {
		ResearchID catalog.ResearchID `json:"researchId"`
		Slot       string             `json:"slot"`
		TuningID   string             `json:"tuningId"`
	}
	switch head {
	case "QUEUE_RESEARCH", "CANCEL_RESEARCH", "STUDY_RELIC", "TUNE_SHIP", "FIELD_REPAIR":
	default:
		return false, nil
	}
	if json.Unmarshal(raw, &c) != nil {
		return true, &CmdError{Code: "INVALID_INPUT", Message: "Invalid research command."}
	}
	switch head {
	case "QUEUE_RESEARCH":
		return true, w.queueResearchLocked(ps, c.ResearchID)
	case "CANCEL_RESEARCH":
		return true, w.cancelResearchLocked(ps, c.ResearchID)
	case "STUDY_RELIC":
		return true, w.studyRelicLocked(ps)
	case "TUNE_SHIP":
		return true, w.tuneShipLocked(ps, inst, c.Slot, c.TuningID)
	}
	return true, w.fieldRepairLocked(ps, inst, stats)
}
