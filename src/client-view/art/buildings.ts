import { portPads } from './port-models';

/** Small drawings of what stands on a colony's hexes, seen from above and a little from the south. */

type Ctx = CanvasRenderingContext2D;

const LIT = '#ffd58a';
const WALL = '#c9d3dc';
const SHADE = '#7d8995';
const DARK = '#3a4450';

/** Draws one building at a hex. `size` is the hex's, and `night` from 0 to 1 lights its windows. */
export function drawBuilding(ctx: Ctx, kind: string, level: number, x: number, y: number, size: number, night: number): void {
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(size * 1.2, size * 1.2);
  ctx.lineJoin = 'round';
  // The plot it stands on, so that it reads on any ground.
  ctx.fillStyle = 'rgba(14,20,28,0.45)';
  ctx.beginPath();
  ctx.ellipse(0, 0.12, 0.72, 0.56, 0, 0, Math.PI * 2);
  ctx.fill();
  if (size < 11) {
    // Too small for a drawing: a dot in the building's colour.
    ctx.fillStyle = COLORS[kind] ?? WALL;
    ctx.fillRect(-0.36, -0.36, 0.72, 0.72);
  } else {
    (DRAW[kind] ?? DRAW.warehouse)(ctx, level, night);
    for (let i = 0; i < level - 1; i++) disc(ctx, (i - (level - 2) / 2) * 0.24, 0.66, 0.08, LIT);
  }
  ctx.restore();
}

/** The plain drawing of a ruin: broken walls and stones, a few in the building's colour. `size` is that of what stood there. */
export function drawRubble(ctx: Ctx, kind: string, hex: number, x: number, y: number, size: number): void {
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(size, size);
  ctx.fillStyle = 'rgba(14,20,28,0.45)';
  ctx.beginPath();
  ctx.ellipse(0, 0.1, 0.84, 0.68, 0, 0, Math.PI * 2);
  ctx.fill();
  const luck = (n: number) => ((Math.sin((hex % 97) * 12.9 + n * 78.2) * 43758.5) % 1 + 1) % 1;
  for (let i = 0; i < 9; i++) {
    const turn = i * 2.4 + luck(0) * 6;
    const far = 0.62 * Math.sqrt(i / 9);
    const r = 0.1 + 0.12 * luck(i + 1);
    const [px, py] = [Math.cos(turn) * far, Math.sin(turn) * far * 0.85];
    for (const [color, up] of [[DARK, 0], [i % 4 === 1 ? COLORS[kind] ?? SHADE : i % 2 ? SHADE : '#9aa3ac', 0.09]] as const) {
      ctx.fillStyle = color;
      ctx.beginPath();
      for (let k = 0; k < 5; k++) ctx.lineTo(px + r * (0.7 + 0.5 * luck(i * 5 + k)) * Math.cos(k * 1.257), py - up + r * (0.7 + 0.5 * luck(i * 5 + k)) * Math.sin(k * 1.257));
      ctx.fill();
    }
  }
  ctx.restore();
}

/** The plain drawing of a spaceport, with its pads where ships stand. */
export function drawPort(ctx: Ctx, gentle: boolean, level: number, x: number, y: number, size: number, night: number): void {
  const unit = Math.sqrt(7);
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(size, size);
  ctx.fillStyle = '#5c6670';
  for (let i = -1; i < 6; i++) {
    const [cx, cy] = i < 0 ? [0, 0] : [Math.cos((i * Math.PI) / 3) * Math.sqrt(3), Math.sin((i * Math.PI) / 3) * Math.sqrt(3)];
    ctx.beginPath();
    for (let k = 0; k < 6; k++) ctx.lineTo(cx + 0.98 * Math.sin((k * Math.PI) / 3), cy + 0.98 * Math.cos((k * Math.PI) / 3));
    ctx.fill();
  }
  disc(ctx, 0, 0, 2.1, gentle ? '#8b96a1' : DARK);
  const pads = portPads(gentle, level);
  const top = Math.max(...pads.map((p) => p.z));
  if (gentle) block(ctx, -0.25, 0.1, 0.5, 0.4, (top * 0.78 + 0.4) * unit, '#dfe5ea');
  for (const p of pads) {
    const [px, py] = [p.x * unit, -(p.y + p.z * 0.78) * unit];
    disc(ctx, px, py, p.r * unit * 1.15, '#ff6f9c');
    disc(ctx, px, py, p.r * unit, night > 0.25 ? '#3a4450' : '#262e37');
  }
  ctx.restore();
}

