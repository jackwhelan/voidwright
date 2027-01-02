import { renderAccountHtml } from '../src/client-view/account-ui';
import { describe, expect, it } from 'vitest';
import {
  bestTake,
  createInitialEmpireState,
  isDockedAtShipyard,
  renderEmpireBodyHtml,
  renderFleetCommissionCardHtml,
  scrapSummary,
} from '../src/client-view/empire-ui';
import { createInitialMpUiState, nameMenuActions, nameMenuButton, readableChat, renderChatPanelHtml } from '../src/client-view/mp-ui';
import { renderSettingsHtml } from '../src/client-view/settings-ui';
import { raidText, raidToShow, renderDefenceHtml, renderRaidsHtml } from '../src/client-view/raids-ui';
import { closedTo, partsOf, partsStanding, strongholdText } from '../src/client-view/strongholds-ui';
import { validateModularGrid } from '../src/sim-core/modular';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { DroneEntity, GridTileType, ModularStructure, SimStateSnapshot, Stronghold } from '../src/sim-core/types';

const station = (id: string, name: string, grid: Record<string, GridTileType>): ModularStructure => ({
  id, name, systemId: 'core-0', x: 0, y: 0, grid, storage: {}, shield: 200, turretCooldown: 0, ...validateModularGrid(grid, ['fleet_ai']),
});
const YARD: Record<string, GridTileType> = { '2,2': 'core', '2,1': 'reactor', '3,2': 'shipyard' };

