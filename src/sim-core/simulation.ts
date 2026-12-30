import {
  DEUTERIUM_FUEL_YIELD,
  FUEL_PRICE_PER_UNIT,
  HULLS,
  INSURANCE_POLICIES,
  MODULES,
  REPAIR_PRICE_PER_HP,
  isMade,
  RESOURCE_IDS,
  RESOURCE_LIST,
  TRADED_IDS,
  RESOURCES,
} from './catalog';
import {
  clampMarketMultiplier,
  createMarketMultipliers,
  computeRelayLinks,
  isRelayLinked,
  type RelayEnd,
  getAutomatedShipVisibleSystemId,
  getMarketQuotes,
  getOrCreateMarket,
  getStorageUsed,
  hasSystemMarket,
  isRecalled,
  isResourceMineableInSystem,
  isSystemInRelayNetwork,
  nudgeMarketTowardColonyDemand,
  recallFleetShip,
  rerouteFleetShip,
  stepActiveSystemDefenses,
  stepActiveSystemFleet,
  stepEmpireMacro,
} from './empire';
import {
  fillWarehouse,
  getFleetLimit,
  getReserve,
  pricePurchase,
  priceSale,
  takeFromWarehouse,
  takeGoods,
  type Reserves,
  type UpkeepState,
  type Warehouses,
} from './exchange';
import {
  canResizeStructureStorage,
  computeGridUpgradeDeltaCost,
  computeStructureSalvageRefund,
  validateModularGrid,
} from './modular';
import {
  FLEET_SHIP_DEFS,
  GRID_TILES,
  getOutpostDeployCost,
  getColonyLimit,
  getOutpostUpgradeCost,
  getSettlementCost,
  getOutpostUpgradeMaxLevel,
  FLEET_RESEARCH,
  RESEARCH_TREE,
  STRUCTURE_DOCK_RADIUS,
} from './phase1-catalog';
import {
  assessJumpCore,
  computeCargoUsed,
  computeShipStats,
  estimateMiningFromSnapshot,
  formatEta,
  isInsuredAt,
  insurancePayout,
  quoteInsurance,
  quoteInsuranceFromSnapshot,
  fillRelay,
  relayLeg,
} from './queries';
import { landmarkSpot, LANDMARKS, type Landmarks, landmarksOf, type LandmarkState, relayGoods, traderName, traderOffers } from './landmarks';
import { asleep, nestBoss, nestLaunch, type NestPlace, nestSite, nestWave, newNest } from './nests';
import { ambushers, boardJobs, boardMs, convoyDps, convoyWave, ENCOUNTERS, newCall } from './encounters';
import { RULES } from './rules';
import type {
  Bounty,
  BountyBoard,
  DistressCall,
  HiveNest,
  LandmarkKind,
  LandmarkView,
  TraderOffer,
  ActiveSystemState,
  AutomatedShip,
  AutomatedShipRole,
  ClusterSummary,
  ComputedShipStats,
  DroneEntity,
  ProjectileEntity,
  WeaponType,
  GridTileType,
  InsuranceTierId,
  JumpAssessment,
  JumpTransitState,
  RelayFuelSource,
  RelayStop,
  LocalMarketState,
  MilestoneItem,
  MiningEstimate,
  ModularStructure,
  OutpostState,
  PlanetBody,
  OutpostUpgradeTrack,
  PlayerState,
  ResearchId,
  HullId,
  ProductionJob,
  RecipeDef,
  ResearchJob,
  ResearchMultiplier,
  TuningSlot,
  ResourceId,
  ScanPulseEffect,
  SimCommand,
  SimStateSnapshot,
  StarSystemDef,
  SystemDelta,
  TelemetryEvent,
  WreckEntity,
} from './types';
import { generateGalaxy, MAP_VERSION, starList, starsNear } from './galaxy';
import { planJob, RECIPES, stepJobs } from './production';
import { catchUpBelts, CORE_HOME_SYSTEM_ID, hydrateStarSystem, countRelics, REFILL_SEC, replenishBelt, systemScale } from './universe';

import {
  answerColonyEvent,
  checkSettlementHex,
  currentSites,
  getEventChoice,
  groundBonus,
  haulVolume,
  moveRover,
  newOutpostGround,
  newRecord,
  planetInfo,
  playVault,
  refreshRecord,
  resolveSite,
  scheduleColonyEvent,
  startExpedition,
  survey,
  surfaceView,
  type Expedition,
  type Ground,
  type GroundResult,
  type PlanetRecord,
  type SurfaceView,
  type SurveyFocus,
} from './expedition';
import { countLabs, holdSize, researchBonus, researchEffect, researchGoods, stepResearch, TUNINGS, upgradeResearch } from './research';
import { damageDrone, DRONE_TYPES, DRONES, type DroneVariant, huntVelocity, MINES } from './drones';
import { createProfile, createSurface, PLANET_RULES, planetSeed, type PlanetProfile, type PlanetSurface } from './planets';
import { hashString } from './prng';

export { computeJumpDurationSec, formatEta } from './queries';

const TRANSIT_ALLOWED_COMMANDS: ReadonlySet<SimCommand['type']> = new Set([
  'SET_TIME_SCALE',
  'TOGGLE_PAUSE',
  'CANCEL_JUMP',
  'REFINE_DEUTERIUM',
  'SELECT_TARGET',
  'QUEUE_RESEARCH',
  'CANCEL_RESEARCH',
  'STUDY_RELIC',
  'UPGRADE_OUTPOST',
  'RESOLVE_COLONY_EVENT',
  'REASSIGN_FLEET_SHIP',
  'RECALL_FLEET_SHIP',
]);

const STARTER_EQUIPPED: Readonly<PlayerState['equipped']> = {
  drive: 'drive_t1',
  tank: 'tank_t1',
  scanner: 'scanner_t1',
  shield: 'shield_t1',
  mining: 'mining_t1',
  weapon: 'weapon_t1',
};

const nextCallWait = () => ENCOUNTERS.distress.waitSec * (0.75 + Math.random() * 0.5);

function normalizeAngle(a: number): number {
  let out = a;
  while (out > Math.PI) out -= Math.PI * 2;
  while (out < -Math.PI) out += Math.PI * 2;
  return out;
}

function extractTrailingNumber(id: string): number {
  const m = /-(\d+)$/.exec(id);
  return m ? Number(m[1]) : 0;
}

function droneHitRadius(drone: DroneEntity): number {
  return DRONE_TYPES[drone.variant].radius;
}

function shotSpeed(type: WeaponType): number {
  return (RULES.combat.shotSpeed as Record<string, number>)[type];
}

/** Turns a missile towards the nearest drone ahead of it. */
function steerMissile(proj: ProjectileEntity, drones: readonly DroneEntity[], dt: number): void {
  const r = RULES.combat.missile;
  let best = r.seekRange;
  let want: number | null = null;
  for (const drone of drones) {
    const dx = drone.x - proj.x;
    const dy = drone.y - proj.y;
    const d = Math.hypot(dx, dy);
    if (d <= best && dx * proj.vx + dy * proj.vy > 0) {
      best = d;
      want = Math.atan2(dy, dx);
    }
  }
  if (want === null) return;
  const speed = Math.hypot(proj.vx, proj.vy);
  const angle = Math.atan2(proj.vy, proj.vx);
  const turned = angle + Math.max(-r.turnRate * dt, Math.min(r.turnRate * dt, normalizeAngle(want - angle)));
  proj.vx = Math.cos(turned) * speed;
  proj.vy = Math.sin(turned) * speed;
}

/** How close a point is to the line from a to b, so that a fast shot cannot step over its target. */
function segmentDistance(ax: number, ay: number, bx: number, by: number, px: number, py: number): number {
  const dx = bx - ax;
  const dy = by - ay;
  const len2 = dx * dx + dy * dy;
  const t = len2 > 0 ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / len2)) : 0;
  return Math.hypot(ax + dx * t - px, ay + dy * t - py);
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

/** Whether a save was made on another version of the galaxy map, where its systems have moved or gone. */
export function isOldMapSave(raw: string): boolean {
  try {
    const data = JSON.parse(raw) as { version?: number; mapVersion?: number } | null;
    return Boolean(data?.version) && (data!.mapVersion ?? 1) !== MAP_VERSION;
  } catch {
    return false;
  }
}

function newTransit(from: StarSystemDef, to: StarSystemDef, duration: number, isRelayJump: boolean, stops?: RelayStop[]): JumpTransitState {
  return {
    fromSystemId: from.id,
    fromSystemName: from.name,
    fromX: from.x,
    fromY: from.y,
    targetSystemId: to.id,
    targetSystemName: to.name,
    targetClusterName: to.clusterName,
    targetX: to.x,
    targetY: to.y,
    distanceLY: Math.hypot(to.x - from.x, to.y - from.y),
    elapsed: 0,
    duration,
    isGulfCrossing: from.clusterId !== to.clusterId,
    isRelayJump,
    ...(stops?.length && { stops }),
  };
}

export class VoidwrightSim {
  readonly worldSeed: number;
  private stars: ReadonlyMap<string, StarSystemDef>;
  /** The same list for the whole game, so that the client can find systems in it quickly. */
  private starList: StarSystemDef[];
  private clusters: ClusterSummary[];
  private deltas: Map<string, SystemDelta> = new Map();
  private outposts: OutpostState[] = [];
  private structures: ModularStructure[] = [];
  private fleetShips: AutomatedShip[] = [];
  private markets: Map<string, LocalMarketState> = new Map();
  private warehouses: Warehouses = {};
  private reserves: Reserves = {};
  private exchangeAllowance = RULES.market.allowanceMax;
  private upkeep: UpkeepState = { accum: 0, unpaid: false };
  private unlockedResearch: ResearchId[] = [];
  private researchQueue: ResearchJob[] = [];
  private jobs: ProductionJob[] = [];
  private activeSystem: ActiveSystemState;
  private player: PlayerState;
  private simTime = 0;
  private replenishAccum = 0;
  private timeScale = 1;
  private paused = false;
  private scanPulse: ScanPulseEffect | null = null;
  private events: TelemetryEvent[] = [];
  private eventCooldowns: Map<string, number> = new Map();
  private nextEventId = 1;
  private nextProjectileId = 1;
  private nextWreckId = 1;
  private nextOutpostId = 1;
  private nextStructureId = 1;
  private nextFleetShipId = 1;

  private planetRecords: Record<string, PlanetRecord> = {};
  private expedition: Expedition | null = null;
  private calls: DistressCall[] = [];
  /** Seconds outside the Core until a distress call goes out nearby. */
  private callWait = nextCallWait();
  private callAccum = 0;
  private nextVisitId = 1;
  /** One in each slot. `nest` is null while it is beaten and not back yet. */
  private nests: { place: NestPlace; nest: HiveNest | null; empty: number; launchIn: number }[] = [];
  private foundNests = new Set<string>();
  /** What has been done to landmarks. `sold` counts the swaps of each offer on `day`. */
  private landmarkState: LandmarkState = { relays: {}, day: 0, sold: {} };
  private bounties: { day: number; kills: number[] } = { day: -1, kills: [] };
  private viewedPlanetId: string | null = null;
  private surfaceCache: { key: string; view: SurfaceView } | null = null;
  private planetCache = new Map<string, { star: StarSystemDef; planet: PlanetBody; profile: PlanetProfile; surface: PlanetSurface }>();

  /** The clock that decides when sites on planets move. */
  static now: () => number = Date.now;

  private statsTracker = {
    systemsCharted: 0,
    gulfsCrossed: 0,
    dronesDestroyed: 0,
    relicsRecovered: 0,
    totalCreditsEarned: 0,
    oreMined: 0,
  };

  private milestonesFlags = {
    minedAndSold: false,
    upgradedShip: false,
    scannedOuterCluster: false,
    crossedVoidGulf: false,
    returnedFrontierLoot: false,
    researchedBlueprint: false,
    deployedOutpost: false,
    builtStructure: false,
    builtJumpRelay: false,
    commissionedFleet: false,
    evolvedColony: false,
  };

  constructor(worldSeed = 42077) {
    this.worldSeed = worldSeed;
    const generated = generateGalaxy(worldSeed);
    this.stars = generated.stars;
    this.starList = starList(generated);
    this.clusters = generated.clusters;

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
    this.placeNests([]);

    const station = this.activeSystem.stations[0];
    this.player = {
      x: station ? station.x + 115 : 220,
      y: station ? station.y + 45 : 0,
      vx: 0,
      vy: 0,
      angle: 0,
      hullId: 'vesper',
      ownedHulls: ['vesper'],
      equipped: { ...STARTER_EQUIPPED },
      ownedModules: Object.values(STARTER_EQUIPPED),
      tuning: {},
      hull: HULLS.vesper.maxHull,
      shield: MODULES.shield_t1.shieldMax!,
      fuel: MODULES.tank_t1.fuelCapacity!,
      credits: RULES.player.starterCredits,
      cargo: {},
      order: { type: 'IDLE' },
      manualThrust: { x: 0, y: 0 },
      dockedStationId: null,
      selectedTargetId: this.activeSystem.asteroids[0]?.id ?? null,
      weaponCooldown: 0,
      aim: null,
      weaponHeat: 0,
      overheated: false,
      coolDelay: 0,
      lanceFocus: 0,
      missiles: 0,
      hitDelay: 0,
      miningRemainder: 0,
      insuranceTier: 'none',
      insuredFor: 0,
      claimWaitSec: 0,
      jumpSpool: null,
      jumpTransit: null,
      emergenceFlash: 0,
      hazardDamageRate: 0,
      ambushSystemId: '',
      ambushRisk: 0,
      ambushIn: 0,
    };

    this.pushEvent('info', 'Voidwright telemetry online in Cradle Prime. Mine ore or dock at Cradle Exchange.');
  }

  getComputedStats(): ComputedShipStats {
    return computeShipStats(this.player, this.unlockedResearch);
  }

  getCargoUsed(): number {
    return computeCargoUsed(this.player.cargo);
  }

  getMiningEstimate(asteroidId: string): MiningEstimate | null {
    return estimateMiningFromSnapshot(
      {
        activeSystem: this.activeSystem,
        player: this.player,
        unlockedResearch: this.unlockedResearch,
        stats: this.getComputedStats(),
        cargoUsed: this.getCargoUsed(),
      },
      asteroidId,
    );
  }

  getInsuranceQuote(tierId: InsuranceTierId): number {
    return quoteInsuranceFromSnapshot(
      {
        player: this.player,
        unlockedResearch: this.unlockedResearch,
        stats: this.getComputedStats(),
      },
      tierId,
    );
  }

  getJumpAssessment(targetSystemId: string): JumpAssessment {
    return assessJumpCore({
      currentStar: this.activeSystem.star,
      targetStar: this.stars.get(targetSystemId),
      player: this.player,
      stats: this.getComputedStats(),
      charted: this.isCharted(targetSystemId),
      structures: [],
      relayLinks: computeRelayLinks(this.relayEnds(), this.stars),
      atBlackHole: this.landmarks.sites.get(this.activeSystem.star.id) === 'black_hole',
    });
  }

  private get landmarks(): Landmarks {
    return landmarksOf(this.worldSeed);
  }

  /** Everything that links relays: the player's own, and repaired Precursor ones. */
  private relayEnds(): RelayEnd[] {
    const repaired = this.repairedRelays().map((systemId) => ({ systemId, hasJumpRelay: true, relayRangeLY: LANDMARKS.relay.rangeLY }));
    return [...this.structures, ...repaired];
  }

  private repairedRelays(): string[] {
    return Object.keys(this.landmarkState.relays).filter((id) => this.landmarkState.relays[id].done).sort();
  }

  isCharted(systemId: string): boolean {
    return this.deltas.get(systemId)?.charted ?? false;
  }

  private getDockedCapabilities(): {
    docked: boolean;
    name: string;
    hasMarket: boolean;
    hasShipyard: boolean;
    dockRadius: number;
  } {
    const id = this.player.dockedStationId;
    if (!id) return { docked: false, name: '', hasMarket: false, hasShipyard: false, dockRadius: 0 };
    const core = this.activeSystem.stations.find((s) => s.id === id);
    if (core) {
      return { docked: true, name: core.name, hasMarket: true, hasShipyard: true, dockRadius: core.dockRadius };
    }
    const st = this.structures.find((s) => s.id === id && s.systemId === this.activeSystem.star.id);
    if (st) {
      return {
        docked: true,
        name: st.name,
        hasMarket: st.hasMarket,
        hasShipyard: st.hasShipyard,
        dockRadius: STRUCTURE_DOCK_RADIUS,
      };
    }
    return { docked: false, name: '', hasMarket: false, hasShipyard: false, dockRadius: 0 };
  }

  private canAffordPooledResources(
    cost: Partial<Record<ResourceId, number>>,
    allowLocalDepots: boolean,
  ): { ok: boolean; missing: string[] } {
    const missing: string[] = [];
    const sysId = this.activeSystem.star.id;

    for (const [k, rawReq] of Object.entries(cost)) {
      const rid = k as ResourceId;
      const req = rawReq ?? 0;
      if (req <= 0) continue;
      let have = this.player.cargo[rid] ?? 0;
      if (allowLocalDepots) {
        have += this.warehouses[sysId]?.[rid] ?? 0;
        for (const op of this.outposts) {
          if (op.systemId === sysId) have += op.storage[rid] ?? 0;
        }
        for (const st of this.structures) {
          if (st.systemId === sysId) have += st.storage[rid] ?? 0;
        }
      }
      if (have < req) {
        missing.push(`${req - have} ${RESOURCES[rid].shortName}`);
      }
    }
    return { ok: missing.length === 0, missing };
  }

  private consumePooledResources(
    cost: Partial<Record<ResourceId, number>>,
    allowLocalDepots: boolean,
  ): void {
    const sysId = this.activeSystem.star.id;

    for (const [k, rawReq] of Object.entries(cost)) {
      const rid = k as ResourceId;
      let rem = rawReq ?? 0;
      if (rem <= 0) continue;

      const fromCargo = Math.min(rem, this.player.cargo[rid] ?? 0);
      if (fromCargo > 0) {
        this.player.cargo[rid] = (this.player.cargo[rid] ?? 0) - fromCargo;
        if ((this.player.cargo[rid] ?? 0) <= 0) delete this.player.cargo[rid];
        rem -= fromCargo;
      }
      if (!allowLocalDepots || rem <= 0) continue;

      const fromWarehouse = Math.min(rem, this.warehouses[sysId]?.[rid] ?? 0);
      if (fromWarehouse > 0) {
        takeFromWarehouse(this.warehouses, sysId, rid, fromWarehouse);
        rem -= fromWarehouse;
      }

      for (const op of this.outposts) {
        if (op.systemId !== sysId || rem <= 0) continue;
        const take = Math.min(rem, op.storage[rid] ?? 0);
        if (take > 0) {
          op.storage[rid] = (op.storage[rid] ?? 0) - take;
          if ((op.storage[rid] ?? 0) <= 0) delete op.storage[rid];
          rem -= take;
        }
      }

      for (const st of this.structures) {
        if (st.systemId !== sysId || rem <= 0) continue;
        const take = Math.min(rem, st.storage[rid] ?? 0);
        if (take > 0) {
          st.storage[rid] = (st.storage[rid] ?? 0) - take;
          if ((st.storage[rid] ?? 0) <= 0) delete st.storage[rid];
          rem -= take;
        }
      }
    }
  }

