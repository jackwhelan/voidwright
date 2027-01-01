import { MODULES, RESOURCE_IDS, RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { starById } from '../sim-core/galaxy';
import { GRID_TILES, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { type JobPlan, planJob, RECIPES } from '../sim-core/production';
import { RULES } from '../sim-core/rules';
import type { RecipeDef, ResourceDef, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { captainOf, flyingFactory, isAboard } from './deck-ui';
import { escapeHtml, formatHours, pooledCount } from './empire-ui';
import { amountChooserHtml, getStationChoice, type AmountState } from './goods-move';
import { icon } from './icons';
import { foldHtml, openRowHtml } from './open-row';
import { meterHtml } from './ui-kit';

/** A time in words, as a lone "m" reads like metres. */
const timeText = (sec: number): string => formatHours(sec).replace(/m$/, 'min');

export const GOODS_GROUPS: Array<[ResourceDef['group'], string]> = [
  ['ore', 'Ore'],
  ['refined', 'Refined goods'],
  ['component', 'Components'],
  ['supply', 'Colony supplies'],
  ['gear', 'Ships and modules'],
  ['other', 'Other'],
];

/** Where goods stand in a list. */
export const goodsRank = (id: ResourceId): number => GOODS_GROUPS.findIndex(([group]) => group === RESOURCES[id]?.group);

/** Choices for a list of goods, under a heading for each kind. */
export function goodsOptions(name: (r: ResourceDef) => string = (r) => r.name): string {
  return GOODS_GROUPS.map(
    ([group, label]) =>
      `<optgroup label="${label}">${RESOURCE_LIST.filter((r) => r.group === group)
        .map((r) => `<option value="${r.id}">${escapeHtml(name(r))}</option>`)
        .join('')}</optgroup>`,
  ).join('');
}

export interface WorkshopState {
  /** The good that is open. */
  item: ResourceId | null;
  count: number;
}
export const newWorkshopState = (): WorkshopState => ({ item: null, count: 1 });

/** The station the player is docked at, and the tiles it has. Cradle can make everything. */
function workshop(snap: SimStateSnapshot) {
  const id = snap.player.dockedStationId;
  const flying = flyingFactory(snap);
  const docked = id ? stationWorkshop(snap, id) : null;
  if (!flying) return docked && { ...docked, placeOf: () => docked.id, slowOf: () => docked.slow };
  // A flying factory goes before Cradle, which is slower. The rules are in startJobLocked.
  const aboard = (r: RecipeDef) => flying.tiles.includes(r.at) && !(docked && docked.slow === 1 && docked.can(r));
  return {
    can: (r: RecipeDef) => aboard(r) || (docked?.can(r) ?? false),
    tax: docked?.tax ?? 0,
    placeOf: (r: RecipeDef) => (aboard(r) ? flying.id : (docked?.id ?? flying.id)),
    slowOf: (r: RecipeDef) => (aboard(r) ? 1 : (docked?.slow ?? 1)),
  };
}

function stationWorkshop(snap: SimStateSnapshot, id: string) {
  if (snap.activeSystem.stations.some((s) => s.id === id)) return { id, can: () => true, slow: RULES.production.cradleTimeMult, tax: 0 };
  const shared = snap.multiplayer?.sharedStructures.find((s) => s.id === id);
  const st = shared ?? snap.structures.find((s) => s.id === id);
  if (!st) return null;
  const tiles = Object.values(st.grid);
  const tax = shared && shared.ownerId !== snap.multiplayer!.playerId ? (shared.marketTaxPercent ?? 0) : 0;
  return { id, can: (r: RecipeDef) => tiles.includes(r.at), slow: 1, tax };
}

export interface JobOffer {
  plan: JobPlan;
  /** Whether it also makes parts that are short. */
  deep: boolean;
  seconds: number;
  cost: number;
  /** Why it cannot start, if it cannot. */
  problem: string | null;
  /** The kind of problem. */
  blocker: 'research' | 'place' | 'goods' | 'line' | 'credits' | null;
}

/** What a job would take, and whether it can start here. */
export function offerJob(snap: SimStateSnapshot, item: ResourceId, count: number): JobOffer | null {
  const at = workshop(snap);
  const recipe = RECIPES[item];
  if (!at || !recipe) return null;
  const known = (r: RecipeDef) => snap.unlockedResearch.includes(r.requires);
  const plan = (deep: boolean) => planJob(item, count, deep, (id) => pooledCount(snap, id, true), (r) => at.can(r) && known(r));
  let best = plan(false);
  let deep = false;
  if (Object.keys(best.missing).length > 0) {
    best = plan(true);
    deep = true;
  }
  const cost = best.fee + Math.floor((RESOURCES[item].basePrice * count * at.tax) / 100);
  let why: [JobOffer['blocker'], string | null] = [null, null];
  if (!known(recipe)) why = ['research', `Research ${RESEARCH_TREE[recipe.requires].name} first`];
  else if (!at.can(recipe)) why = ['place', `Needs a station with ${/^[AEIOU]/.test(GRID_TILES[recipe.at].name) ? 'an' : 'a'} ${GRID_TILES[recipe.at].name}, or Cradle`];
  else if (Object.keys(best.missing).length > 0) why = ['goods', 'You need more goods'];
  else if ((snap.jobs ?? []).filter((j) => j.place === at.placeOf(recipe)).length >= RULES.production.lineSize) why = ['line', 'Your line here is full'];
  else if (snap.player.credits < cost) why = ['credits', `Costs ${cost.toLocaleString()} cr, and you have ${Math.floor(snap.player.credits).toLocaleString()}`];
  const [blocker, problem] = why;
  return { plan: best, deep, seconds: best.seconds * at.slowOf(recipe), cost, problem, blocker };
}

export interface Shelf {
  /** What can be made now, or could but for credits or a place in the line. */
  ready: ResourceId[];
  /** What is known, but short of goods. */
  short: ResourceId[];
  /** What another station can make. */
  elsewhere: ResourceId[];
  /** What needs research. */
  locked: ResourceId[];
}

/** Everything that can be made, sorted by what stands in the way here. */
export function shelfOf(snap: SimStateSnapshot): Shelf {
  const shelf: Shelf = { ready: [], short: [], elsewhere: [], locked: [] };
  for (const [group] of GOODS_GROUPS) {
    for (const r of RESOURCE_LIST) {
      const offer = r.group === group && RECIPES[r.id] ? offerJob(snap, r.id, 1) : null;
      if (!offer) continue;
      const { blocker } = offer;
      shelf[blocker === 'research' ? 'locked' : blocker === 'place' ? 'elsewhere' : blocker === 'goods' ? 'short' : 'ready'].push(r.id);
    }
  }
  return shelf;
}

/** What changes on the tab without a click, so it knows when to redraw. */
export function workshopKey(snap: SimStateSnapshot, state: WorkshopState): unknown {
  return [
    state,
    (snap.jobs ?? []).map((j) => `${j.id}:${Math.ceil(j.secLeft / 60)}:${Math.floor((20 * j.secLeft) / j.seconds)}`),
    RESOURCE_IDS.map((id) => pooledCount(snap, id, true)),
  ];
}

function lineHtml(snap: SimStateSnapshot): string {
  const jobs = snap.jobs ?? [];
  const waits = new Map<string, number>();
  const here = snap.player.dockedStationId ?? flyingFactory(snap)?.id;
  const own = `aboard-${snap.multiplayer?.playerId ?? 'solo'}`;
  const placeName = (place: string, systemId: string) => {
    if (place.startsWith('aboard-')) return place === own ? 'Your ship' : `${captainOf(snap, place)?.callsign ?? 'A friend'}'s ship`;
    const st = snap.structures.find((s) => s.id === place) ?? snap.multiplayer?.sharedStructures.find((s) => s.id === place);
    return st?.name ?? starById(snap.knownStars, systemId)?.name ?? systemId;
  };
  const rows = jobs
    .map((j) => {
      const first = !waits.has(j.place);
      const slower = snap.structures.find((s) => s.id === j.place)?.raided?.slower ?? 0;
      const wait = (waits.get(j.place) ?? 0) + j.secLeft / (1 - slower / 100);
      waits.set(j.place, wait);
      return `
        <div class="vw-line">
          ${icon(j.makes, 'md')}
          <div><strong>${j.count} ${escapeHtml(RESOURCES[j.makes].name)}</strong>
            <small>${first ? `${timeText(wait)} left` : `Next, done in ${timeText(wait)}`}${j.place === here ? '' : `, at ${escapeHtml(placeName(j.place, j.systemId))}`}${slower ? `, ${slower}% slower after a raid` : ''}</small>
            ${first ? meterHtml(j.seconds - j.secLeft, j.seconds) : ''}</div>
          <button type="button" class="vw-btn vw-btn-ghost" data-job-cancel="${j.id}" title="You get back what went in, but not the fee">Cancel</button>
        </div>`;
    })
    .join('');
  if (!rows) return '';
  return `
    <div class="vw-group" data-testid="workshop-jobs">
      <div class="vw-group-head"><h3>Being made</h3><small>${jobs.filter((j) => j.place === here).length} of ${RULES.production.lineSize} places used here</small></div>
      ${rows}
    </div>`;
}

function cratesHtml(snap: SimStateSnapshot, hasMarket: boolean): string {
  const crates = RESOURCE_LIST.filter((r) => r.unpacks && pooledCount(snap, r.id, true) > 0);
  if (crates.length === 0) return '';
  const full = snap.player.ships.length >= RULES.fitting.maxShips;
  const isShip = (id: string) => !MODULES[id];
  const note = (id: string) =>
    isShip(id) ? (full ? 'Your hangar is full' : 'It will wait in your hangar') : snap.player.ownedModules.includes(id) ? 'You own one. This will be a spare' : '';
  return `
    <div class="vw-group" data-testid="workshop-crates">
      <div class="vw-group-head"><h3>Crates to unpack</h3></div>
      ${crates
        .map((r) => {
          const n = pooledCount(snap, r.id, true);
          return `
        <div class="vw-line">${icon(r.id, 'md')}
          <div><strong>${n > 1 ? `${n} × ` : ''}${escapeHtml(r.name)}</strong>${note(r.unpacks!) ? `<small>${note(r.unpacks!)}</small>` : ''}</div>
          <button type="button" class="vw-btn vw-btn-accent" data-unpack="${r.id}" ${hasMarket && !(full && isShip(r.unpacks!)) ? '' : 'disabled'}>Unpack</button>
        </div>`;
        })
        .join('')}
      ${hasMarket ? '' : '<p class="vw-muted-note">Take crates to a station with a market to unpack them.</p>'}
    </div>`;
}

/** Finished goods, at a station without a market to load them from. */
function storedHtml(snap: SimStateSnapshot, move: AmountState): string {
  const stored = snap.warehouses[snap.currentSystemId] ?? {};
  const rows = RESOURCE_IDS.filter((id) => (stored[id] ?? 0) > 0)
    .map((id) =>
      openRowHtml({ icon: id, title: escapeHtml(RESOURCES[id].name), sub: `${stored[id]!.toLocaleString()} stored`, end: 'Load', attrs: `data-amount-open="${id}"`, open: move.open === id }, () =>
        amountChooserHtml(id, getStationChoice(snap, id, false), move),
      ),
    )
    .join('');
  return rows && `<div class="vw-group" data-testid="workshop-stored"><div class="vw-group-head"><h3>In your warehouse here</h3></div>${rows}</div>`;
}

/** What a good needs, how many to make, and the button. */
function itemHtml(snap: SimStateSnapshot, id: ResourceId, count: number): string {
  const offer = offerJob(snap, id, count)!;
  const res = RESOURCES[id];
  const { plan } = offer;
  const needs = (Object.entries(RECIPES[id]!.needs) as Array<[ResourceId, number]>)
    .map(([need, n]) => {
      const have = pooledCount(snap, need, true);
      const want = n * count;
      return `<div class="vw-list-row"><span class="vw-with-ico">${icon(need)}${want.toLocaleString()} ${escapeHtml(RESOURCES[need].name)}</span><span class="${have >= want ? 'text-success' : 'text-amber'}">you have ${have.toLocaleString()}</span></div>`;
    })
    .join('');
  const list = (goods: Partial<Record<ResourceId, number>>) =>
    RESOURCE_IDS.filter((x) => goods[x])
      .map((x) => `${goods[x]!.toLocaleString()} ${escapeHtml(RESOURCES[x].name)}`)
      .join(', ');
  const short = Object.keys(plan.missing).length > 0;
  const steps = !offer.deep ? '' : short
    ? `<p class="vw-muted-note">Still missing here: <strong class="text-amber">${list(plan.missing)}</strong></p>`
    : `<p class="vw-muted-note">The parts you are short of are made first, from ${list(plan.take)}.</p>`;
  const counts = [...new Set([1, 5, 10, 25, count])].sort((a, b) => a - b);
  return `
    <div data-testid="workshop-item" class="vw-make">
      <p class="vw-muted-note">${escapeHtml(res.description)}</p>
      <div>${needs}</div>
      ${steps}
      <div class="vw-amount-tabs" role="group" aria-label="How many to make">${counts
        .map((n) => `<button type="button" class="vw-btn ${n === count ? 'vw-btn-accent' : 'vw-btn-ghost'}" data-make-count="${n}" aria-pressed="${n === count}">${n}</button>`)
        .join('')}</div>
      <button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-make-start="${offer.deep}" ${offer.problem ? 'disabled' : ''}>${offer.problem ?? `Make ${count}${offer.deep ? ' and the parts' : ''} for ${offer.cost.toLocaleString()} cr`}</button>
      <div class="vw-mono-dim">${offer.problem ? `Costs ${offer.cost.toLocaleString()} cr and takes ${timeText(offer.seconds)}.` : `Takes ${timeText(offer.seconds)}, also while you are away.`}</div>
    </div>`;
}

/** More than this many things are folded by kind. */
const LONG_SHELF = 10;

export function renderWorkshopHtml(snap: SimStateSnapshot, state: WorkshopState, hasMarket: boolean, move: AmountState): string {
  if (!workshop(snap)) return '<p class="vw-muted-note">Dock at a station to make things.</p>';
  const shelf = shelfOf(snap);
  const row = (id: ResourceId, sub: string) => {
    const open = id === state.item;
    const have = pooledCount(snap, id, true);
    return openRowHtml({ icon: id, title: escapeHtml(RESOURCES[id].name), sub, end: have > 0 ? `you have ${have.toLocaleString()}` : '', attrs: `data-make-item="${id}"`, open }, () => itemHtml(snap, id, state.count));
  };
  const readySub = (id: ResourceId) => {
    const offer = offerJob(snap, id, 1)!;
    return offer.problem ?? `${offer.cost.toLocaleString()} cr, ${timeText(offer.seconds)}${offer.deep ? ', makes its parts too' : ''}`;
  };
  const missing = (id: ResourceId) => {
    const ids = Object.keys(offerJob(snap, id, 1)!.plan.missing) as ResourceId[];
    return `Short of ${ids.slice(0, 2).map((x) => escapeHtml(RESOURCES[x].name)).join(', ')}${ids.length > 2 ? ` and ${ids.length - 2} more` : ''}`;
  };
  /** One fold for each kind of good. */
  const folds = (key: string, title: string, ids: ResourceId[], sub: (id: ResourceId) => string, end: (n: number) => string) => {
    if (ids.length === 0) return '';
    return `<div class="vw-group"><div class="vw-group-head"><h3>${title}</h3></div>${GOODS_GROUPS.map(([group, label]) => {
      const of = ids.filter((id) => RESOURCES[id].group === group);
      return of.length === 0 ? '' : foldHtml(`make-${key}-${group}`, label, of.map((id) => row(id, sub(id))).join(''), { end: end(of.length), open: of.includes(state.item!) });
    }).join('')}</div>`;
  };
  const things = (n: number) => `${n} ${n === 1 ? 'thing' : 'things'}`;
  const nothing = shelf.short.length > 0 ? 'Nothing yet. Bring more goods for the things below.' : shelf.elsewhere.length > 0 ? 'Nothing here. This station lacks the tiles for it.' : 'Nothing yet. Research Basic Refining first, on the Empire screen.';
  return `
    ${lineHtml(snap)}
    ${hasMarket || !snap.player.dockedStationId || isAboard(snap.player) ? '' : storedHtml(snap, move)}
    ${cratesHtml(snap, hasMarket)}
    ${
      shelf.ready.length > LONG_SHELF
        ? folds('ready', 'You can make now', shelf.ready, readySub, things)
        : `<div class="vw-group"><div class="vw-group-head"><h3>You can make now</h3></div>${shelf.ready.map((id) => row(id, readySub(id))).join('') || `<p class="vw-muted-note">${nothing}</p>`}</div>`
    }
    ${folds('short', 'Needs more goods', shelf.short, missing, things)}
    ${folds('place', 'Needs another station', shelf.elsewhere, (id) => offerJob(snap, id, 1)!.problem!, things)}
    ${folds('locked', 'Needs research', shelf.locked, (id) => offerJob(snap, id, 1)!.problem!, (n) => `${n} to research`)}
    ${foldHtml(
      'how-making',
      'How making things works',
      `<ul>
        <li>Goods come from your hold and everything you store in this system.</li>
        <li>Work goes on while you are away. Finished goods wait in your warehouse in that system${flyingFactory(snap) ? ', or in that ship’s hold' : ''}.</li>
        <li>Cradle makes anything you have researched. Stations with a Refinery, Assembly Plant or Shipyard are twice as fast.</li>
        <li>You can have ${RULES.production.lineSize} jobs at each station.</li>
      </ul>`,
    )}`;
}

/** What is going on here, in one line. */
export function workshopStatus(snap: SimStateSnapshot): string {
  const [job, ...more] = snap.jobs ?? [];
  if (job) return `Making ${job.count} ${escapeHtml(RESOURCES[job.makes].name)}, ${timeText(job.secLeft)} left${more.length > 0 ? `, and ${more.length} more` : ''}`;
  const { ready, short, elsewhere } = shelfOf(snap);
  if (ready.length > 0) return `You can make ${ready.length} ${ready.length === 1 ? 'thing' : 'things'} now`;
  return short.length > 0 ? 'Bring more goods to make things' : elsewhere.length > 0 ? 'Nothing can be made at this station' : 'Opens with Basic Refining';
}

export function bindWorkshopEvents(container: HTMLElement, state: WorkshopState, dispatch: (cmd: SimCommand) => void, rerender: () => void): void {
  const on = (selector: string, run: (data: DOMStringMap) => void) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((b) =>
      b.addEventListener('click', () => {
        run(b.dataset);
        rerender();
      }),
    );
  on('[data-make-item]', (d) => {
    const item = d.makeItem as ResourceId;
    state.item = state.item === item ? null : item;
    state.count = 1;
  });
  on('[data-make-count]', (d) => (state.count = Number(d.makeCount)));
  on('[data-make-start]', (d) => dispatch({ type: 'START_JOB', makes: state.item!, count: state.count, deep: d.makeStart === 'true' }));
  on('[data-job-cancel]', (d) => dispatch({ type: 'CANCEL_JOB', jobId: Number(d.jobCancel) }));
  on('[data-unpack]', (d) => dispatch({ type: 'UNPACK_GEAR', resourceId: d.unpack as ResourceId }));
}
