/** What the planet and colony screens show. The rules are in server/internal/planet. */
import { regionOf } from './colonies';
import { moraleFromNeeds } from './buildings';
import {
  PLANET_RULES,
  type GroundFeatures,
  type PlanetProfile,
  type VaultState,
} from './planets';
import type { CaveView, CrewMember } from './crew';
import { STAY_MORALE } from './lives';
import type { Building, OutpostState, ProjectState, ResourceId } from './types';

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
  // The rest is only there on a trip with a crew.
  crew?: CrewMember[];
  maxHull?: number;
  capacity?: number;
  items?: Record<string, number>; // what is left, in uses for those that have them
  camps?: number[];
  stored?: Partial<Record<ResourceId, number>>;
  goal?: string;
  done?: number;
  dug?: number[];
  flown?: boolean;
  under?: CaveView | null;
  waitHours?: number; // while the ship is away
  // Only for a crew that a small ship took down.
  ship?: number;
  flying?: 'down' | 'up';
  alone?: boolean; // they work by themselves
  homeward?: boolean;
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
  /** The rest of the land is for pilots without a colony, which this one has. */
  kept?: boolean;
  /** Whose lights everyone sees from orbit, with a finished grand project. Those that no player owns also have a name, who runs them, people, and whether they sell supplies. Once pilots have brought some: the days that each supply lasts, the days supplied in this stage, whether there is no land left, and who brought most for each stage. */
  towns?: {
    hex: number;
    stage: number;
    look?: number;
    project?: string;
    monument?: string;
    name?: string;
    owner?: string;
    people?: number;
    sells?: boolean;
    stock?: Partial<Record<ResourceId, number>>;
    supplied?: number;
    full?: boolean;
    founders?: { stage: number; names: string[] }[];
    /** What it builds this week, and the goods it still needs for that. */
    works?: { name: string; left?: Partial<Record<ResourceId, number>>; daysLeft: number };
  }[];
}
/** What anyone can see of a grand project. */
export interface ProjectView extends ProjectState {
  level: number; // how far it is built: 1 for its foundations, 2 half way, 3 done
  helpers?: string[]; // who gave something
  more?: number; // how many others did
}
export interface SurfaceSettlement {
  hex: number;
  owner: string;
  name?: string; // of a colony that no player owns
  mine: boolean;
  stage?: number;
  /** How it is doing: nothing if well, 1 strained, 2 neglected, 3 nearly lost. */
  look?: number;
  buildings?: Building[];
  roads?: number[];
  project?: ProjectView;
  monument?: { kind: string; hex: number };
  port?: { hex: number; level: number };
}
/** What is left of a colony. */
export interface SurfaceRuin {
  hex: number;
  days: number; // since it was left
  buildings?: Building[];
  roads?: number[];
  project?: ProjectView;
  monument?: { kind: string; hex: number };
  port?: { hex: number; level: number };
  claim?: number; // days in which only its former owner may settle here
  mine?: boolean; // that is this player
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
  ruins?: SurfaceRuin[];
  noWays?: boolean; // nothing to go down into
  rev: number;
  /** After the first scan. The smallest planets are one region without a name. */
  regions?: { kind: string; name: string }[];
  regionOf?: string; // for each hex 'a' for the first region, 'b' for the second
}

/** What turns one SurfaceView into the next. */
export interface SurfaceChange {
  planetId: string;
  rev: number;
  hexes: { hex: number; known: string; tile: string; feature?: SurfaceView['features'][string] }[];
  passes: string[];
  epoch: number;
  settlements: SurfaceSettlement[];
  ruins?: SurfaceRuin[];
  regions?: SurfaceView['regions'];
  regionOf?: string;
}

/** Null if the change does not follow on from this view. */
export function applySurfaceChange(view: SurfaceView | null | undefined, c: SurfaceChange): SurfaceView | null {
  if (view?.planetId !== c.planetId || view.rev !== c.rev - 1) return null;
  const known = view.known.split('');
  const tiles = view.tiles.split('');
  const features = { ...view.features };
  for (const h of c.hexes) {
    known[h.hex] = h.known;
    tiles[h.hex] = h.tile;
    if (h.feature) features[h.hex] = h.feature;
    else delete features[h.hex];
  }
  return {
    ...view, rev: c.rev, known: known.join(''), tiles: tiles.join(''), features, passes: c.passes, epoch: c.epoch, settlements: c.settlements, ruins: c.ruins,
    ...(c.regions && { regions: c.regions, regionOf: c.regionOf }), // only sent when they become known
  };
}

export const moraleMult = (op: OutpostState) =>
  op.tier === 'colony' ? PLANET_RULES.colony.outputAtZero + op.morale * PLANET_RULES.colony.outputPerMorale : 1;

/** Where morale settles by itself. */
export const restingMorale = (op: OutpostState) => PLANET_RULES.colony.moraleFloor + (op.works?.morale ?? 0) + (op.variety ?? 0) + (regionOf(op)?.morale ?? 0) + moraleFromNeeds(op) + STAY_MORALE * (op.settled ?? 0);

/** How much morale people lose each hour: less where life is comfortable. */
export function moraleLoss(p: Pick<PlanetProfile, 'habitability'>): number {
  const c = PLANET_RULES.colony;
  return c.moraleLossPerHour - p.habitability * c.moraleKeptPerComfort;
}
