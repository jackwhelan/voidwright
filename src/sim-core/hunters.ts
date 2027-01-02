/** The named hunters of the Hive. Their rules are in server/internal/sim/named_hunters.go and hunter_fights.go. */
import data from '../../server/internal/catalog/data/hunters.json';
import type { DroneVariant } from './drones';
import type { HunterView, HuntView, SimStateSnapshot } from './types';

export interface HunterTrait {
  id: string;
  name?: string;
  text: string;
}

export const HUNTERS = data as unknown as {
  person: string;
  regionLY: number;
  traces: number;
  comesAt: number;
  share: number;
  radius: number;
  wakeRange: number;
  slots: { hazard: number; cores: number; data: number; ship: string; pack: DroneVariant[] }[];
  looks: { id: string; flies: DroneVariant; what: string; trophy: string }[];
  habits: HunterTrait[];
  weaknesses: HunterTrait[];
};

export const lookOf = (id: string) => HUNTERS.looks.find((l) => l.id === id);
export const habitOf = (id: string) => HUNTERS.habits.find((h) => h.id === id);
export const weaknessOf = (id: string) => HUNTERS.weaknesses.find((w) => w.id === id);
export const slotOf = (h: { hazard: number }) => HUNTERS.slots.find((s) => s.hazard === h.hazard) ?? HUNTERS.slots[0];

const NOTHING: HuntView = { seen: true, hunters: [], trophies: [] };
/** Older servers have none. */
export const huntOf = (snap: SimStateSnapshot): HuntView => snap.hunt ?? NOTHING;
/** The one that is awake where the pilot is. */
export const hunterAwake = (snap: SimStateSnapshot): HunterView | undefined => huntOf(snap).hunters.find((h) => h.fights);
/** The one that waits where the pilot is, if they know. */
export const hunterWaits = (snap: SimStateSnapshot): HunterView | undefined => huntOf(snap).hunters.find((h) => !h.fights && h.systemId === snap.currentSystemId);
