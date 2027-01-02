import { CREW, CREW_ROLES, type CrewMemberView, habitsOf } from '../sim-core/crew';
import { canCommand, MOURN_DAYS, STAY_MORALE, wishOf } from '../sim-core/lives';
import type { SimStateSnapshot } from '../sim-core/types';
import { faceSvg, firstName, rest, roleName, stars } from './crew-ui';
import { type EmpireUiState, escapeHtml } from './empire-ui';
import { icon } from './icons';
import { spokenSafe } from './people-ui';
import { lockedHtml, pageHeadHtml, rowHtml } from './ui-kit';

/** The crew under Empire: who they are, what they have been through, what they would like, and who has settled. */

const count = (n: number, what: string) => `${n} ${n === 1 ? what : `${what}s`}`;

/** The line on the first page of Empire. */
export function crewRowHtml(snap: SimStateSnapshot): string {
  const members = snap.crew?.members ?? [];
  const settled = snap.crewSettled?.length ?? 0;
  if (!members.length && !settled && !snap.crew?.memorial?.length) return lockedHtml('Crew', 'when you hire somebody. Open a planet and tap flat ground');
  const wishes = members.filter((m) => m.wish && !m.wishDone).length;
  const sub = [members.length ? `${members.length} aboard` : 'Nobody aboard', wishes && count(wishes, 'wish').replace('wishs', 'wishes'), settled && `${settled} settled down`].filter(Boolean).join(' · ');
  return rowHtml({ icon: 'ui_crew', title: 'Crew', sub, attrs: 'data-emp-tab="crew"' });
}

function memberHtml(snap: SimStateSnapshot, st: EmpireUiState, m: CrewMemberView): string {
  const id = `crew:${m.id}`;
  const open = st.open === id || st.captainFor === id;
  const now = m.out ? 'On a planet' : m.restMin ? `${m.hurt ? 'Hurt' : m.mourns ? 'Grieving' : 'Rests'}, ${rest(m.restMin)}` : 'Ready';
  const row = `<button type="button" class="vw-row ${open ? 'is-open' : ''}" data-emp-open="${id}" aria-expanded="${open}">${faceSvg({ ...m, hurt: m.restMin > 0 && m.hurt }, 44)}<span class="vw-row-text"><strong>${escapeHtml(m.name)}</strong><small>${roleName(m.role)} ${stars(m.skill)}. ${now}</small></span>${icon(open ? 'ui_down' : 'ui_next')}</button>`;
  if (!open) return row;
  const wish = wishOf(snap, m);
  const part = (title: string, html: string) => `<div><div class="vw-kv-label">${title}</div>${html}</div>`;
  const ships = snap.fleetShips;
  const command = !canCommand(m)
    ? `<p class="vw-muted-note">After ${CREW.skillTrips.at(-1)} trips, ${escapeHtml(firstName(m))} can run one of your AI ships.</p>`
    : m.out || !ships.length
      ? `<p class="vw-muted-note">${escapeHtml(firstName(m))} can run ${ships.length ? 'one of your AI ships once they are back' : 'an AI ship, when you have one'}.</p>`
      : st.captainFor === id
        ? `<p>Which ship? ${escapeHtml(firstName(m))} leaves the crew, and its captain waits for the next ship.</p><div class="vw-btn-row">${ships.map((s) => `<button type="button" class="vw-btn vw-btn-accent" data-captain-crew="${m.id}" data-captain-ship="${escapeHtml(s.id)}">${escapeHtml(s.name)}</button>`).join('')}<button type="button" class="vw-btn vw-btn-ghost" data-captain-for="">Cancel</button></div>`
        : `<div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-accent" data-captain-for="${id}">Give them an AI ship</button></div>`;
  return `${row}<div class="vw-row-body vw-story" data-testid="crew-member">
      ${m.mourns ? `<p class="text-amber">${escapeHtml(firstName(m))} has lost a friend, and rests for ${MOURN_DAYS} days.</p>` : ''}
      ${part(roleName(m.role), escapeHtml(CREW_ROLES[m.role]?.text ?? ''))}
      ${part('Habits', habitsOf(m).map((h) => `${escapeHtml(h.name)}. <span class="text-muted">${escapeHtml(h.text)}</span>`).join('<br>'))}
      ${wish ? part(m.wishDone ? 'A wish that came true' : 'A wish', `${escapeHtml(wish.name)}.${m.wishDone ? '' : ` <span class="text-muted">${escapeHtml(wish.how)}</span>`}`) : ''}
      ${m.friends?.length ? part(m.friends.length > 1 ? 'Friends' : 'Friend', escapeHtml(m.friends.map((f) => f.name).join(', '))) : ''}
      ${part(count(m.trips, 'trip'), m.log?.length ? `<ul class="vw-log">${m.log.map((l) => `<li>${spokenSafe(l.text)}</li>`).join('')}</ul>` : 'No stories yet.')}
      ${command}
    </div>`;
}

export function renderCrewHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const v = snap.crew;
  const members = v?.members ?? [];
  const settled = snap.crewSettled ?? [];
  return `${pageHeadHtml('Crew', v ? `${members.length} of ${v.roster} places taken` : '', 'data-emp-back')}
    ${members.length ? `<div class="vw-rows">${members.map((m) => memberHtml(snap, st, m)).join('')}</div>` : '<p class="vw-muted-note">Nobody is aboard. To hire somebody, open a planet and tap flat ground.</p>'}
    <div class="vw-rows">${rowHtml({ icon: 'ui_people', title: 'Messages', sub: 'What your crew and captains wrote', attrs: 'data-open-people=""' })}</div>
    ${settled.length ? `<h3>Settled down</h3><p class="vw-muted-note">Each of them raises the morale of their colony by ${STAY_MORALE}.</p><div class="vw-lives">${settled.map((m) => `<div class="vw-life">${faceSvg(m, 44)}<div><strong>${escapeHtml(m.name)}</strong><small>Lives on ${escapeHtml(m.place)}, after ${count(m.trips, 'trip')}</small></div></div>`).join('')}</div>` : ''}
    ${v?.memorial?.length ? `<h3>Remembered</h3><ul class="vw-log">${v.memorial.map((t) => `<li>${escapeHtml(t)}</li>`).join('')}</ul>` : ''}`;
}
