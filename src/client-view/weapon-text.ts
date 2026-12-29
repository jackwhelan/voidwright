import type { ComputedShipStats } from '../sim-core/types';

/** How hard a weapon hits, for a module or for a whole ship. */
export function weaponPower(w: Partial<Pick<ComputedShipStats, 'weaponType' | 'weaponDps' | 'weaponFireInterval'>>): string {
  const dps = w.weaponDps ?? 0;
  return w.weaponType === 'missiles' ? `${Math.round(dps * (w.weaponFireInterval ?? 1))} per missile` : `${Math.round(dps)} DPS`;
}
