import { describe, expect, it } from 'vitest';
import { PlanetScreen } from '../src/client-view/planet-ui';
import { newGameSnapshot } from '../src/sim-core/new-game';

describe('driving over a planet', () => {
  it('ends the drive when the power does not last, so that the other buttons come back', () => {
    const tiles = 'd'.repeat(64);
    const sent: unknown[] = [];
    const drive = (power: number) => {
      const screen = Object.assign(Object.create(PlanetScreen.prototype), {
        planetId: 'p', route: [2, 3, 4], expected: 1, walkLevel: 0,
        getSnapshot: () => ({ surface: { planetId: 'p', tiles } }), dispatch: (c: unknown) => sent.push(c),
      });
      screen.drive({ planetId: 'p', hex: 1, power, maxHull: 0 });
      return screen.route;
    };
    expect(drive(50)).toEqual([3, 4]);
    expect(drive(0)).toEqual([]);
    expect(sent).toHaveLength(2); // the game still gets to say why
  });

  it('ends a walk underground that was stopped, or that ended for want of air', () => {
    const sent: unknown[] = [];
    const walk = (hex: number, air: number, under = true) => {
      const screen = Object.assign(Object.create(PlanetScreen.prototype), {
        planetId: 'p', route: [3, 4], expected: 2, walkLevel: 0, walkAir: 10, getSnapshot: () => ({}), dispatch: (c: unknown) => sent.push(c),
      });
      screen.drive({ planetId: 'p', hex: 60, power: 50, maxHull: 5, under: under ? { hex, air, level: 0, width: 13, creatures: [] } : undefined });
      return screen.route;
    };
    expect(walk(1, 10)).toEqual([3, 4]); // the step is still on its way
    expect(walk(2, 9)).toEqual([4]);
    expect(walk(1, 4)).toEqual([]); // a creature nobody had seen was in the way
    expect(walk(60, 0, false)).toEqual([]);
    expect(sent).toHaveLength(1);
  });
});

describe('a grand project', () => {
  it('speaks of helpers only where there are other pilots', () => {
    const snap = newGameSnapshot(42077);
    const screen = Object.assign(Object.create(PlanetScreen.prototype), { planetId: null });
    const html = (over: object) => screen.projectHtml({ ...snap, ...over }, { project: { kind: 'great_dome', hex: 9 } }, { id: 'op1' });
    expect(html({ multiplayer: {} })).toContain('Other pilots can bring goods too');
    expect(html({})).toContain('Give as slowly as you like.');
    expect(html({})).not.toContain('Other pilots');
  });
});

describe('where to put a colony', () => {
  it('is on ruins of your own, as they cost half', () => {
    const width = 16;
    const view = {
      planetId: 'p', width, height: 16, tiles: 'd'.repeat(256), known: 'f'.repeat(256), settlements: [], features: { 30: { deposit: { size: 9 } } },
      ruins: [{ hex: 200, mine: true, claim: 30 }],
    };
    const screen = Object.create(PlanetScreen.prototype);
    expect(screen.bestSpot(view, false)).toBe(200);
    expect(screen.bestSpot({ ...view, ruins: [{ hex: 200, claim: 0 }] }, false)).not.toBe(200);
  });
});
