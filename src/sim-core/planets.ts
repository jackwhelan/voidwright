/**
 * What a planet is like and what lies on its surface, all worked out from its seed.
 * server/internal/planet mirrors this file: both must draw random numbers in the same order.
 */
import data from '../../server/internal/catalog/data/planets.json';
import { RESOURCE_LIST } from './catalog';
import { hashString, SeededRng } from './prng';
import type { PlanetBody, ResourceId, SecurityZone } from './types';

export interface Terrain {
  id: string;
  char: string;
  name: string;
  color: string;
  rough: string; // what an orbital scan shows: L land, H high ground, W liquid
  cost: number;
  buildable: boolean;
}
export interface Effects {
  output: number; // all in percent
  growth: number;
  build: number;
  wages: number;
}
interface WorldDef {
  name: string;
  note: string;
  rare: boolean;
  shares: { terrain: string; share: number }[]; // lowest ground first
  gravity: number[];
  temperature: number[];
  water: number[];
  atmosphere: string[];
  effects: Effects;
  ventPercent: number;
  fertilePercent: number;
}
export interface TraitDef {
  id: string;
  name: string;
  text: string;
  weight: number;
  effects: Effects;
  ventPercent: number;
  fertilePercent: number;
  risk: number;
}
export interface LootRange {
  item: string; // a resource id, or 'primary' / 'secondary' for what the planet yields
  min: number;
  max: number;
}
export interface SiteOutcome {
  weight: number;
  text: string;
  loot?: LootRange[];
  damage?: number;
  power?: number;
}
export interface SiteDef {
  id: string;
  name: string;
  text: string;
  weight: number;
  trait?: string;
  choices: { label: string; power: number; outcomes: SiteOutcome[] }[];
}
export interface EventOutcome {
  weight: number;
  text: string;
  morale?: number;
  population?: number; // percent
  storage?: number; // percent
  boostPercent?: number;
  boostHours?: number;
  loot?: LootRange[];
}
export interface ColonyEventDef {
  id: string;
  name: string;
  text: string;
  weight: number;
  trait?: string;
  safe: number; // the choice made when nobody answers
  choices: { label: string; credits?: number; ore?: number; outcomes: EventOutcome[] }[];
}

export const PLANET_RULES = data;
export const TERRAIN = data.terrain as Terrain[];
export const TERRAIN_BY_CHAR = Object.fromEntries(TERRAIN.map((t) => [t.char, t])) as Record<string, Terrain>;
const TERRAIN_BY_ID = Object.fromEntries(TERRAIN.map((t) => [t.id, t])) as Record<string, Terrain>;
const WORLDS = data.worlds as WorldDef[];
export const TRAITS = Object.fromEntries((data.traits as TraitDef[]).map((t) => [t.id, t])) as Record<string, TraitDef>;
export const SITES = Object.fromEntries((data.sites as SiteDef[]).map((s) => [s.id, s])) as Record<string, SiteDef>;
export const COLONY_EVENTS = Object.fromEntries((data.events as ColonyEventDef[]).map((e) => [e.id, e])) as Record<string, ColonyEventDef>;

export function getWorldNote(world: string): string {
  return WORLDS.find((w) => w.name === world)?.note ?? '';
}

export interface PlanetProfile {
  seed: number;
  world: string;
  gravity: number; // hundredths of a g
  temperature: number; // °C
  water: number; // percent
  atmosphere: string;
  radiation: number; // 0..3
  stability: number; // 1 (restless) .. 5 (calm)
  habitability: number; // 5..100
  traits: string[]; // the first is plain to see, the others must be found
  width: number;
  height: number;
  effects: Effects;
  risk: number; // percent change in how often colony events come
}

export interface Deposit {
  resourceId: ResourceId;
  size: number; // 1..3
}

export interface PlanetSurface {
  width: number;
  height: number;
  terrain: string; // one char for each hex, row by row
  deposits: Map<number, Deposit>;
  vents: Set<number>;
  fertile: Set<number>;
  vaultHex: number; // -1 if none
}

export function pickWeighted<T extends { weight: number }>(rng: SeededRng, items: readonly T[]): T {
  let roll = rng.int(1, items.reduce((sum, i) => sum + i.weight, 0));
  for (const item of items) {
    roll -= item.weight;
    if (roll <= 0) return item;
  }
  return items[items.length - 1];
}

