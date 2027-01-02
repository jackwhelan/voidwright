import { RESOURCES } from '../sim-core/catalog';
import { RULES } from '../sim-core/rules';
import type { SimCommand, SimStateSnapshot } from '../sim-core/types';
import { Stick } from './combat-controls';
import type { DigView } from './dig-view';

const SEND_EVERY_MS = 90;
/** The server forgets an aim it has not heard of for a while. */
const SAY_AGAIN_MS = 1000;
const KEY = 'voidwright_mining';

/** Whether the pilot aims the laser in "Break and chase", as they last chose on this device. */
export function aimsByHand(): boolean {
  try {
    return window.localStorage.getItem(KEY) === 'aim';
  } catch {
    return false;
  }
}

function setAimsByHand(on: boolean): void {
  try {
    window.localStorage.setItem(KEY, on ? 'aim' : '');
  } catch {
    // It then lasts for this asteroid only.
  }
}

/** Fingers, mouse and the strip at the top while a pilot mines by hand. */
export class DigControls {
  active = false;
  private layer = document.getElementById('dig-layer')!;
  private head = document.getElementById('dig-head')!;
  private tipBox = document.getElementById('dig-tip')!;
  private aimButton = document.getElementById('dig-aim') as HTMLButtonElement;
  private steer = new Stick(document.getElementById('dig-steer')!);
  private aim = new Stick(document.getElementById('dig-stick-aim')!);
  private finger: { id: number; x: number; y: number } | null = null;
  private mouse: { x: number; y: number } | null = null;
  private snap: SimStateSnapshot | null = null;
  private sent = { on: false, distance: 0, angle: 0, at: 0 };
  private thrust = { x: 0, y: 0, at: 0 };
  private tapped = false;
  private moved = false;

  constructor(
    private view: DigView,
    private dispatch: (cmd: SimCommand) => void,
    private toWorld: (clientX: number, clientY: number) => { x: number; y: number },
  ) {
    const layer = this.layer;
    layer.addEventListener('contextmenu', (e) => e.preventDefault());
    layer.addEventListener('pointerdown', (e) => {
      e.preventDefault();
      const dig = this.view.state;
      if (e.pointerType === 'mouse' && e.button !== 0) return;
      if (!dig || dig.way === 'crack') {
        if (dig?.core) this.crack();
        else {
          this.finger = { id: e.pointerId, x: e.clientX, y: e.clientY };
          layer.setPointerCapture(e.pointerId);
        }
        return;
      }
      if (e.pointerType === 'mouse') return;
      layer.setPointerCapture(e.pointerId);
      const box = layer.getBoundingClientRect();
      (this.manual && e.clientX - box.left > box.width / 2 ? this.aim : this.steer).press(e);
    });
    layer.addEventListener('pointermove', (e) => {
      if (e.pointerType === 'mouse') this.mouse = { x: e.clientX, y: e.clientY };
      if (this.finger?.id === e.pointerId) this.finger = { id: e.pointerId, x: e.clientX, y: e.clientY };
      for (const s of [this.steer, this.aim]) if (s.owns(e)) s.move(e);
    });
    const release = (e: PointerEvent) => {
      if (this.finger?.id === e.pointerId) this.finger = null;
      for (const s of [this.steer, this.aim]) if (s.owns(e)) s.release();
    };
    window.addEventListener('pointerup', release);
    window.addEventListener('pointercancel', release);
    window.addEventListener('blur', () => this.letGo());
    document.getElementById('dig-stop')!.addEventListener('click', () => this.stop());
    this.aimButton.addEventListener('click', () => {
      const order = this.snap?.player.order;
      if (order?.type !== 'MINE' || order.way !== 'break') return;
      setAimsByHand(!order.manual);
      this.aim.release();
      this.dispatch({ type: 'MINE', targetId: order.targetId, way: 'break', manual: !order.manual });
    });
  }

  private get manual(): boolean {
    const order = this.snap?.player.order;
    return order?.type === 'MINE' && Boolean(order.manual);
  }

  stop(): void {
    this.dispatch({ type: 'STOP' });
  }

  /** Cracks the core. Also the space bar and Enter. */
  crack(): void {
    const ring = this.view.ring;
    if (!this.view.state?.core || this.tapped || ring > 1.1) return; // too early to be meant for the core
    this.tapped = true;
    this.dispatch({ type: 'CRACK_CORE', ring });
  }

  /** Call every frame. `shown` is false while something else has the screen. */
  update(snap: SimStateSnapshot, now: number, shown: boolean): void {
    this.snap = snap;
    const order = snap.player.order;
    const active = shown && order.type === 'MINE' && Boolean(order.way);
    if (active !== this.active) {
      this.active = active;
      this.letGo();
      this.layer.classList.toggle('hidden', !active);
      this.head.classList.toggle('hidden', !active);
      document.body.classList.toggle('dig-mode', active);
      if (!active) document.body.classList.remove('dig-break');
      this.moved = false;
    }
    if (!active || order.type !== 'MINE') {
      if (this.thrust.x || this.thrust.y) this.push(0, 0, now);
      return;
    }
    const breaking = order.way === 'break';
    this.layer.classList.toggle('is-break', breaking);
    document.body.classList.toggle('dig-break', breaking);
    this.layer.classList.toggle('is-manual', this.manual);
    const dig = this.view.state;
    if (!dig?.core) this.tapped = false;
    else this.finger = null;
    const since = now - this.sent.at;
    if (breaking) {
      const { x, y } = this.steer.value;
      const [sx, sy] = this.steer.pushed ? [+x.toFixed(1), +y.toFixed(1)] : [0, 0];
      if ((sx !== this.thrust.x || sy !== this.thrust.y) && now - this.thrust.at > SEND_EVERY_MS) this.push(sx, sy, now);
      if (this.manual) {
        const at = !this.aim.pushed && this.mouse ? this.toWorld(this.mouse.x, this.mouse.y) : null;
        const on = this.aim.pushed || Boolean(at);
        const angle = at ? Math.atan2(at.y - snap.player.y, at.x - snap.player.x) : this.aim.pushed ? Math.atan2(this.aim.value.y, this.aim.value.x) : this.sent.angle;
        this.point(on, 0, angle, since, now);
      }
    } else {
      const rock = snap.activeSystem.asteroids.find((a) => a.id === order.targetId);
      if (this.finger && rock && !dig?.core) {
        const at = this.toWorld(this.finger.x, this.finger.y);
        const [dx, dy] = [(at.x - rock.x) / rock.radius, (at.y - rock.y) / rock.radius];
        const far = Math.hypot(dx, dy);
        const distance = Math.min(1, far);
        const angle = Math.atan2(dy, dx);
        this.view.finger = far < 1.35 ? { x: Math.cos(angle) * distance, y: Math.sin(angle) * distance } : null;
        this.point(far < 1.35, distance, angle, since, now);
      } else {
        this.view.finger = null;
        this.point(false, 0, 0, since, now);
      }
    }
    if (this.finger || this.steer.pushed) this.moved = true;
  }

