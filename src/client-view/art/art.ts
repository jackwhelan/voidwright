import { isHive } from './hive-hulls';
import { isShip, lookNumbers } from './ship-hulls';
import { LARGE_KINDS, TOWN_KINDS } from './town-models';
import { PROJECT_KINDS } from './project-models';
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

/** How a world changes the look of its towns. */
export interface TownStyle {
  /** Towers, trees and open parks, or domes and armour. */
  gentle: boolean;
  /** The colour it lends the buildings, and what lies on their roofs, each with how much of it. */
  tint: [string, number];
  cap: [string, number];
}

/** What a building's picture shows. The Hub's level is its colony's stage, from 1 to 4. */
export interface BuildingLook {
  kind: string;
  level: number;
  /** Tells apart several of the same kind. */
  seed: number;
  /** Nobody looks after it: it is dark and grimy. */
  worn: boolean;
  /** It has collapsed. */
  ruin?: boolean;
}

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
  /** How a building looks, for the shader of that name. */
  town?: { night: boolean; level: number; seed: number; worn: boolean; style: TownStyle };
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
export const OBJECT_REACH = 1.55;

/** Looks of a player's ship, from scorched to burning. */
export const DAMAGE_LEVELS = 3;

export function damageLevel(hull: number, maxHull: number): number {
  const left = maxHull > 0 ? hull / maxHull : 1;
  return left > 0.75 ? 0 : left > 0.5 ? 1 : left > 0.25 ? 2 : 3;
}

/** How far a building's picture reaches from its middle, in hex sizes, and how far that is above the middle of the hex. */
export const TOWN_REACH = 1.6;
export const TOWN_RISE = 0.4;
/** A building's model takes this many times the work of other pictures, and after one the chip rests for this long, as the time it takes can't be measured here. */
const TOWN_WORK = 8;
const TOWN_REST_MS = 24;
/** The same for a creature of the Hive, against a ship of its size. */
const HIVE_WORK = 2;

/** The light of finished grand projects and of monuments from orbit, and how far a Space Elevator reaches, in radii of its planet. */
const PROJECT_LIGHTS: Record<string, string> = { space_elevator: '#59fff2', great_dome: '#9dffcf', university: '#ffd15c', deep_core: '#ff6a2a', aegis_spire: '#a86bff', beacon: '#ffdc73', colossus: '#8cebff', halo: '#4dd9ff', obelisk: '#bf80ff', flagship: '#59bfff' };
const CABLE = 2.3;

const SIZES = [48, 72, 108, 160, 256, 384, 512, 768];

export function hexToRgb(hex: string): Rgb {
  const n = parseInt(hex.slice(1), 16);
  return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255];
}