export function rollLoot(rng: SeededRng, loot: readonly LootRange[] | undefined, planet: PlanetBody): [ResourceId, number][] {
  return (loot ?? []).map((l) => [
    l.item === 'primary' ? planet.primaryResource : l.item === 'secondary' ? planet.secondaryResource : (l.item as ResourceId),
    rng.int(l.min, l.max),
  ]);
}

export function planetSeed(starSeed: number, planetId: string): number {
  return hashString(`${starSeed}:${planetId}:surface`);
}

export function createProfile(seed: number, planet: PlanetBody, zone: SecurityZone): PlanetProfile {
  const rng = new SeededRng(seed);
  let world = WORLDS.find((w) => w.name === planet.classification)!;
  const rare = rng.int(1, data.rules.rareWorldOneIn) === 1;
  const rarePick = rng.pick(WORLDS.filter((w) => w.rare));
  if (rare) world = rarePick;
  const gravity = rng.int(world.gravity[0], world.gravity[1]);
  const temperature = rng.int(world.temperature[0], world.temperature[1]);
  const water = rng.int(world.water[0], world.water[1]);
  const atmosphere = rng.pick(world.atmosphere);
  const radiation = zone === 'CORE' ? rng.int(0, 1) : rng.int(0, 3);
  const stability = rng.int(1, 5);

  const traitCount = rng.int(1, 3);
  const traits: string[] = [];
  if (world.name === 'Precursor World') traits.push('ruins');
  while (traits.length < traitCount) {
    const left = (data.traits as TraitDef[]).filter((t) => !traits.includes(t.id));
    traits.push(pickWeighted(rng, left).id);
  }

  const air = { none: 25, toxic: 35, thin: 10, breathable: 0 }[atmosphere] ?? 0;
  const comfort = 100 - Math.min(50, Math.floor(Math.abs(temperature - 15) / 2)) - air - (water < 10 ? 15 : 0) - radiation * 5;
  const habitability = Math.max(5, Math.min(100, comfort));

  const effects = { ...world.effects };
  let risk = (3 - stability) * 10;
  for (const id of traits) {
    const t = TRAITS[id];
    effects.output = Math.round((effects.output * t.effects.output) / 100);
    effects.growth = Math.round((effects.growth * t.effects.growth) / 100);
    effects.build = Math.round((effects.build * t.effects.build) / 100);
    effects.wages = Math.round((effects.wages * t.effects.wages) / 100);
    risk += t.risk;
  }
  effects.growth = Math.round((effects.growth * (50 + habitability)) / 100);
  effects.build += Math.max(0, Math.floor((gravity - 100) / 4));

  const size = data.rules.sizes.find((s) => planet.radius < s.maxRadius)!;
  return {
    seed, world: world.name, gravity, temperature, water, atmosphere, radiation, stability, habitability,
    traits, width: size.width, height: size.height, effects, risk,
  };
}

// ---- Hex grid: rows wrap from east to west, and every odd row sits half a hex to the right.

export function hexNeighbors(hex: number, width: number, height: number, wrap = true): number[] {
  const row = Math.floor(hex / width);
  const col = hex % width;
  const shift = row % 2;
  const out: number[] = [];
  for (const [dc, dr] of [[1, 0], [shift, -1], [shift - 1, -1], [-1, 0], [shift - 1, 1], [shift, 1]]) {
    const r = row + dr;
    const c = col + dc;
    if (r < 0 || r >= height || (!wrap && (c < 0 || c >= width))) continue;
    out.push(r * width + ((c + width) % width));
  }
  return out;
}

export function hexDistance(a: number, b: number, width: number, wrap = true): number {
  const ar = Math.floor(a / width);
  const br = Math.floor(b / width);
  const ax = (a % width) - (ar - (ar % 2)) / 2;
  let best = Infinity;
  for (const turn of wrap ? [-width, 0, width] : [0]) {
    const bx = (b % width) + turn - (br - (br % 2)) / 2;
    const dx = ax - bx;
    const dz = ar - br;
    best = Math.min(best, (Math.abs(dx) + Math.abs(dz) + Math.abs(dx + dz)) / 2);
  }
  return best;
}

