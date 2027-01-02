package sim

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

// WithSnapshot calls fn with the player's current snapshot while holding the
// world lock. The snapshot shares live maps and slices with the world, so fn must
// finish with it (normally by encoding it) before returning, and must not call
// back into World. includeStatic adds the star catalog, which clients cache.
func (w *World) WithSnapshot(playerID string, includeStatic bool, fn func(*catalog.SimStateSnapshot)) error {
	// Exclusive lock: building a snapshot may lazily create systems and markets.
	w.mu.Lock()
	defer w.mu.Unlock()
	snap, err := w.buildSnapshotLocked(playerID, includeStatic)
	if err != nil {
		return err
	}
	fn(snap)
	return nil
}

func (w *World) buildSnapshotLocked(playerID string, includeStatic bool) (*catalog.SimStateSnapshot, error) {
	ps, ok := w.players[playerID]
	if !ok {
		return nil, fmt.Errorf("unknown player")
	}
	snap := w.ownSnapshotLocked(ps)
	sysID, mp := ps.CurrentSystemID, snap.Multiplayer
	snap.ActiveSystem = w.ensureSystem(sysID).State
	snap.ActiveSystem.Vessels = w.vesselsLocked(sysID)
	snap.ActiveMarketPrices = w.getMarketQuotesLocked(sysID)
	if includeStatic {
		snap.KnownStars, snap.Clusters = w.mapForLocked(ps)
	}
	mp.OnlineCount, mp.Discoveries, mp.Contracts = w.onlineLocked(), w.discoveriesNearLocked(sysID), w.contracts
	mp.Chat = w.chatLocked(sysID)
	snap.Offers = w.offersSeenLocked(ps).offers
	snap.Orders, snap.TradeHistory = w.ownOrdersLocked(ps), w.history
	mp.SharedStructures = make([]catalog.SharedModularStructure, 0, len(w.sharedStructures))
	for _, st := range w.sharedStructures {
		if st.OwnerID == playerID {
			mp.SharedStructures = append(mp.SharedStructures, st)
		} else if w.seesStationLocked(ps, &st) {
			mp.SharedStructures = append(mp.SharedStructures, publicStructure(st))
		}
	}
	for _, st := range w.knownPortsLocked() {
		if st.OwnerID == playerID || w.seesStationLocked(ps, st) {
			mp.SharedStructures = append(mp.SharedStructures, publicStructure(*st))
		}
	}
	mp.Peers = make([]catalog.RemotePeerState, 0)
	for _, other := range w.players {
		if other != ps && other.visibleIn(sysID) {
			peer := w.peerLocked(other)
			peer.Mounts, peer.Bays = slices.Clone(peer.Mounts), slices.Clone(peer.Bays) // the snapshot outlives the lock
			mp.Peers = append(mp.Peers, peer)
		}
	}
	return snap, nil
}

const (
	coreReachLY = 60.0  // no Core system is further from Cradle Prime
	newsLY      = 150.0 // from how far away you hear who first charted a system
)

// mapForLocked is the part of the map a client needs that cannot make the map itself: the systems
// around Cradle Prime and around the pilot, and any others they have charted.
func (w *World) mapForLocked(ps *PlayerSession) ([]catalog.StarSystemDef, []catalog.ClusterSummary) {
	here := w.stars[ps.CurrentSystemID]
	inner := float64(catalog.Rules.Map.CellRadius) * catalog.Rules.Galaxy.CellLY * math.Sqrt2
	stars, wanted := make([]catalog.StarSystemDef, 0), map[string]bool{}
	for _, s := range w.starList {
		if s.DistanceLY <= inner || ps.Charted[s.ID] || starDist(here, s) <= 200 {
			stars = append(stars, s)
			wanted[s.ClusterID] = true
		}
	}
	return stars, slices.DeleteFunc(slices.Clone(w.clusters), func(c catalog.ClusterSummary) bool { return !wanted[c.ID] })
}

func (w *World) discoveriesNearLocked(sysID string) map[string]catalog.SystemDiscovery {
	here, near := w.stars[sysID], make(map[string]catalog.SystemDiscovery)
	w.starIndex.Near(here.X, here.Y, newsLY, func(s catalog.StarSystemDef, _ float64) {
		if d, ok := w.discoveries[s.ID]; ok {
			near[s.ID] = d
		}
	})
	return near
}

// relayRange is what a new relay is built with. Relays from before there was a limit have none.
func relayRange(has bool) float64 {
	if has {
		return catalog.Rules.Travel.RelayRangeLY
	}
	return 0
}

// visibleIn reports whether others in a system can see this pilot's ship.
func (ps *PlayerSession) visibleIn(sysID string) bool {
	return ps.Online && ps.CurrentSystemID == sysID && ps.Player.JumpTransit == nil
}

func (w *World) peerLocked(ps *PlayerSession) catalog.RemotePeerState {
	p, stats := &ps.Player, w.computeStats(ps)
	ship := p.Flown()
	return catalog.RemotePeerState{
		PlayerID: ps.ID, Callsign: ps.Callsign, HullID: p.HullID, X: p.X, Y: p.Y, VX: p.VX, VY: p.VY, Angle: p.Angle,
		Shield: p.Shield, MaxShield: stats.MaxShield, Hull: p.Hull, MaxHull: stats.MaxHull, DockedStationID: p.DockedStationID,
		Mounts: ship.Mounts, Bays: ship.Bays,
		GunAngle: p.GunAngle,
	}
}

func (w *World) onlineLocked() int {
	n := 0
	for _, ps := range w.players {
		if ps.Online {
			n++
		}
	}
	return n
}

// chatLocked is what everyone in a system can read.
func (w *World) chatLocked(sysID string) []catalog.ChatMessage {
	chat := make([]catalog.ChatMessage, 0, len(w.chat))
	for _, m := range w.chat {
		if (m.Channel == "global" || m.SystemID == sysID) && !w.hiddenLocked(m.ID) {
			chat = append(chat, m)
		}
	}
	return chat
}

// ownSnapshotLocked is the part of a snapshot that differs between players in the same system.
// See buildSnapshotLocked and frames.go for the rest, much of which they share.
func (w *World) ownSnapshotLocked(ps *PlayerSession) *catalog.SimStateSnapshot {
	playerID := ps.ID
	inst := w.ensureSystem(ps.CurrentSystemID)
	stats := w.computeStats(ps)
	charted := make([]string, 0, len(ps.Charted))
	for id, c := range ps.Charted {
		if c {
			charted = append(charted, id)
		}
	}
	slices.Sort(charted) // in the same order each time, so that it only differs when it changed
	ownStructs := make([]catalog.ModularStructure, 0)
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.OwnerID == playerID {
			own := st.ModularStructure
			own.Raided.RepairSec = about(own.Raided.RepairSec, 600)
			ownStructs = append(ownStructs, own)
		}
	}
	relays := w.relayWebLocked(playerID).reach
	bpcs := make([]catalog.BlueprintCopy, 0)
	if list, ok := w.bpcs[playerID]; ok {
		bpcs = append(bpcs, list...)
	}
	var est *catalog.MiningEstimate
	if ps.Player.Order.Type == "MINE" && stats.MiningYieldPerSec > 0 { // JSON has no number for how long it takes without a laser
		for _, a := range inst.State.Asteroids {
			if a.ID == ps.Player.Order.TargetID {
				res := catalog.Resources[a.ResourceID]
				free := math.Max(0, stats.CargoCapacity-modular.ComputeStorageVolume(ps.Player.Cargo))
				toFill := int(math.Floor(free / res.VolumePerUnit))
				perSec, secFull := stats.MiningYieldPerSec*miningSpeed(a.ResourceID), 0.0
				if toFill > 0 {
					secFull = float64(toFill) / perSec
				}
				secDep := float64(a.Amount) / perSec
				est = &catalog.MiningEstimate{
					TargetID: a.ID, InRange: math.Hypot(a.X-ps.Player.X, a.Y-ps.Player.Y) <= stats.MiningRange,
					UnitsToFillCargo: toFill, SecondsToFull: secFull, SecondsToDeplete: secDep,
					DepletesBeforeFull: toFill > 0 && a.Amount < toFill,
				}
				break
			}
		}
	}
	unlocked := make([]catalog.ResearchID, len(ps.UnlockedResearch))
	copy(unlocked, ps.UnlockedResearch)

	combatLeft := 0.0
	if ps.inCombat() {
		combatLeft = ps.CombatLeft
	}
	allowanceMax, allowancePerHour := w.allowanceLocked()
	var giftsFrom int64
	if ps.Guest {
		giftsFrom = w.newUntilMsLocked(ps)
	}
	return &catalog.SimStateSnapshot{
		WorldSeed: w.worldSeed, SimTime: w.simTime, TimeScale: 1.0, Paused: false,
		CurrentSystemID: ps.CurrentSystemID, Player: ps.Player,
		Stats: stats, CargoUsed: modular.ComputeStorageVolume(ps.Player.Cargo),
		ActiveMiningEstimate: est, ChartedSystemIDs: charted, AllCharted: ps.AllCharted, InstantJump: ps.InstantJump,
		Outposts: outpostViews(ps), Structures: ownStructs,
		Relays: relays, FleetShips: ps.FleetShips, UnlockedResearch: unlocked,
		ResearchQueue: append([]catalog.ResearchJob{}, ps.ResearchQueue...), Jobs: slices.Clone(ps.Jobs), Labs: w.labsLocked(ps.ID),
		ScanPulse: ps.ScanPulse, Events: ps.Events, Milestones: buildMilestones(ps),
		StatsTracker: ps.StatsTracker,
		Warehouses:   ps.Warehouses, ExchangeAllowance: math.Floor(ps.ExchangeAllowance), NPCTradePaid: w.paidTodayLocked(ps), AllowanceMax: allowanceMax, AllowancePerHour: allowancePerHour,
		FleetLimit: fleetLimit(ps), FleetUnpaid: ps.FleetUnpaid, OreReserves: w.fleetReservesLocked(ps),
		PlanetInfo: w.planetInfoLocked(ps, inst), Expedition: w.expeditionViewLocked(ps), Crew: w.crewViewLocked(ps), Holdings: w.holdingCostsLocked(ps), Ahead: w.aheadLocked(ps),
		Distress: w.callsHeardLocked(ps), Nests: w.nestsKnownLocked(ps), Strongholds: w.strongholdsKnownLocked(ps), Hunt: w.huntViewLocked(ps), Raids: w.raidsViewLocked(ps), Board: w.boardLocked(ps), Hauls: w.haulViewLocked(ps),
		Captains: ps.captainsView(), FleetUpkeep: fleetUpkeep(ps), Letters: ps.lettersView(), CrewSettled: append([]catalog.Settler{}, ps.Lives.Settled...),
		Stories: ps.storiesView(), Sky: w.skyViewLocked(ps), Landmark: w.landmarkViewLocked(ps.CurrentSystemID), OpenRelays: w.repairedRelaysLocked(), Settled: w.settledLocked(), Monuments: w.monumentsLocked(), Readings: w.readingsLocked(ps), HostHull: w.hostHullLocked(ps), GuestsAboard: w.guestsAboardLocked(ps),
		Multiplayer: &catalog.MultiplayerSnapshotExt{
			PlayerID: playerID, Callsign: ps.Callsign, ServerTickHz: w.tickHz,
			CombatSecondsLeft: combatLeft, BPCs: bpcs, Blocked: append([]catalog.BlockedPilot{}, ps.Blocked...),
			Guest: ps.Guest, MustAccept: !ps.acceptedRules(), MustRename: ps.MustRename, ChatClosed: w.chatClosed, Push: w.push,
			Notices: append([]catalog.Notice{}, ps.Notices...), GiftsFromMs: giftsFrom,
			Friends: w.friendsViewLocked(ps), FriendAsks: w.friendAsksViewLocked(ps), HideWhere: !ps.ShowWhere,
			Wing: w.partyViewLocked(ps), WingAsks: w.partyAsksViewLocked(ps), WingPast: w.pastMessagesLocked(ps),
		},
	}
}

