import { RULES } from './rules';
import { RESOURCE_LIST, RESOURCES } from './catalog';
import { guards } from './drones';
import { hashCoords, hashString, SeededRng } from './prng';
import type {
  ActiveSystemState,
  AsteroidNode,
  ClusterSummary,
  Ring,
  DerelictEntity,
  DroneEntity,
  HazardType,
  PlanetBody,
  ResourceId,
  SecurityZone,
  StarSystemDef,
  StationEntity,
  SystemDelta,
} from './types';

const STAR_PREFIXES = [
  'Vela', 'Kestrel', 'Aurelia', 'Sable', 'Cinder', 'Orrery', 'Helios',
  'Marrow', 'Vespera', 'Caldera', 'Nadir', 'Tarsus', 'Boreal', 'Thule',
  'Kessler', 'Arctis', 'Cygnus', 'Pyre', 'Draco', 'Solace', 'Verge', 'Omen',
];

const STAR_SUFFIXES = [
  'Prime', 'Reach', 'Drift', 'Gate', 'Basin', 'Hollow', 'Spire',
  'Crossing', 'Shallows', 'Cairn', 'Relay', 'Vault', 'Rift', 'Skerry',
  'Anchor', 'Point', 'Vigil', 'Step', 'Crown', 'Watch',
];

export const CLUSTER_NAMES = [
  'Vela Reach',
  'Ashen Drift',
  'Kestrel Rim',
  'Orrery Shoals',
  'Sable Expanse',
  'Caldera Verge',
  'Nadir Archipelago',
  'Boreal Shallows',
  'Kessler Margin',
  'Thule Basin',
  'Cygnus Hollow',
  'Pyre Crown',
];

const STAR_COLORS = ['#f4d58d', '#f6b36b', '#d9e6f2', '#9ec5e8', '#e88b6d'];
const PLANET_COLORS = ['#7c8fa3', '#b8865b', '#56787e', '#9c6654', '#5c7c9e', '#8f7d64'];
const PLANET_CLASSES = ['Rocky Barren', 'Silicate Rim', 'Cryo-Crust', 'Gas Dwarf', 'Iron Core', 'Tidal Arid'];

/** How far apart clusters are, before they are shifted about. */
export const CELL_LY = RULES.galaxy.cellLY;

const CELL_SALT = 40429;

export const CORE_HOME_SYSTEM_ID = 'core-0';

/**
 * Single source of truth for resources legally mineable in a given security zone.
 */
export function isResourceMineableInSecurity(resourceId: ResourceId, security: SecurityZone): boolean {
  return RESOURCES[resourceId]?.mineableIn.includes(security) ?? false;
}

function derivePlanetResources(
  security: SecurityZone,
  classification: string,
  planetRng: SeededRng,
): { primaryResource: ResourceId; secondaryResource: ResourceId; richness: number } {
  let primaryResource: ResourceId;
  let secondaryResource: ResourceId;

  if (security === 'CORE') {
    switch (classification) {
      case 'Iron Core':
        primaryResource = 'ferrite';
        secondaryResource = 'silicate';
        break;
      case 'Rocky Barren':
        primaryResource = 'ferrite';
        secondaryResource = 'deuterium';
        break;
      case 'Silicate Rim':
        primaryResource = 'silicate';
        secondaryResource = 'ferrite';
        break;
      case 'Tidal Arid':
        primaryResource = 'silicate';
        secondaryResource = 'deuterium';
        break;
      case 'Cryo-Crust':
        primaryResource = 'deuterium';
        secondaryResource = 'silicate';
        break;
      case 'Gas Dwarf':
      default:
        primaryResource = 'deuterium';
        secondaryResource = 'ferrite';
        break;
    }
  } else if (security === 'FRONTIER') {
    switch (classification) {
      case 'Gas Dwarf':
      case 'Rocky Barren':
        primaryResource = 'helion3';
        secondaryResource = 'deuterium';
        break;
      case 'Tidal Arid':
      case 'Iron Core':
        primaryResource = 'helion3';
        secondaryResource = 'silicate';
        break;
      case 'Silicate Rim':
        primaryResource = 'silicate';
        secondaryResource = 'helion3';
        break;
      case 'Cryo-Crust':
      default:
        primaryResource = 'deuterium';
        secondaryResource = 'helion3';
        break;
    }
  } else {
    switch (classification) {
      case 'Rocky Barren':
        primaryResource = 'aetherite';
        secondaryResource = 'deuterium';
        break;
      case 'Gas Dwarf':
        primaryResource = 'helion3';
        secondaryResource = 'aetherite';
        break;
      case 'Cryo-Crust':
        primaryResource = 'deuterium';
        secondaryResource = 'aetherite';
        break;
      case 'Iron Core':
      case 'Tidal Arid':
      case 'Silicate Rim':
      default:
        primaryResource = 'aetherite';
        secondaryResource = 'helion3';
        break;
    }
  }

  const richness = Math.round(planetRng.range(0.85, 1.45) * 100) / 100;
  return { primaryResource, secondaryResource, richness };
}

