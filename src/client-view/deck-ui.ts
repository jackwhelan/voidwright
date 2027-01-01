import { HULLS } from '../sim-core/catalog';
import type { HullId, PlayerState, RemotePeerState, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';

/** Ships that take guests and make goods: who is aboard, who may come, and what the ship does for them. */

const ABOARD = 'aboard-';

export const docksOf = (hullId: HullId): number => HULLS[hullId]?.docks ?? 0;
export const aboardId = (playerId: string): string => ABOARD + playerId;

/** The pilot whose ship an ID names, if it takes guests and is in sight. */
export function captainOf(snap: SimStateSnapshot, id: string | null | undefined): RemotePeerState | undefined {
  if (!id?.startsWith(ABOARD)) return undefined;
  return snap.multiplayer?.peers.find((p) => p.playerId === id.slice(ABOARD.length));
}

export const isAboard = (p: PlayerState): boolean => p.dockedStationId?.startsWith(ABOARD) ?? false;

/** The place of a player's own flying factory, or that of the ship they are aboard, and the tiles it has. */
export function flyingFactory(snap: SimStateSnapshot): { id: string; tiles: string[] } | null {
  const p = snap.player;
  const captain = captainOf(snap, p.dockedStationId);
  if (isAboard(p) && !captain) return null;
  const tiles = HULLS[captain?.hullId ?? p.hullId]?.makes;
  return tiles?.length ? { id: captain ? p.dockedStationId! : aboardId(snap.multiplayer?.playerId ?? 'solo'), tiles } : null;
}

const others = (snap: SimStateSnapshot) => (snap.multiplayer?.peers ?? []).filter((p) => p.playerId !== snap.multiplayer!.playerId);

export const deckKey = (snap: SimStateSnapshot): unknown => [snap.player.openDocks, snap.player.invited, snap.player.order.type, others(snap).map((p) => [p.playerId, p.dockedStationId])];

export function renderDeckHtml(snap: SimStateSnapshot): string {
  const p = snap.player;
  if (isAboard(p)) {
    return `
      <div class="vw-card">
        <p class="vw-muted-note">You go where the captain goes, jumps too. Your hull is repaired for free, and nothing can harm you here. Undock to fly on by yourself.</p>
        <button type="button" class="vw-btn vw-btn-accent" data-deck="fuel" ${p.fuel >= snap.stats.maxFuel - 1 ? 'disabled' : ''}>${p.fuel >= snap.stats.maxFuel - 1 ? 'Your tank is full' : 'Fill my tank from theirs'}</button>
      </div>`;
  }
  const ship = p.ships.find((s) => s.id === p.shipId);
  const small = p.ships.find((s) => s.id === ship?.carries);
  const hangar = `
    <div class="vw-section-label">Hangar</div>
    ${
      small
        ? `<p class="vw-muted-note">Launch, and the ${escapeHtml(HULLS[p.hullId].name)} waits here with nobody aboard, where nothing harms it. Fly back to board it again.</p>
           <button type="button" class="vw-btn vw-btn-accent" data-deck="launch" data-ship="${small.id}">Launch the ${escapeHtml(HULLS[small.chassis]?.name ?? 'Ship')}</button>`
        : '<p class="vw-muted-note">Empty. Dock at a shipyard, open <strong>Ship</strong>, then <strong>Change or buy a ship</strong>, tap a small ship and put it in the hangar. One you fly here in comes aboard by itself.</p>'
    }`;
  if (!snap.multiplayer || !docksOf(p.hullId)) return `<div class="vw-card">${hangar}</div>`;
  const mine = aboardId(snap.multiplayer.playerId);
  const rows = others(snap).map((o) => {
    const invited = p.invited?.includes(o.playerId);
    return `<div class="vw-list-row"><div>${escapeHtml(o.callsign)}<div class="vw-mono-dim">${o.dockedStationId === mine ? 'Aboard' : invited ? 'Invited' : 'In this system'}</div></div>
      <button type="button" class="vw-btn vw-btn-ghost" data-deck="invite" data-pilot="${escapeHtml(o.playerId)}" data-on="${invited ? '' : '1'}">${invited ? 'Uninvite' : 'Invite'}</button></div>`;
  });
  return `
    <div class="vw-card">
      <div class="vw-section-label">Guests (${others(snap).filter((o) => o.dockedStationId === mine).length} of ${docksOf(p.hullId)})</div>
      <p class="vw-muted-note">Guests jump along, can use your workshop, and may fill their tank down to a quarter of yours.</p>
      <label class="vw-mono-dim"><input type="checkbox" data-deck="open" ${p.openDocks ? 'checked' : ''} /> Anyone may dock</label>
      ${rows.join('') || '<p class="vw-muted-note">No other pilots in this system.</p>'}
      ${hangar}
    </div>`;
}

/** Who and what is aboard, in one line. */
export function deckStatus(snap: SimStateSnapshot): string {
  const p = snap.player;
  if (isAboard(p)) return 'You are a guest. Fill your tank here';
  const small = p.ships.find((s) => s.id === p.ships.find((x) => x.id === p.shipId)?.carries);
  const inside = small ? `Your ${escapeHtml(HULLS[small.chassis]?.name ?? 'ship')} is in the hangar` : 'The hangar is empty';
  if (!snap.multiplayer || !docksOf(p.hullId)) return inside;
  return `${others(snap).filter((o) => o.dockedStationId === aboardId(snap.multiplayer!.playerId)).length} of ${docksOf(p.hullId)} guests. ${inside}`;
}

export function bindDeckEvents(root: HTMLElement, dispatch: (cmd: SimCommand) => void): void {
  root.querySelectorAll<HTMLElement>('[data-deck]').forEach((el) => {
    const { deck, ship, pilot, on } = el.dataset;
    if (deck === 'open') el.addEventListener('change', () => dispatch({ type: 'OPEN_DOCKS', open: (el as HTMLInputElement).checked }));
    if (deck === 'fuel') el.addEventListener('click', () => dispatch({ type: 'FUEL_ABOARD' }));
    if (deck === 'launch') el.addEventListener('click', () => dispatch({ type: 'BOARD_SHIP', shipId: Number(ship), bringParts: false }));
    if (deck === 'invite') el.addEventListener('click', () => dispatch({ type: 'INVITE_ABOARD', playerId: pilot!, invite: !!on }));
  });
}
