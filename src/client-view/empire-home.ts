/** The first page of the Empire screen: what needs the player, then a line for each area. */
import { crewRowHtml } from './crew-page';
import { fleetUpkeep } from './fleet-ui';
import { CARE, careStage, condition, deliveryPlan, getDeliveryCost, needs, PART, repairCost, shortText, TOWN } from '../sim-core/buildings';
import { RESOURCES } from '../sim-core/catalog';
import { getStorageUsed, hasSystemMarket, hasSystemShipyard, isSystemInRelayNetwork } from '../sim-core/empire';
import { COLONIES, homeOf, teamOf } from '../sim-core/colonies';
import { starById } from '../sim-core/galaxy';
import { COUNCILS, GOVERNORS } from '../sim-core/governors';
import { MONUMENT_RULES, MONUMENTS_BY_ID, isOwnMonument } from '../sim-core/monuments';
import { FLEET_RESEARCH, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { COLONY_EVENTS } from '../sim-core/planets';
import type { OutpostState, ResearchId, SimStateSnapshot } from '../sim-core/types';
import { daysText, holdsFor, jobText, joinedToCradle, partsAt } from './colony-ui';
import { fundHtml } from './colony-team-ui';
import { type EmpireUiState, escapeHtml, formatHours } from './empire-ui';
import { goalsRowHtml } from './guide-ui';
import { icon } from './icons';
import { unshielded } from '../sim-core/sky';
import { longTime } from './sky-ui';
import { daysOr, raidSafe, raidStakes, repairPrice, upkeepPrice, wearsOut } from './raids-ui';
import { canStart, researchPace } from './research-ui';
import { STATION_FROM } from './stations-ui';
import { calloutHtml, lockedHtml, rowHtml, type Tone } from './ui-kit';

/** How many needs show before "and 3 more". */
export const NEEDS_SHOWN = 5;

/** Something that waits for the player, with the one button that does it or opens it. Plain text, not HTML. */
export interface Need {
  id: string;
  icon: string;
  tone: Tone;
  title: string;
  text: string;
  button: string;
  /** What the button does, as data attributes that the Empire screen listens to. */
  does: Record<string, string>;
}

const cr = (n: number) => `${Math.round(n).toLocaleString()} cr`;
const count = (n: number, one: string, many = `${one}s`) => `${n.toLocaleString()} ${n === 1 ? one : many}`;
const list = (names: string[]) => (names.length > 2 ? `${names.slice(0, 2).join(', ')} and ${names.length - 2} more` : names.join(' and '));
const minutes = (sec: number) => count(Math.max(1, Math.ceil(sec / 60)), 'minute');
/** A colony that has to be looked after. */
const isTown = (o: OutpostState) => o.tier === 'colony' && !!o.works && o.hex !== undefined;
const openColony = (o: OutpostState) => ({ 'data-emp-colony': o.id });

/** Everything that waits for the player, the most urgent first. */
export function getNeeds(snap: SimStateSnapshot): Need[] {
  const out: Need[] = [];
  const towns = snap.outposts.filter(isTown);
  const here = snap.currentSystemId;

  const open = unshielded(snap);
  for (const star of new Set(open.map((r) => r.starId))) {
    const risks = open.filter((r) => r.starId === star);
    const { cause, inSec } = risks[0];
    out.push({
      id: cause === 'star' ? 'star' : `star:${star}`, icon: 'ui_shield', tone: 'bad', title: `A star ${cause === 'star' ? 'bursts' : 'is born'} in ${longTime(inSec)}`,
      text: `It destroys ${list(risks.map((r) => r.name))}, unless you shield ${risks.length > 1 ? 'them' : 'it'} for ${cr(risks.reduce((sum, r) => sum + r.cost, 0))}.`, button: 'Shield', does: { 'data-open-sky': '1' },
    });
  }

  // Raids. What else attacks, such as a Hive stronghold, belongs here too.
  const raids = (snap.raids?.raids ?? []).filter((r) => r.mine && !raidSafe(r) && !r.free).sort((a, b) => Number(b.arrived) - Number(a.arrived) || a.secLeft - b.secLeft);
  for (const r of raids) {
    const near = r.systemId === here;
    out.push({
      id: `raid:${r.id}`, icon: 'ui_shield', tone: 'bad',
      title: r.arrived ? `Drones are raiding ${r.name}` : `Drones raid ${r.name} in ${minutes(r.secLeft)}`,
      text: raidStakes(r),
      button: near ? 'Go and fight' : 'Show on map',
      does: near ? { 'data-emp-close': '1' } : { 'data-emp-map': r.systemId },
    });
  }

  // Caretakers who stand in see to the councils, but not to the parts.
  const leaderless = (o: OutpostState) => o.noLeader && !o.standIn;
  // Colonies with the same governor wait for the same council, so the one where they live speaks for all.
  const falling = towns.filter((o) => o.noParts || (leaderless(o) && homeOf(snap, o) === o));
  for (const o of falling) {
    out.push({
      id: `fall:${o.id}`, icon: 'ui_colony', tone: 'bad', title: !o.noParts && teamOf(snap, o).length > 1 ? `${teamOf(snap, o).length} colonies are falling apart` : `${o.planetName} is falling apart`,
      text: [o.noParts && `It has no ${RESOURCES[PART].name}`, leaderless(o) && (o.governor ? `${o.governor.name} waits for a council` : 'Nobody is in charge')].filter(Boolean).join('. ') + '.',
      button: leaderless(o) && homeOf(snap, o).governor?.agenda?.length ? 'Answer' : 'Open', does: openColony(o),
    });
  }

  if (snap.fleetUnpaid) {
    out.push({ id: 'fleet-unpaid', icon: 'ui_fleet', tone: 'bad', title: 'Your AI ships have stopped', text: `Their upkeep of ${cr(fleetUpkeep(snap))} an hour is unpaid.`, button: 'See ships', does: { 'data-emp-tab': 'fleet' } });
  }
  if (snap.holdings.unpaid) {
    out.push({ id: 'holdings-unpaid', icon: 'ui_colony', tone: 'bad', title: 'You can\'t pay for all your colonies', text: `They cost ${cr(snap.holdings.administration + snap.holdings.outposts)} an hour. Some have stopped.`, button: 'See them', does: { 'data-emp-tab': 'outposts' } });
  }

  for (const o of towns) {
    const short = needs(o).filter((n) => !n.met && o.population > (TOWN.needs.find((x) => x.id === n.id)?.without ?? 0) + 0.5);
    if (!short.length) continue;
    const plan = deliveryPlan(o);
    const buy = joinedToCradle(snap, o) && !plan.buy;
    const cost = getDeliveryCost(o, starById(snap.knownStars, o.systemId)?.distanceLY ?? 0);
    const wait = shortText(o, short[0].id);
    out.push({
      id: `supply:${o.id}`, icon: 'ui_supplies', tone: 'warn', title: `${o.planetName} needs ${list(short.map((n) => RESOURCES[n.id].name))}`,
      text: `${wait[0].toUpperCase()}${wait.slice(1)}.${buy ? ` Buying it costs up to ${cr(cost)} an hour.` : ''}`,
      button: buy ? 'Buy' : 'Open', does: buy ? { 'data-emp-buy': o.id } : openColony(o),
    });
  }

  for (const o of snap.outposts) {
    if (o.event) {
      out.push({ id: `event:${o.id}`, icon: 'ui_people', tone: 'warn', title: `${o.planetName}: ${COLONY_EVENTS[o.event.id]?.name ?? 'a question'}`, text: `Its people ask you to decide, within ${formatHours(o.event.secLeft)}.`, button: 'Answer', does: openColony(o) });
    }
    const asks = o.governor?.agenda ?? [];
    if (asks.length && !falling.includes(o)) {
      out.push({
        id: `council:${o.id}`, icon: 'ui_people', tone: 'warn', title: `${o.governor!.name} has ${count(asks.length, 'question')}`,
        text: `About ${teamOf(snap, o).length > 1 ? `${teamOf(snap, o).length} colonies` : o.planetName}: ${list(asks.map((a) => (COUNCILS[a]?.name ?? '').toLowerCase()).filter(Boolean))}.`, button: 'Answer', does: openColony(o),
      });
    }
  }

  for (const h of [...snap.outposts.map((o) => ({ id: o.id, name: o.planetName, raided: o.raided })), ...snap.structures.map((s) => ({ id: s.id, name: s.name, raided: s.raided }))]) {
    const price = h.raided && repairPrice(snap, h.id);
    if (!price) continue;
    out.push({
      id: `mend:${h.id}`, icon: 'ui_repair', tone: 'warn', title: `Repair ${h.name}`,
      text: `A raid damaged it: it works ${h.raided!.slower}% slower. ${price.affordable ? `Costs ${price.text}.` : `You need ${price.text}.`}`,
      button: price.affordable ? 'Repair' : 'Open', does: price.affordable ? { 'data-emp-mend': h.id } : { 'data-emp-tab': snap.structures.some((s) => s.id === h.id) ? 'build' : 'outposts' },
    });
  }

  const upkeep = upkeepPrice(snap);
  const tired = Object.entries(snap.raids?.holdings ?? {}).filter(([, d]) => wearsOut(d)).sort(([, a], [, b]) => (a.safeDays ?? 0) - (b.safeDays ?? 0));
  if (upkeep && tired.length) {
    const [id, d] = tired[0];
    const name = snap.outposts.find((o) => o.id === id)?.planetName ?? snap.structures.find((s) => s.id === id)?.name ?? '';
    const left = d.points < d.need ? 'not safe from raids any more' : `safe from raids for ${d.safeDays ? count(d.safeDays, 'more day') : 'less than a day'}`;
    out.push({
      id: 'defences', icon: 'ui_shield', tone: 'warn', title: tired.length > 1 ? `The defences of ${tired.length} places are wearing out` : `The defences of ${name} are wearing out`,
      text: `${tired.length > 1 ? `${name} is` : 'It is'} ${left}. Supplies for ${snap.raids!.upkeep!.places > 1 ? `all ${snap.raids!.upkeep!.places} that need them` : 'it'} take ${upkeep.text}.`,
      button: 'Restore', does: { 'data-emp-restore': '1' },
    });
  }

  const worn = towns.filter((o) => condition(o) < CARE.stages[0].least && repairCost(o) > 0 && !falling.includes(o)).sort((a, b) => condition(a) - condition(b));
  if (worn.length) {
    const fixable = worn.filter((o) => partsAt(snap, o) > 0);
    const parts = worn.reduce((sum, o) => sum + repairCost(o), 0);
    out.push({
      id: 'worn', icon: 'ui_repair', tone: 'warn', title: worn.length > 1 ? `${worn.length} colonies are run-down` : `${worn[0].planetName} is run-down`,
      text: `${worn.length > 1 ? `${worn[0].planetName} the most: condition` : 'Condition'} ${Math.floor(condition(worn[0]))}, ${careStage(worn[0]).name.toLowerCase()}. Repairs take ${count(parts, 'part')}${fixable.length ? '' : ', and you have none there'}.`,
      button: fixable.length ? 'Repair' : 'Open',
      does: fixable.length ? { 'data-emp-repair': worn.length > 1 ? 'all' : worn[0].id } : openColony(worn[0]),
    });
  }

  const reports = snap.raids?.reports ?? [];
  if (reports.length) {
    out.push({ id: 'raid-reports', icon: 'ui_shield', tone: '', title: reports.length > 1 ? `${reports.length} raids are over` : `The raid on ${reports[0].name} is over`, text: 'See how it went.', button: 'Read', does: { 'data-emp-tab': 'raids' } });
  }

  for (const l of snap.holdings.lost ?? []) {
    const near = l.systemId === here;
    const job = l.blocked ? 'It can\'t come back while you have another colony on that planet.' : l.job && l.job.done < l.job.need ? `Today: ${jobText(l)}.` : `The next job comes in ${l.job?.hoursLeft ?? 0} h.`;
    out.push({
      id: `lost:${l.id}`, icon: 'ui_flag', tone: '', title: l.name ? `Win back ${l.planetName}` : `${l.planetName} lies in ruins`,
      text: l.name ? `It calls itself ${l.name}. Trust ${l.trust ?? 0} of 100, ${daysText(l.daysLeft)} left. ${job}` : `For ${daysText(l.daysLeft)} more, only you can settle there, at ${CARE.claimShare * 100}% of the price.`,
      button: near ? 'See planet' : 'Show on map', does: near ? { 'data-emp-planet': l.planetId } : { 'data-emp-map': l.systemId },
    });
  }

  const full = snap.outposts.filter((o) => o.tier === 'outpost' && getStorageUsed(o.storage) >= o.storageCapacity * 0.98);
  if (full.length) {
    const near = full.find((o) => o.systemId === here);
    out.push({
      id: 'full', icon: 'ui_planet', tone: '', title: full.length > 1 ? `${full.length} outposts are full` : `The outpost on ${full[0].planetName} is full`,
      text: `${full.length > 1 ? 'They have' : 'It has'} stopped digging until you collect the ore.`, button: near ? 'Collect' : 'Show on map',
      does: near ? { 'data-emp-collect': near.id } : { 'data-emp-map': full[0].systemId },
    });
  }

  const parked = snap.fleetShips.filter((s) => s.state === 'parked');
  if (parked.length) {
    out.push({ id: 'parked', icon: 'ui_fleet', tone: '', title: parked.length > 1 ? `${parked.length} AI ships wait at home` : `${parked[0].name} waits at home`, text: 'Give it a new job, or scrap it.', button: 'Open', does: { 'data-emp-ship': parked[0].id } });
  }

  if (!(snap.researchQueue ?? []).length && canStart(snap).length) {
    out.push({ id: 'research', icon: 'ui_research', tone: '', title: 'Nothing is being researched', text: `You can start ${count(canStart(snap).length, 'project')} now.`, button: 'Choose', does: { 'data-emp-tab': 'research' } });
  }
  return out;
}

const attrs = (does: Record<string, string>) => Object.entries(does).map(([k, v]) => `${k}="${escapeHtml(v)}"`).join(' ');
const needHtml = (n: Need) => `<div class="vw-need ${n.tone ? `is-${n.tone}` : ''}" data-need="${escapeHtml(n.id)}">
    <span class="vw-row-ico">${icon(n.icon)}</span>
    <div><strong>${escapeHtml(n.title)}</strong><small>${escapeHtml(n.text)}</small></div>
    <button type="button" class="vw-btn vw-btn-accent" ${attrs(n.does)}>${escapeHtml(n.button)}</button>
  </div>`;

const FIRST: ResearchId = 'outpost_automation';
/** The one next step of somebody who owns nothing yet. */
function beginnerHtml(snap: SimStateSnapshot): string {
  const def = RESEARCH_TREE[FIRST];
  const name = escapeHtml(def.name);
  const job = (snap.researchQueue ?? []).find((j) => j.id === FIRST);
  const open = (label: string, tab: string) => `<button type="button" class="vw-btn vw-btn-primary" ${tab === 'research' ? `data-emp-project="${FIRST}"` : `data-emp-tab="${tab}"`}>${label}</button>`;
  if (snap.unlockedResearch.includes(FIRST)) return calloutHtml('Put down your first outpost', 'It digs ore on a planet by itself, also while you are away.', open('Choose a planet', 'outposts'));
  if (job) return calloutHtml('Your first outpost is near', `${name} is done in ${formatHours(job.secLeft / researchPace(snap))}. Then you can put an outpost on a planet.`, open('See research', 'research'));
  return `<div class="vw-callout"><strong>Start with an outpost</strong><p>It digs ore by itself, also while you are away. Two steps:</p>
    <ol class="vw-steps"><li>Research ${name}. It takes ${formatHours(def.seconds / researchPace(snap))}.</li><li>Put an outpost on a planet.</li></ol>
    <div class="vw-callout-actions">${open('Open research', 'research')}</div></div>`;
}

/** Leaving the game for days: how long the colonies hold, and who can stand in. */
function awayHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const towns = snap.outposts.filter(isTown);
  if (!towns.length || towns.some((o) => o.standIn)) return '';
  const first = towns.filter((o) => !o.noParts && !o.noLeader).map((op) => ({ op, ...holdsFor(snap, op) })).sort((a, b) => a.days - b.days)[0];
  const open = st.open === 'away';
  const row = rowHtml({ icon: 'ui_people', title: 'Going away for a while?', sub: first ? (first.days < 1 ? `${escapeHtml(first.op.planetName)} needs you today` : `Your ${towns.length > 1 ? 'colonies' : 'colony'} can run ${daysText(first.days)} without you`) : 'Your colonies need help first', attrs: 'data-emp-open="away" data-testid="holds"', open });
  if (!open) return row;
  const caretaker = GOVERNORS.types.find((t) => t.id === 'caretaker')!;
  const known = snap.unlockedResearch.includes(caretaker.research as ResearchId);
  const offer = towns.some((o) => o.governor?.type !== 'caretaker')
    ? `<p>A free caretaker can run each colony for up to ${caretaker.leadDays + (snap.unlockedResearch.includes(COLONIES.systems.research as ResearchId) ? COLONIES.systems.caretakerDays : 0)} days, as long as it has parts, for ${-caretaker.margin}% less output. Your governors return when you do.</p>
      <button type="button" class="vw-btn vw-btn-accent" data-emp-away="GO_AWAY" ${known ? '' : 'disabled'}>I'm going away</button>${known ? '' : `<p>Research ${escapeHtml(RESEARCH_TREE[caretaker.research as ResearchId].name)} first.</p>`}`
    : '<p>Caretakers run all your colonies already.</p>';
  return `${row}<div class="vw-row-body">${first && towns.length > 1 ? `<p>${escapeHtml(first.op.planetName)} is the first to need you.</p>` : ''}${offer}${fundHtml(snap)}</div>`;
}

