import { describe, expect, it } from 'vitest';
import planets from '../server/internal/catalog/data/planets.json';
import { damageLevel, idNumber, lightDrift, onDisc, QUALITY, townWeb } from '../src/client-view/art/art';
import { darkness, DAY_MS, GROUND_LAYERS, GROUND_WORLDS, isUnexplored, weatherOn } from '../src/client-view/art/ground';
import { OBJECT_KINDS, type ObjectKind, PLANET_KINDS, shaderSource } from '../src/client-view/art/shaders';
import { darkPlots, TOWN_LOOKS } from '../src/client-view/art/town';
import { TOWN_KINDS } from '../src/client-view/art/town-models';
import { BUILDINGS, TOWN } from '../src/sim-core/buildings';
import { hexesWithin } from '../src/sim-core/planets';
import { Effects } from '../src/client-view/art/effects';
import { FLEET_ICONS, hasIcon, moduleIcon } from '../src/client-view/icons';
import { eyesOf, gaze, lid } from '../src/client-view/art/hive-motion';
import { EYES, isHive } from '../src/client-view/art/hive-hulls';
import { lookNumbers, lookOf, PART_SPOTS } from '../src/client-view/art/ship-hulls';
import { GraphicsSettings, modelIn } from '../src/client-view/graphics-settings';
import { EXPLORED, KNOW_TERRAIN } from '../src/sim-core/expedition';
import { HULLS, MODULE_LIST, RESOURCE_LIST } from '../src/sim-core/catalog';
import { GRID_TILE_LIST } from '../src/sim-core/phase1-catalog';
import { DRONE_TYPES, type DroneVariant } from '../src/sim-core/drones';
import { newGameSnapshot } from '../src/sim-core/new-game';

const store = new Map<string, string>();
Object.assign(globalThis, {
  window: { localStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v) } },
});

describe('places on a turning planet', () => {
  it('stay on the globe, and come round again after one turn', () => {
    for (const [around, up, turned] of [[0, 0, 0], [1, 0.8, 2], [4, -1, 5]]) {
      const at = onDisc(around, up, turned);
      expect(Math.hypot(at.x, at.y, at.z)).toBeCloseTo(1);
      const later = onDisc(around, up, turned + Math.PI * 2);
      expect(later.x).toBeCloseTo(at.x);
      expect(onDisc(around, up, turned + Math.PI).z).toBeCloseTo(-at.z);
    }
    expect(onDisc(0, 1.2, 0).y).toBeLessThan(0); // north is up
    const facing = -Math.PI / 2;
    expect(onDisc(facing, 0, 0).z).toBeCloseTo(1);
    expect(onDisc(facing + 0.5, 0, 0).x).toBeGreaterThan(0); // east is to the right, as on the ground map
  });
});

describe('pictures', () => {
  it('has one for every hull, drone and planet class', () => {
    for (const id of [...Object.keys(HULLS), ...Object.keys(DRONE_TYPES).filter((id) => !DRONE_TYPES[id as DroneVariant].fixed)]) expect(OBJECT_KINDS).toContain(id);
    expect([...PLANET_KINDS].sort()).toEqual(planets.worlds.map((w: { name: string }) => w.name).sort());
  });

  it('draws every drone, its mines and its nest as creatures of the Hive', () => {
    for (const id of [...Object.keys(DRONE_TYPES).filter((id) => !DRONE_TYPES[id as DroneVariant].fixed), 'mine', 'nest']) {
      expect(isHive(id), id).toBe(true);
      expect(shaderSource('object', OBJECT_KINDS.indexOf(id as ObjectKind)), id).toContain('vec4 map(vec3 p)');
    }
  });

  it('turns the eyes of a Hive base to the pilot, and never out of their sockets', () => {
    expect(gaze(0, 0, 3, 0)).toEqual([0.3, 0]);
    expect(gaze(0.5, 0.5, 0.5, -9)[1]).toBeCloseTo(-0.3);
    expect(gaze(0.1, 0.2, 0.1, 0.2)).toEqual([0, 0]);
    for (const base of ['nest', 'comb', 'crown', 'husk'] as const) {
      expect(eyesOf(base).length).toBeLessThanOrEqual(8); // as many as the shader has room for
      // The nest is crooked, and its eyes with it, but they stay about where they are.
      eyesOf(base).forEach(([x, y, r], i) => expect(Math.hypot(x - EYES[base][i][0], y - EYES[base][i][1])).toBeLessThan(r));
    }
    const day = Array.from({ length: 1000 }, (_, i) => lid(2, i / 50));
    expect([Math.min(...day) < 0.15, Math.max(...day)]).toEqual([true, 1]);
    expect(day.filter((open) => open === 1).length).toBeGreaterThan(900);
  });

  it('has one for every asteroid in the starting system', () => {
    for (const a of newGameSnapshot(42077).activeSystem.asteroids) expect(OBJECT_KINDS).toContain(a.resourceId);
  });

  it('builds a shader per thing and steady numbers per id', () => {
    expect(shaderSource('object', 3)).toContain('#define K 3\n');
    expect(idNumber('core-0', 1)).toBe(idNumber('core-0', 1));
    expect(idNumber('core-0', 1)).not.toBe(idNumber('core-0', 2));
    expect(QUALITY.low.maxPx).toBeLessThan(QUALITY.high.maxPx);
  });
});

