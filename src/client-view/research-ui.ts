import { RESOURCES } from '../sim-core/catalog';
import { RESEARCH_LIST, RESEARCH_TREE } from '../sim-core/phase1-catalog';
import { researchGoods, researchSpeed, TUNING_LIST, TUNING_SLOTS } from '../sim-core/research';
import { projectWorks } from '../sim-core/projects';
import { RULES } from '../sim-core/rules';
import type { ResearchBranch, ResearchId, ResourceId, SimCommand, SimStateSnapshot, TuningSlot } from '../sim-core/types';
import { escapeHtml, formatHours, pooledCount } from './empire-ui';
import { icon } from './icons';
import { foldHtml } from './open-row';
import { lockedHtml } from './ui-kit';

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

/** How much faster research is for a University. */
const schooling = (snap: SimStateSnapshot) => Math.max(0, ...snap.outposts.map((o) => projectWorks(o).research ?? 0));

/** What changes on the tab without a click, so it knows when to redraw. */
export function researchKey(snap: SimStateSnapshot): unknown {
  return [
    snap.labs,
    (snap.researchQueue ?? []).map((j) => `${j.id}:${Math.ceil(j.secLeft / researchSpeed(snap.labs ?? 0, schooling(snap)) / 60)}`),
    [...DATA_KINDS.map(([id]) => id), 'relic' as const].map((id) => pooledCount(snap, id, snap.player.jumpTransit === null)),
  ];
}

