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
export const STRUCTURE_DOCK_RADIUS = 88;

export const GRID_TILES: Record<GridTileType, GridTileDef> = {
  core: {
    type: 'core',
    name: 'Station Core Hub',
    short: 'CORE',
    color: '#4cc9c0',
    costCredits: 1800,
    costOre: { ferrite: 20 },
    powerDelta: 2,
    storageBonus: 120,
    shieldBonus: 200,
    maxPerStructure: 1,
    description: 'Central structural anchor (+2 Power, 120 m³ vault, docking collar).',
  },
  reactor: {
    type: 'reactor',
    name: 'Fusion Reactor',
    short: 'PWR',
    color: '#e5a445',
    costCredits: 900,
    costOre: { silicate: 8 },
    powerDelta: 4,
    description: 'Generates +4 Power to drive Jump Apertures, turrets, and shipyards.',
  },
  relay: {
    type: 'relay',
    name: 'Jump Relay Aperture',
    short: 'RLY',
    color: '#5de0d6',
    costCredits: 3200,
    costOre: { silicate: 15, deuterium: 10 },
    powerDelta: -3,
    requiresResearch: 'jump_relay_tech',
    maxPerStructure: 1,
    description: 'Links this star across Void Gulfs to your Relay Network (-65% jump fuel, -70% transit time).',
  },
  vault: {
    type: 'vault',
    name: 'Orbital Cargo Vault',
    short: 'VLT',
    color: '#9bb3cc',
    costCredits: 650,
    costOre: { ferrite: 16 },
    powerDelta: -1,
    storageBonus: 220,
    description: 'Adds +220 m³ orbital storage capacity for haulers and outpost depots.',
  },
  market: {
    type: 'market',
    name: 'Trade Exchange Core',
    short: 'MKT',
    color: '#5bbd86',
    costCredits: 1600,
    costOre: { silicate: 10 },
    powerDelta: -2,
    maxPerStructure: 1,
    description: 'Enables docking, hull refits, and localized dynamic commodity trading in this system.',
  },
  shield: {
    type: 'shield',
    name: 'Aegis Shield Pylon',
    short: 'SHD',
    color: '#6ec4c7',
    costCredits: 1100,
    costOre: { silicate: 12 },
    powerDelta: -2,
    shieldBonus: 280,
    description: 'Reinforces orbital station integrity with +280 shield capacity.',
  },
  turret: {
    type: 'turret',
    name: 'Defense Turret Array',
    short: 'TUR',
    color: '#e05a4f',
    costCredits: 1350,
    costOre: { ferrite: 14 },
    powerDelta: -2,
    turretDps: 28,
    description: 'Automated orbital defense battery (+28 DPS against rogue drones in range).',
  },
  shipyard: {
    type: 'shipyard',
    name: 'Automated Shipyard Bay',
    short: 'SYD',
    color: '#f2cc8f',
    costCredits: 2600,
    costOre: { ferrite: 20, silicate: 12 },
    powerDelta: -3,
    requiresResearch: 'fleet_ai',
    maxPerStructure: 1,
    description: 'Unlocks commissioning AI Miners, Haulers & Escorts directly in this system.',
  },
};

export const GRID_TILE_LIST: GridTileDef[] = Object.values(GRID_TILES);

export const RESEARCH_TREE: Record<ResearchId, ResearchDef> = {
  outpost_automation: {
    id: 'outpost_automation',
    name: 'Automated Extraction Rigs',
    costCredits: 1200,
    costRelics: 0,
    summary: 'Unlocks deploying Automated Industrial Outposts on planetary bodies.',
    effectLabel: 'Unlocks Planetary Outposts',
  },
  jump_relay_tech: {
    id: 'jump_relay_tech',
    name: 'Phase-Fold Jump Relays',
    costCredits: 3200,
    costRelics: 1,
    prereq: 'outpost_automation',
    summary: 'Reverse-engineers a Precursor Relic to construct Jump Relay Apertures across Void Gulfs.',
    effectLabel: 'Unlocks Jump Relay Grid Tile (-65% fuel, -70% ETA)',
  },
  fleet_ai: {
    id: 'fleet_ai',
    name: 'Autonomous Fleet Cores',
    costCredits: 3800,
    costRelics: 1,
    prereq: 'outpost_automation',
    summary: 'Synthesizes autopilot nav-cores to manufacture AI Miners, AI Haulers, and AI Patrol Escorts.',
    effectLabel: 'Unlocks AI Miners, Haulers, Escorts & Shipyard Bay',
  },
  colony_habitats: {
    id: 'colony_habitats',
    name: 'Closed-Loop Colony Domes',
    costCredits: 4600,
    costRelics: 2,
    prereq: 'jump_relay_tech',
    summary: 'Evolves Core or Relay-linked Outposts into Living Colonies with growing population & tax credits.',
    effectLabel: 'Unlocks Living Colonies & Local Demand',
  },
  deep_refining: {
    id: 'deep_refining',
    name: 'Cryo-Catalytic Refining',
    costCredits: 5200,
    costRelics: 2,
    prereq: 'fleet_ai',
    summary: 'Boosts planetary outpost extraction & refinery output by +35% across your entire empire.',
    effectLabel: '+35% Outpost & AI Miner Output',
  },
  precursor_overdrive: {
    id: 'precursor_overdrive',
    name: 'Precursor Slipstream Matrix',
    costCredits: 9500,
    costRelics: 3,
    prereq: 'colony_habitats',
    summary: 'Integrates ancient telemetry crystals into your fleet for +20% jump range and +25% mining speed.',
    effectLabel: '+20% Jump Range & +25% Ship Mining',
  },
};

