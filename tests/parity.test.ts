/**
 * Plays one scenario through the solo engine. The Go server plays the same file in
 * server/internal/sim/parity_test.go, and both must reach the recorded results.
 *
 * After changing a rule on purpose, record new results with:
 *   npx vitest run tests/parity.test.ts -u
 */
import { describe, expect, it } from 'vitest';
import scenario from '../server/internal/sim/testdata/parity_scenario.json';
import { HULL_LIST, RESOURCE_IDS } from '../src/sim-core/catalog';
import {
  computeGridUpgradeDeltaCost,
  computeStructureSalvageRefund,
  validateModularGrid,
} from '../src/sim-core/modular';
import {
  createJumpRelayPresetGrid,
  createStarterStationGrid,
  getOutpostDeployCost,
  getOutpostUpgradeCost,
  getOutpostUpgradeMaxLevel,
  RESEARCH_LIST,
} from '../src/sim-core/phase1-catalog';
import { computeJumpDurationSec, computeShipStats } from '../src/sim-core/queries';
import { VoidwrightSim } from '../src/sim-core/simulation';
import type { GridTileType, ResourceId, SecurityZone, SimCommand, SlotType } from '../src/sim-core/types';
import { countRelics, generateArchipelago, hydrateStarSystem, isResourceMineableInSecurity } from '../src/sim-core/universe';

type Step =
  | { do: 'command'; command: Record<string, unknown> & { type: string }; refused?: boolean }
  | { do: 'wait'; seconds: number }
  | { do: 'goto'; systemId: string; stationId: string | null }
  | { do: 'setCargo'; cargo: Partial<Record<ResourceId, number>> }
  | { do: 'setCredits'; credits: number }
  | { do: 'check'; name: string };

interface Scenario {
  seed: number;
  credits: number;
  steps: Step[];
}

/** Edits a save, which is how a player's position and hold are set without flying there. */
function edit(sim: VoidwrightSim, change: (save: any) => void): VoidwrightSim {
  const save = JSON.parse(sim.exportSaveData());
  delete save.savedAtMs; // no offline catch-up
  change(save);
  return VoidwrightSim.fromSaveData(JSON.stringify(save))!;
}

function readState(sim: VoidwrightSim) {
  const snap = structuredClone(sim.getSnapshot());
  const save = JSON.parse(sim.exportSaveData());
  const p = snap.player;
  return {
    credits: p.credits,
    earned: snap.statsTracker.totalCreditsEarned,
    cargo: p.cargo,
    hull: p.hullId,
    equipped: p.equipped,
    insurance: p.insuranceTier,
    research: [...snap.unlockedResearch],
    stats: snap.stats,
    outposts: snap.outposts,
    fleet: snap.fleetShips.map(({ x: _x, y: _y, angle: _a, ...ship }) => ship),
    structures: snap.structures.map(({ id: _i, x: _x, y: _y, shield: _s, turretCooldown: _t, ...st }) => st),
    quotes: snap.activeMarketPrices,
    warehouses: snap.warehouses,
    allowance: save.exchangeAllowance,
    fleetLimit: snap.fleetLimit,
    fleetUnpaid: snap.fleetUnpaid,
    reserves: snap.oreReserves,
    markets: Object.fromEntries(Object.entries(save.markets as any).map(([id, m]: any) => [id, m.multipliers])),
  };
}

function playScenario(sc: Scenario) {
  let sim = edit(new VoidwrightSim(sc.seed), (s) => (s.player.credits = sc.credits));
  const out: Record<string, unknown> = {};
  for (const step of sc.steps) {
    switch (step.do) {
      case 'command': {
        const cmd = { ...step.command };
        if (cmd.structureId === '$last') cmd.structureId = sim.getSnapshot().structures.at(-1)!.id;
        const before = JSON.stringify(readState(sim));
        sim.dispatch(cmd as unknown as SimCommand);
        const changed = JSON.stringify(readState(sim)) !== before;
        expect(changed, `${JSON.stringify(cmd)} should ${step.refused ? 'be refused' : 'work'}`).toBe(!step.refused);
        break;
      }
      case 'wait':
        for (let i = 0; i < step.seconds; i++) sim['stepMacro'](1);
        break;
      case 'goto':
        sim = edit(sim, (s) => {
          s.currentSystemId = step.systemId;
          s.deltas[step.systemId] = { asteroidAmounts: {}, destroyedDroneIds: [], salvagedDerelictIds: [], wrecks: [], ...s.deltas[step.systemId], charted: true };
          s.player.dockedStationId = step.stationId;
        });
        break;
      case 'setCargo':
        sim = edit(sim, (s) => (s.player.cargo = step.cargo));
        break;
      case 'setCredits':
        sim = edit(sim, (s) => (s.player.credits = step.credits));
        break;
      case 'check':
        out[step.name] = readState(sim);
    }
  }
  return out;
}

