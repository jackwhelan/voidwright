import type { MultiplayerCommand, SharedModularStructure, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { RemoteWsTransport, type GameSocket, type TransportMode } from './transport';

/** Whether this build has the server's rules in it. scripts/build-solo.mjs makes them. */
const HAS_SOLO_RULES = typeof __SOLO_RULES__ !== 'undefined' && __SOLO_RULES__;

/** Why this copy of the game cannot be played offline, or '' if it can. Browsers from before 2023 lack something. */
export function whyNoSolo(): string {
  if (!HAS_SOLO_RULES) return 'This copy of the game was made without offline play.';
  const needs = [typeof Worker, typeof WebAssembly, typeof DecompressionStream, typeof indexedDB, typeof navigator.locks];
  return needs.includes('undefined') ? "This browser can't play offline. Update it, or use another one." : '';
}

/** What to do with the save there is before a new game: keep a copy beside it, or nothing. False goes on with it. */
export type StartAgain = false | 'aside' | 'erase';

export type ToSolo =
  | { type: 'open'; seed: number; base: string; startAgain: StartAgain }
  | { type: 'message'; text: string }
  | { type: 'tick'; sec: number }
  | { type: 'save' }
  | { type: 'close' }
  | { type: 'leave' };
export type FromSolo =
  | { type: 'message'; text: string }
  | { type: 'ticked' }
  | { type: 'warning'; message: string }
  | { type: 'failed'; message: string; unreadable?: boolean };

/** The parts of a Worker that are used, so that tests can stand in for one. */
export interface SoloWorker {
  onmessage: ((ev: MessageEvent<FromSolo>) => void) | null;
  onerror: ((ev: ErrorEvent) => void) | null;
  postMessage(msg: ToSolo): void;
  terminate(): void;
}

/** The longest stretch played at once, so that a slow device falls behind instead of freezing. */
const MAX_OWED_SEC = 0.25;

/** Looks like a connection to a server, but the server's rules run in a worker on this device. */
class SoloSocket implements GameSocket {
  readyState = 0;
  onopen: GameSocket['onopen'] = null;
  onmessage: GameSocket['onmessage'] = null;
  onclose: GameSocket['onclose'] = null;
  onerror: GameSocket['onerror'] = null;
  onWarning: ((message: string) => void) | null = null;
  onFailed: ((message: string, unreadable: boolean) => void) | null = null;
  private owed = 0;
  private busy = false;

  constructor(private worker: SoloWorker, seed: number, base: string, startAgain: StartAgain) {
    worker.onmessage = ({ data }) => {
      // Still worth hearing after leaving, as the last save is made then.
      if (data.type === 'warning') this.onWarning?.(data.message);
      if (this.readyState === 3) return;
      if (data.type === 'ticked') this.busy = false;
      else if (data.type === 'failed') this.stop(data.message, data.unreadable);
      else if (data.type === 'message') {
        if (this.readyState === 0) {
          this.readyState = 1;
          this.onopen?.(new Event('open'));
        }
        this.onmessage?.(new MessageEvent('message', { data: data.text }));
      }
    };
    worker.onerror = (ev) => {
      if (this.readyState !== 3) this.stop(`The offline game stopped working: ${ev.message}`);
    };
    worker.postMessage({ type: 'open', seed, base, startAgain });
  }

  private stop(message: string, unreadable = false): void {
    this.readyState = 3;
    this.worker.terminate();
    this.onFailed?.(message, unreadable);
  }

  send(text: string): void {
    this.worker.postMessage({ type: 'message', text });
  }

  tick(sec: number): void {
    this.owed = Math.min(MAX_OWED_SEC, this.owed + sec);
    if (this.busy || this.readyState !== 1) return;
    this.busy = true;
    this.worker.postMessage({ type: 'tick', sec: this.owed });
    this.owed = 0;
  }

  save(): void {
    if (this.readyState === 1) this.worker.postMessage({ type: 'save' });
  }

  /** Saves, then ends the worker. */
  close(): void {
    this.end('close');
  }

  /** Ends the worker without saving. */
  leave(): void {
    this.end('leave');
  }

  private end(type: 'close' | 'leave'): void {
    if (this.readyState === 3) return;
    this.readyState = 3;
    this.worker.postMessage({ type });
  }
}

const startWorker = (): SoloWorker => new Worker(new URL('./solo-worker.ts', import.meta.url), { type: 'module' });

/** Solo on the server's rules. The client treats it as a server that can be paused. */
export class SoloRulesTransport extends RemoteWsTransport {
  readonly mode: TransportMode = 'solo';
  /** The game could not start or has stopped. Unreadable means that its save is the reason. */
  onFailed: ((message: string, unreadable: boolean) => void) | null = null;
  private readonly socket: SoloSocket;
  private paused = false;
  private timeScale = 1;
  private sharedFrom?: SharedModularStructure[];
  private gameStations?: SharedModularStructure[];

  constructor(seed: number, fallback: SimStateSnapshot, startAgain: StartAgain = false, worker: () => SoloWorker = startWorker) {
    const base = new URL('./solo/', globalThis.location?.href ?? 'http://localhost/').href;
    const socket = new SoloSocket(worker(), seed, base, startAgain);
    super('', '', fallback, false, () => socket);
    this.socket = socket;
    socket.onWarning = (message) => this.onError?.(message);
    socket.onFailed = (message, unreadable) => {
      this.connectionState = 'disconnected';
      this.onFailed?.(message, unreadable);
    };
  }

  step(dt: number): void {
    if (this.paused) return;
    this.socket.tick(dt * this.timeScale);
    super.step(dt * this.timeScale);
  }

  dispatch(cmd: SimCommand | MultiplayerCommand): void {
    if (cmd.type === 'TOGGLE_PAUSE') this.paused = !this.paused;
    else if (cmd.type === 'SET_TIME_SCALE') this.timeScale = Math.max(1, Math.min(2, cmd.scale));
    else super.dispatch(cmd);
  }

  getSnapshot(): SimStateSnapshot {
    // There are no other players, so the screens for them stay away.
    const snap = super.getSnapshot();
    const mp = snap.multiplayer;
    const { playerId, sharedStructures } = mp ?? {};
    if (sharedStructures !== this.sharedFrom) {
      // The same list as long as nothing changed, as the map plans its route again with a new one.
      this.sharedFrom = sharedStructures;
      this.gameStations = sharedStructures?.filter((s) => s.ownerId !== playerId || s.planetId);
    }
    return { ...snap, paused: this.paused, timeScale: this.timeScale, multiplayer: undefined, testWing: mp?.wing || mp?.wingAsks?.length ? mp : undefined, gameStations: this.gameStations };
  }

  save(): void {
    this.socket.save();
  }

  /** Ends this game without saving, for a new one that replaces its save. */
  leave(): void {
    this.socket.leave();
  }

  // Nothing is sent over the network, so there is no connection to drop or renew.
  suspend(): void {}
  resume(): void {}
  protected sendPing(): void {}
}
