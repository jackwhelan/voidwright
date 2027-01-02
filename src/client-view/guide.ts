import { HULLS, isMade, MODULES, RESOURCES } from '../sim-core/catalog';
import { hasSystemMarket } from '../sim-core/empire';
import { needs, shortText, TOWN } from '../sim-core/buildings';
import { priceSale } from '../sim-core/exchange';
import { starById } from '../sim-core/galaxy';
import { ownMonuments } from '../sim-core/monuments';
import { FLEET_SHIP_DEFS, getOutpostDeployCost, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { getInsuranceWarning, mayUse, scanRangeHere, sharedStations } from '../sim-core/queries';
import { exchangeBuys, RULES } from '../sim-core/rules';
import { isHeavy } from '../sim-core/ships';
import type { AsteroidNode, DroneEntity, HullId, OutpostState, ResearchId, ResourceId, SimStateSnapshot, SlotType, StarSystemDef } from '../sim-core/types';
import { CORE_HOME_SYSTEM_ID, hydrateStarSystem, systemScale } from '../sim-core/universe';
import { planRoute } from './starmap';

/**
 * What to do next, and the chapters it comes from. Only logic: `guide-ui.ts` draws it.
 * What counts as done comes from the game itself. The few things it keeps no trace of are remembered on this device.
 */

/** What a button of the guide does. `app.ts` carries it out. */
export type Go =
  | { do: 'mine'; id: string }
  /** Docks, and opens this page on arrival, at this part if there is one. */
  | { do: 'dock'; id: string; tab: StationPage; part?: string }
  | { do: 'station'; tab: StationPage; part?: string }
  | { do: 'empire'; tab: 'summary' | 'outposts' | 'build' | 'research' | 'fleet' | 'monuments' }
  | { do: 'planet'; id: string }
  | { do: 'map'; systemId: string }
  | { do: 'ping' }
  /** Turns this much Deuterium into fuel. */
  | { do: 'refine'; units: number };
export type StationPage = 'market' | 'ship' | 'workshop' | 'fitting' | 'shipyard' | 'contracts';

export interface Meter {
  label: string;
  have: number;
  need: number;
}
/** What a milestone or a situation says now. Names in it were written by players, so escape it. */
export interface Step {
  text: string;
  meter?: Meter;
  button?: string;
  go?: Go;
}
export interface Milestone {
  id: string;
  title: string;
  icon: string;
  /** For the chapters page: why it is worth doing. */
  why: string;
  done: (v: View) => boolean;
  /** Whether it makes sense now. Otherwise the guide goes on to the next one and comes back later. */
  ready?: (v: View) => boolean;
  /** Left out where the game has no such thing, as on an older server. */
  exists?: (v: View) => boolean;
  step: (v: View) => Step;
}
export interface Chapter {
  title: string;
  about: string;
  milestones: Milestone[];
}
export interface NextStep extends Step {
  id: string;
  title: string;
  icon: string;
  /** Something that cannot wait, such as a full hold, instead of a goal. */
  urgent: boolean;
  tone?: 'warn' | 'bad';
}

// ---- What is remembered on this device, for each game.

export interface Memory {
  folded?: boolean;
  /** An expedition of the pilot was on the ground. */
  landed?: boolean;
  /** Milestones the pilot does not want to hear of. */
  skipped?: string[];
}
type Saved = Pick<Storage, 'getItem' | 'setItem'>;
const storage = (): Saved | null => {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
};
export const memoryKey = (s: SimStateSnapshot): string => `voidwright_guide:${s.multiplayer ? 'online' : 'solo'}:${s.worldSeed}`;

export function loadMemory(s: SimStateSnapshot, from = storage()): Memory {
  try {
    const m = JSON.parse(from?.getItem(memoryKey(s)) ?? '{}') as Memory | null;
    return { folded: m?.folded === true, landed: m?.landed === true, skipped: Array.isArray(m?.skipped) ? m.skipped.filter((x) => typeof x === 'string') : [] };
  } catch {
    return {};
  }
}
export function saveMemory(s: SimStateSnapshot, m: Memory, to = storage()): void {
  try {
    to?.setItem(memoryKey(s), JSON.stringify(m));
  } catch {
    // Without room on the device, the guide only forgets a little.
  }
}
/** What to remember after seeing this state, or the same object if nothing changed. */
export function remember(s: SimStateSnapshot, m: Memory): Memory {
  // Another game begun in the same world.
  if ((m.landed || m.skipped?.length) && !s.expedition && s.statsTracker.oreMined === 0 && !s.milestones.some((x) => x.done)) return { folded: m.folded };
  return s.expedition && !m.landed ? { ...m, landed: true } : m;
}

// ---- Reading the state.

export interface View {
  s: SimStateSnapshot;
  m: Memory;
}
const cr = (n: number): string => `${Math.floor(n).toLocaleString('en-US')} cr`;
const about = (n: number): string => cr(n >= 1000 ? Math.round(n / 100) * 100 : Math.round(n / 10) * 10);
const dist = (a: { x: number; y: number }, b: { x: number; y: number }): number => Math.hypot(a.x - b.x, a.y - b.y);
const flag = (v: View, id: string): boolean => v.s.milestones.some((m) => m.id === id && m.done);
const knows = (v: View, id: ResearchId): boolean => v.s.unlockedResearch.includes(id);
const colonies = (v: View): OutpostState[] => v.s.outposts.filter((o) => o.tier === 'colony').sort((a, b) => (b.stage ?? 0) - (a.stage ?? 0) || b.population - a.population);

function partsOf(s: SimStateSnapshot): string[] {
  const p = s.player;
  const spare = Object.keys(p.parts).filter((id) => p.parts[id] > 0);
  return [...p.ships.flatMap((x) => [...Object.values(x.core), ...x.mounts, ...x.bays]), ...spare].filter((id): id is string => !!id && id in MODULES);
}
const hasPart = (v: View, slot: SlotType, tier: number): boolean => partsOf(v.s).some((id) => MODULES[id].slot === slot && MODULES[id].tier >= tier);
const hulls = (v: View): HullId[] => [...v.s.player.ships.map((x) => x.chassis), ...v.s.player.ownedHulls];
/** Flies or owns things that the first chapters only lead to, so their shopping list says nothing new. */
const outgrown = (v: View): boolean => hulls(v).some((h) => h !== 'vesper' && h !== 'kestrel') || partsOf(v.s).some((id) => MODULES[id].tier >= 3);

const canMine = (s: SimStateSnapshot): boolean => s.stats.miningYieldPerSec > 0 && !isHeavy(s.player.hullId);
const isMining = (s: SimStateSnapshot): boolean => s.player.order.type === 'MINE';
const freeRoom = (s: SimStateSnapshot): number => s.stats.cargoCapacity - s.cargoUsed;
const isFull = (s: SimStateSnapshot): boolean => freeRoom(s) < Math.max(2, s.stats.cargoCapacity * 0.04);

function nearestOre(s: SimStateSnapshot, which: (id: ResourceId, a: AsteroidNode) => boolean = () => true): string | null {
  const room = freeRoom(s);
  const near = s.activeSystem.asteroids.filter((a) => a.amount >= 1 && !RESOURCES[a.resourceId].hidden && RESOURCES[a.resourceId].volumePerUnit <= room && which(a.resourceId, a));
  return near.sort((a, b) => dist(a, s.player) - dist(b, s.player))[0]?.id ?? null;
}

/** The ore in the hold and about what the exchange pays for it. Data, relics and goods may be wanted for something else. */
export function oreValue(s: SimStateSnapshot): number {
  let credits = 0;
  for (const [id, n] of Object.entries(s.player.cargo) as Array<[ResourceId, number]>) {
    const r = RESOURCES[id];
    if (!r || r.group !== 'ore' || isMade(r) || !(n > 0) || exchangeBuys(id) <= 0) continue;
    credits += priceSale(id, 1, n, Math.max(0, s.exchangeAllowance - credits)).credits;
  }
  return credits;
}

interface Place {
  id: string;
  name: string;
}
/** A station with a market in this system. */
function marketHere(s: SimStateSnapshot): Place | null {
  const shared = sharedStations(s);
  return s.activeSystem.stations[0] ?? [...s.structures, ...shared.filter((x) => mayUse(s, x))].find((x) => x.systemId === s.currentSystemId && x.hasMarket) ?? null;
}
const atMarket = (s: SimStateSnapshot): boolean => {
  const id = s.player.dockedStationId;
  return !!id && (s.activeSystem.stations.some((x) => x.id === id) || [...s.structures, ...sharedStations(s)].some((x) => x.id === id && x.hasMarket));
};
/** The nearest system with a market of the game's or the pilot's own. Cradle Prime at worst. */
function marketStar(s: SimStateSnapshot): StarSystemDef {
  const here = s.activeSystem.star;
  const ids = new Set([CORE_HOME_SYSTEM_ID, ...s.structures.filter((x) => x.hasMarket).map((x) => x.systemId)]);
  const stars = [...ids].map((id) => starById(s.knownStars, id)).filter((x): x is StarSystemDef => !!x && hasSystemMarket(x.id, [x], s.structures));
  return stars.sort((a, b) => dist(a, here) - dist(b, here))[0] ?? here;
}

/** The way to a page of a station, from wherever the ship is. `cradle` is for what only Cradle Exchange is sure to have. */
function toStation(v: View, tab: StationPage, label: string, cradle = false): Pick<Step, 'button' | 'go'> {
  const { s } = v;
  const core = s.activeSystem.stations[0];
  if (cradle ? core && s.player.dockedStationId === core.id : atMarket(s)) return { button: label, go: { do: 'station', tab } };
  const here = cradle ? core : marketHere(s);
  if (here) return { button: here.name.length > 22 ? 'Dock' : `Dock at ${here.name}`, go: { do: 'dock', id: here.id, tab } };
  const star = cradle ? (starById(s.knownStars, CORE_HOME_SYSTEM_ID) ?? s.activeSystem.star) : marketStar(s);
  return toSystem(star);
}
const toSystem = (star: StarSystemDef): Pick<Step, 'button' | 'go'> => ({ button: star.name.length > 18 ? 'Show on the map' : `Show ${star.name} on the map`, go: { do: 'map', systemId: star.id } });

/** Earning credits, for whatever is being saved up for. */
function toEarn(v: View): { text: string } & Pick<Step, 'button' | 'go'> {
  const { s } = v;
  if (isMining(s)) return { text: 'You are mining now. Sell when the hold is full.' };
  if (oreValue(s) > 0 && s.cargoUsed > s.stats.cargoCapacity * 0.6) return { text: 'Sell what you have mined.', ...toStation(v, 'market', 'Open Trade') };
  const ore = canMine(s) ? nearestOre(s) : null;
  if (ore) return { text: 'Mining and selling pays for it.', button: 'Mine the nearest asteroid', go: { do: 'mine', id: ore } };
  return { text: 'Jobs at a station pay for it too.', ...toStation(v, 'contracts', 'Open Jobs') };
}

function buy(v: View, text: string, cost: number, tab: StationPage, part?: string): Step {
  const meter = { label: 'Saved up', have: Math.floor(v.s.player.credits), need: cost };
  if (v.s.player.credits >= cost) {
    const way = toStation(v, tab, tab === 'shipyard' ? 'Open the shipyard' : 'Buy it here', true);
    if (part && (way.go?.do === 'station' || way.go?.do === 'dock')) way.go.part = part;
    // Somebody with credits to spare wants the price, not a full bar.
    return v.s.player.credits >= cost * 3 ? { text: `${text} It costs ${cr(cost)}.`, ...way } : { text, meter, ...way };
  }
  const earn = toEarn(v);
  return { ...earn, text: `${text} ${earn.text}`, meter };
}

const DATA_NAMES: Record<string, string> = { data: 'Survey Data', data_industrial: 'Industrial Data', data_combat: 'Combat Data', data_precursor: 'Precursor Data' };
/** The quickest way to each kind. */
const DATA_FROM: Record<string, string> = { data: 'Close scans of planets give Survey Data.', data_industrial: 'Mining by hand gives Industrial Data.', data_combat: 'Wrecks of drones hold Combat Data.', data_precursor: 'Ruins and vaults on planets hold Precursor Data.' };
const isQueued = (v: View, id: ResearchId): boolean => v.s.researchQueue.some((q) => q.id === id);

/** How much of something the pilot has within reach of research. */
function stored(s: SimStateSnapshot, id: ResourceId): number {
  const stores = [s.warehouses[s.currentSystemId], ...[...s.outposts, ...s.structures].filter((x) => x.systemId === s.currentSystemId).map((x) => x.storage)];
  return stores.reduce((n, x) => n + (x?.[id] ?? 0), s.player.cargo[id] ?? 0);
}
/** The first of a project and all it needs that is not finished. */
function firstMissing(v: View, id: ResearchId): ResearchId {
  const need = RESEARCH_TREE[id].requires.find((r) => !knows(v, r));
  return need ? firstMissing(v, need) : id;
}
function research(v: View, id: ResearchId, text: string): Step {
  const first = firstMissing(v, id);
  const r = RESEARCH_TREE[first];
  if (isQueued(v, first)) return { text: `${text} ${r.name} is on its way, also while you are offline.`, button: 'Open research', go: { do: 'empire', tab: 'research' } };
  const data = Object.entries(r.data).map(([d, n]) => `${Math.min(n as number, Math.floor(stored(v.s, d as ResourceId)))} of ${n} ${DATA_NAMES[d] ?? RESOURCES[d as ResourceId]?.name ?? d}`);
  const lead = first === id ? `${text} It takes` : `${text} Start with ${r.name}:`;
  const missing = Object.entries(r.data).find(([d, n]) => stored(v.s, d as ResourceId) < (n as number));
  const say = `${lead} ${cr(r.costCredits)}${r.costRelics ? ' and a relic' : ''}, and you have ${data.join(' and ')}.${missing ? ` ${DATA_FROM[missing[0]] ?? ''}` : ''}`.trimEnd();
  if (!missing && v.s.player.credits < r.costCredits) return { ...toEarn(v), text: say, meter: { label: 'Saved up', have: Math.floor(v.s.player.credits), need: r.costCredits } };
  return { text: say, button: 'Open research', go: { do: 'empire', tab: 'research' } };
}
/** Whether a project can be paid for now, or is already finished. */
function canResearch(v: View, id: ResearchId): boolean {
  if (knows(v, id)) return true;
  const first = firstMissing(v, id);
  const r = RESEARCH_TREE[first];
  return !isQueued(v, first) && v.s.player.credits >= r.costCredits && Object.entries(r.data).every(([d, n]) => stored(v.s, d as ResourceId) >= (n as number));
}

const outer = (s: SimStateSnapshot): StarSystemDef[] => s.knownStars.filter((x) => x.security !== 'CORE');
const nearestTo = (from: { x: number; y: number }, stars: StarSystemDef[]): StarSystemDef | undefined => stars.reduce<StarSystemDef | undefined>((best, x) => (!best || dist(x, from) < dist(best, from) ? x : best), undefined);
const isExotic = (id: ResourceId): boolean => RESOURCES[id].tier >= 2 && RESOURCES[id].group === 'ore';

interface Spot {
  x: number;
  y: number;
}
/** How close a straight flight comes to a place. */
function passes(from: Spot, to: Spot, by: Spot): number {
  const [dx, dy] = [to.x - from.x, to.y - from.y];
  const t = Math.max(0, Math.min(1, ((by.x - from.x) * dx + (by.y - from.y) * dy) / (dx * dx + dy * dy || 1)));
  return Math.hypot(from.x + dx * t - by.x, from.y + dy * t - by.y);
}
const SPARE = 40; // Kept clear of what the drones can see.
/** Whether a ship can fly to an asteroid and mine it without any drone on patrol noticing. */
const isQuiet = (drones: DroneEntity[], from: Spot, to: Spot): boolean => drones.every((d) => passes(from, to, { x: d.anchorX, y: d.anchorY }) > d.patrolRadius + d.aggroRange + SPARE);

const quietStars = new Map<string, boolean>();
/** Whether a ship that arrives from a system finds rare ore there, away from the drones. */
function hasQuietOre(star: StarSystemDef, from: StarSystemDef): boolean {
  const key = `${star.seed}:${star.id}:${from.id}`;
  let quiet = quietStars.get(key);
  if (quiet === undefined) {
    const sys = hydrateStarSystem(star);
    const angle = Math.atan2(from.y - star.y, from.x - star.x);
    const edge = RULES.map.arrivalRadius * systemScale(star);
    const at = { x: Math.cos(angle) * edge, y: Math.sin(angle) * edge };
    quiet = sys.asteroids.some((a) => isExotic(a.resourceId) && !RESOURCES[a.resourceId].hidden && isQuiet(sys.drones, at, a));
    quietStars.set(key, quiet);
  }
  return quiet;
}
const DETOUR = 1.5; // How much further than the nearest system a quiet one may be.
/** The nearest charted system past the gulf where the ship can stay. One with rare ore away from the drones comes first. */
function frontier(s: SimStateSnapshot): StarSystemDef | undefined {
  const here = s.activeSystem.star;
  const open = outer(s).filter((x) => x.id !== here.id && s.chartedSystemIds.has(x.id) && x.hazardLevel <= Math.max(1, s.stats.hazardRating));
  const near = nearestTo(here, open);
  return near && (nearestTo(here, open.filter((x) => dist(x, here) <= dist(near, here) * DETOUR && hasQuietOre(x, here))) ?? near);
}

function chart(v: View): Step {
  const { s } = v;
  const text = 'You can only jump to systems on your map. Ping from the edge of the Core to find the ones across the gulf.';
  const here = s.activeSystem.star;
  const hidden = outer(s).filter((x) => !s.chartedSystemIds.has(x.id));
  const near = nearestTo(here, hidden);
  if (!near || dist(near, here) <= scanRangeHere(s)) return { text: 'Something lies in range of your scanner that is not on your map yet.', button: 'Ping', go: { do: 'ping' } };
  // The charted system from which a ping reaches furthest out.
  const charted = s.knownStars.filter((x) => s.chartedSystemIds.has(x.id) && x.hazardLevel <= s.stats.hazardRating);
  const gap = (x: StarSystemDef): number => dist(nearestTo(x, hidden)!, x);
  const from = charted.reduce((best, x) => (gap(x) < gap(best) ? x : best), charted[0] ?? here);
  return from.id === here.id ? { text, button: 'Ping', go: { do: 'ping' } } : { text, ...toSystem(from) };
}

function bringHome(v: View): Step {
  const { s } = v;
  const carried = (Object.keys(s.player.cargo) as ResourceId[]).filter((id) => (s.player.cargo[id] ?? 0) > 0 && (id === 'relic' || isExotic(id)));
  const calm = (a: AsteroidNode): boolean => isQuiet(s.activeSystem.drones, s.player, a);
  const quiet = canMine(s) ? (nearestOre(s, (id, a) => id === 'helion3' && calm(a)) ?? nearestOre(s, (id, a) => isExotic(id) && calm(a))) : null;
  const ore = quiet ?? (canMine(s) ? (nearestOre(s, (id) => id === 'helion3') ?? nearestOre(s, isExotic)) : null);
  if (carried.length && (!ore || isFull(s) || s.cargoUsed > s.stats.cargoCapacity * 0.6)) return { text: `You carry ${RESOURCES[carried[0]].name}. Cradle pays best for it.`, ...toStation(v, 'market', 'Open Trade', true) };
  const drones = s.activeSystem.drones.length > 0;
  const text = `Most systems out here have Helion-3, which is worth nine times as much as Ferrite. Sell it at Cradle.${quiet && drones ? ' The one chosen here is away from the drones.' : ''}${drones ? ' Two drones can destroy a starter ship in ten seconds. When they come, press Combat, or jump away before your shield is gone.' : ''}`;
  if (isMining(s) && ore) return { text };
  if (ore) return { text, button: `Mine ${RESOURCES[s.activeSystem.asteroids.find((a) => a.id === ore)!.resourceId].name}`, go: { do: 'mine', id: ore } };
  const star = frontier(s);
  return star ? { text, ...toSystem(star) } : { text };
}

function cross(v: View): Step {
  const { s } = v;
  const star = frontier(s);
  const unsafe = s.stats.hazardRating < 1;
  const text = unsafe
    ? 'The ship you fly lasts about 14 seconds out there. Fit the tier II shield first.'
    : star && getInsuranceWarning(s, star)
      ? 'Fill the tank, empty the hold and insure your ship first. Without insurance, a ship that is lost out there is gone with all its parts.'
      : 'Fill the tank and empty the hold first. If you lose your ship out there, what it carries stays behind.';
  if (unsafe) return { text, ...toStation(v, 'fitting', 'Open ship parts', true) };
  return star ? { text: `${star.name} is ${Math.round(dist(star, s.activeSystem.star))} light years away. ${text}`, ...toSystem(star) } : { text };
}

/** Raising the colony that is furthest along to a stage. */
function grow(v: View, stage: number): Step {
  const op = colonies(v)[0];
  if (!op) return { text: 'You need a colony first.', button: 'Open your holdings', go: { do: 'empire', tab: 'outposts' } };
  const now = TOWN.stages[op.stage ?? 0];
  const next = TOWN.stages[Math.min(stage, (op.stage ?? 0) + 1)];
  const goods = Object.entries(next.goods ?? {}).map(([id, n]) => `${n} ${RESOURCES[id as ResourceId].name}s`);
  const full = op.population >= now.people - 0.5;
  const price = [cr(next.credits), ...goods].join(' and ');
  const text = full ? `${op.planetName} is full. Becoming a ${next.name} costs about ${price}.` : `${op.planetName} needs ${now.people.toLocaleString('en-US')} people before it can become a ${next.name}. Build homes and keep it supplied.`;
  const here = op.systemId === v.s.currentSystemId;
  return {
    text,
    meter: full ? undefined : { label: 'People', have: Math.floor(op.population), need: now.people },
    ...(here ? { button: 'Open the colony', go: { do: 'planet', id: op.planetId } as Go } : toSystem(starById(v.s.knownStars, op.systemId) ?? v.s.activeSystem.star)),
  };
}
const atStage = (v: View, stage: number): boolean => colonies(v).some((o) => (o.stage ?? 0) >= stage);

/** The planet of a colony, or one worth a visit. */
function toPlanet(v: View, label: string): Pick<Step, 'button' | 'go'> {
  const { s } = v;
  const first = [...s.activeSystem.planets].sort((a, b) => a.orbitRadius - b.orbitRadius)[0];
  return first ? { button: label, go: { do: 'planet', id: first.id } } : toSystem(marketStar(s));
}
function openHoldings(label = 'Open your holdings'): Pick<Step, 'button' | 'go'> {
  return { button: label, go: { do: 'empire', tab: 'outposts' } };
}
const make = (v: View, text: string, id: ResearchId): Step => (knows(v, id) ? { text, ...toStation(v, 'workshop', 'Open the workshop') } : research(v, id, text));

function part(id: string, title: string, why: string): Milestone {
  const m = MODULES[id];
  return {
    id,
    title,
    icon: `${m.slot}-${m.tier}`,
    why: `${why} It costs ${cr(m.cost)}.`,
    done: (v) => hasPart(v, m.slot, m.tier) || outgrown(v),
    step: (v) => buy(v, why, m.cost, 'fitting', id),
  };
}

// ---- The chapters.

export const CHAPTERS: Chapter[] = [
  {
    title: 'First credits',
    about: 'Mine, sell, and buy a better laser.',
    milestones: [
      {
        id: 'mine', title: 'Mine your first ore', icon: 'ferrite',
        why: 'Ore is your first income. Your ship flies to the asteroid and starts by itself.',
        done: (v) => v.s.statsTracker.oreMined > 0 || flag(v, 'm1') || outgrown(v),
        step: (v) => {
          const ore = nearestOre(v.s);
          const text = 'Your ship flies to the asteroid and starts by itself. A full hold takes about a minute and a half.';
          if (isMining(v.s)) return { text: 'Your ship is on its way to the asteroid.' };
          return ore ? { text, button: 'Mine the nearest asteroid', go: { do: 'mine', id: ore } } : { text, ...toSystem(marketStar(v.s)) };
        },
      },
      {
        id: 'sell', title: 'Sell your first load', icon: 'ui_market',
        why: 'Dock at Cradle Exchange and sell your hold. Each unit you sell lowers the price a little, so mixed ores earn more.',
        done: (v) => flag(v, 'm1') || outgrown(v),
        step: (v) => {
          const { s } = v;
          const meter = { label: 'Hold', have: Math.round(s.cargoUsed), need: s.stats.cargoCapacity };
          const ore = nearestOre(s);
          if (s.cargoUsed < s.stats.cargoCapacity * 0.6 && ore && !isMining(s)) return { text: 'Fill the hold, then sell it at Cradle Exchange.', meter, button: 'Mine the nearest asteroid', go: { do: 'mine', id: ore } };
          if (isMining(s)) return { text: 'Your hold is filling up. Once it is full, sell it at Cradle Exchange.', meter };
          return { text: 'Cradle Exchange buys every kind of ore.', meter, ...toStation(v, 'market', 'Open Trade') };
        },
      },
      part('mining_t2', 'Buy a better mining laser', 'It doubles what you mine, so everything after it comes sooner.'),
    ],
  },
  {
    title: 'Ready for the Frontier',
    about: 'Fit your ship for the jump across the gulf.',
    milestones: [
      part('drive_t2', 'Buy a stronger jump drive', 'It jumps 23 light years, enough to leave the Core.'),
      part('shield_t2', 'Buy a shield against radiation', 'Without it, a starter ship lasts about 14 seconds in the Frontier.'),
      part('tank_t2', 'Buy a bigger fuel tank', 'It holds enough for the way out and back.'),
      part('scanner_t2', 'Buy a better scanner', 'It sees 27 light years, far enough to find the systems across the gulf.'),
      {
        id: 'chart', title: 'Find a system across the gulf', icon: 'ui_scan',
        why: 'You can only jump to systems on your map. A ping adds everything in range of your scanner.',
        done: (v) => flag(v, 'm3') || flag(v, 'm4') || outer(v.s).some((x) => v.s.chartedSystemIds.has(x.id)),
        step: chart,
      },
    ],
  },
  {
    title: 'Across the gulf',
    about: 'Bring back what the Core does not have.',
    milestones: [
      {
        id: 'cross', title: 'Jump to the Frontier', icon: 'drive-2',
        why: 'The richest ores, the relics and the drones are all out there.',
        done: (v) => flag(v, 'm4') || v.s.statsTracker.gulfsCrossed > 0 || outgrown(v),
        step: cross,
      },
      {
        id: 'exotics', title: 'Bring Helion-3 back to Cradle', icon: 'helion3',
        why: 'It is worth nine times as much as Ferrite. Relics and other rare ores count too.',
        done: (v) => flag(v, 'm5') || outgrown(v),
        step: bringHome,
      },
      {
        id: 'hull', title: 'Buy a Kestrel', icon: 'kestrel',
        why: `It holds 150 m³ and mines half as fast again. It costs ${cr(HULLS.kestrel.cost)}.`,
        done: (v) => hulls(v).some((h) => h !== 'vesper'),
        step: (v) => buy(v, 'It holds 150 m³ and mines half as fast again.', HULLS.kestrel.cost, 'shipyard'),
      },
    ],
  },
  {
    title: 'Work that runs itself',
    about: 'Research, outposts and ships without a pilot.',
    milestones: [
      {
        id: 'research', title: 'Finish a research project', icon: 'ui_research',
        why: 'Research opens nearly everything from here on. Mining by hand gives 1 Industrial Data for every 50 ore.',
        done: (v) => flag(v, 'm6') || v.s.unlockedResearch.length > 0,
        ready: (v) => canResearch(v, 'deposit_analysis'),
        step: (v) => research(v, 'deposit_analysis', 'You mine 10% faster with Deposit Analysis.'),
      },
      {
        id: 'haul', title: 'Deliver a job', icon: 'ui_jobs',
        why: 'Stations have jobs every day. You carry goods from one colony to another, and need no credits to start.',
        exists: (v) => !!v.s.hauls,
        done: (v) => (v.s.hauls?.record.done ?? 0) > 0,
        step: (v) => (v.s.hauls?.taken.length ? { text: 'The bar at the top shows the way for the job you took.' } : { text: 'Carry goods from one colony to another. You need no credits to start.', ...toStation(v, 'contracts', 'Open Jobs') }),
      },
      {
        id: 'outpost', title: 'Set up an outpost', icon: 'ui_supplies',
        why: 'It digs up ore on a planet by itself. Your first two cost nothing to keep.',
        done: (v) => flag(v, 'm7') || v.s.outposts.length > 0,
        ready: (v) => canResearch(v, 'outpost_automation'),
        step: (v) => {
          const text = 'An outpost digs up ore on a planet by itself.';
          if (!knows(v, 'outpost_automation')) return research(v, 'outpost_automation', text);
          const cost = getOutpostDeployCost(v.s.activeSystem.star.security);
          const meter = { label: 'Saved up', have: Math.floor(v.s.player.credits), need: cost };
          return v.s.player.credits >= cost ? { text: `${text} One here costs ${cr(cost)}.`, ...openHoldings('Choose a planet') } : { ...toEarn(v), text, meter };
        },
      },
      {
        id: 'aiship', title: 'Get a ship that mines for you', icon: 'ui_fleet',
        why: `An AI miner works in a system by itself. It costs ${cr(FLEET_SHIP_DEFS.miner.costCredits)}, after the research project ${RESEARCH_TREE.fleet_ai.name}.`,
        done: (v) => flag(v, 'm10') || v.s.fleetShips.length > 0,
        ready: (v) => canResearch(v, 'fleet_ai'),
        step: (v) => {
          const text = 'An AI miner works in a system by itself.';
          return knows(v, 'fleet_ai') ? buy(v, `${text} Find it at the end of the shipyard page, under AI ships.`, FLEET_SHIP_DEFS.miner.costCredits, 'shipyard') : research(v, 'fleet_ai', text);
        },
      },
    ],
  },
  {
    title: 'Your first colony',
    about: 'Explore a planet and build a town on it.',
    milestones: [
      {
        id: 'land', title: 'Explore a planet', icon: 'ui_planet',
        why: 'Scan a planet and land a rover. It costs nothing, and brings back ore and data. A colony can only stand where a rover has been.',
        done: (v) => !!v.m.landed || !!v.s.expedition || flag(v, 'm11') || !!v.s.crew?.members.some((c) => c.trips > 0),
        step: (v) => ({ text: 'Scan a planet, then land a rover. It costs nothing, and brings back ore and data.', ...toPlanet(v, 'Open a planet') }),
      },
      {
        id: 'colony', title: 'Found a colony', icon: 'ui_colony',
        why: 'A colony digs much more than an outpost, and pays you wages. It grows out of one of your outposts.',
        done: (v) => flag(v, 'm11') || colonies(v).length > 0,
        ready: (v) => canResearch(v, 'colony_habitats'),
        step: (v) => {
          const text = 'A colony grows out of an outpost, and digs much more.';
          if (!knows(v, 'colony_habitats')) return research(v, 'colony_habitats', text);
          const op = v.s.outposts.find((o) => o.systemId === v.s.currentSystemId);
          if (!v.s.outposts.length) return { text: `${text} Set up an outpost first.`, ...openHoldings('Choose a planet') };
          return op ? { text: `${text} Land a rover on ${op.planetName} to find a good place.`, button: 'Open the planet', go: { do: 'planet', id: op.planetId } } : { text, ...openHoldings() };
        },
      },
      {
        id: 'settlement', title: 'Grow it into a Settlement', icon: 'ui_people',
        why: 'With 100 people a Camp can become a Settlement, with more room to build and a second mine.',
        done: (v) => atStage(v, 1),
        ready: (v) => colonies(v).length > 0,
        step: (v) => grow(v, 1),
      },
      {
        id: 'town', title: 'Grow it into a Town', icon: 'ui_colony',
        why: 'With 500 people a Settlement can become a Town, which digs in three places and reaches one hex further.',
        done: (v) => atStage(v, 2),
        ready: (v) => colonies(v).length > 0,
        step: (v) => grow(v, 2),
      },
      {
        id: 'governor', title: 'Choose a governor', icon: 'ui_crew',
        why: 'A governor runs a colony for you, and only asks you two questions now and then.',
        done: (v) => colonies(v).some((o) => o.governor && !o.standIn),
        ready: (v) => colonies(v).length > 0,
        step: () => ({ text: 'A governor runs a colony for you, and only asks you two questions now and then.', ...openHoldings() }),
      },
    ],
  },
  {
    title: 'Further out',
    about: 'Stations, the workshop, and ships that can go anywhere.',
    milestones: [
      {
        id: 'station', title: 'Build a station', icon: 'ui_station',
        why: 'A station gives you a market, storage or a workshop wherever you want one. The smallest with a market costs 3,400 cr and some ore.',
        done: (v) => flag(v, 'm8') || v.s.structures.length > 0,
        ready: (v) => v.s.player.credits >= 3400,
        step: (v) => {
          const text = 'It gives you a market, storage or a workshop wherever you want one.';
          const meter = { label: 'Saved up', have: Math.floor(v.s.player.credits), need: 3400 };
          return v.s.player.credits >= 3400 ? { text, button: 'Open the station builder', go: { do: 'empire', tab: 'build' } } : { ...toEarn(v), text, meter };
        },
      },
      {
        id: 'relay', title: 'Build a jump relay', icon: 'ui_next',
        why: 'Relays take you between systems for a little fuel, however far your drive reaches. One also lets you found colonies outside the Core.',
        done: (v) => flag(v, 'm9') || v.s.structures.some((x) => x.hasJumpRelay),
        ready: (v) => canResearch(v, 'jump_relay_tech'),
        step: (v) => {
          const text = 'Jumps between relays need little fuel, however far your drive reaches.';
          return knows(v, 'jump_relay_tech') ? { text, button: 'Open the station builder', go: { do: 'empire', tab: 'build' } } : research(v, 'jump_relay_tech', text);
        },
      },
      {
        id: 'crew', title: 'Send a crew down', icon: 'ui_crew',
        why: 'A crew stays out longer than a rover, camps, and goes underground. Hiring costs 400 cr for each person, and a trip for three about 1,400 cr.',
        exists: (v) => !!v.s.crew,
        done: (v) => !!v.s.expedition?.crew || !!v.s.crew?.members.some((c) => c.trips > 0),
        ready: (v) => v.s.player.credits >= (v.s.crew?.members.length ? 1400 : 2600),
        step: (v) => ({ text: 'A crew stays out longer than a rover, camps, and goes underground. Three people cost about 2,600 cr for their first trip.', ...toPlanet(v, 'Open a planet') }),
      },
      {
        id: 'tier3', title: 'Make a tier III part', icon: 'drive-3',
        why: 'No shop sells them. You make them in a workshop, out of ore from far away.',
        done: (v) => partsOf(v.s).some((id) => MODULES[id].tier === 3),
        ready: (v) => canResearch(v, 'fusion_assembly'),
        step: (v) => make(v, 'No shop sells tier III, so you make it in a workshop.', 'fusion_assembly'),
      },
      {
        id: 'ward', title: 'Fit a ward', icon: 'ward-2',
        why: 'With one, a ship can stay where nothing else can, more than 350 light years out. Its ore has to be searched for.',
        done: (v) => hasPart(v, 'ward', 2),
        ready: (v) => canResearch(v, 'voidglass_wards'),
        step: (v) => make(v, 'With a ward your ship can stay more than 350 light years out.', 'voidglass_wards'),
      },
    ],
  },
  {
    title: 'Great works',
    about: 'A City, and the biggest things there are.',
    milestones: [
      {
        id: 'city', title: 'Grow a City', icon: 'ui_colony',
        why: 'With 1,500 people a Town can become a City, which has room for 5,000.',
        done: (v) => atStage(v, 3),
        ready: (v) => colonies(v).length > 0,
        step: (v) => grow(v, 3),
      },
      {
        id: 'frigate', title: 'Build a frigate', icon: 'halberd',
        why: 'The Halberd is for fighting, and the Auger digs more than any other ship.',
        done: (v) => hulls(v).some((h) => h === 'halberd' || h === 'auger' || isHeavy(h)),
        ready: (v) => canResearch(v, 'frigate_keels'),
        step: (v) => make(v, 'The Halberd is for fighting, and the Auger for digging.', 'frigate_keels'),
      },
      {
        id: 'project', title: 'Finish a grand project', icon: 'ui_monument',
        why: 'Each City can build one. It covers seven hexes, can be seen from orbit, and does what no other building can.',
        done: (v) => v.s.outposts.some((o) => o.project?.done),
        ready: (v) => atStage(v, 3),
        step: (v) => {
          const city = colonies(v)[0];
          if (city && !atStage(v, 3)) {
            const way = grow(v, 3);
            return { ...way, text: `Only a City can build one. ${way.text}` };
          }
          const text = city?.project ? `Bring ${city.planetName} what its grand project still needs, as slowly as you like.` : 'Each City can build one, such as a Space Elevator or a Great Dome. Beginning is free.';
          if (!city) return { text, ...openHoldings() };
          return city.systemId === v.s.currentSystemId ? { text, button: 'Open the City', go: { do: 'planet', id: city.planetId } } : { text, ...toSystem(starById(v.s.knownStars, city.systemId) ?? v.s.activeSystem.star) };
        },
      },
      {
        id: 'cruiser', title: 'Build a cruiser', icon: 'rampart',
        why: 'It needs a Dry Dock on a station of yours, a crew of 40 or more, and 36 hours to build.',
        done: (v) => hulls(v).some((h) => isHeavy(h)),
        ready: (v) => canResearch(v, 'cruiser_keels'),
        step: (v) => {
          const text = 'It is built in a Dry Dock, and steered from its own helm.';
          if (!knows(v, 'cruiser_keels')) return research(v, 'cruiser_keels', text);
          if (v.s.player.sites?.length) return { text: 'Your cruiser is being built. Bring the parts that it still needs.', ...toStation(v, 'shipyard', 'Open the shipyard') };
          const dock = v.s.structures.some((x) => Object.values(x.grid).includes('dry_dock'));
          return dock ? { text: `${text} Dock at the station that has yours.`, button: 'Show your stations', go: { do: 'empire', tab: 'build' } } : { text: `${text} Add one to a station of yours.`, button: 'Open the station builder', go: { do: 'empire', tab: 'build' } };
        },
      },
      {
        id: 'capital', title: 'Build a capital ship', icon: 'monolith',
        why: 'The Monolith can break the shields of the strongest Hive stronghold, and the Haven is a home for you and six friends.',
        done: (v) => hulls(v).some((h) => HULLS[h]?.yard?.at === 'great_slip'),
        ready: (v) => canResearch(v, 'capital_keels'),
        step: (v) => {
          const text = 'It is built in a Great Slip, in 4 days, and needs a crew of 200 or more.';
          if (!knows(v, 'capital_keels')) return research(v, 'capital_keels', text);
          if (v.s.player.sites?.length) return { text: 'Your ship is being built. Bring the parts that it still needs.', ...toStation(v, 'shipyard', 'Open the shipyard') };
          const slip = v.s.structures.some((x) => Object.values(x.grid).includes('great_slip'));
          return slip ? { text: `${text} Dock at the station that has yours.`, button: 'Show your stations', go: { do: 'empire', tab: 'build' } } : { text: `${text} Add one to a station of yours.`, button: 'Open the station builder', go: { do: 'empire', tab: 'build' } };
        },
      },
      {
        id: 'flagship', title: 'Build the Leviathan', icon: 'leviathan',
        why: 'There is no larger ship. Your AI escorts can fly with it, and the Hive will come looking for it.',
        done: (v) => hulls(v).includes('leviathan'),
        ready: (v) => canResearch(v, 'leviathan'),
        step: (v) => {
          const text = 'It is built in a Great Slip, in 10 days, and needs a crew of 600.';
          if (!knows(v, 'leviathan')) return research(v, 'leviathan', text);
          if (v.s.player.sites?.some((s) => s.chassis === 'leviathan')) return { text: 'Your flagship is being built. Bring the parts that it still needs.', ...toStation(v, 'shipyard', 'Open the shipyard') };
          return { text: `${text} Dock at the station that has yours.`, button: 'Show your stations', go: { do: 'empire', tab: 'build' } };
        },
      },
      {
        id: 'monument', title: 'Raise a monument', icon: 'ui_monument',
        why: 'It does nothing but stand there, with your callsign, on the map of everyone.',
        exists: (v) => !!v.s.monuments,
        done: (v) => ownMonuments(v.s).length > 0,
        ready: (v) => v.s.player.credits >= 100_000,
        step: () => ({ text: 'It stands on the map of everyone, with your callsign. It costs 100,000 cr and goods.', button: 'Choose a monument', go: { do: 'empire', tab: 'monuments' } }),
      },
    ],
  },
];

// ---- What comes next.

/** Small things that cannot wait for a goal. */
export function situation(v: View): NextStep | null {
  const { s } = v;
  const p = s.player;
  const star = s.activeSystem.star;
  const docked = !!p.dockedStationId;

  if (!docked && p.hazardDamageRate > 0) {
    const safe = nearestTo(star, s.knownStars.filter((x) => x.id !== star.id && s.chartedSystemIds.has(x.id) && x.hazardLevel <= s.stats.hazardRating));
    return { id: 'hazard', urgent: true, tone: 'bad', icon: 'ui_shield', title: 'Leave this system', text: `Your ship loses ${Math.round(p.hazardDamageRate)} shield and hull a second here. It needs a hazard rating of ${star.hazardLevel}, and has ${s.stats.hazardRating}.`, ...(safe ? toSystem(safe) : {}) };
  }

  const fuel = fuelStep(v);
  if (fuel) return fuel;

  const starving = s.outposts.flatMap((op) => (op.tier === 'colony' ? needs(op).filter((n) => !n.met && op.population > TOWN.needs.find((x) => x.id === n.id)!.without + 0.5).map((n) => ({ op, id: n.id })) : []))[0];
  const value = oreValue(s);
  if (docked && atMarket(s) && value >= 50)
    return { id: 'sell-here', urgent: true, icon: 'ui_market', title: 'Sell your ore', text: `You are docked, and the ore in your hold is worth about ${about(value)}.`, button: 'Open Trade', go: { do: 'station', tab: 'market' } };
  if (!docked && isFull(s) && value >= 50)
    return { id: 'full', urgent: true, icon: 'ui_hold', title: 'Your hold is full', text: `The ore in it is worth about ${about(value)}.`, ...toStation(v, 'market', 'Open Trade') };
  if (starving) {
    const name = RESOURCES[starving.id].name;
    return { id: 'starving', urgent: true, tone: 'warn', icon: starving.id, title: `${starving.op.planetName} has no ${name}`, text: `${sentence(shortText(starving.op, starving.id))}. Bring some, or have it delivered.`, ...openHoldings() };
  }
  return null;
}
const sentence = (t: string): string => t.charAt(0).toUpperCase() + t.slice(1);

function fuelStep(v: View): NextStep | null {
  const { s } = v;
  const p = s.player;
  const share = p.fuel / s.stats.maxFuel;
  const base = { id: 'fuel', urgent: true, tone: 'warn' as const, icon: 'ui_fuel' };
  if (share >= 0.6 || s.instantJump) return null;
  if (marketHere(s)) return share < 0.2 ? { ...base, title: 'Your tank is nearly empty', text: `${Math.floor(p.fuel)} of ${s.stats.maxFuel} fuel left. A station fills it up for 2 cr a unit.`, ...toStation(v, 'ship', 'Refuel') } : null;
  const home = marketStar(s);
  const way = planRoute(s, home.id);
  // A long way home needs stops in any case, so only the next jump counts.
  if (way ? !way[0]?.refuel : share >= 0.15) return null;
  const title = 'Not enough fuel to get home';
  const ice = Math.floor(p.cargo.deuterium ?? 0);
  if (ice > 0) return { ...base, title, text: `You carry ${ice} Deuterium Ice. Each makes 18 fuel.`, button: 'Turn it into fuel', go: { do: 'refine', units: Math.min(ice, Math.ceil((s.stats.maxFuel - p.fuel) / 18)) } };
  const text = 'Mine some Deuterium Ice here and turn it into fuel. Each makes 18.';
  if (!canMine(s)) {
    const icy = s.activeSystem.planets.find((x) => x.primaryResource === 'deuterium' || x.secondaryResource === 'deuterium');
    return { ...base, title, text: `Deuterium Ice makes 18 fuel each. This ship can't mine it, but a rover can bring some up from ${icy?.name ?? 'an icy planet'}.`, ...(icy ? { button: 'Open the planet', go: { do: 'planet', id: icy.id } as Go } : {}) };
  }
  if (freeRoom(s) < RESOURCES.deuterium.volumePerUnit) return { ...base, title, text: 'Your hold is full. Dump something you can spare from it on the Ship tab, then mine Deuterium Ice. Each makes 18 fuel.' };
  if (isMining(s)) return { ...base, title, text };
  const ore = canMine(s) ? nearestOre(s, (id) => id === 'deuterium') : null;
  return { ...base, title, text, ...(ore ? { button: 'Mine Deuterium Ice', go: { do: 'mine', id: ore } as Go } : {}) };
}

export interface MilestoneView {
  milestone: Milestone;
  done: boolean;
  skipped: boolean;
}
export interface ChapterView {
  title: string;
  about: string;
  number: number;
  items: MilestoneView[];
  done: number;
}
export interface Progress {
  chapters: ChapterView[];
  /** The goal to do next, if any is left. */
  goal: Milestone | null;
  /** The chapter that it is in, from 0. The last one once all is done. */
  current: number;
}

export function progress(v: View): Progress {
  const chapters = CHAPTERS.map((c, i) => {
    const items = c.milestones
      .filter((m) => m.exists?.(v) ?? true)
      .map((m) => ({ milestone: m, done: m.done(v), skipped: !!v.m.skipped?.includes(m.id) }));
    return { title: c.title, about: c.about, number: i + 1, items, done: items.filter((x) => x.done).length };
  });
  const open = chapters.flatMap((c, i) => c.items.filter((x) => !x.done && !x.skipped).map((x) => ({ m: x.milestone, i })));
  // A chapter's goals that have to wait don't hold up those after them, but never for more than two chapters.
  const next = open.find(({ m, i }) => i <= open[0].i + 2 && (m.ready?.(v) ?? true)) ?? open[0];
  return { chapters, goal: next?.m ?? null, current: next?.i ?? chapters.length - 1 };
}

/** What the card says now, or null once every goal is reached and nothing is pressing. */
export function nextStep(v: View, p = progress(v)): NextStep | null {
  const now = situation(v);
  if (now) return now;
  return p.goal && { id: p.goal.id, title: p.goal.title, icon: p.goal.icon, urgent: false, ...p.goal.step(v) };
}
