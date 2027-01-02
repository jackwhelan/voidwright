/** The pages for running many colonies: who else a governor runs, what each colony is for, and what its governor builds. */
import { BUILDINGS_BY_ID, freightShare, grows, PART, partsPerDay, TOWN } from '../sim-core/buildings';
import { RESOURCES } from '../sim-core/catalog';
import { COLONIES, governorDef, homeOf, PLANS, SPECIALITIES, teamOf, type Work } from '../sim-core/colonies';
import { starById } from '../sim-core/galaxy';
import { GOVERNORS } from '../sim-core/governors';
import { RESEARCH_TREE } from '../sim-core/phase1-catalog';
import type { OutpostState, ResearchId, ResourceId, SimStateSnapshot } from '../sim-core/types';
import { aOr, button, type ColonyUiState, cr, joinedToCradle, hoursText, note, stageName, toPage, wagesOf } from './colony-ui';
import { escapeHtml } from './empire-ui';
import { icon } from './icons';
import { lockedHtml, rowHtml } from './ui-kit';

const names = (ops: OutpostState[]) => ops.map((o) => escapeHtml(o.planetName));
const isTown = (o: OutpostState) => o.tier === 'colony' && Boolean(o.works) && o.hex !== undefined;
export const knows = (snap: SimStateSnapshot, id: string) => snap.unlockedResearch.includes(id as ResearchId);

// ---- One governor for several colonies

const distance = (snap: SimStateSnapshot, a: OutpostState, b: OutpostState): number => {
  const [p, q] = [a, b].map((o) => starById(snap.knownStars, o.systemId));
  return p && q ? Math.hypot(p.x - q.x, p.y - q.y) : 0;
};

/** Why the governor who lives in `home` can't run `op` too, or ''. As joinGovernorLocked on the server. */
export function whyNotJoin(snap: SimStateSnapshot, op: OutpostState, home: OutpostState): string {
  const def = governorDef(home.governor);
  const now = op.governor;
  const its = governorDef(now);
  if (!def || !home.governor) return 'Nobody runs it.';
  if (op.standIn || home.standIn) return 'Caretakers stand in now.';
  const runs = teamOf(snap, home).length;
  if (runs >= def.runs) return def.runs === 1 ? `A ${def.name} runs one colony only.` : `${home.governor.name} runs ${runs} already, the most for a ${def.name}.`;
  const far = distance(snap, op, home);
  if (far > COLONIES.team.withinLY) return `${Math.round(far)} light-years away. The most is ${COLONIES.team.withinLY}.`;
  if (now && its && now.since > its.everyDays) return `${now.name} waits for a council first.`;
  if (home.governor.since > def.everyDays) return `${home.governor.name} waits for a council first.`;
  if (now && now.type !== home.governor.type && now.served < GOVERNORS.serveDays && def.credits > 0) return `${now.name} stays for the first ${GOVERNORS.serveDays} days.`;
  return '';
}

/** A line for a colony that can be put under a governor, or why it can't. */
const joinRow = (snap: SimStateSnapshot, op: OutpostState, home: OutpostState, title: string, sub: string) => {
  const why = whyNotJoin(snap, op, home);
  return why ? lockedHtml(title, escapeHtml(why)) : rowHtml({ icon: 'ui_crew', title, sub, end: 'Free', attrs: `data-co-join="${escapeHtml(op.id)}" data-home="${escapeHtml(home.id)}"` });
};

/** Governors of other colonies who could run this one, for the page where one is chosen. */
export function othersHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const rows = snap.outposts
    .filter((o) => o.id !== homeOf(snap, op).id && isTown(o) && o.governor && !o.governor.home && (governorDef(o.governor)?.runs ?? 1) > 1)
    .map((home) => joinRow(snap, op, home, `${escapeHtml(home.governor!.name)}, ${governorDef(home.governor)!.name}`, `Runs ${names(teamOf(snap, home)).join(', ')}`));
  return rows.length ? `<h3 class="vw-sub-head">Or someone you have already</h3>${note('One council for all their colonies.')}<div class="vw-rows" data-testid="other-governors">${rows.join('')}</div>` : '';
}

