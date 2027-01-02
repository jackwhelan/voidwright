import drones from '../../server/internal/catalog/data/drones.json';
import { hashCoords, SeededRng } from './prng';
import type { DroneEntity, ResourceId, SimStateSnapshot, StarSystemDef } from './types';

export type DroneVariant = 'scout' | 'swarm' | 'marksman' | 'warden' | 'mender' | 'minelayer' | 'snare' | 'sentinel' | 'carrier' | 'hive_pylon' | 'hive_hangar' | 'hive_heart';

/** How likely there is a part in the wreck of a Hive ship. */
export interface DroneClass { id: string; name: string; chance: number }

export interface DroneDef {
  variant: DroneVariant;
  /** Parts of a stronghold have none. */
  class?: string;
  name: string;
  label: string;
  tip: string;
  /** Part of a Hive stronghold: it stays where it is. */
  fixed?: boolean;
  hull: number;
  shield: number;
  shieldRegen: number;
  /** Share of hull damage kept out, unless the weapon pierces it. */
  armour: number;
  radius: number;
  speed: number;
  aggroRange: number;
  /** How it flies while it hunts. */
  move: 'circle' | 'surround' | 'support' | 'circuit';
  standoff: number;
  dps: number;
  fireInterval: number;
  shotSpeed: number;
  weaponRange: number;
  /** It follows its target until `lockSec` before it fires. */
  beam?: { chargeSec: number; lockSec: number; cooldownSec: number; damage: number; length: number; width: number };
  /** Share of the damage to other drones kept out while its shield holds. */
  ward?: { radius: number; share: number };
  /** Nobody can jump or dock inside it. */
  hold?: { radius: number; behind: number };
  repair?: { range: number; hullPerSec: number };
  mines?: { everySec: number; armSec: number; lifeSec: number; radius: number; damage: number };
  pointDefence?: { range: number; everySec: number };
  data: number;
  loot: { id: ResourceId; min: number; max: number }[];
  /** What may be hidden in its wreck. */
  parts?: { id: ResourceId; weight: number }[];
}

export const DRONES = drones as unknown as {
  wreckMergeRange: number;
  /** What staying beside a wreck brings, and after how many seconds. */
  salvage: { dataSec: number; partSec: number };
  classes: DroneClass[];
  coverDistance: number;
  types: DroneDef[];
  groups: { hazard: number; weight: number; drones: DroneVariant[] }[];
};

export const DRONE_TYPES = Object.fromEntries(DRONES.types.map((d) => [d.variant, d])) as Record<DroneVariant, DroneDef>;

export const classOf = (v: DroneVariant): DroneClass | undefined => DRONES.classes.find((c) => c.id === DRONE_TYPES[v].class);

/** The same for every mine. */
export const MINES = DRONE_TYPES.minelayer.mines!;

const GUARD_SALT = 11055;

/**
 * The drones around the g-th derelict: the worst of the system at the first, and a Frontier
 * patrol at any other. Destroyed ones are included, so that the rest never change.
 */
export function guards(
  star: StarSystemDef,
  g: number,
  firstId: number,
  x: number,
  y: number,
  holdsRelic: (n: number) => boolean,
  returnedIds: readonly string[] = [],
): DroneEntity[] {
  const rng = new SeededRng(hashCoords(star.seed, g, 0, GUARD_SALT));
  const hive = star.trait === 'hive';
  const hazard = Math.min(5, (g === 0 || hive ? Math.max(star.hazardLevel, 1) : 1) + (g === 0 && hive ? 1 : 0));
  return crew(rng, pickGroup(rng, DRONES.groups, hazard), `${star.id}-drn`, firstId, x, y, x, y).map((dr, i) => {
    if (dr.variant === 'sentinel' && !returnedIds.includes(dr.id) && holdsRelic(firstId + i)) dr.loot.relic = 1;
    return dr;
  });
}

/** Draws one of the groups of a hazard level. */
export function pickGroup(rng: SeededRng, all: (typeof DRONES)['groups'], hazard: number): DroneVariant[] {
  const groups = all.filter((gr) => gr.hazard === hazard);
  let roll = rng.int(0, groups.reduce((n, gr) => n + gr.weight, 0) - 1);
  let pick = 0;
  while (roll >= groups[pick].weight) roll -= groups[pick++].weight;
  return groups[pick].drones;
}

/** New drones in a ring around x, y that belong to the group anchored at ax, ay. */
export function crew(
  rng: SeededRng,
  members: readonly DroneVariant[],
  idPrefix: string,
  firstId: number,
  x: number,
  y: number,
  ax: number,
  ay: number,
): DroneEntity[] {
  const turn = rng.range(0, Math.PI * 2);
  return members.map((variant, slot) => {
    const def = DRONE_TYPES[variant];
    const n = firstId + slot;
    const angle = turn + (slot / members.length) * Math.PI * 2;
    const fireCooldown = rng.range(0.2, 0.8);
    const loot: DroneEntity['loot'] = {};
    for (const l of def.loot) loot[l.id] = rng.int(l.min, l.max);
    return {
      id: `${idPrefix}${n}`,
      name: `${def.name} ${n + 1}`,
      variant,
      slot,
      x: x + Math.cos(angle) * 110,
      y: y + Math.sin(angle) * 110,
      vx: 0,
      vy: 0,
      angle,
      anchorX: ax,
      anchorY: ay,
      patrolRadius: 135,
      aggroRange: def.aggroRange,
      hull: def.hull,
      maxHull: def.hull,
      shield: def.shield,
      maxShield: def.shield,
      dps: def.dps,
      weaponRange: def.weaponRange,
      fireCooldown,
      speed: def.speed,
      loot,
    };
  });
}

/** A Warden whose shield still holds and covers a drone. It never covers a Warden. */
export function wardenOver(all: readonly DroneEntity[], drone: DroneEntity): DroneEntity | undefined {
  if (DRONE_TYPES[drone.variant].ward) return undefined;
  return all.find((w) => {
    const ward = DRONE_TYPES[w.variant].ward;
    return ward && w.shield > 0 && Math.hypot(w.x - drone.x, w.y - drone.y) <= ward.radius;
  });
}

/** Whether a Snare keeps the ship from jumping and docking. */
export function isHeld(snap: Pick<SimStateSnapshot, 'player' | 'activeSystem'>): boolean {
  const p = snap.player;
  return !p.jumpTransit && snap.activeSystem.drones.some((d) => {
    const hold = DRONE_TYPES[d.variant].hold;
    return hold && Math.hypot(d.x - p.x, d.y - p.y) <= hold.radius;
  });
}
