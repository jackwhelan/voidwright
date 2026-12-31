import { starById } from '../sim-core/galaxy';
import { isMade, RESOURCE_LIST } from '../sim-core/catalog';
import { goodsVolume, priceSale, pricePurchase } from '../sim-core/exchange';
import { researchEffect } from '../sim-core/research';
import { RULES } from '../sim-core/rules';
import type { ResourceDef, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { icon } from './icons';
import { GOODS_GROUPS } from './workshop-ui';

const warehouseSize = (snap: SimStateSnapshot) => RULES.market.warehouseCapacity * researchEffect(snap.unlockedResearch, 'warehouse');
const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;

function goodsRow(snap: SimStateSnapshot, res: ResourceDef) {
  const made = isMade(res);
  const quote = snap.activeMarketPrices[res.id] ?? { sellPrice: 0, buyPrice: 0, multiplier: 1 };
  const hold = snap.player.cargo[res.id] ?? 0;
  const stored = snap.warehouses[snap.currentSystemId]?.[res.id] ?? 0;
  const pct = Math.round((quote.multiplier - 1) * 100);
  const fits = Math.floor((snap.stats.cargoCapacity - snap.cargoUsed + 1e-6) / res.volumePerUnit);
  const stockFull = goodsVolume(snap.warehouses[snap.currentSystemId]) + res.volumePerUnit > warehouseSize(snap);

  const sellBtn = (label: string, from: 'hold' | 'warehouse', qty: number) => {
    if (qty <= 0 || made) return '';
    const sale = priceSale(res.id, quote.multiplier, qty, snap.exchangeAllowance);
    const what = sale.sold < qty ? `${sale.sold} of ${qty}` : qty;
    return `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-sell-res="${res.id}" data-sell-from="${from}" ${sale.sold === 0 ? 'disabled' : ''}>${label} ${what} (~${cr(sale.credits)})</button>`;
  };
  const buyBtn = (qty: number) => {
    const ok = fits >= qty && snap.player.credits >= pricePurchase(res.id, quote.multiplier, qty).credits;
    return `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-buy-res="${res.id}" data-buy-qty="${qty}" ${ok ? '' : 'disabled'}>Buy ${qty}</button>`;
  };
  const actions = [
    sellBtn('Sell', 'hold', hold),
    sellBtn('Sell stored', 'warehouse', stored),
    res.buyable ? buyBtn(1) + buyBtn(10) : '',
    hold > 0
      ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-store-res="${res.id}" ${stockFull ? 'disabled' : ''}>Store</button>`
      : '',
    stored > 0
      ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-take-res="${res.id}" ${fits > 0 ? '' : 'disabled'}>Load</button>`
      : '',
  ].join('');
  return {
    res,
    hold,
    stored,
    actions,
    pays: made ? '<span class="vw-mono-dim">Not bought</span>' : `${quote.sellPrice} cr <span class="${pct >= 0 ? 'vw-delta-up' : 'vw-delta-down'}">${pct >= 0 ? '+' : ''}${pct}%</span>`,
    charges: res.buyable ? `${quote.buyPrice} cr` : '',
  };
}

/** What the exchange pays and charges here, with the player's hold and warehouse. */
export function renderMarketTabHtml(snap: SimStateSnapshot): string {
  const rows = RESOURCE_LIST.map((r) => goodsRow(snap, r));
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
      <p class="vw-muted-note">The exchange buys up to ${cr(snap.allowanceMax)} from you, refilling by ${cr(snap.allowancePerHour)} an hour.${(snap.allowanceShare ?? 1) < 1 ? ` That is ${Math.round(snap.allowanceShare! * 100)}% of what others get, because you hold over ${cr(RULES.market.balance.fullCredits)}.` : ''} Each unit sold lowers the price.${snap.multiplayer ? ' Other pilots often pay more: see Orders.' : ''}</p>
      <button id="btn-sell-all" type="button" class="vw-btn vw-btn-amber" ${rows.some((r) => r.hold > 0 && !r.res.keep) && snap.exchangeAllowance > 0 ? '' : 'disabled'} title="Sells everything except relics and research data">Sell Hold</button>
    </div>
    <table class="vw-market-table vw-market-table-desktop">
      <thead><tr><th>COMMODITY</th><th>HOLD</th><th>STORED</th><th>PAYS</th><th>CHARGES</th><th>ACTIONS</th></tr></thead>
      <tbody>${groups
        .map(
          (g) => `<tr><th colspan="6">${g.label.toUpperCase()}</th></tr>${g.rows.map((r) => `
        <tr>
          <td><span class="vw-with-ico">${icon(r.res.id)}<strong style="color:${r.res.color}">${escapeHtml(r.res.name)}</strong></span></td>
          <td>${r.hold}</td><td>${r.stored}</td><td>${r.pays}</td>
          <td>${r.charges || '<span class="vw-mono-dim">Not sold</span>'}</td>
          <td><div class="vw-btn-row">${r.actions}</div></td>
        </tr>`).join('')}`,
        )
        .join('')}</tbody>
    </table>
    <div class="vw-market-cards vw-market-cards-mobile">${groups
      .map(
        (g) => `<div class="vw-section-label">${g.label.toUpperCase()}</div>${g.rows.map((r) => `
      <div class="vw-market-card">
        <div class="vw-market-card-top">
          <span class="vw-with-ico">${icon(r.res.id)}<strong style="color:${r.res.color}">${escapeHtml(r.res.name)}</strong></span>
          <span class="vw-mono-dim">Hold ${r.hold} · Stored ${r.stored}</span>
        </div>
        <div class="vw-mono-dim">Pays ${r.pays}${r.charges ? ` · Charges ${r.charges}` : ''}</div>
        <div class="vw-market-card-actions">${r.actions}</div>
      </div>`).join('')}`,
      )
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

export function bindMarketTabEvents(container: HTMLElement, dispatch: (cmd: SimCommand) => void): void {
  const on = (selector: string, run: (data: DOMStringMap) => SimCommand) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((b) => b.addEventListener('click', () => dispatch(run(b.dataset))));
  on('#btn-sell-all', () => ({ type: 'SELL_CARGO' }));
  on('[data-sell-res]', (d) => ({ type: 'SELL_CARGO', resourceId: d.sellRes as ResourceId, from: d.sellFrom as 'hold' | 'warehouse' }));
  on('[data-buy-res]', (d) => ({ type: 'BUY_CARGO', resourceId: d.buyRes as ResourceId, units: Number(d.buyQty) }));
  on('[data-store-res]', (d) => ({ type: 'DEPOSIT_GOODS', resourceId: d.storeRes as ResourceId }));
  on('[data-take-res]', (d) => ({ type: 'WITHDRAW_GOODS', resourceId: d.takeRes as ResourceId }));
}
