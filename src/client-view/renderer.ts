import type { Shuttle } from './shuttle';
import type { DigView, Painter } from './dig-view';
import { readingColor, readingText } from './deep-ui';
import { HULLS, RESOURCES } from '../sim-core/catalog';
import { DRONE_TYPES, DRONES, MINES, radiusOf, type DroneDef, type DroneVariant } from '../sim-core/drones';
import { getAutomatedShipVisibleSystemId } from '../sim-core/empire';
import { starById, starsInBox } from '../sim-core/galaxy';
import { parseGridKey } from '../sim-core/modular';
import { GRID_CENTER, GRID_TILES, STRUCTURE_DOCK_RADIUS } from '../sim-core/phase1-catalog';
import { RULES } from '../sim-core/rules';
import { CORE_HOME_SYSTEM_ID, systemScale } from '../sim-core/universe';
import { LANDMARKS } from '../sim-core/landmarks';
import { MONUMENTS_BY_ID, monumentsBySystem } from '../sim-core/monuments';
import { allStations, assessJumpFromSnapshot, flyers, formatEta, landmarksIn, scanRangeHere, sharedStations } from '../sim-core/queries';
import { Art, damageLevel, idNumber, OBJECT_REACH, type Quality } from './art/art';
import { drawBuilding } from './art/buildings';
import { Effects } from './art/effects';
import type { ObjectKind } from './art/shaders';
import { aboardId, captainOf, docksOf } from './deck-ui';
import { apart, BATTERY_SIZES, lookOf, PART_SPOTS, sizeOf, traceShip } from './art/ship-hulls';
import { TOWN_LOOKS } from './art/town';
import { flownShip, isHeavy } from '../sim-core/ships';
import { repairShare } from './landmark-ui';
import { raidPlace, raidSafe } from './raids-ui';
import { ENCOUNTERS } from '../sim-core/encounters';
import { skyHere } from '../sim-core/sky';
import { drawComet, drawCometTail, drawNova, drawSecondLight, drawSkyOnMap, type SkyPainter, starLook } from './sky-art';
import { HiveMotion } from './art/hive-motion';
import { REACH as STRONGHOLD_REACH, StrongholdArt } from './art/stronghold-art';
import { HUNTERS, hunterWaits, huntOf } from '../sim-core/hunters';
import { HUNTER_COLOR } from './hunters-ui';
import { HIVE_COLOR, partsOf, partsStanding, strongholdLevel } from './strongholds-ui';
import { galaxyGlow, GLOW_REACH, knownRegions, MANY_PLANETS, NEBULA_COLORS, shownRelayLinks, TRAIT_INFO } from './starmap';
import { callText, mates, WING_COLOR, wingOf } from './wing-ui';
import { LABEL_RANK, placeLabels, type MapLabel } from './map-labels';
import { mapSize } from '../sim-core/planets';
import { isPort, portPlace } from '../sim-core/ports';
import { planetCount } from '../sim-core/universe';
import type { AsteroidNode, ClusterSummary, DistressCall, DroneEntity, GridTileType, HunterMark, HunterView, HiveNest, HullId, LandmarkKind, LandmarkView, ModularStructure, MonumentView, PlanetBody, PlayerState, ProjectileEntity, Raid, RelayLink, RemotePeerState, SimStateSnapshot, StarSystemDef, Stronghold, Vessel } from '../sim-core/types';

export type ViewMode = 'system' | 'archipelago';

export interface CameraState {
  // Local system view camera (world units)
  sysX: number;
  sysY: number;
  sysZoom: number; // pixels per world unit
  // Archipelago strategic map camera (LY)
  mapX: number;
  mapY: number;
  mapZoom: number; // pixels per LY
}

interface BgStar {
  x: number;
  y: number;
  size: number;
  alpha: number;
}

interface WarpStreak {
  angle: number;
  radialSpread: number;
  phase: number;
  speedMult: number;
  warm: boolean;
}

/** The furthest the map zooms out: a good part of the galaxy, but never all of it. */
/** Further out than this the map shows the shape of the galaxy: small stars, few names. */
export const GALAXY_ZOOM = 1.2;
const MAP_FONT = '600 12px Inter, system-ui, Roboto, sans-serif';
/** Below this zoom only known clusters and the selected star are named. */
const MAP_NAMES_ZOOM = 5.2;
/** Below this zoom even cluster names would overlap. */
const MAP_CLUSTER_NAMES_ZOOM = 2.6;
/** Regions are named instead of clusters up to this zoom. */
const MAP_REGION_NAMES_ZOOM = MAP_CLUSTER_NAMES_ZOOM;
/** Room for the halo and labels of a cluster just off screen. */
const MAP_CULL_MARGIN_LY = 24;

/** Planets and stars are drawn larger than the sizes the rules use. */
const PLANET_DRAW_SCALE = RULES.map.planetSize;
const STAR_DRAW_SCALE = 2.8;
/** World units to one of the picture shaders', for ships and for a drone of radius 16. */
const SHIP_UNIT = 15;
/** Ships are drawn larger than that inside the jump tunnel, where nothing gives a scale. */
const TUNNEL_SHIP_UNIT = 19;
const DRONE_UNIT = 13;
/** Ships and drones keep their true size at every zoom. Below this unit on screen a marker shows where they are. */
const MARKER_BELOW_PX = 8;
/** Things that never turn are seen a little from the side. */
const TILT = 0.5;
/** In a jump you look at the ship from behind and a little above, so that its nose points at the light ahead. */
const CHASE_TILT = 1.12;
/** World units to one of the nest's picture, and its mouth and sacs there: x, y and how far each shines. */
const NEST_UNIT = 120;
const NEST_LIGHTS = [[0, 0, 0.6], [0.5, 0.42, 0.34], [-0.62, 0.28, 0.3], [-0.2, -0.62, 0.24]];
/** How wide one tile of a player's station is, in world units. */
const TILE_SIZE = 18;

/** Colours of the three kinds of jump. */
const JUMP_COLORS = { near: '#4cc9c0', gulf: '#e5a445', relay: '#7fa8ff' };
const ENTER_MS = 500;
const ARRIVE_MS = 800;

/** The parts of a stronghold are in its own picture instead. */
type FlyingVariant = Exclude<DroneVariant, `hive_${string}`>;

/** Outlines, nose to the right, for a drone of radius 16. */
const DRONE_SHAPES: Record<FlyingVariant, [number, number][]> = {
  scout: [[14, 0], [-9, -10], [-5, 0], [-9, 10]],
  swarm: [[13, 0], [-8, -7], [-8, 7]],
  marksman: [[24, -2], [24, 2], [4, 4], [-6, 9], [-11, 5], [-11, -5], [-6, -9], [4, -4]],
  warden: [[13, -5], [13, 5], [5, 13], [-5, 13], [-13, 5], [-13, -5], [-5, -13], [5, -13]],
  mender: [[12, -5], [12, 5], [0, 12], [-12, 5], [-12, -5], [0, -12]],
  minelayer: [[13, 0], [2, -8], [-12, -11], [-8, 0], [-12, 11], [2, 8]],
  snare: [[14, -9], [6, -4], [6, 4], [14, 9], [4, 14], [-9, 11], [-14, 0], [-9, -11], [4, -14]],
  sentinel: [[15, 0], [2, -6], [-7, -13], [-12, -9], [-7, 0], [-12, 9], [-7, 13], [2, 6]],
  carrier: [[16, -3], [16, 3], [9, 5], [6, 13], [-1, 9], [-6, 15], [-14, 11], [-10, 4], [-15, 0], [-10, -4], [-14, -11], [-6, -15], [-1, -9], [6, -13], [9, -5]],
};

/** Where each of several shots fired together starts, beside the middle of them. dx and dy are their direction. */
function sideBySide(n: number, dx: number, dy: number, gap = 7): [number, number][] {
  const len = Math.hypot(dx, dy) || 1;
  return Array.from({ length: n }, (_, i) => {
    const off = (i - (n - 1) / 2) * gap;
    return [(-dy / len) * off, (dx / len) * off];
  });
}

/** Distance from the star to the furthest planet or asteroid. */
function systemReach(snap: SimStateSnapshot): number {
  const { planets, asteroids } = snap.activeSystem;
  return Math.max(600, ...planets.map((pl) => pl.orbitRadius + 110), ...asteroids.map((a) => Math.hypot(a.x, a.y) + 40));
}

/** How far from a planet's centre a ship circles it: just outside its edge. */
const planetOrbit = (pl: PlanetBody): number => Math.round(pl.radius * PLANET_DRAW_SCALE + 28);

const monumentName = (m: MonumentView): string => `${MONUMENTS_BY_ID[m.kind].name} of ${m.by}`;

/** How far a monument in space reaches from its middle, in the units of a system. */
const MONUMENT_HALF = 120;

export function orbitPlanet(snap: SimStateSnapshot, id: string): { type: 'ORBIT'; targetId: string; radius?: number } {
  const pl = snap.activeSystem.planets.find((x) => x.id === id);
  return { type: 'ORBIT', targetId: id, ...(pl ? { radius: planetOrbit(pl) } : {}) };
}

/** How many big ships are drawn beside one station. The rest are a number. */
const MOORED_SHOWN = 3;

const planetPos = (pl: PlanetBody) => ({ x: Math.cos(pl.orbitAngle) * pl.orbitRadius, y: Math.sin(pl.orbitAngle) * pl.orbitRadius });

/** Heavy ships without a pilot, with those that are moored drawn beside their station instead of on it,
 *  and those whose pilot landed in orbit of that planet. */
export function vesselSpots(sys: SimStateSnapshot['activeSystem']): Vessel[] {
  const moored: Record<string, number> = {};
  return (sys.vessels ?? []).flatMap((v) => {
    if (!v.stationId) return [v];
    const n = (moored[v.stationId] = (moored[v.stationId] ?? 0) + 1);
    if (n > MOORED_SHOWN) return [];
    const at = Math.PI * (0.1 + 0.55 * n);
    const off = 95 + Math.max(0, sizeOf(v.hullId) - 3.4) * 22; // the longest ones would cover the station
    const pl = isPort(v.stationId) ? sys.planets.find((p) => p.id === portPlace(v.stationId!).planetId) : undefined;
    const { x, y } = pl ? planetPos(pl) : v;
    const away = off + (pl?.radius ?? 0);
    return [{ ...v, x: x + Math.cos(at) * away, y: y + Math.sin(at) * away, angle: at + Math.PI / 2 }];
  });
}

export class TacticalRenderer {
  /** A hunter whose region shows on the map although nobody has found a trace of it. */
  hunterShown: string | null = null;
  private canvas: HTMLCanvasElement;
  private ctx: CanvasRenderingContext2D;
  readonly art = new Art();
  private readonly strongholds = new StrongholdArt();
  private readonly motion = new HiveMotion();
  readonly effects = new Effects();
  /** The planned way to the selected system, from the current one. */
  route: readonly StarSystemDef[] = [];
  /** Relays the pilot chose to pass, which the map rings. */
  via: readonly string[] = [];
  bookmarks: ReadonlySet<string> = new Set();
  /** How wide each name on the map is, because measuring is slow. */
  private nameWidths = new Map<string, number>();
  private shownLinks: RelayLink[] = [];
  private shownLinksKey = '';
  private skyId = '';
  private skySince = 0;
  private inTransit: boolean | null = null;
  private transitChangedAt = -1e9;
  private bgStars: BgStar[] = [];
  private warpStreaks: WarpStreak[] = [];
  private width = 1280;
  private height = 720;
  private dpr = 1;

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('2D context unavailable');
    this.ctx = ctx;