function areasHtml(snap: SimStateSnapshot): string {
  const colonies = snap.outposts.filter((o) => o.tier === 'colony');
  const outposts = snap.outposts.length - colonies.length;
  const people = Math.round(colonies.reduce((sum, o) => sum + o.population, 0));
  const go = (tab: string) => `data-emp-tab="${tab}"`;
  const rows: string[] = [];
  const locked: string[] = [];
  const add = (isOpen: boolean, row: string, lock: string) => void (isOpen ? rows : locked).push(isOpen ? row : lock);
  const after = (id: ResearchId) => `after researching ${escapeHtml(RESEARCH_TREE[id].name)}`;

  add(snap.outposts.length > 0 || snap.unlockedResearch.includes(FIRST),
    rowHtml({ icon: 'ui_colony', title: 'Colonies and outposts', sub: [colonies.length && `${count(colonies.length, 'colony', 'colonies')}, ${count(people, 'person', 'people')}`, outposts && count(outposts, 'outpost')].filter(Boolean).join(' · ') || 'None yet. Put an outpost on any planet', attrs: go('outposts') }),
    lockedHtml('Colonies and outposts', after(FIRST)));

  const links = snap.relayLinks.filter((l) => snap.structures.some((s) => s.hasJumpRelay && (s.systemId === l.fromSystemId || s.systemId === l.toSystemId))).length;
  rows.push(rowHtml({ icon: 'ui_station', title: 'Stations', sub: snap.structures.length ? [count(snap.structures.length, 'station'), links && count(links, 'relay link')].filter(Boolean).join(' · ') : `None yet. Build one from ${cr(STATION_FROM)}`, attrs: go('build') }));

  const job = (snap.researchQueue ?? [])[0];
  const more = (snap.researchQueue ?? []).length - 1;
  rows.push(rowHtml({ icon: 'ui_research', title: 'Research', sub: job ? `${escapeHtml(RESEARCH_TREE[job.id].name)}, ${formatHours(job.secLeft / researchPace(snap))} left${more > 0 ? `, and ${more} more` : ''}` : `Nothing in progress · ${snap.unlockedResearch.length} done`, attrs: go('research') }));

  const ships = snap.fleetShips;
  add(ships.length > 0 || Object.values(FLEET_RESEARCH).some((r) => snap.unlockedResearch.includes(r)),
    rowHtml({ icon: 'ui_fleet', title: 'AI ships', sub: ships.length ? `${ships.length} of ${snap.fleetLimit}, ${cr(fleetUpkeep(snap))} an hour` : 'None yet. They dig and carry for you', attrs: go('fleet'), tone: snap.fleetUnpaid ? 'bad' : '' }),
    lockedHtml('AI ships', after(FLEET_RESEARCH.miner)));
  rows.push(crewRowHtml(snap));

  const own = (snap.monuments ?? []).filter((m) => isOwnMonument(snap, m) && MONUMENTS_BY_ID[m.kind]).length;
  add(own > 0 || snap.player.credits >= MONUMENT_RULES.credits,
    rowHtml({ icon: 'ui_monument', title: 'Monuments', sub: own ? count(own, 'monument') : 'Only for show, with your name on it', attrs: go('monuments') }),
    lockedHtml('Monuments', `when you have ${cr(MONUMENT_RULES.credits)}`));

  // Everything that attacks the player's holdings has its page here, Hive strongholds too.
  const v = snap.raids;
  const unsafe = Object.values(v?.holdings ?? {}).filter((h) => h.points < h.need).length;
  if (v && (v.nextMin > 0 || v.raids.some((r) => r.mine) || v.reports.length || Object.keys(v.holdings).length || snap.strongholds?.length)) {
    const calm = v.peaceHours ?? 0;
    const clues = snap.strongholds?.length ? 'You have a lead on a stronghold' : '';
    const safe = Object.keys(v.holdings).length ? 'All your holdings are safe' : 'Nothing to raid yet';
    rows.push(rowHtml({ icon: 'ui_shield', title: 'Drone raids', sub: (calm > 0 ? `None for ${daysOr(calm * 60)}` : unsafe ? `${count(unsafe, 'holding is', 'holdings are')} not safe` : clues || safe), tone: unsafe && calm <= 0 ? 'warn' : 'good', attrs: go('raids') }));
  }
  rows.push(goalsRowHtml(snap));
  return rows.join('') + (locked.length ? `<h3>Opens later</h3>${locked.join('')}` : '');
}

