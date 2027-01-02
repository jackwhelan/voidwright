import { isMade, RESOURCE_LIST } from '../sim-core/catalog';
import { GRID_TILE_LIST } from '../sim-core/phase1-catalog';
import type { GridTileType, ModuleDef } from '../sim-core/types';
import type { Art } from './art/art';
import type { ObjectKind } from './art/shaders';
import { HUNTER_KINDS } from './art/hunter-hulls';

/** Line drawings in a 24 by 24 box. The same strings serve as icons and, for ore and hulls, stand in for the pictures. */
const LINES: Record<string, string> = {
  drive: '<path d="M3 12h7M5 8h5M5 16h5"/><path d="M11 5l9 7-9 7 3-7z"/>',
  tank: '<rect x="7" y="4" width="10" height="16" rx="4"/><path d="M7 13h10M10 2h4M10 16.5h4"/>',
  scanner: '<path d="M4 20a16 16 0 0 1 16-16M8.5 20A11.5 11.5 0 0 1 20 8.5M13 20a7 7 0 0 1 7-7"/><circle cx="18.5" cy="18.5" r="1.6"/>',
  shield: '<path d="M12 3l8 3v6c0 4.5-3.2 7.5-8 9-4.8-1.5-8-4.5-8-9V6z"/><path d="M12 7v10"/>',
  mining: '<path d="M3 5l7 3 2 4-4-2zM12 12l4 4"/><path d="M14 20l2-4 5 1-1 4zM17 11v2M12 17l1.5-.5"/>',
  autocannon: '<path d="M3 9h7v6H3zM10 10.5h11M10 13.5h11M5 15v4h3v-4"/>',
  railgun: '<path d="M3 8h18M3 16h18M6 8v8M11 8v8M16 8v8"/><path d="M3 12h18"/>',
  lance: '<path d="M3 8l6 4-6 4z"/><path d="M9 12h12M17 9l4 3-4 3"/>',
  missiles: '<path d="M4 7h10l4 2-4 2H4zM8 14h9l4 2-4 2H8z"/><path d="M4 7L2 5.5M4 11l-2 1.5M8 14l-2-1.5M8 18l-2 1.5"/>',
  hold: '<rect x="3" y="6" width="18" height="12" rx="1.5"/><path d="M9 6v12M15 6v12M3 12h18"/>',
  armour: '<path d="M4 5h16v5H4zM4 12h7v7H4zM13 12h7v7h-7z"/><path d="M7 7.5h2M15 7.5h2M7 15.5h1M16 15.5h1"/>',
  booster: '<circle cx="12" cy="12" r="3"/><path d="M12 3a9 9 0 0 1 9 9M12 21a9 9 0 0 1-9-9M12 6.5a5.5 5.5 0 0 1 5.5 5.5M12 17.5A5.5 5.5 0 0 1 6.5 12"/>',
  thrusters: '<path d="M8 4h8v6l2 4H6l2-4z"/><path d="M8.5 17v3M12 17v5M15.5 17v3"/>',
  ward: '<path d="M12 2.5l8 4.7v9.6l-8 4.7-8-4.7V7.2z"/><circle cx="12" cy="12" r="4.2"/><path d="M12 2.5v5.3M12 16.2v5.3M4 7.2l4.4 2.6M15.6 14.2l4.4 2.6M20 7.2l-4.4 2.6M8.4 14.2L4 16.8"/>',
  data: '<rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 3v3M12 3v3M15 3v3M9 18v3M12 18v3M15 18v3M3 9h3M3 12h3M3 15h3M18 9h3M18 12h3M18 15h3M10 10h4v4h-4z"/>',
  ore: '<path d="M8 4l8 1 4 6-3 8-8 1-5-6 1-6z"/><path d="M8 4l3 7-7 3M11 11l9 0M11 11l-2 9"/>',
  relic: '<circle cx="12" cy="12" r="8.5"/><path d="M12 6l4 6-4 6-4-6z"/>',
  hive_core: '<path d="M12 3l7.8 4.5v9L12 21l-7.8-4.5v-9z"/><circle cx="12" cy="12" r="3.5"/>',
  medicine: '<rect x="4" y="8" width="16" height="12" rx="2"/><path d="M9 8V5h6v3M12 11v6M9 14h6"/>',
  luxuries: '<path d="M7 4h10l4 6-9 10L3 10z"/><path d="M3 10h18M9 10l3 10 3-10"/>',
  biosample: '<path d="M9 3h6M10 3v6L5 18.5A1.7 1.7 0 0 0 6.5 21h11a1.7 1.7 0 0 0 1.5-2.5L14 9V3"/><path d="M7.5 15h9"/><circle cx="11" cy="18" r=".8"/>',
  refined: '<path d="M3 16l3-6h12l3 6zM3 16v3h18v-3M7 10l2-4h6l2 4"/>',
  component: '<rect x="5" y="5" width="14" height="14" rx="2"/><circle cx="12" cy="12" r="3.5"/><path d="M5 9H2M5 15H2M22 9h-3M22 15h-3"/>',
  supply: '<path d="M5 10h14l-1.5 10h-11z"/><path d="M8 10a4 4 0 0 1 8 0M12 13v4M10 15h4"/>',
  gear: '<path d="M4 7l8-4 8 4v10l-8 4-8-4z"/><path d="M4 7l8 4 8-4M12 11v10"/>',
  hull: '<path d="M12 2l3 9 6 6-6 .5L12 21l-3-3.5L3 17l6-6z"/>',
};

