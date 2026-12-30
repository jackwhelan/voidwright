import { damageDrone } from './drones';
import { researchEffect } from './research';
import { groundOutput, moraleMult, stepColony } from './expedition';
import type { PlanetProfile } from './planets';
import { RESOURCE_IDS as ALL_RESOURCES, RESOURCES, TRADED_IDS } from './catalog';
import { FLEET_SHIP_DEFS, getOutpostUpgradeMaxLevel } from './phase1-catalog';
import {
  clampMarketMultiplier,
  fillWarehouse,
  getReserve,
  payFleetUpkeep,
  refillReserves,
  takeGoods,
  type Reserves,
  type UpkeepState,
  type Warehouses,
} from './exchange';
import { exchangeBuys, getBaselineMultiplier, RULES } from './rules';
import { hashString } from './prng';
import type {
  ActiveSystemState,
  AutomatedShip,
  DroneEntity,
  LocalMarketState,
  MarketQuote,
  ModularStructure,
  OutpostState,
  PlanetBody,
  RelayLink,
  ResearchId,
  ResourceId,
  StarSystemDef,
} from './types';
import { starById } from './galaxy';
import { CORE_HOME_SYSTEM_ID, isResourceMineableInSecurity, oresIn, systemScale } from './universe';

export { clampMarketMultiplier };

export const MARKET_MULT_MIN = RULES.market.multiplierMin;
export const MARKET_MULT_MAX = RULES.market.multiplierMax;

const {
  maxCyclesPerStep: MAX_SHIP_CYCLE_ITERS,
  cycleEpsilon: CYCLE_EPS,
  minerCycleSec: MINER_CYCLE_SEC,
  minerRetrySec: MINER_RETRY_SEC,
  haulerLoadSec: HAULER_LOAD_SEC,
  haulerUnloadSec: HAULER_UNLOAD_SEC,
  haulerRetrySec: HAULER_RETRY_SEC,
  escortPatrolSec: ESCORT_PATROL_SEC,
  jumpRingRadius: JUMP_RING_RADIUS,
} = RULES.fleet;

function normalizeAngle(a: number): number {
  let out = a;
  while (out > Math.PI) out -= Math.PI * 2;
  while (out < -Math.PI) out += Math.PI * 2;
  return out;
}

/** What links relays: a station with one, or a repaired Precursor relay. */
export type RelayEnd = Pick<ModularStructure, 'systemId' | 'hasJumpRelay' | 'relayRangeLY'>;

/**
 * The systems with a relay, and how far it reaches. A link needs both ends to reach. Relays from
 * before the limit, and the anchor at Cradle Prime, reach any distance.
 */
function relayEnds(structures: readonly RelayEnd[]): Map<string, number> {
  const ends = new Map<string, number>();
  for (const st of structures) {
    if (st.hasJumpRelay) ends.set(st.systemId, Math.max(ends.get(st.systemId) ?? 0, st.relayRangeLY || Infinity));
  }
  if (ends.size > 0) ends.set(CORE_HOME_SYSTEM_ID, Infinity);
  return ends;
}

/** Whether relays join a system to Cradle Prime, through others if need be. */
export function isSystemInRelayNetwork(systemId: string, links: readonly RelayLink[]): boolean {
  const joined = new Set([CORE_HOME_SYSTEM_ID]);
  for (let grown = true; grown; ) {
    grown = false;
    for (const l of links) {
      if (joined.has(l.fromSystemId) === joined.has(l.toSystemId)) continue;
      joined.add(l.fromSystemId).add(l.toSystemId);
      grown = true;
    }
  }
  return links.length > 0 && joined.has(systemId);
}

/**
 * Computes all active player-built Jump Relay conduits deterministically.
 * Cradle Prime hosts a free Core Anchor Relay once the player builds their first Frontier Relay.
 */
export function computeRelayLinks(
  structures: readonly RelayEnd[],
  stars: ReadonlyMap<string, StarSystemDef>,
): RelayLink[] {
  const ends = relayEnds(structures);
  const ids = [...ends.keys()].sort();
  const links: RelayLink[] = [];
  for (let i = 0; i < ids.length; i++) {
    for (let j = i + 1; j < ids.length; j++) {
      const a = stars.get(ids[i]);
      const b = stars.get(ids[j]);
      if (!a || !b) continue;
      const distanceLY = Math.hypot(a.x - b.x, a.y - b.y);
      if (distanceLY > Math.min(ends.get(a.id)!, ends.get(b.id)!)) continue;
      links.push({ fromSystemId: a.id, toSystemId: b.id, distanceLY });
    }
  }
  return links;
}

export function isRelayLinked(
  a: StarSystemDef,
  b: StarSystemDef,
  structures: readonly RelayEnd[],
): boolean {
  if (a.id === b.id) return false;
  const ends = relayEnds(structures);
  return Math.hypot(a.x - b.x, a.y - b.y) <= Math.min(ends.get(a.id) ?? -1, ends.get(b.id) ?? -1);
}

/** How long an AI ship takes from one system to another. */
function fleetLegSeconds(a: StarSystemDef, b: StarSystemDef, relays: readonly RelayEnd[], haulTime: number): number {
  const r = RULES.fleet;
  const sec = r.haulerLegBaseSec + Math.hypot(a.x - b.x, a.y - b.y) * r.haulerLegPerLYSec;
  return Math.max(r.haulerLegMinSec, Math.round(sec * (isRelayLinked(a, b, relays) ? r.haulerRelayMult : 1) * haulTime));
}

/** Whether an AI ship is out of work: on its way home for good, or waiting there. */
export const isRecalled = (ship: AutomatedShip): boolean => ship.state === 'recalled' || ship.state === 'parked';

/** What is left of the trip an AI ship is on, in seconds. */
function legLeft(ship: AutomatedShip): number {
  const underWay =
    ship.state === 'transit_back' || ship.state === 'transit_out' || ship.state === 'recalled' || (ship.role === 'miner' && ship.state === 'unloading');
  return underWay ? Math.max(0, (1 - ship.cycleProgress) * ship.cycleDuration) : 0;
}

