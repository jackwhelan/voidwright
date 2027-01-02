import { RESOURCES } from '../sim-core/catalog';
import { type Chapter, PEOPLE, peopleMet, type Person, storyOf, textOf, unreadFrom } from '../sim-core/people';
import { isOpenLetter, type Letter, unreadLetters } from '../sim-core/lives';
import type { ResourceId, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { faceSvg } from './crew-ui';
import { bindFolds, foldHtml } from './open-row';
import { pageHeadHtml, rowHtml } from './ui-kit';
import { icon } from './icons';

/**
 * Messages from people: a face on the flight screen while one is unread, and the page to read and answer them.
 * Nothing opens by itself. The texts are in people.json, and the pictures in src/people/.
 */

const PICTURES = Object.fromEntries(
  Object.entries(import.meta.glob<string>('../people/*.{webp,png,jpg}', { query: '?url', import: 'default', eager: true })).map(([path, url]) => [path.split('/').pop()!.split('.')[0], url]),
);
/** What each is known by, also where there is no picture yet. */
const COLORS: Record<string, string> = { maren: '#e5a445', rook: '#c98a55', ilse: '#e05a4f', sethi: '#4cc9c0', tully: '#a78be0' };

export function portraitHtml(p: Person, size: 'sm' | 'lg' = 'sm'): string {
  const style = `style="--who:${COLORS[p.id] ?? '#8a94a3'}"`;
  return PICTURES[p.id]
    ? `<span class="vw-portrait is-${size}" ${style}><img src="${PICTURES[p.id]}" alt=""></span>`
    : `<span class="vw-portrait is-${size}" ${style} aria-hidden="true">${p.name.replace(/^Dr\. /, '')[0]}</span>`;
}

const OFF_KEY = 'voidwright_people_off';
export const peopleWrite = (): boolean => {
  try {
    return window.localStorage.getItem(OFF_KEY) !== '1';
  } catch {
    return true;
  }
};
export function setPeopleWrite(on: boolean): void {
  try {
    if (on) window.localStorage.removeItem(OFF_KEY);
    else window.localStorage.setItem(OFF_KEY, '1');
  } catch {
    // Without room on the device they go on writing.
  }
}

/** How many wait to be read, or 0 if the player wants none. */
export const unreadCount = (snap: SimStateSnapshot): number => (peopleWrite() ? unreadFrom(snap).length + unreadLetters(snap).length : 0);

/** Opens the messages from any screen. A button with `data-open-people` does the same. */
const OPEN = 'vw-open-people';
const openPeople = (id: string): void => void window.dispatchEvent(new CustomEvent(OPEN, { detail: id }));

const personRow = (snap: SimStateSnapshot, p: Person): string => {
  const s = storyOf(snap, p.id);
  const now = s.unread ? 'Wrote to you' : s.waiting ? 'Waits for your answer' : p.role;
  return `<button type="button" class="vw-row ${s.unread ? 'is-warn' : ''}" data-open-people="${p.id}">${portraitHtml(p)}<span class="vw-row-text"><strong>${p.name}</strong><small>${now}</small></span>${s.unread ? '<em class="vw-new-dot" aria-label="New"></em>' : ''}${icon('ui_next')}</button>`;
};

/** One from the crew or a captain, in the same place as those from people. */
const letterId = (l: Letter): string => `letter:${l.id}`;
const letterRow = (l: Letter): string =>
  `<button type="button" class="vw-row ${l.unread ? 'is-warn' : ''}" data-open-people="${letterId(l)}">${faceSvg(l)}<span class="vw-row-text"><strong>${escapeHtml(l.from)}</strong><small>${l.unread ? 'Wrote to you' : isOpenLetter(l) ? 'Waits for your answer' : escapeHtml(l.title)}</small></span>${l.unread ? '<em class="vw-new-dot" aria-label="New"></em>' : ''}${icon('ui_next')}</button>`;
/** New ones first, then those with a question, then the newest. */
const lettersInOrder = (snap: SimStateSnapshot): Letter[] => {
  const rank = (l: Letter) => (l.unread ? 0 : isOpenLetter(l) ? 1 : 2);
  return [...(snap.letters ?? [])].sort((a, b) => rank(a) - rank(b) || b.id - a.id);
};

/** People first who wrote, then those who wait for an answer. */
const inOrder = (snap: SimStateSnapshot): Person[] => {
  const rank = (p: Person) => (storyOf(snap, p.id).unread ? 0 : storyOf(snap, p.id).waiting ? 1 : 2);
  return peopleMet(snap).sort((a, b) => rank(a) - rank(b));
};

/** For the Jobs tab of a station: those with something to say, and the way to everything they said before. */
export function peopleJobsHtml(snap: SimStateSnapshot): string {
  const met = peopleWrite() ? inOrder(snap) : [];
  const rows = met.filter((p) => storyOf(snap, p.id).waiting);
  const letters = peopleWrite() ? lettersInOrder(snap) : [];
  const from = met.length + new Set(letters.map((l) => l.from)).size;
  const all = rowHtml({ icon: 'ui_crew', title: 'All messages', sub: `From ${from} ${from === 1 ? 'person' : 'people'}`, attrs: 'data-open-people=""' });
  return from ? `<div class="vw-group" data-testid="people-jobs"><div class="vw-group-head"><h3>Messages</h3></div><div class="vw-rows">${rows.map((p) => personRow(snap, p)).join('')}${letters.filter((l) => l.unread || isOpenLetter(l)).map(letterRow).join('')}${all}</div></div>` : '';
}

/** What is in the texts: plain words, and `*this*` for what was written by hand. They are the game's own, never a player's. */
const spoken = (text: string): string => text.replace(/\*([^*]+)\*/g, '<em>$1</em>');
/** The same for what can hold a name that a player chose. */
export const spokenSafe = (text: string): string => spoken(escapeHtml(text));
const linesHtml = (lines: string[]): string => lines.map((t) => `<p>${spoken(t)}</p>`).join('');

export function giftText(c: Chapter): string {
  const g = c.gift;
  if (!g) return '';
  const goods = (Object.entries(g.goods ?? {}) as [ResourceId, number][]).map(([id, n]) => `${n} ${RESOURCES[id].name}`);
  const all = [...(g.fuel ? [`up to ${g.fuel} fuel`] : []), ...goods, ...(g.vein ? ['a very rare ore on your map'] : [])];
  return all.length > 1 ? `${all.slice(0, -1).join(', ')} and ${all.at(-1)}` : all[0];
}

const answeredHtml = (p: Person, chapter: number, answers: readonly number[]): string => {
  const c = p.chapters[chapter];
  const a = c.answers[answers[chapter]];
  const gift = giftText(c);
  return `<div class="vw-talk">${linesHtml(textOf(p, chapter, answers))}<p class="vw-talk-you"><small>You</small>${a.text}</p><p>${spoken(a.reply)}</p>${gift ? `<p class="vw-talk-gift">${icon('ui_check')}They gave you ${gift}.${c.gift?.big ? ' Look in your warehouse.' : ''}</p>` : ''}</div>`;
};

/** Everybody who has written so far. */
export function peopleListHtml(snap: SimStateSnapshot): string {
  const met = inOrder(snap);
  const letters = lettersInOrder(snap);
  if (!met.length && !letters.length) return '<p class="vw-muted-note">Nobody has written to you yet. People will, as you get around.</p>';
  const more = PEOPLE.length - met.length;
  const people = met.length ? `<div class="vw-rows" data-testid="people-list">${met.map((p) => personRow(snap, p)).join('')}</div>` : '';
  const crew = letters.length ? `<h3 class="vw-sub-head">Crew and captains</h3><div class="vw-rows" data-testid="letter-list">${letters.map(letterRow).join('')}</div>` : '';
  const first = letters.some((l) => l.unread) && !met.some((p) => storyOf(snap, p.id).unread);
  return `${first ? crew + people : people + crew}${more ? `<p class="vw-muted-note">${more === 1 ? 'One more person' : `${more} more people`} may write to you one day.</p>` : ''}`;
}

/** One person. `just` is the chapter that was answered a moment ago, whose reply is still to be read. */
export function personHtml(snap: SimStateSnapshot, p: Person, just: number | null): string {
  const s = storyOf(snap, p.id);
  const done = s.answers.length;
  const head = `<div class="vw-person-head">${portraitHtml(p, 'lg')}<div><strong>${p.name}</strong><small>${p.role}</small></div></div>`;
  const shown = just !== null && just < done ? just : null;
  let now = '';
  if (shown !== null) now = `<section class="vw-letter">${answeredHtml(p, shown, s.answers)}</section>`;
  else if (s.waiting) {
    const c = p.chapters[done];
    now = `<section class="vw-letter" data-testid="letter"><div class="vw-talk">${linesHtml(textOf(p, done, s.answers))}</div>
      <div class="vw-answers">${c.answers.map((a, i) => `<button type="button" class="vw-btn vw-answer" data-answer="${i}" data-chapter="${done}">${a.text}</button>`).join('')}</div></section>`;
  } else now = `<p class="vw-muted-note">${done >= p.chapters.length ? 'That was their story.' : 'Nothing new. They will write again as you get around.'}</p>`;
  const before = s.answers.map((_, i) => i).filter((i) => i !== shown).reverse();
  return `${head}${now}${before.length ? `<h3 class="vw-sub-head">Before</h3>${before.map((i) => foldHtml(`talk-${p.id}-${i}`, p.chapters[i].title, answeredHtml(p, i, s.answers))).join('')}` : ''}`;
}

/** One letter, with its answers or what came of the one that was given. */
export function letterHtml(l: Letter): string {
  const given = l.answers?.[l.chosen ?? -1];
  const reply = given !== undefined
    ? `<p class="vw-talk-you"><small>${l.alone ? 'You didn\'t answer, so they chose' : 'You'}</small>${escapeHtml(given)}</p>${l.reply ? `<p>${spokenSafe(l.reply)}</p>` : ''}${l.got ? `<p class="vw-talk-got">${escapeHtml(l.got)}</p>` : ''}`
    : '';
  const answers = isOpenLetter(l) ? `<div class="vw-answers">${l.answers!.map((a, i) => `<button type="button" class="vw-btn vw-answer" data-letter="${l.id}" data-answer="${i}">${escapeHtml(a)}</button>`).join('')}</div>` : '';
  return `<div class="vw-person-head">${faceSvg(l, 96)}<div><strong>${escapeHtml(l.from)}</strong><small>${escapeHtml(l.line)}</small></div></div>
    <section class="vw-letter" data-testid="letter"><strong class="vw-letter-title">${escapeHtml(l.title)}</strong><div class="vw-talk">${l.text.map((t) => `<p>${spokenSafe(t)}</p>`).join('')}${reply}</div>${answers}</section>`;
}

/** The face on the flight screen, and the page behind it. */
export class People {
  isOpen = false;
  private who: string | null = null;
  private fromList = false;
  private just: number | null = null;
  private read = 0;
  private last = '';
  private lastFace = '';
  private snap: SimStateSnapshot | null = null;

  /** `opened` closes what would lie over the page. */
  constructor(
    private readonly dispatch: (cmd: SimCommand) => void,
    private readonly opened: () => void,
  ) {
    window.addEventListener(OPEN, (e) => this.open((e as CustomEvent<string>).detail));
    document.addEventListener('click', (e) => {
      const at = (e.target as Element | null)?.closest?.<HTMLElement>('[data-open-people]');
      if (at) openPeople(at.dataset.openPeople ?? '');
    });
    document.getElementById('btn-people')?.addEventListener('click', () => {
      const ids = this.snap ? [...unreadFrom(this.snap).map((p) => p.id), ...unreadLetters(this.snap).map(letterId)] : [];
      openPeople(ids.length === 1 ? ids[0] : '');
    });
    document.getElementById('btn-close-people')?.addEventListener('click', () => this.close());
    document.getElementById('people-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.close();
    });
    document.getElementById('people-body')?.addEventListener('click', (e) => this.onPage(e.target as Element));
  }

  /** One person, or the list of all for ''. */
  open(id = ''): void {
    if (!this.isOpen) this.opened();
    this.fromList = this.isOpen && !this.who;
    this.isOpen = true;
    this.who = id || null;
    this.just = null;
    this.last = '';
    document.getElementById('people-modal')?.classList.remove('hidden');
    this.draw();
    document.getElementById('people-body')!.scrollTop = 0;
  }

  close(): void {
    this.isOpen = false;
    document.getElementById('people-modal')?.classList.add('hidden');
  }

  /** From a person back to the list they were opened from. */
  back(): void {
    if (this.who && this.fromList) this.open();
    else this.close();
  }

  /** Call on every redraw. `show` is false while something else is in front, so a message never comes up in a fight or a jump. */
  update(snap: SimStateSnapshot, show: boolean): void {
    this.snap = snap;
    const face = document.getElementById('btn-people');
    const unread = show && peopleWrite() ? [...unreadFrom(snap).map((p) => ({ from: p.name, html: portraitHtml(p) })), ...unreadLetters(snap).map((l) => ({ from: l.from, html: `<span class="vw-portrait">${faceSvg(l, 52)}</span>` }))] : [];
    const html = unread.length ? `${unread[0].html}<em class="vw-new-dot">${unread.length > 1 ? unread.length : ''}</em>` : '';
    if (face && html !== this.lastFace) {
      this.lastFace = html;
      face.innerHTML = html;
      face.setAttribute('aria-label', unread.length > 1 ? `${unread.length} new messages` : unread.length ? `A message from ${unread[0].from}` : '');
      face.classList.toggle('hidden', !html);
    }
    if (this.isOpen) this.draw();
  }

  private draw(): void {
    const body = document.getElementById('people-body');
    const { snap } = this;
    if (!body || !snap) return;
    const p = PEOPLE.find((x) => x.id === this.who);
    if (p && storyOf(snap, p.id).unread && this.just === null) this.dispatch({ type: 'READ_STORY', person: p.id, chapter: storyOf(snap, p.id).answers.length });
    const letter = p ? undefined : snap.letters?.find((l) => letterId(l) === this.who);
    if (letter?.unread && this.read !== letter.id) {
      this.read = letter.id;
      this.dispatch({ type: 'READ_LETTER', id: letter.id });
    }
    const top = this.fromList ? pageHeadHtml('All messages', '', 'data-people-back') : '';
    const html = letter ? top + letterHtml(letter) : p ? top + personHtml(snap, p, this.just) : peopleListHtml(snap);
    if (html === this.last || body.querySelector(':active')) return;
    this.last = html;
    body.innerHTML = html;
    bindFolds(body);
    // Right after an answer, the reply and the gift must not hide below the screen.
    if ((p || letter) && this.just !== null) body.querySelector('.vw-letter')?.scrollIntoView({ block: 'end' });
  }

  private onPage(at: Element): void {
    if (at.closest('[data-people-back]')) return this.open();
    const b = at.closest<HTMLButtonElement>('[data-answer]');
    if (!b || !this.who) return;
    if (b.dataset.letter) {
      b.parentElement!.querySelectorAll('button').forEach((x) => (x.disabled = true));
      b.classList.add('is-chosen');
      this.just = 0; // to show the reply
      return this.dispatch({ type: 'ANSWER_LETTER', id: Number(b.dataset.letter), answer: Number(b.dataset.answer) });
    }
    const chapter = Number(b.dataset.chapter);
    b.parentElement!.querySelectorAll('button').forEach((x) => (x.disabled = true)); // until the server has heard it
    b.classList.add('is-chosen');
    this.just = chapter;
    this.dispatch({ type: 'ANSWER_STORY', person: this.who, chapter, answer: Number(b.dataset.answer) });
  }
}
