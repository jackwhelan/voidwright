import { isSystemInRelayNetwork } from '../sim-core/empire';
import { RESOURCES } from '../sim-core/catalog';
import { RULES } from '../sim-core/rules';
import { EXPLORED, KNOW_DEPOSITS, KNOW_SITES, KNOW_TERRAIN, type Expedition, type PlanetInfo, type SurfaceSettlement, type SurfaceView } from '../sim-core/expedition';
import { CAVE, CREW_GOALS, CREW_PLACES, crewMoveCost, isCrewTrip, mostOf, packFor, pickCrew, type CaveView } from '../sim-core/crew';
import { researchBonus, researchEffect } from '../sim-core/research';
import { getOutpostDeployCost, getSettlementCost, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import {
  buildingAt,
  colonySells,
  BUILDINGS,
  BUILDINGS_BY_ID,
  type BuildingDef,
  CARE,
  freeSpots,
  getBuildingCost,
  getFood,
  getMoveCost,
  getPower,
  getRefund,
  getRoadCost,
  MAX_LEVEL,
  NPC_GROWTH,
  NPC_TRADE,
  NPC_WORKS,
  PART,
  priceColonySale,
  monumentSpots,
  projectSpots,
  TOWN,
  tryTown,
} from '../sim-core/buildings';
import {
  findPath,
  getWorldNote,
  hexDistance,
  hexesWithin,
  hexNeighbors,
  PLANET_RULES,
  groundGrowth,
  planetSize,
  SITES,
  TERRAIN,
  TERRAIN_BY_CHAR,
  TRAITS,
  type VaultState,
} from '../sim-core/planets';
import { ownCargo } from '../sim-core/hauls';
import { PORT, PORTS, portHexes, portId, portSpots, visitors } from '../sim-core/ports';
import { portsOn } from '../sim-core/queries';
import { regionOf } from '../sim-core/colonies';
import { PROJECT_RULES, PROJECTS, PROJECTS_BY_ID, projectHexes, projectShare } from '../sim-core/projects';
import type { AccessMode, MultiplayerCommand, OutpostState, PlanetBody, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml, pooledCount } from './empire-ui';
import { bindColonyEvents, colonyKey, colonyPageHtml, colonyRowsHtml, colonyTopHtml, portDoes, visitorsText, foldHtml, jobText, newColonyState, openHolding, supplyChoice, wardHtml, type ColonyPage } from './colony-ui';
import { planetStep } from './planet-next';
import { icon } from './icons';
import { calloutHtml, lockedHtml, rowHtml } from './ui-kit';
import { amountChooserHtml, amountOpener, bindAmountEvents, holdFits, newAmountState, type AmountAction, type AmountChoice } from './goods-move';
import { isPicking, keepFocus, keepInputs } from './forms';
import { orbitPlanet } from './renderer';
import type { Art } from './art/art';
import { modelPicture, monumentPrice, paintModels } from './monument-ui';
import { MONUMENTS_BY_ID } from '../sim-core/monuments';
import { aloneHtml, btn, caveHtml, crewSiteHtml, homeButton, hullText, packHtml, tripHtml, type PackDraft } from './crew-ui';
import { Ground, isUnexplored } from './art/ground';
import { darkPlots, TOWN_LOOKS, Towns } from './art/town';

const SQRT3 = Math.sqrt(3);
/** What an older server scans instead of regions. */
const SECTORS = ['West', 'Middle', 'East'];
const FOCUS = [
  { id: 'terrain', label: 'Terrain', hint: 'exact ground, vents, soil, and one hidden trait' },
  { id: 'minerals', label: 'Minerals', hint: 'ore deposits' },
  { id: 'signals', label: 'Signals', hint: 'places worth a stop' },
] as const;
// What an orbital scan shows, before the exact ground is known.
const ROUGH = {
  L: { name: 'Solid ground', color: '#3c4552', cost: 2 },
  H: { name: 'High ground', color: '#525c6b', cost: 4 },
  W: { name: 'Liquid', color: '#263f58', cost: 4 },
  '?': { name: 'Not scanned', color: '#10161f', cost: Infinity },
} as Record<string, { name: string; color: string; cost: number }>;

const ground = (tile: string) => TERRAIN_BY_CHAR[tile] ?? ROUGH[tile];
const bitsAt = (v: SurfaceView, hex: number) => v.known.charCodeAt(hex) - 48;
/** What a place is called, whether a rover or only a crew can deal with it. */
/** Whether this hex is the middle of ruins that the pilot can settle at half the price. */
const ownRuin = (v: SurfaceView, hex: number) => !!v.ruins?.some((r) => r.mine && r.hex === hex);
const placeName = (site: string) =>
  site === 'signal' ? 'unknown signal' : site === 'way' ? 'a way down, for a crew' : site === 'vault' ? 'Precursor vault' : (SITES[site] ?? CREW_PLACES[site])?.name ?? site;

/** A price in credits and goods. */
const price = (credits: number, goods?: Partial<Record<ResourceId, number>>) =>
  [`${credits.toLocaleString()} cr`, ...Object.entries(goods ?? {}).map(([id, n]) => `${n} ${RESOURCES[id as ResourceId].name}`)].join(', ');

/** What the pilot lacks for a price, or ''. Goods count from the hold and from stores in the system. */
function lacks(snap: SimStateSnapshot, op: OutpostState, credits: number, goods?: Partial<Record<ResourceId, number>>): string {
  if (op.systemId !== snap.currentSystemId) return `Fly to ${op.systemName} first.`;
  const short = (Object.entries(goods ?? {}) as [ResourceId, number][]).filter(([id, n]) => pooledCount(snap, id, true) < n).map(([id, n]) => `${n} ${RESOURCES[id].name}, you have ${pooledCount(snap, id, true)}`);
  return [snap.player.credits < credits && `You need ${credits.toLocaleString()} cr.`, short.length && `You need ${short.join('; ')}.`].filter(Boolean).join(' ');
}

/** The one thing to do, or a second thing beside it if `kind` is ghost. The label must be safe already. */
const big = (act: string, label: string, kind = 'primary', disabled = false) => `<button type="button" class="vw-btn vw-btn-${kind} vw-btn-big" data-pl="${act}" ${disabled ? 'disabled' : ''}>${label}</button>`;

const sentence = (text: string) => `${text.charAt(0).toUpperCase()}${text.slice(1)}`;
/** The buildings in the order they are offered. */
const BUILD_GROUPS = [
  { name: 'Work', kinds: ['mine', 'farm', 'lab', 'warehouse'] },
  { name: 'People', kinds: ['habitat', 'park', 'clinic'] },
  { name: 'Power and safety', kinds: ['generator', 'turret', 'storm_shield'] },
];
/** Words for a building in a list, where there is room for one. */
const BUILD_ICONS: Record<string, string> = { mine: 'ui_jobs', farm: 'ui_supplies', lab: 'ui_research', warehouse: 'ui_hold', habitat: 'ui_people', park: 'ui_planet', clinic: 'ui_repair', generator: 'ui_fuel', turret: 'ui_shield', storm_shield: 'ui_shield' };

/** "Cold, thin air" and so on, in the units people know. */
export function describePlanet(snap: SimStateSnapshot, planetId: string): string {
  const info = snap.planetInfo?.[planetId];
  if (!info) return '';
  const cells: [string, string][] = [
    ['World', info.world],
    ['Gravity', `${(info.gravity / 100).toFixed(2)} g`],
    ['Temperature', `${info.temperature} °C`],
    ['Air', info.atmosphere],
    ['Habitability', `${info.habitability}%`],
    ['Radiation', ['none', 'low', 'high', 'severe'][info.radiation]],
  ];
  const traits = info.traits
    .map((id) => `<span class="vw-tag" title="${escapeHtml(TRAITS[id].text)}">${escapeHtml(TRAITS[id].name)}</span>`)
    .join(' ');
  const hidden = info.hiddenTraits > 0 ? `<span class="vw-tag tag-warn">${info.hiddenTraits} more to find</span>` : '';
  const neighbours = (info.towns ?? []).filter((t) => t.name).map((t) =>
    `<div class="vw-mono-dim">${escapeHtml(`${t.name}: a ${TOWN.stages[t.stage].name} of ${(t.people ?? 0).toLocaleString()} people, run by ${t.owner}.`)}</div>`).join('');
  return `<div class="vw-kv-grid">${cells.map(([k, v]) => `<div><div class="vw-kv-label">${k}</div>${escapeHtml(v)}</div>`).join('')}</div>
    <div class="vw-btn-row">${traits} ${hidden}</div>${neighbours}`;
}

type Town = NonNullable<PlanetInfo['towns']>[number];

/** How an NPC colony is getting on, and what it needs to grow. */
function growthText(town: Town): string {
  const next = TOWN.stages[town.stage + 1];
  const supplied = TOWN.needs.every((n) => n.stage > town.stage || (town.stock?.[n.id as ResourceId] ?? 0) > 0);
  const wait = Math.max(0, NPC_GROWTH.stageDays - (town.supplied ?? 0));
  if (!supplied) return 'It makes half of what its people use. Bring some of everything it wants, and it grows.';
  if (!next) return 'It has all it wants.';
  const until = `It becomes a ${next.name} ${wait ? `after ${wait} more supplied ${wait === 1 ? 'day' : 'days'}, and ` : ''}once it has ${Math.ceil(TOWN.stages[town.stage].people * NPC_GROWTH.leastFull).toLocaleString()} people.`;
  return `It has all it wants${town.full ? ', but no land left for more homes' : ' and is growing'}. ${until}`;
}

/** One planet from above: scans, the rover, vaults and settling. */
export class PlanetScreen {
  private planetId: string | null = null;
  private selected = -1;
  private route: number[] = [];
  private walkLevel = 0;
  private walkAir = -1; // what they had to breathe before the last step underground, or -1 for a drive
  private expected = -1; // the hex the rover was told to go to
  private confirmRecall = false;
  private confirmDrive = ''; // 'home' or 'drive', once it was asked whether to lose what the rover carries
  private pack: PackDraft | null = null; // while a crew is being packed
  private letGo = -1;
  private lastKey = '';
  private lastRoverHex = -1;
  private fitted = ''; // the map the zoom was last set for
  private region = 0; // the one the scan buttons are for
  private moving = -1; // the building that is looking for a new place
  private confirmRemove = -1;
  private placeSoon = false; // once the ground is here
  private placing: string | null = null; // the grand project or monument that is looking for a place
  private confirmTake = false;
  private pictures = false; // whether some of the projects in the panel are still to be drawn
  private readonly amount = newAmountState();
  /** Which of the colony's pages is open. Its amounts are those of this panel. */
  private readonly colony = { ...newColonyState(), amount: this.amount };
  private picked: string | null = null; // the building whose price is open
  private smallest = 9; // the size of a hex with the whole map in view
  private middles: { of: string; at: { x: number; y: number }[] } | null = null;
  private cam = { x: 0, y: 0, size: 18 };
  private pointers = new Map<number, { x: number; y: number }>();
  private dragged = false;
  private drawnAt = 0;
  private wasLand = false;
  private planned: { tiles: string; from: number; to: number; way: ReturnType<typeof findPath> } | null = null;
  private readonly ground: Ground;
  private readonly towns: Towns;

  constructor(
    private readonly getSnapshot: () => SimStateSnapshot,
    private readonly dispatch: (cmd: SimCommand | MultiplayerCommand) => void,
    private readonly art: Art,
    private readonly isCalm: () => boolean,
  ) {
    this.ground = new Ground(art);
    this.towns = new Towns(art);
    this.el('btn-close-planet').addEventListener('click', () => this.close());
    this.el('planet-panel').addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-pl]');
      if (b && !b.disabled) this.act(b.dataset.pl!);
    });
    this.bindCanvas();
    window.addEventListener('resize', () => this.isOpen && this.draw());
  }

  /** The planet on screen. */
  get planet(): string | null {
    return this.planetId;
  }

  get isOpen(): boolean {
    return this.planetId !== null;
  }

  /** Opens a planet, to look for a place for a monument if one is named, or at a page of the pilot's colony there. */
  open(planetId: string, monument?: string, page?: ColonyPage): void {
    this.planetId = planetId;
    this.selected = this.moving = this.confirmRemove = -1;
    this.placing = monument ?? null;
    this.placeSoon = Boolean(monument);
    this.confirmTake = false;
    this.picked = null;
    openHolding(this.colony, null, page);
    this.region = 0;
    this.route = [];
    this.pack = null;
    this.lastKey = '';
    this.fitted = '';
    this.lastRoverHex = -1;
    this.el('planet-modal').classList.remove('hidden');
    this.dispatch({ type: 'VIEW_PLANET', planetId });
    this.update(this.getSnapshot());
  }

  close(): void {
    if (!this.isOpen) return;
    this.planetId = null;
    this.route = [];
    this.el('planet-modal').classList.add('hidden');
    this.dispatch({ type: 'VIEW_PLANET', planetId: null });
  }

  /** One step back: from packing for a trip, a picked hex or a page of the colony to the planet. False if that is where the player is. */
  back(): boolean {
    const rover = this.rover(this.getSnapshot());
    if (!this.isOpen || rover?.vault || rover?.under) return false;
    if (this.pack) this.pack = null;
    else if (this.selected >= 0 || this.placing) this.act('unpick');
    else if (this.colony.page !== 'main') openHolding(this.colony, this.colony.open);
    else return false;
    this.update(this.getSnapshot());
    return true;
  }

  /** Called several times a second while open. */
  update(snap: SimStateSnapshot): void {
    if (!this.planetId) return;
    const planet = snap.activeSystem.planets.find((p) => p.id === this.planetId);
    if (!planet || snap.player.jumpTransit) {
      this.close();
      return;
    }
    this.drive(this.rover(snap));
    snap = this.getSnapshot();
    const view = this.view(snap);
    const op = snap.outposts.find((o) => o.planetId === planet.id);
    if (op && this.colony.open !== op.id) openHolding(this.colony, op.id, this.colony.open === null ? this.colony.page : 'main');
    const key = JSON.stringify([
      colonyKey(snap, this.colony), op?.governor, op?.event?.id, op?.delivery, op?.works, this.picked,
      view, snap.expedition, snap.crew, this.pack, this.letGo, snap.planetInfo?.[planet.id], this.selected, this.route.length, this.confirmRecall, this.confirmDrive, op?.hex, op?.tier,
      op?.stage, op?.buildings, op?.roads, op?.project, op?.monument, op?.port, portsOn(snap, planet.id), this.placing, this.confirmTake, op?.supplied, op?.short, op?.storage, op?.noParts, Math.floor(op?.neglect ?? 0), Math.floor(op?.population ?? 0), Math.floor(op?.morale ?? 0), this.region, this.moving, this.confirmRemove, this.amount.open, this.amount.action, this.amount.amount === null,
      snap.holdings.noRoom, snap.holdings.lost, snap.relayLinks.length, op && op.hex === undefined && snap.player.credits < this.settleCost(snap, op, view, this.selected),
      snap.warehouses[snap.currentSystemId], snap.player.cargo, snap.npcTradePaid, Math.floor(snap.exchangeAllowance / 100),
      this.inRange(snap, planet), Math.floor(snap.player.credits / 50), snap.unlockedResearch.length, snap.events[0]?.id,
      this.el('planet-canvas').clientWidth, this.el('planet-canvas').clientHeight,
    ]);
    if (key === this.lastKey || isPicking(this.el('planet-panel'))) return;
    this.lastKey = key;
    const rover = this.rover(snap);
    const map = rover?.vault ?? rover?.under ?? view;
    const shape = map ? `${map.width}x${map.height}` : '';
    if (map && shape !== this.fitted) {
      this.fit(map.width, map.height);
      this.fitted = shape;
      // Straight to a colony of one's own, at a size to build in.
      if (view && !rover && op?.hex !== undefined) this.goTo(op.hex, view.width, 24);
      else if (view && rover && !rover.vault && !rover.under) this.goTo(rover.hex, view.width, Math.max(18, this.cam.size));
    }
    if (this.placeSoon && view && op && !rover) {
      this.placeSoon = false;
      this.nearestPlace(view, op);
    }
    if (view && rover && !rover.vault && !rover.under && rover.hex !== this.lastRoverHex) {
      if (this.lastRoverHex < 0) this.goTo(rover.hex, view.width, Math.max(20, this.cam.size)); // just landed
      else this.centerOn(rover.hex, view.width);
    }
    this.lastRoverHex = rover?.hex ?? -1;
    this.el('planet-title').textContent = planet.name;
    this.el('planet-sub').textContent = `${planetSize(planet.radius)} planet. ${getWorldNote(snap.planetInfo?.[planet.id]?.world ?? planet.classification)}`;
    const panel = this.el('planet-panel');
    const scroll = panel.scrollTop;
    const folded = [...panel.querySelectorAll<HTMLDetailsElement>('details[data-keep]')].filter((d) => d.open).map((d) => d.dataset.keep);
    const refocus = keepFocus(panel);
    const restoreInputs = keepInputs(panel);
    panel.innerHTML = this.panelHtml(snap, planet, view, op);
    for (const d of panel.querySelectorAll<HTMLDetailsElement>('details[data-keep]')) d.open = folded.includes(d.dataset.keep);
    bindColonyEvents(panel, snap, this.colony, this.dispatch, () => this.update(this.getSnapshot()), () => undefined);
    bindAmountEvents(panel, this.amount, (k) => this.amountChoice(this.getSnapshot(), k), this.dispatch, () => this.update(this.getSnapshot()));
    refocus();
    restoreInputs();
    panel.scrollTop = scroll;
    this.paintProjects();
    this.draw();
  }

  /** Called every frame, before new pictures are drawn. Moves the water, the weather and the night. */
  animate(now: number): void {
    if (!this.isOpen) return;
    if (this.pictures) this.paintProjects();
    const works = this.ground.works;
    // When the quality drops, the last frame must not stay on screen.
    if (works === this.wasLand && ((!works && !this.towns.waiting) || this.rover(this.getSnapshot())?.vault || this.rover(this.getSnapshot())?.under || now - this.drawnAt < (this.art.quality === 'high' ? 28 : 60))) return;
    this.wasLand = works;
    this.drawnAt = now;
    this.draw();
  }

  private el(id: string): HTMLElement {
    return document.getElementById(id)!;
  }

  private view(snap: SimStateSnapshot): SurfaceView | null {
    return snap.surface?.planetId === this.planetId ? snap.surface : null;
  }

  private rover(snap: SimStateSnapshot): Expedition | null {
    return snap.expedition?.planetId === this.planetId && !snap.expedition.flying ? snap.expedition : null;
  }

  private inRange(snap: SimStateSnapshot, pl: PlanetBody): boolean {
    const dx = Math.cos(pl.orbitAngle) * pl.orbitRadius - snap.player.x;
    const dy = Math.sin(pl.orbitAngle) * pl.orbitRadius - snap.player.y;
    return Math.hypot(dx, dy) <= PLANET_RULES.rules.surveyRange;
  }

  /** Sends the next step of the route once the last one has been taken. Anything of interest stops it. */
  private drive(e: Expedition | null): void {
    if (!this.route.length) return;
    if (!e || e.site || e.vault) {
      this.route = [];
      return;
    }
    if (e.under) {
      const u = e.under;
      // Anything that hunts them, or another level, is worth a look first.
      if (u.hex !== this.expected || u.level !== this.walkLevel) {
        // Air that is gone without a step means that something in the dark stopped them.
        if (u.level !== this.walkLevel || u.air !== this.walkAir) this.route = [];
        return;
      }
      if (u.creatures.some((h) => hexDistance(h, u.hex, u.width, false) <= 2)) this.route = [];
      else {
        this.expected = this.route.shift()!;
        this.walkAir = u.air;
        this.dispatch({ type: 'MOVE_CREW', hex: this.expected });
      }
      return;
    }
    if (this.walkAir >= 0) { // they ran out of air on the way, and are back in daylight
      this.route = [];
      return;
    }
    if (e.hex !== this.expected) return;
    this.expected = this.route.shift()!;
    const v = this.view(this.getSnapshot());
    const next = v && ground(v.tiles[this.expected]);
    // It stays where it is for want of power, and the game says so.
    if (next && (isCrewTrip(e) ? crewMoveCost(e, next) : next.cost) > e.power) this.route = [];
    this.dispatch({ type: 'MOVE_ROVER', hex: this.expected });
  }

  /** Sends the crew to a place underground, one step at a time. */
  private walk(u: CaveView, to: number): void {
    const cost = (h: number) => {
      const t = u.tiles[h];
      if (t === '#' || t === '?' || t === 'D' || u.creatures.includes(h)) return Infinity;
      if (h !== to && 'f>EX'.includes(t)) return Infinity; // not something to walk into by the way
      return t === '~' ? CAVE.slowCost : 1;
    };
    const way = findPath(u.width, u.height, u.hex, to, cost, false);
    if (!way?.path.length) return;
    const e = this.rover(this.getSnapshot());
    const first = way.path.shift()!;
    this.route = way.path;
    this.walkLevel = u.level;
    this.walkAir = u.air;
    this.expected = first;
    if (e) this.dispatch({ type: 'MOVE_CREW', hex: first });
  }

  private plan(v: SurfaceView, from: number, to: number) {
    const e = this.rover(this.getSnapshot());
    const cost = isCrewTrip(e) ? (h: number) => crewMoveCost(e, ground(v.tiles[h])) : (h: number) => ground(v.tiles[h]).cost;
    const who = isCrewTrip(e) ? `${v.tiles}${e.items.climbing ?? 0}${crewMoveCost(e, { cost: 9 })}` : v.tiles;
    // Asked for in every drawn frame, so the last answer is kept.
    if (this.planned?.tiles !== who || this.planned.from !== from || this.planned.to !== to) {
      this.planned = { tiles: who, from, to, way: findPath(v.width, v.height, from, to, cost) };
    }
    return this.planned.way;
  }

  /** Whether a drive leaves the rover without the power to come home, with finds that it would lose. */
  private losesHaul(v: SurfaceView, e: Expedition, to: number, cost: number): boolean {
    if (!Object.values(e.haul).some((n) => n! > 0) || (e.items?.camp ?? 0) > 0) return false; // a camp keeps them safe
    if (cost > e.power) return true;
    if (to === e.landing || e.camps?.includes(to)) return false;
    const back = (from: number) => this.plan(v, from, e.landing)?.cost ?? 0;
    return cost + back(to) > e.power && back(e.hex) <= e.power; // once it can't get home, there is nothing more to ask
  }

  private act(what: string): void {
    const snap = this.getSnapshot();
    const id = this.planetId!;
    const e = this.rover(snap);
    const v = this.view(snap);
    const [act, a, b] = what.split(':');
    if (act !== 'recall') this.confirmRecall = false;
    const asked = act === this.confirmDrive;
    this.confirmDrive = '';
    if (act !== 'remove') this.confirmRemove = -1;
    if (act !== 'take-down') this.confirmTake = false;
    if (act !== 'letgo') this.letGo = -1;
    if (this.packing(act, a)) {
      this.update(this.getSnapshot());
      return;
    }
    const op = snap.outposts.find((o) => o.planetId === id);
    if (this.colony.page !== 'main') openHolding(this.colony, this.colony.open);
    switch (act) {
      case 'unpick':
        this.selected = this.moving = -1;
        this.placing = null;
        this.el('planet-panel').scrollTop = 0;
        break;
      case 'pick':
        this.picked = this.picked === a ? null : a;
        this.update(this.getSnapshot());
        this.el('planet-panel').querySelector('.co-open')?.scrollIntoView({ block: 'nearest' });
        break;
      case 'deploy':
        this.dispatch({ type: 'DEPLOY_OUTPOST', planetId: id });
        break;
      case 'approach':
        this.dispatch(orbitPlanet(snap, id));
        break;
      case 'scan':
        this.dispatch({ type: 'SURVEY_PLANET', planetId: id });
        break;
      case 'pass':
        this.dispatch({ type: 'SURVEY_PLANET', planetId: id, focus: a as (typeof FOCUS)[number]['id'], sector: Number(b) });
        break;
      case 'region':
        this.region = Number(a);
        if (v) this.cam = { size: Math.max(16, this.cam.size), ...this.middle(v, this.region) };
        break;
      case 'town':
        if (v && op?.hex !== undefined) this.goTo(op.hex, v.width, Math.max(24, this.cam.size));
        this.selected = this.moving = -1;
        this.el('planet-panel').scrollTop = 0;
        break;
      case 'map':
        if (v) this.fit(v.width, v.height);
        break;
      case 'build':
        if (op) this.dispatch(a === 'road' ? { type: 'BUILD_ROAD', outpostId: op.id, hex: this.selected } : { type: 'PLACE_BUILDING', outpostId: op.id, kind: a, hex: this.selected });
        this.picked = null;
        this.el('planet-panel').scrollTop = 0; // the list of buildings gives way to what was built
        break;
      case 'upgrade':
        if (op) this.dispatch({ type: 'UPGRADE_BUILDING', outpostId: op.id, hex: this.target(v, op) });
        break;
      case 'move':
        this.moving = this.selected;
        break;
      case 'stay':
        this.moving = -1;
        break;
      case 'here':
        if (op) this.dispatch({ type: 'MOVE_BUILDING', outpostId: op.id, hex: this.moving, to: this.selected });
        this.moving = -1;
        break;
      case 'remove':
        if (op) {
          const hex = this.target(v, op);
          const sure = this.confirmRemove === hex;
          if (sure) this.dispatch({ type: 'REMOVE_BUILDING', outpostId: op.id, hex });
          this.confirmRemove = sure ? -1 : hex;
        }
        break;
      case 'plan':
        this.placing = a ?? null;
        this.selected = this.moving = -1;
        if (v && a && op) this.nearestPlace(v, op);
        break;
      case 'begin':
        if (op && this.placing === PORT.id) this.dispatch({ type: 'PLACE_BUILDING', outpostId: op.id, kind: PORT.id, hex: this.selected });
        else if (op && this.placing && MONUMENTS_BY_ID[this.placing]) this.dispatch({ type: 'BUILD_MONUMENT', outpostId: op.id, kind: this.placing, hex: this.selected });
        else if (op && this.placing) this.dispatch({ type: 'START_PROJECT', outpostId: op.id, kind: this.placing, hex: this.selected });
        this.placing = null;
        if (v) this.showProject(v, this.selected);
        break;
      case 'project':
        if (v && op?.project) {
          this.selected = op.project.hex;
          this.showProject(v, op.project.hex);
          this.el('planet-panel').scrollTop = 0;
        }
        break;
      case 'port':
        if (v && op?.port) {
          this.selected = op.port.hex;
          this.showProject(v, op.port.hex);
          this.el('planet-panel').scrollTop = 0;
        }
        break;
      case 'access':
        if (op?.hex !== undefined) this.dispatch({ type: 'SET_RELAY_ACCESS', structureId: portId(id, op.hex), accessMode: a as AccessMode, tollCredits: 0 });
        break;
      case 'give-all':
        this.dispatch({ type: 'GIVE_TO_PROJECT', planetId: id, hex: Number(a) });
        break;
      case 'take-down':
        if (op && this.confirmTake) this.dispatch(a === 'monument' ? { type: 'REMOVE_MONUMENT', outpostId: op.id } : { type: 'CANCEL_PROJECT', outpostId: op.id });
        this.confirmTake = !this.confirmTake;
        break;
      case 'land':
        this.dispatch({ type: 'START_EXPEDITION', planetId: id, hex: this.selected });
        break;
      case 'spot':
      case 'landing': {
        const hex = v ? this.bestSpot(v, act === 'landing') : -1;
        if (!v || hex < 0) break;
        this.selected = hex;
        if (v.regionOf) this.region = v.regionOf.charCodeAt(hex) - 97;
        this.goTo(hex, v.width, Math.max(20, this.cam.size));
        this.el('planet-panel').scrollTop = 0;
        break;
      }
      case 'found':
        this.dispatch({ type: 'FOUND_SETTLEMENT', outpostId: a, hex: this.selected });
        break;
      case 'drive':
      case 'home': {
        const to = act === 'home' ? e?.landing : this.selected;
        const plan = v && e && to !== undefined ? this.plan(v, e.hex, to) : null;
        if (!v || !plan || !e) break;
        if (!asked && this.losesHaul(v, e, to!, plan.cost)) {
          this.confirmDrive = act;
          break;
        }
        this.route = [...plan.path];
        this.walkAir = -1;
        this.expected = e.hex;
        this.selected = -1;
        this.drive(e);
        break;
      }
      case 'stop':
        this.route = [];
        break;
      case 'use':
        this.dispatch({ type: 'USE_ITEM', item: a });
        break;
      case 'lander':
        this.dispatch({ type: 'MOVE_LANDER' });
        break;
      case 'alone':
        this.route = [];
        this.selected = -1;
        this.dispatch({ type: 'CREW_ALONE', on: a === 'on' });
        break;
      case 'cave':
        this.dispatch({ type: 'MOVE_CREW', hex: Number(a) });
        break;
      case 'wayup':
        if (e?.under) this.walk(e.under, e.under.tiles.indexOf('E'));
        break;
      case 'site':
        this.dispatch({ type: 'RESOLVE_SITE', choice: Number(a) });
        break;
      case 'vault':
        this.dispatch({ type: 'VAULT_ACTION', action: a as 'move' | 'power' | 'wait' | 'leave', hex: b === undefined ? undefined : Number(b) });
        break;
      case 'end':
        this.dispatch({ type: 'END_EXPEDITION' });
        break;
      case 'recall':
        if (this.confirmRecall) this.dispatch({ type: 'END_EXPEDITION' });
        this.confirmRecall = !this.confirmRecall;
    }
    this.update(this.getSnapshot());
  }

  /** Everything on the card for packing. Tells whether it was one of its buttons. */
  private packing(act: string, a: string): boolean {
    const snap = this.getSnapshot();
    const { crew } = snap;
    if (!crew) return false;
    const d = this.pack;
    switch (act) {
      case 'pack': {
        const v = this.view(snap);
        const goal = crew.last && !(crew.last.goal === 'under' && v?.noWays) ? crew.last.goal : CREW_GOALS[0].id;
        this.pack = { hex: this.selected, crew: pickCrew(crew), goal, items: packFor(crew, goal) };
        this.el('planet-panel').scrollTop = 0;
        return true;
      }
      case 'hire':
        this.dispatch({ type: 'HIRE_CREW', crewId: Number(a) });
        // Whoever was just hired goes along.
        if (d && d.crew.length < 3 && !d.crew.includes(Number(a))) d.crew.push(Number(a));
        return true;
      case 'letgo':
        if (this.letGo === Number(a)) {
          this.dispatch({ type: 'DISMISS_CREW', crewId: Number(a) });
          if (d) d.crew = d.crew.filter((id) => id !== Number(a));
        }
        this.letGo = this.letGo === Number(a) ? -1 : Number(a);
        return true;
    }
    if (!d) return false;
    const most = (id: string) => mostOf(crew, id);
    switch (act) {
      case 'unpack':
        this.pack = null;
        return true;
      case 'who': {
        const id = Number(a);
        if (d.crew.includes(id)) d.crew = d.crew.filter((x) => x !== id);
        else d.crew = [...d.crew.slice(d.crew.length >= 3 ? 1 : 0), id];
        return true;
      }
      case 'goal':
        d.goal = a;
        d.items = packFor(crew, a);
        return true;
      case 'less':
        d.items = { ...d.items, [a]: Math.max(0, (d.items[a] ?? 0) - 1) };
        return true;
      case 'more':
        d.items = { ...d.items, [a]: Math.min(most(a), (d.items[a] ?? 0) + 1) };
        return true;
      case 'packforme':
        d.items = packFor(crew, d.goal);
        return true;
      case 'again': {
        const { last } = crew;
        if (!last) return true;
        const ids = last.crew.filter((id) => crew.members.some((m) => m.id === id && !m.restMin && !m.out));
        this.pack = { hex: d.hex, crew: ids, goal: last.goal, items: Object.fromEntries(Object.entries(last.items).map(([id, n]) => [id, Math.min(most(id), n)])) };
        return true;
      }
      case 'crewland':
        this.dispatch({ type: 'START_EXPEDITION', planetId: this.planetId!, hex: d.hex, crew: d.crew, items: d.items, goal: d.goal });
        this.selected = -1;
        this.el('planet-panel').scrollTop = 0;
        return true;
    }
    return false;
  }

  private tap(hex: number): void {
    const snap = this.getSnapshot();
    const e = this.rover(snap);
    const v = this.view(snap);
    if (e?.alone) return; // they know where to go
    if (e?.vault) {
      if (!hexNeighbors(e.vault.hex, e.vault.width, e.vault.height, false).includes(hex)) return;
      const powered = e.vault.tiles[hex] === 'D' || e.vault.guards.some((g) => g.hex === hex && !g.disabled);
      this.act(`vault:${powered ? 'power' : 'move'}:${hex}`);
      return;
    }
    if (e?.under) {
      if (e.site || hex === e.under.hex) return;
      if (hexNeighbors(e.under.hex, e.under.width, e.under.height, false).includes(hex)) {
        this.route = [];
        if (e.under.tiles[hex] !== '#') this.act(`cave:${hex}`);
      } else this.walk(e.under, hex);
      return;
    }
    if (!v) return;
    if (this.pack) this.pack = { ...this.pack, hex };
    // A second tap on the same hex drives there.
    if (e && !e.site && hex === this.selected && hex !== e.hex && !this.route.length) {
      this.act('drive');
      return;
    }
    this.selected = hex;
    this.confirmDrive = '';
    this.picked = null;
    if (this.colony.page !== 'main') openHolding(this.colony, this.colony.open);
    this.confirmRemove = -1;
    this.confirmTake = false;
    if (v.regionOf) this.region = v.regionOf.charCodeAt(hex) - 97;
    this.update(snap);
    // On a phone the card for what was tapped would often be out of sight.
    const panel = this.el('planet-panel');
    const card = panel.querySelector('.vw-planet-chosen')?.getBoundingClientRect();
    const seen = panel.getBoundingClientRect();
    if (card && (card.top < seen.top || card.bottom > seen.bottom)) panel.scrollTop += card.top - seen.top - 12;
  }

  // ---- Side panel

  private panelHtml(snap: SimStateSnapshot, planet: PlanetBody, v: SurfaceView | null, op?: OutpostState): string {
    const e = this.rover(snap);
    // Only what happened on this planet. Everything else has its own place.
    const named = new RegExp(`${planet.name.replace(/[^\w ]/g, '.')}(?!\\w)`);
    const news = snap.events
      .slice(0, 6)
      .filter((x) => named.test(x.message))
      .slice(0, 1)
      .map((x) => `<div class="vw-planet-news sev-${x.severity}">${escapeHtml(x.message)}</div>`)
      .join('');
    if (!v) return '<p class="vw-muted-note">Contacting the survey array…</p>';
    if (e?.vault) return this.vaultHtml(e, e.vault) + news;
    if (e) this.pack = null;
    if (isCrewTrip(e) && e.alone) return aloneHtml(e) + news;
    if (isCrewTrip(e)) {
      const others = this.hexHtml(snap, v, op, e);
      if (e.site) return crewSiteHtml(v, e) + (e.under ? caveHtml(e, e.under, false) : tripHtml(v, e, this.plan(v, e.hex, e.landing)?.cost ?? 0, false, false));
      if (e.under) return caveHtml(e, e.under, this.route.length > 0) + news;
      const trip = tripHtml(v, e, this.plan(v, e.hex, e.landing)?.cost ?? 0, this.route.length > 0, this.confirmRecall, this.confirmDrive === 'home');
      return (this.selected >= 0 ? others + trip : trip + others) + news;
    }
    if (this.pack && snap.crew) {
      const t = ground(v.tiles[this.pack.hex]);
      const flat = 'rough' in t ? t.rough === 'L' : v.tiles[this.pack.hex] === 'L';
      return (flat ? '' : '<p class="vw-muted-note text-amber">Too rough to land there. Tap flatter ground.</p>') + packHtml(snap, snap.crew, v, this.pack, this.letGo, news);
    }
    const founds = op && op.hex === undefined;
    if (e) return this.roverHtml(v, e) + (founds && !this.whyNoColony(snap, op) ? '<p class="vw-muted-note">Once the rover is back, choose a spot for your colony on ground it has seen.</p>' : '') + this.hexHtml(snap, v, op, e) + news;
    const chosen = this.hexHtml(snap, v, op, null);
    const info = snap.planetInfo?.[planet.id];
    const facts = foldHtml('ui_planet', 'About this planet', info ? `${escapeHtml(info.world)}, ${(info.gravity / 100).toFixed(2)} g, ${info.temperature} °C` : '', 'facts', describePlanet(snap, planet.id));
    const kept = info?.kept && op?.hex === undefined ? lockedHtml('The free land here', 'Kept for pilots without a colony') : '';
    const rest = `<div class="vw-rows">${kept}${this.surveyHtml(snap, planet, v)}${facts}${this.tradeHtml(snap, planet)}${LEGEND}</div>${this.trustHtml(snap, planet)}`;
    if (op?.hex !== undefined) {
      if (!op.works) return `${chosen}<p class="vw-muted-note">This server does not know buildings yet. They arrive when it is updated.</p>${rest}`;
      // One thing at a time: the hex that was tapped, a page of the colony, or how it is doing.
      if (chosen) return chosen;
      if (this.colony.page !== 'main') return colonyPageHtml(snap, op, this.colony, 'planet', this.projectCard(snap, v, op), this.portCard(snap, v, op));
      return `${colonyTopHtml(snap, op)}<p class="co-note">Tap free ground to build, or a building to change it.</p>${colonyRowsHtml(snap, op, 'planet')}${news}${rest}
        <div class="vw-btn-row">${btn('town', 'Go to the Hub')}${btn('map', 'Whole planet')}</div>`;
    }
    return (chosen ? chosen + this.stepHtml(snap, planet, v, op) : this.stepHtml(snap, planet, v, op)) + news + rest;
  }

  /** The one thing to do next on a planet without a colony. */
  private stepHtml(snap: SimStateSnapshot, planet: PlanetBody, v: SurfaceView, op?: OutpostState): string {
    const best = this.bestSpot(v, false);
    const step = planetStep({
      far: !snap.unlockedResearch.includes('survey_probes') && !this.inRange(snap, planet),
      scanned: v.known[0] !== '0',
      explored: [...v.known].some((_, hex) => bitsAt(v, hex) & EXPLORED),
      away: snap.expedition ? (isCrewTrip(snap.expedition) ? 'crew' : 'rover') : false,
      outpost: Boolean(op),
      noColony: this.whyNoColony(snap, op),
      spot: best >= 0,
      fits: this.selected >= 0 && !this.whyNotHere(v, this.selected),
      best: best === this.selected,
      ruins: ownRuin(v, best),
      landing: this.bestSpot(v, true) >= 0,
      outpostTech: snap.unlockedResearch.includes('outpost_automation'),
      deployCost: getOutpostDeployCost(snap.activeSystem.star.security),
      credits: snap.player.credits,
    });
    // With ground picked, what can be done there is the one thing to do.
    const kind = this.selected >= 0 ? 'ghost' : 'primary';
    const button = step.act ? `<button type="button" class="vw-btn vw-btn-${kind} vw-btn-big" data-pl="${step.act}" ${step.why ? 'disabled' : ''}>${escapeHtml(step.label!)}</button>` : '';
    return `<div data-testid="next-step">${calloutHtml(escapeHtml(step.title), escapeHtml(step.text) + (step.why ? ` <span class="text-amber">${escapeHtml(step.why)}</span>` : ''), button)}</div>`;
  }

  /** Winning back a colony on this planet that left its owner. */
  private trustHtml(snap: SimStateSnapshot, planet: PlanetBody): string {
    return (snap.holdings.lost ?? []).filter((l) => l.planetId === planet.id && l.name && l.job).map((l) => {
      if (l.blocked) return `<div class="vw-card" data-testid="trust"><div class="vw-card-title">Win back ${escapeHtml(l.name!)}</div><div class="vw-mono-dim">It can't come back while you have another colony on this planet. Trust ${l.trust ?? 0} of 100, ${l.daysLeft === 1 ? '1 day' : `${l.daysLeft} days`} left.</div></div>`;
      const job = l.job!;
      const row = (id: ResourceId, what: string) => {
        const { button, chooser } = this.amountParts(snap, `help:${id}:${l.id}`, 'Give');
        const hold = snap.player.cargo[id] ?? 0;
        return `<div class="vw-build-row"><div><strong>${escapeHtml(RESOURCES[id].name)}</strong><div class="vw-mono-dim">${what}, ${hold ? `${hold} in your hold` : 'none in your hold'}</div></div>${button}</div>${chooser}`;
      };
      const open = job.done < job.need;
      const asked = open ? job.resourceId : undefined;
      const left = l.wantsLeft ?? 0;
      const wants = Object.entries(l.wants ?? {}).filter(([id]) => id !== asked && left > 0.01) as [ResourceId, number][];
      return `<div class="vw-card" data-testid="trust"><div class="vw-card-title">Win back ${escapeHtml(l.name!)}</div>
        <div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${l.trust ?? 0}%"></div></div>
        <div class="vw-mono-dim">Trust ${l.trust ?? 0} of 100. At 100 it is yours again. ${l.daysLeft === 1 ? '1 day' : `${l.daysLeft} days`} left. Nothing you give is paid for.</div>
        <div class="vw-mono-dim">${open ? `Job, for ${CARE.trust.job} trust: ${escapeHtml(jobText(l))}. ${job.hoursLeft} h left.` : `Job done. The next one comes in ${job.hoursLeft} h.`}</div>
        ${asked ? row(asked, `${job.need - job.done} to go`) : ''}
        <div class="vw-mono-dim">${left > 0.01 ? `Supplies earn up to ${CARE.trust.supplies} trust a day, ${left < 0.1 ? 'less than 0.1' : Number(left.toFixed(1))} more today.` : 'It has all the supplies it can use today.'}</div>
        ${wants.map(([id, each]) => row(id, `${Math.ceil(left / each - 1e-9)} would earn all of that`)).join('')}</div>`;
    }).join('');
  }

  /** What each NPC colony on this planet buys and sells. */
  private tradeHtml(snap: SimStateSnapshot, planet: PlanetBody): string {
    return (snap.planetInfo?.[planet.id]?.towns ?? []).filter((t) => t.name).map((t) => this.townTradeHtml(snap, t)).join('');
  }

  private townTradeHtml(snap: SimStateSnapshot, town: Town): string {
    const paid = snap.npcTradePaid ?? 0;
    const left = Math.max(0, Math.min(NPC_TRADE.creditsPerDay - paid, snap.exchangeAllowance));
    const { cargo } = snap.player;
    const next = TOWN.stages[town.stage + 1];
    const rows = [...TOWN.needs, ...(town.sells ? [{ id: PART, stage: Infinity }] : [])].map((n) => {
      const res = RESOURCES[n.id as ResourceId];
      const hold = cargo[res.id] ?? 0;
      const wanted = n.stage <= town.stage;
      const one = priceColonySale(res.basePrice, 1, paid, Infinity).total;
      const sale = priceColonySale(res.basePrice, hold, paid, snap.exchangeAllowance);
      const cost = colonySells(res.basePrice);
      const days = town.stock?.[res.id] ?? 0;
      const text = [wanted ? `pays ${one || 'no more'}${one ? ' cr' : ' today'}` : n.stage < Infinity && 'not wanted yet', wanted && sale.sold > 1 && `${sale.sold} for ${sale.total.toLocaleString()} cr`, town.sells && `sells at ${cost} cr`, wanted && n.stage < Infinity && (days ? `has enough for ${days < 1 ? 'less than a day' : `${Math.floor(days)} ${days < 2 ? 'day' : 'days'}`}` : 'needs some to grow')].filter(Boolean).join(', ');
      const { button, chooser } = this.amountParts(snap, `trade:${res.id}:${town.hex}`, wanted && sale.sold ? (town.sells ? 'Trade' : 'Sell') : 'Buy');
      return `<div class="vw-build-row"><div><strong>${escapeHtml(res.name)}</strong><div class="vw-mono-dim">${text}</div></div>${button}</div>${chooser}`;
    }).join('');
    const works = town.works && `<div class="vw-mono-dim" data-testid="works">${escapeHtml(Object.keys(town.works.left ?? {}).length
      ? `This week they are building ${town.works.name}, and pay ${Math.round((NPC_WORKS.pays - 1) * 100)}% over the usual value for goods.${next ? ` Once they have it all, that counts as ${NPC_WORKS.supplied} supplied days.` : ''} ${town.works.daysLeft} ${town.works.daysLeft === 1 ? 'day' : 'days'} left.`
      : `They have all they need for ${town.works.name}. They ask for something else in ${town.works.daysLeft} ${town.works.daysLeft === 1 ? 'day' : 'days'}.`)}</div>
      ${Object.entries(town.works.left ?? {}).map(([id, need]) => {
        const res = RESOURCES[id as ResourceId];
        if (!res) return '';
        const { button, chooser } = this.amountParts(snap, `trade:${id}:${town.hex}`, 'Deliver');
        return `<div class="vw-build-row"><div><strong>${escapeHtml(res.name)}</strong><div class="vw-mono-dim">wants ${need!.toLocaleString()}, pays ${Math.floor(res.basePrice * NPC_WORKS.pays)} cr each. You carry ${(cargo[res.id] ?? 0).toLocaleString()}</div></div>${button}</div>${chooser}`;
      }).join('')}`;
    return foldHtml('ui_market', `Trade with ${escapeHtml(town.name!)}`, `They pay up to ${Math.floor(left).toLocaleString()} cr more today`, `trade${town.hex}`, `
      <div class="vw-mono-dim">Colonies like this will pay you ${Math.floor(left).toLocaleString()} cr more today. The more you sell, the less they pay.</div>
      <div class="vw-mono-dim">${escapeHtml(growthText(town))}</div>${rows}${works ?? ''}
      ${(town.founders ?? []).map((f) => `<div class="vw-mono-dim">${escapeHtml(`Founders of the ${TOWN.stages[f.stage].name}: ${f.names.join(', ')}`)}</div>`).join('')}`);
  }

  private surveyHtml(snap: SimStateSnapshot, planet: PlanetBody, v: SurfaceView): string {
    if (v.known[0] === '0') return ''; // the first scan is the next step above
    const far = !snap.unlockedResearch.includes('survey_probes') && !this.inRange(snap, planet);
    const size = PLANET_RULES.rules.sizes.find((s) => s.width === v.width && s.height === v.height);
    const most = v.regions?.length ? FOCUS.length * v.regions.length : Infinity; // a small planet has only so much to scan
    const left = Math.min(most, (size?.passes ?? 3) + researchBonus(snap.unlockedResearch, 'scanPasses')) - v.passes.length;
    const daysLeft = (v.epoch + 1) * PLANET_RULES.rules.siteDays - Date.now() / 86_400_000;
    const when = daysLeft >= 2 ? `${Math.floor(daysLeft)} days` : `${Math.max(1, Math.ceil(daysLeft * 24))} hours`;
    const passes = (f: (typeof FOCUS)[number], names: string[], first: number) =>
      names.map((s, i) => {
        const done = v.passes.includes(`${f.id}:${first + i}`);
        return btn(`pass:${f.id}:${first + i}`, done ? `${s} ✓` : s, 'ghost', done || left <= 0 || far);
      }).join('');
    const regions = v.regions ?? [];
    const here = regions[this.region];
    const kind = PLANET_RULES.regions.find((r) => r.id === here?.kind);
    const rows = regions.length
      ? `${regions.length > 1 ? `<div class="vw-btn-row">${regions.map((r, i) => btn(`region:${i}`, r.name, i === this.region ? 'accent' : 'ghost')).join('')}</div>
        <div class="vw-mono-dim">${escapeHtml(`${here?.name ?? ''}. ${kind?.text ?? ''}`)}</div>` : ''}
        ${FOCUS.map((f) => `<div class="vw-planet-pass vw-pass-line"><div><strong>${f.label}</strong><div class="vw-mono-dim">${f.hint}</div></div>${passes(f, ['Scan'], this.region)}</div>`).join('')}`
      : FOCUS.map((f) => `<div class="vw-planet-pass"><div><strong>${f.label}</strong><div class="vw-mono-dim">${f.hint}</div></div><div class="vw-btn-row">${passes(f, SECTORS, 0)}</div></div>`).join('');
    return foldHtml('ui_scan', 'Close scans', far ? 'Too far away' : left > 0 ? `${left} left, they find ore and places to visit` : `None left, more in ${when}`, 'scans', `
      ${far ? `<p class="co-note text-amber">Your scanners only reach planets close to your ship. ${RESEARCH_TREE.survey_probes.name} research lets you scan from anywhere in the system.</p>${btn('approach', 'Fly closer', 'accent')}` : ''}
      <p class="co-note">Each also gives ${PLANET_RULES.rules.surveyData} Survey Data. Sites move and scans refill in ${when}.</p>${rows}`);
  }

  /** What can be done with a supply here: `trade` it with the NPC colony, or `supply` one's own. */
  private amountChoice(snap: SimStateSnapshot, key: string): AmountChoice | null {
    const planetId = this.planetId;
    const [kind, id] = key.split(':');
    const resourceId = id as ResourceId;
    const res = RESOURCES[resourceId];
    const hold = snap.player.cargo[resourceId] ?? 0;
    if (!planetId) return null;
    if (kind === 'supply') {
      const op = snap.outposts.find((o) => o.planetId === planetId);
      if (!op) return null;
      return supplyChoice(snap, op, resourceId);
    }
    if (kind === 'give') {
      const site = this.view(snap)?.settlements.find((s) => s.hex === Number(key.split(':')[2]));
      const p = site?.project;
      if (!p || p.done || site.name) return null;
      const command = { type: 'GIVE_TO_PROJECT' as const, planetId, hex: site.hex };
      if (id === 'credits') {
        const most = Math.min(PROJECT_RULES.credits - (p.credits ?? 0), Math.floor(snap.player.credits));
        return most > 0 ? { name: 'credits', actions: [{ id: 'give', name: 'Pay', most, start: most, commands: (credits) => [{ ...command, credits }] }] } : null;
      }
      const most = Math.min((PROJECTS_BY_ID[p.kind]?.goods[resourceId] ?? 0) - (p.given?.[resourceId] ?? 0), hold + (snap.warehouses[snap.currentSystemId]?.[resourceId] ?? 0));
      return most > 0 ? { name: res.name, actions: [{ id: 'give', name: 'Give', most, start: most, note: 'Your hold gives first, then your warehouse here.', commands: (units) => [{ ...command, resourceId, units }] }] } : null;
    }
    if (kind === 'help') {
      const lost = snap.holdings.lost?.find((l) => l.id === key.split(':')[2]);
      if (!lost?.job || lost.blocked) return null;
      const job = lost.job.resourceId === resourceId ? lost.job.need - lost.job.done : 0;
      const each = lost.wants?.[resourceId] ?? 0;
      const most = Math.min(hold, job + (each ? Math.ceil((lost.wantsLeft ?? 0) / each - 1e-9) : 0));
      if (most <= 0) return null;
      return { name: res.name, actions: [{ id: 'help', name: 'Give', most, start: Math.min(most, job || most), commands: (units) => [{ type: 'HELP_COLONY', colonyId: lost.id, resourceId, units }] }] };
    }
    const town = snap.planetInfo?.[planetId]?.towns?.find((t) => t.name && t.hex === Number(key.split(':')[2]));
    if (!town) return null;
    const build = town.works?.left?.[resourceId];
    if (build) {
      const each = res.basePrice * NPC_WORKS.pays;
      const most = Math.min(hold, build, Math.floor(Math.max(0, Math.min(NPC_TRADE.creditsPerDay - (snap.npcTradePaid ?? 0), snap.exchangeAllowance)) / each));
      return most > 0 ? { name: res.name, actions: [{ id: 'sell', name: 'Deliver', most, start: most, worth: (n) => `for ${Math.floor(n * each).toLocaleString()} cr`, commands: (units) => [{ type: 'SELL_TO_COLONY', planetId, hex: town.hex, resourceId, units }] }] } : null;
    }
    const actions: AmountAction[] = [];
    const price = (n: number) => priceColonySale(res.basePrice, n, snap.npcTradePaid ?? 0, snap.exchangeAllowance);
    const most = price(hold).sold;
    if (most > 0 && TOWN.needs.some((n) => n.id === id && n.stage <= town.stage)) {
      actions.push({ id: 'sell', name: 'Sell', most, start: most, worth: (n) => `for ${price(n).total.toLocaleString()} cr`, commands: (units) => [{ type: 'SELL_TO_COLONY', planetId, hex: town.hex, resourceId, units }] });
    }
    if (town.sells) {
      const cost = colonySells(res.basePrice);
      const fits = holdFits(snap, resourceId);
      const can = Math.min(fits, Math.floor(snap.player.credits / cost));
      actions.push({
        id: 'buy', name: 'Buy', most: can, start: 1, worth: (n) => `for ${(cost * n).toLocaleString()} cr`,
        note: can > 0 ? '' : fits === 0 ? 'Your hold is full.' : 'You need more credits.',
        commands: (units) => [{ type: 'BUY_FROM_COLONY', planetId, hex: town.hex, resourceId, units }],
      });
    }
    return { name: res.name, actions };
  }

  /** A button that opens the choice of an amount, and the choice itself for below the row. Both empty if there is nothing to do. */
  private amountParts(snap: SimStateSnapshot, key: string, label: string): { button: string; chooser: string } {
    const choice = this.amountChoice(snap, key);
    if (!choice?.actions.length) return { button: '', chooser: '' };
    const open = this.amount.open === key;
    return {
      button: `<button type="button" class="vw-btn vw-btn-xs vw-btn-${open ? 'ghost' : 'accent'}" ${amountOpener(key, this.amount)}>${open ? 'Close' : label}</button>`,
      chooser: amountChooserHtml(key, choice, this.amount),
    };
  }

  /** Where what is being placed could stand. */
  private places(op: OutpostState, v: SurfaceView): Set<number> {
    return this.placing === PORT.id ? portSpots(op, v) : MONUMENTS_BY_ID[this.placing!] ? monumentSpots(op, v) : projectSpots(op, v);
  }

  /** Shows the place nearest to the Hub for what is being placed. */
  private nearestPlace(v: SurfaceView, op: OutpostState): void {
    if (op.hex === undefined) return;
    this.selected = [...this.places(op, v)].sort((x, y) => hexDistance(op.hex!, x, v.width) - hexDistance(op.hex!, y, v.width))[0] ?? op.hex;
    this.goTo(this.selected, v.width, Math.min(18, Math.max(14, this.cam.size)));
    this.el('planet-panel').scrollTop = 0;
  }

  /** Looks a little above the middle of a grand project, as most are tall. */
  private showProject(v: SurfaceView, hex: number): void {
    this.goTo(hex, v.width, Math.min(26, Math.max(20, this.cam.size)));
    this.cam.y -= 1.5;
  }

  /** Whose grand project stands on a hex. */
  private projectAt(v: SurfaceView, hex: number): SurfaceSettlement | undefined {
    return v.settlements.find((s) => s.project && projectHexes(s.project.hex, v.width, v.height).includes(hex));
  }

  /** Whose spaceport stands on a hex. */
  private portAt(v: SurfaceView, hex: number): SurfaceSettlement | undefined {
    return v.settlements.find((s) => s.port && portHexes(s.port.hex, v.width, v.height).includes(hex));
  }

  /** The hex of what the buttons change: the middle of a spaceport for any of its hexes. */
  private target(v: SurfaceView | null, op: OutpostState): number {
    return op.port && v && this.portAt(v, this.selected)?.mine ? op.port.hex : this.selected;
  }

  /** What the owner can do with a spaceport, or what others find there. */
  private portHtml(snap: SimStateSnapshot, op: OutpostState | undefined, level: number): string {
    const top = (text: string) => `<div class="vw-project-head">${modelPicture(PORT.id, level)}<div>${text}</div></div>`;
    const mono = (text: string, tone = '') => `<div class="vw-mono-dim ${tone}">${text}</div>`;
    if (!op?.port) return top(`${mono(escapeHtml(PORT.text))}${mono('You can land here: tap the planet in space, then Land.')}`);
    const costMult = researchEffect(snap.unlockedResearch, 'buildCost');
    const up = level < MAX_LEVEL ? getBuildingCost(PORT, level + 1, op.buildPercent, costMult) : null;
    const spare = op.works!.powerMade - op.works!.powerUsed;
    const lack = up ? (spare + PORT.power[level] - PORT.power[level - 1] < 0 ? 'Not enough power for the next level. Build a Generator.' : lacks(snap, op, up.credits, up.goods)) : '';
    const shared = snap.multiplayer && portsOn(snap, op.planetId).find((s) => s.id === portId(op.planetId, op.hex!));
    const mode = (m: AccessMode, label: string) => `<button type="button" class="vw-choice ${shared && shared.accessMode === m ? 'active' : ''}" data-pl="access:${m}" aria-pressed="${Boolean(shared) && shared!.accessMode === m}"><span><strong>${label}</strong></span></button>`;
    const sure = this.confirmRemove === op.port.hex;
    return `${top(`${mono(`${visitorsText(op)}.`, visitors(op) ? 'text-success' : 'text-amber')}${mono(portDoes(level))}`)}
      ${up ? `<h3 class="vw-sub-head">Level ${level + 1}</h3><p class="co-note">${portDoes(level + 1)} More ships can stand there at once.</p>${lack ? `<p class="co-note text-amber">${escapeHtml(lack)}</p>` : ''}
        <button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-pl="upgrade" ${lack ? 'disabled' : ''}>Upgrade, ${price(up.credits, up.goods)}</button>` : '<p class="co-note">It has the highest level.</p>'}
      ${shared ? `<h3 class="vw-sub-head">Who may land here?</h3><div class="vw-choices is-three">${mode('PUBLIC', 'Everyone')}${snap.multiplayer?.friends ? mode('FRIENDS', 'Friends') : ''}${mode('PRIVATE', 'Only you')}</div><p class="co-note">You set its market tax on the Trade page while you are landed.</p>` : ''}
      <div class="vw-btn-row">${btn('remove', sure ? 'Really take it down?' : `Take it down, +${getRefund(PORT, level, op.buildPercent, costMult).toLocaleString()} cr`, sure ? 'danger' : 'ghost')}</div>`;
  }

  /** The page of a colony about its spaceport, or to build one. */
  private portCard(snap: SimStateSnapshot, v: SurfaceView, op: OutpostState): string {
    if (!op.works) return '';
    if (op.port) return `<div data-testid="port-card"><div class="vw-project-head">${modelPicture(PORT.id, op.port.level)}<div><strong>Level ${op.port.level}</strong><div class="vw-mono-dim ${visitors(op) ? 'text-success' : 'text-amber'}">${visitorsText(op)}.</div><div class="vw-mono-dim">${portDoes(op.port.level)}</div></div></div>${big('port', 'Show it and change it')}</div>`;
    const cost = getBuildingCost(PORT, 1, op.buildPercent, researchEffect(snap.unlockedResearch, 'buildCost'));
    const spare = op.works.powerMade - op.works.powerUsed;
    const why = (op.stage ?? 0) < PORTS.stage ? `Only a ${TOWN.stages[PORTS.stage].name} or a larger colony can have one.`
      : spare + PORT.power[0] < 0 ? `It uses ${-PORT.power[0]} power, and you have ${Math.max(0, spare)} to spare. Build a Generator first.`
      : !portSpots(op, v).size ? `There is no room for one. It needs a hex and all six around it, up to ${PORTS.past} hexes outside your border. Move or remove a building to make room.`
      : lacks(snap, op, cost.credits, cost.goods);
    return `<div data-testid="port-card"><div class="vw-project-head">${modelPicture(PORT.id)}<div><div class="vw-mono-dim">${escapeHtml(PORT.text)}</div><div class="vw-mono-dim">${portDoes(1)}</div><div class="vw-mono-dim">It takes seven hexes, but none of your building places.</div></div></div>
      <p class="co-note">It costs ${price(cost.credits, cost.goods)}.</p>${why ? `<p class="co-note text-amber">${escapeHtml(why)}</p>` : ''}${big(`plan:${PORT.id}`, 'Choose a place', 'primary', Boolean(why))}</div>`;
  }

  private paintProjects(): void {
    const world = this.getSnapshot().planetInfo?.[this.planetId!]?.world ?? '';
    this.pictures = paintModels(this.el('planet-panel'), this.art, TOWN_LOOKS[world] ?? TOWN_LOOKS['Rocky Barren']);
  }

  /** What a project still needs, with what the pilot can give, or what it does once it is finished. */
  private projectHtml(snap: SimStateSnapshot, site: SurfaceSettlement, op?: OutpostState): string {
    const p = site.project!;
    const def = PROJECTS_BY_ID[p.kind];
    if (!def) return '<div class="vw-mono-dim">Update the game to see what this is.</div>';
    const names = [...(p.helpers ?? []), ...(p.more ? [`${p.more} more`] : [])];
    const by = names.length ? `<div class="vw-mono-dim">Built by ${escapeHtml(names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : names[0])}</div>` : '';
    const down = op ? `<div class="vw-btn-row">${btn('take-down', this.confirmTake ? 'Really take it down?' : 'Take it down', this.confirmTake ? 'danger' : 'ghost')}</div>${this.confirmTake ? '<div class="vw-mono-dim text-amber">You get back half of what was given. The rest is lost.</div>' : ''}` : '';
    const top = `<div class="vw-project-head">${modelPicture(p.kind, p.level)}<div><div class="vw-mono-dim">${escapeHtml(def.text)}</div><div class="vw-mono-dim ${p.done ? 'text-success' : ''}">${escapeHtml(def.effect)}</div></div></div>`;
    if (p.done) return top + by + down;
    if (site.name) return `${top}<div class="vw-mono-dim">Work stopped when the city left its owner.</div>${by}`;
    const here = this.planetId !== null && snap.activeSystem.planets.some((pl) => pl.id === this.planetId);
    const line = (key: string, name: string, given: number, need: number, have: string) => {
      const { button, chooser } = here && given < need ? this.amountParts(snap, key, key.includes('credits') ? 'Pay' : 'Give') : { button: '', chooser: '' };
      return `<div class="vw-build-row"><div><strong>${escapeHtml(name)}</strong> <span class="vw-mono-dim ${given >= need ? 'text-success' : ''}">${given >= need ? '✓' : `${given.toLocaleString()} / ${need.toLocaleString()}`}</span>${given < need ? `<div class="vw-mono-dim">${have}</div>` : ''}</div>${button}</div>${chooser}`;
    };
    const goods = Object.entries(def.goods) as [ResourceId, number][];
    const own = (id: ResourceId) => (snap.player.cargo[id] ?? 0) + (snap.warehouses[snap.currentSystemId]?.[id] ?? 0);
    const spare = ownCargo(snap); // the button leaves the goods of haul jobs aboard
    const some = goods.some(([id, n]) => (p.given?.[id] ?? 0) < n && spare(id) + (snap.warehouses[snap.currentSystemId]?.[id] ?? 0) > 0);
    const share = Math.floor(projectShare(p) * 100);
    return `${top}<div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${share}%"></div></div>
      <div class="vw-mono-dim">${share}% paid for. ${op ? `Give as slowly as you like.${snap.multiplayer ? ' Other pilots can bring goods too, and their names stay on it.' : ''}` : 'Goods you give are a gift. Your name stays on it.'}</div>
      ${some ? big(`give-all:${site.hex}`, 'Give all the goods I have here') : ''}
      ${op ? line(`give:credits:${site.hex}`, 'Credits', p.credits ?? 0, PROJECT_RULES.credits, `you have ${Math.floor(snap.player.credits).toLocaleString()}`) : ''}
      ${goods.map(([id, n]) => line(`give:${id}:${site.hex}`, RESOURCES[id].name, p.given?.[id] ?? 0, n, own(id) ? `you have ${own(id).toLocaleString()} here` : 'you have none here')).join('')}${by}${down}`;
  }

  /** A City's grand project, or the choice of one. */
  private projectCard(snap: SimStateSnapshot, v: SurfaceView, op: OutpostState): string {
    if (!op.works || (op.stage ?? 0) < PROJECT_RULES.stage) return '';
    const site = v.settlements.find((s) => s.hex === op.hex);
    const card = (title: string, body: string) => `<div class="vw-card" data-testid="project-card"><div class="vw-card-title">${escapeHtml(title)}</div>${body}</div>`;
    if (site?.project) {
      if (this.projectAt(v, this.selected) === site) return ''; // shown for the hex that was tapped
      const { kind, done } = site.project;
      return card('Grand project', `<div class="vw-build-row"><div><strong>${escapeHtml(PROJECTS_BY_ID[kind]?.name ?? '')}</strong><div class="vw-mono-dim">${done ? escapeHtml(PROJECTS_BY_ID[kind]?.effect ?? '') : `${Math.floor(projectShare(site.project) * 100)}% paid for`}</div></div>${btn('project', done ? 'Show' : 'Open', done ? 'ghost' : 'accent')}</div>`);
    }
    if (this.placing) return '';
    if (!projectSpots(op, v).size) return card('Grand project', '<div class="vw-mono-dim">There is no room for one. It needs a hex and all six around it, up to one hex outside your border. Move or remove a building to make room.</div>');
    const others = new Set(snap.outposts.map((o) => o.project?.kind));
    return card('Build a grand project', `<div class="vw-mono-dim">Your City can have one. It takes seven hexes, but none of your ${TOWN.stages[op.stage ?? 0].places} building places, and no power. Each costs ${PROJECT_RULES.credits.toLocaleString()} cr and goods, paid bit by bit. Beginning is free.</div>
      <div class="vw-rows">${PROJECTS.map((d) => foldHtml('ui_monument', escapeHtml(d.name), escapeHtml(`${d.effect.split('. ')[0].replace(/\.$/, '')}.`), `project-${d.id}`, `<div class="vw-project-head">${modelPicture(d.id)}<div><div class="vw-mono-dim">${escapeHtml(d.effect)}</div>
        <div class="vw-mono-dim">${Object.entries(d.goods).map(([id, n]) => `${n} ${escapeHtml(RESOURCES[id as ResourceId].name)}`).join(', ')}</div>
        ${others.has(d.id) ? '<div class="vw-mono-dim">You have one in another City.</div>' : ''}</div></div>${others.has(d.id) ? '' : big(`plan:${d.id}`, 'Choose a place')}`)).join('')}</div>`);
  }

  /** What can be done with a hex inside one's own colony. Empty for any other hex. */
  private buildHtml(snap: SimStateSnapshot, v: SurfaceView, op: OutpostState, hex: number): string {
    const costMult = researchEffect(snap.unlockedResearch, 'buildCost');
    const w = op.works!;
    const spots = freeSpots(op, v);
    const spare = w.powerMade - w.powerUsed;
    if (this.placing) {
      const fits = this.places(op, v).has(hex);
      const monument = MONUMENTS_BY_ID[this.placing];
      if (monument) {
        return `<div class="vw-mono-dim">${fits ? `Your ${escapeHtml(monument.name)} would stand here. It can't be moved later, takes no building place and needs no power.` : this.places(op, v).size ? `Tap a glowing hex for your ${escapeHtml(monument.name)}.` : 'There is no free hex beside your buildings. Remove something, or build a road to more ground first.'}</div>${fits ? big('begin', `Build it here, ${monumentPrice} and its goods`) : ''}${big('plan', 'Not now', 'ghost')}`;
      }
      if (this.placing === PORT.id) {
        const cost = getBuildingCost(PORT, 1, op.buildPercent, costMult);
        return `<div class="vw-mono-dim">${fits ? 'The middle of your Spaceport would be here, and it also takes the six hexes around it. It can\'t be moved later.' : 'Tap a glowing hex for the middle of your Spaceport. It also takes the six around it.'}</div>${fits ? big('begin', `Build it here, ${price(cost.credits, cost.goods)}`) : ''}${big('plan', 'Not now', 'ghost')}`;
      }
      const { name } = PROJECTS_BY_ID[this.placing];
      return `<div class="vw-mono-dim">${fits ? `The middle of your ${escapeHtml(name)} would be here. It can't be moved later.` : `Tap a glowing hex for the middle of your ${escapeHtml(name)}. It also takes the six around it.`}</div>${fits ? big('begin', 'Begin here, free') : ''}${big('plan', 'Not now', 'ghost')}`;
    }
    const does = (def: BuildingDef, level: number) => {
      const at = (list?: number[]) => list?.[level - 1] ?? 0;
      const power = getPower(def, level, Boolean(v.features[hex]?.vent));
      return [
        power > 0 && `makes ${power} power`,
        at(def.homes) && `homes for ${at(def.homes)}`,
        at(def.food) && `grows ${Number(getFood(def, level, v, hex).toFixed(1))} Food an hour`,
        at(def.data) && `${at(def.data)} Survey Data an hour`,
        at(def.storage) && `${at(def.storage)} m³ of storage`,
        at(def.morale) && `+${at(def.morale)} morale`,
        at(def.defence) && `defence ${at(def.defence)}`,
        at(def.hazard) && `cancels ${at(def.hazard)} hazard`,
        power < 0 && `uses ${-power} power`,
        at(def.jobs) && `${at(def.jobs)} jobs`,
      ].filter(Boolean).join(', ');
    };
    const b = buildingAt(op, hex);
    const buildings = op.buildings ?? [];
    const roads = op.roads ?? [];
    if (this.moving >= 0) {
      const moved = buildingAt(op, this.moving);
      if (!moved) this.moving = -1;
      else {
        const def = BUILDINGS_BY_ID[moved.kind];
        const cost = getMoveCost(def, moved.level, op.buildPercent, costMult);
        const whyNot = tryTown(op, v, buildings.map((o) => (o === moved ? { ...o, hex } : o)), roads);
        return `<div class="vw-mono-dim">Where should the ${escapeHtml(def.name)} go?</div>${hex === this.moving ? '<p class="co-note">Tap free ground inside your borders.</p>' : ''}${
          spots.has(hex) && whyNot ? `<p class="co-note text-amber">Not here: ${whyNot}.</p>` : spots.has(hex) && snap.player.credits < cost ? `<p class="co-note text-amber">You need ${cost.toLocaleString()} cr.</p>` : ''}${
          spots.has(hex) ? big('here', `Move it here, ${cost.toLocaleString()} cr`, 'primary', Boolean(whyNot) || snap.player.credits < cost) : ''}${big('stay', 'Leave it where it is', 'ghost')}`;
      }
    }
    if (hex === op.monument?.hex) {
      return `<div class="vw-project-head">${modelPicture(op.monument.kind, 1)}<div class="vw-mono-dim">${escapeHtml(MONUMENTS_BY_ID[op.monument.kind]?.text ?? '')} Everyone sees it on their map with your callsign.</div></div>
        <div class="vw-btn-row">${btn('take-down:monument', this.confirmTake ? 'Really take it down?' : 'Take it down', this.confirmTake ? 'danger' : 'ghost')}</div>${this.confirmTake ? '<div class="vw-mono-dim text-amber">You get back half of what it cost, the goods in your warehouse here.</div>' : ''}`;
    }
    if (hex === op.hex) return `<div class="vw-mono-dim">The Hub, where the colony began. It makes ${BUILDINGS_BY_ID.hub.power[0]} power and houses ${BUILDINGS_BY_ID.hub.homes![0]}.</div>`;
    const stuck = tryTown(op, v, buildings.filter((o) => o.hex !== hex), roads.filter((h) => h !== hex));
    const remove = (label: string) => btn('remove', this.confirmRemove === hex ? 'Really remove?' : label, this.confirmRemove === hex ? 'danger' : 'ghost', Boolean(stuck));
    const stays = stuck ? `<div class="vw-mono-dim text-danger">Can't be removed now: without it, ${stuck}.</div>` : '';
    if (op.roads?.includes(hex)) return `<div class="vw-mono-dim">A road. It joins buildings to the Hub.</div><div class="vw-btn-row">${remove('Remove road')}</div>${stays}`;
    if (b) {
      const def = BUILDINGS_BY_ID[b.kind];
      if (!def) return '';
      const up = b.level < MAX_LEVEL ? getBuildingCost(def, b.level + 1, op.buildPercent, costMult) : null;
      const vent = Boolean(v.features[hex]?.vent);
      const power = up ? getPower(def, b.level + 1, vent) - getPower(def, b.level, vent) : 0;
      const lack = up ? (spare + power < 0 ? 'Not enough power for the next level. Build a Generator.' : lacks(snap, op, up.credits, up.goods)) : '';
      const now = does(def, b.level);
      return `<p class="co-note">${escapeHtml(def.text)}</p>${now ? `<p class="co-note">${sentence(now)}.</p>` : ''}
        ${up ? `<h3 class="vw-sub-head">Level ${b.level + 1}</h3><p class="co-note">${sentence(does(def, b.level + 1))}.</p>${lack ? `<p class="co-note text-amber">${escapeHtml(lack)}</p>` : ''}
          <button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-pl="upgrade" ${lack ? 'disabled' : ''}>Upgrade, ${price(up.credits, up.goods)}</button>` : '<p class="co-note">It has the highest level.</p>'}${b.kind === 'storm_shield' ? wardHtml(snap, op) : ''}
        <div class="vw-btn-row">${btn('move', `Move, ${getMoveCost(def, b.level, op.buildPercent, costMult).toLocaleString()} cr`)}${remove(`Remove, +${getRefund(def, b.level, op.buildPercent, costMult).toLocaleString()} cr`)}</div>${stays}`;
    }
    if (!spots.has(hex)) return '';
    const stage = TOWN.stages[op.stage ?? 0];
    const road = getRoadCost(op.buildPercent, costMult);
    const touches = hexNeighbors(hex, v.width, v.height).some((h) => h === op.hex || buildingAt(op, h) || op.roads?.includes(h) || h === op.monument?.hex || (op.project && projectHexes(op.project.hex, v.width, v.height).includes(h)) || (op.port && portHexes(op.port.hex, v.width, v.height).includes(h)));
    if (!touches) return '<p class="co-note">This is your land, but it is too far from your buildings. Build next to the Hub, a building or a road first.</p>';
    // One line for each, with what it does, its price, and why it can't be built. A tap opens the price and the button.
    const row = (kind: string, name: string, ico: string, what: string, text: string, why: string, credits: number, goods?: Partial<Record<ResourceId, number>>) => {
      const open = this.picked === kind;
      const short = why ? `${sentence(why)}.` : lacks(snap, op, credits, goods);
      return `${rowHtml({ icon: ico, title: escapeHtml(name), sub: why ? `<span class="text-amber">${escapeHtml(short)}</span>` : escapeHtml(sentence(what)), end: short && !why ? `<span class="text-amber">${credits.toLocaleString()} cr</span>` : `${credits.toLocaleString()} cr`, attrs: `data-pl="pick:${kind}"`, open })}${
        open ? `<div class="co-open"><p class="co-note">${escapeHtml(text)}</p>${what ? `<p class="co-note">${escapeHtml(sentence(what))}.</p>` : ''}
          ${short ? `<p class="co-note text-amber">${escapeHtml(short)}</p>` : ''}<button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-pl="build:${kind}" ${short ? 'disabled' : ''}>Build it, ${price(credits, goods)}</button></div>` : ''}`;
    };
    const roadRow = row('road', 'Road', 'ui_next', 'joins buildings that do not touch', 'A road joins buildings to the Hub. It takes no building place.', '', road);
    if ((op.buildings?.length ?? 0) >= stage.places) return `<p class="co-note text-amber">A ${stage.name} has room for ${stage.places} buildings, and you have them all. ${TOWN.stages[(op.stage ?? 0) + 1] ? 'There is more room once it grows.' : 'Remove one to make room.'}</p><div class="vw-rows">${roadRow}</div>`;
    const buildRow = (def: BuildingDef) => {
      const cost = getBuildingCost(def, 1, op.buildPercent, costMult);
      return row(def.id, def.name, BUILD_ICONS[def.id] ?? 'ui_station', does(def, 1), def.text, tryTown(op, v, [...buildings, { hex, kind: def.id, level: 1 }], roads), cost.credits, cost.goods);
    };
    const offered = BUILDINGS.filter((d) => d.id !== 'hub' && (d.id !== 'mine' || v.features[hex]?.deposit));
    const known = new Set(BUILD_GROUPS.flatMap((g) => g.kinds));
    const groups = [...BUILD_GROUPS.map((g) => ({ name: g.name, defs: g.kinds.flatMap((k) => offered.filter((d) => d.id === k)) })), { name: 'More', defs: offered.filter((d) => !known.has(d.id)) }];
    return `<p class="co-note">${spare > 0 ? `${spare} power to spare` : 'No power to spare'}, and room for ${stage.places - buildings.length} more.</p>
      <div class="vw-rows">${groups.filter((g) => g.defs.length).map((g) => `<h3>${g.name}</h3>${g.defs.map(buildRow).join('')}`).join('')}<h3>Roads</h3>${roadRow}</div>`;
  }

  private roverHtml(v: SurfaceView, e: Expedition): string {
    const haul = (Object.entries(e.haul) as [ResourceId, number][]).filter(([, n]) => n > 0);
    const volume = haul.reduce((sum, [id, n]) => sum + n * RESOURCES[id].volumePerUnit, 0);
    const back = this.plan(v, e.hex, e.landing)?.cost ?? 0;
    const bar = `<div class="vw-bar-track"><div class="vw-bar-fill ${back > e.power ? 'fill-red' : 'fill-teal'}" style="width:${(100 * e.power) / e.maxPower}%"></div></div>`;
    const main = this.route.length ? big('stop', 'Stop') : e.site ? '' : e.hex === e.landing ? big('end', 'Bring the rover aboard')
      : `${homeButton(this.confirmDrive === 'home')}${big('recall', this.confirmRecall ? 'Lose what it carries?' : 'Emergency recall', this.confirmRecall ? 'danger' : 'ghost')}`;
    const status = `<div class="vw-card co-trip"><div class="vw-card-head"><div class="vw-card-title">Rover</div>${hullText(e)}</div>
      ${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
      ${bar}<p class="co-note ${back > e.power ? 'text-danger' : ''}">Power ${e.power} of ${e.maxPower}. The way back takes ${back}.</p>
      ${main}
      <p class="co-note">Carrying ${volume.toFixed(0)} of ${PLANET_RULES.rover.capacity} m³${haul.length ? `: ${haul.map(([id, n]) => `${n} ${RESOURCES[id].name}`).join(', ')}` : ''}.</p></div>`;
    if (!e.site) return status;
    // What to do here comes first, and how the rover is doing after it.
    const site = (title: string, text: string, choices: string) => `<div class="vw-card vw-planet-site co-trip"><div class="vw-card-title">${escapeHtml(title)}</div><p class="co-note">${escapeHtml(text)}</p><div class="vw-choices">${choices}</div></div>${status}`;
    const choice = (at: number, label: string, cost = 0, disabled = false) =>
      `<button type="button" class="vw-choice" data-pl="site:${at}" ${disabled || e.power < cost ? 'disabled' : ''}><strong>${escapeHtml(label)}</strong>${cost ? `<span>${cost} power</span>` : ''}${e.power < cost ? '<small>Not enough power left.</small>' : ''}</button>`;
    if (CREW_PLACES[e.site]) return site(CREW_PLACES[e.site].name, `${CREW_PLACES[e.site].text} The rover can do nothing here. This needs a crew.`, choice(-1, 'Drive on'));
    if (e.site === 'vault') {
      const open = Boolean(v.features[e.hex]?.used);
      return site('Precursor vault', open ? 'The core is gone. Someone has been here.' : 'Rooms behind dead doors, and something still moving inside. Whoever reaches the core empties the vault for everyone.',
        (open ? '' : choice(0, 'Go in', PLANET_RULES.vault.entryPower)) + choice(-1, 'Leave it'));
    }
    const s = SITES[e.site];
    return site(s.name, s.text, s.choices.map((c, i) => choice(i, c.label, c.power)).join('') + choice(-1, 'Leave it'));
  }

  private vaultHtml(e: Expedition, vault: VaultState): string {
    const near = hexNeighbors(vault.hex, vault.width, vault.height, false);
    const actions = near
      .map((h) => {
        if (vault.guards.some((g) => g.hex === h && !g.disabled)) return btn(`vault:power:${h}`, 'Switch the guard off, 1 cell', 'danger', vault.cells < 1);
        if (vault.tiles[h] === 'D') return btn(`vault:power:${h}`, `Open the door, ${vault.doorCosts[h]} cells`, 'amber', vault.cells < vault.doorCosts[h]);
        if (vault.tiles[h] === 'O') return btn(`vault:power:${h}`, `Take ${vault.doorCosts[h]} cells back`, 'ghost');
        return '';
      })
      .join('');
    return `<div class="vw-card"><div class="vw-card-head"><div class="vw-card-title">Inside the vault</div>${hullText(e)}</div>
      <div class="vw-kv-grid"><div><div class="vw-kv-label">Power cells</div>${vault.cells}</div><div><div class="vw-kv-label">Turns left</div>${vault.turnsLeft}</div></div>
      ${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
      <div class="vw-btn-row">${actions}${btn('vault:wait', 'Wait a turn')}${btn('vault:leave', 'Leave')}</div></div>
      <div class="vw-muted-note"><p>Reach the core <b class="text-amber">◆</b>. Tap a hex beside the rover to move.</p>
      <p>Doors <b class="text-danger">▮</b> need power cells <b class="text-teal">●</b>. A cell can be taken back out of an open door and used on the next one.</p>
      <p>Guards <b class="text-danger">▲</b> move every second turn and ${vault.turnsLeft % 2 ? '<b class="text-danger">will move after your next turn</b>' : 'will rest after your next turn'}. One beside you strikes. They come after you within ${PLANET_RULES.vault.guardSight} hexes.</p></div>`;
  }

  private hexHtml(snap: SimStateSnapshot, v: SurfaceView, op: OutpostState | undefined, e: Expedition | null): string {
    const hex = this.selected;
    if (hex < 0 || hex >= v.tiles.length) {
      return e && !e.site && !this.route.length ? '<p class="vw-muted-note">Tap the map to plan a drive there.</p>' : '';
    }
    const t = ground(v.tiles[hex]);
    const bits = bitsAt(v, hex);
    const f = v.features[hex];
    const settled = v.settlements.find((s) => s.hex === hex);
    const ruin = settled ? undefined : v.ruins?.find((r) => r.hex === hex || r.buildings?.some((b) => b.hex === hex) || r.monument?.hex === hex || (r.project && projectHexes(r.project.hex, v.width, v.height).includes(hex)) || (r.port && portHexes(r.port.hex, v.width, v.height).includes(hex)));
    const notes = [
      f?.deposit && `${RESOURCES[f.deposit.resourceId].name} deposit, ${['small', 'medium', 'large'][f.deposit.size - 1]}`,
      f?.vent && 'heat vent',
      f?.fertile && 'fertile soil',
      f?.site && `${placeName(f.site)}${f.used ? ' (empty)' : ''}`,
      f?.site && !SITES[f.site] && CREW_PLACES[f.site]?.choices && 'for a crew',
      settled && (settled.name ? `${settled.name}, run by ${settled.owner}` : `${settled.mine ? 'your' : `${settled.owner}'s`} colony`),
      ruin && (ruin.mine ? `ruins of your colony, kept for you for ${ruin.claim === 1 ? '1 more day' : `${ruin.claim} more days`}` : `ruins of a colony, left ${ruin.days === 0 ? 'today' : ruin.days === 1 ? 'a day ago' : `${ruin.days} days ago`}`),
      ...v.settlements.filter((s) => !s.mine).flatMap((s) => (s.buildings ?? []).filter((b) => b.hex === hex).map((b) => `${s.name ?? s.owner}'s ${BUILDINGS_BY_ID[b.kind]?.name ?? 'building'}`)),
      ...v.settlements.filter((s) => !s.mine && s.monument?.hex === hex).map((s) => `${s.name ?? s.owner}'s ${MONUMENTS_BY_ID[s.monument!.kind]?.name ?? 'monument'}`),
      bits & KNOW_DEPOSITS ? '' : 'deposits not scanned',
      bits & KNOW_SITES ? '' : 'signals not scanned',
    ].filter(Boolean);
    let body = '';
    const site = e ? undefined : this.projectAt(v, hex);
    if (site) {
      return `<div class="vw-card vw-planet-chosen" data-testid="project-card">${this.chosenHead(PROJECTS_BY_ID[site.project!.kind]?.name ?? 'Grand project', site.mine ? '' : (site.name ?? `${site.owner}'s city`))}${this.projectHtml(snap, site, site.mine ? op : undefined)}</div>`;
    }
    const port = e ? undefined : this.portAt(v, hex);
    if (port) {
      const mine = port.mine ? op : undefined;
      return `<div class="vw-card vw-planet-chosen" data-testid="port-card">${this.chosenHead(`Spaceport, level ${port.port!.level}`, mine ? '' : (port.name ?? `${port.owner}'s city`))}${this.portHtml(snap, mine, port.port!.level)}</div>`;
    }
    if (e) {
      const there = !e.site && !this.route.length && hex !== e.hex ? this.plan(v, e.hex, hex) : null;
      if (there) {
        const back = this.plan(v, hex, e.landing)?.cost ?? 0;
        const sure = there.path.every((h) => bitsAt(v, h) & KNOW_TERRAIN) ? '' : 'about ';
        const safe = there.cost + back <= e.power;
        body = `<div class="vw-mono-dim ${safe ? '' : 'text-danger'}">Drive there: ${sure}${there.cost} power, then ${back} to get back${safe ? '' : '. You would not make it home.'}</div>
          ${this.confirmDrive === 'drive' ? '<p class="co-note text-danger">What the rover carries would be lost.</p>' : ''}${big('drive', this.confirmDrive === 'drive' ? 'Drive here anyway' : 'Drive here', safe ? 'primary' : 'danger')}`;
      }
    } else {
      const canLand = 'rough' in t ? t.rough === 'L' : v.tiles[hex] === 'L';
      const founding = Boolean(op) && op!.hex === undefined && !this.whyNoColony(snap, op) && !this.whyNotHere(v, hex);
      const buttons = snap.expedition ? `<p class="co-note">Your ${isCrewTrip(snap.expedition) ? 'crew' : 'rover'} is out. Bring it back to land here.</p>` : v.known[0] === '0' ? '' : !canLand ? '<p class="co-note">Too rough to land here. Tap flatter ground.</p>' : `<div class="co-two">${big('land', 'Land a rover', founding ? 'ghost' : 'primary')}${snap.crew ? big('pack', 'Send a crew', 'ghost') : ''}</div>`;
      const town = op?.hex !== undefined && op.works ? this.buildHtml(snap, v, op, hex) : '';
      const settle = this.settleHtml(snap, v, op, hex);
      body = town || (founding ? settle + buttons : buttons + settle);
    }
    // What stands there matters more than the ground under it.
    const own = !e && op ? buildingAt(op, hex) : undefined;
    const stands = own ? BUILDINGS_BY_ID[own.kind] && `${BUILDINGS_BY_ID[own.kind].name}, level ${own.level}` : !e && op?.monument?.hex === hex ? (MONUMENTS_BY_ID[op.monument.kind]?.name ?? 'Monument') : !e && op?.roads?.includes(hex) ? 'Road' : !e && op?.hex === hex ? 'Hub' : '';
    if (stands) notes.unshift(`on ${t.name.toLowerCase()}`);
    return `<div class="vw-card vw-planet-chosen">${this.chosenHead(stands || t.name, stands || !e || !('buildable' in t) ? '' : `${t.cost} power to cross`)}
      ${notes.length ? `<p class="co-note">${escapeHtml(sentence(notes.join(', ')))}.</p>` : ''}${body}</div>`;
  }

  /** The name of what was tapped, with a way to put it away. */
  private chosenHead(title: string, sub: string): string {
    return `<div class="vw-card-head"><div class="vw-card-title">${escapeHtml(title)}${sub ? ` <small>${escapeHtml(sub)}</small>` : ''}</div><button type="button" class="vw-back co-close" data-pl="unpick" aria-label="Close">${icon('ui_close')}</button></div>`;
  }

  /** Why no colony can be founded on this planet for now, wherever the pilot looks, or ''. */
  private whyNoColony(snap: SimStateSnapshot, op: OutpostState | undefined): string {
    if (!op) return 'Deploy an outpost on this planet before founding a colony.';
    if (!snap.unlockedResearch.includes('colony_habitats')) return 'Research Closed-Loop Colony Domes to found colonies.';
    const { star } = snap.activeSystem;
    if (star.security !== 'CORE' && !isSystemInRelayNetwork(star.id, snap.relayLinks)) return 'Jump relays must join this system to Cradle Prime before you can found a colony here.';
    return snap.holdings.noRoom ?? (snap.planetInfo?.[op.planetId]?.kept ? 'The rest of this planet is kept for pilots without a colony. Go further out for your next.' : '');
  }

  private settleCost(snap: SimStateSnapshot, op: OutpostState, v: SurfaceView | null, hex: number): number {
    const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
    const cost = getSettlementCost(op.buildPercent, researchEffect(snap.unlockedResearch, 'buildCost'), colonies, snap.activeSystem.star.distanceLY);
    return v && ownRuin(v, hex) ? Math.round(cost * CARE.claimShare) : cost;
  }

  private tooClose(v: SurfaceView, hex: number): boolean {
    return v.settlements.some((s) => hexDistance(s.hex, hex, v.width) < PLANET_RULES.settlement.minDistance);
  }

  /** Why the ground of this hex cannot hold a colony, or ''. */
  private whyNotHere(v: SurfaceView, hex: number): string {
    if (!(bitsAt(v, hex) & EXPLORED)) return 'A rover must explore this ground before a colony can stand here.';
    if (!TERRAIN_BY_CHAR[v.tiles[hex]]?.buildable || v.features[hex]?.site === 'vault') return 'You cannot build here.';
    const stands = v.settlements.some((s) => s.roads?.includes(hex) || s.monument?.hex === hex || s.buildings?.some((b) => b.hex === hex)) || this.projectAt(v, hex) || this.portAt(v, hex);
    if (stands) return 'Something stands there already.';
    if (v.ruins?.some((r) => r.claim && !r.mine && hexDistance(r.hex, hex, v.width) < PLANET_RULES.settlement.minDistance)) return 'The ruins here are kept for whoever lived in them, who may come back.';
    return this.tooClose(v, hex) ? `Settlements must be at least ${PLANET_RULES.settlement.minDistance} hexes apart.` : '';
  }

  /** The best known hex for a colony, or to land a rover near one, or -1. */
  private bestSpot(v: SurfaceView, landing: boolean): number {
    let best = -1;
    let most = -1;
    for (let hex = 0; hex < v.tiles.length; hex++) {
      const t = ground(v.tiles[hex]);
      const fits = landing ? !(bitsAt(v, hex) & EXPLORED) && ('rough' in t ? t.rough : v.tiles[hex]) === 'L' && !this.tooClose(v, hex) : !this.whyNotHere(v, hex);
      if (!fits) continue;
      if (!landing && ownRuin(v, hex)) return hex; // at half the price
      const near = hexesWithin(hex, PLANET_RULES.settlement.borderRadius, v.width, v.height);
      const worth = near.reduce((sum, h) => {
        const n = ground(v.tiles[h]);
        const land = 'buildable' in n ? n.buildable : v.tiles[h] === 'L';
        const f = v.features[h];
        return sum + (land ? 1 + 3 * (f?.deposit?.size ?? 0) + (f?.vent || f?.fertile ? 1 : 0) : 0);
      }, 0);
      if (worth > most) [best, most] = [hex, worth];
    }
    return best;
  }

  private settleHtml(snap: SimStateSnapshot, v: SurfaceView, op: OutpostState | undefined, hex: number): string {
    if (!op || op.hex !== undefined || v.known[0] === '0') return '';
    const near = hexesWithin(hex, PLANET_RULES.settlement.borderRadius, v.width, v.height);
    const growth = groundGrowth(near.map((h) => ({ char: v.tiles[h], features: v.features[h] })));
    const deposits = near.filter((h) => v.features[h]?.deposit).length;
    const unknown = near.filter((h) => (bitsAt(v, h) & (KNOW_TERRAIN | KNOW_DEPOSITS)) !== (KNOW_TERRAIN | KNOW_DEPOSITS)).length;
    const worth = `Within ${PLANET_RULES.settlement.borderRadius} hexes: ${deposits === 1 ? '1 deposit' : `${deposits || 'no'} deposits`} to mine, people come ${growth}% as fast${unknown ? `, ${unknown} hexes not scanned` : ''}.`;
    const { distanceLY } = snap.activeSystem.star;
    const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
    const cost = this.settleCost(snap, op, v, hex);
    const administration = snap.holdings.nextColony * (1 + distanceLY / RULES.colony.distanceLY);
    const why = this.whyNoColony(snap, op) || this.whyNotHere(v, hex) || (snap.player.credits < cost ? `A colony here costs ${cost.toLocaleString()} cr.` : '');
    const keep = [
      administration > 0 && `Your colony number ${colonies + 1} adds ${Math.round(administration)} cr an hour of administration.`,
      colonies >= RULES.colony.fullOreCount && `It will dig half as much ore, as every colony after your number ${RULES.colony.fullOreCount} does.`,
    ].filter(Boolean).join(' ');
    const region = regionOf({ region: snap.activeSystem.star.trait })?.text;
    return `<p class="co-note">${worth}</p>${region ? `<p class="co-note">${escapeHtml(region)}</p>` : ''}${keep && !why ? `<p class="co-note">${keep}</p>` : ''}${
      why ? `<p class="co-note text-amber">${escapeHtml(why)}</p>` : `<button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-pl="found:${op.id}">Found a colony, ${cost.toLocaleString()} cr</button>`
    }`;
  }

  // ---- Map

  private fit(width: number, height: number): void {
    const c = this.el('planet-canvas');
    const bySide = c.clientWidth / (SQRT3 * (width + 0.5));
    const byHeight = c.clientHeight / (1.5 * height + 0.5);
    this.smallest = Math.min(9, Math.max(3, Math.min(bySide, byHeight) * 0.98));
    this.cam.size = Math.max(this.smallest, Math.min(34, Math.min(bySide, byHeight) * 0.98));
    this.cam.x = (SQRT3 * (width + 0.5)) / 2 - SQRT3 / 2;
    this.cam.y = (1.5 * (height - 1)) / 2;
  }

  /** Looks at a hex from near by. */
  private goTo(hex: number, width: number, size: number): void {
    const at = this.spot(hex, width);
    this.cam = { x: at.x, y: at.y, size };
  }

  /** The middle of a region, on a map that has no edge to the east or west. */
  private middle(v: SurfaceView, region: number): { x: number; y: number } {
    if (this.middles?.of !== v.regionOf) {
      const sums = (v.regions ?? []).map(() => ({ c: 0, s: 0, y: 0, n: 0 }));
      const turn = SQRT3 * v.width;
      for (let hex = 0; hex < v.tiles.length; hex++) {
        const sum = sums[v.regionOf!.charCodeAt(hex) - 97];
        const at = this.spot(hex, v.width);
        sum.c += Math.cos((at.x / turn) * Math.PI * 2);
        sum.s += Math.sin((at.x / turn) * Math.PI * 2);
        sum.y += at.y;
        sum.n++;
      }
      this.middles = {
        of: v.regionOf ?? '',
        at: sums.map((t) => ({ x: (((Math.atan2(t.s, t.c) / (Math.PI * 2) + 1) % 1) * turn), y: t.y / Math.max(1, t.n) })),
      };
    }
    return this.middles!.at[region] ?? { x: this.cam.x, y: this.cam.y };
  }

  private spot(hex: number, width: number): { x: number; y: number } {
    const row = Math.floor(hex / width);
    return { x: SQRT3 * ((hex % width) + (row % 2) / 2), y: 1.5 * row };
  }

  private centerOn(hex: number, width: number): void {
    const c = this.el('planet-canvas');
    const at = this.spot(hex, width);
    const turn = SQRT3 * width;
    at.x += Math.round((this.cam.x - at.x) / turn) * turn;
    // Only move when the rover nears the edge, so the map does not jump at every step.
    const dx = (at.x - this.cam.x) * this.cam.size;
    const dy = (at.y - this.cam.y) * this.cam.size;
    if (Math.abs(dx) > c.clientWidth * 0.32) this.cam.x = at.x;
    if (Math.abs(dy) > c.clientHeight * 0.32) this.cam.y = at.y;
  }

  private bindCanvas(): void {
    const c = this.el('planet-canvas') as HTMLCanvasElement;
    const zoom = (factor: number) => {
      this.cam.size = Math.max(Math.min(7, this.smallest), Math.min(60, this.cam.size * factor));
      this.draw();
    };
    c.addEventListener('wheel', (e) => {
      e.preventDefault();
      zoom(Math.exp(-e.deltaY * 0.0015));
    }, { passive: false });
    c.addEventListener('pointerdown', (e) => {
      c.setPointerCapture(e.pointerId);
      if (this.pointers.size === 0) this.dragged = false;
      this.pointers.set(e.pointerId, { x: e.offsetX, y: e.offsetY });
    });
    c.addEventListener('pointermove', (e) => {
      const was = this.pointers.get(e.pointerId);
      if (!was) return;
      const now = { x: e.offsetX, y: e.offsetY };
      const other = [...this.pointers].find(([id]) => id !== e.pointerId)?.[1];
      if (other) {
        this.dragged = true;
        const before = Math.hypot(was.x - other.x, was.y - other.y);
        if (before > 10) zoom(Math.hypot(now.x - other.x, now.y - other.y) / before);
      } else {
        if (!this.dragged && Math.hypot(now.x - was.x, now.y - was.y) < 7) return;
        this.dragged = true;
        this.cam.x -= (now.x - was.x) / this.cam.size;
        this.cam.y -= (now.y - was.y) / this.cam.size;
        this.draw();
      }
      this.pointers.set(e.pointerId, now);
    });
    const up = (e: PointerEvent) => {
      const tapped = this.pointers.delete(e.pointerId) && !this.dragged && e.type === 'pointerup';
      if (!tapped) return;
      const hex = this.hexAt(e.offsetX, e.offsetY);
      if (hex >= 0) this.tap(hex);
    };
    c.addEventListener('pointerup', up);
    c.addEventListener('pointercancel', up);
  }

  private grid(snap: SimStateSnapshot): { width: number; height: number; wrap: boolean } | null {
    const vault = this.rover(snap)?.vault ?? this.rover(snap)?.under;
    const v = this.view(snap);
    return vault ? { width: vault.width, height: vault.height, wrap: false } : v ? { width: v.width, height: v.height, wrap: true } : null;
  }

  private hexAt(px: number, py: number): number {
    const g = this.grid(this.getSnapshot());
    if (!g) return -1;
    const c = this.el('planet-canvas');
    const x = (px - c.clientWidth / 2) / this.cam.size + this.cam.x;
    const y = (py - c.clientHeight / 2) / this.cam.size + this.cam.y;
    let best = -1;
    let bestDist = 1; // no further than a corner
    for (let row = Math.max(0, Math.floor(y / 1.5) - 1); row <= Math.min(g.height - 1, Math.ceil(y / 1.5) + 1); row++) {
      const col = Math.round(x / SQRT3 - (row % 2) / 2);
      if (!g.wrap && (col < 0 || col >= g.width)) continue;
      const d = Math.hypot(x - SQRT3 * (col + (row % 2) / 2), y - 1.5 * row);
      if (d < bestDist) {
        bestDist = d;
        best = row * g.width + (((col % g.width) + g.width) % g.width);
      }
    }
    return best;
  }

  private draw(): void {
    const c = this.el('planet-canvas') as HTMLCanvasElement;
    const snap = this.getSnapshot();
    const g = this.grid(snap);
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    const w = c.clientWidth;
    const h = c.clientHeight;
    if (!w || !h) return;
    if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
      c.width = Math.round(w * dpr);
      c.height = Math.round(h * dpr);
    }
    const ctx = c.getContext('2d')!;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = '#080c12';
    ctx.fillRect(0, 0, w, h);
    if (!g) return;
    const { size } = this.cam;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.lineJoin = 'round'; // no spikes around letters
    // Grand projects are seen from further off than the hex they stand on.
    const large = [...(this.view(snap)?.settlements ?? []), ...(this.view(snap)?.ruins ?? [])].some((s) => s.project || s.port);
    const [wide, tall] = large ? [3.5, 9] : [1, 2.2];
    const each = (paint: (hex: number, x: number, y: number) => void) => {
      const left = this.cam.x - w / 2 / size - wide;
      const right = this.cam.x + w / 2 / size + wide;
      for (let row = 0; row < g.height; row++) {
        const y = (1.5 * row - this.cam.y) * size + h / 2;
        if (y < -size * wide || y > h + size * tall) continue; // towers reach far up from their hex
        const from = Math.floor(left / SQRT3 - (row % 2) / 2);
        const to = Math.ceil(right / SQRT3 - (row % 2) / 2);
        for (let col = g.wrap ? from : Math.max(0, from); col <= (g.wrap ? to : Math.min(g.width - 1, to)); col++) {
          paint(row * g.width + (((col % g.width) + g.width) % g.width), (SQRT3 * (col + (row % 2) / 2) - this.cam.x) * size + w / 2, y);
        }
      }
    };
    const outline = (x: number, y: number, r: number) => {
      ctx.beginPath();
      for (let i = 0; i < 6; i++) ctx.lineTo(x + r * Math.sin((i * Math.PI) / 3), y + r * Math.cos((i * Math.PI) / 3));
      ctx.closePath();
    };
    const fill = (x: number, y: number, color: string) => {
      outline(x, y, size * 0.97);
      ctx.fillStyle = color;
      ctx.fill();
    };
    const glyph = (x: number, y: number, text: string, color: string, scale = 1) => {
      ctx.font = `700 ${Math.round(size * scale)}px 'JetBrains Mono', ui-monospace, monospace`;
      ctx.lineWidth = Math.max(2, size * 0.14);
      ctx.strokeStyle = 'rgba(6,9,14,0.85)';
      ctx.strokeText(text, x, y);
      ctx.fillStyle = color;
      ctx.fillText(text, x, y);
    };
    const ring = (x: number, y: number, color: string, width = 2) => {
      outline(x, y, size * 0.86);
      ctx.strokeStyle = color;
      ctx.lineWidth = width;
      ctx.stroke();
    };
    const rover = (x: number, y: number) => {
      ctx.beginPath();
      ctx.arc(x, y, size * 0.42, 0, Math.PI * 2);
      ctx.fillStyle = '#4cc9c0';
      ctx.fill();
      ctx.lineWidth = Math.max(1.5, size * 0.1);
      ctx.strokeStyle = '#06211f';
      ctx.stroke();
    };

    const e = this.rover(snap);
    if (e?.vault) {
      const v = e.vault;
      const near = new Set(hexNeighbors(v.hex, v.width, v.height, false));
      each((hex, x, y) => {
        const t = v.tiles[hex];
        fill(x, y, t === '#' ? '#0f1620' : t === 'D' ? '#5a2620' : t === 'O' ? '#1f4a40' : '#263242');
        if (t === 'D') glyph(x, y, String(v.doorCosts[hex]), '#ff9d92');
        if (t === 'c') glyph(x, y, '●', '#4cc9c0', 0.9);
        if (t === 'X') glyph(x, y, '◆', '#e5a445', 1.3);
        if (near.has(hex) && t !== '#') ring(x, y, 'rgba(76,201,192,0.55)', 1.5);
        const guard = v.guards.find((q) => q.hex === hex);
        if (guard) glyph(x, y, guard.disabled ? '×' : '▲', guard.disabled ? '#64768c' : '#e05a4f', 1.1);
        if (hex === v.hex) rover(x, y);
      });
      return;
    }

    const people = (x: number, y: number, r = size) => {
      for (const [i, color] of ['#e5a445', '#4cc9c0', '#5bbd86'].slice(0, e?.crew?.length ?? 3).entries()) {
        const at = x + (i - 1) * r * 0.36;
        ctx.fillStyle = color;
        ctx.strokeStyle = '#06131c';
        ctx.lineWidth = Math.max(1, r * 0.07);
        ctx.beginPath();
        ctx.arc(at, y + r * 0.36, r * 0.2, Math.PI, 0);
        ctx.lineTo(at - r * 0.2, y + r * 0.36);
        ctx.fill();
        ctx.stroke();
        ctx.beginPath();
        ctx.arc(at, y - r * 0.02, r * 0.17, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
      }
    };
    const tent = (x: number, y: number) => {
      ctx.beginPath();
      ctx.moveTo(x, y - size * 0.55);
      ctx.lineTo(x + size * 0.55, y + size * 0.35);
      ctx.lineTo(x - size * 0.55, y + size * 0.35);
      ctx.closePath();
      ctx.fillStyle = '#e5a445';
      ctx.fill();
      ctx.strokeStyle = '#1c1206';
      ctx.lineWidth = Math.max(1.5, size * 0.08);
      ctx.stroke();
      ctx.beginPath();
      ctx.moveTo(x, y - size * 0.2);
      ctx.lineTo(x + size * 0.18, y + size * 0.35);
      ctx.lineTo(x - size * 0.18, y + size * 0.35);
      ctx.fillStyle = '#1c1206';
      ctx.fill();
    };
    if (e?.under) {
      const u = e.under;
      const [rock, floor, slow] = CAVE_COLORS[u.kind] ?? CAVE_COLORS.cave;
      const near = new Set(hexNeighbors(u.hex, u.width, u.height, false));
      const way = new Set(this.route);
      each((hex, x, y) => {
        const t = u.tiles[hex];
        fill(x, y, t === '?' ? '#05080c' : t === '#' ? rock : t === '~' ? slow : t === 'D' ? '#5a2620' : t === 'O' ? '#1f4a40' : floor);
        if (t === '#') { // rough edges, so that rock reads as rock
          ctx.fillStyle = 'rgba(255,255,255,0.05)';
          ctx.beginPath();
          ctx.arc(x + size * (((hex * 7) % 5) - 2) * 0.12, y - size * 0.15, size * (0.3 + ((hex * 3) % 4) * 0.06), 0, Math.PI * 2);
          ctx.fill();
        }
        if (t === '~') {
          ctx.strokeStyle = 'rgba(255,255,255,0.16)';
          ctx.lineWidth = Math.max(1, size * 0.08);
          for (const dy of [-0.3, 0, 0.3]) {
            ctx.beginPath();
            ctx.moveTo(x - size * 0.45, y + dy * size + size * 0.08);
            ctx.lineTo(x + size * 0.45, y + dy * size - size * 0.08);
            ctx.stroke();
          }
        }
        const mark = CAVE_MARKS[t];
        if (mark && hex !== u.hex) glyph(x, y, mark[0], mark[1], 1);
        if (near.has(hex) && t !== '#') ring(x, y, 'rgba(76,201,192,0.55)', 1.5);
        if (way.has(hex)) ring(x, y, 'rgba(230,237,243,0.6)', 1.5);
        if (u.creatures.includes(hex)) glyph(x, y, '✱', '#e05a4f', 1.3);
        if (hex === u.hex) people(x, y - size * 0.05, size * 1.35);
      });
      return;
    }

    const v = this.view(snap)!;
    const plan = e && this.selected >= 0 && !e.site && this.selected !== e.hex ? this.plan(v, e.hex, this.selected) : null;
    const path = new Set(this.route.length ? this.route : plan?.path);
    const settled = snap.outposts.some((o) => o.planetId === v.planetId && o.hex !== undefined);
    const border = !e && !settled && this.selected >= 0 && bitsAt(v, this.selected) & KNOW_TERRAIN
      ? new Set(hexesWithin(this.selected, PLANET_RULES.settlement.borderRadius, v.width, v.height))
      : null;
    const asLand = this.ground.works;
    const mine = !e ? snap.outposts.find((o) => o.planetId === v.planetId && o.hex !== undefined && o.works) : undefined;
    const land = mine && size > 9 ? new Set(hexesWithin(mine.hex!, TOWN.stages[mine.stage ?? 0].border, v.width, v.height)) : null;
    const places = mine && this.placing ? this.places(mine, v) : null;
    const planned = places?.has(this.selected) ? new Set(MONUMENTS_BY_ID[this.placing!] ? [this.selected] : projectHexes(this.selected, v.width, v.height)) : null;
    const open = !places && land && (this.moving >= 0 || (this.selected >= 0 && land.has(this.selected))) ? freeSpots(mine!, v) : null;
    // What stands on each hex, whoever built it.
    const built = new Map<number, string>();
    const centres = new Map(v.settlements.map((s) => [s.hex, s]));
    const lit: number[] = [];
    for (const s of v.settlements) {
      const dark = darkPlots(s.hex, s.buildings ?? [], s.look ?? 0, v.width);
      if (!dark.has(s.hex)) lit.push(s.hex);
      for (const b of s.buildings ?? []) {
        built.set(b.hex, b.kind);
        if (b.kind !== 'park' && !dark.has(b.hex)) lit.push(b.hex);
      }
      for (const h of s.roads ?? []) built.set(h, 'road');
      if (s.monument) {
        built.set(s.monument.hex, 'monument');
        if ((s.look ?? 0) < 3) lit.push(s.monument.hex);
      }
      if (s.project) {
        for (const h of projectHexes(s.project.hex, v.width, v.height)) built.set(h, 'project');
        if (s.project.done && (s.look ?? 0) < 3) lit.push(s.project.hex);
      }
      if (s.port) {
        for (const h of portHexes(s.port.hex, v.width, v.height)) built.set(h, 'port');
        if ((s.look ?? 0) < 3) lit.push(s.port.hex);
      }
    }
    // Ruins go under whatever was built since.
    const ruined = new Map<number, string>();
    for (const r of v.ruins ?? []) {
      ruined.set(r.hex, 'hub');
      for (const b of r.buildings ?? []) ruined.set(b.hex, b.kind);
      for (const h of r.roads ?? []) ruined.set(h, 'road');
    }
    for (const hex of [...built.keys(), ...centres.keys()]) ruined.delete(hex);
    const info = snap.planetInfo?.[v.planetId];
    const stormy = snap.outposts.find((o) => o.planetId === v.planetId && o.event?.id === 'storm');
    const view = {
      planetId: v.planetId, world: info?.world ?? '', air: info?.atmosphere ?? 'none', width: v.width, height: v.height, tiles: v.tiles,
      known: v.known, towns: lit, storm: stormy?.hex ?? -1,
    };
    if (asLand) {
      this.ground.paint(ctx, view, this.cam, w, h, dpr, Date.now(), each);
    } else {
      each((hex, x, y) => {
        fill(x, y, ground(v.tiles[hex]).color);
        if (isUnexplored(v.known, hex)) {
          ctx.fillStyle = 'rgba(8,12,18,0.42)';
          ctx.fill();
        }
      });
    }
    this.towns.paint(ctx, {
      planetId: v.planetId, world: info?.world ?? '', width: v.width, height: v.height, settlements: v.settlements, ruins: v.ruins, nights: asLand, quiet: mine && !visitors(mine) ? [mine.hex!] : [],
    }, this.cam, w, h, dpr, Date.now(), this.isCalm(), each);
    if (asLand) this.ground.weather(ctx, view, this.cam, w, h, Date.now(), this.isCalm());
    const names: (() => void)[] = []; // over the buildings of the next row
    each((hex, x, y) => {
      if (asLand && this.selected >= 0 && size > 12) {
        outline(x, y, size);
        ctx.strokeStyle = 'rgba(200,215,230,0.13)';
        ctx.lineWidth = 1;
        ctx.stroke();
      }
      if (land?.has(hex) && !built.has(hex) && !centres.has(hex)) {
        outline(x, y, size * 0.98);
        ctx.fillStyle = open?.has(hex) ? 'rgba(76,201,192,0.2)' : 'rgba(91,189,134,0.08)';
        ctx.fill();
        ctx.strokeStyle = 'rgba(143,240,183,0.32)';
        ctx.lineWidth = 1;
        ctx.stroke();
      }
      const f = v.features[hex];
      const ruin = ruined.get(hex);
      if (ruin === 'hub') ring(x, y, v.ruins!.some((r) => r.hex === hex && r.mine) ? '#e5a445' : '#64768c', 2);
      else if (ruin && ruin !== 'road') glyph(x, y, '×', '#8a94a3', 0.9);
      const bare = !built.has(hex) || hex === this.selected || hex === this.moving;
      if (bare && f?.fertile) glyph(x - size * 0.45, y + size * 0.3, '♣', '#8fdc8a', 0.55);
      if (bare && f?.vent) glyph(x + size * 0.45, y + size * 0.3, '▲', '#ff9a5c', 0.5);
      if (bare && f?.deposit) {
        ctx.fillStyle = RESOURCES[f.deposit.resourceId].color;
        ctx.strokeStyle = 'rgba(6,9,14,0.8)';
        ctx.lineWidth = 1;
        for (let i = 0; i < f.deposit.size; i++) {
          ctx.beginPath();
          ctx.arc(x + (i - (f.deposit.size - 1) / 2) * size * 0.4, y - size * 0.48, size * 0.16, 0, Math.PI * 2);
          ctx.fill();
          ctx.stroke();
        }
      }
      if (bare && f?.site) glyph(x, y + size * 0.08, f.site === 'signal' ? '?' : f.site === 'vault' ? '◆' : f.site === 'way' || CREW_PLACES[f.site]?.leads ? '▼' : '!', f.used ? '#64768c' : '#ffd98a', 0.9);
      const town = centres.get(hex);
      if (town) {
        ring(x, y, town.mine ? '#5bbd86' : '#c78bd8', 2.5);
        if (size > 16 && !town.mine) names.push(() => glyph(x, y + size * 1.15, town.name ?? town.owner, '#e6edf3', 0.5));
      }
      if (places?.has(hex) || planned?.has(hex)) {
        outline(x, y, size * 0.96);
        ctx.fillStyle = planned?.has(hex) ? 'rgba(229,164,69,0.45)' : 'rgba(76,201,192,0.3)';
        ctx.fill();
      }
      if (border?.has(hex)) ring(x, y, 'rgba(229,164,69,0.5)', 1.5);
      if (path.has(hex)) {
        ctx.beginPath();
        ctx.arc(x, y, size * 0.17, 0, Math.PI * 2);
        ctx.fillStyle = '#e6edf3';
        ctx.fill();
      }
      if (e && hex === e.landing) ring(x, y, '#4cc9c0', 2);
      if (e?.camps?.includes(hex) && hex !== e.hex) tent(x, y);
      if (hex === this.moving) ring(x, y, '#e5a445', 3);
      if (hex === this.selected && built.get(hex) !== 'project' && built.get(hex) !== 'port') ring(x, y, '#ffffff', 2.5);
      if (e && hex === e.hex) {
        rover(x, y);
        if (e.crew) people(x, y);
      }
    });
    for (const write of names) write();
    if ((v.regions?.length ?? 0) < 2 || size > 22) return;
    // Names of the regions, on the way to one.
    const turn = SQRT3 * v.width;
    const px = Math.max(10, Math.min(15, size * 1.2));
    ctx.font = `700 ${px}px Inter, system-ui, sans-serif`;
    v.regions!.forEach((r, i) => {
      const at = this.middle(v, i);
      const y = (at.y - this.cam.y) * size + h / 2;
      for (let x = (at.x - this.cam.x - Math.ceil((at.x - this.cam.x + w / 2 / size) / turn) * turn) * size + w / 2; x < w + 60; x += turn * size) {
        if (x < -60) continue;
        ctx.lineWidth = 3;
        ctx.strokeStyle = 'rgba(6,9,14,0.8)';
        ctx.strokeText(r.name, x, y);
        ctx.fillStyle = 'rgba(230,237,243,0.85)';
        ctx.fillText(r.name, x, y);
      }
    });
  }
}

