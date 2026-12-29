import { afterEach, describe, expect, it, vi } from 'vitest';
import { researchRoute } from '../src/client-view/research-ui';
import { RULES } from '../src/sim-core/rules';
import { VoidwrightSim } from '../src/sim-core/simulation';
import { learn } from './explorer';

function funded(): { sim: VoidwrightSim; p: any } {
  const sim = new VoidwrightSim(42077);
  const p = (sim as any).player;
  p.credits = 100_000;
  p.cargo = { data_industrial: 300, data: 200, data_combat: 100 };
  return { sim, p };
}
const reload = (sim: VoidwrightSim, change: (save: any) => void) => {
  const save = JSON.parse(sim.exportSaveData());
  change(save);
  return VoidwrightSim.fromSaveData(JSON.stringify(save))!;
};

describe('research', () => {
  afterEach(() => vi.useRealTimers());

  it('queues a whole route, and finishes it while the game is closed', () => {
    const { sim } = funded();
    const route = researchRoute(sim.getSnapshot(), 'deep_refining');
    expect(route).toEqual(['deposit_analysis', 'fleet_ai', 'deep_refining']);
    for (const researchId of route) sim.dispatch({ type: 'QUEUE_RESEARCH', researchId });
    expect(sim.getSnapshot().researchQueue).toHaveLength(3);
    expect(sim.getSnapshot().player.credits).toBe(100_000 - 19_000);

    const soon = reload(sim, (s) => (s.savedAtMs = Date.now() - 400_000));
    expect(soon.getSnapshot().unlockedResearch).toEqual(['deposit_analysis']);
    expect(soon.getSnapshot().researchQueue[0].secLeft).toBeCloseTo(1700, 0);
    // Two days is far past the eight hours that other work continues for.
    const late = reload(sim, (s) => (s.savedAtMs = Date.now() - 48 * 3_600_000));
    expect(late.getSnapshot().unlockedResearch).toEqual(route);
    expect(late.getSnapshot().researchQueue).toEqual([]);
  });

  it('gives owners of the old fleet project its new parts, once', () => {
    const { sim } = funded();
    learn(sim, 'fleet_ai');
    const old = reload(sim, (s) => {
      s.version = 2;
      delete s.researchQueue;
      delete s.player.tuning;
    });
    expect(old.getSnapshot().unlockedResearch).toEqual(['fleet_ai', 'patrol_escorts', 'automated_freight']);
    expect(old.getSnapshot().player.tuning).toEqual({});
    expect(reload(sim, () => {}).getSnapshot().unlockedResearch).toEqual(['fleet_ai']);
  });

  it('gathers data from ore, and selling everything leaves it alone', () => {
    const { sim, p } = funded();
    p.cargo = { ferrite: 5, data: 3 };
    p.dockedStationId = 'station-cradle-exchange';
    sim.dispatch({ type: 'SELL_CARGO' });
    expect(p.cargo).toEqual({ data: 3 });

    p.dockedStationId = null;
    const rock = sim.getSnapshot().activeSystem.asteroids.find((a) => a.amount > 20)!;
    (sim as any).statsTracker.oreMined = RULES.research.orePerData - 1;
    sim.dispatch({ type: 'MINE', targetId: rock.id });
    for (let i = 0; i < 1200 && !p.cargo.data_industrial; i++) sim.step(0.05);
    expect(p.cargo.data_industrial).toBe(1);
  });

  it('ammunition trades shield damage for hull damage', () => {
    const { sim, p } = funded();
    learn(sim, 'damage_types');
    p.dockedStationId = 'station-cradle-exchange';
    sim.dispatch({ type: 'TUNE_SHIP', slot: 'ammo', tuningId: 'ammo_ion' });
    expect(p.tuning).toEqual({ ammo: 'ammo_ion' });
    const { stats } = sim.getSnapshot();
    const own = [RULES.combat.shieldMult.autocannon, RULES.combat.hullMult.autocannon];
    expect([stats.shieldDamage, stats.hullDamage]).toEqual([1.5 * own[0], 0.8 * own[1]]);
    sim.dispatch({ type: 'TUNE_SHIP', slot: 'ammo', tuningId: null });
    expect(sim.getSnapshot().stats.shieldDamage).toBe(own[0]);
  });

  it('destroyed drones come back elsewhere without their relic', () => {
    const { sim } = funded();
    const deltas = (sim as any).deltas as Map<string, any>;
    deltas.set('cluster-vela-0', { charted: true, firstChartedAt: 0, asteroidAmounts: {}, destroyedDroneIds: ['a', 'b'], salvagedDerelictIds: [], wrecks: [] });
    const rolls = [0, 1];
    (sim as any).returnDrones(60, () => rolls.shift()!);
    expect(deltas.get('cluster-vela-0')).toMatchObject({ destroyedDroneIds: ['b'], returnedDroneIds: ['a'] });
  });
});
