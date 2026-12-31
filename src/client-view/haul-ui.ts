import { NPC_TRADE } from '../sim-core/buildings';
import { RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { starById } from '../sim-core/galaxy';
import { payBetween } from '../sim-core/hauls';
import { RULES } from '../sim-core/rules';
import type { ContractItem, HaulJob, HaulRecord, MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { amountChooserHtml, amountOpener, bindAmountEvents, holdFits, newAmountState, type AmountChoice, type AmountState } from './goods-move';
import { icon } from './icons';
import { nameMenuActions, nameMenuButton } from './mp-ui';

// Jobs to move goods: the pilot's own, those of NPC colonies, and those between players.

/** A job of either kind. */
export interface Haul {
  id: string;
  resourceId: ResourceId;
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
  provenOnly?: boolean;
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
  provenOnly: boolean;
}

export const newHaulUiState = (): HaulUiState => ({ open: null, post: newAmountState(), goods: '', target: '', reward: '', provenOnly: false });

const MOST_LISTED = 30;
const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;
const nameOf = (snap: SimStateSnapshot, id: string) => starById(snap.knownStars, id)?.name ?? id;
const recordText = (r: HaulRecord | undefined) => (r && r.done + r.missed > 0 ? `delivered ${r.done} of ${r.done + r.missed} jobs` : 'no jobs delivered yet');

function timeLeft(ms: number): string {
  const hours = Math.ceil((ms - Date.now()) / 3_600_000);
  return hours > 48 ? `${Math.floor(hours / 24)} days` : `${Math.max(1, hours)} h`;
}

const fromJob = (j: HaulJob): Haul => ({ ...j, from: j.fromSystemId, to: j.toSystemId, target: j.to, pay: j.rewardCredits, by: `the colony ${j.to}`, needsDock: false });

const fromContract = (c: ContractItem): Haul => ({
  id: c.id, resourceId: c.resourceId!, quantity: c.quantity!, loaded: c.loaded ?? 0, delivered: c.delivered ?? 0, from: c.originSystemId, to: c.targetSystemId,
  target: c.issuerCallsign, pay: c.rewardCredits, dueAtMs: c.dueAtMs, by: c.issuerCallsign, issuerId: c.issuerId, needsDock: true, provenOnly: c.provenOnly,
});

const moves = (snap: SimStateSnapshot) => (snap.multiplayer?.contracts ?? []).filter((c) => c.kind === 'move' && (c.status === 'open' || c.status === 'accepted'));

/** The jobs this pilot has taken. */
export const ownHauls = (snap: SimStateSnapshot): Haul[] => [
  ...(snap.hauls?.taken ?? []).map(fromJob),
  ...moves(snap).filter((c) => c.status === 'accepted' && c.assigneeId === snap.multiplayer!.playerId).map(fromContract),
];

export type HaulStep = { what: 'load' | 'deliver'; units: number } | { what: 'go'; to: string } | { what: 'stuck'; why: string };

/** What to do next for a job. */
export function nextStep(snap: SimStateSnapshot, h: Haul): HaulStep {
  const here = snap.currentSystemId;
  const aboard = h.loaded - h.delivered;
  const inHold = Math.min(aboard, snap.player.cargo[h.resourceId] ?? 0);
  const left = h.quantity - h.loaded;
  if (here === h.to && inHold > 0) return { what: 'deliver', units: inHold };
  if (left > 0 && inHold === aboard) {
    const fits = Math.min(left, holdFits(snap, h.resourceId));
    if (here === h.from && fits > 0) return { what: 'load', units: fits };
    if (inHold === 0) return here === h.from ? { what: 'stuck', why: 'Make room in your hold first.' } : { what: 'go', to: h.from };
  }
  if (inHold > 0) return { what: 'go', to: h.to };
  return { what: 'stuck', why: `${aboard} ${RESOURCES[h.resourceId].name} of this job are not in your hold. Get them back, or your record will show it.` };
}

const stepLabel = (snap: SimStateSnapshot, s: HaulStep) =>
  s.what === 'load' ? `Load ${s.units}` : s.what === 'deliver' ? `Deliver ${s.units}` : s.what === 'go' ? `Show ${nameOf(snap, s.to)} on the map` : '';

/** Names one leg of a job, so that hiding the way to the pick-up leaves the way to the target. */
export const hintId = (h: Haul, step: HaulStep): string => (step.what === 'go' ? `${h.id}>${step.to}` : h.id);

const openTo = (snap: SimStateSnapshot) => new Set((snap.multiplayer?.sharedStructures ?? []).filter((s) => s.accessMode === 'PUBLIC').map((s) => s.systemId));

/** A line for the bar at the top of the screen, or null if no job is worth one. */
export function haulBar(snap: SimStateSnapshot, hidden: ReadonlySet<string>): { text: string; action: string; haul: Haul; step: HaulStep } | null {
  const jobs = ownHauls(snap).map((haul) => ({ haul, step: nextStep(snap, haul) }));
  const next = jobs.find((j) => j.step.what === 'load' || j.step.what === 'deliver') ?? jobs.find((j) => j.step.what === 'go' && !hidden.has(hintId(j.haul, j.step)));
  if (!next) return null;
  const { haul: h, step } = next;
  const what = `${RESOURCES[h.resourceId].name} for ${h.target}`;
  if (step.what === 'go') {
    const target = starById(snap.knownStars, step.to);
    if (!target) return null;
    const { star } = snap.activeSystem;
    const ly = Math.hypot(target.x - star.x, target.y - star.y);
    return { text: `Haul: ${step.to === h.from ? 'load' : 'deliver'} ${what} in ${target.name} · ${ly.toFixed(0)} LY`, action: 'Show on map', haul: h, step };
  }
  // Once no station here is open to all, the server lets a ship load and unload in space.
  const mustDock = h.needsDock && !snap.player.dockedStationId && (snap.activeSystem.star.hasCoreStation || openTo(snap).has(snap.currentSystemId));
  return { text: `Haul: ${what}.${mustDock ? ` Dock to ${step.what} it.` : ''}`, action: mustDock ? '' : stepLabel(snap, step), haul: h, step };
}

/** What a job takes, for the pilot's present ship. */
function routeHtml(snap: SimStateSnapshot, h: Haul): string {
  const [a, b] = [starById(snap.knownStars, h.from), starById(snap.knownStars, h.to)];
  if (!a || !b) return '';
  const { star } = snap.activeSystem;
  const ly = (p: StarSystemDef, q: StarSystemDef) => Math.hypot(p.x - q.x, p.y - q.y).toFixed(0);
  const volume = h.quantity * RESOURCES[h.resourceId].volumePerUnit;
  const trips = Math.max(1, Math.ceil(volume / Math.max(1, snap.stats.cargoCapacity) - 1e-9));
  const hazard = Math.max(a.hazardLevel, b.hazardLevel);
  const fits = snap.stats.hazardRating >= hazard;
  return `<div class="vw-haul-route vw-mono-dim"><div>Pick up in ${escapeHtml(a.name)}, ${a.id === star.id ? 'here' : `${ly(star, a)} LY from here`}</div>
    <div>Bring to ${escapeHtml(b.name)}, ${ly(a, b)} LY further</div>
    <div>${Math.ceil(volume)} m³ · ${trips === 1 ? 'one trip' : `${trips} trips`} with this ship · hazard ${hazard}${fits ? '' : ' <span class="text-danger">too much for this ship</span>'}</div></div>`;
}

function row(key: string, open: string | null, rid: ResourceId, title: string, side: string, details: () => string): string {
  const isOpen = open === key;
  return `<div class="vw-market-card">
      <button type="button" class="vw-market-row" data-haul-open="${escapeHtml(key)}" aria-expanded="${isOpen}">
        <span class="vw-with-ico">${icon(rid)}<strong>${title}</strong></span>
        <span class="vw-mono-dim" style="white-space:nowrap;text-align:right">${side}</span>
        <span class="vw-market-arrow" aria-hidden="true">${isOpen ? '▾' : '▸'}</span>
      </button>
      ${isOpen ? `<div class="vw-amount">${details()}</div>` : ''}
    </div>`;
}

const titleOf = (h: Haul, to: string) => `${h.quantity.toLocaleString()} ${escapeHtml(RESOURCES[h.resourceId].name)} to ${escapeHtml(to)}`;

function ownRow(snap: SimStateSnapshot, st: HaulUiState, h: Haul): string {
  const step = nextStep(snap, h);
  const side = `${cr(h.pay)}<br>${h.dueAtMs ? `${timeLeft(h.dueAtMs)} left` : ''}`;
  return row(h.id, st.open, h.resourceId, titleOf(h, h.needsDock ? nameOf(snap, h.to) : h.target), side, () => `
      <div class="vw-mono-dim">For ${escapeHtml(h.by)} · ${h.loaded} loaded · ${h.delivered} delivered</div>
      ${routeHtml(snap, h)}
      ${step.what === 'stuck' ? `<div class="vw-mono-dim">${step.why}</div>` : `<button type="button" class="vw-btn vw-btn-accent vw-amount-go" data-haul-step="${escapeHtml(h.id)}">${escapeHtml(stepLabel(snap, step))}</button>`}
      <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-haul-drop="${escapeHtml(h.id)}">Give up</button>
      <div class="vw-mono-dim">${
        h.loaded === 0 ? 'Giving up now costs nothing.' : h.loaded > h.delivered ? 'Giving up counts against your record, unless you are at the pick-up and put everything back.' : 'If you give up now, you are paid for what you delivered.'
      }</div>`);
}

/** The jobs of a pilot, wherever they were taken, and what others see of them. */
function ownHtml(snap: SimStateSnapshot, st: HaulUiState): string {
  const view = snap.hauls!;
  const jobs = ownHauls(snap);
  const { provenJobs, provenShare, atOnce } = RULES.haul;
  const proven = view.proven
    ? `You are a proven hauler: you can have ${view.atOnce} jobs at once.`
    : `Deliver ${provenJobs} jobs and keep ${Math.round(provenShare * 100)}% of all you take, and you can have ${atOnce} at once.`;
  return `<div class="vw-card"><div class="vw-card-title">Your Hauls</div>
    <div class="vw-market-cards" data-testid="own-hauls">${jobs.map((h) => ownRow(snap, st, h)).join('')}</div>
    <p class="vw-muted-note">Your record: ${recordText(view.record)}. ${proven}</p></div>`;
}

function offersHtml(snap: SimStateSnapshot, st: HaulUiState): string {
  const view = snap.hauls!;
  const left = Math.max(0, Math.min(NPC_TRADE.creditsPerDay - snap.npcTradePaid, snap.exchangeAllowance));
  const full = ownHauls(snap).length >= view.atOnce;
  const barred = view.barredUntilMs ? `You did not finish a job, so colonies give you none for another ${timeLeft(view.barredUntilMs)}.` : '';
  const rows = view.offers.map(fromJob).map((h) =>
    row(h.id, st.open, h.resourceId, titleOf(h, h.target), cr(h.pay), () => {
      const why = barred || (full ? 'Finish the job you have first.' : h.pay > left ? 'Colonies cannot pay you that much more today.' : '');
      return `${routeHtml(snap, h)}
        ${why ? `<div class="vw-mono-dim">${why}</div>` : `<button type="button" class="vw-btn vw-btn-accent vw-amount-go" data-haul-take="${escapeHtml(h.id)}">Take the job for ${cr(h.pay)}</button>`}`;
    }),
  );
  return `<div class="vw-card"><div class="vw-card-title">Jobs from Colonies</div>
    <div class="vw-market-cards" data-testid="haul-offers">${rows.join('')}</div>
    <p class="vw-muted-note">${
      rows.length === 0 ? 'No jobs left here today. Look at another station, or chart more systems with colonies.' : barred || `New jobs every day, others at each station. Colonies can pay you ${cr(left)} more today, for jobs and supplies together.`
    }</p></div>`;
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
    row(h.id, st.open, h.resourceId, titleOf(h, nameOf(snap, h.to)), cr(h.pay), () => {
      const why = h.provenOnly && !view.proven ? 'Only for proven haulers.' : full ? 'Finish the job you have first.' : '';
      return `<div class="vw-chat-line"><span class="vw-mono-dim">Posted by ${escapeHtml(h.by)}</span>${pilotMenu(snap, h.issuerId!, h.by, nameMenuId)}</div>${routeHtml(snap, h)}
        ${why ? `<div class="vw-mono-dim">${why}</div>` : `<button type="button" class="vw-btn vw-btn-accent vw-amount-go" data-haul-accept="${escapeHtml(h.id)}">Take the job for ${cr(h.pay)}</button>`}`;
    }),
  );
  return `<div class="vw-card"><div class="vw-card-title">Jobs from Pilots</div>
    <div class="vw-market-cards" data-testid="pilot-hauls">${rows.join('')}</div>
    <p class="vw-muted-note">${rows.length === 0 ? 'No pilot needs goods moved right now.' : open.length > rows.length ? `The best paid ${rows.length} of ${open.length}.` : 'Goods wait in a warehouse, so dock to load and to deliver them.'}</p></div>`;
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
          rewardCredits, provenOnly: st.provenOnly,
        }];
      },
    }],
  };
}

