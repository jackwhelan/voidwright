/** What differs when the game runs inside the phone app instead of a browser. */

export const isNativeApp = Boolean(
  typeof window !== 'undefined' &&
    (window as { Capacitor?: { isNativePlatform?: () => boolean } }).Capacitor?.isNativePlatform?.(),
);

/** The live server. A development build talks to a server on this computer instead. */
export const DEFAULT_SERVER_URL: string =
  import.meta.env.VITE_SERVER_URL || (import.meta.env.DEV ? 'ws://localhost:8080/ws' : 'wss://voidwright.jackwhelan.dev/ws');

/** The rules and the privacy policy. The app shows them in the phone's browser, so that the game stays open. */
const LEGAL_BASE = isNativeApp ? 'https://voidwright.jackwhelan.dev/' : './';
const rulesLink = (text: string) => `<a href="${LEGAL_BASE}rules.html" target="_blank" rel="noopener">${text}</a>`;
export const RULES_LINK = rulesLink('rules');
export const LEGAL_LINKS = `${rulesLink('Game rules')} · <a href="${LEGAL_BASE}privacy.html" target="_blank" rel="noopener">Privacy policy</a>`;

/** Counts up with every published app. 0 when the app was not built for release. */
const APP_BUILD = Number(import.meta.env.VITE_APP_BUILD ?? 0) || 0;
const RELEASES = 'jackwhelan/voidwright';
export const APP_DOWNLOAD_URL = `https://github.com/${RELEASES}/releases/latest/download/voidwright.apk`;
const APP_TAG = /^android-(\d+)$/;

/** Runs `onBack` for Android's back button. It returns false when there was nothing left to close. */
export async function bindBackButton(onBack: () => boolean): Promise<void> {
  if (!isNativeApp) return;
  const { App } = await import('@capacitor/app');
  await App.addListener('backButton', () => {
    if (!onBack()) void App.minimizeApp();
  });
}

export function isNewerBuild(tag: string, build: number): boolean {
  const found = APP_TAG.exec(tag);
  return Boolean(found && build > 0 && Number(found[1]) > build);
}

/** The download page of a newer app, or null. The app is not in a store, so nothing else would tell players. */
export async function findAppUpdate(): Promise<string | null> {
  if (!isNativeApp || APP_BUILD === 0) return null;
  try {
    const resp = await fetch(`https://api.github.com/repos/${RELEASES}/releases/latest`);
    const { tag_name: tag } = (await resp.json()) as { tag_name?: string };
    return tag && isNewerBuild(tag, APP_BUILD) ? `https://github.com/${RELEASES}/releases/latest` : null;
  } catch {
    return null;
  }
}