const TIER_COLORS = ['#a9bccf', '#a9bccf', '#4cc9c0', '#e5a445', '#e06fa8'];
const SHIP_COLOR = '#4cc9c0';

/** Things with a picture of their own: its kind, colour, heading and tilt, and how far it reaches if it needs more room. */
const PORTRAITS: Record<string, [ObjectKind, string, number, number, number?]> = {
  ...Object.fromEntries((['vesper', 'kestrel', 'aegis', 'meridian'] as const).map((k) => [k, [k, SHIP_COLOR, -0.6, 0.55]])),
  freighter: ['freighter', '#e5a445', -0.6, 0.55],
  halberd: ['halberd', SHIP_COLOR, -0.6, 0.55],
  auger: ['auger', SHIP_COLOR, -0.6, 0.55, 1.5],
  rampart: ['rampart', SHIP_COLOR, -0.6, 0.55, 1.5],
  caravan: ['caravan', SHIP_COLOR, -0.6, 0.55, 1.5],
  monolith: ['monolith', SHIP_COLOR, -0.6, 0.55, 1.5],
  haven: ['haven', SHIP_COLOR, -0.6, 0.55, 1.5],
  leviathan: ['leviathan', SHIP_COLOR, -0.6, 0.55, 1.5],
};
const DRAWN: Record<string, [string, string]> = {};
for (const res of RESOURCE_LIST) {
  const data = res.id.startsWith('data');
  DRAWN[res.id] = [LINES[res.id] ?? (data ? LINES.data : (LINES[res.group] ?? LINES.ore)), res.color];
  if (!data && !isMade(res)) PORTRAITS[res.id] = [res.id as ObjectKind, res.color, 0.5, 0.5];
}
for (const hull of ['vesper', 'kestrel', 'aegis', 'meridian', 'freighter', 'halberd', 'auger', 'rampart', 'caravan', 'monolith', 'haven', 'leviathan']) DRAWN[hull] = [LINES.hull, SHIP_COLOR];
for (const kind of ['drive', 'tank', 'scanner', 'shield', 'mining', 'autocannon', 'railgun', 'lance', 'missiles', 'hold', 'armour', 'booster', 'thrusters', 'ward']) {
  for (let tier = 1; tier <= 4; tier++) DRAWN[`${kind}-${tier}`] = [LINES[kind], TIER_COLORS[tier]];
}


