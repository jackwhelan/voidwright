import { RESOURCES } from '../sim-core/catalog';
import { ownCargo } from '../sim-core/hauls';
import { formatEta } from '../sim-core/queries';
import { PEOPLE, unreadFrom } from '../sim-core/people';
import { nextRing, ringAt, SKY, skyEvent, skyHere, unshielded } from '../sim-core/sky';
import { starById } from '../sim-core/galaxy';
import type { ChronicleLine, ResourceId, SimCommand, SimStateSnapshot, SkyChange, SkyEvent, SkyRisk } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { icon } from './icons';
import { bindFolds, foldHtml } from './open-row';
import { peopleWrite, portraitHtml } from './people-ui';
import { meterHtml, rowHtml } from './ui-kit';

/** Comets and supernovas: the line in the bar when one is here, the row under Jobs, and the page with what to do. */

/** Opens the page from any screen. A button with `data-open-sky` does the same. */
const OPEN = 'vw-open-sky';

const WHAT = { comet: 'Comet', nova: 'Supernova' } as const;
const personOf = (e: SkyEvent) => PEOPLE.find((p) => p.id === SKY[e.kind].person)!;
const starName = (snap: SimStateSnapshot, id: string) => starById(snap.knownStars, id)?.name ?? 'a far star';

/** "3 days", "5 hours" or "12 min", so that nobody has to work it out. */
export function longTime(sec: number): string {
  const h = sec / 3600;
  if (h >= 48) return `${Math.floor(h / 24)} days`;
  if (h >= 2) return `${Math.floor(h)} hours`;
  return sec > 120 ? `${Math.ceil(sec / 60)} min` : formatEta(sec);
}

/** How far out a stop of the comet is, from 0. */
const reach = (e: SkyEvent, stop = e.stop): number => (e.inward ? (e.path?.length ?? 1) - 1 - stop : stop);
const heart = (e: SkyEvent, stop = e.stop) => SKY.comet.hearts[Math.max(0, Math.min(reach(e, stop), SKY.comet.hearts.length - 1))];
const pieces = (units: number, ore: ResourceId): string => `${units} ${RESOURCES[ore].name}`;

/** How safe a stop is, as the comet may show up anywhere. */
function whereHtml(snap: SimStateSnapshot, id: string): string {
  const star = starById(snap.knownStars, id);
  return !star ? '' : star.hazardLevel ? `<em class="vw-sky-where is-deep">Deep space, hazard ${star.hazardLevel}</em>` : '<em class="vw-sky-where">Safe space</em>';
}

/** What the person who watches the sky says about it now. */
function words(snap: SimStateSnapshot, e: SkyEvent): string {
  const star = escapeHtml(starName(snap, e.systemId));
  switch (e.phase) {
    case 'shell':
      return e.back
        ? `${escapeHtml(e.name)} is back. She left us whole last time, and I said some things. Let's see what is inside her.`
        : `${escapeHtml(e.name)} is older than all of us, and she won't stay. Under that ice is ore you can't buy anywhere. I asked at the exchange. They sold me a bucket.`;
    case 'heart':
      return `She is open! Take your share from the heart while it lasts. The ice she leaves in ${star} is for whoever comes after us. I never got a thank you from them either.`;
    case 'swell':
      return `${star} is dying, pilot. People live beside it, and Tully wants them out. I have waited all my life to measure this, and packed a sandwich. You can help either of us.`;
    default:
      if (e.left === 'saved') return `It is done. Where ${star} was, there is a nebula now. Its people live in ${escapeHtml(e.colony ?? 'a new home nearby')}. They asked for a place with a quieter star.`;
      if (e.left === 'seen') return `It is done. ${star} fell in on itself. My numbers were right, and there is a black hole to prove it. I had hoped to be wrong, a little.`;
      return `${star} is gone. What a light. I wish somebody had been there. I had sandwiches for two.`;
  }
}

/** The line under its name, such as "Passing Vela, for 20 hours more". */
function nowText(snap: SimStateSnapshot, e: SkyEvent): string {
  const star = escapeHtml(starName(snap, e.systemId));
  const t = longTime(e.nextSec);
  return { shell: `Passes ${star} for ${t} more`, heart: `Open in ${star} for ${t} more`, swell: `${star} bursts in ${t}`, light: `The light fades in ${t}` }[e.phase];
}

