/** What the build screen shows before you build. The rules are in server/internal/planet/town.go. */
import data from '../../server/internal/catalog/data/buildings.json';
import ports from '../../server/internal/catalog/data/ports.json';
import npcs from '../../server/internal/catalog/data/npcs.json';
import { RESOURCES } from './catalog';
import { hexDistance, hexesWithin, hexNeighbors, TERRAIN_BY_CHAR } from './planets';
import type { SurfaceView } from './expedition';
import { COLONIES, regionOf, specialityMult } from './colonies';
import { GOVERNORS } from './governors';
import { PROJECT_RULES, projectHexes, projectWorks } from './projects';
import type { Building, OutpostState, ResourceId } from './types';

type Goods = Partial<Record<ResourceId, number>>;

export interface BuildingDef {
  id: string;
  name: string;
  text: string;
  credits: number;
  goods?: Goods;
  power: number[]; // made, or used if below 0
  jobs?: number[];
  homes?: number[];
  storage?: number[];
  data?: number[];
  food?: number[];
  morale?: number[];
  defence?: number[];
  hazard?: number[];
  one?: boolean;
}

export const TOWN = data;
export const BUILDINGS = data.buildings as BuildingDef[];
export const BUILDINGS_BY_ID = Object.fromEntries(BUILDINGS.map((b) => [b.id, b])) as Record<string, BuildingDef>;
export const MAX_LEVEL = data.levelCredits.length;

const credits = (n: number, buildPercent: number, costMult: number) => Math.round((n * buildPercent * costMult) / 100);

/** What one level of a building costs. */
export function getBuildingCost(def: BuildingDef, level: number, buildPercent: number, costMult: number): { credits: number; goods: Goods } {
  const goods = Object.fromEntries(Object.entries(def.goods ?? {}).map(([id, n]) => [id, n * data.levelGoods[level - 1]]));
  return { credits: credits(def.credits * data.levelCredits[level - 1], buildPercent, costMult), goods };
}

const worth = (def: BuildingDef, level: number) => data.levelCredits.slice(0, level).reduce((sum, l) => sum + def.credits * l, 0);

export const getMoveCost = (def: BuildingDef, level: number, buildPercent: number, costMult: number) =>
  Math.round((worth(def, level) * data.moveShare * buildPercent * costMult) / 100);

/** The credits that come back for a building. */
export const getRefund = (def: BuildingDef, level: number, buildPercent: number, costMult: number) =>
  Math.floor((worth(def, level) * data.refundShare * buildPercent * costMult) / 100);

export const getRoadCost = (buildPercent: number, costMult: number) => credits(data.roadCredits, buildPercent, costMult);
export const getStageCost = (stage: number, buildPercent: number, costMult: number) => credits(data.stages[stage].credits, buildPercent, costMult);

export const buildingAt = (op: Pick<OutpostState, 'buildings'>, hex: number): Building | undefined => op.buildings?.find((b) => b.hex === hex);

/** Every hex that something of a colony stands on. Spaceports are as large as grand projects. */
const builtOn = (v: SurfaceView): Set<number> =>
  new Set(v.settlements.flatMap((s) => [s.hex, ...(s.buildings ?? []).map((b) => b.hex), ...(s.roads ?? []), ...(s.monument ? [s.monument.hex] : []), ...[s.project, s.port].flatMap((p) => (p ? projectHexes(p.hex, v.width, v.height) : []))]));

/** The hexes of a colony that nothing stands on and that belong to it, whether or not a building there would touch the others. */
export function freeSpots(op: OutpostState, v: SurfaceView): Set<number> {
  const out = new Set<number>();
  if (op.hex === undefined || !op.works) return out;
  const others = v.settlements.filter((s) => s.hex !== op.hex);
  const taken = builtOn(v);
  for (const hex of hexesWithin(op.hex, data.stages[op.stage ?? 0].border, v.width, v.height)) {
    if (taken.has(hex) || !TERRAIN_BY_CHAR[v.tiles[hex]]?.buildable || v.features[hex]?.site === 'vault') continue;
    const mine = hexDistance(op.hex, hex, v.width);
    if (others.every((s) => hexDistance(s.hex, hex, v.width) >= mine)) out.add(hex);
  }
  return out;
}

