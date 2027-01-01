import { describe, expect, it } from 'vitest';
import { newStationState, pageAbove, pageToShow, renderStationPageHtml, services, type StationPage, type StationPlace, stationTabs, type StationUi } from '../src/client-view/station-ui';
import { createInitialEmpireState } from '../src/client-view/empire-ui';
import { newFittingState } from '../src/client-view/fitting-ui';
import { newAmountState } from '../src/client-view/goods-move';
import { newHaulUiState } from '../src/client-view/haul-ui';
import { createInitialMpUiState } from '../src/client-view/mp-ui';
import { newWorkshopState } from '../src/client-view/workshop-ui';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { HullId, SimStateSnapshot } from '../src/sim-core/types';

const fresh = newGameSnapshot(42077);
const [cradle] = fresh.activeSystem.stations;
const snap: SimStateSnapshot = { ...fresh, player: { ...fresh.player, dockedStationId: cradle.id } };
const core: StationPlace = { id: cradle.id, name: cradle.name, hasMarket: true, hasShipyard: true, isCore: true };
const ui: StationUi = {
  page: 'market', state: newStationState(), move: newAmountState(), workshop: newWorkshopState(),
  fitting: newFittingState(), haul: newHaulUiState(), mp: createInitialMpUiState(), empire: createInitialEmpireState(snap.currentSystemId),
};
const online = { ...snap, multiplayer: { playerId: 'me', callsign: 'Me', peers: [], sharedStructures: [], contracts: [], bpcs: [], chat: [] } } as unknown as SimStateSnapshot;
const bare = { ...core, hasMarket: false, hasShipyard: false, isCore: false };
const PAGES: StationPage[] = ['market', 'ship', 'workshop', 'contracts', 'fitting', 'insurance', 'tuning', 'shipyard'];
const draw = (page: StationPage, of = snap, place = core) => renderStationPageHtml(page, of, place, ui);

describe('the tabs of a station', () => {
  it('are the same four everywhere, and the deck on a ship that takes guests', () => {
    const names = (place: StationPlace, of = snap) => stationTabs(of, place).map((t) => t.name);
    expect(names(core)).toEqual(['Trade', 'Ship', 'Make', 'Jobs']);
    expect(names(bare)).toEqual(names(core));
    const aboard = (hullId: HullId) => names({ ...bare, deck: true }, { ...snap, player: { ...snap.player, hullId } });
    expect(aboard('caravan')).toEqual(['Deck', 'Make']);
    expect(aboard('haven')).toEqual(['Deck']); // which has no workshop
  });

  it('lists the ships in a hangar, and lets a carrier change their parts', () => {
    const flying = (hullId: HullId) => {
      const [first] = snap.player.ships;
      const ships = [{ ...first, id: 1, chassis: hullId, carries: [2, 3] }, { ...first, id: 2, damage: 0.2 }, { ...first, id: 3, chassis: 'aegis' as const }];
      return { ...snap, player: { ...snap.player, hullId, shipId: 1, ships } };
    };
    const buttons = (html: string) => [...html.matchAll(/data-deck="(\w+)" data-ship="(\d)"/g)].map((m) => m[1] + m[2]);
    const deck = { ...bare, deck: true };
    expect(buttons(draw('deck', flying('haven'), deck))).toEqual(['parts2', 'launch2', 'parts3', 'launch3']);
    expect(buttons(draw('deck', flying('caravan'), deck))).toEqual(['launch2', 'launch3']);
    expect(draw('deck', flying('haven'), deck)).toContain('Hull 80%');
    expect(pageToShow(flying('haven'), deck, 'fitting')).toBe('fitting');
    expect(pageToShow(flying('caravan'), deck, 'fitting')).toBe('deck');
    const other = { ...ui, fitting: { ...newFittingState(), shipId: 3 } };
    expect(pageAbove('fitting', core, other.fitting)).toBe('deck');
    expect(renderStationPageHtml('fitting', flying('haven'), core, other)).toContain('data-yard="aegis"');
  });

  it('marks the ship when it is damaged or low on fuel, where that can be helped', () => {
    const badge = (of: SimStateSnapshot, place = core) => stationTabs(of, place).find((t) => t.tab === 'ship')!.badge;
    const hurt = { ...snap, player: { ...snap.player, hull: 1 } };
    expect(badge({ ...snap, player: { ...snap.player, hull: snap.stats.maxHull, fuel: snap.stats.maxFuel } })).toBe('');
    expect(badge(hurt)).not.toBe('');
    expect(badge(hurt, bare)).toBe('');
  });

  it('opens where a visit starts, and never a page that is not there', () => {
    expect(pageToShow(snap, core, null)).toBe('market');
    expect(pageToShow(snap, bare, null)).toBe('ship');
    expect(pageToShow(snap, { ...bare, deck: true }, 'market')).toBe('deck');
    expect(pageToShow(snap, bare, 'insurance')).toBe('ship');
  });

  it('leads back from a page to the tab it is behind', () => {
    expect(pageAbove('fitting', core)).toBe('ship');
    expect(pageAbove('fitting', core)).toBe('ship');
    expect(pageAbove('market', core)).toBeNull();
    expect(pageAbove('deck', { ...bare, deck: true })).toBeNull();
  });

  it('draws every page, online and off', () => {
    for (const of of [snap, online]) for (const page of PAGES) expect(draw(page, of), page).toMatch(/<\w/);
  });

  it('offers one button for repairs and fuel, or one for each when credits are short', () => {
    const ship = (over: Partial<SimStateSnapshot['player']>) => draw('ship', { ...snap, player: { ...snap.player, ...over } });
    const { maxFuel, maxHull } = snap.stats;
    expect(ship({ fuel: 1, hull: 1, credits: 1e6 })).toMatch(/btn-service[^]*Repair and refuel for/);
    expect(ship({ fuel: 1, hull: maxHull, credits: 1e6 })).toMatch(/btn-refuel/);
    expect(ship({ fuel: 1, hull: 1, credits: 10 })).toMatch(/btn-repair"[^>]*disabled[^]*btn-refuel/);
    expect(ship({ fuel: maxFuel, hull: maxHull })).toContain('Ready to fly');
    expect(draw('ship', snap, bare)).toContain('no market and no shipyard');
    expect(draw('ship', snap, bare)).not.toContain('btn-refuel');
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
