import { RESOURCES } from '../sim-core/catalog';
import {
  CAVE,
  CREW,
  CREW_GOALS,
  CREW_HABITS,
  CREW_ITEMS,
  CREW_PLACES,
  CREW_ROLES,
  crewChoiceCost,
  crewChoices,
  crewOdds,
  crewRisk,
  fit,
  friendsAlong,
  habitsOf,
  mostOf,
  packCost,
  packSlots,
  UNDER_KINDS,
  type CaveView,
  type CrewMember,
  type CrewPack,
  type CrewView,
} from '../sim-core/crew';
import { FRIEND_ODDS } from '../sim-core/lives';
import type { Expedition, SurfaceView } from '../sim-core/expedition';
import { ownCargo } from '../sim-core/hauls';
import { hexNeighbors, PLANET_RULES, SITES, TERRAIN_BY_CHAR } from '../sim-core/planets';
import type { ResourceId, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { icon } from './icons';

/** The cards about a crew: who goes, what they pack, how a trip stands, and what is underground. */

export const btn = (act: string, label: string, kind = 'ghost', disabled = false, title = '') =>
  `<button type="button" class="vw-btn vw-btn-xs vw-btn-${kind}" data-pl="${act}" ${disabled ? 'disabled' : ''} ${title ? `title="${escapeHtml(title)}"` : ''}>${escapeHtml(label)}</button>`;

const ROLE_COLORS: Record<string, string> = { geologist: '#e5a445', engineer: '#5aa9e6', medic: '#5bbd86', guard: '#e05a4f', pilot: '#c78bd8' };
const SKIN = ['#f2cfae', '#e0ac82', '#c68a5e', '#9a6239', '#6d4326', '#4b2e1c'];
const HAIR = ['#1d1a1a', '#3b2417', '#6e4322', '#a8692f', '#d8b26a', '#8d8f94', '#7c2f22', '#2e3d5c'];

/** A small portrait drawn from a number, the same each time. */
export function faceSvg(m: Pick<CrewMember, 'face' | 'role' | 'hurt'>, size = 44): string {
  let n = m.face;
  const pick = (of: number) => {
    const at = n % of;
    n = Math.floor(n / of);
    return at;
  };
  const skin = SKIN[pick(SKIN.length)];
  const hair = HAIR[pick(HAIR.length)];
  const cut = pick(6);
  const eyes = pick(3);
  const mouth = pick(3);
  const extra = pick(5);
  const wide = 9.5 + pick(3) * 0.8;
  const suit = ROLE_COLORS[m.role] ?? '#8a94a3';
  const hairs = [
    `<path d="M${24 - wide} 21c-1-12 6-15 ${wide}-15s${wide} 3 ${wide} 15c-3-6-5-8-${wide}-8s-${wide - 2} 2-${wide} 8z" fill="${hair}"/>`,
    `<path d="M${23 - wide} 32c-3-20 3-26 ${wide + 1}-26s${wide + 4} 6 ${wide + 1} 26l-3-13c-4-1-6-3-8-5-2 3-5 5-9 5z" fill="${hair}"/>`,
    `<path d="M${24 - wide + 1} 15c3-8 14-8 ${2 * wide - 2} 0-6-3-13-3-${2 * wide - 2} 0z" fill="${hair}"/>`,
    `<path d="M22 4h4l2 11h-8z" fill="${hair}"/>`,
    `<g fill="${hair}"><circle cx="16" cy="13" r="5"/><circle cx="22" cy="9" r="6"/><circle cx="29" cy="10" r="5.5"/><circle cx="33" cy="15" r="4"/></g>`,
    '',
  ][cut];
  const eye = [
    '<circle cx="20" cy="23" r="1.4"/><circle cx="28" cy="23" r="1.4"/>',
    '<path d="M18 23.5q2-2 4 0M26 23.5q2-2 4 0" fill="none" stroke="#1b2028" stroke-width="1.4"/>',
    '<path d="M18 23h4M26 23h4" stroke="#1b2028" stroke-width="1.8"/>',
  ][eyes];
  const lips = ['M21 30q3 2.5 6 0', 'M21 30.5h6', 'M21 30.5q4 1.5 6-1'][mouth];
  const more = [
    '',
    '<g fill="none" stroke="#cfd8e3" stroke-width="1.2"><circle cx="20" cy="23" r="3.3"/><circle cx="28" cy="23" r="3.3"/><path d="M23.3 23h1.4"/></g>',
    `<path d="M${24 - wide + 1} 27q0 9 ${wide - 1} 9t${wide - 1}-9q-2 3-4 2-3-2-5-1-2-1-5 1-2 1-4-2z" fill="${hair}" opacity=".9"/>`,
    '<path d="M31 18l2 8" stroke="#8f4a3a" stroke-width="1.2"/>',
    '',
  ][extra];
  return `<svg class="vw-face ${m.hurt ? 'is-hurt' : ''}" width="${size}" height="${size}" viewBox="0 0 48 48" aria-hidden="true"><rect width="48" height="48" rx="8" fill="#18222e"/>
    <path d="M8 48c0-9 7-12 16-12s16 3 16 12z" fill="${suit}"/><path d="M19 33h10v5q-5 3-10 0z" fill="${skin}"/><ellipse cx="24" cy="23" rx="${wide}" ry="11.5" fill="${skin}"/>
    ${hairs}<g fill="#1b2028">${eye}</g><path d="${lips}" fill="none" stroke="#7a3a30" stroke-width="1.4" stroke-linecap="round"/>${more}
    ${m.hurt ? '<path d="M14 15l19-3v5l-19 3z" fill="#f3f5f7"/><path d="M25 12v6" stroke="#e05a4f" stroke-width="2"/>' : ''}</svg>`;
}

export const roleName = (role: string) => CREW_ROLES[role]?.name ?? role;
export const stars = (skill: number) => '★'.repeat(skill) + '☆'.repeat(Math.max(0, 3 - skill));
export const rest = (min: number) => (min >= 48 * 60 ? `${Math.ceil(min / 1440)} days` : min >= 90 ? `${Math.ceil(min / 60)} h` : `${min} min`);
export const firstName = (m: Pick<CrewMember, 'name'>) => m.name.split(' ')[0];
const goodsText = (goods: Partial<Record<ResourceId, number>> | undefined) =>
  (Object.entries(goods ?? {}) as [ResourceId, number][]).filter(([, n]) => n > 0).map(([id, n]) => `${n} ${RESOURCES[id].name}`).join(', ');
const goalText = (g: (typeof CREW_GOALS)[number]) => g.text.replace('{n}', String(g.need));

/** What the player is packing. */
export interface PackDraft extends CrewPack {
  hex: number;
}

/** The number on the ground button while a crew waits, or ''. */
export const waitText = (e: Expedition) => (e.waitHours ? (e.waitHours > 48 ? `${Math.floor(e.waitHours / 24)} days` : `${e.waitHours} h`) : '');

export function packHtml(snap: SimStateSnapshot, view: CrewView, v: SurfaceView, d: PackDraft, letGo: number, news: string): string {
  const { credits } = snap.player;
  const here = snap.warehouses[snap.currentSystemId] ?? {};
  const own = ownCargo(snap);
  const cost = packCost(view, d, (id) => own(id) + (here[id] ?? 0));
  const used = packSlots(d.items);
  const goal = CREW_GOALS.find((g) => g.id === d.goal);
  const goalOk = !(d.goal === 'under' && v.noWays);
  const people = view.members.map((m) => {
    const on = d.crew.includes(m.id);
    const state = m.restMin ? `${m.hurt ? 'hurt' : 'rests'}, ${rest(m.restMin)}` : stars(m.skill);
    return `<button type="button" class="vw-person ${on ? 'is-on' : ''}" data-pl="who:${m.id}" aria-pressed="${on}" ${m.restMin ? 'disabled' : ''}>${faceSvg(m)}<strong>${escapeHtml(firstName(m))}</strong><span>${roleName(m.role)}</span><span>${state}</span></button>`;
  }).join('');
  const room = view.members.length < view.roster;
  const offers = view.candidates.map((m) =>
    `<div class="vw-build-row"><div class="vw-person-line">${faceSvg(m)}<div><strong>${escapeHtml(m.name)}, ${roleName(m.role)}</strong><div class="vw-mono-dim">${escapeHtml(CREW_ROLES[m.role]?.text ?? '')}</div><div class="vw-mono-dim">${escapeHtml(`${CREW_HABITS[m.habit]?.name}: ${CREW_HABITS[m.habit]?.text}`)}</div></div></div>${
      btn(`hire:${m.id}`, `Hire (${CREW.hireCredits} cr)`, 'accent', !room || credits < CREW.hireCredits)}</div>`).join('');
  const hire = `<div class="vw-mono-dim">${view.members.length} of ${view.roster} places taken. Somebody new looks for work every day.</div>${offers || '<div class="vw-mono-dim">Nobody else today.</div>'}`;
  const about = view.members.map((m) =>
    `<div class="vw-build-row"><div class="vw-person-line">${faceSvg({ ...m, hurt: m.restMin > 0 && m.hurt }, 36)}<div><strong>${escapeHtml(m.name)}</strong> <span class="vw-mono-dim">${roleName(m.role)} ${stars(m.skill)}, ${m.trips === 1 ? '1 trip' : `${m.trips} trips`}</span><div class="vw-mono-dim">${escapeHtml(CREW_ROLES[m.role]?.text ?? '')}</div><div class="vw-mono-dim">${habitsOf(m).map((h) => `${h.name}: ${h.text}`).map(escapeHtml).join('<br>')}</div></div></div>${
      m.out ? '' : btn(`letgo:${m.id}`, letGo === m.id ? 'Really?' : 'Let go', letGo === m.id ? 'danger' : 'ghost')}</div>`).join('');
  const items = CREW_ITEMS.map((i) => {
    const n = d.items[i.id] ?? 0;
    const own = view.gear[i.id] ?? 0;
    return `<div class="vw-build-row"><div><strong>${i.name}</strong> <span class="vw-mono-dim">${i.slots === 1 ? '1 slot' : `${i.slots} slots`}, ${own ? `you own ${own}` : `${i.credits} cr`}</span><div class="vw-mono-dim">${escapeHtml(i.text)}</div></div>
      <div class="vw-stepper">${btn(`less:${i.id}`, '−', 'ghost', n <= 0, `Less ${i.name}`)}<b>${n}</b>${btn(`more:${i.id}`, '+', 'ghost', n >= mostOf(view, i.id) || used + i.slots > view.slots, `More ${i.name}`)}</div></div>`;
  }).join('');
  const why = !d.crew.length ? 'Choose who goes.' : !goalOk ? 'There is nothing to go down into here.' : used > view.slots ? 'That is more than the lander holds.' : credits < cost.credits ? `This costs ${cost.credits.toLocaleString()} cr.` : '';
  const packed = CREW_ITEMS.filter((i) => d.items[i.id]).map((i) => `${d.items[i.id]! > 1 ? `${d.items[i.id]} × ` : ''}${i.name.toLowerCase()}`).join(', ');
  const last = view.last && view.last.crew.some((id) => view.members.some((m) => m.id === id && !m.restMin && !m.out));
  return `<div class="vw-card" data-testid="crew-pack"><div class="vw-card-head"><div class="vw-card-title">Send a crew</div>${btn('unpack', 'Back')}</div>
      ${view.members.length ? `<div class="vw-people">${people}</div><div class="vw-mono-dim">Up to ${CREW.size} go. They rest ${CREW.restHours} h after a trip.</div>${friendsAlong(view.members.filter((m) => d.crew.includes(m.id)).map((m) => ({ ...m, hurt: false }))) ? `<div class="vw-mono-dim text-success">Friends go together: +${FRIEND_ODDS}% on every choice.</div>` : ''}` : `<p class="vw-muted-note">You have no crew yet. Hire somebody, and they can go at once.</p>${hire}`}
    </div>
    ${view.members.length ? `<div class="vw-card"><div class="vw-card-title">What for?</div>
      <div class="vw-btn-row">${CREW_GOALS.map((g) => btn(`goal:${g.id}`, g.name, g.id === d.goal ? 'accent' : 'ghost', g.id === 'under' && v.noWays)).join('')}</div>
      <div class="vw-mono-dim">${goal ? `${escapeHtml(goalText(goal))} Worth ${goal.data} Survey Data.` : ''}</div></div>
    <div class="vw-card"><div class="vw-card-head"><div class="vw-card-title">Equipment</div><span class="vw-mono-dim ${used > view.slots ? 'text-danger' : ''}">${used} / ${view.slots} slots</span></div>
      <div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${Math.min(100, (100 * used) / view.slots)}%"></div></div>
      <div class="vw-mono-dim">${packed || 'Nothing packed.'}</div>
      <div class="vw-btn-row">${btn('packforme', 'Pack for me')}${last ? btn('again', 'Same as last time') : ''}</div>
      <details data-keep="gear"><summary class="vw-mono-dim">Choose yourself</summary>${items}</details>
      <div class="vw-mono-dim">${cost.credits ? `${cost.credits.toLocaleString()} cr for what you lack${cost.lacking.length ? `, with ${cost.lacking.map(([id, n]) => `${n} ${RESOURCES[id].name}`).join(' and ')} at twice their value` : ''}.` : 'You have all of it.'} Unused equipment comes home.</div>
    </div>
    <details class="vw-card" data-keep="hire"><summary class="vw-card-title">Hire (${view.candidates.length} today)</summary>${hire}</details>
    <details class="vw-card" data-keep="about"><summary class="vw-card-title">Your crew</summary><div class="vw-mono-dim">Their stories and wishes are under Empire, Crew.</div>${about}${view.memorial?.length ? `<div class="vw-mono-dim">Remembered: ${view.memorial.map(escapeHtml).join('; ')}.</div>` : ''}</details>
    <div class="vw-pack-go"><button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-pl="crewland" ${why ? 'disabled' : ''}>${cost.credits ? `Land here, ${cost.credits.toLocaleString()} cr` : 'Land here'}</button>${why ? `<span class="vw-mono-dim text-amber">${why}</span>` : ''}</div>` : ''}${news}`;
}

export const hullText = (e: Expedition) => {
  const most = e.maxHull ?? PLANET_RULES.rover.hull;
  return `<span class="co-hull ${e.hull <= 1 ? 'text-danger' : ''}">Hull ${Math.max(0, e.hull)} of ${most}</span>`;
};

/** The one thing to do. */
const big = (act: string, label: string, kind = 'primary') => `<button type="button" class="vw-btn vw-btn-${kind} vw-btn-big" data-pl="${act}">${escapeHtml(label)}</button>`;

const facesHtml = (e: Expedition) =>
  `<div class="vw-crew-faces">${(e.crew ?? []).map((m) => `<div title="${escapeHtml(CREW_ROLES[m.role]?.text ?? '')}">${faceSvg(m, 34)}<span class="${m.hurt ? 'text-danger' : ''}">${escapeHtml(firstName(m))}<br>${m.hurt ? 'hurt' : roleName(m.role)}</span></div>`).join('')}</div>`;

const itemBtn = (e: Expedition, id: string, label: string, kind = 'ghost') => {
  const left = e.items?.[id] ?? 0;
  return left > 0 ? btn(`use:${id}`, left > 1 ? `${label} (${left})` : label, kind) : '';
};

/** The way back. It asks first when the power runs out on the way and the finds would be lost. */
export const homeButton = (ask: boolean): string =>
  ask ? `<p class="co-note text-danger">The power runs out on the way, and what the rover carries is lost.</p>${big('home', 'Drive back anyway', 'danger')}` : big('home', 'Drive back');

/** A crew with a ship of its own that works by itself, seen from above. */
export function aloneHtml(e: Expedition): string {
  const goal = CREW_GOALS.find((g) => g.id === e.goal);
  const carried = goodsText(e.haul);
  const safe = goodsText(e.stored);
  return `<div class="vw-card co-trip" data-testid="crew-alone"><div class="vw-card-head">${facesHtml(e)}${hullText(e)}</div>
    <p class="co-note">${e.homeward ? 'They go back to their ship.' : 'They work by themselves, and do only what is safe.'}</p>
    ${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
    <div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${(100 * e.power) / e.maxPower}%"></div></div>
    <p class="co-note">Power ${e.power} of ${e.maxPower}.${goal ? ` ${escapeHtml(goal.name)}: ${e.done ?? 0} of ${goal.need}.` : ''}</p>
    ${big('alone:off', 'Steer them myself', 'ghost')}${e.homeward ? '' : big('end', 'Call them back', 'ghost')}
    ${carried ? `<p class="co-note">Carrying ${carried}.</p>` : ''}${safe ? `<p class="co-note text-success">Stored: ${safe}.</p>` : ''}</div>`;
}

/** How a trip stands, with what can be done now. */
export function tripHtml(v: SurfaceView, e: Expedition, back: number, driving: boolean, confirm: boolean, askHome = false): string {
  const volume = (Object.entries(e.haul) as [ResourceId, number][]).reduce((sum, [id, n]) => sum + n * RESOURCES[id].volumePerUnit, 0);
  const goal = CREW_GOALS.find((g) => g.id === e.goal);
  const atLander = e.hex === e.landing;
  const camps = e.camps ?? [];
  const atCamp = camps.includes(e.hex);
  const deposit = v.features[e.hex]?.deposit;
  const ground = TERRAIN_BY_CHAR[v.tiles[e.hex]];
  const carried = goodsText(e.haul);
  const safe = goodsText(e.stored);
  const actions = e.site || driving ? '' : [
    !atLander && !atCamp && ground?.rough !== 'W' && itemBtn(e, 'camp', 'Make camp', 'amber'),
    deposit && !e.dug?.includes(e.hex) && (e.items?.drill ?? 0) > 0 && btn('use:drill', `Drill ${RESOURCES[deposit.resourceId].name}, ${CREW.drillPower} power`, 'amber', e.power < CREW.drillPower),
    e.crew?.some((m) => m.hurt) && itemBtn(e, 'medkit', 'Treat the injured', 'amber'),
    itemBtn(e, 'scanner', 'Scan around'),
    fit(e, 'pilot') && !e.flown && !atLander && btn('lander', 'Bring the lander here', 'ghost', ground?.rough !== 'L'),
  ].filter(Boolean).join('');
  const main = driving ? big('stop', 'Stop') : e.site ? '' : atLander ? big('end', 'Bring the crew aboard')
    : e.ship ? `${homeButton(askHome)}${big('alone:on', 'Let them work by themselves', 'ghost')}`
    : `${homeButton(askHome)}${big('recall', confirm ? (carried && !atCamp ? 'Lose what they carry?' : 'Really lift off?') : `Emergency lift-off, ${PLANET_RULES.rover.repairFee} cr`, confirm ? 'danger' : 'ghost')}`;
  const done = goal && (e.done ?? 0) >= goal.need;
  return `<div class="vw-card co-trip" data-testid="crew-trip"><div class="vw-card-head">${facesHtml(e)}${hullText(e)}</div>
    ${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
    <div class="vw-bar-track"><div class="vw-bar-fill ${back > e.power ? 'fill-red' : 'fill-teal'}" style="width:${(100 * e.power) / e.maxPower}%"></div></div>
    <p class="co-note ${back > e.power ? 'text-danger' : ''}">Power ${e.power} of ${e.maxPower}. The way back takes ${back}.</p>
    ${actions ? `<div class="vw-btn-row">${actions}</div>` : ''}
    ${main}
    ${goal ? `<p class="co-note ${done ? 'text-success' : ''}">${escapeHtml(goal.name)}: ${e.done ?? 0} of ${goal.need}${done ? ', done' : ''}.</p>` : ''}
    <p class="co-note">Carrying ${volume.toFixed(0)} of ${e.capacity} m³${carried ? `: ${carried}` : ''}.</p>
    ${safe ? `<p class="co-note text-success">Safe in the camp: ${safe}.</p>` : ''}
    ${atCamp && !e.site ? '<p class="co-note">They can wait here if you fly off.</p>' : ''}</div>`;
}

/** The place a crew stands at. Whoever's skill counts is named, with the odds and what could happen. */
export function crewSiteHtml(v: SurfaceView, e: Expedition): string {
  const site = e.site!;
  const place = CREW_PLACES[site] ?? SITES[site];
  const unit = e.under ? 'air' : 'power';
  const have = e.under ? e.under.air : e.power;
  const row = (at: number, label: string, cost: number, detail: string) =>
    `<button type="button" class="vw-choice" data-pl="site:${at}" ${have < cost ? 'disabled' : ''}><strong>${escapeHtml(label)}</strong>${cost ? `<span>${cost} ${unit}</span>` : ''}${detail ? `<small>${detail}</small>` : ''}</button>`;
  let rows: string;
  if (site === 'vault') {
    const open = v.features[e.hex]?.used;
    rows = open ? '' : row(0, 'Go in', PLANET_RULES.vault.entryPower, 'A puzzle of doors and guards, as with the rover.');
  } else if (CREW_PLACES[site]?.leads) {
    const under = UNDER_KINDS[CREW_PLACES[site].leads!];
    const open = v.features[e.hex]?.used;
    rows = open ? '' : row(0, 'Go down', CREW.entryPower, `${escapeHtml(under?.text ?? '')} The rover waits outside.`);
  } else {
    const plain = SITES[site]?.choices ?? [];
    rows = plain.map((c, i) => row(i, c.label, c.power, '')).join('') + crewChoices(site).map((c, i) => {
      const odds = crewOdds(e, c);
      const who = fit(e, c.role);
      const risk = crewRisk(e, c);
      const detail = [
        odds < 100 && `${odds}% it goes well`,
        c.role && (who ? `<span class="text-success">${escapeHtml(firstName(who))} knows how</span>` : `Better with ${/^[aeiou]/i.test(roleName(c.role)) ? 'an' : 'a'} ${roleName(c.role).toLowerCase()}`),
        risk && `<span class="text-danger">${risk}% somebody is hurt</span>`,
      ].filter(Boolean).join('<br>');
      return row(plain.length + i, c.label, crewChoiceCost(e, c), detail);
    }).join('');
  }
  const says = fit(e, crewChoices(site).find((c) => c.role && fit(e, c.role))?.role);
  return `<div class="vw-card vw-planet-site" data-testid="crew-site">${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}<div class="vw-card-title">${escapeHtml(place?.name ?? (site === 'vault' ? 'Precursor vault' : site))}</div>
    <p class="vw-muted-note">${escapeHtml(place?.text ?? 'Rooms behind dead doors, and something still moving inside.')}${v.features[e.hex]?.used && !e.under ? ' Someone has emptied it.' : ''}</p>
    ${says ? `<div class="vw-crew-says">${faceSvg(says, 30)}<em>“${escapeHtml(CREW_ROLES[says.role]?.says ?? '')}”</em></div>` : ''}
    <div class="vw-choices">${rows}${row(-1, 'Leave it', 0, '')}</div></div>`;
}

/** Underground: what is left to breathe, and what the marks on the map mean. */
export function caveHtml(e: Expedition, u: CaveView, walking: boolean): string {
  const kind = UNDER_KINDS[u.kind];
  const short = u.wayOut >= u.air;
  const near = hexNeighbors(u.hex, u.width, u.height, false);
  const engineer = fit(e, 'engineer');
  const guard = fit(e, 'guard');
  const main = walking ? big('stop', 'Stop') : u.level > 0 || u.tiles[u.hex] !== 'E' ? big('wayup', u.level ? 'Walk to the way up' : 'Walk out', short ? 'primary' : 'ghost') : '';
  const actions = walking ? '' : [
    ...near.filter((h) => u.creatures.includes(h)).map((h) => {
      const cost = guard ? Math.floor(CAVE.driveOff / 2) : CAVE.driveOff;
      return btn(`cave:${h}`, `Drive it off, ${cost} air`, 'danger');
    }),
    ...near.filter((h) => u.tiles[h] === 'D').map((h) => (u.cells ? btn(`cave:${h}`, 'Open the door, 1 cell', 'amber') : engineer ? btn(`cave:${h}`, `Force the door, ${CAVE.forceDoor} air`, 'amber', u.air < CAVE.forceDoor) : '')),
    u.creatures.length > 0 && itemBtn(e, 'flares', 'Flare', 'amber'),
    itemBtn(e, 'scanner', 'Scan this level'),
    e.crew?.some((m) => m.hurt) && itemBtn(e, 'medkit', 'Treat the injured'),
  ].filter(Boolean).join('');
  const has = (c: string) => u.tiles.includes(c);
  const carried = goodsText(e.haul);
  const marks = [
    has('f') && '<b class="text-amber">!</b> something to look at', has('a') && `<b class="text-teal">+</b> ${CAVE.airPocket} air`, has('~') && `striped: ${escapeHtml((kind?.slowName ?? '').toLowerCase())}, ${CAVE.slowCost} air`,
    has('c') && '<b class="text-teal">●</b> power cell', has('D') && '<b class="text-danger">▮</b> door', has('>') && '<b>▼</b> further down', has('E') && '<b class="text-success">▲</b> the way up', has('X') && '<b class="text-amber">◆</b> the core',
    u.creatures.length > 0 && `<b class="text-danger">✱</b> ${escapeHtml((kind?.creature ?? '').toLowerCase())}: takes ${CAVE.strike} air if it is next to you`,
  ].filter(Boolean).map((m) => `<li>${m}</li>`).join('');
  return `<div class="vw-card co-trip" data-testid="crew-cave"><div class="vw-card-head"><div class="vw-card-title">${escapeHtml(kind?.name ?? '')}, level ${u.level + 1} of ${u.levels}</div>${u.cells ? `<span class="co-hull">${u.cells === 1 ? '1 power cell' : `${u.cells} power cells`}</span>` : ''}</div>
    ${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
    <div class="vw-bar-track"><div class="vw-bar-fill ${short ? 'fill-red' : 'fill-teal'}" style="width:${(100 * u.air) / u.maxAir}%"></div></div>
    <p class="co-note ${short ? 'text-danger' : ''}">Air ${u.air} of ${u.maxAir}. The way out takes ${u.wayOut}.</p>
    ${u.creatures.length ? `<p class="co-note ${u.moving ? 'text-danger' : ''}">Watch out for the ${escapeHtml((kind?.creature ?? 'creature').toLowerCase())}. ${u.creatures.length === 1 ? 'It moves' : 'They move'} ${u.moving ? 'after your next step' : 'in two steps'}, and next to you ${u.creatures.length === 1 ? 'it takes' : 'each takes'} ${CAVE.strike} air.</p>` : ''}
    ${actions ? `<div class="vw-btn-row">${actions}</div>` : ''}${main}
    <p class="co-note">${carried ? `Carrying ${carried}. ` : ''}If the air runs out, everyone gets out, but what they carry stays below.</p></div>
    <details class="co-fold" data-keep="marks"><summary class="vw-row"><span class="vw-row-text"><strong>What the marks mean</strong><small>Tap the map to walk there</small></span>${icon('ui_down')}</summary><ul class="co-marks">${marks}</ul></details>
    ${facesHtml(e)}`;
}

/** For a crew whose ship is in another system. */
export function awayHtml(e: Expedition, planet: string, system: string, confirm: boolean): string {
  const safe = goodsText(e.stored);
  return `${facesHtml(e)}<p class="vw-muted-note">Your crew waits on ${escapeHtml(planet)} in ${escapeHtml(system)}. Fly back to go on with the trip. They can wait ${waitText(e)} more, and then a rescue ship brings them home for ${CREW.rescueCredits} cr.</p>
    ${safe ? `<p>In their camp: ${safe}</p>` : ''}
    <button type="button" class="vw-btn vw-btn-big vw-btn-${confirm ? 'danger' : 'ghost'}" id="btn-rescue-crew">${confirm ? 'End the trip now' : `Call a rescue ship (${CREW.rescueCredits} cr)`}</button>`;
}