const TILE_LINES: Record<GridTileType, string> = {
  core: '<circle cx="12" cy="12" r="6"/><circle cx="12" cy="12" r="2"/><path d="M12 2v4M12 18v4M2 12h4M18 12h4"/>',
  reactor: '<circle cx="12" cy="12" r="8.5"/><path d="M13.5 5l-5 8h3.5l-1.5 6 5-8H12z"/>',
  relay: '<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="4.5" stroke-dasharray="3 2"/><circle cx="12" cy="12" r="1"/>',
  vault: '<path d="M3 5h8v14H3zM13 5h8v14h-8zM3 9.5h8M3 14.5h8M13 9.5h8M13 14.5h8"/>',
  market: '<path d="M4 10l2-6h12l2 6zM5 10v10h14V10M10 20v-6h4v6"/>',
  shield: '<path d="M12 3l8 3v6c0 4.5-3.2 7.5-8 9-4.8-1.5-8-4.5-8-9V6z"/>',
  turret: '<circle cx="12" cy="15" r="5.5"/><path d="M10.5 10V2M13.5 10V2"/>',
  shipyard: '<path d="M3 4h18M3 20h18M7 4v16M17 4v16"/><path d="M12 7l3 9-3-1.5L9 16z"/>',
  refinery: '<path d="M4 21V11l5 3v-3l5 3V4h5v17z"/><path d="M8 17.5h2M13 17.5h2M16.5 4V2"/>',
  assembly: '<path d="M3 20h18M6 20v-4h6v4"/><path d="M17 20v-8l-6-6-4 3M11 6l2-3"/><circle cx="17" cy="11" r="1.6"/>',
  dry_dock: '<path d="M2 5h20M2 19h20M5 5v14M12 5v3M12 16v3M19 5v14"/><path d="M7 12l2.5-3h6l3 3-3 3h-6z"/>',
  great_slip: '<path d="M1.5 3h21M1.5 21h21M4 3v18M12 3v4M12 17v4M20 3v18"/><path d="M6 12l3-4.500h6L19 12l-4 4.500H9z"/>',
  lab: '<path d="M9 3h6M10 3v6l-5.5 9.5A1.7 1.7 0 0 0 6 21h12a1.7 1.7 0 0 0 1.5-2.5L14 9V3M7.5 15h9"/>',
};
/** Signs for buttons and lines of the menus, as `ui_name`. */
const SIGNS: Record<string, [string, string?]> = {
  fuel: ['<rect x="7" y="5" width="10" height="16" rx="3"/><path d="M10 5V2.5h4V5M7 13h10"/>', '#4cc9c0'],
  hold: ['<rect x="3" y="6" width="18" height="12" rx="1.5"/><path d="M9 6v12M15 6v12M3 12h18"/>'],
  repair: ['<path d="M20 6.5a5 5 0 0 1-6.6 5.8L7 18.7a2.1 2.1 0 0 1-3-3l6.4-6.4A5 5 0 0 1 16.5 3l-2.8 3.2 2.1 2.1z"/>', '#e5a445'],
  jobs: ['<rect x="3.5" y="7" width="17" height="12.5" rx="2"/><path d="M9 7V4.5h6V7M3.5 12.5h17M12 11v3"/>', '#5bbd86'],
  market: [TILE_LINES.market, '#e5a445'],
  workshop: [TILE_LINES.assembly, '#b79ae8'],
  shipyard: [TILE_LINES.shipyard, '#79a8dc'],
  shield: [TILE_LINES.shield],
  armour: ['<path d="M4 5h16v5H4zM4 12h7v7H4zM13 12h7v7h-7z"/>', '#e5a445'],
  ship: [LINES.hull, '#4cc9c0'],
  research: [TILE_LINES.lab, '#4cc9c0'],
  station: [TILE_LINES.core, '#4cc9c0'],
  colony: ['<path d="M3 20h18M5 20v-9h5v9M10 20V5h6v15M16 20v-7h3v7M12.5 9h1M12.5 13h1M7 14h1"/>', '#5bbd86'],
  planet: ['<circle cx="12" cy="12" r="6.5"/><path d="M17.5 8.500c3-.5 4.5 0 4.5 1 0 2-5 4.5-11 6s-9 1-9 0c0-1 1.5-2.2 4-3.5"/>', '#79a8dc'],
  fleet: ['<path d="M12 3l3 8-3-1.500L9 11zM6 12l3 8-3-1.500L3 20zM18 12l3 8-3-1.5-3 1.500z"/>', '#4cc9c0'],
  monument: ['<path d="M9.5 20L11 5l1-2 1 2 1.5 15M6 20h12"/>', '#e5a445'],
  crew: ['<circle cx="12" cy="8" r="4"/><path d="M4.5 20c0-4 3-6.5 7.5-6.500s7.5 2.5 7.5 6.5"/>', '#e5a445'],
  people: ['<circle cx="9" cy="8" r="3.2"/><path d="M3 19c0-3.5 2.5-5.5 6-5.500s6 2 6 5.500M16 5.200a3 3 0 0 1 0 5.600M17.5 14c2.3.7 3.5 2.5 3.5 5"/>', '#5bbd86'],
  supplies: [LINES.supply, '#e5a445'],
  flag: ['<path d="M6 21V4M6 5h12l-3 4 3 4H6"/>', '#e5a445'],
  scan: ['<circle cx="12" cy="12" r="2.5"/><path d="M6.8 6.800a7.4 7.4 0 0 0 0 10.400M17.2 6.800a7.4 7.4 0 0 1 0 10.4"/>', '#e5a445'],
  settings: ['<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>'],
  speed: ['<path d="M4 6l7 6-7 6zM13 6l7 6-7 6z"/>'],
  pause: ['<path d="M8 5v14M16 5v14"/>'],
  play: ['<path d="M7 4l12 8-12 8z"/>', '#e5a445'],
  chat: ['<path d="M4 5h16v11H11l-5 4v-4H4z"/>'],
  list: ['<path d="M8 6h12M8 12h12M8 18h12M4 6h.1M4 12h.1M4 18h.1"/>'],
  undock: ['<path d="M5 20h14M12 16V4M7 9l5-5 5 5"/>', '#e5a445'],
  parts: ['<path d="M12 3l7.800 4.500v9L12 21l-7.800-4.500v-9z"/><circle cx="12" cy="12" r="3.2"/>', '#4cc9c0'],
  tune: ['<path d="M6 4v16M12 4v16M18 4v16"/><circle cx="6" cy="9" r="2.2"/><circle cx="12" cy="15" r="2.2"/><circle cx="18" cy="8" r="2.2"/>', '#b79ae8'],
  check: ['<path d="M5 12.500l4.5 4.500L19 7.5"/>', '#5bbd86'],
  lock: ['<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>', '#7f93a8'],
  hunter: ['<path d="M12 4c-5 0-8 3.500-8 8 0 2.500 1.500 4 3 5v3h10v-3c1.500-1 3-2.500 3-5 0-4.500-3-8-8-8z"/><path d="M7.5 10.500l3 2M16.500 10.500l-3 2M10 20v-2.500M14 20v-2.500"/>', '#ff8a5c'],
  comet: ['<circle cx="8" cy="16" r="4"/><path d="M11.5 12.5L20 4M8 9l6-6M15 16l6-6"/>', '#a8e6ff'],
  next: ['<path d="M9 6l6 6-6 6"/>', '#7f93a8'],
  down: ['<path d="M6 9l6 6 6-6"/>', '#7f93a8'],
  back: ['<path d="M15 5l-7 7 7 7"/>', '#e6edf3'],
  close: ['<path d="M6 6l12 12M18 6L6 18"/>', '#e6edf3'],
  more: ['<path d="M6 12h.1M12 12h.1M18 12h.1" stroke-width="2.6"/>', '#e6edf3'],
  menu: ['<path d="M4 7h16M4 12h16M4 17h16"/>', '#e6edf3'],
};
for (const [name, [path, color]] of Object.entries(SIGNS)) DRAWN[`ui_${name}`] = [path, color ?? '#a9bccf'];
for (const t of GRID_TILE_LIST) {
  DRAWN[`st_${t.type}`] = [TILE_LINES[t.type], t.color];
}

