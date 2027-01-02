/** What the crew screens show. The rules are in server/internal/planet/crew.go and cave.go. */
import data from '../../server/internal/catalog/data/expeditions.json';
import LIVES from '../../server/internal/catalog/data/lives.json';
import { RESOURCES } from './catalog';
import type { Expedition } from './expedition';
import type { Terrain } from './planets';
import type { ResourceId } from './types';

export interface CrewMember {
  id: number;
  name: string;
  role: string;
  habit: string;
  face: number;
  trips: number;
  skill: number; // 1 to 3
  hurt?: boolean;
  /** Further habits. */
  more?: string[];
  friends?: { id: number; name: string }[];
  /** What happened to them, oldest first. */
  log?: { text: string; big?: boolean }[];
  wish?: string;
  /** The system they come from, and the colony there, if they wish to see it again. */
  wishAt?: string;
  wishHome?: string;
  wishDone?: boolean;
  mourns?: boolean;
}
export interface CrewMemberView extends CrewMember {
  restMin: number;
  out: boolean;
}
export interface CrewPack {
  crew: number[];
  items: Record<string, number>;
  goal: string;
  boat?: number;
}
export interface CrewView {
  members: CrewMemberView[];
  candidates: CrewMember[];
  roster: number;
  slots: number;
  camps: number;
  gear: Record<string, number>;
  last: CrewPack | null;
  memorial: string[] | null;
  /** The ships in the hangar that can take a crew down. */
  boats?: { shipId: number; slots: number; speed: number }[];
}
export interface CaveView {
  kind: string;
  width: number;
  height: number;
  tiles: string; // '?' unseen, '#' rock, '.' floor, '~' slow, 'E' up, '>' down, 'f' find, 'a' air, 'c' cell, 'D' door, 'O' open door, 'X' core
  level: number;
  levels: number;
  hex: number;
  air: number;
  maxAir: number;
  cells: number;
  wayOut: number;
  creatures: number[];
  moving: boolean;
}

export interface CrewChoice {
  label: string;
  role?: string;
  power?: number;
  odds: number;
  danger?: boolean;
}
export interface CrewPlace {
  id: string;
  name: string;
  text: string;
  leads?: string;
  choices?: CrewChoice[];
}

export const CREW = data.rules;
export const CAVE = data.cave;
export const CREW_ITEMS = data.items as { id: string; name: string; text: string; slots: number; credits: number; most: number; uses?: number; spent?: boolean }[];
export const CREW_GOALS = data.goals;
const index = <T extends { id: string }>(list: readonly T[]) => Object.fromEntries(list.map((x) => [x.id, x])) as Record<string, T>;
export const CREW_ROLES = index(data.roles);
export const CREW_HABITS = index(data.habits as { id: string; name: string; text: string; odds?: number }[]);
export const CREW_PLACES = index([...data.sites, ...data.camp, ...data.finds] as CrewPlace[]);
export const UNDER_KINDS = index(data.under);
const EXTRA = data.extra as Record<string, CrewChoice>;
/** What each person eats and breathes on a trip. */
export const CREW_SUPPLIES: ResourceId[] = ['life_support', 'food'];

export const isCrewTrip = (e: Expedition | null | undefined): e is Expedition & { crew: CrewMember[]; items: Record<string, number>; stored: Partial<Record<ResourceId, number>> } =>
  (e?.maxHull ?? 0) > 0;

/** The member with a role who can use it. */
export function fit(e: Expedition, role?: string): CrewMember | undefined {
  return (e.crew ?? []).filter((m) => m.role === role && !m.hurt).sort((a, b) => b.skill - a.skill)[0];
}

/** The choices a crew has at a place, which come after those a rover has. */
export const crewChoices = (site: string): CrewChoice[] => CREW_PLACES[site]?.choices ?? (EXTRA[site] ? [EXTRA[site]] : []);

/** All habits of somebody, their own first. */
export const habitsOf = (m: CrewMember) => [m.habit, ...(m.more ?? [])].flatMap((id) => CREW_HABITS[id] ?? []);

