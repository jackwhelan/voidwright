import { bindFriends, commsTabsHtml, type CommsTab, friendsKey, renderFriendsHtml } from './friends-ui';
import { bindWing, renderWingHtml, wingAskHtml, wingKey, wingOf, wingStripHtml } from './wing-ui';
import { hazardWarning, readingColor, readingsHtml, readingsKey, readingText } from './deep-ui';
import { starById } from '../sim-core/galaxy';
import type { StarSystemDef } from '../sim-core/types';
import { isHeavy } from '../sim-core/ships';
import { CombatControls } from './combat-controls';
import { breakZoom, crackView, DigControls } from './dig-controls';
import { DigView } from './dig-view';
import {
  HULLS,
  CRATES,
  isMade,
  RESOURCE_IDS,
  RESOURCES,
} from '../sim-core/catalog';
import { ENCOUNTERS } from '../sim-core/encounters';
import { raidPlace, raidText, raidToShow } from './raids-ui';
import { strongholdText } from './strongholds-ui';
import { LANDMARKS } from '../sim-core/landmarks';
import { RULES } from '../sim-core/rules';
import { isPort, PORTS } from '../sim-core/ports';
import { CityView } from './city-view';
import { Shuttle } from './shuttle';
import { planetName } from '../sim-core/universe';
import {
  assessJumpFromSnapshot,
  formatEta,
  getInsuranceWarning,
  landmarksIn,
  scanRangeHere,
  sharedStations,
  flyers,
} from '../sim-core/queries';
import { isHeld } from '../sim-core/drones';
import type {
  DistressCall,
  HiveNest,
  LandmarkView,
  MultiplayerCommand,
  ResourceId,
  SimCommand,
  RelayFuelSource,
  SimStateSnapshot,
  Raid,
  TestTool,
} from '../sim-core/types';
import { TacticalAudio } from './audio';
import {
  bindEmpireEvents,
  createInitialEmpireState,
  empireBack,
  empireKey,
  empirePage,
  goTab,
  type EmpireUiState,
  escapeHtml,
  renderEmpireBodyHtml,
} from './empire-ui';
import { isPicking, keepFocus, keepFolds, keepInputs } from './forms';
import {
  bindNameMenus,
  createInitialMpUiState,
  type MpUiState,
  bindChatModeration,
  readableChat,
  renderChatPanelHtml,
  wingChatHtml,
  wingPastHtml,
  nameMenuActions,
  nameMenuButton,

} from './mp-ui';
import { bindAccountEvents, newAccountUiState, renderRecoveryCodeHtml } from './account-ui';
import { bindBackButton, findAppUpdate, isNativeApp } from './native';
import { type AlertGame, PhoneAlerts } from './phone-alerts';
import { openHolding, type ColonyPage } from './colony-ui';
import { describePlanet, PlanetScreen } from './planet-ui';
import { paintTownPicture } from './town-picture';
import { icon, IconSheet } from './icons';
import type { Go } from './guide';
import { goalsRowHtml, Guide } from './guide-ui';
import { deviceModel, GraphicsSettings, graphicsSettingsHtml, PLAIN_SHAPES_NOTE } from './graphics-settings';
import type { QualitySetting } from './art/art';
import { canFieldRepair } from './research-ui';
import { goodsRank, newWorkshopState } from './workshop-ui';
import { newFittingState, paintYard, pickFor } from './fitting-ui';
import { doStep, type Haul, haulBar, hintId, type HaulStep, newHaulUiState } from './haul-ui';
import { newAmountState } from './goods-move';
import { renderSettingsHtml } from './settings-ui';
import { starRowsHtml } from './star-list';
import { shipSheetHtml, shipSheetTitle } from './ship-sheet';
import { bindMapLegend } from './map-legend';
import { hazardText } from './banner-text';
import { skyHere } from '../sim-core/sky';
import { HUNTERS } from '../sim-core/hunters';
import { hunterBar, Hunters, huntersMenuHtml } from './hunters-ui';
import { Sky, skyBar, skyMenuHtml, skyNote, type SkyStep } from './sky-ui';
import { People, peopleWrite, setPeopleWrite, unreadCount } from './people-ui';
import { Mood, Music, musicSays, musicSettingHtml } from './music';
import { renderStartHtml, type StartMode, type StartState } from './start-screen';
import { landmarkBar, landmarkHtml, landmarkNote } from './landmark-ui';
import { paintModels } from './monument-ui';
import { TOWN_LOOKS } from './art/town';
import { TOWN } from '../sim-core/buildings';
import { MONUMENTS_BY_ID, monumentsBySystem } from '../sim-core/monuments';
import { awayHtml, waitText } from './crew-ui';
import { keepInGalaxy, listStars, loadBookmarks, planRoute, type RelayRoad, relayRoad, roadAhead, tankRunsShort, markRefuels, type RouteLeg, routeInputs, saveBookmarks, toggleStop, TRAIT_INFO } from './starmap';
import { flightMenuHtml, menuBadge, placeText, topStatsHtml } from './flight-ui';
import { nearby, nearbyHtml, nearbyKey } from './nearby';
import { type Action, activityText, inspectorHtml, localFleet, plain, roadSummary, routeSummary, type Selection, selectInSystem, selectStar, stillOffered, structureById, tapBarHtml } from './selection';
import { BoatScreen, boatText } from './boat-ui';
import { captainOf, isAboard } from './deck-ui';
import { marketSub, sellEverything } from './market-ui';
import { drawPage, drawTabs, newStationState, pageAbove, pageTitle, pageToShow, type StationActs, stationKey, type StationPage, type StationPlace, stationSub, type StationUi } from './station-ui';
import { GALAXY_ZOOM, type CameraState, orbitPlanet, TacticalRenderer, type ViewMode } from './renderer';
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

/** Commands that take the ship somewhere else than a station it was sent to. */
const NEW_COURSE = new Set(['MOVE_TO', 'ORBIT', 'MINE', 'ATTACK', 'SALVAGE', 'DOCK', 'STOP', 'MANUAL_THRUST', 'JUMP_SYSTEM']);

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
  if (message.startsWith('password must')) return `${message[0].toUpperCase()}${message.slice(1)}.`;
  return AUTH_ERRORS[message] ?? (/^[A-Z].*\./.test(message) ? message : `Couldn't sign in: ${message}`);
}

/** How long the phone app stays online in the background. */
const BACKGROUND_GRACE_MS = 20_000;
/** How long a second Undock counts as an answer to the warning before it. */
const UNDOCK_ASK_MS = 15_000;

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

type EncounterAction = { kind: 'fly' | 'map' | 'wake' | 'attack'; to: DistressCall | HiveNest | { id: string; systemId: string; x: number; y: number } } | { kind: 'fly' | 'panel' | 'fling'; to: LandmarkView } | { kind: 'haul'; to: Haul; step: HaulStep } | { kind: 'sky'; to: { systemId: string }; step: SkyStep } | null;

export class VoidwrightApp {
  private worldSeed: number;
  private transport: SimTransport;
  private renderer: TacticalRenderer;
  private audio = new TacticalAudio();
  private music = new Music(() => this.audio.context);
  private mood = new Mood();
  private empireState: EmpireUiState;
  private mpState: MpUiState;
  /** The login of the pilot in this tab. Another tab may have saved another one since. */
  private playing: SavedSession | null = null;
  private start: StartState = { open: false, mode: 'guest', busy: false, message: '', updateUrl: null, outdated: false, soloUnreadable: false, accepted: false, code: '' };
  private suspendTimer: number | null = null;
  private alerts = new PhoneAlerts();
  /** The game that has opened, and is not only loading. */
  private inGame: AlertGame | null = null;
  /** A notification about this game was tapped, so Empire opens with it. */
  private tapped: AlertGame | null = null;
  private planetScreen: PlanetScreen;
  private boatScreen!: BoatScreen;
  private cityView: CityView;
  private combat: CombatControls;
  private digView: DigView;
  private dig: DigControls;
  private zoomBeforeDig: number | null = null;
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
  /** The page of the station that is open, or null for where a visit starts. */
  private stationPage: StationPage | null = null;
  private station = newStationState();
  /** The player looks at the deck of their own flying factory, without being docked. */
  private deckOpen = false;
  private workshopState = newWorkshopState();
  private moveState = newAmountState();
  private fitting = newFittingState();
  private mobileSheet: MobileSheetMode = null;
  private empireModalOpen = false;
  private mpModalOpen = false;
  /** The phone's model, once the browser has told it. */
  private device = '';
  private commsOpen = false;
  private lastWing = { 'wing-strip': '', 'wing-ask': '' };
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
  private hunters = new Hunters((cmd) => this.dispatch(cmd), () => this.clearForPeople(), (id) => this.showRegion(id));
  private sky = new Sky((cmd) => this.dispatch(cmd), () => this.clearForPeople(), (step) => this.followSky(step));
  private people = new People((cmd) => this.dispatch(cmd), () => this.clearForPeople());
  private guide = new Guide((go) => this.followGuide(go), () => this.clearForGoals());
  /** The page to open once docked. */
  private pageOnDock: { id: string; page: StationPage; part?: string } | null = null;
  private lastEventsKey = '';
  private lastTapBarKey = '';
  /** The actions behind "..." are open, for this selection. */
  private tapMore = false;
  private tapMoreFor = '';
  /** Kinds of asteroid whose lines are open in the Nearby list, and where "nearest" is measured from. */
  private nearbyOpen = new Set<string>();
  private nearbyFrom = { x: 0, y: 0 };
  private lastContactsHtml = '';
  private lastStats = '';
  private flightMenuOpen = false;
  private lastFlightMenu = '';
  private lastSheetKey = '';
  private lastCommsKey = '';
  private lastEmpireKey = '';
  private lastEmpirePage = '';
  private confirmRecycleStructId: string | null = null;
  private confirmJumpStarId: string | null = null;
  /** Until when another Undock leaves a dock in a system that wears the ship down. */
  private undockAskedUntil = 0;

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

    this.cityView = new CityView(this.renderer.art, (cmd) => this.dispatch(cmd), () => this.graphics.calm, () => this.openDeck());
    this.planetScreen = new PlanetScreen(() => this.transport.getSnapshot(), (cmd) => this.dispatch(cmd), this.renderer.art, () => this.graphics.calm);
    this.boatScreen = new BoatScreen(() => this.transport.getSnapshot(), (cmd) => this.dispatch(cmd), (id) => this.openPlanet(id), (id) => {
      const systemId = id.slice(0, id.lastIndexOf('-p'));
      const system = starById(this.transport.getSnapshot().knownStars, systemId)?.name ?? systemId;
      return { planet: planetName(system, id), system };
    });
    this.combat = new CombatControls(
      (cmd) => this.dispatch(cmd),
      (x, y) => {
        const box = canvas.getBoundingClientRect();
        return this.renderer.screenToSystem(x - box.left, y - box.top, this.cam);
      },
      () => this.cam.sysZoom,
    );
    this.digView = new DigView(this.audio, (ms) => this.buzz(ms));
    this.dig = new DigControls(
      this.digView,
      (cmd) => this.dispatch(cmd),
      (x, y) => {
        const box = canvas.getBoundingClientRect();
        return this.renderer.screenToSystem(x - box.left, y - box.top, this.cam);
      },
    );
    this.renderer.dig = this.digView;
    this.renderer.shuttle = new Shuttle();
    this.bindEvents(canvas);
    this.renderHud(snap, true);

    // Someone already signed in goes straight to their pilot, unless the address asks for another server.
    const serverParam = new URLSearchParams(window.location.search).get('server');
    if (serverParam) this.mpState.serverUrl = serverParam;
    const session = loadSession();
    if (session && (!serverParam || session.url === serverParam)) this.enterShard(session);
    else this.openStart();
    void bindBackButton(() => this.goBack());
    void deviceModel().then((model) => (this.device = model));
    document.addEventListener('click', (e) => {
      if (!(e.target as Element | null)?.closest?.('[data-keep-pilot]')) return;
      if (this.commsOpen) this.toggleCommsDrawer();
      this.openMpModal();
    });
    this.alerts.start((game) => this.openFromAlert(game));
    void findAppUpdate().then((url) => {
      if (!url) return;
      this.start.updateUrl = url;
      if (this.start.open) this.renderStart();
      else this.showToast('A new version of the app is ready. Open Settings to get it.', 'info');
    });