/** How crowded the galaxy is at a point, from 0 between the arms to 1 in an arm or the middle. */
export function galaxyDensity(x: number, y: number): number {
  const g = RULES.galaxy;
  const r = Math.max(1, Math.hypot(x, y));
  // How far around from an arm: 0 on it, 0.5 halfway to the next.
  const turn = (g.arms * (Math.atan2(y, x) - g.twist * Math.log(r / g.bulgeLY))) / (2 * Math.PI);
  const wave = 0.5 + 0.5 * Math.cos(2 * Math.PI * turn);
  const bulge = Math.max(0, Math.min(1, (g.bulgeEndLY - r) / (g.bulgeEndLY - g.bulgeLY)));
  // One thin string of clusters across each gap, by the shortest way.
  const gap = ((Math.floor(turn) % g.arms) + g.arms) % g.arms;
  const middle = g.crossingsLY[gap] * Math.exp(-g.crossingSlant * (turn - Math.floor(turn) - 0.5));
  if (Math.abs(r - middle) < g.crossingLY / 2) return 1;
  // Close in, the arms would be too thin to follow.
  return Math.max(bulge, wave ** (g.armPower * Math.min(1, r / g.armFullLY)));
}

/** Shifts places in slow waves, so that clusters do not stand in rows. */
function bend(x: number, y: number): [number, number] {
  const { bendLY, bendScaleLY: scale, bulgeLY } = RULES.galaxy;
  const most = bendLY * Math.max(0, Math.min(1, (Math.hypot(x, y) - bulgeLY) / 200));
  return [x + most * Math.sin(y / scale + x / (3 * scale)), y + most * Math.sin(x / scale - y / (3 * scale))];
}

/** The middle of the cluster in a map cell, or null if the cell is empty. `rng` continues its random sequence. */
export function clusterSpot(worldSeed: number, gx: number, gy: number): { x: number; y: number; ly: number; density: number; rng: SeededRng } | null {
  const g = RULES.galaxy;
  const rng = new SeededRng(hashCoords(worldSeed, gx, gy, CELL_SALT));
  const [x, y] = bend(gx * g.cellLY + rng.range(-g.jitterLY, g.jitterLY), gy * g.cellLY + rng.range(-g.jitterLY, g.jitterLY));
  const ly = Math.hypot(x, y);
  if (ly < 48 || ly > g.radiusLY) return null; // the first clusters stand in the middle, with a Void Gulf around them
  const density = galaxyDensity(x, y);
  return rng.next() > g.gapChance + (1 - g.gapChance) * density ? null : { x, y, ly, density, rng };
}

export interface GeneratedUniverse {
  stars: Map<string, StarSystemDef>;
  clusters: ClusterSummary[];
}

/**
 * Generates the deterministic Star-Cluster Archipelago around (0, 0).
 * Cell (0,0) is always the safe Cradle Core cluster.
 * Surrounding rings generate distinct star clusters separated by wide, hazardous Void Gulfs.
 * generateGalaxy adds the rest of the disc.
 */
