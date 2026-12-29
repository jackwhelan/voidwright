package catalog

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
)

// The files in data/ hold every price, stat and rate. The browser game imports the
// same files (src/sim-core/catalog.ts), so solo and server cannot disagree on them.
//
//go:embed data/*.json
var dataFiles embed.FS

type shipData struct {
	Hulls      []HullDef            `json:"hulls"`
	Modules    []ModuleDef          `json:"modules"`
	Insurance  []InsurancePolicyDef `json:"insurance"`
	FleetShips []FleetShipDef       `json:"fleetShips"`
}

type UpgradeRules struct {
	StartLevel      int     `json:"startLevel"`
	MaxLevel        int     `json:"maxLevel"`
	BaseCredits     float64 `json:"baseCredits"`
	StoragePerLevel float64 `json:"storagePerLevel"`
}

type GameRules struct {
	Player struct {
		StarterCredits    int64   `json:"starterCredits"`
		MinShipAssetValue int64   `json:"minShipAssetValue"`
		OfflineHours      float64 `json:"offlineHours"`
	} `json:"player"`
	Map struct {
		// CellRadius is how many rings of clusters are open: 4 is 408 systems, 7 is 1,120. Opening
		// a ring adds systems without changing existing ones. Lower RelicChance to match, so
		// that relics spread out instead of growing in number.
		CellRadius          int                      `json:"cellRadius"`
		RelicChance         map[SecurityZone]float64 `json:"relicChance"`         // that a derelict or sentinel has relics
		RelicsPerPlayerWeek float64                  `json:"relicsPerPlayerWeek"` // that return to looted derelicts, server-wide
		BeltRefillShare     float64                  `json:"beltRefillShare"`     // of an asteroid regrown each 30 seconds
	} `json:"map"`
	Travel struct {
		BaseFuelPerLY       float64 `json:"baseFuelPerLY"`
		LocalFuelMult       float64 `json:"localFuelMult"`
		GulfFuelMult        float64 `json:"gulfFuelMult"`
		RelayFuelMult       float64 `json:"relayFuelMult"`
		SpoolSec            float64 `json:"spoolSec"`
		DurationBaseSec     float64 `json:"durationBaseSec"`
		DurationPerLY       float64 `json:"durationPerLY"`
		DurationExponent    float64 `json:"durationExponent"`
		GulfExtraSec        float64 `json:"gulfExtraSec"`
		MinDurationSec      int     `json:"minDurationSec"`
		RelayDurationMult   float64 `json:"relayDurationMult"`
		RelayMinDurationSec int     `json:"relayMinDurationSec"`
	} `json:"travel"`
	Services struct {
		FuelPricePerUnit   float64 `json:"fuelPricePerUnit"`
		RepairPricePerHP   float64 `json:"repairPricePerHP"`
		DeuteriumFuelYield float64 `json:"deuteriumFuelYield"`
	} `json:"services"`
	Market struct {
		MultiplierMin float64 `json:"multiplierMin"`
		MultiplierMax float64 `json:"multiplierMax"`
		// The exchange buys at a share of base price and sells at a multiple of it, both before
		// the local price multiplier.
		ExchangeBuys      map[ResourceID]float64                  `json:"exchangeBuys"`
		ExchangeSells     float64                                 `json:"exchangeSells"`
		AllowancePerHour  float64                                 `json:"allowancePerHour"` // credits the exchange will pay each player
		AllowanceMax      float64                                 `json:"allowanceMax"`
		WarehouseCapacity float64                                 `json:"warehouseCapacity"`
		ListingFeeShare   float64                                 `json:"listingFeeShare"`
		SaleFeeShare      float64                                 `json:"saleFeeShare"`
		MaxTaxPercent     float64                                 `json:"maxTaxPercent"`
		OrderDays         int64                                   `json:"orderDays"`
		MaxOpenOrders     int                                     `json:"maxOpenOrders"`
		ImpactPerUnit     float64                                 `json:"impactPerUnit"`
		ReversionPerSec   float64                                 `json:"reversionPerSec"`
		Baselines         map[SecurityZone]map[ResourceID]float64 `json:"baselines"`
	} `json:"market"`
	Outpost struct {
		DeployCredits                int64                                `json:"deployCredits"`
		DeployFrontierMult           float64                              `json:"deployFrontierMult"`
		BaseStorage                  float64                              `json:"baseStorage"`
		PrimaryPerSec                float64                              `json:"primaryPerSec"`
		SecondaryPerSec              float64                              `json:"secondaryPerSec"`
		OutputPerExtractorLevel      float64                              `json:"outputPerExtractorLevel"`
		OutputPerRefineryLevel       float64                              `json:"outputPerRefineryLevel"`
		FuelPerRefineryLevelPerSec   float64                              `json:"fuelPerRefineryLevelPerSec"`
		FuelCapacityPerRefineryLevel float64                              `json:"fuelCapacityPerRefineryLevel"`
		OutputLossPerHazard          float64                              `json:"outputLossPerHazard"`
		MinHazardOutput              float64                              `json:"minHazardOutput"`
		TurretDpsPerDefenseLevel     float64                              `json:"turretDpsPerDefenseLevel"`
		TurretBaseRange              float64                              `json:"turretBaseRange"`
		TurretRangePerDefenseLevel   float64                              `json:"turretRangePerDefenseLevel"`
		UpgradeCostGrowth            float64                              `json:"upgradeCostGrowth"`
		UpgradeCostRounding          float64                              `json:"upgradeCostRounding"`
		Upgrades                     map[OutpostUpgradeTrack]UpgradeRules `json:"upgrades"`
	} `json:"outpost"`
	Colony struct {
		EvolveCredits               int64   `json:"evolveCredits"`
		StartPopulation             float64 `json:"startPopulation"`
		StorageBonus                float64 `json:"storageBonus"`
		BasePopulation              float64 `json:"basePopulation"`
		PopulationPerHabitatLevel   float64 `json:"populationPerHabitatLevel"`
		GrowthPerSec                float64 `json:"growthPerSec"`
		GrowthPerHabitatLevelPerSec float64 `json:"growthPerHabitatLevelPerSec"`
		ResidentsPerCreditPerSec    float64 `json:"residentsPerCreditPerSec"`
		TaxPerHabitatLevel          float64 `json:"taxPerHabitatLevel"`
		TaxPerDefenseLevel          float64 `json:"taxPerDefenseLevel"`
		TaxPayoutCredits            float64 `json:"taxPayoutCredits"`
		Demand                      struct {
			Weights           map[ResourceID]float64 `json:"weights"`
			PerColony         float64                `json:"perColony"`
			PerHabitatLevel   float64                `json:"perHabitatLevel"`
			MaxFromPopulation float64                `json:"maxFromPopulation"`
			PopulationForMax  float64                `json:"populationForMax"`
			MaxTotal          float64                `json:"maxTotal"`
			GrowthNudge       float64                `json:"growthNudge"`
		} `json:"demand"`
	} `json:"colony"`
	Fleet struct {
		BaseLimit               int     `json:"baseLimit"` // AI ships before research adds more
		UpkeepPerShipHour       float64 `json:"upkeepPerShipHour"`
		UpkeepIntervalSec       float64 `json:"upkeepIntervalSec"`
		ReservePerBeltUnit      float64 `json:"reservePerBeltUnit"`
		ReserveRefillPerHour    float64 `json:"reserveRefillPerHour"`
		MinerCycleSec           float64 `json:"minerCycleSec"`
		MinerRetrySec           float64 `json:"minerRetrySec"`
		MinerBatchShare         float64 `json:"minerBatchShare"`
		HaulerLoadSec           float64 `json:"haulerLoadSec"`
		HaulerUnloadSec         float64 `json:"haulerUnloadSec"`
		HaulerRetrySec          float64 `json:"haulerRetrySec"`
		HaulerLegBaseSec        float64 `json:"haulerLegBaseSec"`
		HaulerLegPerLYSec       float64 `json:"haulerLegPerLYSec"`
		HaulerLegMinSec         float64 `json:"haulerLegMinSec"`
		HaulerRelayMult         float64 `json:"haulerRelayMult"`
		EscortPatrolSec         float64 `json:"escortPatrolSec"`
		DecommissionRefundShare float64 `json:"decommissionRefundShare"`
		JumpRingRadius          float64 `json:"jumpRingRadius"`
		CycleEpsilon            float64 `json:"cycleEpsilon"`
		MaxCyclesPerStep        int     `json:"maxCyclesPerStep"`
	} `json:"fleet"`
	Structure struct {
		DockRadius         float64 `json:"dockRadius"`
		SalvageRefundShare float64 `json:"salvageRefundShare"`
		ShieldRegenShare   float64 `json:"shieldRegenShare"`
		TurretRange        float64 `json:"turretRange"`
	} `json:"structure"`
	Research struct {
		DeepRefiningOutputMult float64 `json:"deepRefiningOutputMult"`
		OverdriveJumpRangeMult float64 `json:"overdriveJumpRangeMult"`
		OverdriveMiningMult    float64 `json:"overdriveMiningMult"`
	} `json:"research"`
}

