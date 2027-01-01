import { assessJumpFromSnapshot, formatEta } from '../sim-core/queries';
import type { SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { landmarkNote } from './landmark-ui';
import { planetsLabel } from './starmap';

/** What a system has, in a few words, or that the player has not scanned it yet. */
export function starHasText(snap: SimStateSnapshot, star: StarSystemDef): string {
  if (!snap.chartedSystemIds.has(star.id)) return 'Not on your map yet. Scan closer to it';
  const mine = snap.outposts.filter((o) => o.systemId === star.id).length;
  const station = star.hasCoreStation || snap.multiplayer?.sharedStructures?.some((s) => s.systemId === star.id) || snap.structures.some((s) => s.systemId === star.id);
  return [
    planetsLabel(star),
    station && 'station',
    landmarkNote(snap, star.id)?.label.toLowerCase(),
    mine > 0 && (mine === 1 ? 'a place of yours' : `${mine} places of yours`),
    star.hazardLevel > 0 && `hazard ${star.hazardLevel}`,
  ].filter(Boolean).join(' · ');
}

/** What a jump there takes, or what stands in its way. */
export function starTripText(snap: SimStateSnapshot, star: StarSystemDef): { text: string; canJump: boolean } {
  if (star.id === snap.currentSystemId) return { text: 'You are here', canJump: false };
  const a = assessJumpFromSnapshot(snap, star.id);
  const far = `${a.distanceLY.toFixed(a.distanceLY < 100 ? 1 : 0)} LY`;
  if (a.canJump) {
    const more = [a.isRelayLinked && 'by relay', a.tollCredits > 0 && `toll ${a.tollCredits.toLocaleString()} cr`, a.hullCost > 0 && `costs ${a.hullCost} hull`].filter(Boolean);
    return { text: [far, `${a.fuelCost} fuel`, formatEta(a.transitDurationSec / Math.max(0.5, snap.timeScale)), ...more].join(' · '), canJump: true };
  }
  const reach = a.isRelayLinked || a.distanceLY <= snap.stats.jumpRangeLY;
  const why = snap.player.jumpTransit ? '' : !snap.chartedSystemIds.has(star.id) ? '' : !reach ? 'more than one jump' : snap.player.fuel < a.fuelCost ? `needs ${a.fuelCost} fuel` : a.tollCredits > snap.player.credits ? `toll ${a.tollCredits.toLocaleString()} cr` : '';
  return { text: why ? `${far} · ${why}` : far, canJump: false };
}

const ZONE_DOT: Record<string, string> = { CORE: '#5bbd86', FRONTIER: '#e5a445' };

export interface StarRowOptions {
  selectedId: string | null;
  bookmarks: ReadonlySet<string>;
  /** The attribute that carries the system's id. */
  attr: 'data-sh-star' | 'data-star-id';
  /** With a button that jumps there at once. */
  jump: boolean;
}

/** The list of systems beside the map, or over it on a phone. */
export function starRowsHtml(snap: SimStateSnapshot, rows: readonly StarSystemDef[], o: StarRowOptions): string {
  return rows
    .map((star) => {
      const trip = starTripText(snap, star);
      const id = escapeHtml(star.id);
      return `
        <div class="vw-star-row ${star.id === o.selectedId ? 'selected' : ''}">
          <button class="vw-star-main" ${o.attr}="${id}" type="button">
            <span class="vw-dot" style="background:${ZONE_DOT[star.security] ?? '#e05a4f'}"></span>
            <span><strong>${escapeHtml(star.name)}${o.bookmarks.has(star.id) ? ' <span aria-label="bookmarked">⚑</span>' : ''}</strong><small>${escapeHtml(trip.text)}</small><small>${escapeHtml(starHasText(snap, star))}</small></span>
          </button>
          ${o.jump && trip.canJump ? `<button class="vw-btn vw-btn-accent" data-sh-jump="${id}" type="button">Jump</button>` : ''}
        </div>`;
    })
    .join('');
}
