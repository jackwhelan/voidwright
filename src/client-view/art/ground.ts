import { EXPLORED, KNOW_TERRAIN } from '../../sim-core/expedition';
import { hexNeighbors, PLANET_RULES, TERRAIN } from '../../sim-core/planets';
import { type Art, hexToRgb, idNumber } from './art';
import { PLANET_KINDS } from './shaders';

const SQRT3 = Math.sqrt(3);
/** How far the picture of a hex reaches from its centre, in hex sizes. It spills over its neighbours, which hides the seams. */
const REACH = 1.5;
/** Pictures of each terrain, so that a plain does not repeat. */
const VARIANTS = 6;
/** One day on every planet, in real time. */
export const DAY_MS = 20 * 60_000;
/** The darkest a night gets. The map must stay readable. */
const NIGHT = 0.58;

/** What is drawn over what: water lowest, mountains highest. The last three are ground seen only from orbit. */
const LAYERS = ['water', 'lava', 'storm', 'cloud', 'plains', 'barrens', 'dunes', 'ice', 'forest', 'hills', 'mountains'];
const ORBIT_SCAN = { W: '#263f58', L: '#3c4552', H: '#525c6b' } as Record<string, string>;
/** Terrain that moves: it fades between two of its pictures. */
const MOVING = new Set(['w', 'v', 'c', 's']);
/** Each world leans all its ground towards one colour. */
const TINT: Record<string, string> = {
  'Rocky Barren': '#7a6a5c',
  'Silicate Rim': '#6fb0a4',
  'Cryo-Crust': '#9cc4e0',
  'Gas Dwarf': '#b08fb8',
  'Iron Core': '#8c4a34',
  'Tidal Arid': '#c98a4c',
  'Garden World': '#5f9a52',
  'Volcanic World': '#4a3232',
  'Ocean World': '#4f9c94',
  'Precursor World': '#8c7f9c',
};

/** Scanned, but not visited. */
export const isUnexplored = (known: string, hex: number) => ((known.charCodeAt(hex) - 48) & (KNOW_TERRAIN | EXPLORED)) === KNOW_TERRAIN;

export type Weather = 'dust' | 'snow' | 'rain' | 'ash';

/** The weather a world has, if it has air to have it in. */
export function weatherOn(world: string, air: string): Weather | null {
  if (air === 'none') return null;
  if (world === 'Garden World' || world === 'Ocean World') return 'rain';
  if (world === 'Cryo-Crust') return 'snow';
  if (world === 'Volcanic World') return 'ash';
  return world === 'Gas Dwarf' ? null : 'dust';
}

/** How dark it is at a point of the way round a planet, from 0 to 1. The same for everyone at the same time. */
export function darkness(around: number, now: number, world: string): number {
  const sun = world === 'Tidal Arid' ? 0.25 : (now % DAY_MS) / DAY_MS;
  const height = Math.cos((around - sun) * Math.PI * 2);
  const dark = Math.max(0, Math.min(1, (0.2 - height) / 0.55));
  return dark * dark * (3 - 2 * dark);
}

export interface GroundView {
  planetId: string;
  world: string;
  air: string;
  width: number;
  height: number;
  tiles: string;
  /** What the pilot knows of each hex, as the server sends it. */
  known: string;
  /** Where people live, which is lit at night. */
  towns: readonly number[];
  /** The hex a storm hangs over, if any. */
  storm: number;
}

export interface Camera {
  x: number;
  y: number;
  size: number;
}

export type EachHex = (paint: (hex: number, x: number, y: number) => void) => void;

const noise = (n: number) => {
  const s = Math.sin(n * 127.1 + 311.7) * 43758.5453;
  return s - Math.floor(s);
};

function mix(a: string, b: string, share: number): string {
  const [x, y] = [hexToRgb(a), hexToRgb(b)];
  return `#${x.map((v, i) => Math.round((v + (y[i] - v) * share) * 255).toString(16).padStart(2, '0')).join('')}`;
}

