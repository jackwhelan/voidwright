import { starById } from '../sim-core/galaxy';
import { flyers, isFriend } from '../sim-core/queries';
import { RULES } from '../sim-core/rules';
import { HULLS } from '../sim-core/catalog';
import type { MultiplayerCommand, WingView, SimStateSnapshot, Wing, WingCallKind, WingMember } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { openRowHtml } from './open-row';
import { calloutHtml, meterHtml, type Tone } from './ui-kit';

/** Wings: up to six pilots who fly together. Their page beside Chat, the strip on the flight screen, and the question to fly along. */

export const WING_COLOR = '#b9a2ff';

export const WING_CALLS: [WingCallKind, string][] = [
  ['help', 'Help me'],
  ['target', 'This one'],
  ['wait', 'Wait'],
  ['dock', 'Dock'],
  ['go', 'Go'],
  ['thanks', 'Thanks'],
];

export const callText = (call: WingCallKind): string => WING_CALLS.find(([c]) => c === call)?.[1] ?? '';

export interface WingUiState {
  /** The member whose line is open. */
  openMember: string | null;
  /** The member that one more tap takes out, or the pilot's own ID for leaving. */
  dropMember: string | null;
  /** The calls on the flight screen are open. */
  callsOpen: boolean;
  /** The messages from wings they left are open. */
  pastOpen: boolean;
}

export const newWingUiState = (): WingUiState => ({ openMember: null, dropMember: null, callsOpen: false, pastOpen: false });

export const wingOf = (snap: Pick<SimStateSnapshot, 'multiplayer' | 'testWing'>): Wing | null => flyers(snap)?.wing ?? null;

/** The others in the wing. */
export const mates = (snap: Pick<SimStateSnapshot, 'multiplayer' | 'testWing'>): WingMember[] => wingOf(snap)?.members.filter((m) => m.playerId !== flyers(snap)!.playerId) ?? [];

const nameOf = (snap: SimStateSnapshot, id: string): string => starById(snap.knownStars, id)?.name ?? 'a system that is not on your map';

/** What a member does, in a few words, and whether that is good news. */
export function doing(snap: SimStateSnapshot, m: WingMember): { text: string; tone: Tone } {
  if (!m.online) return { text: 'Offline', tone: '' };
  if (m.jumpTo) return { text: `Jumping to ${nameOf(snap, m.jumpTo)}`, tone: 'good' };
  const where = m.systemId === snap.currentSystemId ? 'here' : `in ${nameOf(snap, m.systemId)}`;
  if (m.fighting) return { text: `Fighting ${where}`, tone: 'bad' };
  if (m.docked) return { text: `Docked ${where}`, tone: '' };
  return { text: m.systemId === snap.currentSystemId ? 'Here' : `In ${nameOf(snap, m.systemId)}`, tone: m.systemId === snap.currentSystemId ? 'good' : '' };
}

/** What the pilot's own following amounts to, or nothing. */
export function followLine(snap: SimStateSnapshot): string {
  const wing = wingOf(snap);
  const me = wing?.members.find((m) => m.playerId === flyers(snap)!.playerId);
  const leader = wing?.members.find((m) => m.playerId === wing.leaderId);
  if (!me?.follows || !leader) return '';
  if (me.waits === 'docked') return `Undock to follow ${leader.callsign}.`;
  if (me.waits === 'fight') return `You follow ${leader.callsign} once this fight is over.`;
  if (me.waits === 'ground') return `Bring your crew or rover back to follow ${leader.callsign}.`;
  return '';
}

/** Everything the page shows, to know when to draw it again. */
export const wingKey = (snap: SimStateSnapshot): unknown => {
  const mp = flyers(snap);
  const nearby = mp?.wing ? '' : (mp?.peers ?? []).map((p) => p.playerId).join();
  return [mp?.wing, mp?.wingAsks, snap.multiplayer?.wingPast, nearby, snap.currentSystemId];
};

