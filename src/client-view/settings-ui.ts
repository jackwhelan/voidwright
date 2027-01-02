import type { TestTool } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import type { MpUiState } from './mp-ui';
import { renderAccountHtml } from './account-ui';
import { LEGAL_LINKS } from './native';
import { type PhoneAlerts, QUIET_FROM, QUIET_TO } from './phone-alerts';
import type { ConnectionState, SavedSession, TransportMode } from './transport';
import { calloutHtml, rowHtml } from './ui-kit';

/** What deleting an account does, in the same words in the game and on the web page. */
export const DELETION_FACTS = `
  <p class="vw-muted-note">This erases your login, pilot, ship, credits, goods, outposts, small colonies, AI ships, research, friends and chat messages from the server at once. Nobody can bring them back.</p>
  <p class="vw-muted-note">Your orders and contracts are cancelled. Stations you built, and colonies with more than 100 people, stay in the galaxy, with a new name. The Free Settlers, run by the game, look after them.</p>`;

const TEST_TOOLS: [string, [TestTool, string, string][]][] = [
  ['Ships and goods', [
    ['everything', 'Give me everything', '100 million credits, all research, every ship and part, the whole map, 1,000 of each good here, and a hauler record that lets you take 3 jobs'],
    ['goods', 'Fill the warehouse here', '1,000 of each good in the system you are in'],
    ['repair', 'Repair and refuel', 'Works anywhere'],
    ['wreck', 'Leave a Hive wreck here', 'With a part hidden in it, from a stronger ship each time you tap. Press Salvage, and stay until the ring is full. Undock first'],
    ['loseship', 'Destroy my ship', 'To see what you keep. You lose what you fly, so board a small ship first, and undock outside the Core'],
    ['cruiser', 'Fly the Rampart', 'The first cruiser, with heavy parts, where you are now. Tap Helm to steer it'],
    ['caravan', 'Fly the Caravan', 'The flying factory. Its workshop and hangar are on its Deck, on the Ship tab'],
    ['monolith', 'Fly the Monolith', 'The battleship, with three batteries and a small ship in its hangar'],
    ['haven', 'Fly the Haven', 'The carrier, with three small ships on its Deck that you can launch or refit'],
    ['leviathan', 'Fly the Leviathan', 'The flagship: five batteries, a refinery and two small ships. Turn early'],
  ]],
  ['Colonies and planets', [
    ['colony', 'Found or grow a colony', 'Founds one in this system. Each further tap moves your colonies here up a stage, with people and supplies'],
    ['empire', 'Found 4 Towns at once', 'In this system and the nearest ones, so that one governor can run them all. Each further tap adds four more'],
    ['project', 'Finish a grand project', 'Builds one in your City here, or finishes the one you began. Each further tap shows the next kind'],
    ['port', 'Build a Spaceport', 'In your Town or City here, at once. Each further tap raises its level. Then open the planet and tap Land'],
    ['monument', 'Raise a monument here', 'Free and at once. Each further tap shows the next kind: statues in your colony here, if you have one, and the others in space'],
    ['crew', 'Give me a crew', 'One of every role, equipment for a few trips, and supplies here. Then open a planet and tap flat ground'],
    ['oldhands', 'Make my crew old hands', 'Everybody has 20 trips, a friend, a wish and the skill to run an AI ship, and your captains are veterans. Without a crew, you get one. See Empire, Crew'],
    ['wish', 'Make a wish come true', 'The next one in your crew, without the journey. Each further tap does the next'],
    ['raid', 'Send drones to raid me', 'On a place of yours outside the Core, in one minute. Tap again to bring them at once. Without such a place, it founds a colony here first'],
    ['fortify', 'Make my colony here ready for a ward', 'A level 3 Storm Shield, and a spare ward of each kind. Put one in under Empire, the colony, All details'],
    ['stronghold', 'Find a Hive stronghold', 'Puts the nearest one on your map, then the next. The Rampart can take the near one alone, and a well-flown Monolith any of them'],
    ['hunter', 'Bring the Hive', 'A Hive carrier comes for you in 10 seconds. Fly a Monolith, a Haven or the Leviathan first'],
    ['named', 'Bring a Hive hunter', 'One with a name comes for you, and you know its weakness. Tap again after it runs, to finish it, and then for the next, harder one. Undock first'],
    ['trace', 'Find a trace of a hunter', 'As if you had searched a wreck in its region. Three traces show all about one. Your menu, Hive hunters, has the rest'],
    ['snare', 'Ambush me with a Snare', 'The Hive ship that stops you from jumping and docking, with a few drones. Undock first'],
  ]],
  ['Flying together', [
    ['wing', 'Fly with a test wing', 'Two pilots run by the game ask you to fly together. Undock, and say yes. Tap again to change who leads: they follow you, or fly on every 15 seconds'],
  ]],
  ['Travel', [
    ['jumps', 'Instant jumps on or off', 'Reach any system on your map at once, without fuel'],
    ['veins', 'Find very rare ore', 'Marks the nearest Voidglass, Chronite and Neutronium on your map, as a scan would'],
  ]],
  ['The sky', [
    ['comet', 'Bring a comet', 'At once, in safe or deep space by chance. What is going on now ends first. Your menu, In the sky, says where it is'],
    ['nova', 'Make a star swell', 'It bursts in 7 days. If you have a colony or outpost outside the Core, the star is close to it. What is going on now ends first'],
    ['skypart', 'Do my part', 'Opens the comet, or saves people and measures the star for you. Tap it where the event is'],
    ['skyskip', 'Skip ahead', 'The comet flies on to its next stop, or the star bursts one minute from now. Tap again to go on'],
    ['skyturn', 'Change a nebula or black hole back', 'One that a star left becomes a star again in a week. Tap again to see it happen'],
  ]],
  ['Time', [
    ['hour', 'Skip 1 hour', 'Colonies, AI ships, research and workshops work on'],
    ['shift', 'Skip 8 hours', 'The same, for longer'],
    ['story', 'Bring the next message', 'One of five people writes to you at once, without waiting for what you would have to do. Each further tap brings another'],
    ['word', 'Bring a word from a captain', 'One of your captains asks you something. Without an AI ship, you get one first. Each further tap brings another'],
    ['day', 'Be away for a day', 'New haul jobs at stations. A colony that left you has a new job, and trusts you for more supplies'],
    ['away', 'Be away for 30 days', 'Your colonies are left alone, so you can see them wear down'],
  ]],
];

