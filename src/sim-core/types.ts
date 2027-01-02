/**
 * Core domain types for Voidwright sim-core.
 * Zero DOM dependencies — designed to run headlessly in browser, tests, or Node server workers.
 */

import type { DroneVariant } from './drones';
import type { CrewView } from './crew';
import type { Captain, Letter, Settler } from './lives';
import type { Expedition, PlanetInfo, SurfaceView, SurveyFocus } from './expedition';
import type { VaultAction } from './planets';

export type ResourceId =
  | 'ferrite'
  | 'silicate'
  | 'deuterium'
  | 'helion3'
  | 'aetherite'
  | 'relic'
  | 'data'
  | 'data_industrial'
  | 'data_combat'
  | 'data_precursor'
  | 'hive_core'
  | 'biosample'
  | 'carbon'
  | 'titanite'
  | 'cobalt'
  | 'iridium'
  | 'thorium'
  | 'voidglass'
  | 'chronite'
  | 'neutronium'
  | 'plate'
  | 'glass'
  | 'coolant'
  | 'alloy'
  | 'fusion_core'
  | 'hull_frame'
  | 'circuitry'
  | 'power_unit'
  | 'life_support'
  | 'food'
  | 'consumer_goods'
  | 'medicine'
  | 'luxuries'
  | 'maintenance_parts'
  | 'packed_drive_t2'
  | 'packed_tank_t2'
  | 'packed_scanner_t2'
  | 'packed_shield_t2'
  | 'packed_mining_t2'
  | 'packed_autocannon_t2'
  | 'packed_weapon_t2'
  | 'packed_lance_t2'
  | 'packed_missiles_t2'
  | 'packed_kestrel'
  | 'lattice'
  | 'heavy_frame'
  | 'reactor_cell'
  | 'grav_coil'
  | 'keel_section'
  | 'main_reactor'
  | 'armour_belt'
  | 'packed_drive_t3'
  | 'packed_tank_t3'
  | 'packed_scanner_t3'
  | 'packed_shield_t3'
  | 'packed_mining_t3'
  | 'packed_autocannon_t3'
  | 'packed_railgun_t3'
  | 'packed_weapon_t3'
  | 'packed_missiles_t3'
  | 'packed_aegis'
  | 'packed_meridian'
  | 'packed_freighter'
  | 'packed_halberd'
  | 'packed_auger'
  | 'packed_hold_t1'
  | 'packed_armour_t1'
  | 'packed_booster_t1'
  | 'packed_thrusters_t1'
  | 'packed_hold_t2'
  | 'packed_armour_t2'
  | 'packed_booster_t2'
  | 'packed_thrusters_t2'
  | 'packed_hold_t3'
  | 'packed_armour_t3'
  | 'packed_booster_t3'
  | 'packed_thrusters_t3'
  | 'packed_ward_t2'
  | 'packed_ward_t3'
  | 'packed_lance_t4';

/** The kinds that every ship has something of, if only a free one. */
export type StarterSlot = 'drive' | 'tank' | 'scanner' | 'shield' | 'mining' | 'weapon';

export type SlotType = StarterSlot | 'hold' | 'armour' | 'booster' | 'thrusters' | 'ward';

export type HullId = 'vesper' | 'kestrel' | 'aegis' | 'meridian' | 'freighter' | 'halberd' | 'auger' | 'rampart' | 'caravan' | 'monolith' | 'haven' | 'leviathan';

export type SecurityZone = 'CORE' | 'FRONTIER' | 'DEEP_VOID';

export type HazardType = 'NONE' | 'RADIATION' | 'GRAV_SHEAR' | 'ION_STORM';

export type InsuranceTierId = 'none' | 'near_gulf' | 'deep_frontier' | 'uncharted_void' | 'outer_arms' | 'far_reaches';

export interface ResourceDef {
  id: ResourceId;
  group: 'ore' | 'refined' | 'component' | 'gear' | 'supply' | 'other';
  /** The module or hull in the crate. */
  unpacks?: string;
  /** Whether an exchange sells it. */
  buyable: boolean;
  /** Left out when selling everything. */
  keep?: boolean;
  /** Zones where AI miners can work it. */
  mineableIn: SecurityZone[];
  /** Zones where any planet can hold some of it. */
  groundIn?: SecurityZone[];
  /** The share of systems with it in their belts, for each ring. */
  spread?: Partial<Record<Ring | 'CORE', number>>;
  /** The least and most units in an asteroid, near home and past the Frontier. */
  vein?: [number, number];
  farVein?: [number, number];
  /** How long an empty vein takes to grow back. Without it, a few minutes. */
  refillHours?: number;
  /** Not on the map that the seed makes: the server places it with its secret. */
  hidden?: boolean;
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
  /** From bow to stern, as drawn. */
  length: number;
  /** How far from the centre the line reaches, fore and aft, that hits are measured to. */
  hitLine?: number;
  hitRadius: number;
  /** Takes heavy parts, holds its course and turns its guns by themselves. */
  heavy?: boolean;
  crew?: number;
  /** Credits an hour for the crew, in flight. */
  wagePerHour?: number;
  /** How a yard builds it, if no workshop does: on which tile, and how many of that yard's ships a pilot may have. Seconds count once the goods are there. */
  yard?: { requires: ResearchId; at: GridTileType; most: number; seconds: number; goods: Partial<Record<ResourceId, number>> };
  /** Ordinary ships it carries. */
  hangar?: number;
  /** Small ships change their parts aboard, and their pilots wake there after losing one. */
  home?: boolean;
  /** Friends who can dock with it. */
  docks?: number;
  /** Station tiles whose recipes it can make. */
  makes?: string[];
  /** How far ahead of the centre those guns stand. */
  gunAt?: number;
  /** Damage a second to whatever comes close. */
  pointDefence?: number;
  /** To charge a jump, if not the usual time. */
  spoolSec?: number;
  /** Hive attacks count the ship as this many pilots. */
  pilots: number;
  /** AI escorts that can fly with it, at most. */
  wing: number;
  cost: number;
  /** No shop sells it. */
  builtOnly?: boolean;
  maxHull: number;
  baseSpeed: number;
  turnRate: number;
  cargoCapacity: number;
  /** Slots for a weapon or mining lasers. */
  mounts: number;
  /** Slots for fuel tanks, cargo holds, armour, shield boosters and thrusters. */
  bays: number;
  miningSpeedMult: number;
  weaponDamageMult: number;
  /** Of the shield generator, not of boosters. */
  shieldMult: number;
  shieldRegenMult: number;
  /** Tanks add to it. */
  builtInFuel?: number;
  jumpRangeMult: number;
  scanRangeMult: number;
  fuelEfficiencyMult: number;
  innateHazardRating: number;
  description: string;
}

export interface ModuleDef {
  id: string;
  slot: SlotType;
  tier: 1 | 2 | 3 | 4;
  name: string;
  cost: number;
  /** No shop sells it. */
  builtOnly?: boolean;
  /** Only for heavy ships. */
  heavy?: boolean;
  /** Module it is made from, which is used up. */
  from?: string;
  /** Hive cores it takes. */
  cores?: number;
  description: string;
  jumpRangeLY?: number;
  fuelCapacity?: number;
  scanRangeLY?: number;
  shieldMax?: number;
  shieldRegen?: number;
  hazardRating?: number;
  /** Bay parts: what they add, and the shares of speed, turning and fuel they cost. */
  cargoBonus?: number;
  hullBonus?: number;
  speedBonus?: number;
  speedCost?: number;
  turnCost?: number;
  fuelCost?: number;
  miningYieldPerSec?: number;
  miningRange?: number;
  weaponType?: WeaponType;
  weaponDps?: number;
  weaponRange?: number;
  weaponFireInterval?: number;
  /** Missiles only. */
  magazine?: number;
}

/** Decides how a weapon behaves. Its tier decides how strong it is. */
export type WeaponType = 'autocannon' | 'railgun' | 'lance' | 'missiles';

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
  region?: string; // none near Cradle
  trait?: RegionTrait;
  /** Ores it holds whatever its own rolls say. */
  extraOres?: ResourceId[];
}

/** A band of the galaxy around Cradle Prime. */
export type Ring = 'FRONTIER' | 'DEEP_VOID' | 'OUTER_ARMS' | 'FAR_REACHES';

/** The character of a part of the outer galaxy. */
export type RegionTrait = 'rich' | 'hive' | 'ruins' | 'stormy' | 'calm' | 'quiet';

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
  region?: string;
  trait?: RegionTrait;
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
  primaryResource: ResourceId;
  secondaryResource: ResourceId;
  richness: number; // 0.85 .. 1.45 extraction yield multiplier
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

/** A heavy attack along a fixed line. It strikes at zero and lingers briefly below it, to be seen. */
export interface DroneBeam {
  angle: number;
  secLeft: number;
}

/** What others see of a named hunter. */
export interface HunterMark {
  look: string;
  scar?: boolean;
  /** Hard to see. */
  veil?: boolean;
  /** About to charge, and then charging. */
  glow?: boolean;
  rush?: boolean;
  /** Out of breath or stunned. */
  still?: boolean;
  /** Was just hit where it hurts. */
  weak?: boolean;
  flees?: boolean;
}

