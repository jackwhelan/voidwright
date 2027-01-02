import { researchEffect, tune } from './research';
import {
  BASE_FUEL_PER_LY,
  HULLS,
  INSURANCE_POLICIES,
  gearValue,
  MODULES,
  RESOURCES,
} from './catalog';
import { corePart, fittedParts, flownShip, hazardRating, isHeavy, modulesOf } from './ships';
import { isHeld } from './drones';
import { isRelayLinked } from './empire';
import { LANDMARKS, type Landmarks, landmarksOf, withSky } from './landmarks';
import { starById } from './galaxy';
import { CORE_HOME_SYSTEM_ID } from './universe';
import { RULES } from './rules';
import type {
  MultiplayerSnapshotExt,
  WingView,
  ComputedShipStats,
  Gun,
  ModuleDef,
  SlotType,
  InsuranceTierId,
  JumpAssessment,
  MiningEstimate,
  ModularStructure,
  PlayerState,
  RelayFuelSource,
  Ship,
  RelayLink,
  ResearchId,
  ResearchMultiplier,
  ResourceId,
  SharedModularStructure,
  SimStateSnapshot,
  StarSystemDef,
  TuningStat,
} from './types';

/**
 * Superlinear hyperspace transit duration curve:
 * - Close intra-cluster jumps (~5-8.5 LY): ~4-7 seconds
 * - First Void Gulf crossings (~16-23 LY): ~25-41 seconds
 * - Deep T3/Meridian leaps (~40-52.8 LY): ~1m 40s - 2m 48s
 * - Longer ones, which need relays: 3 seconds more for each LY
 * - Relay-linked jumps: -70% duration (min 3s)
 */
export function computeJumpDurationSec(
  distanceLY: number,
  isGulfCrossing: boolean,
  relayLinked = false,
): number {
  const r = RULES.travel;
  const base = Math.max(
    r.minDurationSec,
    Math.round(
      r.durationBaseSec +
        r.durationPerLY * Math.pow(Math.max(0, Math.min(distanceLY, r.steadyFromLY)), r.durationExponent) +
        r.steadySecPerLY * Math.max(0, distanceLY - r.steadyFromLY) +
        (isGulfCrossing ? r.gulfExtraSec : 0),
    ),
  );
  return relayLinked ? Math.max(r.relayMinDurationSec, Math.round(base * r.relayDurationMult)) : base;
}

/** The fuel one jump burns, in whole units. */
export function jumpFuelCost(distanceLY: number, fuelPerLY: number, isGulfCrossing: boolean, relayLinked: boolean): number {
  const r = RULES.travel;
  const cost = Math.ceil(distanceLY * fuelPerLY * (isGulfCrossing ? r.gulfFuelMult : r.localFuelMult));
  return relayLinked ? Math.max(1, Math.ceil(cost * r.relayFuelMult)) : cost;
}

/** What one relay jump burns and how long it takes. */
export function relayLeg(from: StarSystemDef, to: StarSystemDef, fuelPerLY: number): { fuel: number; seconds: number } {
  const ly = Math.hypot(to.x - from.x, to.y - from.y);
  const gulf = from.clusterId !== to.clusterId;
  return { fuel: jumpFuelCost(ly, fuelPerLY, gulf, true), seconds: computeJumpDurationSec(ly, gulf, true) };
}

export interface RelayFill {
  /** What is left in the tank. */
  tank: number;
  deuterium: number;
  credits: number;
}

/** How one relay jump is fuelled: the tank first, then what the pilot chose. Null if that is not enough. */
export function fillRelay(tank: number, need: number, from?: RelayFuelSource): RelayFill | null {
  const short = need - tank;
  if (short <= 0) return { tank: -short, deuterium: 0, credits: 0 };
  const { deuteriumFuelYield } = RULES.services;
  if (from === 'deuterium') {
    const deuterium = Math.ceil(short / deuteriumFuelYield);
    return { tank: deuterium * deuteriumFuelYield - short, deuterium, credits: 0 };
  }
  if (from === 'credits') {
    const bought = Math.ceil(short);
    return { tank: bought - short, deuterium: 0, credits: Math.ceil(bought * RULES.travel.relayFuelPrice) };
  }
  return null;
}

