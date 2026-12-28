package catalog

import "math"

const (
	GridSize             = 5
	GridCenter           = 2
	MarketMultiplierMin  = 0.65
	MarketMultiplierMax  = 1.75
	FuelPricePerUnit     = 2.0
	RepairPricePerHP     = 2.5
	DeuteriumFuelYield   = 18.0
	BaseFuelPerLY        = 4.2
	StarterCredits       = int64(120)
	MinShipAssetValue    = int64(400)
	JumpSpoolDurationSec = 1.2
	RelayJumpFuelMult    = 0.35
	RelayJumpDurationMul = 0.30
	StructureDockRadius  = 88.0
	DeployBaseCredits    = int64(1600)
	DeployFrontierMult   = 1.45
	EvolveColonyCredits  = int64(3800)
	CoreHomeSystemID     = "core-0"
	DefaultWorldSeed     = uint32(42077)
)

var ResourceOrder = []ResourceID{
	ResourceFerrite,
	ResourceSilicate,
	ResourceDeuterium,
	ResourceHelion3,
	ResourceAetherite,
	ResourceRelic,
}

var SlotOrder = []ModuleSlot{
	SlotDrive, SlotTank, SlotScanner, SlotShield, SlotMining, SlotWeapon,
}

var Resources = map[ResourceID]ResourceDef{
	ResourceFerrite: {
		ID: ResourceFerrite, Name: "Ferrite Ore", ShortName: "FER", VolumePerUnit: 1, BasePrice: 8, Color: "#c29b70", Tier: 1,
		Description: "Structural iron-nickel ore abundant across the Cradle Core.",
		Buyable:     true, AIMineable: true, Securities: []SecurityZone{SecurityCore},
	},
	ResourceSilicate: {
		ID: ResourceSilicate, Name: "Silicate Crystal", ShortName: "SIL", VolumePerUnit: 1, BasePrice: 14, Color: "#6ec4c7", Tier: 1,
		Description: "High-purity optics substrate used in sensors and shield emitters.",
		Buyable:     true, AIMineable: true, Securities: []SecurityZone{SecurityCore, SecurityFrontier},
	},
	ResourceDeuterium: {
		ID: ResourceDeuterium, Name: "Deuterium Ice", ShortName: "DEU", VolumePerUnit: 1, BasePrice: 20, Color: "#79a8dc", Tier: 1,
		Description: "Cryo-ice found in outer belts. Refines on-board into +18 jump fuel.",
		Buyable:     true, AIMineable: true, Securities: []SecurityZone{SecurityCore, SecurityFrontier, SecurityDeepVoid},
	},
	ResourceHelion3: {
		ID: ResourceHelion3, Name: "Helion-3 Isotope", ShortName: "HE3", VolumePerUnit: 1.5, BasePrice: 72, Color: "#e5a445", Tier: 2,
		Description: "Rare frontier fusion fuel harvested beyond the First Void Gulf.",
		Buyable:     true, AIMineable: true, Securities: []SecurityZone{SecurityFrontier, SecurityDeepVoid},
	},
	ResourceAetherite: {
		ID: ResourceAetherite, Name: "Aetherite Alloy", ShortName: "AET", VolumePerUnit: 2, BasePrice: 165, Color: "#e07a5f", Tier: 3,
		Description: "Exotic grav-forged superalloy only forming in Deep Void clusters.",
		Buyable:     true, AIMineable: true, Securities: []SecurityZone{SecurityDeepVoid},
	},
	ResourceRelic: {
		ID: ResourceRelic, Name: "Precursor Relic", ShortName: "REL", VolumePerUnit: 3, BasePrice: 580, Color: "#f2cc8f", Tier: 3,
		Description: "Intact telemetry core salvaged from ancient derelict megastructures.",
		Buyable:     false, AIMineable: false, Securities: []SecurityZone{},
	},
}

