/** Plays the planet side of the game in tests: finds paths, solves vaults and settles colonies. */
import { EXPLORED } from '../src/sim-core/expedition';
import { findPath as cheapestPath, hexDistance, hexNeighbors, PLANET_RULES, stepVault, TERRAIN_BY_CHAR, type VaultAction, type VaultState } from '../src/sim-core/planets';
import { VoidwrightSim } from '../src/sim-core/simulation';
import type { ResearchId, SimCommand } from '../src/sim-core/types';

export interface VaultMove {
  action: VaultAction;
  hex: number;
}

/** The shortest way to the core that never lets a guard strike, or null if there is none. */
export function solveVault(start: VaultState): VaultMove[] | null {
  const key = (v: VaultState) =>
    `${v.hex}|${v.cells}|${v.tiles}|${v.turnsLeft % 2}|${v.guards.map((g) => `${g.hex}${g.goingDown}${g.disabled}`).join()}`;
  let layer: { v: VaultState; path: VaultMove[] }[] = [{ v: start, path: [] }];
  const seen = new Set([key(start)]);
  while (layer.length) {
    const next: typeof layer = [];
    for (const { v, path } of layer) {
      if (v.turnsLeft <= 1) continue;
      const moves: VaultMove[] = [{ action: 'wait', hex: -1 }];
      for (const hex of hexNeighbors(v.hex, v.width, v.height, false)) moves.push({ action: 'move', hex }, { action: 'power', hex });
      for (const m of moves) {
        const w = structuredClone(v);
        const r = stepVault(w, m.action, m.hex);
        if (r.error || r.hits) continue;
        if (r.won) return [...path, m];
        const k = key(w);
        if (!seen.has(k)) {
          seen.add(k);
          next.push({ v: w, path: [...path, m] });
        }
      }
    }
    layer = next;
  }
  return null;
}

/** The cheapest path over real ground, without the first hex. */
export function findPath(terrain: string, width: number, height: number, from: number, to: number) {
  return cheapestPath(width, height, from, to, (h) => TERRAIN_BY_CHAR[terrain[h]].cost)!;
}

type Inside = {
  player: { x: number; y: number };
  planetData(id: string): { surface: { terrain: string; width: number; height: number; vaultHex: number }; profile: { traits: string[] } };
  planetRecords: Record<string, { known: string; used: number[] }>;
};

/** Finishes projects at once, with whatever they need. */
export function learn(sim: VoidwrightSim, ...ids: ResearchId[]): void {
  sim['unlockedResearch'].push(...ids);
}

export class Explorer {
  constructor(
    readonly sim: VoidwrightSim,
    readonly log: SimCommand[] = [],
  ) {}

  get inside() {
    return this.sim as unknown as Inside;
  }

  do(cmd: SimCommand) {
    this.log.push(cmd);
    this.sim.dispatch(cmd);
  }

  /** Puts the ship in orbit. */
  place(planetId: string) {
    const p = this.sim.getSnapshot().activeSystem.planets.find((x) => x.id === planetId)!;
    this.inside.player.x = Math.cos(p.orbitAngle) * p.orbitRadius;
    this.inside.player.y = Math.sin(p.orbitAngle) * p.orbitRadius;
  }

  /** Lands as near as possible to a hex, so a trip there and back is likely to be affordable. */
  landNear(planetId: string, hex: number) {
    const { surface: s } = this.inside.planetData(planetId);
    let best = -1;
    let bestCost = Infinity;
    for (let i = 0; i < s.terrain.length; i++) {
      if (i === hex || TERRAIN_BY_CHAR[s.terrain[i]].rough !== 'L' || hexDistance(i, hex, s.width) > 4) continue;
      const cost = findPath(s.terrain, s.width, s.height, i, hex).cost + findPath(s.terrain, s.width, s.height, hex, i).cost;
      if (cost < bestCost) [best, bestCost] = [i, cost];
    }
    this.do({ type: 'START_EXPEDITION', planetId, hex: best });
  }

  /** Drives by the cheapest way, passing by any sites. */
  drive(to: number) {
    const e = this.sim.getSnapshot().expedition!;
    const { surface: s } = this.inside.planetData(e.planetId);
    for (const hex of findPath(s.terrain, s.width, s.height, e.hex, to).path) {
      if (!this.sim.getSnapshot().expedition) return;
      this.do({ type: 'MOVE_ROVER', hex });
    }
  }

  winVault() {
    const v = this.sim.getSnapshot().expedition!.vault!;
    for (const m of solveVault(v)!) this.do({ type: 'VAULT_ACTION', ...m });
  }

  /** The best hex to settle on among those explored. */
  settlementHex(planetId: string): number {
    const { surface: s } = this.inside.planetData(planetId);
    const { known } = this.inside.planetRecords[planetId];
    return [...known].findIndex((c, i) => (c.charCodeAt(0) - 48) & EXPLORED && TERRAIN_BY_CHAR[s.terrain[i]].buildable && s.vaultHex !== i);
  }

  /** Scans a planet, lands anywhere, and founds a colony beside the lander. */
  settle(planetId: string, outpostId: string) {
    this.place(planetId);
    this.do({ type: 'SURVEY_PLANET', planetId });
    const { surface: s } = this.inside.planetData(planetId);
    const hex = [...s.terrain].findIndex((c, i) => TERRAIN_BY_CHAR[c].rough === 'L' && s.vaultHex !== i);
    this.do({ type: 'START_EXPEDITION', planetId, hex });
    this.do({ type: 'END_EXPEDITION' });
    this.do({ type: 'FOUND_SETTLEMENT', outpostId, hex: this.settlementHex(planetId) });
  }
}

export const siteEpochMs = PLANET_RULES.rules.siteDays * 86_400_000;
