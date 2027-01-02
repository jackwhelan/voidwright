package catalog

import "encoding/json"

type ResourceID string

const (
	ResourceFerrite   ResourceID = "ferrite"
	ResourceSilicate  ResourceID = "silicate"
	ResourceDeuterium ResourceID = "deuterium"
	ResourceHelion3   ResourceID = "helion3"
	ResourceAetherite ResourceID = "aetherite"
	ResourceRelic     ResourceID = "relic"
	ResourceData      ResourceID = "data" // survey data
	ResourceFood      ResourceID = "food"
	ResourceMedicine  ResourceID = "medicine"
	ResourceLuxuries  ResourceID = "luxuries"

	ResourceDataIndustrial ResourceID = "data_industrial"
	ResourceDataCombat     ResourceID = "data_combat"
	ResourceDataPrecursor  ResourceID = "data_precursor"

	ResourceKeelSection ResourceID = "keel_section"
	ResourceMainReactor ResourceID = "main_reactor"
	ResourceCircuitry   ResourceID = "circuitry"

	ResourceHiveCore  ResourceID = "hive_core"
	ResourceBiosample ResourceID = "biosample"
	ResourceCarbon    ResourceID = "carbon"
	ResourceTitanite  ResourceID = "titanite"

	ResourceVoidglass  ResourceID = "voidglass"
	ResourceChronite   ResourceID = "chronite"
	ResourceNeutronium ResourceID = "neutronium"
)

type ModuleSlot string

const (
	SlotDrive ModuleSlot = "drive"
	SlotTank  ModuleSlot = "tank"
	// Bay parts without a starter module
	SlotHold      ModuleSlot = "hold"
	SlotArmour    ModuleSlot = "armour"
	SlotBooster   ModuleSlot = "booster"
	SlotThrusters ModuleSlot = "thrusters"
	SlotWard      ModuleSlot = "ward"
	SlotScanner   ModuleSlot = "scanner"
	SlotShield    ModuleSlot = "shield"
	SlotMining    ModuleSlot = "mining"
	SlotWeapon    ModuleSlot = "weapon"
)

type HullID string

const (
	HullVesper    HullID = "vesper"
	HullKestrel   HullID = "kestrel"
	HullAegis     HullID = "aegis"
	HullMeridian  HullID = "meridian"
	HullFreighter HullID = "freighter"
	HullRampart   HullID = "rampart"
	HullCaravan   HullID = "caravan"
	HullMonolith  HullID = "monolith"
	HullHaven     HullID = "haven"
	HullLeviathan HullID = "leviathan"
	HullHalberd   HullID = "halberd"
	HullAuger     HullID = "auger"
)

type SecurityZone string

const (
	SecurityCore     SecurityZone = "CORE"
	SecurityFrontier SecurityZone = "FRONTIER"
	SecurityDeepVoid SecurityZone = "DEEP_VOID"
)

type HazardType string

const (
	HazardNone      HazardType = "NONE"
	HazardRadiation HazardType = "RADIATION"
	HazardGravShear HazardType = "GRAV_SHEAR"
	HazardIonStorm  HazardType = "ION_STORM"
)

type InsuranceTierID string

const (
	InsuranceNone          InsuranceTierID = "none"
	InsuranceNearGulf      InsuranceTierID = "near_gulf"
	InsuranceDeepFrontier  InsuranceTierID = "deep_frontier"
	InsuranceUnchartedVoid InsuranceTierID = "uncharted_void"
	InsuranceOuterArms     InsuranceTierID = "outer_arms"
	InsuranceFarReaches    InsuranceTierID = "far_reaches"
)

type OutpostTier string

const (
	OutpostTierOutpost OutpostTier = "outpost"
	OutpostTierColony  OutpostTier = "colony"
)

type OutpostUpgradeTrack string

const (
	UpgradeExtractor OutpostUpgradeTrack = "extractor"
	UpgradeRefinery  OutpostUpgradeTrack = "refinery"
	UpgradeDefense   OutpostUpgradeTrack = "defense"
)

type GridTileType string

const (
	TileCore     GridTileType = "core"
	TileReactor  GridTileType = "reactor"
	TileRelay    GridTileType = "relay"
	TileVault    GridTileType = "vault"
	TileMarket   GridTileType = "market"
	TileShield   GridTileType = "shield"
	TileTurret   GridTileType = "turret"
	TileShipyard GridTileType = "shipyard"
	TileDryDock  GridTileType = "dry_dock"
	TileSlip     GridTileType = "great_slip"
	TileLab      GridTileType = "lab"
	TileRefinery GridTileType = "refinery"
	TileAssembly GridTileType = "assembly"
)

type ResearchID string

const (
	ResearchOutpostAutomation  ResearchID = "outpost_automation"
	ResearchJumpRelayTech      ResearchID = "jump_relay_tech"
	ResearchFleetAI            ResearchID = "fleet_ai"
	ResearchColonyHabitats     ResearchID = "colony_habitats"
	ResearchExtremeHabitats    ResearchID = "extreme_habitats"
	ResearchDeepRefining       ResearchID = "deep_refining"
	ResearchPrecursorOverdrive ResearchID = "precursor_overdrive"
	ResearchPatrolEscorts      ResearchID = "patrol_escorts"
	ResearchAutomatedFreight   ResearchID = "automated_freight"
	ResearchFieldRepairs       ResearchID = "field_repairs"
	ResearchSurveyProbes       ResearchID = "survey_probes"
	ResearchAnomalyMapping     ResearchID = "anomaly_mapping"
	ResearchVoidglassWards     ResearchID = "voidglass_wards"
	ResearchNeutroniumWards    ResearchID = "neutronium_wards"
)

type AutomatedShipRole string

const (
	RoleMiner  AutomatedShipRole = "miner"
	RoleHauler AutomatedShipRole = "hauler"
	RoleEscort AutomatedShipRole = "escort"
)

type AccessMode string

const (
	AccessPublic  AccessMode = "PUBLIC"
	AccessFriends AccessMode = "FRIENDS"
	AccessPrivate AccessMode = "PRIVATE"
)

// Ring is a band of the galaxy around Cradle Prime.
type Ring string

const (
	RingCore       Ring = "CORE"
	RingFrontier   Ring = "FRONTIER"
	RingDeepVoid   Ring = "DEEP_VOID"
	RingOuterArms  Ring = "OUTER_ARMS"
	RingFarReaches Ring = "FAR_REACHES"
)

type ResourceDef struct {
	ID            ResourceID `json:"id"`
	Group         string     `json:"group"`             // ore, refined, component, gear or other
	Unpacks       string     `json:"unpacks,omitempty"` // the module or hull in the crate
	Name          string     `json:"name"`
	ShortName     string     `json:"shortName"`
	VolumePerUnit float64    `json:"volumePerUnit"`
	BasePrice     int64      `json:"basePrice"`
	Color         string     `json:"color"`
	Tier          int        `json:"tier"`
	Description   string     `json:"description"`
	Buyable       bool       `json:"buyable"`
	Keep          bool       `json:"keep,omitempty"` // left out when selling everything
	Grown         bool       `json:"grown"`          // on farms, so there is no recipe
	// MineableIn lists the zones where AI miners can work this resource.
	MineableIn []SecurityZone `json:"mineableIn"`
	// GroundIn lists the zones where any planet can hold some of it.
	GroundIn []SecurityZone `json:"groundIn,omitempty"`
	// Spread is the share of systems with it in their belts, for each ring.
	Spread map[Ring]float64 `json:"spread,omitempty"`
	// Vein and FarVein are the least and most units in an asteroid, near home and past the Frontier.
	Vein    [2]int `json:"vein,omitempty"`
	FarVein [2]int `json:"farVein,omitempty"`
	// RefillHours is how long an empty vein takes to grow back. 0 is a few minutes.
	RefillHours float64 `json:"refillHours,omitempty"`
	// Hidden ores are not on the map that the seed makes. The server places them with its secret,
	// in internal/sim/deep_veins.go, and only a pilot in their system can mine them.
	Hidden bool `json:"hidden,omitempty"`
}

type HullDef struct {
	ID                 HullID   `json:"id"`
	Name               string   `json:"name"`
	Role               string   `json:"role"`
	Length             float64  `json:"length"`                 // from bow to stern, as drawn
	HitLine            float64  `json:"hitLine,omitempty"`      // how far from the centre the line reaches, fore and aft, that hits are measured to
	HitRadius          float64  `json:"hitRadius"`              // a shot this close to that line hits
	Heavy              bool     `json:"heavy,omitempty"`        // takes heavy parts, holds its course and turns its guns by themselves
	Yard               *YardDef `json:"yard,omitempty"`         // how a yard beside a station builds it, if no workshop does
	GunAt              float64  `json:"gunAt,omitempty"`        // how far ahead of the centre those guns stand
	PointDefence       float64  `json:"pointDefence,omitempty"` // damage a second to whatever comes close
	SpoolSec           float64  `json:"spoolSec,omitempty"`     // to charge a jump, if not the usual time
	Crew               int      `json:"crew,omitempty"`
	WagePerHour        float64  `json:"wagePerHour,omitempty"` // for the crew, in flight
	Hangar             int      `json:"hangar,omitempty"`      // ordinary ships it carries
	Docks              int      `json:"docks,omitempty"`       // friends who can dock with it
	Makes              []string `json:"makes,omitempty"`       // station tiles whose recipes it can make
	Home               bool     `json:"home,omitempty"`        // small ships aboard can change parts, and pilots who lose one near it wake aboard
	Pilots             float64  `json:"pilots"`                // Hive attacks count the ship as this many pilots
	Wing               int      `json:"wing"`                  // AI escorts that can fly with it, at most
	Cost               int64    `json:"cost"`
	BuiltOnly          bool     `json:"builtOnly,omitempty"` // no shop sells it
	MaxHull            float64  `json:"maxHull"`
	BaseSpeed          float64  `json:"baseSpeed"`
	TurnRate           float64  `json:"turnRate"`
	CargoCapacity      float64  `json:"cargoCapacity"`
	Mounts             int      `json:"mounts"` // slots for a weapon or mining lasers
	Bays               int      `json:"bays"`   // slots for fuel tanks
	MiningSpeedMult    float64  `json:"miningSpeedMult"`
	WeaponDamageMult   float64  `json:"weaponDamageMult"`
	ShieldMult         float64  `json:"shieldMult"` // of the shield generator, not of boosters
	ShieldRegenMult    float64  `json:"shieldRegenMult"`
	BuiltInFuel        float64  `json:"builtInFuel,omitempty"` // tanks add to it
	JumpRangeMult      float64  `json:"jumpRangeMult"`
	ScanRangeMult      float64  `json:"scanRangeMult"`
	FuelEfficiencyMult float64  `json:"fuelEfficiencyMult"`
	InnateHazardRating int      `json:"innateHazardRating"`
	Description        string   `json:"description"`
}