  /**
   * Authoritative command handler. Every client interaction goes through here.
   */
  dispatch(cmd: SimCommand): void {
    if (this.player.jumpTransit && !TRANSIT_ALLOWED_COMMANDS.has(cmd.type)) {
      return;
    }

    switch (cmd.type) {
      case 'SELECT_TARGET':
        this.player.selectedTargetId = cmd.targetId;
        break;

      case 'MOVE_TO':
        if (!Number.isFinite(cmd.x) || !Number.isFinite(cmd.y)) return;
        if (this.player.dockedStationId) this.undock();
        this.player.jumpSpool = null;
        this.player.order = { type: 'MOVE_TO', x: cmd.x, y: cmd.y };
        break;

      case 'ORBIT': {
        if (this.player.dockedStationId) this.undock();
        this.player.jumpSpool = null;
        this.player.selectedTargetId = cmd.targetId;
        const radius =
          cmd.radius !== undefined && Number.isFinite(cmd.radius)
            ? Math.max(20, Math.min(2000, cmd.radius))
            : 62;
        this.player.order = { type: 'ORBIT', targetId: cmd.targetId, radius };
        break;
      }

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
        if (!Number.isFinite(cmd.x) || !Number.isFinite(cmd.y)) return;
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

      case 'AIM':
        if (cmd.angle !== null && !Number.isFinite(cmd.angle)) return;
        this.player.aim =
          cmd.angle === null || this.player.dockedStationId ? null : { angle: normalizeAngle(cmd.angle % (Math.PI * 2)), firing: cmd.firing };
        break;

      case 'WAKE_NEST':
        this.wakeNest();
        break;
      case 'REPAIR_RELAY':
        this.repairRelay();
        break;
      case 'TRADER_FUEL':
        this.traderService('fuel');
        break;
      case 'TRADER_REPAIR':
        this.traderService('hull');
        break;
      case 'TRADER_SWAP':
        this.traderSwap(cmd.offer, cmd.give, cmd.get);
        break;

      case 'SCAN_DEEP_SPACE':
        this.runDeepSpaceScan();
        break;

      case 'JUMP_SYSTEM':
        if (cmd.via?.length || cmd.fuelFrom) this.startRelayRoad([...(cmd.via ?? []), cmd.targetSystemId], cmd.fuelFrom);
        else this.initiateJump(cmd.targetSystemId);
        break;

      case 'CANCEL_JUMP':
        if (this.player.jumpSpool) {
          this.player.jumpSpool = null;
          this.pushEvent('info', 'Jump drive spool aborted.');
        } else if (this.player.jumpTransit?.stops?.length) {
          this.player.jumpTransit = { ...this.player.jumpTransit, stops: undefined };
          this.pushEvent('info', `You will come out in ${this.player.jumpTransit.targetSystemName}.`);
        }
        break;

      case 'SELL_CARGO':
        this.sellCargo(cmd.resourceId, cmd.from);
        break;

      case 'DEPOSIT_GOODS':
      case 'WITHDRAW_GOODS':
        this.moveWarehouseGoods(cmd.resourceId, cmd.units, cmd.type === 'DEPOSIT_GOODS');
        break;

      case 'BUY_CARGO':
        this.buyCargo(cmd.resourceId, cmd.units);
        break;

      case 'REFINE_DEUTERIUM': {
        const units = cmd.units ?? 1;
        if (!Number.isFinite(units) || !Number.isInteger(units) || units <= 0) return;
        this.refineDeuterium(units);
        break;
      }

      case 'DUMP_CARGO':
        this.dumpCargo(cmd.resourceId, cmd.units);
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
        if (!INSURANCE_POLICIES[cmd.tierId]) return;
        this.buyInsurance(cmd.tierId);
        break;

      case 'DEPLOY_OUTPOST':
        this.deployOutpost(cmd.planetId);
        break;

      case 'UPGRADE_OUTPOST':
        this.upgradeOutpost(cmd.outpostId, cmd.upgrade);
        break;

      case 'FOUND_SETTLEMENT':
        this.foundSettlement(cmd.outpostId, cmd.hex);
        break;

      case 'RESOLVE_COLONY_EVENT':
        this.resolveColonyEvent(cmd.outpostId, cmd.choice);
        break;

      case 'VIEW_PLANET':
        this.viewedPlanetId = cmd.planetId;
        break;

      case 'SURVEY_PLANET':
        this.surveyPlanet(cmd.planetId, cmd.focus, cmd.sector);
        break;

      case 'START_EXPEDITION':
        this.startExpedition(cmd.planetId, cmd.hex);
        break;

      case 'MOVE_ROVER':
        this.driveRover((g, e) => moveRover(g, e, cmd.hex));
        break;

      case 'RESOLVE_SITE':
        this.driveRover((g, e) => resolveSite(g, e, cmd.choice, this.isVaultOpen(e.planetId)));
        break;

      case 'VAULT_ACTION':
        this.driveRover((g, e) =>
          playVault(g, e, cmd.action, cmd.hex ?? -1, this.isVaultOpen(e.planetId), this.activeSystem.star.security === 'CORE'),
        );
        break;

      case 'END_EXPEDITION':
        this.driveRover((_g, e) =>
          e.hex === e.landing && !e.vault
            ? { ended: 'home' }
            : { ended: 'lost', message: 'The rover is lifted out in a hurry. Its haul stays behind.', severity: 'warn' },
        );
        break;

      case 'COLLECT_OUTPOST':
        this.collectOutpost(cmd.outpostId);
        break;

      case 'REFUEL_AT_OUTPOST':
        this.refuelAtOutpost(cmd.outpostId);
        break;

      case 'BUILD_STRUCTURE':
        this.buildStructure(cmd.name, cmd.grid);
        break;

      case 'UPDATE_STRUCTURE_GRID':
        this.updateStructureGrid(cmd.structureId, cmd.grid);
        break;

      case 'DECOMMISSION_STRUCTURE':
        this.decommissionStructure(cmd.structureId);
        break;

      case 'QUEUE_RESEARCH':
        this.queueResearch(cmd.researchId);
        break;

      case 'CANCEL_RESEARCH':
        this.cancelResearch(cmd.researchId);
        break;

      case 'STUDY_RELIC':
        this.studyRelic();
        break;

      case 'START_JOB':
        this.startJob(cmd.makes, cmd.count, cmd.deep ?? false);
        break;

      case 'CANCEL_JOB':
        this.cancelJob(cmd.jobId);
        break;

      case 'UNPACK_GEAR':
        this.unpackGear(cmd.resourceId);
        break;

      case 'TUNE_SHIP':
        this.tuneShip(cmd.slot, cmd.tuningId);
        break;

      case 'FIELD_REPAIR':
        this.fieldRepair();
        break;

      case 'COMMISSION_FLEET_SHIP':
        this.commissionFleetShip(cmd.role, cmd.homeSystemId, cmd.targetSystemId, cmd.resourceId);
        break;

      case 'REASSIGN_FLEET_SHIP':
        this.reassignFleetShip(cmd.shipId, cmd.homeSystemId, cmd.targetSystemId, cmd.resourceId);
        break;

      case 'DECOMMISSION_FLEET_SHIP':
        this.decommissionFleetShip(cmd.shipId, cmd.take ?? {});
        break;

      case 'RECALL_FLEET_SHIP': {
        const ship = this.fleetShips.find((s) => s.id === cmd.shipId);
        if (!ship) return;
        if (isRecalled(ship)) {
          this.pushEvent('warn', `${ship.name} has been recalled already.`);
          return;
        }
        recallFleetShip(ship, this.stars, this.relayEnds(), this.effect('haulTime'));
        const home = this.stars.get(ship.homeSystemId)!.name;
        this.pushEvent('info', ship.state === 'parked' ? `${ship.name} waits for you at ${home}.` : `${ship.name} is flying home to ${home}.`);
        break;
      }

      case 'SET_TIME_SCALE':
        if (!Number.isFinite(cmd.scale)) return;
        this.timeScale = Math.max(0.5, Math.min(3, cmd.scale));
        break;

      case 'TOGGLE_PAUSE':
        this.paused = !this.paused;
        break;

      default: {
        const _exhaustive: never = cmd;
        return _exhaustive;
      }
    }
  }

  private stepMacro(dt: number, suppressEvents = false): void {
    const m = RULES.market;
    this.exchangeAllowance = Math.min(m.allowanceMax, this.exchangeAllowance + (m.allowancePerHour * dt) / 3600);
    if (!suppressEvents) {
      // Time away is counted once, on loading.
      this.stepResearch(dt);
      this.stepJobs(dt);
    }
    stepEmpireMacro(
      {
        outposts: this.outposts,
        structures: this.structures,
        relays: this.relayEnds(),
        haulTime: this.effect('haulTime'),
        fleetShips: this.fleetShips,
        markets: this.markets,
        stars: this.stars,
        unlockedResearch: this.unlockedResearch,
        warehouses: this.warehouses,
        reserves: this.reserves,
        upkeep: this.upkeep,
        credits: () => this.player.credits,
        payCredits: (amount) => {
          this.player.credits -= amount;
        },
        addPlayerCredits: (amount) => {
          this.player.credits += amount;
          this.statsTracker.totalCreditsEarned += amount;
        },
        pushEvent: (severity, message) => this.pushEvent(severity, message),
        planetOf: (op) => this.planetData(op.planetId)!,
        simTime: this.simTime,
        eventCooldowns: this.eventCooldowns,
        suppressEvents,
      },
      dt,
    );
  }

  /** Now and then a looted deep void derelict elsewhere holds a relic again. */
  private maybeReturnRelic(sec: number, roll: number): void {
    if (roll >= (RULES.map.relicsPerPlayerWeek * sec) / (7 * 24 * 3600)) return;
    const looted: Array<[SystemDelta, string]> = [];
    for (const [id, delta] of this.deltas) {
      if (id === this.activeSystem.star.id || this.stars.get(id)?.security !== 'DEEP_VOID') continue;
      for (const der of delta.salvagedDerelictIds) looted.push([delta, der]);
    }
    if (looted.length === 0) return;
    const [delta, der] = looted[Math.floor(Math.random() * looted.length)];
    delta.salvagedDerelictIds = delta.salvagedDerelictIds.filter((d) => d !== der);
    delta.returnedDerelictIds = [...(delta.returnedDerelictIds ?? []), der];
  }

  /** Destroyed drones come back to other systems in time, without the relics they once guarded. */
  private returnDrones(sec: number, roll: () => number): void {
    const chance = sec / (RULES.map.droneReturnHours * 3600);
    for (const [id, delta] of this.deltas) {
      if (id === this.activeSystem.star.id) continue;
      const back = delta.destroyedDroneIds.filter(() => roll() < chance);
      if (back.length === 0) continue;
      delta.destroyedDroneIds = delta.destroyedDroneIds.filter((d) => !back.includes(d));
      delta.returnedDroneIds = [...new Set([...(delta.returnedDroneIds ?? []), ...back])];
    }
  }

  /** Names the nearest systems in scan range that hold relics. */
  private reportRelicSignals(rangeLY: number): void {
    const here = this.activeSystem.star;
    const names = starsNear(this.starList, here.x, here.y, rangeLY)
      .filter((star) => {
        if (star.security === 'CORE') return false;
        const sys = star.id === here.id ? this.activeSystem : hydrateStarSystem(star, this.deltas.get(star.id));
        return countRelics(sys) > 0;
      })
      .slice(0, RULES.research.relicSignals + researchBonus(this.unlockedResearch, 'relicSignals'))
      .map((star) => star.name);
    if (names.length > 0) this.pushEvent('success', `Precursor signals: ${names.join(', ')}.`);
    else this.pushEvent('info', 'No Precursor signals in scan range.');
  }

  private enterSystem(star: StarSystemDef): ActiveSystemState {
    const delta = this.deltas.get(star.id);
    catchUpBelts(star, delta, VoidwrightSim.now());
    return hydrateStarSystem(star, delta);
  }

  private replenishActiveAsteroids(): void {
    const miningId =
      !this.player.dockedStationId && !this.player.jumpTransit && this.player.order.type === 'MINE'
        ? this.player.order.targetId
        : null;
    replenishBelt(this.activeSystem, miningId, Math.floor(this.simTime / REFILL_SEC));
  }

  /** Advances the authoritative simulation by dt seconds (call at ~20 Hz). */
  step(rawDt: number): void {
    if (this.paused || !Number.isFinite(rawDt) || rawDt <= 0) return;
    const dt = Math.min(rawDt, 0.1) * this.timeScale;
    this.simTime += dt;
    this.replenishAccum += dt;
    this.activeSystem.beams = [];

    // Tier-2 macro simulation runs unconditionally (even while docked or in lightspeed transit!)
    this.stepMacro(dt);

    this.callAccum += dt;
    if (this.callAccum >= 1) {
      this.stepCallsElsewhere(this.callAccum);
      this.stepNestsElsewhere(this.callAccum);
      this.callAccum = 0;
    }

    while (this.replenishAccum >= 30) {
      this.replenishAccum -= 30;
      this.replenishActiveAsteroids();
      this.maybeReturnRelic(30, Math.random());
      this.returnDrones(30, Math.random);
    }

    // Advance planet orbits
    for (const p of this.activeSystem.planets) {
      p.orbitAngle += p.orbitSpeed * dt;
    }

    if (this.scanPulse) {
      this.scanPulse.age += dt;
      if (this.scanPulse.age >= this.scanPulse.duration) this.scanPulse = null;
    }

    const stats = this.getComputedStats();

    if (this.player.emergenceFlash > 0) {
      this.player.emergenceFlash = Math.max(0, this.player.emergenceFlash - dt * 1.6);
    }

    if (this.player.jumpTransit) {
      this.escapeAmbush();
      this.player.jumpTransit.elapsed += dt;
      this.player.hazardDamageRate = 0;
      this.player.shield = Math.min(stats.maxShield, this.player.shield + stats.shieldRegen * 0.5 * dt);
      if (this.player.jumpTransit.elapsed >= this.player.jumpTransit.duration && !this.passRelay()) {
        this.completeTransitArrival();
      }
      return;
    }

    if (this.player.jumpSpool) {
      this.player.jumpSpool.remaining -= dt;
      this.player.vx *= Math.pow(0.25, dt);
      this.player.vy *= Math.pow(0.25, dt);
      if (this.player.jumpSpool.remaining <= 0) {
        this.enterJumpTransit();
        return;
      }
    }

    if (this.player.dockedStationId) {
      this.escapeAmbush();
      this.player.shield = Math.min(stats.maxShield, this.player.shield + stats.shieldRegen * 4 * dt);
      this.player.hazardDamageRate = 0;
      this.player.missiles = stats.magazine;
      this.stepOrbitalDefensesAndFleet(dt);
      this.stepDronesAndProjectiles(dt);
      return;
    }

    const hazardGap = Math.max(0, this.activeSystem.star.hazardLevel - stats.hazardRating);
    if (hazardGap > 0) {
      const drain = hazardGap * 15;
      this.player.hazardDamageRate = drain;
      this.applyDamageToPlayer(drain * dt, `${this.activeSystem.star.hazardType.replace('_', ' ')} hazard`);
    } else {
      this.player.hazardDamageRate = 0;
      const regen = stats.shieldRegen * (this.player.hitDelay > 0 ? RULES.combat.hitShieldRegenShare : 1);
      this.player.shield = Math.min(stats.maxShield, this.player.shield + regen * dt);
    }

    if (this.player.hull <= 0) return;

    this.stepPlayerFlightAndOrders(dt, stats);
    this.stepOrbitalDefensesAndFleet(dt);
    this.stepDronesAndProjectiles(dt);
    if (this.player.dockedStationId) return;
    this.stepVisitors(dt);
    this.stepConvoy(dt);
    this.stepNest(dt);
  }

  private stepOrbitalDefensesAndFleet(dt: number): void {
    stepActiveSystemDefenses(
      {
        activeSystem: this.activeSystem,
        outposts: this.outposts,
        structures: this.structures,
        onDroneDestroyed: (drone) => this.handleDroneDestroyed(drone, true),
      },
      dt,
    );

    stepActiveSystemFleet(
      {
        activeSystem: this.activeSystem,
        outposts: this.outposts,
        structures: this.structures,
        fleetShips: this.fleetShips,
        stars: this.stars,
        playerPos: { x: this.player.x, y: this.player.y },
        simTime: this.simTime,
        addPlayerCredits: (amount) => {
          this.player.credits += amount;
          this.statsTracker.totalCreditsEarned += amount;
        },
        onDroneDestroyed: (drone) => this.handleDroneDestroyed(drone, false),
        pushEvent: (severity, message) => this.pushEvent(severity, message),
      },
      dt,
    );
  }

  private stepPlayerFlightAndOrders(dt: number, stats: ComputedShipStats): void {
    const p = this.player;
    p.hitDelay = Math.max(0, p.hitDelay - dt);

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
      this.executeOrder(dt, stats);
    }
    if (p.dockedStationId) {
      p.aim = null;
      return;
    }
    if (p.aim) p.angle = p.aim.angle;
    this.stepWeapon(dt, stats);
    this.stepAmbush(dt);

    p.x += p.vx * dt;
    p.y += p.vy * dt;

