import { HULLS, RESOURCES } from '../sim-core/catalog';
import { RULES } from '../sim-core/rules';
import type { DigBit, DigRock, DigState, DigVein, SimStateSnapshot } from '../sim-core/types';
import type { TacticalAudio } from './audio';

/** What mining by hand looks and sounds like. The server decides what happens, ten times a second, and this moves it in between. */

const TAU = Math.PI * 2;
const HOT = '#ffdf9e';
const LASER = '#8cf4ec';
/** Sizes in the world. */
const WEAK_AT = 0.86;
const MOST_SPARKS = 260;
const CRACK = RULES.digging.crack;
const BREAK = RULES.digging.break;

interface Spark { x: number; y: number; vx: number; vy: number; left: number; life: number; color: string; size: number }
interface Word { x: number; y: number; text: string; color: string; left: number }

/** Where the bright spot of a vein is before the asteroid's turn: distance in radii, and angle. The same as `spotOn` in digging.go. */
export function spotOn(v: DigVein, t: number): [number, number] {
  const s = (v.at + v.speed * t) % 2;
  const u = (1 - Math.abs(1 - s)) * (v.points.length - 1);
  const i = Math.min(v.points.length - 2, Math.floor(u));
  const [a, b] = [v.points[i], v.points[i + 1]];
  return [a[0] + (b[0] - a[0]) * (u - i), a[1] + (b[1] - a[1]) * (u - i)];
}

export interface Painter {
  ctx: CanvasRenderingContext2D;
  zoom: number;
  rock: (x: number, y: number, radius: number, turn: number) => void;
  glow: (color: string) => CanvasImageSource;
}

export class DigView {
  /** The newest word from the server, or null when nobody mines by hand. */
  state: DigState | null = null;
  calm = false;
  /** Where the finger points while it is down, from the middle of the asteroid in radii. */
  finger: { x: number; y: number } | null = null;
  /** Seconds of work, moved on between two words from the server. */
  t = 0;
  private heardAt = 0;
  private rocks = new Map<number, DigRock>();
  private bits = new Map<number, DigBit>();
  private sparks: Spark[] = [];
  private words: Word[] = [];
  private laser = { x: 0, y: 0.45 };
  private hum = 0;
  private inARow = 0;
  private lastPick = 0;
  private shake = 0;
  private asteroid = { x: 0, y: 0, radius: 16, color: '#e9b878', id: '' };

  constructor(private audio: TacticalAudio, private buzz: (ms: number) => void) {}

  get turn(): number {
    return (this.state?.turn ?? 0) + (this.state?.spin ?? 0) * (this.t - (this.state?.t ?? 0));
  }

  /** Size of the ring that closes on the core. */
  get ring(): number {
    return (this.state?.ring ?? 0) - CRACK.ringSpeed * (this.t - (this.state?.t ?? 0));
  }

  get hides(): string {
    return this.state ? this.asteroid.id : '';
  }