describe('drone raids', () => {
  const start = newGameSnapshot(42077);
  const op = { id: 'outpost-1', planetId: 'x-p0', planetName: '<b>Rock</b>', systemId: 'core-1', systemName: 'X', tier: 'outpost', primaryResource: 'ferrite', secondaryResource: 'silicate', richness: 1,
    extractorLevel: 1, refineryLevel: 0, defenseLevel: 1, population: 0, fuelStock: 0, fuelCapacity: 0, storage: {}, storageCapacity: 240, buildPercent: 100, morale: 0, boostPercent: 0, boostSec: 0 } as unknown as SimStateSnapshot['outposts'][0];
  const raid = { id: 'r', holdingId: 'outpost-1', name: 'Rock', placeId: 'x-p0', systemId: 'core-1', owner: 'Me', mine: true, hazard: 3, need: 8, points: 3, free: false, arrived: false, secLeft: 1200, wave: 0, waves: 3,
    oreAtRisk: 24, slower: 50, credits: 1000, damageDone: 0, damageNeed: 100 };
  const st = createInitialEmpireState();
  const view = (over: Partial<NonNullable<SimStateSnapshot['raids']>>, more: Partial<SimStateSnapshot> = {}): SimStateSnapshot => ({
    ...start, outposts: [op], raids: { raids: [], nextMin: 0, awayMin: 0, holdings: { 'outpost-1': { points: 3, need: 8 } }, reports: [], ...over }, ...more });

  it('says what a raid would take, and hides one that the defences drive off', () => {
    expect(raidText(raid, false, '')).toBe('Drones raid Rock in 20 min. Defence 3 of 8. You would lose 24 ore, and it works 50% slower.');
    expect(raidText({ ...raid, free: true }, false, '')).toContain('takes nothing');
    expect(raidToShow(view({ raids: [raid] }), new Set())).toBe(raid);
    expect(raidToShow(view({ raids: [raid] }), new Set(['r']))).toBeUndefined();
    expect(raidToShow(view({ raids: [{ ...raid, points: 8 }] }), new Set())).toBeUndefined();
    expect(raidToShow({ ...start, raids: undefined }, new Set())).toBeUndefined();
  });

  it('counts Fortified Outposts in what a defence level adds', () => {
    const adds = (unlockedResearch: SimStateSnapshot['unlockedResearch']) => renderDefenceHtml(view({}, { unlockedResearch }), 'outpost-1', 'outpost', String);
    expect(adds([])).toContain('each level of its defences adds 3');
    expect(adds(['fortified_outposts'])).toContain('each level of its defences adds 4');
  });

  it('says how long defences hold, and restores them with one button', () => {
    const d = (over: object, upkeep?: NonNullable<SimStateSnapshot['raids']>['upkeep']) => renderDefenceHtml(view({ holdings: { 'outpost-1': { points: 9, need: 8, full: 9, safeDays: 18, ...over } }, upkeep }), 'outpost-1', 'outpost', String);
    expect(d({})).toContain('9 of 8, safe for 18 days');
    expect(d({})).not.toContain('data-emp-restore');
    expect(d({ kept: true })).toContain('Your governor keeps its defences up');
    const cost = { places: 2, credits: 216, parts: 3, boughtParts: 1 };
    expect(d({ points: 7, safeDays: 0 }, cost)).toMatch(/7 of 8<\/span>\. Worn from 9.*Restore all defences \(216 cr and 2 parts of yours\)/s);
    expect(d({ points: 7, safeDays: 0 }, cost)).not.toContain('keeps it safe');
    expect(raidText({ ...raid, arrived: true, turrets: 3, down: 1 }, true, '')).toContain('1 of 3 turrets and shields are down until it is over.');
  });

  it('shows the last raids, the next one, and one button to repair', () => {
    const report = { name: '<b>Rock</b>', systemId: 'core-1', systemName: 'X', holdingId: 'outpost-1', points: 3, need: 8, slower: 50, lost: { ferrite: 50 } };
    const damaged = { ...op, raided: { slower: 50, repairSec: 86400 } };
    const snap = view({ nextMin: 720, awayMin: 2880, reports: [report, report], holdings: { 'outpost-1': { points: 3, need: 8, credits: 500, parts: 4, boughtParts: 1 } } }, { outposts: [damaged] });
    snap.player = { ...snap.player, credits: 500 };
    const html = renderEmpireBodyHtml(snap, { ...st, tab: 'raids' });
    expect(html).not.toContain('<b>Rock');
    expect(html).toContain('Lost 50 Ferrite Ore');
    expect(html).toContain('about 12 hours of play');
    expect(renderRaidsHtml(view({ reports: [{ ...report, points: 8, slower: 0, lost: {}, paid: 250 }] }), (t) => t)).toContain('Nothing was lost, and you earned 250 cr.');
    expect(html).toContain('about 2 days');
    expect(html.split('data-emp-mend').length).toBe(2);
    expect(html).toContain('Repair now (500 cr and 3 parts of yours)');
    expect(html).not.toMatch(/data-emp-mend="outpost-1" disabled/);
    expect(renderEmpireBodyHtml(snap, { ...st, tab: 'outposts', colony: { ...st.colony, open: 'outpost-1' } })).toContain('5 more keeps it safe');
  });

  it('tells where the raids come from, and how long there are none', () => {
    const fort = { id: 'stronghold-1-0', name: '<b>Keep</b>', level: 1, mapX: 0, mapY: 0, radiusLY: 120, clues: 1, x: 0, y: 0, state: 'quiet', secLeft: 0, phase: 0, left: 0, hull: 1, helpers: 0, damageDone: 0, damageNeed: 3000 } as Stronghold;
    const clue = renderEmpireBodyHtml(view({ nextMin: 720 }, { strongholds: [fort] }), { ...st, tab: 'raids' });
    expect(clue).toContain('clue 1 of 3');
    expect(clue).not.toContain('Show it on the map');
    const found = renderEmpireBodyHtml(view({ nextMin: 720, peaceHours: 100 }, { strongholds: [{ ...fort, radiusLY: 0, clues: 3, systemId: start.currentSystemId }] }), { ...st, tab: 'raids' });
    expect(found).toContain('Show it on the map');
    expect(found).toContain('No drone raids for 4 days');
    expect(found).not.toContain('Next drone raid');

    expect(strongholdText(fort, true)).toContain('bring 4 well-armed pilots, or a cruiser');
    expect(strongholdText(fort, true, true)).toContain('bring a cruiser');
    const fight = { ...fort, state: 'fight', phase: 1, left: 3, hull: 0.813 } as Stronghold;
    expect(strongholdText(fight, true)).toBe('Destroy the 3 pylons · 82% left. Do your part to earn a share.');
    expect(strongholdText({ ...fight, phase: 2, left: 1, damageDone: 3000 }, true)).toBe('Destroy the last hangar · 82% left. Your share is secured if it falls.');
    expect(strongholdText({ ...fight, phase: 3 }, false)).toContain('is under attack');
    expect(strongholdText({ ...fight, damageDone: 3000, share: 0.324 }, true)).toContain('Your part of the reward is 32% so far.');
    const far = { ...fort, level: 3 };
    expect(strongholdText(far, true)).toContain('only a capital ship can break its shields: a Monolith, Haven or Leviathan. Anyone can help.');
    expect(strongholdText(far, true, true, 'rampart')).toMatch(/Leviathan\.$/);
    expect(strongholdText(far, true, true, 'haven')).toContain('your capital ship can break its shields');
    expect(strongholdText(far, true, true, 'monolith')).toMatch(/can break its shields\. It must/);
    expect(strongholdText(far, true, false, 'monolith')).toContain("more drones come for one pilot alone. Bring at least one more.");
    expect(strongholdText(far, true, false, 'leviathan')).not.toContain('alone');
    expect(strongholdText({ ...far, state: 'fight', phase: 3, left: 1, alone: true }, true, false, 'monolith')).toContain('Call another pilot.');
    expect(strongholdText({ ...far, state: 'waking', secLeft: 60 }, true)).toContain('It takes a capital ship.');
    const farFight = { ...far, state: 'fight', phase: 1, left: 4 } as Stronghold;
    expect(strongholdText(farFight, true, false, 'aegis', 4)).toContain('Keep the drones off it');
    expect(strongholdText(farFight, true, false, 'aegis', 3)).toContain('Destroy the 4 pylons');
    expect(strongholdText(farFight, true, false, 'monolith', 3)).toContain('Break the shields of 3 pylons');
    const shielded = { variant: 'hive_pylon', sealed: true } as DroneEntity;
    expect([closedTo(shielded, 'aegis'), closedTo(shielded, 'rampart'), closedTo(shielded, 'leviathan'), closedTo({ ...shielded, sealed: undefined }, 'aegis')]).toEqual([true, true, false, false]);
    const pylon = { variant: 'hive_pylon', ...partsOf(fort)[1] } as unknown as DroneEntity;
    expect(partsStanding(fight, [pylon])).toEqual([false, true, false, false, false, false]);
    expect(partsStanding(fort, [])).toEqual(Array(6).fill(true));
  });

  it('says nothing about raids to a player without anything outside the Core', () => {
    const html = renderEmpireBodyHtml(view({ holdings: {} }), st);
    expect(html).not.toContain('raid');
  });
});