export function hexesWithin(hex: number, radius: number, width: number, height: number): number[] {
  const out: number[] = [];
  for (let i = 0; i < width * height; i++) if (hexDistance(hex, i, width) <= radius) out.push(i);
  return out;
}

export function createSurface(profile: PlanetProfile, planet: PlanetBody, zone: SecurityZone): PlanetSurface {
  const { width, height, traits } = profile;
  const n = width * height;
  const world = WORLDS.find((w) => w.name === profile.world)!;
  const rng = new SeededRng(hashString(`${profile.seed}:map`));

  // Smoothed noise, then the lowest ground gets the first terrain on the list, and so on up.
  let heights = Array.from({ length: n }, () => rng.int(0, 999));
  for (let pass = 0; pass < 2; pass++) {
    heights = heights.map((h, i) => {
      const near = hexNeighbors(i, width, height);
      return near.reduce((sum, j) => sum + heights[j], h * (8 - near.length));
    });
  }
  const order = heights.map((_, i) => i).sort((a, b) => heights[a] - heights[b] || a - b);
  const total = world.shares.reduce((sum, s) => sum + s.share, 0);
  const terrain = new Array<string>(n);
  order.forEach((hex, rank) => {
    let upTo = 0;
    for (const s of world.shares) {
      upTo += s.share;
      if (rank * total < upTo * n) {
        terrain[hex] = TERRAIN_BY_ID[s.terrain].char;
        break;
      }
    }
  });

  const extra = RESOURCE_LIST.filter((r) => r.mineableIn.includes(zone)).map((r) => r.id);
  const ventPercent = world.ventPercent + traits.reduce((sum, t) => sum + TRAITS[t].ventPercent, 0);
  const fertilePercent = world.fertilePercent + traits.reduce((sum, t) => sum + TRAITS[t].fertilePercent, 0);
  const deposits = new Map<number, Deposit>();
  const vents = new Set<number>();
  const fertile = new Set<number>();
  for (let i = 0; i < n; i++) {
    const hasDeposit = rng.int(1, 100) <= data.rules.depositPercent;
    const kind = rng.int(1, 100);
    const other = rng.pick(extra);
    const size = rng.int(1, 3);
    const hasVent = rng.int(1, 100) <= ventPercent;
    const isFertile = rng.int(1, 100) <= fertilePercent;
    const t = TERRAIN_BY_CHAR[terrain[i]];
    if (hasDeposit) {
      deposits.set(i, { resourceId: kind <= 60 ? planet.primaryResource : kind <= 85 ? planet.secondaryResource : other, size });
    } else if (hasVent && t.rough !== 'W') vents.add(i);
    else if (isFertile && t.rough === 'L') fertile.add(i);
  }

  let vaultHex = -1;
  if (traits.includes('ruins')) {
    vaultHex = rng.int(0, n - 1);
    while (!TERRAIN_BY_CHAR[terrain[vaultHex]].buildable) vaultHex = (vaultHex + 1) % n;
  }
  return { width, height, terrain: terrain.join(''), deposits, vents, fertile, vaultHex };
}

/** Places worth stopping at. They move every few days, so a planet stays worth visiting. */
export function createSites(profile: PlanetProfile, surface: PlanetSurface, epoch: number): Map<number, string> {
  const rng = new SeededRng(hashString(`${profile.seed}:sites:${epoch}`));
  const n = surface.width * surface.height;
  const defs = (data.sites as SiteDef[]).filter((s) => !s.trait || profile.traits.includes(s.trait));
  const out = new Map<number, string>();
  if (surface.vaultHex >= 0) out.set(surface.vaultHex, 'vault');
  for (let i = Math.floor(n / data.rules.hexesPerSite); i > 0; i--) {
    const hex = rng.int(0, n - 1);
    const def = pickWeighted(rng, defs);
    if (!out.has(hex)) out.set(hex, def.id);
  }
  return out;
}

