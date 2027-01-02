import { FUEL_PRICE_PER_UNIT, HULLS, isMade, RESOURCES } from '../sim-core/catalog';
import { classOf, DRONE_TYPES, DRONES, isHeld, wardenOver } from '../sim-core/drones';
import { coverOf } from './strongholds-ui';
import { getAutomatedShipVisibleSystemId, getStorageUsed } from '../sim-core/empire';
import { sellEverything } from './exchange-plan';
import { haulGoods } from '../sim-core/hauls';
import { computeStructureSalvageRefund } from '../sim-core/modular';
import { getOutpostDeployCost, STRUCTURE_DOCK_RADIUS } from '../sim-core/phase1-catalog';
import { allStations, assessJumpFromSnapshot, estimateMiningFromSnapshot, formatEta, getInsuranceWarning, portsOn, sharedStations } from '../sim-core/queries';
import { isPort, portPlace } from '../sim-core/ports';
import { isHeavy } from '../sim-core/ships';
import { planetCount } from '../sim-core/universe';
import type { AutomatedShip, DigWay, ModularStructure, MultiplayerCommand, RemotePeerState, ResourceId, SharedModularStructure, SimCommand, SimStateSnapshot, StarSystemDef, Vessel } from '../sim-core/types';
import { aboardId, captainOf, docksOf, isAboard } from './deck-ui';
import { hazardWarning, stopWarning } from './deep-ui';
import { aimsByHand } from './dig-controls';
import { escapeHtml, type EmpireTab } from './empire-ui';
import { icon } from './icons';
import { orbitPlanet, vesselSpots } from './renderer';
import { roadAhead, type RelayRoad, type RouteLeg } from './starmap';
import { canGive, listGoods, STAGE_NAMES } from './yard-ui';

/**
 * What is selected, and what can be done with it. The bar on a phone and the panel on a computer
 * are both drawn from this, so they always offer the same.
 */

/** What an action does. The app carries it out, as it alone knows about cameras and screens. */
export type Intent =
  | { kind: 'command'; cmd: SimCommand | MultiplayerCommand }
  | { kind: 'sell-hold' }
  | { kind: 'engage'; id: string }
  | { kind: 'open-station' }
  | { kind: 'edit-station'; id: string }
  | { kind: 'recycle'; id: string }
  | { kind: 'planet'; id: string }
  | { kind: 'empire'; tab: EmpireTab; holding?: string }
  | { kind: 'focus'; id: string }
  /** `toll` is the price that was shown. */
  | { kind: 'jump'; id: string; toll: number }
  | { kind: 'road'; to: string; toll: number }
  | { kind: 'next-leg'; to: string; leg: string }
  | { kind: 'path' }
  | { kind: 'path-reset' }
  | { kind: 'bookmark'; id: string }
  | { kind: 'fly-view' }
  | { kind: 'stop-road' };

export interface Action {
  id: string;
  label: string;
  enabled: boolean;
  /** Why it cannot be done now. */
  reason?: string;
  /** A second line, such as what it earns. */
  sub?: string;
  /** The one to do first, one that stays in sight, a tile of its own, or one behind "...". */
  place: 'main' | 'side' | 'quick' | 'more';
  danger?: boolean;
  pressed?: boolean;
  /** Sets the camera back on the ship. */
  follow?: boolean;
  intent: Intent;
}

export interface Fact {
  label: string;
  value: string;
  tone?: 'good' | 'warn' | 'bad';
}

const percent = (share: number) => `${Math.round(share * 100)}%`;

export type SelectionKind = 'asteroid' | 'station' | 'docked' | 'planet' | 'drone' | 'derelict' | 'ship' | 'wreck' | 'fleet' | 'star';

export interface Selection {
  id: string;
  kind: SelectionKind;
  /** What kind of thing it is, in a word or two. */
  type: string;
  icon: string;
  title: string;
  /** What matters most, in one line. */
  line: string;
  tone?: 'good' | 'warn' | 'bad';
  facts: Fact[];
  note?: string;
  /** What a phone says above the further buttons. A computer has the facts. */
  about?: string;
  warnings: string[];
  actions: Action[];
  /** Another pilot's station, whose name can be reported. */
  owner?: { id: string; callsign: string };
}

/** What the map knows beyond the snapshot. */
export interface MapChoice {
  legs: readonly RouteLeg[] | null;
  road: RelayRoad | null;
  /** The first press armed this jump, as it leaves insurance coverage. */
  confirming: boolean;
  /** What a stop on the road would leave uninsured. */
  roadWarning: string | null;
  marked: boolean;
  picking: boolean;
  via: number;
}

/** How near a pilot must be to board a big ship that waits in space, as in server/internal/sim/vessels.go. */
export const BOARD_REACH = 150;

const money = (n: number) => `${Math.floor(n).toLocaleString()} cr`;
const command = (cmd: SimCommand | MultiplayerCommand): Intent => ({ kind: 'command', cmd });

/** "GRAV_SHEAR" as "Grav shear". */
export const plain = (s: string): string => s.charAt(0).toUpperCase() + s.slice(1).toLowerCase().replaceAll('_', ' ');

/** Short enough for the top bar: 1.2M from a million on. */
export function shortCredits(credits: number): string {
  const n = Math.floor(credits);
  for (const [size, unit] of [[1e9, 'B'], [1e6, 'M']] as const) {
    if (n >= size) return `${(Math.floor(n / (size / 100)) / 100).toFixed(n >= size * 100 ? 0 : n >= size * 10 ? 1 : 2).replace(/\.0+$/, '')}${unit}`;
  }
  return n.toLocaleString();
}