  update(snap: SimStateSnapshot, dt: number): void {
    const order = snap.player.order;
    const heard = order.type === 'MINE' && order.way ? (snap.player.dig ?? null) : null;
    const step = snap.paused ? 0 : dt * snap.timeScale;
    if (heard !== this.state) this.hear(heard, snap);
    const s = this.state;
    this.fly(step);
    if (!s) return;
    const at = snap.activeSystem.asteroids.find((a) => a.id === s.targetId);
    if (at) this.asteroid = { x: at.x, y: at.y, radius: at.radius, color: RESOURCES[at.resourceId].color, id: at.id };
    const age = Math.max(0, Math.min(0.5, snap.simTime - this.heardAt));
    this.t += step;
    this.t += (s.t + age - this.t) * Math.min(1, dt * 6);
    const ease = 1 - Math.exp(-16 * dt);
    for (const r of s.rocks ?? []) {
      const shown = this.rocks.get(r.id);
      const [x, y, turn] = [r.x + r.vx * age, r.y + r.vy * age, r.turn + r.spin * age];
      if (!shown) this.rocks.set(r.id, { ...r });
      else Object.assign(shown, { x: shown.x + (x - shown.x) * ease, y: shown.y + (y - shown.y) * ease, turn, weak: r.weak });
    }
    for (const b of s.bits ?? []) {
      const shown = this.bits.get(b.id);
      const [x, y] = [b.x + b.vx * age, b.y + b.vy * age];
      if (!shown) this.bits.set(b.id, { ...b });
      else Object.assign(shown, { x: shown.x + (x - shown.x) * ease, y: shown.y + (y - shown.y) * ease, left: b.left - age });
    }
    const aim = this.finger ?? { x: Math.sin(this.t * 0.7) * 0.25, y: 0.45 };
    const k = Math.min(1, dt * 18);
    this.laser = { x: this.laser.x + (aim.x - this.laser.x) * k, y: this.laser.y + (aim.y - this.laser.y) * k };
    this.work(snap, step);
  }

  /** Sparks and the hum of the laser. */
  private work(snap: SimStateSnapshot, dt: number): void {
    const s = this.state!;
    if (!dt) return;
    this.hum += dt;
    const a = this.asteroid;
    if (s.way === 'crack') {
      if (s.core || s.cut || !this.inReach(snap)) return;
      this.spark(a.x + this.laser.x * a.radius, a.y + this.laser.y * a.radius, s.onVein ? 2 : 1, s.onVein ? HOT : a.color, s.onVein ? 32 : 18, 0.5);
      if (s.onVein && this.hum > 0.14) {
        this.audio.playCut(s.heat ?? 0);
        this.hum = 0;
      }
      return;
    }
    const beam = this.beam(snap);
    if (!beam || !this.hits(beam.x2, beam.y2)) return;
    this.spark(beam.x2, beam.y2, 1, HOT, 30, 0.45);
    if (this.hum > 0.13) {
      this.audio.playCut(0.4);
      this.hum = 0;
    }
  }

  private inReach(snap: SimStateSnapshot): boolean {
    const a = this.asteroid;
    return Math.hypot(a.x - snap.player.x, a.y - snap.player.y) <= snap.stats.miningRange;
  }

  private beam(snap: SimStateSnapshot) {
    const p = snap.player;
    return snap.activeSystem.beams.find((b) => b.kind === 'mining' && Math.hypot(b.x1 - p.x, b.y1 - p.y) < 14);
  }

  private hits(x: number, y: number): boolean {
    return [...this.rocks.values()].some((r) => Math.hypot(r.x - x, r.y - y) < r.radius + 4);
  }

  /** Compares what the server says with what it said before, for everything that happens in a moment. */
  private hear(next: DigState | null, snap: SimStateSnapshot): void {
    const was = this.state;
    this.state = next;
    this.heardAt = snap.simTime;
    const same = next && was && was.targetId === next.targetId && was.way === next.way && next.t >= was.t;
    if (!next || !same) {
      if (!next && was?.way === 'break' && this.bits.size) this.pick(this.bits.size, snap, false);
      this.rocks.clear();
      this.bits.clear();
      this.t = next?.t ?? 0;
      this.inARow = 0;
      if (!next) this.finger = null;
      return;
    }
    const a = this.asteroid;
    if (next.core && !was.core) this.audio.playCoreOpen();
    if (next.cut && !was.cut) {
      this.audio.playOverheat();
      this.buzz(30);
      this.say(snap.player.x, snap.player.y - 14, 'Overheated', '#ff8d7d');
    }
    if ((next.cores ?? 0) > (was.cores ?? 0)) {
      const clean = (next.cracks ?? 0) > (was.cracks ?? 0);
      this.burst(a.x, a.y, clean ? 70 : 24, clean ? HOT : a.color, clean ? 75 : 40, true);
      this.say(a.x, a.y - a.radius * 0.4, clean ? 'Clean crack!' : 'Cracked', clean ? HOT : a.color);
    }
    const now = new Map((next.rocks ?? []).map((r) => [r.id, r]));
    for (const r of was.rocks ?? []) {
      const left = now.get(r.id)?.weak.length;
      if (left === undefined) {
        this.rocks.delete(r.id);
        this.burst(r.x, r.y, r.id ? 20 : 45, a.color, r.id ? 45 : 60, !r.id);
      } else if (left < r.weak.length) {
        this.audio.playBreak(false);
        this.spark(r.x, r.y, 12, HOT, 50, 0.6);
      }
    }
    const ids = new Set((next.bits ?? []).map((b) => b.id));
    for (const id of this.bits.keys()) if (!ids.has(id)) this.bits.delete(id);
    const picked = (next.got ?? 0) - (was.got ?? 0);
    if (picked > 0) this.pick(picked, snap, (next.gotCores ?? 0) > (was.gotCores ?? 0));
  }