/** A named hunter as this pilot knows it. */
export interface HunterView {
  id: string;
  name: string;
  /** Empty until they know. */
  look: string;
  hazard: number;
  state: 'roams' | 'lair' | 'gone';
  /** The middle of its region. */
  aroundId: string;
  traces: number;
  /** They did their part in its first fight. */
  fought?: boolean;
  /** Those they know of. */
  habits: string[];
  weakness?: string;
  /** Where it is, once they know. */
  systemId?: string;
  x: number;
  y: number;
  scarBy?: string[];
  /** It is awake where they are. */
  fights?: boolean;
  /** Share of its hull. */
  hull: number;
  /** Of what earns a share in this fight, up to 1. */
  part: number;
  /** They have earned it. */
  sure?: boolean;
  backSec?: number;
}

export interface Trophy {
  name: string;
  look: string;
  hazard: number;
  ship: HullId;
  atMs: number;
}

export interface HuntView {
  /** They have opened the page. */
  seen: boolean;
  /** None until they hear of them. */
  hunters: HunterView[];
  trophies: Trophy[];
}

export interface DroneEntity {
  id: string;
  name: string;
  variant: DroneVariant;
  /** Place in its group. */
  slot?: number;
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
  beam?: DroneBeam;
  beamCooldown?: number;
  mineCooldown?: number;
  /** Until it can shoot down another missile. */
  defenceCooldown?: number;
  /** Shields do not recharge until it runs out. */
  hitDelay?: number;
  /** Hunts whoever shot it from further away until it runs out. */
  alertLeft?: number;
  hunting?: boolean;
  /** Damage done by the pilot. */
  hitByPlayer?: number;
  /** Came for an encounter, and leaves instead of returning. */
  visitor?: boolean;
  /** For visitors with nobody to hunt. */
  leaveIn?: number;
  /** Belongs to this distress call or nest, and stays until it ends. */
  callId?: string;
  /** Part of a stronghold that can't be harmed until others are gone. */
  covered?: boolean;
  /** It is a named hunter, or the image of one. */
  hunter?: HunterMark;
  /** Its shield lets through only what a capital ship shoots, until it breaks. */
  sealed?: boolean;
  /** By a Hive carrier or stronghold. There is nothing to salvage. */
  launched?: boolean;
}

/** Something worth finding that a system has. A black hole is there in place of the star. */
export type LandmarkKind = 'black_hole' | 'relay' | 'trader';

/** A cloud over a group of systems. */
export interface Nebula {
  name: string;
  x: number;
  y: number;
  radiusLY: number;
  /** When one from a supernova is gone. */
  untilMs?: number;
}

/** A swap that a lone trader has today. */
export interface TraderOffer {
  give: ResourceId;
  units: number;
  get: ResourceId;
  gets: number;
  left: number;
}

/** The landmark of the system the pilot is in. */
export interface LandmarkView {
  kind: LandmarkKind;
  name: string;
  x: number;
  y: number;
  /** What it takes to repair a relay, and what has been brought. */
  need?: Partial<Record<ResourceId, number>>;
  given?: Partial<Record<ResourceId, number>>;
  /** Most first. */
  helpers?: { id: string; name: string; units: number }[];
  repaired?: boolean;
  offers?: TraderOffer[];
  /** Credits a trader still has today to buy goods with. */
  purse?: number;
}

/** A Hive stronghold as the player sees it. Until it is found there is only a circle on the map. */
export interface Stronghold {
  id: string;
  name: string;
  /** From 1, the nearest and weakest. */
  level: number;
  /** Of its system, or of a circle it is somewhere in. */
  mapX: number;
  mapY: number;
  /** 0 once found. */
  radiusLY: number;
  /** That the player has, of those it takes. */
  clues: number;
  /** This and the rest only once found. */
  systemId?: string;
  x: number;
  y: number;
  /** While it is waking, pilots gather. */
  state: 'quiet' | 'waking' | 'fight';
  /** Until the fight, or until a quiet one can be attacked. */
  secLeft: number;
  /** 1 pylons, 2 hangars, 3 the heart. */
  phase: number;
  /** Parts left to destroy in this phase. */
  left: number;
  /** Of all parts together, from 0 to 1. */
  hull: number;
  /** Pilots who have earned a share. */
  helpers: number;
  damageDone: number;
  damageNeed: number;
  /** More drones come, as only one pilot fights. Missing from older servers. */
  alone?: boolean;
  /** The player's part of the reward as it stands, from 0 to 1. Missing from older servers. */
  share?: number;
}

/** A Hive nest as the player sees it. */
export interface HiveNest {
  id: string;
  name: string;
  systemId: string;
  level: number;
  x: number;
  y: number;
  /** While it is waking, pilots gather. */
  state: 'asleep' | 'waking' | 'waves' | 'boss';
  /** Until it wakes, or until a sleeping one can be woken. */
  secLeft: number;
  wave: number;
  waves: number;
  nextWaveIn: number;
  /** Of the carrier, from 1. */
  stage: number;
  stages: number;
  /** The carrier's. */
  hull: number;
  maxHull: number;
  /** Pilots who have earned a share. */
  helpers: number;
  damageDone: number;
  damageNeed: number;
}

/** A convoy under attack. */
export interface DistressCall {
  id: string;
  /** Decides its drones. Solo only. */
  number?: number;
  name: string;
  systemId: string;
  hazard: number;
  x: number;
  y: number;
  /** To answer. It stands still while a pilot is there. */
  secLeft: number;
  hull: number;
  maxHull: number;
  /** 0 until a pilot arrives. */
  wave: number;
  waves: number;
  nextWaveIn: number;
  credits: number;
  /** By this player. Enough of it earns the reward. */
  damageDone: number;
  damageNeed: number;
}

/** Drones attacking a pilot's holding, or on their way. */
export interface Raid {
  id: string;
  holdingId: string;
  /** Of the holding. */
  name: string;
  /** The planet or station it is at. */
  placeId: string;
  systemId: string;
  owner: string;
  mine: boolean;
  hazard: number;
  /** The defence points that would drive off what is left of it, and those there are. */
  need: number;
  points: number;
  /** A pilot's first raid takes nothing. */
  free: boolean;
  arrived: boolean;
  /** Until it arrives, and then until it is over. */
  secLeft: number;
  wave: number;
  waves: number;
  /** What it would take as things stand. */
  oreAtRisk: number;
  slower: number;
  /** With shields, those of the place, and how many are shot down until the fight is over. */
  turrets?: number;
  down?: number;
  credits: number;
  damageDone: number;
  damageNeed: number;
}

export interface RaidReport {
  name: string;
  systemId: string;
  systemName: string;
  holdingId: string;
  /** While its owner was. */
  away?: boolean;
  points: number;
  need: number;
  free?: boolean;
  /** Pilots destroyed every wave. */
  beaten?: boolean;
  /** Credits, for defences that needed no help. */
  paid?: number;
  slower?: number;
  lost?: Partial<Record<ResourceId, number>>;
}

export interface HoldingDefence {
  points: number;
  need: number;
  /** Points at full strength. */
  full?: number;
  /** For how many days it stays safe if nobody restores it. None for a place that is not safe. */
  safeDays?: number;
  /** A governor restores its defences. */
  kept?: boolean;
  credits?: number;
  parts?: number;
  boughtParts?: number;
}

export interface RaidsView {
  raids: Raid[];
  /** Minutes of play until about the next warning, and minutes if the player stays away. 0 if none will come. */
  nextMin: number;
  awayMin: number;
  /** Without any raid, after helping to destroy a stronghold. */
  peaceHours?: number;
  /** By outpost or station ID, outside the Core. The credits include parts that have to be bought. */
  holdings: Record<string, HoldingDefence>;
  /** What brings all defences that have waned, or are about to, back to full strength. */
  upkeep?: { places: number; credits: number; parts: number; boughtParts: number };
  /** Newest first. */
  reports: RaidReport[];
}

/** What is left of a raid at a holding. */
export interface RaidDamage {
  slower: number;
  /** Of work, until it is gone. */
  repairSec: number;
}

/** A job from the game's own board. */
export interface Bounty {
  title: string;
  zone: SecurityZone;
  /** Any drone if absent. */
  variants?: DroneVariant[];
  count: number;
  credits: number;
  goods: Partial<Record<ResourceId, number>>;
}

export interface BountyBoard {
  endsAtMs: number;
  jobs: (Bounty & { kills: number })[];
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
  /** Refilled with a relic since it was looted. */
  returned?: boolean;
}

export interface WreckEntity {
  id: string;
  name: string;
  origin: 'drone' | 'player';
  x: number;
  y: number;
  cargo: Partial<Record<ResourceId, number>>;
  createdAt: number;
  /** Nobody has searched it to the end yet. */
  search?: boolean;
  /** Combat Data for whoever stays beside it. */
  more?: number;
}

export interface ProjectileEntity {
  id: string;
  /** The weapon type of a player shot, or a mine. */
  kind?: WeaponType | 'mine';
  fromPlayer: boolean;
  x: number;
  y: number;
  vx: number;
  vy: number;
  life: number;
  color: string;
  damage: number;
  /** How many weapons fired it, if more than one. */
  barrels?: number;
  /** Player shots only. */
  shieldMult?: number;
  hullMult?: number;
}

