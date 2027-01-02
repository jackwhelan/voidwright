import type { SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { CHAPTERS, type Go, loadMemory, type Memory, nextStep, type NextStep, progress, type Progress, remember, saveMemory, type Step, type View } from './guide';
import { icon } from './icons';
import { meterHtml, rowHtml } from './ui-kit';

/** Opens the page with all chapters, from any screen. A button with `data-open-goals` does the same. */
export function openGoals(): void {
  window.dispatchEvent(new CustomEvent('vw-open-goals'));
}

const number = (n: number): string => Math.floor(n).toLocaleString('en-US');

/** One row for other screens that says how far the pilot is. It needs no binding. */
export function goalsRowHtml(snap: SimStateSnapshot): string {
  const p = progress({ s: snap, m: loadMemory(snap) });
  return rowHtml({ icon: 'ui_flag', title: `Goals, chapter ${p.current + 1} of ${p.chapters.length}`, sub: p.goal ? `Next: ${p.goal.title}` : 'All done', attrs: 'data-open-goals data-testid="goals-row"' });
}

function meterOf(step: Step): string {
  const m = step.meter;
  return m ? `<div class="vw-guide-meter"><span>${m.label}</span>${meterHtml(m.have, m.need, m.have >= m.need ? 'good' : 'warn')}<span>${number(m.have)} of ${number(m.need)}</span></div>` : '';
}

/** How much of a chapter is done, as a ring around a picture or a number. */
const ring = (done: number, of: number, inside: string): string =>
  `<span class="vw-guide-ring" style="--share:${of ? Math.round((done / of) * 100) : 0}%"><span>${inside}</span></span>`;

/** The card on the flight screen. */
export function cardHtml(step: NextStep, p: Progress): string {
  const c = p.chapters[p.current];
  return `<div class="vw-guide-card ${step.tone ? `is-${step.tone}` : ''}" data-testid="guide-card" data-step="${step.id}">
    <div class="vw-guide-head">
      ${step.urgent ? `<span class="vw-guide-ring is-plain"><span>${icon(step.icon)}</span></span>` : ring(c.done, c.items.length, icon(step.icon))}
      <div><small>${step.urgent ? 'Right now' : 'Next step'}</small><strong>${escapeHtml(step.title)}</strong></div>
      <button type="button" class="vw-guide-fold" data-guide="fold" aria-label="Fold this away">${icon('ui_close')}</button>
    </div>
    <p>${escapeHtml(step.text)}</p>
    ${meterOf(step)}
    <div class="vw-guide-actions">
      ${step.go && step.button ? `<button type="button" class="vw-btn vw-btn-primary" data-guide="go" data-testid="guide-go">${escapeHtml(step.button)}</button>` : ''}
      <button type="button" class="vw-btn vw-btn-ghost" data-guide="why">${step.urgent ? 'All goals' : 'Why this?'}</button>
    </div>
  </div>`;
}

export const flagHtml = (pressing: boolean): string =>
  `<button type="button" class="vw-guide-flag ${pressing ? 'is-pressing' : ''}" data-guide="unfold" data-testid="guide-flag" aria-label="Show the next step">${icon('ui_flag')}</button>`;

export interface PageState {
  /** Chapters that the pilot opened or closed, by number. */
  chapters: Record<number, boolean>;
  /** The milestone that is open. */
  open: string | null;
  more: boolean;
}

/** The page with all chapters. */
export function goalsHtml(v: View, p: Progress, state: PageState): string {
  const now = p.current + 1;
  const last = now + 1; // further chapters wait behind one line
  const shown = p.chapters.filter((c) => state.more || c.number <= last);
  const rest = p.chapters.length - shown.length;
  return `<p class="vw-guide-lead">${p.goal ? `Chapter ${now} of ${p.chapters.length}. Take them in any order you like. They give no reward, and nothing is lost if you leave one out.` : 'You have reached every goal there is.'}</p>
  ${shown
    .map((c) => {
      const all = c.done === c.items.length;
      const open = state.chapters[c.number] ?? (c.number === now && !!p.goal);
      return `<section class="vw-guide-chapter ${all ? 'is-done' : c.number === now ? 'is-now' : ''}">
        <button type="button" class="vw-guide-chapter-head" data-chapter="${c.number}" aria-expanded="${open}">
          ${all ? `<span class="vw-guide-tick">${icon('ui_check')}</span>` : ring(c.done, c.items.length, String(c.number))}
          <span class="vw-row-text"><strong>${c.title}</strong><small>${open || c.done ? `${c.done} of ${c.items.length} done` : c.about}</small></span>
          ${icon(open ? 'ui_down' : 'ui_next')}
        </button>
        ${open ? `<div class="vw-guide-list">${c.items.map((x) => milestoneHtml(v, x, x.milestone === p.goal, state.open === null ? x.milestone === p.goal : state.open === x.milestone.id)).join('')}</div>` : ''}
      </section>`;
    })
    .join('')}
  ${rest > 0 ? `<button type="button" class="vw-btn vw-btn-ghost vw-guide-more" data-more>${rest} more ${rest === 1 ? 'chapter' : 'chapters'}, up to cities and cruisers</button>` : ''}`;
}

function milestoneHtml(v: View, x: Progress['chapters'][0]['items'][0], now: boolean, open: boolean): string {
  const { milestone: m, done, skipped } = x;
  const mark = done ? `<span class="vw-guide-tick">${icon('ui_check')}</span>` : `<span class="vw-guide-dot ${now ? 'is-now' : ''}"></span>`;
  const step = open && !done ? m.step(v) : null;
  return `<div class="vw-guide-item ${done ? 'is-done' : ''} ${now ? 'is-now' : ''}">
    <button type="button" class="vw-guide-item-head" data-milestone="${m.id}" aria-expanded="${open}">${mark}<span>${m.title}</span>${skipped && !done ? '<small>Left out</small>' : now ? '<small>Next</small>' : ''}</button>
    ${
      open
        ? `<div class="vw-guide-item-body"><p>${m.why}</p>${
            step
              ? `${meterOf(step)}<div class="vw-guide-actions">${step.go && step.button ? `<button type="button" class="vw-btn ${now ? 'vw-btn-primary' : ''}" data-do="${m.id}">${escapeHtml(step.button)}</button>` : ''}
                 <button type="button" class="vw-btn vw-btn-ghost" data-skip="${m.id}">${skipped ? 'Put it back' : 'Leave it out'}</button></div>`
              : ''
          }</div>`
        : ''
    }
  </div>`;
}

/** The card, its flag and the page with the chapters. */
export class Guide {
  isOpen = false;
  private page: PageState = { chapters: {}, open: null, more: false };
  private game = '';
  private m: Memory = {};
  private v: View | null = null;
  private p: Progress | null = null;
  private step: NextStep | null = null;
  private readAt = 0;
  private lastCard = '';
  private lastPage = '';

  /** `go` does what a button says, and `opened` closes other screens first. */
  constructor(
    private readonly go: (go: Go) => void,
    private readonly opened: () => void,
  ) {
    window.addEventListener('vw-open-goals', () => this.open());
    document.addEventListener('click', (e) => {
      if ((e.target as Element | null)?.closest?.('[data-open-goals]')) openGoals();
    });
    document.getElementById('guide-box')?.addEventListener('click', (e) => {
      const act = (e.target as Element).closest<HTMLElement>('[data-guide]')?.dataset.guide;
      if (act === 'go' && this.step?.go) this.go(this.step.go);
      else if (act === 'why') openGoals();
      else if (act === 'fold' || act === 'unfold') this.keep({ ...this.m, folded: act === 'fold' });
    });
    document.getElementById('btn-close-goals')?.addEventListener('click', () => this.close());
    document.getElementById('goals-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.close();
    });
    document.getElementById('goals-body')?.addEventListener('click', (e) => this.onPage(e.target as Element));
  }

  open(): void {
    this.opened();
    this.isOpen = true;
    this.page = { chapters: {}, open: null, more: false };
    this.lastPage = '';
    document.getElementById('goals-modal')?.classList.remove('hidden');
    this.drawPage(true);
    document.getElementById('goals-body')!.scrollTop = 0;
  }

  close(): void {
    this.isOpen = false;
    document.getElementById('goals-modal')?.classList.add('hidden');
  }

  /** Call on every redraw. `show` is false while another screen or a fight is in front. */
  update(snap: SimStateSnapshot, show: boolean, force = false): void {
    const box = document.getElementById('guide-box');
    if (!box) return;
    const now = performance.now();
    // A trip to a planet is over by the time that the card is back, so it has to be noticed behind its screen.
    if (snap.expedition && !this.m.landed) this.read(snap);
    // Looking through the whole map for the next step is not worth doing ten times a second.
    if ((show || this.isOpen) && (force || !this.v || now - this.readAt > 500 || snap.player.dockedStationId !== this.v.s.player.dockedStationId)) {
      this.readAt = now;
      this.read(snap);
      this.drawCard(box);
      if (this.isOpen) this.drawPage();
    }
    box.classList.toggle('hidden', !show || !box.firstChild);
    this.stack(box);
  }

  private read(snap: SimStateSnapshot): void {
    const game = `${snap.multiplayer?.playerId ?? ''}:${snap.worldSeed}`;
    if (game !== this.game) {
      this.game = game;
      this.m = loadMemory(snap);
    }
    const m = remember(snap, this.m);
    if (m !== this.m) saveMemory(snap, m);
    this.m = m;
    this.v = { s: snap, m };
    this.p = progress(this.v);
    this.step = nextStep(this.v, this.p);
  }

  private keep(m: Memory): void {
    if (!this.v) return;
    this.m = m;
    saveMemory(this.v.s, m);
    this.read(this.v.s);
    this.drawCard(document.getElementById('guide-box')!, true);
    this.stack(document.getElementById('guide-box')!);
    if (this.isOpen) this.drawPage(true);
  }

  /** Without `force` it leaves a button alone while it is being pressed. */
  private drawCard(box: HTMLElement, force = false): void {
    const { p, step } = this;
    const html = !p || !step ? '' : this.m.folded ? flagHtml(step.urgent) : cardHtml(step, p);
    if (html === this.lastCard || (!force && box.querySelector(':active'))) return;
    this.lastCard = html;
    const focus = (document.activeElement as HTMLElement | null)?.dataset.guide;
    const had = box.contains(document.activeElement);
    box.innerHTML = html;
    if (had && focus) box.querySelector<HTMLElement>(`[data-guide="${focus === 'fold' ? 'unfold' : focus === 'unfold' ? 'fold' : focus}"]`)?.focus();
  }

  private drawPage(force = false): void {
    const body = document.getElementById('goals-body');
    if (!body || !this.v || !this.p) return;
    const html = goalsHtml(this.v, this.p, this.page);
    if (html === this.lastPage || (!force && body.querySelector(':active'))) return;
    this.lastPage = html;
    const el = body.contains(document.activeElement) ? (document.activeElement as HTMLElement) : null;
    const [key, id] = Object.entries({ ...el?.dataset })[0] ?? [];
    const top = body.scrollTop;
    body.innerHTML = html;
    body.scrollTop = top;
    if (key) body.querySelector<HTMLElement>(`[data-${key}="${id}"]`)?.focus({ preventScroll: true });
  }

  private onPage(at: Element): void {
    if (!this.v || !this.p) return;
    const d = at.closest<HTMLElement>('button')?.dataset;
    if (!d) return;
    const head = at.closest<HTMLElement>('[aria-expanded]')?.getAttribute('aria-expanded') === 'true';
    if (d.chapter) this.page.chapters[Number(d.chapter)] = !head;
    else if (d.milestone) this.page.open = head ? '' : d.milestone;
    else if (d.more !== undefined) this.page.more = true;
    else if (d.skip) {
      const had = this.m.skipped ?? [];
      return this.keep({ ...this.m, skipped: had.includes(d.skip) ? had.filter((x) => x !== d.skip) : [...had, d.skip] });
    } else if (d.do) {
      const go = CHAPTERS.flatMap((c) => c.milestones).find((m) => m.id === d.do)?.step(this.v).go;
      this.close();
      if (go) this.go(go);
      return;
    }
    this.drawPage(true);
  }

  /** Puts the card under the warnings at the top of the view, and short messages under the card. */
  private stack(box: HTMLElement): void {
    const notices = document.querySelector<HTMLElement>('.vw-notices');
    if (!notices) return;
    const phone = window.innerWidth <= 900;
    const shown = !box.classList.contains('hidden');
    const warnings = [...notices.children].filter((el): el is HTMLElement => el instanceof HTMLElement && el.id !== 'mobile-toast' && !el.classList.contains('hidden'));
    const tall = warnings.reduce((h, el) => h + el.offsetHeight + 6, 0);
    const rover = document.getElementById('btn-rover');
    const pill = rover && !rover.classList.contains('hidden') ? rover.offsetHeight + 6 : 0;
    const top = phone ? 10 : 12;
    const side = phone && window.innerHeight <= 500 && shown; // a phone on its side has room beside the card only
    const beside = side || (!phone && notices.offsetLeft - notices.offsetWidth / 2 >= 12 + box.offsetWidth + 8);
    const y = top + (beside ? 0 : tall);
    if (rover) rover.style.top = phone && shown && pill ? `${y}px` : '';
    if (rover && side && pill) rover.style.top = `${notices.offsetTop + tall}px`;
    box.style.top = `${y + (phone && !side ? pill : 0)}px`;
    const flag = this.m.folded;
    notices.style.setProperty('--toast-gap', phone && shown ? `${pill + (flag || side ? 0 : box.offsetHeight + 6)}px` : '');
    notices.style.setProperty('--toast-left', phone && shown && flag && !side ? '54px' : '');
    // Who flies along stands below all of it.
    const strip = document.getElementById('wing-strip');
    if (strip) strip.style.top = `${Math.max(notices.offsetTop + notices.offsetHeight, shown && box.offsetHeight ? box.offsetTop + box.offsetHeight : 0, pill ? rover!.offsetTop + pill : 0) + 6}px`;
  }
}
