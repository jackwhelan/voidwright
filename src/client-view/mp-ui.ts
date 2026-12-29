import { RESOURCE_LIST, RESOURCES } from '../sim-core/catalog';
import { createStarterStationGrid } from '../sim-core/phase1-catalog';
import { computeCargoUsed } from '../sim-core/queries';
import type { ContractItem, MarketOrder, MultiplayerCommand, ResourceId, SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import type { ConnectionState, TransportMode } from './transport';

export interface MpUiState {
  serverUrl: string;
  callsign: string;
  authMode: 'guest' | 'register' | 'login';
  statusMsg: string;
  chatChannel: 'global' | 'system';
  resetArmed: boolean;
}

export function createInitialMpUiState(): MpUiState {
  let savedUrl = 'ws://localhost:8080/ws';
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
  };
}

export function renderMpSettingsHtml(
  mode: TransportMode,
  connState: ConnectionState,
  rttMs: number | null,
  onlineCount: number,
  muted: boolean,
  canInstallPwa: boolean,
  st: MpUiState,
): string {
  const connBadge =
    mode === 'solo'
      ? '<span class="vw-badge badge-safe">SOLO OFFLINE</span>'
      : connState === 'connected'
        ? `<span class="vw-badge badge-safe">LIVE · ${rttMs ?? '--'}ms · ${onlineCount} online</span>`
        : `<span class="vw-badge badge-warn">${escapeHtml(connState.toUpperCase())}</span>`;

  return `
    <div class="vw-card">
      <div class="vw-card-head">
        <div class="vw-card-title">Universe Mode</div>
        ${connBadge}
      </div>
      <p class="vw-muted-note">Voidwright runs 100% offline in Solo mode on GitHub Pages. Connect to a Voidwright Go shard (<code>wss://</code> on HTTPS) for persistent multiplayer.</p>
      <div class="vw-form-grid" style="margin-top:8px;">
        <input id="mp-server-url" class="vw-input" type="text" value="${escapeHtml(st.serverUrl)}" placeholder="wss://your-shard.example/ws" />
        <input id="mp-callsign" class="vw-input" type="text" maxlength="24" value="${escapeHtml(st.callsign)}" placeholder="Callsign (2-24 chars)" />
        <select id="mp-auth-mode" class="vw-input">
          <option value="guest" ${st.authMode === 'guest' ? 'selected' : ''}>Quick Guest</option>
          <option value="register" ${st.authMode === 'register' ? 'selected' : ''}>Register Account</option>
          <option value="login" ${st.authMode === 'login' ? 'selected' : ''}>Account Login</option>
        </select>
        ${st.authMode !== 'guest' ? '<input id="mp-password" class="vw-input" type="password" placeholder="Password (6+ chars)" />' : ''}
      </div>
      ${st.statusMsg ? `<div class="vw-mono-dim text-amber" style="margin:6px 0;">${escapeHtml(st.statusMsg)}</div>` : ''}
      <div class="vw-btn-row" style="margin-top:8px;">
        <button id="btn-mp-connect" type="button" class="vw-btn vw-btn-xs vw-btn-accent">${mode === 'multiplayer' ? 'Reconnect' : 'Connect to Shard'}</button>
        ${mode === 'multiplayer' ? '<button id="btn-mp-solo" type="button" class="vw-btn vw-btn-xs vw-btn-amber">Return to Solo Offline</button>' : ''}
      </div>
    </div>
    <div class="vw-card">
      <div class="vw-card-title">Audio, Mobile App &amp; Local Save</div>
      <div class="vw-btn-row">
        <button id="btn-toggle-audio" type="button" class="vw-btn vw-btn-xs vw-btn-ghost">${muted ? 'Unmute Audio SFX' : 'Mute Audio SFX'}</button>
        ${canInstallPwa ? '<button id="btn-install-pwa" type="button" class="vw-btn vw-btn-xs vw-btn-accent">Install Voidwright App</button>' : ''}
        <button id="btn-desktop-reset-save" type="button" class="vw-btn vw-btn-xs vw-btn-danger">${st.resetArmed ? 'Confirm Reset Save!' : 'Reset Local Save'}</button>
      </div>
      ${!canInstallPwa ? '<p class="vw-muted-note" style="margin-top:6px;">iOS Safari tip: tap Share → Add to Home Screen for fullscreen mobile play.</p>' : ''}
    </div>
  `;
}

