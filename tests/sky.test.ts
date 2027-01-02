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
  id: 'x-1', kind: 'nova', name: 'Vela', phase: 'swell', systemId: 'core-0', path: ['core-0'], stop: 0, inward: false, nextSec: 3 * 86400, endsSec: 3 * 86400, x: 900, y: 0, done: 0, need: 0,
  part: 0, half: false, paid: false, pilots: 0, seen: true, people: 10, saved: 0, measured: 0, helped: 0, probes: [], probing: 0, ...e,
});
const game = (sky?: Partial<SkyView>): SimStateSnapshot => {
  const snap = newGameSnapshot(42077);
  snap.player.dockedStationId = null;
  return { ...snap, sky: sky && { event: null, changes: [], atRisk: [], chronicle: [], ...sky } };
};
const risk = { starId: 'core-3', cause: 'star' as const, inSec: 3 * 86400, id: 'op-1', cost: 250, shielded: false, name: 'Tern I', systemId: 'core-1', ly: 9, kind: 'colony' as const };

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

  it('say how safe a comet is, and what each half of the work earns', () => {
    const star = game().knownStars.find((s) => s.hazardLevel === 3)!.id;
    const comet = { kind: 'comet' as const, phase: 'shell' as const, path: [star, 'core-1', 'core-2', 'core-3', 'core-4'], systemId: star, need: 45, inward: true } satisfies Partial<SkyEvent>;
    const html = skyPageHtml(game({ event: event(comet) }));
    expect(html).toContain('Deep space, hazard 3');
    expect(html).toContain('Safe space');
    expect(html).toContain('1,500 cr and 20 Precursor Data');
    expect(html).toContain('1,500 cr and 1 Neutronium more');
    expect(html).toContain('Drive off the Hive');
    expect(skyPageHtml(game({ event: event({ ...comet, stop: 1, systemId: 'core-1' }) }))).toContain('1,500 cr, 1 Chronite and 20 Precursor Data');
  });

  it('warn about places that a burst would reach, until they are shielded', () => {
    const snap = game({ event: event({ systemId: 'core-3' }), atRisk: [risk] });
    expect(skyBar(snap)).toMatchObject({ action: 'Shield', step: { do: 'page' } });
    snap.player.credits = 1000;
    const two = game({ event: event({ systemId: 'core-3' }), atRisk: [risk, { ...risk, id: 'op-2', cost: 900 }] });
    two.player.credits = 1000;
    expect(skyPageHtml(snap)).toMatch(/data-ids="op-1" data-cost="250" >Shield it, 250 cr/);
    expect(skyPageHtml(two)).toMatch(/data-ids="op-1 op-2" data-cost="1150" disabled>Shield all, 1,150 cr/);
    expect(getNeeds(snap)[0]).toMatchObject({ id: 'star', button: 'Shield' });
    const safe = game({ event: event({ systemId: 'core-3' }), atRisk: [{ ...risk, shielded: true }] });
    expect(skyBar(safe)).toBeNull();
    expect(skyPageHtml(safe)).not.toContain('data-sky="shield"');
    expect(getNeeds(safe).some((n) => n.id === 'star')).toBe(false);
  });

  it('warn of a star that is born again, also while another event goes on', () => {
    const born = { ...risk, starId: 'core-5', cause: 'black_hole' as const, inSec: 6 * 86400 };
    const quiet = game({ atRisk: [born] });
    quiet.player.credits = 1000;
    expect(skyBar(quiet)?.text).toBe('A star is born in 6 days, near Tern I.');
    expect(skyPageHtml(quiet)).toMatch(/black hole at .* becomes a star[^]*data-star="core-5" data-ids="op-1" data-cost="250" >Shield it/);
    const both = game({ event: event({ systemId: 'core-3' }), atRisk: [risk, born] });
    expect(getNeeds(both).filter((n) => n.button === 'Shield').map((n) => n.title)).toEqual(['A star bursts in 3 days', 'A star is born in 6 days']);
    expect(skyPageHtml(both).match(/data-testid="sky-risk"/g)).toHaveLength(2);
  });

  it('say to leave in the last minute, whatever else there is', () => {
    expect(skyBar(game({ event: event({ nextSec: 40 }), atRisk: [risk] }))).toMatchObject({ danger: true, text: 'The star bursts in 40 s. Jump away!' });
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

  it('say how long a nebula or black hole has, and what it was', () => {
    const left = { systemId: 'core-3', name: 'Vela Veil', radiusLY: 25, atMs: 1 };
    const soon = game({ changes: [{ ...left, kind: 'nebula', untilMs: Date.now() + 5.5 * 86400000 }] });
    expect(skyPageHtml(soon)).toContain('Gathers into a star in 5 days');
    expect(skyNote(soon, 'core-3')?.text).toContain('5 days');
    const late = game({ changes: [{ ...left, kind: 'black_hole', untilMs: Date.now() + 150 * 86400000 }] });
    expect(skyPageHtml(late)).toContain('in about 5 months');
    expect(skyNote(late, 'core-3')).toBeNull();
    const again = game({ changes: [{ ...left, kind: 'new_star', was: 'nebula' }], chronicle: [{ atMs: 1, kind: 'nova', name: 'Vela Veil', systemId: 'core-3', end: 'gathered', pilots: 0 }] });
    expect(landmarksIn(again).nebulae.length).toBe(landmarksIn(game({})).nebulae.length);
    expect(skyNote(again, 'core-3')?.label).toBe('A star again');
    expect(skyPageHtml(again)).toContain('Gathered into a star');
  });

  it('give times in words', () => {
    expect([3 * 86400, 7200, 600, 30].map(longTime)).toEqual(['3 days', '2 hours', '10 min', '30s']);
  });
});
