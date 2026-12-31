import { RESOURCES } from '../sim-core/catalog';
import { goodsVolume } from '../sim-core/exchange';
import { researchEffect } from '../sim-core/research';
import { RULES } from '../sim-core/rules';
import type { ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';

/** The good whose amount is being chosen, and the amount as typed. It stays the same from good to good. */
export interface MoveState {
  resourceId: ResourceId | null;
  amount: string;
}

export const newMoveState = (): MoveState => ({ resourceId: null, amount: '1' });

export const warehouseSize = (snap: SimStateSnapshot) => RULES.market.warehouseCapacity * researchEffect(snap.unlockedResearch, 'warehouse');

/** How much of a good there is in the hold and in the warehouse here, and how much of it can move across. */
export function getMovable(snap: SimStateSnapshot, id: ResourceId) {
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

const parseAmount = (text: string) => (/^\d+$/.test(text.trim()) ? Number(text) : 0);

/** What the two buttons under the amount say, and whether they can be pressed. */
export function describeMove(snap: SimStateSnapshot, id: ResourceId, amount: string) {
  const can = getMovable(snap, id);
  const n = parseAmount(amount);
  const side = (verb: string, most: number) => ({ label: n > 0 ? `${verb} ${n}` : verb, ok: n >= 1 && n <= most, most });
  return { n, store: side('Store', can.store), load: side('Load', can.load) };
}

/**
 * The buttons that move a good between hold and warehouse. `place` tells apart the copies of a
 * row that are on the page at once. Without a market, goods can only be loaded.
 */
export function moveButtonsHtml(snap: SimStateSnapshot, id: ResourceId, state: MoveState, place: string, canStore = true): string {
  const can = getMovable(snap, id);
  const all = (verb: string, attr: string, have: number, most: number) =>
    have > 0
      ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" ${attr}="${id}" ${most > 0 ? '' : 'disabled'}>${verb} ${most > 0 && most < have ? `${most} of ${have}` : 'all'}</button>`
      : '';
  const open = state.resourceId === id;
  if (can.hold + can.stored === 0 || (!canStore && can.stored === 0)) return '';
  return `${canStore ? all('Store', 'data-store-res', can.hold, can.store) : ''}${all('Load', 'data-take-res', can.stored, can.load)}
    <button type="button" class="vw-btn vw-btn-xs ${open ? 'vw-btn-accent' : 'vw-btn-ghost'}" data-move-open="${id}" aria-expanded="${open}">Amount</button>
    ${open ? chooserHtml(snap, id, state, place, canStore) : ''}`;
}

function chooserHtml(snap: SimStateSnapshot, id: ResourceId, state: MoveState, place: string, canStore: boolean): string {
  const can = getMovable(snap, id);
  const move = describeMove(snap, id, state.amount);
  const step = (by: number) => `<button type="button" class="vw-btn vw-btn-ghost" data-move-step="${by}" aria-label="${Math.abs(by)} ${by < 0 ? 'fewer' : 'more'}">${by < 0 ? '−' : '+'}${Math.abs(by)}</button>`;
  const go = (kind: 'store' | 'load', have: number) =>
    have > 0
      ? `<button type="button" class="vw-btn vw-btn-accent" data-move-go="${kind}" ${move[kind].ok ? '' : 'disabled'}>${move[kind].label}</button>`
      : '';
  const limits = [
    canStore && can.hold > 0 && (can.store > 0 ? `You can store up to ${can.store}.` : 'Your warehouse here is full.'),
    can.stored > 0 && (can.load > 0 ? `You can load up to ${can.load}.` : 'Your hold is full.'),
  ].filter(Boolean).join(' ');
  return `<div class="vw-move" data-move-panel="${id}">
      <div class="vw-move-amount">
        ${step(-10)}${step(-1)}
        <input id="move-amount-${place}" class="vw-input" type="text" inputmode="numeric" maxlength="6" autocomplete="off" value="${escapeHtml(state.amount)}" aria-label="How many ${escapeHtml(RESOURCES[id].name)} to move" />
        ${step(1)}${step(10)}
      </div>
      <div class="vw-move-go">${canStore ? go('store', can.hold) : ''}${go('load', can.stored)}</div>
      <div class="vw-mono-dim">${limits}</div>
    </div>`;
}

export function bindMoveEvents(
  container: HTMLElement,
  state: MoveState,
  getSnap: () => SimStateSnapshot,
  dispatch: (cmd: SimCommand) => void,
  rerender: () => void,
): void {
  const move = (type: 'DEPOSIT_GOODS' | 'WITHDRAW_GOODS', resourceId: ResourceId, units?: number) => {
    dispatch(type === 'DEPOSIT_GOODS' ? { type, resourceId, units } : { type, resourceId, units });
    rerender();
  };
  const each = (root: HTMLElement, selector: string, run: (b: HTMLButtonElement) => void) =>
    root.querySelectorAll<HTMLButtonElement>(selector).forEach((b) => b.addEventListener('click', () => run(b)));

  each(container, '[data-store-res]', (b) => move('DEPOSIT_GOODS', b.dataset.storeRes as ResourceId));
  each(container, '[data-take-res]', (b) => move('WITHDRAW_GOODS', b.dataset.takeRes as ResourceId));
  each(container, '[data-move-open]', (b) => {
    const id = b.dataset.moveOpen as ResourceId;
    state.resourceId = state.resourceId === id ? null : id;
    rerender();
  });
  container.querySelectorAll<HTMLElement>('[data-move-panel]').forEach((panel) => {
    const id = panel.dataset.movePanel as ResourceId;
    const input = panel.querySelector<HTMLInputElement>('input')!;
    // Changed in place: drawing the tab anew would close the phone's keyboard.
    const show = () => {
      const now = describeMove(getSnap(), id, state.amount);
      panel.querySelectorAll<HTMLButtonElement>('[data-move-go]').forEach((b) => {
        const side = now[b.dataset.moveGo as 'store' | 'load'];
        b.textContent = side.label;
        b.disabled = !side.ok;
      });
    };
    // A text field, because a number field loses the cursor's place when the tab is drawn anew.
    // Not on focus: the field gets that back while someone types, when the tab is drawn anew.
    input.addEventListener('click', () => input.select());
    input.addEventListener('input', () => {
      state.amount = input.value;
      show();
    });
    each(panel, '[data-move-step]', (b) => {
      const now = describeMove(getSnap(), id, state.amount);
      const most = Math.max(1, now.store.most, now.load.most);
      state.amount = input.value = String(Math.min(most, Math.max(1, now.n + Number(b.dataset.moveStep))));
      show();
    });
    each(panel, '[data-move-go]', (b) => {
      const kind = b.dataset.moveGo as 'store' | 'load';
      const now = describeMove(getSnap(), id, state.amount);
      if (now[kind].ok) move(kind === 'store' ? 'DEPOSIT_GOODS' : 'WITHDRAW_GOODS', id, now.n);
    });
  });
}
