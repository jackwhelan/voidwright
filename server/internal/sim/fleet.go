package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	minerCycleSec     = 22.0
	minerRetrySec     = 8.0
	haulerLoadSec     = 4.0
	haulerUnloadSec   = 4.0
	haulerRetrySec    = 8.0
	escortPatrolSec   = 45.0
	jumpRingRadius    = 900.0
	cycleEps          = 1e-6
	maxShipCycleIters = 16
)

func hashShipID(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func getAutomatedShipVisibleSystemID(ship catalog.AutomatedShip) string {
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
				_ = w.store.SaveSharedStructure(context.Background(), *st, string(js))
			}
		}
	}

	return units - remaining
}

func (w *World) applyMarketImpactLocked(sysID string, rid catalog.ResourceID, soldUnits int) {
	if soldUnits <= 0 {
		return
	}
	_ = w.getMarketQuotesLocked(sysID)
	mm := w.markets[sysID]
	drop := math.Min(0.18, float64(soldUnits)*0.0025)
	mm[rid] = catalog.ClampMarketMultiplier(mm[rid] - drop)
}

func (w *World) isRelayLinkedLocked(playerID, sysA, sysB string) bool {
	if sysA == sysB {
		return false
	}
	_, relaySys := w.relayLinksLocked(playerID)
	return relaySys[sysA] && relaySys[sysB]
}