/** Rock, floor and slow ground. */
const CAVE_COLORS: Record<string, [string, string, string]> = {
  cave: ['#1a2532', '#43566e', '#5a4f41'],
  mine: ['#241d15', '#5c4f3d', '#4b5c34'],
  tube: ['#2a1612', '#5c3d35', '#a0441f'],
  hall: ['#12262a', '#2d5a5e', '#2d5a5e'],
};
const CAVE_MARKS: Record<string, [string, string]> = {
  f: ['!', '#ffd98a'], a: ['+', '#7fe3dc'], c: ['●', '#4cc9c0'], X: ['◆', '#e5a445'], D: ['▮', '#ff9d92'], E: ['▲', '#8ff0b7'], '>': ['▼', '#e6edf3'],
};

const LEGEND = `<details class="co-fold vw-planet-legend" data-keep="key"><summary class="vw-row"><span class="vw-row-ico">${icon('ui_list')}</span><span class="vw-row-text"><strong>Map key</strong></span>${icon('ui_down')}</summary>
  <div>${TERRAIN.map((t) => `<span><i style="background:${t.color}"></i>${escapeHtml(t.name)} (${t.cost})</span>`).join('')}</div>
  <p class="vw-muted-note">The number is the rover power each hex takes. Coloured dots are ore deposits, ▲ heat vents, ♣ fertile soil, ? a signal, ! a known site, ▼ a way down for a crew, ◆ a vault. A green ring is your colony's Hub, a violet one somebody else's. Dim buildings are ruins, with a grey ring where the Hub was, or an amber one if they are yours to settle again. Faded ground has been scanned but not explored.</p></details>`;
