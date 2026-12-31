import fs from 'node:fs';
import path from 'node:path';
import { defineConfig, type Plugin } from 'vite';
import legal from './legal.json';

function injectSwAssetsPlugin(): Plugin {
  return {
    name: 'voidwright-sw-assets',
    apply: 'build',
    closeBundle() {
      const distDir = path.resolve(__dirname, 'dist');
      const swPath = path.join(distDir, 'sw.js');
      const assetsDir = path.join(distDir, 'assets');
      if (!fs.existsSync(swPath) || !fs.existsSync(assetsDir)) return;

      const files = fs
        .readdirSync(assetsDir)
        .filter((f) => /\.(js|css|woff2?|png|svg|webp)$/i.test(f))
        .sort()
        .map((f) => `./assets/${f}`);
      const original = fs.readFileSync(swPath, 'utf8');
      const updated = original.replace(
        'const BUILD_ASSETS = [];',
        `const BUILD_ASSETS = ${JSON.stringify(files)};`,
      );
      fs.writeFileSync(swPath, updated, 'utf8');
    },
  };
}

/** Fills in what the rules and the privacy policy share, from legal.json. */
function legalPagesPlugin(): Plugin {
  const contact = legal.contact
    ? `Write to <a href="mailto:${legal.contact}">${legal.contact}</a>.`
    : 'The address to write to will be here before the game is officially released.';
  const draft = legal.draft ? '<p class="vw-legal-draft">This is a draft. The final version comes before the game is officially released.</p>' : '';
  return {
    name: 'voidwright-legal-pages',
    transformIndexHtml: (html) => html.replaceAll('{{contact}}', contact).replaceAll('{{draft}}', draft).replaceAll('{{updated}}', legal.updated),
  };
}

export default defineConfig({
  base: './',
  plugins: [injectSwAssetsPlugin(), legalPagesPlugin()],
  define: { __SOLO_RULES__: fs.existsSync(path.resolve(__dirname, 'public/solo/rules.bin')) },
  worker: { format: 'es' },
  build: {
    outDir: 'dist',
    target: 'es2022',
    minify: 'esbuild',
    rollupOptions: { input: ['index.html', 'delete-account.html', 'rules.html', 'privacy.html'] },
  },
  server: {
    port: 5173,
    strictPort: false,
  },
});
