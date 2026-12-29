/** Surveying planets from orbit, driving a rover on the ground, and running colonies. Mirrored by server/internal/planet. */
import { RESOURCES } from './catalog';
import {
  COLONY_EVENTS,
  createSites,
  createVault,
  hexDistance,
  hexesWithin,
  hexNeighbors,
  pickWeighted,
  PLANET_RULES,
  rollLoot,
  settlementBonus,
  SITES,
  stepVault,
  TERRAIN_BY_CHAR,
  TRAITS,
  type ColonyEventDef,
  type Deposit,
  type GroundFeatures,
  type PlanetProfile,
  type PlanetSurface,
  type VaultAction,
  type VaultState,
} from './planets';
import { hashString, SeededRng } from './prng';
import type { OutpostState, PlanetBody, ResourceId } from './types';

// What a player knows about a hex, as bits added to '0' and kept as one char for each hex.
export const KNOW_ROUGH = 1;
export const KNOW_TERRAIN = 2;
export const KNOW_DEPOSITS = 4;
export const KNOW_SITES = 8; // until sites move
export const EXPLORED = 16;

export type SurveyFocus = 'minerals' | 'terrain' | 'signals';
const FOCUS_BITS: Record<SurveyFocus, number> = { minerals: KNOW_DEPOSITS, terrain: KNOW_TERRAIN, signals: KNOW_SITES };

export interface PlanetRecord {
  known: string;
  epoch: number;
  passes: string[]; // 'minerals:0' and so on, this epoch
  used: number[]; // hexes of sites already dealt with, this epoch
  traitsKnown: number;
}

export interface Expedition {
  planetId: string;
  landing: number;
  hex: number;
  power: number;
  maxPower: number;
  hull: number;
  haul: Partial<Record<ResourceId, number>>;
  site: string | null; // waiting for a choice
  vault: VaultState | null;
  log: string;
}

/** One planet as one player finds it. */
export interface Ground {
  planet: PlanetBody;
  profile: PlanetProfile;
  surface: PlanetSurface;
  sites: Map<number, string>;
  record: PlanetRecord;
  /** Seeds what choices lead to. On a server it differs for each player. */
  luck: (what: string) => number;
}

export interface GroundResult {
  error?: string;
  message?: string;
  severity?: 'info' | 'success' | 'warn' | 'danger';
  /** The expedition is over; 'lost' leaves the haul behind and costs a repair fee. */
  ended?: 'home' | 'lost';
  vaultOpened?: boolean;
}

export const haulVolume = (haul: Partial<Record<ResourceId, number>>) =>
  Object.entries(haul).reduce((sum, [id, n]) => sum + RESOURCES[id as ResourceId].volumePerUnit * (n ?? 0), 0);

const bits = (rec: PlanetRecord, hex: number) => rec.known.charCodeAt(hex) - 48;
export const knows = (known: string, hex: number, bit: number) => ((known.charCodeAt(hex) - 48) & bit) !== 0;

function learn(rec: PlanetRecord, hexes: Iterable<number>, bit: number): void {
  const chars = rec.known.split('');
  for (const h of hexes) chars[h] = String.fromCharCode(48 + ((chars[h].charCodeAt(0) - 48) | bit));
  rec.known = chars.join('');
}

export function newRecord(profile: PlanetProfile, epoch: number): PlanetRecord {
  return { known: '0'.repeat(profile.width * profile.height), epoch, passes: [], used: [], traitsKnown: 1 };
}

/** Sites have moved: scans can be repeated and what was known about them is out of date. */
export function refreshRecord(rec: PlanetRecord, epoch: number): void {
  if (rec.epoch === epoch) return;
  rec.epoch = epoch;
  rec.passes = [];
  rec.used = [];
  rec.known = Array.from(rec.known, (c) => String.fromCharCode(48 + ((c.charCodeAt(0) - 48) & ~KNOW_SITES))).join('');
}

export function currentSites(profile: PlanetProfile, surface: PlanetSurface, rec: PlanetRecord): Map<number, string> {
  return createSites(profile, surface, rec.epoch);
}

