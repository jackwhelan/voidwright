import { RESOURCES } from '../sim-core/catalog';
import { ENCOUNTERS } from '../sim-core/encounters';
import { formatEta, sharedStations } from '../sim-core/queries';
import { researchBonus } from '../sim-core/research';
import { strongholdLevel } from './strongholds-ui';
import type { HoldingDefence, Raid, RaidReport, ResourceId, SimStateSnapshot, Stronghold } from '../sim-core/types';
import { icon } from './icons';
import { calloutHtml, rowHtml } from './ui-kit';

type Escape = (raw: string) => string;

/** What a warning leaves room for is minutes. The last ones are counted in seconds. */
const until = (sec: number) => (sec > 120 ? `${Math.ceil(sec / 60)} min` : formatEta(sec));
const plural = (n: number, one: string) => `${n} ${n === 1 ? one : `${one}s`}`;
const hours = (min: number) => (min < 60 ? `${min} min` : plural(Math.round(min / 60), 'hour'));
export const daysOr = (min: number) => (min < 36 * 60 ? hours(min) : plural(Math.round(min / 1440), 'day'));

const priceText = (credits: number, own: number) => [credits || !own ? `${credits.toLocaleString()} cr` : '', own ? `${plural(own, 'part')} of yours` : ''].filter(Boolean).join(' and ');

export const raidSafe = (r: Raid) => r.points >= r.need;

/** What a raid means for the player as things stand. */
export function raidStakes(r: Raid): string {
  if (r.free) return 'This first raid takes nothing.';
  if (raidSafe(r)) return `Defence ${r.points} of ${r.need}: ${r.mine ? 'your holding is safe' : 'it holds'}.`;
  if (!r.mine) return `Defence ${r.points} of ${r.need}.`;
  return `Defence ${r.points} of ${r.need}. ${r.oreAtRisk ? `You would lose ${r.oreAtRisk.toLocaleString()} ore, and it works` : 'It would work'} ${r.slower}% slower.`;
}

/** The raid to show in the bar: one that is here, then the player's own, then one they are called to. */
export function raidToShow(snap: SimStateSnapshot, hidden: Set<string>): Raid | undefined {
  const all = (snap.raids?.raids ?? []).filter((r) => (r.arrived && r.systemId === snap.currentSystemId) || (!hidden.has(r.id) && (!raidSafe(r) || r.free)));
  return all.find((r) => r.systemId === snap.currentSystemId && r.arrived) ?? all.find((r) => r.mine) ?? all.find((r) => r.systemId === snap.currentSystemId) ?? all[0];
}

export function raidText(r: Raid, here: boolean, away: string, docked = false): string {
  const what = r.mine ? r.name : `${r.owner}'s ${r.name}`;
  if (r.arrived) {
    const share = !here ? '' : docked ? ' Undock to fight them.' : r.damageDone >= r.damageNeed ? ' Your reward is secured if every wave falls.' : ` Destroy every wave for ${r.credits.toLocaleString()} cr.`;
    const down = here && r.down ? ` ${r.down} of ${r.turrets} turrets and shields are down until it is over.` : '';
    return `Raid on ${what}${away} · ${r.wave ? `wave ${r.wave} of ${r.waves}` : 'they are here'} · defence ${r.points} of ${r.need}.${r.oreAtRisk && r.mine ? ` ${r.oreAtRisk.toLocaleString()} ore at stake.` : ''}${down}${share}`;
  }
  return `Drones raid ${what} in ${until(r.secLeft)}${away}. ${raidStakes(r)}${r.mine ? '' : ' Help to fight them off.'}`;
}

/** Where a raided place is in the system on screen. */
export function raidPlace(snap: SimStateSnapshot, r: Raid): { x: number; y: number } | null {
  const pl = snap.activeSystem.planets.find((p) => p.id === r.placeId);
  if (pl) return { x: Math.cos(pl.orbitAngle) * pl.orbitRadius, y: Math.sin(pl.orbitAngle) * pl.orbitRadius };
  return [...snap.structures, ...sharedStations(snap)].find((s) => s.id === r.placeId && s.systemId === snap.currentSystemId) ?? null;
}

const raidedOf = (snap: SimStateSnapshot, id: string) => (snap.outposts.find((o) => o.id === id) ?? snap.structures.find((s) => s.id === id))?.raided;

/** What repairing a raided holding at once takes, or null if it cannot be done. */
export function repairPrice(snap: SimStateSnapshot, id: string): { text: string; affordable: boolean } | null {
  const d = snap.raids?.holdings[id];
  if (!d?.parts) return null;
  const parts = d.parts - (d.boughtParts ?? 0);
  const credits = d.credits ?? 0;
  return { text: priceText(credits, parts), affordable: snap.player.credits >= credits };
}

