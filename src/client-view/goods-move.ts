import { RESOURCES } from '../sim-core/catalog';
import { goodsVolume } from '../sim-core/exchange';
import { haulGoods } from '../sim-core/hauls';
import { roomFor } from '../sim-core/buildings';
import { isPort, portId } from '../sim-core/ports';
import { projectWorks } from '../sim-core/projects';
import { researchEffect } from '../sim-core/research';
import { RULES } from '../sim-core/rules';
import type { MultiplayerCommand, OutpostState, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { fromColony, MOST_UNITS, netPrice, offersFor, pilotPrice, planPurchase, planSale, stationPrice } from './exchange-plan';

/** The row that is open, what to do with it, and the amount as typed. Null until the player picks one. */
export interface AmountState {
  open: string | null;
  action: string | null;
  amount: string | null;
  /** The price as typed, where the player names one. */
  price?: string | null;
}

export const newAmountState = (): AmountState => ({ open: null, action: null, amount: null, price: null });

/** One thing that can be done with an amount of a good. */
export interface AmountAction {
  id: string;
  name: string;
  most: number;
  /** What the amount starts at. */
  start: number;
  /** What it costs or earns, such as "for 9 cr". */
  worth?: (n: number, price: number) => string;
  /** Why nothing can be done now, or something worth knowing. */
  note?: string;
  /** What the button says, if not the name. */
  go?: string;
  /** The action whose tab this one is under, as another way to do it. */
  under?: string;
  /** What to call this way, next to the others under the same tab. */
  way?: string;
  /** The player names a price for each unit, which starts at this. */
  ask?: number;
  /** The most units at a price, where that depends on it. */
  mostAt?: (price: number) => number;
  /** Shown below the button. */
  more?: string;
  commands: (units: number, price?: number) => (SimCommand | MultiplayerCommand)[];
}

export interface AmountChoice {
  /** What is moved, for screen readers. */
  name: string;
  actions: AmountAction[];
}

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;
const parseAmount = (text: string) => (/^\d+$/.test(text.trim()) ? Number(text) : 0);
/** The server takes no higher price. */
const MAX_PRICE = 1e9;
const priceOf = (a: AmountAction, state: AmountState) => (a.ask === undefined ? 0 : Math.min(MAX_PRICE, parseAmount(state.price ?? String(a.ask))));
const mostOf = (a: AmountAction, price: number) => (a.mostAt && price > 0 ? a.mostAt(price) : a.most);
const allowed = (a: AmountAction, n: number, price: number) => n >= 1 && n <= mostOf(a, price) && (a.ask === undefined || price >= 1);
const goLabel = (a: AmountAction, n: number, price: number) => [a.go ?? a.name, n >= 1 && n.toLocaleString(), allowed(a, n, price) && a.worth?.(n, price)].filter(Boolean).join(' ');
const picked = (choice: AmountChoice, state: AmountState) =>
  choice.actions.find((a) => a.id === state.action) ?? choice.actions.find((a) => a.most > 0) ?? choice.actions[0];
const textOf = (a: AmountAction, state: AmountState) => state.amount ?? String(Math.max(1, Math.min(a.most, a.start)));

/** The attributes that make a button open and close a row. */
export const amountOpener = (key: string, state: AmountState) => `data-amount-open="${key}" aria-expanded="${state.open === key}"`;

/** What an open row shows: what to do, how many, and one button that does it. */
export function amountChooserHtml(key: string, choice: AmountChoice, state: AmountState): string {
  if (state.open !== key) return '';
  const a = picked(choice, state);
  if (!a) return '<div class="vw-mono-dim">You have none, and the exchange does not sell it.</div>';
  const text = textOf(a, state);
  const n = parseAmount(text);
  const price = priceOf(a, state);
  const most = Math.max(Math.min(1, a.most), mostOf(a, price));
  const button = (x: AmountAction, on: boolean, name: string) =>
    `<button type="button" class="vw-btn ${on ? 'vw-btn-accent' : 'vw-btn-ghost'}" data-amount-action="${x.id}" aria-pressed="${on}">${name}</button>`;
  const top = a.under ?? a.id;
  const tabs = choice.actions.filter((x) => !x.under).map((x) => button(x, x.id === top, x.name));
  const ways = choice.actions.filter((x) => x.way && (x.under ?? x.id) === top);
  const how = `How many ${escapeHtml(choice.name)}`;
  return `<div class="vw-amount" data-amount-panel="${key}">
      ${tabs.length > 1 ? `<div class="vw-amount-tabs">${tabs.join('')}</div>` : ''}
      ${ways.length > 1 ? `<div class="vw-amount-ways">${ways.map((x) => button(x, x === a, x.way!)).join('')}</div>` : ''}
      ${a.ask !== undefined && most > 0 ? `<label class="vw-amount-price">Credits for each<input id="price-field" class="vw-input" type="text" inputmode="numeric" maxlength="9" autocomplete="off" value="${escapeHtml(state.price ?? String(a.ask))}" /></label>` : ''}
      ${
        most > 0
          ? `<div class="vw-amount-field">
        <input class="vw-amount-slider" type="range" min="1" max="${most}" step="1" value="${Math.min(most, Math.max(1, n))}" aria-label="${how}" ${most === 1 ? 'disabled' : ''} />
        <span class="vw-mono-dim" data-amount-most>${most.toLocaleString()}</span>
        <input id="amount-field" class="vw-input" type="text" inputmode="numeric" maxlength="6" autocomplete="off" value="${escapeHtml(text)}" aria-label="${how}" />
      </div>
      <button type="button" class="vw-btn vw-amount-go ${top === 'sell' ? 'vw-btn-amber' : 'vw-btn-accent'}" data-amount-go="${a.id}" ${allowed(a, n, price) ? '' : 'disabled'}>${goLabel(a, n, price)}</button>`
          : ''
      }
      ${a.note ? `<div class="vw-mono-dim">${a.note}</div>` : ''}
      ${a.more ?? ''}
    </div>`;
}

export function bindAmountEvents(
  container: HTMLElement,
  state: AmountState,
  getChoice: (key: string) => AmountChoice | null,
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
  rerender: () => void,
): void {
  const each = (selector: string, run: (b: HTMLButtonElement) => void) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((b) => b.addEventListener('click', () => run(b)));
  each('[data-amount-open]', (b) => {
    const key = b.dataset.amountOpen!;
    Object.assign(state, newAmountState(), { open: state.open === key ? null : key });
    rerender();
  });
  each('[data-amount-action]', (b) => {
    Object.assign(state, { action: b.dataset.amountAction, amount: null, price: null });
    rerender();
  });
  const panel = container.querySelector<HTMLElement>('[data-amount-panel]');
  const field = panel?.querySelector<HTMLInputElement>('#amount-field');
  const slider = panel?.querySelector<HTMLInputElement>('.vw-amount-slider');
  const go = panel?.querySelector<HTMLButtonElement>('[data-amount-go]');
  if (!panel || !field || !slider || !go) return;
  const action = () => getChoice(panel.dataset.amountPanel!)?.actions.find((x) => x.id === go.dataset.amountGo);
  // Changed in place: drawing the panel anew would close the phone's keyboard and drop the slider.
  const show = () => {
    const a = action();
    const n = parseAmount(field.value);
    const price = a ? priceOf(a, state) : 0;
    if (a?.mostAt) {
      const most = Math.max(1, mostOf(a, price));
      slider.max = String(most);
      panel.querySelector('[data-amount-most]')!.textContent = most.toLocaleString();
    }
    if (a) go.textContent = goLabel(a, n, price);
    go.disabled = !a || !allowed(a, n, price);
  };
  const priceField = panel.querySelector<HTMLInputElement>('#price-field');
  priceField?.addEventListener('click', () => priceField.select());
  priceField?.addEventListener('input', () => {
    state.price = priceField.value;
    show();
  });
  // A text field, because a number field loses the cursor's place when the panel is drawn anew.
  // Not on focus: the field gets that back while someone types, when that happens.
  field.addEventListener('click', () => field.select());
  field.addEventListener('input', () => {
    state.amount = field.value;
    slider.value = String(parseAmount(field.value));
    show();
  });
  slider.addEventListener('input', () => {
    state.amount = field.value = slider.value;
    show();
  });
  go.addEventListener('click', () => {
    const a = action();
    const n = parseAmount(field.value);
    const price = a ? priceOf(a, state) : 0;
    if (!a || !allowed(a, n, price)) return;
    state.amount = null;
    field.value = field.defaultValue; // or the amount just used would come back in the new panel
    a.commands(n, price).forEach(dispatch);
    rerender();
  });
}

export const warehouseSize = (snap: SimStateSnapshot) => RULES.market.warehouseCapacity * researchEffect(snap.unlockedResearch, 'warehouse')
  + snap.outposts.reduce((sum, o) => sum + (o.systemId === snap.currentSystemId ? projectWorks(o).warehouse ?? 0 : 0), 0);

/** How many more of a good fit in the hold. */
export const holdFits = (snap: SimStateSnapshot, id: ResourceId) =>
  Math.max(0, Math.floor((snap.stats.cargoCapacity - snap.cargoUsed + 1e-6) / RESOURCES[id].volumePerUnit));

/** The most units, up to `limit`, that cost no more than `credits`. */
export function mostAffordable(limit: number, credits: number, cost: (n: number) => number): number {
  let lo = 0;
  let hi = limit;
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2);
    if (cost(mid) <= credits) lo = mid;
    else hi = mid - 1;
  }
  return lo;
}