/** Without a focus this is the first rough scan. After that, each pass covers one thing in one third of the planet. */
export function survey(g: Ground, focus?: SurveyFocus, sector = 0, extraPasses = 0): GroundResult {
  const { record: rec, profile } = g;
  const { surveySectors } = PLANET_RULES.rules;
  const surveyPasses = PLANET_RULES.rules.surveyPasses + extraPasses;
  const all = Array.from({ length: rec.known.length }, (_, i) => i);
  if (!focus) {
    if (knows(rec.known, 0, KNOW_ROUGH)) return { error: 'You already have a rough map of this planet.' };
    learn(rec, all, KNOW_ROUGH);
    return { message: `Rough map of ${g.planet.name} complete. Choose what to look at closely.`, severity: 'success' };
  }
  if (!FOCUS_BITS[focus] || !Number.isInteger(sector) || sector < 0 || sector >= surveySectors) return { error: 'Unknown survey pass.' };
  if (!knows(rec.known, 0, KNOW_ROUGH)) return { error: 'Make a rough scan first.' };
  if (rec.passes.length >= surveyPasses) return { error: 'No detailed passes left until the sites change.' };
  const key = `${focus}:${sector}`;
  if (rec.passes.includes(key)) return { error: 'You have already scanned that.' };
  rec.passes.push(key);
  const from = Math.floor((sector * profile.width) / surveySectors);
  const to = Math.floor(((sector + 1) * profile.width) / surveySectors);
  learn(rec, all.filter((h) => h % profile.width >= from && h % profile.width < to), FOCUS_BITS[focus]);
  if (focus === 'terrain') rec.traitsKnown = Math.min(profile.traits.length, rec.traitsKnown + 1);
  return { message: `Detailed ${focus} pass complete. ${surveyPasses - rec.passes.length} left.`, severity: 'success' };
}

/** strain is how much of the usual power radiation and storms cost. */
export function startExpedition(g: Ground, hex: number, strain = 1): GroundResult & { expedition?: Expedition } {
  const { rover } = PLANET_RULES;
  const rec = g.record;
  if (!Number.isInteger(hex) || hex < 0 || hex >= rec.known.length) return { error: 'Pick a place to land.' };
  if (!knows(rec.known, hex, KNOW_ROUGH)) return { error: 'Scan the planet before landing.' };
  if (TERRAIN_BY_CHAR[g.surface.terrain[hex]].rough !== 'L') return { error: 'The lander needs flat, solid ground.' };
  const lost = g.profile.radiation * rover.powerPerRadiation + (g.profile.traits.includes('magnetic_storms') ? rover.stormPower : 0);
  const maxPower = rover.power - Math.round(lost * strain);
  const e: Expedition = {
    planetId: g.planet.id, landing: hex, hex, power: maxPower, maxPower, hull: rover.hull,
    haul: {}, site: null, vault: null, log: 'The rover rolls off the ramp.',
  };
  arrive(g, e);
  return { expedition: e, message: `Rover landed on ${g.planet.name}.`, severity: 'info' };
}

function arrive(g: Ground, e: Expedition): void {
  const { width, height } = g.surface;
  const high = TERRAIN_BY_CHAR[g.surface.terrain[e.hex]].rough === 'H';
  learn(g.record, hexesWithin(e.hex, high ? 2 : 1, width, height), KNOW_ROUGH | KNOW_TERRAIN | KNOW_DEPOSITS | KNOW_SITES | EXPLORED);
  if (Array.from(g.record.known).filter((c) => ((c.charCodeAt(0) - 48) & EXPLORED) !== 0).length >= PLANET_RULES.rules.traitsKnownAfterHexes) {
    g.record.traitsKnown = g.profile.traits.length;
  }
  const site = g.sites.get(e.hex);
  e.site = site && !g.record.used.includes(e.hex) ? site : null;
}

/** Out of power away from the lander, or wrecked. */
function checkRover(g: Ground, e: Expedition): GroundResult {
  if (e.hull <= 0) return { ended: 'lost', message: 'The rover is wrecked. A recovery drone brings back the shell, not the haul.', severity: 'danger' };
  if (e.hex === e.landing || e.site || e.vault) return {};
  const { width, height, terrain } = g.surface;
  const cheapest = Math.min(...hexNeighbors(e.hex, width, height).map((h) => TERRAIN_BY_CHAR[terrain[h]].cost));
  if (e.power >= cheapest) return {};
  return { ended: 'lost', message: 'The rover is out of power. A recovery drone lifts it out, but the haul stays behind.', severity: 'danger' };
}

