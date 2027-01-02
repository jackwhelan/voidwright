import { getAutomatedShipVisibleSystemId } from '../sim-core/empire';
import { generateGalaxy, MAP_VERSION, starList } from '../sim-core/galaxy';
import { LANDMARKS } from '../sim-core/landmarks';
import { applySurfaceChange, type SurfaceChange } from '../sim-core/expedition';
import { landmarksIn } from '../sim-core/queries';
import { newGameSnapshot } from '../sim-core/new-game';
import { shipsFromModules } from '../sim-core/ships';
import type {
  ChatMessage,
  ExchangeOffer,
  ClusterSummary,
  DroneEntity,
  MultiplayerCommand,
  OutpostState,
  ProjectileEntity,
  RelayLink,
  RemotePeerState,
  SimCommand,
  SimStateSnapshot,
  StarSystemDef,
} from '../sim-core/types';

export type TransportMode = 'solo' | 'multiplayer';
export type ConnectionState = 'local' | 'connecting' | 'connected' | 'reconnecting' | 'disconnected';

export interface SimTransport {
  readonly mode: TransportMode;
  readonly connectionState: ConnectionState;
  readonly rttMs: number | null;
  getSnapshot(): SimStateSnapshot;
  dispatch(cmd: SimCommand | MultiplayerCommand): void;
  step(dt: number): void;
  save?(): void;
  disconnect?(): void;
  onChat?: (msg: ChatMessage) => void;
  onError?: (msg: string) => void;
}

/** The parts of a WebSocket that the game uses. */
export interface GameSocket {
  readonly readyState: number;
  onopen: ((ev: Event) => void) | null;
  onmessage: ((ev: MessageEvent) => void) | null;
  onclose: ((ev: CloseEvent) => void) | null;
  onerror: ((ev: Event) => void) | null;
  send(text: string): void;
  close(): void;
}
const SOCKET_OPEN = 1;

const MAX_EXTRAP_SEC = 0.25;
const MAX_SNAPSHOT_EXTRAP_SEC = 0.22;
const MAX_CLOCK_EXTRAP_SEC = 0.5;
const SNAP_DISTANCE = 240;

/** Wraps an angle in radians into [-PI, PI]. */
export function normalizeAngle(a: number): number {
  let r = a;
  while (r > Math.PI) r -= Math.PI * 2;
  while (r < -Math.PI) r += Math.PI * 2;
  return r;
}

/** Interpolates between two angles along the shortest circular arc. */
export function lerpAngle(from: number, to: number, t: number): number {
  const clamped = Math.max(0, Math.min(1, t));
  return normalizeAngle(from + normalizeAngle(to - from) * clamped);
}

export interface MotionState {
  x: number;
  y: number;
  angle: number;
}

export interface MotionTarget {
  x: number;
  y: number;
  vx: number;
  vy: number;
  angle: number;
}

/**
 * Dead-reckons target forward by clamped elapsed snapshot time and exponentially blends
 * current display coordinates toward it for crisp 60 FPS motion between server ticks.
 */
export function stepMotionEstimate(
  cur: MotionState,
  target: MotionTarget,
  sinceSnapshotSec: number,
  dt: number,
  blendRate: number,
  angleRate = blendRate,
): void {
  const lead = Math.max(0, Math.min(MAX_EXTRAP_SEC, sinceSnapshotSec));
  const predX = target.x + target.vx * lead;
  const predY = target.y + target.vy * lead;
  if (Math.hypot(predX - cur.x, predY - cur.y) > SNAP_DISTANCE) {
    cur.x = predX;
    cur.y = predY;
    cur.angle = target.angle;
    return;
  }
  const posK = 1 - Math.exp(-blendRate * Math.max(0, dt));
  const angK = 1 - Math.exp(-angleRate * Math.max(0, dt));
  cur.x += (predX - cur.x) * posK;
  cur.y += (predY - cur.y) * posK;
  cur.angle = lerpAngle(cur.angle, target.angle, angK);
}

/** What stands behind the main menu, where no game runs. */
export class MenuTransport implements SimTransport {
  readonly mode: TransportMode = 'solo';
  readonly connectionState: ConnectionState = 'local';
  readonly rttMs: number | null = null;
  private readonly snapshot: SimStateSnapshot;

  constructor(worldSeed: number) {
    this.snapshot = newGameSnapshot(worldSeed);
  }

  getSnapshot(): SimStateSnapshot {
    return this.snapshot;
  }

  dispatch(): void {}

  step(): void {}
}

const chartedSets = new WeakMap<object, Set<string>>();

/** The list rarely changes, so it is not turned into a set again for every update. */
function chartedSetOf(list: unknown[]): Set<string> {
  let set = chartedSets.get(list);
  if (!set) chartedSets.set(list, (set = new Set(list.map(String))));
  return set;
}