var (
	resourceList = mustLoad[[]ResourceDef]("resources.json")
	ships        = mustLoad[shipData]("ships.json")
	tileList     = mustLoad[[]GridTileDef]("stations.json")
	researchList = mustLoad[[]ResearchDef]("research.json")

	Rules = mustLoad[GameRules]("rules.json")

	Resources         = index(resourceList, func(d ResourceDef) ResourceID { return d.ID })
	Hulls             = index(ships.Hulls, func(d HullDef) HullID { return d.ID })
	Modules           = index(ships.Modules, func(d ModuleDef) string { return d.ID })
	InsurancePolicies = index(ships.Insurance, func(d InsurancePolicyDef) InsuranceTierID { return d.ID })
	FleetShipDefs     = index(ships.FleetShips, func(d FleetShipDef) AutomatedShipRole { return d.Role })
	GridTiles         = index(tileList, func(d GridTileDef) GridTileType { return d.Type })
	ResearchTree      = index(researchList, func(d ResearchDef) ResearchID { return d.ID })

	// ResourceOrder is the order of resources.json.
	ResourceOrder = func() []ResourceID {
		out := make([]ResourceID, len(resourceList))
		for i, r := range resourceList {
			out[i] = r.ID
		}
		return out
	}()
)

func init() {
	if err := validate(); err != nil {
		panic("catalog: " + err.Error())
	}
}

