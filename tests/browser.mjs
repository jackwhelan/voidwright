// Plays the built game in a real browser: install, go offline, play solo for the first time, reset the save.
// Run `npm run build` first, then `npm run test:browser`. It uses Chrome, or the browser that CHROMIUM names.
import assert from 'node:assert/strict';
import { openBrowser, PHONE, serveGame, visit } from './browser-harness.mjs';

const server = await serveGame();
const browser = await openBrowser();
try {
  await visit(browser, 'offline', PHONE, async (page) => {
    const context = page.context();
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

    for (const [file, title] of [['rules', /Game rules/i], ['privacy', /Privacy policy/i], ['delete-account', /Delete your account/i]]) {
      const other = await context.newPage();
      await other.goto(new URL(`${file}.html`, page.url()).href);
      await other.getByRole('heading', { name: title }).first().waitFor();
      await other.close();
    }
    console.log('✓ the rules and the other pages open without a connection');

    await page.reload();
    let ready = started();
    await page.getByRole('button', { name: /play offline/i }).tap();
    await ready;
    console.log('✓ the first solo game starts without a connection');

    await saved(`table.put('"mark"', 'world/mark')`);
    const goals = ['voidwright_guide:solo:42077', JSON.stringify({ landed: true, skipped: ['governor'] })];
    await page.reload(); // or the game still running would forget them, as it has just begun
    await page.getByRole('button', { name: /play offline/i }).waitFor();
    await page.evaluate((kept) => localStorage.setItem(...kept), goals);
    await page.reload();
    await page.getByRole('button', { name: /play offline/i }).waitFor();
    assert.equal(await page.evaluate((key) => localStorage.getItem(key), goals[0]), goals[1]);
    console.log('✓ the menu leaves the goals that a pilot left out alone');
    ready = started();
    await page.getByRole('button', { name: /play offline/i }).tap();
    await ready;
    assert((await saved('table.getAllKeys()')).includes('world/mark'));
    console.log('✓ a reload continues the save');

    const planet = page.locator('#planet-modal');
    for (const [tab, opens] of [['#nav-contacts', '#mobile-sheet-backdrop'], ['#nav-map', '#app.on-map'], ['#nav-empire', '#empire-modal']]) {
      await page.locator('#nav-system').tap();
      await page.locator('#nav-contacts').tap();
      await page.locator('#mobile-sheet-body').getByText('Cradle Prime I', { exact: true }).tap();
      await page.locator('#tap-explore-pl').tap();
      await planet.waitFor();
      await page.locator(tab).tap();
      await planet.waitFor({ state: 'hidden' });
      await page.locator(opens).waitFor();
    }
    console.log('✓ the tabs lead away from a planet');

    await page.locator('#btn-menu').tap();
    await page.locator('[data-menu="settings"]').tap();
    await page.locator('#btn-desktop-reset-save').tap(); // asks first
    ready = started();
    await page.locator('#btn-desktop-reset-save').tap();
    await ready;
    const keys = await saved('table.getAllKeys()');
    assert(!keys.includes('world/mark') && !keys.includes('set-aside'), `left after a reset: ${keys}`);
    console.log('✓ a reset leaves nothing of the old save');
  });
} finally {
  await browser.close();
  server.close();
}
