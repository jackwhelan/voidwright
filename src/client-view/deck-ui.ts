import { HULLS } from '../sim-core/catalog';
import type { HullId, PlayerState, RemotePeerState, Ship, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';

/** Ships that take guests and small ships: who is aboard, who may come, and what the ship does for them. */

const ABOARD = 'aboard-';

export const docksOf = (hullId: HullId): number => HULLS[hullId]?.docks ?? 0;
export const aboardId = (playerId: string): string => ABOARD + playerId;

/** The pilot whose ship an ID names, if they still fly one that takes guests and are in sight. */
export function captainOf(snap: SimStateSnapshot, id: string | null | undefined): RemotePeerState | undefined {
  if (!id?.startsWith(ABOARD)) return undefined;
  return snap.multiplayer?.peers.find((p) => p.playerId === id.slice(ABOARD.length) && docksOf(p.hullId) > 0);
}

export const isAboard = (p: PlayerState): boolean => p.dockedStationId?.startsWith(ABOARD) ?? false;

/** The place of a player's own flying factory, or that of the ship they are aboard, and the tiles it has. */
export function flyingFactory(snap: SimStateSnapshot): { id: string; tiles: string[] } | null {
  const p = snap.player;
  const aboard = isAboard(p);
  const tiles = HULLS[(aboard && snap.hostHull) || p.hullId]?.makes;
  return tiles?.length ? { id: aboard ? p.dockedStationId! : aboardId(snap.multiplayer?.playerId ?? 'solo'), tiles } : null;
}

/** The ships in the hangar of the one being flown. */
export function hangarShips(p: PlayerState): Ship[] {
  const ids = p.ships.find((s) => s.id === p.shipId)?.carries ?? [];
  return ids.flatMap((id) => p.ships.find((s) => s.id === id) ?? []);
}

/** The ships whose parts can be changed where the pilot is because it is a home: those in its hangar, or a guest's own. */
export function refitsAboard(snap: SimStateSnapshot): Ship[] {
  const p = snap.player;
  if (isAboard(p)) return HULLS[snap.hostHull || p.hullId]?.home ? p.ships.filter((s) => s.id === p.shipId) : [];
  return HULLS[p.hullId]?.home ? hangarShips(p) : [];
}

const others = (snap: SimStateSnapshot) => (snap.multiplayer?.peers ?? []).filter((p) => p.playerId !== snap.multiplayer!.playerId);

export const deckKey = (snap: SimStateSnapshot): unknown => [snap.player.openDocks, snap.player.friendsDock, snap.player.invited, snap.player.order.type, others(snap).map((p) => [p.playerId, p.dockedStationId]), snap.guestsAboard, hangarShips(snap.player).map((s) => [s.id, s.damage, s.away]), snap.expedition?.ship];

export function renderDeckHtml(snap: SimStateSnapshot): string {
  const p = snap.player;
  if (isAboard(p)) {
    return `
      <div class="vw-card">
        <p class="vw-muted-note">You go where the captain goes, jumps too. Your hull is repaired for free, and nothing can harm you here. Undock to fly on by yourself.</p>
        <button type="button" class="vw-btn vw-btn-accent" data-deck="fuel" ${p.fuel >= snap.stats.maxFuel - 1 ? 'disabled' : ''}>${p.fuel >= snap.stats.maxFuel - 1 ? 'Your tank is full' : 'Fill my tank from theirs'}</button>
        ${refitsAboard(snap).length ? `<button type="button" class="vw-btn" data-deck="parts" data-ship="${p.shipId}">Change my parts</button>` : ''}
      </div>`;
  }
  const inside = hangarShips(p);
  const { name, hangar: room = 0, home } = HULLS[p.hullId];
  const mends = snap.unlockedResearch.includes('hangar_decks');
  const hangar = `
    <div class="vw-section-label">Hangar${room > 1 ? ` (${inside.length} of ${room})` : ''}</div>
    ${inside
      .map((s) => `<div class="vw-list-row" data-testid="hangar-ship"><div>${escapeHtml(HULLS[s.chassis]?.name ?? 'Ship')}<div class="vw-mono-dim">${s.away ? 'Out with your crew' : s.damage ? `Hull ${Math.round((1 - s.damage) * 100)}%${mends ? ', being repaired' : ''}` : 'Ready to fly'}</div></div>
        ${s.away ? '' : `<div class="vw-btn-row">${home ? `<button type="button" class="vw-btn vw-btn-ghost" data-deck="parts" data-ship="${s.id}">Parts</button>` : ''}<button type="button" class="vw-btn vw-btn-accent" data-deck="launch" data-ship="${s.id}">Launch</button></div>`}</div>`)
      .join('')}
    ${home && (inside.length || snap.expedition?.ship) ? `<button type="button" class="vw-btn vw-btn-accent" data-deck="crew">${snap.expedition?.ship ? 'See how your crew is doing' : 'Send a crew down to a planet'}</button>` : ''}
    <p class="vw-muted-note">${
      inside.length
        ? `Launch ${inside.length > 1 ? 'one' : 'it'}, and the ${escapeHtml(name)} waits here with nobody aboard, where nothing harms it. Fly back to board it again. In a fight you can get away like this, but the ${escapeHtml(name)} stays in it and can be crippled.`
        : 'Empty. Dock at a shipyard, open <strong>Ship</strong>, then <strong>Change or buy a ship</strong>, tap a small ship and put it in the hangar. One you fly here in comes aboard by itself.'
    }</p>`;
  if (!snap.multiplayer || !docksOf(p.hullId)) return `<div class="vw-card">${hangar}</div>`;
  const dock = (who: string, label: string, active: boolean) => `<button type="button" class="vw-choice ${active ? 'active' : ''}" data-deck="dock" data-who="${who}" aria-pressed="${active}"><span><strong>${label}</strong></span></button>`;
  const guests = snap.guestsAboard ?? [];
  const aboard = guests.map((g) => `<div class="vw-list-row" data-testid="guest"><div>${escapeHtml(g.callsign)}<div class="vw-mono-dim">Aboard${g.online ? '' : ', offline'}</div></div>
      <button type="button" class="vw-btn vw-btn-ghost" data-deck="off" data-pilot="${escapeHtml(g.playerId)}">Send off</button></div>`);
  const rows = others(snap).filter((o) => !guests.some((g) => g.playerId === o.playerId)).map((o) => {
    const invited = p.invited?.includes(o.playerId);
    return `<div class="vw-list-row"><div>${escapeHtml(o.callsign)}<div class="vw-mono-dim">${invited ? 'Invited' : 'In this system'}</div></div>
      <button type="button" class="vw-btn vw-btn-ghost" data-deck="invite" data-pilot="${escapeHtml(o.playerId)}" data-on="${invited ? '' : '1'}">${invited ? 'Uninvite' : 'Invite'}</button></div>`;
  });
  return `
    <div class="vw-card">
      <div class="vw-section-label">Guests (${guests.length} of ${docksOf(p.hullId)})</div>
      <p class="vw-muted-note">Guests jump along, ${HULLS[p.hullId].makes ? 'can use your workshop, ' : ''}${HULLS[p.hullId].home ? 'can change their parts, wake here if they lose their ship in this system, ' : ''}and may fill their tank down to a quarter of yours.</p>
      <h4>Who may dock?</h4>
      <div class="vw-choices is-three">${dock('open', 'Everyone', Boolean(p.openDocks))}${snap.multiplayer.friends ? dock('friends', 'Friends', !p.openDocks && Boolean(p.friendsDock)) : ''}${dock('invited', 'Only invited', !p.openDocks && !p.friendsDock)}</div>
      ${aboard.join('')}${guests.length ? '<p class="vw-muted-note">Whoever you send off waits in space here, in their own ship, and needs a new invitation.</p>' : ''}
      ${rows.join('') || (guests.length ? '' : '<p class="vw-muted-note">No other pilots in this system.</p>')}
      ${hangar}
    </div>`;
}

/** Who and what is aboard, in one line. */
export function deckStatus(snap: SimStateSnapshot): string {
  const p = snap.player;
  if (isAboard(p)) return 'You are a guest. Fill your tank here';
  const ships = hangarShips(p);
  const inside = ships.length > 1 ? `${ships.length} ships are in the hangar` : ships.length ? `Your ${escapeHtml(HULLS[ships[0].chassis]?.name ?? 'ship')} is in the hangar` : 'The hangar is empty';
  if (!snap.multiplayer || !docksOf(p.hullId)) return inside;
  return `${(snap.guestsAboard ?? []).length} of ${docksOf(p.hullId)} guests. ${inside}`;
}

export function bindDeckEvents(root: HTMLElement, dispatch: (cmd: SimCommand) => void, changeParts: (shipId: number) => void, openCrew: () => void): void {
  root.querySelectorAll<HTMLElement>('[data-deck]').forEach((el) => {
    const { deck, ship, pilot, on, who } = el.dataset;
    if (deck === 'dock') el.addEventListener('click', () => dispatch({ type: 'OPEN_DOCKS', open: who === 'open', friends: who === 'friends' }));
    if (deck === 'fuel') el.addEventListener('click', () => dispatch({ type: 'FUEL_ABOARD' }));
    if (deck === 'crew') el.addEventListener('click', openCrew);
    if (deck === 'parts') el.addEventListener('click', () => changeParts(Number(ship)));
    if (deck === 'launch') el.addEventListener('click', () => dispatch({ type: 'BOARD_SHIP', shipId: Number(ship), bringParts: false }));
    if (deck === 'off') el.addEventListener('click', () => dispatch({ type: 'SEND_OFF', playerId: pilot! }));
    if (deck === 'invite') el.addEventListener('click', () => dispatch({ type: 'INVITE_ABOARD', playerId: pilot!, invite: !!on }));
  });
}
