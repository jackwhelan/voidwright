import { isMade, MODULES, RESOURCE_IDS, RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { starById } from '../sim-core/galaxy';
import { GRID_TILES, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { type JobPlan, planJob, RECIPES } from '../sim-core/production';
import { RULES } from '../sim-core/rules';
import type { RecipeDef, ResourceDef, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { captainOf, flyingFactory, isAboard } from './deck-ui';
import { escapeHtml, formatHours, pooledCount } from './empire-ui';
import { amountChooserHtml, amountOpener, getStationChoice, type AmountState } from './goods-move';
import { icon } from './icons';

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
  item: ResourceId;
  count: number;
}
export const newWorkshopState = (): WorkshopState => ({ item: 'plate', count: 1 });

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
  let problem: string | null = null;
  if (!known(recipe)) problem = `Research ${RESEARCH_TREE[recipe.requires].name} first`;
  else if (!at.can(recipe)) problem = `Needs a station with ${/^[AEIOU]/.test(GRID_TILES[recipe.at].name) ? 'an' : 'a'} ${GRID_TILES[recipe.at].name}, or Cradle`;
  else if (Object.keys(best.missing).length > 0) problem = 'You need more goods';
  else if ((snap.jobs ?? []).filter((j) => j.place === at.placeOf(recipe)).length >= RULES.production.lineSize) problem = 'Your line here is full';
  else if (snap.player.credits < cost) problem = 'Not enough credits';
  return { plan: best, deep, seconds: best.seconds * at.slowOf(recipe), cost, problem };
}

/** What changes on the tab without a click, so it knows when to redraw. */
export function workshopKey(snap: SimStateSnapshot, state: WorkshopState): unknown {
  return [
    state,
    (snap.jobs ?? []).map((j) => `${j.id}:${Math.ceil(j.secLeft / 60)}:${Math.floor((20 * j.secLeft) / j.seconds)}`),
    RESOURCE_IDS.map((id) => pooledCount(snap, id, true)),
  ];
}

const goodsName = (id: ResourceId, n?: number) =>
  `<strong class="vw-with-ico" style="color:${RESOURCES[id].color}">${icon(id)}${escapeHtml(RESOURCES[id].name)}${n === undefined ? '' : ` ×${n}`}</strong>`;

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
        <div class="vw-list-row">
          <div>${goodsName(j.makes, j.count)}<div class="vw-mono-dim">${first ? `${formatHours(wait)} left` : `done in ${formatHours(wait)}`}${j.place === here ? '' : ` · ${escapeHtml(placeName(j.place, j.systemId))}`}${slower ? `, ${slower}% slower after a raid` : ''}</div></div>
          <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-job-cancel="${j.id}" title="You get back what went in, but not the fee">Cancel</button>
        </div>
        ${first ? `<div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${100 - (100 * j.secLeft) / j.seconds}%"></div></div>` : ''}`;
    })
    .join('');
  return `
    <div class="vw-card" data-testid="workshop-jobs">
      <div class="vw-card-title">Your line here: ${jobs.filter((j) => j.place === here).length} of ${RULES.production.lineSize}</div>
      ${rows || `<p class="vw-muted-note">Nothing is being made. Jobs keep going while you are away, and finished goods wait in your warehouse in that system${flyingFactory(snap) ? ' or in that ship’s hold' : ''}.</p>`}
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
    <div class="vw-card" data-testid="workshop-crates">
      <div class="vw-card-title">Crates here</div>
      ${crates
        .map(
          (r) => `
        <div class="vw-list-row">
          <div>${goodsName(r.id, pooledCount(snap, r.id, true))}${note(r.unpacks!) ? `<div class="vw-mono-dim">${note(r.unpacks!)}</div>` : ''}</div>
          <button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-unpack="${r.id}" ${hasMarket && !(full && isShip(r.unpacks!)) ? '' : 'disabled'}>Unpack</button>
        </div>`,
        )
        .join('')}
      ${hasMarket ? '' : '<p class="vw-muted-note">Take crates to a station with a market to unpack them.</p>'}
    </div>`;
}

/** Finished goods, at a station without a market tab to load them from. */
function storedHtml(snap: SimStateSnapshot, move: AmountState): string {
  const stored = snap.warehouses[snap.currentSystemId] ?? {};
  const rows = RESOURCE_IDS.filter((id) => (stored[id] ?? 0) > 0)
    .map(
      (id) => `<div class="vw-list-row">${goodsName(id, stored[id])}<button type="button" class="vw-btn vw-btn-xs ${move.open === id ? 'vw-btn-ghost' : 'vw-btn-accent'}" ${amountOpener(id, move)}>${move.open === id ? 'Close' : 'Load'}</button></div>${amountChooserHtml(id, getStationChoice(snap, id, false), move)}`,
    )
    .join('');
  return rows && `<div class="vw-card" data-testid="workshop-stored"><div class="vw-card-title">Your warehouse here</div>${rows}</div>`;
}

export function renderWorkshopHtml(snap: SimStateSnapshot, state: WorkshopState, hasMarket: boolean, move: AmountState): string {
  const offer = offerJob(snap, state.item, state.count);
  if (!offer) return '<p class="vw-muted-note">Dock at a station to make things.</p>';
  const res = RESOURCES[state.item];
  const recipe = RECIPES[state.item]!;
  const { plan } = offer;

  const picker = GOODS_GROUPS.filter(([group]) => RESOURCE_LIST.some((r) => r.group === group && isMade(r)))
    .map(
      ([group, label]) => `
      <div class="vw-section-label">${label.toUpperCase()}</div>
      <div class="vw-goods-picker">${RESOURCE_LIST.filter((r) => r.group === group && RECIPES[r.id])
        .map((r) => {
          const locked = !snap.unlockedResearch.includes(RECIPES[r.id]!.requires);
          const have = pooledCount(snap, r.id, true);
          return `<button type="button" class="vw-goods-pick ${r.id === state.item ? 'active' : ''} ${locked ? 'locked' : ''}" data-make-item="${r.id}" aria-pressed="${r.id === state.item}">${icon(r.id)}<span>${escapeHtml(r.name)}</span>${locked ? '<em>Locked</em>' : have > 0 ? `<em>${have}</em>` : ''}</button>`;
        })
        .join('')}</div>`,
    )
    .join('');

  const needs = (Object.entries(recipe.needs) as Array<[ResourceId, number]>)
    .map(([id, n]) => {
      const have = pooledCount(snap, id, true);
      const want = n * state.count;
      return `<div class="vw-list-row">${goodsName(id)}<span class="${have >= want ? 'text-success' : 'text-danger'}">needs ${want} · have ${have}</span></div>`;
    })
    .join('');
  const list = (goods: Partial<Record<ResourceId, number>>) =>
    RESOURCE_IDS.filter((id) => goods[id])
      .map((id) => `${goods[id]} ${escapeHtml(RESOURCES[id].name)}`)
      .join(', ');
  const short = Object.keys(plan.missing).length > 0;
  const steps = !offer.deep ? '' : short
    ? `<p class="vw-muted-note">Still missing here: <strong class="text-danger">${list(plan.missing)}</strong></p>`
    : `<p class="vw-muted-note">The parts you are short of are made first, from ${list(plan.take)}.</p>`;
  const counts = [...new Set([1, 5, 10, 25, state.count])].sort((a, b) => a - b);

  return `
    ${lineHtml(snap)}
    ${hasMarket || !snap.player.dockedStationId || isAboard(snap.player) ? '' : storedHtml(snap, move)}
    ${cratesHtml(snap, hasMarket)}
    <div class="vw-card" data-testid="workshop-item">
      <div class="vw-card-title">${icon(res.id, 'md')} ${escapeHtml(res.name)}</div>
      <p class="vw-muted-note">${escapeHtml(res.description)}</p>
      ${needs}
      ${steps}
      <div class="vw-btn-row" role="group" aria-label="How many to make">${counts
        .map((n) => `<button type="button" class="vw-btn vw-btn-xs ${n === state.count ? 'vw-btn-accent' : 'vw-btn-ghost'}" data-make-count="${n}" aria-pressed="${n === state.count}">×${n}</button>`)
        .join('')}</div>
      <div class="vw-list-row">
        <span class="vw-mono-dim">${offer.cost.toLocaleString()} cr · ${formatHours(offer.seconds)}</span>
        <button type="button" class="vw-btn vw-btn-amber" data-make-start="${offer.deep}" ${offer.problem ? 'disabled' : ''}>${offer.problem ?? (offer.deep ? 'Make it and its parts' : `Make ${state.count}`)}</button>
      </div>
    </div>
    ${picker}
    <p class="vw-muted-note">Goods come from your hold and everything you store in this system. Cradle makes anything you have researched. Stations with a Refinery, Assembly Plant or Shipyard tile are twice as fast.</p>`;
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
    state.item = d.makeItem as ResourceId;
    if (RESOURCES[state.item].unpacks) state.count = 1;
    container.scrollTop = 0;
  });
  on('[data-make-count]', (d) => (state.count = Number(d.makeCount)));
  on('[data-make-start]', (d) => dispatch({ type: 'START_JOB', makes: state.item, count: state.count, deep: d.makeStart === 'true' }));
  on('[data-job-cancel]', (d) => dispatch({ type: 'CANCEL_JOB', jobId: Number(d.jobCancel) }));
  on('[data-unpack]', (d) => dispatch({ type: 'UNPACK_GEAR', resourceId: d.unpack as ResourceId }));
}
