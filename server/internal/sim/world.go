package sim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"math/rand"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/modular"
	"github.com/jackwhelan/voidwright/server/internal/planet"
	"github.com/jackwhelan/voidwright/server/internal/store"
	"github.com/jackwhelan/voidwright/server/internal/universe"
)

type PlayerSession struct {
	ID                string
	Callsign          string
	Online            bool
	CurrentSystemID   string
	Player            catalog.PlayerState
	Charted           map[string]bool
	AllCharted        bool // an operator revealed the whole map to them
	InstantJump       bool // an operator lets them jump anywhere they know, at once and for free
	Outposts          []catalog.OutpostState
	FleetShips        []catalog.AutomatedShip
	UnlockedResearch  []catalog.ResearchID
	ResearchQueue     []catalog.ResearchJob
	Jobs              []catalog.ProductionJob
	Events            []catalog.TelemetryEvent
	StatsTracker      catalog.StatsTracker
	MilestonesFlags   map[string]bool
	BountyKills       map[string]int // accepted bounty contract ID -> kills so far
	ScanPulse         *catalog.ScanPulseEffect
	NextEventID       int
	NextOutpostID     int
	NextFleetID       int
	Dirty             bool
	Warehouses        map[string]map[catalog.ResourceID]int // system ID -> goods
	ExchangeAllowance float64                               // credits the exchange will still pay this player
	NPCTrade          npcTrade
	Haul              haulState
	Story             storyState
	Lives             livesState     // of their crew and captains
	offers            haulOffers     // as last worked out
	boughtFrom        map[string]int // of what an NPC colony sold them, by colony and supply, to not count when it goes back
	UpkeepAccum       float64        // seconds since AI ships were last paid for
	FleetUnpaid       bool
	HoldingsAccum     float64 // seconds since colonies and outposts were last paid for
	HoldingsUnpaid    bool
	holdingsWarned    time.Time
	relays            *relayWeb // with private relays of their own
	OfflineSec        float64   // time away; production stops after Rules.Player.OfflineHours
	LossWaitSec       float64   // until neglect can take another colony
	CareFund          int64     // credits put aside for maintenance parts
	Connections       int       // open sockets
	PlanetRecords     map[string]*catalog.PlanetRecord
	Monuments         []catalog.SpaceMonument
	Expedition        *catalog.Expedition
	workWait          float64 // seconds since a crew by itself last did something
	Crew              catalog.CrewState
	offer             crewOffer
	CombatLeft        float64                           // seconds until the player counts as out of combat
	LingerLeft        float64                           // seconds a disconnected ship remains in the world
	mendWait          float64                           // since the ships in the hangar were last repaired
	defenceWait       float64                           // until point defence can shoot down another mine
	gunWait           [len(catalog.WeaponTypes)]float64 // seconds until each type of gun can fire again
	BoardDay          int64                             // which day's bounties BoardKills counts for
	BoardKills        []int
	DeepNotes         map[string]deepNote // vein ID -> what they know of it
	dig               *dig                // mining by hand
	minedLast         string              // which asteroid Player.MiningRemainder is from
	FoundNests        map[string]bool     // IDs of nests they know of
	HiveClues         map[string]int      // by stronghold ID
	Hunts             map[string]*hunt    // by hunter ID
	Trophies          []catalog.Trophy
	HuntSeen          bool // they have opened the page about hunters
	Raids             raidState
	savedParts        map[partKey]uint64         // hash of each row as last saved
	touchedGround     map[string]bool            // planets whose record may have changed since
	triedAwaySec      float64                    // how long ToolAway pretends the pilot has been away, until they do something
	triedHunters      int                        // how many hunters ToolNamed has brought
	triedWrecks       int                        // how many wrecks ToolWreck has left
	mined             map[catalog.ResourceID]int // that the ledger has yet to hear of
	minedIn           string                     // whose belt goes into the next save with them
	minedDue          float64
	saveDue           float64             // simTime from which it may be saved again
	macroAt           float64             // simTime up to which stepPilotMacroLocked has run
	macroDue          float64             // simTime at which it runs next
	views             []*planetView       // the planets they have open, one for each connection at most
	commands          int                 // counts orders, whose results are sent without delay
	ahead             []catalog.AheadNote // as last worked out, at a simTime and a count of commands
	aheadAt           float64
	aheadCommands     int
	Phones            []phone
	absence           int                 // counts the plans made, for PhoneTold
	AwayPlan          []catalog.AheadNote // what they are told while away, in seconds since they left; nil if not worked out
	phoneTryAt        float64             // simTime from which they may try their phones again
	trades            int                 // counts market orders placed or cancelled
	chatFreeAt        float64             // simTime by which their messages so far are paid for
	reportFreeAt      float64             // the same for reports of messages
	Blocked           []catalog.BlockedPilot
	Friends           []string    // IDs of pilots who have this one in theirs too
	FriendAsks        []friendAsk // from others
	ShowWhere         bool        // to friends, who otherwise see them as offline
	askFreeAt         float64
	party             *party // the wing of pilots they fly with
	partyAsks         []partyAsk
	pastWings         []pastWing // the latest last
	partyAskFreeAt    float64
	callFreeAt        float64
	pretendFor        float64 // seconds that one of them has been where the others are
	pretend           bool    // one of the pilots that ToolWing makes, who are never saved
	led               bool    // while a jump after the leader is worked out, which may go where they have no chart of
	MutedUntilMs      int64   // until when an operator keeps them out of chat
	BannedUntilMs     int64   // the same for the whole game, or foreverMs
	BanReason         string
	Notices           []catalog.Notice // from the operator, until they have read them
	MustRename        bool             // an operator took their callsign, and they may choose another
	Guest             bool             // has no password
	SignInEpoch       int              // see store.PlayerRecord
	ConductVersion    int              // of the rules of conduct they accepted, and when
	ConductAtMs       int64
	CallWait          float64 // seconds outside the Core until a distress call goes out nearby; 0 if not set yet
}

type SystemInstance struct {
	State       catalog.ActiveSystemState
	TimeScale   float64                // Phase 4 TiDi hook (default 1.0)
	nextRefill  float64                // simTime at which its asteroids next grow back
	deep        *deepSites             // the hidden ores its belt was last given
	untouched   []catalog.AsteroidNode // the belt as it was made; see untouchedBelt
	beltUnsaved bool                   // someone has mined since it was saved
	beltFull    bool                   // nothing to grow back until someone mines
	dead        []catalog.DroneEntity  // destroyed drones, as they were when new
}

// untouchedBelt is the belt as it was made. It is kept, as making a system anew only for this is slow.
func (inst *SystemInstance) untouchedBelt() []catalog.AsteroidNode {
	if inst.untouched == nil {
		inst.untouched = universe.HydrateStarSystem(inst.State.Star, nil).Asteroids
	}
	return inst.untouched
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
	Conn       int64           // only to this one of their connections; 0 = all
	Payload    interface{}
	Missed     func() // called if a connection could not take it, when set
}

// worldLock guards a World. What the world saves while it is held is saved together or not at all,
// so a command that changes several players and orders cannot be kept halfway.
type worldLock struct {
	sync.RWMutex
	commit func()
}

func (l *worldLock) Unlock() {
	if l.commit != nil {
		l.commit()
	}
	l.RWMutex.Unlock()
}

type World struct {
	mu               worldLock
	solo             bool // one pilot on their own device, see solo.go
	worldSeed        uint32
	tickHz           int
	simTime          float64
	macroAccum       float64
	flushAccum       float64
	store            *store.Queue     // nil if nothing is saved
	saveSoon         []*PlayerSession // to save at the end of this step, with what they traded goods with
	stars            map[string]catalog.StarSystemDef
	starList         []catalog.StarSystemDef
	starIndex        universe.StarIndex
	clusters         []catalog.ClusterSummary
	systems          map[string]*SystemInstance
	players          map[string]*PlayerSession
	settlers         map[string][]*PlayerSession // planet ID -> who has an outpost on it
	lost             []*lostColony               // colonies that neglect took from players
	towns            map[string]*npcTown         // those that pilots have brought supplies, by colony ID
	townsDirty       bool
	settled          []catalog.SettledSystem // as the star map shows them
	settledAt        float64                 // simTime
	townsSavedAt     float64                 // simTime
	npcColonies      map[string]npcColony    // system ID -> the colony NPCs have there
	markets          map[string]map[catalog.ResourceID]float64
	reserves         map[string]map[catalog.ResourceID]*catalog.OreReserve
	discoveries      map[string]catalog.SystemDiscovery
	sharedStructures []catalog.SharedModularStructure
	ports            []*catalog.SharedModularStructure // as of a frame, see knownPortsLocked
	portsAt          int64
	orders           []catalog.MarketOrder
	history          map[catalog.ResourceID][]catalog.TradeDay // recent days
	colonyOffers     colonyOffers
	offersChanged    bool                 // since offerViews were made
	offerViews       map[string]offerView // system ID -> the exchange as seen from there
	minuteAccum      float64
	contracts        []catalog.ContractItem
	bpcs             map[string][]catalog.BlueprintCopy
	chat             []catalog.ChatMessage
	nextID           int64
	frameNo          int64                       // counts BeginFrame
	sysFeeds         map[string]*systemFeed      // systems someone is watching
	shared           map[string][]byte           // what several players get in this frame, by system or station
	fleetsSeen       map[string][]*PlayerSession // see fleetsSeenLocked
	fleetsDue        float64
	list             []byte                      // room to write a list
	item             []byte                      // room to write one item of a list
	vessels          map[string][]catalog.Vessel // heavy ships left behind, by system, as of the frame below
	vesselsAt        int64
	enc              encoder
	nextProjID       int64
	nextVisitID      int64
	calls            []*distressCall
	parties          []*party
	partiesDue       float64 // simTime
	nests            []*hiveNest
	strongholds      []*stronghold
	named            []*namedHunter
	raids            map[string]*PlayerSession // system ID -> whose holding drones raid there, or will soon
	raidedStations   map[string]bool           // damaged ones, by ID
	landmarks        *universe.Landmarks
	landmarkState    landmarkState
	sky              skyState // comets and supernovas
	skyPlay          skyPlay
	monuments        []catalog.MonumentView // of everyone, for the map. nil to make it again
	monumentsAt      float64
	ledgerTxTotal    int64
	broadcastFn      func(BroadcastEvent)
	surfaceSecret    string
	planets          map[string]*planetData // worked out when first needed
	relays           *relayWeb              // of the public relays
	deep             *deepSites             // where the hidden ores are, once someone needed to know
	deepLeft         map[string]deepLeft    // vein ID -> what was left of it, until it is full again
	deepPrepared     int64                  // the turn whose places have been worked out ahead of time
	openedVaults     map[string]bool        // planet ID, or hallKey for its hall -> emptied for good
	newRelics        map[string]int         // relics in systems nobody has been to, counted when first scanned
	veterans         bool                   // captains are veterans from the start, to measure what they change
	simulated        bool                   // by the economy simulator: only the ledger is kept
	storeErrAt       time.Time              // when trouble with the database was last logged
	now              func() time.Time
	balance          balanceState
	chatClosed       bool // by the operator, for everyone
	openReports      map[reportKey]*openReport
	cleared          map[string]bool // messages the operator left as they are, which reports hide no more
	textRule         func(text string, use TextUse) string
	push             bool                      // there is a push service
	phoneTries       []PhoneMessage            // that pilots asked for
	zones            map[string]*time.Location // by name, as far as phones are in them
}