/** The colonies that a governor runs, and those they could run too. */
export function teamHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const home = homeOf(snap, op);
  const def = governorDef(home.governor);
  if (!home.governor || !def || def.runs < 2 || op.standIn) return '';
  const name = escapeHtml(home.governor.name);
  const team = teamOf(snap, op);
  const line = (o: OutpostState) => rowHtml({ icon: 'ui_colony', title: escapeHtml(o.planetName), sub: [stageName(o), SPECIALITIES.find((s) => s.id === o.speciality)?.name].filter(Boolean).join(', '), end: o === op ? 'This one' : '', attrs: `data-co-open="${escapeHtml(o.id)}"` });
  const rest = snap.outposts.filter((o) => isTown(o) && !team.includes(o));
  const all = rest.map((o) => ({ o, why: whyNotJoin(snap, o, home) })).sort((a, b) => Number(Boolean(a.why)) - Number(Boolean(b.why)) || distance(snap, a.o, home) - distance(snap, b.o, home));
  const variety = op.variety ? note(`Their colonies are for different things, so morale is ${op.variety} higher in each.`, 'success')
    : knows(snap, COLONIES.speciality.research) ? note(`If their colonies have different specialities, morale rises in all of them, by up to ${COLONIES.team.varietyMost}.`) : '';
  return `<h3 class="vw-sub-head">${name} runs ${team.length} of ${def.runs}</h3><div class="vw-rows" data-testid="team">${team.map(line).join('')}</div>${variety}
    ${rest.length && team.length < def.runs ? `<h3 class="vw-sub-head">Let ${name} run another</h3><div class="vw-rows" data-testid="team-more">${all.map(({ o }) => joinRow(snap, o, home, escapeHtml(o.planetName), o.governor ? `Now with ${escapeHtml(o.governor.name)}` : 'You run it yourself now')).join('')}</div>` : ''}`;
}

/** What a council for several colonies says about that. */
export const councilFor = (snap: SimStateSnapshot, op: OutpostState): string => {
  const team = teamOf(snap, op);
  return team.length > 1 ? note(`Your answers count for all ${team.length} colonies: ${names(team).join(', ')}. The costs below are for all of them.`) : '';
};

/** One press to give all colonies of a governor the same deliveries. */
export function sameDeliveriesHtml(snap: SimStateSnapshot, op: OutpostState): string {
  const team = teamOf(snap, op);
  if (!op.governor || team.length < 2) return '';
  const key = (o: OutpostState) => JSON.stringify([o.delivery?.own ?? true, o.delivery?.buy ?? false, o.delivery?.keep ?? TOWN.delivery.keeps[0]]);
  const same = team.every((o) => key(o) === key(op));
  return same ? note(`All ${team.length} colonies of ${escapeHtml(op.governor.name)} do the same.`) : button(`Do the same in all ${team.length} colonies of ${escapeHtml(op.governor.name)}`, `data-co-same="${escapeHtml(op.id)}"`, 'ghost');
}

// ---- What a colony is for

/** What each kind of work of a colony is worth in an hour, in credits. */
function worth(snap: SimStateSnapshot, op: OutpostState): Record<Work, number> {
  const price = (id: ResourceId) => RESOURCES[id].basePrice;
  return {
    mines: Object.entries(op.works?.mines ?? {}).reduce((sum, [id, n]) => sum + n * price(id as ResourceId), 0),
    farms: grows(op) * price('food'),
    labs: (op.works?.data ?? 0) * price('data'),
    wages: wagesOf(snap, op),
  };
}

/** The speciality that would bring a colony the most, as it is built now. */
export function bestSpeciality(snap: SimStateSnapshot, op: OutpostState): string {
  const all = worth(snap, { ...op, speciality: undefined });
  const sum = Object.values(all).reduce((a, b) => a + b, 0);
  const { more, less } = COLONIES.speciality;
  const gain = (w: Work) => all[w] * more - (sum - all[w]) * less;
  return [...SPECIALITIES].sort((a, b) => gain(b.more) - gain(a.more))[0].id;
}

/** The line for it on a colony's first page. */
export function specialityRow(snap: SimStateSnapshot, op: OutpostState): string {
  const rules = COLONIES.speciality;
  if (!knows(snap, rules.research)) return lockedHtml('Speciality', `needs ${RESEARCH_TREE[rules.research as ResearchId].name} research`);
  if ((op.stage ?? 0) < rules.stage) return lockedHtml('Speciality', `once it is a ${TOWN.stages[rules.stage].name}`);
  const now = SPECIALITIES.find((s) => s.id === op.speciality);
  const next = SPECIALITIES.find((s) => s.id === op.nextSpeciality);
  return rowHtml({ icon: 'ui_flag', title: now ? `Speciality: ${now.name}` : 'Choose a speciality', sub: next ? `Becomes ${next.name} in ${hoursText((op.specialitySec ?? 0) / 3600)}` : now ? now.text.split('. ')[0] : 'More of one thing. Your first choice is free', attrs: toPage('speciality') });
}

