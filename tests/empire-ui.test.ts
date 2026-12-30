import { describe, expect, it } from 'vitest';
import {
  createInitialEmpireState,
  isDockedAtShipyard,
  renderEmpireBodyHtml,
  renderFleetCommissionCardHtml,
} from '../src/client-view/empire-ui';
import { getFillableUnits, renderOrdersTabHtml } from '../src/client-view/mp-ui';
import { VoidwrightSim } from '../src/sim-core/simulation';
import type { GridTileType, MarketOrder, ResearchId, SimStateSnapshot } from '../src/sim-core/types';

describe('empire-ui docked shipyard and AI fleet commissioning', () => {
  it('detects docked shipyard accurately for player 5x5 stations and multiplayer shared stations', () => {
    const sim = new VoidwrightSim(42077);
    const internal = sim as unknown as {
      unlockedResearch: ResearchId[];
      player: { credits: number; cargo: Record<string, number>; dockedStationId: string | null };
    };
    internal.unlockedResearch.push('fleet_ai');
    internal.player.credits = 50000;
    internal.player.cargo = { ferrite: 100, silicate: 60 };

    // Build one station WITH shipyard and one station WITHOUT shipyard in core-0
    const yardGrid: Record<string, GridTileType> = { '2,2': 'core', '2,1': 'reactor', '3,2': 'shipyard' };
    const hubGrid: Record<string, GridTileType> = { '2,2': 'core', '2,1': 'reactor' };
    sim.dispatch({ type: 'BUILD_STRUCTURE', name: 'Alpha Yard', grid: yardGrid });
    sim.dispatch({ type: 'BUILD_STRUCTURE', name: 'Plain Hub', grid: hubGrid });

    const snap = sim.getSnapshot();
    const yard = snap.structures.find((s) => s.name === 'Alpha Yard')!;
    const hub = snap.structures.find((s) => s.name === 'Plain Hub')!;

    expect(isDockedAtShipyard({ ...snap, player: { ...snap.player, dockedStationId: null } })).toBe(false);
    expect(isDockedAtShipyard({ ...snap, player: { ...snap.player, dockedStationId: yard.id } })).toBe(true);
    // Even though core-0 has a Core Exchange and Alpha Yard, docking at Plain Hub itself has no shipyard
    expect(isDockedAtShipyard({ ...snap, player: { ...snap.player, dockedStationId: hub.id } })).toBe(false);

    // Public multiplayer shared structure with shipyard
    const mpSnap = {
      ...snap,
      player: { ...snap.player, dockedStationId: 'shared-yard-1' },
      multiplayer: {
        playerId: 'p2',
        callsign: 'Beta',
        onlineCount: 2,
        serverTickHz: 20,
        peers: [],
        sharedStructures: [
          {
            ...yard,
            id: 'shared-yard-1',
            ownerId: 'p1',
            ownerCallsign: 'Alpha',
            accessMode: 'PUBLIC' as const,
            tollCredits: 0,
          },
        ],
        discoveries: {},
        marketOrders: [],
        contracts: [],
        bpcs: [],
        chat: [],
      },
    };
    expect(isDockedAtShipyard(mpSnap)).toBe(true);
  });

  it('renders AI Auto-Miner, Freighter Hauler, and Patrol Escort options with research gating', () => {
    const sim = new VoidwrightSim(42077);
    const internal = sim as unknown as {
      unlockedResearch: ResearchId[];
      player: { credits: number; cargo: Record<string, number>; dockedStationId: string | null };
    };
    internal.player.credits = 50000;
    internal.player.cargo = { ferrite: 100, silicate: 60 };

    const st = createInitialEmpireState(sim.getSnapshot().currentSystemId);

    // Locked before fleet_ai research
    const lockedSnap = {
      ...sim.getSnapshot(),
      player: { ...sim.getSnapshot().player, dockedStationId: 'station-cradle-exchange' },
    };
    const lockedHtml = renderFleetCommissionCardHtml(lockedSnap, st, { showEmpireShortcuts: true });
    expect(lockedHtml).toContain('AI Auto-Miner');
    expect(lockedHtml).toContain('AI Freighter Hauler');
    expect(lockedHtml).toContain('AI Patrol Escort');
    expect(lockedHtml).toContain('Research Autonomous Fleet Cores first.');
    expect(lockedHtml).toContain('Open Research Lab');
    expect(lockedHtml).toMatch(/data-fleet-commission="1"\s+disabled/);

    // Unlocked + docked at player-built 5x5 shipyard -> enabled
    internal.unlockedResearch.push('fleet_ai');
    sim.dispatch({
      type: 'BUILD_STRUCTURE',
      name: 'Frontier Yard',
      grid: { '2,2': 'core', '2,1': 'reactor', '3,2': 'shipyard' },
    });
    const yard = sim.getSnapshot().structures[0];
    const readySnap = {
      ...sim.getSnapshot(),
      player: { ...sim.getSnapshot().player, dockedStationId: yard.id },
    };
    const readyHtml = renderFleetCommissionCardHtml(readySnap, st, { showEmpireShortcuts: true });
    expect(readyHtml).not.toContain('Research Autonomous Fleet Cores first.');
    expect(readyHtml).not.toContain('Dock at Shipyard');
    expect(readyHtml).toMatch(/data-fleet-commission="1"\s*>/);
  });

  it('defaults Target System to active Frontier system when not customized', () => {
    const sim = new VoidwrightSim(42077);
    const base = sim.getSnapshot();
    const frontierStar = base.knownStars.find((s) => s.security === 'FRONTIER')!;
    const st = createInitialEmpireState('core-0');
    const frontierSnap = {
      ...base,
      currentSystemId: frontierStar.id,
      chartedSystemIds: new Set(['core-0', frontierStar.id]),
      activeSystem: { ...base.activeSystem, star: frontierStar },
    };
    const html = renderFleetCommissionCardHtml(frontierSnap, st);
    expect(html).toContain(`<option value="${frontierStar.id}" selected>Target: ${frontierStar.name}</option>`);

    // When explicitly customized, honors chosen target
    st.fleetTargetCustomized = true;
    st.fleetTargetId = 'core-0';
    const customHtml = renderFleetCommissionCardHtml(frontierSnap, st);
    expect(customHtml).toContain(`<option value="core-0" selected>Target: Cradle Prime</option>`);
  });
});

