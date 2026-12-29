import research from '../../server/internal/catalog/data/research.json';
import ships from '../../server/internal/catalog/data/ships.json';
import stations from '../../server/internal/catalog/data/stations.json';
import { PLANET_RULES } from './planets';
import { RULES } from './rules';
import type {
  AutomatedShipDef,
  AutomatedShipRole,
  GridTileDef,
  GridTileType,
  OutpostUpgradeTrack,
  ResearchDef,
  ResearchId,
  SecurityZone,
} from './types';

export const GRID_SIZE = 5;
export const GRID_CENTER = 2; // (2, 2) is the required structural Core Hub anchor
export const STRUCTURE_DOCK_RADIUS = RULES.structure.dockRadius;

export const GRID_TILE_LIST = stations as GridTileDef[];
export const GRID_TILES = Object.fromEntries(GRID_TILE_LIST.map((t) => [t.type, t])) as Record<GridTileType, GridTileDef>;

export const RESEARCH_LIST = research as ResearchDef[];
export const RESEARCH_TREE = Object.fromEntries(RESEARCH_LIST.map((r) => [r.id, r])) as Record<ResearchId, ResearchDef>;

export const FLEET_SHIP_DEFS = Object.fromEntries(ships.fleetShips.map((d) => [d.role, d])) as Record<
  AutomatedShipRole,
  AutomatedShipDef
>;

/** The project that allows each kind of AI ship. */
export const FLEET_RESEARCH: Record<AutomatedShipRole, ResearchId> = {
  miner: 'fleet_ai',
  hauler: 'automated_freight',
  escort: 'patrol_escorts',
};

export function getOutpostDeployCost(security: SecurityZone): number {
  const { deployCredits, deployFrontierMult } = RULES.outpost;
  return security === 'CORE' ? deployCredits : Math.round(deployCredits * deployFrontierMult);
}

export function getOutpostUpgradeMaxLevel(upgrade: OutpostUpgradeTrack): number {
  return RULES.outpost.upgrades[upgrade].maxLevel;
}

/** Credit cost to upgrade an outpost/colony track from currentLevel to currentLevel + 1. */
export function getOutpostUpgradeCost(upgrade: OutpostUpgradeTrack, currentLevel: number, buildPercent = 100, costMult = 1): number {
  const { startLevel, baseCredits } = RULES.outpost.upgrades[upgrade];
  const { upgradeCostGrowth, upgradeCostRounding } = RULES.outpost;
  const step = Math.max(0, currentLevel - startLevel);
  return Math.round((baseCredits * Math.pow(upgradeCostGrowth, step) * buildPercent * costMult) / 100 / upgradeCostRounding) * upgradeCostRounding;
}

/** Default starter 5x5 station template: Core + 1 Fusion Reactor. */
export function createStarterStationGrid(): Record<string, GridTileType> {
  return {
    '2,2': 'core',
    '2,1': 'reactor',
  };
}

/** Quick preset template for a Jump Relay Citadel: Core + 2 Reactors + Relay + Shield. */
export function createJumpRelayPresetGrid(): Record<string, GridTileType> {
  return {
    '2,2': 'core',
    '2,1': 'reactor',
    '2,3': 'reactor',
    '3,2': 'relay',
    '1,2': 'shield',
  };
}

/** Founding a colony costs more where building is hard. */
export function getSettlementCost(buildPercent: number, costMult = 1): number {
  return Math.round((RULES.colony.evolveCredits * buildPercent * costMult) / 100);
}

export function getColonyLimit(research: readonly ResearchId[]): number {
  return RESEARCH_LIST.reduce((n, r) => n + (research.includes(r.id) ? (r.effects?.colonySlots ?? 0) : 0), PLANET_RULES.colony.baseLimit);
}
