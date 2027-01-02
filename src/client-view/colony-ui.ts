import { MODULES, RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import {
  CARE,
  careStage,
  collapses,
  collectable,
  condition,
  deliveryPlan,
  comfort,
  comforts,
  freightShare,
  getDeliveryCost,
  getStageCost,
  grows,
  holds,
  KEEPS,
  needs,
  needsHardening,
  PART,
  partsDays,
  partsPerDay,
  repairCost,
  shortText,
  staffed,
  TOWN,
} from '../sim-core/buildings';
import { getOutpostDefenseModifiers, getStorageUsed, hasSystemMarket, isSystemInRelayNetwork } from '../sim-core/empire';
import { moraleLoss, moraleMult, restingMorale } from '../sim-core/expedition';
import { ENCOUNTERS } from '../sim-core/encounters';
import { starById } from '../sim-core/galaxy';
import { COUNCILS, GOVERNORS, type GovernorDef } from '../sim-core/governors';
import { getOutpostDeployCost, getOutpostUpgradeCost, getOutpostUpgradeMaxLevel, getSettlementCost, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { COLONY_EVENTS, createProfile, planetSeed, type PlanetProfile } from '../sim-core/planets';
import { MONUMENTS_BY_ID } from '../sim-core/monuments';
import { PORT, PORTS, visitors, visitorWages } from '../sim-core/ports';
import { mayUse, sharedStations } from '../sim-core/queries';
import { PROJECT_RULES, PROJECTS_BY_ID, projectShare, projectWorks } from '../sim-core/projects';
import { researchEffect } from '../sim-core/research';
import { RULES } from '../sim-core/rules';
import type { LostColony, MultiplayerCommand, OutpostState, OutpostUpgradeTrack, ResearchId, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { hydrateStarSystem } from '../sim-core/universe';
import { governorDef, homeOf, regionOf, SPECIALITIES, specialityMult, teamOf } from '../sim-core/colonies';
import { councilFor, fundDays, othersHtml, planHtml, planRow, specialityHtml, specialityRow, teamHtml } from './colony-team-ui';
import { WORST_HAZARD } from '../sim-core/ships';
import { escapeHtml, formatHours, pooledCount } from './empire-ui';
import { amountChooserHtml, amountOpener, bindAmountEvents, holdFits, newAmountState, type AmountChoice, type AmountState } from './goods-move';
import { icon } from './icons';
import { raidSafe, raidStakes, renderDefenceHtml } from './raids-ui';
import { calloutHtml, lockedHtml, meterHtml, pageHeadHtml, rowHtml, type Tone } from './ui-kit';

/**
 * Colonies and outposts: the list of them, and a page for each. The Empire screen and the planet
 * screen show the same page, so that a colony looks the same wherever it is opened.
 */

export type ColonyPage = 'main' | 'governor' | 'hire' | 'council' | 'event' | 'supplies' | 'repairs' | 'buildings' | 'storage' | 'project' | 'port' | 'speciality' | 'plan' | 'details';

export interface ColonyUiState {
  /** The holding whose page is open, `deploy:` and a planet, `lost:` and a colony, or null for the list. */
  open: string | null;
  page: ColonyPage;
  /** The kind of governor, speciality or building plan that is picked, but not chosen yet. */
  kind: string | null;
  /** The budget that is picked for a building plan. */
  budget?: number;
  /** The choices made so far in each council, by colony, and the questions they belong to. */
  council: Record<string, { asked: string; choices: number[] }>;
  /** The colony whose owner has pressed Let go once. */
  confirmLetGo: string | null;
  amount: AmountState;
}

export const newColonyState = (): ColonyUiState => ({ open: null, page: 'main', kind: null, council: {}, confirmLetGo: null, amount: newAmountState() });

/** Back to the list, or to one holding. Answers given in a council stay. */
export function openHolding(st: ColonyUiState, id: string | null, page: ColonyPage = 'main'): void {
  Object.assign(st, { open: id, page, kind: null, budget: undefined, confirmLetGo: null });
  Object.assign(st.amount, newAmountState());
}

/** Where a page is shown. On the planet, its own map and building tools are beside it. */
export type Place = 'empire' | 'planet';

// ---- Words and numbers

const signed = (n: number, unit = '') => `${n > 0 ? '+' : n < 0 ? '−' : ''}${Math.abs(n)}${unit}`;
export const cr = (n: number) => `${Math.round(n).toLocaleString()} cr`;
export const daysText = (n: number) => `${Math.floor(n)} ${Math.floor(n) === 1 ? 'day' : 'days'}`;
export const hoursText = (h: number) => (h < 1 ? 'less than an hour' : h < 48 ? `${Math.floor(h)} ${Math.floor(h) === 1 ? 'hour' : 'hours'}` : daysText(h / 24));
const people = (op: OutpostState) => `${Math.floor(op.population).toLocaleString()} people`;
export const stageName = (op: OutpostState) => (op.works ? TOWN.stages[op.stage ?? 0].name : 'Colony');
export const aOr = (word: string) => `${/^[aeiou]/i.test(word) ? 'an' : 'a'} ${word}`;
export const note = (html: string, tone = '') => `<p class="co-note ${tone && `text-${tone}`}">${html}</p>`;
const isTown = (op: OutpostState) => op.tier === 'colony' && Boolean(op.works) && op.hex !== undefined;

/** A button. `kind` is primary for the one thing to do, or ghost. */
export const button = (label: string, attrs: string, kind = 'primary', disabled = false) =>
  `<button type="button" class="vw-btn vw-btn-${kind} vw-btn-big" ${attrs} ${disabled ? 'disabled' : ''}>${label}</button>`;
export const toPage = (page: ColonyPage) => `data-co-page="${page}"`;

const profiles = new Map<string, PlanetProfile | null>();
/** What a holding's planet is like, which never changes. */
function profileOf(snap: SimStateSnapshot, op: OutpostState): PlanetProfile | null {
  let p = profiles.get(op.planetId);
  if (p === undefined) {
    const star = starById(snap.knownStars, op.systemId);
    const planet = star && hydrateStarSystem(star).planets.find((x) => x.id === op.planetId);
    p = star && planet ? createProfile(planetSeed(star.seed, planet.id), planet, star.security) : null;
    if (star) profiles.set(op.planetId, p);
  }
  return p;
}

export const joinedToCradle = (snap: SimStateSnapshot, op: OutpostState) =>
  starById(snap.knownStars, op.systemId)?.security === 'CORE' || isSystemInRelayNetwork(op.systemId, snap.relayLinks);

const distanceOf = (snap: SimStateSnapshot, op: OutpostState) => starById(snap.knownStars, op.systemId)?.distanceLY ?? 0;

/** What lies at a colony and in the warehouse of its system, which its people also use. */
const storedAt = (snap: SimStateSnapshot, op: OutpostState, id: ResourceId) => (op.storage[id] ?? 0) + (snap.warehouses[op.systemId]?.[id] ?? 0);

/** The parts a colony could be repaired with now. */
export const partsAt = (snap: SimStateSnapshot, op: OutpostState) => storedAt(snap, op, PART) + (op.systemId === snap.currentSystemId ? (snap.player.cargo[PART] ?? 0) : 0);

/** How long a colony holds without its owner. */
export function holdsFor(snap: SimStateSnapshot, op: OutpostState) {
  const plan = deliveryPlan(op);
  // Buying goes on under a governor, as long as there are credits for a month of parts.
  const month = 30 * partsPerDay(op) * RESOURCES[PART].basePrice * (TOWN.delivery.buysAt + freightShare(distanceOf(snap, op)));
  const fund = op.governor && joinedToCradle(snap, op) ? fundDays(snap) : 0;
  return holds(op, fund + partsDays(op, snap.outposts, snap.warehouses[op.systemId]?.[PART] ?? 0), joinedToCradle(snap, op) && plan.buy && snap.player.credits - plan.keep >= month);
}

/** The ore a colony has most of, which pays for some choices. */
const mostOre = (op: OutpostState) => RESOURCE_LIST.filter((r) => r.group === 'ore').reduce((best, r) => ((op.storage[r.id] ?? 0) > (op.storage[best.id] ?? 0) ? r : best), RESOURCES[op.primaryResource]);

/** How the supplies stand: how long each lasts, and what its absence does. */
function suppliesOf(snap: SimStateSnapshot, op: OutpostState) {
  return needs(op).map((n) => {
    const stored = storedAt(snap, op, n.id);
    const use = n.perHour - (n.id === 'food' ? grows(op) : 0);
    const { without } = TOWN.needs.find((x) => x.id === n.id)!;
    return {
      ...n,
      name: RESOURCES[n.id].name,
      stored,
      /** Hours until it runs out. */
      left: !n.met ? 0 : use <= 0 ? Infinity : stored / use,
      /** People leave, or soon will, if it is gone. */
      costly: op.population > without + 0.5,
      without,
      leaveIn: Math.max(0, TOWN.shortHours - (op.short?.[n.id] ?? 0)),
    };
  });
}

// ---- What a colony needs

/** A button that puts something right. */
export interface Fix {
  label: string;
  /** The same in two or three words, for when something else is more urgent. */
  short: string;
  attrs: string;
  disabled?: boolean;
}

export interface Problem {
  /** The line of the colony's page that it belongs to. */
  about: 'people' | 'supplies' | 'repairs' | 'governor' | 'buildings' | 'storage' | 'raid' | 'event';
  /** What to call it in a list, such as "Food runs out in 9 hours". Escaped already, as all of these are. */
  title: string;
  text: string;
  /** The same as its governor or its people say it. What matters most is in `<b>`. */
  say: string;
  /** Bad costs something now or soon, warn can wait. Without a tone it is only a next step. */
  tone: Tone;
  /** The worst is highest. */
  rank: number;
  /** Nothing where the player has to fly first. */
  fix: Fix | null;
}

/** How a supply that is missing or nearly gone can be had, in one button. */
function supplyFix(snap: SimStateSnapshot, op: OutpostState, id: ResourceId): { text: string; fix: Fix } {
  const plan = deliveryPlan(op);
  const name = RESOURCES[id].name;
  const hold = snap.player.cargo[id] ?? 0;
  const see: Fix = { label: 'See supplies', short: 'See supplies', attrs: toPage('supplies') };
  if (op.systemId === snap.currentSystemId && hold > 0) return { text: '', fix: { label: `Unload ${hold.toLocaleString()} ${name}`, short: `Unload ${name}`, attrs: `data-co-unload="${id}"` } };
  if (!joinedToCradle(snap, op)) return { text: ' No relays join this system, so nothing can be sent. Bring some in your hold.', fix: see };
  if (!plan.buy) return { text: '', fix: { label: `Buy what is missing, up to ${cr(getDeliveryCost(op, distanceOf(snap, op)))} an hour`, short: 'Buy supplies', attrs: `data-emp-delivery="${escapeHtml(op.id)}" data-what="buy"` } };
  if (snap.player.credits <= plan.keep) return { text: ` Buying waits until you have more than ${cr(plan.keep)}.`, fix: { ...see, label: 'Change deliveries' } };
  return { text: ' Deliveries are on, and bring it as soon as they can.', fix: see };
}

const nothingYet = 'There is nothing to collect yet.';
/** Why Collect would do nothing in this system, or nothing. */
export function whyNotCollect(snap: SimStateSnapshot, op: OutpostState): string {
  const goods = goodsList(op).filter((r) => collectable(op, r.id) > 0);
  if (!goods.length) return nothingYet;
  return goods.some((r) => holdFits(snap, r.id) > 0) ? '' : 'Make room in your hold first.';
}

/** The button that empties a holding, for a problem that this solves. */
function collectFix(snap: SimStateSnapshot, op: OutpostState, label: string): Fix | null {
  const why = whyNotCollect(snap, op);
  return op.systemId !== snap.currentSystemId || why === nothingYet ? null : { label: why ? 'Your hold is full' : label, short: why ? 'Your hold is full' : 'Collect the ore', attrs: `data-emp-collect="${escapeHtml(op.id)}"`, disabled: Boolean(why) };
}

/** Everything a colony or outpost needs, the worst first. */
export function problemsOf(snap: SimStateSnapshot, op: OutpostState): Problem[] {
  const out: Problem[] = [];
  const add = (about: Problem['about'], rank: number, tone: Tone, title: string, text: string, say: string, fix: Fix | null = null) => out.push({ about, rank, tone, title, text, say, fix });
  const id = escapeHtml(op.id);
  const here = op.systemId === snap.currentSystemId;

  const raid = snap.raids?.raids.find((r) => r.mine && r.holdingId === op.id && !raidSafe(r) && !r.free);
  if (raid) {
    const text = escapeHtml(raidStakes(raid)) + (here ? '' : ' Fly there to fight them off.');
    const min = `${Math.max(1, Math.ceil(raid.secLeft / 60))} min`;
    const lose = raid.oreAtRisk ? ` We could lose ${raid.oreAtRisk.toLocaleString()} ore, and would work ${raid.slower}% slower.` : ` We would work ${raid.slower}% slower.`;
    add('raid', 90, 'bad', raid.arrived ? 'Drones are raiding it' : `Drones arrive in ${min}`, text, `<b>${raid.arrived ? 'Drones are raiding us!' : `Drones arrive in ${min}.`}</b>${lose} ${here ? 'Please fight them off.' : 'Please come and fight them off.'}`,
      raid.oreAtRisk ? collectFix(snap, op, 'Collect the ore first') : null);
  }
  const mend = snap.raids?.holdings[op.id];
  if (op.raided && mend) {
    const credits = mend.credits ?? 0;
    const parts = (mend.parts ?? 0) - (mend.boughtParts ?? 0);
    const poor = snap.player.credits < credits ? ` You need ${cr(credits)}.` : '';
    const time = hoursText(op.raided.repairSec / 3600);
    add('repairs', 55, 'warn', 'Damaged by a raid', `It works ${op.raided.slower}% slower. It repairs itself in ${time}, or you can pay.${poor}`, `<b>A raid damaged us</b>, and we work ${op.raided.slower}% slower. We can mend it in ${time}, or at once if you pay.${poor}`,
      mend.parts ? { label: `Repair now, ${cr(credits)}${parts ? ` and ${parts} of your parts` : ''}`, short: 'Repair damage', attrs: `data-emp-mend="${id}"`, disabled: snap.player.credits < credits } : null);
  }
  const used = getStorageUsed(op.storage);
  if (used >= op.storageCapacity * 0.98 && op.storageCapacity > 0) {
    const go = here ? '' : ` Fly to ${escapeHtml(op.systemName)} to collect it, or send a hauler.`;
    add('storage', 45, 'warn', 'Storage is full', `Digging stops for an ore that has no room.${go}`, `<b>Our storage is full</b>, and digging stops for ore that has no room.${go}`,
      collectFix(snap, op, 'Collect the ore'));
  }
  if (!isTown(op)) return out.sort((a, b) => b.rank - a.rank);

  const g = op.governor;
  const def = g && GOVERNORS.types.find((t) => t.id === g.type);
  const name = g ? escapeHtml(g.name) : '';
  const ruin = collapses(op, joinedToCradle(snap, op));
  const now = Math.floor(condition(op));
  const falls = `Condition is ${now} and falls each day. At 0 it will ${ruin ? 'fall into ruin' : 'declare itself independent'}.`;
  const weFall = `Our condition is ${now} of 100. At 0 we ${ruin ? 'fall into ruin' : 'declare ourselves independent'}.`;
  const partName = RESOURCES[PART].name;
  if (op.noParts) {
    const { text, fix } = supplyFix(snap, op, PART);
    add('repairs', 100, 'bad', `It is falling apart: no ${partName}`, falls + text, `<b>We have no ${partName}</b>, and everything is falling apart. ${weFall}${text}`, fix);
  } else {
    const days = partsDays(op, snap.outposts, snap.warehouses[op.systemId]?.[PART] ?? 0);
    if (days < CARE.warnDays) {
      const { text, fix } = supplyFix(snap, op, PART);
      const left = days < 1 ? 'less than a day' : daysText(days);
      add('repairs', 65, 'warn', `${partName} run out in ${left}`, `Without them the colony slowly falls apart.${text}`, `<b>Our ${partName} run out in ${left}.</b> Without them we slowly fall apart.${text}`, fix);
    }
  }
  // One who runs several colonies holds their council in one of them, and only that one asks for it.
  const asked = homeOf(snap, op).governor?.agenda?.length ?? 0;
  const ask: Fix = { label: `Answer ${asked} questions`, short: `Answer ${asked} questions`, attrs: toPage('council') };
  if (op.noLeader) {
    add('governor', 99, 'bad', g ? `It is falling apart: ${name} waits for you` : 'It is falling apart: nobody is in charge', falls,
      g ? `<b>I can't keep this up without you</b>, and the colony is falling apart. ${weFall}` : `<b>Nobody is in charge here</b>, and everything is falling apart. ${weFall}`,
      asked ? ask : { label: 'Choose a governor', short: 'Choose a governor', attrs: toPage('hire') });
  }
  if (def && g && asked && !g.home) {
    const costs = Boolean(def.lateStep || def.trustStep);
    if (def.unrestDays !== undefined && g.since > def.unrestDays) add('governor', 95, 'bad', 'Unrest: the mines have stopped', `They start again once you hold a council with ${name}.`, '<b>The mines have stopped.</b> People want to hear from you. Answer my questions, and they go back to work.', ask);
    else if (def.sleepDays !== undefined && g.since > def.sleepDays) add('governor', 62, 'warn', 'Nobody moves here any more', `People come again once you hold a council with ${name}.`, '<b>Nobody moves here any more.</b> People come again once you answer my questions.', ask);
    else if (g.since > def.everyDays) add('governor', 62, 'warn', `${name} has waited too long`, `The council is late${costs ? ', and the colony earns less for it' : ''}.`, `<b>My questions have waited too long</b>${costs ? ', and the colony earns less for it' : ''}.`, ask);
    else {
      const due = hoursText((def.everyDays - g.since) * 24);
      add('governor', 30, 'warn', `${name} has ${asked} questions`, `The council is due in ${due}.`, `<b>I have ${asked} questions for you.</b> There are ${due} left to answer them.`, ask);
    }
  }
  for (const s of suppliesOf(snap, op)) {
    const { text, fix } = supplyFix(snap, op, s.id);
    if (!s.met && s.costly) {
      const leaving = s.leaveIn <= 0;
      add('supplies', leaving ? 85 : 80, 'bad', leaving ? `People are leaving: no ${s.name}` : `There is no ${s.name}`,
        (leaving ? `They leave until ${s.without} are left.` : `People start to leave in ${hoursText(s.leaveIn)}.`) + text,
        (leaving ? `<b>We have no ${s.name}</b>, and people are leaving. In the end only ${s.without} will stay.` : `<b>We have no ${s.name}.</b> People start to leave in ${hoursText(s.leaveIn)}.`) + text, fix);
    } else if (!s.met) add('supplies', 25, 'warn', `It wants ${s.name}`, `It can't grow past ${s.without} people without it.${text}`, `<b>We would like ${s.name}.</b> Without it we can't grow past ${s.without} people.${text}`, fix);
    else if (s.left < TOWN.warnHours) {
      const without = s.costly ? 'Without it, people leave after half a day.' : 'Without it, the colony stops growing.';
      add('supplies', 70, s.costly ? 'bad' : 'warn', `${s.name} runs out in ${hoursText(s.left)}`, `${without}${text}`, `We have <b>${s.name} for ${s.left < 1 ? '' : 'only '}${hoursText(s.left)}</b>. ${without}${text}`, fix);
    }
  }
  if (op.event) {
    const e = COLONY_EVENTS[op.event.id];
    const left = hoursText(op.event.secLeft / 3600);
    const what = escapeHtml(e?.text ?? '');
    add('event', 60, 'warn', escapeHtml(e?.name ?? 'Your people ask something'), `${what} ${left} left to answer.`, `${what} <b>What shall we do?</b> You have ${left} to answer.`, { label: 'Choose what to do', short: 'Answer them', attrs: toPage('event') });
  }
  const cost = repairCost(op);
  if (condition(op) < CARE.stages[0].least && !op.noParts && !op.noLeader) {
    const have = partsAt(snap, op);
    const less = Math.round((1 - careStage(op).output) * 100);
    const rest = ` by ${CARE.risePerDay} a day.${have ? '' : ` Repairing it now takes ${cost} ${partName}.`}`;
    add('repairs', 50, 'warn', `It is run-down: condition ${now}`, `It makes ${less}% less. It gets better by itself,${rest}`, `<b>We are run-down</b>, at ${now} of 100, and make ${less}% less. It gets better,${rest}`,
      have ? { label: have >= cost ? `Repair it now, ${cost} parts` : `Repair part of it, ${have} of ${cost} parts`, short: 'Repair it', attrs: `data-emp-repair="${id}"` } : null);
  }
  if (op.morale < 45) {
    const at = Math.round(moraleMult(op) * 100);
    add('people', 40, 'warn', 'People are unhappy', `They work at ${at}%. Supplies, Parks and Clinics make them happier.`, `<b>People are unhappy</b>, and work at ${at}%. Supplies, Parks and Clinics would help.`, { label: 'See why', short: 'See why', attrs: toPage('details') });
  }

  const grow = growth(snap, op);
  const more = grow && `Room for ${grow.next.people.toLocaleString()} people, ${grow.next.places} buildings and ${grow.next.mines} mines.`;
  if (grow?.full && !grow.why) add('buildings', 15, '', `It can become ${aOr(grow.next.name)}`, more!, `<b>We can become ${aOr(grow.next.name)}!</b> ${more}`, { label: `Become ${aOr(grow.next.name)}, ${grow.price}`, short: `Become ${aOr(grow.next.name)}`, attrs: `data-co-grow="${id}"` });
  else if (grow?.full) add('buildings', 14, '', `It is ready to become ${aOr(grow.next.name)}`, grow.why, `<b>We are ready to become ${aOr(grow.next.name)}.</b> ${grow.why}`);
  else if (op.works && op.population >= op.works.homes - 0.5 && op.population < TOWN.stages[op.stage ?? 0].people) add('buildings', 12, '', 'Every home is taken', `Build ${aOr('Habitat')} so that more people can come.`, `<b>Every home is taken.</b> Build ${aOr('Habitat')} so that more people can come.`);
  return out.sort((a, b) => b.rank - a.rank);
}

/** What holdings need, the worst first, for a list or the start of the Empire screen. */
export function colonyProblems(snap: SimStateSnapshot): { op: OutpostState; problem: Problem }[] {
  return snap.outposts
    .flatMap((op) => problemsOf(snap, op).filter((p) => p.tone === 'bad' || p.tone === 'warn').map((problem) => ({ op, problem })))
    .sort((a, b) => b.problem.rank - a.problem.rank);
}

/** What the next stage of a colony takes. */
function growth(snap: SimStateSnapshot, op: OutpostState) {
  const next = TOWN.stages[(op.stage ?? 0) + 1];
  if (!next) return null;
  const at = TOWN.stages[op.stage ?? 0];
  const cost = getStageCost((op.stage ?? 0) + 1, op.buildPercent, researchEffect(snap.unlockedResearch, 'buildCost'));
  const goods = Object.entries(next.goods ?? {}) as [ResourceId, number][];
  const lacks = 'supplied' in next && next.supplied ? needs(op).filter((n) => !n.met).map((n) => RESOURCES[n.id].name) : [];
  const here = op.systemId === snap.currentSystemId;
  const short = goods.filter(([id, n]) => pooledCount(snap, id, true) < n).map(([id, n]) => `${n} ${RESOURCES[id].name}`);
  const hard = (op.stage ?? 0) >= 1 && !snap.unlockedResearch.includes('extreme_habitats') && needsHardening(snap.planetInfo?.[op.planetId]);
  const why = hard ? `On a world this harsh it needs ${RESEARCH_TREE.extreme_habitats.name} research.`
    : careStage(op) !== CARE.stages[0] && 'stuck' in careStage(op) ? 'Repair it first.'
    : lacks.length ? `It needs ${lacks.join(' and ')} first.`
    : !here ? `Fly to ${escapeHtml(op.systemName)} to do it.`
    : short.length ? `Bring ${short.join(' and ')}.`
    : snap.player.credits < cost ? `It costs ${cr(cost)}.` : '';
  return { next, at, full: op.population >= at.people - 0.5, why, price: [cr(cost), ...goods.map(([id, n]) => `${n} ${RESOURCES[id].name}`)].join(' and ') };
}

// ---- The colony's first page

export interface Sign {
  word: string;
  tone: Tone;
}

/** How a colony is doing, in three words: its people, supplies and repairs. */
export function signsOf(snap: SimStateSnapshot, op: OutpostState): Record<'people' | 'supplies' | 'repairs', Sign> {
  const supplies = suppliesOf(snap, op);
  const gone = supplies.filter((s) => !s.met);
  const stage = careStage(op);
  const parts = partsDays(op, snap.outposts, snap.warehouses[op.systemId]?.[PART] ?? 0);
  const leaving = gone.some((s) => s.costly && s.leaveIn <= 0);
  return {
    people: leaving ? { word: 'Leaving', tone: 'bad' } : op.morale >= 71 ? { word: 'Happy', tone: 'good' } : op.morale >= 55 ? { word: 'Content', tone: 'good' } : op.morale >= 45 ? { word: 'Restless', tone: 'warn' } : { word: 'Unhappy', tone: 'bad' },
    supplies: gone.length ? { word: 'Missing', tone: gone.some((s) => s.costly) ? 'bad' : 'warn' }
      : supplies.some((s) => s.left < TOWN.warnHours) ? { word: 'Running low', tone: supplies.some((s) => s.left < TOWN.warnHours && s.costly) ? 'bad' : 'warn' } : { word: 'Stocked', tone: 'good' },
    repairs: op.noParts ? { word: 'No parts', tone: 'bad' } : condition(op) < 50 ? { word: stage.name === 'Disarray' ? 'Falling apart' : stage.name, tone: 'bad' }
      : op.raided ? { word: 'Damaged', tone: 'warn' } : stage !== CARE.stages[0] ? { word: stage.name, tone: 'warn' } : parts < CARE.warnDays ? { word: 'Parts low', tone: 'warn' } : { word: 'In order', tone: 'good' },
  };
}

const fixButton = (f: Fix | null, kind = 'primary') => (f ? button(f.label, f.attrs, kind, f.disabled) : '');

/** Somebody who says something. `html` is escaped already. */
const saysHtml = (ico: string, who: string, html: string, tone: Tone = '') =>
  `<div class="co-says ${tone ? `is-${tone}` : ''}"><span class="co-face">${icon(ico, 'md')}</span><div><small>${who}</small><p>${html}</p></div></div>`;

/** Who speaks for a colony: its governor, or its people while the player runs it. */
function speaker(op: OutpostState): { ico: string; who: string } {
  const g = op.governor;
  const def = g && GOVERNORS.types.find((t) => t.id === g.type);
  return g && def ? { ico: 'ui_crew', who: `${escapeHtml(g.name)}, ${def.name}` } : { ico: 'ui_people', who: `The people of ${escapeHtml(op.planetName)}` };
}

/** What the governor or the people say matters most, the button for it, and up to two for what comes next. */
export function colonyTopHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const [worst, ...rest] = problemsOf(snap, op);
  const { ico, who } = speaker(op);
  const { days } = holdsFor(snap, op);
  const signs = signsOf(snap, op);
  const well = signs.people.word === 'Happy' && signs.repairs.tone === 'good' ? 'People are happy and the buildings are sound.' : '';
  const say = worst ? `${worst.tone && worst.rank <= 70 && well ? `${well} ` : ''}${worst.say}` : `${well || 'All is well here.'} We can run <b>${daysText(days)}</b> without you.`;
  const next: Fix[] = [];
  if (worst?.fix?.attrs.includes('data-what="buy"')) next.push({ label: '', short: "I'll bring it", attrs: toPage('supplies') });
  for (const { fix, tone } of rest) if (fix && tone && !fix.disabled && fix.attrs !== toPage('details') && ![worst.fix, ...next].some((f) => f?.attrs === fix.attrs)) next.push(fix);
  return `<div data-testid="colony-says">${saysHtml(ico, who, say, worst ? worst.tone : 'good')}</div>
    ${worst ? fixButton(worst.fix) : ''}${next.length ? `<div class="co-two">${next.slice(0, 2).map((f) => button(f.short, f.attrs, 'ghost')).join('')}</div>` : ''}`;
}

/** A line for each part of the colony. What is wrong with it stands in its line, so that nothing is lost when something else is worse. */
export function colonyRowsHtml(snap: SimStateSnapshot, op: OutpostState, place: Place): string {
  const g = op.governor;
  const def = g && GOVERNORS.types.find((t) => t.id === g.type);
  const stage = TOWN.stages[op.stage ?? 0];
  const built = op.buildings?.length ?? 0;
  const room = stage.places - built;
  const here = op.systemId === snap.currentSystemId;
  const plan = deliveryPlan(op);
  const used = getStorageUsed(op.storage);
  const signs = signsOf(snap, op);
  const all = problemsOf(snap, op);
  const line = (about: Problem['about'], ico: string, title: string, sub: string, attrs: string, tone: Tone = '') => {
    const [worst, ...rest] = all.filter((p) => p.about === about);
    return rowHtml({ icon: ico, title, sub: worst && worst.title !== title ? `${worst.title}${rest.length ? `, and ${rest.length} more` : ''}` : sub, tone: worst?.tone || tone, attrs });
  };
  const supplies = { Stocked: 'Supplies are in stock', 'Running low': 'Supplies are low', Missing: 'Supplies are missing' }[signs.supplies.word]!;
  const sent = !joinedToCradle(snap, op) ? 'You bring them yourself' : plan.buy ? 'What is missing is bought' : plan.own ? 'Sent from your other warehouses' : 'Deliveries are off';
  const rows = [
    all.some((p) => p.about === 'raid') ? line('raid', 'ui_shield', 'Drone raid', '', toPage('details')) : '',
    line('people', 'ui_people', `People are ${signs.people.word.toLowerCase()}`, `Morale ${Math.floor(op.morale)}, work at ${Math.round(moraleMult(op) * 100)}%`, toPage('details'), signs.people.tone),
    line('supplies', 'ui_supplies', supplies, sent, toPage('supplies'), signs.supplies.tone),
    signs.repairs.tone !== 'good' || all.some((p) => p.about === 'repairs') ? line('repairs', 'ui_repair', signs.repairs.tone === 'good' ? 'Repairs' : `Repairs: ${signs.repairs.word.toLowerCase()}`, `Condition ${Math.floor(condition(op))} of 100`, toPage('repairs'), signs.repairs.tone) : '',
    line('buildings', 'ui_station', 'Buildings', `${built} of ${stage.places}, ${room > 0 ? `room for ${room} more` : 'no room for more'}`, place === 'empire' && here ? `data-emp-planet="${escapeHtml(op.planetId)}"` : toPage('buildings')),
    line('storage', 'ui_hold', 'Storage', `${used.toLocaleString()} of ${op.storageCapacity.toLocaleString()} m³ full${here && !whyNotCollect(snap, op) ? ', ready to collect' : ''}`, toPage('storage')),
    g && def
      ? line('governor', 'ui_crew', `${def.name}: ${escapeHtml(g.name)}`, `${g.home && homeOf(snap, op).governor?.agenda?.length ? `${homeOf(snap, op).governor!.agenda!.length} questions for you` : def.everyDays >= g.since ? `Council due in ${hoursText((def.everyDays - g.since) * 24)}` : 'The council is late'}${teamOf(snap, op).length > 1 ? `, for ${teamOf(snap, op).length} colonies` : ''}`, toPage('governor'), def.everyDays < g.since ? 'warn' : '')
      : line('governor', 'ui_crew', 'Choose a governor', 'You run it yourself now', toPage('hire')),
    planRow(op),
    specialityRow(snap, op),
    op.event ? line('event', 'ui_flag', escapeHtml(COLONY_EVENTS[op.event.id]?.name ?? 'Your people ask something'), 'Choose what to do', toPage('event'), 'warn') : '',
    op.port || (op.stage ?? 0) >= PORTS.stage
      ? rowHtml({ icon: 'ui_ship', title: op.port ? `Spaceport, level ${op.port.level}` : 'Build a Spaceport', sub: op.port ? visitorsText(op) : 'Ships land in your city, and visitors come', tone: op.port && !visitors(op) ? 'warn' : '', attrs: toPage('port') })
      : lockedHtml('Spaceport', `once it is a ${TOWN.stages[PORTS.stage].name}`),
    (op.stage ?? 0) >= PROJECT_RULES.stage
      ? rowHtml({ icon: 'ui_monument', title: op.project ? escapeHtml(PROJECTS_BY_ID[op.project.kind]?.name ?? 'Grand project') : 'Build a grand project', sub: op.project ? (op.project.done ? 'Finished' : `${Math.floor(projectShare(op.project) * 100)}% paid for`) : 'One great work for your City', attrs: toPage('project') })
      : lockedHtml('Grand project', `once it is a ${TOWN.stages[PROJECT_RULES.stage].name}`),
    rowHtml({ icon: 'ui_list', title: 'All details', sub: 'Repairs, morale, wages, defence, letting it go', attrs: toPage('details') }),
  ];
  return `<h3 class="vw-sub-head">The colony</h3><div class="vw-rows" data-testid="colony-rows">${rows.join('')}</div>`;
}

// ---- Who runs it

/** Why this kind can't be appointed now, or ''. */
export function whyNoGovernor(snap: SimStateSnapshot, op: OutpostState, t: GovernorDef): string {
  const g = op.governor;
  const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
  const demanding = snap.outposts.filter((o) => o.governor && GOVERNORS.types.find((x) => x.id === o.governor!.type)?.trustStep).length;
  // One who runs other colonies too can make way for another of the same kind, in just this one.
  const shares = teamOf(snap, op).length > 1;
  if (g?.type === t.id && !shares) return `${g.name} is already your ${t.name}.`;
  if (g?.type === t.id && g.since > t.everyDays) return `${g.name} waits for a council first.`;
  if (t.research && !snap.unlockedResearch.includes(t.research as ResearchId)) return `Needs ${RESEARCH_TREE[t.research as ResearchId].name} research.`;
  if (colonies < (t.colonies ?? 0)) return `Opens with your third colony. You have ${colonies}.`;
  if (t.trustStep && demanding >= GOVERNORS.mostDemanding) return `You can have ${GOVERNORS.mostDemanding} at most.`;
  if (t.credits > 0 && g && g.served < GOVERNORS.serveDays) return `${g.name} stays for the first ${GOVERNORS.serveDays} days.`;
  return snap.player.credits < t.credits ? `You need ${cr(t.credits)}.` : '';
}

/** How often a kind of governor asks for its owner. */
const oftenText = (t: GovernorDef) => (t.everyDays === 7 ? 'Every week' : t.everyDays === 30 ? 'Once a month' : `Every ${t.everyDays} days`);
const outputText = (t: GovernorDef) => (t.trustMost ? `${signed(t.margin, '%')} to ${signed(t.margin + t.trustMost, '%')}` : t.margin ? signed(t.margin, '%') : 'As usual');

/** What a kind of governor means, from the rules. */
function governorFacts(t: GovernorDef): [string, string][] {
  const late = t.lateStep ? `−${t.lateStep}% a week, −${t.lateMost}% at most` : t.trustStep ? 'No extra output until the next council on time' : 'Nothing changes';
  return [
    ['Output and wages', outputText(t)],
    ['Colonies with one council', t.runs > 1 ? `Up to ${t.runs}` : 'Only one'],
    ['If you are late', late],
    ...(t.unrestDays ? [['Mines stop after', `${t.unrestDays} days without you`] as [string, string]] : []),
    ...(t.sleepDays ? [['Nobody moves in after', `${t.sleepDays} days without you`] as [string, string]] : []),
    ['Starts to decline after', `${t.leadDays} days without you`],
    ...(t.parts ? [[RESOURCES[PART].name, `${t.parts} times the usual`] as [string, string]] : []),
    ['Pay', `${GOVERNORS.payPerHour} cr an hour`],
  ];
}

function hireHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const g = op.governor;
  const id = escapeHtml(op.id);
  const types = [...GOVERNORS.types].sort((a, b) => a.everyDays - b.everyDays);
  const open = types.filter((t) => !whyNoGovernor(snap, op, t));
  const picked = types.find((t) => t.id === st.kind) ?? open.find((t) => t.id === 'steward') ?? open.find((t) => t.id === 'caretaker') ?? open[0] ?? types.find((t) => t.id === 'steward')!;
  const why = whyNoGovernor(snap, op, picked);
  const team = teamOf(snap, op);
  const shares = Boolean(g) && team.length > 1;
  const mine = g?.type === picked.id && !shares;
  // The whole team can change at once, if the new one can run as many.
  const allCost = picked.credits * team.length;
  const whyAll = team.length > picked.runs ? `A ${picked.name} can't run all ${team.length}.`
    : picked.credits > 0 && team.some((o) => (o.governor?.served ?? 0) < GOVERNORS.serveDays) ? `${g?.name} stays for the first ${GOVERNORS.serveDays} days.`
    : snap.player.credits < allCost ? `You need ${cr(allCost)} for all ${team.length}.` : '';
  const pick = (t: GovernorDef, css: string, html: string) => `<button type="button" class="${css} ${t === picked ? 'is-on' : ''}" data-co-kind="${t.id}" aria-pressed="${t === picked}">${html}</button>`;
  const locked = (t: GovernorDef) => { const no = whyNoGovernor(snap, op, t); return g?.type !== t.id && Boolean(no) && !no.startsWith('You need'); };
  const bound = g && g.served < GOVERNORS.serveDays ? `You can take over after ${g.name} has served ${GOVERNORS.serveDays} days.` : '';
  return `<h3 class="co-ask">How often do you want to be asked?</h3>
    <div class="co-often" role="group" aria-label="How often">${types.map((t) => pick(t, 'co-stop', `<i></i>${oftenText(t)}`)).join('')}</div>
    <div class="co-gov" data-testid="governors"><div class="co-person"><span class="co-face">${icon('ui_crew', 'md')}</span><div><strong>${picked.name}</strong><small>${escapeHtml(picked.text)}</small></div></div>
      ${governorFacts(picked).map(([name, value]) => `<div class="co-fact"><span>${name}</span><strong>${value}</strong></div>`).join('')}</div>
    <div class="co-kinds">${types.map((t) => pick(t, 'co-kind', `<strong>${t.name}</strong><small>${g?.type === t.id ? 'Yours now' : locked(t) ? `${icon('ui_lock')} Not yet` : outputText(t)}</small>`)).join('')}</div>
    ${note(`Output is ore, Food and research data. The pay comes out of the colony's wages.${picked.credits ? ` A ${picked.name} stays at least ${GOVERNORS.serveDays} days, unless a free one takes over.` : ''}`)}
    <div class="co-foot">${why && !mine ? note(escapeHtml(why), 'amber') : ''}
      ${button(mine ? `${escapeHtml(g!.name)} runs it now` : `Appoint a ${picked.name}${shares ? ' here' : ''}, ${picked.credits ? cr(picked.credits) : 'free'}`, `data-emp-appoint="${id}" data-kind="${picked.id}"`, 'primary', Boolean(why))}
      ${shares && g?.type !== picked.id && !why ? `${whyAll ? note(escapeHtml(whyAll)) : ''}${button(`In all ${team.length} colonies of ${escapeHtml(g!.name)}, ${allCost ? cr(allCost) : 'free'}`, `data-emp-appoint="${id}" data-kind="${picked.id}" data-all="1"`, 'accent', Boolean(whyAll))}` : ''}
      ${g ? `${bound ? note(escapeHtml(bound)) : ''}${button('Run it yourself', `data-emp-appoint="${id}" data-kind=""`, 'ghost', Boolean(bound))}` : ''}</div>${othersHtml(snap, op)}`;
}

function governorHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const g = op.governor;
  const def = g && GOVERNORS.types.find((t) => t.id === g.type);
  if (!g || !def) return hireHtml(snap, op, st);
  const left = def.everyDays - g.since;
  const margin = op.margin ?? 0;
  const asked = homeOf(snap, op).governor?.agenda?.length ?? 0;
  const ready = asked > 0;
  return `<div class="co-person"><span class="co-face">${icon('ui_crew', 'md')}</span><div><strong>${escapeHtml(g.name)}</strong><small>${def.name}${op.standIn ? ', while you are away' : ''}. ${escapeHtml(def.text)}</small></div></div>
    <div class="co-facts">
      <div><small>Ore, Food, data and wages</small><strong class="${margin < 0 ? 'text-amber' : 'text-success'}">${margin ? signed(margin, '%') : 'As usual'}</strong></div>
      <div><small>Council</small><strong class="${left < 0 ? 'text-amber' : ''}">${left < 0 ? 'Late' : `Due in ${hoursText(left * 24)}`}</strong></div>
      <div><small>Without you</small><strong>${daysText(holdsFor(snap, op).days)}</strong></div>
    </div>
    ${ready ? '' : note('You can hold the council from halfway to its day.')}
    ${left < 0 ? note('This council is late. Hold it now and the next one on time, and the usual output comes back.', 'amber') : g.missed ? note('A council was late. Hold this one on time and the usual output comes back.', 'amber') : ''}
    ${op.standIn ? note('Your own governor returns when you do.') : ''}
    <div class="co-foot">${ready ? button(`Answer ${asked} questions`, toPage('council')) : ''}${op.standIn ? button("I'm back", 'data-emp-away="COME_BACK"', ready ? 'ghost' : 'primary') : ''}${button('Change governor', toPage('hire'), 'ghost')}</div>${teamHtml(snap, op)}`;
}

// ---- The council

type Answer = { label: string; text: string; credits?: number; ore?: number; morale?: number; population?: number; boost?: number; data?: number };

/** The choices made so far, unless the governor asks something else by now. -1 is none. */
export function councilChoices(op: OutpostState, st: Pick<ColonyUiState, 'council'>): number[] {
  const agenda = op.governor?.agenda ?? [];
  const made = st.council[op.id];
  return agenda.map((_, i) => (made?.asked === String(agenda) ? (made.choices[i] ?? -1) : -1));
}

const chip = (text: string, good: boolean) => `<span class="co-chip ${good ? 'is-good' : 'is-bad'}">${text}</span>`;

/** What an answer costs and does, or all of them together. */
export function effectChips(answers: Answer[], ore: string): string {
  const sum = (key: 'credits' | 'ore' | 'morale' | 'population' | 'boost' | 'data') => answers.reduce((n, a) => n + (a[key] ?? 0), 0);
  const [credits, units, morale, more, boost, data] = [sum('credits'), sum('ore'), sum('morale'), sum('population'), sum('boost'), sum('data')];
  const chips = [
    credits && chip(`−${cr(credits)}`, false),
    units && chip(`−${units} ${escapeHtml(ore)}`, false),
    boost && chip(`${signed(boost, '%')} ore, ${GOVERNORS.boostDays} days`, boost > 0),
    morale && chip(`${signed(morale)} morale`, morale > 0),
    more && chip(`${signed(more, '%')} people`, more > 0),
    data && chip(`${signed(data)} Survey Data`, data > 0),
  ].filter(Boolean).join('');
  return `<span class="co-chips">${chips || '<span class="co-chip">Changes nothing</span>'}</span>`;
}

function councilHtml(snap: SimStateSnapshot, from: OutpostState, st: ColonyUiState): string {
  const op = homeOf(snap, from);
  const team = teamOf(snap, op);
  // What each colony pays, for all of them.
  const forAll = (c: Answer): Answer => ({ ...c, credits: (c.credits ?? 0) * team.length, ore: (c.ore ?? 0) * team.length });
  const g = op.governor;
  const def = g && GOVERNORS.types.find((t) => t.id === g.type);
  const agenda = (g?.agenda ?? []).map((q) => COUNCILS[q]);
  if (!g || !def || !agenda.length) return note('There is no council to hold now.');
  if (agenda.some((q) => !q)) return note('Update the game to hold this council.');
  const id = escapeHtml(op.id);
  const ore = mostOre(op);
  const oreName = team.length > 1 ? 'ore' : ore.name;
  const has = team.reduce((sum, o) => sum + Math.floor(o.storage[mostOre(o).id] ?? 0), 0);
  const morale = Math.floor(Math.min(...team.map((o) => o.morale)));
  const chosen = councilChoices(op, st);
  const { ico, who } = speaker(op);
  const picked = agenda.flatMap((q, i) => (q.choices[chosen[i]] ? [forAll(q.choices[chosen[i]])] : []));
  const open = agenda.length - picked.length;
  const credits = picked.reduce((sum, c) => sum + (c.credits ?? 0), 0);
  const units = picked.reduce((sum, c) => sum + (c.ore ?? 0), 0);
  const short = [
    snap.player.credits < credits && `You need ${cr(credits)}.`,
    has < units && `${team.length > 1 ? `The colonies need ${units} ore in storage and have ${has}` : `The colony needs ${units} ${escapeHtml(ore.name)} in its storage and has ${has}`}.`,
  ].filter(Boolean).join(' ');
  const quoted = (text: string) => escapeHtml(/^“/.test(text) ? text : `“${text}”`);
  return `<div class="co-council" data-testid="council">${councilFor(snap, op)}${agenda.map((q, i) => `${saysHtml(ico, who, quoted(q.text))}
      <div class="co-answers" role="group" aria-label="${escapeHtml(q.name)}">${q.choices.map((c, k) => `<button type="button" class="co-answer ${chosen[i] === k ? 'is-on' : ''}" aria-pressed="${chosen[i] === k}" data-emp-council="${id}" data-question="${i}" data-choice="${k}"><strong>${escapeHtml(c.label)}</strong>${effectChips([forAll(c)], oreName)}</button>`).join('')}</div>`).join('')}
      ${picked.length ? `<div class="co-total"><strong>Together</strong>${effectChips(picked, oreName)}</div>` : ''}
      ${op.boostSec > 0 && picked.some((c) => c.boost) ? note(`This replaces the ${signed(op.boostPercent, '%')} ore that is running.`) : ''}
      ${note(`${team.length > 1 ? 'The lowest morale is' : 'Morale is'} ${morale}. ${morale >= 71 ? 'Below 71, people work slower.' : 'Below 71, people work slower, as they do now.'}`)}</div>
    <div class="co-foot">${open ? note(open === agenda.length ? 'Tap one answer to each question.' : `${open} ${open === 1 ? 'question' : 'questions'} left to answer.`) : short ? note(short, 'amber') : ''}${button('Give these answers', `data-emp-hold="${id}"`, 'primary', open > 0 || Boolean(short))}</div>`;
}

/** Something that happened, when the owner runs the colony. */
function eventHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const e = op.event && COLONY_EVENTS[op.event.id];
  if (!op.event || !e) return note('Nothing is waiting for you now.');
  const ore = mostOre(op);
  return `<div data-testid="colony-event"><h3 class="co-ask">${escapeHtml(e.name)}</h3>${note(escapeHtml(e.text))}
    <div class="vw-rows">${e.choices.map((c, i) => {
      const short = [snap.player.credits < (c.credits ?? 0) && `You need ${cr(c.credits!)}.`, (op.storage[ore.id] ?? 0) < (c.ore ?? 0) && `The colony has only ${Math.floor(op.storage[ore.id] ?? 0)} ${escapeHtml(ore.name)}.`].filter(Boolean).join(' ');
      return `<button type="button" class="co-answer" data-emp-event="${escapeHtml(op.id)}" data-choice="${i}" ${short ? 'disabled' : ''}><strong>${escapeHtml(c.label)}${icon('ui_next')}</strong>${c.credits || c.ore ? effectChips([{ label: '', text: '', credits: c.credits, ore: c.ore }], ore.name) : ''}${short ? `<small class="text-amber">${short}</small>` : ''}</button>`;
    }).join('')}</div>${note(`${formatHours(op.event.secLeft)} left to answer.${op.governor ? '' : ` Your first ${RULES.colony.freeCount} colonies earn ${GOVERNORS.ownHand}% more after an answer, until the next time.`}`)}</div>`;
}

// ---- Supplies, repairs, buildings, storage

/** What can be unloaded from the hold into a colony. */
export function supplyChoice(snap: SimStateSnapshot, op: OutpostState, id: ResourceId): AmountChoice {
  const hold = snap.player.cargo[id] ?? 0;
  return { name: RESOURCES[id].name, actions: [{ id: 'supply', name: 'Unload', most: hold, start: hold, note: 'If not all of it fits, the rest stays in your hold.', commands: (units) => [{ type: 'SUPPLY_COLONY', outpostId: op.id, resourceId: id, units }] }] };
}

function unloadParts(snap: SimStateSnapshot, op: OutpostState, id: ResourceId, amount: AmountState) {
  if (op.systemId !== snap.currentSystemId || (snap.player.cargo[id] ?? 0) <= 0) return { button: '', chooser: '' };
  const key = `supply:${id}`;
  const open = amount.open === key;
  return {
    button: `<button type="button" class="vw-btn vw-btn-${open ? 'ghost' : 'accent'}" ${amountOpener(key, amount)}>${open ? 'Close' : 'Unload'}</button>`,
    chooser: amountChooserHtml(key, supplyChoice(snap, op, id), amount),
  };
}

function supplyLine(name: string, text: string, tone: Tone, parts: { button: string; chooser: string }): string {
  return `<div class="co-line ${tone ? `is-${tone}` : ''}"><div><strong>${name}</strong><small>${text}</small></div>${parts.button}</div>${parts.chooser}`;
}

function partsLine(snap: SimStateSnapshot, op: OutpostState, amount: AmountState): string {
  const days = partsDays(op, snap.outposts, snap.warehouses[op.systemId]?.[PART] ?? 0);
  const perDay = partsPerDay(op);
  const use = perDay > 0.65 ? `${Number(perDay.toFixed(1))} a day` : `one every ${Math.round(1 / perDay)} days`;
  return supplyLine(RESOURCES[PART].name, `${storedAt(snap, op, PART)} stored${op.noParts ? '' : `, for about ${daysText(days)}`}. It uses about ${use}.`, op.noParts ? 'bad' : days < CARE.warnDays ? 'warn' : 'good', unloadParts(snap, op, PART, amount));
}

/** Extras that are nice to have, from a Town up. */
function comfortsHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const all = comforts(op);
  if (!all.length) return '';
  const lines = all.map((c) => {
    const does = c.work ? `Mines and Labs make ${Math.round(c.work * 100)}% more` : `People earn you ${Math.round(c.wages * 100)}% more`;
    const stored = storedAt(snap, op, c.id);
    return supplyLine(RESOURCES[c.id].name, c.met ? `${does}. ${stored ? `${stored.toLocaleString()} stored, for ${hoursText(stored / c.perHour)}.` : 'The last of it is in use.'}` : `${does} while there is some. They would use about ${Number((c.perHour * 24).toFixed(1))} a day.`, c.met ? 'good' : '', unloadParts(snap, op, c.id, st.amount));
  }).join('');
  return `<h3 class="vw-sub-head">Extras</h3>${note('Nice to have. Nothing goes wrong without them.')}<div class="co-lines" data-testid="colony-extras">${lines}</div>`;
}

function suppliesHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const id = escapeHtml(op.id);
  const ly = distanceOf(snap, op);
  const plan = deliveryPlan(op);
  const lines = suppliesOf(snap, op).map((s) => supplyLine(escapeHtml(s.name),
    !s.met ? `None: ${shortText(op, s.id)}.` : s.left === Infinity ? `Your Farms grow enough${s.stored ? `, ${s.stored.toLocaleString()} stored` : ''}.` : s.stored ? `${s.stored.toLocaleString()} stored, for ${hoursText(s.left)}.` : 'The last of it is in use.',
    !s.met ? (s.costly ? 'bad' : 'warn') : s.left < TOWN.warnHours ? 'warn' : 'good', unloadParts(snap, op, s.id, st.amount))).join('');
  const toggle = (what: string, on: boolean, name: string, text: string) =>
    `<button type="button" class="co-toggle" role="switch" aria-checked="${on}" data-emp-delivery="${id}" data-what="${what}"><span><strong>${name}</strong><small>${text}</small></span><i></i></button>`;
  const deliveries = joinedToCradle(snap, op)
    ? `${toggle('own', plan.own, 'Send mine', `From your other warehouses. Freight is ${Math.round(freightShare(ly) * 100)}% of their value from Cradle Prime.`)}
      ${toggle('buy', plan.buy, 'Buy the rest', `What they lack, for up to ${cr(getDeliveryCost(op, ly))} an hour.`)}
      ${plan.buy ? `<button type="button" class="co-toggle" data-emp-delivery="${id}" data-what="keep"><span><strong>Keep at least ${cr(plan.keep)}</strong><small>Buying stops below this. Tap to change it.</small></span>${icon('ui_repair')}</button>` : ''}
      ${!plan.own && !plan.buy ? note('Nothing is sent. Bring supplies yourself.', 'amber') : ''}`
    : note('No relays join this colony to Cradle Prime, so nothing can be sent. Bring supplies in your hold.', 'amber');
  return `<div class="co-lines" data-testid="colony-supplies">${lines}${partsLine(snap, op, st.amount)}</div>${comfortsHtml(snap, op, st)}<h3 class="vw-sub-head">Deliveries</h3><div class="co-lines">${deliveries}</div>`;
}

function repairsHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const now = condition(op);
  const stage = careStage(op);
  const cost = repairCost(op);
  const have = partsAt(snap, op);
  const { days, first } = holdsFor(snap, op);
  const falls = op.noParts || op.noLeader;
  const does = [stage.output < 1 && `It makes ${Math.round((1 - stage.output) * 100)}% less.`, stage.wages === 0 && 'It pays no wages.', 'stuck' in stage && stage.stuck && 'Nobody moves in.'].filter(Boolean).join(' ');
  const why = [op.noParts && `it has no ${RESOURCES[PART].name}`, op.noLeader && (op.governor ? `${op.governor.name} waits for a council` : 'nobody is in charge')].filter(Boolean).join(' and ');
  const fate = collapses(op, joinedToCradle(snap, op)) ? 'fall into ruin' : 'declare itself independent';
  return `<div data-testid="colony-care"><div class="co-facts"><div><small>Condition</small><strong class="${now >= 75 ? 'text-success' : now >= 50 ? 'text-amber' : 'text-danger'}">${stage.name}, ${Math.floor(now)} of 100</strong></div></div>
    ${meterHtml(now, 100, now >= 75 ? 'good' : now >= 50 ? 'warn' : 'bad')}
    ${does ? note(does, 'amber') : ''}
    ${falls ? note(`It is falling apart, because ${escapeHtml(why)}. At 0 it will ${fate}.`, 'danger')
      : note(`${op.neglect ? 'It is getting better. ' : ''}It can run ${daysText(days)} without you${first === 'parts' ? ', then its parts run out' : op.governor ? `, then ${escapeHtml(op.governor.name)} needs a council` : ', then it needs someone in charge'}.`)}
    <div class="co-lines">${partsLine(snap, op, st.amount)}</div>${renderDefenceHtml(snap, op.id, 'colony', escapeHtml)}</div>
    ${cost ? `<div class="co-foot">${have ? '' : note(`You need ${cost} ${RESOURCES[PART].name} in the colony, or in your warehouse or hold there.`, 'amber')}${button(have >= cost || !have ? `Repair it now, ${cost} parts` : `Repair part of it, ${have} of ${cost} parts`, `data-emp-repair="${escapeHtml(op.id)}"`, 'primary', !have)}</div>` : ''}`;
}

function buildingsHtml(snap: SimStateSnapshot, op: OutpostState, place: Place): string {
  const w = op.works!;
  const stage = TOWN.stages[op.stage ?? 0];
  const most = stage.people + (projectWorks(op).people ?? 0);
  const at = Math.round(staffed(op) * 100);
  const digs = Object.entries(w.mines ?? {}).map(([id, n]) => `${n.toFixed(n < 10 ? 1 : 0)} ${RESOURCES[id as ResourceId].name}`);
  const here = op.systemId === snap.currentSystemId;
  const g = growth(snap, op);
  const fact = (name: string, value: string, tone = '') => `<div><small>${name}</small><strong class="${tone}">${value}</strong></div>`;
  return `<div data-testid="town-card"><div class="co-facts">
      ${fact('Buildings', `${op.buildings?.length ?? 0} of ${stage.places}`)}
      ${fact('People', `${Math.floor(op.population).toLocaleString()} of ${Math.min(most, w.homes).toLocaleString()}`)}
      ${fact('Power', `${w.powerUsed} of ${w.powerMade} used`)}
      ${fact('Jobs filled', w.jobs ? `${at}% of ${w.jobs}` : 'No jobs yet', w.jobs && at < 60 ? 'text-amber' : '')}
    </div>
    ${note(digs.length ? `Mines dig up to ${digs.join(', ')} an hour.` : 'Build a Mine on a deposit to dig ore.')}
    ${w.homes < most && op.population >= w.homes - 0.5 ? note(`Every home is taken. Build a Habitat for more people.`, 'amber') : ''}${w.jobs && at < 60 ? note('Too few people for all the work.', 'amber') : ''}
    ${note(!here ? `Fly to ${escapeHtml(op.systemName)} to build.` : place === 'planet' ? 'Tap free ground on the map to build. Tap a building to upgrade, move or remove it, or a road to remove it.' : '')}
    ${g ? `<h3 class="vw-sub-head">Next: ${aOr(g.next.name)}</h3>${note(`Once ${g.at.people.toLocaleString()} people live here. It has room for ${g.next.people.toLocaleString()} people, ${g.next.places} buildings and ${g.next.mines} mines${(op.stage ?? 0) + 1 === PROJECT_RULES.stage ? ', and can build a grand project' : ''}.`)}${meterHtml(op.population, g.at.people)}
      <div class="co-foot">${!g.full ? note(`${Math.ceil(g.at.people - op.population).toLocaleString()} more people to go.`) : g.why ? note(g.why, 'amber') : ''}${button(`Become ${aOr(g.next.name)}, ${g.price}`, `data-co-grow="${escapeHtml(op.id)}"`, 'primary', !g.full || Boolean(g.why))}</div>` : note('A City is the last stage.')}</div>`;
}

const goodsList = (op: OutpostState) => RESOURCE_LIST.filter((r) => (op.storage[r.id] ?? 0) >= 1);

function storageHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const used = getStorageUsed(op.storage);
  const here = op.systemId === snap.currentSystemId;
  const id = escapeHtml(op.id);
  const goods = goodsList(op);
  const why = whyNotCollect(snap, op);
  return `<div class="co-facts"><div><small>Storage</small><strong>${used.toLocaleString()} of ${op.storageCapacity.toLocaleString()} m³</strong></div>${op.fuelCapacity > 0 ? `<div><small>Fuel made here</small><strong>${Math.floor(op.fuelStock)} of ${op.fuelCapacity}</strong></div>` : ''}</div>
    ${meterHtml(used, op.storageCapacity, used >= op.storageCapacity * 0.98 ? 'warn' : '')}
    ${goods.length ? `<div class="co-goods">${goods.map((r) => `<span>${icon(r.id)}${Math.floor(op.storage[r.id]!).toLocaleString()} ${escapeHtml(r.name)}</span>`).join('')}</div>` : ''}
    ${isTown(op) ? note(`Collecting leaves supplies for about ${TOWN.supplyHours} hours and all ${RESOURCES[PART].name}.`) : ''}
    <div class="co-foot">${!here ? note(`Fly to ${escapeHtml(op.systemName)} to collect it, or send a hauler.`) : why ? note(why) : ''}
      ${button('Collect ore', `data-emp-collect="${id}"`, 'primary', !here || Boolean(why))}
      ${op.refineryLevel > 0 ? button('Refuel your ship', `data-emp-refuel="${id}"`, 'ghost', !here) : ''}</div>`;
}

function projectHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const p = op.project;
  const def = p && PROJECTS_BY_ID[p.kind];
  const here = op.systemId === snap.currentSystemId;
  return `${p && def ? `${note(escapeHtml(def.text))}${note(escapeHtml(def.effect), p.done ? 'success' : '')}${p.done ? '' : `${meterHtml(projectShare(p), 1)}${note(`${Math.floor(projectShare(p) * 100)}% paid for. Give as slowly as you like.`)}`}` : note(`Your City can have one. It costs ${cr(PROJECT_RULES.credits)} and goods, paid bit by bit. Beginning is free.`)}
    <div class="co-foot">${here ? '' : note(`Fly to ${escapeHtml(op.systemName)} first.`)}${button(p?.done ? 'See it on the planet' : p ? 'Give goods' : 'Choose one on the planet', `data-emp-planet="${escapeHtml(op.planetId)}"${p?.done ? '' : ' data-planet-page="project"'}`, 'primary', !here)}</div>`;
}

/** Whether ships of the game come to a colony's spaceport, and what keeps them away. */
export function visitorsText(op: OutpostState): string {
  if (visitors(op)) return 'Visitors come and go';
  return condition(op) < PORTS.leastCondition ? 'No visitors while it is run-down' : 'No visitors while supplies are missing';
}

/** What a level of a spaceport does for its colony. */
export const portDoes = (level: number): string =>
  `People earn ${Math.round(PORTS.wages[level - 1] * 100)}% more, and newcomers move in ${Math.round(PORTS.growth[level - 1] * 100)}% faster, while visitors come. It has ${PORT.jobs![level - 1]} jobs and uses ${-PORT.power[level - 1]} power.`;

/** What the Empire screen shows of it. Building it takes the map. */
function portAwayHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const here = op.systemId === snap.currentSystemId;
  return `${note(escapeHtml(PORT.text))}${op.port ? `${note(`${visitorsText(op)}.`, visitors(op) ? 'success' : 'amber')}${note(portDoes(op.port.level))}` : note('It takes seven hexes, and none of your building places.')}
    <div class="co-foot">${here ? '' : note(`Fly to ${escapeHtml(op.systemName)} first.`)}${button(op.port ? 'See it on the planet' : 'Choose a place on the planet', `data-emp-planet="${escapeHtml(op.planetId)}"${op.port ? '' : ' data-planet-page="port"'}`, 'primary', !here)}</div>`;
}

/** What a colony pays its owner in an hour, as the server reckons it. */
export function wagesOf(snap: SimStateSnapshot, op: OutpostState): number {
  const p = profileOf(snap, op);
  if (!p || !op.works) return 0;
  const costs = op.works.levels * TOWN.upkeepPerLevel + (op.governor ? GOVERNORS.payPerHour : 0);
  return Math.max(0, (op.population / 100) * TOWN.wagePer100 * specialityMult(op, 'wages') * (p.effects.wages / 100) * (comfort(op, 'wages') + visitorWages(op)) * moraleMult(op) * (1 + (op.margin ?? 0) / 100) * careStage(op).wages - costs);
}

function detailsHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const rest = restingMorale(op);
  const p = profileOf(snap, op);
  const drift = op.morale > rest + 0.5 ? `Falls${p ? ` by ${moraleLoss(p).toFixed(1)} an hour` : ''} towards ${rest}` : op.morale < rest - 0.5 ? `Rises towards ${rest}` : 'Steady';
  const missing = needs(op).filter((n) => !n.met).map((n) => RESOURCES[n.id].name);
  const line = (name: string, value: string, text = '') => `<div class="co-line"><div><strong>${name}</strong>${text ? `<small>${text}</small>` : ''}</div><span>${value}</span></div>`;
  const id = escapeHtml(op.id);
  const ruin = collapses(op, joinedToCradle(snap, op));
  const works = [op.project && (PROJECTS_BY_ID[op.project.kind]?.name ?? 'grand project'), op.monument && (MONUMENTS_BY_ID[op.monument.kind]?.name ?? 'monument')].filter(Boolean);
  const gone = works.length ? ` You get nothing for its ${works.join(' and ')}. Take ${works.length > 1 ? 'them' : 'it'} down first to get half back.` : '';
  const ward = op.ward ? ` You lose the ${escapeHtml(MODULES[op.ward].name)} in its Storm Shield. Take it out first to keep it.` : '';
  const open = sharedStations(snap).filter((x) => mayUse(snap, x));
  const where = hasSystemMarket(op.systemId, snap.knownStars, [...snap.structures, ...open]) ? ', in your warehouse there.'
    : op.systemId === snap.currentSystemId ? '. What does not fit in your hold waits until you arrive there again.' : '. There is no market there, so they come aboard the next time you arrive there, as far as they fit.';
  const letGo = st.confirmLetGo === op.id
    ? calloutHtml(`Let ${escapeHtml(op.planetName)} go?`, `${ruin ? 'Its people leave and it falls into ruin.' : 'It will run itself from now on.'} You get what it has stored and half the goods in its buildings${where}${gone}${ward} You can't undo this.`,
      `${button('Let it go', `data-emp-letgo="${id}"`, 'danger')}${button('Keep it', 'data-emp-letgo=""', 'ghost')}`, 'bad')
    : button('Let this colony go', `data-emp-letgo="${id}"`, 'ghost');
  const turrets = getOutpostDefenseModifiers(op, starById(snap.knownStars, op.systemId)).orbitalTurretDps;
  return `<div class="co-lines">
      ${line('Morale', `${Math.floor(op.morale)} of 100`, `${drift}.${op.variety ? ` ${op.variety} of it comes from the other colonies of ${escapeHtml(op.governor?.name ?? 'its governor')}.` : ''}${missing.length ? ` ${missing.join(' and ')} would make it rest higher.` : ''} Parks and Clinics raise it too.`)}
      ${line('Work', `${Math.round(moraleMult(op) * 100)}%`, 'Mines, Labs, Farms, growth and wages follow morale.')}
      ${op.boostSec > 0 ? line('Ore for now', signed(op.boostPercent, '%'), `For ${formatHours(op.boostSec)} more.`) : ''}
      ${op.margin && !op.governor ? line('Your own hand', signed(op.margin, '%'), 'Output and wages, because you answered the last event.') : ''}
      ${line('Newcomers', `${op.siteGrowth}%`, 'How fast people come on this ground.')}
      ${line('Wages', `${cr(wagesOf(snap, op))} an hour`, `They go to your wallet${op.governor ? `, after ${GOVERNORS.payPerHour} cr for the governor` : ''}.`)}
      ${line('Richness', `${Math.round(op.richness * 100)}%`, `${RESOURCES[op.primaryResource].name} and ${RESOURCES[op.secondaryResource].name}.`)}
      ${turrets > 0 ? line('Turrets in orbit', `${turrets} damage a second`) : ''}
      ${regionOf(op) ? line('Region', '', escapeHtml(regionOf(op)!.text)) : ''}
    </div>
    <div class="vw-rows">${rowHtml({ icon: 'ui_repair', title: 'Repairs', sub: `Condition ${Math.floor(condition(op))} of 100`, attrs: toPage('repairs') })}</div>${renderDefenceHtml(snap, op.id, 'colony', escapeHtml)}${wardHtml(snap, op)}
    <div class="co-foot">${letGo}</div>`;
}