    const starDist = Math.hypot(p.x, p.y);
    const minStarDist = this.activeSystem.star.starRadius + 24;
    if (starDist < minStarDist && starDist > 0.001) {
      p.x = (p.x / starDist) * minStarDist;
      p.y = (p.y / starDist) * minStarDist;
    }
  }

  /**
   * Fires the player's weapon: by hand while they hold fire, otherwise back at whatever hunts
   * them, slowly and only once the weapon has cooled.
   */
  private stepWeapon(dt: number, stats: ComputedShipStats): void {
    const p = this.player;
    const r = RULES.combat;
    // Time past zero carries over, so the rate of fire does not depend on the length of a step.
    p.weaponCooldown = Math.max(-dt, p.weaponCooldown - dt);
    p.coolDelay = Math.max(0, p.coolDelay - dt);
    if (p.coolDelay === 0) {
      p.weaponHeat = Math.max(0, p.weaponHeat - r.coolPerSec * dt);
      if (p.weaponHeat === 0) p.overheated = false;
    }
    p.missiles = Math.min(stats.magazine, p.missiles + dt / r.missile.reloadSec);
    const lance = stats.weaponType === 'lance';
    const byHand = Boolean(p.aim?.firing);
    if (byHand) p.weaponCooldown = Math.min(p.weaponCooldown, stats.weaponFireInterval); // the long wait after returning fire does not apply
    if (lance && (!byHand || p.overheated)) p.lanceFocus = Math.max(0, p.lanceFocus - (2 * dt) / r.lance.focusSec);
    if (p.overheated || (!lance && p.weaponCooldown > 0) || (stats.magazine > 0 && p.missiles < 1)) return;

    const interval = lance ? dt : stats.weaponFireInterval;
    if (byHand) {
      const angle = p.aim!.angle;
      p.coolDelay = interval + r.coolDelaySec;
      p.weaponHeat = Math.min(1, p.weaponHeat + r.heatPerSec[stats.weaponType] * interval);
      p.overheated = p.weaponHeat >= 1;
      if (lance) {
        const hit = this.fireLance(angle, stats, dt * (1 + p.lanceFocus * (r.lance.focusMult - 1)));
        p.lanceFocus = hit
          ? Math.min(1, p.lanceFocus + dt / r.lance.focusSec)
          : Math.max(0, p.lanceFocus - (2 * dt) / r.lance.focusSec);
        return;
      }
      p.weaponCooldown += interval;
      this.shoot(angle, stats);
      return;
    }
    if (p.weaponHeat > 0) return;

    let target: DroneEntity | null = null;
    let best = stats.weaponRange;
    for (const drone of this.activeSystem.drones) {
      const d = Math.hypot(drone.x - p.x, drone.y - p.y);
      if (d > stats.weaponRange) continue;
      if (p.order.type === 'ATTACK' && p.order.targetId === drone.id) {
        target = drone;
        break;
      }
      if (d <= best && d <= this.sightOf(drone)) {
        target = drone;
        best = d;
      }
    }
    if (!target) return;
    if (lance) {
      this.fireLance(Math.atan2(target.y - p.y, target.x - p.x), stats, dt * r.returnFireShare);
      return;
    }
    p.weaponCooldown += interval / r.returnFireShare;
    this.shoot(computeInterceptAngle(p.x, p.y, target.x, target.y, target.vx, target.vy, shotSpeed(stats.weaponType)), stats);
  }

  /** How far a drone notices the player: further once it has been shot. */
  private sightOf(drone: DroneEntity): number {
    const alert = (drone.alertLeft ?? 0) > 0 ? RULES.combat.alertSight : 1;
    const cloud = this.landmarks.clouded.has(this.activeSystem.star.id) ? LANDMARKS.nebula.sightMult : 1;
    return drone.aggroRange * this.effect('droneSight') * alert * cloud;
  }

  private shoot(angle: number, stats: ComputedShipStats): void {
    const p = this.player;
    const speed = shotSpeed(stats.weaponType);
    if (stats.magazine > 0) p.missiles -= 1;
    this.activeSystem.projectiles.push({
      id: `proj-${this.nextProjectileId++}`,
      kind: stats.weaponType,
      fromPlayer: true,
      x: p.x + Math.cos(angle) * 14,
      y: p.y + Math.sin(angle) * 14,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      life: (stats.weaponRange / speed) * 1.25,
      color: '#5de0d6',
      damage: stats.weaponDps * stats.weaponFireInterval,
      shieldMult: stats.shieldDamage,
      hullMult: stats.hullDamage,
    });
  }

  /** Burns the first drone in line for some seconds' worth of damage, and reports whether it hit. */
  private fireLance(angle: number, stats: ComputedShipStats, seconds: number): boolean {
    const p = this.player;
    let reach = stats.weaponRange;
    const ex = p.x + Math.cos(angle) * reach;
    const ey = p.y + Math.sin(angle) * reach;
    let hit: DroneEntity | null = null;
    let best = Infinity;
    for (const drone of this.activeSystem.drones) {
      const d = Math.hypot(drone.x - p.x, drone.y - p.y);
      if (d < best && segmentDistance(p.x, p.y, ex, ey, drone.x, drone.y) <= droneHitRadius(drone) + RULES.combat.lance.width / 2) {
        hit = drone;
        best = d;
      }
    }
    if (hit) {
      reach = Math.min(best, reach);
      this.hitDrone(hit, stats.weaponType, stats.weaponDps * seconds, stats.shieldDamage, stats.hullDamage);
    }
    this.activeSystem.beams.push({
      kind: 'lance',
      x1: p.x,
      y1: p.y,
      x2: p.x + Math.cos(angle) * reach,
      y2: p.y + Math.sin(angle) * reach,
      color: '#5de0d6',
    });
    return hit !== null;
  }

  /** Damage from the player's weapon, which draws the attention of the whole group. */
  private hitDrone(drone: DroneEntity, weapon: WeaponType, amount: number, shieldMult = 1, hullMult = 1): void {
    const before = drone.hull + drone.shield;
    damageDrone(this.activeSystem.drones, drone, amount, shieldMult, hullMult, RULES.combat.pierce[weapon]);
    const dealt = before - Math.max(0, drone.hull) - drone.shield;
    drone.hitByPlayer = (drone.hitByPlayer ?? 0) + dealt;
    const call = this.calls.find((c) => c.id === drone.callId);
    if (call) call.damageDone += dealt;
    const nest = this.nests.find((n) => n.nest && n.nest.id === drone.callId)?.nest;
    if (nest) nest.damageDone += dealt;
    for (const o of this.activeSystem.drones) {
      if (o.anchorX === drone.anchorX && o.anchorY === drone.anchorY) o.alertLeft = Math.max(o.alertLeft ?? 0, RULES.combat.alertSec);
    }
    if (drone.hull <= 0) this.handleDroneDestroyed(drone, false);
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
      if (this.steerTowards(order.x, order.y, 14, dt, stats)) p.order = { type: 'IDLE' };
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
      const coreStation = this.activeSystem.stations.find((s) => s.id === order.targetId);
      const modStruct = this.structures.find(
        (s) => s.id === order.targetId && s.systemId === this.activeSystem.star.id,
      );
      const target = coreStation
        ? { id: coreStation.id, name: coreStation.name, x: coreStation.x, y: coreStation.y, dockRadius: coreStation.dockRadius }
        : modStruct
          ? { id: modStruct.id, name: modStruct.name, x: modStruct.x, y: modStruct.y, dockRadius: STRUCTURE_DOCK_RADIUS }
          : null;
      if (!target) {
        p.order = { type: 'IDLE' };
        return;
      }
      const dist = Math.hypot(target.x - p.x, target.y - p.y);
      if (dist <= target.dockRadius) {
        p.dockedStationId = target.id;
        p.x = target.x;
        p.y = target.y;
        p.vx = 0;
        p.vy = 0;
        p.order = { type: 'IDLE' };
        this.pushEvent('success', `Docked at ${target.name}.`);
        if (this.activeSystem.star.security === 'CORE') this.checkFrontierReturnMilestone();
      } else {
        this.steerTowards(target.x, target.y, target.dockRadius * 0.6, dt, stats);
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
          this.pushEvent('warn', `Cargo hold full (${stats.cargoCapacity} m³). Return to Exchange or refine Deuterium.`);
          p.order = { type: 'IDLE' };
          return;
        }

        this.activeSystem.beams.push({ kind: 'mining', x1: p.x, y1: p.y, x2: ast.x, y2: ast.y, color: res.color });

        this.raiseAmbushRisk(dt);
        p.miningRemainder += stats.miningYieldPerSec * dt;
        const wholeUnits = Math.floor(p.miningRemainder);
        if (wholeUnits >= 1) {
          p.miningRemainder -= wholeUnits;
          const maxFit = Math.floor(freeVol / res.volumePerUnit);
          const extracted = Math.min(wholeUnits, ast.amount, maxFit);
          if (extracted > 0) {
            ast.amount -= extracted;
            p.cargo[ast.resourceId] = (p.cargo[ast.resourceId] ?? 0) + extracted;
            const before = this.statsTracker.oreMined;
            const per = RULES.research.orePerData;
            this.statsTracker.oreMined += extracted;
            this.addData('data_industrial', Math.floor((before + extracted) / per) - Math.floor(before / per));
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
      if (!this.activeSystem.drones.some((d) => d.id === order.targetId)) {
        p.order = { type: 'IDLE' };
        return;
      }
      // The pilot does the flying. The ship only slows down and fires back.
      p.vx *= Math.pow(0.12, dt);
      p.vy *= Math.pow(0.12, dt);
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
        this.activeSystem.beams.push({ kind: 'salvage', x1: p.x, y1: p.y, x2: target.x, y2: target.y, color: '#f2cc8f' });

        if (derelict) {
          if (derelict.salvaged) {
            p.order = { type: 'IDLE' };
            return;
          }
          this.raiseAmbushRisk(dt);
          derelict.salvageProgress = Math.min(1, derelict.salvageProgress + dt * 0.16);
          if (derelict.salvageProgress >= 1) {
            const transferred = this.transferLootToPlayer(derelict.loot);
            derelict.salvaged = true;
            derelict.loot = {};
            if (transferred.relics > 0) this.statsTracker.relicsRecovered += transferred.relics;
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
          if (transferred.relics > 0) this.statsTracker.relicsRecovered += transferred.relics;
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

    for (const drone of this.activeSystem.drones) {
      const def = DRONE_TYPES[drone.variant];
      drone.fireCooldown = Math.max(0, drone.fireCooldown - dt);
      drone.hitDelay = Math.max(0, (drone.hitDelay ?? 0) - dt);
      drone.alertLeft = Math.max(0, (drone.alertLeft ?? 0) - dt);
      if (drone.hitDelay === 0) {
        drone.shield = Math.min(drone.maxShield, drone.shield + def.shieldRegen * dt);
      }
      this.stepDroneSupport(drone, dt);
      const distToPlayer = Math.hypot(p.x - drone.x, p.y - drone.y);
      const canAggro = !p.dockedStationId && distToPlayer <= this.sightOf(drone);
      drone.hunting = canAggro;
      if (this.stepDroneBeam(drone, canAggro, dt)) {
        const k = Math.min(1, 3.8 * dt);
        drone.vx -= drone.vx * k;
        drone.vy -= drone.vy * k;
        drone.x += drone.vx * dt;
        drone.y += drone.vy * dt;
        continue;
      }

      if (canAggro) {
        const [dvx, dvy] = huntVelocity(this.activeSystem.drones, drone, p, distToPlayer, this.simTime);
        drone.vx += (dvx - drone.vx) * Math.min(1, 3.8 * dt);
        drone.vy += (dvy - drone.vy) * Math.min(1, 3.8 * dt);
        drone.angle = Math.atan2(p.y - drone.y, p.x - drone.x);
        if (def.mines) {
          drone.mineCooldown = Math.max(0, (drone.mineCooldown ?? 0) - dt);
          if (drone.mineCooldown === 0) {
            drone.mineCooldown = def.mines.everySec;
            this.activeSystem.projectiles.push({
              id: `proj-${this.nextProjectileId++}`,
              kind: 'mine',
              fromPlayer: false,
              x: drone.x,
              y: drone.y,
              vx: 0,
              vy: 0,
              life: def.mines.lifeSec,
              color: '#e05a4f',
              damage: def.mines.damage,
            });
          }
        }
        drone.beamCooldown = Math.max(0, (drone.beamCooldown ?? 0) - dt);
        if (def.beam && drone.beamCooldown === 0 && distToPlayer <= def.beam.length * 0.9) {
          drone.angle = this.leadAngle(drone, def.beam.chargeSec);
          drone.beam = { angle: drone.angle, secLeft: def.beam.chargeSec };
        } else if (def.dps > 0 && distToPlayer <= drone.weaponRange && drone.fireCooldown <= 0) {
          drone.fireCooldown = def.fireInterval;
          const speed = def.shotSpeed;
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

    const remainingProj = [];
    for (const proj of this.activeSystem.projectiles) {
      if (proj.kind === 'missiles') steerMissile(proj, this.activeSystem.drones, dt);
      const fromX = proj.x;
      const fromY = proj.y;
      proj.x += proj.vx * dt;
      proj.y += proj.vy * dt;
      proj.life -= dt;
      if (proj.life <= 0) continue;

      let hit = false;
      if (proj.fromPlayer) {
        const weapon = proj.kind as WeaponType;
        for (const drone of this.activeSystem.drones) {
          if (segmentDistance(fromX, fromY, proj.x, proj.y, drone.x, drone.y) <= droneHitRadius(drone)) {
            hit = true;
            const struck =
              weapon === 'missiles'
                ? this.activeSystem.drones.filter((o) => Math.hypot(o.x - drone.x, o.y - drone.y) <= RULES.combat.missile.blastRadius)
                : [drone];
            for (const o of struck) this.hitDrone(o, weapon, proj.damage * (o === drone ? 1 : RULES.combat.missile.blastShare), proj.shieldMult, proj.hullMult);
            break;
          }
        }
      } else if (proj.kind === 'mine') {
        // It goes off once it has armed, if the player is near.
        hit = !p.dockedStationId && proj.life <= MINES.lifeSec - MINES.armSec && Math.hypot(p.x - proj.x, p.y - proj.y) <= MINES.radius;
        if (hit) this.takeHit(proj.damage);
      } else if (!p.dockedStationId) {
        if (segmentDistance(fromX, fromY, proj.x, proj.y, p.x, p.y) <= 16) {
          hit = true;
          this.takeHit(proj.damage);
        }
      }

      if (!hit) remainingProj.push(proj);
    }
    this.activeSystem.projectiles = remainingProj;
  }

  /** Repairs the most damaged drone in reach, and shoots down a missile. */
  private stepDroneSupport(drone: DroneEntity, dt: number): void {
    const { repair, pointDefence } = DRONE_TYPES[drone.variant];
    const sys = this.activeSystem;
    if (repair) {
      let worst: DroneEntity | null = null;
      let share = 1;
      for (const o of sys.drones) {
        if (o !== drone && o.hull / o.maxHull < share && Math.hypot(o.x - drone.x, o.y - drone.y) <= repair.range) {
          worst = o;
          share = o.hull / o.maxHull;
        }
      }
      if (worst) {
        worst.hull = Math.min(worst.maxHull, worst.hull + repair.hullPerSec * dt);
        sys.beams.push({ kind: 'repair', x1: drone.x, y1: drone.y, x2: worst.x, y2: worst.y, color: '#8fd694' });
      }
    }
    if (pointDefence) {
      drone.defenceCooldown = Math.max(0, (drone.defenceCooldown ?? 0) - dt);
      if (drone.defenceCooldown > 0) return;
      const at = sys.projectiles.findIndex(
        (o) => o.fromPlayer && o.kind === 'missiles' && Math.hypot(o.x - drone.x, o.y - drone.y) <= pointDefence.range,
      );
      if (at < 0) return;
      drone.defenceCooldown = pointDefence.everySec;
      const [shot] = sys.projectiles.splice(at, 1);
      sys.beams.push({ kind: 'laser', x1: drone.x, y1: drone.y, x2: shot.x, y2: shot.y, color: '#e05a4f' });
    }
  }

  /** Points at where the player will be, so that flying straight on is no escape. */
  private leadAngle(drone: DroneEntity, sec: number): number {
    const p = this.player;
    return Math.atan2(p.y - drone.y + p.vy * sec, p.x - drone.x + p.vx * sec);
  }

  /**
   * Charges and fires a drone's beam, and reports whether it is busy with one. The beam follows
   * the player, while the drone still sees them, until it locks.
   */
  private stepDroneBeam(drone: DroneEntity, seesPlayer: boolean, dt: number): boolean {
    if (!drone.beam) return false;
    const r = DRONE_TYPES[drone.variant].beam!;
    const p = this.player;
    const before = drone.beam.secLeft;
    drone.beam.secLeft -= dt;
    if (seesPlayer && drone.beam.secLeft >= r.lockSec) {
      drone.angle = this.leadAngle(drone, drone.beam.secLeft);
      drone.beam.angle = drone.angle;
    }
    if (before > 0 && drone.beam.secLeft <= 0 && !p.dockedStationId) {
      const cos = Math.cos(drone.beam.angle);
      const sin = Math.sin(drone.beam.angle);
      const off = segmentDistance(drone.x, drone.y, drone.x + cos * r.length, drone.y + sin * r.length, p.x, p.y);
      if (off <= r.width / 2) this.takeHit(r.damage);
    }
    if (drone.beam.secLeft <= -0.25) {
      delete drone.beam;
      drone.beamCooldown = r.cooldownSec;
    }
    return true;
  }

  /** Damage from a drone, which also holds back shield recharge. */
  private takeHit(damage: number): void {
    this.player.hitDelay = RULES.combat.hitDelaySec;
    this.applyDamageToPlayer(damage * this.effect('damageTaken'), 'Rogue Drone fire');
  }

  private handleDroneDestroyed(drone: DroneEntity, byDefenses: boolean): void {
    if (!this.activeSystem.drones.some((d) => d.id === drone.id)) return;
    this.activeSystem.drones = this.activeSystem.drones.filter((d) => d.id !== drone.id);
    this.statsTracker.dronesDestroyed += 1;
    if (drone.launched) {
      // A carrier makes them without end, so they are worth nothing.
      if (this.player.selectedTargetId === drone.id) this.player.selectedTargetId = null;
      this.pushEvent('success', `${drone.name} neutralized!`);
      return;
    }
    if ((drone.hitByPlayer ?? 0) >= (drone.maxHull + drone.maxShield) * ENCOUNTERS.board.killShare) this.countBounty(drone.variant);

    const wrecks = this.activeSystem.wrecks;
    const loot: WreckEntity['cargo'] = { ...drone.loot, data_combat: DRONE_TYPES[drone.variant].data };
    let wreck = wrecks.find((w) => w.origin === 'drone' && Math.hypot(w.x - drone.x, w.y - drone.y) <= DRONES.wreckMergeRange);
    if (wreck) {
      wreck.name = 'Drone Wreckage';
      for (const [id, n] of Object.entries(loot) as [ResourceId, number][]) wreck.cargo[id] = (wreck.cargo[id] ?? 0) + n;
    } else {
      wreck = {
        id: `wreck-${this.nextWreckId++}`,
        name: `${drone.name} Wreck`,
        origin: 'drone',
        x: drone.x,
        y: drone.y,
        cargo: loot,
        createdAt: this.simTime,
      };
      wrecks.push(wreck);
    }
    if (this.player.selectedTargetId === drone.id) this.player.selectedTargetId = wreck.id;

    if (byDefenses) {
      this.pushEvent('success', `${drone.name} neutralized by orbital defense!`);
    } else {
      this.pushEvent('success', `${drone.name} neutralized! Salvageable wreck drifting nearby.`);
    }
  }

  private applyDamageToPlayer(amount: number, source: string): void {
    const p = this.player;
    let remaining = amount;
    if (p.shield > 0) {
      const absorbed = Math.min(p.shield, remaining);
      p.shield -= absorbed;
      remaining -= absorbed;
    }
    if (remaining > 0) p.hull = Math.max(0, p.hull - remaining);
    if (p.hull <= 0) this.handlePlayerDestroyed(source);
  }

  private handlePlayerDestroyed(source: string): void {
    const p = this.player;
    const currentStar = this.activeSystem.star;
    const policy = INSURANCE_POLICIES[p.insuranceTier];
    const inCore = currentStar.security === 'CORE';
    const insured = isInsuredAt(currentStar, p.insuranceTier);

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

    if (this.expedition) {
      this.expedition = null;
      this.pushEvent('warn', 'Your rover and its haul were left behind.');
    }
    this.leaveConvoy();
    this.persistCurrentSystemDelta();

    if (inCore) {
      this.pushEvent('warn', `Hull critical in Core (${source}). Emergency Core Tow recovered your ship & cargo.`);
    } else if (insured && (policy.premiumRate === 0 || p.insuredFor === 0)) {
      // The free tow, or a policy from when they gave back the whole ship.
      this.pushEvent(
        'warn',
        `Ship destroyed in ${currentStar.name} (${source})! ${policy.name} reprinted your hull & fittings at Cradle Exchange. Cargo left in your wreck!`,
      );
      p.insuranceTier = 'none';
    } else {
      const paid = insured && p.claimWaitSec <= 0 ? insurancePayout(p.insuredFor, this.getComputedStats().totalAssetValue) : null;
      // The hull flown and everything fitted to it are gone for good; hangared spares survive.
      const lostHull = p.hullId;
      const lostModules = new Set(Object.values(p.equipped));
      const starterModules = new Set(Object.values(STARTER_EQUIPPED));
      p.ownedHulls = p.ownedHulls.filter((id) => id === 'vesper' || id !== lostHull);
      p.ownedModules = p.ownedModules.filter((id) => starterModules.has(id) || !lostModules.has(id));
      p.hullId = 'vesper';
      p.tuning = {};
      p.equipped = { ...STARTER_EQUIPPED };
      if (paid !== null) {
        p.credits += paid;
        p.insuranceTier = 'none';
        p.insuredFor = 0;
        p.claimWaitSec = RULES.insurance.claimHours * 3600;
        this.pushEvent(
          'warn',
          `Ship destroyed in ${currentStar.name} (${source})! ${policy.name} paid you ${paid.toLocaleString()} cr. You are in your Vesper Mk.I at Cradle Exchange. Cargo left in your wreck!`,
        );
      } else {
        this.pushEvent(
          'danger',
          `Uninsured hull loss in ${currentStar.name} (${source})! Your ship and its fittings are lost. Respawned in starter Vesper Mk.I at Cradle Exchange. Your cargo wreck remains out in ${currentStar.name}.`,
        );
      }
    }

    const homeStar = this.stars.get(CORE_HOME_SYSTEM_ID)!;
    this.activeSystem = this.enterSystem(homeStar);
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
    p.ambushRisk = 0;
    p.ambushIn = 0;
    p.aim = null;
    p.weaponHeat = 0;
    p.overheated = false;
    p.lanceFocus = 0;
    p.hitDelay = 0;
  }

  /**
   * Called while the pilot mines or salvages. The risk belongs to one system: it waits there while
   * they sell a load, and starts again when they work elsewhere.
   */
  private raiseAmbushRisk(dt: number): void {
    const p = this.player;
    const { star } = this.activeSystem;
    const fill = ENCOUNTERS.ambush.fillSec[star.security];
    if (!fill || p.ambushIn > 0) return;
    if (p.ambushSystemId !== star.id) {
      p.ambushSystemId = star.id;
      p.ambushRisk = 0;
    }
    p.ambushRisk += ((this.landmarks.clouded.has(star.id) ? LANDMARKS.nebula.ambushMult : 1) * dt) / fill;
    if (p.ambushRisk < 1) return;
    p.ambushRisk = 1;
    p.ambushIn = ENCOUNTERS.ambush.warnSec;
    this.pushEvent('danger', `Drones are closing in on you! They arrive in ${p.ambushIn} seconds.`);
  }

  private stepAmbush(dt: number): void {
    const p = this.player;
    if (p.ambushIn <= 0) return;
    p.ambushIn -= dt;
    if (p.ambushIn > 0) return;
    p.ambushIn = 0;
    p.ambushRisk = 0;
    this.activeSystem.drones.push(...ambushers(this.activeSystem.star, this.simTime, this.nextVisitId++, p.x, p.y));
    this.pushEvent('danger', 'Ambush! Drones attack.');
  }

  /** For pilots who dock or jump before the drones arrive. */
  private escapeAmbush(): void {
    if (this.player.ambushIn <= 0) return;
    this.player.ambushIn = 0;
    this.player.ambushRisk = 0;
    this.pushEvent('success', 'You got away before the drones arrived.');
  }

  /** Sends home visitors that have had nobody to hunt for a while. Drones at a convoy stay until its call ends. */
  private stepVisitors(dt: number): void {
    const sys = this.activeSystem;
    if (!sys.drones.some((d) => d.visitor)) return;
    sys.drones = sys.drones.filter((d) => !d.visitor || d.callId || d.leaveIn! > 0);
    for (const d of sys.drones) if (d.visitor) d.leaveIn = d.hunting ? ENCOUNTERS.ambush.leaveSec : d.leaveIn! - dt;
  }

  /** Runs once a second: calls run out while nobody is there, and new ones go out near a pilot outside the Core. */
  private stepCallsElsewhere(dt: number): void {
    const p = this.player;
    const here = this.activeSystem.star;
    const away = Boolean(p.dockedStationId || p.jumpTransit);
    this.calls = this.calls.filter((c) => {
      if (c.systemId === here.id && !away) return true;
      c.secLeft -= dt;
      if (c.secLeft > 0) return true;
      this.releaseCallDrones(c);
      return false;
    });
    if (p.jumpTransit || here.security === 'CORE' || this.calls.length > 0) return;
    this.callWait -= dt;
    if (this.callWait > 0) return;
    this.callWait = 60; // looks again if there is nowhere to put one
    const near = Math.min(ENCOUNTERS.distress.nearLY, this.getComputedStats().jumpRangeLY);
    const sites = starsNear(this.starList, here.x, here.y, near).filter(
      (s) => s.id !== here.id && s.security === here.security && !this.nests.some((n) => n.place.systemId === s.id),
    );
    if (sites.length > 0) this.startCall(sites[Math.floor(Math.random() * sites.length)], Math.trunc(this.simTime));
  }

  private startCall(star: StarSystemDef, number: number): void {
    const sys = star.id === this.activeSystem.star.id ? this.activeSystem : hydrateStarSystem(star, this.deltas.get(star.id));
    const call = newCall(sys, number);
    this.calls.push(call);
    this.callWait = nextCallWait();
    this.chart(star);
    this.pushEvent(
      'warn',
      `Distress call: convoy ${call.name} is under attack in ${star.name}. It can hold out for ${Math.round(call.secLeft / 60)} minutes.`,
    );
  }

  private chart(star: StarSystemDef): void {
    const known = this.deltas.get(star.id);
    if (known) known.charted = true;
    else {
      this.deltas.set(star.id, {
        charted: true,
        firstChartedAt: this.simTime,
        asteroidAmounts: {},
        destroyedDroneIds: [],
        salvagedDerelictIds: [],
        wrecks: [],
      });
    }
  }

  private releaseCallDrones(call: DistressCall): void {
    for (const d of this.activeSystem.drones) {
      if (d.callId !== call.id) continue;
      d.callId = undefined;
      d.leaveIn = ENCOUNTERS.ambush.leaveSec;
    }
  }

  /** Only the current system keeps its drones, so an unfinished attack starts again on return. */
  private leaveConvoy(): void {
    const nest = this.nests.find((n) => n.nest?.systemId === this.activeSystem.star.id);
    if (nest && (nest.nest!.state === 'waves' || nest.nest!.state === 'boss')) this.settleNest(nest);
    const call = this.calls.find((c) => c.systemId === this.activeSystem.star.id);
    if (!call || !this.activeSystem.drones.some((d) => d.callId === call.id)) return;
    call.wave--;
    call.nextWaveIn = 0;
  }

  /** Runs the fight around a convoy while the pilot is in its system. */
  private stepConvoy(dt: number): void {
    const sys = this.activeSystem;
    const call = this.calls.find((c) => c.systemId === sys.star.id);
    if (!call) return;
    const drones = sys.drones.filter((d) => d.callId === call.id);
    for (const d of drones) {
      // Drones shoot the convoy unless a pilot keeps them busy.
      if (d.hunting || Math.hypot(d.x - call.x, d.y - call.y) > ENCOUNTERS.distress.attackRange) continue;
      call.hull -= convoyDps(d) * dt;
      if (Math.sin(this.simTime * 5 + (d.slot ?? 0) * 2) > 0.6) {
        sys.beams.push({ kind: 'laser', x1: d.x, y1: d.y, x2: call.x, y2: call.y, color: '#e05a4f' });
      }
    }
    const end = () => (this.calls = this.calls.filter((c) => c !== call));
    if (call.hull <= 0) {
      this.releaseCallDrones(call);
      end();
      this.pushEvent('danger', `Convoy ${call.name} was destroyed.`);
      return;
    }
    if (drones.length > 0) return;
    if (call.wave === call.waves) {
      end();
      const { credits, goods } = ENCOUNTERS.distress.levels[call.hazard - 1];
      if (call.damageDone >= call.damageNeed) this.reward(credits, goods, `Convoy ${call.name} is safe`);
      return;
    }
    call.nextWaveIn -= dt;
    if (call.nextWaveIn > 0) return;
    call.wave++;
    call.nextWaveIn = ENCOUNTERS.distress.waveGapSec;
    sys.drones.push(...convoyWave(sys.star, call, this.nextVisitId++));
    this.pushEvent('warn', `Convoy ${call.name}: attack ${call.wave} of ${call.waves}.`);
  }

  /** Restores the nests, or places the first ones. */
  private placeNests(saved: readonly NestPlace[]): void {
    this.nests = [];
    ENCOUNTERS.nest.slots.forEach((_, slot) => {
      const place = saved[slot] ?? { number: 0, systemId: '', returnAt: 0 };
      if (!this.stars.has(place.systemId)) place.systemId = this.nestSite(slot, place.number);
      this.nests.push({ place, nest: place.returnAt > 0 ? null : this.newNest(slot, place), empty: 0, launchIn: 0 });
    });
  }

  private nestSite(slot: number, number: number): string {
    return nestSite(this.worldSeed, slot, number, this.stars.values(), this.nests.map((n) => n.place.systemId));
  }

  private newNest(slot: number, place: NestPlace): HiveNest {
    return newNest(hydrateStarSystem(this.stars.get(place.systemId)!, this.deltas.get(place.systemId)), slot, place.number);
  }

  /** Makes a nest as good as new. */
  private settleNest(n: (typeof this.nests)[number]): void {
    this.activeSystem.drones = this.activeSystem.drones.filter((d) => d.callId !== n.nest!.id);
    Object.assign(n.nest!, asleep(ENCOUNTERS.nest.restSec));
    n.empty = 0;
    n.launchIn = 0;
    this.pushEvent('danger', `The Hive nest ${n.nest!.name} went back to sleep.`);
  }

  private findNest(nest: HiveNest): void {
    if (this.foundNests.has(nest.id)) return;
    this.foundNests.add(nest.id);
    const star = this.stars.get(nest.systemId)!;
    this.chart(star);
    this.pushEvent('warn', `You found a Hive nest: ${nest.name} sleeps in ${star.name}.`);
  }

  /** Starts the countdown to a fight. */
  private wakeNest(): void {
    const p = this.player;
    const nest = this.nests.find((n) => n.nest?.systemId === this.activeSystem.star.id)?.nest;
    if (!nest || p.jumpTransit || p.dockedStationId || Math.hypot(p.x - nest.x, p.y - nest.y) > ENCOUNTERS.nest.wakeRange) {
      this.pushEvent('warn', 'Fly close to a Hive nest to wake it.');
      return;
    }
    if (nest.state !== 'asleep') return;
    if (nest.secLeft > 0) {
      this.pushEvent('warn', `The nest is still settling. Wait ${Math.ceil(nest.secLeft)} seconds.`);
      return;
    }
    this.findNest(nest);
    nest.state = 'waking';
    nest.secLeft = ENCOUNTERS.nest.aloneSec;
    this.pushEvent('warn', `The Hive nest ${nest.name} wakes in ${nest.secLeft} seconds!`);
  }

  /** Runs once a second for what does not need the pilot nearby. */
  private stepNestsElsewhere(dt: number): void {
    const p = this.player;
    this.nests.forEach((n, slot) => {
      const nest = n.nest;
      if (!nest) {
        if (VoidwrightSim.now() < n.place.returnAt) return;
        n.place.returnAt = 0;
        n.nest = this.newNest(slot, n.place);
        return;
      }
      const here = nest.systemId === this.activeSystem.star.id && !p.jumpTransit;
      if (nest.state === 'asleep') nest.secLeft = Math.max(0, nest.secLeft - dt);
      else if (nest.state === 'waking') {
        nest.secLeft -= dt;
        if (nest.secLeft <= 0) {
          nest.state = 'waves';
          nest.secLeft = 0;
        }
      } else if (here && !p.dockedStationId) n.empty = 0;
      else {
        n.empty += dt;
        if (n.empty >= ENCOUNTERS.nest.emptySec) this.settleNest(n);
      }
      if (here) this.findNest(nest);
    });
  }

  /** Runs the fight at a nest while the pilot is in its system. */
  private stepNest(dt: number): void {
    const sys = this.activeSystem;
    const n = this.nests.find((o) => o.nest?.systemId === sys.star.id);
    const nest = n?.nest;
    if (!n || !nest || (nest.state !== 'waves' && nest.state !== 'boss')) return;
    const { number } = n.place;
    const drones = sys.drones.filter((d) => d.callId === nest.id);
    if (nest.state === 'waves') {
      if (drones.length > 0) return;
      nest.nextWaveIn -= dt;
      if (nest.nextWaveIn > 0) return;
      nest.nextWaveIn = ENCOUNTERS.nest.waveGapSec;
      if (nest.wave < nest.waves) {
        nest.wave++;
        sys.drones.push(...nestWave(sys.star, nest, number, this.nextVisitId++));
        this.pushEvent('warn', `Nest ${nest.name}: wave ${nest.wave} of ${nest.waves}.`);
        return;
      }
      const boss = nestBoss(sys.star, nest, number, this.nextVisitId++);
      sys.drones.push(boss);
      Object.assign(nest, { state: 'boss', stage: 1, hull: boss.hull, maxHull: boss.maxHull });
      n.launchIn = 0;
      this.pushEvent('danger', 'The Hive carrier wakes!');
      return;
    }
    const boss = drones.find((d) => d.variant === ENCOUNTERS.nest.boss);
    if (!boss) {
      this.beatNest(n, nest);
      return;
    }
    nest.hull = boss.hull;
    const { stages, maxLaunched } = ENCOUNTERS.nest;
    while (nest.stage < stages.length && boss.hull <= boss.maxHull * stages[nest.stage].at) {
      nest.stage++;
      n.launchIn = 0;
      this.pushEvent('danger', 'The Hive carrier is damaged, and launches more drones!');
    }
    if (!boss.hunting) return;
    const stage = stages[nest.stage - 1];
    n.launchIn -= dt;
    if (n.launchIn > 0 || drones.length - 1 + stage.launch.length > maxLaunched) return;
    n.launchIn = stage.everySec;
    sys.drones.push(...nestLaunch(sys.star, nest, number, this.simTime, this.nextVisitId++, boss));
  }

  /** Pays the pilot, and sends the nest to its next place. */
  private beatNest(n: (typeof this.nests)[number], nest: HiveNest): void {
    this.activeSystem.drones = this.activeSystem.drones.filter((d) => d.callId !== nest.id);
    const { cores, credits, goods } = ENCOUNTERS.nest.levels[nest.level - 1];
    if (nest.damageDone >= nest.damageNeed) {
      this.reward(credits, { ...goods, hive_core: cores }, `The Hive carrier is destroyed! You earn ${cores} Hive core${cores === 1 ? '' : 's'}`);
    }
    this.foundNests.delete(nest.id);
    const slot = this.nests.indexOf(n);
    const number = n.place.number + 1;
    n.place = { number, systemId: this.nestSite(slot, number), returnAt: VoidwrightSim.now() + ENCOUNTERS.nest.returnHours * 3_600_000 };
    n.nest = null;
  }

  private nestsKnown(): HiveNest[] {
    return this.nests.flatMap(({ nest }) =>
      nest && (nest.state !== 'asleep' || this.foundNests.has(nest.id))
        ? [{
            ...nest,
            secLeft: Math.ceil(nest.secLeft),
            nextWaveIn: Math.ceil(nest.nextWaveIn),
            hull: Math.ceil(nest.hull),
            helpers: nest.damageDone >= nest.damageNeed ? 1 : 0,
            damageDone: Math.floor(nest.damageDone),
          }]
        : [],
    );
  }

  /** Progress on each of today's bounties. */
  private bountyKills(): number[] {
    const day = Math.floor(VoidwrightSim.now() / boardMs);
    if (this.bounties.day !== day) this.bounties = { day, kills: ENCOUNTERS.board.slots.map(() => 0) };
    return this.bounties.kills;
  }

  private countBounty(variant: DroneVariant): void {
    const kills = this.bountyKills();
    boardJobs(this.worldSeed, this.bounties.day).forEach((job, i) => {
      if (job.zone !== this.activeSystem.star.security || (job.variants && !job.variants.includes(variant)) || kills[i] >= job.count) return;
      kills[i]++;
      if (kills[i] === job.count) this.reward(job.credits, job.goods, `Bounty done: ${job.title}`);
      else this.pushEvent('info', `Bounty: ${kills[i]} of ${job.count}. ${job.title}.`);
    });
  }

  private board(): BountyBoard {
    const kills = this.bountyKills();
    return {
      endsAtMs: (this.bounties.day + 1) * boardMs,
      jobs: boardJobs(this.worldSeed, this.bounties.day).map((job, i) => ({ ...job, kills: kills[i] })),
    };
  }

  /** Pays credits at once, and leaves goods in the warehouse at Cradle Prime. */
  private reward(credits: number, goods: Bounty['goods'], what: string): void {
    this.player.credits += credits;
    this.statsTracker.totalCreditsEarned += credits;
    const store = (this.warehouses[CORE_HOME_SYSTEM_ID] ??= {});
    for (const [id, n] of Object.entries(goods) as [ResourceId, number][]) store[id] = (store[id] ?? 0) + n;
    this.pushEvent('success', `${what}. +${credits.toLocaleString()} cr, and goods in your warehouse at Cradle Prime.`);
  }

  private runDeepSpaceScan(): void {
    const current = this.activeSystem.star;
    const scanRangeLY =
      this.getComputedStats().scanRangeLY * (this.landmarks.clouded.has(current.id) ? LANDMARKS.nebula.scanMult : 1);
    this.scanPulse = {
      x: current.x,
      y: current.y,
      age: 0,
      duration: 1.8,
      maxRangeLY: scanRangeLY,
    };

    let newlyCharted = 0;
    let outerFound = false;
    for (const star of starsNear(this.starList, current.x, current.y, scanRangeLY)) {
      if (!this.survey(star)) continue;
      newlyCharted++;
      if (star.security !== 'CORE') outerFound = true;
    }

    if (newlyCharted > 0) {
      if (outerFound) this.milestonesFlags.scannedOuterCluster = true;
      this.pushEvent(
        'success',
        `Deep-Space Ping (${scanRangeLY.toFixed(0)} LY) resolved ${newlyCharted} new star system${newlyCharted > 1 ? 's' : ''}!`,
      );
    } else {
      this.pushEvent(
        'info',
        `Ping complete (${scanRangeLY.toFixed(0)} LY radius). No uncharted stars in range — move to Core edge or upgrade Deep Scanner.`,
      );
    }
    this.addData('data', newlyCharted * RULES.research.dataPerChart);
    this.reportRelicSignals(scanRangeLY);
    for (const { nest } of this.nests) {
      const star = nest && this.stars.get(nest.systemId)!;
      if (star && Math.hypot(star.x - current.x, star.y - current.y) <= scanRangeLY) this.findNest(nest);
    }
  }

  /** Charts a system through the pilot's own work, and tells whether it was new. */
  private survey(star: StarSystemDef): boolean {
    if (this.isCharted(star.id)) return false;
    this.chart(star);
    this.statsTracker.systemsCharted++;
    const kind = this.landmarks.sites.get(star.id);
    if (kind && !this.landmarkState.relays[star.id]?.done) {
      const what = { black_hole: 'a black hole', relay: 'a dead Precursor relay', trader: 'a lone trader' }[kind];
      this.pushEvent('success', `You found ${what} in ${star.name}.`);
    }
    return true;
  }

  private landmarkView(): LandmarkView | null {
    const { star } = this.activeSystem;
    const kind = this.landmarks.sites.get(star.id);
    if (!kind) return null;
    if (kind === 'black_hole') return { kind, name: 'Black hole', x: 0, y: 0 };
    if (kind === 'trader') return { kind, name: traderName(star), ...landmarkSpot(star), offers: this.traderOffers() };
    const r = this.landmarkState.relays[star.id];
    return {
      kind,
      name: r?.done ? 'Precursor relay' : 'Dead relay',
      ...landmarkSpot(star),
      need: relayGoods(star),
      given: { ...r?.given },
      helpers: [],
      repaired: Boolean(r?.done),
    };
  }

  /** A trader's swaps today, less those already made. */
  private traderOffers(): TraderOffer[] {
    const { star } = this.activeSystem;
    const state = this.landmarkState;
    const day = Math.floor(VoidwrightSim.now() / 86_400_000);
    if (day !== state.day) {
      state.day = day;
      state.sold = {};
    }
    const sold = state.sold[star.id] ?? [];
    return traderOffers(star, day).map((o, i) => ({ ...o, left: Math.max(0, o.left - (sold[i] ?? 0)) }));
  }

  /** Whether the pilot is close to a landmark of that kind. */
  private atLandmark(kind: LandmarkKind, what: string): boolean {
    const p = this.player;
    const { star } = this.activeSystem;
    const spot = landmarkSpot(star);
    if (
      this.landmarks.sites.get(star.id) === kind && !p.jumpTransit && !p.dockedStationId &&
      Math.hypot(p.x - spot.x, p.y - spot.y) <= LANDMARKS.useRange
    ) {
      return true;
    }
    this.pushEvent('warn', `Fly close to ${what} first.`);
    return false;
  }

  private repairRelay(): void {
    if (!this.atLandmark('relay', 'a dead relay')) return;
    const { star } = this.activeSystem;
    const r = this.landmarkState.relays[star.id] ?? { given: {} };
    if (r.done) {
      this.pushEvent('warn', 'This relay works already.');
      return;
    }
    const need = relayGoods(star);
    let units = 0;
    let done = true;
    for (const id of RESOURCE_IDS) {
      const n = Math.min(this.player.cargo[id] ?? 0, (need[id] ?? 0) - (r.given[id] ?? 0));
      if (n > 0) {
        takeGoods(this.player.cargo, id, n);
        r.given[id] = (r.given[id] ?? 0) + n;
        units += n;
      }
      done &&= (r.given[id] ?? 0) >= (need[id] ?? 0);
    }
    if (units === 0) {
      this.pushEvent('warn', 'You carry nothing this relay still needs.');
      return;
    }
    if (done) r.done = true;
    this.landmarkState.relays[star.id] = r;
    this.pushEvent(
      'success',
      done ? `You finished repairing the Precursor relay in ${star.name}.` : `Fitted ${units} units to the dead relay.`,
    );
  }

  /** Sells fuel or repairs, as much as the pilot can pay for. */
  private traderService(what: 'fuel' | 'hull'): void {
    if (!this.atLandmark('trader', 'a trader')) return;
    const p = this.player;
    const stats = this.getComputedStats();
    const { fuelPrice, repairPrice } = LANDMARKS.trader;
    const [most, price] = what === 'fuel' ? [stats.maxFuel, fuelPrice] : [stats.maxHull, repairPrice];
    let need = most - p[what];
    if (need <= 0) return;
    if (p.credits < Math.ceil(need * price)) {
      need = Math.floor(p.credits / price);
      if (need < 1) {
        this.pushEvent('warn', 'Insufficient credits.');
        return;
      }
    }
    p.credits -= Math.ceil(need * price);
    p[what] = Math.min(most, p[what] + need);
  }

  private traderSwap(offer: number, give: ResourceId, get: ResourceId): void {
    if (!this.atLandmark('trader', 'a trader')) return;
    const o = this.traderOffers()[offer];
    // The goods are checked too, as the offers change at midnight.
    if (!o || o.give !== give || o.get !== get) {
      this.pushEvent('warn', 'The trader has other offers now.');
      return;
    }
    const { cargo } = this.player;
    if (o.left <= 0) {
      this.pushEvent('warn', 'The trader has no more of that today.');
      return;
    }
    if ((cargo[give] ?? 0) < o.units) {
      this.pushEvent('warn', `You need ${o.units} ${RESOURCES[give].name}.`);
      return;
    }
    takeGoods(cargo, give, o.units);
    const free = this.getComputedStats().cargoCapacity - this.getCargoUsed();
    if (Math.floor((free + 1e-9) / RESOURCES[get].volumePerUnit) < o.gets) {
      cargo[give] = (cargo[give] ?? 0) + o.units;
      this.pushEvent('warn', 'Make room in your hold first.');
      return;
    }
    cargo[get] = (cargo[get] ?? 0) + o.gets;
    const sold = (this.landmarkState.sold[this.activeSystem.star.id] ??= []);
    sold[offer] = (sold[offer] ?? 0) + 1;
    this.pushEvent('success', `Swapped ${o.units} ${RESOURCES[give].name} for ${o.gets} ${RESOURCES[get].name}.`);
  }

  private initiateJump(targetSystemId: string): void {
    if (this.expedition) {
      this.pushEvent('warn', 'Bring your rover back aboard before jumping.');
      return;
    }
    const assessment = this.getJumpAssessment(targetSystemId);
    if (!assessment.canJump) {
      this.pushEvent('warn', `Jump blocked: ${assessment.reason}`);
      return;
    }
    if (this.player.dockedStationId) this.undock();
    this.player.order = { type: 'IDLE' };
    this.player.jumpSpool = {
      targetSystemId,
      remaining: RULES.travel.spoolSec,
      duration: RULES.travel.spoolSec,
      fuelCost: assessment.fuelCost,
      transitDuration: assessment.transitDurationSec,
      isRelayJump: assessment.isRelayLinked,
      ...(assessment.hullCost > 0 && { hullCost: assessment.hullCost }),
    };
    const target = this.stars.get(targetSystemId)!;
    const etaStr = formatEta(assessment.transitDurationSec);
    const prefix = assessment.isRelayLinked ? 'Relay ' : '';
    this.pushEvent(
      assessment.hasReturnFuel ? 'info' : 'warn',
      assessment.hasReturnFuel
        ? `Spooling ${prefix}jump drive → ${target.name} (${assessment.distanceLY.toFixed(1)} LY · ETA ${etaStr} · ${assessment.fuelCost} fuel)...`
        : `ONE-WAY WARNING: Spooling ${prefix}jump → ${target.name} (ETA ${etaStr} · ${assessment.fuelCost} fuel). Mine Deuterium on arrival!`,
    );
  }

  private enterJumpTransit(): void {
    const spool = this.player.jumpSpool;
    if (!spool) return;
    const prevStar = this.activeSystem.star;
    const targetStar = this.stars.get(spool.targetSystemId);
    this.player.jumpSpool = null;
    this.player.aim = null;
    if (!targetStar) return;

    if (spool.hullCost) {
      if (this.player.hull <= spool.hullCost) {
        this.pushEvent('warn', 'Jump aborted: your hull would not survive the black hole.');
        return;
      }
      this.player.hull -= spool.hullCost;
    }
    if (spool.fuelFrom) {
      if (!this.burnRelayFuel(spool.fuelCost, spool.fuelFrom)) return;
    } else this.player.fuel = Math.max(0, this.player.fuel - spool.fuelCost);
    this.leaveConvoy();
    this.persistCurrentSystemDelta();

    const distanceLY = Math.hypot(targetStar.x - prevStar.x, targetStar.y - prevStar.y);
    this.player.jumpTransit = newTransit(prevStar, targetStar, spool.transitDuration, Boolean(spool.isRelayJump), spool.stops);
    if (spool.fuelFrom) this.player.jumpTransit.fuelFrom = spool.fuelFrom;
    this.player.vx = 0;
    this.player.vy = 0;
    this.player.order = { type: 'IDLE' };
    this.pushEvent(
      'info',
      `${spool.isRelayJump ? 'Relay corridor' : 'Lightspeed'} engaged → ${targetStar.name} (${distanceLY.toFixed(1)} LY · ETA ${formatEta(spool.transitDuration)}).`,
    );
  }

  private crossedGulf(into: StarSystemDef): void {
    this.statsTracker.gulfsCrossed += 1;
    if (into.security !== 'CORE') this.milestonesFlags.crossedVoidGulf = true;
  }

  /** Pays a relay jump's fuel, or takes nothing and reports false. */
  private burnRelayFuel(need: number, fuelFrom?: RelayFuelSource): boolean {
    const p = this.player;
    const fill = fillRelay(p.fuel, need, fuelFrom);
    if (!fill || fill.deuterium > (p.cargo.deuterium ?? 0) || fill.credits > p.credits) {
      this.pushEvent('warn', 'Jump aborted: not enough fuel to travel on.');
      return false;
    }
    p.fuel = fill.tank;
    if (fill.deuterium > 0) {
      takeGoods(p.cargo, 'deuterium', fill.deuterium);
      this.pushEvent('info', `Used ${fill.deuterium} Deuterium Ice as fuel.`);
    }
    if (fill.credits > 0) {
      p.credits -= fill.credits;
      this.pushEvent('info', `Paid ${fill.credits.toLocaleString()} cr for fuel.`);
    }
    return true;
  }

  /** Starts a trip along several linked relays in one go. Mirrors relay_road.go on the server. */
  private startRelayRoad(route: string[], fuelFrom?: RelayFuelSource): void {
    if (fuelFrom && fuelFrom !== 'deuterium' && fuelFrom !== 'credits') return;
    if (this.expedition) {
      this.pushEvent('warn', 'Bring your rover back aboard before jumping.');
      return;
    }
    const blocked = (why: string) => this.pushEvent('warn', `Jump blocked: ${why}`);
    if (route.length > RULES.travel.maxRelayStops) return blocked(`One trip can pass at most ${RULES.travel.maxRelayStops} relays`);
    const stats = this.getComputedStats();
    const relays = this.relayEnds();
    let from = this.activeSystem.star;
    let fuel = 0;
    let seconds = 0;
    let tank = this.player.fuel;
    let deuterium = 0;
    let credits = 0;
    let covered = true;
    for (const id of route) {
      const to = this.stars.get(id);
      if (!to || id === from.id) return blocked('Unknown system');
      if (!this.isCharted(id)) return blocked(`${to.name} is uncharted`);
      if (!isRelayLinked(from, to, relays)) return blocked(`No relay link from ${from.name} to ${to.name}`);
      const leg = relayLeg(from, to, stats.fuelPerLY);
      fuel += leg.fuel;
      seconds += leg.seconds;
      const fill = fillRelay(tank, leg.fuel, fuelFrom);
      covered &&= fill !== null;
      tank = fill?.tank ?? 0;
      deuterium += fill?.deuterium ?? 0;
      credits += fill?.credits ?? 0;
      from = to;
    }
    if (!covered || deuterium > (this.player.cargo.deuterium ?? 0)) return blocked('Not enough fuel for the whole trip');
    if (credits > this.player.credits) return blocked(`Need ${credits.toLocaleString()} cr for the whole trip`);
    if (this.player.dockedStationId) this.undock();
    this.player.order = { type: 'IDLE' };
    const first = relayLeg(this.activeSystem.star, this.stars.get(route[0])!, stats.fuelPerLY);
    this.player.jumpSpool = {
      targetSystemId: route[0],
      remaining: RULES.travel.spoolSec,
      duration: RULES.travel.spoolSec,
      fuelCost: first.fuel,
      transitDuration: first.seconds,
      isRelayJump: true,
      stops: route.slice(1).map((systemId) => ({ systemId })),
      ...(fuelFrom && { fuelFrom }),
    };
    this.pushEvent('info', `Spooling Relay jump drive → ${from.name} (${route.length} jumps · ETA ${formatEta(seconds)} · ${fuel} fuel)...`);
  }

  /** Sends a ship that has reached a relay on to its next one, or reports false if it must come out here. */
  private passRelay(): boolean {
    const jt = this.player.jumpTransit!;
    const [next, ...rest] = jt.stops ?? [];
    if (!next) return false;
    const from = this.stars.get(jt.targetSystemId);
    const to = this.stars.get(next.systemId);
    if (!from || !to) return false;
    const { fuel, seconds } = relayLeg(from, to, this.getComputedStats().fuelPerLY);
    if (!isRelayLinked(from, to, this.relayEnds())) {
      this.pushEvent('warn', 'Jump aborted: the Jump Relay link closed.');
      return false;
    }
    if (!this.burnRelayFuel(fuel, jt.fuelFrom)) return false;
    if (jt.isGulfCrossing) this.crossedGulf(from);
    this.player.jumpTransit = { ...newTransit(from, to, seconds, true, rest), elapsed: jt.elapsed - jt.duration, ...(jt.fuelFrom && { fuelFrom: jt.fuelFrom }) };
    this.pushEvent('info', `Passed the relay in ${from.name}.`);
    return true;
  }

  private completeTransitArrival(): void {
    const transit = this.player.jumpTransit;
    if (!transit) return;
    const targetStar = this.stars.get(transit.targetSystemId);
    this.player.jumpTransit = null;
    if (!targetStar) return;

    this.activeSystem = this.enterSystem(targetStar);
    const entryAngle = Math.atan2(transit.fromY - targetStar.y, transit.fromX - targetStar.x);
    const arrival = RULES.map.arrivalRadius * systemScale(targetStar);
    this.player.x = Math.cos(entryAngle) * arrival;
    this.player.y = Math.sin(entryAngle) * arrival;
    this.player.vx = -Math.cos(entryAngle) * 65;
    this.player.vy = -Math.sin(entryAngle) * 65;
    this.player.angle = entryAngle + Math.PI;
    this.player.emergenceFlash = 1.0;

    const localStructure = this.structures.find((s) => s.systemId === targetStar.id);
    this.player.selectedTargetId =
      this.activeSystem.stations[0]?.id ??
      localStructure?.id ??
      this.activeSystem.derelicts[0]?.id ??
      this.activeSystem.asteroids[0]?.id ??
      null;

    if (transit.isGulfCrossing) {
      this.crossedGulf(targetStar);
      this.pushEvent(
        'success',
        `${transit.isRelayJump ? 'Relay Highway' : 'Void Gulf'} crossed! Arrived in ${targetStar.name} (${targetStar.clusterName}).`,
      );
    } else {
      this.pushEvent('info', `Arrived in ${targetStar.name}.`);
    }

    if (!hasSystemMarket(targetStar.id, this.stars, this.structures)) {
      for (const id of RESOURCE_IDS) {
        const n = this.withdraw(id, this.warehouses[targetStar.id]?.[id] ?? 0);
        if (n > 0) this.pushEvent('success', `Recovered ${n} ${RESOURCES[id].name} left here by a closed market.`);
      }
    }

    if (this.survey(targetStar)) this.addData('data', RULES.research.dataPerChart);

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
    const caps = this.getDockedCapabilities();
    const core = this.activeSystem.stations.find((s) => s.id === this.player.dockedStationId);
    const mod = this.structures.find((s) => s.id === this.player.dockedStationId && s.systemId === this.activeSystem.star.id);
    const dock = core
      ? { x: core.x, y: core.y, r: core.dockRadius }
      : mod
        ? { x: mod.x, y: mod.y, r: STRUCTURE_DOCK_RADIUS }
        : null;
    this.player.dockedStationId = null;
    if (dock) {
      this.player.x = dock.x + dock.r + 24;
      this.player.y = dock.y + 18;
      this.player.vx = 55;
      this.player.vy = 10;
      this.player.angle = 0.18;
    }
    this.pushEvent('info', `Undocked from ${caps.name || 'station'}.`);
  }

  private sellCargo(resourceId?: ResourceId, from?: 'hold' | 'warehouse'): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) {
      this.pushEvent('warn', 'Dock at Cradle Exchange or a Trade Exchange station to sell cargo.');
      return;
    }
    if (resourceId && !RESOURCES[resourceId]) return;
    if (resourceId && isMade(RESOURCES[resourceId])) {
      this.pushEvent('warn', 'The exchange does not buy things you make.');
      return;
    }

    const systemId = this.activeSystem.star.id;
    const goods = (from === 'warehouse' ? this.warehouses[systemId] : this.player.cargo) ?? {};
    const market = getOrCreateMarket(this.markets, this.activeSystem.star, this.outposts);
    let totalEarned = 0;
    let unsold = 0;

    // Relics and research data are too useful to sell without being asked to.
    for (const id of resourceId ? [resourceId] : TRADED_IDS.filter((r) => !RESOURCES[r].keep)) {
      const qty = goods[id] ?? 0;
      if (qty <= 0) continue;
      const sale = priceSale(id, market.multipliers[id], qty, this.exchangeAllowance);
      unsold += qty - sale.sold;
      if (sale.sold === 0) continue;
      if (from === 'warehouse') takeFromWarehouse(this.warehouses, systemId, id, sale.sold);
      else takeGoods(this.player.cargo, id, sale.sold);
      market.multipliers[id] = sale.multiplier;
      this.exchangeAllowance = Math.max(0, this.exchangeAllowance - sale.credits);
      totalEarned += sale.credits;
      if (RESOURCES[id].tier >= 2) this.milestonesFlags.returnedFrontierLoot = true;
    }

    if (totalEarned > 0) {
      this.player.credits += totalEarned;
      this.statsTracker.totalCreditsEarned += totalEarned;
      this.milestonesFlags.minedAndSold = true;
      this.pushEvent('success', `Sold cargo for +${totalEarned.toLocaleString()} cr.`);
    }
    if (unsold > 0) {
      this.pushEvent('warn', `The exchange has reached its limit for you: ${unsold} units unsold. Come back later.`);
    }
  }

  /** Moves goods between the hold and the warehouse here; everything that fits if units is absent. */
  private moveWarehouseGoods(resourceId: ResourceId, units: number | undefined, deposit: boolean): void {
    if (!RESOURCES[resourceId] || (units !== undefined && (!Number.isInteger(units) || units <= 0))) return;
    const systemId = this.activeSystem.star.id;
    const caps = this.getDockedCapabilities();
    const stranded = !deposit && !hasSystemMarket(systemId, this.stars, this.structures);
    if (!(caps.docked && caps.hasMarket) && !stranded) {
      this.pushEvent('warn', 'Dock at an Exchange to use its warehouse.');
      return;
    }
    const have = (deposit ? this.player.cargo : this.warehouses[systemId])?.[resourceId] ?? 0;
    const want = Math.min(have, units ?? have);
    if (want <= 0) return;
    if (deposit) {
      const n = fillWarehouse(this.warehouses, systemId, resourceId, want, this.effect('warehouse'));
      if (n > 0) takeGoods(this.player.cargo, resourceId, n);
      else this.pushEvent('warn', 'Your warehouse here is full.');
    } else if (this.withdraw(resourceId, want) === 0) {
      this.pushEvent('warn', 'Insufficient cargo capacity.');
    }
  }

  private withdraw(resourceId: ResourceId, want: number): number {
    const free = this.getComputedStats().cargoCapacity - this.getCargoUsed();
    const n = Math.max(0, Math.min(want, Math.floor((free + 1e-9) / RESOURCES[resourceId].volumePerUnit)));
    if (n > 0) {
      takeFromWarehouse(this.warehouses, this.activeSystem.star.id, resourceId, n);
      this.player.cargo[resourceId] = (this.player.cargo[resourceId] ?? 0) + n;
    }
    return n;
  }

  private buyCargo(resourceId: ResourceId, units: number): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) {
      this.pushEvent('warn', 'Dock at Cradle Exchange or a Trade Exchange station to buy cargo.');
      return;
    }
    const res = RESOURCES[resourceId];
    if (!res) return;
    if (!RESOURCES[resourceId]?.buyable) {
      this.pushEvent('warn', `The exchange does not sell ${res.name}.`);
      return;
    }
    if (!Number.isFinite(units) || !Number.isInteger(units) || units <= 0) return;

    const stats = this.getComputedStats();
    const freeVol = stats.cargoCapacity - this.getCargoUsed();
    if (units * res.volumePerUnit > freeVol + 1e-6) {
      this.pushEvent('warn', `Insufficient cargo space for ${units} ${res.shortName}.`);
      return;
    }

    const market = getOrCreateMarket(this.markets, this.activeSystem.star, this.outposts);
    const { credits: totalCost, multiplier } = pricePurchase(resourceId, market.multipliers[resourceId], units);
    if (this.player.credits < totalCost) {
      this.pushEvent('warn', `Need ${totalCost.toLocaleString()} cr to buy ${units} ${res.shortName}.`);
      return;
    }

    this.player.credits -= totalCost;
    this.player.cargo[resourceId] = (this.player.cargo[resourceId] ?? 0) + units;
    market.multipliers[resourceId] = multiplier;
    this.pushEvent('success', `Bought ${units} ${res.name} (-${totalCost.toLocaleString()} cr).`);
  }

  private deployOutpost(planetId: string): void {
    if (!this.unlockedResearch.includes('outpost_automation')) {
      this.pushEvent('warn', 'Research "Automated Extraction Rigs" first to deploy outposts.');
      return;
    }
    const star = this.activeSystem.star;
    if (!this.isCharted(star.id)) return;
    const planet = this.activeSystem.planets.find((p) => p.id === planetId);
    if (!planet) return;
    if (this.outposts.some((o) => o.planetId === planet.id)) {
      this.pushEvent('warn', `${planet.name} already hosts an outpost.`);
      return;
    }

    const cost = getOutpostDeployCost(star.security);
    if (this.player.credits < cost) {
      this.pushEvent('warn', `Need ${cost.toLocaleString()} cr to deploy outpost on ${planet.name}.`);
      return;
    }

    this.player.credits -= cost;
    const op: OutpostState = {
      id: `outpost-${this.nextOutpostId++}`,
      planetId: planet.id,
      planetName: planet.name,
      systemId: star.id,
      systemName: star.name,
      tier: 'outpost',
      primaryResource: planet.primaryResource,
      secondaryResource: planet.secondaryResource,
      richness: planet.richness,
      extractorLevel: 1,
      refineryLevel: 0,
      habitatLevel: 0,
      defenseLevel: 0,
      population: 0,
      fuelStock: 0,
      fuelCapacity: 0,
      storage: {},
      storageCapacity: RULES.outpost.baseStorage,
      extractAccumPrimary: 0,
      extractAccumSecondary: 0,
      taxPoolCredits: 0,
      ...newOutpostGround(this.planetData(planet.id)!.profile),
    };
    this.outposts.push(op);
    this.milestonesFlags.deployedOutpost = true;
    this.pushEvent('success', `Deployed Industrial Outpost on ${planet.name} (-${cost.toLocaleString()} cr).`);
  }

  private upgradeOutpost(outpostId: string, upgrade: OutpostUpgradeTrack): void {
    const op = this.outposts.find((o) => o.id === outpostId);
    if (!op) return;
    if (!['extractor', 'refinery', 'habitat', 'defense'].includes(upgrade)) return;
    if (upgrade === 'habitat' && op.tier !== 'colony') {
      this.pushEvent('warn', 'Found a colony here before expanding Habitats.');
      return;
    }

    const currentLevel =
      upgrade === 'extractor'
        ? op.extractorLevel
        : upgrade === 'refinery'
          ? op.refineryLevel
          : upgrade === 'defense'
            ? op.defenseLevel
            : op.habitatLevel;
    const maxLevel = getOutpostUpgradeMaxLevel(upgrade);
    if (currentLevel >= maxLevel) {
      this.pushEvent('info', `${upgrade} is already at max level (${maxLevel}).`);
      return;
    }

    const cost = getOutpostUpgradeCost(upgrade, currentLevel, op.buildPercent, this.effect('buildCost'));
    if (this.player.credits < cost) {
      this.pushEvent('warn', `Need ${cost.toLocaleString()} cr to upgrade ${upgrade} to L${currentLevel + 1}.`);
      return;
    }

    this.player.credits -= cost;
    op.storageCapacity += RULES.outpost.upgrades[upgrade].storagePerLevel;
    if (upgrade === 'extractor') {
      op.extractorLevel += 1;
    } else if (upgrade === 'refinery') {
      op.refineryLevel += 1;
      op.fuelCapacity = op.refineryLevel * RULES.outpost.fuelCapacityPerRefineryLevel;
    } else if (upgrade === 'defense') {
      op.defenseLevel += 1;
    } else {
      op.habitatLevel += 1;
      const star = this.stars.get(op.systemId);
      if (star) nudgeMarketTowardColonyDemand(this.markets, star, this.outposts);
    }

    this.pushEvent('success', `Upgraded ${op.planetName} ${upgrade} to L${currentLevel + 1} (-${cost.toLocaleString()} cr).`);
  }

  /** Settles an outpost's people on a hex the player has explored. Colonies from before there were maps move in for free. */
  private foundSettlement(outpostId: string, hex: number): void {
    const op = this.outposts.find((o) => o.id === outpostId);
    if (!op || op.hex !== undefined) return;
    if (op.systemId !== this.activeSystem.star.id) {
      this.pushEvent('warn', `Fly to ${op.systemName} to found a colony there.`);
      return;
    }
    const star = this.activeSystem.star;
    const moving = op.tier === 'colony';
    const cost = moving ? 0 : getSettlementCost(op.buildPercent, this.effect('buildCost'));
    if (!moving) {
      if (!this.unlockedResearch.includes('colony_habitats')) {
        this.pushEvent('warn', 'Research "Closed-Loop Colony Domes" to found colonies.');
        return;
      }
      if (star.security !== 'CORE' && !this.inRelayNetwork(op.systemId)) {
        this.pushEvent('warn', `Link ${star.name} to your Jump Relay Network before founding a colony here.`);
        return;
      }
      const limit = getColonyLimit(this.unlockedResearch);
      if (this.outposts.filter((o) => o.tier === 'colony').length >= limit) {
        this.pushEvent('warn', `You can run ${limit} colonies. Research allows more.`);
        return;
      }
    }
    const ground = this.groundOf(op.planetId, false);
    const refusal = ground ? checkSettlementHex(ground, hex, []) : 'Explore the ground with a rover before settling on it.';
    if (!ground || refusal) {
      this.pushEvent('warn', refusal!);
      return;
    }
    if (this.player.credits < cost) {
      this.pushEvent('warn', `Need ${cost.toLocaleString()} cr to found a colony on ${op.planetName}.`);
      return;
    }

    this.player.credits -= cost;
    const bonus = groundBonus(ground.surface, hex);
    op.hex = hex;
    op.siteOutput = bonus.output;
    op.siteGrowth = bonus.growth;
    if (!moving) {
      op.tier = 'colony';
      op.habitatLevel = Math.max(1, op.habitatLevel);
      op.population = Math.max(RULES.colony.startPopulation, op.population);
      op.storageCapacity += RULES.colony.storageBonus;
      scheduleColonyEvent(op, ground.profile);
      this.milestonesFlags.evolvedColony = true;
      nudgeMarketTowardColonyDemand(this.markets, star, this.outposts);
    }
    this.pushEvent('success', `Colony founded on ${op.planetName}${cost > 0 ? ` (-${cost.toLocaleString()} cr)` : ''}!`);
  }

  private resolveColonyEvent(outpostId: string, choice: number): void {
    const op = this.outposts.find((o) => o.id === outpostId);
    const option = op && getEventChoice(op, choice);
    if (!op || !option) return;
    const cost = option.credits ?? 0;
    if (this.player.credits < cost) {
      this.pushEvent('warn', `That costs ${cost.toLocaleString()} cr.`);
      return;
    }
    const { planet, profile } = this.planetData(op.planetId)!;
    const r = answerColonyEvent(op, profile, planet, choice);
    if (!r.error) this.player.credits -= cost;
    this.pushEvent(r.severity ?? 'warn', r.error ?? `${op.planetName}: ${r.message}`);
  }

  // ---- Planets and expeditions

  private planetData(planetId: string) {
    const cached = this.planetCache.get(planetId);
    if (cached) return cached;
    const star = this.stars.get(planetId.replace(/-p\d+$/, ''));
    const planet = star && hydrateStarSystem(star).planets.find((p) => p.id === planetId);
    if (!star || !planet) return undefined;
    // A planet with an outpost stays as it was before ore was spread out, so that no mine stops.
    const op = this.outposts.find((o) => o.planetId === planetId);
    if (op) {
      planet.primaryResource = op.primaryResource;
      planet.secondaryResource = op.secondaryResource;
    }
    const profile = createProfile(planetSeed(star.seed, planetId), planet, star.security);
    const made = { star, planet, profile, surface: createSurface(profile, planet, star.security) };
    this.planetCache.set(planetId, made);
    return made;
  }

  /** A planet with what the player knows of it. Without `create`, only if they have been here before. */
  private groundOf(planetId: string, create: boolean): Ground | null {
    const data = this.planetData(planetId);
    if (!data) return null;
    const epoch = Math.floor(VoidwrightSim.now() / (PLANET_RULES.rules.siteDays * 86_400_000));
    let record = this.planetRecords[planetId];
    if (!record) {
      if (!create) return null;
      record = this.planetRecords[planetId] = newRecord(data.profile, epoch);
    }
    // Nothing moves while a rover is down there.
    if (this.expedition?.planetId !== planetId) refreshRecord(record, epoch);
    const { planet, profile, surface } = data;
    const luck = (what: string) => hashString(`${profile.seed}:${what}`);
    return { planet, profile, surface, record, sites: currentSites(profile, surface, record), luck };
  }

  private isVaultOpen(planetId: string): boolean {
    const star = this.planetData(planetId)!.star;
    return this.deltas.get(star.id)?.openedVaultIds?.includes(planetId) ?? false;
  }

  private surveyPlanet(planetId: string, focus?: SurveyFocus, sector?: number): void {
    const planet = this.activeSystem.planets.find((p) => p.id === planetId);
    if (!planet) return;
    const far = Math.hypot(
      Math.cos(planet.orbitAngle) * planet.orbitRadius - this.player.x,
      Math.sin(planet.orbitAngle) * planet.orbitRadius - this.player.y,
    );
    if (!this.unlockedResearch.includes('survey_probes') && far > PLANET_RULES.rules.surveyRange) {
      this.pushEvent('warn', `Fly closer to ${planet.name} to scan it.`);
      return;
    }
    const r = survey(this.groundOf(planetId, true)!, focus, sector, researchBonus(this.unlockedResearch, 'scanPasses'));
    if (!r.error && focus) this.transferLootToPlayer({ data: PLANET_RULES.rules.surveyData });
    this.finishGround(r);
  }

  private startExpedition(planetId: string, hex: number): void {
    if (!this.activeSystem.planets.some((p) => p.id === planetId)) return;
    if (this.expedition) {
      this.pushEvent('warn', 'Your rover is already on the ground.');
      return;
    }
    const ground = this.groundOf(planetId, false);
    const r = ground ? startExpedition(ground, hex, this.effect('roverStrain')) : { error: 'Scan the planet before landing.' };
    if ('expedition' in r && r.expedition) {
      this.expedition = r.expedition;
      this.player.jumpSpool = null;
    }
    this.finishGround(r);
  }

  private driveRover(act: (g: Ground, e: Expedition) => GroundResult): void {
    const e = this.expedition;
    if (!e) return;
    this.finishGround(act(this.groundOf(e.planetId, true)!, e));
  }

  private finishGround(r: GroundResult): void {
    const e = this.expedition;
    if (r.vaultOpened && e) {
      const delta = this.deltas.get(this.activeSystem.star.id)!;
      delta.openedVaultIds = [...(delta.openedVaultIds ?? []), e.planetId];
    }
    if (r.error || r.message) this.pushEvent(r.severity ?? 'warn', (r.error ?? r.message)!);
    if (!r.ended || !e) return;
    this.expedition = null;
    if (r.ended === 'lost') {
      const fee = Math.min(this.player.credits, PLANET_RULES.rover.repairFee);
      this.player.credits -= fee;
      if (fee > 0) this.pushEvent('warn', `Rover recovery and repairs: -${fee} cr.`);
      return;
    }
    const { summary, relics } = this.transferLootToPlayer(e.haul);
    this.statsTracker.relicsRecovered += relics;
    this.pushEvent('success', summary ? `Rover back aboard with ${summary}.` : 'Rover back aboard.');
    if (haulVolume(e.haul) > 0) this.pushEvent('warn', 'Your hold is full. What did not fit was left on the ground.');
  }

  private surfaceView(): SurfaceView | null {
    const planetId = this.viewedPlanetId;
    if (!planetId || !this.activeSystem.planets.some((p) => p.id === planetId)) return null;
    const ground = this.groundOf(planetId, true)!;
    const { record } = ground;
    const settled = this.outposts.filter((o) => o.planetId === planetId && o.hex !== undefined);
    const vaultOpen = this.isVaultOpen(planetId);
    const key = [planetId, record.epoch, record.passes.length, record.used.length, vaultOpen, settled.length, record.known].join('|');
    if (this.surfaceCache?.key !== key) {
      const view = surfaceView(ground, vaultOpen, settled.map((o) => ({ hex: o.hex!, owner: 'You', mine: true })));
      this.surfaceCache = { key, view };
    }
    return this.surfaceCache.view;
  }

  private collectOutpost(outpostId: string): void {
    const op = this.outposts.find((o) => o.id === outpostId);
    if (!op || op.systemId !== this.activeSystem.star.id) return;
    const hasLoot = Object.values(op.storage).some((q) => (q ?? 0) > 0);
    if (!hasLoot) {
      this.pushEvent('info', `${op.planetName} depot is currently empty.`);
      return;
    }
    const transferred = this.transferLootToPlayer(op.storage);
    if (transferred.relics > 0) this.statsTracker.relicsRecovered += transferred.relics;
    this.pushEvent(
      transferred.summary ? 'success' : 'warn',
      transferred.summary
        ? `Collected from ${op.planetName}: ${transferred.summary}`
        : `Cargo hold full — cannot collect from ${op.planetName}.`,
    );
  }

  private refuelAtOutpost(outpostId: string): void {
    const op = this.outposts.find((o) => o.id === outpostId);
    if (!op || op.systemId !== this.activeSystem.star.id) return;
    if (op.refineryLevel <= 0 || op.fuelStock < 0.5) {
      this.pushEvent('warn', `${op.planetName} fuel depot has no refined fuel available.`);
      return;
    }
    const stats = this.getComputedStats();
    const missing = Math.max(0, stats.maxFuel - this.player.fuel);
    if (missing < 0.5) {
      this.pushEvent('info', 'Ship fuel tank is already full.');
      return;
    }
    const take = Math.min(missing, op.fuelStock);
    op.fuelStock -= take;
    this.player.fuel += take;
    this.pushEvent('success', `Refueled +${Math.round(take)} fuel from ${op.planetName} Refinery.`);
  }

  private buildStructure(name: string, grid: Record<string, GridTileType>): void {
    if (!grid || typeof grid !== 'object' || Array.isArray(grid)) return;
    const trimmed = (typeof name === 'string' ? name : '').trim().replace(/\s+/g, ' ').slice(0, 48);
    if (!trimmed) {
      this.pushEvent('warn', 'Enter a valid station name.');
      return;
    }
    const val = validateModularGrid(grid, this.unlockedResearch);
    if (!val.valid) {
      this.pushEvent('warn', `Invalid grid: ${val.errors[0]}`);
      return;
    }
    if (this.player.credits < val.totalCreditCost) {
      this.pushEvent('warn', `Need ${val.totalCreditCost.toLocaleString()} cr to construct ${trimmed}.`);
      return;
    }
    const oreCheck = this.canAffordPooledResources(val.totalOreCost, true);
    if (!oreCheck.ok) {
      this.pushEvent('warn', `Missing materials: ${oreCheck.missing.join(', ')}.`);
      return;
    }

    this.player.jumpSpool = null;
    this.player.credits -= val.totalCreditCost;
    this.consumePooledResources(val.totalOreCost, true);

    // Find clear orbital slot avoiding star and existing stations/structures
    const starR = this.activeSystem.star.starRadius;
    let sx = 0;
    let sy = 0;
    for (let attempt = 0; attempt < 120; attempt++) {
      const a = 0.7 + attempt * 0.42;
      const r = starR + 175 + (attempt % 3) * 85 + Math.floor(attempt / 15) * 170;
      sx = Math.cos(a) * r;
      sy = Math.sin(a) * r;
      const hitsCore = this.activeSystem.stations.some((s) => Math.hypot(s.x - sx, s.y - sy) < 150);
      const hitsMod = this.structures.some(
        (s) => s.systemId === this.activeSystem.star.id && Math.hypot(s.x - sx, s.y - sy) < 140,
      );
      if (!hitsCore && !hitsMod) break;
    }

    const st: ModularStructure = {
      id: `struct-${this.nextStructureId++}`,
      name: trimmed,
      systemId: this.activeSystem.star.id,
      x: sx,
      y: sy,
      grid: { ...grid },
      shield: val.maxShield,
      maxShield: val.maxShield,
      turretCooldown: 0,
      hasJumpRelay: val.hasJumpRelay,
      hasMarket: val.hasMarket,
      hasShipyard: val.hasShipyard,
      storageCapacity: val.storageCapacity,
      turretDps: val.turretDps,
      storage: {},
      relayRangeLY: val.hasJumpRelay ? RULES.travel.relayRangeLY : undefined,
    };
    this.structures.push(st);
    this.milestonesFlags.builtStructure = true;
    if (val.hasJumpRelay) {
      this.milestonesFlags.builtJumpRelay = true;
      if (st.systemId === CORE_HOME_SYSTEM_ID) {
        this.pushEvent('info', 'Note: Cradle Prime already hosts the free Core Anchor Relay. Build Relays in Frontier systems to extend the highway!');
      }
    }
    this.pushEvent('success', `Constructed ${st.name} (-${val.totalCreditCost.toLocaleString()} cr).`);
  }

  private updateStructureGrid(structureId: string, grid: Record<string, GridTileType>): void {
    if (!grid || typeof grid !== 'object' || Array.isArray(grid)) return;
    const st = this.structures.find((s) => s.id === structureId && s.systemId === this.activeSystem.star.id);
    if (!st) return;

    const val = validateModularGrid(grid, this.unlockedResearch);
    if (!val.valid) {
      this.pushEvent('warn', `Invalid grid: ${val.errors[0]}`);
      return;
    }

    const resizeCheck = canResizeStructureStorage(val, getStorageUsed(st.storage));
    if (!resizeCheck.ok) {
      this.pushEvent('warn', resizeCheck.error!);
      return;
    }

    const delta = computeGridUpgradeDeltaCost(st.grid, grid);
    if (this.player.credits < delta.credits) {
      this.pushEvent('warn', `Need ${delta.credits.toLocaleString()} cr for grid upgrade.`);
      return;
    }
    const oreCheck = this.canAffordPooledResources(delta.ore, true);
    if (!oreCheck.ok) {
      this.pushEvent('warn', `Missing materials: ${oreCheck.missing.join(', ')}.`);
      return;
    }

    this.player.jumpSpool = null;
    this.player.credits -= delta.credits;
    this.consumePooledResources(delta.ore, true);
    st.grid = { ...grid };
    st.maxShield = val.maxShield;
    st.shield = Math.min(val.maxShield, st.shield);
    if (st.hasJumpRelay !== val.hasJumpRelay) st.relayRangeLY = val.hasJumpRelay ? RULES.travel.relayRangeLY : undefined;
    st.hasJumpRelay = val.hasJumpRelay;
    st.hasMarket = val.hasMarket;
    st.hasShipyard = val.hasShipyard;
    st.storageCapacity = val.storageCapacity;
    st.turretDps = val.turretDps;
    if (val.hasJumpRelay) this.milestonesFlags.builtJumpRelay = true;
    this.pushEvent('success', `Updated ${st.name} modular grid (-${delta.credits.toLocaleString()} cr).`);
  }

  private decommissionStructure(structureId: string): void {
    const idx = this.structures.findIndex((s) => s.id === structureId);
    if (idx < 0) return;
    const st = this.structures[idx];
    const hasCargo = Object.values(st.storage).some((q) => (q ?? 0) > 0) || getStorageUsed(st.storage) > 0;
    if (hasCargo) {
      this.pushEvent('warn', 'Empty station cargo vault before recycling this station.');
      return;
    }

    if (this.player.dockedStationId === st.id) {
      this.player.dockedStationId = null;
      this.player.x = st.x + 80;
      this.player.y = st.y;
      this.player.vx = 0;
      this.player.vy = 0;
      this.player.order = { type: 'IDLE' };
    }
    if (this.player.selectedTargetId === st.id) {
      this.player.selectedTargetId = null;
    }
    if ('targetId' in this.player.order && this.player.order.targetId === st.id) {
      this.player.order = { type: 'IDLE' };
    }
    if (st.hasJumpRelay && this.player.jumpSpool?.isRelayJump && this.activeSystem.star.id === st.systemId) {
      this.player.jumpSpool = null;
    }

    this.structures.splice(idx, 1);

    const refund = computeStructureSalvageRefund(st.grid);
    this.player.credits += refund.credits;

    const stats = this.getComputedStats();
    const parts: string[] = [];
    for (const res of RESOURCE_LIST) {
      let rem = refund.ore[res.id] ?? 0;
      if (rem <= 0) continue;
      let recovered = 0;

      if (st.systemId === this.activeSystem.star.id) {
        const freeCargo = stats.cargoCapacity - this.getCargoUsed();
        const take = Math.min(rem, Math.floor((freeCargo + 1e-9) / res.volumePerUnit));
        if (take > 0) {
          this.player.cargo[res.id] = (this.player.cargo[res.id] ?? 0) + take;
          rem -= take;
          recovered += take;
        }
      }

      if (rem > 0) {
        for (const op of this.outposts) {
          if (op.systemId !== st.systemId || rem <= 0) continue;
          const freeOp = op.storageCapacity - getStorageUsed(op.storage);
          const take = Math.min(rem, Math.floor((freeOp + 1e-9) / res.volumePerUnit));
          if (take > 0) {
            op.storage[res.id] = (op.storage[res.id] ?? 0) + take;
            rem -= take;
            recovered += take;
          }
        }
      }

      if (rem > 0) {
        for (const other of this.structures) {
          if (other.systemId !== st.systemId || rem <= 0) continue;
          const freeSt = other.storageCapacity - getStorageUsed(other.storage);
          const take = Math.min(rem, Math.floor((freeSt + 1e-9) / res.volumePerUnit));
          if (take > 0) {
            other.storage[res.id] = (other.storage[res.id] ?? 0) + take;
            rem -= take;
            recovered += take;
          }
        }
      }

      if (recovered > 0) {
        parts.push(`+${recovered} ${res.shortName}`);
      }
    }

    this.pushEvent(
      'success',
      `Recycled ${st.name} (+${refund.credits.toLocaleString()} cr${parts.length ? `, ${parts.join(', ')}` : ''}).`,
    );
  }

  private effect(key: ResearchMultiplier): number {
    return researchEffect(this.unlockedResearch, key);
  }

  private queueResearch(researchId: ResearchId): void {
    const def = RESEARCH_TREE[researchId];
    const planned = (id: ResearchId) => this.unlockedResearch.includes(id) || this.researchQueue.some((j) => j.id === id);
    if (!def || planned(researchId)) return;
    const need = def.requires.find((id) => !planned(id));
    if (need) {
      this.pushEvent('warn', `Research ${RESEARCH_TREE[need].name} first.`);
      return;
    }
    if (this.researchQueue.length >= RULES.research.queueSize) {
      this.pushEvent('warn', `Your research queue is full (${RULES.research.queueSize} projects).`);
      return;
    }
    if (this.player.credits < def.costCredits) {
      this.pushEvent('warn', `${def.name} costs ${def.costCredits.toLocaleString()} cr.`);
      return;
    }
    const goods = researchGoods(def);
    const allowLocal = this.player.jumpTransit === null;
    const check = this.canAffordPooledResources(goods, allowLocal);
    if (!check.ok) {
      this.pushEvent('warn', `${def.name} needs ${check.missing.join(', ')} more in your hold or stores here.`);
      return;
    }
    this.player.credits -= def.costCredits;
    this.consumePooledResources(goods, allowLocal);
    this.researchQueue.push({ id: researchId, secLeft: def.seconds });
  }

  /** Refunds everything a project cost. Time already spent on it is lost. */
  private cancelResearch(researchId: ResearchId): void {
    if (!this.researchQueue.some((j) => j.id === researchId)) return;
    const dependent = this.researchQueue.find((j) => RESEARCH_TREE[j.id].requires.includes(researchId));
    if (dependent) {
      this.pushEvent('warn', `Cancel ${RESEARCH_TREE[dependent.id].name} first. It needs this project.`);
      return;
    }
    const def = RESEARCH_TREE[researchId];
    const goods = researchGoods(def);
    if (this.getCargoUsed() + computeCargoUsed(goods) > this.getComputedStats().cargoCapacity + 1e-9) {
      this.pushEvent('warn', 'Make room in your hold for the data you get back.');
      return;
    }
    this.player.credits += def.costCredits;
    for (const [id, n] of Object.entries(goods) as Array<[ResourceId, number]>) this.player.cargo[id] = (this.player.cargo[id] ?? 0) + n;
    this.researchQueue = this.researchQueue.filter((j) => j.id !== researchId);
  }

  private stepResearch(dt: number): void {
    for (const id of stepResearch(this.researchQueue, countLabs(this.structures), dt)) {
      this.unlockedResearch.push(id);
      this.milestonesFlags.researchedBlueprint = true;
      this.pushEvent('success', `Research finished: ${RESEARCH_TREE[id].name}. ${RESEARCH_TREE[id].effectLabel}.`);
    }
  }

  /** Puts research data in the hold, or as much of it as fits. */
  private addData(id: ResourceId, n: number): void {
    const free = this.getComputedStats().cargoCapacity - this.getCargoUsed();
    const take = Math.min(n, Math.floor((free + 1e-9) / RESOURCES[id].volumePerUnit));
    if (take > 0) this.player.cargo[id] = (this.player.cargo[id] ?? 0) + take;
  }

  private studyRelic(): void {
    if ((this.player.cargo.relic ?? 0) < 1) {
      this.pushEvent('warn', 'You need a relic in your hold.');
      return;
    }
    takeGoods(this.player.cargo, 'relic', 1);
    this.addData('data_precursor', RULES.research.dataPerRelic);
    this.pushEvent('success', `You take the relic apart and record +${RULES.research.dataPerRelic} Precursor Data.`);
  }

  /** Sets up one slot of the ship, or clears it when there is no id. */
  private tuneShip(slot: TuningSlot, id: string | null): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) {
      this.pushEvent('warn', 'Dock at an Exchange to tune your ship.');
      return;
    }
    const p = this.player;
    const def = id ? TUNINGS[id] : undefined;
    const old = p.tuning[slot];
    if ((id && def?.slot !== slot) || (old ?? null) === (id || null)) return;
    if (def && !this.unlockedResearch.includes(def.requires)) {
      this.pushEvent('warn', `Research ${RESEARCH_TREE[def.requires].name} first.`);
      return;
    }
    const cost = def ? RULES.research.tuneCredits : 0;
    if (p.credits < cost) {
      this.pushEvent('warn', `Tuning costs ${cost} cr.`);
      return;
    }
    if (def) p.tuning[slot] = def.id;
    else delete p.tuning[slot];
    const stats = this.getComputedStats();
    if (this.getCargoUsed() > stats.cargoCapacity) {
      if (old) p.tuning[slot] = old;
      else delete p.tuning[slot];
      this.pushEvent('warn', `Empty your hold to ${stats.cargoCapacity} m³ first.`);
      return;
    }
    p.credits -= cost;
    p.hull = Math.min(p.hull, stats.maxHull);
    p.shield = Math.min(p.shield, stats.maxShield);
    p.fuel = Math.min(p.fuel, stats.maxFuel);
  }

  /** Patches the hull with ferrite, away from any station. */
  private fieldRepair(): void {
    const p = this.player;
    if (!this.unlockedResearch.includes('field_repairs')) {
      this.pushEvent('warn', 'Research Field Repairs first.');
      return;
    }
    if (p.hazardDamageRate > 0 || this.activeSystem.drones.some((d) => Math.hypot(d.x - p.x, d.y - p.y) <= d.aggroRange)) {
      this.pushEvent('warn', 'Get clear of drones and hazards before making repairs.');
      return;
    }
    const per = RULES.research.hullPerFerrite;
    const { maxHull } = this.getComputedStats();
    const n = Math.min(p.cargo.ferrite ?? 0, Math.ceil((maxHull - p.hull) / per));
    if (n <= 0) {
      this.pushEvent('warn', 'You need damage to repair, and Ferrite in your hold.');
      return;
    }
    takeGoods(p.cargo, 'ferrite', n);
    p.hull = Math.min(maxHull, p.hull + n * per);
    this.pushEvent('success', `Patched the hull with ${n} Ferrite.`);
  }

  private inRelayNetwork(systemId: string): boolean {
    return isSystemInRelayNetwork(systemId, computeRelayLinks(this.relayEnds(), this.stars));
  }

  private validateFleetAssignment(
    role: AutomatedShipRole,
    homeSystemId: string,
    targetSystemId: string,
    resourceId?: ResourceId,
  ): { ok: boolean; error?: string; resolvedResource: ResourceId } {
    const home = this.stars.get(homeSystemId);
    const target = this.stars.get(targetSystemId);
    if (!home || !target) return { ok: false, error: 'Unknown star system.', resolvedResource: 'ferrite' };
    if (!this.isCharted(homeSystemId) || !this.isCharted(targetSystemId)) {
      return { ok: false, error: 'Both systems must be charted before assigning fleet ships.', resolvedResource: 'ferrite' };
    }
    const { outerLY } = RULES.galaxy;
    if (Math.max(home.distanceLY, target.distanceLY) > outerLY && !(this.inRelayNetwork(home.id) && this.inRelayNetwork(target.id))) {
      const error = `Past ${outerLY} LY from Cradle Prime, AI ships only work in systems on your relay network.`;
      return { ok: false, error, resolvedResource: 'ferrite' };
    }
    if (role === 'miner' || role === 'hauler') {
      if (!hasSystemMarket(homeSystemId, this.stars, this.structures)) {
        return { ok: false, error: `${home.name} lacks a Trade Exchange market.`, resolvedResource: 'ferrite' };
      }
    }
    if (role === 'miner') {
      const rid = resourceId ?? 'ferrite';
      if (!RESOURCES[rid] || !isResourceMineableInSystem(rid, target)) {
        return { ok: false, error: `${rid} cannot be mined by AI in ${target.name} (${target.security}).`, resolvedResource: rid };
      }
      if (!getReserve(this.reserves, target, rid)) {
        return { ok: false, error: `There is no ${RESOURCES[rid].name} in ${target.name}.`, resolvedResource: rid };
      }
      return { ok: true, resolvedResource: rid };
    }
    if (role === 'hauler') {
      const rid = resourceId ?? 'ferrite';
      if (!RESOURCES[rid] || rid === 'relic') {
        return { ok: false, error: 'AI Haulers cannot be assigned to Precursor Relics.', resolvedResource: 'ferrite' };
      }
      return { ok: true, resolvedResource: rid };
    }
    return { ok: true, resolvedResource: resourceId && RESOURCES[resourceId] ? resourceId : 'ferrite' };
  }

  private commissionFleetShip(
    role: AutomatedShipRole,
    homeSystemId: string,
    targetSystemId: string,
    resourceId?: ResourceId,
  ): void {
    const need = FLEET_RESEARCH[role];
    if (need && !this.unlockedResearch.includes(need)) {
      this.pushEvent('warn', `Research ${RESEARCH_TREE[need].name} first.`);
      return;
    }
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasShipyard) {
      this.pushEvent('warn', 'Dock at Cradle Exchange or a Shipyard Bay station to commission AI ships.');
      return;
    }
    const def = FLEET_SHIP_DEFS[role];
    if (!def) return;
    const limit = getFleetLimit(this.unlockedResearch);
    if (this.fleetShips.length >= limit) {
      this.pushEvent('warn', `You can run ${limit} AI ships. Research raises the limit.`);
      return;
    }

    const check = this.validateFleetAssignment(role, homeSystemId, targetSystemId, resourceId);
    if (!check.ok) {
      this.pushEvent('warn', check.error!);
      return;
    }
    if (this.player.credits < def.costCredits) {
      this.pushEvent('warn', `Need ${def.costCredits.toLocaleString()} cr to commission ${def.name}.`);
      return;
    }

    this.player.credits -= def.costCredits;
    const idNum = this.nextFleetShipId++;
    const inActive = targetSystemId === this.activeSystem.star.id || homeSystemId === this.activeSystem.star.id;
    const ship: AutomatedShip = {
      id: `ship-${idNum}`,
      name: `${def.name} #${idNum}`,
      role,
      homeSystemId,
      targetSystemId,
      resourceId: check.resolvedResource,
      state: role === 'miner' ? 'mining' : role === 'hauler' ? 'loading' : 'patrolling',
      cycleProgress: 0,
      cycleDuration: 
        role === 'miner'
          ? RULES.fleet.minerCycleSec
          : role === 'hauler'
            ? RULES.fleet.haulerLoadSec
            : RULES.fleet.escortPatrolSec,
      cargoCapacity: def.cargoCapacity,
      cargo: {},
      totalCreditsGenerated: 0,
      totalUnitsMoved: 0,
      x: inActive ? this.player.x + 48 : 0,
      y: inActive ? this.player.y + 24 : 0,
      angle: 0,
    };
    this.fleetShips.push(ship);
    this.milestonesFlags.commissionedFleet = true;
    this.pushEvent('success', `Commissioned ${ship.name} (-${def.costCredits.toLocaleString()} cr).`);
  }

  private reassignFleetShip(
    shipId: string,
    homeSystemId: string,
    targetSystemId: string,
    resourceId?: ResourceId,
  ): void {
    const ship = this.fleetShips.find((s) => s.id === shipId);
    if (!ship) return;
    const check = this.validateFleetAssignment(ship.role, homeSystemId, targetSystemId, resourceId ?? ship.resourceId);
    if (!check.ok) {
      this.pushEvent('warn', check.error!);
      return;
    }
    rerouteFleetShip(ship, homeSystemId, targetSystemId, this.stars, this.relayEnds(), this.effect('haulTime'));
    ship.homeSystemId = homeSystemId;
    ship.targetSystemId = targetSystemId;
    ship.resourceId = check.resolvedResource;
    this.pushEvent('info', `Reassigned ${ship.name} → ${this.stars.get(targetSystemId)?.name ?? targetSystemId}.`);
  }

  /** Scraps a waiting AI ship next to the player, who takes what they want of its cargo. The rest is lost. */
  private decommissionFleetShip(shipId: string, take: Partial<Record<ResourceId, number>>): void {
    const idx = this.fleetShips.findIndex((s) => s.id === shipId);
    if (idx < 0) return;
    const ship = this.fleetShips[idx];
    if (ship.state !== 'parked') {
      this.pushEvent('warn', `Recall ${ship.name} first.`);
      return;
    }
    if (ship.homeSystemId !== this.activeSystem.star.id) {
      this.pushEvent('warn', `Go to ${this.stars.get(ship.homeSystemId)?.name ?? ship.homeSystemId} to scrap ${ship.name}.`);
      return;
    }
    const goods = Object.entries(take) as Array<[ResourceId, number]>;
    if (goods.some(([rid, n]) => !Number.isInteger(n) || n < 0 || n > (ship.cargo[rid] ?? 0))) {
      this.pushEvent('warn', `${ship.name} does not carry that much.`);
      return;
    }
    if (this.getCargoUsed() + computeCargoUsed(take) > this.getComputedStats().cargoCapacity + 1e-9) {
      this.pushEvent('warn', 'That does not fit in your hold.');
      return;
    }
    for (const [rid, n] of goods) if (n > 0) this.player.cargo[rid] = (this.player.cargo[rid] ?? 0) + n;
    const refund = Math.round(FLEET_SHIP_DEFS[ship.role].costCredits * RULES.fleet.decommissionRefundShare);
    this.fleetShips.splice(idx, 1);
    this.player.credits += refund;
    this.pushEvent('info', `Decommissioned ${ship.name} (+${refund.toLocaleString()} cr salvage).`);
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

  /** Throws goods out of the hold for good, to make room when there is nowhere to sell them. */
  private dumpCargo(resourceId: ResourceId, units: number): void {
    if (!Number.isInteger(units) || units <= 0) return;
    if (this.player.dockedStationId) {
      this.pushEvent('warn', 'Undock before dumping cargo.');
      return;
    }
    const n = Math.min(units, this.player.cargo[resourceId] ?? 0);
    if (n <= 0) {
      this.pushEvent('warn', 'You have none of that to dump.');
      return;
    }
    takeGoods(this.player.cargo, resourceId, n);
    this.pushEvent('info', `Dumped ${n} ${RESOURCES[resourceId].name} into space.`);
  }

  private refuelAtStation(): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) return;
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
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) return;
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
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) {
      this.pushEvent('warn', 'Dock at Cradle Exchange or a Market station to purchase modules.');
      return;
    }
    const mod = MODULES[moduleId];
    if (!mod) return;
    if (this.player.ownedModules.includes(moduleId)) {
      this.equipModule(moduleId);
      return;
    }
    if (mod.builtOnly) {
      this.pushEvent('warn', `No shop sells the ${mod.name}. Make it in a workshop.`);
      return;
    }
    if (this.player.credits < mod.cost) {
      this.pushEvent('warn', `Need ${mod.cost.toLocaleString()} cr for ${mod.name}.`);
      return;
    }
    if (mod.from && !this.player.ownedModules.includes(mod.from)) {
      this.pushEvent('warn', `You need a ${MODULES[mod.from].name} to make this from.`);
      return;
    }
    const cores = { hive_core: mod.cores ?? 0 };
    if (!this.canAffordPooledResources(cores, true).ok) {
      this.pushEvent('warn', `You need ${mod.cores} Hive cores in your hold or stores here.`);
      return;
    }
    this.player.credits -= mod.cost;
    this.consumePooledResources(cores, true);
    this.player.ownedModules = [...this.player.ownedModules.filter((id) => id !== mod.from), moduleId];
    this.equipModule(moduleId);
    if (mod.tier >= 2) this.milestonesFlags.upgradedShip = true;
    this.pushEvent('success', `Purchased & fitted ${mod.name} (-${mod.cost.toLocaleString()} cr).`);
  }

  private equipModule(moduleId: string): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) return;
    const mod = MODULES[moduleId];
    if (!mod || !this.player.ownedModules.includes(moduleId)) return;
    this.player.equipped[mod.slot] = moduleId;
    const stats = this.getComputedStats();
    this.player.shield = Math.min(stats.maxShield, Math.max(this.player.shield, stats.maxShield));
    this.player.fuel = Math.min(this.player.fuel, stats.maxFuel);
  }

  /** What the player can use here: the hold, and everything they store in the system. */
  private pooled(id: ResourceId): number {
    const here = this.activeSystem.star.id;
    let have = (this.player.cargo[id] ?? 0) + (this.warehouses[here]?.[id] ?? 0);
    for (const o of [...this.outposts, ...this.structures]) if (o.systemId === here) have += o.storage[id] ?? 0;
    return have;
  }

  private startJob(makes: ResourceId, count: number, deep: boolean): void {
    const R = RULES.production;
    const recipe = RECIPES[makes];
    if (!recipe || !Number.isInteger(count) || count < 1 || count > R.maxBatch) return;
    const place = this.player.dockedStationId;
    const own = this.structures.find((s) => s.id === place && s.systemId === this.activeSystem.star.id);
    if (!place || !this.getDockedCapabilities().docked) {
      this.pushEvent('warn', 'Dock at Cradle, or at a station with the right tile, to make things.');
      return;
    }
    if (!this.unlockedResearch.includes(recipe.requires)) {
      this.pushEvent('warn', `Research ${RESEARCH_TREE[recipe.requires].name} first.`);
      return;
    }
    const hasTile = (r: RecipeDef) => !own || Object.values(own.grid).includes(r.at);
    if (!hasTile(recipe)) {
      this.pushEvent('warn', `This station has no ${GRID_TILES[recipe.at].name}.`);
      return;
    }
    if (this.jobs.filter((j) => j.place === place).length >= R.lineSize) {
      this.pushEvent('warn', `Your line here is full (${R.lineSize} jobs).`);
      return;
    }
    const plan = planJob(makes, count, deep, (id) => this.pooled(id), (r) => hasTile(r) && this.unlockedResearch.includes(r.requires));
    const short = RESOURCE_IDS.find((id) => plan.missing[id]);
    if (short) {
      this.pushEvent('warn', `${RESOURCES[makes].name} needs ${plan.missing[short]} more ${RESOURCES[short].name} in your hold or stores here.`);
      return;
    }
    if (this.player.credits < plan.fee) {
      this.pushEvent('warn', `This job costs ${plan.fee.toLocaleString()} cr.`);
      return;
    }
    this.player.credits -= plan.fee;
    this.consumePooledResources(plan.take, true);
    const seconds = plan.seconds * (own ? 1 : R.cradleTimeMult);
    this.jobs = [
      ...this.jobs,
      {
        id: Math.max(0, ...this.jobs.map((j) => j.id)) + 1,
        makes, count, place, systemId: this.activeSystem.star.id, seconds, secLeft: seconds, used: plan.take,
      },
    ];
  }

  private store(systemId: string, id: ResourceId, n: number): void {
    const goods = (this.warehouses[systemId] ??= {});
    goods[id] = (goods[id] ?? 0) + n;
  }

  /** Gives back what went in. The fee and the time are lost. */
  private cancelJob(jobId: number): void {
    const job = this.jobs.find((j) => j.id === jobId);
    if (!job) return;
    for (const [id, n] of Object.entries(job.used) as Array<[ResourceId, number]>) this.store(job.systemId, id, n);
    this.jobs = this.jobs.filter((j) => j !== job);
    this.pushEvent('info', `Cancelled ${job.count} ${RESOURCES[job.makes].name}. What went in is in your warehouse in ${this.stars.get(job.systemId)?.name}.`);
  }

  private stepJobs(dt: number): void {
    this.player.claimWaitSec = Math.max(0, this.player.claimWaitSec - dt);
    if (this.jobs.length === 0) return;
    const { left, done } = stepJobs(this.jobs, dt);
    this.jobs = left;
    for (const job of done) {
      this.store(job.systemId, job.makes, job.count);
      this.pushEvent('success', `Finished ${job.count} ${RESOURCES[job.makes].name}. In your warehouse in ${this.stars.get(job.systemId)?.name}.`);
    }
  }

  /** Turns a crate into a module, which is fitted, or into a hull to board at a shipyard. */
  private unpackGear(id: ResourceId): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) {
      this.pushEvent('warn', 'Dock at an Exchange to unpack a crate.');
      return;
    }
    const inside = RESOURCES[id]?.unpacks;
    if (!inside) return;
    const mod = MODULES[inside];
    const { name } = mod ?? HULLS[inside as HullId];
    if (this.player.ownedModules.includes(inside) || this.player.ownedHulls.includes(inside as HullId)) {
      this.pushEvent('warn', `You already own a ${name}.`);
      return;
    }
    if (this.pooled(id) < 1) {
      this.pushEvent('warn', 'You have no such crate here.');
      return;
    }
    this.consumePooledResources({ [id]: 1 }, true);
    this.milestonesFlags.upgradedShip = true;
    if (!mod) {
      this.player.ownedHulls.push(inside as HullId);
      this.pushEvent('success', `Your new ${name} is ready. Board it at a shipyard.`);
      return;
    }
    this.player.ownedModules.push(inside);
    this.equipModule(inside);
    this.pushEvent('success', `Unpacked and fitted ${name}.`);
  }

  private buyHull(hullId: PlayerState['hullId']): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasShipyard) {
      this.pushEvent('warn', 'Dock at Cradle Exchange or a Shipyard Bay station to buy hulls.');
      return;
    }
    const hull = HULLS[hullId];
    if (!hull) return;
    if (this.player.ownedHulls.includes(hullId)) {
      this.equipHull(hullId);
      return;
    }
    if (hull.builtOnly) {
      this.pushEvent('warn', `No shipyard sells the ${hull.name}. Make it in a workshop.`);
      return;
    }
    if (this.player.credits < hull.cost) {
      this.pushEvent('warn', `Need ${hull.cost.toLocaleString()} cr for ${hull.name} chassis.`);
      return;
    }
    this.player.ownedHulls.push(hullId);
    if (!this.equipHull(hullId)) {
      this.player.ownedHulls.pop(); // the cargo does not fit
      return;
    }
    this.player.credits -= hull.cost;
    this.player.hull = this.getComputedStats().maxHull;
    this.milestonesFlags.upgradedShip = true;
    this.pushEvent('success', `Commissioned ${hull.name} (${hull.role}) for -${hull.cost.toLocaleString()} cr!`);
  }

  /**
   * Moves the pilot into another hull. Damage goes with them, as a share of the whole, so that
   * swapping ships is not a free repair.
   */
  private equipHull(hullId: PlayerState['hullId']): boolean {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasShipyard) return false;
    if (!this.player.ownedHulls.includes(hullId)) return false;
    const hold = holdSize(this.player.tuning, HULLS[hullId]);
    if (this.getCargoUsed() > hold) {
      this.pushEvent('warn', `Sell cargo first: ${HULLS[hullId].name} only holds ${hold} m³.`);
      return false;
    }
    if (hullId === this.player.hullId) return true;
    const left = this.player.hull / this.getComputedStats().maxHull;
    this.player.hullId = hullId;
    const stats = this.getComputedStats();
    this.player.hull = left * stats.maxHull;
    this.player.shield = stats.maxShield;
    return true;
  }

  private buyInsurance(tierId: InsuranceTierId): void {
    const caps = this.getDockedCapabilities();
    if (!caps.docked || !caps.hasMarket) return;
    const value = this.getComputedStats().totalAssetValue;
    if (INSURANCE_POLICIES[tierId].premiumRate > 0 && value === 0) {
      this.pushEvent('warn', 'There is nothing to insure. Your starter ship is replaced for free.');
      return;
    }
    const { cost: quote, insured } = quoteInsurance(this.player, tierId, value);
    if (this.player.credits < quote) {
      this.pushEvent('warn', `Need ${quote.toLocaleString()} cr for ${INSURANCE_POLICIES[tierId].name}.`);
      return;
    }
    this.player.credits -= quote;
    this.player.insuranceTier = tierId;
    this.player.insuredFor = insured;
    this.pushEvent(
      'success',
      `Active policy: ${INSURANCE_POLICIES[tierId].name}${quote > 0 ? ` (-${quote.toLocaleString()} cr)` : ''}.`,
    );
  }

  private checkFrontierReturnMilestone(): void {
    for (const [id, qty] of Object.entries(this.player.cargo)) {
      if ((qty ?? 0) > 0 && RESOURCES[id as ResourceId]?.tier >= 2) {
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

    const fresh = hydrateStarSystem(star);
    const currentAstMap = new Map(this.activeSystem.asteroids.map((a) => [a.id, a.amount]));
    for (const baseAst of fresh.asteroids) {
      existing.asteroidAmounts[baseAst.id] = currentAstMap.get(baseAst.id) ?? 0;
    }

    existing.asteroidsAt = VoidwrightSim.now();

    const aliveDrones = new Set(this.activeSystem.drones.map((d) => d.id));
    existing.destroyedDroneIds = fresh.drones.filter((d) => !aliveDrones.has(d.id)).map((d) => d.id);
    existing.salvagedDerelictIds = this.activeSystem.derelicts.filter((d) => d.salvaged).map((d) => d.id);
    existing.returnedDerelictIds = this.activeSystem.derelicts.filter((d) => d.returned && !d.salvaged).map((d) => d.id);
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
      if (!res) continue;
      const freeVol = stats.cargoCapacity - this.getCargoUsed();
      const canTake = Math.min(available, Math.floor((freeVol + 1e-9) / res.volumePerUnit));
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

  private steerOrbit(tx: number, ty: number, orbitRadius: number, dt: number, stats: ComputedShipStats): void {
    const p = this.player;
    const dx = tx - p.x;
    const dy = ty - p.y;
    const dist = Math.max(1, Math.hypot(dx, dy));

    const radialError = Math.max(-1.6, Math.min(1.6, (dist - orbitRadius) / 26));
    const ux = dx / dist;
    const uy = dy / dist;
    const tangentWeight = dist > orbitRadius + 45 ? 0.35 : 0.72;
    const dirX = ux * radialError - uy * tangentWeight;
    const dirY = uy * radialError + ux * tangentWeight;
    const len = Math.hypot(dirX, dirY) || 1;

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
    const mod = this.structures.find((x) => x.id === targetId && x.systemId === s.star.id);
    if (mod) return mod;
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
    const fl = this.fleetShips.find((x) => x.id === targetId && getAutomatedShipVisibleSystemId(x) === s.star.id);
    if (fl) return { x: fl.x, y: fl.y };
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
      { id: 'm6', label: 'Finish a research project', done: this.milestonesFlags.researchedBlueprint },
      { id: 'm7', label: 'Deploy a Planetary Extraction Outpost', done: this.milestonesFlags.deployedOutpost },
      { id: 'm8', label: 'Construct a 5×5 Modular Orbital Station', done: this.milestonesFlags.builtStructure },
      { id: 'm9', label: 'Link a Jump Relay across a Void Gulf', done: this.milestonesFlags.builtJumpRelay },
      { id: 'm10', label: 'Commission an Automated AI Fleet Ship', done: this.milestonesFlags.commissionedFleet },
      { id: 'm11', label: 'Explore a planet and found a colony', done: this.milestonesFlags.evolvedColony },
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
      knownStars: this.starList,
      chartedSystemIds,
      clusters: this.clusters,
      outposts: this.outposts,
      structures: this.structures,
      relayLinks: computeRelayLinks(this.relayEnds(), this.stars),
      fleetShips: this.fleetShips,
      unlockedResearch: [...this.unlockedResearch],
      researchQueue: this.researchQueue,
      jobs: this.jobs,
      labs: countLabs(this.structures),
      activeMarketPrices: getMarketQuotes(this.markets, this.activeSystem.star, this.outposts),
      scanPulse: this.scanPulse,
      events: this.events,
      milestones: this.getMilestones(),
      statsTracker: { ...this.statsTracker },
      warehouses: this.warehouses,
      exchangeAllowance: Math.floor(this.exchangeAllowance),
      // Solo has no shared money supply to keep steady, so these never move.
      allowanceMax: RULES.market.allowanceMax,
      allowancePerHour: RULES.market.allowancePerHour,
      fleetLimit: getFleetLimit(this.unlockedResearch),
      fleetUnpaid: this.upkeep.unpaid,
      oreReserves: this.getFleetReserves(),
      planetInfo: Object.fromEntries(
        this.activeSystem.planets.map((p) => [p.id, planetInfo(this.planetData(p.id)!.profile, this.planetRecords[p.id])]),
      ),
      surface: this.surfaceView(),
      expedition: this.expedition,
      colonyLimit: getColonyLimit(this.unlockedResearch),
      distress: this.calls,
      nests: this.nestsKnown(),
      landmark: this.landmarkView(),
      repairedRelays: this.repairedRelays(),
      board: this.board(),
    };
  }

  private getFleetReserves(): Reserves {
    const out: Reserves = {};
    for (const ship of this.fleetShips) {
      const star = this.stars.get(ship.targetSystemId);
      const reserve = ship.role === 'miner' && star ? getReserve(this.reserves, star, ship.resourceId) : undefined;
      if (reserve) (out[ship.targetSystemId] ??= {})[ship.resourceId] = reserve;
    }
    return out;
  }

  exportSaveData(): string {
    this.persistCurrentSystemDelta();
    const deltasObj: Record<string, SystemDelta> = {};
    for (const [id, d] of this.deltas.entries()) deltasObj[id] = d;
    const marketsObj: Record<string, LocalMarketState> = {};
    for (const [id, m] of this.markets.entries()) marketsObj[id] = m;

    return JSON.stringify({
      version: 3,
      mapVersion: MAP_VERSION,
      savedAtMs: Date.now(),
      worldSeed: this.worldSeed,
      simTime: this.simTime,
      currentSystemId: this.activeSystem.star.id,
      player: {
        ...this.player,
        manualThrust: { x: 0, y: 0 },
        aim: null,
        jumpSpool: null,
      },
      deltas: deltasObj,
      outposts: this.outposts,
      structures: this.structures,
      fleetShips: this.fleetShips,
      unlockedResearch: this.unlockedResearch,
      researchQueue: this.researchQueue,
      jobs: this.jobs,
      markets: marketsObj,
      warehouses: this.warehouses,
      reserves: this.reserves,
      exchangeAllowance: this.exchangeAllowance,
      upkeep: this.upkeep,
      planetRecords: this.planetRecords,
      expedition: this.expedition,
      bounties: this.bounties,
      nests: this.nests.map((n) => n.place),
      foundNests: [...this.foundNests],
      landmarks: this.landmarkState,
      nextWreckId: this.nextWreckId,
      nextOutpostId: this.nextOutpostId,
      nextStructureId: this.nextStructureId,
      nextFleetShipId: this.nextFleetShipId,
      statsTracker: this.statsTracker,
      milestonesFlags: this.milestonesFlags,
    });
  }

  static fromSaveData(raw: string): VoidwrightSim | null {
    try {
      const data = JSON.parse(raw) as {
        version?: number;
        mapVersion?: number;
        savedAtMs?: number;
        worldSeed?: number;
        simTime?: number;
        currentSystemId?: string;
        player?: PlayerState;
        deltas?: Record<string, SystemDelta>;
        outposts?: OutpostState[];
        structures?: ModularStructure[];
        fleetShips?: AutomatedShip[];
        unlockedResearch?: ResearchId[];
        researchQueue?: ResearchJob[];
        jobs?: ProductionJob[];
        markets?: Record<string, LocalMarketState>;
        warehouses?: Warehouses;
        reserves?: Reserves;
        exchangeAllowance?: number;
        upkeep?: UpkeepState;
        planetRecords?: Record<string, PlanetRecord>;
        expedition?: Expedition | null;
        bounties?: { day: number; kills: number[] };
        nests?: NestPlace[];
        foundNests?: string[];
        landmarks?: LandmarkState;
        nextWreckId?: number;
        nextOutpostId?: number;
        nextStructureId?: number;
        nextFleetShipId?: number;
        statsTracker?: Partial<VoidwrightSim['statsTracker']>;
        milestonesFlags?: Partial<VoidwrightSim['milestonesFlags']>;
      };
      if (![1, 2, 3].includes(data.version ?? 0) || typeof data.worldSeed !== 'number' || !Number.isFinite(data.worldSeed) || !data.player || isOldMapSave(raw)) {
        return null;
      }

      const sim = new VoidwrightSim(data.worldSeed);
      sim.simTime = typeof data.simTime === 'number' && Number.isFinite(data.simTime) ? data.simTime : 0;

      if (data.deltas && typeof data.deltas === 'object') {
        sim.deltas.clear();
        for (const [id, delta] of Object.entries(data.deltas)) {
          sim.deltas.set(id, delta);
        }
      }

      sim.outposts = Array.isArray(data.outposts) ? data.outposts : [];
      sim.structures = Array.isArray(data.structures) ? data.structures : [];
      sim.fleetShips = Array.isArray(data.fleetShips) ? data.fleetShips : [];
      sim.unlockedResearch = Array.isArray(data.unlockedResearch)
        ? data.unlockedResearch.filter((id) => Boolean(RESEARCH_TREE[id]))
        : [];
      if (data.researchQueue) sim.researchQueue = data.researchQueue.filter((j) => Boolean(RESEARCH_TREE[j.id]));
      else sim.unlockedResearch = upgradeResearch(sim.unlockedResearch); // from before research took time
      if (Array.isArray(data.jobs)) sim.jobs = data.jobs.filter((j) => Boolean(RECIPES[j.makes]));
      sim.markets.clear();
      if (data.markets && typeof data.markets === 'object') {
        for (const [id, m] of Object.entries(data.markets)) {
          if (!m || typeof m.multipliers !== 'object') continue;
          const clamped = {} as Record<ResourceId, number>;
          for (const [rid, mult] of Object.entries(m.multipliers)) {
            if (RESOURCES[rid as ResourceId]) {
              clamped[rid as ResourceId] = clampMarketMultiplier(Number(mult));
            }
          }
          sim.markets.set(id, { systemId: id, multipliers: clamped });
        }
      }

      sim.warehouses = data.warehouses ?? {};
      sim.reserves = data.reserves ?? {};
      sim.exchangeAllowance = data.exchangeAllowance ?? RULES.market.allowanceMax;
      sim.upkeep = data.upkeep ?? { accum: 0, unpaid: false };
      sim.planetRecords = data.planetRecords ?? {};
      sim.expedition = data.expedition ?? null;
      sim.bounties = data.bounties ?? sim.bounties;
      if (Array.isArray(data.nests)) sim.placeNests(data.nests);
      sim.foundNests = new Set(data.foundNests ?? []);
      if (data.landmarks?.relays) sim.landmarkState = data.landmarks;
      // Outposts from before planets had surfaces.
      sim.outposts = sim.outposts
        .filter((o) => sim.planetData(o.planetId))
        .map((o) => ({ ...newOutpostGround(sim.planetData(o.planetId)!.profile), ...o }));
      for (const m of sim.markets.values()) {
        const star = sim.stars.get(m.systemId);
        if (star) m.multipliers = { ...createMarketMultipliers(star, sim.outposts), ...m.multipliers };
      }

      const targetStar =
        sim.stars.get(data.currentSystemId ?? CORE_HOME_SYSTEM_ID) ?? sim.stars.get(CORE_HOME_SYSTEM_ID)!;
      sim.activeSystem = sim.enterSystem(targetStar);
      sim.player = {
        ...sim.player,
        ...data.player,
        cargo: { ...(data.player.cargo ?? {}) },
        equipped: { ...sim.player.equipped, ...(data.player.equipped ?? {}) },
        tuning: { ...(data.player.tuning ?? {}) },
        ownedHulls: Array.isArray(data.player.ownedHulls) ? [...data.player.ownedHulls] : ['vesper'],
        ownedModules: Array.isArray(data.player.ownedModules) ? [...data.player.ownedModules] : [...sim.player.ownedModules],
        manualThrust: { x: 0, y: 0 },
        aim: null,
        jumpSpool: null,
        emergenceFlash: 0,
        jumpTransit: data.player.jumpTransit
          ? { ...data.player.jumpTransit, isRelayJump: Boolean(data.player.jumpTransit.isRelayJump) }
          : null,
      };

      // Validate dockedStationId against Core station or local modular structures
      if (sim.player.dockedStationId) {
        const validCore = sim.activeSystem.stations.some((s) => s.id === sim.player.dockedStationId);
        const validMod = sim.structures.some(
          (s) => s.id === sim.player.dockedStationId && s.systemId === sim.activeSystem.star.id,
        );
        if (!validCore && !validMod) sim.player.dockedStationId = null;
      }

      if (data.statsTracker) sim.statsTracker = { ...sim.statsTracker, ...data.statsTracker };
      if (data.milestonesFlags) sim.milestonesFlags = { ...sim.milestonesFlags, ...data.milestonesFlags };

      // Monotonic ID recovery (prevents collisions on v1 -> v2 migration!)
      let maxWreck = 0;
      for (const d of sim.deltas.values()) {
        for (const w of d.wrecks ?? []) maxWreck = Math.max(maxWreck, extractTrailingNumber(w.id));
      }
      for (const w of sim.activeSystem.wrecks) maxWreck = Math.max(maxWreck, extractTrailingNumber(w.id));
      let maxOutpost = 0;
      for (const o of sim.outposts) maxOutpost = Math.max(maxOutpost, extractTrailingNumber(o.id));
      let maxStruct = 0;
      for (const s of sim.structures) maxStruct = Math.max(maxStruct, extractTrailingNumber(s.id));
      let maxFleet = 0;
      for (const f of sim.fleetShips) maxFleet = Math.max(maxFleet, extractTrailingNumber(f.id));

      sim.nextWreckId = Math.max(1, typeof data.nextWreckId === 'number' ? data.nextWreckId : 1, maxWreck + 1);
      sim.nextOutpostId = Math.max(1, typeof data.nextOutpostId === 'number' ? data.nextOutpostId : 1, maxOutpost + 1);
      sim.nextStructureId = Math.max(1, typeof data.nextStructureId === 'number' ? data.nextStructureId : 1, maxStruct + 1);
      sim.nextFleetShipId = Math.max(1, typeof data.nextFleetShipId === 'number' ? data.nextFleetShipId : 1, maxFleet + 1);

      // Research and workshops never stop while the player is away.
      if (Number.isFinite(data.savedAtMs)) {
        const away = Math.max(0, (Date.now() - data.savedAtMs!) / 1000);
        sim.stepResearch(away);
        sim.stepJobs(away);
      }

      // Chunked offline catch-up (<= 4s per step, capped at offlineHours)
      const awaySec =
        typeof data.savedAtMs === 'number' && Number.isFinite(data.savedAtMs)
          ? Math.max(0, Math.min(RULES.player.offlineHours * 3600, (Date.now() - data.savedAtMs) / 1000))
          : 0;
      if (awaySec > 0) {
        const creditsBefore = sim.player.credits;
        const hadEmpire = sim.outposts.length > 0 || sim.fleetShips.length > 0;
        let remaining = awaySec;
        while (remaining > 1e-6) {
          const chunk = Math.min(4, remaining);
          remaining -= chunk;
          sim.simTime += chunk;
          if (sim.player.jumpTransit) {
            sim.player.jumpTransit.elapsed += chunk;
            if (sim.player.jumpTransit.elapsed >= sim.player.jumpTransit.duration && !sim.passRelay()) {
              sim.completeTransitArrival();
            }
          }
          sim.stepMacro(chunk, true);
        }
        if (awaySec >= 30) {
          const cycles = Math.min(10, Math.floor(awaySec / 30));
          for (let i = 0; i < cycles; i++) sim.replenishActiveAsteroids();
        }
        if (awaySec >= 5 && hadEmpire) {
          const deltaCr = Math.floor(sim.player.credits - creditsBefore);
          sim.pushEvent(
            'success',
            `Offline catch-up (${formatEta(awaySec)}): ${sim.outposts.length} outpost${sim.outposts.length === 1 ? '' : 's'}, ${sim.fleetShips.length} AI ship${sim.fleetShips.length === 1 ? '' : 's'}${deltaCr > 0 ? `, +${deltaCr.toLocaleString()} cr` : ''}.`,
          );
        }
      }

      sim.pushEvent('info', `Session restored in ${sim.activeSystem.star.name}.`);
      return sim;
    } catch {
      return null;
    }
  }
}
