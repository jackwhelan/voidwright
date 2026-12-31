import type { ComputedShipStats, ModuleDef } from '../sim-core/types';

/** How hard a weapon hits, for a module or for a whole ship. */
export function weaponPower(w: ModuleDef | ComputedShipStats): string {
  const dps = w.weaponDps ?? 0;
  return w.weaponType === 'missiles' && !('guns' in w && w.guns.length > 1) ? `${Math.round(dps * (w.weaponFireInterval ?? 1))} per missile` : `${Math.round(dps)} DPS`;
}
