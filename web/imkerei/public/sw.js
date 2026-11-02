// Service worker of the beekeeping UI, without a library (as web/app/public/sw.js).
// It keeps only the app shell (index.html, assets/*, icons) in the cache
// imkerei-<build>, never an answer of the API. What the app keeps to work
// without network (offline queue, snapshots) lives in IndexedDB, not here
// (src/lib/queue.ts). Navigations go to the network first; without network
// the cached shell answers and the app starts from its snapshots. The server's paths and other
// origins (the core's top bar) pass through untouched.
// The build (vite.config.ts, serviceWorker) fills in BUILD and FILES.
'use strict';

const BUILD = /*BUILD*/ 'dev';
const FILES = /*FILES*/ [];
const PREFIX = 'imkerei-';
const CACHE = PREFIX + BUILD;
const SHELL = '/index.html';
const SERVER = ['/api', '/vos', '/login', '/callback', '/logout'];

/**
 * What the worker does with a request: "shell" for a navigation (network,
 * else the cached shell), "file" for a file of the build (cache, else
 * network), null to leave it to the browser.
 */
function strategy(request, origin) {
  if (request.method !== 'GET') return null;
  let url;
  try {
    url = new URL(request.url);
  } catch {
    return null;
  }
  if (url.origin !== origin) return null;
  if (SERVER.some((p) => url.pathname === p || url.pathname.startsWith(p + '/'))) return null;
  if (request.mode === 'navigate') return 'shell';
  if (FILES.includes(url.pathname)) return 'file';
  return null;
}

/** The caches of this app that are not the current one. */
function stale(names, current) {
  return names.filter((n) => n.startsWith(PREFIX) && n !== current);
}

async function install(caches) {
  const cache = await caches.open(CACHE);
  await cache.addAll(FILES);
}

async function activate(caches) {
  const names = await caches.keys();
  await Promise.all(stale(names, CACHE).map((n) => caches.delete(n)));
}

async function respond(kind, request, caches, fetch) {
  if (kind === 'shell') {
    try {
      return await fetch(request);
    } catch (err) {
      const shell = await caches.match(SHELL, { cacheName: CACHE });
      if (shell) return shell;
      throw err;
    }
  }
  const hit = await caches.match(request, { cacheName: CACHE });
  return hit || fetch(request);
}

self.addEventListener('install', (event) => {
  event.waitUntil(install(self.caches).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(activate(self.caches).then(() => self.clients.claim()));
});

self.addEventListener('fetch', (event) => {
  const kind = strategy(event.request, self.location.origin);
  if (kind) event.respondWith(respond(kind, event.request, self.caches, (r) => fetch(r)));
});

// For the tests (src/sw.test.ts), which run this file with a module object;
// in the browser there is none.
if (typeof module === 'object' && module) {
  module.exports = { strategy, stale, install, activate, respond, CACHE, FILES };
}
