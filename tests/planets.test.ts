import { describe, expect, it } from 'vitest';
import { COLONY_EVENTS, createProfile, findPath, hexDistance, hexesWithin, hexNeighbors, planetSeed, SITES } from '../src/sim-core/planets';
import { generateArchipelago, hydrateStarSystem } from '../src/sim-core/universe';

describe('planets', () => {
  it('come in ten kinds, and vaults with relics stay rare', () => {
    const all = [...generateArchipelago(42077).stars.values()].flatMap((star) =>
      hydrateStarSystem(star).planets.map((planet) => ({ star, profile: createProfile(planetSeed(star.seed, planet.id), planet, star.security) })),
    );
    expect(new Set(all.map((p) => p.profile.world)).size).toBe(10);
    const vaults = all.filter((p) => p.profile.traits.includes('ruins') && p.star.security !== 'CORE').length;
    expect(vaults).toBeGreaterThan(20);
    expect(vaults).toBeLessThan(140);
  });

  it('hexes wrap east to west and neighbours agree on distance', () => {
    for (const hex of [0, 15, 16, 31, 85, 159]) {
      for (const n of hexNeighbors(hex, 16, 10)) {
        expect(hexDistance(hex, n, 16)).toBe(1);
        expect(hexNeighbors(n, 16, 10)).toContain(hex);
      }
    }
  });

  it('a colony that is left alone only ever makes choices that cost nothing', () => {
    for (const e of Object.values(COLONY_EVENTS)) {
      const safe = e.choices[e.safe];
      expect(safe.credits ?? 0, e.id).toBe(0);
      expect(safe.ore ?? 0, e.id).toBe(0);
    }
    for (const s of Object.values(SITES)) expect(s.choices.length, s.id).toBeGreaterThan(0);
  });

  it('looks only nearby without missing a hex, and finds the cheapest way', () => {
    const [w, h] = [78, 48];
    for (const hex of [0, 77, 78, 1900, w * h - 1]) {
      const all = Array.from({ length: w * h }, (_, i) => i).filter((i) => hexDistance(hex, i, w) <= 3);
      expect(hexesWithin(hex, 3, w, h)).toEqual(all);
    }
    const cost = (i: number) => (i % 7 === 0 ? Infinity : 1 + (i % 4));
    // The slow and simple way: keep improving until nothing changes.
    const best = new Map([[1, 0]]);
    for (let changed = true; changed; ) {
      changed = false;
      for (const [at, sum] of [...best]) for (const n of hexNeighbors(at, 20, 13)) {
        if (sum + cost(n) < (best.get(n) ?? Infinity)) {
          best.set(n, sum + cost(n));
          changed = true;
        }
      }
    }
    for (const to of [13, 100, 200, 258, 7]) {
      const way = findPath(20, 13, 1, to, cost);
      expect(way?.cost ?? null).toBe(best.get(to) ?? null);
      if (way) expect(way.path.reduce((sum, i) => sum + cost(i), 0)).toBe(way.cost);
    }
  });
});
