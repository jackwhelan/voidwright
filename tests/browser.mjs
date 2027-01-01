// Plays the built game in a real browser: install, go offline, play solo for the first time, reset the save.
// Run `npm run build` first, then `npm run test:browser`. It uses Chrome, or the browser that CHROMIUM names.
import assert from 'node:assert/strict';
import { createReadStream, existsSync } from 'node:fs';
import { createServer } from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const dist = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../dist');
assert(existsSync(path.join(dist, 'solo/rules.bin')), 'dist has no offline rules: run npm run build, with Go or Docker installed');
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png', '.webmanifest': 'application/manifest+json' };
const server = createServer((req, res) => {
  const url = new URL(req.url, 'http://localhost').pathname;
  const file = path.join(dist, url.endsWith('/') ? `${url}index.html` : url);
  if (!existsSync(file)) return void res.writeHead(404).end();
  res.writeHead(200, { 'content-type': types[path.extname(file)] ?? 'application/octet-stream' });
  createReadStream(file).pipe(res);
});
await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));

const browser = await chromium.launch(process.env.CHROMIUM ? { executablePath: process.env.CHROMIUM } : { channel: 'chrome' });
try {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
  const page = await context.newPage();
  page.setDefaultTimeout(30_000);
  const errors = [];
  page.on('pageerror', (err) => errors.push(err.message));
  const started = () => page.waitForEvent('console', (m) => m.text().includes('Offline game started'));
  /** Opens the save with `fn`, as the game's own storage does. */
  const saved = (fn) =>
    page.evaluate(
      (source) =>
        new Promise((resolve, reject) => {
          const open = indexedDB.open('voidwright-solo');
          open.onerror = () => reject(open.error);
          open.onsuccess = () => {
            const tx = open.result.transaction('save', 'readwrite');
            const req = new Function('table', `return ${source}`)(tx.objectStore('save'));
            tx.oncomplete = () => {
              open.result.close();
              resolve(req.result);
            };
          };
        }),
      fn,
    );

  await page.goto(`http://127.0.0.1:${server.address().port}/`);
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
  await context.setOffline(true);
  server.closeAllConnections();
  server.close();

  await page.reload();
  let ready = started();
  await page.getByRole('button', { name: /play offline/i }).tap();
  await ready;
  console.log('✓ the first solo game starts without a connection');

  await saved(`table.put('"mark"', 'world/mark')`);
  await page.reload();
  ready = started();
  await page.getByRole('button', { name: /play offline/i }).tap();
  await ready;
  assert((await saved('table.getAllKeys()')).includes('world/mark'));
  console.log('✓ a reload continues the save');

  await page.locator('#btn-menu').tap();
  await page.locator('[data-menu="settings"]').tap();
  await page.locator('#btn-desktop-reset-save').tap(); // asks first
  ready = started();
  await page.locator('#btn-desktop-reset-save').tap();
  await ready;
  const keys = await saved('table.getAllKeys()');
  assert(!keys.includes('world/mark') && !keys.includes('set-aside'), `left after a reset: ${keys}`);
  console.log('✓ a reset leaves nothing of the old save');
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
  server.close();
}