// stepPlayerFleetMacroLocked advances Tier-2 unobserved AI fleet cycles for a single player in deterministic role order.
func (w *World) stepPlayerFleetMacroLocked(ps *PlayerSession, dt, refineBonus float64) {
	if dt <= 0 || len(ps.FleetShips) == 0 {
		return
	}
	roles := [3]catalog.AutomatedShipRole{catalog.RoleMiner, catalog.RoleHauler, catalog.RoleEscort}
	for _, role := range roles {
		for i := range ps.FleetShips {
			ship := &ps.FleetShips[i]
			if ship.Role == role {
				w.stepAutomatedShipMacroLocked(ps, ship, dt, refineBonus)
			}
		}
	}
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

	remainingDt := dt
	iters := 0
	ps.Dirty = true

	switch ship.Role {
	case catalog.RoleMiner:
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
				baseDur := ship.CycleDuration
				if baseDur <= 0 || math.IsNaN(baseDur) || math.IsInf(baseDur, 0) {
					baseDur = minerCycleSec
				}
				if baseDur < 8 {
					baseDur = 8
				}
				phaseSec := baseDur / math.Max(0.1, refineBonus)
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
				batchUnits := int(math.Floor((ship.CargoCapacity * 0.45) / res.VolumePerUnit))
				if batchUnits < 4 {
					batchUnits = 4
				}
				held := ship.Cargo[ship.ResourceID]
				delete(ship.Cargo, ship.ResourceID)
				totalUnits := held + batchUnits

				deposited := w.depositToPlayerDepotsLocked(ps, starB.ID, ship.ResourceID, totalUnits)
				ship.TotalUnitsMoved += deposited
				leftover := totalUnits - deposited

				if leftover > 0 && w.hasSystemMarket(ps, starB.ID) {
					quotes := w.getMarketQuotesLocked(starB.ID)
					revenue := int64(math.Round(float64(leftover) * float64(quotes[ship.ResourceID].SellPrice) * 0.85))
					ship.TotalUnitsMoved += leftover
					ship.TotalCreditsGenerated += revenue
					ps.Player.Credits += revenue
					ps.StatsTracker.TotalCreditsEarned += revenue
					if revenue > 0 {
						w.recordLedger(context.Background(), "fleet_miner_sell", []store.LedgerEntry{
							{Account: "npc:exchange", Asset: "credits", Debit: revenue},
							{Account: "player:" + ps.ID, Asset: "credits", Credit: revenue},
						})
					}
					w.applyMarketImpactLocked(starB.ID, ship.ResourceID, leftover)
					w.pushEvent(ps, "info", fmt.Sprintf("%s sold %d %s in %s (+%d cr).", ship.Name, leftover, res.ShortName, starB.Name, revenue))
					leftover = 0
				}

				if leftover > 0 {
					freeHold := math.Max(0, ship.CargoCapacity-modular.ComputeStorageVolume(ship.Cargo))
					keep := int(math.Floor((freeHold + 1e-9) / res.VolumePerUnit))
					if keep > leftover {
						keep = leftover
					}
					if keep > 0 {
						ship.Cargo[ship.ResourceID] = keep
					}
					remainingHold := math.Max(0, ship.CargoCapacity-modular.ComputeStorageVolume(ship.Cargo))
					if keep < leftover || remainingHold < res.VolumePerUnit {
						ship.State = "unloading"
						ship.CycleDuration = minerRetrySec
					}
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

				for _, rid := range catalog.ResourceOrder {
					qty := ship.Cargo[rid]
					if qty <= 0 {
						continue
					}
					deposited := w.depositToPlayerDepotsLocked(ps, starB.ID, rid, qty)
					ship.TotalUnitsMoved += deposited
					left := qty - deposited
					if left > 0 && w.hasSystemMarket(ps, starB.ID) {
						quotes := w.getMarketQuotesLocked(starB.ID)
						revenue := int64(math.Round(float64(left) * float64(quotes[rid].SellPrice) * 0.85))
						ship.TotalUnitsMoved += left
						ship.TotalCreditsGenerated += revenue
						ps.Player.Credits += revenue
						ps.StatsTracker.TotalCreditsEarned += revenue
						if revenue > 0 {
							w.recordLedger(context.Background(), "fleet_miner_sell", []store.LedgerEntry{
								{Account: "npc:exchange", Asset: "credits", Debit: revenue},
								{Account: "player:" + ps.ID, Asset: "credits", Credit: revenue},
							})
						}
						w.applyMarketImpactLocked(starB.ID, rid, left)
						left = 0
					}
					if left > 0 {
						ship.Cargo[rid] = left
					} else {
						delete(ship.Cargo, rid)
					}
				}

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
		distLY := math.Hypot(starA.X-starB.X, starA.Y-starB.Y)
		relayMult := 1.0
		if w.isRelayLinkedLocked(ps.ID, starA.ID, starB.ID) {
			relayMult = 0.35
		}
		legSeconds := math.Max(10, math.Round((8+distLY*1.15)*relayMult))

		if ship.State == "idle" || ship.State == "mining" || ship.State == "patrolling" {
			ship.State = "loading"
			ship.CycleDuration = haulerLoadSec
			ship.CycleProgress = 0
		}

		for remainingDt > cycleEps && iters < maxShipCycleIters {
			iters++
			minDur := 3.0
			if ship.State == "transit_back" || ship.State == "transit_out" {
				minDur = 10.0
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
					if ship.ResourceID != catalog.ResourceRelic {
						order = append(order, ship.ResourceID)
					}
					for _, rid := range catalog.ResourceOrder {
						if rid != ship.ResourceID && rid != catalog.ResourceRelic {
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
							_ = w.store.SaveSharedStructure(context.Background(), *st, string(js))
						}
					}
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
				if w.hasSystemMarket(ps, starA.ID) {
					quotes := w.getMarketQuotesLocked(starA.ID)
					var earned int64
					units := 0
					for _, rid := range catalog.ResourceOrder {
						qty := ship.Cargo[rid]
						if qty <= 0 || rid == catalog.ResourceRelic {
							continue
						}
						earned += int64(qty) * quotes[rid].SellPrice
						units += qty
						w.applyMarketImpactLocked(starA.ID, rid, qty)
						delete(ship.Cargo, rid)
					}
					if earned > 0 {
						ship.TotalCreditsGenerated += earned
						ship.TotalUnitsMoved += units
						ps.Player.Credits += earned
						ps.StatsTracker.TotalCreditsEarned += earned
						w.recordLedger(context.Background(), "fleet_hauler_sell", []store.LedgerEntry{
							{Account: "npc:exchange", Asset: "credits", Debit: earned},
							{Account: "player:" + ps.ID, Asset: "credits", Credit: earned},
						})
						w.pushEvent(ps, "success", fmt.Sprintf("%s delivered %d cargo to %s (+%d cr).", ship.Name, units, starA.Name, earned))
					}
					ship.State = "transit_out"
					ship.CycleDuration = legSeconds
				} else {
					if starA.ID != starB.ID {
						for _, rid := range catalog.ResourceOrder {
							qty := ship.Cargo[rid]
							if qty <= 0 {
								continue
							}
							deposited := w.depositToPlayerDepotsLocked(ps, starA.ID, rid, qty)
							ship.TotalUnitsMoved += deposited
							left := qty - deposited
							if left > 0 {
								ship.Cargo[rid] = left
							} else {
								delete(ship.Cargo, rid)
							}
						}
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
				}
			case "transit_out":
				ship.State = "loading"
				ship.CycleDuration = haulerLoadSec
			}
		}

	case catalog.RoleEscort:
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

			var bounty int64
			if starB.Security == catalog.SecurityFrontier {
				bounty = 65
			} else if starB.Security == catalog.SecurityDeepVoid {
				bounty = 120
			}
			if bounty > 0 {
				ship.TotalCreditsGenerated += bounty
				ship.TotalUnitsMoved++
				ps.Player.Credits += bounty
				ps.StatsTracker.TotalCreditsEarned += bounty
				w.recordLedger(context.Background(), "fleet_escort_patrol", []store.LedgerEntry{
					{Account: "npc:bounty", Asset: "credits", Debit: bounty},
					{Account: "player:" + ps.ID, Asset: "credits", Credit: bounty},
				})
				w.pushEvent(ps, "info", fmt.Sprintf("%s cleared sector raiders in %s (+%d cr).", ship.Name, starB.Name, bounty))
			}
		}
	}
}

func (w *World) stepActiveSystemFleetLocked(inst *SystemInstance, dt float64) {
	if dt <= 0 {
		return
	}
	sys := &inst.State
	activeStar := sys.Star
	escortDef := catalog.FleetShipDefs[catalog.RoleEscort]

	for _, ps := range w.players {
		if len(ps.FleetShips) == 0 {
			continue
		}

		findDepotAnchor := func() (float64, float64) {
			for _, st := range w.sharedStructures {
				if st.SystemID == activeStar.ID && st.OwnerID == ps.ID && (st.HasMarket || st.StorageCapacity > 0) {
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
			for _, st := range w.sharedStructures {
				if st.SystemID == activeStar.ID && st.OwnerID == ps.ID && st.HasMarket {
					return st.X, st.Y
				}
			}
			for _, st := range w.sharedStructures {
				if st.SystemID == activeStar.ID && st.OwnerID == ps.ID {
					return st.X, st.Y
				}
			}
			return findDepotAnchor()
		}

		for i := range ps.FleetShips {
			ship := &ps.FleetShips[i]
			if getAutomatedShipVisibleSystemID(*ship) != activeStar.ID {
				continue
			}
			seed := hashShipID(ship.ID)
			basePhase := (float64(seed%1000) / 1000.0) * math.Pi * 2
			depotX, depotY := findDepotAnchor()
			stationX, stationY := findStationAnchor()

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

			switch ship.Role {
			case catalog.RoleMiner:
				var targetAst *catalog.AsteroidNode
				matching := make([]int, 0)
				for idx := range sys.Asteroids {
					if sys.Asteroids[idx].ResourceID == ship.ResourceID {
						matching = append(matching, idx)
					}
				}
				if len(matching) > 0 {
					targetAst = &sys.Asteroids[matching[int(seed)%len(matching)]]
				} else if len(sys.Asteroids) > 0 {
					targetAst = &sys.Asteroids[int(seed)%len(sys.Asteroids)]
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
					rx := math.Cos(ringAngle) * jumpRingRadius
					ry := math.Sin(ringAngle) * jumpRingRadius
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
				for _, st := range w.sharedStructures {
					if st.SystemID == activeStar.ID && st.OwnerID == ps.ID {
						anchorX, anchorY = st.X, st.Y
						foundAnchor = true
						break
					}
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
				if !foundAnchor {
					anchorX, anchorY = ps.Player.X, ps.Player.Y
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
					if dr.Hull <= 0 {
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
						dmg := escortDef.WeaponDPS * dt
						if dr.Shield > 0 {
							abs := math.Min(dr.Shield, dmg)
							dr.Shield -= abs
							dmg -= abs
						}
						if dmg > 0 {
							dr.Hull -= dmg
						}
						sys.Beams = append(sys.Beams, catalog.BeamEffect{
							Kind:  "laser",
							X1:    ship.X,
							Y1:    ship.Y,
							X2:    dr.X,
							Y2:    dr.Y,
							Color: "#4cc9c0",
						})
						if dr.Hull <= 0 {
							bounty := int64(180)
							if dr.Variant == "sentinel" {
								bounty = 450
							}
							ship.TotalCreditsGenerated += bounty
							ship.TotalUnitsMoved++
							ps.Player.Credits += bounty
							ps.StatsTracker.TotalCreditsEarned += bounty
							ps.Dirty = true
							w.recordLedger(context.Background(), "fleet_escort_bounty", []store.LedgerEntry{
								{Account: "npc:bounty", Asset: "credits", Debit: bounty},
								{Account: "player:" + ps.ID, Asset: "credits", Credit: bounty},
							})
							w.pushEvent(ps, "success", fmt.Sprintf("%s neutralized %s (+%d cr security bounty).", ship.Name, dr.Name, bounty))
							w.nextWreckID++
							sys.Wrecks = append(sys.Wrecks, catalog.WreckEntity{
								ID:        fmt.Sprintf("wreck-%d", w.nextWreckID),
								Name:      dr.Name + " Wreck",
								Origin:    "drone",
								X:         dr.X,
								Y:         dr.Y,
								Cargo:     dr.Loot,
								CreatedAt: w.simTime,
							})
							sys.Drones = append(sys.Drones[:targetIdx], sys.Drones[targetIdx+1:]...)
							w.creditDroneKillLocked(ps.ID, sys.Star.ID)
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
