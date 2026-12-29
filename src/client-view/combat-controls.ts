import type { SimCommand, SimStateSnapshot } from '../sim-core/types';

/** Commands are spaced out, because the server limits how many a player may send. */
const SEND_EVERY_MS = 90;
const STICK_RADIUS = 52;
const DEAD_ZONE = 0.25;

interface Vec {
  x: number;
  y: number;
}

/** One thumbstick. It appears under the thumb and reports a direction of length 0 to 1. */
class Stick {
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

/** Combat mode: mouse aiming on a computer, two thumbsticks on a touch screen. */
export class CombatControls {
  active = false;
  angle = 0;
  firing = false;
  private layer = document.getElementById('combat-layer')!;
  private steer = new Stick(document.getElementById('stick-steer')!);
  private aim = new Stick(document.getElementById('stick-aim')!);
  private mouse: Vec | null = null;
  private sent = { angle: NaN, firing: false, at: 0 };
  private sentThrust = { x: 0, y: 0, at: 0 };

  constructor(
    private dispatch: (cmd: SimCommand) => void,
    private toWorld: (clientX: number, clientY: number) => Vec,
  ) {
    const layer = this.layer;
    layer.addEventListener('contextmenu', (e) => e.preventDefault());
    layer.addEventListener('pointerdown', (e) => {
      e.preventDefault();
      if (e.pointerType === 'mouse') {
        this.mouse = { x: e.clientX, y: e.clientY };
        if (e.button === 0) this.firing = true;
        return;
      }
      layer.setPointerCapture(e.pointerId);
      const box = layer.getBoundingClientRect();
      (e.clientX - box.left < box.width / 2 ? this.steer : this.aim).press(e);
    });
    layer.addEventListener('pointermove', (e) => {
      if (e.pointerType === 'mouse') this.mouse = { x: e.clientX, y: e.clientY };
      for (const s of [this.steer, this.aim]) if (s.owns(e)) s.move(e);
    });
    const release = (e: PointerEvent) => {
      if (e.pointerType === 'mouse') this.firing = false;
      for (const s of [this.steer, this.aim]) if (s.owns(e)) s.release();
    };
    window.addEventListener('pointerup', release);
    window.addEventListener('pointercancel', release);
    window.addEventListener('blur', () => this.letGo());
  }

  /** Enters combat mode, engaging a drone if there is one to engage. */
  enter(snap: SimStateSnapshot, targetId?: string): void {
    const p = snap.player;
    const drones = snap.activeSystem.drones;
    const target =
      drones.find((d) => d.id === targetId) ??
      [...drones].sort((a, b) => Math.hypot(a.x - p.x, a.y - p.y) - Math.hypot(b.x - p.x, b.y - p.y))[0];
    // A new order would cancel a jump that is charging.
    if (target && (targetId || !p.jumpSpool)) this.dispatch({ type: 'ATTACK', targetId: target.id });
    if (this.active) return;
    this.active = true;
    this.mouse = null;
    this.angle = target ? Math.atan2(target.y - p.y, target.x - p.x) : p.angle;
    this.sent = { angle: NaN, firing: false, at: 0 };
    this.show();
  }

  leave(): void {
    if (!this.active) return;
    this.letGo();
    this.active = false;
    if (this.sentThrust.x || this.sentThrust.y) this.dispatch({ type: 'MANUAL_THRUST', x: 0, y: 0 });
    this.sentThrust = { x: 0, y: 0, at: 0 };
    this.dispatch({ type: 'AIM', angle: null, firing: false });
    this.show();
  }

  /** Call every frame. Sends what changed. */
  update(snap: SimStateSnapshot, now: number): void {
    if (!this.active) return;
    const p = snap.player;
    if (p.dockedStationId || p.jumpTransit) {
      this.leave();
      return;
    }
    if (this.aim.pushed) this.angle = Math.atan2(this.aim.value.y, this.aim.value.x);
    else if (this.mouse) {
      const at = this.toWorld(this.mouse.x, this.mouse.y);
      this.angle = Math.atan2(at.y - p.y, at.x - p.x);
    }
    const firing = this.firing || this.aim.pushed;
    const since = now - this.sent.at;
    const lost = !p.aim && since > 1000; // the server forgets the aim when a connection drops
    if (firing !== this.sent.firing || lost || (since > SEND_EVERY_MS && Math.abs(this.angle - this.sent.angle) > 0.01) || Number.isNaN(this.sent.angle)) {
      this.sent = { angle: this.angle, firing, at: now };
      this.dispatch({ type: 'AIM', angle: this.angle, firing });
    }

    const want = this.steer.pushed ? { x: +this.steer.value.x.toFixed(1), y: +this.steer.value.y.toFixed(1) } : { x: 0, y: 0 };
    const t = this.sentThrust;
    if ((want.x !== t.x || want.y !== t.y) && now - t.at > SEND_EVERY_MS) {
      this.sentThrust = { ...want, at: now };
      this.dispatch({ type: 'MANUAL_THRUST', ...want });
    }
  }

  private letGo(): void {
    this.firing = false;
    this.steer.release();
    this.aim.release();
  }

  private show(): void {
    this.layer.classList.toggle('hidden', !this.active);
    document.body.classList.toggle('combat-mode', this.active);
  }
}