export function formatEta(seconds: number): string {
  const s = Math.max(0, Math.ceil(seconds));
  if (s < 60) return `${s}s`;
  const mins = Math.floor(s / 60);
  const rem = s % 60;
  return `${mins}m ${rem.toString().padStart(2, '0')}s`;
}

/** Matches the server; toFixed rounds some values the other way. */
function roundTenth(v: number): number {
  return Math.round(v * 10) / 10;
}

/** How much of a part counts, by how many better ones of its kind there are. */
const shareOf = (shares: readonly number[], i: number): number => shares[Math.min(i, shares.length - 1)];

/** Missiles rank lower than their damage, because a rack runs empty. */
const weaponRank = (m: ModuleDef): number => m.weaponDps! * (m.magazine ? RULES.combat.missile.rankShare : 1);

/** Joins the weapons of each type into one. Mirrors Ship.Guns on the server. */
function gunsOf(mounts: readonly string[]): Gun[] {
  const weapons = modulesOf(mounts, 'weapon').sort((a, b) => weaponRank(b) - weaponRank(a));
  if (weapons.length === 0) weapons.push(MODULES.weapon_t1);
  const guns: Gun[] = [];
  weapons.forEach((m, i) => {
    let gun = guns.find((g) => g.type === m.weaponType);
    if (!gun) guns.push((gun = { type: m.weaponType!, count: 0, dps: 0, range: m.weaponRange!, fireInterval: m.weaponFireInterval!, magazine: m.magazine ?? 0 }));
    gun.count++;
    gun.dps += m.weaponDps! * shareOf(RULES.fitting.weaponShares, i);
  });
  return guns;
}

/** What the parts in the bays do together, apart from fuel tanks. Mirrors Ship.BayEffects on the server. */
function bayEffects(bays: readonly string[]) {
  const parts = bays.map((id) => MODULES[id]).filter(Boolean);
  const sum = (of: 'cargoBonus' | 'speedCost' | 'turnCost' | 'fuelCost') => parts.reduce((n, m) => n + (m[of] ?? 0), 0);
  // The best counts in full, and each after it less.
  const repeated = (slot: SlotType, of: 'hullBonus' | 'shieldMax' | 'speedBonus') =>
    modulesOf(bays, slot)
      .map((m) => m[of]!)
      .sort((a, b) => b - a)
      .reduce((n, v, i) => n + v * shareOf(RULES.fitting.repeatShares, i), 0);
  const push = 1 + repeated('thrusters', 'speedBonus');
  const most = RULES.fitting.maxSlowdown;
  return {
    cargo: sum('cargoBonus'),
    hull: repeated('armour', 'hullBonus'),
    shield: repeated('booster', 'shieldMax'),
    speed: push * (1 - Math.min(sum('speedCost'), most)),
    turn: push * (1 - Math.min(sum('turnCost'), most)),
    fuel: 1 + sum('fuelCost'),
  };
}

