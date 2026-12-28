import {
  BASE_FUEL_PER_LY,
  DEUTERIUM_FUEL_YIELD,
  FUEL_PRICE_PER_UNIT,
  HULLS,
  INSURANCE_POLICIES,
  MODULES,
  REPAIR_PRICE_PER_HP,
  RESOURCES,
  SLOT_ORDER,
} from './catalog';
import type {
  ActiveSystemState,
  ClusterSummary,
  ComputedShipStats,
  InsuranceTierId,
  MilestoneItem,
  MiningEstimate,
  PlayerState,
  ResourceId,
  ScanPulseEffect,
  SimCommand,
  SimStateSnapshot,
  StarSystemDef,
  SystemDelta,
  TelemetryEvent,
  WreckEntity,
} from './types';
import { CORE_HOME_SYSTEM_ID, generateArchipelago, hydrateStarSystem } from './universe';

/**
 * Superlinear hyperspace transit duration curve:
 * - Close intra-cluster jumps (~5-8.5 LY): ~4-7 seconds
 * - First Void Gulf crossings (~16-23 LY): ~25-41 seconds
 * - Deep T3/Meridian leaps (~40-52.8 LY): ~1m 40s - 2m 48s
 */
export function computeJumpDurationSec(distanceLY: number, isGulfCrossing: boolean): number {
  const raw = 2.5 + 0.052 * Math.pow(Math.max(0, distanceLY), 2.02) + (isGulfCrossing ? 8 : 0);
  return Math.max(4, Math.round(raw));
}

export function formatEta(seconds: number): string {
  const s = Math.max(0, Math.ceil(seconds));
  if (s < 60) return `${s}s`;
  const mins = Math.floor(s / 60);
  const rem = s % 60;
  return `${mins}m ${rem.toString().padStart(2, '0')}s`;
}

function normalizeAngle(a: number): number {
  while (a > Math.PI) a -= Math.PI * 2;
  while (a < -Math.PI) a += Math.PI * 2;
  return a;
}

/**
 * Solves quadratic intercept angle to lead a moving target cleanly.
 * Falls back to direct line-of-sight if target outruns projectile.
 */
function computeInterceptAngle(
  sx: number,
  sy: number,
  tx: number,
  ty: number,
  tvx: number,
  tvy: number,
  projSpeed: number,
): number {
  const rx = tx - sx;
  const ry = ty - sy;
  const a = tvx * tvx + tvy * tvy - projSpeed * projSpeed;
  const b = 2 * (rx * tvx + ry * tvy);
  const c = rx * rx + ry * ry;

  let t = 0;
  if (Math.abs(a) < 1e-4) {
    if (Math.abs(b) > 1e-4) t = -c / b;
  } else {
    const disc = b * b - 4 * a * c;
    if (disc >= 0) {
      const sqrtD = Math.sqrt(disc);
      const t1 = (-b - sqrtD) / (2 * a);
      const t2 = (-b + sqrtD) / (2 * a);
      if (t1 > 0 && t2 > 0) t = Math.min(t1, t2);
      else if (t1 > 0) t = t1;
      else if (t2 > 0) t = t2;
    }
  }

  if (t <= 0 || t > 2.5) {
    return Math.atan2(ry, rx);
  }
  return Math.atan2(ry + tvy * t, rx + tvx * t);
}

export class VoidwrightSim {
  readonly worldSeed: number;
  private stars: Map<string, StarSystemDef>;
  private clusters: ClusterSummary[];
  private deltas: Map<string, SystemDelta> = new Map();
  private activeSystem: ActiveSystemState;
  private player: PlayerState;
  private simTime = 0;
  private timeScale = 1;
  private paused = false;
  private scanPulse: ScanPulseEffect | null = null;
  private events: TelemetryEvent[] = [];
  private nextEventId = 1;
  private nextProjectileId = 1;
  private nextWreckId = 1;

  private statsTracker = {
    systemsCharted: 0,
    gulfsCrossed: 0,
    dronesDestroyed: 0,
    relicsRecovered: 0,
    totalCreditsEarned: 0,
  };

  private milestonesFlags = {
    minedAndSold: false,
    upgradedShip: false,
    scannedOuterCluster: false,
    crossedVoidGulf: false,
    returnedFrontierLoot: false,
  };

  constructor(worldSeed = 42077) {
    this.worldSeed = worldSeed;
    const generated = generateArchipelago(worldSeed, 1);
    this.stars = generated.stars;
    this.clusters = generated.clusters;

    // Core cluster stars start charted so the player has immediate local navigation
    for (const star of this.stars.values()) {
      if (star.security === 'CORE') {
        this.deltas.set(star.id, {
          charted: true,
          firstChartedAt: 0,
          asteroidAmounts: {},
          destroyedDroneIds: [],
          salvagedDerelictIds: [],
          wrecks: [],
        });
      }
    }

    const homeStar = this.stars.get(CORE_HOME_SYSTEM_ID)!;
    this.activeSystem = hydrateStarSystem(homeStar, this.deltas.get(homeStar.id));

    const station = this.activeSystem.stations[0];
    this.player = {
      x: station ? station.x + 115 : 220,
      y: station ? station.y + 45 : 0,
      vx: 0,
      vy: 0,
      angle: 0,
      hullId: 'vesper',
      ownedHulls: ['vesper'],
      equipped: {
        drive: 'drive_t1',
        tank: 'tank_t1',
        scanner: 'scanner_t1',
        shield: 'shield_t1',
        mining: 'mining_t1',
        weapon: 'weapon_t1',
      },
      ownedModules: ['drive_t1', 'tank_t1', 'scanner_t1', 'shield_t1', 'mining_t1', 'weapon_t1'],
      hull: HULLS.vesper.maxHull,
      shield: MODULES.shield_t1.shieldMax!,
      fuel: MODULES.tank_t1.fuelCapacity!,
      credits: 120,
      cargo: {},
      order: { type: 'IDLE' },
      manualThrust: { x: 0, y: 0 },
      dockedStationId: null,
      selectedTargetId: this.activeSystem.asteroids[0]?.id ?? null,
      weaponCooldown: 0,
      miningRemainder: 0,
      insuranceTier: 'none',
      jumpSpool: null,
      jumpTransit: null,
      emergenceFlash: 0,
      hazardDamageRate: 0,
    };

    this.pushEvent('info', 'Voidwright telemetry online in Cradle Prime. Mine ore or dock at Cradle Exchange.');
  }

  getComputedStats(): ComputedShipStats {
    const hull = HULLS[this.player.hullId];
    const drive = MODULES[this.player.equipped.drive];
    const tank = MODULES[this.player.equipped.tank];
    const scanner = MODULES[this.player.equipped.scanner];
    const shield = MODULES[this.player.equipped.shield];
    const mining = MODULES[this.player.equipped.mining];
    const weapon = MODULES[this.player.equipped.weapon];

    let modulesValue = 0;
    for (const slot of SLOT_ORDER) {
      modulesValue += MODULES[this.player.equipped[slot]].cost;
    }

    return {
      maxHull: hull.maxHull,
      maxShield: shield.shieldMax ?? 80,
      shieldRegen: (shield.shieldRegen ?? 5) * hull.shieldRegenMult,
      maxSpeed: hull.baseSpeed,
      turnRate: hull.turnRate,
      cargoCapacity: hull.cargoCapacity,
      maxFuel: tank.fuelCapacity ?? 100,
      jumpRangeLY: Number(((drive.jumpRangeLY ?? 10) * hull.jumpRangeMult).toFixed(1)),
      scanRangeLY: Number(((scanner.scanRangeLY ?? 12) * hull.scanRangeMult).toFixed(1)),
      hazardRating: (shield.hazardRating ?? 0) + hull.innateHazardRating,
      miningYieldPerSec: (mining.miningYieldPerSec ?? 2) * hull.miningSpeedMult,
      miningRange: mining.miningRange ?? 160,
      weaponDps: (weapon.weaponDps ?? 15) * hull.weaponDamageMult,
      weaponRange: weapon.weaponRange ?? 240,
      weaponFireInterval: weapon.weaponFireInterval ?? 0.4,
      fuelPerLY: BASE_FUEL_PER_LY * hull.fuelEfficiencyMult,
      totalAssetValue: Math.max(400, hull.cost + modulesValue),
    };
  }

