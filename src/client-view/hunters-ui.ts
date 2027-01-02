import { habitOf, HUNTERS, hunterAwake, hunterWaits, huntOf, lookOf, slotOf, weaknessOf } from '../sim-core/hunters';
import { starById } from '../sim-core/galaxy';
import { PEOPLE, unreadFrom } from '../sim-core/people';
import { skyEvent } from '../sim-core/sky';
import { HULLS } from '../sim-core/catalog';
import type { HunterView, SimCommand, SimStateSnapshot, Trophy } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { icon } from './icons';
import { peopleWrite, portraitHtml } from './people-ui';
import { longTime } from './sky-ui';
import { rowHtml } from './ui-kit';

/** The named hunters of the Hive: the page with what the pilot knows of each, the ways to it, and the line in the bar. */

export const HUNTER_COLOR = '#ff8a5c';

const who = PEOPLE.find((p) => p.id === HUNTERS.person)!;
const starName = (snap: SimStateSnapshot, id: string) => escapeHtml(starById(snap.knownStars, id)?.name ?? 'a far star');

/** A picture of a hunter, or what one looks like to somebody who has not seen it. */
const pictureHtml = (look: string, scar: boolean): string =>
  look ? `<span class="vw-hunter-pic">${icon(`hunter_${look}${scar ? '_scar' : ''}`, 'lg')}</span>` : `<span class="vw-hunter-pic is-unknown">?</span>`;

/** Whether a pilot can find one now. */
const placed = (h: HunterView): boolean => Boolean(h.systemId);

/** How it stands with one, in a line. */
export function hunterLine(snap: SimStateSnapshot, h: HunterView): string {
  if (h.state === 'gone') return `Dead. Another comes in ${longTime(h.backSec ?? 0)}`;
  const near = `near ${starName(snap, h.aroundId)}`;
  if (h.fights) return 'It is here!';
  if (h.state === 'lair') return placed(h) ? `Scarred. Hides in ${starName(snap, h.systemId!)}` : `Scarred. Hides ${near}`;
  return placed(h) ? `Now in ${starName(snap, h.systemId!)}` : `Hunts ${near}`;
}

/** What Ilse says at the top, about what matters most now. */
function words(snap: SimStateSnapshot): string {
  const { hunters, trophies } = huntOf(snap);
  const last = trophies.at(-1);
  const ran = hunters.find((h) => h.state === 'lair' && h.fought);
  const known = hunters.find((h) => h.state === 'roams' && placed(h));
  if (ran) return `${escapeHtml(ran.name)} ran from you. I have seen that twice in my life, and one of those times it was late for something. Go and finish it. It won't run again.`;
  if (known) return `So that is where ${escapeHtml(known.name)} sleeps. Eat something first. I have sent people out on an empty stomach, and I still think about the sandwiches.`;
  if (last) return `I crossed out ${escapeHtml(last.name)} myself. I used the good pen. There are names on my other list too, and they would have liked you.`;
  if (hunters.some((h) => h.traces > 0)) return 'You found a trace of one. Keep looking through the wrecks out there. After the second trace it knows about you too. I am told that counts as an introduction.';
  return 'Five of them are larger than the rest. We gave them names, because the form had a box for it. Search the wrecks of Hive ships in their regions, and you will find out who did it.';
}

const isNew = (snap: SimStateSnapshot): boolean => {
  const hunt = huntOf(snap);
  return !hunt.seen && hunt.hunters.length > 0 && peopleWrite();
};

/** The one worth a word in a list: here, known, or traced. */
const first = (snap: SimStateSnapshot): HunterView | undefined => {
  const rank = (h: HunterView) => (h.fights ? 5 : h.state === 'gone' ? 0 : h.state === 'lair' && h.fought ? 4 : placed(h) ? 3 : h.traces);
  return huntOf(snap).hunters.slice().sort((a, b) => rank(b) - rank(a))[0];
};

