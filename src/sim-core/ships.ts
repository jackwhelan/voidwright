import { HULLS, MODULE_LIST, MODULES } from './catalog';
import type { CoreSlot, HullId, ModuleDef, PartPlace, PlayerState, Ship, ShipLayout, SlotType, StarterSlot } from './types';

/** Mirrors catalog/ship.go on the server. */

export const CORE_SLOTS: CoreSlot[] = ['drive', 'shield', 'scanner'];

/** What goes in a bay. */
export const BAY_SLOTS: SlotType[] = ['tank', 'hold', 'armour', 'booster', 'thrusters', 'ward'];

export const isStarter = (id: string): boolean => MODULES[id].tier === 1 && MODULES[id].cost === 0;

export function corePart(ship: Pick<Ship, 'core'>, slot: CoreSlot): ModuleDef {
  return MODULES[ship.core[slot] ?? ''] ?? MODULES[`${slot}_t1`];
}

/** The most hazard a system can have, and a ship can be rated for. */
export const WORST_HAZARD = 5;

/** The shield, the hull and the best ward together. Further wards add nothing. */
export function hazardRating(ship: Pick<Ship, 'chassis' | 'core' | 'bays'>): number {
  const ward = Math.max(0, ...modulesOf(ship.bays, 'ward').map((m) => m.hazardRating!));
  return Math.min(WORST_HAZARD, (corePart(ship, 'shield').hazardRating ?? 0) + (HULLS[ship.chassis] ?? HULLS.vesper).innateHazardRating + ward);
}

export function modulesOf(places: readonly string[], slot: SlotType): ModuleDef[] {
  return places.map((id) => MODULES[id]).filter((m) => m?.slot === slot);
}

/** Every module in the ship, without the free starter modules. */
export function fittedParts(ship: Pick<Ship, 'core' | 'mounts' | 'bays'>): string[] {
  return [...CORE_SLOTS.map((s) => ship.core[s] ?? ''), ...ship.mounts, ...ship.bays].filter(Boolean);
}

/** The one ship of a pilot on a server that still has one set of modules for all hulls. */
export function shipsFromModules(p: Pick<PlayerState, 'hullId' | 'equipped'>): Pick<PlayerState, 'shipId' | 'ships' | 'parts'> {
  const { mounts, bays } = HULLS[p.hullId];
  const fitted = (slot: StarterSlot) => (isStarter(p.equipped[slot]) ? '' : p.equipped[slot]);
  const places = (n: number, ids: string[]) => Array.from({ length: n }, (_, i) => ids[i] ?? '');
  const core = Object.fromEntries(CORE_SLOTS.map((s) => [s, fitted(s)]));
  const ship = { id: 1, chassis: p.hullId, core, mounts: places(mounts, [fitted('weapon'), fitted('mining')]), bays: places(bays, [fitted('tank')]) };
  return { shipId: 1, ships: [ship], parts: {} };
}

export function flownShip(p: Pick<PlayerState, 'ships' | 'shipId'>): Ship {
  return p.ships.find((s) => s.id === p.shipId) ?? p.ships[0];
}

export function partAt(ship: Ship, at: PartPlace): string {
  if (at.slot === 'mount') return ship.mounts[at.index] ?? '';
  if (at.slot === 'bay') return ship.bays[at.index] ?? '';
  return ship.core[at.slot] ?? '';
}

export function withPart(ship: Ship, at: PartPlace, id: string): Ship {
  const swap = (places: string[]) => places.map((old, i) => (i === at.index ? id : old));
  if (at.slot === 'mount') return { ...ship, mounts: swap(ship.mounts) };
  if (at.slot === 'bay') return { ...ship, bays: swap(ship.bays) };
  return { ...ship, core: { ...ship.core, [at.slot]: id } };
}

export const isHeavy = (chassis: HullId): boolean => HULLS[chassis]?.heavy ?? false;

/** Heavy ships take heavy parts, and no other ship does. Scanners and wards are the same for all. */
const fitsChassis = (m: ModuleDef, chassis: HullId): boolean => (isHeavy(chassis) ? m.heavy || isStarter(m.id) || m.slot === 'scanner' || m.slot === 'ward' : !m.heavy);

/** The modules that can go in a place of a ship. */
export function partsFor(at: PartPlace, chassis: HullId): ModuleDef[] {
  return MODULE_LIST.filter((m) => {
    if (!fitsChassis(m, chassis)) return false;
    if (at.slot === 'mount') return m.slot === 'mining' || m.slot === 'weapon';
    return at.slot === 'bay' ? BAY_SLOTS.includes(m.slot) : m.slot === at.slot;
  });
}

/** The other ship a part would come out of if there is no spare. */
export function shipWith(p: Parts, id: string, not: number): Ship | undefined {
  return p.parts[id] ? undefined : p.ships.find((s) => s.id !== not && !keepsParts(p, s) && fittedParts(s).includes(id));
}

export const sameLayout = (a: ShipLayout, b: ShipLayout): boolean =>
  CORE_SLOTS.every((s) => (a.core[s] ?? '') === (b.core[s] ?? '')) && a.mounts.join() === b.mounts.join() && a.bays.join() === b.bays.join();

/** What decides whose parts can be used. */
type Parts = Pick<PlayerState, 'ships' | 'parts' | 'dockedStationId'>;

/** Whether a ship's parts stay with it while another is fitted: it was left somewhere, is in the hangar of one that was,
 *  or is the big ship in flight around the one that is fitted. */
export const keepsParts = (p: Omit<Parts, 'parts'>, s: Ship): boolean =>
  !!s.place || p.ships.some((c) => c.carries?.includes(s.id) && c.place) || (!p.dockedStationId && isHeavy(s.chassis));

/** The parts of a layout that the pilot does not have on the ship, spare or on another ship, by how many. */
export function missingParts(p: Parts, layout: ShipLayout): Record<string, number> {
  const have: Record<string, number> = { ...p.parts };
  for (const id of p.ships.filter((s) => !keepsParts(p, s)).flatMap(fittedParts)) have[id] = (have[id] ?? 0) + 1;
  const missing: Record<string, number> = {};
  for (const id of fittedParts(layout)) {
    if (have[id]) have[id]--;
    else missing[id] = (missing[id] ?? 0) + 1;
  }
  return missing;
}