const ZONES: SecurityZone[] = ['CORE', 'FRONTIER', 'DEEP_VOID'];
const SLOTS: SlotType[] = ['drive', 'tank', 'scanner', 'shield', 'mining', 'weapon'];

const GRIDS: Record<string, Record<string, GridTileType>> = {
  starter: createStarterStationGrid(),
  relay: createJumpRelayPresetGrid(),
  noPower: { '2,2': 'core', '2,1': 'shipyard', '1,2': 'turret' },
  detached: { '2,2': 'core', '0,0': 'reactor' },
  noCore: { '2,1': 'reactor' },
  twoMarkets: { '2,2': 'core', '2,1': 'reactor', '1,1': 'reactor', '1,2': 'market', '3,2': 'market' },
};

/** Costs, stats and the map, which need no time to pass. */
function readTables(seed: number) {
  const all = RESEARCH_LIST.map((r) => r.id);
  const stats: Record<string, unknown> = {};
  for (const hull of HULL_LIST) {
    for (const tier of [1, 2, 3]) {
      const equipped = Object.fromEntries(SLOTS.map((s) => [s, `${s}_t${tier}`])) as Record<SlotType, string>;
      stats[`${hull.id} t${tier}`] = computeShipStats({ hullId: hull.id, equipped }, []);
      stats[`${hull.id} t${tier} researched`] = computeShipStats({ hullId: hull.id, equipped }, all);
    }
  }
  const upgrades: Record<string, number[]> = {};
  for (const track of ['extractor', 'refinery', 'defense', 'habitat'] as const) {
    upgrades[track] = Array.from({ length: getOutpostUpgradeMaxLevel(track) }, (_, lvl) => getOutpostUpgradeCost(track, lvl));
  }
  const grids: Record<string, unknown> = {};
  for (const [name, grid] of Object.entries(GRIDS)) {
    const { valid, storageCapacity, maxShield, turretDps, hasJumpRelay, hasMarket, hasShipyard } = validateModularGrid(grid, all);
    const extra = computeGridUpgradeDeltaCost(createStarterStationGrid(), grid);
    grids[name] = {
      stats: { valid, storageCapacity, maxShield, turretDps, hasJumpRelay, hasMarket, hasShipyard },
      validWithoutResearch: validateModularGrid(grid, []).valid,
      upgradeFromStarter: { credits: extra.credits, ore: extra.ore },
      refund: computeStructureSalvageRefund(grid),
    };
  }
  const systems: Record<string, unknown> = {};
  for (const star of generateArchipelago(seed, 1).stars.values()) {
    const h = hydrateStarSystem(star);
    systems[star.id] = {
      at: [star.x, star.y],
      zone: star.security,
      hazard: star.hazardLevel,
      planets: h.planets.map((p) => [p.primaryResource, p.secondaryResource, p.richness]),
      asteroids: h.asteroids.map((a) => [a.resourceId, a.amount]),
      drones: h.drones.map((d) => [d.variant, d.x, d.fireCooldown, d.loot]),
      loot: h.derelicts.map((d) => d.loot),
    };
  }
  // The whole open map is too big to record system by system.
  const openMap: Record<string, { systems: number; relics: number }> = {};
  for (const star of generateArchipelago(seed).stars.values()) {
    const zone = (openMap[star.security] ??= { systems: 0, relics: 0 });
    zone.systems++;
    zone.relics += countRelics(hydrateStarSystem(star));
  }
  return {
    openMap,
    jumpSeconds: [0, 3, 8.5, 16, 22.7, 30, 41.3, 52.8].map((ly) => [
      computeJumpDurationSec(ly, false),
      computeJumpDurationSec(ly, true),
      computeJumpDurationSec(ly, true, true),
    ]),
    deploy: ZONES.map(getOutpostDeployCost),
    mineable: Object.fromEntries(ZONES.map((z) => [z, RESOURCE_IDS.filter((r) => isResourceMineableInSecurity(r, z))])),
    upgrades,
    stats,
    grids,
    systems,
  };
}

describe('solo and server parity', () => {
  it('reaches the recorded results', async () => {
    const got = { tables: readTables(scenario.seed), checks: playScenario(scenario as Scenario) };
    // Six decimals: the last digits of a float can differ between machines.
    const text = JSON.stringify(got, (_k, v) => (typeof v === 'number' ? Math.round(v * 1e6) / 1e6 : v), 1);
    await expect(`${text}\n`).toMatchFileSnapshot('../server/internal/sim/testdata/parity_expected.json');
  });
});