function postHtml(snap: SimStateSnapshot, st: HaulUiState): string {
  const isOpen = st.post.open === 'post';
  const form = () => {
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
        <label class="vw-mono-dim"><input id="haul-proven" type="checkbox" ${st.provenOnly ? 'checked' : ''} /> Only proven haulers</label>
      </div>
      ${amountChooserHtml('post', postChoice(snap, st)!, st.post)}
      <p class="vw-muted-note">Haulers leave no deposit. Someone who keeps your goods can take one hold full at most, and it stays on their record. Proven haulers have delivered at least ${RULES.haul.provenJobs} jobs and kept ${Math.round(RULES.haul.provenShare * 100)}%.</p>`;
  };
  const mine = moves(snap).filter((c) => c.issuerId === snap.multiplayer!.playerId).map((c) => {
    const h = fromContract(c);
    return row(h.id, st.open, h.resourceId, titleOf(h, nameOf(snap, h.to)), c.status === 'open' ? 'Waiting' : `${h.delivered}/${h.quantity}`, () => `
      <div class="vw-mono-dim">From ${escapeHtml(nameOf(snap, h.from))} · ${cr(h.pay)}${h.provenOnly ? ' · proven haulers only' : ''}</div>
      <div class="vw-mono-dim">${
        c.status === 'open' ? 'Nobody has taken it yet.' : `Taken by ${escapeHtml(c.assigneeCallsign ?? '')}, who ${c.assigneeRecord && c.assigneeRecord.done + c.assigneeRecord.missed > 0 ? '' : 'has '}${recordText(c.assigneeRecord)}. ${h.loaded} loaded, ${h.delivered} delivered${h.dueAtMs ? `, ${timeLeft(h.dueAtMs)} left` : ''}.`
      }</div>
      ${h.loaded === 0 ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-haul-withdraw="${escapeHtml(h.id)}">Withdraw</button>` : ''}`);
  });
  return `<div class="vw-card"><div class="vw-card-title">Move Goods of Yours</div>
    <div class="vw-market-cards" data-testid="own-moves">${mine.join('')}
      <div class="vw-market-card">
        <button type="button" class="vw-market-row" ${amountOpener('post', st.post)}>
          <span class="vw-with-ico"><strong>Pay a pilot to move goods</strong></span>
          <span class="vw-market-arrow" aria-hidden="true">${isOpen ? '▾' : '▸'}</span>
        </button>
        ${isOpen ? form() : ''}
      </div>
    </div></div>`;
}