/** The ship's ward in a colony's Storm Shield, and what can be done about it. Nothing until the shield can hold one. */
export function wardHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const shield = op.buildings?.find((b) => b.kind === 'storm_shield');
  if (!shield || (!op.ward && !snap.unlockedResearch.includes('voidglass_wards') && !Object.keys(ENCOUNTERS.raid.points.wards).some((id) => snap.player.parts[id]))) return '';
  const does = (id: string) => `+${ENCOUNTERS.raid.points.wards[id]} against raids, cancels ${Math.min(MODULES[id].hazardRating!, WORST_HAZARD - 3)} more hazard`;
  const here = op.systemId === snap.currentSystemId;
  const spare = Object.keys(ENCOUNTERS.raid.points.wards).filter((id) => id !== op.ward && (snap.player.parts[id] ?? 0) > 0);
  const put = (id: string, label: string, kind: string) => button(label, `data-co-ward="${escapeHtml(op.id)}" data-kind="${id}"`, kind, !here);
  const body = op.ward
    ? note(`${escapeHtml(MODULES[op.ward].name)}: ${does(op.ward)}. You lose it if you lose the colony or let it go.`)
    : shield.level < 3 ? note('At level 3, the Storm Shield can hold a ward made for a ship. It makes the colony safer.')
      : note(spare.length ? 'The Storm Shield can hold one of your spare wards. You can take it out again at any time.' : 'The Storm Shield can hold a ward made for a ship. You have no spare one.');
  const buttons = shield.level < 3 && !op.ward ? '' : spare.map((id) => `${op.ward ? '' : note(`${escapeHtml(MODULES[id].name)}: ${does(id)}.`)}${put(id, `${op.ward ? 'Change it for the' : 'Put in the'} ${escapeHtml(MODULES[id].name)}`, op.ward ? 'ghost' : 'primary')}`).join('') + (op.ward ? put('', 'Take it out', 'ghost') : '');
  return `<div data-testid="colony-ward"><h3 class="vw-sub-head">Ward</h3>${body}${buttons && !here ? note(`Fly to ${escapeHtml(op.systemName)} to change it.`) : ''}${buttons}</div>`;
}

