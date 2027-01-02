import { expect, it } from 'vitest';
import { Shuttle } from '../src/client-view/shuttle';
import type { HaulJob, SimStateSnapshot } from '../src/sim-core/types';

const job: HaulJob = { id: 'job:1', from: 'A', fromSystemId: 'a', to: 'B', toSystemId: 'b', resourceId: 'ferrite', quantity: 10, rewardCredits: 9, loaded: 0, delivered: 0 } as HaulJob;
const at = (over: { taken?: HaulJob[]; ready?: boolean; cargo?: number; stationId?: string; system?: string }) =>
  ({
    currentSystemId: over.system ?? 'a',
    player: { x: 400, y: 0, angle: 0, hullId: 'vesper', cargo: { ferrite: over.cargo ?? 0 }, dockedStationId: null, jumpTransit: null },
    hauls: { taken: over.taken ?? [job], stop: { planetId: 'pl', stationId: over.stationId, ready: over.ready ?? true } },
    activeSystem: { planets: [{ id: 'pl', orbitAngle: 0, orbitRadius: 300, radius: 20 }] },
    stats: { cargoCapacity: 100 }, cargoUsed: 0,
  }) as unknown as SimStateSnapshot;

it('comes up, hands over the goods and flies back', () => {
  const s = new Shuttle();
  expect(s.view(at({ ready: false }), 0, false)).toBeNull();
  const start = s.view(at({}), 1000, false)!;
  expect(start.near).toBe(0);
  expect(Math.hypot(start.x - 300, start.y)).toBeLessThan(40);
  const loaded = at({ taken: [{ ...job, loaded: 10 }], cargo: 10 });
  expect(s.view(loaded, 2000, false)).toMatchObject({ moving: true, crates: [] }); // loaded at once, so it still has to come
  s.view(loaded, 3900, false);
  const beside = s.view(loaded, 3901, false)!;
  expect(beside).toMatchObject({ near: 1, moving: false });
  expect(Math.hypot(beside.x - 400, beside.y)).toBeLessThan(40);
  expect(s.view(loaded, 4600, false)!.crates.length).toBeGreaterThan(0);
  s.view(loaded, 5500, false);
  expect(s.view(loaded, 5501, false)!.moving).toBe(true);
  expect(s.view(loaded, 9000, false)).toBeNull();
  expect(s.view(loaded, 9001, false)).toBeNull();
});

it('takes what is delivered, waits for the pilot, and turns back when they leave', () => {
  const there = { ...job, fromSystemId: 'x', toSystemId: 'a', loaded: 10 };
  const s = new Shuttle();
  s.view(at({ taken: [there], cargo: 10 }), 0, true);
  expect(s.view(at({ taken: [there], cargo: 10 }), 60_000, true)).toMatchObject({ moving: false, crates: [] });
  const done = at({ taken: [] });
  done.hauls!.stop = undefined;
  expect(s.view(done, 60_001, false)).not.toBeNull();
  expect(s.view(done, 60_500, false)!.crates.length).toBeGreaterThan(0);
  expect(s.view(at({ system: 'b', ready: false }), 60_600, false)).toBeNull();

  const left = new Shuttle();
  left.view(at({}), 0, false);
  left.view(at({}), 1400, false);
  left.view(at({ ready: false }), 1500, false);
  expect(left.view(at({ ready: false }), 1600, false)).toMatchObject({ moving: true, crates: [] });
  expect(left.view(at({ ready: false }), 5000, false)).toBeNull();
});

it('stays away from a Spaceport', () => {
  expect(new Shuttle().view(at({ stationId: 'port:pl:3' }), 0, false)).toBeNull();
});