export function computeShipStats(
  ship: Pick<Ship, 'chassis' | 'core' | 'mounts' | 'bays'>,
  tuning: PlayerState['tuning'] = {},
  unlockedResearch: readonly ResearchId[] = [],
): ComputedShipStats {
  const hull = HULLS[ship.chassis] ?? HULLS.vesper;
  const drive = corePart(ship, 'drive');
  const scanner = corePart(ship, 'scanner');
  const shield = corePart(ship, 'shield');
  const lasers = modulesOf(ship.mounts, 'mining').sort((a, b) => b.miningYieldPerSec! - a.miningYieldPerSec!);
  if (lasers.length === 0) lasers.push(MODULES.mining_t1);
  const miningYield = lasers.reduce((sum, m, i) => sum + m.miningYieldPerSec! * shareOf(RULES.fitting.repeatShares, i), 0);
  const fuel = modulesOf(ship.bays, 'tank').reduce((sum, m) => sum + m.fuelCapacity!, hull.builtInFuel ?? 0);

  const effect = (key: ResearchMultiplier) => researchEffect(unlockedResearch, key);
  const tuned = (stat: TuningStat) => tune(tuning, stat);

  const guns = gunsOf(ship.mounts).map((g) => ({ ...g, dps: g.dps * hull.weaponDamageMult * effect('weapon') * tuned('weaponDps'), range: g.range * tuned('weaponRange') }));

  const bays = bayEffects(ship.bays);

  return {
    maxHull: Math.round((hull.maxHull + bays.hull) * tuned('maxHull')),
    maxShield: ((shield.shieldMax ?? 80) * hull.shieldMult + bays.shield) * tuned('maxShield'),
    shieldRegen: (shield.shieldRegen ?? 5) * hull.shieldRegenMult * tuned('shieldRegen'),
    maxSpeed: hull.baseSpeed * bays.speed * tuned('maxSpeed'),
    turnRate: hull.turnRate * bays.turn,
    cargoCapacity: Math.round((hull.cargoCapacity + bays.cargo) * tuned('cargo')),
    maxFuel: Math.max(fuel, MODULES.tank_t1.fuelCapacity!),
    jumpRangeLY: roundTenth((drive.jumpRangeLY ?? 10) * hull.jumpRangeMult * effect('jumpRange') * tuned('jumpRange')),
    scanRangeLY: roundTenth((scanner.scanRangeLY ?? 12) * hull.scanRangeMult * effect('scanRange')),
    hazardRating: hazardRating(ship),
    miningYieldPerSec: miningYield * hull.miningSpeedMult * effect('mining') * tuned('miningYield'),
    miningRange: lasers[0].miningRange! * tuned('miningRange'),
    guns,
    weaponType: guns[0].type,
    weaponDps: guns.reduce((sum, g) => sum + g.dps, 0),
    weaponRange: Math.max(...guns.map((g) => g.range)),
    weaponFireInterval: guns[0].fireInterval,
    magazine: Math.max(...guns.map((g) => g.magazine)),
    fuelPerLY: BASE_FUEL_PER_LY * hull.fuelEfficiencyMult * bays.fuel * tuned('fuelPerLY'),
    shieldDamage: tuned('shieldDamage') * RULES.combat.shieldMult[guns[0].type],
    hullDamage: tuned('hullDamage') * RULES.combat.hullMult[guns[0].type],
    totalAssetValue: fittedParts(ship).reduce((sum, id) => sum + gearValue(id), gearValue(hull.id)),
  };
}

export function computeCargoUsed(cargo: Partial<Record<ResourceId, number>>): number {
  let used = 0;
  for (const [id, qty] of Object.entries(cargo)) {
    if (!qty || !Number.isFinite(qty) || qty <= 0) continue;
    const res = RESOURCES[id as ResourceId];
    if (!res) continue;
    used += qty * res.volumePerUnit;
  }
  return Number(used.toFixed(1));
}

export interface JumpAssessmentInput {
  currentStar: StarSystemDef;
  targetStar: StarSystemDef | undefined;
  player: Pick<PlayerState, 'fuel' | 'jumpTransit' | 'credits' | 'hull'>;
  stats: Pick<ComputedShipStats, 'fuelPerLY' | 'jumpRangeLY' | 'maxHull'>;
  /** Whether the ship is at a black hole, which flings it further than its drive can. */
  atBlackHole: boolean;
  charted: boolean;
  structures: readonly ModularStructure[];
  relayLinks?: readonly RelayLink[];
  toll?: RelayToll;
}

export interface RelayToll {
  credits: number;
  owners: string[];
}

