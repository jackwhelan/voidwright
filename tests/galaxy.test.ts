import { describe, expect, it } from 'vitest';
import { shownRelayLinks, listStars, planRoute, relayRoad, routeInputs, tankRunsShort, toggleStop } from '../src/client-view/starmap';
import { hydrateWireSnapshot } from '../src/client-view/transport';
import { isRelayLinked } from '../src/sim-core/empire';
import { generateGalaxy, starById, starList, starsNear } from '../src/sim-core/galaxy';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { assessJumpFromSnapshot } from '../src/sim-core/queries';
import { RULES } from '../src/sim-core/rules';
import type { ModularStructure, SimStateSnapshot, StarSystemDef } from '../src/sim-core/types';
import { generateArchipelago, hydrateStarSystem, oresIn, planetCount, planetReach } from '../src/sim-core/universe';

const galaxy = generateGalaxy(42077);
const stars = starList(galaxy);

describe('the galaxy', () => {
  it('is a disc of about 19,000 systems', () => {
    for (const near of generateArchipelago(42077).stars.values()) expect(galaxy.stars.get(near.id)).toEqual(near);
    expect(stars.length).toBeGreaterThan(18_000);
    expect(stars.length).toBeLessThan(20_000);
    expect(Math.max(...stars.map((s) => s.distanceLY))).toBeLessThan(RULES.galaxy.radiusLY + 10);
    // Every direction reaches the rim.
    const rim = stars.filter((s) => s.distanceLY > 1900);
    expect(new Set(rim.map((s) => Math.floor(((Math.atan2(s.y, s.x) + Math.PI) / (2 * Math.PI)) * 7.999))).size).toBe(8);
  });

  it('names no two systems of the outer galaxy alike', () => {
    const outer = stars.filter((s) => s.region).map((s) => s.name);
    expect(new Set(outer).size).toBe(outer.length);
  });

  it('gets more dangerous further out', () => {
    for (const s of stars.filter((x) => x.region)) {
      const ring = s.distanceLY < 340 ? 3 : s.distanceLY > 360 && s.distanceLY < 990 ? 4 : s.distanceLY > 1010 ? 5 : null;
      if (!ring) continue;
      expect(s.hazardLevel).toBe(Math.min(5, ring + (s.trait === 'stormy' ? 1 : s.trait === 'calm' ? -1 : 0)));
    }
  });

  /** Every system that jumps of up to `ly` lead to from one, without coming nearer to Cradle Prime than `min`. */
  const reach = (from: StarSystemDef, ly: number, min = 0) => {
    const seen = new Set([from.id]);
    const queue = [from];
    for (const s of queue) {
      for (const o of starsNear(stars, s.x, s.y, ly)) {
        if (o.distanceLY >= min && !seen.has(o.id)) queue.push((seen.add(o.id), o));
      }
    }
    return queue;
  };
  const home = galaxy.stars.get('core-0')!;

  it('opens up with each better drive', () => {
    const counts = [10.5, 23, 30.4, 40].map((ly) => reach(home, ly).length); // starter, tier II, with a Meridian, tier III
    expect(counts[0]).toBe(6);
    expect(counts[1]).toBeGreaterThan(20);
    expect(counts[2]).toBeGreaterThan(60);
    expect(counts[3]).toBeGreaterThan(150);
    expect(counts[3]).toBeLessThan(400);
    // Some Aetherite within reach before a tier III drive.
    expect(reach(home, 30.4).filter((s) => s.security === 'DEEP_VOID' && oresIn(s).includes('aetherite')).length).toBeGreaterThan(1);
  });

  it('has four arms that join only in the middle, or for ships that jump far', () => {
    const far = reach(home, 52.8); // a Meridian with a tier III drive
    expect(far.length / stars.length).toBeGreaterThan(0.85);
    expect(Math.max(...far.map((s) => s.distanceLY))).toBeGreaterThan(1950);
    const start = far.find((s) => s.distanceLY > 700 && s.distanceLY < 720)!;
    expect(reach(start, 46, 300).length / stars.length).toBeLessThan(0.3);
    expect(reach(start, 52.8, 300).length / stars.length).toBeGreaterThan(0.85);
  });

  it('has 1 to 10 planets in a system, and rarely 8 or more', () => {
    const counts = Array<number>(11).fill(0);
    for (const s of stars) counts[planetCount(s)]++;
    expect(counts[0]).toBe(0);
    expect(counts.slice(1).every((n) => n > 50)).toBe(true);
    expect(counts.slice(2, 6).reduce((a, b) => a + b) / stars.length).toBeGreaterThan(0.7);
    expect(counts.slice(8).reduce((a, b) => a + b) / stars.length).toBeLessThan(0.05);
    for (const s of stars.filter((_, i) => i % 40 === 0)) {
      const { planets } = hydrateStarSystem(s);
      expect(planets.length).toBe(planetCount(s));
      expect(planets.at(-1)!.orbitRadius).toBeLessThan(RULES.map.maxReach * 1.5);
      // Planets pass each other without touching, rings included.
      planets.slice(1).forEach((p, i) => {
        const open = p.orbitRadius - planets[i].orbitRadius - planetReach(p) - planetReach(planets[i]);
        expect(open).toBeGreaterThan(RULES.map.planetGap - 0.01);
      });
    }
    expect(Math.max(...stars.filter((s) => s.distanceLY < 45).map(planetCount))).toBeLessThan(7);
  });

  it('spreads ore unevenly, but leaves Deuterium everywhere', () => {
    const share = (list: StarSystemDef[], id: string) => list.filter((s) => (oresIn(s) as string[]).includes(id)).length / list.length;
    const today = stars.filter((s) => s.security === 'DEEP_VOID' && !s.region);
    expect(share(stars, 'deuterium')).toBe(1);
    expect(share(today, 'aetherite')).toBeGreaterThan(0.1);
    expect(share(today, 'aetherite')).toBeLessThan(0.2);
    expect(share(stars, 'aetherite')).toBeGreaterThan(share(today, 'aetherite'));
    expect(hydrateStarSystem(galaxy.stars.get('cluster-vela-0')!).asteroids.some((a) => a.resourceId === 'deuterium')).toBe(true);
  });
});

