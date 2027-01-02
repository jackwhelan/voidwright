import resources from '../../server/internal/catalog/data/resources.json';
import ships from '../../server/internal/catalog/data/ships.json';
import { RULES } from './rules';
import type {
  HullDef,
  HullId,
  InsurancePolicyDef,
  InsuranceTierId,
  ModuleDef,
  ResourceDef,
  ResourceId,
  SlotType,
} from './types';

function byId<K extends string, T extends { id: K }>(list: readonly T[]): Record<K, T> {
  return Object.fromEntries(list.map((d) => [d.id, d])) as Record<K, T>;
}

export const RESOURCE_LIST = resources as ResourceDef[];
export const RESOURCES: Record<ResourceId, ResourceDef> = byId(RESOURCE_LIST);
/** Whether goods only come from a recipe. The exchange does not trade them. */
export const isMade = (r: ResourceDef): boolean => r.group === 'refined' || r.group === 'component' || r.group === 'gear' || r.group === 'supply';
export const TRADED_IDS: readonly ResourceId[] = RESOURCE_LIST.filter((r) => !isMade(r)).map((r) => r.id);
export const RESOURCE_IDS: readonly ResourceId[] = RESOURCE_LIST.map((r) => r.id);

export const HULL_LIST = ships.hulls as HullDef[];
export const HULLS: Record<HullId, HullDef> = byId(HULL_LIST);

export const MODULE_LIST = ships.modules as ModuleDef[];
export const MODULES: Record<string, ModuleDef> = byId(MODULE_LIST);

const CRATE_VALUES = new Map(RESOURCE_LIST.filter((r) => r.unpacks).map((r) => [r.unpacks!, r.basePrice]));
/** The crate a module or hull is made as, if it can be made. */
export const CRATES = new Map(RESOURCE_LIST.filter((r) => r.unpacks && !MODULES[r.unpacks]?.from).map((r) => [r.unpacks!, r.id]));

/**
 * What a module or hull is worth to an insurer: the goods it is made of, or its price if nobody can
 * make it. Shop prices are higher, and would make losing a ship on purpose pay.
 */
export function gearValue(id: string): number {
  const made = CRATE_VALUES.get(id);
  if (made !== undefined) return made;
  const mod = MODULES[id];
  if (mod) return mod.cost + (mod.from ? gearValue(mod.from) : 0);
  const hull = HULLS[id as HullId];
  if (hull.yard) return (Object.entries(hull.yard.goods) as [ResourceId, number][]).reduce((sum, [rid, n]) => sum + RESOURCES[rid].basePrice * n, 0);
  return hull.cost;
}

export const SLOT_LABELS: Record<SlotType, string> = {
  drive: 'Jump Drive',
  tank: 'Fuel Tank',
  scanner: 'Deep Scanner',
  shield: 'Shield & Hazard',
  mining: 'Mining Rig',
  weapon: 'Weapon Mount',
  hold: 'Cargo Hold',
  armour: 'Armour',
  booster: 'Shield Booster',
  thrusters: 'Thrusters',
  ward: 'Hazard Ward',
};

/** The kinds that every ship has something of, if only a free one. */
export const SLOT_ORDER: SlotType[] = ['drive', 'tank', 'scanner', 'shield', 'mining', 'weapon'];

export const INSURANCE_LIST: InsurancePolicyDef[] = ships.insurance.map(({ unlimitedDistance, ...p }) => ({
  ...p,
  id: p.id as InsuranceTierId,
  maxDistanceLY: unlimitedDistance ? Infinity : p.maxDistanceLY!,
}));
export const INSURANCE_POLICIES: Record<InsuranceTierId, InsurancePolicyDef> = byId(INSURANCE_LIST);

export const FUEL_PRICE_PER_UNIT = RULES.services.fuelPricePerUnit;
export const REPAIR_PRICE_PER_HP = RULES.services.repairPricePerHP;
export const BASE_FUEL_PER_LY = RULES.travel.baseFuelPerLY;