export const TOOL_ICONS: Partial<Record<TestTool, string>> = {
  everything: 'ui_check', goods: 'ui_hold', repair: 'ui_repair', cruiser: 'ui_ship', caravan: 'ui_workshop', monolith: 'ui_shield', haven: 'ui_shipyard', leviathan: 'ui_ship', hunter: 'ui_shield', named: 'ui_hunter', trace: 'ui_hunter', colony: 'ui_colony', project: 'ui_station', port: 'ui_ship',
  monument: 'ui_monument', crew: 'ui_crew', raid: 'ui_shield', fortify: 'ui_shield', wreck: 'ui_hold', loseship: 'ui_ship', stronghold: 'ui_scan', jumps: 'ui_fuel', wing: 'ui_crew', veins: 'ui_scan', story: 'ui_people', word: 'ui_fleet', oldhands: 'ui_crew', wish: 'ui_check', comet: 'ui_comet', nova: 'ui_comet', skyskip: 'ui_speed', skyturn: 'ui_comet', skypart: 'ui_check',
};

const foldHtml = (id: string, title: string, sub: string, body: string) =>
  `<details id="${id}" class="vw-fold" data-fold="${id}"><summary><span><strong>${title}</strong>${sub ? `<small>${sub}</small>` : ''}</span></summary><div class="vw-fold-body">${body}</div></details>`;

const noteHtml = (text: string) => (text ? `<p class="vw-form-note" role="status">${escapeHtml(text)}</p>` : '');

/** Something that is on or off. */
export const switchHtml = (id: string, title: string, sub: string, on: boolean): string =>
  `<label class="vw-switch"><span><strong>${title}</strong>${sub ? `<small>${sub}</small>` : ''}</span><input id="${id}" type="checkbox" role="switch" ${on ? 'checked' : ''}></label>`;

function renameHtml(st: MpUiState): string {
  return `
    <form id="rename-form" class="vw-callout is-warn" data-testid="rename-pilot">
      <strong>Choose a new callsign</strong>
      <p>Your old one broke the rules, so you have a plain one for now. You can choose once.</p>
      <input id="mp-new-callsign" class="vw-input" type="text" maxlength="24" autocapitalize="off" spellcheck="false" placeholder="2 to 24 letters or digits" aria-label="New callsign">
      ${noteHtml(st.renameMsg)}
      <div class="vw-callout-actions"><button id="btn-mp-rename" type="submit" class="vw-btn vw-btn-primary">Use this callsign</button></div>
    </form>`;
}

function keepPilotHtml(session: SavedSession): string {
  return `
    <form id="keep-form" class="vw-callout" data-testid="keep-pilot">
      <strong>Keep ${escapeHtml(session.callsign)}</strong>
      <p>This pilot only exists on this device. Set a password to play it anywhere, and to chat, name things and send credits.</p>
      <input id="mp-keep-password" class="vw-input" type="password" autocomplete="new-password" placeholder="Password, 8 characters or more" aria-label="New password">
      <div class="vw-callout-actions"><button id="btn-mp-keep" type="submit" class="vw-btn vw-btn-primary">Create account</button></div>
    </form>`;
}

