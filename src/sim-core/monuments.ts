/** Monuments, as the screens show them. The rules are in server/internal/sim/monuments.go. */
import data from '../../server/internal/catalog/data/monuments.json';
import type { MonumentView, ResourceId, SimStateSnapshot } from './types';

export interface MonumentDef {
  id: string;
  name: string;
  text: string;
  goods: Partial<Record<ResourceId, number>>;
  /** It can float in space. The others only stand in colonies. */
  space?: boolean;
}

export const MONUMENT_RULES = data;
export const MONUMENTS = data.monuments as MonumentDef[];
export const MONUMENTS_BY_ID = Object.fromEntries(MONUMENTS.map((m) => [m.id, m])) as Record<string, MonumentDef>;

const NONE: ReadonlyMap<string, MonumentView[]> = new Map();
let made: { from: readonly MonumentView[]; map: ReadonlyMap<string, MonumentView[]> } | null = null;

/** Everyone's monuments by system. A newer server may have kinds that this version cannot show, which are left out. */
export function monumentsBySystem(snap: Pick<SimStateSnapshot, 'monuments'>): ReadonlyMap<string, MonumentView[]> {
  const from = snap.monuments;
  if (!from?.length) return NONE;
  // The transport keeps a list that did not change.
  if (made?.from !== from) {
    const map = new Map<string, MonumentView[]>();
    for (const m of from) {
      if (!MONUMENTS_BY_ID[m.kind]) continue;
      const list = map.get(m.systemId);
      if (list) list.push(m);
      else map.set(m.systemId, [m]);
    }
    made = { from, map };
  }
  return made.map;
}

/** Solo has no other pilots. */
export const isOwnMonument = (snap: SimStateSnapshot, m: MonumentView): boolean => !snap.multiplayer || m.by === snap.multiplayer.callsign;

/** The player's own monuments in the current system. There is one at most, unless a colony that was won back brought another. */
export const ownMonuments = (snap: SimStateSnapshot): MonumentView[] =>
  (monumentsBySystem(snap).get(snap.currentSystemId) ?? []).filter((m) => isOwnMonument(snap, m));
