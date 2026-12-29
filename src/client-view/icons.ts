import { RESOURCE_LIST } from '../sim-core/catalog';
import type { ModuleDef } from '../sim-core/types';
import type { Art } from './art/art';
import type { ObjectKind } from './art/shaders';

/** Line drawings in a 24 by 24 box. The same strings serve as icons and, for ore and hulls, stand in for the pictures. */
const LINES: Record<string, string> = {
  drive: '<path d="M3 12h7M5 8h5M5 16h5"/><path d="M11 5l9 7-9 7 3-7z"/>',
  tank: '<rect x="7" y="4" width="10" height="16" rx="4"/><path d="M7 13h10M10 2h4M10 16.5h4"/>',
  scanner: '<path d="M4 20a16 16 0 0 1 16-16M8.5 20A11.5 11.5 0 0 1 20 8.5M13 20a7 7 0 0 1 7-7"/><circle cx="18.5" cy="18.5" r="1.6"/>',
  shield: '<path d="M12 3l8 3v6c0 4.5-3.200 7.5-8 9-4.8-1.5-8-4.5-8-9V6z"/><path d="M12 7v10"/>',
  mining: '<path d="M3 5l7 3 2 4-4-2zM12 12l4 4"/><path d="M14 20l2-4 5 1-1 4zM17 11v2M12 17l1.5-.5"/>',
  autocannon: '<path d="M3 9h7v6H3zM10 10.5h11M10 13.5h11M5 15v4h3v-4"/>',
  railgun: '<path d="M3 8h18M3 16h18M6 8v8M11 8v8M16 8v8"/><path d="M3 12h18"/>',
  lance: '<path d="M3 8l6 4-6 4z"/><path d="M9 12h12M17 9l4 3-4 3"/>',
  missiles: '<path d="M4 7h10l4 2-4 2H4zM8 14h9l4 2-4 2H8z"/><path d="M4 7L2 5.5M4 11l-2 1.5M8 14l-2-1.5M8 18l-2 1.5"/>',
  data: '<rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 3v3M12 3v3M15 3v3M9 18v3M12 18v3M15 18v3M3 9h3M3 12h3M3 15h3M18 9h3M18 12h3M18 15h3M10 10h4v4h-4z"/>',
  ore: '<path d="M8 4l8 1 4 6-3 8-8 1-5-6 1-6z"/><path d="M8 4l3 7-7 3M11 11l9 0M11 11l-2 9"/>',
  relic: '<circle cx="12" cy="12" r="8.5"/><path d="M12 6l4 6-4 6-4-6z"/>',
  hive_core: '<path d="M12 3l7.8 4.5v9L12 21l-7.8-4.5v-9z"/><circle cx="12" cy="12" r="3.5"/>',
  hull: '<path d="M12 2l3 9 6 6-6 .5L12 21l-3-3.5L3 17l6-6z"/>',
};

const TIER_COLORS = ['#a9bccf', '#a9bccf', '#4cc9c0', '#e5a445', '#e06fa8'];
const SHIP_COLOR = '#4cc9c0';

/** Things with a picture of their own: its kind, colour, heading and tilt. */
const PORTRAITS: Record<string, [ObjectKind, string, number, number]> = {
  ...Object.fromEntries((['vesper', 'kestrel', 'aegis', 'meridian'] as const).map((k) => [k, [k, SHIP_COLOR, -0.6, 0.55]])),
  hauler: ['hauler', '#e5a445', -0.6, 0.55],
};
const DRAWN: Record<string, [string, string]> = {};
for (const res of RESOURCE_LIST) {
  const data = res.id.startsWith('data');
  DRAWN[res.id] = [LINES[res.id] ?? (data ? LINES.data : LINES.ore), res.color];
  if (!data) PORTRAITS[res.id] = [res.id as ObjectKind, res.color, 0.5, 0.5];
}
for (const hull of ['vesper', 'kestrel', 'aegis', 'meridian', 'hauler']) DRAWN[hull] = [LINES.hull, SHIP_COLOR];
for (const kind of ['drive', 'tank', 'scanner', 'shield', 'mining', 'autocannon', 'railgun', 'lance', 'missiles']) {
  for (let tier = 1; tier <= 4; tier++) DRAWN[`${kind}-${tier}`] = [LINES[kind], TIER_COLORS[tier]];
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
export const FLEET_ICONS = { miner: 'kestrel', hauler: 'hauler', escort: 'vesper' } as const;

const rule = (name: string, url: string) => `.vw-ico-${name}{background-image:url("${url}")}`;

/** Puts every icon into one stylesheet, and swaps in the pictures of ships and ore as they are drawn. */
export class IconSheet {
  private readonly pictures = document.createElement('style');
  private waiting = Object.keys(PORTRAITS);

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
    const name = this.waiting[0];
    if (!name || !art.works) return;
    const picture = art.portrait(...PORTRAITS[name]);
    if (!picture) return;
    this.waiting.shift();
    this.pictures.append(rule(name, picture.toDataURL()), '\n');
  }
}