func NewWorld(worldSeed uint32, tickHz int, st store.Store) (*World, error) {
	if tickHz <= 0 {
		tickHz = 20
	}
	uni := universe.GenerateGalaxy(worldSeed)
	w := &World{
		worldSeed:        worldSeed,
		sysFeeds:         make(map[string]*systemFeed),
		shared:           make(map[string][]byte),
		tickHz:           tickHz,
		stars:            uni.Stars,
		starList:         uni.List,
		starIndex:        uni.Index,
		clusters:         uni.Clusters,
		systems:          make(map[string]*SystemInstance),
		openReports:      map[reportKey]*openReport{},
		cleared:          map[string]bool{},
		players:          make(map[string]*PlayerSession),
		settlers:         make(map[string][]*PlayerSession),
		markets:          make(map[string]map[catalog.ResourceID]float64),
		planets:          make(map[string]*planetData),
		openedVaults:     make(map[string]bool),
		now:              time.Now,
		reserves:         make(map[string]map[catalog.ResourceID]*catalog.OreReserve),
		discoveries:      make(map[string]catalog.SystemDiscovery),
		sharedStructures: make([]catalog.SharedModularStructure, 0),
		orders:           make([]catalog.MarketOrder, 0),
		history:          make(map[catalog.ResourceID][]catalog.TradeDay),
		contracts:        make([]catalog.ContractItem, 0),
		bpcs:             make(map[string][]catalog.BlueprintCopy),
		chat:             make([]catalog.ChatMessage, 0),
		nextID:           time.Now().UnixMilli(),
		nextProjID:       1,
		newRelics:        make(map[string]int),
		raids:            make(map[string]*PlayerSession),
		raidedStations:   make(map[string]bool),
	}
	if st != nil {
		w.store = store.NewQueue(st)
	}
	w.mu.commit = func() {
		if w.store != nil {
			w.store.Commit()
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.checkMapLocked(context.Background()); err != nil {
		return nil, err
	}
	if err := w.loadBalanceLocked(context.Background()); err != nil { // before players, who start with a full allowance
		return nil, err
	}
	if err := w.loadSkyLocked(context.Background()); err != nil { // before the systems, which it changes
		return nil, err
	}
	if err := w.loadDeepLocked(context.Background()); err != nil { // before players, whose systems open with them
		return nil, err
	}
	if err := w.loadFromStore(context.Background()); err != nil {
		return nil, err
	}
	w.adoptOwnerlessLocked()
	if err := w.loadLandmarksLocked(context.Background()); err != nil {
		return nil, err
	}
	if err := w.loadTownsLocked(context.Background()); err != nil {
		return nil, err
	}
	if err := w.loadLostLocked(context.Background()); err != nil {
		return nil, err
	}
	if err := w.loadNestsLocked(context.Background()); err != nil {
		return nil, err
	}
	if err := w.loadStrongholdsLocked(context.Background()); err != nil {
		return nil, err
	}
	if err := w.loadNamedHuntersLocked(context.Background()); err != nil {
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

// ErrOldMap means the saved world belongs to another version of the map. Its ships, stations and
// colonies would be in systems that have moved or gone, so the server does not open it.
var ErrOldMap = errors.New("this world was made on another version of the galaxy map. " +
	"Go back to the server version that made it, or start a new world with: voidwright-server new-world (see docs/DEPLOYMENT.md)")

func (w *World) checkMapLocked(ctx context.Context) error {
	if w.store == nil {
		return nil
	}
	const key = "mapVersion"
	now := strconv.Itoa(universe.MapVersion)
	saved, err := w.store.LoadWorldState(ctx, key)
	if err != nil || saved == now {
		return err
	}
	if saved == "" { // a new world, or one from before the version was saved
		players, err := w.store.ListPlayers(ctx)
		if err != nil {
			return err
		}
		if len(players) == 0 {
			// At once, not queued: a world with a pilot and without this could never be opened again.
			return w.store.Store.SaveWorldState(ctx, key, now)
		}
	}
	return ErrOldMap
}

func (w *World) loadFromStore(ctx context.Context) error {
	if w.store == nil {
		return nil
	}
	// Any failure here stops the server. Opening without, say, the contracts would lose what is held in them.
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
		if err := json.Unmarshal([]byte(js), &d); err != nil {
			slog.Error("a saved system cannot be read and starts fresh", "system", sysID, "err", err)
			continue
		}
		universe.CatchUpBelts(star, &d, w.now().UnixMilli())
		w.systems[sysID] = &SystemInstance{State: universe.HydrateStarSystem(star, &d), TimeScale: 1.0, dead: deadDrones(star, d)}
		for _, id := range d.OpenedVaultIDs {
			w.openedVaults[id] = true
		}
	}
	if w.discoveries, err = w.store.LoadDiscoveries(ctx); err != nil {
		return err
	}
	if w.sharedStructures, err = w.store.LoadSharedStructures(ctx); err != nil {
		return err
	}
	for i := range w.sharedStructures {
		if st := &w.sharedStructures[i]; st.Raided.Slower > 0 {
			w.raidedStations[st.ID] = true
		}
	}
	if w.orders, err = w.store.LoadOpenMarketOrders(ctx); err != nil {
		return err
	}
	if w.contracts, err = w.store.LoadContracts(ctx); err != nil {
		return err
	}
	if w.bpcs, err = w.store.LoadBPCs(ctx); err != nil {
		return err
	}
	w.saved("chat", w.store.PruneChat(ctx, time.Now().AddDate(0, 0, -chatDays).UnixMilli()))
	if w.chat, err = w.store.LoadRecentChat(ctx, 50); err != nil {
		return err
	}

	closed, err := w.store.LoadWorldState(ctx, chatClosedKey)
	if err != nil {
		return err
	}
	w.chatClosed = closed == "true"
	if err := w.loadOpenReports(ctx); err != nil {
		return err
	}

	// Restore players (including IN_TRANSIT jumps surviving restart!)
	recs, err := w.store.ListPlayers(ctx)
	if err != nil {
		return err
	}
	parts, err := w.loadPartsLocked(ctx)
	if err != nil {
		return err
	}
	savedAt := map[string]int64{}
	for _, r := range recs {
		ps := w.newDefaultSession(r.ID, r.Callsign)
		ps.Guest, ps.SignInEpoch = r.PasswordHash == "", r.Epoch
		if r.StateJSON != "" {
			var saved persistedPlayerState
			if err := json.Unmarshal([]byte(r.StateJSON), &saved); err != nil {
				// Joining as a beginner would overwrite what is left of the save.
				slog.Error("a player's save cannot be read, so they cannot join until it is repaired", "player", r.ID, "err", err)
				continue
			} else {
				ps.CurrentSystemID = saved.CurrentSystemID
				ps.Player = saved.Player
				if ps.Player.Cargo == nil {
					ps.Player.Cargo = make(map[catalog.ResourceID]int)
				}
				if ps.Player.Tuning == nil {
					ps.Player.Tuning = map[string]string{}
				}
				loadShips(&ps.Player)
				ps.AllCharted, ps.InstantJump = saved.AllCharted, saved.InstantJump
				if saved.Charted != nil {
					ps.Charted = saved.Charted
				}
				if saved.Outposts != nil { // from before they had rows of their own
					ps.Outposts = saved.Outposts
				}
				if saved.PlanetRecords != nil {
					ps.PlanetRecords = saved.PlanetRecords
					for id := range ps.PlanetRecords {
						ps.touchedGround[id] = true
					}
				}
				if err := ps.addPartsLocked(parts[r.ID]); err != nil {
					slog.Error("a player's save cannot be read, so they cannot join until it is repaired", "player", r.ID, "err", err)
					continue
				}
				savedAt[r.ID] = saved.SavedAtMs
				for i := range ps.Outposts {
					if op := &ps.Outposts[i]; op.BuildPercent == 0 { // from before planets had surfaces
						if d := w.planetLocked(op.PlanetID); d != nil {
							planet.InitOutpost(op, d.profile)
						}
					}
				}
				ps.Monuments = saved.Monuments
				ps.Expedition, ps.Crew = saved.Expedition, saved.Crew
				ps.BoardDay, ps.BoardKills = saved.BoardDay, saved.BoardKills
				ps.FoundNests, ps.DeepNotes, ps.HiveClues = saved.FoundNests, saved.DeepNotes, saved.HiveClues
				ps.Hunts, ps.Trophies, ps.HuntSeen = saved.Hunts, saved.Trophies, saved.HuntSeen
				w.loadRaidsLocked(ps, saved.Raids)
				ps.Friends, ps.FriendAsks, ps.ShowWhere = saved.Friends, saved.FriendAsks, saved.ShowWhere
				ps.Blocked, ps.MutedUntilMs = saved.Blocked, saved.MutedUntilMs
				ps.BannedUntilMs, ps.BanReason, ps.MustRename = saved.BannedUntilMs, saved.BanReason, saved.MustRename
				ps.Notices = saved.Notices
				ps.ConductVersion, ps.ConductAtMs = saved.ConductVersion, saved.ConductAtMs
				ps.Phones, ps.AwayPlan = saved.Phones, saved.AwayPlan
				if saved.FleetShips != nil {
					ps.FleetShips = saved.FleetShips
				}
				if saved.UnlockedResearch != nil {
					ps.UnlockedResearch = saved.UnlockedResearch
				}
				if saved.ResearchQueue != nil {
					ps.ResearchQueue = saved.ResearchQueue
				} else { // from before research took time
					ps.UnlockedResearch = upgradeResearch(ps.UnlockedResearch)
				}
				ps.UnlockedResearch, ps.ResearchQueue = splitWards(ps.UnlockedResearch, ps.ResearchQueue)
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
				if saved.Warehouses != nil {
					ps.Warehouses = saved.Warehouses
				}
				if saved.Jobs != nil {
					ps.Jobs = saved.Jobs
				}
				if saved.ExchangeAllowance != nil {
					ps.ExchangeAllowance = *saved.ExchangeAllowance
				}
				ps.NPCTrade, ps.boughtFrom, ps.Haul = saved.NPCTrade, saved.BoughtFrom, saved.Haul
				ps.Story, ps.Lives = saved.Story, saved.Lives
				ps.HoldingsAccum, ps.HoldingsUnpaid = saved.HoldingsAccum, saved.HoldingsUnpaid
				ps.UpkeepAccum, ps.FleetUnpaid, ps.OfflineSec = saved.UpkeepAccum, saved.FleetUnpaid, saved.OfflineSec
				ps.LossWaitSec = saved.LossWaitSec
				ps.CareFund = saved.CareFund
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
		for i := range ps.Outposts {
			w.settleLocked(ps.Outposts[i].PlanetID, ps)
		}
	}
	for id, ms := range savedAt {
		w.catchUpTimersLocked(w.players[id], ms)
	}
	for _, ps := range w.players {
		w.landStatuesLocked(ps)
		w.showRecordLocked(ps)
	}
	w.mendFriendsLocked()
	w.upgradeOrdersLocked(ctx)
	if err := w.loadOffersTakenLocked(ctx); err != nil {
		return err
	}
	return w.loadHistory(ctx)
}

type persistedPlayerState struct {
	CurrentSystemID   string                                `json:"currentSystemId"`
	Player            catalog.PlayerState                   `json:"player"`
	Charted           map[string]bool                       `json:"charted"`
	AllCharted        bool                                  `json:"allCharted,omitempty"`
	InstantJump       bool                                  `json:"instantJump,omitempty"`
	Outposts          []catalog.OutpostState                `json:"outposts,omitempty"` // only in saves from before PlayerPart
	FleetShips        []catalog.AutomatedShip               `json:"fleetShips"`
	UnlockedResearch  []catalog.ResearchID                  `json:"unlockedResearch"`
	ResearchQueue     []catalog.ResearchJob                 `json:"researchQueue"` // nil in saves from before research took time
	Jobs              []catalog.ProductionJob               `json:"jobs,omitempty"`
	SavedAtMs         int64                                 `json:"savedAtMs,omitempty"`
	StatsTracker      catalog.StatsTracker                  `json:"statsTracker"`
	MilestonesFlags   map[string]bool                       `json:"milestonesFlags"`
	BountyKills       map[string]int                        `json:"bountyKills,omitempty"`
	NextOutpostID     int                                   `json:"nextOutpostId"`
	NextFleetID       int                                   `json:"nextFleetId"`
	Warehouses        map[string]map[catalog.ResourceID]int `json:"warehouses,omitempty"`
	ExchangeAllowance *float64                              `json:"exchangeAllowance,omitempty"` // nil in saves from before allowances
	NPCTrade          npcTrade                              `json:"npcTrade,omitzero"`
	BoughtFrom        map[string]int                        `json:"boughtFrom,omitempty"`
	Haul              haulState                             `json:"haul"`
	Story             storyState                            `json:"story,omitzero"`
	Lives             livesState                            `json:"lives,omitzero"`
	UpkeepAccum       float64                               `json:"upkeepAccum,omitempty"`
	FleetUnpaid       bool                                  `json:"fleetUnpaid,omitempty"`
	HoldingsAccum     float64                               `json:"holdingsAccum,omitempty"`
	HoldingsUnpaid    bool                                  `json:"holdingsUnpaid,omitempty"`
	OfflineSec        float64                               `json:"offlineSec,omitempty"`
	LossWaitSec       float64                               `json:"lossWaitSec,omitempty"`
	CareFund          int64                                 `json:"careFund,omitempty"`
	PlanetRecords     map[string]*catalog.PlanetRecord      `json:"planetRecords,omitempty"` // the same
	Expedition        *catalog.Expedition                   `json:"expedition,omitempty"`
	Monuments         []catalog.SpaceMonument               `json:"monuments,omitempty"`
	Crew              catalog.CrewState                     `json:"crew,omitzero"`
	BoardDay          int64                                 `json:"boardDay,omitempty"`
	BoardKills        []int                                 `json:"boardKills,omitempty"`
	FoundNests        map[string]bool                       `json:"foundNests,omitempty"`
	HiveClues         map[string]int                        `json:"hiveClues,omitempty"`
	Hunts             map[string]*hunt                      `json:"hunts,omitempty"`
	Trophies          []catalog.Trophy                      `json:"trophies,omitempty"`
	HuntSeen          bool                                  `json:"huntSeen,omitempty"`
	Raids             raidState                             `json:"raids,omitzero"`
	DeepNotes         map[string]deepNote                   `json:"deepNotes,omitempty"`
	Blocked           []catalog.BlockedPilot                `json:"blocked,omitempty"`
	Friends           []string                              `json:"friends,omitempty"`
	FriendAsks        []friendAsk                           `json:"friendRequests,omitempty"`
	ShowWhere         bool                                  `json:"showWhere,omitempty"`
	MutedUntilMs      int64                                 `json:"mutedUntilMs,omitempty"`
	BannedUntilMs     int64                                 `json:"bannedUntilMs,omitempty"`
	BanReason         string                                `json:"banReason,omitempty"`
	MustRename        bool                                  `json:"mustRename,omitempty"`
	Notices           []catalog.Notice                      `json:"notices,omitempty"`
	ConductVersion    int                                   `json:"conductVersion,omitempty"`
	ConductAtMs       int64                                 `json:"conductAtMs,omitempty"`
	Phones            []phone                               `json:"phones,omitempty"`
	AwayPlan          []catalog.AheadNote                   `json:"awayPlan,omitempty"`
}

func (w *World) newDefaultSession(id, callsign string) *PlayerSession {
	allowance, _ := w.allowanceLocked()
	charted := make(map[string]bool)
	w.starIndex.Near(0, 0, coreReachLY, func(s catalog.StarSystemDef, _ float64) {
		if s.Security == catalog.SecurityCore {
			charted[s.ID] = true
		}
	})
	sys := w.ensureSystem(catalog.CoreHomeSystemID)
	var sel *string
	if len(sys.State.Asteroids) > 0 {
		v := sys.State.Asteroids[0].ID
		sel = &v
	}
	ps := &PlayerSession{
		ID:              id,
		Callsign:        callsign,
		CurrentSystemID: catalog.CoreHomeSystemID,
		Player: catalog.PlayerState{
			X: 375, Y: -70, Angle: 0,
			Tuning:           map[string]string{},
			Hull:             catalog.Hulls[catalog.HullVesper].MaxHull,
			Shield:           catalog.Modules["shield_t1"].ShieldMax,
			Fuel:             catalog.Modules["tank_t1"].FuelCapacity,
			Credits:          catalog.Rules.Player.StarterCredits,
			Cargo:            make(map[catalog.ResourceID]int),
			Order:            catalog.ShipOrder{Type: "IDLE"},
			SelectedTargetID: sel,
			InsuranceTier:    catalog.InsuranceNone,
		},
		Charted:           charted,
		Outposts:          make([]catalog.OutpostState, 0),
		FleetShips:        make([]catalog.AutomatedShip, 0),
		UnlockedResearch:  make([]catalog.ResearchID, 0),
		ResearchQueue:     make([]catalog.ResearchJob, 0),
		Jobs:              make([]catalog.ProductionJob, 0),
		Events:            make([]catalog.TelemetryEvent, 0),
		MilestonesFlags:   make(map[string]bool),
		BountyKills:       make(map[string]int),
		NextEventID:       1,
		NextOutpostID:     1,
		NextFleetID:       1,
		PlanetRecords:     make(map[string]*catalog.PlanetRecord),
		savedParts:        make(map[partKey]uint64),
		touchedGround:     make(map[string]bool),
		macroAt:           w.simTime,
		macroDue:          w.simTime + float64(hashShipID(id)%macroTurns+1)/macroTurns,
		Warehouses:        make(map[string]map[catalog.ResourceID]int),
		ExchangeAllowance: allowance,
	}
	loadShips(&ps.Player)
	return ps
}

func (w *World) ensureSystem(sysID string) *SystemInstance {
	inst, ok := w.systems[sysID]
	if ok {
		if inst.State.Star.Security == catalog.SecurityDeepVoid && (inst.deep == nil || inst.deep != w.deep) {
			w.placeDeepLocked(inst)
		}
		return inst
	}
	star := w.stars[sysID]
	inst = &SystemInstance{State: universe.HydrateStarSystem(star, nil), TimeScale: 1.0}
	w.systems[sysID] = inst
	if star.Security == catalog.SecurityDeepVoid {
		w.placeDeepLocked(inst)
	}
	w.placeColonyLocked(inst)
	return inst
}

func (w *World) RegisterNewPlayer(id, callsign string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.newDefaultSession(id, callsign)
	w.pushEvent(ps, "info", fmt.Sprintf("Connected to persistent shard as %s.", callsign))
	w.players[id] = ps
	js, _, _ := w.marshalPlayerState(ps)
	return js, nil
}

// DropNewPlayer undoes RegisterNewPlayer when the account could not be stored.
func (w *World) DropNewPlayer(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.players, id)
	w.fleetsSeen = nil
}

// PlayerCount is how many players this world knows, online or not.
func (w *World) PlayerCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.players)
}

// HasPlayer reports whether this world knows the player.
func (w *World) HasPlayer(playerID string) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, ok := w.players[playerID]
	return ok
}

// SetPlayerOnline records one connection opening or closing. A player may hold several
// at once, and only leaves the world when the last closes; mid-combat the ship then
// stays behind for combatLingerSec.
// KeepsPlace is how long a pilot who left can come back to a full server.
var KeepsPlace = 5 * time.Minute

// Full says if no more pilots can join. A limit of 0 is none.
func (w *World) Full(limit int) bool {
	return limit > 0 && w.GetOnlineCount() >= limit
}

// Enter brings a pilot online, unless limit others are. Whoever was here moments ago, such as
// before their phone lost its signal, still has a place, and so has a pilot who was only just made.
func (w *World) Enter(playerID string, limit int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	ps := w.players[playerID]
	if ps != nil && limit > 0 && !ps.Online && ps.OfflineSec >= KeepsPlace.Seconds() && w.onlineLocked() >= limit {
		return false
	}
	w.setOnlineLocked(playerID, true)
	return true
}

func (w *World) SetPlayerOnline(playerID string, online bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.setOnlineLocked(playerID, online)
}

func (w *World) setOnlineLocked(playerID string, online bool) {
	ps, ok := w.players[playerID]
	if !ok {
		return
	}
	if online {
		if ps.Connections == 0 {
			ps.Player.Aim, ps.Player.Helm = nil, nil
			ps.Raids.Away = 0
			w.restFromRaidsLocked(ps)
			w.noticeDeepLocked(ps)
		}
		ps.Connections++
		welcomeBack(ps)
		ps.Online = true
		ps.LingerLeft = 0
		ps.OfflineSec = 0
		ps.forgetAwayPlan()
		return
	}
	ps.Connections = max(0, ps.Connections-1)
	if ps.Connections > 0 {
		return
	}
	ps.Player.Aim, ps.Player.Helm = nil, nil
	if ps.inCombat() {
		ps.LingerLeft = combatLingerSec
		w.pushEvent(ps, "warn", fmt.Sprintf("Connection lost in combat. Your ship stayed in space, open to attack, for up to %.0fs.", combatLingerSec))
	} else {
		ps.Online = false
	}
	w.savePlayerLocked(context.Background(), ps)
}

func (w *World) GetOnlineCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.onlineLocked()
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

func (w *World) GetTickHz() int  { return w.tickHz }
func (w *World) GetSeed() uint32 { return w.worldSeed }

func (w *World) pushEvent(ps *PlayerSession, severity, msg string) {
	ev := catalog.TelemetryEvent{
		ID:       ps.NextEventID,
		Time:     w.simTime,
		Severity: severity,
		Message:  msg,
	}
	ps.NextEventID++
	if len(ps.Events) < 24 {
		ps.Events = append(ps.Events, ev)
	}
	copy(ps.Events[1:], ps.Events)
	ps.Events[0] = ev
}

func (w *World) recordLedger(ctx context.Context, reason string, entries []store.LedgerEntry) {
	if w.store == nil || len(entries) == 0 {
		return
	}
	txID := w.genID("tx")
	if w.saved("ledger", w.store.RecordLedgerTx(ctx, txID, reason, entries, time.Now().UnixMilli())) {
		w.ledgerTxTotal++
	}
}

// saved reports whether a write was accepted. Most are queued, and the queue logs those that
// fail later. Failures are logged at most every ten seconds.
func (w *World) saved(what string, err error) bool {
	if err != nil && time.Since(w.storeErrAt) > 10*time.Second {
		w.storeErrAt = time.Now()
		slog.Error("could not save to the database", "what", what, "err", err)
	}
	return err == nil
}

func (w *World) marshalPlayerState(ps *PlayerSession) (state, transit string, err error) {
	st := persistedPlayerState{
		CurrentSystemID:   ps.CurrentSystemID,
		Player:            ps.Player,
		Charted:           ps.Charted,
		AllCharted:        ps.AllCharted,
		InstantJump:       ps.InstantJump,
		FleetShips:        ps.FleetShips,
		UnlockedResearch:  ps.UnlockedResearch,
		ResearchQueue:     ps.ResearchQueue,
		Jobs:              ps.Jobs,
		SavedAtMs:         w.now().UnixMilli(),
		StatsTracker:      ps.StatsTracker,
		MilestonesFlags:   ps.MilestonesFlags,
		BountyKills:       ps.BountyKills,
		NextOutpostID:     ps.NextOutpostID,
		NextFleetID:       ps.NextFleetID,
		Warehouses:        ps.Warehouses,
		ExchangeAllowance: &ps.ExchangeAllowance,
		NPCTrade:          ps.NPCTrade,
		BoughtFrom:        ps.stillBought(),
		Haul:              ps.Haul,
		Lives:             ps.Lives,
		Story:             ps.Story,
		UpkeepAccum:       ps.UpkeepAccum,
		FleetUnpaid:       ps.FleetUnpaid,
		HoldingsAccum:     ps.HoldingsAccum,
		HoldingsUnpaid:    ps.HoldingsUnpaid,
		OfflineSec:        ps.OfflineSec,
		LossWaitSec:       ps.LossWaitSec,
		CareFund:          ps.CareFund,
		Expedition:        ps.Expedition,
		Monuments:         ps.Monuments,
		Crew:              ps.Crew,
		BoardDay:          ps.BoardDay,
		BoardKills:        ps.BoardKills,
		FoundNests:        ps.FoundNests,
		HiveClues:         ps.HiveClues,
		Hunts:             ps.Hunts,
		Trophies:          ps.Trophies,
		HuntSeen:          ps.HuntSeen,
		Raids:             ps.Raids,
		DeepNotes:         ps.DeepNotes,
		Blocked:           ps.Blocked,
		Friends:           ps.Friends,
		FriendAsks:        ps.FriendAsks,
		ShowWhere:         ps.ShowWhere,
		MutedUntilMs:      ps.MutedUntilMs,
		BannedUntilMs:     ps.BannedUntilMs,
		BanReason:         ps.BanReason,
		MustRename:        ps.MustRename,
		Notices:           ps.Notices,
		ConductVersion:    ps.ConductVersion,
		ConductAtMs:       ps.ConductAtMs,
		Phones:            ps.Phones,
		AwayPlan:          ps.AwayPlan,
	}
	b, err := json.Marshal(st)
	jt := ""
	if ps.Player.JumpTransit != nil {
		jb, _ := json.Marshal(ps.Player.JumpTransit)
		jt = string(jb)
	}
	return string(b), jt, err
}

func (w *World) savePlayerLocked(ctx context.Context, ps *PlayerSession) {
	ps.Dirty = false
	if w.store == nil || w.simulated || ps.pretend {
		return
	}
	stateJS, transitJS, err := w.marshalPlayerState(ps)
	if err != nil { // keep the last good save rather than write an empty one
		ps.Dirty = !w.saved("player", err)
		return
	}
	w.saveMinedBeltLocked(ctx, ps)
	// A save that the database refuses is tried again with the next flush.
	ps.Dirty = !w.saved("player", w.store.SavePlayerState(ctx, ps.ID, ps.CurrentSystemID, stateJS, transitJS, time.Now().UnixMilli(), ps.changedPartsLocked()...))
}

// saveMinedBeltLocked saves the belt a pilot mined with their hold, or a crash would give the ore back.
func (w *World) saveMinedBeltLocked(ctx context.Context, ps *PlayerSession) {
	if inst := w.systems[ps.minedIn]; inst != nil && inst.beltUnsaved {
		w.saveSystemDeltaLocked(ctx, ps.minedIn)
	}
	ps.minedIn = ""
}

func (w *World) saveSystemDeltaLocked(ctx context.Context, sysID string) {
	if w.store == nil || w.simulated {
		return
	}
	inst, ok := w.systems[sysID]
	if !ok {
		return
	}
	inst.beltUnsaved = false
	curAst := make(map[string]int, len(inst.State.Asteroids))
	for _, a := range inst.State.Asteroids {
		curAst[a.ID] = a.Amount
	}
	astAmounts := make(map[string]int, len(inst.untouchedBelt()))
	for _, fa := range inst.untouchedBelt() {
		astAmounts[fa.ID] = curAst[fa.ID]
	}
	destroyed := make([]string, 0)
	for _, d := range inst.dead {
		destroyed = append(destroyed, d.ID)
	}
	var returnedDrones []string
	for _, d := range slices.Concat(inst.State.Drones, inst.dead) {
		if d.Returned {
			returnedDrones = append(returnedDrones, d.ID)
		}
	}
	salvaged := make([]string, 0)
	var returned []string
	for _, d := range inst.State.Derelicts {
		if d.Salvaged {
			salvaged = append(salvaged, d.ID)
		} else if d.Returned {
			returned = append(returned, d.ID)
		}
	}
	var opened []string
	for _, pl := range inst.State.Planets {
		if w.openedVaults[pl.ID] {
			opened = append(opened, pl.ID)
		}
		if hall := hallKey(pl.ID); w.openedVaults[hall] {
			opened = append(opened, hall)
		}
	}
	delta := catalog.SystemDelta{
		OpenedVaultIDs:      opened,
		ReturnedDroneIDs:    returnedDrones,
		Charted:             true,
		AsteroidAmounts:     astAmounts,
		AsteroidsAt:         w.now().UnixMilli(),
		DestroyedDroneIDs:   destroyed,
		SalvagedDerelictIDs: salvaged,
		ReturnedDerelictIDs: returned,
		Wrecks:              make([]catalog.WreckEntity, 0),
	}
	for _, wr := range inst.State.Wrecks {
		if len(wr.Cargo) > 0 { // an empty one is only there for a moment longer
			delta.Wrecks = append(delta.Wrecks, wr)
		}
	}
	js, _ := json.Marshal(delta)
	w.saved("system", w.store.SaveSystemDelta(ctx, sysID, string(js), time.Now().UnixMilli()))
}

// WaitForSaves returns once the database has everything saved so far, or has refused it.
func (w *World) WaitForSaves() {
	if w.store != nil {
		w.commitSaves()
		w.store.Wait()
	}
}

// ConfirmSaves waits up to 20 seconds, and returns an error unless everything so far is in the database.
func (w *World) ConfirmSaves() error {
	if w.store == nil {
		return nil
	}
	w.commitSaves()
	return w.store.WaitAtMost(20 * time.Second)
}

func (w *World) commitSaves() {
	w.mu.Lock()
	defer w.mu.Unlock() // which commits
}

// SaveState tells how saving goes.
func (w *World) SaveState() store.QueueState {
	if w.store == nil {
		return store.QueueState{}
	}
	return w.store.State()
}

// FlushAll saves everything, and returns an error unless it is all in the database.
func (w *World) FlushAll() error {
	w.saveAll()
	return w.ConfirmSaves()
}

func (w *World) saveAll() {
	w.mu.Lock()
	defer w.mu.Unlock()
	ctx := context.Background()
	w.saveTownsLocked()
	w.saveSkyLocked()
	for _, ps := range w.players {
		w.recordMinedLocked(ps)
		w.savePlayerLocked(ctx, ps)
	}
	for sysID := range w.systems {
		w.saveSystemDeltaLocked(ctx, sysID)
	}
}

func (w *World) computeStats(ps *PlayerSession) catalog.ComputedShipStats {
	p := &ps.Player
	ship := p.Flown()
	hull := catalog.Hulls[ship.Chassis]
	drive, scanner, shield := ship.CorePart(catalog.SlotDrive), ship.CorePart(catalog.SlotScanner), ship.CorePart(catalog.SlotShield)
	guns := ship.Guns()
	main, dps, reach, magazine := guns[0], 0.0, 0.0, 0.0
	for i := range guns {
		g := &guns[i]
		g.DPS *= hull.WeaponDamageMult * ps.effect("weapon") * tune(p, "weaponDps")
		g.Range *= tune(p, "weaponRange")
		dps, reach, magazine = dps+g.DPS, math.Max(reach, g.Range), math.Max(magazine, g.Magazine)
	}
	miningYield, miningRange := ship.Mining()
	bays := ship.BayEffects()
	work := 1.0
	if p.Unpaid {
		work = catalog.Rules.Combat.Heavy.UnpaidShare
	}
	for i := range guns {
		guns[i].DPS *= work
	}

	return catalog.ComputedShipStats{
		MaxHull:            math.Round((hull.MaxHull + bays.Hull) * tune(p, "maxHull")),
		MaxShield:          (shield.ShieldMax*hull.ShieldMult + bays.Shield) * tune(p, "maxShield"),
		ShieldRegen:        shield.ShieldRegen * hull.ShieldRegenMult * tune(p, "shieldRegen") * work,
		MaxSpeed:           hull.BaseSpeed * bays.Speed * tune(p, "maxSpeed") * work,
		TurnRate:           hull.TurnRate * bays.Turn,
		CargoCapacity:      math.Max(0, wholeHold(ship, p.Tuning)-passengerRoom(ps)),
		MaxFuel:            ship.FuelCapacity(),
		JumpRangeLY:        math.Round(drive.JumpRangeLY*hull.JumpRangeMult*ps.effect("jumpRange")*tune(p, "jumpRange")*10) / 10,
		ScanRangeLY:        math.Round(scanner.ScanRangeLY*hull.ScanRangeMult*ps.effect("scanRange")*10) / 10,
		HazardRating:       ship.HazardRating(),
		MiningYieldPerSec:  miningYield * hull.MiningSpeedMult * ps.effect("mining") * tune(p, "miningYield"),
		MiningRange:        miningRange * tune(p, "miningRange"),
		Guns:               guns,
		WeaponType:         main.Type,
		WeaponDPS:          dps * work,
		WeaponRange:        reach,
		WeaponFireInterval: main.FireInterval,
		Magazine:           magazine,
		FuelPerLY:          catalog.Rules.Travel.BaseFuelPerLY * hull.FuelEfficiencyMult * bays.Fuel * tune(p, "fuelPerLY"),
		ShieldDamage:       tune(p, "shieldDamage") * catalog.Rules.Combat.ShieldMult[main.Type],
		HullDamage:         tune(p, "hullDamage") * catalog.Rules.Combat.HullMult[main.Type],
		TotalAssetValue:    ship.Value(),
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

// colonyDemandLocked returns how much each system's colonies lift local prices, before
// each resource's weight. Colonies of every player count, since the market is shared.
func (w *World) colonyDemandLocked() map[string]float64 {
	d := catalog.Rules.Colony.Demand
	out := make(map[string]float64)
	for _, ps := range w.players {
		for i := range ps.Outposts {
			op := &ps.Outposts[i]
			if op.Tier != catalog.OutpostTierColony {
				continue
			}
			out[op.SystemID] += d.PerColony + float64(op.Stage)*d.PerStage +
				math.Min(1, op.Population/d.PopulationForMax)*d.MaxFromPopulation
		}
	}
	return out
}

// marketBaseline is the price multiplier a market drifts back to.
func marketBaseline(star catalog.StarSystemDef, resID catalog.ResourceID, colonyDemand float64) float64 {
	d := catalog.Rules.Colony.Demand
	return catalog.ClampMarketMultiplier(catalog.Rules.Market.Baselines[star.Security][resID] +
		math.Min(d.MaxTotal, colonyDemand)*d.Weights[resID])
}

// nudgeMarketTowardDemandLocked raises prices partway at once when a colony grows.
func (w *World) nudgeMarketTowardDemandLocked(sysID string) {
	mm, demand := w.marketLocked(sysID), w.colonyDemandLocked()[sysID]
	for _, rid := range catalog.TradedOrder {
		if base := marketBaseline(w.stars[sysID], rid, demand); base > mm[rid] {
			mm[rid] = catalog.ClampMarketMultiplier(mm[rid] + (base-mm[rid])*catalog.Rules.Colony.Demand.GrowthNudge)
		}
	}
}

// marketLocked returns the system's live price multipliers, opening the market if needed.
func (w *World) marketLocked(sysID string) map[catalog.ResourceID]float64 {
	if mm, ok := w.markets[sysID]; ok {
		return mm
	}
	mm, demand := make(map[catalog.ResourceID]float64), w.colonyDemandLocked()[sysID]
	for _, rid := range catalog.TradedOrder {
		mm[rid] = marketBaseline(w.stars[sysID], rid, demand)
	}
	w.markets[sysID] = mm
	return mm
}

func (w *World) quoteLocked(sysID string, rid catalog.ResourceID) catalog.MarketQuote {
	mult := catalog.ClampMarketMultiplier(w.marketLocked(sysID)[rid])
	base := float64(catalog.Resources[rid].BasePrice) * mult
	sell := max(1, int64(math.Floor(base*catalog.Rules.Market.ExchangeBuys[rid])))
	buy := int64(math.Ceil(base * catalog.Rules.Market.ExchangeSells))
	return catalog.MarketQuote{SellPrice: sell, BuyPrice: buy, Multiplier: math.Round(mult*100) / 100}
}

func (w *World) getMarketQuotesLocked(sysID string) map[catalog.ResourceID]catalog.MarketQuote {
	out := make(map[catalog.ResourceID]catalog.MarketQuote, len(catalog.TradedOrder))
	for _, rid := range catalog.TradedOrder {
		out[rid] = w.quoteLocked(sysID, rid)
	}
	return out
}

func relayReach(st *catalog.SharedModularStructure) float64 {
	if st.RelayRangeLY == 0 {
		return math.Inf(1)
	}
	return st.RelayRangeLY
}

// relayEndsLocked lists the systems with a relay a player can use, and how far it reaches. A link
// needs both ends to reach. Relays from before the limit, and the anchor at Cradle Prime, reach
// any distance.
func (w *World) relayEndsLocked(playerID string) map[string]float64 {
	ends := make(map[string]float64)
	for i := range w.sharedStructures {
		st := &w.sharedStructures[i]
		if st.HasJumpRelay && w.mayUseLocked(st, playerID) {
			ends[st.SystemID] = math.Max(ends[st.SystemID], relayReach(st))
		}
	}
	for id, r := range w.landmarkState.Relays {
		if r.Done {
			ends[id] = math.Max(ends[id], catalog.Landmarks.Relay.RangeLY)
		}
	}
	if len(ends) > 0 {
		ends[catalog.CoreHomeSystemID] = math.Inf(1)
	}
	return ends
}

// relayWeb is what the relays in ends amount to. Comparing every pair takes long with hundreds of
// relays, and they rarely change, so the last answer is kept: one for all who use only public
// relays, and one for each player with a private one.
type relayWeb struct {
	ends   map[string]float64
	links  []catalog.RelayLink
	joined map[string]bool    // to Cradle Prime, through others if need be
	reach  map[string]float64 // ends as clients get them, which have no infinity in JSON
}

func (w *World) relayWebLocked(playerID string) *relayWeb {
	ends := w.relayEndsLocked(playerID)
	if w.relays != nil && maps.Equal(w.relays.ends, ends) {
		return w.relays
	}
	ps := w.players[playerID]
	if ps != nil && ps.relays != nil && maps.Equal(ps.relays.ends, ends) {
		return ps.relays
	}
	web := w.makeRelayWeb(ends)
	if public := w.relayEndsLocked(""); ps == nil || maps.Equal(public, ends) {
		w.relays = web
		if ps != nil {
			ps.relays = nil
		}
	} else {
		ps.relays = web
	}
	return web
}

func (w *World) makeRelayWeb(ends map[string]float64) *relayWeb {
	type end struct {
		id          string
		x, y, reach float64
	}
	list := make([]end, 0, len(ends))
	for _, id := range slices.Sorted(maps.Keys(ends)) {
		if s, ok := w.stars[id]; ok {
			list = append(list, end{id, s.X, s.Y, ends[id]})
		}
	}
	web := &relayWeb{ends: ends, links: make([]catalog.RelayLink, 0), joined: map[string]bool{catalog.CoreHomeSystemID: true}, reach: make(map[string]float64, len(ends))}
	for id, ly := range ends {
		if web.reach[id] = ly; math.IsInf(ly, 1) {
			web.reach[id] = 0
		}
	}
	for i, a := range list {
		for _, b := range list[i+1:] {
			if ly := math.Hypot(a.x-b.x, a.y-b.y); ly <= math.Min(a.reach, b.reach) {
				web.links = append(web.links, catalog.RelayLink{FromSystemID: a.id, ToSystemID: b.id, DistanceLY: ly})
			}
		}
	}
	for grown := true; grown; {
		grown = false
		for _, l := range web.links {
			if web.joined[l.FromSystemID] != web.joined[l.ToSystemID] {
				web.joined[l.FromSystemID], web.joined[l.ToSystemID], grown = true, true, true
			}
		}
	}
	return web
}

// relayLinksLocked lists every pair of relays that are linked. Do not change what it returns.
func (w *World) relayLinksLocked(playerID string) []catalog.RelayLink {
	return w.relayWebLocked(playerID).links
}

// relayNetworkLocked is every system that relays join to Cradle Prime. Do not change what it returns.
func (w *World) relayNetworkLocked(playerID string) map[string]bool {
	return w.relayWebLocked(playerID).joined
}

func (w *World) Step(dt float64) {
	if dt <= 0 || dt > 0.25 {
		dt = 0.05
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.store != nil && w.store.Stuck() {
		return // the game stands still until it can be saved again
	}
	w.simTime += dt
	w.macroAccum += dt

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
		w.stepCombatTimersLocked(ps, dt)
		if !ps.Online && (isAboard(&ps.Player) || ps.Player.JumpTransit == nil) {
			w.rideLocked(ps, dt)
			continue
		}
		w.payCrewLocked(ps, dt)
		w.mendHangarLocked(ps, dt)
		w.stepBoatLocked(ps, dt)
		w.stepNoticeLocked(ps, dt)
		stats := w.computeStats(ps)
		if p := &ps.Player; p.Dig != nil && (p.Order.Type != "MINE" || p.Order.Way == "" || p.DockedStationID != nil || p.JumpTransit != nil) {
			ps.dig, p.Dig = nil, nil
		}
		if ps.Player.EmergenceFlash > 0 {
			ps.Player.EmergenceFlash = math.Max(0, ps.Player.EmergenceFlash-dt*1.6)
		}
		if ps.ScanPulse != nil {
			ps.ScanPulse.Age += dt
			if ps.ScanPulse.Age >= ps.ScanPulse.Duration {
				ps.ScanPulse = nil
			}
		}
		if w.rideLocked(ps, dt) {
			w.escapeAmbushLocked(ps)
			activeSystems[ps.CurrentSystemID] = true
			continue
		}
		if ps.Player.JumpTransit != nil {
			w.escapeAmbushLocked(ps)
			ps.Player.HazardDamageRate = 0
			ps.Player.JumpTransit.Elapsed += dt
			ps.Player.Shield = math.Min(stats.MaxShield, ps.Player.Shield+stats.ShieldRegen*0.5*dt)
			if ps.Player.JumpTransit.Elapsed >= ps.Player.JumpTransit.Duration && !w.passRelayLocked(ps, stats) {
				w.completeTransitArrivalLocked(ps)
			}
			continue
		}
		activeSystems[ps.CurrentSystemID] = true
		if ps.Player.JumpSpool != nil && !w.heldLocked(ps) { // a Snare stops the charging
			ps.Player.JumpSpool.Remaining -= dt
			if ps.Player.JumpSpool.Remaining <= 0 {
				w.enterJumpTransitLocked(ps)
				if ps.InstantJump {
					w.escapeAmbushLocked(ps)
					w.stepNoticeLocked(ps, 0) // a carrier loses track of them as well
					w.completeTransitArrivalLocked(ps)
				}
				continue
			}
		}
		if ps.Player.DockedStationID != nil {
			w.landSettlersLocked(ps)
			w.stayLandedLocked(ps)
			w.escapeAmbushLocked(ps)
			ps.Player.Shield = math.Min(stats.MaxShield, ps.Player.Shield+stats.ShieldRegen*4*dt)
			ps.Player.HazardDamageRate = 0
			ps.Player.Missiles = stats.Magazine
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

	// Tier-1 active-system defenses, AI fleet & drone combat (runs even while player is docked)
	if w.fleetsSeen == nil || w.simTime >= w.fleetsDue {
		w.fleetsSeen, w.fleetsDue = w.fleetsSeenLocked(activeSystems), w.simTime+0.25
	}
	left := w.leftInFightsLocked()
	for sysID, ships := range left {
		if w.stars[sysID].ID == "" {
			continue // from another map
		}
		inst := w.ensureSystem(sysID)
		sdt := dt * inst.TimeScale
		if !activeSystems[sysID] { // its pilot got away, but the drones are still at it
			w.stepSystemDefensesLocked(inst, sdt)
			w.stepDronesLocked(inst, sdt)
			stepVisitors(inst, sdt)
		}
		w.stepLeftLocked(inst, ships, sdt)
	}
	for sysID := range activeSystems {
		inst := w.ensureSystem(sysID)
		sdt := dt * inst.TimeScale
		w.stepSystemDefensesLocked(inst, sdt)
		w.stepActiveSystemFleetLocked(inst, w.fleetsSeen[sysID], sdt)
		w.stepDronesLocked(inst, sdt)
		stepVisitors(inst, sdt)
		w.fadeWrecksLocked(inst)
		w.stepHuntersLocked(inst, sdt)
		w.stepCallsLocked(inst, sdt)
		w.stepNestLocked(inst, sdt)
		w.stepStrongholdLocked(inst, sdt)
		w.stepNamedHuntersLocked(inst, sdt)
		w.stepRaidFightLocked(inst, sdt)
		w.stepCometHiveLocked(inst, sdt)
		w.stepSwellingLocked(inst, sdt)
	}

	w.stepPartiesLocked()

	// 1 Hz Tier-2 Macro loop
	if w.macroAccum >= 1.0 {
		mdt := w.macroAccum
		w.macroAccum = 0
		w.stepMarketsLocked(mdt)
		w.refillBeltsLocked(activeMiningBySys)
		w.expireCallsLocked(mdt)
		w.placeCallsLocked(mdt)
		w.stepNestsElsewhereLocked(mdt)
		w.stepStrongholdsElsewhereLocked(mdt)
		w.stepHuntersElsewhereLocked(mdt)
		w.stepTownsLocked(2)
		w.stepSkyLocked()
	}

	most, perHour := w.allowanceLocked()
	saves := 0
	for _, ps := range w.players {
		if w.simTime >= ps.macroDue {
			w.stepPilotMacroLocked(ps, w.simTime-ps.macroAt, most, perHour)
			ps.macroAt = w.simTime
			ps.macroDue = math.Max(ps.macroDue+1, w.simTime) // late steps are not made up one by one
			// Flight and the like are saved every few seconds, and pilots take turns: all at once the game would stutter.
			if len(ps.mined) > 0 && w.simTime >= ps.minedDue {
				w.recordMinedLocked(ps)
			}
			if ps.Dirty && w.simTime >= ps.saveDue && saves < maxSavesAStep {
				saves++
				ps.saveDue = w.simTime + 2.5
				w.savePlayerLocked(context.Background(), ps)
			}
		}
	}

	if w.minuteAccum += dt; w.minuteAccum >= 60 {
		w.minuteAccum = 0
		w.expireOrdersLocked(context.Background(), w.now().UnixMilli())
		w.coloniesAcceptLocked(context.Background())
		w.expireHaulsLocked(context.Background())
		w.returnRelicLocked(60, rand.Float64())
		w.returnDronesLocked(60, rand.Float64)
		w.balanceEconomyLocked()
		w.closeUnusedStationsLocked()
		w.dropGroundLocked()
		w.growDeepLocked()
	}

	for i, ps := range w.saveSoon {
		if w.players[ps.ID] == ps && !slices.Contains(w.saveSoon[:i], ps) {
			w.savePlayerLocked(context.Background(), ps)
		}
	}
	w.saveSoon = w.saveSoon[:0]

	// What the database refused is saved again.
	w.flushAccum += dt
	if w.flushAccum >= 3.0 {
		w.flushAccum = 0
		if w.store != nil {
			for _, id := range w.store.TakeFailedPlayers() {
				if ps := w.players[id]; ps != nil {
					ps.Dirty = true
				}
			}
		}
	}
}

const beltRefillSec = 30

// refillBeltsLocked grows asteroids back every 30 seconds in each system. Systems take
// turns, so a large explored map costs a little each second instead of a lot at once.
func (w *World) refillBeltsLocked(mining map[string]map[string]bool) {
	for sysID, inst := range w.systems {
		if inst.beltFull || w.simTime < inst.nextRefill {
			continue
		}
		if inst.nextRefill == 0 {
			inst.nextRefill = w.simTime + float64(hashShipID(sysID)%beltRefillSec)
			continue
		}
		inst.nextRefill = w.simTime + beltRefillSec
		changed, full := universe.ReplenishSystemAsteroids(&inst.State, inst.untouchedBelt(), mining[sysID], int(w.simTime/beltRefillSec))
		if changed {
			w.saveSystemDeltaLocked(context.Background(), sysID)
		}
		inst.beltFull = full && len(mining[sysID]) == 0
	}
}

// deadDrones are the drones a saved system is missing.
func deadDrones(star catalog.StarSystemDef, delta catalog.SystemDelta) []catalog.DroneEntity {
	all := delta
	all.DestroyedDroneIDs = nil
	return slices.DeleteFunc(universe.HydrateStarSystem(star, &all).Drones, func(d catalog.DroneEntity) bool {
		return !slices.Contains(delta.DestroyedDroneIDs, d.ID)
	})
}

// returnDronesLocked brings destroyed drones back to systems nobody is in, without the
// relics they once guarded.
func (w *World) returnDronesLocked(sec float64, roll func() float64) {
	occupied := map[string]bool{}
	for _, ps := range w.players {
		if ps.Online {
			occupied[ps.CurrentSystemID] = true
		}
	}
	for id, inst := range w.systems {
		if occupied[id] || len(inst.dead) == 0 {
			continue
		}
		var still []catalog.DroneEntity
		for _, d := range inst.dead {
			if roll() >= sec/(catalog.Rules.Map.DroneReturnHours*3600) {
				still = append(still, d)
				continue
			}
			d.Returned, d.Loot = true, maps.Clone(d.Loot)
			delete(d.Loot, catalog.ResourceRelic)
			inst.State.Drones = append(inst.State.Drones, d)
		}
		if len(still) < len(inst.dead) {
			inst.dead = still
			w.saveSystemDeltaLocked(context.Background(), id)
		}
	}
}

// returnRelicLocked sometimes puts a relic back in a looted deep void derelict, so that over
// time each active player's share comes to Rules.Map.RelicsPerPlayerWeek.
func (w *World) returnRelicLocked(sec, roll float64) {
	occupied, active := map[string]bool{}, 0
	for _, ps := range w.players {
		if ps.Online {
			occupied[ps.CurrentSystemID] = true
		}
		if ps.Online || ps.OfflineSec < 24*3600 {
			active++
		}
	}
	if roll >= float64(active)*catalog.Rules.Map.RelicsPerPlayerWeek*sec/(7*24*3600) {
		return
	}
	var looted []*catalog.DerelictEntity
	var where []string
	for id, inst := range w.systems {
		if occupied[id] || inst.State.Star.Security != catalog.SecurityDeepVoid {
			continue
		}
		for i := range inst.State.Derelicts {
			if d := &inst.State.Derelicts[i]; d.Salvaged {
				looted, where = append(looted, d), append(where, id)
			}
		}
	}
	if len(looted) == 0 {
		return
	}
	i := rand.Intn(len(looted))
	d := looted[i]
	d.Salvaged, d.Returned, d.SalvageProgress = false, true, 0
	d.Loot = map[catalog.ResourceID]int{catalog.ResourceRelic: 1}
	w.saveSystemDeltaLocked(context.Background(), where[i])
}

// stepOutpostExtraction adds mined units to storage. Output pauses while storage is full.
func stepOutpostExtraction(op *catalog.OutpostState, rid catalog.ResourceID, accum *float64, mined float64) {
	res, ok := catalog.Resources[rid]
	if !ok {
		return
	}
	fit := int(math.Floor((op.StorageCapacity - modular.ComputeStorageVolume(op.Storage) + 1e-9) / res.VolumePerUnit))
	if fit < 1 {
		return
	}
	*accum += mined
	if whole := int(math.Floor(*accum)); whole >= 1 {
		*accum -= float64(whole)
		op.Storage[rid] += min(whole, fit)
	}
}

// macroTurns is how many turns players take within a second at stepPilotMacroLocked, so that a
// server full of colonies has a little work in every step instead of all of it in one.
const macroTurns = 20

// maxSavesAStep keeps a step short when many pilots have something to save. The rest get their turn a second later.
const maxSavesAStep = 8

// stepMacroLocked does the slow part of the game for everyone at once.
func (w *World) stepMacroLocked(dt float64) {
	most, perHour := w.allowanceLocked()
	for _, ps := range w.players {
		w.stepPilotMacroLocked(ps, dt, most, perHour)
	}
	w.stepMarketsLocked(dt)
	w.stepTownsLocked(math.MaxInt)
}

// stepPilotMacroLocked runs everything a player owns that works by itself. Allowances are the
// exchange's for this moment.
func (w *World) stepPilotMacroLocked(ps *PlayerSession, dt, most, perHour float64) {
	ps.ExchangeAllowance = math.Min(most, ps.ExchangeAllowance+perHour*dt/3600)
	if !ps.Online {
		ps.OfflineSec += dt
	}
	w.stepResearchLocked(ps, dt)
	w.stepJobsLocked(ps, dt)
	w.stepSitesLocked(ps, dt)
	w.stepGovernorsLocked(ps, dt)
	w.stepCareLocked(ps, dt)
	w.stepRaidClockLocked(ps, dt)
	w.stepCrewLocked(ps)
	w.stepStoriesLocked(ps)
	w.stepLivesLocked(ps)
	if ps.OfflineSec <= catalog.Rules.Player.OfflineHours*3600 {
		w.stepPlayerOutpostsLocked(ps, dt, w.payHoldingsLocked(ps, dt))
		w.stepPlansLocked(ps, dt)
		w.stepPlayerFleetMacroLocked(ps, dt, ps.effect("output"), w.payFleetUpkeepLocked(ps, dt))
		w.stepRepairsLocked(ps, dt)
	}
	w.showLooksLocked(ps)
}

func (w *World) stepMarketsLocked(dt float64) {
	demand := w.colonyDemandLocked()
	for sysID, mm := range w.markets {
		star := w.stars[sysID]
		for _, rid := range catalog.TradedOrder {
			base := marketBaseline(star, rid, demand[sysID])
			mm[rid] = catalog.ClampMarketMultiplier(mm[rid] + (base-mm[rid])*math.Min(1, catalog.Rules.Market.ReversionPerSec*dt))
		}
	}
	w.refillReservesLocked(dt)
}

// stepPlayerOutpostsLocked runs outposts and colonies. Those that cost something only work if they are paid for.
func (w *World) stepPlayerOutpostsLocked(ps *PlayerSession, dt float64, paid bool) {
	if len(ps.Outposts) == 0 {
		return
	}
	r, c, bonus := catalog.Rules.Outpost, catalog.Rules.Colony, ps.effect("output")
	escorts := make(map[string]int)
	for i := range ps.FleetShips {
		if onPost(&ps.FleetShips[i]) {
			escorts[ps.FleetShips[i].TargetSystemID]++
		}
	}
	outposts, spires := 0, projectCover(ps)
	for i := range ps.Outposts {
		op := &ps.Outposts[i]
		d := w.planetLocked(op.PlanetID)
		free, share := false, 1.0
		if op.Tier == catalog.OutpostTierColony {
			place := colonyPlace(ps, i)
			free = place < c.FreeCount
			if place >= c.FullOreCount {
				share = 0.5
			}
		} else {
			outposts++
			free = outposts <= r.FreeCount
		}
		if op.Tier == catalog.OutpostTierColony {
			op.Margin = planet.Margin(op, free)
			if msg := planet.StepColony(op, d.profile, d.body, dt); msg != "" {
				w.pushEvent(ps, "warn", msg)
			}
		}
		if !paid && !free {
			continue
		}
		// Radiation and storms cut output, unless something covers for them.
		cover := op.DefenseLevel
		if op.Tier == catalog.OutpostTierColony {
			cover = op.Works.Hazard
		}
		cover += spires[op.SystemID]
		exposed := max(0, w.stars[op.SystemID].HazardLevel-cover-escorts[op.SystemID])
		weather := math.Max(r.MinHazardOutput, 1-float64(exposed)*r.OutputLossPerHazard)
		if op.Tier == catalog.OutpostTierColony {
			w.stepTownLocked(ps, op, d.profile, dt, weather*bonus*share)
			w.liftGoodsLocked(ps, op, dt)
			continue
		}
		rate := (1 + float64(op.ExtractorLevel-1)*r.OutputPerExtractorLevel) * (1 + float64(op.RefineryLevel)*r.OutputPerRefineryLevel) *
			op.Richness * bonus * weather * op.Raided.Work() * float64(d.profile.Effects.Output) / 100 * dt / 3600
		stepOutpostExtraction(op, op.PrimaryResource, &op.ExtractAccumPrimary, digPerHour(op.PrimaryResource)*rate)
		stepOutpostExtraction(op, op.SecondaryResource, &op.ExtractAccumSecondary, digPerHour(op.SecondaryResource)*r.SecondaryShare*rate)
		if op.RefineryLevel > 0 && op.FuelStock < op.FuelCapacity {
			op.FuelStock = math.Min(op.FuelCapacity, op.FuelStock+float64(op.RefineryLevel)*r.FuelPerRefineryLevelPerSec*bonus*op.Raided.Work()*dt)
		}
	}
}

// digPerHour is what a new outpost digs of an ore in an hour.
func digPerHour(rid catalog.ResourceID) float64 {
	return catalog.At(catalog.Rules.Outpost.DigPerHour, catalog.Resources[rid].Tier)
}

func (w *World) stepPlayerPhysicsLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, dt float64) {
	p := &ps.Player
	p.HitDelay = math.Max(0, p.HitDelay-dt)

	// Hazard drain
	gap := inst.State.Star.HazardLevel - stats.HazardRating
	if gap > 0 {
		p.HazardDamageRate = float64(gap) * 15.0
		if w.damagePlayerLocked(ps, p.HazardDamageRate*dt, hazardSource(inst.State.Star)) {
			return
		}
	} else {
		p.HazardDamageRate = 0
		regen := stats.ShieldRegen
		if p.HitDelay > 0 {
			regen *= catalog.Rules.Combat.HitShieldRegenShare
		}
		p.Shield = math.Min(stats.MaxShield, p.Shield+regen*dt)
	}

	p.Brace, p.BraceWait = math.Max(0, p.Brace-dt), math.Max(0, p.BraceWait-dt)

	mag := math.Hypot(p.ManualThrust.X, p.ManualThrust.Y)
	if p.Order.Type != "SALVAGE" || p.Helm != nil || mag > 0.01 {
		p.SalvageSec = 0 // whoever flies off starts again
	}
	if p.Helm != nil {
		stepHelm(p, p.Helm.Angle, p.Helm.Speed*stats.MaxSpeed, dt, stats)
	} else if mag > 0.01 {
		nx, ny := p.ManualThrust.X/mag, p.ManualThrust.Y/mag
		p.VX += nx * stats.MaxSpeed * 2.8 * dt
		p.VY += ny * stats.MaxSpeed * 2.8 * dt
		top := ps.digSpeed(stats.MaxSpeed)
		if sp := math.Hypot(p.VX, p.VY); sp > top {
			p.VX, p.VY = (p.VX/sp)*top, (p.VY/sp)*top
		}
		desiredAngle := math.Atan2(ny, nx)
		p.Angle = normalizeAngle(p.Angle + normalizeAngle(desiredAngle-p.Angle)*math.Min(1, stats.TurnRate*1.6*dt))
		if p.Order.Type == "MINE" && p.Order.Way == catalog.DigBreak {
			w.stepDigLocked(ps, inst, stats, dt)
		}
	} else {
		w.execOrderLocked(ps, inst, stats, dt)
	}
	if p.DockedStationID != nil {
		p.Aim = nil
		standDown(p)
		return
	}
	if p.Aim != nil && !isHeavy(p) {
		p.Angle = p.Aim.Angle
	}
	w.stepWeaponLocked(ps, inst, stats, dt)
	w.pointDefenceLocked(inst, p, ps.ID, &ps.defenceWait, dt)
	w.stepAmbushLocked(ps, inst, dt)

	p.X += p.VX * dt
	p.Y += p.VY * dt
	dStar := math.Hypot(p.X, p.Y)
	minR := inst.State.Star.StarRadius + 24 + catalog.Hulls[p.HullID].HitLine/2
	if dStar < minR && dStar > 0.001 {
		p.X, p.Y = (p.X/dStar)*minR, (p.Y/dStar)*minR
	}
}

func (w *World) execOrderLocked(ps *PlayerSession, inst *SystemInstance, stats catalog.ComputedShipStats, dt float64) {
	p := &ps.Player
	switch p.Order.Type {
	case "IDLE":
		if isHeavy(p) {
			drift(p, dt)
			return
		}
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
		held := w.heldLocked(ps) // it waits there, and docks once it is free
		if captain := w.captainLocked(p.Order.TargetID); captain != nil {
			w.approachLocked(ps, captain, dt, stats)
			return
		}
		if isPort(p.Order.TargetID) {
			w.landLocked(ps, held, dt, stats)
			return
		}
		for _, s := range inst.State.Stations {
			if s.ID == p.Order.TargetID {
				if math.Hypot(s.X-p.X, s.Y-p.Y) <= s.DockRadius && !held {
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
		for i := range w.sharedStructures {
			st := &w.sharedStructures[i]
			if st.ID == p.Order.TargetID && st.SystemID == inst.State.Star.ID {
				if !w.mayUseLocked(st, ps.ID) {
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "warn", "Its owner has not opened this station to you.")
					return
				}
				if math.Hypot(st.X-p.X, st.Y-p.Y) <= catalog.Rules.Structure.DockRadius && !held {
					id := st.ID
					p.DockedStationID = &id
					p.X, p.Y, p.VX, p.VY = st.X, st.Y, 0, 0
					w.useStationLocked(st)
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "success", "Docked at "+st.Name+".")
				} else {
					steerTowards(p, st.X, st.Y, catalog.Rules.Structure.DockRadius*0.6, dt, stats)
				}
				return
			}
		}
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	case "MINE":
		if p.Order.Way != "" {
			w.stepDigLocked(ps, inst, stats, dt)
			return
		}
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
				risk := dt
				if res.Hidden {
					risk *= catalog.Rules.DeepVeins.AmbushMult
				}
				w.raiseAmbushRiskLocked(ps, inst.State.Star, risk)
				if ps.minedLast != ast.ID { // or common ore would speed up digging a very rare one next to it
					ps.minedLast, p.MiningRemainder = ast.ID, 0
				}
				p.MiningRemainder += stats.MiningYieldPerSec * miningSpeed(ast.ResourceID) * dt
				whole := int(math.Floor(p.MiningRemainder))
				if whole >= 1 {
					p.MiningRemainder -= float64(whole)
					if w.mineAsteroidLocked(ps, inst, i, min(whole, w.cargoFitLocked(ps, ast.ResourceID))) {
						p.Order = catalog.ShipOrder{Type: "IDLE"}
					}
				}
			}
			return
		}
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	case "ATTACK":
		for i := range inst.State.Drones {
			if inst.State.Drones[i].ID != p.Order.TargetID {
				continue
			}
			// The pilot does the flying. The ship only slows down and fires back.
			if isHeavy(p) {
				drift(p, dt)
				return
			}
			p.VX *= math.Pow(0.12, dt)
			p.VY *= math.Pow(0.12, dt)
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
				w.raiseAmbushRiskLocked(ps, inst.State.Star, dt)
				der.SalvageProgress = math.Min(1, der.SalvageProgress+dt*0.16)
				if der.SalvageProgress >= 1 {
					w.transferLootLocked(ps, stats, der.Loot)
					der.Salvaged, der.Returned = true, false
					der.Loot = make(map[catalog.ResourceID]int)
					p.Order = catalog.ShipOrder{Type: "IDLE"}
					w.pushEvent(ps, "success", "Salvaged "+der.Name+"!")
					w.saveSalvageLocked(ps)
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
			w.searchWreckLocked(ps, inst, stats, i, dt)
			return
		}
		p.Order = catalog.ShipOrder{Type: "IDLE"}
	}
}

// saveSalvageLocked saves a hold and the system it was filled from together, so that no crash doubles the goods.
func (w *World) saveSalvageLocked(ps *PlayerSession) {
	w.saveSystemDeltaLocked(context.Background(), ps.CurrentSystemID)
	w.savePlayerLocked(context.Background(), ps)
}

// recordMinedLocked adds what a pilot mined to the ledger. One entry a minute is enough: with one for
// each time the laser fires, mining would be most of the database.
func (w *World) recordMinedLocked(ps *PlayerSession) {
	for _, id := range slices.Sorted(maps.Keys(ps.mined)) {
		w.recordLedger(context.Background(), "mine", moveEntries("world:belt", "player:"+ps.ID, string(id), int64(ps.mined[id])))
	}
	clear(ps.mined)
	ps.minedDue = w.simTime + 60
}

// mineAsteroidLocked moves up to units of ore into the hold, and reports whether that
// used the asteroid up.
func (w *World) mineAsteroidLocked(ps *PlayerSession, inst *SystemInstance, i, units int) bool {
	ast := &inst.State.Asteroids[i]
	units = min(units, ast.Amount)
	if units <= 0 {
		return false
	}
	ast.Amount -= units
	inst.beltFull, inst.beltUnsaved = false, true
	if ps.minedIn != inst.State.Star.ID {
		w.saveMinedBeltLocked(context.Background(), ps)
		ps.minedIn = inst.State.Star.ID
	}
	ps.Player.Cargo[ast.ResourceID] += units
	if ps.mined == nil {
		ps.mined = make(map[catalog.ResourceID]int)
	}
	ps.mined[ast.ResourceID] += units
	if catalog.Resources[ast.ResourceID].Hidden {
		w.deepMinedLocked(ps, ast.ID, units)
	}
	if isCometIce(ast.ID) {
		w.cometMinedLocked(ps, inst.State.Star.ID, ast.ResourceID, units)
	}
	per, before := catalog.Rules.Research.OrePerData, ps.StatsTracker.OreMined
	ps.StatsTracker.OreMined += units
	w.addDataLocked(ps, catalog.ResourceDataIndustrial, (before+units)/per-before/per, "world:belt")
	if ast.Amount > 0 {
		return false
	}
	inst.State.Asteroids = append(inst.State.Asteroids[:i], inst.State.Asteroids[i+1:]...)
	return true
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
	if st := w.portLocked(targetID); st != nil {
		targetID = st.PlanetID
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
	if isHeavy(p) {
		return steerHeavy(p, tx, ty, stopR, dt, stats)
	}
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

func steerOrbit(p *catalog.PlayerState, tx, ty, orbitR, dt float64, stats catalog.ComputedShipStats) {
	if isHeavy(p) { // it lies beside things instead
		steerHeavy(p, tx, ty, math.Max(orbitR, 100), dt, stats)
		return
	}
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
