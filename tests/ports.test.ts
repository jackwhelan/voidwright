import { describe, expect, it } from 'vitest';
import { CITY_KEY, getTradeChoice } from '../src/client-view/goods-move';
import { haulBar, newHaulUiState, nextStep, ownHauls, renderHaulsHtml } from '../src/client-view/haul-ui';
import { nearby } from '../src/client-view/nearby';
import { vesselSpots } from '../src/client-view/renderer';
import { activityText, selectInSystem } from '../src/client-view/selection';
import { wagesOf } from '../src/client-view/colony-ui';
import { TOWN } from '../src/sim-core/buildings';
import type { SurfaceView } from '../src/sim-core/expedition';
import { haulGoods, passengerRoom } from '../src/sim-core/hauls';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { TERRAIN } from '../src/sim-core/planets';
import { PORTS, portHexes, portId, portPlace, portSpots, visitors, visitorWages } from '../src/sim-core/ports';
import { allStations, portsOn } from '../src/sim-core/queries';
import type { HaulJob, OutpostState, SharedModularStructure, SimStateSnapshot } from '../src/sim-core/types';

const supplied = { life_support: 1, food: 1, consumer_goods: 1, medicine: 1 };
const city = { id: 'op-1', tier: 'colony', hex: 70, stage: 2, population: 1000, morale: 80, supplied, storage: { ferrite: 20 }, storageCapacity: 500, port: { hex: 73, level: 2 } } as unknown as OutpostState;

/** A game with a spaceport on the first planet: the pilot's own, or that of a Town run by the game. */
function game(own: boolean): { snap: SimStateSnapshot; planet: string; id: string } {
  const snap = structuredClone(newGameSnapshot(42077)) as SimStateSnapshot;
  const planet = snap.activeSystem.planets[0].id;
  const id = portId(planet, 70);
  const port = { id, name: 'Salt Hearth Spaceport', systemId: snap.currentSystemId, planetId: planet, level: 2, x: 0, y: 0, grid: {}, storage: {}, hasMarket: true, ownerId: own ? 'me' : 'npc', ownerCallsign: 'Salt Hearth', accessMode: 'PUBLIC', tollCredits: 0 } as unknown as SharedModularStructure;
  snap.gameStations = [port];
  if (own) snap.outposts = [{ ...city, planetId: planet, planetName: 'Salt', systemId: snap.currentSystemId } as OutpostState];
  return { snap, planet, id };
}
const labels = (snap: SimStateSnapshot, id: string) => selectInSystem(snap, id)!.actions.map((a) => a.label);

