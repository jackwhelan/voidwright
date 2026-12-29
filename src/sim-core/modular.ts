import { GRID_CENTER, GRID_SIZE, GRID_TILES } from './phase1-catalog';
import { RULES } from './rules';
import type { GridTileType, ResearchId, ResourceId, StructureValidation } from './types';

const CANONICAL_GRID_KEY_RE = /^[0-4],[0-4]$/;

function isValidTileType(value: unknown): value is GridTileType {
  return typeof value === 'string' && Object.prototype.hasOwnProperty.call(GRID_TILES, value);
}

export function gridKey(gx: number, gy: number): string {
  return `${gx},${gy}`;
}

/**
 * Strictly parses a canonical 5x5 grid key ("0,0" .. "4,4").
 * Rejects whitespace, leading zeros, extra comma segments, signs, decimals, or out-of-bounds indices.
 */
export function parseGridKey(key: string): [number, number] | null {
  if (!CANONICAL_GRID_KEY_RE.test(key)) return null;
  const parts = key.split(',');
  if (parts.length !== 2) return null;
  const x = Number(parts[0]);
  const y = Number(parts[1]);
  if (
    !Number.isInteger(x) ||
    !Number.isInteger(y) ||
    x < 0 ||
    x >= GRID_SIZE ||
    y < 0 ||
    y >= GRID_SIZE ||
    key !== gridKey(x, y)
  ) {
    return null;
  }
  return [x, y];
}

/**
 * Authoritative validator & stat compiler for 5x5 Modular Grid Structures.
 * Enforces:
 * 1. Strict canonical keys "0..4,0..4" and valid tile types.
 * 2. Center anchor (2,2) must be a Core Hub.
 * 3. Every placed tile must be orthogonally connected (BFS) to the Core Hub over valid tiles only.
 * 4. Net Power >= 0 (Fusion Reactors + Core must supply all powered modules).
 * 5. Research prerequisites and per-structure caps (deduplicated errors).
 */
export function validateModularGrid(
  grid: Record<string, GridTileType>,
  unlockedResearch: readonly ResearchId[],
): StructureValidation {
  const errors: string[] = [];
  const centerKey = gridKey(GRID_CENTER, GRID_CENTER);
  const safeGrid: Record<string, GridTileType> = grid && typeof grid === 'object' ? grid : {};

  if (safeGrid[centerKey] !== 'core') {
    errors.push('Center tile (2,2) must contain the Station Core Hub.');
  }

  let powerGenerated = 0;
  let powerDraw = 0;
  let storageCapacity = 0;
  let maxShield = 0;
  let turretDps = 0;
  let totalCreditCost = 0;
  const totalOreCost: Partial<Record<ResourceId, number>> = {};
  const counts: Partial<Record<GridTileType, number>> = {};
  const reportedCap = new Set<GridTileType>();
  const reportedResearch = new Set<GridTileType>();
  const validKeys = new Set<string>();

  let hasJumpRelay = false;
  let hasMarket = false;
  let hasShipyard = false;

  const keys = Object.keys(safeGrid).sort();
  for (const key of keys) {
    const parsed = parseGridKey(key);
    if (!parsed) {
      errors.push(`Invalid grid key "${key}" — expected canonical "x,y" in [0..${GRID_SIZE - 1}].`);
      continue;
    }

    const type = safeGrid[key];
    if (!isValidTileType(type)) {
      errors.push(`Unknown module type "${String(type)}".`);
      continue;
    }

    validKeys.add(key);
    const def = GRID_TILES[type];
    counts[type] = (counts[type] ?? 0) + 1;

    if (def.maxPerStructure && counts[type]! > def.maxPerStructure && !reportedCap.has(type)) {
      reportedCap.add(type);
      errors.push(`Max ${def.maxPerStructure} ${def.name} per structure.`);
    }
    if (
      def.requiresResearch &&
      !unlockedResearch.includes(def.requiresResearch) &&
      !reportedResearch.has(type)
    ) {
      reportedResearch.add(type);
      errors.push(`${def.name} requires researching blueprint "${def.requiresResearch}".`);
    }

    if (def.powerDelta >= 0) powerGenerated += def.powerDelta;
    else powerDraw += Math.abs(def.powerDelta);

    storageCapacity += def.storageBonus ?? 0;
    maxShield += def.shieldBonus ?? 0;
    turretDps += def.turretDps ?? 0;
    totalCreditCost += def.costCredits;
    for (const [resId, amt] of Object.entries(def.costOre)) {
      if (!amt) continue;
      const rid = resId as ResourceId;
      totalOreCost[rid] = (totalOreCost[rid] ?? 0) + amt;
    }

    if (type === 'relay') hasJumpRelay = true;
    if (type === 'market') hasMarket = true;
    if (type === 'shipyard') hasShipyard = true;
  }

  // Structural connectivity BFS from center anchor across valid tiles only
  if (validKeys.has(centerKey) && safeGrid[centerKey] === 'core') {
    const visited = new Set<string>([centerKey]);
    const queue: Array<[number, number]> = [[GRID_CENTER, GRID_CENTER]];
    const dirs = [
      [1, 0],
      [-1, 0],
      [0, 1],
      [0, -1],
    ];
    while (queue.length > 0) {
      const [cx, cy] = queue.shift()!;
      for (const [dx, dy] of dirs) {
        const nx = cx + dx;
        const ny = cy + dy;
        if (nx < 0 || nx >= GRID_SIZE || ny < 0 || ny >= GRID_SIZE) continue;
        const nk = gridKey(nx, ny);
        if (validKeys.has(nk) && !visited.has(nk)) {
          visited.add(nk);
          queue.push([nx, ny]);
        }
      }
    }
    if (visited.size < validKeys.size) {
      errors.push('All modules must be structurally connected to the center Core Hub.');
    }
  }

  const netPower = powerGenerated - powerDraw;
  if (netPower < 0) {
    errors.push(`Power deficit (${netPower} PWR) — add a Fusion Reactor.`);
  }

  return {
    valid: errors.length === 0,
    errors,
    tileCount: validKeys.size,
    powerGenerated,
    powerDraw,
    netPower,
    hasJumpRelay,
    hasMarket,
    hasShipyard,
    storageCapacity,
    maxShield,
    turretDps,
    totalCreditCost,
    totalOreCost,
  };
}

