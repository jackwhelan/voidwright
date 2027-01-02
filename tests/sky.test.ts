import { describe, expect, it } from 'vitest';
import { getNeeds } from '../src/client-view/empire-home';
import { longTime, skyBar, skyJobsHtml, skyMenuHtml, skyNote, skyPageHtml } from '../src/client-view/sky-ui';
import { starList } from '../src/sim-core/galaxy';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { landmarksIn } from '../src/sim-core/queries';
import { nextRing, ringAt, SKY } from '../src/sim-core/sky';
import type { SimStateSnapshot, SkyEvent, SkyView } from '../src/sim-core/types';
import { systemScale } from '../src/sim-core/universe';

const event = (e: Partial<SkyEvent>): SkyEvent => ({
  id: 'x-1', kind: 'nova', name: 'Vela', phase: 'swell', systemId: 'core-0', path: ['core-0'], stop: 0, nextSec: 3 * 86400, endsSec: 3 * 86400, x: 900, y: 0, done: 0, need: 0,
  part: 0, paid: false, pilots: 0, seen: true, people: 10, saved: 0, measured: 0, helped: 0, probes: [], probing: 0, atRisk: [], shielded: false, ...e,
});
const game = (sky?: Partial<SkyView>): SimStateSnapshot => {
  const snap = newGameSnapshot(42077);
  snap.player.dockedStationId = null;
  return { ...snap, sky: sky && { event: null, changes: [], chronicle: [], ...sky } };
};
const risk = { name: 'Tern I', systemId: 'core-1', ly: 9, kind: 'colony' as const };

describe('comets and supernovas', () => {
  it('say nothing while nothing happens, or on an older server', () => {
    for (const snap of [game(), game({})]) {
      expect(skyJobsHtml(snap) + skyMenuHtml(snap)).toBe('');
      expect(skyBar(snap)).toBeNull();
      expect(skyPageHtml(snap)).toContain('All is quiet');
    }
  });

  it('show a comet, its stops and their hearts', () => {
    const snap = game({ event: event({ kind: 'comet', name: 'Old <b>Anna', phase: 'shell', path: ['core-0', 'core-1', 'core-2'], done: 0.4, need: 45 }) });
    const html = skyPageHtml(snap);
    expect(html).toContain('40% cracked');
    expect(html).toContain('2 Voidglass');
    expect(html).not.toContain('<b>Anna');
    expect(skyJobsHtml(snap)).toContain('Comet Old');
    expect(skyBar(snap)).toMatchObject({ action: 'Fly there' });
  });

  it('warn about places that a burst would reach, until they are shielded', () => {
    const snap = game({ event: event({ systemId: 'core-3', atRisk: [risk] }) });
    expect(skyBar(snap)).toMatchObject({ action: 'Shield', step: { do: 'page' } });
    expect(skyPageHtml(snap)).toContain('data-sky="shield"');
    expect(getNeeds(snap)[0]).toMatchObject({ id: 'star', button: 'Shield' });
    const safe = game({ event: event({ systemId: 'core-3', atRisk: [risk], shielded: true }) });
    expect(skyBar(safe)).toBeNull();
    expect(skyPageHtml(safe)).not.toContain('data-sky="shield"');
    expect(getNeeds(safe).some((n) => n.id === 'star')).toBe(false);
  });

  it('say to leave in the last minute, whatever else there is', () => {
    expect(skyBar(game({ event: event({ nextSec: 40, atRisk: [risk] }) }))).toMatchObject({ danger: true, text: 'The star bursts in 40 s. Jump away!' });
  });

  it('lead from ring to ring with one button', () => {
    const snap = game({ event: event({ probes: [0] }) });
    const { star } = snap.activeSystem;
    const next = nextRing(snap, snap.sky!.event!)!;
    expect(next.ring).toBe(1);
    expect(ringAt(star, next.x, next.y)).toBe(1);
    Object.assign(snap.player, { x: next.x, y: next.y });
    expect(skyBar(snap)).toMatchObject({ action: 'Set out probe' });
    expect(ringAt(star, SKY.nova.rings[0].to * systemScale(star) + 5, 0)).toBe(-1);
    expect(nextRing(snap, event({ probes: [0, 1, 2] }))).toBeNull();
  });

  it('change the map for good', () => {
    const before = landmarksIn(game({}));
    const wild = starList({ stars: new Map(game({}).knownStars.map((s) => [s.id, s])), clusters: [] } as never).filter((s) => s.security === 'DEEP_VOID' && !before.sites.has(s.id));
    const [hole, nebula] = [wild[3], wild[200]];
    const snap = game({ changes: [{ systemId: hole.id, kind: 'black_hole', name: 'A', atMs: 1 }, { systemId: nebula.id, kind: 'nebula', name: 'B', radiusLY: 25, atMs: 1 }, { systemId: hole.id, kind: 'ice', name: 'C', atMs: 1 }] });
    const after = landmarksIn(snap);
    expect(after.sites.get(hole.id)).toBe('black_hole');
    expect(after.nebulae.length).toBe(before.nebulae.length + 1);
    expect(after.clouded.has(nebula.id)).toBe(true);
    expect(landmarksIn(snap)).toBe(after); // worked out once
    expect(landmarksIn(game({})).sites.get(hole.id)).toBeUndefined();
    expect(skyNote(snap, hole.id)?.label).toBe('Comet ice');
  });

  it('give times in words', () => {
    expect([3 * 86400, 7200, 600, 30].map(longTime)).toEqual(['3 days', '2 hours', '10 min', '30s']);
  });
});
