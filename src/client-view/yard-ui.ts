import { gearValue, HULL_LIST, HULLS, RESOURCE_IDS, RESOURCES } from '../sim-core/catalog';
import { starById } from '../sim-core/galaxy';
import { PROJECT_RULES, projectWorks } from '../sim-core/projects';
import { RESEARCH_TREE } from '../sim-core/phase1-catalog';
import type { GridTileType, HullId, ModularStructure, ResourceId, Ship, ShipSite, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml, formatHours, pooledCount } from './empire-ui';
import { icon } from './icons';

/** Building, crewing and repairing cruisers and capital ships. The rules are in server/internal/sim/yard.go. */

type Goods = Partial<Record<ResourceId, number>>;

export const STAGE_NAMES = ['Keel', 'Frames', 'Power', 'Armour', 'Launch'];
const YARD_BUILDS: Partial<Record<GridTileType, string>> = { dry_dock: 'cruiser', great_slip: 'capital ship' };
const CREW_PRICE = 50;
const CITY_HASTE = 0.75;
const REPAIR_SHARE = 0.15;
const TOW_SHARE = 0.01;
const TOW_PER_LY = 20;

/** The yards a station has. */
const yardsOf = (s: ModularStructure | undefined): GridTileType[] => [...new Set(HULL_LIST.flatMap((h) => h.yard?.at ?? []))].filter((at) => s && Object.values(s.grid).includes(at));
const dockedAt = (snap: SimStateSnapshot) => snap.structures.find((s) => s.id === snap.player.dockedStationId);

const count = (goods: Goods) => RESOURCE_IDS.filter((id) => (goods[id] ?? 0) > 0);
export const listGoods = (goods: Goods): string => count(goods).map((id) => `${goods[id]} ${RESOURCES[id].name}`).join(', ');
const starName = (snap: SimStateSnapshot, id: string) => starById(snap.knownStars, id)?.name ?? 'another system';

/** How fast ships are built in a system, as siteSpeed in yard.go has it. */
function siteSpeed(snap: SimStateSnapshot, systemId: string): number {
  const here = snap.outposts.filter((o) => o.systemId === systemId);
  return (here.some((o) => (o.stage ?? 0) >= PROJECT_RULES.stage) ? 1 / CITY_HASTE : 1) + here.reduce((more, o) => more + (projectWorks(o).yard ?? 0), 0);
}
/** The parts that the pilot's Orbital Berths in a system make. */
const berthParts = (snap: SimStateSnapshot, systemId: string): ResourceId[] => [...new Set(snap.outposts.filter((o) => o.systemId === systemId).flatMap((o) => projectWorks(o).parts ?? []))];

function missingOf(s: ShipSite): Goods {
  const goods = HULLS[s.chassis].yard!.goods;
  return Object.fromEntries(count(goods).map((id) => [id, goods[id]! - (s.given[id] ?? 0)]).filter(([, n]) => (n as number) > 0));
}

/** Whether the pilot has something here that a ship being built still needs. */
export const canGive = (snap: SimStateSnapshot, missing: Goods): boolean => count(missing).some((id) => pooledCount(snap, id, true) > 0);

export const yardKey = (snap: SimStateSnapshot): unknown => [(snap.player.sites ?? []).map((s) => [s.id, s.stage, s.open, s.given, Math.ceil(s.secLeft / 60)]), snap.player.ships.map((s) => [s.id, s.crew, s.crippled])];

/** What is lost when an unfinished ship is taken down, a quarter of each kind. The rule is in scrapSiteLocked. */
export const lostParts = (given: Goods): Goods => Object.fromEntries(count(given).map((id) => [id, Math.floor((given[id]! + 2) / 4)]));