// YardDef is what a ship too big for a workshop takes to build, in stages.
type YardDef struct {
	At       GridTileType       `json:"at"`   // the station tile that builds it
	Most     int                `json:"most"` // how many ships from such a tile a pilot can have
	Requires ResearchID         `json:"requires"`
	Seconds  float64            `json:"seconds"` // once the goods are there
	Goods    map[ResourceID]int `json:"goods"`
}

type ModuleDef struct {
	ID                 string     `json:"id"`
	Slot               ModuleSlot `json:"slot"`
	Tier               int        `json:"tier"`
	Name               string     `json:"name"`
	Cost               int64      `json:"cost"`
	BuiltOnly          bool       `json:"builtOnly,omitempty"` // no shop sells it
	Heavy              bool       `json:"heavy,omitempty"`     // only for heavy ships
	Description        string     `json:"description"`
	JumpRangeLY        float64    `json:"jumpRangeLY,omitempty"`
	FuelCapacity       float64    `json:"fuelCapacity,omitempty"`
	ScanRangeLY        float64    `json:"scanRangeLY,omitempty"`
	ShieldMax          float64    `json:"shieldMax,omitempty"`
	ShieldRegen        float64    `json:"shieldRegen,omitempty"`
	HazardRating       int        `json:"hazardRating,omitempty"`
	CargoBonus         float64    `json:"cargoBonus,omitempty"` // m³
	HullBonus          float64    `json:"hullBonus,omitempty"`
	SpeedBonus         float64    `json:"speedBonus,omitempty"` // share of speed and turning
	SpeedCost          float64    `json:"speedCost,omitempty"`  // shares the ship pays
	TurnCost           float64    `json:"turnCost,omitempty"`
	FuelCost           float64    `json:"fuelCost,omitempty"`
	MiningYieldPerSec  float64    `json:"miningYieldPerSec,omitempty"`
	MiningRange        float64    `json:"miningRange,omitempty"`
	WeaponType         WeaponType `json:"weaponType,omitempty"`
	WeaponDps          float64    `json:"weaponDps,omitempty"`
	WeaponRange        float64    `json:"weaponRange,omitempty"`
	WeaponFireInterval float64    `json:"weaponFireInterval,omitempty"`
	Magazine           float64    `json:"magazine,omitempty"`
	From               string     `json:"from,omitempty"`  // module it is made from, which is used up
	Cores              int        `json:"cores,omitempty"` // Hive cores it takes
}

// WeaponType decides how a weapon behaves. Its tier decides how strong it is.
type WeaponType string

const (
	WeaponAutocannon WeaponType = "autocannon"
	WeaponRailgun    WeaponType = "railgun"
	WeaponLance      WeaponType = "lance"
	WeaponMissiles   WeaponType = "missiles"
)

// WeaponTypes lists them all.
var WeaponTypes = [...]WeaponType{WeaponAutocannon, WeaponRailgun, WeaponLance, WeaponMissiles}

type InsurancePolicyDef struct {
	ID                InsuranceTierID `json:"id"`
	Name              string          `json:"name"`
	MaxDistanceLY     float64         `json:"maxDistanceLY,omitempty"`
	UnlimitedDistance bool            `json:"unlimitedDistance,omitempty"`
	PremiumRate       float64         `json:"premiumRate"`
	Description       string          `json:"description"`
}

func (p InsurancePolicyDef) CoversDistance(distanceLY float64) bool {
	return p.UnlimitedDistance || distanceLY <= p.MaxDistanceLY
}

type GridTileDef struct {
	Type             GridTileType       `json:"type"`
	Name             string             `json:"name"`
	Short            string             `json:"short"`
	Color            string             `json:"color"`
	CostCredits      int64              `json:"costCredits"`
	CostOre          map[ResourceID]int `json:"costOre"`
	PowerDelta       int                `json:"powerDelta"`
	StorageBonus     float64            `json:"storageBonus,omitempty"`
	ShieldBonus      float64            `json:"shieldBonus,omitempty"`
	TurretDPS        float64            `json:"turretDps,omitempty"`
	RequiresResearch ResearchID         `json:"requiresResearch,omitempty"`
	MaxPerStructure  int                `json:"maxPerStructure,omitempty"`
	Description      string             `json:"description"`
}

type ResearchDef struct {
	ID          ResearchID `json:"id"`
	Name        string     `json:"name"`
	CostCredits int64      `json:"costCredits"`
	CostRelics  int        `json:"costRelics"`
	Branch      string     `json:"branch"`
	Tier        int        `json:"tier"`
	// Requires lists every project that must be finished or queued first.
	Requires []ResearchID       `json:"requires"`
	Seconds  float64            `json:"seconds"`
	Data     map[ResourceID]int `json:"data"`
	// Effects are read by Effect and Bonus.
	Effects     map[string]float64 `json:"effects,omitempty"`
	Summary     string             `json:"summary"`
	EffectLabel string             `json:"effectLabel"`
}

// RecipeDef is how one thing is made.
type RecipeDef struct {
	Makes    ResourceID         `json:"makes"`
	At       GridTileType       `json:"at"` // the station tile that can make it. Cradle makes everything.
	Seconds  float64            `json:"seconds"`
	Needs    map[ResourceID]int `json:"needs"`
	Requires ResearchID         `json:"requires"`
}

// ProductionJob is a batch being made, already paid for. Only the first at each place makes progress.
type ProductionJob struct {
	ID       int                `json:"id"`
	Makes    ResourceID         `json:"makes"`
	Count    int                `json:"count"`
	Place    string             `json:"place"` // the station
	SystemID string             `json:"systemId"`
	Seconds  float64            `json:"seconds"`
	SecLeft  float64            `json:"secLeft"`
	Used     map[ResourceID]int `json:"used"` // given back if it is cancelled
}

// ResearchJob is a project in the queue, already paid for. Only the first one makes progress.
type ResearchJob struct {
	ID      ResearchID `json:"id"`
	SecLeft float64    `json:"secLeft"`
}

// TuningDef is one way to set up a ship. Each slot takes one at a time.
type TuningDef struct {
	ID       string             `json:"id"`
	Slot     string             `json:"slot"`
	Requires ResearchID         `json:"requires"`
	Name     string             `json:"name"`
	Text     string             `json:"text"`
	Effects  map[string]float64 `json:"effects"`
}

type FleetShipDef struct {
	Role          AutomatedShipRole `json:"role"`
	Name          string            `json:"name"`
	CostCredits   int64             `json:"costCredits"`
	CargoCapacity float64           `json:"cargoCapacity"`
	Speed         float64           `json:"speed"`
	WeaponDPS     float64           `json:"weaponDps"`
	WeaponRange   float64           `json:"weaponRange"`
	Description   string            `json:"description"`
}

// Wire structs matching src/sim-core/types.ts camelCase JSON tags

type StarSystemDef struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	ClusterID      string       `json:"clusterId"`
	ClusterName    string       `json:"clusterName"`
	X              float64      `json:"x"`
	Y              float64      `json:"y"`
	DistanceLY     float64      `json:"distanceLY"`
	StarColor      string       `json:"starColor"`
	StarRadius     float64      `json:"starRadius"`
	Security       SecurityZone `json:"security"`
	HazardType     HazardType   `json:"hazardType"`
	HazardLevel    int          `json:"hazardLevel"`
	HasCoreStation bool         `json:"hasCoreStation"`
	Neighbors      []string     `json:"neighbors"`
	Seed           uint32       `json:"seed"`
	Region         string       `json:"region,omitempty"` // empty near Cradle
	Trait          RegionTrait  `json:"trait,omitempty"`
	ExtraOres      []ResourceID `json:"extraOres,omitempty"` // held whatever its own rolls say
	Iced           bool         `json:"-"`                   // a comet broke open here
}

// RegionTrait is the character of a part of the outer galaxy.
type RegionTrait string

const (
	TraitRich   RegionTrait = "rich"   // larger veins
	TraitHive   RegionTrait = "hive"   // held by drones
	TraitRuins  RegionTrait = "ruins"  // full of relics
	TraitStormy RegionTrait = "stormy" // one hazard level more
	TraitCalm   RegionTrait = "calm"   // one hazard level less
	TraitQuiet  RegionTrait = "quiet"  // nothing special
)

type ClusterSummary struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	CX          int          `json:"cx"`
	CY          int          `json:"cy"`
	CenterX     float64      `json:"centerX"`
	CenterY     float64      `json:"centerY"`
	DistanceLY  float64      `json:"distanceLY"`
	Security    SecurityZone `json:"security"`
	HazardLevel int          `json:"hazardLevel"`
	StarIDs     []string     `json:"starIds"`
	Region      string       `json:"region,omitempty"`
	Trait       RegionTrait  `json:"trait,omitempty"`
}

type PlanetBody struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	OrbitRadius       float64    `json:"orbitRadius"`
	OrbitAngle        float64    `json:"orbitAngle"`
	OrbitSpeed        float64    `json:"orbitSpeed"`
	Radius            float64    `json:"radius"`
	Color             string     `json:"color"`
	Ringed            bool       `json:"ringed"`
	Classification    string     `json:"classification"`
	PrimaryResource   ResourceID `json:"primaryResource"`
	SecondaryResource ResourceID `json:"secondaryResource"`
	Richness          float64    `json:"richness"`
}

type StationEntity struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	DockRadius float64 `json:"dockRadius"`
	Role       string  `json:"role"`
}

type AsteroidNode struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	ResourceID ResourceID `json:"resourceId"`
	X          float64    `json:"x"`
	Y          float64    `json:"y"`
	Radius     float64    `json:"radius"`
	Amount     int        `json:"amount"`
	MaxAmount  int        `json:"maxAmount"`
}