export function assessJumpCore(input: JumpAssessmentInput): JumpAssessment {
  const { currentStar, targetStar, player, stats, charted, structures, relayLinks, toll, atBlackHole } = input;
  if (!targetStar) {
    return {
      canJump: false,
      reason: 'Unknown system',
      reasons: ['Unknown system'],
      distanceLY: 0,
      fuelCost: 0,
      transitDurationSec: 0,
      durationSec: 0,
      hasReturnFuel: false,
      isGulfCrossing: false,
      isRelayLinked: false,
      hullCost: 0,
      tollCredits: 0,
      tollOwners: [],
    };
  }

  const relayLinked =
    isRelayLinked(currentStar, targetStar, structures) ||
    Boolean(
      relayLinks?.some(
        (l) =>
          (l.fromSystemId === currentStar.id && l.toSystemId === targetStar.id) ||
          (l.fromSystemId === targetStar.id && l.toSystemId === currentStar.id),
      ),
    );

  const distanceLY = Math.hypot(targetStar.x - currentStar.x, targetStar.y - currentStar.y);
  const isGulfCrossing = targetStar.clusterId !== currentStar.clusterId;

  if (player.jumpTransit) {
    const r = 'Already in lightspeed transit';
    return {
      canJump: false,
      reason: r,
      reasons: [r],
      distanceLY,
      fuelCost: 0,
      transitDurationSec: 0,
      durationSec: 0,
      hasReturnFuel: false,
      isGulfCrossing,
      isRelayLinked: relayLinked,
      hullCost: 0,
      tollCredits: 0,
      tollOwners: [],
    };
  }

  if (targetStar.id === currentStar.id) {
    const r = 'Already in system';
    return {
      canJump: false,
      reason: r,
      reasons: [r],
      distanceLY: 0,
      fuelCost: 0,
      transitDurationSec: 0,
      durationSec: 0,
      hasReturnFuel: true,
      isGulfCrossing: false,
      isRelayLinked: false,
      hullCost: 0,
      tollCredits: 0,
      tollOwners: [],
    };
  }

  // A black hole flings a ship to places its drive cannot reach, charted or not. The drive does
  // its part, and the black hole the rest.
  const { flingLY, hullShare } = LANDMARKS.blackHole;
  const fling = atBlackHole && !relayLinked && distanceLY > stats.jumpRangeLY && distanceLY <= flingLY;
  const hullCost = fling ? Math.round(stats.maxHull * hullShare) : 0;
  const fuelCost = jumpFuelCost(fling ? stats.jumpRangeLY : distanceLY, stats.fuelPerLY, isGulfCrossing, relayLinked);
  const transitDurationSec = computeJumpDurationSec(distanceLY, isGulfCrossing, relayLinked || fling);

  const reasons: string[] = [];
  if (!charted && !fling) {
    reasons.push('Uncharted — upgrade Deep Scanner and run Ping');
  }
  if (fling && player.hull <= hullCost) {
    reasons.push(`Your hull would not survive the black hole (need more than ${hullCost})`);
  }
  if (!relayLinked && !fling && distanceLY > stats.jumpRangeLY) {
    reasons.push(`Out of jump range (${distanceLY.toFixed(1)} LY > ${stats.jumpRangeLY.toFixed(1)} LY)`);
  }
  if (player.fuel < fuelCost) {
    reasons.push(`Insufficient fuel (need ${fuelCost}, have ${Math.floor(player.fuel)})`);
  }
  const tollCredits = relayLinked ? (toll?.credits ?? 0) : 0;
  if (player.credits < tollCredits) {
    reasons.push(`Cannot afford relay toll (need ${tollCredits.toLocaleString()} cr)`);
  }

  const canJump = reasons.length === 0;
  return {
    canJump,
    reason: canJump ? null : reasons[0],
    reasons,
    distanceLY,
    fuelCost,
    transitDurationSec,
    durationSec: transitDurationSec,
    hasReturnFuel: canJump && !fling ? player.fuel >= fuelCost * 2 : false,
    isGulfCrossing,
    isRelayLinked: relayLinked,
    hullCost,
    tollCredits,
    tollOwners: relayLinked ? (toll?.owners ?? []) : [],
  };
}

