import { RESOURCES } from '../sim-core/catalog';
import { portsOn } from '../sim-core/queries';
import type { SimStateSnapshot } from '../sim-core/types';
import { aboardId, docksOf } from './deck-ui';
import { escapeHtml } from './empire-ui';
import { icon } from './icons';
import { vesselSpots } from './renderer';
import { FLEET_NAMES, localFleet, localStructures, planetSpot, selectInSystem, type Action } from './selection';

/** Everything in the system, grouped by what it is, the nearest first. */

export interface NearbyItem {
  id: string;
  icon: string;
  name: string;
  /** What matters about it, without the distance. */
  note: string;
  away: number;
  tone?: 'good' | 'bad' | 'dim';
  /** What the button on the line does. */
  act?: Action;
}

/** A line on its own, or several asteroids of one kind behind one line. */
export type NearbyLine = { item: NearbyItem } | { kind: string; name: string; items: NearbyItem[] };

export interface NearbyGroup {
  title: string;
  lines: NearbyLine[];
}

/** From here on asteroids of one kind share a line. */
const FOLD_FROM = 3;

/** What the button on a line does, out of all that can be done with it. */
const LINE_ACTIONS = ['mine', 'dock', 'land', 'attack', 'salvage', 'vessel', 'focus-fl', 'orbit'];
const SHORT: Record<string, string> = { orbit: 'Fly there', salvage: 'Salvage', 'focus-fl': 'Show', dock: 'Dock' };

/** `from` is where "nearest" is measured, so that the order can stay put while the ship flies. */
export function nearby(snap: SimStateSnapshot, from: { x: number; y: number } = snap.player): NearbyGroup[] {
  const sys = snap.activeSystem;
  const p = snap.player;
  const item = (id: string, at: { x: number; y: number }, rest: Omit<NearbyItem, 'id' | 'away' | 'act'>): NearbyItem & { sort: number } => {
    const offered = selectInSystem(snap, id)?.actions ?? [];
    const act = LINE_ACTIONS.map((a) => offered.find((o) => o.id === a)).find(Boolean);
    const label = act && (id === p.dockedStationId ? 'Open' : (SHORT[act.id] ?? act.label));
    return { id, ...rest, away: Math.round(Math.hypot(at.x - p.x, at.y - p.y)), act: act && { ...act, label: label! }, sort: Math.hypot(at.x - from.x, at.y - from.y) };
  };
  const nearest = (items: (NearbyItem & { sort: number })[]) => items.sort((a, b) => a.sort - b.sort);
  const single = (items: (NearbyItem & { sort: number })[]): NearbyLine[] => nearest(items).map((i) => ({ item: i }));

  const ores = sys.asteroids.map((a) => ({ a, it: item(a.id, a, { icon: a.resourceId, name: RESOURCES[a.resourceId].name, note: `${a.amount} left` }) }));
  const common = new Map<string, (NearbyItem & { sort: number })[]>();
  for (const { a, it } of ores) if (!RESOURCES[a.resourceId].hidden) common.set(a.resourceId, [...(common.get(a.resourceId) ?? []), it]);
  const kinds = [...common].map(([kind, items]) => ({ kind, items: nearest(items) })).sort((a, b) => a.items[0].sort - b.items[0].sort);

  const groups: NearbyGroup[] = [
    // Nobody flies to a system with very rare ore for anything else.
    { title: 'Very rare ore', lines: single(ores.filter(({ a }) => RESOURCES[a.resourceId].hidden).map(({ it }) => it)) },
    {
      title: 'Stations',
      lines: single([
        ...sys.stations.map((s) => item(s.id, s, { icon: 'ui_market', name: s.name, note: 'Market and shipyard' })),
        ...localStructures(snap).map((s) =>
          item(s.id, s, { icon: 'ui_station', name: s.name, note: [s.hasJumpRelay && 'Jump relay', s.hasMarket && 'market', s.hasShipyard && 'shipyard'].filter(Boolean).join(', ') || 'Station' }),
        ),
      ]),
    },
    {
      title: 'Planets',
      lines: single(
        sys.planets.map((pl) => {
          const op = snap.outposts.find((o) => o.planetId === pl.id);
          return item(pl.id, planetSpot(pl), {
            icon: op?.tier === 'colony' ? 'ui_colony' : 'ui_planet',
            name: pl.name,
            note: `${op ? `Your ${op.tier}` : RESOURCES[pl.primaryResource].name}${portsOn(snap, pl.id).length ? ', Spaceport' : ''}`,
            tone: op ? 'good' : undefined,
          });
        }),
      ),
    },
    {
      title: 'Ships and drones',
      lines: single([
        ...sys.drones.filter((d) => !d.covered).map((d) => item(d.id, d, { icon: 'ui_shield', name: d.name, note: `Hostile, hull ${Math.ceil(d.hull)}`, tone: 'bad' })),
        ...localFleet(snap).map((s) => item(s.id, s, { icon: 'ui_fleet', name: s.name, note: `Your ${FLEET_NAMES[s.role].toLowerCase()}`, tone: 'good' })),
        ...vesselSpots(sys).map((v) => {
          const sel = selectInSystem(snap, v.id);
          return item(v.id, v, { icon: 'ui_ship', name: sel?.title ?? 'Big ship', note: sel?.line ?? '' });
        }),
        ...(snap.multiplayer?.peers ?? [])
          .filter((r) => docksOf(r.hullId) > 0)
          .flatMap((r) => {
            const sel = selectInSystem(snap, aboardId(r.playerId));
            return sel && sel.kind === 'ship' ? [item(sel.id, r, { icon: 'ui_ship', name: sel.title, note: sel.line })] : [];
          }),
      ]),
    },
    { title: 'Asteroids', lines: kinds.flatMap(({ kind, items }): NearbyLine[] => (items.length < FOLD_FROM ? items.map((i) => ({ item: i })) : [{ kind, name: items[0].name, items }])) },
    {
      title: 'Wrecks',
      lines: single([
        ...sys.derelicts.map((d) => item(d.id, d, { icon: 'relic', name: d.name, note: d.salvaged ? 'Already emptied' : 'Relics inside', tone: d.salvaged ? 'dim' : undefined })),
        ...sys.wrecks.map((w) => item(w.id, w, { icon: 'ui_hold', name: w.name, note: Object.keys(w.cargo).length ? 'Cargo to take' : 'Empty, but not searched' })),
      ]),
    },
  ];
  return groups.filter((g) => g.lines.length > 0);
}

