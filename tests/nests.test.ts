import { afterEach, describe, expect, it } from 'vitest';
import { ENCOUNTERS } from '../src/sim-core/encounters';
import { VoidwrightSim } from '../src/sim-core/simulation';
import { hydrateStarSystem } from '../src/sim-core/universe';

const run = (sim: VoidwrightSim, seconds: number) => {
  for (let i = 0; i < seconds * 20; i++) sim.step(0.05);
};

/** A solo game with a tough pilot beside the first nest. */
function atNest(): any {
  const s = new VoidwrightSim() as any;
  const { nest } = s.nests[0];
  s.activeSystem = hydrateStarSystem(s.stars.get(nest.systemId));
  s.activeSystem.drones = [];
  Object.assign(s.player, { dockedStationId: null, hull: 1e6, x: nest.x + 300, y: nest.y });
  return s;
}

describe('Hive nests in solo', () => {
  const realNow = VoidwrightSim.now;
  afterEach(() => {
    VoidwrightSim.now = realNow;
  });

  it('wakes, fights, pays and returns elsewhere', () => {
    let now = 1_800_000_000_000;
    VoidwrightSim.now = () => now;
    const s = atNest();
    const { nest } = s.nests[0];
    s.dispatch({ type: 'WAKE_NEST' });
    expect(nest.state).toBe('waking');
    run(s, ENCOUNTERS.nest.aloneSec + 2);
    expect(nest.wave).toBe(1);
    for (let i = 0; i < 3; i++) {
      s.activeSystem.drones = [];
      run(s, ENCOUNTERS.nest.waveGapSec + 1);
    }
    expect(nest.state).toBe('boss');
    nest.damageDone = nest.damageNeed;
    s.activeSystem.drones = [];
    run(s, 1);
    expect(s.warehouses['core-0'].hive_core).toBe(1);

    const saved = VoidwrightSim.fromSaveData(s.exportSaveData()) as any;
    expect(saved.nests[0].nest).toBeNull();
    expect(saved.nests[0].place.systemId).not.toBe(nest.systemId);
    now += ENCOUNTERS.nest.returnHours * 3_600_000;
    run(saved, 2);
    expect(saved.nests[0].nest.state).toBe('asleep');
  });

  it('goes back to sleep if the pilot leaves the fight', () => {
    const s = atNest();
    const { nest } = s.nests[0];
    nest.state = 'waves';
    run(s, 2);
    expect(s.activeSystem.drones.length).toBeGreaterThan(0);
    s.leaveConvoy();
    expect(nest.state).toBe('asleep');
    expect(s.activeSystem.drones).toHaveLength(0);
  });
});