/** Another server than the one the game comes with, for who runs their own. */
function serverHtml(st: MpUiState, online: boolean): string {
  const modes: [MpUiState['authMode'], string][] = [['guest', 'As a guest, without a password'], ['login', 'Sign in to my account'], ['register', 'Create an account']];
  return foldHtml('server-box', 'Use another server', 'Only if someone gave you an address', `
      <form id="server-form" class="vw-stack">
        <label>Server address <input id="mp-server-url" class="vw-input" type="text" inputmode="url" autocapitalize="off" spellcheck="false" value="${escapeHtml(st.serverUrl)}"></label>
        <label>Callsign <input id="mp-callsign" class="vw-input" type="text" maxlength="24" autocapitalize="off" spellcheck="false" value="${escapeHtml(st.callsign)}"></label>
        <label>How to join <select id="mp-auth-mode" class="vw-input">${modes.map(([id, label]) => `<option value="${id}" ${st.authMode === id ? 'selected' : ''}>${label}</option>`).join('')}</select></label>
        ${st.authMode === 'guest' ? '' : `<label>Password <input id="mp-password" class="vw-input" type="password" placeholder="${st.authMode === 'register' ? '8 characters or more' : 'Your password'}"></label>`}
        <button id="btn-mp-connect" type="submit" class="vw-btn vw-btn-ghost">${online ? 'Connect again' : 'Connect'}</button>
      </form>`);
}

const oclock = (hour: number) => `${String(hour).padStart(2, '0')}:00`;

/** What the phone tells the player while the game is closed. */
function alertsHtml(a: PhoneAlerts, online: boolean): string {
  const c = a.choice;
  const pushed = online && a.pushed;
  return `<h3 class="vw-sub-head">Phone notifications</h3>
      <p class="vw-muted-note">They come while the game is closed.${pushed ? ' The server sends those of your online game, through Google.' : ''}</p>
      ${a.blocked && a.any() ? '<p class="vw-form-note" role="status">Your phone blocks them. Open its settings, then Apps, Voidwright and Notifications, and allow them.</p>' : ''}
      ${switchHtml('alert-colony', 'Colonies in trouble', 'Before one falls apart, and before you lose it', c.colony)}
      ${switchHtml('alert-raid', 'Drone raids', 'About 2 hours before, if your defences are too weak', c.raid)}
      ${switchHtml('alert-done', 'Finished work', 'Research, workshops, big ships, and online also your offers and contracts', c.done)}
      ${a.any() ? switchHtml('alert-quiet', 'Quiet at night', `Nothing from ${oclock(QUIET_FROM)} to ${oclock(QUIET_TO)}`, c.quiet) : ''}
      ${pushed ? rowHtml({ icon: 'ui_next', title: 'Send me one now', sub: 'To see that the server reaches this phone', attrs: 'data-try-push' }) : ''}`;
}

function testToolsHtml(native: boolean): string {
  const groups = TEST_TOOLS.map(([title, tools], i) =>
    foldHtml(`tools-${i}`, title, '', `<div class="vw-rows">${tools.map(([tool, label, note]) => rowHtml({ icon: TOOL_ICONS[tool] ?? 'ui_next', title: label, sub: note, attrs: `data-test-tool="${tool}"` })).join('')}</div>`)).join('');
  return foldHtml('test-tools', 'Test tools', 'Try things without playing for hours first', `
      <p class="vw-muted-note">They change this offline game for good. Only “Erase the offline game” below starts over.</p>
      <p id="test-tool-result" role="status"></p>
      ${groups}
      ${native ? rowHtml({ icon: 'ui_next', title: 'Show my notifications', sub: 'Tap this, then leave the app. Everything this game would tell you over the next months comes within a few minutes', attrs: 'data-try-alerts' }) : ''}`);
}

function deleteHtml(st: MpUiState, session: SavedSession): string {
  const name = escapeHtml(session.callsign);
  if (!st.deleteOpen) {
    return `<div data-testid="delete-account">${rowHtml({ icon: 'ui_close', title: 'Delete account', sub: `Erase ${name} and everything they have on the server`, attrs: 'id="btn-mp-delete"' })}</div>`;
  }
  return `
    <form id="delete-pilot-form" class="vw-callout is-bad" data-testid="delete-account">
      <strong>Delete ${name}?</strong>
      ${DELETION_FACTS}
      ${session.guest ? '' : '<input id="mp-delete-password" class="vw-input" type="password" autocomplete="current-password" placeholder="Your password" aria-label="Your password">'}
      ${noteHtml(st.deleteMsg)}
      <div class="vw-callout-actions">
        <button id="btn-mp-delete-confirm" type="submit" class="vw-btn vw-btn-danger">Delete for good</button>
        <button id="btn-mp-delete-cancel" type="button" class="vw-btn vw-btn-ghost">Keep account</button>
      </div>
    </form>`;
}