const M = RULES.market;
const percent = (share: number) => `${Math.round(share * 100)}%`;
/** Cheap goods trade for less than a credit or two, where the part behind the point matters. */
export const each = (n: number) => (n < 10 ? String(Math.round(n * 10) / 10) : Math.round(n).toLocaleString());

/** Who buys or sells a good, with the station among them, best price first. */
function tradersHtml(snap: SimStateSnapshot, side: 'sell' | 'buy', id: ResourceId): string {
  const station = stationPrice(snap, side, id);
  const list = offersFor(snap, side, id).map((o) => ({
    price: netPrice(snap, side, o),
    who: escapeHtml(o.owner),
    sub: `${fromColony(o) ? 'Colony' : 'Pilot'} in ${escapeHtml(o.systemName)}, ${side === 'sell' ? 'wants' : 'has'} ${o.units.toLocaleString()}${o.delivery > 0 ? `. Delivery is ${each(o.delivery)} cr each` : ''}`,
  }));
  if (station !== null) list.push({ price: station, who: 'This station', sub: side === 'sell' ? 'Pays a little less for each one you sell' : 'Asks a little more for each one you buy' });
  list.sort((a, b) => (side === 'sell' ? b.price - a.price : a.price - b.price));
  if (list.length === 0) return '';
  return `<div class="vw-traders" data-testid="traders"><h4>${side === 'sell' ? 'Who buys' : 'Who sells'}, after fees and delivery</h4>${list
    .map((t) => `<div><span><strong>${t.who}</strong><small>${t.sub}</small></span><b>${each(t.price)} cr</b></div>`)
    .join('')}</div>`;
}

