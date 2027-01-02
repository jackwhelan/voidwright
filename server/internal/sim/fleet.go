package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

var (
	minerCycleSec     = catalog.Rules.Fleet.MinerCycleSec
	minerRetrySec     = catalog.Rules.Fleet.MinerRetrySec
	haulerLoadSec     = catalog.Rules.Fleet.HaulerLoadSec
	haulerUnloadSec   = catalog.Rules.Fleet.HaulerUnloadSec
	haulerRetrySec    = catalog.Rules.Fleet.HaulerRetrySec
	escortPatrolSec   = catalog.Rules.Fleet.EscortPatrolSec
	jumpRingRadius    = catalog.Rules.Fleet.JumpRingRadius
	cycleEps          = catalog.Rules.Fleet.CycleEpsilon
	maxShipCycleIters = catalog.Rules.Fleet.MaxCyclesPerStep
)

func hashShipID(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func getAutomatedShipVisibleSystemID(ship *catalog.AutomatedShip) string {
	if ship.State == "recalled" || ship.State == fleetJoining {
		return ""
	}
	if ship.State == "parked" {
		return ship.HomeSystemID
	}
	if ship.Role == catalog.RoleMiner || ship.Role == catalog.RoleEscort {
		return ship.TargetSystemID
	}
	if ship.HomeSystemID == ship.TargetSystemID {
		return ship.HomeSystemID
	}
	if ship.State == "loading" {
		return ship.TargetSystemID
	}
	if ship.State == "unloading" || ship.State == "idle" {
		return ship.HomeSystemID
	}
	if ship.State == "transit_back" {
		if ship.CycleProgress < 0.25 {
			return ship.TargetSystemID
		}
		if ship.CycleProgress > 0.75 {
			return ship.HomeSystemID
		}
		return ""
	}
	if ship.State == "transit_out" {
		if ship.CycleProgress < 0.25 {
			return ship.HomeSystemID
		}
		if ship.CycleProgress > 0.75 {
			return ship.TargetSystemID
		}
		return ""
	}
	return ship.HomeSystemID
}

func (w *World) depositToPlayerDepotsLocked(ps *PlayerSession, sysID string, rid catalog.ResourceID, units int) int {
	if units <= 0 {
		return 0
	}
	def, ok := catalog.Resources[rid]
	if !ok {
		return 0
	}
	remaining := units

	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.SystemID != sysID || remaining <= 0 {
			continue
		}
		if op.Storage == nil {
			op.Storage = make(map[catalog.ResourceID]int)
		}
		free := math.Max(0, op.StorageCapacity-modular.ComputeStorageVolume(op.Storage))
		fit := int(math.Floor((free + 1e-9) / def.VolumePerUnit))
		if fit > remaining {
			fit = remaining
		}
		if fit > 0 {
			op.Storage[rid] += fit
			remaining -= fit
		}
	}

	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.SystemID != sysID || st.OwnerID != ps.ID || st.StorageCapacity <= 0 || remaining <= 0 {
			continue
		}
		if st.Storage == nil {
			st.Storage = make(map[catalog.ResourceID]int)
		}
		free := math.Max(0, st.StorageCapacity-modular.ComputeStorageVolume(st.Storage))
		fit := int(math.Floor((free + 1e-9) / def.VolumePerUnit))
		if fit > remaining {
			fit = remaining
		}
		if fit > 0 {
			st.Storage[rid] += fit
			remaining -= fit
			if w.store != nil {
				js, _ := json.Marshal(st.ModularStructure)
				w.saved("station", w.store.SaveSharedStructure(context.Background(), *st, string(js)))
				w.saveSoon = append(w.saveSoon, ps) // once the ship's cargo has changed too
			}
		}
	}

	return units - remaining
}

// unloadFleetShipLocked puts cargo in the player's warehouse if the system has a market,
// after filling any depots at a miner's own site. What does not fit stays aboard.
func (w *World) unloadFleetShipLocked(ps *PlayerSession, ship *catalog.AutomatedShip, sysID string) {
	market := w.hasSystemMarket(ps, sysID)
	for _, rid := range catalog.ResourceOrder {
		qty := ship.Cargo[rid]
		if qty <= 0 {
			continue
		}
		moved := 0
		if ship.Role == catalog.RoleMiner || !market {
			moved = w.depositToPlayerDepotsLocked(ps, sysID, rid, qty)
		}
		if market {
			moved += ps.fillWarehouse(sysID, rid, qty-moved)
		}
		ship.TotalUnitsMoved += moved
		takeGoods(ship.Cargo, rid, moved)
	}
	if ship.Cargo[ship.ResourceID] <= 0 {
		delete(ship.Cargo, ship.ResourceID)
	}
}

