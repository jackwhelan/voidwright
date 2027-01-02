import { sharedStations } from '../sim-core/queries';
import { NPC_TRADE } from '../sim-core/buildings';
import { RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { starById } from '../sim-core/galaxy';
import { payBetween } from '../sim-core/hauls';
import { PORTS } from '../sim-core/ports';
import { RULES } from '../sim-core/rules';
import type { ContractItem, HaulJob, HaulRecord, MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { isAboard } from './deck-ui';
import { escapeHtml } from './empire-ui';
import { newGuestHtml } from './forms';
import { amountChooserHtml, bindAmountEvents, holdFits, newAmountState, type AmountChoice, type AmountState } from './goods-move';
import { nameMenuActions, nameMenuButton } from './mp-ui';
import { foldHtml, openRowHtml } from './open-row';
import { orbitPlanet } from './renderer';

// Jobs to move goods: the pilot's own, those of NPC colonies, and those between players.

/** A job of either kind. */
export interface Haul {
  id: string;
  /** Passengers have none. */
  resourceId: ResourceId;
  /** Passengers: who they are, and the spaceport where they get off. */
  group?: string;
  stationId?: string;
  settle?: boolean;
  quantity: number;
  loaded: number;
  delivered: number;
  from: string;
  to: string;
  /** Who gets the goods. */
  target: string;
  pay: number;
  dueAtMs?: number;
  /** The colony or pilot who pays, for a line about them. */
  by: string;
  /** If that is a pilot. */
  issuerId?: string;
  /** A player's goods are in a warehouse, so the ship has to dock. */
  needsDock: boolean;
  leastDone?: number;
  leastKept?: number;
}

export interface HaulUiState {
  open: string | null;
  /** The form for a job of your own. */
  post: AmountState;
  /** "system|good" */
  goods: string;
  target: string;
  /** As typed. Empty for the suggested one. */
  reward: string;
  /** The record that haulers need. 0 for any. */
  leastDone: number;
  leastKept: number;
}

export const newHaulUiState = (): HaulUiState => ({ open: null, post: newAmountState(), goods: '', target: '', reward: '', leastDone: 0, leastKept: 0 });

const MOST_LISTED = 30;
const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;
const nameOf = (snap: SimStateSnapshot, id: string) => starById(snap.knownStars, id)?.name ?? id;
const recordText = (r: HaulRecord | undefined) => (r && r.done + r.missed > 0 ? `delivered ${r.done} of ${r.done + r.missed} jobs` : 'no jobs delivered yet');

function timeLeft(ms: number): string {
  const hours = Math.ceil((ms - Date.now()) / 3_600_000);
  return hours > 48 ? `${Math.floor(hours / 24)} days` : `${Math.max(1, hours)} h`;
}

const fromJob = (j: HaulJob): Haul => ({ ...j, resourceId: j.resourceId!, stationId: j.toStationId, from: j.fromSystemId, to: j.toSystemId, target: j.to, pay: j.rewardCredits, by: j.group ? j.from : `the colony ${j.to}`, needsDock: false });

const fromContract = (c: ContractItem): Haul => ({
  id: c.id, resourceId: c.resourceId!, quantity: c.quantity!, loaded: c.loaded ?? 0, delivered: c.delivered ?? 0, from: c.originSystemId, to: c.targetSystemId,
  target: c.issuerCallsign, pay: c.rewardCredits, dueAtMs: c.dueAtMs, by: c.issuerCallsign, issuerId: c.issuerId, needsDock: true, leastDone: c.leastDone, leastKept: c.leastKept,
});

const moves = (snap: SimStateSnapshot) => (snap.multiplayer?.contracts ?? []).filter((c) => c.kind === 'move' && (c.status === 'open' || c.status === 'accepted'));

/** The jobs this pilot has taken. */
export const ownHauls = (snap: SimStateSnapshot): Haul[] => [
  ...(snap.hauls?.taken ?? []).map(fromJob),
  ...moves(snap).filter((c) => c.status === 'accepted' && c.assigneeId === snap.multiplayer!.playerId).map(fromContract),
];

export type HaulStep = { what: 'load' | 'deliver'; units: number } | { what: 'finish' } | { what: 'land' } | { what: 'reach'; then: 'load' | 'deliver' } | { what: 'go'; to: string } | { what: 'stuck'; why: string };

/** What to do next for a job. */
export function nextStep(snap: SimStateSnapshot, h: Haul): HaulStep {
  const here = snap.currentSystemId;
  if (h.group) return here !== h.to ? { what: 'go', to: h.to } : h.stationId && sharedStations(snap).some((s) => s.id === h.stationId) ? { what: 'land' } : { what: 'stuck', why: 'The Spaceport they want to go to has closed. Giving up costs you nothing.' };
  const aboard = h.loaded - h.delivered;
  const inHold = Math.min(aboard, snap.player.cargo[h.resourceId] ?? 0);
  const left = h.quantity - h.loaded;
  // A colony wants the ship to land, or to be beside its planet if there is nowhere to.
  const there = h.needsDock || (snap.hauls?.stop?.ready ?? true);
  if (here === h.to && inHold > 0) return there ? { what: 'deliver', units: inHold } : { what: 'reach', then: 'deliver' };
  if (left > 0 && inHold === aboard) {
    const fits = Math.min(left, holdFits(snap, h.resourceId));
    if (here === h.from && fits > 0) return there ? { what: 'load', units: fits } : { what: 'reach', then: 'load' };
    if (inHold === 0) return here === h.from ? { what: 'stuck', why: 'Make room in your hold first.' } : { what: 'go', to: h.from };
  }
  if (inHold > 0) return { what: 'go', to: h.to };
  return { what: 'stuck', why: `${aboard} ${RESOURCES[h.resourceId].name} of this job are not in your hold. Get them back, or your record will show it.` };
}

/** The job for which a shuttle comes up to the ship, if any: at a colony without a Spaceport, beside its planet. */
export function shuttleJob(snap: SimStateSnapshot): { planetId: string; then: 'load' | 'deliver'; resourceId: ResourceId } | null {
  const stop = snap.hauls?.stop;
  if (!stop?.ready || !stop.planetId || stop.stationId || (snap.player.dockedStationId && !isAboard(snap.player))) return null;
  for (const h of (snap.hauls!.taken ?? []).map(fromJob)) {
    const { what } = nextStep(snap, h);
    if (what === 'load' || what === 'deliver') return { planetId: stop.planetId, then: what, resourceId: h.resourceId };
  }
  return null;
}

/** How the ship gets to where a colony loads and unloads. Without a way, the pilot picks a station themselves. */
function wayTo(snap: SimStateSnapshot): { label: string; cmd: SimCommand } | null {
  const stop = snap.hauls?.stop;
  if (stop?.stationId) return { label: 'Land there', cmd: { type: 'DOCK', targetId: stop.stationId } };
  return stop?.planetId ? { label: 'Fly to the planet', cmd: orbitPlanet(snap, stop.planetId) as SimCommand } : null;
}
const onTheWay = (snap: SimStateSnapshot, cmd: SimCommand) => snap.player.order.type === cmd.type && 'targetId' in snap.player.order && 'targetId' in cmd && snap.player.order.targetId === cmd.targetId;

const stepLabel = (snap: SimStateSnapshot, s: HaulStep) =>
  s.what === 'reach' ? (wayTo(snap)?.label ?? '') : s.what === 'land' ? 'Land there' : s.what === 'load' ? `Load ${s.units}` : s.what === 'deliver' ? `Deliver ${s.units}` : s.what === 'go' ? `Show ${nameOf(snap, s.to)} on the map` : '';

/** Names one leg of a job, so that hiding the way to the pick-up leaves the way to the target. */
export const hintId = (h: Haul, step: HaulStep): string => (step.what === 'go' ? `${h.id}>${step.to}` : h.id);

const openTo = (snap: SimStateSnapshot) => new Set(sharedStations(snap).filter((s) => s.accessMode === 'PUBLIC').map((s) => s.systemId));

/** A supply or escort contract that can be finished right here. Most systems have no station, and so no list of jobs to do it from. */
function contractBar(snap: SimStateSnapshot): { text: string; action: string; haul: Haul; step: HaulStep } | null {
  const mp = snap.multiplayer;
  const docked = snap.player.dockedStationId && !isAboard(snap.player);
  for (const c of mp?.contracts ?? []) {
    if (c.status !== 'accepted' || c.assigneeId !== mp!.playerId || c.targetSystemId !== snap.currentSystemId) continue;
    const done = { haul: fromContract(c), step: { what: 'finish' } as const };
    if (c.kind === 'escort' && mp!.peers.some((p) => p.playerId === c.issuerId)) return { text: `Escort: ${c.issuerCallsign} is here too.`, action: 'It is done', ...done };
    if (c.kind === 'haul' && c.resourceId && (snap.player.cargo[c.resourceId] ?? 0) >= c.quantity! && (docked || !hasOpenDock(snap))) {
      return { text: `Supply: ${RESOURCES[c.resourceId].name} for ${c.issuerCallsign}.`, action: `Deliver ${c.quantity}`, ...done };
    }
  }
  return null;
}

/** Whether the system has a station open to all. Without one, the server lets a ship load and unload in space. */
const hasOpenDock = (snap: SimStateSnapshot) => snap.activeSystem.star.hasCoreStation || openTo(snap).has(snap.currentSystemId);

/** A line for the bar at the top of the screen, or null if no job is worth one. */
export function haulBar(snap: SimStateSnapshot, hidden: ReadonlySet<string>): { text: string; action: string; haul: Haul; step: HaulStep } | null {
  const jobs = ownHauls(snap).map((haul) => ({ haul, step: nextStep(snap, haul) }));
  const here = jobs.find((j) => j.step.what === 'load' || j.step.what === 'deliver' || j.step.what === 'land' || j.step.what === 'reach');
  const contract = here ? null : contractBar(snap);
  if (contract) return contract;
  const next = here ?? jobs.find((j) => j.step.what === 'go' && !hidden.has(hintId(j.haul, j.step)));
  if (!next) return null;
  const { haul: h, step } = next;
  const what = h.group ? `${h.group} (${h.quantity})` : `${RESOURCES[h.resourceId].name} for ${h.target}`;
  if (step.what === 'go') {
    const target = starById(snap.knownStars, step.to);
    if (!target) return null;
    const { star } = snap.activeSystem;
    const ly = Math.hypot(target.x - star.x, target.y - star.y);
    if (h.group) return { text: `Passengers: ${what}, to ${target.name} · ${ly.toFixed(0)} LY`, action: 'Show on map', haul: h, step };
    return { text: `Haul: ${step.to === h.from ? 'load' : 'deliver'} ${what} in ${target.name} · ${ly.toFixed(0)} LY`, action: 'Show on map', haul: h, step };
  }
  if (step.what === 'land') return { text: `Passengers: ${what}, to ${h.target}`, action: snap.player.order.type === 'DOCK' && snap.player.order.targetId === h.stationId ? '' : stepLabel(snap, step), haul: h, step };
  if (step.what === 'reach') {
    const way = wayTo(snap);
    const how = !way ? 'Dock' : way.cmd.type === 'DOCK' ? 'Land' : 'Fly to the planet';
    return { text: `Haul: ${what}. ${how} to ${step.then} it.`, action: way && !onTheWay(snap, way.cmd) ? way.label : '', haul: h, step };
  }
  const mustDock = h.needsDock && !snap.player.dockedStationId && hasOpenDock(snap);
  return { text: `Haul: ${what}.${mustDock ? ` Dock to ${step.what} it.` : ''}`, action: mustDock ? '' : stepLabel(snap, step), haul: h, step };
}

/** What a job takes, for the pilot's present ship. */
function routeHtml(snap: SimStateSnapshot, h: Haul): string {
  const [a, b] = [starById(snap.knownStars, h.from), starById(snap.knownStars, h.to)];
  if (!a || !b) return '';
  const { star } = snap.activeSystem;
  const ly = (p: StarSystemDef, q: StarSystemDef) => Math.hypot(p.x - q.x, p.y - q.y).toFixed(0);
  const volume = h.quantity * (h.group ? PORTS.passengers.volume : RESOURCES[h.resourceId].volumePerUnit);
  const trips = Math.max(1, Math.ceil(volume / Math.max(1, snap.stats.cargoCapacity) - 1e-9));
  const hazard = Math.max(a.hazardLevel, b.hazardLevel);
  const fits = snap.stats.hazardRating >= hazard;
  return `<div class="vw-haul-route vw-mono-dim"><div>Pick up in ${escapeHtml(a.name)}, ${a.id === star.id ? 'here' : `${ly(star, a)} light years from here`}</div>
    <div>Bring to ${escapeHtml(b.name)}, ${ly(a, b)} light years further</div>
    <div>${h.group ? `They take ${Math.ceil(volume)} m³ of your hold.` : `${Math.ceil(volume)} m³, ${trips === 1 ? 'one trip' : `${trips} trips`} with this ship.`} Hazard ${hazard}${fits ? '' : ' <span class="text-danger">too much for this ship</span>'}</div></div>`;
}

/** A heading with what is under it. */
export const jobGroup = (title: string, end: string, rows: string, testid = ''): string =>
  `<div class="vw-group" ${testid && `data-testid="${testid}"`}><div class="vw-group-head"><h3>${title}</h3>${end ? `<small>${end}</small>` : ''}</div>${rows}</div>`;

/** A job in one line. */
export const jobRow = (key: string, open: string | null, icon: string, title: string, sub: string, end: string, details: () => string): string =>
  openRowHtml({ icon, title, sub, end, attrs: `data-haul-open="${escapeHtml(key)}"`, open: open === key }, details);

/** A picture for a job. */
const iconOf = (h: Haul) => (h.group ? 'ui_people' : h.resourceId);
const titleOf = (h: Haul, to: string) => h.group ? `${escapeHtml(h.group)} (${h.quantity})` : `${h.quantity.toLocaleString()} ${escapeHtml(RESOURCES[h.resourceId].name)} to ${escapeHtml(to)}`;

/** Where a job goes, seen from here. */
function awayText(snap: SimStateSnapshot, h: Haul): string {
  const to = starById(snap.knownStars, h.to);
  if (!to) return '';
  if (to.id === snap.currentSystemId) return `To ${escapeHtml(to.name)}, where you are`;
  const { star } = snap.activeSystem;
  return `To ${escapeHtml(to.name)}, ${Math.hypot(to.x - star.x, to.y - star.y).toFixed(0)} light years`;
}

function ownRow(snap: SimStateSnapshot, st: HaulUiState, h: Haul): string {
  const step = nextStep(snap, h);
  const sub = step.what === 'stuck' ? 'Needs your attention' : escapeHtml(step.what === 'go' ? `Next: fly to ${nameOf(snap, step.to)}` : h.group ? `Next: land at ${h.target}` : step.what === 'reach' ? `Next: ${(wayTo(snap)?.label ?? 'dock').toLowerCase()} to ${step.then}` : `Next: ${stepLabel(snap, step).toLowerCase()} here`);
  return jobRow(h.id, st.open, iconOf(h), titleOf(h, h.needsDock ? nameOf(snap, h.to) : h.target), sub, `<b>${cr(h.pay)}</b>${h.dueAtMs ? `<br>${timeLeft(h.dueAtMs)} left` : ''}`, () => `
      <div class="vw-mono-dim">${h.group ? `From ${escapeHtml(h.by)} to ${escapeHtml(h.target)}. They are aboard, and get off when you land there.` : `For ${escapeHtml(h.by)}. ${h.loaded} loaded, ${h.delivered} delivered.`}</div>
      ${routeHtml(snap, h)}
      ${step.what === 'stuck' ? `<div class="vw-mono-dim">${step.why}</div>` : step.what === 'reach' && !wayTo(snap) ? `<div class="vw-mono-dim">Dock at a station here to ${step.then} it.</div>` : `<button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-haul-step="${escapeHtml(h.id)}">${escapeHtml(stepLabel(snap, step))}</button>`}
      <button type="button" class="vw-btn vw-btn-ghost" data-haul-drop="${escapeHtml(h.id)}">Give up</button>
      <div class="vw-mono-dim">${
        h.group ? (step.what === 'stuck' ? '' : 'Giving up counts against your record, unless they can still get off where they came aboard.') : h.loaded === 0 ? 'Giving up now costs nothing.' : h.loaded > h.delivered ? 'Giving up counts against your record, unless you are at the pick-up and put everything back.' : 'If you give up now, you are paid for what you delivered.'
      }</div>`);
}

/** The jobs of a pilot, wherever they were taken. `more` holds rows of other kinds. */
function ownHtml(snap: SimStateSnapshot, st: HaulUiState, more: string): string {
  const jobs = ownHauls(snap);
  if (jobs.length === 0 && !more) return '<div data-testid="own-hauls"></div>';
  return jobGroup('Your jobs', `${jobs.length} of ${snap.hauls!.atOnce} hauls`, `<div class="vw-rows" data-testid="own-hauls">${jobs.map((h) => ownRow(snap, st, h)).join('')}</div>${more}`);
}

/** How hauling works for this pilot, and what others see of them. */
function recordHtml(snap: SimStateSnapshot): string {
  const view = snap.hauls!;
  return foldHtml(
    'how-hauls',
    'Your record as a hauler',
    `<ul><li>Your record: ${recordText(view.record)}.</li><li>You can have ${view.atOnce} jobs at once.</li><li>Pilots who post a job see your record, and some ask for a good one. Jobs from colonies count.</li><li>Each station has other jobs, and new ones every ${RULES.haul.colonies.everyHours} hours.</li></ul>`,
  );
}

/** What a pilot who posts a job can ask of haulers. */
const LEAST_DONE = [1, 5, 10, 25, 50];
const LEAST_KEPT = [80, 90, 95, 100];
const leastHtml = (id: string, label: string, choices: number[], chosen: number, text: (n: number) => string) =>
  `<label class="vw-mono-dim">${label}<select id="haul-least-${id}" class="vw-input">${[0, ...choices].map((n) => `<option value="${n}" ${n === chosen ? 'selected' : ''}>${n ? text(n) : 'Any'}</option>`).join('')}</select></label>`;

/** Whether a job wants a better record. asksMore in server/internal/sim/hauls.go does the same. */
const asksMore = (h: Haul, r: HaulRecord) => r.done < (h.leastDone ?? 0) || (!!h.leastKept && (r.done === 0 || r.done * 100 < h.leastKept * (r.done + r.missed)));
const asksText = (h: Haul) =>
  [h.leastDone ? `${h.leastDone} or more jobs delivered` : '', h.leastKept ? `${h.leastKept === 100 ? 'all' : `${h.leastKept}% or more`} of their jobs delivered` : ''].filter(Boolean).join(', and ');

/** When stations get new jobs from colonies. */
function nextJobsMs(): number {
  const every = RULES.haul.colonies.everyHours * 3_600_000;
  return (Math.floor(Date.now() / every) + 1) * every;
}

/** How much more colonies can pay this pilot today. */
const colonyBudget = (snap: SimStateSnapshot) => Math.max(0, Math.min(NPC_TRADE.creditsPerDay - snap.npcTradePaid, snap.exchangeAllowance));

function offersHtml(snap: SimStateSnapshot, st: HaulUiState): string {
  const view = snap.hauls!;
  const left = colonyBudget(snap);
  const full = ownHauls(snap).length >= view.atOnce;
  const room = Math.max(0, Math.floor(snap.stats.cargoCapacity - snap.cargoUsed));
  const barred = view.barredUntilMs ? `You did not finish a job, so colonies give you none for another ${timeLeft(view.barredUntilMs)}.` : '';
  const rows = view.offers.map(fromJob).map((h) =>
    jobRow(h.id, st.open, iconOf(h), titleOf(h, h.target), awayText(snap, h), `<b>${cr(h.pay)}</b>`, () => {
      const why = barred || (full ? 'Finish the job you have first.' : h.pay > left ? 'Colonies cannot pay you that much more today.' : h.group && room < h.quantity * PORTS.passengers.volume ? `They need ${h.quantity * PORTS.passengers.volume} m³ of your hold, and ${room} m³ is free.` : '');
      return `${h.group ? `<div class="vw-mono-dim">They want to go to ${escapeHtml(h.target)}. Land there and they get off.${h.settle ? ' If it is your own colony, they stay and live there.' : ''}</div>` : ''}${routeHtml(snap, h)}
        <button type="button" class="vw-btn vw-btn-primary vw-btn-big" ${why ? 'disabled' : `data-haul-take="${escapeHtml(h.id)}"`}>${h.group ? 'Take them along' : 'Take the job'} for ${cr(h.pay)}</button>
        ${why ? `<div class="vw-mono-dim">${why}</div>` : ''}`;
    }),
  );
  return jobGroup(
    'Jobs from here',
    rows.length > 0 && !barred ? `Colonies pay up to ${cr(left)} more today` : '',
    `<div class="vw-rows" data-testid="haul-offers">${rows.join('')}</div>${rows.length === 0 || barred ? `<p class="vw-muted-note">${barred || `None left here. New ones come in ${timeLeft(nextJobsMs())}. You can also look at another station, or chart more systems with colonies.`}</p>` : ''}`,
  );
}

/** The best that is on offer, in one line. */
export function haulStatus(snap: SimStateSnapshot): { text: string; count: number; own: boolean } | null {
  if (!snap.hauls) return null;
  const [own] = ownHauls(snap);
  if (own) {
    const step = nextStep(snap, own);
    return { text: step.what === 'stuck' ? 'One of your jobs needs attention' : escapeHtml(step.what === 'go' ? `Your job goes on in ${nameOf(snap, step.to)}` : own.group ? `Land at ${own.target}` : `${stepLabel(snap, step)} ${RESOURCES[own.resourceId].name} here`), count: 0, own: true };
  }
  const { offers } = snap.hauls;
  if (offers.length === 0) return null;
  const best = offers.reduce((a, b) => (b.rewardCredits > a.rewardCredits ? b : a));
  return { text: `Pays up to ${cr(best.rewardCredits)}`, count: offers.length, own: false };
}

/** Reporting the callsign of a pilot, or blocking them. */
const pilotMenu = (snap: SimStateSnapshot, id: string, name: string, openId: string | null) =>
  nameMenuButton(snap.multiplayer, 'pilot', id, id, openId) + nameMenuActions(snap.multiplayer, 'pilot', id, id, name, openId);

/** Jobs of other pilots, best paid for each load of this ship first. */
function pilotJobsHtml(snap: SimStateSnapshot, st: HaulUiState, nameMenuId: string | null): string {
  const me = snap.multiplayer!.playerId;
  const view = snap.hauls!;
  const trips = (h: Haul) => Math.ceil((h.quantity * RESOURCES[h.resourceId].volumePerUnit) / Math.max(1, snap.stats.cargoCapacity) - 1e-9);
  const open = moves(snap).filter((c) => c.status === 'open' && c.issuerId !== me).map(fromContract).sort((a, b) => b.pay / trips(b) - a.pay / trips(a));
  const full = ownHauls(snap).length >= view.atOnce;
  const rows = open.slice(0, MOST_LISTED).map((h) =>
    jobRow(h.id, st.open, h.resourceId, titleOf(h, nameOf(snap, h.to)), `From ${escapeHtml(h.by)}`, `<b>${cr(h.pay)}</b>`, () => {
      const why = asksMore(h, view.record) ? `Your record is not enough. It asks for ${asksText(h)}.` : full ? 'Finish the job you have first.' : '';
      return `<div class="vw-chat-line"><span class="vw-mono-dim">Posted by ${escapeHtml(h.by)}</span>${pilotMenu(snap, h.issuerId!, h.by, nameMenuId)}</div>${routeHtml(snap, h)}
        <button type="button" class="vw-btn vw-btn-primary vw-btn-big" ${why ? 'disabled' : `data-haul-accept="${escapeHtml(h.id)}"`}>Take the job for ${cr(h.pay)}</button>
        ${why ? `<div class="vw-mono-dim">${why}</div>` : ''}`;
    }),
  );
  const note = rows.length === 0 ? 'No pilot needs goods moved right now.' : open.length > rows.length ? `The best paid ${rows.length} of ${open.length}.` : '';
  return jobGroup('Goods to move for pilots', '', `<div class="vw-rows" data-testid="pilot-hauls">${rows.join('')}</div>${note && `<p class="vw-muted-note">${note}</p>`}`);
}

/** The systems between which a player's goods can move: those with a station open to all. */
function openStations(snap: SimStateSnapshot): StarSystemDef[] {
  const shared = openTo(snap);
  return snap.knownStars.filter((s) => s.hasCoreStation || (shared.has(s.id) && snap.chartedSystemIds.has(s.id))).sort((a, b) => a.distanceLY - b.distanceLY);
}

interface PostForm {
  goods: { key: string; from: string; resourceId: ResourceId; units: number }[];
  chosen: PostForm['goods'][number] | undefined;
  targets: StarSystemDef[];
  target: StarSystemDef | undefined;
}

function postForm(snap: SimStateSnapshot, st: HaulUiState): PostForm {
  const stations = openStations(snap);
  const goods = stations
    .flatMap((s) =>
      RESOURCE_LIST.filter((r) => r.id !== 'relic' && r.id !== 'hive_core' && (snap.warehouses[s.id]?.[r.id] ?? 0) > 0).map((r) => ({
        key: `${s.id}|${r.id}`, from: s.id, resourceId: r.id, units: snap.warehouses[s.id]![r.id]!,
      })),
    )
    .sort((a, b) => Number(b.from === snap.currentSystemId) - Number(a.from === snap.currentSystemId));
  const chosen = goods.find((g) => g.key === st.goods) ?? goods[0];
  const targets = stations.filter((s) => s.id !== chosen?.from);
  return { goods, chosen, targets, target: targets.find((s) => s.id === st.target) ?? targets[0] };
}

/** The pay as typed, the usual one if nothing is, or null for something that is no amount. */
function rewardOf(snap: SimStateSnapshot, st: HaulUiState, form: PostForm, n: number): number | null {
  const typed = st.reward.replace(/[\s,]/g, '');
  if (!typed) return payBetween(form.chosen!.resourceId, n, starById(snap.knownStars, form.chosen!.from)!, form.target!);
  return /^\d+$/.test(typed) && Number(typed) > 0 ? Number(typed) : null;
}

/** How many to move, for the slider and button that every list of goods has. */
export function postChoice(snap: SimStateSnapshot, st: HaulUiState): AmountChoice | null {
  const form = postForm(snap, st);
  const { chosen, target } = form;
  if (!chosen || !target) return null;
  return {
    name: RESOURCES[chosen.resourceId].name,
    actions: [{
      id: 'post',
      name: 'Post job:',
      most: chosen.units,
      start: chosen.units,
      worth: (n) => {
        const pay = rewardOf(snap, st, form, n);
        return pay === null ? '(type the pay as a number)' : `for ${cr(pay)}`;
      },
      note: `Posting costs ${RULES.market.listingFeeShare * 100}% of the pay. The goods and the pay are set aside until the job is done, for up to ${RULES.haul.openDays} days until someone takes it.`,
      commands: (n) => {
        const rewardCredits = rewardOf(snap, st, form, n);
        if (rewardCredits === null) return [];
        return [{
          type: 'CREATE_CONTRACT', kind: 'move', fromSystemId: chosen.from, targetSystemId: target.id, resourceId: chosen.resourceId, quantity: n,
          rewardCredits, leastDone: st.leastDone, leastKept: st.leastKept,
        }];
      },
    }],
  };
}

function postHtml(snap: SimStateSnapshot, st: HaulUiState): string {
  const form = () => {
    const wait = newGuestHtml(snap.multiplayer, 'post jobs');
    if (wait) return wait;
    const { goods, chosen, targets, target } = postForm(snap, st);
    if (!chosen) return '<p class="vw-muted-note">Store goods in a warehouse first. Then others can bring them somewhere else for you.</p>';
    if (!target) return '<p class="vw-muted-note">You know of no other station that is open to everyone, so there is nowhere to bring them.</p>';
    return `<div class="vw-form-grid">
        <label class="vw-mono-dim">What<select id="haul-goods" class="vw-input">${goods
          .map((g) => `<option value="${g.key}" ${g === chosen ? 'selected' : ''}>${g.units.toLocaleString()} ${escapeHtml(RESOURCES[g.resourceId].name)} in ${escapeHtml(nameOf(snap, g.from))}</option>`)
          .join('')}</select></label>
        <label class="vw-mono-dim">Where to<select id="haul-target" class="vw-input">${targets
          .map((s) => `<option value="${escapeHtml(s.id)}" ${s === target ? 'selected' : ''}>${escapeHtml(s.name)}</option>`)
          .join('')}</select></label>
        <label class="vw-mono-dim">Pay in credits<input id="haul-reward" class="vw-input" type="text" inputmode="numeric" maxlength="9" autocomplete="off" placeholder="Usual pay" value="${escapeHtml(st.reward)}" /></label>
        ${leastHtml('done', 'Jobs they must have delivered', LEAST_DONE, st.leastDone, (n) => `${n} or more`)}
        ${leastHtml('kept', 'Share they must have delivered', LEAST_KEPT, st.leastKept, (n) => (n === 100 ? 'All' : `${n}% or more`))}
      </div>
      ${amountChooserHtml('post', postChoice(snap, st)!, st.post)}
      <p class="vw-muted-note">Haulers leave no deposit. Someone who keeps your goods can take one hold full at most, and it stays on their record. You see the record of whoever takes the job, and can ask for a good one.</p>`;
  };
  const mine = moves(snap).filter((c) => c.issuerId === snap.multiplayer!.playerId).map((c) => {
    const h = fromContract(c);
    return jobRow(h.id, st.open, h.resourceId, titleOf(h, nameOf(snap, h.to)), c.status === 'open' ? 'Waiting for a pilot' : `${h.delivered} of ${h.quantity} delivered`, `<b>${cr(h.pay)}</b>`, () => `
      <div class="vw-mono-dim">From ${escapeHtml(nameOf(snap, h.from))}${h.leastDone || h.leastKept ? `, for haulers with ${asksText(h)}` : ''}.</div>
      <div class="vw-mono-dim">${
        c.status === 'open' ? 'Nobody has taken it yet.' : `Taken by ${escapeHtml(c.assigneeCallsign ?? '')}, who ${c.assigneeRecord && c.assigneeRecord.done + c.assigneeRecord.missed > 0 ? '' : 'has '}${recordText(c.assigneeRecord)}. ${h.loaded} loaded, ${h.delivered} delivered${h.dueAtMs ? `, ${timeLeft(h.dueAtMs)} left` : ''}.`
      }</div>
      ${h.loaded === 0 ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-haul-withdraw="${escapeHtml(h.id)}">Withdraw</button>` : ''}`);
  });
  return jobGroup(
    'Your goods to move',
    '',
    `<div class="vw-rows" data-testid="own-moves">${mine.join('')}${openRowHtml(
      { icon: 'ui_hold', title: 'Pay a pilot to move goods', sub: 'From one of your warehouses to another station', attrs: 'data-amount-open="post"', open: st.post.open === 'post' },
      form,
    )}</div>`,
  );
}

/** What else belongs on the page, from the game's own board and other pilots. */
export interface OtherJobs {
  /** Rows among the pilot's own jobs. */
  own: string;
  /** Between the jobs from here and those of pilots. */
  middle: string;
}

export function renderHaulsHtml(snap: SimStateSnapshot, st: HaulUiState, nameMenuId: string | null = null, other: OtherJobs = { own: '', middle: '' }): string {
  if (!snap.hauls) return other.own + other.middle; // from a server older than haul jobs
  return `<div data-testid="hauls" class="vw-rows">${ownHtml(snap, st, other.own)}${offersHtml(snap, st)}${recordHtml(snap)}${other.middle}${snap.multiplayer ? pilotJobsHtml(snap, st, nameMenuId) + postHtml(snap, st) : ''}</div>`;
}

/** What makes the panel need drawing anew. */
export const haulKey = (snap: SimStateSnapshot, st: HaulUiState): unknown => [
  snap.hauls, snap.multiplayer?.giftsFromMs, st.open, st.post.open, st.goods, st.target, snap.npcTradePaid,
  moves(snap).map((c) => [c.id, c.status, c.loaded, c.delivered, c.assigneeRecord]),
];

/** Does the next step of a job. */
export function doStep(h: Haul, step: HaulStep, dispatch: (cmd: SimCommand | MultiplayerCommand) => void, showOnMap: (systemId: string) => void, snap: SimStateSnapshot): void {
  const way = step.what === 'reach' ? wayTo(snap) : null;
  if (way) dispatch(way.cmd);
  else if (step.what === 'go') showOnMap(step.to);
  else if (step.what === 'land') dispatch({ type: 'DOCK', targetId: h.stationId! });
  else if (step.what === 'finish') dispatch({ type: 'COMPLETE_CONTRACT', contractId: h.id });
  else if (step.what === 'load') dispatch({ type: 'LOAD_HAUL', jobId: h.id });
  else if (step.what === 'deliver') dispatch({ type: 'DELIVER_HAUL', jobId: h.id });
}

export function bindHaulEvents(
  el: HTMLElement,
  st: HaulUiState,
  getSnap: () => SimStateSnapshot,
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
  redraw: () => void,
  showOnMap: (systemId: string) => void,
): void {
  const each = (name: string, run: (id: string) => void) =>
    el.querySelectorAll<HTMLButtonElement>(`[data-haul-${name}]`).forEach((b) =>
      b.addEventListener('click', () => {
        run(b.getAttribute(`data-haul-${name}`)!);
        redraw();
      }),
    );
  each('open', (id) => (st.open = st.open === id ? null : id));
  each('take', (jobId) => {
    dispatch({ type: 'TAKE_HAUL', jobId });
    st.open = jobId; // it moves up to the pilot's own
  });
  each('accept', (contractId) => {
    dispatch({ type: 'ACCEPT_CONTRACT', contractId });
    st.open = contractId;
  });
  each('withdraw', (contractId) => dispatch({ type: 'CANCEL_CONTRACT', contractId }));
  each('drop', (jobId) => dispatch({ type: 'DROP_HAUL', jobId }));
  each('step', (id) => {
    const h = ownHauls(getSnap()).find((x) => x.id === id);
    if (h) doStep(h, nextStep(getSnap(), h), dispatch, showOnMap, getSnap());
  });
  const post = (cmd: SimCommand | MultiplayerCommand) => {
    dispatch(cmd);
    Object.assign(st.post, newAmountState());
    st.reward = ''; // the next job may be a very different one
  };
  bindAmountEvents(el, st.post, () => postChoice(getSnap(), st), post, redraw);
  const choose = (id: string, set: (value: string) => void) =>
    el.querySelector<HTMLSelectElement>(id)?.addEventListener('change', (e) => {
      const { value } = e.currentTarget as HTMLSelectElement;
      set(value);
      st.post.amount = null;
      redraw();
    });
  choose('#haul-goods', (v) => (st.goods = v));
  choose('#haul-target', (v) => (st.target = v));
  el.querySelector<HTMLInputElement>('#haul-reward')?.addEventListener('input', (e) => {
    st.reward = (e.currentTarget as HTMLInputElement).value;
    el.querySelector('#amount-field')?.dispatchEvent(new Event('input')); // the button names the pay
  });
  choose('#haul-least-done', (v) => (st.leastDone = Number(v)));
  choose('#haul-least-kept', (v) => (st.leastKept = Number(v)));
}
