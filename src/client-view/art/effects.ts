import { DRONE_TYPES } from '../../sim-core/drones';
import { flyers } from '../../sim-core/queries';
import type { SimStateSnapshot } from '../../sim-core/types';
import type { Art } from './art';
import { sizeOf } from './ship-hulls';

interface Spark {
  kind: 'glow' | 'spark' | 'ring' | 'plate' | 'smoke';
  x: number;
  y: number;
  vx: number;
  vy: number;
  age: number;
  life: number;
  size: number;
  color: string;
  turn: number;
}

interface Seen {
  x: number;
  y: number;
  hull: number;
  shield: number;
  maxHull: number;
  radius: number;
}

interface Trail {
  color: string;
  width: number;
  /** x, y and time of each point, oldest first. */
  points: [number, number, number][];
}

interface ShieldHit {
  id: string;
  angle: number;
  age: number;
}

const SHIELD = '#5de0d6';
const HULL = '#ffb072';
const FIRE = '#ff8a4a';
const JUMP = '#8ff3ff';
const DRONE_ENGINE = '#ff5a48';
const TRAIL_SEC = 0.45;
const SHIELD_SEC = 0.35;
/** Things that moved further than this between two frames jumped, and were not flown there. */
const LEAP = 260;

/**
 * Flashes, sparks, explosions and engine trails. All of it is worked out from what
 * changed between two frames, so the server sends nothing for it.
 */
export class Effects {
  /** No shake and softer flashes. */
  calm = false;
  private systemId = '';
  private last = 0;
  private sparks: Spark[] = [];
  private seen = new Map<string, Seen>();
  private pilots = new Set<string>();
  private systemSince = 0;
  private shots = new Set<string>();
  private trails = new Map<string, Trail>();
  private shieldHits: ShieldHit[] = [];
  private shake = 0;