/** Calls an AI ship off its job. It finishes the trip it is on, flies home with its cargo and waits there. */
export function recallFleetShip(
  ship: AutomatedShip,
  stars: ReadonlyMap<string, StarSystemDef>,
  relays: readonly RelayEnd[],
  haulTime: number,
): void {
  const away = ship.role !== 'hauler' || ship.state === 'transit_out' || ship.state === 'loading';
  let left = legLeft(ship);
  if (away && ship.homeSystemId !== ship.targetSystemId) {
    left += fleetLegSeconds(stars.get(ship.targetSystemId)!, stars.get(ship.homeSystemId)!, relays, haulTime);
  }
  ship.state = left > 0 ? 'recalled' : 'parked';
  ship.cycleProgress = 0;
  ship.cycleDuration = left;
}

/**
 * Sends an AI ship on from wherever its last job left it, so that a new job never moves its cargo
 * at once or skips an empty trip. A ship under way finishes that leg first.
 */
export function rerouteFleetShip(
  ship: AutomatedShip,
  homeId: string,
  targetId: string,
  stars: ReadonlyMap<string, StarSystemDef>,
  relays: readonly RelayEnd[],
  haulTime: number,
): void {
  const laden = getStorageUsed(ship.cargo) > 0;
  const go = (state: AutomatedShip['state'], sec = ship.cycleDuration) => {
    ship.state = state;
    ship.cycleProgress = 0;
    ship.cycleDuration = sec;
  };
  if (ship.role === 'escort') return go('patrolling', ESCORT_PATROL_SEC);
  const recalled = isRecalled(ship);
  let [at, to, state]: [string, string, AutomatedShip['state']] = [ship.homeSystemId, homeId, 'transit_back'];
  if (ship.role === 'miner' && recalled) {
    if (ship.state === 'parked' && at === targetId) return go('mining');
    [to, state] = [targetId, 'unloading']; // it flies out, empty or not
  } else if (ship.role === 'miner') {
    if (!laden || (ship.state !== 'unloading' && ship.targetSystemId === targetId)) return go('mining');
    [at, to, state] = [ship.targetSystemId, targetId, 'unloading'];
  } else {
    if (ship.state === 'transit_out' || ship.state === 'loading') at = ship.targetSystemId;
    if (!laden) [to, state] = [targetId, 'transit_out'];
  }
  let left = legLeft(ship);
  if (at !== to) left += fleetLegSeconds(stars.get(at)!, stars.get(to)!, relays, haulTime);
  else if (left === 0) return laden ? go('unloading', HAULER_UNLOAD_SEC) : go('loading', HAULER_LOAD_SEC); // it is there already
  go(state, left);
}

export function isResourceMineableInSystem(resourceId: ResourceId, star: StarSystemDef): boolean {
  return isResourceMineableInSecurity(resourceId, star.security);
}

function findStar(
  systemId: string,
  stars: ReadonlyMap<string, StarSystemDef> | readonly StarSystemDef[],
): StarSystemDef | undefined {
  return typeof (stars as ReadonlyMap<string, StarSystemDef>).get === 'function'
    ? (stars as ReadonlyMap<string, StarSystemDef>).get(systemId)
    : starById(stars as readonly StarSystemDef[], systemId);
}

export function hasSystemMarket(
  systemId: string,
  stars: ReadonlyMap<string, StarSystemDef> | readonly StarSystemDef[],
  structures: readonly ModularStructure[],
): boolean {
  const star = findStar(systemId, stars);
  if (star?.hasCoreStation) return true;
  return structures.some((st) => st.systemId === systemId && st.hasMarket);
}

export function hasSystemShipyard(
  systemId: string,
  stars: ReadonlyMap<string, StarSystemDef> | readonly StarSystemDef[],
  structures: readonly ModularStructure[],
): boolean {
  const star = findStar(systemId, stars);
  if (star?.hasCoreStation) return true;
  return structures.some((st) => st.systemId === systemId && st.hasShipyard);
}

/** Living Colonies consume metals, fuel, and isotopes, elevating local market demand baselines. */
export function getColonyDemandBoost(
  star: StarSystemDef,
  resourceId: ResourceId,
  outposts: readonly OutpostState[] = [],
): number {
  const d = RULES.colony.demand;
  const weight = (d.weights as Partial<Record<ResourceId, number>>)[resourceId] ?? 0;
  if (weight <= 0 || outposts.length === 0) return 0;

  let intensity = 0;
  for (const op of outposts) {
    if (op.systemId !== star.id || op.tier !== 'colony') continue;
    const popShare = Math.min(1, Math.max(0, op.population) / d.populationForMax);
    intensity += d.perColony + Math.max(0, op.habitatLevel) * d.perHabitatLevel + popShare * d.maxFromPopulation;
  }
  return Math.min(d.maxTotal, intensity) * weight;
}

/** Baseline regional price multiplier for a resource in a given star system. */
export function getBaselineMarketMultiplier(
  star: StarSystemDef,
  resourceId: ResourceId,
  outposts: readonly OutpostState[] = [],
): number {
  const base = getBaselineMultiplier(star.security, resourceId);
  return clampMarketMultiplier(base + getColonyDemandBoost(star, resourceId, outposts));
}

export function createMarketMultipliers(star: StarSystemDef, outposts: readonly OutpostState[]): Record<ResourceId, number> {
  const multipliers = {} as Record<ResourceId, number>;
  for (const id of TRADED_IDS) multipliers[id] = getBaselineMarketMultiplier(star, id, outposts);
  return multipliers;
}

export function getOrCreateMarket(
  markets: Map<string, LocalMarketState>,
  star: StarSystemDef,
  outposts: readonly OutpostState[] = [],
): LocalMarketState {
  let m = markets.get(star.id);
  if (!m) {
    m = { systemId: star.id, multipliers: createMarketMultipliers(star, outposts) };
    markets.set(star.id, m);
  }
  return m;
}

export function getMarketQuotes(
  markets: Map<string, LocalMarketState>,
  star: StarSystemDef,
  outposts: readonly OutpostState[] = [],
): Record<ResourceId, MarketQuote> {
  const market = getOrCreateMarket(markets, star, outposts);
  const out = {} as Record<ResourceId, MarketQuote>;
  for (const id of TRADED_IDS) {
    const mult = clampMarketMultiplier(
      market.multipliers[id] ?? getBaselineMarketMultiplier(star, id, outposts),
    );
    const base = RESOURCES[id].basePrice * mult;
    const sellPrice = Math.max(1, Math.floor(base * exchangeBuys(id)));
    const buyPrice = Math.ceil(base * RULES.market.exchangeSells);
    out[id] = { sellPrice, buyPrice, multiplier: Number(mult.toFixed(2)) };
  }
  return out;
}

