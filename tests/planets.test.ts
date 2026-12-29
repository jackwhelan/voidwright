import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  COLONY_EVENTS,
  createProfile,
  createSites,
  createSurface,
  createVault,
  hexDistance,
  hexNeighbors,
  PLANET_RULES,
  planetSeed,
  SITES,
  TERRAIN_BY_CHAR,
} from '../src/sim-core/planets';
import { VoidwrightSim } from '../src/sim-core/simulation';
import { generateArchipelago, hydrateStarSystem } from '../src/sim-core/universe';
import { Explorer, findPath, siteEpochMs, solveVault } from './explorer';

const realNow = VoidwrightSim.now;
beforeEach(() => (VoidwrightSim.now = () => 1000 * siteEpochMs));
afterEach(() => (VoidwrightSim.now = realNow));

const everyPlanet = () =>
  [...generateArchipelago(42077).stars.values()].flatMap((star) =>
    hydrateStarSystem(star).planets.map((planet) => ({ star, planet, profile: createProfile(planetSeed(star.seed, planet.id), planet, star.security) })),
  );

function rich(): { sim: VoidwrightSim; bot: Explorer } {
  const sim = new VoidwrightSim(42077);
  (sim as any).player.credits = 500_000;
  (sim as any).player.cargo.relic = 10;
  for (const researchId of ['outpost_automation', 'jump_relay_tech', 'colony_habitats'] as const) sim.dispatch({ type: 'RESEARCH_BLUEPRINT', researchId });
  return { sim, bot: new Explorer(sim) };
}

describe('planets', () => {
  it('every planet on the map can be landed on and settled', () => {
    const all = everyPlanet();
    const worlds = new Set(all.map((p) => p.profile.world));
    expect(worlds.size).toBe(10);
    for (const { star, planet, profile } of all.filter((_, i) => i % 7 === 0 || i < 20)) {
      const s = createSurface(profile, planet, star.security);
      expect(s.terrain).toHaveLength(s.width * s.height);
      const kinds = [...s.terrain].map((c) => TERRAIN_BY_CHAR[c]);
      expect(kinds.filter((t) => t.rough === 'L').length).toBeGreaterThan(10);
      expect(kinds.filter((t) => t.buildable).length).toBeGreaterThan(10);
      expect(createSites(profile, s, 1)).not.toEqual(createSites(profile, s, 2));
    }
  });

  it('vaults with relics stay rare', () => {
    const vaults = everyPlanet().filter((p) => p.profile.traits.includes('ruins') && p.star.security !== 'CORE').length;
    expect(vaults).toBeGreaterThan(20);
    expect(vaults).toBeLessThan(140);
  });

  it('hexes wrap east to west and neighbours agree on distance', () => {
    for (const hex of [0, 15, 16, 31, 85, 159]) {
      for (const n of hexNeighbors(hex, 16, 10)) {
        expect(hexDistance(hex, n, 16)).toBe(1);
        expect(hexNeighbors(n, 16, 10)).toContain(hex);
      }
    }
  });

  it('every vault can be won without a scratch', () => {
    for (let seed = 1; seed <= 4; seed++) {
      const path = solveVault(createVault(seed * 104729));
      expect(path, `vault ${seed}`).not.toBeNull();
      expect(path!.length).toBeLessThan(PLANET_RULES.vault.turns);
      expect(path!.length).toBeGreaterThan(10); // not a walk in the park
    }
  });

  it('a colony that is left alone only ever makes choices that cost nothing', () => {
    for (const e of Object.values(COLONY_EVENTS)) {
      const safe = e.choices[e.safe];
      expect(safe.credits ?? 0, e.id).toBe(0);
      expect(safe.ore ?? 0, e.id).toBe(0);
    }
    for (const s of Object.values(SITES)) expect(s.choices.length, s.id).toBeGreaterThan(0);
  });
});

