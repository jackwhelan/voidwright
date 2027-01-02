import { describe, expect, it } from 'vitest';
import { getStationChoice, newAmountState } from '../src/client-view/goods-move';
import { MOST_UNITS, planPurchase, planSale, stationPrice } from '../src/client-view/exchange-plan';
import { renderMarketTabHtml, sellEverything } from '../src/client-view/market-ui';
import { offerJob, renderWorkshopHtml, shelfOf } from '../src/client-view/workshop-ui';
import { MODULES, RESOURCES } from '../src/sim-core/catalog';
import { pricePurchase } from '../src/sim-core/exchange';
import { generateGalaxy, starList } from '../src/sim-core/galaxy';
import { RECIPE_LIST } from '../src/sim-core/production';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { HaulJob, ResearchId, SimStateSnapshot } from '../src/sim-core/types';
import { hydrateStarSystem, oresIn } from '../src/sim-core/universe';

const docked = (cargo: object, unlockedResearch: ResearchId[]): SimStateSnapshot => {
  const snap = newGameSnapshot(42077);
  return { ...snap, unlockedResearch, player: { ...snap.player, dockedStationId: 'station-cradle-exchange', credits: 1e6, cargo } };
};
const ALL: ResearchId[] = ['basic_refining', 'component_assembly', 'fusion_assembly', 'light_hull_yards'];

describe('ore', () => {
  it('leaves every system Deuterium and a vein of each ore it lists', () => {
    const stars = starList(generateGalaxy(42077)).filter((_, i) => i % 7 === 0);
    for (const star of stars) {
      const ores = oresIn(star);
      expect(ores).toContain('deuterium');
      if (star.security === 'CORE') continue;
      const found = new Set(hydrateStarSystem(star).asteroids.map((a) => a.resourceId));
      expect([star.id, [...found].sort()]).toEqual([star.id, [...ores].sort()]);
    }
  });
});

describe('the Frontier', () => {
  it('has what the first recipes need in more than one system', () => {
    const frontier = starList(generateGalaxy(42077)).filter((s) => s.security === 'FRONTIER');
    for (const ore of ['cobalt', 'titanite', 'helion3'] as const) {
      expect(frontier.filter((s) => oresIn(s).includes(ore)).length, ore).toBeGreaterThan(3);
    }
  });
});

describe('workshop', () => {
  it('offers to make the parts that are short, down to the ore', () => {
    const snap = docked({ helion3: 8, deuterium: 6, silicate: 32, cobalt: 4 }, ALL);
    const offer = offerJob(snap, 'packed_drive_t2', 1)!;
    expect(offer).toMatchObject({ deep: true, problem: null });
    expect(offer.plan.take).toEqual({ helion3: 8, deuterium: 6, silicate: 32, cobalt: 4 });
    expect(offerJob(docked({ helion3: 8 }, ALL), 'packed_drive_t2', 1)!.plan.missing).toEqual({ silicate: 32, deuterium: 6, cobalt: 4 });
    // Without the first research it asks for the goods that it cannot make.
    expect(offerJob(docked({}, ALL.slice(1)), 'hull_frame', 1)!.plan.missing).toEqual({ carbon: 4, plate: 4, glass: 1 });
  });

  it('is always cheaper than the shop, but not free', () => {
    for (const r of RECIPE_LIST.filter((x) => MODULES[RESOURCES[x.makes].unpacks ?? ''])) {
      const { cost } = offerJob(docked({}, ALL), r.makes, 1)!;
      const shop = MODULES[RESOURCES[r.makes].unpacks!].cost;
      expect(RESOURCES[r.makes].basePrice + cost, r.makes).toBeLessThan(shop);
      expect(cost, r.makes).toBeGreaterThan(RESOURCES[r.makes].basePrice * 0.05);
    }
  });

  it('draws the tab, and folds away what nobody trades', () => {
    const none = docked({}, []);
    expect(renderWorkshopHtml(none, { item: 'plate', count: 1 }, true, newAmountState())).toContain('Research Basic Refining first');
    const before = (html: string) => html.slice(0, html.indexOf('data-fold="quiet-goods"'));
    expect(before(renderMarketTabHtml(none, newAmountState()))).not.toContain('Ferrite Plate');
    const some = docked({ plate: 2, packed_kestrel: 1 }, ALL);
    expect(before(renderMarketTabHtml(some, newAmountState()))).toContain('Ferrite Plate');
    expect(renderMarketTabHtml({ ...some, allowanceMax: 12_000, allowancePerHour: 3_000 }, newAmountState())).toContain('pay you up to 12,000 cr, refilling by 3,000 cr an hour');
    expect(renderMarketTabHtml(some, newAmountState())).not.toContain('data-sell-res="plate"');
    expect(renderWorkshopHtml(some, { item: 'plate', count: 1 }, true, newAmountState())).toContain('data-unpack="packed_kestrel"');
  });
});