/** The cheapest way between two hexes, without the first. Null if nothing leads there. */
export function findPath(
  width: number,
  height: number,
  from: number,
  to: number,
  cost: (hex: number) => number,
): { path: number[]; cost: number } | null {
  const best = new Map([[from, 0]]);
  const back = new Map<number, number>();
  const open = new Set([from]);
  while (open.size) {
    let at = -1;
    for (const h of open) if (at < 0 || best.get(h)! < best.get(at)!) at = h;
    if (at === to) break;
    open.delete(at);
    for (const h of hexNeighbors(at, width, height)) {
      const total = best.get(at)! + cost(h);
      if (total < (best.get(h) ?? Infinity)) {
        best.set(h, total);
        back.set(h, at);
        open.add(h);
      }
    }
  }
  if (!best.has(to) || best.get(to) === Infinity) return null;
  const path: number[] = [];
  for (let at = to; at !== from; at = back.get(at)!) path.unshift(at);
  return { path, cost: best.get(to)! };
}

export interface GroundFeatures {
  deposit?: Deposit;
  vent?: boolean;
  fertile?: boolean;
}

/** What a colony gains from the ground inside its borders, in percent. */
export function settlementBonus(tiles: readonly { char: string; features?: GroundFeatures }[]): { output: number; growth: number } {
  const s = data.settlement;
  let output = 100;
  let growth = 100;
  for (const { char, features } of tiles) {
    if (features?.deposit) output += features.deposit.size * s.depositOutput;
    if (features?.vent) output += s.ventOutput;
    if (features?.fertile) growth += s.fertileGrowth;
    if (char === 'w') growth += s.waterGrowth;
  }
  return { output: Math.min(s.maxOutput, output), growth: Math.min(s.maxGrowth, growth) };
}

// ---- Vaults: a turn-based puzzle. Power cells open doors, and can be taken back out of them.

export interface VaultGuard {
  hex: number;
  room: number;
  goingDown: boolean;
  disabled?: boolean;
}
export interface VaultState {
  width: number;
  height: number;
  tiles: string; // '#' wall, '.' floor, 'D' door, 'O' open door, 'c' power cell, 'X' core, 'E' entrance
  doorCosts: Record<string, number>;
  hex: number;
  cells: number;
  turnsLeft: number;
  guards: VaultGuard[];
}

const setChar = (s: string, i: number, c: string) => s.slice(0, i) + c + s.slice(i + 1);

/** Rooms from left to right, each behind a door. One cell is always enough to walk on, and the last door takes two. */
export function createVault(seed: number): VaultState {
  const { width, height, wallPercent, turns, finalDoorCost } = data.vault;
  const rng = new SeededRng(seed);
  const walls = [3, 6, 9];
  const doorCosts: Record<string, number> = {};
  let tiles = '';
  for (let i = 0; i < width * height; i++) {
    const row = Math.floor(i / width);
    tiles += row === 0 || row === height - 1 || i % width === 0 || i % width === width - 1 || walls.includes(i % width) ? '#' : '.';
  }
  walls.forEach((col, i) => {
    const hex = rng.int(1, height - 2) * width + col;
    tiles = setChar(tiles, hex, 'D');
    doorCosts[hex] = i === walls.length - 1 ? finalDoorCost : 1;
  });
  const roomTiles = (room: number) => {
    const from = room === 0 ? 1 : walls[room - 1] + 1;
    const to = room < walls.length ? walls[room] - 1 : width - 2;
    const out: number[] = [];
    for (let r = 1; r < height - 1; r++) for (let c = from; c <= to; c++) out.push(r * width + c);
    return out;
  };
  // Broken walls inside the rooms, as long as every room stays in one piece and its doors reachable.
  for (let room = 0; room < 3; room++) {
    for (const hex of roomTiles(room)) {
      if (rng.int(1, 100) > wallPercent) continue;
      const next = setChar(tiles, hex, '#');
      if (roomIsWhole(next, width, height, roomTiles(room))) tiles = next;
    }
  }
  const free = (room: number) => roomTiles(room).filter((h) => tiles[h] === '.');
  const entrance = rng.pick(free(0));
  tiles = setChar(tiles, entrance, 'E');
  for (let room = 0; room < 3; room++) tiles = setChar(tiles, rng.pick(free(room)), 'c');
  tiles = setChar(tiles, rng.pick(free(3)), 'X');
  const guards: VaultGuard[] = [];
  for (const room of [1, 2]) guards.push({ hex: rng.pick(free(room)), room, goingDown: rng.next() < 0.5 });
  return { width, height, tiles, doorCosts, hex: entrance, cells: 0, turnsLeft: turns, guards };
}

