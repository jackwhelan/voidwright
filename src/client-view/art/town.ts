import type { SurfaceRuin, SurfaceSettlement } from '../../sim-core/expedition';
import { TOWN } from '../../sim-core/buildings';
import { hexNeighbors } from '../../sim-core/planets';
import { type Art, type BuildingLook, idNumber, TOWN_REACH, TOWN_RISE, type TownStyle } from './art';
import { drawBuilding, drawPort, drawProject, drawRoad, drawRubble } from './buildings';
import { PORT_KIND, portPads } from './port-models';
import { PROJECT_SCALE } from './project-models';
import type { ObjectKind } from './shaders';
import { portHexes } from '../../sim-core/ports';
import { projectHexes } from '../../sim-core/projects';
import { type Camera, darkness, type EachHex, hexagon } from './ground';

type Ctx = CanvasRenderingContext2D;

const SQRT3 = Math.sqrt(3);
/** Below this many pixels a hex, buildings are coloured squares. */
const SMALLEST = 11;
/** A town's night falls in this many steps, so that its kept picture lasts a while. */
const NIGHTFALL = 24;
/** Hexes from the Hub to the furthest plots. */
const WIDEST = TOWN.stages[TOWN.stages.length - 1].border;
/** The share of a colony that has gone dark, by how it is doing, and the share of its traffic that is left. */
const DARK = [0, 0.2, 0.5, 1];
const TRAFFIC = [1, 0.5, 0.2, 0];

interface Look extends TownStyle {
  /** The cleared land around the plots, the streets, their markings, and their light at night. */
  cleared: string;
  street: string;
  marks: string;
  lamps: string;
  /** There is no ground: the town is a deck that floats. */
  floats?: boolean;
}

/** How far up its picture the cable of a Space Elevator can be seen, in units of its model. */
const CABLE_TOP = 3.4;

const NONE: [string, number] = ['#000000', 0];

/** Towers where people can live under an open sky, domes where they can't. Each world adds its own colours. */
export const TOWN_LOOKS: Record<string, Look> = {
  'Garden World': { gentle: true, tint: NONE, cap: NONE, cleared: '#4b5240', street: '#2a3038', marks: '#eef3f6', lamps: '#ffb765' },
  'Ocean World': { gentle: true, tint: ['#bfe6e4', 0.3], cap: NONE, cleared: '#7d7a5c', street: '#26383f', marks: '#e4fbff', lamps: '#ffcf8a' },
  'Tidal Arid': { gentle: true, tint: ['#d8a566', 0.32], cap: ['#b98a50', 0.5], cleared: '#8a6a42', street: '#3b3128', marks: '#ffe9c4', lamps: '#ffb050' },
  'Precursor World': { gentle: true, tint: ['#9d8cc0', 0.28], cap: NONE, cleared: '#5b5266', street: '#2c2838', marks: '#d9c8ff', lamps: '#c79bff' },
  'Rocky Barren': { gentle: false, tint: ['#a8967f', 0.3], cap: ['#7f7061', 0.5], cleared: '#4a4038', street: '#262322', marks: '#ffd9a0', lamps: '#ffb15c' },
  'Silicate Rim': { gentle: false, tint: ['#9ad6c8', 0.38], cap: ['#b9ad84', 0.4], cleared: '#5f6f5f', street: '#233031', marks: '#d8fff4', lamps: '#ffd08a' },
  'Cryo-Crust': { gentle: false, tint: ['#a9cbe2', 0.4], cap: ['#dfeaf4', 0.75], cleared: '#7f9aac', street: '#25313c', marks: '#dff3ff', lamps: '#ffc27a' },
  'Iron Core': { gentle: false, tint: ['#b0664a', 0.42], cap: ['#7c3f2c', 0.4], cleared: '#4d2e24', street: '#251d1c', marks: '#ffc39a', lamps: '#ff9a4c' },
  'Volcanic World': { gentle: false, tint: NONE, cap: NONE, cleared: '#2c2320', street: '#221f1f', marks: '#ffb15c', lamps: '#ff8a3a' },
  'Gas Dwarf': { gentle: false, tint: ['#b6a6d4', 0.34], cap: NONE, cleared: '#1b1428', street: '#3a3a4a', marks: '#ffe08a', lamps: '#ffc46b', floats: true },
};

