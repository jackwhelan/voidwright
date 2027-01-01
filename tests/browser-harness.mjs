// What the browser tests share: the built game on a web server of its own, and a browser to play it in.
import assert from 'node:assert/strict';
import { createReadStream, existsSync } from 'node:fs';
import { mkdir } from 'node:fs/promises';
import { createServer } from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.png': 'image/png', '.webmanifest': 'application/manifest+json' };

export const PHONE = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };

/** Serves dist/ on a free port. */
export async function serveGame() {
  const dist = path.join(root, 'dist');
  assert(existsSync(path.join(dist, 'solo/rules.bin')), 'dist has no offline rules: run npm run build, with Go or Docker installed');
  const server = createServer((req, res) => {
    const url = new URL(req.url, 'http://localhost').pathname;
    const file = path.join(dist, url.endsWith('/') ? `${url}index.html` : url);
    if (!existsSync(file)) return void res.writeHead(404).end();
    res.writeHead(200, { 'content-type': types[path.extname(file)] ?? 'application/octet-stream' });
    createReadStream(file).pipe(res);
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  return server;
}

/** Chrome, or the browser that CHROMIUM names. */
export const openBrowser = () => chromium.launch(process.env.CHROMIUM ? { executablePath: process.env.CHROMIUM } : { channel: 'chrome' });

/** Plays `play(page)` as a new visitor. If it fails, a picture and a trace stay in test-results/. */
export async function visit(browser, name, device, play) {
  const context = await browser.newContext(device);
  await context.tracing.start({ snapshots: true });
  const page = await context.newPage();
  page.setDefaultTimeout(30_000);
  const errors = [];
  page.on('pageerror', (err) => errors.push(err.message));
  try {
    await play(page);
    assert.deepEqual(errors, []);
  } catch (err) {
    const out = path.join(root, 'test-results');
    await mkdir(out, { recursive: true });
    await page.screenshot({ path: path.join(out, `${name}.png`) }).catch(() => {});
    await context.tracing.stop({ path: path.join(out, `${name}.zip`) });
    console.log(`✗ ${name}: see test-results/${name}.png, and npx playwright show-trace test-results/${name}.zip`);
    throw err;
  }
  await context.close();
}
