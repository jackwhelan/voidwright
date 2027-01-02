/** Comets and supernovas. The rules for them are in server/internal/sim/sky.go, comet.go and nova.go. */
import data from '../../server/internal/catalog/data/sky.json';
import type { ResourceId, SimStateSnapshot, SkyEvent, SkyRisk, StarSystemDef } from './types';
import { systemScale } from './universe';

export const SKY = data as unknown as Omit<typeof data, 'comet' | 'nova'> & {
  comet: Omit<(typeof data)['comet'], 'hearts'> & { hearts: { ore: ResourceId; units: number }[] };
  nova: Omit<(typeof data)['nova'], 'supplies'> & { supplies: Partial<Record<ResourceId, number>> };
};

export const skyEvent = (snap: SimStateSnapshot): SkyEvent | null => snap.sky?.event ?? null;

/** What the pilot will lose unless they shield it. */
export const unshielded = (snap: SimStateSnapshot): SkyRisk[] => {
  const e = skyEvent(snap);
  return e?.phase === 'swell' ? e.atRisk.filter((r) => !r.shielded) : [];
};

/** The event, if it is in the system the pilot is in. */
export const skyHere = (snap: SimStateSnapshot): SkyEvent | null => {
  const e = skyEvent(snap);
  return e && e.systemId === snap.currentSystemId ? e : null;
};

/** The ring around a swelling star that a place is in, or -1. ringAt in server/internal/sim/nova.go does the same. */
export function ringAt(star: StarSystemDef, x: number, y: number): number {
  const r = Math.hypot(x, y) / systemScale(star);
  return SKY.nova.rings.findIndex((ring) => r >= ring.from && r <= ring.to);
}

/** The next ring without a probe, from the outside in, and the nearest place in it. */
export function nextRing(snap: SimStateSnapshot, e: SkyEvent): { ring: number; x: number; y: number } | null {
  const ring = SKY.nova.rings.findIndex((_, i) => !e.probes.includes(i));
  if (ring < 0) return null;
  const { x, y } = snap.player;
  const { from, to } = SKY.nova.rings[ring];
  const k = (((from + to) / 2) * systemScale(snap.activeSystem.star)) / (Math.hypot(x, y) || 1);
  return { ring, x: x * k || k, y: y * k };
}

/** How close the event has to be for its light to be seen as a second star, from 0 to 1. */
export function skyLight(snap: SimStateSnapshot, from: StarSystemDef, at: StarSystemDef | undefined): number {
  const e = skyEvent(snap);
  if (!at || e?.phase !== 'light' || at.id === from.id) return 0;
  const ly = Math.hypot(at.x - from.x, at.y - from.y);
  return ly > SKY.nova.lightLY ? 0 : 1 - (0.6 * ly) / SKY.nova.lightLY;
}
