import { expect, it } from 'vitest';
import { colonySells, comfort, comforts, getFood, moraleFromNeeds, priceColonySale, needs, tryTown, BUILDINGS_BY_ID, freeSpots, monumentSpots, projectSpots } from '../src/sim-core/buildings';
import { PROJECTS, projectShare } from '../src/sim-core/projects';
import { TERRAIN } from '../src/sim-core/planets';
import { monumentsBySystem, ownMonuments } from '../src/sim-core/monuments';
import type { SurfaceView } from '../src/sim-core/expedition';
import type { OutpostState, SimStateSnapshot } from '../src/sim-core/types';

const rare = { deposit: { resourceId: 'aetherite', size: 1 } };
const v = { width: 16, height: 10, features: { 71: { deposit: { resourceId: 'ferrite', size: 2 } }, 72: { vent: true }, 86: rare, 87: rare } } as unknown as SurfaceView;
const op = { hex: 70, stage: 1 } as OutpostState;
const at = (hex: number, kind: string, level = 1) => ({ hex, kind, level });

it('says why buildings would not work together, as the server does', () => {
  expect(tryTown(op, v, [at(71, 'mine')], [])).toBe('');
  expect(tryTown(op, v, [at(69, 'mine')], [])).toMatch(/deposit/);
  expect(tryTown(op, v, [at(73, 'park')], [])).toMatch(/joined/);
  expect(tryTown(op, v, [at(73, 'park')], [71, 72])).toBe('');
  expect(tryTown(op, v, [at(86, 'mine'), at(87, 'mine')], [])).toMatch(/rare/);
  // 6 from the Hub, and 12 instead of 8 from a Generator on a vent.
  const hungry = [71, 69, 54].map((hex) => at(hex, 'habitat', 3)).concat(at(53, 'storm_shield', 3), at(55, 'lab', 2));
  expect(tryTown({ ...op, hex: 70 }, v, [...hungry, at(72, 'generator')], [])).toBe('');
  expect(tryTown(op, { ...v, features: {} }, [...hungry, at(72, 'generator')], [])).toMatch(/power/);
});

it('knows the extras of big colonies, which nobody needs', () => {
  const at = (stage: number, supplied = {}) => ({ hex: 70, stage, population: 5000, supplied }) as unknown as OutpostState;
  expect(comforts(at(1))).toEqual([]);
  expect(comforts(at(3)).map((c) => c.id)).toEqual(['medicine', 'luxuries']);
  expect(comfort(at(3), 'work')).toBe(1);
  expect(comfort(at(3, { medicine: 1, luxuries: 1 }), 'work')).toBeCloseTo(1.15);
  expect(comfort(at(3, { medicine: 1, luxuries: 1 }), 'wages')).toBeCloseTo(1.2);
  expect(comfort(at(2, { luxuries: 1 }), 'wages')).toBe(1);
  expect(needs(at(3)).map((n) => n.id)).not.toContain('medicine');
});

it('knows what people need, and what a farm grows on good ground', () => {
  const town = { hex: 70, stage: 1, population: 240, supplied: { food: 1 } } as unknown as OutpostState;
  expect(needs(town).map((n) => [n.id, n.met])).toEqual([['life_support', false], ['food', true]]);
  expect(needs(town)[1].perHour).toBeCloseTo(0.2);
  expect(moraleFromNeeds(town)).toBe(15);
  const ground = { ...v, tiles: `${'p'.repeat(54)}w${'p'.repeat(105)}`, features: { 70: { fertile: true } } } as unknown as SurfaceView;
  expect(getFood(BUILDINGS_BY_ID.farm, 2, ground, 100)).toBe(3.5);
  expect(getFood(BUILDINGS_BY_ID.farm, 2, ground, 71)).toBe(3.5 * 1.75); // beside fertile soil and the water above
});

it('prices trade with NPC colonies as the server does', () => {
  expect(priceColonySale(208, 8, 1000, 9000)).toEqual({ sold: 7, total: 1459 }); // as in npc_trade_test.go
  expect(priceColonySale(208, 8, 2500, 9000).sold).toBe(0);
  expect(priceColonySale(208, 8, 0, 100).sold).toBe(0);
  expect(colonySells(25)).toBe(50);
});

it('finds room for a grand project, and keeps its ground free, as the server does', () => {
  const land = TERRAIN.find((t) => t.buildable)!.char;
  const city = { hex: 88, stage: 3, buildings: [], roads: [], works: {} } as unknown as OutpostState;
  const view = { width: 16, height: 12, tiles: land.repeat(16 * 12), features: {}, settlements: [{ hex: 88, owner: 'me', mine: true }] } as unknown as SurfaceView;
  const spots = projectSpots(city, view);
  expect(spots.has(89)).toBe(false); // on the Hub
  expect(spots.has(90)).toBe(true); // touches the Hub
  expect(spots.has(91)).toBe(false); // joined to nothing
  expect(projectSpots({ ...city, stage: 2 }, view).size).toBe(0);
  const project = { kind: 'deep_core', hex: 90, credits: 150_000, given: {} };
  const built = { ...view, settlements: [{ ...view.settlements[0], project: { ...project, level: 2 } }] };
  expect(freeSpots(city, built).has(90)).toBe(false);
  expect(freeSpots(city, built).has(87)).toBe(true);
  expect(tryTown({ ...city, project }, view, [at(92, 'park')], [])).toBe(''); // it joins what stands beside it
  const mines = [71, 72, 73, 74, 75].map((hex) => at(hex, 'mine'));
  const ores = { ...view, features: Object.fromEntries(mines.map((m) => [m.hex, { deposit: { resourceId: 'ferrite', size: 1 } }])) } as unknown as SurfaceView;
  expect(tryTown({ ...city, project }, ores, mines, [])).toMatch(/4 mines/);
  expect(tryTown({ ...city, project: { ...project, done: true } }, ores, mines, [])).not.toMatch(/mines/);
  for (const p of PROJECTS) expect(projectShare({ kind: p.id, credits: 150_000, given: p.goods })).toBeCloseTo(1);
  expect(projectShare(project)).toBeGreaterThan(0.5);
});

it('finds room for a monument, and whose stand where', () => {
  const land = TERRAIN.find((t) => t.buildable)!.char;
  const camp = { hex: 88, stage: 0, buildings: [], roads: [], works: {} } as unknown as OutpostState;
  const view = { width: 16, height: 12, tiles: land.repeat(16 * 12), features: {}, settlements: [{ hex: 88, owner: 'me', mine: true, monument: { kind: 'halo', hex: 89 } }] } as unknown as SurfaceView;
  const spots = monumentSpots(camp, view);
  expect(spots.has(89)).toBe(false); // one stands there
  expect(spots.has(87)).toBe(true);
  expect(spots.has(86)).toBe(false); // joined to nothing
  expect(tryTown({ ...camp, monument: { kind: 'halo', hex: 87 } }, view, [at(86, 'park')], [])).toBe('');

  const one = (by: string, systemId: string, kind = 'halo') => ({ systemId, kind, by, x: 0, y: 0 });
  const snap = { currentSystemId: 'a', multiplayer: { callsign: 'Me' }, monuments: [one('Al', 'a'), one('Me', 'a', 'beacon'), one('Me', 'b', 'from a newer server')] } as unknown as SimStateSnapshot;
  expect(monumentsBySystem(snap).get('a')).toHaveLength(2);
  expect(ownMonuments(snap).map((m) => m.kind)).toEqual(['beacon']);
  expect(ownMonuments({ ...snap, currentSystemId: 'b' })).toEqual([]);
  expect(monumentsBySystem({}).size).toBe(0);
});