describe('relays', () => {
  const home = galaxy.stars.get('core-0')!;
  const at = (ly: number) => stars.find((s) => Math.abs(s.distanceLY - ly) < 5)!;
  const [near, far] = [at(120), at(220)];
  const relay = (star: StarSystemDef, relayRangeLY?: number) => ({ systemId: star.id, hasJumpRelay: true, relayRangeLY }) as ModularStructure;

  it('link up to 150 LY, and older ones at any distance', () => {
    expect(isRelayLinked(home, near, [relay(near, 150)])).toBe(true);
    expect(isRelayLinked(home, far, [relay(far, 150)])).toBe(false);
    expect(isRelayLinked(home, far, [relay(far)])).toBe(true);
  });
});

describe('the map', () => {
  const base = newGameSnapshot(42077);
  const withCharts = (ids: string[], over: Partial<SimStateSnapshot> = {}) =>
    ({ ...base, chartedSystemIds: new Set(['core-0', ...ids]), stats: { ...base.stats, jumpRangeLY: 30, maxFuel: 100, fuelPerLY: 2 }, ...over }) as SimStateSnapshot;

  it('makes the map itself when the server sends none', () => {
    const { knownStars: _s, clusters: _c, ...wire } = base;
    const snap = hydrateWireSnapshot({ ...wire, chartedSystemIds: ['core-0'] });
    expect(snap.knownStars).toBe(stars);
    expect(snap.clusters.length).toBe(galaxy.clusters.length);
  });

  it('plans a route through charted systems, and says where to refuel', () => {
    const vela = stars.filter((s) => s.clusterId === 'cluster-vela').map((s) => s.id);
    const goal = stars.filter((s) => s.region === undefined && s.security === 'DEEP_VOID').sort((a, b) => a.distanceLY - b.distanceLY)[5];
    const near = starsNear(stars, 0, 0, goal.distanceLY + 1).map((s) => s.id);
    const legs = planRoute(withCharts([...near, goal.id]), goal.id)!;
    expect(legs.at(-1)!.to.id).toBe(goal.id);
    expect(legs.length).toBeGreaterThan(1);
    expect(legs.every((l) => l.distanceLY <= 30 && l.fuel <= 100)).toBe(true);
    const dry = withCharts([...near, goal.id], { player: { ...base.player, fuel: 0 } });
    expect(planRoute(dry, goal.id)![0].refuel).toBe(true);
    expect(planRoute(withCharts([goal.id]), goal.id)).toBeNull();
    expect(planRoute(withCharts(vela), goal.id)).toBeNull();
  });

  it('plans again whenever a route or its cost could differ, and only then', () => {
    const link = (to: string) => [{ fromSystemId: 'core-0', toSystemId: to, distanceLY: 9 }];
    const snap = withCharts(['core-1'], { relayLinks: link('core-1') });
    const same = (over: Partial<SimStateSnapshot>) => routeInputs({ ...snap, ...over }).every((v, i) => v === routeInputs(snap)[i]);
    expect(same({ simTime: 5, player: { ...snap.player, x: 50 } })).toBe(true);
    expect(same({ relayLinks: link('core-2') })).toBe(false);
    expect(same({ stats: { ...snap.stats, maxFuel: 80 } })).toBe(false);
    expect(same({ player: { ...snap.player, fuel: snap.player.fuel - 0.1 } })).toBe(false);
  });

  it('covers a chain of relays in one go, as far as fuel and credits last, along the path chosen', () => {
    const closest = (x: number, y: number) =>
      starsNear(stars, x, y, 90).sort((a, b) => Math.hypot(a.x - x, a.y - y) - Math.hypot(b.x - x, b.y - y))[0];
    const row = [100, 200, 300].map((x) => closest(x, 0));
    const aside = closest(150, 80);
    const ids = [...row, aside].map((s) => s.id);
    const shared = ids.map((systemId) => ({ systemId, hasJumpRelay: true, accessMode: 'PUBLIC', tollCredits: 10, ownerCallsign: 'Ace' }));
    const joined = ['core-0', ...ids].map((id) => galaxy.stars.get(id)!);
    const links = joined.flatMap((a, i) => joined.slice(i + 1).flatMap((b) => {
      const distanceLY = Math.hypot(a.x - b.x, a.y - b.y);
      return distanceLY <= 150 ? [{ fromSystemId: a.id, toSystemId: b.id, distanceLY }] : [];
    }));
    const snap = (over: object = {}, player: object = {}) =>
      withCharts(ids, {
        relayLinks: links, multiplayer: { sharedStructures: shared } as never, player: { ...base.player, fuel: 9999, credits: 1000, ...player },
        stats: { ...base.stats, jumpRangeLY: 1, maxFuel: 9999, fuelPerLY: 2 }, ...over,
      });
    const end = row[2].id;
    const road = (s: SimStateSnapshot, via: string[] = []) => relayRoad(s, planRoute(s, end, via)!);
    const whole = road(snap())!;
    expect(whole.legs.at(-1)!.to.id).toBe(end);
    expect(whole.toll).toBe(10 + 20 * (whole.legs.length - 1));
    expect(whole.owners).toEqual(['Ace']);
    const fuel = whole.legs.map((l) => l.fuel);
    expect(road(snap({}, { fuel: fuel[0] + fuel[1] }))?.legs).toHaveLength(2);
    expect(road(snap({}, { fuel: fuel[0] }))).toBeNull();
    expect(road(snap({}, { credits: 9 }))).toBeNull();
    const short = { fuel: fuel[0] + 1 };
    const rest = whole.fuel - fuel[0] - 1;
    const legs = planRoute(snap(), end)!;
    expect(tankRunsShort(legs, whole.fuel)).toBe(false);
    expect(tankRunsShort(legs, short.fuel)).toBe(true);
    const withIce = (deuterium: number) => relayRoad(snap({}, { ...short, cargo: { deuterium } }), legs, 'deuterium');
    expect(withIce(Math.ceil(rest / 18))).toMatchObject({ fuel: whole.fuel, deuterium: Math.ceil(rest / 18), fuelCredits: 0 });
    expect(withIce(0)!.legs).toHaveLength(1);
    expect(relayRoad(snap({}, { ...short, credits: 99999 }), legs, 'credits')).toMatchObject({ fuel: whole.fuel, fuelCredits: rest * 6, tankLeft: 0 });
    const small = snap({ stats: { ...base.stats, jumpRangeLY: 1, maxFuel: 5, fuelPerLY: 2 } });
    expect(planRoute(small, end)).toBeNull();
    expect(planRoute(small, end, [], true)).not.toBeNull();
    const via = toggleStop([], aside.id, 'core-0', end, stars);
    expect(road(snap(), via)!.legs.map((l) => l.to.id)).toContain(aside.id);
    expect(toggleStop([row[0].id], row[1].id, 'core-0', end, stars)).toEqual([row[0].id, row[1].id]);
    expect(toggleStop([row[1].id], row[0].id, 'core-0', end, stars)).toEqual([row[0].id, row[1].id]);
    expect(toggleStop(via, aside.id, 'core-0', end, stars)).toEqual([]);
  });

  it('lists bookmarks first, then the nearest, and finds uncharted systems by name', () => {
    const vela = stars.filter((s) => s.clusterId === 'cluster-vela');
    const snap = withCharts(vela.map((s) => s.id));
    const { rows } = listStars(snap, '', new Set([vela[2].id]));
    expect(rows[0].id).toBe(vela[2].id);
    expect(rows[1].id).toBe('core-0');
    const lost = stars.at(-1)!;
    expect(listStars(snap, lost.name, new Set()).rows).toEqual([lost]);
    expect(starById(stars, lost.id)).toBe(lost);
  });

  it('finds charted systems by how many planets they have', () => {
    const s = newGameSnapshot(42077);
    const { rows } = listStars({ ...s, chartedSystemIds: new Set(stars.slice(0, 3000).map((o) => o.id)) }, '10 planets', new Set());
    expect(rows.length).toBeGreaterThan(3);
    expect(rows.every((o) => planetCount(o) === 10)).toBe(true);
  });

  it('shows a revealed map, and lets instant jumps go anywhere on it', () => {
    const { knownStars: _stars, clusters: _clusters, ...wire } = newGameSnapshot(42077) as unknown as Record<string, unknown>;
    const far = stars.find((s) => s.distanceLY > 1900)!.id;
    const at = (over: object) => hydrateWireSnapshot({ ...wire, chartedSystemIds: ['core-0'], ...over });
    expect(at({ allCharted: true }).chartedSystemIds.size).toBe(stars.length);
    expect(assessJumpFromSnapshot(at({ allCharted: true }), far).canJump).toBe(false);
    expect(assessJumpFromSnapshot(at({ instantJump: true }), far).canJump).toBe(false);
    expect(assessJumpFromSnapshot(at({ allCharted: true, instantJump: true }), far)).toMatchObject({ canJump: true, fuelCost: 0, durationSec: 0 });
  });
});

describe('relay lines on the map', () => {
  const link = (a: string, b: string, distanceLY: number) => ({ fromSystemId: a, toSystemId: b, distanceLY });
  const relayLinks = [link('a', 'b', 5), link('b', 'c', 6), link('a', 'c', 9), link('c', 'x', 2)];
  it('join all charted relays with as few lines as possible', () => {
    const shown = shownRelayLinks({ relayLinks, chartedSystemIds: new Set(['a', 'b', 'c']) }, null);
    expect(shown.map((l) => l.distanceLY)).toEqual([5, 6]);
  });
  it('show every link of the chosen system', () => {
    const shown = shownRelayLinks({ relayLinks, chartedSystemIds: new Set(['a', 'b', 'c']) }, 'c');
    expect(shown.map((l) => l.distanceLY)).toEqual([5, 6, 9]);
  });
});