const TITLES: Record<Exclude<ColonyPage, 'main'>, string> = {
  governor: 'Governor', hire: 'Choose a governor', council: 'Council', event: 'Your people ask', supplies: 'Supplies and deliveries', repairs: 'Repairs', buildings: 'Buildings', storage: 'Storage', project: 'Grand project', port: 'Spaceport', speciality: 'Speciality', plan: 'Building plan', details: 'All details',
};

/** One of a colony's pages other than its first. `project` and `port` are what the planet screen shows for its own. */
export function colonyPageHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState, place: Place, project = '', port = ''): string {
  const page = st.page as Exclude<ColonyPage, 'main'>;
  const body = { governor: governorHtml, hire: hireHtml, council: councilHtml, event: eventHtml, supplies: suppliesHtml, repairs: repairsHtml, details: detailsHtml, storage: storageHtml, speciality: specialityHtml, plan: planHtml, buildings: () => buildingsHtml(snap, op, place), project: () => project || projectHtml(snap, op), port: () => port || portAwayHtml(snap, op) }[page](snap, op, st);
  return `<div class="co-page" data-testid="colony-${page}">${pageHeadHtml(TITLES[page], escapeHtml(op.planetName), 'data-co-back')}${body}</div>`;
}

// ---- The list

/** A colony's first page in the Empire screen, or one of the others. */
export function renderColonyHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  if (!isTown(op)) {
    return `<div class="co-page">${pageHeadHtml(escapeHtml(op.planetName), escapeHtml(op.systemName), 'data-co-back')}${note('This colony has no place on the ground yet.')}
      <div class="co-foot">${op.systemId === snap.currentSystemId ? '' : note(`Fly to ${escapeHtml(op.systemName)} first.`)}${button('Choose a place', `data-emp-planet="${escapeHtml(op.planetId)}"`, 'primary', op.systemId !== snap.currentSystemId)}</div></div>`;
  }
  if (st.page !== 'main') return colonyPageHtml(snap, op, st, 'empire');
  return `<div class="co-page" data-testid="colony-page">${pageHeadHtml(escapeHtml(op.planetName), escapeHtml(op.systemName), 'data-co-back')}
    <div class="co-picture"><canvas data-town="${escapeHtml(op.id)}" aria-hidden="true"></canvas><span>${stageName(op)}, ${people(op)}</span></div>
    ${colonyTopHtml(snap, op)}${colonyRowsHtml(snap, op, 'empire')}</div>`;
}