describe('the workshop page', () => {
  it('puts what can be made first, and sorts the rest by what is missing', () => {
    expect(shelfOf(docked({ ferrite: 50 }, [])).locked).toContain('plate');
    const shelf = shelfOf(docked({ ferrite: 50 }, ['basic_refining']));
    expect(shelf.ready).toContain('plate');
    expect(shelf.short).toContain('glass');
    expect(shelf.locked).toContain('hull_frame');
    const broke = docked({ ferrite: 50 }, ['basic_refining']);
    expect(shelfOf({ ...broke, player: { ...broke.player, credits: 0 } }).ready).toContain('plate'); // it says what it costs
  });
  it('opens a good in place, and its fold with it', () => {
    const html = (item: 'plate' | null) => renderWorkshopHtml(docked({}, []), { item, count: 1 }, true, newAmountState());
    expect(html(null)).not.toContain('data-make-start');
    expect(html('plate')).toMatch(/data-fold="make-locked-refined" open/);
  });
});

describe('trading and moving goods at a station', () => {
  const base = docked({ ferrite: 7 }, []);
  const snap = { ...base, warehouses: { [base.currentSystemId]: { ferrite: 40 } } };
  const choice = (of: SimStateSnapshot, hasMarket = true) => getStationChoice(of, 'ferrite', hasMarket).actions;

  it('takes any whole amount that is there and fits', () => {
    const most = (of: SimStateSnapshot, hasMarket = true) => Object.fromEntries(choice(of, hasMarket).filter((a) => a.ask === undefined).map((a) => [a.id, a.most]));
    const fits = Math.floor(snap.stats.cargoCapacity / RESOURCES.ferrite.volumePerUnit);
    expect(most({ ...snap, cargoUsed: 0 })).toEqual({ sell: 47, buy: fits, store: 7, load: 40 });
    expect(most({ ...snap, cargoUsed: snap.stats.cargoCapacity, exchangeAllowance: 0 })).toEqual({ sell: 0, buy: 0, store: 7, load: 0 });
    expect(most(snap, false)).toEqual({ load: 40 });
  });
  it('buys no more than the credits allow', () => {
    const { multiplier } = snap.activeMarketPrices.ferrite!;
    const poor = { ...snap, cargoUsed: 0, player: { ...snap.player, credits: pricePurchase('ferrite', multiplier, 4).credits } };
    expect(choice(poor).find((a) => a.id === 'buy')!.most).toBe(4);
  });
  it('sells from the hold before the warehouse', () => {
    const sell = choice(snap).find((a) => a.id === 'sell')!;
    expect(sell.start).toBe(7);
    expect(sell.commands(5)).toEqual([{ type: 'SELL_CARGO', resourceId: 'ferrite', from: 'hold', units: 5 }]);
    expect(sell.commands(10)).toEqual([
      { type: 'SELL_CARGO', resourceId: 'ferrite', from: 'hold', units: 7 },
      { type: 'SELL_CARGO', resourceId: 'ferrite', from: 'warehouse', units: 3 },
    ]);
  });
  it('tells what the whole hold would bring, and what the market still takes', () => {
    const all = { ...snap, player: { ...snap.player, cargo: { ferrite: 7, relic: 1, plate: 3 } } };
    expect(sellEverything(all)).toMatchObject({ units: 7, sold: 7 });
    expect(sellEverything(all).credits).toBeGreaterThan(0);
    expect(sellEverything({ ...all, exchangeAllowance: 0 })).toEqual({ units: 7, sold: 0, credits: 0, commands: [] });
  });
  it('leaves the goods of haul jobs aboard, and says which they are', () => {
    const taken = [{ id: 'job:1', resourceId: 'ferrite', quantity: 20, loaded: 9, delivered: 4 }] as unknown as HaulJob[];
    const all = { ...snap, hauls: { offers: [], taken, record: { done: 0, missed: 0 }, proven: false, atOnce: 1 }, player: { ...snap.player, cargo: { ferrite: 7, silicate: 3 } } };
    expect(sellEverything(all)).toMatchObject({ units: 5, sold: 5, commands: [{ type: 'SELL_CARGO' }] });
    expect(sellEverything({ ...all, player: { ...all.player, cargo: { ferrite: 5 } } })).toMatchObject({ units: 0, commands: [] });
    const sell = choice(all).find((a) => a.id === 'sell')!;
    expect(sell.start).toBe(2);
    expect(sell.note).toContain('5 in your hold are for a haul job');
  });
  it('lists the hold first, then what is stored, then the rest', () => {
    const html = renderMarketTabHtml({ ...snap, warehouses: { [snap.currentSystemId]: { carbon: 5 } } }, newAmountState());
    const at = ['In your hold', 'Ferrite Ore', 'Stored here', 'Carbon', 'Traded now', 'Silicate'].map((t) => html.indexOf(t));
    expect(at).toEqual([...at].sort((a, b) => a - b));
    expect(at[0]).toBeGreaterThan(0);
  });
  it('opens one good at a time and refuses other amounts', () => {
    expect(renderMarketTabHtml(snap, newAmountState())).not.toContain('data-amount-panel');
    const html = (amount: string | null) => renderMarketTabHtml(snap, { open: 'ferrite', action: 'store', amount });
    expect(html(null).match(/data-amount-panel/g)).toHaveLength(1);
    expect(html(null)).toContain('>Store 7<');
    expect(html('3')).toContain('>Store 3<');
    for (const bad of ['', '0', '-2', '1.5', '8']) expect(html(bad)).toContain('data-amount-go="store" disabled');
  });
});