func (w *World) isRelayLinkedLocked(playerID, sysA, sysB string) bool {
	if sysA == sysB {
		return false
	}
	// The same as relayEndsLocked, for two systems only: AI haulers ask this thousands of times a second.
	reachA, reachB := -1.0, -1.0
	any := false
	relay := func(system string, reach float64) {
		any = true
		if system == sysA {
			reachA = math.Max(reachA, reach)
		} else if system == sysB {
			reachB = math.Max(reachB, reach)
		}
	}
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.HasJumpRelay && w.mayUseLocked(st, playerID) {
			relay(st.SystemID, relayReach(st))
		}
	}
	for id, r := range w.landmarkState.Relays {
		if r.Done {
			relay(id, catalog.Landmarks.Relay.RangeLY)
		}
	}
	if any {
		relay(catalog.CoreHomeSystemID, math.Inf(1))
	}
	return reachA >= 0 && reachB >= 0 && starDist(w.stars[sysA], w.stars[sysB]) <= math.Min(reachA, reachB)
}

// stepPlayerFleetMacroLocked advances Tier-2 unobserved AI fleet cycles for a single player in deterministic role order.
func (w *World) stepPlayerFleetMacroLocked(ps *PlayerSession, dt, refineBonus float64, paid bool) {
	if dt <= 0 || len(ps.FleetShips) == 0 {
		return
	}
	w.trimWingLocked(ps)
	roles := [3]catalog.AutomatedShipRole{catalog.RoleMiner, catalog.RoleHauler, catalog.RoleEscort}
	for _, role := range roles {
		for i := range ps.FleetShips {
			ship := &ps.FleetShips[i]
			// A recalled ship still gets home when its upkeep cannot be paid.
			if ship.Role == role && (paid || ship.State == "recalled") {
				repairEscort(ship, dt)
				if work := workCaptain(ps, ship, dt); work > 0 {
					w.stepAutomatedShipMacroLocked(ps, ship, work, refineBonus)
				}
			}
		}
	}
}

// legSecondsLocked is how long an AI ship takes from one system to another.
func (w *World) legSecondsLocked(ps *PlayerSession, ship *catalog.AutomatedShip, a, b catalog.StarSystemDef) float64 {
	r, relayMult := catalog.Rules.Fleet, 1.0
	if w.isRelayLinkedLocked(ps.ID, a.ID, b.ID) {
		relayMult = r.HaulerRelayMult
	}
	return math.Max(r.HaulerLegMinSec, math.Round((r.HaulerLegBaseSec+starDist(a, b)*r.HaulerLegPerLYSec)*relayMult*ps.effect("haulTime")*(1-ps.captainOf(ship.ID).Strong(catalog.StrengthQuick))))
}

// isRecalled reports whether an AI ship is out of work: on its way home for good, or waiting there.
func isRecalled(ship *catalog.AutomatedShip) bool {
	return ship.State == "recalled" || ship.State == "parked"
}

// legLeft is what is left of the trip an AI ship is on, in seconds.
func legLeft(ship *catalog.AutomatedShip) float64 {
	switch {
	case ship.State == "transit_back", ship.State == "transit_out", ship.State == "recalled",
		ship.Role == catalog.RoleMiner && ship.State == "unloading":
		return math.Max(0, (1-ship.CycleProgress)*ship.CycleDuration)
	}
	return 0
}

// recallLocked calls an AI ship off its job. It finishes the trip it is on, flies home with its
// cargo and waits there.
func (w *World) recallLocked(ps *PlayerSession, ship *catalog.AutomatedShip) {
	away := ship.Role != catalog.RoleHauler || ship.State == "transit_out" || ship.State == "loading"
	left := legLeft(ship)
	if away && ship.HomeSystemID != ship.TargetSystemID {
		left += w.legSecondsLocked(ps, ship, w.stars[ship.TargetSystemID], w.stars[ship.HomeSystemID])
	}
	ship.State, ship.CycleProgress, ship.CycleDuration = "parked", 0, left
	if left > 0 {
		ship.State = "recalled"
	}
}

