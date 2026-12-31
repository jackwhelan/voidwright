/**
 * What a planet is like and what lies on its surface, all worked out from its seed.
 * server/internal/planet works out the same profile: both must draw random numbers in the same order.
 */
import data from '../../server/internal/catalog/data/planets.json';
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
const WORLDS = data.worlds as WorldDef[];
export const TRAITS = Object.fromEntries((data.traits as TraitDef[]).map((t) => [t.id, t])) as Record<string, TraitDef>;
export const SITES = Object.fromEntries((data.sites as SiteDef[]).map((s) => [s.id, s])) as Record<string, SiteDef>;
export const COLONY_EVENTS = Object.fromEntries((data.events as ColonyEventDef[]).map((e) => [e.id, e])) as Record<string, ColonyEventDef>;

/** How big a planet is, by its radius on the system map. */
export function planetSize(radius: number): string {
  return mapSize(radius)?.name ?? '';
}

export const mapSize = (radius: number) => data.rules.sizes.find((s) => radius < s.maxRadius);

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

export function pickWeighted<T extends { weight: number }>(rng: SeededRng, items: readonly T[]): T {
  let roll = rng.int(1, items.reduce((sum, i) => sum + i.weight, 0));
  for (const item of items) {
    roll -= item.weight;
    if (roll <= 0) return item;
  }
  return items[items.length - 1];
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

/** The hexes at most `radius` away. Looks only nearby, because the biggest maps have thousands. */
export function hexesWithin(hex: number, radius: number, width: number, height: number): number[] {
  const row = Math.floor(hex / width);
  const from = (hex % width) - radius;
  const span = Math.min(width, 2 * radius + 1);
  const out: number[] = [];
  for (let r = Math.max(0, row - radius); r <= Math.min(height - 1, row + radius); r++) {
    for (let c = from; c < from + span; c++) {
      const i = r * width + (((c % width) + width) % width);
      if (hexDistance(hex, i, width) <= radius) out.push(i);
    }
  }
  return out.sort((a, b) => a - b);
}

/** The cheapest way between two hexes, without the first. Null if nothing leads there. */
export function findPath(
  width: number,
  height: number,
  from: number,
  to: number,
  cost: (hex: number) => number,
  wrap = true,
): { path: number[]; cost: number } | null {
  const best = new Map([[from, 0]]);
  const back = new Map<number, number>();
  // Costs are small whole numbers, so hexes wait in a row for each total instead of a sorted list.
  const waiting: number[][] = [[from]];
  search: for (let total = 0; total < waiting.length; total++) {
    for (const at of waiting[total] ?? []) {
      if (best.get(at)! < total) continue;
      if (at === to) break search;
      for (const h of hexNeighbors(at, width, height, wrap)) {
        const next = total + cost(h);
        if (next < (best.get(h) ?? Infinity)) {
          best.set(h, next);
          back.set(h, at);
          (waiting[next] ??= []).push(h);
        }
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

/** How fast people come to live on a spot, in percent, from the ground nearby. */
export function groundGrowth(tiles: readonly { char: string; features?: GroundFeatures }[]): number {
  const s = data.settlement;
  let growth = 100;
  for (const { char, features } of tiles) {
    if (features?.fertile) growth += s.fertileGrowth;
    if (char === 'w') growth += s.waterGrowth;
  }
  return Math.min(s.maxGrowth, growth);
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

export type VaultAction = 'move' | 'power' | 'wait';