export interface BeamEffect {
  kind: 'mining' | 'salvage' | 'laser' | 'lance' | 'repair';
  x1: number;
  y1: number;
  x2: number;
  y2: number;
  color: string;
  /** How many lances burn together, if more than one. */
  barrels?: number;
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
  | { type: 'MINE'; targetId: string; /** Mining by hand. */ way?: DigWay; /** The pilot aims the laser as well. */ manual?: boolean }
  | { type: 'ATTACK'; targetId: string }
  | { type: 'SALVAGE'; targetId: string }
  | { type: 'DOCK'; targetId: string };

/** The ways to mine by hand: aim and crack, or break and chase. */
export type DigWay = 'crack' | 'break';

/** A line on an asteroid with a bright spot that runs along it. Points are a distance in radii, and an angle. */
export interface DigVein {
  points: [number, number][];
  at: number;
  speed: number;
}

/** An asteroid, number 0, or a piece that broke off it. */
export interface DigRock {
  id: number;
  x: number;
  y: number;
  vx: number;
  vy: number;
  radius: number;
  turn: number;
  spin: number;
  weak: { angle: number; left: number }[];
}

export interface DigBit {
  id: number;
  x: number;
  y: number;
  vx: number;
  vy: number;
  core?: boolean;
  /** Seconds until it is lost. */
  left: number;
}

/** What a pilot who mines by hand sees. The server makes it anew ten times a second. */
export interface DigState {
  t: number;
  targetId: string;
  way: DigWay;
  veins?: DigVein[];
  turn?: number;
  spin?: number;
  /** 0 to 1. */
  heat?: number;
  /** Seconds until an overheated laser works again. */
  cut?: number;
  onVein?: boolean;
  /** The core lies open, and how large the ring is that closes on it, in radii of the asteroid. */
  core?: boolean;
  ring?: number;
  cracks?: number;
  cores?: number;
  /** The pilot has the helm. */
  near?: boolean;
  rocks?: DigRock[];
  bits?: DigBit[];
  got?: number;
  gotCores?: number;
}

/** All weapons of one type on a ship, which fire together. */
export interface Gun {
  type: WeaponType;
  count: number;
  dps: number;
  range: number;
  fireInterval: number;
  /** Missiles only, otherwise 0. */
  magazine: number;
}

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
  /** One for each type of weapon on the ship, the best first. */
  guns: Gun[];
  /** Of the best gun, as are its rate, shield and hull damage. */
  weaponType: WeaponType;
  /** Of all guns together. */
  weaponDps: number;
  /** The longest. */
  weaponRange: number;
  weaponFireInterval: number;
  /** Of the missile racks, otherwise 0. */
  magazine: number;
  fuelPerLY: number;
  /** Multiply weapon damage. */
  shieldDamage: number;
  hullDamage: number;
  totalAssetValue: number;
}

/** What covers relay jumps when the tank runs short: Deuterium in the hold, or credits. */
export type RelayFuelSource = 'deuterium' | 'credits';

/** A relay a ship travels on to without stopping at the ones before it. */
export interface RelayStop {
  systemId: string;
  tollCredits?: number;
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
  isRelayJump?: boolean;
  /** The relays still to travel on to after this jump. */
  stops?: RelayStop[];
  fuelFrom?: RelayFuelSource;
}

export interface JumpAssessment {
  canJump: boolean;
  reason: string | null;
  reasons: string[];
  distanceLY: number;
  fuelCost: number;
  transitDurationSec: number;
  durationSec: number;
  hasReturnFuel: boolean;
  isGulfCrossing: boolean;
  isRelayLinked: boolean;
  /** What a black hole takes from the hull to fling the ship there, or 0 for any other jump. */
  hullCost: number;
  /** Total toll owed to other players' Jump Relays on this route (always 0 in solo). */
  tollCredits: number;
  /** Callsigns the toll is paid to. */
  tollOwners: string[];
}

export interface MiningEstimate {
  targetId: string;
  inRange: boolean;
  unitsToFillCargo: number;
  secondsToFull: number;
  secondsToDeplete: number;
  depletesBeforeFull: boolean;
}

export type CoreSlot = 'drive' | 'shield' | 'scanner';

/** One ship of a pilot. An empty string or missing part means the free starter module does the work. */
export interface Ship {
  id: number;
  chassis: HullId;
  core: Partial<Record<CoreSlot, string>>;
  mounts: string[];
  bays: string[];
  /** Only while parked: the pilot has those of the ship being flown. */
  tuning?: PlayerState['tuning'];
  /** Share of the hull that is missing, only while parked. */
  damage?: number;
  /** Its policy, only while parked and if it has one. */
  insuranceTier?: InsuranceTierId;
  insuredFor?: number;
  /** Where a heavy ship waits while its pilot flies another. */
  place?: ShipPlace;
  /** The ships in its hangar, the last one to come in at the end. */
  carries?: number[];
  /** Down on a planet with a crew, or on its way. */
  away?: boolean;
  /** Hired for a heavy ship. */
  crew?: number;
  /** Beaten, and of no use until it is repaired. */
  crippled?: boolean;
  /** Who brought parts when it was built. */
  helpers?: Array<{ id: string; name: string; units: number }>;
}

/** Where a heavy ship was left, with what is aboard. */
export interface ShipPlace {
  systemId: string;
  /** Where it is moored. */
  stationId?: string;
  x: number;
  y: number;
  angle: number;
  fuel: number;
  cargo: Partial<Record<ResourceId, number>>;
  /** While it is still in the fight that its pilot left. */
  fight?: { left: number; shield: number; maxHull: number };
}

/** A heavy ship without its pilot, as everyone in the system sees it. */
/** A ship being built, in stages from 0. */
export interface ShipSite {
  id: number;
  chassis: HullId;
  systemId: string;
  stationId: string;
  given: Partial<Record<ResourceId, number>>;
  stage: number;
  secLeft: number;
  open: boolean;
  helpers?: Array<{ id: string; name: string; units: number }>;
}

export interface Vessel {
  id: string;
  ownerId: string;
  callsign: string;
  shipId: number;
  hullId: HullId;
  x: number;
  y: number;
  angle: number;
  stationId?: string;
  mounts: string[];
  bays: string[];
  crippled?: boolean;
  /** The share of its hull that is left, while it is under attack. */
  hull?: number;
  /** Only of a ship being built. */
  siteId?: number;
  stage?: number;
  open?: boolean;
  missing?: Partial<Record<ResourceId, number>>;
}

/** What is in every place of a ship. */
export type ShipLayout = Pick<Ship, 'core' | 'mounts' | 'bays'>;

/** A layout for one chassis under a name, unique for that chassis. It holds no parts. */
export interface Build extends ShipLayout {
  name: string;
  chassis: HullId;
}

/** A core slot by its name, or a numbered mount or bay. */
export interface PartPlace {
  slot: CoreSlot | 'mount' | 'bay';
  index: number;
}

export interface PlayerState {
  /** People aboard who fled from a star about to burst. Missing on older servers. */
  settlers?: number;
  shipId: number;
  ships: Ship[];
  /** Spare modules, by how many. */
  parts: Record<string, number>;
  /** Missing from servers from before there were builds. */
  builds?: Build[];
  x: number;
  y: number;
  vx: number;
  vy: number;
  angle: number;
  hullId: HullId;
  ownedHulls: HullId[];
  equipped: Record<StarterSlot, string>;
  ownedModules: string[];
  tuning: Partial<Record<TuningSlot, string>>;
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
  /** Set while mining by hand. */
  dig?: DigState | null;
  /** Set while flying in combat mode. */
  aim: { angle: number; firing: boolean; /** The drone that the guns of a heavy ship follow, instead of the angle. */ targetId?: string } | null;
  /** The course a heavy ship holds, and the share of full speed. */
  helm?: { angle: number; speed: number } | null;
  /** Where the guns of a heavy ship point. */
  gunAngle?: number;
  /** Seconds left of bracing, and until a heavy ship can brace again. */
  brace?: number;
  braceWait?: number;
  /** The crew of a heavy ship is waiting for its wages, and works less. */
  unpaid?: boolean;
  openDocks?: boolean;
  /** Friends may dock, if not everyone may. */
  friendsDock?: boolean;
  /** Big ships being built. */
  sites?: ShipSite[];
  /** Player IDs of those who may dock with this pilot's ship. */
  invited?: string[];
  /** 0 to 1. */
  weaponHeat: number;
  overheated: boolean;
  coolDelay: number;
  /** 0 to 1. A lance does more damage the longer it stays on target. */
  lanceFocus: number;
  /** Left in the rack, in part while one is rebuilt. */
  missiles: number;
  /** Shields recharge slowly until it runs out. */
  hitDelay: number;
  miningRemainder: number;
  /** Of the ship being flown. */
  insuranceTier: InsuranceTierId;
  /** Ship value when it was insured. 0 for a policy from before payouts in credits. */
  insuredFor: number;
  /** Seconds until insurance pays again for a ship like the one being flown. */
  claimWaitSec: number;
  jumpSpool: {
    targetSystemId: string;
    remaining: number;
    duration: number;
    fuelCost: number;
    transitDuration: number;
    isRelayJump?: boolean;
    /** What a fling by a black hole takes from the hull on departure. */
    hullCost?: number;
    /** The relays to travel on to after the first jump. */
    stops?: RelayStop[];
    fuelFrom?: RelayFuelSource;
  } | null;
  jumpTransit: JumpTransitState | null;
  /** The small ship that flies a crew between the big one and a planet. */
  boat?: { hullId: HullId; x: number; y: number; angle: number } | null;
  emergenceFlash: number;
  hazardDamageRate: number;
  /** Where the risk was built up. */
  ambushSystemId: string;
  /** 0 to 1. */
  ambushRisk: number;
  /** Seconds until drones arrive, 0 if none are coming. */
  ambushIn: number;
  /** Seconds spent beside the wreck that is being searched. */
  salvageSec?: number;
  /** 0 to 1: how much the Hive knows of a capital ship. */
  notice: number;
  /** Seconds until its carrier arrives, 0 if none is coming. */
  noticeIn: number;
}

