package modular

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
)

const (
	StorageResizeEpsilon = 1e-9
	BlueprintHashVersion = "v1"
)

var (
	ErrInvalidStorageValue = errors.New("modular: storage value must be finite and non-negative")
	ErrStorageShrink       = errors.New("modular: stored volume exceeds new storage capacity")
)

type StructureValidation struct {
	Valid            bool                       `json:"valid"`
	Errors           []string                   `json:"errors"`
	DisconnectedKeys []string                   `json:"disconnectedKeys,omitempty"`
	TileCount        int                        `json:"tileCount"`
	PowerGenerated   int                        `json:"powerGenerated"`
	PowerDraw        int                        `json:"powerDraw"`
	NetPower         int                        `json:"netPower"`
	HasJumpRelay     bool                       `json:"hasJumpRelay"`
	HasMarket        bool                       `json:"hasMarket"`
	HasShipyard      bool                       `json:"hasShipyard"`
	StorageCapacity  float64                    `json:"storageCapacity"`
	MaxShield        float64                    `json:"maxShield"`
	TurretDPS        float64                    `json:"turretDps"`
	TotalCreditCost  int64                      `json:"totalCreditCost"`
	TotalOreCost     map[catalog.ResourceID]int `json:"totalOreCost"`
}

func GridKey(gx, gy int) string {
	return fmt.Sprintf("%d,%d", gx, gy)
}

func ParseGridKey(key string) (int, int, bool) {
	if len(key) != 3 || key[1] != ',' {
		return 0, 0, false
	}
	if key[0] < '0' || key[0] > '4' || key[2] < '0' || key[2] > '4' {
		return 0, 0, false
	}
	gx := int(key[0] - '0')
	gy := int(key[2] - '0')
	if gx < 0 || gx >= catalog.GridSize || gy < 0 || gy >= catalog.GridSize {
		return 0, 0, false
	}
	return gx, gy, true
}

func ValidateModularGrid(
	grid map[string]catalog.GridTileType,
	unlockedResearch map[catalog.ResearchID]bool,
) StructureValidation {
	res := StructureValidation{
		Errors:           make([]string, 0),
		DisconnectedKeys: make([]string, 0),
		TotalOreCost:     make(map[catalog.ResourceID]int),
	}
	centerKey := GridKey(catalog.GridCenter, catalog.GridCenter)
	if grid[centerKey] != catalog.TileCore {
		res.Errors = append(res.Errors, "Center tile (2,2) must contain the Station Core Hub.")
	}

	rawKeys := make([]string, 0, len(grid))
	for k := range grid {
		rawKeys = append(rawKeys, k)
	}
	sort.Strings(rawKeys)

	validGrid := make(map[string]catalog.GridTileType, len(rawKeys))
	counts := make(map[catalog.GridTileType]int)
	reportedCap := make(map[catalog.GridTileType]bool)
	reportedResearch := make(map[catalog.GridTileType]bool)

	for _, key := range rawKeys {
		if _, _, ok := ParseGridKey(key); !ok {
			res.Errors = append(res.Errors, fmt.Sprintf("Invalid grid coordinate %q (must match 0..4,0..4).", key))
			continue
		}
		tileType := grid[key]
		def, exists := catalog.GridTiles[tileType]
		if !exists {
			res.Errors = append(res.Errors, fmt.Sprintf("Unknown module type %q at %s.", tileType, key))
			continue
		}
		validGrid[key] = tileType
		counts[tileType]++

		if def.MaxPerStructure > 0 && counts[tileType] > def.MaxPerStructure && !reportedCap[tileType] {
			reportedCap[tileType] = true
			res.Errors = append(res.Errors, fmt.Sprintf("Max %d %s per structure.", def.MaxPerStructure, def.Name))
		}
		if def.RequiresResearch != "" && !unlockedResearch[def.RequiresResearch] && !reportedResearch[tileType] {
			reportedResearch[tileType] = true
			res.Errors = append(res.Errors, fmt.Sprintf("%s requires researching blueprint %q.", def.Name, def.RequiresResearch))
		}

		if def.PowerDelta >= 0 {
			res.PowerGenerated += def.PowerDelta
		} else {
			res.PowerDraw += -def.PowerDelta
		}
		res.StorageCapacity += def.StorageBonus
		res.MaxShield += def.ShieldBonus
		res.TurretDPS += def.TurretDPS
		res.TotalCreditCost += def.CostCredits
		for rid, amt := range def.CostOre {
			if amt > 0 {
				res.TotalOreCost[rid] += amt
			}
		}
		switch tileType {
		case catalog.TileRelay:
			res.HasJumpRelay = true
		case catalog.TileMarket:
			res.HasMarket = true
		case catalog.TileShipyard:
			res.HasShipyard = true
		}
	}

	res.TileCount = len(validGrid)

	if validGrid[centerKey] == catalog.TileCore {
		visited := map[string]bool{centerKey: true}
		queue := [][2]int{{catalog.GridCenter, catalog.GridCenter}}
		dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, d := range dirs {
				nx, ny := cur[0]+d[0], cur[1]+d[1]
				if nx < 0 || nx >= catalog.GridSize || ny < 0 || ny >= catalog.GridSize {
					continue
				}
				nk := GridKey(nx, ny)
				if _, ok := validGrid[nk]; ok && !visited[nk] {
					visited[nk] = true
					queue = append(queue, [2]int{nx, ny})
				}
			}
		}
		for _, k := range rawKeys {
			if _, inValid := validGrid[k]; inValid && !visited[k] {
				res.DisconnectedKeys = append(res.DisconnectedKeys, k)
			}
		}
		if len(res.DisconnectedKeys) > 0 {
			res.Errors = append(res.Errors, fmt.Sprintf("All modules must be structurally connected to the center Core Hub (disconnected: %s).", strings.Join(res.DisconnectedKeys, ", ")))
		}
	}

	res.NetPower = res.PowerGenerated - res.PowerDraw
	if res.NetPower < 0 {
		res.Errors = append(res.Errors, fmt.Sprintf("Power deficit (%d PWR) — add a Fusion Reactor.", res.NetPower))
	}

	res.Valid = len(res.Errors) == 0
	return res
}