/** The plain drawing of a grand project, on a hex and the six around it. */
export function drawProject(ctx: Ctx, kind: string, level: number, x: number, y: number, size: number, night: number): void {
  const color = COLORS[kind] ?? WALL;
  const lit = night > 0.25 ? LIT : DARK;
  ctx.save();
  ctx.translate(x, y);
  ctx.scale(size, size);
  ctx.fillStyle = '#5c6670';
  for (let i = -1; i < 6; i++) {
    const [cx, cy] = i < 0 ? [0, 0] : [Math.cos((i * Math.PI) / 3) * Math.sqrt(3), Math.sin((i * Math.PI) / 3) * Math.sqrt(3)];
    ctx.beginPath();
    for (let k = 0; k < 6; k++) ctx.lineTo(cx + 0.98 * Math.sin((k * Math.PI) / 3), cy + 0.98 * Math.cos((k * Math.PI) / 3));
    ctx.fill();
  }
  disc(ctx, 0, 0, 1.6, SHADE);
  disc(ctx, 0, 0, 1.45, level < 3 ? DARK : '#9aa6b1');
  const h = [0.6, 1.9, 3.4][Math.max(0, Math.min(2, level - 1))];
  ctx.fillStyle = color;
  if (kind === 'great_dome') {
    disc(ctx, 0, 0, 1.35, '#5f8f4f');
    ctx.strokeStyle = color;
    ctx.lineWidth = 0.09;
    for (const r of level > 1 ? [1.4, 0.95, 0.5] : [1.4]) {
      ctx.beginPath();
      ctx.arc(0, 0, r, 0, Math.PI * 2);
      ctx.stroke();
    }
  } else if (kind === 'university') {
    block(ctx, -1.2, -0.1, 2.4, 0.7, h * 0.12, '#dfe5ea');
    windows(ctx, -1.05, 0.2, 9, 0.24, night);
    if (level > 1) block(ctx, -0.16, -0.5, 0.32, 0.3, h * 0.55, '#33455f');
    if (level > 2) disc(ctx, 0, -0.4, 0.62, color);
  } else {
    // A tower with a wide foot.
    const wide = kind === 'deep_core' ? 1 : 0.55;
    if (kind === 'deep_core') disc(ctx, 0, 0, 0.9, '#ff7a2a');
    ctx.fillStyle = kind === 'space_elevator' ? '#e9eef2' : color;
    ctx.beginPath();
    ctx.moveTo(-wide, 0.45);
    ctx.lineTo(-0.12, 0.45 - h);
    ctx.lineTo(0.12, 0.45 - h);
    ctx.lineTo(wide, 0.45);
    ctx.fill();
    ctx.fillStyle = lit;
    ctx.fillRect(-0.05, 0.3 - h * 0.7, 0.1, h * 0.5);
    if (level > 2) {
      if (kind === 'space_elevator') {
        ctx.fillStyle = color;
        ctx.fillRect(-0.03, -h - 2.5, 0.06, 3);
      } else disc(ctx, 0, 0.4 - h, 0.22, color);
    }
  }
  ctx.restore();
}

export const COLORS: Record<string, string> = {
  hub: '#8ff0b7', habitat: '#d9e3ea', generator: '#ffd84d', mine: '#d08a4c', warehouse: '#9fb0bf', lab: '#7cc7ff',
  clinic: '#ff9aa2', park: '#7fcf7a', farm: '#b7d26a', turret: '#e05a4f', storm_shield: '#b79bff',
  space_elevator: '#59fff2', great_dome: '#9dffcf', university: '#ffd15c', deep_core: '#ff9a4c', aegis_spire: '#a86bff',
  beacon: '#ffdc73', colossus: '#ffc857', halo: '#5ad8ff', obelisk: '#bf80ff', flagship: '#e9eef2',
};

/** Roads run from the middle of a hex to everything built beside it. */
export function drawRoad(ctx: Ctx, x: number, y: number, size: number, towards: { x: number; y: number }[]): void {
  ctx.lineCap = 'round';
  for (const [color, wide] of [['rgba(10,14,20,0.6)', 0.34], ['#8b949e', 0.22]] as const) {
    ctx.strokeStyle = color;
    ctx.lineWidth = size * wide;
    ctx.beginPath();
    ctx.moveTo(x, y);
    ctx.lineTo(x + 0.01, y);
    for (const t of towards) {
      ctx.moveTo(x, y);
      ctx.lineTo(t.x, t.y);
    }
    ctx.stroke();
  }
}

