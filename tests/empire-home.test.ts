import { describe, expect, it } from 'vitest';
import { getNeeds, NEEDS_SHOWN } from '../src/client-view/empire-home';
import { createInitialEmpireState, empireBack, type EmpireUiState, goTab, renderEmpireBodyHtml } from '../src/client-view/empire-ui';
import { canStart, missingFor } from '../src/client-view/research-ui';
import { buildCheck, plainGridError } from '../src/client-view/stations-ui';
import { validateModularGrid } from '../src/sim-core/modular';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { createStarterStationGrid } from '../src/sim-core/phase1-catalog';
import type { GridTileType, ModularStructure, SimStateSnapshot } from '../src/sim-core/types';

const start = newGameSnapshot(42077);
const far = start.knownStars.find((s) => s.security !== 'CORE')!.id;
const place = (id: string, over: object = {}) =>
  ({
    id, planetId: `p-${id}`, planetName: id, systemId: 'core-0', systemName: 'Cradle Prime', tier: 'colony', primaryResource: 'ferrite', secondaryResource: 'silicate', richness: 1,
    extractorLevel: 1, refineryLevel: 0, defenseLevel: 0, population: 5, fuelStock: 0, fuelCapacity: 0, storage: {}, storageCapacity: 240, buildPercent: 100, morale: 60, boostPercent: 0, boostSec: 0,
    hex: 1, stage: 0, works: { levels: 2, powerUsed: 0, powerMade: 0, jobs: 0, food: 0 }, buildings: [], roads: [], ...over,
  }) as unknown as SimStateSnapshot['outposts'][0];
const outpost = (id: string, over: object = {}) => place(id, { tier: 'outpost', hex: undefined, works: undefined, ...over });
const view = (over: object) => ({ ...start, ...over }) as unknown as SimStateSnapshot;
const raid = (over: object) => ({ id: 'r', holdingId: 'o', name: 'Rock', placeId: 'x', systemId: far, owner: 'Me', mine: true, hazard: 3, need: 8, points: 3, free: false, arrived: false, secLeft: 1200, wave: 0, waves: 3, oreAtRisk: 24, slower: 50, credits: 0, paid: false, damageDone: 0, damageNeed: 1, ...over });
const raids = (over: object) => ({ raids: [], nextMin: 0, awayMin: 0, holdings: {}, reports: [], ...over });
const ids = (snap: SimStateSnapshot) => getNeeds(snap).map((n) => n.id);

describe('what needs the player', () => {
  it('is nothing at the start, or while all is well', () => {
    expect(getNeeds(start)).toEqual([]);
    expect(ids(view({ outposts: [place('Hope')] }))).toEqual([]);
  });

  it('puts the most urgent first', () => {
    const snap = view({
      outposts: [place('Ash', { noParts: true }), place('Hope', { event: { id: 'storm', secLeft: 3600 } }), outpost('Rock', { storage: { ferrite: 240 }, raided: { slower: 50, repairSec: 60 } })],
      raids: raids({ raids: [raid({ id: 'late' }), raid({ id: 'here', arrived: true })], holdings: { Rock: { points: 0, need: 8, credits: 50, parts: 2 } } }),
      fleetUnpaid: true,
    });
    expect(ids(snap)).toEqual(['raid:here', 'raid:late', 'fall:Ash', 'fleet-unpaid', 'event:Hope', 'mend:Rock', 'full']);
  });

  it('says that parts ran out while Caretakers stand in, but not that nobody is in charge', () => {
    const standIn = { type: 'tycoon', name: 'Ada', served: 9, since: 1 };
    expect(ids(view({ outposts: [place('Ash', { noParts: true, standIn })] }))).toEqual(['fall:Ash']);
    expect(ids(view({ outposts: [place('Ash', { noLeader: true, standIn })] }))).toEqual([]);
    expect(getNeeds(view({ outposts: [place('Ash', { noParts: true, noLeader: true, standIn })] }))[0].text).toBe('It has no Maintenance Parts.');
  });

  it('leaves out raids that take nothing, and those on others', () => {
    for (const over of [{ points: 8 }, { free: true }, { mine: false }]) expect(ids(view({ raids: raids({ raids: [raid(over)] }) }))).toEqual([]);
  });

  it('sends the player to a raid far away, and lets them fight one that is near', () => {
    const does = (systemId: string) => getNeeds(view({ raids: raids({ raids: [raid({ systemId })] }) }))[0].does;
    expect(does(far)).toEqual({ 'data-emp-map': far });
    expect(does('core-0')).toEqual({ 'data-emp-close': '1' });
  });

  it('offers to buy missing supplies only where that works', () => {
    const need = (over: object) => getNeeds(view({ outposts: [place('Hope', { population: 400, ...over })] })).find((n) => n.id === 'supply:Hope');
    expect(need({})!.does).toEqual({ 'data-emp-buy': 'Hope' });
    expect(need({ delivery: { own: true, buy: true, keep: 0 } })!.does).toEqual({ 'data-emp-colony': 'Hope' });
    expect(need({ systemId: far })!.does).toEqual({ 'data-emp-colony': 'Hope' });
    expect(need({ population: 5 })).toBeUndefined();
  });

  it('warns of defences that wear out, before the place stops being safe', () => {
    const need = (over: object) => getNeeds(view({ outposts: [outpost('Rock')], raids: raids({ upkeep: { places: 1, credits: 0, parts: 3, boughtParts: 0 }, holdings: { Rock: { points: 8, need: 8, full: 9, safeDays: 2, ...over } } }) }))[0];
    expect(need({})).toMatchObject({ id: 'defences', text: 'It is safe from raids for 2 more days. Supplies for it take 3 parts of yours.', does: { 'data-emp-restore': '1' } });
    expect(need({ points: 7, safeDays: 0 }).text).toContain('not safe from raids any more');
    for (const over of [{ safeDays: 3 }, { kept: true }, { points: 3, full: 3, safeDays: 0 }]) expect(need(over)).toBeUndefined();
  });

  it('repairs only what can be paid for', () => {
    const mend = (credits: number) => getNeeds(view({ player: { ...start.player, credits }, outposts: [outpost('Rock', { raided: { slower: 50, repairSec: 60 } })], raids: raids({ holdings: { Rock: { points: 0, need: 8, credits: 500, parts: 2, boughtParts: 2 } } }) }))[0];
    expect(mend(500).does).toEqual({ 'data-emp-mend': 'Rock' });
    expect(mend(499).does).toEqual({ 'data-emp-tab': 'outposts' });
    const worn = (parts: number) => getNeeds(view({ outposts: [place('Hope', { neglect: 40, storage: { parts } }), place('Ash', { neglect: 40 })] })).find((n) => n.id === 'worn')!;
    expect(worn(0).button).toBe('Open');
  });

  it('leaves a colony in peace that is still in order', () => {
    expect(getNeeds(view({ outposts: [place('Hope', { neglect: 6 })] })).find((n) => n.id === 'worn')).toBeUndefined();
  });

  it('shows five, and the rest when asked', () => {
    const snap = view({ outposts: Array.from({ length: 8 }, (_, i) => place(`C${i}`, { noParts: true })) });
    const html = (st: Partial<EmpireUiState>) => renderEmpireBodyHtml(snap, { ...createInitialEmpireState(), ...st });
    expect(html({}).match(/data-need=/g)).toHaveLength(NEEDS_SHOWN);
    expect(html({})).toContain('and 3 more');
    expect(html({ moreNeeds: true }).match(/data-need=/g)).toHaveLength(8);
  });

  it('never shows a name as HTML', () => {
    const snap = view({ outposts: [place('<b>x</b>', { noParts: true })], structures: [{ ...validateModularGrid(createStarterStationGrid(), []), id: 's', name: '<b>y</b>', systemId: 'core-0', grid: createStarterStationGrid(), storage: {}, shield: 1 }] });
    for (const tab of ['summary', 'build', 'outposts'] as const) expect(renderEmpireBodyHtml(snap, { ...createInitialEmpireState(), tab, open: 'st:s' })).not.toMatch(/<b>[xy]/);
  });
});