export function moveRover(g: Ground, e: Expedition, hex: number): GroundResult {
  const { width, height, terrain } = g.surface;
  if (e.vault) return { error: 'The rover is inside a vault.' };
  if (!Number.isInteger(hex) || !hexNeighbors(e.hex, width, height).includes(hex)) return { error: 'The rover moves one hex at a time.' };
  const t = TERRAIN_BY_CHAR[terrain[hex]];
  if (e.power < t.cost) return { error: `Not enough power to cross ${t.name.toLowerCase()}.` };
  e.power -= t.cost;
  e.hex = hex;
  e.log = '';
  arrive(g, e);
  return checkRover(g, e);
}

/** Loads what fits and returns what that was, in words. */
function load(e: Expedition, loot: [ResourceId, number][]): string {
  const got: string[] = [];
  for (const [id, n] of loot) {
    const res = RESOURCES[id];
    const take = Math.min(n, Math.floor((PLANET_RULES.rover.capacity - haulVolume(e.haul) + 1e-9) / res.volumePerUnit));
    if (take <= 0) continue;
    e.haul[id] = (e.haul[id] ?? 0) + take;
    got.push(`${take} ${res.name}`);
  }
  return got.length ? ` Loaded ${got.join(', ')}.` : loot.length ? ' The rover is full.' : '';
}

export function resolveSite(g: Ground, e: Expedition, choice: number, vaultOpen: boolean): GroundResult {
  if (!e.site || e.vault) return { error: 'There is nothing to decide here.' };
  if (choice === -1) {
    e.site = null;
    e.log = 'You leave it alone.';
    return checkRover(g, e);
  }
  if (e.site === 'vault') {
    if (choice !== 0) return { error: 'Unknown choice.' };
    if (vaultOpen) return { error: 'This vault has already been emptied.' };
    if (e.power < PLANET_RULES.vault.entryPower) return { error: 'Not enough power to open the outer door.' };
    e.power -= PLANET_RULES.vault.entryPower;
    e.vault = createVault(g.luck('vault'));
    e.log = 'The outer door grinds shut behind the rover.';
    return {};
  }
  const option = SITES[e.site].choices[choice];
  if (!option) return { error: 'Unknown choice.' };
  if (e.power < option.power) return { error: `That takes ${option.power} power.` };
  const rng = new SeededRng(g.luck(`site:${g.record.epoch}:${e.hex}:${choice}`));
  const outcome = pickWeighted(rng, option.outcomes);
  e.power = Math.min(e.maxPower, e.power - option.power + (outcome.power ?? 0));
  e.hull -= outcome.damage ?? 0;
  e.log = outcome.text + load(e, rollLoot(rng, outcome.loot, g.planet));
  g.record.used.push(e.hex);
  e.site = null;
  return checkRover(g, e);
}

export function playVault(g: Ground, e: Expedition, action: VaultAction | 'leave', hex: number, vaultOpen: boolean, inCore: boolean): GroundResult {
  const v = e.vault;
  if (!v) return { error: 'The rover is not in a vault.' };
  if (action === 'leave') {
    e.vault = null;
    e.log = 'You back out. The vault resets itself.';
    return checkRover(g, e);
  }
  if (action !== 'move' && action !== 'power' && action !== 'wait') return { error: 'Unknown action.' };
  const r = stepVault(v, action, hex);
  if (r.error) return { error: r.error };
  if (r.won) {
    e.vault = null;
    e.site = null;
    if (vaultOpen) {
      e.log = 'Someone reached the core before you. It is empty.';
      return checkRover(g, e);
    }
    const { loot, coreLoot, outerLoot } = PLANET_RULES.vault;
    const rng = new SeededRng(g.luck('vault-loot'));
    e.log = 'The core opens.' + load(e, rollLoot(rng, [...(inCore ? coreLoot : outerLoot), ...loot], g.planet));
    return { ...checkRover(g, e), vaultOpened: true };
  }
  e.log = r.hits > 0 ? 'A guard strikes the rover.' : '';
  e.hull -= r.hits;
  if (e.hull > 0 && r.closed) {
    e.vault = null;
    e.site = null;
    e.log = 'Out of time. The vault pushes the rover out and locks itself.';
  }
  return checkRover(g, e);
}

// ---- What the player's screen is told. Hidden ground is left out, not just covered up.

export interface PlanetInfo {
  world: string;
  gravity: number;
  temperature: number;
  water: number;
  atmosphere: string;
  radiation: number;
  stability: number;
  habitability: number;
  traits: string[];
  hiddenTraits: number;
  surveyed: boolean;
}
export interface SurfaceSettlement {
  hex: number;
  owner: string;
  mine: boolean;
}
export interface SurfaceView {
  planetId: string;
  width: number;
  height: number;
  known: string;
  tiles: string; // '?' unknown, L/H/W from a rough scan, otherwise a terrain char
  features: Record<string, GroundFeatures & { site?: string; used?: boolean }>;
  passes: string[];
  epoch: number;
  settlements: SurfaceSettlement[];
}

