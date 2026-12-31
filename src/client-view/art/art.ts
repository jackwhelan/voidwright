import { isShip, lookNumbers } from './ship-hulls';
import { OBJECT_KINDS, type ObjectKind, PLANET_KINDS, shaderSource, type ShaderName } from './shaders';

export type Quality = 'low' | 'medium' | 'high';
export type QualitySetting = Quality | 'auto';

interface QualityRule {
  /** Screen pixels drawn for each layout pixel. */
  dpr: number;
  /** Directions a ship is drawn in. It is turned a little in between. */
  headings: number;
  /** Largest picture of one thing, in pixels. */
  maxPx: number;
  /** Seconds between redraws of a turning planet. 0 leaves planets still. */
  spinSec: number;
  sparks: number;
  /** Most pixels worked out in one frame, unless a single picture is larger. */
  framePx: number;
  cacheMb: number;
}

export const QUALITY: Record<Quality, QualityRule> = {
  low: { dpr: 1, headings: 12, maxPx: 256, spinSec: 0, sparks: 0.35, framePx: 30_000, cacheMb: 24 },
  medium: { dpr: 1.5, headings: 24, maxPx: 384, spinSec: 0.25, sparks: 0.7, framePx: 90_000, cacheMb: 56 },
  high: { dpr: 2, headings: 36, maxPx: 768, spinSec: 0.08, sparks: 1, framePx: 400_000, cacheMb: 128 },
};

type Rgb = [number, number, number];

interface Program {
  program: WebGLProgram;
  ready: boolean;
  uniforms: Record<string, WebGLUniformLocation | null>;
}

interface Job {
  key: string;
  shader: ShaderName;
  kind: number;
  ring?: boolean;
  w: number;
  h: number;
  q: number;
  c: Rgb;
  v: [number, number];
  t: number;
  /** What a ship carries, see `lookOf`. */
  look?: string;
  /** Nothing stands in for it yet but the plain shape. */
  urgent?: boolean;
}

interface Picture {
  canvas: HTMLCanvasElement;
  /** The job's V when it was drawn. For a planet, the way to its star. */
  v: [number, number];
  usedAt: number;
  drawnAt: number;
}

/** Pictures are drawn at most this long each frame, so that new ones do not stop the game. After a slow one the chip rests. */
const BUDGET_MS = 5;
/** A planet's picture is drawn again once its star has moved this far round it, in radians, and is turned to face it beyond the second. */
const LIGHT_REDRAW = 0.05;
const LIGHT_TURN = 0.15;
/** How far a thing's picture reaches from its centre, in the shader's units. */
const OBJECT_REACH = 1.55;

/** Looks of a player's ship, from scorched to burning. */
export const DAMAGE_LEVELS = 3;

export function damageLevel(hull: number, maxHull: number): number {
  const left = maxHull > 0 ? hull / maxHull : 1;
  return left > 0.75 ? 0 : left > 0.5 ? 1 : left > 0.25 ? 2 : 3;
}

const SIZES = [48, 72, 108, 160, 256, 384, 512, 768];

export function hexToRgb(hex: string): Rgb {
  const n = parseInt(hex.slice(1), 16);
  return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255];
}

/** True when the processor does the graphics chip's work. Not every browser says so when asked for a context. */
function isImitation(gl: WebGLRenderingContext): boolean {
  const info = gl.getExtension('WEBGL_debug_renderer_info');
  const name = String(info ? gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : '');
  return /swiftshader|llvmpipe|softpipe|software|basic render/i.test(name);
}

/** How far to turn a picture lit from `was` so that it is lit from `now`, clockwise on screen. Both point to the star, with y up. */
export function lightDrift(was: [number, number], now: [number, number]): number {
  return Math.atan2(was[1] * now[0] - was[0] * now[1], was[0] * now[0] + was[1] * now[1]);
}

/** How far a planet has turned, in radians. */
const turned = (id: string, time: number): number => time * 0.02 + idNumber(id, 4) * 6;

