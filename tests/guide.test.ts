import { afterEach, describe, expect, it, vi } from 'vitest';
import { CHAPTERS, loadMemory, type Memory, nextStep, oreValue, progress, remember, saveMemory } from '../src/client-view/guide';
import { cardHtml, goalsHtml, goalsRowHtml, Guide } from '../src/client-view/guide-ui';
import { HULL_LIST, MODULE_LIST } from '../src/sim-core/catalog';
import { RESEARCH_LIST } from '../src/sim-core/phase1-catalog';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { OutpostState, PlayerState, SimStateSnapshot } from '../src/sim-core/types';
import { hydrateStarSystem } from '../src/sim-core/universe';

const LABELS = Array.from({ length: 11 }, (_, i) => `m${i + 1}`);
const start: SimStateSnapshot = newGameSnapshot(42077);
const game = (player: Partial<PlayerState> = {}, more: Partial<SimStateSnapshot> = {}, done: string[] = []): SimStateSnapshot => ({
  ...start,
  milestones: LABELS.map((id) => ({ id, label: id, done: done.includes(id) })),
  ...more,
  player: { ...start.player, ...player },
});
const next = (s: SimStateSnapshot, m: Memory = {}) => nextStep({ s, m })!;
const at = (id: string): Partial<SimStateSnapshot> => {
  const star = start.knownStars.find((x) => x.id === id)!;
  return { currentSystemId: id, activeSystem: hydrateStarSystem(star) };
};
const ship = (...parts: string[]) => ({ parts: Object.fromEntries(parts.map((p) => [p, 1])) });
const colony = (over: Partial<OutpostState>) =>
  ({ id: 'o1', planetId: 'core-0-p0', planetName: 'Delta', systemId: 'core-0', systemName: 'Cradle Prime', tier: 'colony', population: 60, stage: 0, storage: {}, supplied: { life_support: 1 }, ...over }) as OutpostState;
const mined = { statsTracker: { ...start.statsTracker, oreMined: 50 } };
const everything = (): SimStateSnapshot =>
  game(
    { credits: 100_000_000, ships: HULL_LIST.map((h, i) => ({ id: i + 1, chassis: h.id, core: {}, mounts: [], bays: [] })), ownedHulls: HULL_LIST.map((h) => h.id), parts: Object.fromEntries(MODULE_LIST.map((m) => [m.id, 8])) },
    { unlockedResearch: RESEARCH_LIST.map((r) => r.id), chartedSystemIds: new Set(start.knownStars.map((x) => x.id)) },
  );

