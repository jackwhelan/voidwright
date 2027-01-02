import { HULLS } from '../sim-core/catalog';
import type { SurfaceView } from '../sim-core/expedition';
import { isPort, portPlace, visitors } from '../sim-core/ports';
import { flownShip, isHeavy } from '../sim-core/ships';
import type { MultiplayerCommand, SimCommand, SimStateSnapshot } from '../sim-core/types';
import type { Art } from './art/art';
import { type Camera, Ground } from './art/ground';
import { lookOf } from './art/ship-hulls';
import type { ObjectKind } from './art/shaders';
import { darkPlots, type LandedShip, Towns } from './art/town';

const SQRT3 = Math.sqrt(3);
/** How long flying down and taking off take, in ms. */
const DOWN = 2000;
const UP = 1000;
/** The screen shows nothing but clouds for so long at most, if the planet doesn't come. */
const PATIENCE = 4000;
/** And so long for the pictures of the city. */
const DRAWING = 1500;
/** Small craft that carry the crew of a ship too large to land. */
const SHUTTLE: ObjectKind = 'kestrel';
const MINE = '#4cc9c0';
const OTHERS = '#e5a445';

/** Where clouds are on screen, from the middle as shares of it, and how large. They are the same each time. */
const CLOUDS = Array.from({ length: 22 }, (_, i) => {
  const angle = i * 2.4;
  const out = Math.sqrt((i + 0.5) / 22) * 0.75;
  return { x: Math.cos(angle) * out, y: Math.sin(angle) * out, r: 0.34 + ((i * 7) % 5) * 0.05 };
});

type Phase = 'down' | 'landed' | 'up';

/** What the pilot sees while landed at a spaceport: the city around their ship. It lies over the view of the system. */
export class CityView {
  private readonly canvas: HTMLCanvasElement;
  private readonly ground: Ground;
  private readonly towns: Towns;
  private at: string | null = null;
  private phase: Phase = 'landed';
  private since = 0;
  /** Since when the clouds wait for the planet. */
  private waits = 0;
  private asked = { planet: '', at: -1e9 };
  private surface: SurfaceView | null = null;
  private opened = false;
  private drawnAt = 0;

  constructor(
    private readonly art: Art,
    private readonly dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
    private readonly isCalm: () => boolean,
    /** Opens the station of the spaceport. */
    onTap: () => void,
  ) {
    this.canvas = document.getElementById('city-canvas') as HTMLCanvasElement;
    this.ground = new Ground(art);
    this.towns = new Towns(art);
    this.canvas.addEventListener('click', () => {
      if (this.phase === 'down') this.waits = this.since = -1e9; // straight to the ground
      else if (this.phase === 'landed') onTap();
    });
  }

  /** Whether the system behind it can't be seen. */
  get covers(): boolean {
    return !this.canvas.classList.contains('hidden') && this.phase === 'landed';
  }

  /** The game on screen has changed, so what was shown is of another one. */
  reset(): void {
    this.at = this.surface = null;
    this.opened = false;
    this.asked = { planet: '', at: -1e9 };
  }

  /** Called every frame. `watched` is the planet that the planet screen shows, which then decides what the server sends. */
  animate(snap: SimStateSnapshot, now: number, shown: boolean, watched: string | null): void {
    const p = snap.player;
    const port = isPort(p.dockedStationId) ? p.dockedStationId! : null;
    if (port && port !== this.at) {
      this.at = port;
      this.phase = this.opened && !this.isCalm() ? 'down' : 'landed';
      this.since = this.waits = now;
      this.surface = null;
    } else if (!port && this.at && this.phase !== 'up') {
      this.phase = 'up';
      this.since = now;
      if (this.isCalm() || p.jumpTransit || !this.surface) this.leave(snap, watched);
    }
    this.opened = true;

    // The server sends the planet before the ship is down, so that the city is there in time.
    const order = p.order.type === 'DOCK' && isPort(p.order.targetId) ? p.order.targetId : null;
    const wanted = port ?? order;
    if (wanted && !watched) {
      const { planetId } = portPlace(wanted);
      if (snap.surface?.planetId !== planetId && (this.asked.planet !== planetId || now - this.asked.at > 1500)) {
        this.asked = { planet: planetId, at: now };
        this.dispatch({ type: 'VIEW_PLANET', planetId });
      }
    }
    if (this.at && snap.surface?.planetId === portPlace(this.at).planetId) this.surface = snap.surface;
    if (this.phase === 'up' && now - this.since > UP) this.leave(snap, watched);

    const visible = Boolean(this.at) && shown;
    this.canvas.classList.toggle('hidden', !visible);
    this.canvas.parentElement!.classList.toggle('in-city', visible);
    if (!visible) return;
    if (!this.surface) {
      if (this.phase === 'down' || now - this.waits < PATIENCE) this.since = now;
    } else if (this.phase === 'down' && this.towns.waiting && now - this.waits < DRAWING) this.since = now; // the clouds part once the city is drawn
    if (this.phase === 'down' && now - this.since > DOWN) this.phase = 'landed';
    if (this.phase === 'landed' && now - this.drawnAt < (this.art.quality === 'high' ? 28 : 60)) return;
    this.drawnAt = now;
    this.draw(snap, now);
  }