const isNew = (snap: SimStateSnapshot): boolean => Boolean(skyEvent(snap) && !skyEvent(snap)!.seen && peopleWrite());

/** For the Jobs tab of a station. */
export function skyJobsHtml(snap: SimStateSnapshot): string {
  const e = skyEvent(snap);
  if (!e) return '';
  const row = `<button type="button" class="vw-row ${isNew(snap) ? 'is-warn' : ''}" data-open-sky>${portraitHtml(personOf(e))}<span class="vw-row-text"><strong>${WHAT[e.kind]} ${escapeHtml(e.name)}</strong><small>${nowText(snap, e)}</small></span>${isNew(snap) ? '<em class="vw-new-dot" aria-label="New"></em>' : ''}${icon('ui_next')}</button>`;
  return `<div class="vw-group" data-testid="sky-jobs"><div class="vw-group-head"><h3>In the sky</h3></div><div class="vw-rows">${row}</div></div>`;
}

/** The same for the menu of the flight screen, with the history once nothing is going on. */
export function skyMenuHtml(snap: SimStateSnapshot): string {
  const e = skyEvent(snap);
  if (!e && !snap.sky?.chronicle.length) return '';
  return rowHtml({ icon: 'ui_comet', title: 'In the sky', sub: e ? `${WHAT[e.kind]}: ${nowText(snap, e)}` : 'What happened in the galaxy', tone: isNew(snap) ? 'warn' : '', attrs: 'data-open-sky' });
}

export type SkyStep = { do: 'page' } | { do: 'fly'; x: number; y: number } | { do: 'mine'; id: string } | { do: 'send'; cmd: SimCommand };

const close = (snap: SimStateSnapshot, e: SkyEvent, share = 1) => Math.hypot(e.x - snap.player.x, e.y - snap.player.y) <= SKY.useRange * share;

/** The nearest piece of the comet's ice. */
const iceNear = (snap: SimStateSnapshot) =>
  snap.activeSystem.asteroids
    .filter((a) => a.id.startsWith('comet-'))
    .sort((a, b) => Math.hypot(a.x - snap.player.x, a.y - snap.player.y) - Math.hypot(b.x - snap.player.x, b.y - snap.player.y))[0];

/** The next step to measure the star, which one button does after another. */
function probeStep(snap: SimStateSnapshot, e: SkyEvent): { text: string; action: string; step: SkyStep | null } | null {
  if (e.probing > 0) return { text: `Stay in the ring. The probe is out in ${e.probing} s.`, action: '', step: null };
  const at = ringAt(snap.activeSystem.star, snap.player.x, snap.player.y);
  const next = nextRing(snap, e);
  if (!next) return null;
  if (at >= 0 && !e.probes.includes(at)) return { text: `You are in the ${SKY.nova.rings[at].name.toLowerCase()} ring.`, action: 'Set out probe', step: { do: 'send', cmd: { type: 'PLACE_PROBE' } } };
  const ring = SKY.nova.rings[next.ring];
  return { text: `${3 - e.probes.length} of 3 probes left.`, action: `Fly to ${ring.name.toLowerCase()} ring`, step: { do: 'fly', x: next.x, y: next.y } };
}

const flee = (e: SkyEvent) => ({ text: `The star bursts in ${e.nextSec} s. Jump away!`, action: '', step: null, danger: true });

