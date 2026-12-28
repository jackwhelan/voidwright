package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

type PlayerSession struct {
	ID               string
	Callsign         string
	Online           bool
	CurrentSystemID  string
	Player           catalog.PlayerState
	Charted          map[string]bool
	Outposts         []catalog.OutpostState
	FleetShips       []catalog.AutomatedShip
	UnlockedResearch []catalog.ResearchID
	Events           []catalog.TelemetryEvent
	StatsTracker     catalog.StatsTracker
	MilestonesFlags  map[string]bool
	BountyKills      map[string]int // accepted bounty contract ID -> kills so far
	ScanPulse        *catalog.ScanPulseEffect
	NextEventID      int
	NextOutpostID    int
	NextFleetID      int
	Dirty            bool
}

type SystemInstance struct {
	State     catalog.ActiveSystemState
	TimeScale float64 // Phase 4 TiDi hook (default 1.0)
}

type CmdError struct {
	Code    string
	Message string
}

func (e *CmdError) Error() string { return e.Message }

// BroadcastEvent is delivered to broadcastFn while the world lock is held, so
// handlers must not call back into World.
type BroadcastEvent struct {
	Type       string
	Recipients map[string]bool // player IDs to deliver to; nil = everyone
	Payload    interface{}
}

type World struct {
	mu               sync.RWMutex
	worldSeed        uint32
	tickHz           int
	simTime          float64
	macroAccum       float64
	replenishAccum   float64
	flushAccum       float64
	store            store.Store
	stars            map[string]catalog.StarSystemDef
	starList         []catalog.StarSystemDef
	clusters         []catalog.ClusterSummary
	systems          map[string]*SystemInstance
	players          map[string]*PlayerSession
	markets          map[string]map[catalog.ResourceID]float64
	discoveries      map[string]catalog.SystemDiscovery
	sharedStructures []catalog.SharedModularStructure
	orders           []catalog.MarketOrder
	contracts        []catalog.ContractItem
	bpcs             map[string][]catalog.BlueprintCopy
	chat             []catalog.ChatMessage
	nextID           int64
	nextProjID       int64
	nextWreckID      int64
	ledgerTxTotal    int64
	broadcastFn      func(BroadcastEvent)
}

func NewWorld(worldSeed uint32, tickHz int, st store.Store) (*World, error) {
	if tickHz <= 0 {
		tickHz = 20
	}
	uni := universe.GenerateArchipelago(worldSeed, 1)
	starList := make([]catalog.StarSystemDef, 0, len(uni.Stars))
	for _, s := range uni.Stars {
		starList = append(starList, s)
	}
	w := &World{
		worldSeed:        worldSeed,
		tickHz:           tickHz,
		store:            st,
		stars:            uni.Stars,
		starList:         starList,
		clusters:         uni.Clusters,
		systems:          make(map[string]*SystemInstance),
		players:          make(map[string]*PlayerSession),
		markets:          make(map[string]map[catalog.ResourceID]float64),
		discoveries:      make(map[string]catalog.SystemDiscovery),
		sharedStructures: make([]catalog.SharedModularStructure, 0),
		orders:           make([]catalog.MarketOrder, 0),
		contracts:        make([]catalog.ContractItem, 0),
		bpcs:             make(map[string][]catalog.BlueprintCopy),
		chat:             make([]catalog.ChatMessage, 0),
		nextID:           time.Now().UnixMilli(),
		nextProjID:       1,
		nextWreckID:      1,
	}
	if err := w.loadFromStore(context.Background()); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *World) SetBroadcast(fn func(BroadcastEvent)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.broadcastFn = fn
}

func (w *World) genID(prefix string) string {
	w.nextID++
	return fmt.Sprintf("%s-%d", prefix, w.nextID)
}

func (w *World) loadFromStore(ctx context.Context) error {
	if w.store == nil {
		return nil
	}
	deltas, err := w.store.LoadAllSystemDeltas(ctx)
	if err != nil {
		return err
	}
	for sysID, js := range deltas {
		star, ok := w.stars[sysID]
		if !ok {
			continue
		}
		var d catalog.SystemDelta
		if json.Unmarshal([]byte(js), &d) == nil {
			w.systems[sysID] = &SystemInstance{State: universe.HydrateStarSystem(star, &d), TimeScale: 1.0}
		}
	}
	if disc, err := w.store.LoadDiscoveries(ctx); err == nil {
		w.discoveries = disc
	}
	if ss, err := w.store.LoadSharedStructures(ctx); err == nil {
		w.sharedStructures = ss
	}
	if ord, err := w.store.LoadOpenMarketOrders(ctx); err == nil {
		w.orders = ord
	}
	if ct, err := w.store.LoadContracts(ctx); err == nil {
		w.contracts = ct
	}
	if bp, err := w.store.LoadBPCs(ctx); err == nil {
		w.bpcs = bp
	}
	if ch, err := w.store.LoadRecentChat(ctx, 50); err == nil {
		w.chat = ch
	}

	// Restore players (including IN_TRANSIT jumps surviving restart!)
	recs, err := w.store.ListPlayers(ctx)
	if err != nil {
		return err
	}
	for _, r := range recs {
		ps := w.newDefaultSession(r.ID, r.Callsign)
		if r.StateJSON != "" {
			var saved persistedPlayerState
			if json.Unmarshal([]byte(r.StateJSON), &saved) == nil {
				ps.CurrentSystemID = saved.CurrentSystemID
				ps.Player = saved.Player
				if ps.Player.Cargo == nil {
					ps.Player.Cargo = make(map[catalog.ResourceID]int)
				}
				if ps.Player.Equipped == nil {
					ps.Player.Equipped = defaultEquipped()
				}
				if saved.Charted != nil {
					ps.Charted = saved.Charted
				}
				if saved.Outposts != nil {
					ps.Outposts = saved.Outposts
				}
				if saved.FleetShips != nil {
					ps.FleetShips = saved.FleetShips
				}
				if saved.UnlockedResearch != nil {
					ps.UnlockedResearch = saved.UnlockedResearch
				}
				ps.StatsTracker = saved.StatsTracker
				if saved.MilestonesFlags != nil {
					ps.MilestonesFlags = saved.MilestonesFlags
				}
				if saved.BountyKills != nil {
					ps.BountyKills = saved.BountyKills
				}
				if saved.NextOutpostID > 0 {
					ps.NextOutpostID = saved.NextOutpostID
				}
				if saved.NextFleetID > 0 {
					ps.NextFleetID = saved.NextFleetID
				}
			}
		}
		if r.InTransitJSON != "" {
			var jt catalog.JumpTransitState
			if json.Unmarshal([]byte(r.InTransitJSON), &jt) == nil {
				ps.Player.JumpTransit = &jt
			}
		}
		if _, ok := w.stars[ps.CurrentSystemID]; !ok {
			ps.CurrentSystemID = catalog.CoreHomeSystemID
		}
		w.ensureSystem(ps.CurrentSystemID)
		w.players[ps.ID] = ps
	}
	return nil
}