func mustLoad[T any](name string) T {
	raw, err := dataFiles.ReadFile("data/" + name)
	if err != nil {
		panic("catalog: " + err.Error())
	}
	v, err := decodeStrict[T](raw)
	if err != nil {
		panic(fmt.Sprintf("catalog: %s: %v", name, err))
	}
	return v
}

// decodeStrict rejects misspelled fields, which would otherwise silently load as zero.
func decodeStrict[T any](raw []byte) (T, error) {
	var v T
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return v, fmt.Errorf("unexpected content after the JSON value")
	}
	return v, nil
}

func index[K comparable, V any](list []V, key func(V) K) map[K]V {
	out := make(map[K]V, len(list))
	for _, v := range list {
		k := key(v)
		if _, dup := out[k]; dup {
			panic(fmt.Sprintf("catalog: duplicate id %v", k))
		}
		out[k] = v
	}
	return out
}

var securityZones = []SecurityZone{SecurityCore, SecurityFrontier, SecurityDeepVoid}

var colorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// validate checks that ids the code relies on exist and that references between files resolve.
func validate() error {
	for _, id := range []ResourceID{ResourceFerrite, ResourceSilicate, ResourceDeuterium, ResourceHelion3, ResourceAetherite, ResourceRelic, ResourceData} {
		if _, ok := Resources[id]; !ok {
			return fmt.Errorf("resource %q is missing", id)
		}
	}
	for id, r := range Resources {
		if r.VolumePerUnit <= 0 || r.BasePrice <= 0 || !colorRe.MatchString(r.Color) {
			return fmt.Errorf("resource %q needs a volume, a price and a #rrggbb color", id)
		}
		for _, zone := range r.MineableIn {
			if _, ok := Rules.Market.Baselines[zone]; !ok {
				return fmt.Errorf("resource %q is mineable in unknown zone %q", id, zone)
			}
		}
		if p := Rules.Market.ExchangeBuys[id]; p <= 0 || p >= Rules.Market.ExchangeSells {
			return fmt.Errorf("the exchange must buy %q for less than it sells it for", id)
		}
		if _, ok := Rules.Colony.Demand.Weights[id]; !ok {
			return fmt.Errorf("resource %q has no colony demand weight", id)
		}
	}
	if m := Rules.Map; m.CellRadius < 1 || m.CellRadius > 7 || m.RelicChance[SecurityFrontier] <= 0 || m.RelicChance[SecurityDeepVoid] <= 0 {
		return fmt.Errorf("the map needs 1-7 rings and a relic chance for each zone that has derelicts")
	}
	for _, zone := range securityZones {
		for id := range Resources {
			m := Rules.Market.Baselines[zone][id]
			if m < Rules.Market.MultiplierMin || m > Rules.Market.MultiplierMax {
				return fmt.Errorf("market baseline for %q in %s is missing or out of range", id, zone)
			}
		}
	}
	for zone := range Rules.Market.Baselines {
		if len(Rules.Market.Baselines[zone]) != len(Resources) {
			return fmt.Errorf("market baselines for %s name an unknown resource", zone)
		}
	}
	for _, id := range []HullID{HullVesper, HullKestrel, HullAegis, HullMeridian} {
		if Hulls[id].MaxHull <= 0 || Hulls[id].FuelEfficiencyMult <= 0 {
			return fmt.Errorf("hull %q is missing or incomplete", id)
		}
	}
	for _, slot := range SlotOrder {
		if _, ok := Modules[string(slot)+"_t1"]; !ok {
			return fmt.Errorf("slot %q has no starter module", slot)
		}
	}
	for id, m := range Modules {
		if id != fmt.Sprintf("%s_t%d", m.Slot, m.Tier) {
			return fmt.Errorf("module %q must be named after its slot and tier", id)
		}
	}
	for _, id := range []InsuranceTierID{InsuranceNone, InsuranceNearGulf, InsuranceDeepFrontier, InsuranceUnchartedVoid} {
		p, ok := InsurancePolicies[id]
		if !ok || p.UnlimitedDistance == (p.MaxDistanceLY > 0) {
			return fmt.Errorf("insurance %q must exist and have either a distance or unlimitedDistance", id)
		}
	}
	for _, role := range []AutomatedShipRole{RoleMiner, RoleHauler, RoleEscort} {
		if d := FleetShipDefs[role]; d.CargoCapacity <= 0 || d.CostCredits <= 0 {
			return fmt.Errorf("fleet ship %q is missing or incomplete", role)
		}
	}
	for _, id := range []GridTileType{TileCore, TileReactor, TileRelay, TileVault, TileMarket, TileShield, TileTurret, TileShipyard} {
		tile, ok := GridTiles[id]
		if !ok {
			return fmt.Errorf("station tile %q is missing", id)
		}
		for rid, n := range tile.CostOre {
			if _, ok := Resources[rid]; !ok || n <= 0 {
				return fmt.Errorf("station tile %q has a bad cost in %q", id, rid)
			}
		}
		if _, ok := ResearchTree[tile.RequiresResearch]; tile.RequiresResearch != "" && !ok {
			return fmt.Errorf("station tile %q requires unknown research %q", id, tile.RequiresResearch)
		}
	}
	for _, id := range []ResearchID{ResearchOutpostAutomation, ResearchJumpRelayTech, ResearchFleetAI, ResearchColonyHabitats, ResearchDeepRefining, ResearchPrecursorOverdrive} {
		if _, ok := ResearchTree[id]; !ok {
			return fmt.Errorf("research %q is missing", id)
		}
	}
	if err := validatePrereqs(ResearchTree); err != nil {
		return err
	}
	for _, track := range []OutpostUpgradeTrack{UpgradeExtractor, UpgradeRefinery, UpgradeDefense, UpgradeHabitat} {
		if u := Rules.Outpost.Upgrades[track]; u.MaxLevel <= u.StartLevel || u.BaseCredits <= 0 {
			return fmt.Errorf("outpost upgrade %q is missing or incomplete", track)
		}
	}
	if err := validatePlanets(); err != nil {
		return err
	}
	return requireNonZero(Rules)
}

func validatePrereqs(tree map[ResearchID]ResearchDef) error {
	for id := range tree {
		cur, steps := id, 0
		for cur != "" {
			def, ok := tree[cur]
			if !ok {
				return fmt.Errorf("research %q depends on unknown research %q", id, cur)
			}
			if steps++; steps > len(tree) {
				return fmt.Errorf("research %q depends on itself", id)
			}
			cur = def.Prereq
		}
	}
	return nil
}

// requireNonZero catches rules left out of the file. Maps are checked above, where zero can be valid.
func requireNonZero(rules GameRules) error {
	raw, _ := json.Marshal(rules)
	var tree map[string]interface{}
	_ = json.Unmarshal(raw, &tree)
	var walk func(path string, node map[string]interface{}) error
	walk = func(path string, node map[string]interface{}) error {
		for k, v := range node {
			switch x := v.(type) {
			case float64:
				if x <= 0 || math.IsInf(x, 0) {
					return fmt.Errorf("rule %s%s is missing or not positive", path, k)
				}
			case map[string]interface{}:
				if k == "upgrades" || k == "weights" || k == "baselines" {
					continue
				}
				if err := walk(path+k+".", x); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk("", tree)
}
