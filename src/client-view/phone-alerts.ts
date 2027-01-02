/** Messages on the phone while the game is closed. The rules say what will happen to a pilot who stops playing now
 *  (`snapshot.ahead`), and the phone keeps that like alarms, so this works offline and without a push service.
 *  A server with a push service sends those of the online game itself (`server/internal/sim/phones.go`), as only it
 *  knows what happens there later. */
import type { AheadKind, AheadNote, MultiplayerCommand } from '../sim-core/types';
import { isNativeApp } from './native';

/** Each has its own messages, as somebody can have a game of both kinds. */
export type AlertGame = 'solo' | 'online';

const KEY = 'voidwright_alerts';
const FIRST_ID: Record<AlertGame, number> = { solo: 1000, online: 2000 };
/** iPhones keep 64 for an app, and there are two games. */
const MOST = 30;
const HOUR = 3_600_000;
export const QUIET_FROM = 22;
export const QUIET_TO = 8;
/** A raid at night is told of this long before the quiet hours begin, as the morning would be too late. */
const EVENING = HOUR / 2;
/** So much of a warning has to be left for it to wait until the morning. */
const LEAST_WARNING = HOUR / 2;

export interface AlertChoice {
  colony: boolean;
  raid: boolean;
  done: boolean;
  quiet: boolean;
  /** The player has answered the question in Empire, or used the settings. */
  asked: boolean;
}

export interface PlannedAlert {
  kind: AheadKind;
  at: number;
  title: string;
  text: string;
}

/** When the quiet hours around a time begin and end, or null outside them. */
function quietAround(at: number): { from: number; to: number } | null {
  const d = new Date(at);
  const hour = d.getHours();
  if (hour >= QUIET_TO && hour < QUIET_FROM) return null;
  const day = d.getDate() - (hour < QUIET_TO ? 1 : 0);
  return {
    from: new Date(d.getFullYear(), d.getMonth(), day, QUIET_FROM).getTime(),
    to: new Date(d.getFullYear(), d.getMonth(), day + 1, QUIET_TO).getTime(),
  };
}

/** The time of day, with the day if that is another than the one it is read on. */
function clockText(at: number, readAt: number): string {
  const time = new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  return new Date(at).toDateString() === new Date(readAt).toDateString() ? time : `${time} on ${new Date(at).toLocaleDateString('en', { weekday: 'long' })}`;
}

/** What to show and when, for a player who leaves now. `planPhone` in phones.go does the same. */
export function planAlerts(ahead: AheadNote[], now: number, choice: AlertChoice, elsewhere: boolean): PlannedAlert[] {
  const out: PlannedAlert[] = [];
  for (const n of ahead) {
    if (!choice[n.kind]) continue;
    let at = now + n.inSec * 1000;
    const by = n.bySec ? now + n.bySec * 1000 : 0;
    const quiet = choice.quiet ? quietAround(at) : null;
    if (quiet) {
      at = !by || by - quiet.to >= LEAST_WARNING ? quiet.to : quiet.from - EVENING;
      if (at < now) continue; // they left during the quiet hours, and it comes before the morning
    }
    const text = n.text.replace('{time}', clockText(by, at));
    out.push({ kind: n.kind, at, title: n.title, text: elsewhere && n.kind !== 'done' ? `${text} If you have played on another device since, ignore this.` : text });
  }
  out.sort((a, b) => a.at - b.at);
  // Work that is finished at about the same time is one message, when the last of it is.
  const kept: PlannedAlert[] = [];
  const done: PlannedAlert[] = [];
  const flush = (): void => {
    const last = done.at(-1);
    if (last) kept.push(done.length === 1 ? last : { ...last, title: 'News from your empire', text: `${done.map((d) => d.title).join('. ')}.` });
    done.length = 0;
  };
  for (const a of out) {
    if (a.kind !== 'done') {
      kept.push(a);
      continue;
    }
    if (done.length && a.at - done[0].at > HOUR) flush();
    done.push(a);
  }
  flush();
  return kept.sort((a, b) => a.at - b.at).slice(0, MOST);
}

