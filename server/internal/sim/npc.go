package sim

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
)

func isNPC(ownerID string) bool { return strings.HasPrefix(ownerID, catalog.NPCPrefix) }

// payOwnerLocked gives credits to whoever owns a station, and returns the ledger account they went
// to. An NPC's share leaves the game. The caller has taken the credits from someone, records the
// move, and saves the player it returns, if any.
func (w *World) payOwnerLocked(ownerID string, amount int64) (string, *PlayerSession) {
	if owner := w.players[ownerID]; owner != nil {
		owner.Player.Credits += amount
		owner.StatsTracker.TotalCreditsEarned += amount
		owner.Dirty = true
		return "player:" + owner.ID, owner
	}
	if isNPC(ownerID) {
		return ownerID, nil
	}
	return "npc:treasury", nil
}

func (w *World) saveStationLocked(st *catalog.SharedModularStructure) {
	if w.store == nil {
		return
	}
	js, _ := json.Marshal(st.ModularStructure)
	w.saved("station", w.store.SaveSharedStructure(context.Background(), *st, string(js)))
}

// giveToSettlersLocked hands a station to the Free Settlers, with nothing left of who had it.
func (w *World) giveToSettlersLocked(st *catalog.SharedModularStructure) {
	o, hazard := catalog.NPCs.Settlers, w.hazardLocked(st.SystemID)
	st.OwnerID, st.OwnerCallsign, st.Name = o.ID, o.Name, npcName(st.ID)
	st.AccessMode, st.TollCredits, st.MarketTaxPercent = catalog.AccessPublic, 0, 0
	if st.HasJumpRelay {
		st.TollCredits = catalog.NPCs.TollByHazard[hazard]
	}
	st.Storage = map[catalog.ResourceID]int{}
	st.LastUsedMs = w.now().UnixMilli()
	protectStation(&st.ModularStructure, hazard)
	w.saveStationLocked(st)
}

// adoptOwnerlessLocked gives the settlers the stations of players who were deleted before there were NPCs.
func (w *World) adoptOwnerlessLocked() {
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.OwnerID == "" {
			w.giveToSettlersLocked(st)
		}
	}
}

func (w *World) hazardLocked(sysID string) int {
	return max(0, min(w.stars[sysID].HazardLevel, len(catalog.NPCs.StationDefence)-1))
}

// npcName is made up from an ID, so it says nothing about anyone.
func npcName(id string) string {
	n, names := int(hashShipID(id)), catalog.NPCs.Names
	return names.First[n%len(names.First)] + " " + names.Second[n/len(names.First)%len(names.Second)]
}

// protectStation adds the shield pylons and turrets that a hazard level calls for, and reactors to
// run them, for as long as there is room. What the station has stays.
func protectStation(st *catalog.ModularStructure, hazard int) {
	grid := maps.Clone(st.Grid)
	count := func(kind catalog.GridTileType) (n int) {
		for _, t := range grid {
			if t == kind {
				n++
			}
		}
		return n
	}
	all := make(map[catalog.ResearchID]bool)
	for id := range catalog.ResearchTree {
		all[id] = true
	}
	want := catalog.NPCs.StationDefence[hazard]
	for {
		kind := catalog.TileShield
		if count(kind) >= want.Shields {
			if kind = catalog.TileTurret; count(kind) >= want.Turrets {
				break
			}
		}
		next := maps.Clone(grid)
		add := func(kind catalog.GridTileType) bool {
			for y := range catalog.GridSize {
				for x := range catalog.GridSize {
					if _, taken := next[modular.GridKey(x, y)]; taken || !besideTile(next, x, y) {
						continue
					}
					next[modular.GridKey(x, y)] = kind
					return true
				}
			}
			return false
		}
		if !add(kind) {
			break
		}
		if v := modular.ValidateModularGrid(next, all); v.NetPower < 0 && !add(catalog.TileReactor) {
			break
		}
		if !modular.ValidateModularGrid(next, all).Valid {
			break
		}
		grid = next
	}
	if len(grid) == len(st.Grid) {
		return
	}
	v := modular.ValidateModularGrid(grid, all)
	st.Grid, st.MaxShield, st.Shield, st.TurretDPS, st.StorageCapacity = grid, v.MaxShield, v.MaxShield, v.TurretDPS, v.StorageCapacity
}