let lastLinks: { relays?: Record<string, number>; links: RelayLink[] } = { links: [] };
/** Pairs up the relays that reach each other, as the server does. The same list comes back until they change. */
export function relayLinksOf(relays: Record<string, number>, stars: readonly StarSystemDef[]): RelayLink[] {
  if (lastLinks.relays === relays) return lastLinks.links;
  const where = new Map(stars.filter((s) => s.id in relays).map((s) => [s.id, s]));
  const ends = Object.keys(relays).sort().flatMap((id) => {
    const s = where.get(id);
    return s ? [{ id, x: s.x, y: s.y, reach: relays[id] || Infinity }] : [];
  });
  const links: RelayLink[] = [];
  ends.forEach((a, i) => {
    for (let j = i + 1; j < ends.length; j++) {
      const b = ends[j];
      const distanceLY = Math.hypot(a.x - b.x, a.y - b.y);
      if (distanceLY <= Math.min(a.reach, b.reach)) links.push({ fromSystemId: a.id, toSystemId: b.id, distanceLY });
    }
  });
  lastLinks = { relays, links };
  return links;
}

/** Every system, for a player to whom the operator has revealed the map. */
function everySystem(stars: StarSystemDef[]): Set<string> {
  let set = chartedSets.get(stars);
  if (!set) chartedSets.set(stars, (set = new Set(stars.map((s) => s.id))));
  return set;
}

export function hydrateWireSnapshot(
  raw: Record<string, unknown>,
  fallbackStars?: StarSystemDef[],
  fallbackClusters?: ClusterSummary[],
): SimStateSnapshot {
  const chartedRaw = raw.chartedSystemIds;
  const chartedSet =
    chartedRaw instanceof Set
      ? chartedRaw
      : Array.isArray(chartedRaw)
        ? chartedSetOf(chartedRaw)
        : new Set<string>();
  const base = raw as unknown as SimStateSnapshot;
  const knownStars =
    Array.isArray(base.knownStars) && base.knownStars.length > 0
      ? base.knownStars
      : fallbackStars?.length || !base.worldSeed
        ? fallbackStars ?? []
        : starList(generateGalaxy(base.worldSeed));
  const clusters =
    Array.isArray(base.clusters) && base.clusters.length > 0
      ? base.clusters
      : fallbackClusters?.length || !base.worldSeed
        ? fallbackClusters ?? []
        : generateGalaxy(base.worldSeed).clusters;
  return {
    ...base,
    relayLinks: base.relays ? relayLinksOf(base.relays, knownStars) : base.relayLinks ?? [],
    // A server from before ships had slots does not send ships.
    player: base.player?.equipped && !base.player.ships ? { ...base.player, ...shipsFromModules(base.player) } : base.player,
    // Nor does one from before colonies had rising costs send those.
    offers: base.offers ?? {},
    orders: base.orders ?? [],
    tradeHistory: base.tradeHistory ?? {},
    holdings: base.holdings ?? { administration: 0, nextColony: 0, outposts: 0, unpaid: false },
    knownStars,
    clusters,
    chartedSystemIds: base.allCharted ? everySystem(knownStars) : chartedSet,
  };
}

/** Takes the names that blocked pilots chose out of what the player sees. Their chat is left out by readableChat. */
export function hideBlockedNames(snap: SimStateSnapshot): SimStateSnapshot {
  const mp = snap.multiplayer;
  if (!mp?.blocked?.length) return snap;
  const blocked = new Set(mp.blocked.map((b) => b.playerId));
  const who = 'Blocked pilot';
  const renamed = (list?: ExchangeOffer[]) => list?.map((o) => (blocked.has(o.ownerId) ? { ...o, owner: who } : o));
  return {
    ...snap,
    offers: Object.fromEntries(Object.entries(snap.offers ?? {}).map(([id, b]) => [id, { buy: renamed(b.buy), sell: renamed(b.sell) }])),
    multiplayer: {
      ...mp,
      peers: mp.peers.map((p) => (blocked.has(p.playerId) ? { ...p, callsign: who } : p)),
      sharedStructures: mp.sharedStructures.map((s) => (blocked.has(s.ownerId) ? { ...s, name: 'Station', ownerCallsign: who } : s)),
      contracts: mp.contracts.map((c) => (blocked.has(c.issuerId) ? { ...c, title: `${c.kind.toUpperCase()} Contract`, issuerCallsign: who } : c)),
    },
  };
}

export function computeReconnectBackoffMs(attempt: number): number {
  return Math.min(15_000, Math.round(1000 * Math.pow(1.7, Math.max(0, attempt))));
}

/**
 * Smoothly interpolates remote peer ships between server ticks for crisp 60 FPS rendering.
 * When `dt > 0`, dead-reckons along `(vx, vy)` using `sinceSnapshotSec` and wraps angles via shortest arc.
 */
export function interpolatePeers(
  displayed: Map<string, RemotePeerState>,
  targetPeers: readonly RemotePeerState[],
  alpha: number,
  dt = 0,
  sinceSnapshotSec = 0,
): RemotePeerState[] {
  const alive = new Set<string>();
  const out: RemotePeerState[] = [];
  const t = Math.max(0, Math.min(1, alpha));
  const useDeadReckon = dt > 0;
  for (const target of targetPeers) {
    alive.add(target.playerId);
    const prev = displayed.get(target.playerId);
    if (
      !prev ||
      prev.dockedStationId !== target.dockedStationId ||
      Math.hypot(target.x - prev.x, target.y - prev.y) > 250
    ) {
      const cloned = { ...target };
      displayed.set(target.playerId, cloned);
      out.push(cloned);
    } else {
      if (useDeadReckon) {
        stepMotionEstimate(prev, target, sinceSnapshotSec, dt, 14, 16);
      } else {
        prev.x += (target.x - prev.x) * t;
        prev.y += (target.y - prev.y) * t;
        prev.angle = lerpAngle(prev.angle, target.angle, t);
      }
      prev.hullId = target.hullId;
      prev.mounts = target.mounts;
      prev.bays = target.bays;
      prev.callsign = target.callsign;
      prev.factionId = target.factionId;
      prev.vx = target.vx;
      prev.vy = target.vy;
      prev.shield = target.shield;
      prev.maxShield = target.maxShield;
      prev.hull = target.hull;
      prev.maxHull = target.maxHull;
      prev.dockedStationId = target.dockedStationId;
      out.push(prev);
    }
  }
  for (const key of Array.from(displayed.keys())) {
    if (!alive.has(key)) displayed.delete(key);
  }
  return out;
}

