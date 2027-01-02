import { describe, expect, it } from 'vitest';
import { Mood, slotFor, tracksOf } from '../src/client-view/music';
import type { SimStateSnapshot } from '../src/sim-core/types';

const GAME = { menu: false, planet: false, combat: false };

function at(player: object = {}, more: object = {}): SimStateSnapshot {
  return {
    currentSystemId: 'a',
    player: { x: 0, y: 0, ambushIn: 0, noticeIn: 0, hitDelay: 0, dockedStationId: null, jumpTransit: null, jumpSpool: null, ...player },
    activeSystem: { drones: [] },
    ...more,
  } as unknown as SimStateSnapshot;
}
const drones = (...list: object[]) => ({ activeSystem: { drones: list } });

describe('music', () => {
  it('takes the situation from the name of a file, and refuses one that is not there', () => {
    expect(tracksOf({ '../music/jump.mp3': 'j', '../music/ambush-2.mp3': 'b', '../music/ambush-1.mp3': 'a' })).toEqual({ ambush: ['a', 'b'], jump: ['j'] });
    expect(() => tracksOf({ '../music/boss-1.mp3': 'x' })).toThrow('no such situation');
  });

  it('plays the nearest thing where a situation has no track', () => {
    expect(slotFor('jump', {})).toBeNull();
    expect(slotFor('station', { explore: ['e'] })).toBe('explore');
    expect(slotFor('battle', { explore: ['e'], ambush: ['a'] })).toBe('ambush');
    expect(slotFor('fight', { explore: ['e'], ambush: ['a'] })).toBe('ambush');
    expect(slotFor('ambush', { explore: ['e'], fight: ['f'] })).toBe('fight');
    expect(slotFor('explore', { battle: ['b'] })).toBeNull();
  });

  it('follows what goes on', () => {
    const now = (snap: SimStateSnapshot, where = GAME) => new Mood().now(snap, where, 0);
    expect(now(at())).toBe('explore');
    expect(now(at(), { ...GAME, menu: true })).toBe('menu');
    expect(now(at(), { ...GAME, planet: true })).toBe('planet');
    expect(now(at({ dockedStationId: 's' }))).toBe('station');
    expect(now(at({ jumpSpool: {} }))).toBe('jump');
    expect(now(at({ jumpTransit: {} }))).toBe('jump');
    expect(now(at({ ambushIn: 12 }))).toBe('ambush');
    expect(now(at({}, drones({ x: 300, y: 0, aggroRange: 400, variant: 'scout' })))).toBe('fight');
    expect(now(at({}, drones({ x: 700, y: 0, aggroRange: 400, variant: 'scout' })))).toBe('explore');
    expect(now(at({}, drones({ x: 700, y: 0, aggroRange: 400, variant: 'scout' })), { ...GAME, combat: true })).toBe('fight');
    expect(now(at({ hitDelay: 3 }))).toBe('fight');
    expect(now(at({}, drones({ x: 3000, y: 0, aggroRange: 400, variant: 'scout' })))).toBe('explore');
    expect(now(at({}, drones({ x: 700, y: 0, aggroRange: 800, variant: 'carrier' })))).toBe('battle');
    expect(now(at({}, drones({ x: 300, y: 0, aggroRange: 400, variant: 'scout', visitor: true })))).toBe('ambush');
    expect(now(at({}, { nests: [{ systemId: 'a', state: 'waves' }] }))).toBe('battle');
    expect(now(at({}, { nests: [{ systemId: 'b', state: 'boss' }, { systemId: 'a', state: 'asleep' }] }))).toBe('explore');
    expect(now(at({}, { strongholds: [{ systemId: 'a', state: 'fight' }] }))).toBe('battle');
    expect(now(at({}, { raids: { raids: [{ systemId: 'a', arrived: true }] } }))).toBe('battle');
    expect(now(at({}, { distress: [{ systemId: 'a', wave: 1 }] }))).toBe('battle');
  });

  it('lets a fight fade slowly, but ends it at once for who gets away', () => {
    const mood = new Mood();
    const nest = at({}, { nests: [{ systemId: 'a', state: 'boss' }] });
    const last = at({}, drones({ x: 100, y: 0, aggroRange: 400, variant: 'swarm' }));
    expect(mood.now(nest, GAME, 0)).toBe('battle');
    expect(mood.now(last, GAME, 1000)).toBe('battle');
    expect(mood.now(last, GAME, 8000)).toBe('fight');
    expect(mood.now(at(), GAME, 14_000)).toBe('fight');
    expect(mood.now(at({ jumpSpool: {} }), GAME, 14_500)).toBe('fight');
    expect(mood.now(at({ jumpTransit: {} }), GAME, 14_600)).toBe('jump');
    expect(mood.now(at(), GAME, 14_700)).toBe('explore');
    expect(mood.now(last, GAME, 15_000)).toBe('fight');
    expect(mood.now(at({ dockedStationId: 's' }), GAME, 15_100)).toBe('station');
  });

  it('turns a small fight into an ambush at once, and back only after a while', () => {
    const mood = new Mood();
    const local = { x: 100, y: 0, aggroRange: 400, variant: 'swarm' };
    expect(mood.now(at({}, drones(local)), GAME, 0)).toBe('fight');
    expect(mood.now(at({ ambushIn: 5 }, drones(local)), GAME, 100)).toBe('ambush');
    expect(mood.now(at({}, drones(local, { ...local, visitor: true })), GAME, 5000)).toBe('ambush');
    expect(mood.now(at({}, drones(local)), GAME, 6000)).toBe('ambush');
    expect(mood.now(at({}, drones(local)), GAME, 12_100)).toBe('fight');
  });
});