type persistedPlayerState struct {
	CurrentSystemID  string                    `json:"currentSystemId"`
	Player           catalog.PlayerState       `json:"player"`
	Charted          map[string]bool           `json:"charted"`
	Outposts         []catalog.OutpostState    `json:"outposts"`
	FleetShips       []catalog.AutomatedShip   `json:"fleetShips"`
	UnlockedResearch []catalog.ResearchID      `json:"unlockedResearch"`
	StatsTracker     catalog.StatsTracker      `json:"statsTracker"`
	MilestonesFlags  map[string]bool           `json:"milestonesFlags"`
	BountyKills      map[string]int            `json:"bountyKills,omitempty"`
	NextOutpostID    int                       `json:"nextOutpostId"`
	NextFleetID      int                       `json:"nextFleetId"`
}

func defaultEquipped() map[catalog.ModuleSlot]string {
	return map[catalog.ModuleSlot]string{
		catalog.SlotDrive:   "drive_t1",
		catalog.SlotTank:    "tank_t1",
		catalog.SlotScanner: "scanner_t1",
		catalog.SlotShield:  "shield_t1",
		catalog.SlotMining:  "mining_t1",
		catalog.SlotWeapon:  "weapon_t1",
	}
}

func (w *World) newDefaultSession(id, callsign string) *PlayerSession {
	charted := make(map[string]bool)
	for _, s := range w.stars {
		if s.Security == catalog.SecurityCore {
			charted[s.ID] = true
		}
	}
	sys := w.ensureSystem(catalog.CoreHomeSystemID)
	var sel *string
	if len(sys.State.Asteroids) > 0 {
		v := sys.State.Asteroids[0].ID
		sel = &v
	}
	return &PlayerSession{
		ID:              id,
		Callsign:        callsign,
		CurrentSystemID: catalog.CoreHomeSystemID,
		Player: catalog.PlayerState{
			X: 375, Y: -70, Angle: 0,
			HullID:           catalog.HullVesper,
			OwnedHulls:       []catalog.HullID{catalog.HullVesper},
			Equipped:         defaultEquipped(),
			OwnedModules:     []string{"drive_t1", "tank_t1", "scanner_t1", "shield_t1", "mining_t1", "weapon_t1"},
			Hull:             catalog.Hulls[catalog.HullVesper].MaxHull,
			Shield:           catalog.Modules["shield_t1"].ShieldMax,
			Fuel:             catalog.Modules["tank_t1"].FuelCapacity,
			Credits:          catalog.StarterCredits,
			Cargo:            make(map[catalog.ResourceID]int),
			Order:            catalog.ShipOrder{Type: "IDLE"},
			SelectedTargetID: sel,
			InsuranceTier:    catalog.InsuranceNone,
		},
		Charted:          charted,
		Outposts:         make([]catalog.OutpostState, 0),
		FleetShips:       make([]catalog.AutomatedShip, 0),
		UnlockedResearch: make([]catalog.ResearchID, 0),
		Events:           make([]catalog.TelemetryEvent, 0),
		MilestonesFlags:  make(map[string]bool),
		BountyKills:      make(map[string]int),
		NextEventID:      1,
		NextOutpostID:    1,
		NextFleetID:      1,
	}
}

func (w *World) ensureSystem(sysID string) *SystemInstance {
	if inst, ok := w.systems[sysID]; ok {
		return inst
	}
	star := w.stars[sysID]
	inst := &SystemInstance{State: universe.HydrateStarSystem(star, nil), TimeScale: 1.0}
	w.systems[sysID] = inst
	return inst
}

func (w *World) RegisterNewPlayer(id, callsign string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.newDefaultSession(id, callsign)
	w.pushEvent(ps, "info", fmt.Sprintf("Connected to persistent shard as %s.", callsign))
	w.players[id] = ps
	js, _ := w.marshalPlayerState(ps)
	return js, nil
}

func (w *World) SetPlayerOnline(playerID string, online bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if ps, ok := w.players[playerID]; ok {
		ps.Online = online
		if !online {
			w.savePlayerLocked(context.Background(), ps)
		}
	}
}

func (w *World) GetOnlineCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	c := 0
	for _, p := range w.players {
		if p.Online {
			c++
		}
	}
	return c
}

func (w *World) GetActiveSystemsCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.systems)
}

func (w *World) GetLedgerTxTotal() int64 {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.ledgerTxTotal
}

func (w *World) GetTickHz() int { return w.tickHz }
func (w *World) GetSeed() uint32 { return w.worldSeed }

