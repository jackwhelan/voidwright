import { RESOURCES } from './catalog';
import ports from '../../server/internal/catalog/data/ports.json';
import { RULES } from './rules';
import { SKY } from './sky';
import type { ResourceId, SimStateSnapshot, StarSystemDef } from './types';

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

/** How much of the hold a pilot's passengers take, in m³. It is taken off the hold's size. passengerRoom in server/internal/sim/ports.go does the same. */
export const passengerRoom = (snap: Pick<SimStateSnapshot, 'hauls' | 'player'>): number =>
  (snap.player.settlers ?? 0) * SKY.nova.personVolume +
  (snap.hauls?.taken ?? []).reduce((sum, j) => sum + (j.group ? j.quantity * ports.passengers.volume : 0), 0);

/** What is in the hold that is not for a haul job. */
export function ownCargo(snap: SimStateSnapshot): (id: ResourceId) => number {
  const notTheirs = haulGoods(snap);
  return (id) => Math.max(0, (snap.player.cargo[id] ?? 0) - (notTheirs[id] ?? 0));
}

/** What a pilot has loaded for their jobs and not delivered yet. haulGoodsLocked in server/internal/sim/hauls.go does the same. */
export function haulGoods(snap: SimStateSnapshot): Partial<Record<ResourceId, number>> {
  const out: Partial<Record<ResourceId, number>> = {};
  const mp = snap.multiplayer;
  const moves = (mp?.contracts ?? []).filter((c) => c.kind === 'move' && c.status === 'accepted' && c.assigneeId === mp!.playerId);
  for (const j of [...(snap.hauls?.taken ?? []).filter((t) => !t.group), ...moves]) out[j.resourceId!] = (out[j.resourceId!] ?? 0) + (j.loaded ?? 0) - (j.delivered ?? 0);
  return out;
}
