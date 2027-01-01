import { describe, expect, it } from 'vitest';
import { newFittingState, pickFor, pressBuild, pressFitting, renderFittingHtml, renderHangarHtml, settleTrial, spotOf, suggestedPart, YARD_SCALE } from '../src/client-view/fitting-ui';
import { hydrateWireSnapshot, MenuTransport } from '../src/client-view/transport';
import { HULL_LIST, HULLS } from '../src/sim-core/catalog';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { computeShipStats } from '../src/sim-core/queries';
import { missingParts } from '../src/sim-core/ships';
import type { HullId, PartPlace, Ship, SimStateSnapshot } from '../src/sim-core/types';

const bare = (id: number, chassis: HullId): Ship => ({
  id,
  chassis,
  core: {},
  mounts: Array(HULLS[chassis].mounts).fill(''),
  bays: Array(HULLS[chassis].bays).fill(''),
});

function flying(chassis: HullId, credits = 10_000): SimStateSnapshot {
  const snap = newGameSnapshot(1);
  snap.player.ships = [bare(1, chassis)];
  snap.player.shipId = 1;
  snap.player.parts = {};
  snap.player.credits = credits;
  return snap;
}

const mount = (index: number): PartPlace => ({ slot: 'mount', index });

describe('the list of ships', () => {
  it('shows a ship in the hangar of a big one that waits elsewhere where it is', () => {
    const snap = flying('auger');
    const other = snap.knownStars.find((s) => s.id !== snap.activeSystem.star.id)!;
    const haven = { ...bare(3, 'haven'), crew: 999, carries: [2], place: { systemId: other.id, x: 0, y: 0, angle: 0 } } as Ship;
    snap.player.ships = [bare(1, 'auger'), bare(2, 'vesper'), haven];
    const row = (): string => renderHangarHtml(snap, [snap.player.ships[1]], 'ship:2');
    expect(row()).toContain(`Aboard your Haven in ${other.name}`);
    expect(row()).not.toContain('data-board');
    haven.place = undefined;
    expect(row()).toContain('data-board');
  });
});

describe('the picture of the ship', () => {
  it('has room for a finger on every slot of every ship, on a phone 360 pixels wide', () => {
    for (const hull of HULL_LIST) {
      const places: PartPlace[] = [
        ...(['drive', 'shield', 'scanner'] as const).map((slot) => ({ slot, index: 0 })),
        ...Array.from({ length: hull.mounts }, (_, index) => mount(index)),
        ...Array.from({ length: hull.bays }, (_, index) => ({ slot: 'bay' as const, index })),
      ];
      const spots = places.map((at) => spotOf({ chassis: hull.id }, at).map((v) => v * YARD_SCALE));
      spots.forEach(([x, y], i) => {
        expect(Math.abs(y) + 23, hull.id).toBeLessThanOrEqual(160);
        for (const [x2, y2] of spots.slice(i + 1)) expect(Math.max(Math.abs(x - x2), Math.abs(y - y2)), `${hull.id} ${i}`).toBeGreaterThanOrEqual(46);
      });
    }
  });
});

describe('a part that the guide asks for', () => {
  it('opens its slot, and is the one suggested there', () => {
    const snap = flying('vesper');
    const state = newFittingState();
    expect(suggestedPart(snap.player, snap.player.ships[0], mount(0), true)).toBe('autocannon_t2');
    pickFor(snap.player, state, 'mining_t2');
    expect(state.picked).toEqual(mount(0));
    const first = renderFittingHtml(snap, state, true).split('data-part-card="')[1];
    expect(first).toMatch(/^mining_t2/);
    expect(first).toContain('Suggested for this slot');
    // A weapon stays where it is.
    snap.player.ships[0].mounts[0] = 'autocannon_t2';
    pickFor(snap.player, state, 'mining_t2');
    expect(state.picked).toEqual(mount(1));
    for (const [id, slot] of [['drive_t2', 'drive'], ['tank_t2', 'bay']]) {
      pickFor(snap.player, state, id);
      expect(state.picked).toEqual({ slot, index: 0 });
    }
  });
});