func (w *World) pushEvent(ps *PlayerSession, severity, msg string) {
	ev := catalog.TelemetryEvent{
		ID:       ps.NextEventID,
		Time:     w.simTime,
		Severity: severity,
		Message:  msg,
	}
	ps.NextEventID++
	ps.Events = append([]catalog.TelemetryEvent{ev}, ps.Events...)
	if len(ps.Events) > 24 {
		ps.Events = ps.Events[:24]
	}
}

func (w *World) recordLedger(ctx context.Context, reason string, entries []store.LedgerEntry) {
	if w.store == nil || len(entries) == 0 {
		return
	}
	txID := w.genID("tx")
	if err := w.store.RecordLedgerTx(ctx, txID, reason, entries, time.Now().UnixMilli()); err == nil {
		w.ledgerTxTotal++
	}
}

func (w *World) marshalPlayerState(ps *PlayerSession) (string, string) {
	st := persistedPlayerState{
		CurrentSystemID:  ps.CurrentSystemID,
		Player:           ps.Player,
		Charted:          ps.Charted,
		Outposts:         ps.Outposts,
		FleetShips:       ps.FleetShips,
		UnlockedResearch: ps.UnlockedResearch,
		StatsTracker:     ps.StatsTracker,
		MilestonesFlags:  ps.MilestonesFlags,
		BountyKills:      ps.BountyKills,
		NextOutpostID:    ps.NextOutpostID,
		NextFleetID:      ps.NextFleetID,
	}
	b, _ := json.Marshal(st)
	jt := ""
	if ps.Player.JumpTransit != nil {
		jb, _ := json.Marshal(ps.Player.JumpTransit)
		jt = string(jb)
	}
	return string(b), jt
}

func (w *World) savePlayerLocked(ctx context.Context, ps *PlayerSession) {
	ps.Dirty = false
	if w.store == nil {
		return
	}
	stateJS, transitJS := w.marshalPlayerState(ps)
	_ = w.store.SavePlayerState(ctx, ps.ID, ps.CurrentSystemID, stateJS, transitJS, time.Now().UnixMilli())
}

func (w *World) saveSystemDeltaLocked(ctx context.Context, sysID string) {
	if w.store == nil {
		return
	}
	inst, ok := w.systems[sysID]
	if !ok {
		return
	}
	fresh := universe.HydrateStarSystem(inst.State.Star, nil)
	curAst := make(map[string]int, len(inst.State.Asteroids))
	for _, a := range inst.State.Asteroids {
		curAst[a.ID] = a.Amount
	}
	astAmounts := make(map[string]int, len(fresh.Asteroids))
	for _, fa := range fresh.Asteroids {
		astAmounts[fa.ID] = curAst[fa.ID]
	}
	aliveDrones := make(map[string]bool, len(inst.State.Drones))
	for _, d := range inst.State.Drones {
		aliveDrones[d.ID] = true
	}
	destroyed := make([]string, 0)
	for _, fd := range fresh.Drones {
		if !aliveDrones[fd.ID] {
			destroyed = append(destroyed, fd.ID)
		}
	}
	salvaged := make([]string, 0)
	for _, d := range inst.State.Derelicts {
		if d.Salvaged {
			salvaged = append(salvaged, d.ID)
		}
	}
	delta := catalog.SystemDelta{
		Charted:             true,
		AsteroidAmounts:     astAmounts,
		DestroyedDroneIDs:   destroyed,
		SalvagedDerelictIDs: salvaged,
		Wrecks:              inst.State.Wrecks,
	}
	if delta.Wrecks == nil {
		delta.Wrecks = make([]catalog.WreckEntity, 0)
	}
	js, _ := json.Marshal(delta)
	_ = w.store.SaveSystemDelta(ctx, sysID, string(js), time.Now().UnixMilli())
}

func (w *World) FlushAll() {
	w.mu.Lock()
	defer w.mu.Unlock()
	ctx := context.Background()
	for _, ps := range w.players {
		w.savePlayerLocked(ctx, ps)
	}
	for sysID := range w.systems {
		w.saveSystemDeltaLocked(ctx, sysID)
	}
}

func (w *World) computeStats(ps *PlayerSession) catalog.ComputedShipStats {
	hull := catalog.Hulls[ps.Player.HullID]
	if hull.ID == "" {
		hull = catalog.Hulls[catalog.HullVesper]
	}
	getMod := func(slot catalog.ModuleSlot) catalog.ModuleDef {
		if m, ok := catalog.Modules[ps.Player.Equipped[slot]]; ok {
			return m
		}
		return catalog.Modules[string(slot)+"_t1"]
	}
	drive := getMod(catalog.SlotDrive)
	tank := getMod(catalog.SlotTank)
	scanner := getMod(catalog.SlotScanner)
	shield := getMod(catalog.SlotShield)
	mining := getMod(catalog.SlotMining)
	weapon := getMod(catalog.SlotWeapon)

	hasOverdrive := hasResearch(ps, catalog.ResearchPrecursorOverdrive)
	jMult, mMult := 1.0, 1.0
	if hasOverdrive {
		jMult, mMult = 1.2, 1.25
	}

	var modVal int64
	for _, s := range catalog.SlotOrder {
		modVal += getMod(s).Cost
	}
	assetVal := hull.Cost + modVal
	if assetVal < catalog.MinShipAssetValue {
		assetVal = catalog.MinShipAssetValue
	}

	return catalog.ComputedShipStats{
		MaxHull:            hull.MaxHull,
		MaxShield:          shield.ShieldMax,
		ShieldRegen:        shield.ShieldRegen * hull.ShieldRegenMult,
		MaxSpeed:           hull.BaseSpeed,
		TurnRate:           hull.TurnRate,
		CargoCapacity:      hull.CargoCapacity,
		MaxFuel:            tank.FuelCapacity,
		JumpRangeLY:        math.Round(drive.JumpRangeLY*hull.JumpRangeMult*jMult*10) / 10,
		ScanRangeLY:        math.Round(scanner.ScanRangeLY*hull.ScanRangeMult*10) / 10,
		HazardRating:       shield.HazardRating + hull.InnateHazardRating,
		MiningYieldPerSec:  mining.MiningYieldPerSec * hull.MiningSpeedMult * mMult,
		MiningRange:        mining.MiningRange,
		WeaponDPS:          weapon.WeaponDps * hull.WeaponDamageMult,
		WeaponRange:        weapon.WeaponRange,
		WeaponFireInterval: weapon.WeaponFireInterval,
		FuelPerLY:          catalog.BaseFuelPerLY * hull.FuelEfficiencyMult,
		TotalAssetValue:    assetVal,
	}
}

