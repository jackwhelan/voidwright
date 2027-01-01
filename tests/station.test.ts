import { describe, expect, it } from 'vitest';
import { newStationState, pageToShow, renderStationHomeHtml, renderStationPageHtml, services, type StationPlace, stationPages, type StationUi } from '../src/client-view/station-ui';
import { createInitialEmpireState } from '../src/client-view/empire-ui';
import { newFittingState } from '../src/client-view/fitting-ui';
import { newAmountState } from '../src/client-view/goods-move';
import { newHaulUiState } from '../src/client-view/haul-ui';
import { createInitialMpUiState } from '../src/client-view/mp-ui';
import { newWorkshopState } from '../src/client-view/workshop-ui';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { SimStateSnapshot } from '../src/sim-core/types';

const fresh = newGameSnapshot(42077);
const [cradle] = fresh.activeSystem.stations;
const snap: SimStateSnapshot = { ...fresh, player: { ...fresh.player, dockedStationId: cradle.id } };
const core: StationPlace = { id: cradle.id, name: cradle.name, hasMarket: true, hasShipyard: true, isCore: true };
const ui: StationUi = {
  tab: 'home', wide: false, state: newStationState(), move: newAmountState(), workshop: newWorkshopState(),
  fitting: newFittingState(), haul: newHaulUiState(), mp: createInitialMpUiState(), empire: createInitialEmpireState(snap.currentSystemId),
};
const tabs = (of: SimStateSnapshot, place: StationPlace) => stationPages(of, place, ui).map((p) => p.tab);
const online = { ...snap, multiplayer: { playerId: 'me', callsign: 'Me', peers: [], sharedStructures: [], marketOrders: [], contracts: [], bpcs: [], chat: [] } } as unknown as SimStateSnapshot;

describe('the home of a station', () => {
  it('lists only the pages there are', () => {
    expect(tabs(snap, core)).toEqual(['market', 'contracts', 'fitting', 'shipyard', 'workshop', 'insurance']);
    expect(tabs(online, core)).toContain('orders');
    const bare = { ...core, hasMarket: false, hasShipyard: false, isCore: false };
    expect(tabs(snap, bare)).toEqual(['contracts', 'workshop']);
    expect(renderStationHomeHtml(snap, bare, stationPages(snap, bare, ui), null)).toContain('no market and no shipyard');
    expect(renderStationHomeHtml(snap, bare, stationPages(snap, bare, ui), null)).not.toContain('btn-refuel');
    expect(tabs(online, { ...bare, deck: true })).toEqual(['deck', 'workshop']);
  });

  it('shows the home alone on a phone, and beside a page where there is room', () => {
    const pages = stationPages(snap, core, ui);
    expect(pageToShow(pages, 'home', false)).toBeNull();
    expect(pageToShow(pages, 'home', true)?.tab).toBe('market');
    expect(pageToShow(pages, 'orders', false)).toBeNull(); // not here
  });

  it('draws every page, online and off', () => {
    for (const of of [snap, online]) for (const { tab } of stationPages(of, core, ui)) expect(renderStationPageHtml(tab, of, core, ui), tab).toMatch(/<\w/);
  });

  it('says what fuel and repairs cost, or why not', () => {
    const with_ = (over: Partial<SimStateSnapshot['player']>) => services({ ...snap, player: { ...snap.player, ...over } });
    const { maxFuel, maxHull } = snap.stats;
    expect(with_({ fuel: maxFuel, hull: maxHull })).toMatchObject({ fuel: { can: false, note: 'Tank is full' }, hull: { can: false, note: 'No damage' } });
    expect(with_({ fuel: 0, hull: 1, credits: 1e6 })).toMatchObject({ fuel: { can: true }, hull: { can: true } });
    const poor = with_({ fuel: 0, hull: 1, credits: 10 });
    expect(poor.fuel.can).toBe(true); // as much as they can pay for
    expect(poor.fuel.cost).toBeLessThanOrEqual(10);
    expect(poor.hull).toMatchObject({ can: false, note: 'You have 10 cr' });
  });
});