function roomIsWhole(tiles: string, width: number, height: number, room: number[]): boolean {
  const open = room.filter((h) => tiles[h] !== '#');
  if (open.length < 4) return false;
  const seen = new Set([open[0]]);
  const queue = [open[0]];
  while (queue.length) {
    for (const h of hexNeighbors(queue.pop()!, width, height, false)) {
      if (tiles[h] === '#' || seen.has(h) || !room.includes(h)) continue;
      seen.add(h);
      queue.push(h);
    }
  }
  if (seen.size !== open.length) return false;
  // Doors beside this room must still touch it.
  for (let h = 0; h < tiles.length; h++) {
    if (tiles[h] !== 'D') continue;
    const beside = hexNeighbors(h, width, height, false).filter((x) => room.includes(x));
    if (beside.length > 0 && !beside.some((x) => tiles[x] !== '#')) return false;
  }
  return true;
}

export type VaultAction = 'move' | 'power' | 'wait';
export interface VaultResult {
  error?: string;
  won?: boolean;
  hits: number;
  closed?: boolean; // out of turns
}

/** Plays one turn. Guards move on every second turn. */
export function stepVault(v: VaultState, action: VaultAction, hex: number): VaultResult {
  const guardAt = (h: number) => v.guards.find((g) => g.hex === h && !g.disabled);
  if (action !== 'wait' && !hexNeighbors(v.hex, v.width, v.height, false).includes(hex)) return { error: 'That is out of reach.', hits: 0 };
  if (action === 'move') {
    if (v.tiles[hex] === '#') return { error: 'A wall is in the way.', hits: 0 };
    if (v.tiles[hex] === 'D') return { error: 'The door has no power.', hits: 0 };
    if (guardAt(hex)) return { error: 'A guard is in the way.', hits: 0 };
    v.hex = hex;
    if (v.tiles[hex] === 'c') {
      v.cells++;
      v.tiles = setChar(v.tiles, hex, '.');
    }
    if (v.tiles[hex] === 'X') return { won: true, hits: 0 };
  } else if (action === 'power') {
    const guard = guardAt(hex);
    if (guard) {
      if (v.cells < 1) return { error: 'You need a power cell to overload a guard.', hits: 0 };
      v.cells--;
      guard.disabled = true;
    } else if (v.tiles[hex] === 'D') {
      if (v.cells < v.doorCosts[hex]) return { error: `This door needs ${v.doorCosts[hex]} power cells.`, hits: 0 };
      v.cells -= v.doorCosts[hex];
      v.tiles = setChar(v.tiles, hex, 'O');
    } else if (v.tiles[hex] === 'O') {
      v.cells += v.doorCosts[hex];
      v.tiles = setChar(v.tiles, hex, 'D');
    } else return { error: 'Nothing there takes power.', hits: 0 };
  }
  v.turnsLeft--;
  let hits = 0;
  if (v.turnsLeft % 2 === 0) for (const g of v.guards) if (!g.disabled && moveGuard(v, g)) hits++;
  return { hits, closed: v.turnsLeft <= 0 };
}

/** A guard strikes if it is next to the rover, closes in if it sees it, and otherwise walks its room. */
function moveGuard(v: VaultState, g: VaultGuard): boolean {
  const far = hexDistance(g.hex, v.hex, v.width, false);
  if (far === 1) return true;
  const steps = hexNeighbors(g.hex, v.width, v.height, false).filter(
    (h) => v.tiles[h] !== '#' && v.tiles[h] !== 'D' && h !== v.hex && !v.guards.some((o) => o !== g && o.hex === h),
  );
  if (far <= data.vault.guardSight) {
    const closer = steps.find((h) => hexDistance(h, v.hex, v.width, false) < far);
    if (closer !== undefined) g.hex = closer;
    return false;
  }
  const row = Math.floor(g.hex / v.width);
  const ahead = steps.find((h) => v.tiles[h] !== 'O' && Math.floor(h / v.width) === row + (g.goingDown ? 1 : -1));
  if (ahead === undefined) g.goingDown = !g.goingDown;
  else g.hex = ahead;
  return false;
}
