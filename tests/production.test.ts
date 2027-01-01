import { describe, expect, it } from 'vitest';
import { getStationChoice, newAmountState } from '../src/client-view/goods-move';
import { renderMarketTabHtml, sellAllEstimate } from '../src/client-view/market-ui';
import { offerJob, renderWorkshopHtml, shelfOf } from '../src/client-view/workshop-ui';
import { MODULES, RESOURCES } from '../src/sim-core/catalog';
import { pricePurchase } from '../src/sim-core/exchange';
import { generateGalaxy, starList } from '../src/sim-core/galaxy';
import { RECIPE_LIST } from '../src/sim-core/production';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { ResearchId, SimStateSnapshot } from '../src/sim-core/types';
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

  it('draws the tab, and lists made goods in the market once you have some', () => {
    const none = docked({}, []);
    expect(renderWorkshopHtml(none, { item: 'plate', count: 1 }, true, newAmountState())).toContain('Research Basic Refining first');
    expect(renderMarketTabHtml(none, newAmountState())).not.toContain('Ferrite Plate');
    const some = docked({ plate: 2, packed_kestrel: 1 }, ALL);
    expect(renderMarketTabHtml(some, newAmountState())).toContain('Ferrite Plate');
    expect(renderMarketTabHtml({ ...some, allowanceMax: 12_000, allowancePerHour: 3_000 }, newAmountState())).toContain('up to 12,000 cr from you, refilling by 3,000 cr an hour');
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
    const most = (of: SimStateSnapshot, hasMarket = true) => Object.fromEntries(choice(of, hasMarket).map((a) => [a.id, a.most]));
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
    expect(sellAllEstimate(all)).toMatchObject({ units: 7, sold: 7 });
    expect(sellAllEstimate(all).credits).toBeGreaterThan(0);
    expect(sellAllEstimate({ ...all, exchangeAllowance: 0 })).toEqual({ units: 7, sold: 0, credits: 0 });
  });
  it('lists the hold first, then what is stored, then the rest', () => {
    const html = renderMarketTabHtml({ ...snap, warehouses: { [snap.currentSystemId]: { carbon: 5 } } }, newAmountState());
    const at = ['In your hold', 'Ferrite Ore', 'Stored here', 'Carbon', 'Everything else', 'Silicate'].map((t) => html.indexOf(t));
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