/** How much of another player's order you can trade right now: limited by your cargo, or your hold and credits. */
export function getFillableUnits(snap: SimStateSnapshot, o: MarketOrder): number {
  if (o.side === 'buy') return Math.min(o.remaining, snap.player.cargo[o.resourceId] ?? 0);
  const free = snap.stats.cargoCapacity - computeCargoUsed(snap.player.cargo);
  const fits = Math.floor((free + 1e-9) / RESOURCES[o.resourceId].volumePerUnit);
  return Math.max(0, Math.min(o.remaining, fits, Math.floor(snap.player.credits / o.price)));
}

export function renderOrdersTabHtml(snap: SimStateSnapshot): string {
  const mp = snap.multiplayer;
  if (!mp) return '<p class="vw-muted-note">Connect to a Multiplayer shard to trade on player order books.</p>';

  const here = snap.currentSystemId;
  const systemName = (id: string) => snap.knownStars.find((s) => s.id === id)?.name ?? id;
  const resName = (o: MarketOrder) => RESOURCES[o.resourceId]?.shortName ?? escapeHtml(o.resourceId);
  const orderLine = (o: MarketOrder) =>
    `<strong class="${o.side === 'buy' ? 'text-success' : 'text-amber'}">${o.side.toUpperCase()}</strong>
          ${o.remaining}/${o.quantity} ${resName(o)} @ <strong>${o.price} cr</strong>`;
  const cancelBtn = (o: MarketOrder) =>
    `<button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-mp-cancel-ord="${escapeHtml(o.id)}">Cancel</button>`;

  const local = mp.marketOrders.filter((o) => o.systemId === here && o.remaining > 0);
  const remote = mp.marketOrders.filter((o) => o.systemId !== here && o.remaining > 0);
  const pickups = mp.marketOrders.filter((o) => (o.uncollected ?? 0) > 0);

  const rows = local
    .map((o) => {
      const verb = o.side === 'sell' ? 'Buy' : 'Sell';
      const units = getFillableUnits(snap, o);
      const blocked = o.side === 'buy' ? 'None to sell' : snap.player.credits < o.price ? 'Not enough cr' : 'Hold full';
      return `
      <div class="vw-list-row">
        <div>
          ${orderLine(o)}
          <div class="vw-mono-dim">by ${escapeHtml(o.ownerCallsign)}</div>
        </div>
        ${
          o.ownerId === mp.playerId
            ? cancelBtn(o)
            : `<button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-mp-fill-ord="${escapeHtml(o.id)}:${units}" ${units > 0 ? '' : 'disabled'}>${units > 0 ? `${verb} ${units}` : blocked}</button>`
        }
      </div>`;
    })
    .join('');

  const pickupRows = pickups
    .map(
      (o) => `
      <div class="vw-list-row">
        <div><strong>${o.uncollected} ${resName(o)}</strong><div class="vw-mono-dim">in ${escapeHtml(systemName(o.systemId))}</div></div>
        ${o.systemId === here ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-mp-collect-ord="${escapeHtml(o.id)}">Collect</button>` : '<span class="vw-mono-dim">Dock there to collect</span>'}
      </div>`,
    )
    .join('');

  const remoteRows = remote
    .map(
      (o) => `
      <div class="vw-list-row">
        <div>${orderLine(o)}<div class="vw-mono-dim">in ${escapeHtml(systemName(o.systemId))}</div></div>
        ${cancelBtn(o)}
      </div>`,
    )
    .join('');

  return `
    ${pickupRows ? `<div class="vw-card" data-testid="order-pickups"><div class="vw-card-title">Goods to Collect</div>${pickupRows}</div>` : ''}
    <div class="vw-card" data-testid="orders-panel">
      <div class="vw-card-title">Post Station Order</div>
      <div class="vw-form-grid">
        <select id="mp-ord-side" class="vw-input"><option value="buy">Buy</option><option value="sell">Sell</option></select>
        <select id="mp-ord-res" class="vw-input">${RESOURCE_LIST.map((r) => `<option value="${r.id}">${escapeHtml(r.shortName)}</option>`).join('')}</select>
        <input id="mp-ord-price" class="vw-input" type="number" min="1" value="12" placeholder="Price" />
        <input id="mp-ord-qty" class="vw-input" type="number" min="1" value="10" placeholder="Qty" />
      </div>
      <button id="btn-mp-place-order" type="button" class="vw-btn vw-btn-xs vw-btn-amber" style="margin-top:6px;">Submit Order</button>
    </div>
    <div class="vw-card">
      <div class="vw-card-title">Open Orders in ${escapeHtml(snap.activeSystem.star.name)} (${local.length})</div>
      ${rows || '<p class="vw-muted-note">No open player orders here.</p>'}
    </div>
    ${remoteRows ? `<div class="vw-card"><div class="vw-card-title">Your Orders Elsewhere</div>${remoteRows}</div>` : ''}
    <div class="vw-card">
      <div class="vw-card-title">Direct P2P Transfer (Same Dock)</div>
      <div class="vw-form-grid">
        <input id="mp-p2p-target" class="vw-input" type="text" placeholder="Pilot callsign" />
        <input id="mp-p2p-cr" class="vw-input" type="number" min="0" value="0" placeholder="Credits" />
      </div>
      <button id="btn-mp-p2p" type="button" class="vw-btn vw-btn-xs vw-btn-ghost" style="margin-top:6px;">Send Credits</button>
    </div>
  `;
}

type ContractKind = ContractItem['kind'];

/** Systems the server will accept as a target for this contract kind. */
export function contractTargetStars(snap: SimStateSnapshot, kind: ContractKind): StarSystemDef[] {
  const publicDocks = new Set(
    (snap.multiplayer?.sharedStructures ?? []).filter((s) => s.accessMode === 'PUBLIC').map((s) => s.systemId),
  );
  return snap.knownStars.filter((s) => {
    const charted = snap.chartedSystemIds.has(s.id);
    if (kind === 'chart') return !charted;
    if (kind === 'haul') return charted && (s.hasCoreStation || publicDocks.has(s.id));
    if (kind === 'bounty') return charted && s.security !== 'CORE';
    return charted && s.id !== snap.currentSystemId;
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
        ? `Deliver ${c.quantity} ${RESOURCES[c.resourceId]?.shortName ?? c.resourceId} to ${where}`
        : 'No delivery terms (cannot be completed)';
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

export function renderContractsTabHtml(snap: SimStateSnapshot): string {
  const mp = snap.multiplayer;
  if (!mp) return '<p class="vw-muted-note">Connect to a Multiplayer shard to browse Contracts &amp; Bounties.</p>';

  const list = mp.contracts
    .filter((c) => c.status !== 'cancelled')
    .map(
      (c) => `
      <div class="vw-list-row">
        <div>
          <strong>${escapeHtml(c.title)}</strong> <span class="vw-badge ${c.status === 'completed' ? 'badge-safe' : 'badge-warn'}">${escapeHtml(c.status.toUpperCase())}</span>
          <div class="vw-mono-dim">${escapeHtml(c.kind.toUpperCase())} · ${c.rewardCredits.toLocaleString()} cr · by ${escapeHtml(c.issuerCallsign)}</div>
          <div class="vw-mono-dim">${escapeHtml(describeContractTerms(c, snap.knownStars))}${c.collateralCredits > 0 ? ` · ${c.collateralCredits.toLocaleString()} cr collateral` : ''}</div>
        </div>
        <div class="vw-btn-row">
          ${c.status === 'open' && c.issuerId !== mp.playerId ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-mp-accept-ctr="${escapeHtml(c.id)}">Accept</button>` : ''}
          ${c.status === 'accepted' && c.assigneeId === mp.playerId && c.kind !== 'bounty' ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-mp-complete-ctr="${escapeHtml(c.id)}">Complete</button>` : ''}
          ${c.status === 'accepted' && c.assigneeId === mp.playerId ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-mp-cancel-ctr="${escapeHtml(c.id)}">Abandon</button>` : ''}
          ${(c.status === 'open' || c.status === 'accepted') && c.issuerId === mp.playerId ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-danger" data-mp-cancel-ctr="${escapeHtml(c.id)}">Cancel</button>` : ''}
        </div>
      </div>`,
    )
    .join('');

  return `
    <div class="vw-card" data-testid="contracts-panel">
      <div class="vw-card-title">Create Contract / Bounty</div>
      <div class="vw-form-grid">
        <input id="mp-ctr-title" class="vw-input" type="text" maxlength="64" placeholder="Contract title" />
        <select id="mp-ctr-kind" class="vw-input"><option value="haul">Haul</option><option value="bounty">Bounty</option><option value="chart">Chart</option><option value="escort">Escort</option></select>
        <select id="mp-ctr-target" class="vw-input" aria-label="Target system">${contractTargetOptionsHtml(snap, 'haul')}</select>
        <select id="mp-ctr-res" class="vw-input" aria-label="Resource">${RESOURCE_LIST.map((r) => `<option value="${r.id}">${escapeHtml(r.name)}</option>`).join('')}</select>
        <input id="mp-ctr-qty" class="vw-input" type="number" min="1" value="10" placeholder="Units to deliver" aria-label="Quantity" />
        <input id="mp-ctr-reward" class="vw-input" type="number" min="50" value="500" placeholder="Reward cr" />
      </div>
      <button id="btn-mp-create-ctr" type="button" class="vw-btn vw-btn-xs vw-btn-amber" style="margin-top:6px;">Post Contract</button>
    </div>
    <div class="vw-card">
      <div class="vw-card-title">Active Board (${mp.contracts.length})</div>
      ${list || '<p class="vw-muted-note">No active contracts posted yet.</p>'}
    </div>
    <div class="vw-card">
      <div class="vw-card-title">Blueprint Copies (${mp.bpcs.length})</div>
      <button id="btn-mp-mint-bpc" type="button" class="vw-btn vw-btn-xs vw-btn-ghost">Mint Starter Hub BPC (3 runs)</button>
      ${mp.bpcs
        .map(
          (b) => `<div class="vw-list-row" style="margin-top:6px;"><span>${escapeHtml(b.name)} (${b.runsRemaining}/${b.maxRuns} runs)</span><button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-mp-build-bpc="${escapeHtml(b.id)}">Build</button></div>`,
        )
        .join('')}
    </div>
  `;
}

export function renderChatPanelHtml(snap: SimStateSnapshot, channel: 'global' | 'system'): string {
  const msgs = snap.multiplayer?.chat ?? [];
  const rows = msgs
    .slice(-18)
    .map(
      (m) => `<div class="vw-chat-line"><span class="vw-mono-dim">[${escapeHtml(m.channel.toUpperCase())}]</span> <strong class="text-teal">${escapeHtml(m.fromCallsign)}:</strong> ${escapeHtml(m.text)}</div>`,
    )
    .join('');

  return `
    <div class="vw-chat-wrap">
      <div class="vw-chat-log">${rows || '<div class="vw-mono-dim">No sector transmissions yet.</div>'}</div>
      <div class="vw-chat-input-row">
        <select id="mp-chat-channel" class="vw-input" style="max-width:86px;">
          <option value="global" ${channel === 'global' ? 'selected' : ''}>Global</option>
          <option value="system" ${channel === 'system' ? 'selected' : ''}>System</option>
        </select>
        <input id="mp-chat-input" data-testid="chat-input" class="vw-input" type="text" maxlength="280" placeholder="Transmit message..." />
        <button id="btn-mp-send-chat" type="button" class="vw-btn vw-btn-xs vw-btn-accent">Send</button>
      </div>
    </div>
  `;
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
  container.querySelectorAll<HTMLButtonElement>('[data-mp-collect-ord]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'COLLECT_MARKET_ORDER', orderId: b.dataset.mpCollectOrd! })),
  );
  container.querySelectorAll<HTMLButtonElement>('[data-mp-fill-ord]').forEach((b) =>
    b.addEventListener('click', () => {
      const [orderId, qty] = b.dataset.mpFillOrd!.split(':');
      dispatch({ type: 'FILL_MARKET_ORDER', orderId, quantity: Number(qty) });
    }),
  );
  container.querySelector('#btn-mp-p2p')?.addEventListener('click', () => {
    const targetCallsign = (container.querySelector('#mp-p2p-target') as HTMLInputElement)?.value ?? '';
    const credits = Number((container.querySelector('#mp-p2p-cr') as HTMLInputElement)?.value || 0);
    dispatch({ type: 'P2P_TRANSFER', targetCallsign, credits });
  });
  const ctrKind = container.querySelector<HTMLSelectElement>('#mp-ctr-kind');
  ctrKind?.addEventListener('change', () => {
    const kind = ctrKind.value as ContractKind;
    container.querySelector('#mp-ctr-target')!.innerHTML = contractTargetOptionsHtml(snap, kind);
    container.querySelector('#mp-ctr-res')!.classList.toggle('hidden', kind !== 'haul');
    const qty = container.querySelector<HTMLInputElement>('#mp-ctr-qty')!;
    qty.classList.toggle('hidden', kind !== 'haul' && kind !== 'bounty');
    qty.placeholder = kind === 'bounty' ? 'Drones to destroy' : 'Units to deliver';
    qty.value = kind === 'bounty' ? '1' : '10';
  });
  container.querySelector('#btn-mp-create-ctr')?.addEventListener('click', () => {
    const title = (container.querySelector('#mp-ctr-title') as HTMLInputElement)?.value ?? 'Contract';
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