  update(snap: SimStateSnapshot, now: number, amount: number): void {
    const dt = Math.min(0.1, Math.max(0, (now - this.last) / 1000));
    this.last = now;
    const sys = snap.activeSystem;
    const fresh = sys.star.id !== this.systemId;
    if (fresh) {
      this.systemId = sys.star.id;
      this.systemSince = now;
      this.sparks = [];
      this.seen.clear();
      this.trails.clear();
      this.shieldHits = [];
      this.shake = 0;
      this.shots = new Set(sys.projectiles.map((p) => p.id));
    }

    for (const s of this.sparks) {
      s.age += dt;
      s.x += s.vx * dt;
      s.y += s.vy * dt;
      const drag = Math.exp(-2.4 * dt);
      s.vx *= drag;
      s.vy *= drag;
    }
    this.sparks = this.sparks.filter((s) => s.age < s.life);
    for (const h of this.shieldHits) h.age += dt;
    this.shieldHits = this.shieldHits.filter((h) => h.age < SHIELD_SEC);
    this.shake *= Math.exp(-9 * dt);

    const p = snap.player;
    const next = new Map<string, Seen>();
    const watch = (id: string, thing: Seen) => {
      const was = this.seen.get(id);
      next.set(id, thing);
      this.burn(thing, dt, amount);
      if (!was || Math.hypot(thing.x - was.x, thing.y - was.y) > LEAP) return;
      const hull = was.hull - thing.hull;
      const shield = was.shield - thing.shield;
      if (hull > 0.5) this.hit(thing, HULL, Math.min(1, hull / 40), amount);
      else if (shield > 0.5) this.shieldHit(id, thing, snap, amount);
      if (id === 'me') this.shake = Math.max(this.shake, Math.min(7, ((hull > 0 ? hull * 1.6 : 0) + Math.max(0, shield)) / 9));
    };

    for (const d of sys.drones) {
      watch(d.id, { x: d.x, y: d.y, hull: d.hull, shield: d.shield, maxHull: d.maxHull, radius: DRONE_TYPES[d.variant].radius });
      this.follow(d.id, d.x, d.y, d.vx, d.vy, DRONE_ENGINE, d.variant === 'carrier' ? 14 : 5, now);
    }
    if (!p.dockedStationId && !p.jumpTransit) {
      watch('me', { x: p.x, y: p.y, hull: p.hull, shield: p.shield, maxHull: snap.stats.maxHull, radius: 14 * sizeOf(p.hullId) });
      this.follow('me', p.x, p.y, p.vx, p.vy, SHIELD, 6 * sizeOf(p.hullId), now);
    }
    for (const peer of flyers(snap)?.peers ?? []) {
      if (peer.dockedStationId) continue;
      const id = `peer:${peer.playerId}`;
      watch(id, { x: peer.x, y: peer.y, hull: peer.hull, shield: peer.shield, maxHull: peer.maxHull, radius: 14 * sizeOf(peer.hullId) });
      this.follow(id, peer.x, peer.y, peer.vx, peer.vy, '#e5a445', 6 * sizeOf(peer.hullId), now);
    }

    // Other pilots who come or go by jump. Those who dock stay in the list.
    const pilots = new Set((flyers(snap)?.peers ?? []).map((peer) => `peer:${peer.playerId}`));
    if (now - this.systemSince > 1500) {
      for (const id of pilots) if (!this.pilots.has(id) && next.has(id)) this.jump(next.get(id)!.x, next.get(id)!.y, amount);
      for (const id of this.pilots) if (!pilots.has(id) && this.seen.has(id)) this.jump(this.seen.get(id)!.x, this.seen.get(id)!.y, amount);
    }
    this.pilots = pilots;

    // A drone that is gone was destroyed, unless it was unharmed and left nothing behind.
    if (!fresh) {
      for (const [id, was] of this.seen) {
        if (next.has(id) || id === 'me' || id.startsWith('peer:')) continue;
        if (was.hull > was.maxHull * 0.6 && !sys.wrecks.some((w) => Math.hypot(w.x - was.x, w.y - was.y) < 60)) continue;
        this.explode(was.x, was.y, was.radius / 16, amount);
        const away = Math.hypot(p.x - was.x, p.y - was.y);
        if (away < 500) this.shake = Math.max(this.shake, (was.radius / 10) * (1 - away / 500) * 2);
      }
    }
    this.seen = next;

    const shots = new Set<string>();
    for (const shot of sys.projectiles) {
      shots.add(shot.id);
      if (this.shots.has(shot.id) || shot.kind === 'mine') continue;
      this.add({ kind: 'glow', x: shot.x, y: shot.y, vx: 0, vy: 0, life: 0.09, size: shot.kind === 'railgun' ? 26 : 17, color: shot.color });
    }
    this.shots = shots;

    for (const [id, t] of this.trails) {
      while (t.points.length && now - t.points[0][2] > TRAIL_SEC * 1000) t.points.shift();
      if (!t.points.length) this.trails.delete(id);
    }
  }

  /** How far the view is knocked aside, in world units. */
  offset(now: number): { x: number; y: number } {
    if (this.calm || this.shake < 0.2) return { x: 0, y: 0 };
    return { x: Math.sin(now * 0.071) * this.shake, y: Math.cos(now * 0.093) * this.shake };
  }

  drawTrails(ctx: CanvasRenderingContext2D, now: number): void {
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    ctx.lineCap = 'round';
    for (const { points, color, width } of this.trails.values()) {
      ctx.strokeStyle = color;
      for (let i = 1; i < points.length; i++) {
        const left = 1 - (now - points[i][2]) / (TRAIL_SEC * 1000);
        if (left <= 0) continue;
        ctx.globalAlpha = left * left * 0.6;
        ctx.lineWidth = width * (0.25 + left * 0.75);
        ctx.beginPath();
        ctx.moveTo(points[i - 1][0], points[i - 1][1]);
        ctx.lineTo(points[i][0], points[i][1]);
        ctx.stroke();
      }
    }
    ctx.restore();
  }