  private leave(snap: SimStateSnapshot, watched: string | null): void {
    if (this.at && !watched && snap.surface?.planetId === portPlace(this.at).planetId) this.dispatch({ type: 'VIEW_PLANET', planetId: null });
    this.asked = { planet: '', at: -1e9 };
    this.at = this.surface = null;
  }

  /** The pilot's ship and those of others, in the order in which they take the pads. */
  private ships(snap: SimStateSnapshot, rise: number): LandedShip[] {
    const p = snap.player;
    const own = isHeavy(p.hullId) || !HULLS[p.hullId];
    const out: LandedShip[] = [{ kind: own ? SHUTTLE : (p.hullId as ObjectKind), color: MINE, look: own ? '' : lookOf(flownShip(p)), name: 'You', rise }];
    for (const o of snap.multiplayer?.peers ?? []) {
      if (o.dockedStationId !== this.at) continue;
      const shuttle = isHeavy(o.hullId) || !HULLS[o.hullId];
      out.push({ kind: shuttle ? SHUTTLE : (o.hullId as ObjectKind), color: OTHERS, look: !shuttle && o.mounts && o.bays ? lookOf({ mounts: o.mounts, bays: o.bays }) : '', name: o.callsign });
    }
    return out;
  }

  private draw(snap: SimStateSnapshot, now: number): void {
    const c = this.canvas;
    const w = c.clientWidth;
    const h = c.clientHeight;
    if (!w || !h) return;
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
      c.width = Math.round(w * dpr);
      c.height = Math.round(h * dpr);
    }
    const ctx = c.getContext('2d')!;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.globalAlpha = 1;