  private point(on: boolean, distance: number, angle: number, since: number, now: number): void {
    const was = this.sent;
    const changed = on && (Math.abs(was.distance - distance) > 0.01 || Math.abs(was.angle - angle) > 0.01);
    if (on === was.on && !(changed && since > SEND_EVERY_MS) && !(on && since > SAY_AGAIN_MS)) return;
    this.sent = { on, distance, angle, at: now };
    this.dispatch({ type: 'AIM_LASER', on, distance: +distance.toFixed(3), angle: +angle.toFixed(3) });
  }

  private push(x: number, y: number, now: number): void {
    this.thrust = { x, y, at: now };
    this.dispatch({ type: 'MANUAL_THRUST', x, y });
  }

  private letGo(): void {
    this.finger = null;
    this.mouse = null;
    this.view.finger = null;
    this.sent = { on: false, distance: 0, angle: 0, at: 0 };
    this.steer.release();
    this.aim.release();
  }

  /** The strip at the top and the tip. A few times a second is enough. */
  draw(snap: SimStateSnapshot): void {
    const order = snap.player.order;
    if (!this.active || order.type !== 'MINE') return;
    const rock = snap.activeSystem.asteroids.find((a) => a.id === order.targetId);
    const used = Math.floor(snap.cargoUsed);
    const all = Math.floor(snap.stats.cargoCapacity);
    const set = (id: string, text: string) => {
      const el = document.getElementById(id)!;
      if (el.textContent !== text) el.textContent = text;
    };
    set('dig-name', rock ? `${RESOURCES[rock.resourceId].name}, ${rock.amount} left` : '');
    set('dig-hold', `Hold ${used} of ${all} m³`);
    document.getElementById('dig-fill')!.style.width = `${Math.min(100, (snap.cargoUsed / Math.max(1, all)) * 100)}%`;
    this.aimButton.classList.toggle('hidden', order.way !== 'break');
    set('dig-aim', order.manual ? 'Aim for me' : 'Aim myself');
    const tip = this.tip(snap);
    if (this.tipBox.textContent !== tip) this.tipBox.textContent = tip;
  }

  private tip(snap: SimStateSnapshot): string {
    const dig = this.view.state;
    const touch = window.matchMedia('(pointer: coarse)').matches;
    if (!dig) return 'Flying to the asteroid';
    if (dig.way === 'crack') {
      const rock = snap.activeSystem.asteroids.find((a) => a.id === dig.targetId);
      if (rock && Math.hypot(rock.x - snap.player.x, rock.y - snap.player.y) > snap.stats.miningRange) return 'Flying to the asteroid';
      if (dig.core) return touch ? 'Tap when the ring meets the core' : 'Click when the ring meets the core';
      if (dig.cut) return 'The laser has to cool down';
      if ((dig.heat ?? 0) > 0.72) return 'Let go before it overheats';
      if (this.finger) return dig.t < 15 && !dig.onVein ? 'Follow a bright spot' : '';
      return !this.moved ? `Hold ${touch ? 'a finger' : 'the mouse button'} on a bright spot and follow it` : '';
    }
    if (!dig.near) return 'Flying to the asteroid';
    if (!this.moved && !snap.player.manualThrust.x && !snap.player.manualThrust.y && dig.t < 12) return touch ? 'Drag your left thumb to fly round the rock' : 'Fly round the rock with W A S D';
    if (dig.bits?.length) return (dig.got ?? 0) < 8 ? 'Scoop up the pieces before they fade' : '';
    if (this.manual && !this.sent.on) return touch ? 'Aim with your right thumb' : 'Aim with the mouse';
    return dig.t < 25 ? 'Burn the bright spots on the side facing you' : '';
  }
}

/** What lies over the top and the bottom of the picture, in pixels. */
const ABOVE = 118;
const BELOW = 92;

/** How close the camera goes, and how far below the asteroid it looks: the whole rock in reach of a finger, clear of the strip at the top, with the ship under it. */
export function crackView(radius: number, width: number, height: number): { zoom: number; down: number } {
  const zoom = Math.max(2, Math.min((width * 0.38) / radius, (height - ABOVE - BELOW) / (radius * 2 + 48), 11));
  return { zoom, down: (height / 2 - ABOVE) / zoom - radius * 1.08 };
}

/** The ship and what drifts about it. */
export const breakZoom = (width: number, height: number): number => Math.max(1.8, Math.min(3.2, Math.min(width, height) / (RULES.digging.break.reach * 1.75)));
