/**
 * Core domain types for Voidwright sim-core.
 * Zero DOM dependencies — designed to run headlessly in browser, tests, or Node server workers.
 */

export type ResourceId =
  | 'ferrite'
  | 'silicate'
  | 'deuterium'
  | 'helion3'
  | 'aetherite'
  | 'relic';

export type SlotType = 'drive' | 'tank' | 'scanner' | 'shield' | 'mining' | 'weapon';

export type HullId = 'vesper' | 'kestrel' | 'aegis' | 'meridian';

export type SecurityZone = 'CORE' | 'FRONTIER' | 'DEEP_VOID';

export type HazardType = 'NONE' | 'RADIATION' | 'GRAV_SHEAR' | 'ION_STORM';

export type InsuranceTierId = 'none' | 'near_gulf' | 'deep_frontier' | 'uncharted_void';

export interface ResourceDef {
  id: ResourceId;
  name: string;
  shortName: string;
  volumePerUnit: number;
  basePrice: number;
  color: string;
  tier: 1 | 2 | 3;
  description: string;
}

export interface HullDef {
  id: HullId;
  name: string;
  role: string;
  cost: number;
  maxHull: number;
  baseSpeed: number;
  turnRate: number;
  cargoCapacity: number;
  miningSpeedMult: number;
  weaponDamageMult: number;
  shieldRegenMult: number;
  jumpRangeMult: number;
  scanRangeMult: number;
  fuelEfficiencyMult: number;
  innateHazardRating: number;
  description: string;
}

export interface ModuleDef {
  id: string;
  slot: SlotType;
  tier: 1 | 2 | 3;
  name: string;
  cost: number;
  description: string;
  jumpRangeLY?: number;
  fuelCapacity?: number;
  scanRangeLY?: number;
  shieldMax?: number;
  shieldRegen?: number;
  hazardRating?: number;
  miningYieldPerSec?: number;
  miningRange?: number;
  weaponDps?: number;
  weaponRange?: number;
  weaponFireInterval?: number;
}

export interface InsurancePolicyDef {
  id: InsuranceTierId;
  name: string;
  maxDistanceLY: number;
  premiumRate: number;
  description: string;
}

export interface StarSystemDef {
  id: string;
  name: string;
  clusterId: string;
  clusterName: string;
  x: number; // Light-years
  y: number; // Light-years
  distanceLY: number;
  starColor: string;
  starRadius: number;
  security: SecurityZone;
  hazardType: HazardType;
  hazardLevel: number; // 0 = safe, 1 = radiation, 2 = grav-shear, 3 = extreme ion/void
  hasCoreStation: boolean;
  neighbors: string[]; // Intra-cluster star links
  seed: number;
}

export interface ClusterSummary {
  id: string;
  name: string;
  cx: number;
  cy: number;
  centerX: number;
  centerY: number;
  distanceLY: number;
  security: SecurityZone;
  hazardLevel: number;
  starIds: string[];
}

export interface PlanetBody {
  id: string;
  name: string;
  orbitRadius: number;
  orbitAngle: number;
  orbitSpeed: number;
  radius: number;
  color: string;
  ringed: boolean;
  classification: string;
}

export interface AsteroidNode {
  id: string;
  name: string;
  resourceId: ResourceId;
  x: number;
  y: number;
  radius: number;
  amount: number;
  maxAmount: number;
}

export interface StationEntity {
  id: string;
  name: string;
  x: number;
  y: number;
  dockRadius: number;
  role: string;
}

export interface DroneEntity {
  id: string;
  name: string;
  variant: 'scout' | 'sentinel';
  x: number;
  y: number;
  vx: number;
  vy: number;
  angle: number;
  anchorX: number;
  anchorY: number;
  patrolRadius: number;
  aggroRange: number;
  hull: number;
  maxHull: number;
  shield: number;
  maxShield: number;
  dps: number;
  weaponRange: number;
  fireCooldown: number;
  speed: number;
  loot: Partial<Record<ResourceId, number>>;
}

export interface DerelictEntity {
  id: string;
  name: string;
  x: number;
  y: number;
  radius: number;
  salvaged: boolean;
  salvageProgress: number; // 0..1
  loot: Partial<Record<ResourceId, number>>;
}

export interface WreckEntity {
  id: string;
  name: string;
  origin: 'drone' | 'player';
  x: number;
  y: number;
  cargo: Partial<Record<ResourceId, number>>;
  createdAt: number;
}

export interface ProjectileEntity {
  id: string;
  fromPlayer: boolean;
  x: number;
  y: number;
  vx: number;
  vy: number;
  life: number;
  color: string;
  damage: number;
}

export interface BeamEffect {
  kind: 'mining' | 'salvage' | 'laser';
  x1: number;
  y1: number;
  x2: number;
  y2: number;
  color: string;
}

export interface ScanPulseEffect {
  x: number;
  y: number;
  age: number;
  duration: number;
  maxRangeLY: number;
}

export type ShipOrder =
  | { type: 'IDLE' }
  | { type: 'MOVE_TO'; x: number; y: number }
  | { type: 'ORBIT'; targetId: string; radius: number }
  | { type: 'MINE'; targetId: string }
  | { type: 'ATTACK'; targetId: string }
  | { type: 'SALVAGE'; targetId: string }
  | { type: 'DOCK'; targetId: string };

