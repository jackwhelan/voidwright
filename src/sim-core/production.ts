import recipes from '../../server/internal/catalog/data/recipes.json';
import { RESOURCE_IDS, RESOURCES } from './catalog';
import { RULES } from './rules';
import type { ProductionJob, RecipeDef, ResourceId } from './types';

/**
 * Making goods. The server's copy is server/internal/catalog/recipes.go and
 * server/internal/sim/production.go, and both must give the same results.
 */

export const RECIPE_LIST = recipes as RecipeDef[];
export const RECIPES = Object.fromEntries(RECIPE_LIST.map((r) => [r.makes, r])) as Partial<Record<ResourceId, RecipeDef>>;

export interface JobPlan {
  take: Partial<Record<ResourceId, number>>;
  /** What the player still needs, in the most basic form they can use. */
  missing: Partial<Record<ResourceId, number>>;
  seconds: number;
  fee: number;
}

/** Works out a job from what is in stock. With `deep` it also makes parts that are short, where `canMake` allows. */
export function planJob(
  makes: ResourceId,
  count: number,
  deep: boolean,
  stock: (id: ResourceId) => number,
  canMake: (r: RecipeDef) => boolean,
): JobPlan {
  const plan: JobPlan = { take: {}, missing: {}, seconds: 0, fee: 0 };
  let value = 0;
  const build = (id: ResourceId, n: number) => {
    const recipe = RECIPES[id]!;
    plan.seconds += recipe.seconds * n;
    value += RESOURCES[id].basePrice * n;
    for (const need of RESOURCE_IDS) {
      let want = (recipe.needs[need] ?? 0) * n;
      if (want === 0) continue;
      const use = Math.min(want, stock(need) - (plan.take[need] ?? 0));
      if (use > 0) {
        plan.take[need] = (plan.take[need] ?? 0) + use;
        want -= use;
      }
      const part = RECIPES[need];
      if (want > 0 && deep && part && canMake(part)) build(need, want);
      else if (want > 0) plan.missing[need] = (plan.missing[need] ?? 0) + want;
    }
  };
  build(makes, count);
  plan.fee = Math.ceil(value * RULES.production.feeShare - 1e-9);
  return plan;
}

/** Works through the line at each place. Returns what is still being made, and what was finished. */
export function stepJobs(jobs: readonly ProductionJob[], dt: number): { left: ProductionJob[]; done: ProductionJob[] } {
  const spent = new Map<string, number>();
  const left: ProductionJob[] = [];
  const done: ProductionJob[] = [];
  for (const job of jobs) {
    const used = spent.get(job.place) ?? 0;
    if (job.secLeft > dt - used) {
      left.push({ ...job, secLeft: job.secLeft - (dt - used) });
      spent.set(job.place, dt);
    } else {
      done.push(job);
      spent.set(job.place, used + job.secLeft);
    }
  }
  return { left, done };
}
