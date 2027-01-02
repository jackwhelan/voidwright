import { escapeHtml } from './empire-ui';
import { APP_DOWNLOAD_URL, LEGAL_LINKS } from './native';
import { pageHeadHtml, rowHtml } from './ui-kit';

export type StartMode = 'guest' | 'login' | 'register' | 'recover';

export interface StartState {
  open: boolean;
  mode: StartMode;
  busy: boolean;
  message: string;
  updateUrl: string | null;
  /** The server no longer accepts this version of the game. */
  outdated: boolean;
  /** The offline save could not be opened, so a new game must be offered. */
  soloUnreadable: boolean;
  /** Ticked that they are old enough and accept the rules. */
  accepted: boolean;
  /** The recovery code as typed, so that a refusal does not erase it. */
  code: string;
}

const HEAD: Record<StartMode, string> = { guest: '', login: 'Sign in', register: 'Create an account', recover: 'Choose a new password' };
const BUTTON: Record<StartMode, string> = { guest: 'Play now', login: 'Sign in', register: 'Create account', recover: 'Set new password' };
const NOTE: Record<StartMode, string> = {
  guest: 'With other players, in one shared galaxy. No password needed: your pilot stays on this device until you make an account.',
  login: 'Play the same pilot on your phone and in the browser.',
  register: 'Your pilot is then yours on any device. Choose a password of at least 8 characters.',
  recover: 'You got the code when you made the account. This signs out your other devices.',
};

/** The form that makes a new pilot, or opens an old one. */
function pilotForm(st: StartState, callsign: string, message: string, main: boolean): string {
  return `
    <form id="start-form" class="vw-start-form" autocomplete="on">
      <label>${st.mode === 'login' ? 'Callsign' : 'Your callsign'}
        <input id="start-callsign" class="vw-input" type="text" name="username" maxlength="24" autocapitalize="off" autocomplete="username" spellcheck="false" value="${escapeHtml(callsign)}" />
      </label>
      ${
        st.mode === 'guest'
          ? ''
          : `${
              st.mode === 'recover'
                ? `<label>Recovery code
        <input id="start-code" class="vw-input" type="text" autocapitalize="characters" autocomplete="off" spellcheck="false" placeholder="XXXX-XXXX-XXXX-XXXX" value="${escapeHtml(st.code)}" required />
      </label>`
                : ''
            }<label>${st.mode === 'recover' ? 'New password' : 'Password'}
        <input id="start-password" class="vw-input" type="password" name="password" autocomplete="${st.mode === 'login' ? 'current-password' : 'new-password'}" />
      </label>`
      }
      ${
        st.mode === 'login' || st.mode === 'recover'
          ? ''
          : `<label class="vw-start-accept"><input id="start-accept" type="checkbox" required ${st.accepted ? 'checked' : ''} /><span>I am 13 or older and accept the rules</span></label>`
      }
      ${message}
      <div class="vw-start-choice">
        <button class="vw-btn vw-btn-big ${main ? 'vw-btn-primary' : 'vw-btn-ghost'}" type="submit">${BUTTON[st.mode]}</button>
        <p>${NOTE[st.mode]}</p>
      </div>
      ${st.mode === 'login' ? '<button id="start-forgot" class="vw-btn vw-btn-ghost" type="button" data-start-mode="recover">Forgot your password?</button>' : ''}
    </form>`;
}

/** The main menu: one clear way in, the offline game, and accounts behind a row. */
export function renderStartHtml(st: StartState, callsign: string, serverUrl: string, signedInAs: string | null, native: boolean): string {
  const update = st.updateUrl
    ? `<a class="vw-start-update" href="${escapeHtml(st.updateUrl)}" target="_blank" rel="noopener">A new version of the app is ready. Tap to download it.</a>`
    : '';
  const message = st.message ? `<p class="vw-start-msg" role="status">${escapeHtml(st.message)}</p>` : '';
  const again = st.soloUnreadable && !st.busy
    ? `<button id="start-solo-again" class="vw-btn vw-btn-danger" type="button">Start a new offline game</button>
      <p>A copy of the save that can't be opened stays on this device.</p>`
    : '';
  // The words stand below the button, as the test of the phone app looks for a button that says only this.
  const offline = `<div class="vw-start-choice">
      <button id="start-offline" class="vw-btn vw-btn-big vw-btn-ghost" type="button">Play offline</button>
      <p>Alone, in your own galaxy. Works without a connection, and is saved on this device.</p>
      ${again}
    </div>`;
  if (st.busy) {
    return `${update}<div class="vw-start-busy"><span class="vw-start-spinner" aria-hidden="true"></span>Loading…</div>${message}${offline}`;
  }
  // Nothing else online would work.
  if (st.outdated) {
    const button = native
      ? `<a class="vw-btn vw-btn-big vw-btn-primary" href="${APP_DOWNLOAD_URL}" target="_blank" rel="noopener">Update the game</a>`
      : '<button id="start-update" class="vw-btn vw-btn-big vw-btn-primary" type="button">Update the game</button>';
    return `${message}<div class="vw-start-choice">${button}<p>You keep your pilot, and everything you have.</p></div>${offline}`;
  }
  const row = (mode: StartMode, icon: string, title: string, sub: string) => rowHtml({ icon, title, sub, attrs: `data-start-mode="${mode}"` });
  const foot = `
    <p class="vw-start-link vw-start-foot">${LEGAL_LINKS}${native ? '' : ` · <a href="${APP_DOWNLOAD_URL}">Android app</a>`}</p>
    <details class="vw-start-server" data-fold="start-server">
      <summary>Server address</summary>
      <input id="start-server" class="vw-input" type="url" autocapitalize="off" spellcheck="false" value="${escapeHtml(serverUrl)}" aria-label="Server address" />
    </details>`;

  if (st.mode !== 'guest') {
    const other = st.mode === 'login'
      ? row('register', 'ui_people', 'Create an account', 'New here, or without a password so far')
      : row('login', 'ui_people', 'Sign in', 'You already have an account');
    return `
      ${update}
      ${pageHeadHtml(HEAD[st.mode], '', `data-start-mode="${st.mode === 'recover' ? 'login' : 'guest'}"`)}
      ${pilotForm(st, callsign, message, true)}
      ${other}
      ${offline}
      ${st.mode === 'login' ? '<a class="vw-start-link" href="./delete-account.html">Delete an account</a>' : ''}
      ${foot}`;
  }
  const account = row('login', 'ui_people', 'Sign in or create an account', 'Play the same pilot on every device');
  if (signedInAs) {
    return `
      ${update}
      <div class="vw-start-choice">
        <button id="start-continue" class="vw-btn vw-btn-big vw-btn-primary" type="button">Continue as ${escapeHtml(signedInAs)}</button>
        <p>With other players, in one shared galaxy.</p>
      </div>
      ${offline}
      <details class="vw-fold" data-fold="start-other" ${message ? 'open' : ''}><summary><span><strong>Play another pilot</strong></span></summary><div class="vw-fold-body">
        ${pilotForm(st, callsign, message, false)}
        ${account}
      </div></details>
      ${foot}`;
  }
  return `
    ${update}
    ${pilotForm(st, callsign, message, true)}
    ${offline}
    ${account}
    ${foot}`;
}