/** Immediately shifts local market multipliers partway upward when a colony evolves or upgrades habitats. */
export function nudgeMarketTowardColonyDemand(
  markets: Map<string, LocalMarketState>,
  star: StarSystemDef,
  outposts: readonly OutpostState[],
  factor = RULES.colony.demand.growthNudge,
): void {
  const market = getOrCreateMarket(markets, star, outposts);
  for (const id of TRADED_IDS) {
    const base = getBaselineMarketMultiplier(star, id, outposts);
    const cur = market.multipliers[id] ?? base;
    if (base > cur) {
      market.multipliers[id] = clampMarketMultiplier(cur + (base - cur) * factor);
    }
  }
}

export function getStorageUsed(storage: Partial<Record<ResourceId, number>>): number {
  let vol = 0;
  for (const [id, qty] of Object.entries(storage)) {
    if (!qty || !Number.isFinite(qty) || qty <= 0) continue;
    const def = RESOURCES[id as ResourceId];
    if (!def) continue;
    vol += qty * def.volumePerUnit;
  }
  return Number(vol.toFixed(1));
}

export function depositResourceIntoSystemDepots(
  systemId: string,
  resourceId: ResourceId,
  units: number,
  outposts: OutpostState[],
  structures: ModularStructure[],
): number {
  if (!Number.isFinite(units) || units <= 0) return 0;
  const def = RESOURCES[resourceId];
  if (!def) return 0;
  let remaining = Math.floor(units);

  for (const op of outposts) {
    if (op.systemId !== systemId || remaining <= 0) continue;
    const free = Math.max(0, op.storageCapacity - getStorageUsed(op.storage));
    const fit = Math.min(remaining, Math.floor((free + 1e-9) / def.volumePerUnit));
    if (fit > 0) {
      op.storage[resourceId] = (op.storage[resourceId] ?? 0) + fit;
      remaining -= fit;
    }
  }

  for (const st of structures) {
    if (st.systemId !== systemId || st.storageCapacity <= 0 || remaining <= 0) continue;
    const free = Math.max(0, st.storageCapacity - getStorageUsed(st.storage));
    const fit = Math.min(remaining, Math.floor((free + 1e-9) / def.volumePerUnit));
    if (fit > 0) {
      st.storage[resourceId] = (st.storage[resourceId] ?? 0) + fit;
      remaining -= fit;
    }
  }

  return Math.floor(units) - remaining;
}

export interface OutpostDefenseModifiers {
  hazardMitigationMult: number;
  taxEfficiencyMult: number;
  orbitalTurretDps: number;
  orbitalTurretRange: number;
}

export function getOutpostDefenseModifiers(
  outpost: OutpostState,
  star: StarSystemDef | undefined,
  escortCount = 0,
): OutpostDefenseModifiers {
  const r = RULES.outpost;
  const defLvl = Math.max(0, Math.min(getOutpostUpgradeMaxLevel('defense'), Math.floor(outpost.defenseLevel)));
  const hazardLevel = star?.hazardLevel ?? 0;
  const unmitigatedHazard = Math.max(0, hazardLevel - defLvl - Math.max(0, escortCount));
  return {
    hazardMitigationMult: Math.max(r.minHazardOutput, 1 - unmitigatedHazard * r.outputLossPerHazard),
    taxEfficiencyMult: 1 + defLvl * RULES.colony.taxPerDefenseLevel,
    orbitalTurretDps: defLvl * r.turretDpsPerDefenseLevel,
    orbitalTurretRange: defLvl > 0 ? r.turretBaseRange + defLvl * r.turretRangePerDefenseLevel : 0,
  };
}

/** People come where the air is good. */
export function getPopulationCap(op: OutpostState, profile: { habitability: number }): number {
  const c = RULES.colony;
  return Math.round(((c.basePopulation + op.habitatLevel * c.populationPerHabitatLevel) * (50 + profile.habitability)) / 100);
}

export interface EmpireMacroContext {
  outposts: OutpostState[];
  structures: ModularStructure[];
  fleetShips: AutomatedShip[];
  markets: Map<string, LocalMarketState>;
  stars: ReadonlyMap<string, StarSystemDef>;
  unlockedResearch: readonly ResearchId[];
  /** Everything that links relays. */
  relays: readonly RelayEnd[];
  /** What research does to the length of AI ship trips. */
  haulTime: number;
  warehouses: Warehouses;
  reserves: Reserves;
  upkeep: UpkeepState;
  credits: () => number;
  addPlayerCredits: (amount: number, reason?: string) => void;
  payCredits: (amount: number) => void;
  pushEvent: (severity: 'info' | 'success' | 'warn' | 'danger', message: string) => void;
  /** The planet an outpost stands on. */
  planetOf: (op: OutpostState) => { planet: PlanetBody; profile: PlanetProfile };
  simTime?: number;
  eventCooldowns?: Map<string, number>;
  suppressEvents?: boolean;
}

function pushThrottledEvent(
  ctx: EmpireMacroContext,
  key: string,
  cooldownSec: number,
  severity: 'info' | 'success' | 'warn' | 'danger',
  message: string,
): void {
  if (ctx.suppressEvents) return;
  if (ctx.eventCooldowns && typeof ctx.simTime === 'number') {
    const nextAllowed = ctx.eventCooldowns.get(key) ?? -Infinity;
    if (ctx.simTime < nextAllowed) return;
    ctx.eventCooldowns.set(key, ctx.simTime + cooldownSec);
  }
  ctx.pushEvent(severity, message);
}

/**
 * Tier-2 Unobserved Macro Simulation Tick.
 * Runs deterministically live AND in chunked batch catch-up when returning to the app.
 */