/** How safe a system is, in words. */
export function safetyText(star: Pick<StarSystemDef, 'security' | 'hazardLevel'>): { text: string; tone: 'good' | 'warn' | 'bad' } {
  if (star.security === 'CORE') return { text: 'Safe space', tone: 'good' };
  return star.security === 'FRONTIER' ? { text: `Frontier, hazard ${star.hazardLevel}`, tone: 'warn' } : { text: `Deep void, hazard ${star.hazardLevel}`, tone: 'bad' };
}

export const FLEET_NAMES: Record<AutomatedShip['role'], string> = { miner: 'Mining ship', hauler: 'Hauler', escort: 'Escort' };
const fleetState = (s: AutomatedShip) => (s.state === 'recalled' ? 'flying home' : s.state === 'parked' ? 'waiting at home' : plain(s.state).toLowerCase());

export function localStructures(snap: SimStateSnapshot): (ModularStructure | SharedModularStructure)[] {
  return allStations(snap).filter((s) => s.systemId === snap.currentSystemId);
}

export const localFleet = (snap: SimStateSnapshot): AutomatedShip[] =>
  snap.fleetShips.filter((s) => getAutomatedShipVisibleSystemId(s) === snap.activeSystem.star.id && (s.x !== 0 || s.y !== 0));

export function structureById(snap: SimStateSnapshot, id: string | null): ModularStructure | SharedModularStructure | undefined {
  if (isPort(id)) return sharedStations(snap).find((s) => s.id === id);
  return localStructures(snap).find((s) => s.id === id) ?? snap.structures.find((s) => s.id === id && s.systemId === snap.currentSystemId);
}

export const planetSpot = (pl: { orbitAngle: number; orbitRadius: number }) => ({ x: Math.cos(pl.orbitAngle) * pl.orbitRadius, y: Math.sin(pl.orbitAngle) * pl.orbitRadius });

/** What to say about a big ship that waits, and what its owner can do with it from here. */
function vesselText(snap: SimStateSnapshot, v: Vessel): { title: string; sub: string; act?: { label: string; cmd: SimCommand } } {
  const p = snap.player;
  const name = HULLS[v.hullId]?.name ?? 'Ship';
  const sub = v.stationId ? 'Moored' : 'Waiting, with nobody aboard';
  const mine = v.ownerId === (snap.multiplayer?.playerId ?? v.ownerId);
  if (v.siteId) {
    const missing = v.missing ?? {};
    const wants = listGoods(missing);
    const may = (mine || v.open) && canGive(snap, missing);
    return {
      title: `${mine ? 'Your' : `${v.callsign}'s`} ${name}, being built`,
      sub: `${STAGE_NAMES[v.stage ?? 0] ?? ''}${wants ? `, needs ${wants}` : ''}`,
      act: may ? { label: 'Give what I have', cmd: { type: 'GIVE_PARTS', siteId: v.siteId, ownerId: v.ownerId } } : undefined,
    };
  }
  if (!mine) return { title: `${v.callsign}'s ${name}`, sub };
  const near = v.stationId ? p.dockedStationId === v.stationId : Math.hypot(v.x - p.x, v.y - p.y) < BOARD_REACH;
  const go: SimCommand = v.stationId ? { type: 'DOCK', targetId: v.stationId } : { type: 'MOVE_TO', x: v.x + 60, y: v.y };
  if (v.crippled) {
    return { title: `Your ${name}`, sub: 'Crippled', act: near ? { label: 'Repair', cmd: { type: 'REPAIR_SHIP', shipId: v.shipId } } : { label: 'Go to it', cmd: go } };
  }
  return {
    title: `Your ${name}`,
    sub,
    act: near ? { label: 'Board', cmd: { type: 'BOARD_SHIP', shipId: v.shipId, bringParts: false } } : { label: v.stationId ? 'Dock to board' : 'Fly there', cmd: go },
  };
}

/** The same for a friend's ship that takes guests. */
function hostText(snap: SimStateSnapshot, host: RemotePeerState): { title: string; sub: string; act?: { label: string; cmd: SimCommand } } {
  const title = `${host.callsign}'s ${HULLS[host.hullId].name}`;
  if (isHeavy(snap.player.hullId)) return { title, sub: 'Your ship is too big to dock with it' };
  return { title, sub: `Takes ${docksOf(host.hullId)} guests by invitation`, act: { label: 'Dock aboard', cmd: { type: 'DOCK', targetId: aboardId(host.playerId) } } };
}

/** What only the owner of a station can do with it. */
function ownerActions(snap: SimStateSnapshot, own: ModularStructure, confirmRecycle: string | null): Action[] {
  if (!snap.structures.some((s) => s.id === own.id)) return [];
  const stored = getStorageUsed(own.storage);
  const confirming = confirmRecycle === own.id;
  return [
    { id: 'edit-grid', label: 'Change the station', enabled: true, place: 'more', intent: { kind: 'edit-station', id: own.id } },
    {
      id: 'recycle-struct',
      label: confirming ? 'Really recycle it?' : 'Recycle',
      sub: `gives back ${money(computeStructureSalvageRefund(own.grid).credits)}`,
      enabled: stored === 0,
      reason: stored > 0 ? `Empty its storage first (${stored} m³).` : undefined,
      place: 'more',
      danger: confirming,
      intent: { kind: 'recycle', id: own.id },
    },
  ];
}

