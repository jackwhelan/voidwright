import fs from 'node:fs';
import path from 'node:path';
import { defineConfig, type Plugin } from 'vite';
import { viteSingleFile } from 'vite-plugin-singlefile';

const isSingleFile = process.env.SINGLE_FILE === '1';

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

export default defineConfig({
  base: './',
  plugins: isSingleFile ? [viteSingleFile()] : [injectSwAssetsPlugin()],
  // The single file cannot hold the rules, which the game loads when it needs them.
  define: { __SOLO_RULES__: !isSingleFile && fs.existsSync(path.resolve(__dirname, 'public/solo/rules.bin')) },
  worker: { format: 'es' },
  build: {
    outDir: isSingleFile ? 'dist-single' : 'dist',
    target: 'es2022',
    minify: 'esbuild',
    // The single file holds only the game itself.
    ...(isSingleFile ? {} : { rollupOptions: { input: ['index.html', 'delete-account.html'] } }),
  },
  server: {
    port: 5173,
    strictPort: false,
  },
});