func besideTile(grid map[string]catalog.GridTileType, x, y int) bool {
	for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		if nx, ny := x+d[0], y+d[1]; nx >= 0 && ny >= 0 && nx < catalog.GridSize && ny < catalog.GridSize {
			if _, ok := grid[modular.GridKey(nx, ny)]; ok {
				return true
			}
		}
	}
	return false
}

// useStationLocked notes that someone docked at an NPC's station or used its relay. The day is close enough.
func (w *World) useStationLocked(st *catalog.SharedModularStructure) {
	if now := w.now().UnixMilli(); isNPC(st.OwnerID) && now-st.LastUsedMs >= dayMs {
		st.LastUsedMs = now
		w.saveStationLocked(st)
	}
}

// closeUnusedStationsLocked removes stations taken over from players that nobody has used for a long time.
func (w *World) closeUnusedStationsLocked() {
	now := w.now().UnixMilli()
	for i := len(w.sharedStructures) - 1; i >= 0; i-- {
		st := &w.sharedStructures[i]
		if st.OwnerID != catalog.NPCs.Settlers.ID || now-st.LastUsedMs < dayMs {
			continue
		}
		if w.inUseLocked(st) {
			w.useStationLocked(st)
		} else if now-st.LastUsedMs > int64(catalog.NPCs.UnusedDays)*dayMs {
			w.removeStationLocked(i, "")
		}
	}
}

// inUseLocked is true if a pilot is docked at the station or has work waiting there, however long
// they have been away, or if AI ships or a haul contract may need it.
func (w *World) inUseLocked(st *catalog.SharedModularStructure) bool {
	for _, ps := range w.players {
		if at := ps.Player.DockedStationID; at != nil && *at == st.ID ||
			slices.ContainsFunc(ps.Jobs, func(j catalog.ProductionJob) bool { return j.Place == st.ID }) {
			return true
		}
		if !ps.FleetUnpaid && slices.ContainsFunc(ps.FleetShips, func(s catalog.AutomatedShip) bool {
			return !isRecalled(&s) && (s.HomeSystemID == st.SystemID || s.TargetSystemID == st.SystemID)
		}) {
			return true
		}
	}
	return slices.ContainsFunc(w.contracts, func(c catalog.ContractItem) bool {
		return c.Kind == "haul" && c.TargetSystemID == st.SystemID && (c.Status == "open" || c.Status == "accepted")
	})
}

// removeStationLocked takes a station out of the world, and undocks whoever is there. The one who
// removed it needs no message, and is saved by the caller.
func (w *World) removeStationLocked(idx int, by string) catalog.SharedModularStructure {
	st := w.sharedStructures[idx]
	w.sharedStructures = append(w.sharedStructures[:idx], w.sharedStructures[idx+1:]...)
	if w.store != nil {
		w.saved("station", w.store.DeleteSharedStructure(context.Background(), st.ID))
	}
	for _, other := range w.players {
		changed := false
		if other.Player.DockedStationID != nil && *other.Player.DockedStationID == st.ID {
			other.Player.DockedStationID = nil
			other.Player.X = st.X + 80
			other.Player.Y = st.Y
			other.Player.VX = 0
			other.Player.VY = 0
			other.Player.Order = catalog.ShipOrder{Type: "IDLE"}
			if other.ID != by {
				w.pushEvent(other, "warn", st.Name+" was decommissioned — ship safely undocked.")
			}
			changed = true
		}
		if other.Player.SelectedTargetID != nil && *other.Player.SelectedTargetID == st.ID {
			other.Player.SelectedTargetID = nil
			changed = true
		}
		if other.Player.Order.TargetID == st.ID {
			other.Player.Order = catalog.ShipOrder{Type: "IDLE"}
			changed = true
		}
		if changed && other.ID != by {
			w.savePlayerLocked(context.Background(), other)
		}
	}
	return st
}
