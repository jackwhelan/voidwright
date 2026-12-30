import { RESOURCES } from './catalog';
import { RESEARCH_TREE } from './phase1-catalog';
import { exchangeBuys, RULES } from './rules';
import type { AutomatedShip, OreReserve, ResearchId, ResourceId, StarSystemDef } from './types';
import { hydrateStarSystem } from './universe';

/**
 * The exchange, warehouses and AI fleet rules. The server's copy is
 * server/internal/sim/exchange.go, and both must give the same results.
 */

export type Goods = Partial<Record<ResourceId, number>>;
/** System id -> what the player keeps there. */
export type Warehouses = Record<string, Goods>;
export type Reserves = Record<string, Partial<Record<ResourceId, OreReserve>>>;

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

export function takeGoods(goods: Goods, resourceId: ResourceId, qty: number): void {
  const left = (goods[resourceId] ?? 0) - qty;
  if (left > 0) goods[resourceId] = left;
  else delete goods[resourceId];
}

export function takeFromWarehouse(all: Warehouses, systemId: string, resourceId: ResourceId, qty: number): void {
  const goods = all[systemId];
  if (!goods) return;
  takeGoods(goods, resourceId, qty);
  if (Object.keys(goods).length === 0) delete all[systemId];
}

/** Stores what fits and returns how much that was. */
export function fillWarehouse(all: Warehouses, systemId: string, resourceId: ResourceId, qty: number, capacityMult = 1): number {
  const free = M.warehouseCapacity * capacityMult - goodsVolume(all[systemId]);
  const fit = Math.max(0, Math.min(qty, Math.floor((free + 1e-9) / RESOURCES[resourceId].volumePerUnit)));
  if (fit > 0) {
    const goods = (all[systemId] ??= {});
    goods[resourceId] = (goods[resourceId] ?? 0) + fit;
  }
  return fit;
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

export function getReserve(reserves: Reserves, star: StarSystemDef, resourceId: ResourceId): OreReserve | undefined {
  let found = reserves[star.id];
  if (!found) {
    found = reserves[star.id] = {};
    for (const [id, max] of Object.entries(getReserveMax(star)) as Array<[ResourceId, number]>) found[id] = { left: max, max };
  }
  // Belts can hold ore that they did not when the game was saved.
  const max = found[resourceId] ? undefined : getReserveMax(star)[resourceId];
  if (max) found[resourceId] = { left: max, max };
  return found[resourceId];
}

export function refillReserves(reserves: Reserves, dt: number): void {
  for (const sys of Object.values(reserves)) {
    for (const r of Object.values(sys) as OreReserve[]) r.left = Math.min(r.max, r.left + (r.max * F.reserveRefillPerHour * dt) / 3600);
  }
}

export function getFleetLimit(research: readonly ResearchId[]): number {
  return research.reduce((n, id) => n + (RESEARCH_TREE[id]?.effects?.fleetSlots ?? 0), F.baseLimit);
}

export interface UpkeepState {
  accum: number;
  unpaid: boolean;
}

/**
 * Charges for the fleet at intervals and reports whether it may work. A fleet that
 * cannot be paid for stops until it can, without building up debt.
 */
export function payFleetUpkeep(
  state: UpkeepState,
  ships: readonly AutomatedShip[],
  dt: number,
  credits: number,
  pay: (fee: number) => void,
  onUnpaid: (fee: number) => void,
): boolean {
  if (ships.length === 0) {
    state.accum = 0;
    state.unpaid = false;
    return false;
  }
  state.accum += dt;
  if (state.accum < F.upkeepIntervalSec) return !state.unpaid;
  const fee = Math.round((ships.length * F.upkeepPerShipHour * F.upkeepIntervalSec) / 3600);
  if (credits < fee) {
    if (!state.unpaid) onUnpaid(fee);
    state.accum = F.upkeepIntervalSec;
    state.unpaid = true;
    return false;
  }
  state.accum = state.unpaid ? 0 : state.accum - F.upkeepIntervalSec;
  state.unpaid = false;
  pay(fee);
  return true;
}
