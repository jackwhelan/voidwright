import { describe, expect, it } from 'vitest';
import { breakZoom, crackView } from '../src/client-view/dig-controls';
import { spotOn } from '../src/client-view/dig-view';
import { selectInSystem } from '../src/client-view/selection';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { SimStateSnapshot } from '../src/sim-core/types';

describe('mining by hand', () => {
  it('shows a bright spot where the server has it', () => {
    // The same places as in TestWhereTheBrightSpotIs in digging_test.go.
    const vein = { points: [[0.2, 0], [0.5, 0.3], [0.8, -0.1]] as [number, number][], at: 0.25, speed: 0.1 };
    for (const [t, r, angle] of [[0, 0.35, 0.15], [5, 0.65, 0.1], [7.5, 0.8, -0.1], [12.5, 0.5, 0.3], [20, 0.35, 0.15]]) {
      const at = spotOn(vein, t);
      expect(at[0]).toBeCloseTo(r, 9);
      expect(at[1]).toBeCloseTo(angle, 9);
    }
  });

  it('offers both ways beside Mine, and none of them to a ship that is too big', () => {
    const snap = structuredClone(newGameSnapshot(42077)) as SimStateSnapshot;
    const rock = snap.activeSystem.asteroids[0];
    const ways = () => selectInSystem(snap, rock.id)!.actions.filter((a) => ['crack', 'break', 'mine'].includes(a.id)).map((a) => a.id);
    expect(ways()).toEqual(['mine', 'crack', 'break']);
    snap.player.hullId = 'monolith';
    expect(ways()).toEqual([]);
  });

  it('keeps the asteroid between the strip at the top and the ship, on any screen', () => {
    for (const [width, height] of [[360, 500], [390, 700], [1280, 740]]) {
      for (const radius of [14, 20, 30]) {
        const { zoom, down } = crackView(radius, width, height);
        const middle = height / 2 - down * zoom;
        expect(middle - radius * zoom).toBeGreaterThanOrEqual(118);
        expect(radius * zoom * 2).toBeLessThanOrEqual(width);
        expect(middle + radius * zoom).toBeLessThan(height - 92);
      }
      expect(breakZoom(width, height)).toBeGreaterThanOrEqual(1.8);
    }
  });
});
