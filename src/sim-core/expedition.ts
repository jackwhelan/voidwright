/** What the planet and colony screens show. The rules are in server/internal/planet. */
import {
  PLANET_RULES,
  type GroundFeatures,
  type PlanetProfile,
  type VaultState,
} from './planets';
import type { OutpostState, ResourceId } from './types';

export const KNOW_TERRAIN = 2;
export const KNOW_DEPOSITS = 4;
export const KNOW_SITES = 8; // until sites move
export const EXPLORED = 16;

export type SurveyFocus = 'minerals' | 'terrain' | 'signals';

export interface Expedition {
  planetId: string;
  landing: number;
  hex: number;
  power: number;
  maxPower: number;
  hull: number;
  haul: Partial<Record<ResourceId, number>>;
  site: string | null; // waiting for a choice
  vault: VaultState | null;
  log: string;
}

// ---- What the player's screen is told. Hidden ground is left out, not just covered up.

export interface PlanetInfo {
  world: string;
  gravity: number;
  temperature: number;
  water: number;
  atmosphere: string;
  radiation: number;
  stability: number;
  habitability: number;
  traits: string[];
  hiddenTraits: number;
  surveyed: boolean;
}
export interface SurfaceSettlement {
  hex: number;
  owner: string;
  mine: boolean;
}
export interface SurfaceView {
  planetId: string;
  width: number;
  height: number;
  known: string;
  tiles: string; // '?' unknown, L/H/W from a rough scan, otherwise a terrain char
  features: Record<string, GroundFeatures & { site?: string; used?: boolean }>;
  passes: string[];
  epoch: number;
  settlements: SurfaceSettlement[];
}

export const moraleMult = (op: OutpostState) =>
  op.tier === 'colony' ? PLANET_RULES.colony.outputAtZero + op.morale * PLANET_RULES.colony.outputPerMorale : 1;

/** How much morale people lose each hour: less where life is comfortable. */
export function moraleLoss(p: Pick<PlanetProfile, 'habitability'>): number {
  const c = PLANET_RULES.colony;
  return c.moraleLossPerHour - p.habitability * c.moraleKeptPerComfort;
}
