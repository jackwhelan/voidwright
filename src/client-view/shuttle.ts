import type { ResourceId, SimStateSnapshot } from '../sim-core/types';
import { RULES } from '../sim-core/rules';
import { sizeOf } from './art/ship-hulls';
import { shuttleJob } from './haul-ui';

/** How long it flies up, hands over the goods and flies back, in ms. */
const UP = 2800;
const SWAP = 1500;
const DOWN = 2400;
/** Crates that change hands, and how long each is on its way, as a share of SWAP. */
const CRATES = 4;
const CRATE_TIME = 0.5;

interface Spot {
  x: number;
  y: number;
}

/** What to draw. Its places are those of the system. */
export interface ShuttleView extends Spot {
  angle: number;
  /** 0 on the ground, 1 beside the ship. */
  near: number;
  moving: boolean;
  crates: Spot[];
  resourceId: ResourceId;
}

const ease = (t: number) => t * t * (3 - 2 * t);

/** The shuttle that a colony without a Spaceport sends up to the pilot's ship. Only a picture: the server moves the goods. */
export class Shuttle {
  private phase: 'none' | 'up' | 'beside' | 'down' = 'none';
  private since = 0;
  private system = '';
  private planetId = '';
  /** From the middle of the planet: where the town is, and where the shuttle turned back. */
  private town: Spot = { x: 0, y: 0 };
  private left: Spot = { x: 0, y: 0 };
  /** What it came for, and how much of that was in the hold at the last look. */
  private job: { then: 'load' | 'deliver'; resourceId: ResourceId; held: number } | null = null;
  private goods: { toShip: boolean; resourceId: ResourceId; since: number | null } | null = null;

  /** Called for every frame. Null if there is none to see. */
  view(snap: SimStateSnapshot, now: number, calm: boolean): ShuttleView | null {
    const p = snap.player;
    if (this.system !== snap.currentSystemId || p.jumpTransit) {
      this.phase = 'none';
      this.job = this.goods = null;
      this.system = snap.currentSystemId;
    }
    const held = (id: ResourceId) => p.cargo[id] ?? 0;
    if (this.job && this.phase !== 'down') {
      const more = held(this.job.resourceId) - this.job.held;
      const toShip = this.job.then === 'load';
      if (toShip ? more > 0 : more < 0) this.goods = { toShip, resourceId: this.job.resourceId, since: null };
    }
    const call = shuttleJob(snap);
    if (call) this.job = { then: call.then, resourceId: call.resourceId, held: held(call.resourceId) };
    else if (this.job) this.job.held = held(this.job.resourceId);

    if (this.phase === 'none') {
      if (!call) {
        this.job = null;
        return null;
      }
      this.planetId = call.planetId;
      this.start(calm ? 'beside' : 'up', now);
    }
    const body = snap.activeSystem.planets.find((b) => b.id === this.planetId);
    if (!body || !this.job) {
      this.phase = 'none';
      return null;
    }
    const middle = { x: Math.cos(body.orbitAngle) * body.orbitRadius, y: Math.sin(body.orbitAngle) * body.orbitRadius };
    const ship = { x: p.x - middle.x, y: p.y - middle.y };
    const way = Math.atan2(ship.y, ship.x);
    if (this.phase === 'up' && this.since === now) this.town = { x: Math.cos(way - 1.1) * body.radius * RULES.map.planetSize * 0.45, y: Math.sin(way - 1.1) * body.radius * RULES.map.planetSize * 0.45 };
    // Beside the ship, towards the planet.
    const apart = 18 + 16 * sizeOf(p.hullId);
    const berth = { x: ship.x - Math.cos(way) * apart, y: ship.y - Math.sin(way) * apart };

    const length = this.phase === 'up' ? UP : DOWN;
    const t = Math.min(1, (now - this.since) / length);
    let at = berth;
    let angle = p.angle;
    let near = 1;
    if (this.phase === 'up') {
      near = ease(t);
      at = along(this.town, berth, near);
      angle = turn(heading(this.town, berth, near), p.angle, Math.max(0, (t - 0.75) * 4));
      if (!call && !this.goods) this.turnBack(at, now, calm); // the ship flew away
      else if (t >= 1) this.start('beside', now);
    } else if (this.phase === 'down') {
      near = 1 - ease(t);
      at = along(this.town, this.left, near);
      angle = heading(this.town, this.left, near) + Math.PI;
      if (t >= 1) {
        this.phase = 'none';
        return null;
      }
    }

    const crates: Spot[] = [];
    if (this.phase === 'beside') {
      if (this.goods) {
        this.goods.since ??= now;
        const done = (now - this.goods.since) / SWAP;
        for (let i = 0; i < CRATES && !calm; i++) {
          const k = (done - (i * (1 - CRATE_TIME)) / (CRATES - 1)) / CRATE_TIME;
          if (k <= 0 || k >= 1) continue;
          const over = ease(this.goods.toShip ? k : 1 - k);
          crates.push({ x: middle.x + berth.x + (ship.x - berth.x) * over, y: middle.y + berth.y + (ship.y - berth.y) * over });
        }
        if (done >= 1) this.goods = null;
      } else if (!call) this.turnBack(at, now, calm);
    }
    return { x: middle.x + at.x, y: middle.y + at.y, angle, near, moving: this.phase === 'up' || this.phase === 'down', crates, resourceId: this.goods?.resourceId ?? this.job.resourceId };
  }

  private start(phase: 'up' | 'beside' | 'down', now: number): void {
    this.phase = phase;
    this.since = now;
  }

  private turnBack(from: Spot, now: number, calm: boolean): void {
    this.left = from;
    this.start('down', calm ? now - DOWN : now);
  }
}

/** A bow from the ground to the ship. */
const bend = (a: Spot, b: Spot): Spot => ({ x: (a.x + b.x) / 2 + (b.y - a.y) * 0.35, y: (a.y + b.y) / 2 - (b.x - a.x) * 0.35 });
function along(a: Spot, b: Spot, t: number): Spot {
  const m = bend(a, b);
  const [p, q, r] = [(1 - t) ** 2, 2 * t * (1 - t), t * t];
  return { x: a.x * p + m.x * q + b.x * r, y: a.y * p + m.y * q + b.y * r };
}
function heading(a: Spot, b: Spot, t: number): number {
  const m = bend(a, b);
  return Math.atan2((m.y - a.y) * (1 - t) + (b.y - m.y) * t, (m.x - a.x) * (1 - t) + (b.x - m.x) * t);
}
const turn = (from: number, to: number, t: number) => from + Math.atan2(Math.sin(to - from), Math.cos(to - from)) * Math.min(1, t);
