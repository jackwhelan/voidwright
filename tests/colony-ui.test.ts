import { describe, expect, it } from 'vitest';
import { colonyProblems, councilChoices, effectChips, newColonyState, problemsOf, renderHoldingsHtml, signsOf, wagesOf, whyNoGovernor, type ColonyUiState } from '../src/client-view/colony-ui';
import { planetStep, type PlanetFacts } from '../src/client-view/planet-next';
import { GOVERNORS } from '../src/sim-core/governors';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { OutpostState, SimStateSnapshot } from '../src/sim-core/types';

const base = newGameSnapshot(42077);
const planet = base.activeSystem.planets[0];
const town = (over: Partial<OutpostState> = {}): OutpostState => ({
  id: 'op1', planetId: planet.id, planetName: '<b>Gate</b>', systemId: 'core-0', systemName: 'Cradle Prime', tier: 'colony', primaryResource: 'ferrite', secondaryResource: 'silicate',
  richness: 1, extractorLevel: 1, refineryLevel: 0, defenseLevel: 0, population: 1240, fuelStock: 0, fuelCapacity: 0, storage: { ferrite: 100, food: 300, life_support: 20, consumer_goods: 20, maintenance_parts: 30 },
  storageCapacity: 2000, extractAccumPrimary: 0, extractAccumSecondary: 0, taxPoolCredits: 0, buildPercent: 100, hex: 70, siteGrowth: 100, stage: 2, buildings: [], roads: [],
  works: { levels: 30, jobs: 300, homes: 1500, powerMade: 30, powerUsed: 20, food: 0, mines: {} }, supplied: { food: 1, life_support: 1, consumer_goods: 1 },
  morale: 78, boostPercent: 0, boostSec: 0, eventCount: 0, nextEventSec: 0, ...over,
} as unknown as OutpostState);
const world = (ops: OutpostState[], over: Partial<SimStateSnapshot> = {}): SimStateSnapshot => ({ ...base, outposts: ops, player: { ...base.player, credits: 5000 }, ...over });
const worst = (op: OutpostState, over: Partial<SimStateSnapshot> = {}) => problemsOf(world([op], over), op)[0];
const page = (op: OutpostState, st: Partial<ColonyUiState> = {}, over: Partial<SimStateSnapshot> = {}) => renderHoldingsHtml(world([op], over), { ...newColonyState(), open: op.id, ...st });
const governor = { type: 'steward', name: 'Ada Marlowe', served: 9, since: 5, agenda: ['night_shift', 'school'] };

describe('what a colony needs', () => {
  it('has nothing to say about a colony that is well', () => {
    expect(worst(town())).toBeUndefined();
    expect(signsOf(world([town()]), town())).toEqual({
      people: { word: 'Happy', tone: 'good' }, supplies: { word: 'Stocked', tone: 'good' }, repairs: { word: 'In order', tone: 'good' }, governor: { word: 'You run it', tone: '' },
    });
    expect(page(town())).toContain('All is well');
  });

  it('puts what loses the colony before what only costs something', () => {
    const op = town({ noParts: true, neglect: 62, storage: { food: 20 }, supplied: { food: 1 }, short: { life_support: 14 }, morale: 30 });
    const titles = problemsOf(world([op]), op).map((p) => p.title);
    expect(titles[0]).toMatch(/falling apart: no Maintenance Parts/);
    expect(titles[1]).toMatch(/People are leaving: no Life Support/);
    expect(titles.indexOf('People are unhappy')).toBeGreaterThan(2);
    expect(signsOf(world([op]), op)).toMatchObject({ people: { word: 'Leaving' }, supplies: { word: 'Missing', tone: 'bad' }, repairs: { word: 'No parts' } });
  });

  it('offers the one thing that gets a supply: the hold, then buying, then how to bring it', () => {
    const op = town({ storage: { ...town().storage, food: 60 } }); // 1,240 people eat about one an hour
    expect(worst(op)).toBeUndefined();
    const low = town({ storage: { ...town().storage, food: 8 } });
    expect(worst(low)).toMatchObject({ title: 'Food runs out in 7 hours', tone: 'bad' });
    expect(worst(low).action).toContain('data-what="buy"');
    expect(worst(low, { player: { ...base.player, credits: 5000, cargo: { food: 6 } } }).action).toContain('data-co-unload="food"');
    const buying = { ...low, delivery: { own: true, buy: true, keep: 10000 } };
    expect(worst(buying).text).toContain('Buying waits until you have more than 10,000 cr');
    const far = { ...low, systemId: 'void-9999' };
    expect(worst(far).text).toContain('No relays join this system');
    expect(worst(far).action).not.toContain('data-what="buy"');
  });

  it('calls a supply that only limits growth a wish, not an emergency', () => {
    const op = town({ stage: 1, population: 90, supplied: { life_support: 1 }, works: { ...town().works!, homes: 600 } });
    expect(worst(op)).toMatchObject({ title: 'It wants Food', tone: 'warn' });
  });

  it('sorts every holding by its worst problem', () => {
    const full = town({ id: 'rock', tier: 'outpost', hex: undefined, works: undefined, storage: { ferrite: 2000 }, storageCapacity: 240 });
    const list = colonyProblems(world([full, town({ id: 'bad', noParts: true }), town({ id: 'fine' })]));
    expect(list.map((p) => p.op.id)).toEqual(['bad', 'rock']);
    const html = renderHoldingsHtml(world([town({ id: 'fine' }), town({ id: 'bad', noParts: true })]), newColonyState());
    expect(html.indexOf('data-co-open="bad"')).toBeLessThan(html.indexOf('data-co-open="fine"'));
    expect(html).not.toContain('<b>Gate');
  });

  it('offers the next stage once it is full, and says what is missing', () => {
    const op = town({ population: 1500 });
    expect(worst(op)).toMatchObject({ tone: '', title: 'It is ready to become a City' });
    expect(worst(op).text).toContain('20 Heavy Frame');
    expect(colonyProblems(world([op]))).toEqual([]);
  });
});