const ownerOf = (own: ModularStructure | SharedModularStructure | undefined) => (own && 'ownerId' in own ? { id: own.ownerId, callsign: own.ownerCallsign } : undefined);

/** The station the ship is docked at, with what most pilots come for. */
function dockedSelection(snap: SimStateSnapshot, id: string, confirmRecycle: string | null): Selection {
  const p = snap.player;
  const aboard = isAboard(p);
  const landed = isPort(id);
  const others = landed ? (snap.multiplayer?.peers.filter((o) => o.dockedStationId === id).length ?? 0) : 0;
  const captain = captainOf(snap, id);
  const core = snap.activeSystem.stations.find((s) => s.id === id);
  const own = structureById(snap, id);
  const name = core?.name ?? own?.name ?? (captain ? `${captain.callsign}'s ${HULLS[captain.hullId]?.name ?? 'ship'}` : landed ? 'a Spaceport' : 'a friend’s ship');
  const market = Boolean(core ?? own?.hasMarket);
  const worth = market ? sellEverything(snap).credits : 0;
  const notTheirs = haulGoods(snap);
  const any = Object.entries(p.cargo).some(([r, n]) => (n ?? 0) > (notTheirs[r as ResourceId] ?? 0) && !RESOURCES[r as ResourceId].keep && !isMade(RESOURCES[r as ResourceId]));
  const room = Math.max(0, snap.stats.maxFuel - p.fuel);
  const noMarket = aboard ? undefined : 'No market here';
  const noSale = noMarket && !market ? noMarket : !any ? 'Nothing to sell' : worth === 0 ? 'Bought all it can for now' : undefined;
  const noFuel = noMarket && !market ? noMarket : room < 1 ? 'Tank is full' : p.credits < FUEL_PRICE_PER_UNIT ? 'Needs credits' : undefined;
  const full = snap.cargoUsed >= snap.stats.cargoCapacity - 0.5;
  return {
    id,
    kind: 'docked',
    type: landed ? 'Landed' : 'Docked',
    icon: aboard ? 'ui_ship' : landed ? 'ui_colony' : 'ui_market',
    title: aboard ? `Aboard ${name}` : landed ? name : `Docked at ${name}`,
    line: others > 0 ? `You have landed. ${others === 1 ? 'Another pilot is' : `${others} other pilots are`} here` : worth > 0 ? (full ? 'Your hold is full. Sell it here' : `Your hold is worth about ${money(worth)}`) : landed ? 'You have landed' : any || snap.cargoUsed > 0 ? 'You are docked' : 'Your hold is empty',
    facts: [],
    warnings: [],
    actions: [
      { id: 'dock', label: aboard ? 'Open deck' : landed ? 'Open Spaceport' : 'Open station', enabled: true, place: 'main', follow: true, intent: { kind: 'open-station' } },
      { id: 'undock', label: landed ? 'Take off' : 'Undock', enabled: !p.jumpTransit, place: 'side', follow: true, intent: command({ type: 'UNDOCK' }) },
      ...(aboard
        ? []
        : [
            { id: 'sell', label: 'Sell hold', enabled: !noSale, reason: noSale, sub: `about ${money(worth)}`, place: 'quick' as const, intent: { kind: 'sell-hold' as const } },
            { id: 'refuel', label: 'Refuel', enabled: !noFuel, reason: noFuel, sub: money(Math.min(p.credits, Math.ceil(room * FUEL_PRICE_PER_UNIT))), place: 'quick' as const, intent: command({ type: 'REFUEL' }) },
          ]),
      ...(own && !landed ? ownerActions(snap, own, confirmRecycle) : []),
    ],
    owner: ownerOf(own),
  };
}

const COLLECT_ROOM = 'Your hold is full';

