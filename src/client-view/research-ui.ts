import { RESOURCES } from '../sim-core/catalog';
import { RESEARCH_LIST, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { researchGoods, researchSpeed, TUNING_LIST, TUNING_SLOTS } from '../sim-core/research';
import { projectWorks } from '../sim-core/projects';
import { RULES } from '../sim-core/rules';
import type { ResearchBranch, ResearchDef, ResearchId, ResourceId, SimCommand, SimStateSnapshot, TuningSlot } from '../sim-core/types';
import { type EmpireUiState, escapeHtml, formatHours, pooledCount, priceLine } from './empire-ui';
import { icon } from './icons';
import { meterHtml, pageHeadHtml, rowHtml } from './ui-kit';

const BRANCHES: Array<[ResearchBranch, string]> = [
  ['industry', 'Industry'],
  ['shipwright', 'Shipwright'],
  ['exploration', 'Exploration'],
  ['defence', 'Defence'],
  ['planetary', 'Planetary'],
  ['commerce', 'Commerce'],
];
const DATA_KINDS: Array<[ResourceId, string]> = [
  ['data_industrial', 'mining by hand'],
  ['data', 'pings, planet scans and rover sites'],
  ['data_combat', 'wrecks of rogue drones'],
  ['data_precursor', 'ruins, vaults and studying relics'],
];
const SLOT_NAMES: Record<TuningSlot, string> = {
  drive: 'Drive', shield: 'Shield', mining: 'Mining laser', weapon: 'Weapon', ammo: 'Ammunition', auxiliary: 'Auxiliary',
};

const queued = (snap: SimStateSnapshot, id: ResearchId) => (snap.researchQueue ?? []).some((j) => j.id === id);
const planned = (snap: SimStateSnapshot, id: ResearchId) => snap.unlockedResearch.includes(id) || queued(snap, id);

/** A project and everything still missing before it, in the order to research them. */
export function researchRoute(snap: SimStateSnapshot, id: ResearchId): ResearchId[] {
  const route: ResearchId[] = [];
  const visit = (r: ResearchId) => {
    if (planned(snap, r) || route.includes(r)) return;
    RESEARCH_TREE[r].requires.forEach(visit);
    route.push(r);
  };
  visit(id);
  return route;
}

/** How much faster research is for all Universities. */
const schooling = (snap: SimStateSnapshot) => snap.outposts.reduce((more, o) => more + (projectWorks(o).research ?? 0), 0);
/** How many seconds of research a second brings. */
export const researchPace = (snap: SimStateSnapshot): number => researchSpeed(snap.labs ?? 0, schooling(snap));

const isLocal = (snap: SimStateSnapshot) => snap.player.jumpTransit === null;
const goodsOf = (id: ResearchId) => Object.entries(researchGoods(RESEARCH_TREE[id])) as Array<[ResourceId, number]>;
const goodsName = (id: ResourceId, n: number) => (id === 'relic' ? `${n} ${n === 1 ? 'relic' : 'relics'}` : `${n} ${RESOURCES[id].name}`);

/** What is still missing to pay for these projects, in words. Empty if nothing is. */
export function missingFor(snap: SimStateSnapshot, route: ResearchId[]): string[] {
  const need = new Map<ResourceId, number>();
  let credits = 0;
  for (const id of route) {
    credits += RESEARCH_TREE[id].costCredits;
    for (const [rid, n] of goodsOf(id)) need.set(rid, (need.get(rid) ?? 0) + n);
  }
  const short = credits - snap.player.credits;
  return [
    ...(short > 0 ? [`${Math.ceil(short).toLocaleString()} cr`] : []),
    ...[...need].map(([rid, n]) => [rid, n - pooledCount(snap, rid, isLocal(snap))] as const).filter(([, n]) => n > 0).map(([rid, n]) => goodsName(rid, n)),
  ];
}

/** The projects whose turn it is: everything before them is done or planned. */
const inReach = (snap: SimStateSnapshot) => RESEARCH_LIST.filter((r) => !planned(snap, r.id) && r.requires.every((x) => planned(snap, x)));
/** The projects the player can start and pay for now, the cheapest first. */
export const canStart = (snap: SimStateSnapshot): ResearchDef[] => inReach(snap).filter((r) => !missingFor(snap, [r.id]).length).sort((a, b) => a.costCredits - b.costCredits);

/** What changes on the page without a click, so it knows when to redraw. */
export function researchKey(snap: SimStateSnapshot): unknown {
  return [
    snap.labs,
    (snap.researchQueue ?? []).map((j) => `${j.id}:${Math.ceil(j.secLeft / researchPace(snap) / 60)}`),
    [...DATA_KINDS.map(([id]) => id), 'relic' as const].map((id) => pooledCount(snap, id, isLocal(snap))),
  ];
}

function projectHtml(snap: SimStateSnapshot, st: EmpireUiState, r: ResearchDef, main: boolean): string {
  const open = st.open === `res:${r.id}`;
  const missing = missingFor(snap, [r.id]);
  const waits = r.requires.filter((x) => !planned(snap, x)).map((x) => escapeHtml(RESEARCH_TREE[x].name));
  const time = formatHours(r.seconds / researchPace(snap));
  const row = rowHtml({
    icon: 'ui_research', title: escapeHtml(r.name), sub: waits.length ? `Needs ${waits.join(' and ')}` : escapeHtml(r.effectLabel),
    end: `${r.costCredits.toLocaleString()} cr<br>${time}`, attrs: `data-emp-open="res:${r.id}" data-testid="research-${r.id}"`, open,
  });
  if (!open) return row;
  const route = researchRoute(snap, r.id);
  const lacks = missingFor(snap, route);
  const fits = (snap.researchQueue ?? []).length + route.length <= RULES.research.queueSize;
  const why = !fits ? `Your list has room for ${RULES.research.queueSize} projects. Wait until one is done, or cancel one.` : lacks.length && route.length === 1 ? 'You don\'t have everything for it yet.' : lacks.length ? `You still need ${lacks.map(escapeHtml).join(', ')}.` : '';
  const goods = goodsOf(r.id).map(([rid, n]) => priceLine(escapeHtml(goodsName(rid, n)), n, pooledCount(snap, rid, isLocal(snap))));
  return `${row}<div class="vw-row-body">
      <p>${escapeHtml(r.summary)}</p>
      ${waits.length ? `<p class="text-teal">${escapeHtml(r.effectLabel)}</p>` : ''}
      <ul class="vw-price">${priceLine(`${r.costCredits.toLocaleString()} cr`, r.costCredits, snap.player.credits)}${goods.join('')}<li class="is-time">${time} of research</li></ul>
      ${waits.length ? `<p>First: ${route.slice(0, -1).map((x) => escapeHtml(RESEARCH_TREE[x].name)).join(', then ')}.</p>` : ''}
      ${why ? `<p class="text-amber">${why}</p>` : ''}
      <button type="button" class="vw-btn ${main && !missing.length ? 'vw-btn-primary' : 'vw-btn-accent'} vw-btn-big" data-research-queue="${r.id}" ${why ? 'disabled' : ''}>${route.length > 1 ? `Research all ${route.length}` : (snap.researchQueue ?? []).length ? 'Research it next' : 'Start'}</button>
    </div>`;
}

/** A part of a page that is folded until the player opens it. */
export const pageFoldHtml = (st: EmpireUiState, key: string, title: string, html: string) =>
  `<details class="vw-fold" data-fold="${key}" ${st.folds[key] ? 'open' : ''}><summary><span>${title}</span></summary><div class="vw-rows">${html}</div></details>`;

export function renderResearchHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const have = (id: ResourceId) => pooledCount(snap, id, isLocal(snap));
  const queue = snap.researchQueue ?? [];
  const labs = snap.labs ?? 0;
  const school = schooling(snap);
  const speed = researchPace(snap);
  const { queueSize, maxLabs, dataPerRelic } = RULES.research;

  let wait = 0;
  const jobs = queue
    .map((j, i) => {
      const def = RESEARCH_TREE[j.id];
      wait += j.secLeft / speed;
      return `<div class="vw-running"><div><strong>${escapeHtml(def.name)}</strong><small>${i === 0 ? `${formatHours(wait)} left` : `Done in ${formatHours(wait)}`}</small>${i === 0 ? meterHtml(def.seconds - j.secLeft, def.seconds) : ''}</div>
        <button type="button" class="vw-btn vw-btn-ghost" data-research-cancel="${j.id}" aria-label="Cancel ${escapeHtml(def.name)}">Cancel</button></div>`;
    })
    .join('');
  const faster = [labs > 0 && `${labs} ${labs === 1 ? 'lab makes' : 'labs make'} it ${Math.round((speed - 1 - school) * 100)}% faster`, school && `your ${snap.outposts.filter((o) => projectWorks(o).research).length > 1 ? 'Universities' : 'University'} ${Math.round(school * 100)}% faster`].filter(Boolean).join(', ');
  const running = `<div data-testid="research-queue" class="vw-rows">${jobs || '<p class="vw-muted-note">Nothing in progress. You pay when you start, and it goes on while you are away.</p>'}</div>`;

  const relics = snap.player.cargo.relic ?? 0;
  const data = `<div class="vw-data" data-testid="research-data">${DATA_KINDS.map(([id]) => `<span>${icon(id)}<b>${have(id)}</b><small>${escapeHtml(RESOURCES[id].name.replace(/ Data$/, ''))}</small></span>`).join('')}</div>
    ${pageFoldHtml(st, 'data', 'Where data comes from', `${DATA_KINDS.map(([id, source]) => `<p><strong>${escapeHtml(RESOURCES[id].name)}</strong>: ${source}.</p>`).join('')}
      <p>Data is cargo. What counts is what you have in this system: you can store it, sell it to other pilots, or lose it with your ship.</p>
      <p>You have ${have('relic')} relics here. Study one from your hold for ${dataPerRelic} ${escapeHtml(RESOURCES.data_precursor.name)}.</p>
      <button type="button" class="vw-btn vw-btn-accent" data-research-study="1" ${relics > 0 ? '' : 'disabled'}>Study a relic</button>${relics > 0 ? '' : '<p>You have no relic in your hold.</p>'}
      <p>${labs < maxLabs ? `A research lab on a station of yours makes research faster, up to ${maxLabs} labs.` : `You have all ${maxLabs} labs that count.`}</p>`)}`;

  const start = canStart(snap);
  const save = inReach(snap).filter((r) => !start.includes(r)).sort((a, b) => a.costCredits - b.costCredits);
  const later = BRANCHES.map(([branch, name]) => {
    const all = RESEARCH_LIST.filter((r) => r.branch === branch && !planned(snap, r.id) && !start.includes(r) && !save.includes(r));
    return all.length ? pageFoldHtml(st, `res-${branch}`, `${name} <small>${all.length}</small>`, all.map((r) => projectHtml(snap, st, r, false)).join('')) : '';
  }).join('');
  const done = RESEARCH_LIST.filter((r) => snap.unlockedResearch.includes(r.id));
  const group = (title: string, html: string) => (html ? `<h3>${title}</h3>${html}` : '');
  return `${pageHeadHtml('Research', `${queue.length} of ${queueSize} in progress${faster ? ` · ${faster}` : ''}`, 'data-emp-back')}
    <div class="vw-rows">${running}${data}
      ${group('You can start now', start.map((r) => projectHtml(snap, st, r, true)).join(''))}
      ${group('Save up for', save.map((r) => projectHtml(snap, st, r, false)).join(''))}
      ${group('Opens later', later)}
      ${done.length ? pageFoldHtml(st, 'done', `Done <small>${done.length} of ${RESEARCH_LIST.length}</small>`, done.map((r) => `<p><strong>${escapeHtml(r.name)}</strong>: ${escapeHtml(r.effectLabel)}</p>`).join('')) : ''}
    </div>`;
}