describe('empire-ui docked shipyard and AI fleet commissioning', () => {
  it('detects docked shipyard accurately for player 5x5 stations and multiplayer shared stations', () => {
    const yard = station('yard', 'Alpha Yard', YARD);
    const hub = station('hub', 'Plain Hub', { '2,2': 'core', '2,1': 'reactor' });
    const snap = { ...newGameSnapshot(42077), structures: [yard, hub] };

    expect(isDockedAtShipyard({ ...snap, player: { ...snap.player, dockedStationId: null } })).toBe(false);
    expect(isDockedAtShipyard({ ...snap, player: { ...snap.player, dockedStationId: yard.id } })).toBe(true);
    // Even though core-0 has a Core Exchange and Alpha Yard, docking at Plain Hub itself has no shipyard
    expect(isDockedAtShipyard({ ...snap, player: { ...snap.player, dockedStationId: hub.id } })).toBe(false);

    // Public multiplayer shared structure with shipyard
    const mpSnap = {
      ...snap,
      player: { ...snap.player, dockedStationId: 'shared-yard-1' },
      multiplayer: {
        playerId: 'p2',
        callsign: 'Beta',
        onlineCount: 2,
        serverTickHz: 20,
        peers: [],
        sharedStructures: [
          {
            ...yard,
            id: 'shared-yard-1',
            ownerId: 'p1',
            ownerCallsign: 'Alpha',
            accessMode: 'PUBLIC' as const,
            tollCredits: 0,
          },
        ],
        discoveries: {},
        contracts: [],
        bpcs: [],
        chat: [],
      },
    };
    expect(isDockedAtShipyard(mpSnap)).toBe(true);
  });

  it('renders AI Auto-Miner, Freighter Hauler, and Patrol Escort options with research gating', () => {
    const base = newGameSnapshot(42077);
    const snap = { ...base, player: { ...base.player, credits: 50_000, cargo: { ferrite: 100, silicate: 60 } } };
    const st = createInitialEmpireState(snap.currentSystemId);

    // Locked before fleet_ai research
    const lockedSnap = { ...snap, player: { ...snap.player, dockedStationId: 'station-cradle-exchange' } };
    const lockedHtml = renderFleetCommissionCardHtml(lockedSnap, st, { showEmpireShortcuts: true });
    expect(lockedHtml).toContain('Miner');
    expect(lockedHtml).toContain('Hauler');
    expect(lockedHtml).toContain('Escort');
    expect(lockedHtml).toContain('Research Autonomous Fleet Cores first.');
    expect(lockedHtml).toContain('Open research');
    expect(lockedHtml).toMatch(/data-fleet-commission="1"\s+disabled/);

    // Unlocked + docked at player-built 5x5 shipyard -> enabled
    const readySnap: SimStateSnapshot = {
      ...snap,
      unlockedResearch: ['fleet_ai'],
      structures: [station('yard', 'Frontier Yard', YARD)],
      player: { ...snap.player, dockedStationId: 'yard' },
    };
    const readyHtml = renderFleetCommissionCardHtml(readySnap, st, { showEmpireShortcuts: true });
    expect(readyHtml).not.toContain('Research Autonomous Fleet Cores first.');
    expect(readyHtml).not.toContain('Dock at a station');
    expect(readyHtml).toMatch(/data-fleet-commission="1"\s*>/);
  });

  it('defaults Target System to active Frontier system when not customized', () => {
    const base = newGameSnapshot(42077);
    const frontierStar = base.knownStars.find((s) => s.security === 'FRONTIER')!;
    const st = createInitialEmpireState('core-0');
    const frontierSnap = {
      ...base,
      unlockedResearch: ['fleet_ai' as const],
      currentSystemId: frontierStar.id,
      chartedSystemIds: new Set(['core-0', frontierStar.id]),
      activeSystem: { ...base.activeSystem, star: frontierStar },
    };
    const html = renderFleetCommissionCardHtml(frontierSnap, st);
    expect(html).toContain(`<option value="${frontierStar.id}" selected>${frontierStar.name}</option>`);

    // When explicitly customized, honors chosen target
    st.fleetTargetCustomized = true;
    st.fleetTargetId = 'core-0';
    const customHtml = renderFleetCommissionCardHtml(frontierSnap, st);
    expect(customHtml).toContain(`<option value="core-0" selected>Cradle Prime</option>`);
  });
});