export interface SystemDelta {
  charted: boolean;
  firstChartedAt: number | null;
  asteroidAmounts: Record<string, number>;
  asteroidsAt?: number; // Unix ms at which the amounts were right
  destroyedDroneIds: string[];
  salvagedDerelictIds: string[];
  returnedDerelictIds?: string[];
  returnedDroneIds?: string[]; // came back once, so they carry no relic
  openedVaultIds?: string[]; // planets whose vault has been emptied for good
  wrecks: WreckEntity[];
}

export type OutpostTier = 'outpost' | 'colony';
export type OutpostUpgradeTrack = 'extractor' | 'refinery' | 'defense';

/** Stands on one hex of a colony. The Hub is not in the list, as every colony has one. */
export interface Building {
  hex: number;
  kind: string;
  level: number;
}

/** What a colony's buildings add up to. */
export interface ColonyWorks {
  homes: number;
  jobs: number;
  powerMade: number;
  powerUsed: number;
  levels: number;
  mines: Partial<Record<ResourceId, number>> | null; // units an hour with everyone at work
  data: number;
  food?: number;
  morale: number;
  hazard: number;
}

/** Who runs a colony for its owner. Times are in days. */
export interface Governor {
  type: string;
  name: string;
  served: number;
  since: number; // days since the last council
  trust?: number;
  missed?: boolean; // a council was late, and none has been on time since
  agenda?: string[]; // questions of the council that can be held now
  home?: string; // the colony where they live and hold councils, in the others that they run
}

/** A monument as everyone sees it. One in a colony has its planet, and no place in space. */
/** A colony run by NPCs, for the star map. */
export interface SettledSystem {
  systemId: string;
  name: string;
  stage: number;
  /** For what it builds this week. */
  wants?: ResourceId[];
}

export interface MonumentView {
  systemId: string;
  kind: string;
  by: string;
  x: number;
  y: number;
  planetId?: string;
}

/** A grand project, begun or finished. */
export interface ProjectState {
  kind: string;
  hex: number; // its middle
  credits?: number;
  given?: Partial<Record<ResourceId, number>>;
  done?: boolean;
}

/** A colony's spaceport, where ships land. */
export interface PortState {
  hex: number; // its middle
  level: number;
  access?: AccessMode; // everyone, if left out
  tax?: number;
}

export interface OutpostState {
  port?: PortState;
  id: string;
  planetId: string;
  planetName: string;
  systemId: string;
  systemName: string;
  tier: OutpostTier;
  primaryResource: ResourceId;
  secondaryResource: ResourceId;
  richness: number;
  extractorLevel: number; // 1..4
  refineryLevel: number; // 0..3 (generates fuel depot & boosts extraction)
  defenseLevel: number; // 0..3
  population: number; // Grows in Living Colonies
  fuelStock: number;
  fuelCapacity: number;
  storage: Partial<Record<ResourceId, number>>;
  storageCapacity: number;
  extractAccumPrimary: number;
  extractAccumSecondary: number;
  taxPoolCredits: number;
  buildPercent: number; // what building costs here
  hex?: number; // where a colony was founded
  siteGrowth: number; // percent, from the ground around it
  stage?: number; // of a colony: camp, settlement, town
  buildings?: Building[];
  roads?: number[];
  project?: ProjectState;
  monument?: { kind: string; hex: number };
  works?: ColonyWorks; // a server from before buildings sends none
  supplied?: Partial<Record<ResourceId, number>>; // the needs that are met
  short?: Partial<Record<ResourceId, number>>; // hours without a need, which count back once it is met
  delivery?: { own: boolean; buy: boolean; keep: number };
  morale: number; // 0..100
  /** How many from the owner's crew live there. */
  settled?: number;
  boostPercent: number; // a temporary change in output
  boostSec: number;
  eventCount: number;
  nextEventSec: number;
  event?: { id: string; secLeft: number }; // waiting for the owner's decision
  governor?: Governor;
  standIn?: object; // the governor is only there while the owner is away
  ownHand?: boolean; // the owner answered the last event
  margin?: number; // percent that whoever runs it adds to ore, food, data and wages
  neglect?: number; // 100 less the condition
  partLeft?: number; // of the maintenance part in use
  noParts?: boolean;
  noLeader?: boolean;
  raided?: RaidDamage;
  /** A ship's ward in its Storm Shield. */
  ward?: string;
  speciality?: string; // what it is for
  nextSpeciality?: string;
  specialitySec?: number; // until it changes to the next
  plan?: BuildPlan; // what its governor builds
  region?: RegionTrait; // around it
  systems?: boolean; // its owner knows Caretaker Systems
  variety?: number; // morale, from colonies for other things under the same governor
}

/** What a governor builds in a colony, and how far they are. */
export interface BuildPlan {
  id: string;
  budget: number; // credits a day
  saved?: number; // that they may still spend
  state?: 'saving' | 'goods' | 'credits' | 'waiting' | 'done' | 'room' | 'worn';
  kind?: string; // the building that comes next
  level?: number;
  cost?: number;
  lacks?: Partial<Record<ResourceId, number>>;
}

export type GridTileType =
  | 'core'
  | 'reactor'
  | 'relay'
  | 'vault'
  | 'market'
  | 'shield'
  | 'turret'
  | 'shipyard'
  | 'lab'
  | 'refinery'
  | 'assembly'
  | 'dry_dock'
  | 'great_slip';

export interface GridTileDef {
  type: GridTileType;
  name: string;
  short: string;
  color: string;
  costCredits: number;
  costOre: Partial<Record<ResourceId, number>>;
  powerDelta: number; // + generates power, - draws power
  storageBonus?: number;
  shieldBonus?: number;
  turretDps?: number;
  requiresResearch?: ResearchId;
  maxPerStructure?: number;
  description: string;
}

export interface StructureValidation {
  valid: boolean;
  errors: string[];
  tileCount: number;
  powerGenerated: number;
  powerDraw: number;
  netPower: number;
  hasJumpRelay: boolean;
  hasMarket: boolean;
  hasShipyard: boolean;
  storageCapacity: number;
  maxShield: number;
  turretDps: number;
  totalCreditCost: number;
  totalOreCost: Partial<Record<ResourceId, number>>;
}

export interface ModularStructure {
  id: string;
  name: string;
  systemId: string;
  x: number;
  y: number;
  grid: Record<string, GridTileType>; // Keyed by "gx,gy" in [0..4, 0..4], center "2,2" is 'core'
  shield: number;
  maxShield: number;
  turretCooldown: number;
  hasJumpRelay: boolean;
  hasMarket: boolean;
  hasShipyard: boolean;
  storageCapacity: number;
  turretDps: number;
  /** Only of a spaceport: where it is, and its level. It moves with the planet, so `x` and `y` mean nothing. */
  planetId?: string;
  level?: number;
  storage: Partial<Record<ResourceId, number>>;
  /** What the owner takes from sales between players here (multiplayer). */
  marketTaxPercent?: number;
  /** How far the relay links. None for one built before links had a limit. */
  relayRangeLY?: number;
  raided?: RaidDamage;
}

export type ResearchId =
  | 'deposit_analysis'
  | 'fleet_ai'
  | 'deep_refining'
  | 'colony_specialisation'
  | 'field_repairs'
  | 'basic_refining'
  | 'component_assembly'
  | 'fusion_assembly'
  | 'light_hull_yards'
  | 'heavy_hull_yards'
  | 'shielded_holds'
  | 'explorer_hull_yards'
  | 'freight_hull_yards'
  | 'sectional_hulls'
  | 'frigate_keels'
  | 'dry_docks'
  | 'heavy_drives'
  | 'heavy_batteries'
  | 'cruiser_keels'
  | 'hangar_decks'
  | 'great_slips'
  | 'belt_armour'
  | 'fortified_outposts' | 'siege_shielding'
  | 'escort_wing' | 'wing_command'
  | 'capital_keels' | 'grand_reactors' | 'fleet_command' | 'leviathan'
  | 'grav_forging'
  | 'freight_handling'
  | 'module_tuning'
  | 'auxiliary_slot'
  | 'signal_triangulation'
  | 'survey_probes'
  | 'anomaly_mapping'
  | 'voidglass_wards'
  | 'neutronium_wards'
  | 'quiet_running'
  | 'precursor_overdrive'
  | 'target_analysis'
  | 'point_defence'
  | 'patrol_escorts'
  | 'damage_types'
  | 'outpost_automation'
  | 'surface_engineering'
  | 'colony_habitats'
  | 'extreme_habitats'
  | 'hostile_suits'
  | 'brokerage'
  | 'jump_relay_tech'
  | 'automated_freight';

export type ResearchBranch = 'industry' | 'shipwright' | 'exploration' | 'defence' | 'planetary' | 'commerce';

/** What research can multiply, and what it can allow more of. */
export type ResearchMultiplier =
  | 'mining' | 'jumpRange' | 'scanRange' | 'weapon' | 'damageTaken' | 'output' | 'buildCost' | 'warehouse' | 'droneSight' | 'roverStrain' | 'haulTime' | 'heavySpool' | 'raidStrength' | 'raidWarning';
