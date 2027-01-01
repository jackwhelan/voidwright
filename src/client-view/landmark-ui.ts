import { isMade, RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { LANDMARKS } from '../sim-core/landmarks';
import { haulGoods, ownCargo } from '../sim-core/hauls';
import { landmarksIn } from '../sim-core/queries';
import { RULES } from '../sim-core/rules';
import type { LandmarkView, ResourceId, SimStateSnapshot } from '../sim-core/types';
import { icon } from './icons';
import { meterHtml } from './ui-kit';

const goodsIds = (goods: Partial<Record<ResourceId, number>>) => Object.keys(goods) as ResourceId[];

/** How much of a relay's repair is done, 0 to 1, by units. */
export function repairShare(l: LandmarkView): number {
  const need = l.need ?? {};
  const sum = (goods: Partial<Record<ResourceId, number>>) => goodsIds(need).reduce((n, id) => n + (goods[id] ?? 0), 0);
  return sum(l.given ?? {}) / Math.max(1, sum(need));
}

const nearLandmark = (snap: SimStateSnapshot, l: LandmarkView, share = 1) =>
  Math.hypot(l.x - snap.player.x, l.y - snap.player.y) <= LANDMARKS.useRange * share;

/** A line about the landmark of the current system, and the button beside it. */
export function landmarkBar(snap: SimStateSnapshot, l: LandmarkView): { text: string; action: string; kind: 'fly' | 'panel' | 'fling' } {
  if (l.kind === 'black_hole') {
    const { flingLY, hullShare } = LANDMARKS.blackHole;
    return {
      text: `Black hole · it can fling you up to ${flingLY} LY for ${Math.round(snap.stats.maxHull * hullShare)} hull.`,
      action: 'Choose where',
      kind: 'fling',
    };
  }
  const near = nearLandmark(snap, l, 0.8);
  if (l.kind === 'relay') {
    if (l.repaired) return { text: 'Precursor relay · working, and free for everyone.', action: near ? 'Details' : '', kind: 'panel' };
    return { text: `Dead relay · ${Math.floor(repairShare(l) * 100)}% repaired.`, action: near ? 'Repair' : 'Fly there', kind: near ? 'panel' : 'fly' };
  }
  return { text: `${l.name} · lone trader. Buys ore, sells fuel and swaps goods.`, action: near ? 'Trade' : 'Fly there', kind: near ? 'panel' : 'fly' };
}

/** What a charted system is known for, or null. */
export function landmarkNote(snap: SimStateSnapshot, systemId: string): { label: string; text: string; color: string } | null {
  if (!snap.chartedSystemIds.has(systemId)) return null;
  switch (landmarksIn(snap).sites.get(systemId)) {
    case 'black_hole':
      return { label: 'Black hole', color: '#ff9a4a', text: `Flings ships up to ${LANDMARKS.blackHole.flingLY} LY, for some hull.` };
    case 'trader':
      return { label: 'Lone trader', color: '#8fd68a', text: 'Pays well for ore, sells fuel and repairs, and swaps goods.' };
    case 'relay':
      return snap.repairedRelays.includes(systemId)
        ? { label: 'Precursor relay', color: '#5de0d6', text: `Free for everyone. Links to relays within ${LANDMARKS.relay.rangeLY} LY that reach as far.` }
        : { label: 'Dead relay', color: '#9fb4c8', text: 'Works again once pilots have brought enough goods.' };
    default:
      return null;
  }
}

/** What a trader buys of what you carry, as units and credits. The rules are in `traderBuysLocked` on the server. */
export function traderSales(snap: SimStateSnapshot, l: LandmarkView): { id: ResourceId; held: number; units: number; credits: number; each: number }[] {
  const left = Math.min(l.purse ?? 0, snap.exchangeAllowance);
  const own = ownCargo(snap); // one tap sells all of it, so the goods of haul jobs are left out
  return RESOURCE_LIST.filter((r) => !isMade(r) && own(r.id) > 0).map((r) => {
    const each = LANDMARKS.trader.buysAt * r.basePrice;
    const held = own(r.id);
    const units = Math.min(held, Math.floor(left / each + 1e-9));
    return { id: r.id, held, units, credits: Math.floor(units * each + 1e-9), each };
  });
}

const have = (snap: SimStateSnapshot, id: ResourceId) => snap.player.cargo[id] ?? 0;

/** The panel for a relay or a trader. */
export function landmarkHtml(snap: SimStateSnapshot, l: LandmarkView, escape: (s: string) => string): string {
  const goods = (id: ResourceId, n: number) => `<span class="vw-with-ico" style="color:${RESOURCES[id].color}">${icon(id)}${n} ${escape(RESOURCES[id].name)}</span>`;
  if (l.kind === 'relay') {
    const need = l.need ?? {};
    const given = l.given ?? {};
    const ids = goodsIds(need);
    const own = ownCargo(snap);
    const jobs = haulGoods(snap);
    const useful = ids.some((id) => own(id) > 0 && (given[id] ?? 0) < need[id]!);
    const helpers = l.helpers ?? [];
    return `
      <p class="vw-muted-note">${
        l.repaired
          ? `This relay works again, for every pilot and free of charge. It links to Cradle Prime and to other Precursor relays within ${LANDMARKS.relay.rangeLY} LY, and to pilots' relays within ${RULES.travel.relayRangeLY} LY.`
          : `The Precursors left this relay to die. Once it has everything it needs, it works for every pilot for good, free of charge. Anyone can help, and nothing you give comes back.`
      }</p>
      ${ids
        .map((id) => {
          const done = given[id] ?? 0;
          return `
        <div class="vw-landmark-item">
          <div class="vw-give"><span class="vw-with-ico">${icon(id)}${escape(RESOURCES[id].name)}</span><span>${done} of ${need[id]}${l.repaired ? '' : `<small>you carry ${have(snap, id)}${jobs[id] ? `, ${Math.min(have(snap, id), jobs[id]!)} for a job` : ''}</small>`}</span></div>
          ${meterHtml(done, need[id]!, done >= need[id]! ? 'good' : '')}
        </div>`;
        })
        .join('')}
      ${l.repaired ? '' : `<button id="lm-give" class="vw-btn vw-btn-big vw-btn-primary" type="button" ${useful ? '' : 'disabled'}>${useful ? 'Give what it needs' : 'You carry nothing it needs'}</button>`}
      ${helpers.length ? `<h3 class="vw-sub-head">Repaired by</h3><p>${helpers.map((h) => `${escape(h.name)} <span class="vw-mono-dim">${h.units}</span>`).join(' · ')}</p>` : ''}
    `;
  }
  const { player, stats } = snap;
  const { fuelPrice, repairPrice } = LANDMARKS.trader;
  const service = (id: string, label: string, need: number, price: number) => {
    const units = Math.min(need, Math.floor(player.credits / price));
    const cost = Math.ceil((player.credits < Math.ceil(need * price) ? units : need) * price);
    const can = need > 0 && (units > 0 || player.credits >= Math.ceil(need * price));
    return `<button id="${id}" class="vw-btn vw-btn-ghost" type="button" ${can ? '' : 'disabled'}>${label} · ${need <= 0 ? 'full' : can ? `${cost.toLocaleString()} cr` : 'not enough credits'}</button>`;
  };
  return `
    <p class="vw-muted-note">Fuel costs ${fuelPrice} cr a unit here, and repairs cost ${repairPrice} cr a point. You have ${Math.floor(player.credits).toLocaleString()} cr.</p>
    <div class="vw-action-row">
      ${service('lm-fuel', 'Refuel', stats.maxFuel - player.fuel, fuelPrice)}
      ${service('lm-repair', 'Repair hull', stats.maxHull - player.hull, repairPrice)}
    </div>
    ${
      l.purse === undefined
        ? ''
        : `<h3 class="vw-sub-head">Sell ore</h3>
    <p class="vw-muted-note">${l.purse >= 1 ? `Pays more than a station, until the ${Math.floor(l.purse).toLocaleString()} cr left for today are spent.` : 'Has spent all there was for today.'}</p>
    ${
      traderSales(snap, l)
        .map(
          (s) => `
      <div class="vw-swap">
        <div>${goods(s.id, s.held)}<small>${Math.round(s.each * 10) / 10} cr each</small></div>
        <button class="vw-btn vw-btn-accent" data-lm-sell="${s.id}" data-units="${s.units}" type="button" ${s.units > 0 ? '' : 'disabled'}>${s.units > 0 ? `Sell ${s.units.toLocaleString()} for ${s.credits.toLocaleString()} cr` : 'Can’t buy more'}</button>
      </div>`,
        )
        .join('') || '<p class="vw-muted-note">You carry nothing to sell here.</p>'
    }`
    }
    <h3 class="vw-sub-head">Swaps today</h3>
    ${(l.offers ?? [])
      .map((o, i) => {
        const enough = have(snap, o.give) >= o.units;
        return `
      <div class="vw-swap">
        <div>${goods(o.give, o.units)}<br>for ${goods(o.get, o.gets)}<small>${o.left <= 0 ? 'Gone for today' : enough ? `${o.left} left today` : `You carry ${have(snap, o.give)}, and it takes ${o.units}`}</small></div>
        <button class="vw-btn vw-btn-accent" data-lm-swap="${i}" type="button" ${enough && o.left > 0 ? '' : 'disabled'}>Swap</button>
      </div>`;
      })
      .join('')}
    <p class="vw-muted-note">New swaps and new credits every day at midnight UTC. Every pilot shares them.</p>
  `;
}
