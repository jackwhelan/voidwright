import { isMade, RESOURCES } from '../sim-core/catalog';
import { goodsVolume, priceSale } from '../sim-core/exchange';
import { researchEffect } from '../sim-core/research';
import { RULES } from '../sim-core/rules';
import type { ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';

/** The row whose amount is being chosen, and the amount as typed. It stays the same from row to row. */
export interface AmountState {
  open: string | null;
  amount: string;
}

export const newAmountState = (): AmountState => ({ open: null, amount: '1' });

/** One thing that can be done with the chosen amount. */
export interface AmountAction {
  id: string;
  most: number;
  label: (n: number) => string;
  command: (units: number) => SimCommand;
}

export interface AmountChoice {
  /** What is moved, for screen readers. */
  name: string;
  actions: AmountAction[];
  note: string;
}

const parseAmount = (text: string) => (/^\d+$/.test(text.trim()) ? Number(text) : 0);
const allowed = (a: AmountAction, n: number) => n >= 1 && n <= a.most;

export function amountButtonHtml(key: string, state: AmountState): string {
  const open = state.open === key;
  return `<button type="button" class="vw-btn vw-btn-xs ${open ? 'vw-btn-accent' : 'vw-btn-ghost'}" data-amount-open="${key}" aria-expanded="${open}">Amount</button>`;
}

/** The field and its buttons, if this row is open. `place` tells apart copies of a row that are on the page at once. */
export function amountChooserHtml(key: string, choice: AmountChoice, state: AmountState, place: string): string {
  if (state.open !== key) return '';
  const n = parseAmount(state.amount);
  const step = (by: number) => `<button type="button" class="vw-btn vw-btn-ghost" data-amount-step="${by}" aria-label="${Math.abs(by)} ${by < 0 ? 'fewer' : 'more'}">${by < 0 ? '−' : '+'}${Math.abs(by)}</button>`;
  return `<div class="vw-amount" data-amount-panel="${key}">
      <div class="vw-amount-field">
        ${step(-10)}${step(-1)}
        <input id="amount-${place}" class="vw-input" type="text" inputmode="numeric" maxlength="6" autocomplete="off" value="${escapeHtml(state.amount)}" aria-label="How many ${escapeHtml(choice.name)}" />
        ${step(1)}${step(10)}
      </div>
      <div class="vw-amount-go">${choice.actions
        .map((a) => `<button type="button" class="vw-btn ${a.id.startsWith('sell') ? 'vw-btn-amber' : 'vw-btn-accent'}" data-amount-go="${a.id}" ${allowed(a, n) ? '' : 'disabled'}>${escapeHtml(a.label(n))}</button>`)
        .join('')}</div>
      <div class="vw-mono-dim">${choice.note}</div>
    </div>`;
}

export function bindAmountEvents(
  container: HTMLElement,
  state: AmountState,
  getChoice: (key: string) => AmountChoice | null,
  dispatch: (cmd: SimCommand) => void,
  rerender: () => void,
): void {
  const each = (root: HTMLElement, selector: string, run: (b: HTMLButtonElement) => void) =>
    root.querySelectorAll<HTMLButtonElement>(selector).forEach((b) => b.addEventListener('click', () => run(b)));
  each(container, '[data-amount-open]', (b) => {
    const key = b.dataset.amountOpen!;
    state.open = state.open === key ? null : key;
    rerender();
  });
  container.querySelectorAll<HTMLElement>('[data-amount-panel]').forEach((panel) => {
    const actions = () => getChoice(panel.dataset.amountPanel!)?.actions ?? [];
    const input = panel.querySelector<HTMLInputElement>('input')!;
    // Changed in place: drawing the panel anew would close the phone's keyboard.
    const show = () => {
      const n = parseAmount(state.amount);
      const now = actions();
      panel.querySelectorAll<HTMLButtonElement>('[data-amount-go]').forEach((b) => {
        const a = now.find((x) => x.id === b.dataset.amountGo);
        if (a) b.textContent = a.label(n);
        b.disabled = !a || !allowed(a, n);
      });
    };
    // A text field, because a number field loses the cursor's place when the panel is drawn anew.
    // Not on focus: the field gets that back while someone types, when that happens.
    input.addEventListener('click', () => input.select());
    input.addEventListener('input', () => {
      state.amount = input.value;
      show();
    });
    each(panel, '[data-amount-step]', (b) => {
      const most = Math.max(1, ...actions().map((a) => a.most));
      state.amount = input.value = String(Math.min(most, Math.max(1, parseAmount(state.amount) + Number(b.dataset.amountStep))));
      show();
    });
    each(panel, '[data-amount-go]', (b) => {
      const n = parseAmount(state.amount);
      const a = actions().find((x) => x.id === b.dataset.amountGo);
      if (!a || !allowed(a, n)) return;
      dispatch(a.command(n));
      rerender();
    });
  });
}

export const warehouseSize = (snap: SimStateSnapshot) => RULES.market.warehouseCapacity * researchEffect(snap.unlockedResearch, 'warehouse');

/** How much of a good there is in the hold and in the warehouse here, and how much of it can move across. */
function getMovable(snap: SimStateSnapshot, id: ResourceId) {
  const volume = RESOURCES[id].volumePerUnit;
  const goods = snap.warehouses[snap.currentSystemId];
  const hold = snap.player.cargo[id] ?? 0;
  const stored = goods?.[id] ?? 0;
  const fits = (free: number, slack: number) => Math.max(0, Math.floor((free + slack) / volume));
  return {
    hold,
    stored,
    store: Math.min(hold, fits(warehouseSize(snap) - goodsVolume(goods), 1e-9)),
    load: Math.min(stored, fits(snap.stats.cargoCapacity - snap.cargoUsed, 1e-6)),
  };
}

/** What can be done with an amount of a good at a station. Without a market it can only be loaded. */
export function getStationChoice(snap: SimStateSnapshot, resourceId: ResourceId, hasMarket: boolean): AmountChoice {
  const can = getMovable(snap, resourceId);
  const multiplier = snap.activeMarketPrices[resourceId]?.multiplier ?? 1;
  const sell = (id: string, verb: string, from: 'hold' | 'warehouse', have: number): AmountAction => {
    const most = priceSale(resourceId, multiplier, have, snap.exchangeAllowance).sold;
    return {
      id,
      most,
      label: (n) => (n < 1 ? verb : n > most ? `${verb} ${n}` : `${verb} ${n} (~${priceSale(resourceId, multiplier, n, snap.exchangeAllowance).credits.toLocaleString()} cr)`),
      command: (units) => ({ type: 'SELL_CARGO', resourceId, from, units }),
    };
  };
  const plain = (verb: string) => (n: number) => (n < 1 ? verb : `${verb} ${n}`);
  const actions: AmountAction[] = [];
  const sold = hasMarket && !isMade(RESOURCES[resourceId]);
  if (sold && can.hold > 0) actions.push(sell('sell', 'Sell', 'hold', can.hold));
  if (sold && can.stored > 0) actions.push(sell('sell-stored', 'Sell stored', 'warehouse', can.stored));
  if (hasMarket && can.hold > 0) actions.push({ id: 'store', most: can.store, label: plain('Store'), command: (units) => ({ type: 'DEPOSIT_GOODS', resourceId, units }) });
  if (can.stored > 0) actions.push({ id: 'load', most: can.load, label: plain('Load'), command: (units) => ({ type: 'WITHDRAW_GOODS', resourceId, units }) });
  const limits = actions.filter((a) => a.most > 0).map((a) => `${a.label(0).toLowerCase()} ${a.most}`);
  const note = [
    limits.length > 0 && `At most: ${limits.join(', ')}.`,
    actions.some((a) => a.id.startsWith('sell') && a.most === 0) && 'The exchange has bought all it can from you for now.',
    hasMarket && can.hold > 0 && can.store === 0 && 'Your warehouse here is full.',
    can.stored > 0 && can.load === 0 && 'Your hold is full.',
  ].filter(Boolean).join(' ');
  return { name: RESOURCES[resourceId].name, actions, note };
}

/** The buttons that move a good between hold and warehouse, and the one to choose an amount. */
export function moveButtonsHtml(snap: SimStateSnapshot, id: ResourceId, state: AmountState, hasMarket = true): string {
  const can = getMovable(snap, id);
  const all = (verb: string, attr: string, have: number, most: number) =>
    have > 0
      ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" ${attr}="${id}" ${most > 0 ? '' : 'disabled'}>${verb} ${most > 0 && most < have ? `${most} of ${have}` : 'all'}</button>`
      : '';
  if (getStationChoice(snap, id, hasMarket).actions.length === 0) return '';
  return `${hasMarket ? all('Store', 'data-store-res', can.hold, can.store) : ''}${all('Load', 'data-take-res', can.stored, can.load)}${amountButtonHtml(id, state)}`;
}

export function moveChooserHtml(snap: SimStateSnapshot, id: ResourceId, state: AmountState, place: string, hasMarket = true): string {
  return state.open === id ? amountChooserHtml(id, getStationChoice(snap, id, hasMarket), state, place) : '';
}

export function bindMoveEvents(
  container: HTMLElement,
  state: AmountState,
  hasMarket: boolean,
  getSnap: () => SimStateSnapshot,
  dispatch: (cmd: SimCommand) => void,
  rerender: () => void,
): void {
  const on = (selector: string, run: (data: DOMStringMap) => SimCommand) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((b) =>
      b.addEventListener('click', () => {
        dispatch(run(b.dataset));
        rerender();
      }),
    );
  on('[data-store-res]', (d) => ({ type: 'DEPOSIT_GOODS', resourceId: d.storeRes as ResourceId }));
  on('[data-take-res]', (d) => ({ type: 'WITHDRAW_GOODS', resourceId: d.takeRes as ResourceId }));
  bindAmountEvents(container, state, (key) => getStationChoice(getSnap(), key as ResourceId, hasMarket), dispatch, rerender);
}