export function renderResearchHtml(snap: SimStateSnapshot): string {
  const local = snap.player.jumpTransit === null;
  const have = (id: ResourceId) => pooledCount(snap, id, local);
  const queue = snap.researchQueue ?? [];
  const labs = snap.labs ?? 0;
  const school = schooling(snap);
  const speed = researchSpeed(labs, school);
  const { queueSize, maxLabs, dataPerRelic } = RULES.research;

  let wait = 0;
  const jobs = queue
    .map((j, i) => {
      const def = RESEARCH_TREE[j.id];
      const left = j.secLeft / speed;
      wait += left;
      return `
        <div class="vw-list-row">
          <div><strong>${i + 1}. ${escapeHtml(def.name)}</strong><div class="vw-mono-dim">${i === 0 ? `${formatHours(left)} left` : `done in ${formatHours(wait)}`}</div></div>
          <button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-research-cancel="${j.id}">Cancel</button>
        </div>
        ${i === 0 ? `<div class="vw-bar-track"><div class="vw-bar-fill fill-teal" style="width:${100 - (100 * j.secLeft) / def.seconds}%"></div></div>` : ''}`;
    })
    .join('');
  const queueCard = `
    <div class="vw-card" data-testid="research-queue">
      <div class="vw-card-title">Queue ${queue.length} of ${queueSize}</div>
      ${jobs || '<p class="vw-muted-note">Nothing in progress. Projects are paid for up front and keep going while you are away.</p>'}
      <div class="vw-mono-dim">${labs > 0 ? `${labs} research lab${labs > 1 ? 's' : ''}: ${Math.round((speed - 1 - school) * 100)}% faster` : `A Research Lab on a station you own makes this faster, up to ${maxLabs} of them`}</div>${school ? `
      <div class="vw-mono-dim">Your University: ${Math.round(school * 100)}% faster</div>` : ''}
    </div>`;

  const relics = have('relic');
  const stock = `
    <div class="vw-card" data-testid="research-data">
      <div class="vw-card-title">Research data here</div>
      ${DATA_KINDS.map(([id, source]) => `<div class="vw-list-row"><div><strong class="vw-with-ico" style="color:${RESOURCES[id].color}">${icon(id)}${escapeHtml(RESOURCES[id].name)}</strong><div class="vw-mono-dim">From ${source}</div></div><strong>${have(id)}</strong></div>`).join('')}
      <div class="vw-list-row"><div><strong style="color:${RESOURCES.relic.color}">Relics</strong><div class="vw-mono-dim">Study one from your hold for ${dataPerRelic} Precursor Data</div></div>
        <div class="vw-btn-row"><strong>${relics}</strong><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-research-study="1" ${(snap.player.cargo.relic ?? 0) > 0 ? '' : 'disabled'}>Study one</button></div></div>
      <p class="vw-muted-note">Data is cargo. You can store it, sell it to other pilots, or lose it with your ship.</p>
    </div>`;

  const card = (id: ResearchId) => {
    const r = RESEARCH_TREE[id];
    if (snap.unlockedResearch.includes(id)) {
      return `<div class="vw-card card-done"><div class="vw-card-title">${escapeHtml(r.name)} <span class="vw-badge badge-safe">DONE</span></div><div class="vw-mono-dim text-teal">${escapeHtml(r.effectLabel)}</div></div>`;
    }
    const goods = Object.entries(researchGoods(r)) as Array<[ResourceId, number]>;
    const price = (text: string, ok: boolean) => `<span class="${ok ? '' : 'text-danger'}">${text}</span>`;
    const cost = [
      price(`${r.costCredits.toLocaleString()} cr`, snap.player.credits >= r.costCredits),
      ...goods.map(([rid, n]) => price(rid === 'relic' ? `${n} relic` : `${n} ${escapeHtml(RESOURCES[rid].name)}`, have(rid) >= n)),
      formatHours(r.seconds / speed),
    ].join(' · ');

    const route = researchRoute(snap, id);
    const need: Partial<Record<ResourceId, number>> = {};
    let credits = 0;
    for (const step of route) {
      credits += RESEARCH_TREE[step].costCredits;
      for (const [rid, n] of Object.entries(researchGoods(RESEARCH_TREE[step])) as Array<[ResourceId, number]>) need[rid] = (need[rid] ?? 0) + n;
    }
    const affordable = snap.player.credits >= credits && Object.entries(need).every(([rid, n]) => have(rid as ResourceId) >= n!);
    const fits = queue.length + route.length <= queueSize;
    const missing = r.requires.filter((x) => !planned(snap, x)).map((x) => escapeHtml(RESEARCH_TREE[x].name));
    const label = route.length > 1 ? `Queue all ${route.length}` : 'Queue';
    const title = !fits ? 'Not enough room in your queue' : !affordable ? 'You cannot pay for this yet' : route.map((x) => RESEARCH_TREE[x].name).join(', then ');
    return `
      <div class="vw-card" data-testid="research-${id}">
        <div class="vw-card-title">${escapeHtml(r.name)} <span class="vw-badge badge-warn">TIER ${r.tier}</span></div>
        <p class="vw-muted-note">${escapeHtml(r.summary)}</p>
        <div class="vw-mono-dim text-teal">${escapeHtml(r.effectLabel)}</div>
        ${missing.length ? `<div class="vw-mono-dim">Needs ${missing.join(' and ')}</div>` : ''}
        <div class="vw-list-row" style="margin-top:8px;">
          <span class="vw-mono-dim">${cost}</span>
          ${queued(snap, id) ? '<span class="vw-badge badge-safe">QUEUED</span>' : `<button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-research-queue="${id}" title="${escapeHtml(title)}" ${affordable && fits ? '' : 'disabled'}>${label}</button>`}
        </div>
      </div>`;
  };
  const lanes = BRANCHES.map(([branch, name]) => {
    const list = RESEARCH_LIST.filter((r) => r.branch === branch);
    const done = list.filter((r) => snap.unlockedResearch.includes(r.id)).length;
    return `<div class="vw-section-label">${name} ${done}/${list.length}</div><div class="vw-emp-grid">${list.map((r) => card(r.id)).join('')}</div>`;
  }).join('');

  return `<div class="vw-emp-grid">${queueCard}${stock}</div>${lanes}`;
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

/** The part of the fitting tab where modules are set up. */
export function renderTuningHtml(snap: SimStateSnapshot, hasMarket: boolean): string {
  const cost = RULES.research.tuneCredits;
  const needed = TUNING_SLOTS.map((slot) => TUNING_LIST.find((t) => t.slot === slot)!.requires);
  if (!needed.some((id) => snap.unlockedResearch.includes(id))) return `<div data-testid="tuning">${lockedHtml('Tuning', `Research ${escapeHtml(RESEARCH_TREE[needed[0]].name)} first`)}</div>`;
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
  const set = TUNING_SLOTS.filter((slot) => snap.player.tuning?.[slot]).length;
  return `<div data-testid="tuning">${foldHtml('tuning', 'Tuning', `<p class="vw-muted-note">Small changes that trade one strength for another.${hasMarket ? '' : ' Changing it needs a market.'}</p>${groups}`, { end: set > 0 ? `${set} set up` : 'None yet' })}</div>`;
}

export function bindTuningEvents(container: HTMLElement, dispatch: (cmd: SimCommand) => void): void {
  container.querySelectorAll<HTMLButtonElement>('[data-tune-slot]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'TUNE_SHIP', slot: b.dataset.tuneSlot as TuningSlot, tuningId: b.dataset.tuneId || null })),
  );
}