    // How far the ship still is from the ground: 1 above the clouds, 0 on its pad.
    const t = Math.min(1, Math.max(0, (now - this.since) / (this.phase === 'down' ? DOWN : UP)));
    const high = this.phase === 'down' ? (1 - t) ** 2 : this.phase === 'up' ? t * t : 0;
    ctx.fillStyle = '#0a1018';
    ctx.fillRect(0, 0, w, h);
    const v = this.surface;
    const { planetId, hub } = portPlace(this.at!);
    const info = snap.planetInfo?.[planetId];
    const town = v?.settlements.find((s) => s.hex === hub);
    if (v && town) {
      ctx.save();
      // The still pictures are made for one size, so the whole view grows as the ship comes down.
      const scale = 1 - 0.18 * high;
      ctx.translate(w / 2, h / 2);
      ctx.scale(scale, scale);
      ctx.translate(-w / 2, -h / 2);
      this.city(ctx, snap, v, town.port?.hex ?? hub, hub, high, w / 0.82, h / 0.82, w, h, dpr, info);
      ctx.restore();
    }
    this.clouds(ctx, w, h, v ? high : 1, info?.atmosphere === 'none');
  }

  private city(
    ctx: CanvasRenderingContext2D, snap: SimStateSnapshot, v: SurfaceView, middle: number, hub: number, high: number,
    wide: number, tall: number, w: number, h: number, dpr: number, info: { world: string; atmosphere: string } | undefined,
  ): void {
    const spot = (hex: number) => ({ x: SQRT3 * ((hex % v.width) + (Math.floor(hex / v.width) % 2) / 2), y: 1.5 * Math.floor(hex / v.width) });
    // The port stands a little above the middle, as the bar with its buttons covers the bottom.
    const size = Math.round(Math.min(56, Math.max(30, Math.min(w, h) / 9)));
    const at = spot(middle);
    const home = spot(hub);
    const turn = SQRT3 * v.width;
    const aside = home.x - at.x - Math.round((home.x - at.x) / turn) * turn;
    // A little towards the Hub, so that the city is in view, and no further past the ends of the map than it must.
    const lean = (by: number, most: number) => Math.max(-most, Math.min(most, by * 0.35));
    const y = at.y + lean(home.y - at.y, (h * 0.06) / size) + (h * 0.07) / size;
    const [top, bottom] = [h / 2 / size - 1, 1.5 * (v.height - 1) + 1 - h / 2 / size];
    const held = top < bottom ? Math.max(top, Math.min(bottom, y)) : y;
    const most = (h * 0.05) / size;
    const cam: Camera = { x: at.x + lean(aside, (w * 0.12) / size), y: Math.max(y - most, Math.min(y + most, held)), size };
    ctx.translate(-(wide - w) / 2, -(tall - h) / 2);
    const each = (run: (hex: number, x: number, y: number) => void) => {
      const left = cam.x - wide / 2 / size - 3.5;
      const right = cam.x + wide / 2 / size + 3.5;
      for (let row = 0; row < v.height; row++) {
        const y = (1.5 * row - cam.y) * size + tall / 2;
        if (y < -size * 3.5 || y > tall + size * 9) continue; // the tallest things reach far up from their hex
        for (let col = Math.floor(left / SQRT3 - (row % 2) / 2); col <= Math.ceil(right / SQRT3 - (row % 2) / 2); col++)
          run(row * v.width + (((col % v.width) + v.width) % v.width), (SQRT3 * (col + (row % 2) / 2) - cam.x) * size + wide / 2, y);
      }
    };
    const world = info?.world ?? '';
    const clock = Date.now();
    const lit = v.settlements.flatMap((s) => {
      const dark = darkPlots(s.hex, s.buildings ?? [], s.look ?? 0, v.width);
      return [s.hex, ...(s.buildings ?? []).filter((b) => b.kind !== 'park').map((b) => b.hex), ...(s.port ? [s.port.hex] : []), ...(s.project?.done ? [s.project.hex] : [])].filter((hex) => !dark.has(hex));
    });
    const mine = snap.outposts.find((o) => o.planetId === v.planetId && o.hex === hub);
    const storm = snap.outposts.find((o) => o.planetId === v.planetId && o.event?.id === 'storm');
    const land = { planetId: v.planetId, world, air: info?.atmosphere ?? 'none', width: v.width, height: v.height, tiles: v.tiles, known: v.known, towns: lit, storm: storm?.hex ?? -1 };
    if (this.ground.works) this.ground.paint(ctx, land, cam, wide, tall, dpr, clock, each);
    else {
      ctx.fillStyle = '#2b3138';
      ctx.fillRect(0, 0, wide, tall);
    }
    this.towns.paint(ctx, {
      planetId: v.planetId, world, width: v.width, height: v.height, settlements: v.settlements, ruins: v.ruins, nights: this.ground.works,
      landed: { hub, ships: this.ships(snap, high) }, quiet: mine && !visitors(mine) ? [hub] : [],
    }, cam, wide, tall, dpr, clock, this.isCalm(), each);
    if (this.ground.works) this.ground.weather(ctx, land, cam, wide, tall, clock, this.isCalm());
    if (this.phase === 'landed') this.names(ctx, snap, hub, size);
  }

  /** Whose ships stand on the pads. */
  private names(ctx: CanvasRenderingContext2D, snap: SimStateSnapshot, hub: number, size: number): void {
    const ships = this.ships(snap, 0);
    ctx.font = "600 12px 'Inter', system-ui, sans-serif";
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.lineJoin = 'round';
    this.towns.padsOnScreen(hub, size).slice(0, ships.length).forEach((pad, i) => {
      const y = pad.y - pad.r - 10;
      ctx.lineWidth = 4;
      ctx.strokeStyle = 'rgba(6,9,14,0.85)';
      ctx.strokeText(ships[i].name!, pad.x, y);
      ctx.fillStyle = ships[i].color;
      ctx.fillText(ships[i].name!, pad.x, y);
    });
  }

  /** What the ship flies through: clouds, or where there is no air only the dark. */
  private clouds(ctx: CanvasRenderingContext2D, w: number, h: number, high: number, airless: boolean): void {
    if (high <= 0) return;
    ctx.globalAlpha = Math.min(1, Math.max(0, (high - 0.55) / 0.25));
    ctx.fillStyle = airless ? '#05080d' : '#8fa3b5';
    ctx.fillRect(0, 0, w, h);
    if (!airless) {
      const r = Math.max(w, h);
      const apart = 1 + (1 - high) * 1.5;
      ctx.globalAlpha = Math.min(1, high * 1.3);
      for (const c of CLOUDS) {
        const size = c.r * r * (1 + (1 - high) * 0.5);
        ctx.drawImage(this.puff(), w / 2 + c.x * r * apart - size, h / 2 + c.y * r * apart - size, size * 2, size * 2);
      }
    }
    ctx.globalAlpha = 1;
  }

  private puffs: HTMLCanvasElement | null = null;
  private puff(): HTMLCanvasElement {
    if (this.puffs) return this.puffs;
    const c = (this.puffs = document.createElement('canvas'));
    c.width = c.height = 128;
    const ctx = c.getContext('2d')!;
    const shade = ctx.createRadialGradient(64, 64, 0, 64, 64, 64);
    shade.addColorStop(0, 'rgba(240,245,250,0.85)');
    shade.addColorStop(0.5, 'rgba(226,234,242,0.45)');
    shade.addColorStop(1, 'rgba(226,234,242,0)');
    ctx.fillStyle = shade;
    ctx.fillRect(0, 0, 128, 128);
    return c;
  }
}