/** All of them within a few minutes, for who wants to see what they look like. */
export const tryAlerts = (ahead: AheadNote[], now: number, elsewhere: boolean): PlannedAlert[] =>
  planAlerts(ahead, now, { colony: true, raid: true, done: true, quiet: false, asked: true }, elsewhere)
    .slice(0, 8)
    .map((a, i) => ({ ...a, at: now + 5000 + i * 8000 }));

const CHANNELS: { id: AheadKind; name: string; description: string }[] = [
  { id: 'colony', name: 'Colonies in trouble', description: 'Before a colony falls apart or is lost' },
  { id: 'raid', name: 'Drone raids', description: 'Before drones reach a badly defended place' },
  { id: 'done', name: 'Finished work', description: 'Research, workshops and shipyards' },
];

/** What a message on the phone remembers, so that it can be taken back when the player changes their mind. */
interface AlertExtra {
  game: AlertGame;
  kind: AheadKind;
  at: number;
}

type Plugin = (typeof import('@capacitor/local-notifications'))['LocalNotifications'];
type PushPlugin = (typeof import('@capacitor/push-notifications'))['PushNotifications'];

/** The app was built with the file of a Firebase project. Without one, asking Firebase for anything ends the app. */
const HAS_PUSH = typeof __PUSH__ !== 'undefined' && __PUSH__;

export class PhoneAlerts {
  choice: AlertChoice = { colony: false, raid: false, done: false, quiet: true, asked: false };
  /** The phone does not let the app show anything. */
  blocked = false;
  /** Show everything at once the next time the game closes. */
  trying = false;
  /** The server sends the messages of the online game to this phone. */
  pushed = false;
  private send: ((cmd: MultiplayerCommand) => void) | null = null;
  private token = '';
  private push: Promise<{ it: PushPlugin }> | null = null;
  private plugin: Promise<{ it: Plugin }> | null = null;
  /** One thing after the other, or a quick look at another app would leave the wrong messages behind. */
  private last: Promise<void> = Promise.resolve();

  constructor(readonly works = isNativeApp, private readonly canPush = HAS_PUSH) {
    try {
      Object.assign(this.choice, JSON.parse(window.localStorage.getItem(KEY) ?? '{}'));
    } catch {
      // Blocked or damaged storage: keep the defaults.
    }
  }

  /** Loads what is needed, as there is no time for that when the game closes. */
  start(onTap: (game: AlertGame) => void): void {
    if (!this.works) return;
    // Wrapped, as a promise that gives the plugin itself would look for a "then" on it.
    this.plugin = import('@capacitor/local-notifications').then((m) => ({ it: m.LocalNotifications }));
    this.then(async (p) => {
      await p.addListener('localNotificationActionPerformed', (a) => {
        const game = (a.notification.extra as Partial<AlertExtra> | undefined)?.game;
        if (a.actionId === 'tap' && game) onTap(game);
      });
      for (const c of CHANNELS) await p.createChannel({ ...c, importance: 3 }).catch(() => {}); // only Android has them
      if (this.any()) this.blocked = (await p.checkPermissions()).display !== 'granted';
    });
    if (!this.canPush) return;
    this.push = import('@capacitor/push-notifications').then((m) => ({ it: m.PushNotifications }));
    this.thenPush(async (p) => {
      await p.addListener('registration', ({ value }) => {
        this.token = value;
        this.tellServer();
      });
      // No Google services on this phone, or no network: it keeps the messages itself.
      await p.addListener('registrationError', ({ error }) => console.warn('Phone alerts:', error));
      await p.addListener('pushNotificationActionPerformed', (a) => {
        if (a.actionId === 'tap' && (a.notification.data as { game?: string } | undefined)?.game === 'online') onTap('online');
      });
    });
  }

  private then(run: (p: Plugin) => Promise<void>): Promise<void> {
    const plugin = this.plugin;
    if (!plugin) return Promise.resolve();
    this.last = this.last.then(async () => run((await plugin).it)).catch((err: unknown) => console.warn('Phone alerts:', err));
    return this.last;
  }

  private thenPush(run: (p: PushPlugin) => Promise<void>): void {
    const push = this.push;
    if (push) void this.then(async () => run((await push).it));
  }

  /** The online game has opened. `send` is null if its server has no push service. */
  online(send: ((cmd: MultiplayerCommand) => void) | null): void {
    this.pushed = false;
    this.send = send;
    this.register();
  }

