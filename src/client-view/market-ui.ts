import { goodsVolume } from '../sim-core/exchange';
import { starById } from '../sim-core/galaxy';
import { isMade, RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { RULES } from '../sim-core/rules';
import type { MarketOrder, MultiplayerCommand, ResourceDef, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { bestPrice, offersFor, stationPrice } from './exchange-plan';
import { amountChooserHtml, bindAmountEvents, CITY_KEY, cityHere, each, getStationChoice, getTradeChoice, warehouseSize, type AmountState } from './goods-move';
import { icon } from './icons';
import { foldHtml, openRowHtml } from './open-row';

/** The exchange: one line for each good, with what pilots, colonies and this station pay and ask. */

export { sellEverything } from './exchange-plan';

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;

const matches = (name: string, find: string) => name.toLowerCase().includes(find.trim().toLowerCase());

function goodsRow(snap: SimStateSnapshot, res: ResourceDef, move: AmountState, find: string) {
  const hold = snap.player.cargo[res.id] ?? 0;
  const stored = snap.warehouses[snap.currentSystemId]?.[res.id] ?? 0;
  const sell = bestPrice(snap, 'sell', res.id);
  const buy = bestPrice(snap, 'buy', res.id);
  const wanted = offersFor(snap, 'sell', res.id).length + offersFor(snap, 'buy', res.id).length > 0;
  // Every ore can be sold to the station, so only an offer or a station that sells it makes a good worth showing first.
  const live = wanted || stationPrice(snap, 'buy', res.id) !== null;
  const have = [hold > 0 && `${hold.toLocaleString()} in your hold`, stored > 0 && `${stored.toLocaleString()} stored`].filter(Boolean).join(', ');
  const who = hold + stored > 0 && sell?.offer ? `${escapeHtml(sell.offer.owner)} pays best` : '';
  const end = !sell && !buy ? '' : `<span class="vw-quote"><small>Sell</small><b class="${sell?.offer ? 'vw-delta-up' : ''}">${sell ? `${each(sell.price)} cr` : '–'}</b><small>Buy</small><b>${buy ? `${each(buy.price)} cr` : '–'}</b></span>`;
  const html = () =>
    `<div data-good="${escapeHtml(res.name)}" ${matches(res.name, find) ? '' : 'hidden'}>${openRowHtml(
      { icon: res.id, title: escapeHtml(res.name), sub: [have, who].filter(Boolean).join('. '), end, attrs: `data-amount-open="${res.id}"`, open: move.open === res.id },
      () => amountChooserHtml(res.id, getStationChoice(snap, res.id, true), move),
    )}</div>`;
  return { res, hold, stored, live, html };
}

/** The player's own offers, wherever they wait. */
function ownOffersHtml(snap: SimStateSnapshot): string {
  if (snap.orders.length === 0) return '';
  const where = (o: MarketOrder) => (o.systemId === snap.currentSystemId ? 'here' : `in ${escapeHtml(starById(snap.knownStars, o.systemId)?.name ?? o.systemId)}`);
  return `<div class="vw-group" data-testid="own-offers"><div class="vw-group-head"><h3>Your offers</h3><small>Waiting for someone to accept</small></div>${snap.orders
    .map((o) => {
      const done = o.quantity - o.remaining;
      return `<div class="vw-line">${icon(o.resourceId, 'md')}
        <div><strong>${o.side === 'buy' ? 'Buying' : 'Selling'} ${o.remaining.toLocaleString()} ${escapeHtml(RESOURCES[o.resourceId].name)}</strong><small>${o.price.toLocaleString()} cr each, ${where(o)}${done > 0 ? `. ${done.toLocaleString()} ${o.side === 'buy' ? 'bought' : 'sold'} so far` : ''}</small></div>
        <button type="button" class="vw-btn vw-btn-ghost" data-cancel-order="${escapeHtml(o.id)}">Cancel</button></div>`;
    })
    .join('')}</div>`;
}

/** What the pilot's own city has stored, or could take from their warehouse. */
function cityHtml(snap: SimStateSnapshot, move: AmountState): string {
  const op = cityHere(snap);
  if (!op) return '';
  const goods = RESOURCE_LIST.map((r) => ({ r, has: Math.floor(op.storage[r.id] ?? 0), stored: snap.warehouses[snap.currentSystemId]?.[r.id] ?? 0 })).filter((g) => g.has + g.stored > 0);
  const room = `${Math.ceil(goodsVolume(op.storage)).toLocaleString()} of ${op.storageCapacity.toLocaleString()} m³`;
  const rows = goods.map(({ r, has, stored }) => openRowHtml(
    { icon: r.id, title: escapeHtml(r.name), sub: [`${has.toLocaleString()} in the city`, stored > 0 && `${stored.toLocaleString()} in your warehouse`].filter(Boolean).join(', '), attrs: `data-amount-open="${CITY_KEY}${r.id}"`, open: move.open === CITY_KEY + r.id },
    () => amountChooserHtml(CITY_KEY + r.id, getTradeChoice(snap, CITY_KEY + r.id, true)!, move),
  ));
  return `<div data-testid="own-city">${foldHtml('own-city', 'Your city’s storage', rows.join('') || '<p class="vw-muted-note">The city has nothing stored, and neither has your warehouse here.</p>', { end: room, open: Boolean(move.open?.startsWith(CITY_KEY)) })}</div>`;
}

/** What others pay and ask, with the player's hold, warehouse and own offers. `extra` comes before the explanation. */
export function renderMarketTabHtml(snap: SimStateSnapshot, move: AmountState, find = '', extra = ''): string {
  const rows = RESOURCE_LIST.map((r) => goodsRow(snap, r, move, find));
  const used = goodsVolume(snap.warehouses[snap.currentSystemId]);
  const space = `${Math.ceil(used).toLocaleString()} of ${warehouseSize(snap).toLocaleString()} m³`;
  const elsewhere = Object.entries(snap.warehouses).filter(([id, goods]) => id !== snap.currentSystemId && goodsVolume(goods) > 0);
  const group = (title: string, of: typeof rows, end = '') =>
    of.length > 0 ? `<div class="vw-group" data-goods-group><div class="vw-group-head"><h3>${title}</h3>${end}</div>${of.map((r) => r.html()).join('')}</div>` : '';
  const others = rows.filter((r) => r.hold + r.stored === 0);
  const quiet = others.filter((r) => !r.live);
  const M = RULES.market;

  return `
    <input id="market-find" class="vw-input vw-find" type="search" autocomplete="off" placeholder="Find a good" aria-label="Find a good" value="${escapeHtml(find)}" />
    ${cityHtml(snap, move)}
    ${ownOffersHtml(snap)}
    ${group('In your hold', rows.filter((r) => r.hold > 0))}
    ${group('Stored here', rows.filter((r) => r.hold === 0 && r.stored > 0), `<small>${space}</small>`)}
    ${group('Traded now', others.filter((r) => r.live))}
    ${
      quiet.length > 0
        ? `<div data-goods-group>${foldHtml('quiet-goods', 'Nothing offered right now', quiet.map((r) => r.html()).join(''), { end: `${quiet.length} goods`, open: quiet.some((r) => r.res.id === move.open) || find.trim() !== '' })}</div>`
        : ''
    }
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
    ${extra}
    <div data-testid="market-limits">${foldHtml(
      'how-selling',
      'How the exchange works',
      `<ul>
        <li>It is the same exchange at every market. Pilots and colonies make offers, and the best price comes first.</li>
        <li>The station always buys ore, but pays little. Pilots and colonies pay more for what they need.</li>
        <li>If an offer is in another system, whoever accepts it pays for delivery. The goods arrive at once.</li>
        <li>Selling costs ${M.saleFeeShare * 100}% of the price. Station prices fall a little with each unit you sell, and recover with time.</li>
        <li>Stations, traders and colonies together pay you up to ${cr(snap.allowanceMax)}, refilling by ${cr(snap.allowancePerHour)} an hour. You have ${cr(snap.exchangeAllowance)} left now. Sales to other pilots have no limit.</li>
        <li>Your warehouse here holds ${space}. Each system has its own.</li>
      </ul>`,
    )}</div>`;
}

/** The line under the title. */
export function marketSub(snap: SimStateSnapshot): string {
  const held = RESOURCE_LIST.filter((r) => (snap.player.cargo[r.id] ?? 0) > 0 && !(r.keep && !isMade(r)))
    .map((r) => ({ r, best: bestPrice(snap, 'sell', r.id) }))
    .filter((x) => x.best?.offer)
    .sort((a, b) => b.best!.price * (snap.player.cargo[b.r.id] ?? 0) - a.best!.price * (snap.player.cargo[a.r.id] ?? 0))[0];
  if (held) return `${escapeHtml(held.best!.offer!.owner)} pays ${each(held.best!.price)} cr for your ${escapeHtml(held.r.name)}`;
  const wanted = Object.keys(snap.offers).filter((id) => offersFor(snap, 'sell', id as ResourceId).length > 0).length;
  return wanted > 0 ? `Pilots and colonies want ${wanted} ${wanted === 1 ? 'good' : 'goods'}` : 'Trade with pilots, colonies and the station';
}

export function bindMarketTabEvents(
  container: HTMLElement,
  move: AmountState,
  getSnap: () => SimStateSnapshot,
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
  rerender: () => void,
  state: { find: string } = { find: '' },
): void {
  container.querySelectorAll<HTMLButtonElement>('[data-cancel-order]').forEach((b) =>
    b.addEventListener('click', () => {
      dispatch({ type: 'CANCEL_MARKET_ORDER', orderId: b.dataset.cancelOrder! });
      rerender();
    }),
  );
  const find = container.querySelector<HTMLInputElement>('#market-find');
  // Hidden in place: drawing the list anew would close the phone's keyboard.
  const filter = () => {
    container.querySelectorAll<HTMLElement>('[data-good]').forEach((el) => (el.hidden = !matches(el.dataset.good!, state.find)));
    container.querySelectorAll<HTMLElement>('[data-goods-group]').forEach((el) => (el.hidden = !el.querySelector('[data-good]:not([hidden])')));
  };
  find?.addEventListener('input', () => {
    state.find = find.value;
    filter();
    const quiet = container.querySelector<HTMLDetailsElement>('[data-fold="quiet-goods"]');
    if (quiet && state.find.trim()) quiet.open = true;
  });
  if (find && state.find) filter();
  bindAmountEvents(container, move, (key) => getTradeChoice(getSnap(), key, true), dispatch, rerender);
}
