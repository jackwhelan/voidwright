import { hazardWarning, readingColor, readingsHtml, readingsKey, readingText } from './deep-ui';
import { starById } from '../sim-core/galaxy';
import type { StarSystemDef } from '../sim-core/types';
import { isHeavy } from '../sim-core/ships';
import { CombatControls } from './combat-controls';
import {
  FUEL_PRICE_PER_UNIT,
  HULLS,
  CRATES,
  INSURANCE_LIST,
  INSURANCE_POLICIES,
  REPAIR_PRICE_PER_HP,
  isMade,
  RESOURCE_IDS,
  RESOURCES,
} from '../sim-core/catalog';
import { DRONE_TYPES, wardenOver } from '../sim-core/drones';
import { ENCOUNTERS } from '../sim-core/encounters';
import { raidPlace, raidText, raidToShow } from './raids-ui';
import { coverOf, strongholdText } from './strongholds-ui';
import { LANDMARKS } from '../sim-core/landmarks';
import { RULES } from '../sim-core/rules';
import { planetCount, planetName } from '../sim-core/universe';
import { getAutomatedShipVisibleSystemId, getStorageUsed } from '../sim-core/empire';
import { computeStructureSalvageRefund } from '../sim-core/modular';
import { getOutpostDeployCost, STRUCTURE_DOCK_RADIUS } from '../sim-core/phase1-catalog';
import {
  assessJumpFromSnapshot,
  estimateMiningFromSnapshot,
  formatEta,
  getInsuranceWarning,
  landmarksIn,
  scanRangeHere,
  insurancePayout,
  quoteInsuranceFromSnapshot,
} from '../sim-core/queries';
import type {
  DistressCall,
  HiveNest,
  LandmarkView,
  MultiplayerCommand,
  ResourceId,
  SharedModularStructure,
  SimCommand,
  RelayFuelSource,
  RemotePeerState,
  SimStateSnapshot,
  Raid,
  Vessel,
  TestTool,
} from '../sim-core/types';
import { weaponPower } from './weapon-text';
import { TacticalAudio } from './audio';
import {
  bindEmpireEvents,
  bindFleetCommissionEvents,
  createInitialEmpireState,
  type EmpireUiState,
  escapeHtml,
  renderEmpireBodyHtml,
  renderFleetCommissionCardHtml,
  fleetStateLabel,
} from './empire-ui';
import { isPicking, keepFocus, keepInputs } from './forms';
import {
  bindMpStationEvents,
  bindNameMenus,
  createInitialMpUiState,
  type MpUiState,
  bindChatModeration,
  readableChat,
  renderChatPanelHtml,
  nameMenuActions,
  nameMenuButton,
  renderContractsTabHtml,
  renderMpSettingsHtml,
  renderOrdersTabHtml,
} from './mp-ui';
import { bindAccountEvents, newAccountUiState, renderRecoveryCodeHtml } from './account-ui';
import { bindBackButton, findAppUpdate, isNativeApp } from './native';
import { describePlanet, PlanetScreen } from './planet-ui';
import { icon, IconSheet } from './icons';
import { GraphicsSettings, graphicsSettingsHtml, PLAIN_SHAPES_NOTE } from './graphics-settings';
import type { QualitySetting } from './art/art';
import { bindTuningEvents, canFieldRepair, renderTuningHtml, researchKey } from './research-ui';
import { bindWorkshopEvents, goodsRank, newWorkshopState, renderWorkshopHtml, workshopKey } from './workshop-ui';
import { bindFittingEvents, bindHangarEvents, newFittingState, paintYard, renderFittingHtml, renderHangarHtml, settleTrial } from './fitting-ui';
import { bindHaulEvents, doStep, type Haul, haulBar, haulKey, hintId, type HaulStep, newHaulUiState, renderHaulsHtml } from './haul-ui';
import { bindAmountEvents, getStationChoice, newAmountState } from './goods-move';
import { bindMarketTabEvents, renderMarketTabHtml } from './market-ui';
import { renderStartHtml, type StartMode, type StartState } from './start-screen';
import { landmarkBar, landmarkHtml, landmarkNote } from './landmark-ui';
import { paintModels } from './monument-ui';
import { TOWN_LOOKS } from './art/town';
import { MONUMENTS_BY_ID, monumentsBySystem } from '../sim-core/monuments';
import { awayHtml, waitText } from './crew-ui';
import { keepInGalaxy, listStars, loadBookmarks, planetsLabel, planRoute, type RelayRoad, relayRoad, roadAhead, tankRunsShort, markRefuels, type RouteLeg, routeInputs, saveBookmarks, toggleStop, TRAIT_INFO } from './starmap';
import { bindYardEvents, canGive, listGoods, renderYardHtml, STAGE_NAMES, yardKey } from './yard-ui';
import { aboardId, bindDeckEvents, captainOf, deckKey, docksOf, isAboard, renderDeckHtml } from './deck-ui';
import { GALAXY_ZOOM, type CameraState, orbitPlanet, TacticalRenderer, vesselSpots, type ViewMode } from './renderer';
import {
  accountRequest,
  authenticateServer,
  chooseCallsign,
  deleteAccount,
  guestTokenKey,
  renameSession,
  loadSession,
  MenuTransport,
  RemoteWsTransport,
  type SavedSession,
  saveSession,
  type SimTransport,
} from './transport';
import { SoloRulesTransport, type StartAgain, whyNoSolo } from './solo-transport';

type StationTab = 'market' | 'workshop' | 'fitting' | 'shipyard' | 'service' | 'orders' | 'contracts' | 'deck';
type MobileSheetMode = 'contacts' | 'ship' | null;

interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

interface WakeLockSentinelLike {
  release(): Promise<void>;
}

const AUTH_ERRORS: Record<string, string> = {
  'server down': 'The server is not running right now. Try again in a few minutes, or play offline.',
  'invalid credentials': 'Wrong callsign or password.',
  'callsign unavailable': 'That callsign is taken. Try another one.',
  'callsign already in use': 'That callsign is taken. Try another one.',
  'callsign already registered': 'That callsign has an account. Sign in with its password.',
};

function explainAuthError(message: string): string {
  // The server's own sentences, such as about a ban, need nothing around them.
  return AUTH_ERRORS[message] ?? (/^[A-Z].*\./.test(message) ? message : `Couldn't sign in: ${message}`);
}

/** How long the phone app stays online in the background. */
const BACKGROUND_GRACE_MS = 20_000;

/** What a Hive nest is doing, in a line. */
function nestText(n: HiveNest, here: boolean): string {
  const share = !here ? '' : n.damageDone >= n.damageNeed ? 'Your share is secured if it falls.' : 'Do your part to earn a share.';
  if (n.state === 'asleep') {
    return `Hive nest ${n.name} · asleep. ${n.secLeft > 0 ? `It can be woken in ${formatEta(n.secLeft)}.` : 'Bring 3 or more well-equipped pilots.'}`;
  }
  if (n.state === 'waking') return `Hive nest ${n.name} · wakes in ${formatEta(n.secLeft)}. ${here ? 'Get ready.' : 'Gather there.'}`;
  if (n.state === 'waves') return `Hive nest ${n.name} · wave ${Math.max(1, n.wave)} of ${n.waves}. ${share}`;
  return `Hive carrier · hull ${Math.ceil((n.hull / n.maxHull) * 100)}% · stage ${n.stage} of ${n.stages}. ${share}`;
}

/** How near a pilot must be to board a big ship that waits in space, as in server/internal/sim/vessels.go. */
const BOARD_REACH = 150;
type EncounterAction = { kind: 'fly' | 'map' | 'wake' | 'attack'; to: DistressCall | HiveNest | { id: string; systemId: string; x: number; y: number } } | { kind: 'fly' | 'panel' | 'fling'; to: LandmarkView } | { kind: 'haul'; to: Haul; step: HaulStep } | null;

export class VoidwrightApp {
  private worldSeed: number;
  private transport: SimTransport;
  private renderer: TacticalRenderer;
  private audio = new TacticalAudio();
  private empireState: EmpireUiState;
  private mpState: MpUiState;
  /** The login of the pilot in this tab. Another tab may have saved another one since. */
  private playing: SavedSession | null = null;
  private start: StartState = { open: false, mode: 'guest', busy: false, message: '', updateUrl: null, soloUnreadable: false, accepted: false };
  private suspendTimer: number | null = null;
  private planetScreen: PlanetScreen;
  private combat: CombatControls;
  private zoomBeforeCombat: number | null = null;
  private hideId = '';
  private encounterAction: EncounterAction = null;
  private haulState = newHaulUiState();
  private landmarkOpen = false;
  private lastLandmarkKey = '';
  private hiddenCalls = new Set<string>();
  private ambushWarned = false;
  private zoomTarget: number | null = null;
  private combatCue = { cooldown: 0, health: 0, heat: 0, hum: 0 };

  private mode: ViewMode = 'system';
  private stationTab: StationTab = 'market';
  /** The player looks at the deck of their own flying factory, without being docked. */
  private deckOpen = false;
  private workshopState = newWorkshopState();
  private moveState = newAmountState();
  private fitting = newFittingState();
  private mobileSheet: MobileSheetMode = null;
  private empireModalOpen = false;
  private mpModalOpen = false;
  private commsOpen = false;
  private stationModalManuallyClosed = false;
  private wasDocked = false;
  private wasInTransit = false;
  private selectedStarId: string | null = null;
  private hoveredStarId: string | null = null;
  private cameraFollow = true;
  private deferredInstallPrompt: BeforeInstallPromptEvent | null = null;
  private wakeLockSentinel: WakeLockSentinelLike | null = null;

  private cam: CameraState = {
    sysX: 280,
    sysY: -80,
    sysZoom: 0.92,
    mapX: 0,
    mapY: 0,
    mapZoom: 7.5,
  };

  private keysPressed = new Set<string>();
  private lastManualThrust = { x: 0, y: 0 };
  private isDragging = false;
  private dragMoved = false;
  private lastPointer = { x: 0, y: 0 };
  private lastTouchTapTime = 0;
  private lastTouchPos = { x: 0, y: 0 };
  private pinchDist = 0;
  private uiAccumulator = 0;
  private toastTimer = 0;
  private lastNoticeMs = 0;
  private lastToastEventId = 0;
  private lastFrameTime = performance.now();
  private lastHazardSoundAt = 0;

  private lastModalKey = '';
  private lastInspectorKey = '';
  private lastContactsKey = '';
  private starSearch = '';
  private bookmarks = new Set<string>();
  private bookmarkSeed: number | null = null;
  /** Where the pilot is going, one jump at a time. */
  private routeTargetId: string | null = null;
  /** Relays the pilot has chosen to pass on the way to `viaFor`, and whether they are choosing now. */
  private via: string[] = [];
  private viaFor: string | null = null;
  private pickingPath = false;
  /** What this trip may use once the tank runs short. Asked anew for each destination. */
  private fuelFrom: RelayFuelSource | undefined;
  private lastTouchEnd = -Infinity;
  private routesPlanned = 0;
  private route: { key: string; inputs: unknown[]; legs: RouteLeg[] | null; road: RelayRoad | null; choice: boolean; stars: StarSystemDef[] } = { key: '', inputs: [], legs: null, road: null, choice: false, stars: [] };
  private lastCargoKey = '';
  private lastMilestonesKey = '';
  private lastEventsKey = '';
  private lastTapBarKey = '';
  private lastSheetKey = '';
  private lastCommsKey = '';
  private lastEmpireKey = '';
  private confirmRecycleStructId: string | null = null;
  private confirmJumpStarId: string | null = null;

  private graphics: GraphicsSettings;
  private icons = new IconSheet();

  constructor(worldSeed = 42077) {
    this.worldSeed = worldSeed;
    this.transport = new MenuTransport(worldSeed);
    this.empireState = createInitialEmpireState(this.transport.getSnapshot().currentSystemId);
    this.mpState = createInitialMpUiState();

    const canvas = document.getElementById('tactical-canvas') as HTMLCanvasElement;
    this.renderer = new TacticalRenderer(canvas);
    this.graphics = new GraphicsSettings(
      window.matchMedia('(pointer: coarse)').matches,
      navigator.hardwareConcurrency || 4,
      window.matchMedia('(prefers-reduced-motion: reduce)').matches,
    );
    this.applyGraphics();

    const snap = this.transport.getSnapshot();
    this.cam.sysX = snap.player.x;
    this.cam.sysY = snap.player.y;
    this.selectedStarId = snap.currentSystemId;
    this.lastToastEventId = snap.events[0]?.id ?? 0;

    this.planetScreen = new PlanetScreen(() => this.transport.getSnapshot(), (cmd) => this.dispatch(cmd), this.renderer.art, () => this.graphics.calm);
    this.combat = new CombatControls(
      (cmd) => this.dispatch(cmd),
      (x, y) => {
        const box = canvas.getBoundingClientRect();
        return this.renderer.screenToSystem(x - box.left, y - box.top, this.cam);
      },
      () => this.cam.sysZoom,
    );
    this.bindEvents(canvas);
    this.renderHud(snap, true);

    // Someone already signed in goes straight to their pilot, unless the address asks for another server.
    const serverParam = new URLSearchParams(window.location.search).get('server');
    if (serverParam) this.mpState.serverUrl = serverParam;
    const session = loadSession();
    if (session && (!serverParam || session.url === serverParam)) this.enterShard(session);
    else this.openStart();
    void bindBackButton(() => this.goBack());
    void findAppUpdate().then((url) => {
      if (!url) return;
      this.start.updateUrl = url;
      if (this.start.open) this.renderStart();
      else this.showToast('A new version of the app is ready. Open Shard / Settings to get it.', 'info');
    });

    requestAnimationFrame(this.loop);
  }

  private applyGraphics(): void {
    this.renderer.setQuality(this.graphics.quality);
    this.renderer.effects.calm = this.graphics.calm;
  }

  private buzz(ms = 10): void {
    try {
      if (window.innerWidth <= 900 && 'vibrate' in navigator) {
        navigator.vibrate(ms);
      }
    } catch {
      // Ignore vibration failures
    }
  }

  private showToast(message: string, severity: 'info' | 'success' | 'warn' | 'danger' = 'info'): void {
    const result = document.getElementById('test-tool-result'); // the open settings hide the toast
    if (result) result.textContent = message;
    const toast = document.getElementById('mobile-toast');
    if (!toast) return;
    toast.textContent = message;
    toast.className = `vw-mobile-toast sev-${severity}`;
    this.toastTimer = 3.6;
  }

  private dispatch(cmd: SimCommand | MultiplayerCommand): void {
    if (cmd.type === 'SELECT_TARGET' && cmd.targetId !== this.confirmRecycleStructId) {
      this.confirmRecycleStructId = null;
    }
    this.transport.dispatch(cmd);
    if (cmd.type === 'SCAN_DEEP_SPACE') {
      this.audio.playPing();
      this.buzz(12);
    } else if (cmd.type === 'JUMP_SYSTEM') {
      this.audio.playJumpSpool();
      this.buzz(14);
    } else if (cmd.type === 'DOCK' || cmd.type === 'UNDOCK') {
      this.audio.playClick();
    }
  }

  /** Jumps, unless it would leave insurance coverage: then the first request only arms a confirmation. */
  private requestJump(targetSystemId: string): boolean {
    const snap = this.transport.getSnapshot();
    const star = starById(snap.knownStars, targetSystemId);
    const warning = star ? getInsuranceWarning(snap, star) : null;
    const assess = assessJumpFromSnapshot(snap, targetSystemId);
    if (
      warning?.leavingCoverage &&
      this.confirmJumpStarId !== targetSystemId &&
      assess.canJump
    ) {
      this.confirmJumpStarId = targetSystemId;
      this.selectedStarId = targetSystemId;
      this.showToast(`${warning.message} Jump again to confirm.`, 'warn');
      this.renderHud(snap, true);
      return false;
    }
    this.confirmJumpStarId = null;
    this.dispatch({ type: 'JUMP_SYSTEM', targetSystemId, maxTollCredits: assess.tollCredits });
    return true;
  }

  /** The way to the selected system when one jump will not do, or null. */
  private routeTo(snap: SimStateSnapshot): RouteLeg[] | null {
    const target = starById(snap.knownStars, this.selectedStarId);
    if (this.viaFor !== this.selectedStarId) {
      this.viaFor = this.selectedStarId;
      this.via = [];
      this.pickingPath = false;
      this.fuelFrom = undefined;
    }
    const inputs = [this.via.join(), this.pickingPath, this.fuelFrom, target?.id, ...routeInputs(snap)];
    if (inputs.some((v, i) => v !== this.route.inputs[i])) {
      const direct = !target || snap.player.jumpTransit || target.id === snap.currentSystemId || (this.via.length === 0 && assessJumpFromSnapshot(snap, target.id).canJump);
      const here = snap.currentSystemId;
      const byRelay = snap.relayLinks.some((l) => l.fromSystemId === here || l.toSystemId === here);
      // Only a pilot at a relay can choose to travel past what the tank holds.
      const far = !direct && byRelay ? planRoute(snap, target.id, this.via, true) : null;
      const choice = far !== null && tankRunsShort(far, snap.player.fuel);
      const legs = direct ? null : this.fuelFrom && choice ? far : (planRoute(snap, target.id, this.via) ?? (choice ? far : null));
      const way = legs && (legs.length > 1 || choice) ? legs : null;
      const road = way && relayRoad(snap, way, choice ? this.fuelFrom : undefined);
      if (way && road) {
        for (const leg of road.legs) leg.refuel = false;
        markRefuels(way.slice(road.legs.length), road.tankLeft, snap.stats.maxFuel);
      }
      this.route = { key: String(++this.routesPlanned), inputs, legs: way, road, choice, stars: way?.map((l) => l.to) ?? [] };
    }
    return this.route.legs;
  }

  /** Comes out at the next relay instead of travelling on. */
  private stopRoad(): void {
    this.dispatch({ type: 'CANCEL_JUMP' });
    this.renderHud(this.transport.getSnapshot(), true);
  }

  private startRoute(targetId: string, leg: RouteLeg): void {
    this.routeTargetId = targetId;
    this.requestJump(leg.to.id);
  }