var Hulls = map[HullID]HullDef{
	HullVesper:   {ID: HullVesper, Name: "Vesper Mk.I", Role: "Light Scout", Cost: 0, MaxHull: 120, BaseSpeed: 220, TurnRate: 4.5, CargoCapacity: 60, MiningSpeedMult: 1.0, WeaponDamageMult: 1.0, ShieldRegenMult: 1.0, JumpRangeMult: 1.0, ScanRangeMult: 1.15, FuelEfficiencyMult: 1.0, InnateHazardRating: 0},
	HullKestrel:  {ID: HullKestrel, Name: "Kestrel", Role: "Industrial Miner", Cost: 4500, MaxHull: 210, BaseSpeed: 165, TurnRate: 3.1, CargoCapacity: 150, MiningSpeedMult: 1.5, WeaponDamageMult: 0.9, ShieldRegenMult: 1.05, JumpRangeMult: 1.0, ScanRangeMult: 1.0, FuelEfficiencyMult: 0.85, InnateHazardRating: 0},
	HullAegis:    {ID: HullAegis, Name: "Aegis", Role: "Frontier Corvette", Cost: 14000, MaxHull: 340, BaseSpeed: 195, TurnRate: 3.8, CargoCapacity: 95, MiningSpeedMult: 1.0, WeaponDamageMult: 1.4, ShieldRegenMult: 1.45, JumpRangeMult: 1.05, ScanRangeMult: 1.0, FuelEfficiencyMult: 1.0, InnateHazardRating: 0},
	HullMeridian: {ID: HullMeridian, Name: "Meridian", Role: "Deep-Gulf Explorer", Cost: 28000, MaxHull: 290, BaseSpeed: 205, TurnRate: 3.6, CargoCapacity: 135, MiningSpeedMult: 1.15, WeaponDamageMult: 1.15, ShieldRegenMult: 1.25, JumpRangeMult: 1.32, ScanRangeMult: 1.35, FuelEfficiencyMult: 0.8, InnateHazardRating: 1},
}

var Modules = map[string]ModuleDef{
	"drive_t1":   {ID: "drive_t1", Slot: SlotDrive, Tier: 1, Name: "Pulse Jump Coil I", Cost: 0, JumpRangeLY: 10.5},
	"drive_t2":   {ID: "drive_t2", Slot: SlotDrive, Tier: 2, Name: "Phase-Slip Drive II", Cost: 2400, JumpRangeLY: 23},
	"drive_t3":   {ID: "drive_t3", Slot: SlotDrive, Tier: 3, Name: "Void-Fold Capacitor III", Cost: 12500, JumpRangeLY: 40},
	"tank_t1":    {ID: "tank_t1", Slot: SlotTank, Tier: 1, Name: "Standard Fuel Cell I", Cost: 0, FuelCapacity: 110},
	"tank_t2":    {ID: "tank_t2", Slot: SlotTank, Tier: 2, Name: "Cryo-Pressurized Tank II", Cost: 1400, FuelCapacity: 240},
	"tank_t3":    {ID: "tank_t3", Slot: SlotTank, Tier: 3, Name: "Zero-Boil Deep Reservoir III", Cost: 7500, FuelCapacity: 420},
	"scanner_t1": {ID: "scanner_t1", Slot: SlotScanner, Tier: 1, Name: "Short-Band Array I", Cost: 0, ScanRangeLY: 11},
	"scanner_t2": {ID: "scanner_t2", Slot: SlotScanner, Tier: 2, Name: "Graviton Array II", Cost: 1800, ScanRangeLY: 27},
	"scanner_t3": {ID: "scanner_t3", Slot: SlotScanner, Tier: 3, Name: "Void Interferometer III", Cost: 9000, ScanRangeLY: 52},
	"shield_t1":  {ID: "shield_t1", Slot: SlotShield, Tier: 1, Name: "Kinetic Deflector I", Cost: 0, ShieldMax: 95, ShieldRegen: 6.5, HazardRating: 0},
	"shield_t2":  {ID: "shield_t2", Slot: SlotShield, Tier: 2, Name: "Rad-Hardened Aegis II", Cost: 2800, ShieldMax: 195, ShieldRegen: 11.5, HazardRating: 1},
	"shield_t3":  {ID: "shield_t3", Slot: SlotShield, Tier: 3, Name: "Grav-Null Matrix III", Cost: 14500, ShieldMax: 360, ShieldRegen: 19, HazardRating: 2},
	"mining_t1":  {ID: "mining_t1", Slot: SlotMining, Tier: 1, Name: "Thermal Bore Laser I", Cost: 0, MiningYieldPerSec: 0.65, MiningRange: 130},
	"mining_t2":  {ID: "mining_t2", Slot: SlotMining, Tier: 2, Name: "Plasma Extractor II", Cost: 2000, MiningYieldPerSec: 1.35, MiningRange: 155},
	"mining_t3":  {ID: "mining_t3", Slot: SlotMining, Tier: 3, Name: "Resonance Siphon III", Cost: 10500, MiningYieldPerSec: 2.4, MiningRange: 185},
	"weapon_t1":  {ID: "weapon_t1", Slot: SlotWeapon, Tier: 1, Name: "PD Autocannon I", Cost: 0, WeaponDps: 18, WeaponRange: 250, WeaponFireInterval: 0.42},
	"weapon_t2":  {ID: "weapon_t2", Slot: SlotWeapon, Tier: 2, Name: "Rail-Pulse Turret II", Cost: 3200, WeaponDps: 36, WeaponRange: 310, WeaponFireInterval: 0.36},
	"weapon_t3":  {ID: "weapon_t3", Slot: SlotWeapon, Tier: 3, Name: "Particle Lance III", Cost: 16000, WeaponDps: 66, WeaponRange: 380, WeaponFireInterval: 0.3},
}

