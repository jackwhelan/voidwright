import { escapeHtml } from './empire-ui';
import { APP_DOWNLOAD_URL, LEGAL_LINKS } from './native';

export type StartMode = 'guest' | 'login' | 'register' | 'recover';

export interface StartState {
  open: boolean;
  mode: StartMode;
  busy: boolean;
  message: string;
  updateUrl: string | null;
  /** The offline save could not be opened, so a new game must be offered. */
  soloUnreadable: boolean;
  /** Ticked that they are old enough and accept the rules. */
  accepted: boolean;
}

const COPY: Record<StartMode, { button: string; note: string }> = {
  guest: { button: 'Play now', note: 'No password needed. Your pilot is tied to this device until you create an account.' },
  login: { button: 'Sign in', note: 'Play the same pilot on your phone and in the browser.' },
  register: { button: 'Create account', note: 'Choose a callsign and a password of at least 8 characters.' },
  recover: { button: 'Set new password', note: 'You got the code when you made the account. This signs out your other devices.' },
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
  const offline = `<button id="start-offline" class="vw-btn vw-btn-ghost" type="button">Play offline</button>${st.busy ? '' : again}`;
  if (st.busy) {
    return `${update}<div class="vw-start-busy"><span class="vw-start-spinner" aria-hidden="true"></span>Loading…</div>${message}${offline}`;
  }
  const tab = st.mode === 'recover' ? 'login' : st.mode;
  const back = signedInAs
    ? `<button id="start-continue" class="vw-btn vw-btn-accent" type="button">Continue as ${escapeHtml(signedInAs)}</button>`
    : '';
  return `
    ${update}
    ${back}
    <div class="vw-tabs vw-start-tabs" role="tablist">
      ${TABS.map(([id, label]) => `<button type="button" role="tab" class="vw-tab ${tab === id ? 'active' : ''}" aria-selected="${tab === id}" data-start-mode="${id}">${label}</button>`).join('')}
    </div>
    <form id="start-form" class="vw-start-form" autocomplete="on">
      <label>Callsign
        <input id="start-callsign" class="vw-input" type="text" name="username" maxlength="24" autocapitalize="off" autocomplete="username" spellcheck="false" value="${escapeHtml(callsign)}" />
      </label>
      ${
        st.mode === 'guest'
          ? ''
          : `${
              st.mode === 'recover'
                ? `<label>Recovery code
        <input id="start-code" class="vw-input" type="text" autocapitalize="characters" autocomplete="off" spellcheck="false" placeholder="XXXX-XXXX-XXXX-XXXX" required />
      </label>`
                : ''
            }<label>${st.mode === 'recover' ? 'New password' : 'Password'}
        <input id="start-password" class="vw-input" type="password" name="password" autocomplete="${st.mode === 'login' ? 'current-password' : 'new-password'}" />
      </label>`
      }
      ${
        tab === 'login'
          ? ''
          : `<label class="vw-start-accept"><input id="start-accept" type="checkbox" required ${st.accepted ? 'checked' : ''} /><span>I am 13 or older and accept the rules</span></label>`
      }
      ${message}
      <button class="vw-btn ${signedInAs ? 'vw-btn-ghost' : 'vw-btn-accent'}" type="submit">${COPY[st.mode].button}</button>
      <p class="vw-muted-note">${COPY[st.mode].note}</p>
      ${st.mode === 'login' ? '<button id="start-forgot" class="vw-btn vw-btn-ghost" type="button" data-start-mode="recover">Forgot your password?</button>' : ''}
      <details class="vw-start-server">
        <summary>Server address</summary>
        <input id="start-server" class="vw-input" type="url" autocapitalize="off" spellcheck="false" value="${escapeHtml(serverUrl)}" aria-label="Server address" />
      </details>
    </form>
    ${offline}
    <p class="vw-start-link">${LEGAL_LINKS}</p>
    ${st.mode === 'login' ? '<a class="vw-start-link" href="./delete-account.html">Delete an account</a>' : ''}
    ${native ? '' : `<a class="vw-start-link" href="${APP_DOWNLOAD_URL}">Download the Android app</a>`}`;
}
