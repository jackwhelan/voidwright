package catalog

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
)

// The files in data/ hold every price, stat and rate. The browser game imports the
// same files (src/sim-core/catalog.ts), so the menus and the rules cannot disagree on them.
//
//go:embed data/*.json
var dataFiles embed.FS

type shipData struct {
	Hulls      []HullDef            `json:"hulls"`
	Modules    []ModuleDef          `json:"modules"`
	Insurance  []InsurancePolicyDef `json:"insurance"`
	FleetShips []FleetShipDef       `json:"fleetShips"`
	Tunings    []TuningDef          `json:"tunings"`
}

type UpgradeRules struct {
	StartLevel      int     `json:"startLevel"`
	MaxLevel        int     `json:"maxLevel"`
	BaseCredits     float64 `json:"baseCredits"`
	StoragePerLevel float64 `json:"storagePerLevel"`
}

type GameRules struct {
	// Of the rules of conduct, which players accept before they write or name anything. A higher
	// number asks everyone again.
	ConductVersion int `json:"conductVersion"`
	Player         struct {
		StarterCredits int64   `json:"starterCredits"`
		OfflineHours   float64 `json:"offlineHours"`
	} `json:"player"`
	Map struct {
		// CellRadius is how many rings of map cells around Cradle belong to no region.
		CellRadius int `json:"cellRadius"`
		// Distances inside a system are multiplied by a scale between these two, fixed for each system.
		MinSystemScale    float64                  `json:"minSystemScale"`
		MaxSystemScale    float64                  `json:"maxSystemScale"`
		FirstOrbit        float64                  `json:"firstOrbit"`
		OrbitStep         float64                  `json:"orbitStep"`
		MaxReach          float64                  `json:"maxReach"`      // how far systems are stretched to, before planets are moved apart
		PlanetSize        float64                  `json:"planetSize"`    // how large a planet is in the system view, times its radius
		PlanetGap         float64                  `json:"planetGap"`     // the least open space between two planets that pass each other
		PlanetWeights     []float64                `json:"planetWeights"` // how often a system has 1, 2, 3... planets
		ArrivalRadius     float64                  `json:"arrivalRadius"` // where ships drop out of a jump
		RelicChance       map[SecurityZone]float64 `json:"relicChance"`   // that a derelict or sentinel has relics
		RegionRelicChance struct {
			Ruins float64 `json:"ruins"`
			Other float64 `json:"other"`
		} `json:"regionRelicChance"`
		RichVeinMult        float64 `json:"richVeinMult"`
		RelicsPerPlayerWeek float64 `json:"relicsPerPlayerWeek"` // that return to looted derelicts, server-wide
		DroneReturnHours    float64 `json:"droneReturnHours"`    // how long destroyed drones take to come back, on average
		BeltRefillShare     float64 `json:"beltRefillShare"`     // of an asteroid regrown each 30 seconds
	} `json:"map"`
	Galaxy struct {
		RadiusLY   float64 `json:"radiusLY"`
		CellLY     float64 `json:"cellLY"` // how far apart clusters are
		Arms       float64 `json:"arms"`
		Twist      float64 `json:"twist"`      // how far the arms wind around
		ArmPower   float64 `json:"armPower"`   // higher makes them thinner
		ArmFullLY  float64 `json:"armFullLY"`  // and nearer than this they are wider
		BulgeLY    float64 `json:"bulgeLY"`    // full of stars up to here
		BulgeEndLY float64 `json:"bulgeEndLY"` // only the arms are from here
		GapChance  float64 `json:"gapChance"`  // of a cluster in the emptiest places
		// One string of clusters crosses the gap after each arm, this far out, for ships that jump far.
		CrossingsLY   []float64 `json:"crossingsLY"`
		CrossingLY    float64   `json:"crossingLY"` // how wide they are
		CrossingSlant float64   `json:"crossingSlant"`

		JitterLY    float64 `json:"jitterLY"`
		BendLY      float64 `json:"bendLY"`
		BendScaleLY float64 `json:"bendScaleLY"`
		OuterLY     float64 `json:"outerLY"` // where hazard 4 begins
		FarLY       float64 `json:"farLY"`   // where hazard 5 begins
		RegionCells int     `json:"regionCells"`
	} `json:"galaxy"`
	Travel struct {
		BaseFuelPerLY       float64 `json:"baseFuelPerLY"`
		LocalFuelMult       float64 `json:"localFuelMult"`
		GulfFuelMult        float64 `json:"gulfFuelMult"`
		RelayFuelMult       float64 `json:"relayFuelMult"`
		SpoolSec            float64 `json:"spoolSec"`
		DurationBaseSec     float64 `json:"durationBaseSec"`
		DurationPerLY       float64 `json:"durationPerLY"`
		DurationExponent    float64 `json:"durationExponent"`
		SteadyFromLY        float64 `json:"steadyFromLY"` // time grows evenly from here
		SteadySecPerLY      float64 `json:"steadySecPerLY"`
		RelayRangeLY        float64 `json:"relayRangeLY"`
		MaxRelayStops       int     `json:"maxRelayStops"`  // how many relay jumps one order may hold
		RelayFuelPrice      float64 `json:"relayFuelPrice"` // credits a unit, for a relay jump the tank cannot cover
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
	Fitting struct {
		// RepeatShares is what the best, second, third and any further part of a kind add. All weapons
		// count as one kind, and have shares of their own.
		RepeatShares []float64 `json:"repeatShares"`
		WeaponShares []float64 `json:"weaponShares"`
		// MaxSlowdown is the most speed or turning that bay parts take, as a share.
		MaxSlowdown float64 `json:"maxSlowdown"`
		MaxShips    int     `json:"maxShips"` // a pilot can own
		// MaxBuilds is how many layouts a pilot can save for each chassis, and MaxBuildName how long a name can be.
		MaxBuilds    int `json:"maxBuilds"`
		MaxBuildName int `json:"maxBuildName"`
	} `json:"fitting"`
	// Jobs to move goods. What one pays is a suggestion for players, and what NPC colonies pay.
	Haul struct {
		Load           float64 `json:"load"` // m³. A trip is paid for each one that is started:
		Credits        float64 `json:"credits"`
		PerLY          float64 `json:"perLY"`
		PerHazard      float64 `json:"perHazard"`  // more for each hazard level
		ValueShare     float64 `json:"valueShare"` // of the goods, on top
		OpenDays       int64   `json:"openDays"`   // that a player's job waits for someone
		Hours          int64   `json:"hours"`      // to do it in
		FarHours       int64   `json:"farHours"`   // the same, from FarLY
		FarLY          float64 `json:"farLY"`
		AtOnce         int     `json:"atOnce"`         // jobs of one pilot
		AtOnceUnproven int     `json:"atOnceUnproven"` // before they are proven:
		ProvenJobs     int     `json:"provenJobs"`     // delivered,
		ProvenShare    float64 `json:"provenShare"`    // and this share of all they took
		Colonies       struct {
			Jobs       int          `json:"jobs"` // on the board of a station each day
			WithinLY   float64      `json:"withinLY"`
			BarDays    int64        `json:"barDays"` // without jobs for a pilot who did not deliver
			MostVolume float64      `json:"mostVolume"`
			MostValue  float64      `json:"mostValue"`
			Goods      []ResourceID `json:"goods"` // apart from supplies
		} `json:"colonies"`
	} `json:"haul"`
	Market struct {
		MultiplierMin float64 `json:"multiplierMin"`
		MultiplierMax float64 `json:"multiplierMax"`
		// The exchange buys at a share of base price and sells at a multiple of it, both before
		// the local price multiplier.
		ExchangeBuys     map[ResourceID]float64 `json:"exchangeBuys"`
		ExchangeSells    float64                `json:"exchangeSells"`
		AllowancePerHour float64                `json:"allowancePerHour"` // credits the exchange will pay each player
		AllowanceMax     float64                `json:"allowanceMax"`
		// How the server moves the allowance to keep the money supply steady.
		Balance struct {
			Days        int     `json:"days"`      // the period growth is measured over
			Tolerance   float64 `json:"tolerance"` // growth or shrinkage that is left alone
			StepPercent int     `json:"stepPercent"`
			MinPercent  int     `json:"minPercent"`
			MaxPercent  int     `json:"maxPercent"`
		} `json:"balance"`
		WarehouseCapacity float64 `json:"warehouseCapacity"`
		ListingFeeShare   float64 `json:"listingFeeShare"`
		SaleFeeShare      float64 `json:"saleFeeShare"`
		// DeliveryShare is what bringing goods from another system costs, times what a pilot would get for it.
		DeliveryShare   float64                                 `json:"deliveryShare"`
		MaxTaxPercent   float64                                 `json:"maxTaxPercent"`
		OrderDays       int64                                   `json:"orderDays"`
		MaxOpenOrders   int                                     `json:"maxOpenOrders"`
		ImpactPerUnit   float64                                 `json:"impactPerUnit"`
		ReversionPerSec float64                                 `json:"reversionPerSec"`
		Baselines       map[SecurityZone]map[ResourceID]float64 `json:"baselines"`
	} `json:"market"`
	Outpost struct {
		FreeCount                    int                                  `json:"freeCount"` // outposts that cost no upkeep
		UpkeepPerHour                float64                              `json:"upkeepPerHour"`
		DeployCredits                int64                                `json:"deployCredits"`
		DeployFrontierMult           float64                              `json:"deployFrontierMult"`
		BaseStorage                  float64                              `json:"baseStorage"`
		DigPerHour                   []float64                            `json:"digPerHour"` // by how rare the ore is
		SecondaryShare               float64                              `json:"secondaryShare"`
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
		FreeCount        int     `json:"freeCount"`   // colonies that need no administration
		FoundGrowth      float64 `json:"foundGrowth"` // how much dearer each one is to found than the last
		AdminPerHourStep float64 `json:"adminPerHourStep"`
		AdminMaxPerHour  float64 `json:"adminMaxPerHour"`
		DistanceLY       float64 `json:"distanceLY"`   // from Cradle, where both cost twice as much
		FullOreCount     int     `json:"fullOreCount"` // colonies past this dig half as much
		MaxCount         int     `json:"maxCount"`
		MaxInner         int     `json:"maxInner"`  // in the Core and Frontier together
		InnerKept        float64 `json:"innerKept"` // share of the land on a planet there that is for pilots without a colony
		MaxNear          int     `json:"maxNear"`   // within NearLY of Cradle
		NearLY           float64 `json:"nearLY"`

		EvolveCredits    int64   `json:"evolveCredits"`
		StartPopulation  float64 `json:"startPopulation"`
		TaxPayoutCredits float64 `json:"taxPayoutCredits"`
		Demand           struct {
			Weights           map[ResourceID]float64 `json:"weights"`
			PerColony         float64                `json:"perColony"`
			PerStage          float64                `json:"perStage"`
			MaxFromPopulation float64                `json:"maxFromPopulation"`
			PopulationForMax  float64                `json:"populationForMax"`
			MaxTotal          float64                `json:"maxTotal"`
			GrowthNudge       float64                `json:"growthNudge"`
		} `json:"demand"`
	} `json:"colony"`
	Fleet struct {
		BaseLimit            int     `json:"baseLimit"` // AI ships before research adds more
		UpkeepPerShipHour    float64 `json:"upkeepPerShipHour"`
		UpkeepIntervalSec    float64 `json:"upkeepIntervalSec"`
		ReservePerBeltUnit   float64 `json:"reservePerBeltUnit"`
		ReserveRefillPerHour float64 `json:"reserveRefillPerHour"`
		MinerCycleSec        float64 `json:"minerCycleSec"`
		MinerRetrySec        float64 `json:"minerRetrySec"`
		MinerBatchShare      float64 `json:"minerBatchShare"`
		HaulerLoadSec        float64 `json:"haulerLoadSec"`
		HaulerUnloadSec      float64 `json:"haulerUnloadSec"`
		HaulerRetrySec       float64 `json:"haulerRetrySec"`
		HaulerLegBaseSec     float64 `json:"haulerLegBaseSec"`
		HaulerLegPerLYSec    float64 `json:"haulerLegPerLYSec"`
		HaulerLegMinSec      float64 `json:"haulerLegMinSec"`
		HaulerRelayMult      float64 `json:"haulerRelayMult"`
		EscortPatrolSec      float64 `json:"escortPatrolSec"`
		WingResearch         []struct {
			ID   ResearchID `json:"id"`
			Most int        `json:"most"` // escorts that can fly with a pilot, if the ship allows it
		} `json:"wingResearch"`
		WingSpeed               float64 `json:"wingSpeed"` // theirs, to keep up with any ship
		WingReach               float64 `json:"wingReach"` // from the pilot's ship, for what they attack
		WingHull                float64 `json:"wingHull"`
		WingRepairSec           float64 `json:"wingRepairSec"`  // to repair all of it, for free
		WingRestSec             float64 `json:"wingRestSec"`    // without a hit, before that begins
		WingDrawnShare          int     `json:"wingDrawnShare"` // one in this many drones aims at escorts
		DecommissionRefundShare float64 `json:"decommissionRefundShare"`
		JumpRingRadius          float64 `json:"jumpRingRadius"`
		CycleEpsilon            float64 `json:"cycleEpsilon"`
		MaxCyclesPerStep        int     `json:"maxCyclesPerStep"`
	} `json:"fleet"`
	Combat struct {
		ReturnFireShare     float64 `json:"returnFireShare"` // fire rate when the pilot does nothing
		CoolPerSec          float64 `json:"coolPerSec"`
		CoolDelaySec        float64 `json:"coolDelaySec"`
		HitDelaySec         float64 `json:"hitDelaySec"` // how long a hit holds back shield recharge
		HitShieldRegenShare float64 `json:"hitShieldRegenShare"`
		AlertSec            float64 `json:"alertSec"`   // how long a drone hunts whoever shot it
		AlertSight          float64 `json:"alertSight"` // how much further it notices them meanwhile
		// Per weapon type. Heat is the share of the limit gained while firing by hand.
		HeatPerSec   map[WeaponType]float64 `json:"heatPerSec"`
		ShotSpeed    map[WeaponType]float64 `json:"shotSpeed"` // a lance hits at once
		ShieldMult   map[WeaponType]float64 `json:"shieldMult"`
		HullMult     map[WeaponType]float64 `json:"hullMult"`
		Pierce       map[WeaponType]float64 `json:"pierce"`       // share of armour ignored
		TurretPierce float64                `json:"turretPierce"` // the same for turrets, batteries and escorts
		Lance        struct {
			FocusSec  float64 `json:"focusSec"`  // time on target until full damage
			FocusMult float64 `json:"focusMult"` // damage at full focus
			Width     float64 `json:"width"`
		} `json:"lance"`
		Missile struct {
			TurnRate    float64 `json:"turnRate"`
			SeekRange   float64 `json:"seekRange"`
			BlastRadius float64 `json:"blastRadius"`
			BlastShare  float64 `json:"blastShare"` // damage to drones near the one it hits
			ReloadSec   float64 `json:"reloadSec"`  // to rebuild one missile
			RankShare   float64 `json:"rankShare"`  // of its damage, when weapons are ranked
		} `json:"missile"`
		DroneStrafeShare float64 `json:"droneStrafeShare"`
		// Heavy ships
		Heavy struct {
			TurnEase     float64 `json:"turnEase"`     // how early a turn slows down
			SpinUp       float64 `json:"spinUp"`       // radians a second, each second, until it turns at full rate
			Push         float64 `json:"push"`         // share of the speed it gains in a second
			GunTurn      float64 `json:"gunTurn"`      // radians a second
			GunAlign     float64 `json:"gunAlign"`     // guns this close to their aim fire
			SmallRadius  float64 `json:"smallRadius"`  // drones below this get under the guns
			SmallShare   float64 `json:"smallShare"`   // and take this share of the damage
			SiegeShare   float64 `json:"siegeShare"`   // things that cannot move take this much of it
			DefenceRange float64 `json:"defenceRange"` // of point defence, from the hull
			BraceSec     float64 `json:"braceSec"`
			BraceWaitSec float64 `json:"braceWaitSec"` // from the end of bracing until the next
			BraceShare   float64 `json:"braceShare"`   // of the damage that still counts
			UnpaidShare  float64 `json:"unpaidShare"`  // of speed, damage and recharge that a crew without wages gives
		} `json:"heavy"`
	} `json:"combat"`
	Structure struct {
		DockRadius         float64 `json:"dockRadius"`
		SalvageRefundShare float64 `json:"salvageRefundShare"`
		ShieldRegenShare   float64 `json:"shieldRegenShare"`
		TurretRange        float64 `json:"turretRange"`
	} `json:"structure"`
	Research struct {
		QueueSize      int     `json:"queueSize"`
		LabSpeed       float64 `json:"labSpeed"` // extra speed from each lab
		MaxLabs        int     `json:"maxLabs"`
		OrePerData     int     `json:"orePerData"` // units mined by hand for one industrial data
		DataPerChart   int     `json:"dataPerChart"`
		DataPerRelic   int     `json:"dataPerRelic"`
		HullPerFerrite float64 `json:"hullPerFerrite"`
		TuneCredits    int64   `json:"tuneCredits"`
		RelicSignals   int     `json:"relicSignals"` // systems a ping names before research
	} `json:"research"`
	// Digging is mining by hand. Amounts are in seconds of the ship's plain mining, so a better laser counts for both ways.
	Digging struct {
		PartSec    float64 `json:"partSec"`    // dug before a core lies open
		CoreSec    float64 `json:"coreSec"`    // in the core
		HiddenCore float64 `json:"hiddenCore"` // how much more is in the core of a very rare ore
		Crack      struct {
			HoldMult    float64 `json:"holdMult"` // while the pilot aims, and on a bright spot
			VeinMult    float64 `json:"veinMult"`
			SpotReach   float64 `json:"spotReach"` // in radii of the asteroid
			HeatSec     float64 `json:"heatSec"`   // to overheat
			VeinHeatSec float64 `json:"veinHeatSec"`
			CoolSec     float64 `json:"coolSec"`
			CutSec      float64 `json:"cutSec"`
			RingFrom    float64 `json:"ringFrom"`
			RingAt      float64 `json:"ringAt"` // where a tap is right, and how far off it may be
			RingOff     float64 `json:"ringOff"`
			RingSpeed   float64 `json:"ringSpeed"`
			RingLate    float64 `json:"ringLate"` // seconds a tap may be under way
			MissShare   float64 `json:"missShare"`
		} `json:"crack"`
		Break struct {
			Share      float64 `json:"share"`  // how much less one asteroid breaks into, as pieces near the ship come in fast
			Rest       float64 `json:"rest"`   // what is left is broken along with a portion if it is at most this share of one
			ByHand     float64 `json:"byHand"` // how much faster the laser burns when the pilot aims it
			Near       float64 `json:"near"`   // from here the pilot has the helm
			Far        float64 `json:"far"`    // further out the work is over
			MaxSpeed   float64 `json:"maxSpeed"`
			Reach      float64 `json:"reach"`
			AimOff     float64 `json:"aimOff"` // radians
			BurnSec    float64 `json:"burnSec"`
			PieceSec   float64 `json:"pieceSec"`
			Pieces     int     `json:"pieces"`
			Bits       int     `json:"bits"` // from each piece
			PieceSpeed float64 `json:"pieceSpeed"`
			BitSpeed   float64 `json:"bitSpeed"`
			CoreSpeed  float64 `json:"coreSpeed"`
			BitSec     float64 `json:"bitSec"`
			PullRange  float64 `json:"pullRange"`
			Pull       float64 `json:"pull"`
			Scoop      float64 `json:"scoop"`
		} `json:"break"`
	} `json:"digging"`
	// DeepVeins are the veins of hidden ores.
	DeepVeins struct {
		MineShare     float64 `json:"mineShare"`  // of the usual mining speed
		AmbushMult    float64 `json:"ambushMult"` // how much faster the ambush risk rises
		NebulaMult    float64 `json:"nebulaMult"` // how much likelier Voidglass is inside nebulae
		BlackHoleMult float64 `json:"blackHoleMult"`
		BlackHoleLY   float64 `json:"blackHoleLY"` // and Chronite this close to a black hole
		MoveDays      int64   `json:"moveDays"`    // after which Neutronium is elsewhere
		PingShare     float64 `json:"pingShare"`   // of the ping range, before Anomaly Mapping
		CircleShare   float64 `json:"circleShare"` // of the distance: how vague a reading is
		MinCircleLY   float64 `json:"minCircleLY"`
		// AtLeast is how many systems with an ore a Meridian with a tier III drive can reach, while
		// staying within a hazard level and a distance from Cradle. The first ones it needs come first.
		AtLeast []struct {
			Ore      ResourceID `json:"ore"`
			Systems  int        `json:"systems"`
			Hazard   int        `json:"hazard"`
			WithinLY float64    `json:"withinLY"`
		} `json:"atLeast"`
	} `json:"deepVeins"`
	// Wing is for pilots who fly together.
	Wing struct {
		Most        int     `json:"most"`        // pilots in one
		AwaySec     float64 `json:"awaySec"`     // offline, after which a pilot is no longer in it
		LeadAwaySec float64 `json:"leadAwaySec"` // the same for the lead
		AskSec      float64 `json:"askSec"`      // that a question waits for an answer
		AskAgainSec float64 `json:"askAgainSec"` // that a "no" holds
		FollowSec   float64 `json:"followSec"`   // the least that a follower's drive charges, so that they can still cancel
		FollowToll  int64   `json:"followToll"`  // the most a jump may cost in tolls for somebody who only follows
		LeastShare  float64 `json:"leastShare"`  // of the damage that earns a reward alone, for those whose wing did the rest
		CallSec     float64 `json:"callSec"`     // that a call shows
		TargetSec   float64 `json:"targetSec"`   // the same for what somebody pointed at
		PastChatSec float64 `json:"pastChatSec"` // that pilots can still read and report the chat of a wing they left
	} `json:"wing"`
	Insurance struct {
		PayShare   float64 `json:"payShare"`   // of the value of the ship
		ClaimHours float64 `json:"claimHours"` // between payouts
	} `json:"insurance"`
	Production struct {
		FeeShare       float64 `json:"feeShare"`       // of the value of everything a job makes on the way
		CradleTimeMult float64 `json:"cradleTimeMult"` // Cradle is slower than a station's own tiles
		LineSize       int     `json:"lineSize"`       // jobs a player can have at one place
		MaxBatch       int     `json:"maxBatch"`
	} `json:"production"`
}

var (
	resourceList = mustLoad[[]ResourceDef]("resources.json")
	ships        = mustLoad[shipData]("ships.json")
	tileList     = mustLoad[[]GridTileDef]("stations.json")
	researchList = mustLoad[[]ResearchDef]("research.json")
	recipeList   = mustLoad[[]RecipeDef]("recipes.json")

	Rules = mustLoad[GameRules]("rules.json")

	Resources         = index(resourceList, func(d ResourceDef) ResourceID { return d.ID })
	Hulls             = index(ships.Hulls, func(d HullDef) HullID { return d.ID })
	Modules           = index(ships.Modules, func(d ModuleDef) string { return d.ID })
	InsurancePolicies = index(ships.Insurance, func(d InsurancePolicyDef) InsuranceTierID { return d.ID })
	FleetShipDefs     = index(ships.FleetShips, func(d FleetShipDef) AutomatedShipRole { return d.Role })
	GridTiles         = index(tileList, func(d GridTileDef) GridTileType { return d.Type })
	Tunings           = index(ships.Tunings, func(d TuningDef) string { return d.ID })
	ResearchTree      = index(researchList, func(d ResearchDef) ResearchID { return d.ID })

	Recipes = index(recipeList, func(d RecipeDef) ResourceID { return d.Makes })

	// crateValues is what the goods in each module or hull that can be made are worth.
	crateValues = func() map[string]int64 {
		out := map[string]int64{}
		for _, r := range Resources {
			if r.Unpacks != "" {
				out[r.Unpacks] = r.BasePrice
			}
		}
		for id, h := range Hulls {
			if h.Yard != nil {
				for rid, n := range h.Yard.Goods {
					out[string(id)] += Resources[rid].BasePrice * int64(n)
				}
			}
		}
		return out
	}()

	// ModuleOrder is the order of ships.json.
	ModuleOrder = func() []string {
		out := make([]string, len(ships.Modules))
		for i, m := range ships.Modules {
			out[i] = m.ID
		}
		return out
	}()

	// TuningSlots are the slots in the order of ships.json, so results never depend on map order.
	TuningSlots = func() []string {
		var out []string
		for _, t := range ships.Tunings {
			if !slices.Contains(out, t.Slot) {
				out = append(out, t.Slot)
			}
		}
		return out
	}()

	// ResourceOrder is the order of resources.json.
	ResourceOrder = func() []ResourceID {
		out := make([]ResourceID, len(resourceList))
		for i, r := range resourceList {
			out[i] = r.ID
		}
		return out
	}()
)

// TradedOrder is ResourceOrder without what the exchange does not trade.
var TradedOrder = slices.DeleteFunc(slices.Clone(ResourceOrder), func(id ResourceID) bool { return Resources[id].Made() })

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
	for _, id := range []ResourceID{ResourceFerrite, ResourceSilicate, ResourceDeuterium, ResourceHelion3, ResourceAetherite, ResourceRelic, ResourceData, ResourceDataIndustrial, ResourceDataCombat, ResourceDataPrecursor, ResourceHiveCore, ResourceBiosample, ResourceCarbon, ResourceTitanite, ResourceVoidglass, ResourceChronite, ResourceNeutronium} {
		if _, ok := Resources[id]; !ok {
			return fmt.Errorf("resource %q is missing", id)
		}
	}
	h := Rules.Haul
	if h.Load <= 0 || h.Credits <= 0 || h.OpenDays <= 0 || h.Hours <= 0 || h.FarHours < h.Hours || h.AtOnceUnproven <= 0 || h.AtOnce < h.AtOnceUnproven || h.Colonies.Jobs <= 0 || len(h.Colonies.Goods) == 0 {
		return fmt.Errorf("haul jobs need pay, times, a number at once and goods")
	}
	for _, id := range h.Colonies.Goods {
		if _, ok := Resources[id]; !ok {
			return fmt.Errorf("colonies want unknown goods %q moved", id)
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
		if r.Group == "ore" && (r.Vein[0] <= 0 || r.FarVein[0] <= 0 || r.Vein[1] < r.Vein[0] || r.FarVein[1] < r.FarVein[0] || r.Spread[RingFarReaches] <= 0) {
			return fmt.Errorf("ore %q needs vein sizes and a spread", id)
		}
		if !slices.Contains([]string{"ore", "refined", "component", "gear", "supply", "other"}, r.Group) || (len(r.MineableIn) > 0 || r.Hidden) != (r.Group == "ore") || r.Hidden && (len(r.MineableIn) > 0 || r.RefillHours <= 0) {
			return fmt.Errorf("resource %q is in the wrong group", id)
		}
		if r.Made() {
			continue
		}
		if p := Rules.Market.ExchangeBuys[id]; p <= 0 || p >= Rules.Market.ExchangeSells {
			return fmt.Errorf("the exchange must buy %q for less than it sells it for", id)
		}
		if _, ok := Rules.Colony.Demand.Weights[id]; !ok {
			return fmt.Errorf("resource %q has no colony demand weight", id)
		}
	}
	if b := Rules.Market.Balance; b.MinPercent > 100 || b.MaxPercent < 100 {
		return fmt.Errorf("the exchange's normal allowance must be within the range it can move in")
	}
	if m := Rules.Map; m.CellRadius < 1 || m.CellRadius > 7 || m.RelicChance[SecurityFrontier] <= 0 || m.RelicChance[SecurityDeepVoid] <= 0 {
		return fmt.Errorf("the map needs 1-7 rings and a relic chance for each zone that has derelicts")
	}
	for _, need := range Rules.DeepVeins.AtLeast {
		if !Resources[need.Ore].Hidden || need.Systems < 1 || need.WithinLY <= 0 || need.Hazard < 1 {
			return fmt.Errorf("the least number of veins of %q makes no sense", need.Ore)
		}
	}
	if g := Rules.Galaxy; g.CellLY <= 0 || len(g.CrossingsLY) != int(g.Arms) || len(Rules.Map.PlanetWeights) != 10 {
		return fmt.Errorf("the galaxy needs a crossing for each arm and a weight for 1 to 10 planets")
	}
	for _, ring := range []Ring{RingCore, RingFrontier, RingDeepVoid, RingOuterArms, RingFarReaches} {
		if Resources[ResourceDeuterium].Spread[ring] < 1 {
			return fmt.Errorf("every system needs deuterium, so that nobody is stranded")
		}
	}
	for _, zone := range securityZones {
		for id, r := range Resources {
			if r.Made() {
				continue
			}
			m := Rules.Market.Baselines[zone][id]
			if m < Rules.Market.MultiplierMin || m > Rules.Market.MultiplierMax {
				return fmt.Errorf("market baseline for %q in %s is missing or out of range", id, zone)
			}
		}
	}
	for zone := range Rules.Market.Baselines {
		if len(Rules.Market.Baselines[zone]) != len(TradedOrder) {
			return fmt.Errorf("market baselines for %s name an unknown resource", zone)
		}
	}
	for _, id := range []HullID{HullVesper, HullKestrel, HullAegis, HullMeridian, HullFreighter, HullHalberd, HullAuger, HullRampart, HullCaravan, HullMonolith, HullHaven, HullLeviathan} {
		if Hulls[id].MaxHull <= 0 || Hulls[id].FuelEfficiencyMult <= 0 {
			return fmt.Errorf("hull %q is missing or incomplete", id)
		}
		if h := Hulls[id]; h.Length <= 0 || h.HitRadius <= 0 || h.HitLine < 0 || h.HitLine+h.HitRadius > h.Length/2+1 || h.HitLine+h.HitRadius < h.Length/2-4 || h.BuiltInFuel < 0 || h.Pilots < 1 || h.Wing < 1 || h.ShieldMult <= 0 {
			return fmt.Errorf("hull %q has a bad length, outline, pilot count or shield", id)
		}
		if h := Hulls[id]; h.Heavy != (h.PointDefence > 0) || (h.GunAt != 0) != h.Heavy || (h.SpoolSec > 0) != h.Heavy || (h.Crew > 0) != h.Heavy || (h.WagePerHour > 0) != h.Heavy {
			return fmt.Errorf("hull %q needs guns ahead of its centre, point defence and a time to charge jumps if it is heavy, and only then", id)
		}
		if h := Hulls[id]; !h.Heavy && h.Mounts < 2 || h.Mounts < 1 || h.Bays < 1 { // what every ship had before there were slots
			return fmt.Errorf("hull %q needs at least 2 mounts and a bay", id)
		}
	}
	if len(Rules.Fitting.RepeatShares) == 0 || Rules.Fitting.RepeatShares[0] != 1 || len(Rules.Fitting.WeaponShares) == 0 || Rules.Fitting.WeaponShares[0] != 1 || Rules.Fitting.MaxShips < len(Hulls) || Rules.Fitting.MaxBuilds < 1 || Rules.Fitting.MaxBuildName < 1 {
		return fmt.Errorf("the fitting rules are incomplete")
	}
	for _, slot := range SlotOrder {
		if _, ok := Modules[string(slot)+"_t1"]; !ok {
			return fmt.Errorf("slot %q has no starter module", slot)
		}
	}
	for _, slot := range []ModuleSlot{SlotHold, SlotArmour, SlotBooster, SlotThrusters} {
		for tier := 1; tier <= 3; tier++ {
			m := Modules[fmt.Sprintf("%s_t%d", slot, tier)]
			if m.Slot != slot || m.Cost <= 0 || m.CargoBonus+m.HullBonus+m.ShieldMax+m.SpeedBonus <= 0 {
				return fmt.Errorf("bay part %q of tier %d is missing or incomplete", slot, tier)
			}
		}
	}
	for _, id := range []string{"ward_t2", "ward_t3"} {
		if m := Modules[id]; m.Slot != SlotWard || m.HazardRating < 1 || !m.BuiltOnly {
			return fmt.Errorf("ward %q is missing or incomplete", id)
		}
	}
	weapons := map[string]bool{}
	for id, m := range Modules {
		if m.Heavy {
			if id != string(m.Slot)+"_h" && id != string(m.WeaponType)+"_h" || !m.BuiltOnly || m.Tier != 3 {
				return fmt.Errorf("heavy module %q must be named after its slot or weapon type, be of tier 3 and not be sold", id)
			}
		} else if id != fmt.Sprintf("%s_t%d", m.Slot, m.Tier) && id != fmt.Sprintf("%s_t%d", m.WeaponType, m.Tier) {
			return fmt.Errorf("module %q must be named after its slot or weapon type, and its tier", id)
		}
		if (m.Slot == SlotWeapon) != (m.WeaponType != "") || (m.WeaponType == WeaponMissiles) != (m.Magazine > 0) {
			return fmt.Errorf("module %q needs a weapon type if it is a weapon, and a magazine if it fires missiles", id)
		}
		if from := Modules[m.From]; (m.Tier > 3) != (m.From != "") || (m.From != "") != (m.Cores > 0) ||
			(m.From != "" && (from.Slot != m.Slot || from.WeaponType != m.WeaponType || from.Tier != m.Tier-1)) {
			return fmt.Errorf("module %q above tier 3 needs Hive cores and the module it is made from", id)
		}
		if m.Slot == SlotWeapon {
			if m.WeaponDps <= 0 || m.WeaponRange <= 0 || m.WeaponFireInterval <= 0 {
				return fmt.Errorf("weapon %q is incomplete", id)
			}
			weapons[fmt.Sprintf("%s %d", m.WeaponType, m.Tier)] = true
		}
	}
	for _, t := range WeaponTypes {
		c := Rules.Combat
		if c.HeatPerSec[t] <= 0 || c.ShieldMult[t] <= 0 || c.HullMult[t] <= 0 || c.Pierce[t] <= 0 || c.Pierce[t] > 1 || (t != WeaponLance && c.ShotSpeed[t] <= 0) {
			return fmt.Errorf("combat rules for %q are incomplete", t)
		}
		for tier := 1; tier <= 3; tier++ {
			if !weapons[fmt.Sprintf("%s %d", t, tier)] {
				return fmt.Errorf("there is no tier %d %s", tier, t)
			}
		}
	}
	for _, id := range []InsuranceTierID{InsuranceNone, InsuranceNearGulf, InsuranceDeepFrontier, InsuranceUnchartedVoid, InsuranceOuterArms, InsuranceFarReaches} {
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
	for _, id := range []GridTileType{TileCore, TileReactor, TileRelay, TileVault, TileMarket, TileShield, TileTurret, TileShipyard, TileLab, TileRefinery, TileAssembly, TileDryDock, TileSlip} {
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
	for _, id := range []ResearchID{ResearchOutpostAutomation, ResearchJumpRelayTech, ResearchFleetAI, ResearchColonyHabitats, ResearchDeepRefining, ResearchPrecursorOverdrive,
		ResearchPatrolEscorts, ResearchAutomatedFreight, ResearchFieldRepairs, ResearchSurveyProbes, ResearchAnomalyMapping, ResearchDeepWards} {
		if _, ok := ResearchTree[id]; !ok {
			return fmt.Errorf("research %q is missing", id)
		}
	}
	if err := validateResearch(ResearchTree); err != nil {
		return err
	}
	if err := validateRecipes(); err != nil {
		return err
	}
	if err := validateTunings(); err != nil {
		return err
	}
	for _, track := range []OutpostUpgradeTrack{UpgradeExtractor, UpgradeRefinery, UpgradeDefense} {
		if u := Rules.Outpost.Upgrades[track]; u.MaxLevel <= u.StartLevel || u.BaseCredits <= 0 {
			return fmt.Errorf("outpost upgrade %q is missing or incomplete", track)
		}
	}
	if err := validatePlanets(); err != nil {
		return err
	}
	if err := validateMonuments(); err != nil {
		return err
	}
	if err := validatePorts(); err != nil {
		return err
	}
	if err := validateProjects(); err != nil {
		return err
	}
	if err := validateExpeditions(); err != nil {
		return err
	}
	if err := validateBuildings(); err != nil {
		return err
	}
	if err := validateDrones(); err != nil {
		return err
	}
	if err := validateNPCs(); err != nil {
		return err
	}
	if err := validateColonies(); err != nil {
		return err
	}
	if err := validateSky(); err != nil {
		return fmt.Errorf("sky: %w", err)
	}
	if err := validatePeople(); err != nil {
		return err
	}
	if err := validateGovernors(); err != nil {
		return err
	}
	if err := validateEncounters(); err != nil {
		return err
	}
	return requireNonZero(Rules)
}

// multipliers and bonuses are every effect research can have. Effect and Bonus read them.
var (
	multipliers = []string{"heavySpool", "mining", "jumpRange", "scanRange", "weapon", "damageTaken", "output", "buildCost", "warehouse", "droneSight", "roverStrain", "haulTime", "administration", "raidStrength", "raidWarning"}
	bonuses     = []string{"hangarRepair", "fleetSlots", "scanPasses", "marketOrders", "relicSignals", "landerSlots", "crewRoster", "crewCamps", "cargoSaved", "defencePoints"}
	tuningStats = []string{"jumpRange", "fuelPerLY", "maxShield", "shieldRegen", "miningYield", "miningRange", "weaponDps", "weaponRange",
		"shieldDamage", "hullDamage", "cargo", "maxHull", "maxSpeed"}
	researchBranches = []string{"industry", "shipwright", "exploration", "defence", "planetary", "commerce"}
)

func validateResearch(tree map[ResearchID]ResearchDef) error {
	for id, def := range tree {
		if def.Name == "" || def.Tier < 1 || def.CostCredits <= 0 || def.Seconds <= 0 || len(def.Data) == 0 || !slices.Contains(researchBranches, def.Branch) {
			return fmt.Errorf("research %q needs a name, branch, tier, price, time and data", id)
		}
		for rid, n := range def.Data {
			if _, ok := Resources[rid]; !ok || n <= 0 {
				return fmt.Errorf("research %q has a bad data cost in %q", id, rid)
			}
		}
		for key, v := range def.Effects {
			if v <= 0 || !(slices.Contains(multipliers, key) || slices.Contains(bonuses, key) && v == math.Trunc(v)) {
				return fmt.Errorf("research %q has a bad effect %q", id, key)
			}
		}
		for _, need := range def.Requires {
			if other, ok := tree[need]; !ok {
				return fmt.Errorf("research %q depends on unknown research %q", id, need)
			} else if other.Tier > def.Tier || requires(tree, need, id, 0) {
				return fmt.Errorf("research %q depends on itself or on a higher tier through %q", id, need)
			}
		}
	}
	return nil
}

func requires(tree map[ResearchID]ResearchDef, id, target ResearchID, depth int) bool {
	if depth > len(tree) {
		return true
	}
	return slices.ContainsFunc(tree[id].Requires, func(need ResearchID) bool {
		return need == target || requires(tree, need, target, depth+1)
	})
}

func validateTunings() error {
	for id, t := range Tunings {
		if _, ok := ResearchTree[t.Requires]; !ok || t.Slot == "" || t.Name == "" || len(t.Effects) == 0 {
			return fmt.Errorf("tuning %q needs a slot, a name, effects and known research", id)
		}
		for key, v := range t.Effects {
			if v <= 0 || !slices.Contains(tuningStats, key) {
				return fmt.Errorf("tuning %q has a bad effect %q", id, key)
			}
		}
	}
	return nil
}

// requireNonZero catches rules left out of the file. Maps are checked above, where zero can be valid.
func requireNonZero(rules any) error {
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