describe('trying parts', () => {
  it('changes nothing until everything is fitted at once', () => {
    const snap = flying('kestrel');
    snap.player.parts = { mining_t2: 1 };
    const state = newFittingState();
    for (const index of [0, 1]) {
      state.picked = mount(index);
      expect(pressFitting(snap, state, 'try', 'mining_t2')).toBeNull();
    }
    expect(snap.player.ships[0].mounts).toEqual(['', '', '']);
    expect(missingParts(snap.player, state.trial!)).toEqual({ mining_t2: 1 });
    const html = renderFittingHtml(snap, state, true);
    expect(html).toContain('Buy and fit all · 2,000 cr');
    expect(pressFitting(snap, state, 'fit-all')).toEqual({ type: 'FIT_LAYOUT', shipId: 1, core: {}, mounts: ['mining_t2', 'mining_t2', ''], bays: ['', '', '', '', ''], buy: true });
    expect(state.trial).not.toBeNull(); // the server may refuse
    snap.player.ships[0] = { ...state.trial! };
    settleTrial(snap.player, state);
    expect(state.trial).toBeNull();
  });

  it('says why a layout cannot be fitted', () => {
    const fit = (part: string, slot: PartPlace, credits: number, market: boolean) => {
      const snap = flying('vesper', credits);
      const state = { ...newFittingState(), picked: slot };
      pressFitting(snap, state, 'try', part);
      return /data-trial="fit" (disabled)?>([^<]*)</.exec(renderFittingHtml(snap, state, market))!.slice(1);
    };
    expect(fit('mining_t2', mount(0), 100, true)).toEqual(['disabled', 'Not enough credits']);
    expect(fit('mining_t2', mount(0), 5000, false)).toEqual(['disabled', 'Buying needs a market']);
    expect(fit('drive_t3', { slot: 'drive', index: 0 }, 1e6, true)).toEqual(['disabled', 'Some parts are not sold']);
  });

  it('saves what is shown, and fits, tries or deletes it later', () => {
    const snap = flying('kestrel');
    const state = { ...newFittingState(), picked: mount(0) };
    pressFitting(snap, state, 'try', 'mining_t2');
    const saved = pressBuild(snap, state, 'save', 'Rocks');
    expect(saved).toEqual({ type: 'SAVE_BUILD', name: 'Rocks', chassis: 'kestrel', core: {}, mounts: ['mining_t2', '', ''], bays: ['', '', '', '', ''] });
    const { type: _type, ...build } = saved as Extract<typeof saved, { type: 'SAVE_BUILD' }>;
    snap.player.builds = [{ ...build, chassis: 'vesper', name: 'Other ship' }, { ...build, name: '<Rocks>' }];
    state.trial = null;
    const html = () => renderFittingHtml(snap, state, true);
    expect(html()).toContain('&lt;Rocks&gt;');
    expect(html()).not.toContain('Other ship');
    expect(html()).toContain('1 part missing');
    expect(html()).not.toContain('data-build="fit"');
    snap.player.ships.push({ ...bare(2, 'vesper'), mounts: ['mining_t2', ''] });
    expect(html()).toContain('Needs parts from your other ships');
    snap.player.parts = { mining_t2: 1 };
    expect(html()).toContain('data-build="fit" data-build-at="1"');
    expect(pressBuild(snap, state, 'fit', 1)).toEqual({ type: 'FIT_LAYOUT', shipId: 1, core: {}, mounts: ['mining_t2', '', ''], bays: ['', '', '', '', ''] });
    expect(pressBuild(snap, state, 'try', 1)).toBeNull();
    expect(html()).toContain('data-testid="trial"');
    expect(html()).not.toContain('data-build-save'); // it is saved already
    expect(pressBuild(snap, state, 'delete', 1)).toEqual({ type: 'DELETE_BUILD', chassis: 'kestrel', name: '<Rocks>' });
  });

  it('forgets a layout once another ship is flown', () => {
    const snap = flying('kestrel');
    const state = { ...newFittingState(), picked: mount(0) };
    pressFitting(snap, state, 'try', 'mining_t2');
    snap.player.ships.push(bare(2, 'vesper'));
    snap.player.shipId = 2;
    expect(renderFittingHtml(snap, state, true)).not.toContain('data-testid="trial"');
  });

  it('says which other ship loses a part', () => {
    const snap = flying('kestrel');
    snap.player.ships.push({ ...bare(2, 'vesper'), mounts: ['mining_t3', ''] });
    const state = { ...newFittingState(), picked: mount(0) };
    pressFitting(snap, state, 'try', 'mining_t3');
    const html = renderFittingHtml(snap, state, true);
    expect(html).toContain('Resonance Siphon III from your Vesper Mk.I');
    expect(html).toContain('>Fit all<');
  });
});

