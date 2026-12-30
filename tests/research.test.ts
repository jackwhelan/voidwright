import { describe, expect, it } from 'vitest';
import { researchRoute } from '../src/client-view/research-ui';
import { newGameSnapshot } from '../src/sim-core/new-game';

describe('research', () => {
  it('finds the whole route to a project', () => {
    expect(researchRoute(newGameSnapshot(42077), 'deep_refining')).toEqual(['deposit_analysis', 'fleet_ai', 'deep_refining']);
  });
});