/** Whether two friends are along, both on their feet. */
export const friendsAlong = (crew: readonly CrewMember[]): boolean =>
  crew.some((m) => !m.hurt && m.friends?.some((f) => crew.some((o) => o.id === f.id && !o.hurt)));

/** In percent. */
export function crewOdds(e: Expedition, c: CrewChoice): number {
  if (c.odds >= 100) return 100;
  let odds = c.odds + (e.crew ?? []).flatMap(habitsOf).reduce((n, h) => n + (h.odds ?? 0), 0);
  const m = fit(e, c.role);
  if (m) odds += CREW.roleOdds + CREW.skillOdds * m.skill;
  if (c.danger && fit(e, 'guard')) odds += CREW.guardOdds;
  if (friendsAlong(e.crew ?? [])) odds += LIVES.friendOdds;
  return Math.min(CREW.mostOdds, odds);
}

/** How likely a dangerous choice is to hurt somebody, in percent. */
export function crewRisk(e: Expedition, c: CrewChoice): number {
  if (!c.danger) return 0;
  const hurt = fit(e, 'medic') ? Math.round((CREW.hurtPercent * CREW.medicPercent) / 100) : CREW.hurtPercent;
  return Math.max(1, Math.round(((100 - crewOdds(e, c)) * hurt) / 100));
}

export const crewChoiceCost = (e: Expedition, c: CrewChoice) =>
  c.role === 'engineer' && fit(e, 'engineer') ? Math.max(0, (c.power ?? 0) - CREW.engineerSaves) : c.power ?? 0;

/** What ground costs a crew to cross. */
export function crewMoveCost(e: Expedition, t: Pick<Terrain, 'cost'> & { id?: string }): number {
  let { cost } = t;
  if (cost > 2 && fit(e, 'pilot')) cost--;
  if (t.id === 'mountains' && (e.items?.climbing ?? 0) > 0) cost = Math.min(cost, CREW.climbCost);
  return cost;
}

export const packSlots = (items: Record<string, number>) => CREW_ITEMS.reduce((n, i) => n + i.slots * (items[i.id] ?? 0), 0);

export const mostOf = (v: CrewView, id: string) => (id === 'camp' ? v.camps : CREW_ITEMS.find((i) => i.id === id)!.most);

/** What suits a goal, as far as it fits. */
export function packFor(v: CrewView, goal: string): Record<string, number> {
  const items: Record<string, number> = {};
  let left = v.slots;
  for (const id of CREW_GOALS.find((g) => g.id === goal)?.pack ?? []) {
    const def = CREW_ITEMS.find((i) => i.id === id)!;
    if (def.slots <= left && (items[id] ?? 0) < mostOf(v, id)) {
      items[id] = (items[id] ?? 0) + 1;
      left -= def.slots;
    }
  }
  return items;
}

/** Up to three rested people, of as many roles as possible and the most skilled first. */
export function pickCrew(v: CrewView): number[] {
  const free = v.members.filter((m) => !m.restMin && !m.out).sort((a, b) => b.skill - a.skill || b.trips - a.trips);
  const first = free.filter((m, i) => free.findIndex((o) => o.role === m.role) === i);
  return [...first, ...free.filter((m) => !first.includes(m))].slice(0, CREW.size).map((m) => m.id);
}

/** The credits that missing equipment and supplies cost, and the supplies that are missing. */
export function packCost(v: CrewView, pack: CrewPack, stock: (id: ResourceId) => number): { credits: number; lacking: [ResourceId, number][] } {
  let credits = 0;
  for (const i of CREW_ITEMS) credits += Math.max(0, (pack.items[i.id] ?? 0) - (v.gear[i.id] ?? 0)) * i.credits;
  const lacking = CREW_SUPPLIES.map((id) => [id, Math.max(0, pack.crew.length - stock(id))] as [ResourceId, number]).filter(([, n]) => n > 0);
  for (const [id, n] of lacking) credits += n * RESOURCES[id].basePrice * CREW.supplyPrice;
  return { credits: Math.ceil(credits), lacking };
}
