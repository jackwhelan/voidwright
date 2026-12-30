import { describe, expect, it } from 'vitest';
import { getStorageUsed } from '../src/sim-core/empire';
import {
  canResizeStructureStorage,
  computeGridUpgradeDeltaCost,
  computeStructureSalvageRefund,
  validateModularGrid,
} from '../src/sim-core/modular';
import {
  createJumpRelayPresetGrid,
  createStarterStationGrid,
  getOutpostDeployCost,
  getOutpostUpgradeCost,
} from '../src/sim-core/phase1-catalog';
import {
  assessJumpFromSnapshot,
  getRelayToll,
  estimateMiningFromSnapshot,
  getInsuranceWarning,
  quoteInsuranceFromSnapshot,
} from '../src/sim-core/queries';
import { RULES } from '../src/sim-core/rules';
import { RESOURCES } from '../src/sim-core/catalog';
import { computeJumpDurationSec, formatEta, VoidwrightSim } from '../src/sim-core/simulation';
import type {
  GridTileType,
  LocalMarketState,
  OutpostState,
  ResearchId,
  SharedModularStructure,
  SimStateSnapshot,
} from '../src/sim-core/types';
import { generateArchipelago, hydrateStarSystem } from '../src/sim-core/universe';
import { Explorer, learn } from './explorer';

function advanceSim(sim: VoidwrightSim, seconds: number): void {
  const stepSize = 0.05;
  const steps = Math.ceil(seconds / stepSize);
  for (let i = 0; i < steps; i++) {
    sim.step(stepSize);
  }
}

/** Helper that advances through jump spool + full lightspeed transit until arrival. */
function completeJump(sim: VoidwrightSim, targetSystemId: string): void {
  const assess = sim.getJumpAssessment(targetSystemId);
  sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId });
  advanceSim(sim, assess.transitDurationSec + 2.5);
}