export function planetInfo(p: PlanetProfile, rec: PlanetRecord | undefined): PlanetInfo {
  const known = Math.min(p.traits.length, rec?.traitsKnown ?? 1);
  return {
    world: p.world, gravity: p.gravity, temperature: p.temperature, water: p.water, atmosphere: p.atmosphere,
    radiation: p.radiation, stability: p.stability, habitability: p.habitability,
    traits: p.traits.slice(0, known), hiddenTraits: p.traits.length - known, surveyed: !!rec && knows(rec.known, 0, KNOW_ROUGH),
  };
}

export function surfaceView(g: Ground, vaultOpen: boolean, settlements: SurfaceSettlement[]): SurfaceView {
  const { surface: s, record: rec } = g;
  let tiles = '';
  const features: SurfaceView['features'] = {};
  for (let i = 0; i < rec.known.length; i++) {
    const b = bits(rec, i);
    tiles += b & KNOW_TERRAIN ? s.terrain[i] : b & KNOW_ROUGH ? TERRAIN_BY_CHAR[s.terrain[i]].rough : '?';
    const f: SurfaceView['features'][string] = {};
    const deposit: Deposit | undefined = s.deposits.get(i);
    if (b & KNOW_DEPOSITS && deposit) f.deposit = deposit;
    if (b & KNOW_TERRAIN && s.vents.has(i)) f.vent = true;
    if (b & KNOW_TERRAIN && s.fertile.has(i)) f.fertile = true;
    const site = g.sites.get(i);
    if (site && b & KNOW_SITES) {
      f.site = b & EXPLORED ? site : 'signal';
      if (rec.used.includes(i) || (site === 'vault' && vaultOpen)) f.used = true;
    }
    if (Object.keys(f).length) features[i] = f;
  }
  return {
    planetId: g.planet.id, width: s.width, height: s.height, known: rec.known, tiles, features,
    passes: rec.passes, epoch: rec.epoch, settlements,
  };
}

// ---- Colonies

export function checkSettlementHex(g: Ground, hex: number, others: readonly number[]): string | null {
  if (!Number.isInteger(hex) || hex < 0 || hex >= g.record.known.length || !knows(g.record.known, hex, EXPLORED)) {
    return 'Explore the ground with a rover before settling on it.';
  }
  const t = TERRAIN_BY_CHAR[g.surface.terrain[hex]];
  if (!t.buildable) return `You cannot build on ${t.name.toLowerCase()}.`;
  if (g.surface.vaultHex === hex) return 'A vault takes up that hex.';
  if (others.some((o) => hexDistance(o, hex, g.surface.width) < PLANET_RULES.settlement.minDistance)) {
    return `Settlements must be at least ${PLANET_RULES.settlement.minDistance} hexes apart.`;
  }
  return null;
}

/** The part of an outpost's state that depends on where it stands, before anyone has settled. */
export function newOutpostGround(p: PlanetProfile) {
  return {
    buildPercent: p.effects.build, siteOutput: 100, siteGrowth: 100, morale: PLANET_RULES.colony.startMorale,
    boostPercent: 0, boostSec: 0, eventCount: 0, nextEventSec: 0,
  };
}

/** What the land inside a settlement's borders is worth, including anything not found yet. */
export function groundBonus(surface: PlanetSurface, hex: number): { output: number; growth: number } {
  return settlementBonus(
    hexesWithin(hex, PLANET_RULES.settlement.borderRadius, surface.width, surface.height).map((h) => ({
      char: surface.terrain[h],
      features: { deposit: surface.deposits.get(h), vent: surface.vents.has(h), fertile: surface.fertile.has(h) },
    })),
  );
}

export const moraleMult = (op: OutpostState) =>
  op.tier === 'colony' ? PLANET_RULES.colony.outputAtZero + op.morale * PLANET_RULES.colony.outputPerMorale : 1;

/** Everything about the planet and its people that changes what a mine produces. */
export function groundOutput(op: OutpostState, p: PlanetProfile): number {
  const base = p.effects.output / 100;
  if (op.tier !== 'colony') return base * PLANET_RULES.colony.probeOutputShare;
  return ((base * op.siteOutput) / 100) * moraleMult(op) * (op.boostSec > 0 ? 1 + op.boostPercent / 100 : 1);
}

