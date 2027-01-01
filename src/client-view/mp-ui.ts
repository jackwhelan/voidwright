import { starById, starsNear } from '../sim-core/galaxy';
import { chartedStars } from './starmap';
import { RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { goodsOptions, goodsRank } from './workshop-ui';
import { createStarterStationGrid } from '../sim-core/phase1-catalog';
import { RULES } from '../sim-core/rules';
import { type AccountUiState, newAccountUiState } from './account-ui';
import type { ChatMessage, ContractItem, MarketOrder, MultiplayerCommand, MultiplayerSnapshotExt, NameKind, Notice, ReportReason, ResourceId, SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { plainNameNote, whyNoWriting } from './forms';
import { jobGroup, jobRow } from './haul-ui';
import { hasIcon, icon } from './icons';
import { DEFAULT_SERVER_URL, LEGAL_LINKS, RULES_LINK } from './native';
import { foldHtml } from './open-row';
import { meterHtml } from './ui-kit';

export interface MpUiState {
  serverUrl: string;
  callsign: string;
  authMode: 'guest' | 'register' | 'login';
  statusMsg: string;
  chatChannel: 'global' | 'system';
  resetArmed: boolean;
  /** The message whose report and block buttons are open. */
  chatMenuId: string | null;
  /** The same for a name, as kind:id. */
  nameMenuId: string | null;
  showPilots: boolean;
  showBlocked: boolean;
  deleteOpen: boolean;
  deleteMsg: string;
  renameMsg: string;
  account: AccountUiState;
}

export function createInitialMpUiState(): MpUiState {
  let savedUrl = DEFAULT_SERVER_URL;
  let savedCallsign = 'Pilot-' + Math.floor(100 + Math.random() * 899);
  try {
    const params = new URLSearchParams(window.location.search);
    savedUrl = params.get('server') || window.localStorage.getItem('voidwright_mp_url') || savedUrl;
    savedCallsign = window.localStorage.getItem('voidwright_mp_callsign') || savedCallsign;
  } catch {
    // Ignore in headless/private envs
  }
  return {
    serverUrl: savedUrl,
    callsign: savedCallsign,
    authMode: 'guest',
    statusMsg: '',
    chatChannel: 'global',
    resetArmed: false,
    chatMenuId: null,
    nameMenuId: null,
    showPilots: false,
    showBlocked: false,
    deleteOpen: false,
    deleteMsg: '',
    renameMsg: '',
    account: newAccountUiState(),
  };
}

/** How much of another player's order you can trade right now: limited by your goods here, or your credits. */
export function getFillableUnits(snap: SimStateSnapshot, o: MarketOrder): number {
  if (o.side === 'sell') return Math.max(0, Math.min(o.remaining, Math.floor(snap.player.credits / o.price)));
  const stored = snap.warehouses[snap.currentSystemId]?.[o.resourceId] ?? 0;
  return Math.min(o.remaining, stored + (snap.player.cargo[o.resourceId] ?? 0));
}

function renderPriceHistoryHtml(snap: SimStateSnapshot): string {
  const history = snap.multiplayer?.marketHistory ?? {};
  const rows = RESOURCE_LIST.map((r) => {
    const days = history[r.id] ?? [];
    if (days.length === 0) return '';
    const list = days
      .slice()
      .reverse()
      .map((d) => {
        const date = new Date(d.dayMs).toLocaleDateString(undefined, { day: 'numeric', month: 'short', timeZone: 'UTC' });
        return `${date}: <strong>${Math.round(d.value / d.units).toLocaleString()} cr</strong>, ${d.units.toLocaleString()} sold`;
      });
    return `<div class="vw-list-row"><strong class="vw-with-ico">${icon(r.id)}${escapeHtml(r.name)}</strong><span class="vw-mono-dim" style="text-align:right">${list.join('<br>')}</span></div>`;
  }).join('');
  return rows ? `<div data-testid="price-history">${foldHtml('price-history', 'Prices of the last 7 days', rows)}</div>` : '';
}

export function renderOrdersTabHtml(snap: SimStateSnapshot): string {
  const mp = snap.multiplayer;
  if (!mp) return '<p class="vw-muted-note">Play online to trade with other pilots.</p>';

  const here = snap.currentSystemId;
  const systemName = (id: string) => starById(snap.knownStars, id)?.name ?? id;
  const line = (o: MarketOrder, sub: string, button: string) => `
      <div class="vw-line">
        ${hasIcon(o.resourceId) ? icon(o.resourceId, 'md') : ''}
        <div><strong>${o.remaining.toLocaleString()} ${escapeHtml(RESOURCES[o.resourceId]?.name ?? o.resourceId)}</strong><small>${sub}</small></div>
        <b class="vw-price ${o.side === 'buy' ? 'text-success' : 'text-amber'}">${o.price.toLocaleString()} cr<small>each</small></b>
        ${button}
      </div>`;
  const cancelBtn = (o: MarketOrder) =>
    `<button type="button" class="vw-btn vw-btn-ghost" data-mp-cancel-ord="${escapeHtml(o.id)}">Cancel</button>`;

  // Best offers first: the cheapest goods for sale, and the highest price wanted.
  const local = mp.marketOrders
    .filter((o) => o.systemId === here)
    .sort(
      (a, b) =>
        goodsRank(a.resourceId) - goodsRank(b.resourceId) ||
        RESOURCE_LIST.findIndex((r) => r.id === a.resourceId) - RESOURCE_LIST.findIndex((r) => r.id === b.resourceId) ||
        a.side.localeCompare(b.side) ||
        (a.side === 'sell' ? a.price - b.price : b.price - a.price),
    );
  const remote = mp.marketOrders.filter((o) => o.systemId !== here);

  const row = (o: MarketOrder) => {
    if (o.ownerId === mp.playerId) return line(o, o.side === 'buy' ? 'You want these' : 'You sell these', cancelBtn(o));
    const units = getFillableUnits(snap, o);
    const blocked = o.side === 'buy' ? 'You have none' : 'Can’t afford';
    return line(
      o,
      `${escapeHtml(o.ownerCallsign)} ${o.side === 'buy' ? 'wants these' : 'sells these'}`,
      `<button type="button" class="vw-btn vw-btn-accent" data-mp-fill-ord="${escapeHtml(o.id)}" data-units="${units}" ${units > 0 ? '' : 'disabled'}>${units > 0 ? `${o.side === 'sell' ? 'Buy' : 'Sell'} ${units.toLocaleString()}` : blocked}</button>`,
    );
  };
  const rows = local.map(row).join('');
  const remoteRows = remote.map((o) => line(o, `${o.side === 'buy' ? 'You want these' : 'You sell these'} in ${escapeHtml(systemName(o.systemId))}`, cancelBtn(o))).join('');

  const m = RULES.market;
  const station = mp.sharedStructures?.find((s) => s.id === snap.player.dockedStationId);
  const tax = station?.marketTaxPercent ?? 0;
  const isOwner = station?.hasMarket && station.ownerId === mp.playerId;

  return `
    <div class="vw-group">
      <div class="vw-group-head"><h3>Offers in ${escapeHtml(snap.activeSystem.star.name)} (${local.length})</h3></div>
      ${rows || '<p class="vw-muted-note">No pilot buys or sells here right now. Place an order, and others will see it.</p>'}
    </div>
    ${remoteRows ? `<div class="vw-group"><div class="vw-group-head"><h3>Your offers elsewhere</h3></div>${remoteRows}</div>` : ''}
    <div data-testid="orders-panel">${foldHtml(
      'place-order',
      'Place an order',
      `<div class="vw-fields">
        <label>You want to<select id="mp-ord-side" class="vw-input"><option value="buy">Buy</option><option value="sell">Sell</option></select></label>
        <label>What<select id="mp-ord-res" class="vw-input">${goodsOptions()}</select></label>
        <label>Credits for each<input id="mp-ord-price" class="vw-input" type="number" min="1" value="12" /></label>
        <label>How many<input id="mp-ord-qty" class="vw-input" type="number" min="1" value="10" /></label>
      </div>
      <button id="btn-mp-place-order" type="button" class="vw-btn vw-btn-primary vw-btn-big">Place the order</button>
      <ul>
        <li>It trades at once with the best offers that match. The rest waits up to ${m.orderDays} days.</li>
        <li>Goods come from and go to your warehouse here.</li>
        <li>Placing it costs ${m.listingFeeShare * 100}%, and sellers pay ${m.saleFeeShare * 100}%${tax > 0 ? ` and ${tax}% station tax` : ''} on each sale.</li>
      </ul>`,
    )}</div>
    ${renderPriceHistoryHtml(snap)}
    ${
      isOwner
        ? foldHtml(
            'market-tax',
            'The tax of your station',
            `<div class="vw-fields"><label>Percent of each sale, up to ${m.maxTaxPercent}<input id="mp-market-tax" class="vw-input" type="number" min="0" max="${m.maxTaxPercent}" step="1" value="${tax}" /></label></div>
        <button id="btn-mp-market-tax" type="button" class="vw-btn vw-btn-accent" data-structure="${escapeHtml(station!.id)}">Set the tax</button>`,
            { end: `${tax}%` },
          )
        : ''
    }
    ${foldHtml(
      'send-credits',
      'Send credits to a pilot',
      `<div class="vw-fields">
        <label>Name of the pilot<input id="mp-p2p-target" class="vw-input" type="text" autocomplete="off" /></label>
        <label>Credits<input id="mp-p2p-cr" class="vw-input" type="number" min="0" value="0" /></label>
      </div>
      <button id="btn-mp-p2p" type="button" class="vw-btn vw-btn-accent">Send credits</button>
      <p class="vw-muted-note">Both of you have to be docked in this system.</p>`,
    )}
  `;
}

/** The player's market here, in one line. */
export function ordersStatus(snap: SimStateSnapshot): string {
  const mp = snap.multiplayer;
  const here = (mp?.marketOrders ?? []).filter((o) => o.systemId === snap.currentSystemId && o.ownerId !== mp!.playerId);
  if (here.length === 0) return 'Buy from and sell to other pilots';
  const fit = here.filter((o) => o.side === 'buy' && getFillableUnits(snap, o) > 0).length;
  return fit > 0 ? `${fit} ${fit === 1 ? 'pilot wants' : 'offers for'} goods you have` : `${here.length} ${here.length === 1 ? 'offer' : 'offers'} from pilots here`;
}

type ContractKind = ContractItem['kind'];

/** Chart jobs offer the uncharted systems closest to you. */
const CHART_JOB_LY = 200;
const CHART_JOB_CHOICES = 100;

/** Systems the server will accept as a target for this contract kind. */
export function contractTargetStars(snap: SimStateSnapshot, kind: ContractKind): StarSystemDef[] {
  const publicDocks = new Set(
    (snap.multiplayer?.sharedStructures ?? []).filter((s) => s.accessMode === 'PUBLIC').map((s) => s.systemId),
  );
  if (kind === 'chart') {
    const here = snap.activeSystem.star;
    const near = starsNear(snap.knownStars, here.x, here.y, CHART_JOB_LY).filter((s) => !snap.chartedSystemIds.has(s.id));
    return near.slice(0, CHART_JOB_CHOICES);
  }
  const charted = chartedStars(snap).sort((a, b) => a.distanceLY - b.distanceLY);
  return charted.filter((s) => {
    if (kind === 'haul') return (s.hasCoreStation || publicDocks.has(s.id));
    if (kind === 'bounty') return s.security !== 'CORE';
    return s.id !== snap.currentSystemId;
  });
}

function contractTargetOptionsHtml(snap: SimStateSnapshot, kind: ContractKind): string {
  return (
    contractTargetStars(snap, kind)
      .map((s) => `<option value="${escapeHtml(s.id)}">${escapeHtml(s.name)}</option>`)
      .join('') || '<option value="">No eligible system</option>'
  );
}

export function describeContractTerms(c: ContractItem, stars: readonly StarSystemDef[]): string {
  const where = stars.find((s) => s.id === c.targetSystemId)?.name ?? c.targetSystemId;
  switch (c.kind) {
    case 'haul':
      return c.resourceId && c.quantity
        ? `Deliver ${c.quantity} ${RESOURCES[c.resourceId]?.name ?? c.resourceId} to ${where}`
        : 'No delivery terms (cannot be completed)';
    case 'move':
      return `Move ${c.quantity} ${RESOURCES[c.resourceId!].name} to ${where}`;
    case 'bounty':
      return c.quantity
        ? `Destroy ${c.quantity} drone${c.quantity === 1 ? '' : 's'} in ${where} (pays on final kill)`
        : 'No kill target (cannot be completed)';
    case 'chart':
      return `Share chart data for ${where}`;
    case 'escort':
      return `Meet the issuer in ${where}`;
  }
}

/** The game's own bounties, which change every day. */
export function renderBountyBoardHtml(snap: SimStateSnapshot, open: string | null = null): string {
  if (!snap.board?.jobs.length) return ''; // from a server older than the board
  const hours = Math.max(1, Math.ceil((snap.board.endsAtMs - Date.now()) / 3_600_000));
  const rows = snap.board.jobs
    .map((j, i) => {
      const done = j.kills >= j.count;
      const goods = Object.entries(j.goods).map(([id, n]) => `${n} ${RESOURCES[id as ResourceId].name}`);
      return jobRow(`bounty:${i}`, open, done ? 'ui_check' : 'ui_scan', escapeHtml(j.title), done ? 'Done and paid' : `${j.kills} of ${j.count} destroyed`, `<b>${j.credits.toLocaleString()} cr</b>`, () => `
        ${meterHtml(j.kills, j.count, done ? 'good' : '')}
        <p class="vw-muted-note">${goods.length > 0 ? `You also get ${escapeHtml(goods.join(' and '))}, in your warehouse at Cradle Prime. ` : ''}You don’t have to take this job. Destroy the drones, and you are paid at once.</p>`);
    })
    .join('');
  return jobGroup("Today's bounties", `New ones in ${hours} h`, rows, 'bounty-board');
}

/** What players see for each kind. A "haul" is named after what it asks for, since moving goods is its own kind. */
const KIND_NAMES: Record<ContractKind, string> = { haul: 'Supply', bounty: 'Bounty', chart: 'Chart', escort: 'Escort', move: 'Move' };
const KIND_ICONS: Record<ContractKind, string> = { haul: 'ui_supplies', bounty: 'ui_scan', chart: 'ui_planet', escort: 'ui_shield', move: 'ui_hold' };

export const isContractOfMine = (c: ContractItem, playerId: string): boolean => c.status === 'accepted' && c.assigneeId === playerId;

/** Contracts between players as rows that open. Goods to move are among the hauls. */
function contractRows(snap: SimStateSnapshot, st: Pick<MpUiState, 'nameMenuId'>, open: string | null, which: (c: ContractItem) => boolean): string[] {
  const mp = snap.multiplayer!;
  return mp.contracts
    .filter((c) => c.kind !== 'move' && (c.status === 'open' || c.status === 'accepted') && which(c))
    .map((c) => {
      const mine = isContractOfMine(c, mp.playerId);
      const own = c.issuerId === mp.playerId;
      const sub = mine ? 'You took this job' : own ? (c.status === 'open' ? 'Yours, waiting for a pilot' : 'Yours, a pilot is on it') : `${KIND_NAMES[c.kind]} job from ${escapeHtml(c.issuerCallsign)}${c.status === 'open' ? '' : ', taken'}`;
      return jobRow(`ctr:${c.id}`, open, KIND_ICONS[c.kind], escapeHtml(/^[A-Z]+ Contract$/.test(c.title) ? describeContractTerms(c, snap.knownStars) : c.title), sub, `<b>${c.rewardCredits.toLocaleString()} cr</b>`, () => `
        <p class="vw-muted-note">${escapeHtml(describeContractTerms(c, snap.knownStars))}.${c.collateralCredits > 0 ? ` Whoever takes it leaves ${c.collateralCredits.toLocaleString()} cr as a deposit.` : ''}</p>
        ${c.status === 'open' && !own ? `<button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-mp-accept-ctr="${escapeHtml(c.id)}">Take the job</button>` : ''}
        ${mine && c.kind !== 'bounty' ? `<button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-mp-complete-ctr="${escapeHtml(c.id)}">It is done</button>` : ''}
        ${mine ? `<button type="button" class="vw-btn vw-btn-ghost" data-mp-cancel-ctr="${escapeHtml(c.id)}">Give up</button>` : ''}
        ${own ? `<button type="button" class="vw-btn vw-btn-danger" data-mp-cancel-ctr="${escapeHtml(c.id)}">Withdraw</button>` : ''}
        ${nameMenuButton(mp, 'contract', c.id, c.issuerId, st.nameMenuId)}
        ${nameMenuActions(mp, 'contract', c.id, c.issuerId, c.issuerCallsign, st.nameMenuId)}`);
    });
}

/** The contracts this pilot took, as rows for their own jobs. */
export const ownContractsHtml = (snap: SimStateSnapshot, st: Pick<MpUiState, 'nameMenuId'>, open: string | null): string =>
  snap.multiplayer ? contractRows(snap, st, open, (c) => isContractOfMine(c, snap.multiplayer!.playerId)).join('') : '';

/** Contracts between players, and the forms to post one. */
export function renderContractsTabHtml(snap: SimStateSnapshot, st: Pick<MpUiState, 'nameMenuId'> = { nameMenuId: null }, open: string | null = null): string {
  const mp = snap.multiplayer;
  if (!mp) return '';
  const rows = contractRows(snap, st, open, (c) => !isContractOfMine(c, mp.playerId));
  return `
    ${jobGroup('Other jobs for pilots', '', rows.join('') || '<p class="vw-muted-note">No pilot has posted one right now.</p>')}
    <div data-testid="contracts-panel">${foldHtml(
      'post-contract',
      'Post a job for other pilots',
      `<div class="vw-fields">
        ${whyNoWriting(mp) ? '' : '<label>Title<input id="mp-ctr-title" class="vw-input" type="text" maxlength="64" placeholder="If you like" /></label>'}
        <label>What for<select id="mp-ctr-kind" class="vw-input"><option value="haul">Bring me goods</option><option value="bounty">Destroy drones</option><option value="chart">Share a chart</option><option value="escort">Escort me</option></select></label>
        <label>Where<select id="mp-ctr-target" class="vw-input" aria-label="Target system">${contractTargetOptionsHtml(snap, 'haul')}</select></label>
        <label>Which goods<select id="mp-ctr-res" class="vw-input" aria-label="Resource">${goodsOptions()}</select></label>
        <label>How many<input id="mp-ctr-qty" class="vw-input" type="number" min="1" value="10" placeholder="Units to deliver" aria-label="Quantity" /></label>
        <label>Pay in credits<input id="mp-ctr-reward" class="vw-input" type="number" min="50" value="500" aria-label="Reward in credits" /></label>
        <label>Deposit in credits<input id="mp-ctr-collateral" class="vw-input" type="number" min="0" placeholder="If you like" aria-label="Collateral in credits" /></label>
      </div>
      ${whyNoWriting(mp) ? `<p class="vw-muted-note">${plainNameNote(mp, 'The job gets a plain title.')}</p>` : ''}
      <button id="btn-mp-create-ctr" type="button" class="vw-btn vw-btn-primary vw-btn-big">Post the job</button>`,
    )}</div>
    ${foldHtml(
      'blueprints',
      'Blueprint copies',
      `<p class="vw-muted-note">A copy holds a station design that you can build a few times.</p>
      ${mp.bpcs
        .map(
          (b) => `<div class="vw-line"><div><strong>${escapeHtml(b.name)}</strong><small>${b.runsRemaining} of ${b.maxRuns} uses left</small></div><button type="button" class="vw-btn vw-btn-accent" data-mp-build-bpc="${escapeHtml(b.id)}">Build</button></div>`,
        )
        .join('')}
      <button id="btn-mp-mint-bpc" type="button" class="vw-btn vw-btn-ghost">Make a starter station copy (3 uses)</button>`,
      { end: mp.bpcs.length > 0 ? String(mp.bpcs.length) : '' },
    )}
  `;
}

/** The chat without what blocked pilots say. */
export function readableChat(snap: SimStateSnapshot): ChatMessage[] {
  const blocked = new Set((snap.multiplayer?.blocked ?? []).map((b) => b.playerId));
  return (snap.multiplayer?.chat ?? []).filter((m) => !blocked.has(m.fromPlayerId));
}

const NAME_LABELS: Record<NameKind, string> = { station: 'Report station name', contract: 'Report title', pilot: 'Report callsign' };

function canReportName(mp: MultiplayerSnapshotExt | undefined, ownerId: string): mp is MultiplayerSnapshotExt {
  return mp?.guest !== undefined && Boolean(ownerId) && ownerId !== mp.playerId && !ownerId.startsWith('npc:');
}

/** The button that opens what a player can do about another's name. nameMenuActions goes on a line of its own. */
export function nameMenuButton(mp: MultiplayerSnapshotExt | undefined, kind: NameKind, id: string, ownerId: string, openId: string | null): string {
  if (!canReportName(mp, ownerId)) return '';
  const key = `${kind}:${id}`;
  return `<button type="button" class="vw-chat-more" data-name-menu="${escapeHtml(key)}" aria-expanded="${openId === key}" aria-label="Report or block">⋯</button>`;
}

export function nameMenuActions(mp: MultiplayerSnapshotExt | undefined, kind: NameKind, id: string, ownerId: string, owner: string, openId: string | null): string {
  if (!canReportName(mp, ownerId) || openId !== `${kind}:${id}`) return '';
  const report = (k: NameKind, target: string) =>
    `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-report-name="${k}" data-id="${escapeHtml(target)}">${NAME_LABELS[k]}</button>`;
  const blocked = mp.blocked?.some((b) => b.playerId === ownerId);
  return `<div class="vw-btn-row vw-chat-actions vw-name-actions">
      ${kind === 'pilot' ? '' : report(kind, id)}
      ${report('pilot', ownerId)}
      ${blocked ? '' : `<button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-chat-block="${escapeHtml(ownerId)}">Block ${escapeHtml(owner)}</button>`}
    </div>`;
}

export function bindNameMenus(root: HTMLElement, st: Pick<MpUiState, 'nameMenuId'>, dispatch: (cmd: MultiplayerCommand) => void, redraw: () => void): void {
  root.querySelectorAll<HTMLButtonElement>('[data-name-menu], [data-report-name], .vw-name-actions [data-chat-block]').forEach((b) =>
    b.addEventListener('click', () => {
      const { nameMenu, reportName, id, chatBlock } = b.dataset;
      st.nameMenuId = nameMenu && nameMenu !== st.nameMenuId ? nameMenu : null;
      if (reportName) dispatch({ type: 'REPORT', kind: reportName as NameKind, id: id!, reason: 'abuse' });
      if (chatBlock) dispatch({ type: 'BLOCK_PLAYER', playerId: chatBlock, on: true });
      redraw();
    }),
  );
}

const REPORT_REASONS: [ReportReason, string][] = [
  ['abuse', 'Report abuse'],
  ['spam', 'Report spam'],
  ['other', 'Report other'],
];

function chatLineHtml(m: ChatMessage, canModerate: boolean, canReportCallsign: boolean, open: boolean): string {
  const id = escapeHtml(m.id);
  const name = escapeHtml(m.fromCallsign);
  return `<div class="vw-chat-line">
    <div><strong class="text-teal">${name}</strong>${m.channel === 'system' ? ' <span class="vw-chat-where">in this system</span>' : ''} ${escapeHtml(m.text)}</div>
    ${canModerate ? `<button type="button" class="vw-chat-more" data-chat-menu="${id}" aria-expanded="${open}" aria-label="Report or block ${name}">⋯</button>` : ''}
    ${
      open
        ? `<div class="vw-btn-row vw-chat-actions">
      ${REPORT_REASONS.map(([reason, label]) => `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-chat-report="${id}" data-reason="${reason}">${label}</button>`).join('')}
      ${canReportCallsign ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-chat-report-pilot="${escapeHtml(m.fromPlayerId)}">Report callsign</button>` : ''}
      <button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-chat-block="${escapeHtml(m.fromPlayerId)}">Block ${name}</button>
    </div>`
        : ''
    }
  </div>`;
}

export function renderChatPanelHtml(snap: SimStateSnapshot, st: Pick<MpUiState, 'chatChannel' | 'chatMenuId' | 'showBlocked' | 'showPilots' | 'nameMenuId'>): string {
  const mp = snap.multiplayer;
  const pilots = (mp?.peers ?? []).filter((p) => canReportName(mp, p.playerId) && !mp.blocked?.some((b) => b.playerId === p.playerId));
  const pilotsHtml = pilots.length
    ? `<button id="btn-chat-pilots" type="button" class="vw-link-btn" aria-expanded="${st.showPilots}">Pilots here (${pilots.length})</button>
      ${
        st.showPilots
          ? `<div class="vw-chat-blocked">${pilots
              .map((p) => `<div class="vw-chat-line"><span>${escapeHtml(p.callsign)}</span>${nameMenuButton(mp, 'pilot', p.playerId, p.playerId, st.nameMenuId)}${nameMenuActions(mp, 'pilot', p.playerId, p.playerId, p.callsign, st.nameMenuId)}</div>`)
              .join('')}</div>`
          : ''
      }`
    : '';
  const blocked = snap.multiplayer?.blocked;
  const rows = readableChat(snap)
    .slice(-18)
    .map((m) => {
      const canModerate = Boolean(blocked) && m.fromPlayerId !== snap.multiplayer?.playerId;
      return chatLineHtml(m, canModerate, canReportName(snap.multiplayer, m.fromPlayerId), canModerate && st.chatMenuId === m.id);
    })
    .join('');
  const blockedHtml = blocked?.length
    ? `<button id="btn-chat-blocked" type="button" class="vw-link-btn" aria-expanded="${st.showBlocked}">Blocked pilots (${blocked.length})</button>
      ${
        st.showBlocked
          ? `<div class="vw-chat-blocked">${blocked
              .map((b) => `<div class="vw-list-row"><span>${escapeHtml(b.callsign)}</span><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-chat-unblock="${escapeHtml(b.playerId)}">Unblock</button></div>`)
              .join('')}</div>`
          : ''
      }`
    : '';

  return `
    <div class="vw-chat-wrap">
      ${noticesHtml(mp?.notices ?? [])}
      <div class="vw-chat-log">${rows || '<p class="vw-muted-note">No messages yet.</p>'}</div>
      ${chatInputHtml(mp, st.chatChannel)}
      ${pilotsHtml}
      ${blockedHtml}
    </div>
  `;
}

function noticesHtml(notices: Notice[]): string {
  if (!notices.length) return '';
  return `<div class="vw-operator-notes" data-testid="notices">
      <strong>From the server's operator</strong>
      ${notices.map((n) => `<p>${escapeHtml(n.text)}</p>`).join('')}
      <p class="vw-muted-note">Think it's wrong? The ${RULES_LINK} say what you can do.</p>
      <button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-notices-read="${notices[notices.length - 1].atMs}">I've read this</button>
    </div>`;
}

function chatInputHtml(mp: MultiplayerSnapshotExt | undefined, channel: MpUiState['chatChannel']): string {
  if (mp?.chatClosed) return '<p class="vw-muted-note">Chat is closed for now. You can still read it.</p>';
  if (mp?.guest) {
    return `<p class="vw-muted-note">Guests can read chat. To write, set a password. You keep your pilot.</p>
      <button id="btn-chat-password" type="button" class="vw-btn vw-btn-primary">Set a password</button>`;
  }
  if (mp?.mustAccept) {
    return `<p class="vw-muted-note">Before you write or name anything, please read these: ${LEGAL_LINKS}</p>
      <button id="btn-chat-accept" type="button" class="vw-btn vw-btn-primary">I am 13 or older and accept the rules</button>`;
  }
  return `<p class="vw-muted-note">Strangers read this. Never share your real name, address, school, phone number or photos.</p>
      <div class="vw-chat-input-row">
        <select id="mp-chat-channel" class="vw-input" aria-label="Who can read it">
          <option value="global" ${channel === 'global' ? 'selected' : ''}>Everyone</option>
          <option value="system" ${channel === 'system' ? 'selected' : ''}>This system</option>
        </select>
        <input id="mp-chat-input" data-testid="chat-input" class="vw-input" type="text" maxlength="280" placeholder="Write a message" aria-label="Write a message" />
        <button id="btn-mp-send-chat" type="button" class="vw-btn vw-btn-primary">Send</button>
      </div>`;
}

export function bindChatModeration(
  body: HTMLElement,
  st: Pick<MpUiState, 'chatMenuId' | 'showBlocked' | 'showPilots' | 'nameMenuId'>,
  dispatch: (cmd: MultiplayerCommand) => void,
  redraw: () => void,
): void {
  const onClick = (selector: string, act: (b: HTMLButtonElement) => void) =>
    body.querySelectorAll<HTMLButtonElement>(selector).forEach((b) =>
      b.addEventListener('click', () => {
        act(b);
        redraw();
      }),
    );
  onClick('[data-chat-menu]', (b) => (st.chatMenuId = st.chatMenuId === b.dataset.chatMenu ? null : b.dataset.chatMenu!));
  onClick('[data-chat-report]', (b) => {
    st.chatMenuId = null;
    dispatch({ type: 'REPORT_CHAT', messageId: b.dataset.chatReport!, reason: b.dataset.reason as ReportReason });
  });
  onClick('[data-chat-report-pilot]', (b) => {
    st.chatMenuId = null;
    dispatch({ type: 'REPORT', kind: 'pilot', id: b.dataset.chatReportPilot!, reason: 'abuse' });
  });
  onClick('#btn-chat-accept', () => dispatch({ type: 'ACCEPT_RULES', version: RULES.conductVersion }));
  onClick('[data-notices-read]', (b) => dispatch({ type: 'DISMISS_NOTICES', throughMs: Number(b.dataset.noticesRead) }));
  onClick('#btn-chat-pilots', () => (st.showPilots = !st.showPilots));
  bindNameMenus(body, st, dispatch, redraw);
  onClick('.vw-chat-log [data-chat-block]', (b) => {
    st.chatMenuId = null;
    dispatch({ type: 'BLOCK_PLAYER', playerId: b.dataset.chatBlock!, on: true });
  });
  onClick('[data-chat-unblock]', (b) => dispatch({ type: 'BLOCK_PLAYER', playerId: b.dataset.chatUnblock!, on: false }));
  onClick('#btn-chat-blocked', () => (st.showBlocked = !st.showBlocked));
}

export function bindMpStationEvents(
  container: HTMLElement,
  snap: SimStateSnapshot,
  dispatch: (cmd: MultiplayerCommand) => void,
): void {
  container.querySelector('#btn-mp-place-order')?.addEventListener('click', () => {
    const side = (container.querySelector('#mp-ord-side') as HTMLSelectElement)?.value as 'buy' | 'sell';
    const resourceId = (container.querySelector('#mp-ord-res') as HTMLSelectElement)?.value as ResourceId;
    const price = Number((container.querySelector('#mp-ord-price') as HTMLInputElement)?.value || 0);
    const quantity = Number((container.querySelector('#mp-ord-qty') as HTMLInputElement)?.value || 0);
    dispatch({ type: 'PLACE_MARKET_ORDER', side, resourceId, price, quantity });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-mp-cancel-ord]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'CANCEL_MARKET_ORDER', orderId: b.dataset.mpCancelOrd! })),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-mp-fill-ord]').forEach((b) =>
    b.addEventListener('click', () => {
      const o = snap.multiplayer?.marketOrders.find((x) => x.id === b.dataset.mpFillOrd);
      if (!o) return;
      dispatch({
        type: 'PLACE_MARKET_ORDER',
        side: o.side === 'sell' ? 'buy' : 'sell',
        resourceId: o.resourceId,
        price: o.price,
        quantity: Number(b.dataset.units),
        immediate: true,
      });
    }),
  );
  container.querySelector<HTMLButtonElement>('#btn-mp-market-tax')?.addEventListener('click', (e) => {
    const percent = Number(container.querySelector<HTMLInputElement>('#mp-market-tax')?.value || 0);
    dispatch({ type: 'SET_MARKET_TAX', structureId: (e.currentTarget as HTMLElement).dataset.structure!, percent });
  });
  container.querySelector('#btn-mp-p2p')?.addEventListener('click', () => {
    const targetCallsign = (container.querySelector('#mp-p2p-target') as HTMLInputElement)?.value ?? '';
    const amount = container.querySelector<HTMLInputElement>('#mp-p2p-cr')!;
    dispatch({ type: 'P2P_TRANSFER', targetCallsign, credits: Number(amount.value || 0) });
    amount.value = amount.defaultValue; // so that a second press sends nothing
  });
  const ctrKind = container.querySelector<HTMLSelectElement>('#mp-ctr-kind');
  ctrKind?.addEventListener('change', () => {
    const kind = ctrKind.value as ContractKind;
    container.querySelector('#mp-ctr-target')!.innerHTML = contractTargetOptionsHtml(snap, kind);
    container.querySelector('#mp-ctr-res')!.parentElement!.classList.toggle('hidden', kind !== 'haul');
    const qty = container.querySelector<HTMLInputElement>('#mp-ctr-qty')!;
    qty.parentElement!.classList.toggle('hidden', kind !== 'haul' && kind !== 'bounty');
    qty.placeholder = kind === 'bounty' ? 'Drones to destroy' : 'Units to deliver';
    qty.value = kind === 'bounty' ? '1' : '10';
  });
  container.querySelector('#btn-mp-create-ctr')?.addEventListener('click', () => {
    const title = (container.querySelector('#mp-ctr-title') as HTMLInputElement)?.value ?? '';
    const kind = (container.querySelector('#mp-ctr-kind') as HTMLSelectElement)?.value as 'haul' | 'bounty' | 'chart' | 'escort';
    const rewardCredits = Number((container.querySelector('#mp-ctr-reward') as HTMLInputElement)?.value || 500);
    const targetSystemId = (container.querySelector('#mp-ctr-target') as HTMLSelectElement)?.value ?? '';
    const resourceId = (container.querySelector('#mp-ctr-res') as HTMLSelectElement)?.value as ResourceId;
    const quantity = Number((container.querySelector('#mp-ctr-qty') as HTMLInputElement)?.value || 0);
    dispatch({
      type: 'CREATE_CONTRACT',
      kind,
      targetSystemId,
      rewardCredits,
      collateralCredits: Number(container.querySelector<HTMLInputElement>('#mp-ctr-collateral')?.value || 0),
      title,
      ...(kind === 'haul' ? { resourceId, quantity } : kind === 'bounty' ? { quantity } : {}),
    });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-mp-accept-ctr]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'ACCEPT_CONTRACT', contractId: b.dataset.mpAcceptCtr! })),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-mp-complete-ctr]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'COMPLETE_CONTRACT', contractId: b.dataset.mpCompleteCtr! })),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-mp-cancel-ctr]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'CANCEL_CONTRACT', contractId: b.dataset.mpCancelCtr! })),
  );
  container.querySelector('#btn-mp-mint-bpc')?.addEventListener('click', () => {
    dispatch({ type: 'MINT_BPC', name: 'Starter Hub BP', grid: createStarterStationGrid(), runs: 3 });
  });
  container.querySelectorAll<HTMLButtonElement>('[data-mp-build-bpc]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'BUILD_FROM_BPC', bpcId: b.dataset.mpBuildBpc! })),
  );
}