export function stepEmpireMacro(ctx: EmpireMacroContext, dt: number): void {
  if (!Number.isFinite(dt) || dt <= 0) return;
  const refineBonus = researchEffect(ctx.unlockedResearch, 'output');

  const escortsBySystem = new Map<string, number>();
  for (const ship of ctx.fleetShips) {
    if (ship.role === 'escort' && !isRecalled(ship)) {
      escortsBySystem.set(ship.targetSystemId, (escortsBySystem.get(ship.targetSystemId) ?? 0) + 1);
    }
  }

  const { outpost: r, colony: c } = RULES;

  // 1. Planetary Outposts & Living Colonies
  for (const op of ctx.outposts) {
    const { planet, profile } = ctx.planetOf(op);
    if (op.tier === 'colony') {
      const { message, severity } = stepColony(op, profile, planet, dt);
      if (message && !ctx.suppressEvents) ctx.pushEvent(severity!, message);
    }
    const opStar = ctx.stars.get(op.systemId);
    const defMods = getOutpostDefenseModifiers(op, opStar, escortsBySystem.get(op.systemId) ?? 0);
    const rateMult =
      (1 + (op.extractorLevel - 1) * r.outputPerExtractorLevel) *
      (1 + op.refineryLevel * r.outputPerRefineryLevel) *
      op.richness *
      refineBonus *
      defMods.hazardMitigationMult *
      groundOutput(op, profile);
    const primaryRatePerSec = r.primaryPerSec * rateMult;
    const secondaryRatePerSec = r.secondaryPerSec * rateMult;

    const freeVol = Math.max(0, op.storageCapacity - getStorageUsed(op.storage));
    if (freeVol >= RESOURCES[op.primaryResource].volumePerUnit) {
      op.extractAccumPrimary += primaryRatePerSec * dt;
      const whole = Math.floor(op.extractAccumPrimary);
      if (whole >= 1) {
        op.extractAccumPrimary -= whole;
        const maxFit = Math.floor((freeVol + 1e-9) / RESOURCES[op.primaryResource].volumePerUnit);
        const added = Math.min(whole, maxFit);
        if (added > 0) op.storage[op.primaryResource] = (op.storage[op.primaryResource] ?? 0) + added;
      }
    }

    const freeVol2 = Math.max(0, op.storageCapacity - getStorageUsed(op.storage));
    if (freeVol2 >= RESOURCES[op.secondaryResource].volumePerUnit) {
      op.extractAccumSecondary += secondaryRatePerSec * dt;
      const whole2 = Math.floor(op.extractAccumSecondary);
      if (whole2 >= 1) {
        op.extractAccumSecondary -= whole2;
        const maxFit = Math.floor((freeVol2 + 1e-9) / RESOURCES[op.secondaryResource].volumePerUnit);
        const added = Math.min(whole2, maxFit);
        if (added > 0) op.storage[op.secondaryResource] = (op.storage[op.secondaryResource] ?? 0) + added;
      }
    }

    if (op.refineryLevel > 0 && op.fuelStock < op.fuelCapacity) {
      op.fuelStock = Math.min(op.fuelCapacity, op.fuelStock + op.refineryLevel * r.fuelPerRefineryLevelPerSec * refineBonus * dt);
    }

    if (op.tier === 'colony') {
      const popCap = getPopulationCap(op, profile);
      if (op.population < popCap) {
        const growthRate = (c.growthPerSec + op.habitatLevel * c.growthPerHabitatLevelPerSec) * (profile.effects.growth / 100) * (op.siteGrowth / 100) * moraleMult(op) * dt;
        op.population = Math.min(popCap, op.population + growthRate);
      }
      const taxPerSec = 
        (op.population / c.residentsPerCreditPerSec) *
        (1 + op.habitatLevel * c.taxPerHabitatLevel) *
        defMods.taxEfficiencyMult *
        (profile.effects.wages / 100) *
        moraleMult(op);
      op.taxPoolCredits += taxPerSec * dt;
      if (op.taxPoolCredits >= c.taxPayoutCredits) {
        const payout = Math.floor(op.taxPoolCredits);
        op.taxPoolCredits -= payout;
        ctx.addPlayerCredits(payout, 'colony_tax');
        pushThrottledEvent(
          ctx,
          `tax:${op.id}`,
          45,
          'info',
          `${op.planetName} Colony remitted +${payout.toLocaleString()} cr in taxes.`,
        );
      }
    }
  }

  // 2. Dynamic Market Mean Reversion
  for (const market of ctx.markets.values()) {
    const star = ctx.stars.get(market.systemId);
    if (!star) continue;
    for (const id of TRADED_IDS) {
      const base = getBaselineMarketMultiplier(star, id, ctx.outposts);
      const cur = market.multipliers[id] ?? base;
      market.multipliers[id] = clampMarketMultiplier(cur + (base - cur) * Math.min(1, RULES.market.reversionPerSec * dt));
    }
  }

  refillReserves(ctx.reserves, dt);
  const working = payFleetUpkeep(ctx.upkeep, ctx.fleetShips, dt, ctx.credits(), ctx.payCredits, (fee) =>
    pushThrottledEvent(ctx, 'upkeep', 60, 'warn', `Your AI fleet has stopped: ${fee.toLocaleString()} cr of upkeep is due.`),
  );
  // 3. Automated AI Fleet in deterministic passes (miner -> hauler -> escort)
  for (const role of ['miner', 'hauler', 'escort'] as const) {
    for (const ship of ctx.fleetShips) {
      // A recalled ship still gets home when its upkeep cannot be paid.
      if (ship.role === role && (working || ship.state === 'recalled')) stepAutomatedShip(ctx, ship, dt, refineBonus);
    }
  }
}

/**
 * Puts cargo in the warehouse if the system has a market, after filling any depots at a
 * miner's own site. What does not fit stays aboard.
 */
function unloadFleetShip(ctx: EmpireMacroContext, ship: AutomatedShip, systemId: string): void {
  const market = hasSystemMarket(systemId, ctx.stars, ctx.structures);
  for (const rid of ALL_RESOURCES) {
    const qty = ship.cargo[rid] ?? 0;
    if (qty <= 0) continue;
    let moved =
      ship.role === 'miner' || !market
        ? depositResourceIntoSystemDepots(systemId, rid, qty, ctx.outposts, ctx.structures)
        : 0;
    if (market) moved += fillWarehouse(ctx.warehouses, systemId, rid, qty - moved, researchEffect(ctx.unlockedResearch, 'warehouse'));
    ship.totalUnitsMoved += moved;
    takeGoods(ship.cargo, rid, moved);
  }
  if (!ship.cargo[ship.resourceId]) delete ship.cargo[ship.resourceId];
}