describe('Voidwright sim-core Phase 0 invariants', () => {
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

  it('completes Core mining, docking, selling, and Deuterium refining loop', () => {
    const sim = new VoidwrightSim(42077);
    const snap0 = sim.getSnapshot();
    const initialCredits = snap0.player.credits;
    const asteroid = snap0.activeSystem.asteroids[0];
    expect(asteroid).toBeDefined();

    sim.dispatch({ type: 'MINE', targetId: asteroid.id });
    advanceSim(sim, 12);

    const afterMine = sim.getSnapshot();
    expect(afterMine.cargoUsed).toBeGreaterThan(0);

    const station = afterMine.activeSystem.stations[0];
    sim.dispatch({ type: 'DOCK', targetId: station.id });
    advanceSim(sim, 10);

    expect(sim.getSnapshot().player.dockedStationId).toBe(station.id);
    sim.dispatch({ type: 'SELL_CARGO' });

    const afterSell = sim.getSnapshot();
    expect(afterSell.cargoUsed).toBe(0);
    expect(afterSell.player.credits).toBeGreaterThan(initialCredits);
    expect(afterSell.milestones.find((m) => m.id === 'm1')?.done).toBe(true);
  });

  it('enforces Scanner, Jump Drive, Fuel, and Hazard gates across the First Void Gulf', () => {
    const sim = new VoidwrightSim(42077);
    const snap0 = sim.getSnapshot();
    const velaStar = snap0.knownStars.find((s) => s.clusterId === 'cluster-vela')!;
    expect(velaStar).toBeDefined();

    expect(snap0.chartedSystemIds.has(velaStar.id)).toBe(false);
    sim.dispatch({ type: 'SCAN_DEEP_SPACE' });
    expect(sim.getSnapshot().chartedSystemIds.has(velaStar.id)).toBe(false);
    expect(sim.getJumpAssessment(velaStar.id).canJump).toBe(false);

    const station = snap0.activeSystem.stations[0];
    sim.dispatch({ type: 'DOCK', targetId: station.id });
    advanceSim(sim, 8);
    (sim as unknown as { player: { credits: number } }).player.credits = 12000;

    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'scanner_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'drive_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'tank_t2' });
    sim.dispatch({ type: 'REFUEL' });

    const coreEdgeStars = sim.getSnapshot().knownStars.filter((s) => s.security === 'CORE' && s.id !== 'core-0');
    coreEdgeStars.sort(
      (a, b) => Math.hypot(a.x - velaStar.x, a.y - velaStar.y) - Math.hypot(b.x - velaStar.x, b.y - velaStar.y),
    );
    const launchStar = coreEdgeStars[0];
    expect(sim.getJumpAssessment(launchStar.id).canJump).toBe(true);
    completeJump(sim, launchStar.id);
    expect(sim.getSnapshot().currentSystemId).toBe(launchStar.id);

    sim.dispatch({ type: 'SCAN_DEEP_SPACE' });
    const afterPing = sim.getSnapshot();
    const chartedVela = afterPing.knownStars.find(
      (s) => s.clusterId === 'cluster-vela' && afterPing.chartedSystemIds.has(s.id),
    );
    expect(chartedVela).toBeDefined();
    expect(afterPing.milestones.find((m) => m.id === 'm3')?.done).toBe(true);

    const jumpCheck = sim.getJumpAssessment(chartedVela!.id);
    expect(jumpCheck.canJump).toBe(true);
    expect(jumpCheck.isGulfCrossing).toBe(true);
    expect(jumpCheck.transitDurationSec).toBeGreaterThanOrEqual(20);
    const fuelBefore = sim.getSnapshot().player.fuel;

    sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: chartedVela!.id });
    advanceSim(sim, 2.0);
    const midTransit = sim.getSnapshot();
    expect(midTransit.player.jumpTransit).not.toBeNull();
    expect(midTransit.player.jumpTransit?.targetSystemId).toBe(chartedVela!.id);
    expect(midTransit.player.fuel).toBeLessThan(fuelBefore);

    advanceSim(sim, jumpCheck.transitDurationSec + 1);
    const arrived = sim.getSnapshot();
    expect(arrived.player.jumpTransit).toBeNull();
    expect(arrived.currentSystemId).toBe(chartedVela!.id);
    expect(arrived.milestones.find((m) => m.id === 'm4')?.done).toBe(true);

    const shieldBefore = arrived.player.shield;
    advanceSim(sim, 2);
    expect(sim.getSnapshot().player.hazardDamageRate).toBeGreaterThan(0);
    expect(sim.getSnapshot().player.shield).toBeLessThan(shieldBefore);
  });

  it('drops persistent player wreck on deep-space destruction and honors distance-scaled insurance', () => {
    const sim = new VoidwrightSim(42077);
    const snap0 = sim.getSnapshot();
    const station = snap0.activeSystem.stations[0];
    sim.dispatch({ type: 'DOCK', targetId: station.id });
    advanceSim(sim, 8);

    const internalPlayer = (sim as unknown as { player: { credits: number; cargo: Record<string, number>; hull: number; shield: number } }).player;
    internalPlayer.credits = 50000;
    sim.dispatch({ type: 'BUY_HULL', hullId: 'aegis' });
    expect(sim.getSnapshot().player.ownedHulls).toEqual(['vesper']); // no shipyard sells it
    internalPlayer.cargo.packed_aegis = 1;
    sim.dispatch({ type: 'UNPACK_GEAR', resourceId: 'packed_aegis' });
    sim.dispatch({ type: 'BUY_HULL', hullId: 'aegis' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'scanner_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'drive_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'tank_t2' });
    sim.dispatch({ type: 'REFUEL' });

    const quote = sim.getInsuranceQuote('deep_frontier');
    expect(quote).toBeGreaterThan(0);
    sim.dispatch({ type: 'BUY_INSURANCE', tierId: 'deep_frontier' });
    expect(sim.getSnapshot().player.insuranceTier).toBe('deep_frontier');

    const velaStar = sim.getSnapshot().knownStars.find((s) => s.clusterId === 'cluster-vela')!;
    const coreEdge = sim
      .getSnapshot()
      .knownStars.filter((s) => s.security === 'CORE' && s.id !== 'core-0')
      .sort((a, b) => Math.hypot(a.x - velaStar.x, a.y - velaStar.y) - Math.hypot(b.x - velaStar.x, b.y - velaStar.y))[0];

    completeJump(sim, coreEdge.id);
    sim.dispatch({ type: 'SCAN_DEEP_SPACE' });

    const chartedVela = sim
      .getSnapshot()
      .knownStars.find((s) => s.clusterId === 'cluster-vela' && sim.getSnapshot().chartedSystemIds.has(s.id))!;

    completeJump(sim, chartedVela.id);
    expect(sim.getSnapshot().currentSystemId).toBe(chartedVela.id);

    internalPlayer.cargo.helion3 = 10;
    internalPlayer.shield = 0;
    internalPlayer.hull = 5;
    const { insuredFor, credits: creditsBefore } = sim.getSnapshot().player;
    expect(insuredFor).toBeGreaterThan(15_000);
    advanceSim(sim, 2);

    const afterDeath = sim.getSnapshot();
    expect(afterDeath.currentSystemId).toBe('core-0');
    expect(afterDeath.player.dockedStationId).toBe('station-cradle-exchange');
    // The policy paid in credits for the ship, which is gone.
    expect(afterDeath.player.hullId).toBe('vesper');
    expect(afterDeath.player.ownedModules).not.toContain('drive_t2');
    expect(afterDeath.player.credits - creditsBefore).toBe(Math.floor(insuredFor * RULES.insurance.payShare));
    expect(afterDeath.player.claimWaitSec).toBeGreaterThan(86_000);
    expect(afterDeath.player.insuranceTier).toBe('none');
    expect(afterDeath.cargoUsed).toBe(0);

    sim.dispatch({ type: 'REFUEL' });
    for (const moduleId of ['shield_t2', 'drive_t2', 'tank_t2']) sim.dispatch({ type: 'BUY_MODULE', moduleId });
    sim.dispatch({ type: 'REFUEL' });
    completeJump(sim, coreEdge.id);
    completeJump(sim, chartedVela.id);

    const returned = sim.getSnapshot();
    const playerWreck = returned.activeSystem.wrecks.find((w) => w.origin === 'player');
    expect(playerWreck).toBeDefined();
    expect(playerWreck?.cargo.helion3).toBe(10);
  });

  it('permanently loses the uninsured ship and its fittings but keeps hangared spares', () => {
    const lose = (tier: 'none' | 'uncharted_void') => {
      const sim = new VoidwrightSim(42077);
      const s = sim as unknown as {
        player: ReturnType<VoidwrightSim['getSnapshot']>['player'];
        activeSystem: ReturnType<VoidwrightSim['getSnapshot']>['activeSystem'];
        handlePlayerDestroyed(source: string): void;
      };
      s.activeSystem.star = { ...s.activeSystem.star, security: 'FRONTIER', distanceLY: 40 };
      s.player.hullId = 'aegis';
      s.player.ownedHulls = ['vesper', 'kestrel', 'aegis'];
      s.player.ownedModules.push('shield_t2', 'drive_t2'); // drive_t2 is a hangared spare
      s.player.equipped.shield = 'shield_t2';
      s.player.insuranceTier = tier;
      s.handlePlayerDestroyed('test');
      return sim;
    };

    const uninsured = lose('none');
    const p = uninsured.getSnapshot().player;
    expect(p.hullId).toBe('vesper');
    expect(p.ownedHulls).toEqual(['vesper', 'kestrel']);
    expect(p.equipped.shield).toBe('shield_t1');
    expect(p.ownedModules).not.toContain('shield_t2');
    expect(p.ownedModules).toEqual(expect.arrayContaining(['shield_t1', 'weapon_t1', 'drive_t2']));
    uninsured.dispatch({ type: 'EQUIP_HULL', hullId: 'aegis' });
    uninsured.dispatch({ type: 'EQUIP_MODULE', moduleId: 'shield_t2' });
    expect(uninsured.getSnapshot().player.hullId).toBe('vesper');
    expect(uninsured.getSnapshot().player.equipped.shield).toBe('shield_t1');

    const insured = lose('uncharted_void').getSnapshot().player;
    expect(insured.hullId).toBe('aegis');
    expect(insured.ownedHulls).toContain('aegis');
    expect(insured.ownedModules).toContain('shield_t2');
  });

  it('warns before jumping beyond insurance coverage', () => {
    const snap = new VoidwrightSim(42077).getSnapshot();
    const frontier = snap.knownStars.find((s) => s.security === 'FRONTIER')!;
    const at = (distanceLY: number) => ({ ...frontier, distanceLY });
    const flying = (hullId: 'vesper' | 'aegis', insuranceTier: typeof snap.player.insuranceTier, from = snap.activeSystem.star) => ({
      player: { ...snap.player, hullId, insuranceTier },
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

  it('refines Deuterium Ice into emergency jump fuel in deep space', () => {
    const sim = new VoidwrightSim(42077);
    const p = (sim as unknown as { player: { fuel: number; cargo: Record<string, number> } }).player;
    p.fuel = 40;
    p.cargo.deuterium = 3;

    sim.dispatch({ type: 'REFINE_DEUTERIUM', units: 2 });
    const after = sim.getSnapshot();
    expect(after.player.fuel).toBe(76);
    expect(after.player.cargo.deuterium).toBe(1);
  });

  it('holds tight close-range orbits during mining without wide centrifugal drift', () => {
    const sim = new VoidwrightSim(42077);
    const ast = sim.getSnapshot().activeSystem.asteroids[0];
    sim.dispatch({ type: 'MINE', targetId: ast.id });
    advanceSim(sim, 10);

    const snap = sim.getSnapshot();
    const dist = Math.hypot(snap.player.x - ast.x, snap.player.y - ast.y);
    expect(dist).toBeLessThan(80);
    expect(dist).toBeGreaterThan(25);
  });

  it('destroys a drone with aimed fire and leaves a wreck', () => {
    const sim = new VoidwrightSim(42077);
    const station = sim.getSnapshot().activeSystem.stations[0];
    sim.dispatch({ type: 'DOCK', targetId: station.id });
    advanceSim(sim, 8);

    (sim as unknown as { player: { credits: number } }).player.credits = 50000;
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'scanner_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'drive_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'tank_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'shield_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'weapon_t2' });
    sim.dispatch({ type: 'REFUEL' });

    const velaStar = sim.getSnapshot().knownStars.find((s) => s.clusterId === 'cluster-vela')!;
    const coreEdge = sim
      .getSnapshot()
      .knownStars.filter((s) => s.security === 'CORE' && s.id !== 'core-0')
      .sort((a, b) => Math.hypot(a.x - velaStar.x, a.y - velaStar.y) - Math.hypot(b.x - velaStar.x, b.y - velaStar.y))[0];

    completeJump(sim, coreEdge.id);
    sim.dispatch({ type: 'SCAN_DEEP_SPACE' });

    const chartedVela = sim
      .getSnapshot()
      .knownStars.find((s) => s.clusterId === 'cluster-vela' && sim.getSnapshot().chartedSystemIds.has(s.id))!;
    completeJump(sim, chartedVela.id);

    const drone = sim.getSnapshot().activeSystem.drones[0];
    expect(drone).toBeDefined();
    sim.dispatch({ type: 'ATTACK', targetId: drone.id });
    (sim as unknown as { player: { hull: number } }).player.hull = 1e6; // this pilot does not dodge
    for (let i = 0; i < 20 * 25; i++) {
      const { player, activeSystem } = sim.getSnapshot();
      const d = activeSystem.drones.find((x) => x.id === drone.id);
      if (!d) break;
      const dist = Math.hypot(d.x - player.x, d.y - player.y);
      const angle = Math.atan2(d.y + (d.vy * dist) / 920 - player.y, d.x + (d.vx * dist) / 920 - player.x);
      const near = dist < 220;
      sim.dispatch({ type: 'MANUAL_THRUST', x: near ? 0 : Math.cos(angle), y: near ? 0 : Math.sin(angle) });
      sim.dispatch({ type: 'AIM', angle, firing: near });
      sim.step(0.05);
    }

    const afterCombat = sim.getSnapshot();
    expect(afterCombat.statsTracker.dronesDestroyed).toBeGreaterThanOrEqual(1);
    expect(afterCombat.activeSystem.wrecks.some((w) => w.origin === 'drone')).toBe(true);
  });

  it('estimates mining time-until-cargo-full accurately and counts down as cargo fills', () => {
    const sim = new VoidwrightSim(42077);
    const ast = sim.getSnapshot().activeSystem.asteroids[0];
    const initialEst = sim.getMiningEstimate(ast.id)!;
    expect(initialEst).not.toBeNull();
    expect(initialEst.secondsToFull).toBeGreaterThan(85);
    expect(initialEst.secondsToFull).toBeLessThan(100);

    sim.dispatch({ type: 'MINE', targetId: ast.id });
    advanceSim(sim, 15);
    const activeSnap = sim.getSnapshot();
    expect(activeSnap.activeMiningEstimate).not.toBeNull();
    expect(activeSnap.activeMiningEstimate!.secondsToFull).toBeLessThan(initialEst.secondsToFull - 5);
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

  it('persists and restores ship state, cargo, deltas, and completes offline jump transits', () => {
    const sim = new VoidwrightSim(42077);
    const ast = sim.getSnapshot().activeSystem.asteroids[0];
    sim.dispatch({ type: 'MINE', targetId: ast.id });
    advanceSim(sim, 10);

    const targetStar = sim.getSnapshot().knownStars.find((s) => s.security === 'CORE' && s.id !== 'core-0')!;
    sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: targetStar.id });
    advanceSim(sim, 2.0);
    expect(sim.getSnapshot().player.jumpTransit).not.toBeNull();

    const parsed = JSON.parse(sim.exportSaveData());
    expect(parsed.version).toBe(3);
    parsed.savedAtMs = Date.now() - 60_000;
    const restored = VoidwrightSim.fromSaveData(JSON.stringify(parsed))!;
    expect(restored).not.toBeNull();
    expect(restored.getSnapshot().player.jumpTransit).toBeNull();
    expect(restored.getSnapshot().currentSystemId).toBe(targetStar.id);
    expect(restored.getSnapshot().cargoUsed).toBeGreaterThan(0);
  });
});