/** Where a place on a turning planet is on its disc, with east to the right, y down and z towards the viewer. It undoes what the planet shader does. */
export function onDisc(around: number, up: number, turned: number): { x: number; y: number; z: number } {
  const [px, py, pz] = [Math.cos(up) * Math.cos(around), Math.sin(up), -Math.cos(up) * Math.sin(around)];
  const [ca, sa, ct, st] = [Math.cos(turned), Math.sin(turned), Math.cos(0.32), Math.sin(0.32)];
  const x = ca * px + sa * pz;
  return { x: ct * x + st * py, y: st * x - ct * py, z: ca * pz - sa * px };
}

/** A steady number from 0 to 1 for an id, the same for every player. */
export function idNumber(id: string, salt = 0): number {
  let h = 2166136261 ^ salt;
  for (let i = 0; i < id.length; i++) h = Math.imul(h ^ id.charCodeAt(i), 16777619);
  h ^= h >>> 15;
  h = Math.imul(h, 2246822519);
  return ((h ^ (h >>> 13)) >>> 0) / 4294967296;
}

/**
 * Draws the game's pictures with the graphics chip, once each, and keeps them.
 * The game view then copies them, which is cheap. Asking for a picture that is not
 * drawn yet returns null, and the caller draws the plain shape meanwhile.
 */
export class Art {
  quality: Quality = 'medium';
  private gl: WebGLRenderingContext | null = null;
  private readonly surface = document.createElement('canvas');
  private programs = new Map<string, Program | null>();
  private pictures = new Map<string, Picture>();
  private queue = new Map<string, Job>();
  /** The look last shown of each kind of thing, to stand in for one that is not drawn yet. */
  private lastBase = new Map<string, string>();
  private glows = new Map<string, HTMLCanvasElement>();
  private pixels = 0;
  private parallel = false;
  private restUntil = 0;

  constructor() {
    this.start();
    this.surface.addEventListener('webglcontextlost', (e) => {
      e.preventDefault();
      this.gl = null;
      this.programs.clear();
    });
    this.surface.addEventListener('webglcontextrestored', () => this.start());
  }

  get rule(): QualityRule {
    return QUALITY[this.quality];
  }

  /** False on devices without WebGL, which keep the plain shapes. */
  get works(): boolean {
    return this.gl !== null;
  }

  private start(): void {
    // A browser that only imitates a graphics chip would freeze for each picture, so it gets the plain shapes.
    const gl = this.surface.getContext('webgl', { failIfMajorPerformanceCaveat: true, antialias: false, premultipliedAlpha: true, preserveDrawingBuffer: true });
    if (!gl || isImitation(gl)) return;
    this.gl = gl;
    this.parallel = gl.getExtension('KHR_parallel_shader_compile') !== null;
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
  }

  /** Pictures at another quality have other sizes, so they all go. */
  setQuality(quality: Quality): void {
    if (quality === this.quality) return;
    this.quality = quality;
    this.pictures.clear();
    this.queue.clear();
    this.pixels = 0;
  }

  private sizeFor(px: number): number {
    const want = Math.min(px, this.rule.maxPx);
    return SIZES.find((s) => s >= want * 0.92) ?? this.rule.maxPx;
  }