  private pick(n: number, snap: SimStateSnapshot, core: boolean): void {
    const now = performance.now();
    this.inARow = now - this.lastPick < 2500 ? this.inARow + n : 0;
    this.lastPick = now;
    this.audio.playPickUp(this.inARow);
    const { x, y } = snap.player;
    this.spark(x, y, core ? 20 : 4, HOT, 30, 0.4);
    if (!core) return;
    this.buzz(18);
    this.say(x, y - 12, 'Core!', HOT);
  }

  private burst(x: number, y: number, n: number, color: string, speed: number, big: boolean): void {
    this.audio.playBreak(big);
    if (big) this.buzz(22);
    this.shake = this.calm ? 0 : big ? 2.4 : 1;
    this.spark(x, y, n, color, speed, 0.9);
  }

  private spark(x: number, y: number, n: number, color: string, speed: number, life: number): void {
    for (let i = 0; i < (this.calm ? Math.ceil(n / 4) : n) && this.sparks.length < MOST_SPARKS; i++) {
      const [angle, v] = [Math.random() * TAU, (0.2 + Math.random() * 0.8) * speed];
      const left = life * (0.4 + Math.random() * 0.6);
      this.sparks.push({ x, y, vx: Math.cos(angle) * v, vy: Math.sin(angle) * v, left, life, color, size: 0.3 + Math.random() * 0.5 });
    }
  }

  private say(x: number, y: number, text: string, color: string): void {
    this.words.push({ x, y, text, color, left: 1.2 });
  }

  private fly(dt: number): void {
    this.shake = Math.max(0, this.shake - dt * 6);
    for (const s of this.sparks) {
      s.x += s.vx * dt;
      s.y += s.vy * dt;
      s.vx *= 1 - Math.min(1, 1.4 * dt);
      s.vy *= 1 - Math.min(1, 1.4 * dt);
      s.left -= dt;
    }
    for (const w of this.words) {
      w.left -= dt;
      w.y -= 5 * dt;
    }
    this.sparks = this.sparks.filter((s) => s.left > 0);
    this.words = this.words.filter((w) => w.left > 0);
  }

  /** How far the picture is knocked off its place, in world units. */
  offset(): [number, number] {
    const k = this.shake;
    return k ? [(Math.random() - 0.5) * k, (Math.random() - 0.5) * k] : [0, 0];
  }

  /** Draws everything but the ship, over the asteroids. */
  draw(snap: SimStateSnapshot, to: Painter): void {
    const s = this.state;
    if (s?.way === 'crack') this.drawCrack(snap, s, to);
    else if (s) this.drawBreak(snap, s, to);
    const { ctx, zoom } = to;
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    for (const p of this.sparks) {
      ctx.globalAlpha = Math.max(0, Math.min(1, p.left / p.life));
      ctx.fillStyle = p.color;
      ctx.beginPath();
      ctx.arc(p.x, p.y, Math.max(p.size, 0.9 / zoom), 0, TAU);
      ctx.fill();
    }
    ctx.restore();
  }