function stepAutomatedShip(
  ctx: EmpireMacroContext,
  ship: AutomatedShip,
  dt: number,
  refineBonus: number,
): void {
  if (!Number.isFinite(dt) || dt <= 0) return;
  if (!Number.isFinite(ship.cycleProgress) || ship.cycleProgress < 0) ship.cycleProgress = 0;

  const starA = ctx.stars.get(ship.homeSystemId);
  const starB = ctx.stars.get(ship.targetSystemId);
  if (!starA || !starB) {
    ship.state = 'idle';
    ship.cycleProgress = 0;
    return;
  }

  if (ship.state === 'parked') return;
  if (ship.state === 'recalled') {
    const left = legLeft(ship) - dt;
    if (left > CYCLE_EPS) {
      ship.cycleProgress = 1 - left / ship.cycleDuration;
      return;
    }
    ship.state = 'parked';
    ship.cycleProgress = 0;
    ctx.pushEvent('info', `${ship.name} is home at ${starA.name} and waits there for you.`);
    return;
  }

  let remainingDt = dt;
  let iters = 0;

  if (ship.role === 'miner') {
    if (!getReserve(ctx.reserves, starB, ship.resourceId)) {
      // What it was sent for is not there, as happened to some when ore was spread out.
      const old = RESOURCES[ship.resourceId].name;
      ship.resourceId = oresIn(starB)[0];
      ctx.pushEvent('warn', `${ship.name} found no ${old} in ${starB.name}, and digs ${RESOURCES[ship.resourceId].name} there instead.`);
    }
    if (!isResourceMineableInSystem(ship.resourceId, starB)) {
      ship.state = 'idle';
      ship.cycleProgress = 0;
      return;
    }
    if (ship.state !== 'mining' && ship.state !== 'unloading') {
      ship.state = 'mining';
      ship.cycleDuration = MINER_CYCLE_SEC;
      ship.cycleProgress = 0;
    }

    while (remainingDt > CYCLE_EPS && iters < MAX_SHIP_CYCLE_ITERS) {
      iters++;
      if (ship.state === 'mining') {
        ship.cycleDuration = MINER_CYCLE_SEC; // some old saves hold a shorter one
        const phaseSec = MINER_CYCLE_SEC / Math.max(0.1, refineBonus);
        const timeToFinish = Math.max(0, (1 - ship.cycleProgress) * phaseSec);
        if (remainingDt + CYCLE_EPS < timeToFinish) {
          ship.cycleProgress = Math.min(1, ship.cycleProgress + remainingDt / phaseSec);
          remainingDt = 0;
          break;
        }
        remainingDt = Math.max(0, remainingDt - timeToFinish);
        ship.cycleProgress = 0;

        const res = RESOURCES[ship.resourceId];
        const free = Math.max(0, ship.cargoCapacity - getStorageUsed(ship.cargo));
        const reserve = getReserve(ctx.reserves, starB, ship.resourceId);
        const units = Math.min(
          Math.max(1, Math.floor((ship.cargoCapacity * RULES.fleet.minerBatchShare) / res.volumePerUnit)),
          Math.floor((free + 1e-9) / res.volumePerUnit),
          Math.floor(reserve?.left ?? 0),
        );
        if (reserve) reserve.left -= units;
        ship.cargo[ship.resourceId] = (ship.cargo[ship.resourceId] ?? 0) + units;
        unloadFleetShip(ctx, ship, starB.id);
        if (ship.cargoCapacity - getStorageUsed(ship.cargo) < res.volumePerUnit) {
          ship.state = 'unloading';
          ship.cycleDuration = MINER_RETRY_SEC;
          pushThrottledEvent(
            ctx,
            `mine-hold:${ship.id}`,
            90,
            'warn',
            `${ship.name} hold full in ${starB.name}: no room in an outpost, vault or warehouse.`,
          );
        }
      } else {
        const phaseSec = Math.max(
          3,
          Number.isFinite(ship.cycleDuration) && ship.cycleDuration > 0 ? ship.cycleDuration : MINER_RETRY_SEC,
        );
        const timeToFinish = Math.max(0, (1 - ship.cycleProgress) * phaseSec);
        if (remainingDt + CYCLE_EPS < timeToFinish) {
          ship.cycleProgress = Math.min(1, ship.cycleProgress + remainingDt / phaseSec);
          remainingDt = 0;
          break;
        }
        remainingDt = Math.max(0, remainingDt - timeToFinish);
        ship.cycleProgress = 0;

        unloadFleetShip(ctx, ship, starB.id);

        const res = RESOURCES[ship.resourceId];
        const freeHold = Math.max(0, ship.cargoCapacity - getStorageUsed(ship.cargo));
        if (freeHold >= res.volumePerUnit) {
          ship.state = 'mining';
          ship.cycleDuration = MINER_CYCLE_SEC;
        } else {
          ship.cycleDuration = MINER_RETRY_SEC;
          ship.cycleProgress = (remainingDt % MINER_RETRY_SEC) / MINER_RETRY_SEC;
          remainingDt = 0;
          break;
        }
      }
    }
    return;
  }

  if (ship.role === 'hauler') {
    const legSeconds = fleetLegSeconds(starA, starB, ctx.relays, ctx.haulTime);

    if (ship.state === 'idle' || ship.state === 'mining' || ship.state === 'patrolling') {
      ship.state = 'loading';
      ship.cycleDuration = HAULER_LOAD_SEC;
      ship.cycleProgress = 0;
    }

    while (remainingDt > CYCLE_EPS && iters < MAX_SHIP_CYCLE_ITERS) {
      iters++;
      const minDur = ship.state === 'transit_back' || ship.state === 'transit_out' ? RULES.fleet.haulerLegMinSec : 3;
      const phaseSec = Math.max(
        minDur,
        Number.isFinite(ship.cycleDuration) && ship.cycleDuration > 0 ? ship.cycleDuration : minDur,
      );
      const timeToFinish = Math.max(0, (1 - ship.cycleProgress) * phaseSec);
      if (remainingDt + CYCLE_EPS < timeToFinish) {
        ship.cycleProgress = Math.min(1, ship.cycleProgress + remainingDt / phaseSec);
        remainingDt = 0;
        break;
      }
      remainingDt = Math.max(0, remainingDt - timeToFinish);
      ship.cycleProgress = 0;

      if (ship.state === 'loading') {
        if (starA.id === starB.id && !hasSystemMarket(starA.id, ctx.stars, ctx.structures)) {
          ship.cycleDuration = HAULER_RETRY_SEC;
          ship.cycleProgress = (remainingDt % HAULER_RETRY_SEC) / HAULER_RETRY_SEC;
          remainingDt = 0;
          break;
        }
        let freeVol = ship.cargoCapacity - getStorageUsed(ship.cargo);
        const pullFromStorage = (storage: Partial<Record<ResourceId, number>>) => {
          const keys: ResourceId[] = [];
          if (!RESOURCES[ship.resourceId].keep) keys.push(ship.resourceId);
          for (const k of ALL_RESOURCES) {
            if (k !== ship.resourceId && !RESOURCES[k].keep) keys.push(k);
          }
          for (const rid of keys) {
            const avail = storage[rid] ?? 0;
            if (avail <= 0) continue;
            const unitVol = RESOURCES[rid].volumePerUnit;
            const take = Math.min(avail, Math.floor((freeVol + 1e-9) / unitVol));
            if (take > 0) {
              storage[rid] = avail - take;
              if ((storage[rid] ?? 0) <= 0) delete storage[rid];
              ship.cargo[rid] = (ship.cargo[rid] ?? 0) + take;
              freeVol -= take * unitVol;
            }
          }
        };

        for (const op of ctx.outposts) {
          if (op.systemId === starB.id) pullFromStorage(op.storage);
        }
        for (const st of ctx.structures) {
          if (st.systemId === starB.id && st.storageCapacity > 0) pullFromStorage(st.storage);
        }

        const stored = ctx.warehouses[starB.id];
        if (starA.id !== starB.id && stored) {
          pullFromStorage(stored);
          if (Object.keys(stored).length === 0) delete ctx.warehouses[starB.id];
        }

        if (getStorageUsed(ship.cargo) > 0) {
          ship.state = 'transit_back';
          ship.cycleDuration = legSeconds;
        } else {
          ship.state = 'loading';
          ship.cycleDuration = HAULER_RETRY_SEC;
          ship.cycleProgress = (remainingDt % HAULER_RETRY_SEC) / HAULER_RETRY_SEC;
          remainingDt = 0;
          break;
        }
      } else if (ship.state === 'transit_back') {
        ship.state = 'unloading';
        ship.cycleDuration = HAULER_UNLOAD_SEC;
      } else if (ship.state === 'unloading') {
        if (starA.id !== starB.id || hasSystemMarket(starA.id, ctx.stars, ctx.structures)) {
          unloadFleetShip(ctx, ship, starA.id);
        }
        if (getStorageUsed(ship.cargo) <= 0) {
          ship.state = 'transit_out';
          ship.cycleDuration = legSeconds;
        } else {
          ship.state = 'unloading';
          ship.cycleDuration = HAULER_RETRY_SEC;
          pushThrottledEvent(
            ctx,
            `haul-hold:${ship.id}`,
            90,
            'warn',
            `${ship.name} is holding cargo at ${starA.name}: no room in a warehouse, outpost or vault.`,
          );
          ship.cycleProgress = (remainingDt % HAULER_RETRY_SEC) / HAULER_RETRY_SEC;
          remainingDt = 0;
          break;
        }
      } else if (ship.state === 'transit_out') {
        ship.state = 'loading';
        ship.cycleDuration = HAULER_LOAD_SEC;
      }
    }
    return;
  }

  // role === 'escort' macro patrol sweep
  if (ship.state !== 'patrolling') {
    ship.state = 'patrolling';
    ship.cycleDuration = ESCORT_PATROL_SEC;
    ship.cycleProgress = 0;
  }
  while (remainingDt > CYCLE_EPS && iters < MAX_SHIP_CYCLE_ITERS) {
    iters++;
    const phaseSec = Math.max(
      15,
      Number.isFinite(ship.cycleDuration) && ship.cycleDuration > 0 ? ship.cycleDuration : ESCORT_PATROL_SEC,
    );
    const timeToFinish = Math.max(0, (1 - ship.cycleProgress) * phaseSec);
    if (remainingDt + CYCLE_EPS < timeToFinish) {
      ship.cycleProgress = Math.min(1, ship.cycleProgress + remainingDt / phaseSec);
      remainingDt = 0;
      break;
    }
    remainingDt = Math.max(0, remainingDt - timeToFinish);
    ship.cycleProgress = 0;

  }
}