  /**
   * Draws a thing at x, y, `unit` world units to one of the shader's. Returns false if it has no picture yet.
   * `heading` turns the thing under a fixed light. `damage` is from 0 to DAMAGE_LEVELS, for ships of players.
   */
  drawObject(ctx: CanvasRenderingContext2D, kind: ObjectKind, x: number, y: number, unit: number, heading: number, color: string, pxPerWorld: number, tilt = 0, damage = 0, look = ''): boolean {
    const size = this.sizeFor(unit * OBJECT_REACH * 2 * pxPerWorld);
    const steps = this.rule.headings;
    const turn = heading / (Math.PI * 2);
    const step = ((Math.round(turn * steps) % steps) + steps) % steps;
    const style = `${kind}|${color}|${tilt}|`;
    const base = `${style}${look}|${damage}|`;
    const key = `${base}${size}|${step}`;
    let picture = this.get({ key, shader: 'object', kind: OBJECT_KINDS.indexOf(kind), w: size, h: size, q: OBJECT_REACH, c: hexToRgb(color), v: [(-step / steps) * Math.PI * 2, tilt], t: damage / DAMAGE_LEVELS, look });
    let shown = step;
    if (picture) this.lastBase.set(style, base);
    // Until this one is drawn, turn the nearest heading that is, in any size. A ship that was just hit or refitted keeps its old look meanwhile.
    const stands = [base];
    if (!picture && damage) for (let level = 1; level <= DAMAGE_LEVELS; level++) stands.push(`${style}${look}|${(damage + level) % (DAMAGE_LEVELS + 1)}|`);
    const last = this.lastBase.get(style);
    if (last) stands.push(last);
    for (const stand of stands) {
      if (picture) break;
      for (let off = 0; !picture && off <= steps / 2; off++) {
        for (const s of [(step + off) % steps, (step - off + steps) % steps]) {
          for (const other of SIZES) picture ??= this.pictures.get(`${stand}${other}|${s}`)?.canvas ?? null;
          if (picture) {
            shown = s;
            break;
          }
        }
      }
    }
    if (!picture) return this.hurry(key);
    const half = unit * OBJECT_REACH;
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(heading - (shown / steps) * Math.PI * 2);
    ctx.drawImage(picture, -half, -half, half * 2, half * 2);
    ctx.restore();
    return true;
  }

  /** A planet lit from its star, which is at 0, 0. */
  drawPlanet(ctx: CanvasRenderingContext2D, id: string, classification: string, ringed: boolean, x: number, y: number, r: number, time: number, pxPerWorld: number): boolean {
    const kind = Math.max(0, PLANET_KINDS.indexOf(classification));
    const reach = ringed ? 2.1 : 1.34;
    const size = this.sizeFor(r * reach * 2 * pxPerWorld);
    const away = Math.hypot(x, y) || 1;
    const spin = this.rule.spinSec;
    const v: [number, number] = [-x / away, y / away];
    const own = this.pictures.get(`planet|${id}|${size}`);
    const late = own !== undefined && Math.abs(lightDrift(own.v, v)) > LIGHT_REDRAW;
    const fresh = this.get(
      {
        key: `planet|${id}|${size}`, shader: 'planet', kind, ring: ringed, w: size, h: size, q: reach,
        c: [idNumber(id, 1) * 10, idNumber(id, 2) * 10, idNumber(id, 3) * 10],
        v,
        t: this.rule.spinSec ? turned(id, time) : turned(id, 0),
      },
      // Small ones turn too little to see, but the light on them must still follow the star.
      late ? 0.001 : spin && size > 72 ? spin * (size > 384 ? 3 : 1) : 0,
    );
    const picture = fresh ? own : this.anySize(`planet|${id}|`);
    if (!picture) return this.hurry(`planet|${id}|${size}`);
    // One drawn a while ago is still lit from where the star was then.
    const drift = lightDrift(picture.v, v);
    ctx.save();
    ctx.translate(x, y);
    if (Math.abs(drift) > LIGHT_TURN) ctx.rotate(drift);
    ctx.drawImage(picture.canvas, -r * reach, -r * reach, r * reach * 2, r * reach * 2);
    ctx.restore();
    return true;
  }