  /** Words come over everything else. */
  drawWords({ ctx, zoom }: Painter): void {
    ctx.save();
    ctx.textAlign = 'center';
    ctx.font = `600 ${16 / zoom}px Inter, system-ui, sans-serif`;
    for (const w of this.words) {
      ctx.globalAlpha = Math.min(1, w.left * 2);
      ctx.strokeStyle = 'rgba(8, 12, 18, 0.8)';
      ctx.lineWidth = 3 / zoom;
      ctx.strokeText(w.text, w.x, w.y);
      ctx.fillStyle = w.color;
      ctx.fillText(w.text, w.x, w.y);
    }
    ctx.restore();
  }

  private shine(to: Painter, x: number, y: number, r: number, color: string, alpha = 1): void {
    const { ctx } = to;
    ctx.save();
    ctx.globalAlpha = Math.max(0, Math.min(1, alpha));
    ctx.globalCompositeOperation = 'lighter';
    ctx.drawImage(to.glow(color), x - r, y - r, r * 2, r * 2);
    ctx.restore();
  }

  private circle({ ctx, zoom }: Painter, x: number, y: number, r: number, color: string, px: number, share = 1): void {
    ctx.strokeStyle = color;
    ctx.lineWidth = px / zoom;
    ctx.beginPath();
    ctx.arc(x, y, Math.max(0, r), -Math.PI / 2, -Math.PI / 2 + TAU * share);
    ctx.stroke();
  }

  private drawCrack(snap: SimStateSnapshot, s: DigState, to: Painter): void {
    const { ctx, zoom } = to;
    const { x, y, radius, color } = this.asteroid;
    const turn = this.turn;
    to.rock(x, y, radius, turn);
    const at = ([d, a]: [number, number]): [number, number] => [x + Math.cos(a + turn) * d * radius, y + Math.sin(a + turn) * d * radius];
    ctx.save();
    if (s.core) {
      const size = radius * CRACK.ringAt;
      this.shine(to, x, y, size * 2.8, '#ffb45c');
      this.shine(to, x, y, size * 1.2, '#fff3d6');
      this.circle(to, x, y, size, '#fff3d6', 3);
      const good = Math.abs(this.ring - CRACK.ringAt) <= CRACK.ringOff;
      if (this.ring > 0) this.circle(to, x, y, this.ring * radius, good ? '#7dffb4' : LASER, 5);
    } else {
      ctx.lineJoin = ctx.lineCap = 'round';
      for (const v of s.veins ?? []) {
        ctx.beginPath();
        v.points.forEach((p, i) => (i ? ctx.lineTo(...at(p)) : ctx.moveTo(...at(p))));
        ctx.strokeStyle = '#f0a450';
        ctx.globalCompositeOperation = 'lighter';
        for (const [px, alpha] of [[11, 0.1], [5, 0.2], [2, 0.6]]) {
          ctx.lineWidth = px / zoom;
          ctx.globalAlpha = alpha;
          ctx.stroke();
        }
        ctx.globalCompositeOperation = 'source-over';
        const [sx, sy] = at(spotOn(v, this.t));
        const on = s.onVein && Math.hypot(sx - x - this.laser.x * radius, sy - y - this.laser.y * radius) <= radius * (CRACK.spotReach + 0.1);
        this.shine(to, sx, sy, radius * (on ? 0.42 : 0.3), HOT, 0.95);
        ctx.globalAlpha = 0.75;
        this.circle(to, sx, sy, Math.max(18 / zoom, radius * 0.15) * (this.calm ? 1 : 1 + Math.sin(this.t * 6) * 0.08), HOT, 2);
        ctx.globalAlpha = 1;
      }
    }
    const p = snap.player;
    if (!s.core && !s.cut && this.inReach(snap)) {
      const [lx, ly] = [x + this.laser.x * radius, y + this.laser.y * radius];
      const nose = (HULLS[p.hullId]?.gunAt ?? 8) * 0.8;
      const [nx, ny] = [p.x + Math.cos(p.angle) * nose, p.y + Math.sin(p.angle) * nose];
      ctx.globalCompositeOperation = 'lighter';
      ctx.strokeStyle = LASER;
      ctx.lineCap = 'round';
      for (const [px, alpha] of [[14, 0.12], [7, 0.3], [2.6, 1]]) {
        ctx.globalAlpha = alpha;
        ctx.lineWidth = ((this.finger ? px : px * 0.55) * (this.calm ? 1 : 0.85 + Math.random() * 0.3)) / zoom;
        ctx.beginPath();
        ctx.moveTo(nx, ny);
        ctx.lineTo(lx, ly);
        ctx.stroke();
      }
      ctx.globalCompositeOperation = 'source-over';
      ctx.globalAlpha = 1;
      this.shine(to, lx, ly, s.onVein ? 7 : 4, s.onVein ? HOT : color);
    }
    // The heat of the laser, round the ship.
    const heat = s.heat ?? 0;
    const round = (HULLS[p.hullId]?.length ?? 24) * 0.5 + 6;
    this.circle(to, p.x, p.y, round, 'rgba(255, 255, 255, 0.12)', 5);
    if (heat > 0.01) this.circle(to, p.x, p.y, round, s.cut ? '#e05a4f' : heat > 0.72 ? '#ff9a5c' : '#e5a445', 5, Math.min(1, heat));
    ctx.restore();
  }