export function specialityHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const rules = COLONIES.speciality;
  const now = SPECIALITIES.find((s) => s.id === op.speciality);
  const next = SPECIALITIES.find((s) => s.id === op.nextSpeciality);
  const best = bestSpeciality(snap, op);
  const picked = SPECIALITIES.find((s) => s.id === st.kind) ?? now ?? SPECIALITIES.find((s) => s.id === best)!;
  const poor = Boolean(now) && snap.player.credits < rules.credits;
  const why = next ? `It becomes ${next.name} in ${hoursText((op.specialitySec ?? 0) / 3600)}.` : poor && picked !== now ? `You need ${cr(rules.credits)}.` : '';
  return `${note('What shall this colony do best?')}
    <div class="co-kinds is-four" data-testid="specialities">${SPECIALITIES.map((s) => `<button type="button" class="co-kind ${s === picked ? 'is-on' : ''}" data-co-kind="${s.id}" aria-pressed="${s === picked}"><strong>${s.name}</strong><small>${s === now ? 'Now' : s.id === best ? 'Suits it best' : `${{ mines: 'Ore', farms: 'Food', labs: 'Research data', wages: 'Wages' }[s.more]} +${rules.more}%`}</small></button>`).join('')}</div>
    ${note(escapeHtml(picked.text))}
    ${now ? note(`A change costs ${cr(rules.credits)} and takes ${rules.days * 24} hours.`) : note(`Your first choice is free and works at once. A change later costs ${cr(rules.credits)}.`)}
    <div class="co-foot">${why ? note(why, 'amber') : ''}${button(picked === now ? `It is a ${picked.name} colony` : now ? `Change to ${picked.name}, ${cr(rules.credits)}` : `Choose ${picked.name}`, `data-co-speciality="${escapeHtml(op.id)}" data-kind="${picked.id}"`, 'primary', picked === now || Boolean(why))}</div>`;
}

// ---- What a governor builds

const building = (kind: string) => BUILDINGS_BY_ID[kind]?.name ?? 'building';

/** How far a governor is with a plan, in a sentence. */
export function planText(op: OutpostState): string {
  const p = op.plan;
  if (!p) return 'You build yourself';
  if (!p.budget) return 'Waits for a budget';
  const what = p.kind ? ((p.level ?? 1) > 1 ? `a ${building(p.kind)} of level ${p.level}` : aOr(building(p.kind))) : 'the next building';
  switch (p.state) {
    case 'saving': return `Saves for ${what}: ${cr(p.saved ?? 0)} of ${cr(p.cost ?? 0)}`;
    case 'goods': return `Needs ${Object.entries(p.lacks ?? {}).map(([id, n]) => `${n} ${RESOURCES[id as ResourceId]?.name ?? 'goods'}`).join(' and ')} for ${what}`;
    case 'credits': return `Waits until you have more credits, for ${what}`;
    case 'waiting': return 'Builds on once more people live there';
    case 'room': return `Done. There is no place for ${aOr(building(p.kind ?? ''))}`;
    case 'done': return 'Done, until the next stage';
    case 'worn': return 'Repair the colony first';
    default: return `Starts on ${what} soon`;
  }
}

/** The line for it on a colony's first page. */
export function planRow(op: OutpostState): string {
  if (!op.governor || op.standIn) return lockedHtml('Building plan', op.standIn ? 'when you are back' : 'needs a governor');
  const plan = PLANS.find((x) => x.id === op.plan?.id);
  const stuck = op.plan && op.plan.budget > 0 && (op.plan.state === 'goods' || op.plan.state === 'worn');
  return rowHtml({ icon: 'ui_station', title: plan ? `Plan: ${plan.name}` : 'Let your governor build', sub: plan ? planText(op) : 'By a plan, on a daily budget', tone: stuck ? 'warn' : '', attrs: toPage('plan') });
}

