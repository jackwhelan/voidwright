import { goodsVolume, priceSale } from '../sim-core/exchange';
import { starById } from '../sim-core/galaxy';
import { isMade, RESOURCE_LIST } from '../sim-core/catalog';
import type { MultiplayerCommand, ResourceDef, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { amountChooserHtml, bindAmountEvents, getStationChoice, warehouseSize, type AmountState } from './goods-move';
import { foldHtml, openRowHtml } from './open-row';

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;

/** What "Sell everything" would bring, one good after the other as the exchange buys them. */
export function sellAllEstimate(snap: SimStateSnapshot): { units: number; sold: number; credits: number } {
  let left = snap.exchangeAllowance;
  const all = { units: 0, sold: 0, credits: 0 };
  for (const r of RESOURCE_LIST) {
    const have = snap.player.cargo[r.id] ?? 0;
    if (have <= 0 || r.keep) continue;
    const sale = priceSale(r.id, snap.activeMarketPrices[r.id]?.multiplier ?? 1, have, left);
    left -= sale.credits;
    all.units += have;
    all.sold += sale.sold;
    all.credits += sale.credits;
  }
  return all;
}

/** A search field is worth its place once the list is longer than this. */
const LONG_LIST = 12;
const matches = (name: string, find: string) => name.toLowerCase().includes(find.trim().toLowerCase());

function goodsRow(snap: SimStateSnapshot, res: ResourceDef, move: AmountState, find: string) {
  const quote = snap.activeMarketPrices[res.id] ?? { sellPrice: 0, buyPrice: 0, multiplier: 1 };
  const hold = snap.player.cargo[res.id] ?? 0;
  const stored = snap.warehouses[snap.currentSystemId]?.[res.id] ?? 0;
  const pct = Math.round((quote.multiplier - 1) * 100);
  const end = isMade(res) ? '' : `<b>${quote.sellPrice} cr</b>${pct === 0 ? '' : `<br><span class="${pct > 0 ? 'vw-delta-up' : 'vw-delta-down'}">${pct > 0 ? '+' : ''}${pct}%</span>`}`;
  const have = [hold > 0 && `${hold.toLocaleString()} in your hold`, stored > 0 && `${stored.toLocaleString()} stored`].filter(Boolean).join(', ') || 'You have none';
  const html = () =>
    `<div data-good="${escapeHtml(res.name)}" ${matches(res.name, find) ? '' : 'hidden'}>${openRowHtml(
      { icon: res.id, title: escapeHtml(res.name), sub: `${have}${isMade(res) ? '. Only pilots buy it' : ''}`, end, attrs: `data-amount-open="${res.id}"`, open: move.open === res.id },
      () => amountChooserHtml(res.id, getStationChoice(snap, res.id, true), move),
    )}</div>`;
  return { res, hold, stored, html };
}

/** What the exchange pays and charges here, with the player's hold and warehouse. */
export function renderMarketTabHtml(snap: SimStateSnapshot, move: AmountState, find = ''): string {
  // Goods that players make are listed once you have some.
  const stored = snap.warehouses[snap.currentSystemId] ?? {};
  const listed = RESOURCE_LIST.filter((r) => !isMade(r) || (snap.player.cargo[r.id] ?? 0) + (stored[r.id] ?? 0) > 0);
  const long = listed.length > LONG_LIST;
  const rows = listed.map((r) => goodsRow(snap, r, move, long ? find : ''));
  const used = goodsVolume(snap.warehouses[snap.currentSystemId]);
  const space = `${Math.ceil(used).toLocaleString()} of ${warehouseSize(snap).toLocaleString()} m³`;
  const elsewhere = Object.entries(snap.warehouses).filter(([id, goods]) => id !== snap.currentSystemId && goodsVolume(goods) > 0);
  const sale = sellAllEstimate(snap);
  const group = (title: string, of: typeof rows, end = '') =>
    of.length > 0 ? `<div class="vw-group" data-goods-group><div class="vw-group-head"><h3>${title}</h3>${end}</div>${of.map((r) => r.html()).join('')}</div>` : '';

  return `
    ${long ? `<input id="market-find" class="vw-input vw-find" type="search" autocomplete="off" placeholder="Find a good" aria-label="Find a good" value="${escapeHtml(find)}" />` : ''}
    ${group('In your hold', rows.filter((r) => r.hold > 0), sale.sold > 0 ? `<button type="button" class="vw-btn vw-btn-ghost vw-narrow-only" data-sell-all>Sell all, about ${cr(sale.credits)}</button>` : '')}
    ${group('Stored here', rows.filter((r) => r.hold === 0 && r.stored > 0), `<small>${space}</small>`)}
    ${group('Everything else', rows.filter((r) => r.hold + r.stored === 0))}
    ${
      elsewhere.length > 0
        ? `<div data-testid="other-warehouses">${foldHtml(
            'stored-elsewhere',
            'Stored in other systems',
            elsewhere
              .map(([id, goods]) => {
                const name = starById(snap.knownStars, id)?.name ?? id;
                const list = RESOURCE_LIST.filter((r) => goods[r.id]).map((r) => `${goods[r.id]} ${r.name}`);
                return `<div class="vw-list-row"><strong>${escapeHtml(name)}</strong><span class="vw-mono-dim" style="text-align:right">${escapeHtml(list.join(', '))}</span></div>`;
              })
              .join(''),
            { end: `${elsewhere.length} ${elsewhere.length === 1 ? 'system' : 'systems'}` },
          )}</div>`
        : ''
    }
    <div data-testid="market-limits">${foldHtml(
      'how-selling',
      'How selling works',
      `<ul>
        <li>The market buys up to ${cr(snap.allowanceMax)} from you, refilling by ${cr(snap.allowancePerHour)} an hour. It has ${cr(snap.exchangeAllowance)} left for you now.</li>
        <li>Each unit you sell lowers the price a little. It recovers with time.</li>
        <li>The percentage compares the price here with the usual one.</li>
        <li>Your warehouse here holds ${space}. Each system has its own.</li>
        ${snap.multiplayer ? '<li>Other pilots often pay more. Look at Orders.</li>' : ''}
      </ul>`,
    )}</div>`;
}

/** The line under the title. */
export const marketSub = (snap: SimStateSnapshot): string => (snap.exchangeAllowance >= 1 ? `Buys goods for ${cr(snap.exchangeAllowance)} more from you` : 'Has bought all it can from you for now');

export function bindMarketTabEvents(
  container: HTMLElement,
  move: AmountState,
  getSnap: () => SimStateSnapshot,
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
  rerender: () => void,
  state: { find: string } = { find: '' },
): void {
  container.querySelector('[data-sell-all]')?.addEventListener('click', () => {
    dispatch({ type: 'SELL_CARGO' });
    rerender();
  });
  const find = container.querySelector<HTMLInputElement>('#market-find');
  // Hidden in place: drawing the list anew would close the phone's keyboard.
  const filter = () => {
    container.querySelectorAll<HTMLElement>('[data-good]').forEach((el) => (el.hidden = !matches(el.dataset.good!, state.find)));
    container.querySelectorAll<HTMLElement>('[data-goods-group]').forEach((el) => (el.hidden = !el.querySelector('[data-good]:not([hidden])')));
  };
  find?.addEventListener('input', () => {
    state.find = find.value;
    filter();
  });
  if (find && state.find) filter();
  bindAmountEvents(container, move, (key) => getStationChoice(getSnap(), key as ResourceId, true), dispatch, rerender);
}