export interface HoldingCosts {
  administration: number;
  /** What one more colony would add, near Cradle. */
  nextColony: number;
  outposts: number;
  /** Those beyond the free ones have stopped. */
  unpaid: boolean;
  /** Why no colony can be founded in the current system. */
  noRoom?: string;
  /** Colonies that neglect took from this player lately. */
  lost?: LostColony[];
  /** Credits put aside for maintenance parts. */
  fund?: number;
}

export interface LostColony {
  id: string;
  planetId: string;
  planetName: string;
  systemId: string;
  systemName: string;
  /** That it gave itself, if it did not fall into ruin. */
  name?: string;
  daysLeft: number; // to settle its ruins, or to win it back
  trust?: number; // of 100
  wants?: Partial<Record<ResourceId, number>>; // points for each unit
  wantsLeft?: number; // points today
  blocked?: boolean; // by another colony of the player on the planet
  /** Drones to destroy, if it names no goods. */
  job?: { resourceId?: ResourceId; need: number; done: number; hoursLeft: number };
}

export type ResearchBonus = 'fleetSlots' | 'scanPasses' | 'marketOrders' | 'relicSignals' | 'landerSlots' | 'crewRoster' | 'crewCamps' | 'cargoSaved' | 'defencePoints';

export interface ResearchDef {
  id: ResearchId;
  name: string;
  costCredits: number;
  costRelics: number;
  branch: ResearchBranch;
  tier: number;
  /** Projects that must be finished or queued first. */
  requires: ResearchId[];
  seconds: number;
  data: Partial<Record<ResourceId, number>>;
  effects?: Partial<Record<ResearchMultiplier | ResearchBonus, number>>;
  summary: string;
  effectLabel: string;
}

/** How one thing is made. */
export interface RecipeDef {
  makes: ResourceId;
  /** The station tile that can make it. Cradle makes everything. */
  at: 'refinery' | 'assembly' | 'shipyard';
  seconds: number;
  needs: Partial<Record<ResourceId, number>>;
  requires: ResearchId;
}

/** A batch being made, already paid for. Only the first at each place makes progress. */
export interface ProductionJob {
  id: number;
  makes: ResourceId;
  count: number;
  /** The station. */
  place: string;
  systemId: string;
  seconds: number;
  secLeft: number;
  /** Given back if it is cancelled. */
  used: Partial<Record<ResourceId, number>>;
}

/** A project in the queue, already paid for. Only the first one makes progress. */
export interface ResearchJob {
  id: ResearchId;
  secLeft: number;
}

export type TuningSlot = 'drive' | 'shield' | 'mining' | 'weapon' | 'ammo' | 'auxiliary';
export type TuningStat =
  | 'jumpRange' | 'fuelPerLY' | 'maxShield' | 'shieldRegen' | 'miningYield' | 'miningRange' | 'weaponDps' | 'weaponRange'
  | 'shieldDamage' | 'hullDamage' | 'cargo' | 'maxHull' | 'maxSpeed';

/** One way to set up a ship. Each slot takes one at a time. */
export interface TuningDef {
  id: string;
  slot: TuningSlot;
  requires: ResearchId;
  name: string;
  text: string;
  effects: Partial<Record<TuningStat, number>>;
}

export type AutomatedShipRole = 'miner' | 'hauler' | 'escort';

export interface AutomatedShipDef {
  role: AutomatedShipRole;
  name: string;
  costCredits: number;
  cargoCapacity: number;
  speed: number;
  weaponDps: number;
  weaponRange: number;
  description: string;
}

export interface AutomatedShip {
  id: string;
  name: string;
  role: AutomatedShipRole;
  homeSystemId: string;
  targetSystemId: string;
  resourceId: ResourceId;
  state: 'mining' | 'loading' | 'transit_out' | 'unloading' | 'transit_back' | 'patrolling' | 'idle' | 'recalled' | 'parked' | 'joining' | 'wing';
  cycleProgress: number; // 0..1 within current macro phase
  cycleDuration: number; // seconds for current phase
  cargoCapacity: number;
  cargo: Partial<Record<ResourceId, number>>;
  totalCreditsGenerated: number;
  totalUnitsMoved: number;
  // Hydrated visual coordinates when inside active system
  x: number;
  y: number;
  angle: number;
  fireCooldown?: number;
  damage?: number; // share of its hull lost, 0 to 1, for an escort that flies along
}

/** The deep deposit of one resource in one system, worked by AI miners. */
export interface OreReserve {
  left: number;
  max: number;
}

export interface MarketQuote {
  sellPrice: number;
  buyPrice: number;
  multiplier: number;
}

export interface RelayLink {
  fromSystemId: string;
  toSystemId: string;
  distanceLY: number;
}

export interface RemotePeerState {
  playerId: string;
  callsign: string;
  hullId: HullId;
  x: number;
  y: number;
  vx: number;
  vy: number;
  angle: number;
  shield: number;
  maxShield: number;
  hull: number;
  maxHull: number;
  dockedStationId: string | null;
  /** What shows on the ship. Missing from a server older than this. */
  mounts?: string[];
  bays?: string[];
  factionId?: string;
  /** Of a heavy ship. */
  gunAngle?: number;
}

export interface SharedModularStructure extends ModularStructure {
  ownerId: string;
  ownerCallsign: string;
  accessMode: AccessMode;
  tollCredits: number;
}

export interface SystemDiscovery {
  systemId: string;
  firstChartedBy: string;
  firstChartedAtMs: number;
}

export interface MarketOrder {
  id: string;
  systemId: string;
  ownerId: string;
  ownerCallsign: string;
  side: 'buy' | 'sell';
  resourceId: ResourceId;
  price: number;
  quantity: number;
  remaining: number;
  createdAtMs: number;
}

/** Trades between players in one resource and system on one UTC day. */
/** An offer on the exchange, as seen from the station you are docked at. */
export interface ExchangeOffer {
  /** Starts with "colony:" when an NPC colony made it. */
  id: string;
  systemId: string;
  systemName: string;
  ownerId: string;
  owner: string;
  price: number;
  units: number;
  /** Credits for each unit, paid by whoever accepts the offer. */
  delivery: number;
}

/** The best offers for one good, counting delivery. */
export interface OfferBook {
  /** What others want to buy. */
  buy?: ExchangeOffer[];
  sell?: ExchangeOffer[];
}

export interface TradeDay {
  dayMs: number;
  units: number;
  value: number;
}

export interface ContractItem {
  id: string;
  /** 'haul' asks for goods to be supplied. 'move' moves goods of the issuer. */
  kind: 'haul' | 'bounty' | 'chart' | 'escort' | 'move';
  issuerId: string;
  issuerCallsign: string;
  assigneeId: string | null;
  assigneeCallsign: string | null;
  originSystemId: string;
  targetSystemId: string;
  resourceId?: ResourceId;
  quantity?: number;
  rewardCredits: number;
  collateralCredits: number;
  status: 'open' | 'accepted' | 'completed' | 'cancelled';
  title: string;
  createdAtMs: number;
  /** Of a 'move', like the rest. */
  loaded?: number;
  delivered?: number;
  dueAtMs?: number;
  /** What a hauler's record must show: jobs delivered, and the percentage of all they took. */
  leastDone?: number;
  leastKept?: number;
  assigneeRecord?: HaulRecord;
}

export interface HaulRecord {
  done: number;
  missed: number;
}

/** A job to move goods between two NPC colonies. */
export interface HaulJob {
  id: string;
  fromSystemId: string;
  toSystemId: string;
  /** Names of the colonies. */
  from: string;
  to: string;
  /** Passengers are no goods, and have none. */
  resourceId?: ResourceId;
  quantity: number;
  loaded: number;
  delivered: number;
  rewardCredits: number;
  /** Once it is taken. */
  dueAtMs?: number;
  /** Only of passengers: who they are, whether they join a colony of the pilot, and the spaceport they go to. They have no `resourceId`. */
  group?: string;
  settle?: boolean;
  toStationId?: string;
}

export interface HaulView {
  /** The jobs at the station where the pilot is docked. */
  offers: HaulJob[];
  taken: HaulJob[];
  record: HaulRecord;
  atOnce: number;
  /** Where to load or unload in this system, for jobs of colonies. `ready` once the ship is there. */
  stop?: { planetId: string; stationId?: string; ready: boolean };
  /** Colonies give the pilot no jobs until then. */
  barredUntilMs?: number;
}

export interface BlueprintCopy {
  id: string;
  hash: string;
  name: string;
  creatorCallsign: string;
  grid: Record<string, GridTileType>;
  runsRemaining: number;
  maxRuns: number;
}

export interface ChatMessage {
  id: string;
  channel: 'system' | 'global' | 'wing';
  systemId: string;
  fromPlayerId: string;
  fromCallsign: string;
  text: string;
  ts: number;
}

/** Who may dock at a station and use its relay, besides its owner. */
export type AccessMode = 'PUBLIC' | 'FRIENDS' | 'PRIVATE';

/** A friend, or somebody who asks to be one. */
export interface Friend {
  playerId: string;
  callsign: string;
  online?: boolean;
  /** Where a friend is who is online and doesn't hide it. */
  systemId?: string;
}

/** Someone whose chat this player does not want to see. */
export interface BlockedPilot {
  playerId: string;
  callsign: string;
}

