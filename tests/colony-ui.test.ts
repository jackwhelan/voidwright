import { describe, expect, it } from 'vitest';
import { colonyProblems, councilChoices, effectChips, newColonyState, problemsOf, renderHoldingsHtml, signsOf, wagesOf, wardHtml, whyNoGovernor, type ColonyUiState } from '../src/client-view/colony-ui';
import { planetStep, type PlanetFacts } from '../src/client-view/planet-next';
import { collectable, needs } from '../src/sim-core/buildings';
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
      people: { word: 'Happy', tone: 'good' }, supplies: { word: 'Stocked', tone: 'good' }, repairs: { word: 'In order', tone: 'good' },
    });
    expect(page(town())).toMatch(/The people of &lt;b&gt;Gate[^]*buildings are sound[^]*without you/);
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
    expect(worst(low).fix?.attrs).toContain('data-what="buy"');
    expect(worst(low, { player: { ...base.player, credits: 5000, cargo: { food: 6 } } }).fix?.attrs).toContain('data-co-unload="food"');
    const buying = { ...low, delivery: { own: true, buy: true, keep: 10000 } };
    expect(worst(buying).text).toContain('Buying waits until you have more than 10,000 cr');
    const far = { ...low, systemId: 'void-9999' };
    expect(worst(far).text).toContain('No relays join this system');
    expect(worst(far).fix?.attrs).not.toContain('data-what="buy"');
  });

  it('calls a supply that only limits growth a wish, not an emergency', () => {
    const op = town({ stage: 1, population: 90, supplied: { life_support: 1 }, works: { ...town().works!, homes: 600 } });
    expect(worst(op)).toMatchObject({ title: 'It wants Food', tone: 'warn' });
  });

  it('offers to collect only what collecting takes, and says when the hold is full', () => {
    const op = town({ storage: { maintenance_parts: 2, food: 600 } }); // 1,240 people keep 50 hours of food
    const reserve = Math.ceil(needs(op).find((n) => n.id === 'food')!.perHour * 50);
    expect(collectable(op, 'food')).toBe(600 - reserve);
    const bare = town({ storage: { maintenance_parts: 2, food: reserve } });
    expect(page(bare)).not.toContain('ready to collect');
    expect(page(bare, { page: 'storage' })).toMatch(/nothing to collect yet[^]*data-emp-collect="op1" disabled/);
    expect(page(op)).toContain('ready to collect');
    expect(page(op, { page: 'storage' })).toMatch(/data-emp-collect="op1" >Collect ore/);
    const full = { cargoUsed: base.stats.cargoCapacity };
    expect(page(op)).not.toContain('Make room');
    expect(page(op, { page: 'storage' }, full)).toMatch(/Make room in your hold first[^]*data-emp-collect="op1" disabled/);
    const rock = town({ tier: 'outpost', hex: undefined, works: undefined, storage: { ferrite: 240 }, storageCapacity: 240 });
    expect(worst(rock).fix).toMatchObject({ label: 'Collect the ore', disabled: false });
    expect(worst(rock, full).fix).toMatchObject({ label: 'Your hold is full', disabled: true });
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

  it('asks every question on one page, and waits for all the answers', () => {
    const op = town({ governor });
    const none = page(op, { page: 'council' });
    expect(none).toMatch(/Ada Marlowe, Steward[^]*The machines stand still[^]*proper classroom/);
    expect(none).toMatch(/Tap one answer to each question[^]*data-emp-hold="op1" disabled/);
    expect(page(op, { page: 'council', council: { op1: { asked: 'night_shift,school', choices: [1] } } })).toMatch(/1 question left to answer[^]*data-emp-hold="op1" disabled/);
    const made = { op1: { asked: 'night_shift,school', choices: [0, 0] } };
    const all = page(op, { page: 'council', council: made });
    expect(all).toMatch(/Together[^]*−700 cr[^]*data-emp-hold="op1" >Give these answers/);
    expect(page(op, { page: 'council', council: made }, { player: { ...base.player, credits: 10 } })).toMatch(/You need 700 cr\.[^]*data-emp-hold="op1" disabled/);
    expect(councilChoices({ ...op, governor: { ...governor, agenda: ['school', 'night_shift'] } }, { council: made })).toEqual([-1, -1]);
    expect(effectChips([{ label: '', text: '' }], 'Ferrite Ore')).toContain('Changes nothing');
  });

  it('lets the governor say what is worst, with one button, and keeps the rest in sight', () => {
    const op = town({ governor, storage: { ...town().storage, food: 8 }, raided: undefined, morale: 40 });
    const html = page(op);
    expect(html).toMatch(/Ada Marlowe, Steward[^]*We have <b>Food for only 7 hours<\/b>/);
    expect(html.match(/vw-btn-primary/g)).toHaveLength(1);
    expect(html).toContain("I'll bring it");
    expect(html).toMatch(/data-co-page="council" >Answer 2 questions/);
    expect(html).toMatch(/vw-row[^]*People are unhappy[^]*Food runs out in 7 hours[^]*Steward: Ada Marlowe/);
    expect(page(town())).toContain('Choose a governor');
  });

  it('never leaves a problem out of both the speech and the lines', () => {
    const op = town({ noParts: true, noLeader: true, neglect: 62, storage: { food: 20, ferrite: 1990 }, supplied: { food: 1 }, short: { life_support: 14 }, morale: 30, event: { id: 'strike', secLeft: 7200 } as OutpostState['event'] });
    const html = page(op);
    const abouts = new Set(problemsOf(world([op]), op).map((p) => p.about));
    expect(abouts.size).toBeGreaterThan(4);
    for (const about of abouts) expect(html, about).toContain(problemsOf(world([op]), op).find((p) => p.about === about)!.title);
  });

  it('does not promise that a council held late brings the output back', () => {
    const late = (since: number) => page(town({ governor: { ...governor, missed: true, since } as unknown as OutpostState['governor'] }), { page: 'governor' });
    expect(late(1)).toContain('Hold this one on time and the usual output comes back.');
    expect(late(99)).not.toContain('Hold this one on time');
    expect(late(99)).toContain('Hold it now and the next one on time');
  });

  it('shows one kind of governor at a time, from the rules', () => {
    const html = page(town(), { page: 'hire', kind: 'tycoon' });
    expect(html).toMatch(/Every 2 days[^]*Every week[^]*Once a month/);
    expect(html).toMatch(/\+10% to \+30%[^]*13 days without you[^]*1\.5 times the usual/);
    expect(html).not.toContain('−5% a week');
  });

  it('warns that letting a colony go loses its grand project and monument', () => {
    const ask = (over: Partial<OutpostState>) => page(town(over), { page: 'details', confirmLetGo: 'op1' });
    expect(ask({})).not.toContain('You get nothing for');
    expect(ask({ project: { kind: 'great_dome', hex: 9, done: true } })).toContain('You get nothing for its Great Dome. Take it down first');
    expect(ask({ project: { kind: 'great_dome', hex: 9 }, monument: { kind: 'obelisk', hex: 3 } })).toContain('its Great Dome and Star Obelisk. Take them down first');
  });

  it('warns that letting a colony go loses the ward in it', () => {
    const ask = (over: Partial<OutpostState>) => page(town(over), { page: 'details', confirmLetGo: 'op1' });
    expect(ask({})).not.toContain('Take it out first');
    expect(ask({ ward: 'ward_t3' })).toContain('You lose the Neutronium Ward in its Storm Shield. Take it out first to keep it.');
  });

  it('says where the goods of a colony that is let go will be', () => {
    const ask = (systemId: string, over: Partial<SimStateSnapshot> = {}) => page(town({ systemId }), { page: 'details', confirmLetGo: 'op1' }, over);
    const far = base.knownStars.find((s) => !s.hasCoreStation)!.id;
    expect(ask('core-0')).toContain('in your warehouse there');
    expect(ask(far)).toContain('the next time you arrive there');
    expect(ask(far, { currentSystemId: far })).toContain('What does not fit in your hold waits until you arrive there again.');
    const market = { sharedStructures: [{ systemId: far, hasMarket: true, accessMode: 'PUBLIC' }] } as unknown as SimStateSnapshot['multiplayer'];
    expect(ask(far, { multiplayer: market })).toContain('in your warehouse there');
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
  const facts: PlanetFacts = { far: false, scanned: true, explored: true, away: false, outpost: false, noColony: 'No.', spot: false, fits: false, best: false, ruins: false, landing: true, outpostTech: true, deployCost: 1600, credits: 5000 };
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

  it('leads to ruins of your own, which cost half', () => {
    const ruins = { outpost: true, noColony: '', spot: true, ruins: true };
    expect(planetStep({ ...facts, ...ruins })).toMatchObject({ title: 'Settle on your ruins', act: 'spot', label: 'Show me my ruins' });
    expect(planetStep({ ...facts, ...ruins, fits: true })).toMatchObject({ act: 'spot', label: 'Show me my ruins' });
    expect(planetStep({ ...facts, ...ruins, fits: true }).text).toContain('half the price');
    expect(act({ ...ruins, fits: true, best: true })).toBeUndefined();
  });

  it('says why a step has to wait', () => {
    expect(planetStep({ ...facts, credits: 120 }).why).toBe('You have 120 cr.');
    expect(planetStep({ ...facts, away: 'rover' }).title).toBe('Your rover is on another planet');
    expect(planetStep({ ...facts, away: 'crew' }).title).toBe('Your crew is on another planet');
    expect(planetStep({ ...facts, outpost: true, noColony: 'Research domes first.' }).text).toContain('Research domes first.');
    expect(planetStep({ ...facts, outpostTech: false }).text).toContain('Automated Extraction Rigs');
  });
});

describe('a ward in a colony', () => {
  const shield = (level: number) => ({ buildings: [{ hex: 71, kind: 'storm_shield', level }] }) as Partial<OutpostState>;
  const ward = (op: OutpostState, parts: Record<string, number> = {}, over: Partial<SimStateSnapshot> = {}) => wardHtml(world([op], { player: { ...base.player, parts }, ...over }), op);

  it('is not mentioned before it means anything', () => {
    expect(ward(town())).toBe('');
    expect(ward(town(shield(3)))).toBe('');
    expect(ward(town(shield(1)), {}, { unlockedResearch: ['voidglass_wards'] })).toContain('At level 3');
  });

  it('can be put in, changed and taken out, in its own system', () => {
    const empty = ward(town(shield(3)), { ward_t2: 1 });
    expect(empty).toMatch(/\+4 against raids, cancels 1 more hazard[^]*data-co-ward="op1" data-kind="ward_t2"/);
    const full = ward(town({ ...shield(3), ward: 'ward_t3' }), { ward_t2: 1 });
    expect(full).toMatch(/\+9 against raids[^]*Change it for the Voidglass Ward[^]*data-kind=""/);
    expect(ward(town({ ...shield(3), ward: 'ward_t3', systemId: 'void-9999' }))).toMatch(/Fly to[^]*disabled/);
  });
});