type Tree = Record<string, unknown>;
/** Number of the ship, x, y, vx, vy, angle, shield and hull. */
type PeerMotion = [number, number, number, number, number, number, number, number];

/** What changed since the last frame. docs/PROTOCOL.md describes it. */
export interface WireDelta {
  simTime: number;
  /** Replaces everything the client had of the system. Fields of `own` that it leaves out stay as they were. */
  full: boolean;
  sys: {
    set: Tree;
    peers: { join?: [PeerMotion, RemotePeerState][]; move?: PeerMotion[]; gone?: number[] };
    /** Only the fields that changed; null removes one. */
    drones: { set?: (Partial<DroneEntity> & { id: string })[]; gone?: string[] };
    shots: { set?: ProjectileEntity[]; gone?: string[] };
  };
  own: Tree;
  /** The player's outposts, like drones. */
  outposts?: { set?: (Partial<OutpostState> & { id: string })[]; gone?: string[] };
}

/** Adds changed fields to the entities they belong to. A field that is null goes. */
function mergeById<T extends { id: string }>(into: Map<string, T>, change: { set?: (Partial<T> & { id: string })[]; gone?: string[] }): void {
  for (const item of change.set ?? []) {
    const merged = { ...into.get(item.id), ...item } as T;
    for (const [key, value] of Object.entries(item)) if (value === null) delete merged[key as keyof T];
    into.set(item.id, merged);
  }
  for (const id of change.gone ?? []) into.delete(id);
}

/** Keeps a snapshot up to date from the changes the server sends. */
export class SnapshotMirror {
  private tree: Tree;
  private peers = new Map<number, RemotePeerState>();
  private drones = new Map<string, DroneEntity>();
  private shots = new Map<string, ProjectileEntity>();
  private outposts = new Map<string, OutpostState>();

  constructor(welcome: Tree) {
    this.tree = welcome;
  }

  apply(delta: WireDelta): Tree {
    const dt = delta.simTime - Number(this.tree.simTime ?? 0);
    const groups: Record<string, Tree> = {};
    for (const key of ['player', 'activeSystem', 'multiplayer']) groups[key] = { ...(this.tree[key] as Tree | undefined) };
    groups.offers = delta.full ? {} : { ...(this.tree.offers as Tree | undefined) };
    const next: Tree = { ...this.tree, ...groups, simTime: delta.simTime };
    // The server leaves out what clients can work out: planets keep their orbit, ships their course.
    if (!delta.full) {
      const planets = groups.activeSystem.planets as SimStateSnapshot['activeSystem']['planets'];
      groups.activeSystem.planets = planets.map((p) => ({ ...p, orbitAngle: p.orbitAngle + p.orbitSpeed * dt }));
    }
    for (const fields of [delta.sys.set, delta.own]) {
      for (const [path, value] of Object.entries(fields)) {
        const dot = path.indexOf('.');
        if (dot < 0) next[path] = value;
        else if (value === null && path.startsWith('offers.')) delete groups.offers[path.slice(dot + 1)];
        else groups[path.slice(0, dot)][path.slice(dot + 1)] = value;
      }
    }

    if (delta.full) for (const list of [this.peers, this.drones, this.shots, this.outposts]) list.clear();
    for (const s of this.shots.values()) s.life -= dt;
    for (const p of [...this.peers.values(), ...this.shots.values()]) {
      p.x += p.vx * dt;
      p.y += p.vy * dt;
    }
    const { join = [], move = [], gone = [] } = delta.sys.peers;
    for (const [motion, info] of join) {
      this.peers.set(motion[0], info);
      this.place(motion);
    }
    for (const motion of move) this.place(motion);
    for (const n of gone) this.peers.delete(n);
    groups.multiplayer.peers = [...this.peers.values()].filter((p) => p.playerId !== groups.multiplayer.playerId);

    const { drones, shots } = delta.sys;
    mergeById(this.drones, drones);
    if (delta.outposts || delta.full) {
      mergeById(this.outposts, delta.outposts ?? {});
      next.outposts = [...this.outposts.values()];
    }
    for (const shot of shots.set ?? []) this.shots.set(shot.id, shot);
    for (const id of shots.gone ?? []) this.shots.delete(id);
    groups.activeSystem.drones = [...this.drones.values()];
    groups.activeSystem.projectiles = [...this.shots.values()];
    this.tree = next;
    return next;
  }

  private place([n, x, y, vx, vy, angle, shield, hull]: PeerMotion): void {
    const p = this.peers.get(n);
    if (p) Object.assign(p, { x, y, vx, vy, angle, shield, hull });
  }
}