describe('the exchange', () => {
  const offer = (id: string, price: number, units: number, delivery = 0) => ({ id, systemId: 's', systemName: 'Far', ownerId: id, owner: id, price, units, delivery });
  const base = docked({ ferrite: 50 }, []);
  const here = base.currentSystemId;
  const snap: SimStateSnapshot = { ...base, warehouses: { [here]: { ferrite: 30 } }, offers: { ferrite: { buy: [offer('ann', 12, 20, 1.5), offer('colony:1', 9, 20)], sell: [offer('bo', 7, 10)] } } };

  it('sells to the best offers first, and the rest to the station, hold before warehouse', () => {
    const plan = planSale(snap, 'ferrite', 60);
    expect(plan).toMatchObject({ units: 60, offered: 40 });
    expect(plan.commands).toEqual([
      { type: 'PLACE_MARKET_ORDER', side: 'sell', resourceId: 'ferrite', price: 9, quantity: 40, immediate: true },
      { type: 'SELL_CARGO', resourceId: 'ferrite', from: 'hold', units: 10 },
      { type: 'SELL_CARGO', resourceId: 'ferrite', from: 'warehouse', units: 10 },
    ]);
    // 240 - 8 fee - 30 delivery, then 180 - 6 fee.
    expect(planSale(snap, 'ferrite', 40).credits).toBe(202 + 174);
  });
  it('sells to pilots without a limit, but to colonies and the station only within it', () => {
    expect(planSale({ ...snap, exchangeAllowance: 0 }, 'ferrite', 60)).toMatchObject({ units: 20, offered: 20 });
    expect(planSale({ ...snap, exchangeAllowance: 95 }, 'ferrite', 40).offered).toBe(30);
  });
  it('passes by the offers the pilot made', () => {
    const own = { ...snap, orders: [{ id: 'ann' }] } as unknown as SimStateSnapshot;
    expect(planSale(own, 'ferrite', 5).commands).toMatchObject([{ price: 9 }]);
  });
  it('buys what is cheaper than the station first', () => {
    const station = stationPrice(snap, 'buy', 'ferrite')!;
    expect(station).toBeGreaterThan(7);
    expect(planPurchase(snap, 'ferrite', 15, 100).commands).toEqual([
      { type: 'PLACE_MARKET_ORDER', side: 'buy', resourceId: 'ferrite', price: 7, quantity: 10, immediate: true },
      { type: 'BUY_CARGO', resourceId: 'ferrite', units: 5 },
    ]);
    expect(planPurchase(snap, 'ferrite', 15, 0).units).toBe(10); // a full hold stops only the station
  });
  it('posts an offer at the price a pilot names, and never asks for more than they can pay', () => {
    const act = (id: string, of = snap) => getStationChoice(of, 'ferrite', true).actions.find((a) => a.id === id)!;
    expect(act('ask').commands(5, 11)).toEqual([{ type: 'PLACE_MARKET_ORDER', side: 'sell', resourceId: 'ferrite', price: 11, quantity: 5 }]);
    const poor = { ...snap, player: { ...snap.player, credits: 100 } };
    expect(act('bid', poor).mostAt!(10)).toBe(9); // 1% on top
    const html = (price: string) => renderMarketTabHtml(poor, { open: 'ferrite', action: 'bid', amount: '9', price });
    expect(html('10')).toContain('>Ask for 9 at 10 cr each<');
    for (const bad of ['', '0', '500']) expect(html(bad)).toContain('data-amount-go="bid" disabled');
  });
  it('shows who pays best, and the offers that wait', () => {
    const orders = [{ id: 'mine', systemId: here, ownerId: 'me', ownerCallsign: 'Me', side: 'sell', resourceId: 'ferrite', price: 20, quantity: 9, remaining: 4, createdAtMs: 0 }] as SimStateSnapshot['orders'];
    const html = renderMarketTabHtml({ ...snap, orders }, newAmountState());
    expect(html).toContain('ann pays best');
    expect(html).toContain('data-cancel-order="mine"');
    expect(html).toContain('5 sold so far');
  });
});

