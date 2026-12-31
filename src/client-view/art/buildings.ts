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

export const COLORS: Record<string, string> = {
  hub: '#8ff0b7', habitat: '#d9e3ea', generator: '#ffd84d', mine: '#d08a4c', warehouse: '#9fb0bf', lab: '#7cc7ff',
  clinic: '#ff9aa2', park: '#7fcf7a', farm: '#b7d26a', turret: '#e05a4f', storm_shield: '#b79bff',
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

const DRAW: Record<string, (ctx: Ctx, level: number, night: number) => void> = {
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