export function bindResearchEvents(container: HTMLElement, snap: SimStateSnapshot, dispatch: (cmd: SimCommand) => void, rerender: () => void): void {
  const on = (selector: string, run: (data: DOMStringMap) => void) =>
    container.querySelectorAll<HTMLButtonElement>(selector).forEach((b) =>
      b.addEventListener('click', () => {
        run(b.dataset);
        rerender();
      }),
    );
  on('[data-research-queue]', (d) => {
    for (const researchId of researchRoute(snap, d.researchQueue as ResearchId)) dispatch({ type: 'QUEUE_RESEARCH', researchId });
  });
  on('[data-research-cancel]', (d) => dispatch({ type: 'CANCEL_RESEARCH', researchId: d.researchCancel as ResearchId }));
  on('[data-research-study]', () => dispatch({ type: 'STUDY_RELIC' }));
}

/** True when the hull is damaged and the player has learned to patch it with Ferrite. */
export function canFieldRepair(snap: SimStateSnapshot): boolean {
  return snap.unlockedResearch.includes('field_repairs') && !snap.player.jumpTransit && snap.player.hull < snap.stats.maxHull;
}

/** How the ship is tuned, in one line, or what opens tuning. */
export function tuningStatus(snap: SimStateSnapshot): { locked: boolean; text: string } {
  const needed = TUNING_SLOTS.map((slot) => TUNING_LIST.find((t) => t.slot === slot)!.requires);
  if (!needed.some((id) => snap.unlockedResearch.includes(id))) return { locked: true, text: `after researching ${escapeHtml(RESEARCH_TREE[needed[0]].name)}` };
  const set = TUNING_SLOTS.filter((slot) => snap.player.tuning?.[slot]).length;
  return { locked: false, text: set > 0 ? `${set} of ${TUNING_SLOTS.length} set up` : 'Trade one strength for another' };
}

