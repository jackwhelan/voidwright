import { rowHtml, type Row } from './ui-kit';

/** A row that opens in place, and folds for what only some players want to read. */

export function openRowHtml(row: Row & { open: boolean }, body: () => string): string {
  return `<div class="vw-open ${row.open ? 'is-open' : ''}">${rowHtml(row)}${row.open ? `<div class="vw-open-body">${body()}</div>` : ''}</div>`;
}

/** The folds that are open, so that they stay open when a screen is drawn anew. */
const openFolds = new Set<string>();

export function foldHtml(id: string, title: string, body: string, opts: { end?: string; open?: boolean } = {}): string {
  return `<details class="vw-fold" data-fold="${id}" ${opts.open || openFolds.has(id) ? 'open' : ''}>
    <summary><span>${title}</span>${opts.end ? `<small>${opts.end}</small>` : ''}</summary>
    <div class="vw-fold-body">${body}</div></details>`;
}

export function bindFolds(root: HTMLElement): void {
  root.querySelectorAll<HTMLDetailsElement>('[data-fold]').forEach((d) =>
    d.addEventListener('toggle', () => (d.open ? openFolds.add(d.dataset.fold!) : openFolds.delete(d.dataset.fold!))),
  );
}
