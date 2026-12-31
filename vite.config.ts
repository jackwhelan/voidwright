import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { defineConfig, type Plugin } from 'vite';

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
      // What offline play needs. A build without it still installs.
      const solo = ['solo/go.js', 'solo/rules.bin'].filter((f) => fs.existsSync(path.join(distDir, f)));
      const build = createHash('sha256');
      for (const f of solo) build.update(fs.readFileSync(path.join(distDir, f)));
      const original = fs.readFileSync(swPath, 'utf8');
      const updated = original
        .replace('const BUILD_ASSETS = [];', `const BUILD_ASSETS = ${JSON.stringify([...files, ...solo.map((f) => `./${f}`)])};`)
        .replace("const BUILD = '';", `const BUILD = '${build.digest('hex').slice(0, 16)}';`);
      fs.writeFileSync(swPath, updated, 'utf8');
    },
  };
}

export default defineConfig({
  base: './',
  plugins: [injectSwAssetsPlugin()],
  define: { __SOLO_RULES__: fs.existsSync(path.resolve(__dirname, 'public/solo/rules.bin')) },
  worker: { format: 'es' },
  build: {
    outDir: 'dist',
    target: 'es2022',
    minify: 'esbuild',
    rollupOptions: { input: ['index.html', 'delete-account.html'] },
  },
  server: {
    port: 5173,
    strictPort: false,
  },
});
