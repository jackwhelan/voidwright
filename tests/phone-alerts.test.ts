import { describe, expect, it } from 'vitest';
import { type AlertChoice, planAlerts, tryAlerts } from '../src/client-view/phone-alerts';
import type { AheadNote } from '../src/sim-core/types';

const ALL: AlertChoice = { colony: true, raid: true, done: true, quiet: true, asked: true };
/** In the time zone of whoever runs this, as on a phone. */
const day = (d: number, hour: number, min = 0) => new Date(2027, 0, d, hour, min).getTime();
const NOON = day(4, 12);
const note = (kind: AheadNote['kind'], at: number, over: Partial<AheadNote> = {}): AheadNote => ({ kind, inSec: (at - NOON) / 1000, title: `${kind} title`, text: `${kind} text.`, ...over });
const raid = (arrives: number) => note('raid', arrives - 2 * 3_600_000, { bySec: (arrives - NOON) / 1000, text: 'Drones come by {time}.' });
const plan = (notes: AheadNote[], choice: Partial<AlertChoice> = {}, now = NOON) => planAlerts(notes, now, { ...ALL, ...choice }, false);

describe('notifications on the phone', () => {
  it('leaves out what the player turned off', () => {
    const notes = [note('colony', day(5, 12)), raid(day(6, 12)), note('done', day(7, 12))];
    expect(plan(notes).map((a) => a.kind)).toEqual(['colony', 'raid', 'done']);
    expect(plan(notes, { raid: false, done: false }).map((a) => a.kind)).toEqual(['colony']);
  });

  it('keeps quiet at night, unless the player wants otherwise', () => {
    for (const at of [day(5, 23), day(6, 3), day(6, 7, 59)]) {
      expect(plan([note('colony', at)])[0].at).toBe(day(6, 8));
      expect(plan([note('colony', at)], { quiet: false })[0].at).toBe(at);
    }
    expect(plan([note('colony', day(6, 8))])[0].at).toBe(day(6, 8));
  });

  it('tells of a raid at night the evening before, or in the morning if there is time', () => {
    expect(plan([raid(day(6, 3))])[0].at).toBe(day(5, 21, 30));
    expect(plan([raid(day(6, 3))])[0].text).toMatch(/on Wednesday/);
    expect(plan([raid(day(6, 9))])[0].at).toBe(day(6, 8));
    expect(plan([raid(day(6, 15))])[0].text).not.toMatch(/time|day/);
    // Who leaves at 23:00 with a raid at 3:00 cannot be told without waking them.
    const late = day(5, 23);
    expect(planAlerts([{ ...raid(day(6, 3)), inSec: 2 * 3600, bySec: 4 * 3600 }], late, ALL, false)).toEqual([]);
  });

  it('puts work that is finished within an hour into one message', () => {
    const out = plan([note('done', day(5, 12), { title: 'A is done' }), note('done', day(5, 12, 50), { title: 'B is done' }), note('done', day(5, 14), { title: 'C is done' })]);
    expect(out.map((a) => [a.at, a.title])).toEqual([[day(5, 12, 50), 'Your work is finished'], [day(5, 14), 'C is done']]);
    expect(out[0].text).toBe('A is done. B is done.');
  });

  it('says that it may be wrong only to who can play elsewhere', () => {
    const [a] = planAlerts([note('colony', day(5, 12))], NOON, ALL, true);
    expect(a.text).toContain('another device');
    expect(plan([note('colony', day(5, 12))])[0].text).toBe('colony text.');
  });

  it('can show everything at once for a trial', () => {
    const out = tryAlerts([note('colony', day(20, 3)), raid(day(9, 3))], NOON, false);
    expect(out.map((a) => a.at - NOON)).toEqual([5000, 13_000]);
  });
});
