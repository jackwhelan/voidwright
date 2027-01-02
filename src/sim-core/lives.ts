/** The lives of the crew and of the captains of AI ships. The rules are in server/internal/sim/captains.go, crew_lives.go and letters.go. */
import data from '../../server/internal/catalog/data/lives.json';
import { CREW, type CrewMember } from './crew';
import { starById } from './galaxy';
import type { AutomatedShipRole, SimStateSnapshot } from './types';

export interface Captain {
  name: string;
  face: number;
  manner: string;
  strength: string;
  hours: number;
  /** Missing while they wait for a ship. */
  shipId?: string;
  /** How long their ship still does nothing. */
  lateSec?: number;
  note?: string;
  /** Somebody from the crew, who can go back to it. */
  crew?: CrewMember;
}
/** A message from the crew, a captain, or somebody who has settled. */
export interface Letter {
  id: number;
  from: string;
  /** Who they are. */
  line: string;
  face: number;
  role: string;
  title: string;
  text: string[];
  answers?: string[];
  chosen?: number;
  /** They chose by themselves. */
  alone?: boolean;
  reply?: string;
  /** What came of it. */
  got?: string;
  unread?: boolean;
}
export interface Settler extends CrewMember {
  outpostId: string;
  place: string;
}

const C = data.captains;
export const STAY_MORALE = data.stayMorale;
export const FRIEND_ODDS = data.friendOdds;
export const MOURN_DAYS = data.mournHours / 24;
const wishes = Object.fromEntries(data.wishes.map((w) => [w.id, { name: w.name, how: w.how }]));
/** What somebody would like, and how it comes true. */
export function wishOf(snap: SimStateSnapshot, m: CrewMember): { name: string; how: string } | null {
  const w = wishes[m.wish ?? ''];
  const filled = (text: string) => text.replace('{place}', m.wishHome ?? '').replace('{system}', starById(snap.knownStars, m.wishAt ?? '')?.name ?? 'their home').replace('{ly}', String(data.farLY));
  return w ? { name: filled(w.name), how: filled(w.how) } : null;
}

/** 0 when new, 1 when steady and 2 as a veteran. */
export const stageOf = (c: Captain): number => C.hours.filter((h) => c.hours >= h).length - 1;
export const stageName = (c: Captain): string => C.names[stageOf(c)];
/** The hours of work to the next stage, or null for a veteran. */
export const hoursToNext = (c: Captain): number | null => (stageOf(c) + 1 < C.hours.length ? C.hours[stageOf(c) + 1] - c.hours : null);

/** What a captain is good at, and what it does now for their kind of ship. */
export function strengthOf(c: Captain, role: AutomatedShipRole): { name: string; text: string } | null {
  const s = C.strengths.find((x) => x.id === c.strength);
  const text = (s?.text as Partial<Record<AutomatedShipRole, string>> | undefined)?.[role];
  return s && text ? { name: s.name, text: text.replace('{n}', String(Math.round((s.percent * (stageOf(c) + 1)) / C.hours.length))) } : null;
}

/** The way somebody talks, and what they say these days. */
export function saysOf(c: Captain): { manner: string; line: string } {
  const m = C.manners.find((x) => x.id === c.manner) ?? C.manners[0];
  return { manner: m.name, line: c.shipId ? m.lines[stageOf(c)] : m.waits };
}

/** Older servers have no captains and no letters. */
export const captainOf = (snap: SimStateSnapshot, shipId: string): Captain | undefined => snap.captains?.find((c) => c.shipId === shipId);
export const unreadLetters = (snap: SimStateSnapshot): Letter[] => (snap.letters ?? []).filter((l) => l.unread);
export const isOpenLetter = (l: Letter): boolean => Boolean(l.answers?.length) && l.chosen === undefined;
/** Whoever has the skill, and is not on a planet. */
export const canCommand = (m: CrewMember): boolean => m.skill > CREW.skillTrips.length;
