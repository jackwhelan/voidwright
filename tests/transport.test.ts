import { readFileSync } from 'node:fs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { escapeHtml } from '../src/client-view/empire-ui';
import { isNewerBuild } from '../src/client-view/native';
import {
  authenticateServer,
  computeReconnectBackoffMs,
  accountRequest,
  deleteAccount,
  exportAddress,
  guestTokenKey,
  hideBlockedNames,
  renameSession,
  hydrateWireSnapshot,
  relayLinksOf,
  interpolatePeers,
  lerpAngle,
  loadSession,
  MenuTransport,
  normalizeAngle,
  RemoteWsTransport,
  saveSession,
  SnapshotMirror,
  type WireDelta,
} from '../src/client-view/transport';
import type { RemotePeerState, SimStateSnapshot } from '../src/sim-core/types';

describe('SimTransport & multiplayer helpers', () => {
  it('MenuTransport holds a still picture of Cradle Prime behind the menu', () => {
    const tr = new MenuTransport(42077);
    expect([tr.mode, tr.connectionState, tr.rttMs]).toEqual(['solo', 'local', null]);
    const before = structuredClone(tr.getSnapshot());
    tr.step();
    tr.dispatch();
    expect(tr.getSnapshot()).toEqual(before);
    expect(before.activeSystem.star.id).toBe('core-0');
  });

  it('pairs up relays that both reach each other', () => {
    const stars = [['a', 0], ['b', 6], ['c', 14], ['d', 15]].map(([id, x]) => ({ id, x, y: 0 })) as never;
    // a reaches any distance, b and c reach 8, and d only 5.
    const links = relayLinksOf({ a: 0, b: 8, c: 8, d: 5, elsewhere: 0 }, stars);
    expect(links).toEqual([
      { fromSystemId: 'a', toSystemId: 'b', distanceLY: 6 },
      { fromSystemId: 'b', toSystemId: 'c', distanceLY: 8 },
      { fromSystemId: 'c', toSystemId: 'd', distanceLY: 1 },
    ]);
  });

  it('hydrateWireSnapshot converts chartedSystemIds array into Set and fills omitted static catalogs', () => {
    const tr = new MenuTransport(42077);
    const snap = tr.getSnapshot();
    const wire = {
      ...snap,
      knownStars: undefined,
      clusters: undefined,
      chartedSystemIds: Array.from(snap.chartedSystemIds),
    };
    const hydrated = hydrateWireSnapshot(
      wire as unknown as Record<string, unknown>,
      snap.knownStars,
      snap.clusters,
    );
    expect(hydrated.chartedSystemIds instanceof Set).toBe(true);
    expect(hydrated.chartedSystemIds.has('core-0')).toBe(true);
    expect(hydrated.knownStars.length).toBe(snap.knownStars.length);
    expect(hydrated.clusters.length).toBe(snap.clusters.length);
  });

  it('lerpAngle wraps cleanly along the shortest arc across +/-PI', () => {
    const from = Math.PI - 0.1;
    const to = -Math.PI + 0.1;
    const mid = lerpAngle(from, to, 0.5);
    expect(Math.abs(normalizeAngle(mid - Math.PI))).toBeLessThan(0.05);
  });

  it('interpolatePeers blends short moves, dead-reckons with velocity when dt > 0, and snaps large teleports', () => {
    const displayed = new Map<string, RemotePeerState>();
    const p1: RemotePeerState = {
      playerId: 'p1',
      callsign: 'Vega',
      hullId: 'vesper',
      x: 100,
      y: 100,
      vx: 0,
      vy: 0,
      angle: 0,
      shield: 95,
      maxShield: 95,
      hull: 120,
      maxHull: 120,
      dockedStationId: null,
    };
    interpolatePeers(displayed, [p1], 0.5);
    expect(displayed.get('p1')?.x).toBe(100);

    interpolatePeers(displayed, [{ ...p1, x: 140, y: 120 }], 0.5);
    expect(displayed.get('p1')?.x).toBeCloseTo(120, 5);
    expect(displayed.get('p1')?.y).toBeCloseTo(110, 5);

    // Dead-reckoning with velocity when dt > 0 advances past target x
    const beforeDr = displayed.get('p1')!.x;
    interpolatePeers(displayed, [{ ...p1, x: 140, y: 120, vx: 200, vy: 0 }], 0.5, 0.05, 0.1);
    expect(displayed.get('p1')!.x).toBeGreaterThan(beforeDr);

    // Hull/callsign/faction upgrades sync immediately on tracked peers (< 250u)
    interpolatePeers(
      displayed,
      [{ ...p1, x: 142, y: 120, hullId: 'kestrel', callsign: 'VegaPrime', factionId: 'fac-1', maxHull: 210, hull: 210 }],
      0.5,
    );
    expect(displayed.get('p1')?.hullId).toBe('kestrel');
    expect(displayed.get('p1')?.callsign).toBe('VegaPrime');
    expect(displayed.get('p1')?.factionId).toBe('fac-1');
    expect(displayed.get('p1')?.maxHull).toBe(210);

    // Dock/undock transition snaps cleanly with new hullId
    interpolatePeers(
      displayed,
      [{ ...p1, x: 20, y: 0, hullId: 'aegis', maxHull: 340, hull: 340, dockedStationId: 'station-cradle-exchange' }],
      0.2,
    );
    expect(displayed.get('p1')?.hullId).toBe('aegis');
    expect(displayed.get('p1')?.x).toBe(20);

    // Teleport > 250u snaps immediately
    interpolatePeers(displayed, [{ ...p1, x: 600, y: 120 }], 0.2);
    expect(displayed.get('p1')?.x).toBe(600);

    // Disappearing peers pruned
    interpolatePeers(displayed, [], 0.5);
    expect(displayed.size).toBe(0);
  });

  it('SnapshotMirror keeps a snapshot up to date from changes', () => {
    const orbit = { id: 'pl', orbitAngle: 1, orbitSpeed: 0.5 };
    const info = (playerId: string) => ({ playerId, callsign: playerId, hullId: 'vesper', maxHull: 120 }) as RemotePeerState;
    const m = new SnapshotMirror({ simTime: 5, knownStars: ['kept'], player: { x: 0 } });
    const frame = (d: Partial<WireDelta>): WireDelta => ({ simTime: 10, full: false, sys: { set: {}, peers: {}, drones: {}, shots: {} }, own: {}, ...d });

    const first = m.apply(
      frame({
        full: true,
        sys: {
          set: { 'activeSystem.planets': [orbit], 'multiplayer.onlineCount': 2 },
          peers: { join: [[[1, 0, 0, 0, 0, 0, 95, 120], info('me')], [[2, 100, 50, 20, -10, 0, 95, 120], info('other')]] },
          drones: { set: [{ id: 'd', x: 3, hull: 9, beam: { angle: 1, secLeft: 1 } }] },
          shots: { set: [{ id: 's', x: 0, y: 0, vx: 10, vy: 0, life: 9, damage: 1, fromPlayer: false, color: '#fff' }] },
        },
        own: { 'player.x': 7, 'player.credits': 120, 'multiplayer.playerId': 'me', scanPulse: null },
      }),
    ) as unknown as SimStateSnapshot;
    expect(first.knownStars).toEqual(['kept']);
    expect(first.player.credits).toBe(120);
    expect(first.multiplayer!.peers.map((p) => p.playerId)).toEqual(['other']);

    // Nothing about the other ship or the planet: both move on by themselves.
    const second = m.apply(frame({ simTime: 12, own: { 'player.x': 9 } })) as unknown as SimStateSnapshot;
    expect(second.player.x).toBe(9);
    expect(second.player.credits).toBe(120);
    expect(second.multiplayer!.peers[0]).toMatchObject({ x: 140, y: 30, callsign: 'other' });
    expect(second.activeSystem.planets[0].orbitAngle).toBe(2);
    expect(second.activeSystem.projectiles[0]).toMatchObject({ x: 20, life: 7 });
    expect(first.player.x).toBe(7);

    const third = m.apply(frame({ simTime: 13, sys: { set: {}, drones: {}, shots: {}, peers: { move: [[2, 0, 0, 0, 0, 1, 60, 80]] } } })) as unknown as SimStateSnapshot;
    expect(third.multiplayer!.peers[0]).toMatchObject({ x: 0, vx: 0, shield: 60, hull: 80 });
    const last = m.apply(frame({ simTime: 14, sys: { set: {}, shots: { gone: ['s'] }, drones: { set: [{ id: 'd', hull: 5, beam: null }] } as never, peers: { gone: [2] } } })) as unknown as SimStateSnapshot;
    expect(last.multiplayer!.peers).toEqual([]);
    expect(last.activeSystem.projectiles).toEqual([]);
    expect(last.activeSystem.drones).toEqual([{ id: 'd', x: 3, hull: 5 }]);
  });

  it('computeReconnectBackoffMs grows exponentially and caps at 15s', () => {
    expect(computeReconnectBackoffMs(0)).toBe(1000);
    expect(computeReconnectBackoffMs(1)).toBeGreaterThan(1000);
    expect(computeReconnectBackoffMs(20)).toBe(15_000);
  });

  it('escapeHtml neutralizes HTML/XSS payloads', () => {
    const payload = `<img src=x onerror="alert('xss')">&`;
    const escaped = escapeHtml(payload);
    expect(escaped).not.toContain('<img');
    expect(escaped).not.toContain('"');
    expect(escaped).toBe('&lt;img src=x onerror=&quot;alert(&#39;xss&#39;)&quot;&gt;&amp;');
  });

  it('says when the server is down, whatever answers for it', async () => {
    vi.stubGlobal('fetch', async () => new Response('', { status: 502 }));
    try {
      await expect(authenticateServer('wss://a.example/ws', 'register', 'Nav', 'secret1')).rejects.toThrow('server down');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('sends the saved guest token to resume or upgrade a guest, never to log in, and scopes it per server and callsign', async () => {
    const fetchMock = vi.fn(async (_url: string, _init: RequestInit) =>
      new Response(JSON.stringify({ playerId: 'p1', callsign: 'Nav', token: 'new' }), { status: 201 }),
    );
    vi.stubGlobal('fetch', fetchMock);
    try {
      await authenticateServer('wss://a.example/ws', 'guest', 'Nav', undefined, 'saved');
      await authenticateServer('wss://a.example/ws', 'guest', 'Nav');
      await authenticateServer('wss://a.example/ws', 'register', 'Nav', 'secret1', 'saved');
      await authenticateServer('wss://a.example/ws', 'login', 'Nav', 'secret1', 'saved');
    } finally {
      vi.unstubAllGlobals();
    }
    const auth = fetchMock.mock.calls.map(([, init]) => new Headers(init.headers).get('Authorization'));
    expect(auth).toEqual(['Bearer saved', null, 'Bearer saved', null]);
    expect(guestTokenKey('wss://a.example/ws', 'Nav')).toBe(guestTokenKey('wss://a.example/ws', 'nav'));
    expect(guestTokenKey('wss://a.example/ws', 'Nav')).not.toBe(guestTokenKey('wss://b.example/ws', 'Nav'));
  });

  it('hides the names that blocked pilots chose', () => {
    const theirs = { id: 'x', ownerId: 'rude', owner: 'Rude', ownerCallsign: 'Rude', name: 'Rude base', issuerId: 'rude', issuerCallsign: 'Rude', title: 'Rude job', kind: 'haul', playerId: 'rude', callsign: 'Rude' };
    const mine = Object.fromEntries(Object.entries(theirs).map(([k, v]) => [k, v.replace(/rude/i, 'nice')]));
    const list = [theirs, mine] as never[];
    const snap = { multiplayer: { blocked: [{ playerId: 'rude', callsign: 'Rude' }], chat: [], peers: list, sharedStructures: list, contracts: list }, offers: { ferrite: { buy: list, sell: [] } } };
    const all = hideBlockedNames(snap as never);
    const { blocked: _, ...seen } = all.multiplayer!;
    expect(seen.sharedStructures[0].name).toBe('Station');
    expect(seen.contracts[0].title).toBe('HAUL Contract');
    expect(seen.peers[0].callsign).toBe('Blocked pilot');
    expect(all.offers.ferrite!.buy!.map((o) => o.owner)).toEqual(['Blocked pilot', 'nice']);
    expect(seen.contracts[1]).toBe(mine);
  });

  describe('deleting an account', () => {
    const url = 'wss://a.example/ws';
    const kept = new Map<string, string>();
    beforeEach(() => {
      kept.clear();
      vi.stubGlobal('window', {
        localStorage: {
          getItem: (k: string) => kept.get(k) ?? null,
          setItem: (k: string, v: string) => void kept.set(k, v),
          removeItem: (k: string) => void kept.delete(k),
        },
      });
      kept.set(guestTokenKey(url, 'Nav'), 'tok');
      saveSession({ url, callsign: 'Nav', token: 'tok', guest: true });
    });
    afterEach(() => vi.unstubAllGlobals());

    const answer = (status: number, body: unknown) => {
      const fetch = vi.fn(async (_url: string, _init: RequestInit) => new Response(JSON.stringify(body), { status }));
      vi.stubGlobal('fetch', fetch);
      return fetch;
    };

    it('renames only the pilot it is about, not one that another tab signed in', () => {
      const mine = loadSession()!;
      kept.set(guestTokenKey(url, 'Other'), 'other');
      saveSession({ url, callsign: 'Other', token: 'other', guest: true });
      renameSession(mine, 'Pilot-1234');
      expect(loadSession()?.callsign).toBe('Other');
      expect(kept.get(guestTokenKey(url, 'Other'))).toBe('other');
      expect(kept.get(guestTokenKey(url, 'Pilot-1234'))).toBe('tok');
      saveSession(mine);
      expect(renameSession(mine, 'New', 'tok2')).toEqual(loadSession());
    });

    it('proves who a guest is, and forgets them once they are gone', async () => {
      const fetch = answer(200, { deleted: true });
      await deleteAccount(url, 'nav', '');
      expect(fetch.mock.calls[0][0]).toBe('https://a.example/api/auth/delete');
      expect(fetch.mock.calls[0][1].headers).toMatchObject({ Authorization: 'Bearer tok' });
      expect(loadSession()).toBeNull();
      expect(kept.size).toBe(0);
    });

    it('keeps the login when the server refuses, is down or is not reached', async () => {
      answer(401, { error: 'invalid credentials' });
      await expect(deleteAccount(url, 'Nav', 'x')).rejects.toThrow('Wrong callsign or password.');
      answer(502, {});
      await expect(deleteAccount(url, 'Nav', 'x')).rejects.toThrow('not running');
      vi.stubGlobal('fetch', async () => Promise.reject(new TypeError('offline')));
      await expect(deleteAccount(url, 'Nav', 'x')).rejects.toThrow('Nothing was deleted');
      expect(loadSession()?.callsign).toBe('Nav');
    });

    it('says what is wrong with a recovery code, or with an older server', async () => {
      const fetch = answer(401, { error: 'invalid credentials' });
      await expect(accountRequest(url, 'recover', {})).rejects.toThrow('Wrong callsign or recovery code.');
      expect(fetch.mock.calls[0][0]).toBe('https://a.example/api/auth/recover');
      answer(404, 'not found');
      await expect(accountRequest(url, 'recovery-code', {})).rejects.toThrow("can't do that yet");
      answer(200, { path: '/api/auth/export?ticket=x' });
      expect(await exportAddress(loadSession()!)).toBe('https://a.example/api/auth/export?ticket=x');
    });

    it('leaves another pilot on this device signed in', async () => {
      answer(200, { deleted: true });
      await deleteAccount(url, 'Other', 'secret1');
      expect(loadSession()?.callsign).toBe('Nav');
    });
  });

  describe('RemoteWsTransport connection', () => {
    class FakeSocket {
      static OPEN = 1;
      static all: FakeSocket[] = [];
      readyState = 1;
      onopen: (() => void) | null = null;
      onmessage: ((ev: { data: string }) => void) | null = null;
      onclose: ((ev: { code: number; reason?: string }) => void) | null = null;
      onerror: (() => void) | null = null;
      constructor(readonly url: string) {
        FakeSocket.all.push(this);
      }
      sent: string[] = [];
      send(data: string): void {
        this.sent.push(data);
      }
      close(): void {
        this.onclose?.({ code: 1005 });
      }
    }

    beforeEach(() => {
      FakeSocket.all = [];
      vi.useFakeTimers();
      vi.stubGlobal('WebSocket', FakeSocket);
      vi.stubGlobal('window', { setTimeout });
    });
    afterEach(() => {
      vi.useRealTimers();
      vi.unstubAllGlobals();
    });

    const open = (compress = false) => {
      const t = new RemoteWsTransport('wss://a.example/ws', 'tok', new MenuTransport(42077).getSnapshot(), compress);
      FakeSocket.all[0].onopen?.();
      return t;
    };

    it('asks for compression only when told to', () => {
      open();
      open(true);
      expect(FakeSocket.all.map((s) => s.url.includes('z=1'))).toEqual([false, true]);
    });

    it('stays offline while suspended, and reconnects at once on resume', () => {
      const t = open();
      t.suspend();
      vi.advanceTimersByTime(60_000);
      expect(FakeSocket.all).toHaveLength(1);
      expect(t.connectionState).toBe('disconnected');
      t.resume();
      expect(FakeSocket.all).toHaveLength(2);
      FakeSocket.all[1].onopen?.();
      expect(t.connectionState).toBe('connected');
      t.resume();
      expect(FakeSocket.all).toHaveLength(2);
    });

    it('ignores a planet that is no longer open', () => {
      const t = open();
      const ws = FakeSocket.all[0];
      const say = (type: string, payload: object) => ws.onmessage?.({ data: JSON.stringify({ v: 1, type, payload }) });
      t.dispatch({ type: 'VIEW_PLANET', planetId: 'a' });
      t.dispatch({ type: 'VIEW_PLANET', planetId: 'b' });
      const asked = ws.sent.length;
      say('surface', { planetId: 'b' });
      say('surface', { planetId: 'a' });
      say('surface_change', { planetId: 'a', rev: 1 });
      expect(t.getSnapshot().surface?.planetId).toBe('b');
      expect(ws.sent).toHaveLength(asked);
      t.disconnect();
    });

    it('ignores what a replaced connection still says', () => {
      const t = open();
      const old = FakeSocket.all[0];
      const failed = vi.fn();
      t.onError = failed;
      t.dispatch({ type: 'VIEW_PLANET', planetId: 'new' });
      t.suspend();
      t.resume();
      FakeSocket.all[1].onopen?.();
      const frame = (planetId: string) => ({ data: JSON.stringify({ v: 1, type: 'surface', payload: { planetId } }) });
      FakeSocket.all[1].onmessage?.(frame('new'));
      old.onmessage?.(frame('old'));
      old.onerror?.();
      expect(t.getSnapshot().surface?.planetId).toBe('new');
      expect(failed).not.toHaveBeenCalled();
      t.disconnect();
      FakeSocket.all[1].onopen?.();
      expect(t.connectionState).toBe('disconnected');
    });

    it('says that something was not sent, and gives a chat message back', () => {
      const t = open();
      const ws = FakeSocket.all[0];
      const said = vi.fn();
      const back = vi.fn();
      t.onError = said;
      t.onChatRefused = back;
      const chat = (text: string) => t.dispatch({ type: 'SEND_CHAT', channel: 'global', text });
      const refuse = (clientSeq: number) => ws.onmessage?.({ data: JSON.stringify({ v: 1, type: 'cmd_error', payload: { clientSeq, message: 'No.' } }) });
      const seq = () => JSON.parse(ws.sent.at(-1)!).payload.clientSeq as number;
      chat('a link');
      const about = seq();
      t.dispatch({ type: 'UNDOCK' });
      refuse(seq());
      expect(back).not.toHaveBeenCalled();
      refuse(about);
      expect(back).toHaveBeenLastCalledWith('a link');
      expect(said).toHaveBeenLastCalledWith('No.');

      t.suspend();
      said.mockClear();
      t.dispatch({ type: 'AIM', angle: 0, firing: true });
      expect(said).not.toHaveBeenCalled();
      t.dispatch({ type: 'UNDOCK' });
      chat('hello');
      expect(said).toHaveBeenCalledTimes(2);
      expect(back).toHaveBeenLastCalledWith('hello');
    });

    it('replaces a connection that has gone silent', () => {
      const t = open();
      vi.advanceTimersByTime(5000);
      t.step(0.05);
      expect(FakeSocket.all).toHaveLength(1);
      vi.advanceTimersByTime(2000);
      t.step(0.05);
      expect(FakeSocket.all).toHaveLength(2);
    });

    it('stops retrying when the server is full or needs a newer game', () => {
      const server = /ClientVersion = (\d+)/.exec(readFileSync('server/internal/net/server.go', 'utf8'))!; // both must say the same, or nobody gets in
      for (const [code, outdated] of [[4004, false], [4005, true]] as const) {
        FakeSocket.all = [];
        const t = open();
        const away = vi.fn();
        t.onTurnedAway = away;
        expect(FakeSocket.all[0].url).toContain(`&p=${server[1]}`);
        FakeSocket.all[0].onclose?.({ code, reason: 'Wait.' });
        vi.advanceTimersByTime(60_000);
        expect(away).toHaveBeenCalledWith('Wait.', outdated);
        expect(FakeSocket.all).toHaveLength(1);
      }
    });

    it('stops retrying when the server rejects the login', () => {
      const t = open();
      const rejected = vi.fn();
      t.onRejected = rejected;
      FakeSocket.all[0].onclose?.({ code: 4001 });
      vi.advanceTimersByTime(60_000);
      expect(rejected).toHaveBeenCalledOnce();
      expect(FakeSocket.all).toHaveLength(1);
    });
  });

  it('offers an app update only for a newer published build', () => {
    expect(isNewerBuild('android-12', 11)).toBe(true);
    expect(isNewerBuild('android-11', 11)).toBe(false);
    expect(isNewerBuild('v99', 11)).toBe(false);
    expect(isNewerBuild('android-12', 0)).toBe(false);
  });
});