export function planHtml(snap: SimStateSnapshot, op: OutpostState, st: ColonyUiState): string {
  const g = op.governor;
  if (!g) return note('Choose a governor first. They do the building.');
  const id = escapeHtml(op.id);
  const now = op.plan;
  const suits = PLANS.find((p) => p.suits === (op.speciality ?? bestSpeciality(snap, op)));
  const picked = PLANS.find((p) => p.id === st.kind) ?? PLANS.find((p) => p.id === now?.id) ?? suits ?? PLANS[0];
  const budget = st.budget ?? now?.budget ?? 0;
  const same = now?.id === picked.id && now.budget === budget;
  const missing = now?.state === 'goods' && now.budget > 0;
  return `${now ? `<div class="co-facts" data-testid="plan-now"><div><small>${escapeHtml(g.name)}</small><strong>${escapeHtml(planText(op))}</strong></div></div>` : note(`${escapeHtml(g.name)} adds and raises buildings by your plan. What stands there stays.`)}
    ${missing ? `${note(op.delivery?.buy ? 'These goods can\'t be bought for it, as no relays join this system.' : 'Let deliveries buy what is missing, or put the goods in the colony or your warehouse there.', 'amber')}${op.delivery?.buy || !joinedToCradle(snap, op) ? '' : button('See deliveries', toPage('supplies'), 'ghost')}` : ''}
    <h3 class="vw-sub-head">Plan</h3><div class="co-kinds is-four" data-testid="plans">${PLANS.map((p) => `<button type="button" class="co-kind ${p === picked ? 'is-on' : ''}" data-co-kind="${p.id}" aria-pressed="${p === picked}"><strong>${p.name}</strong><small>${p.id === now?.id ? 'Now' : p === suits ? 'Suits it best' : escapeHtml(p.text.split(/[,.]/)[0])}</small></button>`).join('')}</div>
    ${note(escapeHtml(picked.text))}
    <h3 class="vw-sub-head">Budget for a day</h3><div class="co-budgets" role="group" aria-label="Budget for a day">${COLONIES.building.budgets.map((n) => `<button type="button" class="${n === budget ? 'is-on' : ''}" data-co-budget="${n}" aria-pressed="${n === budget}">${n ? cr(n) : 'Nothing'}</button>`).join('')}</div>
    ${note(budget ? `Goods that it lacks come out of this too. Building stops while you have less than ${cr(COLONIES.building.leaves)}.` : 'Without a budget, nothing is built.')}
    <div class="co-foot">${button(same ? 'This is the plan now' : `${now ? 'Change the plan' : 'Start'}${budget ? `, up to ${cr(budget)} a day` : ''}`, `data-co-plan="${id}" data-kind="${picked.id}" data-budget="${budget}"`, 'primary', same || (!now && !budget))}
      ${now ? button('Stop building', `data-co-plan="${id}" data-kind="" data-budget="0"`, 'ghost') : ''}</div>`;
}

// ---- The reserve fund

/** How many days of parts the reserve fund pays for, in all colonies that it reaches. */
export function fundDays(snap: SimStateSnapshot): number {
  const fund = snap.holdings.fund ?? 0;
  const aDay = snap.outposts.filter((o) => isTown(o) && o.governor && joinedToCradle(snap, o))
    .reduce((sum, o) => sum + partsPerDay(o) * RESOURCES[PART].basePrice * (TOWN.delivery.buysAt + freightShare(starById(snap.knownStars, o.systemId)?.distanceLY ?? 0)), 0);
  return fund > 0 && aDay > 0 && knows(snap, COLONIES.systems.research) ? fund / aDay : 0;
}

/** Putting credits aside for when the player is away, for the Empire screen. */
export function fundHtml(snap: SimStateSnapshot): string {
  const rules = COLONIES.systems;
  const fund = snap.holdings.fund ?? 0;
  if (!knows(snap, rules.research) && !fund) return `<p>${icon('ui_lock')} ${RESEARCH_TREE[rules.research as ResearchId].name} research lets you put credits aside for their parts.</p>`;
  const days = fundDays(snap);
  return `<div class="co-lines" data-testid="fund"><div class="co-line"><div><strong>Reserve fund</strong><small>${fund ? (days ? `Enough for about ${Math.floor(days)} days of parts` : 'No governor can use it yet') : 'Governors buy parts from it while you are away'}</small></div><span>${cr(fund)}</span></div></div>
    <div class="co-two">${button(`Put in ${cr(rules.fundStep)}`, `data-co-fund="${fund + rules.fundStep}"`, 'ghost', snap.player.credits < rules.fundStep || fund + rules.fundStep > rules.fundMost)}${button('Take it all back', 'data-co-fund="0"', 'ghost', !fund)}</div>`;
}