function repairButton(snap: SimStateSnapshot, id: string, escape: Escape): string {
  const price = repairPrice(snap, id);
  return price ? `<button type="button" class="vw-btn vw-btn-amber" data-emp-mend="${escape(id)}" ${price.affordable ? '' : 'disabled'}>Repair now (${price.text})</button>${price.affordable ? '' : '<p>You can\'t pay for it yet.</p>'}` : '';
}

/** What restoring all worn defences takes, or null if none need it. */
export function upkeepPrice(snap: SimStateSnapshot): { text: string; affordable: boolean } | null {
  const u = snap.raids?.upkeep;
  return u ? { text: priceText(u.credits, u.parts - u.boughtParts), affordable: snap.player.credits >= u.credits } : null;
}

/** A place whose defences at full strength would do, but soon won't. */
export const wearsOut = (d: HoldingDefence) => !d.kept && (d.full ?? 0) >= d.need && (d.safeDays ?? 0) < ENCOUNTERS.raid.wane.warnDays;
const worn = (d: HoldingDefence) => wearsOut(d) || d.points < (d.full ?? 0);

/** One button for all places. Without enough credits it still does those that need it most. */
function restoreButton(snap: SimStateSnapshot): string {
  const price = upkeepPrice(snap);
  return price ? `<button type="button" class="vw-btn vw-btn-amber" data-emp-restore>Restore ${snap.raids!.upkeep!.places > 1 ? 'all defences' : 'defences'} (${price.text})</button>` : '';
}

/** How a holding stands up to raids, what would help, and any damage. Nothing in the Core. */
export function renderDefenceHtml(snap: SimStateSnapshot, id: string, kind: 'outpost' | 'colony' | 'station', escape: Escape): string {
  const d = snap.raids?.holdings[id];
  if (!d) return '';
  const { points, light } = ENCOUNTERS.raid;
  const half = d.points * 2 >= d.need;
  const full = d.full ?? d.points;
  const more = d.need - full;
  const safe = d.points >= d.need;
  const level = points.defence + researchBonus(snap.unlockedResearch, 'defencePoints');
  const wards = kind === 'colony' && snap.unlockedResearch.includes('voidglass_wards') && !snap.outposts.find((o) => o.id === id)?.ward ? `, a ward in its Storm Shield ${Object.values(points.wards).join(' or ')}` : '';
  const adds = kind === 'station' ? `each turret adds ${points.turret} and each shield ${points.shield}` : kind === 'colony' ? `each Turrets level adds ${level}, up to ${level * 3}${wards}` : `each level of its defences adds ${level}`;
  const raided = raidedOf(snap, id);
  return `<div data-testid="defence"><div class="vw-mono-dim vw-with-ico">${icon('st_shield')}<span>Against raids: <span class="${safe ? 'text-success' : half ? 'text-amber' : 'text-danger'}">${d.points} of ${d.need}${safe ? `, safe${d.safeDays ? ` for ${plural(d.safeDays, 'day')}` : ''}` : ''}</span>${
    d.points < full ? `. Worn from ${full}` : ''}${d.kept ? '. Your governor keeps its defences up' : ''}${
    more > 0 ? `. ${more} more keeps it safe: ${adds}, and an AI escort here ${points.escort}.` : ''}</span></div>
    ${worn(d) && snap.raids?.upkeep ? `<div class="vw-btn-row">${restoreButton(snap)}</div>` : ''}
    ${raided ? `<div class="vw-mono-dim ${raided.slower > light.slower ? 'text-danger' : 'text-amber'}">Damaged by a raid: ${kind === 'station' ? 'your workshop jobs here go' : kind === 'colony' ? 'mines and Labs work' : 'it digs and makes fuel'} ${raided.slower}% slower. Repairs itself in ${hours(raided.repairSec / 60)} of work.</div><div class="vw-btn-row">${repairButton(snap, id, escape)}</div>` : ''}</div>`;
}

function reportText(r: RaidReport, damaged: boolean, escape: Escape): string {
  const lost = Object.entries(r.lost ?? {}).map(([id, n]) => `${n!.toLocaleString()} ${escape(RESOURCES[id as ResourceId].name)}`).join(', ');
  if (r.beaten) return '<span class="text-success">Every drone was destroyed. Nothing was lost.</span>';
  if (!r.slower && !r.free) return `<span class="text-success">Its defences drove the drones off.</span> Nothing was lost${r.paid ? `, and you earned ${r.paid.toLocaleString()} cr` : ''}.`;
  if (r.free) return r.points >= r.need ? `Its defences drove the drones off${r.paid ? `, and you earned ${r.paid.toLocaleString()} cr` : ''}.` : 'The first raid takes nothing. The next one will, so build defences.';
  return `<span class="text-danger">Lost ${lost || 'no ore'}.</span> ${damaged ? `It works ${r.slower}% slower until repaired.` : 'The damage is repaired.'}`;
}

