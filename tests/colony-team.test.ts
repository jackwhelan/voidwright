import { describe, expect, it } from 'vitest';
import { newColonyState, renderHoldingsHtml, type ColonyUiState } from '../src/client-view/colony-ui';
import { bestSpeciality, fundDays, planText, whyNotJoin } from '../src/client-view/colony-team-ui';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { OutpostState, SimStateSnapshot } from '../src/sim-core/types';

const base = newGameSnapshot(42077);
const agenda = ['night_shift', 'school'];
const ada = { type: 'steward', name: 'Ada Marlowe', served: 9, since: 5, agenda };
const town = (id: string, over: Partial<OutpostState> = {}): OutpostState => ({
  id, planetId: `p-${id}`, planetName: `World ${id}`, systemId: 'core-0', systemName: 'Cradle Prime', tier: 'colony', primaryResource: 'ferrite', secondaryResource: 'silicate',
  richness: 1, extractorLevel: 1, refineryLevel: 0, defenseLevel: 0, population: 1240, fuelStock: 0, fuelCapacity: 0, storage: { ferrite: 100, food: 300, life_support: 20, consumer_goods: 20, maintenance_parts: 30 },
  storageCapacity: 2000, extractAccumPrimary: 0, extractAccumSecondary: 0, taxPoolCredits: 0, buildPercent: 100, hex: 70, siteGrowth: 100, stage: 2, buildings: [], roads: [],
  works: { levels: 30, jobs: 300, homes: 1500, powerMade: 30, powerUsed: 20, food: 0, mines: {} }, supplied: { food: 1, life_support: 1, consumer_goods: 1 },
  morale: 78, boostPercent: 0, boostSec: 0, eventCount: 0, nextEventSec: 0, ...over,
} as unknown as OutpostState);
const research = ['colony_specialisation', 'caretaker_systems'] as SimStateSnapshot['unlockedResearch'];
const world = (ops: OutpostState[], over: Partial<SimStateSnapshot> = {}): SimStateSnapshot => ({ ...base, unlockedResearch: research, outposts: ops, player: { ...base.player, credits: 50_000 }, ...over });
const page = (snap: SimStateSnapshot, open: string, st: Partial<ColonyUiState> = {}) => renderHoldingsHtml(snap, { ...newColonyState(), open, ...st });

const a = town('a', { governor: ada });
const b = town('b', { governor: { ...ada, home: 'a', agenda: undefined } as OutpostState['governor'] });
const c = town('c');

describe('one governor for several colonies', () => {
  it('says why a colony cannot join, as the server does', () => {
    expect(whyNotJoin(world([a, b, c]), c, a)).toBe('');
    expect(whyNotJoin(world([a, c]), c, c)).toBe('Nobody runs it.');
    const tycoon = town('t', { governor: { ...ada, type: 'tycoon', since: 1 } });
    expect(whyNotJoin(world([tycoon, c]), c, tycoon)).toBe('A Tycoon runs one colony only.');
    const five = [a, ...[1, 2, 3, 4].map((n) => town(`f${n}`, { governor: b.governor }))];
    expect(whyNotJoin(world([...five, c]), c, a)).toMatch(/Ada Marlowe runs 5 already/);
    const late = { ...a, governor: { ...ada, since: 8 } };
    expect(whyNotJoin(world([late, c]), c, late)).toBe('Ada Marlowe waits for a council first.');
    const bound = town('n', { governor: { ...ada, type: 'caretaker', name: 'Bo', served: 2 } });
    expect(whyNotJoin(world([a, bound]), bound, a)).toBe('Bo stays for the first 7 days.');
    const far = { ...c, systemId: 'far' };
    const stars = [...base.knownStars, { ...base.knownStars[0], id: 'far', x: base.knownStars[0].x + 5000 }];
    expect(whyNotJoin(world([a, far], { knownStars: stars }), far, a)).toMatch(/light-years away. The most is 150\./);
  });

  it('holds one council for all, and shows what it costs for all', () => {
    const council = { a: { asked: agenda.join(','), choices: [0, 0] } };
    const alone = page(world([a]), 'a', { page: 'council', council });
    const both = page(world([a, b]), 'a', { page: 'council', council });
    expect(alone).toMatch(/Together[^]*−700 cr/);
    expect(both).toMatch(/all 2 colonies: World a, World b[^]*Together[^]*−1,400 cr/);
    expect(page(world([a, b]), 'b', { page: 'council' })).toMatch(/The machines stand still/);
  });

  it('asks for a council once in the list, not once for each colony', () => {
    const html = page(world([a, b, c]), '');
    expect(html.match(/Ada Marlowe/g)!.length).toBeGreaterThan(0);
    expect(html.match(/2 questions/g) ?? []).toHaveLength(1);
  });
});

describe('what a colony is for, and what is built there', () => {
  it('offers specialities to Towns, and suggests what the colony does most', () => {
    expect(page(world([c]), 'c')).toContain('Choose a speciality');
    expect(page(world([{ ...c, stage: 1 }]), 'c')).toContain('once it is a Town');
    const digs = { ...c, works: { ...c.works!, mines: { ferrite: 500 } } };
    expect(bestSpeciality(world([digs]), digs)).toBe('mining');
    expect(page(world([digs]), 'c', { page: 'speciality' })).toContain('Choose Mining');
    const set = { ...c, speciality: 'mining' } as OutpostState;
    expect(page(world([set], { player: { ...base.player, credits: 10 } }), 'c', { page: 'speciality', kind: 'trade' })).toMatch(/You need 5,000 cr\.[^]*data-kind="trade" disabled/);
  });

  it('leads from a colony to the page that finds a place for a Spaceport', () => {
    const here = { ...a, systemId: base.currentSystemId };
    expect(page(world([here]), 'a', { page: 'port' })).toContain('data-planet-page="port"');
    expect(page(world([{ ...here, port: { hex: 90, level: 1 } } as OutpostState]), 'a', { page: 'port' })).not.toContain('data-planet-page');
  });

  it('starts with a budget of nothing, and says what the plan waits for', () => {
    expect(page(world([a]), 'a', { page: 'plan' })).toMatch(/nothing is built[^]*data-budget="0" disabled/);
    expect(page(world([a]), 'a', { page: 'plan', budget: 2500 })).toMatch(/data-budget="2500" >Start, up to 2,500 cr a day/);
    const plan = (over: object) => planText({ ...a, plan: { id: 'mining', budget: 1000, kind: 'mine', level: 2, ...over } } as OutpostState);
    expect(plan({ budget: 0 })).toBe('Waits for a budget');
    expect(plan({ state: 'saving', saved: 400, cost: 900 })).toMatch(/^Saves for a Mine of level 2: 400 cr of 900 cr$/);
    expect(plan({ state: 'goods', lacks: { ferrite: 12 } })).toMatch(/^Needs 12 Ferrite/);
  });

  it('counts the days of parts in the reserve fund only where a governor can use it', () => {
    const holdings = { ...base.holdings, fund: 10_000 };
    expect(fundDays(world([a], { holdings }))).toBeGreaterThan(5);
    expect(fundDays(world([c], { holdings }))).toBe(0);
  });
});
