import { ENCOUNTERS } from '../sim-core/encounters';
import { formatEta } from '../sim-core/queries';
import type { DroneEntity, Stronghold } from '../sim-core/types';

export const HIVE_COLOR = '#e06fa8';

export const strongholdLevel = (s: Stronghold) => ENCOUNTERS.stronghold.levels[s.level - 1] ?? ENCOUNTERS.stronghold.levels[0];

/** What a Hive stronghold is doing, in a line. */
export function strongholdText(s: Stronghold, here: boolean, solo = false): string {
  const name = `Hive stronghold ${s.name}`;
  if (s.state === 'quiet') {
    return `${name} · ${s.secLeft > 0 ? `rebuilding. It can be attacked in ${formatEta(s.secLeft)}.` : `bring ${solo ? '' : `${strongholdLevel(s).pilots} well-armed pilots, or `}a ${s.level > 1 ? 'battleship' : 'cruiser'}. It must fall in one go.`}`;
  }
  if (s.state === 'waking') return `${name} · the fight begins in ${formatEta(s.secLeft)}. ${here ? 'Get ready.' : 'Gather there.'}`;
  const parts = ['pylon', 'hangar'][s.phase - 1];
  const goal = parts ? `Destroy the ${s.left === 1 ? `last ${parts}` : `${s.left} ${parts}s`}` : 'Destroy the heart';
  const share = !here ? '' : s.damageDone >= s.damageNeed ? ' Your share is secured if it falls.' : ' Do your part to earn a share.';
  return `${here ? goal : `${name} is under attack`} · ${Math.ceil(s.hull * 100)}% left.${share}`;
}

/** What keeps a part from harm. */
export const coverOf = (d: DroneEntity) => (d.variant === 'hive_heart' ? 'By the hangars' : 'By the pylons');

/** The places of its pylons and then its hangars, in space and in units of the picture. */
export function partsOf(s: Stronghold): { at: [number, number]; x: number; y: number; pylon: boolean }[] {
  const { pylonAt, hangarAt } = strongholdLevel(s);
  const { size } = ENCOUNTERS.stronghold;
  return [...pylonAt.map((at) => ({ at, pylon: true })), ...hangarAt.map((at) => ({ at, pylon: false }))].map(({ at, pylon }) => ({ at, x: s.x + at[0] * size, y: s.y + at[1] * size, pylon }));
}

/** For each of its parts but the heart, whether it still stands. */
export function partsStanding(s: Stronghold, drones: readonly DroneEntity[]): boolean[] {
  return partsOf(s).map((p) => s.state !== 'fight' || drones.some((d) => (d.variant === 'hive_pylon' || d.variant === 'hive_hangar') && Math.hypot(d.x - p.x, d.y - p.y) < 20));
}