/** A ship on a landing pad, or on its way there. */
export interface LandedShip {
  kind: ObjectKind;
  color: string;
  look?: string;
  name?: string;
  /** How far above its pad it is: 0 when it stands, 1 when it is lost from sight. */
  rise?: number;
}

/** How much a unit of height moves a thing up the screen. The models have the same. */
const LEAN = 0.78;
/** What ships of the game come by, and how long in seconds one takes to come, stay and go. */
const VISITORS: ObjectKind[] = ['freighter', 'vesper', 'meridian', 'freighter', 'kestrel'];
const VISIT = { every: 70, land: 5, stay: 38 };

export interface TownsView {
  planetId: string;
  world: string;
  width: number;
  height: number;
  settlements: readonly SurfaceSettlement[];
  ruins?: readonly SurfaceRuin[];
  /** Whether night falls, as it does on drawn ground. */
  nights: boolean;
  /** Pilots' ships at the spaceport of the colony with this Hub. They take the first pads. */
  landed?: { hub: number; ships: readonly LandedShip[] };
  /** Hubs of colonies that visitors keep away from, besides those that look run-down. */
  quiet?: readonly number[];
}

interface Plot extends BuildingLook {
  ruin: boolean;
  /** It covers the hexes around it as well, whose own plots are GROUND. */
  large?: boolean;
}

const GROUND = 'ground';

interface Placed {
  hex: number;
  x: number;
  y: number;
  plot: Plot;
}

/** What moves over the kept picture. */
interface Lane {
  ax: number;
  ay: number;
  bx: number;
  by: number;
  phase: number;
  back: boolean;
  night: number;
}

/**
 * The buildings of a colony that are dark: whole districts, as a slice of the town that grows as it is neglected.
 * The Hub stays lit until the colony is nearly lost.
 */
export function darkPlots(hub: number, buildings: readonly { hex: number }[], look: number, width: number): Set<number> {
  const share = DARK[Math.max(0, Math.min(3, look))];
  const spot = (hex: number) => ({ x: (hex % width) + (Math.floor(hex / width) % 2) / 2, y: Math.floor(hex / width) });
  const middle = spot(hub);
  const start = idNumber(String(hub), 21);
  const at = buildings.map(({ hex }) => {
    const p = spot(hex);
    const dx = p.x - middle.x;
    return { hex, turn: (Math.atan2((p.y - middle.y) * 1.5, (dx - Math.round(dx / width) * width) * SQRT3) / (Math.PI * 2) + 1 + start) % 1 };
  });
  at.sort((a, b) => a.turn - b.turn || a.hex - b.hex);
  const dark = new Set(at.slice(0, Math.ceil(share * at.length)).map((b) => b.hex));
  if (share === 1) dark.add(hub);
  return dark;
}

/** Paints colonies on the ground: streets, buildings, traffic and steam. What stands still is kept, and only drawn again when something changes. */
export class Towns {
  private readonly layer = document.createElement('canvas');
  private readonly soft = new Map<string, HTMLCanvasElement>();
  private key = '';
  private shown: Pick<TownsView, 'settlements' | 'ruins'> | null = null;
  private missing = false;
  private plots = new Map<number, Plot>();
  private roads = new Map<number, { ruin: boolean; dark: boolean }>();
  private lanes: Lane[] = [];
  private ports: { x: number; y: number; hub: number; level: number; open: boolean }[] = [];
  private portHubs = new Map<number, { hub: number; open: boolean }>();
  private gentle = true;
  private cables: { x: number; y: number; night: number }[] = [];
  private steam: { x: number; y: number; phase: number; night: number }[] = [];

  constructor(private readonly art: Art) {}

  /** Whether pictures are still being drawn, so that the map must be painted again. */
  get waiting(): boolean {
    return this.missing;
  }