  /**
   * The lights of towns on the dark side of a planet, whose star is at 0, 0. `around` (eastwards) and `up` say where on the globe each is, from 0 to 1.
   * They turn even where the planet's picture stays still, or those on the far side would never be seen.
   */
  drawTowns(ctx: CanvasRenderingContext2D, id: string, towns: { around: number; up: number; stage: number }[], x: number, y: number, r: number, time: number): void {
    const away = Math.hypot(x, y) || 1;
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    for (const town of towns) {
      const sparks = [1, 4, 9][town.stage] ?? 20;
      for (let i = 0; i < sparks; i++) {
        // The first is the Hub, and the rest lie around it.
        const out = i && 0.05 * Math.sqrt(i);
        const at = onDisc(town.around * Math.PI * 2 + out * Math.cos(i * 2.4) * 1.4, (town.up - 0.5) * 2.1 + out * Math.sin(i * 2.4), turned(id, time));
        const lit = (at.x * -x) / away * 0.82 + (at.y * -y) / away * 0.82 + at.z * 0.56;
        const glow = Math.max(0, Math.min(1, (0.4 - lit) / 0.35)) * Math.min(1, at.z * 5);
        if (glow <= 0) continue;
        const size = r * (i ? 0.012 : 0.02);
        ctx.globalAlpha = glow;
        ctx.fillStyle = '#ffd58a';
        ctx.beginPath();
        ctx.arc(x + at.x * r, y + at.y * r, size, 0, Math.PI * 2);
        ctx.fill();
        if (i) continue;
        const wide = r * 0.05 * (1.5 + town.stage);
        const halo = ctx.createRadialGradient(x + at.x * r, y + at.y * r, 0, x + at.x * r, y + at.y * r, wide);
        halo.addColorStop(0, 'rgba(255, 190, 100, 0.45)');
        halo.addColorStop(1, 'rgba(255, 190, 100, 0)');
        ctx.fillStyle = halo;
        ctx.fillRect(x + at.x * r - wide, y + at.y * r - wide, wide * 2, wide * 2);
      }
    }
    ctx.restore();
  }

  drawSun(ctx: CanvasRenderingContext2D, color: string, r: number, time: number, pxPerWorld: number): boolean {
    const reach = 5;
    const size = this.sizeFor(r * reach * 2 * pxPerWorld);
    const spin = this.rule.spinSec;
    const picture = this.get(
      { key: `sun|${color}|${size}`, shader: 'sun', kind: 0, w: size, h: size, q: reach, c: hexToRgb(color), v: [0, 0], t: spin ? time : 0 },
      spin * 4,
    ) ?? this.anySize(`sun|${color}|`)?.canvas;
    if (!picture) return false;
    ctx.drawImage(picture, -r * reach, -r * reach, r * reach * 2, r * reach * 2);
    return true;
  }

  private hurry(key: string): false {
    const job = this.queue.get(key);
    if (job) job.urgent = true;
    return false;
  }

  /** The gas clouds of a system, soft enough to be stretched over the whole screen. */
  sky(id: string, zone: number, wide: boolean): HTMLCanvasElement | null {
    const h = this.quality === 'low' ? 180 : 360;
    return this.get({
      key: `sky|${id}|${wide}`, shader: 'sky', kind: 0, w: wide ? h * 2 : h, h: wide ? h : h * 2, q: 1,
      c: [idNumber(id, 5) * 40, idNumber(id, 6) * 40, idNumber(id, 7) * 40], v: [zone, 0], t: 0,
    });
  }

  /** Gas around a cluster on the map, or a nebula, which has no stars in it. A few shapes serve them all. Add it as light. */
  cloud(color: string, shape: number, nebula = false): HTMLCanvasElement | null {
    const size = this.quality === 'low' ? 160 : 256;
    return this.get({ key: `cloud|${color}|${shape}|${nebula}`, shader: 'cloud', kind: 0, w: size, h: size, q: 1, c: hexToRgb(color), v: [0.13 + shape * 0.37, nebula ? 1 : 0], t: 0 });
  }

  /** One layer of the walls of a jump. Add it as light. */
  tunnel(color: string): HTMLCanvasElement | null {
    const size = this.quality === 'low' ? 256 : 512;
    return this.get({ key: `tunnel|${color}`, shader: 'tunnel', kind: 0, w: size, h: size, q: 1, c: hexToRgb(color), v: [0, 0], t: 0 });
  }

  /** A thing on its own for the menus, or null until it is drawn. */
  portrait(kind: ObjectKind, color: string, heading: number, tilt: number, reach = 1.4, size = 160, look = ''): HTMLCanvasElement | null {
    return this.get({ key: `portrait|${kind}|${size}|${look}`, shader: 'object', kind: OBJECT_KINDS.indexOf(kind), w: size, h: size, q: reach, c: hexToRgb(color), v: [-heading, tilt], t: 0, look });
  }

