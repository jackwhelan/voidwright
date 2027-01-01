import { HULLS, MODULE_LIST, RESOURCES } from '../sim-core/catalog';
import { starById } from '../sim-core/galaxy';
import { flownShip, modulesOf } from '../sim-core/ships';
import type { DeepReading, SimStateSnapshot, StarSystemDef } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import type { RelayRoad, RouteLeg } from './starmap';

const ROMAN = ['', 'I', 'II', 'III', 'IV'];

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
      <button class="vw-star-main" data-reading="${escapeHtml(r.id)}" type="button">
        <span class="vw-dot" style="background:${readingColor(r)}"></span>
        <span><strong>${escapeHtml(readingText(r))}</strong><small>${escapeHtml(where)} · ${far(r).toFixed(0)} LY</small></span>
      </button>`;
  });
  return `<details class="vw-fold" data-fold="readings"><summary><span><strong>Very rare ore</strong><small>${list.length === 1 ? 'The place' : `The ${list.length} nearest places`} you know of</small></span></summary>${rows.join('')}</details>`;
}

export const readingsKey = (snap: SimStateSnapshot): string => (snap.readings ?? []).map((r) => `${r.id}${r.radiusLY}${r.left}`).join();

/** Why a system would destroy this ship, and the least that would change it, or null if it can stay there. */
export function hazardWarning(snap: SimStateSnapshot, star: StarSystemDef): string | null {
  const has = snap.stats.hazardRating;
  const need = star.hazardLevel;
  if (has >= need) return null;
  const danger = `This system wears down a ship with a hazard rating below ${need}, and yours has ${has}.`;
  const ship = flownShip(snap.player);
  const ward = Math.max(0, ...modulesOf(ship.bays, 'ward').map((m) => m.hazardRating!));
  const hull = HULLS[ship.chassis].innateHazardRating;
  const shield = has - ward - hull;
  const parts = (slot: 'shield' | 'ward') => MODULE_LIST.filter((m) => m.slot === slot && !m.from).sort((a, b) => a.tier - b.tier);
  const better = parts('shield').find((m) => hull + ward + (m.hazardRating ?? 0) >= need);
  if (better) return `${danger} A tier ${ROMAN[better.tier]} shield would do.`;
  const best = Math.max(...parts('shield').map((m) => m.hazardRating ?? 0));
  const wards = (rating: number) => parts('ward').find((m) => rating + m.hazardRating! >= need);
  const fits = wards(hull + best);
  const over = best + HULLS.meridian.innateHazardRating;
  const less = over >= need ? null : wards(over)!;
  const meridian = `a Meridian with a tier III shield${less ? ` and a ${less.name}` : ''}`;
  if (!fits) return `${danger} Only ${meridian} can live there.`;
  // It needs less than other small ships do, and what a ship needs less of is closer to home.
  const also = less === fits ? '' : ` So would ${meridian}.`;
  return `${danger} ${shield < best ? 'A tier III shield and a' : 'A'} ${fits.name} in one of its bays would do.${also}`;
}

/** Says where a route makes a ship stop that cannot live there, or null. It only flies past the relays that one trip covers. */
export function stopWarning(snap: SimStateSnapshot, legs: readonly RouteLeg[], road: RelayRoad | null): string | null {
  const has = snap.stats.hazardRating;
  const stop = legs.slice(road ? road.legs.length - 1 : 0, -1).find((l) => l.to.hazardLevel > has)?.to;
  return stop ? `This route stops in ${stop.name}. Its hazard is ${stop.hazardLevel}, and your ship's rating is ${has}, so it takes damage there.` : null;
}
