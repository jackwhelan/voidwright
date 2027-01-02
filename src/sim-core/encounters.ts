import encounters from '../../server/internal/catalog/data/encounters.json';
import { DRONES, type DroneVariant } from './drones';
import type { Bounty, ResourceId, SecurityZone } from './types';

export const ENCOUNTERS = encounters as unknown as {
  ambush: {
    /** Seconds of work until drones come. */
    fillSec: Partial<Record<SecurityZone, number>>;
    warnSec: number;
    distance: number;
    alertSec: number;
    /** Drones with nobody to hunt leave after this long. */
    leaveSec: number;
    groups: (typeof DRONES)['groups'];
  };
  /** The Hive hunts ships that count as this many pilots or more. */
  notice: { pilots: number };
  distress: {
    waitSec: number;
    rangeLY: number;
    nearLY: number;
    answerSec: number;
    convoyHull: number;
    convoyDamageShare: number;
    attackRange: number;
    waveGapSec: number;
    waveDistance: number;
    minDamage: number;
    names: string[];
    levels: { hazard: number; credits: number; goods: Partial<Record<ResourceId, number>>; waves: DroneVariant[][][] }[];
  };
  nest: {
    returnHours: number;
    gatherSec: number;
    /** The same with nobody else to wait for. */
    aloneSec: number;
    /** It goes back to sleep after this long without pilots. */
    emptySec: number;
    /** Then it cannot be woken for this long. */
    restSec: number;
    wakeRange: number;
    waveGapSec: number;
    waveDistance: number;
    /** It is built for this many, and grows with more. */
    pilots: number;
    minDamage: number;
    boss: DroneVariant;
    maxLaunched: number;
    names: string[];
    slots: { zone: SecurityZone; minLY: number; maxLY: number; level: number }[];
    levels: {
      bossHull: number;
      bossShield: number;
      cores: number;
      credits: number;
      goods: Partial<Record<ResourceId, number>>;
      waves: DroneVariant[][];
    }[];
    stages: { at: number; everySec: number; launch: DroneVariant[] }[];
  };
  stronghold: {
    wakeRange: number;
    /** Ships that count as this many pilots need no company where `aloneShare` is set. */
    aloneBelow: number;
    peaceHours: number;
    clues: number;
    /** World units to one of `pylonAt` and `hangarAt`. */
    size: number;
    levels: { label: string; look: 'comb' | 'husk' | 'crown'; pilots: number; /** Shield of each pylon, which only capital ships can break. */ seal?: number; /** Of its drones come to one pilot alone on a shared server, more than to two. */ aloneShare?: number; pylonAt: [number, number][]; hangarAt: [number, number][] }[];
  };
  raid: {
    points: { turret: number; shield: number; defence: number; escort: number; wards: Record<string, number> };
    light: { ore: number; slower: number };
    heavy: { ore: number; slower: number };
    wane: { warnDays: number };
  };
  board: { hours: number; killShare: number; slots: Bounty[][] };
};
