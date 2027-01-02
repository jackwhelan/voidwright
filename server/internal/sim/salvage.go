package sim

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// What is worth staying for beside a wreck, what survives the loss of a ship, and wards in colonies.

const salvageSalt int32 = 31259

// hiddenPart settles what is hidden in the wreck of one ship, or "" for most of them.
func (w *World) hiddenPart(star catalog.StarSystemDef, dr *catalog.DroneEntity) catalog.ResourceID {
	class, parts := catalog.DroneTypes[dr.Variant].Class, catalog.DroneTypes[dr.Variant].Parts
	if dr.Hunter != nil {
		class, parts = catalog.Hunters.Class, catalog.Hunters.Parts
	}
	rng := prng.NewSeededRng(prng.HashCoords(star.Seed^prng.HashString(dr.ID), int32(w.simTime), 0, salvageSalt))
	roll, tier := rng.Next(), 0
	chances := catalog.DroneClasses[class].Chance
	for tier < len(chances) && roll >= chances[tier] {
		roll -= chances[tier]
		tier++
	}
	pick := []catalog.ResourceID{}
	for _, p := range parts {
		if catalog.PartTier(p.ID) == tier {
			pick = append(pick, slices.Repeat([]catalog.ResourceID{p.ID}, p.Weight)...)
		}
	}
	if len(pick) == 0 {
		return ""
	}
	return pick[rng.Int(0, len(pick)-1)]
}

// betterPart is the dearer of two parts. Each ship in a wreck has its own chance, but only the best part is found.
func betterPart(a, b catalog.ResourceID) catalog.ResourceID {
	if catalog.Resources[b].BasePrice > catalog.Resources[a].BasePrice {
		return b
	}
	return a
}

// hidePartLocked adds what may be found of a destroyed ship to its wreck. One that was searched is worth it again.
func (w *World) hidePartLocked(star catalog.StarSystemDef, wr *catalog.WreckEntity, dr *catalog.DroneEntity) {
	def := catalog.DroneTypes[dr.Variant]
	if !wr.Search {
		wr.Search, wr.CreatedAt = true, w.simTime
	}
	wr.Part = betterPart(wr.Part, w.hiddenPart(star, dr))
	wr.More += int(math.Ceil(float64(def.Data) * catalog.Drones.Salvage.DataShare))
}

// wrecksSeen is what players are told of wrecks, which is not what is hidden in them.
func wrecksSeen(all []catalog.WreckEntity) []catalog.WreckEntity {
	out := slices.Clone(all)
	for i := range out {
		out[i].Part = ""
	}
	return out
}

// searchWreckLocked empties a wreck as soon as a ship is beside it. Whoever stays finds more.
func (w *World) searchWreckLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, i int, dt float64) {
	p, wr, rules := &ps.Player, &inst.State.Wrecks[i], catalog.Drones.Salvage
	if math.Hypot(wr.X-p.X, wr.Y-p.Y) > 135 {
		p.SalvageSec = 0
		return
	}
	began := p.SalvageSec == 0
	if wr.Search {
		p.SalvageSec += dt
		inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "salvage", X1: p.X, Y1: p.Y, X2: wr.X, Y2: wr.Y, Color: "#f2cc8f"})
		w.raiseAmbushRiskLocked(ps, inst.State.Star, dt)
	}
	found := false
	if wr.More > 0 && p.SalvageSec >= rules.DataSec {
		if wr.Cargo == nil {
			wr.Cargo = map[catalog.ResourceID]int{}
		}
		wr.Cargo[catalog.ResourceDataCombat] += wr.More
		w.pushEvent(ps, "success", fmt.Sprintf("You get %d more Combat Data out of the wreck.", wr.More))
		wr.More, found = 0, true
	}
	done := !wr.Search || p.SalvageSec >= rules.PartSec
	if wr.Search && done {
		if wr.Part != "" {
			wr.Cargo[wr.Part]++
			w.pushEvent(ps, "success", "You find a "+catalog.Resources[wr.Part].Name+" in the wreck.")
		} else {
			w.pushEvent(ps, "info", "You have searched the whole wreck. There was no part in it.")
		}
		wr.Search, wr.Part, found = false, "", true
		if wr.Origin == "drone" {
			w.traceLocked(ps, inst.State.Star.ID, catalog.Hunters.Traces)
		}
	}
	if !began && !found {
		return
	}
	had := len(wr.Cargo) > 0
	w.transferLootLocked(ps, stats, wr.Cargo)
	if len(wr.Cargo) > 0 && (found || done) {
		w.pushEvent(ps, "warn", "Your hold is full. The rest stays in the wreck.")
	}
	if done {
		p.Order, p.SalvageSec = catalog.ShipOrder{Type: "IDLE"}, 0
		if len(wr.Cargo) == 0 {
			inst.State.Wrecks = slices.Delete(inst.State.Wrecks, i, i+1)
		}
	} else if had && len(wr.Cargo) == 0 {
		wr.CreatedAt = w.simTime // from now on it fades
	}
	if had {
		w.saveSalvageLocked(ps)
	}
}