/** What is selected in the system, or null. While docked with nothing else selected, that is the station. */
export function selectInSystem(snap: SimStateSnapshot, tid: string | null, confirmRecycle: string | null = null): Selection | null {
  const p = snap.player;
  const sys = snap.activeSystem;
  if (p.dockedStationId && (!tid || tid === p.dockedStationId)) return dockedSelection(snap, p.dockedStationId, confirmRecycle);
  if (isPort(tid)) tid = portPlace(tid!).planetId; // from above it is the planet
  if (!tid) return null;
  const away = (at: { x: number; y: number }) => Math.round(Math.hypot(at.x - p.x, at.y - p.y) / 10) * 10;
  const distance = (at: { x: number; y: number }): Fact => ({ label: 'Distance', value: `${away(at)}` });
  const orbit = (radius: number, id = 'orbit'): Action => ({ id, label: 'Orbit', enabled: true, place: 'more', follow: true, intent: command({ type: 'ORBIT', targetId: tid, radius }) });

  const ast = sys.asteroids.find((a) => a.id === tid);
  if (ast) {
    const res = RESOURCES[ast.resourceId];
    const est = estimateMiningFromSnapshot(snap, ast.id);
    const full = !est || est.unitsToFillCargo <= 0;
    const heavy = isHeavy(p.hullId);
    const mining = p.order.type === 'MINE' && p.order.targetId === tid && !p.order.way;
    const byHand = (way: DigWay, label: string, sub: string): Action => ({ id: way, label, sub, enabled: !full, reason: 'Your hold is full', place: 'quick', follow: true, intent: command({ type: 'MINE', targetId: tid, way, ...(way === 'break' && aimsByHand() && { manual: true }) }) });
    const fill = full ? 'Your hold is full' : formatEta(est.secondsToFull / snap.timeScale);
    return {
      id: tid,
      kind: 'asteroid',
      type: 'Asteroid',
      icon: ast.resourceId,
      title: res.name,
      line: `${ast.amount} left · ${heavy ? 'this ship is too big to mine' : full ? 'your hold is full' : est.depletesBeforeFull ? `runs out in ${formatEta(est.secondsToDeplete / snap.timeScale)}` : `fills your hold in ${fill}`}`,
      facts: [
        { label: 'Left', value: `${ast.amount} of ${ast.maxAmount}` },
        { label: 'Sells for', value: `${snap.activeMarketPrices[ast.resourceId]?.sellPrice ?? res.basePrice} cr each` },
        { label: 'Hold full in', value: heavy ? 'Too big to mine' : fill, tone: 'good' },
        { label: 'Runs out in', value: est && !heavy ? formatEta(est.secondsToDeplete / snap.timeScale) : '—', tone: est?.depletesBeforeFull ? 'warn' : undefined },
        distance(ast),
      ],
      warnings: [],
      actions: [
        // A full hold does not stop the order, as some of it may be used up on the way.
        ...(heavy ? [] : [{ id: 'mine', label: mining ? 'Mining now' : 'Mine', enabled: !mining, place: 'main' as const, follow: true, intent: command({ type: 'MINE', targetId: tid }) }]),
        ...(heavy ? [] : [byHand('crack', 'Aim and crack', 'Follow the bright spots'), byHand('break', 'Break and chase', 'Fly and scoop up ore')]),
        { ...orbit(Math.round(ast.radius + 36)), ...(heavy && { place: 'main' as const }) },
      ],
    };
  }

  const noDock = isHeld(snap) ? ['A Snare keeps you from docking. Destroy it, or fly out of its circle.'] : [];
  const st = sys.stations.find((s) => s.id === tid);
  if (st) {
    return {
      id: tid,
      kind: 'station',
      type: 'Station',
      icon: 'ui_market',
      title: st.name,
      line: 'Market, workshop, shipyard and repairs',
      facts: [distance(st), { label: 'Docks within', value: `${st.dockRadius}` }],
      note: st.role,
      warnings: noDock,
      actions: [{ id: 'dock', label: 'Dock', enabled: true, place: 'main', follow: true, intent: command({ type: 'DOCK', targetId: tid }) }],
    };
  }

  const own = structureById(snap, tid);
  if (own) {
    const shared = 'ownerId' in own ? (own as SharedModularStructure) : null;
    const isMine = snap.structures.some((s) => s.id === own.id);
    const has = [own.hasJumpRelay && 'Jump relay', own.hasMarket && 'Market', own.hasShipyard && 'Shipyard'].filter(Boolean).join(', ') || 'Storage only';
    return {
      id: tid,
      kind: 'station',
      type: own.hasJumpRelay ? 'Relay station' : 'Station',
      icon: 'ui_station',
      title: own.name,
      line: `${isMine ? 'Yours' : `Owned by ${shared?.ownerCallsign ?? 'another pilot'}`} · ${has}`,
      facts: [
        { label: 'Shield', value: `${Math.round(own.shield)} / ${Math.round(own.maxShield)}` },
        distance(own),
        { label: 'Offers', value: has },
        { label: 'Docks within', value: `${STRUCTURE_DOCK_RADIUS}` },
        ...(shared ? [{ label: 'Open to', value: `${{ PUBLIC: 'Everyone', FRIENDS: isMine ? 'Your friends' : 'Friends of its owner', PRIVATE: 'Its owner' }[shared.accessMode]}${shared.tollCredits > 0 && shared.accessMode === 'PUBLIC' ? `, toll ${shared.tollCredits} cr` : ''}` }] : []),
      ],
      warnings: noDock,
      actions: [
        { id: 'dock', label: 'Dock', enabled: true, place: 'main', follow: true, intent: command({ type: 'DOCK', targetId: tid }) },
        ...ownerActions(snap, own, confirmRecycle),
      ],
      owner: ownerOf(own),
    };
  }

  const pl = sys.planets.find((x) => x.id === tid);
  if (pl) {
    const op = snap.outposts.find((o) => o.planetId === pl.id);
    const cost = getOutpostDeployCost(sys.star.security);
    const known = snap.unlockedResearch.includes('outpost_automation');
    const why = !known ? 'Research Automated Extraction Rigs first.' : p.credits < cost ? `You need ${money(cost)}.` : undefined;
    const ores = `${RESOURCES[pl.primaryResource].name} and ${RESOURCES[pl.secondaryResource].name}`;
    const world = snap.planetInfo?.[pl.id]?.world ?? pl.classification;
    const explore: Action = { id: 'explore-pl', label: 'Explore', enabled: true, place: op ? 'more' : 'main', intent: { kind: 'planet', id: pl.id } };
    const full = snap.cargoUsed >= snap.stats.cargoCapacity;
    const [port, ...more] = portsOn(snap, pl.id).filter((s) => s.id !== p.dockedStationId);
    const land = (s: SharedModularStructure, first: boolean): Action => ({
      id: first ? 'land' : `land-${s.id}`, label: first ? 'Land' : `Land at ${s.name}`, enabled: true, place: first ? 'main' : 'more', follow: true, intent: command({ type: 'DOCK', targetId: s.id }),
    });
    // Landing is what most come for, so it takes the large button.
    const aside = (a: Action): Action => (port && a.place === 'main' ? { ...a, place: 'side' } : port && a.place === 'side' ? { ...a, place: 'more' } : a);
    return {
      id: tid,
      kind: 'planet',
      type: op ? `Your ${op.tier}` : 'Planet',
      icon: op?.tier === 'colony' ? 'ui_colony' : 'ui_planet',
      title: pl.name,
      line: `${op ? `Your ${op.tier} · ${world}` : `${world} · ${ores}`}${port ? ' · Spaceport' : ''}`,
      facts: [
        { label: 'Richness', value: `${Math.round(pl.richness * 100)}%` },
        { label: 'Main ore', value: RESOURCES[pl.primaryResource].name },
        { label: 'Second ore', value: RESOURCES[pl.secondaryResource].name },
        ...(port ? [{ label: 'Spaceport', value: `Level ${port.level ?? 1}${port.marketTaxPercent ? `, tax ${port.marketTaxPercent}%` : ''}` }] : []),
        distance(planetSpot(pl)),
      ],
      warnings: port ? noDock : [],
      actions: [
        ...(port ? [land(port, true), ...more.map((s) => land(s, false))] : []),
        ...(op
          ? ([
              { id: 'manage-pl', label: 'Manage', enabled: true, place: 'main', intent: { kind: 'empire', tab: 'outposts', holding: op.id } },
              { id: 'collect-pl', label: 'Collect ore', enabled: !full, reason: full ? COLLECT_ROOM : undefined, place: 'side', intent: command({ type: 'COLLECT_OUTPOST', outpostId: op.id }) },
              explore,
              ...(op.refineryLevel > 0 ? [{ id: 'refuel-pl', label: 'Refuel here', enabled: true, place: 'more', intent: command({ type: 'REFUEL_AT_OUTPOST', outpostId: op.id }) }] : []),
            ] as Action[])
          : ([explore, { id: 'deploy-pl', label: 'Build an outpost', sub: money(cost), enabled: !why, reason: why, place: 'more', intent: command({ type: 'DEPLOY_OUTPOST', planetId: pl.id }) }] as Action[])).map(aside),
        { id: 'orbit', label: 'Fly into orbit', enabled: true, place: 'more', follow: true, intent: command(orbitPlanet(snap, pl.id)) },
      ],
    };
  }

  const dr = sys.drones.find((x) => x.id === tid);
  if (dr) {
    const def = DRONE_TYPES[dr.variant];
    const cover = dr.covered ? coverOf(dr) : null;
    const cls = classOf(dr.variant);
    const parts = [...(def.parts ?? [])].sort((a, b) => b.weight - a.weight).map((p) => RESOURCES[p.id].name.replace(/ Crate$/, '')).join(', ');
    return {
      id: tid,
      kind: 'drone',
      type: def.label,
      icon: 'ui_shield',
      title: dr.name,
      line: `${cls ? `${cls.name} · shield` : 'Shield'} ${Math.ceil(dr.shield)} · hull ${Math.ceil(dr.hull)}`,
      tone: 'bad',
      facts: [
        ...(cls ? [{ label: 'Class', value: cls.name }] : []),
        { label: 'Shield', value: `${Math.ceil(dr.shield)} / ${Math.round(dr.maxShield)}` },
        { label: 'Hull', value: `${Math.ceil(dr.hull)} / ${Math.round(dr.maxHull)}` },
        { label: 'Damage', value: [def.dps ? `${def.dps} a second` : '', def.beam ? `${def.beam.damage} beam` : '', def.mines ? `${def.mines.damage} mines` : ''].filter(Boolean).join(' + ') },
        { label: 'Armour', value: def.armour ? `${Math.round(def.armour * 100)}%` : 'None' },
        { label: 'Cover', value: cover ?? (wardenOver(sys.drones, dr) ? 'By a Warden' : 'None') },
        ...(cls ? [{ label: 'Its wreck', value: dr.launched ? 'Worth nothing' : `${percent(cls.chance)} chance of a part: ${parts}` }] : []),
        distance(dr),
      ],
      note: def.tip,
      about: cls ? `${def.tip} ${dr.launched ? 'Its wreck is worth nothing.' : `${cls.name} class: ${percent(cls.chance)} chance of a part in its wreck (${parts}).`}` : def.tip,
      warnings: [],
      actions: [{ id: 'attack', label: 'Attack', enabled: !cover, reason: cover ? `Covered ${cover.toLowerCase()}. Destroy those first.` : undefined, place: 'main', danger: true, intent: { kind: 'engage', id: tid } }, orbit(130)],
    };
  }

  const der = sys.derelicts.find((x) => x.id === tid);
  if (der) {
    return {
      id: tid,
      kind: 'derelict',
      type: 'Derelict',
      icon: 'relic',
      title: der.name,
      line: der.salvaged ? 'Already emptied' : 'An old wreck with relics inside',
      facts: [{ label: 'Inside', value: der.salvaged ? 'Nothing left' : 'Relics' }, distance(der)],
      warnings: [],
      actions: [{ id: 'salvage', label: 'Salvage', enabled: !der.salvaged, reason: der.salvaged ? 'Nothing is left in it.' : undefined, place: 'main', follow: true, intent: command({ type: 'SALVAGE', targetId: tid }) }],
    };
  }

  const wr = sys.wrecks.find((x) => x.id === tid);
  if (wr) {
    const loot = Object.entries(wr.cargo).filter(([, n]) => (n ?? 0) > 0).map(([r, n]) => `${n} ${RESOURCES[r as ResourceId].name}`).join(', ') || (wr.search ? 'Empty, but not searched yet' : 'Empty');
    const mine = wr.origin === 'player' && (!snap.multiplayer || wr.name === `${snap.multiplayer.callsign} Wreck`);
    const { dataSec, partSec } = DRONES.salvage;
    const more = [wr.more ? `${dataSec} s: ${wr.more} more Combat Data` : '', wr.chance ? `${partSec} s: ${percent(wr.chance)} chance of a part` : `${partSec} s: perhaps a part`].filter(Boolean);
    return {
      id: tid,
      kind: 'wreck',
      type: wr.origin !== 'player' ? 'Wreck' : mine ? 'Your wreck' : "Another pilot's wreck",
      icon: 'ui_hold',
      title: wr.name,
      line: wr.search && wr.chance ? `${loot}. Stay ${partSec} s: ${percent(wr.chance)} chance of a part` : loot,
      facts: [{ label: 'Inside', value: loot }, ...(wr.search ? [{ label: 'If you stay', value: more.join(', ') }] : []), distance(wr)],
      note: wr.search ? 'You get the goods at once. Stay beside it until the ring is full to find more. Being hit, or flying off, starts the ring again.' : undefined,
      warnings: [],
      actions: [{ id: 'salvage', label: wr.search ? 'Salvage' : 'Take the cargo', enabled: true, place: 'main', follow: true, intent: command({ type: 'SALVAGE', targetId: tid }) }],
    };
  }

  const fl = localFleet(snap).find((x) => x.id === tid);
  if (fl) {
    const name = (id: string) => snap.knownStars.find((s) => s.id === id)?.name ?? id;
    return {
      id: tid,
      kind: 'fleet',
      type: FLEET_NAMES[fl.role],
      icon: 'ui_fleet',
      title: fl.name,
      line: `Your ${FLEET_NAMES[fl.role].toLowerCase()} · ${fleetState(fl)}, ${Math.round(fl.cycleProgress * 100)}%`,
      facts: [
        { label: 'Now', value: plain(fleetState(fl)) },
        { label: 'This trip', value: `${Math.round(fl.cycleProgress * 100)}%` },
        { label: 'Goods', value: RESOURCES[fl.resourceId].name },
        { label: 'Moved so far', value: fl.totalUnitsMoved.toLocaleString() },
        { label: 'From and to', value: `${name(fl.targetSystemId)} → ${name(fl.homeSystemId)}` },
        distance(fl),
      ],
      warnings: [],
      actions: [
        { id: 'manage-fl', label: 'Manage your fleet', enabled: true, place: 'main', intent: { kind: 'empire', tab: 'fleet' } },
        { id: 'focus-fl', label: 'Show it', enabled: true, place: 'side', intent: { kind: 'focus', id: tid } },
      ],
    };
  }

  const vessel = vesselSpots(sys).find((x) => x.id === tid);
  const host = captainOf(snap, tid);
  if (!vessel && !host) return null;
  const { title, sub, act } = vessel ? vesselText(snap, vessel) : hostText(snap, host!);
  return {
    id: tid,
    kind: 'ship',
    type: 'Big ship',
    icon: 'ui_ship',
    title,
    line: sub,
    facts: [distance((vessel ?? host)!)],
    warnings: [],
    actions: act ? [{ id: 'vessel', label: act.label, enabled: true, place: 'main', follow: true, intent: command(act.cmd) }] : [],
  };
}