export class RemoteWsTransport implements SimTransport {
  readonly mode: TransportMode = 'multiplayer';
  connectionState: ConnectionState = 'connecting';
  rttMs: number | null = null;
  onChat?: (msg: ChatMessage) => void;
  onError?: (msg: string) => void;

  private wsUrl: string;
  private token: string;
  private ws: GameSocket | null = null;
  private latestSnapshot: SimStateSnapshot;
  private mirror: SnapshotMirror | null = null;
  private cachedStars: StarSystemDef[] = [];
  private cachedClusters: ClusterSummary[] = [];
  private peerTargets: RemotePeerState[] = [];
  private peerDisplay = new Map<string, RemotePeerState>();
  private playerDisplay: { systemId: string; x: number; y: number; angle: number } | null = null;
  private droneDisplay = new Map<string, MotionState>();
  private fleetDisplay = new Map<string, MotionState>();
  private boatDisplay: MotionState | null = null;
  private sinceSnapshotSec = 0;
  private seq = 1;
  private clientSeq = 1;
  private pingAccum = 0;
  private reconnectAttempts = 0;
  private reconnectTimer: number | null = null;
  private manuallyClosed = false;
  private surface: SimStateSnapshot['surface'] = null;
  private viewedPlanetId: string | null = null;

  /** Called when the server no longer accepts this login. */
  onRejected: (() => void) | null = null;
  /** Called each time the server has accepted a connection and sent the world. */
  onWelcome: (() => void) | null = null;
  /** Called when the server replaces this login with a newer one, so that it does not expire. */
  onRenewed: ((token: string) => void) | null = null;
  /** A chat message was refused or not sent, so that its text can be changed and sent again. */
  onChatRefused: ((text: string) => void) | null = null;
  private lastChat = { seq: 0, text: '' };
  /** The pilot is banned. The notice says for how long. */
  onBanned: ((notice: string) => void) | null = null;
  /** The server has no place for this pilot now, or this game is too old for it (`outdated`). */
  onTurnedAway: ((notice: string, outdated: boolean) => void) | null = null;
  private readonly compress: boolean;
  private lastFrameAt = 0;
  private suspended = false;

  constructor(
    wsUrl: string,
    token: string,
    fallbackSnapshot: SimStateSnapshot,
    compress = false,
    private readonly openSocket: (url: string) => GameSocket = (url) => new WebSocket(url),
  ) {
    this.wsUrl = wsUrl;
    this.token = token;
    this.compress = compress;
    this.latestSnapshot = fallbackSnapshot;
    this.playerDisplay = {
      systemId: fallbackSnapshot.currentSystemId,
      x: fallbackSnapshot.player.x,
      y: fallbackSnapshot.player.y,
      angle: fallbackSnapshot.player.angle,
    };
    this.connect();
  }

  private applyIncomingSnapshot(raw: Record<string, unknown>): void {
    const snap = hideBlockedNames(hydrateWireSnapshot(raw, this.cachedStars, this.cachedClusters));
    if (snap.knownStars.length > 0) this.cachedStars = snap.knownStars;
    if (snap.clusters.length > 0) this.cachedClusters = snap.clusters;

    this.peerTargets = snap.multiplayer?.peers ?? [];
    this.latestSnapshot = snap;
    this.sinceSnapshotSec = 0;

    // Snap playerDisplay on first snapshot, system change, dock, or large teleport
    const p = snap.player;
    if (
      !this.playerDisplay ||
      this.playerDisplay.systemId !== snap.currentSystemId ||
      Boolean(p.dockedStationId) ||
      Math.hypot(p.x - this.playerDisplay.x, p.y - this.playerDisplay.y) > SNAP_DISTANCE
    ) {
      this.playerDisplay = {
        systemId: snap.currentSystemId,
        x: p.x,
        y: p.y,
        angle: p.angle,
      };
    }

    // Seed new drones and prune despawned ones
    const aliveDrones = new Set<string>();
    for (const d of snap.activeSystem.drones) {
      aliveDrones.add(d.id);
      const shown = this.droneDisplay.get(d.id);
      // Some hunters vanish and appear elsewhere, and would slide there.
      if (!shown || Math.hypot(d.x - shown.x, d.y - shown.y) > SNAP_DISTANCE) {
        this.droneDisplay.set(d.id, { x: d.x, y: d.y, angle: d.angle });
      }
    }
    for (const key of Array.from(this.droneDisplay.keys())) {
      if (!aliveDrones.has(key)) this.droneDisplay.delete(key);
    }

    // Seed/snap visible AI fleet ships and prune hidden/decommissioned ones
    const aliveFleet = new Set<string>();
    for (const sh of snap.fleetShips) {
      if (getAutomatedShipVisibleSystemId(sh) !== snap.currentSystemId) continue;
      if (sh.x === 0 && sh.y === 0) continue;
      aliveFleet.add(sh.id);
      const prev = this.fleetDisplay.get(sh.id);
      if (!prev || (prev.x === 0 && prev.y === 0) || Math.hypot(sh.x - prev.x, sh.y - prev.y) > SNAP_DISTANCE) {
        this.fleetDisplay.set(sh.id, { x: sh.x, y: sh.y, angle: sh.angle });
      }
    }
    const { boat } = snap.player;
    if (!boat) this.boatDisplay = null;
    else this.boatDisplay ??= { x: boat.x, y: boat.y, angle: boat.angle };
    for (const key of Array.from(this.fleetDisplay.keys())) {
      if (!aliveFleet.has(key)) this.fleetDisplay.delete(key);
    }
  }