describe('scrapping an AI ship', () => {
  const base = new VoidwrightSim(42077).getSnapshot();
  const html = (cargo: Record<string, number>, armed: boolean) => {
    const ship = {
      id: 'ship-1', name: 'Digger', role: 'miner', homeSystemId: 'core-0', targetSystemId: 'core-0', resourceId: 'ferrite',
      state: 'unloading', cycleProgress: 0, cycleDuration: 6, cargoCapacity: 45, cargo, totalCreditsGenerated: 0,
      totalUnitsMoved: 0, x: 0, y: 0, angle: 0,
    };
    const st = { ...createInitialEmpireState(), tab: 'fleet' as const, confirmScrapShipId: armed ? 'ship-1' : null };
    return renderEmpireBodyHtml({ ...base, fleetShips: [ship] } as unknown as SimStateSnapshot, st);
  };

  it('warns only when cargo would be lost', () => {
    expect(html({ ferrite: 12 }, false)).toMatch(/data-emp-decomm="ship-1" data-laden="1">Scrap</);
    expect(html({ ferrite: 12 }, true)).toContain('Scrap anyway');
    expect(html({ ferrite: 12 }, true)).toContain('destroys its cargo: 12 Ferrite');
    for (const armed of [false, true]) {
      expect(html({}, armed)).not.toContain('data-laden');
      expect(html({}, armed)).not.toContain('Scrap anyway');
    }
  });
});

describe('market orders tab', () => {
  const base = new VoidwrightSim(42077).getSnapshot();
  const order = (id: string, over: Partial<MarketOrder>): MarketOrder => ({
    id, systemId: base.currentSystemId, ownerId: 'other', ownerCallsign: 'Ann', side: 'sell',
    resourceId: 'ferrite', price: 10, quantity: 50, remaining: 50, createdAtMs: 0, ...over,
  });
  const snapWith = (credits: number, ferrite: number, marketOrders: MarketOrder[] = [], stored = 0) =>
    ({
      ...base,
      player: { ...base.player, credits, cargo: { ferrite } },
      warehouses: { [base.currentSystemId]: { ferrite: stored } },
      multiplayer: { playerId: 'me', marketOrders },
    }) as unknown as SimStateSnapshot;

  it('offers only what you can trade right now', () => {
    expect(getFillableUnits(snapWith(10_000, 60), order('a', {}))).toBe(50); // a full hold is no obstacle
    expect(getFillableUnits(snapWith(95, 0), order('a', {}))).toBe(9);
    expect(getFillableUnits(snapWith(0, 60), order('a', {}))).toBe(0);
    expect(getFillableUnits(snapWith(0, 12, [], 9), order('a', { side: 'buy' }))).toBe(21);
    expect(getFillableUnits(snapWith(0, 60), order('a', { side: 'buy', remaining: 5 }))).toBe(5);
  });

  it('lists the best offers here first, and keeps remote orders apart', () => {
    const far = base.knownStars.find((s) => s.id !== base.currentSystemId)!.id;
    const html = renderOrdersTabHtml(
      snapWith(500, 0, [
        order('there', { ownerId: 'me', systemId: far, remaining: 3 }),
        order('dear', { price: 11 }),
        order('sale', {}),
      ]),
    );
    expect(html).toContain('data-mp-cancel-ord="there"');
    expect(html).toContain('data-mp-fill-ord="sale" data-units="50"');
    expect(html.indexOf('"sale"')).toBeLessThan(html.indexOf('"dear"'));
    expect(html).toContain('(2)');
  });
});