type DroneEntity struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	Variant         string             `json:"variant"`
	X               float64            `json:"x"`
	Y               float64            `json:"y"`
	VX              float64            `json:"vx"`
	VY              float64            `json:"vy"`
	Angle           float64            `json:"angle"`
	AnchorX         float64            `json:"anchorX"`
	AnchorY         float64            `json:"anchorY"`
	PatrolRadius    float64            `json:"patrolRadius"`
	AggroRange      float64            `json:"aggroRange"`
	Hull            float64            `json:"hull"`
	MaxHull         float64            `json:"maxHull"`
	Shield          float64            `json:"shield"`
	MaxShield       float64            `json:"maxShield"`
	DPS             float64            `json:"dps"`
	WeaponRange     float64            `json:"weaponRange"`
	FireCooldown    float64            `json:"fireCooldown"`
	Speed           float64            `json:"speed"`
	Loot            map[ResourceID]int `json:"loot"`
	Returned        bool               `json:"returned,omitempty"` // came back after being destroyed
	Beam            *DroneBeam         `json:"beam,omitempty"`
	BeamCooldown    float64            `json:"-"`
	Slot            int                `json:"slot"` // place in its group
	MineCooldown    float64            `json:"-"`
	DefenceCooldown float64            `json:"-"` // until it can shoot down another missile
	HitDelay        float64            `json:"-"` // shields do not recharge until it runs out
	AlertLeft       float64            `json:"-"` // hunts AlertedBy from further away until it runs out
	AlertedBy       string             `json:"-"`
	Hunting         bool               `json:"-"`                 // has a player to hunt
	HitBy           map[string]float64 `json:"-"`                 // damage done by each pilot
	Visitor         bool               `json:"-"`                 // came for an encounter, and leaves instead of returning
	LeaveIn         float64            `json:"-"`                 // for visitors with nobody to hunt
	CallID          string             `json:"-"`                 // belongs to this distress call or nest, and stays until it ends
	Covered         bool               `json:"covered,omitempty"` // nothing harms it, as other parts of its stronghold still stand
	Hunter          *HunterMark        `json:"hunter,omitempty"`  // it is a named hunter, or the double of one
	Sealed          bool               `json:"sealed,omitempty"`  // only the guns of a capital ship harm it, until its shield breaks
	Launched        bool               `json:"-"`                 // by a Hive carrier, or shot by an NPC colony alone; there is nothing to salvage
}

// DroneBeam is a heavy attack along a fixed line. It strikes when SecLeft reaches zero and
// lingers briefly below zero so clients can show it.
type DroneBeam struct {
	Angle   float64 `json:"angle"`
	SecLeft float64 `json:"secLeft"`
}

type DerelictEntity struct {
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	X               float64            `json:"x"`
	Y               float64            `json:"y"`
	Radius          float64            `json:"radius"`
	Salvaged        bool               `json:"salvaged"`
	SalvageProgress float64            `json:"salvageProgress"`
	Loot            map[ResourceID]int `json:"loot"`
	Returned        bool               `json:"returned,omitempty"` // refilled with a relic since it was looted
}

type WreckEntity struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Origin    string             `json:"origin"`
	X         float64            `json:"x"`
	Y         float64            `json:"y"`
	Cargo     map[ResourceID]int `json:"cargo"`
	CreatedAt float64            `json:"createdAt"`
	// Only for whoever stays beside it. Nobody has searched it to the end yet.
	Search bool       `json:"search,omitempty"`
	More   int        `json:"more,omitempty"` // Combat Data
	Part   ResourceID `json:"part,omitempty"` // settled when the drone died, and never sent to players
}

type ProjectileEntity struct {
	ID         string     `json:"id"`
	Kind       WeaponType `json:"kind,omitempty"` // the weapon type of a player shot, or a mine
	FromPlayer bool       `json:"fromPlayer"`
	OwnerID    string     `json:"-"` // player credited with kills
	X          float64    `json:"x"`
	Y          float64    `json:"y"`
	VX         float64    `json:"vx"`
	VY         float64    `json:"vy"`
	Life       float64    `json:"life"`
	Color      string     `json:"color"`
	Damage     float64    `json:"damage"`
	Barrels    int        `json:"barrels,omitempty"` // how many weapons fired it, if more than one
	ShieldMult float64    `json:"-"`                 // player shots only
	HullMult   float64    `json:"-"`
	Heavy      bool       `json:"-"` // from the guns of a heavy ship
}

type BeamEffect struct {
	Kind    string  `json:"kind"`
	X1      float64 `json:"x1"`
	Y1      float64 `json:"y1"`
	X2      float64 `json:"x2"`
	Y2      float64 `json:"y2"`
	Color   string  `json:"color"`
	Barrels int     `json:"barrels,omitempty"` // how many lances burn together, if more than one
}

type SystemDelta struct {
	Charted             bool           `json:"charted"`
	FirstChartedAt      *float64       `json:"firstChartedAt"`
	AsteroidAmounts     map[string]int `json:"asteroidAmounts"`
	AsteroidsAt         int64          `json:"asteroidsAt,omitempty"` // Unix ms at which the amounts were right
	DestroyedDroneIDs   []string       `json:"destroyedDroneIds"`
	SalvagedDerelictIDs []string       `json:"salvagedDerelictIds"`
	ReturnedDerelictIDs []string       `json:"returnedDerelictIds,omitempty"`
	OpenedVaultIDs      []string       `json:"openedVaultIds,omitempty"`
	ReturnedDroneIDs    []string       `json:"returnedDroneIds,omitempty"` // came back once, so they carry no relic
	Wrecks              []WreckEntity  `json:"wrecks"`
}

// OreReserve is the deep deposit of one resource in one system, worked by AI miners.
type OreReserve struct {
	Left float64 `json:"left"`
	Max  float64 `json:"max"`
}

// DeepReading is what a pilot knows of one very rare vein: a circle it is somewhere in, then its
// system, and what it is once they have been there.
type DeepReading struct {
	ID       string     `json:"id"`
	X        float64    `json:"x"`
	Y        float64    `json:"y"`
	RadiusLY float64    `json:"radiusLY"`             // 0 once the system is known
	SystemID string     `json:"systemId,omitempty"`   // sent only once it is known
	Ore      ResourceID `json:"resourceId,omitempty"` // empty until they have been there
	Left     int        `json:"left"`                 // units there when they last looked
	SeenAtMs int64      `json:"seenAtMs"`
}

type ActiveSystemState struct {
	Star        StarSystemDef      `json:"star"`
	Planets     []PlanetBody       `json:"planets"`
	Stations    []StationEntity    `json:"stations"`
	Asteroids   []AsteroidNode     `json:"asteroids"`
	Drones      []DroneEntity      `json:"drones"`
	Derelicts   []DerelictEntity   `json:"derelicts"`
	Wrecks      []WreckEntity      `json:"wrecks"`
	Projectiles []ProjectileEntity `json:"projectiles"`
	Beams       []BeamEffect       `json:"beams"`
	Vessels     []Vessel           `json:"vessels"`
}

type ShipOrder struct {
	Type     string   `json:"type"`
	TargetID string   `json:"targetId,omitempty"`
	X        *float64 `json:"x,omitempty"`
	Y        *float64 `json:"y,omitempty"`
	Radius   *float64 `json:"radius,omitempty"`
	// How the pilot mines by hand: DigCrack or DigBreak. Empty leaves it all to the ship.
	Way    string `json:"way,omitempty"`
	Manual bool   `json:"manual,omitempty"` // with DigBreak, the pilot aims the laser as well
}

// The ways of mining by hand.
const (
	DigCrack = "crack"
	DigBreak = "break"
)

// DigState is what a pilot who mines by hand sees of their asteroid. It is made anew ten times a second.
type DigState struct {
	T        float64 `json:"t"` // seconds since it began
	TargetID string  `json:"targetId"`
	Way      string  `json:"way"`
	// Aim and crack:
	Veins  []DigVein `json:"veins,omitempty"`
	Turn   float64   `json:"turn,omitempty"` // the angle of the asteroid, and how fast it turns
	Spin   float64   `json:"spin,omitempty"`
	Heat   float64   `json:"heat,omitempty"`   // 0 to 1
	Cut    float64   `json:"cut,omitempty"`    // seconds until an overheated laser works again
	OnVein bool      `json:"onVein,omitempty"` // the laser is on a bright spot
	Ring   float64   `json:"ring,omitempty"`   // size of the ring that closes on the core, in radii of the asteroid
	Core   bool      `json:"core,omitempty"`   // the core lies open
	Cracks int       `json:"cracks,omitempty"` // cores opened with a good tap, and all of them
	Cores  int       `json:"cores,omitempty"`
	// Break and chase:
	Near  bool      `json:"near,omitempty"` // the pilot has the helm
	Rocks []DigRock `json:"rocks,omitempty"`
	Bits  []DigBit  `json:"bits,omitempty"`
	Got   int       `json:"got,omitempty"` // pieces picked up, and cores among them
	GotC  int       `json:"gotCores,omitempty"`
}

// DigVein is a line on an asteroid with a bright spot that runs along it, there and back.
type DigVein struct {
	Points [][2]float64 `json:"points"` // distance from the middle in radii, and angle
	At     float64      `json:"at"`     // where the spot began: 0 to 1 is once along it
	Speed  float64      `json:"speed"`
}

// DigRock is an asteroid, number 0, or a piece that broke off.
type DigRock struct {
	ID     int       `json:"id"`
	X      float64   `json:"x"`
	Y      float64   `json:"y"`
	VX     float64   `json:"vx"`
	VY     float64   `json:"vy"`
	Radius float64   `json:"radius"`
	Turn   float64   `json:"turn"`
	Spin   float64   `json:"spin"`
	Weak   []DigWeak `json:"weak"`
	// How much ore it holds.
	Ore float64 `json:"-"`
}

// DigWeak is a spot that breaks when it is burnt through.
type DigWeak struct {
	Angle float64 `json:"angle"`
	Left  float64 `json:"left"` // 1 to 0
}