  paint(ctx: Ctx, v: TownsView, cam: Camera, w: number, h: number, dpr: number, now: number, calm: boolean, each: EachHex): void {
    if (!v.settlements.length && !v.ruins?.length) {
      this.missing = false;
      return;
    }
    const turn = SQRT3 * v.width;
    const night = (x: number) => (v.nights ? darkness(((x - w / 2) / cam.size + cam.x) / turn, now, v.world) : 0);
    // Night reaches the west of a colony before its east, so both ends count.
    const nights = v.nights ? [...v.settlements, ...(v.ruins ?? [])].map((s) => [-WIDEST, 0, WIDEST].map((off) =>
      Math.round(NIGHTFALL * darkness(((s.hex % v.width) + (Math.floor(s.hex / v.width) % 2) / 2 + off) / v.width, now, v.world)))) : [];
    const key = [v.planetId, v.world, v.width, cam.x, cam.y, cam.size, w, h, dpr, this.art.quality, this.art.works, nights].join('|');
    const same = this.shown?.settlements === v.settlements && this.shown.ruins === v.ruins;
    if (!same) this.lay(v);
    if (!same || key !== this.key || this.missing) this.draw(v, cam, w, h, dpr, night, each);
    this.key = key;
    this.shown = v;
    ctx.drawImage(this.layer, 0, 0, w, h);
    if (this.art.works && this.art.quality !== 'low' && cam.size >= SMALLEST) this.move(ctx, cam.size, now, calm);
    if (cam.size >= SMALLEST) for (const p of this.ports) this.ships(ctx, v, p, cam.size, dpr, now, calm);
  }

  /** The ships at a spaceport: those of pilots, and on the other pads those of the game, which come and go. */
  private ships(ctx: Ctx, v: TownsView, port: { x: number; y: number; hub: number; level: number; open: boolean }, size: number, dpr: number, now: number, calm: boolean): void {
    const unit = size * PROJECT_SCALE;
    const pilots = v.landed?.hub === port.hub ? v.landed.ships : [];
    const open = port.open && !v.quiet?.includes(port.hub);
    portPads(this.gentle, port.level).map((pad, i) => ({ pad, i })).sort((a, b) => b.pad.y - a.pad.y).forEach(({ pad, i }) => {
      let ship: LandedShip | null = pilots[i] ?? null;
      if (!ship && open) {
        const luck = idNumber(v.planetId, port.hub * 7 + i);
        const turns = now / 1000 / VISIT.every + luck;
        const at = (turns % 1) * VISIT.every;
        const left = at - VISIT.land - VISIT.stay;
        const rise = calm ? 0 : at < VISIT.land ? 1 - at / VISIT.land : Math.max(0, left / VISIT.land);
        const which = Math.floor(idNumber(v.planetId, Math.floor(turns) * 31 + i) * VISITORS.length);
        if (left < VISIT.land) ship = { kind: VISITORS[which], color: '#cfd8e0', rise: rise * rise };
      }
      if (ship) this.ship(ctx, ship, port.x + pad.x * unit, port.y - (pad.y + pad.z * LEAN) * unit, pad.r * unit, pad.x < 0 ? 1 : -1, unit, dpr);
    });
  }

  private ship(ctx: Ctx, s: LandedShip, x: number, y: number, r: number, side: number, unit: number, dpr: number): void {
    const rise = s.rise ?? 0;
    const heading = -Math.PI / 2 + side * 0.55;
    const [sx, sy] = [x - side * rise * unit * 0.9, y - rise * unit * 1.9];
    ctx.globalAlpha = 0.42 * (1 - rise);
    const shade = r * (1.05 + rise * 0.6);
    ctx.drawImage(this.softDisc('#05070c'), x + rise * unit * 0.3 - shade, y - shade * 0.9, shade * 2, shade * 2);
    ctx.globalAlpha = Math.min(1, (1 - rise) * 4);
    const big = r * (1 + rise * 1.3);
    if (!this.art.drawObject(ctx, s.kind, sx, sy, big, heading, s.color, dpr, 0, 0, s.look ?? '')) {
      ctx.save();
      ctx.translate(sx, sy);
      ctx.rotate(heading);
      ctx.fillStyle = s.color;
      ctx.beginPath();
      for (const [px, py] of [[0.8, 0], [-0.6, 0.5], [-0.35, 0], [-0.6, -0.5]]) ctx.lineTo(px * big, py * big);
      ctx.fill();
      ctx.restore();
    }
    ctx.globalAlpha = 1;
  }

