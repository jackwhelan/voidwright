import { PROJECTS_BY_ID, projectShare } from '../sim-core/projects';
import { starById } from '../sim-core/galaxy';
import { chartedStars } from './starmap';
import { moraleLoss, restingMorale, moraleMult } from '../sim-core/expedition';
import { COLONY_EVENTS, createProfile, planetSeed } from '../sim-core/planets';
import { researchEffect } from '../sim-core/research';
import { hydrateStarSystem } from '../sim-core/universe';
import { monumentsHtml } from './monument-ui';
import { FLEET_ICONS, icon } from './icons';
import { renderDefenceHtml, renderRaidsHtml } from './raids-ui';
import { bindResearchEvents, renderResearchHtml } from './research-ui';
import { getReserveMax } from '../sim-core/exchange';
import { RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import {
  getOutpostDefenseModifiers,
  getStorageUsed,
  hasSystemMarket,
  hasSystemShipyard,
  isResourceMineableInSystem,
  isSystemInRelayNetwork,
} from '../sim-core/empire';
import {
  computeGridUpgradeDeltaCost,
  computeStructureSalvageRefund,
  gridKey,
  validateModularGrid,
} from '../sim-core/modular';
import {
  createJumpRelayPresetGrid,
  createStarterStationGrid,
  FLEET_RESEARCH,
  FLEET_SHIP_DEFS,
  getOutpostDeployCost,
  getOutpostUpgradeCost,
  getOutpostUpgradeMaxLevel,
  getSettlementCost,
  GRID_CENTER,
  GRID_SIZE,
  GRID_TILE_LIST,
  GRID_TILES,
  RESEARCH_LIST,
  RESEARCH_TREE,
} from '../sim-core/phase1-catalog';
import { formatEta } from '../sim-core/queries';
import { CARE, careStage, collapses, condition, deliveryPlan, freightShare, getDeliveryCost, holds, KEEPS, needs, PART, partsDays, partsPerDay, repairCost, shortText, staffed, TOWN } from '../sim-core/buildings';
import { COUNCILS, GOVERNORS } from '../sim-core/governors';
import { RULES } from '../sim-core/rules';
import { plainNameNote, whyNoWriting } from './forms';
import type {
  AutomatedShip,
  AutomatedShipRole,
  GridTileType,
  LostColony,
  OutpostState,
  OutpostUpgradeTrack,
  ResearchId,
  ResourceId,
  SimCommand,
  SimStateSnapshot,
} from '../sim-core/types';

export type EmpireTab = 'summary' | 'outposts' | 'build' | 'research' | 'fleet' | 'monuments';

export interface EmpireUiState {
  tab: EmpireTab;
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

export function isDockedAtShipyard(snap: SimStateSnapshot): boolean {
  const id = snap.player.dockedStationId;
  if (!id) return false;
  if (snap.activeSystem.stations.some((s) => s.id === id)) return true;
  if (snap.multiplayer?.sharedStructures?.some((s) => s.id === id && s.hasShipyard)) return true;
  if (snap.structures.some((s) => s.id === id && s.hasShipyard)) return true;
  return false;
}

function resolveFleetFormOptions(snap: SimStateSnapshot, st: EmpireUiState) {
  const star = snap.activeSystem.star;
  const rawCharted = chartedStars(snap).sort((a, b) => a.distanceLY - b.distanceLY);
  const charted = rawCharted.length > 0 ? rawCharted : [star];
  const allMarketStructures = [
    ...snap.structures,
    ...(snap.multiplayer?.sharedStructures ?? []).filter((s) => s.accessMode === 'PUBLIC'),
  ];
  const marketStars = charted.filter((s) => hasSystemMarket(s.id, snap.knownStars, allMarketStructures));
  const homeChoices = marketStars.length > 0 ? marketStars : charted;
  const targetId =
    st.fleetTargetCustomized && charted.some((s) => s.id === st.fleetTargetId)
      ? st.fleetTargetId
      : star.id;
  const homeId = homeChoices.some((s) => s.id === st.fleetHomeId) ? st.fleetHomeId : homeChoices[0].id;
  const targetStar = starById(snap.knownStars, targetId) ?? star;
  const validResources = RESOURCE_LIST.filter((r) =>
    st.fleetRole === 'miner'
      ? isResourceMineableInSystem(r.id, targetStar) && (getReserveMax(targetStar)[r.id] ?? 0) > 0
      : r.id !== 'relic',
  );
  const resourceId = validResources.some((r) => r.id === st.fleetResource)
    ? st.fleetResource
    : (validResources[0]?.id ?? 'ferrite');
  return { charted, homeChoices, targetId, homeId, targetStar, validResources, resourceId };
}

export const formatHours = (sec: number) => (sec >= 3600 ? `${Math.floor(sec / 3600)} h ${Math.floor((sec % 3600) / 60)} m` : `${Math.max(1, Math.ceil(sec / 60))} m`);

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

const daysText = (n: number) => `${Math.floor(n)} ${Math.floor(n) === 1 ? 'day' : 'days'}`;

/** How long a colony holds without its owner. */
function holdsFor(snap: SimStateSnapshot, op: OutpostState) {
  const star = starById(snap.knownStars, op.systemId);
  const joined = star?.security === 'CORE' || isSystemInRelayNetwork(op.systemId, snap.relayLinks);
  const plan = deliveryPlan(op);
  // Buying goes on under a governor, as long as there are credits for a month of parts.
  const month = 30 * partsPerDay(op) * RESOURCES[PART].basePrice * (TOWN.delivery.buysAt + freightShare(star?.distanceLY ?? 0));
  return holds(op, partsDays(op, snap.outposts, snap.warehouses[op.systemId]?.[PART] ?? 0), joined && plan.buy && snap.player.credits - plan.keep >= month);
}

/** The parts a colony could be repaired with now. */
const partsAt = (snap: SimStateSnapshot, op: OutpostState) =>
  (op.storage[PART] ?? 0) + (snap.warehouses[op.systemId]?.[PART] ?? 0) + (op.systemId === snap.currentSystemId ? (snap.player.cargo[PART] ?? 0) : 0);

const joinedToCradle = (snap: SimStateSnapshot, op: OutpostState) =>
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

/** Colonies that neglect took, and what can be done about it. */
function renderLostHtml(snap: SimStateSnapshot): string {
  const job = (l: LostColony) => (l.blocked ? 'It can\'t come back while you have another colony on that planet.' : l.job && l.job.done < l.job.need ? `Today: ${jobText(l)}.` : `The next job comes in ${l.job?.hoursLeft ?? 0} h.`);
  return (snap.holdings.lost ?? []).map((l) => `<div class="vw-card" data-testid="lost"><div class="vw-card-title text-danger">You lost ${escapeHtml(l.planetName)}</div>
    <div class="vw-mono-dim">${escapeHtml(l.systemName)} · ${l.name ? `It runs itself now, and calls itself ${escapeHtml(l.name)}. Earn its trust to win it back: ${daysText(l.daysLeft)} left.` : `It lies in ruins. For ${daysText(l.daysLeft)} more, only you can settle on them, at ${CARE.claimShare * 100}% of the price.`}</div>${l.name && l.job ? `<div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${l.trust ?? 0}%"></div></div><div class="vw-mono-dim">Trust ${l.trust ?? 0} of 100. ${job(l)}${l.blocked || l.systemId === snap.currentSystemId ? '' : ` Fly to ${escapeHtml(l.systemName)} to bring goods.`}</div>` : ''}${l.systemId === snap.currentSystemId ? `<div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-emp-planet="${escapeHtml(l.planetId)}">See the planet</button></div>` : ''}</div>`).join('');
}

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

/** How long all colonies hold without their owner, and one button to repair them. */
function renderHoldsHtml(snap: SimStateSnapshot): string {
  const colonies = snap.outposts.filter((o) => o.tier === 'colony' && o.works && o.hex !== undefined);
  if (!colonies.length) return renderLostHtml(snap);
  const falling = colonies.filter((o) => o.noParts || o.noLeader);
  const worn = colonies.filter((o) => repairCost(o) > 0);
  const next = colonies.filter((o) => !falling.includes(o)).map((op) => ({ op, ...holdsFor(snap, op) })).sort((a, b) => a.days - b.days)[0];
  const cost = worn.reduce((sum, o) => sum + repairCost(o), 0);
  const worst = [...worn].sort((a, b) => condition(a) - condition(b))[0];
  const away = colonies.some((o) => o.standIn);
  const caretaker = GOVERNORS.types.find((t) => t.id === 'caretaker')!;
  const canLeave = snap.unlockedResearch.includes(caretaker.research as ResearchId) && colonies.some((o) => o.governor?.type !== 'caretaker');
  const leaving = away
    ? `<div class="vw-mono-dim">Caretakers look after your colonies while you are away.</div><div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-emp-away="COME_BACK">I'm back</button></div>`
    : canLeave ? `<div class="vw-mono-dim">Going away? A free Caretaker can run each colony for up to ${caretaker.leadDays} days, as long as it has parts, for ${-caretaker.margin}% less output. Your governors return when you do.</div><div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-away="GO_AWAY">I'm going away</button></div>` : '';
  return `${renderLostHtml(snap)}<div class="vw-card" data-testid="holds">${falling.length ? `<div class="vw-card-title text-danger">Falling apart: ${falling.map((o) => escapeHtml(o.planetName)).join(', ')}</div>` : ''}
    ${next ? `<div class="vw-card-title">${falling.length ? 'The others' : colonies.length > 1 ? 'Your colonies' : 'Your colony'} can run ${daysText(next.days)} without you</div>${colonies.length > 1 ? `<div class="vw-mono-dim">${escapeHtml(next.op.planetName)} is the first to need you.</div>` : ''}` : ''}
    ${worst ? `<div class="vw-mono-dim">${escapeHtml(worst.planetName)} is ${worn.length > 1 ? 'the most run-down' : 'run-down'}: condition ${Math.floor(condition(worst))}, ${careStage(worst).name.toLowerCase()}.</div>` : ''}
    <div class="vw-btn-row">${worn.length ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-emp-repair="all" ${worn.some((o) => partsAt(snap, o)) ? '' : 'disabled'}>Repair ${worn.length > 1 ? 'all' : ''} (${cost} parts)</button>` : ''}<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-tab="outposts">See colonies</button></div>${leaving}</div>`;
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

export const fleetStateLabel = (s: AutomatedShip): string =>
  s.state === 'recalled' ? 'FLYING HOME' : s.state === 'parked' ? 'WAITING AT HOME' : s.state.toUpperCase();

const freeHold = (snap: SimStateSnapshot) => Math.max(0, snap.stats.cargoCapacity - getStorageUsed(snap.player.cargo));

/** As much of an AI ship's cargo as fits in the hold, the dearest for its size first. */
export function bestTake(snap: SimStateSnapshot, ship: AutomatedShip): Partial<Record<ResourceId, number>> {
  let free = freeHold(snap);
  const take: Partial<Record<ResourceId, number>> = {};
  for (const r of [...RESOURCE_LIST].sort((a, b) => b.basePrice / b.volumePerUnit - a.basePrice / a.volumePerUnit)) {
    const n = Math.min(ship.cargo[r.id] ?? 0, Math.floor((free + 1e-9) / r.volumePerUnit));
    if (n > 0) take[r.id] = n;
    free -= n * r.volumePerUnit;
  }
  return take;
}

/** What a choice of cargo means, and whether it can be done. */
export function scrapSummary(snap: SimStateSnapshot, ship: AutomatedShip, take: Partial<Record<ResourceId, number>>): { text: string; ok: boolean } {
  const aboard = RESOURCE_LIST.filter((r) => (ship.cargo[r.id] ?? 0) > 0);
  if (aboard.some((r) => !Number.isInteger(take[r.id] ?? 0) || (take[r.id] ?? 0) < 0 || (take[r.id] ?? 0) > ship.cargo[r.id]!)) {
    return { text: 'Choose whole numbers, up to what is aboard.', ok: false };
  }
  const free = freeHold(snap);
  const used = getStorageUsed(take);
  const room = `Takes ${used.toFixed(1)} of ${free.toFixed(1)} m³ free in your hold.`;
  if (used > free + 1e-9) return { text: `${room} That is too much.`, ok: false };
  const lost = aboard.filter((r) => ship.cargo[r.id]! > (take[r.id] ?? 0)).map((r) => `${ship.cargo[r.id]! - (take[r.id] ?? 0)} ${r.name}`);
  return { text: `${room} ${lost.length > 0 ? `Destroyed with the ship: ${lost.join(', ')}.` : 'Nothing is lost.'}`, ok: true };
}

function renderScrapHtml(snap: SimStateSnapshot, ship: AutomatedShip): string {
  const aboard = RESOURCE_LIST.filter((r) => (ship.cargo[r.id] ?? 0) > 0);
  const take = bestTake(snap, ship);
  const { text, ok } = scrapSummary(snap, ship, take);
  const refund = Math.round(FLEET_SHIP_DEFS[ship.role].costCredits * RULES.fleet.decommissionRefundShare);
  return `
    ${aboard.length > 0 ? '<div class="vw-mono-dim">Choose what to move into your hold.</div>' : ''}
    ${aboard
      .map(
        (r) => `<div class="vw-list-row">
          <label for="scrap-${r.id}" class="vw-with-ico" style="color:${r.color}">${icon(r.id)}${escapeHtml(r.name)}</label>
          <span class="vw-with-ico"><input type="number" inputmode="numeric" min="0" max="${ship.cargo[r.id]}" step="1" value="${take[r.id] ?? 0}" class="vw-input" style="width:80px" id="scrap-${r.id}" data-scrap-take="${r.id}" /> of ${ship.cargo[r.id]}</span>
        </div>`,
      )
      .join('')}
    <div class="vw-muted-note" data-scrap-summary="1">${aboard.length > 0 ? escapeHtml(text) : 'It has no cargo aboard.'}</div>
    <div class="vw-btn-row">
      <button type="button" class="vw-btn vw-btn-danger" data-scrap-confirm="${escapeHtml(ship.id)}" ${ok ? '' : 'disabled'}>Scrap for ${refund.toLocaleString()} cr</button>
      <button type="button" class="vw-btn vw-btn-ghost" data-scrap-cancel="1">Cancel</button>
    </div>`;
}

export function renderFleetCommissionCardHtml(
  snap: SimStateSnapshot,
  st: EmpireUiState,
  opts?: { showEmpireShortcuts?: boolean; job?: AutomatedShip },
): string {
  const { charted, homeChoices, targetId, homeId, validResources, resourceId } = resolveFleetFormOptions(snap, st);
  const needs = FLEET_RESEARCH[st.fleetRole];
  const hasFleetTech = snap.unlockedResearch.includes(needs);
  const canCommission = isDockedAtShipyard(snap);
  const def = FLEET_SHIP_DEFS[st.fleetRole];
  const badgeHtml = !hasFleetTech
    ? '<span class="vw-tag tag-warn">Needs research</span>'
    : !canCommission
      ? '<span class="vw-tag tag-warn">Dock at Shipyard</span>'
      : `<span class="vw-badge badge-safe">${snap.fleetShips.length}/${snap.fleetLimit} ships</span>`;
  const atLimit = snap.fleetShips.length >= snap.fleetLimit;
  const job = opts?.job;
  const shortcutsHtml = opts?.showEmpireShortcuts
    ? !hasFleetTech || snap.fleetShips.length > 0
      ? `<div class="vw-btn-row" style="margin-top:8px;">
          ${!hasFleetTech ? '<button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-open-emp-tab="research">Open Research Lab</button>' : ''}
          ${snap.fleetShips.length > 0 ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-open-emp-tab="fleet">Manage Active Fleet (${snap.fleetShips.length})</button>` : ''}
        </div>`
      : ''
    : '';

  return `
      <div class="vw-card">
        <div class="vw-card-title">${job ? `New job for ${escapeHtml(job.name)}` : `Commission AI / Automated Ship ${badgeHtml}`}</div>
        ${job || hasFleetTech ? '' : `<p class="vw-muted-note">Research ${escapeHtml(RESEARCH_TREE[needs].name)} first.</p>`}
        <p class="vw-muted-note">${escapeHtml(def.description)}${job ? '' : ` Upkeep: ${RULES.fleet.upkeepPerShipHour} cr an hour per ship.`}</p>
        <div class="vw-form-grid">
          <select class="vw-input" data-fleet-role="1" ${job ? 'disabled' : ''}>
            <option value="miner" ${st.fleetRole === 'miner' ? 'selected' : ''}>AI Auto-Miner (${FLEET_SHIP_DEFS.miner.costCredits} cr)</option>
            <option value="hauler" ${st.fleetRole === 'hauler' ? 'selected' : ''}>AI Freighter Hauler (${FLEET_SHIP_DEFS.hauler.costCredits} cr)</option>
            <option value="escort" ${st.fleetRole === 'escort' ? 'selected' : ''}>AI Patrol Escort (${FLEET_SHIP_DEFS.escort.costCredits} cr)</option>
          </select>
          <select class="vw-input" data-fleet-target="1">
            ${charted.map((s) => `<option value="${escapeHtml(s.id)}" ${targetId === s.id ? 'selected' : ''}>Target: ${escapeHtml(s.name)}</option>`).join('')}
          </select>
          <select class="vw-input" data-fleet-home="1">
            ${homeChoices.map((s) => `<option value="${escapeHtml(s.id)}" ${homeId === s.id ? 'selected' : ''}>Home: ${escapeHtml(s.name)}</option>`).join('')}
          </select>
          ${
            st.fleetRole !== 'escort'
              ? `<select class="vw-input" data-fleet-res="1">${validResources.map((r) => `<option value="${r.id}" ${resourceId === r.id ? 'selected' : ''}>${escapeHtml(r.name)}</option>`).join('')}</select>`
              : ''
          }
        </div>
        ${
          job
            ? `<div class="vw-btn-row" style="margin-top:8px;">
          <button type="button" class="vw-btn vw-btn-amber" data-fleet-job="${escapeHtml(job.id)}">Give this job</button>
          <button type="button" class="vw-btn vw-btn-ghost" data-fleet-job-cancel="1">Cancel</button>
        </div>`
            : `<button type="button" class="vw-btn vw-btn-amber vw-btn-full" data-fleet-commission="1" ${!hasFleetTech || !canCommission || atLimit || snap.player.credits < def.costCredits ? 'disabled' : ''}>
          ${atLimit ? `Fleet limit reached (${snap.fleetLimit}): research raises it` : `Commission ${escapeHtml(def.name)} (${def.costCredits.toLocaleString()} cr)`}
        </button>`
        }
        ${shortcutsHtml}
      </div>`;
}

export function bindFleetCommissionEvents(
  container: HTMLElement,
  snap: SimStateSnapshot,
  st: EmpireUiState,
  dispatch: (cmd: SimCommand) => void,
  rerender: () => void,
  onOpenEmpireTab?: (tab: EmpireTab) => void,
): void {
  container.querySelector<HTMLSelectElement>('[data-fleet-role]')?.addEventListener('change', (e) => {
    st.fleetRole = (e.target as HTMLSelectElement).value as AutomatedShipRole;
    rerender();
  });
  container.querySelector<HTMLSelectElement>('[data-fleet-target]')?.addEventListener('change', (e) => {
    st.fleetTargetId = (e.target as HTMLSelectElement).value;
    st.fleetTargetCustomized = true;
    rerender();
  });
  container.querySelector<HTMLSelectElement>('[data-fleet-home]')?.addEventListener('change', (e) => {
    st.fleetHomeId = (e.target as HTMLSelectElement).value;
    rerender();
  });
  container.querySelector<HTMLSelectElement>('[data-fleet-res]')?.addEventListener('change', (e) => {
    st.fleetResource = (e.target as HTMLSelectElement).value as ResourceId;
    rerender();
  });
  container.querySelector('[data-fleet-commission]')?.addEventListener('click', () => {
    const { homeId, targetId, resourceId } = resolveFleetFormOptions(snap, st);
    dispatch({
      type: 'COMMISSION_FLEET_SHIP',
      role: st.fleetRole,
      homeSystemId: homeId,
      targetSystemId: targetId,
      resourceId,
    });
    rerender();
  });
  container.querySelector<HTMLButtonElement>('[data-fleet-job]')?.addEventListener('click', (e) => {
    const { homeId, targetId, resourceId } = resolveFleetFormOptions(snap, st);
    const shipId = (e.currentTarget as HTMLButtonElement).dataset.fleetJob!;
    st.jobShipId = null;
    dispatch({ type: 'REASSIGN_FLEET_SHIP', shipId, homeSystemId: homeId, targetSystemId: targetId, resourceId });
    rerender();
  });
  container.querySelector('[data-fleet-job-cancel]')?.addEventListener('click', () => {
    st.jobShipId = null;
    rerender();
  });
  container.querySelectorAll<HTMLButtonElement>('[data-open-emp-tab]').forEach((btn) => {
    btn.addEventListener('click', () => {
      onOpenEmpireTab?.(btn.dataset.openEmpTab as EmpireTab);
    });
  });
}

export function renderEmpireBodyHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const star = snap.activeSystem.star;
  const buildCost = researchEffect(snap.unlockedResearch, 'buildCost');
  const hasMarketHere = hasSystemMarket(star.id, snap.knownStars, snap.structures);
  const hasShipyardHere = hasSystemShipyard(star.id, snap.knownStars, snap.structures);

  const tabsHtml = (
    [
      ['summary', 'Summary'],
      ['outposts', `Outposts (${snap.outposts.length})`],
      ['build', '5×5 Grid'],
      ['research', `Tech (${snap.unlockedResearch.length}/${RESEARCH_LIST.length})`],
      ['fleet', `Fleet (${snap.fleetShips.length})`],
      ['monuments', 'Monuments'],
    ] as Array<[EmpireTab, string]>
  )
    .map(
      ([id, label]) =>
        `<button type="button" class="vw-subtab ${st.tab === id ? 'active' : ''}" data-emp-tab="${id}">${label}</button>`,
    )
    .join('');

  let body = '';

  const renderStructRecycleBtn = (
    s: SimStateSnapshot['structures'][number],
    opts?: { fullWidth?: boolean; detailed?: boolean },
  ) => {
    const refund = computeStructureSalvageRefund(s.grid);
    const vaultUsed = getStorageUsed(s.storage);
    const confirming = st.confirmDecommStructId === s.id;
    const sizeCls = opts?.fullWidth ? 'vw-btn-full' : 'vw-btn-xs';
    if (vaultUsed > 0) {
      return `<button type="button" class="vw-btn ${sizeCls} vw-btn-ghost" disabled title="Empty station cargo vault before recycling">Vault (${vaultUsed} m³)</button>`;
    }
    const label = confirming
      ? opts?.detailed
        ? `Confirm Recycle ${escapeHtml(s.name)}!`
        : 'Confirm Recycle!'
      : opts?.detailed
        ? `Recycle Station (+${refund.credits.toLocaleString()} cr · 50% ore)`
        : `Recycle (+${refund.credits.toLocaleString()} cr)`;
    return `<button type="button" class="vw-btn ${sizeCls} ${confirming ? 'vw-btn-danger' : 'vw-btn-ghost'}" data-emp-decomm-struct="${escapeHtml(s.id)}">${label}</button>`;
  };

  if (st.tab === 'summary') {
    const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
    const totalPop = Math.round(snap.outposts.reduce((a, o) => a + o.population, 0));
    const localStructures = snap.structures.filter((s) => s.systemId === star.id);
    const otherStructures = snap.structures.filter((s) => s.systemId !== star.id);

    body = `${renderRaidsHtml(snap, escapeHtml)}${renderHoldsHtml(snap)}
      <div class="vw-emp-kpis">
        <div class="vw-kpi"><span class="vw-kpi-lbl">OUTPOSTS</span><strong class="text-teal">${snap.outposts.length}</strong></div>
        <div class="vw-kpi"><span class="vw-kpi-lbl">COLONIES</span><strong class="text-success">${colonies}</strong></div>
        <div class="vw-kpi"><span class="vw-kpi-lbl">POPULATION</span><strong>${totalPop.toLocaleString()}</strong></div>
        <div class="vw-kpi"><span class="vw-kpi-lbl">STATIONS</span><strong class="text-amber">${snap.structures.length}</strong></div>
        <div class="vw-kpi"><span class="vw-kpi-lbl">YOUR RELAY LINKS</span><strong class="text-teal">${snap.relayLinks.filter((l) => snap.structures.some((s) => s.hasJumpRelay && (s.systemId === l.fromSystemId || s.systemId === l.toSystemId))).length}</strong></div>
        <div class="vw-kpi"><span class="vw-kpi-lbl">AI FLEET</span><strong class="text-amber">${snap.fleetShips.length}</strong></div>
      </div>
      <div class="vw-card">
        <div class="vw-card-title">Current System: ${escapeHtml(star.name)}</div>
        <p class="vw-muted-note">
          Zone: <strong>${star.security}</strong> · Hazard H${star.hazardLevel} ·
          ${hasMarketHere ? '<span class="text-success">Market Online</span>' : 'No Market'} ·
          ${hasShipyardHere ? '<span class="text-amber">Shipyard Online</span>' : 'No Shipyard'} ·
          ${isSystemInRelayNetwork(star.id, snap.relayLinks) ? '<span class="text-teal">Relay Linked</span>' : 'Unlinked'}
        </p>
        <p class="vw-muted-note">Precursor Relics in system pool: <strong>${pooledCount(snap, 'relic', true)}</strong></p>
        <div class="vw-btn-row">
          <button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-emp-tab="outposts">Manage Outposts</button>
          <button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-emp-tab="build">Open 5×5 Builder</button>
          <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-tab="research">Research Lab</button>
        </div>
      </div>
      ${
        localStructures.length > 0
          ? `<div class="vw-card"><div class="vw-card-title">Stations in ${escapeHtml(star.name)}</div>${localStructures
              .map(
                (s) => `
              <div class="vw-list-row">
                <div>
                  <strong>${escapeHtml(s.name)}</strong>
                  <div class="vw-mono-dim">SHD ${Math.round(s.shield)}/${Math.round(s.maxShield)} · VLT ${getStorageUsed(s.storage)}/${s.storageCapacity} m³ · DPS ${s.turretDps}${s.hasJumpRelay ? ' · RELAY' : ''}</div>
                  ${renderDefenceHtml(snap, s.id, 'station', escapeHtml)}
                </div>
                <div class="vw-btn-row">
                  <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-edit-struct="${escapeHtml(s.id)}">Edit Grid</button>
                  ${renderStructRecycleBtn(s)}
                </div>
              </div>`,
              )
              .join('')}</div>`
          : ''
      }
      ${
        otherStructures.length > 0
          ? `<div class="vw-card"><div class="vw-card-title">Stations in Other Systems</div>${otherStructures
              .map((s) => {
                const sysName = starById(snap.knownStars, s.systemId)?.name ?? s.systemId;
                return `
              <div class="vw-list-row">
                <div>
                  <strong>${escapeHtml(s.name)}</strong> <span class="vw-mono-dim">(${escapeHtml(sysName)})</span>
                  <div class="vw-mono-dim">SHD ${Math.round(s.shield)}/${Math.round(s.maxShield)} · VLT ${getStorageUsed(s.storage)}/${s.storageCapacity} m³ · DPS ${s.turretDps}${s.hasJumpRelay ? ' · RELAY' : ''}</div>
                  ${renderDefenceHtml(snap, s.id, 'station', escapeHtml)}
                </div>
                <div class="vw-btn-row">
                  ${renderStructRecycleBtn(s)}
                </div>
              </div>`;
              })
              .join('')}</div>`
          : ''
      }
      <div class="vw-card">
        <div class="vw-card-title">Objectives</div>
        <ul class="vw-milestones-list">
          ${snap.milestones
            .map(
              (m) =>
                `<li class="vw-milestone ${m.done ? 'done' : ''}"><span class="vw-check">${m.done ? '✓' : '○'}</span><span>${escapeHtml(m.label)}</span></li>`,
            )
            .join('')}
        </ul>
      </div>
    `;
  } else if (st.tab === 'outposts') {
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
    body = limits + deployCards + (outpostCards || '<p class="vw-muted-note">No planetary outposts deployed yet. Research "Automated Extraction Rigs" in Tech and deploy on any planet.</p>');
  } else if (st.tab === 'monuments') {
    body = monumentsHtml(snap, st.confirmMonument);
  } else if (st.tab === 'build') {
    const editingStruct = st.editingStructureId
      ? snap.structures.find((s) => s.id === st.editingStructureId && s.systemId === star.id) ?? null
      : null;
    const val = validateModularGrid(st.draftGrid, snap.unlockedResearch);
    const delta = editingStruct ? computeGridUpgradeDeltaCost(editingStruct.grid, st.draftGrid) : null;
    const creditCost = delta ? delta.credits : val.totalCreditCost;
    const oreCost = delta ? delta.ore : val.totalOreCost;

    const paletteHtml = [
      ...GRID_TILE_LIST.filter((t) => t.type !== 'core').map((t) => {
        const locked = Boolean(t.requiresResearch && !snap.unlockedResearch.includes(t.requiresResearch));
        return `<button type="button" class="vw-chip-btn ${st.selectedBrush === t.type ? 'active' : ''}" data-emp-brush="${t.type}" style="--chip-col:${t.color}" ${locked ? 'title="Research required"' : ''}>${icon(`st_${t.type}`)}${t.short}${locked ? '🔒' : ''}</button>`;
      }),
      `<button type="button" class="vw-chip-btn ${st.selectedBrush === 'erase' ? 'active' : ''}" data-emp-brush="erase" style="--chip-col:#e05a4f">ERASE</button>`,
    ].join('');

    let gridCells = '';
    for (let gy = 0; gy < GRID_SIZE; gy++) {
      for (let gx = 0; gx < GRID_SIZE; gx++) {
        const key = gridKey(gx, gy);
        const tileType = st.draftGrid[key];
        const def = tileType ? GRID_TILES[tileType] : null;
        const isCenter = gx === GRID_CENTER && gy === GRID_CENTER;
        gridCells += `<button type="button" class="vw-grid-cell ${def ? 'filled' : ''} ${isCenter ? 'center' : ''}" data-testid="grid-cell-${gx}-${gy}" data-emp-cell="${key}" style="${def ? `border-color:${def.color};color:${def.color};background:${def.color}22` : ''}">
          ${def ? `${icon(`st_${def.type}`, 'md')}<span>${def.short}</span>` : '<span>+</span>'}
        </button>`;
      }
    }

    const oreText = Object.entries(oreCost)
      .filter(([, q]) => (q ?? 0) > 0)
      .map(([rid, q]) => {
        const r = rid as ResourceId;
        const have = pooledCount(snap, r, true);
        const ok = have >= (q ?? 0);
        return `<span class="${ok ? 'text-success' : 'text-danger'}">${q} ${RESOURCES[r].shortName} (${have})</span>`;
      })
      .join(' · ') || 'None';

    body = `
      <div class="vw-card" data-testid="grid-builder">
        <div class="vw-builder-top">
          ${
            !editingStruct && whyNoWriting(snap.multiplayer)
              ? `<p class="vw-muted-note">${plainNameNote(snap.multiplayer, 'The station gets a plain name.')}</p>`
              : `<input id="emp-struct-name" class="vw-input" type="text" maxlength="48" value="${escapeHtml(editingStruct ? editingStruct.name : st.draftName)}" placeholder="Station Name" ${editingStruct ? 'disabled' : ''} />`
          }
          <div class="vw-btn-row">
            <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-preset="starter">Starter</button>
            <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-preset="relay">Relay Citadel</button>
            ${editingStruct ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-new-struct="1">New Station</button>` : ''}
          </div>
        </div>
        <div class="vw-chip-palette">${paletteHtml}</div>
        <div class="vw-modular-grid">${gridCells}</div>
        <div class="vw-builder-stats">
          <span class="${val.netPower >= 0 ? 'text-teal' : 'text-danger'}">PWR ${val.netPower >= 0 ? '+' : ''}${val.netPower} (${val.powerGenerated}/${val.powerDraw})</span>
          <span>SHD ${val.maxShield}</span>
          <span>VLT ${val.storageCapacity} m³</span>
          <span>DPS ${val.turretDps}</span>
          ${val.hasJumpRelay ? '<span class="text-teal">RELAY</span>' : ''}
          ${val.hasMarket ? '<span class="text-success">MKT</span>' : ''}
          ${val.hasShipyard ? '<span class="text-amber">SYD</span>' : ''}
        </div>
        ${
          val.errors.length > 0
            ? `<div class="vw-val-errors">${val.errors.map((e) => `<div>• ${escapeHtml(e)}</div>`).join('')}</div>`
            : `<div class="vw-val-ok">✓ Structure valid — connected &amp; powered</div>`
        }
        <div class="vw-mono-dim">Cost: <strong class="${snap.player.credits >= creditCost ? 'text-amber' : 'text-danger'}">${creditCost.toLocaleString()} cr</strong> · Ore (pooled): ${oreText}</div>
        <button type="button" class="vw-btn vw-btn-amber vw-btn-full" data-emp-commit-struct="1" ${!val.valid ? 'disabled' : ''}>
          ${editingStruct ? `Apply Grid Upgrade to ${escapeHtml(editingStruct.name)}` : `Construct in ${escapeHtml(star.name)}`}
        </button>
        ${
          editingStruct
            ? `<div style="margin-top:8px;">
                ${renderStructRecycleBtn(editingStruct, { fullWidth: true, detailed: true })}
                ${getStorageUsed(editingStruct.storage) > 0 ? '<div class="vw-mono-dim" style="margin-top:4px;">Empty station cargo vault before recycling.</div>' : ''}
              </div>`
            : ''
        }
      </div>
    `;
  } else if (st.tab === 'research') {
    body = renderResearchHtml(snap);
  } else if (st.tab === 'fleet') {
    const shipsHtml = snap.fleetShips
      .map((s) => {
        const homeName = starById(snap.knownStars, s.homeSystemId)?.name ?? s.homeSystemId;
        const tgtName = starById(snap.knownStars, s.targetSystemId)?.name ?? s.targetSystemId;
        const pct = Math.min(100, Math.round(s.cycleProgress * 100));
        const reserve = s.role === 'miner' ? snap.oreReserves[s.targetSystemId]?.[s.resourceId] : undefined;
        const reserveText = reserve ? ` · Deposit: ${Math.round((100 * reserve.left) / reserve.max)}% left` : '';
        return `
          <div class="vw-card">
            <div class="vw-card-head">
              <div>
                <div class="vw-card-title">${icon(FLEET_ICONS[s.role], 'md')} ${escapeHtml(s.name)} <span class="vw-badge badge-safe">${s.role.toUpperCase()}</span></div>
                <div class="vw-mono-dim">${escapeHtml(tgtName)} → ${escapeHtml(homeName)} · ${fleetStateLabel(s)} · ${RESOURCES[s.resourceId].shortName}</div>
              </div>
              <div class="vw-btn-row">
                <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-job="${escapeHtml(s.id)}">New job</button>
                ${
                  s.state === 'parked'
                    ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-emp-scrap="${escapeHtml(s.id)}" ${s.homeSystemId === snap.currentSystemId ? '' : 'disabled'}>Scrap</button>`
                    : s.state === 'recalled'
                      ? ''
                      : `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-recall="${escapeHtml(s.id)}">Recall</button>`
                }
              </div>
            </div>
            ${s.state === 'recalled' ? `<div class="vw-mono-dim">Home in ${formatEta((1 - s.cycleProgress) * s.cycleDuration)}</div>` : ''}
            ${s.state === 'parked' && s.homeSystemId !== snap.currentSystemId ? `<div class="vw-mono-dim">Go to ${escapeHtml(homeName)} to scrap it.</div>` : ''}
            ${s.state === 'parked' && s.homeSystemId === snap.currentSystemId && st.scrapShipId === s.id ? renderScrapHtml(snap, s) : ''}
            <div class="vw-bar-track"><div class="vw-bar-fill fill-amber" style="width:${pct}%"></div></div>
            <div class="vw-mono-dim">Moved: ${s.totalUnitsMoved} units${reserveText}</div>
          </div>`;
      })
      .join('');

    const upkeep = snap.fleetShips.length * RULES.fleet.upkeepPerShipHour;
    body = `
      ${snap.fleetUnpaid ? '<div class="vw-card"><strong class="text-danger">Fleet stopped: upkeep is unpaid. It resumes as soon as you can cover it.</strong></div>' : ''}
      ${upkeep > 0 ? `<p class="vw-muted-note">Fleet upkeep: <strong>${upkeep.toLocaleString()} cr an hour</strong>. Miners fill outposts and vaults first, then your warehouse.</p>` : ''}
      ${renderFleetCommissionCardHtml(snap, st, { job: snap.fleetShips.find((s) => s.id === st.jobShipId) })}
      ${shipsHtml || '<p class="vw-muted-note">No automated fleet ships commissioned yet.</p>'}
    `;
  }

  return `<div class="vw-subtabs">${tabsHtml}</div><div class="vw-emp-body">${body}</div>`;
}

