import { describe, expect, it } from 'vitest';
import { boatText, fullHangar, fullHangarHtml, tripStatusHtml } from '../src/client-view/boat-ui';
import type { Expedition } from '../src/sim-core/expedition';
import type { PlayerState, SimStateSnapshot } from '../src/sim-core/types';

const ship = (id: number, chassis: string, over = {}) => ({ id, chassis, core: {}, mounts: [], bays: [], ...over });
const player = (flown: number, carries: number[], away = 0) =>
  ({
    shipId: flown, hullId: flown === 9 ? 'haven' : 'kestrel',
    ships: [ship(9, 'haven', { carries }), ...[1, 2, 3, 4].map((id) => ship(id, 'kestrel', id === away ? { away: true } : {}))],
  }) as unknown as PlayerState;

describe('a full hangar', () => {
  it('asks which ship to take out, and only when it is full', () => {
    const stow = { type: 'STOW_SHIP', shipId: 4 } as const;
    expect(fullHangar(player(9, [1, 2]), stow)).toBeNull();
    expect(fullHangar(player(9, [1, 2, 4]), stow)).toBeNull(); // it is inside already
    expect(fullHangar(player(9, [1, 2, 3]), { ...stow, out: 2 })).toBeNull();
    const html = fullHangarHtml(fullHangar(player(9, [1, 2, 3], 2), stow)!, false);
    expect(html.match(/data-pl="out:\d"/g)).toEqual(['data-pl="out:1"', 'data-pl="out:3"']); // the second one is out with a crew
  });

  it('lets a pilot who boards the big ship leave their own behind', () => {
    const board = { type: 'BOARD_SHIP', shipId: 9, bringParts: false } as const;
    expect(fullHangarHtml(fullHangar(player(4, [1, 2, 3]), board)!, true)).toContain('data-pl="out:4"');
    expect(fullHangar(player(9, [1, 2, 3]), { ...board, shipId: 1 })).toBeNull(); // launching one needs no room
  });
});

describe('a crew with a ship of its own', () => {
  const trip = (over: Partial<Expedition>) => ({ ship: 1, goal: 'sites', done: 2, power: 20, maxPower: 50, hull: 5, maxHull: 5, haul: {}, crew: [], ...over }) as unknown as Expedition;
  const status = (e: Expedition) => tripStatusHtml({ player: player(9, [1]) } as unknown as SimStateSnapshot, e, 'Ash', 'Here');

  it('offers what can be done at each stage', () => {
    const acts = (e: Expedition) => [...status(e).matchAll(/data-pl="(\w+)"/g)].map((m) => m[1]);
    expect(acts(trip({ flying: 'down', alone: true }))).toEqual(['back']);
    expect(acts(trip({ alone: true }))).toEqual(['look', 'steer', 'back']);
    expect(acts(trip({ alone: true, homeward: true }))).toEqual(['look', 'steer']);
    expect(acts(trip({}))).toEqual(['look', 'alone', 'back']);
    expect(acts(trip({ flying: 'up', alone: true }))).toEqual([]);
    expect(acts(trip({ alone: true, waitHours: 100 }))).toEqual(['after']);
    expect(boatText(trip({ flying: 'up', alone: true }))).toBe('Crew flying back');
  });
});
