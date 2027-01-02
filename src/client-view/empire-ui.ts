import { unshielded } from '../sim-core/sky';
import { bindColonyAmounts, bindColonyEvents, colonyKey, newColonyState, openHolding, renderHoldingsHtml, type ColonyPage, type ColonyUiState } from './colony-ui';
import { monumentsHtml } from './monument-ui';
import { renderRaidsHtml } from './raids-ui';
import { renderHomeHtml, homeKey } from './empire-home';
import { renderCrewHtml } from './crew-page';
import { bindFleetEvents, renderFleetHtml } from './fleet-ui';
import { bindResearchEvents, renderResearchHtml, researchKey } from './research-ui';
import { bindStationsEvents, editedStation, renderStationsHtml, stopEditing } from './stations-ui';
import { pageHeadHtml } from './ui-kit';
import { getStorageUsed } from '../sim-core/empire';
import { createStarterStationGrid } from '../sim-core/phase1-catalog';
import { deliveryPlan } from '../sim-core/buildings';
import type { AutomatedShipRole, GridTileType, MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';

export { bestTake, bindFleetCommissionEvents, fleetStateLabel, isDockedAtShipyard, renderFleetCommissionCardHtml, scrapSummary } from './fleet-ui';

export type EmpireTab = 'summary' | 'outposts' | 'build' | 'research' | 'fleet' | 'crew' | 'monuments' | 'raids';

export interface EmpireUiState {
  /** The page. `summary` is the first. */
  tab: EmpireTab;
  /** The row that is open on it, such as `ship:` and an ID. */
  open: string | null;
  /** Folded parts that the player opened. */
  folds: Record<string, boolean>;
  /** All that needs the player is listed, not only the most urgent. */
  moreNeeds: boolean;
  /** The phone app has yet to ask whether to send notifications. */
  askAlerts: boolean;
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
  /** The AI ship, or the one of the crew, for which the player is choosing who takes command. */
  captainFor: string | null;
  /** The colony whose owner has pressed Let go once. */
  /** The colony or outpost that is open, and where the player is in its pages. */
  colony: ColonyUiState;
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
    askAlerts: false,
    scrollTo: [],
    building: false,
    selectedBrush: 'reactor',
    draftGrid: createStarterStationGrid(),
    draftName: 'Frontier Relay Hub',
    editingStructureId: null,
    confirmDecommStructId: null,
    confirmMonument: null,
    scrapShipId: null,
    jobShipId: null,
    captainFor: null,
    colony: newColonyState(),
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

/** Which page is open, so that a new one starts at its top. */
export const empirePage = (snap: SimStateSnapshot, st: EmpireUiState): string => `${st.tab}:${st.tab === 'build' && (st.building || editedStation(snap, st) !== null)}`;

/** Opens a page with everything on it folded. */
export function goTab(st: EmpireUiState, tab: EmpireTab): void {
  if (tab !== 'build') stopEditing(st);
  Object.assign(st, { tab, open: null, moreNeeds: false, confirmDecommStructId: null, scrapShipId: null, jobShipId: null, captainFor: null, confirmMonument: null });
  openHolding(st.colony, null);
}

/** One step back: from the builder to the stations, from a page to the first. False if that is where the player is. */
export function empireBack(snap: SimStateSnapshot, st: EmpireUiState): boolean {
  if (st.tab === 'summary') return false;
  if (st.tab === 'build' && (st.building || editedStation(snap, st))) {
    stopEditing(st);
    return true;
  }
  if (st.tab === 'outposts' && st.colony.open) {
    if (st.colony.page === 'main') openHolding(st.colony, null);
    else openHolding(st.colony, st.colony.open);
    return true;
  }
  goTab(st, 'summary');
  return true;
}

/** What decides the look of the screen, so that it is only redrawn when that changes. */
export function empireKey(snap: SimStateSnapshot, st: EmpireUiState): string {
  return JSON.stringify([
    { ...st, draftName: '', scrollTo: 0, colony: 0 },
    Math.floor(snap.player.credits), snap.currentSystemId, snap.player.dockedStationId, snap.player.cargo, snap.warehouses, snap.unlockedResearch, snap.holdings,
    snap.structures.map((s) => [s.id, Math.round(s.shield), s.storageCapacity, getStorageUsed(s.storage), s.raided?.slower, s.grid, s.name]),
    snap.fleetUnpaid, snap.fleetShips.map((f) => [f.id, f.state, Math.round(f.cycleProgress * 10), getStorageUsed(f.cargo)]), snap.fleetUpkeep, snap.captains,
    st.tab === 'crew' && [snap.crew, snap.crewSettled], snap.crew?.members.length,
    researchKey(snap), homeKey(snap),
    unshielded(snap).map((r) => [r.starId, r.id, r.cost, Math.ceil(r.inSec / 600)]),
    snap.raids && [snap.raids.raids.map((r) => [r.id, r.points, r.arrived, r.wave, Math.ceil(r.secLeft / 60)]), snap.raids.reports.length, snap.raids.nextMin, snap.raids.peaceHours, snap.raids.holdings],
    snap.strongholds?.map((s) => s.id + s.clues),
    snap.multiplayer?.sharedStructures.filter((s) => s.ownerId === snap.multiplayer?.playerId).map((s) => [s.id, s.accessMode, s.tollCredits]),
    st.tab === 'outposts' && colonyKey(snap, st.colony),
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
    outposts: () => (st.colony.open ? '' : head('Colonies and outposts', '')) + renderHoldingsHtml(snap, st.colony),
    build: () => renderStationsHtml(snap, st),
    research: () => renderResearchHtml(snap, st),
    fleet: () => renderFleetHtml(snap, st),
    crew: () => renderCrewHtml(snap, st),
    monuments: () => monumentsHtml(snap, st),
    raids: () => head('Drone raids', 'Who attacks you, and how safe you are') + renderRaidsHtml(snap, escapeHtml),
  }[st.tab]();
  return `<div class="vw-emp-body">${page}</div>`;
}

export function bindEmpireEvents(
  container: HTMLElement,
  snap: SimStateSnapshot,
  st: EmpireUiState,
  dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
  rerender: () => void,
  openPlanet: (planetId: string, monument?: string, page?: ColonyPage) => void,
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
    Object.assign(st, { open: was ? null : d.empOpen!, confirmDecommStructId: null, jobShipId: null, scrapShipId: null, captainFor: null });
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
    openHolding(st.colony, d.empColony!);
  });
  on('[data-co-fund]', (d) => dispatch({ type: 'SET_CARE_FUND', credits: Number(d.coFund) }));
  on('[data-emp-buy]', (d) => {
    const op = snap.outposts.find((o) => o.id === d.empBuy);
    if (op) dispatch({ type: 'SET_DELIVERY', outpostId: op.id, own: deliveryPlan(op).own, buy: true, keep: deliveryPlan(op).keep });
  });
  container.querySelectorAll<HTMLDetailsElement>('[data-fold]').forEach((d) => d.addEventListener('toggle', () => (st.folds[d.dataset.fold!] = d.open)));
  container.querySelectorAll<HTMLButtonElement>('[data-emp-map]').forEach((btn) => btn.addEventListener('click', () => leave.showOnMap(btn.dataset.empMap!)));
  container.querySelector('[data-emp-close]')?.addEventListener('click', () => leave.close());
  if (st.scrollTo.length) {
    const at = st.scrollTo.map((x) => container.querySelector(x)).find(Boolean);
    st.scrollTo = [];
    (at?.closest('.vw-card') ?? at)?.scrollIntoView({ block: 'start' });
  }

  container.querySelector('[data-emp-raids-read]')?.addEventListener('click', () => {
    dispatch({ type: 'CLOSE_RAID_REPORTS' });
    rerender();
  });
  bindColonyEvents(container, snap, st.colony, dispatch, rerender, openPlanet);
  bindColonyAmounts(container, snap, st.colony, dispatch, rerender);
  bindResearchEvents(container, snap, dispatch, rerender);
  bindStationsEvents(container, snap, st, dispatch, rerender);
  bindFleetEvents(container, snap, st, dispatch, rerender);
}