// rerouteLocked sends an AI ship on from wherever its last job left it, so that a new job never
// moves its cargo at once or skips an empty trip. A ship under way finishes that leg first.
func (w *World) rerouteLocked(ps *PlayerSession, ship *catalog.AutomatedShip, homeID, targetID string) {
	laden, left := modular.ComputeStorageVolume(ship.Cargo) > 0, legLeft(ship)
	at, to, state := ship.HomeSystemID, homeID, "transit_back"
	switch ship.Role {
	case catalog.RoleEscort:
		ship.State, ship.CycleProgress, ship.CycleDuration = "patrolling", 0, escortPatrolSec
		return
	case catalog.RoleMiner:
		if isRecalled(ship) { // it flies out, empty or not
			if ship.State == "parked" && at == targetID {
				ship.State, ship.CycleProgress = "mining", 0
				return
			}
			to, state = targetID, "unloading"
			break
		}
		if !laden || (ship.State != "unloading" && ship.TargetSystemID == targetID) {
			ship.State, ship.CycleProgress = "mining", 0
			return
		}
		at, to, state = ship.TargetSystemID, targetID, "unloading"
	case catalog.RoleHauler:
		if ship.State == "transit_out" || ship.State == "loading" {
			at = ship.TargetSystemID
		}
		if !laden {
			to, state = targetID, "transit_out"
		}
	}
	if at != to {
		left += w.legSecondsLocked(ps, ship, w.stars[at], w.stars[to])
	} else if left == 0 { // it is there already
		state, left = "loading", haulerLoadSec
		if laden {
			state, left = "unloading", haulerUnloadSec
		}
	}
	ship.State, ship.CycleProgress, ship.CycleDuration = state, 0, left
}

// retargetMinerLocked gives a miner the dearest ore in its system if what it was sent for is not
// there, as happened to some when ore was spread out.
func (w *World) retargetMinerLocked(ps *PlayerSession, ship *catalog.AutomatedShip, star catalog.StarSystemDef) {
	if w.reserveLocked(star.ID, ship.ResourceID) != nil {
		return
	}
	old := ship.ResourceID
	ship.ResourceID = universe.OresIn(star)[0]
	w.pushEvent(ps, "warn", fmt.Sprintf("%s found no %s in %s, and digs %s there instead.",
		ship.Name, catalog.Resources[old].Name, star.Name, catalog.Resources[ship.ResourceID].Name))
}

