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
    expect(swSource).toContain('voidwright-pwa-v2');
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