func hasResearch(ps *PlayerSession, id catalog.ResearchID) bool {
	for _, r := range ps.UnlockedResearch {
		if r == id {
			return true
		}
	}
	return false
}

func (w *World) marketBaseline(star catalog.StarSystemDef, resID catalog.ResourceID) float64 {
	res := catalog.Resources[resID]
	if star.Security == catalog.SecurityCore {
		if res.Tier == 1 {
			return 1.0
		}
		if res.Tier == 2 {
			return 1.18
		}
		return 1.22
	}
	if star.Security == catalog.SecurityFrontier {
		if resID == catalog.ResourceFerrite || resID == catalog.ResourceSilicate {
			return 1.42
		}
		if resID == catalog.ResourceDeuterium {
			return 1.25
		}
		if resID == catalog.ResourceHelion3 {
			return 0.9
		}
		return 1.15
	}
	if resID == catalog.ResourceFerrite || resID == catalog.ResourceSilicate {
		return 1.6
	}
	if resID == catalog.ResourceDeuterium {
		return 1.45
	}
	if resID == catalog.ResourceAetherite {
		return 0.88
	}
	return 1.05
}

func (w *World) getMarketQuotesLocked(sysID string) map[catalog.ResourceID]catalog.MarketQuote {
	star := w.stars[sysID]
	mm, ok := w.markets[sysID]
	if !ok {
		mm = make(map[catalog.ResourceID]float64)
		for _, rid := range catalog.ResourceOrder {
			mm[rid] = w.marketBaseline(star, rid)
		}
		w.markets[sysID] = mm
	}
	out := make(map[catalog.ResourceID]catalog.MarketQuote, len(catalog.ResourceOrder))
	for _, rid := range catalog.ResourceOrder {
		mult := catalog.ClampMarketMultiplier(mm[rid])
		sell := int64(math.Round(float64(catalog.Resources[rid].BasePrice) * mult))
		if sell < 1 {
			sell = 1
		}
		buy := int64(math.Round(float64(sell) * 1.18))
		if buy < sell+2 {
			buy = sell + 2
		}
		out[rid] = catalog.MarketQuote{SellPrice: sell, BuyPrice: buy, Multiplier: math.Round(mult*100) / 100}
	}
	return out
}

func (w *World) relayLinksLocked(playerID string) ([]catalog.RelayLink, map[string]bool) {
	relaySys := make(map[string]bool)
	for _, st := range w.sharedStructures {
		if !st.HasJumpRelay {
			continue
		}
		if st.AccessMode == catalog.AccessPublic || st.OwnerID == playerID {
			relaySys[st.SystemID] = true
		}
	}
	if len(relaySys) == 0 {
		return make([]catalog.RelayLink, 0), relaySys
	}
	relaySys[catalog.CoreHomeSystemID] = true
	ids := make([]string, 0, len(relaySys))
	for id := range relaySys {
		ids = append(ids, id)
	}
	links := make([]catalog.RelayLink, 0)
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			a, okA := w.stars[ids[i]]
			b, okB := w.stars[ids[j]]
			if !okA || !okB {
				continue
			}
			links = append(links, catalog.RelayLink{
				FromSystemID: a.ID, ToSystemID: b.ID,
				DistanceLY: math.Hypot(a.X-b.X, a.Y-b.Y),
			})
		}
	}
	return links, relaySys
}

