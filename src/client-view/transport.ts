import { VoidwrightSim } from '../sim-core/simulation';
import type {
  ChatMessage,
  MultiplayerCommand,
  RemotePeerState,
  SimCommand,
  SimStateSnapshot,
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
  exportSaveData?(): string;
  disconnect?(): void;
  onChat?: (msg: ChatMessage) => void;
  onError?: (msg: string) => void;
}

export const SAVE_STORAGE_KEY = 'voidwright_phase0_save_v1';

export class LocalSimTransport implements SimTransport {
  readonly mode: TransportMode = 'solo';
  readonly connectionState: ConnectionState = 'local';
  readonly rttMs: number | null = null;
  private sim: VoidwrightSim;

  constructor(worldSeed = 42077, initialSaveRaw?: string | null) {
    if (initialSaveRaw) {
      const restored = VoidwrightSim.fromSaveData(initialSaveRaw);
      if (restored) {
        this.sim = restored;
        return;
      }
    }
    this.sim = new VoidwrightSim(worldSeed);
  }

  getSnapshot(): SimStateSnapshot {
    return this.sim.getSnapshot();
  }

  dispatch(cmd: SimCommand | MultiplayerCommand): void {
    // Only dispatch Phase 0/1 commands into headless solo sim
    if (
      cmd.type === 'SEND_CHAT' ||
      cmd.type === 'PLACE_MARKET_ORDER' ||
      cmd.type === 'CANCEL_MARKET_ORDER' ||
      cmd.type === 'FILL_MARKET_ORDER' ||
      cmd.type === 'P2P_TRANSFER' ||
      cmd.type === 'CREATE_CONTRACT' ||
      cmd.type === 'ACCEPT_CONTRACT' ||
      cmd.type === 'COMPLETE_CONTRACT' ||
      cmd.type === 'CANCEL_CONTRACT' ||
      cmd.type === 'MINT_BPC' ||
      cmd.type === 'BUILD_FROM_BPC' ||
      cmd.type === 'SET_RELAY_ACCESS'
    ) {
      return;
    }
    this.sim.dispatch(cmd);
  }

  step(dt: number): void {
    this.sim.step(dt);
  }

  exportSaveData(): string {
    return this.sim.exportSaveData();
  }
}

export function hydrateWireSnapshot(raw: Record<string, unknown>): SimStateSnapshot {
  const chartedRaw = raw.chartedSystemIds;
  const chartedSet =
    chartedRaw instanceof Set
      ? chartedRaw
      : Array.isArray(chartedRaw)
        ? new Set<string>(chartedRaw.map(String))
        : new Set<string>();
  return {
    ...(raw as unknown as SimStateSnapshot),
    chartedSystemIds: chartedSet,
  };
}

export function computeReconnectBackoffMs(attempt: number): number {
  return Math.min(15_000, Math.round(1000 * Math.pow(1.7, Math.max(0, attempt))));
}

