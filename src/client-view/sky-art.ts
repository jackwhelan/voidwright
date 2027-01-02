import { starById } from '../sim-core/galaxy';
import { SKY, skyEvent, skyHere, skyLight } from '../sim-core/sky';
import type { SimStateSnapshot, SkyEvent, StarSystemDef } from '../sim-core/types';
import { systemScale } from '../sim-core/universe';
import { LABEL_RANK } from './map-labels';
import { iceField, SKY_COLORS } from './sky-ui';

/** Draws comets, dying stars and what they leave, in space and on the map. */

export interface SkyPainter {
  ctx: CanvasRenderingContext2D;
  glow: (color: string) => HTMLCanvasElement;
  /** A piece of ice, turned. False until its picture is ready. */
  ice: (radius: number, heading: number) => boolean;
  name: (x: number, y: number, text: string, color: string) => void;
  time: number;
  zoom: number;
  calm: boolean;
}

function light(at: SkyPainter, color: string, x: number, y: number, rx: number, ry: number, alpha: number): void {
  at.ctx.globalAlpha = Math.max(0, Math.min(1, alpha));
  at.ctx.drawImage(at.glow(color), x - rx, y - ry, rx * 2, ry * 2);
}

/** A long soft streak from the comet, pointing away from the star. */
function tail(at: SkyPainter, angle: number, length: number, width: number, rgb: string, alpha: number): void {
  const { ctx } = at;
  ctx.save();
  ctx.rotate(angle);
  const grad = ctx.createLinearGradient(0, 0, length, 0);
  grad.addColorStop(0, `rgba(${rgb}, ${alpha})`);
  grad.addColorStop(0.3, `rgba(${rgb}, ${alpha * 0.42})`);
  grad.addColorStop(1, `rgba(${rgb}, 0)`);
  ctx.fillStyle = grad;
  // Several thin shapes over each other, so that the edge is soft.
  for (const w of [1, 0.66, 0.36]) {
    ctx.beginPath();
    ctx.moveTo(0, -width * 0.42 * w);
    ctx.quadraticCurveTo(length * 0.4, -width * 0.72 * w, length, -width * w);
    ctx.lineTo(length, width * w);
    ctx.quadraticCurveTo(length * 0.4, width * 0.72 * w, 0, width * 0.42 * w);
    ctx.fill();
  }
  ctx.restore();
}

/** Under everything else, as its tail is long. */
export function drawCometTail(at: SkyPainter, e: SkyEvent): void {
  const { ctx } = at;
  const away = Math.atan2(e.y, e.x);
  const sway = at.calm ? 0 : Math.sin(at.time * 0.5) * 0.02;
  ctx.save();
  ctx.translate(e.x, e.y);
  ctx.globalCompositeOperation = 'lighter';
  tail(at, away + sway, 1150, 175, '120, 200, 255', 0.2);
  tail(at, away + 0.16 - sway, 820, 120, '255, 226, 178', 0.13);
  light(at, SKY_COLORS.comet, 0, 0, SKY.comet.radius * 3.1, SKY.comet.radius * 3.1, 0.55);
  if (!at.calm) {
    for (let i = 0; i < 26; i++) {
      const go = (at.time * (0.05 + (i % 5) * 0.012) + i * 0.137) % 1;
      const side = Math.sin(i * 12.9) * (30 + go * 110);
      const far = 60 + go * 880;
      const x = Math.cos(away) * far - Math.sin(away) * side;
      const y = Math.sin(away) * far + Math.cos(away) * side;
      light(at, '#d8f2ff', x, y, 5, 5, 0.7 * (1 - go));
    }
  }
  ctx.restore();
}

