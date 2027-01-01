// Plays in the app on a running emulator until it has something to tell, leaves it, and checks that Android
// shows the notifications and that a tap on one leads to the Empire screen. smoke-test.sh runs it.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';
import { setTimeout as sleep } from 'node:timers/promises';

const APP = 'com.voidwright.app';
const out = process.argv[2] ?? 'smoke';
const adb = (...args) => execFileSync('adb', args, { encoding: 'utf8', maxBuffer: 64e6 });
const shell = (...args) => adb('shell', ...args).trim();

async function until(what, check, sec = 60) {
  for (const end = Date.now() + sec * 1000; Date.now() < end; await sleep(1000)) {
    const got = await check();
    if (got) return got;
  }
  throw new Error(`Never happened: ${what}`);
}

/** Runs JavaScript in the app's page. */
async function connect() {
  adb('forward', 'tcp:9333', `localabstract:webview_devtools_remote_${shell('pidof', '-s', APP)}`);
  const pages = await (await fetch('http://127.0.0.1:9333/json')).json();
  const ws = new WebSocket(pages.find((p) => p.type === 'page').webSocketDebuggerUrl);
  await new Promise((resolve, reject) => Object.assign(ws, { onopen: resolve, onerror: reject }));
  const waiting = new Map();
  ws.onmessage = ({ data }) => {
    const msg = JSON.parse(data);
    waiting.get(msg.id)?.(msg);
  };
  let id = 0;
  return {
    async run(expression) {
      const n = ++id;
      const answer = new Promise((resolve) => waiting.set(n, resolve));
      ws.send(JSON.stringify({ id: n, method: 'Runtime.evaluate', params: { expression, returnByValue: true } }));
      const { result } = await answer;
      assert(!result.exceptionDetails, JSON.stringify(result.exceptionDetails));
      return result.result.value;
    },
    close: () => ws.close(),
  };
}

const click = (selector) => `document.querySelector(${JSON.stringify(selector)}).click()`;
const shown = () => [...shell('dumpsys', 'notification', '--noredact').matchAll(/android\.title=String \((.*?)\)\s*$/gm)].map((m) => m[1]);
const OURS = /needs you|falling apart|about to lose|Last day|broken away|lies in ruins/;

shell('am', 'start', '-W', '-n', `${APP}/.MainActivity`);
const page = await connect();
await until('the app is open again', () => page.run(`document.visibilityState === 'visible'`));
await page.run(click('#btn-mode-pill'));
const said = () => page.run(`document.getElementById('test-tool-result')?.textContent ?? ''`);
await page.run(click('[data-test-tool="colony"]'));
await until('a colony is founded', async () => /founded/.test(await said()));
await page.run(click('[data-try-alerts]'));
await until('the app is ready to show notifications', async () => /leave the app/.test(await said()));
shell('input', 'keyevent', 'KEYCODE_HOME');
const title = await until('a notification', () => shown().find((t) => OURS.test(t)), 120);
console.log(`Android shows: ${title}`);
shell('cmd', 'statusbar', 'expand-notifications');
await sleep(2000);
writeFileSync(`${out}/notification.png`, execFileSync('adb', ['exec-out', 'screencap', '-p'], { maxBuffer: 64e6 }));

const bounds = await until('the notification is in the list', () => {
  shell('uiautomator', 'dump', '/sdcard/ui.xml');
  const ui = shell('cat', '/sdcard/ui.xml');
  for (const [node, text] of ui.matchAll(/<node[^>]*? text="([^"]*)"[^>]*>/g)) if (OURS.test(text)) return /bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"/.exec(node).slice(1).map(Number);
  return null;
});
shell('input', 'tap', String((bounds[0] + bounds[2]) >> 1), String((bounds[1] + bounds[3]) >> 1));
await until('a tap opens Empire', () => page.run(`document.visibilityState === 'visible' && !document.getElementById('empire-modal').classList.contains('hidden')`), 30);
await until('the others are gone once the game is open', () => !shown().some((t) => OURS.test(t)), 30);
await page.run(click('#empire-modal [data-alerts="no"]')); // the question is there, and can be answered
await until('the question is gone', () => page.run(`!document.querySelector('#empire-modal [data-alerts]')`), 10);

// With a Firebase project, the app can get an address for messages from the server. Google may not answer a test
// machine, so only an app that ends over it counts as broken.
const firebase = `Capacitor.Plugins.PushNotifications`;
await page.run(`${firebase}.addListener('registration', () => { window.pushResult = 'an address'; });
  ${firebase}.addListener('registrationError', (e) => { window.pushResult = 'an error: ' + e.error; });
  ${firebase}.register(); 0`);
const answer = await until('an answer from Firebase', () => page.run('window.pushResult'), 45).catch(() => 'no answer');
assert(shell('pidof', '-s', APP), 'the app ended when it registered with Firebase');
await page.run(`${firebase}.unregister(); 0`);
console.log(`Firebase gave ${answer}`);
page.close();
console.log('Notifications work, and a tap opens the game');