export function renderHaulsHtml(snap: SimStateSnapshot, st: HaulUiState, nameMenuId: string | null = null): string {
  if (!snap.hauls) return ''; // from a server older than haul jobs
  return `<div data-testid="hauls" class="vw-hauls">${ownHtml(snap, st)}${offersHtml(snap, st)}${snap.multiplayer ? pilotJobsHtml(snap, st, nameMenuId) + postHtml(snap, st) : ''}</div>`;
}

/** What makes the panel need drawing anew. */
export const haulKey = (snap: SimStateSnapshot, st: HaulUiState): unknown => [
  snap.hauls, st.open, st.post.open, st.goods, st.target, snap.npcTradePaid,
  moves(snap).map((c) => [c.id, c.status, c.loaded, c.delivered, c.assigneeRecord]),
];

/** Does the next step of a job. */
export function doStep(h: Haul, step: HaulStep, dispatch: (cmd: SimCommand) => void, showOnMap: (systemId: string) => void): void {
  if (step.what === 'go') showOnMap(step.to);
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
    if (h) doStep(h, nextStep(getSnap(), h), dispatch, showOnMap);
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
  el.querySelector<HTMLInputElement>('#haul-proven')?.addEventListener('change', (e) => (st.provenOnly = (e.currentTarget as HTMLInputElement).checked));
}
