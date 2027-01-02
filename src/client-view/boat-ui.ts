import { HULLS, RESOURCES } from '../sim-core/catalog';
import { CREW, CREW_GOALS, CREW_HABITS, CREW_ITEMS, CREW_ROLES, mostOf, packCost, packFor, packSlots, pickCrew, type CrewPack, type CrewView } from '../sim-core/crew';
import type { Expedition } from '../sim-core/expedition';
import { ownCargo } from '../sim-core/hauls';
import type { MultiplayerCommand, PlanetBody, PlayerState, ResourceId, Ship, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { btn, faceSvg, hullText, waitText } from './crew-ui';
import { escapeHtml } from './empire-ui';
import { icon } from './icons';
import { calloutHtml, meterHtml, rowHtml } from './ui-kit';

/** A crew that a small ship takes down from a big one: who goes where, and how they are getting on. Also which ship leaves a full hangar. */

/** What the player has chosen so far. */
export interface BoatDraft extends CrewPack {
  boat: number;
  planetId: string;
  picked?: boolean; // who goes was chosen by hand
}

const shipName = (p: PlayerState, id: number | undefined) => HULLS[p.ships.find((s) => s.id === id)?.chassis ?? 'vesper']?.name ?? 'ship';
const main = (act: string, label: string, kind = 'primary', disabled = false) => `<button type="button" class="vw-btn vw-btn-${kind} vw-btn-big" data-pl="${act}" ${disabled ? 'disabled' : ''}>${label}</button>`;
const goods = (of: Partial<Record<ResourceId, number>> | undefined) => (Object.entries(of ?? {}) as [ResourceId, number][]).filter(([, n]) => n > 0).map(([id, n]) => `${n} ${RESOURCES[id].name}`).join(', ');
const firstName = (name: string) => name.split(' ')[0];

/** The goals of a crew that works by itself, which never goes underground. */
const GOALS = CREW_GOALS.filter((g) => g.id !== 'under');

/** What is of use to them, so nothing for caves. */
const ITEMS = CREW_ITEMS.filter((i) => !['lamps', 'flares', 'scanner'].includes(i.id));
const packedText = (items: Record<string, number>) => CREW_ITEMS.filter((i) => items[i.id]).map((i) => `${items[i.id] > 1 ? `${items[i.id]} × ` : ''}${i.name.toLowerCase()}`).join(', ');

/** Whether the ship being flown can send a crew down. */
export const sendsBoats = (p: PlayerState): boolean => Boolean(HULLS[p.hullId]?.home && HULLS[p.hullId].hangar);

const flightSec = (p: PlayerState, pl: PlanetBody, speed: number) =>
  Math.max(1, Math.hypot(Math.cos(pl.orbitAngle) * pl.orbitRadius - p.x, Math.sin(pl.orbitAngle) * pl.orbitRadius - p.y) / Math.max(1, speed));
const about = (sec: number) => (sec < 55 ? `${Math.max(5, Math.ceil(sec / 5) * 5)} s` : `${Math.ceil(sec / 60)} min`);

/** What the chosen ship holds, as the crew screens know it. */
const withSlots = (view: CrewView, boat: number): CrewView => ({ ...view, slots: view.boats?.find((b) => b.shipId === boat)?.slots ?? view.slots });

/** A first choice that can be sent at once. */
export function newBoatDraft(snap: SimStateSnapshot): BoatDraft | null {
  const view = snap.crew;
  const boats = view?.boats ?? [];
  const planets = snap.activeSystem.planets;
  if (!view || !boats.length || !planets.length) return null;
  const { last } = view;
  const boat = boats.find((b) => b.shipId === last?.boat)?.shipId ?? boats[0].shipId;
  const goal = GOALS.find((g) => g.id === last?.goal)?.id ?? GOALS[0].id;
  const near = [...planets].sort((a, b) => flightSec(snap.player, a, 1) - flightSec(snap.player, b, 1))[0];
  return { boat, planetId: near.id, crew: pickCrew(view), goal, items: packFor(withSlots(view, boat), goal) };
}

/** Keeps a draft to what is still so: people who rest, a ship that was launched, another system. */
export function checkDraft(snap: SimStateSnapshot, d: BoatDraft): BoatDraft | null {
  const view = snap.crew;
  if (!view?.boats?.some((b) => b.shipId === d.boat) || !snap.activeSystem.planets.some((p) => p.id === d.planetId)) return newBoatDraft(snap);
  const crew = d.crew.filter((id) => view.members.some((m) => m.id === id && !m.restMin && !m.out));
  return { ...d, crew: d.picked ? crew : pickCrew(view) };
}

export function sendHtml(snap: SimStateSnapshot, d: BoatDraft, page: 'main' | 'pack'): string {
  const view = withSlots(snap.crew!, d.boat);
  const p = snap.player;
  const own = ownCargo(snap);
  const here = snap.warehouses[snap.currentSystemId] ?? {};
  const cost = packCost(view, d, (id) => own(id) + (here[id] ?? 0));
  const used = packSlots(d.items);
  if (page === 'pack') {
    return `<div class="vw-page-head"><button type="button" class="vw-back" aria-label="Back" data-pl="page:main">${icon('ui_back')}</button><div><h3>Equipment</h3><small>${used} of ${view.slots} slots</small></div></div>
      ${meterHtml(used, view.slots, used > view.slots ? 'bad' : '')}
      ${ITEMS.map((i) => {
        const n = d.items[i.id] ?? 0;
        const have = view.gear[i.id] ?? 0;
        return `<div class="vw-build-row"><div><strong>${i.name}</strong> <span class="vw-mono-dim">${i.slots === 1 ? '1 slot' : `${i.slots} slots`}, ${have ? `you own ${have}` : `${i.credits} cr`}</span><div class="vw-mono-dim">${escapeHtml(i.text)}</div></div>
          <div class="vw-stepper">${btn(`less:${i.id}`, '−', 'ghost', n <= 0, `Less ${i.name}`)}<b>${n}</b>${btn(`more:${i.id}`, '+', 'ghost', n >= mostOf(view, i.id) || used + i.slots > view.slots, `More ${i.name}`)}</div></div>`;
      }).join('')}
      ${main('packforme', 'Pack for me', 'ghost')}`;
  }
  const speed = view.boats!.find((b) => b.shipId === d.boat)!.speed;
  const boats = view.boats!.map((b) =>
    `<button type="button" class="vw-choice ${b.shipId === d.boat ? 'active' : ''}" data-pl="boat:${b.shipId}" aria-pressed="${b.shipId === d.boat}">${icon(p.ships.find((s) => s.id === b.shipId)!.chassis)}<span><strong>${escapeHtml(shipName(p, b.shipId))}</strong><small>${b.slots} slots</small></span></button>`).join('');
  const planets = snap.activeSystem.planets.map((pl) => {
    const info = snap.planetInfo?.[pl.id];
    return `<button type="button" class="vw-choice ${pl.id === d.planetId ? 'active' : ''}" data-pl="planet:${pl.id}" aria-pressed="${pl.id === d.planetId}"><span><strong>${escapeHtml(pl.name)}</strong><small>${escapeHtml(info?.world ?? '')}, ${about(flightSec(p, pl, speed))} away${info && !info.surveyed ? '. Not scanned, so they do it on the way' : ''}</small></span></button>`;
  }).join('');
  const people = view.members.map((m) => {
    const on = d.crew.includes(m.id);
    const state = m.restMin ? `${m.hurt ? 'hurt' : 'rests'}, ${m.restMin >= 90 ? `${Math.ceil(m.restMin / 60)} h` : `${m.restMin} min`}` : '★'.repeat(m.skill);
    return `<button type="button" class="vw-person ${on ? 'is-on' : ''}" data-pl="who:${m.id}" aria-pressed="${on}" ${m.restMin ? 'disabled' : ''}>${faceSvg(m)}<strong>${escapeHtml(firstName(m.name))}</strong><span>${CREW_ROLES[m.role]?.name ?? m.role}</span><span>${state}</span></button>`;
  }).join('');
  const offers = view.members.length >= view.roster ? '' : view.candidates.map((m) =>
    `<div class="vw-build-row"><div class="vw-person-line">${faceSvg(m, 36)}<div><strong>${escapeHtml(m.name)}</strong> <span class="vw-mono-dim">${CREW_ROLES[m.role]?.name ?? m.role}</span><div class="vw-mono-dim">${escapeHtml(CREW_HABITS[m.habit]?.name ?? '')}</div></div></div>${btn(`hire:${m.id}`, `Hire, ${CREW.hireCredits} cr`, 'accent', p.credits < CREW.hireCredits)}</div>`).join('');
  const nobody = !view.members.some((m) => !m.restMin && !m.out);
  const goal = GOALS.find((g) => g.id === d.goal)!;
  const why = !d.crew.length ? (nobody ? 'Nobody is rested.' : 'Choose who goes.') : used > view.slots ? 'That is more than the ship holds.' : p.credits < cost.credits ? `This costs ${cost.credits.toLocaleString()} cr.` : '';
  return `
    <p class="vw-muted-note">They fly down, work by themselves for about 5 to 10 minutes and come back to you. You can fly on, fight or jump meanwhile.</p>
    <div class="vw-section-label">Who goes, up to ${CREW.size}</div>
    ${people ? `<div class="vw-people">${people}</div>` : ''}
    ${nobody || !view.members.length ? offers || '<p class="vw-muted-note">Nobody else looks for work today.</p>' : ''}
    <div class="vw-section-label">Where to</div>
    <div class="vw-choices">${planets}</div>
    <div class="vw-section-label">In which ship</div>
    <div class="vw-choices ${view.boats!.length > 1 ? 'is-two' : ''}">${boats}</div>
    <div class="vw-section-label">What for</div>
    <div class="vw-btn-row">${GOALS.map((g) => btn(`goal:${g.id}`, g.name, g.id === d.goal ? 'accent' : 'ghost')).join('')}</div>
    <p class="vw-muted-note">${escapeHtml(goal.text.replace('{n}', String(goal.need)))} Worth ${goal.data} Survey Data more.</p>
    ${rowHtml({ icon: 'ui_hold', title: 'Equipment', sub: packedText(d.items) || 'Nothing packed', end: `${used} / ${view.slots}`, tone: used > view.slots ? 'bad' : '', attrs: 'data-pl="page:pack"' })}
    <div class="vw-pack-go">${main('send', cost.credits ? `Send them, ${cost.credits.toLocaleString()} cr` : 'Send them', 'primary', Boolean(why))}${why ? `<span class="vw-mono-dim text-amber">${why}</span>` : cost.lacking.length ? `<span class="vw-mono-dim">${cost.lacking.map(([id, n]) => `${n} ${RESOURCES[id].name}`).join(' and ')} bought for you at twice their value.</span>` : ''}</div>`;
}

/** Where a crew with a ship of its own is now, for the button over the view. */
export function boatText(e: Expedition): string {
  if (e.waitHours) return `Crew on its own: ${waitText(e)}`;
  if (e.flying === 'down') return 'Crew flying down';
  if (e.flying === 'up') return 'Crew flying back';
  return e.alone ? (e.homeward ? 'Crew heading back' : 'Crew at work') : 'Crew waits for you';
}

export function tripStatusHtml(snap: SimStateSnapshot, e: Expedition, planet: string, system: string): string {
  const ship = escapeHtml(shipName(snap.player, e.ship));
  const where = escapeHtml(planet);
  const away = Boolean(e.waitHours);
  const goal = CREW_GOALS.find((g) => g.id === e.goal);
  const inside = Boolean(e.under || e.vault);
  const [title, text] = away
    ? [`On ${where} without you`, `They work on by themselves, and then wait at your ${ship} in ${escapeHtml(system)} for up to ${waitText(e)}. Fly back to fetch them, or have them come after you. Either way is free, and nothing is lost.`]
    : e.flying === 'down' ? [`On the way to ${where}`, `Your ${ship} takes them down. You can fly on.`]
    : e.flying === 'up' ? [`On the way back from ${where}`, `Your ${ship} comes to you wherever you are in this system. In a fight it waits until it is safe.`]
    : !e.alone ? [`Waiting on ${where}`, 'They do nothing until you tell them to.']
    : e.homeward ? [`Heading back on ${where}`, `They go back to your ${ship}, and then fly to you.`]
    : [`At work on ${where}`, 'They do what is safe, and stay out of vaults and caves. They come back when their power runs low.'];
  const down = !e.flying;
  const faces = `<div class="vw-crew-faces">${(e.crew ?? []).map((m) => `<div>${faceSvg(m, 34)}<span class="${m.hurt ? 'text-danger' : ''}">${escapeHtml(firstName(m.name))}<br>${m.hurt ? 'hurt' : CREW_ROLES[m.role]?.name ?? m.role}</span></div>`).join('')}</div>`;
  const carried = goods(e.haul);
  const safe = goods(e.stored);
  const actions = away ? main('after', 'Have them come after me', 'primary')
    : e.flying === 'up' ? ''
    : e.flying === 'down' ? main('back', 'Turn round', 'ghost')
    : `${main('look', 'See where they are', 'primary')}${inside ? '' : `${main(e.alone ? 'steer' : 'alone', e.alone ? 'Steer them myself' : 'Let them work by themselves', 'ghost')}${e.homeward ? '' : main('back', 'Call them back', 'ghost')}`}`;
  return `${calloutHtml(title, text)}
    ${faces}
    ${down && e.log ? `<p class="vw-planet-log">${escapeHtml(e.log)}</p>` : ''}
    ${down ? `<div class="vw-card-head"><span class="co-note">Power ${e.power} of ${e.maxPower}</span>${hullText(e)}</div>${meterHtml(e.power, e.maxPower)}` : ''}
    ${goal && down ? `<p class="co-note">${escapeHtml(goal.name)}: ${e.done ?? 0} of ${goal.need}${(e.done ?? 0) >= goal.need ? ', done' : ''}.</p>` : ''}
    ${carried ? `<p class="co-note">They carry ${carried}.</p>` : ''}${safe ? `<p class="co-note text-success">Stored at the ship or a camp: ${safe}.</p>` : ''}
    <div class="vw-btn-stack">${actions}</div>`;
}

/** What a ship that wants into a hangar would push out, or null if there is room. */
export function fullHangar(p: PlayerState, cmd: SimCommand | MultiplayerCommand): { into: Ship; coming: Ship; inside: Ship[] } | null {
  if ((cmd.type !== 'BOARD_SHIP' && cmd.type !== 'STOW_SHIP') || cmd.out) return null;
  const into = p.ships.find((s) => s.id === (cmd.type === 'STOW_SHIP' ? p.shipId : cmd.shipId));
  const coming = p.ships.find((s) => s.id === (cmd.type === 'STOW_SHIP' ? cmd.shipId : p.shipId));
  if (!into || !coming || into === coming || HULLS[coming.chassis]?.heavy) return null;
  const inside = (into.carries ?? []).flatMap((id) => p.ships.find((s) => s.id === id) ?? []);
  const room = HULLS[into.chassis]?.hangar ?? 0;
  return room > 0 && inside.length >= room && !inside.includes(coming) ? { into, coming, inside } : null;
}

export function fullHangarHtml(full: NonNullable<ReturnType<typeof fullHangar>>, boarding: boolean): string {
  const name = (s: Ship) => escapeHtml(HULLS[s.chassis]?.name ?? 'Ship');
  const parts = (s: Ship) => [...s.mounts, ...s.bays].filter(Boolean).length;
  const row = (s: Ship, sub: string) =>
    s.away
      ? `<div class="vw-locked">${icon('ui_lock')}<span>${name(s)}</span><small>Out with your crew</small></div>`
      : rowHtml({ icon: s.chassis, title: name(s), sub, attrs: `data-pl="out:${s.id}"` });
  return `<p class="vw-muted-note">There is no room for your ${name(full.coming)}. The ship you take out goes to your shipyards, with its parts, and nothing is lost.</p>
    <div class="vw-rows">${full.inside.map((s) => row(s, `Hull ${Math.round((1 - (s.damage ?? 0)) * 100)}%, ${parts(s)} parts in its slots`)).join('')}${boarding ? row(full.coming, 'The one you fly now') : ''}</div>`;
}

/** The two screens, and what was chosen on them. */
export class BoatScreen {
  private draft: BoatDraft | null = null;
  private page: 'main' | 'pack' = 'main';
  private asked: { cmd: SimCommand; full: NonNullable<ReturnType<typeof fullHangar>> } | null = null;
  private lastKey = '';

  constructor(
    private readonly getSnapshot: () => SimStateSnapshot,
    private readonly dispatch: (cmd: SimCommand) => void,
    private readonly openPlanet: (planetId: string) => void,
    private readonly nameOf: (planetId: string) => { planet: string; system: string },
  ) {
    this.el('btn-close-boat').addEventListener('click', () => this.close());
    this.el('boat-modal').addEventListener('click', (e) => {
      if (e.target === e.currentTarget) this.close();
    });
    this.el('boat-body').addEventListener('click', (e) => {
      const b = (e.target as HTMLElement).closest<HTMLButtonElement>('[data-pl]');
      if (b && !b.disabled) this.act(b.dataset.pl!);
    });
  }

  get isOpen(): boolean {
    return !this.el('boat-modal').classList.contains('hidden');
  }

  open(): void {
    this.asked = null;
    this.draft = null;
    this.page = 'main';
    this.show();
  }

  /** Asks which ship to take out if a command needs that. True if it did, and the command waits. */
  asks(cmd: SimCommand | MultiplayerCommand): boolean {
    const full = fullHangar(this.getSnapshot().player, cmd);
    if (!full) return false;
    this.asked = { cmd: cmd as SimCommand, full };
    this.show();
    return true;
  }

  close(): void {
    this.asked = null;
    this.el('boat-modal').classList.add('hidden');
  }

  /** One step back, to the first page or out of the screen. */
  back(): void {
    if (this.page === 'main' || this.asked) this.close();
    else this.act('page:main');
  }

  private show(): void {
    this.lastKey = '';
    this.el('boat-modal').classList.remove('hidden');
    this.el('boat-body').scrollTop = 0;
    this.update();
  }

  /** Called several times a second. */
  update(): void {
    if (!this.isOpen) return;
    const snap = this.getSnapshot();
    const e = snap.expedition;
    let title = 'Send a crew';
    let html = '';
    if (this.asked) {
      title = `Your ${HULLS[this.asked.full.into.chassis].name}’s hangar is full`;
      html = fullHangarHtml(this.asked.full, this.asked.cmd.type === 'BOARD_SHIP');
    } else if (e?.ship) {
      title = 'Your crew';
      const { planet, system } = this.nameOf(e.planetId);
      html = tripStatusHtml(snap, e, planet, system);
    } else {
      this.draft = this.draft ? checkDraft(snap, this.draft) : newBoatDraft(snap);
      if (!sendsBoats(snap.player) || snap.player.jumpTransit) return this.close();
      html = e ? '<p class="vw-muted-note">You have an expedition on the ground already. Bring it home first.</p>'
        : this.draft ? sendHtml(snap, this.draft, this.page)
        : `<p class="vw-muted-note">${snap.activeSystem.planets.length ? 'There is no small ship in the hangar to take them. Put one in at a shipyard.' : 'There is no planet in this system.'}</p>`;
    }
    const key = title + html;
    if (key === this.lastKey) return;
    this.lastKey = key;
    this.el('boat-title').textContent = title;
    const body = this.el('boat-body');
    const at = body.scrollTop;
    body.innerHTML = html;
    body.scrollTop = at;
  }

  private act(what: string): void {
    const snap = this.getSnapshot();
    const [act, a] = [what.split(':')[0], what.slice(what.indexOf(':') + 1)];
    const d = this.draft;
    const view = snap.crew && d ? withSlots(snap.crew, d.boat) : null;
    const e = snap.expedition;
    switch (act) {
      case 'out':
        if (this.asked) this.dispatch({ ...this.asked.cmd, out: Number(a) } as SimCommand);
        return this.close();
      case 'after':
      case 'back':
        this.dispatch({ type: 'END_EXPEDITION' });
        break;
      case 'steer':
        this.dispatch({ type: 'CREW_ALONE', on: false });
        if (e) this.openPlanet(e.planetId);
        return this.close();
      case 'alone':
        this.dispatch({ type: 'CREW_ALONE', on: true });
        break;
      case 'look':
        if (e) this.openPlanet(e.planetId);
        return this.close();
      case 'hire':
        this.dispatch({ type: 'HIRE_CREW', crewId: Number(a) });
        if (d) d.picked = false; // whoever it is goes along
        break;
    }
    if (d && view) {
      switch (act) {
        case 'page':
          this.page = a as 'main' | 'pack';
          this.el('boat-body').scrollTop = 0;
          break;
        case 'boat':
          d.boat = Number(a);
          d.items = packFor(withSlots(snap.crew!, d.boat), d.goal);
          break;
        case 'planet':
          d.planetId = a;
          break;
        case 'who': {
          const id = Number(a);
          d.picked = true;
          d.crew = d.crew.includes(id) ? d.crew.filter((x) => x !== id) : [...d.crew.slice(d.crew.length >= CREW.size ? 1 : 0), id];
          break;
        }
        case 'goal':
          d.goal = a;
          d.items = packFor(view, a);
          break;
        case 'less':
          d.items = { ...d.items, [a]: Math.max(0, (d.items[a] ?? 0) - 1) };
          break;
        case 'more':
          d.items = { ...d.items, [a]: Math.min(mostOf(view, a), (d.items[a] ?? 0) + 1) };
          break;
        case 'packforme':
          d.items = packFor(view, d.goal);
          break;
        case 'send':
          this.dispatch({ type: 'START_EXPEDITION', planetId: d.planetId, hex: -1, crew: d.crew, items: d.items, goal: d.goal, boat: d.boat });
          this.el('boat-body').scrollTop = 0;
          break;
      }
    }
    this.update();
  }

  private el(id: string): HTMLElement {
    return document.getElementById(id)!;
  }
}