/** Changes whenever something else is in sight, but not while the ship merely flies. */
export function nearbyKey(snap: SimStateSnapshot): string {
  const sys = snap.activeSystem;
  return [
    sys.star.id,
    snap.player.selectedTargetId,
    snap.player.dockedStationId,
    snap.player.hullId,
    localStructures(snap).map((s) => s.name),
    sys.drones.filter((d) => !d.covered).length,
    sys.wrecks.length,
    sys.derelicts.filter((d) => d.salvaged).length,
    sys.asteroids.length,
    snap.outposts.length,
    sys.planets.map((pl) => portsOn(snap, pl.id).length),
    localFleet(snap).map((f) => f.id),
    sys.vessels?.map((v) => `${v.id}${v.stationId}${v.crippled}${v.hull}`),
    snap.multiplayer?.peers.filter((r) => docksOf(r.hullId) > 0).map((r) => r.playerId),
  ].join(':');
}

const ACT_TYPES: Record<string, string> = { 'focus-fl': 'focus' };

/** `compact` is the list beside the view on a computer, where a double click gives the order. */
export function nearbyHtml(groups: readonly NearbyGroup[], open: ReadonlySet<string>, selected: string | null, compact = false): string {
  const actAttrs = (i: NearbyItem) => (i.act ? `data-sh-act="${ACT_TYPES[i.act.id] ?? i.act.id}" data-sh-id="${escapeHtml(i.id)}"` : '');
  const button = (i: NearbyItem) =>
    compact || !i.act || !i.act.enabled ? '' : `<button class="vw-btn ${i.act.danger ? 'vw-btn-danger' : 'vw-btn-ghost'}" ${actAttrs(i)} type="button">${escapeHtml(i.act.label)}</button>`;
  const text = (i: NearbyItem) => `<span class="vw-near-text"><strong>${escapeHtml(i.name)}</strong><small>${i.away.toLocaleString()} away · ${escapeHtml(i.note)}</small></span>`;
  const line = (i: NearbyItem, inner = false) => `
    <div class="vw-near-row ${selected === i.id ? 'selected' : ''} ${i.tone ? `is-${i.tone}` : ''} ${inner ? 'is-inner' : ''}">
      <button class="vw-near-main" data-sh-sel="${escapeHtml(i.id)}" ${compact && i.act?.enabled ? `data-dbl="${escapeHtml(i.act.id)}" title="Double-click: ${escapeHtml(i.act.label)}"` : ''} type="button">${inner ? '' : `<span class="vw-near-ico">${icon(i.icon)}</span>`}${text(i)}</button>
      ${button(i)}
    </div>`;
  const fold = (f: { kind: string; name: string; items: NearbyItem[] }) => {
    const isOpen = open.has(f.kind);
    return `
    <div class="vw-near-row ${isOpen ? 'is-open' : ''}">
      <button class="vw-near-main" data-near-fold="${escapeHtml(f.kind)}" aria-expanded="${isOpen}" type="button"><span class="vw-near-ico">${icon(f.kind)}</span><span class="vw-near-text"><strong>${escapeHtml(f.name)}</strong><small>${f.items.length} of them · from ${f.items[0].away.toLocaleString()} away</small></span>${icon(isOpen ? 'ui_down' : 'ui_next')}</button>
      ${button(f.items[0])}
    </div>${isOpen ? f.items.map((i) => line(i, true)).join('') : ''}`;
  };
  return groups.map((g) => `<section class="vw-near-group"><h3>${g.title}</h3>${g.lines.map((l) => ('item' in l ? line(l.item) : fold(l))).join('')}</section>`).join('');
}