// DigBit is a drifting piece of ore.
type DigBit struct {
	ID   int     `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	VX   float64 `json:"vx"`
	VY   float64 `json:"vy"`
	Core bool    `json:"core,omitempty"`
	Left float64 `json:"left"` // seconds until it is lost
	Ore  float64 `json:"-"`
}

type ManualThrust struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// AimState is present while a pilot flies in combat mode.
type AimState struct {
	Angle  float64 `json:"angle"`
	Firing bool    `json:"firing"`
	// The drone that the guns of a heavy ship follow, instead of the angle.
	TargetID string `json:"targetId,omitempty"`
}

// Helm is the course of a heavy ship: where the bow should point, and the share of full speed.
type Helm struct {
	Angle float64 `json:"angle"`
	Speed float64 `json:"speed"`
}

// What a pilot can choose to cover relay jumps with when the tank runs short.
const (
	FuelDeuterium = "deuterium" // from the hold
	FuelCredits   = "credits"
)

// RelayStop is a relay a ship travels on to without stopping at the ones before it.
type RelayStop struct {
	SystemID string `json:"systemId"`
	// TollCredits is the most the jump there may charge; it is only paid as that jump starts.
	TollCredits int64 `json:"tollCredits,omitempty"`
}

type JumpSpoolState struct {
	TargetSystemID  string  `json:"targetSystemId"`
	Remaining       float64 `json:"remaining"`
	Duration        float64 `json:"duration"`
	FuelCost        int     `json:"fuelCost"`
	TransitDuration float64 `json:"transitDuration"`
	IsRelayJump     bool    `json:"isRelayJump,omitempty"`
	// TollCredits is the most this jump may charge; it is only paid on departure.
	TollCredits int64 `json:"tollCredits,omitempty"`
	// HullCost is what a fling by a black hole takes from the hull on departure.
	HullCost float64 `json:"hullCost,omitempty"`
	// Stops are the relays to travel on to after the first jump.
	Stops []RelayStop `json:"stops,omitempty"`
	// FuelFrom is what covers relay jumps when the tank runs short: FuelDeuterium, FuelCredits or nothing.
	FuelFrom string `json:"fuelFrom,omitempty"`
}

type JumpTransitState struct {
	FromSystemID      string  `json:"fromSystemId"`
	FromSystemName    string  `json:"fromSystemName"`
	FromX             float64 `json:"fromX"`
	FromY             float64 `json:"fromY"`
	TargetSystemID    string  `json:"targetSystemId"`
	TargetSystemName  string  `json:"targetSystemName"`
	TargetClusterName string  `json:"targetClusterName"`
	TargetX           float64 `json:"targetX"`
	TargetY           float64 `json:"targetY"`
	DistanceLY        float64 `json:"distanceLY"`
	Elapsed           float64 `json:"elapsed"`
	Duration          float64 `json:"duration"`
	IsGulfCrossing    bool    `json:"isGulfCrossing"`
	IsRelayJump       bool    `json:"isRelayJump,omitempty"`
	// Stops are the relays still to travel on to after this jump.
	Stops []RelayStop `json:"stops,omitempty"`
	// FuelFrom is what covers relay jumps when the tank runs short: FuelDeuterium, FuelCredits or nothing.
	FuelFrom string `json:"fuelFrom,omitempty"`
}

// Gun is all weapons of one type on a ship, which fire together.
type Gun struct {
	Type         WeaponType `json:"type"`
	Count        int        `json:"count"`
	DPS          float64    `json:"dps"`
	Range        float64    `json:"range"`
	FireInterval float64    `json:"fireInterval"`
	Magazine     float64    `json:"magazine"` // missiles only
}

type ComputedShipStats struct {
	MaxHull            float64    `json:"maxHull"`
	MaxShield          float64    `json:"maxShield"`
	ShieldRegen        float64    `json:"shieldRegen"`
	MaxSpeed           float64    `json:"maxSpeed"`
	TurnRate           float64    `json:"turnRate"`
	CargoCapacity      float64    `json:"cargoCapacity"`
	MaxFuel            float64    `json:"maxFuel"`
	JumpRangeLY        float64    `json:"jumpRangeLY"`
	ScanRangeLY        float64    `json:"scanRangeLY"`
	HazardRating       int        `json:"hazardRating"`
	MiningYieldPerSec  float64    `json:"miningYieldPerSec"`
	MiningRange        float64    `json:"miningRange"`
	Guns               []Gun      `json:"guns"`
	WeaponType         WeaponType `json:"weaponType"`  // of the best gun, and so are its rate, shield and hull damage
	WeaponDPS          float64    `json:"weaponDps"`   // of all guns
	WeaponRange        float64    `json:"weaponRange"` // the longest
	WeaponFireInterval float64    `json:"weaponFireInterval"`
	Magazine           float64    `json:"magazine"` // of the missile racks, if any
	FuelPerLY          float64    `json:"fuelPerLY"`
	ShieldDamage       float64    `json:"shieldDamage"` // multiplies weapon damage to shields
	HullDamage         float64    `json:"hullDamage"`
	TotalAssetValue    int64      `json:"totalAssetValue"`
}

type PlayerState struct {
	Settlers         int                `json:"settlers"` // that fled from a star about to burst, aboard
	X                float64            `json:"x"`
	Y                float64            `json:"y"`
	VX               float64            `json:"vx"`
	VY               float64            `json:"vy"`
	Angle            float64            `json:"angle"`
	ShipID           int                `json:"shipId"` // the ship being flown
	Ships            []Ship             `json:"ships"`
	Parts            map[string]int     `json:"parts"` // spare modules; starter modules are free and not counted
	NextShipID       int                `json:"nextShipId"`
	Tuning           map[string]string  `json:"tuning"` // slot -> tuning ID, of the ship being flown
	Hull             float64            `json:"hull"`   // of the ship being flown
	Shield           float64            `json:"shield"`
	Fuel             float64            `json:"fuel"`
	Credits          int64              `json:"credits"`
	Cargo            map[ResourceID]int `json:"cargo"`
	Order            ShipOrder          `json:"order"`
	ManualThrust     ManualThrust       `json:"manualThrust"`
	DockedStationID  *string            `json:"dockedStationId"`
	SelectedTargetID *string            `json:"selectedTargetId"`
	WeaponCooldown   float64            `json:"weaponCooldown"` // of the gun that fires quickest and has shots left
	Aim              *AimState          `json:"aim"`
	Helm             *Helm              `json:"helm"`      // the course a heavy ship holds
	GunAngle         float64            `json:"gunAngle"`  // where the guns of a heavy ship point
	Brace            float64            `json:"brace"`     // seconds left of bracing
	BraceWait        float64            `json:"braceWait"` // seconds until it can brace again
	WageDue          float64            `json:"-"`         // credits, paid in small rounds
	Unpaid           bool               `json:"unpaid"`    // the crew of a heavy ship is waiting for its wages
	// Who may dock with a ship that takes guests: everyone, or those invited, by player ID.
	OpenDocks        bool              `json:"openDocks"`
	FriendsDock      bool              `json:"friendsDock"`
	Invited          []string          `json:"invited"`
	Sites            []Site            `json:"sites"`      // ships being built
	Spin             float64           `json:"-"`          // radians a second a heavy ship turns now
	WeaponHeat       float64           `json:"weaponHeat"` // 0 to 1
	Overheated       bool              `json:"overheated"`
	CoolDelay        float64           `json:"coolDelay"`
	LanceFocus       float64           `json:"lanceFocus"` // 0 to 1
	Missiles         float64           `json:"missiles"`   // left in the rack, in part while one is rebuilt
	HitDelay         float64           `json:"hitDelay"`   // shields recharge slowly until it runs out
	MiningRemainder  float64           `json:"miningRemainder"`
	Dig              *DigState         `json:"dig"`           // while the pilot mines by hand
	InsuranceTier    InsuranceTierID   `json:"insuranceTier"` // of the ship being flown
	InsuredFor       int64             `json:"insuredFor"`    // ship value when it was insured; 0 for a policy from before payouts in credits
	ClaimWaitSec     float64           `json:"claimWaitSec"`  // until insurance pays again for a ship like the one being flown
	JumpSpool        *JumpSpoolState   `json:"jumpSpool"`
	JumpTransit      *JumpTransitState `json:"jumpTransit"`
	Boat             *Boat             `json:"boat"` // in flight with a crew
	EmergenceFlash   float64           `json:"emergenceFlash"`
	HazardDamageRate float64           `json:"hazardDamageRate"`
	AmbushSystemID   string            `json:"ambushSystemId"` // where the risk was built up
	AmbushRisk       float64           `json:"ambushRisk"`     // 0 to 1
	Notice           float64           `json:"notice"`         // 0 to 1: how much the Hive knows of a capital ship
	NoticeIn         float64           `json:"noticeIn"`       // seconds until its carrier arrives, 0 if none is coming
	AmbushIn         float64           `json:"ambushIn"`       // seconds until drones arrive, 0 if none are coming
	SalvageSec       float64           `json:"salvageSec"`     // spent beside the wreck that is being searched

	Builds []Build `json:"builds"` // layouts the pilot saved

	ClaimWaits map[HullID]float64 `json:"claimWaits"` // seconds until insurance pays again, by chassis; nil in saves with one policy for all ships

	// Worked out from the ships and spares, for clients from before ships had slots, and to load
	// saves from then. Equipped names the starter module where nothing is fitted.
	HullID       HullID                `json:"hullId"`
	OwnedHulls   []HullID              `json:"ownedHulls"`
	Equipped     map[ModuleSlot]string `json:"equipped"`
	OwnedModules []string              `json:"ownedModules"`
}

// Ship is one ship of a pilot. An empty place works like the starter module of its kind, as long as
// the ship has no other of that kind.
type Ship struct {
	ID      int                   `json:"id"`
	Chassis HullID                `json:"chassis"`
	Core    map[ModuleSlot]string `json:"core"`   // drive, shield and scanner
	Mounts  []string              `json:"mounts"` // weapons and mining lasers
	Bays    []string              `json:"bays"`   // fuel tanks, cargo holds, armour, shield boosters and thrusters
	// Only while parked. The pilot has those of the ship being flown.
	Tuning map[string]string `json:"tuning,omitempty"`
	Damage float64           `json:"damage,omitempty"` // share of the hull that is missing
	// Its policy, empty if it has none.
	InsuranceTier InsuranceTierID `json:"insuranceTier,omitempty"`
	InsuredFor    int64           `json:"insuredFor,omitempty"`
	// Where a heavy ship waits while its pilot flies another. Ordinary ships have no place, and can be boarded at any shipyard.
	Place   *ShipPlace `json:"place,omitempty"`
	Carries Hangar     `json:"carries,omitempty"`
	Away    bool       `json:"away,omitempty"` // down on a planet with a crew, or on its way. Its place in the hangar is kept.
	Crew    int        `json:"crew,omitempty"` // of a heavy ship, once hired
	// A heavy ship that was beaten stays where it was, and nobody can fly it until it is repaired.
	Crippled bool          `json:"crippled,omitempty"`
	Helpers  []RelayHelper `json:"helpers,omitempty"` // who brought parts when it was built
}

// Boat is a small ship from a hangar while it flies a crew between a big ship and a planet.
type Boat struct {
	HullID HullID  `json:"hullId"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Angle  float64 `json:"angle"`
}

// Hangar lists the ships inside another by their IDs, the one that came in last at the end. Saves from when
// there was room for one have a number.
type Hangar []int

func (h *Hangar) UnmarshalJSON(raw []byte) error {
	var one int
	if json.Unmarshal(raw, &one) == nil {
		*h = nil
		if one != 0 {
			*h = Hangar{one}
		}
		return nil
	}
	return json.Unmarshal(raw, (*[]int)(h))
}

