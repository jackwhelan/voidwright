package catalog

import (
	"math"
	"slices"
)

const (
	GridSize         = 5
	GridCenter       = 2
	CoreHomeSystemID = "core-0"
	DefaultWorldSeed = uint32(42077)
)

// SlotOrder lists the kinds that have a starter module.
var SlotOrder = []ModuleSlot{
	SlotDrive, SlotTank, SlotScanner, SlotShield, SlotMining, SlotWeapon,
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
	if m < Rules.Market.MultiplierMin {
		return Rules.Market.MultiplierMin
	}
	if m > Rules.Market.MultiplierMax {
		return Rules.Market.MultiplierMax
	}
	return m
}

func IsResourceMineableInSecurity(resID ResourceID, sec SecurityZone) bool {
	return slices.Contains(Resources[resID].MineableIn, sec)
}

func OutpostDeployCost(sec SecurityZone) int64 {
	if sec == SecurityCore {
		return Rules.Outpost.DeployCredits
	}
	return int64(math.Round(float64(Rules.Outpost.DeployCredits) * Rules.Outpost.DeployFrontierMult))
}

// OutpostUpgradeMaxLevel returns 0 for an unknown track.
func OutpostUpgradeMaxLevel(track OutpostUpgradeTrack) int {
	return Rules.Outpost.Upgrades[track].MaxLevel
}

// OutpostUpgradeCost is the price of going from currentLevel to the next.
func OutpostUpgradeCost(track OutpostUpgradeTrack, currentLevel, buildPercent int, costMult float64) int64 {
	u, r := Rules.Outpost.Upgrades[track], Rules.Outpost
	step := math.Max(0, float64(currentLevel-u.StartLevel))
	return int64(math.Round(u.BaseCredits*math.Pow(r.UpgradeCostGrowth, step)*float64(buildPercent)*costMult/100/r.UpgradeCostRounding) * r.UpgradeCostRounding)
}

func ComputeJumpDurationSec(distanceLY float64, isGulfCrossing bool, relayLinked bool) int {
	r := Rules.Travel
	raw := r.DurationBaseSec + r.DurationPerLY*math.Pow(math.Max(0, math.Min(distanceLY, r.SteadyFromLY)), r.DurationExponent) +
		r.SteadySecPerLY*math.Max(0, distanceLY-r.SteadyFromLY)
	if isGulfCrossing {
		raw += r.GulfExtraSec
	}
	base := max(r.MinDurationSec, int(math.Round(raw)))
	if relayLinked {
		return max(r.RelayMinDurationSec, int(math.Round(float64(base)*r.RelayDurationMult)))
	}
	return base
}

// JumpFuelCost is the fuel one jump burns, in whole units.
func JumpFuelCost(distanceLY, fuelPerLY float64, isGulfCrossing, relayLinked bool) int {
	r := Rules.Travel
	mult := r.LocalFuelMult
	if isGulfCrossing {
		mult = r.GulfFuelMult
	}
	cost := int(math.Ceil(distanceLY * fuelPerLY * mult))
	if relayLinked {
		return max(1, int(math.Ceil(float64(cost)*r.RelayFuelMult)))
	}
	return cost
}

// Effect multiplies together what finished research does to one thing.
func Effect(done []ResearchID, key string) float64 {
	m := 1.0
	for _, id := range done {
		if v, ok := ResearchTree[id].Effects[key]; ok {
			m *= v
		}
	}
	return m
}

// Bonus adds up what finished research allows more of.
func Bonus(done []ResearchID, key string) int {
	n := 0
	for _, id := range done {
		n += int(ResearchTree[id].Effects[key])
	}
	return n
}