  drawSparks(ctx: CanvasRenderingContext2D, art: Art): void {
    if (!this.sparks.length && !this.shieldHits.length) return;
    ctx.save();
    for (const s of this.sparks) {
      const a = s.age / s.life;
      const left = 1 - a;
      ctx.globalCompositeOperation = s.kind === 'plate' || s.kind === 'smoke' ? 'source-over' : 'lighter';
      ctx.globalAlpha = s.kind === 'glow' ? left * left * (this.calm ? 0.6 : 1) : left;
      if (s.kind === 'glow') {
        const r = s.size * (0.7 + a * 0.6);
        ctx.drawImage(art.glow(s.color), s.x - r, s.y - r, r * 2, r * 2);
      } else if (s.kind === 'smoke') {
        const r = s.size * (0.5 + a * 1.3);
        ctx.globalAlpha = Math.min(1, a * 6) * left * 0.7;
        ctx.drawImage(art.smoke(), s.x - r, s.y - r, r * 2, r * 2);
      } else if (s.kind === 'ring') {
        ctx.strokeStyle = s.color;
        ctx.lineWidth = 0.6 + 3 * left;
        ctx.beginPath();
        ctx.arc(s.x, s.y, s.size * (0.15 + 0.85 * Math.sqrt(a)), 0, Math.PI * 2);
        ctx.stroke();
      } else if (s.kind === 'spark') {
        ctx.strokeStyle = s.color;
        ctx.lineWidth = s.size;
        ctx.beginPath();
        ctx.moveTo(s.x, s.y);
        ctx.lineTo(s.x - s.vx * 0.05, s.y - s.vy * 0.05);
        ctx.stroke();
      } else {
        ctx.translate(s.x, s.y);
        ctx.rotate(s.turn * s.age);
        ctx.fillStyle = s.color;
        ctx.fillRect(-s.size, -s.size * 0.35, s.size * 2, s.size * 0.7);
        ctx.rotate(-s.turn * s.age);
        ctx.translate(-s.x, -s.y);
      }
    }
    ctx.globalCompositeOperation = 'lighter';
    ctx.strokeStyle = SHIELD;
    for (const h of this.shieldHits) {
      const at = this.seen.get(h.id);
      if (!at) continue;
      const a = h.age / SHIELD_SEC;
      ctx.globalAlpha = (1 - a) * 0.85;
      ctx.lineWidth = 1 + 2.4 * (1 - a);
      const spread = 0.5 + a * 1.1;
      ctx.beginPath();
      ctx.arc(at.x, at.y, at.radius * 1.35 + 3, h.angle - spread, h.angle + spread);
      ctx.stroke();
    }
    ctx.restore();
  }

  /** The burst of light where a ship leaves or enters a system by jump. */
  jump(x: number, y: number, amount: number): void {
    this.add({ kind: 'glow', x, y, vx: 0, vy: 0, life: 0.6, size: 90, color: JUMP });
    this.add({ kind: 'ring', x, y, vx: 0, vy: 0, life: 0.7, size: 120, color: JUMP });
    this.spray(x, y, Math.round(22 * amount), 320, JUMP, 1.4, 0.6);
  }

  private add(s: Omit<Spark, 'age' | 'turn'>): void {
    if (this.sparks.length > 400) this.sparks.shift();
    this.sparks.push({ ...s, age: 0, turn: (Math.random() - 0.5) * 16 });
  }

  private spray(x: number, y: number, count: number, speed: number, color: string, size: number, life: number, kind: 'spark' | 'plate' = 'spark'): void {
    for (let i = 0; i < count; i++) {
      const a = Math.random() * Math.PI * 2;
      const v = speed * (0.3 + Math.random() * 0.9);
      this.add({ kind, x, y, vx: Math.cos(a) * v, vy: Math.sin(a) * v, life: life * (0.5 + Math.random() * 0.7), size, color });
    }
  }

  private hit(at: Seen, color: string, force: number, amount: number): void {
    const a = Math.random() * Math.PI * 2;
    const x = at.x + Math.cos(a) * at.radius * 0.5;
    const y = at.y + Math.sin(a) * at.radius * 0.5;
    this.add({ kind: 'glow', x, y, vx: 0, vy: 0, life: 0.16, size: 10 + 14 * force, color });
    this.spray(x, y, Math.round((2 + 5 * force) * amount), 130, color, 1.4, 0.35);
  }

