import rules from '../../server/internal/catalog/data/rules.json';
import type { ResourceId, SecurityZone } from './types';

/**
 * Every rate the simulation uses. The server embeds the same file, so change values
 * in the JSON rather than in code. The file is checked when the server starts.
 */
export const RULES = rules;

/** What share of a price the exchange pays. Nothing for goods that players make. */
export function exchangeBuys(resourceId: ResourceId): number {
  return (RULES.market.exchangeBuys as Partial<Record<ResourceId, number>>)[resourceId] ?? 0;
}

export function getBaselineMultiplier(zone: SecurityZone, resourceId: ResourceId): number {
  return (RULES.market.baselines[zone] as Partial<Record<ResourceId, number>>)[resourceId] ?? 1;
}
