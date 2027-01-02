import type { SimStateSnapshot } from '../sim-core/types';

/** What goes on, as far as music is concerned. `src/music/README.md` says how each gets its tracks. */
export type Situation = 'menu' | 'explore' | 'station' | 'planet' | 'jump' | 'fight' | 'ambush' | 'battle';

/** What plays instead where a situation has no track of its own. */
const INSTEAD: Record<Situation, Situation[]> = {
  menu: ['explore'],
  explore: [],
  station: ['explore'],
  planet: ['explore'],
  jump: ['explore'],
  fight: ['ambush', 'battle', 'explore'],
  ambush: ['fight', 'battle', 'explore'],
  battle: ['ambush', 'fight', 'explore'],
};
/** These start over each time. The others go on where they were. */
const FROM_THE_TOP: Situation[] = ['jump', 'fight', 'ambush', 'battle'];
/** Kinds of danger, the worst last. */
const DANGERS = ['fight', 'ambush', 'battle'] as const;
type Danger = (typeof DANGERS)[number];
/** Fight music goes on for a moment, so that it doesn't come and go between two drones. */
const CALM_AFTER_MS = 7000;
/** With the pilot at the guns, drones this near are a fight even before they notice. */
const NEAR = 1000;
const RETRY_MS = 3000;
const VOLUME_KEY = 'voidwright_music';
const DEFAULT_VOLUME = 60;

export type Tracks = Partial<Record<Situation, string[]>>;

/** Sorts files by what stands before the first "-" or ".": `ambush-2.mp3` is for ambushes. */
export function tracksOf(files: Record<string, string>): Tracks {
  const tracks: Tracks = {};
  for (const path of Object.keys(files).sort()) {
    const name = path.split('/').pop()!.split(/[-.]/)[0];
    if (!(name in INSTEAD)) throw new Error(`${path}: no such situation. Use ${Object.keys(INSTEAD).join(', ')}`);
    (tracks[name as Situation] ??= []).push(files[path]);
  }
  return tracks;
}

const TRACKS = tracksOf(import.meta.glob<string>('../music/*.mp3', { query: '?url', import: 'default', eager: true }));

/** The situation whose tracks play, or null for silence. */
export function slotFor(situation: Situation, tracks: Tracks): Situation | null {
  return [situation, ...INSTEAD[situation]].find((s) => tracks[s]?.length) ?? null;
}

/** What the player is looking at or doing that the snapshot doesn't say. */
export interface Scene {
  menu: boolean;
  planet: boolean;
  /** The pilot steers and shoots by hand. */
  combat: boolean;
}

const near = (d: { x: number; y: number }, p: { x: number; y: number }, range: number) => Math.hypot(d.x - p.x, d.y - p.y) <= range;

/** A fight that takes more than one wave, or the largest drone there is. */
function inBattle(snap: SimStateSnapshot): boolean {
  const here = (o: { systemId?: string }) => o.systemId === snap.currentSystemId;
  return Boolean(
    snap.nests?.some((n) => here(n) && (n.state === 'waves' || n.state === 'boss')) ||
      snap.strongholds?.some((s) => here(s) && s.state === 'fight') ||
      snap.hunt?.hunters.some((h) => h.fights) ||
      snap.raids?.raids.some((r) => here(r) && r.arrived) ||
      snap.distress?.some((c) => here(c) && c.wave > 0) ||
      snap.activeSystem.drones.some((d) => d.variant === 'carrier' && near(d, snap.player, d.aggroRange)),
  );
}

/** Any other danger from drones: those of an ambush, on their way or here, or any that are after this ship. */
function dangerFrom(snap: SimStateSnapshot, combat: boolean): Danger | null {
  if (inBattle(snap)) return 'battle';
  const p = snap.player;
  const close = snap.activeSystem.drones.filter((d) => near(d, p, combat ? NEAR : d.aggroRange));
  if (p.ambushIn > 0 || p.noticeIn > 0 || close.some((d) => d.visitor)) return 'ambush';
  return p.hitDelay > 0 || close.length ? 'fight' : null;
}