type StationsSeen = Pick<SimStateSnapshot, 'structures' | 'multiplayer' | 'gameStations'>;
const NO_STATIONS: SharedModularStructure[] = [];

/** The stations that others can use: those of pilots online, the pilot's own among them, and those the game runs. */
export const sharedStations = (snap: Pick<SimStateSnapshot, 'multiplayer' | 'gameStations'>): SharedModularStructure[] =>
  snap.multiplayer?.sharedStructures ?? snap.gameStations ?? NO_STATIONS;

/** Who else flies here. Only a test wing does in solo. */
export const flyers = (snap: Pick<SimStateSnapshot, 'multiplayer' | 'testWing'>): WingView | undefined => snap.multiplayer ?? snap.testWing;

export const isFriend = (mp: Pick<MultiplayerSnapshotExt, 'friends'> | undefined, playerId: string): boolean => mp?.friends?.some((f) => f.playerId === playerId) ?? false;

/** Whether the pilot may dock at a station of another and use what it has. Mirrors mayUseLocked in server/internal/sim/friends.go. */
export const mayUse = (snap: Pick<SimStateSnapshot, 'multiplayer'>, s: SharedModularStructure): boolean =>
  s.accessMode === 'PUBLIC' || (s.accessMode === 'FRIENDS' && isFriend(snap.multiplayer, s.ownerId));

let spaced: { of: SharedModularStructure[]; list: SharedModularStructure[] } | null = null;
/** The same list for as long as nothing changed, as the map plans its route again with a new one. */
function stationsInSpace(all: SharedModularStructure[]): SharedModularStructure[] {
  if (spaced?.of !== all) spaced = { of: all, list: all.some((s) => s.planetId) ? all.filter((s) => !s.planetId) : all };
  return spaced.list;
}

/** The spaceports on a planet that the pilot may use, their own first. */
export const portsOn = (snap: Pick<SimStateSnapshot, 'multiplayer' | 'gameStations' | 'outposts'>, planetId: string): SharedModularStructure[] => {
  const mine = (s: SharedModularStructure) => snap.outposts.some((o) => o.planetId === planetId && o.hex !== undefined && s.id === `port:${planetId}:${o.hex}`);
  return sharedStations(snap).filter((s) => s.planetId === planetId).sort((a, b) => Number(mine(b)) - Number(mine(a)));
};

/** Every station in space, each one once. Spaceports stand on planets. */
export const allStations = (snap: StationsSeen): (ModularStructure | SharedModularStructure)[] => {
  const shared = stationsInSpace(sharedStations(snap));
  if (!shared.length) return snap.structures;
  return snap.multiplayer ? shared : [...snap.structures, ...shared];
};

/**
 * Tolls due for a relay jump, one per end of the link. An end is free when you or a friend own a relay there
 * or it is the Cradle Prime anchor or a repaired Precursor relay; otherwise the cheapest public relay in that system is used.
 * Mirrors relayTollsLocked in server/internal/sim/tolls.go.
 */
export function getRelayToll(
  snap: StationsSeen & { repairedRelays?: readonly string[] },
  fromSystemId: string,
  toSystemId: string,
): RelayToll {
  const toll: RelayToll = { credits: 0, owners: [] };
  for (const sysId of [fromSystemId, toSystemId]) {
    if (sysId === CORE_HOME_SYSTEM_ID || snap.repairedRelays?.includes(sysId)) continue;
    if (snap.structures.some((s) => s.systemId === sysId && s.hasJumpRelay)) continue;
    const relays = sharedStations(snap).filter((s) => s.systemId === sysId && s.hasJumpRelay && mayUse(snap, s));
    if (relays.some((s) => isFriend(snap.multiplayer, s.ownerId))) continue;
    const cheapest = relays
      .reduce<SharedModularStructure | null>((best, s) => (!best || s.tollCredits < best.tollCredits ? s : best), null);
    if (!cheapest || cheapest.tollCredits <= 0) continue;
    toll.credits += cheapest.tollCredits;
    if (!toll.owners.includes(cheapest.ownerCallsign)) toll.owners.push(cheapest.ownerCallsign);
  }
  return toll;
}

