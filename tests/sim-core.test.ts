import { describe, expect, it } from 'vitest';
import { computeGridUpgradeDeltaCost, computeStructureSalvageRefund, validateModularGrid } from '../src/sim-core/modular';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { createJumpRelayPresetGrid, createStarterStationGrid } from '../src/sim-core/phase1-catalog';
import {
  assessJumpFromSnapshot,
  computeJumpDurationSec,
  estimateMiningFromSnapshot,
  formatEta,
  getInsuranceWarning,
  getRelayToll,
} from '../src/sim-core/queries';
import type { GridTileType, SharedModularStructure, SimStateSnapshot } from '../src/sim-core/types';
import { generateArchipelago, hydrateStarSystem } from '../src/sim-core/universe';

describe('what the client works out itself', () => {
  it('generates deterministic Star-Cluster Archipelagos per seed', () => {
    const a = generateArchipelago(42077, 1);
    const b = generateArchipelago(42077, 1);
    const c = generateArchipelago(99991, 1);

    expect(a.stars.size).toBe(b.stars.size);
    for (const [id, starA] of a.stars.entries()) {
      const starB = b.stars.get(id)!;
      expect(starA.x).toBe(starB.x);
      expect(starA.y).toBe(starB.y);
      expect(starA.name).toBe(starB.name);
      expect(starA.hazardLevel).toBe(starB.hazardLevel);
    }

    const velaA = a.clusters.find((cl) => cl.id === 'cluster-vela')!;
    const velaC = c.clusters.find((cl) => cl.id === 'cluster-vela')!;
    expect(velaA.centerX).not.toBe(velaC.centerX);

    const star = a.stars.get('cluster-vela-0')!;
    const h1 = hydrateStarSystem(star);
    const h2 = hydrateStarSystem(star);
    expect(h1.asteroids).toEqual(h2.asteroids);
    expect(h1.drones.length).toBe(h2.drones.length);
  });

  it('warns before jumping beyond insurance coverage', () => {
    const snap = newGameSnapshot(42077);
    const frontier = snap.knownStars.find((s) => s.security === 'FRONTIER')!;
    const at = (distanceLY: number) => ({ ...frontier, distanceLY });
    const flying = (hullId: 'vesper' | 'aegis', insuranceTier: typeof snap.player.insuranceTier, from = snap.activeSystem.star) => ({
      player: { ...snap.player, ships: [{ ...snap.player.ships[0], chassis: hullId }], insuranceTier },
      activeSystem: { ...snap.activeSystem, star: from },
    });

    expect(getInsuranceWarning(flying('aegis', 'near_gulf'), at(28))).toBeNull();
    const past = getInsuranceWarning(flying('aegis', 'near_gulf'), at(28.3));
    expect(past?.message).toContain('covers 28 LY');
    expect(past?.message).toContain('28.3 LY');
    expect(past?.leavingCoverage).toBe(true);
    expect(getInsuranceWarning(flying('aegis', 'near_gulf', at(30)), at(35))?.leavingCoverage).toBe(false);
    expect(getInsuranceWarning(flying('aegis', 'none'), at(20))?.message).toContain('No insurance');
    expect(getInsuranceWarning(flying('aegis', 'far_reaches'), at(500))).toBeNull();
    expect(getInsuranceWarning(flying('aegis', 'none'), { ...frontier, security: 'CORE' })).toBeNull();
    // Nothing to lose in the free starter ship.
    expect(getInsuranceWarning(flying('vesper', 'none'), at(20))).toBeNull();
  });

  it('estimates how long until the hold is full, and less as it fills', () => {
    const snap = newGameSnapshot(42077);
    const ast = snap.activeSystem.asteroids[0];
    const empty = estimateMiningFromSnapshot(snap, ast.id)!.secondsToFull;
    expect(empty).toBeGreaterThan(85);
    expect(empty).toBeLessThan(100);
    const half = { ...snap, cargoUsed: 30, player: { ...snap.player, cargo: { [ast.resourceId]: 30 } } };
    expect(estimateMiningFromSnapshot(half, ast.id)!.secondsToFull).toBeLessThan(empty - 5);
  });

  it('scales jump transit time from seconds on short hops to a couple minutes on max jumps', () => {
    const shortSec = computeJumpDurationSec(6.4, false);
    expect(shortSec).toBeGreaterThanOrEqual(4);
    expect(shortSec).toBeLessThanOrEqual(10);

    const gulfSec = computeJumpDurationSec(20, true);
    expect(gulfSec).toBeGreaterThanOrEqual(25);
    expect(gulfSec).toBeLessThanOrEqual(50);

    const maxSec = computeJumpDurationSec(52.8, true);
    expect(maxSec).toBeGreaterThanOrEqual(120);
    expect(maxSec).toBeLessThanOrEqual(200);

    expect(formatEta(5)).toBe('5s');
    expect(formatEta(168)).toBe('2m 48s');
  });

  it('hydrates planet resources deterministically without relic or duplicate resources', () => {
    const uni = generateArchipelago(42077, 1);
    for (const star of uni.stars.values()) {
      const sys = hydrateStarSystem(star);
      expect(sys.planets.length).toBeGreaterThanOrEqual(1);
      for (const p of sys.planets) {
        expect(p.primaryResource).not.toBe('relic');
        expect(p.secondaryResource).not.toBe('relic');
        expect(p.primaryResource).not.toBe(p.secondaryResource);
        expect(p.richness).toBeGreaterThanOrEqual(0.85);
        expect(p.richness).toBeLessThanOrEqual(1.45);
      }
    }
  });

  it('validates 5x5 modular grids strictly, rejects key aliasing/floating tiles/and power deficits', () => {
    const starter = createStarterStationGrid();
    expect(validateModularGrid(starter, []).valid).toBe(true);

    // Floating tile rejected
    const floating: Record<string, GridTileType> = { '2,2': 'core', '0,0': 'reactor' };
    expect(validateModularGrid(floating, []).valid).toBe(false);

    // Diagonal tile is NOT orthogonally connected
    const diagonal: Record<string, GridTileType> = { '2,2': 'core', '3,3': 'reactor' };
    expect(validateModularGrid(diagonal, []).valid).toBe(false);

    // Power deficit rejected
    const underpowered: Record<string, GridTileType> = { '2,2': 'core', '2,1': 'turret', '2,3': 'shield' };
    const uVal = validateModularGrid(underpowered, []);
    expect(uVal.valid).toBe(false);
    expect(uVal.netPower).toBeLessThan(0);

    // Research gate on Jump Relay
    const relayPreset = createJumpRelayPresetGrid();
    expect(validateModularGrid(relayPreset, []).valid).toBe(false);
    expect(validateModularGrid(relayPreset, ['jump_relay_tech']).valid).toBe(true);

    // Non-canonical key aliasing rejected
    const aliased: Record<string, GridTileType> = { '2,2': 'core', ' 2,1 ': 'reactor' };
    expect(validateModularGrid(aliased, []).valid).toBe(false);
    const extraSeg: Record<string, GridTileType> = { '2,2': 'core', '2,1,0': 'reactor' };
    expect(validateModularGrid(extraSeg, []).valid).toBe(false);

    // Delta cost charges added tiles only & never throws on unknown tiles
    const delta = computeGridUpgradeDeltaCost(starter, { ...starter, '2,3': 'vault' });
    expect(delta.credits).toBe(650);
    expect(delta.ore.ferrite).toBe(16);
    expect(() =>
      computeGridUpgradeDeltaCost(starter, { ...starter, '2,3': 'unknown_mod' as GridTileType }),
    ).not.toThrow();
  });

  it('quotes relay tolls at both ends, skipping own relays and preferring the cheapest', () => {
    const base = newGameSnapshot(42077);
    const from = base.activeSystem.star; // Cradle Prime: the free anchor
    const [a, b] = base.knownStars.filter((s) => s.id !== from.id);
    const relay = (id: string, systemId: string, ownerCallsign: string, tollCredits: number) =>
      ({ id, systemId, ownerCallsign, tollCredits, ownerId: ownerCallsign, accessMode: 'PUBLIC', hasJumpRelay: true }) as SharedModularStructure;
    const snapWith = (sharedStructures: SharedModularStructure[], over: Partial<SimStateSnapshot> = {}) =>
      ({ ...base, ...over, multiplayer: { sharedStructures } }) as SimStateSnapshot;
    const shared = [relay('1', a.id, 'Ann', 100), relay('2', a.id, 'Bo', 60), relay('3', b.id, 'Cy', 40)];

    expect(getRelayToll(snapWith(shared), a.id, b.id)).toEqual({ credits: 100, owners: ['Bo', 'Cy'] });
    expect(getRelayToll(snapWith([...shared, relay('4', from.id, 'Di', 500)]), from.id, b.id).credits).toBe(40);
    const own = [{ systemId: a.id, hasJumpRelay: true }] as SimStateSnapshot['structures'];
    expect(getRelayToll(snapWith(shared, { structures: own }), a.id, b.id)).toEqual({ credits: 40, owners: ['Cy'] });

    const linked = {
      chartedSystemIds: new Set([from.id, a.id]),
      relayLinks: [{ fromSystemId: from.id, toSystemId: a.id, distanceLY: 1 }],
    };
    const poor = snapWith(shared, { ...linked, player: { ...base.player, credits: 59 } });
    expect(assessJumpFromSnapshot(poor, a.id)).toMatchObject({ canJump: false, tollCredits: 60 });
    const rich = snapWith(shared, { ...linked, player: { ...base.player, credits: 60 } });
    expect(assessJumpFromSnapshot(rich, a.id)).toMatchObject({ canJump: true, tollCredits: 60, tollOwners: ['Bo'] });
    const near = (x: number) => ({ ...rich, activeSystem: { ...rich.activeSystem, drones: [{ id: 's', variant: 'snare', x: rich.player.x + x, y: rich.player.y }] } }) as unknown as typeof rich;
    expect(assessJumpFromSnapshot(near(580), a.id)).toMatchObject({ canJump: false, reason: expect.stringContaining('Snare') });
    expect(assessJumpFromSnapshot(near(620), a.id).canJump).toBe(true);
  });

  it('computes 50% salvage refunds', () => {
    const grid: Record<string, GridTileType> = {
      '2,2': 'core',
      '2,1': 'reactor',
      '3,2': 'shipyard',
      '2,3': 'vault',
    };
    const val = validateModularGrid(grid, ['fleet_ai']);
    expect(val.valid).toBe(true);
    const refund = computeStructureSalvageRefund(grid);
    expect(refund.credits).toBe(Math.round(val.totalCreditCost * 0.5));
    for (const [rid, amt] of Object.entries(val.totalOreCost)) {
      const expected = Math.floor((amt ?? 0) * 0.5);
      expect(refund.ore[rid as keyof typeof refund.ore] ?? 0).toBe(expected);
    }
  });
});