describe('very large trades', () => {
  const offer = (n: number, over: object) => ({ id: `o${n}`, systemId: 'core-0', systemName: 'Cradle', ownerId: `p${n}`, owner: `P${n}`, price: 2, units: 60_000, delivery: 0, ...over });
  const action = (snap: SimStateSnapshot, id: string) => getStationChoice(snap, 'plate', true).actions.find((a) => a.id === id)!;

  it('never ask for more than the server takes at once', () => {
    for (const units of [40_000, 40_001, 60_000]) {
      const offers = { plate: { buy: [offer(1, {}), offer(2, { units })], sell: [offer(3, {}), offer(4, { units })] } };
      const snap: SimStateSnapshot = { ...docked({ plate: 150_000 }, ALL), offers };
      expect(units + 60_000 >= MOST_UNITS).toBe(true);
      for (const id of ['buy', 'sell']) {
        const a = action(snap, id);
        expect([id, a.most]).toEqual([id, MOST_UNITS]);
        expect(a.commands(a.most)).toMatchObject([{ type: 'PLACE_MARKET_ORDER', quantity: MOST_UNITS }]);
        expect(a.worth!(a.most, 0)).toContain(id === 'buy' ? '200,000' : '194,000');
      }
      expect(action(snap, 'ask').most).toBe(MOST_UNITS);
    }
  });
});