/** True when the processor does the graphics chip's work. Not every browser says so when asked for a context. */
export function isImitation(gl: WebGLRenderingContext): boolean {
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

/** The lights of a colony at each stage, how far they reach in radians on the globe, and how far their glow does in planet sizes. */
const WEB_LIGHTS = [4, 20, 64, 170];
const WEB_REACH = [0.045, 0.1, 0.19, 0.33];
const WEB_GLOW = [0.07, 0.14, 0.24, 0.4];
/** The share that is lit, by how the colony is doing. */
const WEB_LIT = [1, 0.75, 0.45, 0.18];
const webs = new Map<number, WebLight[]>();

export interface WebLight {
  /** East and north of the Hub, in radians on the globe. */
  x: number;
  y: number;
  size: number;
  /** The lights before it that streets join it to. */
  to: number[];
  /** From 0 to 1. Those with the highest go dark first. */
  district: number;
}

/** A colony as its lights show it from orbit: a web of streets around the Hub, which comes first. */
export function townWeb(stage: number): WebLight[] {
  const step = Math.max(0, Math.min(WEB_LIGHTS.length - 1, stage));
  let web = webs.get(step);
  if (web) return web;
  web = [{ x: 0, y: 0, size: 0.018, to: [], district: 0 }];
  const count = WEB_LIGHTS[step];
  for (let i = 1; i < count; i++) {
    // Closer together in the middle.
    const share = Math.pow(i / count, 0.62) * (0.9 + 0.2 * idNumber('web', i));
    const turn = i * 2.39996 + 0.35 * idNumber('web', i + 500);
    const [x, y] = [share * WEB_REACH[step] * Math.cos(turn), share * WEB_REACH[step] * Math.sin(turn)];
    const far = (k: number) => Math.hypot(web![k].x - x, web![k].y - y);
    const near = web.map((_, k) => k).sort((a, b) => far(a) - far(b)).slice(0, 2);
    web.push({ x, y, size: 0.005 + 0.005 * idNumber('web', i + 900), to: near, district: 0.05 + 0.95 * (0.7 * ((turn / (Math.PI * 2)) % 1) + 0.3 * Math.min(1, share)) });
  }
  webs.set(step, web);
  return web;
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
  private blur: HTMLCanvasElement[] | null = null;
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
    const most = kind === 'leviathan' ? 12 : kind === 'monolith' || kind === 'haven' ? 16 : kind === 'rampart' || kind === 'caravan' || kind === 'carrier' ? 24 : 99; // large pictures take much memory
    const steps = Math.min(most, this.rule.headings);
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
   * `look` is how it is doing: whole districts go dark as it is neglected.
   * They turn even where the planet's picture stays still, or those on the far side would never be seen.
   */
  drawTowns(ctx: CanvasRenderingContext2D, id: string, towns: { around: number; up: number; stage: number; look?: number }[], x: number, y: number, r: number, time: number): void {
    const away = Math.hypot(x, y) || 1;
    const turn = turned(id, time);
    // On a small planet the streets would be thinner than a pixel.
    const m = ctx.getTransform();
    const [sx, sy, reach] = [m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f, r * Math.hypot(m.a, m.b)];
    if (sx < -reach || sy < -reach || sx > ctx.canvas.width + reach || sy > ctx.canvas.height + reach) return;
    const fine = this.quality !== 'low' && reach > 45;
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    for (const town of towns) {
      // A small planet needs only as many lights as can be told apart.
      const all = townWeb(town.stage);
      const web = fine ? all : all.filter((_, i) => i % Math.ceil(all.length / 48) === 0);
      const lit = WEB_LIT[Math.max(0, Math.min(3, town.look ?? 0))];
      const spots = web.map((n) => {
        const at = onDisc(town.around * Math.PI * 2 + n.x * 1.4, (town.up - 0.5) * 2.1 + n.y, turn);
        const light = ((at.x * -x) / away) * 0.82 + ((at.y * -y) / away) * 0.82 + at.z * 0.56;
        const glow = n.district >= lit ? 0 : Math.max(0, Math.min(1, (0.4 - light) / 0.35)) * Math.max(0, Math.min(1, at.z * 5));
        return { x: x + at.x * r, y: y + at.y * r, glow };
      });
      const hub = spots[0];
      if (hub.glow > 0) {
        const wide = r * WEB_GLOW[Math.min(3, town.stage)] * (0.5 + 0.5 * lit);
        ctx.globalAlpha = 0.75 * hub.glow;
        ctx.drawImage(this.glow('#ffb45e'), hub.x - wide, hub.y - wide, wide * 2, wide * 2);
      }
      // Streets, then the lights along them, those of about the same brightness together.
      const streets: Path2D[] = [];
      const lamps: Path2D[] = [];
      const step = (glow: number) => Math.ceil(glow * 5);
      for (const [i, spot] of spots.entries()) {
        if (spot.glow <= 0.02) continue;
        for (const k of fine ? web[i].to : []) {
          const both = Math.min(spot.glow, spots[k].glow);
          if (both <= 0.02) continue;
          const path = (streets[step(both)] ??= new Path2D());
          path.moveTo(spots[k].x, spots[k].y);
          path.lineTo(spot.x, spot.y);
        }
        const path = (lamps[step(spot.glow)] ??= new Path2D());
        const size = r * web[i].size;
        if (fine) {
          path.moveTo(spot.x + size, spot.y);
          path.arc(spot.x, spot.y, size, 0, Math.PI * 2);
        } else path.rect(spot.x - size, spot.y - size, size * 2, size * 2);
      }
      ctx.strokeStyle = '#ffb45e';
      ctx.lineWidth = r * 0.006;
      ctx.fillStyle = '#ffe2a8';
      streets.forEach((path, i) => {
        ctx.globalAlpha = 0.45 * (i / 5);
        ctx.stroke(path);
      });
      lamps.forEach((path, i) => {
        ctx.globalAlpha = i / 5;
        ctx.fill(path);
      });
    }
    ctx.restore();
  }

  /** Finished grand projects and monuments, which are large enough to be seen from orbit by day too. */
  drawProjects(ctx: CanvasRenderingContext2D, id: string, towns: { around: number; up: number; look?: number; project?: string }[], style: TownStyle, x: number, y: number, r: number, time: number): void {
    for (const town of towns) {
      const color = PROJECT_LIGHTS[town.project ?? ''];
      if (!color || (town.look ?? 0) >= 3) continue;
      const at = onDisc(town.around * Math.PI * 2, (town.up - 0.5) * 2.1, turned(id, time));
      const spot = (up: number): [number, number] => [x + at.x * r * up, y + at.y * r * up];
      ctx.save();
      if (at.z > 0.05) {
        // A model of it many times too large, standing on the globe, so that it is known at a glance.
        const [px, py] = spot(1);
        const lean = Math.hypot(at.x, at.y);
        const wide = r * (town.project === 'aegis_spire' ? 0.26 + 0.03 * Math.sin(time * 1.5) : 0.2);
        ctx.globalAlpha = 0.7 * Math.min(1, at.z * 4);
        ctx.globalCompositeOperation = 'lighter';
        ctx.drawImage(this.glow(color), px - wide, py - wide, wide * 2, wide * 2);
        ctx.globalCompositeOperation = 'source-over';
        ctx.globalAlpha = Math.min(1, at.z * 6);
        const great = PROJECT_KINDS.includes(town.project!);
        const half = r * (great ? 0.52 : 0.36);
        const m = ctx.getTransform();
        const model = this.building({ kind: town.project!, level: great ? 3 : 1, seed: 1, worn: false }, style, false, half * 2 * Math.hypot(m.a, m.b)).canvas;
        ctx.translate(px, py);
        ctx.rotate(lean > 0.02 ? Math.atan2(at.y, at.x) + Math.PI / 2 : 0);
        ctx.scale(0.75 + 0.25 * at.z, 0.75 + 0.25 * lean);
        if (model) ctx.drawImage(model, -half, -half * (1 + TOWN_RISE / TOWN_REACH), half * 2, half * 2);
      }
      ctx.restore();
      ctx.save();
      if (town.project === 'space_elevator') {
        // A cable straight up to its anchor. The planet hides what is behind it.
        const from = at.z >= 0 ? 1 : 1 / Math.hypot(at.x, at.y);
        if (from < CABLE) {
          const [a, b] = [spot(from), spot(CABLE)];
          ctx.lineCap = 'round';
          for (const [wide, alpha, stroke] of [[0.05, 0.3, color], [0.014, 0.95, '#eafffb']] as const) {
            ctx.globalAlpha = alpha;
            ctx.lineWidth = r * wide;
            ctx.strokeStyle = stroke;
            ctx.beginPath();
            ctx.moveTo(...a);
            ctx.lineTo(...b);
            ctx.stroke();
          }
          ctx.globalAlpha = 1;
          ctx.fillStyle = '#dfe9ee';
          ctx.beginPath();
          ctx.arc(...b, r * 0.05, 0, Math.PI * 2);
          ctx.fill();
          ctx.strokeStyle = color;
          ctx.lineWidth = r * 0.02;
          ctx.beginPath();
          ctx.ellipse(...b, r * 0.12, r * 0.05, Math.atan2(at.y, at.x) + Math.PI / 2, 0, Math.PI * 2);
          ctx.stroke();
          for (const [phase, way] of [[0, 1], [0.5, -1]]) {
            const t = (((phase + (way * time) / 16) % 1) + 1) % 1;
            if (1 + (CABLE - 1) * t < from) continue;
            const [cx, cy] = spot(1 + (CABLE - 1) * t);
            ctx.drawImage(this.glow('#ffffff'), cx - r * 0.05, cy - r * 0.05, r * 0.1, r * 0.1);
          }
        }
      }
      ctx.restore();
    }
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

  /** A monument that floats in space, `half` as far from its middle to its edge. Its `light` colours the glow. */
  drawMonument(ctx: CanvasRenderingContext2D, kind: string, style: TownStyle, x: number, y: number, half: number, time: number): boolean {
    const light = PROJECT_LIGHTS[kind];
    if (!light) return false;
    const m = ctx.getTransform();
    const { canvas } = this.building({ kind, level: 2, seed: 1, worn: false }, style, false, half * 2 * Math.hypot(m.a, m.b));
    if (!canvas) return false;
    ctx.save();
    ctx.translate(x, y + Math.sin(time * 0.6 + x) * half * 0.02);
    ctx.globalCompositeOperation = 'lighter';
    ctx.globalAlpha = 0.34 + 0.06 * Math.sin(time * 1.3 + y);
    ctx.drawImage(this.glow(light), -half * 1.15, -half * 1.35, half * 2.3, half * 2.3);
    if (kind === 'beacon') {
      // Two beams that sweep round. The lamp is well above the middle of the picture.
      for (const side of [0, Math.PI]) {
        const turn = time * 0.5 + side;
        const [tx, ty] = [Math.cos(turn) * half * 2.4, Math.sin(turn) * half * 1.3];
        const [nx, ny] = [-Math.sin(turn) * half * 0.3, Math.cos(turn) * half * 0.18];
        const top = -half * 0.82;
        const beam = ctx.createLinearGradient(0, top, tx, top + ty);
        beam.addColorStop(0, `${light}b0`);
        beam.addColorStop(1, `${light}00`);
        ctx.globalAlpha = 0.6;
        ctx.fillStyle = beam;
        ctx.beginPath();
        ctx.moveTo(0, top);
        ctx.lineTo(tx + nx, top + ty + ny);
        ctx.lineTo(tx - nx, top + ty - ny);
        ctx.fill();
      }
    }
    ctx.globalCompositeOperation = 'source-over';
    ctx.globalAlpha = 1;
    ctx.drawImage(canvas, -half, -half * (1 + TOWN_RISE / TOWN_REACH), half * 2, half * 2);
    ctx.restore();
    return true;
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

  /**
   * A building by day or at night, `px` wide. Until it is drawn, another size of it stands in.
   * `final` is false while a better one is on its way.
   */
  building(look: BuildingLook, style: TownStyle, night: boolean, px: number): { canvas: HTMLCanvasElement | null; final: boolean } {
    const kind = TOWN_KINDS.indexOf(look.kind) + ((style.gentle ? 1 : 0) + (look.ruin ? 2 : 0)) * TOWN_KINDS.length;
    if (!TOWN_KINDS.includes(look.kind)) return { canvas: null, final: true }; // from a newer server
    const size = this.sizeFor(Math.min(px, LARGE_KINDS.includes(look.kind) ? { high: 512, medium: 384, low: 256 }[this.quality] : this.quality === 'high' ? 384 : 256));
    const prefix = `town|${kind}|${look.level}|${look.seed}|${look.worn}|${night}|${style.tint}|${style.cap}|`;
    const own = this.get({ key: prefix + size, shader: 'town', kind, w: size, h: size, q: 1, c: [0, 0, 0], v: [0, 0], t: 0, town: { ...look, night, style } });
    const shown = own ?? this.anySize(prefix, true)?.canvas ?? null;
    if (!shown && look.kind !== 'corner') this.hurry(prefix + size); // before the ground, which has its colour already
    const failed = !this.gl || this.programs.get(`town|${kind}|false`) === null;
    return { canvas: shown, final: own !== null || failed };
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
      px += job.w * job.h * (job.shader === 'town' ? TOWN_WORK : job.shader === 'object' && isHive(OBJECT_KINDS[job.kind]) ? HIVE_WORK : 1);
      const spent = performance.now() - started;
      if (job.shader === 'town' && this.quality !== 'high') this.restUntil = started + TOWN_REST_MS;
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
        for (const n of job.shader === 'town' ? ['uRes', 'uNight', 'uSeed', 'uMode', 'uLevel', 'uWorn', 'uTint', 'uCap'] : ['R', 'Q', 'T', 'C', 'V', 'FM', 'FB']) known.uniforms[n] = gl.getUniformLocation(known.program, n);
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
    const over = this.quality === 'low' || job.shader === 'sky' || Math.max(job.w, job.h) > (job.shader === 'town' ? 200 : 400) ? 1 : 1.5;
    const w = Math.round(job.w * over);
    const h = Math.round(job.h * over);
    if (this.surface.width < w) this.surface.width = w;
    if (this.surface.height < h) this.surface.height = h;
    gl.viewport(0, 0, w, h);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.useProgram(program);
    const town = job.town;
    if (town) {
      gl.uniform2f(u.uRes, w, h);
      gl.uniform1f(u.uNight, town.night ? 1 : 0);
      gl.uniform1f(u.uSeed, town.seed);
      gl.uniform1f(u.uMode, 0);
      gl.uniform1f(u.uLevel, town.level);
      gl.uniform1f(u.uWorn, town.worn ? 1 : 0);
      gl.uniform4f(u.uTint, ...hexToRgb(town.style.tint[0]), town.style.tint[1]);
      gl.uniform4f(u.uCap, ...hexToRgb(town.style.cap[0]), town.style.cap[1]);
    } else {
      gl.uniform2f(u.R, w, h);
      gl.uniform1f(u.Q, job.q);
      gl.uniform1f(u.T, job.t);
      gl.uniform3f(u.C, ...job.c);
      gl.uniform2f(u.V, ...job.v);
    }
    const kind = job.shader === 'object' ? OBJECT_KINDS[job.kind] : '';
    if (isShip(kind)) {
      const { mounts, bays } = lookNumbers(kind, job.look ?? '');
      gl.uniform4fv(u.FM, mounts);
      gl.uniform4fv(u.FB, bays);
    }
    gl.drawArrays(gl.TRIANGLES, 0, 3);
    if (gl.isContextLost()) return; // or an empty picture would be kept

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
    if (town?.night && !town.worn) this.shine(gl, u, ctx, job.w);
  }

  /** Adds the glow round a building's lights, which are drawn alone, shrunk and stretched again. That blurs them on every device. */
  private shine(gl: WebGLRenderingContext, u: Program['uniforms'], ctx: CanvasRenderingContext2D, size: number): void {
    const px = Math.min(128, size);
    gl.viewport(0, 0, px, px);
    gl.uniform2f(u.uRes, px, px);
    gl.uniform1f(u.uMode, 1);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
    this.blur ??= [64, 32].map((s) => Object.assign(document.createElement('canvas'), { width: s, height: s }));
    const shrink = (to: HTMLCanvasElement, from: HTMLCanvasElement, y: number, s: number) => {
      const c = to.getContext('2d')!;
      c.clearRect(0, 0, to.width, to.height);
      c.imageSmoothingQuality = 'high';
      c.drawImage(from, 0, y, s, s, 0, 0, to.width, to.height);
    };
    shrink(this.blur[0], this.surface, this.surface.height - px, px);
    shrink(this.blur[1], this.blur[0], 0, 64);
    ctx.globalCompositeOperation = 'lighter';
    ctx.globalAlpha = 0.35;
    ctx.drawImage(this.blur[0], 0, 0, size, size);
    ctx.globalAlpha = 0.75;
    ctx.drawImage(this.blur[1], 0, 0, size, size);
    ctx.globalAlpha = 1;
    ctx.globalCompositeOperation = 'source-over';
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
