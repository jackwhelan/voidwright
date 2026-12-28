import {
  FUEL_PRICE_PER_UNIT,
  HULL_LIST,
  HULLS,
  INSURANCE_LIST,
  INSURANCE_POLICIES,
  MODULE_LIST,
  REPAIR_PRICE_PER_HP,
  RESOURCE_LIST,
  RESOURCES,
  SLOT_LABELS,
  SLOT_ORDER,
} from '../sim-core/catalog';
import { formatEta, VoidwrightSim } from '../sim-core/simulation';
import type { ResourceId, SimStateSnapshot } from '../sim-core/types';
import { type CameraState, TacticalRenderer, type ViewMode } from './renderer';

type StationTab = 'market' | 'fitting' | 'shipyard' | 'service';

export class VoidwrightApp {
  private sim: VoidwrightSim;
  private renderer: TacticalRenderer;
  private mode: ViewMode = 'system';
  private stationTab: StationTab = 'market';
  private stationModalManuallyClosed = false;
  private wasDocked = false;
  private selectedStarId: string | null = null;
  private hoveredStarId: string | null = null;

  private cam: CameraState = {
    sysX: 280,
    sysY: -80,
    sysZoom: 0.92,
    mapX: 0,
    mapY: 0,
    mapZoom: 9.5,
  };

  private keysPressed = new Set<string>();
  private isDragging = false;
  private dragMoved = false;
  private lastPointer = { x: 0, y: 0 };
  private lastTouchTapTime = 0;
  private lastTouchPos = { x: 0, y: 0 };
  private pinchDist = 0;
  private uiAccumulator = 0;
  private lastFrameTime = performance.now();
  private lastModalKey = '';
  private lastInspectorKey = '';
  private lastContactsKey = '';
  private lastCargoKey = '';
  private lastMilestonesKey = '';
  private lastEventsKey = '';

  constructor(worldSeed = 42077) {
    this.sim = new VoidwrightSim(worldSeed);
    const canvas = document.getElementById('tactical-canvas') as HTMLCanvasElement;
    this.renderer = new TacticalRenderer(canvas);
    this.renderer.resize();

    const snap = this.sim.getSnapshot();
    this.cam.sysX = snap.player.x;
    this.cam.sysY = snap.player.y;
    this.selectedStarId = snap.currentSystemId;

    this.bindEvents(canvas);
    this.renderHud(snap, true);
    requestAnimationFrame(this.loop);
  }

