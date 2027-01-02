/** Spaceports, as the screens show them. The rules are in server/internal/planet/port.go and server/internal/sim/ports.go. */
import data from '../../server/internal/catalog/data/ports.json';
import { type BuildingDef, condition, needs, TOWN, townSpots } from './buildings';
import { COLONIES } from './colonies';
import { hexNeighbors } from './planets';
import type { SurfaceView } from './expedition';
import type { ModularStructure, OutpostState, SharedModularStructure } from './types';

export const PORTS = data;
export const PORT = data.building as unknown as BuildingDef;

/** The seven hexes that a spaceport takes, its middle first. */
export const portHexes = (hex: number, width: number, height: number): number[] => [hex, ...hexNeighbors(hex, width, height)];

const PREFIX = 'port:';
/** Whether a station's ID is that of a spaceport. To be docked there is to be landed. */
export const isPort = (stationId: string | null | undefined): boolean => Boolean(stationId?.startsWith(PREFIX));
export const portId = (planetId: string, hub: number): string => `${PREFIX}${planetId}:${hub}`;
/** The planet and the Hub of the colony whose spaceport an ID names. */
export function portPlace(stationId: string): { planetId: string; hub: number } {
  const cut = stationId.lastIndexOf(':');
  return { planetId: stationId.slice(PREFIX.length, cut), hub: Number(stationId.slice(cut + 1)) };
}
/** Whether a station stands in space, and is not a spaceport. */
export const inSpace = (s: ModularStructure | SharedModularStructure): boolean => !s.planetId;

/** Where the middle of a spaceport could be. As CheckPort on the server. */
export const portSpots = (op: OutpostState, v: SurfaceView): Set<number> =>
  op.port || (op.stage ?? 0) < data.stage ? new Set() : townSpots(op, v, data.past, (hex) => ({ ...op, port: { hex, level: 1 } }));

/** The level of a spaceport while ships of the game come there, or 0. Visitors on the server does the same. */
export const visitors = (op: OutpostState): number =>
  op.port && condition(op) >= data.leastCondition && needs(op).every((n) => n.met) ? op.port.level : 0;

/** How much more people earn, and how much faster they come, with visitors. */
export const visitorWages = (op: OutpostState): number => (data.wages[visitors(op) - 1] ?? 0) * (op.speciality === 'trade' ? 1 + COLONIES.speciality.port / 100 : 1);
export const portStage = TOWN.stages[data.stage].name;