describe('expeditions', () => {
  const planetId = 'core-0-p0';

  it('scans need the ship close by, and detailed passes run out until sites move', () => {
    const { sim, bot } = rich();
    sim.dispatch({ type: 'VIEW_PLANET', planetId });
    (sim as any).player.x = 99_999;
    sim.dispatch({ type: 'SURVEY_PLANET', planetId });
    expect(sim.getSnapshot().surface!.tiles).toMatch(/^\?+$/);

    bot.place(planetId);
    sim.dispatch({ type: 'SURVEY_PLANET', planetId, focus: 'terrain', sector: 0 }); // needs the rough scan first
    expect(sim.getSnapshot().surface!.passes).toHaveLength(0);
    sim.dispatch({ type: 'SURVEY_PLANET', planetId });
    expect(sim.getSnapshot().surface!.tiles).toMatch(/^[LHW]+$/);
    expect(sim.getSnapshot().surface!.features).toEqual({});

    for (const sector of [0, 1, 2, 0]) sim.dispatch({ type: 'SURVEY_PLANET', planetId, focus: 'signals', sector });
    sim.dispatch({ type: 'SURVEY_PLANET', planetId, focus: 'terrain', sector: 0 });
    const view = sim.getSnapshot().surface!;
    expect(view.passes).toHaveLength(3);
    expect(sim.getSnapshot().player.cargo.data).toBe(3);
    const found = Object.values(view.features);
    expect(found.length).toBeGreaterThan(0);
    expect(found.every((f) => f.site === 'signal' && !f.deposit)).toBe(true); // what a site is stays hidden

    VoidwrightSim.now = () => 1001 * siteEpochMs;
    expect(sim.getSnapshot().surface!.passes).toHaveLength(0);
    expect(sim.getSnapshot().surface!.features).toEqual({});
  });

  it('a rover brings its haul home, or loses it and pays for repairs', () => {
    const { sim, bot } = rich();
    bot.place(planetId);
    sim.dispatch({ type: 'START_EXPEDITION', planetId, hex: 0 });
    expect(sim.getSnapshot().expedition).toBeNull(); // not scanned yet
    sim.dispatch({ type: 'SURVEY_PLANET', planetId });
    const { surface, profile } = (sim as any).planetData(planetId);
    const site = [...createSites(profile, surface, 1000)].find(([hex]) => TERRAIN_BY_CHAR[surface.terrain[hex]].cost < 4)![0];

    bot.landNear(planetId, site);
    const landing = sim.getSnapshot().expedition!.landing;
    sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: 'core-1' });
    expect(sim.getSnapshot().player.jumpSpool).toBeNull();
    sim.dispatch({ type: 'MOVE_ROVER', hex: (landing + 5) % 100 }); // too far
    expect(sim.getSnapshot().expedition!.hex).toBe(landing);
    bot.drive(site);
    expect(sim.getSnapshot().expedition!.site).not.toBeNull();
    sim.dispatch({ type: 'RESOLVE_SITE', choice: 0 });
    (sim as any).expedition.haul = { ferrite: 3 };
    const ore = sim.getSnapshot().player.cargo.ferrite ?? 0;
    const credits = sim.getSnapshot().player.credits;
    bot.drive(landing);
    sim.dispatch({ type: 'END_EXPEDITION' });
    expect(sim.getSnapshot().expedition).toBeNull();
    expect(sim.getSnapshot().player.cargo.ferrite).toBe(ore + 3);
    expect(sim.getSnapshot().player.credits).toBe(credits);

    // Driving until the power runs out loses the haul but not the map.
    sim.dispatch({ type: 'START_EXPEDITION', planetId, hex: landing });
    (sim as any).expedition.haul = { ferrite: 3 };
    for (let i = 0; i < 60 && sim.getSnapshot().expedition; i++) {
      const e = sim.getSnapshot().expedition!;
      if (e.site) sim.dispatch({ type: 'RESOLVE_SITE', choice: -1 });
      const step = hexNeighbors(e.hex, surface.width, surface.height).find((h) => h !== landing && TERRAIN_BY_CHAR[surface.terrain[h]].cost <= e.power);
      if (step !== undefined) sim.dispatch({ type: 'MOVE_ROVER', hex: step });
    }
    expect(sim.getSnapshot().expedition).toBeNull();
    expect(sim.getSnapshot().player.cargo.ferrite).toBe(ore + 3);
    expect(sim.getSnapshot().player.credits).toBe(credits - PLANET_RULES.rover.repairFee);
    sim.dispatch({ type: 'VIEW_PLANET', planetId });
    expect(sim.getSnapshot().surface!.tiles).toMatch(/[^LHW?]/);
  });

  it('a vault is emptied once, and a save remembers the trip', () => {
    const { sim } = rich();
    const target = everyPlanet().find((p) => p.star.security === 'CORE' && p.profile.traits.includes('ruins'))!;
    const save = JSON.parse(sim.exportSaveData());
    save.currentSystemId = target.star.id;
    save.deltas[target.star.id] = { charted: true, asteroidAmounts: {}, destroyedDroneIds: [], salvagedDerelictIds: [], wrecks: [] };
    let bot = new Explorer(VoidwrightSim.fromSaveData(JSON.stringify(save))!);
    const id = target.planet.id;
    bot.place(id);
    bot.do({ type: 'SURVEY_PLANET', planetId: id });
    const { surface } = bot.inside.planetData(id);
    bot.landNear(id, surface.vaultHex);
    bot.drive(surface.vaultHex);
    bot.do({ type: 'RESOLVE_SITE', choice: 0 });
    expect(bot.sim.getSnapshot().expedition!.vault).not.toBeNull();

    bot = new Explorer(VoidwrightSim.fromSaveData(bot.sim.exportSaveData())!);
    bot.winVault();
    const e = bot.sim.getSnapshot().expedition!;
    expect(e.vault).toBeNull();
    expect(e.hull).toBe(PLANET_RULES.rover.hull);
    expect(e.haul.data).toBeGreaterThan(0);
    expect(findPath(surface.terrain, surface.width, surface.height, e.hex, e.landing).cost).toBeLessThanOrEqual(e.power);

    bot.drive(e.landing);
    bot.do({ type: 'END_EXPEDITION' });
    bot = new Explorer(VoidwrightSim.fromSaveData(bot.sim.exportSaveData())!);
    bot.landNear(id, surface.vaultHex);
    bot.drive(surface.vaultHex);
    bot.do({ type: 'RESOLVE_SITE', choice: 0 });
    expect(bot.sim.getSnapshot().expedition!.vault).toBeNull();
  });
});

