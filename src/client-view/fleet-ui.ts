import { chartedStars } from './starmap';
import { starById } from '../sim-core/galaxy';
import { getReserveMax } from '../sim-core/exchange';
import { HULLS, RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { getStorageUsed, hasSystemMarket, isResourceMineableInSystem } from '../sim-core/empire';
import { FLEET_RESEARCH, FLEET_SHIP_DEFS, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { formatEta, mayUse, sharedStations } from '../sim-core/queries';
import { canCommand, type Captain, captainOf, hoursToNext, saysOf, stageName, strengthOf } from '../sim-core/lives';
import { RULES } from '../sim-core/rules';
import type { AutomatedShip, AutomatedShipRole, ResearchId, ResourceId, SimCommand, SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { type EmpireTab, type EmpireUiState, escapeHtml } from './empire-ui';
import { FLEET_ICONS, icon } from './icons';
import { faceSvg, firstName } from './crew-ui';
import { spokenSafe } from './people-ui';
import { calloutHtml, lockedHtml, meterHtml, pageHeadHtml, rowHtml } from './ui-kit';

const ROLES: AutomatedShipRole[] = ['miner', 'hauler', 'escort'];
/** What each kind of AI ship is called in the menus, and what it does. */
const JOBS: Record<AutomatedShipRole, { name: string; does: string; where: string }> = {
  miner: { name: 'Miner', does: 'Digs one ore in one system, and fills your stores there', where: 'Where should it dig?' },
  hauler: { name: 'Hauler', does: 'Carries goods from your stores in one system to your warehouse in another', where: 'Where should it pick up?' },
  escort: { name: 'Escort', does: 'Fights drones in one system, and protects what you own there', where: 'Which system should it guard?' },
};
/** A list of thousands of systems is slow to open and to read. */
const SYSTEMS_LISTED = 150;
const cr = (n: number) => `${Math.round(n).toLocaleString()} cr`;

export function isDockedAtShipyard(snap: SimStateSnapshot): boolean {
  const id = snap.player.dockedStationId;
  if (!id) return false;
  if (snap.activeSystem.stations.some((s) => s.id === id)) return true;
  if (sharedStations(snap).some((s) => s.id === id && s.hasShipyard)) return true;
  return snap.structures.some((s) => s.id === id && s.hasShipyard);
}

/** The systems to choose from: the nearest, and every one where the player has something. */
export function listedSystems(snap: SimStateSnapshot, stars: StarSystemDef[], keep: string[]): StarSystemDef[] {
  const here = snap.activeSystem.star;
  const near = [...stars].sort((a, b) => Math.hypot(a.x - here.x, a.y - here.y) - Math.hypot(b.x - here.x, b.y - here.y));
  if (near.length <= SYSTEMS_LISTED) return near;
  const mine = new Set([...keep, ...snap.outposts.map((o) => o.systemId), ...snap.structures.map((s) => s.systemId), ...snap.fleetShips.flatMap((f) => [f.homeSystemId, f.targetSystemId]), ...Object.keys(snap.warehouses)]);
  return near.filter((s, i) => i < SYSTEMS_LISTED || mine.has(s.id));
}

function resolveFleetFormOptions(snap: SimStateSnapshot, st: EmpireUiState) {
  const star = snap.activeSystem.star;
  const known = chartedStars(snap);
  const all = known.length > 0 ? known : [star];
  const charted = listedSystems(snap, all, [st.fleetTargetId]);
  const markets = [...snap.structures, ...sharedStations(snap).filter((s) => mayUse(snap, s))];
  const marketStars = listedSystems(snap, all.filter((s) => hasSystemMarket(s.id, snap.knownStars, markets)), [st.fleetHomeId]);
  const homeChoices = marketStars.length > 0 ? marketStars : charted;
  const targetId = st.fleetTargetCustomized && charted.some((s) => s.id === st.fleetTargetId) ? st.fleetTargetId : star.id;
  const homeId = homeChoices.some((s) => s.id === st.fleetHomeId) ? st.fleetHomeId : homeChoices[0].id;
  const targetStar = starById(snap.knownStars, targetId) ?? star;
  const validResources = RESOURCE_LIST.filter((r) =>
    st.fleetRole === 'miner' ? isResourceMineableInSystem(r.id, targetStar) && (getReserveMax(targetStar)[r.id] ?? 0) > 0 : r.id !== 'relic',
  );
  const resourceId = validResources.some((r) => r.id === st.fleetResource) ? st.fleetResource : (validResources[0]?.id ?? 'ferrite');
  return { charted, homeChoices, targetId, homeId, validResources, resourceId, more: all.length > charted.length };
}

const STATES: Record<AutomatedShip['state'], string> = {
  mining: 'Mining', loading: 'Loading', transit_out: 'On the way out', unloading: 'Unloading', transit_back: 'On the way back',
  patrolling: 'On patrol', idle: 'Waiting for room or work', recalled: 'Flying home', parked: 'Waiting at home',
  joining: 'On the way to you', wing: 'Beside you',
};
export const fleetStateLabel = (s: AutomatedShip): string => STATES[s.state] ?? s.state;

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
    ${aboard.length > 0 ? '<p>Choose what to move into your hold.</p>' : ''}
    ${aboard
      .map(
        (r) => `<div class="vw-list-row">
          <label for="scrap-${r.id}" class="vw-with-ico" style="color:${r.color}">${icon(r.id)}${escapeHtml(r.name)}</label>
          <span class="vw-with-ico"><input type="number" inputmode="numeric" min="0" max="${ship.cargo[r.id]}" step="1" value="${take[r.id] ?? 0}" class="vw-input" style="width:80px" id="scrap-${r.id}" data-scrap-take="${r.id}" /> of ${ship.cargo[r.id]}</span>
        </div>`,
      )
      .join('')}
    <p data-scrap-summary="1">${aboard.length > 0 ? escapeHtml(text) : 'It has no cargo aboard.'}</p>
    <div class="vw-btn-row">
      <button type="button" class="vw-btn vw-btn-danger" data-scrap-confirm="${escapeHtml(ship.id)}" ${ok ? '' : 'disabled'}>Scrap it for ${cr(refund)}</button>
      <button type="button" class="vw-btn vw-btn-ghost" data-scrap-cancel="1">Keep it</button>
    </div>`;
}

/** Why an AI ship cannot be bought now, or ''. */
function whyNoShip(snap: SimStateSnapshot, role: AutomatedShipRole): string {
  const needs = FLEET_RESEARCH[role];
  if (!snap.unlockedResearch.includes(needs)) return `Research ${RESEARCH_TREE[needs].name} first.`;
  if (snap.fleetShips.length >= snap.fleetLimit) return `You have all ${snap.fleetLimit} ships you can run. Research raises this.`;
  if (!isDockedAtShipyard(snap)) return 'Dock at a station with a shipyard to buy it.';
  const short = FLEET_SHIP_DEFS[role].costCredits - snap.player.credits;
  return short > 0 ? `You need ${cr(Math.ceil(short))} more.` : '';
}

/** Buying an AI ship, or giving one a new job. */
export function renderFleetCommissionCardHtml(
  snap: SimStateSnapshot,
  st: EmpireUiState,
  opts?: { showEmpireShortcuts?: boolean; job?: AutomatedShip },
): string {
  const { charted, homeChoices, targetId, homeId, validResources, resourceId, more } = resolveFleetFormOptions(snap, st);
  const role = st.fleetRole;
  const def = FLEET_SHIP_DEFS[role];
  const job = opts?.job;
  const why = whyNoShip(snap, role);
  const opened = snap.unlockedResearch.includes(FLEET_RESEARCH[role]);
  let n = 0;
  const step = (title: string, html: string) => `<div class="vw-step"><b>${++n}</b><div><strong>${title}</strong>${html}</div></div>`;
  const choose = (what: string, label: string, stars: StarSystemDef[], id: string) =>
    `<select class="vw-input" id="fleet-${what}" data-fleet-${what}="1" aria-label="${label}">${stars.map((s) => `<option value="${escapeHtml(s.id)}" ${id === s.id ? 'selected' : ''}>${escapeHtml(s.name)}</option>`).join('')}</select>`;
  const kinds = `<div class="vw-choices">${ROLES.map((r) => `<button type="button" class="vw-choice ${r === role ? 'active' : ''}" data-fleet-role="${r}" aria-pressed="${r === role}">${icon(FLEET_ICONS[r], 'md')}<span><strong>${JOBS[r].name}</strong><small>${JOBS[r].does}</small></span><em>${snap.unlockedResearch.includes(FLEET_RESEARCH[r]) ? cr(FLEET_SHIP_DEFS[r].costCredits) : icon('ui_lock')}</em></button>`).join('')}</div>`;
  const shortcuts = opts?.showEmpireShortcuts
    ? `${opened ? '' : '<button type="button" class="vw-btn vw-btn-accent" data-open-emp-tab="research">Open research</button>'}${snap.fleetShips.length > 0 ? `<button type="button" class="vw-btn vw-btn-ghost" data-open-emp-tab="fleet">See your ${snap.fleetShips.length} AI ${snap.fleetShips.length === 1 ? 'ship' : 'ships'}</button>` : ''}`
    : '';
  const first = job ? '' : step('What should it do?', kinds);
  const form = job || opened
    ? step(JOBS[role].where, choose('target', JOBS[role].where, charted, targetId) + (more ? '<p>These are the systems nearest to you, and those where you own something. Fly closer to choose another.</p>' : ''))
      + (role === 'escort' ? '' : step(role === 'miner' ? 'What should it dig?' : 'What should it carry?', `<select class="vw-input" id="fleet-res" data-fleet-res="1" aria-label="Goods">${validResources.map((r) => `<option value="${r.id}" ${resourceId === r.id ? 'selected' : ''}>${escapeHtml(r.name)}</option>`).join('')}</select>`))
      + step(role === 'hauler' ? 'Where should it bring them?' : 'Where is its home?', choose('home', 'Home', homeChoices, homeId) + (role === 'hauler' ? '<p>They go into your warehouse there.</p>' : '<p>It flies there when you call it home.</p>'))
    : '';
  return `
      <div class="vw-card vw-fleet-form" data-testid="fleet-form">
        <div class="vw-card-title">${job ? `New job for ${escapeHtml(job.name)}` : 'Buy an AI ship'}</div>
        ${job ? '' : '<p>It works by itself, also for 8 hours after you leave.</p>'}
        ${first}${form}
        ${
          job
            ? `<div class="vw-btn-row">
          <button type="button" class="vw-btn vw-btn-primary" data-fleet-job="${escapeHtml(job.id)}">Give it this job</button>
          <button type="button" class="vw-btn vw-btn-ghost" data-fleet-job-cancel="1">Cancel</button>
        </div>`
            : `<p>It costs ${cr(def.costCredits)} now, and ${RULES.fleet.upkeepPerShipHour} cr an hour after that. You have ${snap.fleetShips.length} of ${snap.fleetLimit} ships.</p>
        ${why ? `<p class="text-amber" data-testid="fleet-why">${escapeHtml(why)}</p>` : ''}
        <button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-fleet-commission="1" ${why ? 'disabled' : ''}>Buy this ${JOBS[role].name.toLowerCase()} for ${cr(def.costCredits)}</button>`
        }
        ${shortcuts ? `<div class="vw-btn-row">${shortcuts}</div>` : ''}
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
  const onPick = (selector: string, set: (value: string) => void) =>
    container.querySelector<HTMLSelectElement>(selector)?.addEventListener('change', (e) => {
      set((e.target as HTMLSelectElement).value);
      rerender();
    });
  container.querySelectorAll<HTMLButtonElement>('[data-fleet-role]').forEach((b) =>
    b.addEventListener('click', () => {
      st.fleetRole = b.dataset.fleetRole as AutomatedShipRole;
      rerender();
    }),
  );
  onPick('[data-fleet-target]', (v) => {
    st.fleetTargetId = v;
    st.fleetTargetCustomized = true;
  });
  onPick('[data-fleet-home]', (v) => (st.fleetHomeId = v));
  onPick('[data-fleet-res]', (v) => (st.fleetResource = v as ResourceId));
  container.querySelector('[data-fleet-commission]')?.addEventListener('click', () => {
    const { homeId, targetId, resourceId } = resolveFleetFormOptions(snap, st);
    dispatch({ type: 'COMMISSION_FLEET_SHIP', role: st.fleetRole, homeSystemId: homeId, targetSystemId: targetId, resourceId });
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
  container.querySelectorAll<HTMLButtonElement>('[data-open-emp-tab]').forEach((btn) => btn.addEventListener('click', () => onOpenEmpireTab?.(btn.dataset.openEmpTab as EmpireTab)));
}

/** How many AI escorts can fly along, by research and the ship. */
function wingMost(snap: SimStateSnapshot): number {
  const known = RULES.fleet.wingResearch.filter((r) => snap.unlockedResearch.includes(r.id as ResearchId)).map((r) => r.most);
  return Math.min(Math.max(0, ...known), HULLS[snap.player.hullId].wing);
}

/** What all AI ships cost an hour. Their captains can make it less. */
export const fleetUpkeep = (snap: SimStateSnapshot): number => snap.fleetUpkeep ?? snap.fleetShips.length * RULES.fleet.upkeepPerShipHour;

/** A button that brings a captain back to the crew they came from, or why not. */
const backHtml = (snap: SimStateSnapshot, c: Captain) => {
  if (!c.crew) return '';
  const full = (snap.crew?.members.length ?? 0) >= (snap.crew?.roster ?? 0);
  return full ? '<small>There is no room for them in the crew now.</small>' : `<button type="button" class="vw-btn vw-btn-ghost" data-captain-back="${c.crew.id}">Back to the crew</button>`;
};

/** Who runs an AI ship: what they are good at, what they say, and who of the crew could take over. */
function captainHtml(snap: SimStateSnapshot, st: EmpireUiState, s: AutomatedShip): string {
  const c = captainOf(snap, s.id);
  if (!c) return '';
  const good = strengthOf(c, s.role);
  const { manner, line } = saysOf(c);
  const next = hoursToNext(c);
  const able = (snap.crew?.members ?? []).filter((m) => canCommand(m) && !m.out);
  const choosing = st.captainFor === s.id;
  const crew = choosing
    ? `<p>Who takes over? They leave the crew, and ${escapeHtml(firstName(c))} waits for the next ship.</p><div class="vw-btn-row">${able.map((m) => `<button type="button" class="vw-btn vw-btn-accent" data-captain-crew="${m.id}" data-captain-ship="${escapeHtml(s.id)}">${escapeHtml(m.name)}</button>`).join('')}<button type="button" class="vw-btn vw-btn-ghost" data-captain-for="">Cancel</button></div>`
    : `<div class="vw-btn-row">${backHtml(snap, c)}${able.length ? `<button type="button" class="vw-btn vw-btn-ghost" data-captain-for="${escapeHtml(s.id)}">Put one of your crew in command</button>` : ''}</div>`;
  return `<div class="vw-life" data-testid="captain">${faceSvg({ face: c.face, role: c.crew?.role ?? '' }, 52)}<div>
      <strong>${escapeHtml(c.name)}</strong><small>${stageName(c)} captain${next === null ? '' : `, ${Math.ceil(next)} h of work to the next step`}. ${manner}</small>
      ${good ? `<p class="vw-life-good"><b>${good.name}.</b> ${good.text}.</p>` : ''}
      <q>${spokenSafe(line)}</q>
      ${c.note ? `<small>${spokenSafe(c.note)}</small>` : ''}${c.lateSec ? `<small class="text-amber">Late. Back at work in ${formatEta(c.lateSec)}.</small>` : ''}
    </div></div>${crew}`;
}

const waitingHtml = (snap: SimStateSnapshot, c: Captain): string =>
  `<div class="vw-life">${faceSvg({ face: c.face, role: c.crew?.role ?? '' }, 44)}<div><strong>${escapeHtml(c.name)}</strong><small>${stageName(c)} captain</small><q>${spokenSafe(saysOf(c).line)}</q>${backHtml(snap, c)}</div></div>`;

function shipHtml(snap: SimStateSnapshot, st: EmpireUiState, s: AutomatedShip): string {
  const name = (id: string) => escapeHtml(starById(snap.knownStars, id)?.name ?? id);
  const id = escapeHtml(s.id);
  const open = st.open === `ship:${s.id}` || st.jobShipId === s.id || st.scrapShipId === s.id;
  const ore = escapeHtml(RESOURCES[s.resourceId].name);
  const along = s.state === 'wing' || s.state === 'joining';
  const work = along ? 'Flies with you' : s.role === 'escort' ? `Guards ${name(s.targetSystemId)}` : s.role === 'miner' ? `${ore} in ${name(s.targetSystemId)}` : `${ore}, ${name(s.targetSystemId)} to ${name(s.homeSystemId)}`;
  const row = rowHtml({ icon: FLEET_ICONS[s.role], title: escapeHtml(s.name), sub: `${work}. ${fleetStateLabel(s)}`, tone: s.state === 'idle' ? 'warn' : '', attrs: `data-emp-open="ship:${id}"`, open });
  if (!open) return row;
  const reserve = s.role === 'miner' ? snap.oreReserves[s.targetSystemId]?.[s.resourceId] : undefined;
  const aboard = getStorageUsed(s.cargo);
  const home = s.homeSystemId === snap.currentSystemId;
  const facts = [
    ['Kind', JOBS[s.role].name],
    ['Home', name(s.homeSystemId)],
    ...(s.state === 'recalled' ? [['Home in', formatEta((1 - s.cycleProgress) * s.cycleDuration)]] : []),
    ...(s.state === 'joining' ? [['With you in', formatEta((1 - s.cycleProgress) * s.cycleDuration)]] : []),
    ...(s.state === 'wing' || s.damage ? [['Hull', `${Math.ceil(100 * (1 - (s.damage ?? 0)))}%`]] : []),
    ...(s.role === 'escort' ? [] : [['Aboard', `${Math.round(aboard)} of ${Math.round(s.cargoCapacity)} m³`], ['Moved so far', `${s.totalUnitsMoved.toLocaleString()} units`]]),
    ...(reserve ? [['Ore left there', `${Math.round((100 * reserve.left) / reserve.max)}%`]] : []),
  ];
  const wing = snap.fleetShips.filter((o) => o.state === 'wing' || o.state === 'joining').length;
  const most = wingMost(snap);
  const callable = s.role === 'escort' && !along && most > 0;
  const full = wing >= most;
  const buttons = `<div class="vw-btn-row">
      ${callable ? `<button type="button" class="vw-btn vw-btn-primary" data-emp-call="${id}" ${full ? 'disabled' : ''}>Fly with me</button>` : ''}
      <button type="button" class="vw-btn vw-btn-accent" data-emp-job="${id}">New job</button>
      ${s.state === 'parked' ? `<button type="button" class="vw-btn vw-btn-danger" data-emp-scrap="${id}" ${home ? '' : 'disabled'}>Scrap</button>`
        : s.state === 'recalled' ? '' : `<button type="button" class="vw-btn vw-btn-ghost" data-emp-recall="${id}">Call it home</button>`}
    </div>
    ${s.state === 'parked' ? (home ? '' : `<p>Go to ${name(s.homeSystemId)} to scrap it.</p>`) : s.state === 'recalled' ? '' : '<p>To scrap a ship and get half its price back, call it home first.</p>'}${callable && full ? `<p>${wing} ${wing === 1 ? 'escort flies' : 'escorts fly'} with you, which is the most for this ship${most < HULLS[snap.player.hullId].wing ? ' until you research more' : ''}.</p>` : along ? '<p>It follows you through every jump, attacks what you attack, and defends you. It guards no system meanwhile. Drones can destroy it, and then it is gone for good. It repairs itself after a fight.</p>' : ''}`;
  return `${row}<div class="vw-row-body">
      ${captainHtml(snap, st, s)}
      <div class="vw-kv-grid">${facts.map(([k, v]) => `<div><div class="vw-kv-label">${k}</div>${v}</div>`).join('')}</div>
      ${s.state === 'parked' || s.state === 'wing' ? '' : meterHtml(s.cycleProgress, 1, 'warn')}
      ${st.scrapShipId === s.id && s.state === 'parked' && home ? renderScrapHtml(snap, s) : st.jobShipId === s.id ? renderFleetCommissionCardHtml(snap, st, { job: s }) : buttons}
    </div>`;
}

/** AI ships: what each is doing, and buying another. */
export function renderFleetHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const ships = snap.fleetShips;
  const upkeep = Math.round(fleetUpkeep(snap));
  const waiting = (snap.captains ?? []).filter((c) => !c.shipId);
  const locked = ROLES.every((r) => !snap.unlockedResearch.includes(FLEET_RESEARCH[r]));
  const buying = st.open === 'buy-ship' || (ships.length === 0 && !locked);
  return `${pageHeadHtml('AI ships', ships.length ? `${ships.length} of ${snap.fleetLimit}, for ${upkeep.toLocaleString()} cr an hour` : 'They work for you, also while you are away', 'data-emp-back')}
    ${snap.fleetUnpaid ? calloutHtml('Your AI ships have stopped', `Their upkeep of ${upkeep.toLocaleString()} cr an hour is unpaid. They go on as soon as you can pay it.`, '', 'bad') : ''}
    <div class="vw-rows">
      ${ships.map((s) => shipHtml(snap, st, s)).join('')}
      ${ships.length && !locked ? rowHtml({ icon: 'ui_fleet', title: 'Buy another AI ship', sub: `From ${cr(Math.min(...ROLES.map((r) => FLEET_SHIP_DEFS[r].costCredits)))}`, attrs: 'data-emp-open="buy-ship"', open: buying }) : ''}
      ${buying ? renderFleetCommissionCardHtml(snap, st) : ''}
      ${locked ? lockedHtml('Buying AI ships', `after ${escapeHtml(RESEARCH_TREE[FLEET_RESEARCH.miner].name)}`) : ''}
    </div>
    ${waiting.length ? `<h3>Captains without a ship</h3><p class="vw-muted-note">The next ship you buy is theirs.</p><div class="vw-lives">${waiting.map((c) => waitingHtml(snap, c)).join('')}</div>` : ''}`;
}

export function bindFleetEvents(container: HTMLElement, snap: SimStateSnapshot, st: EmpireUiState, dispatch: (cmd: SimCommand) => void, rerender: () => void): void {
  const command = (crewId: number, shipId: string) => {
    st.captainFor = null;
    dispatch({ type: 'CREW_CAPTAIN', crewId, shipId });
    rerender();
  };
  container.querySelectorAll<HTMLButtonElement>('[data-captain-for]').forEach((btn) =>
    btn.addEventListener('click', () => {
      st.captainFor = btn.dataset.captainFor || null;
      rerender();
    }),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-captain-back]').forEach((btn) => btn.addEventListener('click', () => command(Number(btn.dataset.captainBack), '')));
  container.querySelectorAll<HTMLButtonElement>('[data-captain-crew]').forEach((btn) => btn.addEventListener('click', () => command(Number(btn.dataset.captainCrew), btn.dataset.captainShip!)));
  bindFleetCommissionEvents(container, snap, st, dispatch, rerender);
  container.querySelectorAll<HTMLButtonElement>('[data-emp-recall]').forEach((btn) =>
    btn.addEventListener('click', () => {
      dispatch({ type: 'RECALL_FLEET_SHIP', shipId: btn.dataset.empRecall! });
      rerender();
    }),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-emp-call]').forEach((btn) =>
    btn.addEventListener('click', () => {
      dispatch({ type: 'CALL_ESCORT', shipId: btn.dataset.empCall! });
      rerender();
    }),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-emp-job]').forEach((btn) =>
    btn.addEventListener('click', () => {
      const ship = snap.fleetShips.find((s) => s.id === btn.dataset.empJob);
      if (!ship) return;
      Object.assign(st, { jobShipId: ship.id, scrapShipId: null, fleetRole: ship.role, fleetHomeId: ship.homeSystemId, fleetTargetId: ship.targetSystemId, fleetTargetCustomized: true, fleetResource: ship.resourceId });
      rerender();
      container.querySelector('[data-fleet-job]')?.scrollIntoView({ block: 'nearest' });
    }),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-emp-scrap]').forEach((btn) =>
    btn.addEventListener('click', () => {
      st.scrapShipId = btn.dataset.empScrap!;
      rerender();
    }),
  );
  container.querySelector('[data-scrap-cancel]')?.addEventListener('click', () => {
    st.scrapShipId = null;
    rerender();
  });
  const scrapBtn = container.querySelector<HTMLButtonElement>('[data-scrap-confirm]');
  const scrapShip = snap.fleetShips.find((s) => s.id === scrapBtn?.dataset.scrapConfirm);
  if (!scrapBtn || !scrapShip) return;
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
