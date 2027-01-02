import { starById } from '../sim-core/galaxy';
import { projectShare } from '../sim-core/projects';
import { createProfile, mapSize, planetSeed } from '../sim-core/planets';
import type { SurfaceSettlement } from '../sim-core/expedition';
import type { OutpostState, SimStateSnapshot } from '../sim-core/types';
import { hydrateStarSystem } from '../sim-core/universe';
import type { Art } from './art/art';
import { TOWN_LOOKS, Towns } from './art/town';

const SQRT3 = Math.sqrt(3);

/** How dark a colony looks, by the same signs that everyone sees from orbit. */
const lookOf = (op: OutpostState) => {
  const condition = 100 - (op.neglect ?? 0);
  return condition < 25 ? 3 : condition < 50 || (op.raided?.slower ?? 0) >= 50 ? 2 : condition < 75 || op.morale < 50 || op.raided ? 1 : 0;
};

let towns: Towns | null = null;
let drawn: { key: string; settlements: SurfaceSettlement[] } | null = null;

/** Paints the colony in a `data-town` canvas from above, without the ground, which is only known near it. Returns whether it has to be painted again. */
export function paintTownPicture(root: HTMLElement, snap: SimStateSnapshot, art: Art): boolean {
  const c = root.querySelector<HTMLCanvasElement>('canvas[data-town]');
  if (!c || c.dataset.drawn || !c.clientWidth) return false;
  const op = snap.outposts.find((o) => o.id === c.dataset.town);
  const star = op && starById(snap.knownStars, op.systemId);
  const planet = star && hydrateStarSystem(star).planets.find((p) => p.id === op.planetId);
  const map = planet && mapSize(planet.radius);
  if (!op || op.hex === undefined || !star || !planet || !map) return false;
  const { world } = createProfile(planetSeed(star.seed, planet.id), planet, star.security);
  const look = TOWN_LOOKS[world] ?? TOWN_LOOKS['Rocky Barren'];
  const dpr = Math.min(2, window.devicePixelRatio || 1);
  const w = c.clientWidth;
  const h = c.clientHeight;
  c.width = Math.round(w * dpr);
  c.height = Math.round(h * dpr);
  const ctx = c.getContext('2d')!;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

  const spot = (hex: number) => ({ x: SQRT3 * ((hex % map.width) + (Math.floor(hex / map.width) % 2) / 2), y: 1.5 * Math.floor(hex / map.width) });
  const middle = spot(op.hex);
  const size = [30, 27, 23, 19][op.stage ?? 0] ?? 19;
  const cam = { x: middle.x, y: middle.y, size };
  const turn = SQRT3 * map.width;
  const each = (run: (hex: number, x: number, y: number) => void) => {
    for (let hex = 0; hex < map.width * map.height; hex++) {
      const at = spot(hex);
      const dx = at.x - cam.x;
      const x = (dx - Math.round(dx / turn) * turn) * size + w / 2;
      const y = (at.y - cam.y) * size + h / 2;
      if (x > -2 * size && x < w + 2 * size && y > -2 * size && y < h + 3 * size) run(hex, x, y);
    }
  };
  ctx.fillStyle = '#0d141d';
  ctx.fillRect(0, 0, w, h);
  each((hex, x, y) => {
    ctx.beginPath();
    for (let i = 0; i < 6; i++) ctx.lineTo(x + size * Math.sin((i * Math.PI) / 3), y - size * Math.cos((i * Math.PI) / 3));
    ctx.closePath();
    ctx.globalAlpha = 0.3 + (Math.imul(hex + 1, 0x9e3779b1) >>> 28) / 90;
    ctx.fillStyle = look.cleared;
    ctx.fill();
  });
  ctx.globalAlpha = 1;

  const key = JSON.stringify([op.id, op.hex, op.stage, op.buildings, op.roads, op.project, op.monument, op.port, lookOf(op)]);
  if (drawn?.key !== key) {
    drawn = {
      key,
      settlements: [{ hex: op.hex, owner: '', mine: true, stage: op.stage, buildings: op.buildings, roads: op.roads, monument: op.monument, port: op.port, look: lookOf(op),
        project: op.project && { ...op.project, level: op.project.done ? 3 : projectShare(op.project) >= 0.5 ? 2 : 1 } } as unknown as SurfaceSettlement],
    };
  }
  towns ??= new Towns(art);
  towns.paint(ctx, { planetId: op.planetId, world, width: map.width, height: map.height, settlements: drawn.settlements, nights: false }, cam, w, h, dpr, 0, true, each);
  if (!towns.waiting) c.dataset.drawn = '1';
  return towns.waiting;
}
