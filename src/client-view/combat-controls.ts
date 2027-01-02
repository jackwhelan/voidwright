import { HULLS } from '../sim-core/catalog';
import { isHeavy } from '../sim-core/ships';
import type { DroneEntity, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { closedTo } from './strongholds-ui';

/** Commands are spaced out, because the server limits how many a player may send. */
const SEND_EVERY_MS = 90;
const STICK_RADIUS = 52;
const DEAD_ZONE = 0.25;
/** A touch this short and this still is a tap, which picks a drone. */
const TAP_MS = 300;
const TAP_PX = 14;
/** How far from a drone a tap may be, in pixels. */
const TAP_REACH_PX = 44;

interface Vec {
  x: number;
  y: number;
}

/** One thumbstick. It appears under the thumb and reports a direction of length 0 to 1. */
export class Stick {
  value: Vec = { x: 0, y: 0 };
  private pointerId: number | null = null;
  private origin: Vec = { x: 0, y: 0 };

  constructor(private el: HTMLElement) {}

  owns(e: PointerEvent): boolean {
    return e.pointerId === this.pointerId;
  }

  press(e: PointerEvent): void {
    if (this.pointerId !== null) return;
    this.pointerId = e.pointerId;
    this.origin = { x: e.clientX, y: e.clientY };
    const box = this.el.parentElement!.getBoundingClientRect();
    this.el.style.left = `${e.clientX - box.left - STICK_RADIUS}px`;
    this.el.style.top = `${e.clientY - box.top - STICK_RADIUS}px`;
    this.move(e);
  }

  move(e: PointerEvent): void {
    const dx = (e.clientX - this.origin.x) / STICK_RADIUS;
    const dy = (e.clientY - this.origin.y) / STICK_RADIUS;
    const len = Math.max(1, Math.hypot(dx, dy));
    this.value = { x: dx / len, y: dy / len };
    this.drawKnob();
  }

  release(): void {
    this.pointerId = null;
    this.value = { x: 0, y: 0 };
    this.el.style.left = '';
    this.el.style.top = '';
    this.drawKnob();
  }

  get pushed(): boolean {
    return Math.hypot(this.value.x, this.value.y) > DEAD_ZONE;
  }

  private drawKnob(): void {
    const knob = this.el.firstElementChild as HTMLElement;
    knob.style.transform = `translate(${this.value.x * STICK_RADIUS}px, ${this.value.y * STICK_RADIUS}px)`;
  }
}

/**
 * Combat mode: mouse aiming on a computer, two thumbsticks on a touch screen.
 * A heavy ship keeps its course when the stick is let go, and its guns follow a drone that was tapped or clicked.
 */
export class CombatControls {
  active = false;
  angle = 0;
  firing = false;
  private layer = document.getElementById('combat-layer')!;
  private steer = new Stick(document.getElementById('stick-steer')!);
  private aim = new Stick(document.getElementById('stick-aim')!);
  private mouse: Vec | null = null;
  private snap: SimStateSnapshot | null = null;
  private heavy = false;
  /** The drone that the guns of a heavy ship follow. */
  private followId = '';
  private tap: { id: number; x: number; y: number; at: number } | null = null;
  private stop = document.getElementById('btn-helm-stop') as HTMLButtonElement;
  private brace = document.getElementById('btn-brace') as HTMLButtonElement;
  private fire = document.getElementById('btn-fire') as HTMLButtonElement;
  private sent = { angle: NaN, firing: false, at: 0, targetId: '' };
  private sentThrust = { x: 0, y: 0, at: 0 };

  constructor(
    private dispatch: (cmd: SimCommand) => void,
    private toWorld: (clientX: number, clientY: number) => Vec,
    private zoom: () => number,
  ) {
    const layer = this.layer;
    layer.addEventListener('contextmenu', (e) => e.preventDefault());
    layer.addEventListener('pointerdown', (e) => {
      e.preventDefault();
      if (e.pointerType === 'mouse') {
        this.mouse = { x: e.clientX, y: e.clientY };
        if (e.button === 0) {
          this.firing = true;
          if (this.heavy) this.followId = this.droneAt(e.clientX, e.clientY);
        }
        return;
      }
      layer.setPointerCapture(e.pointerId);
      this.tap = { id: e.pointerId, x: e.clientX, y: e.clientY, at: performance.now() };
      const box = layer.getBoundingClientRect();
      (e.clientX - box.left < box.width / 2 ? this.steer : this.aim).press(e);
    });
    layer.addEventListener('pointermove', (e) => {
      if (e.pointerType === 'mouse') this.mouse = { x: e.clientX, y: e.clientY };
      for (const s of [this.steer, this.aim]) if (s.owns(e)) s.move(e);
    });
    const release = (e: PointerEvent) => {
      if (e.pointerType === 'mouse') this.firing = false;
      const tap = this.tap?.id === e.pointerId ? this.tap : null;
      if (tap) {
        this.tap = null;
        const still = Math.hypot(e.clientX - tap.x, e.clientY - tap.y) < TAP_PX;
        if (this.heavy && e.type === 'pointerup' && still && performance.now() - tap.at < TAP_MS) this.followId = this.droneAt(tap.x, tap.y) || this.followId;
      }
      // A heavy ship keeps the last course the stick showed, however quickly it was let go.
      const { x, y } = this.steer.value;
      if (this.heavy && this.active && this.steer.owns(e) && this.steer.pushed) this.setCourse(+x.toFixed(1), +y.toFixed(1));
      for (const s of [this.steer, this.aim]) if (s.owns(e)) s.release();
    };
    window.addEventListener('pointerup', release);
    window.addEventListener('pointercancel', release);
    window.addEventListener('blur', () => this.letGo());

    // The buttons must not reach the thumbsticks under them.
    for (const b of [this.stop, this.brace, this.fire]) b.addEventListener('pointerdown', (e) => e.stopPropagation());
    // A second finger makes no click, so they act when pressed. A click without a press comes from the keyboard.
    const press = (b: HTMLElement, act: () => void) => {
      b.addEventListener('pointerdown', act);
      b.addEventListener('click', (e) => e.detail === 0 && act());
    };
    press(this.stop, () => this.setCourse(0, 0));
    press(this.brace, () => this.dispatch({ type: 'BRACE' }));
    this.fire.addEventListener('pointerdown', (e) => {
      this.fire.setPointerCapture(e.pointerId);
      this.firing = true;
      this.followInReach();
    });
    for (const type of ['pointerup', 'pointercancel', 'lostpointercapture']) this.fire.addEventListener(type, () => (this.firing = false));
  }

  /** Enters combat mode, engaging a drone if there is one to engage. */
  enter(snap: SimStateSnapshot, targetId?: string): void {
    const p = snap.player;
    this.snap = snap;
    this.heavy = isHeavy(p.hullId);
    const target = snap.activeSystem.drones.find((d) => d.id === targetId) ?? this.nearest();
    // A new order would cancel a jump that is charging.
    // A heavy ship is also steered from here in peace.
    if (target && (targetId || (!p.jumpSpool && !this.heavy))) this.dispatch({ type: 'ATTACK', targetId: target.id });
    if (this.heavy && targetId && target) this.followId = target.id;
    if (this.active) return;
    if (!targetId) this.followId = '';
    this.active = true;
    this.mouse = null;
    this.angle = target ? Math.atan2(target.y - p.y, target.x - p.x) : p.angle;
    this.sent = { angle: NaN, firing: false, at: 0, targetId: '' };
    this.show();
  }

  leave(): void {
    if (!this.active) return;
    this.letGo();
    this.active = false;
    const p = this.snap?.player;
    if (this.heavy && p?.order.type === 'ATTACK' && !p.jumpSpool) this.dispatch({ type: 'STOP' });
    else if (this.heavy ? p?.helm && !p.jumpTransit && !p.dockedStationId : this.sentThrust.x || this.sentThrust.y) this.setCourse(0, 0); // nobody is at the helm
    this.sentThrust = { x: 0, y: 0, at: 0 };
    this.dispatch({ type: 'AIM', angle: null, firing: false });
    this.show();
  }

  /** Call every frame. Sends what changed. */
  update(snap: SimStateSnapshot, now: number): void {
    if (!this.active) return;
    const p = snap.player;
    this.snap = snap;
    if (p.dockedStationId || p.jumpTransit) {
      this.leave();
      return;
    }
    if (this.heavy !== isHeavy(p.hullId)) {
      this.heavy = !this.heavy;
      this.followId = '';
      this.show();
    }
    if (this.heavy) this.drawButtons(snap);
    if (this.aim.pushed) this.followId = '';
    // The server goes on to the next drone when one is gone.
    else if (this.followId && this.sent.targetId === this.followId && !snap.activeSystem.drones.some((d) => d.id === this.followId)) {
      this.followId = this.sent.targetId = p.aim?.targetId ?? '';
    }
    // Without a mouse to aim with, the guns turn to whatever hunts the ship.
    if (this.heavy && !this.mouse && !this.aim.pushed && !this.followId) {
      const near = this.nearest();
      if (near && Math.hypot(near.x - p.x, near.y - p.y) <= near.aggroRange) this.followId = near.id;
    }
    if (this.heavy && !this.mouse && this.firing) this.followInReach();
    if (this.followId) this.angle = p.aim?.targetId === this.followId ? p.aim.angle : this.angle;
    else if (this.aim.pushed) this.angle = Math.atan2(this.aim.value.y, this.aim.value.x);
    else if (this.mouse) {
      const at = this.toWorld(this.mouse.x, this.mouse.y);
      const ahead = HULLS[p.hullId]?.gunAt ?? 0;
      this.angle = Math.atan2(at.y - p.y - Math.sin(p.angle) * ahead, at.x - p.x - Math.cos(p.angle) * ahead);
    }
    const firing = this.firing || this.aim.pushed;
    const since = now - this.sent.at;
    const lost = !p.aim && since > 1000; // the server forgets the aim when a connection drops
    if (firing !== this.sent.firing || lost || this.followId !== this.sent.targetId || (since > SEND_EVERY_MS && !this.followId && Math.abs(this.angle - this.sent.angle) > 0.01) || Number.isNaN(this.sent.angle)) {
      this.sent = { angle: this.angle, firing, at: now, targetId: this.followId };
      this.dispatch({ type: 'AIM', angle: this.angle, firing, ...(this.followId ? { targetId: this.followId } : {}) });
    }

    const want = this.steer.pushed ? { x: +this.steer.value.x.toFixed(1), y: +this.steer.value.y.toFixed(1) } : { x: 0, y: 0 };
    if (this.heavy && !this.steer.pushed) {
      this.sentThrust = { x: 0, y: 0, at: this.sentThrust.at }; // it holds its course, until the stick is pushed again
      return;
    }
    const t = this.sentThrust;
    if ((want.x !== t.x || want.y !== t.y) && now - t.at > SEND_EVERY_MS) this.setCourse(want.x, want.y);
  }

  private setCourse(x: number, y: number): void {
    this.sentThrust = { x, y, at: performance.now() };
    this.dispatch({ type: 'MANUAL_THRUST', x, y });
  }

  private nearest(): DroneEntity | undefined {
    if (!this.snap) return undefined;
    const p = this.snap.player;
    return this.snap.activeSystem.drones.filter((d) => !closedTo(d, p.hullId)).sort((a, b) => Math.hypot(a.x - p.x, a.y - p.y) - Math.hypot(b.x - p.x, b.y - p.y))[0];
  }

  /** While the Fire button is held, guns that follow nothing, or something out of their reach, take the nearest drone they can hit. */
  private followInReach(): void {
    if (!this.snap) return;
    const { player: p, stats, activeSystem } = this.snap;
    const hits = (d: DroneEntity | undefined) => d && Math.hypot(d.x - p.x, d.y - p.y) <= stats.weaponRange;
    const near = this.nearest();
    if (near && hits(near) && !hits(activeSystem.drones.find((d) => d.id === this.followId))) this.followId = near.id;
  }

  /** The drone under a finger or the mouse, or nothing. */
  private droneAt(clientX: number, clientY: number): string {
    const at = this.toWorld(clientX, clientY);
    let [id, best] = ['', TAP_REACH_PX / this.zoom()];
    for (const d of this.snap?.activeSystem.drones ?? []) {
      if (closedTo(d, this.snap!.player.hullId)) continue;
      const away = Math.hypot(d.x - at.x, d.y - at.y);
      if (away < best) [id, best] = [d.id, away];
    }
    return id;
  }

  private drawButtons(snap: SimStateSnapshot): void {
    const { brace = 0, braceWait = 0, helm } = snap.player;
    const text = brace > 0 ? `Bracing ${Math.ceil(brace)}` : braceWait > 0 ? `Brace in ${Math.ceil(braceWait)}` : 'Brace';
    if (this.brace.textContent !== text) this.brace.textContent = text;
    this.brace.disabled = braceWait > 0;
    this.brace.classList.toggle('on', brace > 0);
    this.stop.disabled = !helm;
  }

  private letGo(): void {
    this.tap = null;
    this.firing = false;
    this.steer.release();
    this.aim.release();
  }

  private show(): void {
    this.layer.classList.toggle('hidden', !this.active);
    document.body.classList.toggle('combat-mode', this.active);
    document.body.classList.toggle('helm-mode', this.active && this.heavy);
  }
}