describe('recalling and scrapping an AI ship', () => {
  const base = newGameSnapshot(42077);
  const setup = (state: string, homeSystemId: string, cargo: Record<string, number>, hold: Record<string, number> = {}) => {
    const ship = {
      id: 'ship-1', name: 'Digger', role: 'miner', homeSystemId, targetSystemId: 'core-0', resourceId: 'ferrite',
      state, cycleProgress: 0, cycleDuration: 60, cargoCapacity: 45, cargo, totalCreditsGenerated: 0,
      totalUnitsMoved: 0, x: 0, y: 0, angle: 0,
    };
    const snap = { ...base, player: { ...base.player, cargo: hold }, fleetShips: [ship] } as unknown as SimStateSnapshot;
    const html = (scrapShipId: string | null = null, jobShipId: string | null = null) =>
      renderEmpireBodyHtml(snap, { ...createInitialEmpireState(), tab: 'fleet', open: 'ship:ship-1', scrapShipId, jobShipId });
    return { snap, ship: snap.fleetShips[0], html };
  };

  it('offers a recall first, and scrapping only where the ship waits', () => {
    expect(setup('mining', 'core-0', {}).html()).toContain('data-emp-recall="ship-1"');
    expect(setup('mining', 'core-0', {}).html()).not.toContain('data-emp-scrap');
    expect(setup('recalled', 'core-0', {}).html()).toContain('Flying home');
    expect(setup('parked', 'core-0', {}).html()).toMatch(/data-emp-scrap="ship-1" >Scrap/);
    expect(setup('parked', 'core-1', {}).html()).toMatch(/data-emp-scrap="ship-1" disabled>Scrap/);
    expect(setup('parked', 'core-0', {}).html(null, 'ship-1')).toContain('New job for Digger');
  });

  it('calls as many escorts to fly along as the ship and the research allow', () => {
    const page = (states: string[], known = true, damage?: number, hullId = 'rampart') => {
      const { snap, ship } = setup('patrolling', 'core-0', {});
      return renderEmpireBodyHtml({ ...snap, player: { ...snap.player, hullId }, unlockedResearch: known ? ['wing_command'] : [], fleetShips: states.map((state, i) => ({ ...ship, id: `ship-${i + 1}`, role: 'escort', state, damage })) } as unknown as SimStateSnapshot,
        { ...createInitialEmpireState(), tab: 'fleet', open: 'ship:ship-1' });
    };
    expect(page(['patrolling'], false)).not.toContain('Fly with me');
    expect(page(['patrolling'])).toMatch(/data-emp-call="ship-1" >Fly with me/);
    expect(page(['patrolling', 'wing', 'wing', 'joining', 'wing'])).toMatch(/data-emp-call="ship-1" disabled>Fly with me/);
    expect(page(['patrolling', 'wing', 'wing'], true, 0, 'kestrel')).toMatch(/disabled>Fly with me[^]*the most for this ship\./);
    expect(page(['patrolling', 'wing', 'wing', 'wing', 'wing'], true, 0, 'haven')).toContain('the most for this ship until you research more');
    expect(page(['wing'])).toContain('Flies with you');
    expect(page(['wing'])).not.toContain('Fly with me');
    expect(page(['wing'])).toMatch(/Hull<\/div>100%/);
    expect(page(['wing'], true, 0.755)).toMatch(/Hull<\/div>25%/);
  });

  it('suggests what fits and names what is lost', () => {
    const roomy = setup('parked', 'core-0', { ferrite: 12, helion3: 2 });
    expect(bestTake(roomy.snap, roomy.ship)).toEqual({ ferrite: 12, helion3: 2 });
    expect(roomy.html('ship-1')).toContain('Nothing is lost.');
    expect(scrapSummary(roomy.snap, roomy.ship, { ferrite: 2, helion3: 2 })).toMatchObject({ ok: true, text: expect.stringContaining('Destroyed with the ship: 10 Ferrite Ore.') });
    for (const ferrite of [13, -1, 1.5, NaN]) expect(scrapSummary(roomy.snap, roomy.ship, { ferrite }).ok).toBe(false);
    const full = setup('parked', 'core-0', { ferrite: 12 }, { ferrite: 5000 });
    expect(bestTake(full.snap, full.ship)).toEqual({});
    expect(scrapSummary(full.snap, full.ship, { ferrite: 1 }).ok).toBe(false);
  });
});

