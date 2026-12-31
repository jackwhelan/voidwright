import { expect, it } from 'vitest';
import { colonySells, getFood, moraleFromNeeds, priceColonySale, needs, tryTown, BUILDINGS_BY_ID } from '../src/sim-core/buildings';
import type { SurfaceView } from '../src/sim-core/expedition';
import type { OutpostState } from '../src/sim-core/types';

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