/** A line about the event while the pilot is where it is, and the button beside it. */
export function skyBar(snap: SimStateSnapshot): { text: string; action: string; step: SkyStep | null; danger: boolean } | null {
  const e = skyHere(snap);
  const p = snap.player;
  if (p.dockedStationId) return null;
  const page: SkyStep = { do: 'page' };
  if (e?.phase === 'swell' && e.nextSec <= SKY.nova.warnSec) return flee(e);
  const risks = unshielded(snap);
  if (risks.length) {
    const near = risks.filter((r) => r.starId === risks[0].starId);
    return { text: `A star ${near[0].cause === 'star' ? 'bursts' : 'is born'} in ${longTime(near[0].inSec)}, near ${near.length > 1 ? `${near.length} of your places` : near[0].name}.`, action: 'Shield', step: page, danger: false };
  }
  if (!e) return null;
  if (e.kind === 'comet') {
    const ice = iceNear(snap);
    const text = e.phase === 'shell' ? `Comet ${e.name} · ${Math.floor(e.done * 100)}% cracked.` : `Comet ${e.name} is open · ${e.paid ? 'you have your share' : `your part ${share(e)}%`}.`;
    if (e.paid) return { text, action: 'Details', step: page, danger: false };
    if (Math.hypot(e.x - p.x, e.y - p.y) > 480) return { text, action: 'Fly there', step: { do: 'fly', x: e.x + 130, y: e.y + 20 }, danger: false };
    if (ice && p.order.type !== 'MINE') return { text: `${text} Mine its ice or shoot it.`, action: 'Mine ice', step: { do: 'mine', id: ice.id }, danger: false };
    return { text, action: 'Details', step: page, danger: false };
  }
  if (e.phase !== 'swell') return null;
  const text = `The star bursts in ${longTime(e.nextSec)}.`;
  const begun = e.probes.length > 0 || e.probing > 0;
  const probe = probeStep(snap, e);
  if (begun && probe) return { ...probe, danger: false };
  return { text: `${text} ${e.people > 0 ? `${e.people} people wait.` : ''}`, action: 'What to do', step: page, danger: false };
}

const share = (e: SkyEvent): number => Math.min(100, Math.floor((e.part / SKY.fullPart) * 100));

/** Half a part earns half. What can't be halved goes by the piece, as in paySkyLocked. */
function partHtml(e: SkyEvent): string {
  const cr = (n: number) => `${n.toLocaleString('en')} cr`;
  const { ore, units } = heart(e);
  const comet = e.kind === 'comet';
  const half = Math.floor(units / 2);
  const data = comet ? SKY.comet.data : SKY.nova.data;
  const first = `${cr(SKY.credits / 2)}${comet && half ? `, ${pieces(half, ore)}` : ''} and ${data} Precursor Data`;
  const rest = `${cr(SKY.credits / 2)} ${comet ? `and ${pieces(units - half, ore)}` : 'and the place of a very rare ore'}`;
  const row = (done: boolean, name: string, text: string) => `<li class="${done ? 'is-done' : ''}">${done ? icon('ui_check') : ''}<b>${name}</b> ${text}</li>`;
  return `<div class="vw-sky-part ${e.paid ? 'is-done' : ''}"><div class="vw-give"><strong>Your part</strong><span>${e.paid ? 'Done' : `${share(e)}%`}</span></div>${meterHtml(e.part, SKY.fullPart, e.paid ? 'good' : '')}
    <ul class="vw-sky-pay">${row(e.half, 'Half:', first)}${row(e.paid, 'Full:', `${rest} more`)}</ul>${comet && e.phase === 'shell' ? '<small>You get it when the comet breaks.</small>' : ''}</div>`;
}

const step = (on: string, text: string, sub: string) => `<li>${icon(on)}<span><strong>${text}</strong><small>${sub}</small></span></li>`;

function cometHtml(snap: SimStateSnapshot, e: SkyEvent): string {
  const stops = (e.path ?? [])
    .map((id, i) => `<li class="${i < e.stop ? 'is-past' : i === e.stop ? 'is-now' : ''}"><i></i><span>${escapeHtml(starName(snap, id))}<small>${i < e.stop ? 'Passed' : `${pieces(heart(e, i).units, heart(e, i).ore)}${whereHtml(snap, id)}`}</small></span></li>`)
    .join('');
  const crew = e.pilots > 1 ? `${e.pilots} pilots are at it. ` : '';
  return `
    ${e.phase === 'shell' ? `<div class="vw-sky-part"><div class="vw-give"><strong>The shell</strong><span>${Math.floor(e.done * 100)}% cracked</span></div>${meterHtml(e.done, 1, 'warn')}<small>${crew}${snap.multiplayer ? `It takes about ${e.need} minutes of work, for everybody together.` : `It takes about ${e.need} minutes of work.`} Nothing you do is lost when it moves on.</small></div>` : ''}
    ${partHtml(e)}
    ${e.paid && e.phase === 'heart' ? '' : `<h3 class="vw-sub-head">${e.phase === 'shell' ? 'How to open it' : 'How to do your part'}</h3>
    <ul class="vw-sky-steps">
      ${step('deuterium', 'Mine the ice around it', 'You keep what you mine. By hand it goes faster')}
      ${step('autocannon-1', 'Or shoot the comet', 'Tap Combat, and aim at it')}
      ${reach(e) + 1 >= SKY.comet.hive.fromStop ? step('ui_shield', 'Drive off the Hive', 'It wants the comet too, this far out') : ''}
    </ul>`}
    ${e.phase === 'shell' ? `<h3 class="vw-sub-head">Where to open it</h3><p class="vw-muted-note">${e.inward ? 'It comes in from deep space.' : 'It flies out into deep space.'} The further out, the rarer its heart, and the Hive comes to the ${SKY.comet.hearts.length + 1 - SKY.comet.hive.fromStop} far stops. Where it breaks, the system keeps a field of ice for good.</p><ol class="vw-sky-path">${stops}</ol>` : ''}`;
}