  getCargoUsed(): number {
    let used = 0;
    for (const [id, qty] of Object.entries(this.player.cargo)) {
      if (!qty) continue;
      used += qty * RESOURCES[id as ResourceId].volumePerUnit;
    }
    return Number(used.toFixed(1));
  }

  getMiningEstimate(asteroidId: string): MiningEstimate | null {
    const ast = this.activeSystem.asteroids.find((a) => a.id === asteroidId);
    if (!ast || ast.amount <= 0) return null;

    const stats = this.getComputedStats();
    const res = RESOURCES[ast.resourceId];
    const freeVol = Math.max(0, stats.cargoCapacity - this.getCargoUsed());
    const unitsToFillCargo = Math.floor(freeVol / res.volumePerUnit);
    const dist = Math.hypot(ast.x - this.player.x, ast.y - this.player.y);
    const inRange = dist <= stats.miningRange;
    const isActivelyMining = this.player.order.type === 'MINE' && this.player.order.targetId === ast.id;
    const remainder = isActivelyMining && inRange ? this.player.miningRemainder : 0;
    const approachSec = isActivelyMining && !inRange ? Math.max(0, (dist - stats.miningRange) / stats.maxSpeed) : 0;

    const secondsToFull =
      unitsToFillCargo <= 0
        ? 0
        : approachSec + Math.max(0, unitsToFillCargo - remainder) / stats.miningYieldPerSec;
    const secondsToDeplete =
      approachSec + Math.max(0, ast.amount - remainder) / stats.miningYieldPerSec;

    return {
      targetId: ast.id,
      inRange,
      unitsToFillCargo,
      secondsToFull,
      secondsToDeplete,
      depletesBeforeFull: unitsToFillCargo > 0 && ast.amount < unitsToFillCargo,
    };
  }

  getInsuranceQuote(tierId: InsuranceTierId): number {
    const policy = INSURANCE_POLICIES[tierId];
    const stats = this.getComputedStats();
    return Math.round(stats.totalAssetValue * policy.premiumRate);
  }

  getJumpAssessment(targetSystemId: string): {
    canJump: boolean;
    reason: string | null;
    distanceLY: number;
    fuelCost: number;
    transitDurationSec: number;
    hasReturnFuel: boolean;
    isGulfCrossing: boolean;
  } {
    const target = this.stars.get(targetSystemId);
    const current = this.activeSystem.star;
    if (!target) {
      return {
        canJump: false,
        reason: 'Unknown system',
        distanceLY: 0,
        fuelCost: 0,
        transitDurationSec: 0,
        hasReturnFuel: false,
        isGulfCrossing: false,
      };
    }
    if (this.player.jumpTransit) {
      return {
        canJump: false,
        reason: 'Already in lightspeed transit',
        distanceLY: Math.hypot(target.x - current.x, target.y - current.y),
        fuelCost: 0,
        transitDurationSec: 0,
        hasReturnFuel: false,
        isGulfCrossing: target.clusterId !== current.clusterId,
      };
    }
    if (target.id === current.id) {
      return {
        canJump: false,
        reason: 'Already in system',
        distanceLY: 0,
        fuelCost: 0,
        transitDurationSec: 0,
        hasReturnFuel: true,
        isGulfCrossing: false,
      };
    }

    const stats = this.getComputedStats();
    const distanceLY = Math.hypot(target.x - current.x, target.y - current.y);
    const isGulfCrossing = target.clusterId !== current.clusterId;
    const fuelCost = Math.ceil(distanceLY * stats.fuelPerLY * (isGulfCrossing ? 1.15 : 0.85));
    const transitDurationSec = computeJumpDurationSec(distanceLY, isGulfCrossing);
    const charted = this.isCharted(target.id);

    if (!charted) {
      return {
        canJump: false,
        reason: 'Uncharted — upgrade Deep Scanner and run Ping',
        distanceLY,
        fuelCost,
        transitDurationSec,
        hasReturnFuel: false,
        isGulfCrossing,
      };
    }
    if (distanceLY > stats.jumpRangeLY) {
      return {
        canJump: false,
        reason: `Out of jump range (${distanceLY.toFixed(1)} LY > ${stats.jumpRangeLY.toFixed(1)} LY)`,
        distanceLY,
        fuelCost,
        transitDurationSec,
        hasReturnFuel: false,
        isGulfCrossing,
      };
    }
    if (this.player.fuel < fuelCost) {
      return {
        canJump: false,
        reason: `Insufficient fuel (need ${fuelCost}, have ${Math.floor(this.player.fuel)})`,
        distanceLY,
        fuelCost,
        transitDurationSec,
        hasReturnFuel: false,
        isGulfCrossing,
      };
    }

    return {
      canJump: true,
      reason: null,
      distanceLY,
      fuelCost,
      transitDurationSec,
      hasReturnFuel: this.player.fuel >= fuelCost * 2,
      isGulfCrossing,
    };
  }

  isCharted(systemId: string): boolean {
    return this.deltas.get(systemId)?.charted ?? false;
  }

  /**
   * Authoritative command handler. Every client interaction goes through here.
   */
  dispatch(cmd: SimCommand): void {
    // Allow non-flight meta controls even during hyperspace transit
    if (
      this.player.jumpTransit &&
      cmd.type !== 'SET_TIME_SCALE' &&
      cmd.type !== 'TOGGLE_PAUSE' &&
      cmd.type !== 'REFINE_DEUTERIUM' &&
      cmd.type !== 'SELECT_TARGET'
    ) {
      return;
    }

    switch (cmd.type) {
      case 'SELECT_TARGET':
        this.player.selectedTargetId = cmd.targetId;
        break;

      case 'MOVE_TO':
        if (this.player.dockedStationId) this.undock();
        this.player.jumpSpool = null;
        this.player.order = { type: 'MOVE_TO', x: cmd.x, y: cmd.y };
        break;

      case 'ORBIT':
        if (this.player.dockedStationId) this.undock();
        this.player.jumpSpool = null;
        this.player.selectedTargetId = cmd.targetId;
        this.player.order = { type: 'ORBIT', targetId: cmd.targetId, radius: cmd.radius ?? 62 };
        break;

      case 'MINE':
        if (this.player.dockedStationId) this.undock();
        this.player.jumpSpool = null;
        this.player.selectedTargetId = cmd.targetId;
        this.player.order = { type: 'MINE', targetId: cmd.targetId };
        break;

      case 'ATTACK':
        if (this.player.dockedStationId) this.undock();
        this.player.jumpSpool = null;
        this.player.selectedTargetId = cmd.targetId;
        this.player.order = { type: 'ATTACK', targetId: cmd.targetId };
        break;

      case 'SALVAGE':
        if (this.player.dockedStationId) this.undock();
        this.player.jumpSpool = null;
        this.player.selectedTargetId = cmd.targetId;
        this.player.order = { type: 'SALVAGE', targetId: cmd.targetId };
        break;

      case 'DOCK':
        if (this.player.dockedStationId === cmd.targetId) return;
        this.player.jumpSpool = null;
        this.player.selectedTargetId = cmd.targetId;
        this.player.order = { type: 'DOCK', targetId: cmd.targetId };
        break;

      case 'UNDOCK':
        this.undock();
        break;

      case 'STOP':
        this.player.jumpSpool = null;
        this.player.order = { type: 'IDLE' };
        break;

      case 'MANUAL_THRUST':
        if (this.player.dockedStationId && (cmd.x !== 0 || cmd.y !== 0)) {
          this.undock();
        }
        this.player.manualThrust = { x: cmd.x, y: cmd.y };
        if (cmd.x !== 0 || cmd.y !== 0) {
          this.player.jumpSpool = null;
          if (this.player.order.type === 'MOVE_TO' || this.player.order.type === 'ORBIT') {
            this.player.order = { type: 'IDLE' };
          }
        }
        break;

      case 'SCAN_DEEP_SPACE':
        this.runDeepSpaceScan();
        break;

      case 'JUMP_SYSTEM':
        this.initiateJump(cmd.targetSystemId);
        break;

      case 'CANCEL_JUMP':
        if (this.player.jumpSpool) {
          this.player.jumpSpool = null;
          this.pushEvent('info', 'Jump drive spool aborted.');
        }
        break;

      case 'SELL_CARGO':
        this.sellCargo(cmd.resourceId);
        break;

      case 'REFINE_DEUTERIUM':
        this.refineDeuterium(cmd.units ?? 1);
        break;

      case 'REFUEL':
        this.refuelAtStation();
        break;

      case 'REPAIR_HULL':
        this.repairAtStation();
        break;

      case 'BUY_MODULE':
        this.buyModule(cmd.moduleId);
        break;

      case 'EQUIP_MODULE':
        this.equipModule(cmd.moduleId);
        break;

      case 'BUY_HULL':
        this.buyHull(cmd.hullId);
        break;

      case 'EQUIP_HULL':
        this.equipHull(cmd.hullId);
        break;

      case 'BUY_INSURANCE':
        this.buyInsurance(cmd.tierId);
        break;

      case 'SET_TIME_SCALE':
        this.timeScale = Math.max(0.5, Math.min(3, cmd.scale));
        break;

      case 'TOGGLE_PAUSE':
        this.paused = !this.paused;
        break;
    }
  }

