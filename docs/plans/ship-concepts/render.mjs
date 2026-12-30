// Draws the concept pictures again: node docs/plans/ship-concepts/render.mjs [halberd leviathan scale ...]
// Needs `npm ci`, and Playwright with Chromium, which this repository does not install.
import { writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';

const here = path.dirname(fileURLToPath(import.meta.url));
const { chromium } = createRequire(import.meta.url)('playwright');
const all = ['scale', 'halberd', 'auger', 'rampart', 'caravan', 'monolith', 'haven', 'leviathan'];
const wanted = process.argv.length > 2 ? process.argv.slice(2) : all;

const { outputFiles } = await build({ entryPoints: [path.join(here, 'draw.js')], bundle: true, write: false });
const browser = await chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
try {
  const page = await browser.newPage();
  await page.setContent('<body>');
  await page.addScriptTag({ content: outputFiles[0].text });
  for (const id of wanted) {
    const url = await page.evaluate((id) => (id === 'scale' ? window.draw.scale() : window.draw.one(id)), id);
    writeFileSync(path.join(here, `${id}.jpg`), Buffer.from(url.split(',')[1], 'base64'));
    console.log(`${id}.jpg`);
  }
} finally {
  await browser.close();
}
