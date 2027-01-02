// Plays the built game in a real browser on a server of its own, in an empty world that is deleted afterwards:
// touch, docking, sheets, coming back, switching to solo and losing the connection, then the mouse.
// Run `npm run build` first, then `npm run test:browser`. It needs Go to build the server.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { once } from 'node:events';
import { mkdtempSync, rmSync } from 'node:fs';
import { connect, createServer } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { openBrowser, PHONE, root, serveGame, visit } from './browser-harness.mjs';

const dir = mkdtempSync(path.join(tmpdir(), 'voidwright-browser-'));
const bin = path.join(dir, 'server');
execFileSync('go', ['build', '-o', bin, './cmd/voidwright-server'], { cwd: path.join(root, 'server'), stdio: 'inherit' });

const freePort = async () => {
  const probe = createServer().listen(0, '127.0.0.1');
  await once(probe, 'listening');
  const { port } = probe.address();
  await new Promise((resolve) => probe.close(resolve));
  return port;
};
const port = await freePort();
const shard = spawn(bin, {
  cwd: dir,
  env: { PATH: process.env.PATH, PORT: String(port), DB_PATH: path.join(dir, 'world.db'), AUTH_SECRET: randomBytes(32).toString('hex') },
  stdio: ['ignore', 'pipe', 'pipe'],
});
let log = '';
for (const out of [shard.stdout, shard.stderr]) out.on('data', (d) => (log += d));

// The game reaches the server through this, so that the connection can be cut.
const lines = new Set();
let cut = false;
const link = createServer((from) => {
  if (cut) return void from.destroy();
  const to = connect(port, '127.0.0.1');
  for (const [a, b] of [[from, to], [to, from]]) {
    lines.add(a);
    a.on('error', () => {});
    a.on('close', () => (lines.delete(a), b.destroy()));
    a.pipe(b);
  }
}).listen(0, '127.0.0.1');
await once(link, 'listening');

const web = await serveGame();
const home = `http://127.0.0.1:${web.address().port}/?server=ws://127.0.0.1:${link.address().port}/ws`;
const browser = await openBrowser();

/** Starts a new pilot, and returns `sent(type)`: the next command of that type to reach the connection. */
async function join(page, callsign) {
  const commands = [];
  let heard = () => {};
  page.on('websocket', (ws) =>
    ws.on('framesent', ({ payload }) => {
      const message = JSON.parse(String(payload));
      if (message.type !== 'cmd') return;
      commands.push(message.payload.command);
      heard();
    }),
  );
  await page.goto(home);
  await page.fill('#start-callsign', callsign);
  await page.check('#start-accept');
  await page.locator('#start-form [type=submit]').click();
  await page.locator('#btn-mode-pill.mode-live').waitFor({ state: 'attached' });
  return async function sent(type) {
    const deadline = Date.now() + 10_000;
    for (;;) {
      const at = commands.findIndex((c) => c.type === type);
      if (at >= 0) return commands.splice(0, at + 1).at(-1);
      assert(Date.now() < deadline, `no ${type} was sent, only: ${JSON.stringify(commands)}`);
      await new Promise((resolve) => {
        heard = resolve;
        setTimeout(resolve, 200);
      });
    }
  };
}

const middle = (page) =>
  page.evaluate(() => {
    const r = document.querySelector('canvas').getBoundingClientRect();
    return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
  });
const live = (page) => page.locator('#btn-mode-pill.mode-live').waitFor({ state: 'attached' });
// A new pilot starts at Cradle, with the exchange up and to the left of the ship.
const exchange = async (page) => {
  const at = await middle(page);
  return { x: at.x - 106, y: at.y - 41 };
};

