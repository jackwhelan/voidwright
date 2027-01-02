/** The people who write to a pilot. What brings a chapter is decided in server/internal/sim/people.go. */
import data from '../../server/internal/catalog/data/people.json';
import type { ResourceId, SimStateSnapshot, StoryView } from './types';

export interface Chapter {
  title: string;
  text: string[];
  /** Instead of `text`, by the answer that counted. */
  endings?: string[][];
  counts?: boolean;
  answers: { text: string; reply: string }[];
  gift?: { fuel?: number; goods?: Partial<Record<ResourceId, number>>; vein?: boolean; /** The end of a story: its goods go to a warehouse. */ big?: boolean };
}
export interface Person {
  id: string;
  name: string;
  role: string;
  chapters: Chapter[];
}

export const PEOPLE = data.people as unknown as Person[];

/** What somebody says in a chapter, given what the pilot answered before. */
export function textOf(p: Person, chapter: number, answers: readonly number[]): string[] {
  const c = p.chapters[chapter];
  if (!c.endings) return c.text;
  const at = p.chapters.map((x, i) => i < chapter && Boolean(x.counts)).lastIndexOf(true);
  return c.endings[answers[at] ?? 0] ?? c.endings[0];
}

const NOTHING: StoryView = { answers: [] };
/** Older servers know nobody. */
export const storyOf = (snap: SimStateSnapshot, id: string): StoryView => snap.stories?.[id] ?? NOTHING;
/** Those who have written at least once. */
export const peopleMet = (snap: SimStateSnapshot): Person[] => PEOPLE.filter((p) => storyOf(snap, p.id).waiting || storyOf(snap, p.id).answers.length > 0);
export const unreadFrom = (snap: SimStateSnapshot): Person[] => PEOPLE.filter((p) => storyOf(snap, p.id).unread);
