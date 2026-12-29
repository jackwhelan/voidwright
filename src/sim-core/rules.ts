import rules from '../../server/internal/catalog/data/rules.json';
import type { ResourceId, SecurityZone } from './types';

/**
 * Every rate the simulation uses. The server embeds the same file, so change values
 * in the JSON rather than in code. The file is checked when the server starts.
 */
export const RULES = rules;

export function getBaselineMultiplier(zone: SecurityZone, resourceId: ResourceId): number {
  return RULES.market.baselines[zone][resourceId];
}