// Site is a ship being built. It stays by itself, even if the station is taken down.
type Site struct {
	ID        int                `json:"id"`
	Chassis   HullID             `json:"chassis"`
	SystemID  string             `json:"systemId"`
	StationID string             `json:"stationId"`
	X         float64            `json:"x"`
	Y         float64            `json:"y"`
	Given     map[ResourceID]int `json:"given"`
	Stage     int                `json:"stage"`   // being built, or waiting for parts, from 0
	SecLeft   float64            `json:"secLeft"` // of that stage
	Open      bool               `json:"open"`    // anyone may bring parts
	Helpers   []RelayHelper      `json:"helpers,omitempty"`
}

// ShipPlace is where a heavy ship was left, with what is aboard.
type ShipPlace struct {
	SystemID  string             `json:"systemId"`
	StationID string             `json:"stationId,omitempty"` // where it is moored
	X         float64            `json:"x"`
	Y         float64            `json:"y"`
	Angle     float64            `json:"angle"`
	Fuel      float64            `json:"fuel"`
	Cargo     map[ResourceID]int `json:"cargo"`
	Fight     *ShipFight         `json:"fight,omitempty"`
}

// ShipFight is what goes on with a heavy ship that its pilot left in the middle of a fight, until drones lose sight of it.
type ShipFight struct {
	Left        float64 `json:"left"` // seconds, if no drone sees it
	Shield      float64 `json:"shield"`
	MaxHull     float64 `json:"maxHull"`
	DefenceWait float64 `json:"-"` // until its small guns can shoot another mine
}

// Vessel is a heavy ship without its pilot, as everyone in the system sees it.
type Vessel struct {
	ID        string   `json:"id"`
	OwnerID   string   `json:"ownerId"`
	Callsign  string   `json:"callsign"`
	ShipID    int      `json:"shipId"`
	HullID    HullID   `json:"hullId"`
	X         float64  `json:"x"`
	Y         float64  `json:"y"`
	Angle     float64  `json:"angle"`
	StationID string   `json:"stationId,omitempty"`
	Mounts    []string `json:"mounts"`
	Bays      []string `json:"bays"`
	Crippled  bool     `json:"crippled,omitempty"`
	Hull      float64  `json:"hull,omitempty"` // share of its hull that is left, while it is under attack
	// Only of a ship being built.
	SiteID  int                `json:"siteId,omitempty"`
	Stage   int                `json:"stage,omitempty"`
	Open    bool               `json:"open,omitempty"`
	Missing map[ResourceID]int `json:"missing,omitempty"`
}

// Build is a layout for a chassis under a name, unique for that chassis. It holds no parts, only which ones go where.
type Build struct {
	Name    string                `json:"name"`
	Chassis HullID                `json:"chassis"`
	Core    map[ModuleSlot]string `json:"core"`
	Mounts  []string              `json:"mounts"`
	Bays    []string              `json:"bays"`
}

