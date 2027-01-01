import { icon } from './icons';

/**
 * The parts every screen is made of: one line per thing, tap it to open, one main button.
 * Their looks are in `src/ui-kit.css`. Text that players wrote must be escaped before it gets here.
 */

export type Tone = 'good' | 'warn' | 'bad' | '';

export interface Row {
  icon: string;
  title: string;
  /** One line on how it stands now, such as "Hull 62%". */
  sub?: string;
  /** Words or a number on the right. */
  end?: string;
  tone?: Tone;
  /** Attributes that say what a tap does, such as `data-go="market"`. */
  attrs: string;
  /** Opens below the row, so the arrow points down. */
  open?: boolean;
}

/** One thing in a list. The whole line can be tapped. */
export function rowHtml(r: Row): string {
  return `<button type="button" class="vw-row ${r.tone ? `is-${r.tone}` : ''} ${r.open ? 'is-open' : ''}" ${r.attrs} ${r.open === undefined ? '' : `aria-expanded="${r.open}"`}>
    <span class="vw-row-ico">${icon(r.icon)}</span>
    <span class="vw-row-text"><strong>${r.title}</strong>${r.sub ? `<small>${r.sub}</small>` : ''}</span>
    ${r.end ? `<span class="vw-row-end">${r.end}</span>` : ''}
    ${icon(r.open ? 'ui_down' : 'ui_next')}
  </button>`;
}

/** Something that is not open to the player yet, in one line that says how to open it. */
export function lockedHtml(name: string, how: string): string {
  return `<div class="vw-locked">${icon('ui_lock')}<span>${name}</span><small>${how}</small></div>`;
}

/** The line at the top of a page inside a screen, with the way back. */
export function pageHeadHtml(title: string, sub: string, backAttrs: string): string {
  return `<div class="vw-page-head"><button type="button" class="vw-back" aria-label="Back" ${backAttrs}>${icon('ui_back')}</button><div><h3>${title}</h3>${sub ? `<small>${sub}</small>` : ''}</div></div>`;
}

/** A thin bar that fills up. `tone` colours it. */
export function meterHtml(value: number, max: number, tone: Tone = ''): string {
  const share = max > 0 ? Math.min(1, Math.max(0, value / max)) : 0;
  return `<span class="vw-meter ${tone ? `is-${tone}` : ''}"><i style="width:${Math.round(share * 100)}%"></i></span>`;
}

/** The one thing worth doing now: a sentence, why, and a button. `actions` are buttons. */
export function calloutHtml(title: string, text: string, actions = '', tone: Tone = ''): string {
  return `<div class="vw-callout ${tone ? `is-${tone}` : ''}"><strong>${title}</strong>${text ? `<p>${text}</p>` : ''}${actions ? `<div class="vw-callout-actions">${actions}</div>` : ''}</div>`;
}