export interface ComputedShipStats {
  maxHull: number;
  maxShield: number;
  shieldRegen: number;
  maxSpeed: number;
  turnRate: number;
  cargoCapacity: number;
  maxFuel: number;
  jumpRangeLY: number;
  scanRangeLY: number;
  hazardRating: number;
  miningYieldPerSec: number;
  miningRange: number;
  weaponDps: number;
  weaponRange: number;
  weaponFireInterval: number;
  fuelPerLY: number;
  totalAssetValue: number;
}

export interface JumpTransitState {
  fromSystemId: string;
  fromSystemName: string;
  fromX: number;
  fromY: number;
  targetSystemId: string;
  targetSystemName: string;
  targetClusterName: string;
  targetX: number;
  targetY: number;
  distanceLY: number;
  elapsed: number;
  duration: number;
  isGulfCrossing: boolean;
}

export interface MiningEstimate {
  targetId: string;
  inRange: boolean;
  unitsToFillCargo: number;
  secondsToFull: number;
  secondsToDeplete: number;
  depletesBeforeFull: boolean;
}

export interface PlayerState {
  x: number;
  y: number;
  vx: number;
  vy: number;
  angle: number;
  hullId: HullId;
  ownedHulls: HullId[];
  equipped: Record<SlotType, string>;
  ownedModules: string[];
  hull: number;
  shield: number;
  fuel: number;
  credits: number;
  cargo: Partial<Record<ResourceId, number>>;
  order: ShipOrder;
  manualThrust: { x: number; y: number };
  dockedStationId: string | null;
  selectedTargetId: string | null;
  weaponCooldown: number;
  miningRemainder: number;
  insuranceTier: InsuranceTierId;
  jumpSpool: {
    targetSystemId: string;
    remaining: number;
    duration: number;
    fuelCost: number;
    transitDuration: number;
  } | null;
  jumpTransit: JumpTransitState | null;
  emergenceFlash: number;
  hazardDamageRate: number;
}

export interface SystemDelta {
  charted: boolean;
  firstChartedAt: number | null;
  asteroidAmounts: Record<string, number>;
  destroyedDroneIds: string[];
  salvagedDerelictIds: string[];
  wrecks: WreckEntity[];
}

export interface ActiveSystemState {
  star: StarSystemDef;
  planets: PlanetBody[];
  stations: StationEntity[];
  asteroids: AsteroidNode[];
  drones: DroneEntity[];
  derelicts: DerelictEntity[];
  wrecks: WreckEntity[];
  projectiles: ProjectileEntity[];
  beams: BeamEffect[];
}

export interface TelemetryEvent {
  id: number;
  time: number;
  severity: 'info' | 'success' | 'warn' | 'danger';
  message: string;
}

export interface MilestoneItem {
  id: string;
  label: string;
  done: boolean;
}

export interface SimStateSnapshot {
  worldSeed: number;
  simTime: number;
  timeScale: number;
  paused: boolean;
  currentSystemId: string;
  activeSystem: ActiveSystemState;
  player: PlayerState;
  stats: ComputedShipStats;
  cargoUsed: number;
  activeMiningEstimate: MiningEstimate | null;
  knownStars: StarSystemDef[];
  chartedSystemIds: Set<string>;
  clusters: ClusterSummary[];
  scanPulse: ScanPulseEffect | null;
  events: TelemetryEvent[];
  milestones: MilestoneItem[];
  statsTracker: {
    systemsCharted: number;
    gulfsCrossed: number;
    dronesDestroyed: number;
    relicsRecovered: number;
    totalCreditsEarned: number;
  };
}

export type SimCommand =
  | { type: 'SELECT_TARGET'; targetId: string | null }
  | { type: 'MOVE_TO'; x: number; y: number }
  | { type: 'ORBIT'; targetId: string; radius?: number }
  | { type: 'MINE'; targetId: string }
  | { type: 'ATTACK'; targetId: string }
  | { type: 'SALVAGE'; targetId: string }
  | { type: 'DOCK'; targetId: string }
  | { type: 'UNDOCK' }
  | { type: 'STOP' }
  | { type: 'MANUAL_THRUST'; x: number; y: number }
  | { type: 'SCAN_DEEP_SPACE' }
  | { type: 'JUMP_SYSTEM'; targetSystemId: string }
  | { type: 'CANCEL_JUMP' }
  | { type: 'SELL_CARGO'; resourceId?: ResourceId }
  | { type: 'REFINE_DEUTERIUM'; units?: number }
  | { type: 'REFUEL' }
  | { type: 'REPAIR_HULL' }
  | { type: 'BUY_MODULE'; moduleId: string }
  | { type: 'EQUIP_MODULE'; moduleId: string }
  | { type: 'BUY_HULL'; hullId: HullId }
  | { type: 'EQUIP_HULL'; hullId: HullId }
  | { type: 'BUY_INSURANCE'; tierId: InsuranceTierId }
  | { type: 'SET_TIME_SCALE'; scale: number }
  | { type: 'TOGGLE_PAUSE' };