  private connect(): void {
    if (this.manuallyClosed) return;
    this.connectionState = this.reconnectAttempts > 0 ? 'reconnecting' : 'connecting';
    try {
      const sep = this.wsUrl.includes('?') ? '&' : '?';
      const url = `${this.wsUrl}${sep}token=${encodeURIComponent(this.token)}&d=1&p=${CLIENT_VERSION}&map=${MAP_VERSION}${this.compress ? '&z=1' : ''}`;
      const ws = this.openSocket(url);
      this.ws = ws;
      this.mirror = null;

      ws.onopen = () => {
        if (this.ws !== ws) return; // replaced by a newer connection, here and below
        this.connectionState = 'connected';
        this.reconnectAttempts = 0;
        this.lastFrameAt = Date.now();
        this.sendPing();
      };

      ws.onmessage = (ev) => {
        if (this.ws !== ws) return;
        this.lastFrameAt = Date.now();
        try {
          const env = JSON.parse(String(ev.data)) as { v: number; type: string; payload: Record<string, unknown> };
          if (!env || env.v !== 1) return;
          if ((env.type === 'welcome' || env.type === 'snapshot') && env.payload?.snapshot) {
            const snapshot = env.payload.snapshot as Tree;
            this.applyIncomingSnapshot(snapshot);
            if (env.type === 'welcome') this.mirror = new SnapshotMirror(snapshot);
            if (env.type === 'welcome' && typeof env.payload.token === 'string') {
              this.token = env.payload.token;
              this.onRenewed?.(this.token);
            }
            if (env.type === 'welcome') this.onWelcome?.();
            // A new connection starts with no planet open on the server.
            if (env.type === 'welcome' && this.viewedPlanetId) this.dispatch({ type: 'VIEW_PLANET', planetId: this.viewedPlanetId });
          } else if (env.type === 'delta' && this.mirror) {
            this.applyIncomingSnapshot(this.mirror.apply(env.payload as unknown as WireDelta));
          } else if (env.type === 'surface') {
            // One closed since may still arrive.
            if (env.payload?.planetId === this.viewedPlanetId) this.surface = env.payload as unknown as SimStateSnapshot['surface'];
          } else if (env.type === 'surface_change' && env.payload?.planetId === this.viewedPlanetId) {
            const next = applySurfaceChange(this.surface, env.payload as unknown as SurfaceChange);
            if (next) this.surface = next;
            // One went missing, so ask for the whole planet again.
            else if (this.viewedPlanetId) this.dispatch({ type: 'VIEW_PLANET', planetId: this.viewedPlanetId });
          } else if (env.type === 'pong') {
            const sent = Number(env.payload?.clientTimeMs ?? 0);
            if (sent > 0) this.rttMs = Math.max(0, Date.now() - sent);
          } else if (env.type === 'chat' && env.payload) {
            this.onChat?.(env.payload as unknown as ChatMessage);
          } else if (env.type === 'cmd_error') {
            this.onError?.(String(env.payload?.message ?? 'Server rejected command.'));
            if (env.payload?.clientSeq === this.lastChat.seq) this.onChatRefused?.(this.lastChat.text);
          }
        } catch {
          // Ignore malformed frames
        }
      };

      ws.onclose = (ev) => {
        if (this.ws !== ws) return;
        this.ws = null;
        if (ev.code === CLOSE_SIGN_IN_AGAIN) {
          this.manuallyClosed = true;
          this.connectionState = 'disconnected';
          this.onRejected?.();
          return;
        }
        if (ev.code === CLOSE_BANNED) {
          this.manuallyClosed = true;
          this.connectionState = 'disconnected';
          this.onBanned?.(ev.reason || 'This pilot is banned.');
          return;
        }
        if (ev.code === CLOSE_FULL || ev.code === CLOSE_UPDATE) {
          this.manuallyClosed = true;
          this.connectionState = 'disconnected';
          this.onTurnedAway?.(ev.reason, ev.code === CLOSE_UPDATE);
          return;
        }
        if (this.manuallyClosed || this.suspended) {
          this.connectionState = 'disconnected';
          return;
        }
        this.connectionState = 'reconnecting';
        const delay = computeReconnectBackoffMs(this.reconnectAttempts++);
        this.reconnectTimer = window.setTimeout(() => this.connect(), delay);
      };

      ws.onerror = () => {
        if (this.ws !== ws) return;
        this.onError?.('Connection to Voidwright server failed.');
      };
    } catch {
      this.connectionState = 'disconnected';
    }
  }

  protected sendPing(): void {
    if (!this.ws || this.ws.readyState !== SOCKET_OPEN) return;
    this.ws.send(
      JSON.stringify({
        v: 1,
        type: 'ping',
        seq: this.seq++,
        ts: Date.now(),
        payload: { clientTimeMs: Date.now() },
      }),
    );
  }