/** What a good usually goes for, to start from when a player names a price. */
const guidePrice = (snap: SimStateSnapshot, id: ResourceId) => Math.max(1, Math.round(pilotPrice(snap, id)?.price ?? RESOURCES[id].basePrice));

function guideNote(snap: SimStateSnapshot, id: ResourceId): string {
  const past = pilotPrice(snap, id);
  return past
    ? `Pilots paid each other ${each(past.price)} cr on average this week, for ${past.units.toLocaleString()} in all.`
    : `It is worth about ${each(RESOURCES[id].basePrice)} cr.`;
}

function sellActions(snap: SimStateSnapshot, resourceId: ResourceId, hold: number, stored: number): AmountAction[] {
  if (hold + stored === 0) return [];
  const all = planSale(snap, resourceId, hold + stored);
  const jobs = Math.min(hold, haulGoods(snap)[resourceId] ?? 0);
  const forJobs = jobs > 0 ? `${jobs.toLocaleString()} in your hold ${jobs === 1 ? 'is' : 'are'} for a haul job. ` : '';
  const start = hold - jobs || stored || hold;
  const nobody = offersFor(snap, 'sell', resourceId).length === 0 && stationPrice(snap, 'sell', resourceId) === null;
  return [
    {
      id: 'sell',
      name: 'Sell',
      way: 'Sell now',
      most: all.units,
      start,
      worth: (n) => `for about ${cr(planSale(snap, resourceId, n).credits)}`,
      note:
        all.units === 0
          ? nobody ? 'Nobody wants this right now. Name your price, and wait for a buyer.' : 'You have sold all you can for now. Name your price, and other pilots can still buy.'
          : forJobs + (hold > 0 && stored > 0 ? 'Your hold is sold first, then your warehouse.' : ''),
      more: tradersHtml(snap, 'sell', resourceId),
      commands: (n) => planSale(snap, resourceId, n).commands,
    },
    {
      id: 'ask',
      name: 'Sell',
      under: 'sell',
      way: 'Name your price',
      go: 'Offer',
      most: Math.min(MOST_UNITS, hold + stored),
      start,
      ask: guidePrice(snap, resourceId),
      worth: (_, price) => `at ${cr(price)} each`,
      note: `${forJobs}${guideNote(snap, resourceId)} Your offer waits up to ${M.orderDays} days, and pilots and colonies everywhere can take it. Making it costs ${percent(M.listingFeeShare)}, and ${percent(M.saleFeeShare)} more is taken when it sells.`,
      commands: (quantity, price = 1) => [{ type: 'PLACE_MARKET_ORDER', side: 'sell', resourceId, price, quantity }],
    },
  ];
}