describe('the pages', () => {
  it('go back one step at a time', () => {
    const st = createInitialEmpireState();
    expect(empireBack(start, st)).toBe(false);
    goTab(st, 'build');
    st.building = true;
    expect([empireBack(start, st), st.tab, st.building]).toEqual([true, 'build', false]);
    expect([empireBack(start, st), st.tab]).toEqual([true, 'summary']);
  });

  it('lists research by what can be started, and says what is missing', () => {
    const rich = view({ player: { ...start.player, credits: 1000, cargo: { data_industrial: 20 } } });
    expect(canStart(start)).toEqual([]);
    expect(canStart(rich).map((r) => r.id)).toContain('deposit_analysis');
    expect(canStart(rich).map((r) => r.id)).not.toContain('fleet_ai');
    expect(missingFor(rich, ['deposit_analysis', 'fleet_ai'])).toEqual(['4,000 cr', '60 Industrial Data']);
  });
});

describe('building a station', () => {
  const check = (grid: Record<string, GridTileType>, over: object = {}, editingStructureId: string | null = null) => buildCheck(view(over), { ...createInitialEmpireState(), draftGrid: grid, editingStructureId }).why;
  const rich = { player: { ...start.player, credits: 100_000, cargo: { ferrite: 500, silicate: 500 } } };

  it('says in plain words what is wrong', () => {
    const bad: Record<string, GridTileType> = { '2,2': 'core', '2,1': 'relay', '0,0': 'market', '4,4': 'market' };
    const errors = validateModularGrid(bad, []).errors;
    expect(errors.map(plainGridError).sort()).toEqual(['A station can have only 1 market.', 'Every part must touch another, all the way to the core hub.', 'It needs 5 more power. Add a reactor.', 'Research Phase-Fold Jump Relays before you use a jump relay.']);
  });

  it('says what is missing, and lets a good design through', () => {
    expect(check(createStarterStationGrid())[0]).toMatch(/^You still need 2,580 cr, /);
    expect(check(createStarterStationGrid(), rich)).toEqual([]);
  });

  it('wants a change before it changes a station', () => {
    const grid = createStarterStationGrid();
    const structures = [{ id: 's', name: 'S', systemId: 'core-0', grid, storage: {} } as unknown as ModularStructure];
    expect(check(grid, { ...rich, structures }, 's')).toEqual(['You have not changed anything yet.']);
    expect(check({ ...grid, '3,2': 'market' }, { ...rich, structures }, 's')).toEqual([]);
  });
});
