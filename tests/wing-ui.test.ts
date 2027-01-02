import { describe, expect, it } from 'vitest';
import { commsTabsHtml } from '../src/client-view/friends-ui';
import { wingPastHtml } from '../src/client-view/mp-ui';
import { newWingUiState, renderWingHtml, wingAskHtml, wingStripHtml } from '../src/client-view/wing-ui';
import type { MultiplayerSnapshotExt, SimStateSnapshot, Wing, WingMember } from '../src/sim-core/types';

const member = (playerId: string, over: Partial<WingMember> = {}): WingMember => ({ playerId, callsign: playerId, online: true, systemId: 'here', hullId: 'vesper', hull: 1, shield: 1, ...over }) as WingMember;
const wing = (members: WingMember[], over: Partial<Wing> = {}): Wing => ({ id: 'w', leaderId: members[0].playerId, members, calls: [], chat: [], ...over });
const snapOf = (mp: Partial<MultiplayerSnapshotExt>, over: Partial<SimStateSnapshot> = {}): SimStateSnapshot =>
  ({
    currentSystemId: 'here', knownStars: [{ id: 'here', name: 'Here' }, { id: 'there', name: 'There' }],
    multiplayer: { playerId: 'me', peers: [], friends: [], blocked: [], wingAsks: [], ...mp }, ...over,
  }) as unknown as SimStateSnapshot;
const page = (snap: SimStateSnapshot, over = {}) => renderWingHtml(snap, { ...newWingUiState(), ...over }, '');

describe('the Wing page', () => {
  it('offers pilots here and friends who show that they are online, each once, and nobody who is blocked', () => {
    const peers = ['a', 'b', 'c'].map((playerId) => ({ playerId, callsign: `<${playerId}>` })) as MultiplayerSnapshotExt['peers'];
    const friends = [{ playerId: 'a', callsign: 'a', online: true, systemId: 'here' }, { playerId: 'f', callsign: 'f', online: true, systemId: 'there' }, { playerId: 'g', callsign: 'g' }];
    const html = page(snapOf({ peers, friends, blocked: [{ playerId: 'c', callsign: 'c' }] }));
    expect([...html.matchAll(/data-wing-ask="(.)"/g)].map((m) => m[1])).toEqual(['a', 'f', 'b']);
    expect(html).toContain('&lt;b&gt;');
  });

  it('asks nobody else once the wing is full', () => {
    const peers = [{ playerId: 'x', callsign: 'x' }] as MultiplayerSnapshotExt['peers'];
    const some = (n: number) => wing(['me', 'a', 'b', 'c', 'd', 'e'].slice(0, n).map((id) => member(id)));
    expect(page(snapOf({ peers, wing: some(5) }))).toContain('data-wing-ask="x"');
    expect(page(snapOf({ peers, wing: some(6) }))).not.toContain('data-wing-ask="x"');
  });

  it('lets only whoever leads take others out, and only the others follow', () => {
    const led = snapOf({ wing: wing([member('me'), member('a', { systemId: 'there' })]) });
    expect(page(led, { openMember: 'a' })).toMatch(/data-wing-course="there"[\s\S]*data-wing-lead="a"[\s\S]*data-wing-drop="a"/);
    expect(page(led)).not.toContain('data-wing-follow');
    expect(page(led, { openMember: 'a', dropMember: 'a' })).toContain('Really take them out?');
    const follows = snapOf({ wing: wing([member('a'), member('me', { follows: true, waits: 'docked' })]) });
    expect(page(follows, { openMember: 'a' })).not.toContain('data-wing-drop');
    expect(page(follows)).toContain('Undock to follow a.');
  });

  it('has a tab that says who asks, and none on an older server', () => {
    const wingAsks = [{ playerId: 'a', callsign: 'Ann', with: ['Bo'] }];
    expect(commsTabsHtml(snapOf({ wingAsks }).multiplayer, 'chat')).toContain('Wing (1 new)');
    expect(commsTabsHtml(snapOf({ wingAsks: undefined }).multiplayer, 'chat')).not.toContain('Wing');
    expect(wingAskHtml(snapOf({ wingAsks }).multiplayer)).toMatch(/Ann.*with Bo.*see where you are/);
  });
});

describe('messages from a wing that is over', () => {
  it('stay to be reported, also those of a pilot who was blocked since', () => {
    const wingPast = [{ id: 'm1', channel: 'wing', fromPlayerId: 'a', fromCallsign: 'Ann', text: 'harm', ts: 1 }] as unknown as MultiplayerSnapshotExt['wingPast'];
    const snap = snapOf({ wingPast, blocked: [{ playerId: 'a', callsign: 'Ann' }], guest: false });
    const past = (pastOpen: boolean) => wingPastHtml(snap, { chatMenuId: 'm1', wing: { ...newWingUiState(), pastOpen } });
    expect(past(false)).not.toContain('harm');
    expect(past(true)).toMatch(/harm[\s\S]*data-chat-report/);
    expect(renderWingHtml(snap, newWingUiState(), '', past(true))).toContain('harm');
    expect(wingPastHtml(snapOf({}), { chatMenuId: null, wing: newWingUiState() })).toBe('');
  });
});

describe('the wing on the flight screen', () => {
  it('has a line for each of the others, with what they say', () => {
    const a = member('a', { jumpTo: 'there', hull: 0.2 });
    const html = wingStripHtml(snapOf({ wing: wing([a, member('me'), member('b', { online: false })]) }), newWingUiState());
    expect(html).toContain('Jumping to There');
    expect(html).toContain('is-low');
    expect(html).toContain('Offline');
    expect(html).not.toContain('data-wing-open="me"');
    const says = wing([a, member('me')], { calls: [{ n: 1, playerId: 'a', call: 'wait', systemId: 'here' }, { n: 2, playerId: 'a', call: 'help', systemId: 'here' }] });
    expect(wingStripHtml(snapOf({ wing: says }), newWingUiState())).toContain('“Help me”');
  });

  it('shows a test wing in solo', () => {
    const online = snapOf({ wing: wing([member('a'), member('me')]) });
    const solo = { ...online, multiplayer: undefined, testWing: online.multiplayer } as SimStateSnapshot;
    expect(wingStripHtml(solo, newWingUiState())).toContain('data-wing-open="a"');
  });
});
