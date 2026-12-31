import { isMade, RESOURCES } from '../sim-core/catalog';
import { goodsVolume, pricePurchase, priceSale } from '../sim-core/exchange';
import { projectWorks } from '../sim-core/projects';
import { researchEffect } from '../sim-core/research';
import { RULES } from '../sim-core/rules';
import type { MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';

/** The row that is open, what to do with it, and the amount as typed. Null until the player picks one. */
export interface AmountState {
  open: string | null;
  action: string | null;
  amount: string | null;
}

export const newAmountState = (): AmountState => ({ open: null, action: null, amount: null });

/** One thing that can be done with an amount of a good. */
export interface AmountAction {
  id: string;
  name: string;
  most: number;
  /** What the amount starts at. */
  start: number;
  /** What it costs or earns, such as "for 9 cr". */
  worth?: (n: number) => string;
  /** Why nothing can be done now, or something worth knowing. */
  note?: string;
  commands: (units: number) => (SimCommand | MultiplayerCommand)[];
}

export interface AmountChoice {
  /** What is moved, for screen readers. */
  name: string;
  actions: AmountAction[];
}

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;
const parseAmount = (text: string) => (/^\d+$/.test(text.trim()) ? Number(text) : 0);
const allowed = (a: AmountAction, n: number) => n >= 1 && n <= a.most;
const goLabel = (a: AmountAction, n: number) => [a.name, n >= 1 && n.toLocaleString(), allowed(a, n) && a.worth?.(n)].filter(Boolean).join(' ');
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
  const tabs = choice.actions.map(
    (x) => `<button type="button" class="vw-btn ${x === a ? 'vw-btn-accent' : 'vw-btn-ghost'}" data-amount-action="${x.id}" aria-pressed="${x === a}">${x.name}</button>`,
  );
  const how = `How many ${escapeHtml(choice.name)}`;
  return `<div class="vw-amount" data-amount-panel="${key}">
      ${tabs.length > 1 ? `<div class="vw-amount-tabs">${tabs.join('')}</div>` : ''}
      ${
        a.most > 0
          ? `<div class="vw-amount-field">
        <input class="vw-amount-slider" type="range" min="1" max="${a.most}" step="1" value="${Math.min(a.most, Math.max(1, n))}" aria-label="${how}" ${a.most === 1 ? 'disabled' : ''} />
        <span class="vw-mono-dim">${a.most.toLocaleString()}</span>
        <input id="amount-field" class="vw-input" type="text" inputmode="numeric" maxlength="6" autocomplete="off" value="${escapeHtml(text)}" aria-label="${how}" />
      </div>
      <button type="button" class="vw-btn vw-amount-go ${a.id === 'sell' ? 'vw-btn-amber' : 'vw-btn-accent'}" data-amount-go="${a.id}" ${allowed(a, n) ? '' : 'disabled'}>${goLabel(a, n)}</button>`
          : ''
      }
      ${a.note ? `<div class="vw-mono-dim">${a.note}</div>` : ''}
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
    Object.assign(state, { action: b.dataset.amountAction, amount: null });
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
    const n = parseAmount(state.amount ?? '');
    if (a) go.textContent = goLabel(a, n);
    go.disabled = !a || !allowed(a, n);
  };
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
    if (!a || !allowed(a, n)) return;
    state.amount = null;
    a.commands(n).forEach(dispatch);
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

/** What can be done with a good at a station. Without a market it can only be loaded. */
export function getStationChoice(snap: SimStateSnapshot, resourceId: ResourceId, hasMarket: boolean): AmountChoice {
  const res = RESOURCES[resourceId];
  const goods = snap.warehouses[snap.currentSystemId];
  const hold = snap.player.cargo[resourceId] ?? 0;
  const stored = goods?.[resourceId] ?? 0;
  const fits = holdFits(snap, resourceId);
  const multiplier = snap.activeMarketPrices[resourceId]?.multiplier ?? 1;
  const actions: AmountAction[] = [];

  if (hasMarket && !isMade(res) && hold + stored > 0) {
    const sale = (n: number) => priceSale(resourceId, multiplier, n, snap.exchangeAllowance);
    const most = sale(hold + stored).sold;
    actions.push({
      id: 'sell',
      name: 'Sell',
      most,
      start: hold || stored,
      worth: (n) => `for about ${cr(sale(n).credits)}`,
      note: most === 0 ? 'The exchange has bought all it can from you for now.' : hold > 0 && stored > 0 ? 'Your hold is sold first, then your warehouse.' : '',
      commands: (n) => [
        ...(hold > 0 ? [{ type: 'SELL_CARGO' as const, resourceId, from: 'hold' as const, units: Math.min(n, hold) }] : []),
        ...(n > hold ? [{ type: 'SELL_CARGO' as const, resourceId, from: 'warehouse' as const, units: n - hold }] : []),
      ],
    });
  }
  if (hasMarket && res.buyable) {
    const cost = (n: number) => pricePurchase(resourceId, multiplier, n).credits;
    const most = mostAffordable(fits, snap.player.credits, cost);
    actions.push({
      id: 'buy',
      name: 'Buy',
      most,
      start: 1,
      worth: (n) => `for ${cr(cost(n))}`,
      note: most > 0 ? '' : fits === 0 ? 'Your hold is full.' : 'You need more credits.',
      commands: (units) => [{ type: 'BUY_CARGO', resourceId, units }],
    });
  }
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