/** Tells what the music should follow, from one moment to the next. */
export class Mood {
  private danger: Danger | null = null;
  private until = 0;

  now(snap: SimStateSnapshot, at: Scene, now: number): Situation {
    const p = snap.player;
    const danger = at.menu || p.dockedStationId || p.jumpTransit ? null : dangerFrom(snap, at.combat);
    if (at.menu || p.dockedStationId || p.jumpTransit) this.danger = null; // out of reach at once
    if (danger) {
      // The last drones of a battle don't turn it into something smaller.
      if (!this.danger || DANGERS.indexOf(danger) >= DANGERS.indexOf(this.danger) || now >= this.until) this.danger = danger;
      if (danger === this.danger) this.until = now + CALM_AFTER_MS;
    } else if (now >= this.until) {
      this.danger = null;
    }
    if (at.menu) return 'menu';
    if (this.danger) return this.danger;
    if (p.jumpTransit || p.jumpSpool) return 'jump';
    if (at.planet) return 'planet';
    return p.dockedStationId ? 'station' : 'explore';
  }
}

interface Playing {
  slot: Situation;
  el: HTMLAudioElement;
  gain: GainNode;
  /** Pauses it once it has faded out. */
  stop?: number;
}

/** Plays the tracks of `src/music/`, and fades from one to the next. */
export class Music {
  private volume = DEFAULT_VOLUME;
  private current: Playing | null = null;
  /** Calm music that waits for its turn to go on. */
  private readonly waiting = new Map<Situation, Playing>();
  private readonly last = new Map<Situation, string>();
  private readonly files = new Map<string, Promise<string>>();
  private loading: Situation | null = null;
  private retryAt = 0;

  constructor(private readonly context: () => AudioContext | null, private readonly tracks: Tracks = TRACKS) {
    try {
      const saved = window.localStorage.getItem(VOLUME_KEY);
      if (saved !== null) this.volume = Math.min(100, Math.max(0, Number(saved) || 0));
    } catch {
      // Blocked storage: the usual volume.
    }
  }

  /** False while the game comes without any music. */
  get exists(): boolean {
    return Object.keys(this.tracks).length > 0;
  }

  /** From 0 to 100. */
  get level(): number {
    return this.volume;
  }

  setLevel(level: number): void {
    this.volume = level;
    const ctx = this.context();
    if (ctx && this.current) this.current.gain.gain.setTargetAtTime(this.loudness(), ctx.currentTime, 0.05);
    try {
      window.localStorage.setItem(VOLUME_KEY, String(level));
    } catch {
      // The choice then lasts until the page closes.
    }
  }

  /** Ears hear loudness in steps, so half the slider has to be a quarter of the signal. */
  private loudness(): number {
    return (this.volume / 100) ** 2;
  }

  /** Call often. Null is silence: muted, or the game is in the background. */
  play(situation: Situation | null, now: number): void {
    const ctx = this.context();
    const slot = situation && this.volume > 0 ? slotFor(situation, this.tracks) : null;
    if (slot === null) {
      this.loading = null;
      if (this.current) this.fadeOut(0.15);
      return;
    }
    if (ctx?.state !== 'running' || slot === this.current?.slot || slot === this.loading || now < this.retryAt) return;
    this.loading = slot;
    void this.start(ctx, slot).then(
      () => this.fetchOthers(),
      () => (this.retryAt = performance.now() + RETRY_MS),
    ).finally(() => {
      if (this.loading === slot) this.loading = null;
    });
  }

