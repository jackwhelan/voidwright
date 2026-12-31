import { describe, expect, it } from 'vitest';
import { renderFittingHtml, renderHangarHtml, resolvePlace } from '../src/client-view/fitting-ui';
import { hydrateWireSnapshot, MenuTransport } from '../src/client-view/transport';
import { computeShipStats } from '../src/sim-core/queries';
import type { PartPlace, Ship, SimStateSnapshot } from '../src/sim-core/types';

const vesper = (id: number, over: Partial<Ship> = {}): Ship => ({ id, chassis: 'vesper', core: {}, mounts: ['', ''], bays: ['', ''], ...over });

function withShips(ships: Ship[], over: Partial<SimStateSnapshot['player']> = {}): SimStateSnapshot {
  const snap = structuredClone(new MenuTransport(42077).getSnapshot());
  Object.assign(snap.player, { ships, shipId: ships[0].id, parts: {}, credits: 1e6, ...over });
  snap.stats = computeShipStats(ships[0]);
  return snap;
}

const buttonsFor = (html: string, id: string) => [...html.matchAll(/data-part-act="(\w+)" data-part-id="(\w+)"/g)].filter((m) => m[2] === id).map((m) => m[1]);

describe('fitting screen', () => {
  const drive: PartPlace = { slot: 'drive', index: 0 };

  it('offers to buy a second part as well as to move the one on another ship', () => {
    const snap = withShips([vesper(1), vesper(2, { core: { drive: 'drive_t2' } })]);
    expect(buttonsFor(renderFittingHtml(snap, drive, true), 'drive_t2')).toEqual(['fit', 'buy']);
  });

  it('goes back to the first slot if the ship flown lacks the picked one', () => {
    expect(resolvePlace(vesper(1), { slot: 'mount', index: 2 })).toEqual(drive);
    expect(resolvePlace(vesper(1), { slot: 'mount', index: 1 })).toEqual({ slot: 'mount', index: 1 });
  });

  it('previews an upgrade without the laser it uses up', () => {
    const snap = withShips([vesper(1, { mounts: ['mining_t3', ''] })], { ownedModules: ['mining_t3'] });
    const after = computeShipStats(vesper(1, { mounts: ['', 'mining_t4'] })).miningYieldPerSec.toFixed(2);
    expect(renderFittingHtml(snap, { slot: 'mount', index: 1 }, true)).toContain(`would mine ${after} a second`);
  });

  it('works with a server from before ships had slots, also on the first snapshot', () => {
    const { ships: _ships, shipId: _shipId, parts: _parts, ...player } = structuredClone(new MenuTransport(42077).getSnapshot().player);
    const snap = hydrateWireSnapshot({ ...new MenuTransport(42077).getSnapshot(), player });
    expect(renderFittingHtml(snap, drive, true) + renderHangarHtml(snap)).toContain('You Fly This');
  });
});