  /** Where the pads of a colony's spaceport are on screen, as it was last drawn. */
  padsOnScreen(hub: number, size: number): { x: number; y: number; r: number }[] {
    const port = this.ports.find((p) => p.hub === hub);
    const unit = size * PROJECT_SCALE;
    return port ? portPads(this.gentle, port.level).map((p) => ({ x: port.x + p.x * unit, y: port.y - (p.y + p.z * LEAN) * unit, r: p.r * unit })) : [];
  }

  /** Works out what stands on each hex. Ruins go under whatever was built since. */
  private lay(v: TownsView): void {
    this.plots.clear();
    this.roads.clear();
    this.portHubs.clear();
    const put = (hub: number, stage: number, buildings: SurfaceSettlement['buildings'], roads: readonly number[] | undefined, look: number, ruin: boolean, { project, monument, port }: Pick<SurfaceSettlement, 'project' | 'monument' | 'port'>) => {
      const dark = darkPlots(hub, buildings ?? [], ruin ? 3 : look, v.width);
      const add = (hex: number, kind: string, level: number) => {
        if (ruin && (this.plots.has(hex) || this.roads.has(hex))) return;
        // Parks, homes and stores come in several shapes.
        const seed = kind === 'habitat' ? 1 + Math.floor(idNumber(v.planetId, hex) * 4) : kind === 'park' || kind === 'warehouse' ? 1 + Math.floor(idNumber(v.planetId, hex) * 2) : 1;
        this.plots.set(hex, { kind, level, seed, worn: dark.has(hex), ruin });
      };
      add(hub, 'hub', Math.min(4, stage + 1));
      for (const b of buildings ?? []) add(b.hex, b.kind, Math.max(1, Math.min(3, b.level)));
      if (monument) add(monument.hex, monument.kind, 1);
      if (project) {
        const all = projectHexes(project.hex, v.width, v.height);
        if (!ruin || !all.some((hex) => this.plots.has(hex) || this.roads.has(hex))) {
          const plot = { level: project.level, seed: 1, worn: ruin || look >= 3, ruin };
          for (const hex of all) this.plots.set(hex, { ...plot, kind: hex === project.hex ? project.kind : GROUND, large: hex === project.hex });
        }
      }
      if (port) {
        const all = portHexes(port.hex, v.width, v.height);
        if (!ruin || !all.some((hex) => this.plots.has(hex) || this.roads.has(hex))) {
          const plot = { level: port.level, seed: 1, worn: ruin || look >= 3, ruin };
          for (const hex of all) this.plots.set(hex, { ...plot, kind: hex === port.hex ? PORT_KIND : GROUND, large: hex === port.hex });
          if (!ruin) this.portHubs.set(port.hex, { hub, open: look < 2 });
        }
      }
      for (const hex of roads ?? []) if (!ruin || (!this.plots.has(hex) && !this.roads.has(hex))) this.roads.set(hex, { ruin, dark: ruin || look >= 3 });
    };
    for (const s of v.settlements) put(s.hex, s.stage ?? 0, s.buildings, s.roads, s.look ?? 0, false, s);
    for (const r of v.ruins ?? []) {
      // Nobody says how far it had grown, but what it had built does.
      const stage = TOWN.stages.findIndex((s) => s.places >= (r.buildings?.length ?? 0));
      put(r.hex, stage < 0 ? TOWN.stages.length - 1 : stage, r.buildings, r.roads, 3, true, r);
    }
    // How busy the streets of each colony are, by the plots beside them.
    this.busy.clear();
    for (const s of v.settlements) for (const hex of [s.hex, ...(s.buildings ?? []).map((b) => b.hex), ...(s.roads ?? []), ...(s.monument ? [s.monument.hex] : []), ...(s.project ? projectHexes(s.project.hex, v.width, v.height) : []), ...(s.port ? portHexes(s.port.hex, v.width, v.height) : [])]) this.busy.set(hex, TRAFFIC[Math.min(3, s.look ?? 0)]);
  }

  private readonly busy = new Map<number, number>();