function buyActions(snap: SimStateSnapshot, resourceId: ResourceId, fits: number): AmountAction[] {
  const offered = offersFor(snap, 'buy', resourceId).reduce((n, o) => n + o.units, 0);
  const station = stationPrice(snap, 'buy', resourceId) !== null;
  const plan = (n: number) => planPurchase(snap, resourceId, n, fits);
  const { credits } = snap.player;
  const most = mostAffordable(plan(offered + fits).units, credits, (n) => plan(n).credits);
  const guide = guidePrice(snap, resourceId);
  const mostAt = (price: number) => {
    const n = Math.min(MOST_UNITS, Math.floor(credits / (price * (1 + M.listingFeeShare))));
    return n > 0 && n * price + Math.ceil(n * price * M.listingFeeShare - 1e-9) > credits ? n - 1 : n; // the fee is rounded up
  };
  return [
    {
      id: 'buy',
      name: 'Buy',
      way: 'Buy now',
      most,
      start: 1,
      worth: (n) => `for ${cr(plan(n).credits)}`,
      note:
        most > 0
          ? offered > 0 && plan(1).offered > 0 ? 'What others sell goes to your warehouse here.' : ''
          : offered === 0 && !station ? 'Nobody sells this right now. Name your price, and wait for a seller.' : station && fits === 0 && offered === 0 ? 'Your hold is full.' : 'You need more credits.',
      more: tradersHtml(snap, 'buy', resourceId),
      commands: (n) => plan(n).commands,
    },
    {
      id: 'bid',
      name: 'Buy',
      under: 'buy',
      way: 'Name your price',
      go: 'Ask for',
      // At a price of 1, so that someone with few credits can still name a lower price.
      most: mostAt(1),
      mostAt,
      start: Math.max(1, Math.min(10, mostAt(guide))),
      ask: guide,
      worth: (_, price) => `at ${cr(price)} each`,
      note:
        mostAt(1) > 0
          ? `${guideNote(snap, resourceId)} The credits are set aside for up to ${M.orderDays} days, and the goods come to your warehouse here. Asking costs ${percent(M.listingFeeShare)}.`
          : 'You need more credits.',
      commands: (quantity, price = 1) => [{ type: 'PLACE_MARKET_ORDER', side: 'buy', resourceId, price, quantity }],
    },
  ];
}

