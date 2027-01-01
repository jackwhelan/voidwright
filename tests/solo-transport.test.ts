import { describe, expect, it } from 'vitest';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { getRelayToll } from '../src/sim-core/queries';
import { localStructures, selectInSystem } from '../src/client-view/selection';
import { SoloRulesTransport, type FromSolo, type SoloWorker, type ToSolo } from '../src/client-view/solo-transport';

class FakeWorker implements SoloWorker {
  onmessage: SoloWorker['onmessage'] = null;
  onerror: SoloWorker['onerror'] = null;
  sent: ToSolo[] = [];
  ended = false;
  postMessage(msg: ToSolo): void {
    this.sent.push(msg);
  }
  terminate(): void {
    this.ended = true;
  }
  say(data: FromSolo): void {
    this.onmessage?.(new MessageEvent('message', { data }));
  }
  take(): ToSolo[] {
    return this.sent.splice(0);
  }
}

function start() {
  const worker = new FakeWorker();
  const snapshot = newGameSnapshot(42077);
  const solo = new SoloRulesTransport(42077, snapshot, false, () => worker);
  const wire = { ...snapshot, knownStars: undefined, clusters: undefined, chartedSystemIds: [...snapshot.chartedSystemIds], multiplayer: { peers: [] } };
  const welcome = () => worker.say({ type: 'message', text: JSON.stringify({ v: 1, type: 'welcome', payload: { snapshot: wire } }) });
  return { worker, solo, welcome };
}

describe('Solo on the server rules', () => {
  it('starts when the worker sends the world, and shows nothing about other players', () => {
    const { worker, solo, welcome } = start();
    let ready = false;
    solo.onWelcome = () => (ready = true);
    expect(worker.take()).toMatchObject([{ type: 'open', seed: 42077 }]);
    solo.step(0.05);
    expect(worker.take()).toEqual([]);
    welcome();
    expect(ready).toBe(true);
    expect(solo.mode).toBe('solo');
    expect(solo.connectionState).toBe('connected');
    expect(solo.getSnapshot().multiplayer).toBeUndefined();
  });

  it('shows the stations that the game runs, and the pilot’s own once', () => {
    const { worker, solo } = start();
    const base = newGameSnapshot(42077);
    const here = base.currentSystemId;
    const station = (id: string, ownerId: string) => ({ id, name: id, systemId: here, x: 900, y: 0, grid: {}, ownerId, ownerCallsign: ownerId, hasMarket: true, hasJumpRelay: true, hasShipyard: false, accessMode: 'PUBLIC', tollCredits: 40, shield: 1, maxShield: 1 });
    const mine = station('mine', 'me');
    const wire = {
      ...base, knownStars: undefined, clusters: undefined, chartedSystemIds: [...base.chartedSystemIds], structures: [mine],
      player: { ...base.player, dockedStationId: 'npc-relay-x' },
      multiplayer: { playerId: 'me', peers: [], sharedStructures: [mine, station('npc-relay-x', 'npc:relay')] },
    };
    worker.say({ type: 'message', text: JSON.stringify({ v: 1, type: 'welcome', payload: { snapshot: wire } }) });
    const snap = solo.getSnapshot();
    expect(snap.multiplayer).toBeUndefined();
    expect(localStructures(snap).map((s) => s.id)).toEqual(['mine', 'npc-relay-x']);
    expect(selectInSystem(snap, null)).toMatchObject({ kind: 'docked', title: 'Docked at npc-relay-x' });
    expect(solo.getSnapshot().gameStations).toBe(snap.gameStations);
    // Without them the map showed no toll, and the rules then refused the jump across the gulf.
    expect(getRelayToll({ ...snap, gameStations: [{ ...snap.gameStations![0], systemId: 'cluster-vela-0', ownerCallsign: 'Relay Authority' }] }, 'core-0', 'cluster-vela-0')).toEqual({ credits: 40, owners: ['Relay Authority'] });
  });

  it('waits for the worker, and plays at most a quarter of a second to catch up', () => {
    const { worker, solo, welcome } = start();
    welcome();
    worker.take();
    solo.step(0.02);
    for (let i = 0; i < 50; i++) solo.step(0.02);
    expect(worker.take()).toEqual([{ type: 'tick', sec: 0.02 }]);
    worker.say({ type: 'ticked' });
    solo.step(0.02);
    expect(worker.take()).toEqual([{ type: 'tick', sec: 0.25 }]);
  });

  it('pauses and speeds up without the rules knowing, and still sends commands while paused', () => {
    const { worker, solo, welcome } = start();
    welcome();
    worker.take();
    solo.dispatch({ type: 'SET_TIME_SCALE', scale: 2 });
    solo.step(0.02);
    expect(worker.take()).toEqual([{ type: 'tick', sec: 0.04 }]);
    worker.say({ type: 'ticked' });
    solo.dispatch({ type: 'TOGGLE_PAUSE' });
    solo.step(0.02);
    expect(worker.take()).toEqual([]);
    expect(solo.getSnapshot()).toMatchObject({ paused: true, timeScale: 2 });
    solo.dispatch({ type: 'STOP' });
    expect(worker.take()).toHaveLength(1);
  });

  it('saves when left, and says so when the game cannot run', () => {
    const { worker, solo, welcome } = start();
    welcome();
    worker.take();
    solo.save();
    solo.disconnect();
    solo.disconnect();
    expect(worker.take()).toEqual([{ type: 'save' }, { type: 'close' }]);

    const broken = start();
    let message = '';
    let unreadable = false;
    broken.solo.onFailed = (m, u) => ([message, unreadable] = [m, u]);
    broken.worker.say({ type: 'failed', message: 'no luck', unreadable: true });
    expect(unreadable).toBe(true);
    expect(message).toBe('no luck');
    expect(broken.worker.ended).toBe(true);
    expect(broken.solo.connectionState).toBe('disconnected');
  });

  it('still says so when the last save fails, and leaves without saving for a new game', () => {
    const { worker, solo, welcome } = start();
    const heard: string[] = [];
    solo.onError = (msg) => heard.push(msg);
    welcome();
    worker.take();
    solo.leave();
    solo.disconnect();
    expect(worker.take()).toEqual([{ type: 'leave' }]);
    worker.say({ type: 'warning', message: 'full' });
    expect(heard).toEqual(['full']);
  });
});