  /** Anything below half its hull smokes, and below a quarter it burns. */
  private burn(at: Seen, dt: number, amount: number): void {
    const left = at.maxHull > 0 ? at.hull / at.maxHull : 1;
    if (left >= 0.5 || at.hull <= 0) return;
    const bad = left < 0.25;
    const some = () => (Math.random() - 0.5) * at.radius;
    if (Math.random() < dt * (bad ? 14 : 7) * amount) {
      this.add({ kind: 'smoke', x: at.x + some(), y: at.y + some(), vx: some() * 0.8, vy: some() * 0.8, life: 0.9 + Math.random() * 0.8, size: at.radius * (bad ? 0.75 : 0.5), color: '' });
    }
    if (Math.random() < dt * (bad ? 5 : 1.2) * amount) this.spray(at.x + some(), at.y + some(), 3, 80, HULL, 1.2, 0.35);
    if (bad && Math.random() < dt * 9 * amount) {
      this.add({ kind: 'glow', x: at.x + some() * 0.7, y: at.y + some() * 0.7, vx: 0, vy: 0, life: 0.3, size: at.radius * 0.6, color: FIRE });
    }
  }

  /** The shield lights up on the side of the nearest enemy, where the shot most likely came from. */
  private shieldHit(id: string, at: Seen, snap: SimStateSnapshot, amount: number): void {
    if (this.shieldHits.some((h) => h.id === id && h.age < 0.08)) return;
    const mine = id === 'me' || id.startsWith('peer:');
    const from: { x: number; y: number }[] = mine ? snap.activeSystem.drones : [snap.player, ...(flyers(snap)?.peers ?? [])];
    let best: { x: number; y: number } | null = null;
    let reach = 900;
    for (const f of from) {
      const d = Math.hypot(f.x - at.x, f.y - at.y);
      if (d < reach) [best, reach] = [f, d];
    }
    const angle = best ? Math.atan2(best.y - at.y, best.x - at.x) : Math.random() * Math.PI * 2;
    this.shieldHits.push({ id, angle, age: 0 });
    this.spray(at.x + Math.cos(angle) * at.radius * 1.4, at.y + Math.sin(angle) * at.radius * 1.4, Math.round(2 * amount), 90, SHIELD, 1.2, 0.25);
  }

  private explode(x: number, y: number, big: number, amount: number): void {
    this.add({ kind: 'glow', x, y, vx: 0, vy: 0, life: 0.55, size: 62 * big, color: FIRE });
    if (!this.calm) this.add({ kind: 'glow', x, y, vx: 0, vy: 0, life: 0.18, size: 80 * big, color: '#ffffff' });
    this.add({ kind: 'ring', x, y, vx: 0, vy: 0, life: 0.6, size: 78 * big, color: '#ffc09a' });
    for (let i = 0; i < 5 * amount; i++) {
      const a = Math.random() * Math.PI * 2;
      this.add({ kind: 'glow', x: x + Math.cos(a) * 12 * big, y: y + Math.sin(a) * 12 * big, vx: Math.cos(a) * 40, vy: Math.sin(a) * 40, life: 0.5 + Math.random() * 0.5, size: 22 * big, color: FIRE });
    }
    this.spray(x, y, Math.round(26 * amount * Math.sqrt(big)), 230 * Math.sqrt(big), '#ffcf9e', 1.8, 0.8);
    this.spray(x, y, Math.round(7 * amount * big), 90, '#7a332f', 3.4 * Math.sqrt(big), 1.3, 'plate');
  }

  private follow(id: string, x: number, y: number, vx: number, vy: number, color: string, width: number, now: number): void {
    const speed = Math.hypot(vx, vy);
    let t = this.trails.get(id);
    if (speed < 18) return;
    if (!t) this.trails.set(id, (t = { color, width, points: [] }));
    const back = id === 'me' || id.startsWith('peer:') ? width * 2.5 : width * 2;
    const at: [number, number, number] = [x - (vx / speed) * back, y - (vy / speed) * back, now];
    const end = t.points[t.points.length - 1];
    if (end && Math.hypot(end[0] - at[0], end[1] - at[1]) > LEAP) t.points = [];
    if (!end || now - end[2] > 24) t.points.push(at);
  }
}
