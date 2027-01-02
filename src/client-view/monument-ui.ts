/** The Empire's list of monuments, and the pictures of models that it shares with the planet screen. */
import { RESOURCES } from '../sim-core/catalog';
import { MONUMENT_RULES, MONUMENTS, MONUMENTS_BY_ID, monumentsBySystem, isOwnMonument, ownMonuments } from '../sim-core/monuments';
import { PROJECTS_BY_ID } from '../sim-core/projects';
import type { ResourceId, SimStateSnapshot } from '../sim-core/types';
import type { Art, TownStyle } from './art/art';
import { drawBuilding, drawPort, drawProject } from './art/buildings';
import { PORT_KIND } from './art/port-models';
import { starById } from '../sim-core/galaxy';
import { type EmpireUiState, escapeHtml, pooledCount, priceLine } from './empire-ui';
import { pageHeadHtml, rowHtml } from './ui-kit';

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
    else if (kind === PORT_KIND) drawPort(ctx, look.gentle, level, c.width / 2, c.height * 0.66, c.width / 6, 0);
    else if (PROJECTS_BY_ID[kind]) drawProject(ctx, kind, level, c.width / 2, c.height * 0.66, c.width / 6, 0);
    else drawBuilding(ctx, kind, 1, c.width / 2, c.height * 0.66, c.width / 3, 0);
    if (got.final) c.dataset.drawn = '1';
    else waiting = true;
  }
  return waiting;
}

export const monumentPrice = `${MONUMENT_RULES.credits.toLocaleString()} cr`;

export function monumentsHtml(snap: SimStateSnapshot, st: EmpireUiState): string {
  const star = snap.activeSystem.star;
  const own = ownMonuments(snap);
  const elsewhere = (snap.monuments ?? []).filter((m) => isOwnMonument(snap, m) && m.systemId !== star.id && MONUMENTS_BY_ID[m.kind]);
  const others = elsewhere.length
    ? `<h3>Your other monuments</h3>${elsewhere.map((m) => rowHtml({ icon: 'ui_monument', title: escapeHtml(MONUMENTS_BY_ID[m.kind].name), sub: `In ${escapeHtml(starById(snap.knownStars, m.systemId)?.name ?? m.systemId)}`, attrs: `data-emp-map="${escapeHtml(m.systemId)}"` })).join('')}`
    : '';
  const head = pageHeadHtml('Monuments', 'Only for show: everyone sees them on their map, with your name', 'data-emp-back');
  if (own.length) {
    return `${head}<div class="vw-rows"><h3>In ${escapeHtml(star.name)}</h3>${own.map((m) => {
      const def = MONUMENTS_BY_ID[m.kind];
      const planet = snap.activeSystem.planets.find((p) => p.id === m.planetId);
      const sure = st.confirmMonument === `${star.id}:${m.planetId ?? ''}`;
      return `<div class="vw-row-body vw-monument" data-testid="monument-card">${modelPicture(m.kind, planet ? 1 : 2)}<div><strong>${escapeHtml(def.name)}</strong><p>${escapeHtml(def.text)}</p>
        <p>${planet ? `It stands in your colony on ${escapeHtml(planet.name)}.` : 'It floats in space.'}</p>
        <div class="vw-btn-row">${planet ? `<button type="button" class="vw-btn vw-btn-accent" data-emp-planet="${escapeHtml(planet.id)}">Show it</button>` : ''}
        <button type="button" class="vw-btn ${sure ? 'vw-btn-danger' : 'vw-btn-ghost'}" data-monument-down="${escapeHtml(m.planetId ?? '')}">${sure ? 'Really take it down?' : 'Take it down'}</button></div>
        ${sure ? '<p class="text-amber">You get back half of what it cost, the goods in your warehouse here.</p>' : ''}</div></div>`;
    }).join('')}${others}</div>`;
  }
  const colonies = snap.outposts.filter((o) => o.systemId === star.id && o.hex !== undefined && o.works);
  const busy = (planetId: string) => snap.expedition?.planetId === planetId;
  const full = (monumentsBySystem(snap).get(star.id) ?? []).filter((m) => !m.planetId).length >= MONUMENT_RULES.spots;
  const rows = MONUMENTS.map((d) => {
    const goods = Object.entries(d.goods) as [ResourceId, number][];
    const lacks = goods.filter(([id, n]) => pooledCount(snap, id, true) < n);
    const short = MONUMENT_RULES.credits - snap.player.credits;
    const ready = short <= 0 && !lacks.length;
    const open = st.open === `mon:${d.id}`;
    const row = rowHtml({ icon: 'ui_monument', title: escapeHtml(d.name), sub: ready ? 'You have all it takes' : [short > 0 && 'credits', lacks.length > 0 && `${lacks.length} of ${goods.length} goods`].filter(Boolean).join(' and ').replace(/^./, (c) => c.toUpperCase()) + ' missing', tone: ready ? 'good' : '', attrs: `data-emp-open="mon:${d.id}"`, open });
    if (!open) return row;
    const why = [
      !ready && 'You don\'t have everything for it yet.',
      full && d.space && `${MONUMENT_RULES.spots} monuments float here already, so there is no more room in space.`,
      !d.space && !colonies.length && 'It stands on the ground, so you need a colony in this system.',
      colonies.some((o) => busy(o.planetId)) && 'Bring your rover or crew home before you build in the colony it is at.',
    ].filter(Boolean);
    return `${row}<div class="vw-row-body vw-monument">${modelPicture(d.id, d.space ? 2 : 1)}<div><p>${escapeHtml(d.text)}</p>
        <ul class="vw-price">${priceLine(monumentPrice, MONUMENT_RULES.credits, snap.player.credits)}${goods.map(([id, n]) => priceLine(`${n.toLocaleString()} ${escapeHtml(RESOURCES[id].name)}`, n, pooledCount(snap, id, true))).join('')}</ul></div>
        <div class="vw-monument-go">${why.map((w) => `<p class="text-amber">${w}</p>`).join('')}
        <div class="vw-btn-row">${d.space ? `<button type="button" class="vw-btn vw-btn-primary" data-monument-space="${d.id}" ${ready && !full ? '' : 'disabled'}>Build in space</button>` : ''}
        ${colonies.map((o) => `<button type="button" class="vw-btn vw-btn-accent" data-monument-colony="${d.id}" data-planet="${escapeHtml(o.planetId)}" ${ready && !busy(o.planetId) ? '' : 'disabled'}>Build on ${escapeHtml(o.planetName)}</button>`).join('')}</div></div></div>`;
  }).join('');
  return `${head}<div class="vw-rows" data-testid="monument-card"><h3>Build one in ${escapeHtml(star.name)}</h3>
    <p class="vw-muted-note">One in each system, for ${monumentPrice} and goods. The goods can lie in your hold, warehouse, colonies and stations here, so you can bring them in several trips. The Great Beacon and the Halo Ring can also float in space.</p>${rows}${others}</div>`;
}