export function bindEmpireEvents(
  container: HTMLElement,
  snap: SimStateSnapshot,
  st: EmpireUiState,
  dispatch: (cmd: SimCommand) => void,
  rerender: () => void,
  openPlanet: (planetId: string, monument?: string) => void,
  showOnMap: (systemId: string) => void,
): void {
  container.querySelector<HTMLButtonElement>('[data-emp-show]')?.addEventListener('click', (e) => showOnMap((e.currentTarget as HTMLElement).dataset.empShow!));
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
  container.querySelectorAll<HTMLButtonElement>('[data-emp-tab]').forEach((btn) => {
    btn.addEventListener('click', () => {
      st.tab = btn.dataset.empTab as EmpireTab;
      st.confirmDecommStructId = null;
      st.scrapShipId = null;
      st.jobShipId = null;
      st.confirmMonument = null;
      rerender();
    });
  });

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

  container.querySelectorAll<HTMLButtonElement>('[data-emp-brush]').forEach((btn) => {
    btn.addEventListener('click', () => {
      st.selectedBrush = btn.dataset.empBrush as GridTileType | 'erase';
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-cell]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const key = btn.dataset.empCell!;
      if (key === `${GRID_CENTER},${GRID_CENTER}`) return;
      if (st.selectedBrush === 'erase') {
        delete st.draftGrid[key];
      } else {
        st.draftGrid[key] = st.selectedBrush;
      }
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-preset]').forEach((btn) => {
    btn.addEventListener('click', () => {
      st.draftGrid = btn.dataset.empPreset === 'relay' ? createJumpRelayPresetGrid() : createStarterStationGrid();
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-edit-struct]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const target = snap.structures.find((s) => s.id === btn.dataset.empEditStruct);
      if (!target) return;
      st.editingStructureId = target.id;
      st.confirmDecommStructId = null;
      st.draftGrid = { ...target.grid };
      st.draftName = target.name;
      st.tab = 'build';
      rerender();
    });
  });

  container.querySelector('[data-emp-new-struct]')?.addEventListener('click', () => {
    st.editingStructureId = null;
    st.confirmDecommStructId = null;
    st.draftGrid = createStarterStationGrid();
    rerender();
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-decomm-struct]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.empDecommStruct!;
      if (st.confirmDecommStructId !== id) {
        st.confirmDecommStructId = id;
        rerender();
        return;
      }
      st.confirmDecommStructId = null;
      if (st.editingStructureId === id) {
        st.editingStructureId = null;
        st.draftGrid = createStarterStationGrid();
        st.draftName = 'Frontier Relay Hub';
      }
      dispatch({ type: 'DECOMMISSION_STRUCTURE', structureId: id });
      rerender();
    });
  });

  const nameInput = container.querySelector<HTMLInputElement>('#emp-struct-name');
  nameInput?.addEventListener('input', () => {
    st.draftName = nameInput.value;
  });

  container.querySelector('[data-emp-commit-struct]')?.addEventListener('click', () => {
    if (st.editingStructureId) {
      dispatch({ type: 'UPDATE_STRUCTURE_GRID', structureId: st.editingStructureId, grid: { ...st.draftGrid } });
    } else {
      dispatch({ type: 'BUILD_STRUCTURE', name: st.draftName || 'Orbital Station', grid: { ...st.draftGrid } });
    }
    rerender();
  });

  bindFleetCommissionEvents(container, snap, st, dispatch, rerender);

  container.querySelectorAll<HTMLButtonElement>('[data-emp-recall]').forEach((btn) => {
    btn.addEventListener('click', () => {
      dispatch({ type: 'RECALL_FLEET_SHIP', shipId: btn.dataset.empRecall! });
      rerender();
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-job]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const ship = snap.fleetShips.find((s) => s.id === btn.dataset.empJob);
      if (!ship) return;
      st.jobShipId = ship.id;
      st.scrapShipId = null;
      st.fleetRole = ship.role;
      st.fleetHomeId = ship.homeSystemId;
      st.fleetTargetId = ship.targetSystemId;
      st.fleetTargetCustomized = true;
      st.fleetResource = ship.resourceId;
      rerender();
      container.querySelector('[data-fleet-job]')?.scrollIntoView({ block: 'center' });
    });
  });

  container.querySelectorAll<HTMLButtonElement>('[data-emp-scrap]').forEach((btn) => {
    btn.addEventListener('click', () => {
      st.scrapShipId = btn.dataset.empScrap!;
      rerender();
    });
  });
  container.querySelector('[data-scrap-cancel]')?.addEventListener('click', () => {
    st.scrapShipId = null;
    rerender();
  });
  const scrapBtn = container.querySelector<HTMLButtonElement>('[data-scrap-confirm]');
  const scrapShip = snap.fleetShips.find((s) => s.id === scrapBtn?.dataset.scrapConfirm);
  if (scrapBtn && scrapShip) {
    const fields = Array.from(container.querySelectorAll<HTMLInputElement>('[data-scrap-take]'));
    const chosen = () => Object.fromEntries(fields.map((f) => [f.dataset.scrapTake!, Number(f.value)])) as Partial<Record<ResourceId, number>>;
    const show = () => {
      const { text, ok } = scrapSummary(snap, scrapShip, chosen());
      container.querySelector('[data-scrap-summary]')!.textContent = text;
      scrapBtn.disabled = !ok;
    };
    fields.forEach((f) => f.addEventListener('input', show));
    scrapBtn.addEventListener('click', () => {
      const take = chosen();
      if (!scrapSummary(snap, scrapShip, take).ok) return;
      st.scrapShipId = null;
      dispatch({ type: 'DECOMMISSION_FLEET_SHIP', shipId: scrapShip.id, take });
      rerender();
    });
  }
}