// DistressCall is a convoy under attack.
type DistressCall struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	SystemID   string  `json:"systemId"`
	Hazard     int     `json:"hazard"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	SecLeft    float64 `json:"secLeft"` // to answer; it stands still while a pilot is there
	Hull       float64 `json:"hull"`
	MaxHull    float64 `json:"maxHull"`
	Wave       int     `json:"wave"` // 0 until a pilot arrives
	Waves      int     `json:"waves"`
	NextWaveIn float64 `json:"nextWaveIn"`
	Credits    int64   `json:"credits"`
	DamageDone float64 `json:"damageDone"` // by this player; enough of it earns the reward
	DamageNeed float64 `json:"damageNeed"`
}

// Raid is an attack of drones on a pilot's holding, as one player sees it.
type Raid struct {
	ID         string  `json:"id"`
	HoldingID  string  `json:"holdingId"`
	Name       string  `json:"name"`    // of the holding
	PlaceID    string  `json:"placeId"` // the planet or station it is at
	SystemID   string  `json:"systemId"`
	Owner      string  `json:"owner"`
	Mine       bool    `json:"mine"`
	Hazard     int     `json:"hazard"`
	Need       int     `json:"need"`   // the points that would drive off what is left of it
	Points     int     `json:"points"` // that defend the holding
	Free       bool    `json:"free"`   // a pilot's first raid takes nothing
	Arrived    bool    `json:"arrived"`
	SecLeft    float64 `json:"secLeft"` // until it arrives, and then until it is over
	Wave       int     `json:"wave"`
	Waves      int     `json:"waves"`
	OreAtRisk  int     `json:"oreAtRisk"`         // units it would take as things stand
	Slower     int     `json:"slower"`            // percent, as things stand
	Turrets    int     `json:"turrets,omitempty"` // with shields, that the place has
	Down       int     `json:"down,omitempty"`    // of them, shot down until the fight is over
	Credits    int64   `json:"credits"`           // for each pilot who helps to destroy it
	DamageDone float64 `json:"damageDone"`
	DamageNeed float64 `json:"damageNeed"`
}

// RaidReport is how a raid ended, until its owner has read it.
type RaidReport struct {
	Name       string             `json:"name"`
	SystemID   string             `json:"systemId"`
	SystemName string             `json:"systemName"`
	HoldingID  string             `json:"holdingId"`
	Away       bool               `json:"away,omitempty"` // while its owner was
	Points     int                `json:"points"`
	Need       int                `json:"need"`
	Free       bool               `json:"free,omitempty"`
	Beaten     bool               `json:"beaten,omitempty"` // pilots destroyed every wave
	Paid       int64              `json:"paid,omitempty"`   // credits, for defences that needed no help
	Slower     int                `json:"slower,omitempty"` // percent. 0 if it was driven off
	Lost       map[ResourceID]int `json:"lost,omitempty"`
}

// HoldingDefence is how well a holding outside the Core stands up to raids, and what repairs it.
type HoldingDefence struct {
	Points      int   `json:"points"`
	Need        int   `json:"need"`
	Full        int   `json:"full"`               // points once its system's defences are looked after
	Kept        bool  `json:"kept,omitempty"`     // a governor sees to the defences of this place
	SafeDays    int   `json:"safeDays,omitempty"` // whole days until they no longer suffice, if nobody does
	Credits     int64 `json:"credits,omitempty"`  // to repair it at once, with parts that have to be bought
	Parts       int   `json:"parts,omitempty"`
	BoughtParts int   `json:"boughtParts,omitempty"` // that its owner does not have
}

// DefenceUpkeep is what brings all defences that have waned, or soon will, back to full strength.
type DefenceUpkeep struct {
	Places      int   `json:"places"`
	Credits     int64 `json:"credits"` // for parts that have to be bought
	Parts       int   `json:"parts"`
	BoughtParts int   `json:"boughtParts"`
}

type RaidsView struct {
	Upkeep     *DefenceUpkeep            `json:"upkeep,omitempty"`
	Raids      []Raid                    `json:"raids"`   // on the player's holdings, and those they are called to
	NextMin    int                       `json:"nextMin"` // minutes of play until the next warning, about. 0 if none will come
	AwayMin    int                       `json:"awayMin"` // the same if the player stays away
	Holdings   map[string]HoldingDefence `json:"holdings"`
	Reports    []RaidReport              `json:"reports"`    // newest first
	PeaceHours int                       `json:"peaceHours"` // without raids, from helping to beat a stronghold. 0 if there is no such time
}

// NestState is what a Hive nest is doing.
type NestState string

const (
	NestAsleep    NestState = "asleep"
	NestWaking    NestState = "waking" // pilots gather
	NestWaves     NestState = "waves"
	NestBoss      NestState = "boss"
	NestReturning NestState = "returning" // beaten, and not back yet; players never see it
)

// HiveNest is a nest as one player sees it.
type HiveNest struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	SystemID   string    `json:"systemId"`
	Level      int       `json:"level"`
	X          float64   `json:"x"`
	Y          float64   `json:"y"`
	State      NestState `json:"state"`
	SecLeft    float64   `json:"secLeft"` // until it wakes, or until a sleeping one can be woken
	Wave       int       `json:"wave"`
	Waves      int       `json:"waves"`
	NextWaveIn float64   `json:"nextWaveIn"`
	Stage      int       `json:"stage"` // of the carrier, from 1
	Stages     int       `json:"stages"`
	Hull       float64   `json:"hull"` // of the carrier
	MaxHull    float64   `json:"maxHull"`
	Helpers    int       `json:"helpers"` // pilots who have earned a share
	DamageDone float64   `json:"damageDone"`
	DamageNeed float64   `json:"damageNeed"`
}

// StrongholdState is what a Hive stronghold is doing.
type StrongholdState string

const (
	StrongholdQuiet     StrongholdState = "quiet"
	StrongholdWaking    StrongholdState = "waking" // pilots gather
	StrongholdFight     StrongholdState = "fight"
	StrongholdReturning StrongholdState = "returning" // beaten, and not back yet; players never see it
)

// Stronghold is a Hive stronghold as one player sees it. Until they have found it there is only a circle on the map.
type Stronghold struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Level      int             `json:"level"` // from 1, the nearest and weakest
	MapX       float64         `json:"mapX"`  // of its system, or of a circle it is somewhere in
	MapY       float64         `json:"mapY"`
	RadiusLY   float64         `json:"radiusLY"`           // 0 once found
	Clues      int             `json:"clues"`              // the player has, of those it takes
	SystemID   string          `json:"systemId,omitempty"` // this and the rest only once found
	X          float64         `json:"x"`
	Y          float64         `json:"y"`
	State      StrongholdState `json:"state"`
	SecLeft    float64         `json:"secLeft"`    // until the fight, or until a quiet one can be attacked
	Phase      int             `json:"phase"`      // 1 pylons, 2 hangars, 3 the heart
	Left       int             `json:"left"`       // parts left to destroy in this phase
	Hull       float64         `json:"hull"`       // of all parts together, a share from 0 to 1
	Helpers    int             `json:"helpers"`    // pilots who have earned a share
	DamageDone float64         `json:"damageDone"` // and repaired, for friends who fight and came aboard
	DamageNeed float64         `json:"damageNeed"`
	Alone      bool            `json:"alone"` // more drones come, as one pilot fights without company
	Share      float64         `json:"share"` // of the reward that would be the pilot's now, from 0 to 1
}

// BountyProgress is a job on the game's board as one player sees it.
type BountyProgress struct {
	Bounty
	Kills int `json:"kills"`
}

type BountyBoard struct {
	EndsAtMs int64            `json:"endsAtMs"`
	Jobs     []BountyProgress `json:"jobs"`
}

// Governor runs a colony for its owner. Days run on while the owner is away.
type Governor struct {
	Type   string   `json:"type"`
	Name   string   `json:"name"`
	Served float64  `json:"served"`           // days
	Since  float64  `json:"since"`            // days since the last council
	Trust  int      `json:"trust,omitempty"`  // percent on top of the usual margin
	Missed bool     `json:"missed,omitempty"` // a council was late, and none has been on time since
	Agenda []string `json:"agenda,omitempty"` // questions of the council that can be held now. Replaced as a whole, never changed.
	Recent []string `json:"recent,omitempty"` // the last questions asked. The same goes for these.
	// Home is the colony where a governor lives who runs this one too, by ID. It is empty there. The
	// others have a copy of the governor, with the same clock but without the questions.
	Home string `json:"home,omitempty"`
}

// BuildPlan is what a governor builds without being asked, and for how much. What comes after Saved only
// tells the owner how it is going.
type BuildPlan struct {
	ID     string             `json:"id"`
	Budget int64              `json:"budget"` // credits a day
	Saved  float64            `json:"saved"`  // of that, not spent yet
	State  PlanState          `json:"state,omitempty"`
	Kind   string             `json:"kind,omitempty"` // of the next building
	Level  int                `json:"level,omitempty"`
	Cost   int64              `json:"cost,omitempty"`  // of it, with its freight and what has to be bought
	Lacks  map[ResourceID]int `json:"lacks,omitempty"` // replaced as a whole, never changed
}

// PlanState is what keeps a governor from building on.
type PlanState string

const (
	PlanSaving  PlanState = "saving"  // the budget is not enough yet
	PlanGoods   PlanState = "goods"   // some are missing, and can't be sent
	PlanCredits PlanState = "credits" // the owner has too few
	PlanWaiting PlanState = "waiting" // for people, before there is more to do
	PlanDone    PlanState = "done"    // for this stage
	PlanNoRoom  PlanState = "room"    // something is missing, but there is no place for it
	PlanWorn    PlanState = "worn"    // the colony is too run-down
)

// ColonyEvent is a decision a colony is waiting for.
type ColonyEvent struct {
	ID      string  `json:"id"`
	SecLeft float64 `json:"secLeft"`
}

// HoldingCosts are what a player's colonies and outposts cost an hour.
type HoldingCosts struct {
	Administration float64      `json:"administration"`
	NextColony     float64      `json:"nextColony"` // what one more colony would add, near Cradle
	Outposts       float64      `json:"outposts"`
	Unpaid         bool         `json:"unpaid"`           // those beyond the free ones have stopped
	NoRoom         string       `json:"noRoom,omitempty"` // why no colony can be founded in the current system
	Lost           []LostColony `json:"lost,omitempty"`   // what neglect took from this player lately
	Fund           int64        `json:"fund,omitempty"`   // credits put aside for maintenance parts
}

// StandIn is how a colony was run before its owner went away, and will be again.
type StandIn struct {
	Governor *Governor    `json:"governor,omitempty"`
	Event    *ColonyEvent `json:"event,omitempty"`
	NextSec  float64      `json:"nextSec,omitempty"`
	OwnHand  bool         `json:"ownHand,omitempty"`
}

// LostColony is one that a player lost, as they see it.
type LostColony struct {
	ID         string `json:"id"`
	PlanetID   string `json:"planetId"`
	PlanetName string `json:"planetName"`
	SystemID   string `json:"systemId"`
	SystemName string `json:"systemName"`
	Name       string `json:"name,omitempty"`  // that it gave itself, if it did not fall into ruin
	DaysLeft   int    `json:"daysLeft"`        // to settle its ruins again before others, or to win it back
	Trust      int    `json:"trust,omitempty"` // of 100
	// Points for each unit of what its people use, and how many are left to earn that way today.
	Wants     map[ResourceID]float64 `json:"wants,omitempty"`
	WantsLeft float64                `json:"wantsLeft,omitempty"`
	Job       *TrustJob              `json:"job,omitempty"`
	Blocked   bool                   `json:"blocked,omitempty"` // by another colony of theirs on the planet
}

// TrustJob is what a colony that revolted asks of its former owner today: goods, or drones destroyed if there are none.
type TrustJob struct {
	ResourceID ResourceID `json:"resourceId,omitempty"`
	Need       int        `json:"need"`
	Done       int        `json:"done"`
	HoursLeft  int        `json:"hoursLeft"` // until it asks for something else
}

// DeliveryPlan is how a colony gets its supplies by itself.
type DeliveryPlan struct {
	Own  bool  `json:"own"`  // from the owner's warehouses in other systems
	Buy  bool  `json:"buy"`  // what they don't have is bought
	Keep int64 `json:"keep"` // buying never leaves the owner with less than this
}

type OutpostState struct {
	ID                    string                 `json:"id"`
	PlanetID              string                 `json:"planetId"`
	PlanetName            string                 `json:"planetName"`
	SystemID              string                 `json:"systemId"`
	SystemName            string                 `json:"systemName"`
	Tier                  OutpostTier            `json:"tier"`
	PrimaryResource       ResourceID             `json:"primaryResource"`
	SecondaryResource     ResourceID             `json:"secondaryResource"`
	Richness              float64                `json:"richness"`
	ExtractorLevel        int                    `json:"extractorLevel"`
	RefineryLevel         int                    `json:"refineryLevel"`
	Stage                 int                    `json:"stage"`               // of a colony: camp, settlement, town
	Buildings             []Building             `json:"buildings,omitempty"` // of a colony, beside its Hub
	Roads                 []int                  `json:"roads,omitempty"`
	Works                 ColonyWorks            `json:"works"`
	Project               *Project               `json:"project,omitempty"` // the grand project of a city
	Monument              *Monument              `json:"monument,omitempty"`
	Port                  *Port                  `json:"port,omitempty"` // replaced as a whole, never changed
	WorkSec               float64                `json:"-"`              // since a Space Elevator last took goods up, or an Orbital Berth finished a part
	DataAccum             float64                `json:"dataAccum,omitempty"`
	MineAccum             map[ResourceID]float64 `json:"mineAccum,omitempty"`
	FoodAccum             float64                `json:"foodAccum,omitempty"`
	Supplied              map[ResourceID]float64 `json:"supplied,omitempty"` // what is left of the unit in use. A need that is not here is not met.
	Short                 map[ResourceID]float64 `json:"short,omitempty"`    // hours without a need, up to when people leave. They count back once it is met
	ToldLow               map[ResourceID]bool    `json:"-"`                  // the owner knows that it is about to run out
	Delivery              *DeliveryPlan          `json:"delivery,omitempty"` // replaced as a whole, never changed. Nil is the usual plan.
	DeliveryWaitSec       float64                `json:"-"`                  // until it looks for supplies again
	DefenseLevel          int                    `json:"defenseLevel"`
	Population            float64                `json:"population"`
	FuelStock             float64                `json:"fuelStock"`
	FuelCapacity          float64                `json:"fuelCapacity"`
	Storage               map[ResourceID]int     `json:"storage"`
	StorageCapacity       float64                `json:"storageCapacity"`
	ExtractAccumPrimary   float64                `json:"extractAccumPrimary"`
	ExtractAccumSecondary float64                `json:"extractAccumSecondary"`
	TaxPoolCredits        float64                `json:"taxPoolCredits"`
	BuildPercent          int                    `json:"buildPercent"`      // what building costs here
	Hex                   *int                   `json:"hex,omitempty"`     // where a colony was founded
	SiteGrowth            int                    `json:"siteGrowth"`        // percent, from the ground around it
	Founded               int                    `json:"founded,omitempty"` // when it became a colony, among those of its owner
	Morale                float64                `json:"morale"`            // 0..100
	Settled               int                    `json:"settled,omitempty"` // how many from their owner\'s crew live there
	BoostPercent          int                    `json:"boostPercent"`      // a temporary change in output
	BoostSec              float64                `json:"boostSec"`
	EventCount            int                    `json:"eventCount"`
	NextEventSec          float64                `json:"nextEventSec"`
	Event                 *ColonyEvent           `json:"event,omitempty"` // waiting for the owner's decision
	Governor              *Governor              `json:"governor,omitempty"`
	StandIn               *StandIn               `json:"standIn,omitempty"`  // while a Caretaker is only there for an owner who is away
	Neglect               float64                `json:"neglect,omitempty"`  // 100 less the condition, which starts at 100
	Stocked               bool                   `json:"stocked,omitempty"`  // it got the parts that every colony starts with
	PartLeft              float64                `json:"partLeft,omitempty"` // of the maintenance part in use
	NoParts               bool                   `json:"noParts,omitempty"`
	NoLeader              bool                   `json:"noLeader,omitempty"`
	ToldParts             bool                   `json:"-"`                 // the owner knows that parts are about to run out
	PartsWaitSec          float64                `json:"-"`                 // until it looks for parts again
	PlanWaitSec           float64                `json:"-"`                 // until its governor thinks about building again
	OwnHand               bool                   `json:"ownHand,omitempty"` // the owner answered the last event
	Margin                int                    `json:"margin,omitempty"`  // percent that whoever runs it adds to ore, food, data and wages
	Raided                RaidDamage             `json:"raided,omitzero"`
	Ward                  string                 `json:"ward,omitempty"` // a ship's ward in its Storm Shield
	Speciality            string                 `json:"speciality,omitempty"`
	NextSpeciality        string                 `json:"nextSpeciality,omitempty"` // while it changes
	SpecialitySec         float64                `json:"specialitySec,omitempty"`  // until then
	Plan                  *BuildPlan             `json:"plan,omitempty"`
	Region                RegionTrait            `json:"region,omitempty"`  // the character of the region it is in
	Systems               bool                   `json:"systems,omitempty"` // its owner has Caretaker Systems
	Variety               float64                `json:"variety,omitempty"` // morale, from other specialities under the same governor
}

type ModularStructure struct {
	ID              string                  `json:"id"`
	Name            string                  `json:"name"`
	SystemID        string                  `json:"systemId"`
	X               float64                 `json:"x"`
	Y               float64                 `json:"y"`
	Grid            map[string]GridTileType `json:"grid"`
	Shield          float64                 `json:"shield"`
	MaxShield       float64                 `json:"maxShield"`
	TurretCooldown  float64                 `json:"turretCooldown"`
	HasJumpRelay    bool                    `json:"hasJumpRelay"`
	HasMarket       bool                    `json:"hasMarket"`
	HasShipyard     bool                    `json:"hasShipyard"`
	StorageCapacity float64                 `json:"storageCapacity"`
	TurretDPS       float64                 `json:"turretDps"`
	Storage         map[ResourceID]int      `json:"storage"`
	// MarketTaxPercent is what the owner takes from sales between players here.
	MarketTaxPercent float64 `json:"marketTaxPercent,omitempty"`
	// RelayRangeLY is how far the relay links. It is 0 for one built before links had a limit.
	RelayRangeLY float64 `json:"relayRangeLY,omitempty"`
	// LastUsedMs is the day someone last used an NPC's station.
	LastUsedMs int64      `json:"lastUsedMs,omitempty"`
	Raided     RaidDamage `json:"raided,omitzero"`
	// PlanetID is where a spaceport is. It moves with the planet, so its X and Y are only right for a moment.
	PlanetID string `json:"planetId,omitempty"`
	Level    int    `json:"level,omitempty"` // of a spaceport
}

// RaidDamage is what is left of a raid at a holding.
type RaidDamage struct {
	Slower    int     `json:"slower"`    // percent
	RepairSec float64 `json:"repairSec"` // of work until it is gone
}

// Work is the share of its usual output that a holding makes.
func (d RaidDamage) Work() float64 { return 1 - float64(d.Slower)/100 }

// HasTile is true if any tile of the station is of this kind.
func (s *ModularStructure) HasTile(kind GridTileType) bool {
	for _, tile := range s.Grid {
		if tile == kind {
			return true
		}
	}
	return false
}

// HasLab is true if any tile of the station is a research lab.
func (s *ModularStructure) HasLab() bool {
	for _, tile := range s.Grid {
		if tile == TileLab {
			return true
		}
	}
	return false
}

type SharedModularStructure struct {
	ModularStructure
	OwnerID       string     `json:"ownerId"`
	OwnerCallsign string     `json:"ownerCallsign"`
	AccessMode    AccessMode `json:"accessMode"`
	TollCredits   int64      `json:"tollCredits"`
}

type AutomatedShip struct {
	ID                    string             `json:"id"`
	Name                  string             `json:"name"`
	Role                  AutomatedShipRole  `json:"role"`
	HomeSystemID          string             `json:"homeSystemId"`
	TargetSystemID        string             `json:"targetSystemId"`
	ResourceID            ResourceID         `json:"resourceId"`
	State                 string             `json:"state"`
	CycleProgress         float64            `json:"cycleProgress"`
	CycleDuration         float64            `json:"cycleDuration"`
	CargoCapacity         float64            `json:"cargoCapacity"`
	Cargo                 map[ResourceID]int `json:"cargo"`
	TotalCreditsGenerated int64              `json:"totalCreditsGenerated"`
	TotalUnitsMoved       int                `json:"totalUnitsMoved"`
	X                     float64            `json:"x"`
	Y                     float64            `json:"y"`
	Angle                 float64            `json:"angle"`
	Damage                float64            `json:"damage,omitempty"` // share of its hull lost, for escorts that fly with their pilot
	HitDelay              float64            `json:"-"`                // seconds until it repairs itself
}

type RelayLink struct {
	FromSystemID string  `json:"fromSystemId"`
	ToSystemID   string  `json:"toSystemId"`
	DistanceLY   float64 `json:"distanceLY"`
}

type MarketQuote struct {
	SellPrice  int64   `json:"sellPrice"`
	BuyPrice   int64   `json:"buyPrice"`
	Multiplier float64 `json:"multiplier"`
}

type MiningEstimate struct {
	TargetID           string  `json:"targetId"`
	InRange            bool    `json:"inRange"`
	UnitsToFillCargo   int     `json:"unitsToFillCargo"`
	SecondsToFull      float64 `json:"secondsToFull"`
	SecondsToDeplete   float64 `json:"secondsToDeplete"`
	DepletesBeforeFull bool    `json:"depletesBeforeFull"`
}

type ScanPulseEffect struct {
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Age        float64 `json:"age"`
	Duration   float64 `json:"duration"`
	MaxRangeLY float64 `json:"maxRangeLY"`
}

type TelemetryEvent struct {
	ID       int     `json:"id"`
	Time     float64 `json:"time"`
	Severity string  `json:"severity"`
	Message  string  `json:"message"`
}

type MilestoneItem struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Done  bool   `json:"done"`
}

type StatsTracker struct {
	SystemsCharted     int   `json:"systemsCharted"`
	GulfsCrossed       int   `json:"gulfsCrossed"`
	DronesDestroyed    int   `json:"dronesDestroyed"`
	RelicsRecovered    int   `json:"relicsRecovered"`
	TotalCreditsEarned int64 `json:"totalCreditsEarned"`
	OreMined           int   `json:"oreMined"` // by hand
}

type RemotePeerState struct {
	PlayerID        string  `json:"playerId"`
	Callsign        string  `json:"callsign"`
	HullID          HullID  `json:"hullId"`
	X               float64 `json:"x"`
	Y               float64 `json:"y"`
	VX              float64 `json:"vx"`
	VY              float64 `json:"vy"`
	Angle           float64 `json:"angle"`
	Shield          float64 `json:"shield"`
	MaxShield       float64 `json:"maxShield"`
	Hull            float64 `json:"hull"`
	MaxHull         float64 `json:"maxHull"`
	DockedStationID *string `json:"dockedStationId"`
	FactionID       string  `json:"factionId,omitempty"`
	// What shows on the ship. The lists belong to the pilot, so copy them to keep them.
	Mounts   []string `json:"mounts"`
	Bays     []string `json:"bays"`
	GunAngle float64  `json:"gunAngle,omitempty"` // of a heavy ship
}

type SystemDiscovery struct {
	SystemID       string `json:"systemId"`
	FirstChartedBy string `json:"firstChartedBy"`
	FirstChartedAt int64  `json:"firstChartedAtMs"`
}

type MarketOrder struct {
	ID            string     `json:"id"`
	SystemID      string     `json:"systemId"`
	OwnerID       string     `json:"ownerId"`
	OwnerCallsign string     `json:"ownerCallsign"`
	Side          string     `json:"side"`
	ResourceID    ResourceID `json:"resourceId"`
	Price         int64      `json:"price"`
	Quantity      int        `json:"quantity"`
	Remaining     int        `json:"remaining"`
	CreatedAtMs   int64      `json:"createdAtMs"`
	// Uncollected is only set on orders saved before warehouses, which held goods themselves.
	Uncollected int `json:"-"`
}

// ExchangeOffer is an offer as it looks from one system.
type ExchangeOffer struct {
	ID         string  `json:"id"`
	SystemID   string  `json:"systemId"`
	SystemName string  `json:"systemName"`
	OwnerID    string  `json:"ownerId"`
	Owner      string  `json:"owner"`
	Price      int64   `json:"price"`
	Units      int     `json:"units"`
	Delivery   float64 `json:"delivery"` // credits for each unit, to or from this system
}

// OfferBook is the best offers for one good, after delivery. Buy is what others want to buy.
type OfferBook struct {
	Buy  []ExchangeOffer `json:"buy,omitempty"`
	Sell []ExchangeOffer `json:"sell,omitempty"`
}

// TradeDay totals the trades between players in one resource on one UTC day.
type TradeDay struct {
	DayMs int64 `json:"dayMs"`
	Units int64 `json:"units"`
	Value int64 `json:"value"`
}

type ContractItem struct {
	ID                string     `json:"id"`
	Kind              string     `json:"kind"`
	IssuerID          string     `json:"issuerId"`
	IssuerCallsign    string     `json:"issuerCallsign"`
	AssigneeID        *string    `json:"assigneeId"`
	AssigneeCallsign  *string    `json:"assigneeCallsign"`
	OriginSystemID    string     `json:"originSystemId"`
	TargetSystemID    string     `json:"targetSystemId"`
	ResourceID        ResourceID `json:"resourceId,omitempty"`
	Quantity          int        `json:"quantity,omitempty"`
	RewardCredits     int64      `json:"rewardCredits"`
	CollateralCredits int64      `json:"collateralCredits"`
	Status            string     `json:"status"`
	Title             string     `json:"title"`
	CreatedAtMs       int64      `json:"createdAtMs"`

	// Only of kind "move": goods to take from the origin to the target.
	Loaded         int         `json:"loaded,omitempty"`
	Delivered      int         `json:"delivered,omitempty"`
	DueAtMs        int64       `json:"dueAtMs,omitempty"`        // once accepted
	LeastDone      int         `json:"leastDone,omitempty"`      // what the hauler's record must show: jobs delivered,
	LeastKept      int         `json:"leastKept,omitempty"`      // and the percentage of all they took
	AssigneeRecord *HaulRecord `json:"assigneeRecord,omitempty"` // as it is now, not saved
}

// HaulRecord is how often a pilot kept their word when they moved goods for others.
type HaulRecord struct {
	Done   int `json:"done"`
	Missed int `json:"missed"`
}

// HaulJob is one that an NPC colony offers, or that a pilot took from it.
type HaulJob struct {
	ID            string     `json:"id"`
	FromSystemID  string     `json:"fromSystemId"`
	ToSystemID    string     `json:"toSystemId"`
	From          string     `json:"from"` // names of the colonies
	To            string     `json:"to"`
	ResourceID    ResourceID `json:"resourceId"`
	Quantity      int        `json:"quantity"`
	Loaded        int        `json:"loaded"`
	Delivered     int        `json:"delivered"`
	RewardCredits int64      `json:"rewardCredits"`
	DueAtMs       int64      `json:"dueAtMs,omitempty"`
	TakenDay      int64      `json:"takenDay,omitempty"`
	// Passengers only: who they are, and the spaceport they go to, once they are aboard. Quantity is how many.
	Group       string `json:"group,omitempty"`
	Settle      bool   `json:"settle,omitempty"`
	ToStationID string `json:"toStationId,omitempty"`
}

// HaulStop is where a pilot loads or unloads in the system they are in, and whether they are there.
type HaulStop struct {
	PlanetID  string `json:"planetId"`
	StationID string `json:"stationId,omitempty"` // the spaceport of the colony, if it has one
	Ready     bool   `json:"ready"`
}

// HaulView is what a pilot sees of hauling, apart from jobs of other players.
type HaulView struct {
	Offers      []HaulJob  `json:"offers"` // where they are docked
	Taken       []HaulJob  `json:"taken"`
	Record      HaulRecord `json:"record"`
	AtOnce      int        `json:"atOnce"`
	Stop        *HaulStop  `json:"stop,omitempty"` // in this system, for a job of a colony
	BarredUntil int64      `json:"barredUntilMs,omitempty"`
}

type BlueprintCopy struct {
	ID              string                  `json:"id"`
	Hash            string                  `json:"hash"`
	Name            string                  `json:"name"`
	CreatorCallsign string                  `json:"creatorCallsign"`
	Grid            map[string]GridTileType `json:"grid"`
	RunsRemaining   int                     `json:"runsRemaining"`
	MaxRuns         int                     `json:"maxRuns"`
}

// ChannelWing is for those who fly in a wing with the writer. Its messages are in Wing, never in the chat of a system.
const ChannelWing = "wing"

type ChatMessage struct {
	ID           string `json:"id"`
	Channel      string `json:"channel"`
	SystemID     string `json:"systemId"`
	FromPlayerID string `json:"fromPlayerId"`
	FromCallsign string `json:"fromCallsign"`
	Text         string `json:"text"`
	TS           int64  `json:"ts"`
}

// Friend is how a pilot sees a friend, or somebody who asks to be one.
type Friend struct {
	PlayerID string `json:"playerId"`
	Callsign string `json:"callsign"`
	Online   bool   `json:"online,omitempty"`
	SystemID string `json:"systemId,omitempty"` // of a friend who is online and does not hide
}

// BlockedPilot is someone whose chat a player does not want to see.
type BlockedPilot struct {
	PlayerID string `json:"playerId"`
	Callsign string `json:"callsign"`
}

type MultiplayerSnapshotExt struct {
	PlayerID          string                     `json:"playerId"`
	Callsign          string                     `json:"callsign"`
	OnlineCount       int                        `json:"onlineCount"`
	CombatSecondsLeft float64                    `json:"combatSecondsLeft"` // >0 while leaving would strand the ship
	ServerTickHz      int                        `json:"serverTickHz"`
	Peers             []RemotePeerState          `json:"peers"`
	SharedStructures  []SharedModularStructure   `json:"sharedStructures"`
	Discoveries       map[string]SystemDiscovery `json:"discoveries"`
	Contracts         []ContractItem             `json:"contracts"`
	BPCs              []BlueprintCopy            `json:"bpcs"`
	Chat              []ChatMessage              `json:"chat"`
	Blocked           []BlockedPilot             `json:"blocked"` // the client leaves out what they say
	Friends           []Friend                   `json:"friends"`
	FriendAsks        []Friend                   `json:"friendAsks"` // who waits for an answer
	HideWhere         bool                       `json:"hideWhere,omitempty"`
	Wing              *Wing                      `json:"wing,omitempty"`
	WingPast          []ChatMessage              `json:"wingPast,omitempty"` // from wings that the pilot is no longer in, to report
	WingAsks          []WingAsk                  `json:"wingAsks"`           // that wait for an answer
	Guest             bool                       `json:"guest"`              // who can write and name nothing
	MustAccept        bool                       `json:"mustAccept"`         // the rules of conduct, before they write or name anything
	MustRename        bool                       `json:"mustRename"`
	ChatClosed        bool                       `json:"chatClosed"`
	Notices           []Notice                   `json:"notices"`
	Push              bool                       `json:"push,omitempty"`        // the server can send messages to phones
	GiftsFromMs       int64                      `json:"giftsFromMs,omitempty"` // until when a new guest can give nothing away
}

// Wing is a few pilots who fly together for an evening, as its members see it.
type Wing struct {
	ID       string        `json:"id"`
	LeaderID string        `json:"leaderId"`
	Members  []WingMember  `json:"members"` // the longest in it first
	Course   string        `json:"course,omitempty"`
	Calls    []WingCall    `json:"calls"`
	Chat     []ChatMessage `json:"chat"`
}

type WingMember struct {
	PlayerID  string  `json:"playerId"`
	Callsign  string  `json:"callsign"`
	Online    bool    `json:"online"`
	SystemID  string  `json:"systemId"`
	HullID    HullID  `json:"hullId"`
	Hull      float64 `json:"hull"`             // from 0 to 1
	Shield    float64 `json:"shield"`           // the same
	JumpingTo string  `json:"jumpTo,omitempty"` // a system ID
	Docked    bool    `json:"docked,omitempty"`
	Fighting  bool    `json:"fighting,omitempty"`
	Follows   bool    `json:"follows,omitempty"`
	Waits     string  `json:"waits,omitempty"` // why a follower is still here: see the WingWaits
}

// The reasons why a pilot who follows does not jump yet.
const (
	WingWaitsDocked = "docked"
	WingWaitsFight  = "fight"
	WingWaitsGround = "ground" // for their crew or rover
)

// The calls that need no typing.
const (
	WingCallHelp   = "help"
	WingCallTarget = "target" // "This one"
	WingCallWait   = "wait"
	WingCallDock   = "dock"
	WingCallGo     = "go"
	WingCallThanks = "thanks"
)

type WingCall struct {
	N        int    `json:"n"`
	PlayerID string `json:"playerId"`
	Call     string `json:"call"`
	SystemID string `json:"systemId"`
	TargetID string `json:"targetId,omitempty"`
}

// WingAsk is somebody who asks a pilot to fly along.
type WingAsk struct {
	PlayerID string   `json:"playerId"`
	Callsign string   `json:"callsign"`
	With     []string `json:"with"` // who else is in the wing
}

// Notice is a message from the operator that a player has not read yet, such as why something of
// theirs was removed.
type Notice struct {
	AtMs int64  `json:"atMs"`
	Text string `json:"text"`
}

// GuestAboard is a pilot on a captain's ship.
type GuestAboard struct {
	PlayerID string `json:"playerId"`
	Callsign string `json:"callsign"`
	Online   bool   `json:"online"`
}

// The kinds of AheadNote, which players turn on and off.
const (
	AheadColony = "colony" // neglected
	AheadRaid   = "raid"
	AheadDone   = "done" // work that is finished
)

// AheadTime stands in the text of an AheadNote for the time of day at BySec, which only the device knows.
const AheadTime = "{time}"

// AheadNote is a message for a pilot who is away, if they stop playing now.
type AheadNote struct {
	Kind  string  `json:"kind"`
	InSec float64 `json:"inSec"`           // when to show it
	BySec float64 `json:"bySec,omitempty"` // when what it warns of happens, if that is soon after
	Title string  `json:"title"`
	Text  string  `json:"text"`
}

type SimStateSnapshot struct {
	WorldSeed            uint32                               `json:"worldSeed"`
	SimTime              float64                              `json:"simTime"`
	TimeScale            float64                              `json:"timeScale"`
	Paused               bool                                 `json:"paused"`
	CurrentSystemID      string                               `json:"currentSystemId"`
	ActiveSystem         ActiveSystemState                    `json:"activeSystem"`
	Player               PlayerState                          `json:"player"`
	Stats                ComputedShipStats                    `json:"stats"`
	CargoUsed            float64                              `json:"cargoUsed"`
	ActiveMiningEstimate *MiningEstimate                      `json:"activeMiningEstimate"`
	KnownStars           []StarSystemDef                      `json:"knownStars,omitempty"`
	ChartedSystemIDs     []string                             `json:"chartedSystemIds"`
	AllCharted           bool                                 `json:"allCharted"`  // the client treats every system as charted
	InstantJump          bool                                 `json:"instantJump"` // jumps take no time, fuel or range
	Clusters             []ClusterSummary                     `json:"clusters,omitempty"`
	Outposts             []OutpostState                       `json:"outposts"`
	Structures           []ModularStructure                   `json:"structures"`
	Relays               map[string]float64                   `json:"relays"` // systems with a relay the player can use, and its reach in ly (0: any distance). Clients work out the links.
	FleetShips           []AutomatedShip                      `json:"fleetShips"`
	UnlockedResearch     []ResearchID                         `json:"unlockedResearch"`
	Jobs                 []ProductionJob                      `json:"jobs"`
	ResearchQueue        []ResearchJob                        `json:"researchQueue"`
	Labs                 int                                  `json:"labs"` // stations speeding up research
	ActiveMarketPrices   map[ResourceID]MarketQuote           `json:"activeMarketPrices"`
	ScanPulse            *ScanPulseEffect                     `json:"scanPulse"`
	Events               []TelemetryEvent                     `json:"events"`
	Milestones           []MilestoneItem                      `json:"milestones"`
	StatsTracker         StatsTracker                         `json:"statsTracker"`
	Warehouses           map[string]map[ResourceID]int        `json:"warehouses"`
	ExchangeAllowance    float64                              `json:"exchangeAllowance"`
	NPCTradePaid         float64                              `json:"npcTradePaid"` // credits that NPC colonies paid today
	AllowanceMax         float64                              `json:"allowanceMax"` // what it refills to, and how fast
	AllowancePerHour     float64                              `json:"allowancePerHour"`
	FleetLimit           int                                  `json:"fleetLimit"`
	FleetUnpaid          bool                                 `json:"fleetUnpaid"`
	OreReserves          map[string]map[ResourceID]OreReserve `json:"oreReserves"` // where the player's AI miners work
	// Planets in the current system, and the player's rover, as the player knows them.
	PlanetInfo  map[string]PlanetInfo `json:"planetInfo"`
	Expedition  *ExpeditionView       `json:"expedition"`
	Crew        *CrewView             `json:"crew"`
	Holdings    HoldingCosts          `json:"holdings"`
	Distress    []DistressCall        `json:"distress"` // calls the player can hear
	Nests       []HiveNest            `json:"nests"`
	Strongholds []Stronghold          `json:"strongholds"`
	Hunt        HuntView              `json:"hunt"`
	Raids       RaidsView             `json:"raids"`
	Ahead       []AheadNote           `json:"ahead"`
	Board       BountyBoard           `json:"board"`
	// The exchange: the best offers, while docked at a market, the pilot's own orders, and a week of trades.
	Offers       map[ResourceID]OfferBook  `json:"offers"`
	Orders       []MarketOrder             `json:"orders"`
	TradeHistory map[ResourceID][]TradeDay `json:"tradeHistory"`
	Hauls        HaulView                  `json:"hauls"`
	Captains     []Captain                 `json:"captains"`       // of their AI ships, and those who wait for one
	FleetUpkeep  float64                   `json:"fleetUpkeep"`    // credits an hour for all AI ships
	Letters      []Letter                  `json:"letters"`        // from crew and captains, oldest first
	CrewSettled  []Settler                 `json:"crewSettled"`    // who live in their colonies
	Stories      map[string]StoryView      `json:"stories"`        // by person, in people.json
	Sky          SkyView                   `json:"sky"`            // comets and supernovas, and what they left
	Landmark     *LandmarkView             `json:"landmark"`       // of the current system
	Readings     []DeepReading             `json:"readings"`       // very rare veins they know of
	OpenRelays   []string                  `json:"repairedRelays"` // system IDs of repaired Precursor relays
	Settled      []SettledSystem           `json:"settled"`        // where colonies run by NPCs stand
	Monuments    []MonumentView            `json:"monuments"`      // of every pilot
	HostHull     HullID                    `json:"hostHull"`       // of the ship they are a guest aboard, also while its captain is offline
	GuestsAboard []GuestAboard             `json:"guestsAboard"`   // on the ship they fly, also those who are offline
	Multiplayer  *MultiplayerSnapshotExt   `json:"multiplayer,omitempty"`
}