/** What the pilot carries that the settlers can use, the best first. */
const useful = (snap: SimStateSnapshot): ResourceId[] => {
  const own = ownCargo(snap);
  return (Object.keys(SKY.nova.supplies) as ResourceId[]).filter((id) => own(id) > 0).sort((a, b) => own(b) * SKY.nova.supplies[b]! - own(a) * SKY.nova.supplies[a]!);
};

const FATE = { outpost: 'is destroyed', colony: 'is lost to you', station: 'is badly damaged' } as const;

/** "Vela bursts" or "the black hole at Vela becomes a star". Plain text. */
const comes = (snap: SimStateSnapshot, r: SkyRisk): string =>
  r.cause === 'star' ? `${starName(snap, r.starId)} bursts` : `the ${r.cause === 'nebula' ? 'nebula' : 'black hole'} at ${starName(snap, r.starId)} becomes a star`;

/** The pilot's own places near each such star, with the price of their shields. */
function riskHtml(snap: SimStateSnapshot): string {
  const all = snap.sky?.atRisk ?? [];
  return [...new Set(all.map((r) => r.starId))].map((id) => starRiskHtml(snap, all.filter((r) => r.starId === id))).join('');
}

function starRiskHtml(snap: SimStateSnapshot, at: SkyRisk[]): string {
  const open = at.filter((r) => !r.shielded);
  const safe = at.filter((r) => r.shielded);
  const when = escapeHtml(comes(snap, at[0]));
  const held = safe.length ? `<p>${icon('ui_shield')} ${safe.map((r) => escapeHtml(r.name)).join(', ')} ${safe.length > 1 ? 'are' : 'is'} shielded.</p>` : '';
  if (!open.length) return `<div class="vw-callout is-good" data-testid="sky-shielded"><strong>Your places will stand when ${when}</strong>${held}</div>`;
  const { credits } = snap.player;
  const button = (ids: string[], cost: number, text: string, main: boolean) =>
    `<button type="button" class="vw-btn ${main ? 'vw-btn-primary' : 'vw-btn-accent'}" data-sky="shield" data-star="${at[0].starId}" data-ids="${ids.join(' ')}" data-cost="${cost}" ${credits < cost ? 'disabled' : ''}>${text}, ${cost.toLocaleString('en')} cr</button>`;
  const all = open.reduce((sum, r) => sum + r.cost, 0);
  const least = Math.min(...open.map((r) => r.cost));
  return `<div class="vw-callout is-bad" data-testid="sky-risk"><strong>${open.length > 1 ? `${open.length} of your places are` : 'A place of yours is'} too close</strong>
    <p>In ${longTime(at[0].inSec)}, ${when}. Without a shield:</p>
    <ul class="vw-sky-risks">${open.map((r) => `<li><span><b>${escapeHtml(r.name)}</b> ${FATE[r.kind]}</span>${open.length > 1 ? button([r.id], r.cost, 'Shield', false) : ''}</li>`).join('')}</ul>
    <div class="vw-callout-actions">${button(open.map((r) => r.id), all, open.length > 1 ? 'Shield all' : 'Shield it', true)}</div>
    <small>${credits < least ? `You have ${Math.floor(credits).toLocaleString('en')} cr. There is time to earn the rest.` : 'You can do this from anywhere.'}</small>${held}</div>`;
}