// publicStructure is a station as others see it: what is in it is the owner's business.
func publicStructure(st catalog.SharedModularStructure) catalog.SharedModularStructure {
	st.Storage, st.LastUsedMs, st.Raided = map[catalog.ResourceID]int{}, 0, catalog.RaidDamage{}
	return st
}

func buildMilestones(ps *PlayerSession) []catalog.MilestoneItem {
	f := ps.MilestonesFlags
	return []catalog.MilestoneItem{
		{ID: "m1", Label: "Mine Core ore & sell at Cradle Exchange", Done: f["m1"]},
		{ID: "m2", Label: "Upgrade Jump Drive, Scanner, or Shield", Done: f["m2"]},
		{ID: "m3", Label: "Run Deep-Space Ping to chart an Outer Cluster", Done: f["m3"]},
		{ID: "m4", Label: "Cross the Void Gulf into Frontier space", Done: f["m4"]},
		{ID: "m5", Label: "Return Frontier exotics or Relics to Cradle", Done: f["m5"]},
		{ID: "m6", Label: "Finish a research project", Done: f["m6"]},
		{ID: "m7", Label: "Deploy a Planetary Extraction Outpost", Done: f["m7"]},
		{ID: "m8", Label: "Construct a 5x5 Modular Orbital Station", Done: f["m8"]},
		{ID: "m9", Label: "Link a Jump Relay across a Void Gulf", Done: f["m9"]},
		{ID: "m10", Label: "Commission an Automated AI Fleet Ship", Done: f["m10"]},
		{ID: "m11", Label: "Explore a planet and found a colony", Done: f["m11"]},
	}
}

// maxTargetID is longer than any ID in the game. What a pilot selects is saved and sent back.
const maxTargetID = 100

func (w *World) Dispatch(playerID string, raw json.RawMessage) *CmdError {
	return w.DispatchFrom(playerID, 0, raw)
}

