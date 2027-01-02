/** What colonies share, and what each is for, as the screens show it. The rules are in server/internal/catalog/colonies.go. */
import data from '../../server/internal/catalog/data/colonies.json';
import type { Governor, OutpostState, RegionTrait, SimStateSnapshot } from './types';
import { GOVERNORS, type GovernorDef } from './governors';

export type Work = 'mines' | 'farms' | 'labs' | 'wages';
export interface SpecialityDef {
  id: string;
  name: string;
  text: string;
  more: Work;
}
export interface RegionColonyDef {
  text: string;
  mines?: number;
  power?: number;
  morale?: number;
  growth?: number;
  raidLevels?: number;
  combatHours?: number;
  precursor?: number;
}
export interface PlanDef {
  id: string;
  name: string;
  text: string;
  suits: string;
}

export const COLONIES = data;
export const SPECIALITIES = data.specialities as SpecialityDef[];
export const PLANS = data.building.plans as PlanDef[];
const REGIONS = data.regions as Partial<Record<RegionTrait, RegionColonyDef>>;

/** What the region around a colony does to it. */
export const regionOf = (op: Pick<OutpostState, 'region'> | undefined): RegionColonyDef | undefined => (op?.region ? REGIONS[op.region] : undefined);

/** What a speciality does to one kind of work. */
export function specialityMult(op: Pick<OutpostState, 'speciality'>, work: Work): number {
  const def = SPECIALITIES.find((s) => s.id === op.speciality);
  return !def ? 1 : def.more === work ? 1 + data.speciality.more / 100 : 1 - data.speciality.less / 100;
}

export const governorDef = (g: Governor | undefined): GovernorDef | undefined => GOVERNORS.types.find((t) => t.id === g?.type);

/** The colony where the governor of this one lives: this one, if they run no other. */
export const homeOf = (snap: Pick<SimStateSnapshot, 'outposts'>, op: OutpostState): OutpostState =>
  (op.governor?.home && snap.outposts.find((o) => o.id === op.governor!.home)) || op;

/** Every colony that the governor of this one runs, their home first. */
export function teamOf(snap: Pick<SimStateSnapshot, 'outposts'>, op: OutpostState): OutpostState[] {
  const home = homeOf(snap, op);
  return [home, ...snap.outposts.filter((o) => o !== home && o.governor?.home === home.id && !o.standIn)];
}