function novaHtml(snap: SimStateSnapshot, e: SkyEvent): string {
  const here = skyHere(snap) && !snap.player.dockedStationId && !snap.player.jumpTransit;
  if (e.phase === 'light') return e.left === 'quiet' ? '' : partHtml(e);
  const most = Math.max(e.saved, e.measured, SKY.fullPart);
  const aboard = snap.player.settlers ?? 0;
  const near = here && close(snap, e);
  const full = e.helped >= SKY.fullPart;
  const room = Math.floor((snap.stats.cargoCapacity - snap.cargoUsed + 1e-9) / SKY.nova.personVolume);
  const probe = here ? probeStep(snap, e) : null;
  const give = useful(snap)[0];
  const act = (on: string, attrs: string, off: boolean) => `<button type="button" class="vw-btn vw-btn-accent" ${attrs} ${off ? 'disabled' : ''}>${on}</button>`;
  const people = !here
    ? ''
    : full
      ? '<p class="vw-muted-note">You have done all you can for them.</p>'
      : !near
        ? act('Fly to the camp', 'data-sky="camp"', false)
        : `${act(e.people <= 0 ? 'The camp is empty' : room < 1 ? `Make ${SKY.nova.personVolume} m³ of room first` : 'Take people aboard', 'data-sky="take"', e.people <= 0 || room < 1)}${give ? act(`Give ${RESOURCES[give].name}`, `data-sky="give" data-good="${give}"`, false) : ''}`;
  return `
    <p class="vw-muted-note">${snap.multiplayer ? 'What more pilots help with' : 'What you do more of'} decides what is left of the star.</p>
    <section class="vw-sky-side is-people">
      <div class="vw-give"><strong>Save the people</strong><span>${Math.round(e.saved)}</span></div>${meterHtml(e.saved, most, 'good')}
      <small>Leaves a nebula, and a new colony with the helpers' names.</small>
      <p>${e.people > 0 ? `${e.people} people wait at a camp in the system. Each needs ${SKY.nova.personVolume} m³ in your hold. Dock at any station outside to let them off.` : 'Everybody at the camp has been taken aboard.'} They can also use food, ice, ore and medicine.</p>
      ${aboard ? `<p class="vw-sky-aboard">${icon('ui_people')}${aboard} aboard. Dock somewhere safe.</p>` : ''}
      <div class="vw-action-row">${people}</div>
    </section>
    <section class="vw-sky-side is-star">
      <div class="vw-give"><strong>Measure the star</strong><span>${Math.round(e.measured)}</span></div>${meterHtml(e.measured, most, 'warn')}
      <small>Leaves a black hole that flings ships 150 LY.</small>
      <p>Set out a probe in each of three rings around the star. Stay ${SKY.nova.probeSec} seconds in each. The close one burns your ship, so be quick.</p>
      <div class="vw-action-row">${e.probes.length >= SKY.nova.rings.length ? '<p class="vw-muted-note">All your probes are out.</p>' : probe?.step ? act(probe.action, 'data-sky="probe"', false) : probe ? `<p class="vw-muted-note">${probe.text}</p>` : ''}</div>
    </section>
    ${partHtml(e)}
    <p class="vw-muted-note">Places within ${SKY.nova.blast.reachLY} light years need shields, or they are lost. Ships still at the star when it bursts are thrown clear, with a damaged hull.</p>`;
}

/** Whether the ship can stand the place, as the far ones need a better shield. */
function hazardHtml(snap: SimStateSnapshot, e: SkyEvent): string {
  const star = starById(snap.knownStars, e.systemId);
  const made = Math.floor(snap.stats.hazardRating);
  if (!star || e.phase === 'light' || star.hazardLevel <= made) return '';
  return `<p class="vw-sky-hazard">${icon('ui_shield')}<span>Hazard ${star.hazardLevel} there, and your ship is made for ${made}. Fit a better shield before you go.</span></p>`;
}

const ENDS: Record<ChronicleLine['end'], (l: ChronicleLine, star: string) => string> = {
  broken: (_, star) => `Broken open in ${star}, which has a field of ice since`,
  away: () => 'Left whole, as nobody opened it in time',
  saved: (l, star) => `${star} burst, and left a nebula. Its people founded ${l.colony ? escapeHtml(l.colony) : 'a colony'}`,
  seen: (_, star) => `${star} burst, and left a black hole`,
  quiet: (_, star) => `${star} burst, with nobody there`,
  gathered: (_, star) => `Gathered into a star. ${star} shines again`,
  faded: (_, star) => `Faded. ${star} shines again`,
};