export function generateArchipelago(worldSeed: number, cellRadius = RULES.map.cellRadius): GeneratedUniverse {
  const stars = new Map<string, StarSystemDef>();
  const clusters: ClusterSummary[] = [];

  // 1. Cradle Core Cluster at (0, 0) — safe learning zone (~0 to 9 LY)
  const coreCluster = generateCoreCluster(worldSeed);
  clusters.push(coreCluster.summary);
  for (const s of coreCluster.stars) stars.set(s.id, s);

  // 2. Hand-paced Inner Gulf Ring (3 distinct outer clusters across the First & Second Void Gulfs)
  // Using deterministic angle offsets from worldSeed so every seed feels fresh while guaranteeing
  // crisp Phase 0 progression pacing (Vela Reach ~21 LY, Ashen Drift ~31 LY, Kestrel Rim ~36 LY).
  const ringRng = new SeededRng(hashCoords(worldSeed, 11, 23, 7));
  const baseAngle = ringRng.range(0, Math.PI * 2);

  const innerRingSpecs: Array<{
    id: string;
    name: string;
    angleOffset: number;
    distLY: number;
    starCount: number;
    hazardLevel: number;
    hazardType: HazardType;
    security: SecurityZone;
  }> = [
    {
      id: 'cluster-vela',
      name: 'Vela Reach',
      angleOffset: 0.15,
      distLY: 27.5,
      starCount: 5,
      hazardLevel: 1,
      hazardType: 'RADIATION',
      security: 'FRONTIER',
    },
    {
      id: 'cluster-ashen',
      name: 'Ashen Drift',
      angleOffset: 2.25,
      distLY: 38.5,
      starCount: 5,
      hazardLevel: 2,
      hazardType: 'GRAV_SHEAR',
      security: 'DEEP_VOID',
    },
    {
      id: 'cluster-kestrel',
      name: 'Kestrel Rim',
      angleOffset: 4.35,
      distLY: 30.5,
      starCount: 5,
      hazardLevel: 1,
      hazardType: 'RADIATION',
      security: 'FRONTIER',
    },
  ];

  for (let i = 0; i < innerRingSpecs.length; i++) {
    const spec = innerRingSpecs[i];
    const angle = baseAngle + spec.angleOffset + ringRng.range(-0.16, 0.16);
    const cx = Math.cos(angle) * spec.distLY;
    const cy = Math.sin(angle) * spec.distLY;
    const generated = generateClusterAt(
      worldSeed,
      spec.id,
      spec.name,
      i + 1,
      0,
      cx,
      cy,
      spec.starCount,
      spec.security,
      spec.hazardLevel,
      spec.hazardType,
    );
    clusters.push(generated.summary);
    for (const s of generated.stars) stars.set(s.id, s);
  }

  // 3. The clusters nearest to them, which belong to no region
  for (let gx = -cellRadius; gx <= cellRadius; gx++) {
    for (let gy = -cellRadius; gy <= cellRadius; gy++) {
      const spot = clusterSpot(worldSeed, gx, gy);
      if (!spot) continue;
      const nameIdx = hashCoords(worldSeed, gx, gy, 31) % CLUSTER_NAMES.length;
      const hazardLevel = spot.ly > 62 ? 3 : 2;
      const generated = generateClusterAt(
        worldSeed,
        `cell_${gx}_${gy}`,
        `${CLUSTER_NAMES[nameIdx]} ${Math.abs(gx * 3 + gy * 7) + 1}`,
        gx,
        gy,
        spot.x,
        spot.y,
        spot.rng.int(4, 6),
        'DEEP_VOID',
        hazardLevel,
        hazardLevel >= 3 ? 'ION_STORM' : 'GRAV_SHEAR',
      );
      clusters.push(generated.summary);
      for (const s of generated.stars) stars.set(s.id, s);
    }
  }

  return { stars, clusters };
}

