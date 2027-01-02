import type { MultiplayerSnapshotExt } from '../sim-core/types';

type Field = HTMLInputElement | HTMLSelectElement;

const fieldsIn = (el: HTMLElement) => Array.from(el.querySelectorAll<Field>('input, select')).filter(keyOf);
const keyOf = (f: Field): string => f.id || (f.dataset.mpTollInput ? `toll:${f.dataset.mpTollInput}` : '');

/** What the page put in the field, before the player touched it. */
function defaultOf(f: Field): string {
  if (f instanceof HTMLInputElement) return f.defaultValue;
  const options = Array.from(f.options);
  return (options.find((o) => o.defaultSelected) ?? options[0])?.value ?? '';
}

/**
 * Remembers what the player has typed and where the cursor is, before a panel is drawn anew.
 * Call the result once the new fields and their listeners are in place. A field whose own
 * value has changed since, such as a toll that was just set, shows the new value.
 */
export function keepInputs(el: HTMLElement): () => void {
  const typed = fieldsIn(el)
    .filter((f) => f.value !== defaultOf(f))
    .map((f) => ({ key: keyOf(f), value: f.value, was: defaultOf(f) }));
  const active = document.activeElement as Field | null;
  const focused = active && el.contains(active) && fieldsIn(el).includes(active) ? keyOf(active) : null;
  const cursor = active instanceof HTMLInputElement ? [active.selectionStart, active.selectionEnd] : null;
  return () => {
    for (const { key, value, was } of typed) {
      const f = fieldsIn(el).find((x) => keyOf(x) === key);
      if (!f || defaultOf(f) !== was) continue;
      if (f instanceof HTMLSelectElement && !Array.from(f.options).some((o) => o.value === value)) continue;
      f.value = value;
      if (f instanceof HTMLSelectElement) f.dispatchEvent(new Event('change')); // it may decide what other fields show
    }
    if (!focused) return;
    const f = fieldsIn(el).find((x) => keyOf(x) === focused);
    f?.focus({ preventScroll: true });
    // Number fields have no cursor position to set.
    if (f instanceof HTMLInputElement && cursor && cursor[0] !== null) f.setSelectionRange(cursor[0], cursor[1]);
  };
}

/** The slider or button under the player's finger. */
let sliding: Element | null = null;
if (typeof window !== 'undefined') {
  window.addEventListener('pointerdown', (e) => (sliding = (e.target as Element | null)?.closest?.('input[type="range"], button, summary') ?? null), true);
  for (const end of ['pointerup', 'pointercancel', 'blur']) window.addEventListener(end, () => (sliding = null));
}

/** Whether a list in this panel is open, or a slider or button is held. Drawing the panel anew would take it from under the player's finger. */
export function isPicking(el: HTMLElement): boolean {
  if (sliding && el.contains(sliding)) return true;
  try {
    return el.querySelector('select:open') !== null;
  } catch {
    return false; // a browser from before 2025 cannot tell
  }
}

/** Remembers which button has the focus before a panel is drawn anew, so that keyboard users keep their place. */
export function keepFocus(el: HTMLElement): () => void {
  const was = document.activeElement;
  if (!(was instanceof HTMLElement) || !el.contains(was)) return () => {};
  // A button on a part may do something else afterwards, but it stays on that part.
  const keys = was.dataset.partId ? ['data-part-id'] : was.getAttributeNames().filter((n) => n.startsWith('data-'));
  if (keys.length === 0) return () => {};
  const selector = keys.map((n) => `[${n}="${CSS.escape(was.getAttribute(n)!)}"]`).join('');
  return () => el.querySelector<HTMLElement>(`button${selector}`)?.focus({ preventScroll: true });
}

/** Remembers which folded parts are open before a panel is drawn anew. Each needs its own `data-fold`. */
export function keepFolds(el: HTMLElement): () => void {
  const folds = () => Array.from(el.querySelectorAll<HTMLDetailsElement>('details[data-fold]'));
  const was = new Map(folds().map((d) => [d.dataset.fold, d.open]));
  return () => folds().forEach((d) => (d.open = was.get(d.dataset.fold) ?? d.open));
}

/** Why a player cannot write to others or name things yet, or null. */
export function whyNoWriting(mp: MultiplayerSnapshotExt | undefined): 'guest' | 'rules' | null {
  return mp?.guest ? 'guest' : mp?.mustAccept ? 'rules' : null;
}

/** What a guest on their first day sees instead of a form that gives something to others, or ''. */
export function newGuestHtml(mp: MultiplayerSnapshotExt | undefined, what: string): string {
  if (!mp?.giftsFromMs) return '';
  return `<p class="vw-muted-note">Guests can ${what} after their first day. Or keep your pilot with a password, and do it now.</p>
      <button type="button" class="vw-btn vw-btn-primary" data-keep-pilot>Keep your pilot</button>`;
}

/** Said where a name would be typed. */
export function plainNameNote(mp: MultiplayerSnapshotExt | undefined, what: string): string {
  return `${what} ${whyNoWriting(mp) === 'guest' ? 'To choose your own, set a password in settings.' : 'To choose your own, open Chat and accept the rules.'}`;
}
