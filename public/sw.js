const CORE_ASSETS = [
  './',
  './index.html',
  './rules.html',
  './privacy.html',
  './delete-account.html',
  './manifest.webmanifest',
  './icons/icon-192.png',
  './icons/icon-512.png',
  './icons/icon-maskable-512.png',
];
const BUILD_ASSETS = [];
// Changes with every build, so that browsers notice each one, and its files get a cache of their own.
const BUILD = '';
const PREFIX = 'voidwright-';
const CACHE_NAME = `${PREFIX}${BUILD}`;

/** What was kept of a request, from this build if it has it. An older one still serves tabs that were open before. */
const kept = (request) =>
  caches
    .open(CACHE_NAME)
    .then((cache) => cache.match(request))
    .then((found) => found || caches.match(request));

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => cache.addAll([...CORE_ASSETS, ...BUILD_ASSETS].map((url) => new Request(url, { cache: 'no-cache' }))))
      .then(() => self.skipWaiting())
      // The build before goes on working. Half a cache would only push its files out next time.
      .catch((err) => caches.delete(CACHE_NAME).then(() => Promise.reject(err))),
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      // Oldest first. The newest of the others stays, as tabs that are still open load files from it.
      .then((keys) => keys.filter((k) => k.startsWith(PREFIX) && k !== CACHE_NAME).slice(0, -1))
      .then((old) => Promise.all(old.map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

// Network-first for same-origin static assets; strictly bypass API/WS/cross-origin/non-GET.
self.addEventListener('fetch', (event) => {
  if (event.request.method !== 'GET') return;

  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/api/') || url.pathname === '/ws' || url.pathname.endsWith('/ws')) return;

  // Ask the server for the page itself every time: a kept copy would go on loading an old version of the game.
  event.respondWith(
    fetch(event.request, event.request.mode === 'navigate' ? { cache: 'no-cache' } : undefined)
      .then((resp) => {
        if (resp && resp.status === 200 && resp.type === 'basic') {
          const clone = resp.clone();
          caches.open(CACHE_NAME).then((cache) => cache.put(event.request, clone));
        }
        return resp;
      })
      .catch(() =>
        kept(event.request).then((cached) => {
          if (cached) return cached;
          if (event.request.mode !== 'navigate') return Response.error();
          // The rules and the other pages are not the game.
          const page = url.pathname.split('/').pop();
          return kept(page.endsWith('.html') ? `./${page}` : './index.html').then((found) => found || Response.error());
        }),
      ),
  );
});