/** Paints the ground of a planet as land. The still part is kept, and only drawn again when the map moves or changes. */
export class Ground {
  private land = document.createElement('canvas');
  private fog = document.createElement('canvas');
  private landKey = '';
  private missing = false;
  private readonly spun = new Map<string, { layer: number; color: string }>();

  constructor(private readonly art: Art) {}

  /** False when the map should keep its flat hexes. */
  get works(): boolean {
    return this.art.works && this.art.quality !== 'low';
  }

  private look(tile: string, world: string): { layer: number; color: string } | null {
    const id = `${world}|${tile}`;
    let look = this.spun.get(id);
    if (!look) {
      const t = TERRAIN.find((o) => o.char === tile);
      const color = t?.color ?? ORBIT_SCAN[tile];
      if (!color) return null;
      const lean = t && !['w', 'v'].includes(tile) ? 0.28 : 0.08;
      look = { layer: t ? LAYERS.indexOf(t.id) : LAYERS.length + (tile === 'H' ? 1 : 0), color: mix(color, TINT[world] ?? color, lean) };
      this.spun.set(id, look);
    }
    return look;
  }

  private variant(v: GroundView, hex: number): number {
    return Math.floor(idNumber(v.planetId, hex + 11) * VARIANTS);
  }

  private picture(tile: string, color: string, variant: number, px: number): { canvas: HTMLCanvasElement | null; final: boolean } {
    const kind = TERRAIN.findIndex((t) => t.char === tile);
    return this.art.land(kind >= 0 ? kind : TERRAIN.length + (tile === 'H' ? 1 : 0), color, variant, px * REACH * 2);
  }

  /** Draws everything under the markers. `each` visits the hexes in view, and `dpr` is the canvas's own. */
  paint(ctx: CanvasRenderingContext2D, v: GroundView, cam: Camera, w: number, h: number, dpr: number, now: number, calm: boolean, each: EachHex): void {
    const key = [v.planetId, v.world, v.tiles, v.known, cam.x, cam.y, cam.size, w, h, dpr, this.art.quality].join('|');
    if (key !== this.landKey || this.missing) this.drawLand(v, cam, w, h, dpr, each);
    this.landKey = key;
    ctx.drawImage(this.land, 0, 0, w, h);

    const r = cam.size * REACH;
    each((hex, x, y) => {
      const tile = v.tiles[hex];
      if (!MOVING.has(tile) || isUnexplored(v.known, hex)) return;
      const look = this.look(tile, v.world)!;
      // Not at a shore, where it would wash over the land.
      if (hexNeighbors(hex, v.width, v.height).some((n) => (this.look(v.tiles[n], v.world)?.layer ?? 99) > look.layer)) return;
      const variant = this.variant(v, hex);
      const other = this.picture(tile, look.color, (variant + 3) % VARIANTS, cam.size * dpr).canvas;
      if (!other) return;
      ctx.globalAlpha = 0.42 + 0.42 * Math.sin(now / (tile === 's' ? 1300 : 2600) + noise(hex) * 6.3);
      ctx.drawImage(other, x - r, y - r, r * 2, r * 2);
    });
    ctx.globalAlpha = 1;
    this.night(ctx, v, cam, w, h, now, each);
    this.weather(ctx, v, cam, w, h, now, calm);
  }