const HELD = 'A Snare keeps you from jumping. Destroy it, or fly out of its circle';

export function assessJumpFromSnapshot(snap: SimStateSnapshot, targetSystemId: string): JumpAssessment {
  const targetStar = starById(snap.knownStars, targetSystemId);
  const assess = assessJumpCore({
    currentStar: snap.activeSystem.star,
    targetStar,
    player: snap.player,
    stats: snap.stats,
    charted: snap.chartedSystemIds.has(targetSystemId),
    structures: snap.structures,
    relayLinks: snap.relayLinks,
    atBlackHole: landmarksIn(snap).sites.get(snap.activeSystem.star.id) === 'black_hole',
    toll: getRelayToll(snap, snap.activeSystem.star.id, targetSystemId),
  });
  if (isHeld(snap)) return { ...assess, canJump: false, reason: HELD, reasons: [HELD, ...assess.reasons] };
  if (!snap.instantJump || !snap.chartedSystemIds.has(targetSystemId) || targetSystemId === snap.activeSystem.star.id) return assess;
  return {
    ...assess, canJump: true, reason: null, reasons: [], fuelCost: 0, transitDurationSec: 0, durationSec: 0,
    hasReturnFuel: true, hullCost: 0, tollCredits: 0, tollOwners: [],
  };
}

export function estimateMiningFromSnapshot(
  snap: Pick<SimStateSnapshot, 'activeSystem' | 'player' | 'unlockedResearch'> & {
    stats?: ComputedShipStats;
    cargoUsed?: number;
  },
  asteroidId: string,
): MiningEstimate | null {
  const ast = snap.activeSystem.asteroids.find((a) => a.id === asteroidId);
  if (!ast || ast.amount <= 0) return null;

  const stats = snap.stats ?? computeShipStats(flownShip(snap.player), snap.player.tuning, snap.unlockedResearch);
  const cargoUsed = snap.cargoUsed ?? computeCargoUsed(snap.player.cargo);
  const res = RESOURCES[ast.resourceId];
  const perSec = stats.miningYieldPerSec * (res.hidden ? RULES.deepVeins.mineShare : 1);
  const freeVol = Math.max(0, stats.cargoCapacity - cargoUsed);
  const unitsToFillCargo = Math.floor(freeVol / res.volumePerUnit);
  const dist = Math.hypot(ast.x - snap.player.x, ast.y - snap.player.y);
  const inRange = dist <= stats.miningRange;
  const isActivelyMining = snap.player.order.type === 'MINE' && snap.player.order.targetId === ast.id;
  const remainder = isActivelyMining && inRange ? snap.player.miningRemainder : 0;
  const approachSec =
    isActivelyMining && !inRange ? Math.max(0, (dist - stats.miningRange) / stats.maxSpeed) : 0;

  const secondsToFull =
    unitsToFillCargo <= 0
      ? 0
      : approachSec + Math.max(0, unitsToFillCargo - remainder) / perSec;
  const secondsToDeplete =
    approachSec + Math.max(0, ast.amount - remainder) / perSec;

  return {
    targetId: ast.id,
    inRange,
    unitsToFillCargo,
    secondsToFull,
    secondsToDeplete,
    depletesBeforeFull: unitsToFillCargo > 0 && ast.amount < unitsToFillCargo,
  };
}

/** What a policy costs now, and the ship value it will cover. What was paid for the same policy counts towards a bigger one. */
export function quoteInsurance(
  p: Pick<PlayerState, 'insuranceTier' | 'insuredFor'>,
  tierId: InsuranceTierId,
  value: number,
): { cost: number; insured: number } {
  const { premiumRate } = INSURANCE_POLICIES[tierId];
  if (premiumRate === 0) return { cost: 0, insured: 0 };
  const premium = (v: number) => Math.round(v * premiumRate);
  if (p.insuranceTier !== tierId) return { cost: premium(value), insured: value };
  const insured = Math.max(value, p.insuredFor);
  return { cost: premium(insured) - premium(p.insuredFor), insured };
}