/** The page where modules are set up. */
export function renderTuningHtml(snap: SimStateSnapshot, hasMarket: boolean): string {
  const cost = RULES.research.tuneCredits;
  const groups = TUNING_SLOTS.map((slot) => {
    const options = TUNING_LIST.filter((t) => t.slot === slot);
    const need = options[0].requires;
    if (!snap.unlockedResearch.includes(need)) {
      return `<div class="vw-list-row"><strong>${SLOT_NAMES[slot]}</strong><span class="vw-mono-dim">Needs ${escapeHtml(RESEARCH_TREE[need].name)}</span></div>`;
    }
    return `
      <h3 class="vw-sub-head">${SLOT_NAMES[slot]}</h3>
      <div class="vw-slot-row">${options
        .map((t) => {
          const on = snap.player.tuning?.[slot] === t.id;
          return `
            <div class="vw-item-card ${on ? 'equipped' : ''}">
              <div><span class="vw-item-name">${escapeHtml(t.name)}</span><p class="vw-item-desc">${escapeHtml(t.text)}</p></div>
              <button type="button" class="vw-btn vw-btn-xs ${on ? 'vw-btn-ghost' : 'vw-btn-amber'}" data-tune-slot="${slot}" data-tune-id="${on ? '' : t.id}" ${!hasMarket || (!on && snap.player.credits < cost) ? 'disabled' : ''}>${on ? 'Remove' : `Set up · ${cost} cr`}</button>
            </div>`;
        })
        .join('')}</div>`;
  }).join('');
  return `<div data-testid="tuning"><p class="vw-muted-note">Small changes that trade one strength for another.${hasMarket ? '' : ' Changing it needs a market.'}</p>${groups}</div>`;
}

export function bindTuningEvents(container: HTMLElement, dispatch: (cmd: SimCommand) => void): void {
  container.querySelectorAll<HTMLButtonElement>('[data-tune-slot]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'TUNE_SHIP', slot: b.dataset.tuneSlot as TuningSlot, tuningId: b.dataset.tuneId || null })),
  );
}