export const RESEARCH_LIST: ResearchDef[] = Object.values(RESEARCH_TREE);

export const FLEET_SHIP_DEFS: Record<AutomatedShipRole, AutomatedShipDef> = {
  miner: {
    role: 'miner',
    name: 'AI Auto-Miner',
    costCredits: 2600,
    cargoCapacity: 45,
    speed: 130,
    weaponDps: 0,
    weaponRange: 0,
    description: 'Autonomously mines eligible veins in an assigned system and deposits ore into local depots/vaults or sells at local hubs.',
  },
  hauler: {
    role: 'hauler',
    name: 'AI Freighter Hauler',
    costCredits: 3600,
    cargoCapacity: 90,
    speed: 115,
    weaponDps: 0,
    weaponRange: 0,
    description: 'Hauls stockpiled ore from Outposts and Orbital Vaults back to a home Exchange market automatically.',
  },
  escort: {
    role: 'escort',
    name: 'AI Patrol Escort',
    costCredits: 4200,
    cargoCapacity: 20,
    speed: 185,
    weaponDps: 24,
    weaponRange: 280,
    description: 'Autonomous combat escort that patrols an assigned system, engages rogue drones, and shields local operations.',
  },
};

export const OUTPOST_ECONOMY = {
  deployBaseCredits: 1600,
  deployFrontierMult: 1.45,
  upgradeExtractorBase: 1100,
  upgradeRefineryBase: 1400,
  upgradeDefenseBase: 1250,
  evolveColonyCredits: 3800,
  upgradeHabitatBase: 2200,
  maxExtractorLevel: 4,
  maxRefineryLevel: 3,
  maxDefenseLevel: 3,
  maxHabitatLevel: 4,
};

export function getOutpostDeployCost(security: SecurityZone): number {
  return security === 'CORE'
    ? OUTPOST_ECONOMY.deployBaseCredits
    : Math.round(OUTPOST_ECONOMY.deployBaseCredits * OUTPOST_ECONOMY.deployFrontierMult);
}

export function getOutpostUpgradeMaxLevel(upgrade: OutpostUpgradeTrack): number {
  switch (upgrade) {
    case 'extractor':
      return OUTPOST_ECONOMY.maxExtractorLevel;
    case 'refinery':
      return OUTPOST_ECONOMY.maxRefineryLevel;
    case 'defense':
      return OUTPOST_ECONOMY.maxDefenseLevel;
    case 'habitat':
      return OUTPOST_ECONOMY.maxHabitatLevel;
  }
}

/**
 * Computes scaled credit cost to upgrade an outpost/colony track from currentLevel to currentLevel + 1.
 * First upgrade on every track costs exact upgrade*Base; subsequent levels scale 1.6x (rounded to 50 cr).
 */
export function getOutpostUpgradeCost(upgrade: OutpostUpgradeTrack, currentLevel: number): number {
  let base: number;
  let step: number;
  switch (upgrade) {
    case 'extractor':
      base = OUTPOST_ECONOMY.upgradeExtractorBase;
      step = Math.max(0, currentLevel - 1);
      break;
    case 'refinery':
      base = OUTPOST_ECONOMY.upgradeRefineryBase;
      step = Math.max(0, currentLevel);
      break;
    case 'defense':
      base = OUTPOST_ECONOMY.upgradeDefenseBase;
      step = Math.max(0, currentLevel);
      break;
    case 'habitat':
      base = OUTPOST_ECONOMY.upgradeHabitatBase;
      step = Math.max(0, currentLevel);
      break;
  }
  return Math.round((base * Math.pow(1.6, step)) / 50) * 50;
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