  private draw(v: TownsView, cam: Camera, w: number, h: number, dpr: number, night: (x: number) => number, each: EachHex): void {
    const { size } = cam;
    const c = this.layer;
    if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
      c.width = Math.round(w * dpr);
      c.height = Math.round(h * dpr);
    }
    const ctx = c.getContext('2d')!;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    ctx.imageSmoothingQuality = 'high';
    this.missing = false;
    this.lanes = [];
    this.steam = [];
    this.cables = [];
    this.ports = [];
    const placed: Placed[] = [];
    const roads: { hex: number; x: number; y: number; ruin: boolean; dark: boolean }[] = [];
    each((hex, x, y) => {
      const plot = this.plots.get(hex);
      const road = this.roads.get(hex);
      if (plot) placed.push({ hex, x, y, plot });
      else if (road) roads.push({ hex, x, y, ...road });
    });
    const flat = !this.art.works || size < SMALLEST;
    const look = TOWN_LOOKS[v.world] ?? TOWN_LOOKS['Rocky Barren'];
    this.gentle = look.gentle;
    for (const p of placed) {
      const of = p.plot.large && this.portHubs.get(p.hex);
      if (of) this.ports.push({ x: p.x, y: p.y, level: p.plot.level, ...of });
    }
    const leads = (r: { hex: number; x: number; y: number; ruin: boolean }) =>
      hexNeighbors(r.hex, v.width, v.height).filter((n) => (this.plots.get(n) ?? this.roads.get(n))?.ruin === r.ruin).map((n) => {
        const [from, to] = [Math.floor(r.hex / v.width), Math.floor(n / v.width)];
        // The neighbour's place on screen, also across the seam.
        let dx = (n % v.width) + (to % 2) / 2 - (r.hex % v.width) - (from % 2) / 2;
        dx -= Math.round(dx / v.width) * v.width;
        return { x: r.x + SQRT3 * dx * size, y: r.y + 1.5 * (to - from) * size };
      });
    if (flat) {
      for (const r of roads) {
        ctx.globalAlpha = r.ruin ? 0.45 : 1;
        drawRoad(ctx, r.x, r.y, size, leads(r));
      }
      for (const p of placed) this.stand(ctx, p, size, night(p.x));
      ctx.globalAlpha = 1;
      return;
    }

    this.clear(ctx, look, [...placed.map((p) => ({ ...p, ruin: p.plot.ruin })), ...roads], size, night);
    for (const r of roads) this.street(ctx, look, r, leads(r), size, night(r.x), v.planetId);
    const corners = this.streets(ctx, look, placed, size, night, v.planetId);