describe('the next step', () => {
  it('leads a new pilot from the first ore to the first sale and the first laser', () => {
    const first = next(game());
    expect(first).toMatchObject({ id: 'mine', urgent: false, go: { do: 'mine' } });
    const filling = game({ order: { type: 'MINE', targetId: 'a' }, cargo: { ferrite: 10 } }, { ...mined, cargoUsed: 10 });
    expect(next(filling)).toMatchObject({ id: 'sell', meter: { have: 10, need: 60 } });
    expect(next(filling).go).toBeUndefined();
    expect(next(game({ credits: 300 }, mined, ['m1']))).toMatchObject({ id: 'mining_t2', meter: { have: 300, need: 2000 }, go: { do: 'mine' } });
    const rich = game({ credits: 2640 }, mined, ['m1']);
    expect(next(rich)).toMatchObject({ id: 'mining_t2', go: { do: 'dock', tab: 'fitting' } });
    expect(next({ ...rich, player: { ...rich.player, dockedStationId: rich.activeSystem.stations[0].id } }).go).toEqual({ do: 'station', tab: 'fitting', part: 'mining_t2' });
  });

  it('puts a full hold first, and says what is in it', () => {
    const full = { cargo: { deuterium: 60 }, credits: 0 };
    expect(next(game(full, { cargoUsed: 60 }))).toMatchObject({ id: 'full', urgent: true, go: { do: 'dock', tab: 'market' } });
    expect(next(game(full, { cargoUsed: 60 })).text).toMatch(/worth about [\d,]+ cr/);
    expect(next(game({ ...full, dockedStationId: start.activeSystem.stations[0].id }, { cargoUsed: 60 }))).toMatchObject({ id: 'sell-here', go: { do: 'station', tab: 'market' } });
    expect(next(game(full, { ...at('core-1'), cargoUsed: 60 })).go).toEqual({ do: 'map', systemId: 'core-0' });
    // Data is for research, and crates are for fitting.
    expect(oreValue(game({ cargo: { data_industrial: 40, relic: 2, packed_drive_t2: 1 } }))).toBe(0);
  });

  it('mines the Helion-3 it speaks of, and not another rare ore that is nearer', () => {
    const boreal = at(start.knownStars.find((x) => x.name === 'Boreal Relay')!.id);
    const near = boreal.activeSystem!.asteroids.find((a) => a.resourceId === 'cobalt')!;
    const s = game({ ...ship('mining_t2', 'drive_t2', 'shield_t2', 'tank_t2', 'scanner_t2'), fuel: 100, x: near.x, y: near.y }, { ...mined, ...boreal }, ['m1', 'm3', 'm4']);
    const step = next(s);
    expect(step).toMatchObject({ id: 'exotics', button: 'Mine Helion-3 Isotope' });
    expect(s.activeSystem.asteroids.find((a) => a.id === (step.go as { id: string }).id)!.resourceId).toBe('helion3');
    // The ship that the guide has the pilot buy does not survive the patrol there.
    expect(step.text).toContain('Two drones can destroy a starter ship');
  });

  it('leads to rare ore away from the drones, if there is any', () => {
    const fit = { ...ship('mining_t2', 'drive_t2', 'shield_t2', 'tank_t2', 'scanner_t2'), fuel: 100 };
    const reach = (sys: SimStateSnapshot['activeSystem'], a: { x: number; y: number }) => Math.min(...sys.drones.map((d) => Math.hypot(d.anchorX - a.x, d.anchorY - a.y) - d.patrolRadius - d.aggroRange));
    for (const name of ['Boreal Relay', 'Arctis Skerry']) {
      const there = at(start.knownStars.find((x) => x.name === name)!.id);
      const sys = there.activeSystem!;
      const deadly = sys.asteroids.find((a) => a.resourceId === 'helion3' && reach(sys, a) < 0)!;
      const calm = sys.asteroids.find((a) => a.resourceId === 'helion3' && reach(sys, a) > 0)!;
      // Level with the good one, on the far side from the drones, so that only the choice of asteroid is tested.
      const d = sys.drones[0];
      const far = Math.hypot(calm.x - d.anchorX, calm.y - d.anchorY);
      const from = { x: calm.x + ((calm.x - d.anchorX) / far) * 2000, y: calm.y + ((calm.y - d.anchorY) / far) * 2000 };
      const s = (sys2 = sys) => game({ ...fit, ...from }, { ...mined, ...there, activeSystem: sys2 }, ['m1', 'm3', 'm4']);
      expect(next(s())).toMatchObject({ id: 'exotics', go: { do: 'mine', id: calm.id }, text: expect.stringContaining('away from the drones') });
      // With only the other left, it still says how dangerous that is, and promises nothing.
      const left = next(s({ ...sys, asteroids: [deadly] }));
      expect(left).toMatchObject({ go: { do: 'mine', id: deadly.id }, text: expect.stringContaining('Two drones can destroy') });
      expect(left.text).not.toContain('away from the drones');
    }
  });

  it('says what an uninsured ship stands to lose across the gulf', () => {
    const near = start.knownStars.filter((x) => x.security === 'FRONTIER' && x.hazardLevel === 1);
    const parts = { mounts: ['mining_t2', ''], core: { drive: 'drive_t2', shield: 'shield_t2', scanner: 'scanner_t2' }, bays: ['tank_t2', ''] };
    const s = (insuranceTier: PlayerState['insuranceTier']) =>
      game({ ships: [{ ...start.player.ships[0], ...parts }], insuranceTier }, { ...mined, stats: { ...start.stats, hazardRating: 1 }, chartedSystemIds: new Set(['core-0', ...near.map((x) => x.id)]) }, ['m1', 'm3']);
    expect(next(s('none'))).toMatchObject({ id: 'cross' });
    expect(next(s('none')).text).toContain('gone with all its parts');
    expect(next(s('near_gulf')).text).toContain('what it carries stays behind');
  });

  it('warns of an empty tank only where that is a problem', () => {
    const low = game({ fuel: 1 }, at('core-1'));
    expect(next(low)).toMatchObject({ id: 'fuel', urgent: true });
    expect(next(game({ fuel: 1, cargo: { deuterium: 3 } }, at('core-1'))).go).toEqual({ do: 'refine', units: 3 });
    // With a full hold there is no room to mine any, and a cruiser cannot.
    expect(next(game({ fuel: 1, cargo: { ferrite: 60 } }, { ...at('core-1'), cargoUsed: 60 })).text).toContain('Dump something');
    const heavy = next(game({ fuel: 1, hullId: 'rampart' }, at('core-1')));
    expect(heavy.text).toContain('a rover can bring some up');
    expect(heavy.go).toMatchObject({ do: 'planet' });
    expect(next(game({ fuel: 100 }, at('core-1'))).id).not.toBe('fuel');
    expect(next(game({ fuel: 5 })).go).toMatchObject({ do: 'dock', tab: 'ship' });
  });

  it('sends a ship away from a hazard it cannot stand, before anything else', () => {
    const out = start.knownStars.find((x) => x.security === 'FRONTIER' && x.hazardLevel === 1)!;
    const s = game({ hazardDamageRate: 15, fuel: 1, cargo: { helion3: 60 } }, { ...at(out.id), cargoUsed: 60 });
    expect(next(s)).toMatchObject({ id: 'hazard', tone: 'bad', go: { do: 'map' } });
    expect(next(s).text).toContain('needs a hazard rating of 1, and has 0');
  });

  it('speaks up for a colony that loses people, not for one that is only small', () => {
    const short = (population: number) => game({}, { outposts: [colony({ population, supplied: {}, short: { life_support: 2 } })] });
    expect(next(short(90))).toMatchObject({ id: 'starving', title: 'Delta has no Life Support', go: { do: 'empire', tab: 'outposts' } });
    expect(next(short(30)).urgent).toBe(false);
  });

  it('calls no Camp a City', () => {
    const project = CHAPTERS.flatMap((c) => c.milestones).find((m) => m.id === 'project')!;
    const step = (stage: number) => project.step({ s: game({}, { outposts: [colony({ stage })] }), m: {} });
    expect(step(0)).toMatchObject({ button: 'Open the colony', text: expect.stringContaining('Only a City can build one') });
    expect(step(3).button).toBe('Open the City');
  });

  it('goes past what has to wait, and comes back to it', () => {
    const settled = ['m1', 'm2', 'm3', 'm4', 'm5'];
    const owned = { ...ship('mining_t2', 'drive_t2', 'shield_t2', 'tank_t2', 'scanner_t2'), ownedHulls: ['vesper', 'kestrel'] as PlayerState['ownedHulls'] };
    expect(next(game({ ...owned, credits: 50 }, mined, settled)).id).not.toBe('research');
    expect(next(game({ ...owned, credits: 5000, cargo: { data_industrial: 25 } }, mined, settled))).toMatchObject({ id: 'research', go: { do: 'empire', tab: 'research' } });
  });

  it('asks a poor pilot for the next thing in order, and says how to get what it takes', () => {
    const owned = { ...ship('mining_t2', 'drive_t2', 'shield_t2', 'tank_t2', 'scanner_t2'), ownedHulls: ['vesper', 'kestrel'] as PlayerState['ownedHulls'] };
    const more = { ...mined, hauls: { ...start.hauls!, taken: [], record: { done: 1 } } as unknown as SimStateSnapshot['hauls'] };
    const poor = (credits: number, cargo: PlayerState['cargo'], done: string[]) => next(game({ ...owned, credits, cargo }, { ...more, unlockedResearch: done.length ? ['deposit_analysis'] : [] }, ['m1', 'm2', 'm3', 'm4', 'm5', ...done]), { landed: true });
    expect(poor(186, { data_industrial: 25 }, [])).toMatchObject({ id: 'research', meter: { have: 186, need: 1000 }, go: { do: 'mine' } });
    const outpost = poor(1900, { data_industrial: 15 }, ['m6']);
    expect(outpost).toMatchObject({ id: 'outpost', go: { do: 'empire', tab: 'research' } });
    expect(outpost.text).toContain('0 of 10 Survey Data. Close scans of planets give Survey Data.');
    // A station or a crew can come first once they can be paid for.
    expect(poor(3400, { data_industrial: 5 }, ['m6']).id).toBe('station');
  });

  it('leaves the shopping list of the first chapters out for a pilot who has everything', () => {
    const p = progress({ s: everything(), m: {} });
    expect(p.chapters.slice(0, 3).every((c) => c.done === c.items.length)).toBe(true);
    expect(next(everything()).id).toBe('outpost');
    expect(next(everything(), { skipped: ['outpost'] }).id).toBe('aiship');
  });

  it('asks for what a colony needs for its next stage', () => {
    const s = (population: number, stage: number) => ({ ...everything(), milestones: LABELS.map((id) => ({ id, label: id, done: true })), outposts: [colony({ population, stage })] });
    expect(next(s(80, 0))).toMatchObject({ id: 'settlement', meter: { have: 80, need: 100 }, go: { do: 'planet', id: 'core-0-p0' } });
    expect(next(s(100, 0)).text).toBe('Delta is full. Becoming a Settlement costs about 2,000 cr.');
  });
});