func (w *World) stepAutomatedShipMacroLocked(ps *PlayerSession, ship *catalog.AutomatedShip, dt, refineBonus float64) {
	if math.IsNaN(ship.CycleProgress) || math.IsInf(ship.CycleProgress, 0) || ship.CycleProgress < 0 {
		ship.CycleProgress = 0
	}
	if ship.Cargo == nil {
		ship.Cargo = make(map[catalog.ResourceID]int)
	}

	starA, okA := w.stars[ship.HomeSystemID]
	starB, okB := w.stars[ship.TargetSystemID]
	if !okA || !okB {
		ship.State = "idle"
		ship.CycleProgress = 0
		return
	}

	switch ship.State {
	case "parked":
		return
	case "recalled":
		ps.Dirty = true
		if left := legLeft(ship) - dt; left > cycleEps {
			ship.CycleProgress = 1 - left/ship.CycleDuration
			return
		}
		ship.State, ship.CycleProgress = "parked", 0
		w.pushEvent(ps, "info", fmt.Sprintf("%s is home at %s and waits there for you.", ship.Name, starA.Name))
		return
	}

	remainingDt := dt
	iters := 0
	ps.Dirty = true

	switch ship.Role {
	case catalog.RoleMiner:
		w.retargetMinerLocked(ps, ship, starB)
		if !catalog.IsResourceMineableInSecurity(ship.ResourceID, starB.Security) {
			ship.State = "idle"
			ship.CycleProgress = 0
			return
		}
		if ship.State != "mining" && ship.State != "unloading" {
			ship.State = "mining"
			ship.CycleDuration = minerCycleSec
			ship.CycleProgress = 0
		}
		for remainingDt > cycleEps && iters < maxShipCycleIters {
			iters++
			if ship.State == "mining" {
				ship.CycleDuration = minerCycleSec // some old saves hold a shorter one
				phaseSec := minerCycleSec / math.Max(0.1, refineBonus*(1+ps.captainOf(ship.ID).Strong(catalog.StrengthQuick)))
				timeToFinish := math.Max(0, (1-ship.CycleProgress)*phaseSec)
				if remainingDt+cycleEps < timeToFinish {
					ship.CycleProgress = math.Min(1, ship.CycleProgress+remainingDt/phaseSec)
					remainingDt = 0
					break
				}
				remainingDt = math.Max(0, remainingDt-timeToFinish)
				ship.CycleProgress = 0

				res := catalog.Resources[ship.ResourceID]
				if res.VolumePerUnit <= 0 {
					break
				}
				free := math.Max(0, ship.CargoCapacity-modular.ComputeStorageVolume(ship.Cargo))
				units := min(max(1, int(math.Floor(ship.CargoCapacity*catalog.Rules.Fleet.MinerBatchShare/res.VolumePerUnit))),
					int(math.Floor((free+1e-9)/res.VolumePerUnit)))
				if reserve := w.reserveLocked(starB.ID, ship.ResourceID); reserve != nil {
					units = min(units, int(math.Floor(reserve.Left)))
					reserve.Left -= float64(units)
				} else {
					units = 0
				}
				ship.Cargo[ship.ResourceID] += units
				w.unloadFleetShipLocked(ps, ship, starB.ID)
				if ship.CargoCapacity-modular.ComputeStorageVolume(ship.Cargo) < res.VolumePerUnit {
					ship.State = "unloading"
					ship.CycleDuration = minerRetrySec
				}
			} else {
				phaseSec := ship.CycleDuration
				if phaseSec < 3 || math.IsNaN(phaseSec) || math.IsInf(phaseSec, 0) {
					phaseSec = minerRetrySec
				}
				timeToFinish := math.Max(0, (1-ship.CycleProgress)*phaseSec)
				if remainingDt+cycleEps < timeToFinish {
					ship.CycleProgress = math.Min(1, ship.CycleProgress+remainingDt/phaseSec)
					remainingDt = 0
					break
				}
				remainingDt = math.Max(0, remainingDt-timeToFinish)
				ship.CycleProgress = 0

				w.unloadFleetShipLocked(ps, ship, starB.ID)
				res := catalog.Resources[ship.ResourceID]
				freeHold := math.Max(0, ship.CargoCapacity-modular.ComputeStorageVolume(ship.Cargo))
				if res.VolumePerUnit > 0 && freeHold >= res.VolumePerUnit {
					ship.State = "mining"
					ship.CycleDuration = minerCycleSec
				} else {
					ship.CycleDuration = minerRetrySec
					ship.CycleProgress = math.Mod(remainingDt, minerRetrySec) / minerRetrySec
					remainingDt = 0
					break
				}
			}
		}

	case catalog.RoleHauler:
		legSeconds := w.legSecondsLocked(ps, ship, starA, starB)

		if ship.State == "idle" || ship.State == "mining" || ship.State == "patrolling" {
			ship.State = "loading"
			ship.CycleDuration = haulerLoadSec
			ship.CycleProgress = 0
		}

		for remainingDt > cycleEps && iters < maxShipCycleIters {
			iters++
			minDur := 3.0
			if ship.State == "transit_back" || ship.State == "transit_out" {
				minDur = catalog.Rules.Fleet.HaulerLegMinSec
			}
			phaseSec := ship.CycleDuration
			if phaseSec < minDur || math.IsNaN(phaseSec) || math.IsInf(phaseSec, 0) {
				phaseSec = minDur
			}
			timeToFinish := math.Max(0, (1-ship.CycleProgress)*phaseSec)
			if remainingDt+cycleEps < timeToFinish {
				ship.CycleProgress = math.Min(1, ship.CycleProgress+remainingDt/phaseSec)
				remainingDt = 0
				break
			}
			remainingDt = math.Max(0, remainingDt-timeToFinish)
			ship.CycleProgress = 0

			switch ship.State {
			case "loading":
				if starA.ID == starB.ID && !w.hasSystemMarket(ps, starA.ID) {
					ship.CycleDuration = haulerRetrySec
					ship.CycleProgress = math.Mod(remainingDt, haulerRetrySec) / haulerRetrySec
					remainingDt = 0
					break
				}
				freeVol := math.Max(0, ship.CargoCapacity-modular.ComputeStorageVolume(ship.Cargo))
				pullFromStorage := func(storage map[catalog.ResourceID]int) bool {
					modified := false
					order := make([]catalog.ResourceID, 0, len(catalog.ResourceOrder))
					if !catalog.Resources[ship.ResourceID].Keep {
						order = append(order, ship.ResourceID)
					}
					for _, rid := range catalog.ResourceOrder {
						if rid != ship.ResourceID && !catalog.Resources[rid].Keep {
							order = append(order, rid)
						}
					}
					for _, rid := range order {
						avail := storage[rid]
						if avail <= 0 {
							continue
						}
						unitVol := catalog.Resources[rid].VolumePerUnit
						if unitVol <= 0 {
							continue
						}
						take := int(math.Floor((freeVol + 1e-9) / unitVol))
						if take > avail {
							take = avail
						}
						if take > 0 {
							storage[rid] -= take
							if storage[rid] <= 0 {
								delete(storage, rid)
							}
							ship.Cargo[rid] += take
							freeVol -= float64(take) * unitVol
							modified = true
						}
					}
					return modified
				}

				for i := range ps.Outposts {
					if ps.Outposts[i].SystemID == starB.ID && ps.Outposts[i].Storage != nil {
						pullFromStorage(ps.Outposts[i].Storage)
					}
				}
				for i := range w.sharedStructures {
					st := &w.sharedStructures[i]
					if st.SystemID == starB.ID && st.OwnerID == ps.ID && st.StorageCapacity > 0 && st.Storage != nil {
						if pullFromStorage(st.Storage) && w.store != nil {
							js, _ := json.Marshal(st.ModularStructure)
							w.saved("station", w.store.SaveSharedStructure(context.Background(), *st, string(js)))
							w.saveSoon = append(w.saveSoon, ps)
						}
					}
				}

				if starA.ID != starB.ID && len(ps.Warehouses[starB.ID]) > 0 && pullFromStorage(ps.Warehouses[starB.ID]) && len(ps.Warehouses[starB.ID]) == 0 {
					delete(ps.Warehouses, starB.ID)
				}

				if modular.ComputeStorageVolume(ship.Cargo) > 0 {
					ship.State = "transit_back"
					ship.CycleDuration = legSeconds
				} else {
					ship.State = "loading"
					ship.CycleDuration = haulerRetrySec
					ship.CycleProgress = math.Mod(remainingDt, haulerRetrySec) / haulerRetrySec
					remainingDt = 0
					break
				}
			case "transit_back":
				ship.State = "unloading"
				ship.CycleDuration = haulerUnloadSec
			case "unloading":
				if starA.ID != starB.ID || w.hasSystemMarket(ps, starA.ID) {
					w.unloadFleetShipLocked(ps, ship, starA.ID)
				}
				if modular.ComputeStorageVolume(ship.Cargo) <= 0 {
					ship.State = "transit_out"
					ship.CycleDuration = legSeconds
				} else {
					ship.State = "unloading"
					ship.CycleDuration = haulerRetrySec
					ship.CycleProgress = math.Mod(remainingDt, haulerRetrySec) / haulerRetrySec
					remainingDt = 0
					break
				}
			case "transit_out":
				ship.State = "loading"
				ship.CycleDuration = haulerLoadSec
			}
		}

	case catalog.RoleEscort:
		if withPilot(ship) {
			w.stepWingLocked(ps, ship, dt)
			return
		}
		if ship.State != "patrolling" {
			ship.State = "patrolling"
			ship.CycleDuration = escortPatrolSec
			ship.CycleProgress = 0
		}
		for remainingDt > cycleEps && iters < maxShipCycleIters {
			iters++
			phaseSec := ship.CycleDuration
			if phaseSec < 15 || math.IsNaN(phaseSec) || math.IsInf(phaseSec, 0) {
				phaseSec = escortPatrolSec
			}
			timeToFinish := math.Max(0, (1-ship.CycleProgress)*phaseSec)
			if remainingDt+cycleEps < timeToFinish {
				ship.CycleProgress = math.Min(1, ship.CycleProgress+remainingDt/phaseSec)
				remainingDt = 0
				break
			}
			remainingDt = math.Max(0, remainingDt-timeToFinish)
			ship.CycleProgress = 0
		}
	}
}