  private async start(ctx: AudioContext, slot: Situation): Promise<void> {
    const kept = this.waiting.get(slot);
    const next = kept ?? this.make(ctx, slot);
    if (!kept) await this.load(next);
    window.clearTimeout(next.stop);
    await next.el.play();
    if (this.loading !== slot) {
      // Something else has begun meanwhile.
      if (kept) this.pause(next);
      else this.drop(next);
      return;
    }
    const urgent = FROM_THE_TOP.includes(slot);
    this.fadeOut(urgent ? 0.25 : 1.2);
    this.waiting.delete(slot);
    this.current = next;
    next.gain.gain.cancelScheduledValues(ctx.currentTime);
    next.gain.gain.setTargetAtTime(this.loudness(), ctx.currentTime, urgent ? 0.1 : 1);
  }

  private make(ctx: AudioContext, slot: Situation): Playing {
    const el = new Audio();
    const gain = ctx.createGain();
    gain.gain.value = 0;
    // An iPhone ignores the volume of the element itself.
    ctx.createMediaElementSource(el).connect(gain).connect(ctx.destination);
    const playing: Playing = { slot, el, gain };
    el.addEventListener('ended', () => void this.load(playing).then(() => (this.current === playing ? el.play() : undefined)).catch(() => this.forget(playing)));
    return playing;
  }

  /** Puts in the next track of its situation: another one than last time, if there is one. */
  private async load(playing: Playing): Promise<void> {
    const all = this.tracks[playing.slot]!;
    const others = all.filter((url) => url !== this.last.get(playing.slot));
    const url = others.length ? others[Math.floor(Math.random() * others.length)] : all[0];
    const file = await this.file(url);
    this.last.set(playing.slot, url);
    if (playing.el.src === file) playing.el.currentTime = 0;
    else playing.el.src = file;
  }

  /** A whole file at a time: the service worker can keep that for offline play, but no part of one. */
  private file(url: string): Promise<string> {
    let file = this.files.get(url);
    if (!file) {
      file = fetch(url).then(async (resp) => {
        if (!resp.ok) throw new Error(`${url}: ${resp.status}`);
        return URL.createObjectURL(await resp.blob());
      });
      file.catch(() => this.files.delete(url));
      this.files.set(url, file);
    }
    return file;
  }

  /** A jump or an ambush can't wait for a download. */
  private fetchOthers(): void {
    for (const slot of FROM_THE_TOP) for (const url of this.tracks[slot] ?? []) this.file(url).catch(() => {});
  }

  private fadeOut(seconds: number): void {
    const was = this.current;
    const ctx = this.context();
    this.current = null;
    if (!was || !ctx) return;
    was.gain.gain.cancelScheduledValues(ctx.currentTime);
    was.gain.gain.setTargetAtTime(0, ctx.currentTime, seconds / 2);
    const again = !FROM_THE_TOP.includes(was.slot);
    if (again) this.waiting.set(was.slot, was);
    was.stop = window.setTimeout(() => (again ? this.pause(was) : this.drop(was)), seconds * 2000);
  }

  private pause(playing: Playing): void {
    if (this.current !== playing) playing.el.pause();
  }

  private drop(playing: Playing): void {
    playing.el.pause();
    playing.el.removeAttribute('src');
    playing.gain.disconnect();
  }

  private forget(playing: Playing): void {
    if (this.current === playing) this.current = null;
    this.waiting.delete(playing.slot);
    this.retryAt = performance.now() + RETRY_MS;
    this.drop(playing);
  }
}

/** The volume in the settings. Nothing at all while there is no music. */
export const musicSettingHtml = (m: Music, muted: boolean): string =>
  m.exists
    ? `<label class="vw-switch"><span><strong>Music</strong><small id="music-says">${musicSays(m.level, muted)}</small></span><input id="music-level" type="range" min="0" max="100" step="5" value="${m.level}" aria-label="Music volume" ${muted ? 'disabled' : ''}></label>`
    : '';

export const musicSays = (level: number, muted: boolean): string => (muted ? 'Turn on the sound to hear it' : level === 0 ? 'Off' : `${level}%`);
