import { describe, expect, it } from 'vitest';
import { computeJumpDurationSec, formatEta, VoidwrightSim } from '../src/sim-core/simulation';
import { generateArchipelago, hydrateStarSystem } from '../src/sim-core/universe';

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

    // Verify outer cluster Vela Reach shifts angle on a different seed
    const velaA = a.clusters.find((cl) => cl.id === 'cluster-vela')!;
    const velaC = c.clusters.find((cl) => cl.id === 'cluster-vela')!;
    expect(velaA.centerX).not.toBe(velaC.centerX);

    // Local hydration is deterministic too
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

    // Dock at Cradle Exchange & sell cargo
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

    // Gate 1: T1 Scanner at Cradle Prime cannot chart Vela Reach across the Void Gulf
    expect(snap0.chartedSystemIds.has(velaStar.id)).toBe(false);
    sim.dispatch({ type: 'SCAN_DEEP_SPACE' });
    expect(sim.getSnapshot().chartedSystemIds.has(velaStar.id)).toBe(false);

    // Gate 2: Jump blocked while uncharted
    expect(sim.getJumpAssessment(velaStar.id).canJump).toBe(false);

    // Dock, grant test credits, upgrade Scanner T2 + Drive T2 + Tank T2 (keep Shield T1 to test hazard!)
    const station = snap0.activeSystem.stations[0];
    sim.dispatch({ type: 'DOCK', targetId: station.id });
    advanceSim(sim, 8);
    (sim as unknown as { player: { credits: number } }).player.credits = 12000;

    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'scanner_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'drive_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'tank_t2' });
    sim.dispatch({ type: 'REFUEL' });

    // Jump to closest Core edge star facing Vela Reach
    const coreEdgeStars = sim.getSnapshot().knownStars.filter((s) => s.security === 'CORE' && s.id !== 'core-0');
    coreEdgeStars.sort(
      (a, b) => Math.hypot(a.x - velaStar.x, a.y - velaStar.y) - Math.hypot(b.x - velaStar.x, b.y - velaStar.y),
    );
    const launchStar = coreEdgeStars[0];
    expect(sim.getJumpAssessment(launchStar.id).canJump).toBe(true);
    completeJump(sim, launchStar.id);
    expect(sim.getSnapshot().currentSystemId).toBe(launchStar.id);

    // Run Deep-Space Ping with T2 Scanner -> should chart Vela Reach stars across the Gulf!
    sim.dispatch({ type: 'SCAN_DEEP_SPACE' });
    const afterPing = sim.getSnapshot();
    const chartedVela = afterPing.knownStars.find(
      (s) => s.clusterId === 'cluster-vela' && afterPing.chartedSystemIds.has(s.id),
    );
    expect(chartedVela).toBeDefined();
    expect(afterPing.milestones.find((m) => m.id === 'm3')?.done).toBe(true);

    // Cross the Void Gulf into Vela Reach!
    const jumpCheck = sim.getJumpAssessment(chartedVela!.id);
    expect(jumpCheck.canJump).toBe(true);
    expect(jumpCheck.isGulfCrossing).toBe(true);
    expect(jumpCheck.transitDurationSec).toBeGreaterThanOrEqual(20);
    const fuelBefore = sim.getSnapshot().player.fuel;

    // Verify intermediate lightspeed transit state before arrival
    sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: chartedVela!.id });
    advanceSim(sim, 2.0);
    const midTransit = sim.getSnapshot();
    expect(midTransit.player.jumpTransit).not.toBeNull();
    expect(midTransit.player.jumpTransit?.targetSystemId).toBe(chartedVela!.id);
    expect(midTransit.player.fuel).toBeLessThan(fuelBefore);

    // Complete transit
    advanceSim(sim, jumpCheck.transitDurationSec + 1);
    const arrived = sim.getSnapshot();
    expect(arrived.player.jumpTransit).toBeNull();
    expect(arrived.currentSystemId).toBe(chartedVela!.id);
    expect(arrived.milestones.find((m) => m.id === 'm4')?.done).toBe(true);

    // Gate 3: Radiation hazard drains T1 Shield (hazardRating 0 < hazardLevel 1)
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

    // Give credits, buy Aegis hull + T2 modules + Deep Frontier Insurance
    const internalPlayer = (sim as unknown as { player: { credits: number; cargo: Record<string, number>; hull: number; shield: number } }).player;
    internalPlayer.credits = 50000;
    sim.dispatch({ type: 'BUY_HULL', hullId: 'aegis' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'scanner_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'drive_t2' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'tank_t2' });
    sim.dispatch({ type: 'REFUEL' });

    const quote = sim.getInsuranceQuote('deep_frontier');
    expect(quote).toBeGreaterThan(0);
    sim.dispatch({ type: 'BUY_INSURANCE', tierId: 'deep_frontier' });
    expect(sim.getSnapshot().player.insuranceTier).toBe('deep_frontier');

    // Hop to Core edge -> scan -> jump to Vela Reach with valuable cargo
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

    // Put Helion-3 in cargo and let radiation destroy ship (shield T1 -> hazard drain!)
    internalPlayer.cargo.helion3 = 10;
    internalPlayer.shield = 0;
    internalPlayer.hull = 5;
    advanceSim(sim, 2);

    // Should respawn docked at Cradle Exchange with Aegis hull preserved (insured!), cargo gone
    const afterDeath = sim.getSnapshot();
    expect(afterDeath.currentSystemId).toBe('core-0');
    expect(afterDeath.player.dockedStationId).toBe('station-cradle-exchange');
    expect(afterDeath.player.hullId).toBe('aegis'); // Insurance reprinted Aegis!
    expect(afterDeath.player.insuranceTier).toBe('none'); // Claim consumed
    expect(afterDeath.cargoUsed).toBe(0);

    // Verify persistent player wreck exists when jumping back to chartedVela!
    sim.dispatch({ type: 'REFUEL' });
    sim.dispatch({ type: 'BUY_MODULE', moduleId: 'shield_t2' });
    completeJump(sim, coreEdge.id);
    completeJump(sim, chartedVela.id);

    const returned = sim.getSnapshot();
    const playerWreck = returned.activeSystem.wrecks.find((w) => w.origin === 'player');
    expect(playerWreck).toBeDefined();
    expect(playerWreck?.cargo.helion3).toBe(10);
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

  it('lands hits reliably in standoff combat with predictive leading and spawns drone wreck', () => {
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
    advanceSim(sim, 16);

    const afterCombat = sim.getSnapshot();
    expect(afterCombat.statsTracker.dronesDestroyed).toBeGreaterThanOrEqual(1);
    expect(afterCombat.activeSystem.wrecks.some((w) => w.origin === 'drone')).toBe(true);
  });

  it('estimates mining time-until-cargo-full accurately and counts down as cargo fills', () => {
    const sim = new VoidwrightSim(42077);
    const ast = sim.getSnapshot().activeSystem.asteroids[0];
    const initialEst = sim.getMiningEstimate(ast.id)!;
    expect(initialEst).not.toBeNull();
    // 60 m³ / 0.65 u/s ≈ 92.3 seconds
    expect(initialEst.secondsToFull).toBeGreaterThan(85);
    expect(initialEst.secondsToFull).toBeLessThan(100);

    sim.dispatch({ type: 'MINE', targetId: ast.id });
    advanceSim(sim, 15);
    const activeSnap = sim.getSnapshot();
    expect(activeSnap.activeMiningEstimate).not.toBeNull();
    expect(activeSnap.activeMiningEstimate!.secondsToFull).toBeLessThan(initialEst.secondsToFull - 5);
  });

  it('scales jump transit time from seconds on short hops to a couple minutes on max jumps', () => {
    // Short Core link (6.4 LY) -> matter of seconds
    const shortSec = computeJumpDurationSec(6.4, false);
    expect(shortSec).toBeGreaterThanOrEqual(4);
    expect(shortSec).toBeLessThanOrEqual(10);

    // Mid-range First Gulf crossing (20 LY) -> ~30-45s
    const gulfSec = computeJumpDurationSec(20, true);
    expect(gulfSec).toBeGreaterThanOrEqual(25);
    expect(gulfSec).toBeLessThanOrEqual(50);

    // Biggest possible Meridian + T3 Drive jump (~52.8 LY) -> a couple of minutes (~2-3 min)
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

    // Simulate closing the mobile app and returning 60 seconds later
    const parsed = JSON.parse(sim.exportSaveData());
    parsed.savedAtMs = Date.now() - 60_000;
    const restored = VoidwrightSim.fromSaveData(JSON.stringify(parsed))!;
    expect(restored).not.toBeNull();
    expect(restored.getSnapshot().player.jumpTransit).toBeNull();
    expect(restored.getSnapshot().currentSystemId).toBe(targetStar.id);
    expect(restored.getSnapshot().cargoUsed).toBeGreaterThan(0);
  });
});
