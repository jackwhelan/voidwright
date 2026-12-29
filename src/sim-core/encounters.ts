import encounters from '../../server/internal/catalog/data/encounters.json';
import { crew, DRONES, type DroneVariant, pickGroup } from './drones';
import { hashCoords, SeededRng } from './prng';
import { RULES } from './rules';
import type { ActiveSystemState, Bounty, DistressCall, DroneEntity, ResourceId, SecurityZone, StarSystemDef } from './types';
import { systemScale } from './universe';

// Encounters mirror server/internal/sim/encounters.go. Keep them in step.

const AMBUSH_SALT = 20411;
const DISTRESS_SALT = 20507;
const BOARD_SALT = 20611;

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
  board: { hours: number; killShare: number; slots: Bounty[][] };
};

const hazardOf = (star: StarSystemDef) => Math.min(Math.max(star.hazardLevel, 1), 3);

/** Marks drones that leave instead of returning. Those with a callId stay until that call or nest fight ends. */
export function visitors(drones: DroneEntity[], callId?: string): DroneEntity[] {
  return drones.map((d) => ({ ...d, visitor: true, leaveIn: ENCOUNTERS.ambush.leaveSec, callId }));
}

/** The drones that ambush a pilot at x, y. They already know where the pilot is. */
export function ambushers(star: StarSystemDef, simTime: number, visit: number, x: number, y: number): DroneEntity[] {
  const a = ENCOUNTERS.ambush;
  const rng = new SeededRng(hashCoords(star.seed, Math.trunc(simTime), 0, AMBUSH_SALT));
  const group = pickGroup(rng, a.groups, hazardOf(star));
  const from = rng.range(0, Math.PI * 2);
  const drones = crew(rng, group, `visit-${visit}-`, 0, x + Math.cos(from) * a.distance, y + Math.sin(from) * a.distance, x, y);
  return visitors(drones).map((d) => ({ ...d, alertLeft: a.alertSec }));
}

/** The bounties of one day, one from each slot. */
export function boardJobs(worldSeed: number, day: number): Bounty[] {
  return ENCOUNTERS.board.slots.map((slot, i) => slot[new SeededRng(hashCoords(worldSeed, day, i, BOARD_SALT)).int(0, slot.length - 1)]);
}

export const boardMs = ENCOUNTERS.board.hours * 3_600_000;

/** The clearest of eight places around the star, away from what drones guard. */
export function openSpot(sys: ActiveSystemState, turn: number): { x: number; y: number } {
  const r = RULES.map.arrivalRadius * 1.4 * systemScale(sys.star);
  let best = -1;
  let at = { x: 0, y: 0 };
  for (let i = 0; i < 8; i++) {
    const a = turn + (i * Math.PI) / 4;
    const x = Math.cos(a) * r;
    const y = Math.sin(a) * r;
    const clear = Math.min(...sys.derelicts.map((o) => Math.hypot(o.x - x, o.y - y)), Infinity);
    if (clear > best + 1e-6) {
      best = clear;
      at = { x, y };
    }
  }
  return at;
}

/** Sets out a convoy, clear of the places drones guard. */
export function newCall(sys: ActiveSystemState, number: number): DistressCall {
  const d = ENCOUNTERS.distress;
  const star = sys.star;
  const level = d.levels[hazardOf(star) - 1];
  const rng = new SeededRng(hashCoords(star.seed, number, 0, DISTRESS_SALT));
  const name = d.names[rng.int(0, d.names.length - 1)];
  const at = openSpot(sys, rng.range(0, Math.PI * 2));
  return {
    id: `call-${star.id}-${number}`,
    number,
    name,
    systemId: star.id,
    hazard: level.hazard,
    ...at,
    secLeft: d.answerSec,
    hull: d.convoyHull,
    maxHull: d.convoyHull,
    wave: 0,
    waves: level.waves.length,
    nextWaveIn: 0,
    credits: level.credits,
    damageDone: 0,
    damageNeed: d.minDamage,
  };
}

/** The drones of the wave a call has reached. */
export function convoyWave(star: StarSystemDef, call: DistressCall, visit: number): DroneEntity[] {
  const d = ENCOUNTERS.distress;
  const rng = new SeededRng(hashCoords(star.seed, call.number ?? 0, call.wave, DISTRESS_SALT));
  const choices = d.levels[call.hazard - 1].waves[call.wave - 1];
  const group = choices[rng.int(0, choices.length - 1)];
  const from = rng.range(0, Math.PI * 2);
  const dist = call.wave > 1 ? d.waveDistance : 0;
  return visitors(crew(rng, group, `visit-${visit}-`, 0, call.x + Math.cos(from) * dist, call.y + Math.sin(from) * dist, call.x, call.y), call.id);
}

export const convoyDps = (drone: DroneEntity) => Math.max(drone.dps, 10) * ENCOUNTERS.distress.convoyDamageShare;
