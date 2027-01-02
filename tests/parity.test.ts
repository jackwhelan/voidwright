/**
 * The rules live on the server (server/internal/sim). The client keeps the formulas that the map and the
 * menus need, and this holds them to the results that `TestRecordedResults` records there.
 */
import { suggestedPay } from '../src/sim-core/hauls';
import { describe, expect, it } from 'vitest';
import recorded from '../server/internal/sim/testdata/parity_expected.json';
import scenario from '../server/internal/sim/testdata/parity_scenario.json';
import { BUILDINGS, getBuildingCost, getMoveCost, getRefund, getRoadCost, getStageCost } from '../src/sim-core/buildings';
import { HULL_LIST, MODULE_LIST, RESOURCE_IDS } from '../src/sim-core/catalog';
import { CREW_HABITS, CREW_PLACES, crewChoiceCost, crewChoices, crewMoveCost, crewOdds, crewRisk } from '../src/sim-core/crew';
import type { Expedition } from '../src/sim-core/expedition';
import { ensureRareOres, generateGalaxy, starList } from '../src/sim-core/galaxy';
import { landmarksOf, withSky } from '../src/sim-core/landmarks';
import { computeGridUpgradeDeltaCost, computeStructureSalvageRefund, validateModularGrid } from '../src/sim-core/modular';
import {
  createJumpRelayPresetGrid,
  createStarterStationGrid,
  getOutpostDeployCost,
  getSettlementCost,
  getOutpostUpgradeCost,
  getOutpostUpgradeMaxLevel,
  RESEARCH_LIST,
} from '../src/sim-core/phase1-catalog';
import { createProfile, planetSeed, TERRAIN } from '../src/sim-core/planets';
import { computeJumpDurationSec, computeShipStats } from '../src/sim-core/queries';
import { shipsFromModules } from '../src/sim-core/ships';
import type { ActiveSystemState, GridTileType, SecurityZone, SkyChange, SlotType } from '../src/sim-core/types';
import { generateArchipelago, hydrateStarSystem, isResourceMineableInSecurity, oresIn } from '../src/sim-core/universe';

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

const countRelics = (sys: ActiveSystemState): number => [...sys.derelicts, ...sys.drones].reduce((n, d) => n + (d.loot.relic ?? 0), 0);

function readLandmarks(seed: number, changes: SkyChange[] = []) {
  const { sites, nebulae, clouded } = withSky(landmarksOf(seed), seed, changes);
  const ids = [...sites.keys()].sort();
  return {
    count: ids.length,
    clouded: clouded.size,
    nebulae: nebulae.length,
    first: nebulae.slice(0, 5),
    sites: ids.filter((_, i) => i % 10 === 0).map((id) => ({ id, kind: sites.get(id) })),
  };
}

/** One of each thing that an event can leave, at the first stars of the Deep Void far from Cradle. skyChanges in parity_test.go does the same. */
function skyChanges(seed: number): SkyChange[] {
  const wild = [...generateGalaxy(seed).stars.values()].filter((s) => s.security === 'DEEP_VOID' && Math.hypot(s.x, s.y) > 120).map((s) => s.id).sort();
  return (['black_hole', 'nebula', 'ice', 'colony'] as const).map((kind, i) => ({ systemId: wild[i * 7], kind, name: `Left ${i}`, radiusLY: kind === 'nebula' ? 25 : undefined, atMs: 0 }));
}

