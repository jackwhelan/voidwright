/**
 * Plays one scenario through the solo engine. The Go server plays the same file in
 * server/internal/sim/parity_test.go, and both must reach the recorded results.
 *
 * After changing a rule on purpose, record new results with:
 *   npx vitest run tests/parity.test.ts -u
 */
import { describe, expect, it } from 'vitest';
import scenario from '../server/internal/sim/testdata/parity_scenario.json';
import { HULL_LIST, MODULE_LIST, RESOURCE_IDS } from '../src/sim-core/catalog';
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
import { DRONE_TYPES, type DroneVariant } from '../src/sim-core/drones';
import { boardJobs, ENCOUNTERS, newCall } from '../src/sim-core/encounters';
import { newNest, nestSite } from '../src/sim-core/nests';
import { landmarkSpot, landmarksOf, relayGoods, traderName, traderOffers } from '../src/sim-core/landmarks';
import { createProfile, createSites, createSurface, createVault, planetSeed } from '../src/sim-core/planets';
import { computeJumpDurationSec, computeShipStats } from '../src/sim-core/queries';
import { VoidwrightSim } from '../src/sim-core/simulation';
import type { DroneEntity, GridTileType, ResourceId, SecurityZone, SimCommand, SlotType } from '../src/sim-core/types';
import { ensureRareOres, generateGalaxy, starList } from '../src/sim-core/galaxy';
import { countRelics, generateArchipelago, hydrateStarSystem, isResourceMineableInSecurity, oresIn } from '../src/sim-core/universe';
import { Explorer, siteEpochMs } from './explorer';

type Step =
  | { do: 'command'; command: Record<string, unknown> & { type: string }; refused?: boolean }
  | { do: 'wait'; seconds: number }
  | { do: 'travel'; seconds: number }
  | { do: 'orbit'; planetId: string }
  | { do: 'visit'; distance: number }
  | { do: 'goto'; systemId: string; stationId: string | null }
  | { do: 'setCargo'; cargo: Partial<Record<ResourceId, number>> }
  | { do: 'setCredits'; credits: number }
  | { do: 'setHull'; hull: number }
  | { do: 'loseShip' }
  | { do: 'fly'; name: string; seconds: number; thrust: [number, number]; aim: { angle: number | null; firing: boolean } }
  | { do: 'duel'; name: string; seconds: number; weapon: string; drones: [number, number][]; group?: DroneVariant[] }
  | { do: 'ambush' | 'convoy'; name: string; seconds: number }
  | { do: 'nest'; name: string; seconds: number; slot: number }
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
  const snap = structuredClone({ ...sim.getSnapshot(), knownStars: [], clusters: [] });
  const save = JSON.parse(sim.exportSaveData());
  const p = snap.player;
  return {
    credits: p.credits,
    earned: snap.statsTracker.totalCreditsEarned,
    cargo: p.cargo,
    hull: p.hullId,
    equipped: p.equipped,
    insurance: [p.insuranceTier, p.insuredFor, p.claimWaitSec],
    research: [...snap.unlockedResearch],
    queue: snap.researchQueue,
    jobs: snap.jobs.map(({ place: _p, ...j }) => j),
    ownedModules: p.ownedModules,
    ownedHulls: p.ownedHulls,
    tuning: p.tuning,
    oreMined: snap.statsTracker.oreMined,
    hullPoints: p.hull,
    stats: snap.stats,
    outposts: snap.outposts,
    planetInfo: snap.planetInfo,
    expedition: snap.expedition,
    planetRecords: save.planetRecords,
    vaults: Object.values(save.deltas as any).flatMap((d: any) => d.openedVaultIds ?? []),
    fleet: snap.fleetShips.map(({ x: _x, y: _y, angle: _a, ...ship }) => ship),
    structures: snap.structures.map(({ id: _i, x: _x, y: _y, shield: _s, turretCooldown: _t, ...st }) => st),
    quotes: snap.activeMarketPrices,
    warehouses: snap.warehouses,
    allowance: save.exchangeAllowance,
    fleetLimit: snap.fleetLimit,
    fleetUnpaid: snap.fleetUnpaid,
    reserves: snap.oreReserves,
    fuel: p.fuel,
    spool: p.jumpSpool && { target: p.jumpSpool.targetSystemId, fuel: p.jumpSpool.fuelCost, hull: p.jumpSpool.hullCost ?? 0, seconds: p.jumpSpool.transitDuration, stops: p.jumpSpool.stops?.map((s) => s.systemId) },
    transit: p.jumpTransit && { from: p.jumpTransit.fromSystemId, to: p.jumpTransit.targetSystemId, elapsed: p.jumpTransit.elapsed, seconds: p.jumpTransit.duration, stops: p.jumpTransit.stops?.map((s) => s.systemId) },
    systemsCharted: snap.statsTracker.systemsCharted,
    landmark: snap.landmark && { ...snap.landmark, helpers: undefined, repaired: snap.landmark.repaired || undefined, given: Object.keys(snap.landmark.given ?? {}).length ? snap.landmark.given : undefined },
    relays: snap.relayLinks,
    repairedRelays: snap.repairedRelays,
    markets: Object.fromEntries(Object.entries(save.markets as any).map(([id, m]: any) => [id, m.multipliers])),
  };
}

