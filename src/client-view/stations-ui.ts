/** The Empire's page of the player's stations, and the screen where one is put together from parts. */
import { RESOURCES } from '../sim-core/catalog';
import { getStorageUsed } from '../sim-core/empire';
import { starById } from '../sim-core/galaxy';
import { computeGridUpgradeDeltaCost, computeStructureSalvageRefund, gridKey, validateModularGrid } from '../sim-core/modular';
import { createJumpRelayPresetGrid, createStarterStationGrid, GRID_CENTER, GRID_SIZE, GRID_TILE_LIST, GRID_TILES, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import type { AccessMode, GridTileDef, GridTileType, ModularStructure, MultiplayerCommand, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { type EmpireUiState, escapeHtml, pooledCount } from './empire-ui';
import { plainNameNote, whyNoWriting } from './forms';
import { icon } from './icons';
import { renderDefenceHtml } from './raids-ui';
import { pageFoldHtml } from './research-ui';
import { lockedHtml, pageHeadHtml, rowHtml } from './ui-kit';

const cr = (n: number) => `${Math.round(n).toLocaleString()} cr`;

/** What each part is called here, and what it does for the player. */
const PARTS: Record<GridTileType, { name: string; does: string }> = {
  core: { name: 'Core hub', does: 'The middle of every station. Ships dock here' },
  reactor: { name: 'Reactor', does: 'Powers the other parts' },
  relay: { name: 'Jump relay', does: 'Joins this system to your relays, for cheaper and faster jumps' },
  vault: { name: 'Storage', does: 'Room for 220 m³ more' },
  market: { name: 'Market', does: 'Trade, refit and repair here' },
  shield: { name: 'Shield', does: 'Makes the station harder to raid' },
  turret: { name: 'Turret', does: 'Shoots at drones nearby' },
  shipyard: { name: 'Shipyard', does: 'Builds ships and AI ships here, ships twice as fast as in Cradle' },
  lab: { name: 'Research lab', does: 'Makes your research 10% faster, for up to 5 stations' },
  refinery: { name: 'Refinery', does: 'Turns ore into materials, twice as fast as in Cradle' },
  assembly: { name: 'Assembly plant', does: 'Builds modules and their parts, twice as fast as in Cradle' },
  dry_dock: { name: 'Dry dock', does: 'Builds cruisers, one at a time' },
  great_slip: { name: 'Great slip', does: 'Builds capital ships, one at a time' },
};

/** The stations to start from. */
const DESIGNS: Array<{ id: string; name: string; text: string; grid: () => Record<string, GridTileType> }> = [
  { id: 'starter', name: 'Small base', text: 'The least there is. Add parts later', grid: createStarterStationGrid },
  { id: 'trade', name: 'Trading post', text: 'With a market', grid: () => ({ ...createStarterStationGrid(), '3,2': 'market' }) },
  { id: 'relay', name: 'Jump relay', text: 'For cheap and fast jumps', grid: createJumpRelayPresetGrid },
];

const partName = (name: string) => PARTS[GRID_TILE_LIST.find((t) => t.name === name)?.type ?? 'core'].name.toLowerCase();

/** Says in plain words what is wrong with a design. */
export function plainGridError(error: string): string {
  let m = /^Max (\d+) (.+) per structure\.$/.exec(error);
  if (m) return `A station can have only ${m[1]} ${partName(m[2])}.`;
  m = /^(.+) requires researching blueprint "(.+)"\.$/.exec(error);
  if (m) return `Research ${RESEARCH_TREE[m[2] as keyof typeof RESEARCH_TREE]?.name ?? m[2]} before you use a ${partName(m[1])}.`;
  m = /^Power deficit \(-?(\d+)/.exec(error);
  if (m) return `It needs ${m[1]} more power. Add a reactor.`;
  if (error.startsWith('All modules must')) return 'Every part must touch another, all the way to the core hub.';
  return error;
}

/** The station being changed, if the player is where it is. */
export const editedStation = (snap: SimStateSnapshot, st: EmpireUiState): ModularStructure | null =>
  snap.structures.find((s) => s.id === st.editingStructureId && s.systemId === snap.currentSystemId) ?? null;

/** What a design costs, and why it cannot be built now. */
export function buildCheck(snap: SimStateSnapshot, st: EmpireUiState) {
  const editing = editedStation(snap, st);
  const val = validateModularGrid(st.draftGrid, snap.unlockedResearch);
  const delta = editing && computeGridUpgradeDeltaCost(editing.grid, st.draftGrid);
  const credits = delta ? delta.credits : val.totalCreditCost;
  const ore = Object.entries(delta ? delta.ore : val.totalOreCost).filter(([, n]) => (n ?? 0) > 0).map(([id, n]) => ({ id: id as ResourceId, n: n!, have: pooledCount(snap, id as ResourceId, true) }));
  const why = val.errors.map(plainGridError);
  const same = editing && Object.keys({ ...editing.grid, ...st.draftGrid }).every((k) => editing.grid[k] === st.draftGrid[k]);
  if (same) why.push('You have not changed anything yet.');
  if (!why.length) {
    const lacks = [...(credits > snap.player.credits ? [cr(Math.ceil(credits - snap.player.credits))] : []), ...ore.filter((o) => o.have < o.n).map((o) => `${o.n - o.have} ${RESOURCES[o.id].name}`)];
    if (lacks.length) why.push(`You still need ${lacks.join(', ')}.`);
  }
  return { editing, val, credits, ore, why };
}

const gunsText = (dps: number) => {
  const n = Math.round(dps / GRID_TILES.turret.turretDps!);
  return n ? `${n} ${n === 1 ? 'turret' : 'turrets'}, ${dps} damage a second` : 'None';
};
const servicesOf = (s: { hasMarket: boolean; hasShipyard: boolean; hasJumpRelay: boolean }) => [s.hasMarket && 'market', s.hasShipyard && 'shipyard', s.hasJumpRelay && 'jump relay'].filter(Boolean).join(', ');

function stationHtml(snap: SimStateSnapshot, st: EmpireUiState, s: ModularStructure): string {
  const id = escapeHtml(s.id);
  const here = s.systemId === snap.currentSystemId;
  const system = escapeHtml(starById(snap.knownStars, s.systemId)?.name ?? s.systemId);
  const open = st.open === `st:${s.id}`;
  const does = servicesOf(s);
  const row = rowHtml({ icon: 'ui_station', title: escapeHtml(s.name), sub: `${here ? 'Here' : `In ${system}`}${does ? ` · ${does}` : ''}${s.raided ? ' · damaged' : ''}`, tone: s.raided ? 'warn' : '', attrs: `data-emp-open="st:${id}"`, open });
  if (!open) return row;
  const used = getStorageUsed(s.storage);
  const refund = computeStructureSalvageRefund(s.grid);
  const sure = st.confirmDecommStructId === s.id;
  const other = Object.entries(s.grid).map(([, t]) => t).filter((t) => ['lab', 'refinery', 'assembly', 'dry_dock', 'great_slip'].includes(t)).map((t) => PARTS[t].name.toLowerCase());
  const shared = snap.multiplayer?.sharedStructures.find((x) => x.id === s.id && x.ownerId === snap.multiplayer?.playerId);
  const mode = (m: AccessMode, label: string) => `<button type="button" class="vw-choice ${shared?.accessMode === m ? 'active' : ''}" data-mp-access-toggle="${id}" data-mode="${m}" aria-pressed="${shared?.accessMode === m}"><span><strong>${label}</strong></span></button>`;
  const access = shared
    ? `<h4>Who may dock here${s.hasJumpRelay ? ' and use the relay' : ''}?</h4>
      <div class="vw-choices is-three">${mode('PUBLIC', 'Everyone')}${snap.multiplayer?.friends ? mode('FRIENDS', 'Friends') : ''}${mode('PRIVATE', 'Only you')}</div>
      ${s.hasJumpRelay && shared.accessMode === 'PUBLIC' ? `<div class="vw-toll"><label for="toll-${id}">Others pay for a jump (cr)${snap.multiplayer?.friends ? '. Friends pay nothing' : ''}</label><input type="number" inputmode="numeric" id="toll-${id}" min="0" max="50000" value="${shared.tollCredits}" class="vw-input" data-mp-toll-input="${id}" /><button type="button" class="vw-btn vw-btn-accent" data-mp-access-toggle="${id}" data-mode="PUBLIC">Set</button></div>` : ''}`
    : '';
  const facts = [['Shield', `${Math.round(s.shield)} of ${Math.round(s.maxShield)}`], ['Storage', `${Math.round(used)} of ${s.storageCapacity} m³`], ['Guns', gunsText(s.turretDps)], ['Has', [...(does ? [does] : []), ...other].join(', ') || 'Only a dock']];
  return `${row}<div class="vw-row-body">
      <div class="vw-kv-grid">${facts.map(([k, v]) => `<div><div class="vw-kv-label">${k}</div>${v}</div>`).join('')}</div>
      ${renderDefenceHtml(snap, s.id, 'station', escapeHtml)}
      ${access}
      ${here ? `<button type="button" class="vw-btn vw-btn-accent vw-btn-big" data-emp-edit-struct="${id}">Add or remove parts</button>` : `<p>Fly to ${system} to add or remove parts.</p>`}
      <div class="vw-btn-row">${here ? '' : `<button type="button" class="vw-btn vw-btn-accent" data-emp-map="${escapeHtml(s.systemId)}">Show on map</button>`}
      <button type="button" class="vw-btn ${sure ? 'vw-btn-danger' : 'vw-btn-ghost'}" data-emp-decomm-struct="${id}" ${used > 0 ? 'disabled' : ''}>${sure ? `Really take ${escapeHtml(s.name)} apart?` : 'Take it apart'}</button></div>
      <p>${used > 0 ? 'Empty its storage before you take it apart.' : `Taking it apart gives back half: ${cr(refund.credits)} and half the ore.`}</p>
    </div>`;
}

function partsHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const openTo = (t: GridTileDef) => !t.requiresResearch || snap.unlockedResearch.includes(t.requiresResearch);
  const parts = GRID_TILE_LIST.filter((t) => t.type !== 'core');
  const pick = (type: GridTileType | 'erase', ico: string, name: string) => `<button type="button" class="vw-part ${st.selectedBrush === type ? 'active' : ''}" data-emp-brush="${type}" aria-pressed="${st.selectedBrush === type}">${icon(ico, 'md')}${name}</button>`;
  const def = st.selectedBrush === 'erase' ? null : GRID_TILES[st.selectedBrush];
  const ore = def && Object.entries(def.costOre).map(([id, n]) => `${n} ${RESOURCES[id as ResourceId].name}`).join(', ');
  const power = def ? (def.powerDelta > 0 ? `gives ${def.powerDelta} power` : `uses ${-def.powerDelta} power`) : '';
  return `<div class="vw-parts">${parts.filter(openTo).map((t) => pick(t.type, `st_${t.type}`, PARTS[t.type].name)).join('')}${pick('erase', 'ui_close', 'Remove')}</div>
    <p class="vw-part-note" data-testid="part-note">${def ? `<strong>${PARTS[def.type].name}</strong>: ${PARTS[def.type].does}. ${cr(def.costCredits)}, ${ore}; ${power}.` : '<strong>Remove</strong>: tap a part to take it out. You get nothing back for it.'}</p>`;
}

function builderHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const { editing, val, credits, ore, why } = buildCheck(snap, st);
  const star = escapeHtml(snap.activeSystem.star.name);
  const plain = whyNoWriting(snap.multiplayer);
  const naming = editing ? '' : plain
    ? `<p class="vw-muted-note">${plainNameNote(snap.multiplayer, 'The station gets a plain name.')}</p>`
    : `<label class="vw-name-field" for="emp-struct-name">Name<input id="emp-struct-name" class="vw-input" type="text" maxlength="48" value="${escapeHtml(st.draftName)}" placeholder="Name of the station" /></label>`;
  const same = (grid: Record<string, GridTileType>) => Object.keys({ ...grid, ...st.draftGrid }).every((k) => grid[k] === st.draftGrid[k]);
  const designs = editing ? '' : `<h3>Start from a design</h3><div class="vw-choices is-three">${DESIGNS.map((d) => `<button type="button" class="vw-choice ${same(d.grid()) ? 'active' : ''}" data-emp-preset="${d.id}" aria-pressed="${same(d.grid())}"><span><strong>${d.name}</strong><small>${d.text}</small></span></button>`).join('')}</div>`;
  let cells = '';
  for (let gy = 0; gy < GRID_SIZE; gy++) {
    for (let gx = 0; gx < GRID_SIZE; gx++) {
      const key = gridKey(gx, gy);
      const type = st.draftGrid[key];
      const def = type ? GRID_TILES[type] : null;
      const center = gx === GRID_CENTER && gy === GRID_CENTER;
      cells += `<button type="button" class="vw-grid-cell ${def ? 'filled' : ''} ${center ? 'center' : ''}" data-testid="grid-cell-${gx}-${gy}" data-emp-cell="${key}" aria-label="${def ? PARTS[def.type].name : 'Empty'}" ${def ? `style="border-color:${def.color};color:${def.color};background:${def.color}22"` : ''}>${def ? icon(`st_${def.type}`, 'md') : '<span>+</span>'}</button>`;
    }
  }
  const locked = GRID_TILE_LIST.filter((t) => t.requiresResearch && !snap.unlockedResearch.includes(t.requiresResearch));
  const does = servicesOf(val);
  return `${pageHeadHtml(editing ? escapeHtml(editing.name) : 'Build a station', editing ? 'Add or remove parts' : `In ${star}`, 'data-emp-back')}
    <div class="vw-rows vw-builder-top" data-testid="grid-builder">
      ${naming}${designs}
      <h3>${editing ? 'Pick a part, then tap a square' : 'Change it: pick a part, then tap a square'}</h3>
      ${partsHtml(snap, st)}
      <div class="vw-modular-grid">${cells}</div>
      <div class="vw-build-sum"><span>Power <b class="${val.netPower >= 0 ? '' : 'text-danger'}">${val.powerDraw} of ${val.powerGenerated} used</b></span><span>Shield <b>${val.maxShield}</b></span><span>Storage <b>${val.storageCapacity} m³</b></span><span>Guns <b>${gunsText(val.turretDps)}</b></span>${does ? `<span>Has <b>${does}</b></span>` : ''}</div>
      <p class="vw-build-cost">Costs <b class="${snap.player.credits >= credits ? '' : 'text-amber'}">${cr(credits)}</b>${ore.map((o) => `, <b class="${o.have >= o.n ? '' : 'text-amber'}">${o.n} ${escapeHtml(RESOURCES[o.id].name)}</b> (you have ${o.have.toLocaleString()} here)`).join('')}</p>
      ${why.length ? `<div class="vw-why" data-testid="build-why">${why.map((w) => `<p>${escapeHtml(w)}</p>`).join('')}</div>` : ''}
      <button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-emp-commit-struct="1" ${why.length ? 'disabled' : ''}>${editing ? 'Make these changes' : `Build it in ${star}`}</button>
      ${editing ? '<button type="button" class="vw-btn vw-btn-ghost" data-emp-new-struct="1">Build a new station instead</button>' : ''}
      ${locked.length ? pageFoldHtml(st, 'parts', `Parts that open later <small>${locked.length}</small>`, locked.map((t) => lockedHtml(PARTS[t.type].name, `after ${escapeHtml(RESEARCH_TREE[t.requiresResearch!].name)}`)).join('')) : ''}
    </div>`;
}

export function renderStationsHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  if (st.building || editedStation(snap, st)) return builderHtml(snap, st);
  const mine = [...snap.structures].sort((a, b) => Number(b.systemId === snap.currentSystemId) - Number(a.systemId === snap.currentSystemId));
  const star = escapeHtml(snap.activeSystem.star.name);
  return `${pageHeadHtml('Stations', mine.length ? `You have ${mine.length}` : 'Places of your own to dock, store and trade', 'data-emp-back')}
    <div class="vw-rows">${mine.map((s) => stationHtml(snap, st, s)).join('')}
      ${rowHtml({ icon: 'ui_workshop', title: 'Build a station', sub: `In ${star}, from ${cr(STATION_FROM)} and some ore`, attrs: 'data-emp-build="1"' })}
    </div>`;
}