const TRACKS: { id: OutpostUpgradeTrack; icon: string; name: string; does: () => string; level: (op: OutpostState) => number }[] = [
  { id: 'extractor', icon: 'ui_jobs', name: 'Extractor', does: () => `+${RULES.outpost.outputPerExtractorLevel * 100}% ore and more storage`, level: (op) => op.extractorLevel },
  { id: 'refinery', icon: 'ui_fuel', name: 'Refinery', does: () => `+${RULES.outpost.outputPerRefineryLevel * 100}% ore, and makes fuel for you`, level: (op) => op.refineryLevel },
  { id: 'defense', icon: 'ui_shield', name: 'Defence', does: () => 'Turrets, and less ore lost to danger', level: (op) => op.defenseLevel },
];

/** An outpost: what it digs, emptying it, its upgrades, and turning it into a colony. */
function outpostHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const star = starById(snap.knownStars, op.systemId);
  const here = op.systemId === snap.currentSystemId;
  const id = escapeHtml(op.id);
  const used = getStorageUsed(op.storage);
  const goods = goodsList(op);
  const why = whyNotCollect(snap, op);
  const buildCost = researchEffect(snap.unlockedResearch, 'buildCost');
  const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
  const [worst] = problemsOf(snap, op);
  const collecting = worst?.fix?.attrs.includes('data-emp-collect');
  const upgrades = TRACKS.map((t) => {
    const level = t.level(op);
    const max = getOutpostUpgradeMaxLevel(t.id);
    if (level >= max) return `<div class="co-line"><div><strong>${t.name}</strong><small>${t.does()}</small></div><span class="text-success">Level ${level}, the most</span></div>`;
    const cost = getOutpostUpgradeCost(t.id, level, op.buildPercent, buildCost);
    const poor = snap.player.credits < cost;
    return `<div class="co-line"><div><strong>${t.name}${level ? `, level ${level}` : ''}</strong><small>${t.does()}${poor ? `. <span class="text-amber">You need ${cr(cost)}</span>` : ''}</small></div><button type="button" class="vw-btn vw-btn-accent" data-emp-upg="${id}:${t.id}" ${poor ? 'disabled' : ''}>${level ? 'Upgrade' : 'Build'}, ${cr(cost)}</button></div>`;
  }).join('');
  const turrets = getOutpostDefenseModifiers(op, star).orbitalTurretDps;
  const found = cr(getSettlementCost(op.buildPercent, buildCost, colonies, star?.distanceLY ?? 0));
  const ruins = snap.holdings.lost?.some((l) => l.planetId === op.planetId && !l.name);
  const settle = !snap.unlockedResearch.includes('colony_habitats') ? lockedHtml('Found a colony here', `needs ${RESEARCH_TREE.colony_habitats.name} research`)
    : here ? rowHtml({ icon: 'ui_colony', title: 'Found a colony here', sub: ruins ? 'Half this price on the ruins of your old one' : 'A town you build yourself, which digs much more', end: found, attrs: `data-emp-planet="${escapeHtml(op.planetId)}"` })
    : lockedHtml('Found a colony here', `fly to ${escapeHtml(op.systemName)} first`);
  return `<div class="co-page" data-testid="outpost-page">${pageHeadHtml(escapeHtml(op.planetName), `Outpost in ${escapeHtml(op.systemName)}`, 'data-co-back')}
    ${worst ? calloutHtml(worst.title, worst.text, fixButton(worst.fix), worst.tone) : ''}
    <div class="co-facts"><div><small>Digs</small><strong>${RESOURCES[op.primaryResource].name}</strong><small>and some ${RESOURCES[op.secondaryResource].name}</small></div>
      <div><small>Storage</small><strong>${used.toLocaleString()} of ${op.storageCapacity.toLocaleString()} m³</strong><small>Richness ${Math.round(op.richness * 100)}%</small></div>
      ${op.fuelCapacity > 0 ? `<div><small>Fuel made here</small><strong>${Math.floor(op.fuelStock)} of ${op.fuelCapacity}</strong></div>` : ''}${turrets > 0 ? `<div><small>Turrets</small><strong>${turrets} damage a second</strong></div>` : ''}</div>
    ${meterHtml(used, op.storageCapacity)}
    ${goods.length ? `<div class="co-goods">${goods.map((r) => `<span>${icon(r.id)}${Math.floor(op.storage[r.id]!).toLocaleString()} ${escapeHtml(r.name)}</span>`).join('')}</div>` : ''}
    ${collecting ? '' : `<div class="co-foot">${!here ? note(`Fly to ${escapeHtml(op.systemName)} to collect it, or send a hauler.`) : why ? note(why) : ''}${button('Collect ore', `data-emp-collect="${id}"`, worst?.fix ? 'accent' : 'primary', !here || Boolean(why))}</div>`}
    ${op.refineryLevel > 0 ? button('Refuel your ship', `data-emp-refuel="${id}"`, 'ghost', !here) : ''}
    <h3 class="vw-sub-head">Upgrades</h3><div class="co-lines">${upgrades}</div>
    ${renderDefenceHtml(snap, op.id, 'outpost', escapeHtml)}
    <div class="vw-rows">${settle}</div></div>`;
}