  private drawBreak(snap: SimStateSnapshot, s: DigState, to: Painter): void {
    const { ctx, zoom } = to;
    const { color, x, y, radius } = this.asteroid;
    if (!s.near) to.rock(x, y, radius, 0);
    ctx.save();
    for (const b of this.bits.values()) {
      if (b.left < 3 && Math.floor(b.left * 6) % 2) continue; // about to fade
      this.shine(to, b.x, b.y, b.core ? 9 : 5, b.core ? '#ffb45c' : color, 0.85);
      to.rock(b.x, b.y, b.core ? 4 : 2.4, b.id + b.left * 1.5);
      if (b.core) this.shine(to, b.x, b.y, 4.5, '#fff3d6');
    }
    for (const r of this.rocks.values()) {
      to.rock(r.x, r.y, r.radius, r.turn + r.id);
      for (const w of r.weak) {
        const a = r.turn + w.angle;
        const [wx, wy] = [r.x + Math.cos(a) * r.radius * WEAK_AT, r.y + Math.sin(a) * r.radius * WEAK_AT];
        const size = (r.id ? 8 : 11) / zoom;
        this.shine(to, wx, wy, size * 2.2, HOT, 0.9);
        this.circle(to, wx, wy, size, 'rgba(255, 255, 255, 0.2)', 2.5);
        this.circle(to, wx, wy, size, HOT, 2.5, Math.max(0, w.left));
      }
    }
    // An arrow to the asteroid or its pieces, when they are out of sight.
    const p = snap.player;
    const near = [...this.rocks.values(), ...this.bits.values()].sort((a, b) => Math.hypot(a.x - p.x, a.y - p.y) - Math.hypot(b.x - p.x, b.y - p.y))[0];
    if (s.near && near && Math.hypot(near.x - p.x, near.y - p.y) > BREAK.reach) {
      const a = Math.atan2(near.y - p.y, near.x - p.x);
      ctx.translate(p.x + Math.cos(a) * 55, p.y + Math.sin(a) * 55);
      ctx.rotate(a);
      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.moveTo(11 / zoom, 0);
      ctx.lineTo(-7 / zoom, 8 / zoom);
      ctx.lineTo(-7 / zoom, -8 / zoom);
      ctx.fill();
    }
    ctx.restore();
  }
}