    const things = [...placed.filter((p) => p.plot.kind !== GROUND).map((p) => ({ x: p.x, y: p.y, size, plot: p.plot, at: p as Placed | null })), ...corners.map((q) => ({ ...q, at: null }))].sort((a, b) => a.y - b.y);
    for (const t of things) {
      const dark = night(t.x);
      ctx.globalAlpha = 1;
      const shown = this.picture(ctx, t.plot, look, t.x, t.y, t.size, dark, dpr);
      if (!shown && t.at) this.stand(ctx, t.at, size, dark);
      if (shown && t.plot.kind === 'space_elevator' && t.plot.level === 3 && !t.plot.ruin) this.cable(ctx, t.x, t.y, size, dark, t.plot);
      if (t.plot.kind === 'generator' && !t.plot.worn && t.plot.level > 1) {
        for (const [dx, dy] of t.plot.level > 2 ? [[-0.36, 0.2], [0.34, 0.28]] : [[-0.36, 0.2]]) {
          this.steam.push({ x: t.x + dx * size, y: t.y - (dy + 0.72) * size, phase: idNumber(v.planetId, Math.round(t.at!.hex * 3 + dx * 9)), night: dark });
        }
      }
    }
    ctx.globalAlpha = 1;
  }

  /** A building between its day and its night. False if nothing can be shown of it yet. */
  private picture(ctx: Ctx, plot: Plot, look: Look, x: number, y: number, size: number, dark: number, dpr: number): boolean {
    if (plot.large) size *= PROJECT_SCALE;
    const px = size * TOWN_REACH * 2 * dpr;
    const day = dark < 0.98 ? this.art.building(plot, look, false, px) : null;
    const night = dark > 0.02 ? this.art.building(plot, look, true, px) : null;
    this.missing ||= day?.final === false || night?.final === false;
    const r = size * TOWN_REACH;
    const top = y - size * TOWN_RISE - r;
    if (day?.canvas) {
      ctx.globalAlpha = 1;
      ctx.drawImage(day.canvas, x - r, top, r * 2, r * 2);
    }
    if (night?.canvas) {
      ctx.globalAlpha = day?.canvas ? dark : 1;
      ctx.drawImage(night.canvas, x - r, top, r * 2, r * 2);
    }
    return Boolean(day?.canvas ?? night?.canvas);
  }

  /** The cable of a Space Elevator from where its picture ends, until it is lost in the sky. */
  private cable(ctx: Ctx, x: number, y: number, size: number, night: number, plot: Plot): void {
    const unit = size * PROJECT_SCALE;
    const [from, to] = [y - (TOWN_REACH + TOWN_RISE) * unit + 1, y - CABLE_TOP * unit];
    for (const [wide, color] of [[0.026, '#35fff2'], [0.008, '#ffffff']] as const) {
      const fade = ctx.createLinearGradient(0, from, 0, to);
      fade.addColorStop(0, `${color}ff`);
      fade.addColorStop(1, `${color}00`);
      ctx.globalAlpha = plot.worn ? 0.25 : 0.9;
      ctx.fillStyle = fade;
      ctx.fillRect(x - (wide * unit) / 2, to, wide * unit, from - to);
    }
    ctx.globalAlpha = 1;
    if (!plot.worn) this.cables.push({ x, y, night });
  }

  /** The plain drawing, for small hexes, for devices without a graphics chip, and until a picture is ready. */
  private stand(ctx: Ctx, { hex, x, y, plot }: Placed, size: number, dark: number): void {
    if (plot.ruin) {
      if (plot.kind !== GROUND) drawRubble(ctx, plot.kind, hex, x, y, size * (plot.large ? PROJECT_SCALE : 1));
      return;
    }
    ctx.globalAlpha = plot.worn ? 0.6 : 1;
    if (plot.kind === PORT_KIND) drawPort(ctx, this.gentle, plot.level, x, y, size, plot.worn ? 0 : dark);
    else if (plot.large) drawProject(ctx, plot.kind, plot.level, x, y, size, plot.worn ? 0 : dark);
    else if (plot.kind !== GROUND) drawBuilding(ctx, plot.kind, plot.kind === 'hub' ? 1 : plot.level, x, y, size, plot.worn ? 0 : dark);
    ctx.globalAlpha = 1;
  }

  /** Levels the land around the plots, or hangs a shadow under a town that floats. */
  private clear(ctx: Ctx, look: Look, at: { x: number; y: number; ruin: boolean }[], size: number, night: (x: number) => number): void {
    const [dx, dy, r] = look.floats ? [0.35, 0.75, 1.5] : [0, 0, 1.5];
    for (const [color, alpha] of [[look.cleared, () => (look.floats ? 0.5 : 0.8)], ['#05091a', (x: number) => 0.5 * night(x)]] as [string, (x: number) => number][]) {
      const soft = this.softDisc(color);
      for (const p of at) {
        ctx.globalAlpha = alpha(p.x) * (p.ruin ? 0.5 : 1);
        if (ctx.globalAlpha > 0.01) ctx.drawImage(soft, p.x + (dx - r) * size, p.y + (dy - r) * size, r * 2 * size, r * 2 * size);
      }
    }
    ctx.globalAlpha = 1;
  }

  /** A hex that is all road. */
  private street(ctx: Ctx, look: Look, r: { x: number; y: number; hex: number; ruin: boolean; dark: boolean }, to: { x: number; y: number }[], size: number, dark: number, id: string): void {
    // Each street is drawn as far as the edge of its hex.
    const ends = to.map((t) => ({ x: r.x + (t.x - r.x) * 0.52, y: r.y + (t.y - r.y) * 0.52 }));
    const lines = () => {
      ctx.beginPath();
      for (const e of ends) {
        ctx.moveTo(r.x, r.y);
        ctx.lineTo(e.x, e.y);
      }
      ctx.stroke();
    };
    ctx.globalAlpha = r.ruin ? 0.5 : 1;
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    for (const [color, wide] of [[look.floats ? '#1c1c28' : '#11151a', 0.5], [look.street, 0.42]] as const) {
      ctx.strokeStyle = ctx.fillStyle = color;
      ctx.lineWidth = size * wide;
      lines();
      ctx.beginPath();
      ctx.arc(r.x, r.y, size * (wide / 2 + 0.06), 0, Math.PI * 2);
      ctx.fill();
    }
    if (r.ruin) return void (ctx.globalAlpha = 1);
    ctx.lineCap = 'butt';
    ctx.strokeStyle = look.marks;
    ctx.globalAlpha = 0.55;
    ctx.lineWidth = Math.max(0.6, size * 0.025);
    ctx.setLineDash([size * 0.1, size * 0.09]);
    lines();
    ctx.setLineDash([]);
    if (dark > 0.02 && !r.dark) {
      ctx.globalCompositeOperation = 'lighter';
      ctx.strokeStyle = look.lamps;
      ctx.lineWidth = size * 0.36;
      ctx.globalAlpha = 0.22 * dark;
      lines();
      ctx.globalCompositeOperation = 'source-over';
    }
    ctx.globalAlpha = 1;
    ends.forEach((e, i) => this.addLane(r, e, r.hex * 7 + i, this.busy.get(r.hex) ?? 0, dark, id));
  }

  /** The streets round each plot. Returns the lamps, trees and pumps that stand at the town's outer corners. */
  private streets(ctx: Ctx, look: Look, placed: readonly Placed[], size: number, night: (x: number) => number, id: string): { x: number; y: number; size: number; plot: Plot }[] {
    ctx.fillStyle = look.street;
    for (const p of placed) {
      ctx.globalAlpha = p.plot.ruin ? 0.25 : 1;
      hexagon(ctx, p.x, p.y, size * 1.055);
      ctx.fill();
    }
    const seen = new Set<string>();
    const corners = new Map<string, { x: number; y: number; plots: number; salt: number; dark: boolean }>();
    const place = (x: number, y: number) => `${Math.round(x)}|${Math.round(y)}`;
    const standing = new Set(placed.map((p) => place(p.x, p.y)));
    // Streets that look the same are drawn together: their markings, lit and dark, and their light by how deep the night is.
    const marks = { lit: new Path2D(), dark: new Path2D() };
    const lamps = new Map<number, Path2D>();
    for (const p of placed) {
      if (p.plot.ruin) continue;
      const at = Array.from({ length: 6 }, (_, i) => ({ x: p.x + size * Math.sin((i * Math.PI) / 3), y: p.y + size * Math.cos((i * Math.PI) / 3) }));
      const dark = night(p.x);
      // Buildings that may hide a street round this plot: its own, and those of the next row.
      const front = [p, ...[-1, 1].map((side) => ({ x: p.x + (side * SQRT3 * size) / 2, y: p.y + 1.5 * size })).filter((o) => standing.has(place(o.x, o.y)))];
      at.forEach((a, i) => {
        const corner = corners.get(place(a.x, a.y));
        if (corner) corner.plots++;
        else corners.set(place(a.x, a.y), { ...a, plots: 1, salt: p.hex * 6 + i, dark: p.plot.worn });
        const b = at[(i + 1) % 6];
        const middle = place((a.x + b.x) / 2, (a.y + b.y) / 2);
        if (seen.has(middle)) return;
        seen.add(middle);
        const paths = [p.plot.worn ? marks.dark : marks.lit];
        const deep = Math.round(dark * 4) / 4;
        if (deep && !p.plot.worn) {
          if (!lamps.has(deep)) lamps.set(deep, new Path2D());
          paths.push(lamps.get(deep)!);
        }
        for (const path of paths) {
          path.moveTo(a.x, a.y);
          path.lineTo(b.x, b.y);
        }
        const hidden = front.some((o) => [0.25, 0.75].some((t) => {
          const up = o.y - a.y - (b.y - a.y) * t;
          return Math.abs(o.x - a.x - (b.x - a.x) * t) < size * 0.7 && up > size * 0.6 && up < size * 1.5;
        }));
        if (!hidden && !p.plot.worn) this.addLane(a, b, p.hex * 6 + i + 5000, this.busy.get(p.hex) ?? 0, dark, id);
      });
    }
    ctx.lineCap = 'butt';
    ctx.strokeStyle = look.marks;
    ctx.lineWidth = size * 0.018;
    ctx.setLineDash([size * 0.09, size * 0.08]);
    ctx.globalAlpha = 0.55;
    ctx.stroke(marks.lit);
    ctx.globalAlpha = 0.2;
    ctx.stroke(marks.dark);
    ctx.setLineDash([]);
    ctx.globalCompositeOperation = 'lighter';
    ctx.strokeStyle = look.lamps;
    ctx.lineWidth = size * 0.13;
    for (const [deep, path] of lamps) {
      ctx.globalAlpha = 0.3 * deep;
      ctx.stroke(path);
    }
    ctx.globalCompositeOperation = 'source-over';
    ctx.globalAlpha = 1;
    if (this.art.quality === 'low') return [];
    const few = this.art.quality === 'high' ? 0.25 : 0.5;
    return [...corners.values()].filter((q) => q.plots < 3 && idNumber(id, q.salt) > few)
      .map((q) => ({ x: q.x, y: q.y, size: size * 0.9, plot: { kind: 'corner', level: 1, seed: 1, worn: q.dark, ruin: false } }));
  }

  private addLane(a: { x: number; y: number }, b: { x: number; y: number }, salt: number, busy: number, night: number, id: string): void {
    for (const back of [false, true]) {
      const luck = idNumber(id, salt * 2 + (back ? 1 : 0));
      if (luck < 0.55 * busy) this.lanes.push({ ax: a.x, ay: a.y, bx: b.x, by: b.y, phase: luck / 0.55, back, night });
    }
  }

  /** Vehicles, steam, and the cars of Space Elevators. */
  private move(ctx: Ctx, size: number, now: number, calm: boolean): void {
    const time = calm ? 0 : now / 1000;
    const [front, rear] = [this.art.glow('#fff0c8'), this.art.glow('#ff5a3c')];
    ctx.globalCompositeOperation = 'lighter';
    for (const l of this.lanes) {
      const at = (l.phase * 7 + time / (2.6 + l.phase * 2)) % 1;
      const t = l.back ? 1 - at : at;
      const side = l.back ? 0.035 : -0.035;
      const r = size * (0.07 + 0.09 * l.night);
      // It fades in and out at the crossings, so that none seems to jump.
      ctx.globalAlpha = (0.4 + 0.5 * l.night) * Math.min(1, Math.sin(at * Math.PI) * 2.5);
      ctx.drawImage(l.back ? rear : front, l.ax + (l.bx - l.ax) * t - r, l.ay + (l.by - l.ay) * t + side * size - r, r * 2, r * 2);
    }
    const unit = size * PROJECT_SCALE;
    for (const c of this.cables) {
      for (const [phase, way] of [[0, 1], [0.35, 1], [0.7, 1], [0.2, -1], [0.7, -1]]) {
        const t = (((phase + (way * time) / 14) % 1) + 1) % 1;
        const r = unit * (0.05 + 0.03 * c.night);
        ctx.globalAlpha = Math.min(1, t * 8, (1 - t) * 2.5);
        ctx.drawImage(front, c.x + way * unit * 0.018 - r, c.y - (1.42 + (CABLE_TOP - 1.42) * t) * unit - r, r * 2, r * 2);
      }
    }
    ctx.globalCompositeOperation = 'source-over';
    for (const s of this.steam) {
      const puff = this.softDisc(s.night > 0.5 ? '#767880' : '#ebebf2');
      for (let i = 0; i < 6; i++) {
        const age = (i / 6 + s.phase + time / 7) % 1;
        const r = size * (0.1 + age * 0.34);
        ctx.globalAlpha = 0.36 * (1 - age) * Math.min(1, age * 6);
        ctx.drawImage(puff, s.x + age * size * 0.6 - r, s.y - age * size * 0.7 - r, r * 2, r * 2);
      }
    }
    ctx.globalAlpha = 1;
  }

  /** A disc of one colour with a soft edge. */
  private softDisc(color: string): HTMLCanvasElement {
    let c = this.soft.get(color);
    if (c) return c;
    c = document.createElement('canvas');
    c.width = c.height = 64;
    const ctx = c.getContext('2d')!;
    const grad = ctx.createRadialGradient(32, 32, 0, 32, 32, 32);
    grad.addColorStop(0, color);
    grad.addColorStop(0.62, color);
    grad.addColorStop(1, `${color}00`);
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, 64, 64);
    this.soft.set(color, c);
    return c;
  }
}
