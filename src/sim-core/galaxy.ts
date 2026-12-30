import { HULLS, MODULES } from './catalog';
import { hashCoords, SeededRng } from './prng';
import { RULES } from './rules';
import type { HazardType, RegionTrait, ResourceId, StarSystemDef } from './types';
import { CELL_LY, CLUSTER_NAMES, clusterSpot, generateArchipelago, generateClusterAt, oresIn, type GeneratedUniverse } from './universe';

/**
 * The version of the map this code makes. Raise it, here and in galaxy.go, with any change to what
 * is generated: the server sends its stars to clients that would make a different map.
 */
export const MAP_VERSION = 2;

const REGION_FIRST = ['Ember', 'Hollow', 'Silent', 'Gilded', 'Broken', 'Pale', 'Drowned', 'Iron', 'Glass', 'Wandering', 'Sunless', 'Amber', 'Forgotten', 'Burning'];
const REGION_LAST = ['Reaches', 'Marches', 'Shoals', 'Veil', 'Expanse', 'Wilds', 'Deeps', 'Span', 'Coil', 'Fields', 'Narrows'];
const TRAITS: RegionTrait[] = ['rich', 'hive', 'ruins', 'stormy', 'calm', 'quiet'];
const HAZARDS: HazardType[] = ['RADIATION', 'GRAV_SHEAR', 'ION_STORM'];

const REGION_SALT = 40427;

export interface Region {
  name: string;
  trait: RegionTrait;
  hazardType: HazardType;
}

/** The region a map cell lies in. */
export function regionAt(worldSeed: number, gx: number, gy: number): Region {
  const n = RULES.galaxy.regionCells;
  const rng = new SeededRng(hashCoords(worldSeed, Math.floor((gx + 1) / n), Math.floor((gy + 1) / n), REGION_SALT));
  return { name: `${rng.pick(REGION_FIRST)} ${rng.pick(REGION_LAST)}`, trait: rng.pick(TRAITS), hazardType: rng.pick(HAZARDS) };
}

/** The ring of the galaxy at a distance from Cradle, by hazard: 3 Deep Void, 4 outer arms, 5 far reaches. */
function ringHazard(ly: number): number {
  return ly < RULES.galaxy.outerLY ? 3 : ly < RULES.galaxy.farLY ? 4 : 5;
}

/** The ores tier III is made of that the Core and Frontier do not have. */
const RARE_ORES: ResourceId[] = ['aetherite', 'iridium', 'thorium'];

/**
 * Makes sure that a Meridian with tier II modules can reach each rare ore, or nobody could ever build
 * a tier III drive. An ore that chance left out goes to one of the furthest systems it can reach.
 */
export function ensureRareOres(stars: Map<string, StarSystemDef>): void {
  const all = [...stars.values()];
  const ly = Math.round(MODULES.drive_t2.jumpRangeLY! * HULLS.meridian.jumpRangeMult * 10) / 10;
  const hazard = MODULES.shield_t2.hazardRating! + HULLS.meridian.innateHazardRating;
  const near = [stars.get('core-0')!];
  const seen = new Set([near[0].id]);
  for (const s of near) {
    for (const o of all) {
      if (seen.has(o.id) || o.hazardLevel > hazard || Math.hypot(o.x - s.x, o.y - s.y) > ly) continue;
      seen.add(o.id);
      near.push(o);
    }
  }
  near.sort((a, b) => b.distanceLY - a.distanceLY || (a.id < b.id ? -1 : 1));
  const missing = RARE_ORES.filter((ore) => !near.some((s) => oresIn(s).includes(ore)));
  missing.forEach((ore, i) => (near[i].extraOres = [ore]));
}

const made = new Map<number, GeneratedUniverse>();

