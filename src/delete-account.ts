import './styles.css';
import { escapeHtml } from './client-view/empire-ui';
import { DELETION_FACTS } from './client-view/settings-ui';
import { DEFAULT_SERVER_URL, LEGAL_LINKS } from './client-view/native';
import { deleteAccount, loadSession } from './client-view/transport';

// The page for deleting an account without the game, which the app stores ask for.
// Like the game, it takes another server from ?server=.

const session = loadSession();
const serverUrl = new URLSearchParams(window.location.search).get('server') || session?.url || DEFAULT_SERVER_URL;
const here = session?.url === serverUrl ? session : null;
const body = document.getElementById('start-body')!;
const back = `<a class="vw-start-link" href="./">Back to the game</a><p class="vw-start-link">${LEGAL_LINKS}</p>`;

body.innerHTML = `
  <h2 class="vw-modal-title">Delete your account</h2>
  <div>${DELETION_FACTS}</div>
  <form id="delete-form" class="vw-start-form">
    <label>Callsign
      <input id="delete-callsign" class="vw-input" type="text" name="username" maxlength="24" required autocapitalize="off" autocomplete="username" spellcheck="false" value="${escapeHtml(here?.callsign ?? '')}" />
    </label>
    <label>Password
      <input id="delete-password" class="vw-input" type="password" name="password" autocomplete="current-password" />
    </label>
    <p class="vw-muted-note">A guest has no password. Leave it empty, on the device and in the browser you play the guest on.</p>
    <p id="delete-message" class="vw-start-msg" role="status"></p>
    <button class="vw-btn vw-btn-danger" type="submit">Delete for good</button>
    <p class="vw-muted-note">Server: ${escapeHtml(serverUrl)}</p>
  </form>
  ${back}`;

const form = document.getElementById('delete-form') as HTMLFormElement;
const button = form.querySelector('button')!;
const message = document.getElementById('delete-message')!;
let sure = '';

form.addEventListener('submit', async (e) => {
  e.preventDefault();
  const callsign = (document.getElementById('delete-callsign') as HTMLInputElement).value.trim();
  const password = (document.getElementById('delete-password') as HTMLInputElement).value;
  // Ask once more, and again if the callsign has changed since.
  if (sure !== callsign) {
    sure = callsign;
    message.textContent = `This erases ${callsign} for good. Press again to go on.`;
    button.textContent = `Yes, delete ${callsign}`;
    return;
  }
  button.disabled = true;
  message.textContent = 'Deleting…';
  try {
    await deleteAccount(serverUrl, callsign, password);
    body.innerHTML = `<p role="status">${escapeHtml(callsign)} was deleted, with everything they had on the server.</p>${back}`;
  } catch (err) {
    message.textContent = err instanceof Error ? err.message : String(err);
    button.disabled = false;
  }
});
