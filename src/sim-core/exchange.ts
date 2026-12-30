import { RESOURCES } from './catalog';
import { exchangeBuys, RULES } from './rules';
import type { ResourceId, StarSystemDef } from './types';
import { hydrateStarSystem } from './universe';

/**
 * Prices and volumes that the menus show. The rules are in
 * server/internal/sim/exchange.go.
 */

export type Goods = Partial<Record<ResourceId, number>>;

const { market: M, fleet: F } = RULES;

export function clampMarketMultiplier(mult: number): number {
  if (!Number.isFinite(mult)) return 1.0;
  return Math.min(M.multiplierMax, Math.max(M.multiplierMin, mult));
}

/** Prices a sale one unit at a time as the price falls, until the allowance runs out. */
export function priceSale(resourceId: ResourceId, multiplier: number, units: number, allowance: number) {
  const base = RESOURCES[resourceId].basePrice * exchangeBuys(resourceId);
  let mult = multiplier;
  let total = 0;
  let sold = 0;
  while (sold < units && total + base * mult <= allowance) {
    total += base * mult;
    mult = clampMarketMultiplier(mult - M.impactPerUnit);
    sold++;
  }
  return { sold, credits: Math.floor(total), multiplier: mult };
}

export function pricePurchase(resourceId: ResourceId, multiplier: number, units: number) {
  const base = RESOURCES[resourceId].basePrice * M.exchangeSells;
  let mult = multiplier;
  let total = 0;
  for (let i = 0; i < units; i++) {
    total += base * mult;
    mult = clampMarketMultiplier(mult + M.impactPerUnit);
  }
  return { credits: Math.ceil(total), multiplier: mult };
}

export function goodsVolume(goods: Goods | undefined): number {
  let total = 0;
  for (const [id, qty] of Object.entries(goods ?? {}) as Array<[ResourceId, number]>) total += qty * (RESOURCES[id]?.volumePerUnit ?? 0);
  return total;
}

const beltTotals = new Map<string, Goods>();

/** What AI miners can dig up in a system when its reserves are full. */
export function getReserveMax(star: StarSystemDef): Goods {
  const key = `${star.id}:${star.seed}`;
  let totals = beltTotals.get(key);
  if (!totals) {
    totals = {};
    for (const a of hydrateStarSystem(star).asteroids) {
      totals[a.resourceId] = (totals[a.resourceId] ?? 0) + a.maxAmount * F.reservePerBeltUnit;
    }
    beltTotals.set(key, totals);
  }
  return totals;
}