describe('chat moderation and deleting an account', () => {
  const line = (id: string, fromPlayerId: string, fromCallsign: string) =>
    ({ id, channel: 'global' as const, systemId: 'core-0', fromPlayerId, fromCallsign, text: `from ${fromCallsign}`, ts: 1 });
  const chatSnap = (blocked?: { playerId: string; callsign: string }[]): SimStateSnapshot => ({
    ...newGameSnapshot(42077),
    multiplayer: {
      playerId: 'me', callsign: 'Me', onlineCount: 3, serverTickHz: 20, peers: [], sharedStructures: [], discoveries: {},
      contracts: [], bpcs: [], blocked,
      chat: [line('c1', 'me', 'Me'), line('c2', 'rude', 'Rude'), line('c3', 'nice', 'Nice')],
    },
  });
  const st = createInitialMpUiState();

  it('offers to report or block others, but not yourself', () => {
    const html = renderChatPanelHtml(chatSnap([]), { ...st, chatMenuId: 'c2' });
    expect(html.match(/data-chat-menu="[^"]+"/g)).toEqual(['data-chat-menu="c2"', 'data-chat-menu="c3"']);
    expect(html.match(/data-chat-report="c2"/g)).toHaveLength(4);
    expect(html).toContain('data-chat-block="rude"');
    expect(html).not.toContain('btn-chat-blocked');
  });

  it('hides what blocked pilots say, and lists them', () => {
    const snap = chatSnap([{ playerId: 'rude', callsign: 'Rude' }]);
    expect(readableChat(snap).map((m) => m.id)).toEqual(['c1', 'c3']);
    const html = renderChatPanelHtml(snap, { ...st, showBlocked: true });
    expect(html).not.toContain('from Rude');
    expect(html).toContain('Blocked pilots (1)');
    expect(html).toContain('data-chat-unblock="rude"');
  });

  it("shows the operator's messages until they are read", () => {
    const snap = chatSnap([]);
    const notices = [{ atMs: 5, text: 'We removed "<b>"' }, { atMs: 9, text: 'Second' }];
    const html = renderChatPanelHtml({ ...snap, multiplayer: { ...snap.multiplayer!, notices } }, st);
    expect(html).toContain('We removed &quot;&lt;b&gt;&quot;');
    expect(html).toContain('data-notices-read="9"');
    expect(renderChatPanelHtml(snap, st)).not.toContain('data-notices-read');
  });

  it('has no such buttons on an older server', () => {
    expect(renderChatPanelHtml(chatSnap(), st)).not.toContain('data-chat-menu');
  });

  it('says why someone cannot write yet, instead of offering a field', () => {
    const panel = (state: Partial<NonNullable<SimStateSnapshot['multiplayer']>>) => {
      const snap = chatSnap([]);
      return renderChatPanelHtml({ ...snap, multiplayer: { ...snap.multiplayer!, ...state } }, st);
    };
    expect(panel({ guest: false, mustAccept: false })).toContain('mp-chat-input');
    for (const [state, wanted] of [
      [{ guest: true, mustAccept: true }, 'btn-chat-password'],
      [{ guest: false, mustAccept: true }, 'btn-chat-accept'],
      [{ guest: false, mustAccept: false, chatClosed: true }, 'closed for now'],
    ] as const) {
      expect(panel(state)).toContain(wanted);
      expect(panel(state)).not.toContain('mp-chat-input');
    }
  });

  it("offers to report another pilot's name, but not your own or the game's", () => {
    const mp = { ...chatSnap([{ playerId: 'rude', callsign: 'Rude' }]).multiplayer!, guest: false };
    const open = (owner: string) => nameMenuButton(mp, 'station', 's1', owner, null) + nameMenuActions(mp, 'station', 's1', owner, 'Them', 'station:s1');
    for (const owner of ['me', 'npc:settlers', '']) expect(open(owner)).toBe('');
    expect(open('nice')).toContain('data-report-name="station" data-id="s1"');
    expect(open('nice')).toContain('data-report-name="pilot" data-id="nice"');
    expect(open('nice')).toContain('data-chat-block="nice"');
    expect(open('rude')).not.toContain('data-chat-block');
    expect(nameMenuButton({ ...mp, guest: undefined }, 'station', 's1', 'nice', null)).toBe('');
  });

  it('offers a guest their data, but no password or code to change', () => {
    const settings = (guest: boolean, form: 'password' | null = null) =>
      renderAccountHtml({ form, message: '', recoveryCode: null }, { url: 'wss://a.example/ws', callsign: 'Me', token: 't', guest });
    expect(settings(true)).toContain('btn-account-export');
    expect(settings(true)).not.toContain('btn-account-password');
    expect(settings(true, 'password')).not.toContain('account-new-password');
    expect(settings(false)).toContain('btn-account-code');
    expect(settings(false, 'password')).toContain('account-new-password');
  });

  it('asks an account for its password before deleting, and a guest for nothing', () => {
    const settings = (guest: boolean | null, deleteOpen: boolean) =>
      renderSettingsHtml(
        {
          mode: 'multiplayer', connState: 'connected', rttMs: 1, onlineCount: 1, muted: false, canInstall: false, native: false, mustRename: false, updateUrl: null, music: '', graphics: '', people: true,
          session: guest === null ? null : { url: 'wss://a.example/ws', callsign: 'Me', token: 't', guest },
        },
        { ...st, deleteOpen },
      );
    expect(settings(null, false)).not.toContain('delete-account');
    expect(settings(false, false)).toContain('btn-mp-delete"');
    expect(settings(false, false)).not.toContain('btn-mp-delete-confirm');
    expect(settings(false, true)).toContain('mp-delete-password');
    expect(settings(true, true)).toContain('btn-mp-delete-confirm');
    expect(settings(true, true)).not.toContain('mp-delete-password');
  });
});