function readTables(seed: number) {
  const all = RESEARCH_LIST.map((r) => r.id);
  const stats: Record<string, unknown> = {};
  for (const hull of HULL_LIST) {
    for (const tier of [1, 2, 3]) {
      const equipped = Object.fromEntries(SLOTS.map((s) => [s, `${s}_t${tier}`])) as Record<SlotType, string>;
      stats[`${hull.id} t${tier}`] = computeShipStats(shipsFromModules({ hullId: hull.id, equipped }).ships[0]);
      stats[`${hull.id} t${tier} researched`] = computeShipStats(shipsFromModules({ hullId: hull.id, equipped }).ships[0], {}, all);
    }
  }
  for (const m of MODULE_LIST.filter((m) => m.slot === 'weapon')) {
    const equipped = { ...Object.fromEntries(SLOTS.map((s) => [s, `${s}_t1`])), weapon: m.id } as Record<SlotType, string>;
    stats[`weapon ${m.id}`] = computeShipStats(shipsFromModules({ hullId: 'vesper', equipped }).ships[0]);
  }
  for (const hull of HULL_LIST) {
    // One weapon, then lasers and tanks everywhere, from the worst to the best.
    const mounts = Array.from({ length: hull.mounts }, (_, i) => (i === hull.mounts - 1 ? 'lance_t2' : `mining_t${(i % 4) + 1}`));
    const bays = Array.from({ length: hull.bays }, (_, i) => `tank_t${(i % 2) + 2}`);
    stats[`${hull.id} full`] = computeShipStats({ chassis: hull.id, core: {}, mounts, bays });
    // Weapons of every type and tier.
    const parts = ['armour_t1', 'armour_t3', 'hold_t3', 'thrusters_t2', 'thrusters_t3', 'booster_t2', 'booster_t1', 'armour_t2'];
    const guns = ['weapon_t1', 'missiles_t3', 'railgun_t3', 'weapon_t2', 'lance_t1'];
    stats[`${hull.id} armed`] = computeShipStats({ chassis: hull.id, core: {}, mounts: guns.slice(0, hull.mounts), bays: (hull.bays < 5 ? parts.slice(2) : parts).slice(0, hull.bays) }, { auxiliary: 'aux_plating' });
    stats[`${hull.id} warded`] = computeShipStats({ chassis: hull.id, core: {}, mounts: guns.slice(0, hull.mounts), bays: ['ward_t2', 'ward_t3'] }, { auxiliary: 'aux_plating' });
  }
  const upgrades: Record<string, number[]> = {};
  for (const track of ['extractor', 'refinery', 'defense'] as const) {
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
      ground[planet.id] = {
        climate: [p.world, p.gravity, p.temperature, p.water, p.atmosphere, p.radiation, p.stability, p.habitability, p.width, p.height, p.risk],
        traits: p.traits,
        effects: p.effects,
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
  const habits = Object.keys(CREW_HABITS);
  const crew = Object.fromEntries([['geologist', 'engineer', 'medic'], ['guard', 'pilot'], ['medic']].map((roles, n) => {
    const e = {
      maxHull: 5, items: { climbing: n % 2 },
      crew: roles.map((role, i) => ({ id: i, name: '', role, habit: habits[(i + 3 * n) % habits.length], face: 0, trips: 0, skill: 1 + ((i + n) % 3), hurt: n === 0 && i === 2, ...(n === 1 && (i ? { more: ['lucky'] } : { friends: [{ id: 1, name: '' }] })) })),
    } as unknown as Expedition;
    return [roles.join(' '), {
      moves: Object.fromEntries(TERRAIN.map((t) => [t.id, crewMoveCost(e, t)])),
      choices: Object.fromEntries(Object.keys(CREW_PLACES).map((id) => [id, crewChoices(id).map((c) => [crewOdds(e, c), crewRisk(e, c), crewChoiceCost(e, c)])])),
    }];
  }));
  return {
    crew,
    openMap,
    galaxy,
    landmarks: readLandmarks(seed),
    skyLandmarks: readLandmarks(seed, skyChanges(seed)),
    jumpSeconds: [0, 3, 8.5, 16, 22.7, 30, 41.3, 52.8, 100, 150].map((ly) => [
      computeJumpDurationSec(ly, false),
      computeJumpDurationSec(ly, true),
      computeJumpDurationSec(ly, true, true),
    ]),
    deploy: ZONES.map(getOutpostDeployCost),
    town: {
      road: getRoadCost(113, 0.85), stage: getStageCost(2, 113, 0.85),
      ...Object.fromEntries(BUILDINGS.map((def) => [def.id, [1, 2, 3].map((level) => {
        const { credits, goods } = getBuildingCost(def, level, 113, 0.85);
        return [credits, Object.values(goods).reduce((sum, n) => sum + n, 0), getMoveCost(def, level, 113, 0.85), getRefund(def, level, 113, 0.85)];
      })])),
    },
    found: Array.from({ length: 25 }, (_, n) => getSettlementCost(80 + n * 3, 0.85, n, n * 83)),
    mineable: Object.fromEntries(ZONES.map((z) => [z, RESOURCE_IDS.filter((r) => isResourceMineableInSecurity(r, z))])),
    upgrades,
    haulPay: Object.fromEntries((['food', 'cobalt', 'packed_freighter'] as const).map((id) => [
      id,
      [suggestedPay(id, 1, 5, 0), suggestedPay(id, 90, 30, 1), suggestedPay(id, 91, 412.7, 5)],
    ])),
    stats,
    grids,
    systems,
    ground,
    rareOres: Array.from({ length: 16 }, (_, s) => {
      const { stars } = generateArchipelago(s);
      ensureRareOres(stars);
      return [...stars.values()].filter((x) => x.extraOres).sort((a, b) => (a.id < b.id ? -1 : 1)).map((x) => `${x.id}:${x.extraOres![0]}:${oresIn(x)[0]}`);
    }),
  };
}

/** Lists where `got` strays from what is recorded. The server records more than the client works out. */
function strays(got: unknown, want: unknown, at = ''): string[] {
  if (typeof got === 'number' && typeof want === 'number' && Math.abs(got - want) <= 2e-6) return [];
  if (Array.isArray(got) && Array.isArray(want) && got.length === want.length) return got.flatMap((g, i) => strays(g, want[i], `${at}/${i}`));
  if (got && want && typeof got === 'object' && typeof want === 'object' && !Array.isArray(got)) {
    return Object.entries(got).flatMap(([k, g]) => strays(g, (want as Record<string, unknown>)[k], `${at}/${k}`));
  }
  return got === want ? [] : [`${at}: ${JSON.stringify(got)}, recorded ${JSON.stringify(want)}`];
}

describe("the client's formulas and map", () => {
  const got = JSON.parse(JSON.stringify(readTables(scenario.seed))) as Record<string, unknown>;
  it('compare everything the server records, but for what only it works out', () => {
    expect([...Object.keys(got), 'boards', 'nests', 'vaults'].sort()).toEqual(Object.keys(recorded.tables).sort());
  });
  for (const [name, table] of Object.entries(got)) {
    it(`match the server: ${name}`, () => {
      expect(Object.keys(table as object).length).toBeGreaterThan(0);
      expect(strays(table, (recorded.tables as Record<string, unknown>)[name]).slice(0, 20)).toEqual([]);
    });
  }
});
