import { describe, expect, it } from 'vitest';
import { generateGalaxy } from '../src/sim-core/galaxy';
import { LANDMARKS, landmarksOf } from '../src/sim-core/landmarks';

const { stars } = generateGalaxy(42077);
const { sites, clouded } = landmarksOf(42077);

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
});