export function chronicleHtml(snap: SimStateSnapshot): string {
  return (snap.sky?.chronicle ?? [])
    .map((l) => {
      const more = l.pilots - (l.by?.length ?? 0);
      const by = l.by?.length && snap.multiplayer ? `<small>With ${l.by.map(escapeHtml).join(', ')}${more > 0 ? ` and ${more} more` : ''}</small>` : '';
      const on = new Date(l.atMs).toLocaleDateString(undefined, { day: 'numeric', month: 'long', year: 'numeric' });
      return `<li><span class="vw-mono-dim">${on}</span><strong>${l.end === 'gathered' ? 'The' : l.end === 'faded' ? 'Black hole' : WHAT[l.kind]} ${escapeHtml(l.name)}</strong><span>${ENDS[l.end](l, escapeHtml(starName(snap, l.systemId)))}.</span>${by}</li>`;
    })
    .join('');
}

const DAY = 86400;
const untilTurn = (c: SkyChange): number => Math.max(0, (c.untilMs! - Date.now()) / 1000);
const turnText = (c: SkyChange): string => {
  const sec = untilTurn(c);
  return `${c.kind === 'nebula' ? 'Gathers into a star' : 'Fades, and is a star again,'} in ${sec > 60 * DAY ? `about ${Math.round(sec / (30.4 * DAY))} months` : longTime(sec)}`;
};

/** The nebulae and black holes that events left, and how long each has. */
function remnantsHtml(snap: SimStateSnapshot): string {
  const all = (snap.sky?.changes ?? []).filter((c) => c.untilMs).sort((a, b) => a.untilMs! - b.untilMs!);
  if (!all.length) return '';
  return `<h3 class="vw-sub-head">What stars left</h3><p class="vw-muted-note">They become stars again. If you have built something within ${SKY.nova.blast.reachLY} light years, you have a week to shield it.</p>
    <ul class="vw-chronicle">${all.map((c) => `<li><strong>${c.kind === 'nebula' ? 'The' : 'Black hole'} ${escapeHtml(c.name)}</strong><span>${turnText(c)}.</span></li>`).join('')}</ul>`;
}

export function skyPageHtml(snap: SimStateSnapshot): string {
  const e = skyEvent(snap);
  const past = chronicleHtml(snap);
  const history = remnantsHtml(snap) + (past ? (e ? foldHtml('sky-past', 'The chronicle', `<ul class="vw-chronicle">${past}</ul>`) : `<h3 class="vw-sub-head">The chronicle</h3><ul class="vw-chronicle">${past}</ul>`) : '');
  if (!e) return `${riskHtml(snap) || '<p class="vw-muted-note">All is quiet. Somebody will tell you when a comet comes, or when a star is about to burst.</p>'}${history}`;
  const who = personOf(e);
  const here = skyHere(snap);
  return `
    <div class="vw-sky-head">${portraitHtml(who)}<div><p>${words(snap, e)}</p><small>${who.name}</small></div></div>
    <div class="vw-callout ${e.nextSec < 24 * 3600 && e.phase !== 'light' ? 'is-warn' : ''}"><strong>${nowText(snap, e)}</strong>${e.kind === 'comet' ? whereHtml(snap, e.systemId) : ''}${here || e.phase === 'light' ? '' : '<div class="vw-callout-actions"><button type="button" class="vw-btn vw-btn-primary" data-sky="map">Show on map</button></div>'}</div>
    ${riskHtml(snap)}
    ${hazardHtml(snap, e)}
    ${e.kind === 'comet' ? cometHtml(snap, e) : novaHtml(snap, e)}
    ${history}`;
}

/** What a system is known for since an event, or null. */
export function skyNote(snap: SimStateSnapshot, systemId: string): { label: string; text: string; color: string } | null {
  const e = skyEvent(snap);
  if (e?.systemId === systemId && e.phase !== 'light') return { label: e.kind === 'comet' ? `Comet ${e.name}` : 'Supernova', color: SKY_COLORS[e.kind], text: nowText(snap, e) + '.' };
  const left = snap.sky?.changes.slice().reverse().find((c) => c.systemId === systemId && (c.untilMs || c.kind === 'new_star'));
  if (left?.untilMs && untilTurn(left) < 60 * DAY) return { label: left.kind === 'nebula' ? `The ${left.name}` : 'Black hole', color: SKY_COLORS.nova, text: `${turnText(left)}.` };
  const ice = iceField(snap, systemId);
  if (!ice && left?.kind === 'new_star') return { label: 'A star again', color: SKY_COLORS.nova, text: left.was === 'nebula' ? `It gathered from the ${escapeHtml(left.name)}.` : 'There was a black hole here.' };
  return ice ? { label: 'Comet ice', color: SKY_COLORS.comet, text: `${ice.name} broke open here. More Deuterium and Helion-3.` } : null;
}