  private bindEvents(canvas: HTMLCanvasElement): void {
    window.addEventListener('resize', () => this.renderer.resize());

    // View mode & topbar buttons
    document.getElementById('btn-view-system')?.addEventListener('click', () => this.setMode('system'));
    document.getElementById('btn-view-map')?.addEventListener('click', () => this.setMode('archipelago'));
    document.getElementById('btn-ping')?.addEventListener('click', () => {
      this.sim.dispatch({ type: 'SCAN_DEEP_SPACE' });
      this.renderHud(this.sim.getSnapshot(), true);
    });

    document.getElementById('btn-speed')?.addEventListener('click', () => {
      const next = this.sim.getSnapshot().timeScale >= 2 ? 1 : 2;
      this.sim.dispatch({ type: 'SET_TIME_SCALE', scale: next });
      this.renderHud(this.sim.getSnapshot(), true);
    });

    document.getElementById('btn-pause')?.addEventListener('click', () => {
      this.sim.dispatch({ type: 'TOGGLE_PAUSE' });
      this.renderHud(this.sim.getSnapshot(), true);
    });

    document.getElementById('btn-stop-ship')?.addEventListener('click', () => {
      this.sim.dispatch({ type: 'STOP' });
      this.renderHud(this.sim.getSnapshot(), true);
    });

    document.getElementById('btn-cancel-jump')?.addEventListener('click', () => {
      this.sim.dispatch({ type: 'CANCEL_JUMP' });
      this.renderHud(this.sim.getSnapshot(), true);
    });

    document.getElementById('btn-transit-map')?.addEventListener('click', () => {
      this.setMode('archipelago');
    });

    document.getElementById('btn-open-station')?.addEventListener('click', () => {
      this.stationModalManuallyClosed = false;
      this.renderStationModal(this.sim.getSnapshot(), true);
    });

    document.getElementById('btn-undock')?.addEventListener('click', () => {
      this.sim.dispatch({ type: 'UNDOCK' });
      this.stationModalManuallyClosed = false;
      this.renderHud(this.sim.getSnapshot(), true);
    });

    document.getElementById('btn-toggle-milestones')?.addEventListener('click', () => {
      const list = document.getElementById('milestones-list');
      const btn = document.getElementById('btn-toggle-milestones');
      if (!list || !btn) return;
      const hidden = list.classList.toggle('hidden');
      btn.textContent = hidden ? 'Show' : 'Hide';
    });

    document.getElementById('btn-toggle-inspector')?.addEventListener('click', () => {
      document.getElementById('inspector-panel')?.classList.toggle('mobile-open');
    });

    // Station tabs
    document.querySelectorAll<HTMLButtonElement>('.vw-tab').forEach((tabBtn) => {
      tabBtn.addEventListener('click', () => {
        const t = tabBtn.dataset.tab as StationTab | undefined;
        if (!t) return;
        this.stationTab = t;
        document.querySelectorAll('.vw-tab').forEach((b) => b.classList.toggle('active', b === tabBtn));
        this.lastModalKey = '';
        this.renderStationModal(this.sim.getSnapshot(), true);
      });
    });

    // Click backdrop to inspect space while staying docked
    document.getElementById('station-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) {
        this.stationModalManuallyClosed = true;
        document.getElementById('station-modal')?.classList.add('hidden');
      }
    });

    // Canvas Mouse & Wheel interactions
    canvas.addEventListener('contextmenu', (e) => e.preventDefault());

    canvas.addEventListener('mousedown', (e) => {
      if (e.button === 0) {
        this.isDragging = true;
        this.dragMoved = false;
        this.lastPointer = { x: e.clientX, y: e.clientY };
      } else if (e.button === 2) {
        this.handleRightClick(canvas, e);
      }
    });

    window.addEventListener('mousemove', (e) => {
      const rect = canvas.getBoundingClientRect();
      const sx = e.clientX - rect.left;
      const sy = e.clientY - rect.top;

      if (this.isDragging) {
        const dx = e.clientX - this.lastPointer.x;
        const dy = e.clientY - this.lastPointer.y;
        if (Math.hypot(dx, dy) > 3) this.dragMoved = true;
        this.lastPointer = { x: e.clientX, y: e.clientY };
        if (this.mode === 'system') {
          this.cam.sysX -= dx / this.cam.sysZoom;
          this.cam.sysY -= dy / this.cam.sysZoom;
        } else {
          this.cam.mapX -= dx / this.cam.mapZoom;
          this.cam.mapY -= dy / this.cam.mapZoom;
        }
      } else if (this.mode === 'archipelago') {
        const snap = this.sim.getSnapshot();
        const mPos = this.renderer.screenToMap(sx, sy, this.cam);
        const hit = this.renderer.hitTestMap(mPos.x, mPos.y, snap, this.cam);
        this.hoveredStarId = hit?.id ?? null;
        canvas.style.cursor = hit ? 'pointer' : 'grab';
      } else {
        canvas.style.cursor = 'crosshair';
      }
    });

    window.addEventListener('mouseup', (e) => {
      if (e.button !== 0 || !this.isDragging) return;
      this.isDragging = false;
      if (!this.dragMoved) {
        this.handleLeftClick(canvas, e);
      }
    });

    canvas.addEventListener('dblclick', (e) => {
      this.handleDoubleClick(canvas, e);
    });

    canvas.addEventListener(
      'wheel',
      (e) => {
        e.preventDefault();
        const factor = e.deltaY < 0 ? 1.14 : 0.87;
        if (this.mode === 'system') {
          const nextZoom = this.cam.sysZoom * factor;
          // Seamless zoom-out transition into Archipelago Strategic Map!
          if (nextZoom < 0.34) {
            this.setMode('archipelago');
            return;
          }
          this.cam.sysZoom = Math.min(2.2, nextZoom);
        } else {
          const nextZoom = this.cam.mapZoom * factor;
          // Seamless zoom-in transition back to Local System Tactical View!
          if (nextZoom > 26) {
            this.setMode('system');
            return;
          }
          this.cam.mapZoom = Math.max(3.8, nextZoom);
        }
      },
      { passive: false },
    );

    // Touch support for mobile browsers (tap select, double-tap order, drag pan, pinch zoom)
    canvas.addEventListener(
      'touchstart',
      (e) => {
        if (e.touches.length === 1) {
          const t = e.touches[0];
          this.isDragging = true;
          this.dragMoved = false;
          this.lastPointer = { x: t.clientX, y: t.clientY };
          this.pinchDist = 0;
        } else if (e.touches.length === 2) {
          this.isDragging = false;
          this.dragMoved = true;
          const dx = e.touches[0].clientX - e.touches[1].clientX;
          const dy = e.touches[0].clientY - e.touches[1].clientY;
          this.pinchDist = Math.hypot(dx, dy);
        }
      },
      { passive: true },
    );

    canvas.addEventListener(
      'touchmove',
      (e) => {
        e.preventDefault();
        if (e.touches.length === 1 && this.isDragging) {
          const t = e.touches[0];
          const dx = t.clientX - this.lastPointer.x;
          const dy = t.clientY - this.lastPointer.y;
          if (Math.hypot(dx, dy) > 4) this.dragMoved = true;
          this.lastPointer = { x: t.clientX, y: t.clientY };
          if (this.mode === 'system') {
            this.cam.sysX -= dx / this.cam.sysZoom;
            this.cam.sysY -= dy / this.cam.sysZoom;
          } else {
            this.cam.mapX -= dx / this.cam.mapZoom;
            this.cam.mapY -= dy / this.cam.mapZoom;
          }
        } else if (e.touches.length === 2 && this.pinchDist > 0) {
          const dx = e.touches[0].clientX - e.touches[1].clientX;
          const dy = e.touches[0].clientY - e.touches[1].clientY;
          const nextDist = Math.hypot(dx, dy);
          const factor = nextDist / this.pinchDist;
          this.pinchDist = nextDist;
          if (this.mode === 'system') {
            const nextZoom = this.cam.sysZoom * factor;
            if (nextZoom < 0.34) {
              this.setMode('archipelago');
              return;
            }
            this.cam.sysZoom = Math.min(2.2, nextZoom);
          } else {
            const nextZoom = this.cam.mapZoom * factor;
            if (nextZoom > 26) {
              this.setMode('system');
              return;
            }
            this.cam.mapZoom = Math.max(3.8, nextZoom);
          }
        }
      },
      { passive: false },
    );

    canvas.addEventListener('touchend', (e) => {
      if (e.touches.length === 0 && this.isDragging && !this.dragMoved && e.changedTouches.length > 0) {
        const t = e.changedTouches[0];
        const now = performance.now();
        const synthetic = { clientX: t.clientX, clientY: t.clientY } as MouseEvent;
        const distFromLast = Math.hypot(t.clientX - this.lastTouchPos.x, t.clientY - this.lastTouchPos.y);
        if (now - this.lastTouchTapTime < 340 && distFromLast < 32) {
          this.handleDoubleClick(canvas, synthetic);
          this.lastTouchTapTime = 0;
        } else {
          this.handleLeftClick(canvas, synthetic);
          this.lastTouchTapTime = now;
          this.lastTouchPos = { x: t.clientX, y: t.clientY };
        }
      }
      if (e.touches.length === 0) {
        this.isDragging = false;
        this.pinchDist = 0;
      }
    });

    // Keyboard controls (WASD manual override + quick tactical hotkeys)
    window.addEventListener('keydown', (e) => {
      if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return;
      const k = e.key.toLowerCase();
      if (k === 'm') {
        this.setMode(this.mode === 'system' ? 'archipelago' : 'system');
        return;
      }
      if (k === 'p') {
        this.sim.dispatch({ type: 'SCAN_DEEP_SPACE' });
        this.renderHud(this.sim.getSnapshot(), true);
        return;
      }
      if (k === 's' && !this.keysPressed.has('w') && !this.keysPressed.has('a') && !this.keysPressed.has('d')) {
        // S acts as manual thrust down; Shift+S or X stops ship cleanly
      }
      if (k === 'x') {
        this.sim.dispatch({ type: 'STOP' });
        return;
      }
      if (e.code === 'Space') {
        e.preventDefault();
        this.sim.dispatch({ type: 'TOGGLE_PAUSE' });
        this.renderHud(this.sim.getSnapshot(), true);
        return;
      }
      this.keysPressed.add(k);
      this.syncManualThrust();
    });

    window.addEventListener('keyup', (e) => {
      this.keysPressed.delete(e.key.toLowerCase());
      this.syncManualThrust();
    });
  }

  private syncManualThrust(): void {
    let x = 0;
    let y = 0;
    if (this.keysPressed.has('w') || this.keysPressed.has('arrowup')) y -= 1;
    if (this.keysPressed.has('s') || this.keysPressed.has('arrowdown')) y += 1;
    if (this.keysPressed.has('a') || this.keysPressed.has('arrowleft')) x -= 1;
    if (this.keysPressed.has('d') || this.keysPressed.has('arrowright')) x += 1;
    this.sim.dispatch({ type: 'MANUAL_THRUST', x, y });
  }

  private setMode(next: ViewMode): void {
    this.mode = next;
    const snap = this.sim.getSnapshot();
    document.getElementById('btn-view-system')?.classList.toggle('active', next === 'system');
    document.getElementById('btn-view-map')?.classList.toggle('active', next === 'archipelago');

    if (next === 'archipelago') {
      this.cam.mapX = snap.activeSystem.star.x * 0.45 + 3.5;
      this.cam.mapY = snap.activeSystem.star.y * 0.45 + 2.5;
      this.cam.mapZoom = 7.8;
      if (!this.selectedStarId) this.selectedStarId = snap.currentSystemId;
    } else {
      this.cam.sysX = snap.player.x;
      this.cam.sysY = snap.player.y;
      this.cam.sysZoom = Math.max(0.75, this.cam.sysZoom);
    }
    this.renderHud(snap, true);
  }

  private handleLeftClick(canvas: HTMLCanvasElement, e: MouseEvent): void {
    const rect = canvas.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const snap = this.sim.getSnapshot();

    if (this.mode === 'system') {
      const world = this.renderer.screenToSystem(sx, sy, this.cam);
      const hit = this.renderer.hitTestSystem(world.x, world.y, snap, this.cam);
      this.sim.dispatch({ type: 'SELECT_TARGET', targetId: hit?.id ?? null });
      this.renderHud(this.sim.getSnapshot(), true);
    } else {
      const mPos = this.renderer.screenToMap(sx, sy, this.cam);
      const hit = this.renderer.hitTestMap(mPos.x, mPos.y, snap, this.cam);
      if (hit) {
        this.selectedStarId = hit.id;
        this.renderHud(snap, true);
      }
    }
  }

  private handleRightClick(canvas: HTMLCanvasElement, e: MouseEvent): void {
    const rect = canvas.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const snap = this.sim.getSnapshot();

    if (this.mode === 'system') {
      const world = this.renderer.screenToSystem(sx, sy, this.cam);
      const hit = this.renderer.hitTestSystem(world.x, world.y, snap, this.cam);
      if (!hit) {
        this.sim.dispatch({ type: 'MOVE_TO', x: world.x, y: world.y });
      } else if (hit.kind === 'asteroid') {
        this.sim.dispatch({ type: 'MINE', targetId: hit.id });
      } else if (hit.kind === 'station') {
        this.sim.dispatch({ type: 'DOCK', targetId: hit.id });
      } else if (hit.kind === 'drone') {
        this.sim.dispatch({ type: 'ATTACK', targetId: hit.id });
      } else if (hit.kind === 'wreck' || hit.kind === 'derelict') {
        this.sim.dispatch({ type: 'SALVAGE', targetId: hit.id });
      }
      this.renderHud(this.sim.getSnapshot(), true);
    } else {
      const mPos = this.renderer.screenToMap(sx, sy, this.cam);
      const hit = this.renderer.hitTestMap(mPos.x, mPos.y, snap, this.cam);
      if (hit && hit.id !== snap.currentSystemId) {
        this.selectedStarId = hit.id;
        this.sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: hit.id });
        this.renderHud(this.sim.getSnapshot(), true);
      }
    }
  }

  private handleDoubleClick(canvas: HTMLCanvasElement, e: MouseEvent): void {
    const rect = canvas.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const snap = this.sim.getSnapshot();

    if (this.mode === 'system') {
      const world = this.renderer.screenToSystem(sx, sy, this.cam);
      const hit = this.renderer.hitTestSystem(world.x, world.y, snap, this.cam);
      if (!hit) {
        this.sim.dispatch({ type: 'MOVE_TO', x: world.x, y: world.y });
      } else if (hit.kind === 'asteroid') {
        this.sim.dispatch({ type: 'MINE', targetId: hit.id });
      } else if (hit.kind === 'station') {
        this.sim.dispatch({ type: 'DOCK', targetId: hit.id });
      } else if (hit.kind === 'drone') {
        this.sim.dispatch({ type: 'ATTACK', targetId: hit.id });
      } else if (hit.kind === 'wreck' || hit.kind === 'derelict') {
        this.sim.dispatch({ type: 'SALVAGE', targetId: hit.id });
      }
    } else {
      const mPos = this.renderer.screenToMap(sx, sy, this.cam);
      const hit = this.renderer.hitTestMap(mPos.x, mPos.y, snap, this.cam);
      if (hit && hit.id !== snap.currentSystemId) {
        this.selectedStarId = hit.id;
        this.sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: hit.id });
      }
    }
    this.renderHud(this.sim.getSnapshot(), true);
  }

  private loop = (now: number): void => {
    const dt = Math.min(0.08, (now - this.lastFrameTime) / 1000);
    this.lastFrameTime = now;

    // Step authoritative sim in crisp fixed chunks
    this.sim.step(dt);
    const snap = this.sim.getSnapshot();

    // Softly track player ship in System View unless player is actively dragging camera
    if (this.mode === 'system' && !this.isDragging) {
      this.cam.sysX += (snap.player.x - this.cam.sysX) * Math.min(1, 3.2 * dt);
      this.cam.sysY += (snap.player.y - this.cam.sysY) * Math.min(1, 3.2 * dt);
    }

    // Automatically surface Station Modal on fresh dock event
    const isDocked = Boolean(snap.player.dockedStationId);
    if (isDocked && !this.wasDocked) {
      this.stationModalManuallyClosed = false;
      this.lastModalKey = '';
    }
    this.wasDocked = isDocked;

    this.renderer.render(this.sim, snap, this.mode, this.cam, this.selectedStarId, this.hoveredStarId);

    this.uiAccumulator += dt;
    if (this.uiAccumulator >= 0.12) {
      this.uiAccumulator = 0;
      this.renderHud(snap, false);
    }

    requestAnimationFrame(this.loop);
  };

  private renderHud(snap: SimStateSnapshot, forceLists: boolean): void {
    const star = snap.activeSystem.star;
    const p = snap.player;
    const stats = snap.stats;
    const transit = p.jumpTransit;

    // Topbar
    if (transit) {
      this.setText('hud-system-name', `→ ${transit.targetSystemName}`);
      this.setText('hud-cluster-meta', `${transit.fromSystemName} → ${transit.targetClusterName}`);
    } else {
      this.setText('hud-system-name', star.name);
      this.setText('hud-cluster-meta', `${star.clusterName} · ${star.distanceLY.toFixed(1)} LY`);
    }

    const badge = document.getElementById('hud-security-badge');
    if (badge) {
      if (transit) {
        badge.textContent = transit.isGulfCrossing ? 'VOID GULF TRANSIT' : 'LIGHTSPEED';
        badge.className = transit.isGulfCrossing ? 'vw-badge badge-warn' : 'vw-badge badge-safe';
      } else if (star.security === 'CORE') {
        badge.textContent = 'CORE SAFE';
        badge.className = 'vw-badge badge-safe';
      } else if (star.security === 'FRONTIER') {
        badge.textContent = `FRONTIER · H${star.hazardLevel} ${star.hazardType}`;
        badge.className = 'vw-badge badge-warn';
      } else {
        badge.textContent = `DEEP VOID · H${star.hazardLevel} ${star.hazardType.replace('_', ' ')}`;
        badge.className = 'vw-badge badge-danger';
      }
    }

    this.setText('hud-credits', `${Math.floor(p.credits).toLocaleString()} cr`);
    this.setText('hud-cargo', `${snap.cargoUsed.toFixed(0)} / ${stats.cargoCapacity} m³`);
    this.setText('hud-fuel', `${Math.floor(p.fuel)} / ${stats.maxFuel}`);

    const speedBtn = document.getElementById('btn-speed');
    if (speedBtn) speedBtn.textContent = `${snap.timeScale}x`;
    const pauseBtn = document.getElementById('btn-pause');
    if (pauseBtn) pauseBtn.textContent = snap.paused ? 'Resume' : 'Pause';

    // Hazard banner
    const hazardBanner = document.getElementById('hazard-banner');
    if (hazardBanner) {
      if (p.hazardDamageRate > 0) {
        hazardBanner.classList.remove('hidden');
        hazardBanner.textContent = `⚠ ${star.hazardType.replace('_', ' ')} TIER ${star.hazardLevel} — SHIELD DRAIN -${p.hazardDamageRate.toFixed(0)}/s (UPGRADE SHIELD)`;
      } else {
        hazardBanner.classList.add('hidden');
      }
    }

    // Jump Spool Banner (pre-jump ignition window)
    const jumpBanner = document.getElementById('jump-banner');
    if (jumpBanner) {
      if (p.jumpSpool) {
        jumpBanner.classList.remove('hidden');
        const target = snap.knownStars.find((s) => s.id === p.jumpSpool?.targetSystemId);
        this.setText(
          'jump-banner-text',
          `Igniting Drive → ${target?.name ?? 'Target'} (${Math.max(0, p.jumpSpool.remaining).toFixed(1)}s)`,
        );
        const pct = Math.max(0, Math.min(100, (1 - p.jumpSpool.remaining / p.jumpSpool.duration) * 100));
        const fill = document.getElementById('jump-progress-fill');
        if (fill) fill.style.width = `${pct}%`;
      } else {
        jumpBanner.classList.add('hidden');
      }
    }

    // Lightspeed Transit Overlay (shown on Lightspeed screen in System mode)
    const transitOverlay = document.getElementById('transit-overlay');
    if (transitOverlay) {
      if (transit && this.mode === 'system') {
        transitOverlay.classList.remove('hidden');
        transitOverlay.classList.toggle('gulf-mode', transit.isGulfCrossing);
        const progress = Math.max(0, Math.min(1, transit.elapsed / transit.duration));
        const etaSec = Math.max(0, (transit.duration - transit.elapsed) / snap.timeScale);
        const distRemaining = Math.max(0, transit.distanceLY * (1 - progress));
        const velLY = (transit.distanceLY / transit.duration) * snap.timeScale;

        const modeEl = document.getElementById('transit-mode-label');
        if (modeEl) {
          modeEl.textContent = transit.isGulfCrossing ? 'VOID GULF CROSSING' : 'LIGHTSPEED TRANSIT';
          modeEl.className = `vw-section-label ${transit.isGulfCrossing ? 'text-amber' : 'text-teal'}`;
        }
        this.setText('transit-eta-val', `ETA ${formatEta(etaSec)}`);
        this.setText(
          'transit-route-line',
          `${transit.fromSystemName}  →  ${transit.targetSystemName} (${transit.targetClusterName})`,
        );
        this.setText('transit-dist-meta', `${distRemaining.toFixed(1)} / ${transit.distanceLY.toFixed(1)} LY left`);
        this.setText('transit-vel-meta', `${velLY.toFixed(2)} LY/s`);

        const fill = document.getElementById('transit-progress-fill');
        if (fill) {
          fill.style.width = `${(progress * 100).toFixed(1)}%`;
          fill.className = `vw-bar-fill ${transit.isGulfCrossing ? 'fill-amber' : 'fill-teal'}`;
        }
      } else {
        transitOverlay.classList.add('hidden');
      }
    }

    // Vitals Strip (including live Mining Cargo-Full ETA & Transit ETA!)
    this.setText('hud-hull-name', HULLS[p.hullId].name);
    let orderLabel = p.dockedStationId ? 'DOCKED' : p.order.type.replace('_', ' ');
    if (transit) {
      const etaSec = Math.max(0, (transit.duration - transit.elapsed) / snap.timeScale);
      orderLabel = `TRANSIT · ${formatEta(etaSec)}`;
    } else if (snap.activeMiningEstimate) {
      const est = snap.activeMiningEstimate;
      if (est.unitsToFillCargo <= 0) {
        orderLabel = 'CARGO FULL';
      } else {
        const fullStr = formatEta(est.secondsToFull / snap.timeScale);
        if (est.depletesBeforeFull) {
          const depStr = formatEta(est.secondsToDeplete / snap.timeScale);
          orderLabel = `MINE · VEIN ${depStr}`;
        } else {
          orderLabel = `MINE · FULL ${fullStr}`;
        }
      }
    }
    this.setText('hud-order-status', orderLabel);
    this.setText('hud-shield-val', `${Math.ceil(p.shield)}/${stats.maxShield}`);
    this.setText('hud-hull-val', `${Math.ceil(p.hull)}/${stats.maxHull}`);
    this.setText('hud-range-val', `${stats.jumpRangeLY.toFixed(1)} LY · H${stats.hazardRating}`);

    const shieldBar = document.getElementById('hud-shield-bar');
    if (shieldBar) shieldBar.style.width = `${(p.shield / stats.maxShield) * 100}%`;
    const hullBar = document.getElementById('hud-hull-bar');
    if (hullBar) {
      const hpPct = (p.hull / stats.maxHull) * 100;
      hullBar.style.width = `${hpPct}%`;
      hullBar.className = `vw-bar-fill ${hpPct < 35 ? 'fill-danger' : 'fill-amber'}`;
    }

    document.getElementById('btn-open-station')?.classList.toggle('hidden', !p.dockedStationId);

    // Milestones
    const mKey = snap.milestones.map((m) => (m.done ? '1' : '0')).join('');
    if (forceLists || mKey !== this.lastMilestonesKey) {
      this.lastMilestonesKey = mKey;
      const mList = document.getElementById('milestones-list');
      if (mList) {
        mList.innerHTML = snap.milestones
          .map(
            (m) =>
              `<li class="${m.done ? 'done' : ''}"><span class="vw-check">${m.done ? '✓' : ''}</span><span>${m.label}</span></li>`,
          )
          .join('');
      }
    }

    // Telemetry Feed (last 5)
    const evKey = snap.events.slice(0, 5).map((e) => e.id).join(',');
    if (forceLists || evKey !== this.lastEventsKey) {
      this.lastEventsKey = evKey;
      const tList = document.getElementById('telemetry-list');
      if (tList) {
        tList.innerHTML = snap.events
          .slice(0, 5)
          .map((ev) => `<li class="sev-${ev.severity}">${ev.message}</li>`)
          .join('');
      }
    }

    // Inspector & Contacts
    this.renderInspector(snap, forceLists);
    this.renderContactsList(snap, forceLists);
    this.renderCargoMini(snap, forceLists);

    // Station Modal
    this.renderStationModal(snap, forceLists);
  }

  private renderInspector(snap: SimStateSnapshot, force: boolean): void {
    const body = document.getElementById('inspector-target-body');
    if (!body) return;

    if (this.mode === 'archipelago') {
      const star = snap.knownStars.find((s) => s.id === this.selectedStarId) ?? snap.activeSystem.star;
      const assess = this.sim.getJumpAssessment(star.id);
      const transit = snap.player.jumpTransit;
      const etaTick = transit ? Math.ceil(transit.duration - transit.elapsed) : 0;
      const key = `map:${star.id}:${snap.currentSystemId}:${assess.canJump}:${assess.hasReturnFuel}:${Math.floor(snap.player.fuel)}:${snap.stats.jumpRangeLY}:${snap.stats.hazardRating}:${snap.timeScale}:${etaTick}`;
      if (!force && key === this.lastInspectorKey) return;
      this.lastInspectorKey = key;

      this.setText('inspector-heading', 'STAR NAVIGATION');
      this.setText('inspector-sub', star.clusterName.toUpperCase());
      const hazardSafe = snap.stats.hazardRating >= star.hazardLevel;
      const transitEtaStr =
        star.id === snap.currentSystemId ? '—' : formatEta(assess.transitDurationSec / snap.timeScale);

      body.innerHTML = `
        <div class="vw-target-title">${star.name}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">DIST FROM CORE</div>${star.distanceLY.toFixed(1)} LY</div>
          <div><div class="vw-kv-label">JUMP DIST</div>${assess.distanceLY.toFixed(1)} LY</div>
          <div><div class="vw-kv-label">HAZARD</div><span class="${hazardSafe ? 'text-success' : 'text-danger'}">H${star.hazardLevel} ${star.hazardType.replace('_', ' ')}</span></div>
          <div><div class="vw-kv-label">FUEL COST</div>${star.id === snap.currentSystemId ? '—' : `${assess.fuelCost} units`}</div>
          <div><div class="vw-kv-label">EST. TRANSIT</div><span class="text-teal">${transitEtaStr}</span></div>
          <div><div class="vw-kv-label">CROSSING</div>${assess.isGulfCrossing ? 'Void Gulf' : 'Local Link'}</div>
        </div>
        ${
          transit
            ? `<p class="vw-muted-note text-teal">Lightspeed transit active → ${transit.targetSystemName} (ETA ${formatEta((transit.duration - transit.elapsed) / snap.timeScale)}).</p>`
            : star.id === snap.currentSystemId
              ? `<p class="vw-muted-note">Current system. Run Ping [P] to chart stars within ${snap.stats.scanRangeLY.toFixed(0)} LY.</p>`
              : !assess.canJump
                ? `<p class="vw-muted-note text-danger">${assess.reason}</p>`
                : !assess.hasReturnFuel
                  ? `<p class="vw-muted-note text-amber">One-way fuel warning: bring/mine Deuterium Ice for return trip.</p>`
                  : `<p class="vw-muted-note text-success">Route clear with round-trip fuel reserve.</p>`
        }
        <div class="vw-action-row">
          ${
            transit
              ? `<button id="act-enter-sys" class="vw-btn vw-btn-accent">View Lightspeed Tunnel</button>`
              : star.id !== snap.currentSystemId
                ? `<button id="act-jump-star" class="vw-btn vw-btn-accent" ${assess.canJump ? '' : 'disabled'}>Jump (${transitEtaStr})</button>`
                : `<button id="act-enter-sys" class="vw-btn vw-btn-accent">Return to System View</button>`
          }
          <button id="act-map-ping" class="vw-btn vw-btn-ghost" ${transit ? 'disabled' : ''}>Deep-Space Ping</button>
        </div>
      `;

      body.querySelector('#act-jump-star')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: star.id });
        this.setMode('system');
      });
      body.querySelector('#act-enter-sys')?.addEventListener('click', () => this.setMode('system'));
      body.querySelector('#act-map-ping')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'SCAN_DEEP_SPACE' });
        this.renderHud(this.sim.getSnapshot(), true);
      });
      return;
    }

    // System View during active Lightspeed Transit
    if (snap.player.jumpTransit) {
      const tr = snap.player.jumpTransit;
      const etaSec = Math.max(0, (tr.duration - tr.elapsed) / snap.timeScale);
      const key = `transit:${tr.targetSystemId}:${Math.ceil(etaSec)}`;
      if (!force && key === this.lastInspectorKey) return;
      this.lastInspectorKey = key;

      this.setText('inspector-heading', 'SLIPSTREAM NAV');
      this.setText('inspector-sub', tr.isGulfCrossing ? 'VOID GULF' : 'HYPERSPACE');
      body.innerHTML = `
        <div class="vw-target-title">${tr.fromSystemName} → ${tr.targetSystemName}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">ETA ARRIVAL</div><span class="text-teal">${formatEta(etaSec)}</span></div>
          <div><div class="vw-kv-label">DISTANCE</div>${tr.distanceLY.toFixed(1)} LY</div>
          <div><div class="vw-kv-label">DESTINATION</div>${tr.targetClusterName}</div>
          <div><div class="vw-kv-label">PROGRESS</div>${Math.min(100, Math.round((tr.elapsed / tr.duration) * 100))}%</div>
        </div>
        <p class="vw-muted-note">Local flight controls locked during lightspeed transit. You can still inspect the Archipelago map or synthesize Deuterium fuel.</p>
      `;
      return;
    }

    // System View Target Inspector
    this.setText('inspector-heading', 'TARGET TELEMETRY');
    const tid = snap.player.selectedTargetId;
    const sys = snap.activeSystem;
    const p = snap.player;

    const ast = sys.asteroids.find((a) => a.id === tid);
    const st = sys.stations.find((x) => x.id === tid);
    const dr = sys.drones.find((x) => x.id === tid);
    const der = sys.derelicts.find((x) => x.id === tid);
    const wr = sys.wrecks.find((x) => x.id === tid);

    const astEst = ast ? this.sim.getMiningEstimate(ast.id) : null;
    const targetPos = ast ?? st ?? dr ?? der ?? wr;
    const distBucket = targetPos ? Math.round(Math.hypot(targetPos.x - p.x, targetPos.y - p.y) / 15) : -1;
    const stateSig = ast
      ? `ast:${ast.id}:${ast.amount}:${astEst ? Math.ceil(astEst.secondsToFull) : 0}:${snap.timeScale}`
      : st
        ? `st:${st.id}:${p.dockedStationId === st.id}`
        : dr
          ? `dr:${dr.id}:${Math.ceil(dr.shield)}:${Math.ceil(dr.hull)}`
          : der
            ? `der:${der.id}:${der.salvaged}`
            : wr
              ? `wr:${wr.id}:${Object.values(wr.cargo).join(',')}`
              : 'none';
    const key = `sys:${snap.currentSystemId}:${stateSig}:${distBucket}`;
    if (!force && key === this.lastInspectorKey) return;
    this.lastInspectorKey = key;

    if (ast) {
      const res = RESOURCES[ast.resourceId];
      const dist = Math.hypot(ast.x - p.x, ast.y - p.y);
      const fillLabel =
        !astEst || astEst.unitsToFillCargo <= 0
          ? 'Cargo Full'
          : formatEta(astEst.secondsToFull / snap.timeScale);
      const depleteLabel = astEst ? formatEta(astEst.secondsToDeplete / snap.timeScale) : '—';
      this.setText('inspector-sub', 'ASTEROID VEIN');
      body.innerHTML = `
        <div class="vw-target-title">${ast.name}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">MINERAL</div><span style="color:${res.color}">${res.name}</span></div>
          <div><div class="vw-kv-label">REMAINING</div>${ast.amount} / ${ast.maxAmount}</div>
          <div><div class="vw-kv-label">VALUE</div>${res.basePrice} cr / u</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
          <div><div class="vw-kv-label">CARGO FULL ETA</div><span class="text-teal">${fillLabel}</span></div>
          <div><div class="vw-kv-label">VEIN DEPLETES</div><span class="${astEst?.depletesBeforeFull ? 'text-amber' : ''}">${depleteLabel}</span></div>
        </div>
        <div class="vw-action-row">
          <button id="act-mine" class="vw-btn vw-btn-amber">Mine Vein</button>
          <button id="act-orbit" class="vw-btn vw-btn-ghost">Orbit</button>
        </div>
      `;
      body.querySelector('#act-mine')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'MINE', targetId: ast.id });
        document.getElementById('inspector-panel')?.classList.remove('mobile-open');
      });
      body.querySelector('#act-orbit')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'ORBIT', targetId: ast.id, radius: Math.round(ast.radius + 36) });
        document.getElementById('inspector-panel')?.classList.remove('mobile-open');
      });
    } else if (st) {
      const dist = Math.hypot(st.x - p.x, st.y - p.y);
      this.setText('inspector-sub', 'STATION');
      body.innerHTML = `
        <div class="vw-target-title">${st.name}</div>
        <p class="vw-muted-note">${st.role}</p>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
          <div><div class="vw-kv-label">DOCK RING</div>${st.dockRadius} u</div>
        </div>
        <div class="vw-action-row">
          <button id="act-dock" class="vw-btn vw-btn-accent">${p.dockedStationId === st.id ? 'Open Station' : 'Dock at Station'}</button>
        </div>
      `;
      body.querySelector('#act-dock')?.addEventListener('click', () => {
        document.getElementById('inspector-panel')?.classList.remove('mobile-open');
        if (p.dockedStationId === st.id) {
          this.stationModalManuallyClosed = false;
          this.renderStationModal(this.sim.getSnapshot(), true);
        } else {
          this.sim.dispatch({ type: 'DOCK', targetId: st.id });
        }
      });
    } else if (dr) {
      const dist = Math.hypot(dr.x - p.x, dr.y - p.y);
      this.setText('inspector-sub', dr.variant === 'sentinel' ? 'HEAVY HOSTILE' : 'ROGUE DRONE');
      body.innerHTML = `
        <div class="vw-target-title text-danger">${dr.name}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">SHIELD</div>${Math.ceil(dr.shield)} / ${dr.maxShield}</div>
          <div><div class="vw-kv-label">HULL</div>${Math.ceil(dr.hull)} / ${dr.maxHull}</div>
          <div><div class="vw-kv-label">THREAT DPS</div>${dr.dps} DPS</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
        </div>
        <div class="vw-action-row">
          <button id="act-attack" class="vw-btn vw-btn-danger">Engage Target</button>
          <button id="act-orbit" class="vw-btn vw-btn-ghost">Orbit</button>
        </div>
      `;
      body.querySelector('#act-attack')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'ATTACK', targetId: dr.id });
        document.getElementById('inspector-panel')?.classList.remove('mobile-open');
      });
      body.querySelector('#act-orbit')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'ORBIT', targetId: dr.id, radius: 130 });
        document.getElementById('inspector-panel')?.classList.remove('mobile-open');
      });
    } else if (der) {
      const dist = Math.hypot(der.x - p.x, der.y - p.y);
      this.setText('inspector-sub', 'DERELICT HULK');
      body.innerHTML = `
        <div class="vw-target-title text-amber">${der.name}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">STATUS</div>${der.salvaged ? 'Cleared' : 'Relics Detected'}</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
        </div>
        <div class="vw-action-row">
          <button id="act-salvage" class="vw-btn vw-btn-amber" ${der.salvaged ? 'disabled' : ''}>${der.salvaged ? 'Salvaged' : 'Salvage Relics'}</button>
        </div>
      `;
      body.querySelector('#act-salvage')?.addEventListener('click', () => this.sim.dispatch({ type: 'SALVAGE', targetId: der.id }));
    } else if (wr) {
      const dist = Math.hypot(wr.x - p.x, wr.y - p.y);
      const lootDesc = Object.entries(wr.cargo)
        .filter(([, q]) => (q ?? 0) > 0)
        .map(([id, q]) => `${q} ${RESOURCES[id as ResourceId].shortName}`)
        .join(', ');
      this.setText('inspector-sub', wr.origin === 'player' ? 'YOUR WRECK' : 'SALVAGE WRECK');
      body.innerHTML = `
        <div class="vw-target-title text-amber">${wr.name}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">CONTENTS</div>${lootDesc || 'Empty'}</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
        </div>
        <div class="vw-action-row">
          <button id="act-salvage" class="vw-btn vw-btn-amber">Recover Cargo</button>
        </div>
      `;
      body.querySelector('#act-salvage')?.addEventListener('click', () => this.sim.dispatch({ type: 'SALVAGE', targetId: wr.id }));
    } else {
      this.setText('inspector-sub', 'NONE');
      body.innerHTML = `<p class="vw-muted-note">Left-click a contact to inspect, or right-click space/objects to issue direct commands.</p>`;
    }
  }

  private renderContactsList(snap: SimStateSnapshot, force: boolean): void {
    const container = document.getElementById('contacts-list');
    if (!container) return;

    if (this.mode === 'archipelago') {
      const charted = snap.knownStars
        .filter((s) => snap.chartedSystemIds.has(s.id))
        .sort((a, b) => a.distanceLY - b.distanceLY);
      const key = `map:${snap.currentSystemId}:${this.selectedStarId}:${charted.length}`;
      if (!force && key === this.lastContactsKey) return;
      this.lastContactsKey = key;

      this.setText('contacts-heading', 'CHARTED SYSTEMS');
      this.setText('contacts-count', `${charted.length}`);

      container.innerHTML = charted
        .map((star) => {
          const isCur = star.id === snap.currentSystemId;
          const isSel = star.id === this.selectedStarId;
          const dotColor = star.security === 'CORE' ? '#5bbd86' : star.security === 'FRONTIER' ? '#e5a445' : '#e05a4f';
          return `
            <button class="vw-contact-row ${isSel ? 'selected' : ''}" data-star-id="${star.id}" type="button">
              <span class="vw-contact-left">
                <span class="vw-dot" style="background:${dotColor}"></span>
                <span class="vw-contact-name">${star.name}${isCur ? ' ★' : ''}</span>
              </span>
              <span class="vw-contact-meta">${star.distanceLY.toFixed(0)} LY</span>
            </button>
          `;
        })
        .join('');

      container.querySelectorAll<HTMLButtonElement>('[data-star-id]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const id = btn.dataset.starId!;
          this.selectedStarId = id;
          const st = snap.knownStars.find((x) => x.id === id);
          if (st) {
            this.cam.mapX = st.x;
            this.cam.mapY = st.y;
          }
          this.renderHud(this.sim.getSnapshot(), true);
        });
      });
      return;
    }

    // Local system contacts
    if (snap.player.jumpTransit) {
      const key = `transit-contacts:${snap.player.jumpTransit.targetSystemId}`;
      if (!force && key === this.lastContactsKey) return;
      this.lastContactsKey = key;
      this.setText('contacts-heading', 'SYSTEM CONTACTS');
      this.setText('contacts-count', '—');
      container.innerHTML = `<p class="vw-muted-note">Local sensors offline inside lightspeed slipstream. Contacts will resolve on arrival in ${snap.player.jumpTransit.targetSystemName}.</p>`;
      return;
    }

    const sys = snap.activeSystem;
    const p = snap.player;
    const key = `sys:${sys.star.id}:${p.selectedTargetId}:${sys.stations.length}:${sys.drones.length}:${sys.derelicts.map((d) => d.salvaged).join('')}:${sys.wrecks.length}:${sys.asteroids.map((a) => `${a.id}=${a.amount}`).join(',')}`;
    if (!force && key === this.lastContactsKey) return;
    this.lastContactsKey = key;

    this.setText('contacts-heading', 'SYSTEM CONTACTS');
    const rows: Array<{ id: string; name: string; color: string; meta: string; action: 'dock' | 'mine' | 'attack' | 'salvage' }> = [];

    for (const st of sys.stations) {
      rows.push({ id: st.id, name: st.name, color: '#4cc9c0', meta: 'HUB', action: 'dock' });
    }
    for (const dr of sys.drones) {
      rows.push({ id: dr.id, name: dr.name, color: '#e05a4f', meta: dr.variant === 'sentinel' ? 'HEAVY' : 'HOSTILE', action: 'attack' });
    }
    for (const der of sys.derelicts) {
      rows.push({
        id: der.id,
        name: der.name,
        color: der.salvaged ? '#64768c' : '#f2cc8f',
        meta: der.salvaged ? 'EMPTY' : 'RELIC',
        action: 'salvage',
      });
    }
    for (const wr of sys.wrecks) {
      rows.push({ id: wr.id, name: wr.name, color: wr.origin === 'player' ? '#4cc9c0' : '#e5a445', meta: 'WRECK', action: 'salvage' });
    }
    for (const ast of sys.asteroids) {
      const res = RESOURCES[ast.resourceId];
      rows.push({ id: ast.id, name: `${res.name} (${ast.amount})`, color: res.color, meta: res.shortName, action: 'mine' });
    }

    this.setText('contacts-count', `${rows.length}`);
    container.innerHTML = rows
      .map(
        (r) => `
          <button class="vw-contact-row ${p.selectedTargetId === r.id ? 'selected' : ''}" data-cid="${r.id}" data-act="${r.action}" type="button">
            <span class="vw-contact-left">
              <span class="vw-dot" style="background:${r.color}"></span>
              <span class="vw-contact-name">${r.name}</span>
            </span>
            <span class="vw-contact-meta">${r.meta}</span>
          </button>
        `,
      )
      .join('');

    container.querySelectorAll<HTMLButtonElement>('[data-cid]').forEach((btn) => {
      btn.addEventListener('click', () => {
        this.sim.dispatch({ type: 'SELECT_TARGET', targetId: btn.dataset.cid! });
        this.renderHud(this.sim.getSnapshot(), true);
      });
      btn.addEventListener('dblclick', () => {
        const id = btn.dataset.cid!;
        const act = btn.dataset.act!;
        if (act === 'mine') this.sim.dispatch({ type: 'MINE', targetId: id });
        else if (act === 'dock') this.sim.dispatch({ type: 'DOCK', targetId: id });
        else if (act === 'attack') this.sim.dispatch({ type: 'ATTACK', targetId: id });
        else if (act === 'salvage') this.sim.dispatch({ type: 'SALVAGE', targetId: id });
        this.renderHud(this.sim.getSnapshot(), true);
      });
    });
  }

  private renderCargoMini(snap: SimStateSnapshot, force: boolean): void {
    const key = `${snap.cargoUsed}:${snap.stats.cargoCapacity}:${JSON.stringify(snap.player.cargo)}`;
    if (!force && key === this.lastCargoKey) return;
    this.lastCargoKey = key;

    this.setText('cargo-mini-stat', `${snap.cargoUsed.toFixed(0)}/${snap.stats.cargoCapacity} m³`);
    const box = document.getElementById('cargo-mini-list');
    if (!box) return;

    const entries = Object.entries(snap.player.cargo).filter(([, q]) => (q ?? 0) > 0) as Array<[ResourceId, number]>;
    if (entries.length === 0) {
      box.innerHTML = `<span class="vw-muted-note">Hold empty. Mine ore or salvage wrecks.</span>`;
      return;
    }

    box.innerHTML = entries
      .map(([id, qty]) => {
        const res = RESOURCES[id];
        const refineBtn =
          id === 'deuterium'
            ? `<button class="vw-btn vw-btn-xs vw-btn-accent" id="btn-refine-deut" type="button">+18 Fuel</button>`
            : `<span class="vw-mono-dim">${(qty * res.basePrice).toLocaleString()} cr</span>`;
        return `<div class="vw-cargo-line"><span style="color:${res.color}">${res.name} ×${qty}</span>${refineBtn}</div>`;
      })
      .join('');

    box.querySelector('#btn-refine-deut')?.addEventListener('click', () => {
      this.sim.dispatch({ type: 'REFINE_DEUTERIUM', units: 1 });
      this.renderHud(this.sim.getSnapshot(), true);
    });
  }

  private renderStationModal(snap: SimStateSnapshot, force: boolean): void {
    const modal = document.getElementById('station-modal');
    if (!modal) return;

    if (!snap.player.dockedStationId || this.stationModalManuallyClosed) {
      modal.classList.add('hidden');
      return;
    }
    modal.classList.remove('hidden');

    const modalKey = JSON.stringify({
      tab: this.stationTab,
      credits: Math.floor(snap.player.credits),
      cargo: snap.player.cargo,
      hullId: snap.player.hullId,
      ownedHulls: snap.player.ownedHulls,
      equipped: snap.player.equipped,
      ownedModules: snap.player.ownedModules,
      fuel: Math.floor(snap.player.fuel),
      hull: Math.floor(snap.player.hull),
      ins: snap.player.insuranceTier,
    });
    if (!force && modalKey === this.lastModalKey) return;
    this.lastModalKey = modalKey;

    const p = snap.player;
    const stats = snap.stats;
    this.setText('modal-credits', `${Math.floor(p.credits).toLocaleString()} cr`);

    const summary = document.getElementById('modal-ship-summary');
    if (summary) {
      summary.innerHTML = `
        <span>HULL: <strong>${HULLS[p.hullId].name}</strong></span>
        <span>JUMP: <strong class="text-teal">${stats.jumpRangeLY.toFixed(1)} LY</strong></span>
        <span>SCAN: <strong>${stats.scanRangeLY.toFixed(0)} LY</strong></span>
        <span>HAZARD: <strong class="text-amber">H${stats.hazardRating}</strong></span>
        <span>FUEL: <strong>${Math.floor(p.fuel)}/${stats.maxFuel}</strong></span>
        <span>DPS: <strong>${Math.round(stats.weaponDps)}</strong></span>
        <span>CARGO: <strong>${snap.cargoUsed.toFixed(0)}/${stats.cargoCapacity} m³</strong></span>
      `;
    }

    const content = document.getElementById('modal-tab-content');
    if (!content) return;

    if (this.stationTab === 'market') {
      const cargoEntries = RESOURCE_LIST.map((r) => ({ res: r, qty: p.cargo[r.id] ?? 0 }));
      const totalVal = cargoEntries.reduce((sum, item) => sum + item.qty * item.res.basePrice, 0);

      content.innerHTML = `
        <div class="vw-item-top">
          <p class="vw-muted-note">Core Exchange buys all minerals and salvaged Precursor Relics at guaranteed rates.</p>
          <button id="btn-sell-all" class="vw-btn vw-btn-amber" ${totalVal <= 0 ? 'disabled' : ''}>Sell All Cargo (+${totalVal.toLocaleString()} cr)</button>
        </div>
        <table class="vw-market-table">
          <thead>
            <tr><th>COMMODITY</th><th>ORIGIN TIER</th><th>IN HOLD</th><th>UNIT PRICE</th><th>ACTION</th></tr>
          </thead>
          <tbody>
            ${cargoEntries
              .map(
                ({ res, qty }) => `
              <tr>
                <td><strong style="color:${res.color}">${res.name}</strong></td>
                <td>${res.tier === 1 ? 'Core Belt' : res.tier === 2 ? 'First Gulf Frontier' : 'Deep Void / Relics'}</td>
                <td>${qty}</td>
                <td>${res.basePrice} cr</td>
                <td>
                  <button class="vw-btn vw-btn-xs vw-btn-amber" data-sell-res="${res.id}" ${qty <= 0 ? 'disabled' : ''}>
                    Sell (${(qty * res.basePrice).toLocaleString()} cr)
                  </button>
                </td>
              </tr>
            `,
              )
              .join('')}
          </tbody>
        </table>
      `;

      content.querySelector('#btn-sell-all')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'SELL_CARGO' });
        this.renderHud(this.sim.getSnapshot(), true);
      });
      content.querySelectorAll<HTMLButtonElement>('[data-sell-res]').forEach((btn) => {
        btn.addEventListener('click', () => {
          this.sim.dispatch({ type: 'SELL_CARGO', resourceId: btn.dataset.sellRes as ResourceId });
          this.renderHud(this.sim.getSnapshot(), true);
        });
      });
    } else if (this.stationTab === 'fitting') {
      content.innerHTML = SLOT_ORDER.map((slot) => {
        const mods = MODULE_LIST.filter((m) => m.slot === slot);
        return `
          <div class="vw-slot-group">
            <div class="vw-section-label">${SLOT_LABELS[slot].toUpperCase()}</div>
            <div class="vw-slot-row">
              ${mods
                .map((m) => {
                  const owned = p.ownedModules.includes(m.id);
                  const equipped = p.equipped[slot] === m.id;
                  const canAfford = p.credits >= m.cost;
                  return `
                    <div class="vw-item-card ${equipped ? 'equipped' : ''}">
                      <div>
                        <div class="vw-item-top">
                          <span class="vw-item-name">${m.name}</span>
                          <span class="vw-mono-dim">T${m.tier}</span>
                        </div>
                        <p class="vw-item-desc">${m.description}</p>
                      </div>
                      <button
                        class="vw-btn vw-btn-xs ${equipped ? 'vw-btn-ghost' : owned ? 'vw-btn-accent' : 'vw-btn-amber'}"
                        data-mod-id="${m.id}"
                        ${equipped || (!owned && !canAfford) ? 'disabled' : ''}
                      >
                        ${equipped ? 'Fitted' : owned ? 'Equip' : `Buy & Fit · ${m.cost.toLocaleString()} cr`}
                      </button>
                    </div>
                  `;
                })
                .join('')}
            </div>
          </div>
        `;
      }).join('');

      content.querySelectorAll<HTMLButtonElement>('[data-mod-id]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const id = btn.dataset.modId!;
          if (p.ownedModules.includes(id)) this.sim.dispatch({ type: 'EQUIP_MODULE', moduleId: id });
          else this.sim.dispatch({ type: 'BUY_MODULE', moduleId: id });
          this.renderHud(this.sim.getSnapshot(), true);
        });
      });
    } else if (this.stationTab === 'shipyard') {
      content.innerHTML = `
        <p class="vw-muted-note">Commission specialized chassis. Fitted modules automatically transfer onto your active hull.</p>
        <div class="vw-grid-2">
          ${HULL_LIST.map((h) => {
            const owned = p.ownedHulls.includes(h.id);
            const active = p.hullId === h.id;
            const canAfford = p.credits >= h.cost;
            return `
              <div class="vw-item-card ${active ? 'equipped' : ''}">
                <div>
                  <div class="vw-item-top">
                    <span class="vw-item-name">${h.name}</span>
                    <span class="vw-mono-dim">${h.role}</span>
                  </div>
                  <p class="vw-item-desc">${h.description}</p>
                  <div class="vw-kv-grid" style="margin-top:8px">
                    <div><div class="vw-kv-label">HULL</div>${h.maxHull} HP</div>
                    <div><div class="vw-kv-label">CARGO</div>${h.cargoCapacity} m³</div>
                    <div><div class="vw-kv-label">SPEED</div>${h.baseSpeed} u/s</div>
                    <div><div class="vw-kv-label">JUMP MULT</div>×${h.jumpRangeMult.toFixed(2)}</div>
                  </div>
                </div>
                <button
                  class="vw-btn ${active ? 'vw-btn-ghost' : owned ? 'vw-btn-accent' : 'vw-btn-amber'}"
                  data-hull-id="${h.id}"
                  ${active || (!owned && !canAfford) ? 'disabled' : ''}
                >
                  ${active ? 'Active Chassis' : owned ? 'Board Hull' : `Commission · ${h.cost.toLocaleString()} cr`}
                </button>
              </div>
            `;
          }).join('')}
        </div>
      `;

      content.querySelectorAll<HTMLButtonElement>('[data-hull-id]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const id = btn.dataset.hullId as keyof typeof HULLS;
          if (p.ownedHulls.includes(id)) this.sim.dispatch({ type: 'EQUIP_HULL', hullId: id });
          else this.sim.dispatch({ type: 'BUY_HULL', hullId: id });
          this.renderHud(this.sim.getSnapshot(), true);
        });
      });
    } else {
      // Refuel, Repair & Distance-Scaled Void Insurance
      const fuelMissing = Math.max(0, stats.maxFuel - p.fuel);
      const fuelCost = Math.ceil(fuelMissing * FUEL_PRICE_PER_UNIT);
      const hullMissing = Math.max(0, stats.maxHull - p.hull);
      const repairCost = Math.ceil(hullMissing * REPAIR_PRICE_PER_HP);

      content.innerHTML = `
        <div class="vw-grid-2">
          <div class="vw-item-card">
            <div>
              <div class="vw-item-top"><span class="vw-item-name">Station Fuel Depot</span><span class="vw-mono-dim">${Math.floor(p.fuel)} / ${stats.maxFuel}</span></div>
              <p class="vw-item-desc">Top off jump fuel tanks before attempting a Void Gulf crossing.</p>
            </div>
            <button id="btn-refuel" class="vw-btn vw-btn-accent" ${fuelMissing < 1 || p.credits < 2 ? 'disabled' : ''}>
              ${fuelMissing < 1 ? 'Tanks Full' : `Refuel All · ${fuelCost} cr`}
            </button>
          </div>

          <div class="vw-item-card">
            <div>
              <div class="vw-item-top"><span class="vw-item-name">Drydock Hull Repair</span><span class="vw-mono-dim">${Math.ceil(p.hull)} / ${stats.maxHull} HP</span></div>
              <p class="vw-item-desc">Restore hull plating damaged by Frontier radiation or drone fire.</p>
            </div>
            <button id="btn-repair" class="vw-btn vw-btn-amber" ${hullMissing < 1 || p.credits < repairCost ? 'disabled' : ''}>
              ${hullMissing < 1 ? 'Hull 100%' : `Repair Hull · ${repairCost} cr`}
            </button>
          </div>
        </div>

        <div class="vw-section-label" style="margin-top:6px">DISTANCE-SCALED VOID INSURANCE (SHIP VALUE: ${stats.totalAssetValue.toLocaleString()} cr)</div>
        <p class="vw-muted-note">Core space offers free recovery. Outside Core, hull loss is permanent unless covered by an underwriting policy — cargo always drops in a persistent salvageable wreck.</p>
        <div class="vw-grid-2">
          ${INSURANCE_LIST.map((pol) => {
            const active = p.insuranceTier === pol.id;
            const quote = this.sim.getInsuranceQuote(pol.id);
            const canAfford = p.credits >= quote;
            return `
              <div class="vw-item-card ${active ? 'equipped' : ''}">
                <div>
                  <div class="vw-item-top">
                    <span class="vw-item-name">${pol.name}</span>
                    <span class="vw-mono-dim">${pol.maxDistanceLY === Infinity ? '∞ LY' : `≤ ${pol.maxDistanceLY} LY`}</span>
                  </div>
                  <p class="vw-item-desc">${pol.description}</p>
                </div>
                <button
                  class="vw-btn vw-btn-xs ${active ? 'vw-btn-ghost' : 'vw-btn-amber'}"
                  data-ins-id="${pol.id}"
                  ${active || !canAfford ? 'disabled' : ''}
                >
                  ${active ? 'Active Coverage' : quote === 0 ? 'Select Free Core Tow' : `Bind Policy · ${quote.toLocaleString()} cr`}
                </button>
              </div>
            `;
          }).join('')}
        </div>
      `;

      content.querySelector('#btn-refuel')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'REFUEL' });
        this.renderHud(this.sim.getSnapshot(), true);
      });
      content.querySelector('#btn-repair')?.addEventListener('click', () => {
        this.sim.dispatch({ type: 'REPAIR_HULL' });
        this.renderHud(this.sim.getSnapshot(), true);
      });
      content.querySelectorAll<HTMLButtonElement>('[data-ins-id]').forEach((btn) => {
        btn.addEventListener('click', () => {
          this.sim.dispatch({ type: 'BUY_INSURANCE', tierId: btn.dataset.insId as keyof typeof INSURANCE_POLICIES });
          this.renderHud(this.sim.getSnapshot(), true);
        });
      });
    }
  }

  private setText(id: string, text: string): void {
    const el = document.getElementById(id);
    if (el && el.textContent !== text) el.textContent = text;
  }
}
