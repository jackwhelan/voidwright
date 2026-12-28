import { RESOURCES } from '../sim-core/catalog';
import type { VoidwrightSim } from '../sim-core/simulation';
import type { HullId, SimStateSnapshot, StarSystemDef } from '../sim-core/types';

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

export class TacticalRenderer {
  private canvas: HTMLCanvasElement;
  private ctx: CanvasRenderingContext2D;
  private bgStars: BgStar[] = [];
  private width = 1280;
  private height = 720;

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
  }

  resize(): void {
    const rect = this.canvas.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    this.width = Math.max(320, rect.width);
    this.height = Math.max(240, rect.height);
    this.canvas.width = Math.floor(this.width * dpr);
    this.canvas.height = Math.floor(this.height * dpr);
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }

  getSize(): { width: number; height: number } {
    return { width: this.width, height: this.height };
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

  render(
    sim: VoidwrightSim,
    snap: SimStateSnapshot,
    mode: ViewMode,
    cam: CameraState,
    selectedStarId: string | null,
    hoveredStarId: string | null,
  ): void {
    const ctx = this.ctx;
    ctx.clearRect(0, 0, this.width, this.height);

    // Deep obsidian void backdrop
    ctx.fillStyle = '#080c12';
    ctx.fillRect(0, 0, this.width, this.height);

    // Subtle parallax background stars
    const px = mode === 'system' ? cam.sysX * 0.03 : cam.mapX * 1.4;
    const py = mode === 'system' ? cam.sysY * 0.03 : cam.mapY * 1.4;
    for (const star of this.bgStars) {
      const x = ((star.x * this.width - px) % this.width + this.width) % this.width;
      const y = ((star.y * this.height - py) % this.height + this.height) % this.height;
      ctx.fillStyle = `rgba(210, 226, 242, ${star.alpha})`;
      ctx.fillRect(x, y, star.size, star.size);
    }

    if (mode === 'system') {
      this.renderSystemView(snap, cam);
    } else {
      this.renderArchipelagoView(sim, snap, cam, selectedStarId, hoveredStarId);
    }
  }

  private renderSystemView(snap: SimStateSnapshot, cam: CameraState): void {
    const ctx = this.ctx;
    const sys = snap.activeSystem;
    const p = snap.player;

    ctx.save();
    ctx.translate(this.width * 0.5, this.height * 0.5);
    ctx.scale(cam.sysZoom, cam.sysZoom);
    ctx.translate(-cam.sysX, -cam.sysY);

    // Subtle hazard tint across outer frontier space
    if (sys.star.hazardLevel > 0) {
      const grad = ctx.createRadialGradient(0, 0, 80, 0, 0, 1100);
      if (sys.star.hazardLevel === 1) {
        grad.addColorStop(0, 'rgba(229, 164, 69, 0.08)');
        grad.addColorStop(1, 'rgba(229, 164, 69, 0)');
      } else {
        grad.addColorStop(0, 'rgba(224, 90, 79, 0.11)');
        grad.addColorStop(1, 'rgba(224, 90, 79, 0)');
      }
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.arc(0, 0, 1100, 0, Math.PI * 2);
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
    const starGlow = ctx.createRadialGradient(0, 0, sys.star.starRadius * 0.4, 0, 0, sys.star.starRadius * 4.5);
    starGlow.addColorStop(0, sys.star.starColor);
    starGlow.addColorStop(0.28, 'rgba(244, 213, 141, 0.28)');
    starGlow.addColorStop(1, 'rgba(244, 213, 141, 0)');
    ctx.fillStyle = starGlow;
    ctx.beginPath();
    ctx.arc(0, 0, sys.star.starRadius * 4.5, 0, Math.PI * 2);
    ctx.fill();

    ctx.fillStyle = sys.star.starColor;
    ctx.beginPath();
    ctx.arc(0, 0, sys.star.starRadius, 0, Math.PI * 2);
    ctx.fill();

    // Planets
    for (const pl of sys.planets) {
      const x = Math.cos(pl.orbitAngle) * pl.orbitRadius;
      const y = Math.sin(pl.orbitAngle) * pl.orbitRadius;
      ctx.fillStyle = pl.color;
      ctx.beginPath();
      ctx.arc(x, y, pl.radius, 0, Math.PI * 2);
      ctx.fill();

      if (pl.ringed) {
        ctx.strokeStyle = 'rgba(218, 205, 180, 0.38)';
        ctx.lineWidth = 2 / cam.sysZoom;
        ctx.beginPath();
        ctx.ellipse(x, y, pl.radius * 1.75, pl.radius * 0.55, 0.4, 0, Math.PI * 2);
        ctx.stroke();
      }
      this.drawLabel(x, y + pl.radius + 14 / cam.sysZoom, pl.name, 'rgba(155, 174, 196, 0.55)', cam.sysZoom);
    }

    // Stations (Cradle Exchange)
    for (const st of sys.stations) {
      const selected = p.selectedTargetId === st.id;
      // Docking ring perimeter
      ctx.save();
      ctx.setLineDash([5 / cam.sysZoom, 5 / cam.sysZoom]);
      ctx.strokeStyle = selected ? 'rgba(76, 201, 192, 0.55)' : 'rgba(76, 201, 192, 0.24)';
      ctx.lineWidth = 1.2 / cam.sysZoom;
      ctx.beginPath();
      ctx.arc(st.x, st.y, st.dockRadius, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();

      // Octagonal tactical station core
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

      if (selected) this.drawSelectionBrackets(st.x, st.y, 34, '#4cc9c0', cam.sysZoom);
      this.drawLabel(st.x, st.y - 34 / cam.sysZoom, st.name.toUpperCase(), '#4cc9c0', cam.sysZoom);
    }

    // Asteroids
    for (const ast of sys.asteroids) {
      const res = RESOURCES[ast.resourceId];
      const selected = p.selectedTargetId === ast.id;
      ctx.save();
      ctx.translate(ast.x, ast.y);
      ctx.fillStyle = '#18212b';
      ctx.strokeStyle = res.color;
      ctx.lineWidth = (selected ? 2.2 : 1.4) / cam.sysZoom;
      this.drawAsteroidPolygon(ast.radius, ast.id);
      ctx.fill();
      ctx.stroke();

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
      this.drawLabel(
        ast.x,
        ast.y + ast.radius + 15 / cam.sysZoom,
        `${res.shortName} · ${ast.amount}`,
        selected ? '#e6edf3' : 'rgba(180, 198, 218, 0.72)',
        cam.sysZoom,
      );
    }

    // Derelict Megastructures
    for (const der of sys.derelicts) {
      const selected = p.selectedTargetId === der.id;
      ctx.save();
      ctx.translate(der.x, der.y);
      ctx.strokeStyle = der.salvaged ? '#58697d' : '#f2cc8f';
      ctx.fillStyle = der.salvaged ? '#121820' : '#262119';
      ctx.lineWidth = 2 / cam.sysZoom;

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

      if (!der.salvaged && der.salvageProgress > 0) {
        ctx.strokeStyle = '#f2cc8f';
        ctx.lineWidth = 3 / cam.sysZoom;
        ctx.beginPath();
        ctx.arc(0, 0, der.radius + 8, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * der.salvageProgress);
        ctx.stroke();
      }
      ctx.restore();

      if (selected) this.drawSelectionBrackets(der.x, der.y, 34, '#f2cc8f', cam.sysZoom);
      this.drawLabel(
        der.x,
        der.y - 30 / cam.sysZoom,
        der.salvaged ? `${der.name} (EMPTY)` : der.name.toUpperCase(),
        der.salvaged ? '#64768c' : '#f2cc8f',
        cam.sysZoom,
      );
    }

    // Wrecks (drone & persistent player wrecks)
    for (const wr of sys.wrecks) {
      const selected = p.selectedTargetId === wr.id;
      const col = wr.origin === 'player' ? '#4cc9c0' : '#e5a445';
      ctx.save();
      ctx.translate(wr.x, wr.y);
      ctx.rotate(Math.PI / 4);
      ctx.strokeStyle = col;
      ctx.fillStyle = 'rgba(22, 30, 40, 0.9)';
      ctx.lineWidth = 1.6 / cam.sysZoom;
      ctx.strokeRect(-8, -8, 16, 16);
      ctx.fillRect(-8, -8, 16, 16);
      ctx.restore();

      if (selected) this.drawSelectionBrackets(wr.x, wr.y, 18, col, cam.sysZoom);
      this.drawLabel(wr.x, wr.y + 18 / cam.sysZoom, wr.name, col, cam.sysZoom);
    }

    // Rogue Drones
    for (const dr of sys.drones) {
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

      ctx.save();
      ctx.translate(dr.x, dr.y);
      ctx.rotate(dr.angle);
      const scale = dr.variant === 'sentinel' ? 1.45 : 1.0;
      ctx.scale(scale, scale);
      ctx.fillStyle = '#2c1417';
      ctx.strokeStyle = '#e05a4f';
      ctx.lineWidth = 1.8 / (cam.sysZoom * scale);
      ctx.beginPath();
      ctx.moveTo(14, 0);
      ctx.lineTo(-9, -10);
      ctx.lineTo(-5, 0);
      ctx.lineTo(-9, 10);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.restore();

      // Drone mini HP/Shield bar
      const bw = 28;
      const bx = dr.x - bw / 2;
      const by = dr.y - 24;
      ctx.fillStyle = 'rgba(0,0,0,0.6)';
      ctx.fillRect(bx, by, bw, 5);
      ctx.fillStyle = '#4cc9c0';
      ctx.fillRect(bx, by, bw * (dr.shield / dr.maxShield), 2);
      ctx.fillStyle = '#e05a4f';
      ctx.fillRect(bx, by + 3, bw * (dr.hull / dr.maxHull), 2);

      if (selected) this.drawSelectionBrackets(dr.x, dr.y, 24, '#e05a4f', cam.sysZoom);
      this.drawLabel(dr.x, dr.y + 22 / cam.sysZoom, dr.name, '#e05a4f', cam.sysZoom);
    }

    // Active Mining & Salvage Beams
    for (const beam of sys.beams) {
      ctx.save();
      ctx.strokeStyle = beam.color;
      ctx.lineWidth = (beam.kind === 'mining' ? 2.4 : 2.8) / cam.sysZoom;
      ctx.globalAlpha = 0.85;
      ctx.beginPath();
      ctx.moveTo(beam.x1, beam.y1);
      ctx.lineTo(beam.x2, beam.y2);
      ctx.stroke();

      // Impact glow pulse
      const pulseR = 6 + Math.sin(snap.simTime * 18) * 2.5;
      ctx.fillStyle = beam.color;
      ctx.globalAlpha = 0.45;
      ctx.beginPath();
      ctx.arc(beam.x2, beam.y2, pulseR, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }

    // Projectiles
    for (const proj of sys.projectiles) {
      ctx.strokeStyle = proj.color;
      ctx.lineWidth = 2.4 / cam.sysZoom;
      ctx.beginPath();
      ctx.moveTo(proj.x, proj.y);
      ctx.lineTo(proj.x - proj.vx * 0.025, proj.y - proj.vy * 0.025);
      ctx.stroke();
    }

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
      this.drawOrderOverlay(snap, cam.sysZoom);
      this.drawPlayerShip(p.x, p.y, p.angle, p.hullId, Math.hypot(p.vx, p.vy), p.shield / snap.stats.maxShield, cam.sysZoom);
    }

    ctx.restore();
  }

  private renderArchipelagoView(
    sim: VoidwrightSim,
    snap: SimStateSnapshot,
    cam: CameraState,
    selectedStarId: string | null,
    hoveredStarId: string | null,
  ): void {
    const ctx = this.ctx;
    const currentStar = snap.activeSystem.star;

    ctx.save();
    ctx.translate(this.width * 0.5, this.height * 0.5);
    ctx.scale(cam.mapZoom, cam.mapZoom);
    ctx.translate(-cam.mapX, -cam.mapY);

    // Concentric subtle Void Distance Reference Rings (10.5, 28, 46 LY from Cradle Core)
    ctx.lineWidth = 1 / cam.mapZoom;
    const refRings = [
      { r: 10.5, label: '', angle: 0, col: 'rgba(91, 189, 134, 0.22)', textCol: 'rgba(91, 189, 134, 0.62)' },
      { r: 28, label: 'FIRST VOID GULF (28 LY)', angle: -Math.PI * 0.24, col: 'rgba(229, 164, 69, 0.18)', textCol: 'rgba(229, 164, 69, 0.56)' },
      { r: 46, label: 'DEEP VOID RIM (46 LY)', angle: -Math.PI * 0.24, col: 'rgba(224, 90, 79, 0.16)', textCol: 'rgba(224, 90, 79, 0.52)' },
    ];
    for (const ring of refRings) {
      ctx.strokeStyle = ring.col;
      ctx.beginPath();
      ctx.arc(0, 0, ring.r, 0, Math.PI * 2);
      ctx.stroke();
      if (ring.label) {
        const lx = Math.cos(ring.angle) * (ring.r + 3.4);
        const ly = Math.sin(ring.angle) * (ring.r + 2.2);
        this.drawLabel(lx, ly, ring.label, ring.textCol, cam.mapZoom);
      }
    }

    // Current Ship's Scanner Range (dashed amber) and Jump Drive Range (solid teal)
    ctx.save();
    ctx.setLineDash([4 / cam.mapZoom, 4 / cam.mapZoom]);
    ctx.strokeStyle = 'rgba(229, 164, 69, 0.42)';
    ctx.lineWidth = 1.3 / cam.mapZoom;
    ctx.beginPath();
    ctx.arc(currentStar.x, currentStar.y, snap.stats.scanRangeLY, 0, Math.PI * 2);
    ctx.stroke();
    ctx.restore();

    ctx.strokeStyle = 'rgba(76, 201, 192, 0.55)';
    ctx.fillStyle = 'rgba(76, 201, 192, 0.04)';
    ctx.lineWidth = 1.6 / cam.mapZoom;
    ctx.beginPath();
    ctx.arc(currentStar.x, currentStar.y, snap.stats.jumpRangeLY, 0, Math.PI * 2);
    ctx.fill();
    ctx.stroke();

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
    const starMap = new Map(snap.knownStars.map((s) => [s.id, s]));
    const clusterCenterMap = new Map(snap.clusters.map((c) => [c.id, c]));
    for (const cl of snap.clusters) {
      const anyCharted = cl.starIds.some((id) => snap.chartedSystemIds.has(id));
      const haloRadius = cl.id === 'cluster-core' ? 10.2 : 8.2;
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

      const label = anyCharted
        ? `${cl.name.toUpperCase()}${cl.hazardLevel > 0 ? ` · H${cl.hazardLevel}` : ''}`
        : `UNCHARTED · ${cl.distanceLY.toFixed(0)} LY`;
      this.drawLabel(
        cl.centerX,
        cl.centerY - haloRadius - 1.8,
        label,
        anyCharted ? 'rgba(218, 230, 242, 0.78)' : 'rgba(138, 160, 184, 0.56)',
        cam.mapZoom,
      );
    }

    // Intra-cluster links between charted stars
    ctx.strokeStyle = 'rgba(148, 175, 204, 0.24)';
    ctx.lineWidth = 1.2 / cam.mapZoom;
    for (const star of snap.knownStars) {
      if (!snap.chartedSystemIds.has(star.id)) continue;
      for (const nId of star.neighbors) {
        if (nId < star.id || !snap.chartedSystemIds.has(nId)) continue;
        const n = starMap.get(nId);
        if (!n) continue;
        ctx.beginPath();
        ctx.moveTo(star.x, star.y);
        ctx.lineTo(n.x, n.y);
        ctx.stroke();
      }
    }

    // Draw Stars (Charted vs Uncharted Faint Signatures)
    for (const star of snap.knownStars) {
      const charted = snap.chartedSystemIds.has(star.id);
      const isCurrent = star.id === currentStar.id;
      const isSelected = star.id === selectedStarId;
      const isHovered = star.id === hoveredStarId;

      if (!charted) {
        if (star.distanceLY > 58) continue;
        ctx.fillStyle = 'rgba(124, 146, 172, 0.38)';
        ctx.beginPath();
        ctx.arc(star.x, star.y, 2.8 / cam.mapZoom, 0, Math.PI * 2);
        ctx.fill();
        continue;
      }

      const r = (isCurrent ? 6.5 : star.hasCoreStation ? 5.6 : 4.5) / cam.mapZoom;
      ctx.fillStyle = star.starColor;
      ctx.beginPath();
      ctx.arc(star.x, star.y, r, 0, Math.PI * 2);
      ctx.fill();

      if (star.hasCoreStation) {
        ctx.strokeStyle = '#4cc9c0';
        ctx.lineWidth = 1.4 / cam.mapZoom;
        ctx.beginPath();
        ctx.arc(star.x, star.y, r + 3.5 / cam.mapZoom, 0, Math.PI * 2);
        ctx.stroke();
      }

      if (isCurrent) {
        ctx.strokeStyle = '#4cc9c0';
        ctx.lineWidth = 2 / cam.mapZoom;
        ctx.beginPath();
        ctx.arc(star.x, star.y, r + 6.5 / cam.mapZoom, 0, Math.PI * 2);
        ctx.stroke();
      }

      if (isSelected || isHovered) {
        this.drawSelectionBrackets(star.x, star.y, 12 / cam.mapZoom, isSelected ? '#e5a445' : '#4cc9c0', cam.mapZoom);
      }

      // 2D radial outward label placement keeps every star label clear of cluster center & neighbors
      const cl = clusterCenterMap.get(star.clusterId);
      const relX = cl ? star.x - cl.centerX : 0;
      const relY = cl ? star.y - cl.centerY : 0;
      const relDist = Math.hypot(relX, relY);
      let labelX = star.x;
      let labelY = star.y + 15 / cam.mapZoom;
      if (!star.hasCoreStation && relDist > 1.5) {
        labelX = star.x + (relX / relDist) * (22 / cam.mapZoom);
        labelY = star.y + (relY / relDist) * (17 / cam.mapZoom);
      }

      this.drawLabel(
        labelX,
        labelY,
        star.name,
        isCurrent ? '#4cc9c0' : isSelected ? '#e6edf3' : 'rgba(204, 218, 234, 0.82)',
        cam.mapZoom,
      );
    }

    // Preview Jump Vector Line & Pill Tag drawn on top of stars for crisp legibility
    const previewId = hoveredStarId ?? selectedStarId;
    if (previewId && previewId !== currentStar.id) {
      const target = starMap.get(previewId);
      if (target) {
        const assess = sim.getJumpAssessment(target.id);
        const lineColor = !assess.canJump
          ? '#e05a4f'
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
        const tag = assess.canJump
          ? `${assess.distanceLY.toFixed(1)} LY · ${assess.fuelCost} FUEL${assess.hasReturnFuel ? '' : ' (1-WAY)'}`
          : `${assess.distanceLY.toFixed(1)} LY · BLOCKED`;
        this.drawPillLabel(midX, midY - 12 / cam.mapZoom, tag, lineColor, cam.mapZoom);
      }
    }

    ctx.restore();
  }

  private drawOrderOverlay(snap: SimStateSnapshot, zoom: number): void {
    const ctx = this.ctx;
    const p = snap.player;
    const order = p.order;
    if (order.type === 'IDLE') return;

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

  private drawPlayerShip(
    x: number,
    y: number,
    angle: number,
    hullId: HullId,
    speed: number,
    shieldPct: number,
    zoom: number,
  ): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(angle);

    // Thruster exhaust flame when moving
    if (speed > 18) {
      const flameLen = Math.min(20, 6 + speed * 0.06);
      ctx.fillStyle = 'rgba(76, 201, 192, 0.72)';
      ctx.beginPath();
      ctx.moveTo(-10, -3.5);
      ctx.lineTo(-10 - flameLen, 0);
      ctx.lineTo(-10, 3.5);
      ctx.closePath();
      ctx.fill();
    }

    // Hull-specific vector silhouette
    ctx.fillStyle = '#152534';
    ctx.strokeStyle = '#e6edf3';
    ctx.lineWidth = 1.8 / zoom;
    ctx.beginPath();
    if (hullId === 'vesper') {
      ctx.moveTo(16, 0);
      ctx.lineTo(-11, -9);
      ctx.lineTo(-7, 0);
      ctx.lineTo(-11, 9);
    } else if (hullId === 'kestrel') {
      ctx.moveTo(15, -5);
      ctx.lineTo(15, 5);
      ctx.lineTo(-12, 11);
      ctx.lineTo(-14, 5);
      ctx.lineTo(-14, -5);
      ctx.lineTo(-12, -11);
    } else if (hullId === 'aegis') {
      ctx.moveTo(18, 0);
      ctx.lineTo(4, -10);
      ctx.lineTo(-13, -12);
      ctx.lineTo(-9, 0);
      ctx.lineTo(-13, 12);
      ctx.lineTo(4, 10);
    } else {
      // Meridian Explorer
      ctx.moveTo(19, 0);
      ctx.lineTo(2, -15);
      ctx.lineTo(-11, -13);
      ctx.lineTo(-8, 0);
      ctx.lineTo(-11, 13);
      ctx.lineTo(2, 15);
    }
    ctx.closePath();
    ctx.fill();
    ctx.stroke();

    // Subtle cockpit / accent mark
    ctx.fillStyle = '#4cc9c0';
    ctx.beginPath();
    ctx.arc(4, 0, 2.5, 0, Math.PI * 2);
    ctx.fill();

    // Shield faint ring
    if (shieldPct > 0.02) {
      ctx.strokeStyle = `rgba(76, 201, 192, ${0.14 + shieldPct * 0.25})`;
      ctx.lineWidth = 1.2 / zoom;
      ctx.beginPath();
      ctx.arc(0, 0, 21, 0, Math.PI * 2);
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

  private drawLabel(x: number, y: number, text: string, color: string, zoom: number): void {
    const ctx = this.ctx;
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(1 / zoom, 1 / zoom);
    ctx.font = '600 10.5px "JetBrains Mono", ui-monospace, monospace';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillStyle = color;
    ctx.fillText(text, 0, 0);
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
    return (
      s.asteroids.find((a) => a.id === id) ??
      s.stations.find((x) => x.id === id) ??
      s.drones.find((x) => x.id === id) ??
      s.derelicts.find((x) => x.id === id) ??
      s.wrecks.find((x) => x.id === id) ??
      null
    );
  }

  /** Hit-tests entities in local System View. */
  hitTestSystem(wx: number, wy: number, snap: SimStateSnapshot, cam: CameraState): { id: string; kind: string } | null {
    const s = snap.activeSystem;
    const pad = 12 / cam.sysZoom;

    for (const dr of s.drones) {
      if (Math.hypot(dr.x - wx, dr.y - wy) <= 20 + pad) return { id: dr.id, kind: 'drone' };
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
    for (const ast of s.asteroids) {
      if (Math.hypot(ast.x - wx, ast.y - wy) <= ast.radius + pad) return { id: ast.id, kind: 'asteroid' };
    }
    return null;
  }

  /** Hit-tests charted stars in Archipelago View. */
  hitTestMap(mx: number, my: number, snap: SimStateSnapshot, cam: CameraState): StarSystemDef | null {
    const hitRadius = 15 / cam.mapZoom;
    let best: StarSystemDef | null = null;
    let bestDist = hitRadius;
    for (const star of snap.knownStars) {
      if (!snap.chartedSystemIds.has(star.id)) continue;
      const d = Math.hypot(star.x - mx, star.y - my);
      if (d < bestDist) {
        bestDist = d;
        best = star;
      }
    }
    return best;
  }
}