/** Pilots who can be asked: those here, and friends who show that they are online. */
function askable(snap: SimStateSnapshot): { playerId: string; callsign: string; where: string }[] {
  const mp = flyers(snap)!;
  const gone = new Set([mp.playerId, ...(mp.blocked ?? []).map((b) => b.playerId), ...(mp.wing?.members ?? []).map((m) => m.playerId)]);
  const friends = (mp.friends ?? []).filter((f) => f.online && !gone.has(f.playerId)).map((f) => ({ playerId: f.playerId, callsign: f.callsign, where: f.systemId === snap.currentSystemId ? 'Friend, here' : `Friend, in ${nameOf(snap, f.systemId!)}` }));
  for (const f of friends) gone.add(f.playerId);
  return [...friends, ...mp.peers.filter((p) => !gone.has(p.playerId)).map((p) => ({ playerId: p.playerId, callsign: p.callsign, where: isFriend(mp, p.playerId) ? 'Friend, here' : 'In this system' }))];
}

function asksHtml(mp: WingView): string {
  return (mp.wingAsks ?? [])
    .map((a) => {
      const id = escapeHtml(a.playerId);
      return calloutHtml(
        `${escapeHtml(a.callsign)} asks you to fly together`,
        `${a.with.length ? `Also in the wing: ${escapeHtml(a.with.join(', '))}. ` : ''}While you are in it, they see where you are.`,
        `<button type="button" class="vw-btn vw-btn-accent" data-wing-answer="${id}" data-yes="1">Yes</button><button type="button" class="vw-btn vw-btn-ghost" data-wing-answer="${id}">No</button>`,
      );
    })
    .join('');
}

const callButtons = (): string => WING_CALLS.map(([call, label]) => `<button type="button" class="vw-btn vw-btn-ghost" data-wing-call="${call}">${label}</button>`).join('');

function memberHtml(snap: SimStateSnapshot, m: WingMember, st: WingUiState): string {
  const wing = wingOf(snap)!;
  const mp = flyers(snap)!;
  const mine = m.playerId === mp.playerId;
  const id = escapeHtml(m.playerId);
  const now = doing(snap, m);
  const leads = m.playerId === wing.leaderId;
  const title = `${escapeHtml(m.callsign)}${mine ? ' (you)' : ''}`;
  const bars = `<div class="vw-wing-bars"><small>Shield</small>${meterHtml(m.shield, 1)}<small>Hull</small>${meterHtml(m.hull, 1, m.hull < 0.35 ? 'bad' : 'good')}</div>`;
  const away = m.systemId !== snap.currentSystemId && starById(snap.knownStars, m.systemId);
  const sure = st.dropMember === m.playerId;
  const lead = wing.leaderId === mp.playerId;
  return openRowHtml(
    { icon: 'ui_ship', title, sub: [leads ? 'Leads' : m.follows ? 'Follows' : '', now.text].filter(Boolean).map(escapeHtml).join(' · '), end: escapeHtml(HULLS[m.hullId]?.name ?? ''), tone: now.tone, attrs: `data-wing-member="${id}"`, open: st.openMember === m.playerId },
    () => `${bars}${
      mine
        ? ''
        : `<div class="vw-btn-row">
        ${away ? `<button type="button" class="vw-btn vw-btn-accent" data-wing-course="${escapeHtml(m.systemId)}">Set course</button>` : ''}
        ${lead && m.online ? `<button type="button" class="vw-btn vw-btn-ghost" data-wing-lead="${id}">Let them lead</button>` : ''}
        ${lead ? `<button type="button" class="vw-btn ${sure ? 'vw-btn-danger' : 'vw-btn-ghost'}" data-wing-drop="${id}">${sure ? 'Really take them out?' : 'Take out of the wing'}</button>` : ''}</div>`
    }`,
  );
}

