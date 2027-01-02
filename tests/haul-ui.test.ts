import { describe, expect, it } from 'vitest';
import { doStep, haulBar, newHaulUiState, nextStep, ownHauls, postChoice, renderHaulsHtml } from '../src/client-view/haul-ui';
import { pilotTradeHtml, renderContractsTabHtml } from '../src/client-view/mp-ui';
import { payBetween } from '../src/sim-core/hauls';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { ContractItem, HaulJob, SimStateSnapshot } from '../src/sim-core/types';

const job: HaulJob = { id: 'job:1', fromSystemId: 'core-0', toSystemId: 'core-1', from: 'Long Bridge', to: 'Salt Hearth', resourceId: 'food', quantity: 100, loaded: 0, delivered: 0, rewardCredits: 300, dueAtMs: Date.now() + 47.5 * 3_600_000 };
const move: ContractItem = {
  id: 'ctr-1', kind: 'move', issuerId: 'a', issuerCallsign: 'Ann', assigneeId: null, assigneeCallsign: null, originSystemId: 'core-0', targetSystemId: 'core-1',
  resourceId: 'ferrite', quantity: 40, rewardCredits: 500, collateralCredits: 0, status: 'open', title: '40 Ferrite Ore to X', createdAtMs: 0,
};

function game(taken: HaulJob[], over: { cargo?: Record<string, number>; at?: string; offers?: HaulJob[]; contracts?: ContractItem[] } = {}): SimStateSnapshot {
  const snap = newGameSnapshot(42077);
  const mp = { playerId: 'me', callsign: 'Me', onlineCount: 1, serverTickHz: 20, peers: [], sharedStructures: over.contracts ? [{ systemId: 'core-1', accessMode: 'PUBLIC' } as never] : [], discoveries: {}, contracts: over.contracts ?? [], bpcs: [], chat: [] };
  return {
    ...snap, currentSystemId: over.at ?? 'core-0', player: { ...snap.player, cargo: over.cargo ?? {} }, cargoUsed: 0,
    hauls: { offers: over.offers ?? [], taken, record: { done: 2, missed: 1 }, proven: false, atOnce: 1 },
    ...(over.contracts ? { multiplayer: mp } : {}),
  };
}
const step = (snap: SimStateSnapshot) => nextStep(snap, ownHauls(snap)[0]);