/** Where the middle of something that takes seven hexes could be, up to `past` hexes outside the border. `built` is the colony with it. As checkSeven on the server. */
export function townSpots(op: OutpostState, v: SurfaceView, past: number, built: (hex: number) => OutpostState): Set<number> {
  const out = new Set<number>();
  if (op.hex === undefined) return out;
  const others = v.settlements.filter((s) => s.hex !== op.hex);
  const taken = builtOn(v);
  const free = (h: number) => !taken.has(h) && v.features[h]?.site !== 'vault' && others.every((s) => hexDistance(s.hex, h, v.width) >= hexDistance(op.hex!, h, v.width));
  for (const hex of hexesWithin(op.hex, data.stages[op.stage ?? 0].border + past, v.width, v.height)) {
    if (!TERRAIN_BY_CHAR[v.tiles[hex]]?.buildable) continue;
    const all = projectHexes(hex, v.width, v.height);
    if (all.length === 7 && all.every(free) && !tryTown(built(hex), v, op.buildings ?? [], op.roads ?? [])) out.add(hex);
  }
  return out;
}

/** Where the middle of a grand project could be. As CheckProject on the server. */
export const projectSpots = (op: OutpostState, v: SurfaceView): Set<number> =>
  op.project || (op.stage ?? 0) < PROJECT_RULES.stage ? new Set() : townSpots(op, v, PROJECT_RULES.past, (hex) => ({ ...op, project: { kind: '', hex } }));

/** Where a monument could stand: any free hex that touches the colony. */
export const monumentSpots = (op: OutpostState, v: SurfaceView): Set<number> =>
  new Set([...freeSpots(op, v)].filter((hex) => !tryTown({ ...op, monument: { kind: '', hex } }, v, op.buildings ?? [], op.roads ?? [])));

/** What a building makes of power, or uses if below 0, on this ground in this region. */
export function getPower(def: BuildingDef, level: number, onVent: boolean, op?: Pick<OutpostState, 'region'>): number {
  const power = def.power[level - 1] ?? 0;
  if (power <= 0) return power;
  return power + (onVent ? Math.floor(power * data.ventPower) : 0) + (def.id === 'hub' ? 0 : Math.floor((power * (regionOf(op)?.power ?? 0)) / 100));
}

/** Why a colony's buildings would not work together with these buildings and roads, or ''. As TryTown on the server. */
export function tryTown(op: OutpostState, v: SurfaceView, buildings: Building[], roads: number[]): string {
  const stage = data.stages[op.stage ?? 0];
  if (buildings.length > stage.places) return `a ${stage.name} has room for ${stage.places} buildings`;
  const mines = buildings.filter((b) => b.kind === 'mine');
  if (mines.some((b) => !v.features[b.hex]?.deposit)) return 'a mine needs a deposit under it';
  const most = stage.mines + (projectWorks(op).mines ?? 0);
  if (mines.length > most) return `a ${stage.name} can have ${most === 1 ? 'one mine' : `${most} mines`}`;
  if (mines.filter((b) => RESOURCES[v.features[b.hex]!.deposit!.resourceId].tier === 3).length > data.rareMines) return 'only one mine of rare ore to a colony';
  if (buildings.some((b, i) => BUILDINGS_BY_ID[b.kind]?.one && buildings.findIndex((o) => o.kind === b.kind) !== i)) return 'one to a colony';
  const loose = new Set([...buildings.map((b) => b.hex), ...roads, ...(op.monument ? [op.monument.hex] : []), ...[op.project, op.port].flatMap((p) => (p ? projectHexes(p.hex, v.width, v.height) : []))]);
  for (const next = [op.hex!]; next.length; ) {
    for (const h of hexNeighbors(next.pop()!, v.width, v.height)) if (loose.delete(h)) next.push(h);
  }
  if (loose.size) return 'some buildings would not be joined to the Hub';
  // A newer server may have buildings that this version does not know.
  const power = buildings.filter((b) => BUILDINGS_BY_ID[b.kind]).reduce((sum, b) => sum + getPower(BUILDINGS_BY_ID[b.kind], b.level, Boolean(v.features[b.hex]?.vent), op), getPower(BUILDINGS_BY_ID.hub, 1, Boolean(v.features[op.hex!]?.vent))) + (op.port ? ports.building.power[op.port.level - 1] : 0);
  return power < 0 ? 'not enough power' : '';
}

