import { starById } from '../sim-core/galaxy';
import { isFriend } from '../sim-core/queries';
import type { Friend, MultiplayerCommand, MultiplayerSnapshotExt, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { openRowHtml } from './open-row';
import { calloutHtml } from './ui-kit';

/** The Friends page beside Chat: who asks, one line for each friend, and a field to ask somebody. */

const MAX_FRIENDS = 50; // as maxFriends in server/internal/sim/friends.go

export interface FriendsUiState {
  /** The friend whose line is open. */
  openFriend: string | null;
  /** The friend that one more tap removes. */
  dropFriend: string | null;
}

export type CommsTab = 'chat' | 'friends' | 'wing';

/** The pages of Chat. An older server has no friends, or no wings. */
export function commsTabsHtml(mp: MultiplayerSnapshotExt | undefined, tab: CommsTab): string {
  if (!mp?.friends) return '';
  const asks = mp.friendAsks?.length ?? 0;
  const one = (id: CommsTab, label: string) => `<button type="button" class="vw-seg-btn ${tab === id ? 'active' : ''}" data-comms-tab="${id}" aria-pressed="${tab === id}">${label}</button>`;
  return `<div class="vw-segmented vw-comms-tabs" role="group" aria-label="Chat, friends or wing">${one('chat', 'Chat')}${one('friends', `Friends${asks ? ` (${asks} new)` : ''}`)}${mp.wingAsks ? one('wing', mp.wing ? `Wing (${mp.wing.members.length})` : mp.wingAsks.length ? 'Wing (1 new)' : 'Wing') : ''}</div>`;
}

/** Everything the page shows, to know when to draw it again. */
export const friendsKey = (snap: SimStateSnapshot): unknown => {
  const mp = snap.multiplayer;
  return [mp?.friends, mp?.friendAsks, mp?.hideWhere, mp?.guest, snap.currentSystemId];
};

function whereIs(snap: SimStateSnapshot, f: Friend): string {
  if (!f.online) return 'Offline';
  if (f.systemId === snap.currentSystemId) return 'Online, in this system';
  const star = starById(snap.knownStars, f.systemId!);
  return star ? `Online, in ${escapeHtml(star.name)}` : 'Online, in a system that is not on your map';
}

export function renderFriendsHtml(snap: SimStateSnapshot, st: FriendsUiState): string {
  const mp = snap.multiplayer;
  if (!mp?.friends) return '';
  if (mp.guest) {
    return `<div class="vw-friends"><p class="vw-muted-note">To have friends, set a password first. You keep your pilot.</p>
      <button id="btn-chat-password" type="button" class="vw-btn vw-btn-primary">Set a password</button></div>`;
  }
  const asks = (mp.friendAsks ?? [])
    .map((f) => calloutHtml(`${escapeHtml(f.callsign)} wants to be your friend`, 'Friends pay no toll at each other’s relays. Each of you chooses whether to show where you are.', `
      <button type="button" class="vw-btn vw-btn-accent" data-friend-answer="${escapeHtml(f.playerId)}" data-yes="1">Say yes</button>
      <button type="button" class="vw-btn vw-btn-ghost" data-friend-answer="${escapeHtml(f.playerId)}">No</button>`))
    .join('');
  const rows = mp.friends
    .map((f) => {
      const id = escapeHtml(f.playerId);
      const away = f.online && f.systemId !== snap.currentSystemId && starById(snap.knownStars, f.systemId!);
      const sure = st.dropFriend === f.playerId;
      return openRowHtml({ icon: 'ui_crew', title: escapeHtml(f.callsign), sub: whereIs(snap, f), tone: f.online ? 'good' : '', attrs: `data-friend="${id}"`, open: st.openFriend === f.playerId }, () => `<div class="vw-btn-row">
          ${away ? `<button type="button" class="vw-btn vw-btn-accent" data-friend-course="${escapeHtml(f.systemId!)}">Set course</button>` : ''}
          <button type="button" class="vw-btn ${sure ? 'vw-btn-danger' : 'vw-btn-ghost'}" data-friend-drop="${id}">${sure ? `Really remove ${escapeHtml(f.callsign)}?` : 'Remove friend'}</button></div>`);
    })
    .join('');
  return `<div class="vw-friends">
    ${asks}
    ${rows || '<p class="vw-muted-note">No friends yet. Friends never pay your relay toll, and you can show them where you are. You can also open stations and ships to friends alone.</p>'}
    ${
      mp.friends.length >= MAX_FRIENDS
        ? `<p class="vw-muted-note">You have ${MAX_FRIENDS} friends, which is the most you can have.</p>`
        : `<div class="vw-chat-input-row"><input id="friend-callsign" class="vw-input" type="text" maxlength="40" autocomplete="off" autocapitalize="off" placeholder="Name of a pilot" aria-label="Name of a pilot" />
      <button id="btn-ask-friend" type="button" class="vw-btn vw-btn-primary">Ask</button></div>`
    }
    <label class="vw-mono-dim"><input id="friends-show" type="checkbox" ${mp.hideWhere ? '' : 'checked'} /> Show friends when I am online, and where</label>
  </div>`;
}

/** The button that asks a pilot whose name is on the screen, or nothing where that makes no sense. */
export function askFriendButton(mp: MultiplayerSnapshotExt | undefined, playerId: string, callsign: string): string {
  if (!mp?.friends || mp.guest || isFriend(mp, playerId)) return '';
  return `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-ask-friend="${escapeHtml(callsign)}">Ask to be friends</button>`;
}

export function bindFriends(root: HTMLElement, st: FriendsUiState, dispatch: (cmd: MultiplayerCommand) => void, setCourse: (systemId: string) => void, redraw: () => void): void {
  const on = (selector: string, act: (b: HTMLElement) => void) =>
    root.querySelectorAll<HTMLElement>(selector).forEach((b) =>
      b.addEventListener('click', () => {
        act(b);
        redraw();
      }),
    );
  on('[data-friend]', (b) => {
    st.openFriend = st.openFriend === b.dataset.friend ? null : b.dataset.friend!;
    st.dropFriend = null;
  });
  on('[data-friend-answer]', (b) => dispatch({ type: 'ANSWER_FRIEND', playerId: b.dataset.friendAnswer!, yes: Boolean(b.dataset.yes) }));
  on('[data-friend-drop]', (b) => {
    const id = b.dataset.friendDrop!;
    if (st.dropFriend === id) dispatch({ type: 'DROP_FRIEND', playerId: id });
    st.dropFriend = st.dropFriend === id ? null : id;
  });
  root.querySelectorAll<HTMLElement>('[data-friend-course]').forEach((b) => b.addEventListener('click', () => setCourse(b.dataset.friendCourse!)));
  const name = root.querySelector<HTMLInputElement>('#friend-callsign');
  const ask = () => {
    const callsign = name?.value.trim();
    if (!callsign) return;
    name!.value = '';
    dispatch({ type: 'ASK_FRIEND', callsign });
  };
  root.querySelector('#btn-ask-friend')?.addEventListener('click', ask);
  name?.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') ask();
  });
  root.querySelector('#friends-show')?.addEventListener('change', (e) => dispatch({ type: 'HIDE_WHERE', on: !(e.target as HTMLInputElement).checked }));
}