  /** Advances the authoritative simulation by dt seconds (call at ~20 Hz). */
  step(rawDt: number): void {
    if (this.paused) return;
    const dt = Math.min(rawDt, 0.1) * this.timeScale;
    this.simTime += dt;
    this.activeSystem.beams = [];

    // Advance planet orbits
    for (const p of this.activeSystem.planets) {
      p.orbitAngle += p.orbitSpeed * dt;
    }

    // Advance scan pulse visual
    if (this.scanPulse) {
      this.scanPulse.age += dt;
      if (this.scanPulse.age >= this.scanPulse.duration) {
        this.scanPulse = null;
      }
    }

    const stats = this.getComputedStats();

    if (this.player.emergenceFlash > 0) {
      this.player.emergenceFlash = Math.max(0, this.player.emergenceFlash - dt * 1.6);
    }

    // Active Lightspeed / Hyperspace Transit
    if (this.player.jumpTransit) {
      this.player.jumpTransit.elapsed += dt;
      this.player.hazardDamageRate = 0;
      this.player.shield = Math.min(stats.maxShield, this.player.shield + stats.shieldRegen * 0.5 * dt);
      if (this.player.jumpTransit.elapsed >= this.player.jumpTransit.duration) {
        this.completeTransitArrival();
      }
      return;
    }

    // Handle active Jump Spool (pre-jump ignition window, abortable)
    if (this.player.jumpSpool) {
      this.player.jumpSpool.remaining -= dt;
      this.player.vx *= Math.pow(0.25, dt);
      this.player.vy *= Math.pow(0.25, dt);
      if (this.player.jumpSpool.remaining <= 0) {
        this.enterJumpTransit();
        return;
      }
    }

    // If docked, rapidly top off shields and skip local flight/hazards
    if (this.player.dockedStationId) {
      this.player.shield = Math.min(stats.maxShield, this.player.shield + stats.shieldRegen * 4 * dt);
      this.player.hazardDamageRate = 0;
      this.stepDronesAndProjectiles(dt);
      return;
    }

    // Cosmic Hazard Environmental Drain (Gate #3!)
    const hazardGap = Math.max(0, this.activeSystem.star.hazardLevel - stats.hazardRating);
    if (hazardGap > 0) {
      const drain = hazardGap * 15;
      this.player.hazardDamageRate = drain;
      this.applyDamageToPlayer(drain * dt, `${this.activeSystem.star.hazardType.replace('_', ' ')} hazard`);
    } else {
      this.player.hazardDamageRate = 0;
      this.player.shield = Math.min(stats.maxShield, this.player.shield + stats.shieldRegen * dt);
    }

    if (this.player.hull <= 0) return;

    // Player movement & active commands
    this.stepPlayerFlightAndOrders(dt, stats);
    this.stepDronesAndProjectiles(dt);
  }

  private stepPlayerFlightAndOrders(dt: number, stats: ComputedShipStats): void {
    const p = this.player;
    p.weaponCooldown = Math.max(0, p.weaponCooldown - dt);

    // Manual WASD override takes priority for velocity
    const manualMag = Math.hypot(p.manualThrust.x, p.manualThrust.y);
    if (manualMag > 0.01) {
      const nx = p.manualThrust.x / manualMag;
      const ny = p.manualThrust.y / manualMag;
      const accel = stats.maxSpeed * 2.8;
      p.vx += nx * accel * dt;
      p.vy += ny * accel * dt;
      const speed = Math.hypot(p.vx, p.vy);
      if (speed > stats.maxSpeed) {
        p.vx = (p.vx / speed) * stats.maxSpeed;
        p.vy = (p.vy / speed) * stats.maxSpeed;
      }
      const desiredAngle = Math.atan2(ny, nx);
      p.angle = normalizeAngle(p.angle + normalizeAngle(desiredAngle - p.angle) * Math.min(1, stats.turnRate * 1.6 * dt));
    } else {
      // Autopilot / Command-first steering
      this.executeOrder(dt, stats);
    }

    // Apply position integration
    p.x += p.vx * dt;
    p.y += p.vy * dt;

    // Soft star repulsion so you don't sit on top of the star center
    const starDist = Math.hypot(p.x, p.y);
    const minStarDist = this.activeSystem.star.starRadius + 24;
    if (starDist < minStarDist && starDist > 0.001) {
      p.x = (p.x / starDist) * minStarDist;
      p.y = (p.y / starDist) * minStarDist;
    }
  }