export function drawComet(at: SkyPainter, e: SkyEvent): void {
  const { ctx } = at;
  const r = SKY.comet.radius;
  const open = e.phase === 'heart';
  ctx.save();
  ctx.translate(e.x, e.y);
  if (open) {
    // The shell drifts apart around the heart.
    for (let i = 0; i < 5; i++) {
      const a = i * 1.257 + 0.4;
      const far = r * (0.8 + 0.06 * (at.calm ? 0 : Math.sin(at.time * 0.6 + i)));
      ctx.save();
      ctx.translate(Math.cos(a) * far, Math.sin(a) * far);
      at.ice(r * 0.42, a * 2);
      ctx.restore();
    }
    ctx.globalCompositeOperation = 'lighter';
    const beat = at.calm ? 1 : 1 + 0.08 * Math.sin(at.time * 2.1);
    light(at, '#d9b8ff', 0, 0, r * 1.5 * beat, r * 1.5 * beat, 0.95);
    light(at, '#ffffff', 0, 0, r * 0.55, r * 0.55, 0.9);
  } else {
    if (!at.ice(r, 0.6)) {
      const ice = ctx.createRadialGradient(-Math.cos(Math.atan2(e.y, e.x)) * r * 0.5, -Math.sin(Math.atan2(e.y, e.x)) * r * 0.5, r * 0.1, 0, 0, r);
      ice.addColorStop(0, '#bfe6f5');
      ice.addColorStop(0.5, '#5a8ba4');
      ice.addColorStop(1, '#1d3646');
      ctx.fillStyle = ice;
      ctx.beginPath();
      for (let i = 0; i < 11; i++) {
        const far = r * (0.9 + 0.1 * Math.sin(i * 4.7));
        ctx.lineTo(Math.cos((i * Math.PI) / 5.5) * far, Math.sin((i * Math.PI) / 5.5) * far);
      }
      ctx.fill();
    }
    // Cracks, from the edge inwards, as many as the work that is done.
    ctx.globalCompositeOperation = 'lighter';
    ctx.lineJoin = 'round';
    const cracks = Math.ceil(e.done * 9);
    for (let i = 0; i < cracks; i++) {
      const a = i * 2.4 + 0.5;
      const deep = Math.min(1, e.done * 9 - i);
      ctx.beginPath();
      for (let s = 0; s <= 5; s++) {
        const d = r * (0.84 - 0.66 * deep * (s / 5));
        const turn = a + Math.sin(i * 7 + s * 2.6) * 0.17;
        if (s) ctx.lineTo(Math.cos(turn) * d, Math.sin(turn) * d);
        else ctx.moveTo(Math.cos(turn) * d, Math.sin(turn) * d);
      }
      ctx.strokeStyle = '#a06be0';
      ctx.globalAlpha = 0.45;
      ctx.lineWidth = 8;
      ctx.stroke();
      ctx.strokeStyle = '#f1e2ff';
      ctx.globalAlpha = 0.95;
      ctx.lineWidth = 2;
      ctx.stroke();
    }
    light(at, '#c79bff', 0, 0, r * 0.9, r * 0.9, e.done * 0.7);
  }
  ctx.restore();
  at.name(e.x, e.y + r + 14 / Math.min(1, at.zoom), `Comet ${e.name}, ${open ? 'open' : `${Math.floor(e.done * 100)}% cracked`}`, SKY_COLORS.comet);
}

/** How large the star here is drawn against its usual size, and its colour. */
export function starLook(snap: SimStateSnapshot, star: StarSystemDef, calm: boolean, time: number): { size: number; color: string } {
  const e = skyHere(snap);
  if (e?.phase === 'swell') {
    const near = 1 - Math.min(1, e.nextSec / (SKY.nova.swellDays * 86400));
    const beat = calm ? 0 : Math.sin(time * (1.1 + near * 1.6)) * 0.035;
    return { size: 1.35 + near * 0.35 + beat, color: '#ff5a36' };
  }
  // A star that burst and left a nebula is a small white one.
  const burst = snap.sky?.changes.some((c) => c.kind === 'nebula' && c.systemId === star.id);
  return burst ? { size: 0.45, color: '#dfeaff' } : { size: 1, color: star.starColor };
}

