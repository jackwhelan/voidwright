import { describe, expect, it } from 'vitest';
import { COLONY_EVENTS, createProfile, hexDistance, hexNeighbors, planetSeed, SITES } from '../src/sim-core/planets';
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
});
