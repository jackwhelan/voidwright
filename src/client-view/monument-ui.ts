/** The Empire's list of monuments, and the pictures of models that it shares with the planet screen. */
import { RESOURCES } from '../sim-core/catalog';
import { MONUMENT_RULES, MONUMENTS, MONUMENTS_BY_ID, monumentsBySystem, isOwnMonument, ownMonuments } from '../sim-core/monuments';
import { PROJECTS_BY_ID } from '../sim-core/projects';
import type { ResourceId, SimStateSnapshot } from '../sim-core/types';
import type { Art, TownStyle } from './art/art';
import { drawBuilding, drawProject } from './art/buildings';
import { escapeHtml, pooledCount } from './empire-ui';

/** A picture of a grand project or a monument, painted once it is in the page. */
export const modelPicture = (kind: string, level = 3) => `<canvas class="vw-project-pic" width="192" height="240" data-model="${kind}" data-level="${level}" aria-hidden="true"></canvas>`;

/** Paints the pictures in part of the page. Returns whether some are still to be drawn. */
export function paintModels(root: HTMLElement, art: Art, look: TownStyle): boolean {
  let waiting = false;
  for (const c of root.querySelectorAll<HTMLCanvasElement>('[data-model]')) {
    if (c.dataset.drawn) continue;
    const kind = c.dataset.model!;
    const level = Number(c.dataset.level);
    const got = art.building({ kind, level, seed: 1, worn: false }, look, false, 256);
    const ctx = c.getContext('2d')!;
    ctx.clearRect(0, 0, c.width, c.height);
    // The picture's empty sides are left out.
    if (got.canvas) ctx.drawImage(got.canvas, got.canvas.width * 0.15, 0, got.canvas.width * 0.8, got.canvas.height, 0, 0, c.width, c.height);
    else if (PROJECTS_BY_ID[kind]) drawProject(ctx, kind, level, c.width / 2, c.height * 0.66, c.width / 6, 0);
    else drawBuilding(ctx, kind, 1, c.width / 2, c.height * 0.66, c.width / 3, 0);
    if (got.final) c.dataset.drawn = '1';
    else waiting = true;
  }
  return waiting;
}

export const monumentPrice = `${MONUMENT_RULES.credits.toLocaleString()} cr`;

export function monumentsHtml(snap: SimStateSnapshot, confirming: string | null): string {
  const star = snap.activeSystem.star;
  const own = ownMonuments(snap);
  const elsewhere = (snap.monuments ?? []).filter((m) => isOwnMonument(snap, m) && m.systemId !== star.id && MONUMENTS_BY_ID[m.kind]);
  const others = elsewhere.length
    ? `<div class="vw-card"><div class="vw-card-title">Your other monuments</div>${elsewhere
        .map((m) => `<div class="vw-mono-dim">${escapeHtml(MONUMENTS_BY_ID[m.kind].name)} · ${escapeHtml(snap.knownStars.find((s) => s.id === m.systemId)?.name ?? m.systemId)}</div>`).join('')}</div>`
    : '';
  if (own.length) {
    return own.map((m) => {
      const def = MONUMENTS_BY_ID[m.kind];
      const planet = snap.activeSystem.planets.find((p) => p.id === m.planetId);
      const sure = confirming === `${star.id}:${m.planetId ?? ''}`;
      return `<div class="vw-card" data-testid="monument-card"><div class="vw-card-title">Your monument in ${escapeHtml(star.name)}</div>
      <div class="vw-project-head">${modelPicture(m.kind, planet ? 1 : 2)}<div><strong>${escapeHtml(def.name)}</strong><div class="vw-mono-dim">${escapeHtml(def.text)}</div>
      <div class="vw-mono-dim">${planet ? `It stands in your colony on ${escapeHtml(planet.name)}.` : 'It floats in space.'} Everyone sees it on their map with your callsign.</div>
      <div class="vw-btn-row">${planet ? `<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-emp-planet="${escapeHtml(planet.id)}">Show</button>` : ''}
      <button type="button" class="vw-btn vw-btn-xs ${sure ? 'vw-btn-danger' : 'vw-btn-ghost'}" data-monument-down="${escapeHtml(m.planetId ?? '')}">${sure ? 'Really take it down?' : 'Take it down'}</button></div>
      ${sure ? '<div class="vw-mono-dim text-amber">You get back half of what it cost, the goods in your warehouse here.</div>' : ''}</div></div></div>`;
    }).join('') + others;
  }
  const colonies = snap.outposts.filter((o) => o.systemId === star.id && o.hex !== undefined && o.works);
  const busy = (planetId: string) => snap.expedition?.planetId === planetId;
  const full = (monumentsBySystem(snap).get(star.id) ?? []).filter((m) => !m.planetId).length >= MONUMENT_RULES.spots;
  return `<div class="vw-card" data-testid="monument-card"><div class="vw-card-title">Build a monument in ${escapeHtml(star.name)}</div>
    <div class="vw-mono-dim">Only for show: it stays on everyone's map with your callsign, and does nothing else. You can have one in each system, in space${colonies.length ? ' or in your colony' : ', or in a colony if you have one there'}. Each costs ${monumentPrice} and goods.</div>
    ${snap.player.credits < MONUMENT_RULES.credits ? `<div class="vw-mono-dim text-danger">You have ${Math.floor(snap.player.credits).toLocaleString()} cr.</div>` : ''}
    ${colonies.some((o) => busy(o.planetId)) ? '<div class="vw-mono-dim text-amber">Bring your rover or crew home before you build in the colony it is at.</div>' : ''}
    ${full ? `<div class="vw-mono-dim text-amber">${MONUMENT_RULES.spots} monuments float here already, so there is no more room in space.</div>` : ''}
    ${MONUMENTS.map((d) => {
      const goods = Object.entries(d.goods) as [ResourceId, number][];
      const ready = snap.player.credits >= MONUMENT_RULES.credits && goods.every(([id, n]) => pooledCount(snap, id, true) >= n);
      const off = ready ? '' : 'disabled';
      return `<div class="vw-project-row">${modelPicture(d.id, 2)}<div><strong>${escapeHtml(d.name)}</strong><div class="vw-mono-dim">${escapeHtml(d.text)}</div>
        ${goods.map(([id, n]) => { const have = pooledCount(snap, id, true); return `<div class="vw-mono-dim ${have >= n ? 'text-success' : ''}">${escapeHtml(RESOURCES[id].name)} ${have >= n ? `${n} ✓` : `${have.toLocaleString()} / ${n}`}</div>`; }).join('')}
        <div class="vw-btn-row"><button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-monument-space="${d.id}" ${off || (full ? 'disabled' : '')}>Build in space</button>
        ${colonies.map((o) => `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-monument-colony="${d.id}" data-planet="${escapeHtml(o.planetId)}" ${off || (busy(o.planetId) ? 'disabled title="Your rover or crew is there"' : '')}>On ${escapeHtml(o.planetName)}</button>`).join('')}</div></div></div>`;
    }).join('')}
    <div class="vw-mono-dim">The goods can lie in your hold, warehouse, colonies and stations here, so you can bring them in several trips.</div></div>${others}`;
}