describe('haul jobs', () => {
  it('names the next step', () => {
    const fits = Math.floor(newGameSnapshot(42077).stats.cargoCapacity / 1);
    expect(step(game([job]))).toMatchObject({ what: 'load' });
    expect(fits).toBeGreaterThan(0);
    expect(step(game([job], { at: 'core-1' }))).toEqual({ what: 'go', to: 'core-0' });
    const some = { ...job, loaded: 60 };
    expect(step(game([some], { at: 'core-1', cargo: { food: 80 } }))).toEqual({ what: 'deliver', units: 60 });
    expect(step(game([{ ...some, loaded: 100 }], { cargo: { food: 100 } }))).toEqual({ what: 'go', to: 'core-1' });
    expect(step(game([some], { cargo: { food: 10 } }))).toEqual({ what: 'go', to: 'core-1' }); // no more until these are there
    expect(step(game([some]))).toMatchObject({ what: 'stuck' });
    expect(step(game([{ ...some, delivered: 60 }]))).toMatchObject({ what: 'load' });
  });

  it('shows the next step on the bar until it is hidden', () => {
    expect(haulBar(game([]), new Set())).toBeNull();
    expect(haulBar(game([job]), new Set(['job:1']))!.action).toMatch(/^Load \d+$/); // there is something to do here
    const away = game([job], { at: 'core-1' });
    expect(haulBar(away, new Set())!.action).toBe('Show on map');
    expect(haulBar(away, new Set(['job:1>core-0']))).toBeNull();
    expect(haulBar(game([{ ...job, loaded: 100 }], { cargo: { food: 100 } }), new Set(['job:1>core-0']))!.text).toContain('deliver'); // the next leg
  });

  it('asks to dock for the goods of a player', () => {
    const snap = game([], { contracts: [{ ...move, status: 'accepted', assigneeId: 'me' }] });
    expect(haulBar(snap, new Set())).toMatchObject({ action: '', text: expect.stringContaining('Dock to load') });
    // The only station of the target closed to others while the goods were on their way.
    const there = game([], { at: 'core-1', cargo: { ferrite: 40 }, contracts: [{ ...move, status: 'accepted', assigneeId: 'me', loaded: 40 }] });
    there.activeSystem = { ...there.activeSystem, star: there.knownStars.find((s) => s.id === 'core-1')! };
    expect(haulBar(there, new Set())!.action).toBe('');
    there.multiplayer!.sharedStructures = [];
    expect(haulBar(there, new Set())!.action).toBe('Deliver 40');
    snap.player.dockedStationId = 'x';
    expect(haulBar(snap, new Set())!.action).toMatch(/^Load/);
  });

  it('finishes supply and escort contracts where there is no station', () => {
    const bar = (c: Partial<ContractItem>, cargo = {}) => {
      const snap = game([], { at: 'core-1', cargo, contracts: [{ ...move, status: 'accepted', assigneeId: 'me', ...c }] });
      snap.activeSystem = { ...snap.activeSystem, star: snap.knownStars.find((s) => s.id === 'core-1')! };
      return snap;
    };
    const supply = bar({ kind: 'haul' }, { ferrite: 40 });
    expect(haulBar(supply, new Set())).toBeNull(); // there is a station, whose list of jobs has the button
    supply.multiplayer!.sharedStructures = [];
    expect(haulBar(supply, new Set())).toMatchObject({ action: 'Deliver 40', step: { what: 'finish' } });
    expect(haulBar({ ...supply, player: { ...supply.player, cargo: { ferrite: 39 } } }, new Set())).toBeNull();
    const escort = bar({ kind: 'escort' });
    expect(haulBar(escort, new Set())).toBeNull();
    escort.multiplayer!.peers = [{ playerId: 'a' } as never];
    const { haul, step: next } = haulBar(escort, new Set())!;
    const sent: unknown[] = [];
    doStep(haul, next, (cmd) => sent.push(cmd), () => {});
    expect(sent).toEqual([{ type: 'COMPLETE_CONTRACT', contractId: 'ctr-1' }]);
  });

  it('lists jobs and says why one cannot be taken', () => {
    const st = { ...newHaulUiState(), open: 'job:1' };
    const free = game([], { offers: [job] });
    expect(renderHaulsHtml(free, st)).toContain('data-haul-take="job:1"');
    expect(renderHaulsHtml(free, st)).toContain('delivered 2 of 3 jobs');
    expect(renderHaulsHtml({ ...free, npcTradePaid: 2400 }, st)).toContain('Colonies cannot pay you that much more today');
    expect(renderHaulsHtml(game([{ ...job, id: 'job:2' }], { offers: [job] }), st)).toContain('Finish the job you have first');
    expect(renderHaulsHtml({ ...free, hauls: { ...free.hauls!, barredUntilMs: Date.now() + 1e8 } }, st)).not.toContain('data-haul-take');
    expect(renderHaulsHtml({ ...free, hauls: undefined }, st)).toBe('');
  });

  it('keeps jobs for proven haulers from others, and escapes names', () => {
    const st = { ...newHaulUiState(), open: 'ctr-1' };
    const html = renderHaulsHtml(game([], { contracts: [{ ...move, provenOnly: true, issuerCallsign: '<b>' }] }), st);
    expect(html).toContain('Only for proven haulers');
    expect(html).toContain('&lt;b&gt;');
    expect(html).not.toContain('data-haul-accept');
    expect(renderContractsTabHtml(game([], { contracts: [move] }))).toContain('No pilot has posted one right now');
  });

  it('tells a new guest how to post jobs instead of showing a form', () => {
    const fresh = game([], { contracts: [] });
    fresh.multiplayer!.giftsFromMs = Date.now() + 1e7;
    for (const html of [renderHaulsHtml(fresh, { ...newHaulUiState(), post: { ...newHaulUiState().post, open: 'post' } }), renderContractsTabHtml(fresh), pilotTradeHtml(fresh)]) {
      expect(html).toContain('data-keep-pilot');
      expect(html).not.toMatch(/btn-mp-p2p|btn-mp-create-ctr|haul-goods/);
    }
    fresh.multiplayer!.giftsFromMs = undefined;
    expect(pilotTradeHtml(fresh)).toContain('btn-mp-p2p');
  });

  it('shows who took your goods, and offers to withdraw until they are loaded', () => {
    const st = { ...newHaulUiState(), open: 'ctr-1' };
    const mine: ContractItem = { ...move, issuerId: 'me', status: 'accepted', assigneeId: 'b', assigneeCallsign: 'Bob', assigneeRecord: { done: 9, missed: 1 } };
    expect(renderHaulsHtml(game([], { contracts: [mine] }), st)).toMatch(/Bob, who delivered 9 of 10 jobs.*data-haul-withdraw/s);
    expect(renderHaulsHtml(game([], { contracts: [{ ...mine, loaded: 5 }] }), st)).not.toContain('data-haul-withdraw');
  });

  it('posts goods from a warehouse, for the usual pay unless another is typed', () => {
    const known = game([], { contracts: [] });
    const snap = { ...known, chartedSystemIds: new Set(['core-0', 'core-1']), warehouses: { 'core-0': { ferrite: 50, relic: 1 } } };
    const st = { ...newHaulUiState(), target: 'core-1', provenOnly: true };
    const [a] = postChoice(snap, st)!.actions;
    const [from, to] = ['core-0', 'core-1'].map((id) => snap.knownStars.find((s) => s.id === id)!);
    expect(a.commands(20)[0]).toMatchObject({ type: 'CREATE_CONTRACT', kind: 'move', fromSystemId: 'core-0', targetSystemId: 'core-1', resourceId: 'ferrite', quantity: 20, rewardCredits: payBetween('ferrite', 20, from, to), provenOnly: true });
    expect(postChoice(snap, { ...st, reward: '777' })!.actions[0].commands(20)[0]).toMatchObject({ rewardCredits: 777 });
    expect(postChoice(snap, { ...st, reward: '5,000' })!.actions[0].commands(20)[0]).toMatchObject({ rewardCredits: 5000 });
    expect(postChoice(snap, { ...st, reward: 'lots' })!.actions[0].commands(20)).toEqual([]);
    expect(postChoice({ ...snap, warehouses: {} }, st)).toBeNull();
  });
});