func (w *World) Step(dt float64) {
	if dt <= 0 || dt > 0.25 {
		dt = 0.05
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.simTime += dt
	w.macroAccum += dt
	w.replenishAccum += dt

	for _, inst := range w.systems {
		sdt := dt * inst.TimeScale
		inst.State.Beams = inst.State.Beams[:0]
		for i := range inst.State.Planets {
			inst.State.Planets[i].OrbitAngle += inst.State.Planets[i].OrbitSpeed * sdt
		}
		w.stepSystemProjectiles(inst, sdt)
	}

	activeSystems := make(map[string]bool)
	activeMiningBySys := make(map[string]map[string]bool)
	for _, ps := range w.players {
		if !ps.Online && ps.Player.JumpTransit == nil {
			continue
		}
		stats := w.computeStats(ps)
		if ps.Player.EmergenceFlash > 0 {
			ps.Player.EmergenceFlash = math.Max(0, ps.Player.EmergenceFlash-dt*1.6)
		}
		if ps.ScanPulse != nil {
			ps.ScanPulse.Age += dt
			if ps.ScanPulse.Age >= ps.ScanPulse.Duration {
				ps.ScanPulse = nil
			}
		}
		if ps.Player.JumpTransit != nil {
			ps.Player.JumpTransit.Elapsed += dt
			ps.Player.Shield = math.Min(stats.MaxShield, ps.Player.Shield+stats.ShieldRegen*0.5*dt)
			if ps.Player.JumpTransit.Elapsed >= ps.Player.JumpTransit.Duration {
				w.completeTransitArrivalLocked(ps)
			}
			continue
		}
		activeSystems[ps.CurrentSystemID] = true
		if ps.Player.JumpSpool != nil {
			ps.Player.JumpSpool.Remaining -= dt
			if ps.Player.JumpSpool.Remaining <= 0 {
				w.enterJumpTransitLocked(ps)
				continue
			}
		}
		if ps.Player.DockedStationID != nil {
			ps.Player.Shield = math.Min(stats.MaxShield, ps.Player.Shield+stats.ShieldRegen*4*dt)
			ps.Player.HazardDamageRate = 0
			continue
		}
		if ps.Player.Order.Type == "MINE" && ps.Player.Order.TargetID != "" {
			if activeMiningBySys[ps.CurrentSystemID] == nil {
				activeMiningBySys[ps.CurrentSystemID] = make(map[string]bool)
			}
			activeMiningBySys[ps.CurrentSystemID][ps.Player.Order.TargetID] = true
		}
		inst := w.ensureSystem(ps.CurrentSystemID)
		w.stepPlayerPhysicsLocked(ps, inst, stats, dt*inst.TimeScale)
	}

	// Tier-1 active-system AI fleet hydration & combat (runs even while player is docked)
	for sysID := range activeSystems {
		inst := w.ensureSystem(sysID)
		w.stepActiveSystemFleetLocked(inst, dt*inst.TimeScale)
	}

	// 1 Hz Tier-2 Macro loop
	if w.macroAccum >= 1.0 {
		mdt := w.macroAccum
		w.macroAccum = 0
		w.stepMacroLocked(mdt)
	}

	// Periodic asteroid replenishment across all security zones (every 30s)
	if w.replenishAccum >= 30.0 {
		w.replenishAccum = 0
		ctx := context.Background()
		for sysID, inst := range w.systems {
			if universe.ReplenishSystemAsteroids(&inst.State, activeMiningBySys[sysID]) {
				w.saveSystemDeltaLocked(ctx, sysID)
			}
		}
	}

	// Batch-flush dirty flight/selection states every 3s off the hot command path
	w.flushAccum += dt
	if w.flushAccum >= 3.0 {
		w.flushAccum = 0
		ctx := context.Background()
		for _, ps := range w.players {
			if ps.Dirty {
				w.savePlayerLocked(ctx, ps)
			}
		}
	}
}

func (w *World) stepMacroLocked(dt float64) {
	// Market mean reversion
	for sysID, mm := range w.markets {
		star := w.stars[sysID]
		for _, rid := range catalog.ResourceOrder {
			base := w.marketBaseline(star, rid)
			cur := mm[rid]
			mm[rid] = catalog.ClampMarketMultiplier(cur + (base-cur)*math.Min(1, 0.006*dt))
		}
	}
	// Player outposts & AI fleet macro cycles
	for _, ps := range w.players {
		refineBonus := 1.0
		if hasResearch(ps, catalog.ResearchDeepRefining) {
			refineBonus = 1.35
		}
		for i := range ps.Outposts {
			op := &ps.Outposts[i]
			rate := (1 + float64(op.ExtractorLevel-1)*0.65) * (1 + float64(op.RefineryLevel)*0.2) * op.Richness * refineBonus
			op.ExtractAccumPrimary += 0.085 * rate * dt
			if whole := int(math.Floor(op.ExtractAccumPrimary)); whole >= 1 {
				op.ExtractAccumPrimary -= float64(whole)
				free := op.StorageCapacity - modular.ComputeStorageVolume(op.Storage)
				fit := int(math.Floor(free / catalog.Resources[op.PrimaryResource].VolumePerUnit))
				if fit > 0 {
					add := whole
					if add > fit {
						add = fit
					}
					op.Storage[op.PrimaryResource] += add
				}
			}
			if op.RefineryLevel > 0 && op.FuelStock < op.FuelCapacity {
				op.FuelStock = math.Min(op.FuelCapacity, op.FuelStock+float64(op.RefineryLevel)*0.45*refineBonus*dt)
			}
			if op.Tier == catalog.OutpostTierColony {
				popCap := 250.0 + float64(op.HabitatLevel)*350.0
				if op.Population < popCap {
					op.Population = math.Min(popCap, op.Population+(0.45+float64(op.HabitatLevel)*0.35)*dt)
				}
				op.TaxPoolCredits += (op.Population / 220.0) * (1 + float64(op.HabitatLevel)*0.25) * (1 + float64(op.DefenseLevel)*0.12) * dt
				if op.TaxPoolCredits >= 25 {
					payout := int64(math.Floor(op.TaxPoolCredits))
					op.TaxPoolCredits -= float64(payout)
					ps.Player.Credits += payout
					ps.StatsTracker.TotalCreditsEarned += payout
					w.recordLedger(context.Background(), "colony_tax", []store.LedgerEntry{
						{Account: "npc:treasury", Asset: "credits", Debit: payout},
						{Account: "player:" + ps.ID, Asset: "credits", Credit: payout},
					})
				}
			}
		}
		w.stepPlayerFleetMacroLocked(ps, dt, refineBonus)
	}
}

func (w *World) stepPlayerPhysicsLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, dt float64) {
	p := &ps.Player
	p.WeaponCooldown = math.Max(0, p.WeaponCooldown-dt)

	// Hazard drain
	gap := inst.State.Star.HazardLevel - stats.HazardRating
	if gap > 0 {
		p.HazardDamageRate = float64(gap) * 15.0
		w.damagePlayerLocked(ps, p.HazardDamageRate*dt, "Hazard storm")
		if p.Hull <= 0 {
			return
		}
	} else {
		p.HazardDamageRate = 0
		p.Shield = math.Min(stats.MaxShield, p.Shield+stats.ShieldRegen*dt)
	}

	mag := math.Hypot(p.ManualThrust.X, p.ManualThrust.Y)
	if mag > 0.01 {
		nx, ny := p.ManualThrust.X/mag, p.ManualThrust.Y/mag
		p.VX += nx * stats.MaxSpeed * 2.8 * dt
		p.VY += ny * stats.MaxSpeed * 2.8 * dt
		if sp := math.Hypot(p.VX, p.VY); sp > stats.MaxSpeed {
			p.VX, p.VY = (p.VX/sp)*stats.MaxSpeed, (p.VY/sp)*stats.MaxSpeed
		}
		desiredAngle := math.Atan2(ny, nx)
		p.Angle = normalizeAngle(p.Angle + normalizeAngle(desiredAngle-p.Angle)*math.Min(1, stats.TurnRate*1.6*dt))
	} else {
		w.execOrderLocked(ps, inst, stats, dt)
	}

	p.X += p.VX * dt
	p.Y += p.VY * dt
	dStar := math.Hypot(p.X, p.Y)
	minR := inst.State.Star.StarRadius + 24
	if dStar < minR && dStar > 0.001 {
		p.X, p.Y = (p.X/dStar)*minR, (p.Y/dStar)*minR
	}
}