function generateCoreCluster(worldSeed: number): { stars: StarSystemDef[]; summary: ClusterSummary } {
  const rng = new SeededRng(hashCoords(worldSeed, 0, 0, 1));
  const coreNames = [
    'Cradle Prime',
    'Anvil Belt',
    'Ochre Gate',
    'Loom Reach',
    'Skerry Watch',
    'Meridian Edge',
  ];

  // Cradle Prime at exact origin (0,0), surrounded by 5 evenly spaced inner Core stars (~6.5 - 8.5 LY)
  const stars: StarSystemDef[] = [];
  stars.push({
    id: CORE_HOME_SYSTEM_ID,
    name: coreNames[0],
    clusterId: 'cluster-core',
    clusterName: 'Cradle Core',
    x: 0,
    y: 0,
    distanceLY: 0,
    starColor: '#f4d58d',
    starRadius: 34,
    security: 'CORE',
    hazardType: 'NONE',
    hazardLevel: 0,
    hasCoreStation: true,
    neighbors: [],
    seed: hashString(`${worldSeed}:core-0`),
  });

  for (let i = 1; i < coreNames.length; i++) {
    const angle = ((i - 1) / (coreNames.length - 1)) * Math.PI * 2 + rng.range(-0.22, 0.22);
    const radius = rng.range(6.4, 8.6);
    const x = Math.cos(angle) * radius;
    const y = Math.sin(angle) * radius;
    stars.push({
      id: `core-${i}`,
      name: coreNames[i],
      clusterId: 'cluster-core',
      clusterName: 'Cradle Core',
      x,
      y,
      distanceLY: Math.hypot(x, y),
      starColor: rng.pick(STAR_COLORS),
      starRadius: rng.range(26, 33),
      security: 'CORE',
      hazardType: 'NONE',
      hazardLevel: 0,
      hasCoreStation: false,
      neighbors: [],
      seed: hashString(`${worldSeed}:core-${i}`),
    });
  }

  connectClusterStars(stars);

  return {
    stars,
    summary: {
      id: 'cluster-core',
      name: 'Cradle Core',
      cx: 0,
      cy: 0,
      centerX: 0,
      centerY: 0,
      distanceLY: 0,
      security: 'CORE',
      hazardLevel: 0,
      starIds: stars.map((s) => s.id),
    },
  };
}

export function generateClusterAt(
  worldSeed: number,
  clusterId: string,
  clusterName: string,
  cx: number,
  cy: number,
  centerX: number,
  centerY: number,
  starCount: number,
  security: SecurityZone,
  hazardLevel: number,
  hazardType: HazardType,
): { stars: StarSystemDef[]; summary: ClusterSummary } {
  const rng = new SeededRng(hashString(`${worldSeed}:${clusterId}`));
  const stars: StarSystemDef[] = [];
  const usedNames = new Set<string>();

  for (let i = 0; i < starCount; i++) {
    const angle = (i / starCount) * Math.PI * 2 + rng.range(-0.35, 0.35);
    const spread = i === 0 ? rng.range(0.5, 2.0) : rng.range(3.8, 6.8);
    const x = centerX + Math.cos(angle) * spread;
    const y = centerY + Math.sin(angle) * spread;

    let name = '';
    for (let attempt = 0; attempt < 8; attempt++) {
      const candidate = `${rng.pick(STAR_PREFIXES)} ${rng.pick(STAR_SUFFIXES)}`;
      if (!usedNames.has(candidate)) {
        name = candidate;
        break;
      }
    }
    if (!name) name = `${clusterName} ${i + 1}`;
    usedNames.add(name);

    const id = `${clusterId}-${i}`;
    stars.push({
      id,
      name,
      clusterId,
      clusterName,
      x,
      y,
      distanceLY: Math.hypot(x, y),
      starColor: rng.pick(STAR_COLORS),
      starRadius: rng.range(26, 36),
      security,
      hazardType,
      hazardLevel,
      hasCoreStation: false,
      neighbors: [],
      seed: hashString(`${worldSeed}:${id}`),
    });
  }

  connectClusterStars(stars);

  return {
    stars,
    summary: {
      id: clusterId,
      name: clusterName,
      cx,
      cy,
      centerX,
      centerY,
      distanceLY: Math.hypot(centerX, centerY),
      security,
      hazardLevel,
      starIds: stars.map((s) => s.id),
    },
  };
}