/** Why a colony on this planet cannot become a town yet. */
export const needsHardening = (planet: { gravity?: number; world?: string } | undefined) =>
  (planet?.gravity ?? 0) >= data.hardGravity || planet?.world === data.hardWorld;

/** The supplies that people want by now, each with what they use in an hour. */
export const needs = (op: OutpostState) =>
  data.needs.filter((n) => n.stage <= (op.stage ?? 0)).map((n) => ({ id: n.id as ResourceId, perHour: op.population / 100 / n.hoursPer100, met: op.supplied?.[n.id as ResourceId] !== undefined }));

/** The extras that people can enjoy by now. Going without one has no bad effects. */
export const comforts = (op: OutpostState) =>
  (data.comforts as { id: string; stage: number; hoursPer100: number; work?: number; wages?: number }[]).filter((c) => c.stage <= (op.stage ?? 0))
    .map((c) => ({ id: c.id as ResourceId, perHour: op.population / 100 / c.hoursPer100, met: op.supplied?.[c.id as ResourceId] !== undefined, work: c.work ?? 0, wages: c.wages ?? 0 }));

/** How much more mines and labs make, or people earn, with the extras that a colony has. */
export const comfort = (op: OutpostState, what: 'work' | 'wages'): number => 1 + comforts(op).reduce((sum, c) => sum + (c.met ? c[what] : 0), 0);

/** How much of a good Collect takes: a colony's people keep what they need soon, and its parts are for repairs. */
export function collectable(op: OutpostState, id: ResourceId): number {
  const n = Math.floor(op.storage[id] ?? 0);
  if (op.tier !== 'colony') return n;
  return id === PART ? 0 : Math.max(0, n - reserve(op, id));
}

/** What a colony's people keep of a supply for the next days, and parts for repairs. There is room for it even in a full store. */
function reserve(op: OutpostState, id: ResourceId): number {
  if (id === PART) return Math.ceil(partsPerDay(op) * CARE.firstDays);
  const need = [...needs(op), ...comforts(op)].find((x) => x.id === id);
  return need ? Math.ceil(need.perHour * data.supplyHours) : 0;
}

/** How many more units of a good a colony takes, given the room that is free, in m³. As roomFor on the server. */
export const roomFor = (op: OutpostState, id: ResourceId, free: number): number =>
  Math.max(0, Math.floor((free + 1e-9) / RESOURCES[id].volumePerUnit), reserve(op, id) - Math.floor(op.storage[id] ?? 0));

/** What going without a supply does to a colony. */
export function shortText(op: OutpostState, id: ResourceId): string {
  const { without } = data.needs.find((n) => n.id === id)!;
  if (op.population <= without + 0.5) return `needed to grow past ${without} people`;
  const left = data.shortHours - (op.short?.[id] ?? 0);
  return left > 0 ? `no growth, and people leave in ${left} ${left === 1 ? 'hour' : 'hours'}` : `people are leaving, down to ${without}`;
}

/** How a colony gets supplies by itself. `delivery` is unset until the owner changes it. */
export const deliveryPlan = (op: OutpostState) => op.delivery ?? { own: true, buy: false, keep: data.delivery.keeps[0] };

/** What freight costs, as a share of the goods' value. */
export const freightShare = (ly: number): number => data.delivery.freight + (data.delivery.freightPer100LY * ly) / 100;

export const KEEPS: number[] = data.delivery.keeps;

/** Credits an hour to have everything people use bought and sent from Cradle, less what the farms grow. */
export function getDeliveryCost(op: OutpostState, ly: number): number {
  const farms = grows(op);
  return (partsPerDay(op) / 24) * RESOURCES[PART].basePrice * (data.delivery.buysAt + freightShare(ly)) + needs(op).reduce((sum, n) => sum + Math.max(0, n.perHour - (n.id === 'food' ? farms : 0)) * RESOURCES[n.id].basePrice, 0) * (data.delivery.buysAt + freightShare(ly));
}

export function moraleFromNeeds(op: OutpostState): number {
  const all = needs(op);
  return (data.needsMorale * all.filter((n) => n.met).length) / Math.max(1, all.length);
}