export const SKY_COLORS = { comet: '#a8e6ff', nova: '#ff9f6b' } as const;
export const iceField = (snap: SimStateSnapshot, systemId: string): SkyChange | undefined => snap.sky?.changes.find((c) => c.kind === 'ice' && c.systemId === systemId);

/** The face on the flight screen while the news is unread, and the page. */
export class Sky {
  isOpen = false;
  private last = '';
  private lastFace = '';
  private snap: SimStateSnapshot | null = null;

  constructor(
    private readonly dispatch: (cmd: SimCommand) => void,
    private readonly opened: () => void,
    private readonly go: (step: SkyStep | { do: 'map'; systemId: string }) => void,
  ) {
    window.addEventListener(OPEN, () => this.open());
    document.addEventListener('click', (e) => {
      if ((e.target as Element | null)?.closest?.('[data-open-sky]')) this.open();
    });
    document.getElementById('btn-sky')?.addEventListener('click', () => this.open());
    document.getElementById('btn-close-sky')?.addEventListener('click', () => this.close());
    document.getElementById('sky-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.close();
    });
    document.getElementById('sky-body')?.addEventListener('click', (e) => this.onPage(e.target as Element));
  }

  open(): void {
    if (!this.isOpen) this.opened();
    this.isOpen = true;
    this.last = '';
    document.getElementById('sky-modal')?.classList.remove('hidden');
    this.draw();
    document.getElementById('sky-body')!.scrollTop = 0;
  }

  close(): void {
    this.isOpen = false;
    document.getElementById('sky-modal')?.classList.add('hidden');
  }

  /** Call on every redraw. A message from a person comes first, as both use the same place. */
  update(snap: SimStateSnapshot, show: boolean): void {
    this.snap = snap;
    const e = skyEvent(snap);
    const face = document.getElementById('btn-sky');
    const html = e && show && isNew(snap) && !unreadFrom(snap).length ? `${portraitHtml(personOf(e))}<em class="vw-new-dot"></em>` : '';
    if (face && html !== this.lastFace) {
      this.lastFace = html;
      face.innerHTML = html;
      face.setAttribute('aria-label', html && e ? `News of a ${WHAT[e.kind].toLowerCase()}` : '');
      face.classList.toggle('hidden', !html);
    }
    if (this.isOpen) this.draw();
  }

  private draw(): void {
    const body = document.getElementById('sky-body');
    const { snap } = this;
    if (!body || !snap) return;
    const e = skyEvent(snap);
    if (e && !e.seen) this.dispatch({ type: 'READ_SKY' });
    const html = skyPageHtml(snap);
    if (html === this.last || body.querySelector(':active')) return;
    this.last = html;
    document.getElementById('sky-title')!.textContent = e ? `${WHAT[e.kind]} ${e.name}` : 'In the sky';
    body.innerHTML = html;
    bindFolds(body);
  }

  private onPage(at: Element): void {
    const b = at.closest<HTMLButtonElement>('[data-sky]');
    const { snap } = this;
    const e = snap && skyEvent(snap);
    if (!b || !snap) return;
    if (b.dataset.sky === 'shield') return this.dispatch({ type: 'SHIELD_PLACES', starId: b.dataset.star!, ids: b.dataset.ids!.split(' '), most: Number(b.dataset.cost) });
    if (!e) return; // the rest is about what goes on now
    if (b.dataset.sky === 'take') return this.dispatch({ type: 'TAKE_SETTLERS' });
    if (b.dataset.sky === 'give') return this.dispatch({ type: 'GIVE_SUPPLIES', resourceId: b.dataset.good as ResourceId });
    this.close();
    if (b.dataset.sky === 'map') this.go({ do: 'map', systemId: e.systemId });
    if (b.dataset.sky === 'camp') this.go({ do: 'fly', x: e.x + 90, y: e.y + 20 });
    const next = b.dataset.sky === 'probe' && probeStep(snap, e)?.step;
    if (next) this.go(next);
  }
}