describe('the look of a ship', () => {
  it('shows each part in its own slot, and what the slots of every hull are for', () => {
    expect(lookOf({ mounts: ['mining_t3', '', 'weapon_t2'], bays: ['tank_t2', '', '', 'tank_t3', ''] })).toBe('502|20020');
    const { mounts, bays } = lookNumbers('kestrel', '502|20020');
    const nth = (list: number[], i: number) => list.slice(i * 4, i * 4 + 4);
    expect([mounts.length, bays.length]).toEqual([12, 20]);
    expect([nth(mounts, 1)[3], nth(mounts, 0)[3] > 0, nth(mounts, 2)[3] > 0]).toEqual([0, true, true]);
    expect([0, 1, 2, 3, 4].map((i) => nth(bays, i)[0])).toEqual([8, 7, 7, 8, 7]);
    // A part from a newer server must not break the picture.
    expect(lookOf({ mounts: ['unknown'], bays: [] })).toBe('0|');
    for (const hull of Object.values(HULLS)) {
      const source = shaderSource('object', OBJECT_KINDS.indexOf(hull.id));
      const used = (list: string) => new Set([...source.matchAll(new RegExp(`${list}\\[(\\d+)\\](?!;)`, 'g'))].map((m) => Number(m[1])));
      expect([used('FM').size, used('FB').size], hull.id).toEqual([hull.mounts, hull.bays]);
      expect([PART_SPOTS[hull.id].mounts.length, PART_SPOTS[hull.id].bays.length], hull.id).toEqual([hull.mounts, hull.bays]);
    }
  });

  it('fits 20 different ships in view into the picture memory, turning all the way round', () => {
    for (const q of Object.values(QUALITY)) {
      const px = 39 * (3.1 / 2.6) * 0.92 * q.dpr;
      const size = [48, 72, 108].find((s) => s >= px * 0.92)!;
      expect((20 * q.headings * size * size * 4) / 1024 / 1024).toBeLessThan(q.cacheMb);
    }
  });
});

describe('planet light', () => {
  it('is turned by as much as the star moved round the planet, clockwise on screen', () => {
    const star = (deg: number): [number, number] => [Math.cos((deg * Math.PI) / 180), Math.sin((deg * Math.PI) / 180)];
    expect(lightDrift(star(20), star(20))).toBeCloseTo(0);
    expect(lightDrift(star(0), star(90))).toBeCloseTo(-Math.PI / 2);
    expect(lightDrift(star(170), star(-170))).toBeCloseTo(-Math.PI / 9);
    expect(Math.abs(lightDrift(star(0), star(180)))).toBeCloseTo(Math.PI);
  });
});