/** Putting an outpost on a planet of this system. */
function deployHtml(snap: SimStateSnapshot, planetId: string): string {
  const pl = snap.activeSystem.planets.find((p) => p.id === planetId);
  if (!pl) return '';
  const { star } = snap.activeSystem;
  const cost = getOutpostDeployCost(star.security);
  const count = snap.outposts.filter((o) => o.tier !== 'colony').length;
  const fee = count >= RULES.outpost.freeCount;
  const poor = snap.player.credits < cost;
  return `<div class="co-page">${pageHeadHtml(escapeHtml(pl.name), `${escapeHtml(pl.classification)} in ${escapeHtml(star.name)}`, 'data-co-back')}
    ${note('An outpost digs a little ore by itself and needs no attention. You can turn it into a colony later.')}
    <div class="co-facts"><div><small>It would dig</small><strong>${RESOURCES[pl.primaryResource].name}</strong><small>and some ${RESOURCES[pl.secondaryResource].name}</small></div><div><small>Richness</small><strong>${Math.round(pl.richness * 100)}%</strong></div></div>
    ${note(fee ? `It costs ${RULES.outpost.upkeepPerHour} cr an hour to keep, as every one after your first ${RULES.outpost.freeCount} does.` : `Your first ${RULES.outpost.freeCount} cost nothing to keep.`)}
    <div class="co-foot">${poor ? note(`You have ${cr(Math.floor(snap.player.credits))}.`, 'amber') : ''}${button(`Deploy an outpost, ${cr(cost)}`, `data-emp-deploy="${escapeHtml(pl.id)}"`, 'primary', poor)}${button('Look at the planet', `data-emp-planet="${escapeHtml(pl.id)}"`, 'ghost')}</div></div>`;
}