/** Returns star system ID where an AutomatedShip is physically hydrated, or null during mid-hyperspace transit. */
export function getAutomatedShipVisibleSystemId(ship: AutomatedShip): string | null {
  if (ship.state === 'recalled') return null;
  if (ship.state === 'parked') return ship.homeSystemId;
  if (ship.role === 'miner' || ship.role === 'escort') {
    return ship.targetSystemId;
  }
  if (ship.homeSystemId === ship.targetSystemId) return ship.homeSystemId;
  if (ship.state === 'loading') return ship.targetSystemId;
  if (ship.state === 'unloading' || ship.state === 'idle') return ship.homeSystemId;
  if (ship.state === 'transit_back') {
    if (ship.cycleProgress < 0.25) return ship.targetSystemId;
    if (ship.cycleProgress > 0.75) return ship.homeSystemId;
    return null;
  }
  if (ship.state === 'transit_out') {
    if (ship.cycleProgress < 0.25) return ship.homeSystemId;
    if (ship.cycleProgress > 0.75) return ship.targetSystemId;
    return null;
  }
  return ship.homeSystemId;
}

export interface ActiveSystemDefenseContext {
  activeSystem: ActiveSystemState;
  outposts: readonly OutpostState[];
  structures: ModularStructure[];
  onDroneDestroyed: (drone: DroneEntity) => void;
}

