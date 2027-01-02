import { HULLS } from '../sim-core/catalog';
import { ENCOUNTERS } from '../sim-core/encounters';
import { formatEta } from '../sim-core/queries';
import type { DroneEntity, HullId, Stronghold } from '../sim-core/types';

export const HIVE_COLOR = '#e06fa8';

export const strongholdLevel = (s: Stronghold) => ENCOUNTERS.stronghold.levels[s.level - 1] ?? ENCOUNTERS.stronghold.levels[0];

/** Only these break the shields of the far stronghold. */
export const isCapital = (hull: HullId) => HULLS[hull]?.yard?.at === 'great_slip';

/** A part of a stronghold that the player's own ship can't harm now. */
export const closedTo = (d: DroneEntity, hull: HullId) => !!d.covered || (!!d.sealed && !isCapital(hull));

/** What a Hive stronghold is doing, in a line. `hull` is what the player flies, and `sealed` how many pylons still have their shield. */
/** Whether this ship needs another pilot there, whatever it can do in solo. */
const needsFriend = (s: Stronghold, solo: boolean, hull: HullId) => !solo && !!strongholdLevel(s).mend && HULLS[hull].pilots < ENCOUNTERS.stronghold.aloneBelow;

export function strongholdText(s: Stronghold, here: boolean, solo = false, hull: HullId = 'vesper', sealed = 0): string {
  const name = `Hive stronghold ${s.name}`;
  if (s.state === 'quiet') {
    return `${name} · ${s.secLeft > 0 ? `rebuilding. It can be attacked in ${formatEta(s.secLeft)}.` : needs(s, solo, hull)}`;
  }
  if (s.state === 'waking') return `${name} · the fight begins in ${formatEta(s.secLeft)}. ${here ? 'Get ready.' : 'Gather there.'}${strongholdLevel(s).seal && !isCapital(hull) ? ' It takes a capital ship.' : ''}`;
  const parts = ['pylon', 'hangar'][s.phase - 1];
  const goal = parts ? `Destroy the ${s.left === 1 ? `last ${parts}` : `${s.left} ${parts}s`}` : 'Destroy the heart';
  const share = !here ? '' : s.damageDone >= s.damageNeed ? s.share && s.share < 1 ? ` Your part of the reward is ${Math.round(s.share * 100)}% so far.` : ' Your share is secured if it falls.' : ' Do your part to earn a share.';
  // Others have nothing else to shoot at until the first shield is gone.
  if (here && sealed > 0 && (isCapital(hull) || sealed >= s.left)) return `${isCapital(hull) ? `Break the shield${sealed === 1 ? ' of the last pylon' : `s of ${sealed} pylons`}. Only a ship like yours can` : 'Only a capital ship breaks the shields of the pylons. Keep the drones off it'} · ${Math.ceil(s.hull * 100)}% left.`;
  if (here && s.alone) return `${goal} · ${Math.ceil(s.hull * 100)}% left. ${s.phase === 3 ? 'It heals faster than one ship can hurt it. Call another pilot.' : 'You need another pilot for its heart.'}`;
  return `${here ? goal : `${name} is under attack`} · ${Math.ceil(s.hull * 100)}% left.${share}`;
}

function needs(s: Stronghold, solo: boolean, hull: HullId): string {
  const { pilots, seal } = strongholdLevel(s);
  if (seal) return isCapital(hull) ? `your capital ship can break its shields${needsFriend(s, solo, hull) ? ', but one pilot alone can\'t destroy it. Bring at least one more' : ''}. It must fall in one go.` : `only a capital ship can break its shields: a Monolith, Haven or Leviathan.${solo ? '' : ' Anyone can help.'}`;
  return `bring ${solo ? '' : `${pilots} well-armed pilots, or `}a ${s.level > 1 ? 'battleship' : 'cruiser'}. It must fall in one go.`;
}

/** What keeps a part from harm. */
export const coverOf = (d: DroneEntity) => (d.sealed ? 'By a shield that only a capital ship breaks' : d.variant === 'hive_heart' ? 'By the hangars' : 'By the pylons');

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