  private drawLand(v: GroundView, cam: Camera, w: number, h: number, dpr: number, each: EachHex): void {
    this.missing = false;
    const c = this.land;
    if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
      c.width = Math.round(w * dpr);
      c.height = Math.round(h * dpr);
    }
    const ctx = c.getContext('2d')!;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = '#080c12';
    ctx.fillRect(0, 0, w, h);
    const seen: { hex: number; x: number; y: number; layer: number; color: string }[] = [];
    each((hex, x, y) => {
      const look = this.look(v.tiles[hex], v.world);
      if (!look) return;
      seen.push({ hex, x, y, ...look });
      hexagon(ctx, x, y, cam.size * 1.02);
      ctx.fillStyle = look.color;
      ctx.fill();
    });
    seen.sort((a, b) => a.layer - b.layer || a.y - b.y);
    const r = cam.size * REACH;
    for (const s of seen) {
      const picture = this.picture(v.tiles[s.hex], s.color, this.variant(v, s.hex), cam.size * dpr);
      if (picture.canvas) ctx.drawImage(picture.canvas, s.x - r, s.y - r, r * 2, r * 2);
      if (!picture.final) this.missing = true;
    }
    this.shade(ctx, v, w, h, each, cam.size);
  }

  /** Fades ground nobody has explored to grey, unlike the blue of night, and hides what was never scanned. Drawn small and stretched, which softens its edges. */
  private shade(ctx: CanvasRenderingContext2D, v: GroundView, w: number, h: number, each: EachHex, size: number): void {
    const scale = Math.min(0.5, 5 / size);
    const c = this.fog;
    c.width = Math.max(1, Math.ceil(w * scale));
    c.height = Math.max(1, Math.ceil(h * scale));
    const f = c.getContext('2d')!;
    f.scale(scale, scale);
    const cover = (color: string, wanted: (hex: number) => boolean, alpha: number) => {
      f.clearRect(0, 0, w / scale, h / scale);
      f.fillStyle = color;
      each((hex, x, y) => {
        if (!wanted(hex)) return;
        hexagon(f, x, y, size * 1.04);
        f.fill();
      });
      ctx.globalAlpha = alpha;
      ctx.drawImage(c, 0, 0, c.width / scale, c.height / scale);
      ctx.globalAlpha = 1;
    };
    ctx.imageSmoothingEnabled = true;
    cover('#39414c', (hex) => v.tiles[hex] !== '?' && isUnexplored(v.known, hex), 0.58);
    cover('#0b1018', (hex) => v.tiles[hex] === '?', 1);
  }

  private night(ctx: CanvasRenderingContext2D, v: GroundView, cam: Camera, w: number, h: number, now: number, each: EachHex): void {
    const around = (x: number) => ((x - w / 2) / cam.size + cam.x) / (SQRT3 * v.width);
    const shade = ctx.createLinearGradient(0, 0, w, 0);
    const stops = Math.min(64, Math.max(12, Math.ceil((around(w) - around(0)) * 24)));
    for (let i = 0; i <= stops; i++) {
      shade.addColorStop(i / stops, `rgba(5,9,26,${(NIGHT * darkness(around((w * i) / stops), now, v.world)).toFixed(3)})`);
    }
    ctx.fillStyle = shade;
    ctx.fillRect(0, 0, w, h);
    if (!v.towns.length) return;
    const glow = this.art.glow('#ffc46b');
    ctx.globalCompositeOperation = 'lighter';
    each((hex, x, y) => {
      if (!v.towns.includes(hex)) return;
      ctx.globalAlpha = 0.8 * darkness(around(x), now, v.world);
      const r = cam.size * 1.7;
      ctx.drawImage(glow, x - r, y - r, r * 2, r * 2);
    });
    ctx.globalAlpha = 1;
    ctx.globalCompositeOperation = 'source-over';
  }

  /** Showers and dust drift east along the map, by the clock, so everyone sees them in the same place. */
  private weather(ctx: CanvasRenderingContext2D, v: GroundView, cam: Camera, w: number, h: number, now: number, calm: boolean): void {
    const kind = weatherOn(v.world, v.air);
    const turn = SQRT3 * v.width;
    const fronts: { x: number; y: number; r: number; heavy: boolean }[] = [];
    if (kind) {
      for (let i = 0; i < 1 + Math.round(v.width / 10); i++) {
        const at = idNumber(v.planetId, 900 + i);
        fronts.push({
          x: ((at + (now % (DAY_MS * 3)) / (DAY_MS * 3)) % 1) * turn,
          y: (0.12 + 0.76 * idNumber(v.planetId, 950 + i)) * 1.5 * v.height,
          r: 2.6 + 2.2 * idNumber(v.planetId, 980 + i),
          heavy: false,
        });
      }
    }
    if (v.storm >= 0) {
      const row = Math.floor(v.storm / v.width);
      fronts.push({ x: SQRT3 * ((v.storm % v.width) + (row % 2) / 2), y: 1.5 * row, r: PLANET_RULES.settlement.borderRadius * SQRT3 + 0.8, heavy: true });
    }
    const high = this.art.quality === 'high';
    for (const [i, front] of fronts.entries()) {
      const r = front.r * cam.size;
      const y = (front.y - cam.y) * cam.size + h / 2;
      if (y < -r || y > h + r) continue;
      const first = Math.ceil((cam.x - w / 2 / cam.size - front.r - front.x) / turn);
      for (let x0 = front.x + first * turn; x0 < cam.x + w / 2 / cam.size + front.r; x0 += turn) {
        const x = (x0 - cam.x) * cam.size + w / 2;
        if (high) {
          ctx.globalAlpha = front.heavy ? 0.75 : 0.4;
          ctx.drawImage(this.art.smoke(), x - r * 1.1 + cam.size * 0.5, y - r * 0.8 + cam.size * 0.7, r * 2.2, r * 1.6);
        }
        this.fall(ctx, front.heavy && !kind ? 'dust' : kind!, x, y, r, cam.size, now, i, front.heavy ? 90 : high ? 48 : 26, front.heavy);
        // A flash now and then inside a real storm.
        if (front.heavy && !calm && noise(Math.floor(now / 160)) > 0.96) {
          ctx.globalAlpha = 0.5;
          ctx.globalCompositeOperation = 'lighter';
          ctx.drawImage(this.art.glow('#b9c8ff'), x - r, y - r, r * 2, r * 2);
          ctx.globalCompositeOperation = 'source-over';
        }
      }
    }
    ctx.globalAlpha = 1;
  }

  private fall(ctx: CanvasRenderingContext2D, kind: Weather, x: number, y: number, r: number, size: number, now: number, salt: number, count: number, heavy: boolean): void {
    // Seconds to cross the front, the way it moves, and the length and look of each streak.
    const [crossSec, dx, dy, length, color, thick] = {
      rain: [0.7, 0.25, 1, 0.5, '#a9cdf2', 0.045],
      snow: [5, 0.45, 0.8, 0.02, '#f2f8ff', 0.11],
      ash: [7, 0.6, 0.6, 0.02, '#8d8480', 0.12],
      dust: [2.4, 1, 0.12, 0.9, '#d9b98a', 0.05],
    }[kind] as [number, number, number, number, string, number];
    ctx.strokeStyle = color;
    ctx.lineCap = 'round';
    ctx.lineWidth = Math.max(1, size * thick);
    ctx.globalAlpha = heavy ? 0.6 : kind === 'dust' ? 0.3 : 0.5;
    ctx.beginPath();
    for (let i = 0; i < count; i++) {
      const at = (noise(i + salt * 97) + now / 1000 / crossSec) % 1;
      const side = noise(i * 3.7 + salt * 31) * 2 - 1;
      const reach = Math.sqrt(1 - side * side);
      const along = (at * 2 - 1) * reach;
      const px = x + (dx * along - dy * side) * r;
      const py = y + (dy * along + dx * side) * r;
      // Shorter near the edges, so that a front has no hard border.
      const l = length * size * (1 - along * along);
      ctx.moveTo(px, py);
      ctx.lineTo(px + dx * l + 0.01, py + dy * l);
    }
    ctx.stroke();
  }
}

export function hexagon(ctx: CanvasRenderingContext2D, x: number, y: number, r: number): void {
  ctx.beginPath();
  for (let i = 0; i < 6; i++) ctx.lineTo(x + r * Math.sin((i * Math.PI) / 3), y + r * Math.cos((i * Math.PI) / 3));
  ctx.closePath();
}

/** Every world must have a colour of its own. */
export const GROUND_WORLDS = PLANET_KINDS.filter((world) => TINT[world]);
export const GROUND_LAYERS = LAYERS;