export const travelTime = (snap: SimStateSnapshot, seconds: number): string => formatEta(seconds / Math.max(0.5, snap.timeScale));

export function roadSummary(road: RelayRoad, timeScale: number): string {
  return `${road.legs.length === 1 ? '1 relay' : `${road.legs.length} relays in one go`} · ${road.distanceLY.toFixed(0)} LY · ${road.fuel} fuel · ${formatEta(road.seconds / Math.max(0.5, timeScale))}${road.deuterium > 0 ? ` · uses ${road.deuterium} Deuterium` : ''}${road.fuelCredits > 0 ? ` · fuel ${road.fuelCredits.toLocaleString()} cr` : ''}${road.toll > 0 ? ` · toll ${road.toll.toLocaleString()} cr` : ''}`;
}

export function routeSummary(legs: readonly RouteLeg[], timeScale: number): string {
  const sum = (f: (l: RouteLeg) => number) => legs.reduce((n, l) => n + f(l), 0);
  return `${legs.length} jumps · ${sum((l) => l.distanceLY).toFixed(0)} LY · ${sum((l) => l.fuel)} fuel · ${formatEta(sum((l) => l.seconds) / Math.max(0.5, timeScale))}`;
}

/** What is selected on the map. */
export function selectStar(snap: SimStateSnapshot, star: StarSystemDef, choice: MapChoice): Selection {
  const a = assessJumpFromSnapshot(snap, star.id);
  const here = star.id === snap.currentSystemId;
  const transit = snap.player.jumpTransit;
  const { legs, road } = choice;
  const insurance = a.canJump && !here ? getInsuranceWarning(snap, star) : null;
  const eta = travelTime(snap, a.transitDurationSec);
  const actions: Action[] = [];
  let line = '';
  let tone: Selection['tone'];

  if (transit) {
    line = `On the way to ${transit.targetSystemName}`;
    actions.push({ id: 'enter-sys', label: 'Watch the flight', enabled: true, place: 'main', intent: { kind: 'fly-view' } });
    if (roadAhead(snap)) actions.push({ id: 'stop-road', label: 'Stop at the next relay', enabled: true, place: 'side', intent: { kind: 'stop-road' } });
  } else if (here) {
    line = 'You are here';
    actions.push({ id: 'enter-sys', label: 'Back to your ship', enabled: true, place: 'main', intent: { kind: 'fly-view' } });
  } else if (legs) {
    const next = legs[0].to;
    const ready = assessJumpFromSnapshot(snap, next.id);
    const confirming = Boolean(road && choice.confirming && choice.roadWarning);
    line = choice.picking ? 'Pick relays on the map to pass on the way' : road ? roadSummary(road, snap.timeScale) : `Route: ${routeSummary(legs, snap.timeScale)}`;
    tone = 'warn';
    if (road) {
      const n = road.legs.length;
      actions.push({ id: 'road', label: confirming ? 'Travel uninsured' : `Travel ${n} ${n === 1 ? 'relay' : 'relays'}`, enabled: true, place: 'main', danger: confirming, intent: { kind: 'road', to: road.legs[n - 1].to.id, toll: road.toll } });
    }
    actions.push({ id: 'route', label: `Next: ${next.name}`, enabled: ready.canJump, reason: ready.canJump ? undefined : (ready.reason ?? 'Not possible now'), place: road ? 'side' : 'main', intent: { kind: 'next-leg', to: star.id, leg: next.id } });
    if (legs.some((l) => l.relay)) actions.push({ id: 'path', label: choice.picking ? 'Done' : 'Change path', enabled: true, pressed: choice.picking, place: choice.picking ? 'side' : 'more', intent: { kind: 'path' } });
    if (choice.via > 0) actions.push({ id: 'path-reset', label: 'Quickest path', enabled: true, place: 'more', intent: { kind: 'path-reset' } });
  } else {
    const confirming = Boolean(insurance) && choice.confirming;
    const reached = a.distanceLY <= snap.stats.jumpRangeLY || a.isRelayLinked || !snap.chartedSystemIds.has(star.id);
    const why = a.canJump ? undefined : `${a.reason ?? 'Not possible now'}${reached ? '' : '. No route leads there yet: chart more systems on the way'}`;
    line = `${a.distanceLY.toFixed(1)} light years${a.canJump ? ` · ${a.fuelCost} fuel${a.isRelayLinked ? ' · by relay' : ''}${a.tollCredits > 0 ? ` · toll ${money(a.tollCredits)}` : ''}${a.hullCost > 0 ? ` · costs ${a.hullCost} hull` : ''}${a.hasReturnFuel ? '' : ' · no fuel for the way back'}` : ''}`;
    tone = !a.canJump ? 'bad' : a.hasReturnFuel ? 'good' : 'warn';
    actions.push({ id: 'jump', label: confirming ? 'Jump uninsured' : `Jump, ${eta}`, enabled: a.canJump, reason: why, place: 'main', danger: confirming, intent: { kind: 'jump', id: star.id, toll: a.tollCredits } });
  }
  actions.push(
    { id: 'mark', label: choice.marked ? 'Remove bookmark' : 'Bookmark', enabled: true, pressed: choice.marked, place: 'more', intent: { kind: 'bookmark', id: star.id } },
    { id: 'ping', label: 'Scan for systems', enabled: !transit, reason: transit ? 'Not while you jump.' : undefined, place: 'more', intent: command({ type: 'SCAN_DEEP_SPACE' }) },
  );
  const safety = safetyText(star);
  return {
    id: star.id,
    kind: 'star',
    type: star.clusterName,
    icon: 'ui_planet',
    title: star.name,
    line,
    tone,
    facts: [
      { label: 'Safety', value: star.hazardLevel ? `${safety.text}, ${plain(star.hazardType).toLowerCase()}` : safety.text, tone: safety.tone },
      { label: 'From the Core', value: `${star.distanceLY.toFixed(1)} LY` },
      { label: 'Planets', value: snap.chartedSystemIds.has(star.id) ? `${planetCount(star)}` : 'Not charted' },
      ...(here
        ? []
        : ([
            { label: 'Jump', value: `${a.distanceLY.toFixed(1)} LY` },
            { label: 'Fuel', value: `${a.fuelCost}` },
            { label: 'Travel time', value: eta, tone: 'good' },
            { label: 'Way', value: a.hullCost > 0 ? 'Black hole' : a.isRelayLinked ? 'Jump relay' : a.isGulfCrossing ? 'Across a void gulf' : 'Your own drive' },
            ...(a.hullCost > 0 ? [{ label: 'Costs', value: `${a.hullCost} hull`, tone: 'warn' }] : []),
            ...(a.tollCredits > 0 ? [{ label: 'Relay toll', value: `${money(a.tollCredits)} to ${a.tollOwners.join(', ')}`, tone: 'warn' }] : []),
          ] as Fact[])),
    ],
    warnings: [hazardWarning(snap, star), !transit && legs && stopWarning(snap, legs, road), insurance?.message].filter((w): w is string => Boolean(w)),
    actions,
  };
}

