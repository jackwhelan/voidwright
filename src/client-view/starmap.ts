import { landmarkNote } from './landmark-ui';
import { starById, starsNear } from '../sim-core/galaxy';
import { computeJumpDurationSec, jumpFuelCost } from '../sim-core/queries';
import { RULES } from '../sim-core/rules';
import { planetCount } from '../sim-core/universe';
import type { ClusterSummary, RegionTrait, SimStateSnapshot, StarSystemDef } from '../sim-core/types';

export const NEBULA_COLORS = ['#8a5cff', '#2fa8b8', '#c8508f', '#5a78e0'];

export const TRAIT_INFO: Record<RegionTrait, { label: string; color: string; text: string }> = {
  rich: { label: 'Rich veins', color: '#e5a445', text: 'Veins hold half as much again.' },
  hive: { label: 'Drone-held', color: '#e06fa8', text: 'Every wreck is guarded by a stronger pack.' },
  ruins: { label: 'Ruins', color: '#f2cc8f', text: 'Precursor relics are more common here.' },
  stormy: { label: 'Stormy', color: '#e05a4f', text: 'One hazard level worse than its surroundings.' },
  calm: { label: 'Calm', color: '#5bbd86', text: 'One hazard level milder than its surroundings.' },
  quiet: { label: 'Quiet', color: '#8aa0b8', text: 'Nothing unusual has been reported.' },
};

/** The systems a pilot has charted, in no particular order. */
export function chartedStars(snap: Pick<SimStateSnapshot, 'knownStars' | 'chartedSystemIds'>): StarSystemDef[] {
  const out: StarSystemDef[] = [];
  for (const id of snap.chartedSystemIds) {
    const star = starById(snap.knownStars, id);
    if (star) out.push(star);
  }
  return out;
}

export interface StarRows {
  rows: StarSystemDef[];
  /** How many more there are than the list shows. */
  more: number;
}

/** Systems with this many planets are rare, and marked on the map. */
export const MANY_PLANETS = 8;

export const planetsLabel = (star: StarSystemDef) => `${planetCount(star)} planet${planetCount(star) === 1 ? '' : 's'}`;

const LIST_LIMIT = 80;

/**
 * What the list beside the map shows: bookmarks and then the nearest charted systems, or what
 * matches a search. Three letters or more also find systems nobody has charted yet, and "8 planets"
 * finds charted systems by size.
 */
export function listStars(snap: SimStateSnapshot, search: string, bookmarks: ReadonlySet<string>): StarRows {
  const here = snap.activeSystem.star;
  const far = (s: StarSystemDef) => Math.hypot(s.x - here.x, s.y - here.y);
  const q = search.trim().toLowerCase();
  const has = (s: StarSystemDef) => [s.name, s.clusterName, s.region ?? '', (q && landmarkNote(snap, s.id)?.label) || ''].some((t) => t.toLowerCase().includes(q));
  const size = /^(\d+)\s*planets?$/.exec(q);
  const pool = size ? chartedStars(snap).filter((s) => planetCount(s) === Number(size[1])) : q.length >= 3 ? snap.knownStars.filter(has) : chartedStars(snap).filter(has);
  const rank = (s: StarSystemDef) => (bookmarks.has(s.id) ? 0 : snap.chartedSystemIds.has(s.id) ? 1 : 2);
  const sorted = pool.map((s) => ({ s, rank: rank(s), ly: far(s) })).sort((a, b) => a.rank - b.rank || a.ly - b.ly);
  return { rows: sorted.slice(0, LIST_LIMIT).map(({ s }) => s), more: Math.max(0, sorted.length - LIST_LIMIT) };
}

export interface RouteLeg {
  to: StarSystemDef;
  distanceLY: number;
  fuel: number;
  seconds: number;
  relay: boolean;
  /** The tank must be filled before this jump. */
  refuel: boolean;
}

/** What a stop costs beyond the flight itself, so that a route does not make needless ones. */
const STOP_SEC = 20;