/** The Wing page. `chat` is the wing's own channel, which the chat module draws. */
export function renderWingHtml(snap: SimStateSnapshot, st: WingUiState, chat: string, past = ''): string {
  const mp = flyers(snap);
  if (!mp?.wingAsks) return '';
  const wing = mp.wing;
  const full = (wing?.members.length ?? 0) >= RULES.wing.most;
  const ask = full
    ? ''
    : askable(snap)
        .map((p) => `<div class="vw-line"><div><strong>${escapeHtml(p.callsign)}</strong><small>${escapeHtml(p.where)}</small></div><button type="button" class="vw-btn vw-btn-accent" data-wing-ask="${escapeHtml(p.playerId)}">Ask</button></div>`)
        .join('');
  const nobody = '<p class="vw-muted-note">Nobody to ask right now. You can ask pilots in your system, and friends who show that they are online.</p>';
  if (!wing) {
    return `<div class="vw-friends vw-wing">${asksHtml(mp)}
      <p class="vw-muted-note">Fly with up to ${RULES.wing.most - 1} others for an evening. You see where everyone is, can jump together, and are all paid in full for what you fight together.</p>
      ${ask || nobody}
      ${past}</div>`;
  }
  const me = wing.members.find((m) => m.playerId === mp.playerId);
  const leader = wing.members.find((m) => m.playerId === wing.leaderId);
  const leads = wing.leaderId === mp.playerId;
  const leaving = st.dropMember === mp.playerId;
  const course = wing.course ? `${leads ? 'You fly' : `${escapeHtml(leader?.callsign ?? '')} flies`} to ${escapeHtml(nameOf(snap, wing.course))}.` : '';
  const follow = leads
    ? `<p class="vw-muted-note">You lead. Whoever follows jumps when you do. ${course}</p>`
    : `<button type="button" class="vw-btn vw-btn-big ${me?.follows ? 'vw-btn-ghost' : 'vw-btn-primary'}" data-wing-follow="${me?.follows ? '' : '1'}">${me?.follows ? 'Stop following' : 'Follow'} ${escapeHtml(leader?.callsign ?? '')}</button>
      <p class="vw-muted-note">${escapeHtml(followLine(snap)) || `${me?.follows ? 'You jump when they do.' : 'Press it once, and you jump when they do.'} ${course}`}</p>`;
  return `<div class="vw-friends vw-wing">${asksHtml(mp)}
    ${wing.members.map((m) => memberHtml(snap, m, st)).join('')}
    ${follow}
    <div class="vw-wing-calls" role="group" aria-label="Calls">${callButtons()}</div>
    ${chat}
    ${ask ? `<h4 class="vw-wing-head">Ask somebody else</h4>${ask}` : ''}
    <button type="button" class="vw-btn ${leaving ? 'vw-btn-danger' : 'vw-btn-ghost'}" data-wing-leave="1">${leaving ? 'Really leave the wing?' : 'Leave the wing'}</button>
    ${past}
  </div>`;
}