  private executeOrder(dt: number, stats: ComputedShipStats): void {
    const p = this.player;
    const order = p.order;

    if (order.type === 'IDLE') {
      p.vx *= Math.pow(0.12, dt);
      p.vy *= Math.pow(0.12, dt);
      return;
    }

    if (order.type === 'MOVE_TO') {
      const arrived = this.steerTowards(order.x, order.y, 14, dt, stats);
      if (arrived) {
        p.order = { type: 'IDLE' };
      }
      return;
    }

    if (order.type === 'ORBIT') {
      const targetPos = this.findEntityPosition(order.targetId);
      if (!targetPos) {
        p.order = { type: 'IDLE' };
        return;
      }
      this.steerOrbit(targetPos.x, targetPos.y, order.radius, dt, stats);
      return;
    }

    if (order.type === 'DOCK') {
      const station = this.activeSystem.stations.find((s) => s.id === order.targetId);
      if (!station) {
        p.order = { type: 'IDLE' };
        return;
      }
      const dist = Math.hypot(station.x - p.x, station.y - p.y);
      if (dist <= station.dockRadius) {
        p.dockedStationId = station.id;
        p.x = station.x;
        p.y = station.y;
        p.vx = 0;
        p.vy = 0;
        p.order = { type: 'IDLE' };
        this.pushEvent('success', `Docked at ${station.name}. Station market, fitting, and insurance ready.`);
        this.checkFrontierReturnMilestone();
      } else {
        this.steerTowards(station.x, station.y, station.dockRadius * 0.6, dt, stats);
      }
      return;
    }

    if (order.type === 'MINE') {
      const ast = this.activeSystem.asteroids.find((a) => a.id === order.targetId);
      if (!ast || ast.amount <= 0) {
        this.pushEvent('info', 'Asteroid vein depleted.');
        p.order = { type: 'IDLE' };
        return;
      }
      const dist = Math.hypot(ast.x - p.x, ast.y - p.y);
      const orbitDist = Math.min(ast.radius + 36, stats.miningRange * 0.6);
      this.steerOrbit(ast.x, ast.y, orbitDist, dt, stats);

      if (dist <= stats.miningRange) {
        const res = RESOURCES[ast.resourceId];
        const freeVol = stats.cargoCapacity - this.getCargoUsed();
        if (freeVol < res.volumePerUnit) {
          this.pushEvent('warn', `Cargo hold full (${stats.cargoCapacity} m³). Return to Cradle Exchange or refine Deuterium.`);
          p.order = { type: 'IDLE' };
          return;
        }

        this.activeSystem.beams.push({
          kind: 'mining',
          x1: p.x,
          y1: p.y,
          x2: ast.x,
          y2: ast.y,
          color: res.color,
        });

        p.miningRemainder += stats.miningYieldPerSec * dt;
        const wholeUnits = Math.floor(p.miningRemainder);
        if (wholeUnits >= 1) {
          p.miningRemainder -= wholeUnits;
          const maxFit = Math.floor(freeVol / res.volumePerUnit);
          const extracted = Math.min(wholeUnits, ast.amount, maxFit);
          if (extracted > 0) {
            ast.amount -= extracted;
            p.cargo[ast.resourceId] = (p.cargo[ast.resourceId] ?? 0) + extracted;
            if (ast.amount <= 0) {
              this.activeSystem.asteroids = this.activeSystem.asteroids.filter((a) => a.id !== ast.id);
              this.pushEvent('info', `Extracted final ${res.name} from ${ast.name}.`);
              p.order = { type: 'IDLE' };
            }
          }
        }
      }
      return;
    }

    if (order.type === 'ATTACK') {
      const drone = this.activeSystem.drones.find((d) => d.id === order.targetId);
      if (!drone) {
        p.order = { type: 'IDLE' };
        return;
      }
      // Hold tactical standoff range & keep nose locked on target (no forced circling!)
      const standoffRange = Math.max(125, stats.weaponRange * 0.65);
      this.steerHoldRange(drone.x, drone.y, standoffRange, dt, stats);

      const dist = Math.hypot(drone.x - p.x, drone.y - p.y);
      if (dist <= stats.weaponRange && p.weaponCooldown <= 0) {
        p.weaponCooldown = stats.weaponFireInterval;
        const damagePerShot = stats.weaponDps * stats.weaponFireInterval;
        const speed = 920;
        const angle = computeInterceptAngle(p.x, p.y, drone.x, drone.y, drone.vx, drone.vy, speed);
        this.activeSystem.projectiles.push({
          id: `proj-${this.nextProjectileId++}`,
          fromPlayer: true,
          x: p.x + Math.cos(angle) * 14,
          y: p.y + Math.sin(angle) * 14,
          vx: Math.cos(angle) * speed,
          vy: Math.sin(angle) * speed,
          life: (stats.weaponRange / speed) * 1.25,
          color: '#5de0d6',
          damage: damagePerShot,
        });
      }
      return;
    }

    if (order.type === 'SALVAGE') {
      const wreck = this.activeSystem.wrecks.find((w) => w.id === order.targetId);
      const derelict = this.activeSystem.derelicts.find((d) => d.id === order.targetId);
      const target = wreck ?? derelict;
      if (!target) {
        p.order = { type: 'IDLE' };
        return;
      }

      const dist = Math.hypot(target.x - p.x, target.y - p.y);
      const salvageRange = 135;
      const closeOrbit = (derelict ? derelict.radius : 14) + 34;
      this.steerOrbit(target.x, target.y, closeOrbit, dt, stats);

      if (dist <= salvageRange) {
        this.activeSystem.beams.push({
          kind: 'salvage',
          x1: p.x,
          y1: p.y,
          x2: target.x,
          y2: target.y,
          color: '#f2cc8f',
        });

        if (derelict) {
          if (derelict.salvaged) {
            p.order = { type: 'IDLE' };
            return;
          }
          derelict.salvageProgress = Math.min(1, derelict.salvageProgress + dt * 0.16);
          if (derelict.salvageProgress >= 1) {
            const transferred = this.transferLootToPlayer(derelict.loot);
            derelict.salvaged = true;
            derelict.loot = {};
            if (transferred.relics > 0) {
              this.statsTracker.relicsRecovered += transferred.relics;
            }
            this.pushEvent(
              'success',
              transferred.summary
                ? `Salvaged ${derelict.name}: ${transferred.summary}`
                : `Cleared ${derelict.name}, but cargo hold had no space for loot!`,
            );
            p.order = { type: 'IDLE' };
          }
        } else if (wreck) {
          const transferred = this.transferLootToPlayer(wreck.cargo);
          if (transferred.relics > 0) {
            this.statsTracker.relicsRecovered += transferred.relics;
          }
          const remainingUnits = Object.values(wreck.cargo).reduce((a, b) => a + (b ?? 0), 0);
          if (remainingUnits <= 0) {
            this.activeSystem.wrecks = this.activeSystem.wrecks.filter((w) => w.id !== wreck.id);
            this.pushEvent('success', `Recovered wreck ${wreck.name}: ${transferred.summary || 'cleared'}`);
          } else {
            this.pushEvent('warn', `Partial salvage from ${wreck.name} (cargo hold full).`);
          }
          p.order = { type: 'IDLE' };
        }
      }
    }
  }

  private stepDronesAndProjectiles(dt: number): void {
    const p = this.player;

    // Update Drones
    for (const drone of this.activeSystem.drones) {
      drone.fireCooldown = Math.max(0, drone.fireCooldown - dt);
      drone.shield = Math.min(drone.maxShield, drone.shield + (drone.variant === 'sentinel' ? 4 : 2) * dt);

      const distToPlayer = Math.hypot(p.x - drone.x, p.y - drone.y);
      const canAggro = !p.dockedStationId && distToPlayer <= drone.aggroRange;

      if (canAggro) {
        // Hold tactical standoff range & keep weapons aligned (subtle strafe instead of frantic circling)
        const dx = p.x - drone.x;
        const dy = p.y - drone.y;
        const d = Math.max(1, distToPlayer);
        const ux = dx / d;
        const uy = dy / d;
        const desiredRange = drone.weaponRange * 0.68;

        let dvx = 0;
        let dvy = 0;
        if (d > desiredRange + 26) {
          dvx = ux * drone.speed;
          dvy = uy * drone.speed;
        } else if (d < desiredRange - 30) {
          dvx = -ux * drone.speed * 0.65;
          dvy = -uy * drone.speed * 0.65;
        } else {
          // Gentle lateral drift so drones feel alive without dodging every shot
          dvx = -uy * 22;
          dvy = ux * 22;
        }

        drone.vx += (dvx - drone.vx) * Math.min(1, 3.8 * dt);
        drone.vy += (dvy - drone.vy) * Math.min(1, 3.8 * dt);
        drone.angle = Math.atan2(dy, dx);

        if (distToPlayer <= drone.weaponRange && drone.fireCooldown <= 0) {
          drone.fireCooldown = drone.variant === 'sentinel' ? 0.65 : 0.85;
          const speed = 720;
          const angle = computeInterceptAngle(drone.x, drone.y, p.x, p.y, p.vx, p.vy, speed);
          this.activeSystem.projectiles.push({
            id: `proj-${this.nextProjectileId++}`,
            fromPlayer: false,
            x: drone.x + Math.cos(angle) * 14,
            y: drone.y + Math.sin(angle) * 14,
            vx: Math.cos(angle) * speed,
            vy: Math.sin(angle) * speed,
            life: (drone.weaponRange / speed) * 1.25,
            color: '#e05a4f',
            damage: drone.dps * drone.fireCooldown,
          });
        }
      } else {
        // Patrol cleanly around anchor
        const dx = drone.anchorX - drone.x;
        const dy = drone.anchorY - drone.y;
        const d = Math.hypot(dx, dy) || 1;
        const patrolR = Math.min(drone.patrolRadius, 82);
        const radial = Math.max(-1.4, Math.min(1.4, (d - patrolR) / 30));
        const tx = (dx / d) * radial - (dy / d) * 0.6;
        const ty = (dy / d) * radial + (dx / d) * 0.6;
        const tLen = Math.hypot(tx, ty) || 1;
        const patrolSpeed = drone.speed * 0.42;
        drone.vx += ((tx / tLen) * patrolSpeed - drone.vx) * Math.min(1, 3.5 * dt);
        drone.vy += ((ty / tLen) * patrolSpeed - drone.vy) * Math.min(1, 3.5 * dt);
        drone.angle = Math.atan2(drone.vy, drone.vx);
      }

      drone.x += drone.vx * dt;
      drone.y += drone.vy * dt;
    }

    // Update Projectiles & Hit Detection
    const remainingProj = [];
    for (const proj of this.activeSystem.projectiles) {
      proj.x += proj.vx * dt;
      proj.y += proj.vy * dt;
      proj.life -= dt;
      if (proj.life <= 0) continue;

      let hit = false;
      if (proj.fromPlayer) {
        for (const drone of this.activeSystem.drones) {
          if (Math.hypot(drone.x - proj.x, drone.y - proj.y) <= (drone.variant === 'sentinel' ? 22 : 16)) {
            hit = true;
            let rem = proj.damage;
            if (drone.shield > 0) {
              const absorbed = Math.min(drone.shield, rem);
              drone.shield -= absorbed;
              rem -= absorbed;
            }
            if (rem > 0) drone.hull -= rem;
            if (drone.hull <= 0) {
              this.handleDroneDestroyed(drone);
            }
            break;
          }
        }
      } else if (!p.dockedStationId) {
        if (Math.hypot(p.x - proj.x, p.y - proj.y) <= 16) {
          hit = true;
          this.applyDamageToPlayer(proj.damage, 'Rogue Drone fire');
        }
      }

      if (!hit) remainingProj.push(proj);
    }
    this.activeSystem.projectiles = remainingProj;
  }