const summary = (snap: SimStateSnapshot): string => {
  const h = first(snap);
  return h && (h.traces > 0 || h.fought) && h.state !== 'gone' ? `${escapeHtml(h.name)}: ${hunterLine(snap, h)}` : 'Five large Hive ships, each with a name';
};

/** For the Jobs tab of a station. */
export function huntersJobsHtml(snap: SimStateSnapshot): string {
  if (!huntOf(snap).hunters.length) return '';
  const row = `<button type="button" class="vw-row ${isNew(snap) ? 'is-warn' : ''}" data-open-hunters>${portraitHtml(who)}<span class="vw-row-text"><strong>Hive hunters</strong><small>${summary(snap)}</small></span>${isNew(snap) ? '<em class="vw-new-dot" aria-label="New"></em>' : ''}${icon('ui_next')}</button>`;
  return `<div class="vw-group" data-testid="hunters-jobs"><div class="vw-rows">${row}</div></div>`;
}

/** The same for the menu of the flight screen. */
export function huntersMenuHtml(snap: SimStateSnapshot): string {
  return huntOf(snap).hunters.length ? rowHtml({ icon: 'ui_hunter', title: 'Hive hunters', sub: summary(snap), tone: isNew(snap) ? 'warn' : '', attrs: 'data-open-hunters' }) : '';
}

const unknown = (text: string) => `<li class="is-unknown">${icon('ui_lock')}<span>${text}</span></li>`;
const known = (sign: string, title: string, text: string) => `<li>${icon(sign)}<span><strong>${title}</strong>${text}</span></li>`;

/** What to do next about one. */
function nextHtml(snap: SimStateSnapshot, h: HunterView): string {
  const map = (id: string, text: string, main: boolean) => `<button type="button" class="vw-btn ${main ? 'vw-btn-primary' : 'vw-btn-accent'}" data-hunt-map="${id}" data-hunter="${h.id}">${text}</button>`;
  if (h.state === 'gone') return '';
  if (h.fights) return `<p class="vw-hunt-next">${h.state === 'lair' ? 'It is awake, and this time it stays until the end.' : 'It is awake. When it is badly hurt it will run, once.'}</p>`;
  if (h.systemId === snap.currentSystemId) return '<p class="vw-hunt-next">It is in this system. Fly to the ring, and it wakes.</p>';
  if (placed(h)) return `<p class="vw-hunt-next">${h.state === 'lair' ? 'Finish it in its lair. It no longer runs, but it has company.' : 'Go there and fight it. When it is badly hurt it will run, once.'}</p>${map(h.systemId!, 'Show on map', true)}`;
  const star = starName(snap, h.aroundId);
  const text = h.traces === 0 ? `Fly to a system near ${star}. Destroy Hive ships, and search their wrecks until the ring is full.` : h.traces >= HUNTERS.comesAt ? 'One more wreck shows you where it is. Or work near there, and it may come for you.' : 'Search more wrecks of Hive ships there. The next one shows its other habit.';
  return `<p class="vw-hunt-next">${text}</p>${map(h.aroundId, 'Show region on map', false)}`;
}