const eventSeed = (op: OutpostState, p: PlanetProfile, what: string) => hashString(`${p.seed}:${op.id}:${what}:${op.eventCount}`);

export function scheduleColonyEvent(op: OutpostState, p: PlanetProfile): void {
  const c = PLANET_RULES.colony;
  op.eventCount++;
  const minutes = new SeededRng(eventSeed(op, p, 'when')).int(c.eventMinMinutes, c.eventMaxMinutes);
  op.nextEventSec = Math.floor((minutes * 60 * (100 - p.risk)) / 100);
}

/** How much morale people lose each hour: less where life is comfortable. */
export function moraleLoss(p: Pick<PlanetProfile, 'habitability'>): number {
  const c = PLANET_RULES.colony;
  return c.moraleLossPerHour - p.habitability * c.moraleKeptPerComfort;
}

/** Runs a colony's clock. Returns a message when something needs the player or was decided without them. */
export function stepColony(op: OutpostState, p: PlanetProfile, planet: PlanetBody, dt: number): GroundResult {
  const c = PLANET_RULES.colony;
  if (op.morale > c.moraleFloor) op.morale = Math.max(c.moraleFloor, op.morale - (moraleLoss(p) * dt) / 3600);
  op.boostSec = Math.max(0, op.boostSec - dt);
  if (op.event) {
    op.event.secLeft -= dt;
    if (op.event.secLeft > 0) return {};
    const def = COLONY_EVENTS[op.event.id];
    const r = answerColonyEvent(op, p, planet, def.safe);
    op.morale = Math.max(0, op.morale + c.ignoredMorale);
    return { message: `${op.planetName}: nobody answered "${def.name}", and people noticed. ${r.message}`, severity: 'warn' };
  }
  op.nextEventSec -= dt;
  if (op.nextEventSec > 0) return {};
  const defs = Object.values(COLONY_EVENTS).filter((e) => !e.trait || p.traits.includes(e.trait));
  const def = pickWeighted(new SeededRng(eventSeed(op, p, 'what')), defs);
  op.event = { id: def.id, secLeft: c.eventAnswerHours * 3600 };
  return { message: `${op.planetName}: ${def.name}. The colony needs a decision.`, severity: 'warn' };
}

export function getEventChoice(op: OutpostState, choice: number): ColonyEventDef['choices'][number] | undefined {
  return op.event ? COLONY_EVENTS[op.event.id]?.choices[choice] : undefined;
}

/** The caller has checked the choice exists and taken its credits; ore comes out of the colony's own storage. */
export function answerColonyEvent(op: OutpostState, p: PlanetProfile, planet: PlanetBody, choice: number): GroundResult {
  const option = getEventChoice(op, choice);
  if (!option) return { error: 'There is nothing to decide.' };
  if ((op.storage[op.primaryResource] ?? 0) < (option.ore ?? 0)) {
    return { error: `The colony needs ${option.ore} ${RESOURCES[op.primaryResource].name} in storage for that.` };
  }
  if (option.ore) op.storage[op.primaryResource] = op.storage[op.primaryResource]! - option.ore;
  const rng = new SeededRng(eventSeed(op, p, `answer${choice}`));
  const out = pickWeighted(rng, option.outcomes);
  op.morale = Math.max(0, Math.min(100, op.morale + (out.morale ?? 0)));
  op.population = Math.max(1, (op.population * (100 + (out.population ?? 0))) / 100);
  if (out.storage) {
    for (const id of Object.keys(op.storage) as ResourceId[]) op.storage[id] = Math.floor((op.storage[id]! * (100 + out.storage)) / 100);
  }
  if (out.boostPercent) {
    op.boostPercent = out.boostPercent;
    op.boostSec = (out.boostHours ?? 0) * 3600;
  }
  const got: string[] = [];
  for (const [id, n] of rollLoot(rng, out.loot, planet)) {
    op.storage[id] = (op.storage[id] ?? 0) + n;
    got.push(`${n} ${RESOURCES[id].name}`);
  }
  op.event = undefined;
  scheduleColonyEvent(op, p);
  return { message: out.text + (got.length ? ` Stored ${got.join(', ')}.` : ''), severity: (out.morale ?? 0) < 0 ? 'warn' : 'success' };
}

export function describeTrait(id: string): string {
  return `${TRAITS[id].name}: ${TRAITS[id].text}`;
}