/** The whole galaxy: the archipelago around Cradle, and a disc of spiral arms around that. Shared, so do not change it. */
export function generateGalaxy(worldSeed: number): GeneratedUniverse {
  const known = made.get(worldSeed);
  if (known) return known;
  const g = RULES.galaxy;
  const inner = RULES.map.cellRadius;
  const { stars, clusters } = generateArchipelago(worldSeed, inner);
  ensureRareOres(stars);
  const reach = Math.ceil(g.radiusLY / CELL_LY);
  for (let gx = -reach; gx <= reach; gx++) {
    for (let gy = -reach; gy <= reach; gy++) {
      if (Math.max(Math.abs(gx), Math.abs(gy)) <= inner) continue;
      const spot = clusterSpot(worldSeed, gx, gy);
      if (!spot) continue;
      const { x, y, ly, density, rng } = spot;
      const region = regionAt(worldSeed, gx, gy);
      const shift = region.trait === 'stormy' ? 1 : region.trait === 'calm' ? -1 : 0;
      // The sector number is the same for a cluster and its stars, and no two clusters share one.
      const sector = (gx + reach) * (2 * reach + 1) + gy + reach + 1;
      const name = `${CLUSTER_NAMES[hashCoords(worldSeed, gx, gy, 31) % CLUSTER_NAMES.length]} ${sector}`;
      const made = generateClusterAt(
        worldSeed, `cell_${gx}_${gy}`, name, gx, gy, x, y,
        density > 0.6 ? rng.int(5, 10) : rng.int(3, 6),
        'DEEP_VOID', Math.min(5, ringHazard(ly) + shift), region.hazardType,
      );
      for (const s of made.stars) {
        s.name = `${s.name} ${sector}`;
        s.region = region.name;
        s.trait = region.trait;
        stars.set(s.id, s);
      }
      made.summary.region = region.name;
      made.summary.trait = region.trait;
      clusters.push(made.summary);
    }
  }
  const galaxy = { stars, clusters };
  made.set(worldSeed, galaxy);
  return galaxy;
}

interface Index<T> {
  byId: Map<string, T>;
  byCell: Map<number, T[]>;
}
const indexes = new WeakMap<readonly object[], Index<StarSystemDef>>();
const cellOf = (x: number, y: number) => Math.floor(x / CELL_LY) * 4096 + Math.floor(y / CELL_LY);

function indexOf(stars: readonly StarSystemDef[]): Index<StarSystemDef> {
  let index = indexes.get(stars);
  if (!index) {
    index = { byId: new Map(), byCell: new Map() };
    for (const s of stars) {
      index.byId.set(s.id, s);
      const cell = cellOf(s.x, s.y);
      const list = index.byCell.get(cell);
      if (list) list.push(s);
      else index.byCell.set(cell, [s]);
    }
    indexes.set(stars, index);
  }
  return index;
}

/** Finds a system in a list that does not change, without searching all of it each time. */
export function starById(stars: readonly StarSystemDef[], id: string | null | undefined): StarSystemDef | undefined {
  return id ? indexOf(stars).byId.get(id) : undefined;
}

/** The systems in a box, in no particular order. */
export function starsInBox(stars: readonly StarSystemDef[], x0: number, y0: number, x1: number, y1: number): StarSystemDef[] {
  const { byCell } = indexOf(stars);
  const out: StarSystemDef[] = [];
  for (let cx = Math.floor(x0 / CELL_LY); cx <= Math.floor(x1 / CELL_LY); cx++) {
    for (let cy = Math.floor(y0 / CELL_LY); cy <= Math.floor(y1 / CELL_LY); cy++) {
      for (const s of byCell.get(cx * 4096 + cy) ?? []) if (s.x >= x0 && s.x <= x1 && s.y >= y0 && s.y <= y1) out.push(s);
    }
  }
  return out;
}

/** The systems within a distance, nearest first. */
export function starsNear(stars: readonly StarSystemDef[], x: number, y: number, ly: number): StarSystemDef[] {
  const far = (s: StarSystemDef) => Math.hypot(s.x - x, s.y - y);
  return starsInBox(stars, x - ly, y - ly, x + ly, y + ly)
    .filter((s) => far(s) <= ly)
    .sort((a, b) => far(a) - far(b));
}

const lists = new WeakMap<GeneratedUniverse, StarSystemDef[]>();
/** Every system as a list. The same list each time, so that finding things in it stays quick. */
export function starList(galaxy: GeneratedUniverse): StarSystemDef[] {
  let list = lists.get(galaxy);
  if (!list) lists.set(galaxy, (list = [...galaxy.stars.values()]));
  return list;
}

