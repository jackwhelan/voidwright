import { RESOURCES } from '../sim-core/catalog';
import { RULES } from '../sim-core/rules';
import { EXPLORED, KNOW_DEPOSITS, KNOW_SITES, KNOW_TERRAIN, type Expedition, type SurfaceView } from '../sim-core/expedition';
import { researchBonus, researchEffect } from '../sim-core/research';
import { getSettlementCost } from '../sim-core/phase1-catalog';
import {
  findPath,
  getWorldNote,
  hexDistance,
  hexesWithin,
  hexNeighbors,
  PLANET_RULES,
  settlementBonus,
  SITES,
  TERRAIN,
  TERRAIN_BY_CHAR,
  TRAITS,
  type VaultState,
} from '../sim-core/planets';
import type { OutpostState, PlanetBody, ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { orbitPlanet } from './renderer';
import type { Art } from './art/art';
import { Ground, isUnexplored } from './art/ground';

const SQRT3 = Math.sqrt(3);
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
const btn = (act: string, label: string, kind = 'ghost', disabled = false, title = '') =>
  `<button type="button" class="vw-btn vw-btn-xs vw-btn-${kind}" data-pl="${act}" ${disabled ? 'disabled' : ''} ${title ? `title="${escapeHtml(title)}"` : ''}>${escapeHtml(label)}</button>`;

/** "Cold, thin air" and so on, in the units people know. */
export function describePlanet(snap: SimStateSnapshot, planetId: string): string {
  const info = snap.planetInfo?.[planetId];
  if (!info) return '';
  const cells: [string, string][] = [
    ['WORLD', info.world],
    ['GRAVITY', `${(info.gravity / 100).toFixed(2)} g`],
    ['TEMPERATURE', `${info.temperature} °C`],
    ['AIR', info.atmosphere],
    ['HABITABILITY', `${info.habitability}%`],
    ['RADIATION', ['none', 'low', 'high', 'severe'][info.radiation]],
  ];
  const traits = info.traits
    .map((id) => `<span class="vw-tag" title="${escapeHtml(TRAITS[id].text)}">${escapeHtml(TRAITS[id].name)}</span>`)
    .join(' ');
  const hidden = info.hiddenTraits > 0 ? `<span class="vw-tag tag-warn">${info.hiddenTraits} more to find</span>` : '';
  return `<div class="vw-kv-grid">${cells.map(([k, v]) => `<div><div class="vw-kv-label">${k}</div>${escapeHtml(v)}</div>`).join('')}</div>
    <div class="vw-btn-row">${traits} ${hidden}</div>`;
}

/** One planet from above: scans, the rover, vaults and settling. */
export class PlanetScreen {
  private planetId: string | null = null;
  private selected = -1;
  private route: number[] = [];
  private expected = -1; // the hex the rover was told to go to
  private confirmRecall = false;
  private lastKey = '';
  private lastRoverHex = -1;
  private fitted = ''; // the map the zoom was last set for
  private cam = { x: 0, y: 0, size: 18 };
  private pointers = new Map<number, { x: number; y: number }>();
  private dragged = false;
  private drawnAt = 0;
  private wasLand = false;
  private planned: { tiles: string; from: number; to: number; way: ReturnType<typeof findPath> } | null = null;
  private readonly ground: Ground;

  constructor(
    private readonly getSnapshot: () => SimStateSnapshot,
    private readonly dispatch: (cmd: SimCommand) => void,
    private readonly art: Art,
    private readonly isCalm: () => boolean,
  ) {
    this.ground = new Ground(art);
    this.el('btn-close-planet').addEventListener('click', () => this.close());
    this.el('planet-panel').addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-pl]');
      if (b && !b.disabled) this.act(b.dataset.pl!);
    });
    this.bindCanvas();
    window.addEventListener('resize', () => this.isOpen && this.draw());
  }

  get isOpen(): boolean {
    return this.planetId !== null;
  }

  open(planetId: string): void {
    this.planetId = planetId;
    this.selected = -1;
    this.route = [];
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
    const key = JSON.stringify([
      view, snap.expedition, snap.planetInfo?.[planet.id], this.selected, this.route.length, this.confirmRecall, op?.hex, op?.tier,
      this.inRange(snap, planet), Math.floor(snap.player.credits / 50), snap.unlockedResearch.length, snap.events[0]?.id,
      this.el('planet-canvas').clientWidth, this.el('planet-canvas').clientHeight,
    ]);
    if (key === this.lastKey) return;
    this.lastKey = key;
    const rover = this.rover(snap);
    const map = rover?.vault ?? view;
    const shape = map ? `${map.width}x${map.height}` : '';
    if (map && shape !== this.fitted) {
      this.fit(map.width, map.height);
      this.fitted = shape;
    }
    if (view && rover && !rover.vault && rover.hex !== this.lastRoverHex) this.centerOn(rover.hex, view.width);
    this.lastRoverHex = rover?.hex ?? -1;
    this.el('planet-title').textContent = planet.name;
    this.el('planet-sub').textContent = getWorldNote(snap.planetInfo?.[planet.id]?.world ?? planet.classification);
    const panel = this.el('planet-panel');
    const scroll = panel.scrollTop;
    panel.innerHTML = this.panelHtml(snap, planet, view, op);
    panel.scrollTop = scroll;
    this.draw();
  }

  /** Called every frame, before new pictures are drawn. Moves the water, the weather and the night. */
  animate(now: number): void {
    if (!this.isOpen) return;
    const works = this.ground.works;
    // When the quality drops, the last frame must not stay on screen.
    if (works === this.wasLand && (!works || this.rover(this.getSnapshot())?.vault || now - this.drawnAt < (this.art.quality === 'high' ? 28 : 60))) return;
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
    return snap.expedition?.planetId === this.planetId ? snap.expedition : null;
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
    if (e.hex !== this.expected) return;
    this.expected = this.route.shift()!;
    this.dispatch({ type: 'MOVE_ROVER', hex: this.expected });
  }

  private plan(v: SurfaceView, from: number, to: number) {
    // Asked for in every drawn frame, so the last answer is kept.
    if (this.planned?.tiles !== v.tiles || this.planned.from !== from || this.planned.to !== to) {
      this.planned = { tiles: v.tiles, from, to, way: findPath(v.width, v.height, from, to, (h) => ground(v.tiles[h]).cost) };
    }
    return this.planned.way;
  }

  private act(what: string): void {
    const snap = this.getSnapshot();
    const id = this.planetId!;
    const e = this.rover(snap);
    const v = this.view(snap);
    const [act, a, b] = what.split(':');
    if (act !== 'recall') this.confirmRecall = false;
    switch (act) {
      case 'approach':
        this.dispatch(orbitPlanet(snap, id));
        break;
      case 'scan':
        this.dispatch({ type: 'SURVEY_PLANET', planetId: id });
        break;
      case 'pass':
        this.dispatch({ type: 'SURVEY_PLANET', planetId: id, focus: a as (typeof FOCUS)[number]['id'], sector: Number(b) });
        break;
      case 'land':
        this.dispatch({ type: 'START_EXPEDITION', planetId: id, hex: this.selected });
        break;
      case 'found':
        this.dispatch({ type: 'FOUND_SETTLEMENT', outpostId: a, hex: this.selected });
        break;
      case 'drive':
      case 'home': {
        const to = act === 'home' ? e?.landing : this.selected;
        const plan = v && e && to !== undefined ? this.plan(v, e.hex, to) : null;
        if (!plan || !e) break;
        this.route = [...plan.path];
        this.expected = e.hex;
        this.selected = -1;
        this.drive(e);
        break;
      }
      case 'stop':
        this.route = [];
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

  private tap(hex: number): void {
    const snap = this.getSnapshot();
    const e = this.rover(snap);
    const v = this.view(snap);
    if (e?.vault) {
      if (!hexNeighbors(e.vault.hex, e.vault.width, e.vault.height, false).includes(hex)) return;
      const powered = e.vault.tiles[hex] === 'D' || e.vault.guards.some((g) => g.hex === hex && !g.disabled);
      this.act(`vault:${powered ? 'power' : 'move'}:${hex}`);
      return;
    }
    if (!v) return;
    // A second tap on the same hex drives there.
    if (e && !e.site && hex === this.selected && hex !== e.hex && !this.route.length) {
      this.act('drive');
      return;
    }
    this.selected = hex;
    this.update(snap);
  }

  // ---- Side panel

  private panelHtml(snap: SimStateSnapshot, planet: PlanetBody, v: SurfaceView | null, op?: OutpostState): string {
    const e = this.rover(snap);
    const news = snap.events
      .slice(0, 2)
      .map((x) => `<div class="vw-planet-news sev-${x.severity}">${escapeHtml(x.message)}</div>`)
      .join('');
    if (!v) return '<p class="vw-muted-note">Contacting the survey array…</p>';
    if (e?.vault) return this.vaultHtml(e, e.vault) + news;
    if (e) return this.roverHtml(v, e) + this.hexHtml(snap, planet, v, op, e) + news;
    return describePlanet(snap, planet.id) + this.surveyHtml(snap, planet, v) + this.hexHtml(snap, planet, v, op, null) + news + LEGEND;
  }

  private surveyHtml(snap: SimStateSnapshot, planet: PlanetBody, v: SurfaceView): string {
    if (!snap.unlockedResearch.includes('survey_probes') && !this.inRange(snap, planet)) {
      return `<div class="vw-card"><div class="vw-card-title">Out of scanning range</div><div class="vw-btn-row">${btn('approach', 'Fly closer', 'accent')}</div></div>`;
    }
    if (v.known[0] === '0') {
      return `<div class="vw-card"><div class="vw-card-title">Nothing known yet</div>
        <p class="vw-muted-note">A rough scan shows where land and liquid lie, so you can pick a landing site.</p>
        <div class="vw-btn-row">${btn('scan', 'Scan the planet', 'accent')}</div></div>`;
    }
    const left = PLANET_RULES.rules.surveyPasses + researchBonus(snap.unlockedResearch, 'scanPasses') - v.passes.length;
    const daysLeft = (v.epoch + 1) * PLANET_RULES.rules.siteDays - Date.now() / 86_400_000;
    const when = daysLeft >= 1 ? `${Math.floor(daysLeft)} d ${Math.floor((daysLeft % 1) * 24)} h` : `${Math.max(1, Math.ceil(daysLeft * 24))} h`;
    const rows = FOCUS.map(
      (f) => `<div class="vw-planet-pass"><div><strong>${f.label}</strong><div class="vw-mono-dim">${f.hint}</div></div><div class="vw-btn-row">${SECTORS.map((s, i) => {
        const done = v.passes.includes(`${f.id}:${i}`);
        return btn(`pass:${f.id}:${i}`, done ? `${s} ✓` : s, 'ghost', done || left <= 0);
      }).join('')}</div></div>`,
    ).join('');
    return `<div class="vw-card"><div class="vw-card-title">Close scans: ${left} left</div>
      <div class="vw-mono-dim">Each also gives ${PLANET_RULES.rules.surveyData} Survey Data. Sites move and scans refill in ${when}.</div>${rows}</div>`;
  }

  private roverHtml(v: SurfaceView, e: Expedition): string {
    const haul = (Object.entries(e.haul) as [ResourceId, number][]).filter(([, n]) => n > 0);
    const volume = haul.reduce((sum, [id, n]) => sum + n * RESOURCES[id].volumePerUnit, 0);
    const back = this.plan(v, e.hex, e.landing)?.cost ?? 0;
    const bar = `<div class="vw-bar-track"><div class="vw-bar-fill ${back > e.power ? 'fill-red' : 'fill-teal'}" style="width:${(100 * e.power) / e.maxPower}%"></div></div>`;
    const status = `<div class="vw-card"><div class="vw-card-head"><div class="vw-card-title">Rover</div><span class="vw-mono-dim">HULL ${'■'.repeat(Math.max(0, e.hull))}${'□'.repeat(Math.max(0, PLANET_RULES.rover.hull - e.hull))}</span></div>
      ${bar}<div class="vw-mono-dim ${back > e.power ? 'text-danger' : ''}">Power ${e.power} / ${e.maxPower} · the way back takes ${back}</div>
      <div class="vw-mono-dim">Haul ${volume.toFixed(1)} / ${PLANET_RULES.rover.capacity} m³${haul.length ? ` · ${haul.map(([id, n]) => `${n} ${RESOURCES[id].shortName}`).join(', ')}` : ''}</div>
      ${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
      <div class="vw-btn-row">${
        this.route.length
          ? btn('stop', 'Stop', 'amber')
          : e.site
            ? ''
            : e.hex === e.landing
              ? btn('end', 'Bring rover aboard', 'accent')
              : `${btn('home', 'Drive back', 'accent')}${btn('recall', this.confirmRecall ? 'Lose the haul?' : 'Emergency recall', this.confirmRecall ? 'danger' : 'ghost')}`
      }</div></div>`;
    if (!e.site) return status;
    if (e.site === 'vault') {
      const cost = PLANET_RULES.vault.entryPower;
      const open = v.features[e.hex]?.used;
      return `${status}<div class="vw-card vw-planet-site"><div class="vw-card-title">Precursor vault</div>
        <p class="vw-muted-note">${open ? 'The core is gone. Someone has been here.' : 'Rooms behind dead doors, and something still moving inside. Whoever reaches the core empties the vault for everyone.'}</p>
        <div class="vw-btn-row">${btn('site:0', `Enter (${cost} power)`, 'amber', open || e.power < cost)}${btn('site:-1', 'Leave it')}</div></div>`;
    }
    const s = SITES[e.site];
    return `${status}<div class="vw-card vw-planet-site"><div class="vw-card-title">${escapeHtml(s.name)}</div><p class="vw-muted-note">${escapeHtml(s.text)}</p>
      <div class="vw-btn-row">${s.choices.map((c, i) => btn(`site:${i}`, c.power ? `${c.label} (${c.power} power)` : c.label, 'amber', e.power < c.power)).join('')}${btn('site:-1', 'Leave it')}</div></div>`;
  }

  private vaultHtml(e: Expedition, vault: VaultState): string {
    const near = hexNeighbors(vault.hex, vault.width, vault.height, false);
    const actions = near
      .map((h) => {
        if (vault.guards.some((g) => g.hex === h && !g.disabled)) return btn(`vault:power:${h}`, 'Overload guard (1 cell)', 'danger', vault.cells < 1);
        if (vault.tiles[h] === 'D') return btn(`vault:power:${h}`, `Power door (${vault.doorCosts[h]})`, 'amber', vault.cells < vault.doorCosts[h]);
        if (vault.tiles[h] === 'O') return btn(`vault:power:${h}`, `Take ${vault.doorCosts[h]} back from door`, 'ghost');
        return '';
      })
      .join('');
    return `<div class="vw-card"><div class="vw-card-head"><div class="vw-card-title">Inside the vault</div><span class="vw-mono-dim">HULL ${'■'.repeat(Math.max(0, e.hull))}${'□'.repeat(Math.max(0, PLANET_RULES.rover.hull - e.hull))}</span></div>
      <div class="vw-kv-grid"><div><div class="vw-kv-label">POWER CELLS</div>${vault.cells}</div><div><div class="vw-kv-label">TURNS LEFT</div>${vault.turnsLeft}</div></div>
      ${e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
      <div class="vw-btn-row">${actions}${btn('vault:wait', 'Wait a turn')}${btn('vault:leave', 'Leave')}</div></div>
      <div class="vw-muted-note"><p>Reach the core <b class="text-amber">◆</b>. Tap a hex beside the rover to move.</p>
      <p>Doors <b class="text-danger">▮</b> need power cells <b class="text-teal">●</b>. A cell can be taken back out of an open door and used on the next one.</p>
      <p>Guards <b class="text-danger">▲</b> move every second turn and ${vault.turnsLeft % 2 ? '<b class="text-danger">will move after your next turn</b>' : 'will rest after your next turn'}. One beside you strikes. They come after you within ${PLANET_RULES.vault.guardSight} hexes.</p></div>`;
  }

  private hexHtml(snap: SimStateSnapshot, planet: PlanetBody, v: SurfaceView, op: OutpostState | undefined, e: Expedition | null): string {
    const hex = this.selected;
    if (hex < 0 || hex >= v.tiles.length) {
      return e && !e.site && !this.route.length ? '<p class="vw-muted-note">Tap a hex to plan a drive there.</p>' : '';
    }
    const t = ground(v.tiles[hex]);
    const bits = bitsAt(v, hex);
    const f = v.features[hex];
    const settled = v.settlements.find((s) => s.hex === hex);
    const notes = [
      f?.deposit && `${RESOURCES[f.deposit.resourceId].name} deposit, ${['small', 'medium', 'large'][f.deposit.size - 1]}`,
      f?.vent && 'heat vent',
      f?.fertile && 'fertile soil',
      f?.site && (f.site === 'signal' ? 'unknown signal' : `${f.site === 'vault' ? 'Precursor vault' : SITES[f.site].name}${f.used ? ' (empty)' : ''}`),
      settled && `${settled.mine ? 'your' : `${settled.owner}'s`} colony`,
      bits & KNOW_DEPOSITS ? '' : 'deposits not scanned',
      bits & KNOW_SITES ? '' : 'signals not scanned',
    ].filter(Boolean);
    let body = '';
    if (e) {
      const there = !e.site && !this.route.length && hex !== e.hex ? this.plan(v, e.hex, hex) : null;
      if (there) {
        const back = this.plan(v, hex, e.landing)?.cost ?? 0;
        const sure = there.path.every((h) => bitsAt(v, h) & KNOW_TERRAIN) ? '' : 'about ';
        const safe = there.cost + back <= e.power;
        body = `<div class="vw-mono-dim ${safe ? '' : 'text-danger'}">Drive there: ${sure}${there.cost} power, then ${back} to get back${safe ? '' : '. You would not make it home.'}</div>
          <div class="vw-btn-row">${btn('drive', 'Drive here', safe ? 'accent' : 'danger')}</div>`;
      }
    } else {
      const canLand = 'rough' in t ? t.rough === 'L' : v.tiles[hex] === 'L';
      const buttons = snap.expedition ? '' : btn('land', canLand ? 'Land rover here' : 'Too rough to land', 'accent', !canLand);
      body = `<div class="vw-btn-row">${buttons}</div>${this.settleHtml(snap, planet, v, op, hex)}`;
    }
    return `<div class="vw-card"><div class="vw-card-title">${escapeHtml(t.name)}${'buildable' in t ? ` <span class="vw-mono-dim">${t.cost} power to cross</span>` : ''}</div>
      ${notes.length ? `<div class="vw-mono-dim">${escapeHtml(notes.join(' · '))}</div>` : ''}${body}</div>`;
  }

  private settleHtml(snap: SimStateSnapshot, _planet: PlanetBody, v: SurfaceView, op: OutpostState | undefined, hex: number): string {
    if (op?.hex !== undefined) return '';
    const near = hexesWithin(hex, PLANET_RULES.settlement.borderRadius, v.width, v.height);
    const bonus = settlementBonus(near.map((h) => ({ char: v.tiles[h], features: v.features[h] })));
    const unknown = near.filter((h) => (bitsAt(v, h) & (KNOW_TERRAIN | KNOW_DEPOSITS)) !== (KNOW_TERRAIN | KNOW_DEPOSITS)).length;
    const worth = `Land around here: output ${bonus.output}%, growth ${bonus.growth}%${unknown ? ` · ${unknown} hexes not scanned` : ''}`;
    const moving = op?.tier === 'colony';
    const { distanceLY } = snap.activeSystem.star;
    const t = TERRAIN_BY_CHAR[v.tiles[hex]];
    const colonies = snap.outposts.filter((o) => o.tier === 'colony').length;
    const cost = op && !moving ? getSettlementCost(op.buildPercent, researchEffect(snap.unlockedResearch, 'buildCost'), colonies, distanceLY) : 0;
    const administration = snap.holdings.nextColony * (1 + distanceLY / RULES.colony.distanceLY);
    const least = PLANET_RULES.settlement.minDistance;
    const why = !op
      ? 'Deploy an outpost on this planet before founding a colony.'
      : !moving && !snap.unlockedResearch.includes('colony_habitats')
        ? 'Research Closed-Loop Colony Domes to found colonies.'
        : !moving && snap.holdings.noRoom
          ? snap.holdings.noRoom
          : !(bitsAt(v, hex) & EXPLORED)
            ? 'Drive a rover past here first.'
            : !t.buildable
              ? 'You cannot build here.'
              : v.settlements.some((s) => hexDistance(s.hex, hex, v.width) < least)
                ? `Settlements must be at least ${least} hexes apart.`
                : snap.player.credits < cost
                  ? `A colony here costs ${cost.toLocaleString()} cr.`
                  : '';
    const keep = [
      !moving && administration > 0 && `Your colony number ${colonies + 1} adds ${Math.round(administration)} cr an hour of administration.`,
      !moving && colonies >= RULES.colony.fullOreCount && `It will dig half as much ore, as every colony after your number ${RULES.colony.fullOreCount} does.`,
    ].filter(Boolean).join(' ');
    return `<div class="vw-mono-dim">${worth}</div>${keep && !why ? `<div class="vw-mono-dim">${keep}</div>` : ''}${
      why ? `<div class="vw-mono-dim">${escapeHtml(why)}</div>` : `<div class="vw-btn-row">${btn(`found:${op!.id}`, moving ? 'Move the colony here (free)' : `Found colony (${cost.toLocaleString()} cr)`, 'amber')}</div>`
    }`;
  }

  // ---- Map

  private fit(width: number, height: number): void {
    const c = this.el('planet-canvas');
    const bySide = c.clientWidth / (SQRT3 * (width + 0.5));
    const byHeight = c.clientHeight / (1.5 * height + 0.5);
    this.cam.size = Math.max(9, Math.min(34, Math.min(bySide, byHeight) * 0.98));
    this.cam.x = (SQRT3 * (width + 0.5)) / 2 - SQRT3 / 2;
    this.cam.y = (1.5 * (height - 1)) / 2;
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
      this.cam.size = Math.max(7, Math.min(60, this.cam.size * factor));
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
    const vault = this.rover(snap)?.vault;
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
    const each = (paint: (hex: number, x: number, y: number) => void) => {
      const left = this.cam.x - w / 2 / size - 1;
      const right = this.cam.x + w / 2 / size + 1;
      for (let row = 0; row < g.height; row++) {
        const y = (1.5 * row - this.cam.y) * size + h / 2;
        if (y < -size || y > h + size) continue;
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

    const v = this.view(snap)!;
    const plan = e && this.selected >= 0 && !e.site && this.selected !== e.hex ? this.plan(v, e.hex, this.selected) : null;
    const path = new Set(this.route.length ? this.route : plan?.path);
    const border = !e && this.selected >= 0 && bitsAt(v, this.selected) & KNOW_TERRAIN
      ? new Set(hexesWithin(this.selected, PLANET_RULES.settlement.borderRadius, v.width, v.height))
      : null;
    const asLand = this.ground.works;
    if (asLand) {
      const info = snap.planetInfo?.[v.planetId];
      const stormy = snap.outposts.find((o) => o.planetId === v.planetId && o.event?.id === 'storm');
      this.ground.paint(ctx, {
        planetId: v.planetId, world: info?.world ?? '', air: info?.atmosphere ?? 'none', width: v.width, height: v.height, tiles: v.tiles,
        known: v.known, towns: v.settlements.map((s) => s.hex), storm: stormy?.hex ?? -1,
      }, this.cam, w, h, dpr, Date.now(), this.isCalm(), each);
    }
    each((hex, x, y) => {
      if (!asLand) {
        fill(x, y, ground(v.tiles[hex]).color);
        if (isUnexplored(v.known, hex)) {
          ctx.fillStyle = 'rgba(8,12,18,0.42)';
          ctx.fill();
        }
      } else if (this.selected >= 0) {
        outline(x, y, size);
        ctx.strokeStyle = 'rgba(200,215,230,0.13)';
        ctx.lineWidth = 1;
        ctx.stroke();
      }
      const f = v.features[hex];
      if (f?.fertile) glyph(x - size * 0.45, y + size * 0.3, '♣', '#8fdc8a', 0.55);
      if (f?.vent) glyph(x + size * 0.45, y + size * 0.3, '▲', '#ff9a5c', 0.5);
      if (f?.deposit) {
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
      if (f?.site) glyph(x, y + size * 0.08, f.site === 'signal' ? '?' : f.site === 'vault' ? '◆' : '!', f.used ? '#64768c' : '#ffd98a', 0.9);
      const town = v.settlements.find((s) => s.hex === hex);
      if (town) {
        ring(x, y, town.mine ? '#5bbd86' : '#c78bd8', 2.5);
        glyph(x, y, '⌂', town.mine ? '#8ff0b7' : '#e2b4ee', 1.1);
        if (size > 16) glyph(x, y + size * 1.15, town.owner, '#e6edf3', 0.5);
      }
      if (border?.has(hex)) ring(x, y, 'rgba(229,164,69,0.5)', 1.5);
      if (path.has(hex)) {
        ctx.beginPath();
        ctx.arc(x, y, size * 0.17, 0, Math.PI * 2);
        ctx.fillStyle = '#e6edf3';
        ctx.fill();
      }
      if (e && hex === e.landing) ring(x, y, '#4cc9c0', 2);
      if (hex === this.selected) ring(x, y, '#ffffff', 2.5);
      if (e && hex === e.hex) rover(x, y);
    });
  }
}

const LEGEND = `<details class="vw-planet-legend"><summary>Map key</summary>
  <div>${TERRAIN.map((t) => `<span><i style="background:${t.color}"></i>${escapeHtml(t.name)} (${t.cost})</span>`).join('')}</div>
  <p class="vw-muted-note">The number is the rover power each hex takes. Coloured dots are ore deposits, ▲ heat vents, ♣ fertile soil, ? a signal, ! a known site, ◆ a vault, ⌂ a colony. Faded ground has been scanned but not explored.</p></details>`;