/** Builds a clean MST + 1 extra loop edge inside a cluster so intra-cluster links look organic. */
function connectClusterStars(stars: StarSystemDef[]): void {
  if (stars.length <= 1) return;
  const connected = new Set<number>([0]);
  const addLink = (aIdx: number, bIdx: number) => {
    const a = stars[aIdx];
    const b = stars[bIdx];
    if (!a.neighbors.includes(b.id)) a.neighbors.push(b.id);
    if (!b.neighbors.includes(a.id)) b.neighbors.push(a.id);
  };

  while (connected.size < stars.length) {
    let bestA = -1;
    let bestB = -1;
    let bestDist = Infinity;
    for (const aIdx of connected) {
      for (let bIdx = 0; bIdx < stars.length; bIdx++) {
        if (connected.has(bIdx)) continue;
        const d = Math.hypot(stars[aIdx].x - stars[bIdx].x, stars[aIdx].y - stars[bIdx].y);
        if (d < bestDist) {
          bestDist = d;
          bestA = aIdx;
          bestB = bIdx;
        }
      }
    }
    if (bestA >= 0 && bestB >= 0) {
      addLink(bestA, bestB);
      connected.add(bestB);
    } else {
      break;
    }
  }

  // Add one secondary loop link for tactical routing inside the cluster
  if (stars.length >= 4) {
    let bestA = -1;
    let bestB = -1;
    let bestDist = Infinity;
    for (let i = 0; i < stars.length; i++) {
      for (let j = i + 1; j < stars.length; j++) {
        if (stars[i].neighbors.includes(stars[j].id)) continue;
        const d = Math.hypot(stars[i].x - stars[j].x, stars[i].y - stars[j].y);
        if (d < bestDist) {
          bestDist = d;
          bestA = i;
          bestB = j;
        }
      }
    }
    if (bestA >= 0 && bestB >= 0) addLink(bestA, bestB);
  }
}

/**
 * Deterministically hydrates a Star System's local tactical space from its seed + sparse delta.
 */
const RELIC_SALT_DERELICT = 7717;
const RELIC_SALT_SENTINEL = 7718;

/**
 * Uses its own hash rather than the system's random sequence, so changing the chance
 * moves nothing else on the map.
 */
function holdsRelics(star: StarSystemDef, i: number, salt: number): boolean {
  const { relicChance, regionRelicChance } = RULES.map;
  const chance = !star.trait
    ? ((relicChance as Partial<Record<SecurityZone, number>>)[star.security] ?? 0)
    : star.trait === 'ruins'
      ? regionRelicChance.ruins
      : regionRelicChance.other;
  return hashCoords(star.seed, i, 0, salt) / 4294967296 < chance;
}

const ORE_SALT = 7720;

/** The band of the galaxy a system outside the Core lies in. */
export function ringOf(star: StarSystemDef): Ring {
  if (star.security === 'FRONTIER') return 'FRONTIER';
  const { outerLY, farLY } = RULES.galaxy;
  return star.distanceLY < outerLY ? 'DEEP_VOID' : star.distanceLY < farLY ? 'OUTER_ARMS' : 'FAR_REACHES';
}

/** How many kinds of ore a system can hold, so that each has an asteroid of its own. */
const MAX_ORES = 5;

/**
 * The ores in a system's belts, dearest first. Each has its own roll, which leaves the system's
 * random sequence alone.
 */
export function oresIn(star: StarSystemDef): ResourceId[] {
  if (star.hasCoreStation) return ['deuterium', 'silicate', 'ferrite'];
  const ring = star.security === 'CORE' ? 'CORE' : ringOf(star);
  const ores = RESOURCE_LIST.filter((def, i) => {
    if (star.extraOres?.includes(def.id)) return true;
    const more = star.trait === 'rich' && def.refillHours ? RULES.map.richVeinMult : 1;
    return hashCoords(star.seed, i, 0, ORE_SALT) / 4294967296 < (def.spread?.[ring] ?? 0) * more;
  })
    .sort((a, b) => b.basePrice - a.basePrice)
    .map((def) => def.id);
  // The cheapest give way, but never Deuterium, which keeps anyone from being stranded.
  for (let i = ores.length - 1; ores.length > MAX_ORES; i--) if (ores[i] !== 'deuterium') ores.splice(i, 1);
  return ores;
}