describe('colonies', () => {
  it('needs explored ground, a free colony slot, and answers when it asks', () => {
    const { sim, bot } = rich();
    const outposts = () => sim.getSnapshot().outposts;
    sim.dispatch({ type: 'DEPLOY_OUTPOST', planetId: 'core-0-p0' });
    const id = outposts()[0].id;
    sim.dispatch({ type: 'FOUND_SETTLEMENT', outpostId: id, hex: 40 });
    expect(outposts()[0].tier).toBe('outpost');
    bot.settle('core-0-p0', id);
    expect(outposts()[0]).toMatchObject({ tier: 'colony', morale: PLANET_RULES.colony.startMorale });
    expect(outposts()[0].siteOutput).toBeGreaterThanOrEqual(100);

    const run = (hours: number) => {
      for (let i = 0; i < hours * 360; i++) (sim as any).stepMacro(10);
    };
    while (!outposts()[0].event) run(1);
    const before = outposts()[0];
    expect(before.morale).toBeLessThan(70);
    const choices = COLONY_EVENTS[before.event!.id].choices;
    (sim as any).outposts[0].storage[before.primaryResource] = 200;
    const credits = sim.getSnapshot().player.credits;
    sim.dispatch({ type: 'RESOLVE_COLONY_EVENT', outpostId: id, choice: 0 });
    expect(outposts()[0].event).toBeUndefined();
    expect(sim.getSnapshot().player.credits).toBe(credits - (choices[0].credits ?? 0));

    while (!outposts()[0].event) run(1);
    const event = outposts()[0].event!;
    (sim as any).outposts[0].morale = 90;
    run(13);
    expect(outposts()[0].event).not.toBe(event);
    expect(outposts()[0].morale).toBeLessThan(90 - 12);
  });
});