/** The wing on the flight screen: a line for each of the others, then Follow and the calls. */
export function wingStripHtml(snap: SimStateSnapshot, st: WingUiState): string {
  const wing = wingOf(snap);
  if (!wing) return '';
  const me = wing.members.find((m) => m.playerId === flyers(snap)!.playerId);
  const lines = mates(snap)
    .map((m) => {
      const now = doing(snap, m);
      const call = wing.calls.filter((c) => c.playerId === m.playerId).at(-1);
      return `<button type="button" class="vw-wing-mate ${m.online ? '' : 'is-away'} ${now.tone ? `is-${now.tone}` : ''}" data-wing-open="${escapeHtml(m.playerId)}">
        <span><strong>${m.playerId === wing.leaderId ? '<i title="Leads">★</i> ' : ''}${escapeHtml(m.callsign)}</strong><small>${call ? `“${callText(call.call)}”` : escapeHtml(now.text)}</small></span>
        <span class="vw-wing-hp"><i style="width:${Math.round(m.shield * 100)}%"></i><b class="${m.hull < 0.35 ? 'is-low' : ''}" style="width:${Math.round(m.hull * 100)}%"></b></span></button>`;
    })
    .join('');
  const follow = wing.leaderId === me?.playerId ? '' : `<button type="button" class="vw-btn vw-btn-xs ${me?.follows ? 'vw-btn-accent' : 'vw-btn-ghost'}" data-wing-follow="${me?.follows ? '' : '1'}" aria-pressed="${Boolean(me?.follows)}">${me?.follows ? 'Following' : 'Follow'}</button>`;
  const wait = followLine(snap);
  // The calls take the place of the lines while they are open, so that the strip never grows over the view.
  return `${st.callsOpen ? `<div class="vw-wing-calls" role="group" aria-label="Calls">${callButtons()}</div>` : lines}<div class="vw-wing-acts">${follow}<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-wing-calls aria-expanded="${st.callsOpen}">${st.callsOpen ? 'Close' : 'Call'}</button></div>
    ${wait ? `<p>${escapeHtml(wait)}</p>` : ''}`;
}

export interface WingActions {
  dispatch(cmd: MultiplayerCommand): void;
  setCourse(systemId: string): void;
  /** Opens the Wing page. */
  open(): void;
  redraw(): void;
}

/** One listener for the page, the strip and the question, whose contents change all the time. */
export function bindWing(root: HTMLElement, st: WingUiState, act: WingActions, me: () => string): void {
  root.addEventListener('click', (e) => {
    const b = (e.target as HTMLElement).closest<HTMLElement>('button');
    const d = b?.dataset;
    if (!d || !root.contains(b)) return;
    const armed = st.dropMember;
    st.dropMember = null;
    if (d.wingAnswer) act.dispatch({ type: 'ANSWER_WING', playerId: d.wingAnswer, yes: Boolean(d.yes) });
    else if (d.wingAsk) act.dispatch({ type: 'ASK_WING', playerId: d.wingAsk });
    else if (d.wingFollow !== undefined) act.dispatch({ type: 'FOLLOW_WING', on: Boolean(d.wingFollow) });
    else if (d.wingLead) act.dispatch({ type: 'LEAD_WING', playerId: d.wingLead });
    else if (d.wingMember) st.openMember = st.openMember === d.wingMember ? null : d.wingMember;
    else if (d.wingCalls !== undefined) st.callsOpen = !st.callsOpen;
    else if (d.wingPast) st.pastOpen = !st.pastOpen;
    else if (d.wingCourse) return act.setCourse(d.wingCourse);
    else if (d.wingOpen) {
      st.openMember = d.wingOpen;
      return act.open();
    } else if (d.wingCall) {
      act.dispatch({ type: 'WING_CALL', call: d.wingCall as WingCallKind });
      st.callsOpen = false;
    } else if (d.wingDrop) {
      if (armed === d.wingDrop) act.dispatch({ type: 'DROP_FROM_WING', playerId: d.wingDrop });
      else st.dropMember = d.wingDrop;
    } else if (d.wingLeave) {
      if (armed === me()) act.dispatch({ type: 'LEAVE_WING' });
      else st.dropMember = me();
    } else return;
    act.redraw();
  });
}

/** The question on the flight screen, for the first who asks. */
export function wingAskHtml(mp: WingView | undefined): string {
  const a = mp?.wingAsks?.[0];
  if (!a) return '';
  const id = escapeHtml(a.playerId);
  return `<span><strong>${escapeHtml(a.callsign)}</strong> asks you to fly together${a.with.length ? `, with ${escapeHtml(a.with.join(', '))}` : ''}. They will see where you are.</span>
    <button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-wing-answer="${id}" data-yes="1">Yes</button>
    <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-wing-answer="${id}">No</button>`;
}