var InsurancePolicies = map[InsuranceTierID]InsurancePolicyDef{
	InsuranceNone:          {ID: InsuranceNone, Name: "Core Emergency Tow Only", MaxDistanceLY: 12, PremiumRate: 0},
	InsuranceNearGulf:      {ID: InsuranceNearGulf, Name: "Near-Gulf Underwriting", MaxDistanceLY: 28, PremiumRate: 0.12},
	InsuranceDeepFrontier:  {ID: InsuranceDeepFrontier, Name: "Deep Frontier Policy", MaxDistanceLY: 48, PremiumRate: 0.28},
	InsuranceUnchartedVoid: {ID: InsuranceUnchartedVoid, Name: "Uncharted Void Syndicate Bond", MaxDistanceLY: 1e9, UnlimitedDistance: true, PremiumRate: 0.48},
}

var GridTiles = map[GridTileType]GridTileDef{
	TileCore:     {Type: TileCore, Name: "Station Core Hub", Short: "CORE", Color: "#4cc9c0", CostCredits: 1800, CostOre: map[ResourceID]int{ResourceFerrite: 20}, PowerDelta: 2, StorageBonus: 120, ShieldBonus: 200, MaxPerStructure: 1},
	TileReactor:  {Type: TileReactor, Name: "Fusion Reactor", Short: "PWR", Color: "#e5a445", CostCredits: 900, CostOre: map[ResourceID]int{ResourceSilicate: 8}, PowerDelta: 4},
	TileRelay:    {Type: TileRelay, Name: "Jump Relay Aperture", Short: "RLY", Color: "#5de0d6", CostCredits: 3200, CostOre: map[ResourceID]int{ResourceSilicate: 15, ResourceDeuterium: 10}, PowerDelta: -3, RequiresResearch: ResearchJumpRelayTech, MaxPerStructure: 1},
	TileVault:    {Type: TileVault, Name: "Orbital Cargo Vault", Short: "VLT", Color: "#9bb3cc", CostCredits: 650, CostOre: map[ResourceID]int{ResourceFerrite: 16}, PowerDelta: -1, StorageBonus: 220},
	TileMarket:   {Type: TileMarket, Name: "Trade Exchange Core", Short: "MKT", Color: "#5bbd86", CostCredits: 1600, CostOre: map[ResourceID]int{ResourceSilicate: 10}, PowerDelta: -2, MaxPerStructure: 1},
	TileShield:   {Type: TileShield, Name: "Aegis Shield Pylon", Short: "SHD", Color: "#6ec4c7", CostCredits: 1100, CostOre: map[ResourceID]int{ResourceSilicate: 12}, PowerDelta: -2, ShieldBonus: 280},
	TileTurret:   {Type: TileTurret, Name: "Defense Turret Array", Short: "TUR", Color: "#e05a4f", CostCredits: 1350, CostOre: map[ResourceID]int{ResourceFerrite: 14}, PowerDelta: -2, TurretDPS: 28},
	TileShipyard: {Type: TileShipyard, Name: "Automated Shipyard Bay", Short: "SYD", Color: "#f2cc8f", CostCredits: 2600, CostOre: map[ResourceID]int{ResourceFerrite: 20, ResourceSilicate: 12}, PowerDelta: -3, RequiresResearch: ResearchFleetAI, MaxPerStructure: 1},
}