function bodyHtml(snap: SimStateSnapshot, h: HunterView): string {
  const look = lookOf(h.look);
  const slot = slotOf(h);
  const scar = h.scarBy?.length ? `<p class="vw-hunt-scar">Its scar is from ${h.scarBy.map((n) => (!snap.multiplayer || n === snap.multiplayer.callsign ? 'you' : escapeHtml(n))).join(', ')}.</p>` : '';
  if (h.state === 'gone') return `<p class="vw-muted-note">${look ? `${look.what}. ` : ''}Another takes its place, with another name and other habits.</p>${scar}`;
  const rating = Math.floor(snap.stats.hazardRating);
  const hazard = rating < h.hazard ? `<p class="vw-sky-hazard">${icon('ui_shield')}<span>Hazard ${h.hazard} there, and your ship is made for ${rating}. Fit a better ward or shield before you go.</span></p>` : '';
  const habits = h.habits.map(habitOf).map((t) => (t ? known('ui_hunter', t.name!, t.text) : ''));
  while (habits.length < 2) habits.push(unknown(habits.length ? 'Another habit: search one more wreck' : 'What it does in a fight: search a wreck'));
  const weak = weaknessOf(h.weakness ?? '');
  const reward = `${slot.cores} Hive Core${slot.cores > 1 ? 's' : ''}, ${slot.data} Combat Data${look ? ` and its ${look.trophy}` : ' and a trophy'}`;
  return `
    ${look ? `<p class="vw-hunt-what">${look.what}.</p>` : ''}${scar}
    <ul class="vw-hunt-traits">${habits.join('')}${weak ? known('ui_check', 'Its weakness', weak.text) : unknown('Its weakness: the last trace, or find it in the fight')}</ul>
    ${nextHtml(snap, h)}${hazard}
    <p class="vw-muted-note">A good ${slot.ship} or anything larger can beat it. ${h.sure ? `You have earned your share already: ${reward}.` : `Do a fifth of the damage in either fight, and you get ${reward} when it dies.`}</p>`;
}

const tracesHtml = (h: HunterView): string =>
  h.state === 'gone' || h.fought ? '' : `<span class="vw-hunt-traces" aria-label="${h.traces} of ${HUNTERS.traces} traces">${Array.from({ length: HUNTERS.traces }, (_, i) => `<i class="${i < h.traces ? 'is-on' : ''}"></i>`).join('')}</span>`;

const hunterRow = (snap: SimStateSnapshot, h: HunterView, open: boolean): string => `<div class="vw-open ${open ? 'is-open' : ''}">
    <button type="button" class="vw-row vw-hunt-row ${h.fights ? 'is-bad' : ''} ${h.state === 'gone' ? 'is-gone' : ''} ${open ? 'is-open' : ''}" data-hunt-row="${h.id}" aria-expanded="${open}">
      ${pictureHtml(h.look, h.state !== 'roams')}<span class="vw-row-text"><strong>${escapeHtml(h.name)}</strong><small>${hunterLine(snap, h)}</small><small>Hazard ${h.hazard} ${tracesHtml(h)}</small></span>${icon(open ? 'ui_down' : 'ui_next')}
    </button>${open ? `<div class="vw-open-body">${bodyHtml(snap, h)}</div>` : ''}</div>`;

const trophyHtml = (t: Trophy): string => `<li>${pictureHtml(t.look, true)}<strong>${escapeHtml(t.name)}</strong><small>Its ${lookOf(t.look)?.trophy ?? 'scar'}</small><small>Hazard ${t.hazard}, in your ${HULLS[t.ship]?.name ?? 'ship'}</small><small>${new Date(t.atMs).toLocaleDateString(undefined, { day: 'numeric', month: 'long', year: 'numeric' })}</small></li>`;

export function huntersPageHtml(snap: SimStateSnapshot, open: string | null): string {
  const { hunters, trophies } = huntOf(snap);
  if (!hunters.length) return '<p class="vw-muted-note">Nobody has told you about them yet. Destroy a few Hive ships first.</p>';
  return `
    <div class="vw-sky-head">${portraitHtml(who)}<div><p>${words(snap)}</p><small>${who.name}</small></div></div>
    <div class="vw-rows" data-testid="hunters-list">${hunters.map((h) => hunterRow(snap, h, h.id === open)).join('')}</div>
    ${trophies.length ? `<h3 class="vw-sub-head">Your trophies</h3><ul class="vw-trophies" data-testid="trophies">${trophies.slice().reverse().map(trophyHtml).join('')}</ul>` : ''}`;
}