    requestAnimationFrame(this.loop);
  }

  private applyGraphics(): void {
    this.renderer.setQuality(this.graphics.quality);
    this.renderer.effects.calm = this.graphics.calm;
    if (this.digView) this.digView.calm = this.graphics.calm;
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
    this.toastTimer = Math.max(3.6, message.length / 16); // long enough to read, as when a ship is lost
  }

  private dispatch(cmd: SimCommand | MultiplayerCommand): void {
    if (this.boatScreen?.asks(cmd)) return;
    if (NEW_COURSE.has(cmd.type)) this.pageOnDock = null;
    // A docked ship stays where it is until it is told to leave.
    const docked = this.transport.getSnapshot().player.dockedStationId;
    if (cmd.type === 'DOCK' && docked && docked !== cmd.targetId) this.transport.dispatch({ type: 'UNDOCK' });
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
    if (!this.routeTargetId) this.tellWing([targetSystemId]);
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

  /** Says where this pilot is going, if they lead a wing. */
  private tellWing(route: string[]): void {
    const mp = flyers(this.transport.getSnapshot());
    if (mp?.wing?.leaderId === mp?.playerId && mp?.wing && route.at(-1) !== mp.wing.course) this.dispatch({ type: 'WING_COURSE', route: route.slice(0, 60) });
  }

  private startRoute(targetId: string, leg: RouteLeg): void {
    this.routeTargetId = targetId;
    this.tellWing(this.route.stars.map((s) => s.id));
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
    this.tellWing(this.route.stars.map((s) => s.id));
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
        <span class="vw-kv-label">When the tank runs short</span>
        <div class="vw-segmented" role="group" aria-label="When the tank runs short">${option(undefined, 'Tank only')}${option('deuterium', 'Deuterium')}${option('credits', 'Credits')}</div>
        ${note ? `<span class="text-amber">${escapeHtml(note)}</span>` : ''}
      </div>`;
  }

  private bindFuelChoice(root: HTMLElement): void {
    root.querySelectorAll<HTMLElement>('[data-fuel-from]').forEach((b) =>
      b.addEventListener('click', () => {
        this.fuelFrom = (b.dataset.fuelFrom || undefined) as RelayFuelSource | undefined;
        this.renderHud(this.transport.getSnapshot(), true);
      }),
    );
  }

  /** What is selected on the map, with the route and choices that lead there. */
  private mapSelection(snap: SimStateSnapshot): Selection {
    const star = starById(snap.knownStars, this.selectedStarId) ?? snap.activeSystem.star;
    const legs = this.routeTo(snap);
    const road = legs && this.route.road;
    return selectStar(snap, star, {
      legs,
      road,
      confirming: this.confirmJumpStarId === (road ? road.legs[road.legs.length - 1].to.id : star.id),
      roadWarning: road ? this.roadWarning(snap, road) : null,
      marked: this.bookmarks.has(star.id),
      picking: this.pickingPath,
      via: this.via.length,
    });
  }

  private selection(snap: SimStateSnapshot): Selection | null {
    return this.mode === 'archipelago' ? this.mapSelection(snap) : selectInSystem(snap, snap.player.selectedTargetId, this.confirmRecycleStructId);
  }

  /** Buttons act on the newest state of the game: one that changed since it was drawn is only drawn again. */
  private bindSelection(root: HTMLElement, shown: Selection): void {
    root.querySelectorAll<HTMLElement>('[data-sel-act]').forEach((b) =>
      b.addEventListener('click', () => {
        const act = stillOffered(this.selection(this.transport.getSnapshot()), shown, b.dataset.selAct!);
        if (act) this.runAction(act);
        else this.renderHud(this.transport.getSnapshot(), true);
      }),
    );
  }

  /** Does what an action of the bar, the panel or the Nearby list says. */
  private runAction(act: Action): void {
    const { intent } = act;
    if (act.follow) this.cameraFollow = true;
    this.tapMore = false;
    switch (intent.kind) {
      case 'sell-hold':
        sellEverything(this.transport.getSnapshot()).commands.forEach((c) => this.dispatch(c));
        break;
      case 'command':
        if (intent.cmd.type === 'UNDOCK') return this.undock();
        this.dispatch(intent.cmd);
        break;
      case 'engage':
        this.engage(intent.id);
        break;
      case 'open-station':
        return this.openDeck();
      case 'edit-station': {
        const own = structureById(this.transport.getSnapshot(), intent.id);
        if (!own) break;
        this.empireState.editingStructureId = own.id;
        this.empireState.draftGrid = { ...own.grid };
        this.empireState.draftName = own.name;
        return this.openEmpireModal('build');
      }
      case 'recycle':
        if (this.confirmRecycleStructId !== intent.id) {
          this.confirmRecycleStructId = intent.id;
          this.tapMore = true;
          break;
        }
        this.confirmRecycleStructId = null;
        this.dispatch({ type: 'DECOMMISSION_STRUCTURE', structureId: intent.id });
        break;
      case 'planet':
        return this.openPlanet(intent.id);
      case 'empire':
        return this.openEmpireModal(intent.tab, intent.holding);
      case 'focus': {
        const ship = localFleet(this.transport.getSnapshot()).find((f) => f.id === intent.id);
        if (!ship) break;
        this.cameraFollow = false;
        this.cam.sysX = ship.x;
        this.cam.sysY = ship.y;
        break;
      }
      case 'jump':
        if (this.requestJump(intent.id)) return this.setMode('system');
        break;
      case 'road':
        if (this.route.road) this.startRoad(this.selectedStarId!, this.route.road);
        break;
      case 'next-leg':
        if (this.route.legs) this.startRoute(intent.to, this.route.legs[0]);
        break;
      case 'path':
        this.pickingPath = !this.pickingPath;
        break;
      case 'path-reset':
        this.via = [];
        break;
      case 'bookmark':
        this.toggleBookmark(intent.id);
        break;
      case 'fly-view':
        return this.setMode('system');
      case 'stop-road':
        return this.stopRoad();
    }
    this.renderHud(this.transport.getSnapshot(), true);
  }

  /** Undocks, unless the ship would be worn down outside: then the first request only says so. */
  private undock(): void {
    const snap = this.transport.getSnapshot();
    const danger = hazardWarning(snap, snap.activeSystem.star);
    if (danger && performance.now() > this.undockAskedUntil) {
      this.undockAskedUntil = performance.now() + UNDOCK_ASK_MS;
      return this.showToast(`${danger} ${isPort(snap.player.dockedStationId) ? 'Take off' : 'Undock'} again to leave anyway.`, 'warn');
    }
    this.undockAskedUntil = 0;
    this.dispatch({ type: 'UNDOCK' });
    this.stationModalManuallyClosed = false;
    this.transport.save?.();
    this.renderHud(this.transport.getSnapshot(), true);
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

  private routeHtml(snap: SimStateSnapshot, legs: readonly RouteLeg[]): string {
    const shown = legs.slice(0, 8);
    const road = this.route.road;
    return `
      <div class="vw-route" data-testid="route">
        <div class="vw-kv-label">Route</div>
        ${road?.legs.length === legs.length ? '' : `<div class="text-amber">${escapeHtml(routeSummary(legs, snap.timeScale))}</div>`}
        ${road ? `<div class="text-teal" data-testid="road">${escapeHtml(roadSummary(road, snap.timeScale))}${road.owners.length > 0 ? ` to ${escapeHtml(road.owners.join(', '))}` : ''}</div>` : ''}
        ${this.pickingPath ? '<div class="text-teal">Pick relays on the map to pass on the way. Pick one again to take it off.</div>' : ''}
        <ol>${shown
          .map((l) => {
            const eta = formatEta(l.seconds / Math.max(0.5, snap.timeScale));
            return `<li>${escapeHtml(l.to.name)} <span class="vw-mono-dim">${l.distanceLY.toFixed(0)} LY · ${l.fuel} fuel · ${eta}${l.relay ? ' · relay' : ''}</span>${l.refuel ? `<br><span class="text-amber">${l.fuel > snap.stats.maxFuel ? 'Your tank is too small for this jump' : 'Fill your tank before this jump'}</span>` : ''}</li>`;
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
    const msg = `You can't leave during a fight. Dock, jump away, or stay clear of enemies for ${left} s.`;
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
      this.reportConnection('The server address must start with ws:// or wss://');
      return;
    }

    // Someone already signed in here goes straight back to their pilot.
    const saved = loadSession();
    if (action === 'guest' && saved?.url === url && saved.callsign.toLowerCase() === callsign.toLowerCase()) {
      this.enterShard(saved);
      return;
    }

    this.reportConnection('Signing in…', true);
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
  private async recoverAccount(password: string): Promise<void> {
    const url = this.mpState.serverUrl.trim();
    this.reportConnection('', true);
    try {
      const got = await accountRequest(url, 'recover', { callsign: this.mpState.callsign.trim(), code: this.start.code, newPassword: password });
      this.start.code = '';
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
    this.leaveGame();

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
    ws.onChatRefused = (text) => {
      const input = document.querySelector<HTMLInputElement>('#mp-chat-input');
      if (input && !input.value) input.value = text;
    };
    ws.onWelcome = () => {
      this.mpState.statusMsg = '';
      this.closeStart();
      this.entered('online');
      const mp = this.transport.getSnapshot().multiplayer;
      this.alerts.online(mp?.push ? (cmd) => ws.dispatch(cmd) : null);
      if (mp && this.playing && this.playing.callsign !== mp.callsign) this.setCallsign(renameSession(this.playing, mp.callsign));
      if (mp?.mustRename || this.mpState.account.recoveryCode) this.openMpModal();
      else if (this.mpModalOpen) this.renderMpModal(true);
    };
    ws.onBanned = (notice) => {
      this.showBackdrop();
      this.alerts.signedOut();
      this.openMenu(notice);
    };
    ws.onTurnedAway = (notice, outdated) => {
      this.start.outdated = outdated;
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
        if (!this.playing?.guest) this.start.mode = 'login';
        this.signOut('Your sign-in is no longer valid. Please sign in again.');
      }, 1500);
    };
    this.transport = ws;
    this.playing = session;
    this.fitting = newFittingState();
    this.mpState.serverUrl = session.url;
    this.mpState.callsign = session.callsign;
    this.mpState.statusMsg = '';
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
    this.leaveGame();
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
      this.entered('solo');
    };
    this.transport = solo;
    this.mpState.statusMsg = '';
    this.openStart('', true);
  }

  private signOut(message = ''): void {
    if (this.blockLeavingCombat()) return;
    saveSession(null);
    if (this.transport.mode === 'multiplayer') this.showBackdrop();
    this.alerts.signedOut();
    this.mpState.statusMsg = message || 'Signed out.';
    this.openMenu(message);
  }

  private setCallsign(session: SavedSession): void {
    this.playing = session;
    this.mpState.callsign = session.callsign;
    this.mpState.statusMsg = '';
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
    this.leaveGame(); // so that a fight does not hold up leaving
    this.mpState.callsign = createInitialMpUiState().callsign;
    this.openMenu(`${session.callsign} was deleted, with everything they had on the server.`);
    this.alerts.signedOut();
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
    const restoreFolds = keepFolds(body);
    body.innerHTML = renderStartHtml(this.start, this.mpState.callsign, this.mpState.serverUrl, loadSession()?.callsign ?? null, isNativeApp) + (this.renderer.art.works ? '' : PLAIN_SHAPES_NOTE);
    body.querySelector('#start-continue')?.addEventListener('click', () => {
      const session = loadSession();
      if (session) this.enterShard(session);
    });
    const accept = body.querySelector<HTMLInputElement>('#start-accept');
    accept?.addEventListener('change', () => (this.start.accepted = accept.checked));
    restoreFolds();
    const callsign = body.querySelector<HTMLInputElement>('#start-callsign');
    const server = body.querySelector<HTMLInputElement>('#start-server');
    const code = body.querySelector<HTMLInputElement>('#start-code');
    callsign?.addEventListener('input', () => (this.mpState.callsign = callsign.value));
    code?.addEventListener('input', () => (this.start.code = code.value));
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
      if (this.start.mode === 'recover') void this.recoverAccount(password ?? '');
      else void this.connectMultiplayer(this.start.mode, password);
    });
    body.querySelector('#start-update')?.addEventListener('click', () => window.location.reload());
    body.querySelector('#start-offline')?.addEventListener('click', () => this.playSolo());
    body.querySelector('#start-solo-again')?.addEventListener('click', () => this.playSolo('aside'));
  }

  /** Closes the topmost thing on screen. Returns false when only the game itself is left. */
  private goBack(): boolean {
    if (this.start.open) {
      if (this.start.busy || this.start.mode === 'guest') return false;
      this.start.mode = 'guest';
      this.start.message = '';
      this.renderStart();
      return true;
    }
    if (this.flightMenuOpen) this.toggleFlightMenu(false);
    else if (this.people.isOpen) this.people.back();
    else if (this.sky.isOpen) this.sky.close();
    else if (this.hunters.isOpen) this.hunters.close();
    else if (this.guide.isOpen) this.guide.close();
    else if (this.combat.active) this.combat.leave();
    else if (this.dig.active && !this.mpModalOpen && !this.empireModalOpen) this.dig.stop();
    else if (this.commsOpen) this.toggleCommsDrawer();
    else if (this.mpModalOpen) this.closeMpModal();
    else if (this.landmarkOpen) this.closeLandmark();
    else if (this.isCrewAwayOpen()) this.closeCrewAway();
    else if (this.boatScreen.isOpen) this.boatScreen.back();
    else if (this.mobileSheet) this.closeMobileSheet();
    else if (this.empireModalOpen) {
      if (empireBack(this.transport.getSnapshot(), this.empireState)) this.renderEmpireModal(this.transport.getSnapshot(), true);
      else this.closeEmpireModal();
    } else if (this.planetScreen.isOpen) {
      if (!this.planetScreen.back()) this.planetScreen.close();
    } else if (this.isStationOpen()) {
      if (this.stationPage === 'fitting' && this.fitting.picked && window.innerWidth <= 900) {
        this.fitting.picked = null; // the parts for a slot, which cover the ship on a phone
        this.renderStationModal(this.transport.getSnapshot(), true);
      } else if (!this.stationBack()) this.closeStationModal();
    } else if (this.closeLegend()) return true;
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

  /** The game on screen has opened. */
  private entered(game: AlertGame): void {
    this.cityView.reset();
    this.inGame = game;
    if (document.visibilityState === 'visible') this.alerts.back(game);
    if (this.tapped === game) {
      this.closeMpModal();
      this.openEmpireModal('summary');
    }
    this.tapped = null;
  }

  /** From now on the phone tells what happens in the game that is open. */
  private alertsWhileAway(): void {
    if (!this.inGame) return;
    const snap = this.transport.getSnapshot();
    // A guest's pilot is only on this device. Others may be played elsewhere, which this phone never hears of.
    this.alerts.left(this.inGame, snap.ahead ?? [], this.inGame === 'online' && !snap.multiplayer?.guest);
  }

  private leaveGame(): void {
    this.alertsWhileAway();
    this.inGame = null;
    this.transport.disconnect?.();
  }

  private openFromAlert(game: AlertGame): void {
    this.tapped = game;
    if (this.inGame === game) {
      this.closeStart();
      this.entered(game);
    } else if (game === 'solo') this.playSolo();
    else if (this.transport.mode !== 'multiplayer') {
      const session = loadSession();
      if (session) this.enterShard(session);
    }
  }

  /** Leaves a game for the still picture behind the main menu. */
  private showBackdrop(): void {
    this.leaveGame();
    this.transport = new MenuTransport(this.worldSeed);
    this.empireState = createInitialEmpireState(this.transport.getSnapshot().currentSystemId);
    this.stationPage = null;
    this.station = newStationState();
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
        this.music.play(null, performance.now());
        this.transport.save?.();
        this.alertsWhileAway();
        void this.updateWakeLock(false);
        // A quick look at another app keeps the connection. Longer than that would only use up data.
        if (isNativeApp) this.suspendTimer = window.setTimeout(() => this.remote()?.suspend(), BACKGROUND_GRACE_MS);
        return;
      }
      if (this.suspendTimer !== null) window.clearTimeout(this.suspendTimer);
      this.suspendTimer = null;
      if (this.inGame) this.alerts.back(this.inGame);
      this.remote()?.resume();
      if (this.transport.getSnapshot().player.jumpTransit) void this.updateWakeLock(true);
    });
    window.addEventListener('online', () => this.remote()?.resume());

    window.addEventListener('beforeinstallprompt', (e) => {
      e.preventDefault();
      this.deferredInstallPrompt = e as BeforeInstallPromptEvent;
      if (this.mpModalOpen) this.renderMpModal(true);
    });

    // Browsers allow sound only after a tap or a key. A finger counts when it lifts, and a phone call can stop sound again.
    const unlockAudio = () => this.audio.unlock();
    for (const sign of ['pointerdown', 'pointerup', 'keydown']) window.addEventListener(sign, unlockAudio, { passive: true });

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
    document.getElementById('btn-menu')?.addEventListener('click', () => this.toggleFlightMenu());
    document.getElementById('flight-menu')?.addEventListener('click', (e) => {
      const row = (e.target as HTMLElement).closest<HTMLElement>('[data-menu]');
      if (row?.dataset.menu === 'speed') return toggleSpeed();
      this.toggleFlightMenu(false);
      if (row?.dataset.menu === 'pause') document.getElementById('btn-pause')?.click();
      if (row?.dataset.menu === 'people') this.people.open();
      if (row?.dataset.menu === 'chat') this.toggleCommsDrawer();
      if (row?.dataset.menu === 'settings') this.openMpModal();
    });
    // What floats above the strip and the bar needs to know how tall they are.
    const stage = document.querySelector<HTMLElement>('.vw-stage');
    const size = new ResizeObserver(() => {
      for (const [name, el] of [['--strip', document.querySelector<HTMLElement>('.vw-vitals')], ['--tapbar', document.getElementById('tap-action-bar')]] as const) {
        const h = el?.offsetHeight ?? 0;
        stage?.style.setProperty(name, `${name === '--tapbar' && h ? h + 10 : h}px`);
      }
    });
    for (const el of [document.querySelector('.vw-vitals'), document.getElementById('tap-action-bar')]) if (el) size.observe(el);

    // Close modals
    document.getElementById('btn-close-empire')?.addEventListener('click', () => this.closeEmpireModal());
    document.getElementById('empire-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.closeEmpireModal();
    });
    document.getElementById('btn-rover')?.addEventListener('click', () => {
      const e = this.transport.getSnapshot().expedition;
      if (e?.ship) this.boatScreen.open();
      else if (e?.waitHours) this.openCrewAway();
      else if (e) this.openPlanet(e.planetId);
    });
    document.getElementById('btn-close-crew')?.addEventListener('click', () => this.closeCrewAway());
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
      const covered = this.closePages();
      const inside = this.isStationOpen() && !this.mobileSheet && !this.empireModalOpen && !covered;
      this.closeMobileSheet();
      this.closeEmpireModal();
      this.setMode('system');
      // While docked this tab is the station, and a second tap shows the view again.
      if (inside) this.closeStationModal();
      else if (this.transport.getSnapshot().player.dockedStationId) this.openDeck();
    });
    document.getElementById('nav-map')?.addEventListener('click', () => {
      this.closePages();
      this.closeMobileSheet();
      this.closeEmpireModal();
      if (this.isStationOpen()) this.closeStationModal();
      this.setMode('archipelago');
    });
    document.getElementById('nav-contacts')?.addEventListener('click', () => {
      this.closePages();
      this.closeEmpireModal();
      this.toggleMobileSheet('contacts');
    });
    document.getElementById('nav-empire')?.addEventListener('click', () => {
      this.closePages();
      this.closeMobileSheet();
      this.toggleEmpireModal();
    });
    document.getElementById('nav-ship')?.addEventListener('click', () => {
      this.closePages();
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

    document.getElementById('btn-undock')?.addEventListener('click', () => this.undock());

    this.closeLegend = bindMapLegend();

    document.getElementById('btn-station-back')?.addEventListener('click', () => this.stationBack());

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
    for (const id of ['comms-body', 'wing-strip', 'wing-ask']) {
      const root = document.getElementById(id);
      if (!root) continue;
      bindWing(root, this.mpState.wing, {
        dispatch: (cmd) => this.dispatch(cmd),
        setCourse: (systemId) => {
          if (this.commsOpen) this.toggleCommsDrawer();
          this.showOnMap(systemId);
        },
        open: () => {
          if (!this.commsOpen) this.toggleCommsDrawer();
          this.mpState.commsTab = 'wing';
          this.renderCommsDrawer(this.transport.getSnapshot(), true);
        },
        redraw: () => {
          const snap = this.transport.getSnapshot();
          this.renderWing(snap);
          if (this.commsOpen) this.renderCommsDrawer(snap, true);
        },
      }, () => flyers(this.transport.getSnapshot())?.playerId ?? '');
    }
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
        this.toggleFlightMenu(false);
        this.guide.close();
        this.combat.leave();
        this.planetScreen.close();
        this.closeEmpireModal();
        this.closeMpModal();
        this.closeLandmark();
        this.closeCrewAway();
        this.boatScreen.close();
        this.closeMobileSheet();
        this.closeLegend();
        if (this.commsOpen) {
          this.commsOpen = false;
          document.getElementById('comms-drawer')?.classList.add('hidden');
        }
        return;
      }
      if (this.dig.active && (e.code === 'Space' || e.code === 'Enter') && !(e.target as HTMLElement | null)?.closest?.('button')) {
        e.preventDefault();
        this.dig.crack();
        return;
      }
      if (this.dig.active && e.code === 'Escape') {
        this.dig.stop();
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

  /** Closes what lies over the view but is no tab, as a tab would otherwise open behind it. Says whether there was any. */
  private closePages(): boolean {
    const open = this.planetScreen.isOpen || this.guide.isOpen || this.people.isOpen || this.sky.isOpen || this.hunters.isOpen || this.mpModalOpen || this.landmarkOpen || this.commsOpen || this.isCrewAwayOpen() || this.boatScreen.isOpen;
    this.people.close();
    this.sky.close();
    this.hunters.close();
    this.planetScreen.close();
    this.guide.close();
    if (this.mpModalOpen) this.closeMpModal();
    this.closeLandmark();
    this.closeCrewAway();
    this.boatScreen.close();
    if (this.commsOpen) this.toggleCommsDrawer();
    return open;
  }

  /** From a page back to the tab it opened from. False on a tab itself. */
  private stationBack(): boolean {
    const place = this.getDockedInfo(this.transport.getSnapshot());
    const above = place && this.stationPage && pageAbove(this.stationPage, place, this.fitting);
    if (above) this.openStationPage(above);
    return Boolean(above);
  }

  /** Shows a page of the station the ship is docked at. `part` is one to look for among the ship's parts. */
  private openStationPage(page: StationPage, part?: string): void {
    this.stationPage = page;
    this.stationModalManuallyClosed = false;
    Object.assign(this.station, newStationState());
    Object.assign(this.moveState, newAmountState());
    this.fitting.wanted = undefined;
    if (part) pickFor(this.transport.getSnapshot().player, this.fitting, part);
    this.lastModalKey = '';
    this.renderStationModal(this.transport.getSnapshot(), true);
    document.getElementById('modal-tab-content')!.scrollTop = 0;
    if (part) document.querySelector('.vw-yard-slot.active')?.scrollIntoView({ block: 'start' }); // above the list of parts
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
    const risk = !p.dockedStationId && p.ambushSystemId === star.id && p.ambushRisk >= 0.25 ? ` Ambush risk ${Math.floor(p.ambushRisk * 100)}%.` : !p.dockedStationId && p.notice >= 0.5 ? ` The Hive is on your trail: ${Math.floor(p.notice * 100)}%.` : '';
    const canBegin = !this.combat.active || isHeavy(p.hullId); // a big ship is flown there from the helm
    const sky = skyBar(snap);
    const hunter = hunterBar(snap);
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
    } else if (p.noticeIn > 0) {
      danger = true;
      // From a small ship only a jump helps: the carrier comes for the big one.
      const big = HULLS[p.hullId]?.pilots >= ENCOUNTERS.notice.pilots ? undefined : p.ships.find((s) => HULLS[s.chassis]?.pilots >= ENCOUNTERS.notice.pilots && s.place?.systemId === snap.currentSystemId && !s.place.stationId);
      text = `A Hive carrier arrives in ${Math.ceil(p.noticeIn)} s${big ? ` for your ${HULLS[big.chassis].name}. Board it, or jump away.` : '. Dock, jump or get ready.'}`;
    } else if (sky?.danger) {
      ({ text } = sky);
      danger = true;
    } else if (hunter?.danger) {
      ({ text } = hunter);
      danger = true;
    } else if (raid && raidHere && raid.arrived) {
      ({ text, action, next } = this.raidBar(snap, raid));
      danger = true;
    } else if (haul?.action && haul.step.what !== 'go' && (nestHere?.state ?? 'asleep') === 'asleep' && (fortHere?.state ?? 'quiet') === 'quiet' && !this.combat.active) {
      ({ text, action } = haul); // before anything else that can wait
      next = { kind: 'haul', to: haul.haul, step: haul.step };
    } else if (sky && !here && !raidHere && !this.combat.active && (nestHere?.state ?? 'asleep') === 'asleep' && (fortHere?.state ?? 'quiet') === 'quiet') {
      ({ text, action } = sky);
      if (sky.step) next = { kind: 'sky', to: { systemId: snap.currentSystemId }, step: sky.step };
    } else if (hunter && !here && !raidHere && !this.combat.active) {
      ({ text } = hunter);
      if (hunter.to) {
        action = 'Fly there';
        next = { kind: 'fly', to: hunter.to };
      }
    } else if (nestHere && (nestHere.state !== 'asleep' || !here)) {
      const dist = Math.hypot(nestHere.x - p.x, nestHere.y - p.y);
      danger = nestHere.state !== 'asleep';
      text = nestText(nestHere, true);
      if (!p.dockedStationId && canBegin) {
        if (dist > ENCOUNTERS.nest.wakeRange * 0.8) {
          action = 'Fly there';
          next = { kind: 'fly', to: nestHere };
        } else if (nestHere.state === 'asleep' && nestHere.secLeft <= 0) {
          action = 'Wake the nest';
          next = { kind: 'wake', to: nestHere };
        }
      }
    } else if (fortHere && (fortHere.state !== 'quiet' || (!here && !raidHere))) {
      const [dx, dy] = [p.x - fortHere.x, p.y - fortHere.y];
      const dist = Math.hypot(dx, dy) || 1;
      danger = fortHere.state !== 'quiet';
      text = strongholdText(fortHere, true, !snap.multiplayer, p.hullId, snap.activeSystem.drones.filter((d) => d.sealed).length);
      if (!p.dockedStationId && canBegin) {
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
        text = `${strongholdText(fortAway, false, !snap.multiplayer, p.hullId)} ${target.name} · ${Math.hypot(target.x - star.x, target.y - star.y).toFixed(0)} LY`;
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
      text = risk.trim().replace(/\.$/, '');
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
    this.hideId = hide || (to && to.kind !== 'sky' && 'id' in to.to ? (to.kind === 'haul' ? hintId(to.to, to.step) : to.to.id) : '');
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
      doStep(next.to, next.step, (cmd) => this.dispatch(cmd), (id) => this.showOnMap(id), this.transport.getSnapshot());
    } else if (next.kind === 'sky') {
      this.followSky(next.step);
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

  private followSky(step: SkyStep | { do: 'map'; systemId: string }): void {
    if (step.do === 'page') return this.sky.open();
    if (step.do !== 'send') this.closeEmpireModal();
    if (step.do === 'map') this.showOnMap(step.systemId);
    else if (step.do === 'send') this.dispatch(step.cmd);
    else {
      this.setMode('system');
      this.cameraFollow = true;
      this.dispatch(step.do === 'mine' ? { type: 'MINE', targetId: step.id } : { type: 'MOVE_TO', x: step.x, y: step.y });
    }
    this.renderHud(this.transport.getSnapshot(), true);
  }

  /** The map over the region of a hunter, with the circle in full. */
  private showRegion(systemId: string): void {
    this.closeEmpireModal();
    this.showOnMap(systemId);
    const { width, height } = this.renderer.getSize();
    this.cam.mapZoom = Math.max(this.renderer.minMapZoom, Math.min(this.cam.mapZoom, (Math.min(width, height) * 0.4) / HUNTERS.regionLY));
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
      this.closeCrewAway();
    });
  }

  private isCrewAwayOpen(): boolean {
    return document.getElementById('crew-modal')?.classList.contains('hidden') === false;
  }

  private closeCrewAway(): void {
    document.getElementById('crew-modal')?.classList.add('hidden');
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
    this.setText('landmark-title', l.name);
    body.innerHTML = html;
    const on = (id: string, cmd: SimCommand) => body.querySelector(id)?.addEventListener('click', () => this.dispatch(cmd));
    on('#lm-give', { type: 'REPAIR_RELAY' });
    on('#lm-fuel', { type: 'TRADER_FUEL' });
    on('#lm-repair', { type: 'TRADER_REPAIR' });
    body.querySelectorAll<HTMLButtonElement>('[data-lm-sell]').forEach((b) =>
      b.addEventListener('click', () => this.dispatch({ type: 'SELL_TO_TRADER', resourceId: b.dataset.lmSell as ResourceId, units: Number(b.dataset.units) })),
    );
    l.offers?.forEach((o, i) => on(`[data-lm-swap="${i}"]`, { type: 'TRADER_SWAP', offer: i, give: o.give, get: o.get }));
  }

  private hullInView = '';

  private toggleCombat(): void {
    const snap = this.transport.getSnapshot();
    if (this.combat.active) this.combat.leave();
    else if (this.mode === 'system' && !snap.player.dockedStationId && !snap.player.jumpTransit) {
      this.closeMobileSheet();
      this.closeEmpireModal();
      if (this.dig.active) this.dig.stop();
      this.combat.enter(snap);
    }
    this.renderHud(snap, true);
  }

  /** Zooms out so weapon range fits the screen on entering combat, and back again after. */
  private fitCombatView(snap: SimStateSnapshot, k: number): void {
    const long = HULLS[snap.player.hullId]?.length ?? 0;
    if (this.hullInView !== snap.player.hullId) {
      // The largest ships would fill a phone, so step back from them once.
      const room = (Math.min(this.renderer.getSize().width, 900) * 0.55) / Math.max(1, long);
      if (!this.combat.active && room < this.cam.sysZoom) this.zoomTarget = room;
      this.hullInView = snap.player.hullId;
    }
    if (this.combat.active && this.zoomBeforeCombat === null) {
      const { width, height } = this.renderer.getSize();
      const fit = Math.min(width, height - 160) / 2 / (Math.max(snap.stats.weaponRange, 280) + 40 + (HULLS[snap.player.hullId]?.hitLine ?? 0));
      this.zoomBeforeCombat = this.zoomBeforeDig ?? this.cam.sysZoom;
      this.zoomBeforeDig = null;
      this.zoomTarget = Math.max(long > 300 ? 0.35 : long > 200 ? 0.4 : 0.5, Math.min(this.cam.sysZoom, fit));
    } else if (!this.combat.active && this.zoomBeforeCombat !== null) {
      this.zoomTarget = this.zoomBeforeCombat;
      this.zoomBeforeCombat = null;
    }
    if (!this.combat.active) this.fitDigView(snap);
    if (this.zoomTarget === null) return;
    this.cam.sysZoom += (this.zoomTarget - this.cam.sysZoom) * k;
    if (Math.abs(this.cam.sysZoom - this.zoomTarget) < 0.005) this.zoomTarget = null;
  }

  /** Goes close to an asteroid that is mined by hand, and back again after. */
  private fitDigView(snap: SimStateSnapshot): void {
    const rock = this.digRock(snap);
    if (rock && snap.player.order.type === 'MINE') {
      const { width, height } = this.renderer.getSize();
      this.zoomBeforeDig ??= this.cam.sysZoom;
      const way = snap.player.order.way!;
      const far = Math.hypot(rock.x - snap.player.x, rock.y - snap.player.y) > snap.stats.miningRange + 60; // still on the way
      this.zoomTarget = far ? this.zoomBeforeDig : way === 'crack' ? crackView(rock.radius, width, height).zoom : breakZoom(width, height);
    } else if (this.zoomBeforeDig !== null) {
      this.zoomTarget = this.zoomBeforeDig;
      this.zoomBeforeDig = null;
    }
  }

  /** The asteroid that is being mined by hand. */
  private digRock(snap: SimStateSnapshot) {
    const order = snap.player.order;
    return this.dig.active && order.type === 'MINE' ? snap.activeSystem.asteroids.find((a) => a.id === order.targetId) : undefined;
  }

  private renderCombatButton(snap: SimStateSnapshot): void {
    const btn = document.getElementById('btn-combat');
    if (!btn) return;
    const p = snap.player;
    const drones = snap.activeSystem.drones;
    const usable = this.mode === 'system' && !p.dockedStationId && !p.jumpTransit && !this.mobileSheet && !this.empireModalOpen;
    const heavy = isHeavy(p.hullId); // which is steered from there without a fight too
    btn.classList.toggle('hidden', !this.combat.active && !(usable && (heavy || drones.length > 0 || skyHere(snap)?.phase === 'shell')));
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
    if (this.deckOpen) this.stationPage = null;
    this.stationModalManuallyClosed = false;
    this.closeMobileSheet();
    this.lastModalKey = '';
    this.renderHud(this.transport.getSnapshot(), true);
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

  private openEmpireModal(tab?: EmpireUiState['tab'], holding?: string): void {
    this.combat.leave();
    this.toggleFlightMenu(false);
    if (tab || !this.empireState.editingStructureId) goTab(this.empireState, tab ?? 'summary');
    if (holding) openHolding(this.empireState.colony, holding);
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
    if (!this.empireState.editingStructureId) goTab(this.empireState, 'summary'); // a station being changed waits for the player
    document.getElementById('empire-modal')?.classList.add('hidden');
    this.syncBottomNavState();
  }

  private modelsWait = false; // pictures of monuments are still to be drawn

  private openPlanet(planetId: string, monument?: string, page?: ColonyPage): void {
    this.closeEmpireModal();
    this.closeMobileSheet();
    this.planetScreen.open(planetId, monument, page);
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

  private toggleFlightMenu(open = !this.flightMenuOpen): void {
    this.flightMenuOpen = open;
    document.getElementById('flight-menu')?.classList.toggle('hidden', !open);
    document.getElementById('btn-menu')?.setAttribute('aria-expanded', String(open));
    this.renderFlightMenu(this.transport.getSnapshot());
  }

  private renderWing(snap: SimStateSnapshot): void {
    for (const [id, html] of [['wing-strip', wingStripHtml(snap, this.mpState.wing)], ['wing-ask', wingAskHtml(flyers(snap))]] as const) {
      if (this.lastWing[id] === html) continue;
      this.lastWing[id] = html;
      const box = document.getElementById(id);
      if (box) box.innerHTML = html;
      box?.classList.toggle('hidden', !html);
    }
  }

  private renderFlightMenu(snap: SimStateSnapshot): void {
    const state = { solo: this.transport.mode !== 'multiplayer', speed: snap.timeScale, paused: snap.paused, unread: unreadCount(snap), sky: skyMenuHtml(snap), hunters: huntersMenuHtml(snap), wing: Boolean(wingOf(snap) || snap.testWing) };
    this.setText('menu-badge', menuBadge(state));
    if (!this.flightMenuOpen) return;
    const html = flightMenuHtml(state);
    if (html === this.lastFlightMenu) return;
    this.lastFlightMenu = html;
    const box = document.getElementById('flight-menu-rows');
    if (box) box.innerHTML = html;
  }

  private toggleCommsDrawer(): void {
    this.commsOpen = !this.commsOpen;
    document.getElementById('comms-drawer')?.classList.toggle('hidden', !this.commsOpen);
    if (this.commsOpen) {
      const mp = this.transport.getSnapshot().multiplayer;
      if (mp?.notices?.length) this.mpState.commsTab = 'chat';
      else if (mp?.wingAsks?.length) this.mpState.commsTab = 'wing';
      else if (mp?.friendAsks?.length) this.mpState.commsTab = 'friends';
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
    document.getElementById('mobile-sheet-body')!.scrollTop = 0;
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

  /** While docked the first tab is the station. */
  private syncStationTab(snap: SimStateSnapshot): void {
    const tab = document.getElementById('nav-system');
    const docked = Boolean(snap.player.dockedStationId);
    if (!tab || tab.classList.contains('is-station') === docked) return;
    tab.classList.toggle('is-station', docked);
    this.setText('nav-system-label', docked ? (isAboard(snap.player) ? 'Deck' : isPort(snap.player.dockedStationId) ? 'Port' : 'Station') : 'Fly');
  }

  private setMode(next: ViewMode): void {
    if (next !== 'system') this.combat.leave();
    if (this.flightMenuOpen) this.toggleFlightMenu(false);
    this.mode = next;
    const snap = this.transport.getSnapshot();
    document.getElementById('btn-view-system')?.classList.toggle('active', next === 'system');
    document.getElementById('btn-view-map')?.classList.toggle('active', next === 'archipelago');
    document.getElementById('app')?.classList.toggle('on-map', next === 'archipelago');
    this.closeLegend();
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
    if (this.graphics.measured && this.mpModalOpen) this.setText('graphics-report', this.graphics.report(this.device));
    const dt = Math.min(0.08, (now - this.lastFrameTime) / 1000);
    this.lastFrameTime = now;

    // Solo waits behind the start screen.
    if (!this.start.open || this.transport.mode === 'multiplayer') this.transport.step(dt);
    const snap = this.transport.getSnapshot();
    this.combat.update(snap, now);
    this.digView.update(snap, dt);
    const p = snap.player;
    this.dig.update(snap, now, this.mode === 'system' && !this.combat.active && !this.start.open && !p.dockedStationId && !p.jumpTransit && !this.planetScreen.isOpen);
    if (this.dig.active) this.cameraFollow = true;
    this.playCombatCues(snap);

    if (this.mode === 'system' && !this.isDragging && this.cameraFollow) {
      const followK = 1 - Math.exp(-6.5 * dt);
      this.fitCombatView(snap, followK);
      // In combat on a touch screen the ship sits higher, clear of the thumbsticks.
      const lift = window.matchMedia('(pointer: coarse)').matches ? (this.combat.active ? 70 : this.dig.active ? 20 : 0) / this.cam.sysZoom : 0;
      const rock = this.digRock(snap);
      // To aim at it, the asteroid stands still in the upper half.
      const crack = p.order.type === 'MINE' && p.order.way === 'crack' && rock && Math.hypot(rock.x - p.x, rock.y - p.y) < 160;
      const [x, y] = crack ? [rock.x, rock.y + crackView(rock.radius, this.renderer.getSize().width, this.renderer.getSize().height).down] : [p.x, p.y + lift];
      this.cam.sysX += (x - this.cam.sysX) * followK;
      this.cam.sysY += (y - this.cam.sysY) * followK;
    }

    // Dock transition cue
    const isDocked = Boolean(snap.player.dockedStationId);
    if (isDocked && !this.wasDocked) {
      // At a spaceport the city comes first, and its station opens with a tap.
      this.stationModalManuallyClosed = isPort(snap.player.dockedStationId);
      this.stationPage = null;
      this.station = newStationState();
      this.workshopState = newWorkshopState();
      this.closeMobileSheet();
      this.closeEmpireModal();
      this.guide.close();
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

    const quiet = this.audio.isMuted() || document.visibilityState === 'hidden';
    this.music.play(quiet ? null : this.mood.now(snap, { menu: this.start.open, planet: this.planetScreen.isOpen, combat: this.combat.active }, now), now);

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
    if (this.start.open) this.cityView.reset();
    this.cityView.animate(snap, now, this.mode === 'system', this.planetScreen.planet);
    if (this.cityView.covers) this.renderer.art.work(); // the system behind the city needs no drawing
    else this.renderer.render(snap, this.mode, this.cam, this.selectedStarId, this.pickingPath ? null : this.hoveredStarId, this.combat.active ? this.combat.angle : null);

    this.icons.update(this.renderer.art);
    this.uiAccumulator += dt;
    if (this.uiAccumulator >= 0.12) {
      this.uiAccumulator = 0;
      this.renderHud(snap, false);
      this.dig.draw(snap);
    }
    paintYard(this.renderer.art); // after the HUD, which may just have made a new canvas

    requestAnimationFrame(this.loop);
  };

  private getDockedInfo(snap: SimStateSnapshot): StationPlace | null {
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
    const shared = sharedStations(snap).find((s) => s.id === id);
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
        modePill.textContent = 'Solo';
        modePill.className = 'vw-mode-pill mode-solo';
      } else if (this.combatSecondsLeft() > 0) {
        modePill.textContent = `In combat · ${this.combatSecondsLeft()}s`;
        modePill.className = 'vw-mode-pill mode-warn';
      } else if (this.transport.connectionState === 'connected') {
        modePill.textContent = `Online · ${this.transport.rttMs ?? '--'} ms`;
        modePill.className = 'vw-mode-pill mode-live';
      } else {
        modePill.textContent = plain(this.transport.connectionState);
        modePill.className = 'vw-mode-pill mode-warn';
      }
    }
    document.getElementById('btn-speed')?.classList.toggle('hidden', isMp);
    document.getElementById('btn-pause')?.classList.toggle('hidden', isMp);

    // Topbar location
    if (transit) {
      this.setText('hud-system-name', `→ ${transit.targetSystemName}`);
      this.setText('hud-cluster-meta', `${transit.fromSystemName} → ${transit.targetClusterName}`);
    } else {
      this.setText('hud-system-name', star.name);
      this.setText('hud-cluster-meta', `${star.clusterName} · ${star.distanceLY.toFixed(1)} LY`);
    }

    const place = placeText(snap, isMp ? { combat: this.combatSecondsLeft(), connected: this.transport.connectionState === 'connected' } : null);
    const badge = document.getElementById('hud-security-badge');
    if (badge) {
      // A narrow phone leaves out the zone, which the map shows too, but never the hazard.
      const [, zone = '', rest = place.text] = /^(.+, )(hazard .+)$/.exec(place.text) ?? [];
      if (badge.textContent !== place.text) badge.innerHTML = `${zone && `<span class="vw-zone">${escapeHtml(zone)}</span>`}${escapeHtml(rest)}`;
      badge.className = `vw-badge ${{ good: 'badge-safe', warn: 'badge-warn', bad: 'badge-danger' }[place.tone]}`;
    }
    const mobileStats = document.getElementById('mobile-header-stats');
    const statsHtml = topStatsHtml(snap);
    if (mobileStats && statsHtml !== this.lastStats) {
      this.lastStats = statsHtml;
      mobileStats.innerHTML = statsHtml;
    }
    this.renderFlightMenu(snap);
    this.syncStationTab(snap);

    const crText = `${Math.floor(p.credits).toLocaleString()} cr`;
    this.setText('hud-credits', crText);
    this.setText('hud-cargo', `${snap.cargoUsed.toFixed(0)} / ${stats.cargoCapacity} m³`);
    this.setText('hud-fuel', `${Math.floor(p.fuel)} / ${stats.maxFuel}`);

    this.setText('btn-speed', `${snap.timeScale}x`);
    this.setText('btn-pause', snap.paused ? 'Resume' : 'Pause');

    const hazardBanner = document.getElementById('hazard-banner');
    if (hazardBanner) {
      if (p.hazardDamageRate > 0) {
        hazardBanner.classList.remove('hidden');
        hazardBanner.textContent = hazardText(star.hazardLevel, stats.hazardRating, p.hazardDamageRate, p.shield > 0);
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
          isHeld(snap) ? 'A Snare stops your jump. Destroy it or leave its circle' : `Jumping to ${target?.name ?? 'the next system'} in ${Math.max(0, p.jumpSpool.remaining).toFixed(1)} s${p.jumpSpool.isRelayJump ? ', by relay' : ''}`,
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
            ? 'On the way, by relay'
            : transit.isGulfCrossing
              ? 'Crossing a void gulf'
              : 'On the way';
          modeEl.className = `vw-section-label ${transit.isGulfCrossing && !transit.isRelayJump ? 'text-amber' : 'text-teal'}`;
        }
        const ahead = roadAhead(snap);
        document.getElementById('btn-transit-stop')?.classList.toggle('hidden', !ahead || isAboard(p));
        this.setText('transit-eta-val', `${formatEta(ahead ? ahead.seconds / Math.max(0.5, snap.timeScale) : etaSec)}`);
        this.setText(
          'transit-route-line',
          `${transit.fromSystemName}  →  ${transit.targetSystemName} ${ahead ? ` →  ${ahead.stars.length > 2 ? `${ahead.stars.length - 2} more  →  ` : ''}${ahead.stars[ahead.stars.length - 1].name}` : `(${transit.targetClusterName})`}`,
        );
        this.setText('transit-dist-meta', `${distRemaining.toFixed(1)} of ${transit.distanceLY.toFixed(1)} LY to go`);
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
    const doing = activityText(snap);
    const orderLabel = transit ? `On the way, ${formatEta(Math.max(0, (transit.duration - transit.elapsed) / Math.max(0.5, snap.timeScale)))}` : p.dockedStationId ? 'Docked' : doing || 'Waiting';
    this.setText('hud-order-status', orderLabel);
    this.setText('hud-shield-val', isNarrow ? `${Math.ceil(p.shield)}` : `${Math.ceil(p.shield)}/${Math.ceil(stats.maxShield)}`);
    this.setText('hud-hull-val', isNarrow ? `${Math.ceil(p.hull)}` : `${Math.ceil(p.hull)}/${stats.maxHull}`);
    this.setText('hud-range-val', `${stats.jumpRangeLY.toFixed(1)} LY`);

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
    // On a phone the bar and the Station tab lead there.
    document.getElementById('btn-open-station')?.classList.toggle('hidden', isNarrow ? !deck : !p.dockedStationId && !deck);
    this.setText('btn-open-station', deck || isAboard(p) ? 'Deck' : 'Station');
    const showStop = !p.dockedStationId && !transit && (p.order.type !== 'IDLE' || !isNarrow);
    document.getElementById('btn-stop-ship')?.classList.toggle('hidden', !showStop);
    document.querySelector('.vw-vitals')?.classList.toggle('is-busy', Boolean(doing) || deck);

    const latestEv = snap.events[0];
    if (latestEv && latestEv.id !== this.lastToastEventId) {
      this.lastToastEventId = latestEv.id;
      this.showToast(latestEv.message, latestEv.severity);
    }
    const notice = snap.multiplayer?.notices?.at(-1)?.atMs ?? 0;
    document.body.classList.toggle('vw-has-notice', notice > 0 || Boolean(snap.multiplayer?.friendAsks?.length || snap.multiplayer?.wingAsks?.length));
    if (notice > this.lastNoticeMs && !this.commsOpen) this.showToast(`You have a message from the server's operator. ${isNarrow ? 'Press the menu button, then Chat,' : 'Press Chat'} to read it.`, 'warn');
    this.lastNoticeMs = Math.max(this.lastNoticeMs, notice);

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

    this.renderWing(snap);
    this.renderInspector(snap, forceLists);
    this.renderContactsList(snap, forceLists);
    this.renderCargoMini(snap, forceLists);
    this.renderTapActionBar(snap, forceLists);
    if (this.mobileSheet) this.renderMobileSheet(snap, forceLists);
    if (this.empireModalOpen) this.renderEmpireModal(snap, forceLists);
    if (this.commsOpen) this.renderCommsDrawer(snap, forceLists);
    this.planetScreen.update(snap);
    this.boatScreen.update();
    const trip = snap.expedition;
    document.getElementById('btn-rover')?.classList.toggle('hidden', !trip || this.planetScreen.isOpen);
    this.setText('btn-rover', trip?.ship ? boatText(trip) : trip?.waitHours ? `Crew waiting: ${waitText(trip)}` : trip?.crew ? 'Crew on the ground' : 'Rover on the ground');
    if (!trip?.waitHours) this.closeCrewAway();
    const waiting = snap.outposts.some((o) => o.event || o.governor?.agenda?.length);
    for (const id of ['btn-empire', 'nav-empire']) document.getElementById(id)?.classList.toggle('vw-has-alert', waiting);
    if (this.pageOnDock && p.dockedStationId === this.pageOnDock.id) {
      const { page, part } = this.pageOnDock;
      this.pageOnDock = null;
      this.openStationPage(page, part);
    }
    this.renderStationModal(snap, forceLists);
    const busy = this.combat.active || p.jumpSpool || transit || this.mobileSheet || this.empireModalOpen || this.mpModalOpen || this.landmarkOpen || this.commsOpen;
    // The empty game behind the menu is not the pilot's, and would pass for a new one.
    const playing = !this.start.open && !(this.transport instanceof MenuTransport);
    const flying = playing && this.mode === 'system' && !busy && !this.planetScreen.isOpen && !this.isStationOpen();
    this.guide.update(snap, flying, forceLists);
    const quiet = flying && !this.people.isOpen && !this.sky.isOpen && !this.hunters.isOpen && this.combatSecondsLeft() === 0;
    this.people.update(snap, quiet);
    this.sky.update(snap, quiet);
    this.hunters.update(snap, quiet);
    this.renderer.hunterShown = this.hunters.shown;
  }

  /** The page with the goals lies over the flight screen alone. */
  private clearForGoals(): void {
    this.combat.leave();
    this.closeMobileSheet();
    this.closeEmpireModal();
  }

  /** Messages lie over the flight screen or a station, and never beside a fight. */
  private clearForPeople(): void {
    this.combat.leave();
    this.closeMobileSheet();
    this.toggleFlightMenu(false);
    if (this.commsOpen) this.toggleCommsDrawer();
  }

  /** Does what a button of the guide says. */
  private followGuide(go: Go): void {
    if (go.do === 'empire') return this.openEmpireModal(go.tab);
    if (go.do === 'planet') return this.openPlanet(go.id);
    if (go.do === 'map') this.showOnMap(go.systemId);
    else if (go.do === 'ping') this.dispatch({ type: 'SCAN_DEEP_SPACE' });
    else if (go.do === 'refine') this.dispatch({ type: 'REFINE_DEUTERIUM', units: go.units });
    else if (go.do === 'station') this.openStationPage(go.tab, go.part);
    else {
      this.setMode('system');
      this.dispatch({ type: go.do === 'dock' ? 'DOCK' : 'MINE', targetId: go.id });
      if (go.do === 'dock') this.pageOnDock = { id: go.id, page: go.tab, part: go.part };
    }
    this.renderHud(this.transport.getSnapshot(), true);
  }

  /** The pictures in the Empire's list of monuments, until each is drawn. */
  private paintMonuments(): void {
    const body = document.getElementById('empire-modal-body');
    this.modelsWait = this.empireModalOpen && Boolean(body) && [paintModels(body!, this.renderer.art, TOWN_LOOKS['Rocky Barren']), paintTownPicture(body!, this.transport.getSnapshot(), this.renderer.art)].some(Boolean);
  }

  private renderEmpireModal(snap: SimStateSnapshot, force: boolean): void {
    const body = document.getElementById('empire-modal-body');
    if (!body) return;
    this.setText('empire-credits', `${Math.floor(snap.player.credits).toLocaleString()} cr`);

    this.empireState.askAlerts = this.alerts.works && !this.alerts.choice.asked;
    const key = empireKey(snap, this.empireState);
    if (!force && (key === this.lastEmpireKey || isPicking(body))) return;
    this.lastEmpireKey = key;

    const page = empirePage(snap, this.empireState);
    const restoreInputs = keepInputs(body);
    const restoreFocus = keepFocus(body);
    body.innerHTML = renderEmpireBodyHtml(snap, this.empireState);
    if (page !== this.lastEmpirePage) body.scrollTop = 0;
    this.lastEmpirePage = page;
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
      (planetId, monument, page) => this.openPlanet(planetId, monument, page),
      {
        showOnMap: (systemId) => {
          this.closeEmpireModal();
          this.showOnMap(systemId);
        },
        close: () => this.closeEmpireModal(),
      },
    );
    body.querySelectorAll<HTMLElement>('[data-alerts]').forEach((btn) =>
      btn.addEventListener('click', () => {
        const yes = btn.dataset.alerts === 'yes';
        void this.alerts.choose({ colony: yes, raid: yes }).then(() => {
          this.showToast(!yes ? 'You can change that in the settings.' : this.alerts.blocked ? 'Your phone blocks notifications. Allow them in its settings.' : 'Your phone will warn you.', yes && !this.alerts.blocked ? 'success' : 'info');
          if (this.empireModalOpen) this.renderEmpireModal(this.transport.getSnapshot(), true);
        });
      }),
    );
    this.paintMonuments();
    restoreFocus();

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
          this.renderMpModal(true);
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

    const mp = this.transport.getSnapshot().multiplayer;
    const restoreInputs = keepInputs(body);
    const restoreFolds = keepFolds(body);
    const result = document.getElementById('test-tool-result')?.textContent ?? '';
    body.innerHTML = renderSettingsHtml(
      {
        mode: this.transport.mode,
        connState: this.transport.connectionState,
        rttMs: this.transport.rttMs,
        onlineCount: mp?.onlineCount ?? 1,
        muted: this.audio.isMuted(),
        music: musicSettingHtml(this.music, this.audio.isMuted()),
        people: peopleWrite(),
        canInstall: Boolean(this.deferredInstallPrompt),
        native: isNativeApp,
        session: loadSession(),
        mustRename: Boolean(mp?.mustRename),
        updateUrl: this.start.updateUrl,
        graphics: graphicsSettingsHtml(this.graphics, this.renderer.art.works, this.device),
        alerts: this.alerts.works ? this.alerts : undefined,
      },
      this.mpState,
    );
    this.setText('test-tool-result', result);
    restoreFolds();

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

    const onSubmit = (form: string, run: () => void) =>
      body.querySelector(form)?.addEventListener('submit', (e) => {
        e.preventDefault();
        run();
      });
    onSubmit('#server-form', () => {
      void this.connectMultiplayer(this.mpState.authMode, pwEl?.value);
    });
    body.querySelector('#btn-mp-signout')?.addEventListener('click', () => this.signOut());
    onSubmit('#keep-form', () => {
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
    onSubmit('#delete-pilot-form', () => {
      body.querySelector<HTMLButtonElement>('#btn-mp-delete-confirm')!.disabled = true;
      void this.deletePilot(body.querySelector<HTMLInputElement>('#mp-delete-password')?.value ?? '');
    });
    bindAccount();
    onSubmit('#rename-form', () => void this.changeCallsign(body.querySelector<HTMLInputElement>('#mp-new-callsign')!.value));
    body.querySelector('#btn-main-menu')?.addEventListener('click', () => this.openMenu());
    body.querySelector('#btn-mp-solo')?.addEventListener('click', () => this.playSolo());
    body.querySelector<HTMLInputElement>('#people-write')?.addEventListener('change', (e) => setPeopleWrite((e.target as HTMLInputElement).checked));
    body.querySelector('#btn-toggle-audio')?.addEventListener('click', () => {
      this.audio.toggleMute();
      this.renderMpModal(true);
    });
    body.querySelector<HTMLInputElement>('#music-level')?.addEventListener('input', (e) => {
      this.music.setLevel(Number((e.target as HTMLInputElement).value));
      this.setText('music-says', musicSays(this.music.level, false));
    });
    for (const kind of ['colony', 'raid', 'done', 'quiet'] as const) {
      const el = body.querySelector<HTMLInputElement>(`#alert-${kind}`);
      el?.addEventListener('change', () => void this.alerts.choose({ [kind]: el.checked }).then(() => this.mpModalOpen && this.renderMpModal(true)));
    }
    body.querySelector('[data-try-push]')?.addEventListener('click', () => {
      this.dispatch({ type: 'TRY_PHONE' });
      this.showToast('It comes within half a minute.', 'info');
    });
    body.querySelector('[data-try-alerts]')?.addEventListener('click', () => void this.tryAlerts());
    body.querySelector('#graphics-copy')?.addEventListener('click', () => {
      const copied = navigator.clipboard?.writeText(`${this.graphics.report(this.device)}, ${window.innerWidth} × ${window.innerHeight}, ${navigator.userAgent}`) ?? Promise.reject(new Error('no clipboard'));
      copied.then(() => this.showToast('Copied. Paste it into a message.', 'success'), () => this.showToast("This device can't copy it. Take a screenshot instead.", 'warn'));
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
    body.querySelectorAll<HTMLElement>('[data-test-tool]').forEach((btn) =>
      btn.addEventListener('click', () => {
        this.setText('test-tool-result', 'Working…');
        this.dispatch({ type: 'TEST_TOOL', tool: btn.dataset.testTool as TestTool });
      }),
    );
    body.querySelector('#btn-desktop-reset-save')?.addEventListener('click', () => this.handleResetSave());
    body.querySelector('#btn-reset-cancel')?.addEventListener('click', () => {
      this.mpState.resetArmed = false;
      this.renderMpModal(true);
    });
    restoreInputs();
  }

  private renderCommsDrawer(snap: SimStateSnapshot, force: boolean): void {
    const body = document.getElementById('comms-body');
    if (!body) return;
    const msgs = readableChat(snap);
    const mp = snap.multiplayer;
    const blocked = (mp?.blocked ?? []).map((b) => b.playerId).join();
    const key = `${this.transport.mode}:${this.mpState.chatChannel}:${msgs.length}:${msgs[0]?.id ?? ''}:${msgs[msgs.length - 1]?.id ?? ''}:${blocked}:${mp?.guest}${mp?.mustAccept}${mp?.chatClosed}:${mp?.notices?.at(-1)?.atMs}:${this.mpState.commsTab}${JSON.stringify([friendsKey(snap), wingKey(snap)])}:${(mp?.peers ?? []).map((p) => p.playerId + p.callsign).join()}:${msgs.map((m) => m.fromCallsign).join()}`;
    if (!force && key === this.lastCommsKey) return;
    this.lastCommsKey = key;

    const solo = this.transport.mode === 'solo';
    if (solo && !snap.testWing) {
      body.innerHTML = `<p class="vw-muted-note">Chat is for playing online. You play offline now, so nobody else is here.</p><button id="btn-chat-online" type="button" class="vw-btn vw-btn-ghost">Play online</button>`;
      body.querySelector('#btn-chat-online')!.addEventListener('click', () => {
        this.toggleCommsDrawer();
        this.openMenu();
      });
      return;
    }

    const restoreInputs = keepInputs(body);
    // Stay at the newest message, unless the player has scrolled up to read.
    const old = body.querySelector('.vw-chat-log');
    const scrolled = old && old.scrollHeight - old.scrollTop - old.clientHeight > 24 ? old.scrollTop : null;
    const tab: CommsTab = solo || (this.mpState.commsTab === 'wing' && mp?.wingAsks) ? 'wing' : this.mpState.commsTab === 'friends' && mp?.friends ? 'friends' : 'chat';
    const listAt = body.querySelector('.vw-friends')?.scrollTop ?? 0;
    body.innerHTML =
      (solo ? '' : commsTabsHtml(mp, tab)) +
      (tab === 'wing' ? renderWingHtml(snap, this.mpState.wing, solo ? '' : wingChatHtml(snap, this.mpState), wingPastHtml(snap, this.mpState)) : tab === 'friends' ? renderFriendsHtml(snap, this.mpState) : renderChatPanelHtml(snap, this.mpState));
    const log = body.querySelector('.vw-chat-log');
    if (log) log.scrollTop = scrolled ?? log.scrollHeight;
    const list = body.querySelector('.vw-friends');
    if (list) list.scrollTop = listAt;
    const redraw = () => this.renderCommsDrawer(this.transport.getSnapshot(), true);
    body.querySelectorAll<HTMLElement>('[data-comms-tab]').forEach((b) =>
      b.addEventListener('click', () => {
        this.mpState.commsTab = b.dataset.commsTab as CommsTab;
        redraw();
      }),
    );
    bindFriends(body, this.mpState, (cmd) => this.dispatch(cmd), (systemId) => {
      this.toggleCommsDrawer();
      this.showOnMap(systemId);
    }, redraw);
    bindChatModeration(body, this.mpState, (cmd) => this.dispatch(cmd), redraw);
    body.querySelector('#btn-chat-password')?.addEventListener('click', () => {
      this.toggleCommsDrawer();
      this.openMpModal();
    });
    const chSel = body.querySelector<HTMLSelectElement>('#mp-chat-channel');
    const input = body.querySelector<HTMLInputElement>('#mp-chat-input');
    const send = () => {
      const text = input?.value.trim() ?? '';
      if (!text) return;
      input!.value = '';
      this.dispatch({ type: 'SEND_CHAT', channel: tab === 'wing' ? 'wing' : this.mpState.chatChannel, text });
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

  private async tryAlerts(): Promise<void> {
    const say = (text: string): void => this.setText('test-tool-result', text);
    if (!this.transport.getSnapshot().ahead?.length) return say('There is nothing to tell you yet. Found a colony first.');
    this.alerts.trying = await this.alerts.allow();
    say(this.alerts.trying ? 'Now leave the app. The first one comes in a few seconds, or up to a minute later.' : 'Your phone blocks notifications. Allow them in its settings first.');
  }

  private handleResetSave(): void {
    if (!this.mpState.resetArmed) {
      this.mpState.resetArmed = true;
      if (this.mpModalOpen) this.renderMpModal(true);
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

  private bindNames(root: HTMLElement): void {
    bindNameMenus(root, this.mpState, (cmd) => this.dispatch(cmd), () => this.renderHud(this.transport.getSnapshot(), true));
  }

  /** The bar on a phone for what is selected, or for the station the ship is docked at. */
  private renderTapActionBar(snap: SimStateSnapshot, force: boolean): void {
    const bar = document.getElementById('tap-action-bar');
    if (!bar) return;
    const p = snap.player;
    if (!HULLS[p.hullId]?.hangar) this.deckOpen = false; // launched from its hangar
    const onMap = this.mode === 'archipelago';
    // The system view already follows the ship.
    document.getElementById('btn-recenter')?.classList.toggle('hidden', !onMap);
    const hideAll =
      window.innerWidth > 900 ||
      Boolean(p.jumpTransit) ||
      Boolean(this.mobileSheet) ||
      this.empireModalOpen ||
      this.mpModalOpen ||
      this.landmarkOpen ||
      Boolean((p.dockedStationId || this.deckOpen) && !this.stationModalManuallyClosed);
    const star = onMap ? starById(snap.knownStars, this.selectedStarId) : null;
    const sel = hideAll || (onMap && (!star || star.id === snap.currentSystemId)) ? null : this.selection(snap);
    bar.classList.toggle('hidden', !sel);
    bar.classList.toggle('is-docked', sel?.kind === 'docked');
    if (!sel) return;
    if (sel.id !== this.tapMoreFor) this.tapMore = false;
    this.tapMoreFor = sel.id;

    let extra = '';
    if (star) {
      const event = skyNote(snap, star.id);
      extra = (event ? `<div class="vw-tap-note"><span style="color:${event.color}">${escapeHtml(event.label)}</span>. ${event.text}</div>` : '') + (snap.readings ?? [])
        .filter((r) => r.systemId === star.id)
        .map((r) => `<div class="vw-tap-note" data-testid="deep-reading" style="color:${readingColor(r)}">${escapeHtml(readingText(r))}${r.resourceId ? '' : '. Fly there to see what it is.'}</div>`)
        .join('') + this.coloniesAt(snap, star, 'vw-tap-note');
      if (this.route.legs) extra += this.fuelChoiceHtml(snap, this.route.legs);
    }
    const html = tapBarHtml(sel, { more: this.tapMore, extra, ...this.nameMenus(snap, sel) });
    if (!force && (html === this.lastTapBarKey || bar.querySelector(':active'))) return;
    this.lastTapBarKey = html;
    bar.innerHTML = html;
    this.bindSelection(bar, sel);
    this.bindNames(bar);
    this.bindFuelChoice(bar);
    bar.querySelector('#tap-more')?.addEventListener('click', () => {
      this.tapMore = !this.tapMore;
      this.renderHud(this.transport.getSnapshot(), true);
    });
    bar.querySelector('#tap-dismiss')?.addEventListener('click', () => {
      if (onMap) this.selectedStarId = null;
      else this.dispatch({ type: 'SELECT_TARGET', targetId: null });
      this.renderHud(this.transport.getSnapshot(), true);
    });
  }

  /** The button that reports or hides the name of another pilot's station, and what it opens. */
  private nameMenus(snap: SimStateSnapshot, sel: Selection): { menu: string; menuActions: string } {
    const o = sel.owner;
    if (!o) return { menu: '', menuActions: '' };
    return {
      menu: nameMenuButton(snap.multiplayer, 'station', sel.id, o.id, this.mpState.nameMenuId),
      menuActions: nameMenuActions(snap.multiplayer, 'station', sel.id, o.id, o.callsign, this.mpState.nameMenuId),
    };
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
        const tolls = sharedStations(snap).map((s) => `${s.id}${s.accessMode}${s.tollCredits}`).join();
        const key = `sh-map:${snap.currentSystemId}:${snap.instantJump}:${this.selectedStarId}:${snap.chartedSystemIds.size}:${this.starSearch}:${this.bookmarks.size}:${Math.floor(p.fuel)}:${tolls}:${readingsKey(snap)}`;
        if (!force && key === this.lastSheetKey) return;
        this.lastSheetKey = key;

        this.setText('sheet-title', 'Systems you know');
        this.setText('sheet-subtitle', `${snap.chartedSystemIds.size.toLocaleString()} on your map · one jump takes you ${stats.jumpRangeLY.toFixed(1)} LY`);
        const restoreFolds = keepFolds(body);
        this.starListBox(body).innerHTML =
          (this.starSearch ? '' : readingsHtml(snap)) +
          starRowsHtml(snap, rows, { selectedId: this.selectedStarId, bookmarks: this.bookmarks, attr: 'data-sh-star', jump: true }) +
          this.starListEnd(more, rows.length);
        restoreFolds();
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

      this.setText('sheet-title', 'Nearby');
      this.setText('sheet-subtitle', p.jumpTransit ? 'Nothing to see while you jump' : snap.activeSystem.star.name);
      if (p.jumpTransit) {
        body.innerHTML = `<p class="vw-muted-note">You will see what is there when you arrive in ${escapeHtml(p.jumpTransit.targetSystemName)}.</p>`;
        return;
      }
      const key = `sh-sys:${nearbyKey(snap)}:${[...this.nearbyOpen]}`;
      if (!force && (key === this.lastSheetKey || body.querySelector(':active'))) return;
      if (this.lastSheetKey === '') this.nearbyFrom = { x: p.x, y: p.y };
      this.lastSheetKey = key;
      body.innerHTML = nearbyHtml(nearby(snap, this.nearbyFrom), this.nearbyOpen, p.selectedTargetId);
      this.bindNearby(body, () => this.closeMobileSheet());
      return;
    }

    // What is in the hold, the ship and the way to chat and settings
    const key = `sh-ship:${p.hullId}:${Math.floor(p.credits)}:${snap.cargoUsed}:${Math.floor(p.fuel)}:${Math.floor(p.shield)}:${Math.floor(p.hull)}:${snap.paused}:${snap.events[0]?.id ?? 0}:${this.transport.mode}:${p.dockedStationId}:${!!p.jumpTransit}:${p.unpaid}`;
    if (!force && key === this.lastSheetKey) return;
    this.lastSheetKey = key;

    const [title, sub] = shipSheetTitle(snap);
    this.setText('sheet-title', title);
    this.setText('sheet-subtitle', sub);
    const goals = `<div class="vw-sheet-section">${goalsRowHtml(snap)}</div>`;
    const restoreFolds = keepFolds(body);
    body.innerHTML = shipSheetHtml(snap, { cargo: this.cargoLines(snap), goals, solo: this.transport.mode === 'solo' });
    restoreFolds();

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
  }

  /** The panel on a computer for what is selected, with all there is to know about it. */
  private renderInspector(snap: SimStateSnapshot, force: boolean): void {
    const body = document.getElementById('inspector-target-body');
    if (!body || window.innerWidth <= 900) return;
    const tr = snap.player.jumpTransit;
    let heading = 'Selected';
    let sub = '';
    let html: string;
    let sel: Selection | null = null;
    if (this.mode === 'archipelago') {
      const star = starById(snap.knownStars, this.selectedStarId) ?? snap.activeSystem.star;
      sel = this.mapSelection(snap);
      heading = 'Star system';
      html = inspectorHtml(sel, { above: this.starNotes(snap, star), below: this.travelNotes(snap, star, sel) });
    } else if (tr) {
      const etaSec = Math.max(0, (tr.duration - tr.elapsed) / Math.max(0.5, snap.timeScale));
      heading = 'On the way';
      sub = tr.isRelayJump ? 'By relay' : tr.isGulfCrossing ? 'Across a void gulf' : 'Jump';
      html = `
        <div class="vw-target-title">${escapeHtml(tr.fromSystemName)} → ${escapeHtml(tr.targetSystemName)}</div>
        <div class="vw-kv-grid">
          <div><div class="vw-kv-label">Arrives in</div><span class="text-teal">${formatEta(etaSec)}</span></div>
          <div><div class="vw-kv-label">Distance</div>${tr.distanceLY.toFixed(1)} LY</div>
          <div><div class="vw-kv-label">Destination</div>${escapeHtml(tr.targetClusterName)}</div>
          <div><div class="vw-kv-label">Progress</div>${Math.min(100, Math.round((tr.elapsed / tr.duration) * 100))}%</div>
        </div>
        <p class="vw-muted-note">You cannot steer on the way. The map and your empire stay open.</p>`;
    } else {
      sel = this.selection(snap);
      html = sel
        ? inspectorHtml(sel, { below: sel.kind === 'planet' ? describePlanet(snap, sel.id) : '', ...this.nameMenus(snap, sel) })
        : '<p class="vw-muted-note">Click something in space or in the list below to see what it is. Right-click it to go there.</p>';
    }
    this.setText('inspector-heading', heading);
    this.setText('inspector-sub', sel?.type ?? sub);
    if (!force && (html === this.lastInspectorKey || body.querySelector(':active'))) return;
    this.lastInspectorKey = html;
    const refocus = keepFocus(body);
    body.innerHTML = html;
    refocus();
    if (sel) this.bindSelection(body, sel);
    this.bindNames(body);
    this.bindFuelChoice(body);
  }

  /** The colonies run by others in a system the pilot has been to, and what they want this week. */
  private coloniesAt(snap: SimStateSnapshot, star: StarSystemDef, css: string): string {
    if (!snap.chartedSystemIds.has(star.id)) return '';
    return (snap.settled ?? []).filter((c) => c.systemId === star.id).map((c) => {
      const wants = (c.wants ?? []).map((id) => RESOURCES[id]?.name ?? id).join(' and ');
      return `<div class="${css}" data-testid="npc-colony"><span style="color:#a9c1dc">${escapeHtml(c.name)}</span>, a ${TOWN.stages[c.stage]?.name ?? 'colony'} run by others${PORTS.npcLevels[c.stage] ? ', with a Spaceport' : ''}.${wants ? ` Pays extra for ${escapeHtml(wants)} this week.` : ''}</div>`;
    }).join('');
  }

  /** What there is to know about a star system. */
  private starNotes(snap: SimStateSnapshot, star: StarSystemDef): string {
    const disc = snap.multiplayer?.discoveries?.[star.id];
    const trait = star.trait ? TRAIT_INFO[star.trait] : null;
    const note = landmarkNote(snap, star.id);
    const event = skyNote(snap, star.id);
    const monuments = monumentsBySystem(snap).get(star.id)?.map((m) => `${MONUMENTS_BY_ID[m.kind].name} of ${m.by}`).join(', ');
    const nebula = landmarksIn(snap).clouded.get(star.id);
    const deep = (snap.readings ?? []).filter((r) => r.systemId === star.id);
    return `
        ${trait && star.region && snap.chartedSystemIds.has(star.id) ? `<div class="vw-mono-dim" data-testid="region">${escapeHtml(star.region)} · <span style="color:${trait.color}">${trait.label}</span>. ${trait.text}</div>` : ''}
        ${note ? `<div class="vw-mono-dim" data-testid="landmark"><span style="color:${note.color}">${note.label}</span>. ${note.text}</div>` : ''}
        ${event ? `<div class="vw-mono-dim" data-testid="sky-note"><span style="color:${event.color}">${escapeHtml(event.label)}</span>. ${event.text}</div>` : ''}
        ${deep.map((r) => `<div class="vw-mono-dim" data-testid="deep-reading"><span style="color:${readingColor(r)}">${escapeHtml(readingText(r))}</span>. ${r.resourceId ? `A very rare vein, as you last saw it.` : 'Something very rare is here. Fly there to see what.'}</div>`).join('')}
        ${monuments ? `<div class="vw-mono-dim" data-testid="monuments"><span style="color:#ffd98a">Monuments</span>: ${escapeHtml(monuments)}</div>` : ''}
        ${this.coloniesAt(snap, star, 'vw-mono-dim')}
        ${nebula ? `<div class="vw-mono-dim">In the ${escapeHtml(nebula.name)} nebula: scans reach half as far, and pilots are harder to find.</div>` : ''}
        ${disc ? `<div class="vw-mono-dim text-teal">First charted by ${escapeHtml(disc.firstChartedBy)}</div>` : ''}`;
  }

  /** What to know about the way there. */
  private travelNotes(snap: SimStateSnapshot, star: StarSystemDef, sel: Selection): string {
    const transit = snap.player.jumpTransit;
    const pace = Math.max(0.5, snap.timeScale);
    if (transit) {
      const ahead = roadAhead(snap);
      return `<p class="vw-muted-note text-teal">Arriving in ${formatEta((transit.duration - transit.elapsed) / pace)}.${ahead ? ` Then on to ${escapeHtml(ahead.stars[ahead.stars.length - 1].name)}, in ${formatEta(ahead.seconds / pace)}.` : ''}</p>`;
    }
    if (star.id === snap.currentSystemId) return `<p class="vw-muted-note">You are here. A scan [P] finds stars within ${scanRangeHere(snap).toFixed(0)} LY.</p>`;
    const assess = assessJumpFromSnapshot(snap, star.id);
    if (this.route.legs) return (assess.hullCost > 0 ? `<p class="vw-muted-note text-amber">Black hole: ${escapeHtml(assess.reason ?? '')}.</p>` : '') + this.routeHtml(snap, this.route.legs) + this.fuelChoiceHtml(snap, this.route.legs);
    if (!assess.canJump) return '';
    if (assess.hullCost > 0) return '<p class="vw-muted-note text-amber">The black hole flings you there. There is no way back but your own drive.</p>';
    return sel.tone === 'good'
      ? '<p class="vw-muted-note text-success">You have the fuel to get there and back.</p>'
      : '<p class="vw-muted-note text-amber">You have no fuel for the way back. Bring Deuterium Ice, or fill up there.</p>';
  }

  private renderContactsList(snap: SimStateSnapshot, force: boolean): void {
    const container = document.getElementById('contacts-list');
    if (!container) return;

    if (this.mode === 'archipelago') {
      const { rows, more } = listStars(snap, this.starSearch, this.bookmarks);
      const key = `map:${snap.currentSystemId}:${snap.instantJump}:${Math.floor(snap.player.fuel)}:${!!snap.player.jumpTransit}:${this.selectedStarId}:${snap.chartedSystemIds.size}:${this.starSearch}:${this.bookmarks.size}:${snap.relayLinks.length}:${readingsKey(snap)}`;
      if (!force && key === this.lastContactsKey) return;
      this.lastContactsKey = key;

      this.setText('contacts-heading', 'Systems you know');
      this.setText('contacts-count', `${snap.chartedSystemIds.size}`);
      const restoreFolds = keepFolds(container);
      this.starListBox(container).innerHTML =
        (this.starSearch ? '' : readingsHtml(snap)) +
        starRowsHtml(snap, rows, { selectedId: this.selectedStarId, bookmarks: this.bookmarks, attr: 'data-star-id', jump: false }) +
        this.starListEnd(more, rows.length);
      restoreFolds();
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
      this.setText('contacts-heading', 'Nearby');
      this.setText('contacts-count', '');
      container.innerHTML = `<p class="vw-muted-note">You will see what is there when you arrive in ${escapeHtml(snap.player.jumpTransit.targetSystemName)}.</p>`;
      return;
    }

    if (window.innerWidth <= 900) return;
    const p = snap.player;
    // The order stays put under the pointer, and is measured anew once the ship is somewhere else.
    const moved = Math.hypot(p.x - this.nearbyFrom.x, p.y - this.nearbyFrom.y) > 200 && !container.matches(':hover, :focus-within');
    const key = `sys:${nearbyKey(snap)}:${[...this.nearbyOpen]}:${moved ? 'moved' : Math.floor(performance.now() / 2000)}`;
    if (!force && (key === this.lastContactsKey || container.querySelector(':active'))) return;
    if (moved) this.nearbyFrom = { x: p.x, y: p.y };
    this.lastContactsKey = key;
    const groups = nearby(snap, this.nearbyFrom);
    this.setText('contacts-heading', 'Nearby');
    this.setText('contacts-count', `${groups.reduce((n, g) => n + g.lines.reduce((m, l) => m + ('item' in l ? 1 : l.items.length), 0), 0)}`);
    const html = nearbyHtml(groups, this.nearbyOpen, p.selectedTargetId, true);
    if (html === this.lastContactsHtml && container.querySelector('.vw-near-group')) return;
    this.lastContactsHtml = html;
    const refocus = keepFocus(container);
    container.innerHTML = html;
    refocus();
    this.bindNearby(container);
  }

  /** `done` closes the sheet the list is in, if any. */
  private bindNearby(root: HTMLElement, done?: () => void): void {
    const run = (id: string, actionId: string) => {
      const act = selectInSystem(this.transport.getSnapshot(), id)?.actions.find((a) => a.id === actionId);
      if (act?.intent.kind === 'focus') this.dispatch({ type: 'SELECT_TARGET', targetId: id });
      done?.();
      if (act?.enabled) this.runAction(act);
      else this.renderHud(this.transport.getSnapshot(), true);
    };
    root.querySelectorAll<HTMLElement>('[data-near-fold]').forEach((b) =>
      b.addEventListener('click', () => {
        const kind = b.dataset.nearFold!;
        if (!this.nearbyOpen.delete(kind)) this.nearbyOpen.add(kind);
        this.renderHud(this.transport.getSnapshot(), true);
      }),
    );
    root.querySelectorAll<HTMLElement>('[data-sh-sel]').forEach((b) => {
      b.addEventListener('click', () => {
        this.dispatch({ type: 'SELECT_TARGET', targetId: b.dataset.shSel! });
        done?.();
        this.renderHud(this.transport.getSnapshot(), true);
      });
      if (b.dataset.dbl) b.addEventListener('dblclick', () => run(b.dataset.shSel!, b.dataset.dbl!));
    });
    root.querySelectorAll<HTMLElement>('[data-sh-act]').forEach((b) => b.addEventListener('click', () => run(b.dataset.shId!, b.dataset.shAct === 'focus' ? 'focus-fl' : b.dataset.shAct!)));
  }

  private dumpOpen: ResourceId | null = null;
  /** Closes the map's legend, and says whether it was open. */
  private closeLegend: () => boolean = () => false;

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
    const tabs = document.getElementById('station-tabs');
    const content = document.getElementById('modal-tab-content');
    if (!modal || !tabs || !content) return;
    const place = this.getDockedInfo(snap);
    const open = Boolean(place) && !this.stationModalManuallyClosed;
    modal.classList.toggle('hidden', !open);
    // On a phone the station's own tabs stand where the game's tabs are.
    document.getElementById('app')?.classList.toggle('at-station', open && !this.empireModalOpen && !this.mobileSheet && !this.planetScreen.isOpen);
    if (!place || !open) return;

    const page = pageToShow(snap, place, this.stationPage);
    this.stationPage = page;
    const ui: StationUi = {
      page, state: this.station, move: this.moveState, workshop: this.workshopState,
      fitting: this.fitting, haul: this.haulState, mp: this.mpState, empire: this.empireState,
    };
    const key = stationKey(snap, place, ui);
    if (!force && (key === this.lastModalKey || isPicking(modal))) return;
    this.lastModalKey = key;

    const behind = pageAbove(page, place, this.fitting) !== null;
    document.getElementById('btn-station-back')!.classList.toggle('hidden', !behind);
    document.getElementById('btn-undock')!.classList.toggle('hidden', !snap.player.dockedStationId);
    this.setText('undock-label', isPort(snap.player.dockedStationId) ? 'Take off' : 'Undock');
    this.setText('station-modal-title', behind ? pageTitle(page, snap, this.fitting) : place.name);
    this.setText('station-modal-sub', behind ? place.name : page === 'market' && place.hasMarket ? marketSub(snap) : stationSub(snap, place));
    this.setText('modal-credits', `${Math.floor(snap.player.credits).toLocaleString()} cr`);

    const on: StationActs = {
      getSnap: () => this.transport.getSnapshot(),
      dispatch: (cmd) => this.dispatch(cmd),
      redraw: () => {
        this.renderHud(this.transport.getSnapshot(), true);
      },
      stale: () => (this.lastModalKey = ''),
      openPage: (page) => this.openStationPage(page),
      openCrew: () => this.boatScreen.open(),
      openEmpire: (tab) => this.openEmpireModal(tab),
      make: (gear) => this.openWorkshopFor(gear),
      showOnMap: (id) => this.showOnMap(id),
      bindNames: (root) => this.bindNames(root),
      buzz: () => this.buzz(8),
    };
    drawTabs(tabs, snap, place, page, on, ui.fitting);
    drawPage(content, page, snap, place, ui, on);
  }

  /** Shows how to make a module or hull that no shop sells. */
  private openWorkshopFor(gear: string): void {
    this.workshopState = { item: CRATES.get(gear)!, count: 1 };
    this.openStationPage('workshop');
    document.querySelector('.vw-open:has([data-testid="workshop-item"])')?.scrollIntoView({ block: 'start' });
  }

  private setText(id: string, text: string): void {
    const el = document.getElementById(id);
    if (el && el.textContent !== text) el.textContent = text;
  }
}