/** The same action in the newest state of the game, or null if it changed since the button was drawn. */
export function stillOffered(now: Selection | null, shown: Selection, id: string): Action | null {
  const was = shown.actions.find((a) => a.id === id);
  const is = now?.id === shown.id ? now.actions.find((a) => a.id === id) : undefined;
  return is?.enabled && was && JSON.stringify(is.intent) === JSON.stringify(was.intent) ? is : null;
}

const button = (a: Action, prefix: string, cls: string): string =>
  `<button id="${prefix}-${a.id}" data-sel-act="${a.id}" class="vw-btn ${cls}" type="button" ${a.enabled ? '' : 'disabled'} ${a.pressed === undefined ? '' : `aria-pressed="${a.pressed}"`}>${escapeHtml(a.label)}${a.sub ? `<small>${escapeHtml(a.sub)}</small>` : ''}</button>`;
/** A tile says in its second line why it cannot be used. */
const tile = (a: Action): Action => (a.place === 'quick' && !a.enabled ? { ...a, sub: a.reason } : a);
const look = (a: Action) => (a.danger ? 'vw-btn-danger' : a.place === 'main' ? 'vw-btn-primary' : 'vw-btn-ghost');
const reason = (a: Action) => (!a.enabled && a.reason && a.place !== 'quick' ? `<small class="vw-why">${escapeHtml(a.reason)}</small>` : '');