describe('Voidwright sim-core Phase 1 empire, modular, & query invariants', () => {
  it('F1: hydrates planet resources deterministically without relic or duplicate resources', () => {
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

  it('F6: validates 5x5 modular grids strictly, rejects key aliasing/floating tiles/power deficits, and guards vault shrinking', () => {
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

    // Vault shrink guard
    expect(canResizeStructureStorage(validateModularGrid(starter, []), 200).ok).toBe(false);
    expect(canResizeStructureStorage(validateModularGrid(starter, []), 100).ok).toBe(true);
  });

  it('F2–F5: runs full outpost deploy, upgrades, macro extraction, collect/refuel, and Living Colony evolution', () => {
    const sim = new VoidwrightSim(42077);
    const internal = sim as unknown as { player: { credits: number; cargo: Record<string, number>; fuel: number } };
    internal.player.credits = 60000;
    internal.player.cargo.relic = 5;

    const planet = sim.getSnapshot().activeSystem.planets[0];
    // Blocked before research
    sim.dispatch({ type: 'DEPLOY_OUTPOST', planetId: planet.id });
    expect(sim.getSnapshot().outposts.length).toBe(0);

    learn(sim, 'outpost_automation');
    sim.dispatch({ type: 'DEPLOY_OUTPOST', planetId: planet.id });
    expect(sim.getSnapshot().outposts.length).toBe(1);
    expect(getOutpostDeployCost('CORE')).toBe(1600);
    expect(getOutpostDeployCost('FRONTIER')).toBe(2320);
    expect(getOutpostUpgradeCost('extractor', 1)).toBe(1100);

    const op = sim.getSnapshot().outposts[0];
    // Habitat blocked before colony evolution
    sim.dispatch({ type: 'UPGRADE_OUTPOST', outpostId: op.id, upgrade: 'habitat' });
    expect(sim.getSnapshot().outposts[0].habitatLevel).toBe(0);

    sim.dispatch({ type: 'UPGRADE_OUTPOST', outpostId: op.id, upgrade: 'extractor' });
    sim.dispatch({ type: 'UPGRADE_OUTPOST', outpostId: op.id, upgrade: 'refinery' });
    sim.dispatch({ type: 'UPGRADE_OUTPOST', outpostId: op.id, upgrade: 'defense' });
    expect(sim.getSnapshot().outposts[0].extractorLevel).toBe(2);
    expect(sim.getSnapshot().outposts[0].refineryLevel).toBe(1);
    expect(sim.getSnapshot().outposts[0].defenseLevel).toBe(1);

    // Advance macro production & refinery fuel
    advanceSim(sim, 35);
    const produced = sim.getSnapshot().outposts[0];
    expect(getStorageUsed(produced.storage)).toBeGreaterThan(0);
    expect(produced.fuelStock).toBeGreaterThan(5);

    // Collect ore & refuel from outpost depot
    internal.player.fuel = 50;
    const cargoBefore = sim.getSnapshot().cargoUsed;
    sim.dispatch({ type: 'COLLECT_OUTPOST', outpostId: op.id });
    sim.dispatch({ type: 'REFUEL_AT_OUTPOST', outpostId: op.id });
    expect(sim.getSnapshot().cargoUsed).toBeGreaterThan(cargoBefore);
    expect(sim.getSnapshot().player.fuel).toBeGreaterThan(50);

    // Explore the planet and found a colony
    learn(sim, 'jump_relay_tech');
    learn(sim, 'colony_habitats');
    const baseMarketFer = sim.getSnapshot().activeMarketPrices.ferrite.multiplier;
    new Explorer(sim).settle(op.planetId, op.id);
    const colony = sim.getSnapshot().outposts[0];
    expect(colony.tier).toBe('colony');
    expect(sim.getSnapshot().activeMarketPrices.ferrite.multiplier).toBeGreaterThan(baseMarketFer);

    const popBefore = colony.population;
    advanceSim(sim, 120);
    expect(sim.getSnapshot().outposts[0].population).toBeGreaterThan(popBefore);
    expect(sim.getSnapshot().outposts[0].taxPoolCredits).toBeGreaterThan(0);
  });

  it('F7–F9: builds modular structures with ore pooling, activates Jump Relay highway, and applies precursor_overdrive', () => {
    const sim = new VoidwrightSim(42077);
    const internal = sim as unknown as {
      player: { credits: number; cargo: Record<string, number>; fuel: number };
      outposts: OutpostState[];
      deltas: Map<string, { charted: boolean; firstChartedAt: number; asteroidAmounts: Record<string, number>; destroyedDroneIds: string[]; salvagedDerelictIds: string[]; wrecks: never[] }>;
    };
    internal.player.credits = 120000;
    internal.player.cargo.relic = 10;

    learn(sim, 'outpost_automation');
    learn(sim, 'jump_relay_tech');
    learn(sim, 'fleet_ai');
    learn(sim, 'colony_habitats');

    const baseJumpRange = sim.getSnapshot().stats.jumpRangeLY;
    const baseMiningYield = sim.getSnapshot().stats.miningYieldPerSec;
    learn(sim, 'precursor_overdrive');
    expect(sim.getSnapshot().stats.jumpRangeLY).toBeGreaterThan(baseJumpRange);
    expect(sim.getSnapshot().stats.miningYieldPerSec).toBeGreaterThan(baseMiningYield);

    // Chart and visit a Frontier star via direct delta setup for fast test
    const vela = sim.getSnapshot().knownStars.find((s) => s.clusterId === 'cluster-vela')!;
    internal.deltas.set(vela.id, {
      charted: true,
      firstChartedAt: 1,
      asteroidAmounts: {},
      destroyedDroneIds: [],
      salvagedDerelictIds: [],
      wrecks: [],
    });

    // Build Jump Relay Citadel in Cradle Prime first isn't needed for relay link — build it in Vela!
    const corePlanet = sim.getSnapshot().activeSystem.planets[0];
    sim.dispatch({ type: 'DEPLOY_OUTPOST', planetId: corePlanet.id });
    internal.outposts[0].storage = { ferrite: 50, silicate: 60, deuterium: 30 };

    // Build a Market + Turret + Vault modular station in Core using pooled outpost ore (73 m³ exceeds Vesper 60 m³!)
    const hubGrid: Record<string, GridTileType> = {
      '2,2': 'core',
      '2,1': 'reactor',
      '2,3': 'reactor',
      '3,2': 'market',
      '1,2': 'vault',
      '2,0': 'turret',
    };
    sim.dispatch({ type: 'BUILD_STRUCTURE', name: '  Aegis Hub  ', grid: hubGrid });
    expect(sim.getSnapshot().structures.length).toBe(1);
    expect(sim.getSnapshot().structures[0].name).toBe('Aegis Hub');
    expect(sim.getSnapshot().structures[0].hasMarket).toBe(true);
    expect(sim.getSnapshot().structures[0].turretDps).toBe(28);

    // Verify vault shrink guard rejects removing vault once occupied
    const st = sim.getSnapshot().structures[0];
    st.storage.ferrite = 200;
    const withoutVault = { ...hubGrid };
    delete withoutVault['1,2'];
    sim.dispatch({ type: 'UPDATE_STRUCTURE_GRID', structureId: st.id, grid: withoutVault });
    expect(sim.getSnapshot().structures[0].grid['1,2']).toBe('vault');

    // Simulate a Frontier Relay station in Vela -> activates Core Anchor Relay highway!
    sim.getSnapshot().structures.push({
      id: 'struct-relay-test',
      name: 'Vela Gate',
      systemId: vela.id,
      x: 240,
      y: 0,
      grid: createJumpRelayPresetGrid(),
      shield: 480,
      maxShield: 480,
      turretCooldown: 0,
      hasJumpRelay: true,
      hasMarket: false,
      hasShipyard: false,
      storageCapacity: 120,
      turretDps: 0,
      storage: {},
    });

    const normalAssess = assessJumpFromSnapshot(
      { ...sim.getSnapshot(), structures: [], relayLinks: [] },
      vela.id,
    );
    const relayAssess = sim.getJumpAssessment(vela.id);
    expect(relayAssess.isRelayLinked).toBe(true);
    expect(relayAssess.canJump).toBe(true); // Bypasses raw drive jump range!
    expect(relayAssess.fuelCost).toBeLessThan(normalAssess.fuelCost * 0.4);
    expect(relayAssess.transitDurationSec).toBeLessThan(normalAssess.transitDurationSec * 0.35);

    // Verify non-flight research / upgrade commands work while in lightspeed transit
    sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: vela.id });
    advanceSim(sim, 2.0);
    expect(sim.getSnapshot().player.jumpTransit?.isRelayJump).toBe(true);
    learn(sim, 'deep_refining');
    expect(sim.getSnapshot().unlockedResearch.includes('deep_refining')).toBe(true);
  });

  it('quotes relay tolls at both ends, skipping own relays and preferring the cheapest', () => {
    const sim = new VoidwrightSim(42077);
    const base = sim.getSnapshot();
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
  });

  it('F10 & F11: enforces dynamic market BUY_CARGO anti-exploits and AI fleet lifecycle (miner, hauler, escort)', () => {
    const sim = new VoidwrightSim(42077);
    const station = sim.getSnapshot().activeSystem.stations[0];
    sim.dispatch({ type: 'DOCK', targetId: station.id });
    advanceSim(sim, 8);

    const internal = sim as unknown as {
      player: { credits: number; cargo: Record<string, number> };
      markets: Map<string, LocalMarketState>;
    };
    internal.player.credits = 50000;
    internal.player.cargo.relic = 2;

    // BUY_CARGO blocks relic and invalid quantities
    sim.dispatch({ type: 'BUY_CARGO', resourceId: 'relic', units: 1 });
    expect(sim.getSnapshot().player.cargo.relic).toBe(2);
    sim.dispatch({ type: 'BUY_CARGO', resourceId: 'ferrite', units: -5 });
    sim.dispatch({ type: 'BUY_CARGO', resourceId: 'ferrite', units: 1.5 });
    expect(sim.getSnapshot().player.cargo.ferrite ?? 0).toBe(0);

    // Same-system buy then sell loses credits (no arbitrage loop)
    const crStart = sim.getSnapshot().player.credits;
    sim.dispatch({ type: 'BUY_CARGO', resourceId: 'ferrite', units: 10 });
    expect(sim.getSnapshot().player.cargo.ferrite).toBe(10);
    sim.dispatch({ type: 'SELL_CARGO', resourceId: 'ferrite' });
    expect(sim.getSnapshot().player.credits).toBeLessThan(crStart);

    // A huge sale stops at the exchange's allowance and the lowest price
    internal.player.cargo.ferrite = 1_000_000;
    sim.dispatch({ type: 'SELL_CARGO', resourceId: 'ferrite' });
    expect(internal.markets.get('core-0')!.multipliers.ferrite).toBe(RULES.market.multiplierMin);
    expect(sim.getSnapshot().exchangeAllowance).toBeLessThan(5);
    expect(sim.getSnapshot().player.credits).toBeLessThanOrEqual(crStart + RULES.market.allowanceMax);
    sim.dispatch({ type: 'SELL_CARGO' }); // rounding can leave room for one more unit
    const crAtLimit = sim.getSnapshot().player.credits;
    sim.dispatch({ type: 'SELL_CARGO' });
    expect(sim.getSnapshot().player.credits).toBe(crAtLimit);
    internal.player.cargo = { relic: 2 };

    // AI Fleet commissioning + anti-relic/cross-tier guards
    learn(sim, 'outpost_automation');
    learn(sim, 'fleet_ai', 'automated_freight', 'patrol_escorts');

    sim.dispatch({
      type: 'COMMISSION_FLEET_SHIP',
      role: 'miner',
      homeSystemId: 'core-0',
      targetSystemId: 'core-0',
      resourceId: 'relic',
    });
    sim.dispatch({
      type: 'COMMISSION_FLEET_SHIP',
      role: 'miner',
      homeSystemId: 'core-0',
      targetSystemId: 'core-0',
      resourceId: 'aetherite',
    });
    expect(sim.getSnapshot().fleetShips.length).toBe(0);

    // Valid miner, hauler, and escort
    sim.dispatch({
      type: 'COMMISSION_FLEET_SHIP',
      role: 'miner',
      homeSystemId: 'core-0',
      targetSystemId: 'core-0',
      resourceId: 'ferrite',
    });
    sim.dispatch({
      type: 'COMMISSION_FLEET_SHIP',
      role: 'hauler',
      homeSystemId: 'core-0',
      targetSystemId: 'core-0',
      resourceId: 'ferrite',
    });
    sim.dispatch({
      type: 'COMMISSION_FLEET_SHIP',
      role: 'escort',
      homeSystemId: 'core-0',
      targetSystemId: 'core-0',
    });
    expect(sim.getSnapshot().fleetShips.length).toBe(3);

    // A fourth is over the starting limit, and miners fill the warehouse rather than pay out
    sim.dispatch({ type: 'COMMISSION_FLEET_SHIP', role: 'escort', homeSystemId: 'core-0', targetSystemId: 'core-0' });
    expect(sim.getSnapshot().fleetShips.length).toBe(3);
    const crBeforeFleet = sim.getSnapshot().player.credits;
    advanceSim(sim, 200);
    expect(sim.getSnapshot().warehouses['core-0'].ferrite).toBeGreaterThan(0);
    expect(sim.getSnapshot().player.credits).toBe(crBeforeFleet);

    const escortId = sim.getSnapshot().fleetShips.find((s) => s.role === 'escort')!.id;
    const crBeforeDecomm = sim.getSnapshot().player.credits;
    sim.dispatch({ type: 'DECOMMISSION_FLEET_SHIP', shipId: escortId });
    expect(sim.getSnapshot().fleetShips.length).toBe(3); // it has to be recalled first
    sim.dispatch({ type: 'RECALL_FLEET_SHIP', shipId: escortId });
    sim.dispatch({ type: 'DECOMMISSION_FLEET_SHIP', shipId: escortId });
    expect(sim.getSnapshot().fleetShips.length).toBe(2);
    expect(sim.getSnapshot().player.credits).toBe(crBeforeDecomm + 2100);
  });

  it('changing ships is neither a repair nor a way to lose credits', () => {
    const sim = new VoidwrightSim(42077);
    sim.dispatch({ type: 'DOCK', targetId: sim.getSnapshot().activeSystem.stations[0].id });
    advanceSim(sim, 8);
    const p = (sim as unknown as { player: { credits: number; hull: number; cargo: Record<string, number> } }).player;
    p.credits = 1_000_000;
    p.cargo.ferrite = 5000;
    sim.dispatch({ type: 'BUY_HULL', hullId: 'kestrel' });
    expect(sim.getSnapshot().player).toMatchObject({ credits: 1_000_000, ownedHulls: ['vesper'], hullId: 'vesper' });
    p.cargo = {};
    p.hull = 30;
    sim.dispatch({ type: 'EQUIP_HULL', hullId: 'vesper' });
    expect(sim.getSnapshot().player.hull).toBe(30);
    sim.dispatch({ type: 'BUY_HULL', hullId: 'kestrel' });
    expect(sim.getSnapshot().player.hull).toBe(sim.getSnapshot().stats.maxHull);
    p.hull /= 4;
    sim.dispatch({ type: 'EQUIP_HULL', hullId: 'vesper' });
    expect(sim.getSnapshot().player.hull).toBeCloseTo(30);
  });

  it('keeps stations clear of each other, and haulers away from goods worth keeping', () => {
    const sim = new VoidwrightSim(42077);
    sim.dispatch({ type: 'DOCK', targetId: sim.getSnapshot().activeSystem.stations[0].id });
    advanceSim(sim, 8);
    learn(sim, 'outpost_automation');
    learn(sim, 'fleet_ai', 'automated_freight');
    const inner = sim as unknown as { player: { credits: number; cargo: Record<string, number> }; warehouses: Record<string, Record<string, number>> };
    for (let i = 0; i < 20; i++) {
      inner.player.credits = 1_000_000;
      inner.player.cargo = { ferrite: 500, silicate: 500 };
      sim.dispatch({ type: 'BUILD_STRUCTURE', name: `S${i}`, grid: { '2,2': 'core', '2,1': 'reactor' } });
    }
    const built = sim.getSnapshot().structures;
    expect(built).toHaveLength(20);
    for (const a of built) for (const b of built) if (a !== b) expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThan(100);

    built[0].storageCapacity = 5000;
    const keep = Object.values(RESOURCES).filter((r) => r.keep).map((r) => r.id);
    expect(keep.length).toBeGreaterThan(1);
    built[0].storage = { silicate: 5, ...Object.fromEntries(keep.map((id) => [id, 5])) };
    sim.dispatch({ type: 'COMMISSION_FLEET_SHIP', role: 'hauler', homeSystemId: 'core-0', targetSystemId: 'core-0', resourceId: 'ferrite' });
    advanceSim(sim, 200);
    const left = sim.getSnapshot().structures[0].storage;
    expect(left.silicate ?? 0).toBe(0);
    for (const id of keep) expect(left[id], id).toBe(5);
  });

  it('F12–F13 & queries.ts: migrates v1 saves cleanly, catches up offline empire, and matches snapshot query helpers', () => {
    const sim = new VoidwrightSim(42077);
    const v1Raw = JSON.parse(sim.exportSaveData());
    v1Raw.version = 1;
    delete v1Raw.outposts;
    delete v1Raw.structures;
    delete v1Raw.fleetShips;
    delete v1Raw.unlockedResearch;
    delete v1Raw.markets;
    delete v1Raw.nextWreckId;
    v1Raw.player.credits = 9876;
    v1Raw.deltas['core-0'].wrecks = [
      { id: 'wreck-4', name: 'Old Wreck', origin: 'drone', x: 100, y: 100, cargo: { ferrite: 5 }, createdAt: 0 },
    ];

    const migrated = VoidwrightSim.fromSaveData(JSON.stringify(v1Raw))!;
    expect(migrated).not.toBeNull();
    expect(migrated.getSnapshot().player.credits).toBe(9876);
    expect(migrated.getSnapshot().outposts).toEqual([]);
    expect((migrated as unknown as { nextWreckId: number }).nextWreckId).toBeGreaterThanOrEqual(5);

    // Offline catch-up test (10 min away)
    const internal = migrated as unknown as { player: { credits: number; cargo: Record<string, number> } };
    internal.player.credits = 50000;
    learn(migrated, 'outpost_automation');
    migrated.dispatch({ type: 'DEPLOY_OUTPOST', planetId: migrated.getSnapshot().activeSystem.planets[0].id });

    const saveV2 = JSON.parse(migrated.exportSaveData());
    saveV2.savedAtMs = Date.now() - 600_000;
    const afterOffline = VoidwrightSim.fromSaveData(JSON.stringify(saveV2))!;
    expect(getStorageUsed(afterOffline.getSnapshot().outposts[0].storage)).toBeGreaterThan(0);

    // Pure snapshot query parity
    const snap = afterOffline.getSnapshot();
    const core1 = snap.knownStars.find((s) => s.id === 'core-1')!;
    expect(assessJumpFromSnapshot(snap, core1.id)).toEqual(afterOffline.getJumpAssessment(core1.id));
    const ast = snap.activeSystem.asteroids[0];
    expect(estimateMiningFromSnapshot(snap, ast.id)).toEqual(afterOffline.getMiningEstimate(ast.id));
    expect(quoteInsuranceFromSnapshot(snap, 'deep_frontier')).toBe(afterOffline.getInsuranceQuote('deep_frontier'));

    // NaN/Infinity input sanitization
    afterOffline.dispatch({ type: 'MOVE_TO', x: Number.NaN, y: Number.POSITIVE_INFINITY });
    afterOffline.dispatch({ type: 'MANUAL_THRUST', x: Number.NaN, y: 0 });
    afterOffline.dispatch({ type: 'SET_TIME_SCALE', scale: Number.NaN });
    expect(Number.isFinite(afterOffline.getSnapshot().player.x)).toBe(true);
    expect(Number.isFinite(afterOffline.getSnapshot().timeScale)).toBe(true);
  });

  it('computes 50% salvage refunds and safely dismantles modular stations', () => {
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

    const sim = new VoidwrightSim(42077);
    const internal = sim as unknown as {
      unlockedResearch: ResearchId[];
      player: {
        credits: number;
        cargo: Record<string, number>;
        dockedStationId: string | null;
        selectedTargetId: string | null;
      };
      structures: Array<{ id: string; storage: Record<string, number> }>;
    };
    internal.unlockedResearch.push('fleet_ai');
    internal.player.credits = 50000;
    for (const [rid, amt] of Object.entries(val.totalOreCost)) {
      internal.player.cargo[rid] = amt ?? 0;
    }

    sim.dispatch({ type: 'BUILD_STRUCTURE', name: 'Duplicate Shipyard', grid });
    expect(sim.getSnapshot().structures.length).toBe(1);
    const st = sim.getSnapshot().structures[0];
    const postBuildCr = sim.getSnapshot().player.credits;

    // Non-empty vault blocks dismantle
    internal.structures[0].storage.ferrite = 5;
    sim.dispatch({ type: 'DECOMMISSION_STRUCTURE', structureId: st.id });
    expect(sim.getSnapshot().structures.length).toBe(1);
    expect(sim.getSnapshot().events[0].message).toContain('vault');

    // Empty vault + docked + selected -> safely undocks, clears target, refunds 50% credits & ore
    delete internal.structures[0].storage.ferrite;
    internal.player.cargo = { relic: 2 };
    internal.player.dockedStationId = st.id;
    internal.player.selectedTargetId = st.id;

    sim.dispatch({ type: 'DECOMMISSION_STRUCTURE', structureId: st.id });
    const after = sim.getSnapshot();
    expect(after.structures.length).toBe(0);
    expect(after.player.dockedStationId).toBeNull();
    expect(after.player.selectedTargetId).toBeNull();
    expect(after.player.credits).toBe(postBuildCr + refund.credits);
    const totalRefundedOre = Object.values(after.player.cargo).reduce((a, b) => a + (b ?? 0), 0);
    expect(totalRefundedOre).toBeGreaterThan(0);
  });

  it('replenishes partial and depleted asteroids every 30s and spawns AI miners immediately', () => {
    const sim = new VoidwrightSim(42077);
    const internal = sim as unknown as {
      unlockedResearch: ResearchId[];
      player: { credits: number; dockedStationId: string | null };
      activeSystem: { asteroids: Array<{ id: string; amount: number; maxAmount: number }> };
    };
    const origCount = internal.activeSystem.asteroids.length;
    expect(origCount).toBeGreaterThanOrEqual(2);
    const depletedId = internal.activeSystem.asteroids[0].id;
    const partialAst = internal.activeSystem.asteroids[1];
    partialAst.amount = 10;
    // Deplete first asteroid completely
    internal.activeSystem.asteroids.splice(0, 1);
    expect(sim.getSnapshot().activeSystem.asteroids.length).toBe(origCount - 1);

    // Advance 35s while docked -> 1 replenishment cycle runs
    internal.player.dockedStationId = 'station-cradle-exchange';
    advanceSim(sim, 35);
    const afterAsts = sim.getSnapshot().activeSystem.asteroids;
    expect(afterAsts.length).toBe(origCount);
    expect(afterAsts.find((a) => a.id === depletedId)?.amount).toBeGreaterThanOrEqual(12);
    expect(afterAsts.find((a) => a.id === partialAst.id)?.amount).toBeGreaterThan(10);

    // Commission AI miner in active system -> spawns at non-zero coords immediately
    internal.unlockedResearch.push('fleet_ai');
    internal.player.credits = 10000;
    sim.dispatch({
      type: 'COMMISSION_FLEET_SHIP',
      role: 'miner',
      homeSystemId: 'core-0',
      targetSystemId: 'core-0',
      resourceId: 'ferrite',
    });
    const ship = sim.getSnapshot().fleetShips[0];
    expect(ship).toBeDefined();
    expect(ship.x !== 0 || ship.y !== 0).toBe(true);
  });
});

// Unused import guard check
void (0 as unknown as ResearchId);