func (w *World) execOrderLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, dt float64) {
	p := &ps.Player
	switch p.Order.Type {
	case "IDLE":
		p.VX *= math.Pow(0.12, dt)
		p.VY *= math.Pow(0.12, dt)
	case "MOVE_TO":
		if p.Order.X == nil || p.Order.Y == nil {
			p.Order = catalog.ShipOrder{Type: "IDLE"}
			return
		}
		if steerTowards(p, *p.Order.X, *p.Order.Y, 14, dt, stats) {
			p.Order = catalog.ShipOrder{Type: "IDLE"}
		}
	case "ORBIT":
		tx, ty, found := w.findEntityPosLocked(inst, p.Order.TargetID)
		if !found {
			p.Order = catalog.ShipOrder{Type: "IDLE"}
			return
		}
		r := 64.0
		if p.Order.Radius != nil && isFinite(*p.Order.Radius) && *p.Order.Radius > 10 {
			r = *p.Order.Radius
		}
		steerOrbit(p, tx, ty, r, dt, stats)
	case "DOCK":
		for _, s := range inst.State.Stations {
			if s.ID == p.Order.TargetID {
				if math.Hypot(s.X-p.X, s.Y-p.Y) <= s.DockRadius {
					id := s.ID
					p.DockedStationID = &id
					p.X, p.Y, p.VX, p.VY = s.X, s.Y, 0, 0
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "success", "Docked at "+s.Name+".")
				} else {
					steerTowards(p, s.X, s.Y, s.DockRadius*0.6, dt, stats)
				}
				return
			}
		}
		for _, st := range w.sharedStructures {
			if st.ID == p.Order.TargetID && st.SystemID == inst.State.Star.ID {
				if st.AccessMode == catalog.AccessPrivate && st.OwnerID != ps.ID {
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "warn", "Docking denied: private station.")
					return
				}
				if math.Hypot(st.X-p.X, st.Y-p.Y) <= catalog.StructureDockRadius {
					id := st.ID
					p.DockedStationID = &id
					p.X, p.Y, p.VX, p.VY = st.X, st.Y, 0, 0
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "success", "Docked at "+st.Name+".")
				} else {
					steerTowards(p, st.X, st.Y, catalog.StructureDockRadius*0.6, dt, stats)
				}
				return
			}
		}
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	case "MINE":
		for i := range inst.State.Asteroids {
			ast := &inst.State.Asteroids[i]
			if ast.ID != p.Order.TargetID {
				continue
			}
			dist := math.Hypot(ast.X-p.X, ast.Y-p.Y)
			orbitR := math.Min(ast.Radius+36, stats.MiningRange*0.6)
			steerOrbit(p, ast.X, ast.Y, orbitR, dt, stats)
			if dist <= stats.MiningRange {
				res := catalog.Resources[ast.ResourceID]
				free := stats.CargoCapacity - modular.ComputeStorageVolume(p.Cargo)
				if free < res.VolumePerUnit {
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "warn", "Cargo hold full.")
					return
				}
				inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "mining", X1: p.X, Y1: p.Y, X2: ast.X, Y2: ast.Y, Color: res.Color})
				p.MiningRemainder += stats.MiningYieldPerSec * dt
				whole := int(math.Floor(p.MiningRemainder))
				if whole >= 1 {
					p.MiningRemainder -= float64(whole)
					fit := int(math.Floor((free + 1e-9) / res.VolumePerUnit))
					ext := whole
					if ext > ast.Amount {
						ext = ast.Amount
					}
					if ext > fit {
						ext = fit
					}
					if ext > 0 {
						ast.Amount -= ext
						p.Cargo[ast.ResourceID] += ext
						w.recordLedger(context.Background(), "mine", []store.LedgerEntry{
							{Account: "world:belt", Asset: string(ast.ResourceID), Debit: int64(ext)},
							{Account: "player:" + ps.ID, Asset: string(ast.ResourceID), Credit: int64(ext)},
						})
						if ast.Amount <= 0 {
							inst.State.Asteroids = append(inst.State.Asteroids[:i], inst.State.Asteroids[i+1:]...)
							p.Order = catalog.ShipOrder{Type: "IDLE"}
						}
					}
				}
			}
			return
		}
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	case "ATTACK":
		for i := range inst.State.Drones {
			dr := &inst.State.Drones[i]
			if dr.ID != p.Order.TargetID {
				continue
			}
			standoff := math.Max(125, stats.WeaponRange*0.65)
			steerHoldRange(p, dr.X, dr.Y, standoff, dt, stats)
			if math.Hypot(dr.X-p.X, dr.Y-p.Y) <= stats.WeaponRange && p.WeaponCooldown <= 0 {
				p.WeaponCooldown = stats.WeaponFireInterval
				const speed = 920.0
				ang := math.Atan2(dr.Y-p.Y, dr.X-p.X)
				w.nextProjID++
				inst.State.Projectiles = append(inst.State.Projectiles, catalog.ProjectileEntity{
					ID: fmt.Sprintf("proj-%d", w.nextProjID), FromPlayer: true, OwnerID: ps.ID,
					X: p.X + math.Cos(ang)*14, Y: p.Y + math.Sin(ang)*14,
					VX: math.Cos(ang) * speed, VY: math.Sin(ang) * speed,
					Life: (stats.WeaponRange / speed) * 1.25, Color: "#5de0d6",
					Damage: stats.WeaponDPS * stats.WeaponFireInterval,
				})
			}
			return
		}
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	case "SALVAGE":
		for i := range inst.State.Derelicts {
			der := &inst.State.Derelicts[i]
			if der.ID != p.Order.TargetID || der.Salvaged {
				continue
			}
			steerOrbit(p, der.X, der.Y, der.Radius+34, dt, stats)
			if math.Hypot(der.X-p.X, der.Y-p.Y) <= 135 {
				inst.State.Beams = append(inst.State.Beams, catalog.BeamEffect{Kind: "salvage", X1: p.X, Y1: p.Y, X2: der.X, Y2: der.Y, Color: "#f2cc8f"})
				der.SalvageProgress = math.Min(1, der.SalvageProgress+dt*0.16)
				if der.SalvageProgress >= 1 {
					w.transferLootLocked(ps, stats, der.Loot)
					der.Salvaged = true
					der.Loot = make(map[catalog.ResourceID]int)
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "success", "Salvaged "+der.Name+"!")
				}
			}
			return
		}
		for i := range inst.State.Wrecks {
			wr := &inst.State.Wrecks[i]
			if wr.ID != p.Order.TargetID {
				continue
			}
			steerOrbit(p, wr.X, wr.Y, 48, dt, stats)
			if math.Hypot(wr.X-p.X, wr.Y-p.Y) <= 135 {
				w.transferLootLocked(ps, stats, wr.Cargo)
				if len(wr.Cargo) == 0 {
					inst.State.Wrecks = append(inst.State.Wrecks[:i], inst.State.Wrecks[i+1:]...)
				}
				p.Order = catalog.ShipOrder{Type: "IDLE"}
			}
			return
		}
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	}
}

