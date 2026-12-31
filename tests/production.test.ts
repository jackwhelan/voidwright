import { describe, expect, it } from 'vitest';
import { getStationChoice, newAmountState } from '../src/client-view/goods-move';
import { renderMarketTabHtml } from '../src/client-view/market-ui';
import { offerJob, renderWorkshopHtml } from '../src/client-view/workshop-ui';
import { MODULES, RESOURCES } from '../src/sim-core/catalog';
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

describe('moving goods between hold and warehouse', () => {
  it('takes any whole amount that is there and fits', () => {
    const base = docked({ ferrite: 7 }, []);
    const snap = { ...base, warehouses: { [base.currentSystemId]: { ferrite: 40 } } };
    const most = (of: SimStateSnapshot, hasMarket = true) => Object.fromEntries(getStationChoice(of, 'ferrite', hasMarket).actions.map((a) => [a.id, a.most]));
    expect(most(snap)).toEqual({ sell: 7, 'sell-stored': 40, store: 7, load: 40 });
    expect(most({ ...snap, cargoUsed: snap.stats.cargoCapacity, exchangeAllowance: 0 })).toEqual({ sell: 0, 'sell-stored': 0, store: 7, load: 0 });
    expect(most(snap, false)).toEqual({ load: 40 });
    const html = (amount: string) => renderMarketTabHtml(snap, { open: 'ferrite', amount });
    expect(html('8')).toContain('data-amount-go="store" disabled');
    expect(html('8')).not.toContain('data-amount-go="load" disabled');
    for (const bad of ['', '0', '-2', '1.5']) expect(html(bad)).toContain('data-amount-go="load" disabled');
  });
  it('offers the amount only for the good that was picked', () => {
    const snap = docked({ ferrite: 7, silicate: 2 }, []);
    expect(renderMarketTabHtml(snap, newAmountState())).not.toContain('data-amount-panel');
    const html = renderMarketTabHtml(snap, { open: 'ferrite', amount: '5' });
    expect(html).toContain('data-amount-panel="ferrite"');
    expect(html).not.toContain('data-amount-panel="silicate"');
    expect(html).toContain('Store 5');
  });
});
