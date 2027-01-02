/** Grand projects, as the screens show them. The rules are in server/internal/planet/project.go and server/internal/sim/projects.go. */
import data from '../../server/internal/catalog/data/projects.json';
import { RESOURCES } from './catalog';
import { hexNeighbors } from './planets';
import type { OutpostState, ProjectState, ResourceId } from './types';

type Goods = Partial<Record<ResourceId, number>>;

export interface ProjectDef {
  id: string;
  name: string;
  text: string;
  effect: string;
  goods: Goods;
  warehouse?: number;
  people?: number;
  research?: number;
  mines?: number;
  /** How much an Orbital Berth adds to the speed of ships being built in its system, and the parts it makes for them. */
  yard?: number;
  parts?: ResourceId[];
}

export const PROJECT_RULES = data;
export const PROJECTS = data.projects as ProjectDef[];
export const PROJECTS_BY_ID = Object.fromEntries(PROJECTS.map((p) => [p.id, p])) as Record<string, ProjectDef>;

/** The seven hexes that a project takes, its middle first. */
export const projectHexes = (hex: number, width: number, height: number): number[] => [hex, ...hexNeighbors(hex, width, height)];

/** What a colony's finished project does, if it has one. */
export const projectWorks = (op: Pick<OutpostState, 'project'>): Partial<ProjectDef> => (op.project?.done && PROJECTS_BY_ID[op.project.kind]) || {};

/** How much of a project has been given, by worth, from 0 to 1. */
export function projectShare(p: Pick<ProjectState, 'kind' | 'credits' | 'given' | 'done'>): number {
  if (p.done) return 1;
  let given = p.credits ?? 0;
  let all = data.credits;
  for (const [id, n] of Object.entries(PROJECTS_BY_ID[p.kind]?.goods ?? {}) as [ResourceId, number][]) {
    given += Math.min(n, p.given?.[id] ?? 0) * RESOURCES[id].basePrice;
    all += n * RESOURCES[id].basePrice;
  }
  return given / all;
}