/**
 * The quickest way to a charted system through other charted ones, or null if this ship has none.
 * It counts on filling the tank on the way, as every system has Deuterium.
 */
export function planRoute(snap: SimStateSnapshot, targetId: string): RouteLeg[] | null {
  const start = snap.activeSystem.star;
  if (targetId === start.id || !snap.chartedSystemIds.has(targetId)) return null;
  const { stats } = snap;
  const relays = new Map<string, string[]>();
  for (const { fromSystemId: a, toSystemId: b } of snap.relayLinks) {
    relays.set(a, [...(relays.get(a) ?? []), b]);
    relays.set(b, [...(relays.get(b) ?? []), a]);
  }
  const best = new Map<string, number>([[start.id, 0]]);
  const via = new Map<string, { from: string; leg: RouteLeg }>();
  const done = new Set<string>();
  const queue = [{ id: start.id, sec: 0 }];
  while (queue.length > 0) {
    // The list stays short, as it only holds the edge of what has been searched.
    let at = 0;
    for (let i = 1; i < queue.length; i++) if (queue[i].sec < queue[at].sec) at = i;
    const { id, sec } = queue[at];
    queue[at] = queue[queue.length - 1];
    queue.pop();
    if (done.has(id)) continue;
    if (id === targetId) break;
    done.add(id);
    const from = starById(snap.knownStars, id)!;
    const linked = new Set(relays.get(id));
    const next = starsNear(snap.knownStars, from.x, from.y, stats.jumpRangeLY).filter((s) => !linked.has(s.id));
    for (const other of linked) {
      const star = starById(snap.knownStars, other);
      if (star) next.push(star);
    }
    for (const to of next) {
      if (done.has(to.id) || !snap.chartedSystemIds.has(to.id)) continue;
      const distanceLY = Math.hypot(to.x - from.x, to.y - from.y);
      const gulf = to.clusterId !== from.clusterId;
      const relay = linked.has(to.id);
      const fuel = jumpFuelCost(distanceLY, stats.fuelPerLY, gulf, relay);
      if (fuel > stats.maxFuel) continue;
      const seconds = computeJumpDurationSec(distanceLY, gulf, relay);
      const total = sec + seconds + STOP_SEC;
      if (total >= (best.get(to.id) ?? Infinity)) continue;
      best.set(to.id, total);
      via.set(to.id, { from: id, leg: { to, distanceLY, fuel, seconds, relay, refuel: false } });
      queue.push({ id: to.id, sec: total });
    }
  }
  if (!via.has(targetId)) return null;
  const legs: RouteLeg[] = [];
  for (let id = targetId; id !== start.id; id = via.get(id)!.from) legs.unshift(via.get(id)!.leg);
  let tank = snap.player.fuel;
  for (const leg of legs) {
    if (tank < leg.fuel) {
      leg.refuel = true;
      tank = stats.maxFuel;
    }
    tank -= leg.fuel;
  }
  return legs;
}

const bookmarksKey = (seed: number) => `voidwright_bookmarks_${seed}`;

/** Bookmarks stay on this device. */
export function loadBookmarks(seed: number): Set<string> {
  try {
    const saved = JSON.parse(window.localStorage.getItem(bookmarksKey(seed)) ?? '[]') as unknown;
    return new Set(Array.isArray(saved) ? saved.map(String) : []);
  } catch {
    return new Set();
  }
}

export function saveBookmarks(seed: number, marks: ReadonlySet<string>): void {
  try {
    window.localStorage.setItem(bookmarksKey(seed), JSON.stringify([...marks]));
  } catch {
    // Storage is full or blocked: they last until the page is closed.
  }
}

/** Moves the middle of the map back inside the galaxy. */
export function keepInGalaxy(cam: { mapX: number; mapY: number }): void {
  const ly = Math.hypot(cam.mapX, cam.mapY);
  const most = RULES.galaxy.radiusLY;
  if (ly <= most) return;
  cam.mapX *= most / ly;
  cam.mapY *= most / ly;
}

