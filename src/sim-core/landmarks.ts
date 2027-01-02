import data from '../../server/internal/catalog/data/landmarks.json';
import { generateGalaxy, starList, starsNear } from './galaxy';
import { hashCoords, SeededRng } from './prng';
import { RULES } from './rules';
import type { LandmarkKind, Nebula, ResourceId, SkyChange } from './types';

// Landmarks mirror server/internal/universe/landmarks.go. Keep them in step.
// They come from the seed and stand in systems that are there anyway, so no star moves for them.

interface Spread {
  everyLY: number;
  /** Shifts the grid by this share of a step. */
  offset: number;
  jitterLY: number;
}

export interface TraderSwap {
  give: ResourceId;
  units: number;
  get: ResourceId;
  gets: number;
  stock: number;
  weight: number;
}

export const LANDMARKS = data as Omit<typeof data, 'trader' | 'relay'> & {
  relay: Omit<(typeof data)['relay'], 'goods' | 'ringMult'> & { goods: Partial<Record<ResourceId, number>>; ringMult: Record<string, number> };
  trader: Omit<(typeof data)['trader'], 'swaps'> & { swaps: TraderSwap[] };
};

const HOLE_SALT = 50021;
const RELAY_SALT = 50023;
const TRADER_SALT = 50033;
const NEBULA_SALT = 50047;

export interface Landmarks {
  /** By system ID. */
  sites: ReadonlyMap<string, LandmarkKind>;
  nebulae: readonly Nebula[];
  /** The nebula a system lies in, by system ID. */
  clouded: ReadonlyMap<string, Nebula>;
}

/** Calls back for each point of a loose grid over the galaxy. */
function eachPoint(worldSeed: number, spread: Spread, salt: number, fn: (x: number, y: number, rng: SeededRng) => void): void {
  const n = Math.ceil(RULES.galaxy.radiusLY / spread.everyLY);
  for (let gx = -n; gx <= n; gx++) {
    for (let gy = -n; gy <= n; gy++) {
      if (gx === 0 && gy === 0 && spread.offset === 0) continue; // Cradle Prime is there
      const rng = new SeededRng(hashCoords(worldSeed, gx, gy, salt));
      const x = (gx + spread.offset) * spread.everyLY + rng.range(-spread.jitterLY, spread.jitterLY);
      const y = (gy + spread.offset) * spread.everyLY + rng.range(-spread.jitterLY, spread.jitterLY);
      fn(x, y, rng);
    }
  }
}

const made = new Map<number, Landmarks>();

/** Every landmark in the galaxy. Shared, so do not change it. */
export function landmarksOf(worldSeed: number): Landmarks {
  const known = made.get(worldSeed);
  if (known) return known;
  const stars = starList(generateGalaxy(worldSeed));
  const sites = new Map<string, LandmarkKind>();
  const place = (kind: LandmarkKind, spread: Spread, salt: number) =>
    eachPoint(worldSeed, spread, salt, (x, y) => {
      const star = starsNear(stars, x, y, LANDMARKS.siteReachLY).find((s) => s.security === 'DEEP_VOID' && !sites.has(s.id));
      if (star) sites.set(star.id, kind);
    });
  place('black_hole', LANDMARKS.blackHole, HOLE_SALT);
  place('relay', LANDMARKS.relay, RELAY_SALT);
  place('trader', LANDMARKS.trader, TRADER_SALT);

  const N = LANDMARKS.nebula;
  const nebulae: Nebula[] = [];
  const clouded = new Map<string, Nebula>();
  eachPoint(worldSeed, N, NEBULA_SALT, (x, y, rng) => {
    const there = rng.next() < N.chance;
    const nebula = { name: `${rng.pick(N.first)} ${rng.pick(N.last)}`, x, y, radiusLY: rng.range(N.minLY, N.maxLY) };
    if (!there) return;
    const inside = starsNear(stars, x, y, nebula.radiusLY).filter((s) => s.security === 'DEEP_VOID' && !clouded.has(s.id));
    if (inside.length === 0) return;
    nebulae.push(nebula);
    for (const s of inside) clouded.set(s.id, nebula);
  });
  const all = { sites, nebulae, clouded };
  made.set(worldSeed, all);
  return all;
}

/** The landmarks together with what comets and supernovas left. With in server/internal/universe/landmarks.go does the same. */
export function withSky(marks: Landmarks, worldSeed: number, changes: readonly SkyChange[]): Landmarks {
  const stars = generateGalaxy(worldSeed);
  const sites = new Map(marks.sites);
  const nebulae = [...marks.nebulae];
  const clouded = new Map(marks.clouded);
  for (const c of changes) {
    const star = stars.stars.get(c.systemId);
    if (!star) continue;
    if (c.kind === 'black_hole') sites.set(star.id, 'black_hole');
    if (c.kind !== 'nebula') continue;
    const nebula = { name: c.name, x: star.x, y: star.y, radiusLY: c.radiusLY ?? 0, untilMs: c.untilMs };
    nebulae.push(nebula);
    for (const s of starsNear(starList(stars), star.x, star.y, nebula.radiusLY)) if (s.security === 'DEEP_VOID' && !clouded.has(s.id)) clouded.set(s.id, nebula);
  }
  return { sites, nebulae, clouded };
}
