import { escapeHtml } from './empire-ui';
import { accountRequest, exportAddress, type SavedSession } from './transport';

/** What the account card in settings is doing. */
export interface AccountUiState {
  form: 'password' | 'code' | null;
  message: string;
  /** A new recovery code, until the player has saved it. The server cannot show it again. */
  recoveryCode: string | null;
}

export const newAccountUiState = (): AccountUiState => ({ form: null, message: '', recoveryCode: null });

/** Fills the settings window by itself, so that nobody overlooks it. */
export function renderRecoveryCodeHtml(code: string, callsign: string, message: string): string {
  return `
    <div class="vw-card" data-testid="recovery-code">
      <div class="vw-card-title">Save your recovery code</div>
      <p class="vw-recovery-code" aria-label="Your recovery code">${escapeHtml(code)}</p>
      <p class="vw-muted-note">If you forget the password of ${escapeHtml(callsign)}, this code lets you choose another one. Write it down, or take a screenshot. Nobody can look it up for you.</p>
      ${message ? `<p class="vw-muted-note" role="status">${escapeHtml(message)}</p>` : ''}
      <div class="vw-btn-row" style="margin-top:8px;">
        <button id="btn-code-copy" type="button" class="vw-btn vw-btn-ghost">Copy</button>
        <button id="btn-code-saved" type="button" class="vw-btn vw-btn-accent">I saved it</button>
      </div>
    </div>`;
}

const field = (id: string, label: string, autocomplete: string) =>
  `<input id="${id}" class="vw-input" type="password" autocomplete="${autocomplete}" placeholder="${label}" aria-label="${label}" required />`;

export function renderAccountHtml(st: AccountUiState, session: SavedSession): string {
  const message = st.message ? `<p class="vw-mono-dim text-amber" role="status" style="margin:6px 0;">${escapeHtml(st.message)}</p>` : '';
  if (st.form && !session.guest) {
    const password = st.form === 'password';
    return `
    <form id="account-form" class="vw-card" data-testid="account">
      <div class="vw-card-title">${password ? 'Change password' : 'New recovery code'}</div>
      <p class="vw-muted-note">${password ? 'Signs out your other devices. You also get a new recovery code.' : 'Your old code stops working.'}</p>
      <div class="vw-form-grid" style="margin-top:8px;">
        ${field('account-password', 'Your password now', 'current-password')}
        ${password ? field('account-new-password', 'New password (8+ characters)', 'new-password') : ''}
      </div>
      ${message}
      <div class="vw-btn-row" style="margin-top:8px;">
        <button id="btn-account-send" type="submit" class="vw-btn vw-btn-xs vw-btn-accent">${password ? 'Change password' : 'Make a new code'}</button>
        <button id="btn-account-cancel" type="button" class="vw-btn vw-btn-xs vw-btn-ghost">Cancel</button>
      </div>
    </form>`;
  }
  return `
    <div class="vw-card" data-testid="account">
      <div class="vw-card-title">Your account</div>
      <div class="vw-btn-row">
        ${
          session.guest
            ? ''
            : `<button id="btn-account-password" type="button" class="vw-btn vw-btn-xs vw-btn-ghost">Change password</button>
        <button id="btn-account-code" type="button" class="vw-btn vw-btn-xs vw-btn-ghost">New recovery code</button>`
        }
        <button id="btn-account-export" type="button" class="vw-btn vw-btn-xs vw-btn-ghost">Download my data</button>
      </div>
      ${message}
    </div>`;
}

export interface AccountHooks {
  redraw(): void;
  /** The player has saved the recovery code. */
  done(): void;
  /** The password changed, which ended the sign-in from before. */
  signedIn(session: SavedSession): void;
  /** The server may end the present sign-in while this is on. */
  changing(on: boolean): void;
  /** Whether the player may not reconnect right now, such as in a fight. */
  blocked(): boolean;
}

export function bindAccountEvents(body: HTMLElement, st: AccountUiState, session: SavedSession | null, hooks: AccountHooks): void {
  const say = (message: string) => {
    st.message = message;
    hooks.redraw();
  };
  const show = (form: AccountUiState['form']) => {
    st.form = form;
    say('');
  };
  const button = (id: string) => body.querySelector<HTMLButtonElement>(`#${id}`);
  const fail = (err: unknown) => say(err instanceof Error ? err.message : String(err));

  button('btn-code-copy')?.addEventListener('click', () => {
    const copied = navigator.clipboard?.writeText(st.recoveryCode ?? '') ?? Promise.reject(new Error('no clipboard'));
    copied.then(() => say('Copied. Paste it somewhere safe.'), () => say("This device can't copy it. Write it down instead."));
  });
  button('btn-code-saved')?.addEventListener('click', () => hooks.done());
  button('btn-account-password')?.addEventListener('click', () => show('password'));
  button('btn-account-code')?.addEventListener('click', () => show('code'));
  button('btn-account-cancel')?.addEventListener('click', () => show(null));
  if (!session) return;

  button('btn-account-export')?.addEventListener('click', async (e) => {
    (e.currentTarget as HTMLButtonElement).disabled = true;
    try {
      const link = document.createElement('a');
      link.href = await exportAddress(session);
      link.click(); // the phone app hands this to the browser
      say('Your download has started. The link works for 5 minutes.');
    } catch (err) {
      fail(err);
    }
  });
  body.querySelector('#account-form')?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const value = (id: string) => body.querySelector<HTMLInputElement>(`#${id}`)?.value ?? '';
    const changing = st.form === 'password';
    if (changing && hooks.blocked()) return;
    const login = { callsign: session.callsign, password: value('account-password') };
    button('btn-account-send')!.disabled = true;
    hooks.changing(changing);
    try {
      const got = changing
        ? await accountRequest(session.url, 'password', { ...login, newPassword: value('account-new-password') })
        : await accountRequest(session.url, 'recovery-code', login);
      st.form = null;
      st.message = '';
      st.recoveryCode = got.recoveryCode ?? null;
      if (got.token) hooks.signedIn({ ...session, callsign: got.callsign ?? session.callsign, token: got.token });
      else hooks.redraw();
    } catch (err) {
      fail(err);
    } finally {
      hooks.changing(false);
    }
  });
}