/** The camp of who fled, and the rings for the probes. */
export function drawNova(at: SkyPainter, snap: SimStateSnapshot, e: SkyEvent): void {
  if (e.phase !== 'swell') return;
  const { ctx, zoom } = at;
  const scale = systemScale(snap.activeSystem.star);
  const wanted = SKY.nova.rings.findIndex((_, i) => !e.probes.includes(i));
  ctx.save();
  SKY.nova.rings.forEach((ring, i) => {
    const [from, to] = [ring.from * scale, ring.to * scale];
    const done = e.probes.includes(i);
    ctx.globalAlpha = 1;
    ctx.fillStyle = done ? 'rgba(91, 189, 134, 0.05)' : i === wanted ? 'rgba(255, 200, 130, 0.09)' : 'rgba(255, 200, 130, 0.025)';
    ctx.beginPath();
    ctx.arc(0, 0, to, 0, Math.PI * 2);
    ctx.arc(0, 0, from, 0, Math.PI * 2, true);
    ctx.fill();
    ctx.strokeStyle = done ? 'rgba(91, 189, 134, 0.5)' : `rgba(255, 200, 130, ${i === wanted ? 0.6 : 0.2})`;
    ctx.lineWidth = 1.4 / zoom;
    ctx.setLineDash([9 / zoom, 7 / zoom]);
    for (const r of [from, to]) {
      ctx.beginPath();
      ctx.arc(0, 0, r, 0, Math.PI * 2);
      ctx.stroke();
    }
    ctx.setLineDash([]);
    if (done) {
      const a = 0.9 + i * 2 + (at.calm ? 0 : at.time * 0.03);
      const mid = (from + to) / 2;
      ctx.globalCompositeOperation = 'lighter';
      light(at, '#5bffb0', Math.cos(a) * mid, Math.sin(a) * mid, 16, 16, 0.9);
      ctx.globalCompositeOperation = 'source-over';
    }
  });
  ctx.globalAlpha = 1;
  const { x, y } = snap.player;
  if (e.probing > 0) {
    ctx.strokeStyle = '#5bffb0';
    ctx.lineWidth = 3 / zoom;
    ctx.beginPath();
    ctx.arc(x, y, 34, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * (1 - e.probing / SKY.nova.probeSec));
    ctx.stroke();
  }

  // The camp: three domes on a raft with lights, which go dark once it is empty.
  const lit = e.people > 0;
  ctx.translate(e.x, e.y);
  ctx.fillStyle = '#1c2935';
  ctx.strokeStyle = lit ? '#f2cc8f' : '#58697d';
  ctx.lineWidth = 2;
  ctx.beginPath();
  ctx.roundRect(-46, 6, 92, 16, 6);
  ctx.fill();
  ctx.stroke();
  for (const [dx, r] of [[-27, 14], [0, 20], [28, 13]]) {
    ctx.fillStyle = lit ? '#33475a' : '#1c2733';
    ctx.beginPath();
    ctx.arc(dx, 7, r, Math.PI, 0);
    ctx.closePath();
    ctx.fill();
    ctx.stroke();
  }
  if (lit) {
    ctx.globalCompositeOperation = 'lighter';
    for (const [dx, i] of [[-27, 0], [0, 1], [28, 2]]) light(at, '#ffcf87', dx, 1, 20, 20, at.calm ? 0.8 : 0.7 + 0.2 * Math.sin(at.time * 1.7 + i));
  }
  ctx.restore();
  at.name(e.x, e.y + 34 + 12 / Math.min(1, zoom), lit ? `Camp, ${e.people} people` : 'Camp, empty', '#f2cc8f');
}

/** The burst star, as a second light in the sky of the systems around it. In pixels of the screen. */
export function drawSecondLight(at: SkyPainter, snap: SimStateSnapshot, width: number, height: number): void {
  const e = skyEvent(snap);
  const here = snap.activeSystem.star;
  const from = e ? starById(snap.knownStars, e.systemId) : undefined;
  const strength = e ? skyLight(snap, here, from) : 0;
  if (!from || strength <= 0) return;
  const a = Math.atan2(from.y - here.y, from.x - here.x);
  const x = width * (0.5 + 0.36 * Math.cos(a));
  const y = height * (0.44 + 0.3 * Math.sin(a));
  const r = 26 + 44 * strength;
  const { ctx } = at;
  ctx.save();
  ctx.globalCompositeOperation = 'lighter';
  light(at, '#ffd9b0', x, y, r * 2.4, r * 2.4, 0.45 * strength);
  light(at, '#ffffff', x, y, r, r, 0.95);
  light(at, '#ffffff', x, y, r * 2.6, r * 0.09, 0.8);
  light(at, '#ffffff', x, y, r * 0.09, r * 2.6, 0.8);
  ctx.restore();
}

export interface MapPainter {
  ctx: CanvasRenderingContext2D;
  glow: (color: string) => HTMLCanvasElement;
  name: (x: number, y: number, text: string, color: string, rank: number, otherY?: number) => void;
  inView: (x: number, y: number) => boolean;
  zoom: number;
  time: number;
  calm: boolean;
}

/** A small star of ice beside a system with a field of it. */
function iceMark(ctx: CanvasRenderingContext2D, x: number, y: number, size: number): void {
  ctx.beginPath();
  for (let i = 0; i < 3; i++) {
    const a = (i * Math.PI) / 3 + Math.PI / 6;
    ctx.moveTo(x - Math.cos(a) * size, y - Math.sin(a) * size);
    ctx.lineTo(x + Math.cos(a) * size, y + Math.sin(a) * size);
  }
  ctx.stroke();
}