export type ReportReason = 'abuse' | 'spam' | 'other' | 'danger';

export interface MultiplayerSnapshotExt {
  playerId: string;
  callsign: string;
  onlineCount: number;
  /** Seconds until out of combat; leaving before then strands the ship in space. */
  combatSecondsLeft?: number;
  serverTickHz: number;
  peers: RemotePeerState[];
  sharedStructures: SharedModularStructure[];
  discoveries: Record<string, SystemDiscovery>;
  contracts: ContractItem[];
  bpcs: BlueprintCopy[];
  chat: ChatMessage[];
  /** Missing on a server older than blocking and reporting. */
  blocked?: BlockedPilot[];
  /** Missing on a server older than friends, like the next one. */
  friends?: Friend[];
  /** Who waits for an answer. */
  friendAsks?: Friend[];
  /** Looks offline to friends. */
  hideWhere?: boolean;
  /** Who flies with this pilot. Missing if nobody does. */
  wing?: Wing;
  /** What others wrote in wings that this pilot left in the last half hour, to report. */
  wingPast?: ChatMessage[];
  /** Who asks this pilot to fly along. Missing on a server older than wings. */
  wingAsks?: WingAsk[];
  /** Has no password, so can only read what others write. Missing on an older server, like the next three. */
  guest?: boolean;
  /** Has to accept the rules before writing or naming anything. */
  mustAccept?: boolean;
  /** The operator took the callsign away. */
  mustRename?: boolean;
  chatClosed?: boolean;
  /** Missing on an older server. */
  notices?: Notice[];
  /** The server can send messages to phones. */
  push?: boolean;
  /** Until when a new guest can give others nothing. Missing for everyone else. */
  giftsFromMs?: number;
}

/** The part of it that wings need. */
export type WingView = Pick<MultiplayerSnapshotExt, 'playerId' | 'callsign' | 'peers' | 'wing' | 'wingAsks' | 'friends' | 'blocked'>;

export type WingCallKind = 'help' | 'target' | 'wait' | 'dock' | 'go' | 'thanks';

/** Up to six pilots who fly together. The server never saves them. */
export interface Wing {
  id: string;
  leaderId: string;
  /** The longest in it first. */
  members: WingMember[];
  /** Where whoever leads is going, a system ID. */
  course?: string;
  calls: WingCall[];
  /** Only what was said since this pilot joined. */
  chat: ChatMessage[];
}

export interface WingMember {
  playerId: string;
  callsign: string;
  online: boolean;
  systemId: string;
  hullId: HullId;
  /** From 0 to 1, like the shield. */
  hull: number;
  shield: number;
  /** The system they are jumping to. */
  jumpTo?: string;
  docked?: boolean;
  fighting?: boolean;
  follows?: boolean;
  /** Why somebody who follows does not jump yet. */
  waits?: 'docked' | 'fight' | 'ground';
}

export interface WingCall {
  n: number;
  playerId: string;
  call: WingCallKind;
  systemId: string;
  targetId?: string;
}

export interface WingAsk {
  playerId: string;
  callsign: string;
  /** Who else is in the wing. */
  with: string[];
}

/** A message from the operator that the player has not read yet, oldest first. */
export interface Notice {
  atMs: number;
  text: string;
}

/** What a name that can be reported belongs to. */
export type NameKind = 'station' | 'contract' | 'pilot';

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
  /** Missing from an older server. */
  vessels?: Vessel[];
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

/** What the player knows of one very rare vein: a circle it is somewhere in, then its system, then what it is. */
export interface DeepReading {
  id: string;
  x: number;
  y: number;
  /** 0 once the system is known. */
  radiusLY: number;
  systemId?: string;
  /** Known once the player has been there. */
  resourceId?: ResourceId;
  /** Units there when they last looked. */
  left: number;
  seenAtMs: number;
}

/** A neglected colony, a raid, or work that is finished. */
export type AheadKind = 'colony' | 'raid' | 'done';

export interface AheadNote {
  kind: AheadKind;
  /** When to show it. */
  inSec: number;
  /** When what it warns of happens, if that is soon after. The text has {time} in place of it. */
  bySec?: number;
  title: string;
  text: string;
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
  /** The server's operator has revealed the whole map to this player. */
  allCharted?: boolean;
  /** The operator lets this player jump to any charted system at once and for free. */
  instantJump?: boolean;
  clusters: ClusterSummary[];
  outposts: OutpostState[];
  structures: ModularStructure[];
  /** Every system with a relay the player can use, and its reach in light years (0: any distance). */
  relays?: Record<string, number>;
  /** Worked out from `relays`, which is much shorter. */
  relayLinks: RelayLink[];
  fleetShips: AutomatedShip[];
  unlockedResearch: ResearchId[];
  researchQueue: ResearchJob[];
  /** What the player's workshops are making. */
  jobs: ProductionJob[];
  /** Stations speeding up research. */
  labs: number;
  activeMarketPrices: Record<ResourceId, MarketQuote>;
  /** The exchange, while docked at a market. */
  offers: Partial<Record<ResourceId, OfferBook>>;
  /** The player's own offers, in every system. */
  orders: MarketOrder[];
  /** What pilots traded with each other over the last days. */
  tradeHistory: Partial<Record<ResourceId, TradeDay[]>>;
  scanPulse: ScanPulseEffect | null;
  events: TelemetryEvent[];
  milestones: MilestoneItem[];
  statsTracker: {
    systemsCharted: number;
    gulfsCrossed: number;
    dronesDestroyed: number;
    relicsRecovered: number;
    totalCreditsEarned: number;
    /** By hand. */
    oreMined: number;
  };
  /** System id -> goods the player keeps there. */
  warehouses: Record<string, Partial<Record<ResourceId, number>>>;
  /** Credits the exchange will still pay this player for now. */
  exchangeAllowance: number;
  /** Credits that NPC colonies paid today. They count towards the allowance too. */
  npcTradePaid: number;
  /** What the allowance refills to. A server moves this and the next with its money supply. */
  allowanceMax: number;
  allowancePerHour: number;
  fleetLimit: number;
  /** AI ships have stopped because upkeep could not be paid. */
  fleetUnpaid: boolean;
  /** Deposits the player's AI miners are working. */
  /** What is known of the planets in the current system, by planet id. */
  planetInfo: Record<string, PlanetInfo>;
  /** The planet map last asked for with VIEW_PLANET. */
  surface: SurfaceView | null;
  expedition: Expedition | null;
  /** Missing from a server older than crews. */
  crew?: CrewView;
  /** What the player's colonies and outposts cost an hour. */
  holdings: HoldingCosts;
  oreReserves: Record<string, Partial<Record<ResourceId, OreReserve>>>;
  /** Calls the player can hear. */
  distress: DistressCall[];
  /** Those the player has found, and any that are awake. */
  nests: HiveNest[];
  /** Missing from servers from before there were strongholds. */
  strongholds?: Stronghold[];
  /** Missing from servers from before there were raids. */
  raids?: RaidsView;
  /** What the player should hear of if they stop playing now. The phone app shows it while the game is closed. */
  ahead?: AheadNote[];
  /** Comets and supernovas, and what they left. Older servers don't send it. */
  sky?: SkyView;
  /** The named hunters of the Hive. Older servers don't send it. */
  hunt?: HuntView;
  /** Of the current system. */
  landmark: LandmarkView | null;
  /** The systems of repaired Precursor relays, which everyone can use for free. */
  repairedRelays: string[];
  /** The kind of ship this player is a guest aboard, also while its captain is offline, or empty. */
  hostHull: HullId | '';
  /** Everyone aboard the ship this player flies, also those who are offline. */
  guestsAboard: { playerId: string; callsign: string; online: boolean }[];
  /** Every pilot's. A server from before there were any sends none. */
  monuments?: MonumentView[];
  /** Where colonies run by NPCs stand. Older servers don't tell. */
  settled?: SettledSystem[];
  board: BountyBoard;
  /** Missing on a server older than haul jobs. */
  hauls?: HaulView;
  /** How far the pilot is with each person who writes. Missing on a server older than them. */
  stories?: Record<string, StoryView>;
  /** Of the AI ships, and those who wait for one. This and the next three are missing on a server older than captains. */
  captains?: Captain[];
  /** Credits an hour for all AI ships. */
  fleetUpkeep?: number;
  /** From the crew and captains, oldest first. */
  letters?: Letter[];
  /** Those of the crew who live in the player's colonies now. */
  crewSettled?: Settler[];
  /** The very rare veins the player knows of. Older servers do not send them. */
  readings?: DeepReading[];
  multiplayer?: MultiplayerSnapshotExt;
  /** In solo, the pilots that the test tool brings. */
  testWing?: WingView;
  /** In solo, the stations that the game runs. Online they are in `multiplayer.sharedStructures`. */
  gameStations?: SharedModularStructure[];
}

