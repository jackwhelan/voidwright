import { describe, expect, it } from 'vitest';
import { ENCOUNTERS } from '../src/sim-core/encounters';
import { VoidwrightSim } from '../src/sim-core/simulation';
import type { DistressCall, PlayerState, StarSystemDef } from '../src/sim-core/types';

type Internals = {
  player: PlayerState;
  activeSystem: { star: StarSystemDef };
  stars: Map<string, StarSystemDef>;
  calls: DistressCall[];
  startCall(star: StarSystemDef, number: number): void;
  leaveConvoy(): void;
  countBounty(variant: string): void;
};

function run(sim: VoidwrightSim, seconds: number): void {
  for (let i = 0; i < seconds * 20; i++) sim.step(0.05);
}

describe('encounters in solo', () => {
  it('starts a wave again if the pilot leaves before beating it', () => {
    const sim = new VoidwrightSim();
    const s = sim as unknown as Internals;
    const p = s.player;
    p.dockedStationId = null;
    p.hull = 1e6;
    s.startCall(s.activeSystem.star, 7);
    const call = s.calls[0];
    p.x = call.x + 5000;
    run(sim, ENCOUNTERS.distress.waveGapSec + 1);
    expect(call.wave).toBe(1);
    s.leaveConvoy();
    expect(call.wave).toBe(0);
  });

  it('remembers bounty kills in a save and pays a bounty once', () => {
    const sim = new VoidwrightSim();
    const s = sim as unknown as Internals;
    s.activeSystem.star = s.stars.get('cluster-vela-1')!;
    const jobs = sim.getSnapshot().board!.jobs;
    const i = jobs.findIndex((j) => j.zone === 'FRONTIER');
    const variant = jobs[i].variants?.[0] ?? 'scout';
    s.countBounty(variant);
    const restored = VoidwrightSim.fromSaveData(sim.exportSaveData())!;
    expect(restored.getSnapshot().board!.jobs[i].kills).toBe(1);

    for (let n = 0; n < jobs[i].count * 3; n++) s.countBounty(variant);
    const before = s.player.credits;
    s.countBounty(variant);
    expect(s.player.credits).toBe(before);
    expect(sim.getSnapshot().board!.jobs[i].kills).toBe(jobs[i].count);
  });
});
