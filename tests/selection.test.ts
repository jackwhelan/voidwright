import { describe, expect, it } from 'vitest';
import { flyingFactory, renderDeckHtml } from '../src/client-view/deck-ui';
import { nearby, nearbyHtml } from '../src/client-view/nearby';
import { inspectorHtml, type MapChoice, type Selection, selectInSystem, selectStar, shortCredits, stillOffered, tapBarHtml } from '../src/client-view/selection';
import { towCost } from '../src/client-view/yard-ui';
import { planRoute } from '../src/client-view/starmap';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { createStarterStationGrid } from '../src/sim-core/phase1-catalog';
import type { ModularStructure, SimStateSnapshot } from '../src/sim-core/types';

const fresh = () => structuredClone(newGameSnapshot(42077)) as SimStateSnapshot;
const MAP: MapChoice = { legs: null, road: null, confirming: false, roadWarning: null, marked: false, picking: false, via: 0 };

/** Every action button: what it does, what it says, whether it can be pressed. */
const buttons = (html: string) =>
  [...html.matchAll(/<button id="\w+?-[^"]*" data-sel-act="([^"]+)"[^>]*?( disabled)?\s*(?:aria-pressed="\w+")?>([^<]*)/g)]
    .map(([all, id, , label]) => ({ id, label, enabled: !/ disabled /.test(all) }))
    .sort((a, b) => a.id.localeCompare(b.id));

function station(snap: SimStateSnapshot): ModularStructure {
  const s = { id: 'own-1', name: 'My Yard', systemId: snap.currentSystemId, x: 300, y: 0, grid: createStarterStationGrid(), storage: {}, storageCapacity: 500, shield: 100, maxShield: 100, hasJumpRelay: true, hasMarket: true, hasShipyard: false } as unknown as ModularStructure;
  snap.structures.push(s);
  return s;
}

/** A game with one of most things that can be selected. */
function busy(): SimStateSnapshot {
  const snap = fresh();
  station(snap);
  const sys = snap.activeSystem;
  sys.wrecks.push({ id: 'wreck-1', name: 'Drone Wreck', x: 10, y: 10, cargo: { ferrite: 3 }, origin: 'drone' } as never);
  sys.derelicts.push({ id: 'der-1', name: 'Old Hulk', x: 0, y: 90, radius: 20, salvaged: true, salvageProgress: 1 } as never);
  sys.drones.push({ id: 'dr-1', name: 'Swarm Drone', variant: 'swarm', x: 50, y: 50, shield: 5, maxShield: 5, hull: 9, maxHull: 9 } as never);
  return snap;
}

describe("a friend's cruiser", () => {
  const withFriend = (hullId: string) => {
    const snap = fresh();
    snap.multiplayer = { playerId: 'me', callsign: 'Me', peers: [{ playerId: 'ann', callsign: 'Ann', hullId, x: 10, y: 10 }], sharedStructures: [] } as unknown as SimStateSnapshot['multiplayer'];
    return snap;
  };

  it('can be docked with only while they fly it', () => {
    expect(selectInSystem(withFriend('caravan'), 'aboard-ann')!.actions.map((a) => a.label)).toEqual(['Dock aboard']);
    expect(selectInSystem(withFriend('vesper'), 'aboard-ann')).toBeNull();
  });

  it('lists guests who are offline too, and can send them off', () => {
    const snap = withFriend('vesper');
    snap.player.hullId = 'caravan';
    snap.guestsAboard = [{ playerId: 'bob', callsign: 'Bob', online: false }];
    const html = renderDeckHtml(snap);
    expect(html).toContain('Guests (1 of');
    expect(html).toContain('Aboard, offline');
    expect(html).toContain('data-deck="off" data-pilot="bob"');
    expect(html).toContain('data-deck="invite" data-pilot="ann"');
  });

  it('keeps its workshop open for guests while its captain is offline', () => {
    const snap = withFriend('caravan');
    snap.player.dockedStationId = 'aboard-ann';
    snap.hostHull = 'caravan';
    const shown = flyingFactory(snap);
    expect(shown!.tiles.length).toBeGreaterThan(0);
    snap.multiplayer!.peers = [];
    expect(flyingFactory(snap)).toEqual(shown);
  });
});

it('shows what a tow costs before it is paid', () => {
  const snap = fresh();
  const at = snap.knownStars.find((s) => s.id === 'cluster-vela-0')!;
  const ship = { id: 9, chassis: 'caravan', crippled: true, place: { systemId: at.id, x: 0, y: 0 } } as never;
  expect(towCost(snap, ship)).toBe(2210); // what the server took for it
  expect(towCost(snap, { ...(ship as object), place: { systemId: 'core-0', stationId: 'station-cradle-exchange' } } as never)).toBeNull();
});

describe('what is selected', () => {
  it('offers the same on a phone and on a computer', () => {
    const snap = busy();
    const sys = snap.activeSystem;
    const ids = [sys.asteroids[0].id, sys.stations[0].id, sys.planets[0].id, 'own-1', 'wreck-1', 'der-1', 'dr-1'];
    const all: (Selection | null)[] = ids.map((id) => selectInSystem(snap, id));
    all.push(selectInSystem(snap, 'own-1', 'own-1')); // the second press takes it apart
    snap.player.dockedStationId = 'own-1';
    all.push(selectInSystem(snap, null));
    snap.player.dockedStationId = null;
    for (const star of snap.knownStars.slice(0, 8)) all.push(selectStar(snap, star, MAP));
    for (const sel of all) {
      expect(sel).not.toBeNull();
      const phone = buttons(tapBarHtml(sel!, { more: true }));
      expect(phone).toHaveLength(sel!.actions.length);
      expect(phone).toEqual(buttons(inspectorHtml(sel!, {})));
      expect(sel!.actions.filter((a) => a.place === 'main').length).toBeLessThanOrEqual(1);
      for (const a of sel!.actions) if (!a.enabled) expect(a.reason, `${sel!.title}: ${a.label}`).toBeTruthy();
    }
  });

  it('says what the class of a Hive ship makes its wreck worth', () => {
    const snap = busy();
    const fact = (id: string, label: string) => selectInSystem(snap, id)!.facts.find((f) => f.label === label)?.value;
    const drone = snap.activeSystem.drones.at(-1)!;
    expect(fact('dr-1', 'Class')).toBe('Swarm');
    drone.variant = 'sentinel';
    expect(fact('dr-1', 'Class')).toBe('Elite');
    expect(fact('dr-1', 'Its wreck')).toBe('45% chance of a part: Power Unit, Reactor Cell, Grav Coil, Rail-Pulse Turret II');
    drone.launched = true;
    expect(fact('dr-1', 'Its wreck')).toBe('Worth nothing');
    drone.variant = 'hive_heart'; // not a ship
    expect(fact('dr-1', 'Class')).toBeUndefined();
    expect(fact('wreck-1', 'If you stay')).toBeUndefined();
    Object.assign(snap.activeSystem.wrecks.at(-1)!, { search: true, more: 9, chance: 0.615 });
    expect(fact('wreck-1', 'If you stay')).toBe('8 s: 9 more Combat Data, 20 s: 62% chance of a part');
  });

  it('offers the next jump and another path when one jump will not do', () => {
    const snap = fresh();
    const here = snap.activeSystem.star;
    // Only a neighbour's neighbour is left within reach.
    const away = snap.knownStars.filter((s) => s.id !== here.id);
    snap.relayLinks = [];
    snap.knownStars = [here, { ...away[0], x: here.x + 5, y: here.y }, { ...away[1], x: here.x + 10, y: here.y }];
    for (const s of snap.knownStars) snap.chartedSystemIds.add(s.id);
    snap.stats = { ...snap.stats, jumpRangeLY: 6 };
    const far = snap.knownStars.find((s) => (planRoute(snap, s.id)?.length ?? 0) > 1)!;
    const legs = planRoute(snap, far.id)!;
    const sel = selectStar(snap, far, { ...MAP, legs, via: 1 });
    expect(sel.actions.map((a) => a.id)).toEqual(expect.arrayContaining(['route', 'path-reset', 'mark']));
    expect(sel.actions.find((a) => a.id === 'route')!.intent).toEqual({ kind: 'next-leg', to: far.id, leg: legs[0].to.id });
  });

  it('warns of a stop on the way that the ship cannot live in', () => {
    const snap = fresh();
    const here = snap.activeSystem.star;
    const away = snap.knownStars.filter((s) => s.id !== here.id);
    snap.relayLinks = [];
    const mid = { ...away[0], x: here.x + 5, y: here.y, hazardLevel: 4 };
    const end = { ...away[1], x: here.x + 10, y: here.y, hazardLevel: 1 };
    snap.knownStars = [here, mid, end];
    for (const s of snap.knownStars) snap.chartedSystemIds.add(s.id);
    const warnings = (hazardRating: number, flownPast = false) => {
      snap.stats = { ...snap.stats, jumpRangeLY: 6, hazardRating };
      const legs = planRoute(snap, end.id)!;
      expect(legs.map((l) => l.to.id)).toEqual([mid.id, end.id]);
      const road = flownPast ? { legs, distanceLY: 10, fuel: 1, seconds: 1, toll: 0, owners: [], deuterium: 0, fuelCredits: 0, tankLeft: 1 } : null;
      return selectStar(snap, end, { ...MAP, legs, road }).warnings.join();
    };
    expect(warnings(3)).toContain(`stops in ${mid.name}`);
    expect(warnings(4)).toBe('');
    expect(warnings(3, true)).toBe('');
  });

  it('does nothing with a button that no longer means the same', () => {
    const snap = fresh();
    const star = snap.knownStars.find((s) => s.id !== snap.currentSystemId)!;
    const shown = selectStar(snap, star, MAP);
    expect(stillOffered(selectStar(snap, star, MAP), shown, 'mark')?.id).toBe('mark');
    const dearer = selectStar(snap, star, MAP);
    dearer.actions = dearer.actions.map((a) => (a.intent.kind === 'jump' ? { ...a, enabled: true, intent: { ...a.intent, toll: 500 } } : a));
    expect(stillOffered(dearer, shown, 'jump')).toBeNull();
    expect(stillOffered(selectInSystem(snap, snap.activeSystem.asteroids[0].id), shown, 'mark')).toBeNull();
  });

  it('puts selling and refuelling one tap away while docked', () => {
    const snap = fresh();
    const p = snap.player;
    p.dockedStationId = snap.activeSystem.stations[0].id;
    p.cargo = {};
    p.fuel = snap.stats.maxFuel;
    const reasons = () => Object.fromEntries(selectInSystem(snap, null)!.actions.map((a) => [a.id, a.reason]));
    expect(reasons()).toMatchObject({ sell: 'Nothing to sell', refuel: 'Tank is full' });
    p.cargo = { ferrite: 20 };
    p.fuel = 10;
    expect(reasons()).toMatchObject({ sell: undefined, refuel: undefined });
  });
});

it('offers no mining to a ship that is too big for it', () => {
  const snap = busy();
  const { id } = snap.activeSystem.asteroids[0];
  expect(selectInSystem(snap, id)!.actions[0]).toMatchObject({ id: 'mine', enabled: true });
  snap.player.hullId = 'rampart';
  const sel = selectInSystem(snap, id)!;
  expect(sel.line).toContain('too big to mine');
  expect(sel.actions.map((a) => [a.id, a.place])).toEqual([['orbit', 'main']]);
});

describe('the list of what is near', () => {
  it('groups things, puts the nearest first and folds many of a kind', () => {
    const snap = busy();
    const sys = snap.activeSystem;
    sys.asteroids = [400, 200, 300].map((x, i) => ({ ...sys.asteroids[0], id: `a${i}`, x, y: 0 }));
    snap.player.x = 0;
    snap.player.y = 0;
    const groups = nearby(snap);
    expect(groups.map((g) => g.title)).toEqual(['Stations', 'Planets', 'Ships and drones', 'Asteroids', 'Wrecks']);
    const [fold] = groups[3].lines;
    expect('items' in fold && fold.items.map((i) => i.id)).toEqual(['a1', 'a2', 'a0']);
    const kind = sys.asteroids[0].resourceId;
    expect(nearbyHtml(groups, new Set(), null)).not.toContain('data-sh-sel="a0"');
    expect(nearbyHtml(groups, new Set([kind]), null)).toContain('data-sh-sel="a0"');
  });
});

it('shortens large amounts of credits', () => {
  expect([120, 999_999, 1_000_000, 1_234_567, 12_345_678, 123_456_789, 2_500_000_000].map(shortCredits)).toEqual(['120', '999,999', '1M', '1.23M', '12.3M', '123M', '2.50B']);
});