  private handleDroneDestroyed(drone: (typeof this.activeSystem.drones)[number]): void {
    this.activeSystem.drones = this.activeSystem.drones.filter((d) => d.id !== drone.id);
    this.statsTracker.dronesDestroyed += 1;

    const wreck: WreckEntity = {
      id: `wreck-${this.nextWreckId++}`,
      name: `${drone.name} Wreck`,
      origin: 'drone',
      x: drone.x,
      y: drone.y,
      cargo: { ...drone.loot },
      createdAt: this.simTime,
    };
    this.activeSystem.wrecks.push(wreck);
    if (this.player.selectedTargetId === drone.id) {
      this.player.selectedTargetId = wreck.id;
    }
    this.pushEvent('success', `${drone.name} neutralized! Salvageable wreck drifting nearby.`);
  }

  private applyDamageToPlayer(amount: number, source: string): void {
    const p = this.player;
    let remaining = amount;
    if (p.shield > 0) {
      const absorbed = Math.min(p.shield, remaining);
      p.shield -= absorbed;
      remaining -= absorbed;
    }
    if (remaining > 0) {
      p.hull = Math.max(0, p.hull - remaining);
    }

    if (p.hull <= 0) {
      this.handlePlayerDestroyed(source);
    }
  }

  private handlePlayerDestroyed(source: string): void {
    const p = this.player;
    const currentStar = this.activeSystem.star;
    const policy = INSURANCE_POLICIES[p.insuranceTier];
    const inCore = currentStar.security === 'CORE';
    const insured = inCore || currentStar.distanceLY <= policy.maxDistanceLY;

    // Drop persistent player wreck containing cargo in Deep Space / Frontier
    const hasCargo = Object.values(p.cargo).some((q) => (q ?? 0) > 0);
    if (!inCore && hasCargo) {
      this.activeSystem.wrecks.push({
        id: `wreck-player-${this.nextWreckId++}`,
        name: `${HULLS[p.hullId].name} Wreck (Yours)`,
        origin: 'player',
        x: p.x,
        y: p.y,
        cargo: { ...p.cargo },
        createdAt: this.simTime,
      });
      p.cargo = {};
    }

    // Save delta before relocating back to Cradle Prime
    this.persistCurrentSystemDelta();

    if (inCore) {
      this.pushEvent('warn', `Hull critical in Core (${source}). Emergency Core Tow recovered your ship & cargo.`);
    } else if (insured) {
      this.pushEvent(
        'warn',
        `Ship destroyed in ${currentStar.name} (${source})! ${policy.name} reprinted your hull & fittings at Cradle Exchange. Cargo left in your wreck!`,
      );
      p.insuranceTier = 'none'; // Policy consumed on claim
    } else {
      // Uninsured deep-space full loss! Reset to starter Vesper Mk.I
      p.hullId = 'vesper';
      p.equipped = {
        drive: 'drive_t1',
        tank: 'tank_t1',
        scanner: 'scanner_t1',
        shield: 'shield_t1',
        mining: 'mining_t1',
        weapon: 'weapon_t1',
      };
      this.pushEvent(
        'danger',
        `Uninsured hull loss in ${currentStar.name} (${source})! Respawned in starter Vesper Mk.I at Cradle Exchange. Your cargo wreck remains out in ${currentStar.name}.`,
      );
    }

    // Relocate to Cradle Exchange docked
    const homeStar = this.stars.get(CORE_HOME_SYSTEM_ID)!;
    this.activeSystem = hydrateStarSystem(homeStar, this.deltas.get(homeStar.id));
    const station = this.activeSystem.stations[0];
    const stats = this.getComputedStats();
    p.x = station.x;
    p.y = station.y;
    p.vx = 0;
    p.vy = 0;
    p.hull = stats.maxHull;
    p.shield = stats.maxShield;
    p.fuel = Math.max(p.fuel, stats.maxFuel * 0.5);
    p.dockedStationId = station.id;
    p.order = { type: 'IDLE' };
    p.jumpSpool = null;
    p.jumpTransit = null;
    p.emergenceFlash = 0;
    p.selectedTargetId = null;
    p.hazardDamageRate = 0;
  }

  private runDeepSpaceScan(): void {
    const current = this.activeSystem.star;
    const stats = this.getComputedStats();
    this.scanPulse = {
      x: current.x,
      y: current.y,
      age: 0,
      duration: 1.8,
      maxRangeLY: stats.scanRangeLY,
    };

    let newlyCharted = 0;
    let outerFound = false;
    for (const star of this.stars.values()) {
      if (this.isCharted(star.id)) continue;
      const dist = Math.hypot(star.x - current.x, star.y - current.y);
      if (dist <= stats.scanRangeLY) {
        this.deltas.set(star.id, {
          charted: true,
          firstChartedAt: this.simTime,
          asteroidAmounts: {},
          destroyedDroneIds: [],
          salvagedDerelictIds: [],
          wrecks: [],
        });
        newlyCharted++;
        this.statsTracker.systemsCharted++;
        if (star.security !== 'CORE') outerFound = true;
      }
    }

    if (newlyCharted > 0) {
      if (outerFound) this.milestonesFlags.scannedOuterCluster = true;
      this.pushEvent(
        'success',
        `Deep-Space Ping (${stats.scanRangeLY.toFixed(0)} LY) resolved ${newlyCharted} new star system${newlyCharted > 1 ? 's' : ''}!`,
      );
    } else {
      this.pushEvent(
        'info',
        `Ping complete (${stats.scanRangeLY.toFixed(0)} LY radius). No uncharted stars in range — move to Core edge or upgrade Deep Scanner.`,
      );
    }
  }

