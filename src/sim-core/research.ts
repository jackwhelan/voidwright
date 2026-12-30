import ships from '../../server/internal/catalog/data/ships.json';
import { RESEARCH_TREE } from './phase1-catalog';
import { RULES } from './rules';
import type {
  HullDef,
  PlayerState,
  ResearchBonus,
  ResearchDef,
  ResearchId,
  ResearchMultiplier,
  ResourceId,
  TuningDef,
  TuningSlot,
  TuningStat,
} from './types';

const R = RULES.research;

export const TUNING_LIST = ships.tunings as TuningDef[];
export const TUNINGS: Record<string, TuningDef> = Object.fromEntries(TUNING_LIST.map((t) => [t.id, t]));
/** In the order of ships.json, so results never depend on the order things were fitted. */
export const TUNING_SLOTS = [...new Set(TUNING_LIST.map((t) => t.slot))];

/** Multiplies together what finished research does to one thing. */
export function researchEffect(done: readonly ResearchId[], key: ResearchMultiplier): number {
  return done.reduce((m, id) => m * (RESEARCH_TREE[id]?.effects?.[key] ?? 1), 1);
}

/** Adds up what finished research allows more of. */
export function researchBonus(done: readonly ResearchId[], key: ResearchBonus): number {
  return done.reduce((n, id) => n + (RESEARCH_TREE[id]?.effects?.[key] ?? 0), 0);
}

export function researchGoods(def: ResearchDef): Partial<Record<ResourceId, number>> {
  return def.costRelics > 0 ? { ...def.data, relic: def.costRelics } : { ...def.data };
}

export const researchSpeed = (labs: number) => 1 + labs * R.labSpeed;

/** Multiplies together what the ship's tunings do to one stat. */
export function tune(tuning: PlayerState['tuning'] | undefined, stat: TuningStat): number {
  return TUNING_SLOTS.reduce((m, slot: TuningSlot) => m * (TUNINGS[tuning?.[slot] ?? '']?.effects[stat] ?? 1), 1);
}

/** What the ship holds in a given hull. */
export function holdSize(tuning: PlayerState['tuning'] | undefined, hull: HullDef): number {
  return Math.round(hull.cargoCapacity * tune(tuning, 'cargo'));
}