function disc(ctx: Ctx, x: number, y: number, r: number, color: string): void {
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.arc(x, y, r, 0, Math.PI * 2);
  ctx.fill();
}

/** A block with a lighter roof. */
function block(ctx: Ctx, x: number, y: number, w: number, h: number, tall: number, roof: string, wall = SHADE): void {
  ctx.fillStyle = wall;
  ctx.fillRect(x, y, w, h);
  ctx.fillStyle = roof;
  ctx.fillRect(x, y - tall, w, h);
  ctx.strokeStyle = 'rgba(8,12,18,0.55)';
  ctx.lineWidth = 0.03;
  ctx.strokeRect(x, y - tall, w, h + tall);
}

function windows(ctx: Ctx, x: number, y: number, count: number, step: number, night: number): void {
  ctx.fillStyle = night > 0.25 ? LIT : DARK;
  for (let i = 0; i < count; i++) ctx.fillRect(x + i * step, y, step * 0.5, 0.09);
}

function dome(ctx: Ctx, x: number, y: number, r: number, color: string, night: number): void {
  disc(ctx, x, y + r * 0.18, r, SHADE);
  disc(ctx, x, y, r, color);
  if (night > 0.25) disc(ctx, x, y, r * 0.55, 'rgba(255,205,120,0.75)');
  ctx.strokeStyle = 'rgba(255,255,255,0.75)';
  ctx.lineWidth = r * 0.14;
  ctx.beginPath();
  ctx.arc(x, y, r * 0.72, Math.PI * 1.05, Math.PI * 1.5);
  ctx.stroke();
}

/** A monument: something tall in its own colour on steps, or a ring. */
const monument = (kind: string) => (ctx: Ctx): void => {
  disc(ctx, 0, 0.2, 0.55, '#dfe5ea');
  disc(ctx, 0, 0.14, 0.4, SHADE);
  ctx.fillStyle = ctx.strokeStyle = COLORS[kind];
  if (kind === 'halo') {
    ctx.lineWidth = 0.14;
    ctx.beginPath();
    ctx.arc(0, -0.45, 0.45, 0, Math.PI * 2);
    ctx.stroke();
    return;
  }
  ctx.beginPath();
  ctx.moveTo(-0.16, 0.16);
  ctx.lineTo(-0.09, -0.9);
  ctx.lineTo(0, -1.05);
  ctx.lineTo(0.09, -0.9);
  ctx.lineTo(0.16, 0.16);
  ctx.fill();
  if (kind !== 'obelisk') disc(ctx, 0, -1, 0.17, '#eafffb');
};