/** Steps Tier-1 orbital defense batteries on Outposts and shield regen / turrets on Modular Structures. */
export function stepActiveSystemDefenses(ctx: ActiveSystemDefenseContext, dt: number): void {
  if (!Number.isFinite(dt) || dt <= 0) return;
  const sys = ctx.activeSystem;

  for (const op of ctx.outposts) {
    if (op.systemId !== sys.star.id || op.defenseLevel <= 0) continue;
    const planet = sys.planets.find((p) => p.id === op.planetId);
    if (!planet) continue;
    const px = Math.cos(planet.orbitAngle) * planet.orbitRadius;
    const py = Math.sin(planet.orbitAngle) * planet.orbitRadius;
    const { orbitalTurretDps, orbitalTurretRange } = getOutpostDefenseModifiers(op, sys.star);

    let target: DroneEntity | null = null;
    let bestDist = orbitalTurretRange;
    for (const drone of sys.drones) {
      if (drone.hull <= 0) continue;
      const d = Math.hypot(drone.x - px, drone.y - py);
      if (d <= bestDist) {
        bestDist = d;
        target = drone;
      }
    }
    if (target) {
      damageDrone(sys.drones, target, orbitalTurretDps * dt);
      sys.beams.push({ kind: 'laser', x1: px, y1: py, x2: target.x, y2: target.y, color: '#4cc9c0' });
      if (target.hull <= 0) ctx.onDroneDestroyed(target);
    }
  }

  for (const st of ctx.structures) {
    if (st.systemId !== sys.star.id) continue;
    if (st.maxShield > 0 && st.shield < st.maxShield) {
      st.shield = Math.min(st.maxShield, st.shield + st.maxShield * RULES.structure.shieldRegenShare * dt);
    }
    if (st.turretDps <= 0) continue;
    st.turretCooldown = Math.max(0, st.turretCooldown - dt);

    let target: DroneEntity | null = null;
    let bestDist = RULES.structure.turretRange;
    for (const drone of sys.drones) {
      if (drone.hull <= 0) continue;
      const d = Math.hypot(drone.x - st.x, drone.y - st.y);
      if (d <= bestDist) {
        bestDist = d;
        target = drone;
      }
    }
    if (target) {
      damageDrone(sys.drones, target, st.turretDps * dt);
      sys.beams.push({ kind: 'laser', x1: st.x, y1: st.y, x2: target.x, y2: target.y, color: '#e5a445' });
      if (target.hull <= 0) ctx.onDroneDestroyed(target);
    }
  }
}

export interface ActiveSystemFleetContext {
  activeSystem: ActiveSystemState;
  outposts: readonly OutpostState[];
  structures: readonly ModularStructure[];
  fleetShips: AutomatedShip[];
  stars: ReadonlyMap<string, StarSystemDef>;
  playerPos: { x: number; y: number };
  simTime: number;
  addPlayerCredits: (amount: number, reason?: string) => void;
  onDroneDestroyed: (drone: DroneEntity) => void;
  pushEvent: (severity: 'info' | 'success' | 'warn' | 'danger', message: string) => void;
}