  private initiateJump(targetSystemId: string): void {
    const assessment = this.getJumpAssessment(targetSystemId);
    if (!assessment.canJump) {
      this.pushEvent('warn', `Jump blocked: ${assessment.reason}`);
      return;
    }
    if (this.player.dockedStationId) this.undock();
    this.player.order = { type: 'IDLE' };
    this.player.jumpSpool = {
      targetSystemId,
      remaining: 1.2,
      duration: 1.2,
      fuelCost: assessment.fuelCost,
      transitDuration: assessment.transitDurationSec,
    };
    const target = this.stars.get(targetSystemId)!;
    const etaStr = formatEta(assessment.transitDurationSec);
    this.pushEvent(
      assessment.hasReturnFuel ? 'info' : 'warn',
      assessment.hasReturnFuel
        ? `Spooling jump drive → ${target.name} (${assessment.distanceLY.toFixed(1)} LY · ETA ${etaStr} · ${assessment.fuelCost} fuel)...`
        : `ONE-WAY WARNING: Spooling jump → ${target.name} (ETA ${etaStr} · ${assessment.fuelCost} fuel). Mine Deuterium on arrival!`,
    );
  }

  private enterJumpTransit(): void {
    const spool = this.player.jumpSpool;
    if (!spool) return;
    const prevStar = this.activeSystem.star;
    const targetStar = this.stars.get(spool.targetSystemId);
    this.player.jumpSpool = null;
    if (!targetStar) return;

    this.player.fuel = Math.max(0, this.player.fuel - spool.fuelCost);
    this.persistCurrentSystemDelta();

    const distanceLY = Math.hypot(targetStar.x - prevStar.x, targetStar.y - prevStar.y);
    const isGulfCrossing = prevStar.clusterId !== targetStar.clusterId;
    this.player.jumpTransit = {
      fromSystemId: prevStar.id,
      fromSystemName: prevStar.name,
      fromX: prevStar.x,
      fromY: prevStar.y,
      targetSystemId: targetStar.id,
      targetSystemName: targetStar.name,
      targetClusterName: targetStar.clusterName,
      targetX: targetStar.x,
      targetY: targetStar.y,
      distanceLY,
      elapsed: 0,
      duration: spool.transitDuration,
      isGulfCrossing,
    };
    this.player.vx = 0;
    this.player.vy = 0;
    this.player.order = { type: 'IDLE' };
    this.pushEvent(
      'info',
      `Lightspeed engaged → ${targetStar.name} (${distanceLY.toFixed(1)} LY · ETA ${formatEta(spool.transitDuration)}).`,
    );
  }

  private completeTransitArrival(): void {
    const transit = this.player.jumpTransit;
    if (!transit) return;
    const targetStar = this.stars.get(transit.targetSystemId);
    this.player.jumpTransit = null;
    if (!targetStar) return;

    this.activeSystem = hydrateStarSystem(targetStar, this.deltas.get(targetStar.id));
    // Enter system on outer arrival ring facing inward
    const entryAngle = Math.atan2(transit.fromY - targetStar.y, transit.fromX - targetStar.x);
    this.player.x = Math.cos(entryAngle) * 430;
    this.player.y = Math.sin(entryAngle) * 430;
    this.player.vx = -Math.cos(entryAngle) * 65;
    this.player.vy = -Math.sin(entryAngle) * 65;
    this.player.angle = entryAngle + Math.PI;
    this.player.emergenceFlash = 1.0;
    this.player.selectedTargetId =
      this.activeSystem.stations[0]?.id ??
      this.activeSystem.derelicts[0]?.id ??
      this.activeSystem.asteroids[0]?.id ??
      null;

    if (transit.isGulfCrossing) {
      this.statsTracker.gulfsCrossed += 1;
      if (targetStar.security !== 'CORE') {
        this.milestonesFlags.crossedVoidGulf = true;
      }
      this.pushEvent('success', `Void Gulf crossed! Arrived in ${targetStar.name} (${targetStar.clusterName}).`);
    } else {
      this.pushEvent('info', `Arrived in ${targetStar.name}.`);
    }

    const stats = this.getComputedStats();
    if (targetStar.hazardLevel > stats.hazardRating) {
      this.pushEvent(
        'danger',
        `HAZARD ALERT: ${targetStar.hazardType.replace('_', ' ')} Tier ${targetStar.hazardLevel} exceeds shield rating (${stats.hazardRating})!`,
      );
    }
  }

  private undock(): void {
    if (!this.player.dockedStationId) return;
    const station = this.activeSystem.stations.find((s) => s.id === this.player.dockedStationId);
    this.player.dockedStationId = null;
    if (station) {
      this.player.x = station.x + station.dockRadius + 24;
      this.player.y = station.y + 18;
      this.player.vx = 55;
      this.player.vy = 10;
      this.player.angle = 0.18;
    }
    this.pushEvent('info', 'Undocked from Cradle Exchange.');
  }

  private sellCargo(resourceId?: ResourceId): void {
    if (!this.player.dockedStationId) {
      this.pushEvent('warn', 'Dock at Cradle Exchange to sell cargo.');
      return;
    }
    const keys: ResourceId[] = resourceId
      ? [resourceId]
      : (Object.keys(this.player.cargo) as ResourceId[]);
    let totalEarned = 0;
    let soldFrontier = false;

    for (const id of keys) {
      const qty = this.player.cargo[id] ?? 0;
      if (qty <= 0) continue;
      const value = qty * RESOURCES[id].basePrice;
      totalEarned += value;
      if (RESOURCES[id].tier >= 2) soldFrontier = true;
      delete this.player.cargo[id];
    }

    if (totalEarned > 0) {
      this.player.credits += totalEarned;
      this.statsTracker.totalCreditsEarned += totalEarned;
      this.milestonesFlags.minedAndSold = true;
      if (soldFrontier) this.milestonesFlags.returnedFrontierLoot = true;
      this.pushEvent('success', `Sold cargo for +${totalEarned.toLocaleString()} cr.`);
    }
  }

  private refineDeuterium(units: number): void {
    const available = this.player.cargo.deuterium ?? 0;
    if (available <= 0) {
      this.pushEvent('warn', 'No Deuterium Ice in cargo to refine into jump fuel.');
      return;
    }
    const stats = this.getComputedStats();
    const missingFuel = stats.maxFuel - this.player.fuel;
    if (missingFuel < 1) {
      this.pushEvent('info', 'Fuel tanks already at 100%.');
      return;
    }
    const toUse = Math.min(available, Math.max(1, units));
    const added = Math.min(missingFuel, toUse * DEUTERIUM_FUEL_YIELD);
    this.player.cargo.deuterium = available - toUse;
    if (this.player.cargo.deuterium <= 0) delete this.player.cargo.deuterium;
    this.player.fuel += added;
    this.pushEvent('success', `Synthesized ${toUse} Deuterium Ice → +${Math.round(added)} jump fuel.`);
  }

  private refuelAtStation(): void {
    if (!this.player.dockedStationId) return;
    const stats = this.getComputedStats();
    const needed = Math.max(0, stats.maxFuel - this.player.fuel);
    if (needed < 0.5) return;
    const cost = Math.ceil(needed * FUEL_PRICE_PER_UNIT);
    if (this.player.credits < cost) {
      const affordableFuel = Math.floor(this.player.credits / FUEL_PRICE_PER_UNIT);
      if (affordableFuel <= 0) {
        this.pushEvent('warn', 'Insufficient credits to refuel.');
        return;
      }
      this.player.credits -= Math.ceil(affordableFuel * FUEL_PRICE_PER_UNIT);
      this.player.fuel += affordableFuel;
      this.pushEvent('info', `Partially refueled +${affordableFuel} units.`);
      return;
    }
    this.player.credits -= cost;
    this.player.fuel = stats.maxFuel;
    this.pushEvent('success', `Refueled to 100% (-${cost} cr).`);
  }

  private repairAtStation(): void {
    if (!this.player.dockedStationId) return;
    const stats = this.getComputedStats();
    const missing = Math.max(0, stats.maxHull - this.player.hull);
    if (missing < 0.5) return;
    const cost = Math.ceil(missing * REPAIR_PRICE_PER_HP);
    if (this.player.credits < cost) {
      this.pushEvent('warn', `Need ${cost} cr for full hull repair.`);
      return;
    }
    this.player.credits -= cost;
    this.player.hull = stats.maxHull;
    this.pushEvent('success', `Hull integrity restored to 100% (-${cost} cr).`);
  }