export type SimCommand =
  | { type: 'SELECT_TARGET'; targetId: string | null }
  | { type: 'MOVE_TO'; x: number; y: number }
  | { type: 'ORBIT'; targetId: string; radius?: number }
  | { type: 'MINE'; targetId: string; way?: DigWay; manual?: boolean }
  /** Where the laser points while mining by hand: a distance from the middle of the asteroid in radii, and an angle. */
  | { type: 'AIM_LASER'; on: boolean; distance: number; angle: number }
  /** A tap on the open core, with the size of the ring at that moment. */
  | { type: 'CRACK_CORE'; ring: number }
  | { type: 'ATTACK'; targetId: string }
  | { type: 'SALVAGE'; targetId: string }
  | { type: 'DOCK'; targetId: string }
  | { type: 'UNDOCK' }
  | { type: 'STOP' }
  /** Starts the fight at the nest nearby. */
  | { type: 'WAKE_NEST' }
  /** Starts the fight at the stronghold nearby. */
  | { type: 'ATTACK_STRONGHOLD' }
  /** Hands over everything in the hold that the dead relay here still needs. */
  | { type: 'REPAIR_RELAY' }
  /** Marks the news of the event in the sky as read. */
  | { type: 'READ_SKY' }
  /** Marks the page about hunters as read. */
  | { type: 'READ_HUNTERS' }
  | { type: 'TAKE_SETTLERS' }
  | { type: 'GIVE_SUPPLIES'; resourceId: ResourceId }
  | { type: 'PLACE_PROBE' }
  /** Pays for shields against a star that is about to burst, or to be born. `most` is the price the pilot saw. */
  | { type: 'SHIELD_PLACES'; starId: string; ids: string[]; most: number }
  | { type: 'TAKE_HAUL'; jobId: string }
  /** The next three are for jobs of colonies and of players. A player's job is named by its contract id. */
  | { type: 'LOAD_HAUL'; jobId: string }
  | { type: 'DELIVER_HAUL'; jobId: string }
  | { type: 'DROP_HAUL'; jobId: string }
  | { type: 'TRADER_FUEL' }
  | { type: 'TRADER_REPAIR' }
  | { type: 'SELL_TO_TRADER'; resourceId: ResourceId; units: number }
  /** The goods are named as well, because the offers change at midnight. */
  | { type: 'TRADER_SWAP'; offer: number; give: ResourceId; get: ResourceId }
  | { type: 'MANUAL_THRUST'; x: number; y: number }
  /** Aims and fires by hand. A null angle leaves combat mode. */
  | { type: 'AIM'; angle: number | null; firing: boolean; /** Heavy ships: the drone to follow instead. */ targetId?: string }
  | { type: 'BRACE' }
  /** Big ships: building, crewing and repairing them. Without an owner, the site is your own. */
  | { type: 'LAY_KEEL'; chassis: HullId }
  | { type: 'GIVE_PARTS'; siteId: number; ownerId?: string }
  | { type: 'OPEN_SITE'; siteId: number; open: boolean }
  | { type: 'SCRAP_SITE'; siteId: number }
  | { type: 'CREW_SHIP'; shipId: number; colony?: boolean }
  | { type: 'REPAIR_SHIP'; shipId: number }
  | { type: 'TOW_SHIP'; shipId: number }
  /** Whether anyone may dock with your ship, or friends, or only those invited. */
  | { type: 'OPEN_DOCKS'; open: boolean; friends: boolean }
  | { type: 'INVITE_ABOARD'; playerId: string; invite: boolean }
  | { type: 'SEND_OFF'; playerId: string }
  /** Fills your tank from that of the ship you are aboard. */
  | { type: 'FUEL_ABOARD' }
  | { type: 'SCAN_DEEP_SPACE' }
  | { type: 'JUMP_SYSTEM'; targetSystemId: string; /** Toll shown to the player; the server refuses to charge more. */ maxTollCredits?: number; /** Linked relays to pass on the way without stopping. */ via?: string[]; /** Travel by relay even if the tank runs short, and use this for the rest. */ fuelFrom?: RelayFuelSource }
  | { type: 'CANCEL_JUMP' }
  | { type: 'SELL_CARGO'; resourceId?: ResourceId; from?: 'hold' | 'warehouse'; units?: number }
  | { type: 'DEPOSIT_GOODS'; resourceId: ResourceId; units?: number }
  | { type: 'WITHDRAW_GOODS'; resourceId: ResourceId; units?: number }
  | { type: 'BUY_CARGO'; resourceId: ResourceId; units: number }
  | { type: 'REFINE_DEUTERIUM'; units?: number }
  | { type: 'DUMP_CARGO'; resourceId: ResourceId; units: number }
  | { type: 'REFUEL' }
  | { type: 'REPAIR_HULL' }
  | ({ type: 'BUY_MODULE'; moduleId: string } & Partial<PartPlace>)
  | ({ type: 'FIT_PART'; shipId: number; partId: string | null } & PartPlace)
  /** Changes every place of a ship at once, or nothing. With `buy`, parts the pilot does not have are bought. */
  | ({ type: 'FIT_LAYOUT'; shipId: number; buy?: boolean } & ShipLayout)
  /** Keeps a layout under a name, in place of the build of that name for the same chassis. */
  | ({ type: 'SAVE_BUILD' } & Build)
  | { type: 'DELETE_BUILD'; chassis: HullId; name: string }
  | { type: 'BOARD_SHIP'; shipId: number; bringParts: boolean; /** The ship to take out of a full hangar. */ out?: number }
  /** Puts a small ship in the hangar of the one flown, at a shipyard. */
  | { type: 'STOW_SHIP'; shipId: number; out?: number }
  | { type: 'EQUIP_MODULE'; moduleId: string }
  | { type: 'BUY_HULL'; hullId: HullId; /** Buy one even if you own one, and leave it in the hangar. */ another?: boolean }
  | { type: 'EQUIP_HULL'; hullId: HullId }
  | { type: 'BUY_INSURANCE'; tierId: InsuranceTierId }
  | { type: 'DEPLOY_OUTPOST'; planetId: string }
  | { type: 'UPGRADE_OUTPOST'; outpostId: string; upgrade: OutpostUpgradeTrack }
  | { type: 'FOUND_SETTLEMENT'; outpostId: string; hex: number }
  | { type: 'PLACE_BUILDING'; outpostId: string; kind: string; hex: number }
  | { type: 'UPGRADE_BUILDING' | 'REMOVE_BUILDING' | 'BUILD_ROAD'; outpostId: string; hex: number }
  | { type: 'START_PROJECT'; outpostId: string; kind: string; hex: number }
  | { type: 'GIVE_TO_PROJECT'; planetId: string; hex: number; resourceId?: ResourceId; units?: number; credits?: number }
  | { type: 'CANCEL_PROJECT'; outpostId: string }
  /** In space here, or on a hex of a colony here. */
  | { type: 'BUILD_MONUMENT'; kind: string; outpostId?: string; hex?: number }
  | { type: 'REMOVE_MONUMENT'; outpostId?: string }
  | { type: 'SELL_TO_COLONY'; planetId: string; hex?: number; resourceId: ResourceId; units?: number }
  | { type: 'BUY_FROM_COLONY'; planetId: string; resourceId: ResourceId; units: number }
  | { type: 'REPAIR_COLONY' | 'LET_GO'; outpostId: string }
  | { type: 'REPAIR_HOLDING'; holdingId: string }
  | { type: 'RESTORE_DEFENCES' }
  | { type: 'CLOSE_RAID_REPORTS' }
  | { type: 'GO_AWAY' | 'COME_BACK' }
  | { type: 'HELP_COLONY'; colonyId: string; resourceId: ResourceId; units?: number }
  | { type: 'SET_DELIVERY'; outpostId: string; own: boolean; buy: boolean; keep: number }
  | { type: 'SUPPLY_COLONY'; outpostId: string; resourceId: ResourceId; units?: number }
  /** Between a city and its owner's warehouse, while landed there. All of it without `units`. */
  | { type: 'MOVE_AT_PORT'; resourceId: ResourceId; units?: number; toCity: boolean }
  | { type: 'MOVE_BUILDING'; outpostId: string; hex: number; to: number }
  | { type: 'ADVANCE_STAGE'; outpostId: string }
  | { type: 'RESOLVE_COLONY_EVENT'; outpostId: string; choice: number }
  | { type: 'APPOINT_GOVERNOR'; outpostId: string; governor: string; /** In every colony of its governor. */ all?: boolean }
  /** Puts a colony under the governor who lives in another. */
  | { type: 'JOIN_GOVERNOR'; outpostId: string; home: string }
  /** Puts a spare ward into its Storm Shield. An empty one takes it out. */
  | { type: 'SET_COLONY_WARD'; outpostId: string; ward: string }
  | { type: 'SET_SPECIALITY'; outpostId: string; speciality: string }
  /** What its governor builds, for up to `budget` a day. An empty plan is none. */
  | { type: 'SET_PLAN'; outpostId: string; plan: string; budget: number }
  /** Credits that the reserve fund holds afterwards. */
  | { type: 'SET_CARE_FUND'; credits: number }
  | { type: 'HOLD_COUNCIL'; outpostId: string; choices: number[] }
  | { type: 'VIEW_PLANET'; planetId: string | null }
  | { type: 'SURVEY_PLANET'; planetId: string; focus?: SurveyFocus; sector?: number }
  | { type: 'START_EXPEDITION'; planetId: string; hex: number; crew?: number[]; items?: Record<string, number>; goal?: string; /** The ship from the hangar that takes them. */ boat?: number }
  /** Has a crew with a ship of its own work by itself, or wait for orders. */
  | { type: 'CREW_ALONE'; on: boolean }
  | { type: 'HIRE_CREW' | 'DISMISS_CREW'; crewId: number }
  | { type: 'USE_ITEM'; item: string }
  | { type: 'MOVE_LANDER' }
  | { type: 'MOVE_CREW'; hex: number }
  | { type: 'MOVE_ROVER'; hex: number }
  | { type: 'RESOLVE_SITE'; choice: number }
  | { type: 'VAULT_ACTION'; action: VaultAction | 'leave'; hex?: number }
  | { type: 'END_EXPEDITION' }
  | { type: 'COLLECT_OUTPOST'; outpostId: string }
  | { type: 'REFUEL_AT_OUTPOST'; outpostId: string }
  | { type: 'BUILD_STRUCTURE'; name: string; grid: Record<string, GridTileType> }
  | { type: 'UPDATE_STRUCTURE_GRID'; structureId: string; grid: Record<string, GridTileType> }
  | { type: 'DECOMMISSION_STRUCTURE'; structureId: string }
  | { type: 'QUEUE_RESEARCH' | 'CANCEL_RESEARCH'; researchId: ResearchId }
  | { type: 'STUDY_RELIC' }
  | { type: 'FIELD_REPAIR' }
  /** Makes a batch where the ship is docked. `deep` also makes the parts that are short. */
  | { type: 'START_JOB'; makes: ResourceId; count: number; deep?: boolean }
  | { type: 'CANCEL_JOB'; jobId: number }
  /** Turns a crate from the hold or warehouse here into a module or hull. */
  | { type: 'UNPACK_GEAR'; resourceId: ResourceId }
  | { type: 'TUNE_SHIP'; slot: TuningSlot; tuningId: string | null }
  | { type: 'COMMISSION_FLEET_SHIP'; role: AutomatedShipRole; homeSystemId: string; targetSystemId: string; resourceId?: ResourceId }
  | { type: 'REASSIGN_FLEET_SHIP'; shipId: string; homeSystemId: string; targetSystemId: string; resourceId?: ResourceId }
  | { type: 'RECALL_FLEET_SHIP'; shipId: string }
  | { type: 'CALL_ESCORT'; shipId: string }
  | { type: 'DECOMMISSION_FLEET_SHIP'; shipId: string; take?: Partial<Record<ResourceId, number>> }
  | { type: 'SET_TIME_SCALE'; scale: number }
  | { type: 'TOGGLE_PAUSE' }
  | { type: 'READ_STORY'; person: string; chapter: number }
  | { type: 'ANSWER_STORY'; person: string; chapter: number; answer: number }
  | { type: 'READ_LETTER'; id: number }
  | { type: 'ANSWER_LETTER'; id: number; answer: number }
  /** Puts somebody from the crew in command of an AI ship, or brings them back to the crew with no ship. */
  | { type: 'CREW_CAPTAIN'; crewId: number; shipId: string }
  /** Solo only: a server refuses it. */
  | { type: 'TEST_TOOL'; tool: TestTool };