/** Replaces what a planet would hold with ores its system has. */
function groundOres(star: StarSystemDef, planet: number, first: ResourceId, second: ResourceId): [ResourceId, ResourceId] {
  const ores = oresIn(star);
  if (ores.length === 1) ores.push('ferrite'); // the ground holds iron anywhere
  const pick = (id: ResourceId, other: ResourceId | null, slot: number): ResourceId => {
    if (ores.includes(id) && id !== other) return id;
    const choice = ores.filter((o) => o !== other);
    return choice[hashCoords(star.seed, planet, slot, ORE_SALT + 1) % choice.length];
  };
  const primary = pick(first, null, 0);
  return [primary, pick(second, primary, 1)];
}

export const REFILL_SEC = 30;

/**
 * How much of a slow vein comes back between two moments, in seconds. Short steps add up to the
 * same as one long one.
 */
function grown(maxAmount: number, hours: number, from: number, to: number): number {
  const perSec = maxAmount / (hours * 3600);
  return Math.max(0, Math.floor(to * perSec) - Math.floor(from * perSec));
}

/**
 * Grows belts back, and is called every 30 seconds; `cycle` counts the calls. Common ore comes back
 * in a few minutes, up to two empty veins at a time, and dearer ore slowly.
 */
export function replenishBelt(sys: Pick<ActiveSystemState, 'star' | 'asteroids'>, miningId: string | null, cycle: number): void {
  const existing = new Set<string>();
  const slow = (a: AsteroidNode) => {
    const hours = RESOURCES[a.resourceId].refillHours;
    return hours ? grown(a.maxAmount, hours, (cycle - 1) * REFILL_SEC, cycle * REFILL_SEC) : null;
  };
  for (const a of sys.asteroids) {
    existing.add(a.id);
    if (a.id === miningId || a.amount >= a.maxAmount) continue;
    a.amount = Math.min(a.maxAmount, a.amount + (slow(a) ?? Math.max(2, Math.round(a.maxAmount * RULES.map.beltRefillShare))));
  }
  let respawned = 0;
  for (const fa of hydrateStarSystem(sys.star).asteroids) {
    if (existing.has(fa.id)) continue;
    let amount = slow(fa);
    if (amount === null) {
      if (respawned >= 2) continue;
      respawned++;
      amount = Math.min(fa.maxAmount, Math.max(12, Math.round(fa.maxAmount * 0.45)));
    }
    if (amount > 0) sys.asteroids.push({ ...fa, amount });
  }
}

/** Adds what grew back while nobody kept count, to a system about to be loaded. */
export function catchUpBelts(star: StarSystemDef, delta: SystemDelta | undefined, now: number): void {
  if (!delta?.asteroidsAt || now <= delta.asteroidsAt) return;
  const from = delta.asteroidsAt / 1000;
  const to = now / 1000;
  for (const a of hydrateStarSystem(star).asteroids) {
    const left = delta.asteroidAmounts[a.id];
    if (left === undefined) continue;
    const hours = RESOURCES[a.resourceId].refillHours;
    const add = hours
      ? grown(a.maxAmount, hours, from, to)
      : Math.round(a.maxAmount * RULES.map.beltRefillShare * Math.floor((to - from) / REFILL_SEC));
    delta.asteroidAmounts[a.id] = Math.min(a.maxAmount, left + add);
  }
  delta.asteroidsAt = now;
}

/** Relics left to find in a system. */
export function countRelics(sys: Pick<ActiveSystemState, 'derelicts' | 'drones'>): number {
  return [...sys.derelicts, ...sys.drones].reduce((n, d) => n + (d.loot.relic ?? 0), 0);
}

const SYSTEM_SCALE_SALT = 7719;

const PLANET_COUNT_SALT = 7830;
const NUMERALS = ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X'];