  private buyModule(moduleId: string): void {
    if (!this.player.dockedStationId) {
      this.pushEvent('warn', 'Dock at Cradle Exchange to purchase modules.');
      return;
    }
    const mod = MODULES[moduleId];
    if (!mod) return;
    if (this.player.ownedModules.includes(moduleId)) {
      this.equipModule(moduleId);
      return;
    }
    if (this.player.credits < mod.cost) {
      this.pushEvent('warn', `Need ${mod.cost.toLocaleString()} cr for ${mod.name}.`);
      return;
    }
    this.player.credits -= mod.cost;
    this.player.ownedModules.push(moduleId);
    this.equipModule(moduleId);
    if (mod.tier >= 2) this.milestonesFlags.upgradedShip = true;
    this.pushEvent('success', `Purchased & fitted ${mod.name} (-${mod.cost.toLocaleString()} cr).`);
  }

  private equipModule(moduleId: string): void {
    if (!this.player.dockedStationId) return;
    const mod = MODULES[moduleId];
    if (!mod || !this.player.ownedModules.includes(moduleId)) return;
    this.player.equipped[mod.slot] = moduleId;
    const stats = this.getComputedStats();
    this.player.shield = Math.min(stats.maxShield, Math.max(this.player.shield, stats.maxShield));
    this.player.fuel = Math.min(this.player.fuel, stats.maxFuel);
  }

  private buyHull(hullId: PlayerState['hullId']): void {
    if (!this.player.dockedStationId) return;
    const hull = HULLS[hullId];
    if (!hull) return;
    if (this.player.ownedHulls.includes(hullId)) {
      this.equipHull(hullId);
      return;
    }
    if (this.player.credits < hull.cost) {
      this.pushEvent('warn', `Need ${hull.cost.toLocaleString()} cr for ${hull.name} chassis.`);
      return;
    }
    this.player.credits -= hull.cost;
    this.player.ownedHulls.push(hullId);
    this.equipHull(hullId);
    this.milestonesFlags.upgradedShip = true;
    this.pushEvent('success', `Commissioned ${hull.name} (${hull.role}) for -${hull.cost.toLocaleString()} cr!`);
  }

  private equipHull(hullId: PlayerState['hullId']): void {
    if (!this.player.dockedStationId) return;
    if (!this.player.ownedHulls.includes(hullId)) return;
    if (this.getCargoUsed() > HULLS[hullId].cargoCapacity) {
      this.pushEvent('warn', `Sell cargo first: ${HULLS[hullId].name} only holds ${HULLS[hullId].cargoCapacity} m3.`);
      return;
    }
    this.player.hullId = hullId;
    const stats = this.getComputedStats();
    this.player.hull = stats.maxHull;
    this.player.shield = stats.maxShield;
  }

  private buyInsurance(tierId: InsuranceTierId): void {
    if (!this.player.dockedStationId) return;
    const quote = this.getInsuranceQuote(tierId);
    if (this.player.credits < quote) {
      this.pushEvent('warn', `Need ${quote.toLocaleString()} cr for ${INSURANCE_POLICIES[tierId].name}.`);
      return;
    }
    this.player.credits -= quote;
    this.player.insuranceTier = tierId;
    this.pushEvent(
      'success',
      `Active policy: ${INSURANCE_POLICIES[tierId].name}${quote > 0 ? ` (-${quote.toLocaleString()} cr)` : ''}.`,
    );
  }

  private checkFrontierReturnMilestone(): void {
    for (const [id, qty] of Object.entries(this.player.cargo)) {
      if ((qty ?? 0) > 0 && RESOURCES[id as ResourceId].tier >= 2) {
        this.milestonesFlags.returnedFrontierLoot = true;
      }
    }
  }

  private persistCurrentSystemDelta(): void {
    const star = this.activeSystem.star;
    const existing = this.deltas.get(star.id) ?? {
      charted: true,
      firstChartedAt: this.simTime,
      asteroidAmounts: {},
      destroyedDroneIds: [],
      salvagedDerelictIds: [],
      wrecks: [],
    };

    // Record current asteroid amounts (including depleted ones by diffing fresh hydration)
    const fresh = hydrateStarSystem(star);
    const currentAstMap = new Map(this.activeSystem.asteroids.map((a) => [a.id, a.amount]));
    for (const baseAst of fresh.asteroids) {
      existing.asteroidAmounts[baseAst.id] = currentAstMap.get(baseAst.id) ?? 0;
    }

    const aliveDrones = new Set(this.activeSystem.drones.map((d) => d.id));
    existing.destroyedDroneIds = fresh.drones.filter((d) => !aliveDrones.has(d.id)).map((d) => d.id);
    existing.salvagedDerelictIds = this.activeSystem.derelicts.filter((d) => d.salvaged).map((d) => d.id);
    existing.wrecks = this.activeSystem.wrecks.map((w) => ({ ...w, cargo: { ...w.cargo } }));

    this.deltas.set(star.id, existing);
  }

  private transferLootToPlayer(loot: Partial<Record<ResourceId, number>>): {
    summary: string;
    relics: number;
  } {
    const stats = this.getComputedStats();
    const parts: string[] = [];
    let relics = 0;

    for (const [key, qty] of Object.entries(loot)) {
      const id = key as ResourceId;
      const available = qty ?? 0;
      if (available <= 0) continue;
      const res = RESOURCES[id];
      const freeVol = stats.cargoCapacity - this.getCargoUsed();
      const canTake = Math.min(available, Math.floor(freeVol / res.volumePerUnit));
      if (canTake > 0) {
        this.player.cargo[id] = (this.player.cargo[id] ?? 0) + canTake;
        loot[id] = available - canTake;
        if ((loot[id] ?? 0) <= 0) delete loot[id];
        parts.push(`+${canTake} ${res.name}`);
        if (id === 'relic') relics += canTake;
      }
    }

    return { summary: parts.join(', '), relics };
  }

  private steerTowards(tx: number, ty: number, stopRadius: number, dt: number, stats: ComputedShipStats): boolean {
    const p = this.player;
    const dx = tx - p.x;
    const dy = ty - p.y;
    const dist = Math.hypot(dx, dy);
    if (dist <= stopRadius) {
      p.vx *= Math.pow(0.08, dt);
      p.vy *= Math.pow(0.08, dt);
      return true;
    }

    const desiredAngle = Math.atan2(dy, dx);
    p.angle = normalizeAngle(p.angle + normalizeAngle(desiredAngle - p.angle) * Math.min(1, stats.turnRate * dt));

    const desiredSpeed = Math.min(stats.maxSpeed, Math.max(40, dist * 1.4));
    const dvx = (dx / dist) * desiredSpeed;
    const dvy = (dy / dist) * desiredSpeed;
    p.vx += (dvx - p.vx) * Math.min(1, 3.4 * dt);
    p.vy += (dvy - p.vy) * Math.min(1, 3.4 * dt);
    return false;
  }

  private steerHoldRange(tx: number, ty: number, desiredRange: number, dt: number, stats: ComputedShipStats): void {
    const p = this.player;
    const dx = tx - p.x;
    const dy = ty - p.y;
    const dist = Math.max(1, Math.hypot(dx, dy));
    const ux = dx / dist;
    const uy = dy / dist;

    // Keep nose smoothly locked onto target for crisp gunnery
    const faceAngle = Math.atan2(dy, dx);
    p.angle = normalizeAngle(p.angle + normalizeAngle(faceAngle - p.angle) * Math.min(1, stats.turnRate * 1.4 * dt));

    let dvx = 0;
    let dvy = 0;
    if (dist > desiredRange + 24) {
      const closeSpeed = Math.min(stats.maxSpeed, Math.max(55, (dist - desiredRange) * 2.2));
      dvx = ux * closeSpeed;
      dvy = uy * closeSpeed;
    } else if (dist < desiredRange - 28) {
      const backSpeed = Math.min(stats.maxSpeed * 0.55, Math.max(35, (desiredRange - dist) * 1.6));
      dvx = -ux * backSpeed;
      dvy = -uy * backSpeed;
    }

    p.vx += (dvx - p.vx) * Math.min(1, 4.5 * dt);
    p.vy += (dvy - p.vy) * Math.min(1, 4.5 * dt);
  }