describe('the chapters', () => {
  it('always have something to say, whatever the state', () => {
    const ids = CHAPTERS.flatMap((c) => c.milestones.map((m) => m.id));
    expect(new Set(ids).size).toBe(ids.length);
    for (const s of [start, game(), everything(), game({}, { outposts: [colony({})], milestones: [] }), { ...everything(), ...at(start.knownStars[500].id) }]) {
      for (const m of CHAPTERS.flatMap((c) => c.milestones)) {
        const step = m.step({ s, m: {} });
        expect(step.text, m.id).toMatch(/^[A-Z0-9].*\.$/);
        expect(`${step.text}${step.button}`, m.id).not.toMatch(/undefined\D|NaN|\[object/);
        expect(!!step.go).toBe(!!step.button);
      }
    }
  });

  it('end once everything is done or left out', () => {
    const skipped = CHAPTERS.flatMap((c) => c.milestones.map((m) => m.id));
    const p = progress({ s: game(), m: { skipped } });
    expect(p).toMatchObject({ goal: null, current: 6 });
    expect(nextStep({ s: game(), m: { skipped } })).toBeNull();
    expect(goalsHtml({ s: game(), m: { skipped } }, p, { chapters: {}, open: null, more: true })).toContain('reached every goal');
  });

  it('draw names of colonies safely', () => {
    const s = { ...everything(), milestones: LABELS.map((id) => ({ id, label: id, done: true })), outposts: [colony({ planetName: '<b>x</b>' })] };
    const v = { s, m: {} };
    const p = progress(v);
    expect(cardHtml(next(s), p)).toContain('&lt;b&gt;x');
    expect(goalsHtml(v, p, { chapters: {}, open: null, more: true })).not.toContain('<b>x');
    expect(goalsRowHtml(game())).toContain('Goals, chapter 1 of 7');
  });
});

describe('what the device remembers', () => {
  const box = () => {
    const kept = new Map<string, string>();
    return { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, x: string) => void kept.set(k, x) };
  };
  it('is kept for each game, and nothing breaks without it', () => {
    const to = box();
    saveMemory(start, { folded: true, landed: true, skipped: ['haul'] }, to);
    expect(loadMemory(start, to)).toEqual({ folded: true, landed: true, skipped: ['haul'] });
    expect(loadMemory({ ...start, worldSeed: 7 }, to).folded).toBe(false);
    expect(loadMemory({ ...start, multiplayer: {} as SimStateSnapshot['multiplayer'] }, to).folded).toBe(false);
    const broken = { getItem: () => '{', setItem: () => { throw new Error('full'); } };
    expect(loadMemory(start, broken)).toEqual({});
    expect(() => saveMemory(start, {}, broken)).not.toThrow();
  });
  it('notes an expedition, and forgets it in a new game', () => {
    expect(remember({ ...start, expedition: {} as SimStateSnapshot['expedition'] }, {})).toEqual({ landed: true });
    expect(remember(start, { folded: true, landed: true })).toEqual({ folded: true });
    const m = { landed: true };
    expect(remember(game({}, mined), m)).toBe(m);
  });
});

describe('a trip to a planet', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('counts, though the card is hidden behind the planet from landing to leaving', () => {
    const kept: Record<string, string> = {};
    const box = { addEventListener: () => {}, classList: { toggle: () => {} }, firstChild: null };
    vi.stubGlobal('window', { addEventListener: () => {}, localStorage: { getItem: (k: string) => kept[k] ?? null, setItem: (k: string, v: string) => (kept[k] = v) } });
    vi.stubGlobal('document', { addEventListener: () => {}, getElementById: () => box, querySelector: () => null });
    const guide = new Guide(() => {}, () => {});
    const expedition = { planetId: 'core-0-p0', landing: 1, hex: 1 } as unknown as SimStateSnapshot['expedition'];
    guide.update(game({}, mined), false);
    guide.update(game({}, { ...mined, expedition }), false);
    guide.update(game({}, mined), false);
    const land = CHAPTERS.flatMap((c) => c.milestones).find((m) => m.id === 'land')!;
    expect(land.done({ s: game({}, mined), m: loadMemory(start, window.localStorage) })).toBe(true);
  });
});