/** Ships being built, and at a station with a yard those that can be begun there. */
export function renderYardHtml(snap: SimStateSnapshot): string {
  const p = snap.player;
  const here = dockedAt(snap);
  const yards = yardsOf(here);
  const sites = (p.sites ?? []).filter((s) => HULLS[s.chassis]?.yard);
  if (!yards.length && !sites.length) return '';
  const cards = sites.map((s) => {
    const missing = missingOf(s);
    const near = s.systemId === snap.currentSystemId;
    const needs = count(missing);
    const made = berthParts(snap, s.systemId).filter((id) => missing[id]).map((id) => `${RESOURCES[id].name}s`);
    return `
      <div class="vw-item-card" data-testid="yard-site">
        <div class="vw-hull-head">${icon(s.chassis, 'lg')}<div>
          <div class="vw-item-top"><span class="vw-item-name">${escapeHtml(HULLS[s.chassis].name)}</span><span class="vw-mono-dim">${s.stage + 1} of ${STAGE_NAMES.length}: ${STAGE_NAMES[s.stage] ?? ''}</span></div>
          <p class="vw-item-desc">${near ? '' : `In ${escapeHtml(starName(snap, s.systemId))}. `}${formatHours(s.secLeft / siteSpeed(snap, s.systemId))} left in this stage${siteSpeed(snap, s.systemId) > 1 ? `, with the help of your ${berthParts(snap, s.systemId).length ? 'Orbital Berth' : 'City'}` : ''}.</p>
          ${s.helpers?.length ? `<p class="vw-item-desc">Helped by ${escapeHtml(s.helpers.map((h) => h.name).join(', '))}.</p>` : ''}
        </div></div>
        ${needs.map((id) => `<div class="vw-list-row"><span class="vw-with-ico">${icon(id)}${escapeHtml(RESOURCES[id].name)}</span><span class="${pooledCount(snap, id, true) >= missing[id]! ? 'text-success' : 'vw-mono-dim'}">needs ${missing[id]}${near ? ` · have ${pooledCount(snap, id, true)}` : ''}</span></div>`).join('') || '<p class="vw-muted-note">It has all its parts.</p>'}
        ${snap.multiplayer && needs.length ? `<label class="vw-mono-dim"><input type="checkbox" data-yard-act="open" data-id="${s.id}" ${s.open ? 'checked' : ''} /> Other pilots may bring parts</label>` : ''}
        ${made.length ? `<p class="vw-muted-note">Your Orbital Berth makes ${escapeHtml(made.join(', ').replace(/, ([^,]+)$/, ' and $1'))} by itself, out of goods in your warehouse there. It needs your research for them.</p>` : ''}
        <div class="vw-btn-row">
          ${needs.length ? `<button type="button" class="vw-btn vw-btn-accent" data-yard-act="give" data-id="${s.id}" ${near && canGive(snap, missing) ? '' : 'disabled'}>Give what I have</button>` : ''}
          <button type="button" class="vw-btn vw-btn-ghost" data-yard-act="scrap" data-id="${s.id}" data-lost="${escapeHtml(listGoods(lostParts(s.given)))}">Take it down</button>
        </div>
        ${needs.length && !(near && canGive(snap, missing)) ? `<p class="vw-muted-note">${near ? 'You have none of these parts here.' : 'Fly there to give it parts.'}</p>` : ''}
      </div>`;
  });
  const free = yards.filter((at) => !sites.some((s) => s.stationId === here!.id && HULLS[s.chassis].yard!.at === at));
  for (const h of HULL_LIST) {
    if (!h.yard || !free.includes(h.yard.at)) continue;
    const have = [...p.ships, ...sites].filter((s) => HULLS[s.chassis]?.yard?.requires === h.yard!.requires).length;
    const why = !snap.unlockedResearch.includes(h.yard.requires) ? `Needs ${RESEARCH_TREE[h.yard.requires].name}` : have >= h.yard.most ? `You have ${have}, the most there can be` : '';
    cards.push(`
      <div class="vw-item-card">
        <div class="vw-hull-head">${icon(h.id, 'lg')}<div>
          <div class="vw-item-top"><span class="vw-item-name">${escapeHtml(h.name)}</span><span class="vw-mono-dim">${escapeHtml(h.role)}</span></div>
          <p class="vw-item-desc">${escapeHtml(h.description)}</p>
          <p class="vw-item-desc">${escapeHtml(listGoods(h.yard.goods))}. ${formatHours(h.yard.seconds / siteSpeed(snap, snap.currentSystemId))} to build. Crew of ${h.crew}.</p>
        </div></div>
        <button type="button" class="vw-btn vw-btn-amber" data-yard-act="lay" data-chassis="${h.id}" ${why ? 'disabled' : ''}>${why ? escapeHtml(why) : 'Lay the keel'}</button>
      </div>`);
  }
  return `
    <p class="vw-muted-note">Laying a keel is free. Each stage starts once its parts are there, and goes on while you are away.</p>
    <div class="vw-grid-2">${cards.join('')}</div>`;
}

/** How the biggest ship in the works stands, or null where there is nothing to do with a yard. */
export function yardStatus(snap: SimStateSnapshot): string | null {
  const yards = yardsOf(dockedAt(snap));
  const site = (snap.player.sites ?? []).filter((s) => HULLS[s.chassis]?.yard).sort((a, b) => HULLS[b.chassis].length - HULLS[a.chassis].length)[0];
  if (!site) return yards.length ? `Free. You can build a ${yards.map((at) => YARD_BUILDS[at]).join(' or a ')} here` : null;
  const waits = count(missingOf(site)).length > 0;
  return `${escapeHtml(HULLS[site.chassis].name)}: ${STAGE_NAMES[site.stage] ?? ''}, step ${site.stage + 1} of ${STAGE_NAMES.length}${waits ? ', needs parts' : `, ${formatHours(site.secLeft / siteSpeed(snap, site.systemId))} left`}`;
}

