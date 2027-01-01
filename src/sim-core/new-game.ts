import { HULLS, MODULES, RESOURCES, TRADED_IDS } from './catalog';
import { generateGalaxy, starList } from './galaxy';
import { computeShipStats } from './queries';
import { exchangeBuys, getBaselineMultiplier, RULES } from './rules';
import type { MarketQuote, PlayerState, ResourceId, SecurityZone, SimStateSnapshot } from './types';
import { CORE_HOME_SYSTEM_ID, hydrateStarSystem } from './universe';

const STARTER_GEAR: Readonly<PlayerState['equipped']> = {
  drive: 'drive_t1',
  tank: 'tank_t1',
  scanner: 'scanner_t1',
  shield: 'shield_t1',
  mining: 'mining_t1',
  weapon: 'weapon_t1',
};

/** The exchange's prices before anyone has traded. */
function untouchedPrices(zone: SecurityZone): Record<ResourceId, MarketQuote> {
  const out = {} as Record<ResourceId, MarketQuote>;
  for (const id of TRADED_IDS) {
    const multiplier = getBaselineMultiplier(zone, id);
    const base = RESOURCES[id].basePrice * multiplier;
    out[id] = {
      sellPrice: Math.max(1, Math.floor(base * exchangeBuys(id))),
      buyPrice: Math.ceil(base * RULES.market.exchangeSells),
      multiplier,
    };
  }
  return out;
}

/**
 * A new pilot in Cradle Prime, as a still picture: no rules run on it. The client holds it until a game
 * sends its own state, and tests start from it.
 */
export function newGameSnapshot(worldSeed: number): SimStateSnapshot {
  const galaxy = generateGalaxy(worldSeed);
  const home = galaxy.stars.get(CORE_HOME_SYSTEM_ID)!;
  const activeSystem = hydrateStarSystem(home);
  const station = activeSystem.stations[0];
  const player: PlayerState = {
    x: station.x + 115,
    y: station.y + 45,
    vx: 0,
    vy: 0,
    angle: 0,
    shipId: 1,
    ships: [{ id: 1, chassis: 'vesper', core: {}, mounts: ['', ''], bays: ['', ''] }],
    parts: {},
    hullId: 'vesper',
    ownedHulls: ['vesper'],
    equipped: { ...STARTER_GEAR },
    ownedModules: Object.values(STARTER_GEAR),
    tuning: {},
    hull: HULLS.vesper.maxHull,
    shield: MODULES.shield_t1.shieldMax!,
    fuel: MODULES.tank_t1.fuelCapacity!,
    credits: RULES.player.starterCredits,
    cargo: {},
    order: { type: 'IDLE' },
    manualThrust: { x: 0, y: 0 },
    dockedStationId: null,
    selectedTargetId: null,
    weaponCooldown: 0,
    aim: null,
    weaponHeat: 0,
    overheated: false,
    coolDelay: 0,
    lanceFocus: 0,
    missiles: 0,
    hitDelay: 0,
    miningRemainder: 0,
    insuranceTier: 'none',
    insuredFor: 0,
    claimWaitSec: 0,
    jumpSpool: null,
    jumpTransit: null,
    emergenceFlash: 0,
    hazardDamageRate: 0,
    ambushSystemId: '',
    ambushRisk: 0,
    ambushIn: 0,
    notice: 0,
    noticeIn: 0,
  };
  const knownStars = starList(galaxy);
  return {
    worldSeed,
    simTime: 0,
    timeScale: 1,
    paused: false,
    currentSystemId: home.id,
    activeSystem,
    player,
    stats: computeShipStats(player.ships[0]),
    cargoUsed: 0,
    activeMiningEstimate: null,
    knownStars,
    chartedSystemIds: new Set(knownStars.filter((s) => s.security === 'CORE').map((s) => s.id)),
    clusters: galaxy.clusters,
    outposts: [],
    structures: [],
    relayLinks: [],
    fleetShips: [],
    unlockedResearch: [],
    researchQueue: [],
    jobs: [],
    labs: 0,
    activeMarketPrices: untouchedPrices(home.security),
    offers: {},
    orders: [],
    tradeHistory: {},
    scanPulse: null,
    events: [],
    milestones: [],
    statsTracker: { systemsCharted: 0, gulfsCrossed: 0, dronesDestroyed: 0, relicsRecovered: 0, totalCreditsEarned: 0, oreMined: 0 },
    warehouses: {},
    exchangeAllowance: RULES.market.allowanceMax,
    npcTradePaid: 0,
    allowanceMax: RULES.market.allowanceMax,
    allowancePerHour: RULES.market.allowancePerHour,
    fleetLimit: RULES.fleet.baseLimit,
    fleetUnpaid: false,
    oreReserves: {},
    planetInfo: {},
    surface: null,
    expedition: null,
    holdings: { administration: 0, nextColony: 0, outposts: 0, unpaid: false },
    distress: [],
    nests: [],
    strongholds: [],
    landmark: null,
    repairedRelays: [],
    hostHull: '',
    guestsAboard: [],
    board: { endsAtMs: 0, jobs: [] },
    readings: [],
  };
}