/** The line in the bar while a hunter is here, and whether there is a fight. */
export function hunterBar(snap: SimStateSnapshot): { text: string; danger: boolean; to: { id: string; systemId: string; x: number; y: number } | null } | null {
  const h = hunterAwake(snap);
  if (h) {
    const part = h.sure || h.part >= 1 ? 'You have done enough for the reward' : `You have done ${Math.floor(h.part * 100)}% of what earns the reward`;
    return { text: `${h.name} · ${Math.ceil(h.hull * 100)}% hull${h.state === 'roams' ? ', runs when badly hurt' : ''}. ${part}.`, danger: true, to: null };
  }
  const near = hunterWaits(snap);
  if (!near || snap.player.dockedStationId) return null;
  const dist = Math.hypot(near.x - snap.player.x, near.y - snap.player.y);
  return { text: `${near.name} ${near.state === 'lair' ? 'hides' : 'waits'} here. It wakes when you come close.`, danger: false, to: dist > HUNTERS.wakeRange ? { id: near.id, systemId: snap.currentSystemId, x: near.x, y: near.y } : null };
}

/** The face on the flight screen while the pilot has not heard of them, and the page. */
export class Hunters {
  isOpen = false;
  /** The one whose region the pilot asked to see on the map. */
  shown: string | null = null;
  private row: string | null = null;
  private last = '';
  private lastFace = '';
  private snap: SimStateSnapshot | null = null;

  constructor(
    private readonly dispatch: (cmd: SimCommand) => void,
    private readonly opened: () => void,
    private readonly showOnMap: (systemId: string) => void,
  ) {
    document.addEventListener('click', (e) => {
      if ((e.target as Element | null)?.closest?.('[data-open-hunters]')) this.open();
    });
    document.getElementById('btn-hunters')?.addEventListener('click', () => this.open());
    document.getElementById('btn-close-hunters')?.addEventListener('click', () => this.close());
    document.getElementById('hunters-modal')?.addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.close();
    });
    document.getElementById('hunters-body')?.addEventListener('click', (e) => this.onPage(e.target as Element));
  }

  open(): void {
    if (!this.isOpen) this.opened();
    this.isOpen = true;
    this.last = '';
    const h = this.snap && first(this.snap);
    this.row = h && (h.traces > 0 || h.fought) && h.state !== 'gone' ? h.id : null;
    document.getElementById('hunters-modal')?.classList.remove('hidden');
    this.draw();
    document.getElementById('hunters-body')!.scrollTop = 0;
  }

  close(): void {
    this.isOpen = false;
    document.getElementById('hunters-modal')?.classList.add('hidden');
  }

  /** Call on every redraw. Messages and the sky come first, as all use the same place. */
  update(snap: SimStateSnapshot, show: boolean): void {
    this.snap = snap;
    const face = document.getElementById('btn-hunters');
    const e = skyEvent(snap);
    const html = show && !hunterAwake(snap) && isNew(snap) && !unreadFrom(snap).length && !(e && !e.seen) ? `${portraitHtml(who)}<em class="vw-new-dot"></em>` : '';
    if (face && html !== this.lastFace) {
      this.lastFace = html;
      face.innerHTML = html;
      face.setAttribute('aria-label', html ? 'News of Hive hunters' : '');
      face.classList.toggle('hidden', !html);
    }
    if (this.isOpen) this.draw();
  }

  private draw(): void {
    const body = document.getElementById('hunters-body');
    const { snap } = this;
    if (!body || !snap) return;
    if (!huntOf(snap).seen && huntOf(snap).hunters.length) this.dispatch({ type: 'READ_HUNTERS' });
    const html = huntersPageHtml(snap, this.row);
    if (html === this.last || body.querySelector(':active')) return;
    this.last = html;
    body.innerHTML = html;
  }

  private onPage(at: Element): void {
    const map = at.closest<HTMLElement>('[data-hunt-map]');
    if (map) {
      this.close();
      this.shown = map.dataset.hunter!;
      return this.showOnMap(map.dataset.huntMap!);
    }
    const row = at.closest<HTMLElement>('[data-hunt-row]')?.dataset.huntRow;
    if (!row) return;
    this.row = this.row === row ? null : row;
    this.draw();
  }
}
