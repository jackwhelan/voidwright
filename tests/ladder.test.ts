import { describe, expect, it } from 'vitest';
import { CRATES, gearValue, HULLS, INSURANCE_POLICIES, MODULES, RESOURCE_IDS, RESOURCES } from '../src/sim-core/catalog';
import { ensureRareOres, generateGalaxy, starList, starsNear } from '../src/sim-core/galaxy';
import { planJob } from '../src/sim-core/production';
import { insurancePayout } from '../src/sim-core/queries';
import { RULES } from '../src/sim-core/rules';
import type { HullId, ResourceId, StarSystemDef } from '../src/sim-core/types';
import { generateArchipelago, oresIn } from '../src/sim-core/universe';

/** What a ship can do with its drive and shield. */
const ship = (hull: HullId, drive: string, shield: string) => ({
  ly: Math.round(MODULES[drive].jumpRangeLY! * HULLS[hull].jumpRangeMult * 10) / 10,
  hazard: MODULES[shield].hazardRating! + HULLS[hull].innateHazardRating,
});

/** Every ore in the systems a ship can reach without entering a hazard it cannot survive. */
function oresWithin(stars: readonly StarSystemDef[], { ly, hazard }: { ly: number; hazard: number }): Set<ResourceId> {
  const queue = [stars.find((s) => s.id === 'core-0')!];
  const seen = new Set(['core-0']);
  for (const s of queue) {
    for (const o of starsNear(stars, s.x, s.y, ly)) {
      if (o.hazardLevel <= hazard && !seen.has(o.id)) queue.push((seen.add(o.id), o));
    }
  }
  return new Set(queue.flatMap(oresIn));
}

/** Everything a thing is made of, down to the ore. */
const oreOf = (id: ResourceId, count = 1) => planJob(id, count, true, () => 0, () => true);

/** The ladder in docs/plans/production.md: each step may only need ore that the ship before it can reach. */
function climb(stars: readonly StarSystemDef[], name: string): void {
  let ores = oresWithin(stars, ship('kestrel', 'drive_t2', 'shield_t2'));
  const build = (gear: string[]) => {
    for (const id of gear) {
      for (const ore of Object.keys(oreOf(CRATES.get(id)!).missing)) expect([name, id, ore, ores.has(ore as ResourceId)]).toEqual([name, id, ore, true]);
    }
  };
  build(['drive_t2', 'shield_t2', 'kestrel', 'shield_t3', 'aegis', 'meridian']);
  ores = oresWithin(stars, ship('meridian', 'drive_t2', 'shield_t2'));
  // Very rare ore is not on this map. TestVeryRareOreIsInReach in the server's rules looks after it.
  const wards = Object.values(MODULES).filter((m) => m.slot === 'ward').map((m) => m.id);
  build([...CRATES.keys()].filter((id) => !wards.includes(id)));
}

describe('the ladder to tier III', () => {
  it('never needs ore that is out of reach, with only shop gear to start from', () => {
    climb(starList(generateGalaxy(42077)), 'the usual map');
  });

  it('holds on other maps, where chance leaves out a rare ore', () => {
    let helped = 0;
    for (let seed = 0; seed < 150; seed++) {
      const { stars } = generateArchipelago(seed * 7919);
      ensureRareOres(stars);
      const list = [...stars.values()];
      if (list.some((s) => s.extraOres)) helped++;
      climb(list, `map ${seed * 7919}`);
    }
    expect(helped).toBeGreaterThan(5);
  });

  it('sells nothing in a shop that has to be built, and can build all of it', () => {
    const built = [...Object.values(MODULES), ...Object.values(HULLS)].filter((x) => x.builtOnly).map((x) => x.id);
    expect(built.sort()).toEqual([...Object.values(MODULES).filter((m) => m.tier === 3).map((m) => m.id), 'ward_t2', 'aegis', 'meridian', 'freighter', 'halberd', 'auger', 'rampart', 'caravan', 'monolith', 'haven', 'leviathan'].sort());
    for (const id of built) expect(CRATES.has(id) || HULLS[id as HullId]?.yard !== undefined, id).toBe(true);
  });
});

describe('losing a ship on purpose', () => {
  /** What the exchange at Cradle pays for the ore. */
  const sold = (ore: Partial<Record<ResourceId, number>>) =>
    RESOURCE_IDS.reduce((sum, id) => {
      const buys = (RULES.market.exchangeBuys as Partial<Record<ResourceId, number>>)[id] ?? 0;
      return sum + (ore[id] ?? 0) * RESOURCES[id].basePrice * buys * ((RULES.market.baselines.CORE as Partial<Record<ResourceId, number>>)[id] ?? 1);
    }, 0);

  // Jack kept the payout at 60% when the exchange halved what ore sells for, so it may earn more, but not by much.
  it('never earns twice what selling the ore does', () => {
    const cheapest = Math.min(...Object.values(INSURANCE_POLICIES).filter((p) => p.premiumRate > 0).map((p) => p.premiumRate));
    for (const [gear, crate] of CRATES) {
      const { missing, fee } = oreOf(crate);
      const value = gearValue(gear);
      expect(value).toBe(RESOURCES[crate].basePrice);
      expect(insurancePayout(value, value) - value * cheapest - fee, gear).toBeLessThan(2 * sold(missing));
    }
  });

  it('never pays more for shop gear than it cost', () => {
    for (const x of [...Object.values(MODULES), ...Object.values(HULLS)]) if (!('from' in x)) expect(gearValue(x.id), x.id).toBeLessThanOrEqual(x.cost);
  });
});