/** Every stronghold that the player has a clue to or has found. */
function strongholdHtml(snap: SimStateSnapshot, escape: Escape): string {
  const all = snap.strongholds ?? [];
  if (!all.length) return '';
  const { clues, peaceHours } = ENCOUNTERS.stronghold;
  const row = (s: Stronghold) => s.systemId
    ? rowHtml({ icon: 'ui_scan', title: escape(s.name), sub: `In ${escape(snap.knownStars.find((k) => k.id === s.systemId)?.name ?? s.systemId)}. ${strongholdLevel(s).seal ? 'It takes a capital ship. ' : ''}Show it on the map`, attrs: `data-emp-map="${escape(s.systemId)}"` })
    : calloutHtml(`${escape(s.name)}: clue ${s.clues} of ${clues}`, 'A circle on your map shows about where it is. Another raid near it brings a clue, or two if you destroy every wave.');
  return `<div class="vw-rows" data-testid="stronghold"><h3>Raids come from Hive strongholds</h3>
    <p class="vw-muted-note">Pilots who help to destroy one have no raids for ${peaceHours / 24} days.</p>${all.map(row).join('')}</div>`;
}

/** The Empire's page on raids: the raid on its way, how the last ones went, and when the next comes. */
export function renderRaidsHtml(snap: SimStateSnapshot, escape: Escape): string {
  const v = snap.raids;
  if (!v) return '';
  const now = v.raids.filter((r) => r.mine);
  const names = new Map([...snap.outposts.map((o) => [o.id, o.planetName] as const), ...snap.structures.map((s) => [s.id, s.name] as const)]);
  const worst = Object.entries(v.holdings).filter(([, d]) => d.points < d.need).sort(([, a], [, b]) => a.points / a.need - b.points / b.need);
  const places = Object.entries(v.holdings);
  const soonest = places.filter(([, d]) => d.safeDays && !d.kept).sort(([, a], [, b]) => a.safeDays! - b.safeDays!)[0];
  const offered = new Set<string>();
  const rows = v.reports.map((r) => {
    const mend = raidedOf(snap, r.holdingId) && !offered.has(r.holdingId) ? repairButton(snap, r.holdingId, escape) : '';
    offered.add(r.holdingId);
    return `<div style="margin-top:8px;"><strong>${escape(r.name)}</strong> <span class="vw-mono-dim">${escape(r.systemName)}${r.away ? ' · while you were away' : ''}</span><div class="vw-mono-dim">${reportText(r, !!raidedOf(snap, r.holdingId), escape)}</div>${mend ? `<div class="vw-btn-row">${mend}</div>` : ''}</div>`;
  }).join('');
  let html = now.map((r) => `<div class="vw-card" data-testid="raid-now"><div class="vw-card-title ${raidSafe(r) || r.free ? '' : 'text-danger'}">${r.arrived ? `Drones are raiding ${escape(r.name)}` : `Drones raid ${escape(r.name)} in ${until(r.secLeft)}`}</div>
    <div class="vw-mono-dim">${escape(raidStakes(r))}${raidSafe(r) || r.free ? '' : ' Fly there to fight them off, or collect the ore first.'}</div></div>`).join('');
  if (rows) html += `<div class="vw-card" data-testid="raid-reports"><div class="vw-card-title">${v.reports.length > 1 ? 'The last raids' : 'The last raid'}</div>${rows}<div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-ghost" data-emp-raids-read>Got it</button></div></div>`;
  const calm = v.peaceHours ?? 0;
  if (calm > 0) html += `<div class="vw-card" data-testid="raid-peace"><div class="vw-card-title text-success">No drone raids for ${daysOr(calm * 60)}</div><div class="vw-mono-dim">You helped to destroy a Hive stronghold.</div></div>`;
  html += strongholdHtml(snap, escape);
  if (v.nextMin > 0 && calm <= 0) {
    const [id, d] = worst[0] ?? [];
    html += `<div class="vw-card" data-testid="raid-next"><div class="vw-card-title">Next drone raid: in about ${hours(v.nextMin)} of play</div>
      <div class="vw-mono-dim">${worst.length ? `<span class="text-amber">${worst.length > 1 ? `${worst.length} holdings are not safe. The weakest is ${escape(names.get(id!) ?? '')}` : `${escape(names.get(id!) ?? '')} is not safe`}: defence ${d!.points} of ${d!.need}.</span>` : `<span class="text-success">All your holdings are safe.</span>${soonest ? ` Defences wear out slowly: ${escape(names.get(soonest[0]) ?? 'the first')} stays safe for ${plural(soonest[1].safeDays!, 'day')}.` : ''}`} If you stay away, it comes in about ${daysOr(v.awayMin)}.</div>${v.upkeep ? `<div class="vw-btn-row">${restoreButton(snap)}</div>` : ''}</div>`;
  } else if (v.upkeep) {
    html += `<div class="vw-card"><div class="vw-card-title">Your defences are wearing out</div><div class="vw-btn-row">${restoreButton(snap)}</div></div>`;
  }
  return html || '<p class="vw-muted-note">No raid is on its way. Drones only come for what you own outside the Core.</p>';
}