  /**
   * One hex of a planet's ground, `px` wide. A picture for another zoom stands in for it until it is drawn.
   * `final` is false while a better one is on its way.
   */
  land(kind: number, color: string, variant: number, px: number): { canvas: HTMLCanvasElement | null; final: boolean } {
    const size = this.sizeFor(Math.min(px, 256));
    const prefix = `land|${kind}|${color}|${variant}|`;
    const own = this.get({ key: prefix + size, shader: 'land', kind, w: size, h: size, q: 1.5, c: hexToRgb(color), v: [variant, 0], t: 0 });
    const failed = !this.gl || this.programs.get(`land|${kind}|false`) === null;
    return { canvas: own ?? this.anySize(prefix, true)?.canvas ?? null, final: own !== null || failed };
  }

  /** A soft round light, for flashes and trails. */
  glow(color: string): HTMLCanvasElement {
    let c = this.glows.get(color);
    if (c) return c;
    c = document.createElement('canvas');
    c.width = c.height = 64;
    const ctx = c.getContext('2d')!;
    const [r, g, b] = hexToRgb(color).map((v) => Math.round(v * 255));
    const grad = ctx.createRadialGradient(32, 32, 0, 32, 32, 32);
    grad.addColorStop(0, `rgba(${(r + 510) / 3}, ${(g + 510) / 3}, ${(b + 510) / 3}, 1)`);
    grad.addColorStop(0.22, `rgba(${r}, ${g}, ${b}, 0.62)`);
    grad.addColorStop(0.55, `rgba(${r}, ${g}, ${b}, 0.16)`);
    grad.addColorStop(1, `rgba(${r}, ${g}, ${b}, 0)`);
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, 64, 64);
    this.glows.set(color, c);
    return c;
  }

  /** A soft dark puff. */
  smoke(): HTMLCanvasElement {
    let c = this.glows.get('smoke');
    if (c) return c;
    c = document.createElement('canvas');
    c.width = c.height = 64;
    const ctx = c.getContext('2d')!;
    const grad = ctx.createRadialGradient(32, 32, 0, 32, 32, 32);
    grad.addColorStop(0, 'rgba(74, 78, 86, 0.8)');
    grad.addColorStop(0.5, 'rgba(48, 52, 60, 0.4)');
    grad.addColorStop(1, 'rgba(40, 44, 52, 0)');
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, 64, 64);
    this.glows.set('smoke', c);
    return c;
  }

  private anySize(prefix: string, largest = false): Picture | null {
    for (const s of largest ? [...SIZES].reverse() : SIZES) {
      const p = this.pictures.get(prefix + s);
      if (p) return p;
    }
    return null;
  }

  private get(job: Job, redrawSec = 0): HTMLCanvasElement | null {
    if (!this.gl) return this.pictures.get(job.key)?.canvas ?? null;
    const now = performance.now();
    const have = this.pictures.get(job.key);
    if (!have) {
      this.queue.set(job.key, job);
      return null;
    }
    have.usedAt = now;
    if (redrawSec && now - have.drawnAt > redrawSec * 1000) this.queue.set(job.key, job);
    return have.canvas;
  }

  /** Draws what was asked for, within the frame's budget. Things still shown as plain shapes come first, and turning planets last. */
  work(): void {
    const gl = this.gl;
    if (!gl || !this.queue.size) return;
    const started = performance.now();
    if (started < this.restUntil) {
      this.queue.clear();
      return;
    }
    let px = 0;
    const rank = (j: Job) => (j.urgent ? 0 : this.pictures.has(j.key) ? 2 : 1);
    const jobs = [...this.queue.values()].sort((a, b) => rank(a) - rank(b));
    let compiled = 0;
    let redrawn = 0;
    for (const job of jobs) {
      const again = this.pictures.has(job.key);
      if (again && redrawn >= 1) continue;
      const { program, isNew } = this.program(job);
      if (isNew && ++compiled >= 2) break;
      if (program === null) this.queue.delete(job.key);
      if (!program?.ready) continue;
      this.queue.delete(job.key);
      this.paint(gl, program, job);
      if (again) redrawn++;
      px += job.w * job.h;
      const spent = performance.now() - started;
      if (spent > BUDGET_MS) this.restUntil = started + spent * 3;
      if (spent > BUDGET_MS || px >= this.rule.framePx) break;
    }
    // Wishes from things no longer on screen are dropped; those still there ask again.
    this.queue.clear();
    this.trim();
  }

  private program(job: Job): { program: Program | null; isNew: boolean } {
    const gl = this.gl!;
    const id = `${job.shader}|${job.kind}|${job.ring ?? false}`;
    const known = this.programs.get(id);
    if (known !== undefined) {
      if (known && !known.ready) {
        // Asking for the result too soon would make the browser wait for it.
        if (this.parallel && !gl.getProgramParameter(known.program, 0x91b1)) return { program: known, isNew: false };
        if (!gl.getProgramParameter(known.program, gl.LINK_STATUS)) {
          console.warn('Picture shader failed', id, gl.getProgramInfoLog(known.program));
          this.programs.set(id, null);
          return { program: null, isNew: false };
        }
        for (const n of ['R', 'Q', 'T', 'C', 'V', 'FM', 'FB']) known.uniforms[n] = gl.getUniformLocation(known.program, n);
        known.ready = true;
      }
      return { program: known, isNew: false };
    }
    const program = gl.createProgram();
    if (!program) return { program: null, isNew: false };
    const sources: [number, string][] = [
      [gl.VERTEX_SHADER, 'attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}'],
      [gl.FRAGMENT_SHADER, shaderSource(job.shader, job.kind, job.ring)],
    ];
    for (const [type, source] of sources) {
      const shader = gl.createShader(type);
      if (!shader) return { program: null, isNew: false };
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      gl.attachShader(program, shader);
    }
    gl.bindAttribLocation(program, 0, 'a');
    gl.linkProgram(program);
    const made: Program = { program, ready: false, uniforms: {} };
    this.programs.set(id, made);
    return { program: made, isNew: true };
  }

  private paint(gl: WebGLRenderingContext, { program, uniforms: u }: Program, job: Job): void {
    // Drawn larger than kept, which smooths the edges.
    const over = this.quality === 'low' || job.shader === 'sky' || Math.max(job.w, job.h) > 400 ? 1 : 1.5;
    const w = Math.round(job.w * over);
    const h = Math.round(job.h * over);
    if (this.surface.width < w) this.surface.width = w;
    if (this.surface.height < h) this.surface.height = h;
    gl.viewport(0, 0, w, h);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.useProgram(program);
    gl.uniform2f(u.R, w, h);
    gl.uniform1f(u.Q, job.q);
    const kind = job.shader === 'object' ? OBJECT_KINDS[job.kind] : '';
    if (isShip(kind)) {
      const { mounts, bays } = lookNumbers(kind, job.look ?? '');
      gl.uniform4fv(u.FM, mounts);
      gl.uniform4fv(u.FB, bays);
    }
    gl.uniform1f(u.T, job.t);
    gl.uniform3f(u.C, ...job.c);
    gl.uniform2f(u.V, ...job.v);
    gl.drawArrays(gl.TRIANGLES, 0, 3);

    const now = performance.now();
    let picture = this.pictures.get(job.key);
    if (!picture) {
      const canvas = document.createElement('canvas');
      canvas.width = job.w;
      canvas.height = job.h;
      picture = { canvas, v: job.v, usedAt: now, drawnAt: now };
      this.pictures.set(job.key, picture);
      this.pixels += job.w * job.h;
    }
    picture.drawnAt = now;
    picture.v = job.v;
    const ctx = picture.canvas.getContext('2d')!;
    ctx.clearRect(0, 0, job.w, job.h);
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(this.surface, 0, this.surface.height - h, w, h, 0, 0, job.w, job.h);
  }

  private trim(): void {
    const limit = (this.rule.cacheMb * 1024 * 1024) / 4;
    if (this.pixels <= limit) return;
    for (const [key, p] of [...this.pictures].sort((a, b) => a[1].usedAt - b[1].usedAt)) {
      this.pictures.delete(key);
      this.pixels -= p.canvas.width * p.canvas.height;
      if (this.pixels <= limit * 0.8) return;
    }
  }
}