var ResearchTree = map[ResearchID]ResearchDef{
	ResearchOutpostAutomation:  {ID: ResearchOutpostAutomation, Name: "Automated Extraction Rigs", CostCredits: 1200, CostRelics: 0},
	ResearchJumpRelayTech:      {ID: ResearchJumpRelayTech, Name: "Phase-Fold Jump Relays", CostCredits: 3200, CostRelics: 1, Prereq: ResearchOutpostAutomation},
	ResearchFleetAI:            {ID: ResearchFleetAI, Name: "Autonomous Fleet Cores", CostCredits: 3800, CostRelics: 1, Prereq: ResearchOutpostAutomation},
	ResearchColonyHabitats:     {ID: ResearchColonyHabitats, Name: "Closed-Loop Colony Domes", CostCredits: 4600, CostRelics: 2, Prereq: ResearchJumpRelayTech},
	ResearchDeepRefining:       {ID: ResearchDeepRefining, Name: "Cryo-Catalytic Refining", CostCredits: 5200, CostRelics: 2, Prereq: ResearchFleetAI},
	ResearchPrecursorOverdrive: {ID: ResearchPrecursorOverdrive, Name: "Precursor Slipstream Matrix", CostCredits: 9500, CostRelics: 3, Prereq: ResearchColonyHabitats},
}

var FleetShipDefs = map[AutomatedShipRole]FleetShipDef{
	RoleMiner:  {Role: RoleMiner, Name: "AI Auto-Miner", CostCredits: 2600, CargoCapacity: 45, Speed: 130},
	RoleHauler: {Role: RoleHauler, Name: "AI Freighter Hauler", CostCredits: 3600, CargoCapacity: 90, Speed: 115},
	RoleEscort: {Role: RoleEscort, Name: "AI Patrol Escort", CostCredits: 4200, CargoCapacity: 20, Speed: 185, WeaponDPS: 24, WeaponRange: 280},
}

func StarterStationGrid() map[string]GridTileType {
	return map[string]GridTileType{
		"2,2": TileCore,
		"2,1": TileReactor,
	}
}

func JumpRelayPresetGrid() map[string]GridTileType {
	return map[string]GridTileType{
		"2,2": TileCore,
		"2,1": TileReactor,
		"2,3": TileReactor,
		"3,2": TileRelay,
		"1,2": TileShield,
	}
}

func ClampMarketMultiplier(m float64) float64 {
	if math.IsNaN(m) || math.IsInf(m, 0) {
		return 1.0
	}
	if m < MarketMultiplierMin {
		return MarketMultiplierMin
	}
	if m > MarketMultiplierMax {
		return MarketMultiplierMax
	}
	return m
}

func IsResourceMineableInSecurity(resID ResourceID, sec SecurityZone) bool {
	if resID == ResourceRelic {
		return false
	}
	def, ok := Resources[resID]
	if !ok || !def.AIMineable {
		return false
	}
	for _, s := range def.Securities {
		if s == sec {
			return true
		}
	}
	return false
}

func OutpostDeployCost(sec SecurityZone) int64 {
	if sec == SecurityCore {
		return DeployBaseCredits
	}
	return int64(math.Round(float64(DeployBaseCredits) * DeployFrontierMult))
}

func OutpostUpgradeMaxLevel(track OutpostUpgradeTrack) int {
	switch track {
	case UpgradeExtractor:
		return 4
	case UpgradeRefinery:
		return 3
	case UpgradeDefense:
		return 3
	case UpgradeHabitat:
		return 4
	default:
		return 0
	}
}

func OutpostUpgradeCost(track OutpostUpgradeTrack, currentLevel int) int64 {
	var base float64
	var step int
	switch track {
	case UpgradeExtractor:
		base = 1100
		if currentLevel > 1 {
			step = currentLevel - 1
		}
	case UpgradeRefinery:
		base = 1400
		step = currentLevel
	case UpgradeDefense:
		base = 1250
		step = currentLevel
	case UpgradeHabitat:
		base = 2200
		step = currentLevel
	}
	if step < 0 {
		step = 0
	}
	return int64(math.Round((base*math.Pow(1.6, float64(step)))/50.0) * 50.0)
}

func ComputeJumpDurationSec(distanceLY float64, isGulfCrossing bool, relayLinked bool) int {
	if distanceLY < 0 {
		distanceLY = 0
	}
	raw := 2.5 + 0.052*math.Pow(distanceLY, 2.02)
	if isGulfCrossing {
		raw += 8
	}
	base := int(math.Round(raw))
	if base < 4 {
		base = 4
	}
	if relayLinked {
		r := int(math.Round(float64(base) * RelayJumpDurationMul))
		if r < 3 {
			return 3
		}
		return r
	}
	return base
}
