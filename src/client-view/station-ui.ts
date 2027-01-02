import { isPort, portId } from '../sim-core/ports';
import { FUEL_PRICE_PER_UNIT, HULL_LIST, HULLS, REPAIR_PRICE_PER_HP } from '../sim-core/catalog';
import { haulGoods } from '../sim-core/hauls';
import { FLEET_RESEARCH, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { lookOf, shipLength } from './art/ship-hulls';
import { flownShip } from '../sim-core/ships';
import type { InsuranceTierId, MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { bindDeckEvents, deckKey, deckStatus, flyingFactory, isAboard, refitsAboard, renderDeckHtml } from './deck-ui';
import { bindFleetCommissionEvents, type EmpireTab, type EmpireUiState, escapeHtml, renderFleetCommissionCardHtml } from './empire-ui';
import { asIfFlying, bindFittingEvents, bindHangarEvents, type FittingState, renderFittingHtml, renderHangarHtml, settleTrial, YARD_REACH } from './fitting-ui';
import { keepFocus, keepInputs } from './forms';
import { type AmountState, bindAmountEvents, cityHere, getStationChoice } from './goods-move';
import { icon } from './icons';
import { bindHaulEvents, haulKey, haulStatus, type HaulUiState, renderHaulsHtml } from './haul-ui';
import { insuranceStatus, renderInsuranceHtml } from './insurance-ui';
import { bindMarketTabEvents, renderMarketTabHtml, sellEverything } from './market-ui';
import { bindMpStationEvents, type MpUiState, ownContractsHtml, pilotTradeHtml, renderBountyBoardHtml, renderContractsTabHtml } from './mp-ui';
import { bindFolds, openRowHtml } from './open-row';
import { bindTuningEvents, renderTuningHtml, tuningStatus } from './research-ui';
import { skyEvent } from '../sim-core/sky';
import { skyJobsHtml } from './sky-ui';
import { huntersJobsHtml } from './hunters-ui';
import { peopleJobsHtml, peopleWrite, unreadCount } from './people-ui';
import { lockedHtml, meterHtml, rowHtml, type Tone } from './ui-kit';
import { bindWorkshopEvents, renderWorkshopHtml, workshopKey, type WorkshopState } from './workshop-ui';
import { bindYardEvents, renderYardHtml, yardKey, yardStatus } from './yard-ui';

/**
 * The station a ship is docked at: a few tabs under the thumb, and pages that open from a line on one of them.
 * Each page is drawn by one function, and `bindPage` says what its buttons do.
 */

/** The tabs, which the player knows as Trade, Ship, Make, Jobs and Deck. */
export type StationTab = 'market' | 'ship' | 'workshop' | 'contracts' | 'deck';
/** Everything that can be open. The rest is behind a line on a tab. */
export type StationPage = StationTab | 'fitting' | 'insurance' | 'tuning' | 'shipyard' | 'drydock';

/** Where the ship is docked. */
export interface StationPlace {
  id: string;
  name: string;
  hasMarket: boolean;
  hasShipyard: boolean;
  isCore: boolean;
  ownerCallsign?: string;
  hasJumpRelay?: boolean;
  /** A ship that takes guests, instead of a station. */
  deck?: boolean;
}

/** What is open on the pages that keep nothing else. */
export interface StationState {
  open: string | null;
  find: string;
}
export const newStationState = (): StationState => ({ open: null, find: '' });

export interface StationUi {
  page: StationPage;
  state: StationState;
  move: AmountState;
  workshop: WorkshopState;
  fitting: FittingState;
  haul: HaulUiState;
  mp: MpUiState;
  empire: EmpireUiState;
}

export interface StationActs {
  getSnap: () => SimStateSnapshot;
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void;
  /** Draws the screen anew, now. */
  redraw: () => void;
  /** Draws it anew with the next news from the game, which leaves fields alone that the caller still changes. */
  stale: () => void;
  openPage: (page: StationPage) => void;
  /** Who goes down to a planet in a ship from the hangar, and how they are getting on. */
  openCrew: () => void;
  openEmpire: (tab: EmpireTab) => void;
  /** Goes to the workshop for a module or hull that no shop sells. */
  make: (gear: string) => void;
  showOnMap: (systemId: string) => void;
  bindNames: (root: HTMLElement) => void;
  buzz: () => void;
}

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;

// ---- Tabs ----

function shipStatus(snap: SimStateSnapshot, fitting: FittingState): string {
  const ship = flownShip(snap.player);
  if (fitting.trial) return 'You are trying a layout';
  const empty = [...ship.mounts, ...ship.bays].filter((id) => !id).length;
  return `${HULLS[ship.chassis].name}, ${empty === 0 ? 'every slot is filled' : `${empty} empty ${empty === 1 ? 'slot' : 'slots'}`}`;
}

function shipyardStatus(snap: SimStateSnapshot): string {
  const p = snap.player;
  const inReach = HULL_LIST.filter((h) => h.cost > 0 && !h.yard && !h.builtOnly && !p.ownedHulls.includes(h.id) && h.cost <= p.credits).sort((a, b) => b.cost - a.cost)[0];
  const own = `You own ${p.ships.length} ${p.ships.length === 1 ? 'ship' : 'ships'}`;
  return inReach ? `${own}, and can buy a ${inReach.name}` : own;
}

/** Ships of the pilot that lie at a station without a shipyard. */
const mooredHere = (snap: SimStateSnapshot) => snap.player.ships.filter((s) => s.place && s.place.stationId === snap.player.dockedStationId);

const isDamaged = (snap: SimStateSnapshot) => snap.stats.maxHull - snap.player.hull >= 1;
const isLowOnFuel = (snap: SimStateSnapshot) => snap.player.fuel < snap.stats.maxFuel / 2;

export interface Tab {
  tab: StationTab;
  icon: string;
  name: string;
  /** How many things wait there, or a dot for one thing to look at. */
  badge: string;
}

/** The tabs of this place. A station always has the same four, and a ship that takes guests has its deck. */
export function stationTabs(snap: SimStateSnapshot, place: StationPlace): Tab[] {
  const make: Tab = { tab: 'workshop', icon: 'ui_workshop', name: 'Make', badge: '' };
  if (place.deck) return [{ tab: 'deck', icon: 'ui_people', name: 'Deck', badge: '' }, ...(flyingFactory(snap) ? [make] : [])];
  const jobs = haulStatus(snap)?.count ?? 0;
  const written = unreadCount(snap) > 0;
  return [
    { tab: 'market', icon: 'ui_market', name: 'Trade', badge: '' },
    { tab: 'ship', icon: 'ui_ship', name: 'Ship', badge: place.hasMarket && (isDamaged(snap) || isLowOnFuel(snap)) ? '•' : '' },
    make,
    { tab: 'contracts', icon: 'ui_jobs', name: 'Jobs', badge: written ? '•' : jobs > 0 ? String(jobs) : '' },
  ];
}

const isDeckShip = (snap: SimStateSnapshot) => Boolean(HULLS[snap.player.hullId]?.hangar);

/** The page each page behind a line belongs to, and its name. */
const BEHIND: Record<Exclude<StationPage, StationTab>, { tab: StationTab; title: string }> = {
  fitting: { tab: 'ship', title: 'Parts' },
  insurance: { tab: 'ship', title: 'Insurance' },
  tuning: { tab: 'ship', title: 'Tuning' },
  shipyard: { tab: 'ship', title: 'Shipyard' },
  drydock: { tab: 'ship', title: 'Big ships' },
};

/** The tab a page is behind, or null for a tab. The deck of your own ship opens from the Ship tab. */
export function pageAbove(page: StationPage, place: StationPlace, fitting?: FittingState): StationTab | null {
  if (page === 'deck') return place.deck ? null : 'ship';
  if (page === 'fitting' && (place.deck || fitting?.shipId)) return 'deck';
  return page in BEHIND ? BEHIND[page as keyof typeof BEHIND].tab : null;
}

export function pageTitle(page: StationPage, snap: SimStateSnapshot, fitting: FittingState): string {
  const other = page === 'fitting' && snap.player.ships.find((s) => s.id === fitting.shipId);
  if (other) return `Parts of your ${HULLS[other.chassis].name}`;
  return page === 'deck' ? 'Deck' : (BEHIND[page as keyof typeof BEHIND]?.title ?? '');
}

/** Whether a page is there at this station. */
function isHere(page: StationPage, snap: SimStateSnapshot, place: StationPlace): boolean {
  if (place.deck) return page === 'deck' || (page === 'workshop' && flyingFactory(snap) !== null) || (page === 'fitting' && refitsAboard(snap).length > 0);
  switch (page) {
    case 'deck': return isDeckShip(snap);
    case 'fitting': return place.hasMarket || place.hasShipyard || refitsAboard(snap).length > 0;
    case 'insurance':
    case 'tuning': return place.hasMarket;
    case 'shipyard': return place.hasShipyard || mooredHere(snap).length > 0;
    case 'drydock': return yardStatus(snap) !== null;
    default: return true;
  }
}

/** The page to draw: the one that was asked for, or where a visit starts. */
export function pageToShow(snap: SimStateSnapshot, place: StationPlace, page: StationPage | null): StationPage {
  if (page && isHere(page, snap, place)) return page;
  return place.deck ? 'deck' : place.hasMarket ? 'market' : 'ship';
}

export interface Service {
  /** What it costs now, or 0. */
  cost: number;
  /** Whether the button works. */
  can: boolean;
  /** How it stands, or why it cannot be done. */
  note: string;
}

/** What filling the tank and mending the hull cost here. The rules are in REFUEL and REPAIR_HULL on the server. */
export function services(snap: SimStateSnapshot): { fuel: Service; hull: Service } {
  const { player: p, stats } = snap;
  const missing = Math.max(0, stats.maxFuel - p.fuel);
  const full = Math.ceil(missing * FUEL_PRICE_PER_UNIT);
  const some = Math.floor(p.credits / FUEL_PRICE_PER_UNIT);
  const fuel: Service =
    missing < 1
      ? { cost: 0, can: false, note: 'Tank is full' }
      : p.credits >= full
        ? { cost: full, can: true, note: `${Math.floor(p.fuel)} of ${stats.maxFuel}` }
        : some >= 1
          ? { cost: Math.ceil(some * FUEL_PRICE_PER_UNIT), can: true, note: `For ${some} of ${Math.ceil(missing)}` }
          : { cost: full, can: false, note: 'No credits' };
  const damage = Math.max(0, stats.maxHull - p.hull);
  const cost = Math.ceil(damage * Math.min(1, HULLS[p.hullId].maxHull / stats.maxHull) * REPAIR_PRICE_PER_HP - 1e-9);
  const hull: Service =
    damage < 1 ? { cost: 0, can: false, note: 'No damage' } : p.credits < cost ? { cost, can: false, note: `You have ${cr(p.credits)}` } : { cost, can: true, note: `${Math.ceil(p.hull)} of ${stats.maxHull}` };
  return { fuel, hull };
}

/** One button for the whole visit, or one for each where the credits don't reach for both. */
function careHtml(snap: SimStateSnapshot): string {
  const { fuel, hull } = services(snap);
  const both = fuel.cost + hull.cost;
  if (both === 0) return '<p class="vw-all-good" data-testid="ship-ready">Repaired and refuelled. Ready to fly.</p>';
  if (fuel.cost > 0 && hull.cost > 0 && both <= snap.player.credits) return `<button type="button" id="btn-service" class="vw-btn vw-btn-primary vw-btn-big">Repair and refuel for ${cr(both)}</button>`;
  const one = (id: string, name: string, s: Service) =>
    s.cost > 0 ? `<button type="button" id="${id}" class="vw-btn vw-btn-primary vw-btn-big" ${s.can ? '' : 'disabled'}>${name} for ${cr(s.cost)}</button>${s.can && !s.note.startsWith('For') ? '' : `<p class="vw-muted-note">${s.can ? `${s.note} fuel. That is what you can pay for.` : `${s.note}.`}</p>`}` : '';
  return one('btn-repair', 'Repair', hull) + one('btn-refuel', 'Refuel', fuel);
}

function shipCardHtml(snap: SimStateSnapshot): string {
  const { player: p, stats } = snap;
  const ship = flownShip(p);
  const low = (value: number, max: number): Tone => (value / max < 0.25 ? 'bad' : value / max < 0.6 ? 'warn' : '');
  const line = (name: string, value: number, max: number) => `<div><span>${name}</span>${meterHtml(value, max, low(value, max))}<b>${Math.floor(value).toLocaleString()} of ${max.toLocaleString()}</b></div>`;
  // The picture leaves room for any hull, so a small one is drawn larger to fill its place.
  const [ahead, behind] = shipLength(ship.chassis);
  const size = Math.round((104 * 2 * YARD_REACH) / (ahead + behind));
  return `<div class="vw-ship-card" data-testid="ship-card">
    <span><canvas data-yard="${ship.chassis}" data-look="${lookOf(ship)}" style="width:${size}px;height:${size}px" width="384" height="384" aria-hidden="true"></canvas></span>
    <div><strong>${HULLS[ship.chassis].name}</strong>${line('Hull', p.hull, stats.maxHull)}${line('Fuel', p.fuel, stats.maxFuel)}</div>
  </div>`;
}

function shipPage(snap: SimStateSnapshot, place: StationPlace, ui: StationUi): string {
  const row = (page: StationPage, icon: string, title: string, sub: string, tone: Tone = '') => (isHere(page, snap, place) ? rowHtml({ icon, title, sub, tone, attrs: `data-station-page="${page}"` }) : '');
  const group = (title: string, rows: string) => (rows ? `<div class="vw-group"><div class="vw-group-head"><h3>${title}</h3></div>${rows}</div>` : '');
  const cover = insuranceStatus(snap);
  const tuning = tuningStatus(snap);
  return `${shipCardHtml(snap)}
    ${place.hasMarket ? careHtml(snap) : ''}
    ${lacksHtml(snap, place)}
    ${group('This ship', row('fitting', 'ui_parts', 'Parts', shipStatus(snap, ui.fitting)) + row('insurance', 'ui_shield', 'Insurance', cover.text, cover.tone) + (tuning.locked ? lockedHtml('Tuning', tuning.text) : row('tuning', 'ui_tune', 'Tuning', tuning.text)) + row('deck', 'ui_people', 'Deck', isDeckShip(snap) ? deckStatus(snap) : ''))}
    ${group('Shipyard', row('shipyard', 'ui_shipyard', place.hasShipyard ? 'Change or buy a ship' : 'Your ships here', shipyardStatus(snap)) + row('drydock', 'ui_repair', 'Big ships', yardStatus(snap) ?? ''))}`;
}

function tradePage(snap: SimStateSnapshot, place: StationPlace, ui: StationUi): string {
  const sale = sellEverything(snap);
  const job = Object.values(haulGoods(snap)).some((n) => n! > 0) ? '. The goods of your haul job stay aboard' : '';
  const worth = sale.units === 0 ? (snap.cargoUsed > 0 ? 'Nothing that the market buys' : 'Empty. Mine some ore and come back') : sale.sold === 0 ? 'The market can pay no more now' : `Worth about <b>${cr(sale.credits)}</b>${sale.sold < sale.units ? ` for ${sale.sold.toLocaleString()} of ${sale.units.toLocaleString()} units` : ''}`;
  return `${lacksHtml(snap, place)}
    ${place.hasMarket ? `<div class="vw-hold-card"><div><strong>Your hold</strong><small>${worth}${job}</small></div>
      <button type="button" id="btn-sell-all" class="vw-btn vw-btn-primary" ${sale.sold > 0 ? '' : 'disabled'} title="Everything in your hold, except relics, research data, what you made and the goods of haul jobs">Sell everything</button></div>` : ''}
    ${place.hasMarket ? renderMarketTabHtml(snap, ui.move, ui.state.find, pilotTradeHtml(snap)) : pilotTradeHtml(snap)}`;
}

/** What this station lacks, in one line. */
function lacksHtml(snap: SimStateSnapshot, place: StationPlace): string {
  const lacks = place.deck ? [] : [!place.hasMarket && 'market', !place.hasShipyard && 'shipyard'].filter(Boolean);
  if (lacks.length === 0) return '';
  const own = snap.structures.some((s) => s.id === place.id);
  const so = place.hasMarket ? '' : ' You can’t trade, refuel or repair here.';
  return `<p class="vw-muted-note">This ${isPort(place.id) ? 'Spaceport' : 'station'} has no ${lacks.join(' and no ')}.${so}${own ? ` Add ${lacks.length > 1 ? 'them' : 'one'} on the Empire screen.` : ''}</p>`;
}

/** The line under the station's name. */
export function stationSub(snap: SimStateSnapshot, place: StationPlace): string {
  const me = snap.multiplayer?.callsign;
  const own = isPort(place.id) && snap.outposts.some((o) => o.port && o.hex !== undefined && portId(o.planetId, o.hex) === place.id);
  const owner = place.ownerCallsign && place.ownerCallsign !== me && !own ? `${place.ownerCallsign}${isPort(place.id) ? '’s' : "'s station"}. ` : '';
  if (isAboard(snap.player)) return 'You are aboard as a guest';
  return `${owner}${snap.player.dockedStationId ? `${isPort(place.id) ? 'Landed' : 'Docked'} in your ${HULLS[snap.player.hullId].name}` : 'You are at the controls'}${place.hasJumpRelay ? '. It has a jump relay' : ''}`;
}

// ---- Pages ----

/** Your jobs, those from here, bounties, and online those of other pilots. */
function jobsPage(snap: SimStateSnapshot, ui: StationUi): string {
  const { open } = ui.haul;
  const jobs =
    skyJobsHtml(snap) +
    peopleJobsHtml(snap) +
    huntersJobsHtml(snap) +
    renderHaulsHtml(snap, ui.haul, ui.mp.nameMenuId, { own: ownContractsHtml(snap, ui.mp, open), middle: renderBountyBoardHtml(snap, open) }) +
    renderContractsTabHtml(snap, ui.mp, open);
  return jobs || '<p class="vw-muted-note">There are no jobs here right now.</p>';
}

function shipyardPage(snap: SimStateSnapshot, place: StationPlace, ui: StationUi): string {
  const { open } = ui.state;
  if (!place.hasShipyard) return renderHangarHtml(snap, mooredHere(snap), open);
  const needs = [...new Set(Object.values(FLEET_RESEARCH))];
  const known = needs.some((id) => snap.unlockedResearch.includes(id));
  return `${renderHangarHtml(snap, undefined, open)}
    <div class="vw-group"><div class="vw-group-head"><h3>Ships that work for you</h3></div>${openRowHtml(
      {
        icon: known ? 'ui_fleet' : 'ui_lock',
        title: 'AI ships',
        sub: known ? `You have ${snap.fleetShips.length} of ${snap.fleetLimit}` : `Opens with ${escapeHtml(RESEARCH_TREE[needs[0]].name)}`,
        attrs: 'data-yard-row="ai"',
        open: open === 'ai',
      },
      () => renderFleetCommissionCardHtml(snap, ui.empire, { showEmpireShortcuts: true }),
    )}</div>`;
}

const PAGES: Record<StationPage, (snap: SimStateSnapshot, place: StationPlace, ui: StationUi) => string> = {
  deck: (snap) => renderDeckHtml(snap),
  market: tradePage,
  ship: shipPage,
  contracts: (snap, _, ui) => jobsPage(snap, ui),
  fitting: (snap, place, ui) => renderFittingHtml(asIfFlying(snap, ui.fitting.shipId), ui.fitting, place.hasMarket && !ui.fitting.shipId, !place.deck || flyingFactory(snap) !== null),
  tuning: (snap, place) => renderTuningHtml(snap, place.hasMarket),
  shipyard: shipyardPage,
  drydock: (snap) => renderYardHtml(snap),
  workshop: (snap, place, ui) => renderWorkshopHtml(snap, ui.workshop, place.hasMarket, ui.move),
  insurance: (snap, _, ui) => renderInsuranceHtml(snap, ui.state.open),
};

export const renderStationPageHtml = (page: StationPage, snap: SimStateSnapshot, place: StationPlace, ui: StationUi): string => PAGES[page](snap, place, ui);

/** What makes the screen need drawing anew. It covers every page. */
export function stationKey(snap: SimStateSnapshot, place: StationPlace, ui: StationUi): string {
  const { player: p, multiplayer: mp } = snap;
  return JSON.stringify([
    place, ui.page, ui.state.open, ui.fitting, ui.haul.open,
    Math.floor(p.credits), p.cargo, p.shipId, p.ships, p.parts, p.builds, p.tuning, Math.floor(p.fuel), Math.floor(p.hull),
    p.insuranceTier, p.insuredFor, Math.ceil(p.claimWaitSec / 3600),
    snap.unlockedResearch, snap.fleetShips.length, snap.chartedSystemIds.size,
    ui.empire.fleetRole, ui.empire.fleetHomeId, ui.empire.fleetTargetId, ui.empire.fleetResource,
    snap.activeMarketPrices, snap.warehouses, cityHere(snap)?.storage, Math.floor(snap.exchangeAllowance / 50), snap.allowanceMax,
    workshopKey(snap, ui.workshop), deckKey(snap), yardKey(snap), haulKey(snap, ui.haul),
    snap.board?.jobs.map((j) => [j.title, j.kills]),
    snap.stories, snap.hunt?.seen, snap.hunt?.hunters.map((h) => [h.id, h.state, h.traces, h.systemId]), snap.letters, snap.captains, snap.fleetUpkeep, skyEvent(snap) && [snap.sky!.event!.id, snap.sky!.event!.phase, snap.sky!.event!.seen, Math.ceil(snap.sky!.event!.nextSec / 600)], peopleWrite(), snap.offers, snap.orders.map((o) => [o.id, o.remaining]),
    mp && [mp.contracts.map((c) => [c.id, c.status, c.title]), mp.bpcs.map((b) => [b.id, b.runsRemaining]), ui.mp.nameMenuId, mp.guest, mp.giftsFromMs, mp.mustAccept],
  ]);
}

// ---- What the buttons do ----

const clicks = (root: HTMLElement, selector: string, run: (data: DOMStringMap) => void) =>
  root.querySelectorAll<HTMLButtonElement>(selector).forEach((b) => b.addEventListener('click', () => run(b.dataset)));

/** Puts new content in a part of the screen, and keeps what the player typed, chose and scrolled to. */
function redrawn(el: HTMLElement, html: string, bind: () => void): void {
  const refocus = keepFocus(el);
  const restoreInputs = keepInputs(el);
  const scrolled = el.querySelector('.vw-yard-sheet-body')?.scrollTop ?? 0;
  el.innerHTML = html;
  const sheet = el.querySelector('.vw-yard-sheet-body');
  if (sheet) sheet.scrollTop = scrolled;
  bindFolds(el);
  bind();
  refocus();
  restoreInputs();
}

/** The tabs, with the one that is open or that the open page is behind. */
export function drawTabs(el: HTMLElement, snap: SimStateSnapshot, place: StationPlace, page: StationPage, on: StationActs, fitting?: FittingState): void {
  const current = pageAbove(page, place, fitting) ?? page;
  const html = stationTabs(snap, place)
    .map((t) => `<button type="button" class="vw-station-tab ${t.tab === current ? 'active' : ''}" data-station-tab="${t.tab}" ${t.tab === current ? 'aria-current="page"' : ''}>${icon(t.icon, 'md')}<span>${t.name}${t.badge ? `<em${t.badge === '•' ? ' class="is-dot" aria-label="Needs a look"' : ''}>${t.badge === '•' ? '' : t.badge}</em>` : ''}</span></button>`)
    .join('');
  if (el.dataset.html === html) return; // so that a tap is never lost to a redraw
  el.dataset.html = html;
  el.innerHTML = html;
  clicks(el, '[data-station-tab]', (d) => on.openPage(d.stationTab as StationPage));
}

export function drawPage(el: HTMLElement, page: StationPage, snap: SimStateSnapshot, place: StationPlace, ui: StationUi, on: StationActs): void {
  if (page === 'fitting') settleTrial(asIfFlying(snap, ui.fitting.shipId).player, ui.fitting);
  redrawn(el, renderStationPageHtml(page, snap, place, ui), () => bindPage(el, page, snap, place, ui, on));
}

function bindPage(el: HTMLElement, page: StationPage, snap: SimStateSnapshot, place: StationPlace, ui: StationUi, on: StationActs): void {
  const act = (cmd: SimCommand | MultiplayerCommand) => {
    on.dispatch(cmd);
    on.redraw();
  };
  const send = (cmd: SimCommand | MultiplayerCommand) => {
    on.dispatch(cmd);
    on.stale();
  };
  const toggle = (key: string) => {
    ui.state.open = ui.state.open === key ? null : key;
    on.redraw();
  };
  clicks(el, '[data-station-page]', (d) => {
    ui.fitting.shipId = undefined;
    on.openPage(d.stationPage as StationPage);
  });
  switch (page) {
    case 'ship':
      clicks(el, '#btn-service', () => {
        on.dispatch({ type: 'REPAIR_HULL' });
        act({ type: 'REFUEL' });
      });
      clicks(el, '#btn-repair', () => act({ type: 'REPAIR_HULL' }));
      clicks(el, '#btn-refuel', () => act({ type: 'REFUEL' }));
      break;
    case 'deck':
      bindDeckEvents(el, on.dispatch, (shipId) => {
        ui.fitting.shipId = shipId === snap.player.shipId ? undefined : shipId;
        on.openPage('fitting');
      }, on.openCrew);
      break;
    case 'market':
      clicks(el, '#btn-sell-all', () => {
        sellEverything(on.getSnap()).commands.forEach(on.dispatch);
        on.redraw();
      });
      bindMarketTabEvents(el, ui.move, on.getSnap, on.dispatch, on.redraw, ui.state);
      bindMpStationEvents(el, snap, send);
      break;
    case 'contracts':
      on.bindNames(el);
      bindHaulEvents(el, ui.haul, on.getSnap, on.dispatch, on.redraw, on.showOnMap);
      bindMpStationEvents(el, snap, send);
      break;
    case 'tuning':
      bindTuningEvents(el, act);
      break;
    case 'fitting':
      bindShip(el, asIfFlying(snap, ui.fitting.shipId), ui, on);
      break;
    case 'shipyard':
      clicks(el, '[data-yard-row]', (d) => toggle(d.yardRow!));
      bindYardEvents(el, act);
      bindHangarEvents(el, snap.player, act, on.make);
      bindFleetCommissionEvents(
        el,
        snap,
        ui.empire,
        (cmd) => {
          on.dispatch(cmd);
          on.buzz();
        },
        on.redraw,
        on.openEmpire,
      );
      break;
    case 'drydock':
      bindYardEvents(el, act);
      break;
    case 'workshop':
      bindWorkshopEvents(el, ui.workshop, on.dispatch, on.redraw);
      bindAmountEvents(el, ui.move, (id) => getStationChoice(on.getSnap(), id as ResourceId, place.hasMarket), on.dispatch, on.redraw);
      break;
    case 'insurance':
      clicks(el, '[data-ins-open]', (d) => toggle(`ins:${d.insOpen}`));
      clicks(el, '[data-ins-id]', (d) => {
        ui.state.open = null;
        act({ type: 'BUY_INSURANCE', tierId: d.insId as InsuranceTierId });
      });
      break;
  }
}

/** The slots of the ship, and the parts for the one that is picked. */
function bindShip(el: HTMLElement, snap: SimStateSnapshot, ui: StationUi, on: StationActs): void {
  bindFittingEvents(el, snap, ui.fitting, {
    dispatch: on.dispatch,
    make: on.make,
    change: (what) => {
      const small = window.matchMedia('(max-width: 900px) and (min-height: 501px)').matches;
      // On a phone the parts cover the ship, so they make way once one is chosen.
      if (small && what === 'parts') ui.fitting.picked = null;
      on.redraw();
      if (what === 'picked') {
        const parts = el.querySelector('.vw-yard-sheet-body');
        if (parts) parts.scrollTop = 0;
        const slot = el.querySelector<HTMLElement>('.vw-yard-slot.active');
        if (!small) el.querySelector('.vw-yard-sheet')?.scrollIntoView({ block: 'nearest' });
        else if (slot) el.scrollTop += slot.getBoundingClientRect().top - el.getBoundingClientRect().top - 12;
      } else if (small && what === 'parts') el.querySelector(ui.fitting.trial ? '[data-testid="trial"]' : '[data-testid="ship-slots"]')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    },
  });
}