describe('a spaceport', () => {
  it('has an ID that names its planet and Hub', () => {
    expect(portPlace(portId('core-0-p1', 238))).toEqual({ planetId: 'core-0-p1', hub: 238 });
  });

  it('has a cruiser whose pilot landed wait beside the planet, wherever that is now', () => {
    const { snap, id } = game(true);
    const sys = snap.activeSystem;
    const pl = sys.planets[0];
    sys.vessels = [{ id: 'v1', hullId: 'rampart', stationId: id, x: 0, y: 0, angle: 0 }] as unknown as typeof sys.vessels;
    const [v] = vesselSpots(sys);
    const away = Math.hypot(v.x - Math.cos(pl.orbitAngle) * pl.orbitRadius, v.y - Math.sin(pl.orbitAngle) * pl.orbitRadius);
    expect(away).toBeGreaterThan(pl.radius);
    expect(away).toBeLessThan(pl.radius + 400);
  });

  it('is on its planet, and not among the stations in space', () => {
    const { snap, planet, id } = game(false);
    expect(allStations(snap)).toEqual([]);
    expect(portsOn(snap, planet).map((s) => s.id)).toEqual([id]);
    expect(labels(snap, planet)[0]).toBe('Land');
    expect(labels(snap, id)[0]).toBe('Land'); // the planet stays selected after taking off
    expect(nearby(snap).find((g) => g.title === 'Planets')!.lines[0]).toMatchObject({ item: { act: { label: 'Land' } } });
    snap.player.order = { type: 'DOCK', targetId: id };
    expect(activityText(snap)).toBe('Flying down to land');
  });

  it('is left by taking off', () => {
    const { snap, planet, id } = game(true);
    snap.player.dockedStationId = id;
    const here = selectInSystem(snap, null)!;
    expect(here.title).toBe('Salt Hearth Spaceport');
    expect(here.actions.map((a) => a.label)).toEqual(['Open Spaceport', 'Take off', 'Sell hold', 'Refuel']);
    expect(labels(snap, planet)).not.toContain('Land');
  });

  it('lets its owner move goods between the city and their warehouse', () => {
    const { snap, id } = game(true);
    snap.warehouses = { [snap.currentSystemId]: { ferrite: 7 } };
    expect(getTradeChoice(snap, `${CITY_KEY}ferrite`, true)).toBeNull();
    snap.player.dockedStationId = id;
    const { actions } = getTradeChoice(snap, `${CITY_KEY}ferrite`, true)!;
    expect(actions.map((a) => a.most)).toEqual([20, 7]);
    expect(actions.flatMap((a) => a.commands(5))).toEqual([
      { type: 'MOVE_AT_PORT', resourceId: 'ferrite', units: 5, toCity: false }, { type: 'MOVE_AT_PORT', resourceId: 'ferrite', units: 5, toCity: true },
    ]);
  });

  it('takes what its people need even when the city is full', () => {
    const { snap, id } = game(true);
    const [op] = snap.outposts;
    Object.assign(op, { storageCapacity: 10, storage: { ferrite: 20 }, population: 1500 });
    snap.warehouses = { [snap.currentSystemId]: { food: 999, silicate: 9 } };
    snap.player.dockedStationId = id;
    const into = (good: string) => getTradeChoice(snap, `${CITY_KEY}${good}`, true)!.actions.find((a) => a.id === 'to-city')!;
    expect(into('food').most).toBeGreaterThan(0);
    expect(into('silicate').most).toBe(0);
  });

  it('draws visitors only to a colony that is in order, and they raise its wages', () => {
    expect(visitors(city)).toBe(2);
    expect(visitorWages(city)).toBe(PORTS.wages[1]);
    expect(visitors({ ...city, neglect: 51 })).toBe(0);
    expect(visitors({ ...city, supplied: {} })).toBe(0);
    const { snap } = game(true);
    snap.planetInfo = { [snap.outposts[0].planetId]: { world: 'Rocky Barren', effects: { wages: 100, output: 100 } } } as never;
    const works = { levels: 0 } as never;
    const [op] = snap.outposts;
    const plain = wagesOf(snap, { ...op, works, port: undefined });
    expect(plain).toBeGreaterThan(0);
    expect(wagesOf(snap, { ...op, works }) / plain).toBeCloseTo(1 + PORTS.wages[1]);
  });

  it('may lie up to two hexes past the border, on seven free hexes that touch the town', () => {
    const land = TERRAIN.find((x) => x.buildable)!.char;
    const v = { width: 24, height: 20, tiles: land.repeat(480), features: {}, settlements: [{ hex: 250, buildings: [{ hex: 251 }], roads: [] }] } as unknown as SurfaceView;
    const town = { ...city, hex: 250, port: undefined, buildings: [{ hex: 251, kind: 'generator', level: 3 }] } as unknown as OutpostState;
    const spots = portSpots(town, v);
    expect(spots.has(248)).toBe(true); // touches the Hub
    for (const hex of spots) for (const used of [250, 251]) expect(portHexes(hex, 24, 20)).not.toContain(used);
    const far = TOWN.stages[2].border + PORTS.past;
    const road = Array.from({ length: far - 2 }, (_, i) => 249 - i);
    const out = portSpots({ ...town, roads: road }, v);
    expect(out.has(250 - far)).toBe(true);
    expect(out.has(250 - far - 1)).toBe(false);
    expect(portSpots({ ...town, stage: PORTS.stage - 1 }, v).size).toBe(0);
    expect(portSpots({ ...town, port: { hex: 1, level: 1 } }, v).size).toBe(0);
    expect(TOWN.stages[PORTS.stage].name).toBe('Town');
  });
});

describe('passengers', () => {
  const trip: HaulJob = { id: 'trip:1', fromSystemId: 'core-9', toSystemId: 'core-0', from: 'Long Bridge Spaceport', to: 'Salt Hearth Spaceport', quantity: 6, loaded: 6, delivered: 0, rewardCredits: 227, group: 'A wedding party' };
  const aboard = (at: string, toStationId: string) => {
    const { snap } = game(false);
    return { ...snap, currentSystemId: at, hauls: { offers: [], taken: [{ ...trip, toStationId }], record: { done: 0, missed: 0 }, proven: false, atOnce: 1 } } as SimStateSnapshot;
  };
  const { id, snap: start } = game(false);

  it('take room in the hold, but are no goods', () => {
    const snap = aboard('core-0', id);
    expect(passengerRoom(snap)).toBe(30);
    expect(haulGoods(snap)).toEqual({});
  });

  it('are flown to their system and landed there', () => {
    const step = (snap: SimStateSnapshot) => nextStep(snap, ownHauls(snap)[0]);
    expect(step(aboard('core-9', id))).toEqual({ what: 'go', to: 'core-0' });
    const here = aboard(start.currentSystemId, id);
    expect(step(here)).toEqual({ what: 'land' });
    expect(haulBar(here, new Set())).toMatchObject({ action: 'Land there' });
    expect(step(aboard(start.currentSystemId, 'port:gone:1'))).toMatchObject({ what: 'stuck' });
  });

  it('are offered only to a ship with room for them', () => {
    const { snap } = game(false);
    snap.hauls = { offers: [trip], taken: [], record: { done: 0, missed: 0 }, proven: false, atOnce: 1 };
    const html = (used: number) => renderHaulsHtml({ ...snap, npcTradePaid: 0, cargoUsed: used }, { ...newHaulUiState(), open: trip.id });
    expect(html(0)).toContain('A wedding party (6)');
    expect(html(0)).toContain('data-haul-take="trip:1"');
    expect(html(snap.stats.cargoCapacity - 29)).not.toContain('data-haul-take');
  });
});
