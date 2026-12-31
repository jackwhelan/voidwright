/** What the build screen shows before you build. The rules are in server/internal/planet/town.go. */
import data from '../../server/internal/catalog/data/buildings.json';
import { hexDistance, hexesWithin, TERRAIN_BY_CHAR } from './planets';
import type { SurfaceView } from './expedition';
import type { Building, OutpostState, ResourceId } from './types';

type Goods = Partial<Record<ResourceId, number>>;

export interface BuildingDef {
  id: string;
  name: string;
  text: string;
  credits: number;
  goods?: Goods;
  power: number[]; // made, or used if below 0
  jobs?: number[];
  homes?: number[];
  storage?: number[];
  data?: number[];
  morale?: number[];
  defence?: number[];
  hazard?: number[];
  one?: boolean;
}

export const TOWN = data;
export const BUILDINGS = data.buildings as BuildingDef[];
export const BUILDINGS_BY_ID = Object.fromEntries(BUILDINGS.map((b) => [b.id, b])) as Record<string, BuildingDef>;
export const MAX_LEVEL = data.levelCredits.length;

const credits = (n: number, buildPercent: number, costMult: number) => Math.round((n * buildPercent * costMult) / 100);

/** What one level of a building costs. */
export function getBuildingCost(def: BuildingDef, level: number, buildPercent: number, costMult: number): { credits: number; goods: Goods } {
  const goods = Object.fromEntries(Object.entries(def.goods ?? {}).map(([id, n]) => [id, n * data.levelGoods[level - 1]]));
  return { credits: credits(def.credits * data.levelCredits[level - 1], buildPercent, costMult), goods };
}

const worth = (def: BuildingDef, level: number) => data.levelCredits.slice(0, level).reduce((sum, l) => sum + def.credits * l, 0);

export const getMoveCost = (def: BuildingDef, level: number, buildPercent: number, costMult: number) =>
  Math.round((worth(def, level) * data.moveShare * buildPercent * costMult) / 100);

/** The credits that come back for a building. */
export const getRefund = (def: BuildingDef, level: number, buildPercent: number, costMult: number) =>
  Math.floor((worth(def, level) * data.refundShare * buildPercent * costMult) / 100);

export const getRoadCost = (buildPercent: number, costMult: number) => credits(data.roadCredits, buildPercent, costMult);
export const getStageCost = (stage: number, buildPercent: number, costMult: number) => credits(data.stages[stage].credits, buildPercent, costMult);

export const buildingAt = (op: Pick<OutpostState, 'buildings'>, hex: number): Building | undefined => op.buildings?.find((b) => b.hex === hex);

/** The hexes of a colony that nothing stands on and that belong to it, whether or not a building there would touch the others. */
export function freeSpots(op: OutpostState, v: SurfaceView): Set<number> {
  const out = new Set<number>();
  if (op.hex === undefined || !op.works) return out;
  const others = v.settlements.filter((s) => s.hex !== op.hex);
  const taken = new Set(v.settlements.flatMap((s) => [s.hex, ...(s.buildings ?? []).map((b) => b.hex), ...(s.roads ?? [])]));
  for (const hex of hexesWithin(op.hex, data.stages[op.stage ?? 0].border, v.width, v.height)) {
    if (taken.has(hex) || !TERRAIN_BY_CHAR[v.tiles[hex]]?.buildable || v.features[hex]?.site === 'vault') continue;
    const mine = hexDistance(op.hex, hex, v.width);
    if (others.every((s) => hexDistance(s.hex, hex, v.width) >= mine)) out.add(hex);
  }
  return out;
}

/** The share of jobs that people fill, from 0 to 1. */
export const staffed = (op: OutpostState) => (op.works?.jobs ? Math.min(1, (op.population * data.workersShare) / op.works.jobs) : 1);
