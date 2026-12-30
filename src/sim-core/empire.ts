import { RESOURCES } from './catalog';
import { getOutpostUpgradeMaxLevel } from './phase1-catalog';
import { clampMarketMultiplier } from './exchange';
import { RULES } from './rules';
import type {
  AutomatedShip,
  ModularStructure,
  OutpostState,
  RelayLink,
  ResourceId,
  StarSystemDef,
} from './types';
import { starById } from './galaxy';
import { CORE_HOME_SYSTEM_ID, isResourceMineableInSecurity } from './universe';

export { clampMarketMultiplier };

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

export function isRelayLinked(
  a: StarSystemDef,
  b: StarSystemDef,
  structures: readonly RelayEnd[],
): boolean {
  if (a.id === b.id) return false;
  const ends = relayEnds(structures);
  return Math.hypot(a.x - b.x, a.y - b.y) <= Math.min(ends.get(a.id) ?? -1, ends.get(b.id) ?? -1);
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
