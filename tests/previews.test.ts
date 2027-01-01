/**
 * What the client says a trip or a workshop job will take, against what the server then took (recorded by
 * `TestRecordedPreviews` in server/internal/sim): with plenty, with just enough, and with one credit or one
 * unit less. After a change on purpose: `go test ./internal/sim -run TestRecordedPreviews -update` in `server/`.
 */
import { describe, expect, it } from 'vitest';
import recorded from '../server/internal/sim/testdata/previews.json';
import { planRoute, relayRoad } from '../src/client-view/starmap';
import { hydrateWireSnapshot } from '../src/client-view/transport';
import { offerJob } from '../src/client-view/workshop-ui';
import { assessJumpFromSnapshot } from '../src/sim-core/queries';
import type { RelayFuelSource, ResourceId } from '../src/sim-core/types';

interface Case {
  name: string;
  kind: string;
  snapshot: Record<string, unknown>;
  command: { targetSystemId: string; via?: string[]; fuelFrom?: RelayFuelSource; makes: ResourceId; count: number; deep: boolean };
  refused: boolean;
  credits: number;
  fuel: number;
  goods: Partial<Record<ResourceId, number>>;
  seconds: number;
}

describe('previews match what the server takes', () => {
  for (const c of recorded as unknown as Case[]) {
    it(`${c.kind}: ${c.name}`, () => {
      const snap = hydrateWireSnapshot(c.snapshot);
      if (c.kind === 'jump') {
        const jump = assessJumpFromSnapshot(snap, c.command.targetSystemId);
        expect(jump.canJump).toBe(!c.refused);
        if (!c.refused) expect({ credits: jump.tollCredits, fuel: snap.player.fuel - jump.fuelCost }).toEqual({ credits: c.credits, fuel: c.fuel + 0 });
      } else if (c.kind === 'road') {
        const legs = planRoute(snap, c.command.targetSystemId, c.command.via, true)!;
        expect(legs.map((l) => l.to.id)).toEqual([...c.command.via!, c.command.targetSystemId]);
        const road = relayRoad(snap, legs, c.command.fuelFrom);
        // A road that covers only the first part is another trip than the one the server was asked for.
        expect(road?.legs.length === legs.length).toBe(!c.refused);
        if (c.refused) return;
        expect({ credits: road!.toll + road!.fuelCredits, deuterium: road!.deuterium }).toEqual({ credits: c.credits, deuterium: c.goods.deuterium ?? 0 });
        expect(road!.tankLeft).toBeCloseTo(c.fuel, 6); // tanks hold parts of a unit
      } else {
        const job = offerJob(snap, c.command.makes, c.command.count)!;
        expect(job.problem === null, job.problem ?? 'can start').toBe(!c.refused);
        if (!c.refused) expect({ deep: job.deep, credits: job.cost, seconds: job.seconds, goods: job.plan.take }).toEqual({ deep: c.command.deep, credits: c.credits, seconds: c.seconds, goods: c.goods });
      }
    });
  }
});