func (w *World) stepSystemProjectiles(inst *SystemInstance, dt float64) {
	rem := inst.State.Projectiles[:0]
	for _, pr := range inst.State.Projectiles {
		pr.X += pr.VX * dt
		pr.Y += pr.VY * dt
		pr.Life -= dt
		if pr.Life <= 0 {
			continue
		}
		hit := false
		if pr.FromPlayer {
			for i := range inst.State.Drones {
				dr := &inst.State.Drones[i]
				if math.Hypot(dr.X-pr.X, dr.Y-pr.Y) <= 20 {
					hit = true
					dmg := pr.Damage
					if dr.Shield > 0 {
						a := math.Min(dr.Shield, dmg)
						dr.Shield -= a
						dmg -= a
					}
					dr.Hull -= dmg
					if dr.Hull <= 0 {
						w.nextWreckID++
						inst.State.Wrecks = append(inst.State.Wrecks, catalog.WreckEntity{
							ID: fmt.Sprintf("wreck-%d", w.nextWreckID), Name: dr.Name + " Wreck",
							Origin: "drone", X: dr.X, Y: dr.Y, Cargo: dr.Loot, CreatedAt: w.simTime,
						})
						inst.State.Drones = append(inst.State.Drones[:i], inst.State.Drones[i+1:]...)
						w.creditDroneKillLocked(pr.OwnerID, inst.State.Star.ID)
					}
					break
				}
			}
		}
		if !hit {
			rem = append(rem, pr)
		}
	}
	inst.State.Projectiles = rem
}

func (w *World) damagePlayerLocked(ps *PlayerSession, amt float64, reason string) {
	p := &ps.Player
	if p.Shield > 0 {
		a := math.Min(p.Shield, amt)
		p.Shield -= a
		amt -= a
	}
	p.Hull -= amt
	if p.Hull <= 0 {
		inCore := w.stars[ps.CurrentSystemID].Security == catalog.SecurityCore
		if !inCore && len(p.Cargo) > 0 {
			w.nextWreckID++
			inst := w.ensureSystem(ps.CurrentSystemID)
			cc := make(map[catalog.ResourceID]int, len(p.Cargo))
			for k, v := range p.Cargo {
				cc[k] = v
			}
			inst.State.Wrecks = append(inst.State.Wrecks, catalog.WreckEntity{
				ID: fmt.Sprintf("wreck-player-%d", w.nextWreckID), Name: ps.Callsign + " Wreck",
				Origin: "player", X: p.X, Y: p.Y, Cargo: cc, CreatedAt: w.simTime,
			})
			p.Cargo = make(map[catalog.ResourceID]int)
		}
		ps.CurrentSystemID = catalog.CoreHomeSystemID
		st := w.ensureSystem(catalog.CoreHomeSystemID).State.Stations[0]
		id := st.ID
		p.DockedStationID = &id
		p.X, p.Y, p.VX, p.VY = st.X, st.Y, 0, 0
		stats := w.computeStats(ps)
		p.Hull, p.Shield, p.Fuel = stats.MaxHull, stats.MaxShield, math.Max(p.Fuel, stats.MaxFuel*0.5)
		p.Order = catalog.ShipOrder{Type: "IDLE"}
		p.JumpSpool, p.JumpTransit = nil, nil
		w.pushEvent(ps, "warn", "Ship recovered at Cradle Exchange ("+reason+").")
	}
}

