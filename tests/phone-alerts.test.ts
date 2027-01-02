import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest';
import { type AlertChoice, PhoneAlerts, planAlerts, tryAlerts } from '../src/client-view/phone-alerts';
import type { AheadKind, AheadNote, MultiplayerCommand } from '../src/sim-core/types';
import recorded from '../server/internal/sim/testdata/phone_plans.json';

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
    expect(out.map((a) => [a.at, a.title])).toEqual([[day(5, 12, 50), 'News from your empire'], [day(5, 14), 'C is done']]);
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

describe('the plan of the server', () => {
  const zone = process.env.TZ;
  beforeAll(() => void (process.env.TZ = 'Europe/Dublin'));
  afterAll(() => {
    if (zone === undefined) delete process.env.TZ;
    else process.env.TZ = zone;
  });

  it('is the same as the one of the phone', () => {
    expect(recorded.plans.length).toBeGreaterThan(8);
    for (const p of recorded.plans) {
      const mine = planAlerts(recorded.ahead as AheadNote[], p.leftMs, { ...ALL, quiet: p.quiet, done: p.done }, false);
      // Clocks look different from phone to phone.
      const plain = (a: { kind: string; title: string; text: string }, at: number) => [a.kind as AheadKind, at, a.title, a.kind === 'raid' ? /on (\w+)/.exec(a.text)?.[1] : a.text];
      expect(mine.map((a) => plain(a, a.at))).toEqual(p.plan.slice(0, 30).map((a) => plain(a, a.atMs)));
    }
  });
});

const phone = vi.hoisted(() => ({ scheduled: [] as string[], pending: [] as { id: number; title: string }[], token: 0, listeners: new Map<string, (e: unknown) => void>(), removed: [] as string[] }));
vi.mock('@capacitor/local-notifications', () => ({
  LocalNotifications: {
    addListener: async () => {},
    createChannel: async () => {},
    checkPermissions: async () => ({ display: 'granted' }),
    schedule: async (o: { notifications: { id: number; title: string }[] }) => {
      phone.pending = [...phone.pending.filter((n) => !o.notifications.some((x) => x.id === n.id)), ...o.notifications];
      phone.scheduled = phone.pending.map((n) => n.title);
    },
    getPending: async () => ({ notifications: [...phone.pending] }),
    cancel: async (o: { notifications: { id: number }[] }) => {
      phone.pending = phone.pending.filter((n) => !o.notifications.some((x) => x.id === n.id));
      phone.scheduled = phone.pending.map((n) => n.title);
    },
    removeDeliveredNotificationsById: async () => {},
  },
}));
vi.mock('@capacitor/push-notifications', () => ({
  PushNotifications: {
    addListener: async (name: string, fn: (e: unknown) => void) => void phone.listeners.set(name, fn),
    register: async () => phone.listeners.get('registration')!({ value: `token${phone.token}` }),
    unregister: async () => void phone.token++,
    getDeliveredNotifications: async () => ({ notifications: [{ id: 0, tag: 'online-raid-5' }, { id: 1001 }] }),
    removeDeliveredNotifications: async (o: { notifications: { tag: string }[] }) => void phone.removed.push(...o.notifications.map((n) => n.tag)),
  },
}));

describe('a server that sends the messages', () => {
  const settle = () => new Promise((resolve) => setTimeout(resolve, 20));
  const ahead = [note('colony', day(5, 12))];

  it('takes over the online game, and only that', async () => {
    vi.stubGlobal('window', { localStorage: { getItem: () => null, setItem: () => {} } });
    const sent: MultiplayerCommand[] = [];
    const send = (cmd: MultiplayerCommand) => void sent.push(cmd);
    const alerts = new PhoneAlerts(true, true);
    alerts.start(() => {});
    alerts.online(send);
    await settle();
    expect(sent).toEqual([]); // nobody has said yes

    await alerts.choose({ colony: true });
    await settle();
    expect(sent).toMatchObject([{ type: 'SET_PHONE', token: 'token0', colony: true, raid: false }]);
    alerts.left('online', ahead, false);
    await settle();
    expect(phone.scheduled).toEqual([]);
    alerts.left('solo', ahead, false);
    await settle();
    expect(phone.scheduled).toEqual(['colony title']);

    alerts.online(null); // a server without a push service
    alerts.left('online', ahead, false);
    await settle();
    expect(phone.scheduled).toEqual(['colony title', 'colony title']);

    alerts.online(send);
    await settle();
    await alerts.choose({ colony: false });
    expect(sent.at(-1)).toMatchObject({ token: 'token0', colony: false });
    alerts.signedOut();
    await settle();
    expect(phone.token).toBeGreaterThan(0);
    expect(phone.removed).toContain('online-raid-5');
    vi.unstubAllGlobals();
  });
});

describe('changing what to hear of while another game waits', () => {
  const settle = () => new Promise((resolve) => setTimeout(resolve, 20));

  it('takes back what is no longer wanted, in both games', async () => {
    vi.stubGlobal('window', { localStorage: { getItem: () => null, setItem: () => {} } });
    const at = (hour: number, kind: AheadNote['kind']): AheadNote => {
      const d = new Date();
      d.setDate(d.getDate() + 2);
      return { kind, inSec: (d.setHours(hour, 0, 0, 0) - Date.now()) / 1000, title: `${kind} at ${hour}`, text: '' };
    };
    const alerts = new PhoneAlerts(true, false);
    alerts.start(() => {});
    alerts.back('solo');
    alerts.back('online');
    await alerts.choose({ colony: true, raid: true, done: true, quiet: false });
    const leave = () => {
      alerts.left('solo', [at(3, 'colony'), at(12, 'raid'), at(15, 'done')], false);
      alerts.left('online', [at(12, 'colony')], false);
    };
    leave();
    void alerts.choose({ done: false }); // before the phone has them all
    await settle();
    expect(phone.scheduled).toEqual(['colony at 3', 'raid at 12', 'colony at 12']);
    await alerts.choose({ quiet: true });
    await settle();
    expect(phone.scheduled).toEqual(['raid at 12', 'colony at 12']);
    await alerts.choose({ colony: false, raid: false });
    await settle();
    expect(phone.scheduled).toEqual([]);
    vi.unstubAllGlobals();
  });
});