/** How many planets a system has, from 1 to 10. Cradle Prime has 2. */
export function planetCount(star: StarSystemDef): number {
  if (star.hasCoreStation) return 2;
  const weights = RULES.map.planetWeights;
  let roll = (hashCoords(star.seed, 0, 0, PLANET_COUNT_SALT) / 4294967296) * weights.reduce((n, w) => n + w, 0);
  for (let i = 0; i < weights.length; i++) if ((roll -= weights[i]) < 0) return i + 1;
  return weights.length;
}

/** How far apart things are in a system. Cradle Prime stays at 1, and many planets keep a system from being stretched. */
export function systemScale(star: StarSystemDef): number {
  if (star.hasCoreStation) return 1;
  const { minSystemScale, maxSystemScale, firstOrbit, orbitStep, maxReach } = RULES.map;
  const most = Math.min(maxSystemScale, maxReach / (firstOrbit + (planetCount(star) - 1) * orbitStep));
  return minSystemScale + ((most - minSystemScale) * hashCoords(star.seed, 0, 0, SYSTEM_SCALE_SALT)) / 4294967296;
}

/** How far a planet or its rings stretch from its centre. */
export const planetReach = (pl: { radius: number; ringed: boolean }): number => pl.radius * RULES.map.planetSize * (pl.ringed ? 2 : 1);

