import { describe, expect, it } from 'vitest';
import { renderDeckHtml } from '../src/client-view/deck-ui';
import { askFriendButton, commsTabsHtml, renderFriendsHtml } from '../src/client-view/friends-ui';
import { getRelayToll, mayUse } from '../src/sim-core/queries';
import type { AccessMode, Friend, MultiplayerSnapshotExt, SharedModularStructure, SimStateSnapshot } from '../src/sim-core/types';

const star = (id: string, name: string) => ({ id, name });
const snapOf = (mp: Partial<MultiplayerSnapshotExt>, over: Partial<SimStateSnapshot> = {}): SimStateSnapshot =>
  ({
    currentSystemId: 'here', knownStars: [star('here', 'Here'), star('there', 'There')], structures: [],
    multiplayer: { playerId: 'me', peers: [], sharedStructures: [], friends: [], friendAsks: [], guest: false, ...mp }, ...over,
  }) as unknown as SimStateSnapshot;
const closed = { openFriend: null, dropFriend: null };

describe('the Friends page', () => {
  const friends: Friend[] = [{ playerId: 'a', callsign: '<Ann>', online: true, systemId: 'there' }, { playerId: 'b', callsign: 'Bo', online: true, systemId: 'here' }, { playerId: 'c', callsign: 'Cy' }];

  it('says where friends are, and sets a course only to those elsewhere', () => {
    const html = renderFriendsHtml(snapOf({ friends }), closed);
    for (const text of ['&lt;Ann&gt;', 'Online, in There', 'Online, in this system', 'Offline']) expect(html).toContain(text);
    const open = (id: string) => renderFriendsHtml(snapOf({ friends }), { ...closed, openFriend: id });
    expect(open('a')).toContain('data-friend-course="there"');
    expect(open('b')).not.toContain('data-friend-course');
    expect(open('c')).not.toContain('data-friend-course');
    expect(renderFriendsHtml(snapOf({ friends }), { openFriend: 'c', dropFriend: 'c' })).toContain('Really remove Cy?');
  });

  it('shows who asks, and asks guests for a password first', () => {
    const friendAsks = [{ playerId: 'd', callsign: 'Di' }];
    const snap = snapOf({ friendAsks });
    expect(commsTabsHtml(snap.multiplayer, 'chat')).toContain('Friends (1 new)');
    expect(renderFriendsHtml(snap, closed).match(/data-friend-answer="d"/g)).toHaveLength(2);
    expect(renderFriendsHtml(snapOf({ guest: true }), closed)).not.toContain('friend-callsign');
  });

  it('offers to ask a stranger, and is missing on an older server', () => {
    const mp = snapOf({ friends }).multiplayer;
    expect(askFriendButton(mp, 'x', 'Xi')).toContain('data-ask-friend="Xi"');
    expect(askFriendButton(mp, 'a', 'Ann')).toBe('');
    const old = snapOf({ friends: undefined }).multiplayer;
    expect(commsTabsHtml(old, 'chat') + askFriendButton(old, 'x', 'Xi')).toBe('');
  });
});

describe('showing where you are', () => {
  it('is off until the pilot ticks it', () => {
    const box = (hideWhere?: boolean) => renderFriendsHtml(snapOf({ hideWhere }), closed).match(/id="friends-show"[^>]*>/)![0];
    expect(box(true)).not.toContain('checked');
    expect(box()).toContain('checked');
  });
});

describe('what friends may use', () => {
  const station = (accessMode: AccessMode, ownerId = 'a') => ({ id: 's', systemId: 'there', hasJumpRelay: true, ownerId, ownerCallsign: ownerId, accessMode, tollCredits: 90 }) as SharedModularStructure;
  const friends = [{ playerId: 'a', callsign: 'Ann' }];

  it('opens stations and frees tolls as the server does', () => {
    const snap = snapOf({ friends });
    expect((['PUBLIC', 'FRIENDS', 'PRIVATE'] as const).map((m) => [mayUse(snap, station(m)), mayUse(snap, station(m, 'x'))])).toEqual([[true, true], [true, false], [false, false]]);
    const toll = (...sharedStructures: SharedModularStructure[]) => getRelayToll(snapOf({ friends, sharedStructures }), 'there', 'core-0').credits;
    expect([toll(station('PUBLIC')), toll(station('FRIENDS')), toll(station('PUBLIC', 'x')), toll(station('PUBLIC', 'x'), station('PUBLIC'))]).toEqual([0, 0, 90, 0]);
  });

  it('lets a captain choose who docks', () => {
    const player = { hullId: 'caravan', shipId: 1, ships: [], order: { type: 'IDLE' }, friendsDock: true } as unknown as SimStateSnapshot['player'];
    const html = renderDeckHtml(snapOf({ friends }, { player, unlockedResearch: [] }));
    expect(html).toMatch(/data-who="friends" aria-pressed="true"/);
    expect(html).toMatch(/data-who="invited" aria-pressed="false"/);
  });
});
