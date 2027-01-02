/** What the menus say about governors. The rules are in server/internal/planet/governor.go. */
import data from '../../server/internal/catalog/data/governors.json';

export interface GovernorDef {
  id: string;
  name: string;
  word: string;
  text: string;
  research?: string;
  colonies?: number; // that the owner must have
  credits: number;
  runs: number; // colonies at most
  everyDays: number;
  margin: number; // percent
  trustStep?: number; // more margin for each council on time
  trustMost?: number;
  lateStep?: number;
  lateMost?: number;
  unrestDays?: number;
  sleepDays?: number;
  leadDays: number; // without a council until the colony declines
  fallPerDay?: number;
  parts?: number; // maintenance parts, as a share of the usual
}
export interface CouncilDef {
  id: string;
  name: string;
  text: string;
  choices: { label: string; text: string; credits?: number; ore?: number; morale?: number; population?: number; boost?: number; data?: number }[];
}

export const GOVERNORS = { ...data, types: data.types as GovernorDef[] };
export const COUNCILS = Object.fromEntries((data.councils as CouncilDef[]).map((c) => [c.id, c])) as Record<string, CouncilDef>;