func (w *World) transferLootLocked(ps *PlayerSession, stats catalog.ComputedShipStats, loot map[catalog.ResourceID]int) {
	for rid, avail := range loot {
		if avail <= 0 {
			continue
		}
		res := catalog.Resources[rid]
		free := stats.CargoCapacity - modular.ComputeStorageVolume(ps.Player.Cargo)
		take := int(math.Floor((free + 1e-9) / res.VolumePerUnit))
		if take > avail {
			take = avail
		}
		if take > 0 {
			ps.Player.Cargo[rid] += take
			loot[rid] -= take
			if loot[rid] <= 0 {
				delete(loot, rid)
			}
			if rid == catalog.ResourceRelic {
				ps.StatsTracker.RelicsRecovered += take
			}
			w.recordLedger(context.Background(), "salvage", []store.LedgerEntry{
				{Account: "world:salvage", Asset: string(rid), Debit: int64(take)},
				{Account: "player:" + ps.ID, Asset: string(rid), Credit: int64(take)},
			})
		}
	}
}

func (w *World) findEntityPosLocked(inst *SystemInstance, targetID string) (float64, float64, bool) {
	for _, a := range inst.State.Asteroids {
		if a.ID == targetID {
			return a.X, a.Y, true
		}
	}
	for _, s := range inst.State.Stations {
		if s.ID == targetID {
			return s.X, s.Y, true
		}
	}
	for _, st := range w.sharedStructures {
		if st.ID == targetID && st.SystemID == inst.State.Star.ID {
			return st.X, st.Y, true
		}
	}
	for _, pl := range inst.State.Planets {
		if pl.ID == targetID {
			return math.Cos(pl.OrbitAngle) * pl.OrbitRadius, math.Sin(pl.OrbitAngle) * pl.OrbitRadius, true
		}
	}
	for _, dr := range inst.State.Drones {
		if dr.ID == targetID {
			return dr.X, dr.Y, true
		}
	}
	for _, der := range inst.State.Derelicts {
		if der.ID == targetID {
			return der.X, der.Y, true
		}
	}
	for _, wr := range inst.State.Wrecks {
		if wr.ID == targetID {
			return wr.X, wr.Y, true
		}
	}
	return 0, 0, false
}

func normalizeAngle(a float64) float64 {
	for a > math.Pi {
		a -= math.Pi * 2
	}
	for a < -math.Pi {
		a += math.Pi * 2
	}
	return a
}

func steerTowards(p *catalog.PlayerState, tx, ty, stopR, dt float64, stats catalog.ComputedShipStats) bool {
	dx, dy := tx-p.X, ty-p.Y
	dist := math.Hypot(dx, dy)
	if dist <= stopR {
		p.VX *= math.Pow(0.08, dt)
		p.VY *= math.Pow(0.08, dt)
		return true
	}
	desiredAngle := math.Atan2(dy, dx)
	p.Angle = normalizeAngle(p.Angle + normalizeAngle(desiredAngle-p.Angle)*math.Min(1, stats.TurnRate*dt))
	sp := math.Min(stats.MaxSpeed, math.Max(40, dist*1.4))
	p.VX += ((dx/dist)*sp - p.VX) * math.Min(1, 3.4*dt)
	p.VY += ((dy/dist)*sp - p.VY) * math.Min(1, 3.4*dt)
	return false
}

func steerHoldRange(p *catalog.PlayerState, tx, ty, desiredR, dt float64, stats catalog.ComputedShipStats) {
	dx, dy := tx-p.X, ty-p.Y
	dist := math.Max(1, math.Hypot(dx, dy))
	ux, uy := dx/dist, dy/dist
	faceAngle := math.Atan2(dy, dx)
	p.Angle = normalizeAngle(p.Angle + normalizeAngle(faceAngle-p.Angle)*math.Min(1, stats.TurnRate*1.4*dt))
	dvx, dvy := 0.0, 0.0
	if dist > desiredR+24 {
		sp := math.Min(stats.MaxSpeed, math.Max(55, (dist-desiredR)*2.2))
		dvx, dvy = ux*sp, uy*sp
	} else if dist < desiredR-28 {
		sp := math.Min(stats.MaxSpeed*0.55, math.Max(35, (desiredR-dist)*1.6))
		dvx, dvy = -ux*sp, -uy*sp
	}
	p.VX += (dvx - p.VX) * math.Min(1, 4.5*dt)
	p.VY += (dvy - p.VY) * math.Min(1, 4.5*dt)
}

func steerOrbit(p *catalog.PlayerState, tx, ty, orbitR, dt float64, stats catalog.ComputedShipStats) {
	dx, dy := tx-p.X, ty-p.Y
	dist := math.Max(1, math.Hypot(dx, dy))
	radial := math.Max(-1.6, math.Min(1.6, (dist-orbitR)/26))
	ux, uy := dx/dist, dy/dist
	tw := 0.72
	if dist > orbitR+45 {
		tw = 0.35
	}
	dirX, dirY := ux*radial-uy*tw, uy*radial+ux*tw
	l := math.Hypot(dirX, dirY)
	if l < 1e-4 {
		l = 1
	}
	sp := math.Min(stats.MaxSpeed*0.44, math.Max(46, orbitR*1.35))
	if dist > orbitR+55 {
		sp = stats.MaxSpeed
	}
	p.VX += ((dirX/l)*sp - p.VX) * math.Min(1, 5.5*dt)
	p.VY += ((dirY/l)*sp - p.VY) * math.Min(1, 5.5*dt)
	desiredAngle := math.Atan2(p.VY, p.VX)
	p.Angle = normalizeAngle(p.Angle + normalizeAngle(desiredAngle-p.Angle)*math.Min(1, stats.TurnRate*1.3*dt))
}