/** What the smallest station costs. */
export const STATION_FROM = validateModularGrid(createStarterStationGrid(), []).totalCreditCost;

/** Puts the builder back to a new station, keeping a design the player was busy with. */
export function stopEditing(st: EmpireUiState): void {
  if (st.editingStructureId) Object.assign(st, { draftGrid: createStarterStationGrid(), draftName: 'Frontier Relay Hub' });
  st.editingStructureId = null;
  st.building = false;
}

export function bindStationsEvents(container: HTMLElement, snap: SimStateSnapshot, st: EmpireUiState, dispatch: (cmd: SimCommand | MultiplayerCommand) => void, rerender: () => void): void {
  const on = (selector: string, run: (data: DOMStringMap) => void) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((b) =>
      b.addEventListener('click', () => {
        run(b.dataset);
        rerender();
      }),
    );
  on('[data-emp-build]', () => {
    stopEditing(st);
    st.building = true;
  });
  on('[data-emp-new-struct]', () => {
    stopEditing(st);
    st.building = true;
  });
  on('[data-emp-brush]', (d) => (st.selectedBrush = d.empBrush as GridTileType | 'erase'));
  on('[data-emp-cell]', (d) => {
    const key = d.empCell!;
    if (key === gridKey(GRID_CENTER, GRID_CENTER)) return;
    if (st.selectedBrush === 'erase') delete st.draftGrid[key];
    else st.draftGrid[key] = st.selectedBrush;
  });
  on('[data-emp-preset]', (d) => (st.draftGrid = DESIGNS.find((x) => x.id === d.empPreset)!.grid()));
  on('[data-emp-edit-struct]', (d) => {
    const target = snap.structures.find((s) => s.id === d.empEditStruct);
    if (target) Object.assign(st, { editingStructureId: target.id, confirmDecommStructId: null, draftGrid: { ...target.grid }, draftName: target.name });
  });
  on('[data-emp-decomm-struct]', (d) => {
    const id = d.empDecommStruct!;
    const sure = st.confirmDecommStructId === id;
    st.confirmDecommStructId = sure ? null : id;
    if (!sure) return;
    stopEditing(st);
    dispatch({ type: 'DECOMMISSION_STRUCTURE', structureId: id });
  });
  on('[data-mp-access-toggle]', (d) => {
    const structureId = d.mpAccessToggle!;
    const input = container.querySelector<HTMLInputElement>(`[data-mp-toll-input="${CSS.escape(structureId)}"]`);
    const now = snap.multiplayer?.sharedStructures.find((s) => s.id === structureId)?.tollCredits ?? 0;
    const tollCredits = Math.min(50000, Math.max(0, Math.floor(Number(input?.value ?? now) || 0)));
    dispatch({ type: 'SET_RELAY_ACCESS', structureId, accessMode: d.mode as AccessMode, tollCredits });
  });
  const name = container.querySelector<HTMLInputElement>('#emp-struct-name');
  name?.addEventListener('input', () => (st.draftName = name.value));
  on('[data-emp-commit-struct]', () => {
    const editing = editedStation(snap, st);
    if (editing) {
      dispatch({ type: 'UPDATE_STRUCTURE_GRID', structureId: editing.id, grid: { ...st.draftGrid } });
      stopEditing(st);
      st.open = `st:${editing.id}`;
    } else {
      dispatch({ type: 'BUILD_STRUCTURE', name: st.draftName || 'Orbital Station', grid: { ...st.draftGrid } });
      st.building = false; // the design stays, in case the game refuses it
    }
  });
}