  getSnapshot(): SimStateSnapshot {
    const latest = this.latestSnapshot;
    const extrapT = Math.min(this.sinceSnapshotSec, MAX_SNAPSHOT_EXTRAP_SEC);
    const clockT = Math.min(this.sinceSnapshotSec, MAX_CLOCK_EXTRAP_SEC);
    const pd = this.playerDisplay;
    const lp = latest.player;

    const smoothedPlayer = {
      ...lp,
      x: pd ? pd.x : lp.x,
      y: pd ? pd.y : lp.y,
      angle: pd ? pd.angle : lp.angle,
      boat: lp.boat && this.boatDisplay ? { ...lp.boat, x: this.boatDisplay.x, y: this.boatDisplay.y, angle: this.boatDisplay.angle } : lp.boat,
      emergenceFlash: Math.max(0, lp.emergenceFlash - extrapT * 1.6),
      jumpSpool: lp.jumpSpool
        ? { ...lp.jumpSpool, remaining: Math.max(0, lp.jumpSpool.remaining - extrapT) }
        : null,
      jumpTransit: lp.jumpTransit
        ? { ...lp.jumpTransit, elapsed: Math.min(lp.jumpTransit.duration, lp.jumpTransit.elapsed + clockT) }
        : null,
    };

    const sys = latest.activeSystem;
    const planets = sys.planets.map((pl) => ({
      ...pl,
      orbitAngle: pl.orbitAngle + pl.orbitSpeed * extrapT,
    }));
    const drones = sys.drones.map((dr) => {
      const dd = this.droneDisplay.get(dr.id);
      return dd ? { ...dr, x: dd.x, y: dd.y, angle: dd.angle } : dr;
    });
    const projectiles = sys.projectiles.map((pr) => ({
      ...pr,
      x: pr.x + pr.vx * extrapT,
      y: pr.y + pr.vy * extrapT,
    }));
    const fleetShips = latest.fleetShips.map((sh) => {
      const fd = this.fleetDisplay.get(sh.id);
      return fd ? { ...sh, x: fd.x, y: fd.y, angle: fd.angle } : sh;
    });
    const beams =
      sys.beams.length > 0
        ? sys.beams.map((bm) => {
            if (pd && Math.hypot(bm.x1 - lp.x, bm.y1 - lp.y) <= 14) {
              return { ...bm, x1: pd.x, y1: pd.y };
            }
            for (const sh of latest.fleetShips) {
              const fd = this.fleetDisplay.get(sh.id);
              if (fd && Math.hypot(bm.x1 - sh.x, bm.y1 - sh.y) <= 8) {
                return { ...bm, x1: fd.x, y1: fd.y };
              }
            }
            return bm;
          })
        : sys.beams;

    const scanPulse = latest.scanPulse
      ? { ...latest.scanPulse, age: Math.min(latest.scanPulse.duration, latest.scanPulse.age + extrapT) }
      : null;

    return {
      ...latest,
      surface: this.surface,
      simTime: latest.simTime + clockT,
      player: smoothedPlayer,
      fleetShips,
      scanPulse,
      activeSystem: {
        ...sys,
        planets,
        drones,
        projectiles,
        beams,
      },
      multiplayer: latest.multiplayer
        ? {
            ...latest.multiplayer,
            peers: this.peersInSight(latest, smoothedPlayer),
          }
        : undefined,
    };
  }

  /** A nebula hides other pilots until they are close. */
  private peersInSight(snap: SimStateSnapshot, me: { x: number; y: number }): RemotePeerState[] {
    const peers = Array.from(this.peerDisplay.values());
    if (!landmarksIn(snap).clouded.has(snap.currentSystemId)) return peers;
    return peers.filter((p) => Math.hypot(p.x - me.x, p.y - me.y) <= LANDMARKS.nebula.contactRange);
  }

  dispatch(cmd: SimCommand | MultiplayerCommand): void {
    if (cmd.type === 'VIEW_PLANET') {
      this.viewedPlanetId = cmd.planetId;
      this.surface = null;
    }
    if (!this.ws || this.ws.readyState !== SOCKET_OPEN) {
      if (!UNNOTICED.has(cmd.type)) this.onError?.('You are offline, so that was not sent. Try again when you are back.');
      if (cmd.type === 'SEND_CHAT') this.onChatRefused?.(cmd.text);
      return;
    }
    if (cmd.type === 'SEND_CHAT') this.lastChat = { seq: this.clientSeq, text: cmd.text };
    this.ws.send(
      JSON.stringify({
        v: 1,
        type: 'cmd',
        seq: this.seq++,
        ts: Date.now(),
        payload: { clientSeq: this.clientSeq++, command: cmd },
      }),
    );
  }

  /** Drops the connection to save data and battery while the app is in the background. */
  suspend(): void {
    this.suspended = true;
    this.dropSocket();
    this.connectionState = 'disconnected';
  }

  /** Reconnects at once, instead of waiting out the retry delay. Does nothing while the connection works. */
  resume(): void {
    this.suspended = false;
    if (this.manuallyClosed || (this.ws && Date.now() - this.lastFrameAt < SILENCE_MS)) return;
    this.dropSocket();
    this.reconnectAttempts = Math.max(1, this.reconnectAttempts);
    this.connect();
  }

  private dropSocket(): void {
    if (this.reconnectTimer !== null) clearTimeout(this.reconnectTimer);
    this.reconnectTimer = null;
    const ws = this.ws;
    this.ws = null;
    ws?.close();
  }