describe('governors and councils', () => {
  it('says why a governor is not open yet', () => {
    const op = town();
    const [tycoon, steward, caretaker] = GOVERNORS.types;
    expect(whyNoGovernor(world([op]), op, tycoon)).toBe('Needs Colony Specialisation research.');
    expect(whyNoGovernor(world([op]), op, steward)).toContain('third colony');
    const ready = { unlockedResearch: ['colony_specialisation'] } as Partial<SimStateSnapshot>;
    expect(whyNoGovernor(world([op], ready), op, caretaker)).toBe('');
    const bound = town({ governor: { ...governor, type: 'caretaker', served: 2 } });
    expect(whyNoGovernor(world([bound], ready), bound, tycoon)).toContain('stays for the first 7 days');
    expect(page(op, { page: 'hire', kind: 'tycoon' })).toMatch(/data-kind="tycoon" disabled/);
    expect(page(op, { page: 'hire', kind: 'caretaker' }, ready)).toMatch(/data-kind="caretaker" >Appoint a Caretaker, free/);
  });

  it('asks one question at a time, and never skips one', () => {
    const op = town({ governor });
    expect(page(op, { page: 'council', step: 5 })).toContain('A night shift');
    const half = { op1: { asked: 'night_shift,school', choices: [1] } };
    expect(page(op, { page: 'council', step: 5, council: half })).toContain('A classroom');
    const made = { op1: { asked: 'night_shift,school', choices: [0, 0] } };
    const last = page(op, { page: 'council', step: 2, council: made });
    expect(last).toContain('−700 cr');
    expect(last).toContain('+3 morale');
    expect(last).toMatch(/data-emp-hold="op1" >/);
    expect(page(op, { page: 'council', step: 2, council: made }, { player: { ...base.player, credits: 10 } })).toMatch(/You need 700 cr\.[^]*data-emp-hold="op1" disabled/);
    expect(councilChoices({ ...op, governor: { ...governor, agenda: ['school', 'night_shift'] } }, { council: made })).toEqual([-1, -1]);
    expect(effectChips([{ label: '', text: '' }], 'Ferrite Ore')).toContain('Changes nothing');
  });

  it('reckons wages as the server does', () => {
    const op = town({ morale: 71 });
    const without = wagesOf(world([op]), op);
    expect(without).toBeGreaterThan(0);
    expect(wagesOf(world([op]), { ...op, governor })).toBeCloseTo(Math.max(0, without - GOVERNORS.payPerHour));
    expect(wagesOf(world([op]), { ...op, neglect: 90 })).toBe(0);
  });
});

describe('the next step on a planet', () => {
  const facts: PlanetFacts = { far: false, scanned: true, explored: true, away: false, outpost: false, noColony: 'No.', spot: false, fits: false, best: false, landing: true, outpostTech: true, deployCost: 1600, credits: 5000 };
  const act = (over: Partial<PlanetFacts>) => planetStep({ ...facts, ...over }).act;

  it('goes from a scan to a colony, one step at a time', () => {
    expect(act({ scanned: false, far: true })).toBe('approach');
    expect(act({ scanned: false })).toBe('scan');
    expect(act({ explored: false })).toBe('landing');
    expect(act({})).toBe('deploy');
    const colony = { outpost: true, noColony: '' };
    expect(planetStep({ ...facts, ...colony, scanned: false }).text).toContain('Step 1 of 3');
    expect(act(colony)).toBe('landing');
    expect(act({ ...colony, spot: true })).toBe('spot');
    expect(act({ ...colony, spot: true, fits: true, best: true })).toBeUndefined();
  });

  it('says why a step has to wait', () => {
    expect(planetStep({ ...facts, credits: 120 }).why).toBe('You have 120 cr.');
    expect(planetStep({ ...facts, away: true }).title).toContain('another planet');
    expect(planetStep({ ...facts, outpost: true, noColony: 'Research domes first.' }).text).toContain('Research domes first.');
    expect(planetStep({ ...facts, outpostTech: false }).text).toContain('Automated Extraction Rigs');
  });
});
