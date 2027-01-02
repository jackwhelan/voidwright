import { sharedStations } from '../sim-core/queries';
import { isMade, RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { pricePurchase, priceSale } from '../sim-core/exchange';
import { haulGoods } from '../sim-core/hauls';
import { exchangeBuys, RULES } from '../sim-core/rules';
import type { ExchangeOffer, MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';

/**
 * How to sell or buy an amount for the best price: first with the offers of pilots and colonies that beat
 * the station, then with the station itself. The rules are in server/internal/sim/orders.go.
 */

const M = RULES.market;
/** The same margin as `feeOn` on the server, which rounds fees up. */
const feeOn = (value: number, share: number) => Math.ceil(value * share - 1e-9);

export type Command = SimCommand | MultiplayerCommand;

export interface Plan {
  /** How many of the units can be traded now. */
  units: number;
  /** What the pilot gets, or pays, after fees, tax and delivery. */
  credits: number;
  /** How many of those units go to or come from offers, and not the station. */
  offered: number;
  commands: Command[];
}

const mine = (snap: SimStateSnapshot, o: ExchangeOffer) => o.ownerId === snap.multiplayer?.playerId || snap.orders.some((x) => x.id === o.id);
export const fromColony = (o: ExchangeOffer) => o.id.startsWith('colony:');

/** The share of each trade that goes to the owner of the station. */
export function stationTax(snap: SimStateSnapshot): number {
  return (sharedStations(snap).find((s) => s.id === snap.player.dockedStationId)?.marketTaxPercent ?? 0) / 100;
}

/** What an offer comes to for each unit, after everything. `side` is what the pilot does. */
export const netPrice = (snap: SimStateSnapshot, side: 'sell' | 'buy', o: ExchangeOffer) =>
  side === 'sell' ? o.price * (1 - M.saleFeeShare - stationTax(snap)) - o.delivery : o.price * (1 + stationTax(snap)) + o.delivery;

/** Offers that the pilot can accept, best first. */
export const offersFor = (snap: SimStateSnapshot, side: 'sell' | 'buy', id: ResourceId): ExchangeOffer[] =>
  (snap.offers[id]?.[side === 'sell' ? 'buy' : 'sell'] ?? []).filter((o) => !mine(snap, o) && (side === 'buy' || netPrice(snap, side, o) > 0));

const multiplierOf = (snap: SimStateSnapshot, id: ResourceId) => snap.activeMarketPrices[id]?.multiplier ?? 1;

/** What the station itself pays or asks for the next unit, or null if it does not trade this. */
export function stationPrice(snap: SimStateSnapshot, side: 'sell' | 'buy', id: ResourceId): number | null {
  const res = RESOURCES[id];
  const price = res.basePrice * multiplierOf(snap, id);
  if (side === 'buy') return res.buyable ? price * M.exchangeSells : null;
  return isMade(res) || exchangeBuys(id) <= 0 ? null : price * exchangeBuys(id);
}

/** The server takes no larger order, so no more than this is traded at once. */
export const MOST_UNITS = 100_000;

const placeNow = (side: 'sell' | 'buy', resourceId: ResourceId, price: number, quantity: number): Command => ({
  type: 'PLACE_MARKET_ORDER', side, resourceId, price: Math.max(1, price), quantity, immediate: true,
});

export function planSale(snap: SimStateSnapshot, id: ResourceId, units: number, allowance = snap.exchangeAllowance): Plan & { allowance: number } {
  units = Math.min(units, MOST_UNITS);
  const hold = snap.player.cargo[id] ?? 0;
  const tax = stationTax(snap);
  const station = stationPrice(snap, 'sell', id);
  const floor = station !== null && station <= allowance ? station : 0;
  const plan = { units: 0, credits: 0, offered: 0, commands: [] as Command[], allowance };
  let limit = 0;
  for (const o of offersFor(snap, 'sell', id)) {
    if (plan.units >= units || netPrice(snap, 'sell', o) <= floor) break;
    const n = Math.min(units - plan.units, o.units, fromColony(o) ? Math.floor(plan.allowance / o.price) : Infinity);
    if (n <= 0) continue;
    const value = o.price * n;
    if (fromColony(o)) plan.allowance -= value;
    plan.units += n;
    plan.credits += value - feeOn(value, M.saleFeeShare) - Math.floor(value * tax) - Math.ceil(o.delivery * n - 1e-6);
    limit = Math.floor(o.price - o.delivery + 1e-9);
  }
  plan.offered = plan.units;
  if (plan.offered > 0) plan.commands.push(placeNow('sell', id, limit, plan.offered));
  if (station === null || plan.units >= units) return plan;
  const rest = priceSale(id, multiplierOf(snap, id), units - plan.units, plan.allowance);
  // Goods in the hold go first, as they do for offers.
  const fromHold = Math.min(rest.sold, Math.max(0, hold - plan.offered));
  if (fromHold > 0) plan.commands.push({ type: 'SELL_CARGO', resourceId: id, from: 'hold', units: fromHold });
  if (rest.sold > fromHold) plan.commands.push({ type: 'SELL_CARGO', resourceId: id, from: 'warehouse', units: rest.sold - fromHold });
  plan.units += rest.sold;
  plan.credits += rest.credits;
  plan.allowance -= rest.credits;
  return plan;
}

/** `fits` is how many units the hold still has room for. Only what the station sells needs it: the rest goes to the warehouse. */
export function planPurchase(snap: SimStateSnapshot, id: ResourceId, units: number, fits: number): Plan {
  units = Math.min(units, MOST_UNITS);
  const tax = stationTax(snap);
  const station = stationPrice(snap, 'buy', id);
  const multiplier = multiplierOf(snap, id);
  const plan: Plan = { units: 0, credits: 0, offered: 0, commands: [] };
  let limit = 0;
  for (const o of offersFor(snap, 'buy', id)) {
    if (plan.units >= units) break;
    if (station !== null && netPrice(snap, 'buy', o) >= station) break;
    const n = Math.min(units - plan.units, o.units);
    const value = o.price * n;
    plan.units += n;
    plan.credits += value + Math.floor(value * tax) + Math.ceil(o.delivery * n - 1e-6);
    limit = Math.ceil(o.price + o.delivery - 1e-9);
  }
  plan.offered = plan.units;
  if (plan.offered > 0) plan.commands.push(placeNow('buy', id, limit, plan.offered));
  const rest = station === null ? 0 : Math.min(units - plan.units, fits);
  if (rest > 0) {
    plan.units += rest;
    plan.credits += pricePurchase(id, multiplier, rest).credits;
    plan.commands.push({ type: 'BUY_CARGO', resourceId: id, units: rest });
  }
  return plan;
}

/**
 * Everything in the hold, one good after the other, except relics, research data, what pilots make and the goods of haul jobs.
 * `units` counts what there is, `sold` what somebody buys now.
 */
export function sellEverything(snap: SimStateSnapshot): { units: number; sold: number; credits: number; commands: Command[] } {
  let allowance = snap.exchangeAllowance;
  const all = { units: 0, sold: 0, credits: 0, commands: [] as Command[] };
  const notTheirs = haulGoods(snap);
  for (const r of RESOURCE_LIST) {
    const have = (snap.player.cargo[r.id] ?? 0) - (notTheirs[r.id] ?? 0);
    if (have <= 0 || r.keep || isMade(r)) continue;
    const plan = planSale(snap, r.id, have, allowance);
    allowance = plan.allowance;
    all.units += have;
    all.sold += plan.units;
    all.credits += plan.credits;
    all.commands.push(...plan.commands);
  }
  // One sale at the station for all that is left gives one message, not one for each good.
  const atStation = all.commands.filter((c) => c.type === 'SELL_CARGO');
  if (atStation.length > 1) all.commands = [...all.commands.filter((c) => c.type !== 'SELL_CARGO'), { type: 'SELL_CARGO' }];
  return all;
}

/** What one unit brings or costs right now, or null if nobody trades it. */
export function bestPrice(snap: SimStateSnapshot, side: 'sell' | 'buy', id: ResourceId): { price: number; offer?: ExchangeOffer } | null {
  const station = stationPrice(snap, side, id);
  const [offer] = offersFor(snap, side, id);
  if (offer) {
    const price = netPrice(snap, side, offer);
    if (station === null || (side === 'sell' ? price > station : price < station)) return { price, offer };
  }
  return station === null ? null : { price: station };
}

/** What pilots paid each other on average over the last days. */
export function pilotPrice(snap: SimStateSnapshot, id: ResourceId): { price: number; units: number } | null {
  const days = snap.tradeHistory[id] ?? [];
  const units = days.reduce((n, d) => n + d.units, 0);
  return units > 0 ? { price: days.reduce((n, d) => n + d.value, 0) / units, units } : null;
}
