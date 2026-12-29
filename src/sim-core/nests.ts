import { crew, type DroneVariant } from './drones';
import { ENCOUNTERS, openSpot, visitors } from './encounters';
import { hashCoords, SeededRng } from './prng';
import type { ActiveSystemState, DroneEntity, HiveNest, StarSystemDef } from './types';

// Hive nests mirror server/internal/sim/nests.go. Keep them in step.

const NEST_SITE_SALT = 20707;
const NEST_SALT = 20809;

const D = ENCOUNTERS.nest;

/** Where a nest is, or will return to. What outlasts a save. */
export interface NestPlace {
  /** How often it has returned. It decides everything random about it. */
  number: number;
  systemId: string;
  /** Ms, or 0 if it is there. */
  returnAt: number;
}

/** Picks a system for a nest, away from every other nest and its own last place. */
export function nestSite(worldSeed: number, slot: number, number: number, stars: Iterable<StarSystemDef>, taken: readonly string[]): string {
  const def = D.slots[slot];
  const sites = [...stars]
    .filter((s) => {
      const ly = Math.hypot(s.x, s.y);
      return s.security === def.zone && ly >= def.minLY && ly <= def.maxLY && !taken.includes(s.id);
    })
    .map((s) => s.id)
    .sort();
  return sites[new SeededRng(hashCoords(worldSeed, slot, number, NEST_SITE_SALT)).int(0, sites.length - 1)];
}

export function newNest(sys: ActiveSystemState, slot: number, number: number): HiveNest {
  const level = D.slots[slot].level;
  const rng = new SeededRng(hashCoords(sys.star.seed, number, 0, NEST_SALT));
  const name = D.names[rng.int(0, D.names.length - 1)];
  return {
    id: `nest-${slot}-${number}`,
    name,
    systemId: sys.star.id,
    level,
    ...openSpot(sys, rng.range(0, Math.PI * 2)),
    ...asleep(0),
    waves: D.levels[level - 1].waves.length,
    stages: D.stages.length,
    helpers: 0,
    damageNeed: D.minDamage,
  };
}

/** As good as new, and refusing pilots for a while. */
export const asleep = (rest: number) => ({
  state: 'asleep' as const,
  secLeft: rest,
  wave: 0,
  nextWaveIn: 0,
  stage: 0,
  hull: 0,
  maxHull: 0,
  damageDone: 0,
});

const nestRng = (star: StarSystemDef, number: number, n: number) => new SeededRng(hashCoords(star.seed, number, n, NEST_SALT));

function nestCrew(rng: SeededRng, nest: HiveNest, group: readonly DroneVariant[], visit: number, x: number, y: number): DroneEntity[] {
  return visitors(crew(rng, group, `visit-${visit}-`, 0, x, y, nest.x, nest.y), nest.id);
}

/** The drones of the wave a nest has reached. */
export function nestWave(star: StarSystemDef, nest: HiveNest, number: number, visit: number): DroneEntity[] {
  const rng = nestRng(star, number, nest.wave);
  const from = rng.range(0, Math.PI * 2);
  const group = D.levels[nest.level - 1].waves[nest.wave - 1];
  return nestCrew(rng, nest, group, visit, nest.x + Math.cos(from) * D.waveDistance, nest.y + Math.sin(from) * D.waveDistance);
}

export function nestBoss(star: StarSystemDef, nest: HiveNest, number: number, visit: number): DroneEntity {
  const level = D.levels[nest.level - 1];
  const [boss] = nestCrew(nestRng(star, number, nest.waves + 1), nest, [D.boss], visit, nest.x, nest.y);
  return {
    ...boss,
    name: boss.name.replace(/ \d+$/, ''),
    hull: level.bossHull,
    maxHull: level.bossHull,
    shield: level.bossShield,
    maxShield: level.bossShield,
  };
}

/** The drones a carrier launches in its present stage. */
export function nestLaunch(star: StarSystemDef, nest: HiveNest, number: number, simTime: number, visit: number, boss: DroneEntity): DroneEntity[] {
  const { launch } = D.stages[nest.stage - 1];
  return nestCrew(nestRng(star, number, Math.trunc(simTime)), nest, launch, visit, boss.x, boss.y).map((d) => ({
    ...d,
    launched: true,
    alertLeft: boss.alertLeft,
  }));
}