  /** Travels a chain of relays in one go. As with one jump, leaving insurance coverage takes a second press. */
  private startRoad(targetId: string, road: RelayRoad): void {
    const snap = this.transport.getSnapshot();
    const stops = road.legs.map((l) => l.to);
    const end = stops[stops.length - 1];
    const warning = this.roadWarning(snap, road);
    if (warning && this.confirmJumpStarId !== end.id) {
      this.confirmJumpStarId = end.id;
      this.showToast(`${warning} Press again to confirm.`, 'warn');
      this.renderHud(snap, true);
      return;
    }
    this.confirmJumpStarId = null;
    this.routeTargetId = targetId;
    this.pickingPath = false;
    this.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: end.id, via: stops.slice(0, -1).map((s) => s.id), maxTollCredits: road.toll, fuelFrom: this.route.choice ? this.fuelFrom : undefined });
    this.renderHud(this.transport.getSnapshot(), true);
  }

  /** A ship can be made to come out at any stop, so the first one without coverage counts. */
  private roadWarning(snap: SimStateSnapshot, road: RelayRoad): string | null {
    for (const { to } of road.legs) {
      const warning = getInsuranceWarning(snap, to);
      if (warning?.leavingCoverage) return warning.message;
    }
    return null;
  }

  /** The buttons for a route, for the panel (`act`) or the bar on a phone (`tap`). */
  private routeButtons(snap: SimStateSnapshot, legs: readonly RouteLeg[], prefix: 'act' | 'tap'): string {
    const road = this.route.road;
    const next = legs[0].to;
    const end = road?.legs[road.legs.length - 1].to;
    const ready = assessJumpFromSnapshot(snap, next.id).canJump;
    const confirming = Boolean(road && this.confirmJumpStarId === end!.id && this.roadWarning(snap, road));
    const travel = road
      ? `<button id="${prefix}-road" class="vw-btn ${confirming ? 'vw-btn-danger' : 'vw-btn-accent'}" type="button">${confirming ? 'Travel Uninsured!' : `Travel ${road.legs.length} ${road.legs.length === 1 ? 'relay' : 'relays'}${prefix === 'tap' ? '' : `: ${escapeHtml(end!.name)}`}`}</button>`
      : '';
    const path = legs.some((l) => l.relay)
      ? `<button id="${prefix}-path" class="vw-btn vw-btn-ghost" type="button" aria-pressed="${this.pickingPath}">${this.pickingPath ? 'Done' : 'Change path'}</button>`
      : '';
    const reset = this.via.length > 0 ? `<button id="${prefix}-path-reset" class="vw-btn vw-btn-ghost" type="button">Quickest path</button>` : '';
    return `${travel}<button id="${prefix}-route" class="vw-btn ${road ? 'vw-btn-ghost' : 'vw-btn-accent'}" type="button" ${ready ? '' : 'disabled'}>Next: ${escapeHtml(next.name)}</button>${path}${reset}`;
  }

  /** Asks what to use when the tank will not last, and says how far the answer gets. */
  private fuelChoiceHtml(snap: SimStateSnapshot, legs: readonly RouteLeg[]): string {
    if (!this.route.choice) return '';
    const { road } = this.route;
    const option = (from: RelayFuelSource | undefined, label: string) =>
      `<button class="vw-seg-btn ${this.fuelFrom === from ? 'active' : ''}" type="button" data-fuel-from="${from ?? ''}" aria-pressed="${this.fuelFrom === from}">${label}</button>`;
    const covered = road?.legs.length ?? 0;
    const end = road?.legs[covered - 1].to.name;
    let note = '';
    if (this.fuelFrom === 'credits') note = `Fuel costs ${RULES.travel.relayFuelPrice} cr a unit.`;
    if (this.fuelFrom && legs[covered]?.relay) {
      const have = this.fuelFrom === 'deuterium' ? `The ${snap.player.cargo.deuterium ?? 0} Deuterium in your hold` : 'What you have';
      note = `${note} ${have} ${end ? `will last to ${end}` : 'will not cover this jump'}.`.trim();
    }
    return `
      <div class="vw-fuel-choice" data-testid="fuel-choice">
        <span class="vw-kv-label">WHEN THE TANK RUNS SHORT</span>
        <div class="vw-segmented" role="group" aria-label="When the tank runs short">${option(undefined, 'Tank only')}${option('deuterium', 'Deuterium')}${option('credits', 'Credits')}</div>
        ${note ? `<span class="text-amber">${escapeHtml(note)}</span>` : ''}
      </div>`;
  }

  private bindRouteButtons(root: HTMLElement, targetId: string, legs: readonly RouteLeg[], prefix: 'act' | 'tap'): void {
    const on = (id: string, act: () => void) => root.querySelector(`#${prefix}-${id}`)?.addEventListener('click', act);
    const redraw = () => this.renderHud(this.transport.getSnapshot(), true);
    on('road', () => this.route.road && this.startRoad(targetId, this.route.road));
    on('route', () => this.startRoute(targetId, legs[0]));
    root.querySelectorAll<HTMLElement>('[data-fuel-from]').forEach((b) =>
      b.addEventListener('click', () => {
        this.fuelFrom = (b.dataset.fuelFrom || undefined) as RelayFuelSource | undefined;
        redraw();
      }),
    );
    on('path', () => {
      this.pickingPath = !this.pickingPath;
      redraw();
    });
    on('path-reset', () => {
      this.via = [];
      redraw();
    });
  }

  /** While a path is being chosen, a tap on a relay puts it on the path or takes it off. */
  private pickStop(snap: SimStateSnapshot, id: string): void {
    const end = this.selectedStarId!;
    if (id === end || id === snap.currentSystemId) return;
    if (!snap.relayLinks.some((l) => l.fromSystemId === id || l.toSystemId === id)) {
      this.showToast('Only a relay you can use can be on the path.', 'info');
      return;
    }
    const via = toggleStop(this.via, id, snap.currentSystemId, end, snap.knownStars);
    if (!planRoute(snap, end, via, true)) {
      this.showToast('No route leads through that relay.', 'info');
      return;
    }
    this.via = via;
  }

  private roadSummary(road: RelayRoad, timeScale: number): string {
    return `${road.legs.length === 1 ? '1 relay' : `${road.legs.length} relays in one go`} · ${road.distanceLY.toFixed(0)} LY · ${road.fuel} fuel · ${formatEta(road.seconds / Math.max(0.5, timeScale))}${road.deuterium > 0 ? ` · uses ${road.deuterium} Deuterium` : ''}${road.fuelCredits > 0 ? ` · fuel ${road.fuelCredits.toLocaleString()} cr` : ''}${road.toll > 0 ? ` · toll ${road.toll.toLocaleString()} cr` : ''}`;
  }

  private routeSummary(legs: readonly RouteLeg[], timeScale: number): string {
    const sum = (f: (l: RouteLeg) => number) => legs.reduce((n, l) => n + f(l), 0);
    return `${legs.length} jumps · ${sum((l) => l.distanceLY).toFixed(0)} LY · ${sum((l) => l.fuel)} fuel · ${formatEta(sum((l) => l.seconds) / Math.max(0.5, timeScale))}`;
  }

  private routeHtml(snap: SimStateSnapshot, legs: readonly RouteLeg[]): string {
    const shown = legs.slice(0, 8);
    const road = this.route.road;
    return `
      <div class="vw-route" data-testid="route">
        <div class="vw-kv-label">ROUTE</div>
        ${road?.legs.length === legs.length ? '' : `<div class="text-amber">${escapeHtml(this.routeSummary(legs, snap.timeScale))}</div>`}
        ${road ? `<div class="text-teal" data-testid="road">${escapeHtml(this.roadSummary(road, snap.timeScale))}${road.owners.length > 0 ? ` to ${escapeHtml(road.owners.join(', '))}` : ''}</div>` : ''}
        ${this.pickingPath ? '<div class="text-teal">Pick relays on the map to pass on the way. Pick one again to take it off.</div>' : ''}
        <ol>${shown
          .map((l) => {
            const eta = formatEta(l.seconds / Math.max(0.5, snap.timeScale));
            return `<li>${escapeHtml(l.to.name)} <span class="vw-mono-dim">${l.distanceLY.toFixed(0)} LY · ${l.fuel}F · ${eta}${l.relay ? ' · RELAY' : ''}</span>${l.refuel ? `<br><span class="text-amber">${l.fuel > snap.stats.maxFuel ? 'Your tank is too small for this jump' : 'Fill your tank before this jump'}</span>` : ''}</li>`;
          })
          .join('')}</ol>
        ${legs.length > shown.length ? `<div class="vw-mono-dim">and ${legs.length - shown.length} more</div>` : ''}
      </div>`;
  }

  private toggleBookmark(id: string): void {
    if (!this.bookmarks.delete(id)) this.bookmarks.add(id);
    saveBookmarks(this.transport.getSnapshot().worldSeed, this.bookmarks);
    this.renderHud(this.transport.getSnapshot(), true);
  }

  /** The place for the list of systems in a panel, under a search field that stays while the list changes. */
  private starListBox(panel: HTMLElement): HTMLElement {
    let box = panel.querySelector<HTMLElement>('.vw-star-list');
    if (!box) {
      panel.innerHTML = `<input class="vw-input vw-star-search" type="search" placeholder="Search systems and regions" aria-label="Search systems and regions" autocomplete="off"><div class="vw-star-list"></div>`;
      const field = panel.querySelector<HTMLInputElement>('.vw-star-search')!;
      field.value = this.starSearch;
      field.addEventListener('input', () => {
        this.starSearch = field.value;
        this.renderHud(this.transport.getSnapshot(), false);
      });
      box = panel.querySelector<HTMLElement>('.vw-star-list')!;
    }
    return box;
  }

  /** Shows a vein on the map: its system, or the whole circle it is in. */
  private bindReadings(panel: HTMLElement, snap: SimStateSnapshot): void {
    panel.querySelectorAll<HTMLButtonElement>('[data-reading]').forEach((btn) =>
      btn.addEventListener('click', () => {
        const r = snap.readings?.find((x) => x.id === btn.dataset.reading);
        if (!r) return;
        if (r.systemId) {
          this.selectedStarId = r.systemId;
          this.cam.mapZoom = Math.max(this.cam.mapZoom, GALAXY_ZOOM);
        } else this.cam.mapZoom = Math.max(0.1, Math.min(8, (Math.min(window.innerWidth, window.innerHeight) * 0.35) / r.radiusLY));
        this.cam.mapX = r.x;
        this.cam.mapY = r.y;
        this.closeMobileSheet();
        this.renderHud(this.transport.getSnapshot(), true);
      }),
    );
  }

  private starListEnd(more: number, shown: number): string {
    if (more > 0) return `<p class="vw-muted-note">${more.toLocaleString()} more. Search to find them.</p>`;
    return shown === 0 ? '<p class="vw-muted-note">No system matches.</p>' : '';
  }

  /** Seconds of combat left on a live shard, where leaving would strand the ship. */
  private combatSecondsLeft(): number {
    if (this.transport.mode !== 'multiplayer' || this.transport.connectionState !== 'connected') return 0;
    return Math.ceil(this.transport.getSnapshot().multiplayer?.combatSecondsLeft ?? 0);
  }

  private blockLeavingCombat(): boolean {
    const left = this.combatSecondsLeft();
    if (left <= 0) return false;
    const msg = `You can't leave during combat. Dock, jump away, or stay clear of hostiles for ${left}s.`;
    this.mpState.statusMsg = msg;
    this.showToast(msg, 'warn');
    if (this.mpModalOpen) this.renderMpModal(true);
    return true;
  }

  /** A new password is on its way, so the server ends the present sign-in. */
  private changingSignIn = false;

  private async connectMultiplayer(
    actionOverride?: 'guest' | 'register' | 'login',
    password?: string,
    callsignOverride?: string,
  ): Promise<void> {
    if (this.blockLeavingCombat()) return;
    const action = actionOverride ?? this.mpState.authMode;
    const url = this.mpState.serverUrl.trim();
    const callsign = (callsignOverride ?? this.mpState.callsign).trim() || 'Pilot';
    if (!/^wss?:\/\//i.test(url)) {
      this.reportConnection('Server URL must start with ws:// or wss://');
      return;
    }

    // Someone already signed in here goes straight back to their pilot.
    const saved = loadSession();
    if (action === 'guest' && saved?.url === url && saved.callsign.toLowerCase() === callsign.toLowerCase()) {
      this.enterShard(saved);
      return;
    }

    this.reportConnection('Authenticating with shard...', true);
    try {
      let guestToken: string | null = null;
      try {
        guestToken = window.localStorage.getItem(guestTokenKey(url, callsign));
      } catch {
        // Ignore storage errors
      }
      this.changingSignIn = true;
      const auth = await authenticateServer(url, action, callsign, password, guestToken, this.start.open && this.start.accepted ? RULES.conductVersion : 0).finally(
        () => (this.changingSignIn = false),
      );
      const session = { url, callsign: auth.callsign, token: auth.token, guest: action === 'guest' };
      try {
        if (session.guest) window.localStorage.setItem(guestTokenKey(url, auth.callsign), auth.token);
        else window.localStorage.removeItem(guestTokenKey(url, auth.callsign));
        window.localStorage.setItem('voidwright_mp_url', url);
        window.localStorage.setItem('voidwright_mp_callsign', auth.callsign);
      } catch {
        // Ignore storage errors
      }
      this.mpState.account.recoveryCode = auth.recoveryCode ?? null;
      saveSession(session);
      this.enterShard(session);
    } catch (err) {
      const offline = err instanceof TypeError;
      this.reportConnection(
        offline
          ? "Can't reach the server. Check your connection, or play offline."
          : explainAuthError(err instanceof Error ? err.message : String(err)),
      );
    }
  }

  /** Chooses a new password with a recovery code, and signs in. */
  private async recoverAccount(code: string, password: string): Promise<void> {
    const url = this.mpState.serverUrl.trim();
    this.reportConnection('', true);
    try {
      const got = await accountRequest(url, 'recover', { callsign: this.mpState.callsign.trim(), code, newPassword: password });
      this.mpState.account.recoveryCode = got.recoveryCode ?? null;
      const session = { url, callsign: got.callsign!, token: got.token!, guest: false };
      try {
        window.localStorage.setItem('voidwright_mp_url', url);
        window.localStorage.setItem('voidwright_mp_callsign', session.callsign);
      } catch {
        // Ignore storage errors
      }
      this.start.mode = 'login';
      saveSession(session);
      this.enterShard(session);
    } catch (err) {
      this.reportConnection(err instanceof Error ? err.message : String(err));
    }
  }

  /** Shows how signing in is going, on whichever screen started it. */
  private reportConnection(message: string, busy = false): void {
    this.mpState.statusMsg = message;
    if (this.start.open) {
      this.start.busy = busy;
      this.start.message = busy ? '' : message;
      this.renderStart();
    } else {
      this.renderMpModal(true);
    }
  }

  private enterShard(session: SavedSession): void {
    this.transport.save?.();
    const fallback = this.transport.getSnapshot();
    this.transport.disconnect?.();

    const ws = new RemoteWsTransport(session.url, session.token, fallback, isNativeApp);
    ws.onChat = () => {
      if (this.commsOpen) this.renderCommsDrawer(this.transport.getSnapshot(), true);
    };
    ws.onError = (msg) => {
      this.mpState.statusMsg = msg;
      if (this.start.open) {
        this.start.message = "Can't reach the server. Trying again…";
        this.renderStart();
        return;
      }
      this.showToast(msg, 'warn');
      if (this.mpModalOpen) this.renderMpModal(true);
    };
    ws.onWelcome = () => {
      this.closeStart();
      const mp = this.transport.getSnapshot().multiplayer;
      if (mp && this.playing && this.playing.callsign !== mp.callsign) this.setCallsign(renameSession(this.playing, mp.callsign));
      if (mp?.mustRename || this.mpState.account.recoveryCode) this.openMpModal();
    };
    ws.onBanned = (notice) => {
      this.showBackdrop();
      this.openMenu(notice);
    };
    ws.onRenewed = (token) => {
      if (this.playing) this.playing = renameSession(this.playing, this.playing.callsign, token);
    };
    ws.onRejected = () => {
      if (this.changingSignIn) return; // what comes of it signs in again
      // A new password, chosen in another tab, ends this sign-in a moment before that tab has saved the next one.
      window.setTimeout(() => {
        if (this.transport !== ws) return;
        const now = loadSession();
        if (now && now.token !== this.playing?.token && now.url === session.url && now.callsign === this.playing?.callsign) {
          this.enterShard(now);
          return;
        }
        this.showBackdrop();
        this.signOut('Your sign-in is no longer valid. Please sign in again.');
      }, 1500);
    };
    this.transport = ws;
    this.playing = session;
    this.fitting = newFittingState();
    this.mpState.serverUrl = session.url;
    this.mpState.callsign = session.callsign;
    this.mpState.statusMsg = `Connected as ${session.callsign}`;
    this.lastModalKey = '';
    this.lastInspectorKey = '';
    this.lastContactsKey = '';
    this.lastEmpireKey = '';
    this.lastCommsKey = '';
    this.renderHud(this.transport.getSnapshot(), true);
    if (this.mpModalOpen) this.renderMpModal(true);
    // Until the server answers, there is nothing true to show.
    this.openStart('', true);
  }

  /** Opens the offline game, or a new one: "aside" keeps a copy of a save that could not be read, "erase" keeps nothing. */
  private playSolo(startAgain: StartAgain = false): void {
    if (this.blockLeavingCombat()) return;
    if (this.transport instanceof SoloRulesTransport) {
      this.closeStart();
      return;
    }
    const problem = whyNoSolo();
    if (problem) {
      if (this.start.open) this.openStart(problem);
      else this.showToast(problem, 'warn');
      return;
    }
    this.transport.save?.();
    const fallback = this.transport.getSnapshot();
    this.transport.disconnect?.();
    const solo = new SoloRulesTransport(this.worldSeed, fallback, startAgain);
    solo.onError = (msg) => this.showToast(msg, 'warn');
    solo.onFailed = (msg, unreadable) => {
      if (this.transport !== solo) return;
      this.showBackdrop();
      this.start.soloUnreadable = unreadable;
      this.openStart(msg);
    };
    solo.onWelcome = () => {
      if (this.transport !== solo) return;
      this.start.soloUnreadable = false;
      console.info("Offline game started on the server's rules"); // android/smoke-test.sh looks for this
      void navigator.storage?.persist?.(); // asks the browser not to clear the save when space runs low
      this.empireState = createInitialEmpireState(solo.getSnapshot().currentSystemId);
      this.showFreshGame();
      this.closeStart();
    };
    this.transport = solo;
    this.mpState.statusMsg = '';
    this.openStart('', true);
  }

  private signOut(message = ''): void {
    if (this.blockLeavingCombat()) return;
    saveSession(null);
    if (this.transport.mode === 'multiplayer') this.showBackdrop();
    this.mpState.statusMsg = message || 'Signed out.';
    this.openMenu(message);
  }

  private setCallsign(session: SavedSession): void {
    this.playing = session;
    this.mpState.callsign = session.callsign;
    this.mpState.statusMsg = `Connected as ${session.callsign}`;
  }

  private async changeCallsign(callsign: string): Promise<void> {
    if (!this.playing) return;
    try {
      this.setCallsign(await chooseCallsign(this.playing, callsign));
      this.mpState.renameMsg = '';
      this.closeMpModal();
      this.showToast(`You are now ${this.mpState.callsign}`, 'success');
    } catch (err) {
      this.mpState.renameMsg = err instanceof Error ? err.message : String(err);
      this.renderMpModal(true);
    }
  }

  /** Erases the signed-in pilot on their server, then returns to the main menu. */
  private async deletePilot(password: string): Promise<void> {
    const session = loadSession();
    if (!session) return;
    try {
      await deleteAccount(session.url, session.callsign, password);
    } catch (err) {
      this.mpState.deleteMsg = err instanceof Error ? err.message : String(err);
      if (this.mpModalOpen) this.renderMpModal(true);
      return;
    }
    this.transport.disconnect?.(); // so that a fight does not hold up leaving
    this.mpState.callsign = createInitialMpUiState().callsign;
    this.openMenu(`${session.callsign} was deleted, with everything they had on the server.`);
  }

  /** Leaves the current game for the main menu. Being signed in lasts. */
  private openMenu(message = ''): void {
    if (this.blockLeavingCombat()) return;
    this.transport.save?.();
    if (this.transport.mode === 'multiplayer') this.showBackdrop();
    if (this.combat.active) this.combat.leave();
    this.closeMpModal();
    this.openStart(message);
  }

  private openStart(message = '', busy = false): void {
    this.start.open = true;
    this.start.busy = busy;
    this.start.message = message;
    document.getElementById('start-screen')?.classList.remove('hidden');
    this.renderStart();
  }

  private closeStart(): void {
    if (!this.start.open) return;
    this.start.open = false;
    this.start.busy = false;
    document.getElementById('start-screen')?.classList.add('hidden');
    this.lastToastEventId = this.transport.getSnapshot().events[0]?.id ?? 0;
  }

  private renderStart(): void {
    const body = document.getElementById('start-body');
    if (!body || !this.start.open) return;
    body.innerHTML = renderStartHtml(this.start, this.mpState.callsign, this.mpState.serverUrl, loadSession()?.callsign ?? null, isNativeApp) + (this.renderer.art.works ? '' : PLAIN_SHAPES_NOTE);
    body.querySelector('#start-continue')?.addEventListener('click', () => {
      const session = loadSession();
      if (session) this.enterShard(session);
    });
    const accept = body.querySelector<HTMLInputElement>('#start-accept');
    accept?.addEventListener('change', () => (this.start.accepted = accept.checked));
    const callsign = body.querySelector<HTMLInputElement>('#start-callsign');
    const server = body.querySelector<HTMLInputElement>('#start-server');
    callsign?.addEventListener('input', () => (this.mpState.callsign = callsign.value));
    server?.addEventListener('input', () => (this.mpState.serverUrl = server.value));
    body.querySelectorAll<HTMLButtonElement>('[data-start-mode]').forEach((b) =>
      b.addEventListener('click', () => {
        this.start.mode = b.dataset.startMode as StartMode;
        this.start.message = '';
        this.renderStart();
      }),
    );
    body.querySelector('#start-form')?.addEventListener('submit', (e) => {
      e.preventDefault();
      const password = body.querySelector<HTMLInputElement>('#start-password')?.value;
      if (this.start.mode === 'recover') void this.recoverAccount(body.querySelector<HTMLInputElement>('#start-code')!.value, password ?? '');
      else void this.connectMultiplayer(this.start.mode, password);
    });
    body.querySelector('#start-offline')?.addEventListener('click', () => this.playSolo());
    body.querySelector('#start-solo-again')?.addEventListener('click', () => this.playSolo('aside'));
  }

  /** Closes the topmost thing on screen. Returns false when only the game itself is left. */
  private goBack(): boolean {
    if (this.start.open) return false;
    if (this.combat.active) this.combat.leave();
    else if (this.commsOpen) this.toggleCommsDrawer();
    else if (this.mpModalOpen) this.closeMpModal();
    else if (this.landmarkOpen) this.closeLandmark();
    else if (this.mobileSheet) this.closeMobileSheet();
    else if (this.empireModalOpen) this.closeEmpireModal();
    else if (this.planetScreen.isOpen) this.planetScreen.close();
    else if (this.isStationOpen()) this.closeStationModal();
    else if (this.mode === 'archipelago') this.setMode('system');
    else return false;
    return true;
  }

  private isStationOpen(): boolean {
    return !document.getElementById('station-modal')?.classList.contains('hidden');
  }

  /** The ship stays docked. */
  private closeStationModal(): void {
    this.deckOpen = false;
    this.stationModalManuallyClosed = true;
    this.renderHud(this.transport.getSnapshot(), true);
  }

  private remote(): RemoteWsTransport | null {
    return this.transport instanceof RemoteWsTransport ? this.transport : null;
  }

  /** Leaves a game for the still picture behind the main menu. */
  private showBackdrop(): void {
    this.transport.disconnect?.();
    this.transport = new MenuTransport(this.worldSeed);
    this.empireState = createInitialEmpireState(this.transport.getSnapshot().currentSystemId);
    if (this.stationTab === 'orders') {
      this.stationTab = 'market';
      this.syncStationTabActive();
    }
    this.mpState.statusMsg = '';
    this.showFreshGame();
  }

  /** Points the screen at the game that has just been opened. */
  private showFreshGame(): void {
    this.fitting = newFittingState();
    const snap = this.transport.getSnapshot();
    this.cam.sysX = snap.player.x;
    this.cam.sysY = snap.player.y;
    this.selectedStarId = snap.currentSystemId;
    this.lastToastEventId = snap.events[0]?.id ?? 0;
    this.lastModalKey = '';
    this.lastInspectorKey = '';
    this.lastContactsKey = '';
    this.lastEmpireKey = '';
    this.lastCommsKey = '';
    this.renderHud(snap, true);
    if (this.mpModalOpen) this.renderMpModal(true);
  }

  private async updateWakeLock(inTransit: boolean): Promise<void> {
    if (inTransit && !this.wakeLockSentinel) {
      try {
        const nav = navigator as Navigator & {
          wakeLock?: { request(type: 'screen'): Promise<WakeLockSentinelLike> };
        };
        if (nav.wakeLock) {
          this.wakeLockSentinel = await nav.wakeLock.request('screen');
        }
      } catch {
        this.wakeLockSentinel = null;
      }
    } else if (!inTransit && this.wakeLockSentinel) {
      try {
        await this.wakeLockSentinel.release();
      } catch {
        // Ignore release errors
      }
      this.wakeLockSentinel = null;
    }
  }

  private bindEvents(canvas: HTMLCanvasElement): void {
    window.addEventListener('resize', () => this.renderer.resize());
    window.addEventListener('pagehide', () => this.transport.save?.());
    window.addEventListener('beforeunload', (e) => {
      if (this.combatSecondsLeft() > 0) e.preventDefault();
    });
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'hidden') {
        this.transport.save?.();
        void this.updateWakeLock(false);
        // A quick look at another app keeps the connection. Longer than that would only use up data.
        if (isNativeApp) this.suspendTimer = window.setTimeout(() => this.remote()?.suspend(), BACKGROUND_GRACE_MS);
        return;
      }
      if (this.suspendTimer !== null) window.clearTimeout(this.suspendTimer);
      this.suspendTimer = null;
      this.remote()?.resume();
      if (this.transport.getSnapshot().player.jumpTransit) void this.updateWakeLock(true);
    });
    window.addEventListener('online', () => this.remote()?.resume());

    window.addEventListener('beforeinstallprompt', (e) => {
      e.preventDefault();
      this.deferredInstallPrompt = e as BeforeInstallPromptEvent;
      if (this.mpModalOpen) this.renderMpModal(true);
    });

    // Unlock procedural Web Audio on first user gesture
    const unlockAudio = () => this.audio.unlock();
    window.addEventListener('pointerdown', unlockAudio, { once: true, passive: true });
    window.addEventListener('keydown', unlockAudio, { once: true });

    const toggleSpeed = () => {
      if (this.transport.mode !== 'solo') return;
      const next = this.transport.getSnapshot().timeScale >= 2 ? 1 : 2;
      this.dispatch({ type: 'SET_TIME_SCALE', scale: next });
      this.renderHud(this.transport.getSnapshot(), true);
    };

    const runPing = () => {
      this.closeMobileSheet();
      this.dispatch({ type: 'SCAN_DEEP_SPACE' });
      this.renderHud(this.transport.getSnapshot(), true);
    };

    // View mode & topbar buttons
    document.getElementById('btn-view-system')?.addEventListener('click', () => this.setMode('system'));
    document.getElementById('btn-view-map')?.addEventListener('click', () => this.setMode('archipelago'));
    document.getElementById('btn-empire')?.addEventListener('click', () => this.toggleEmpireModal());
    document.getElementById('btn-comms')?.addEventListener('click', () => this.toggleCommsDrawer());
    document.getElementById('btn-mode-pill')?.addEventListener('click', () => this.openMpModal());
    document.getElementById('btn-ping')?.addEventListener('click', runPing);
    document.getElementById('btn-mob-ping')?.addEventListener('click', runPing);
    document.getElementById('btn-speed')?.addEventListener('click', toggleSpeed);
    document.getElementById('btn-mob-speed')?.addEventListener('click', toggleSpeed);

    // Close modals
    document.getElementById('btn-close-empire')?.addEventListener('click', () => this.closeEmpireModal());
    document.getElementById('empire-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.closeEmpireModal();
    });
    document.getElementById('btn-rover')?.addEventListener('click', () => {
      const e = this.transport.getSnapshot().expedition;
      if (e?.waitHours) this.openCrewAway();
      else if (e) this.openPlanet(e.planetId);
    });
    document.getElementById('btn-close-crew')?.addEventListener('click', () => document.getElementById('crew-modal')?.classList.add('hidden'));
    document.getElementById('btn-close-landmark')?.addEventListener('click', () => this.closeLandmark());
    document.getElementById('landmark-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.closeLandmark();
    });
    document.getElementById('btn-close-mp')?.addEventListener('click', () => this.closeMpModal());
    document.getElementById('mp-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.closeMpModal();
    });
    document.getElementById('btn-close-comms')?.addEventListener('click', () => {
      this.commsOpen = false;
      document.getElementById('comms-drawer')?.classList.add('hidden');
    });

    // Exact 5-tab Mobile Thumb-Reach Bottom Nav
    document.getElementById('nav-system')?.addEventListener('click', () => {
      this.closeMobileSheet();
      this.closeEmpireModal();
      this.setMode('system');
    });
    document.getElementById('nav-map')?.addEventListener('click', () => {
      this.closeMobileSheet();
      this.closeEmpireModal();
      this.setMode('archipelago');
    });
    document.getElementById('nav-contacts')?.addEventListener('click', () => {
      this.closeEmpireModal();
      this.toggleMobileSheet('contacts');
    });
    document.getElementById('nav-empire')?.addEventListener('click', () => {
      this.closeMobileSheet();
      this.toggleEmpireModal();
    });
    document.getElementById('nav-ship')?.addEventListener('click', () => {
      this.closeEmpireModal();
      this.toggleMobileSheet('ship');
    });

    // Slide-Up Mobile Sheet close handlers
    document.getElementById('btn-close-sheet')?.addEventListener('click', () => this.closeMobileSheet());
    document.getElementById('mobile-sheet-backdrop')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.closeMobileSheet();
    });

    // Camera Re-Center button
    document.getElementById('btn-recenter')?.addEventListener('click', () => {
      const { star } = this.transport.getSnapshot().activeSystem;
      this.cam.mapX = star.x;
      this.cam.mapY = star.y;
    });

    document.getElementById('btn-pause')?.addEventListener('click', () => {
      if (this.transport.mode !== 'solo') return;
      this.dispatch({ type: 'TOGGLE_PAUSE' });
      this.renderHud(this.transport.getSnapshot(), true);
    });

    document.getElementById('btn-stop-ship')?.addEventListener('click', () => {
      this.dispatch({ type: 'STOP' });
      this.renderHud(this.transport.getSnapshot(), true);
    });

    document.getElementById('btn-cancel-jump')?.addEventListener('click', () => {
      this.dispatch({ type: 'CANCEL_JUMP' });
      this.renderHud(this.transport.getSnapshot(), true);
    });

    document.getElementById('btn-transit-stop')?.addEventListener('click', () => this.stopRoad());

    document.getElementById('btn-transit-map')?.addEventListener('click', () => {
      this.setMode('archipelago');
    });

    document.getElementById('btn-open-station')?.addEventListener('click', () => {
      this.closeMobileSheet();
      this.closeEmpireModal();
      this.stationModalManuallyClosed = false;
      this.lastModalKey = '';
      this.openDeck();
    });

    document.getElementById('btn-undock')?.addEventListener('click', () => {
      this.dispatch({ type: 'UNDOCK' });
      this.stationModalManuallyClosed = false;
      this.transport.save?.();
      this.renderHud(this.transport.getSnapshot(), true);
    });

    document.getElementById('btn-toggle-milestones')?.addEventListener('click', () => {
      const list = document.getElementById('milestones-list');
      const btn = document.getElementById('btn-toggle-milestones');
      if (!list || !btn) return;
      const hidden = list.classList.toggle('hidden');
      btn.textContent = hidden ? 'Show' : 'Hide';
    });

    // Station tabs
    document.querySelectorAll<HTMLButtonElement>('.vw-tab').forEach((tabBtn) => {
      tabBtn.addEventListener('click', () => {
        const t = tabBtn.dataset.tab as StationTab | undefined;
        if (!t) return;
        this.stationTab = t;
        this.syncStationTabActive();
        this.lastModalKey = '';
        this.renderStationModal(this.transport.getSnapshot(), true);
        document.getElementById('modal-tab-content')!.scrollTop = 0;
      });
    });

    // Click backdrop to inspect space while staying docked
    document.getElementById('station-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) {
        this.closeStationModal();
      }
    });
    document.getElementById('btn-close-station')?.addEventListener('click', () => this.closeStationModal());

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
            keepInGalaxy(this.cam);
        }
      } else if (this.mode === 'archipelago') {
        const snap = this.transport.getSnapshot();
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
      // A phone follows each touch with a mouse click of its own, which has been handled already.
      if (!this.dragMoved && performance.now() - this.lastTouchEnd > 700) this.handleLeftClick(canvas, e);
    });

    canvas.addEventListener('dblclick', (e) => this.handleDoubleClick(canvas, e));

    canvas.addEventListener(
      'wheel',
      (e) => {
        e.preventDefault();
        const factor = e.deltaY < 0 ? 1.14 : 0.87;
        if (this.mode === 'system') {
          const nextZoom = this.cam.sysZoom * factor;
          if (nextZoom < this.renderer.minSystemZoom(this.transport.getSnapshot())) {
            this.setMode('archipelago');
            return;
          }
          this.zoomTarget = null;
          this.cam.sysZoom = Math.min(2.2, nextZoom);
        } else {
          const nextZoom = this.cam.mapZoom * factor;
          if (nextZoom > 26) {
            this.setMode('system');
            return;
          }
          this.cam.mapZoom = Math.max(this.renderer.minMapZoom, nextZoom);
        }
      },
      { passive: false },
    );

    // Touch controls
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
          this.pinchDist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY,
          );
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
            keepInGalaxy(this.cam);
          }
        } else if (e.touches.length === 2 && this.pinchDist > 0) {
          const nextDist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY,
          );
          const factor = nextDist / this.pinchDist;
          this.pinchDist = nextDist;
          if (this.mode === 'system') {
            const nextZoom = this.cam.sysZoom * factor;
            if (nextZoom < this.renderer.minSystemZoom(this.transport.getSnapshot())) {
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
            this.cam.mapZoom = Math.max(this.renderer.minMapZoom, nextZoom);
          }
        }
      },
      { passive: false },
    );

    canvas.addEventListener('touchend', (e) => {
      this.lastTouchEnd = performance.now();
      if (e.touches.length === 0 && this.isDragging && !this.dragMoved && e.changedTouches.length > 0) {
        const t = e.changedTouches[0];
        const now = performance.now();
        const synthetic = { clientX: t.clientX, clientY: t.clientY } as MouseEvent;
        const distFromLast = Math.hypot(t.clientX - this.lastTouchPos.x, t.clientY - this.lastTouchPos.y);
        if (now - this.lastTouchTapTime < 340 && distFromLast < 32) {
          this.handleDoubleClick(canvas, synthetic);
          this.lastTouchTapTime = 0;
        } else {
          this.handleLeftClick(canvas, synthetic, true);
          this.lastTouchTapTime = now;
          this.lastTouchPos = { x: t.clientX, y: t.clientY };
        }
      }
      if (e.touches.length === 0) {
        this.isDragging = false;
        this.pinchDist = 0;
      }
    });

    document.getElementById('btn-combat')?.addEventListener('click', () => this.toggleCombat());
    document.getElementById('btn-encounter')?.addEventListener('click', () => this.followEncounter());
    document.getElementById('btn-encounter-hide')?.addEventListener('click', () => {
      if (this.hideId) this.hiddenCalls.add(this.hideId);
      this.renderHud(this.transport.getSnapshot(), true);
    });
    document.getElementById('combat-layer')?.addEventListener(
      'wheel',
      (e) => {
        e.preventDefault();
        this.zoomTarget = null;
        this.cam.sysZoom = Math.max(0.5, Math.min(2.2, this.cam.sysZoom * (e.deltaY < 0 ? 1.14 : 0.87)));
      },
      { passive: false },
    );

    // Keyboard shortcuts
    window.addEventListener('keydown', (e) => {
      if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement || e.target instanceof HTMLSelectElement) {
        return;
      }
      if (e.repeat || this.start.open || e.ctrlKey || e.metaKey || e.altKey) return;
      const k = e.key.toLowerCase();
      if (k === 'm') {
        this.setMode(this.mode === 'system' ? 'archipelago' : 'system');
        return;
      }
      if (k === 'e') {
        this.toggleEmpireModal();
        return;
      }
      if (k === 'f') {
        this.toggleCombat();
        return;
      }
      if (k === 'p') {
        runPing();
        return;
      }
      if (k === '1' && isHeavy(this.transport.getSnapshot().player.hullId)) {
        this.dispatch({ type: 'BRACE' });
        return;
      }
      if (k === 'x') {
        this.dispatch({ type: 'STOP' });
        return;
      }
      if (k === 'escape') {
        this.combat.leave();
        this.planetScreen.close();
        this.closeEmpireModal();
        this.closeMpModal();
        this.closeLandmark();
        this.closeMobileSheet();
        if (this.commsOpen) {
          this.commsOpen = false;
          document.getElementById('comms-drawer')?.classList.add('hidden');
        }
        return;
      }
      if (e.code === 'Space' && this.transport.mode === 'solo') {
        e.preventDefault();
        this.dispatch({ type: 'TOGGLE_PAUSE' });
        this.renderHud(this.transport.getSnapshot(), true);
        return;
      }
      this.keysPressed.add(k);
      this.syncManualThrust();
    });

    window.addEventListener('keyup', (e) => {
      this.keysPressed.delete(e.key.toLowerCase());
      this.syncManualThrust();
    });

    window.addEventListener('blur', () => {
      if (this.keysPressed.size === 0) return;
      this.keysPressed.clear();
      this.syncManualThrust();
    });
  }

  private syncStationTabActive(): void {
    document.querySelectorAll<HTMLButtonElement>('.vw-tab').forEach((b) => {
      b.classList.toggle('active', b.dataset.tab === this.stationTab);
    });
  }

  /** Attacks a drone, with the pilot at the controls. */
  private engage(droneId: string): void {
    this.closeMobileSheet();
    this.combat.enter(this.transport.getSnapshot(), droneId);
    this.renderHud(this.transport.getSnapshot(), true);
  }

  /** The most pressing of: drones on their way, a nest or convoy here, a fight elsewhere, the ambush risk. */
  private renderEncounterBar(snap: SimStateSnapshot): void {
    const p = snap.player;
    const calls = (snap.distress ?? []).filter((c) => c.systemId === snap.currentSystemId || !this.hiddenCalls.has(c.id));
    const call = calls.find((c) => c.systemId === snap.currentSystemId) ?? calls[0];
    const nests = snap.nests ?? [];
    const nestHere = nests.find((n) => n.systemId === snap.currentSystemId);
    const nestAway = nests.find((n) => n.state !== 'asleep' && n !== nestHere && !this.hiddenCalls.has(n.id));
    const here = call?.systemId === snap.currentSystemId;
    const forts = snap.strongholds ?? [];
    const fortHere = forts.find((s) => s.systemId === snap.currentSystemId);
    const fortAway = forts.find((s) => s.state !== 'quiet' && s !== fortHere && !this.hiddenCalls.has(s.id));
    const raid = raidToShow(snap, this.hiddenCalls);
    const raidHere = raid?.systemId === snap.currentSystemId;
    const star = snap.activeSystem.star;
    const haul = haulBar(snap, this.hiddenCalls);
    const risk = !p.dockedStationId && p.ambushSystemId === star.id && p.ambushRisk >= 0.25 ? ` Ambush risk ${Math.floor(p.ambushRisk * 100)}%.` : '';
    let next: EncounterAction = null;
    let text = '';
    let action = '';
    let danger = false;
    let hide = ''; // a raid can be put aside even when there is nothing to press
    if (p.jumpSpool || p.jumpTransit) {
      // The jump has its own banner.
    } else if (p.ambushIn > 0) {
      danger = true;
      text = `Drones arrive in ${Math.ceil(p.ambushIn)} s. Dock, jump or get ready.`;
    } else if (raid && raidHere && raid.arrived) {
      ({ text, action, next } = this.raidBar(snap, raid));
      danger = true;
    } else if (haul?.action && haul.step.what !== 'go' && (nestHere?.state ?? 'asleep') === 'asleep' && (fortHere?.state ?? 'quiet') === 'quiet' && !this.combat.active) {
      ({ text, action } = haul); // before anything else that can wait
      next = { kind: 'haul', to: haul.haul, step: haul.step };
    } else if (nestHere && (nestHere.state !== 'asleep' || !here)) {
      const dist = Math.hypot(nestHere.x - p.x, nestHere.y - p.y);
      danger = nestHere.state !== 'asleep';
      text = nestText(nestHere, true);
      if (!p.dockedStationId && !this.combat.active) {
        if (dist > ENCOUNTERS.nest.wakeRange * 0.8) {
          action = 'Fly there';
          next = { kind: 'fly', to: nestHere };
        } else if (nestHere.state === 'asleep' && nestHere.secLeft <= 0) {
          action = 'Wake the nest';
          next = { kind: 'wake', to: nestHere };
        }
      }
    } else if (fortHere && (fortHere.state !== 'quiet' || (!here && !raid))) {
      const [dx, dy] = [p.x - fortHere.x, p.y - fortHere.y];
      const dist = Math.hypot(dx, dy) || 1;
      danger = fortHere.state !== 'quiet';
      text = strongholdText(fortHere, true);
      if (!p.dockedStationId && !this.combat.active) {
        const to = { id: fortHere.id, systemId: snap.currentSystemId };
        if (dist > ENCOUNTERS.stronghold.wakeRange * 0.8) {
          action = 'Fly there';
          next = { kind: 'fly', to: { ...to, x: fortHere.x + (dx / dist) * 480 - 90, y: fortHere.y + (dy / dist) * 480 } };
        } else if (fortHere.state === 'quiet' && fortHere.secLeft <= 0) {
          action = 'Attack';
          next = { kind: 'attack', to: { ...to, x: fortHere.x, y: fortHere.y } };
        }
      }
    } else if (fortAway?.systemId && !here && !this.combat.active) {
      const target = starById(snap.knownStars, fortAway.systemId);
      if (target) {
        text = `${strongholdText(fortAway, false)} ${target.name} · ${Math.hypot(target.x - star.x, target.y - star.y).toFixed(0)} LY`;
        action = 'Show on map';
        next = { kind: 'map', to: { id: fortAway.id, systemId: target.id, x: 0, y: 0 } };
      }
    } else if (nestAway && !here && !this.combat.active) {
      const target = starById(snap.knownStars, nestAway.systemId);
      if (target) {
        const ly = Math.hypot(target.x - star.x, target.y - star.y);
        text = `${nestText(nestAway, false)} ${target.name} · ${ly.toFixed(0)} LY`;
        action = 'Show on map';
        next = { kind: 'map', to: nestAway };
      }
    } else if (call && here) {
      const hull = Math.max(0, Math.ceil((call.hull / call.maxHull) * 100));
      const state = call.wave === 0 ? 'under attack' : `attack ${call.wave} of ${call.waves}`;
      const helped = call.damageDone >= call.damageNeed ? 'You helped: reward secured if it survives' : 'Fight its attackers to earn a share';
      text = `Convoy ${call.name} · hull ${hull}% · ${state}. ${helped}.`;
      if (!p.dockedStationId && !this.combat.active && Math.hypot(call.x - p.x, call.y - p.y) > 350) action = 'Fly there';
    } else if (raid && !this.combat.active) {
      ({ text, action, next } = this.raidBar(snap, raid));
      hide = raid.id;
    } else if (call && !this.combat.active) {
      const target = starById(snap.knownStars, call.systemId);
      if (target) {
        const ly = Math.hypot(target.x - star.x, target.y - star.y);
        text = `Distress call · ${target.name} · ${ly.toFixed(0)} LY · hazard ${call.hazard} · ${formatEta(call.secLeft)} left`;
        action = 'Show on map';
      }
    } else if (snap.landmark && !p.dockedStationId && !this.combat.active) {
      const bar = landmarkBar(snap, snap.landmark);
      text = bar.text + risk;
      action = bar.action;
      if (action) next = { kind: bar.kind, to: snap.landmark };
    } else if (haul && !this.combat.active) {
      text = haul.text + risk;
      action = haul.action;
      if (action) next = { kind: 'haul', to: haul.haul, step: haul.step };
    } else if (risk) {
      text = `Ambush risk ${Math.floor(p.ambushRisk * 100)}%`;
    }
    this.encounterAction = next ?? (action && call ? { kind: here ? 'fly' : 'map', to: call } : null);
    const bar = document.getElementById('encounter-bar');
    bar?.classList.toggle('hidden', !text);
    bar?.classList.toggle('danger', danger);
    this.setText('encounter-text', text);
    this.setText('btn-encounter', action);
    document.getElementById('btn-encounter')?.classList.toggle('hidden', !action);
    document.getElementById('btn-encounter-hide')?.classList.toggle('hidden', !hide && action !== 'Show on map');
    const to = this.encounterAction;
    this.hideId = hide || (to && 'id' in to.to ? (to.kind === 'haul' ? hintId(to.to, to.step) : to.to.id) : '');
    if (danger && !this.ambushWarned) this.audio.playAlert();
    this.ambushWarned = danger;
  }

  private raidBar(snap: SimStateSnapshot, raid: Raid): { text: string; action: string; next: EncounterAction } {
    const p = snap.player;
    const { star } = snap.activeSystem;
    const target = starById(snap.knownStars, raid.systemId);
    if (raid.systemId !== snap.currentSystemId) {
      const away = target ? ` in ${target.name}, ${Math.hypot(target.x - star.x, target.y - star.y).toFixed(0)} LY away` : '';
      return { text: raidText(raid, false, away), action: target ? 'Show on map' : '', next: target ? { kind: 'map', to: { id: raid.id, systemId: raid.systemId, x: 0, y: 0 } } : null };
    }
    const at = raidPlace(snap, raid);
    const far = at && !p.dockedStationId && !this.combat.active && Math.hypot(at.x - p.x, at.y - p.y) > 500;
    return { text: raidText(raid, true, '', p.dockedStationId !== null), action: far ? 'Fly there' : '', next: far ? { kind: 'fly', to: { id: raid.id, systemId: raid.systemId, x: at.x + 110, y: at.y } } : null };
  }

  private followEncounter(): void {
    const next = this.encounterAction;
    if (!next) return;
    if (next.kind === 'haul') {
      doStep(next.to, next.step, (cmd) => this.dispatch(cmd), (id) => this.showOnMap(id));
    } else if (next.kind === 'panel') {
      this.openLandmark();
    } else if (next.kind === 'fling') {
      const { star } = this.transport.getSnapshot().activeSystem;
      const { width, height } = this.renderer.getSize();
      this.setMode('archipelago');
      Object.assign(this.cam, { mapX: star.x, mapY: star.y, mapZoom: (Math.min(width, height) * 0.46) / LANDMARKS.blackHole.flingLY });
    } else if (next.kind === 'wake') {
      this.dispatch({ type: 'WAKE_NEST' });
    } else if (next.kind === 'attack') {
      this.dispatch({ type: 'ATTACK_STRONGHOLD' });
    } else if (next.kind === 'fly') {
      this.setMode('system');
      this.cameraFollow = true;
      this.dispatch({ type: 'MOVE_TO', x: next.to.x + ('level' in next.to ? 260 : 90), y: next.to.y });
    } else {
      if ('systemId' in next.to) this.showOnMap(next.to.systemId);
    }
    this.renderHud(this.transport.getSnapshot(), true);
  }

  private showOnMap(systemId: string): void {
    const snap = this.transport.getSnapshot();
    const target = starById(snap.knownStars, systemId);
    if (!target) return;
    this.closeStationModal();
    this.setMode('archipelago');
    this.selectedStarId = target.id;
    this.cam.mapX = (snap.activeSystem.star.x + target.x) / 2;
    this.cam.mapY = (snap.activeSystem.star.y + target.y) / 2;
    // Far enough out to see both.
    const { width, height } = this.renderer.getSize();
    const { star } = snap.activeSystem;
    const fit = Math.min((width * 0.8) / Math.abs(star.x - target.x), (height * 0.4) / Math.abs(star.y - target.y));
    this.cam.mapZoom = Math.max(this.renderer.minMapZoom, Math.min(this.cam.mapZoom, fit));
  }

  /** A crew on a planet far away, which can wait or be fetched. */
  private openCrewAway(confirm = false): void {
    const e = this.transport.getSnapshot().expedition;
    const body = document.getElementById('crew-body');
    if (!e || !body) return;
    const systemId = e.planetId.slice(0, e.planetId.lastIndexOf('-p'));
    const system = starById(this.transport.getSnapshot().knownStars, systemId)?.name ?? systemId;
    body.innerHTML = awayHtml(e, planetName(system, e.planetId), system, confirm);
    document.getElementById('crew-modal')?.classList.remove('hidden');
    document.getElementById('btn-rescue-crew')?.addEventListener('click', () => {
      if (!confirm) return this.openCrewAway(true);
      this.dispatch({ type: 'END_EXPEDITION' });
      document.getElementById('crew-modal')?.classList.add('hidden');
    });
  }

  private openLandmark(): void {
    this.closeMobileSheet();
    this.closeEmpireModal();
    this.landmarkOpen = true;
    this.lastLandmarkKey = '';
    document.getElementById('landmark-modal')?.classList.remove('hidden');
    this.renderLandmark(this.transport.getSnapshot());
  }

  private closeLandmark(): void {
    this.landmarkOpen = false;
    document.getElementById('landmark-modal')?.classList.add('hidden');
  }

  private renderLandmark(snap: SimStateSnapshot): void {
    if (!this.landmarkOpen) return;
    const l = snap.landmark;
    const body = document.getElementById('landmark-body');
    if (!l || !body || l.kind === 'black_hole' || snap.player.jumpTransit) return this.closeLandmark();
    const html = landmarkHtml(snap, l, escapeHtml);
    if (html === this.lastLandmarkKey) return;
    this.lastLandmarkKey = html;
    this.setText('landmark-title', l.name.toUpperCase());
    body.innerHTML = html;
    const on = (id: string, cmd: SimCommand) => body.querySelector(id)?.addEventListener('click', () => this.dispatch(cmd));
    on('#lm-give', { type: 'REPAIR_RELAY' });
    on('#lm-fuel', { type: 'TRADER_FUEL' });
    on('#lm-repair', { type: 'TRADER_REPAIR' });
    l.offers?.forEach((o, i) => on(`[data-lm-swap="${i}"]`, { type: 'TRADER_SWAP', offer: i, give: o.give, get: o.get }));
  }

  private toggleCombat(): void {
    const snap = this.transport.getSnapshot();
    if (this.combat.active) this.combat.leave();
    else if (this.mode === 'system' && !snap.player.dockedStationId && !snap.player.jumpTransit) {
      this.closeMobileSheet();
      this.closeEmpireModal();
      this.combat.enter(snap);
    }
    this.renderHud(snap, true);
  }

  /** Zooms out so weapon range fits the screen on entering combat, and back again after. */
  private fitCombatView(snap: SimStateSnapshot, k: number): void {
    if (this.combat.active && this.zoomBeforeCombat === null) {
      const { width, height } = this.renderer.getSize();
      const fit = Math.min(width, height - 160) / 2 / (Math.max(snap.stats.weaponRange, 280) + 40 + (HULLS[snap.player.hullId]?.hitLine ?? 0));
      this.zoomBeforeCombat = this.cam.sysZoom;
      this.zoomTarget = Math.max(0.5, Math.min(this.cam.sysZoom, fit));
    } else if (!this.combat.active && this.zoomBeforeCombat !== null) {
      this.zoomTarget = this.zoomBeforeCombat;
      this.zoomBeforeCombat = null;
    }
    if (this.zoomTarget === null) return;
    this.cam.sysZoom += (this.zoomTarget - this.cam.sysZoom) * k;
    if (Math.abs(this.cam.sysZoom - this.zoomTarget) < 0.005) this.zoomTarget = null;
  }

  private renderCombatButton(snap: SimStateSnapshot): void {
    const btn = document.getElementById('btn-combat');
    if (!btn) return;
    const p = snap.player;
    const drones = snap.activeSystem.drones;
    const usable = this.mode === 'system' && !p.dockedStationId && !p.jumpTransit && !this.mobileSheet && !this.empireModalOpen;
    const heavy = isHeavy(p.hullId); // which is steered from there without a fight too
    btn.classList.toggle('hidden', !this.combat.active && !(usable && (heavy || drones.length > 0)));
    const hunted = drones.some((d) => Math.hypot(d.x - p.x, d.y - p.y) <= d.aggroRange);
    btn.classList.toggle('alert', !this.combat.active && (hunted || p.hitDelay > 0));
    const key = window.matchMedia('(pointer: coarse)').matches ? '' : ' [F]';
    btn.textContent = `${heavy ? (this.combat.active ? 'Leave helm' : 'Helm') : this.combat.active ? 'Leave combat' : 'Combat'}${key}`;
  }

  /** Sounds for the ship's own shots and for hits it takes. */
  private playCombatCues(snap: SimStateSnapshot): void {
    const p = snap.player;
    const health = p.hull + p.shield;
    // A lance burns without a pause, so it hums while it heats up.
    const lance = p.weaponHeat > this.combatCue.heat && snap.stats.guns?.some((g) => g.type === 'lance');
    const now = performance.now();
    if (this.combat.active && lance && now - this.combatCue.hum > 110) {
      this.audio.playLance(p.lanceFocus);
      this.combatCue.hum = now;
    }
    if (this.combat.active && p.weaponCooldown > this.combatCue.cooldown + 0.01) this.audio.playShot();
    if (p.hitDelay > 0 && health < this.combatCue.health - 2) {
      this.audio.playHit();
      this.buzz(15);
    }
    this.combatCue = { ...this.combatCue, cooldown: p.weaponCooldown, health, heat: p.weaponHeat };
  }

  /** Shows the station, or the deck of a flying factory that is not docked. */
  private openDeck(): void {
    this.deckOpen = !this.transport.getSnapshot().player.dockedStationId;
    this.stationModalManuallyClosed = false;
    this.closeMobileSheet();
    this.lastModalKey = '';
    this.renderHud(this.transport.getSnapshot(), true);
  }

  /** What to say about a big ship that waits, and what its owner can do with it from here. */
  private vesselText(snap: SimStateSnapshot, v: Vessel): { title: string; sub: string; act?: { label: string; cmd: SimCommand } } {
    const p = snap.player;
    const name = HULLS[v.hullId]?.name ?? 'Ship';
    const sub = v.stationId ? 'Moored' : 'Waiting, with nobody aboard';
    const mine = v.ownerId === (snap.multiplayer?.playerId ?? v.ownerId);
    if (v.siteId) {
      const missing = v.missing ?? {};
      const wants = listGoods(missing);
      const may = (mine || v.open) && canGive(snap, missing);
      return {
        title: `${mine ? 'Your' : `${v.callsign}'s`} ${name}, being built`,
        sub: `${STAGE_NAMES[v.stage ?? 0] ?? ''}${wants ? `, needs ${wants}` : ''}`,
        act: may ? { label: 'Give What I Have', cmd: { type: 'GIVE_PARTS', siteId: v.siteId, ownerId: v.ownerId } } : undefined,
      };
    }
    if (!mine) return { title: `${v.callsign}'s ${name}`, sub };
    if (v.crippled) {
      const by = v.stationId ? p.dockedStationId === v.stationId : Math.hypot(v.x - p.x, v.y - p.y) < BOARD_REACH;
      const go = v.stationId ? ({ type: 'DOCK', targetId: v.stationId } as SimCommand) : ({ type: 'MOVE_TO', x: v.x + 60, y: v.y } as SimCommand);
      const act = by ? { label: 'Repair', cmd: { type: 'REPAIR_SHIP', shipId: v.shipId } as SimCommand } : { label: 'Go to It', cmd: go };
      return { title: `Your ${name}`, sub: 'Crippled', act };
    }
    const near = v.stationId ? p.dockedStationId === v.stationId : Math.hypot(v.x - p.x, v.y - p.y) < BOARD_REACH;
    const act = near
      ? { label: 'Board', cmd: { type: 'BOARD_SHIP', shipId: v.shipId } as SimCommand }
      : v.stationId
        ? { label: 'Dock to Board', cmd: { type: 'DOCK', targetId: v.stationId } as SimCommand }
        : { label: 'Fly There', cmd: { type: 'MOVE_TO', x: v.x + 60, y: v.y } as SimCommand };
    return { title: `Your ${name}`, sub, act };
  }

  /** The same for a friend's ship that takes guests. */
  private hostText(snap: SimStateSnapshot, host: RemotePeerState): { title: string; sub: string; act?: { label: string; cmd: SimCommand } } {
    const title = `${host.callsign}'s ${HULLS[host.hullId].name}`;
    if (isHeavy(snap.player.hullId)) return { title, sub: 'Your ship is too big to dock with it' };
    return { title, sub: `Takes ${docksOf(host.hullId)} guests by invitation`, act: { label: 'Dock Aboard', cmd: { type: 'DOCK', targetId: aboardId(host.playerId) } } };
  }

  private syncManualThrust(): void {
    let x = 0;
    let y = 0;
    if (this.keysPressed.has('w') || this.keysPressed.has('arrowup')) y -= 1;
    if (this.keysPressed.has('s') || this.keysPressed.has('arrowdown')) y += 1;
    if (this.keysPressed.has('a') || this.keysPressed.has('arrowleft')) x -= 1;
    if (this.keysPressed.has('d') || this.keysPressed.has('arrowright')) x += 1;
    if (x === this.lastManualThrust.x && y === this.lastManualThrust.y) return;
    this.lastManualThrust = { x, y };
    if (!x && !y && this.combat.active && isHeavy(this.transport.getSnapshot().player.hullId)) return; // at the helm it holds its course
    this.dispatch({ type: 'MANUAL_THRUST', x, y });
  }

  private openEmpireModal(tab?: EmpireUiState['tab']): void {
    this.combat.leave();
    if (tab) this.empireState.tab = tab;
    this.confirmRecycleStructId = null;
    this.empireModalOpen = true;
    this.closeMobileSheet();
    document.getElementById('empire-modal')?.classList.remove('hidden');
    this.lastEmpireKey = '';
    this.syncBottomNavState();
    this.renderEmpireModal(this.transport.getSnapshot(), true);
  }

  private toggleEmpireModal(): void {
    if (this.empireModalOpen) this.closeEmpireModal();
    else this.openEmpireModal();
  }

  private closeEmpireModal(): void {
    if (!this.empireModalOpen) return;
    this.empireModalOpen = false;
    this.empireState.scrapShipId = null;
    this.empireState.jobShipId = null;
    this.empireState.confirmLetGo = null;
    this.empireState.confirmMonument = null;
    document.getElementById('empire-modal')?.classList.add('hidden');
    this.syncBottomNavState();
  }

  private modelsWait = false; // pictures of monuments are still to be drawn

  private openPlanet(planetId: string, monument?: string): void {
    this.closeEmpireModal();
    this.closeMobileSheet();
    this.planetScreen.open(planetId, monument);
  }

  private openMpModal(): void {
    this.combat.leave();
    this.mpModalOpen = true;
    this.mpState.resetArmed = false;
    document.getElementById('mp-modal')?.classList.remove('hidden');
    this.renderMpModal(true);
  }

  private closeMpModal(): void {
    this.mpModalOpen = false;
    this.mpState.resetArmed = false;
    this.mpState.deleteOpen = false;
    Object.assign(this.mpState.account, newAccountUiState());
    document.getElementById('mp-modal')?.classList.add('hidden');
  }

  private toggleCommsDrawer(): void {
    this.commsOpen = !this.commsOpen;
    document.getElementById('comms-drawer')?.classList.toggle('hidden', !this.commsOpen);
    if (this.commsOpen) {
      this.lastCommsKey = '';
      this.renderCommsDrawer(this.transport.getSnapshot(), true);
    }
  }

  private toggleMobileSheet(target: Exclude<MobileSheetMode, null>): void {
    if (this.mobileSheet === target) {
      this.closeMobileSheet();
      return;
    }
    this.mobileSheet = target;
    this.mpState.resetArmed = false;
    this.lastSheetKey = '';
    this.syncBottomNavState();
    this.renderMobileSheet(this.transport.getSnapshot(), true);
  }

  private closeMobileSheet(): void {
    if (!this.mobileSheet) return;
    this.mobileSheet = null;
    this.mpState.resetArmed = false;
    document.getElementById('mobile-sheet-backdrop')?.classList.add('hidden');
    this.syncBottomNavState();
  }

  private syncBottomNavState(): void {
    document.getElementById('nav-system')?.classList.toggle('active', !this.mobileSheet && !this.empireModalOpen && this.mode === 'system');
    document.getElementById('nav-map')?.classList.toggle('active', !this.mobileSheet && !this.empireModalOpen && this.mode === 'archipelago');
    document.getElementById('nav-contacts')?.classList.toggle('active', this.mobileSheet === 'contacts');
    document.getElementById('nav-empire')?.classList.toggle('active', this.empireModalOpen);
    document.getElementById('nav-ship')?.classList.toggle('active', this.mobileSheet === 'ship');
  }

  private setMode(next: ViewMode): void {
    if (next !== 'system') this.combat.leave();
    this.mode = next;
    const snap = this.transport.getSnapshot();
    document.getElementById('btn-view-system')?.classList.toggle('active', next === 'system');
    document.getElementById('btn-view-map')?.classList.toggle('active', next === 'archipelago');
    this.syncBottomNavState();

    const isNarrow = window.innerWidth <= 900;
    if (next === 'archipelago') {
      // Near home the map leaves room for Cradle; further out it opens on the ship.
      const lean = snap.activeSystem.star.distanceLY > 60 ? 1 : 0.45;
      this.cam.mapX = snap.activeSystem.star.x * lean + (isNarrow ? 0 : 3.5);
      this.cam.mapY = snap.activeSystem.star.y * lean + (isNarrow ? 2 : 2.5);
      this.cam.mapZoom = isNarrow ? 5.6 : 7.8;
      if (!this.selectedStarId) this.selectedStarId = snap.currentSystemId;
    } else {
      this.cameraFollow = true;
      this.cam.sysX = snap.player.x;
      this.cam.sysY = snap.player.y;
      this.cam.sysZoom = Math.max(0.72, this.cam.sysZoom);
    }
    this.renderHud(snap, true);
  }

  private handleLeftClick(canvas: HTMLCanvasElement, e: MouseEvent, touch = false): void {
    const rect = canvas.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const snap = this.transport.getSnapshot();

    if (this.mode === 'system') {
      if (snap.player.jumpTransit) return;
      const world = this.renderer.screenToSystem(sx, sy, this.cam);
      const hit = this.renderer.hitTestSystem(world.x, world.y, snap, this.cam);
      if (hit) {
        this.dispatch({ type: 'SELECT_TARGET', targetId: hit.id });
      } else {
        this.dispatch({ type: 'SELECT_TARGET', targetId: null });
        // A stray tap must not undock the ship or cancel a jump that is charging.
        if (touch && !snap.player.dockedStationId && !snap.player.jumpSpool) this.issueContextOrder(null, world.x, world.y);
      }
      this.renderHud(this.transport.getSnapshot(), true);
    } else {
      const mPos = this.renderer.screenToMap(sx, sy, this.cam);
      const hit = this.renderer.hitTestMap(mPos.x, mPos.y, snap, this.cam);
      if (this.pickingPath && this.selectedStarId) {
        if (hit) this.pickStop(snap, hit.id);
      } else this.selectedStarId = hit?.id ?? null;
      this.renderHud(snap, true);
    }
  }

  private issueContextOrder(hit: { id: string; kind: string } | null, wx: number, wy: number): void {
    this.cameraFollow = true;
    if (!hit) {
      this.dispatch({ type: 'MOVE_TO', x: wx, y: wy });
    } else if (hit.kind === 'asteroid') {
      this.dispatch({ type: 'MINE', targetId: hit.id });
    } else if (hit.kind === 'station' || hit.kind === 'structure') {
      this.dispatch({ type: 'DOCK', targetId: hit.id });
    } else if (hit.kind === 'drone') {
      this.engage(hit.id);
    } else if (hit.kind === 'wreck' || hit.kind === 'derelict') {
      this.dispatch({ type: 'SALVAGE', targetId: hit.id });
    } else if (hit.kind === 'planet') {
      this.dispatch(orbitPlanet(this.transport.getSnapshot(), hit.id));
    }
  }

  private handleRightClick(canvas: HTMLCanvasElement, e: MouseEvent): void {
    const rect = canvas.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const snap = this.transport.getSnapshot();

    if (this.mode === 'system') {
      if (snap.player.jumpTransit) return;
      const world = this.renderer.screenToSystem(sx, sy, this.cam);
      const hit = this.renderer.hitTestSystem(world.x, world.y, snap, this.cam);
      this.issueContextOrder(hit, world.x, world.y);
      this.renderHud(this.transport.getSnapshot(), true);
    } else {
      const mPos = this.renderer.screenToMap(sx, sy, this.cam);
      const hit = this.renderer.hitTestMap(mPos.x, mPos.y, snap, this.cam);
      if (!this.pickingPath && hit && hit.id !== snap.currentSystemId) {
        this.selectedStarId = hit.id;
        this.requestJump(hit.id);
        this.renderHud(this.transport.getSnapshot(), true);
      }
    }
  }

  private handleDoubleClick(canvas: HTMLCanvasElement, e: MouseEvent): void {
    const rect = canvas.getBoundingClientRect();
    const sx = e.clientX - rect.left;
    const sy = e.clientY - rect.top;
    const snap = this.transport.getSnapshot();

    if (this.mode === 'system') {
      if (snap.player.jumpTransit) return;
      const world = this.renderer.screenToSystem(sx, sy, this.cam);
      const hit = this.renderer.hitTestSystem(world.x, world.y, snap, this.cam);
      this.issueContextOrder(hit, world.x, world.y);
    } else {
      const mPos = this.renderer.screenToMap(sx, sy, this.cam);
      const hit = this.renderer.hitTestMap(mPos.x, mPos.y, snap, this.cam);
      if (!this.pickingPath && hit && hit.id !== snap.currentSystemId) {
        this.selectedStarId = hit.id;
        if (this.requestJump(hit.id)) this.setMode('system');
        return;
      }
    }
    this.renderHud(this.transport.getSnapshot(), true);
  }

  private loop = (now: number): void => {
    if (this.graphics.frame(now, now - this.lastFrameTime)) this.applyGraphics();
    const dt = Math.min(0.08, (now - this.lastFrameTime) / 1000);
    this.lastFrameTime = now;

    // Solo waits behind the start screen.
    if (!this.start.open || this.transport.mode === 'multiplayer') this.transport.step(dt);
    const snap = this.transport.getSnapshot();
    this.combat.update(snap, now);
    this.playCombatCues(snap);

    if (this.mode === 'system' && !this.isDragging && this.cameraFollow) {
      const followK = 1 - Math.exp(-6.5 * dt);
      this.fitCombatView(snap, followK);
      // In combat on a touch screen the ship sits higher, clear of the thumbsticks.
      const lift = this.combat.active && window.matchMedia('(pointer: coarse)').matches ? 70 / this.cam.sysZoom : 0;
      this.cam.sysX += (snap.player.x - this.cam.sysX) * followK;
      this.cam.sysY += (snap.player.y + lift - this.cam.sysY) * followK;
    }

    // Dock transition cue
    const isDocked = Boolean(snap.player.dockedStationId);
    if (isDocked && !this.wasDocked) {
      this.stationModalManuallyClosed = false;
      this.closeMobileSheet();
      this.closeEmpireModal();
      this.lastModalKey = '';
      this.audio.playDock();
      this.buzz(14);
      this.transport.save?.();
    }
    this.wasDocked = isDocked;

    // Lightspeed arrival cue + Wake Lock lifecycle
    const inTransit = Boolean(snap.player.jumpTransit);
    if (inTransit !== this.wasInTransit) {
      void this.updateWakeLock(inTransit);
      if (!inTransit && this.wasInTransit) {
        this.audio.playJumpArrive();
        this.buzz(18);
      }
      this.wasInTransit = inTransit;
    }

    // Subtle hazard alert SFX (throttled)
    if (snap.player.hazardDamageRate > 0 && now - this.lastHazardSoundAt > 3000) {
      this.lastHazardSoundAt = now;
      this.audio.playHazard();
    }

    if (this.toastTimer > 0) {
      this.toastTimer = Math.max(0, this.toastTimer - dt);
      if (this.toastTimer === 0) {
        document.getElementById('mobile-toast')?.classList.add('hidden');
      }
    }

    if (snap.worldSeed !== this.bookmarkSeed) {
      this.bookmarkSeed = snap.worldSeed;
      this.bookmarks = loadBookmarks(snap.worldSeed);
      this.routeTargetId = null;
    }
    if (this.via.length > 0 && inTransit) {
      // Relays already on this trip need no visit after it.
      const transit = snap.player.jumpTransit!;
      const passed = [transit.targetSystemId, ...(transit.stops ?? []).map((s) => s.systemId)];
      this.via = this.via.filter((id) => !passed.includes(id));
    }
    if (this.routeTargetId && inTransit) {
      // A stop on the way is not where the pilot is going.
      if (snap.player.jumpTransit?.targetSystemId === this.routeTargetId) this.routeTargetId = null;
      else this.selectedStarId = this.routeTargetId;
    }
    if (this.mode === 'archipelago') this.routeTo(snap);
    this.renderer.route = this.mode === 'archipelago' ? (roadAhead(snap)?.stars ?? this.route.stars) : [];
    this.renderer.via = this.via;
    this.renderer.bookmarks = this.bookmarks;
    this.planetScreen.animate(now);
    if (this.modelsWait) this.paintMonuments();
    this.renderer.render(snap, this.mode, this.cam, this.selectedStarId, this.pickingPath ? null : this.hoveredStarId, this.combat.active ? this.combat.angle : null);

    this.icons.update(this.renderer.art);
    this.uiAccumulator += dt;
    if (this.uiAccumulator >= 0.12) {
      this.uiAccumulator = 0;
      this.renderHud(snap, false);
    }
    paintYard(this.renderer.art); // after the HUD, which may just have made a new canvas

    requestAnimationFrame(this.loop);
  };

  private getDockedInfo(snap: SimStateSnapshot): {
    id: string;
    name: string;
    hasMarket: boolean;
    hasShipyard: boolean;
    isCore: boolean;
    ownerCallsign?: string;
    hasJumpRelay?: boolean;
    /** A ship that takes guests, instead of a station. */
    deck?: boolean;
  } | null {
    const id = snap.player.dockedStationId;
    const none = { hasMarket: false, hasShipyard: false, isCore: false, deck: true };
    if (!id) {
      const own = this.deckOpen && !snap.player.jumpTransit && HULLS[snap.player.hullId]?.hangar;
      return own ? { id: 'deck', name: `Your ${HULLS[snap.player.hullId].name}`, ...none } : null;
    }
    const captain = captainOf(snap, id);
    // A captain who is offline is not in sight, but their guests must still be able to leave.
    if (isAboard(snap.player))
      return snap.player.jumpTransit ? null : { id, name: captain ? `${captain.callsign}'s ${HULLS[captain.hullId]?.name ?? 'Ship'}` : 'A friend’s ship', ...none };
    const core = snap.activeSystem.stations.find((s) => s.id === id);
    if (core) {
      return { id: core.id, name: core.name, hasMarket: true, hasShipyard: true, isCore: true };
    }
    const shared = snap.multiplayer?.sharedStructures?.find((s) => s.id === id);
    if (shared) {
      return {
        id: shared.id,
        name: shared.name,
        hasMarket: shared.hasMarket,
        hasShipyard: shared.hasShipyard,
        isCore: false,
        ownerCallsign: shared.ownerCallsign,
        hasJumpRelay: shared.hasJumpRelay,
      };
    }
    const own = snap.structures.find((s) => s.id === id);
    if (own) {
      return {
        id: own.id,
        name: own.name,
        hasMarket: own.hasMarket,
        hasShipyard: own.hasShipyard,
        isCore: false,
        hasJumpRelay: own.hasJumpRelay,
      };
    }
    return null;
  }

  private renderHud(snap: SimStateSnapshot, forceLists: boolean): void {
    const star = snap.activeSystem.star;
    const p = snap.player;
    const stats = snap.stats;
    const transit = p.jumpTransit;
    const isMp = this.transport.mode === 'multiplayer';
    const isNarrow = window.innerWidth <= 900;

    // Mode pill & Solo-only clock controls
    const modePill = document.getElementById('btn-mode-pill');
    if (modePill) {
      if (!isMp) {
        modePill.textContent = 'SOLO';
        modePill.className = 'vw-mode-pill mode-solo';
      } else if (this.combatSecondsLeft() > 0) {
        modePill.textContent = `${isNarrow ? 'COMBAT' : 'IN COMBAT'} · ${this.combatSecondsLeft()}s`;
        modePill.className = 'vw-mode-pill mode-warn';
      } else if (this.transport.connectionState === 'connected') {
        modePill.textContent = `LIVE · ${this.transport.rttMs ?? '--'}ms`;
        modePill.className = 'vw-mode-pill mode-live';
      } else {
        modePill.textContent = isNarrow ? 'SYNC' : this.transport.connectionState.toUpperCase();
        modePill.className = 'vw-mode-pill mode-warn';
      }
    }
    document.getElementById('btn-speed')?.classList.toggle('hidden', isMp);
    document.getElementById('btn-pause')?.classList.toggle('hidden', isMp);
    document.getElementById('btn-mob-speed')?.classList.toggle('hidden', isMp);

    // Topbar location
    if (transit) {
      this.setText('hud-system-name', `→ ${transit.targetSystemName}`);
      this.setText('hud-cluster-meta', `${transit.fromSystemName} → ${transit.targetClusterName}`);
    } else {
      this.setText('hud-system-name', star.name);
      this.setText('hud-cluster-meta', `${star.clusterName} · ${star.distanceLY.toFixed(1)} LY`);
    }

    const badge = document.getElementById('hud-security-badge');
    const isShort = window.innerWidth <= 1100;
    if (badge) {
      if (transit) {
        badge.textContent = transit.isRelayJump
          ? isShort
            ? 'RLY'
            : 'RELAY TRANSIT'
          : transit.isGulfCrossing
            ? isShort
              ? 'GULF'
              : 'VOID GULF TRANSIT'
            : isShort
              ? 'SLIP'
              : 'LIGHTSPEED';
        badge.className = transit.isGulfCrossing ? 'vw-badge badge-warn' : 'vw-badge badge-safe';
      } else if (star.security === 'CORE') {
        badge.textContent = isShort ? 'CORE' : 'CORE SAFE';
        badge.className = 'vw-badge badge-safe';
      } else if (star.security === 'FRONTIER') {
        badge.textContent = isShort ? `H${star.hazardLevel}` : `FRONTIER · H${star.hazardLevel} ${star.hazardType}`;
        badge.className = 'vw-badge badge-warn';
      } else {
        badge.textContent = isShort ? `H${star.hazardLevel}` : `DEEP VOID · H${star.hazardLevel} ${star.hazardType.replace('_', ' ')}`;
        badge.className = 'vw-badge badge-danger';
      }
    }

    const crText = `${Math.floor(p.credits).toLocaleString()} cr`;
    this.setText('hud-credits', crText);
    this.setText('hud-cargo', `${snap.cargoUsed.toFixed(0)} / ${stats.cargoCapacity} m³`);
    this.setText('hud-fuel', `${Math.floor(p.fuel)} / ${stats.maxFuel}`);

    this.setText('mob-credits', crText);
    this.setText('mob-fuel', `${Math.floor(p.fuel)}F`);
    this.setText('mob-cargo', `${snap.cargoUsed.toFixed(0)}/${stats.cargoCapacity}`);
    this.setText('btn-mob-speed', `${snap.timeScale}x`);
    this.setText('btn-speed', `${snap.timeScale}x`);
    this.setText('btn-pause', snap.paused ? 'Resume' : 'Pause');

    const hazardBanner = document.getElementById('hazard-banner');
    if (hazardBanner) {
      if (p.hazardDamageRate > 0) {
        hazardBanner.classList.remove('hidden');
        hazardBanner.textContent = `⚠ ${star.hazardType.replace('_', ' ')} TIER ${star.hazardLevel} — SHIELD -${p.hazardDamageRate.toFixed(0)}/s`;
      } else {
        hazardBanner.classList.add('hidden');
      }
    }

    this.renderEncounterBar(snap);
    this.renderLandmark(snap);

    const jumpBanner = document.getElementById('jump-banner');
    if (jumpBanner) {
      if (p.jumpSpool) {
        jumpBanner.classList.remove('hidden');
        const target = starById(snap.knownStars, p.jumpSpool?.targetSystemId);
        this.setText(
          'jump-banner-text',
          `${p.jumpSpool.isRelayJump ? '[RELAY] ' : ''}Igniting Drive → ${target?.name ?? 'Target'} (${Math.max(0, p.jumpSpool.remaining).toFixed(1)}s)`,
        );
        const pct = Math.max(0, Math.min(100, (1 - p.jumpSpool.remaining / p.jumpSpool.duration) * 100));
        const fill = document.getElementById('jump-progress-fill');
        if (fill) fill.style.width = `${pct}%`;
      } else {
        jumpBanner.classList.add('hidden');
      }
    }

    const transitOverlay = document.getElementById('transit-overlay');
    if (transitOverlay) {
      if (transit && this.mode === 'system') {
        transitOverlay.classList.remove('hidden');
        transitOverlay.classList.toggle('gulf-mode', transit.isGulfCrossing);
        const progress = Math.max(0, Math.min(1, transit.elapsed / transit.duration));
        const etaSec = Math.max(0, (transit.duration - transit.elapsed) / Math.max(0.5, snap.timeScale));
        const distRemaining = Math.max(0, transit.distanceLY * (1 - progress));
        const velLY = (transit.distanceLY / transit.duration) * snap.timeScale;

        const modeEl = document.getElementById('transit-mode-label');
        if (modeEl) {
          modeEl.textContent = transit.isRelayJump
            ? 'JUMP RELAY HIGHWAY'
            : transit.isGulfCrossing
              ? 'VOID GULF CROSSING'
              : 'LIGHTSPEED TRANSIT';
          modeEl.className = `vw-section-label ${transit.isGulfCrossing && !transit.isRelayJump ? 'text-amber' : 'text-teal'}`;
        }
        const ahead = roadAhead(snap);
        document.getElementById('btn-transit-stop')?.classList.toggle('hidden', !ahead);
        this.setText('transit-eta-val', `ETA ${formatEta(ahead ? ahead.seconds / Math.max(0.5, snap.timeScale) : etaSec)}`);
        this.setText(
          'transit-route-line',
          `${transit.fromSystemName}  →  ${transit.targetSystemName} ${ahead ? ` →  ${ahead.stars.length > 2 ? `${ahead.stars.length - 2} more  →  ` : ''}${ahead.stars[ahead.stars.length - 1].name}` : `(${transit.targetClusterName})`}`,
        );
        this.setText('transit-dist-meta', `${distRemaining.toFixed(1)} / ${transit.distanceLY.toFixed(1)} LY left`);
        this.setText('transit-vel-meta', `${velLY.toFixed(2)} LY/s`);
        const fill = document.getElementById('transit-progress-fill');
        if (fill) {
          fill.style.width = `${(progress * 100).toFixed(1)}%`;
          fill.className = `vw-bar-fill ${transit.isGulfCrossing && !transit.isRelayJump ? 'fill-amber' : 'fill-teal'}`;
        }
      } else {
        transitOverlay.classList.add('hidden');
      }
    }

    // Vitals strip
    this.setText('hud-hull-name', HULLS[p.hullId].name);
    let orderLabel = p.dockedStationId ? 'DOCKED' : p.order.type.replace('_', ' ');
    if (transit) {
      const etaSec = Math.max(0, (transit.duration - transit.elapsed) / Math.max(0.5, snap.timeScale));
      orderLabel = `TRANSIT · ${formatEta(etaSec)}`;
    } else if (snap.activeMiningEstimate) {
      const est = snap.activeMiningEstimate;
      if (est.unitsToFillCargo <= 0) orderLabel = 'CARGO FULL';
      else if (est.depletesBeforeFull) orderLabel = `MINE · VEIN ${formatEta(est.secondsToDeplete / snap.timeScale)}`;
      else orderLabel = `MINE · FULL ${formatEta(est.secondsToFull / snap.timeScale)}`;
    }
    this.setText('hud-order-status', orderLabel);
    this.setText('hud-shield-val', `${Math.ceil(p.shield)}/${Math.ceil(stats.maxShield)}`);
    this.setText('hud-hull-val', `${Math.ceil(p.hull)}/${stats.maxHull}`);
    this.setText('hud-range-val', `${stats.jumpRangeLY.toFixed(1)} LY · H${stats.hazardRating}`);

    const shieldBar = document.getElementById('hud-shield-bar');
    if (shieldBar) shieldBar.style.width = `${(p.shield / Math.max(1, stats.maxShield)) * 100}%`;
    const hullBar = document.getElementById('hud-hull-bar');
    if (hullBar) {
      const hpPct = (p.hull / Math.max(1, stats.maxHull)) * 100;
      hullBar.style.width = `${hpPct}%`;
      hullBar.className = `vw-bar-fill ${hpPct < 35 ? 'fill-danger' : 'fill-amber'}`;
    }

    this.renderCombatButton(snap);
    const deck = !p.dockedStationId && !transit && Boolean(HULLS[p.hullId]?.hangar);
    document.getElementById('btn-open-station')?.classList.toggle('hidden', !p.dockedStationId && !deck);
    this.setText('btn-open-station', deck || isAboard(p) ? 'Deck' : 'Station');
    const showStop = !p.dockedStationId && !transit && (p.order.type !== 'IDLE' || !isNarrow);
    document.getElementById('btn-stop-ship')?.classList.toggle('hidden', !showStop);

    const latestEv = snap.events[0];
    if (latestEv && latestEv.id !== this.lastToastEventId) {
      this.lastToastEventId = latestEv.id;
      this.showToast(latestEv.message, latestEv.severity);
    }
    const notice = snap.multiplayer?.notices?.at(-1)?.atMs ?? 0;
    document.body.classList.toggle('vw-has-notice', notice > 0);
    if (notice > this.lastNoticeMs && !this.commsOpen) this.showToast(`You have a message from the server's operator. ${isNarrow ? 'Press Ship, then Comms' : 'Press Comms'} to read it.`, 'warn');
    this.lastNoticeMs = Math.max(this.lastNoticeMs, notice);

    // Milestones (escaped)
    const mKey = snap.milestones.map((m) => (m.done ? '1' : '0')).join('');
    if (forceLists || mKey !== this.lastMilestonesKey) {
      this.lastMilestonesKey = mKey;
      const mList = document.getElementById('milestones-list');
      if (mList) {
        mList.innerHTML = snap.milestones
          .map(
            (m) =>
              `<li class="${m.done ? 'done' : ''}"><span class="vw-check">${m.done ? '✓' : ''}</span><span>${escapeHtml(m.label)}</span></li>`,
          )
          .join('');
      }
    }

    // Telemetry feed (escaped)
    const evKey = snap.events.slice(0, 5).map((e) => e.id).join(',');
    if (forceLists || evKey !== this.lastEventsKey) {
      this.lastEventsKey = evKey;
      const tList = document.getElementById('telemetry-list');
      if (tList) {
        tList.innerHTML = snap.events
          .slice(0, 5)
          .map((ev) => `<li class="sev-${escapeHtml(ev.severity)}">${escapeHtml(ev.message)}</li>`)
          .join('');
      }
    }

    this.renderInspector(snap, forceLists);
    this.renderContactsList(snap, forceLists);
    this.renderCargoMini(snap, forceLists);
    this.renderTapActionBar(snap, forceLists);
    if (this.mobileSheet) this.renderMobileSheet(snap, forceLists);
    if (this.empireModalOpen) this.renderEmpireModal(snap, forceLists);
    if (this.commsOpen) this.renderCommsDrawer(snap, forceLists);
    this.planetScreen.update(snap);
    const trip = snap.expedition;
    document.getElementById('btn-rover')?.classList.toggle('hidden', !trip || this.planetScreen.isOpen);
    this.setText('btn-rover', trip?.waitHours ? `Crew waiting: ${waitText(trip)}` : trip?.crew ? 'Crew on the ground' : 'Rover on the ground');
    if (!trip?.waitHours) document.getElementById('crew-modal')?.classList.add('hidden');
    const waiting = snap.outposts.some((o) => o.event || o.governor?.agenda?.length);
    for (const id of ['btn-empire', 'nav-empire']) document.getElementById(id)?.classList.toggle('vw-has-alert', waiting);
    this.renderStationModal(snap, forceLists);
  }

  /** The pictures in the Empire's list of monuments, until each is drawn. */
  private paintMonuments(): void {
    const body = document.getElementById('empire-modal-body');
    this.modelsWait = this.empireModalOpen && Boolean(body) && paintModels(body!, this.renderer.art, TOWN_LOOKS['Rocky Barren']);
  }

  private renderEmpireModal(snap: SimStateSnapshot, force: boolean): void {
    const body = document.getElementById('empire-modal-body');
    if (!body) return;
    this.setText('empire-credits', `${Math.floor(snap.player.credits).toLocaleString()} cr`);

    const mp = snap.multiplayer;
    const ownedShared = mp ? mp.sharedStructures.filter((s) => s.ownerId === mp.playerId) : [];
    const key = JSON.stringify({
      tab: this.empireState.tab,
      brush: this.empireState.selectedBrush,
      edit: this.empireState.editingStructureId,
      confirmDecomm: this.empireState.confirmDecommStructId,
      monument: this.empireState.tab === 'monuments' ? [this.empireState.confirmMonument, snap.monuments, snap.player.cargo, snap.warehouses[snap.currentSystemId], snap.expedition?.planetId] : null,
      scrap: this.empireState.scrapShipId,
      job: this.empireState.jobShipId,
      hire: this.empireState.hiringFor,
      letGo: this.empireState.confirmLetGo,
      lost: snap.holdings.lost,
      hive: this.empireState.tab === 'summary' ? [snap.strongholds?.map((s) => s.id + s.clues), snap.raids?.peaceHours] : null,
      council: this.empireState.council,
      hold: this.empireState.scrapShipId ? snap.player.cargo : null,
      grid: this.empireState.draftGrid,
      cr: Math.floor(snap.player.credits),
      sys: snap.currentSystemId,
      op: snap.outposts.map((o) => `${o.id}:${o.tier}:${o.extractorLevel}:${o.refineryLevel}:${o.defenseLevel}:${o.stage}:${o.works?.levels}:${o.roads?.length}:${JSON.stringify(o.project ?? '')}:${Math.floor(o.population)}:${Math.floor(o.morale)}:${o.event?.id ?? ''}:${Math.floor((o.event?.secLeft ?? 0) / 60)}:${o.boostSec > 0}:${o.margin ?? 0}:${o.governor ? `${o.governor.type}:${o.governor.agenda}:${o.governor.missed}:${Math.floor(o.governor.since * 1440)}` : ''}:${Math.floor(o.neglect ?? 0)}:${o.noParts}:${o.noLeader}:${o.standIn}:${Object.values(o.delivery ?? {})}:${Object.keys(o.supplied ?? {})}:${Object.values(o.short ?? {})}:${o.hex ?? ''}:${Object.values(o.storage).join(',')}`),
      st: snap.structures.map((s) => `${s.id}:${Math.round(s.shield)}:${s.storageCapacity}:${getStorageUsed(s.storage)}`),
      res: snap.unlockedResearch,
      rq: this.empireState.tab === 'research' ? researchKey(snap) : null,
      fl: snap.fleetShips.map((f) => `${f.id}:${f.state}:${Math.round(f.cycleProgress * 10)}:${getStorageUsed(f.cargo)}`),
      sh: ownedShared.map((s) => `${s.id}:${s.accessMode}:${s.tollCredits}`),
      dock: snap.player.dockedStationId,
      role: this.empireState.fleetRole,
      fHome: this.empireState.fleetHomeId,
      fTgt: this.empireState.fleetTargetId,
      fRes: this.empireState.fleetResource,
    });
    if (!force && (key === this.lastEmpireKey || isPicking(body))) return;
    this.lastEmpireKey = key;

    const relayAccessHtml =
      this.transport.mode === 'multiplayer' && ownedShared.length > 0 && this.empireState.tab === 'summary'
        ? `<div class="vw-card">
            <div class="vw-card-title">Multiplayer Relay &amp; Station Access</div>
            ${ownedShared
              .map(
                (s) => `
                <div class="vw-list-row">
                  <div>
                    <strong>${escapeHtml(s.name)}</strong>
                    <div class="vw-mono-dim">${escapeHtml(s.accessMode)} · Toll ${s.tollCredits} cr</div>
                  </div>
                  <div class="vw-btn-row">
                    <input type="number" min="0" max="50000" value="${s.tollCredits}" class="vw-input" style="width:74px" data-mp-toll-input="${escapeHtml(s.id)}" />
                    <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-mp-access-toggle="${escapeHtml(s.id)}" data-mode="${s.accessMode}">Set Toll</button>
                    <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-mp-access-toggle="${escapeHtml(s.id)}" data-mode="${s.accessMode === 'PUBLIC' ? 'PRIVATE' : 'PUBLIC'}">
                      Set ${s.accessMode === 'PUBLIC' ? 'PRIVATE' : 'PUBLIC'}
                    </button>
                  </div>
                </div>`,
              )
              .join('')}
          </div>`
        : '';

    const restoreInputs = keepInputs(body);
    body.innerHTML = renderEmpireBodyHtml(snap, this.empireState) + relayAccessHtml;
    bindEmpireEvents(
      body,
      snap,
      this.empireState,
      (cmd) => {
        this.dispatch(cmd);
        this.buzz(8);
        this.lastEmpireKey = '';
      },
      () => {
        this.lastEmpireKey = '';
        this.renderEmpireModal(this.transport.getSnapshot(), true);
        this.renderHud(this.transport.getSnapshot(), true);
      },
      (planetId, monument) => this.openPlanet(planetId, monument),
      (systemId) => {
        this.closeEmpireModal();
        this.showOnMap(systemId);
      },
    );
    this.paintMonuments();

    body.querySelectorAll<HTMLButtonElement>('[data-mp-access-toggle]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const structureId = btn.dataset.mpAccessToggle!;
        const accessMode = btn.dataset.mode as 'PUBLIC' | 'PRIVATE';
        const input = body.querySelector<HTMLInputElement>(`[data-mp-toll-input="${CSS.escape(structureId)}"]`);
        const tollCredits = Math.min(50000, Math.max(0, Math.floor(Number(input?.value || 0))));
        this.dispatch({ type: 'SET_RELAY_ACCESS', structureId, accessMode, tollCredits });
        this.lastEmpireKey = '';
      });
    });
    restoreInputs();
  }

  private renderMpModal(force: boolean): void {
    const body = document.getElementById('mp-modal-body');
    if (!body || (!force && !this.mpModalOpen)) return;

    const account = this.mpState.account;
    const bindAccount = () =>
      bindAccountEvents(body, account, loadSession(), {
        redraw: () => {
          if (!this.mpModalOpen) return;
          const restoreInputs = keepInputs(body);
          this.renderMpModal(true);
          restoreInputs();
        },
        done: () => {
          account.recoveryCode = null;
          account.message = '';
          if (this.transport.getSnapshot().multiplayer?.mustRename) this.renderMpModal(true);
          else this.closeMpModal();
        },
        changing: (on) => (this.changingSignIn = on),
        signedIn: (session) => {
          saveSession(session);
          this.enterShard(session);
        },
        blocked: () => this.blockLeavingCombat(),
      });
    if (account.recoveryCode) {
      body.innerHTML = renderRecoveryCodeHtml(account.recoveryCode, this.mpState.callsign, account.message);
      bindAccount();
      return;
    }

    const snap = this.transport.getSnapshot();
    body.innerHTML = renderMpSettingsHtml(
      this.transport.mode,
      this.transport.connectionState,
      this.transport.rttMs,
      snap.multiplayer?.onlineCount ?? 1,
      this.audio.isMuted(),
      Boolean(this.deferredInstallPrompt),
      this.mpState,
      loadSession(),
      isNativeApp,
      snap.multiplayer?.mustRename,
    );
    body.insertAdjacentHTML('beforeend', graphicsSettingsHtml(this.graphics, this.renderer.art.works));
    if (this.start.updateUrl) {
      body.insertAdjacentHTML(
        'afterbegin',
        `<a class="vw-start-update" style="display:block;margin-bottom:12px" href="${escapeHtml(this.start.updateUrl)}" target="_blank" rel="noopener">A new version of the app is ready. Tap to download it.</a>`,
      );
    }

    const urlEl = body.querySelector<HTMLInputElement>('#mp-server-url');
    const csEl = body.querySelector<HTMLInputElement>('#mp-callsign');
    const modeEl = body.querySelector<HTMLSelectElement>('#mp-auth-mode');
    const pwEl = body.querySelector<HTMLInputElement>('#mp-password');

    urlEl?.addEventListener('input', () => {
      this.mpState.serverUrl = urlEl.value;
    });
    csEl?.addEventListener('input', () => {
      this.mpState.callsign = csEl.value;
    });
    modeEl?.addEventListener('change', () => {
      this.mpState.authMode = modeEl.value as MpUiState['authMode'];
      this.renderMpModal(true);
    });

    body.querySelector('#btn-mp-connect')?.addEventListener('click', () => {
      void this.connectMultiplayer(this.mpState.authMode, pwEl?.value);
    });
    body.querySelector('#btn-mp-signout')?.addEventListener('click', () => this.signOut());
    body.querySelector('#btn-mp-keep')?.addEventListener('click', () => {
      const session = loadSession();
      const password = body.querySelector<HTMLInputElement>('#mp-keep-password')?.value;
      if (session) void this.connectMultiplayer('register', password, session.callsign);
    });
    const openDelete = (open: boolean) => {
      this.mpState.deleteOpen = open;
      this.mpState.deleteMsg = '';
      this.renderMpModal(true);
    };
    body.querySelector('#btn-mp-delete')?.addEventListener('click', () => openDelete(true));
    body.querySelector('#btn-mp-delete-cancel')?.addEventListener('click', () => openDelete(false));
    body.querySelector<HTMLButtonElement>('#btn-mp-delete-confirm')?.addEventListener('click', (e) => {
      (e.currentTarget as HTMLButtonElement).disabled = true;
      void this.deletePilot(body.querySelector<HTMLInputElement>('#mp-delete-password')?.value ?? '');
    });
    bindAccount();
    body.querySelector('#btn-mp-rename')?.addEventListener('click', () => void this.changeCallsign(body.querySelector<HTMLInputElement>('#mp-new-callsign')!.value));
    body.querySelector('#btn-main-menu')?.addEventListener('click', () => this.openMenu());
    body.querySelector('#btn-mp-solo')?.addEventListener('click', () => this.playSolo());
    body.querySelector('#btn-toggle-audio')?.addEventListener('click', () => {
      this.audio.toggleMute();
      this.renderMpModal(true);
    });
    const quality = body.querySelector<HTMLSelectElement>('#graphics-quality');
    const calm = body.querySelector<HTMLInputElement>('#graphics-calm');
    for (const el of [quality, calm]) {
      el?.addEventListener('change', () => {
        this.graphics.choose(quality!.value as QualitySetting, calm!.checked);
        this.applyGraphics();
        this.renderMpModal(true);
      });
    }
    body.querySelector('#btn-install-pwa')?.addEventListener('click', async () => {
      if (!this.deferredInstallPrompt) return;
      await this.deferredInstallPrompt.prompt();
      this.deferredInstallPrompt = null;
      this.renderMpModal(true);
    });
    const tools = body.querySelector<HTMLDetailsElement>('#test-tools');
    tools?.addEventListener('toggle', () => (this.mpState.toolsOpen = tools.open));
    tools?.querySelectorAll<HTMLElement>('[data-test-tool]').forEach((btn) =>
      btn.addEventListener('click', () => {
        tools.querySelector('#test-tool-result')!.textContent = 'Working…';
        this.dispatch({ type: 'TEST_TOOL', tool: btn.dataset.testTool as TestTool });
      }),
    );
    body.querySelector('#btn-desktop-reset-save')?.addEventListener('click', () => this.handleResetSave());
  }

  private renderCommsDrawer(snap: SimStateSnapshot, force: boolean): void {
    const body = document.getElementById('comms-body');
    if (!body) return;
    const msgs = readableChat(snap);
    const mp = snap.multiplayer;
    const blocked = (mp?.blocked ?? []).map((b) => b.playerId).join();
    const key = `${this.transport.mode}:${this.mpState.chatChannel}:${msgs.length}:${msgs[0]?.id ?? ''}:${msgs[msgs.length - 1]?.id ?? ''}:${blocked}:${mp?.guest}${mp?.mustAccept}${mp?.chatClosed}:${mp?.notices?.at(-1)?.atMs}:${(mp?.peers ?? []).map((p) => p.playerId).join()}`;
    if (!force && key === this.lastCommsKey) return;
    this.lastCommsKey = key;

    if (this.transport.mode === 'solo') {
      body.innerHTML = `<p class="vw-muted-note">Sector Comms requires a persistent Multiplayer shard. Click <strong>SOLO</strong> in the top bar to connect.</p>`;
      return;
    }

    const restoreInputs = keepInputs(body);
    // Stay at the newest message, unless the player has scrolled up to read.
    const old = body.querySelector('.vw-chat-log');
    const scrolled = old && old.scrollHeight - old.scrollTop - old.clientHeight > 24 ? old.scrollTop : null;
    body.innerHTML = renderChatPanelHtml(snap, this.mpState);
    const log = body.querySelector('.vw-chat-log')!;
    log.scrollTop = scrolled ?? log.scrollHeight;
    bindChatModeration(body, this.mpState, (cmd) => this.dispatch(cmd), () => this.renderCommsDrawer(this.transport.getSnapshot(), true));
    body.querySelector('#btn-chat-password')?.addEventListener('click', () => {
      this.toggleCommsDrawer();
      this.openMpModal();
    });
    const chSel = body.querySelector<HTMLSelectElement>('#mp-chat-channel');
    const input = body.querySelector<HTMLInputElement>('#mp-chat-input');
    const send = () => {
      const text = input?.value.trim() ?? '';
      if (!text) return;
      this.dispatch({ type: 'SEND_CHAT', channel: this.mpState.chatChannel, text });
      if (input) input.value = '';
    };
    chSel?.addEventListener('change', () => {
      this.mpState.chatChannel = chSel.value === 'system' ? 'system' : 'global';
    });
    body.querySelector('#btn-mp-send-chat')?.addEventListener('click', send);
    input?.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        send();
      }
    });
    restoreInputs();
  }

  private handleResetSave(): void {
    if (!this.mpState.resetArmed) {
      this.mpState.resetArmed = true;
      if (this.mpModalOpen) this.renderMpModal(true);
      if (this.mobileSheet === 'ship') this.renderMobileSheet(this.transport.getSnapshot(), true);
      return;
    }
    if (!(this.transport instanceof SoloRulesTransport)) return;
    this.transport.leave();
    this.mpState.resetArmed = false;
    this.closeMobileSheet();
    this.closeMpModal();
    this.showBackdrop();
    this.playSolo('erase');
  }

  private findAnyStructure(snap: SimStateSnapshot, id: string | null) {
    if (!id) return null;
    const shared = snap.multiplayer?.sharedStructures?.find((x) => x.id === id && x.systemId === snap.currentSystemId);
    if (shared) return shared;
    const own = snap.structures.find((x) => x.id === id && x.systemId === snap.currentSystemId);
    return own ?? null;
  }

  private bindNames(root: HTMLElement): void {
    bindNameMenus(root, this.mpState, (cmd) => this.dispatch(cmd), () => this.renderHud(this.transport.getSnapshot(), true));
  }

  private renderTapActionBar(snap: SimStateSnapshot, force: boolean): void {
    const bar = document.getElementById('tap-action-bar');
    if (!bar) return;

    const recenterBtn = document.getElementById('btn-recenter');
    const pingFab = document.getElementById('btn-mob-ping');
    const p = snap.player;
    if (!HULLS[p.hullId]?.hangar) this.deckOpen = false; // launched from its hangar
    const hideAll =
      window.innerWidth > 900 ||
      Boolean(p.jumpTransit) ||
      Boolean(this.mobileSheet) ||
      this.empireModalOpen ||
      this.mpModalOpen ||
      this.landmarkOpen ||
      Boolean((p.dockedStationId || this.deckOpen) && !this.stationModalManuallyClosed);

    const setFabOffset = (up: boolean) => {
      // The bar grows with what it shows, and sits 54 px up.
      const clear = Math.max(164, 54 + bar.offsetHeight + 10);
      // The system view already follows the ship.
      const onMap = this.mode === 'archipelago';
      recenterBtn?.classList.toggle('hidden', !onMap);
      const combatBtn = document.getElementById('btn-combat');
      if (combatBtn) combatBtn.style.bottom = up && window.innerWidth <= 900 ? `${clear}px` : '';
      if (recenterBtn) recenterBtn.style.bottom = `${up ? clear : 54}px`;
      if (pingFab) pingFab.style.bottom = `${(up ? clear : 54) + (onMap ? 46 : 0)}px`;
    };

    if (hideAll) {
      bar.classList.add('hidden');
      setFabOffset(false);
      return;
    }

    if (this.mode === 'archipelago') {
      const star = starById(snap.knownStars, this.selectedStarId);
      if (!star || star.id === snap.currentSystemId) {
        bar.classList.add('hidden');
        setFabOffset(false);
        return;
      }
      const assess = assessJumpFromSnapshot(snap, star.id);
      const insWarn = assess.canJump ? getInsuranceWarning(snap, star) : null;
      const confirming = Boolean(insWarn) && this.confirmJumpStarId === star.id;
      const route = this.routeTo(snap);
      const hazard = hazardWarning(snap, star);
      const deep = (snap.readings ?? []).filter((r) => r.systemId === star.id);
      const key = `tap-map:${hazard}:${readingsKey(snap)}:${this.route.key}:${this.bookmarks.has(star.id)}:${insWarn?.message ?? ''}:${confirming}:${star.id}:${assess.canJump}:${assess.reason ?? ''}:${assess.tollCredits}:${assess.isRelayLinked}:${Math.floor(p.fuel)}:${snap.timeScale}`;
      bar.classList.remove('hidden');
      setFabOffset(true);
      if (!force && key === this.lastTapBarKey) return;
      this.lastTapBarKey = key;

      const etaStr = formatEta(assess.transitDurationSec / Math.max(0.5, snap.timeScale));
      const next = route?.[0];
      const relayTag = assess.isRelayLinked ? ' [RELAY]' : '';
      const subText = assess.canJump
        ? `${assess.distanceLY.toFixed(1)} LY · ${assess.fuelCost}F · ETA ${etaStr}${assess.tollCredits > 0 ? ` · TOLL ${assess.tollCredits.toLocaleString()} cr` : ''}${assess.hullCost > 0 ? ` · ${assess.hullCost} HULL` : ''}${assess.hasReturnFuel ? '' : ' · 1-WAY!'}`
        : route
          ? this.pickingPath
            ? 'Pick relays on the map to pass on the way'
            : this.route.road
              ? this.roadSummary(this.route.road, snap.timeScale)
              : `Route: ${this.routeSummary(route, snap.timeScale)}`
          : `${assess.distanceLY.toFixed(1)} LY · ${assess.reason ?? 'Unavailable'}`;

      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div>
            <div class="vw-tap-bar-title">${escapeHtml(star.name)}${relayTag} <span class="vw-mono-dim">${escapeHtml(star.clusterName)}</span></div>
            <div class="vw-tap-bar-sub ${assess.canJump ? (assess.hasReturnFuel ? 'text-teal' : 'text-amber') : route ? 'text-amber' : 'text-danger'}">${escapeHtml(subText)}</div>
            ${deep.map((r) => `<div class="vw-tap-bar-sub" data-testid="deep-reading" style="color:${readingColor(r)}">${escapeHtml(readingText(r))}${r.resourceId ? '' : '. Fly there to see what it is.'}</div>`).join('')}
            ${hazard ? `<div class="vw-tap-bar-sub" data-testid="hazard-warning"><span class="text-danger">${escapeHtml(hazard)}</span></div>` : ''}
            ${insWarn ? `<div class="vw-tap-bar-sub"><span class="text-danger">${escapeHtml(insWarn.message)}</span></div>` : ''}
          </div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        ${route ? this.fuelChoiceHtml(snap, route) : ''}
        <div class="vw-tap-actions">
          ${
            next
              ? this.routeButtons(snap, route!, 'tap')
              : `<button id="tap-jump" class="vw-btn ${confirming ? 'vw-btn-danger' : 'vw-btn-accent'}" type="button" ${assess.canJump ? '' : 'disabled'}>${confirming ? 'Jump Uninsured!' : `Jump (${etaStr})`}</button>`
          }
          <button id="tap-mark" class="vw-btn vw-btn-ghost" type="button" aria-pressed="${this.bookmarks.has(star.id)}">${this.bookmarks.has(star.id) ? 'Unmark' : 'Bookmark'}</button>
          ${route ? '' : '<button id="tap-ping" class="vw-btn vw-btn-ghost" type="button">Ping</button>'}
        </div>
      `;
      bar.querySelector('#tap-dismiss')?.addEventListener('click', () => {
        this.selectedStarId = null;
        this.renderHud(this.transport.getSnapshot(), true);
      });
      bar.querySelector('#tap-mark')?.addEventListener('click', () => this.toggleBookmark(star.id));
      if (route) this.bindRouteButtons(bar, star.id, route, 'tap');
      bar.querySelector('#tap-jump')?.addEventListener('click', () => {
        if (this.requestJump(star.id)) this.setMode('system');
      });
      bar.querySelector('#tap-ping')?.addEventListener('click', () => {
        this.dispatch({ type: 'SCAN_DEEP_SPACE' });
        this.renderHud(this.transport.getSnapshot(), true);
      });
      return;
    }

    const sys = snap.activeSystem;
    const tid = p.selectedTargetId;
    const ast = sys.asteroids.find((a) => a.id === tid);
    const st = sys.stations.find((x) => x.id === tid);
    const modSt = this.findAnyStructure(snap, tid);
    const pl = sys.planets.find((x) => x.id === tid);
    const dr = sys.drones.find((x) => x.id === tid);
    const der = sys.derelicts.find((x) => x.id === tid);
    const wr = sys.wrecks.find((x) => x.id === tid);
    const fl = snap.fleetShips.find(
      (x) => x.id === tid && getAutomatedShipVisibleSystemId(x) === sys.star.id && (x.x !== 0 || x.y !== 0),
    );
    const vessel = vesselSpots(sys).find((x) => x.id === tid);
    const host = captainOf(snap, tid);

    if (!ast && !st && !modSt && !pl && !dr && !der && !wr && !fl && !vessel && !host) {
      bar.classList.add('hidden');
      setFabOffset(false);
      return;
    }

    bar.classList.remove('hidden');
    setFabOffset(true);

    const pos = pl
      ? { x: Math.cos(pl.orbitAngle) * pl.orbitRadius, y: Math.sin(pl.orbitAngle) * pl.orbitRadius }
      : (ast ?? st ?? modSt ?? dr ?? der ?? wr ?? fl ?? vessel ?? host);
    const dist = pos ? Math.round(Math.hypot(pos.x - p.x, pos.y - p.y)) : 0;
    const outpostOnPl = pl ? snap.outposts.find((o) => o.planetId === pl.id) : null;
    const astEst = ast ? estimateMiningFromSnapshot(snap, ast.id) : null;
    const key = `tap:${tid}:${vessel ? JSON.stringify(this.vesselText(snap, vessel)) : ''}:${ast?.amount ?? ''}:${Math.ceil(astEst?.secondsToFull ?? 0)}:${dr ? `${Math.ceil(dr.shield)}/${Math.ceil(dr.hull)}` : ''}:${outpostOnPl?.tier ?? ''}:${Math.round(dist / 20)}:${modSt ? getStorageUsed(modSt.storage) : ''}:${this.confirmRecycleStructId ?? ''}:${this.mpState.nameMenuId}:${modSt?.name ?? ''}:${fl?.state ?? ''}:${Math.round((fl?.cycleProgress ?? 0) * 10)}`;
    if (!force && key === this.lastTapBarKey) return;
    this.lastTapBarKey = key;

    if (ast) {
      const res = RESOURCES[ast.resourceId];
      const heavy = isHeavy(p.hullId); // too big to mine
      const etaTxt = heavy ? 'This ship is too big to mine' : !astEst || astEst.unitsToFillCargo <= 0 ? 'Hold Full' : `Full ${formatEta(astEst.secondsToFull / snap.timeScale)}`;
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title" style="color:${res.color}">${icon(ast.resourceId)} ${escapeHtml(res.name)} <span class="vw-mono-dim">· ${ast.amount} left</span></div><div class="vw-tap-bar-sub">${dist} u · ${escapeHtml(etaTxt)}</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions">
          ${heavy ? '' : '<button id="tap-mine" class="vw-btn vw-btn-amber" type="button">Mine Vein</button>'}
          <button id="tap-orbit" class="vw-btn vw-btn-ghost" type="button">Orbit</button>
        </div>
      `;
      bar.querySelector('#tap-mine')?.addEventListener('click', () => {
        this.cameraFollow = true;
        this.dispatch({ type: 'MINE', targetId: ast.id });
        this.renderHud(this.transport.getSnapshot(), true);
      });
      bar.querySelector('#tap-orbit')?.addEventListener('click', () => {
        this.cameraFollow = true;
        this.dispatch({ type: 'ORBIT', targetId: ast.id, radius: Math.round(ast.radius + 36) });
        this.renderHud(this.transport.getSnapshot(), true);
      });
    } else if (st) {
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title text-teal">${escapeHtml(st.name)}</div><div class="vw-tap-bar-sub">${dist} u · Core Exchange</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions"><button id="tap-dock" class="vw-btn vw-btn-accent" type="button">${p.dockedStationId === st.id ? 'Open Station' : 'Dock at Station'}</button></div>
      `;
      bar.querySelector('#tap-dock')?.addEventListener('click', () => {
        this.cameraFollow = true;
        if (p.dockedStationId === st.id) {
          this.stationModalManuallyClosed = false;
          this.renderStationModal(this.transport.getSnapshot(), true);
        } else this.dispatch({ type: 'DOCK', targetId: st.id });
        this.renderHud(this.transport.getSnapshot(), true);
      });
    } else if (modSt) {
      const isOwned = snap.structures.some((x) => x.id === modSt.id);
      const vaultUsed = getStorageUsed(modSt.storage);
      const refund = computeStructureSalvageRefund(modSt.grid);
      const confirming = this.confirmRecycleStructId === modSt.id;
      const owner = 'ownerId' in modSt ? (modSt as SharedModularStructure) : null;
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title text-teal">${escapeHtml(modSt.name)}</div><div class="vw-tap-bar-sub">${dist} u · ${modSt.hasJumpRelay ? 'RELAY ' : ''}${modSt.hasMarket ? 'MKT ' : ''}${modSt.hasShipyard ? 'SYD' : ''}</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions">
          <button id="tap-dock" class="vw-btn vw-btn-accent" type="button">${p.dockedStationId === modSt.id ? 'Open Station' : 'Dock'}</button>
          ${isOwned ? '<button id="tap-edit-grid" class="vw-btn vw-btn-amber" type="button">Edit 5×5</button>' : ''}
          ${
            isOwned
              ? vaultUsed > 0
                ? `<button id="tap-recycle-struct" class="vw-btn vw-btn-ghost" type="button" disabled title="Empty station cargo vault before recycling">Vault (${vaultUsed} m³)</button>`
                : `<button id="tap-recycle-struct" class="vw-btn ${confirming ? 'vw-btn-danger' : 'vw-btn-ghost'}" type="button">${confirming ? 'Confirm Recycle!' : `Recycle (+${refund.credits.toLocaleString()} cr)`}</button>`
              : ''
          }
          ${owner ? nameMenuButton(snap.multiplayer, 'station', owner.id, owner.ownerId, this.mpState.nameMenuId) : ''}
        </div>
        ${owner ? nameMenuActions(snap.multiplayer, 'station', owner.id, owner.ownerId, owner.ownerCallsign, this.mpState.nameMenuId) : ''}
      `;
      this.bindNames(bar);
      bar.querySelector('#tap-dock')?.addEventListener('click', () => {
        if (p.dockedStationId === modSt.id) {
          this.stationModalManuallyClosed = false;
          this.renderStationModal(this.transport.getSnapshot(), true);
        } else this.dispatch({ type: 'DOCK', targetId: modSt.id });
      });
      bar.querySelector('#tap-edit-grid')?.addEventListener('click', () => {
        this.empireState.editingStructureId = modSt.id;
        this.empireState.draftGrid = { ...modSt.grid };
        this.empireState.draftName = modSt.name;
        this.openEmpireModal('build');
      });
      bar.querySelector('#tap-recycle-struct')?.addEventListener('click', () => {
        if (this.confirmRecycleStructId !== modSt.id) {
          this.confirmRecycleStructId = modSt.id;
          this.renderHud(this.transport.getSnapshot(), true);
          return;
        }
        this.confirmRecycleStructId = null;
        this.dispatch({ type: 'DECOMMISSION_STRUCTURE', structureId: modSt.id });
        this.renderHud(this.transport.getSnapshot(), true);
      });
    } else if (pl) {
      const deployCost = getOutpostDeployCost(sys.star.security);
      const canDeploy = !outpostOnPl && snap.unlockedResearch.includes('outpost_automation') && p.credits >= deployCost;
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title">${escapeHtml(pl.name)}</div><div class="vw-tap-bar-sub">${escapeHtml(snap.planetInfo?.[pl.id]?.world ?? pl.classification)} · ${RESOURCES[pl.primaryResource].shortName}/${RESOURCES[pl.secondaryResource].shortName} · ${outpostOnPl ? outpostOnPl.tier.toUpperCase() : 'Unclaimed'}</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions">
          ${
            outpostOnPl
              ? '<button id="tap-manage-pl" class="vw-btn vw-btn-accent" type="button">Manage</button><button id="tap-collect-pl" class="vw-btn vw-btn-amber" type="button">Collect</button>'
              : `<button id="tap-deploy-pl" class="vw-btn vw-btn-amber" type="button" ${canDeploy ? '' : 'disabled'}>Deploy (${deployCost} cr)</button>`
          }
          <button id="tap-explore-pl" class="vw-btn vw-btn-accent" type="button">Explore</button>
          <button id="tap-orbit" class="vw-btn vw-btn-ghost" type="button">Orbit</button>
        </div>
      `;
      bar.querySelector('#tap-explore-pl')?.addEventListener('click', () => this.openPlanet(pl.id));
      bar.querySelector('#tap-manage-pl')?.addEventListener('click', () => this.openEmpireModal('outposts'));
      bar.querySelector('#tap-collect-pl')?.addEventListener('click', () => {
        if (outpostOnPl) this.dispatch({ type: 'COLLECT_OUTPOST', outpostId: outpostOnPl.id });
      });
      bar.querySelector('#tap-deploy-pl')?.addEventListener('click', () => this.dispatch({ type: 'DEPLOY_OUTPOST', planetId: pl.id }));
      bar.querySelector('#tap-orbit')?.addEventListener('click', () => this.dispatch(orbitPlanet(this.transport.getSnapshot(), pl.id)));
    } else if (dr) {
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title text-danger">${escapeHtml(dr.name)}</div><div class="vw-tap-bar-sub">SHD ${Math.ceil(dr.shield)} · HP ${Math.ceil(dr.hull)} · ${dist} u</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions">
          <button id="tap-attack" class="vw-btn vw-btn-danger" type="button">Engage</button>
          <button id="tap-orbit" class="vw-btn vw-btn-ghost" type="button">Orbit</button>
        </div>
      `;
      bar.querySelector('#tap-attack')?.addEventListener('click', () => this.engage(dr.id));
      bar.querySelector('#tap-orbit')?.addEventListener('click', () => this.dispatch({ type: 'ORBIT', targetId: dr.id, radius: 130 }));
    } else if (der) {
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title text-amber">${escapeHtml(der.name)}</div><div class="vw-tap-bar-sub">${der.salvaged ? 'Cleared' : 'Precursor Relics'} · ${dist} u</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions"><button id="tap-salvage" class="vw-btn vw-btn-amber" type="button" ${der.salvaged ? 'disabled' : ''}>${der.salvaged ? 'Salvaged' : 'Salvage Relics'}</button></div>
      `;
      bar.querySelector('#tap-salvage')?.addEventListener('click', () => this.dispatch({ type: 'SALVAGE', targetId: der.id }));
    } else if (vessel || host) {
      const { title, sub, act } = vessel ? this.vesselText(snap, vessel) : this.hostText(snap, host!);
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title text-teal">${escapeHtml(title)}</div><div class="vw-tap-bar-sub">${escapeHtml(sub)} · ${dist} u</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        ${act ? `<div class="vw-tap-actions"><button id="tap-vessel" class="vw-btn vw-btn-accent" type="button">${act.label}</button></div>` : ''}
      `;
      bar.querySelector('#tap-vessel')?.addEventListener('click', () => {
        this.cameraFollow = true;
        this.dispatch(act!.cmd);
        this.renderHud(this.transport.getSnapshot(), true);
      });
    } else if (wr) {
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title text-amber">${escapeHtml(wr.name)}</div><div class="vw-tap-bar-sub">Salvage Wreck · ${dist} u</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions"><button id="tap-salvage" class="vw-btn vw-btn-amber" type="button">Recover Cargo</button></div>
      `;
      bar.querySelector('#tap-salvage')?.addEventListener('click', () => this.dispatch({ type: 'SALVAGE', targetId: wr.id }));
    } else if (fl) {
      const colCls = fl.role === 'escort' ? 'text-teal' : fl.role === 'hauler' ? 'text-amber' : 'text-success';
      bar.innerHTML = `
        <div class="vw-tap-bar-top">
          <div><div class="vw-tap-bar-title ${colCls}">${escapeHtml(fl.name)}</div><div class="vw-tap-bar-sub">AI ${fl.role.toUpperCase()} · ${fleetStateLabel(fl)} · ${Math.round(fl.cycleProgress * 100)}% · ${dist} u</div></div>
          <button id="tap-dismiss" class="vw-tap-dismiss" type="button" aria-label="Dismiss">×</button>
        </div>
        <div class="vw-tap-actions">
          <button id="tap-focus-fl" class="vw-btn vw-btn-accent" type="button">Focus Camera</button>
          <button id="tap-manage-fl" class="vw-btn vw-btn-ghost" type="button">Manage Fleet</button>
        </div>
      `;
      bar.querySelector('#tap-focus-fl')?.addEventListener('click', () => {
        this.cameraFollow = false;
        this.cam.sysX = fl.x;
        this.cam.sysY = fl.y;
      });
      bar.querySelector('#tap-manage-fl')?.addEventListener('click', () => this.openEmpireModal('fleet'));
    }

    bar.querySelector('#tap-dismiss')?.addEventListener('click', () => {
      this.dispatch({ type: 'SELECT_TARGET', targetId: null });
      this.renderHud(this.transport.getSnapshot(), true);
    });
  }

  private renderMobileSheet(snap: SimStateSnapshot, force: boolean): void {
    const backdrop = document.getElementById('mobile-sheet-backdrop');
    const body = document.getElementById('mobile-sheet-body');
    if (!backdrop || !body || !this.mobileSheet) return;
    backdrop.classList.remove('hidden');

    const p = snap.player;
    const stats = snap.stats;

    if (this.mobileSheet === 'contacts') {
      if (this.mode === 'archipelago') {
        const { rows, more } = listStars(snap, this.starSearch, this.bookmarks);
        const tolls = (snap.multiplayer?.sharedStructures ?? []).map((s) => `${s.id}${s.accessMode}${s.tollCredits}`).join();
        const key = `sh-map:${snap.currentSystemId}:${snap.instantJump}:${this.selectedStarId}:${snap.chartedSystemIds.size}:${this.starSearch}:${this.bookmarks.size}:${Math.floor(p.fuel)}:${tolls}:${readingsKey(snap)}`;
        if (!force && key === this.lastSheetKey) return;
        this.lastSheetKey = key;

        this.setText('sheet-title', 'Charted Star Systems');
        this.setText('sheet-subtitle', `${snap.chartedSystemIds.size} CHARTED · JUMP ${stats.jumpRangeLY.toFixed(1)} LY`);
        this.starListBox(body).innerHTML = (this.starSearch ? '' : readingsHtml(snap)) + rows
          .map((star) => {
            const isCur = star.id === snap.currentSystemId;
            const assess = assessJumpFromSnapshot(snap, star.id);
            const dotColor = star.security === 'CORE' ? '#5bbd86' : star.security === 'FRONTIER' ? '#e5a445' : '#e05a4f';
            const eta = formatEta(assess.transitDurationSec / Math.max(0.5, snap.timeScale));
            const sub = isCur
              ? 'Current location'
              : !snap.chartedSystemIds.has(star.id)
              ? `Uncharted · ${assess.distanceLY.toFixed(0)} LY away`
              : `${assess.distanceLY.toFixed(1)} LY · ${assess.fuelCost}F · ${eta}${landmarkNote(snap, star.id) ? ` · ${landmarkNote(snap, star.id)!.label}` : ''}${assess.isRelayLinked ? ' · RELAY' : ''}${assess.tollCredits > 0 ? ` · TOLL ${assess.tollCredits.toLocaleString()} cr` : ''}`;
            return `
              <div class="vw-sheet-row ${star.id === this.selectedStarId ? 'selected' : ''}">
                <button class="vw-sheet-row-main" data-sh-star="${escapeHtml(star.id)}" type="button">
                  <span class="vw-dot" style="background:${dotColor}"></span>
                  <span><strong>${escapeHtml(star.name)}</strong>${isCur ? ' ★' : ''}${this.bookmarks.has(star.id) ? ' ⚑' : ''}<span class="vw-sheet-row-sub">${escapeHtml(sub)}</span></span>
                </button>
                ${!isCur ? `<button class="vw-btn vw-btn-xs vw-btn-accent" data-sh-jump="${escapeHtml(star.id)}" type="button" ${assess.canJump ? '' : 'disabled'}>Jump</button>` : ''}
              </div>`;
          })
          .join('') + this.starListEnd(more, rows.length);
        this.bindReadings(body, snap);
        body.querySelectorAll<HTMLButtonElement>('[data-sh-star]').forEach((btn) =>
          btn.addEventListener('click', () => {
            this.selectedStarId = btn.dataset.shStar!;
            const st = starById(snap.knownStars, this.selectedStarId);
            if (st) {
              this.cam.mapX = st.x;
              this.cam.mapY = st.y;
            }
            this.closeMobileSheet();
            this.renderHud(this.transport.getSnapshot(), true);
          }),
        );
        body.querySelectorAll<HTMLButtonElement>('[data-sh-jump]').forEach((btn) =>
          btn.addEventListener('click', () => {
            this.closeMobileSheet();
            if (this.requestJump(btn.dataset.shJump!)) this.setMode('system');
          }),
        );
        return;
      }

      const sys = snap.activeSystem;
      const localStructs = snap.multiplayer?.sharedStructures?.length
        ? snap.multiplayer.sharedStructures.filter((s) => s.systemId === sys.star.id)
        : snap.structures.filter((s) => s.systemId === sys.star.id);
      const localFleet = snap.fleetShips.filter(
        (sh) => getAutomatedShipVisibleSystemId(sh) === sys.star.id && (sh.x !== 0 || sh.y !== 0),
      );
      const key = `sh-sys:${sys.star.id}:${p.selectedTargetId}:${localStructs.length}:${sys.drones.length}:${sys.wrecks.length}:${localFleet.map((f) => f.id).join(',')}`;
      if (!force && key === this.lastSheetKey) return;
      this.lastSheetKey = key;

      this.setText('sheet-title', 'System Contacts');
      this.setText('sheet-subtitle', p.jumpTransit ? 'SENSORS OFFLINE IN TRANSIT' : sys.star.name.toUpperCase());
      if (p.jumpTransit) {
        body.innerHTML = `<p class="vw-muted-note">Local sensors offline inside lightspeed slipstream. Arriving in ${escapeHtml(p.jumpTransit.targetSystemName)}.</p>`;
        return;
      }

      const items: Array<{ id: string; name: string; sub: string; color: string; icon?: string; actLabel: string; actType: 'dock' | 'mine' | 'attack' | 'salvage' | 'orbit' | 'focus'; btnClass: string }> = [];
      for (const st of sys.stations) {
        items.push({ id: st.id, name: st.name, sub: `${Math.round(Math.hypot(st.x - p.x, st.y - p.y))} u · Core Hub`, color: '#4cc9c0', actLabel: 'Dock', actType: 'dock', btnClass: 'vw-btn-accent' });
      }
      for (const ms of localStructs) {
        items.push({ id: ms.id, name: ms.name, sub: `${Math.round(Math.hypot(ms.x - p.x, ms.y - p.y))} u · ${ms.hasJumpRelay ? 'Relay Station' : 'Modular Station'}`, color: ms.hasJumpRelay ? '#5de0d6' : '#4cc9c0', actLabel: 'Dock', actType: 'dock', btnClass: 'vw-btn-accent' });
      }
      for (const sh of localFleet) {
        const col = sh.role === 'escort' ? '#4cc9c0' : sh.role === 'hauler' ? '#e5a445' : '#5bbd86';
        items.push({ id: sh.id, name: sh.name, sub: `${Math.round(Math.hypot(sh.x - p.x, sh.y - p.y))} u · AI ${sh.role.toUpperCase()} (${sh.state.toUpperCase()})`, color: col, actLabel: 'Focus', actType: 'focus', btnClass: 'vw-btn-ghost' });
      }
      for (const pl of sys.planets) {
        const op = snap.outposts.find((o) => o.planetId === pl.id);
        items.push({ id: pl.id, name: pl.name, sub: `${snap.planetInfo?.[pl.id]?.world ?? pl.classification} · ${op ? op.tier.toUpperCase() : RESOURCES[pl.primaryResource].shortName}`, color: op ? '#5bbd86' : pl.color, actLabel: 'Orbit', actType: 'orbit', btnClass: 'vw-btn-ghost' });
      }
      for (const dr of sys.drones) {
        if (dr.covered) continue;
        items.push({ id: dr.id, name: dr.name, sub: `${Math.round(Math.hypot(dr.x - p.x, dr.y - p.y))} u · HP ${Math.ceil(dr.hull)}`, color: '#e05a4f', actLabel: 'Engage', actType: 'attack', btnClass: 'vw-btn-danger' });
      }
      for (const der of sys.derelicts) {
        items.push({ id: der.id, name: der.name, sub: `${Math.round(Math.hypot(der.x - p.x, der.y - p.y))} u · ${der.salvaged ? 'Cleared' : 'Relics'}`, color: der.salvaged ? '#64768c' : '#f2cc8f', actLabel: 'Salvage', actType: 'salvage', btnClass: 'vw-btn-amber' });
      }
      for (const wr of sys.wrecks) {
        items.push({ id: wr.id, name: wr.name, sub: `${Math.round(Math.hypot(wr.x - p.x, wr.y - p.y))} u · Wreck`, color: wr.origin === 'player' ? '#4cc9c0' : '#e5a445', actLabel: 'Salvage', actType: 'salvage', btnClass: 'vw-btn-amber' });
      }
      for (const ast of sys.asteroids) {
        const res = RESOURCES[ast.resourceId];
        // Very rare ore comes first, as nobody flies there for anything else.
        items[res.hidden ? 'unshift' : 'push']({ id: ast.id, name: `${res.name} (${ast.amount})`, sub: `${Math.round(Math.hypot(ast.x - p.x, ast.y - p.y))} u`, color: res.color, icon: ast.resourceId, actLabel: 'Mine', actType: 'mine', btnClass: 'vw-btn-amber' });
      }

      body.innerHTML = items
        .map(
          (it) => `
          <div class="vw-sheet-row ${p.selectedTargetId === it.id ? 'selected' : ''}">
            <button class="vw-sheet-row-main" data-sh-sel="${escapeHtml(it.id)}" type="button">
              ${it.icon ? icon(it.icon) : `<span class="vw-dot" style="background:${it.color}"></span>`}
              <span><strong>${escapeHtml(it.name)}</strong><span class="vw-sheet-row-sub">${escapeHtml(it.sub)}</span></span>
            </button>
            <button class="vw-btn vw-btn-xs ${it.btnClass}" data-sh-act="${it.actType}" data-sh-id="${escapeHtml(it.id)}" type="button">${it.actLabel}</button>
          </div>`,
        )
        .join('');
      body.querySelectorAll<HTMLButtonElement>('[data-sh-sel]').forEach((btn) =>
        btn.addEventListener('click', () => {
          this.dispatch({ type: 'SELECT_TARGET', targetId: btn.dataset.shSel! });
          this.closeMobileSheet();
          this.renderHud(this.transport.getSnapshot(), true);
        }),
      );
      body.querySelectorAll<HTMLButtonElement>('[data-sh-act]').forEach((btn) =>
        btn.addEventListener('click', () => {
          const id = btn.dataset.shId!;
          const act = btn.dataset.shAct!;
          if (act === 'focus') {
            const targetFl = localFleet.find((f) => f.id === id);
            if (targetFl) {
              this.cameraFollow = false;
              this.cam.sysX = targetFl.x;
              this.cam.sysY = targetFl.y;
              this.dispatch({ type: 'SELECT_TARGET', targetId: id });
              this.closeMobileSheet();
              this.renderHud(this.transport.getSnapshot(), true);
            }
            return;
          }
          this.cameraFollow = true;
          if (act === 'mine') this.dispatch({ type: 'MINE', targetId: id });
          else if (act === 'dock') this.dispatch({ type: 'DOCK', targetId: id });
          else if (act === 'attack') this.engage(id);
          else if (act === 'salvage') this.dispatch({ type: 'SALVAGE', targetId: id });
          else if (act === 'orbit') this.dispatch(orbitPlanet(this.transport.getSnapshot(), id));
          this.closeMobileSheet();
          this.renderHud(this.transport.getSnapshot(), true);
        }),
      );
      return;
    }

    // Ship, Cargo, Objectives & Settings Sheet
    const key = `sh-ship:${p.hullId}:${Math.floor(p.credits)}:${snap.cargoUsed}:${Math.floor(p.fuel)}:${snap.paused}:${snap.events[0]?.id ?? 0}:${this.mpState.resetArmed}:${this.transport.mode}:${p.dockedStationId}:${!!p.jumpTransit}`;
    if (!force && key === this.lastSheetKey) return;
    this.lastSheetKey = key;

    this.setText('sheet-title', `${HULLS[p.hullId].name} · ${HULLS[p.hullId].role}`);
    this.setText('sheet-subtitle', `${Math.floor(p.credits).toLocaleString()} CR · ${INSURANCE_POLICIES[p.insuranceTier].name.toUpperCase()}`);

    const cargoHtml =
      this.cargoLines(snap) || `<p class="vw-muted-note">Cargo hold empty (${stats.cargoCapacity} m³ available).</p>`;

    body.innerHTML = `
      <div class="vw-sheet-section">
        <div class="vw-hull-head">${icon(p.hullId, 'lg')}<p class="vw-item-desc">${escapeHtml(HULLS[p.hullId].description)}</p></div>
      </div>
      <div class="vw-sheet-section">
        <div class="vw-section-label">CARGO HOLD (${snap.cargoUsed.toFixed(0)} / ${stats.cargoCapacity} m³)</div>
        ${cargoHtml}
      </div>
      <div class="vw-sheet-section">
        <div class="vw-section-label">SHIP SPECIFICATIONS</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">JUMP RANGE</div>${stats.jumpRangeLY.toFixed(1)} LY</div>
          <div><div class="vw-kv-label">DEEP SCAN</div>${stats.scanRangeLY.toFixed(0)} LY</div>
          <div><div class="vw-kv-label">HAZARD RATING</div>H${stats.hazardRating}</div>
          <div><div class="vw-kv-label">WEAPON</div>${weaponPower(stats)}</div>
          <div><div class="vw-kv-label">MINING RATE</div>${stats.miningYieldPerSec.toFixed(2)} u/s</div>
          <div><div class="vw-kv-label">FUEL TANKS</div>${Math.floor(p.fuel)} / ${stats.maxFuel}</div>
          ${HULLS[p.hullId]?.wagePerHour ? `<div><div class="vw-kv-label">CREW OF ${HULLS[p.hullId].crew}</div>${p.unpaid ? '<span class="text-danger">Unpaid, works at 70%</span>' : `${HULLS[p.hullId].wagePerHour} cr an hour in flight`}</div>` : ''}
        </div>
      </div>
      <div class="vw-sheet-section">
        <div class="vw-section-label">EMPIRE OBJECTIVES</div>
        <ul class="vw-milestones-list">
          ${snap.milestones.map((m) => `<li class="${m.done ? 'done' : ''}"><span class="vw-check">${m.done ? '✓' : ''}</span><span>${escapeHtml(m.label)}</span></li>`).join('')}
        </ul>
      </div>
      <div class="vw-sheet-section">
        <div class="vw-section-label">RECENT TELEMETRY</div>
        <ul class="vw-telemetry-list">
          ${snap.events.slice(0, 4).map((ev) => `<li class="sev-${escapeHtml(ev.severity)}">${escapeHtml(ev.message)}</li>`).join('')}
        </ul>
      </div>
      <div class="vw-action-row">
        ${HULLS[p.hullId]?.hangar && !p.jumpTransit ? '<button id="sh-deck" class="vw-btn vw-btn-amber" type="button">Deck</button>' : ''}
        <button id="sh-open-comms" class="vw-btn vw-btn-ghost" type="button">Comms</button>
        <button id="sh-open-mp" class="vw-btn vw-btn-accent" type="button">Shard / Settings</button>
        ${this.transport.mode === 'solo' ? `<button id="sh-pause" class="vw-btn vw-btn-ghost" type="button">${snap.paused ? 'Resume' : 'Pause'}</button>` : ''}
        <button id="sh-reset" class="vw-btn vw-btn-danger" type="button">${this.mpState.resetArmed ? 'Confirm Reset!' : 'Reset Save'}</button>
      </div>
    `;

    this.bindCargoLines(body);
    body.querySelector('#sh-open-comms')?.addEventListener('click', () => {
      this.closeMobileSheet();
      this.toggleCommsDrawer();
    });
    body.querySelector('#sh-deck')?.addEventListener('click', () => this.openDeck());
    body.querySelector('#sh-open-mp')?.addEventListener('click', () => {
      this.closeMobileSheet();
      this.openMpModal();
    });
    body.querySelector('#sh-pause')?.addEventListener('click', () => {
      this.dispatch({ type: 'TOGGLE_PAUSE' });
      this.renderHud(this.transport.getSnapshot(), true);
    });
    body.querySelector('#sh-reset')?.addEventListener('click', () => this.handleResetSave());
  }

  private renderInspector(snap: SimStateSnapshot, force: boolean): void {
    const body = document.getElementById('inspector-target-body');
    if (!body) return;

    if (this.mode === 'archipelago') {
      const star = starById(snap.knownStars, this.selectedStarId) ?? snap.activeSystem.star;
      const assess = assessJumpFromSnapshot(snap, star.id);
      const insWarn = assess.canJump ? getInsuranceWarning(snap, star) : null;
      const confirming = Boolean(insWarn) && this.confirmJumpStarId === star.id;
      const disc = snap.multiplayer?.discoveries?.[star.id];
      const transit = snap.player.jumpTransit;
      const route = this.routeTo(snap);
      const ahead = roadAhead(snap);
      const next = route?.[0];
      const unreached = !route && assess.distanceLY > snap.stats.jumpRangeLY && !assess.isRelayLinked && snap.chartedSystemIds.has(star.id);
      const canStart = next ? assessJumpFromSnapshot(snap, next.to.id) : null;
      const marked = this.bookmarks.has(star.id);
      const trait = star.trait ? TRAIT_INFO[star.trait] : null;
      const note = landmarkNote(snap, star.id);
      const monuments = monumentsBySystem(snap).get(star.id)?.map((m) => `${MONUMENTS_BY_ID[m.kind].name} of ${m.by}`).join(', ');
      const nebula = landmarksIn(snap).clouded.get(star.id);
      const deep = (snap.readings ?? []).filter((r) => r.systemId === star.id);
      const hazard = hazardWarning(snap, star);
      const key = `map:${star.id}:${hazard}:${readingsKey(snap)}:${note?.label}:${monuments}:${assess.hullCost}:${this.route.key}:${marked}:${canStart?.reason ?? ''}:${insWarn?.message ?? ''}:${confirming}:${snap.currentSystemId}:${assess.canJump}:${assess.reason ?? ''}:${assess.tollCredits}:${assess.tollOwners.join()}:${assess.isRelayLinked}:${Math.floor(snap.player.fuel)}:${disc?.firstChartedBy ?? ''}:${transit ? `${transit.targetSystemId}${transit.stops?.length ?? 0}:${Math.ceil(transit.duration - transit.elapsed)}` : 0}`;
      if (!force && key === this.lastInspectorKey) return;
      this.lastInspectorKey = key;

      this.setText('inspector-heading', 'STAR NAVIGATION');
      this.setText('inspector-sub', star.clusterName.toUpperCase());
      const etaStr = star.id === snap.currentSystemId ? '—' : formatEta(assess.transitDurationSec / Math.max(0.5, snap.timeScale));

      body.innerHTML = `
        <div class="vw-target-title">${escapeHtml(star.name)}${assess.isRelayLinked ? ' <span class="vw-badge badge-safe">RELAY</span>' : ''}</div>
        ${trait && star.region && snap.chartedSystemIds.has(star.id) ? `<div class="vw-mono-dim" data-testid="region">${escapeHtml(star.region)} · <span style="color:${trait.color}">${trait.label}</span>. ${trait.text}</div>` : ''}
        ${note ? `<div class="vw-mono-dim" data-testid="landmark"><span style="color:${note.color}">${note.label}</span>. ${note.text}</div>` : ''}
        ${deep.map((r) => `<div class="vw-mono-dim" data-testid="deep-reading"><span style="color:${readingColor(r)}">${escapeHtml(readingText(r))}</span>. ${r.resourceId ? `A very rare vein, as you last saw it.` : 'Something very rare is here. Fly there to see what.'}</div>`).join('')}
        ${monuments ? `<div class="vw-mono-dim" data-testid="monuments"><span style="color:#ffd98a">Monuments</span>: ${escapeHtml(monuments)}</div>` : ''}
        ${nebula ? `<div class="vw-mono-dim">In the ${escapeHtml(nebula.name)} nebula: pings reach half as far, and pilots are harder to find.</div>` : ''}
        ${disc ? `<div class="vw-mono-dim text-teal">First charted by ${escapeHtml(disc.firstChartedBy)}</div>` : ''}
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">DIST FROM CORE</div>${star.distanceLY.toFixed(1)} LY</div>
          <div data-testid="planet-count"><div class="vw-kv-label">PLANETS</div>${snap.chartedSystemIds.has(star.id) ? planetCount(star) : 'Not charted'}</div>
          <div><div class="vw-kv-label">JUMP DIST</div>${assess.distanceLY.toFixed(1)} LY</div>
          <div><div class="vw-kv-label">HAZARD</div><span class="${hazard ? 'text-danger' : 'text-success'}">H${star.hazardLevel} ${escapeHtml(star.hazardType.replace('_', ' '))}</span></div>
          <div><div class="vw-kv-label">FUEL COST</div>${star.id === snap.currentSystemId ? '—' : `${assess.fuelCost} units`}</div>
          <div><div class="vw-kv-label">EST. TRANSIT</div><span class="text-teal">${etaStr}</span></div>
          <div><div class="vw-kv-label">CROSSING</div>${assess.hullCost > 0 ? 'Black Hole' : assess.isRelayLinked ? 'Relay Link' : assess.isGulfCrossing ? 'Void Gulf' : 'Local Link'}</div>
          ${assess.hullCost > 0 ? `<div data-testid="hull-cost"><div class="vw-kv-label">HULL COST</div><span class="text-amber">${assess.hullCost} hull</span></div>` : ''}
          ${assess.tollCredits > 0 ? `<div data-testid="relay-toll"><div class="vw-kv-label">RELAY TOLL</div><span class="text-amber">${assess.tollCredits.toLocaleString()} cr</span> to ${escapeHtml(assess.tollOwners.join(', '))}</div>` : ''}
        </div>
        ${
          transit
            ? `<p class="vw-muted-note text-teal">Lightspeed transit active → ${escapeHtml(transit.targetSystemName)} (ETA ${formatEta((transit.duration - transit.elapsed) / Math.max(0.5, snap.timeScale))}).${ahead ? ` Then on to ${escapeHtml(ahead.stars[ahead.stars.length - 1].name)}, in ${formatEta(ahead.seconds / Math.max(0.5, snap.timeScale))}.` : ''}</p>`
            : star.id === snap.currentSystemId
              ? `<p class="vw-muted-note">Current system. Run Ping [P] to chart stars within ${scanRangeHere(snap).toFixed(0)} LY.</p>`
              : route
                ? (assess.hullCost > 0 ? `<p class="vw-muted-note text-amber">Black hole: ${escapeHtml(assess.reason ?? '')}.</p>` : '') + this.routeHtml(snap, route) + this.fuelChoiceHtml(snap, route) + (canStart?.canJump || this.route.road ? '' : `<p class="vw-muted-note text-danger">${escapeHtml(canStart?.reason ?? '')}</p>`)
              : !assess.canJump
                ? `<p class="vw-muted-note text-danger">${escapeHtml(assess.reason ?? 'Unavailable')}${unreached ? '. No route leads there yet: chart more systems on the way.' : ''}</p>`
                : assess.hullCost > 0
                  ? `<p class="vw-muted-note text-amber">The black hole flings you there. There is no way back but your own drive.</p>`
                : !assess.hasReturnFuel
                  ? `<p class="vw-muted-note text-amber">One-way fuel warning: bring Deuterium Ice for return trip.</p>`
                  : `<p class="vw-muted-note text-success">Route clear with round-trip fuel reserve.</p>`
        }
        ${hazard ? `<p class="vw-muted-note text-danger" data-testid="hazard-warning">${escapeHtml(hazard)}</p>` : ''}
        ${insWarn ? `<p class="vw-muted-note" data-testid="insurance-warning"><span class="text-danger">${escapeHtml(insWarn.message)}</span></p>` : ''}
        <div class="vw-action-row">
          ${
            transit
              ? `<button id="act-enter-sys" class="vw-btn vw-btn-accent">View Lightspeed Tunnel</button>${ahead ? '<button id="act-stop-road" class="vw-btn vw-btn-ghost">Stop at next relay</button>' : ''}`
              : next
                ? this.routeButtons(snap, route!, 'act')
              : star.id !== snap.currentSystemId
                ? `<button id="act-jump-star" class="vw-btn ${confirming ? 'vw-btn-danger' : 'vw-btn-accent'}" ${assess.canJump ? '' : 'disabled'}>${confirming ? 'Jump Uninsured!' : `Jump (${etaStr})`}</button>`
                : `<button id="act-enter-sys" class="vw-btn vw-btn-accent">Return to System View</button>`
          }
          <button id="act-map-ping" class="vw-btn vw-btn-ghost" ${transit ? 'disabled' : ''}>Ping [P]</button>
          <button id="act-mark" class="vw-btn vw-btn-ghost" aria-pressed="${marked}">${marked ? 'Remove bookmark' : 'Bookmark'}</button>
        </div>
      `;
      body.querySelector('#act-mark')?.addEventListener('click', () => this.toggleBookmark(star.id));
      if (route) this.bindRouteButtons(body, star.id, route, 'act');
      body.querySelector('#act-stop-road')?.addEventListener('click', () => this.stopRoad());
      body.querySelector('#act-jump-star')?.addEventListener('click', () => {
        if (this.requestJump(star.id)) this.setMode('system');
      });
      body.querySelector('#act-enter-sys')?.addEventListener('click', () => this.setMode('system'));
      body.querySelector('#act-map-ping')?.addEventListener('click', () => {
        this.dispatch({ type: 'SCAN_DEEP_SPACE' });
        this.renderHud(this.transport.getSnapshot(), true);
      });
      return;
    }

    if (snap.player.jumpTransit) {
      const tr = snap.player.jumpTransit;
      const etaSec = Math.max(0, (tr.duration - tr.elapsed) / Math.max(0.5, snap.timeScale));
      const key = `transit:${tr.targetSystemId}:${Math.ceil(etaSec)}`;
      if (!force && key === this.lastInspectorKey) return;
      this.lastInspectorKey = key;
      this.setText('inspector-heading', 'SLIPSTREAM NAV');
      this.setText('inspector-sub', tr.isRelayJump ? 'RELAY LINK' : tr.isGulfCrossing ? 'VOID GULF' : 'HYPERSPACE');
      body.innerHTML = `
        <div class="vw-target-title">${escapeHtml(tr.fromSystemName)} → ${escapeHtml(tr.targetSystemName)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">ETA ARRIVAL</div><span class="text-teal">${formatEta(etaSec)}</span></div>
          <div><div class="vw-kv-label">DISTANCE</div>${tr.distanceLY.toFixed(1)} LY</div>
          <div><div class="vw-kv-label">DESTINATION</div>${escapeHtml(tr.targetClusterName)}</div>
          <div><div class="vw-kv-label">PROGRESS</div>${Math.min(100, Math.round((tr.elapsed / tr.duration) * 100))}%</div>
        </div>
        <p class="vw-muted-note">Flight controls locked during lightspeed transit. Tech, Outpost upgrades, Map &amp; Fuel Synth remain available.</p>
      `;
      return;
    }

    this.setText('inspector-heading', 'TARGET TELEMETRY');
    const tid = snap.player.selectedTargetId;
    const sys = snap.activeSystem;
    const p = snap.player;

    const ast = sys.asteroids.find((a) => a.id === tid);
    const st = sys.stations.find((x) => x.id === tid);
    const modSt = this.findAnyStructure(snap, tid);
    const pl = sys.planets.find((x) => x.id === tid);
    const dr = sys.drones.find((x) => x.id === tid);
    const der = sys.derelicts.find((x) => x.id === tid);
    const wr = sys.wrecks.find((x) => x.id === tid);
    const fl = snap.fleetShips.find(
      (x) => x.id === tid && getAutomatedShipVisibleSystemId(x) === sys.star.id && (x.x !== 0 || x.y !== 0),
    );
    const vessel = vesselSpots(sys).find((x) => x.id === tid);
    const host = captainOf(snap, tid);

    const astEst = ast ? estimateMiningFromSnapshot(snap, ast.id) : null;
    const pos = pl
      ? { x: Math.cos(pl.orbitAngle) * pl.orbitRadius, y: Math.sin(pl.orbitAngle) * pl.orbitRadius }
      : (ast ?? st ?? modSt ?? dr ?? der ?? wr ?? fl ?? vessel ?? host);
    const distBucket = pos ? Math.round(Math.hypot(pos.x - p.x, pos.y - p.y) / 15) : -1;
    const opOnPl = pl ? snap.outposts.find((o) => o.planetId === pl.id) : null;
    const key = `sys:${snap.currentSystemId}:${tid}:${vessel ? JSON.stringify(this.vesselText(snap, vessel)) : ''}:${ast?.amount ?? ''}:${Math.ceil(astEst?.secondsToFull ?? 0)}:${dr ? `${Math.ceil(dr.shield)}/${Math.ceil(dr.hull)}` : ''}:${opOnPl?.tier ?? ''}:${pl ? snap.planetInfo?.[pl.id]?.traits.length : ''}:${distBucket}:${p.dockedStationId ?? ''}:${modSt ? `${getStorageUsed(modSt.storage)}/${Math.round(modSt.shield)}` : ''}:${this.confirmRecycleStructId ?? ''}:${fl?.state ?? ''}:${Math.round((fl?.cycleProgress ?? 0) * 10)}:${fl?.totalCreditsGenerated ?? ''}`;
    if (!force && key === this.lastInspectorKey) return;
    this.lastInspectorKey = key;

    if (ast) {
      const res = RESOURCES[ast.resourceId];
      const dist = Math.hypot(ast.x - p.x, ast.y - p.y);
      const heavy = isHeavy(p.hullId);
      const fillLabel = heavy ? 'Too big to mine' : !astEst || astEst.unitsToFillCargo <= 0 ? 'Cargo Full' : formatEta(astEst.secondsToFull / snap.timeScale);
      const depleteLabel = astEst && !heavy ? formatEta(astEst.secondsToDeplete / snap.timeScale) : '—';
      this.setText('inspector-sub', 'ASTEROID VEIN');
      body.innerHTML = `
        <div class="vw-target-title">${escapeHtml(ast.name)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">MINERAL</div><span class="vw-with-ico" style="color:${res.color}">${icon(ast.resourceId)}${escapeHtml(res.name)}</span></div>
          <div><div class="vw-kv-label">REMAINING</div>${ast.amount} / ${ast.maxAmount}</div>
          <div><div class="vw-kv-label">MARKET SELL</div>${snap.activeMarketPrices[ast.resourceId]?.sellPrice ?? res.basePrice} cr / u</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
          <div><div class="vw-kv-label">CARGO FULL ETA</div><span class="text-teal">${fillLabel}</span></div>
          <div><div class="vw-kv-label">VEIN DEPLETES</div><span class="${astEst?.depletesBeforeFull ? 'text-amber' : ''}">${depleteLabel}</span></div>
        </div>
        <div class="vw-action-row">
          ${heavy ? '' : '<button id="act-mine" class="vw-btn vw-btn-amber">Mine Vein</button>'}
          <button id="act-orbit" class="vw-btn vw-btn-ghost">Orbit</button>
        </div>
      `;
      body.querySelector('#act-mine')?.addEventListener('click', () => this.dispatch({ type: 'MINE', targetId: ast.id }));
      body.querySelector('#act-orbit')?.addEventListener('click', () => this.dispatch({ type: 'ORBIT', targetId: ast.id, radius: Math.round(ast.radius + 36) }));
    } else if (st) {
      const dist = Math.hypot(st.x - p.x, st.y - p.y);
      this.setText('inspector-sub', 'CORE STATION');
      body.innerHTML = `
        <div class="vw-target-title">${escapeHtml(st.name)}</div>
        <p class="vw-muted-note">${escapeHtml(st.role)}</p>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
          <div><div class="vw-kv-label">DOCK RING</div>${st.dockRadius} u</div>
        </div>
        <div class="vw-action-row">
          <button id="act-dock" class="vw-btn vw-btn-accent">${p.dockedStationId === st.id ? 'Open Station' : 'Dock at Station'}</button>
        </div>
      `;
      body.querySelector('#act-dock')?.addEventListener('click', () => {
        if (p.dockedStationId === st.id) {
          this.stationModalManuallyClosed = false;
          this.renderStationModal(this.transport.getSnapshot(), true);
        } else this.dispatch({ type: 'DOCK', targetId: st.id });
      });
    } else if (modSt) {
      const isOwned = snap.structures.some((x) => x.id === modSt.id);
      const vaultUsed = getStorageUsed(modSt.storage);
      const refund = computeStructureSalvageRefund(modSt.grid);
      const confirming = this.confirmRecycleStructId === modSt.id;
      const dist = Math.hypot(modSt.x - p.x, modSt.y - p.y);
      const sharedInfo = 'ownerCallsign' in modSt ? (modSt as SharedModularStructure) : null;
      this.setText('inspector-sub', modSt.hasJumpRelay ? 'RELAY STATION' : 'MODULAR STATION');
      body.innerHTML = `
        <div class="vw-target-title text-teal">${escapeHtml(modSt.name)}</div>
        ${sharedInfo ? `<div class="vw-mono-dim">Owner: ${escapeHtml(sharedInfo.ownerCallsign)} · ${escapeHtml(sharedInfo.accessMode)}${sharedInfo.tollCredits > 0 ? ` · Toll ${sharedInfo.tollCredits} cr` : ''}</div>` : ''}
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">SHIELD</div>${Math.round(modSt.shield)} / ${Math.round(modSt.maxShield)}</div>
          <div><div class="vw-kv-label">DOCK RING</div>${STRUCTURE_DOCK_RADIUS} u</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
          <div><div class="vw-kv-label">SERVICES</div>${modSt.hasMarket ? 'MKT ' : ''}${modSt.hasShipyard ? 'SYD ' : ''}${modSt.hasJumpRelay ? 'RLY' : 'HUB'}</div>
        </div>
        <div class="vw-action-row">
          <button id="act-dock" class="vw-btn vw-btn-accent">${p.dockedStationId === modSt.id ? 'Open Station' : 'Dock'}</button>
          ${isOwned ? '<button id="act-edit-grid" class="vw-btn vw-btn-amber">Edit 5×5 Grid</button>' : ''}
          ${
            isOwned
              ? vaultUsed > 0
                ? `<button id="act-recycle-struct" class="vw-btn vw-btn-ghost" disabled title="Empty station cargo vault before recycling">Vault (${vaultUsed} m³)</button>`
                : `<button id="act-recycle-struct" class="vw-btn ${confirming ? 'vw-btn-danger' : 'vw-btn-ghost'}">${confirming ? 'Confirm Recycle!' : `Recycle (+${refund.credits.toLocaleString()} cr)`}</button>`
              : ''
          }
          ${sharedInfo ? nameMenuButton(snap.multiplayer, 'station', modSt.id, sharedInfo.ownerId, this.mpState.nameMenuId) : ''}
        </div>
        ${sharedInfo ? nameMenuActions(snap.multiplayer, 'station', modSt.id, sharedInfo.ownerId, sharedInfo.ownerCallsign, this.mpState.nameMenuId) : ''}
      `;
      this.bindNames(body);
      body.querySelector('#act-dock')?.addEventListener('click', () => {
        if (p.dockedStationId === modSt.id) {
          this.stationModalManuallyClosed = false;
          this.renderStationModal(this.transport.getSnapshot(), true);
        } else this.dispatch({ type: 'DOCK', targetId: modSt.id });
      });
      body.querySelector('#act-edit-grid')?.addEventListener('click', () => {
        this.empireState.editingStructureId = modSt.id;
        this.empireState.draftGrid = { ...modSt.grid };
        this.empireState.draftName = modSt.name;
        this.openEmpireModal('build');
      });
      body.querySelector('#act-recycle-struct')?.addEventListener('click', () => {
        if (this.confirmRecycleStructId !== modSt.id) {
          this.confirmRecycleStructId = modSt.id;
          this.renderHud(this.transport.getSnapshot(), true);
          return;
        }
        this.confirmRecycleStructId = null;
        this.dispatch({ type: 'DECOMMISSION_STRUCTURE', structureId: modSt.id });
        this.renderHud(this.transport.getSnapshot(), true);
      });
    } else if (pl) {
      const deployCost = getOutpostDeployCost(sys.star.security);
      const canDeploy = !opOnPl && snap.unlockedResearch.includes('outpost_automation') && p.credits >= deployCost;
      this.setText('inspector-sub', opOnPl ? opOnPl.tier.toUpperCase() : 'PLANET');
      body.innerHTML = `
        <div class="vw-target-title">${escapeHtml(pl.name)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">RICHNESS</div>${Math.round(pl.richness * 100)}%</div>
          <div><div class="vw-kv-label">PRIMARY</div>${escapeHtml(RESOURCES[pl.primaryResource].shortName)}</div>
          <div><div class="vw-kv-label">SECONDARY</div>${escapeHtml(RESOURCES[pl.secondaryResource].shortName)}</div>
        </div>
        ${describePlanet(snap, pl.id)}
        <div class="vw-action-row">
          ${
            opOnPl
              ? `<button id="act-manage-pl" class="vw-btn vw-btn-accent">Manage</button>
                 <button id="act-collect-pl" class="vw-btn vw-btn-amber">Collect Ore</button>
                 ${opOnPl.refineryLevel > 0 ? '<button id="act-refuel-pl" class="vw-btn vw-btn-ghost">Refuel</button>' : ''}`
              : `<button id="act-deploy-pl" class="vw-btn vw-btn-amber" ${canDeploy ? '' : 'disabled'}>Deploy Outpost (${deployCost.toLocaleString()} cr)</button>`
          }
          <button id="act-explore-pl" class="vw-btn vw-btn-accent">Explore</button>
          <button id="act-orbit" class="vw-btn vw-btn-ghost">Orbit</button>
        </div>
      `;
      body.querySelector('#act-explore-pl')?.addEventListener('click', () => this.openPlanet(pl.id));
      body.querySelector('#act-manage-pl')?.addEventListener('click', () => this.openEmpireModal('outposts'));
      body.querySelector('#act-collect-pl')?.addEventListener('click', () => opOnPl && this.dispatch({ type: 'COLLECT_OUTPOST', outpostId: opOnPl.id }));
      body.querySelector('#act-refuel-pl')?.addEventListener('click', () => opOnPl && this.dispatch({ type: 'REFUEL_AT_OUTPOST', outpostId: opOnPl.id }));
      body.querySelector('#act-deploy-pl')?.addEventListener('click', () => this.dispatch({ type: 'DEPLOY_OUTPOST', planetId: pl.id }));
      body.querySelector('#act-orbit')?.addEventListener('click', () => this.dispatch(orbitPlanet(this.transport.getSnapshot(), pl.id)));
    } else if (dr) {
      const dist = Math.hypot(dr.x - p.x, dr.y - p.y);
      const def = DRONE_TYPES[dr.variant];
      const cover = dr.covered ? coverOf(dr) : wardenOver(sys.drones, dr) ? 'By a Warden' : 'None';
      this.setText('inspector-sub', def.label.toUpperCase());
      body.innerHTML = `
        <div class="vw-target-title text-danger">${escapeHtml(dr.name)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">SHIELD</div>${Math.ceil(dr.shield)} / ${Math.round(dr.maxShield)}</div>
          <div><div class="vw-kv-label">HULL</div>${Math.ceil(dr.hull)} / ${Math.round(dr.maxHull)}</div>
          <div><div class="vw-kv-label">DAMAGE</div>${[def.dps ? `${def.dps} DPS` : '', def.beam ? `${def.beam.damage} beam` : '', def.mines ? `${def.mines.damage} mines` : ''].filter(Boolean).join(' + ')}</div>
          <div><div class="vw-kv-label">ARMOUR</div>${def.armour ? `${Math.round(def.armour * 100)}%` : 'None'}</div>
          <div><div class="vw-kv-label">COVER</div>${cover}</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
        </div>
        <p class="vw-item-desc">${def.tip}</p>
        <div class="vw-action-row">
          <button id="act-attack" class="vw-btn vw-btn-danger" ${dr.covered ? 'disabled' : ''}>Engage Target</button>
          <button id="act-orbit" class="vw-btn vw-btn-ghost">Orbit</button>
        </div>
      `;
      body.querySelector('#act-attack')?.addEventListener('click', () => this.engage(dr.id));
      body.querySelector('#act-orbit')?.addEventListener('click', () => this.dispatch({ type: 'ORBIT', targetId: dr.id, radius: 130 }));
    } else if (der) {
      const dist = Math.hypot(der.x - p.x, der.y - p.y);
      this.setText('inspector-sub', 'DERELICT HULK');
      body.innerHTML = `
        <div class="vw-target-title text-amber">${escapeHtml(der.name)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">STATUS</div>${der.salvaged ? 'Cleared' : 'Relics Detected'}</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
        </div>
        <div class="vw-action-row"><button id="act-salvage" class="vw-btn vw-btn-amber" ${der.salvaged ? 'disabled' : ''}>${der.salvaged ? 'Salvaged' : 'Salvage Relics'}</button></div>
      `;
      body.querySelector('#act-salvage')?.addEventListener('click', () => this.dispatch({ type: 'SALVAGE', targetId: der.id }));
    } else if (vessel || host) {
      const { title, sub, act } = vessel ? this.vesselText(snap, vessel) : this.hostText(snap, host!);
      this.setText('inspector-sub', 'BIG SHIP');
      body.innerHTML = `
        <div class="vw-target-title">${escapeHtml(title)}</div>
        <p class="vw-muted-note">${escapeHtml(sub)}</p>
        ${act ? `<div class="vw-action-row"><button id="act-vessel" class="vw-btn vw-btn-accent">${act.label}</button></div>` : ''}
      `;
      body.querySelector('#act-vessel')?.addEventListener('click', () => this.dispatch(act!.cmd));
    } else if (wr) {
      const dist = Math.hypot(wr.x - p.x, wr.y - p.y);
      const lootDesc = Object.entries(wr.cargo)
        .filter(([, q]) => (q ?? 0) > 0)
        .map(([id, q]) => `${q} ${RESOURCES[id as ResourceId].shortName}`)
        .join(', ');
      this.setText('inspector-sub', wr.origin !== 'player' ? 'SALVAGE WRECK' : !snap.multiplayer || wr.name === `${snap.multiplayer.callsign} Wreck` ? 'YOUR WRECK' : "ANOTHER PILOT'S WRECK");
      body.innerHTML = `
        <div class="vw-target-title text-amber">${escapeHtml(wr.name)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">CONTENTS</div>${escapeHtml(lootDesc || 'Empty')}</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
        </div>
        <div class="vw-action-row"><button id="act-salvage" class="vw-btn vw-btn-amber">Recover Cargo</button></div>
      `;
      body.querySelector('#act-salvage')?.addEventListener('click', () => this.dispatch({ type: 'SALVAGE', targetId: wr.id }));
    } else if (fl) {
      const dist = Math.hypot(fl.x - p.x, fl.y - p.y);
      const homeName = starById(snap.knownStars, fl.homeSystemId)?.name ?? fl.homeSystemId;
      const tgtName = starById(snap.knownStars, fl.targetSystemId)?.name ?? fl.targetSystemId;
      const colCls = fl.role === 'escort' ? 'text-teal' : fl.role === 'hauler' ? 'text-amber' : 'text-success';
      this.setText('inspector-sub', `AI ${fl.role.toUpperCase()}`);
      body.innerHTML = `
        <div class="vw-target-title ${colCls}">${escapeHtml(fl.name)}</div>
        <div class="vw-mono-dim">${escapeHtml(tgtName)} → ${escapeHtml(homeName)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">STATE</div>${fleetStateLabel(fl)}</div>
          <div><div class="vw-kv-label">CYCLE</div>${Math.round(fl.cycleProgress * 100)}%</div>
          <div><div class="vw-kv-label">RESOURCE</div>${escapeHtml(RESOURCES[fl.resourceId].shortName)}</div>
          <div><div class="vw-kv-label">MOVED</div>${fl.totalUnitsMoved}</div>
          <div><div class="vw-kv-label">DISTANCE</div>${Math.round(dist)} u</div>
        </div>
        <div class="vw-action-row">
          <button id="act-focus-fl" class="vw-btn vw-btn-accent">Focus Camera</button>
          <button id="act-manage-fl" class="vw-btn vw-btn-ghost">Manage Fleet</button>
        </div>
      `;
      body.querySelector('#act-focus-fl')?.addEventListener('click', () => {
        this.cameraFollow = false;
        this.cam.sysX = fl.x;
        this.cam.sysY = fl.y;
      });
      body.querySelector('#act-manage-fl')?.addEventListener('click', () => this.openEmpireModal('fleet'));
    } else {
      this.setText('inspector-sub', 'NONE');
      body.innerHTML = `<p class="vw-muted-note">Left-click a contact to inspect, or right-click space/objects to issue direct commands.</p>`;
    }
  }

  private renderContactsList(snap: SimStateSnapshot, force: boolean): void {
    const container = document.getElementById('contacts-list');
    if (!container) return;

    if (this.mode === 'archipelago') {
      const { rows, more } = listStars(snap, this.starSearch, this.bookmarks);
      const key = `map:${snap.currentSystemId}:${snap.instantJump}:${this.selectedStarId}:${snap.chartedSystemIds.size}:${this.starSearch}:${this.bookmarks.size}:${snap.relayLinks.length}:${readingsKey(snap)}`;
      if (!force && key === this.lastContactsKey) return;
      this.lastContactsKey = key;

      this.setText('contacts-heading', 'CHARTED SYSTEMS');
      this.setText('contacts-count', `${snap.chartedSystemIds.size}`);
      const here = snap.activeSystem.star;
      this.starListBox(container).innerHTML = (this.starSearch ? '' : readingsHtml(snap)) + rows
        .map((star) => {
          const isCur = star.id === snap.currentSystemId;
          const isSel = star.id === this.selectedStarId;
          const dotColor = star.security === 'CORE' ? '#5bbd86' : star.security === 'FRONTIER' ? '#e5a445' : '#e05a4f';
          return `
            <button class="vw-contact-row ${isSel ? 'selected' : ''}" data-star-id="${escapeHtml(star.id)}" type="button">
              <span class="vw-contact-left">
                <span class="vw-dot" style="background:${dotColor}"></span>
                <span class="vw-contact-name">${escapeHtml(star.name)}${isCur ? ' ★' : ''}${this.bookmarks.has(star.id) ? ' ⚑' : ''}</span>
              </span>
              <span class="vw-contact-meta">${snap.chartedSystemIds.has(star.id) ? `${planetsLabel(star)} · ` : 'uncharted · '}${landmarkNote(snap, star.id) ? `${landmarkNote(snap, star.id)!.label} · ` : ''}${Math.hypot(star.x - here.x, star.y - here.y).toFixed(0)} LY</span>
            </button>`;
        })
        .join('') + this.starListEnd(more, rows.length);
      this.bindReadings(container, snap);
      container.querySelectorAll<HTMLButtonElement>('[data-star-id]').forEach((btn) =>
        btn.addEventListener('click', () => {
          this.selectedStarId = btn.dataset.starId!;
          const st = starById(snap.knownStars, this.selectedStarId);
          if (st) {
            this.cam.mapX = st.x;
            this.cam.mapY = st.y;
          }
          this.renderHud(this.transport.getSnapshot(), true);
        }),
      );
      return;
    }

    if (snap.player.jumpTransit) {
      const key = `transit-contacts:${snap.player.jumpTransit.targetSystemId}`;
      if (!force && key === this.lastContactsKey) return;
      this.lastContactsKey = key;
      this.setText('contacts-heading', 'SYSTEM CONTACTS');
      this.setText('contacts-count', '—');
      container.innerHTML = `<p class="vw-muted-note">Local sensors offline inside lightspeed slipstream. Arriving in ${escapeHtml(snap.player.jumpTransit.targetSystemName)}.</p>`;
      return;
    }

    const sys = snap.activeSystem;
    const p = snap.player;
    const localStructs = snap.multiplayer?.sharedStructures?.length
      ? snap.multiplayer.sharedStructures.filter((s) => s.systemId === sys.star.id)
      : snap.structures.filter((s) => s.systemId === sys.star.id);
    const localFleet = snap.fleetShips.filter(
      (sh) => getAutomatedShipVisibleSystemId(sh) === sys.star.id && (sh.x !== 0 || sh.y !== 0),
    );
    const key = `sys:${sys.star.id}:${p.selectedTargetId}:${localStructs.length}:${sys.drones.length}:${sys.wrecks.length}:${sys.asteroids.map((a) => `${a.id}=${a.amount}`).join(',')}:${snap.outposts.length}:${localFleet.map((f) => `${f.id}:${f.state}`).join(',')}`;
    if (!force && key === this.lastContactsKey) return;
    this.lastContactsKey = key;

    this.setText('contacts-heading', 'SYSTEM CONTACTS');
    const rows: Array<{ id: string; name: string; color: string; icon?: string; meta: string; action: 'dock' | 'mine' | 'attack' | 'salvage' | 'orbit' | 'focus' }> = [];
    for (const st of sys.stations) rows.push({ id: st.id, name: st.name, color: '#4cc9c0', meta: 'HUB', action: 'dock' });
    for (const ms of localStructs) rows.push({ id: ms.id, name: ms.name, color: ms.hasJumpRelay ? '#5de0d6' : '#4cc9c0', meta: ms.hasJumpRelay ? 'RELAY' : 'MOD', action: 'dock' });
    for (const sh of localFleet) {
      const col = sh.role === 'escort' ? '#4cc9c0' : sh.role === 'hauler' ? '#e5a445' : '#5bbd86';
      rows.push({ id: sh.id, name: sh.name, color: col, meta: `AI ${sh.role.toUpperCase()}`, action: 'focus' });
    }
    for (const pl of sys.planets) {
      const op = snap.outposts.find((o) => o.planetId === pl.id);
      rows.push({ id: pl.id, name: pl.name, color: op ? '#5bbd86' : pl.color, meta: op ? (op.tier === 'colony' ? 'COLONY' : 'OUTPST') : 'PLANET', action: 'orbit' });
    }
    for (const dr of sys.drones) if (!dr.covered) rows.push({ id: dr.id, name: dr.name, color: '#e05a4f', meta: DRONE_TYPES[dr.variant].label.toUpperCase(), action: 'attack' });
    for (const der of sys.derelicts) rows.push({ id: der.id, name: der.name, color: der.salvaged ? '#64768c' : '#f2cc8f', meta: der.salvaged ? 'EMPTY' : 'RELIC', action: 'salvage' });
    for (const wr of sys.wrecks) rows.push({ id: wr.id, name: wr.name, color: wr.origin === 'player' ? '#4cc9c0' : '#e5a445', meta: 'WRECK', action: 'salvage' });
    for (const ast of sys.asteroids) {
      const res = RESOURCES[ast.resourceId];
      rows[res.hidden ? 'unshift' : 'push']({ id: ast.id, name: `${res.name} (${ast.amount})`, color: res.color, icon: ast.resourceId, meta: res.shortName, action: 'mine' });
    }

    this.setText('contacts-count', `${rows.length}`);
    container.innerHTML = rows
      .map(
        (r) => `
          <button class="vw-contact-row ${p.selectedTargetId === r.id ? 'selected' : ''}" data-cid="${escapeHtml(r.id)}" data-act="${r.action}" type="button">
            <span class="vw-contact-left">
              ${r.icon ? icon(r.icon) : `<span class="vw-dot" style="background:${r.color}"></span>`}
              <span class="vw-contact-name">${escapeHtml(r.name)}</span>
            </span>
            <span class="vw-contact-meta">${r.meta}</span>
          </button>`,
      )
      .join('');
    container.querySelectorAll<HTMLButtonElement>('[data-cid]').forEach((btn) => {
      btn.addEventListener('click', () => {
        this.dispatch({ type: 'SELECT_TARGET', targetId: btn.dataset.cid! });
        this.renderHud(this.transport.getSnapshot(), true);
      });
      btn.addEventListener('dblclick', () => {
        const id = btn.dataset.cid!;
        const act = btn.dataset.act!;
        if (act === 'focus') {
          const targetFl = localFleet.find((f) => f.id === id);
          if (targetFl) {
            this.cameraFollow = false;
            this.cam.sysX = targetFl.x;
            this.cam.sysY = targetFl.y;
          }
          return;
        }
        if (act === 'mine') this.dispatch({ type: 'MINE', targetId: id });
        else if (act === 'dock') this.dispatch({ type: 'DOCK', targetId: id });
        else if (act === 'attack') this.engage(id);
        else if (act === 'salvage') this.dispatch({ type: 'SALVAGE', targetId: id });
        else if (act === 'orbit') this.dispatch(orbitPlanet(this.transport.getSnapshot(), id));
        this.renderHud(this.transport.getSnapshot(), true);
      });
    });
  }

  private dumpOpen: ResourceId | null = null;

  /** Lines of the hold, each with a way to dump it once undocked. */
  private cargoLines(snap: SimStateSnapshot): string {
    const p = snap.player;
    const canDump = !p.dockedStationId && !p.jumpTransit;
    const button = (attrs: string, text: string, kind = 'ghost') =>
      `<button class="vw-btn vw-btn-xs vw-btn-${kind}" ${attrs} type="button">${text}</button>`;
    return RESOURCE_IDS.map((id): [ResourceId, number] => [id, p.cargo[id] ?? 0])
      .filter(([, qty]) => qty > 0)
      .sort(([a], [b]) => goodsRank(a) - goodsRank(b))
      .map(([id, qty]) => {
        const res = RESOURCES[id];
        const line = (right: string) =>
          `<div class="vw-cargo-line"><span class="vw-with-ico" style="color:${res.color}">${icon(id)}${escapeHtml(res.name)} ×${qty}</span><span class="vw-cargo-actions">${right}</span></div>`;
        if (canDump && this.dumpOpen === id) {
          const half = Math.ceil(qty / 2);
          return line(
            (qty > 20 ? button(`data-dump="${id}" data-units="10"`, 'Dump 10') : '') +
              (qty > 1 ? button(`data-dump="${id}" data-units="${half}"`, `Dump ${half}`) : '') +
              button(`data-dump="${id}" data-units="${qty}"`, 'Dump all', 'danger') +
              button('data-dump-open=""', 'Cancel'),
          );
        }
        const value = qty * (snap.activeMarketPrices[id]?.sellPrice ?? res.basePrice);
        return line(
          (id === 'deuterium'
            ? button('data-cargo="refine"', '+18 Fuel', 'accent')
            : id === 'ferrite' && canFieldRepair(snap)
              ? button('data-cargo="repair"', 'Patch hull', 'accent')
              : isMade(res)
                ? ''
                : `<span class="vw-mono-dim">${value.toLocaleString()} cr</span>`) +
            (canDump ? button(`data-dump-open="${id}" aria-label="Dump ${escapeHtml(res.name)}"`, 'Dump') : ''),
        );
      })
      .join('');
  }

  private bindCargoLines(box: HTMLElement): void {
    const refresh = () => this.renderHud(this.transport.getSnapshot(), true);
    box.querySelector('[data-cargo="refine"]')?.addEventListener('click', () => {
      this.dispatch({ type: 'REFINE_DEUTERIUM', units: 1 });
      this.transport.save?.();
      refresh();
    });
    box.querySelector('[data-cargo="repair"]')?.addEventListener('click', () => {
      this.dispatch({ type: 'FIELD_REPAIR' });
      refresh();
    });
    box.querySelectorAll<HTMLElement>('[data-dump-open]').forEach((b) =>
      b.addEventListener('click', () => {
        this.dumpOpen = (b.dataset.dumpOpen || null) as ResourceId | null;
        refresh();
      }),
    );
    box.querySelectorAll<HTMLElement>('[data-dump]').forEach((b) =>
      b.addEventListener('click', () => {
        this.dumpOpen = null;
        this.dispatch({ type: 'DUMP_CARGO', resourceId: b.dataset.dump as ResourceId, units: Number(b.dataset.units) });
        this.transport.save?.();
        refresh();
      }),
    );
  }

  private renderCargoMini(snap: SimStateSnapshot, force: boolean): void {
    const key = `${snap.cargoUsed}:${snap.stats.cargoCapacity}:${JSON.stringify(snap.player.cargo)}:${canFieldRepair(snap)}:${snap.player.dockedStationId}:${!!snap.player.jumpTransit}`;
    if (!force && key === this.lastCargoKey) return;
    this.lastCargoKey = key;

    this.setText('cargo-mini-stat', `${snap.cargoUsed.toFixed(0)}/${snap.stats.cargoCapacity} m³`);
    const box = document.getElementById('cargo-mini-list');
    if (!box) return;
    box.innerHTML = this.cargoLines(snap) || `<span class="vw-muted-note">Hold empty. Mine ore or salvage wrecks.</span>`;
    this.bindCargoLines(box);
  }

  private renderStationModal(snap: SimStateSnapshot, force: boolean): void {
    const modal = document.getElementById('station-modal');
    if (!modal) return;
    const docked = this.getDockedInfo(snap);
    if (!docked || this.stationModalManuallyClosed) {
      modal.classList.add('hidden');
      return;
    }
    modal.classList.remove('hidden');

    const isMp = this.transport.mode === 'multiplayer';
    // A ship has a deck and a workshop, and a station has everything else.
    const own = HULLS[snap.player.hullId];
    for (const b of document.querySelectorAll<HTMLElement>('#station-modal .vw-tab')) {
      if (b.dataset.tab === 'deck') b.classList.toggle('hidden', !docked.deck && !own?.hangar);
      else if (b.dataset.tab !== 'workshop' && b.dataset.tab !== 'orders') b.classList.toggle('hidden', Boolean(docked.deck));
      else if (b.dataset.tab === 'orders') b.classList.toggle('hidden', !isMp || Boolean(docked.deck));
    }
    document.getElementById('btn-undock')?.classList.toggle('hidden', !snap.player.dockedStationId);
    if (docked.deck ? this.stationTab !== 'workshop' && this.stationTab !== 'deck' : (!isMp && this.stationTab === 'orders') || (this.stationTab === 'deck' && !own?.hangar)) {
      this.stationTab = docked.deck ? 'deck' : 'market';
      this.syncStationTabActive();
    }

    const modalKey = JSON.stringify({
      id: docked.id,
      tab: this.stationTab,
      mode: this.transport.mode,
      hasMarket: docked.hasMarket,
      hasShipyard: docked.hasShipyard,
      hasJumpRelay: docked.hasJumpRelay,
      credits: Math.floor(snap.player.credits),
      cargo: snap.player.cargo,
      ship: [snap.player.shipId, snap.player.ships, snap.player.parts, snap.player.builds, this.fitting],
      tuning: snap.player.tuning,
      fuel: Math.floor(snap.player.fuel),
      hull: Math.floor(snap.player.hull),
      ins: [snap.player.insuranceTier, snap.player.insuredFor, Math.ceil(snap.player.claimWaitSec / 3600)],
      res: snap.unlockedResearch,
      fleetCount: snap.fleetShips.length,
      charted: snap.chartedSystemIds.size,
      fRole: this.empireState.fleetRole,
      fHome: this.empireState.fleetHomeId,
      fTgt: this.empireState.fleetTargetId,
      fRes: this.empireState.fleetResource,
      mkt: snap.activeMarketPrices,
      work: this.stationTab === 'workshop' ? workshopKey(snap, this.workshopState) : null,
      wh: snap.warehouses,
      deck: this.stationTab === 'deck' ? deckKey(snap) : null,
      yard: this.stationTab === 'shipyard' ? yardKey(snap) : null,
      allow: Math.floor(snap.exchangeAllowance / 50),
      allowMax: snap.allowanceMax,
      ords: snap.multiplayer?.marketOrders?.map((o) => `${o.id}:${o.remaining}`) ?? [],
      board: snap.board?.jobs.map((j) => `${j.title}:${j.kills}`) ?? [],
      hauls: this.stationTab === 'contracts' ? haulKey(snap, this.haulState) : null,
      ctrs: snap.multiplayer?.contracts?.map((c) => `${c.id}:${c.status}:${c.title}`) ?? [],
      names: [this.mpState.nameMenuId, snap.multiplayer?.guest, snap.multiplayer?.mustAccept],
      bpcs: snap.multiplayer?.bpcs?.map((b) => `${b.id}:${b.runsRemaining}`),
    });
    const content = document.getElementById('modal-tab-content');
    if (!content || (!force && (modalKey === this.lastModalKey || isPicking(content)))) return;
    this.lastModalKey = modalKey;

    const p = snap.player;
    const stats = snap.stats;
    this.setText('station-modal-title', docked.name);
    const capsLabel = docked.deck
      ? 'Flying factory · Refinery · Assembly Plant'
      : docked.isCore
      ? 'Core Trade Hub · Modular Fitting Bay · Shipyard · Void Underwriting'
      : [
          docked.ownerCallsign ? `Owner: ${docked.ownerCallsign}` : 'Player Station',
          docked.hasMarket ? 'Trade Market' : 'No Market',
          docked.hasShipyard ? 'Shipyard' : 'No Shipyard',
          docked.hasJumpRelay ? 'Jump Relay' : '',
        ]
          .filter(Boolean)
          .join(' · ');
    this.setText('station-modal-sub', capsLabel);
    this.setText('modal-credits', `${Math.floor(p.credits).toLocaleString()} cr`);

    const summary = document.getElementById('modal-ship-summary');
    // The Fitting tab lists the same numbers itself.
    summary?.classList.toggle('hidden', this.stationTab === 'fitting');
    if (summary) {
      summary.innerHTML = `
        <span>HULL: <strong>${escapeHtml(HULLS[p.hullId].name)}</strong></span>
        <span>JUMP: <strong class="text-teal">${stats.jumpRangeLY.toFixed(1)} LY</strong></span>
        <span>SCAN: <strong>${stats.scanRangeLY.toFixed(0)} LY</strong></span>
        <span>HAZARD: <strong class="text-amber">H${stats.hazardRating}</strong></span>
        <span>FUEL: <strong>${Math.floor(p.fuel)}/${stats.maxFuel}</strong></span>
        <span>WEAPON: <strong>${weaponPower(stats)}</strong></span>
        <span>CARGO: <strong>${snap.cargoUsed.toFixed(0)}/${stats.cargoCapacity} m³</strong></span>
      `;
    }

    const getSnap = () => this.transport.getSnapshot();
    const redraw = () => this.renderHud(getSnap(), true);
    const refocus = keepFocus(content);
    const restoreInputs = keepInputs(content);
    if (this.stationTab === 'deck') {
      content.innerHTML = renderDeckHtml(snap);
      bindDeckEvents(content, (cmd) => this.dispatch(cmd));
      refocus();
    } else if (this.stationTab === 'market') {
      if (!docked.hasMarket) {
        content.innerHTML = `<div class="vw-card"><p class="vw-muted-note">This station does not have a Trade Exchange Core installed. Add an <strong>MKT</strong> tile in the 5×5 Grid Builder to trade here.</p></div>`;
        return;
      }
      content.innerHTML = renderMarketTabHtml(snap, this.moveState);
      bindMarketTabEvents(content, this.moveState, getSnap, (cmd) => this.dispatch(cmd), redraw);
      refocus();
      restoreInputs();
    } else if (this.stationTab === 'workshop') {
      content.innerHTML = renderWorkshopHtml(snap, this.workshopState, docked.hasMarket, this.moveState);
      bindWorkshopEvents(content, this.workshopState, (cmd) => this.dispatch(cmd), redraw);
      bindAmountEvents(content, this.moveState, (id) => getStationChoice(getSnap(), id as ResourceId, docked.hasMarket), (cmd) => this.dispatch(cmd), redraw);
      refocus();
      restoreInputs();
    } else if (this.stationTab === 'fitting') {
      if (!docked.hasMarket && !docked.hasShipyard) {
        content.innerHTML = `<div class="vw-card"><p class="vw-muted-note">Fitting parts requires a Trade Exchange Core (MKT) or an Automated Shipyard Bay (SYD) at this station.</p></div>`;
        return;
      }
      const scrolled = content.querySelector('.vw-yard-sheet-body')?.scrollTop ?? 0;
      settleTrial(p, this.fitting);
      content.innerHTML = renderFittingHtml(snap, this.fitting, docked.hasMarket) + renderTuningHtml(snap, docked.hasMarket);
      const sheet = content.querySelector('.vw-yard-sheet-body');
      if (sheet) sheet.scrollTop = scrolled;
      refocus();
      restoreInputs();
      const act = (cmd: SimCommand) => {
        this.dispatch(cmd);
        redraw();
      };
      bindTuningEvents(content, act);
      bindFittingEvents(content, snap, this.fitting, {
        dispatch: (cmd) => this.dispatch(cmd),
        make: (id) => this.openWorkshopFor(id),
        change: (what) => {
          const small = window.matchMedia('(max-width: 900px) and (min-height: 501px)').matches;
          // On a phone the parts cover the ship, so they make way once one is chosen.
          if (small && what === 'parts') this.fitting.picked = null;
          redraw();
          const body = document.getElementById('modal-tab-content')!;
          if (what === 'picked') {
            const parts = body.querySelector('.vw-yard-sheet-body');
            if (parts) parts.scrollTop = 0;
            const slot = body.querySelector<HTMLElement>('.vw-yard-slot.active');
            if (!small) body.querySelector('.vw-yard-sheet')?.scrollIntoView({ block: 'nearest' });
            else if (slot) body.scrollTop += slot.getBoundingClientRect().top - body.getBoundingClientRect().top - 12;
          } else if (small && what === 'parts') body.querySelector(this.fitting.trial ? '[data-testid="trial"]' : '[data-testid="ship-slots"]')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
        },
      });
    } else if (this.stationTab === 'shipyard') {
      const yard = renderYardHtml(snap);
      const act = (cmd: SimCommand) => {
        this.dispatch(cmd);
        this.renderHud(this.transport.getSnapshot(), true);
      };
      if (!docked.hasShipyard) {
        const moored = p.ships.filter((s) => s.place?.stationId === p.dockedStationId);
        content.innerHTML = yard || moored.length ? `${yard}${renderHangarHtml(snap, moored)}` : `<div class="vw-card"><p class="vw-muted-note">Commissioning hulls and AI fleet ships requires an Automated Shipyard Bay (SYD) tile or Core Exchange.</p></div>`;
        bindHangarEvents(content, p, act, (id) => this.openWorkshopFor(id));
        bindYardEvents(content, act);
        return;
      }
      content.innerHTML = `
        <div class="vw-section-label">AUTOMATED AI FLEET SHIPS</div>
        ${renderFleetCommissionCardHtml(snap, this.empireState, { showEmpireShortcuts: true })}
        ${yard}
        ${renderHangarHtml(snap)}`;
      bindYardEvents(content, act);
      bindFleetCommissionEvents(
        content,
        snap,
        this.empireState,
        (cmd) => {
          this.dispatch(cmd);
          this.buzz(8);
          this.lastModalKey = '';
        },
        () => {
          this.lastModalKey = '';
          this.renderStationModal(this.transport.getSnapshot(), true);
          this.renderHud(this.transport.getSnapshot(), true);
        },
        (tab) => {
          this.openEmpireModal(tab);
        },
      );
      bindHangarEvents(
        content,
        p,
        act,
        (id) => this.openWorkshopFor(id),
      );
    } else if (this.stationTab === 'orders') {
      content.innerHTML = renderOrdersTabHtml(snap);
      bindMpStationEvents(content, snap, (cmd) => {
        this.dispatch(cmd);
        this.lastModalKey = '';
      });
      restoreInputs();
    } else if (this.stationTab === 'contracts') {
      content.innerHTML = renderHaulsHtml(snap, this.haulState, this.mpState.nameMenuId) + renderContractsTabHtml(snap, this.mpState);
      this.bindNames(content);
      const act = (cmd: SimCommand | MultiplayerCommand) => {
        this.dispatch(cmd);
        this.lastModalKey = '';
      };
      bindHaulEvents(content, this.haulState, getSnap, act, redraw, (id) => this.showOnMap(id));
      bindMpStationEvents(content, snap, act);
      refocus();
      restoreInputs();
    } else {
      const fuelMissing = Math.max(0, stats.maxFuel - p.fuel);
      const fuelCost = Math.ceil(fuelMissing * FUEL_PRICE_PER_UNIT);
      const hullMissing = Math.max(0, stats.maxHull - p.hull);
      const repairCost = Math.ceil(hullMissing * Math.min(1, HULLS[p.hullId].maxHull / stats.maxHull) * REPAIR_PRICE_PER_HP - 1e-9);
      content.innerHTML = `
        <div class="vw-grid-2">
          <div class="vw-item-card">
            <div><div class="vw-item-top"><span class="vw-item-name">Station Fuel Depot</span><span class="vw-mono-dim">${Math.floor(p.fuel)} / ${stats.maxFuel}</span></div><p class="vw-item-desc">Top off jump fuel tanks before a Void Gulf crossing.</p></div>
            <button id="btn-refuel" class="vw-btn vw-btn-accent" ${!docked.hasMarket || fuelMissing < 1 || p.credits < 2 ? 'disabled' : ''}>${fuelMissing < 1 ? 'Tanks Full' : `Refuel All · ${fuelCost} cr`}</button>
          </div>
          <div class="vw-item-card">
            <div><div class="vw-item-top"><span class="vw-item-name">Drydock Hull Repair</span><span class="vw-mono-dim">${Math.ceil(p.hull)} / ${stats.maxHull} HP</span></div><p class="vw-item-desc">Restore hull plating damaged by Frontier hazards or drones.</p></div>
            <button id="btn-repair" class="vw-btn vw-btn-amber" ${!docked.hasMarket || hullMissing < 1 || p.credits < repairCost ? 'disabled' : ''}>${hullMissing < 1 ? 'Hull 100%' : `Repair Hull · ${repairCost} cr`}</button>
          </div>
        </div>
        <div class="vw-section-label" style="margin-top:6px">DISTANCE-SCALED VOID INSURANCE (SHIP VALUE: ${stats.totalAssetValue.toLocaleString()} cr)</div>
        <p class="vw-muted-note">${this.insuranceNote(snap)}</p>
        <div class="vw-grid-2">
          ${INSURANCE_LIST.map((pol) => {
            const held = p.insuranceTier === pol.id;
            // A policy can be raised after the ship gained value, but not one that still gives back the ship.
            const topUp = held && p.insuredFor > 0 && stats.totalAssetValue > p.insuredFor;
            const active = held && !topUp;
            const nothing = pol.premiumRate > 0 && stats.totalAssetValue === 0;
            const quote = quoteInsuranceFromSnapshot(snap, pol.id);
            const canAfford = p.credits >= quote;
            return `
              <div class="vw-item-card ${active ? 'equipped' : ''}">
                <div><div class="vw-item-top"><span class="vw-item-name">${escapeHtml(pol.name)}</span><span class="vw-mono-dim">${pol.maxDistanceLY === Infinity ? '∞ LY' : `≤ ${pol.maxDistanceLY} LY`}</span></div><p class="vw-item-desc">${escapeHtml(pol.description)}</p></div>
                <button class="vw-btn vw-btn-xs ${active ? 'vw-btn-ghost' : 'vw-btn-amber'}" data-ins-id="${escapeHtml(pol.id)}" ${!docked.hasMarket || active || nothing || !canAfford ? 'disabled' : ''}>
                  ${active ? 'Active Coverage' : nothing ? 'Nothing to insure' : topUp ? `Raise Cover · ${quote.toLocaleString()} cr` : pol.premiumRate === 0 ? 'Select Free Core Tow' : `Bind Policy · ${quote.toLocaleString()} cr`}
                </button>
              </div>`;
          }).join('')}
        </div>`;
      content.querySelector('#btn-refuel')?.addEventListener('click', () => {
        this.dispatch({ type: 'REFUEL' });
        this.renderHud(this.transport.getSnapshot(), true);
      });
      content.querySelector('#btn-repair')?.addEventListener('click', () => {
        this.dispatch({ type: 'REPAIR_HULL' });
        this.renderHud(this.transport.getSnapshot(), true);
      });
      content.querySelectorAll<HTMLButtonElement>('[data-ins-id]').forEach((btn) =>
        btn.addEventListener('click', () => {
          this.dispatch({ type: 'BUY_INSURANCE', tierId: btn.dataset.insId as keyof typeof INSURANCE_POLICIES });
          this.renderHud(this.transport.getSnapshot(), true);
        }),
      );
    }
  }

  /** What the pilot's insurance would pay now. */
  private insuranceNote(snap: SimStateSnapshot): string {
    const { insuranceTier, insuredFor, claimWaitSec } = snap.player;
    const share = Math.round(RULES.insurance.payShare * 100);
    const { name } = HULLS[snap.player.hullId];
    const insured = INSURANCE_POLICIES[insuranceTier].premiumRate > 0;
    let now = '';
    if (insured && insuredFor === 0) now = ' Yours is from before the change, and gives back the whole ship once.';
    else if (claimWaitSec > 0) now = ` <span class="text-danger">Insurance already paid for a ${name}. For the next ${Math.ceil(claimWaitSec / 3600)} h, losing another only gives back what its policy cost.</span>`;
    else if (insured) now = ` Yours pays <strong>${insurancePayout(insuredFor, snap.stats.totalAssetValue).toLocaleString()} cr</strong>.`;
    return `Each ship has its own policy. This one is for the ${name} you fly. If you lose it, the policy pays ${share}% of its value in credits. Ship value is that of the goods it is made of.${now}`;
  }

  /** Shows how to make a module or hull that no shop sells. */
  private openWorkshopFor(gear: string): void {
    this.workshopState = { item: CRATES.get(gear)!, count: 1 };
    this.stationTab = 'workshop';
    this.syncStationTabActive();
    this.lastModalKey = '';
    this.renderStationModal(this.transport.getSnapshot(), true);
    document.querySelector('[data-testid="workshop-item"]')?.scrollIntoView({ block: 'start' });
  }

  private setText(id: string, text: string): void {
    const el = document.getElementById(id);
    if (el && el.textContent !== text) el.textContent = text;
  }
}