let glow: { clusters: readonly ClusterSummary[]; canvas: HTMLCanvasElement } | null = null;

/** Half the width of the glow picture, in LY. */
export const GLOW_REACH = RULES.galaxy.radiusLY * 1.08;

/** The light of the whole galaxy, painted once and then stretched behind the map. */
export function galaxyGlow(clusters: readonly ClusterSummary[]): HTMLCanvasElement {
  if (glow?.clusters === clusters) return glow.canvas;
  const size = 512;
  const reach = 15; // how far a cluster's light spreads, in pixels
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = size;
  const ctx = canvas.getContext('2d');
  if (ctx) {
    const px = size / (2 * GLOW_REACH);
    // Added up as fractions first: so many faint lights would show steps if they were painted.
    const light = new Float32Array(size * size);
    for (const cl of clusters) {
      const cx = (cl.centerX + GLOW_REACH) * px;
      const cy = (cl.centerY + GLOW_REACH) * px;
      const power = cl.starIds.length / 40;
      for (let y = Math.max(0, Math.ceil(cy - reach)); y <= Math.min(size - 1, cy + reach); y++) {
        for (let x = Math.max(0, Math.ceil(cx - reach)); x <= Math.min(size - 1, cx + reach); x++) {
          const fade = 1 - ((x - cx) ** 2 + (y - cy) ** 2) / (reach * reach);
          if (fade > 0) light[y * size + x] += power * fade * fade;
        }
      }
    }
    const image = ctx.createImageData(size, size);
    for (let i = 0; i < light.length; i++) {
      const strength = 1 - Math.exp(-light[i] * 0.8);
      const ly = Math.hypot((i % size) - size / 2, Math.floor(i / size) - size / 2) / px;
      const warm = Math.exp(-((ly / 520) ** 2));
      const violet = 0.35 * (1 - strength);
      image.data[i * 4] = 78 + 130 * warm + 70 * violet;
      image.data[i * 4 + 1] = 112 + 48 * warm - 60 * violet;
      image.data[i * 4 + 2] = 190 - 72 * warm;
      image.data[i * 4 + 3] = 190 * strength ** 1.5 * (1 - 0.35 * warm);
    }
    ctx.putImageData(image, 0, 0);
  }
  glow = { clusters, canvas };
  return canvas;
}

export interface RegionLabel {
  name: string;
  trait: RegionTrait;
  x: number;
  y: number;
}

const regionLists = new WeakMap<readonly ClusterSummary[], Map<string, { label: RegionLabel; clusters: ClusterSummary[] }>>();

/** The regions with a cluster in the box in which something has been charted. */
export function knownRegions(
  clusters: readonly ClusterSummary[],
  inView: (x: number, y: number) => boolean,
  known: (cluster: ClusterSummary) => boolean,
): RegionLabel[] {
  let regions = regionLists.get(clusters);
  if (!regions) {
    regions = new Map();
    const n = RULES.galaxy.regionCells;
    for (const cl of clusters) {
      if (!cl.region || !cl.trait) continue;
      const key = `${Math.floor((cl.cx + 1) / n)},${Math.floor((cl.cy + 1) / n)}`;
      let r = regions.get(key);
      if (!r) regions.set(key, (r = { label: { name: cl.region, trait: cl.trait, x: 0, y: 0 }, clusters: [] }));
      r.clusters.push(cl);
    }
    for (const { label, clusters: list } of regions.values()) {
      label.x = list.reduce((sum, c) => sum + c.centerX, 0) / list.length;
      label.y = list.reduce((sum, c) => sum + c.centerY, 0) / list.length;
    }
    regionLists.set(clusters, regions);
  }
  const out: RegionLabel[] = [];
  for (const { label, clusters: list } of regions.values()) {
    if (inView(label.x, label.y) && list.some(known)) out.push(label);
  }
  return out;
}