/** Computes incremental delta cost when editing an existing station's grid (only charges for added tiles; never refunds). */
export function computeGridUpgradeDeltaCost(
  oldGrid: Record<string, GridTileType>,
  newGrid: Record<string, GridTileType>,
): { credits: number; ore: Partial<Record<ResourceId, number>> } {
  const oldCounts: Partial<Record<GridTileType, number>> = {};
  const newCounts: Partial<Record<GridTileType, number>> = {};
  for (const [k, t] of Object.entries(oldGrid ?? {})) {
    if (parseGridKey(k) && isValidTileType(t)) oldCounts[t] = (oldCounts[t] ?? 0) + 1;
  }
  for (const [k, t] of Object.entries(newGrid ?? {})) {
    if (parseGridKey(k) && isValidTileType(t)) newCounts[t] = (newCounts[t] ?? 0) + 1;
  }

  let credits = 0;
  const ore: Partial<Record<ResourceId, number>> = {};
  for (const [typeKey, newCount] of Object.entries(newCounts)) {
    if (!isValidTileType(typeKey)) continue;
    const added = Math.max(0, (newCount ?? 0) - (oldCounts[typeKey] ?? 0));
    if (added <= 0) continue;
    const def = GRID_TILES[typeKey];
    if (!def) continue;
    credits += def.costCredits * added;
    for (const [rid, amt] of Object.entries(def.costOre)) {
      if (!amt || amt <= 0) continue;
      const r = rid as ResourceId;
      ore[r] = (ore[r] ?? 0) + amt * added;
    }
  }
  return { credits, ore };
}

/** Guards against removing Orbital Cargo Vaults when stored cargo volume would exceed the new capacity. */
export function canResizeStructureStorage(
  validation: StructureValidation,
  storedVolume: number,
): { ok: boolean; error: string | null } {
  if (validation.storageCapacity + 1e-6 < storedVolume) {
    return {
      ok: false,
      error: `Cannot shrink vault capacity to ${validation.storageCapacity} m³ while ${storedVolume.toFixed(1)} m³ of cargo is stored.`,
    };
  }
  return { ok: true, error: null };
}

/** Computes the 50% salvage refund (rounded credits, floored ore) for decommissioning a modular station. */
export function computeStructureSalvageRefund(
  grid: Record<string, GridTileType>,
): { credits: number; ore: Partial<Record<ResourceId, number>> } {
  let totalCredits = 0;
  const totalOre: Partial<Record<ResourceId, number>> = {};
  for (const [k, t] of Object.entries(grid ?? {})) {
    if (!parseGridKey(k) || !isValidTileType(t)) continue;
    const def = GRID_TILES[t];
    if (!def) continue;
    totalCredits += def.costCredits;
    for (const [rid, amt] of Object.entries(def.costOre)) {
      if (!amt || amt <= 0) continue;
      const r = rid as ResourceId;
      totalOre[r] = (totalOre[r] ?? 0) + amt;
    }
  }
  const ore: Partial<Record<ResourceId, number>> = {};
  for (const [rid, amt] of Object.entries(totalOre)) {
    const half = Math.floor((amt ?? 0) * RULES.structure.salvageRefundShare);
    if (half > 0) ore[rid as ResourceId] = half;
  }
  return {
    credits: Math.round(totalCredits * RULES.structure.salvageRefundShare),
    ore,
  };
}