func ComputeGridUpgradeDeltaCost(
	oldGrid map[string]catalog.GridTileType,
	newGrid map[string]catalog.GridTileType,
) (int64, map[catalog.ResourceID]int) {
	oldCounts := make(map[catalog.GridTileType]int)
	newCounts := make(map[catalog.GridTileType]int)
	for k, t := range oldGrid {
		if _, _, ok := ParseGridKey(k); ok {
			if _, exists := catalog.GridTiles[t]; exists {
				oldCounts[t]++
			}
		}
	}
	for k, t := range newGrid {
		if _, _, ok := ParseGridKey(k); ok {
			if _, exists := catalog.GridTiles[t]; exists {
				newCounts[t]++
			}
		}
	}

	var credits int64
	ore := make(map[catalog.ResourceID]int)
	for t, nc := range newCounts {
		added := nc - oldCounts[t]
		if added <= 0 {
			continue
		}
		def := catalog.GridTiles[t]
		credits += def.CostCredits * int64(added)
		for rid, amt := range def.CostOre {
			if amt > 0 {
				ore[rid] += amt * added
			}
		}
	}
	return credits, ore
}

// ComputeStructureSalvageRefund returns the salvage refund (rounded credits, floored ore) for decommissioning a modular station.
func ComputeStructureSalvageRefund(grid map[string]catalog.GridTileType) (int64, map[catalog.ResourceID]int) {
	var totalCredits int64
	totalOre := make(map[catalog.ResourceID]int)
	for k, t := range grid {
		if _, _, ok := ParseGridKey(k); !ok {
			continue
		}
		def, exists := catalog.GridTiles[t]
		if !exists {
			continue
		}
		totalCredits += def.CostCredits
		for rid, amt := range def.CostOre {
			if amt > 0 {
				totalOre[rid] += amt
			}
		}
	}
	ore := make(map[catalog.ResourceID]int)
	for rid, amt := range totalOre {
		back := int(math.Floor(float64(amt) * catalog.Rules.Structure.SalvageRefundShare))
		if back > 0 {
			ore[rid] = back
		}
	}
	return int64(math.Round(float64(totalCredits) * catalog.Rules.Structure.SalvageRefundShare)), ore
}

func ValidateStorageResize(currentStoredVolume, newStorageCapacity float64) error {
	if math.IsNaN(currentStoredVolume) || math.IsInf(currentStoredVolume, 0) || currentStoredVolume < 0 ||
		math.IsNaN(newStorageCapacity) || math.IsInf(newStorageCapacity, 0) || newStorageCapacity < 0 {
		return ErrInvalidStorageValue
	}
	if newStorageCapacity+StorageResizeEpsilon < currentStoredVolume {
		return ErrStorageShrink
	}
	return nil
}

func ComputeStorageVolume(storage map[catalog.ResourceID]int) float64 {
	vol := 0.0
	for rid, qty := range storage {
		if qty <= 0 {
			continue
		}
		if def, ok := catalog.Resources[rid]; ok {
			vol += float64(qty) * def.VolumePerUnit
		}
	}
	return math.Round(vol*10) / 10
}

// HashBlueprintGrid computes a deterministic SHA-256 content ID for a valid 5x5 grid blueprint.
func HashBlueprintGrid(grid map[string]catalog.GridTileType) string {
	keys := make([]string, 0, len(grid))
	for k := range grid {
		if _, _, ok := ParseGridKey(k); ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(BlueprintHashVersion)
	b.WriteByte('|')
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(string(grid[k]))
		b.WriteByte(';')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:16])
}