/** The job a colony that left has for its former owner today. */
export const jobText = (l: LostColony) => (l.job!.resourceId ? `bring ${l.job!.need} ${RESOURCES[l.job!.resourceId].name}` : `destroy ${l.job!.need} drones, anywhere outside the Core`) + (l.job!.done ? ` (${l.job!.done} done)` : '');

/** A colony that neglect took, and what can be done about it. */
function lostHtml(snap: SimStateSnapshot, l: LostColony): string {
  const here = l.systemId === snap.currentSystemId;
  const job = l.blocked ? "It can't come back while you have another colony on that planet." : l.job && l.job.done < l.job.need ? `Today: ${jobText(l)}.` : `The next job comes in ${l.job?.hoursLeft ?? 0} hours.`;
  return `<div class="vw-card" data-testid="lost"><div class="vw-card-title text-danger">You lost ${escapeHtml(l.planetName)}</div>
    ${note(l.name ? `It runs itself now, and calls itself ${escapeHtml(l.name)}. Earn its trust to win it back: ${daysText(l.daysLeft)} left.` : `It lies in ruins. For ${daysText(l.daysLeft)} more, only you can settle on them, at ${CARE.claimShare * 100}% of the price.`)}
    ${l.name && l.job ? `${meterHtml(l.trust ?? 0, 100)}${note(`Trust ${l.trust ?? 0} of 100. ${escapeHtml(job)}`)}` : ''}
    ${here ? button('See the planet', `data-emp-planet="${escapeHtml(l.planetId)}"`) : note(`Fly to ${escapeHtml(l.systemName)} to do something about it.`)}</div>`;
}

