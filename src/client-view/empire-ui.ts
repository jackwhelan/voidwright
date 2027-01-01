import { PROJECTS_BY_ID, projectShare } from '../sim-core/projects';
import { starById } from '../sim-core/galaxy';
import { moraleLoss, restingMorale, moraleMult } from '../sim-core/expedition';
import { COLONY_EVENTS, createProfile, planetSeed } from '../sim-core/planets';
import { researchEffect } from '../sim-core/research';
import { hydrateStarSystem } from '../sim-core/universe';
import { monumentsHtml } from './monument-ui';
import { renderDefenceHtml, renderRaidsHtml } from './raids-ui';
import { renderHomeHtml, homeKey } from './empire-home';
import { bindFleetEvents, renderFleetHtml } from './fleet-ui';
import { bindResearchEvents, renderResearchHtml, researchKey } from './research-ui';
import { bindStationsEvents, editedStation, renderStationsHtml, stopEditing } from './stations-ui';
import { pageHeadHtml } from './ui-kit';

export { bestTake, bindFleetCommissionEvents, fleetStateLabel, isDockedAtShipyard, renderFleetCommissionCardHtml, scrapSummary } from './fleet-ui';
import { RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { getOutpostDefenseModifiers, getStorageUsed, isSystemInRelayNetwork } from '../sim-core/empire';
import { createStarterStationGrid, getOutpostDeployCost, getOutpostUpgradeCost, getOutpostUpgradeMaxLevel, getSettlementCost, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { CARE, careStage, collapses, condition, deliveryPlan, freightShare, getDeliveryCost, holds, KEEPS, needs, PART, partsDays, partsPerDay, repairCost, shortText, staffed, TOWN } from '../sim-core/buildings';
import { COUNCILS, GOVERNORS } from '../sim-core/governors';
import { RULES } from '../sim-core/rules';
import type { AutomatedShipRole, GridTileType, LostColony, MultiplayerCommand, OutpostState, OutpostUpgradeTrack, ResearchId, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';

export type EmpireTab = 'summary' | 'outposts' | 'build' | 'research' | 'fleet' | 'monuments' | 'raids';

export interface EmpireUiState {
  /** The page. `summary` is the first. */
  tab: EmpireTab;
  /** The row that is open on it, such as `ship:` and an ID. */
  open: string | null;
  /** Folded parts that the player opened. */
  folds: Record<string, boolean>;
  /** All that needs the player is listed, not only the most urgent. */
  moreNeeds: boolean;
  /** The one of these that is there is brought into sight at the next redraw. */
  scrollTo: string[];
  /** A new station is being put together. */
  building: boolean;
  selectedBrush: GridTileType | 'erase';
  draftGrid: Record<string, GridTileType>;
  draftName: string;
  editingStructureId: string | null;
  confirmDecommStructId: string | null;
  /** The system and planet of the monument that the player has pressed Take it down for once. */
  confirmMonument: string | null;
  /** The waiting AI ship the player is choosing cargo from, before it is scrapped. */
  scrapShipId: string | null;
  /** The AI ship the fleet form is choosing a new job for. */
  jobShipId: string | null;
  /** The colony whose owner has pressed Let go once. */
  confirmLetGo: string | null;
  /** The colony a governor is being chosen for. */
  hiringFor: string | null;
  /** The choices made so far in each council, by colony, and the questions they belong to. */
  council: Record<string, { asked: string; choices: number[] }>;
  fleetRole: AutomatedShipRole;
  fleetHomeId: string;
  fleetTargetId: string;
  fleetTargetCustomized: boolean;
  fleetResource: ResourceId;
}

export function createInitialEmpireState(currentSystemId = 'core-0'): EmpireUiState {
  return {
    tab: 'summary',
    open: null,
    folds: {},
    moreNeeds: false,
    scrollTo: [],
    building: false,
    selectedBrush: 'reactor',
    draftGrid: createStarterStationGrid(),
    draftName: 'Frontier Relay Hub',
    editingStructureId: null,
    confirmDecommStructId: null,
    confirmMonument: null,
    confirmLetGo: null,
    scrapShipId: null,
    jobShipId: null,
    hiringFor: null,
    council: {},
    fleetRole: 'miner',
    fleetHomeId: currentSystemId,
    fleetTargetId: currentSystemId,
    fleetTargetCustomized: false,
    fleetResource: 'ferrite',
  };
}

/** Escapes all untrusted user or server text before HTML interpolation (strict XSS defense). */
export function escapeHtml(raw: string): string {
  return String(raw ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export function pooledCount(snap: SimStateSnapshot, rid: ResourceId, allowLocal: boolean): number {
  let total = snap.player.cargo[rid] ?? 0;
  if (!allowLocal) return total;
  const sysId = snap.currentSystemId;
  total += snap.warehouses[sysId]?.[rid] ?? 0;
  for (const op of snap.outposts) {
    if (op.systemId === sysId) total += op.storage[rid] ?? 0;
  }
  for (const st of snap.structures) {
    if (st.systemId === sysId) total += st.storage[rid] ?? 0;
  }
  return total;
}

export const formatHours = (sec: number) => (sec >= 3600 ? `${Math.floor(sec / 3600)} h ${Math.floor((sec % 3600) / 60)} min` : `${Math.max(1, Math.ceil(sec / 60))} min`);

/** One thing that a price is made of, and whether the player has it. */
export const priceLine = (what: string, need: number, have: number): string => `<li class="${have >= need ? 'is-met' : 'text-amber'}">${what}${have >= need ? '' : ` (you have ${Math.floor(have).toLocaleString()})`}</li>`;

const moraleLossCache = new Map<string, number>();
/** How fast morale falls on an outpost's planet, which never changes. */
function moraleLossAt(snap: SimStateSnapshot, op: OutpostState): number {
  let loss = moraleLossCache.get(op.planetId);
  if (loss === undefined) {
    const star = starById(snap.knownStars, op.systemId);
    const planet = star && hydrateStarSystem(star).planets.find((p) => p.id === op.planetId);
    if (!star || !planet) return 0;
    loss = moraleLoss(createProfile(planetSeed(star.seed, planet.id), planet, star.security));
    moraleLossCache.set(op.planetId, loss);
  }
  return loss;
}

/** How a colony gets its supplies by itself, and what it has of them. */
function renderDeliveryHtml(op: OutpostState, ly: number, joined: boolean): string {
  const plan = deliveryPlan(op);
  const toggle = (what: string, label: string, on: boolean) =>
    `<button type="button" class="vw-btn vw-btn-xs vw-btn-${on ? 'accent' : 'ghost'}" data-emp-delivery="${escapeHtml(op.id)}" data-what="${what}" aria-pressed="${on}">${label}</button>`;
  const has = needs(op).map((n) => `${escapeHtml(RESOURCES[n.id].name)} <span class="${n.met ? 'text-success' : 'text-amber'}">${n.met ? '✓' : `(${shortText(op, n.id)})`}</span>`).join(' · ');
  const freight = `${Math.round(freightShare(ly) * 100)}% of their value`;
  const cost = Math.round(getDeliveryCost(op, ly));
  const text = !joined ? 'No relays join this colony to Cradle Prime, so nothing can be sent. Bring supplies yourself.' : [
    plan.own && `Sent from your other warehouses that relays join. From Cradle Prime that costs ${freight}.`,
    plan.buy && `${plan.own ? 'What they lack is' : 'All of it is'} bought, for up to ${cost.toLocaleString()} cr an hour.`,
    !plan.own && !plan.buy && 'Nothing is sent. Bring supplies yourself.',
  ].filter(Boolean).join(' ');
  return `<div class="vw-mono-dim">Supplies: ${has}</div>
    <div class="vw-mono-dim">${text}</div>
    <div class="vw-btn-row">${toggle('own', `Send mine: ${plan.own ? 'on' : 'off'}`, plan.own)}${toggle('buy', `Buy the rest: ${plan.buy ? 'on' : 'off'}`, plan.buy)}${
      plan.buy ? toggle('keep', `Keep at least ${plan.keep.toLocaleString()} cr`, false) : ''}</div>`;
}

const signed = (n: number, unit = '') => `${n > 0 ? '+' : ''}${n}${unit}`;

/** The choices made so far, unless the governor asks something else by now. -1 is none. */
function councilChoices(op: OutpostState, st: EmpireUiState): number[] {
  const agenda = op.governor?.agenda ?? [];
  const made = st.council[op.id];
  return agenda.map((_, i) => (made?.asked === String(agenda) ? (made.choices[i] ?? -1) : -1));
}

export const daysText = (n: number) => `${Math.floor(n)} ${Math.floor(n) === 1 ? 'day' : 'days'}`;

/** How long a colony holds without its owner. */
export function holdsFor(snap: SimStateSnapshot, op: OutpostState) {
  const star = starById(snap.knownStars, op.systemId);
  const joined = star?.security === 'CORE' || isSystemInRelayNetwork(op.systemId, snap.relayLinks);
  const plan = deliveryPlan(op);
  // Buying goes on under a governor, as long as there are credits for a month of parts.
  const month = 30 * partsPerDay(op) * RESOURCES[PART].basePrice * (TOWN.delivery.buysAt + freightShare(star?.distanceLY ?? 0));
  return holds(op, partsDays(op, snap.outposts, snap.warehouses[op.systemId]?.[PART] ?? 0), joined && plan.buy && snap.player.credits - plan.keep >= month);
}

/** The parts a colony could be repaired with now. */
export const partsAt = (snap: SimStateSnapshot, op: OutpostState) =>
  (op.storage[PART] ?? 0) + (snap.warehouses[op.systemId]?.[PART] ?? 0) + (op.systemId === snap.currentSystemId ? (snap.player.cargo[PART] ?? 0) : 0);

export const joinedToCradle = (snap: SimStateSnapshot, op: OutpostState) =>
  starById(snap.knownStars, op.systemId)?.security === 'CORE' || isSystemInRelayNetwork(op.systemId, snap.relayLinks);

/** What becomes of a colony that is lost. */
const fate = (snap: SimStateSnapshot, op: OutpostState) => (collapses(op, joinedToCradle(snap, op)) ? 'fall into ruin' : 'declare itself independent');

/** Giving a colony up, which takes a second tap. */
function renderLetGoHtml(snap: SimStateSnapshot, op: OutpostState, st: EmpireUiState): string {
  if (!op.works || op.hex === undefined) return '';
  const id = escapeHtml(op.id);
  if (st.confirmLetGo !== op.id) return `<div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-letgo="${id}">Let this colony go</button></div>`;
  const ruin = collapses(op, joinedToCradle(snap, op));
  return `<div class="vw-colony-event"><p>${ruin ? 'Its people will leave and it falls into ruin.' : 'It will run itself from now on.'} You get what it has stored and half the goods in its buildings, in your warehouse there. You cannot undo this.</p>
    <div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-emp-letgo="${id}">Let ${escapeHtml(op.planetName)} go</button><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-letgo="">Keep it</button></div></div>`;
}

/** The job a colony that left has for its former owner today. */
export const jobText = (l: LostColony) => (l.job!.resourceId ? `bring ${l.job!.need} ${RESOURCES[l.job!.resourceId].name}` : `destroy ${l.job!.need} drones, anywhere outside the Core`) + (l.job!.done ? ` (${l.job!.done} done)` : '');

/** A colony's condition, what it lacks, and repairing it. */
export function renderCareHtml(snap: SimStateSnapshot, op: OutpostState): string {
  if (!op.works || op.hex === undefined) return '';
  const now = condition(op);
  const stage = careStage(op);
  const falls = op.noParts || op.noLeader;
  const cost = repairCost(op);
  const have = partsAt(snap, op);
  const store = (op.storage[PART] ?? 0) + (snap.warehouses[op.systemId]?.[PART] ?? 0);
  const { days, first } = holdsFor(snap, op);
  const does = [stage.output < 1 && `makes ${Math.round((1 - stage.output) * 100)}% less`, stage.wages === 0 ? 'pays no wages' : '', 'stuck' in stage && stage.stuck && 'nobody moves in'].filter(Boolean).join(', ');
  const why = [op.noParts && `it has no ${RESOURCES[PART].name}`, op.noLeader && (op.governor ? `${op.governor.name} waits for a council` : 'nobody is in charge')].filter(Boolean).join(' and ');
  const perDay = partsPerDay(op);
  const use = perDay > 0.65 ? `about ${Number(perDay.toFixed(1))} a day` : `one every ${Math.round(1 / perDay)} days`;
  return `<div data-testid="colony-care"><div class="vw-bar-track"><div class="vw-bar-fill ${now < 50 ? 'fill-red' : 'fill-teal'}" style="width:${now}%"></div></div>
    <div class="vw-mono-dim">Condition ${Math.floor(now)} · <span class="${now >= 75 ? 'text-success' : now >= 50 ? 'text-amber' : 'text-danger'}">${stage.name}${does ? `: ${does}` : ''}</span>${!falls && op.neglect ? ', getting better' : ''}</div>
    ${falls ? `<div class="vw-mono-dim text-danger">It is falling apart, because ${escapeHtml(why)}. At 0 it will ${fate(snap, op)}.</div>` : `<div class="vw-mono-dim">Holds ${daysText(days)} without you${first === 'parts' ? ', then parts run out' : op.governor ? `, then ${escapeHtml(op.governor.name)} needs a council` : ', then it needs someone in charge'}.</div>`}
    <div class="vw-mono-dim">${RESOURCES[PART].name}: ${store} stored, uses ${use}.</div>
    ${cost ? `<div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-emp-repair="${escapeHtml(op.id)}" ${have ? '' : 'disabled'}>${have >= cost ? `Repair now (${cost} parts)` : have ? `Repair as far as ${have} of ${cost} parts go` : `Repair now needs ${cost} parts`}</button></div>` : ''}</div>`;
}

/** Who runs the colony, the council that is due, and choosing someone else. */
function renderGovernorHtml(snap: SimStateSnapshot, op: OutpostState, st: EmpireUiState): string {
  if (!op.works || op.hex === undefined) return '';
  const id = escapeHtml(op.id);
  const span = (days: number) => `${days} days`;
  const g = op.governor;
  const def = g && GOVERNORS.types.find((t) => t.id === g.type);
  const ore = mostOre(op);
  const row = (html: string) => `<div class="vw-mono-dim">${html}</div>`;
  let html = '';
  if (g && def) {
    const left = def.everyDays - g.since;
    const unrest = def.unrestDays !== undefined && g.since > def.unrestDays;
    const asleep = def.sleepDays !== undefined && g.since > def.sleepDays;
    html += row(`${escapeHtml(g.name)}, ${def.name}${op.standIn ? ' while you are away' : ''} · <span class="${(op.margin ?? 0) < 0 ? 'text-amber' : 'text-success'}">${signed(op.margin ?? 0, '%')} ore, Food, data and wages</span>`.replace('>0% ', '>Usual '));
    if (unrest) html += row('<span class="text-danger">Unrest: the mines and Labs have stopped until you hold a council.</span>');
    else if (asleep) html += row('<span class="text-amber">Nobody moves here until you hold a council.</span>');
    else if (left < 0 && !def.sleepDays) html += row('<span class="text-amber">The council is late, and the colony earns less for it.</span>');
    if (left >= 0) html += row(`Council due in ${left >= 1 ? daysText(left) : formatHours(left * 86400)}${g.agenda?.length ? '' : `, and you can hold it from halfway`}${g.missed ? '. This one on time wins back the usual margin' : ''}.`);
    const agenda = (g.agenda ?? []).map((q) => COUNCILS[q]).filter(Boolean);
    if (agenda.length > 0 && agenda.length === g.agenda!.length) {
      const chosen = councilChoices(op, st);
      const picked = agenda.map((q, i) => q.choices[chosen[i]]).filter(Boolean);
      const credits = picked.reduce((sum, c) => sum + (c.credits ?? 0), 0);
      const oreCost = picked.reduce((sum, c) => sum + (c.ore ?? 0), 0);
      const cost = [credits && `${credits.toLocaleString()} cr`, oreCost && `${oreCost} ${ore.shortName}`].filter(Boolean).join(', ');
      const short = snap.player.credits < credits || (op.storage[ore.id] ?? 0) < oreCost;
      html += `<div class="vw-colony-event" data-testid="council"><div class="vw-card-title">Council with ${escapeHtml(g.name)}</div>${agenda.map((q, i) => `
        <p><strong>${escapeHtml(q.name)}.</strong> ${escapeHtml(q.text)}</p>
        ${q.choices.map((c, k) => {
          const price = [c.credits && `${c.credits.toLocaleString()} cr`, c.ore && `${c.ore} ${ore.shortName}`].filter(Boolean).join(', ');
          const does = [c.morale && `${signed(c.morale)} morale`, c.population && `${signed(c.population, '%')} people`,
            c.boost && `${signed(c.boost, '%')} mine output for ${span(GOVERNORS.boostDays)}`, c.data && `${signed(c.data)} Survey Data`].filter(Boolean).join(', ');
          return `<button type="button" class="vw-btn vw-btn-${chosen[i] === k ? 'accent' : 'ghost'} vw-council-choice" aria-pressed="${chosen[i] === k}" data-emp-council="${id}" data-question="${i}" data-choice="${k}">${chosen[i] === k ? '✓ ' : ''}${escapeHtml(c.label)}${price ? ` (${price})` : ''}<small>${does}</small></button>`;
        }).join('')}`).join('')}
        ${op.boostSec > 0 && picked.some((c) => c.boost) ? row(`This replaces the ${signed(op.boostPercent, '%')} mine output that is running.`) : ''}
        <button type="button" class="vw-btn vw-btn-amber vw-btn-full" data-emp-hold="${id}" ${picked.length < agenda.length || short ? 'disabled' : ''}>${
          picked.length < agenda.length ? 'Choose an answer to each' : short ? `You need ${cost}` : `Close the council${cost ? ` (${cost})` : ''}`}</button></div>`;
    }
  } else {
    html += row(`No governor. ${op.ownHand && op.margin ? `<span class="text-success">${signed(op.margin, '%')} output and wages, because you answered the last event.</span>` : 'You run it yourself.'}`);
  }
  const open = st.hiringFor === op.id;
  html += `<div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-hire="${id}" aria-expanded="${open}">${open ? 'Never mind' : g ? 'Change governor' : 'Choose a governor'}</button></div>`;
  if (!open) return html;
  const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
  const demanding = snap.outposts.filter((o) => o.governor && GOVERNORS.types.find((t) => t.id === o.governor!.type)?.trustStep).length;
  const bound = g && g.served < GOVERNORS.serveDays ? `after ${span(GOVERNORS.serveDays)} with the present one` : '';
  html += GOVERNORS.types.filter((t) => t.id !== g?.type).map((t) => {
    const why = t.research && !snap.unlockedResearch.includes(t.research as ResearchId) ? `needs ${RESEARCH_TREE[t.research as ResearchId].name}`
      : colonies < (t.colonies ?? 0) ? `from your third colony on`
      : t.trustStep && demanding >= GOVERNORS.mostDemanding ? `${GOVERNORS.mostDemanding} at most`
      : t.credits > 0 ? bound : '';
    const facts = [
      t.trustStep ? `${signed(t.margin, '%')} output and wages, up to ${signed(t.margin + t.trustMost!, '%')} with councils on time` : t.margin ? `${signed(t.margin, '%')} output and wages` : 'Usual output and wages',
      `Wants a council every ${span(t.everyDays)}`,
      `After ${span(t.leadDays)} without one, the colony starts to decline${t.fallPerDay ? `, ${t.fallPerDay / CARE.fallPerDay} times as fast as usual` : ''}`,
      t.trustStep ? `Late: no extra. After ${span(t.unrestDays!)}: unrest, and the mines stop` : t.lateStep ? `Late: down to -${t.lateMost}%` : `After ${span(t.sleepDays!)} nobody moves in any more`,
    ];
    return `<div class="vw-build-row"><div><strong>${t.name}</strong> <span class="vw-mono-dim">${t.word}</span>${facts.map((f) => row(`${f}.`)).join('')}${why ? `<div class="vw-mono-dim text-amber">Not yet: ${escapeHtml(why)}.</div>` : ''}</div>
      <button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-emp-appoint="${id}" data-kind="${t.id}" ${why || snap.player.credits < t.credits ? 'disabled' : ''}>${t.credits ? `${t.credits.toLocaleString()} cr` : 'Free'}</button></div>`;
  }).join('') + row(`Each is paid ${GOVERNORS.payPerHour} cr an hour out of the colony's wages.`);
  if (g) html += `<div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-appoint="${id}" data-kind="" ${bound ? 'disabled' : ''}>Run it yourself${bound ? ` (${bound})` : ''}</button></div>`;
  return html;
}

/** The ore a colony has most of, which pays for some choices. */
const mostOre = (op: OutpostState) => RESOURCE_LIST.filter((r) => r.group === 'ore').reduce((best, r) => ((op.storage[r.id] ?? 0) > (op.storage[best.id] ?? 0) ? r : best), RESOURCES[op.primaryResource]);

/** Morale, and any decision the colony is waiting for. */
function renderColonyHtml(snap: SimStateSnapshot, op: OutpostState, st: EmpireUiState): string {
  const boost = op.boostSec > 0 ? ` · output ${op.boostPercent > 0 ? '+' : ''}${op.boostPercent}% for ${formatHours(op.boostSec)}` : '';
  const work = Math.round(moraleMult(op) * 100);
  const rest = restingMorale(op);
  const drift = op.morale > rest + 0.5 ? `, falls ${moraleLossAt(snap, op).toFixed(1)} an hour towards ${rest}` : op.morale < rest - 0.5 ? `, rises towards ${rest}` : '';
  let html = `${renderCareHtml(snap, op)}
    <div class="vw-bar-track"><div class="vw-bar-fill ${op.morale < 45 ? 'fill-red' : 'fill-teal'}" style="width:${op.morale}%"></div></div>
    <div class="vw-mono-dim">Morale ${Math.floor(op.morale)} (work at ${work}%${drift}) · people come ${op.siteGrowth}% as fast here${boost}</div>`;
  if (op.event) {
    const e = COLONY_EVENTS[op.event.id];
    const ore = mostOre(op);
    html += `
      <div class="vw-colony-event" data-testid="colony-event">
        <div class="vw-card-title">${escapeHtml(e.name)} <span class="vw-mono-dim">${formatHours(op.event.secLeft)} to answer</span></div>
        <p>${escapeHtml(e.text)}</p>
        <div class="vw-btn-row">${e.choices
          .map((c, i) => {
            const cost = [c.credits && `${c.credits.toLocaleString()} cr`, c.ore && `${c.ore} ${ore.shortName}`].filter(Boolean).join(', ');
            const short = snap.player.credits < (c.credits ?? 0) || (op.storage[ore.id] ?? 0) < (c.ore ?? 0);
            return `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-emp-event="${escapeHtml(op.id)}" data-choice="${i}" ${short ? 'disabled' : ''}>${escapeHtml(c.label)}${cost ? ` (${cost})` : ''}</button>`;
          })
          .join('')}</div>
      </div>`;
  }
  return html + renderGovernorHtml(snap, op, st) + renderLetGoHtml(snap, op, st);
}

/** The page of colonies and outposts. */
export function renderColoniesHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const star = snap.activeSystem.star;
  const buildCost = researchEffect(snap.unlockedResearch, 'buildCost');
  const canDeploy = snap.unlockedResearch.includes('outpost_automation');
  const deployCost = getOutpostDeployCost(star.security);
  const unsettled = snap.activeSystem.planets.filter(
    (pl) => !snap.outposts.some((o) => o.planetId === pl.id),
  );

  const deployCards = unsettled.length
    ? `<div class="vw-card">
        <div class="vw-card-title">Deploy in ${escapeHtml(star.name)} ${!canDeploy ? '<span class="vw-tag tag-warn">Needs Tech</span>' : ''}</div>
        ${unsettled
          .map(
            (pl) => `
          <div class="vw-list-row">
            <div>
              <strong>${escapeHtml(pl.name)}</strong> <span class="vw-mono-dim">${escapeHtml(pl.classification)} · ${(pl.richness * 100).toFixed(0)}%</span>
              <div class="vw-mono-dim">${RESOURCES[pl.primaryResource].shortName} / ${RESOURCES[pl.secondaryResource].shortName}</div>
            </div>
            <button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-emp-deploy="${escapeHtml(pl.id)}" ${!canDeploy || snap.player.credits < deployCost ? 'disabled' : ''}>Deploy (${deployCost.toLocaleString()} cr)</button>
          </div>`,
          )
          .join('')}
      </div>`
    : '';

  const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
  const outpostCards = snap.outposts
    .map((op) => {
      const opStar = starById(snap.knownStars, op.systemId);
      const inSystem = op.systemId === star.id;
      const used = getStorageUsed(op.storage);
      const pct = Math.min(100, Math.round((used / Math.max(1, op.storageCapacity)) * 100));
      const defMods = getOutpostDefenseModifiers(op, opStar);
      const upgBtn = (track: OutpostUpgradeTrack, label: string, lvl: number) => {
        const max = getOutpostUpgradeMaxLevel(track);
        if (lvl >= max) return `<span class="vw-tag tag-safe">${label} MAX</span>`;
        const c = getOutpostUpgradeCost(track, lvl, op.buildPercent, buildCost);
        return `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-upg="${escapeHtml(op.id)}:${track}" ${snap.player.credits < c ? 'disabled' : ''}>${label} L${lvl + 1} (${c.toLocaleString()})</button>`;
      };

      return `
        <div class="vw-card">
          <div class="vw-card-head">
            <div>
              <div class="vw-card-title">${escapeHtml(op.planetName)} <span class="vw-badge ${op.tier === 'colony' ? 'badge-safe' : 'badge-warn'}">${op.tier === 'colony' ? (op.works ? TOWN.stages[op.stage ?? 0].name.toUpperCase() : 'COLONY') : 'OUTPOST'}</span></div>
              <div class="vw-mono-dim">${escapeHtml(op.systemName)} · ${RESOURCES[op.primaryResource].shortName}/${RESOURCES[op.secondaryResource].shortName} · Richness ${(op.richness * 100).toFixed(0)}%${defMods.orbitalTurretDps > 0 ? ` · ${defMods.orbitalTurretDps} DPS` : ''}</div>
            </div>
            ${op.tier === 'colony' ? `<span class="text-success vw-mono-dim">POP ${Math.floor(op.population)}</span>` : ''}
          </div>
          <div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${pct}%"></div></div>
          <div class="vw-mono-dim">Storage: ${used} / ${op.storageCapacity} m³${op.fuelCapacity > 0 ? ` · Fuel Depot: ${Math.floor(op.fuelStock)} / ${op.fuelCapacity}` : ''}</div>
          ${op.works && op.tier === 'colony' ? `<div class="vw-mono-dim">${op.buildings?.length ?? 0} buildings · power ${op.works.powerUsed} / ${op.works.powerMade} · ${Math.round(staffed(op) * 100)}% of jobs filled</div>` : ''}
          ${renderDefenceHtml(snap, op.id, op.tier, escapeHtml)}
          ${op.project && PROJECTS_BY_ID[op.project.kind] ? `<div class="vw-mono-dim">Grand project: ${escapeHtml(PROJECTS_BY_ID[op.project.kind].name)}, ${op.project.done ? 'finished' : `${Math.floor(projectShare(op.project) * 100)}% paid for`}</div>` : ''}
          ${op.tier === 'colony' ? renderColonyHtml(snap, op, st) : ''}
          ${op.hex !== undefined && op.works ? renderDeliveryHtml(op, opStar?.distanceLY ?? 0, opStar?.security === 'CORE' || isSystemInRelayNetwork(op.systemId, snap.relayLinks)) : ''}
          <div class="vw-btn-row">
            ${inSystem ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-emp-collect="${escapeHtml(op.id)}">Collect Ore</button>` : ''}
            ${inSystem && op.refineryLevel > 0 ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-refuel="${escapeHtml(op.id)}">Refuel</button>` : ''}
            ${op.tier === 'colony' && op.works ? '' : `${upgBtn('extractor', 'Ext', op.extractorLevel)}
            ${upgBtn('refinery', 'Ref', op.refineryLevel)}
            ${upgBtn('defense', 'Def', op.defenseLevel)}`}
            ${op.hex === undefined || inSystem ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-emp-planet="${escapeHtml(op.planetId)}" ${inSystem ? '' : 'disabled title="Fly there first"'}>${op.hex !== undefined ? 'Build' : op.tier === 'colony' ? 'Surface' : `Found colony (${getSettlementCost(op.buildPercent, buildCost, colonies, opStar?.distanceLY ?? 0).toLocaleString()})`}</button>` : ''}
          </div>
        </div>`;
    })
    .join('');

  const { administration, outposts: fee, unpaid } = snap.holdings;
  const costs = [
    administration > 0 && `Administration of ${colonies} colonies: <strong>${Math.round(administration).toLocaleString()} cr an hour</strong>.`,
    fee > 0 && `Outposts after your first ${RULES.outpost.freeCount}: <strong>${Math.round(fee).toLocaleString()} cr an hour</strong>.`,
  ].filter(Boolean).join(' ');
  const limits = `${unpaid ? `<div class="vw-card"><strong class="text-danger">You cannot pay for all your holdings. Those after your first ${RULES.colony.freeCount} colonies and ${RULES.outpost.freeCount} outposts have stopped until you can.</strong></div>` : ''}
    ${costs ? `<p class="vw-muted-note">${costs}</p>` : ''}<p class="vw-muted-note">Outposts look after themselves but dig little. A colony grows with what you build in it, and its people sometimes ask you to decide something.</p>`;
  return limits + deployCards + (outpostCards || '<p class="vw-muted-note">No planetary outposts deployed yet. Research "Automated Extraction Rigs" in Tech and deploy on any planet.</p>');
}

/** Which page is open, so that a new one starts at its top. */
export const empirePage = (snap: SimStateSnapshot, st: EmpireUiState): string => `${st.tab}:${st.tab === 'build' && (st.building || editedStation(snap, st) !== null)}`;

/** Opens a page with everything on it folded. */
export function goTab(st: EmpireUiState, tab: EmpireTab): void {
  if (tab !== 'build') stopEditing(st);
  Object.assign(st, { tab, open: null, moreNeeds: false, confirmDecommStructId: null, scrapShipId: null, jobShipId: null, confirmMonument: null, confirmLetGo: null });
}

/** One step back: from the builder to the stations, from a page to the first. False if that is where the player is. */
export function empireBack(snap: SimStateSnapshot, st: EmpireUiState): boolean {
  if (st.tab === 'summary') return false;
  if (st.tab === 'build' && (st.building || editedStation(snap, st))) {
    stopEditing(st);
    return true;
  }
  goTab(st, 'summary');
  return true;
}

/** What decides the look of the screen, so that it is only redrawn when that changes. */
export function empireKey(snap: SimStateSnapshot, st: EmpireUiState): string {
  return JSON.stringify([
    { ...st, draftName: '', scrollTo: 0 },
    Math.floor(snap.player.credits), snap.currentSystemId, snap.player.dockedStationId, snap.player.cargo, snap.warehouses, snap.unlockedResearch, snap.holdings,
    snap.structures.map((s) => [s.id, Math.round(s.shield), s.storageCapacity, getStorageUsed(s.storage), s.raided?.slower]),
    snap.fleetUnpaid, snap.fleetShips.map((f) => [f.id, f.state, Math.round(f.cycleProgress * 10), getStorageUsed(f.cargo)]),
    researchKey(snap), homeKey(snap),
    snap.raids && [snap.raids.raids.map((r) => [r.id, r.points, r.arrived, r.wave, Math.ceil(r.secLeft / 60)]), snap.raids.reports.length, snap.raids.nextMin, snap.raids.holdings],
    snap.multiplayer?.sharedStructures.filter((s) => s.ownerId === snap.multiplayer?.playerId).map((s) => [s.id, s.accessMode, s.tollCredits]),
    st.tab === 'monuments' && [snap.monuments, snap.expedition?.planetId],
    snap.milestones.map((m) => m.done),
    snap.outposts.map((o) => `${o.id}:${o.tier}:${o.extractorLevel}:${o.refineryLevel}:${o.defenseLevel}:${o.stage}:${o.works?.levels}:${o.roads?.length}:${JSON.stringify(o.project ?? '')}:${Math.floor(o.population)}:${Math.floor(o.morale)}:${o.event?.id ?? ''}:${Math.floor((o.event?.secLeft ?? 0) / 60)}:${o.boostSec > 0}:${o.margin ?? 0}:${o.governor ? `${o.governor.type}:${o.governor.agenda}:${o.governor.missed}:${Math.floor(o.governor.since * 1440)}` : ''}:${Math.floor(o.neglect ?? 0)}:${o.noParts}:${o.noLeader}:${Boolean(o.standIn)}:${Object.values(o.delivery ?? {})}:${Object.keys(o.supplied ?? {})}:${Object.values(o.short ?? {})}:${o.hex ?? ''}:${Object.values(o.storage).join(',')}`),
  ]);
}

/** The whole screen: its first page, or the page of one area. */
export function renderEmpireBodyHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const head = (title: string, sub: string) => pageHeadHtml(title, sub, 'data-emp-back');
  const page = {
    summary: () => renderHomeHtml(snap, st),
    outposts: () => head('Colonies and outposts', '') + renderColoniesHtml(snap, st),
    build: () => renderStationsHtml(snap, st),
    research: () => renderResearchHtml(snap, st),
    fleet: () => renderFleetHtml(snap, st),
    monuments: () => monumentsHtml(snap, st),
    raids: () => head('Drone raids', 'On what you own outside the Core') + renderRaidsHtml(snap, escapeHtml),
  }[st.tab]();
  return `<div class="vw-emp-body">${page}</div>`;
}

export function bindEmpireEvents(
  container: HTMLElement,
  snap: SimStateSnapshot,
  st: EmpireUiState,
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
  rerender: () => void,
  openPlanet: (planetId: string, monument?: string) => void,
  leave: { showOnMap: (systemId: string) => void; close: () => void } = { showOnMap: () => {}, close: () => {} },
): void {
  container.querySelectorAll<HTMLButtonElement>('[data-monument-space]').forEach((btn) => {
    btn.addEventListener('click', () => dispatch({ type: 'BUILD_MONUMENT', kind: btn.dataset.monumentSpace! }));
  });
  container.querySelectorAll<HTMLButtonElement>('[data-monument-colony]').forEach((btn) => {
    btn.addEventListener('click', () => openPlanet(btn.dataset.planet!, btn.dataset.monumentColony!));
  });
  container.querySelectorAll<HTMLButtonElement>('[data-monument-down]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const planetId = btn.dataset.monumentDown!;
      const key = `${snap.currentSystemId}:${planetId}`;
      if (st.confirmMonument === key) dispatch({ type: 'REMOVE_MONUMENT', outpostId: snap.outposts.find((o) => o.planetId === planetId)?.id });
      st.confirmMonument = st.confirmMonument === key ? null : key;
      rerender();
    });
  });
  const on = (selector: string, run: (data: DOMStringMap) => void) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((btn) =>
      btn.addEventListener('click', () => {
        run(btn.dataset);
        rerender();
      }),
    );
  on('[data-emp-tab]', (d) => goTab(st, d.empTab as EmpireTab));
  on('[data-emp-back]', () => empireBack(snap, st));
  on('[data-emp-open]', (d) => {
    const was = st.open === d.empOpen || d.empOpen === `ship:${st.jobShipId}` || d.empOpen === `ship:${st.scrapShipId}`;
    Object.assign(st, { open: was ? null : d.empOpen!, confirmDecommStructId: null, jobShipId: null, scrapShipId: null });
  });
  on('[data-emp-more]', () => (st.moreNeeds = !st.moreNeeds));
  on('[data-emp-project]', (d) => {
    goTab(st, 'research');
    st.open = `res:${d.empProject}`;
    st.scrollTo = [`[data-emp-open="res:${d.empProject}"]`];
  });
  on('[data-emp-ship]', (d) => {
    goTab(st, 'fleet');
    st.open = `ship:${d.empShip}`;
    st.scrollTo = [`[data-emp-open="ship:${CSS.escape(d.empShip!)}"]`];
  });
  on('[data-emp-colony]', (d) => {
    goTab(st, 'outposts');
    st.scrollTo = ['council', 'event', 'repair', 'letgo'].map((what) => `[data-emp-${what}="${CSS.escape(d.empColony!)}"]`);
  });
  on('[data-emp-buy]', (d) => {
    const op = snap.outposts.find((o) => o.id === d.empBuy);
    if (op) dispatch({ type: 'SET_DELIVERY', outpostId: op.id, own: deliveryPlan(op).own, buy: true, keep: deliveryPlan(op).keep });
  });
  container.querySelectorAll<HTMLDetailsElement>('[data-fold]').forEach((d) => d.addEventListener('toggle', () => (st.folds[d.dataset.fold!] = d.open)));
  container.querySelectorAll<HTMLButtonElement>('[data-emp-map]').forEach((btn) => btn.addEventListener('click', () => leave.showOnMap(btn.dataset.empMap!)));
  container.querySelector('[data-emp-close]')?.addEventListener('click', () => leave.close());
  container.querySelector('[data-emp-goals]')?.addEventListener('click', () => window.dispatchEvent(new CustomEvent('vw-open-goals')));
  if (st.scrollTo.length) {
    const at = st.scrollTo.map((x) => container.querySelector(x)).find(Boolean);
    st.scrollTo = [];
    (at?.closest('.vw-card') ?? at)?.scrollIntoView({ block: 'start' });
  }

  container.querySelectorAll<HTMLButtonElement>('[data-emp-deploy]').forEach((btn) => {
    btn.addEventListener('click', () => {
      dispatch({ type: 'DEPLOY_OUTPOST', planetId: btn.dataset.empDeploy! });
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-collect]').forEach((btn) => {
    btn.addEventListener('click', () => {
      dispatch({ type: 'COLLECT_OUTPOST', outpostId: btn.dataset.empCollect! });
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-refuel]').forEach((btn) => {
    btn.addEventListener('click', () => {
      dispatch({ type: 'REFUEL_AT_OUTPOST', outpostId: btn.dataset.empRefuel! });
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-upg]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const [outpostId, upgrade] = btn.dataset.empUpg!.split(':');
      dispatch({ type: 'UPGRADE_OUTPOST', outpostId, upgrade: upgrade as OutpostUpgradeTrack });
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-delivery]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const op = snap.outposts.find((o) => o.id === btn.dataset.empDelivery);
      if (!op) return;
      const plan = { ...deliveryPlan(op) };
      const what = btn.dataset.what;
      if (what === 'keep') plan.keep = KEEPS[(KEEPS.indexOf(plan.keep) + 1) % KEEPS.length];
      dispatch({
        type: 'SET_DELIVERY',
        outpostId: op.id,
        own: what === 'own' ? !plan.own : plan.own,
        buy: what === 'buy' ? !plan.buy : plan.buy,
        keep: plan.keep,
      });
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-planet]').forEach((btn) => {
    btn.addEventListener('click', () => openPlanet(btn.dataset.empPlanet!));
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-event]').forEach((btn) => {
    btn.addEventListener('click', () => {
      dispatch({ type: 'RESOLVE_COLONY_EVENT', outpostId: btn.dataset.empEvent!, choice: Number(btn.dataset.choice) });
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-repair]').forEach((btn) => {
    btn.addEventListener('click', () => {
      // The biggest first, in case the parts of a system don't reach for all.
      const worn = snap.outposts.filter((o) => (btn.dataset.empRepair === 'all' ? o.tier === 'colony' && o.works && repairCost(o) > 0 && partsAt(snap, o) > 0 : o.id === btn.dataset.empRepair));
      worn.sort((a, b) => b.population - a.population).forEach((o) => dispatch({ type: 'REPAIR_COLONY', outpostId: o.id }));
      rerender();
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-mend]').forEach((btn) => {
    btn.addEventListener('click', () => {
      dispatch({ type: 'REPAIR_HOLDING', holdingId: btn.dataset.empMend! });
      rerender();
    });
  });
  container.querySelector('[data-emp-raids-read]')?.addEventListener('click', () => {
    dispatch({ type: 'CLOSE_RAID_REPORTS' });
    rerender();
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-away]').forEach((btn) => {
    btn.addEventListener('click', () => {
      dispatch({ type: btn.dataset.empAway as 'GO_AWAY' | 'COME_BACK' });
      rerender();
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-letgo]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.empLetgo!;
      if (id && st.confirmLetGo === id) dispatch({ type: 'LET_GO', outpostId: id });
      st.confirmLetGo = st.confirmLetGo === id ? null : id || null;
      rerender();
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-hire]').forEach((btn) => {
    btn.addEventListener('click', () => {
      st.hiringFor = st.hiringFor === btn.dataset.empHire ? null : btn.dataset.empHire!;
      rerender();
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-appoint]').forEach((btn) => {
    btn.addEventListener('click', () => {
      st.hiringFor = null;
      dispatch({ type: 'APPOINT_GOVERNOR', outpostId: btn.dataset.empAppoint!, governor: btn.dataset.kind! });
      rerender();
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-council]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const op = snap.outposts.find((o) => o.id === btn.dataset.empCouncil);
      if (!op) return;
      const choices = [...councilChoices(op, st)];
      choices[Number(btn.dataset.question)] = Number(btn.dataset.choice);
      st.council[op.id] = { asked: String(op.governor?.agenda), choices };
      rerender();
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-emp-hold]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const op = snap.outposts.find((o) => o.id === btn.dataset.empHold);
      if (!op) return;
      dispatch({ type: 'HOLD_COUNCIL', outpostId: op.id, choices: councilChoices(op, st) });
      delete st.council[op.id]; // the same questions may come back one day
      rerender();
    });
  });

  bindResearchEvents(container, snap, dispatch, rerender);
  bindStationsEvents(container, snap, st, dispatch, rerender);
  bindFleetEvents(container, snap, st, dispatch, rerender);
}
