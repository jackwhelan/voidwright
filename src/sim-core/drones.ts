import drones from '../../server/internal/catalog/data/drones.json';
import { hashCoords, SeededRng } from './prng';
import { RULES } from './rules';
import type { DroneEntity, ResourceId, StarSystemDef } from './types';

export type DroneVariant = 'scout' | 'swarm' | 'marksman' | 'warden' | 'mender' | 'minelayer' | 'sentinel' | 'carrier';

export interface DroneDef {
  variant: DroneVariant;
  name: string;
  label: string;
  tip: string;
  hull: number;
  shield: number;
  shieldRegen: number;
  /** Share of hull damage kept out, unless the weapon pierces it. */
  armour: number;
  radius: number;
  speed: number;
  aggroRange: number;
  /** How it flies while it hunts: see `huntVelocity`. */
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
  repair?: { range: number; hullPerSec: number };
  mines?: { everySec: number; armSec: number; lifeSec: number; radius: number; damage: number };
  pointDefence?: { range: number; everySec: number };
  data: number;
  loot: { id: ResourceId; min: number; max: number }[];
}

export const DRONES = drones as unknown as {
  wreckMergeRange: number;
  coverDistance: number;
  types: DroneDef[];
  groups: { hazard: number; weight: number; drones: DroneVariant[] }[];
};

export const DRONE_TYPES = Object.fromEntries(DRONES.types.map((d) => [d.variant, d])) as Record<DroneVariant, DroneDef>;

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

/**
 * Hurts one of a system's drones. The multipliers are the weapon's against shields and hull, and
 * pierce is the share of armour it ignores. A Warden's cover keeps out part of it.
 */
export function damageDrone(
  all: readonly DroneEntity[],
  drone: DroneEntity,
  amount: number,
  shieldMult = 1,
  hullMult = 1,
  pierce: number = RULES.combat.turretPierce,
): void {
  drone.hitDelay = RULES.combat.hitDelaySec;
  const warden = wardenOver(all, drone);
  let rem = warden ? amount * (1 - DRONE_TYPES[warden.variant].ward!.share) : amount;
  if (drone.shield > 0) {
    const absorbed = Math.min(drone.shield, rem * shieldMult);
    drone.shield -= absorbed;
    rem -= absorbed / shieldMult;
  }
  drone.hull -= rem * hullMult * (1 - DRONE_TYPES[drone.variant].armour * (1 - pierce));
}

/** Where a drone wants to go while it hunts a player `dist` away. */
export function huntVelocity(
  all: readonly DroneEntity[],
  drone: DroneEntity,
  target: { x: number; y: number },
  dist: number,
  now: number,
): [number, number] {
  const def = DRONE_TYPES[drone.variant];
  const slot = drone.slot ?? 0;
  const d = Math.max(1, dist);
  const ux = (target.x - drone.x) / d;
  const uy = (target.y - drone.y) / d;
  const side = slot % 2 === 1 ? -1 : 1;
  const goTo = (x: number, y: number): [number, number] => {
    const gx = x - drone.x;
    const gy = y - drone.y;
    const g = Math.max(1, Math.hypot(gx, gy));
    const speed = Math.min(drone.speed, g * 3);
    return [(gx / g) * speed, (gy / g) * speed];
  };
  if (def.move === 'surround') {
    const a = (slot * Math.PI) / 3 + now * 0.6;
    return goTo(target.x + Math.cos(a) * def.standoff, target.y + Math.sin(a) * def.standoff);
  }
  if (def.move === 'circuit') {
    const a = Math.atan2(drone.y - drone.anchorY, drone.x - drone.anchorX) + side * 0.5;
    return goTo(drone.anchorX + Math.cos(a) * def.standoff, drone.anchorY + Math.sin(a) * def.standoff);
  }
  if (def.move === 'support') {
    const w = all.find((o) => DRONE_TYPES[o.variant].ward && o.anchorX === drone.anchorX && o.anchorY === drone.anchorY);
    if (w) {
      const l = Math.max(1, Math.hypot(w.x - target.x, w.y - target.y));
      const wx = (w.x - target.x) / l;
      const wy = (w.y - target.y) / l;
      const back = DRONES.coverDistance;
      return goTo(w.x + wx * back - wy * side * 40, w.y + wy * back + wx * side * 40);
    }
  }
  if (d > def.standoff + 26) return [ux * drone.speed, uy * drone.speed];
  if (d < def.standoff - 30) return [-ux * drone.speed * 0.65, -uy * drone.speed * 0.65];
  // Weave from side to side, so that shots have to be aimed.
  const strafe = drone.speed * RULES.combat.droneStrafeShare * (Math.sin(now * 1.3 + drone.anchorX + slot * 2) < 0 ? -1 : 1);
  return [-uy * strafe, ux * strafe];
}