const DRAW: Record<string, (ctx: Ctx, level: number, night: number) => void> = {
  beacon: monument('beacon'), colossus: monument('colossus'), halo: monument('halo'), obelisk: monument('obelisk'), flagship: monument('flagship'),
  hub(ctx, _level, night) {
    block(ctx, -0.55, 0.02, 1.1, 0.36, 0.12, '#aab7c2');
    dome(ctx, 0, -0.12, 0.4, '#dff3ea', night);
    windows(ctx, -0.45, 0.32, 5, 0.2, night);
    ctx.fillStyle = COLORS.hub;
    ctx.fillRect(-0.02, -0.85, 0.05, 0.4);
    ctx.fillRect(0.02, -0.85, 0.24, 0.14);
  },
  habitat(ctx, level, night) {
    const at = [[-0.28, 0.12], [0.28, 0.16], [0.02, -0.28]];
    for (const [x, y] of at.slice(0, Math.max(1, level)).reverse()) dome(ctx, level === 1 ? 0 : x, level === 1 ? 0 : y, level === 1 ? 0.42 : 0.3, WALL, night);
  },
  generator(ctx, level, night) {
    for (let i = 0; i < level; i++) {
      const x = (i - (level - 1) / 2) * 0.42;
      disc(ctx, x, 0.1, 0.2, SHADE);
      disc(ctx, x, -0.02, 0.2, '#e8edf1');
      disc(ctx, x, -0.02, 0.1, night > 0.25 ? '#fff0a8' : COLORS.generator);
    }
  },
  farm(ctx, level, night) {
    for (let i = 0; i < 4; i++) {
      ctx.fillStyle = i % 2 ? '#6f8f3f' : COLORS.farm;
      ctx.fillRect(-0.5, -0.3 + i * 0.19, 1, 0.15);
    }
    for (let i = 0; i < level; i++) {
      // Glasshouses, lit from inside at night.
      block(ctx, -0.46 + i * 0.33, -0.12, 0.26, 0.34, 0.08, night > 0.25 ? '#ffe9a0' : '#cfeee6');
    }
  },
  mine(ctx, level, night) {
    disc(ctx, 0, 0.12, 0.44, '#4a3426');
    disc(ctx, 0, 0.14, 0.28, '#2a1c14');
    ctx.strokeStyle = COLORS.mine;
    ctx.lineWidth = 0.08;
    ctx.beginPath();
    for (let i = 0; i < level; i++) {
      const x = (i - (level - 1) / 2) * 0.34;
      ctx.moveTo(x - 0.16, 0.2);
      ctx.lineTo(x, -0.5);
      ctx.lineTo(x + 0.16, 0.2);
    }
    ctx.stroke();
    if (night > 0.25) disc(ctx, 0, -0.5, 0.07, LIT);
  },
  warehouse(ctx, level, night) {
    for (let i = 0; i < level; i++) block(ctx, -0.5, -0.3 + i * 0.28, 1, 0.2, 0.1, '#8fa0b0');
    windows(ctx, -0.36, 0.18, 4, 0.2, night);
  },
  lab(ctx, level, night) {
    block(ctx, -0.45, 0.05, 0.9, 0.3, 0.14, '#cfe3f2');
    windows(ctx, -0.36, 0.26, 4, 0.2, night);
    for (let i = 0; i < level; i++) {
      const x = (i - (level - 1) / 2) * 0.34;
      disc(ctx, x, -0.24, 0.17, '#eef6fb');
      disc(ctx, x + 0.03, -0.27, 0.09, COLORS.lab);
    }
  },
  clinic(ctx, level, night) {
    block(ctx, -0.42, 0.08, 0.84, 0.28, 0.2 + level * 0.1, '#eef2f5');
    windows(ctx, -0.32, 0.26, 4, 0.18, night);
    const y = -0.04 - level * 0.1;
    // Green, because the red cross is a protected emblem.
    ctx.fillStyle = '#12a85c';
    ctx.fillRect(-0.05, y - 0.1, 0.1, 0.28);
    ctx.fillRect(-0.14, y - 0.01, 0.28, 0.1);
  },
  park(ctx, level) {
    disc(ctx, 0, 0.08, 0.52, '#4f8f4d');
    disc(ctx, 0.18, 0.2, 0.15, '#5fb4d9');
    const trees = [[-0.24, -0.06], [0.16, -0.18], [-0.06, 0.28], [-0.3, 0.26], [0.36, 0], [-0.04, -0.3]];
    for (const [x, y] of trees.slice(0, level * 2)) {
      disc(ctx, x, y + 0.04, 0.13, '#2c5a30');
      disc(ctx, x, y, 0.12, COLORS.park);
    }
  },
  turret(ctx, level) {
    disc(ctx, 0, 0.1, 0.4, SHADE);
    disc(ctx, 0, 0, 0.34, '#a9b4be');
    ctx.strokeStyle = DARK;
    ctx.lineWidth = 0.1;
    ctx.beginPath();
    for (let i = 0; i < level; i++) {
      const x = (i - (level - 1) / 2) * 0.16;
      ctx.moveTo(x, 0);
      ctx.lineTo(x, -0.62);
    }
    ctx.stroke();
    disc(ctx, 0, 0, 0.15, COLORS.turret);
  },
  storm_shield(ctx, level, night) {
    disc(ctx, 0, 0.1, 0.22, SHADE);
    disc(ctx, 0, 0, 0.2, '#dcd2ff');
    ctx.strokeStyle = `rgba(183,155,255,${0.7 + 0.3 * night})`;
    ctx.lineWidth = 0.06;
    for (let i = 0; i < level; i++) {
      ctx.beginPath();
      ctx.arc(0, 0.04, 0.34 + i * 0.13, Math.PI * 1.12, Math.PI * 1.88);
      ctx.stroke();
    }
  },
};
