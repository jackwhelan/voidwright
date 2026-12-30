import { describe, expect, it } from 'vitest';
import { listStars, planRoute } from '../src/client-view/starmap';
import { hydrateWireSnapshot } from '../src/client-view/transport';
import { computeRelayLinks, isRelayLinked, isSystemInRelayNetwork } from '../src/sim-core/empire';
import { generateGalaxy, starById, starList, starsNear } from '../src/sim-core/galaxy';
import { RULES } from '../src/sim-core/rules';
import { VoidwrightSim } from '../src/sim-core/simulation';
import type { ModularStructure, SimStateSnapshot, StarSystemDef } from '../src/sim-core/types';
import { catchUpBelts, generateArchipelago, hydrateStarSystem, oresIn, replenishBelt } from '../src/sim-core/universe';

const galaxy = generateGalaxy(42077);
const stars = starList(galaxy);

describe('the galaxy', () => {
  it('surrounds the systems that were always there with a disc of about 21,000', () => {
    for (const old of generateArchipelago(42077).stars.values()) expect(galaxy.stars.get(old.id)).toEqual(old);
    expect(stars.length).toBeGreaterThan(20_000);
    expect(stars.length).toBeLessThan(22_000);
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

  it('lets the best ship reach the rim without relays, and most of the rest', () => {
    const seen = new Set(['core-0']);
    const queue = [galaxy.stars.get('core-0')!];
    for (const s of queue) {
      for (const o of starsNear(stars, s.x, s.y, 52.8)) {
        if (!seen.has(o.id)) queue.push((seen.add(o.id), o));
      }
    }
    expect(queue.length / stars.length).toBeGreaterThan(0.6);
    expect(Math.max(...queue.map((s) => s.distanceLY))).toBeGreaterThan(1950);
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

describe('slow veins', () => {
  const star = stars.find((s) => s.security === 'DEEP_VOID' && oresIn(s).includes('aetherite'))!;
  const emptied = () => ({
    charted: true, firstChartedAt: 0, destroyedDroneIds: [], salvagedDerelictIds: [], wrecks: [],
    asteroidAmounts: Object.fromEntries(hydrateStarSystem(star).asteroids.map((a) => [a.id, 0])),
    asteroidsAt: 1e12,
  });
  const amount = (list: { resourceId: string; amount: number }[], id: string) =>
    list.filter((a) => a.resourceId === id).reduce((n, a) => n + a.amount, 0);
  const full = amount(hydrateStarSystem(star).asteroids, 'aetherite');

  it('grow back in a day while someone is there', () => {
    const sys = hydrateStarSystem(star, emptied());
    expect(sys.asteroids).toHaveLength(0);
    for (let cycle = 1; cycle <= 1440; cycle++) replenishBelt(sys, null, cycle);
    expect(amount(sys.asteroids, 'deuterium')).toBe(amount(hydrateStarSystem(star).asteroids, 'deuterium'));
    expect(amount(sys.asteroids, 'aetherite') / full).toBeCloseTo(0.5, 1);
    for (let cycle = 1441; cycle <= 2900; cycle++) replenishBelt(sys, null, cycle);
    expect(amount(sys.asteroids, 'aetherite')).toBe(full);
  });

  it('and just as fast while nobody is', () => {
    const delta = emptied();
    catchUpBelts(star, delta, 1e12 + 12 * 3600_000);
    expect(amount(hydrateStarSystem(star, delta).asteroids, 'aetherite') / full).toBeCloseTo(0.5, 1);
    catchUpBelts(star, delta, 1e12 + 25 * 3600_000);
    expect(amount(hydrateStarSystem(star, delta).asteroids, 'aetherite')).toBe(full);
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

  it('join a system to Cradle Prime through others', () => {
    const middle = starsNear(stars, far.x / 2, far.y / 2, 30)[0];
    const alone = computeRelayLinks([relay(far, 150)], galaxy.stars);
    const chain = computeRelayLinks([relay(far, 150), relay(middle, 150)], galaxy.stars);
    expect(isSystemInRelayNetwork(far.id, alone)).toBe(false);
    expect(isSystemInRelayNetwork(far.id, chain)).toBe(true);
  });
});

describe('the map', () => {
  const base = new VoidwrightSim(42077).getSnapshot();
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
});
