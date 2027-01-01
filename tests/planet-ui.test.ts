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