    // Deterministic static starfield (subtle aerospace depth, no clutter)
    let s = 13379;
    const next = () => {
      s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
      return s / 4294967296;
    };
    for (let i = 0; i < 160; i++) {
      this.bgStars.push({
        x: next(),
        y: next(),
        size: next() > 0.85 ? 1.7 : 1.0,
        alpha: 0.14 + next() * 0.34,
      });
    }
    for (let i = 0; i < 145; i++) {
      this.warpStreaks.push({
        angle: next() * Math.PI * 2,
        radialSpread: 0.25 + next() * 0.95,
        phase: next(),
        speedMult: 0.65 + next() * 0.9,
        warm: next() > 0.72,
      });
    }
  }

  resize(): void {
    const rect = this.canvas.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, this.art.rule.dpr);
    this.dpr = dpr;
    this.width = Math.max(320, rect.width);
    this.height = Math.max(240, rect.height);
    this.canvas.width = Math.floor(this.width * dpr);
    this.canvas.height = Math.floor(this.height * dpr);
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }

  setQuality(quality: Quality): void {
    this.art.setQuality(quality);
    this.resize();
  }

  getSize(): { width: number; height: number } {
    return { width: this.width, height: this.height };
  }

  /** Zooming out further than this opens the map. It leaves room for the whole system. */
  minSystemZoom(snap: SimStateSnapshot): number {
    return Math.min(0.34, (Math.min(this.width, this.height) * 0.48) / systemReach(snap));
  }

  screenToSystem(sx: number, sy: number, cam: CameraState): { x: number; y: number } {
    return {
      x: (sx - this.width * 0.5) / cam.sysZoom + cam.sysX,
      y: (sy - this.height * 0.5) / cam.sysZoom + cam.sysY,
    };
  }

  screenToMap(sx: number, sy: number, cam: CameraState): { x: number; y: number } {
    return {
      x: (sx - this.width * 0.5) / cam.mapZoom + cam.mapX,
      y: (sy - this.height * 0.5) / cam.mapZoom + cam.mapY,
    };
  }

  /** Draws a thing as a finished picture. False means its plain shape has to do. */
  private picture(kind: ObjectKind, x: number, y: number, unit: number, heading: number, color: string, zoom: number, tilt = 0, damage = 0, look = ''): boolean {
    return this.art.drawObject(this.ctx, kind, x, y, unit, heading, color, zoom * this.dpr, tilt, damage, look);
  }

  private skyPainter(time: number, zoom: number): SkyPainter {
    return {
      ctx: this.ctx,
      glow: (c) => this.art.glow(c),
      ice: (r, heading) => this.picture('deuterium', 0, 0, r * 1.12, heading, RESOURCES.deuterium.color, zoom, TILT),
      name: (x, y, text, color) => void this.drawName(x, y, text, color, zoom),
      time,
      zoom,
      calm: this.effects.calm,
    };
  }

  /** The shuttle of a colony that brings or fetches goods. */
  shuttle: Shuttle | null = null;

  /** What a pilot who mines by hand sees, if anything. */
  dig: DigView | null = null;

  private digPainter(snap: SimStateSnapshot, cam: CameraState): Painter {
    const ore = snap.activeSystem.asteroids.find((a) => a.id === this.dig?.hides)?.resourceId ?? 'ferrite';
    const color = RESOURCES[ore].color;
    const own = idNumber(this.dig?.hides ?? '') * Math.PI * 2;
    return {
      ctx: this.ctx,
      zoom: cam.sysZoom,
      rock: (x, y, radius, turn) => {
        // One picture is turned, as another for each angle would stay blurred this close.
        this.ctx.save();
        this.ctx.translate(x, y);
        this.ctx.rotate(turn);
        const drawn = this.picture(ore as ObjectKind, 0, 0, radius * 1.12, own, color, cam.sysZoom, TILT);
        this.ctx.restore();
        if (drawn) return;
        this.ctx.fillStyle = '#18212b';
        this.ctx.strokeStyle = color;
        this.ctx.lineWidth = 1.4 / cam.sysZoom;
        this.ctx.beginPath();
        this.ctx.arc(x, y, radius, 0, Math.PI * 2);
        this.ctx.fill();
        this.ctx.stroke();
      },
      glow: (c) => this.art.glow(c),
    };
  }

  /** The gas of a nebula, seen from inside. */
  private drawFog(color: string, cam: CameraState): void {
    const size = Math.max(this.width, this.height) * 1.5;
    const ctx = this.ctx;
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    ctx.globalAlpha = 0.75;
    for (const [shape, x, y, drift] of [[1, 0.25, 0.3, 0.03], [2, 0.8, 0.75, 0.05]]) {
      const cloud = this.art.cloud(color, shape, true);
      if (cloud) ctx.drawImage(cloud, this.width * x - size / 2 - cam.sysX * drift, this.height * y - size / 2 - cam.sysY * drift, size, size);
    }
    ctx.restore();
  }

  private drawSky(id: string, zone: number, camX: number, camY: number, alpha = 1): void {
    const sky = this.art.sky(id, zone, this.width >= this.height);
    if (!sky) return;
    const now = performance.now();
    if (this.skyId !== id) {
      this.skyId = id;
      this.skySince = now;
    }
    // Far away, so it hardly moves with the camera.
    const scale = Math.max(this.width / sky.width, this.height / sky.height) * 1.16;
    const w = sky.width * scale;
    const h = sky.height * scale;
    const shift = (v: number, room: number) => Math.max(-room, Math.min(room, v * 0.02));
    this.ctx.globalAlpha = alpha * Math.min(1, (now - this.skySince) / 500);
    this.ctx.drawImage(sky, (this.width - w) / 2 - shift(camX, (w - this.width) / 2), (this.height - h) / 2 - shift(camY, (h - this.height) / 2), w, h);
    this.ctx.globalAlpha = 1;
  }

  render(
    snap: SimStateSnapshot,
    mode: ViewMode,
    cam: CameraState,
    selectedStarId: string | null,
    hoveredStarId: string | null,
    combatAim: number | null = null,
  ): void {
    const ctx = this.ctx;
    ctx.clearRect(0, 0, this.width, this.height);

    const now = performance.now();
    this.effects.update(snap, now, this.art.works ? this.art.rule.sparks : 0);
    this.art.work();

    const inTransit = Boolean(snap.player.jumpTransit);
    if (inTransit !== this.inTransit) {
      // Opening the game is not an arrival.
      if (this.inTransit !== null) {
        this.transitChangedAt = now;
        if (!inTransit) this.effects.jump(snap.player.x, snap.player.y, this.art.works ? this.art.rule.sparks : 0);
      }
      this.inTransit = inTransit;
    }

    // Full-screen Lightspeed / Hyperspace Tunnel when in transit in System view
    if (mode === 'system' && snap.player.jumpTransit) {
      this.renderLightspeedView(snap);
      return;
    }

    // Deep obsidian void backdrop
    ctx.fillStyle = '#080c12';
    ctx.fillRect(0, 0, this.width, this.height);

    const { star: home } = snap.activeSystem;
    if (mode === 'system') this.drawSky(home.id, home.security === 'CORE' ? 0 : home.security === 'FRONTIER' ? 1 : 2, cam.sysX, cam.sysY);
    else this.drawSky('map', 1, cam.mapX * 8, cam.mapY * 8, 0.8);
    const { nebulae, clouded } = landmarksIn(snap);
    const around = mode === 'system' ? clouded.get(home.id) : undefined;
    if (around) this.drawFog(NEBULA_COLORS[nebulae.indexOf(around) % NEBULA_COLORS.length], cam);

    // Subtle parallax background stars
    const px = mode === 'system' ? cam.sysX * 0.03 : cam.mapX * 1.4;
    const py = mode === 'system' ? cam.sysY * 0.03 : cam.mapY * 1.4;
    for (const star of this.bgStars) {
      const x = ((star.x * this.width - px) % this.width + this.width) % this.width;
      const y = ((star.y * this.height - py) % this.height + this.height) % this.height;
      ctx.fillStyle = `rgba(210, 226, 242, ${star.alpha})`;
      ctx.fillRect(x, y, star.size, star.size);
    }

    if (mode === 'system') drawSecondLight(this.skyPainter(snap.simTime, 1), snap, this.width, this.height);

    if (mode === 'system') {
      // Coming out of a jump, the system rushes towards you as the light fades.
      const since = (now - this.transitChangedAt) / ARRIVE_MS;
      const arriving = !inTransit && since < 1;
      ctx.save();
      if (arriving && !this.effects.calm) {
        const scale = 1 - 0.45 * (1 - since) ** 3;
        ctx.translate(this.width / 2, this.height / 2);
        ctx.scale(scale, scale);
        ctx.translate(-this.width / 2, -this.height / 2);
      }
      this.renderSystemView(snap, cam, combatAim);
      ctx.restore();
      if (arriving) this.flash((1 - since) ** 2);
    } else {
      this.renderArchipelagoView(snap, cam, selectedStarId, hoveredStarId);
    }
  }

  /** Covers the view with the light of a jump. */
  private flash(strength: number): void {
    this.ctx.fillStyle = `rgba(214, 248, 255, ${strength * (this.effects.calm ? 0.25 : 0.9)})`;
    this.ctx.fillRect(0, 0, this.width, this.height);
  }

  private renderLightspeedView(snap: SimStateSnapshot): void {
    const ctx = this.ctx;
    const transit = snap.player.jumpTransit;
    if (!transit) return;

    const p = snap.player;
    const isDesktop = this.width >= 960;
    // Center vanishing point in the open stage left of the desktop inspector
    const cx = isDesktop ? (this.width - 282) * 0.5 : this.width * 0.5;
    const cy = this.height * 0.42;
    const maxR = Math.hypot(this.width, this.height) * 0.72;
    const progress = Math.max(0, Math.min(1, transit.elapsed / transit.duration));
    // Smooth acceleration & deceleration envelope at start/end of jump
    const speedFactor = 0.65 + Math.sin(Math.min(1, progress) * Math.PI) * 0.65;

    const color = transit.isRelayJump ? JUMP_COLORS.relay : transit.isGulfCrossing ? JUMP_COLORS.gulf : JUMP_COLORS.near;
    const lit = this.art.works;
    const now = performance.now();

    // Deep slipspace radial backdrop
    const bgGrad = ctx.createRadialGradient(cx, cy, 8, cx, cy, maxR);
    if (transit.isGulfCrossing) {
      bgGrad.addColorStop(0, '#1c2430');
      bgGrad.addColorStop(0.28, '#101722');
      bgGrad.addColorStop(0.7, '#090d14');
      bgGrad.addColorStop(1, '#05080d');
    } else {
      bgGrad.addColorStop(0, '#132a36');
      bgGrad.addColorStop(0.3, '#0b1520');
      bgGrad.addColorStop(0.72, '#070b11');
      bgGrad.addColorStop(1, '#05080d');
    }
    ctx.fillStyle = bgGrad;
    ctx.fillRect(0, 0, this.width, this.height);

    // Walls of light. The same picture, larger and larger, seems to rush past without end.
    const wall = this.art.tunnel(color);
    if (wall) {
      const layers = this.art.quality === 'low' ? 3 : 5;
      ctx.save();
      ctx.globalCompositeOperation = 'lighter';
      for (let i = 0; i < layers; i++) {
        const z = (snap.simTime * (transit.isGulfCrossing ? 0.2 : 0.3) + i / layers) % 1;
        const half = maxR * 0.12 * 14 ** z;
        ctx.globalAlpha = Math.sin(z * Math.PI) * 0.6;
        ctx.translate(cx, cy);
        ctx.rotate(i * 2.1 + z * 0.5);
        ctx.drawImage(wall, -half, -half, half * 2, half * 2);
        ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
      }
      ctx.restore();
    }

    // Expanding subtle slipspace corridor rings
    const ringCount = wall ? 0 : 6;
    for (let i = 0; i < ringCount; i++) {
      const z = ((snap.simTime * 0.55 + i / ringCount) % 1);
      const r = 16 + Math.pow(z, 2.2) * maxR * 0.95;
      const alpha = Math.sin(z * Math.PI) * (transit.isGulfCrossing ? 0.16 : 0.14);
      ctx.strokeStyle = transit.isGulfCrossing
        ? `rgba(229, 164, 69, ${alpha})`
        : `rgba(76, 201, 192, ${alpha})`;
      ctx.lineWidth = 1 + z * 1.5;
      ctx.beginPath();
      ctx.arc(cx, cy, r, 0, Math.PI * 2);
      ctx.stroke();
    }

    // Radial starlight streaks flying outward from vanishing point
    ctx.save();
    if (lit) ctx.globalCompositeOperation = 'lighter';
    ctx.lineCap = 'round';
    const tBase = snap.simTime * 1.45;
    for (const st of this.warpStreaks) {
      const zNow = (st.phase + tBase * st.speedMult) % 1;
      const zPrev = Math.max(0.01, zNow - 0.11 * st.speedMult * speedFactor);
      const r1 = 10 + Math.pow(zPrev, 2.35) * maxR * st.radialSpread;
      const r2 = 10 + Math.pow(zNow, 2.35) * maxR * st.radialSpread;

      const x1 = cx + Math.cos(st.angle) * r1;
      const y1 = cy + Math.sin(st.angle) * r1;
      const x2 = cx + Math.cos(st.angle) * r2;
      const y2 = cy + Math.sin(st.angle) * r2;

      const alpha = Math.min(0.92, zNow * 1.15) * (1 - Math.max(0, (zNow - 0.92) / 0.08));
      ctx.strokeStyle =
        transit.isGulfCrossing && st.warm
          ? `rgba(240, 185, 102, ${alpha * 0.85})`
          : st.warm
            ? `rgba(232, 242, 250, ${alpha})`
            : `rgba(116, 224, 218, ${alpha * 0.9})`;
      ctx.lineWidth = 0.8 + zNow * 2.1;
      ctx.beginPath();
      ctx.moveTo(x1, y1);
      ctx.lineTo(x2, y2);
      ctx.stroke();
    }
    ctx.restore();

    // The light ahead, which grows to fill the view just before arrival
    if (lit) {
      const left = (transit.duration - transit.elapsed) / Math.max(0.5, snap.timeScale);
      const near = transit.stops?.length ? 0 : Math.max(0, 1 - left / 0.9);
      const r = 150 + Math.sin(snap.simTime * 9) * 8 + near ** 3 * maxR * 1.6;
      ctx.save();
      ctx.globalCompositeOperation = 'lighter';
      ctx.drawImage(this.art.glow(color), cx - r, cy - r, r * 2, r * 2);
      ctx.restore();
    }

    // Bright focal horizon singularity ahead
    const focalGrad = ctx.createRadialGradient(cx, cy, 0, cx, cy, 46);
    focalGrad.addColorStop(0, 'rgba(220, 248, 250, 0.72)');
    focalGrad.addColorStop(0.35, transit.isGulfCrossing ? 'rgba(229, 164, 69, 0.25)' : 'rgba(76, 201, 192, 0.28)');
    focalGrad.addColorStop(1, 'rgba(76, 201, 192, 0)');
    ctx.fillStyle = focalGrad;
    ctx.beginPath();
    ctx.arc(cx, cy, 46, 0, Math.PI * 2);
    ctx.fill();

    // Centered Player Ship cruising nose-up into the slipstream
    const vibX = Math.sin(snap.simTime * 29) * 0.9;
    const vibY = Math.cos(snap.simTime * 23) * 0.8;
    const shipX = cx + vibX;
    const size = lit ? 2.3 : 1.55;
    const shipY = cy + (lit ? Math.min(150, this.height * 0.2) : 68) + vibY;

    ctx.save();
    ctx.translate(shipX, shipY);
    ctx.scale(size, size);

    if (this.drawChasedShip(p.hullId, color, snap.simTime, size, damageLevel(p.hull, snap.stats.maxHull), lookOf(flownShip(p)))) {
      ctx.restore();
      this.flashOnEntry(now);
      return;
    }

    // Slipstream bow shock arc hugging the nose
    ctx.strokeStyle = transit.isGulfCrossing ? 'rgba(229, 164, 69, 0.55)' : 'rgba(93, 224, 214, 0.65)';
    ctx.lineWidth = 1.8;
    ctx.beginPath();
    ctx.arc(0, 6, 28, -Math.PI * 0.82, -Math.PI * 0.18);
    ctx.stroke();

    // Extended luminous lightspeed drive wake
    const wakeLen = 34 + Math.sin(snap.simTime * 34) * 5;
    const wakeGrad = ctx.createLinearGradient(0, 10, 0, 10 + wakeLen);
    wakeGrad.addColorStop(0, 'rgba(210, 252, 250, 0.95)');
    wakeGrad.addColorStop(0.35, 'rgba(76, 201, 192, 0.65)');
    wakeGrad.addColorStop(1, 'rgba(76, 201, 192, 0)');
    ctx.fillStyle = wakeGrad;
    ctx.beginPath();
    ctx.moveTo(-6, 10);
    ctx.lineTo(0, 10 + wakeLen);
    ctx.lineTo(6, 10);
    ctx.closePath();
    ctx.fill();

    this.drawPlayerShip(0, 0, -Math.PI / 2, p.hullId, 0, p.shield / snap.stats.maxShield, size, undefined, damageLevel(p.hull, snap.stats.maxHull), lookOf(flownShip(p)), 1);
    ctx.restore();

    this.flashOnEntry(now);
  }

  private flashOnEntry(now: number): void {
    const entered = (now - this.transitChangedAt) / ENTER_MS;
    if (entered < 1) this.flash((1 - entered) ** 2);
  }

  /** The player's ship seen from behind, flying away into the tunnel. False until its picture is drawn. */
  private drawChasedShip(hullId: HullId, color: string, time: number, size: number, damage: number, look: string): boolean {
    const ctx = this.ctx;
    const glow = this.art.glow(color);
    const light = (x: number, y: number, rx: number, ry: number, alpha: number) => {
      ctx.globalAlpha = alpha;
      ctx.drawImage(glow, x - rx, y - ry, rx * 2, ry * 2);
    };
    const closer = 1.35;
    ctx.save();
    ctx.scale(closer, closer);
    if (!this.effects.calm) ctx.rotate(Math.sin(time * 0.9) * 0.07);
    ctx.globalCompositeOperation = 'lighter';
    light(0, -4, 44, 30, 0.35);
    ctx.globalCompositeOperation = 'source-over';
    ctx.globalAlpha = 1;
    const drawn = this.picture(hullId, 0, 0, TUNNEL_SHIP_UNIT, -Math.PI / 2, '#4cc9c0', size * closer, CHASE_TILT, damage, look);
    if (drawn) {
      // The engines burn towards the viewer.
      ctx.globalCompositeOperation = 'lighter';
      const beat = 1 + Math.sin(time * 34) * 0.08;
      light(0, 9, 17 * beat, 10 * beat, 0.9);
      light(0, 22, 9, 30 * beat, 0.45);
    }
    ctx.restore();
    return drawn;
  }

  private renderSystemView(snap: SimStateSnapshot, cam: CameraState, combatAim: number | null): void {
    const ctx = this.ctx;
    const sys = snap.activeSystem;
    const p = snap.player;
    this.named = [];

    ctx.save();
    ctx.translate(this.width * 0.5, this.height * 0.5);
    ctx.scale(cam.sysZoom, cam.sysZoom);
    const knock = this.effects.offset(performance.now());
    const [dugX, dugY] = this.dig?.offset() ?? [0, 0];
    ctx.translate(-cam.sysX + knock.x + dugX, -cam.sysY + knock.y + dugY);

    const reach = systemReach(snap);
    // Subtle hazard tint across outer frontier space
    if (sys.star.hazardLevel > 0) {
      const grad = ctx.createRadialGradient(0, 0, 80, 0, 0, reach);
      if (sys.star.hazardLevel === 1) {
        grad.addColorStop(0, 'rgba(229, 164, 69, 0.08)');
        grad.addColorStop(1, 'rgba(229, 164, 69, 0)');
      } else {
        grad.addColorStop(0, 'rgba(224, 90, 79, 0.11)');
        grad.addColorStop(1, 'rgba(224, 90, 79, 0)');
      }
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.arc(0, 0, reach, 0, Math.PI * 2);
      ctx.fill();
    }

    // Subtle concentric orbital trajectory lines for planets
    ctx.strokeStyle = 'rgba(148, 175, 204, 0.1)';
    ctx.lineWidth = 1 / cam.sysZoom;
    for (const pl of sys.planets) {
      ctx.beginPath();
      ctx.arc(0, 0, pl.orbitRadius, 0, Math.PI * 2);
      ctx.stroke();
    }

    // Central Star & Corona
    const { landmark } = snap;
    const look = starLook(snap, sys.star, this.effects.calm, snap.simTime);
    const starR = Math.min(sys.star.starRadius * STAR_DRAW_SCALE * look.size, look.size > 1 ? 140 * systemScale(sys.star) : Infinity);
    const sky = skyHere(snap);
    const skyAt = this.skyPainter(snap.simTime, cam.sysZoom);
    if (sky?.kind === 'comet') drawCometTail(skyAt, sky);
    if (landmark?.kind === 'black_hole') {
      this.drawBlackHole(starR, snap.simTime);
    } else if (!this.art.drawSun(ctx, look.color, starR, snap.simTime, cam.sysZoom * this.dpr)) {
      const starGlow = ctx.createRadialGradient(0, 0, starR * 0.4, 0, 0, starR * 4.5);
      starGlow.addColorStop(0, look.color);
      starGlow.addColorStop(0.28, 'rgba(244, 213, 141, 0.28)');
      starGlow.addColorStop(1, 'rgba(244, 213, 141, 0)');
      ctx.fillStyle = starGlow;
      ctx.beginPath();
      ctx.arc(0, 0, starR * 4.5, 0, Math.PI * 2);
      ctx.fill();

      ctx.fillStyle = look.color;
      ctx.beginPath();
      ctx.arc(0, 0, starR, 0, Math.PI * 2);
      ctx.fill();
    }

    // Planets (with Outpost / Living Colony orbital indicator rings & selection)
    for (const pl of sys.planets) {
      const x = Math.cos(pl.orbitAngle) * pl.orbitRadius;
      const y = Math.sin(pl.orbitAngle) * pl.orbitRadius;
      const r = pl.radius * PLANET_DRAW_SCALE;
      const selected = p.selectedTargetId === pl.id;
      const op = snap.outposts.find((o) => o.planetId === pl.id);

      if (!this.art.drawPlanet(ctx, pl.id, pl.classification, pl.ringed, x, y, r, snap.simTime, cam.sysZoom * this.dpr)) {
        // Lit from the star's side
        const light = ctx.createRadialGradient(x - Math.cos(pl.orbitAngle) * r * 0.55, y - Math.sin(pl.orbitAngle) * r * 0.55, r * 0.1, x, y, r * 1.15);
        light.addColorStop(0, 'rgba(255, 255, 255, 0.28)');
        light.addColorStop(0.45, 'rgba(0, 0, 0, 0)');
        light.addColorStop(1, 'rgba(4, 7, 12, 0.72)');
        ctx.beginPath();
        ctx.arc(x, y, r, 0, Math.PI * 2);
        ctx.fillStyle = pl.color;
        ctx.fill();
        ctx.fillStyle = light;
        ctx.fill();

        if (pl.ringed) {
          ctx.strokeStyle = 'rgba(218, 205, 180, 0.38)';
          ctx.lineWidth = 2 / cam.sysZoom;
          ctx.beginPath();
          ctx.ellipse(x, y, r * 1.75, r * 0.55, 0.4, 0, Math.PI * 2);
          ctx.stroke();
        }
      }
      const towns = snap.planetInfo?.[pl.id]?.towns;
      const map = towns && mapSize(pl.radius);
      if (map) {
        const lights = towns.map((t) => ({ around: (t.hex % map.width) / map.width, up: 1 - (Math.floor(t.hex / map.width) + 0.5) / map.height, stage: t.stage, look: t.look, project: t.project }));
        // A monument beside whatever else the colony has.
        const seen = [...lights, ...towns.flatMap((t, i) => (t.monument ? [{ ...lights[i], around: lights[i].around + (t.project ? 0.06 : 0), project: t.monument }] : []))];
        this.art.drawTowns(ctx, pl.id, lights, x, y, r, snap.simTime);
        this.art.drawProjects(ctx, pl.id, seen, TOWN_LOOKS[snap.planetInfo?.[pl.id]?.world ?? ''] ?? TOWN_LOOKS['Rocky Barren'], x, y, r, snap.simTime);
      }
      const monuments = monumentsBySystem(snap).get(sys.star.id)?.filter((m) => m.planetId === pl.id) ?? [];
      monuments.forEach((m, i) => this.drawName(x, y - r - (24 + 15 * i) / cam.sysZoom, monumentName(m), '#ffd98a', cam.sysZoom));
      if (op) {
        ctx.strokeStyle = op.tier === 'colony' ? '#5bbd86' : '#e5a445';
        ctx.lineWidth = 1.8 / cam.sysZoom;
        ctx.beginPath();
        ctx.arc(x, y, r + 7, 0, Math.PI * 2);
        ctx.stroke();
        this.drawName(
          x,
          y - r - 13 / cam.sysZoom,
          op.tier === 'colony' ? `Colony, ${Math.floor(op.population)} people` : `Outpost, level ${op.extractorLevel}`,
          op.tier === 'colony' ? '#5bbd86' : '#e5a445',
          cam.sysZoom,
        );
      }
      const neighbour = !op && towns?.find((t) => t.name);
      if (neighbour) this.drawName(x, y - r - 13 / cam.sysZoom, neighbour.name!, 'rgba(255, 213, 138, 0.8)', cam.sysZoom);
      if (selected) this.drawSelectionBrackets(x, y, r + 10, '#4cc9c0', cam.sysZoom);
      this.drawName(x, y + r + 14 / cam.sysZoom, pl.name, selected ? '#e6edf3' : 'rgba(155, 174, 196, 0.62)', cam.sysZoom);
    }

    // Stations (Cradle Exchange)
    for (const st of sys.stations) {
      const selected = p.selectedTargetId === st.id;
      ctx.save();
      ctx.setLineDash([5 / cam.sysZoom, 5 / cam.sysZoom]);
      ctx.strokeStyle = selected ? 'rgba(76, 201, 192, 0.55)' : 'rgba(76, 201, 192, 0.24)';
      ctx.lineWidth = 1.2 / cam.sysZoom;
      ctx.beginPath();
      ctx.arc(st.x, st.y, st.dockRadius, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();

      if (!this.picture('station', st.x, st.y, 27, 0.26, '#4cc9c0', cam.sysZoom, TILT)) {
        ctx.save();
        ctx.translate(st.x, st.y);
        ctx.rotate(snap.simTime * 0.14);
        ctx.strokeStyle = '#4cc9c0';
        ctx.fillStyle = '#142632';
        ctx.lineWidth = 2 / cam.sysZoom;
        this.drawPolygon(0, 0, 24, 8);
        ctx.fill();
        ctx.stroke();

        ctx.strokeStyle = '#e5a445';
        ctx.lineWidth = 1.4 / cam.sysZoom;
        ctx.beginPath();
        ctx.arc(0, 0, 10, 0, Math.PI * 2);
        ctx.stroke();
        ctx.restore();
      }

      if (selected) this.drawSelectionBrackets(st.x, st.y, 34, '#4cc9c0', cam.sysZoom);
      this.drawName(st.x, st.y - (this.art.works ? 42 : 36) - 10 / cam.sysZoom, st.name, '#4cc9c0', cam.sysZoom);
    }

    // Player & Shared Modular 5x5 Structures
    const localStructures: Array<ModularStructure & { ownerCallsign?: string; tollCredits?: number }> = allStations(snap).filter((s) => s.systemId === sys.star.id);
    for (const ms of localStructures) {
      const selected = p.selectedTargetId === ms.id;
      ctx.save();
      ctx.setLineDash([4 / cam.sysZoom, 4 / cam.sysZoom]);
      ctx.strokeStyle = selected ? 'rgba(229, 164, 69, 0.58)' : 'rgba(148, 175, 204, 0.22)';
      ctx.lineWidth = 1.1 / cam.sysZoom;
      ctx.beginPath();
      ctx.arc(ms.x, ms.y, STRUCTURE_DOCK_RADIUS, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();

      const reach = this.drawStructure(ms, sys.drones, snap.simTime, cam.sysZoom);

      if (selected) this.drawSelectionBrackets(ms.x, ms.y, reach + 4, '#e5a445', cam.sysZoom);
      this.drawName(ms.x, ms.y - reach - 8 - 8 / cam.sysZoom, ms.name, ms.hasJumpRelay ? '#5de0d6' : '#e5a445', cam.sysZoom);
      if (ms.ownerCallsign && ms.tollCredits && ms.tollCredits > 0) {
        this.drawName(ms.x, ms.y + reach + 8 + 8 / cam.sysZoom, `Toll ${ms.tollCredits} cr`, '#e5a445', cam.sysZoom);
      }
    }

    // Hydrated AI Automated Fleet Ships
    for (const ship of snap.fleetShips) {
      if (getAutomatedShipVisibleSystemId(ship) !== sys.star.id) continue;
      if (ship.x === 0 && ship.y === 0) continue;
      const selected = p.selectedTargetId === ship.id;
      const col = ship.role === 'escort' ? '#4cc9c0' : ship.role === 'hauler' ? '#e5a445' : '#5bbd86';
      ctx.save();
      ctx.translate(ship.x, ship.y);
      ctx.strokeStyle = col;
      ctx.globalAlpha = 0.28;
      ctx.lineWidth = 1.1 / cam.sysZoom;
      ctx.beginPath();
      ctx.arc(0, 0, 14, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();
      if (selected) this.drawSelectionBrackets(ship.x, ship.y, 18, col, cam.sysZoom);
      this.drawName(ship.x, ship.y + 16 / cam.sysZoom, ship.role === 'miner' ? 'Mining ship' : ship.role === 'hauler' ? 'Hauler' : 'Escort', col, cam.sysZoom);
      if (ship.damage) {
        ctx.fillStyle = 'rgba(0,0,0,0.6)';
        ctx.fillRect(ship.x - 14, ship.y - 24, 28, 4);
        ctx.fillStyle = ship.damage > 0.7 ? '#e05a4f' : col;
        ctx.fillRect(ship.x - 14, ship.y - 23.5, 28 * (1 - ship.damage), 3);
      }
      const aiHull = ship.role === 'escort' ? 'vesper' : ship.role === 'hauler' ? 'freighter' : 'kestrel';
      if (this.picture(aiHull, ship.x, ship.y, 11, ship.angle, col, cam.sysZoom)) continue;
      ctx.save();
      ctx.translate(ship.x, ship.y);
      ctx.rotate(ship.angle);
      ctx.fillStyle = '#0f1822';
      ctx.strokeStyle = col;
      ctx.lineWidth = (selected ? 2.2 : 1.7) / cam.sysZoom;
      ctx.beginPath();
      traceShip(ctx, aiHull, 11);
      ctx.fill();
      ctx.stroke();
      // Subtle thruster accent
      ctx.fillStyle = col;
      ctx.beginPath();
      ctx.arc(-6, 0, 1.8, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }

    this.drawVessels(snap, cam.sysZoom);
    this.drawShuttle(snap, cam.sysZoom);
    const { boat } = snap.player;
    if (boat && !snap.player.jumpTransit) {
      this.drawPlayerShip(boat.x, boat.y, boat.angle, boat.hullId, 120, 0, cam.sysZoom, '#4cc9c0', 0, '');
      this.drawName(boat.x, boat.y + SHIP_UNIT * sizeOf(boat.hullId) + 8 / cam.sysZoom, 'Your crew', '#4cc9c0', cam.sysZoom);
    }

    // Remote Multiplayer Peers
    const others = flyers(snap)?.peers;
    if (others?.length) {
      const wing = new Set(mates(snap).map((m) => m.playerId));
      for (const peer of others) {
        if (peer.dockedStationId) continue;
        const color = wing.has(peer.playerId) ? WING_COLOR : '#e5a445';
        const speed = Math.hypot(peer.vx, peer.vy);
        const shieldPct = peer.maxShield > 0 ? peer.shield / peer.maxShield : 0;
        this.drawPlayerShip(peer.x, peer.y, peer.angle, peer.hullId, speed, shieldPct, cam.sysZoom, color, damageLevel(peer.hull, peer.maxHull), peer.mounts && peer.bays ? lookOf({ mounts: peer.mounts, bays: peer.bays }) : '', undefined, isHeavy(peer.hullId) ? (peer.gunAngle ?? 0) : undefined);
        this.drawName(peer.x, peer.y - 20 * (sizeOf(peer.hullId) - 1) - 19 / cam.sysZoom, peer.callsign, color, cam.sysZoom);
        if (wing.has(peer.playerId)) this.drawMate(snap, peer, cam);
      }
    }

    this.drawPointedAt(snap, cam.sysZoom);

    if (sky?.kind === 'comet') drawComet(skyAt, sky);

    // Asteroids
    for (const ast of sys.asteroids) {
      const res = RESOURCES[ast.resourceId];
      const selected = p.selectedTargetId === ast.id;
      if (this.dig?.hides === ast.id) continue; // drawn below, as the pilot takes it apart
      ctx.save();
      ctx.translate(ast.x, ast.y);
      if (!this.picture(ast.resourceId as ObjectKind, 0, 0, ast.radius * 1.12, idNumber(ast.id) * Math.PI * 2, res.color, cam.sysZoom, TILT)) {
        ctx.fillStyle = '#18212b';
        ctx.strokeStyle = res.color;
        ctx.lineWidth = (selected ? 2.2 : 1.4) / cam.sysZoom;
        this.drawAsteroidPolygon(ast.radius, ast.id);
        ctx.fill();
        ctx.stroke();
      }

      // Remaining ore gauge arc
      const pct = ast.amount / ast.maxAmount;
      ctx.strokeStyle = res.color;
      ctx.globalAlpha = 0.55;
      ctx.lineWidth = 2 / cam.sysZoom;
      ctx.beginPath();
      ctx.arc(0, 0, ast.radius + 5, -Math.PI * 0.5, -Math.PI * 0.5 + Math.PI * 2 * pct);
      ctx.stroke();
      ctx.restore();

      if (selected) this.drawSelectionBrackets(ast.x, ast.y, ast.radius + 10, res.color, cam.sysZoom);
      if (selected) this.nameAsteroid(ast, cam.sysZoom, true);
    }
    if (this.dig) this.dig.draw(snap, this.digPainter(snap, cam));
    for (const ast of sys.asteroids) if (ast.id !== p.selectedTargetId && ast.id !== this.dig?.hides) this.nameAsteroid(ast, cam.sysZoom, false);

    // Derelict Megastructures
    for (const der of sys.derelicts) {
      const selected = p.selectedTargetId === der.id;
      ctx.save();
      ctx.translate(der.x, der.y);
      ctx.strokeStyle = der.salvaged ? '#58697d' : '#f2cc8f';
      ctx.fillStyle = der.salvaged ? '#121820' : '#262119';
      ctx.lineWidth = 2 / cam.sysZoom;

      if (!this.picture('derelict', 0, 0, 30, idNumber(der.id) * Math.PI * 2, der.salvaged ? '#58697d' : '#f2cc8f', cam.sysZoom, TILT)) {
        // Fractured megastructure ring & spine
        ctx.beginPath();
        ctx.moveTo(-24, -10);
        ctx.lineTo(14, -16);
        ctx.lineTo(26, 4);
        ctx.lineTo(6, 18);
        ctx.lineTo(-18, 12);
        ctx.closePath();
        ctx.fill();
        ctx.stroke();
      }

      if (!der.salvaged && der.salvageProgress > 0) {
        ctx.strokeStyle = '#f2cc8f';
        ctx.lineWidth = 3 / cam.sysZoom;
        ctx.beginPath();
        ctx.arc(0, 0, der.radius + 8, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * der.salvageProgress);
        ctx.stroke();
      }
      ctx.restore();

      if (selected) this.drawSelectionBrackets(der.x, der.y, 34, '#f2cc8f', cam.sysZoom);
      this.drawName(
        der.x,
        der.y - 30 / cam.sysZoom,
        der.salvaged ? `${der.name}, empty` : der.name,
        der.salvaged ? '#64768c' : '#f2cc8f',
        cam.sysZoom,
      );
    }

    // Wrecks (drone & persistent player wrecks)
    for (const wr of sys.wrecks) {
      const selected = p.selectedTargetId === wr.id;
      const col = wr.origin === 'player' ? '#4cc9c0' : '#e5a445';
      if (!this.picture('wreck', wr.x, wr.y, 13, idNumber(wr.id) * Math.PI * 2, col, cam.sysZoom, TILT)) {
        ctx.save();
        ctx.translate(wr.x, wr.y);
        ctx.rotate(Math.PI / 4);
        ctx.strokeStyle = col;
        ctx.fillStyle = 'rgba(22, 30, 40, 0.9)';
        ctx.lineWidth = 1.6 / cam.sysZoom;
        ctx.strokeRect(-8, -8, 16, 16);
        ctx.fillRect(-8, -8, 16, 16);
        ctx.restore();
      }

      if (wr.search && p.order.type === 'SALVAGE' && p.order.targetId === wr.id && p.salvageSec) this.drawSearch(wr, p.salvageSec, cam.sysZoom);
      else if (selected) this.drawSelectionBrackets(wr.x, wr.y, 18, col, cam.sysZoom);
      this.drawName(wr.x, wr.y + 18 / cam.sysZoom, wr.name, col, cam.sysZoom);
    }

    if (sky?.kind === 'nova') drawNova(skyAt, snap, sky);
    const convoy = snap.distress?.find((c) => c.systemId === sys.star.id);
    if (convoy) this.drawConvoy(convoy, cam.sysZoom);
    const nest = snap.nests?.find((n) => n.systemId === sys.star.id);
    if (nest) this.drawNest(nest, p, snap.simTime, cam.sysZoom);
    const fort = snap.strongholds?.find((s) => s.systemId === sys.star.id);
    if (fort) this.drawStronghold(fort, sys.drones, p, snap.simTime, cam.sysZoom);
    for (const raid of snap.raids?.raids ?? []) if (raid.systemId === sys.star.id) this.drawRaid(snap, raid, cam.sysZoom);
    if (landmark && landmark.kind !== 'black_hole') this.drawLandmark(landmark, snap.simTime, cam.sysZoom);
    for (const m of monumentsBySystem(snap).get(sys.star.id) ?? []) if (!m.planetId) this.drawMonument(m, snap, cam.sysZoom);

    const waits = hunterWaits(snap);
    if (waits) this.drawWaitingHunter(waits, snap.simTime, cam.sysZoom);

    for (const dr of sys.drones) this.drawDroneAura(dr, p, cam.sysZoom);
    if (this.art.works) this.effects.drawTrails(ctx, performance.now());

    // Rogue Drones
    for (const dr of sys.drones) {
      if (dr.covered && !dr.hunter?.flees) continue;
      const selected = p.selectedTargetId === dr.id;
      if (selected) {
        ctx.save();
        ctx.setLineDash([4 / cam.sysZoom, 4 / cam.sysZoom]);
        ctx.strokeStyle = 'rgba(224, 90, 79, 0.28)';
        ctx.lineWidth = 1 / cam.sysZoom;
        ctx.beginPath();
        ctx.arc(dr.x, dr.y, dr.weaponRange, 0, Math.PI * 2);
        ctx.stroke();
        ctx.restore();
      }

      const { fixed } = DRONE_TYPES[dr.variant];
      const radius = radiusOf(dr);
      const scale = radius / 16;
      const shape = dr.variant as FlyingVariant;
      const veiled = dr.hunter?.veil;
      if (dr.hunter) this.drawHunterMood(dr, dr.hunter, snap.simTime, cam.sysZoom);
      const kind = (dr.hunter ? `hunter_${dr.hunter.look}${dr.hunter.scar ? '_scar' : ''}` : shape) as ObjectKind;
      if (veiled) {
        ctx.save();
        ctx.globalAlpha = 0.22 + 0.08 * Math.sin(snap.simTime * 5);
      }
      if (!fixed && !this.picture(kind, dr.x, dr.y, DRONE_UNIT * scale, dr.angle, '#e05a4f', cam.sysZoom)) {
        ctx.save();
        ctx.translate(dr.x, dr.y);
        ctx.rotate(dr.angle);
        ctx.fillStyle = '#2c1417';
        ctx.strokeStyle = '#e05a4f';
        ctx.lineWidth = 1.8 / cam.sysZoom;
        ctx.beginPath();
        DRONE_SHAPES[shape].forEach(([x, y], i) => (i ? ctx.lineTo(x * scale, y * scale) : ctx.moveTo(x * scale, y * scale)));
        ctx.closePath();
        ctx.fill();
        ctx.stroke();
        if (dr.variant === 'mender') {
          ctx.strokeStyle = '#8fd694';
          ctx.beginPath();
          ctx.moveTo(-5, 0);
          ctx.lineTo(5, 0);
          ctx.moveTo(0, -5);
          ctx.lineTo(0, 5);
          ctx.stroke();
        }
        ctx.restore();
      }

      if (veiled) ctx.restore();
      if (!fixed && !veiled) this.drawMarker(dr.x, dr.y, dr.angle, DRONE_UNIT * scale, dr.hunter ? HUNTER_COLOR : '#e05a4f', cam.sysZoom);

      // Drone mini HP/Shield bar
      const big = Math.max(1, scale / 1.5);
      const bw = 28 * big;
      const bx = dr.x - bw / 2;
      const by = dr.y - radius - 8;
      if (fixed) {
        // Over the busy picture of a stronghold only a thick bar can be read, and the bar at the top says what to shoot at.
        const [wide, high] = [radius * 2, 7 / cam.sysZoom];
        ctx.fillStyle = 'rgba(5, 7, 12, 0.9)';
        ctx.fillRect(dr.x - wide / 2 - 2, by - 2, wide + 4, high + 4);
        ctx.fillStyle = dr.shield > 0 ? '#4cc9c0' : '#ff7a6b';
        ctx.fillRect(dr.x - wide / 2, by, wide * (dr.shield > 0 ? dr.shield / dr.maxShield : dr.hull / dr.maxHull), high);
        if (selected) this.drawSelectionBrackets(dr.x, dr.y, radius, '#ffffff', cam.sysZoom);
        continue;
      }
      ctx.fillStyle = 'rgba(0,0,0,0.6)';
      ctx.fillRect(bx, by, bw, 5);
      ctx.fillStyle = '#4cc9c0';
      ctx.fillRect(bx, by, bw * (dr.shield / (dr.maxShield || 1)), 2);
      ctx.fillStyle = '#e05a4f';
      ctx.fillRect(bx, by + 3, bw * (dr.hull / dr.maxHull), 2);

      if (selected) this.drawSelectionBrackets(dr.x, dr.y, dr.hunter ? radius * 1.25 : 24 * big, '#e05a4f', cam.sysZoom);
      if (dr.variant !== 'swarm' || selected) this.drawName(dr.x, dr.y + radius + 10 / cam.sysZoom, combatAim === null || dr.hunter ? dr.name : DRONE_TYPES[dr.variant].label, dr.hunter ? HUNTER_COLOR : '#e05a4f', cam.sysZoom);
    }

    // Active Mining & Salvage Beams
    for (const beam of sys.beams) {
      if (this.dig?.state?.way === 'crack' && beam.kind === 'mining' && Math.hypot(beam.x1 - p.x, beam.y1 - p.y) < 14) continue; // drawn with the finger
      ctx.save();
      ctx.strokeStyle = beam.color;
      ctx.lineWidth = (beam.kind === 'mining' ? 2.4 : beam.kind === 'lance' ? 4.5 : 2.8) / cam.sysZoom;
      ctx.beginPath();
      const from = beam.barrels ? sideBySide(beam.barrels, beam.x2 - beam.x1, beam.y2 - beam.y1).map(([x, y]) => [beam.x1 + x, beam.y1 + y]) : this.muzzles(beam, localStructures);
      for (const [x, y] of from) {
        ctx.moveTo(x, y);
        ctx.lineTo(beam.x2, beam.y2);
      }
      this.strokeLight(beam.kind === 'lance' ? 7 : 4);

      // Impact glow pulse
      const pulseR = (beam.kind === 'lance' ? 24 : 16) + Math.sin(snap.simTime * 18) * 4;
      ctx.globalAlpha = 0.9;
      ctx.globalCompositeOperation = 'lighter';
      ctx.drawImage(this.art.glow(beam.color), beam.x2 - pulseR, beam.y2 - pulseR, pulseR * 2, pulseR * 2);
      ctx.restore();
    }

    // Projectiles
    for (const proj of sys.projectiles) {
      if (proj.kind === 'missiles') {
        for (const [x, y] of sideBySide(proj.barrels ?? 1, proj.vx, proj.vy, 14)) this.drawMissile(proj, x, y, cam.sysZoom);
        continue;
      }
      if (proj.kind === 'mine') {
        this.drawMine(proj, cam.sysZoom);
        continue;
      }
      const rail = proj.kind === 'railgun';
      const tail = rail ? 0.05 : 0.025;
      ctx.strokeStyle = rail ? '#e8fbf9' : proj.color;
      ctx.lineWidth = (rail ? 4 : 2.4) / cam.sysZoom;
      ctx.beginPath();
      for (const [x, y] of sideBySide(proj.barrels ?? 1, proj.vx, proj.vy)) {
        ctx.moveTo(proj.x + x, proj.y + y);
        ctx.lineTo(proj.x + x - proj.vx * tail, proj.y + y - proj.vy * tail);
      }
      this.strokeLight(rail ? 9 : 6);
    }

    if (p.jumpSpool) this.drawSpool(p.x, p.y, p.angle, 1 - p.jumpSpool.remaining / p.jumpSpool.duration, p.jumpSpool.isRelayJump ? JUMP_COLORS.relay : JUMP_COLORS.near);

    // Explosions and hits, under the player's own ship
    if (this.art.works) this.effects.drawSparks(ctx, this.art);
    this.dig?.drawWords(this.digPainter(snap, cam));

    // Local Scan Pulse ring
    if (snap.scanPulse) {
      const progress = snap.scanPulse.age / snap.scanPulse.duration;
      const radius = progress * 950;
      ctx.strokeStyle = `rgba(76, 201, 192, ${Math.max(0, 0.75 * (1 - progress))})`;
      ctx.lineWidth = 2.5 / cam.sysZoom;
      ctx.beginPath();
      ctx.arc(p.x, p.y, radius, 0, Math.PI * 2);
      ctx.stroke();
    }

    // Player Active Order Telemetry Vector
    if (!p.dockedStationId) {
      if (combatAim === null) this.drawOrderOverlay(snap, cam.sysZoom);
      else this.drawCombatOverlay(snap, combatAim, cam.sysZoom);
      this.drawPlayerShip(p.x, p.y, isHeavy(p.hullId) ? p.angle : (combatAim ?? p.angle), p.hullId, Math.hypot(p.vx, p.vy), p.shield / snap.stats.maxShield, cam.sysZoom, undefined, damageLevel(p.hull, snap.stats.maxHull), lookOf(flownShip(p)), undefined, isHeavy(p.hullId) ? (p.gunAngle ?? 0) : undefined);
    }

    ctx.restore();

    // Brief cyan-white deceleration flash when dropping out of lightspeed
    if (p.emergenceFlash > 0.01) {
      const grad = ctx.createRadialGradient(
        this.width * 0.5,
        this.height * 0.5,
        10,
        this.width * 0.5,
        this.height * 0.5,
        Math.max(this.width, this.height) * 0.7,
      );
      grad.addColorStop(0, `rgba(195, 248, 244, ${p.emergenceFlash * 0.52})`);
      grad.addColorStop(1, 'rgba(76, 201, 192, 0)');
      ctx.fillStyle = grad;
      ctx.fillRect(0, 0, this.width, this.height);
    }
  }

  /** The zoom at which the whole galaxy fits on the screen. */
  get minMapZoom(): number {
    return Math.min(this.width, this.height) / (2 * GLOW_REACH);
  }

  private renderArchipelagoView(
    snap: SimStateSnapshot,
    cam: CameraState,
    selectedStarId: string | null,
    hoveredStarId: string | null,
  ): void {
    const ctx = this.ctx;
    const currentStar = snap.activeSystem.star;

    const names: MapLabel[] = [];
    /** Names are drawn at the end, where the most important ones win the room. */
    const name = (x: number, y: number, text: string, color: string, rank: number, otherY?: number) => {
      const toX = (v: number) => (v - cam.mapX) * cam.mapZoom + this.width / 2;
      const toY = (v: number) => (v - cam.mapY) * cam.mapZoom + this.height / 2;
      names.push({ x: toX(x), y: toY(y), text, color, rank, orAt: otherY === undefined ? undefined : { x: toX(x), y: toY(otherY) } });
    };

    ctx.save();
    ctx.translate(this.width * 0.5, this.height * 0.5);
    ctx.scale(cam.mapZoom, cam.mapZoom);
    ctx.translate(-cam.mapX, -cam.mapY);

    const wide = cam.mapZoom < GALAXY_ZOOM;
    const light = galaxyGlow(snap.clusters);
    ctx.save();
    ctx.globalAlpha = 0.9 - 0.65 * Math.min(1, cam.mapZoom / 6);
    ctx.drawImage(light, -GLOW_REACH, -GLOW_REACH, GLOW_REACH * 2, GLOW_REACH * 2);
    ctx.restore();

    // Concentric subtle Void Distance Reference Rings (10.5, 28, 46 LY from Cradle Core)
    ctx.lineWidth = 1 / cam.mapZoom;
    // The label of a wide ring sits where the ring is in view.
    const heading = wide ? -Math.PI / 2 : Math.atan2(cam.mapY, cam.mapX);
    // Past these two rings the hazards are 4 and 5. They turn green once the ship can live there.
    const safe = (hazard: number) => snap.stats.hazardRating >= hazard;
    const need = (hazard: number) => (safe(hazard) ? 'your ship can live here' : `needs hazard rating ${hazard}`);
    const danger = (hazard: number) => {
      const rgb = safe(hazard) ? '91, 189, 134' : hazard === 4 ? '201, 160, 255' : '255, 138, 122';
      return { col: `rgba(${rgb}, ${safe(hazard) ? 0.3 : 0.2})`, textCol: `rgba(${rgb}, 0.68)` };
    };
    const refRings = [
      { r: 10.5, label: '', angle: 0, col: 'rgba(91, 189, 134, 0.22)', textCol: 'rgba(91, 189, 134, 0.62)' },
      { r: 28, label: 'Frontier begins, 28 LY', angle: -Math.PI * 0.24, col: 'rgba(229, 164, 69, 0.18)', textCol: 'rgba(229, 164, 69, 0.56)' },
      { r: 46, label: 'Deep Void begins, 46 LY', angle: -Math.PI * 0.24, col: 'rgba(224, 90, 79, 0.16)', textCol: 'rgba(224, 90, 79, 0.52)' },
      { r: RULES.galaxy.outerLY, label: `Outer Arms, 350 LY · ${need(4)}`, angle: heading, ...danger(4) },
      { r: RULES.galaxy.farLY, label: `Far Reaches, 1,000 LY · ${need(5)}`, angle: heading, ...danger(5) },
      { r: RULES.galaxy.radiusLY, label: 'The Rim, 2,000 LY', angle: heading, col: 'rgba(230, 237, 243, 0.16)', textCol: 'rgba(230, 237, 243, 0.6)' },
    ];
    for (const ring of refRings) {
      if (wide && ring.r < 100) continue;
      ctx.strokeStyle = ring.col;
      ctx.beginPath();
      ctx.arc(0, 0, ring.r, 0, Math.PI * 2);
      ctx.stroke();
      if (ring.label) {
        const lx = Math.cos(ring.angle) * (ring.r + 3.4);
        const ly = Math.sin(ring.angle) * (ring.r + 2.2);
        name(lx, ly, ring.label, ring.textCol, LABEL_RANK.ring);
      }
    }

    // Current Ship's Scanner Range (dashed amber) and Jump Drive Range (solid teal)
    ctx.save();
    ctx.setLineDash([4 / cam.mapZoom, 4 / cam.mapZoom]);
    ctx.strokeStyle = 'rgba(229, 164, 69, 0.42)';
    ctx.lineWidth = 1.3 / cam.mapZoom;
    ctx.beginPath();
    ctx.arc(currentStar.x, currentStar.y, scanRangeHere(snap), 0, Math.PI * 2);
    ctx.stroke();
    ctx.restore();

    ctx.strokeStyle = 'rgba(76, 201, 192, 0.55)';
    ctx.fillStyle = 'rgba(76, 201, 192, 0.04)';
    ctx.lineWidth = 1.6 / cam.mapZoom;
    ctx.beginPath();
    ctx.arc(currentStar.x, currentStar.y, snap.stats.jumpRangeLY, 0, Math.PI * 2);
    ctx.fill();
    ctx.stroke();

    // How far the black hole here can fling the ship
    const marks = landmarksIn(snap);
    const atHole = marks.sites.get(currentStar.id) === 'black_hole';
    if (atHole) {
      ctx.strokeStyle = 'rgba(255, 154, 74, 0.6)';
      ctx.beginPath();
      ctx.arc(currentStar.x, currentStar.y, LANDMARKS.blackHole.flingLY, 0, Math.PI * 2);
      ctx.stroke();
    }

    // Expanding Deep-Space Scan Pulse on Map
    if (snap.scanPulse) {
      const progress = snap.scanPulse.age / snap.scanPulse.duration;
      const r = progress * snap.scanPulse.maxRangeLY;
      ctx.strokeStyle = `rgba(76, 201, 192, ${Math.max(0, 0.9 * (1 - progress))})`;
      ctx.lineWidth = 2.5 / cam.mapZoom;
      ctx.beginPath();
      ctx.arc(snap.scanPulse.x, snap.scanPulse.y, r, 0, Math.PI * 2);
      ctx.stroke();
    }

    // Cluster Halos & Uncharted Signatures
    const halfW = this.width / 2 / cam.mapZoom + MAP_CULL_MARGIN_LY;
    const halfH = this.height / 2 / cam.mapZoom + MAP_CULL_MARGIN_LY;
    const inView = (x: number, y: number) => Math.abs(x - cam.mapX) <= halfW && Math.abs(y - cam.mapY) <= halfH;
    const showNames = cam.mapZoom >= MAP_NAMES_ZOOM;
    const starOf = (id: string) => starById(snap.knownStars, id);
    for (const [i, n] of marks.nebulae.entries()) {
      const half = n.radiusLY * 1.5;
      if (Math.abs(n.x - cam.mapX) > halfW + half || Math.abs(n.y - cam.mapY) > halfH + half) continue;
      const cloud = this.art.cloud(NEBULA_COLORS[i % NEBULA_COLORS.length], i % 4, true);
      if (cloud) {
        ctx.save();
        ctx.globalCompositeOperation = 'lighter';
        // One that gathers into a star thins out in its last month.
        ctx.globalAlpha = 0.6 * (n.untilMs ? Math.max(0.25, Math.min(1, (n.untilMs - Date.now()) / (30 * 86400000))) : 1);
        ctx.translate(n.x, n.y);
        ctx.rotate(i * 2.4);
        ctx.drawImage(cloud, -half, -half, half * 2, half * 2);
        ctx.restore();
      } else {
        const fog = ctx.createRadialGradient(n.x, n.y, 0, n.x, n.y, half);
        fog.addColorStop(0, `${NEBULA_COLORS[i % NEBULA_COLORS.length]}44`);
        fog.addColorStop(1, `${NEBULA_COLORS[i % NEBULA_COLORS.length]}00`);
        ctx.fillStyle = fog;
        ctx.beginPath();
        ctx.arc(n.x, n.y, half, 0, Math.PI * 2);
        ctx.fill();
      }
      if (cam.mapZoom > 0.75 && !showNames) {
        name(n.x, n.y, `${n.name} Nebula`, 'rgba(206, 190, 255, 0.85)', LABEL_RANK.place);
      }
    }
    const visible = starsInBox(snap.knownStars, cam.mapX - halfW, cam.mapY - halfH, cam.mapX + halfW, cam.mapY + halfH);
    const charted = visible.filter((s) => snap.chartedSystemIds.has(s.id));
    const clusterCenterMap = new Map<string, ClusterSummary>();
    for (const cl of snap.clusters) {
      if (!inView(cl.centerX, cl.centerY)) continue;
      clusterCenterMap.set(cl.id, cl);
      if (wide) continue;
      const anyCharted = cl.starIds.some((id) => snap.chartedSystemIds.has(id));
      const haloRadius = cl.id === 'cluster-core' ? 10.2 : 8.2;
      const tint = cl.security === 'CORE' ? '#5bbd86' : !anyCharted ? '#6f88a8' : cl.hazardLevel >= 2 ? '#e0584a' : '#e5a445';
      const cloud = this.art.cloud(tint, Math.floor(idNumber(cl.id) * 4));
      if (cloud) {
        const half = haloRadius * 1.75;
        ctx.save();
        ctx.globalCompositeOperation = 'lighter';
        ctx.globalAlpha = anyCharted ? 0.85 : 0.55;
        ctx.translate(cl.centerX, cl.centerY);
        ctx.rotate(idNumber(cl.id, 1) * Math.PI * 2);
        ctx.drawImage(cloud, -half, -half, half * 2, half * 2);
        ctx.restore();
      }
      if (!cloud) {
        const grad = ctx.createRadialGradient(cl.centerX, cl.centerY, 1, cl.centerX, cl.centerY, haloRadius);
        if (cl.security === 'CORE') {
          grad.addColorStop(0, 'rgba(91, 189, 134, 0.14)');
          grad.addColorStop(1, 'rgba(91, 189, 134, 0)');
        } else if (anyCharted) {
          grad.addColorStop(0, cl.hazardLevel >= 2 ? 'rgba(224, 90, 79, 0.16)' : 'rgba(229, 164, 69, 0.15)');
          grad.addColorStop(1, 'rgba(229, 164, 69, 0)');
        } else {
          grad.addColorStop(0, 'rgba(130, 155, 185, 0.11)');
          grad.addColorStop(1, 'rgba(130, 155, 185, 0)');
        }
        ctx.fillStyle = grad;
        ctx.beginPath();
        ctx.arc(cl.centerX, cl.centerY, haloRadius, 0, Math.PI * 2);
        ctx.fill();
      }

      const label = anyCharted
        ? `${cl.name}${cl.hazardLevel > 0 ? ` · hazard ${cl.hazardLevel}` : ''}`
        : `Unexplored · ${cl.distanceLY.toFixed(0)} LY`;
      if (cam.mapZoom < (anyCharted ? MAP_CLUSTER_NAMES_ZOOM : MAP_NAMES_ZOOM)) continue;
      name(
        cl.centerX,
        cl.centerY - haloRadius - 1.8,
        label,
        anyCharted ? '#9fc6e8' : 'rgba(150, 170, 194, 0.75)',
        anyCharted ? LABEL_RANK.cluster : LABEL_RANK.unknown,
        cl.centerY + haloRadius + 1.8,
      );
    }

    if (cam.mapZoom < MAP_REGION_NAMES_ZOOM && cam.mapZoom > 0.75) {
      const known = (cl: ClusterSummary) => cl.starIds.some((id) => snap.chartedSystemIds.has(id));
      for (const r of knownRegions(snap.clusters, inView, known)) {
        const trait = TRAIT_INFO[r.trait];
        name(r.x, r.y - 24 / cam.mapZoom, r.name, 'rgba(230, 237, 243, 0.92)', LABEL_RANK.region);
        name(r.x, r.y - 8 / cam.mapZoom, trait.label, trait.color, LABEL_RANK.region - 1);
      }
    }

    // Intra-cluster links between charted stars
    ctx.strokeStyle = 'rgba(148, 175, 204, 0.24)';
    ctx.lineWidth = 1.2 / cam.mapZoom;
    for (const star of wide ? [] : charted) {
      for (const nId of star.neighbors) {
        if (nId < star.id || !snap.chartedSystemIds.has(nId)) continue;
        const n = starOf(nId);
        if (!n) continue;
        ctx.beginPath();
        ctx.moveTo(star.x, star.y);
        ctx.lineTo(n.x, n.y);
        ctx.stroke();
      }
    }

    // Jump Relay Network Conduits bridging Void Gulfs
    const relayStarIds = new Set<string>();
    for (const link of snap.relayLinks) relayStarIds.add(link.fromSystemId).add(link.toSystemId);
    const linkKey = `${snap.relayLinks.map((l) => l.fromSystemId + l.toSystemId).join()}|${snap.chartedSystemIds.size}|${selectedStarId}`;
    if (linkKey !== this.shownLinksKey) {
      this.shownLinksKey = linkKey;
      // Every relay near the Core reaches Cradle, so choosing Cradle adds nothing.
      this.shownLinks = shownRelayLinks(snap, selectedStarId === CORE_HOME_SYSTEM_ID ? null : selectedStarId);
    }
    for (const link of this.shownLinks) {
      const a = starOf(link.fromSystemId);
      const b = starOf(link.toSystemId);
      if (!a || !b) continue;
      ctx.save();
      ctx.strokeStyle = 'rgba(93, 224, 214, 0.62)';
      ctx.lineWidth = 2.0 / cam.mapZoom;
      ctx.setLineDash([6 / cam.mapZoom, 4 / cam.mapZoom]);
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.lineTo(b.x, b.y);
      if (this.art.works) ctx.setLineDash([]);
      this.strokeLight(7 / cam.mapZoom);
      ctx.setLineDash([]);
      for (let i = 0; i < 3; i++) {
        const pulseT = (snap.simTime * 0.14 + i / 3) % 1;
        this.mapLight(a.x + (b.x - a.x) * pulseT, a.y + (b.y - a.y) * pulseT, 2.6, '#5de0d6', cam.mapZoom);
      }
      ctx.restore();
    }

    // Gliding AI Hauler Transit Blips
    for (const ship of snap.fleetShips) {
      const goingHome = ship.state === 'recalled' || ship.state === 'transit_back';
      if (ship.state !== 'recalled' && (ship.role !== 'hauler' || (!goingHome && ship.state !== 'transit_out'))) continue;
      const from = starOf(goingHome ? ship.targetSystemId : ship.homeSystemId);
      const to = starOf(goingHome ? ship.homeSystemId : ship.targetSystemId);
      if (!from || !to) continue;
      const t = Math.max(0, Math.min(1, ship.cycleProgress));
      const bx = from.x + (to.x - from.x) * t;
      const by = from.y + (to.y - from.y) * t;
      this.mapLight(bx, by, 2.8, '#e5a445', cam.mapZoom);
    }

    // Draw Stars (Charted vs Uncharted Faint Signatures)
    if (this.route.length > 0) {
      ctx.save();
      ctx.strokeStyle = 'rgba(229, 164, 69, 0.85)';
      ctx.lineWidth = 2 / cam.mapZoom;
      ctx.setLineDash([7 / cam.mapZoom, 5 / cam.mapZoom]);
      ctx.beginPath();
      const { jumpTransit } = snap.player;
      if (jumpTransit) ctx.moveTo(jumpTransit.targetX, jumpTransit.targetY);
      else ctx.moveTo(currentStar.x, currentStar.y);
      for (const s of this.route) ctx.lineTo(s.x, s.y);
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.strokeStyle = '#e5a445';
      for (const s of this.route) {
        if (!this.via.includes(s.id)) continue;
        ctx.beginPath();
        ctx.arc(s.x, s.y, 11 / cam.mapZoom, 0, Math.PI * 2);
        ctx.stroke();
      }
      ctx.restore();
    }

    const onRoute = new Set(this.route.map((s) => s.id));
    for (const star of visible) {
      const charted = snap.chartedSystemIds.has(star.id);
      const isCurrent = star.id === currentStar.id;
      const isSelected = star.id === selectedStarId;
      const isHovered = star.id === hoveredStarId;

      if (!charted) {
        if (!isSelected && Math.hypot(star.x - currentStar.x, star.y - currentStar.y) > (atHole ? LANDMARKS.blackHole.flingLY : 58)) continue;
        ctx.fillStyle = 'rgba(124, 146, 172, 0.38)';
        ctx.beginPath();
        ctx.arc(star.x, star.y, 2.8 / cam.mapZoom, 0, Math.PI * 2);
        ctx.fill();
        if (isSelected) this.drawSelectionBrackets(star.x, star.y, 12 / cam.mapZoom, '#8aa0b8', cam.mapZoom);
        continue;
      }

      const r = (isCurrent ? 6.5 : star.hasCoreStation ? 5.6 : 4.5 * Math.max(0.3, Math.min(1, cam.mapZoom / GALAXY_ZOOM))) / cam.mapZoom;
      this.mapLight(star.x, star.y, r * cam.mapZoom, star.starColor, cam.mapZoom, cam.mapZoom < MAP_CLUSTER_NAMES_ZOOM ? 2.4 : 4);

      if (star.hasCoreStation) {
        ctx.strokeStyle = '#4cc9c0';
        ctx.lineWidth = 1.4 / cam.mapZoom;
        ctx.beginPath();
        ctx.arc(star.x, star.y, r + 3.5 / cam.mapZoom, 0, Math.PI * 2);
        ctx.stroke();
      }
      const planets = planetCount(star);
      if (planets >= MANY_PLANETS) {
        ctx.strokeStyle = '#f2cc8f';
        ctx.lineWidth = 1.2 / cam.mapZoom;
        ctx.setLineDash([2.5 / cam.mapZoom, 2.5 / cam.mapZoom]);
        ctx.beginPath();
        ctx.arc(star.x, star.y, r + 4.5 / cam.mapZoom, 0, Math.PI * 2);
        ctx.stroke();
        ctx.setLineDash([]);
      }
      const kind = marks.sites.get(star.id);
      if (kind) this.drawMapLandmark(star.x, star.y, r, kind, cam.mapZoom);
      if (relayStarIds.has(star.id)) {
        const d = r + 5.5 / cam.mapZoom;
        ctx.strokeStyle = '#5de0d6';
        ctx.lineWidth = 1.2 / cam.mapZoom;
        ctx.beginPath();
        ctx.moveTo(star.x, star.y - d);
        ctx.lineTo(star.x + d, star.y);
        ctx.lineTo(star.x, star.y + d);
        ctx.lineTo(star.x - d, star.y);
        ctx.closePath();
        ctx.stroke();
      }
      const hasOutpost = snap.outposts.some((o) => o.systemId === star.id);
      const hasColony = snap.outposts.some((o) => o.systemId === star.id && o.tier === 'colony');
      if (hasOutpost) {
        ctx.fillStyle = hasColony ? '#5bbd86' : '#e5a445';
        ctx.beginPath();
        ctx.arc(star.x + r + 3 / cam.mapZoom, star.y - r - 2 / cam.mapZoom, 2.4 / cam.mapZoom, 0, Math.PI * 2);
        ctx.fill();
      }

      if (isCurrent) {
        ctx.strokeStyle = '#4cc9c0';
        ctx.lineWidth = 2 / cam.mapZoom;
        ctx.beginPath();
        ctx.arc(star.x, star.y, r + 6.5 / cam.mapZoom, 0, Math.PI * 2);
        ctx.stroke();
      }

      const isMarked = this.bookmarks.has(star.id);
      if (isMarked) {
        const m = 1 / cam.mapZoom;
        ctx.fillStyle = '#f2cc8f';
        ctx.beginPath();
        ctx.moveTo(star.x - r - 9 * m, star.y - r - 8 * m);
        ctx.lineTo(star.x - r - 3 * m, star.y - r - 8 * m);
        ctx.lineTo(star.x - r - 3 * m, star.y - r);
        ctx.lineTo(star.x - r - 6 * m, star.y - r - 2.5 * m);
        ctx.lineTo(star.x - r - 9 * m, star.y - r);
        ctx.fill();
      }

      // A heavy ship of yours waits here.
      const waits = snap.player.ships.find((s) => s.place?.systemId === star.id);
      if (waits) {
        const m = 1 / cam.mapZoom;
        ctx.save();
        ctx.translate(star.x + r + 9 * m, star.y + r + 7 * m);
        ctx.rotate(-Math.PI / 5);
        ctx.fillStyle = '#4cc9c0';
        ctx.beginPath();
        traceShip(ctx, HULLS[waits.chassis] ? waits.chassis : 'vesper', 7 * m);
        ctx.fill();
        ctx.restore();
      }

      if (isSelected || isHovered) {
        this.drawSelectionBrackets(star.x, star.y, 12 / cam.mapZoom, isSelected ? '#e5a445' : '#4cc9c0', cam.mapZoom);
      }

      if (!showNames && !isCurrent && !isSelected && !isHovered && !(isMarked && !wide)) continue;
      const cl = clusterCenterMap.get(star.clusterId);
      const relX = cl ? star.x - cl.centerX : 0;
      const relY = cl ? star.y - cl.centerY : 0;
      const relDist = Math.hypot(relX, relY);
      let labelX = star.x;
      let labelY = star.y + 17 / cam.mapZoom;
      let otherY = star.y - 17 / cam.mapZoom;
      if (!star.hasCoreStation && relDist > 1.5) {
        labelX = star.x + (relX / relDist) * (22 / cam.mapZoom);
        labelY = star.y + (relY / relDist) * (17 / cam.mapZoom);
        otherY = star.y + (relY > 0 ? -17 : 17) / cam.mapZoom;
      }

      const rank = isCurrent ? LABEL_RANK.here : isSelected ? LABEL_RANK.selected : isHovered ? LABEL_RANK.hovered : isMarked ? LABEL_RANK.marked
        : onRoute.has(star.id) ? LABEL_RANK.stop : kind || hasOutpost || star.hasCoreStation ? LABEL_RANK.place : planets >= MANY_PLANETS ? LABEL_RANK.star + 1 : LABEL_RANK.star;
      name(
        labelX,
        labelY,
        `${star.name} · ${planets}`,
        isCurrent ? '#4cc9c0' : isSelected ? '#ffffff' : planets >= MANY_PLANETS ? '#f2cc8f' : 'rgba(212, 224, 238, 0.92)',
        rank,
        otherY,
      );
    }

    // Colonies run by others, where the pilot has been: a small house beside the star.
    for (const c of snap.settled ?? []) {
      const star = snap.chartedSystemIds.has(c.systemId) ? starOf(c.systemId) : undefined;
      if (!star || !inView(star.x, star.y)) continue;
      const m = Math.min(1, Math.max(0.5, cam.mapZoom / MAP_NAMES_ZOOM)) / cam.mapZoom;
      ctx.save();
      ctx.translate(star.x - 15 * m, star.y + m);
      ctx.fillStyle = '#a9c1dc';
      ctx.strokeStyle = 'rgba(6, 9, 14, 0.9)';
      ctx.lineWidth = m;
      ctx.beginPath();
      for (const [px, py] of [[0, -6], [6, 0], [4, 0], [4, 5], [-4, 5], [-4, 0], [-6, 0]]) ctx.lineTo(px * m, py * m);
      ctx.closePath();
      ctx.stroke();
      ctx.fill();
      ctx.restore();
    }

    // Monuments: a gold needle beside the star, and whose it is once there is room for names.
    for (const [id, list] of monumentsBySystem(snap)) {
      const star = starOf(id);
      if (!star || !inView(star.x, star.y)) continue;
      const m = Math.min(1, Math.max(0.55, cam.mapZoom / MAP_NAMES_ZOOM)) / cam.mapZoom;
      ctx.save();
      ctx.translate(star.x + 11 * m, star.y - 5 * m);
      ctx.fillStyle = '#ffd98a';
      ctx.strokeStyle = 'rgba(6, 9, 14, 0.9)';
      ctx.lineWidth = m;
      ctx.beginPath();
      for (const [px, py] of [[-5, 3], [-5, 0], [-2, 0], [-1.4, -11], [0, -14], [1.4, -11], [2, 0], [5, 0], [5, 3]]) ctx.lineTo(px * m, py * m);
      ctx.closePath();
      ctx.stroke();
      ctx.fill();
      ctx.restore();
      if (showNames || id === selectedStarId || id === snap.currentSystemId) {
        name(star.x + 20 / cam.mapZoom, star.y - 24 / cam.mapZoom, `${list.slice(0, 2).map((v) => v.by).join(', ')}${list.length > 2 ? ` +${list.length - 2}` : ''}`, '#ffd98a', id === selectedStarId ? LABEL_RANK.find : LABEL_RANK.star);
      }
    }

    const where = new Map<string, string[]>();
    for (const m of mates(snap)) where.set(m.systemId, [...(where.get(m.systemId) ?? []), m.callsign]);
    for (const [id, who] of where) {
      const star = starOf(id);
      if (!star || !inView(star.x, star.y)) continue;
      ctx.strokeStyle = WING_COLOR;
      ctx.lineWidth = 2.5 / cam.mapZoom;
      ctx.beginPath();
      ctx.arc(star.x, star.y, 13 / cam.mapZoom, 0, Math.PI * 2);
      ctx.stroke();
      name(star.x, star.y + 30 / cam.mapZoom, who.join(', '), WING_COLOR, LABEL_RANK.hovered, star.y - 24 / cam.mapZoom);
    }
    const course = starOf(wingOf(snap)?.course ?? '');
    if (course && inView(course.x, course.y)) name(course.x, course.y + 44 / cam.mapZoom, `Wing goes to ${course.name}`, WING_COLOR, LABEL_RANK.find, course.y - 38 / cam.mapZoom);

    // Distress calls stay visible however far out the map is.
    for (const call of snap.distress ?? []) {
      const star = starOf(call.systemId);
      if (!star || !inView(star.x, star.y)) continue;
      const beat = (snap.simTime * 0.7) % 1;
      ctx.strokeStyle = `rgba(242, 140, 90, ${1 - beat})`;
      ctx.lineWidth = 2 / cam.mapZoom;
      ctx.beginPath();
      ctx.arc(star.x, star.y, (8 + beat * 16) / cam.mapZoom, 0, Math.PI * 2);
      ctx.stroke();
      name(star.x, star.y - 16 / cam.mapZoom, 'Distress call', '#f28c5a', LABEL_RANK.danger, star.y - 34 / cam.mapZoom);
    }

    for (const raid of snap.raids?.raids ?? []) {
      const star = starOf(raid.systemId);
      if (!star || !inView(star.x, star.y) || (raidSafe(raid) && !raid.arrived)) continue;
      const beat = (snap.simTime * (raid.arrived ? 1.1 : 0.6)) % 1;
      ctx.strokeStyle = `rgba(224, 90, 79, ${1 - beat})`;
      ctx.lineWidth = 2.5 / cam.mapZoom;
      ctx.beginPath();
      ctx.arc(star.x, star.y, (24 - beat * 14) / cam.mapZoom, 0, Math.PI * 2);
      ctx.stroke();
      name(star.x, star.y - 38 / cam.mapZoom, raid.arrived ? 'Drones are raiding' : raid.mine ? 'Raid on its way' : 'Help against a raid', '#ff8478', LABEL_RANK.danger + 1, star.y - 54 / cam.mapZoom);
    }

    drawSkyOnMap({ ctx, glow: (c) => this.art.glow(c), name, inView, zoom: cam.mapZoom, time: snap.simTime, calm: this.effects.calm }, snap);

    for (const nest of snap.nests ?? []) {
      const star = starOf(nest.systemId);
      if (!star || !inView(star.x, star.y)) continue;
      const awake = nest.state !== 'asleep';
      const beat = awake ? (snap.simTime * 0.9) % 1 : 0.35;
      ctx.strokeStyle = `rgba(224, 111, 168, ${1 - beat})`;
      ctx.lineWidth = 2 / cam.mapZoom;
      ctx.beginPath();
      for (let i = 0; i <= 6; i++) {
        const r = (8 + beat * 16) / cam.mapZoom;
        const a = (i * Math.PI) / 3;
        if (i) ctx.lineTo(star.x + Math.cos(a) * r, star.y + Math.sin(a) * r);
        else ctx.moveTo(star.x + r, star.y);
      }
      ctx.stroke();
      name(star.x, star.y - 26 / cam.mapZoom, awake ? 'Hive nest, awake' : 'Hive nest', '#f08abb', awake ? LABEL_RANK.danger : LABEL_RANK.place, star.y + 32 / cam.mapZoom);
    }

    // Named hunters: claw marks where one is, or the region it hunts in
    for (const h of huntOf(snap).hunters) {
      const exact = Boolean(h.systemId);
      const star = h.state !== 'gone' && (exact || h.traces > 0 || h.fought || h.id === this.hunterShown) ? starById(snap.knownStars, h.systemId ?? h.aroundId) : undefined;
      if (!star) continue;
      const reach = exact ? 24 / cam.mapZoom : HUNTERS.regionLY;
      if (Math.abs(star.x - cam.mapX) > halfW + reach || Math.abs(star.y - cam.mapY) > halfH + reach) continue;
      ctx.save();
      ctx.strokeStyle = HUNTER_COLOR;
      ctx.fillStyle = HUNTER_COLOR;
      if (exact) this.scratches(star.x + 17 / cam.mapZoom, star.y - 13 / cam.mapZoom, 1 / cam.mapZoom, 1);
      else {
        ctx.lineWidth = 2 / cam.mapZoom;
        ctx.setLineDash([3 / cam.mapZoom, 6 / cam.mapZoom]);
        ctx.beginPath();
        ctx.arc(star.x, star.y, reach, 0, Math.PI * 2);
        ctx.globalAlpha = 0.05;
        ctx.fill();
        ctx.globalAlpha = 0.8;
        ctx.stroke();
      }
      ctx.restore();
      if (exact) name(star.x, star.y - 30 / cam.mapZoom, h.name, HUNTER_COLOR, h.fights ? LABEL_RANK.danger : LABEL_RANK.place, star.y + 36 / cam.mapZoom);
      else if (reach * cam.mapZoom > 30) name(star.x, star.y - reach * 0.6, `${h.name} hunts here`, HUNTER_COLOR, LABEL_RANK.place);
    }

    // Hive strongholds: a circle they are somewhere in, or one hexagon in another
    for (const s of snap.strongholds ?? []) {
      const reach = s.radiusLY || 24 / cam.mapZoom;
      if (Math.abs(s.mapX - cam.mapX) > halfW + reach || Math.abs(s.mapY - cam.mapY) > halfH + reach) continue;
      const fought = s.state !== 'quiet';
      const beat = fought ? (snap.simTime * 0.9) % 1 : 0.35;
      ctx.save();
      ctx.strokeStyle = HIVE_COLOR;
      ctx.fillStyle = HIVE_COLOR;
      ctx.lineWidth = 2 / cam.mapZoom;
      ctx.beginPath();
      if (s.radiusLY) {
        ctx.setLineDash([6 / cam.mapZoom, 4 / cam.mapZoom]);
        ctx.arc(s.mapX, s.mapY, s.radiusLY, 0, Math.PI * 2);
        ctx.globalAlpha = 0.07;
        ctx.fill();
        ctx.globalAlpha = 0.85;
      } else {
        for (const r of [9, 11 + beat * 14]) {
          for (let i = 0; i <= 6; i++) {
            const a = (i * Math.PI) / 3;
            const [x, y] = [s.mapX + (Math.cos(a) * r) / cam.mapZoom, s.mapY + (Math.sin(a) * r) / cam.mapZoom];
            if (i) ctx.lineTo(x, y);
            else ctx.moveTo(x, y);
          }
        }
      }
      ctx.stroke();
      ctx.restore();
      const label = s.radiusLY ? `Hive stronghold, clue ${s.clues} of ${ENCOUNTERS.stronghold.clues}` : fought ? 'Stronghold under attack' : 'Hive stronghold';
      if (!wide || !s.radiusLY || s.radiusLY * cam.mapZoom > 30) name(s.mapX, s.radiusLY ? s.mapY : s.mapY - 30 / cam.mapZoom, label, HIVE_COLOR, fought ? LABEL_RANK.danger : LABEL_RANK.place, s.radiusLY ? undefined : s.mapY + 36 / cam.mapZoom);
    }

    // Very rare ore: a circle it is somewhere in, or a diamond on its system
    for (const v of snap.readings ?? []) {
      const reach = v.radiusLY || 14 / cam.mapZoom;
      if (Math.abs(v.x - cam.mapX) > halfW + reach || Math.abs(v.y - cam.mapY) > halfH + reach) continue;
      const color = readingColor(v);
      ctx.save();
      ctx.strokeStyle = color;
      ctx.fillStyle = color;
      ctx.lineWidth = 1.8 / cam.mapZoom;
      if (v.radiusLY) {
        ctx.setLineDash([6 / cam.mapZoom, 4 / cam.mapZoom]);
        ctx.beginPath();
        ctx.arc(v.x, v.y, v.radiusLY, 0, Math.PI * 2);
        ctx.globalAlpha = 0.07;
        ctx.fill();
        ctx.globalAlpha = 0.85;
        ctx.stroke();
      } else {
        const d = (v.resourceId && v.left === 0 ? 9 : 11 + 2 * Math.sin(snap.simTime * 2.5)) / cam.mapZoom;
        ctx.globalAlpha = v.resourceId && v.left === 0 ? 0.4 : 0.95;
        ctx.beginPath();
        ctx.moveTo(v.x, v.y - d);
        ctx.lineTo(v.x + d, v.y);
        ctx.lineTo(v.x, v.y + d);
        ctx.lineTo(v.x - d, v.y);
        ctx.closePath();
        ctx.stroke();
      }
      ctx.restore();
      if (!wide || v.radiusLY * cam.mapZoom > 30) name(v.x, v.radiusLY ? v.y : v.y - 20 / cam.mapZoom, readingText(v), color, LABEL_RANK.find, v.radiusLY ? undefined : v.y + 24 / cam.mapZoom);
    }

    this.drawMapNames(names, cam);

    // Active Lightspeed Transit Route & Live Gliding Ship Blip
    const transit = snap.player.jumpTransit;
    if (transit) {
      const t = Math.max(0, Math.min(1, transit.elapsed / transit.duration));
      const sx = transit.fromX + (transit.targetX - transit.fromX) * t;
      const sy = transit.fromY + (transit.targetY - transit.fromY) * t;
      const routeCol = transit.isRelayJump ? '#5de0d6' : transit.isGulfCrossing ? '#e5a445' : '#4cc9c0';

      ctx.save();
      ctx.setLineDash([4 / cam.mapZoom, 4 / cam.mapZoom]);
      ctx.strokeStyle = 'rgba(148, 195, 210, 0.45)';
      ctx.lineWidth = 1.6 / cam.mapZoom;
      ctx.beginPath();
      ctx.moveTo(sx, sy);
      ctx.lineTo(transit.targetX, transit.targetY);
      ctx.stroke();

      ctx.setLineDash([]);
      ctx.strokeStyle = routeCol;
      ctx.lineWidth = 2.4 / cam.mapZoom;
      ctx.beginPath();
      ctx.moveTo(transit.fromX, transit.fromY);
      ctx.lineTo(sx, sy);
      this.strokeLight(8 / cam.mapZoom);
      ctx.restore();

      const heading = Math.atan2(transit.targetY - transit.fromY, transit.targetX - transit.fromX);
      if (this.art.works) this.mapLight(sx, sy, 0, routeCol, cam.mapZoom, 0, 30);
      if (!this.picture(snap.player.hullId, sx, sy, 13 / cam.mapZoom, heading, '#4cc9c0', cam.mapZoom)) {
        ctx.save();
        ctx.translate(sx, sy);
        ctx.rotate(heading);
        ctx.scale(1 / cam.mapZoom, 1 / cam.mapZoom);
        ctx.fillStyle = routeCol;
        ctx.beginPath();
        ctx.moveTo(8, 0);
        ctx.lineTo(-6, -5);
        ctx.lineTo(-3, 0);
        ctx.lineTo(-6, 5);
        ctx.closePath();
        ctx.fill();
        ctx.restore();
      }

      const etaLeft = Math.max(0, (transit.duration - transit.elapsed) / snap.timeScale);
      this.drawPillLabel(
        sx,
        sy - 26 / cam.mapZoom,
        `${transit.isRelayJump ? 'By relay' : 'You'} · there in ${formatEta(etaLeft)}`,
        routeCol,
        cam.mapZoom,
      );
    }

    // Preview Jump Vector Line & Pill Tag drawn on top of stars for crisp legibility
    const previewId = !transit ? (hoveredStarId ?? selectedStarId) : null;
    if (previewId && previewId !== currentStar.id && !(this.route.length > 0 && previewId === selectedStarId)) {
      const target = starOf(previewId);
      if (target) {
        const assess = assessJumpFromSnapshot(snap, target.id);
        const lineColor = !assess.canJump
          ? '#e05a4f'
          : assess.isRelayLinked
            ? '#5de0d6'
            : assess.hasReturnFuel
              ? '#4cc9c0'
              : '#e5a445';
        ctx.save();
        ctx.setLineDash(assess.canJump ? [] : [5 / cam.mapZoom, 4 / cam.mapZoom]);
        ctx.strokeStyle = lineColor;
        ctx.lineWidth = 2 / cam.mapZoom;
        ctx.beginPath();
        ctx.moveTo(currentStar.x, currentStar.y);
        ctx.lineTo(target.x, target.y);
        ctx.stroke();
        ctx.restore();

        const midX = (currentStar.x + target.x) * 0.5;
        const midY = (currentStar.y + target.y) * 0.5;
        const etaStr = formatEta(assess.transitDurationSec / snap.timeScale);
        const relayTag = assess.isRelayLinked ? ' · by relay' : '';
        const tag = assess.canJump
          ? `${assess.distanceLY.toFixed(1)} LY · ${assess.fuelCost} fuel · ${etaStr}${relayTag}${assess.tollCredits > 0 ? ` · toll ${assess.tollCredits} cr` : ''}${assess.hullCost > 0 ? ` · ${assess.hullCost} hull` : ''}${assess.hasReturnFuel ? '' : ' · no fuel back'}`
          : `${assess.distanceLY.toFixed(1)} LY · ${etaStr}${relayTag} · can't jump`;
        this.drawPillLabel(midX, midY - 12 / cam.mapZoom, tag, lineColor, cam.mapZoom);
      }
    }

    ctx.restore();
  }

  /** A point of light on the map, `r` screen pixels wide, in a glow `reach` times as wide or of `halo` pixels. */
  private mapLight(x: number, y: number, r: number, color: string, zoom: number, reach = 3.4, halo = r * reach): void {
    const ctx = this.ctx;
    const disc = (size: number, style: string) => {
      ctx.fillStyle = style;
      ctx.beginPath();
      ctx.arc(x, y, size / zoom, 0, Math.PI * 2);
      ctx.fill();
    };
    if (!this.art.works) return disc(r, color);
    const h = halo / zoom;
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    ctx.drawImage(this.art.glow(color), x - h, y - h, h * 2, h * 2);
    ctx.restore();
    if (r) {
      disc(r * 0.72, color);
      disc(r * 0.42, 'rgba(255, 252, 244, 0.92)');
    }
  }

  /** The drive charging: light gathers on the ship, then shoots out ahead of it. */
  private drawSpool(x: number, y: number, angle: number, charge: number, color: string): void {
    const ctx = this.ctx;
    const c = Math.max(0, Math.min(1, charge));
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(angle);
    ctx.globalCompositeOperation = 'lighter';
    const glow = this.art.glow(color);
    const r = 30 + 60 * c * c;
    ctx.globalAlpha = 0.35 + 0.6 * c;
    ctx.drawImage(glow, -r, -r, r * 2, r * 2);
    const ahead = 900 * c ** 4;
    ctx.drawImage(glow, -20, -9, ahead + 40, 18);
    ctx.strokeStyle = color;
    ctx.lineWidth = 2;
    for (let i = 0; i < 3; i++) {
      const z = (c * 2.2 + i / 3) % 1;
      ctx.globalAlpha = z * 0.7;
      ctx.beginPath();
      ctx.arc(0, 0, 24 + 90 * (1 - z), 0, Math.PI * 2);
      ctx.stroke();
    }
    ctx.restore();
  }

  /** A mine and, once it has armed, how close is too close. */
  private drawMine(mine: ProjectileEntity, zoom: number): void {
    const ctx = this.ctx;
    const armed = mine.life <= MINES.lifeSec - MINES.armSec;
    ctx.save();
    ctx.globalAlpha = Math.min(1, mine.life / 2);
    ctx.lineWidth = 1.4 / zoom;
    ctx.strokeStyle = ctx.fillStyle = armed ? '#ff7a4a' : '#8a6a5c';
    ctx.beginPath();
    ctx.arc(mine.x, mine.y, 6, 0, Math.PI * 2);
    if (!this.picture('mine', mine.x, mine.y, 9, 0, armed ? '#ff7a4a' : '#8a6a5c', zoom)) ctx.fill();
    ctx.globalAlpha *= armed ? 0.8 : 0.35;
    ctx.setLineDash([6 / zoom, 5 / zoom]);
    ctx.beginPath();
    ctx.arc(mine.x, mine.y, MINES.radius, 0, Math.PI * 2);
    ctx.stroke();
    if (armed) {
      ctx.globalAlpha *= 0.12;
      ctx.fill();
    }
    ctx.restore();
  }

  /** What a named hunter is about to do, or is open to now. */
  private drawHunterMood(dr: DroneEntity, mark: HunterMark, time: number, zoom: number): void {
    const ring = (color: string, r: number, width: number, dash: number[] = []) => {
      const ctx = this.ctx;
      ctx.save();
      ctx.strokeStyle = color;
      ctx.lineWidth = width / zoom;
      ctx.setLineDash(dash.map((n) => n / zoom));
      ctx.beginPath();
      ctx.arc(dr.x, dr.y, r, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();
    };
    const r = HUNTERS.radius;
    const beat = (time * 2.5) % 1;
    if (mark.glow) ring('rgba(255, 196, 90, 0.95)', r * (2.3 - beat), 4);
    if (mark.rush) ring('rgba(255, 90, 60, 0.9)', r * 1.35, 5);
    if (mark.still) ring('rgba(120, 220, 255, 0.85)', r * 1.5, 2.5, [5, 7]);
    if (mark.weak) ring('rgba(255, 255, 255, 0.9)', r * 1.15, 4);
  }

  /** Where a hunter waits that is not awake yet, for a pilot who knows of it. */
  private drawWaitingHunter(h: HunterView, time: number, zoom: number): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.strokeStyle = HUNTER_COLOR;
    ctx.globalAlpha = 0.45;
    ctx.lineWidth = 2 / zoom;
    ctx.setLineDash([12 / zoom, 9 / zoom]);
    ctx.beginPath();
    ctx.arc(h.x, h.y, HUNTERS.wakeRange, 0, Math.PI * 2);
    ctx.stroke();
    ctx.setLineDash([]);
    this.scratches(h.x, h.y, 1.6 / zoom, 0.7 + 0.3 * Math.sin(time * 2));
    ctx.restore();
    this.drawName(h.x, h.y + 32 / zoom, h.name, HUNTER_COLOR, zoom);
  }

  /** The sign of a named hunter: three claw marks. */
  private scratches(x: number, y: number, unit: number, alpha: number): void {
    const ctx = this.ctx;
    ctx.globalAlpha = alpha;
    ctx.lineWidth = 2.6 * unit;
    ctx.beginPath();
    for (const i of [-1, 0, 1]) {
      ctx.moveTo(x + (i * 6 - 3) * unit, y - 9 * unit);
      ctx.quadraticCurveTo(x + (i * 6 + 2) * unit, y, x + (i * 6 + 2) * unit, y + 9 * unit);
    }
    ctx.stroke();
  }

  /** What a drone does beyond itself: a Warden's cover and the path of a beam. */
  private drawDroneAura(dr: DroneEntity, player: { x: number; y: number }, zoom: number): void {
    const { ward, beam, hold } = DRONE_TYPES[dr.variant];
    const ctx = this.ctx;
    if (ward && dr.shield > 0 && Math.hypot(player.x - dr.x, player.y - dr.y) < 1200) {
      ctx.save();
      ctx.strokeStyle = 'rgba(120, 170, 255, 0.6)';
      ctx.fillStyle = 'rgba(120, 170, 255, 0.07)';
      ctx.lineWidth = 1.5 / zoom;
      ctx.beginPath();
      ctx.arc(dr.x, dr.y, ward.radius, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.restore();
    }
    if (hold) {
      // Nobody can jump or dock inside it.
      ctx.save();
      ctx.strokeStyle = 'rgba(199, 125, 255, 0.75)';
      ctx.fillStyle = 'rgba(199, 125, 255, 0.05)';
      ctx.lineWidth = 2 / zoom;
      ctx.setLineDash([12 / zoom, 8 / zoom]);
      ctx.beginPath();
      ctx.arc(dr.x, dr.y, hold.radius, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.restore();
    }
    if (dr.beam && beam) this.drawDroneBeam(dr.x, dr.y, dr.beam, beam);
  }

  /** The area a drone's beam is about to strike, filling up until it fires. While it still follows its target it is only a thin line. */
  private drawDroneBeam(x: number, y: number, beam: { angle: number; secLeft: number }, rule: NonNullable<DroneDef['beam']>): void {
    const ctx = this.ctx;
    const { chargeSec, lockSec, length, width } = rule;
    if (beam.secLeft > lockSec) {
      ctx.save();
      ctx.strokeStyle = 'rgba(224, 90, 79, 0.8)';
      ctx.lineWidth = 2;
      ctx.setLineDash([14, 8]);
      ctx.beginPath();
      ctx.moveTo(x, y);
      ctx.lineTo(x + Math.cos(beam.angle) * length, y + Math.sin(beam.angle) * length);
      ctx.stroke();
      ctx.restore();
      return;
    }
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(beam.angle);
    if (beam.secLeft > 0) {
      const done = 1 - beam.secLeft / Math.min(chargeSec, lockSec);
      ctx.fillStyle = 'rgba(224, 90, 79, 0.14)';
      ctx.fillRect(0, -width / 2, length, width);
      ctx.fillStyle = 'rgba(224, 90, 79, 0.3)';
      ctx.fillRect(0, (-width / 2) * done, length, width * done);
      ctx.strokeStyle = 'rgba(224, 90, 79, 0.85)';
      ctx.lineWidth = 1.5;
      ctx.strokeRect(0, -width / 2, length, width);
    } else {
      const across = ctx.createLinearGradient(0, -width / 2, 0, width / 2);
      for (const [at, color] of [[0, 'rgba(255, 70, 50, 0.55)'], [0.3, 'rgba(255, 120, 90, 0.9)'], [0.5, '#fff3ec'], [0.7, 'rgba(255, 120, 90, 0.9)'], [1, 'rgba(255, 70, 50, 0.55)']] as const) {
        across.addColorStop(at, color);
      }
      ctx.fillStyle = across;
      ctx.fillRect(0, -width / 2, length, width);
    }
    ctx.restore();
  }

  /** A dark sphere in a disc of glowing gas, whose far side is bent up over the top. */
  private drawBlackHole(r: number, time: number): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.rotate(-0.32);
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    ctx.globalAlpha = 0.8;
    const glow = this.art.glow('#ff8a3a');
    ctx.drawImage(glow, -r * 5, -r * 3.2, r * 10, r * 6.4);
    ctx.restore();
    const ring = (inner: number, outer: number, from: number, to: number, alpha: number) => {
      const g = ctx.createRadialGradient(0, 0, inner, 0, 0, outer);
      g.addColorStop(0, `rgba(255, 246, 224, ${alpha})`);
      g.addColorStop(0.25, `rgba(255, 184, 96, ${alpha * 0.85})`);
      g.addColorStop(0.6, `rgba(226, 92, 40, ${alpha * 0.45})`);
      g.addColorStop(1, 'rgba(120, 30, 20, 0)');
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.arc(0, 0, outer, from, to);
      ctx.arc(0, 0, inner, to, from, true);
      ctx.fill();
    };
    const disc = (from: number, to: number) => {
      ctx.save();
      ctx.scale(1, 0.24);
      ring(r * 1.25, r * 3.9, from, to, 0.95);
      // Clumps of gas, faster the closer they are.
      ctx.lineCap = 'round';
      for (let i = 0; i < 9; i++) {
        const at = r * (1.45 + i * 0.24);
        const a = (time * 1.6) / (1 + i * 0.3) + i * 2.4;
        const start = Math.max(from, from + ((((a - from) % (Math.PI * 2)) + Math.PI * 2) % (Math.PI * 2)));
        if (start > to) continue;
        ctx.strokeStyle = `rgba(255, 232, 190, ${0.5 - i * 0.045})`;
        ctx.lineWidth = r * 0.09;
        ctx.beginPath();
        ctx.arc(0, 0, at, start, Math.min(to, start + 0.7));
        ctx.stroke();
      }
      ctx.restore();
    };
    disc(Math.PI, Math.PI * 2);
    ring(r * 1.02, r * 1.75, 0, Math.PI * 2, 0.6);
    ctx.fillStyle = '#020306';
    ctx.beginPath();
    ctx.arc(0, 0, r * 1.06, 0, Math.PI * 2);
    ctx.fill();
    ctx.strokeStyle = 'rgba(255, 240, 214, 0.9)';
    ctx.lineWidth = r * 0.05;
    ctx.stroke();
    disc(0, Math.PI);
    ctx.restore();
  }

  private drawMapLandmark(x: number, y: number, r: number, kind: LandmarkKind, zoom: number): void {
    const ctx = this.ctx;
    const px = 1 / zoom;
    ctx.save();
    ctx.lineWidth = 1.5 * px;
    if (kind === 'black_hole') {
      ctx.fillStyle = '#04060a';
      ctx.strokeStyle = '#ff9a4a';
      ctx.beginPath();
      ctx.arc(x, y, r + px, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.beginPath();
      ctx.ellipse(x, y, r + 7 * px, r * 0.4 + px, -0.32, 0, Math.PI * 2);
      ctx.stroke();
    } else if (kind === 'relay') {
      // A repaired one has the mark of a working relay on top.
      const d = r + 5.5 * px;
      ctx.strokeStyle = '#9fb4c8';
      ctx.setLineDash([3 * px, 2.5 * px]);
      ctx.beginPath();
      ctx.moveTo(x, y - d);
      ctx.lineTo(x + d, y);
      ctx.lineTo(x, y + d);
      ctx.lineTo(x - d, y);
      ctx.closePath();
      ctx.stroke();
    } else {
      ctx.strokeStyle = '#8fd68a';
      ctx.strokeRect(x - r - 3 * px, y - r - 3 * px, (r + 3 * px) * 2, (r + 3 * px) * 2);
    }
    ctx.restore();
  }

  /** A monument in space, with its owner's name. */
  private drawMonument(m: MonumentView, snap: SimStateSnapshot, zoom: number): void {
    if (!this.art.drawMonument(this.ctx, m.kind, TOWN_LOOKS['Rocky Barren'], m.x, m.y, MONUMENT_HALF, snap.simTime)) drawBuilding(this.ctx, m.kind, 1, m.x, m.y, 48, 0);
    this.drawName(m.x, m.y + 78 + 12 / Math.min(1, zoom), monumentName(m), '#ffd98a', zoom);
  }

  /** A Precursor relay, dark until it is repaired, or a trader's old hauler. */
  private drawLandmark(l: LandmarkView, time: number, zoom: number): void {
    const ctx = this.ctx;
    const color = l.kind === 'trader' ? '#8fd68a' : l.repaired ? '#5de0d6' : '#9fb4c8';
    ctx.save();
    ctx.translate(l.x, l.y);
    if (l.kind === 'trader') {
      const sway = Math.sin(time * 0.4) * 0.08;
      if (!this.picture('freighter', 0, 0, 40, 0.5 + sway, color, zoom)) {
        ctx.fillStyle = '#1d2a36';
        ctx.strokeStyle = color;
        ctx.lineWidth = 1.8 / zoom;
        for (const x of [-34, -9, 16]) {
          ctx.fillRect(x, -13, 20, 26);
          ctx.strokeRect(x, -13, 20, 26);
        }
      }
      ctx.globalCompositeOperation = 'lighter';
      ctx.globalAlpha = 0.35 + 0.35 * Math.sin(time * 2.2);
      ctx.drawImage(this.art.glow(color), -26, -26, 52, 52);
    } else {
      const share = repairShare(l);
      const lit = l.repaired ? 12 : Math.floor(share * 12);
      ctx.rotate(l.repaired ? time * 0.12 : 0.3);
      if (l.repaired) {
        ctx.save();
        ctx.globalCompositeOperation = 'lighter';
        ctx.globalAlpha = 0.55 + 0.15 * Math.sin(time * 1.7);
        ctx.drawImage(this.art.glow(color), -78, -78, 156, 156);
        ctx.restore();
      }
      ctx.lineCap = 'butt';
      for (let i = 0; i < 12; i++) {
        const a = (i * Math.PI) / 6;
        const on = i < lit;
        ctx.strokeStyle = '#26323f';
        ctx.lineWidth = 15;
        ctx.beginPath();
        ctx.arc(0, 0, 62, a + 0.04, a + 0.46);
        ctx.stroke();
        ctx.strokeStyle = on ? '#5de0d6' : '#465668';
        ctx.lineWidth = on ? 4 : 2;
        ctx.beginPath();
        ctx.arc(0, 0, 62, a + 0.1, a + 0.4);
        if (on) this.strokeLight(10);
        else ctx.stroke();
      }
    }
    ctx.restore();
    const note = l.kind === 'trader' ? 'lone trader' : l.repaired ? '' : `${Math.floor(repairShare(l) * 100)}% repaired`;
    this.drawName(l.x, l.y + (l.kind === 'trader' ? 42 : 80) + 12 / Math.min(1, zoom), `${l.name}${note && `, ${note}`}`, color, zoom);
  }

  private drawConvoy(call: DistressCall, zoom: number): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(call.x, call.y);
    ctx.fillStyle = '#1d2a36';
    ctx.strokeStyle = '#f2cc8f';
    ctx.lineWidth = 1.8 / zoom;
    // A hauler with three containers.
    if (!this.picture('freighter', 0, 0, 34, 0, '#f2cc8f', zoom)) {
      ctx.beginPath();
      for (const [i, [x, y]] of [[40, 0], [30, -9], [-36, -9], [-42, 0], [-36, 9], [30, 9]].entries()) {
        if (i) ctx.lineTo(x, y);
        else ctx.moveTo(x, y);
      }
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      for (const x of [-30, -9, 12]) {
        ctx.fillRect(x, -15, 16, 30);
        ctx.strokeRect(x, -15, 16, 30);
      }
    }
    ctx.fillStyle = 'rgba(0,0,0,0.6)';
    ctx.fillRect(-32, -28, 64, 5);
    ctx.fillStyle = '#e5a445';
    ctx.fillRect(-32, -28, 64 * Math.max(0, call.hull / call.maxHull), 5);
    ctx.restore();
    this.drawName(call.x, call.y + 32 / Math.min(1, zoom), `Convoy ${call.name}`, '#f2cc8f', zoom);
  }

  /** It grows as it climbs, and hands over crates in the colour of the goods. */
  private drawShuttle(snap: SimStateSnapshot, zoom: number): void {
    const at = this.shuttle?.view(snap, performance.now(), this.effects.calm);
    const ctx = this.ctx;
    if (!at) {
      // Has its picture made on the way there, so that it is ready in time.
      if (!snap.hauls?.stop || snap.hauls.stop.stationId) return;
      ctx.save();
      ctx.globalAlpha = 0;
      this.picture('kestrel', snap.player.x, snap.player.y, SHIP_UNIT * 0.6, 0, '#e5a445', zoom);
      ctx.restore();
      return;
    }
    ctx.save();
    ctx.globalAlpha = Math.min(1, at.near * 5);
    this.drawPlayerShip(at.x, at.y, at.angle, 'kestrel', at.moving ? 120 : 0, 0, zoom, '#e5a445', 0, '', 0.2 + 0.4 * at.near);
    ctx.restore();
    ctx.fillStyle = RESOURCES[at.resourceId].color;
    ctx.strokeStyle = '#0a1018';
    ctx.lineWidth = 0.8;
    for (const c of at.crates) {
      ctx.fillRect(c.x - 2.6, c.y - 2.6, 5.2, 5.2);
      ctx.strokeRect(c.x - 2.6, c.y - 2.6, 5.2, 5.2);
    }
    // On the side away from the ship, whose picture would cover it.
    const up = at.y < snap.player.y ? -1 : 1;
    this.drawName(at.x, at.y + up * (12 + 8 / zoom), 'Shuttle', '#e6edf3', zoom);
  }

  /** A red ring around what drones raid, closing in until they arrive. */
  private drawRaid(snap: SimStateSnapshot, raid: Raid, zoom: number): void {
    const at = raidPlace(snap, raid);
    if (!at) return;
    const ctx = this.ctx;
    const r = 105 + (raid.arrived ? 6 * Math.sin(snap.simTime * 5) : 45 * (1 - ((snap.simTime * 0.5) % 1)));
    ctx.save();
    ctx.strokeStyle = raidSafe(raid) ? 'rgba(76, 201, 192, 0.7)' : 'rgba(224, 90, 79, 0.8)';
    ctx.lineWidth = 2 / zoom;
    ctx.setLineDash([14 / zoom, 10 / zoom]);
    ctx.beginPath();
    ctx.arc(at.x, at.y, r, 0, Math.PI * 2);
    ctx.stroke();
    ctx.restore();
    this.drawName(at.x, at.y - 118 - 8 / Math.min(1, zoom), raid.arrived ? (raid.wave ? `Raid, wave ${raid.wave} of ${raid.waves}` : 'Raid') : `Raid in ${Math.ceil(raid.secLeft / 60)} min`, raidSafe(raid) ? '#4cc9c0' : '#ff8478', zoom);
  }

  /** The quality at which the Hive's bases move, or null where they stay still. */
  private get moves(): 'medium' | 'high' | null {
    return this.art.quality === 'low' || this.effects.calm ? null : this.art.quality;
  }

  /** Draws it in motion at 0, 0. Returns false until it can. */
  private moveNest(nest: HiveNest, pilot: { x: number; y: number }, awake: boolean): boolean {
    const picture = this.moves && this.art.portrait('nest', HIVE_COLOR, 0, 0, OBJECT_REACH, this.moves === 'high' ? 768 : 512);
    if (!this.moves || !picture) return false;
    const to: [number, number] = [(pilot.x - nest.x) / NEST_UNIT, (pilot.y - nest.y) / NEST_UNIT];
    return this.motion.draw(this.ctx, 'nest', { picture, key: `nest|${picture.width}`, parts: [], awake, pilot: to }, 0, 0, NEST_UNIT * OBJECT_REACH, this.moves);
  }

  /** A mouth full of teeth whose fire glows while the nest sleeps, and burns once it is awake. */
  private drawNest(nest: HiveNest, pilot: { x: number; y: number }, simTime: number, zoom: number): void {
    const ctx = this.ctx;
    const awake = nest.state !== 'asleep';
    ctx.save();
    ctx.translate(nest.x, nest.y);
    const solid = this.moveNest(nest, pilot, awake) || this.picture('nest', 0, 0, NEST_UNIT, 0, HIVE_COLOR, zoom);
    if (!solid) {
      ctx.fillStyle = 'rgba(36, 14, 28, 0.92)';
      ctx.strokeStyle = awake ? '#ff8fc4' : HIVE_COLOR;
      ctx.lineWidth = 2 / zoom;
      ctx.beginPath();
      for (let i = 0; i < 20; i++) {
        const r = NEST_UNIT * (i % 2 ? 0.8 : 1.2);
        ctx.lineTo(Math.cos((i * Math.PI) / 10) * r, Math.sin((i * Math.PI) / 10) * r);
      }
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
    }
    ctx.globalCompositeOperation = 'lighter';
    NEST_LIGHTS.forEach(([x, y, r], i) => {
      const glow = 0.5 + 0.5 * Math.sin(simTime * (awake ? 5 : 1.2) + i);
      const size = NEST_UNIT * r * (awake ? 1.5 : 1);
      ctx.globalAlpha = (awake ? 0.3 : 0.08) + glow * (awake ? 0.5 : 0.2);
      ctx.drawImage(this.art.glow('#ff7a4a'), x * NEST_UNIT - size, y * NEST_UNIT - size, size * 2, size * 2);
    });
    ctx.restore();
    this.drawName(nest.x, nest.y + NEST_UNIT * 1.25 + 12 / Math.min(1, zoom), `Hive nest ${nest.name}`, '#e06fa8', zoom);
  }

  /** A fortress, with lines from the parts that cover others to those they cover. */
  private drawStronghold(s: Stronghold, drones: readonly DroneEntity[], pilot: { x: number; y: number }, simTime: number, zoom: number): void {
    const ctx = this.ctx;
    const { size } = ENCOUNTERS.stronghold;
    const stands = partsStanding(s, drones);
    const parts = partsOf(s).map((p, i) => ({ ...p, stands: stands[i] }));
    ctx.save();
    const { look } = strongholdLevel(s);
    const still = this.strongholds.picture(look, parts);
    const half = size * STRONGHOLD_REACH;
    const to: [number, number] = [(pilot.x - s.x) / size, (pilot.y - s.y) / size];
    if (still) {
      const moving = this.moves && this.motion.draw(ctx, look, { ...still, parts, awake: s.state !== 'quiet', pilot: to }, s.x, s.y, half, this.moves);
      if (!moving) ctx.drawImage(still.picture, s.x - half, s.y - half, half * 2, half * 2);
    } else {
      // Plain shapes until the picture is there.
      ctx.fillStyle = 'rgba(36, 14, 28, 0.92)';
      ctx.strokeStyle = HIVE_COLOR;
      ctx.lineWidth = 2 / zoom;
      this.drawPolygon(s.x, s.y, size * 0.85, 6);
      ctx.fill();
      ctx.stroke();
      for (const p of parts) {
        if (!p.stands) continue;
        this.drawPolygon(p.x, p.y, size * (p.pylon ? 0.12 : 0.19), p.pylon ? 4 : 6);
        ctx.stroke();
      }
    }
    const awake = s.state !== 'quiet';
    const glow = 0.5 + 0.5 * Math.sin(simTime * (awake ? 4 : 1.1));
    const r = size * (awake ? 0.5 : 0.36);
    ctx.globalCompositeOperation = 'lighter';
    ctx.globalAlpha = (awake ? 0.3 : 0.1) + glow * (awake ? 0.35 : 0.1);
    ctx.drawImage(this.art.glow('#ff7a4a'), s.x - r, s.y - r, r * 2, r * 2);
    // The shields of pylons that only a capital ship breaks.
    for (const d of drones) {
      if (!d.sealed) continue;
      const reach = size * 0.19;
      ctx.globalAlpha = 0.35 + 0.25 * glow;
      ctx.drawImage(this.art.glow('#4cc9c0'), d.x - reach * 1.5, d.y - reach * 1.5, reach * 3, reach * 3);
      ctx.globalAlpha = 0.9;
      ctx.strokeStyle = '#4cc9c0';
      ctx.lineWidth = 3 / zoom;
      this.drawPolygon(d.x, d.y, reach, 6);
      ctx.stroke();
    }
    if (s.state === 'fight' && s.phase < 3) {
      const open = parts.filter((p) => p.stands && p.pylon === (s.phase === 1));
      const covered = [{ x: s.x, y: s.y, reach: size * 0.29 }, ...(s.phase === 1 ? parts.filter((p) => !p.pylon).map((p) => ({ ...p, reach: size * 0.215 })) : [])];
      ctx.strokeStyle = HIVE_COLOR;
      ctx.lineWidth = 2.5 / zoom;
      ctx.globalAlpha = 0.3 + 0.35 * glow;
      for (const to of covered) {
        ctx.beginPath();
        ctx.arc(to.x, to.y, to.reach, 0, Math.PI * 2);
        for (const from of open) {
          const away = Math.hypot(from.x - to.x, from.y - to.y);
          ctx.moveTo(from.x, from.y);
          ctx.lineTo(to.x + ((from.x - to.x) / away) * to.reach, to.y + ((from.y - to.y) / away) * to.reach);
        }
        ctx.stroke();
      }
    }
    ctx.restore();
    this.drawName(s.x, s.y + size + 12 / Math.min(1, zoom), `Hive stronghold ${s.name}`, HIVE_COLOR, zoom);
  }

  private drawMissile(proj: ProjectileEntity, dx: number, dy: number, zoom: number): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(proj.x + dx, proj.y + dy);
    ctx.rotate(Math.atan2(proj.vy, proj.vx));
    ctx.scale(1 / zoom, 1 / zoom);
    ctx.strokeStyle = 'rgba(229, 164, 69, 0.7)';
    ctx.lineWidth = 3;
    ctx.beginPath();
    ctx.moveTo(-6, 0);
    ctx.lineTo(-18, 0);
    ctx.stroke();
    ctx.fillStyle = '#e8fbf9';
    ctx.beginPath();
    ctx.moveTo(8, 0);
    ctx.lineTo(-6, -4);
    ctx.lineTo(-6, 4);
    ctx.fill();
    ctx.restore();
  }

  /** Weapon range, aim line, heat ring, and arrows to drones outside the screen. */
  private drawCombatOverlay(snap: SimStateSnapshot, aim: number, zoom: number): void {
    const ctx = this.ctx;
    const p = snap.player;
    const range = snap.stats.weaponRange;
    const heavy = isHeavy(p.hullId);
    // The guns of a big ship are not in its middle.
    const ahead = heavy ? (HULLS[p.hullId].gunAt ?? 0) : 0;
    const x = p.x + Math.cos(p.angle) * ahead;
    const y = p.y + Math.sin(p.angle) * ahead;
    ctx.save();
    ctx.lineWidth = 1 / zoom;
    ctx.strokeStyle = 'rgba(76, 201, 192, 0.22)';
    for (const g of snap.stats.guns ?? []) {
      ctx.beginPath();
      ctx.arc(x, y, g.range, 0, Math.PI * 2);
      ctx.stroke();
    }

    const color = p.overheated ? '#e05a4f' : '#5de0d6';
    ctx.strokeStyle = color;
    const ray = (angle: number, from: number) => {
      ctx.beginPath();
      ctx.moveTo(x + Math.cos(angle) * from, y + Math.sin(angle) * from);
      ctx.lineTo(x + Math.cos(angle) * range, y + Math.sin(angle) * range);
      ctx.stroke();
    };
    ctx.setLineDash([6 / zoom, 6 / zoom]);
    if (heavy) {
      // Faint: where the guns point now. Bright: where they are going.
      ctx.globalAlpha = 0.35;
      ray(p.gunAngle ?? p.angle, 40);
    }
    ctx.globalAlpha = heavy ? 0.8 : 0.55;
    ray(aim, heavy ? 40 : 26);
    ctx.setLineDash([]);
    ctx.globalAlpha = 1;

    if (heavy) this.drawCourse(p, zoom);
    if (p.weaponHeat > 0) {
      ctx.strokeStyle = p.overheated || p.weaponHeat > 0.75 ? '#e05a4f' : '#e5a445';
      ctx.lineWidth = 4 / zoom;
      ctx.beginPath();
      ctx.arc(p.x, p.y, 29 * sizeOf(p.hullId), -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * p.weaponHeat);
      ctx.stroke();
    }
    // Above a ship with a helm: below it, the text of the largest would lie behind the buttons.
    const side = heavy ? -1 : 1;
    let line = side * 44 * sizeOf(p.hullId);
    const say = (text: string, col: string) => {
      this.drawName(p.x, p.y + line, text, col, zoom);
      line += (side * 16) / zoom;
    };
    if (p.overheated) say('Overheated', '#e05a4f');

    if (snap.stats.magazine > 0) {
      const left = Math.floor(p.missiles);
      say(`${left} / ${snap.stats.magazine} missiles`, left > 0 ? '#5de0d6' : '#e05a4f');
    }
    if (p.lanceFocus > 0 && !p.overheated) say(`Focus ${Math.round(p.lanceFocus * 100)}%`, '#5de0d6');

    const halfW = this.width / 2 / zoom - 30 / zoom;
    const halfH = this.height / 2 / zoom - 70 / zoom;
    for (const dr of snap.activeSystem.drones) {
      if (dr.covered && !dr.hunter?.flees) continue;
      const dx = dr.x - p.x;
      const dy = dr.y - p.y;
      const scale = Math.min(halfW / Math.max(1, Math.abs(dx)), halfH / Math.max(1, Math.abs(dy)));
      if (scale >= 1) continue;
      ctx.save();
      ctx.translate(p.x + dx * scale, p.y + dy * scale);
      ctx.scale(1 / zoom, 1 / zoom);
      ctx.rotate(Math.atan2(dy, dx));
      ctx.fillStyle = dr.hunter ? HUNTER_COLOR : '#e05a4f';
      ctx.beginPath();
      ctx.moveTo(10, 0);
      ctx.lineTo(-6, -7);
      ctx.lineTo(-6, 7);
      ctx.fill();
      ctx.restore();
    }
    ctx.restore();
  }

  /** An arrow round a big ship to the course it holds, longer the faster it goes. */
  private drawCourse(p: PlayerState, zoom: number): void {
    if (!p.helm) return;
    const { ctx } = this;
    ctx.save();
    ctx.translate(p.x, p.y);
    ctx.rotate(p.helm.angle);
    ctx.translate(SHIP_UNIT * sizeOf(p.hullId) * 1.62, 0);
    ctx.scale(1 / zoom, 1 / zoom);
    ctx.fillStyle = '#e5a445';
    ctx.beginPath();
    ctx.moveTo(10 + 16 * p.helm.speed, 0);
    ctx.lineTo(0, -8);
    ctx.lineTo(4, 0);
    ctx.lineTo(0, 8);
    ctx.fill();
    ctx.restore();
  }

  private drawOrderOverlay(snap: SimStateSnapshot, zoom: number): void {
    const ctx = this.ctx;
    const p = snap.player;
    const order = p.order;
    if (order.type === 'IDLE' || (order.type === 'MINE' && order.way && this.dig?.state)) return;

    ctx.save();
    ctx.setLineDash([5 / zoom, 5 / zoom]);
    ctx.lineWidth = 1.2 / zoom;

    if (order.type === 'MOVE_TO') {
      ctx.strokeStyle = 'rgba(76, 201, 192, 0.55)';
      ctx.beginPath();
      ctx.moveTo(p.x, p.y);
      ctx.lineTo(order.x, order.y);
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.beginPath();
      ctx.arc(order.x, order.y, 6 / zoom, 0, Math.PI * 2);
      ctx.stroke();
    } else {
      const target = this.findEntityPos(snap, order.targetId);
      if (target) {
        const col = order.type === 'ATTACK' ? 'rgba(224, 90, 79, 0.55)' : 'rgba(76, 201, 192, 0.45)';
        ctx.strokeStyle = col;
        ctx.beginPath();
        ctx.moveTo(p.x, p.y);
        ctx.lineTo(target.x, target.y);
        ctx.stroke();
      }
    }
    ctx.restore();
  }

  /** A player's station, tile by tile, from the back row to the front. Returns how far it reaches from its middle. */
  private drawStructure(ms: ModularStructure, drones: readonly DroneEntity[], time: number, zoom: number): number {
    const ctx = this.ctx;
    const tiles: { type: GridTileType; x: number; y: number }[] = [];
    let reach = 0;
    for (const [k, type] of Object.entries(ms.grid)) {
      const at = parseGridKey(k);
      if (!at || !GRID_TILES[type]) continue;
      const x = ms.x + (at[0] - GRID_CENTER) * TILE_SIZE;
      const y = ms.y + (at[1] - GRID_CENTER) * TILE_SIZE * Math.cos(TILT);
      tiles.push({ type, x, y });
      reach = Math.max(reach, Math.abs(x - ms.x) + TILE_SIZE / 2, Math.abs(y - ms.y) + TILE_SIZE / 2);
    }
    tiles.sort((a, b) => a.y - b.y || a.x - b.x);

    const near = this.turretTarget(ms, drones);
    const unit = TILE_SIZE / 2;
    for (const { type, x, y } of tiles) {
      const { color } = GRID_TILES[type];
      if (!this.picture(`st_${type}`, x, y, unit, 0, color, zoom, TILT)) {
        this.drawPlainTile(x, y, color);
        continue;
      }
      // With nothing to shoot at, the guns look around.
      if (type === 'turret') this.picture('st_gun', x, y - 1, unit, near ? Math.atan2(near.y - y, near.x - x) : time * 0.25 + x, color, zoom, TILT);
    }

    // Things that glow, over all tiles.
    ctx.save();
    ctx.globalCompositeOperation = 'lighter';
    for (const { type, x, y } of tiles) {
      if (type === 'reactor') {
        const r = 13 + Math.sin(time * 2.6 + x) * 1.5;
        ctx.globalAlpha = 0.5;
        ctx.drawImage(this.art.glow(GRID_TILES.reactor.color), x - r, y - 2 - r, r * 2, r * 2);
      } else if (type === 'relay') {
        ctx.strokeStyle = GRID_TILES.relay.color;
        for (let i = 0; i < 2; i++) {
          const a = (time * 0.35 + i / 2) % 1;
          ctx.globalAlpha = (1 - a) * Math.min(1, a * 5) * 0.7;
          ctx.lineWidth = 1.4 / zoom;
          ctx.beginPath();
          ctx.ellipse(x, y, 5 + a * 26, (5 + a * 26) * Math.cos(TILT), 0, 0, Math.PI * 2);
          ctx.stroke();
        }
      }
    }
    // A lamp blinks at the outer tiles, so that a station is seen from far off.
    if (time % 2 < 0.25) {
      ctx.globalAlpha = 0.9;
      for (const t of [tiles[0], tiles[tiles.length - 1]]) if (t) ctx.drawImage(this.art.glow('#ff6a5a'), t.x - 5, t.y - 5, 10, 10);
    }
    ctx.restore();
    return reach;
  }

  /** Where a beam starts. A station's fire is one beam from its middle in the game's data, and is drawn from each of its guns. */
  private muzzles(beam: { x1: number; y1: number; x2: number; y2: number }, structures: readonly ModularStructure[]): [number, number][] {
    const ms = structures.find((st) => st.x === beam.x1 && st.y === beam.y1);
    const guns: [number, number][] = [];
    for (const [k, type] of Object.entries(ms?.grid ?? {})) {
      const at = parseGridKey(k);
      if (!at || type !== 'turret') continue;
      const x = beam.x1 + (at[0] - GRID_CENTER) * TILE_SIZE;
      const y = beam.y1 + (at[1] - GRID_CENTER) * TILE_SIZE * Math.cos(TILT) - 3;
      const a = Math.atan2(beam.y2 - y, beam.x2 - x);
      guns.push([x + Math.cos(a) * 10, y + Math.sin(a) * 9]);
    }
    return guns.length ? guns : [[beam.x1, beam.y1]];
  }

  /** The drone that a station's turrets fire at, by the same rule as the game's. */
  private turretTarget(ms: ModularStructure, drones: readonly DroneEntity[]): DroneEntity | null {
    let target: DroneEntity | null = null;
    let best = RULES.structure.turretRange;
    for (const d of drones) {
      const away = Math.hypot(d.x - ms.x, d.y - ms.y);
      if (d.hull > 0 && away <= best) [target, best] = [d, away];
    }
    return target;
  }

  private drawPlainTile(x: number, y: number, color: string): void {
    const ctx = this.ctx;
    const w = TILE_SIZE - 2;
    const h = w * Math.cos(TILT);
    const box = (inset: number) => ctx.fillRect(x - w / 2 + inset, y - h / 2 + inset, w - inset * 2, h - inset * 2);
    ctx.fillStyle = color;
    box(0);
    // Lit from the upper left, with a lamp in the middle.
    ctx.fillStyle = 'rgba(255, 255, 255, 0.28)';
    ctx.fillRect(x - w / 2, y - h / 2, w, 1.5);
    ctx.fillRect(x - w / 2, y - h / 2, 1.5, h);
    ctx.fillStyle = 'rgba(4, 8, 14, 0.45)';
    ctx.fillRect(x - w / 2, y + h / 2 - 2, w, 2);
    ctx.fillRect(x + w / 2 - 2, y - h / 2, 2, h);
    box(4);
    ctx.fillStyle = 'rgba(214, 250, 246, 0.85)';
    box(5.5);
  }

  /** Points out a ship or drone that is too small to make out at this zoom. */
  private drawMarker(x: number, y: number, angle: number, unit: number, color: string, zoom: number): void {
    const faint = Math.min(1, (MARKER_BELOW_PX - unit * zoom) / 3);
    if (faint <= 0) return;
    const { ctx } = this;
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(1 / zoom, 1 / zoom);
    ctx.rotate(angle);
    ctx.globalAlpha = 0.85 * faint;
    ctx.strokeStyle = ctx.fillStyle = color;
    ctx.lineWidth = 1.2;
    ctx.beginPath();
    ctx.arc(0, 0, 11, 0.45, Math.PI * 2 - 0.45);
    ctx.stroke();
    ctx.beginPath();
    ctx.moveTo(16, 0);
    ctx.lineTo(10.5, -3.6);
    ctx.lineTo(10.5, 3.6);
    ctx.fill();
    ctx.restore();
  }

  private drawPlayerShip(
    x: number,
    y: number,
    angle: number,
    hullId: HullId,
    speed: number,
    shieldPct: number,
    zoom: number,
    color = '#4cc9c0',
    damage = 0,
    look = '',
    size = sizeOf(hullId),
    gunAngle = angle,
  ): void {
    // A newer server may know ships that this version does not.
    if (!HULLS[hullId]) [hullId, look] = ['vesper', ''];
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(angle);

    const unit = SHIP_UNIT * size;
    this.drawMarker(0, 0, 0, unit, color, zoom);

    const lit = this.art.works;
    if (lit && speed > 18) {
      const r = (7 + Math.min(7, speed * 0.04)) * size;
      ctx.save();
      ctx.globalCompositeOperation = 'lighter';
      ctx.drawImage(this.art.glow(color), -13 * size - r * 1.5, -r * 0.7, r * 3, r * 1.4);
      ctx.restore();
    }
    ctx.rotate(-angle);
    const [bare, batteries] = HULLS[hullId].heavy && look ? apart(look) : [look, []];
    if (this.picture(hullId, 0, 0, unit, angle, color, zoom, 0, damage, bare)) {
      batteries.forEach((of, i) => {
        if (of.startsWith('0')) return;
        const [ahead, side] = PART_SPOTS[hullId].mounts[i];
        const [c, s] = [Math.cos(angle) * unit, Math.sin(angle) * unit];
        this.picture('battery', c * ahead - s * side, s * ahead + c * side, unit * BATTERY_SIZES[hullId]![i], gunAngle, color, zoom, 0, damage, of);
      });
      if (shieldPct > 0.02) {
        ctx.strokeStyle = `rgba(76, 201, 192, ${0.1 + shieldPct * 0.2})`;
        ctx.lineWidth = 1.2 / zoom;
        ctx.beginPath();
        ctx.arc(0, 0, unit * 1.5, 0, Math.PI * 2);
        ctx.stroke();
      }
      ctx.restore();
      return;
    }
    ctx.rotate(angle);

    // Thruster exhaust flame when moving
    if (speed > 18) {
      const flameLen = Math.min(20, 6 + speed * 0.06) * size;
      ctx.fillStyle = 'rgba(76, 201, 192, 0.72)';
      ctx.beginPath();
      ctx.moveTo(-10 * size, -3.5 * size);
      ctx.lineTo(-10 * size - flameLen, 0);
      ctx.lineTo(-10 * size, 3.5 * size);
      ctx.closePath();
      ctx.fill();
    }

    // Hull-specific vector silhouette
    ctx.fillStyle = '#152534';
    ctx.strokeStyle = '#e6edf3';
    ctx.lineWidth = 1.8 / zoom;
    ctx.beginPath();
    traceShip(ctx, hullId, unit);
    ctx.fill();
    ctx.stroke();

    ctx.lineWidth = 3 * size;
    batteries.forEach((_, i) => {
      const [x, y] = PART_SPOTS[hullId].mounts[i].map((v) => v * unit);
      ctx.beginPath();
      ctx.moveTo(x, y);
      ctx.lineTo(x + Math.cos(gunAngle - angle) * 9 * size, y + Math.sin(gunAngle - angle) * 9 * size);
      ctx.stroke();
    });

    // Subtle cockpit / accent mark
    ctx.fillStyle = '#4cc9c0';
    ctx.beginPath();
    ctx.arc(4 * size, 0, 2.5 * size, 0, Math.PI * 2);
    ctx.fill();

    // Shield faint ring
    if (shieldPct > 0.02) {
      ctx.strokeStyle = `rgba(76, 201, 192, ${0.14 + shieldPct * 0.25})`;
      ctx.lineWidth = 1.2 / zoom;
      ctx.beginPath();
      ctx.arc(0, 0, 21 * size, 0, Math.PI * 2);
      ctx.stroke();
    }

    ctx.restore();
  }

  /** The ring around a wreck that is being searched, with a mark for each thing there is to find. */
  private drawSearch(wr: { x: number; y: number }, sec: number, zoom: number): void {
    const { ctx } = this;
    const { dataSec, partSec } = DRONES.salvage;
    const r = Math.max(26, 22 / zoom);
    const at = (s: number) => -Math.PI / 2 + Math.PI * 2 * Math.min(1, s / partSec);
    ctx.save();
    ctx.translate(wr.x, wr.y);
    ctx.lineWidth = 4 / zoom;
    ctx.strokeStyle = 'rgba(88, 105, 125, 0.5)';
    ctx.beginPath();
    ctx.arc(0, 0, r, 0, Math.PI * 2);
    ctx.stroke();
    ctx.strokeStyle = '#f2cc8f';
    ctx.beginPath();
    ctx.arc(0, 0, r, at(0), at(sec));
    ctx.stroke();
    for (const s of [dataSec, partSec]) {
      const [c, n] = [Math.cos(at(s)), Math.sin(at(s))];
      ctx.strokeStyle = sec >= s ? '#f2cc8f' : '#dfe7ef';
      ctx.lineWidth = 3 / zoom;
      ctx.beginPath();
      ctx.moveTo(c * (r - 6 / zoom), n * (r - 6 / zoom));
      ctx.lineTo(c * (r + 6 / zoom), n * (r + 6 / zoom));
      ctx.stroke();
    }
    ctx.restore();
  }

  private drawSelectionBrackets(x: number, y: number, r: number, color: string, zoom: number): void {
    const ctx = this.ctx;
    const len = r * 0.36;
    ctx.save();
    ctx.strokeStyle = color;
    ctx.lineWidth = 1.6 / zoom;
    const corners = [
      [-1, -1],
      [1, -1],
      [1, 1],
      [-1, 1],
    ];
    for (const [cx, cy] of corners) {
      ctx.beginPath();
      ctx.moveTo(x + cx * r, y + cy * (r - len));
      ctx.lineTo(x + cx * r, y + cy * r);
      ctx.lineTo(x + cx * (r - len), y + cy * r);
      ctx.stroke();
    }
    ctx.restore();
  }

  /** Strokes the current path as light: a wide faint line under a bright one. */
  private strokeLight(halo: number): void {
    const ctx = this.ctx;
    if (this.art.works) {
      const core = ctx.lineWidth;
      ctx.save();
      ctx.globalCompositeOperation = 'lighter';
      ctx.globalAlpha = 0.28;
      ctx.lineCap = 'round';
      ctx.lineWidth = core + halo;
      ctx.stroke();
      ctx.restore();
    }
    ctx.stroke();
  }

  private drawPolygon(cx: number, cy: number, r: number, sides: number): void {
    const ctx = this.ctx;
    ctx.beginPath();
    for (let i = 0; i < sides; i++) {
      const a = (i / sides) * Math.PI * 2;
      const x = cx + Math.cos(a) * r;
      const y = cy + Math.sin(a) * r;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.closePath();
  }

  private drawAsteroidPolygon(r: number, id: string): void {
    const ctx = this.ctx;
    let h = 0;
    for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) | 0;
    const sides = 7;
    ctx.beginPath();
    for (let i = 0; i < sides; i++) {
      const a = (i / sides) * Math.PI * 2;
      const jitter = 0.78 + (((Math.abs(h + i * 97) % 100) / 100) * 0.38);
      const x = Math.cos(a) * r * jitter;
      const y = Math.sin(a) * r * jitter;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.closePath();
  }

  /** The names in a system, as boxes on the screen, so that lesser ones can keep clear. */
  private named: { x: number; y: number; w: number; h: number }[] = [];

  /** The name of something in a system. A `lesser` one is left out where it would cover another. */
  /** What one of the wing's pilots says, a bar for their hull, and an arrow at the edge of the screen to those out of sight. */
  private drawMate(snap: SimStateSnapshot, peer: RemotePeerState, cam: CameraState): void {
    const { ctx } = this;
    const zoom = cam.sysZoom;
    const halfW = this.width / 2 / zoom - 24 / zoom;
    const halfH = this.height / 2 / zoom - 90 / zoom;
    const dx = peer.x - cam.sysX;
    const dy = peer.y - cam.sysY;
    const scale = Math.min(halfW / Math.max(1, Math.abs(dx)), halfH / Math.max(1, Math.abs(dy)));
    if (scale < 1) {
      ctx.save();
      ctx.translate(cam.sysX + dx * scale, cam.sysY + dy * scale);
      ctx.scale(1 / zoom, 1 / zoom);
      ctx.rotate(Math.atan2(dy, dx));
      ctx.fillStyle = WING_COLOR;
      ctx.beginPath();
      ctx.moveTo(10, 0);
      ctx.lineTo(-6, -7);
      ctx.lineTo(-6, 7);
      ctx.fill();
      ctx.restore();
      return;
    }
    const low = 20 * (sizeOf(peer.hullId) - 1) + 20 / zoom;
    for (const [i, share, color] of [[0, peer.shield / Math.max(1, peer.maxShield), '#4cc9c0'], [1, peer.hull / Math.max(1, peer.maxHull), peer.hull < peer.maxHull * 0.35 ? '#e05a4f' : '#e5a445']] as const) {
      const y = peer.y + low + (i * 5) / zoom;
      ctx.fillStyle = 'rgba(8, 12, 18, 0.8)';
      ctx.fillRect(peer.x - 18 / zoom, y, 36 / zoom, 3 / zoom);
      ctx.fillStyle = color;
      ctx.fillRect(peer.x - 18 / zoom, y, (36 / zoom) * Math.max(0, Math.min(1, share)), 3 / zoom);
    }
    const call = wingOf(snap)?.calls.filter((c) => c.playerId === peer.playerId && c.systemId === snap.currentSystemId).at(-1);
    if (call) this.drawPillLabel(peer.x, peer.y - 20 * (sizeOf(peer.hullId) - 1) - 40 / zoom, callText(call.call), WING_COLOR, zoom);
  }

  /** A ring around what somebody in the wing pointed at. */
  private drawPointedAt(snap: SimStateSnapshot, zoom: number): void {
    const wing = wingOf(snap);
    for (const call of wing?.calls ?? []) {
      const at = call.targetId && call.systemId === snap.currentSystemId ? this.findEntityPos(snap, call.targetId) : null;
      if (!at) continue;
      const { ctx } = this;
      const r = (30 + 4 * Math.sin(snap.simTime * 5)) / zoom;
      ctx.save();
      ctx.strokeStyle = WING_COLOR;
      ctx.lineWidth = 2.5 / zoom;
      ctx.setLineDash([9 / zoom, 6 / zoom]);
      ctx.beginPath();
      ctx.arc(at.x, at.y, r, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();
      this.drawName(at.x, at.y + 46 / zoom, `${wing!.members.find((m) => m.playerId === call.playerId)?.callsign ?? ''}: this one`, WING_COLOR, zoom);
    }
  }

  private drawName(x: number, y: number, text: string, color: string, zoom: number, lesser = false): boolean {
    const ctx = this.ctx;
    ctx.save();
    ctx.font = '500 13px Inter, system-ui, sans-serif';
    const box = { x: x * zoom, y: y * zoom, w: ctx.measureText(text).width / 2 + 3, h: 8 };
    const free = !lesser || !this.named.some((o) => Math.abs(o.x - box.x) < o.w + box.w && Math.abs(o.y - box.y) < o.h + box.h);
    if (free) {
      this.named.push(box);
      ctx.translate(x, y);
      ctx.scale(1 / zoom, 1 / zoom);
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.fillStyle = color;
      ctx.fillText(text, 0, 0);
    }
    ctx.restore();
    return free;
  }

  private nameAsteroid(ast: AsteroidNode, zoom: number, selected: boolean): void {
    const y = ast.y + ast.radius + 17 / zoom;
    if (this.drawName(ast.x, y, RESOURCES[ast.resourceId].name, selected ? '#e6edf3' : 'rgba(195, 210, 226, 0.85)', zoom, !selected))
      this.drawName(ast.x, y + 16 / zoom, `${ast.amount} left`, 'rgba(155, 174, 196, 0.85)', zoom, !selected);
  }

  /** Writes the names on the map that fit, over everything else. */
  private drawMapNames(names: readonly MapLabel[], cam: CameraState): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(cam.mapX, cam.mapY);
    ctx.scale(1 / cam.mapZoom, 1 / cam.mapZoom);
    ctx.translate(-this.width / 2, -this.height / 2);
    ctx.font = MAP_FONT;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    if (this.nameWidths.size > 3000) this.nameWidths.clear();
    const widthOf = (text: string) => {
      let w = this.nameWidths.get(text);
      if (w === undefined) this.nameWidths.set(text, (w = ctx.measureText(text).width));
      return w;
    };
    const seen = names.filter((l) => l.x > -120 && l.x < this.width + 120 && l.y > -20 && l.y < this.height + 20);
    for (const l of placeLabels(seen, widthOf)) {
      // A dark copy underneath costs less than an outline, and reads well over lines.
      ctx.fillStyle = 'rgba(5, 8, 13, 0.85)';
      ctx.fillText(l.text, l.x + 1, l.y + 1);
      ctx.fillStyle = l.color;
      ctx.fillText(l.text, l.x, l.y);
    }
    ctx.restore();
  }

  private drawPillLabel(x: number, y: number, text: string, color: string, zoom: number): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(1 / zoom, 1 / zoom);
    ctx.font = '600 10.5px "JetBrains Mono", ui-monospace, monospace';
    const w = ctx.measureText(text).width + 12;
    ctx.fillStyle = 'rgba(8, 12, 18, 0.9)';
    ctx.strokeStyle = color;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.roundRect(-w / 2, -9, w, 18, 3);
    ctx.fill();
    ctx.stroke();
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillStyle = color;
    ctx.fillText(text, 0, 0);
    ctx.restore();
  }

  private findEntityPos(snap: SimStateSnapshot, id: string): { x: number; y: number } | null {
    const s = snap.activeSystem;
    const base =
      s.asteroids.find((a) => a.id === id) ??
      s.stations.find((x) => x.id === id) ??
      s.drones.find((x) => x.id === id) ??
      s.derelicts.find((x) => x.id === id) ??
      s.wrecks.find((x) => x.id === id) ??
      vesselSpots(s).find((x) => x.id === id) ??
      captainOf(snap, id);
    if (base) return base;
    const planet = isPort(id) ? portPlace(id).planetId : id;
    const mod =
      sharedStations(snap).find((x) => x.id === planet && x.systemId === s.star.id) ??
      snap.structures.find((x) => x.id === planet && x.systemId === s.star.id);
    if (mod) return { x: mod.x, y: mod.y };
    const pl = s.planets.find((x) => x.id === planet);
    if (pl) return planetPos(pl);
    const fl = snap.fleetShips.find(
      (x) => x.id === id && getAutomatedShipVisibleSystemId(x) === s.star.id && (x.x !== 0 || x.y !== 0),
    );
    if (fl) return { x: fl.x, y: fl.y };
    return null;
  }

  /** Heavy ships that wait for their pilots. */
  private drawVessels(snap: SimStateSnapshot, zoom: number): void {
    const own = snap.player.ships;
    for (const v of vesselSpots(snap.activeSystem)) {
      const mine = (v.siteId || own.some((s) => s.place && s.id === v.shipId)) && v.ownerId === (snap.multiplayer?.playerId ?? v.ownerId);
      const color = mine ? '#4cc9c0' : '#8a9bb0';
      // A ship being built grows from bow to stern, inside its outline.
      if (v.siteId) this.drawSite(v, zoom);
      else this.drawPlayerShip(v.x, v.y, v.angle, v.hullId, 0, 0, zoom, color, v.crippled ? 2 : 0, lookOf({ mounts: v.mounts, bays: v.bays }), undefined, v.angle);
      const reach = SHIP_UNIT * sizeOf(v.hullId);
      if (snap.player.selectedTargetId === v.id) this.drawSelectionBrackets(v.x, v.y, reach, color, zoom);
      this.drawName(v.x, v.y + reach + 8 / zoom, `${mine ? 'Your' : `${v.callsign}'s`} ${HULLS[v.hullId]?.name ?? 'ship'}${v.siteId ? ', being built' : v.crippled ? ', crippled' : v.hull ? ', under attack' : ''}`, v.crippled || v.hull ? '#e05a4f' : color, zoom);
      if (v.hull) {
        const [wide, high] = [70 / zoom, 5 / zoom];
        this.ctx.fillStyle = 'rgba(255, 255, 255, 0.18)';
        this.ctx.fillRect(v.x - wide / 2, v.y - reach - 12 / zoom, wide, high);
        this.ctx.fillStyle = '#e05a4f';
        this.ctx.fillRect(v.x - wide / 2, v.y - reach - 12 / zoom, wide * v.hull, high);
      }
    }
    const more = new Map<string, number>();
    for (const v of snap.activeSystem.vessels ?? []) if (v.stationId) more.set(v.stationId, (more.get(v.stationId) ?? 0) + 1);
    for (const [id, n] of more) {
      const at = n > MOORED_SHOWN && this.findEntityPos(snap, id);
      if (at) this.drawName(at.x, at.y - 80 - 12 / zoom, `${n - MOORED_SHOWN} more big ships moored`, '#8a9bb0', zoom);
    }
  }

  private drawSite(v: Vessel, zoom: number): void {
    const { ctx } = this;
    const reach = SHIP_UNIT * sizeOf(v.hullId);
    const done = [0.2, 0.45, 0.7, 0.9, 1][v.stage ?? 0] ?? 1;
    ctx.save();
    ctx.translate(v.x, v.y);
    ctx.rotate(v.angle);
    ctx.beginPath();
    traceShip(ctx, v.hullId, reach);
    ctx.setLineDash([6 / zoom, 5 / zoom]);
    ctx.strokeStyle = '#c9b27f';
    ctx.lineWidth = 1.5 / zoom;
    ctx.stroke();
    ctx.setLineDash([]);
    ctx.beginPath();
    ctx.rect(reach * (1 - 2 * done), -reach, reach * 2 * done, reach * 2);
    ctx.clip();
    ctx.rotate(-v.angle);
    ctx.translate(-v.x, -v.y);
    this.drawPlayerShip(v.x, v.y, v.angle, v.hullId, 0, 0, zoom, '#c9b27f', 0, lookOf({ mounts: v.mounts, bays: v.bays }));
    ctx.restore();
  }

  /** Hit-tests entities in local System View. */
  hitTestSystem(wx: number, wy: number, snap: SimStateSnapshot, cam: CameraState): { id: string; kind: string } | null {
    const s = snap.activeSystem;
    const isTouchWidth = this.width <= 900;
    const pad = (isTouchWidth ? 22 : 12) / cam.sysZoom;

    for (const dr of s.drones) {
      if (dr.covered) continue;
      const radius = radiusOf(dr);
      if (Math.hypot(dr.x - wx, dr.y - wy) <= Math.max(radius, 20) + pad) return { id: dr.id, kind: 'drone' };
    }
    for (const ship of snap.fleetShips) {
      if (getAutomatedShipVisibleSystemId(ship) !== s.star.id) continue;
      if (ship.x === 0 && ship.y === 0) continue;
      if (Math.hypot(ship.x - wx, ship.y - wy) <= 18 + pad) return { id: ship.id, kind: 'fleet' };
    }
    for (const v of vesselSpots(s)) {
      if (Math.hypot(v.x - wx, v.y - wy) <= SHIP_UNIT * sizeOf(v.hullId) * 0.8 + pad) return { id: v.id, kind: 'vessel' };
    }
    for (const peer of snap.multiplayer?.peers ?? []) {
      if (docksOf(peer.hullId) && !peer.dockedStationId && Math.hypot(peer.x - wx, peer.y - wy) <= SHIP_UNIT * sizeOf(peer.hullId) * 0.8 + pad) return { id: aboardId(peer.playerId), kind: 'host' };
    }
    for (const wr of s.wrecks) {
      if (Math.hypot(wr.x - wx, wr.y - wy) <= 16 + pad) return { id: wr.id, kind: 'wreck' };
    }
    for (const der of s.derelicts) {
      if (Math.hypot(der.x - wx, der.y - wy) <= der.radius + pad) return { id: der.id, kind: 'derelict' };
    }
    for (const st of s.stations) {
      if (Math.hypot(st.x - wx, st.y - wy) <= 34 + pad) return { id: st.id, kind: 'station' };
    }
    const localStructs = allStations(snap).filter((x) => x.systemId === s.star.id);
    for (const ms of localStructs) {
      if (Math.hypot(ms.x - wx, ms.y - wy) <= 46 + pad) return { id: ms.id, kind: 'structure' };
    }
    for (const ast of s.asteroids) {
      if (Math.hypot(ast.x - wx, ast.y - wy) <= ast.radius + pad) return { id: ast.id, kind: 'asteroid' };
    }
    for (const pl of s.planets) {
      const px = Math.cos(pl.orbitAngle) * pl.orbitRadius;
      const py = Math.sin(pl.orbitAngle) * pl.orbitRadius;
      if (Math.hypot(px - wx, py - wy) <= pl.radius * PLANET_DRAW_SCALE + pad) return { id: pl.id, kind: 'planet' };
    }
    return null;
  }

  /** Hit-tests charted stars in Archipelago View. */
  hitTestMap(mx: number, my: number, snap: SimStateSnapshot, cam: CameraState): StarSystemDef | null {
    const here = snap.activeSystem.star;
    const fling = landmarksIn(snap).sites.get(here.id) === 'black_hole' ? LANDMARKS.blackHole.flingLY : 0;
    const hitRadius = (this.width <= 900 ? 24 : 15) / cam.mapZoom;
    let best: StarSystemDef | null = null;
    let bestDist = hitRadius;
    for (const star of starsInBox(snap.knownStars, mx - hitRadius, my - hitRadius, mx + hitRadius, my + hitRadius)) {
      if (!snap.chartedSystemIds.has(star.id) && Math.hypot(star.x - here.x, star.y - here.y) > fling) continue;
      const d = Math.hypot(star.x - mx, star.y - my);
      if (d < bestDist) {
        bestDist = d;
        best = star;
      }
    }
    return best;
  }
}
