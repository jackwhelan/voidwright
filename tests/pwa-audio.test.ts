/// <reference types="vite/client" />
import { describe, expect, it } from 'vitest';
import swSource from '../public/sw.js?raw';
import capCfg from '../capacitor.config.json';
import { TacticalAudio } from '../src/client-view/audio';

const simCoreSources = import.meta.glob('../src/sim-core/*.ts', {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('PWA, Capacitor, Audio & sim-core hygiene', () => {
  it('sim-core has zero DOM or browser global references', () => {
    const entries = Object.entries(simCoreSources);
    expect(entries.length).toBeGreaterThan(0);

    const forbidden = /\b(window|document|localStorage|HTMLElement|CanvasRenderingContext2D|requestAnimationFrame|navigator)\b/;
    for (const [file, text] of entries) {
      expect(forbidden.test(text), `${file} contains forbidden browser global`).toBe(false);
    }
  });

  it('public/sw.js bypasses API/WS/cross-origin and gates HTML fallback on navigate', () => {
    expect(swSource).toContain('icon-maskable-512.png');
    expect(swSource).toContain("event.request.method !== 'GET'");
    expect(swSource).toContain('url.origin !== self.location.origin');
    expect(swSource).toContain("url.pathname.startsWith('/api/')");
    expect(swSource).toContain("url.pathname === '/ws'");
    expect(swSource).toContain("event.request.mode === 'navigate'");
    // vite.config.ts replaces these two lines.
    expect(swSource).toContain('const BUILD_ASSETS = [];');
    expect(swSource).toContain("const BUILD = '';");
  });

  it('public/sw.js keeps the files of this build and the one before, and none of a failed one', async () => {
    const stores = new Map<string, Set<string>>();
    const url = (r: string | { url: string }) => (typeof r === 'string' ? r : r.url);
    const caches = {
      open: async (name: string) => {
        if (!stores.has(name)) stores.set(name, new Set());
        const files = stores.get(name)!;
        return { addAll: async (all: { url: string }[]) => all.forEach((r) => {
          if (url(r).includes('missing')) throw new Error('not there');
          files.add(url(r));
        }) };
      },
      keys: async () => [...stores.keys()],
      delete: async (name: string) => stores.delete(name),
    };
    class Request { constructor(readonly url: string) {} }
    /** Installs a build, and puts it in charge if that worked. */
    const upgrade = async (build: string, file: string) => {
      const on = new Map<string, (e: unknown) => void>();
      const self = { addEventListener: (name: string, fn: (e: unknown) => void) => on.set(name, fn), skipWaiting: async () => {}, clients: { claim: async () => {} } };
      const source = swSource.replace('const BUILD_ASSETS = [];', `const BUILD_ASSETS = ['${file}'];`).replace("const BUILD = '';", `const BUILD = '${build}';`);
      new Function('self', 'caches', 'Request', source)(self, caches, Request);
      const fire = (name: string) => new Promise((resolve, reject) => on.get(name)!({ waitUntil: (p: Promise<unknown>) => p.then(resolve, reject) }));
      await fire('install');
      await fire('activate');
    };
    stores.set('voidwright-pwa-v2', new Set());
    stores.set('of-another-site', new Set());
    await upgrade('a', 'a.js');
    expect([...stores.keys()]).toEqual(['voidwright-pwa-v2', 'of-another-site', 'voidwright-a']);
    await upgrade('b', 'b.js');
    await expect(upgrade('c', 'missing.js')).rejects.toThrow();
    expect([...stores.keys()]).toEqual(['of-another-site', 'voidwright-a', 'voidwright-b']);
    await upgrade('d', 'd.js');
    expect([...stores.keys()]).toEqual(['of-another-site', 'voidwright-b', 'voidwright-d']);
    expect([...stores.get('voidwright-d')!].filter((f) => f.endsWith('.js'))).toEqual(['d.js']);
  });

  it('capacitor.config.json is valid and points to dist/ with HTTPS scheme', () => {
    expect(capCfg.appId).toBe('com.voidwright.app');
    expect(capCfg.appName).toBe('Voidwright');
    expect(capCfg.webDir).toBe('dist');
    expect(capCfg.server.androidScheme).toBe('https');
    expect(capCfg.android.allowMixedContent).toBe(false);
  });

  it('TacticalAudio is safe to instantiate and invoke in headless Node environments', () => {
    const audio = new TacticalAudio();
    expect(() => audio.unlock()).not.toThrow();
    expect(() => audio.playClick()).not.toThrow();
    expect(() => audio.playPing()).not.toThrow();
    expect(() => audio.playDock()).not.toThrow();
    expect(() => audio.playJumpSpool()).not.toThrow();
    expect(() => audio.playJumpArrive()).not.toThrow();
    expect(() => audio.playHazard()).not.toThrow();
    expect(typeof audio.toggleMute()).toBe('boolean');
  });
});
