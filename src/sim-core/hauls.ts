import { RESOURCES } from './catalog';
import { RULES } from './rules';
import type { ResourceId, StarSystemDef } from './types';

/** What moving goods is worth. haulPay in server/internal/sim/hauls.go does the same. */
export function suggestedPay(resourceId: ResourceId, units: number, ly: number, hazard: number): number {
  const h = RULES.haul;
  const res = RESOURCES[resourceId];
  const loads = Math.ceil((units * res.volumePerUnit) / h.load - 1e-9);
  const trip = (h.credits + h.perLY * ly) * (1 + h.perHazard * hazard);
  return Math.round(loads * trip + h.valueShare * units * res.basePrice);
}

export const payBetween = (resourceId: ResourceId, units: number, a: StarSystemDef, b: StarSystemDef): number =>
  suggestedPay(resourceId, units, Math.hypot(a.x - b.x, a.y - b.y), Math.max(a.hazardLevel, b.hazardLevel));
