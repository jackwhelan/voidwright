import { describe, expect, it } from 'vitest';
import planets from '../server/internal/catalog/data/planets.json';
import { idNumber, QUALITY } from '../src/client-view/art/art';
import { OBJECT_KINDS, PLANET_KINDS, shaderSource } from '../src/client-view/art/shaders';
import { GraphicsSettings } from '../src/client-view/graphics-settings';
import { HULLS } from '../src/sim-core/catalog';
import { DRONE_TYPES } from '../src/sim-core/drones';
import { VoidwrightSim } from '../src/sim-core/simulation';

const store = new Map<string, string>();
Object.assign(globalThis, {
  window: { localStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v) } },
});

describe('pictures', () => {
  it('has one for every hull, drone and planet class', () => {
    for (const id of [...Object.keys(HULLS), ...Object.keys(DRONE_TYPES)]) expect(OBJECT_KINDS).toContain(id);
    expect([...PLANET_KINDS].sort()).toEqual(planets.worlds.map((w: { name: string }) => w.name).sort());
  });

  it('has one for every asteroid in the starting system', () => {
    for (const a of new VoidwrightSim(42077).getSnapshot().activeSystem.asteroids) expect(OBJECT_KINDS).toContain(a.resourceId);
  });

  it('builds a shader per thing and steady numbers per id', () => {
    expect(shaderSource('object', 3)).toContain('#define K 3\n');
    expect(idNumber('core-0', 1)).toBe(idNumber('core-0', 1));
    expect(idNumber('core-0', 1)).not.toBe(idNumber('core-0', 2));
    expect(QUALITY.low.maxPx).toBeLessThan(QUALITY.high.maxPx);
  });
});

describe('graphics settings', () => {
  const run = (g: GraphicsSettings, from: number, frames: number, ms: number) => {
    let dropped = 0;
    for (let i = 0; i < frames; i++) if (g.frame(from + i * ms, ms)) dropped++;
    return dropped;
  };

  it('steps down when frames are slow, and only on automatic', () => {
    store.clear();
    const g = new GraphicsSettings(false, 8, false);
    expect(g.quality).toBe('high');
    expect(run(g, 1000, 600, 16)).toBe(0);
    expect(run(g, 20_000, 200, 40)).toBe(1);
    expect(g.quality).toBe('medium');

    g.choose('high', true);
    expect(run(g, 60_000, 600, 40)).toBe(0);
    expect(g.quality).toBe('high');
    const again = new GraphicsSettings(true, 8, false);
    expect([again.setting, again.calm]).toEqual(['high', true]);
  });

  it('ignores time in the background and damaged storage', () => {
    store.set('voidwright_graphics', '{oops');
    const g = new GraphicsSettings(true, 8, true);
    expect([g.quality, g.calm]).toEqual(['medium', true]);
    expect(run(g, 1000, 300, 5000)).toBe(0);
  });
});