/** A share of the ship's value, up to the value that was insured. */
export function insurancePayout(insuredFor: number, value: number): number {
  return Math.floor(Math.min(value, insuredFor) * RULES.insurance.payShare);
}

export function quoteInsuranceFromSnapshot(
  snap: Pick<SimStateSnapshot, 'player' | 'unlockedResearch'> & { stats?: ComputedShipStats },
  tierId: InsuranceTierId,
): number {
  if (!INSURANCE_POLICIES[tierId]) return 0;
  const stats = snap.stats ?? computeShipStats(flownShip(snap.player), snap.player.tuning, snap.unlockedResearch);
  return quoteInsurance(snap.player, tierId, stats.totalAssetValue).cost;
}

const NO_LANDMARKS: Landmarks = { sites: new Map(), nebulae: [], clouded: new Map() };
let changed = { key: '', marks: NO_LANDMARKS };

/** The landmarks of the world being played. A server from before landmarks has none. */
export function landmarksIn(snap: SimStateSnapshot): Landmarks {
  if (!snap.repairedRelays) return NO_LANDMARKS;
  const changes = snap.sky?.changes ?? [];
  if (!changes.length) return landmarksOf(snap.worldSeed);
  const key = `${snap.worldSeed}|${changes.map((c) => c.kind + c.systemId + (c.untilMs ?? '')).join()}`;
  if (changed.key !== key) changed = { key, marks: withSky(landmarksOf(snap.worldSeed), snap.worldSeed, changes) };
  return changed.marks;
}

/** How far a ping reaches from where the pilot is. */
export function scanRangeHere(snap: SimStateSnapshot): number {
  const clouded = landmarksIn(snap).clouded.has(snap.currentSystemId);
  return snap.stats.scanRangeLY * (clouded ? LANDMARKS.nebula.scanMult : 1);
}

/** Whether a policy reaches this star (Core is always towed for free). */
export function isInsuredAt(star: Pick<StarSystemDef, 'security' | 'distanceLY'>, tierId: InsuranceTierId): boolean {
  return star.security === 'CORE' || star.distanceLY <= INSURANCE_POLICIES[tierId].maxDistanceLY;
}

/** Warns when the ship would be lost for good at the target star; null if covered or nothing is at stake. */
export function getInsuranceWarning(
  snap: Pick<SimStateSnapshot, 'player' | 'activeSystem'>,
  star: StarSystemDef,
): { message: string; leavingCoverage: boolean } | null {
  const p = snap.player;
  const waits = p.insuredFor > 0 && p.claimWaitSec > 0;
  const covered = (s: StarSystemDef) => s.security === 'CORE' || (isInsuredAt(s, p.insuranceTier) && !waits);
  if (covered(star)) return null;
  const ship = flownShip(p);
  if (isHeavy(ship.chassis)) return null; // never lost, only crippled
  // Only the free starter ship aboard: dying uninsured replaces it like for like.
  if (HULLS[ship.chassis].cost === 0 && fittedParts(ship).length === 0) return null;
  const policy = INSURANCE_POLICIES[p.insuranceTier];
  const cause =
    p.insuranceTier === 'none'
      ? 'No insurance'
      : isInsuredAt(star, p.insuranceTier)
        ? `Insurance pays for another ${HULLS[ship.chassis].name} in ${Math.ceil(p.claimWaitSec / 3600)} h`
      : `${policy.name} covers ${policy.maxDistanceLY} LY; ${star.name} is ${star.distanceLY.toFixed(1)} LY from Cradle Prime`;
  return {
    message: `${cause}. If destroyed there, your ship and its fittings are lost for good.`,
    leavingCoverage: covered(snap.activeSystem.star),
  };
}