/** What a farm grows in an hour on this ground, with everyone at work. */
export function getFood(def: BuildingDef, level: number, v: SurfaceView, hex: number): number {
  const near = [hex, ...hexNeighbors(hex, v.width, v.height)];
  return (def.food?.[level - 1] ?? 0) * (1 + (near.some((h) => v.tiles[h] === 'w') ? data.farmBesideWater : 0) + (near.some((h) => v.features[h]?.fertile) ? data.farmFertile : 0));
}

/** The share of jobs that people fill, from 0 to 1. */
export const staffed = (op: OutpostState) => (op.works?.jobs ? Math.min(1, (op.population * data.workersShare) / op.works.jobs) : 1);

/** The Food that farms grow in an hour. */
export const grows = (op: OutpostState): number => (op.works?.food ?? 0) * staffed(op) * (1 + (op.margin ?? 0) / 100) * careStage(op).output * specialityMult(op, 'farms');

/** Condition and maintenance. The rules are in server/internal/planet/care.go. */
export const CARE = data.care;
export const PART = data.care.part as ResourceId;
export const condition = (op: OutpostState): number => 100 - (op.neglect ?? 0);
export const careStage = (op: OutpostState) => CARE.stages.find((s) => condition(op) >= s.least) ?? CARE.stages[CARE.stages.length - 1];
const governorOf = (op: OutpostState) => GOVERNORS.types.find((t) => t.id === op.governor?.type);

export const partsPerDay = (op: OutpostState): number => (((op.works?.levels ?? 0) + 1) / CARE.levelsPerPart) * (governorOf(op)?.parts ?? 1) * (op.systems ? COLONIES.systems.parts : 1);

/** How many days the parts of a colony last. Colonies in one system share the warehouse there. */
export function partsDays(op: OutpostState, all: OutpostState[], warehouse: number): number {
  const shared = all.filter((o) => o.systemId === op.systemId && o.hex !== undefined).reduce((sum, o) => sum + partsPerDay(o), 0);
  return ((op.partLeft ?? 0) + (op.storage[PART] ?? 0)) / partsPerDay(op) + (shared ? warehouse / shared : 0);
}

/** The parts that bring a colony back into perfect order at once. */
export const repairCost = (op: OutpostState): number =>
  (op.neglect ?? 0) < 0.5 ? 0 : Math.max(1, Math.ceil((partsPerDay(op) * op.neglect!) / CARE.risePerDay - 1e-9));

/** How long the governor of a colony leads it without a council. */
export const leadDays = (op: OutpostState): number => (governorOf(op)?.leadDays ?? 0) + (op.systems && op.governor?.type === 'caretaker' ? COLONIES.systems.caretakerDays : 0);

/** How many days a colony holds without its owner, by what runs out first. `stored` is how many days of parts there are. */
export function holds(op: OutpostState, stored: number, resupplied: boolean): { days: number; first: 'parts' | 'leader' } {
  const parts = resupplied && op.governor ? Infinity : stored;
  const leader = op.governor ? Math.max(0, leadDays(op) - op.governor.since) : CARE.leaderDays;
  return parts < leader ? { days: parts, first: 'parts' } : { days: leader, first: 'leader' };
}

/** Whether a colony that is lost falls into ruin instead of running itself. */
export const collapses = (op: OutpostState, joined: boolean): boolean =>
  op.population <= CARE.collapsePeople || (op.population <= CARE.revoltPeople && !joined && !governorOf(op)?.trustStep);

/** What NPC colonies buy and sell supplies for. */
export const NPC_TRADE = npcs.trade;
export const NPC_GROWTH = npcs.growth;
export const NPC_WORKS = npcs.works;

export const colonySells = (value: number): number => Math.ceil(value * NPC_TRADE.sellsAt);

/** Prices supplies sold to an NPC colony one by one, as `colonyPays` in Go does. */
export function priceColonySale(value: number, units: number, paid: number, allowance: number): { sold: number; total: number } {
  const t = NPC_TRADE;
  const left = Math.max(0, Math.min(t.creditsPerDay - paid, allowance));
  let sold = 0;
  let sum = 0;
  for (; sold < units; sold++) {
    const price = value * (t.paysMost - ((t.paysMost - t.paysLeast) * (paid + sum)) / t.creditsPerDay);
    if (sum + price > left) break;
    sum += price;
  }
  return { sold, total: Math.floor(sum) };
}