function playScenario(sc: Scenario) {
  VoidwrightSim.now = () => 1000 * siteEpochMs;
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
      case 'travel':
        sim['enterJumpTransit']();
        for (let i = 0; i < step.seconds; i++) {
          const jt = sim.getSnapshot().player.jumpTransit;
          if (jt && (jt.elapsed += 1) >= jt.duration && !sim['passRelay']()) sim['completeTransitArrival']();
        }
        break;
      case 'orbit':
        new Explorer(sim).place(step.planetId);
        break;
      case 'visit': {
        const spot = landmarkSpot(sim.getSnapshot().activeSystem.star);
        sim = edit(sim, (s) => Object.assign(s.player, { x: spot.x + step.distance, y: spot.y, dockedStationId: null }));
        break;
      }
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
      case 'loseShip':
        sim['handlePlayerDestroyed']('test');
        break;
      case 'setHull':
        sim = edit(sim, (s) => (s.player.hull = step.hull));
        break;
      case 'fly': {
        const s = sim as any;
        sim.dispatch({ type: 'MANUAL_THRUST', x: step.thrust[0], y: step.thrust[1] });
        sim.dispatch({ type: 'AIM', ...step.aim });
        s.activeSystem.projectiles = [];
        for (let i = 0; i < step.seconds * 20; i++) s.stepPlayerFlightAndOrders(0.05, sim.getComputedStats());
        const { vx, vy, angle, weaponCooldown, weaponHeat, overheated, coolDelay, hitDelay } = s.player;
        const shots = s.activeSystem.projectiles;
        out[step.name] = {
          vx, vy, angle, weaponCooldown, weaponHeat, overheated, coolDelay, hitDelay,
          shots: shots.length,
          lastShot: shots.length ? [shots.at(-1).vx, shots.at(-1).vy, shots.at(-1).damage, shots.at(-1).life] : null,
        };
        break;
      }
      case 'duel': {
        const s = sim as any;
        const p = s.player;
        p.equipped.weapon = step.weapon;
        Object.assign(p, {
          x: 2000, y: 0, vx: 0, vy: 0, hull: 1e6, shield: 0, weaponCooldown: 0, weaponHeat: 0, coolDelay: 0, lanceFocus: 0, overheated: false,
          manualThrust: { x: 0, y: 0 }, order: { type: 'IDLE' }, aim: { angle: 0, firing: true },
        });
        p.missiles = sim.getComputedStats().magazine;
        s.simTime = 1000;
        s.activeSystem.projectiles = [];
        s.activeSystem.wrecks = [];
        s.activeSystem.drones = step.drones.map(([x, y], i) => ({
          ...droneOf(step.group?.[i] ?? 'scout'), id: `duel-${i}`, x: 2000 + x, y,
          ...(step.group
            ? { slot: i, anchorX: 2000 + step.drones[0][0], anchorY: step.drones[0][1] }
            : { slot: 0, anchorX: 2000 + x, anchorY: y }),
        }));
        for (let i = 0; i < step.seconds * 20; i++) {
          s.stepPlayerFlightAndOrders(0.05, sim.getComputedStats());
          s.stepDronesAndProjectiles(0.05);
          s.simTime += 0.05;
        }
        out[step.name] = {
          drones: s.activeSystem.drones.map((d: any) => [d.x, d.y, d.hull, d.shield]),
          hits: 1e6 - p.hull,
          shots: s.activeSystem.projectiles.length,
          wrecks: s.activeSystem.wrecks.map((w: any) => w.cargo.data_combat),
          missiles: p.missiles,
          lanceFocus: p.lanceFocus,
          weaponHeat: p.weaponHeat,
        };
        break;
      }
      case 'ambush': {
        const s = sim as any;
        const p = place(s, 2000);
        p.ambushSystemId = s.activeSystem.star.id;
        p.ambushRisk = 0.9998;
        const risks = [];
        for (let i = 0; i < step.seconds * 20; i++) {
          if (i < 3) {
            s.raiseAmbushRisk(0.05);
            risks.push(p.ambushRisk, p.ambushIn);
          }
          s.stepPlayerFlightAndOrders(0.05, sim.getComputedStats());
          s.stepDronesAndProjectiles(0.05);
          s.stepVisitors(0.05);
          s.simTime += 0.05;
        }
        out[step.name] = { risks, drones: s.activeSystem.drones.map((d: any) => [d.variant, d.x, d.y, d.hull, d.leaveIn]), hits: 1e6 - p.hull };
        break;
      }
      case 'convoy': {
        const s = sim as any;
        place(s, 9000);
        const call = newCall(s.activeSystem, 7);
        s.calls = [call];
        const run = (seconds: number) => {
          for (let i = 0; i < seconds * 20; i++) {
            s.stepDronesAndProjectiles(0.05);
            s.stepVisitors(0.05);
            s.stepConvoy(0.05);
            s.simTime += 0.05;
          }
          return { hull: call.hull, wave: call.wave, drones: s.activeSystem.drones.map((d: any) => [d.variant, d.x, d.y]) };
        };
        const { number: _n, ...start } = structuredClone(call);
        const waves = [];
        for (let i = 0; i < call.waves; i++) {
          waves.push(run(step.seconds));
          s.activeSystem.drones = [];
        }
        call.damageDone = 100;
        run(1);
        out[step.name] = { start, waves, open: s.calls.length };
        break;
      }
      case 'nest': {
        const s = sim as any;
        const p = place(s, 9000);
        const nest = newNest(s.activeSystem, step.slot, 3);
        const start = structuredClone(nest);
        s.nests = [{ place: { number: 3, systemId: nest.systemId, returnAt: 0 }, nest, empty: 0, launchIn: 0 }];
        nest.state = 'waves';
        p.x = nest.x + 260;
        p.y = nest.y;
        const run = (seconds: number) => {
          for (let i = 0; i < seconds * 20; i++) {
            p.shield = 0;
            s.stepDronesAndProjectiles(0.05);
            s.stepVisitors(0.05);
            s.stepNest(0.05);
            s.simTime += 0.05;
          }
          const drones = s.activeSystem.drones.map((d: any) => [d.variant, d.name, d.x, d.y, d.hull]);
          return { state: nest.state, wave: nest.wave, stage: nest.stage, hull: nest.hull, hits: 1e6 - p.hull, drones };
        };
        const runs = [];
        for (let i = 0; i < nest.waves; i++) {
          runs.push(run(step.seconds));
          s.activeSystem.drones = [];
        }
        runs.push(run(step.seconds * 2));
        for (const share of [0.6, 0.3]) {
          s.activeSystem.drones[0].hull = s.activeSystem.drones[0].maxHull * share;
          runs.push(run(step.seconds));
        }
        nest.damageDone = nest.damageNeed;
        s.activeSystem.drones.shift();
        run(1);
        out[step.name] = { start, runs, left: s.activeSystem.drones.length, beaten: s.nests[0].nest === null };
        break;
      }
      case 'check':
        out[step.name] = readState(sim);
    }
  }
  return out;
}