/** Every colony and outpost in one line each, those with the worst problems first. */
function listHtml(snap: SimStateSnapshot): string {
  const { star } = snap.activeSystem;
  const rows = (list: OutpostState[]) => list
    .map((op) => ({ op, worst: problemsOf(snap, op)[0] }))
    .sort((a, b) => (b.worst?.rank ?? 0) - (a.worst?.rank ?? 0))
    .map(({ op, worst }) => rowHtml({
      icon: op.tier === 'colony' ? 'ui_colony' : 'ui_flag', title: escapeHtml(op.planetName), tone: worst?.tone || 'good',
      sub: worst ? worst.title : op.tier === 'colony' ? 'All is well' : `${getStorageUsed(op.storage).toLocaleString()} of ${op.storageCapacity.toLocaleString()} m³ full`,
      end: op.tier === 'colony' ? `${[SPECIALITIES.find((s) => s.id === op.speciality)?.name, stageName(op)].filter(Boolean).join(' ')}<br>${people(op)}` : escapeHtml(op.systemName), attrs: `data-co-open="${escapeHtml(op.id)}"`,
    })).join('');
  const colonies = snap.outposts.filter((o) => o.tier === 'colony');
  // Colonies with the same governor stand together, those with the worst problem first.
  const teams = colonies.filter((o) => !o.governor?.home && teamOf(snap, o).length > 1).map((o) => teamOf(snap, o));
  const alone = colonies.filter((o) => !teams.some((t) => t.includes(o)));
  const worstOf = (t: OutpostState[]) => Math.max(...t.map((o) => problemsOf(snap, o)[0]?.rank ?? 0));
  const grouped = teams.sort((a, b) => worstOf(b) - worstOf(a)).map((t) => `<h3>${escapeHtml(t[0].governor!.name)}, ${governorDef(t[0].governor)?.name ?? 'governor'}: ${t.length} colonies</h3>${rows(t)}`).join('');
  const outposts = snap.outposts.filter((o) => o.tier !== 'colony');
  const free = snap.activeSystem.planets.filter((pl) => !snap.outposts.some((o) => o.planetId === pl.id));
  const lost = (snap.holdings.lost ?? []).map((l) => rowHtml({ icon: 'ui_colony', title: escapeHtml(l.planetName), sub: l.name ? `You lost it. ${daysText(l.daysLeft)} left to win it back` : `In ruins. Yours to settle for ${daysText(l.daysLeft)}`, tone: 'bad', attrs: `data-co-open="lost:${escapeHtml(l.id)}"` })).join('');
  const { administration, outposts: fee, unpaid } = snap.holdings;
  const costs = [
    administration > 0 && `Running ${colonies.length} colonies costs ${cr(administration)} an hour.`,
    fee > 0 && `Outposts after your first ${RULES.outpost.freeCount} cost ${cr(fee)} an hour.`,
  ].filter(Boolean).join(' ');
  const section = (title: string, html: string) => (html ? `<h3>${title}</h3>${html}` : '');
  const here = !free.length ? ''
    : !snap.unlockedResearch.includes('outpost_automation') ? lockedHtml(`Outposts on ${free.length === 1 ? '1 planet' : `${free.length} planets`} here`, `need ${RESEARCH_TREE.outpost_automation.name} research`)
    : free.map((pl) => rowHtml({ icon: 'ui_planet', title: escapeHtml(pl.name), sub: `${RESOURCES[pl.primaryResource].name} and ${RESOURCES[pl.secondaryResource].name}`, end: cr(getOutpostDeployCost(star.security)), attrs: `data-co-open="deploy:${escapeHtml(pl.id)}"` })).join('');
  return `${unpaid ? calloutHtml('You can\'t pay for all your holdings', `Those after your first ${RULES.colony.freeCount} colonies and ${RULES.outpost.freeCount} outposts have stopped until you can.`, '', 'bad') : ''}
    <div class="vw-rows" data-testid="holdings">${grouped}${section(grouped ? 'Other colonies' : 'Colonies', lost + rows(alone))}${section('Outposts', rows(outposts))}${section(`Put an outpost in ${escapeHtml(star.name)}`, here)}</div>
    ${!snap.outposts.length ? note('An outpost digs ore by itself. Later it can become a colony, a town that you build.') : ''}${costs ? note(costs) : ''}`;
}

