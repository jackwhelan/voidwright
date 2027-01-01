import { FUEL_PRICE_PER_UNIT, HULL_LIST, HULLS, REPAIR_PRICE_PER_HP, RESOURCE_LIST } from '../sim-core/catalog';
import { FLEET_RESEARCH, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { exchangeBuys } from '../sim-core/rules';
import { flownShip } from '../sim-core/ships';
import type { InsuranceTierId, MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { bindDeckEvents, deckKey, deckStatus, isAboard, renderDeckHtml } from './deck-ui';
import { bindFleetCommissionEvents, type EmpireTab, type EmpireUiState, escapeHtml, renderFleetCommissionCardHtml } from './empire-ui';
import { bindFittingEvents, bindHangarEvents, type FittingState, renderFittingHtml, renderHangarHtml, settleTrial } from './fitting-ui';
import { keepFocus, keepInputs } from './forms';
import { type AmountState, bindAmountEvents, getStationChoice } from './goods-move';
import { bindHaulEvents, haulKey, haulStatus, type HaulUiState, renderHaulsHtml } from './haul-ui';
import { insuranceStatus, renderInsuranceHtml } from './insurance-ui';
import { bindMarketTabEvents, marketSub, renderMarketTabHtml, sellAllEstimate } from './market-ui';
import { bindMpStationEvents, type MpUiState, ordersStatus, ownContractsHtml, renderBountyBoardHtml, renderContractsTabHtml, renderOrdersTabHtml } from './mp-ui';
import { bindFolds, openRowHtml } from './open-row';
import { bindTuningEvents, renderTuningHtml } from './research-ui';
import { meterHtml, rowHtml, type Tone } from './ui-kit';
import { bindWorkshopEvents, renderWorkshopHtml, workshopKey, type WorkshopState, workshopStatus } from './workshop-ui';
import { bindYardEvents, renderYardHtml, yardKey, yardStatus } from './yard-ui';

/**
 * The station a ship is docked at: a home page with what is worth doing now, and a page for everything else.
 * Each page is drawn by one function, and `bindPage` says what its buttons do.
 */

export type StationTab = 'home' | 'market' | 'contracts' | 'fitting' | 'shipyard' | 'drydock' | 'workshop' | 'insurance' | 'orders' | 'deck';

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
  tab: StationTab;
  /** Room for the home and a page side by side. */
  wide: boolean;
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
  openPage: (tab: StationTab) => void;
  openEmpire: (tab: EmpireTab) => void;
  /** Goes to the workshop for a module or hull that no shop sells. */
  make: (gear: string) => void;
  showOnMap: (systemId: string) => void;
  bindNames: (root: HTMLElement) => void;
  buzz: () => void;
}

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;

// ---- Home ----

export interface StationPage {
  tab: Exclude<StationTab, 'home'>;
  icon: string;
  title: string;
  /** How it stands now, in one line. */
  status: string;
  end?: string;
  tone?: Tone;
}

function marketStatus(snap: SimStateSnapshot): string {
  const best = RESOURCE_LIST.filter((r) => exchangeBuys(r.id) > 0 && !r.keep)
    .map((r) => ({ r, pct: Math.round(((snap.activeMarketPrices[r.id]?.multiplier ?? 1) - 1) * 100), held: (snap.player.cargo[r.id] ?? 0) > 0 }))
    .sort((a, b) => Number(b.held) - Number(a.held) || b.pct - a.pct)[0];
  return best && best.pct >= 5 ? `${escapeHtml(best.r.name)} pays ${best.pct}% extra today` : marketSub(snap);
}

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

/** The pages there are here, in the order of the home page. */
export function stationPages(snap: SimStateSnapshot, place: StationPlace, ui: StationUi): StationPage[] {
  const pages: StationPage[] = [];
  const add = (on: unknown, page: () => StationPage) => on && pages.push(page());
  const station = !place.deck;
  const hauls = haulStatus(snap);
  const bounties = (snap.board?.jobs ?? []).filter((j) => j.kills < j.count).length;
  const fromPilots = (snap.multiplayer?.contracts ?? []).filter((c) => c.status === 'open' && c.issuerId !== snap.multiplayer!.playerId).length;
  const cover = insuranceStatus(snap);
  const yard = station ? yardStatus(snap) : null;
  add(place.deck || HULLS[snap.player.hullId]?.hangar, () => ({ tab: 'deck', icon: 'ui_people', title: 'Deck', status: deckStatus(snap) }));
  add(station && place.hasMarket, () => ({ tab: 'market', icon: 'ui_market', title: 'Market', status: marketStatus(snap) }));
  add(station, () => ({
    tab: 'contracts', icon: 'ui_jobs', title: 'Jobs', tone: hauls?.own ? 'good' : '',
    status: hauls?.text ?? (fromPilots > 0 ? `${fromPilots} ${fromPilots === 1 ? 'job' : 'jobs'} from other pilots` : bounties > 0 ? `${bounties} ${bounties === 1 ? 'bounty' : 'bounties'} left today` : 'Nothing more today'),
    end: hauls && hauls.count > 0 ? `<span class="vw-pill">${hauls.count} ${hauls.count === 1 ? 'job' : 'jobs'}</span>` : '',
  }));
  add(station && (place.hasMarket || place.hasShipyard), () => ({ tab: 'fitting', icon: 'ui_ship', title: 'Your ship', status: shipStatus(snap, ui.fitting) }));
  add(station && (place.hasShipyard || mooredHere(snap).length > 0), () => ({ tab: 'shipyard', icon: 'ui_shipyard', title: place.hasShipyard ? 'Shipyard' : 'Ships here', status: shipyardStatus(snap) }));
  add(yard, () => ({ tab: 'drydock', icon: 'ui_repair', title: 'Dry dock', status: yard! }));
  add(true, () => ({ tab: 'workshop', icon: 'ui_workshop', title: 'Workshop', status: workshopStatus(snap) }));
  add(station && snap.multiplayer, () => ({ tab: 'orders', icon: 'ui_people', title: 'Orders', status: ordersStatus(snap) }));
  add(station && place.hasMarket, () => ({ tab: 'insurance', icon: 'ui_shield', title: 'Insurance', status: cover.text, tone: cover.tone }));
  return pages;
}

/** The page to draw: one that exists here, and beside the home always one. */
export function pageToShow(pages: StationPage[], tab: StationTab, wide: boolean): StationPage | null {
  return pages.find((p) => p.tab === tab) ?? (wide ? pages[0] : null);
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

function actsHtml(snap: SimStateSnapshot): string {
  const { player: p, stats } = snap;
  const sale = sellAllEstimate(snap);
  const { fuel, hull } = services(snap);
  const hold = snap.cargoUsed > 0 ? 'Nothing it buys' : 'Your hold is empty';
  const saleNote = sale.units === 0 ? hold : sale.sold === 0 ? 'It can pay no more now' : sale.sold < sale.units ? `${sale.sold.toLocaleString()} of ${sale.units.toLocaleString()} units` : `${sale.units.toLocaleString()} ${sale.units === 1 ? 'unit' : 'units'}`;
  const tile = (id: string, title: string, s: Service, value: number, max: number, tone: Tone) => `
    <button type="button" id="${id}" class="vw-act" ${s.can ? '' : 'disabled'}>
      <strong>${title}</strong>${meterHtml(value, max, tone)}<small>${s.note}</small>${s.cost > 0 ? `<b>${cr(s.cost)}</b>` : ''}
    </button>`;
  const low = (value: number, max: number): Tone => (value / max < 0.25 ? 'bad' : value / max < 0.6 ? 'warn' : '');
  return `<div class="vw-acts">
    <button type="button" id="btn-sell-all" class="vw-act is-main" ${sale.sold > 0 ? '' : 'disabled'} title="Everything in your hold, except relics, research data and what you made">
      <strong>Sell everything</strong><small>${saleNote}</small>${sale.sold > 0 ? `<b>+${cr(sale.credits)}</b>` : ''}
    </button>
    ${tile('btn-refuel', 'Refuel', fuel, p.fuel, stats.maxFuel, low(p.fuel, stats.maxFuel))}
    ${tile('btn-repair', 'Repair', hull, p.hull, stats.maxHull, low(p.hull, stats.maxHull))}
  </div>`;
}

/** What this station lacks, in one line. */
function lacksHtml(snap: SimStateSnapshot, place: StationPlace): string {
  const lacks = place.deck ? [] : [!place.hasMarket && 'market', !place.hasShipyard && 'shipyard'].filter(Boolean);
  if (lacks.length === 0) return '';
  const own = snap.structures.some((s) => s.id === place.id);
  const so = place.hasMarket ? '' : ' You can’t trade, refuel or repair here.';
  return `<p class="vw-muted-note">This station has no ${lacks.join(' and no ')}.${so}${own ? ` Add ${lacks.length > 1 ? 'them' : 'one'} on the Empire screen.` : ''}</p>`;
}

export function renderStationHomeHtml(snap: SimStateSnapshot, place: StationPlace, pages: StationPage[], shown: StationTab | null): string {
  return `
    ${!place.deck && place.hasMarket ? actsHtml(snap) : ''}
    ${lacksHtml(snap, place)}
    <div class="vw-rows" data-testid="station-pages">${pages
      .map((p) => rowHtml({ icon: p.icon, title: p.title, sub: p.status, end: p.end, tone: p.tone, attrs: `data-station-page="${p.tab}" ${p.tab === shown ? 'aria-current="page"' : ''}` }))
      .join('')}</div>`;
}

/** The line under the station's name. */
export function stationSub(snap: SimStateSnapshot, place: StationPlace): string {
  const me = snap.multiplayer?.callsign;
  const owner = place.ownerCallsign && place.ownerCallsign !== me ? `${place.ownerCallsign}'s station. ` : '';
  if (isAboard(snap.player)) return 'You are aboard as a guest';
  return `${owner}${snap.player.dockedStationId ? `Docked in your ${HULLS[snap.player.hullId].name}` : 'You are at the controls'}${place.hasJumpRelay ? '. It has a jump relay' : ''}`;
}

// ---- Pages ----

/** Your jobs, those from here, bounties, and online those of other pilots. */
function jobsPage(snap: SimStateSnapshot, ui: StationUi): string {
  const { open } = ui.haul;
  const jobs =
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

const PAGES: Record<StationPage['tab'], (snap: SimStateSnapshot, place: StationPlace, ui: StationUi) => string> = {
  deck: (snap) => renderDeckHtml(snap),
  market: (snap, _, ui) => renderMarketTabHtml(snap, ui.move, ui.state.find),
  contracts: (snap, _, ui) => jobsPage(snap, ui),
  fitting: (snap, place, ui) => renderFittingHtml(snap, ui.fitting, place.hasMarket) + renderTuningHtml(snap, place.hasMarket),
  shipyard: shipyardPage,
  drydock: (snap) => renderYardHtml(snap),
  workshop: (snap, place, ui) => renderWorkshopHtml(snap, ui.workshop, place.hasMarket, ui.move),
  insurance: (snap, _, ui) => renderInsuranceHtml(snap, ui.state.open),
  orders: (snap) => renderOrdersTabHtml(snap),
};

export const renderStationPageHtml = (tab: StationPage['tab'], snap: SimStateSnapshot, place: StationPlace, ui: StationUi): string => PAGES[tab](snap, place, ui);

/** What makes the screen need drawing anew. The home names what goes on everywhere, so this covers every page. */
export function stationKey(snap: SimStateSnapshot, place: StationPlace, ui: StationUi): string {
  const { player: p, multiplayer: mp } = snap;
  return JSON.stringify([
    place, ui.tab, ui.wide, ui.state.open, ui.fitting, ui.haul.open,
    Math.floor(p.credits), p.cargo, p.shipId, p.ships, p.parts, p.builds, p.tuning, Math.floor(p.fuel), Math.floor(p.hull),
    p.insuranceTier, p.insuredFor, Math.ceil(p.claimWaitSec / 3600),
    snap.unlockedResearch, snap.fleetShips.length, snap.chartedSystemIds.size,
    ui.empire.fleetRole, ui.empire.fleetHomeId, ui.empire.fleetTargetId, ui.empire.fleetResource,
    snap.activeMarketPrices, snap.warehouses, Math.floor(snap.exchangeAllowance / 50), snap.allowanceMax,
    workshopKey(snap, ui.workshop), deckKey(snap), yardKey(snap), haulKey(snap, ui.haul),
    snap.board?.jobs.map((j) => [j.title, j.kills]),
    mp && [mp.marketOrders.map((o) => [o.id, o.remaining]), mp.contracts.map((c) => [c.id, c.status, c.title]), mp.bpcs.map((b) => [b.id, b.runsRemaining]), ui.mp.nameMenuId, mp.guest, mp.mustAccept],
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

export function drawHome(el: HTMLElement, snap: SimStateSnapshot, place: StationPlace, pages: StationPage[], shown: StationTab | null, on: StationActs): void {
  const act = (cmd: SimCommand) => () => {
    on.dispatch(cmd);
    on.redraw();
  };
  redrawn(el, renderStationHomeHtml(snap, place, pages, shown), () => {
    clicks(el, '[data-station-page]', (d) => on.openPage(d.stationPage as StationTab));
    clicks(el, '#btn-sell-all', act({ type: 'SELL_CARGO' }));
    clicks(el, '#btn-refuel', act({ type: 'REFUEL' }));
    clicks(el, '#btn-repair', act({ type: 'REPAIR_HULL' }));
  });
}

export function drawPage(el: HTMLElement, tab: StationPage['tab'], snap: SimStateSnapshot, place: StationPlace, ui: StationUi, on: StationActs): void {
  if (tab === 'fitting') settleTrial(snap.player, ui.fitting);
  redrawn(el, renderStationPageHtml(tab, snap, place, ui), () => bindPage(el, tab, snap, place, ui, on));
}

function bindPage(el: HTMLElement, tab: StationPage['tab'], snap: SimStateSnapshot, place: StationPlace, ui: StationUi, on: StationActs): void {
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
  clicks(el, '[data-station-page]', (d) => on.openPage(d.stationPage as StationTab));
  switch (tab) {
    case 'deck':
      bindDeckEvents(el, on.dispatch);
      break;
    case 'market':
      bindMarketTabEvents(el, ui.move, on.getSnap, on.dispatch, on.redraw, ui.state);
      break;
    case 'contracts':
      on.bindNames(el);
      bindHaulEvents(el, ui.haul, on.getSnap, on.dispatch, on.redraw, on.showOnMap);
      bindMpStationEvents(el, snap, send);
      break;
    case 'fitting':
      bindTuningEvents(el, act);
      bindShip(el, snap, ui, on);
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
    case 'orders':
      bindMpStationEvents(el, snap, send);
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