/** Smoothly interpolates remote peer ships between server ticks for crisp 60 FPS rendering. */
export function interpolatePeers(
  displayed: Map<string, RemotePeerState>,
  targetPeers: readonly RemotePeerState[],
  alpha: number,
): RemotePeerState[] {
  const alive = new Set<string>();
  const out: RemotePeerState[] = [];
  const t = Math.max(0, Math.min(1, alpha));
  for (const target of targetPeers) {
    alive.add(target.playerId);
    const prev = displayed.get(target.playerId);
    if (!prev || Math.hypot(target.x - prev.x, target.y - prev.y) > 250) {
      const cloned = { ...target };
      displayed.set(target.playerId, cloned);
      out.push(cloned);
    } else {
      prev.x += (target.x - prev.x) * t;
      prev.y += (target.y - prev.y) * t;
      prev.angle = target.angle;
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

export class RemoteWsTransport implements SimTransport {
  readonly mode: TransportMode = 'multiplayer';
  connectionState: ConnectionState = 'connecting';
  rttMs: number | null = null;
  onChat?: (msg: ChatMessage) => void;
  onError?: (msg: string) => void;

  private wsUrl: string;
  private token: string;
  private ws: WebSocket | null = null;
  private latestSnapshot: SimStateSnapshot;
  private peerTargets: RemotePeerState[] = [];
  private peerDisplay = new Map<string, RemotePeerState>();
  private seq = 1;
  private clientSeq = 1;
  private pingAccum = 0;
  private reconnectAttempts = 0;
  private reconnectTimer: number | null = null;
  private manuallyClosed = false;

  constructor(wsUrl: string, token: string, fallbackSnapshot: SimStateSnapshot) {
    this.wsUrl = wsUrl;
    this.token = token;
    this.latestSnapshot = fallbackSnapshot;
    this.connect();
  }

  private connect(): void {
    if (this.manuallyClosed) return;
    this.connectionState = this.reconnectAttempts > 0 ? 'reconnecting' : 'connecting';
    try {
      const sep = this.wsUrl.includes('?') ? '&' : '?';
      const url = `${this.wsUrl}${sep}token=${encodeURIComponent(this.token)}`;
      const ws = new WebSocket(url);
      this.ws = ws;

      ws.onopen = () => {
        this.connectionState = 'connected';
        this.reconnectAttempts = 0;
        this.sendPing();
      };

      ws.onmessage = (ev) => {
        try {
          const env = JSON.parse(String(ev.data)) as { v: number; type: string; payload: Record<string, unknown> };
          if (!env || env.v !== 1) return;
          if ((env.type === 'welcome' || env.type === 'snapshot') && env.payload?.snapshot) {
            const snap = hydrateWireSnapshot(env.payload.snapshot as Record<string, unknown>);
            this.peerTargets = snap.multiplayer?.peers ?? [];
            this.latestSnapshot = snap;
          } else if (env.type === 'pong') {
            const sent = Number(env.payload?.clientTimeMs ?? 0);
            if (sent > 0) this.rttMs = Math.max(0, Date.now() - sent);
          } else if (env.type === 'chat' && env.payload) {
            this.onChat?.(env.payload as unknown as ChatMessage);
          } else if (env.type === 'cmd_error') {
            this.onError?.(String(env.payload?.message ?? 'Server rejected command.'));
          }
        } catch {
          // Ignore malformed frames
        }
      };

      ws.onclose = () => {
        this.ws = null;
        if (this.manuallyClosed) {
          this.connectionState = 'disconnected';
          return;
        }
        this.connectionState = 'reconnecting';
        const delay = computeReconnectBackoffMs(this.reconnectAttempts++);
        this.reconnectTimer = window.setTimeout(() => this.connect(), delay);
      };

      ws.onerror = () => {
        this.onError?.('Connection to Voidwright server failed.');
      };
    } catch {
      this.connectionState = 'disconnected';
    }
  }

  private sendPing(): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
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
    if (this.latestSnapshot.multiplayer) {
      return {
        ...this.latestSnapshot,
        multiplayer: {
          ...this.latestSnapshot.multiplayer,
          peers: Array.from(this.peerDisplay.values()),
        },
      };
    }
    return this.latestSnapshot;
  }

  dispatch(cmd: SimCommand | MultiplayerCommand): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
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

  step(dt: number): void {
    interpolatePeers(this.peerDisplay, this.peerTargets, Math.min(1, dt * 10));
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

export async function authenticateServer(
  wsUrl: string,
  action: 'guest' | 'register' | 'login',
  callsign: string,
  password?: string,
): Promise<{ playerId: string; callsign: string; token: string }> {
  const httpBase = wsUrl
    .replace(/^wss:\/\//i, 'https://')
    .replace(/^ws:\/\//i, 'http://')
    .replace(/\/ws\/?$/i, '');
  const endpoint =
    action === 'guest'
      ? `${httpBase}/api/auth/guest`
      : action === 'register'
        ? `${httpBase}/api/auth/register`
        : `${httpBase}/api/auth/login`;
  const resp = await fetch(endpoint, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(action === 'guest' ? { callsign } : { callsign, password }),
  });
  const data = (await resp.json()) as { error?: string; playerId?: string; callsign?: string; token?: string };
  if (!resp.ok || !data.token || !data.playerId) {
    throw new Error(data.error || `HTTP ${resp.status}`);
  }
  return { playerId: data.playerId, callsign: data.callsign ?? callsign, token: data.token };
}