/** Puts the pilot far out with nothing else around. */
function place(s: any, x: number) {
  const p = Object.assign(s.player, {
    x, y: 0, vx: 0, vy: 0, hull: 1e6, shield: 0, weaponCooldown: 0, weaponHeat: 0, coolDelay: 0, overheated: false,
    manualThrust: { x: 0, y: 0 }, order: { type: 'IDLE' }, aim: null, dockedStationId: null,
  });
  s.simTime = 1000;
  Object.assign(s.activeSystem, { projectiles: [], wrecks: [], drones: [] });
  return p;
}

function droneOf(variant: DroneVariant): Omit<DroneEntity, 'id' | 'x' | 'y' | 'anchorX' | 'anchorY'> {
  const d = DRONE_TYPES[variant];
  return {
    name: 'Drone', variant, vx: 0, vy: 0, angle: 0, patrolRadius: 80, aggroRange: d.aggroRange, hull: d.hull, maxHull: d.hull, shield: d.shield,
    maxShield: d.shield, dps: d.dps, weaponRange: d.weaponRange, fireCooldown: 0, speed: d.speed, loot: {},
  };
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
function readLandmarks(seed: number) {
  const { sites, nebulae, clouded } = landmarksOf(seed);
  const { stars } = generateGalaxy(seed);
  const ids = [...sites.keys()].sort();
  return {
    count: ids.length,
    clouded: clouded.size,
    nebulae: nebulae.length,
    first: nebulae.slice(0, 5),
    sites: ids.filter((_, i) => i % 10 === 0).map((id) => {
      const star = stars.get(id)!;
      const { x, y } = landmarkSpot(star);
      return { id, kind: sites.get(id), x, y, goods: relayGoods(star), name: traderName(star), offers: traderOffers(star, 20000 + ids.length) };
    }),
  };
}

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
  for (const m of MODULE_LIST.filter((m) => m.slot === 'weapon')) {
    const equipped = { ...Object.fromEntries(SLOTS.map((s) => [s, `${s}_t1`])), weapon: m.id } as Record<SlotType, string>;
    stats[`weapon ${m.id}`] = computeShipStats({ hullId: 'vesper', equipped }, []);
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
      planets: h.planets.map((p) => [p.primaryResource, p.secondaryResource, p.richness, p.orbitRadius]),
      asteroids: h.asteroids.map((a) => [a.resourceId, a.amount]),
      drones: h.drones.map((d) => [d.id, d.variant, d.slot, d.x, d.y, d.fireCooldown, d.maxHull, d.maxShield, d.loot]),
      loot: h.derelicts.map((d) => d.loot),
    };
  }
  const ground: Record<string, unknown> = {};
  for (const star of generateArchipelago(seed, 1).stars.values()) {
    if (star.security !== 'CORE') continue;
    for (const planet of hydrateStarSystem(star).planets) {
      const p = createProfile(planetSeed(star.seed, planet.id), planet, star.security);
      const s = createSurface(p, planet, star.security);
      const numbers = (m: Iterable<number>) => [...m].sort((a, b) => a - b).join();
      ground[planet.id] = {
        climate: [p.world, p.gravity, p.temperature, p.water, p.atmosphere, p.radiation, p.stability, p.habitability, p.width, p.height, p.risk],
        traits: p.traits,
        effects: p.effects,
        terrain: s.terrain,
        deposits: [...s.deposits].sort((a, b) => a[0] - b[0]).map(([h, d]) => `${h}:${d.resourceId}:${d.size}`).join(),
        vents: numbers(s.vents),
        fertile: numbers(s.fertile),
        vault: s.vaultHex ?? -1,
        sites: Object.fromEntries(createSites(p, s, 1000)),
      };
    }
  }
  // The whole open map is too big to record system by system.
  const openMap: Record<string, { systems: number; relics: number }> = {};
  for (const star of generateArchipelago(seed).stars.values()) {
    const zone = (openMap[star.security] ??= { systems: 0, relics: 0 });
    zone.systems++;
    zone.relics += countRelics(hydrateStarSystem(star));
  }
  // Every hundredth system of the galaxy, and one number for all of them.
  const everyStar = starList(generateGalaxy(seed)).slice().sort((a, b) => (a.id < b.id ? -1 : 1));
  const galaxy = {
    systems: everyStar.length,
    clusters: generateGalaxy(seed).clusters.length,
    sum: Math.round(everyStar.reduce((n, s) => n + Math.abs(s.x) + Math.abs(s.y) + s.hazardLevel, 0)),
    samples: Object.fromEntries(
      everyStar
        .filter((_, i) => i % 100 === 0)
        .map((s) => {
          const h = hydrateStarSystem(s);
          return [
            s.id,
            [s.name, s.x, s.y, s.region ?? '', s.trait ?? '', s.hazardType, s.hazardLevel, countRelics(h), h.drones.map((d) => d.variant).join(),
              h.asteroids.map((a) => `${a.resourceId}:${a.maxAmount}`).join(), h.planets.map((p) => `${p.primaryResource}:${p.secondaryResource}`).join()],
          ];
        }),
    ),
  };
  return {
    openMap,
    galaxy,
    nests: ENCOUNTERS.nest.slots.map((_, slot) =>
      Array.from({ length: 6 }, (_, n) => nestSite(seed, slot, n, generateArchipelago(seed).stars.values(), [])),
    ),
    landmarks: readLandmarks(seed),
    boards: Array.from({ length: 12 }, (_, day) => boardJobs(seed, 20000 + day).map((j) => j.title)),
    jumpSeconds: [0, 3, 8.5, 16, 22.7, 30, 41.3, 52.8, 100, 150].map((ly) => [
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
    ground,
    vaults: [1, 2, 3, 4, 5, 6].map(createVault),
    rareOres: Array.from({ length: 16 }, (_, s) => {
      const { stars } = generateArchipelago(s);
      ensureRareOres(stars);
      return [...stars.values()].filter((x) => x.extraOres).sort((a, b) => (a.id < b.id ? -1 : 1)).map((x) => `${x.id}:${x.extraOres![0]}:${oresIn(x)[0]}`);
    }),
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