export function hydrateStarSystem(star: StarSystemDef, delta?: SystemDelta): ActiveSystemState {
  const rng = new SeededRng(star.seed);
  const planets: PlanetBody[] = [];
  const stations: StationEntity[] = [];
  const asteroids: AsteroidNode[] = [];
  const drones: DroneEntity[] = [];
  const derelicts: DerelictEntity[] = [];

  // Planets on distinct orbital bands
  const scale = systemScale(star);
  const count = planetCount(star);
  rng.next(); // was the number of planets, and keeps Cradle Prime as it always was
  for (let i = 0; i < count; i++) {
    let orbitRadius = (RULES.map.firstOrbit + i * RULES.map.orbitStep + rng.range(-25, 25)) * scale;
    const orbitAngle = rng.range(0, Math.PI * 2);
    const orbitSpeed = rng.range(0.012, 0.032) / (i + 1);
    const radius = rng.range(14, 28);
    const color = rng.pick(PLANET_COLORS);
    const ringed = rng.next() > 0.72;
    const classification = rng.pick(PLANET_CLASSES);
    const before = planets.at(-1);
    if (before) orbitRadius = Math.max(orbitRadius, before.orbitRadius + planetReach(before) + planetReach({ radius, ringed }) + RULES.map.planetGap);

    const planetRng = new SeededRng(hashString(`${star.seed}:planet:${i}`));
    const derived = derivePlanetResources(star.security, classification, planetRng);
    const { richness } = derived;
    const [primaryResource, secondaryResource] = groundOres(star, i, derived.primaryResource, derived.secondaryResource);

    planets.push({
      id: `${star.id}-p${i}`,
      name: `${star.name} ${NUMERALS[i]}`,
      orbitRadius,
      orbitAngle,
      orbitSpeed,
      radius,
      color,
      ringed,
      classification,
      primaryResource,
      secondaryResource,
      richness,
    });
  }

  // Core Exchange station in Cradle Prime
  if (star.hasCoreStation) {
    stations.push({
      id: 'station-cradle-exchange',
      name: 'Cradle Exchange',
      x: 260,
      y: -115,
      dockRadius: 86,
      role: 'Core Trade Hub, Shipyard & Insurer',
    });
  }

  const beltResources: ResourceId[] = star.hasCoreStation
    ? ['ferrite', 'ferrite', 'silicate', 'deuterium', 'silicate']
    : star.security === 'CORE'
      ? ['ferrite', 'silicate', 'deuterium', 'carbon', oresIn(star)[0] === 'titanite' ? 'titanite' : 'silicate']
      : oresIn(star);

  const asteroidCount = star.hasCoreStation ? 6 : rng.int(5, 8);
  for (let i = 0; i < asteroidCount; i++) {
    const aid = `${star.id}-ast${i}`;
    // In Cradle Prime, place initial asteroids close to the station for immediate gratification
    const beltRadius =
      star.hasCoreStation && i < 3
        ? rng.range(360, 480)
        : rng.range(260, 760) * scale;
    const angle =
      star.hasCoreStation && i < 3
        ? -0.45 + (i - 1) * 0.42
        : (i / asteroidCount) * Math.PI * 2 + rng.range(-0.3, 0.3);

    const resId = beltResources[i % beltResources.length];
    const def = RESOURCES[resId];
    const vein = star.security === 'DEEP_VOID' ? def.farVein! : def.vein!;
    const rolled = rng.int(vein[0], vein[1]);
    const maxAmount = star.trait === 'rich' ? Math.round(rolled * RULES.map.richVeinMult) : rolled;
    const persistedAmount = delta?.asteroidAmounts[aid];
    const amount = Math.min(persistedAmount ?? maxAmount, maxAmount);
    const radius = rng.range(13, 21); // drawn for empty veins too, so that nothing after them moves

    if (amount > 0) {
      asteroids.push({
        id: aid,
        name: `${resId.charAt(0).toUpperCase() + resId.slice(1)} Vein ${i + 1}`,
        resourceId: resId,
        x: Math.cos(angle) * beltRadius,
        y: Math.sin(angle) * beltRadius,
        radius,
        amount,
        maxAmount,
      });
    }
  }

  // Derelict Megastructures & Rogue Automated Drones in Frontier / Deep Void systems
  if (star.security !== 'CORE') {
    const derelictCount = star.security === 'DEEP_VOID' ? rng.int(1, 2) : rng.next() > 0.25 ? 1 : 0;
    const derelictAnchors: Array<{ x: number; y: number }> = [];

    for (let i = 0; i < derelictCount; i++) {
      const did = `${star.id}-der${i}`;
      const angle = rng.range(0, Math.PI * 2);
      const dist = rng.range(420, 680) * scale;
      const dx = Math.cos(angle) * dist;
      const dy = Math.sin(angle) * dist;
      derelictAnchors.push({ x: dx, y: dy });

      const alreadySalvaged =
        (delta?.salvagedDerelictIds.includes(did) ?? false) && !delta?.returnedDerelictIds?.includes(did);
      const loot: Partial<Record<ResourceId, number>> =
        star.security === 'DEEP_VOID'
          ? { relic: rng.int(2, 3), aetherite: rng.int(6, 12) }
          : { relic: 1, helion3: rng.int(8, 14) };
      if (!holdsRelics(star, i, RELIC_SALT_DERELICT)) delete loot.relic;
      const returned = delta?.returnedDerelictIds?.includes(did) ?? false;

      derelicts.push({
        id: did,
        name: star.security === 'DEEP_VOID' ? `Precursor Vault ${i + 1}` : `Derelict Relay Hull ${i + 1}`,
        x: dx,
        y: dy,
        radius: 26,
        salvaged: alreadySalvaged,
        salvageProgress: alreadySalvaged ? 1 : 0,
        loot: returned ? { relic: 1 } : alreadySalvaged ? {} : loot,
        ...(returned ? { returned } : {}),
      });
    }

    if (derelictAnchors.length === 0) {
      const angle = rng.range(0, Math.PI * 2);
      const dist = rng.range(420, 620) * scale;
      derelictAnchors.push({ x: Math.cos(angle) * dist, y: Math.sin(angle) * dist });
    }
    derelictAnchors.forEach((at, g) => {
      drones.push(...guards(star, g, drones.length, at.x, at.y, (n) => holdsRelics(star, n, RELIC_SALT_SENTINEL), delta?.returnedDroneIds));
    });
  }

  return {
    star,
    planets,
    stations,
    asteroids,
    drones: drones.filter((d) => !delta?.destroyedDroneIds.includes(d.id)),
    derelicts,
    wrecks: delta ? delta.wrecks.map((w) => ({ ...w, cargo: { ...w.cargo } })) : [],
    projectiles: [],
    beams: [],
  };
}