it('offers a spare once, and an upgrade where its part is', () => {
  const snap = flying('kestrel');
  snap.player.parts = { mining_t3: 1 };
  const state = { ...newFittingState(), picked: mount(0) };
  pressFitting(snap, state, 'try', 'mining_t3');
  state.picked = mount(1);
  expect(renderFittingHtml(snap, state, true)).not.toContain('1 spare');
  snap.player.ships[0].core.drive = 'drive_t3';
  snap.player.ownedModules = ['drive_t3'];
  state.trial = null;
  state.picked = { slot: 'drive', index: 0 };
  pressFitting(snap, state, 'try', 'drive_t4');
  expect(renderFittingHtml(snap, state, true)).toContain('Needs 10 Hive cores, you have 0');
  expect(pressFitting(snap, state, 'upgrade', 'drive_t4')).toEqual({ type: 'BUY_MODULE', moduleId: 'drive_t4', slot: 'drive', index: 0 });
});

describe('the suggested part', () => {
  it('suits the ship, and is a spare if there is one', () => {
    const on = (chassis: HullId, parts = {}, market = true) => {
      const snap = flying(chassis);
      snap.player.parts = parts;
      return suggestedPart(snap.player, snap.player.ships[0], mount(0), market);
    };
    expect(on('kestrel')).toBe('mining_t2');
    expect(on('aegis')).toBe('autocannon_t2');
    expect(on('aegis', { lance_t1: 1 })).toBe('lance_t1');
    expect(on('aegis', {}, false)).toBeNull();
  });

  it('fills spare mounts with what the ship is good at', () => {
    const next = (chassis: HullId, ...mounts: string[]) => {
      const snap = flying(chassis);
      snap.player.ships[0].mounts = HULLS[chassis].mounts > mounts.length ? [...mounts, ...Array(HULLS[chassis].mounts - mounts.length).fill('')] : mounts;
      return suggestedPart(snap.player, snap.player.ships[0], mount(mounts.length), true);
    };
    expect(next('aegis', 'lance_t2')).toBe('mining_t2');
    expect(next('aegis', 'lance_t2', 'mining_t2')).toBe('lance_t2');
    expect(next('kestrel', 'mining_t2')).toBe('autocannon_t2');
    expect(next('kestrel', 'mining_t2', 'autocannon_t2')).toBe('mining_t2');
  });
});

describe('the fitting screen', () => {
  const buttonsFor = (html: string, id: string) => [...html.matchAll(/data-part-act="([\w-]+)" data-part-id="(\w+)"/g)].filter((m) => m[2] === id).map((m) => m[1]);

  it('offers to buy a second part as well as to move the one on another ship', () => {
    const snap = flying('vesper');
    snap.player.ships.push({ ...bare(2, 'vesper'), core: { drive: 'drive_t2' } });
    const state = { ...newFittingState(), picked: { slot: 'drive', index: 0 } as PartPlace };
    expect(buttonsFor(renderFittingHtml(snap, state, true), 'drive_t2')).toEqual(['fit', 'buy', 'try']);
  });

  it('forgets the picked slot if the ship flown lacks it', () => {
    const picked = (at: PartPlace) => {
      const state = { ...newFittingState(), picked: at };
      settleTrial(flying('vesper').player, state);
      return state.picked;
    };
    expect(picked(mount(2))).toBeNull();
    expect(picked(mount(1))).toEqual(mount(1));
  });

  it('previews an upgrade without the laser it uses up', () => {
    const snap = flying('vesper');
    snap.player.ships[0].mounts = ['mining_t3', ''];
    snap.player.ownedModules = ['mining_t3'];
    const after = computeShipStats({ ...bare(1, 'vesper'), mounts: ['', 'mining_t4'] }).miningYieldPerSec.toFixed(2);
    expect(renderFittingHtml(snap, { ...newFittingState(), picked: mount(1) }, true)).toContain(`>${after}/s<`);
  });

  it('works with a server from before ships had slots, also on the first snapshot', () => {
    const { ships: _ships, shipId: _shipId, parts: _parts, ...player } = structuredClone(new MenuTransport(42077).getSnapshot().player);
    const snap = hydrateWireSnapshot({ ...new MenuTransport(42077).getSnapshot(), player });
    expect(renderFittingHtml(snap, newFittingState(), true) + renderHangarHtml(snap)).toContain('You fly this one');
  });
});