// fleetsSeenLocked lists the pilots with AI ships to be seen in each system somebody is in. It goes
// through all AI ships once, as there can be many thousands.
func (w *World) fleetsSeenLocked(active map[string]bool) map[string][]*PlayerSession {
	seen := make(map[string][]*PlayerSession)
	for _, ps := range w.players {
		for i := range ps.FleetShips {
			if at := getAutomatedShipVisibleSystemID(&ps.FleetShips[i]); active[at] {
				if list := seen[at]; len(list) == 0 || list[len(list)-1] != ps {
					seen[at] = append(list, ps)
				}
			}
		}
	}
	return seen
}

func (w *World) stepActiveSystemFleetLocked(inst *SystemInstance, pilots []*PlayerSession, dt float64) {
	if dt <= 0 {
		return
	}
	sys := &inst.State
	activeStar := sys.Star
	escortDef := catalog.FleetShipDefs[catalog.RoleEscort]

	stations := make(map[string][]*catalog.SharedModularStructure) // here, by owner
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.SystemID == activeStar.ID {
			stations[st.OwnerID] = append(stations[st.OwnerID], st)
		}
	}

	for _, ps := range pilots {
		findDepotAnchor := func() (float64, float64) {
			for _, st := range stations[ps.ID] {
				if st.HasMarket || st.StorageCapacity > 0 {
					return st.X, st.Y
				}
			}
			for _, op := range ps.Outposts {
				if op.SystemID == activeStar.ID {
					for _, pl := range sys.Planets {
						if pl.ID == op.PlanetID {
							return math.Cos(pl.OrbitAngle) * pl.OrbitRadius, math.Sin(pl.OrbitAngle) * pl.OrbitRadius
						}
					}
				}
			}
			if len(sys.Stations) > 0 {
				return sys.Stations[0].X, sys.Stations[0].Y
			}
			return 220, 0
		}

		findStationAnchor := func() (float64, float64) {
			if len(sys.Stations) > 0 {
				return sys.Stations[0].X, sys.Stations[0].Y
			}
			for _, st := range stations[ps.ID] {
				if st.HasMarket {
					return st.X, st.Y
				}
			}
			if own := stations[ps.ID]; len(own) > 0 {
				return own[0].X, own[0].Y
			}
			return findDepotAnchor()
		}

		depotX, depotY := findDepotAnchor()
		stationX, stationY := findStationAnchor()
		wing := 0
		for i := range ps.FleetShips {
			ship := &ps.FleetShips[i]
			if getAutomatedShipVisibleSystemID(ship) != activeStar.ID {
				continue
			}
			if ship.State == fleetWing {
				if ps.Online && ps.CurrentSystemID == activeStar.ID {
					w.flyWingLocked(inst, ps, ship, wing, dt)
					wing++
				}
				continue
			}
			seed := hashShipID(ship.ID)
			basePhase := (float64(seed%1000) / 1000.0) * math.Pi * 2

			moveLerp := func(ax, ay, bx, by, rawT float64) {
				t := clamp(rawT, 0, 1)
				ship.X = ax + (bx-ax)*t
				ship.Y = ay + (by-ay)*t
				if math.Hypot(bx-ax, by-ay) > 1e-3 {
					ship.Angle = math.Atan2(by-ay, bx-ax)
				} else {
					ship.Angle = basePhase
				}
			}

			if ship.State == "parked" {
				a := basePhase + w.simTime*0.55
				ship.X, ship.Y = stationX+math.Cos(a)*54, stationY+math.Sin(a)*54
				ship.Angle = normalizeAngle(a + math.Pi/2)
				continue
			}

			switch ship.Role {
			case catalog.RoleMiner:
				var targetAst *catalog.AsteroidNode
				matching, others := make([]int, 0), make([]int, 0)
				for idx := range sys.Asteroids {
					if id := sys.Asteroids[idx].ResourceID; id == ship.ResourceID {
						matching = append(matching, idx)
					} else if !catalog.Resources[id].Hidden { // a ship circling one would give it away to its owner
						others = append(others, idx)
					}
				}
				if len(matching) == 0 {
					matching = others
				}
				if len(matching) > 0 {
					targetAst = &sys.Asteroids[matching[int(seed)%len(matching)]]
				}

				anchorX, anchorY := depotX, depotY
				orbitR := 64.0
				if targetAst != nil {
					anchorX, anchorY = targetAst.X, targetAst.Y
					orbitR = targetAst.Radius + 38
				}
				orbitAngle := basePhase + w.simTime*0.72
				tx := anchorX + math.Cos(orbitAngle)*orbitR
				ty := anchorY + math.Sin(orbitAngle)*orbitR
				prevX, prevY := ship.X, ship.Y

				if ship.X == 0 && ship.Y == 0 {
					ship.X = tx
					ship.Y = ty
					ship.Angle = normalizeAngle(orbitAngle + math.Pi/2)
				} else {
					alpha := math.Min(1, dt*4.0)
					ship.X += (tx - ship.X) * alpha
					ship.Y += (ty - ship.Y) * alpha
					if math.Hypot(tx-prevX, ty-prevY) > 12 {
						ship.Angle = math.Atan2(ship.Y-prevY, ship.X-prevX)
					} else {
						ship.Angle = normalizeAngle(orbitAngle + math.Pi/2)
					}
				}

				if ship.State == "mining" && targetAst != nil && math.Hypot(targetAst.X-ship.X, targetAst.Y-ship.Y) <= 120 {
					sys.Beams = append(sys.Beams, catalog.BeamEffect{
						Kind:  "mining",
						X1:    ship.X,
						Y1:    ship.Y,
						X2:    targetAst.X,
						Y2:    targetAst.Y,
						Color: catalog.Resources[ship.ResourceID].Color,
					})
				}

			case catalog.RoleHauler:
				orbitAt := func(ax, ay, r float64) {
					a := basePhase + w.simTime*0.55
					ship.X = ax + math.Cos(a)*r
					ship.Y = ay + math.Sin(a)*r
					ship.Angle = normalizeAngle(a + math.Pi/2)
				}
				if ship.HomeSystemID == ship.TargetSystemID {
					switch ship.State {
					case "loading":
						orbitAt(depotX, depotY, 44)
					case "transit_back":
						moveLerp(depotX, depotY, stationX, stationY, ship.CycleProgress)
					case "transit_out":
						moveLerp(stationX, stationY, depotX, depotY, ship.CycleProgress)
					default:
						orbitAt(stationX, stationY, 52)
					}
				} else {
					inTarget := activeStar.ID == ship.TargetSystemID
					otherID := ship.TargetSystemID
					if inTarget {
						otherID = ship.HomeSystemID
					}
					ringAngle := basePhase
					if otherStar, ok := w.stars[otherID]; ok && (otherStar.X != activeStar.X || otherStar.Y != activeStar.Y) {
						ringAngle = math.Atan2(otherStar.Y-activeStar.Y, otherStar.X-activeStar.X)
					}
					rx := math.Cos(ringAngle) * jumpRingRadius * universe.SystemScale(activeStar)
					ry := math.Sin(ringAngle) * jumpRingRadius * universe.SystemScale(activeStar)
					if inTarget {
						switch ship.State {
						case "loading":
							orbitAt(depotX, depotY, 48)
						case "transit_back":
							moveLerp(depotX, depotY, rx, ry, ship.CycleProgress/0.25)
						case "transit_out":
							moveLerp(rx, ry, depotX, depotY, (ship.CycleProgress-0.75)/0.25)
						}
					} else {
						switch ship.State {
						case "transit_back":
							moveLerp(rx, ry, stationX, stationY, (ship.CycleProgress-0.75)/0.25)
						case "transit_out":
							moveLerp(stationX, stationY, rx, ry, ship.CycleProgress/0.25)
						default:
							orbitAt(stationX, stationY, 54)
						}
					}
				}

			case catalog.RoleEscort:
				anchorX, anchorY := 0.0, 0.0
				foundAnchor := false
				if own := stations[ps.ID]; len(own) > 0 {
					anchorX, anchorY, foundAnchor = own[0].X, own[0].Y, true
				}
				if !foundAnchor {
					for _, op := range ps.Outposts {
						if op.SystemID == activeStar.ID {
							for _, pl := range sys.Planets {
								if pl.ID == op.PlanetID {
									anchorX = math.Cos(pl.OrbitAngle) * pl.OrbitRadius
									anchorY = math.Sin(pl.OrbitAngle) * pl.OrbitRadius
									foundAnchor = true
									break
								}
							}
						}
						if foundAnchor {
							break
						}
					}
				}
				if !foundAnchor && len(sys.Stations) > 0 {
					anchorX, anchorY = sys.Stations[0].X, sys.Stations[0].Y
					foundAnchor = true
				}
				if !foundAnchor && ps.CurrentSystemID == activeStar.ID {
					anchorX, anchorY = ps.Player.X, ps.Player.Y
				} else if !foundAnchor {
					anchorX = 220
				}

				if ship.X == 0 && ship.Y == 0 {
					ship.X = anchorX + math.Cos(basePhase)*95
					ship.Y = anchorY + math.Sin(basePhase)*95
					ship.Angle = normalizeAngle(basePhase + math.Pi/2)
				}

				targetIdx := -1
				bestDist := math.MaxFloat64
				for idx := range sys.Drones {
					dr := &sys.Drones[idx]
					if dr.Hull <= 0 || dr.Covered || dr.Sealed {
						continue
					}
					dAnchor := math.Hypot(dr.X-anchorX, dr.Y-anchorY)
					dShip := math.Hypot(dr.X-ship.X, dr.Y-ship.Y)
					if (dAnchor <= 750 || dShip <= 450) && dShip < bestDist {
						bestDist = dShip
						targetIdx = idx
					}
				}

				if targetIdx >= 0 {
					dr := &sys.Drones[targetIdx]
					dx, dy := dr.X-ship.X, dr.Y-ship.Y
					dist := math.Max(1, math.Hypot(dx, dy))
					ux, uy := dx/dist, dy/dist
					standoff := 175.0
					if dist > standoff+15 {
						stepLen := math.Min(dist-standoff, escortDef.Speed*dt)
						ship.X += ux * stepLen
						ship.Y += uy * stepLen
					} else if dist < standoff-25 {
						stepLen := math.Min(standoff-dist, escortDef.Speed*0.6*dt)
						ship.X -= ux * stepLen
						ship.Y -= uy * stepLen
					} else {
						ship.X += -uy * 35 * dt
						ship.Y += ux * 35 * dt
					}
					ship.Angle = math.Atan2(dr.Y-ship.Y, dr.X-ship.X)

					if dist <= escortDef.WeaponRange {
						damageDrone(sys.Drones, dr, escortDef.WeaponDPS*dt, 1, 1, catalog.Rules.Combat.TurretPierce)
						sys.Beams = append(sys.Beams, catalog.BeamEffect{
							Kind:  "laser",
							X1:    ship.X,
							Y1:    ship.Y,
							X2:    dr.X,
							Y2:    dr.Y,
							Color: "#4cc9c0",
						})
						if dr.Hull <= 0 {
							ship.TotalUnitsMoved++
							ps.Dirty = true
							w.pushEvent(ps, "success", fmt.Sprintf("%s neutralized %s.", ship.Name, dr.Name))
							w.destroyDroneLocked(inst, targetIdx, ps)
						}
					}
				} else {
					patrolR := 95.0 + float64(seed%3)*18.0
					orbitAngle := basePhase + w.simTime*0.95
					tx := anchorX + math.Cos(orbitAngle)*patrolR
					ty := anchorY + math.Sin(orbitAngle)*patrolR
					dx, dy := tx-ship.X, ty-ship.Y
					d := math.Hypot(dx, dy)
					maxMove := escortDef.Speed * dt
					if d <= maxMove || d < 1e-3 {
						ship.X = tx
						ship.Y = ty
						ship.Angle = normalizeAngle(orbitAngle + math.Pi/2)
					} else {
						ship.X += (dx / d) * maxMove
						ship.Y += (dy / d) * maxMove
						ship.Angle = math.Atan2(dy, dx)
					}
				}
			}
		}
	}
}
