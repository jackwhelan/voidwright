import { escapeHtml } from './empire-ui';
import { APP_DOWNLOAD_URL } from './native';

export type StartMode = 'guest' | 'login' | 'register';

export interface StartState {
  open: boolean;
  mode: StartMode;
  busy: boolean;
  message: string;
  updateUrl: string | null;
  /** The offline save could not be opened, so a new game must be offered. */
  soloUnreadable: boolean;
  /** There is a game from the old offline mode on this device. */
  oldSolo?: boolean;
}

const COPY: Record<StartMode, { button: string; note: string }> = {
  guest: { button: 'Play now', note: 'No password needed. Your pilot is tied to this device until you create an account.' },
  login: { button: 'Sign in', note: 'Play the same pilot on your phone and in the browser.' },
  register: { button: 'Create account', note: 'Choose a callsign and a password of at least 6 characters.' },
};

const TABS: [StartMode, string][] = [
  ['guest', 'New pilot'],
  ['login', 'Sign in'],
  ['register', 'New account'],
];

/** The main menu: pick a pilot for the live server, or play offline. */
export function renderStartHtml(st: StartState, callsign: string, serverUrl: string, signedInAs: string | null, native: boolean): string {
  const update = st.updateUrl
    ? `<a class="vw-start-update" href="${escapeHtml(st.updateUrl)}" target="_blank" rel="noopener">A new version of the app is ready. Tap to download it.</a>`
    : '';
  const message = st.message ? `<p class="vw-start-msg" role="status">${escapeHtml(st.message)}</p>` : '';
  const again = st.soloUnreadable
    ? `<button id="start-solo-again" class="vw-btn vw-btn-danger" type="button">Start a new offline game</button>
      <p class="vw-muted-note">A copy of the save that can't be opened stays on this device.</p>`
    : '';
  const old = st.oldSolo ? '<button id="start-old-solo" class="vw-start-link" type="button">Open your old offline game</button>' : '';
  const offline = `<button id="start-offline" class="vw-btn vw-btn-ghost" type="button">Play offline</button>${st.busy ? '' : again + old}`;
  if (st.busy) {
    return `${update}<div class="vw-start-busy"><span class="vw-start-spinner" aria-hidden="true"></span>Loading…</div>${message}${offline}`;
  }
  const back = signedInAs
    ? `<button id="start-continue" class="vw-btn vw-btn-accent" type="button">Continue as ${escapeHtml(signedInAs)}</button>`
    : '';
  return `
    ${update}
    ${back}
    <div class="vw-tabs vw-start-tabs" role="tablist">
      ${TABS.map(([id, label]) => `<button type="button" role="tab" class="vw-tab ${st.mode === id ? 'active' : ''}" aria-selected="${st.mode === id}" data-start-mode="${id}">${label}</button>`).join('')}
    </div>
    <form id="start-form" class="vw-start-form" autocomplete="on">
      <label>Callsign
        <input id="start-callsign" class="vw-input" type="text" name="username" maxlength="24" autocapitalize="off" autocomplete="username" spellcheck="false" value="${escapeHtml(callsign)}" />
      </label>
      ${
        st.mode === 'guest'
          ? ''
          : `<label>Password
        <input id="start-password" class="vw-input" type="password" name="password" autocomplete="${st.mode === 'login' ? 'current-password' : 'new-password'}" />
      </label>`
      }
      ${message}
      <button class="vw-btn ${signedInAs ? 'vw-btn-ghost' : 'vw-btn-accent'}" type="submit">${COPY[st.mode].button}</button>
      <p class="vw-muted-note">${COPY[st.mode].note}</p>
      <details class="vw-start-server">
        <summary>Server address</summary>
        <input id="start-server" class="vw-input" type="url" autocapitalize="off" spellcheck="false" value="${escapeHtml(serverUrl)}" aria-label="Server address" />
      </details>
    </form>
    ${offline}
    ${st.mode === 'login' ? '<a class="vw-start-link" href="./delete-account.html">Delete an account</a>' : ''}
    ${native ? '' : `<a class="vw-start-link" href="${APP_DOWNLOAD_URL}">Download the Android app</a>`}`;
}