// DispatchFrom runs a command that came over one of a player's connections. Each can have another planet open.
func (w *World) DispatchFrom(playerID string, conn int64, raw json.RawMessage) *CmdError {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil || head.Type == "" {
		return &CmdError{Code: "INVALID_INPUT", Message: "Malformed command envelope."}
	}
	// PostgreSQL text cannot hold NUL: the row would fail to save and vanish on restart.
	if bytes.Contains(raw, []byte(`\u0000`)) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Text contains invalid characters."}
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	ps, ok := w.players[playerID]
	if !ok {
		return &CmdError{Code: "FORBIDDEN", Message: "Player session not found."}
	}
	if w.store != nil && w.store.Stuck() {
		return &CmdError{Code: "NOT_SAVING", Message: "The server can't save right now, so the game is paused. It goes on by itself."}
	}
	if head.Type != "AIM" && head.Type != "MANUAL_THRUST" && head.Type != "AIM_LASER" {
		ps.commands++
	}
	if head.Type != "VIEW_PLANET" {
		ps.triedAwaySec = 0
	}

	// Authoritative server disables client pause / timeScale acceleration
	if head.Type == "SET_TIME_SCALE" || head.Type == "TOGGLE_PAUSE" {
		return &CmdError{Code: "FORBIDDEN", Message: "Server clock is authoritative in multiplayer."}
	}

	switch head.Type {
	case "TAKE_HAUL", "LOAD_HAUL", "DELIVER_HAUL", "DROP_HAUL", "ACCEPT_CONTRACT", "COMPLETE_CONTRACT", "CANCEL_CONTRACT":
		w.expireHaulsLocked(context.Background()) // or a command could beat the next sweep to a job whose time is up
	}

	// Check multiplayer-only commands first
	if handled, err := w.dispatchMultiplayerLocked(ps, head.Type, raw); handled {
		if err != nil {
			ps.Dirty = true // refused, so the next flush is soon enough
		} else if head.Type != "SEND_CHAT" { // which changes nothing about the player
			w.savePlayerLocked(context.Background(), ps)
		}
		return err
	}

	if handled, err := w.storyCommandLocked(ps, head.Type, raw); handled {
		w.savePlayerLocked(context.Background(), ps)
		return err
	}

	if head.Type == "READ_HUNTERS" {
		if !ps.HuntSeen && ps.hearsOfHunters() {
			ps.HuntSeen = true
			w.savePlayerLocked(context.Background(), ps)
		}
		return nil
	}
	if handled, err := w.livesCommandLocked(ps, head.Type, raw); handled {
		w.savePlayerLocked(context.Background(), ps)
		return err
	}

	if head.Type == "READ_SKY" {
		return w.skyCommandLocked(ps, head.Type, raw)
	}
	if head.Type == "AIM" {
		return aimLocked(ps, raw)
	}
	if head.Type == "AIM_LASER" {
		return aimLaserLocked(ps, raw)
	}

	if ps.Player.JumpTransit != nil && head.Type != "SELECT_TARGET" && head.Type != "CANCEL_JUMP" && head.Type != "REFINE_DEUTERIUM" &&
		head.Type != "QUEUE_RESEARCH" && head.Type != "CANCEL_RESEARCH" && head.Type != "CANCEL_JOB" && head.Type != "STUDY_RELIC" && head.Type != "UPGRADE_OUTPOST" && head.Type != "RESOLVE_COLONY_EVENT" && head.Type != "SET_DELIVERY" && head.Type != "APPOINT_GOVERNOR" && head.Type != "JOIN_GOVERNOR" && head.Type != "SET_SPECIALITY" && head.Type != "SET_PLAN" && head.Type != "SET_CARE_FUND" && head.Type != "HOLD_COUNCIL" && head.Type != "REPAIR_COLONY" && head.Type != "REPAIR_HOLDING" && head.Type != "RESTORE_DEFENCES" && head.Type != "CLOSE_RAID_REPORTS" && head.Type != "LET_GO" && head.Type != "GO_AWAY" && head.Type != "COME_BACK" && head.Type != "VIEW_PLANET" && head.Type != "HIRE_CREW" && head.Type != "DISMISS_CREW" && head.Type != "END_EXPEDITION" &&
		head.Type != "REASSIGN_FLEET_SHIP" && head.Type != "RECALL_FLEET_SHIP" {
		return &CmdError{Code: "IN_TRANSIT", Message: "Cannot issue flight commands while in lightspeed transit."}
	}

	inst := w.ensureSystem(ps.CurrentSystemID)
	stats := w.computeStats(ps)

	if handled, err := w.dispatchPlanetLocked(ps, inst, conn, head.Type, raw); handled {
		if head.Type != "VIEW_PLANET" {
			w.savePlayerLocked(context.Background(), ps)
		}
		return err
	}

	if handled, err := w.dispatchResearchLocked(ps, inst, stats, head.Type, raw); handled {
		w.savePlayerLocked(context.Background(), ps)
		return err
	}

	if handled, err := w.dispatchYardLocked(ps, head.Type, raw); handled {
		w.savePlayerLocked(context.Background(), ps)
		return err
	}
	if handled, err := w.dispatchAboardLocked(ps, head.Type, raw); handled {
		w.savePlayerLocked(context.Background(), ps)
		return err
	}
	if handled, err := w.dispatchProductionLocked(ps, inst, head.Type, raw); handled {
		w.savePlayerLocked(context.Background(), ps)
		return err
	}

	switch head.Type {
	case "SELECT_TARGET":
		var c struct {
			TargetID *string `json:"targetId"`
		}
		_ = json.Unmarshal(raw, &c)
		if c.TargetID != nil && len(*c.TargetID) > maxTargetID {
			return &CmdError{Code: "INVALID_INPUT", Message: "Unknown target."}
		}
		ps.Player.SelectedTargetID = c.TargetID
	case "MOVE_TO":
		var c struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		}
		if json.Unmarshal(raw, &c) != nil || !isFinite(c.X) || !isFinite(c.Y) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid MOVE_TO coordinates."}
		}
		ps.Player.DockedStationID = nil
		ps.Player.JumpSpool, ps.Player.Helm = nil, nil
		x, y := c.X, c.Y
		ps.Player.Order = catalog.ShipOrder{Type: "MOVE_TO", X: &x, Y: &y}
	case "ORBIT", "MINE", "ATTACK", "SALVAGE", "DOCK":
		var c struct {
			TargetID string   `json:"targetId"`
			Radius   *float64 `json:"radius"`
			Way      string   `json:"way"`
			Manual   bool     `json:"manual"`
		}
		if json.Unmarshal(raw, &c) != nil || c.TargetID == "" || len(c.TargetID) > maxTargetID {
			return &CmdError{Code: "INVALID_INPUT", Message: "Missing targetId."}
		}
		if head.Type == "MINE" && isHeavy(&ps.Player) {
			return &CmdError{Code: "FORBIDDEN", Message: "A ship this big carries no mining lasers. Mine in a smaller one."}
		}
		if c.Way != "" && (head.Type != "MINE" || c.Way != catalog.DigCrack && c.Way != catalog.DigBreak) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Unknown way to mine."}
		}
		if head.Type != "ATTACK" {
			ps.Player.Helm = nil
		}
		if head.Type != "DOCK" {
			ps.Player.DockedStationID = nil
		} else if ps.Player.DockedStationID == nil && w.heldLocked(ps) {
			w.pushEvent(ps, "warn", "A Snare keeps you from docking. You dock once you have destroyed it or left its circle.")
		}
		ps.Player.JumpSpool = nil
		tid := c.TargetID
		ps.Player.SelectedTargetID = &tid
		if ps.Player.Order.TargetID != tid {
			ps.Player.SalvageSec = 0
		}
		ps.Player.Order = catalog.ShipOrder{Type: head.Type, TargetID: tid, Radius: c.Radius, Way: c.Way, Manual: c.Manual}
	case "UNDOCK":
		if landedAt(&ps.Player) != "" {
			w.takeOffLocked(ps)
		} else if ps.Player.DockedStationID != nil {
			ps.Player.DockedStationID = nil
			ps.Player.X += 110
		}
	case "BRACE":
		if err := brace(&ps.Player); err != nil {
			return err
		}
	case "CRACK_CORE":
		return w.crackCoreLocked(ps, inst, stats, raw)
	case "STOP":
		ps.Player.Helm = nil
		ps.Player.JumpSpool = nil
		ps.Player.Order = catalog.ShipOrder{Type: "IDLE"}
	case "MANUAL_THRUST":
		var c struct {
			X float64 `json:"x"`
			Y float64 `json:"y"`
		}
		if json.Unmarshal(raw, &c) != nil || !isFinite(c.X) || !isFinite(c.Y) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid thrust vector."}
		}
		if c.X != 0 || c.Y != 0 {
			ps.Player.DockedStationID = nil
			ps.Player.JumpSpool = nil
		}
		c.X, c.Y = clamp(c.X, -1, 1), clamp(c.Y, -1, 1)
		if ps.Player.ManualThrust = (catalog.ManualThrust{X: c.X, Y: c.Y}); isHeavy(&ps.Player) {
			ps.Player.ManualThrust = catalog.ManualThrust{}
			setHelm(&ps.Player, c.X, c.Y)
		}
	case "ATTACK_STRONGHOLD":
		if err := w.attackStrongholdLocked(ps); err != nil {
			return err
		}
	case "TAKE_SETTLERS", "GIVE_SUPPLIES", "PLACE_PROBE", "SHIELD_PLACES":
		if err := w.skyCommandLocked(ps, head.Type, raw); err != nil {
			return err
		}
	case "WAKE_NEST":
		if err := w.wakeNestLocked(ps); err != nil {
			return err
		}
	case "REPAIR_RELAY":
		if err := w.repairRelayLocked(ps); err != nil {
			return err
		}
	case "TRADER_FUEL", "TRADER_REPAIR":
		if err := w.traderServiceLocked(ps, stats, head.Type == "TRADER_REPAIR"); err != nil {
			return err
		}
	case "SELL_TO_TRADER":
		var c struct {
			ResourceID catalog.ResourceID `json:"resourceId"`
			Units      float64            `json:"units"`
		}
		if json.Unmarshal(raw, &c) != nil || !isWholeInRange(c.Units, 1, maxOrderQuantity) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Units must be a whole number from 1 to 100,000."}
		}
		if err := w.traderBuysLocked(ps, c.ResourceID, int(c.Units)); err != nil {
			return err
		}
	case "TRADER_SWAP":
		var c struct {
			Offer int                `json:"offer"`
			Give  catalog.ResourceID `json:"give"`
			Get   catalog.ResourceID `json:"get"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid swap."}
		}
		if err := w.traderSwapLocked(ps, c.Offer, c.Give, c.Get); err != nil {
			return err
		}
	case "SCAN_DEEP_SPACE":
		w.runScanLocked(ps, stats)
	case "JUMP_SYSTEM":
		var c struct {
			TargetSystemID string   `json:"targetSystemId"`
			MaxTollCredits *int64   `json:"maxTollCredits"`
			Via            []string `json:"via"`
			FuelFrom       string   `json:"fuelFrom"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid jump command."}
		}
		if w.heldLocked(ps) {
			return &CmdError{Code: "INVALID_STATE", Message: "A Snare keeps you from jumping. Destroy it, or fly out of its circle."}
		}
		if (len(c.Via) > 0 || c.FuelFrom != "") && !ps.InstantJump {
			if err := w.startRelayRoadLocked(ps, stats, append(c.Via, c.TargetSystemID), c.FuelFrom, c.MaxTollCredits); err != nil {
				return err
			}
		} else if err := w.initiateJumpLocked(ps, stats, c.TargetSystemID, c.MaxTollCredits); err != nil {
			return err
		}
	case "CANCEL_JUMP":
		w.cancelJumpLocked(ps)
	case "SELL_CARGO":
		var c struct {
			ResourceID catalog.ResourceID `json:"resourceId"`
			From       string             `json:"from"`
			Units      *float64           `json:"units"` // everything if absent
		}
		if json.Unmarshal(raw, &c) != nil || (c.Units != nil && (c.ResourceID == "" || !isWholeInRange(*c.Units, 1, maxOrderQuantity))) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Units must be a whole number from 1 to 100,000, of one resource."}
		}
		units := math.MaxInt
		if c.Units != nil {
			units = int(*c.Units)
		}
		if err := w.sellToExchangeLocked(ps, c.ResourceID, c.From == "warehouse", units); err != nil {
			return err
		}
	case "BUY_CARGO":
		var c struct {
			ResourceID catalog.ResourceID `json:"resourceId"`
			Units      float64            `json:"units"`
		}
		if json.Unmarshal(raw, &c) != nil || !isFinite(c.Units) || math.Floor(c.Units) != c.Units || c.Units <= 0 {
			return &CmdError{Code: "INVALID_INPUT", Message: "Units must be a positive integer."}
		}
		if err := w.buyFromExchangeLocked(ps, c.ResourceID, int(min(c.Units, maxOrderQuantity))); err != nil {
			return err
		}
	case "DEPOSIT_GOODS", "WITHDRAW_GOODS":
		if err := w.moveWarehouseGoodsLocked(ps, raw, head.Type == "DEPOSIT_GOODS"); err != nil {
			return err
		}
	case "REFINE_DEUTERIUM":
		var c struct {
			Units float64 `json:"units"`
		}
		_ = json.Unmarshal(raw, &c)
		units := 1
		if c.Units > 0 && isFinite(c.Units) && math.Floor(c.Units) == c.Units {
			units = int(c.Units)
		}
		avail := ps.Player.Cargo[catalog.ResourceDeuterium]
		if avail <= 0 {
			return &CmdError{Code: "INVALID_INPUT", Message: "No Deuterium Ice in cargo."}
		}
		if ps.Player.Fuel >= stats.MaxFuel {
			return &CmdError{Code: "FORBIDDEN", Message: "Your tank is full."}
		}
		if units > avail {
			units = avail
		}
		add := math.Min(stats.MaxFuel-ps.Player.Fuel, float64(units)*catalog.Rules.Services.DeuteriumFuelYield)
		ps.Player.Cargo[catalog.ResourceDeuterium] -= units
		if ps.Player.Cargo[catalog.ResourceDeuterium] <= 0 {
			delete(ps.Player.Cargo, catalog.ResourceDeuterium)
		}
		ps.Player.Fuel += add
		w.recordLedger(context.Background(), "refine", moveEntries("player:"+ps.ID, "world:fuel", string(catalog.ResourceDeuterium), int64(units)))
	case "DUMP_CARGO":
		var c struct {
			ResourceID catalog.ResourceID `json:"resourceId"`
			Units      float64            `json:"units"`
		}
		if json.Unmarshal(raw, &c) != nil || !isFinite(c.Units) || math.Floor(c.Units) != c.Units || c.Units <= 0 {
			return &CmdError{Code: "INVALID_INPUT", Message: "Units must be a positive integer."}
		}
		if ps.Player.DockedStationID != nil {
			return &CmdError{Code: "FORBIDDEN", Message: "Undock before dumping cargo."}
		}
		n := int(min(c.Units, float64(ps.Player.Cargo[c.ResourceID])))
		if n <= 0 {
			return &CmdError{Code: "INVALID_INPUT", Message: "You have none of that to dump."}
		}
		takeGoods(ps.Player.Cargo, c.ResourceID, n)
		w.recordLedger(context.Background(), "dump_cargo", moveEntries("player:"+ps.ID, "world:void", string(c.ResourceID), int64(n)))
		w.pushEvent(ps, "info", fmt.Sprintf("Dumped %d %s into space.", n, catalog.Resources[c.ResourceID].Name))
	case "REFUEL":
		if !w.hasDockedMarket(ps, inst) {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to refuel."}
		}
		need := math.Max(0, stats.MaxFuel-ps.Player.Fuel)
		price := catalog.Rules.Services.FuelPricePerUnit
		cost := int64(math.Ceil(need * price))
		if ps.Player.Credits < cost { // as much as they can pay for
			need = math.Floor(float64(ps.Player.Credits) / price)
			cost = int64(math.Ceil(need * price))
			if need < 1 {
				return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits to refuel."}
			}
		}
		ps.Player.Credits -= cost
		ps.Player.Fuel = math.Min(stats.MaxFuel, ps.Player.Fuel+need)
		w.recordLedger(context.Background(), "refuel", moveEntries("player:"+ps.ID, "npc:exchange", "credits", cost))
	case "REPAIR_HULL":
		if !w.hasDockedMarket(ps, inst) {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to repair."}
		}
		need := math.Max(0, stats.MaxHull-ps.Player.Hull)
		// Points that armour adds are free to repair, or it would pay to take it off first.
		points := need / stats.MaxHull * catalog.Hulls[ps.Player.Flown().Chassis].MaxHull
		cost := int64(math.Ceil(math.Min(need, points)*catalog.Rules.Services.RepairPricePerHP - 1e-9))
		if ps.Player.Credits < cost {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr for full hull repair.", cost)}
		}
		ps.Player.Credits -= cost
		ps.Player.Hull = stats.MaxHull
		w.recordLedger(context.Background(), "repair", moveEntries("player:"+ps.ID, "npc:exchange", "credits", cost))
	case "BUY_MODULE", "EQUIP_MODULE", "FIT_PART", "FIT_LAYOUT", "BUY_HULL", "EQUIP_HULL", "BOARD_SHIP", "STOW_SHIP", "SAVE_BUILD", "DELETE_BUILD":
		if err := w.dispatchFittingLocked(ps, inst, head.Type, raw); err != nil {
			return err
		}
	case "BUY_INSURANCE":
		var c struct {
			TierID catalog.InsuranceTierID `json:"tierId"`
		}
		_ = json.Unmarshal(raw, &c)
		pol, ok := catalog.InsurancePolicies[c.TierID]
		if !ok {
			return &CmdError{Code: "INVALID_INPUT", Message: "Unknown insurance policy."}
		}
		if !w.hasDockedMarket(ps, inst) {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock at an Exchange to buy insurance."}
		}
		if isHeavy(&ps.Player) {
			return &CmdError{Code: "FORBIDDEN", Message: "Nobody insures a ship this big. If it is beaten, you can repair it where it is."}
		}
		if pol.PremiumRate > 0 && stats.TotalAssetValue == 0 {
			return &CmdError{Code: "FORBIDDEN", Message: "There is nothing to insure. Your starter ship is replaced for free."}
		}
		quote, insured := quoteInsurance(&ps.Player, pol, stats.TotalAssetValue)
		if ps.Player.Credits < quote {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits."}
		}
		ps.Player.Credits -= quote
		ps.Player.InsuranceTier, ps.Player.InsuredFor = c.TierID, insured
		w.recordLedger(context.Background(), "buy_insurance", moveEntries("player:"+ps.ID, "npc:insurance", "credits", quote))
	case "DEPLOY_OUTPOST":
		var c struct {
			PlanetID string `json:"planetId"`
		}
		_ = json.Unmarshal(raw, &c)
		if !hasResearch(ps, catalog.ResearchOutpostAutomation) {
			return &CmdError{Code: "FORBIDDEN", Message: "Research Automated Extraction Rigs first."}
		}
		for _, existing := range ps.Outposts {
			if existing.PlanetID == c.PlanetID {
				return &CmdError{Code: "INVALID_INPUT", Message: "Outpost already exists on this planet."}
			}
		}
		if err := w.nobodyBuildsLocked(ps.CurrentSystemID); err != nil {
			return err
		}
		cost := catalog.OutpostDeployCost(inst.State.Star.Security)
		if ps.Player.Credits < cost {
			return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits for outpost."}
		}
		for _, pl := range inst.State.Planets {
			if pl.ID == c.PlanetID {
				ps.Player.Credits -= cost
				w.placeOutpostLocked(ps, inst.State.Star, pl)
				ps.MilestonesFlags["m7"] = true
				w.recordLedger(context.Background(), "deploy_outpost", []store.LedgerEntry{
					{Account: "player:" + ps.ID, Asset: "credits", Debit: cost},
					{Account: "npc:treasury", Asset: "credits", Credit: cost},
				})
				w.savePlayerLocked(context.Background(), ps)
				return nil
			}
		}
		return &CmdError{Code: "INVALID_INPUT", Message: "Planet not found in current system."}
	case "PLACE_BUILDING", "UPGRADE_BUILDING", "MOVE_BUILDING", "REMOVE_BUILDING", "BUILD_ROAD", "ADVANCE_STAGE":
		if err := w.townCommandLocked(ps, head.Type, raw); err != nil {
			return err
		}
	case "SET_COLONY_WARD":
		if err := w.setColonyWardLocked(ps, raw); err != nil {
			return err
		}
	case "BUILD_MONUMENT", "REMOVE_MONUMENT":
		if err := w.monumentCommandLocked(ps, head.Type, raw); err != nil {
			return err
		}
	case "START_PROJECT", "GIVE_TO_PROJECT", "CANCEL_PROJECT":
		if err := w.projectCommandLocked(ps, head.Type, raw); err != nil {
			return err
		}
	case "HELP_COLONY":
		if err := w.helpColonyLocked(ps, raw); err != nil {
			return err
		}
	case "SELL_TO_COLONY", "BUY_FROM_COLONY":
		if err := w.colonyTradeLocked(ps, head.Type == "SELL_TO_COLONY", raw); err != nil {
			return err
		}
	case "MOVE_AT_PORT":
		if err := w.moveAtPortLocked(ps, raw); err != nil {
			return err
		}
	case "TAKE_HAUL":
		if err := w.takeHaulLocked(ps, raw); err != nil {
			return err
		}
	case "LOAD_HAUL", "DELIVER_HAUL", "DROP_HAUL":
		if err := w.workOnHaulLocked(context.Background(), ps, head.Type, raw); err != nil {
			return err
		}
	case "APPOINT_GOVERNOR":
		if err := w.appointGovernorLocked(ps, raw); err != nil {
			return err
		}
	case "JOIN_GOVERNOR":
		if err := w.joinGovernorLocked(ps, raw); err != nil {
			return err
		}
	case "SET_SPECIALITY":
		if err := w.setSpecialityLocked(ps, raw); err != nil {
			return err
		}
	case "SET_PLAN":
		if err := w.setPlanLocked(ps, raw); err != nil {
			return err
		}
	case "SET_CARE_FUND":
		if err := w.setCareFundLocked(ps, raw); err != nil {
			return err
		}
	case "HOLD_COUNCIL":
		if err := w.holdCouncilLocked(ps, raw); err != nil {
			return err
		}
	case "GO_AWAY", "COME_BACK":
		if err := w.goAwayLocked(ps, head.Type == "GO_AWAY"); err != nil {
			return err
		}
	case "LET_GO":
		if err := w.letGoLocked(ps, raw); err != nil {
			return err
		}
	case "REPAIR_COLONY":
		if err := w.repairColonyLocked(ps, raw); err != nil {
			return err
		}
	case "REPAIR_HOLDING":
		if err := w.repairHoldingLocked(ps, raw); err != nil {
			return err
		}
	case "RESTORE_DEFENCES":
		if err := w.restoreDefencesLocked(ps); err != nil {
			return err
		}
	case "CLOSE_RAID_REPORTS":
		ps.Raids.Reports = nil
	case "SET_DELIVERY":
		if err := setDeliveryLocked(ps, raw); err != nil {
			return err
		}
	case "SUPPLY_COLONY":
		var c struct {
			OutpostID  string             `json:"outpostId"`
			ResourceID catalog.ResourceID `json:"resourceId"`
			Units      int                `json:"units"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid colony command."}
		}
		if err := w.supplyColonyLocked(ps, c.OutpostID, c.ResourceID, c.Units); err != nil {
			return err
		}
	case "UPGRADE_OUTPOST":
		var c struct {
			OutpostID string                      `json:"outpostId"`
			Upgrade   catalog.OutpostUpgradeTrack `json:"upgrade"`
		}
		_ = json.Unmarshal(raw, &c)
		if err := w.upgradeOutpostLocked(ps, c.OutpostID, c.Upgrade); err != nil {
			return err
		}
	case "COLLECT_OUTPOST":
		var c struct {
			OutpostID string `json:"outpostId"`
		}
		_ = json.Unmarshal(raw, &c)
		if err := w.collectOutpostLocked(ps, stats, c.OutpostID); err != nil {
			return err
		}
	case "REFUEL_AT_OUTPOST":
		var c struct {
			OutpostID string `json:"outpostId"`
		}
		_ = json.Unmarshal(raw, &c)
		if err := w.refuelAtOutpostLocked(ps, stats, c.OutpostID); err != nil {
			return err
		}
	case "BUILD_STRUCTURE":
		var c struct {
			Name string                          `json:"name"`
			Grid map[string]catalog.GridTileType `json:"grid"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid structure payload."}
		}
		if err := w.buildStructureLocked(ps, c.Name, c.Grid); err != nil {
			return err
		}
	case "UPDATE_STRUCTURE_GRID":
		var c struct {
			StructureID string                          `json:"structureId"`
			Grid        map[string]catalog.GridTileType `json:"grid"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid structure grid payload."}
		}
		if err := w.updateStructureGridLocked(ps, c.StructureID, c.Grid); err != nil {
			return err
		}
	case "DECOMMISSION_STRUCTURE":
		var c struct {
			StructureID string `json:"structureId"`
		}
		if json.Unmarshal(raw, &c) != nil || c.StructureID == "" {
			return &CmdError{Code: "INVALID_INPUT", Message: "Missing structureId."}
		}
		if err := w.decommissionStructureLocked(ps, stats, c.StructureID); err != nil {
			return err
		}
	case "COMMISSION_FLEET_SHIP":
		var c struct {
			Role           catalog.AutomatedShipRole `json:"role"`
			HomeSystemID   string                    `json:"homeSystemId"`
			TargetSystemID string                    `json:"targetSystemId"`
			ResourceID     catalog.ResourceID        `json:"resourceId"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid fleet commission payload."}
		}
		if err := w.commissionFleetShipLocked(ps, inst, c.Role, c.HomeSystemID, c.TargetSystemID, c.ResourceID); err != nil {
			return err
		}
	case "REASSIGN_FLEET_SHIP":
		var c struct {
			ShipID         string             `json:"shipId"`
			HomeSystemID   string             `json:"homeSystemId"`
			TargetSystemID string             `json:"targetSystemId"`
			ResourceID     catalog.ResourceID `json:"resourceId"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Invalid fleet reassignment payload."}
		}
		if err := w.reassignFleetShipLocked(ps, c.ShipID, c.HomeSystemID, c.TargetSystemID, c.ResourceID); err != nil {
			return err
		}
	case "RECALL_FLEET_SHIP":
		var c struct {
			ShipID string `json:"shipId"`
		}
		_ = json.Unmarshal(raw, &c)
		if err := w.recallFleetShipLocked(ps, c.ShipID); err != nil {
			return err
		}
	case "CALL_ESCORT":
		if err := w.callEscortLocked(ps, raw); err != nil {
			return err
		}
	case "DECOMMISSION_FLEET_SHIP":
		var c struct {
			ShipID string                     `json:"shipId"`
			Take   map[catalog.ResourceID]int `json:"take"`
		}
		if json.Unmarshal(raw, &c) != nil {
			return &CmdError{Code: "INVALID_INPUT", Message: "Units must be whole numbers."}
		}
		if err := w.decommissionFleetShipLocked(ps, stats, c.ShipID, c.Take); err != nil {
			return err
		}
	default:
		return &CmdError{Code: "INVALID_INPUT", Message: "Unsupported command: " + head.Type}
	}

	switch head.Type {
	case "SELECT_TARGET", "MOVE_TO", "ORBIT", "MINE", "ATTACK", "SALVAGE", "DOCK", "STOP", "MANUAL_THRUST", "BRACE", "CANCEL_JUMP":
		ps.Dirty = true
		return nil
	}
	w.savePlayerLocked(context.Background(), ps)
	return nil
}

func (w *World) hasDockedMarket(ps *PlayerSession, inst *SystemInstance) bool {
	if ps.Player.DockedStationID == nil {
		return false
	}
	id := *ps.Player.DockedStationID
	if isPort(id) {
		return true
	}
	for _, s := range inst.State.Stations {
		if s.ID == id {
			return true
		}
	}
	for _, st := range w.sharedStructures {
		if st.ID == id && st.HasMarket {
			return true
		}
	}
	return false
}

func (w *World) hasDockedShipyard(ps *PlayerSession, inst *SystemInstance) bool {
	if ps.Player.DockedStationID == nil {
		return false
	}
	id := *ps.Player.DockedStationID
	for _, s := range inst.State.Stations {
		if s.ID == id {
			return true
		}
	}
	for _, st := range w.sharedStructures {
		if st.ID == id && st.HasShipyard {
			return true
		}
	}
	return false
}

func (w *World) hasSystemMarket(ps *PlayerSession, sysID string) bool {
	if star, ok := w.stars[sysID]; ok && star.HasCoreStation {
		return true
	}
	for _, st := range w.sharedStructures {
		if st.SystemID == sysID && st.HasMarket && w.mayUseLocked(&st, ps.ID) {
			return true
		}
	}
	return w.hasPortLocked(ps, sysID)
}

func (w *World) runScanLocked(ps *PlayerSession, stats catalog.ComputedShipStats) {
	cur := w.stars[ps.CurrentSystemID]
	rangeLY := w.scanRangeLocked(ps, stats)
	ps.ScanPulse = &catalog.ScanPulseEffect{X: cur.X, Y: cur.Y, Duration: 1.8, MaxRangeLY: rangeLY}
	newly := 0
	w.starIndex.Near(cur.X, cur.Y, rangeLY, func(star catalog.StarSystemDef, _ float64) {
		if w.surveyLocked(ps, star) {
			newly++
		}
	})
	w.pushEvent(ps, "success", fmt.Sprintf("Ping resolved %d new system(s).", newly))
	w.addDataLocked(ps, catalog.ResourceData, newly*catalog.Rules.Research.DataPerChart, "world:survey")
	w.reportRelicSignalsLocked(ps, cur, rangeLY)
	w.scanForNestsLocked(ps, cur, rangeLY)
	w.scanForStrongholdsLocked(ps, cur, rangeLY)
	w.scanForHuntersLocked(ps)
	w.deepPingLocked(ps, cur, rangeLY)
}

// surveyLocked charts a system through a pilot's own work, and reports whether it was new to them.
func (w *World) surveyLocked(ps *PlayerSession, star catalog.StarSystemDef) bool {
	if ps.Charted[star.ID] {
		return false
	}
	ps.Charted[star.ID] = true
	if ps.pretend { // who finds nothing that anybody hears of
		return true
	}
	ps.StatsTracker.SystemsCharted++
	w.landmarkNewsLocked(ps, star.ID)
	if star.Security == catalog.SecurityCore {
		return true
	}
	ps.MilestonesFlags["m3"] = true
	if _, exists := w.discoveries[star.ID]; exists {
		return true
	}
	disc := catalog.SystemDiscovery{SystemID: star.ID, FirstChartedBy: ps.Callsign, FirstChartedAt: time.Now().UnixMilli()}
	if w.store != nil {
		if inserted, _ := w.store.RecordDiscovery(context.Background(), disc); !inserted {
			return true
		}
	}
	w.discoveries[star.ID] = disc
	if w.broadcastFn != nil {
		w.broadcastFn(BroadcastEvent{
			Type: "event",
			Payload: map[string]interface{}{
				"id": w.genID("ev"), "category": "discovery",
				"message": fmt.Sprintf("%s first charted %s (%s)!", ps.Callsign, star.Name, star.ClusterName),
				"ts":      time.Now().UnixMilli(),
			},
		})
	}
	return true
}

// reportRelicSignalsLocked names the nearest systems in scan range that hold relics.
func (w *World) reportRelicSignalsLocked(ps *PlayerSession, cur catalog.StarSystemDef, rangeLY float64) {
	type signal struct {
		name string
		ly   float64
	}
	var found []signal
	w.starIndex.Near(cur.X, cur.Y, rangeLY, func(star catalog.StarSystemDef, ly float64) {
		if star.Security == catalog.SecurityCore {
			return
		}
		relics := 0
		if inst, ok := w.systems[star.ID]; ok {
			relics = universe.RelicsIn(&inst.State)
		} else if n, ok := w.newRelics[star.ID]; ok {
			relics = n
		} else {
			fresh := universe.HydrateStarSystem(star, nil)
			relics = universe.RelicsIn(&fresh)
			w.newRelics[star.ID] = relics
		}
		if relics > 0 {
			found = append(found, signal{star.Name, ly})
		}
	})
	slices.SortFunc(found, func(a, b signal) int { return cmp.Compare(a.ly, b.ly) })
	if len(found) == 0 {
		w.pushEvent(ps, "info", "No Precursor signals in scan range.")
		return
	}
	names := make([]string, 0, 3)
	for _, s := range found[:min(catalog.Rules.Research.RelicSignals+ps.bonus("relicSignals"), len(found))] {
		names = append(names, s.name)
	}
	w.pushEvent(ps, "success", "Precursor signals: "+strings.Join(names, ", ")+".")
}

// initiateJumpLocked starts charging the drive. maxToll is the relay toll the player was
// shown, if the client sent one; tolls themselves are only charged on departure.
func (w *World) initiateJumpLocked(ps *PlayerSession, stats catalog.ComputedShipStats, targetID string, maxToll *int64) *CmdError {
	if err := w.groundHoldsShipLocked(ps); err != nil {
		return err
	}
	target, ok := w.stars[targetID]
	cur := w.stars[ps.CurrentSystemID]
	if !ok || target.ID == cur.ID {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid jump target."}
	}
	dist := math.Hypot(target.X-cur.X, target.Y-cur.Y)
	isGulf := target.ClusterID != cur.ClusterID
	relayLinked := w.isRelayLinkedLocked(ps.ID, cur.ID, targetID)
	// A black hole flings a ship to places its drive cannot reach, charted or not.
	fling := !relayLinked && dist > stats.JumpRangeLY && dist <= catalog.Landmarks.BlackHole.FlingLY &&
		w.landmarks.Sites[cur.ID] == catalog.LandmarkBlackHole
	if !ps.knows(targetID) && !fling {
		return &CmdError{Code: "FORBIDDEN", Message: "Target system is uncharted."}
	}
	if ps.InstantJump && ps.knows(targetID) {
		ps.Player.DockedStationID = nil
		ps.Player.Order = catalog.ShipOrder{Type: "IDLE"}
		ps.Player.JumpSpool = &catalog.JumpSpoolState{
			TargetSystemID: targetID, Duration: spoolSec(ps),
			TransitDuration: float64(catalog.ComputeJumpDurationSec(dist, isGulf, false)),
		}
		return nil
	}
	if !relayLinked && !fling && dist > stats.JumpRangeLY {
		return &CmdError{Code: "OUT_OF_RANGE", Message: "Target out of jump range."}
	}
	fuelCost := catalog.JumpFuelCost(dist, stats.FuelPerLY, isGulf, relayLinked)
	hullCost := 0.0
	if fling { // the drive does its part, and the black hole the rest
		fuelCost = catalog.JumpFuelCost(stats.JumpRangeLY, stats.FuelPerLY, isGulf, false)
		hullCost = math.Round(stats.MaxHull * catalog.Landmarks.BlackHole.HullShare)
		if ps.Player.Hull <= hullCost {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Your hull would not survive. You need more than %.0f.", hullCost)}
		}
	}
	var toll int64
	if relayLinked {
		tolls := w.relayTollsLocked(ps.ID, cur.ID, targetID)
		if err := w.mayPayTollsLocked(ps, tolls); err != nil {
			return err
		}
		toll = totalToll(tolls)
	}
	if ps.Player.Fuel < float64(fuelCost) {
		return &CmdError{Code: "INSUFFICIENT_FUEL", Message: "Insufficient jump fuel."}
	}
	if maxToll != nil && toll > *maxToll {
		return &CmdError{Code: "CONFLICT", Message: fmt.Sprintf("Jump Relay toll is now %d cr. Check the route and jump again.", toll)}
	}
	if ps.Player.Credits < toll {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr for Jump Relay toll.", toll)}
	}
	ps.Player.DockedStationID = nil
	ps.Player.Order = catalog.ShipOrder{Type: "IDLE"}
	ps.Player.JumpSpool = &catalog.JumpSpoolState{
		TargetSystemID: targetID, Remaining: spoolSec(ps),
		Duration: spoolSec(ps), FuelCost: fuelCost,
		TransitDuration: float64(catalog.ComputeJumpDurationSec(dist, isGulf, relayLinked || fling)),
		IsRelayJump:     relayLinked, TollCredits: toll, HullCost: hullCost,
	}
	return nil
}

func (w *World) enterJumpTransitLocked(ps *PlayerSession) {
	sp := ps.Player.JumpSpool
	if sp == nil {
		return
	}
	prev := w.stars[ps.CurrentSystemID]
	target := w.stars[sp.TargetSystemID]
	ps.Player.JumpSpool, ps.Player.Aim = nil, nil
	if err := w.groundHoldsShipLocked(ps); err != nil {
		w.pushEvent(ps, "warn", "Jump aborted. "+err.Message)
		return
	}
	if sp.IsRelayJump && !w.departByRelayLocked(ps, prev, target, sp.FuelCost, sp.FuelFrom, sp.TollCredits) {
		return
	}
	if sp.HullCost > 0 {
		if ps.Player.Hull <= sp.HullCost {
			w.pushEvent(ps, "warn", "Jump aborted: your hull would not survive the black hole.")
			return
		}
		ps.Player.Hull -= sp.HullCost
	}
	if !sp.IsRelayJump {
		ps.Player.Fuel = math.Max(0, ps.Player.Fuel-float64(sp.FuelCost))
	}
	standDown(&ps.Player)
	ps.Player.JumpTransit = newTransit(prev, target, sp.TransitDuration, sp.IsRelayJump, sp.Stops)
	ps.Player.JumpTransit.FuelFrom = sp.FuelFrom
	w.leaveCrewLocked(ps)
	w.saveSystemDeltaLocked(context.Background(), prev.ID)
	w.savePlayerLocked(context.Background(), ps)
}

func (w *World) completeTransitArrivalLocked(ps *PlayerSession) {
	jt := ps.Player.JumpTransit
	if jt == nil {
		return
	}
	ps.Player.JumpTransit = nil
	ps.CurrentSystemID = jt.TargetSystemID
	target := w.stars[jt.TargetSystemID]
	w.ensureSystem(target.ID)
	ang := math.Atan2(jt.FromY-target.Y, jt.FromX-target.X)
	arrival := catalog.Rules.Map.ArrivalRadius * universe.SystemScale(target)
	ps.Player.X, ps.Player.Y = math.Cos(ang)*arrival, math.Sin(ang)*arrival
	ps.Player.VX, ps.Player.VY = -math.Cos(ang)*65, -math.Sin(ang)*65
	ps.Player.Angle = ang + math.Pi
	ps.Player.EmergenceFlash = 1.0
	ps.crossedGulf(jt, target)
	w.pushEvent(ps, "success", "Arrived in "+target.Name+".")
	loseTrail(&ps.Player)
	for i := range ps.FleetShips {
		if s := &ps.FleetShips[i]; s.State == fleetWing {
			s.TargetSystemID = target.ID
			s.X, s.Y = ps.Player.X-math.Cos(ps.Player.Angle)*150, ps.Player.Y-math.Sin(ps.Player.Angle)*150
		}
	}
	w.meetCrewLocked(ps)
	w.collectStrandedGoodsLocked(ps)
	if w.surveyLocked(ps, target) {
		w.addDataLocked(ps, catalog.ResourceData, catalog.Rules.Research.DataPerChart, "world:survey")
	}
	w.findDeepLocked(ps, target)
	w.savePlayerLocked(context.Background(), ps)
}

// crossedGulf counts a finished jump that crossed a Void Gulf.
func (ps *PlayerSession) crossedGulf(jt *catalog.JumpTransitState, into catalog.StarSystemDef) {
	if !jt.IsGulfCrossing {
		return
	}
	ps.StatsTracker.GulfsCrossed++
	if into.Security != catalog.SecurityCore {
		ps.MilestonesFlags["m4"] = true
	}
}

// pooledLocked counts what the player can use here: the hold, and everything they store in the system.
func (w *World) pooledLocked(ps *PlayerSession, rid catalog.ResourceID, allowLocal bool) int {
	have := ps.Player.Cargo[rid]
	if !allowLocal {
		return have
	}
	sysID := ps.CurrentSystemID
	have += ps.Warehouses[sysID][rid]
	for _, op := range ps.Outposts {
		if op.SystemID == sysID {
			have += op.Storage[rid]
		}
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.SystemID == sysID && st.OwnerID == ps.ID {
			have += st.Storage[rid]
		}
	}
	return have
}

func (w *World) canAffordPooledLocked(ps *PlayerSession, cost map[catalog.ResourceID]int, allowLocal bool) bool {
	for rid, req := range cost {
		if req > 0 && w.pooledLocked(ps, rid, allowLocal) < req {
			return false
		}
	}
	return true
}

func (w *World) consumePooledLocked(ps *PlayerSession, cost map[catalog.ResourceID]int, allowLocal bool, counterAccount string) []store.LedgerEntry {
	sysID := ps.CurrentSystemID
	entries := make([]store.LedgerEntry, 0)
	notTheirs := w.haulGoodsLocked(ps)
	for rid, req := range cost {
		rem := req
		if rem <= 0 {
			continue
		}
		// The hold goes first, but the goods of haul jobs last.
		held := ps.Player.Cargo[rid]
		stored := w.pooledLocked(ps, rid, allowLocal) - held
		fromCargo := min(rem, held, max(held-notTheirs[rid], rem-stored))
		if fromCargo > 0 {
			ps.Player.Cargo[rid] -= fromCargo
			if ps.Player.Cargo[rid] <= 0 {
				delete(ps.Player.Cargo, rid)
			}
			rem -= fromCargo
			entries = append(entries,
				store.LedgerEntry{Account: "player:" + ps.ID, Asset: string(rid), Debit: int64(fromCargo)},
				store.LedgerEntry{Account: counterAccount, Asset: string(rid), Credit: int64(fromCargo)},
			)
		}
		if !allowLocal || rem <= 0 {
			continue
		}
		if take := min(rem, ps.Warehouses[sysID][rid]); take > 0 {
			ps.takeFromWarehouse(sysID, rid, take)
			rem -= take
			entries = append(entries, moveEntries("player:"+ps.ID, counterAccount, string(rid), int64(take))...)
		}
		for i := range ps.Outposts {
			op := &ps.Outposts[i]
			if op.SystemID != sysID || rem <= 0 {
				continue
			}
			take := rem
			if op.Storage[rid] < take {
				take = op.Storage[rid]
			}
			if take > 0 {
				op.Storage[rid] -= take
				if op.Storage[rid] <= 0 {
					delete(op.Storage, rid)
				}
				rem -= take
				entries = append(entries,
					store.LedgerEntry{Account: "player:" + ps.ID, Asset: string(rid), Debit: int64(take)},
					store.LedgerEntry{Account: counterAccount, Asset: string(rid), Credit: int64(take)},
				)
			}
		}
		for i := range w.sharedStructures {
			st := &w.sharedStructures[i]
			if st.SystemID != sysID || st.OwnerID != ps.ID || rem <= 0 {
				continue
			}
			take := rem
			if st.Storage[rid] < take {
				take = st.Storage[rid]
			}
			if take > 0 {
				st.Storage[rid] -= take
				if st.Storage[rid] <= 0 {
					delete(st.Storage, rid)
				}
				rem -= take
				entries = append(entries,
					store.LedgerEntry{Account: "player:" + ps.ID, Asset: string(rid), Debit: int64(take)},
					store.LedgerEntry{Account: counterAccount, Asset: string(rid), Credit: int64(take)},
				)
				if w.store != nil {
					js, _ := json.Marshal(st.ModularStructure)
					w.saved("station", w.store.SaveSharedStructure(context.Background(), *st, string(js)))
				}
			}
		}
	}
	return entries
}

func (w *World) placeOutpostLocked(ps *PlayerSession, star catalog.StarSystemDef, pl catalog.PlanetBody) {
	ps.Outposts = append(ps.Outposts, catalog.OutpostState{
		ID: fmt.Sprintf("outpost-%d", ps.NextOutpostID), PlanetID: pl.ID, PlanetName: pl.Name, SystemID: star.ID, SystemName: star.Name,
		Tier: catalog.OutpostTierOutpost, PrimaryResource: pl.PrimaryResource, SecondaryResource: pl.SecondaryResource,
		Richness: pl.Richness, ExtractorLevel: 1, Storage: make(map[catalog.ResourceID]int), StorageCapacity: catalog.Rules.Outpost.BaseStorage,
	})
	ps.NextOutpostID++
	planet.InitOutpost(&ps.Outposts[len(ps.Outposts)-1], w.planetLocked(pl.ID).profile)
	w.settleLocked(pl.ID, ps)
}

func (w *World) upgradeOutpostLocked(ps *PlayerSession, outpostID string, track catalog.OutpostUpgradeTrack) *CmdError {
	var op *catalog.OutpostState
	for i := range ps.Outposts {
		if ps.Outposts[i].ID == outpostID {
			op = &ps.Outposts[i]
			break
		}
	}
	if op == nil {
		return &CmdError{Code: "INVALID_INPUT", Message: "Outpost not found."}
	}
	if op.Tier == catalog.OutpostTierColony {
		return &CmdError{Code: "INVALID_INPUT", Message: "A colony grows by building on its ground."}
	}
	maxLvl := catalog.OutpostUpgradeMaxLevel(track)
	if maxLvl <= 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown upgrade track."}
	}
	var curLvl int
	switch track {
	case catalog.UpgradeExtractor:
		curLvl = op.ExtractorLevel
	case catalog.UpgradeRefinery:
		curLvl = op.RefineryLevel
	case catalog.UpgradeDefense:
		curLvl = op.DefenseLevel
	}
	if curLvl >= maxLvl {
		return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("%s already at max level.", track)}
	}
	cost := catalog.OutpostUpgradeCost(track, curLvl, op.BuildPercent, ps.effect("buildCost"))
	if ps.Player.Credits < cost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr to upgrade %s.", cost, track)}
	}
	ps.Player.Credits -= cost
	op.StorageCapacity += catalog.Rules.Outpost.Upgrades[track].StoragePerLevel
	switch track {
	case catalog.UpgradeExtractor:
		op.ExtractorLevel++
	case catalog.UpgradeRefinery:
		op.RefineryLevel++
		op.FuelCapacity = float64(op.RefineryLevel) * catalog.Rules.Outpost.FuelCapacityPerRefineryLevel
	case catalog.UpgradeDefense:
		op.DefenseLevel++
	}
	w.recordLedger(context.Background(), "upgrade_outpost", []store.LedgerEntry{
		{Account: "player:" + ps.ID, Asset: "credits", Debit: cost},
		{Account: "npc:treasury", Asset: "credits", Credit: cost},
	})
	w.pushEvent(ps, "success", fmt.Sprintf("Upgraded %s %s to L%d.", op.PlanetName, track, curLvl+1))
	return nil
}

func (w *World) collectOutpostLocked(ps *PlayerSession, stats catalog.ComputedShipStats, outpostID string) *CmdError {
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.ID != outpostID || op.SystemID != ps.CurrentSystemID {
			continue
		}
		// A colony's people keep what they will need soon.
		kept := map[catalog.ResourceID]int{}
		if op.Tier == catalog.OutpostTierColony {
			for rid, n := range op.Storage {
				keep := min(n, planet.Reserve(op, rid))
				if rid == catalog.Town.Care.Part {
					keep = n // they were put there for repairs
				}
				if keep > 0 {
					kept[rid] = keep
					if op.Storage[rid] -= keep; op.Storage[rid] == 0 {
						delete(op.Storage, rid)
					}
				}
			}
		}
		there := modular.ComputeStorageVolume(op.Storage)
		w.transferLootLocked(ps, stats, op.Storage)
		left := modular.ComputeStorageVolume(op.Storage)
		for rid, n := range kept {
			op.Storage[rid] += n
		}
		switch {
		case there == 0:
			return &CmdError{Code: "INVALID_INPUT", Message: "There is nothing to collect yet."}
		case left == there:
			return &CmdError{Code: "CARGO_FULL", Message: "Make room in your hold first."}
		}
		return nil
	}
	return &CmdError{Code: "INVALID_INPUT", Message: "Outpost not found in current system."}
}

func (w *World) refuelAtOutpostLocked(ps *PlayerSession, stats catalog.ComputedShipStats, outpostID string) *CmdError {
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		if op.ID != outpostID || op.SystemID != ps.CurrentSystemID {
			continue
		}
		if op.RefineryLevel <= 0 || op.FuelStock < 0.5 {
			return &CmdError{Code: "INVALID_INPUT", Message: "Outpost refinery has no fuel stock."}
		}
		missing := math.Max(0, stats.MaxFuel-ps.Player.Fuel)
		if missing < 0.5 {
			return nil
		}
		take := math.Min(missing, op.FuelStock)
		op.FuelStock -= take
		ps.Player.Fuel += take
		w.pushEvent(ps, "success", fmt.Sprintf("Refueled +%.0f fuel from %s.", take, op.PlanetName))
		return nil
	}
	return &CmdError{Code: "INVALID_INPUT", Message: "Outpost not found in current system."}
}

// stationSiteLocked is a place clear of the star and of the stations already there.
func (w *World) stationSiteLocked(sysID string) (float64, float64) {
	return w.clearSiteLocked(sysID, 175, 150)
}

// clearSiteLocked finds one at least so far from the star, and from all else that stays in its place.
func (w *World) clearSiteLocked(sysID string, out, gap float64) (float64, float64) {
	sys := &w.ensureSystem(sysID).State
	var x, y float64
	for try := range 120 {
		angle := 0.7 + float64(try)*0.42
		r := sys.Star.StarRadius + out + float64(try%3)*85 + float64(try/15)*170
		x, y = math.Cos(angle)*r, math.Sin(angle)*r
		clear := !slices.ContainsFunc(sys.Stations, func(s catalog.StationEntity) bool { return math.Hypot(s.X-x, s.Y-y) < gap }) &&
			!slices.ContainsFunc(w.sharedStructures, func(s catalog.SharedModularStructure) bool {
				return s.SystemID == sysID && math.Hypot(s.X-x, s.Y-y) < gap-10
			})
		w.monumentsNearLocked(sysID, func(m catalog.SpaceMonument) { clear = clear && math.Hypot(m.X-x, m.Y-y) >= monumentGap })
		if l := w.landmarkViewLocked(sysID); l != nil {
			clear = clear && math.Hypot(l.X-x, l.Y-y) >= gap
		}
		if clear {
			break
		}
	}
	return x, y
}

func (w *World) buildStructureLocked(ps *PlayerSession, name string, grid map[string]catalog.GridTileType) *CmdError {
	if err := w.nobodyBuildsLocked(ps.CurrentSystemID); err != nil {
		return err
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > maxStructureName {
		return &CmdError{Code: "INVALID_INPUT", Message: "Structure name must be 1-48 characters."}
	}
	if !w.mayNameLocked(ps) { // they can build, and the name comes from the game
		trimmed = ""
	} else if err := w.mayWriteLocked(ps, trimmed, TextName); err != nil {
		return err
	}
	unlocked := make(map[catalog.ResearchID]bool, len(ps.UnlockedResearch))
	for _, r := range ps.UnlockedResearch {
		unlocked[r] = true
	}
	val := modular.ValidateModularGrid(grid, unlocked)
	if !val.Valid {
		return &CmdError{Code: "GRID_INVALID", Message: val.Errors[0]}
	}
	if ps.Player.Credits < val.TotalCreditCost {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits for structure."}
	}
	if !w.canAffordPooledLocked(ps, val.TotalOreCost, true) {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient ore in cargo or local depots."}
	}
	ps.Player.Credits -= val.TotalCreditCost
	entries := []store.LedgerEntry{
		{Account: "player:" + ps.ID, Asset: "credits", Debit: val.TotalCreditCost},
		{Account: "npc:construction", Asset: "credits", Credit: val.TotalCreditCost},
	}
	entries = append(entries, w.consumePooledLocked(ps, val.TotalOreCost, true, "npc:construction")...)
	w.recordLedger(context.Background(), "build_structure", entries)

	gridCopy := make(map[string]catalog.GridTileType, len(grid))
	for k, v := range grid {
		gridCopy[k] = v
	}
	x, y := w.stationSiteLocked(ps.CurrentSystemID)
	st := catalog.SharedModularStructure{
		ModularStructure: catalog.ModularStructure{
			ID: w.genID("struct"), Name: trimmed, SystemID: ps.CurrentSystemID,
			X: x, Y: y,
			Grid: gridCopy, Shield: val.MaxShield, MaxShield: val.MaxShield,
			HasJumpRelay: val.HasJumpRelay, HasMarket: val.HasMarket, HasShipyard: val.HasShipyard,
			StorageCapacity: val.StorageCapacity, TurretDPS: val.TurretDPS,
			Storage:      make(map[catalog.ResourceID]int),
			RelayRangeLY: relayRange(val.HasJumpRelay),
		},
		OwnerID: ps.ID, OwnerCallsign: ps.Callsign, AccessMode: catalog.AccessPublic, TollCredits: 0,
	}
	if trimmed == "" {
		st.Name = plainName(st.ID)
	}
	w.sharedStructures = append(w.sharedStructures, st)
	if w.store != nil {
		js, _ := json.Marshal(st.ModularStructure)
		w.saved("station", w.store.SaveSharedStructure(context.Background(), st, string(js)))
	}
	ps.MilestonesFlags["m8"] = true
	if val.HasJumpRelay {
		ps.MilestonesFlags["m9"] = true
	}
	return nil
}

func (w *World) updateStructureGridLocked(ps *PlayerSession, structureID string, grid map[string]catalog.GridTileType) *CmdError {
	var target *catalog.SharedModularStructure
	for i := range w.sharedStructures {
		s := &w.sharedStructures[i]
		if s.ID == structureID && s.SystemID == ps.CurrentSystemID && s.OwnerID == ps.ID {
			target = s
			break
		}
	}
	if target == nil {
		return &CmdError{Code: "FORBIDDEN", Message: "Owned structure not found in current system."}
	}
	unlocked := make(map[catalog.ResearchID]bool, len(ps.UnlockedResearch))
	for _, r := range ps.UnlockedResearch {
		unlocked[r] = true
	}
	val := modular.ValidateModularGrid(grid, unlocked)
	if !val.Valid {
		return &CmdError{Code: "GRID_INVALID", Message: val.Errors[0]}
	}
	if err := modular.ValidateStorageResize(modular.ComputeStorageVolume(target.Storage), val.StorageCapacity); err != nil {
		return &CmdError{Code: "GRID_INVALID", Message: err.Error()}
	}
	deltaCr, deltaOre := modular.ComputeGridUpgradeDeltaCost(target.Grid, grid)
	if ps.Player.Credits < deltaCr {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr for grid upgrade.", deltaCr)}
	}
	if !w.canAffordPooledLocked(ps, deltaOre, true) {
		return &CmdError{Code: "INSUFFICIENT_ORE", Message: "Insufficient ore in cargo or local depots."}
	}
	ps.Player.Credits -= deltaCr
	entries := []store.LedgerEntry{}
	if deltaCr > 0 {
		entries = append(entries,
			store.LedgerEntry{Account: "player:" + ps.ID, Asset: "credits", Debit: deltaCr},
			store.LedgerEntry{Account: "npc:construction", Asset: "credits", Credit: deltaCr},
		)
	}
	entries = append(entries, w.consumePooledLocked(ps, deltaOre, true, "npc:construction")...)
	if len(entries) > 0 {
		w.recordLedger(context.Background(), "upgrade_structure", entries)
	}
	gridCopy := make(map[string]catalog.GridTileType, len(grid))
	for k, v := range grid {
		gridCopy[k] = v
	}
	target.Grid = gridCopy
	target.MaxShield = val.MaxShield
	if target.Shield > val.MaxShield {
		target.Shield = val.MaxShield
	}
	if target.HasJumpRelay != val.HasJumpRelay {
		target.RelayRangeLY = relayRange(val.HasJumpRelay)
	}
	target.HasJumpRelay = val.HasJumpRelay
	target.HasMarket = val.HasMarket
	target.HasShipyard = val.HasShipyard
	target.StorageCapacity = val.StorageCapacity
	target.TurretDPS = val.TurretDPS
	if val.HasJumpRelay {
		ps.MilestonesFlags["m9"] = true
	}
	if w.store != nil {
		js, _ := json.Marshal(target.ModularStructure)
		w.saved("station", w.store.SaveSharedStructure(context.Background(), *target, string(js)))
	}
	w.pushEvent(ps, "success", "Updated "+target.Name+" modular grid.")
	return nil
}

func (w *World) decommissionStructureLocked(ps *PlayerSession, stats catalog.ComputedShipStats, structureID string) *CmdError {
	idx := -1
	for i := range w.sharedStructures {
		if w.sharedStructures[i].ID == structureID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return &CmdError{Code: "INVALID_INPUT", Message: "Structure not found."}
	}
	if w.sharedStructures[idx].OwnerID != ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "You can only recycle stations you own."}
	}
	for _, qty := range w.sharedStructures[idx].Storage {
		if qty > 0 {
			return &CmdError{Code: "INVALID_INPUT", Message: "Empty station cargo vault before recycling this station."}
		}
	}

	st := w.removeStationLocked(idx, ps.ID)
	refundCr, refundOre := modular.ComputeStructureSalvageRefund(st.Grid)
	entries := make([]store.LedgerEntry, 0)
	if refundCr > 0 {
		ps.Player.Credits += refundCr
		entries = append(entries,
			store.LedgerEntry{Account: "npc:construction", Asset: "credits", Debit: refundCr},
			store.LedgerEntry{Account: "player:" + ps.ID, Asset: "credits", Credit: refundCr},
		)
	}

	if ps.Player.Cargo == nil {
		ps.Player.Cargo = make(map[catalog.ResourceID]int)
	}
	parts := make([]string, 0)
	for _, rid := range catalog.ResourceOrder {
		rem := refundOre[rid]
		if rem <= 0 {
			continue
		}
		resDef, ok := catalog.Resources[rid]
		if !ok {
			continue
		}
		recovered := 0

		if st.SystemID == ps.CurrentSystemID {
			freeCargo := stats.CargoCapacity - modular.ComputeStorageVolume(ps.Player.Cargo)
			take := int(math.Floor((freeCargo + 1e-9) / resDef.VolumePerUnit))
			if take > rem {
				take = rem
			}
			if take > 0 {
				ps.Player.Cargo[rid] += take
				rem -= take
				recovered += take
			}
		}

		if rem > 0 {
			for i := range ps.Outposts {
				op := &ps.Outposts[i]
				if op.SystemID != st.SystemID || rem <= 0 {
					continue
				}
				if op.Storage == nil {
					op.Storage = make(map[catalog.ResourceID]int)
				}
				freeOp := op.StorageCapacity - modular.ComputeStorageVolume(op.Storage)
				take := int(math.Floor((freeOp + 1e-9) / resDef.VolumePerUnit))
				if take > rem {
					take = rem
				}
				if take > 0 {
					op.Storage[rid] += take
					rem -= take
					recovered += take
				}
			}
		}

		if rem > 0 {
			for i := range w.sharedStructures {
				other := &w.sharedStructures[i]
				if other.SystemID != st.SystemID || other.OwnerID != ps.ID || rem <= 0 {
					continue
				}
				if other.Storage == nil {
					other.Storage = make(map[catalog.ResourceID]int)
				}
				freeSt := other.StorageCapacity - modular.ComputeStorageVolume(other.Storage)
				take := int(math.Floor((freeSt + 1e-9) / resDef.VolumePerUnit))
				if take > rem {
					take = rem
				}
				if take > 0 {
					other.Storage[rid] += take
					rem -= take
					recovered += take
					if w.store != nil {
						js, _ := json.Marshal(other.ModularStructure)
						w.saved("station", w.store.SaveSharedStructure(context.Background(), *other, string(js)))
					}
				}
			}
		}

		if recovered > 0 {
			entries = append(entries,
				store.LedgerEntry{Account: "npc:construction", Asset: string(rid), Debit: int64(recovered)},
				store.LedgerEntry{Account: "player:" + ps.ID, Asset: string(rid), Credit: int64(recovered)},
			)
			parts = append(parts, fmt.Sprintf("+%d %s", recovered, resDef.ShortName))
		}
	}

	if len(entries) > 0 {
		w.recordLedger(context.Background(), "decommission_structure", entries)
	}
	oreSuffix := ""
	if len(parts) > 0 {
		oreSuffix = ", " + strings.Join(parts, ", ")
	}
	w.pushEvent(ps, "success", fmt.Sprintf("Recycled %s (+%d cr%s).", st.Name, refundCr, oreSuffix))
	return nil
}

func (w *World) validateFleetAssignmentLocked(ps *PlayerSession, role catalog.AutomatedShipRole, homeID, targetID string, resID catalog.ResourceID) (catalog.ResourceID, *CmdError) {
	_, okHome := w.stars[homeID]
	target, okTgt := w.stars[targetID]
	if !okHome || !okTgt {
		return catalog.ResourceFerrite, &CmdError{Code: "INVALID_INPUT", Message: "Unknown star system."}
	}
	if !ps.knows(homeID) || !ps.knows(targetID) {
		return catalog.ResourceFerrite, &CmdError{Code: "FORBIDDEN", Message: "Both systems must be charted first."}
	}
	if far := max(w.stars[homeID].DistanceLY, target.DistanceLY); far > catalog.Rules.Galaxy.OuterLY {
		if joined := w.relayNetworkLocked(ps.ID); !joined[homeID] || !joined[targetID] {
			return catalog.ResourceFerrite, &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Past %.0f LY from Cradle Prime, AI ships only work in systems on your relay network.", catalog.Rules.Galaxy.OuterLY)}
		}
	}
	if (role == catalog.RoleMiner || role == catalog.RoleHauler) && !w.hasSystemMarket(ps, homeID) {
		return catalog.ResourceFerrite, &CmdError{Code: "INVALID_INPUT", Message: "Home system lacks a Trade Exchange market."}
	}
	if resID == "" {
		resID = catalog.ResourceFerrite
	}
	if role == catalog.RoleMiner {
		if !catalog.IsResourceMineableInSecurity(resID, target.Security) {
			return resID, &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("%s cannot be mined by AI in %s.", resID, target.Security)}
		}
		if w.reserveLocked(targetID, resID) == nil {
			return resID, &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("There is no %s in %s.", catalog.Resources[resID].Name, target.Name)}
		}
		return resID, nil
	}
	if role == catalog.RoleHauler {
		if _, ok := catalog.Resources[resID]; !ok || resID == catalog.ResourceRelic {
			return catalog.ResourceFerrite, &CmdError{Code: "INVALID_INPUT", Message: "AI Haulers cannot haul Precursor Relics."}
		}
		return resID, nil
	}
	if _, ok := catalog.Resources[resID]; !ok {
		resID = catalog.ResourceFerrite
	}
	return resID, nil
}

// roleResearch is the project that allows each kind of AI ship.
var roleResearch = map[catalog.AutomatedShipRole]catalog.ResearchID{
	catalog.RoleMiner:  catalog.ResearchFleetAI,
	catalog.RoleHauler: catalog.ResearchAutomatedFreight,
	catalog.RoleEscort: catalog.ResearchPatrolEscorts,
}

func (w *World) commissionFleetShipLocked(ps *PlayerSession, inst *SystemInstance, role catalog.AutomatedShipRole, homeID, targetID string, resID catalog.ResourceID) *CmdError {
	if need := roleResearch[role]; need != "" && !hasResearch(ps, need) {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Research %s first.", catalog.ResearchTree[need].Name)}
	}
	if !w.hasDockedShipyard(ps, inst) {
		return &CmdError{Code: "NOT_DOCKED", Message: "Dock at a Shipyard to commission AI ships."}
	}
	def, ok := catalog.FleetShipDefs[role]
	if !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown fleet role."}
	}
	if limit := fleetLimit(ps); len(ps.FleetShips) >= limit {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can run %d AI ships. Research raises the limit.", limit)}
	}
	resolvedRes, err := w.validateFleetAssignmentLocked(ps, role, homeID, targetID, resID)
	if err != nil {
		return err
	}
	if ps.Player.Credits < def.CostCredits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr to commission %s.", def.CostCredits, def.Name)}
	}
	ps.Player.Credits -= def.CostCredits
	idNum := ps.NextFleetID
	ps.NextFleetID++
	state := "mining"
	dur := minerCycleSec
	if role == catalog.RoleHauler {
		state = "loading"
		dur = haulerLoadSec
	} else if role == catalog.RoleEscort {
		state = "patrolling"
		dur = escortPatrolSec
	}
	spawnX, spawnY := 0.0, 0.0
	if targetID == ps.CurrentSystemID || homeID == ps.CurrentSystemID {
		spawnX = ps.Player.X + 48
		spawnY = ps.Player.Y + 24
	}
	ps.FleetShips = append(ps.FleetShips, catalog.AutomatedShip{
		ID: fmt.Sprintf("ship-%d", idNum), Name: fmt.Sprintf("%s #%d", def.Name, idNum),
		Role: role, HomeSystemID: homeID, TargetSystemID: targetID, ResourceID: resolvedRes,
		State: state, CycleProgress: 0, CycleDuration: dur, CargoCapacity: def.CargoCapacity,
		Cargo: make(map[catalog.ResourceID]int),
		X:     spawnX, Y: spawnY,
	})
	ps.MilestonesFlags["m10"] = true
	w.recordLedger(context.Background(), "commission_fleet", []store.LedgerEntry{
		{Account: "player:" + ps.ID, Asset: "credits", Debit: def.CostCredits},
		{Account: "npc:shipyard", Asset: "credits", Credit: def.CostCredits},
	})
	w.manShipsLocked(ps)
	w.pushEvent(ps, "success", fmt.Sprintf("Commissioned %s #%d. Its captain is %s.", def.Name, idNum, ps.captainOf(fmt.Sprintf("ship-%d", idNum)).Name))
	return nil
}

func (w *World) reassignFleetShipLocked(ps *PlayerSession, shipID, homeID, targetID string, resID catalog.ResourceID) *CmdError {
	for i := range ps.FleetShips {
		ship := &ps.FleetShips[i]
		if ship.ID != shipID {
			continue
		}
		if resID == "" {
			resID = ship.ResourceID
		}
		resolvedRes, err := w.validateFleetAssignmentLocked(ps, ship.Role, homeID, targetID, resID)
		if err != nil {
			return err
		}
		w.rerouteLocked(ps, ship, homeID, targetID)
		ship.HomeSystemID = homeID
		ship.TargetSystemID = targetID
		ship.ResourceID = resolvedRes
		return nil
	}
	return &CmdError{Code: "INVALID_INPUT", Message: "Fleet ship not found."}
}

func (w *World) recallFleetShipLocked(ps *PlayerSession, shipID string) *CmdError {
	for i := range ps.FleetShips {
		ship := &ps.FleetShips[i]
		if ship.ID != shipID {
			continue
		}
		if isRecalled(ship) {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("%s has been recalled already.", ship.Name)}
		}
		w.recallLocked(ps, ship)
		msg := "%s is flying home to %s."
		if ship.State == "parked" {
			msg = "%s waits for you at %s."
		}
		w.pushEvent(ps, "info", fmt.Sprintf(msg, ship.Name, w.stars[ship.HomeSystemID].Name))
		return nil
	}
	return &CmdError{Code: "INVALID_INPUT", Message: "Fleet ship not found."}
}

// decommissionFleetShipLocked scraps a waiting AI ship next to the player, who takes what they
// want of its cargo. The rest is lost.
func (w *World) decommissionFleetShipLocked(ps *PlayerSession, stats catalog.ComputedShipStats, shipID string, take map[catalog.ResourceID]int) *CmdError {
	for i := range ps.FleetShips {
		if ps.FleetShips[i].ID != shipID {
			continue
		}
		ship := ps.FleetShips[i]
		if ship.State != "parked" {
			return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("Recall %s first.", ship.Name)}
		}
		if ship.HomeSystemID != ps.CurrentSystemID {
			return &CmdError{Code: "OUT_OF_RANGE", Message: fmt.Sprintf("Go to %s to scrap %s.", w.stars[ship.HomeSystemID].Name, ship.Name)}
		}
		for rid, n := range take {
			if n < 0 || n > ship.Cargo[rid] {
				return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("%s does not carry that much.", ship.Name)}
			}
		}
		if modular.ComputeStorageVolume(ps.Player.Cargo)+modular.ComputeStorageVolume(take) > stats.CargoCapacity+1e-9 {
			return &CmdError{Code: "CARGO_FULL", Message: "That does not fit in your hold."}
		}
		for rid, n := range take {
			if n > 0 {
				ps.Player.Cargo[rid] += n
				w.recordLedger(context.Background(), "scrap_cargo", moveEntries("world:fleet", "player:"+ps.ID, string(rid), int64(n)))
			}
		}
		refund := int64(math.Round(float64(catalog.FleetShipDefs[ship.Role].CostCredits) * catalog.Rules.Fleet.DecommissionRefundShare))
		ps.FleetShips = append(ps.FleetShips[:i], ps.FleetShips[i+1:]...)
		w.manShipsLocked(ps)
		ps.Player.Credits += refund
		w.recordLedger(context.Background(), "decommission_fleet", []store.LedgerEntry{
			{Account: "npc:shipyard", Asset: "credits", Debit: refund},
			{Account: "player:" + ps.ID, Asset: "credits", Credit: refund},
		})
		w.pushEvent(ps, "info", fmt.Sprintf("Decommissioned %s (+%d cr).", ship.Name, refund))
		return nil
	}
	return &CmdError{Code: "INVALID_INPUT", Message: "Fleet ship not found."}
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
func containsStr(list []string, target string) bool {
	for _, x := range list {
		if x == target {
			return true
		}
	}
	return false
}
