import { describe, expect, it } from 'vitest';
import { generateGalaxy, starList, starsNear } from '../src/sim-core/galaxy';
import { LANDMARKS, landmarkSpot, landmarksOf, relayGoods } from '../src/sim-core/landmarks';
import { VoidwrightSim } from '../src/sim-core/simulation';
import type { LandmarkKind } from '../src/sim-core/types';
import { hydrateStarSystem } from '../src/sim-core/universe';

const seed = 42077;
const { stars } = generateGalaxy(seed);
const { sites, clouded } = landmarksOf(seed);
const nearest = (kind: LandmarkKind) =>
  [...sites].filter(([, k]) => k === kind).map(([id]) => stars.get(id)!).sort((a, b) => a.distanceLY - b.distanceLY)[0];

/** A solo game in a system, beside its landmark. */
function at(systemId: string): any {
  const s = new VoidwrightSim(seed) as any;
  const star = stars.get(systemId)!;
  s.activeSystem = hydrateStarSystem(star);
  s.activeSystem.drones = [];
  const spot = landmarkSpot(star);
  Object.assign(s.player, { dockedStationId: null, x: spot.x, y: spot.y, vx: 0, vy: 0 });
  return s;
}

describe('landmarks', () => {
  it('stand only in the Deep Void, and repaired relays can nearly all join one network', () => {
    for (const id of [...sites.keys(), ...clouded.keys()]) expect(stars.get(id)!.security).toBe('DEEP_VOID');
    const relays = [...sites].filter(([, k]) => k === 'relay').map(([id]) => stars.get(id)!);
    const reached = [stars.get('core-0')!];
    for (const a of reached) {
      for (const b of relays) {
        if (!reached.includes(b) && Math.hypot(a.x - b.x, a.y - b.y) <= LANDMARKS.relay.rangeLY) reached.push(b);
      }
    }
    expect(reached.length / relays.length).toBeGreaterThan(0.97); // a few stand alone between the arms
  });

  it('a black hole flings a ship to an uncharted system, at the cost of hull', () => {
    const hole = nearest('black_hole');
    const s = at(hole.id);
    const far = starsNear(starList(generateGalaxy(seed)), hole.x, hole.y, LANDMARKS.blackHole.flingLY).at(-1)!;
    expect(s.isCharted(far.id)).toBe(false);
    const hull = s.player.hull;
    const cost = Math.round(s.getComputedStats().maxHull * LANDMARKS.blackHole.hullShare);
    s.player.hull = cost;
    s.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: far.id });
    expect(s.player.jumpSpool).toBeNull();
    s.player.hull = hull;
    s.dispatch({ type: 'JUMP_SYSTEM', targetSystemId: far.id });
    for (let i = 0; i < 20 * 400 && s.activeSystem.star.id !== far.id; i++) s.step(0.05);
    expect(s.activeSystem.star.id).toBe(far.id);
    expect(s.isCharted(far.id)).toBe(true);
    expect(s.player.hull).toBeLessThanOrEqual(hull - cost);
    expect(s.player.hull).toBeGreaterThan(0);
  });

  it('a repaired relay links to Cradle Prime for good', () => {
    const star = nearest('relay');
    const s = at(star.id);
    s.player.cargo = { ...relayGoods(star), relic: 1 };
    s.dispatch({ type: 'REPAIR_RELAY' });
    expect(s.player.cargo).toEqual({ relic: 1 });
    const saved = VoidwrightSim.fromSaveData(s.exportSaveData())!;
    const snap = saved.getSnapshot();
    expect(snap.repairedRelays).toEqual([star.id]);
    expect(snap.relayLinks.map((l) => [l.fromSystemId, l.toSystemId].sort())).toContainEqual([star.id, 'core-0'].sort());
    expect(saved.getJumpAssessment('core-0')).toMatchObject({ isRelayLinked: true, tollCredits: 0 });
  });

  it('a trader runs out of a swap for the day', () => {
    const realNow = VoidwrightSim.now;
    let now = 1_800_000_000_000;
    VoidwrightSim.now = () => now;
    const s = at(nearest('trader').id);
    const [offer] = s.getSnapshot().landmark.offers;
    const swap = { type: 'TRADER_SWAP', offer: 0, give: offer.give, get: offer.get };
    for (let i = 0; i <= offer.left; i++) {
      s.player.cargo = { [offer.give]: offer.units };
      s.dispatch(swap);
      expect(s.player.cargo).toEqual(i < offer.left ? { [offer.get]: offer.gets } : { [offer.give]: offer.units });
    }
    now += 86_400_000;
    for (const o of s.getSnapshot().landmark.offers) expect(o.left).toBeGreaterThan(0);
    VoidwrightSim.now = realNow;
  });

  it('a nebula shortens pings and hides pilots from drones', () => {
    const id = [...clouded.keys()][0];
    const s = at(id);
    const drone = { aggroRange: 200, alertLeft: 0 };
    expect(s.sightOf(drone)).toBe(200 * LANDMARKS.nebula.sightMult);
    s.dispatch({ type: 'SCAN_DEEP_SPACE' });
    expect(s.scanPulse.maxRangeLY).toBe(s.getComputedStats().scanRangeLY * LANDMARKS.nebula.scanMult);
  });
});