/** The Empire's list of colonies and outposts, or the page of the one that is open. */
export function renderHoldingsHtml(snap: SimStateSnapshot, st: ColonyUiState): string {
  const op = snap.outposts.find((o) => o.id === st.open || (st.open === `deploy:${o.planetId}`));
  if (op) return op.tier === 'colony' ? renderColonyHtml(snap, op, st) : outpostHtml(snap, op);
  const [kind, ...rest] = (st.open ?? '').split(':');
  const id = rest.join(':');
  if (kind === 'deploy' && snap.activeSystem.planets.some((p) => p.id === id)) return deployHtml(snap, id);
  const lost = kind === 'lost' && snap.holdings.lost?.find((l) => l.id === id);
  if (lost) return `<div class="co-page">${pageHeadHtml(escapeHtml(lost.planetName), escapeHtml(lost.systemName), 'data-co-back')}${lostHtml(snap, lost)}</div>`;
  return listHtml(snap);
}

/** What the pages show that the rest of the Empire screen doesn't, so that it knows when to draw them again. */
export const colonyKey = (snap: SimStateSnapshot, st: ColonyUiState): string =>
  JSON.stringify([
    st.open, st.page, st.kind, st.budget, st.council, st.confirmLetGo, st.amount.open, st.amount.action, st.amount.amount === null,
    snap.player.cargo, snap.player.parts, snap.warehouses, snap.relayLinks.length, snap.holdings, snap.raids?.raids.map((r) => [r.id, r.arrived, r.points, r.oreAtRisk, Math.ceil(r.secLeft / 60)]), snap.raids?.holdings,
    snap.outposts.map((o) => [o.raided?.slower, Math.floor((o.raided?.repairSec ?? 0) / 3600), Math.floor(o.fuelStock), o.boostPercent, Math.floor(o.boostSec / 60), o.ownHand, o.governor?.home, o.governor?.name, o.ward, o.speciality, o.nextSpeciality, Math.floor((o.specialitySec ?? 0) / 3600), o.plan, o.variety, o.region, o.systems]),
  ]);

/** Binds everything on these pages. `rerender` draws the screen again. */
export function bindColonyEvents(
  container: HTMLElement,
  snap: SimStateSnapshot,
  st: ColonyUiState,
  dispatch: (cmd: SimCommand) => void,
  rerender: () => void,
  openPlanet: (planetId: string, monument?: string, page?: ColonyPage) => void,
): void {
  const each = (selector: string, run: (b: HTMLButtonElement) => void, draw = true) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((b) => b.addEventListener('click', () => {
      run(b);
      if (draw) rerender();
    }));
  const top = () => {
    container.scrollTop = 0;
  };
  const opened = () => snap.outposts.find((o) => o.id === st.open || st.open === `deploy:${o.planetId}`);

  each('[data-co-open]', (b) => { openHolding(st, b.dataset.coOpen!); rerender(); top(); }, false);
  each('[data-co-page]', (b) => { openHolding(st, st.open, b.dataset.coPage as ColonyPage); rerender(); top(); }, false);
  each('[data-co-back]', () => {
    if (st.page === 'hire' && opened()?.governor) openHolding(st, st.open, 'governor');
    else openHolding(st, st.page === 'main' ? null : st.open);
    rerender();
    top();
  }, false);
  each('[data-co-kind]', (b) => { st.kind = b.dataset.coKind!; });
  each('[data-co-unload]', (b) => {
    const op = opened();
    const resourceId = b.dataset.coUnload as ResourceId;
    if (op) dispatch({ type: 'SUPPLY_COLONY', outpostId: op.id, resourceId, units: snap.player.cargo[resourceId] ?? 0 });
  });
  each('[data-co-grow]', (b) => dispatch({ type: 'ADVANCE_STAGE', outpostId: b.dataset.coGrow! }));

  each('[data-emp-deploy]', (b) => dispatch({ type: 'DEPLOY_OUTPOST', planetId: b.dataset.empDeploy! }));
  each('[data-emp-collect]', (b) => dispatch({ type: 'COLLECT_OUTPOST', outpostId: b.dataset.empCollect! }));
  each('[data-emp-refuel]', (b) => dispatch({ type: 'REFUEL_AT_OUTPOST', outpostId: b.dataset.empRefuel! }));
  each('[data-emp-upg]', (b) => {
    const [outpostId, upgrade] = b.dataset.empUpg!.split(':');
    dispatch({ type: 'UPGRADE_OUTPOST', outpostId, upgrade: upgrade as OutpostUpgradeTrack });
  });
  each('[data-emp-delivery]', (b) => {
    const op = snap.outposts.find((o) => o.id === b.dataset.empDelivery);
    if (!op) return;
    const plan = { ...deliveryPlan(op) };
    const { what } = b.dataset;
    if (what === 'keep') plan.keep = KEEPS[(KEEPS.indexOf(plan.keep) + 1) % KEEPS.length];
    dispatch({ type: 'SET_DELIVERY', outpostId: op.id, own: what === 'own' ? !plan.own : plan.own, buy: what === 'buy' ? !plan.buy : plan.buy, keep: plan.keep });
  });
  each('[data-emp-planet]', (b) => openPlanet(b.dataset.empPlanet!, undefined, b.dataset.planetPage as ColonyPage | undefined), false);
  each('[data-emp-event]', (b) => {
    openHolding(st, st.open);
    dispatch({ type: 'RESOLVE_COLONY_EVENT', outpostId: b.dataset.empEvent!, choice: Number(b.dataset.choice) });
  });
  each('[data-emp-repair]', (b) => {
    // The biggest first, in case the parts of a system don't reach for all.
    const worn = snap.outposts.filter((o) => (b.dataset.empRepair === 'all' ? o.tier === 'colony' && o.works && repairCost(o) > 0 && partsAt(snap, o) > 0 : o.id === b.dataset.empRepair));
    worn.sort((x, y) => y.population - x.population).forEach((o) => dispatch({ type: 'REPAIR_COLONY', outpostId: o.id }));
  });
  each('[data-emp-restore]', () => dispatch({ type: 'RESTORE_DEFENCES' }));
  each('[data-emp-mend]', (b) => dispatch({ type: 'REPAIR_HOLDING', holdingId: b.dataset.empMend! }));
  each('[data-emp-away]', (b) => dispatch({ type: b.dataset.empAway as 'GO_AWAY' | 'COME_BACK' }));
  each('[data-emp-letgo]', (b) => {
    const id = b.dataset.empLetgo!;
    const sure = Boolean(id) && st.confirmLetGo === id;
    if (sure) {
      openHolding(st, null);
      dispatch({ type: 'LET_GO', outpostId: id });
    } else st.confirmLetGo = id || null;
  });
  each('[data-emp-appoint]', (b) => {
    openHolding(st, st.open);
    dispatch({ type: 'APPOINT_GOVERNOR', outpostId: b.dataset.empAppoint!, governor: b.dataset.kind!, ...(b.dataset.all && { all: true }) });
  });
  each('[data-co-join]', (b) => {
    openHolding(st, st.open, 'governor');
    dispatch({ type: 'JOIN_GOVERNOR', outpostId: b.dataset.coJoin!, home: b.dataset.home! });
  });
  each('[data-co-speciality]', (b) => {
    openHolding(st, st.open);
    dispatch({ type: 'SET_SPECIALITY', outpostId: b.dataset.coSpeciality!, speciality: b.dataset.kind! });
  });
  each('[data-co-ward]', (b) => dispatch({ type: 'SET_COLONY_WARD', outpostId: b.dataset.coWard!, ward: b.dataset.kind! }));
  each('[data-co-budget]', (b) => { st.budget = Number(b.dataset.coBudget); });
  each('[data-co-plan]', (b) => {
    openHolding(st, st.open);
    dispatch({ type: 'SET_PLAN', outpostId: b.dataset.coPlan!, plan: b.dataset.kind!, budget: Number(b.dataset.budget) });
  });
  each('[data-emp-council]', (b) => {
    const op = snap.outposts.find((o) => o.id === b.dataset.empCouncil);
    if (!op) return;
    const choices = councilChoices(op, st);
    choices[Number(b.dataset.question)] = Number(b.dataset.choice);
    st.council[op.id] = { asked: String(op.governor?.agenda), choices };
  });
  each('[data-emp-hold]', (b) => {
    const op = snap.outposts.find((o) => o.id === b.dataset.empHold);
    if (!op) return;
    const choices = councilChoices(op, st);
    openHolding(st, st.open);
    dispatch({ type: 'HOLD_COUNCIL', outpostId: op.id, choices });
    delete st.council[op.id]; // the same questions may come back one day
  });
}

/** The choice of an amount on the supplies page. The planet screen binds its own, which has more kinds. */
export function bindColonyAmounts(container: HTMLElement, snap: SimStateSnapshot, st: ColonyUiState, dispatch: (cmd: SimCommand) => void, rerender: () => void): void {
  bindAmountEvents(container, st.amount, (key) => {
    const op = snap.outposts.find((o) => o.id === st.open);
    const [kind, id] = key.split(':');
    return op && kind === 'supply' ? supplyChoice(snap, op, id as ResourceId) : null;
  }, dispatch as (cmd: SimCommand | MultiplayerCommand) => void, rerender);
}

/** Something worth knowing that stays folded until it is tapped. `keep` names it, so that it stays open when the panel is drawn again. */
export const foldHtml = (ico: string, title: string, sub: string, keep: string, body: string): string =>
  `<details class="co-fold" data-keep="${escapeHtml(keep)}"><summary class="vw-row"><span class="vw-row-ico">${icon(ico)}</span><span class="vw-row-text"><strong>${title}</strong>${sub ? `<small>${sub}</small>` : ''}</span>${icon('ui_down')}</summary><div class="co-fold-body">${body}</div></details>`;