export type SkyKind = 'comet' | 'nova';
export type SkyEnd = 'broken' | 'away' | 'saved' | 'seen' | 'quiet' | 'gathered' | 'faded';

/** What an event changed in the galaxy, on top of what comes from its seed. */
export interface SkyChange {
  systemId: string;
  kind: 'ice' | 'black_hole' | 'nebula' | 'colony' | 'new_star';
  name: string;
  radiusLY?: number;
  people?: number;
  atMs: number;
  /** When a nebula or black hole becomes a star again. */
  untilMs?: number;
  /** Of a new star: what it was. */
  was?: 'nebula' | 'black_hole';
}

/** A place of this pilot that a star would reach when it bursts, or is born again from what it left. */
export interface SkyRisk {
  starId: string;
  /** What is there now. */
  cause: 'star' | 'nebula' | 'black_hole';
  inSec: number;
  id: string;
  /** Credits for its shield. */
  cost: number;
  shielded: boolean;
  name: string;
  systemId: string;
  ly: number;
  kind: 'outpost' | 'colony' | 'station';
}

/** A comet or a supernova that is going on, as this pilot sees it. */
export interface SkyEvent {
  id: string;
  kind: SkyKind;
  name: string;
  /** A comet is whole or broken open, and a star swells or has burst. */
  phase: 'shell' | 'heart' | 'swell' | 'light';
  systemId: string;
  path?: string[];
  stop: number;
  /** The comet comes from deep space, so its stops count from the far end. */
  inward: boolean;
  /** Until the comet moves on, the star bursts, or it is over. In whole minutes until the last two. */
  nextSec: number;
  endsSec: number;
  /** Of the comet or the camp. */
  x: number;
  y: number;
  back?: boolean;
  /** Share of the shell that is gone. */
  done: number;
  /** Minutes of work on it, for all pilots together. */
  need: number;
  /** What this pilot did, of `fullPart` in sky.json. */
  part: number;
  /** They have what half a part earns. */
  half: boolean;
  paid: boolean;
  pilots: number;
  seen: boolean;
  people: number;
  saved: number;
  measured: number;
  helped: number;
  probes: number[];
  /** Seconds until the probe is out, or 0. */
  probing: number;
  left?: SkyEnd;
  colony?: string;
}

/** An event that is over. */
export interface ChronicleLine {
  atMs: number;
  kind: SkyKind;
  name: string;
  systemId: string;
  end: SkyEnd;
  by?: string[];
  pilots: number;
  colony?: string;
}

export interface SkyView {
  event: SkyEvent | null;
  changes: SkyChange[];
  /** The soonest first. */
  atRisk: SkyRisk[];
  chronicle: ChronicleLine[];
}

/** How far a pilot is with one of the people in people.json. */
export interface StoryView {
  /** One for each chapter that is over. */
  answers: number[];
  /** The next one has come. */
  waiting?: boolean;
  unread?: boolean;
}

export type TestTool = 'named' | 'trace' | 'wing' | 'comet' | 'nova' | 'skyskip' | 'skypart' | 'skyturn' | 'story' | 'word' | 'oldhands' | 'wish' | 'everything' | 'cruiser' | 'caravan' | 'monolith' | 'haven' | 'leviathan' | 'hunter' | 'snare' | 'goods' | 'crew' | 'repair' | 'jumps' | 'colony' | 'veins' | 'empire' | 'port' | 'project' | 'monument' | 'hour' | 'shift' | 'day' | 'away' | 'raid' | 'stronghold' | 'wreck' | 'loseship' | 'fortify';

export type MultiplayerCommand =
  | { type: 'SEND_CHAT'; channel: ChatMessage['channel']; text: string }
  | { type: 'REPORT_CHAT'; messageId: string; reason: ReportReason }
  | { type: 'REPORT'; kind: NameKind; id: string; reason: ReportReason }
  | { type: 'ACCEPT_RULES'; version: number }
  | { type: 'DISMISS_NOTICES'; throughMs: number }
  | { type: 'BLOCK_PLAYER'; playerId: string; on: boolean }
  | { type: 'ASK_FRIEND'; callsign: string }
  | { type: 'ANSWER_FRIEND'; playerId: string; yes: boolean }
  | { type: 'DROP_FRIEND'; playerId: string }
  | { type: 'HIDE_WHERE'; on: boolean }
  | { type: 'ASK_WING'; playerId: string }
  | { type: 'ANSWER_WING'; playerId: string; yes: boolean }
  | { type: 'LEAVE_WING' }
  | { type: 'DROP_FROM_WING'; playerId: string }
  | { type: 'LEAD_WING'; playerId: string }
  /** Jump when the leader does. */
  | { type: 'FOLLOW_WING'; on: boolean }
  /** The stops to where the leader is going, for the others to see. */
  | { type: 'WING_COURSE'; route: string[] }
  | { type: 'WING_CALL'; call: WingCallKind; /** The selected one if missing. */ targetId?: string }
  /** What to send to this phone while the pilot is away. With nothing turned on, the server forgets it. */
  | { type: 'SET_PHONE'; token: string; colony: boolean; raid: boolean; done: boolean; quiet: boolean; zone: string; hour12: boolean }
  /** Send a message to the pilot's phones now. */
  | { type: 'TRY_PHONE' }
  | { type: 'PLACE_MARKET_ORDER'; side: 'buy' | 'sell'; resourceId: ResourceId; price: number; quantity: number; /** Trade now or not at all. */ immediate?: boolean }
  | { type: 'CANCEL_MARKET_ORDER'; orderId: string }
  | { type: 'SET_MARKET_TAX'; structureId: string; percent: number }
  | { type: 'P2P_TRANSFER'; targetCallsign: string; credits?: number; resourceId?: ResourceId; quantity?: number }
  | {
      type: 'CREATE_CONTRACT';
      kind: 'haul' | 'bounty' | 'chart' | 'escort';
      targetSystemId: string;
      rewardCredits: number;
      collateralCredits?: number;
      resourceId?: ResourceId;
      quantity?: number;
      title: string;
    }
  | { type: 'CREATE_CONTRACT'; kind: 'move'; fromSystemId: string; targetSystemId: string; resourceId: ResourceId; quantity: number; rewardCredits: number; leastDone?: number; leastKept?: number }
  | { type: 'ACCEPT_CONTRACT'; contractId: string }
  | { type: 'COMPLETE_CONTRACT'; contractId: string }
  | { type: 'CANCEL_CONTRACT'; contractId: string }
  | { type: 'MINT_BPC'; name: string; grid: Record<string, GridTileType>; runs?: number }
  | { type: 'BUILD_FROM_BPC'; bpcId: string; name?: string }
  | { type: 'SET_RELAY_ACCESS'; structureId: string; accessMode: AccessMode; tollCredits: number };