  private steerOrbit(tx: number, ty: number, orbitRadius: number, dt: number, stats: ComputedShipStats): void {
    const p = this.player;
    const dx = tx - p.x;
    const dy = ty - p.y;
    const dist = Math.max(1, Math.hypot(dx, dy));

    // Strong proportional radial pull eliminates wide centrifugal ballooning
    const radialError = Math.max(-1.6, Math.min(1.6, (dist - orbitRadius) / 26));
    const ux = dx / dist;
    const uy = dy / dist;
    const tangentWeight = dist > orbitRadius + 45 ? 0.35 : 0.72;
    const dirX = ux * radialError - uy * tangentWeight;
    const dirY = uy * radialError + ux * tangentWeight;
    const len = Math.hypot(dirX, dirY) || 1;

    // Slow smoothly into tight close-range orbit speed so hull hugs the target closely
    const closeOrbitSpeed = Math.min(stats.maxSpeed * 0.44, Math.max(46, orbitRadius * 1.35));
    const targetSpeed = dist > orbitRadius + 55 ? stats.maxSpeed : closeOrbitSpeed;
    const dvx = (dirX / len) * targetSpeed;
    const dvy = (dirY / len) * targetSpeed;

    p.vx += (dvx - p.vx) * Math.min(1, 5.5 * dt);
    p.vy += (dvy - p.vy) * Math.min(1, 5.5 * dt);

    const desiredAngle = Math.atan2(p.vy, p.vx);
    p.angle = normalizeAngle(p.angle + normalizeAngle(desiredAngle - p.angle) * Math.min(1, stats.turnRate * 1.3 * dt));
  }

  private findEntityPosition(targetId: string): { x: number; y: number } | null {
    const s = this.activeSystem;
    const ast = s.asteroids.find((a) => a.id === targetId);
    if (ast) return ast;
    const st = s.stations.find((x) => x.id === targetId);
    if (st) return st;
    const dr = s.drones.find((x) => x.id === targetId);
    if (dr) return dr;
    const der = s.derelicts.find((x) => x.id === targetId);
    if (der) return der;
    const wr = s.wrecks.find((x) => x.id === targetId);
    if (wr) return wr;
    const pl = s.planets.find((x) => x.id === targetId);
    if (pl) {
      return {
        x: Math.cos(pl.orbitAngle) * pl.orbitRadius,
        y: Math.sin(pl.orbitAngle) * pl.orbitRadius,
      };
    }
    return null;
  }

  private pushEvent(severity: TelemetryEvent['severity'], message: string): void {
    this.events.unshift({
      id: this.nextEventId++,
      time: this.simTime,
      severity,
      message,
    });
    if (this.events.length > 24) this.events.length = 24;
  }

  getMilestones(): MilestoneItem[] {
    return [
      { id: 'm1', label: 'Mine Core ore & sell at Cradle Exchange', done: this.milestonesFlags.minedAndSold },
      { id: 'm2', label: 'Upgrade Jump Drive, Scanner, or Shield', done: this.milestonesFlags.upgradedShip },
      { id: 'm3', label: 'Run Deep-Space Ping to chart an Outer Cluster', done: this.milestonesFlags.scannedOuterCluster },
      { id: 'm4', label: 'Cross the Void Gulf into Frontier space', done: this.milestonesFlags.crossedVoidGulf },
      { id: 'm5', label: 'Return Frontier exotics or Relics to Cradle', done: this.milestonesFlags.returnedFrontierLoot },
    ];
  }

  getSnapshot(): SimStateSnapshot {
    const chartedSystemIds = new Set<string>();
    for (const [id, delta] of this.deltas.entries()) {
      if (delta.charted) chartedSystemIds.add(id);
    }

    const activeMiningEstimate =
      this.player.order.type === 'MINE' ? this.getMiningEstimate(this.player.order.targetId) : null;

    return {
      worldSeed: this.worldSeed,
      simTime: this.simTime,
      timeScale: this.timeScale,
      paused: this.paused,
      currentSystemId: this.activeSystem.star.id,
      activeSystem: this.activeSystem,
      player: this.player,
      stats: this.getComputedStats(),
      cargoUsed: this.getCargoUsed(),
      activeMiningEstimate,
      knownStars: Array.from(this.stars.values()),
      chartedSystemIds,
      clusters: this.clusters,
      scanPulse: this.scanPulse,
      events: this.events,
      milestones: this.getMilestones(),
      statsTracker: { ...this.statsTracker },
    };
  }

  exportSaveData(): string {
    this.persistCurrentSystemDelta();
    const deltasObj: Record<string, SystemDelta> = {};
    for (const [id, d] of this.deltas.entries()) {
      deltasObj[id] = d;
    }
    return JSON.stringify({
      version: 1,
      savedAtMs: Date.now(),
      worldSeed: this.worldSeed,
      simTime: this.simTime,
      currentSystemId: this.activeSystem.star.id,
      player: {
        ...this.player,
        manualThrust: { x: 0, y: 0 },
        jumpSpool: null,
      },
      deltas: deltasObj,
      statsTracker: this.statsTracker,
      milestonesFlags: this.milestonesFlags,
    });
  }

  static fromSaveData(raw: string): VoidwrightSim | null {
    try {
      const data = JSON.parse(raw) as {
        version?: number;
        savedAtMs?: number;
        worldSeed?: number;
        simTime?: number;
        currentSystemId?: string;
        player?: PlayerState;
        deltas?: Record<string, SystemDelta>;
        statsTracker?: VoidwrightSim['statsTracker'];
        milestonesFlags?: VoidwrightSim['milestonesFlags'];
      };
      if (data.version !== 1 || typeof data.worldSeed !== 'number' || !data.player) return null;

      const sim = new VoidwrightSim(data.worldSeed);
      sim.simTime = typeof data.simTime === 'number' ? data.simTime : 0;

      if (data.deltas && typeof data.deltas === 'object') {
        sim.deltas.clear();
        for (const [id, delta] of Object.entries(data.deltas)) {
          sim.deltas.set(id, delta);
        }
      }

      const targetStar =
        sim.stars.get(data.currentSystemId ?? CORE_HOME_SYSTEM_ID) ?? sim.stars.get(CORE_HOME_SYSTEM_ID)!;
      sim.activeSystem = hydrateStarSystem(targetStar, sim.deltas.get(targetStar.id));
      sim.player = {
        ...sim.player,
        ...data.player,
        manualThrust: { x: 0, y: 0 },
        jumpSpool: null,
        emergenceFlash: 0,
      };
      if (data.statsTracker) sim.statsTracker = { ...sim.statsTracker, ...data.statsTracker };
      if (data.milestonesFlags) sim.milestonesFlags = { ...sim.milestonesFlags, ...data.milestonesFlags };

      // Catch up lightspeed jump transit if app was closed or backgrounded mid-jump
      if (sim.player.jumpTransit && typeof data.savedAtMs === 'number') {
        const awaySec = Math.max(0, Math.min(3600, (Date.now() - data.savedAtMs) / 1000));
        sim.player.jumpTransit.elapsed += awaySec;
        if (sim.player.jumpTransit.elapsed >= sim.player.jumpTransit.duration) {
          sim.completeTransitArrival();
        }
      }

      sim.pushEvent('info', `Session restored in ${sim.activeSystem.star.name}.`);
      return sim;
    } catch {
      return null;
    }
  }
}