const resetHtml = (armed: boolean) =>
  armed
    ? calloutHtml('Erase your offline game?', 'Your ship, credits, colonies and map are gone for good, and a new game begins.', `
        <button id="btn-desktop-reset-save" type="button" class="vw-btn vw-btn-danger">Erase for good</button>
        <button id="btn-reset-cancel" type="button" class="vw-btn vw-btn-ghost">Keep my game</button>`, 'bad')
    : rowHtml({ icon: 'ui_close', title: 'Erase the offline game', sub: 'Start over from nothing', attrs: 'id="btn-desktop-reset-save"' });

export interface SettingsView {
  mode: TransportMode;
  connState: ConnectionState;
  rttMs: number | null;
  onlineCount: number;
  muted: boolean;
  /** The part about music, from music.ts. */
  music: string;
  /** People from the game may write to the player. */
  people: boolean;
  /** The browser offers to install the game. */
  canInstall: boolean;
  native: boolean;
  session: SavedSession | null;
  mustRename: boolean;
  updateUrl: string | null;
  /** The part about pictures, from graphics-settings.ts. */
  graphics: string;
  /** Only in the phone app. */
  alerts?: PhoneAlerts;
}

/** What people look for first comes first, and what erases things comes last. */
export function renderSettingsHtml(v: SettingsView, st: MpUiState): string {
  const online = v.mode === 'multiplayer';
  const how = !online
    ? 'You play offline. Your game is saved on this device.'
    : v.connState === 'connected'
      ? `You are online${v.session ? ` as ${escapeHtml(v.session.callsign)}` : ''}. ${v.onlineCount <= 1 ? 'Nobody else is online now.' : `${v.onlineCount - 1} ${v.onlineCount === 2 ? 'other is' : 'others are'} online too.`}${v.rttMs === null ? '' : ` The server answers in ${v.rttMs} ms.`}`
      : v.connState === 'connecting' ? 'Connecting…' : 'The connection was lost. Trying again…';
  return `
    ${v.mustRename ? renameHtml(st) : ''}
    ${v.updateUrl ? `<a class="vw-start-update" href="${escapeHtml(v.updateUrl)}" target="_blank" rel="noopener">A new version of the app is ready. Tap to download it.</a>` : ''}
    <div class="vw-settings">
      ${switchHtml('btn-toggle-audio', 'Sound', '', !v.muted)}
      ${v.music}
      ${switchHtml('people-write', 'Messages from people', 'Five people in the game, your crew and your captains write to you now and then', v.people)}
      ${v.graphics}
      ${v.alerts ? alertsHtml(v.alerts, online) : ''}
      <h3 class="vw-sub-head">${online ? 'Online' : 'Offline'}</h3>
      <p class="vw-muted-note">${how}</p>
      ${noteHtml(st.statusMsg)}
      ${online && v.session?.guest ? keepPilotHtml(v.session) : ''}
      <div class="vw-rows">
        ${rowHtml({ icon: 'ui_people', title: 'Main menu', sub: online ? 'Leave this game, or change pilot' : 'Play online, sign in or make an account', attrs: 'id="btn-main-menu"' })}
        ${online ? rowHtml({ icon: 'ui_ship', title: 'Play offline', sub: 'Your own galaxy, saved on this device', attrs: 'id="btn-mp-solo"' }) : ''}
        ${v.session ? rowHtml({ icon: 'ui_undock', title: 'Sign out', sub: v.session.guest ? `${escapeHtml(v.session.callsign)} has no password yet, so only this device can get back in` : escapeHtml(v.session.callsign), attrs: 'id="btn-mp-signout"' }) : ''}
        ${v.canInstall ? rowHtml({ icon: 'ui_down', title: 'Install the game', sub: 'Opens like an app, and works without a connection', attrs: 'id="btn-install-pwa"' }) : ''}
      </div>
      ${!v.canInstall && !v.native ? '<p class="vw-muted-note">On an iPhone, tap Share and then “Add to Home Screen” to play full screen.</p>' : ''}
      ${serverHtml(st, online)}
      ${online ? '' : testToolsHtml(Boolean(v.alerts))}
      ${v.session ? renderAccountHtml(st.account, v.session) : ''}
      <p class="vw-legal">${LEGAL_LINKS}</p>
      ${!online || v.session ? `<div class="vw-danger-zone"><h3 class="vw-sub-head">Erase</h3>${online ? '' : resetHtml(st.resetArmed)}${v.session ? deleteHtml(st, v.session) : ''}</div>` : ''}
    </div>`;
}