describe('ground', () => {
  it('has a look for every terrain and world', () => {
    expect([...GROUND_LAYERS].sort()).toEqual(planets.terrain.map((t: { id: string }) => t.id).sort());
    expect(GROUND_WORLDS).toEqual(PLANET_KINDS);
    expect(shaderSource('land', planets.terrain.length - 1)).toContain('#define K 10\n');
  });
  it('has one day and one night on each turn, except where the sun stands still', () => {
    expect([darkness(0, 0, 'Garden World'), darkness(0.5, 0, 'Garden World')]).toEqual([0, 1]);
    expect([darkness(0, DAY_MS / 2, 'Garden World'), darkness(0.5, DAY_MS / 2, 'Garden World')]).toEqual([1, 0]);
    expect(darkness(0.3, 123, 'Garden World')).toBeCloseTo(darkness(1.3, 123 + DAY_MS, 'Garden World'));
    expect(darkness(0.75, 0, 'Tidal Arid')).toBe(darkness(0.75, DAY_MS / 2, 'Tidal Arid'));
  });
  it('has weather only where there is air', () => {
    for (const w of planets.worlds as { name: string }[]) expect(weatherOn(w.name, 'none'), w.name).toBeNull();
    expect(weatherOn('Garden World', 'breathable')).toBe('rain');
    expect(weatherOn('Cryo-Crust', 'thin')).toBe('snow');
  });
  it('tells scanned ground from ground a rover saw', () => {
    const known = String.fromCharCode(48, 48 + KNOW_TERRAIN, 48 + (KNOW_TERRAIN | EXPLORED));
    expect([0, 1, 2].map((hex) => isUnexplored(known, hex))).toEqual([false, true, false]);
  });
});

describe('towns', () => {
  it('have a model for every building and a look for every world', () => {
    for (const b of BUILDINGS) {
      const kind = TOWN_KINDS.indexOf(b.id);
      expect(kind, b.id).toBeGreaterThanOrEqual(0);
      expect(shaderSource('town', kind)).toContain(`#define KIND ${kind}\n#define GENTLE 0\n`);
      expect(shaderSource('town', kind + TOWN_KINDS.length)).toContain(`#define KIND ${kind}\n#define GENTLE 1\n`);
      // Those of lost colonies are rubble, and only they pay for it.
      expect(shaderSource('town', kind)).toContain('#define RUIN 0\n');
      expect(shaderSource('town', kind + TOWN_KINDS.length * 2)).toContain(`#define KIND ${kind}\n#define GENTLE 0\n#define RUIN 1\n`);
      expect(shaderSource('town', kind + TOWN_KINDS.length * 3)).toContain(`#define KIND ${kind}\n#define GENTLE 1\n#define RUIN 1\n`);
    }
    expect(Object.keys(TOWN_LOOKS).sort()).toEqual([...PLANET_KINDS].sort());
  });

  it('go dark district by district, and the Hub last', () => {
    // Across the seam of the map, where one side of the town has the highest hexes of a row.
    const hub = 5 * 30;
    const plots = hexesWithin(hub, 2, 30, 16).filter((hex) => hex !== hub).map((hex) => ({ hex }));
    const dark = [0, 1, 2, 3].map((look) => darkPlots(hub, plots, look, 30));
    expect(dark.map((d) => d.size)).toEqual([0, 4, 9, 19]);
    expect(dark.map((d) => d.has(hub))).toEqual([false, false, false, true]);
    for (const hex of dark[1]) expect(dark[2].has(hex)).toBe(true);
    // The same whatever order the server lists them in.
    expect([...darkPlots(hub, [...plots].reverse(), 2, 30)].sort()).toEqual([...dark[2]].sort());
    // Even the smallest camp shows that something is wrong.
    expect(darkPlots(hub, plots.slice(0, 1), 1, 30).size).toBe(1);
    expect(darkPlots(hub, [], 1, 30).size).toBe(0);
  });

  it('are a bigger web of lights from orbit the further they have grown', () => {
    const webs = TOWN.stages.map((_, stage) => townWeb(stage));
    const reach = webs.map((w) => Math.max(...w.map((l) => Math.hypot(l.x, l.y))));
    for (let i = 1; i < webs.length; i++) {
      expect(webs[i].length).toBeGreaterThan(webs[i - 1].length * 2);
      expect(reach[i]).toBeGreaterThan(reach[i - 1] * 1.5);
    }
    for (const web of webs) web.forEach((l, i) => expect(l.to.every((k) => k < i), 'streets lead back to the Hub').toBe(true));
    expect(townWeb(9)).toBe(webs[webs.length - 1]);
  });
});