export function drawSkyOnMap(at: MapPainter, snap: SimStateSnapshot): void {
  const { ctx, zoom } = at;
  const star = (id: string) => starById(snap.knownStars, id);
  ctx.save();
  ctx.strokeStyle = SKY_COLORS.comet;
  ctx.lineWidth = 1.5 / zoom;
  for (const c of snap.sky?.changes ?? []) {
    const s = c.kind === 'ice' && star(c.systemId);
    if (s && at.inView(s.x, s.y) && iceField(snap, s.id) === c) iceMark(ctx, s.x - 11 / zoom, s.y + 9 / zoom, 4.5 / zoom);
  }
  const e = skyEvent(snap);
  const now = e && star(e.systemId);
  if (!e || !now) return ctx.restore();
  const color = SKY_COLORS[e.kind];
  const ends = Math.min(e.nextSec, e.endsSec);
  const left = ends >= 7200 ? (ends >= 172800 ? `${Math.floor(ends / 86400)} days` : `${Math.floor(ends / 3600)} hours`) : `${Math.ceil(ends / 60)} min`;
  if (e.kind === 'comet') {
    const stops = (e.path ?? []).map(star);
    for (let i = 1; i < stops.length; i++) {
      const [a, b] = [stops[i - 1], stops[i]];
      if (!a || !b || (e.phase === 'heart' && i > e.stop)) continue;
      const past = i <= e.stop;
      ctx.globalAlpha = past ? 0.28 : 0.8;
      ctx.setLineDash(past ? [] : [7 / zoom, 6 / zoom]);
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.lineTo(b.x, b.y);
      ctx.stroke();
      if (!past) {
        ctx.setLineDash([]);
        ctx.beginPath();
        ctx.arc(b.x, b.y, 9 / zoom, 0, Math.PI * 2);
        ctx.stroke();
      }
    }
    ctx.setLineDash([]);
    ctx.translate(now.x, now.y);
    ctx.globalCompositeOperation = 'lighter';
    const before = stops[e.stop - 1];
    const back = before ? Math.atan2(before.y - now.y, before.x - now.x) : -0.7;
    ctx.rotate(back);
    ctx.globalAlpha = 0.9;
    const grad = ctx.createLinearGradient(0, 0, 58 / zoom, 0);
    grad.addColorStop(0, 'rgba(168, 230, 255, 0.95)');
    grad.addColorStop(1, 'rgba(168, 230, 255, 0)');
    ctx.fillStyle = grad;
    ctx.beginPath();
    ctx.moveTo(0, -5 / zoom);
    ctx.lineTo(58 / zoom, -13 / zoom);
    ctx.lineTo(58 / zoom, 13 / zoom);
    ctx.lineTo(0, 5 / zoom);
    ctx.fill();
    const r = 19 / zoom;
    ctx.globalAlpha = 1;
    ctx.drawImage(at.glow(color), -r, -r, r * 2, r * 2);
    ctx.restore();
    at.name(now.x, now.y - 26 / zoom, `Comet ${e.name}, ${left}`, color, LABEL_RANK.marked + 1, now.y + 30 / zoom);
    return;
  }
  const burst = e.phase === 'light';
  if (!burst) { // how far the burst reaches
    ctx.strokeStyle = 'rgba(255, 120, 80, 0.75)';
    ctx.fillStyle = 'rgba(255, 110, 70, 0.07)';
    ctx.setLineDash([6 / zoom, 5 / zoom]);
    ctx.beginPath();
    ctx.arc(now.x, now.y, SKY.nova.blast.reachLY, 0, Math.PI * 2);
    ctx.fill();
    ctx.stroke();
    ctx.setLineDash([]);
  }
  ctx.globalCompositeOperation = 'lighter';
  const beat = at.calm ? 0.5 : 0.5 + 0.5 * Math.sin(at.time * 2);
  const r = (burst ? 74 : 24 + 8 * beat) / zoom;
  ctx.globalAlpha = burst ? 1 : 0.85;
  ctx.drawImage(at.glow(burst ? '#ffe2bd' : color), now.x - r, now.y - r, r * 2, r * 2);
  if (!burst) {
    ctx.strokeStyle = color;
    ctx.globalAlpha = 1 - beat * 0.7;
    ctx.beginPath();
    ctx.arc(now.x, now.y, (13 + 9 * beat) / zoom, 0, Math.PI * 2);
    ctx.stroke();
  }
  ctx.restore();
  at.name(now.x, now.y - 30 / zoom, burst ? `Supernova ${now.name}` : `${now.name} bursts in ${left}`, color, LABEL_RANK.marked + 1, now.y + 34 / zoom);
}