  private register(): void {
    if (!this.send || !this.any()) return;
    this.thenPush(async (p) => {
      if (!this.blocked) await p.register(); // a token follows, also if there was one
    });
  }

  private tellServer(): void {
    if (!this.send || !this.token) return;
    const { colony, raid, done, quiet } = this.choice;
    const { timeZone, hour12 } = new Intl.DateTimeFormat([], { hour: 'numeric' }).resolvedOptions();
    this.send({ type: 'SET_PHONE', token: this.token, colony, raid, done, quiet, zone: timeZone, hour12: hour12 ?? false });
    this.pushed = this.any();
  }

  /** Nobody can send to this phone any more, whether or not the server hears of it. */
  private unregister(): void {
    this.tellServer();
    this.token = '';
    this.pushed = false;
    this.thenPush((p) => p.unregister());
  }

  /** The player signed out, or their pilot is gone. */
  signedOut(): void {
    this.back('online');
    this.send = null;
    this.unregister();
  }

  any(): boolean {
    return this.choice.colony || this.choice.raid || this.choice.done;
  }

  /** Changes what the player wants to hear of. The phone asks them for its own permission the first time. */
  async choose(change: Partial<AlertChoice>): Promise<void> {
    Object.assign(this.choice, change, { asked: true });
    try {
      window.localStorage.setItem(KEY, JSON.stringify(this.choice));
    } catch {
      // The choice then lasts until the app closes.
    }
    this.takeBack();
    if (this.any()) {
      await this.allow();
      this.register();
    } else {
      this.blocked = false;
      this.unregister();
    }
  }

  /** Messages of the game that is not open wait on the phone. This cancels those that are no longer wanted. */
  private takeBack(): void {
    void this.then(async (p) => {
      const unwanted = (await p.getPending()).notifications.filter((n) => {
        const { kind, at } = (n.extra ?? {}) as Partial<AlertExtra>;
        if (!kind || !at) return !this.any(); // from an older version of the app
        return !this.choice[kind] || this.choice.quiet && quietAround(at) !== null;
      });
      if (unwanted.length) await p.cancel({ notifications: unwanted.map(({ id }) => ({ id })) });
    });
  }

  async allow(): Promise<boolean> {
    await this.then(async (p) => {
      let { display } = await p.checkPermissions();
      if (display !== 'granted') ({ display } = await p.requestPermissions());
      this.blocked = display !== 'granted';
    });
    return !this.blocked;
  }

  /** The player leaves a game. */
  left(game: AlertGame, ahead: AheadNote[], elsewhere: boolean): void {
    const now = Date.now();
    const plan = this.trying ? tryAlerts(ahead, now, elsewhere) : planAlerts(ahead, now, this.choice, elsewhere);
    this.trying = false;
    this.back(game);
    if (!plan.length || game === 'online' && this.pushed) return;
    void this.then(async (p) => {
      if ((await p.checkPermissions()).display !== 'granted') return; // scheduling would ask for it
      await p.schedule({
        notifications: plan.map((a, i) => ({
          id: FIRST_ID[game] + i,
          title: a.title,
          body: a.text,
          largeBody: a.text,
          channelId: a.kind,
          extra: { game, kind: a.kind, at: a.at } satisfies AlertExtra,
          schedule: { at: new Date(a.at), allowWhileIdle: true },
          // To the second would need a permission that is meant for alarm clocks.
          isExactNotification: false,
        })),
      });
    });
  }

  /** The player is in a game again, or it is gone: nothing about it is true any more. */
  back(game: AlertGame): void {
    const ids = Array.from({ length: MOST }, (_, i) => FIRST_ID[game] + i);
    void this.then(async (p) => {
      await p.cancel({ notifications: ids.map((id) => ({ id })) });
      await p.removeDeliveredNotificationsById({ ids });
    });
    if (game !== 'online') return;
    this.thenPush(async (p) => {
      const notifications = (await p.getDeliveredNotifications()).notifications.filter((n) => n.tag?.startsWith('online-'));
      if (notifications.length) await p.removeDeliveredNotifications({ notifications });
    });
  }
}
