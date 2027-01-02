import type { Quality, QualitySetting } from './art/art';
import { escapeHtml } from './empire-ui';

const KEY = 'voidwright_graphics';
const ORDER: Quality[] = ['low', 'medium', 'high'];
/** Frames slower than this on average feel rough: 40 a second. */
const SLOW_MS = 25;
/** Loading a system draws many new pictures, so frames are not judged until it has settled. */
const SETTLE_MS = 6000;
const JUDGED_FRAMES = 150;

/** The player's choice of picture quality. "Automatic" starts on a guess and steps down when frames are slow. */
export class GraphicsSettings {
  setting: QualitySetting = 'auto';
  calm: boolean;
  private guess: Quality;
  private settledAt = 0;
  private frames = 0;
  private spent = 0;
  /** Frames a second over the last moment, or 0 before the first is known. */
  fps = 0;
  /** True on the frame that has just changed `fps`. */
  measured = false;
  private counted = 0;
  private countedMs = 0;

  constructor(touch: boolean, cores: number, prefersCalm: boolean) {
    this.guess = cores <= 2 ? 'low' : touch ? 'medium' : 'high';
    this.calm = prefersCalm;
    try {
      const saved = JSON.parse(window.localStorage.getItem(KEY) ?? '{}') as { quality?: string; calm?: boolean };
      if (saved.quality === 'auto' || ORDER.includes(saved.quality as Quality)) this.setting = saved.quality as QualitySetting;
      if (typeof saved.calm === 'boolean') this.calm = saved.calm;
    } catch {
      // Blocked or damaged storage: keep the defaults.
    }
  }

  get quality(): Quality {
    return this.setting === 'auto' ? this.guess : this.setting;
  }

  choose(setting: QualitySetting, calm: boolean): void {
    this.setting = setting;
    this.calm = calm;
    this.settledAt = 0;
    try {
      window.localStorage.setItem(KEY, JSON.stringify({ quality: setting, calm }));
    } catch {
      // The choice then lasts until the page closes.
    }
  }

  private count(ms: number): void {
    this.measured = false;
    if (ms > 1000) return; // in the background
    this.counted++;
    this.countedMs += ms;
    if (this.countedMs < 1000) return;
    this.fps = Math.round((this.counted * 1000) / this.countedMs);
    this.counted = this.countedMs = 0;
    this.measured = true;
  }

  /** How fast the game runs here, in a line that a player can send. */
  report(device: string): string {
    return [this.fps ? `${this.fps} frames a second` : 'Measuring…', `${this.quality} quality`, device].filter(Boolean).join(', ');
  }

  /** Judges one frame. Returns true when the quality has just stepped down. */
  frame(now: number, ms: number): boolean {
    this.count(ms);
    // A long gap means the game was in the background.
    if (this.setting !== 'auto' || this.guess === 'low' || ms > 1000) {
      this.settledAt = 0;
      return false;
    }
    if (!this.settledAt) this.settledAt = now + SETTLE_MS;
    if (now < this.settledAt) {
      this.frames = this.spent = 0;
      return false;
    }
    this.frames++;
    this.spent += ms;
    if (this.frames < JUDGED_FRAMES) return false;
    const slow = this.spent / this.frames > SLOW_MS;
    this.frames = this.spent = 0;
    if (!slow) return false;
    this.guess = ORDER[ORDER.indexOf(this.guess) - 1];
    this.settledAt = 0;
    return true;
  }
}

/** The phone's model, such as "Pixel 7", or what the browser tells instead. */
export async function deviceModel(): Promise<string> {
  const ua = navigator.userAgent;
  const hints = (navigator as { userAgentData?: { getHighEntropyValues?: (keys: string[]) => Promise<{ model?: string }> } }).userAgentData;
  const model = await hints?.getHighEntropyValues?.(['model']).then((v) => v.model, () => '');
  return model || modelIn(ua);
}

/** Finds the model in a user agent. New browsers write "K" instead of one. */
export function modelIn(ua: string): string {
  const android = /Android [\d.]+; ([^;)]+?)(?: Build\/[^;)]*)?[;)]/.exec(ua)?.[1];
  if (android && android !== 'K') return android;
  return ['iPhone', 'iPad', 'Android', 'Windows', 'Mac', 'Linux'].find((name) => ua.includes(name)) ?? 'unknown device';
}

export const PLAIN_SHAPES_NOTE =
  '<p class="vw-muted-note"><strong>Showing plain shapes.</strong> The detailed graphics need your graphics card, and this browser is not using it. Restart the browser fully: in Chrome, enter chrome://restart in the address bar. If that does not help, turn on “graphics acceleration” (or “hardware acceleration”) in its settings.</p>';

export function graphicsSettingsHtml(g: GraphicsSettings, works: boolean, device = ''): string {
  const options: [QualitySetting, string][] = [
    ['auto', 'Automatic'],
    ['low', 'Low'],
    ['medium', 'Medium'],
    ['high', 'High'],
  ];
  return `
    <label class="vw-switch"><span><strong>Picture quality</strong><small>${g.setting === 'auto' ? `It is ${g.quality} on this device now` : 'Lower it if the game runs slowly'}</small></span>
      <select id="graphics-quality" class="vw-input">
        ${options.map(([id, name]) => `<option value="${id}" ${g.setting === id ? 'selected' : ''}>${name}</option>`).join('')}
      </select>
    </label>
    <label class="vw-switch"><span><strong>Less shaking and flashing</strong></span><input id="graphics-calm" type="checkbox" role="switch" ${g.calm ? 'checked' : ''}></label>
    <div class="vw-line"><div><strong>Speed</strong><small id="graphics-report">${escapeHtml(g.report(device))}</small></div><button id="graphics-copy" type="button" class="vw-btn vw-btn-ghost">Copy</button></div>
    ${works ? '' : PLAIN_SHAPES_NOTE}`;
}
