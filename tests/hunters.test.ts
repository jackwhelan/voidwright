import { describe, expect, it } from 'vitest';
import { hunterBar, hunterLine, huntersJobsHtml, huntersMenuHtml, huntersPageHtml } from '../src/client-view/hunters-ui';
import { selectInSystem } from '../src/client-view/selection';
import { HUNTER_LOOKS } from '../src/client-view/art/hunter-hulls';
import { radiusOf } from '../src/sim-core/drones';
import { HUNTERS } from '../src/sim-core/hunters';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { DroneEntity, HunterView, HuntView, SimStateSnapshot } from '../src/sim-core/types';

const hunter = (h: Partial<HunterView> = {}): HunterView => ({ id: 'hunter-1', name: 'Glass <b>Widow', look: '', hazard: 1, state: 'roams', aroundId: 'core-1', traces: 0, habits: [], x: 900, y: 0, hull: 1, part: 0, ...h });
const game = (hunt?: Partial<HuntView>): SimStateSnapshot => {
  const snap = newGameSnapshot(42077);
  snap.player.dockedStationId = null;
  return { ...snap, hunt: hunt && { seen: true, hunters: [], trophies: [], ...hunt } };
};
const page = (h: Partial<HunterView>, trophies: HuntView['trophies'] = []) => huntersPageHtml(game({ hunters: [hunter(h)], trophies }), 'hunter-1');

describe('named hunters', () => {
  it('are not there for who has not heard of them, or on an older server', () => {
    for (const snap of [game(), game({})]) {
      expect(huntersJobsHtml(snap) + huntersMenuHtml(snap)).toBe('');
      expect(hunterBar(snap)).toBeNull();
      expect(huntersPageHtml(snap, null)).toContain('Nobody has told you');
    }
  });

  it('show only what the pilot knows', () => {
    const none = page({});
    expect(none).not.toContain('<b>Widow');
    expect(none).toContain('0 of 3 traces');
    expect(none).toContain('search their wrecks');
    expect(none).toContain('Show region on map');
    expect(none).not.toContain('vw-ico-hunter_');

    const [look, habit, other, weak] = [HUNTERS.looks[0], HUNTERS.habits[0], HUNTERS.habits[1], HUNTERS.weaknesses[0]];
    const some = page({ traces: 1, look: look.id, habits: [habit.id] });
    expect(some).toContain(look.what);
    expect(some).toContain(habit.text);
    expect(some).toContain('Another habit');
    expect(some).not.toContain(weak.text);

    const all = page({ traces: 3, look: look.id, habits: [habit.id, other.id], weakness: weak.id, systemId: 'core-2' });
    expect(all).toContain(weak.text);
    expect(all).toContain('data-hunt-map="core-2"');
    expect(all).not.toContain('search one more');
  });

  it('keep the scar, and who gave it', () => {
    const scarred = { state: 'lair' as const, look: 'widow', fought: true, scarBy: ['<i>Ada', 'Bo'], systemId: 'core-2' };
    const online = { ...game({ hunters: [hunter(scarred)] }), multiplayer: { callsign: 'Bo' } } as SimStateSnapshot;
    const html = huntersPageHtml(online, 'hunter-1');
    expect(page({ ...scarred, scarBy: ['Pilot'] })).toContain('from you.');
    expect(html).toContain('hunter_widow_scar');
    expect(html).toContain('&lt;i&gt;Ada, you');
    expect(html).toContain('Finish it in its lair');
    expect(html).not.toContain('traces"');
  });

  it('say when the next comes, and show trophies', () => {
    const html = page({ state: 'gone', look: 'widow', backSec: 3 * 86400 }, [{ name: 'Bad Penny', look: 'bell', hazard: 3, ship: 'aegis', atMs: 0 }]);
    expect(html).toContain('Another comes in 3 days');
    expect(html).toContain('Bad Penny');
    expect(html).toContain('hunter_bell_scar');
    expect(html).not.toContain('data-hunt-map');
  });

  it('warn a ship that is not made for the place', () => {
    expect(page({ hazard: 4 })).toContain('Hazard 4 there');
  });

  it('have a line in the bar while one is here', () => {
    const fight = hunterBar(game({ hunters: [hunter({ fights: true, hull: 0.5, part: 0.4 })] }));
    expect(fight).toMatchObject({ danger: true, to: null });
    expect(fight!.text).toContain('50% hull, runs');
    expect(fight!.text).toContain('done 40%');
    const snap = game({ hunters: [hunter({ state: 'lair' })] });
    snap.hunt!.hunters[0].systemId = snap.currentSystemId;
    Object.assign(snap.hunt!.hunters[0], { x: snap.player.x + 3000, y: snap.player.y });
    expect(hunterBar(snap)).toMatchObject({ danger: false, to: { id: 'hunter-1' } });
    expect(hunterLine(snap, snap.hunt!.hunters[0])).toContain('Hides in');
  });

  it('are large, and can be looked at in a fight', () => {
    const drone = { id: 'd', name: 'Bad Penny', variant: 'scout', x: 0, y: 0, hull: 9, maxHull: 9, shield: 0, maxShield: 0, dps: 30, weaponRange: 300, hunter: { look: 'widow' } } as DroneEntity;
    expect(radiusOf(drone)).toBe(HUNTERS.radius);
    const snap = game({ hunters: [hunter({ name: 'Bad Penny', fights: true, look: 'widow', habits: [HUNTERS.habits[0].id] })] });
    snap.activeSystem.drones = [drone];
    const seen = selectInSystem(snap, 'd');
    expect(seen).toMatchObject({ type: 'Hive hunter', title: 'Bad Penny' });
    expect(seen!.note).toContain(HUNTERS.habits[0].text);
  });

  it('have a picture for every look', () => {
    expect([...HUNTER_LOOKS].sort()).toEqual(HUNTERS.looks.map((l) => l.id).sort());
  });
});