  step(dt: number): void {
    // Moving between Wi-Fi and mobile data can leave a connection that looks open but is dead.
    if (this.connectionState === 'connected' && Date.now() - this.lastFrameAt > SILENCE_MS) this.resume();
    this.sinceSnapshotSec = Math.min(MAX_CLOCK_EXTRAP_SEC, this.sinceSnapshotSec + dt);

    const latest = this.latestSnapshot;
    if (this.playerDisplay && !latest.player.dockedStationId && !latest.player.jumpTransit) {
      stepMotionEstimate(this.playerDisplay, latest.player, this.sinceSnapshotSec, dt, 16, 18);
    }

    for (const dr of latest.activeSystem.drones) {
      const dd = this.droneDisplay.get(dr.id);
      if (dd) {
        stepMotionEstimate(dd, dr, this.sinceSnapshotSec, dt, 14, 16);
      }
    }

    for (const sh of latest.fleetShips) {
      const fd = this.fleetDisplay.get(sh.id);
      if (fd) {
        stepMotionEstimate(fd, { x: sh.x, y: sh.y, vx: 0, vy: 0, angle: sh.angle }, this.sinceSnapshotSec, dt, 12, 14);
      }
    }

    const { boat } = latest.player;
    if (boat && this.boatDisplay) stepMotionEstimate(this.boatDisplay, { ...boat, vx: 0, vy: 0 }, this.sinceSnapshotSec, dt, 12, 14);

    const peerAlpha = 1 - Math.exp(-14 * Math.max(0, dt));
    interpolatePeers(this.peerDisplay, this.peerTargets, peerAlpha, dt, this.sinceSnapshotSec);

    this.pingAccum += dt;
    if (this.pingAccum >= 3.0) {
      this.pingAccum = 0;
      this.sendPing();
    }
  }

  disconnect(): void {
    this.manuallyClosed = true;
    if (this.reconnectTimer !== null) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    this.ws?.close();
    this.ws = null;
    this.connectionState = 'disconnected';
  }
}

/** Commands that the game sends by itself or many times a second. Nobody needs to hear that one was lost. */
const UNNOTICED = new Set(['VIEW_PLANET', 'SELECT_TARGET', 'MANUAL_THRUST', 'AIM', 'AIM_LASER', 'CRACK_CORE', 'SET_PHONE']);

/** WebSocket close code for a login the server no longer accepts. */
const CLOSE_SIGN_IN_AGAIN = 4001;
const CLOSE_BANNED = 4003;
const CLOSE_FULL = 4004;
const CLOSE_UPDATE = 4005;

/** The commands and messages this game knows. A server refuses versions that would no longer work; see ClientVersion in server/internal/net/server.go. */
const CLIENT_VERSION = 2;
/** The server sends 20 updates a second, so this much silence means the connection is dead. */
const SILENCE_MS = 6000;

const SESSION_KEY = 'voidwright_mp_session';

/** The login this device last used, so players stay signed in. */
export interface SavedSession {
  url: string;
  callsign: string;
  token: string;
  guest: boolean;
}

export function loadSession(): SavedSession | null {
  try {
    const s = JSON.parse(window.localStorage.getItem(SESSION_KEY) ?? 'null') as SavedSession | null;
    return s && s.url && s.callsign && s.token ? s : null;
  } catch {
    return null;
  }
}

export function saveSession(s: SavedSession | null): void {
  try {
    if (s) window.localStorage.setItem(SESSION_KEY, JSON.stringify(s));
    else window.localStorage.removeItem(SESSION_KEY);
  } catch {
    // Ignore storage errors
  }
}

/** Storage key for a guest's session token: the only proof of ownership for a passwordless callsign. */
export function guestTokenKey(wsUrl: string, callsign: string): string {
  return `voidwright_mp_guest_token:${wsUrl.trim()}:${callsign.trim().toLowerCase()}`;
}