try {
  for (let i = 0; ; i++) {
    if (await fetch(`http://127.0.0.1:${port}/healthz`).then((r) => r.ok, () => false)) break;
    assert(i < 100 && shard.exitCode === null, `the server did not start:\n${log}`);
    await new Promise((resolve) => setTimeout(resolve, 200));
  }

  await visit(browser, 'phone', PHONE, async (page) => {
    const sent = await join(page, 'Touch');
    const cdp = await page.context().newCDPSession(page);
    const touch = (type, points) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: points });
    /** Moves fingers from one set of points to another. */
    const gesture = async (from, to) => {
      await touch('touchStart', from);
      for (let i = 1; i <= 8; i++) await touch('touchMove', from.map((p, n) => ({ x: p.x + ((to[n].x - p.x) * i) / 8, y: p.y + ((to[n].y - p.y) * i) / 8 })));
      await touch('touchEnd', []);
    };
    const station = page.locator('#station-modal');
    const at = await middle(page);

    const ex = await exchange(page);
    await page.touchscreen.tap(ex.x, ex.y);
    assert.equal((await sent('SELECT_TARGET')).targetId, 'station-cradle-exchange');
    await page.getByRole('button', { name: /^dock/i }).tap();
    await station.waitFor();
    console.log('✓ a tap selects the station, and its button docks');

    await page.locator('#btn-close-station').tap();
    await station.waitFor({ state: 'hidden' });
    const sheet = page.locator('#mobile-sheet');
    for (const nav of ['#nav-ship', '#nav-contacts']) {
      await page.locator(nav).tap();
      await sheet.waitFor();
      if (nav === '#nav-ship') await page.locator('#btn-close-sheet').tap();
      else await page.touchscreen.tap(at.x, 60); // beside the sheet
      await sheet.waitFor({ state: 'hidden' });
    }
    console.log('✓ a sheet opens, and closes with its button or a tap beside it');

    await page.reload();
    await live(page);
    await station.waitFor();
    console.log('✓ a reload comes straight back to the same pilot, still docked');

    await page.locator('#btn-close-station').tap();
    await page.locator('#btn-menu').tap();
    await page.locator('[data-menu="settings"]').tap();
    const solo = page.waitForEvent('console', (m) => m.text().includes('Offline game started'));
    await page.locator('#btn-mp-solo').tap();
    await solo;
    await page.locator('#btn-mode-pill.mode-solo').waitFor({ state: 'attached' });
    await page.reload();
    await live(page);
    await station.waitFor();
    console.log('✓ playing offline in between changes nothing online');

    cut = true;
    for (const line of lines) line.destroy();
    await page.locator('#btn-mode-pill.mode-warn').waitFor({ state: 'attached' });
    cut = false;
    await live(page);
    await page.locator('#btn-undock').tap();
    await sent('UNDOCK');
    await station.waitFor({ state: 'hidden' });
    console.log('✓ a lost connection comes back by itself, and the game goes on');

    /** How far apart two places a hundred pixels from each other are, from where taps send the ship. */
    const hundredPixels = async () => {
      rows: for (const y of [150, 110, -110, -150, 70]) {
        const to = [];
        for (const x of [-50, 50]) {
          await page.touchscreen.tap(at.x + x, at.y + y);
          if ((await sent('SELECT_TARGET')).targetId) {
            await page.locator('#tap-dismiss').tap(); // something was there, and its buttons would be in the way
            assert(!(await sent('SELECT_TARGET')).targetId);
            await page.locator('#tap-action-bar').waitFor({ state: 'hidden' });
            continue rows;
          }
          to.push(await sent('MOVE_TO'));
        }
        return to[1].x - to[0].x;
      }
      assert.fail('no empty space to tap');
    };
    const before = await hundredPixels();
    await gesture([{ x: at.x - 40, y: at.y }, { x: at.x + 40, y: at.y }], [{ x: at.x - 80, y: at.y }, { x: at.x + 80, y: at.y }]);
    const after = await hundredPixels();
    assert(before / after > 1.5 && before / after < 2.6, `a pinch to twice the size changed 100 pixels from ${before} to ${after}`);
    console.log('✓ a pinch brings the system closer');

    // On a phone the map opens with Cradle a little above the middle, at 5.6 pixels a light year.
    await page.locator('#nav-map').tap();
    const meridian = { x: 14, y: -47 }; // from the middle
    const name = page.getByText(/^Meridian Edge/).filter({ visible: true }).first();
    const choose = async (x, y, found) => {
      await page.waitForTimeout(400); // two quick taps would start a jump
      await page.touchscreen.tap(at.x + x, at.y + y);
      await name.waitFor({ state: found ? 'visible' : 'hidden' });
    };
    await choose(meridian.x, meridian.y, true);
    await choose(-120, -250, false);
    await gesture([at], [{ x: at.x - 70, y: at.y + 90 }]);
    await choose(meridian.x, meridian.y, false);
    await choose(meridian.x - 70, meridian.y + 90, true);
    await choose(-120, -250, false);
    await gesture([at], [{ x: at.x + 70, y: at.y - 90 }]);
    await gesture([{ x: at.x - 50, y: at.y }, { x: at.x + 50, y: at.y }], [{ x: at.x - 100, y: at.y }, { x: at.x + 100, y: at.y }]);
    await choose(meridian.x * 2, meridian.y * 2, true);
    console.log('✓ the map follows a finger and a pinch');
  });

  await visit(browser, 'wing', PHONE, async (page) => {
    await join(page, 'Mara');
    await visit(browser, 'wing-2', PHONE, async (other) => {
      const sent = await join(other, 'Jonas');
      await page.locator('#btn-menu').tap();
      await page.locator('[data-menu="chat"]').tap();
      await page.locator('[data-comms-tab="wing"]').tap();
      await page.locator('#comms-body .vw-line', { hasText: 'Jonas' }).locator('[data-wing-ask]').tap();
      await other.locator('#wing-ask [data-yes]').tap();
      await other.locator('#wing-strip', { hasText: 'Mara' }).locator('[data-wing-follow]').tap();
      assert.equal((await sent('FOLLOW_WING')).on, true);
      await page.locator('[data-wing-member]', { hasText: 'Follows' }).waitFor();
      await other.locator('#wing-strip [data-wing-calls]').tap();
      await other.locator('#wing-strip [data-wing-call="help"]').tap();
      await page.locator('#mobile-toast', { hasText: 'Jonas: Help me!' }).waitFor();
      await page.locator('[data-wing-leave]').tap(); // asks first
      await page.locator('[data-wing-leave]').tap();
      await other.locator('#wing-strip').waitFor({ state: 'hidden' });
    });
    console.log('✓ two pilots fly in a wing, one follows and calls, and it ends when one leaves');
  });

  await visit(browser, 'mining', PHONE, async (page) => {
    const sent = await join(page, 'Miner');
    const cdp = await page.context().newCDPSession(page);
    const touch = (type, points) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: points });
    await page.locator('#nav-contacts').tap();
    await page.locator('#mobile-sheet-body').getByText('Silicate Crystal', { exact: true }).first().tap();
    await page.locator('#mobile-sheet').waitFor({ state: 'hidden' });
    await page.waitForTimeout(300); // the list slides away
    await page.locator('#tap-crack').tap();
    assert.equal((await sent('MINE')).way, 'crack');
    await page.locator('#dig-tip').getByText(/^Hold a finger/).waitFor();
    await page.waitForTimeout(1500); // the view goes close
    const view = await page.locator('#dig-layer').boundingBox();
    const rock = { x: view.x + view.width / 2, y: view.y + 118 + view.width * 0.38 };
    await touch('touchStart', [rock]);
    const aim = await sent('AIM_LASER');
    assert(aim.on && aim.distance < 0.6, `a finger on the asteroid aims at ${JSON.stringify(aim)}`);
    await page.locator('#dig-hold').getByText(/^Hold [1-9]/).waitFor();
    await touch('touchEnd', []);
    assert.equal((await sent('AIM_LASER')).on, false);
    await page.locator('#dig-stop').tap();
    await sent('STOP');
    await page.locator('#dig-head').waitFor({ state: 'hidden' });
    await page.locator('#tap-break').tap();
    assert.equal((await sent('MINE')).way, 'break');
    await page.locator('#dig-head').waitFor();
    await page.locator('#dig-aim').waitFor(); // the strip is drawn, so the sticks are there
    await touch('touchStart', [{ x: view.x + 76, y: view.y + view.height - 130 }]);
    await touch('touchMove', [{ x: view.x + 120, y: view.y + view.height - 130 }]);
    assert((await sent('MANUAL_THRUST')).x > 0.5);
    await touch('touchEnd', []);
    console.log('✓ a finger aims the mining laser, and flies the ship round the asteroid');
  });

  await visit(browser, 'desktop', { viewport: { width: 1280, height: 800 } }, async (page) => {
    const sent = await join(page, 'Mouse');
    const ex = await exchange(page);
    await page.mouse.click(ex.x, ex.y);
    assert.equal((await sent('SELECT_TARGET')).targetId, 'station-cradle-exchange');
    await page.mouse.click(ex.x, ex.y, { button: 'right' });
    assert.equal((await sent('DOCK')).targetId, 'station-cradle-exchange');
    await page.locator('#station-modal').waitFor();
    console.log('✓ with a mouse, a click selects and a right click docks');
  });
} finally {
  await browser.close();
  shard.kill();
  for (const line of lines) line.destroy();
  link.close();
  web.closeAllConnections();
  web.close();
  if (shard.exitCode === null) await once(shard, 'exit');
  rmSync(dir, { recursive: true, force: true });
}