/** What a tow to the nearest yard costs, or null if the ship lies there already. The rules are in towShipLocked. */
export function towCost(snap: SimStateSnapshot, ship: Ship): number | null {
  const from = ship.place && starById(snap.knownStars, ship.place.systemId);
  if (!from) return null;
  const docks = snap.structures
    .filter((s) => yardsOf(s).length)
    .map((s) => ({ id: s.id, star: starById(snap.knownStars, s.systemId) }));
  if (!docks.length) docks.push({ id: 'station-cradle-exchange', star: starById(snap.knownStars, 'core-0') });
  const [best] = docks
    .flatMap(({ id, star }) => (star ? [{ id, ly: Math.hypot(star.x - from.x, star.y - from.y) }] : []))
    .sort((a, b) => a.ly - b.ly);
  return !best || best.id === ship.place!.stationId ? null : Math.ceil(gearValue(ship.chassis) * TOW_SHARE + best.ly * TOW_PER_LY);
}

/** What a big ship that nobody can fly yet needs, or empty if it can be flown. */
export function renderShipNeedsHtml(snap: SimStateSnapshot, ship: Ship): string {
  const h = HULLS[ship.chassis];
  if (!h.yard) return '';
  const near = !ship.place || (ship.place.systemId === snap.currentSystemId && (ship.place.stationId ?? '') === (snap.player.dockedStationId ?? ''));
  const where = ship.place && !near ? `<p class="vw-muted-note">It lies in ${escapeHtml(starName(snap, ship.place.systemId))}.</p>` : '';
  if (ship.crippled) {
    const goods = Object.fromEntries(count(h.yard.goods).filter((id) => RESOURCES[id].group !== 'ore').map((id) => [id, Math.round(h.yard!.goods[id]! * REPAIR_SHARE)])) as Goods;
    const tow = towCost(snap, ship);
    const ready = near && count(goods).every((id) => pooledCount(snap, id, true) >= goods[id]!);
    return `<p class="vw-muted-note text-danger">Crippled. A repair takes ${escapeHtml(listGoods(goods))}, from your hold or stores beside it.</p>${where}
      <button type="button" class="vw-btn vw-btn-accent" data-yard-act="repair" data-id="${ship.id}" ${ready ? '' : 'disabled'}>Repair</button>
      ${tow === null ? '' : `<button type="button" class="vw-btn" data-yard-act="tow" data-id="${ship.id}" ${snap.player.credits >= tow ? '' : 'disabled'}>Tow to my nearest yard or Cradle for ${tow.toLocaleString()} cr</button>`}`;
  }
  const short = (h.crew ?? 0) - (ship.crew ?? 0);
  if (short <= 0 || ship.id === snap.player.shipId) return '';
  const colony = snap.outposts.some((o) => o.systemId === snap.currentSystemId && (o.population ?? 0) >= 2 * short);
  return `<p class="vw-muted-note">It needs a crew of ${h.crew} before you can fly it.</p>${where}
    <button type="button" class="vw-btn vw-btn-accent" data-yard-act="crew" data-id="${ship.id}" ${near ? '' : 'disabled'}>Hire its crew for ${(short * CREW_PRICE).toLocaleString()} cr</button>
    ${colony && near ? `<button type="button" class="vw-btn" data-yard-act="colony" data-id="${ship.id}">Take ${short} people from my colony</button>` : ''}`;
}

export function bindYardEvents(root: HTMLElement, dispatch: (cmd: SimCommand) => void): void {
  let armed: HTMLElement | null = null;
  root.querySelectorAll<HTMLElement>('[data-yard-act]').forEach((el) => {
    const id = Number(el.dataset.id);
    const act = el.dataset.yardAct;
    if (act === 'open') {
      el.addEventListener('change', () => dispatch({ type: 'OPEN_SITE', siteId: id, open: (el as HTMLInputElement).checked }));
      return;
    }
    el.addEventListener('click', () => {
      if (act === 'lay') dispatch({ type: 'LAY_KEEL', chassis: el.dataset.chassis as HullId });
      else if (act === 'give') dispatch({ type: 'GIVE_PARTS', siteId: id });
      else if (act === 'crew') dispatch({ type: 'CREW_SHIP', shipId: id });
      else if (act === 'colony') dispatch({ type: 'CREW_SHIP', shipId: id, colony: true });
      else if (act === 'repair') dispatch({ type: 'REPAIR_SHIP', shipId: id });
      else if (act === 'tow') dispatch({ type: 'TOW_SHIP', shipId: id });
      else if (armed !== el) {
        // The time is lost, so ask twice.
        armed = el;
        const { lost } = el.dataset;
        el.textContent = lost ? `You lose the time and ${lost}. Sure?` : 'The time is lost. Sure?';
      } else dispatch({ type: 'SCRAP_SITE', siteId: id });
    });
  });
}