function httpBaseOf(wsUrl: string): string {
  return wsUrl
    .replace(/^wss:\/\//i, 'https://')
    .replace(/^ws:\/\//i, 'http://')
    .replace(/\/ws\/?$/i, '');
}

const ACCOUNT_ERRORS: Record<string, string> = {
  'invalid credentials': 'Wrong callsign or password.',
  'sign in again': 'Your sign-in is no longer valid. Please sign in again.',
};

export interface AccountReply {
  callsign?: string;
  token?: string;
  recoveryCode?: string;
  path?: string;
}

/** Asks the server to change or read the player's account. Errors are ready to show. */
export async function accountRequest(
  wsUrl: string,
  what: 'password' | 'recovery-code' | 'recover' | 'export',
  body: Record<string, string>,
  token?: string,
): Promise<AccountReply> {
  let resp: Response;
  try {
    resp = await fetch(`${httpBaseOf(wsUrl.trim())}/api/auth/${what}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      body: JSON.stringify(body),
    });
  } catch {
    throw new Error("Can't reach the server. Try again in a moment.");
  }
  const data = (await resp.json().catch(() => ({}))) as AccountReply & { error?: string };
  if (resp.ok) return data;
  if (!data.error && [502, 503, 504].includes(resp.status)) throw new Error('The server is not running right now. Try again in a few minutes.');
  if (!data.error && resp.status === 404) throw new Error("This server can't do that yet.");
  const reason = data.error ?? `HTTP ${resp.status}`;
  if (what === 'recover' && reason === 'invalid credentials') throw new Error('Wrong callsign or recovery code.');
  throw new Error(ACCOUNT_ERRORS[reason] ?? reason[0].toUpperCase() + reason.slice(1));
}

/** Where a browser can download what the server keeps about the player. It works for a few minutes. */
export async function exportAddress(session: SavedSession): Promise<string> {
  const { path } = await accountRequest(session.url, 'export', {}, session.token);
  return httpBaseOf(session.url) + path;
}

const DELETE_ERRORS: Record<string, string> = {
  'server down': 'The server is not running right now. Try again in a few minutes.',
  'invalid credentials': 'Wrong callsign or password.',
  'guest on another device': 'This pilot is a guest, so it can only be deleted on the device and browser it was made on.',
};

/**
 * Erases a pilot on the server for good, and forgets them on this device. An account needs its
 * password. A guest needs the token that only their own device has. Errors are ready to show.
 */
export async function deleteAccount(wsUrl: string, callsign: string, password: string): Promise<void> {
  const url = wsUrl.trim();
  const name = callsign.trim();
  const session = loadSession();
  const mine = session?.url === url && session.callsign.toLowerCase() === name.toLowerCase();
  let token = mine ? session.token : null;
  try {
    token ??= window.localStorage.getItem(guestTokenKey(url, name));
  } catch {
    // Ignore storage errors
  }
  let resp: Response;
  try {
    resp = await fetch(`${httpBaseOf(url)}/api/auth/delete`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      body: JSON.stringify({ callsign: name, password }),
    });
  } catch {
    throw new Error("Can't reach the server. Nothing was deleted. Check your connection and try again.");
  }
  const data = (await resp.json().catch(() => ({}))) as { error?: string; deleted?: boolean };
  if (!resp.ok || !data.deleted) {
    const reason = !data.error && [502, 503, 504].includes(resp.status) ? 'server down' : (data.error ?? `HTTP ${resp.status}`);
    throw new Error(DELETE_ERRORS[reason] ?? `Couldn't delete the account: ${reason}`);
  }
  if (mine) saveSession(null);
  try {
    window.localStorage.removeItem(guestTokenKey(url, name));
    if (window.localStorage.getItem('voidwright_mp_callsign')?.toLowerCase() === name.toLowerCase()) {
      window.localStorage.removeItem('voidwright_mp_callsign');
    }
  } catch {
    // Ignore storage errors
  }
}

/** Keeps a login that has another callsign now, because the operator or the player changed it. */
export function renameSession(session: SavedSession, callsign: string, token = session.token): SavedSession {
  const next = { ...session, callsign, token };
  const saved = loadSession(); // which can be another pilot's, from another tab
  if (saved?.url === session.url && saved.token === session.token) saveSession(next);
  try {
    window.localStorage.removeItem(guestTokenKey(session.url, session.callsign));
    if (next.guest) window.localStorage.setItem(guestTokenKey(next.url, callsign), token);
  } catch {
    // Ignore storage errors
  }
  return next;
}

/** Takes a new callsign after the operator took the old one away. Errors are ready to show. */
export async function chooseCallsign(session: SavedSession, callsign: string): Promise<SavedSession> {
  let resp: Response;
  try {
    resp = await fetch(`${httpBaseOf(session.url)}/api/auth/callsign`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${session.token}` },
      body: JSON.stringify({ callsign: callsign.trim() }),
    });
  } catch {
    throw new Error("Can't reach the server. Try again in a moment.");
  }
  const data = (await resp.json().catch(() => ({}))) as { error?: string; callsign?: string; token?: string };
  if (!resp.ok || !data.callsign || !data.token) {
    throw new Error(data.error === 'callsign unavailable' ? 'That callsign is taken. Try another one.' : data.error || `HTTP ${resp.status}`);
  }
  return renameSession(session, data.callsign, data.token);
}

export async function authenticateServer(
  wsUrl: string,
  action: 'guest' | 'register' | 'login',
  callsign: string,
  password?: string,
  guestToken?: string | null,
  rulesAccepted = 0,
): Promise<{ playerId: string; callsign: string; token: string; recoveryCode?: string }> {
  const httpBase = httpBaseOf(wsUrl);
  const endpoint =
    action === 'guest'
      ? `${httpBase}/api/auth/guest`
      : action === 'register'
        ? `${httpBase}/api/auth/register`
        : `${httpBase}/api/auth/login`;
  const resp = await fetch(endpoint, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(action !== 'login' && guestToken ? { Authorization: `Bearer ${guestToken}` } : {}),
    },
    body: JSON.stringify({ callsign, ...(action === 'guest' ? {} : { password }), ...(rulesAccepted ? { rulesAccepted } : {}) }),
  });
  // A proxy answers for a server that is down, and not in JSON.
  const data = (await resp.json().catch(() => ({}))) as { error?: string; playerId?: string; callsign?: string; token?: string; recoveryCode?: string };
  if (!data.error && [502, 503, 504].includes(resp.status)) throw new Error('server down');
  if (!resp.ok || !data.token || !data.playerId) {
    throw new Error(data.error || `HTTP ${resp.status}`);
  }
  return { playerId: data.playerId, callsign: data.callsign ?? callsign, token: data.token, recoveryCode: data.recoveryCode };
}
