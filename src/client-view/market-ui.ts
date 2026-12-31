import { starById } from '../sim-core/galaxy';
import { isMade, RESOURCE_LIST } from '../sim-core/catalog';
import { goodsVolume } from '../sim-core/exchange';
import type { MultiplayerCommand, ResourceDef, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { amountChooserHtml, amountOpener, bindAmountEvents, getStationChoice, warehouseSize, type AmountState } from './goods-move';
import { icon } from './icons';
import { GOODS_GROUPS } from './workshop-ui';

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;

function goodsRow(snap: SimStateSnapshot, res: ResourceDef, move: AmountState) {
  const quote = snap.activeMarketPrices[res.id] ?? { sellPrice: 0, buyPrice: 0, multiplier: 1 };
  const hold = snap.player.cargo[res.id] ?? 0;
  const stored = snap.warehouses[snap.currentSystemId]?.[res.id] ?? 0;
  const pct = Math.round((quote.multiplier - 1) * 100);
  const pays = isMade(res) ? 'Not bought here' : `${quote.sellPrice} cr <span class="${pct >= 0 ? 'vw-delta-up' : 'vw-delta-down'}">${pct >= 0 ? '+' : ''}${pct}%</span>`;
  const have = [hold > 0 && `Hold ${hold}`, stored > 0 && `Stored ${stored}`].filter(Boolean).join(' · ');
  const open = move.open === res.id;
  const html = () => `<div class="vw-market-card">
      <button type="button" class="vw-market-row" ${amountOpener(res.id, move)}>
        <span class="vw-with-ico">${icon(res.id)}<strong style="color:${res.color}">${escapeHtml(res.name)}</strong></span>
        <span class="vw-mono-dim">${pays}${have ? `<br>${have}` : ''}</span>
        <span class="vw-market-arrow" aria-hidden="true">${open ? '▾' : '▸'}</span>
      </button>
      ${open ? amountChooserHtml(res.id, getStationChoice(snap, res.id, true), move) : ''}
    </div>`;
  return { res, hold, stored, html };
}

/** What the exchange pays and charges here, with the player's hold and warehouse. */
export function renderMarketTabHtml(snap: SimStateSnapshot, move: AmountState): string {
  const rows = RESOURCE_LIST.map((r) => goodsRow(snap, r, move));
  // Goods that players make are listed once you have some.
  const groups = GOODS_GROUPS.map(([group, label]) => ({
    label,
    rows: rows.filter((r) => r.res.group === group && (!isMade(r.res) || r.hold + r.stored > 0)),
  })).filter((g) => g.rows.length > 0);
  const used = goodsVolume(snap.warehouses[snap.currentSystemId]);
  const elsewhere = Object.entries(snap.warehouses).filter(([id, goods]) => id !== snap.currentSystemId && goodsVolume(goods) > 0);

  return `
    <div class="vw-form-grid vw-pair" data-testid="market-limits">
      <div class="vw-kpi"><span class="vw-kpi-lbl">EXCHANGE WILL PAY</span><strong class="text-amber">${cr(snap.exchangeAllowance)}</strong></div>
      <div class="vw-kpi"><span class="vw-kpi-lbl">WAREHOUSE HERE</span><strong>${Math.ceil(used)}/${warehouseSize(snap)} m³</strong></div>
    </div>
    <div class="vw-item-top" style="flex-wrap:wrap">
      <p class="vw-muted-note">The exchange buys up to ${cr(snap.allowanceMax)} from you, refilling by ${cr(snap.allowancePerHour)} an hour. Each unit sold lowers the price. Tap a good to sell, buy, store or load it.${snap.multiplayer ? ' Other pilots often pay more: see Orders.' : ''}</p>
      <button id="btn-sell-all" type="button" class="vw-btn vw-btn-amber" ${rows.some((r) => r.hold > 0 && !r.res.keep) && snap.exchangeAllowance > 0 ? '' : 'disabled'} title="Sells everything except relics and research data">Sell Hold</button>
    </div>
    <div class="vw-market-cards">${groups
      .map((g) => `<div class="vw-section-label">${g.label.toUpperCase()}</div>${g.rows.map((r) => r.html()).join('')}`)
      .join('')}</div>
    ${
      elsewhere.length > 0
        ? `<div class="vw-card" data-testid="other-warehouses"><div class="vw-card-title">Stored Elsewhere</div>${elsewhere
            .map(([id, goods]) => {
              const name = starById(snap.knownStars, id)?.name ?? id;
              const list = RESOURCE_LIST.filter((r) => goods[r.id]).map((r) => `${goods[r.id]} ${r.shortName}`);
              return `<div class="vw-list-row"><div>${escapeHtml(name)}</div><span class="vw-mono-dim">${list.join(' · ')}</span></div>`;
            })
            .join('')}</div>`
        : ''
    }
  `;
}

export function bindMarketTabEvents(
  container: HTMLElement,
  move: AmountState,
  getSnap: () => SimStateSnapshot,
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
  rerender: () => void,
): void {
  container.querySelector('#btn-sell-all')?.addEventListener('click', () => {
    dispatch({ type: 'SELL_CARGO' });
    rerender();
  });
  bindAmountEvents(container, move, (key) => getStationChoice(getSnap(), key as ResourceId, true), dispatch, rerender);
}
