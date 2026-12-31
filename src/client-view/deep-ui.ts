import { MODULE_LIST, RESOURCES } from '../sim-core/catalog';
import { starById } from '../sim-core/galaxy';
import { flownShip, modulesOf } from '../sim-core/ships';
import type { DeepReading, SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { escapeHtml } from './empire-ui';

/** The colour of a very rare vein on the map, before anyone knows what it is. */
export const READING_COLOR = '#d9b8ff';

export const readingColor = (r: DeepReading): string => (r.resourceId && RESOURCES[r.resourceId]?.color) || READING_COLOR;

/** What the player knows of a vein, in a few words. */
export function readingText(r: DeepReading): string {
  const ore = r.resourceId && RESOURCES[r.resourceId];
  if (ore) return r.left > 0 ? `${ore.name} · ${r.left} left` : `${ore.name} · mined out`;
  return 'Unusual readings';
}

/** The nearest veins the player knows of, with a button that shows each on the map. */
export function readingsHtml(snap: SimStateSnapshot): string {
  const here = snap.activeSystem.star;
  const far = (r: DeepReading) => Math.hypot(r.x - here.x, r.y - here.y);
  const list = [...(snap.readings ?? [])].sort((a, b) => far(a) - far(b)).slice(0, 5);
  if (list.length === 0) return '';
  const rows = list.map((r) => {
    const where = r.systemId ? (starById(snap.knownStars, r.systemId)?.name ?? '') : `in a circle ${Math.round(r.radiusLY * 2)} LY wide`;
    return `
      <button class="vw-contact-row" data-reading="${escapeHtml(r.id)}" type="button">
        <span class="vw-contact-left"><span class="vw-dot" style="background:${readingColor(r)}"></span><span class="vw-contact-name">${escapeHtml(readingText(r))}</span></span>
        <span class="vw-contact-meta">${escapeHtml(where)} · ${far(r).toFixed(0)} LY</span>
      </button>`;
  });
  return `<div class="vw-section-label">VERY RARE ORE</div>${rows.join('')}<div class="vw-section-label">SYSTEMS</div>`;
}

export const readingsKey = (snap: SimStateSnapshot): string => (snap.readings ?? []).map((r) => `${r.id}${r.radiusLY}${r.left}`).join();

/** Why a system would destroy this ship, and which ward would do, or null if it can stay there. */
export function hazardWarning(snap: SimStateSnapshot, star: StarSystemDef): string | null {
  const has = snap.stats.hazardRating;
  if (has >= star.hazardLevel) return null;
  const ship = flownShip(snap.player);
  const danger = `This system wears down a ship with a hazard rating below ${star.hazardLevel}, and yours has ${has}.`;
  if (star.hazardLevel <= 2) return `${danger} A better shield raises it.`;
  const bare = has - Math.max(0, ...modulesOf(ship.bays, 'ward').map((m) => m.hazardRating!));
  const wards = MODULE_LIST.filter((m) => m.slot === 'ward');
  const ward = wards.find((m) => bare + m.hazardRating! >= star.hazardLevel);
  if (ward) return `${danger} A ${ward.name} in one of its bays would do.`;
  // With the best shield a small ship other than the Meridian gets to 4, and the Meridian everywhere.
  const best = star.hazardLevel === 3 ? 'A Meridian with a tier III shield can live there.' : star.hazardLevel === 4 ? 'A Meridian with a tier III shield and a Voidglass Ward can live there.' : 'Only a Meridian with a tier III shield and a Neutronium Ward can live there.';
  return `${danger} ${best}`;
}