/** The bar on a phone. `extra` comes above the buttons, `menu` is the button to report a name. */
export function tapBarHtml(sel: Selection, opts: { more: boolean; extra?: string; menu?: string; menuActions?: string }): string {
  const docked = sel.kind === 'docked';
  const at = (...places: Action['place'][]) => sel.actions.filter((a) => places.includes(a.place));
  const front = at('main', 'side');
  const rest = at('more');
  const tiles = at('quick');
  return `
    <div class="vw-tap-head">
      <span class="vw-row-ico">${icon(sel.icon, 'md')}</span>
      <div class="vw-tap-text"><strong>${escapeHtml(sel.title)}</strong><small class="${sel.tone ? `is-${sel.tone}` : ''}">${escapeHtml(sel.line)}</small></div>
      ${opts.menu ?? ''}
      ${docked ? '' : `<button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Close">${icon('ui_close')}</button>`}
    </div>
    ${opts.menuActions ?? ''}
    ${sel.warnings.map((w) => `<div class="vw-tap-warn">${escapeHtml(w)}</div>`).join('')}
    ${opts.extra ?? ''}
    ${tiles.length ? `<div class="vw-tap-quick">${tiles.map((a) => button(tile(a), 'tap', 'vw-btn-ghost')).join('')}</div>` : ''}
    ${front.map(reason).join('')}
    <div class="vw-tap-actions">
      ${front.map((a) => button(a, 'tap', look(a))).join('')}
      ${rest.length ? `<button id="tap-more" class="vw-btn vw-btn-ghost vw-tap-more" type="button" aria-label="More" aria-expanded="${opts.more}">${icon('ui_more')}</button>` : ''}
    </div>
    ${rest.length ? `<div class="vw-tap-rest ${opts.more ? '' : 'hidden'}">${sel.about ? `<small class="vw-tap-about">${escapeHtml(sel.about)}</small>` : ''}${rest.map((a) => `<div>${button(a, 'tap', look(a))}${reason(a)}</div>`).join('')}</div>` : ''}`;
}

/** The panel on a computer: every fact and every action in sight. */
export function inspectorHtml(sel: Selection, opts: { above?: string; below?: string; menu?: string; menuActions?: string }): string {
  const tones = { good: 'text-success', warn: 'text-amber', bad: 'text-danger' };
  return `
    <div class="vw-target-title">${escapeHtml(sel.title)}</div>
    ${sel.kind === 'star' ? '' : `<p class="vw-muted-note">${escapeHtml(sel.line)}</p>`}
    ${opts.above ?? ''}
    ${sel.facts.length ? `<div class="vw-kv-grid">${sel.facts.map((f) => `<div><div class="vw-kv-label">${f.label}</div><span class="${f.tone ? tones[f.tone] : ''}">${escapeHtml(f.value)}</span></div>`).join('')}</div>` : ''}
    ${sel.note ? `<p class="vw-item-desc">${escapeHtml(sel.note)}</p>` : ''}
    ${opts.below ?? ''}
    ${sel.warnings.map((w) => `<p class="vw-muted-note text-danger">${escapeHtml(w)}</p>`).join('')}
    <div class="vw-action-row">${sel.actions.map((a) => button(tile(a), 'act', look(a))).join('')}${opts.menu ?? ''}</div>
    ${sel.actions.map(reason).join('')}
    ${opts.menuActions ?? ''}`;
}

/** What the ship is doing, or an empty string when it does nothing. */
export function activityText(snap: SimStateSnapshot): string {
  const p = snap.player;
  if (p.dockedStationId || p.jumpTransit) return '';
  if (p.order.type === 'MINE' && p.order.way) return 'Mining by hand';
  const est = snap.activeMiningEstimate;
  if (est) {
    if (est.unitsToFillCargo <= 0) return 'Your hold is full';
    return est.depletesBeforeFull ? `Mining, runs out in ${formatEta(est.secondsToDeplete / snap.timeScale)}` : `Mining, hold full in ${formatEta(est.secondsToFull / snap.timeScale)}`;
  }
  if (p.order.type === 'SALVAGE' && p.salvageSec) return `Searching the wreck, ${Math.floor(p.salvageSec)} of ${DRONES.salvage.partSec} s`;
  if (p.order.type === 'DOCK' && isPort(p.order.targetId)) return 'Flying down to land';
  const words: Record<string, string> = { IDLE: '', MOVE_TO: 'Flying there', ORBIT: 'In orbit', DOCK: 'Flying to dock', MINE: 'Flying to the asteroid', ATTACK: 'Attacking', SALVAGE: 'Salvaging', MANUAL: 'You are steering' };
  return words[p.order.type] ?? plain(p.order.type);
}