describe('icons', () => {
  it('exist for all goods, ships, modules and station tiles', () => {
    for (const t of GRID_TILE_LIST) expect([hasIcon(`st_${t.type}`), OBJECT_KINDS.includes(`st_${t.type}`)], t.type).toEqual([true, true]);
    for (const name of [...RESOURCE_LIST.map((r) => r.id), ...Object.keys(HULLS), ...Object.values(FLEET_ICONS)]) expect(hasIcon(name), name).toBe(true);
    for (const m of MODULE_LIST) expect(hasIcon(/vw-ico-(\S+-\d)"/.exec(moduleIcon(m))![1]), m.id).toBe(true);
  });
});

describe('ship damage', () => {
  it('shows more the less hull is left', () => {
    expect([100, 76, 75, 50, 25, 0].map((hull) => damageLevel(hull, 100))).toEqual([0, 0, 1, 2, 3, 3]);
  });
  it('makes ships smoke below half their hull', () => {
    const snap = structuredClone(newGameSnapshot(42077));
    snap.player.dockedStationId = null;
    const smoke = (share: number) => {
      const fx = new Effects();
      snap.player.hull = snap.stats.maxHull * share;
      let puffs = 0;
      for (let now = 10_000; now < 20_000; now += 50) {
        fx.update(snap, now, 1);
        puffs += (fx as unknown as { sparks: { kind: string }[] }).sparks.filter((s) => s.kind === 'smoke').length;
      }
      return puffs;
    };
    expect(smoke(0.6)).toBe(0);
    expect(smoke(0.4)).toBeGreaterThan(0);
  });
});

describe('effects', () => {
  it('flash when another pilot jumps in or out, but not when they dock', () => {
    const snap = structuredClone(newGameSnapshot(42077));
    const fx = new Effects();
    const lights = () => (fx as unknown as { sparks: { kind: string }[] }).sparks.filter((s) => s.kind === 'ring').length;
    const peer = { playerId: 'a', callsign: 'A', hullId: 'vesper', x: 50, y: 0, vx: 0, vy: 0, angle: 0, shield: 9, maxShield: 9, hull: 9, maxHull: 9, dockedStationId: null as string | null };
    let now = 10_000;
    const step = (...peers: object[]) => {
      snap.multiplayer = { peers } as unknown as typeof snap.multiplayer;
      fx.update(snap, (now += 1000), 1);
      return lights();
    };
    // Those already there when you arrive did not just jump in.
    expect([step(peer), step(peer)]).toEqual([0, 0]);
    expect(step({ ...peer, dockedStationId: 's' })).toBe(0);
    expect(step(peer)).toBe(0);
    expect(step()).toBe(1);
    for (let i = 0; i < 12; i++) step();
    expect(step(peer)).toBe(1);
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

  it('says how fast the game runs, and on what', () => {
    store.clear();
    const g = new GraphicsSettings(true, 8, false);
    expect(g.report('Pixel 7')).toBe('Measuring…, medium quality, Pixel 7');
    run(g, 1000, 70, 20);
    expect(g.report('Pixel 7')).toBe('50 frames a second, medium quality, Pixel 7');
    expect(modelIn('Mozilla/5.0 (Linux; Android 14; Pixel 7 Build/UQ1A.240105.004; wv) AppleWebKit/537.36')).toBe('Pixel 7');
    expect(modelIn('Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36')).toBe('Android');
    expect(modelIn('Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)')).toBe('iPhone');
  });

  it('ignores time in the background and damaged storage', () => {
    store.set('voidwright_graphics', '{oops');
    const g = new GraphicsSettings(true, 8, true);
    expect([g.quality, g.calm]).toEqual(['medium', true]);
    expect(run(g, 1000, 300, 5000)).toBe(0);
  });
});