/** The colony around a pilot who has landed at their own spaceport. */
export const cityHere = (snap: SimStateSnapshot): OutpostState | undefined => {
  const id = snap.player.dockedStationId;
  return isPort(id) ? snap.outposts.find((o) => o.port && o.hex !== undefined && portId(o.planetId, o.hex) === id) : undefined;
};

/** Moving a good between the pilot's own city and their warehouse there. The key of its row is the good's with this before it. */
export const CITY_KEY = 'city:';
function getCityChoice(snap: SimStateSnapshot, resourceId: ResourceId): AmountChoice | null {
  const op = cityHere(snap);
  if (!op) return null;
  const res = RESOURCES[resourceId];
  const goods = snap.warehouses[snap.currentSystemId];
  const stored = goods?.[resourceId] ?? 0;
  const has = Math.floor(op.storage[resourceId] ?? 0);
  const fits = (room: number) => Math.max(0, Math.floor((room + 1e-9) / res.volumePerUnit));
  const out = Math.min(has, fits(warehouseSize(snap) - goodsVolume(goods)));
  const into = Math.min(stored, roomFor(op, resourceId, op.storageCapacity - goodsVolume(op.storage)));
  const actions: AmountAction[] = [];
  if (has > 0) actions.push({
    id: 'from-city', name: 'To your warehouse', go: 'Move', worth: () => 'to your warehouse', most: out, start: has, note: out === 0 ? 'Your warehouse here is full.' : 'From there you can sell it or load it.',
    commands: (units) => [{ type: 'MOVE_AT_PORT', resourceId, units, toCity: false }],
  });
  if (stored > 0) actions.push({
    id: 'to-city', name: 'To the city', go: 'Move', worth: () => 'to the city', most: into, start: stored, note: into === 0 ? 'The city has no room for more.' : '',
    commands: (units) => [{ type: 'MOVE_AT_PORT', resourceId, units, toCity: true }],
  });
  return { name: res.name, actions };
}

/** What can be done with the good of a row on the Trade page. */
export const getTradeChoice = (snap: SimStateSnapshot, key: string, hasMarket: boolean): AmountChoice | null =>
  key.startsWith(CITY_KEY) ? getCityChoice(snap, key.slice(CITY_KEY.length) as ResourceId) : getStationChoice(snap, key as ResourceId, hasMarket);

/** What can be done with a good at a station. Without a market it can only be loaded. */
export function getStationChoice(snap: SimStateSnapshot, resourceId: ResourceId, hasMarket: boolean): AmountChoice {
  const res = RESOURCES[resourceId];
  const goods = snap.warehouses[snap.currentSystemId];
  const hold = snap.player.cargo[resourceId] ?? 0;
  const stored = goods?.[resourceId] ?? 0;
  const fits = holdFits(snap, resourceId);
  const actions: AmountAction[] = hasMarket ? [...sellActions(snap, resourceId, hold, stored), ...buyActions(snap, resourceId, fits)] : [];

  if (hasMarket && hold > 0) {
    const most = Math.min(hold, Math.max(0, Math.floor((warehouseSize(snap) - goodsVolume(goods) + 1e-9) / res.volumePerUnit)));
    actions.push({
      id: 'store',
      name: 'Store',
      most,
      start: hold,
      note: most === 0 ? 'Your warehouse here is full.' : most < hold ? `Your warehouse has room for ${most} of your ${hold}.` : '',
      commands: (units) => [{ type: 'DEPOSIT_GOODS', resourceId, units }],
    });
  }
  if (stored > 0) {
    const most = Math.min(stored, fits);
    actions.push({
      id: 'load',
      name: 'Load',
      most,
      start: stored,
      note: most === 0 ? 'Your hold is full.' : most < stored ? `Your hold has room for ${most} of the ${stored} stored.` : '',
      commands: (units) => [{ type: 'WITHDRAW_GOODS', resourceId, units }],
    });
  }
  return { name: res.name, actions };
}