export function hasIcon(name: string): boolean {
  return name in DRAWN;
}

/** Goods and ships by id, modules by `moduleIcon`. Its name always stands beside it, so screen readers skip it. */
export function icon(name: string, size: 'sm' | 'md' | 'lg' = 'sm'): string {
  return `<i class="vw-ico vw-ico-${size} vw-ico-${name}" aria-hidden="true"></i>`;
}

export function moduleIcon(m: ModuleDef): string {
  return icon(`${m.weaponType ?? m.slot}-${Math.min(4, m.tier)}`, 'md');
}

/** Automated ships look like the hull they are drawn as in space. */
export const FLEET_ICONS = { miner: 'kestrel', hauler: 'freighter', escort: 'vesper' } as const;

const rule = (name: string, url: string) => `.vw-ico-${name}{background-image:url("${url}")}`;

/** Puts every icon into one stylesheet, and swaps in the pictures of ships and ore as they are drawn. */
export class IconSheet {
  private readonly pictures = document.createElement('style');
  private waiting = Object.keys(PORTRAITS);
  /** Drawn only once the station builder is open, as most sessions never need them. */
  private tiles = [...GRID_TILE_LIST];
  /** The same for hunters, each once it is on a page. */
  private hunters = [...HUNTER_KINDS];

  constructor() {
    const lines = document.createElement('style');
    lines.textContent = Object.entries(DRAWN)
      .map(([name, [path, color]]) =>
        rule(name, `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="${color}" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round">${path}</svg>`)}`),
      )
      .join('\n');
    document.head.append(lines, this.pictures);
  }

  /** Call every frame. It asks for one picture at a time, so the view of space comes first. */
  update(art: Art): void {
    if (!art.works) return;
    const name = this.waiting[0];
    const hunter = this.hunters.find((kind) => document.querySelector(`.vw-ico-${kind}`));
    if (hunter) {
      const picture = art.portrait(hunter, '#e05a4f', -0.5, 0.4, 1.5, 256);
      if (!picture) return;
      this.hunters.splice(this.hunters.indexOf(hunter), 1);
      return this.pictures.append(rule(hunter, picture.toDataURL()), '\n');
    }
    if (!name) return this.updateTiles(art);
    const picture = art.portrait(...PORTRAITS[name]);
    if (!picture) return;
    this.waiting.shift();
    this.pictures.append(rule(name, picture.toDataURL()), '\n');
  }

  private updateTiles(art: Art): void {
    const tile = this.tiles[0];
    if (!tile || !document.querySelector('.vw-builder-top')) return;
    const picture = art.portrait(`st_${tile.type}`, tile.color, 0, 0.5, 1.12);
    const gun = tile.type === 'turret' ? art.portrait('st_gun', tile.color, -0.7, 0.5, 1.12) : null;
    if (!picture || (tile.type === 'turret' && !gun)) return;
    this.tiles.shift();
    if (gun) picture.getContext('2d')!.drawImage(gun, -8, 0);
    this.pictures.append(rule(`st_${tile.type}`, picture.toDataURL()), '\n');
  }
}