// stopSearchLocked is for a pilot who was hit. The wreck keeps what it has, but they begin again.
func (w *World) stopSearchLocked(ps *PlayerSession) {
	p := &ps.Player
	if p.SalvageSec <= 0 {
		return
	}
	p.SalvageSec, p.Order = 0, catalog.ShipOrder{Type: "IDLE"}
	w.pushEvent(ps, "warn", "You were hit, so you stopped searching the wreck. You can start again.")
}

// fadeWrecksLocked clears away empty wrecks that nobody is searching.
func (w *World) fadeWrecksLocked(inst *SystemInstance) {
	inst.State.Wrecks = slices.DeleteFunc(inst.State.Wrecks, func(wr catalog.WreckEntity) bool {
		if len(wr.Cargo) > 0 || w.simTime-wr.CreatedAt < catalog.Drones.Salvage.FadeSec {
			return false
		}
		for _, ps := range w.pilotsAtLocked(inst.State.Star.ID) {
			if ps.Player.SalvageSec > 0 && ps.Player.Order.TargetID == wr.ID {
				return false
			}
		}
		return true
	})
}

// saveCargoLocked sends a share of the cargo of a ship that is lost to the pilot's warehouse at Cradle, but never
// relics or Hive cores. What they carry for a job is saved too: they still owe all of it, as if they had sold it.
func (w *World) saveCargoLocked(ps *PlayerSession, cargo map[catalog.ResourceID]int) {
	share := ps.bonus("cargoSaved")
	if share == 0 {
		return
	}
	units := 0
	for _, rid := range slices.Sorted(maps.Keys(cargo)) {
		n := cargo[rid] * share / 100
		if n <= 0 || rid == catalog.ResourceRelic || rid == catalog.ResourceHiveCore {
			continue
		}
		takeGoods(cargo, rid, n)
		ps.addToWarehouse(catalog.CoreHomeSystemID, rid, n)
		units += n
	}
	if units == 0 {
		return
	}
	w.pushEvent(ps, "success", fmt.Sprintf("Your Shielded Holds saved %s units of cargo. They are in your warehouse at %s.", commas(int64(units)), w.stars[catalog.CoreHomeSystemID].Name))
}

// setColonyWardLocked puts one of a pilot's spare wards into the Storm Shield of a colony, or takes it out.
func (w *World) setColonyWardLocked(ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		OutpostID string `json:"outpostId"`
		Ward      string `json:"ward"` // empty to take it out
	}
	if json.Unmarshal(raw, &c) != nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	}
	op, points := ps.outpost(c.OutpostID), catalog.Encounters.Raid.Points.Wards[c.Ward]
	switch {
	case op == nil || op.Hex == nil || c.Ward != "" && points == 0:
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
	case op.Ward == c.Ward:
		return &CmdError{Code: "INVALID_INPUT", Message: "Nothing would change."}
	case op.SystemID != ps.CurrentSystemID:
		return &CmdError{Code: "FORBIDDEN", Message: "Fly to " + op.SystemName + " to change the ward there."}
	case c.Ward != "" && planet.WardShield(op) == nil:
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("A ward needs a Storm Shield of level %d.", catalog.BuildingLevels)}
	case c.Ward != "" && ps.Player.Parts[c.Ward] < 1:
		return &CmdError{Code: "FORBIDDEN", Message: "You have no spare " + catalog.Modules[c.Ward].Name + "."}
	}
	if c.Ward != "" {
		takeSpare(&ps.Player, c.Ward)
	}
	w.takeWardLocked(ps, op)
	op.Ward = c.Ward
	syncOwned(&ps.Player)
	planet.Rebuild(op, w.surfaceLocked(w.planetLocked(op.PlanetID)))
	if c.Ward != "" {
		w.pushEvent(ps, "success", fmt.Sprintf("The %s protects %s now.", catalog.Modules[c.Ward].Name, op.PlanetName))
	}
	return nil
}

// takeWardLocked gives a colony's ward back to its owner. Whoever calls it works out the colony again.
func (w *World) takeWardLocked(ps *PlayerSession, op *catalog.OutpostState) {
	if op.Ward == "" {
		return
	}
	addSpare(&ps.Player, op.Ward)
	syncOwned(&ps.Player)
	w.pushEvent(ps, "success", fmt.Sprintf("The %s from %s is among your spare parts again.", catalog.Modules[op.Ward].Name, op.PlanetName))
	op.Ward = ""
}
