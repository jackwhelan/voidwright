/**
 * Replays what the real server sent (recorded by `TestRecordedMessages` in server/internal/sim) through the
 * client's own code, and compares what the client then has with what the server has.
 * After a change on purpose: `go test ./internal/sim -run TestRecordedMessages -update` in `server/`.
 */
import { describe, expect, it } from 'vitest';
import recorded from '../server/internal/sim/testdata/messages.json';
import { hydrateWireSnapshot, SnapshotMirror, type WireDelta } from '../src/client-view/transport';
import { applySurfaceChange, type SurfaceChange, type SurfaceView } from '../src/sim-core/expedition';

type Tree = Record<string, unknown>;

/** How far the client may be off where it works things out itself: ships and shots fly on, and the server rounds. */
const OFF: Record<string, number> = { x: 12, y: 12, vx: 12, vy: 12, orbitAngle: 1e-5, angle: 0.11, hull: 0.5, shield: 0.5, life: 0.1, damage: 0.1, fireCooldown: 0.1 };

/** Lists every place where two values differ. Lists of things with an ID may come in any order. */
function differences(at: string, got: unknown, want: unknown): string[] {
  const field = at.slice(at.lastIndexOf('.') + 1);
  if (typeof got === 'number' && typeof want === 'number') return Math.abs(got - want) <= (OFF[field] ?? 1e-9) ? [] : [`${at}: ${got}, want ${want}`];
  if (got && want && typeof got === 'object' && typeof want === 'object') {
    const byId = (v: unknown) =>
      Array.isArray(v) && v.length > 0 && v.every((x) => x?.id) ? Object.fromEntries(v.map((x) => [x.id, x])) : v;
    const [g, w] = [byId(got) as Tree, byId(want) as Tree];
    return [...new Set([...Object.keys(g), ...Object.keys(w)])].flatMap((k) => differences(`${at}.${k}`, g[k], w[k]));
  }
  // The server sends null for what there is none of any more, and leaves it out of a whole snapshot.
  return (got ?? null) === (want ?? null) ? [] : [`${at}: ${JSON.stringify(got)}, want ${JSON.stringify(want)}`];
}

const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v));

describe('real messages from the server', () => {
  it('leave the client with what the server has', () => {
    const mirror = new SnapshotMirror(copy(recorded.welcome) as Tree);
    for (const [i, step] of recorded.steps.entries()) {
      const tree = mirror.apply(copy(step.delta) as unknown as WireDelta);
      if ('want' in step) expect(differences('', copy(tree), step.want), `after ${step.after}, message ${i}`).toEqual([]);
    }
  });

  it('load as a whole snapshot, with everything the client works out', () => {
    const snap = hydrateWireSnapshot(copy(recorded.welcome) as Tree);
    expect(snap.knownStars.length).toBeGreaterThan(1000);
    expect(snap.clusters.length).toBeGreaterThan(0);
    expect(snap.chartedSystemIds.has('core-0')).toBe(true);
    expect(recorded.relayLinks.length).toBeGreaterThan(2);
    expect(differences('', snap.relayLinks, recorded.relayLinks)).toEqual([]);
  });

  it('show a planet, and notice a change that went missing', () => {
    let view: SurfaceView | null = null;
    const [whole, ...changes] = recorded.surfaces;
    expect(whole.type).toBe('surface');
    view = copy(whole.payload) as unknown as SurfaceView;
    for (const c of changes) {
      expect(c.type).toBe('surface_change');
      view = applySurfaceChange(view, copy(c.payload) as unknown as SurfaceChange);
      expect(differences('', view, c.want)).toEqual([]);
    }
    expect(changes.length).toBeGreaterThan(1);
    expect(applySurfaceChange(copy(whole.payload) as unknown as SurfaceView, copy(changes[1].payload) as unknown as SurfaceChange)).toBeNull();
  });
});