/** Updates hydrated coordinates, mining beams, and active AI Escort combat inside activeSystem. */
export function stepActiveSystemFleet(ctx: ActiveSystemFleetContext, dt: number): void {
  if (!Number.isFinite(dt) || dt <= 0) return;
  const sys = ctx.activeSystem;
  const activeStar = sys.star;

  const findDepotAnchor = (): { x: number; y: number } => {
    const st = ctx.structures.find((s) => s.systemId === activeStar.id && (s.hasMarket || s.storageCapacity > 0));
    if (st) return { x: st.x, y: st.y };
    const op = ctx.outposts.find((o) => o.systemId === activeStar.id);
    if (op) {
      const pl = sys.planets.find((p) => p.id === op.planetId);
      if (pl) return { x: Math.cos(pl.orbitAngle) * pl.orbitRadius, y: Math.sin(pl.orbitAngle) * pl.orbitRadius };
    }
    if (sys.stations[0]) return { x: sys.stations[0].x, y: sys.stations[0].y };
    return { x: 220, y: 0 };
  };

  const findStationAnchor = (): { x: number; y: number } => {
    if (sys.stations[0]) return { x: sys.stations[0].x, y: sys.stations[0].y };
    const mkt = ctx.structures.find((s) => s.systemId === activeStar.id && s.hasMarket);
    if (mkt) return { x: mkt.x, y: mkt.y };
    const anySt = ctx.structures.find((s) => s.systemId === activeStar.id);
    if (anySt) return { x: anySt.x, y: anySt.y };
    return findDepotAnchor();
  };

  for (const ship of ctx.fleetShips) {
    if (getAutomatedShipVisibleSystemId(ship) !== activeStar.id) continue;
    const seed = hashString(ship.id);
    const basePhase = ((seed % 1000) / 1000) * Math.PI * 2;
    const depotPos = findDepotAnchor();
    const stationPos = findStationAnchor();

    const moveLerp = (a: { x: number; y: number }, b: { x: number; y: number }, rawT: number) => {
      const t = Math.max(0, Math.min(1, rawT));
      ship.x = a.x + (b.x - a.x) * t;
      ship.y = a.y + (b.y - a.y) * t;
      ship.angle = Math.hypot(b.x - a.x, b.y - a.y) > 1e-3 ? Math.atan2(b.y - a.y, b.x - a.x) : basePhase;
    };

    if (ship.state === 'parked') {
      const a = basePhase + ctx.simTime * 0.55;
      ship.x = stationPos.x + Math.cos(a) * 54;
      ship.y = stationPos.y + Math.sin(a) * 54;
      ship.angle = normalizeAngle(a + Math.PI / 2);
      continue;
    }

    if (ship.role === 'miner') {
      const matching = sys.asteroids.filter((a) => a.resourceId === ship.resourceId);
      const targetAst =
        matching.length > 0
          ? matching[seed % matching.length]
          : sys.asteroids.length > 0
            ? sys.asteroids[seed % sys.asteroids.length]
            : null;
      const anchor = targetAst ?? depotPos;
      const orbitR = targetAst ? targetAst.radius + 38 : 64;
      const orbitAngle = basePhase + ctx.simTime * 0.72;
      const tx = anchor.x + Math.cos(orbitAngle) * orbitR;
      const ty = anchor.y + Math.sin(orbitAngle) * orbitR;
      const prevX = ship.x;
      const prevY = ship.y;

      if (ship.x === 0 && ship.y === 0) {
        ship.x = tx;
        ship.y = ty;
        ship.angle = normalizeAngle(orbitAngle + Math.PI / 2);
      } else {
        const alpha = Math.min(1, dt * 4.0);
        ship.x += (tx - ship.x) * alpha;
        ship.y += (ty - ship.y) * alpha;
        ship.angle =
          Math.hypot(tx - prevX, ty - prevY) > 12
            ? Math.atan2(ship.y - prevY, ship.x - prevX)
            : normalizeAngle(orbitAngle + Math.PI / 2);
      }

      if (ship.state === 'mining' && targetAst && Math.hypot(targetAst.x - ship.x, targetAst.y - ship.y) <= 120) {
        sys.beams.push({
          kind: 'mining',
          x1: ship.x,
          y1: ship.y,
          x2: targetAst.x,
          y2: targetAst.y,
          color: RESOURCES[ship.resourceId].color,
        });
      }
      continue;
    }

    if (ship.role === 'hauler') {
      const orbitAt = (anchor: { x: number; y: number }, r: number) => {
        const a = basePhase + ctx.simTime * 0.55;
        ship.x = anchor.x + Math.cos(a) * r;
        ship.y = anchor.y + Math.sin(a) * r;
        ship.angle = normalizeAngle(a + Math.PI / 2);
      };

      if (ship.homeSystemId === ship.targetSystemId) {
        if (ship.state === 'loading') orbitAt(depotPos, 44);
        else if (ship.state === 'transit_back') moveLerp(depotPos, stationPos, ship.cycleProgress);
        else if (ship.state === 'transit_out') moveLerp(stationPos, depotPos, ship.cycleProgress);
        else orbitAt(stationPos, 52);
      } else {
        const inTarget = activeStar.id === ship.targetSystemId;
        const otherStar = ctx.stars.get(inTarget ? ship.homeSystemId : ship.targetSystemId);
        const ringAngle =
          otherStar && (otherStar.x !== activeStar.x || otherStar.y !== activeStar.y)
            ? Math.atan2(otherStar.y - activeStar.y, otherStar.x - activeStar.x)
            : basePhase;
        const ringR = JUMP_RING_RADIUS * systemScale(ctx.activeSystem.star);
        const ringPos = { x: Math.cos(ringAngle) * ringR, y: Math.sin(ringAngle) * ringR };

        if (inTarget) {
          if (ship.state === 'loading') orbitAt(depotPos, 48);
          else if (ship.state === 'transit_back') moveLerp(depotPos, ringPos, ship.cycleProgress / 0.25);
          else if (ship.state === 'transit_out') moveLerp(ringPos, depotPos, (ship.cycleProgress - 0.75) / 0.25);
        } else {
          if (ship.state === 'transit_back') moveLerp(ringPos, stationPos, (ship.cycleProgress - 0.75) / 0.25);
          else if (ship.state === 'transit_out') moveLerp(stationPos, ringPos, ship.cycleProgress / 0.25);
          else orbitAt(stationPos, 54);
        }
      }
      continue;
    }

    // Active AI Patrol Escort
    const escortDef = FLEET_SHIP_DEFS.escort;
    const anchor =
      ctx.structures.find((s) => s.systemId === activeStar.id) ??
      (() => {
        const op = ctx.outposts.find((o) => o.systemId === activeStar.id);
        const pl = op ? sys.planets.find((p) => p.id === op.planetId) : null;
        return pl ? { x: Math.cos(pl.orbitAngle) * pl.orbitRadius, y: Math.sin(pl.orbitAngle) * pl.orbitRadius } : null;
      })() ??
      sys.stations[0] ??
      ctx.playerPos;

    if (ship.x === 0 && ship.y === 0) {
      ship.x = anchor.x + Math.cos(basePhase) * 95;
      ship.y = anchor.y + Math.sin(basePhase) * 95;
      ship.angle = normalizeAngle(basePhase + Math.PI / 2);
    }

    let targetDrone: DroneEntity | null = null;
    let bestDist = Infinity;
    for (const drone of sys.drones) {
      if (drone.hull <= 0) continue;
      const dAnchor = Math.hypot(drone.x - anchor.x, drone.y - anchor.y);
      const dShip = Math.hypot(drone.x - ship.x, drone.y - ship.y);
      if (dAnchor <= 750 || dShip <= 450) {
        if (dShip < bestDist) {
          bestDist = dShip;
          targetDrone = drone;
        }
      }
    }

    if (targetDrone) {
      const dx = targetDrone.x - ship.x;
      const dy = targetDrone.y - ship.y;
      const dist = Math.max(1, Math.hypot(dx, dy));
      const ux = dx / dist;
      const uy = dy / dist;
      const standoff = 175;
      if (dist > standoff + 15) {
        const stepLen = Math.min(dist - standoff, escortDef.speed * dt);
        ship.x += ux * stepLen;
        ship.y += uy * stepLen;
      } else if (dist < standoff - 25) {
        const stepLen = Math.min(standoff - dist, escortDef.speed * 0.6 * dt);
        ship.x -= ux * stepLen;
        ship.y -= uy * stepLen;
      } else {
        ship.x += -uy * 35 * dt;
        ship.y += ux * 35 * dt;
      }
      ship.angle = Math.atan2(targetDrone.y - ship.y, targetDrone.x - ship.x);

      if (dist <= escortDef.weaponRange) {
        damageDrone(sys.drones, targetDrone, escortDef.weaponDps * dt);
        sys.beams.push({ kind: 'laser', x1: ship.x, y1: ship.y, x2: targetDrone.x, y2: targetDrone.y, color: '#4cc9c0' });
        if (targetDrone.hull <= 0) {
          ship.totalUnitsMoved += 1;
          ctx.pushEvent('success', `${ship.name} neutralized ${targetDrone.name}.`);
          ctx.onDroneDestroyed(targetDrone);
        }
      }
    } else {
      const patrolR = 95 + (seed % 3) * 18;
      const orbitAngle = basePhase + ctx.simTime * 0.95;
      const tx = anchor.x + Math.cos(orbitAngle) * patrolR;
      const ty = anchor.y + Math.sin(orbitAngle) * patrolR;
      const dx = tx - ship.x;
      const dy = ty - ship.y;
      const d = Math.hypot(dx, dy);
      const maxMove = escortDef.speed * dt;
      if (d <= maxMove || d < 1e-3) {
        ship.x = tx;
        ship.y = ty;
        ship.angle = normalizeAngle(orbitAngle + Math.PI / 2);
      } else {
        ship.x += (dx / d) * maxMove;
        ship.y += (dy / d) * maxMove;
        ship.angle = Math.atan2(dy, dx);
      }
    }
  }
}