/** What the player can use in the system they are in. */
function hereHtml(snap: SimStateSnapshot): string {
  const star = snap.activeSystem.star;
  const has = [hasSystemMarket(star.id, snap.knownStars, snap.structures) && 'a market', hasSystemShipyard(star.id, snap.knownStars, snap.structures) && 'a shipyard', isSystemInRelayNetwork(star.id, snap.relayLinks) && 'a jump relay'].filter(Boolean);
  return `<p class="vw-muted-note">You are in ${escapeHtml(star.name)}, danger ${star.hazardLevel} of 5. It has ${has.length ? has.join(', ').replace(/, ([^,]*)$/, ' and $1') : 'no market, shipyard or jump relay'}.</p>`;
}

/** Asked once there is something to look after, and only in the phone app. */
const askAlertsHtml = () =>
  calloutHtml('Shall your phone warn you?', 'It can tell you before a colony falls apart or drones raid you, also while the game is closed.', `
    <button type="button" class="vw-btn vw-btn-primary" data-alerts="yes">Yes, warn me</button>
    <button type="button" class="vw-btn vw-btn-ghost" data-alerts="no">No</button>`);

export function renderHomeHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const beginner = !snap.outposts.length && !snap.structures.length && !snap.fleetShips.length && !snap.holdings.lost?.length;
  const all = getNeeds(snap).filter((n) => !beginner || n.id !== 'research');
  const shown = st.moreNeeds ? all : all.slice(0, NEEDS_SHOWN);
  const away = snap.outposts.some((o) => o.standIn) ? calloutHtml('Caretakers run your colonies', 'They do so until you say that you are back.', '<button type="button" class="vw-btn vw-btn-primary" data-emp-away="COME_BACK">I\'m back</button>') : '';
  const needsHtml = all.length
    ? `<h3 class="vw-need-head">Needs you <b>${all.length}</b></h3><div class="vw-needs" data-testid="needs">${shown.map(needHtml).join('')}${all.length > NEEDS_SHOWN ? `<button type="button" class="vw-need-more" data-emp-more="1" aria-expanded="${st.moreNeeds}">${st.moreNeeds ? 'Show fewer' : `and ${all.length - NEEDS_SHOWN} more`}</button>` : ''}</div>`
    : beginner ? '' : `<div class="vw-calm">${icon('ui_check')}<span>Nothing needs you now.</span></div>`;
  return `<div class="vw-rows">${away}${st.askAlerts && snap.outposts.length ? askAlertsHtml() : ''}${beginner ? beginnerHtml(snap) : ''}${needsHtml}<h3>${beginner ? 'Open to you' : 'Your empire'}</h3>${areasHtml(snap)}${awayHtml(snap, st)}</div>${hereHtml(snap)}`;
}

/** What changes on the home without a tap, so it knows when to redraw. Times count in minutes. */
export const homeKey = (snap: SimStateSnapshot): unknown => getNeeds(snap).map((n) => [n.id, n.title, n.text, n.button]);
