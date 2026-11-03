import { describe, expect, it, vi } from 'vitest';
import source from '../public/sw.js?raw';

const ORIGIN = 'https://imkerei.example';
const FILES = ['/assets/index-abc.js', '/assets/index-def.css', '/icon.svg', '/index.html', '/manifest.webmanifest'];

interface Worker {
  strategy: (request: { method: string; url: string; mode?: string }, origin: string) => 'shell' | 'file' | null;
  stale: (names: string[], current: string) => string[];
  install: (caches: FakeCaches) => Promise<void>;
  activate: (caches: FakeCaches) => Promise<void>;
  respond: (kind: string, request: unknown, caches: FakeCaches, fetch: (r: unknown) => Promise<Response>) => Promise<Response>;
  CACHE: string;
}

/** CacheStorage in memory: name → (path → body). */
class FakeCaches {
  store = new Map<string, Map<string, string>>();
  async open(name: string) {
    const c = this.store.get(name) ?? new Map<string, string>();
    this.store.set(name, c);
    return { addAll: async (paths: string[]) => paths.forEach((p) => c.set(p, `cached ${p}`)) };
  }
  async keys() {
    return [...this.store.keys()];
  }
  async delete(name: string) {
    return this.store.delete(name);
  }
  async match(req: string | { url: string }, opts?: { cacheName?: string }) {
    const path = typeof req === 'string' ? req : new URL(req.url).pathname;
    const names = opts?.cacheName ? [opts.cacheName] : [...this.store.keys()];
    for (const n of names) {
      const body = this.store.get(n)?.get(path);
      if (body !== undefined) return new Response(body);
    }
    return undefined;
  }
}

/** Runs sw.js as the build writes it, with a fake self; returns its functions and listeners. */
function load(build = 'b2') {
  const code = source.replace("/*BUILD*/ 'dev'", JSON.stringify(build)).replace('/*FILES*/ []', JSON.stringify(FILES));
  const listeners: Record<string, (e: unknown) => void> = {};
  const self = {
    location: { origin: ORIGIN },
    caches: new FakeCaches(),
    clients: { claim: vi.fn(async () => {}) },
    skipWaiting: vi.fn(async () => {}),
    addEventListener: (type: string, fn: (e: unknown) => void) => {
      listeners[type] = fn;
    },
  };
  const module = { exports: {} as Worker };
  new Function('self', 'module', code)(self, module);
  return { sw: module.exports, self, listeners };
}

const get = (path: string, mode = 'cors', origin = ORIGIN) => ({ method: 'GET', url: origin + path, mode });

describe('service worker', () => {
  it('the build filled in the markers', () => {
    expect(source).toContain("/*BUILD*/ 'dev'");
    expect(source).toContain('/*FILES*/ []');
    expect(load('b2').sw.CACHE).toBe('imkerei-b2');
  });

  it.each([
    ['/api/apiaries', 'cors'],
    ['/api', 'cors'],
    ['/api/me', 'navigate'],
    ['/vos/health', 'cors'],
    ['/login', 'navigate'],
    ['/callback', 'navigate'],
    ['/logout', 'navigate'],
    ['/login/x', 'navigate'],
    ['/favicon.ico', 'no-cors'],
  ])('leaves %s (%s) alone', (path, mode) => {
    expect(load().sw.strategy(get(path, mode), ORIGIN)).toBeNull();
  });

  it('leaves POST and other origins alone, the top bar of the core too', () => {
    const { sw } = load();
    expect(sw.strategy({ method: 'POST', url: `${ORIGIN}/apiaries`, mode: 'navigate' }, ORIGIN)).toBeNull();
    expect(sw.strategy({ method: 'POST', url: `${ORIGIN}/logout`, mode: 'cors' }, ORIGIN)).toBeNull();
    expect(sw.strategy(get('/sdk/topbar.v1.js', 'no-cors', 'https://verein.example'), ORIGIN)).toBeNull();
    expect(sw.strategy(get('/api/v1/topbar', 'cors', 'https://verein.example'), ORIGIN)).toBeNull();
    expect(sw.strategy(get('/assets/index-abc.js', 'cors', 'https://evil.example'), ORIGIN)).toBeNull();
  });

  it('leaves print view and CSV of the medicine record to the server: the new tab gets its page, not the shell', () => {
    const { sw } = load();
    for (const mode of ['navigate', 'cors', 'no-cors']) {
      expect(sw.strategy(get('/api/inventory/medicine-records/2026/print', mode), ORIGIN), mode).toBeNull();
      expect(sw.strategy(get('/api/inventory/medicine-records/2026/csv', mode), ORIGIN), mode).toBeNull();
    }
    // The page that links to them is the app's.
    expect(sw.strategy(get('/medicine-records', 'navigate'), ORIGIN)).toBe('shell');
  });

  it('leaves the tiles of the map alone: no tiles in the cache of the device', () => {
    const { sw } = load();
    expect(sw.strategy(get('/15/17602/10965.png', 'no-cors', 'https://tile.openstreetmap.org'), ORIGIN)).toBeNull();
    expect(sw.strategy(get('/15/17602/10965.png', 'no-cors', 'http://tiles-test2345.localhost:8399'), ORIGIN)).toBeNull();
  });

  it('serves navigations as shell and build files from the cache', () => {
    const { sw } = load();
    expect(sw.strategy(get('/apiaries/a1', 'navigate'), ORIGIN)).toBe('shell');
    expect(sw.strategy(get('/', 'navigate'), ORIGIN)).toBe('shell');
    expect(sw.strategy(get('/assets/index-abc.js'), ORIGIN)).toBe('file');
    expect(sw.strategy(get('/icon.svg'), ORIGIN)).toBe('file');
    expect(sw.strategy(get('/assets/other.js'), ORIGIN)).toBeNull();
  });

  it('installs the shell only, in imkerei-<build>', async () => {
    const { self, listeners } = load('b2');
    let done: Promise<unknown> = Promise.resolve();
    listeners.install!({ waitUntil: (p: Promise<unknown>) => (done = p) });
    await done;
    expect([...self.caches.store.keys()]).toEqual(['imkerei-b2']);
    expect([...self.caches.store.get('imkerei-b2')!.keys()]).toEqual(FILES);
    expect(self.skipWaiting).toHaveBeenCalled();
  });

  it('keeps only the current cache on activate', async () => {
    const { sw, self, listeners } = load('b2');
    for (const name of ['imkerei-b1', 'imkerei-b2', 'imkerei-dev', 'someone-else']) await self.caches.open(name);
    expect(sw.stale(['imkerei-b1', 'imkerei-b2', 'other'], 'imkerei-b2')).toEqual(['imkerei-b1']);
    let done: Promise<unknown> = Promise.resolve();
    listeners.activate!({ waitUntil: (p: Promise<unknown>) => (done = p) });
    await done;
    expect((await self.caches.keys()).sort()).toEqual(['imkerei-b2', 'someone-else']);
    expect(self.clients.claim).toHaveBeenCalled();
  });

  it('navigations go to the network first, without network the shell answers', async () => {
    const { sw, self } = load('b2');
    await sw.install(self.caches);
    const online = vi.fn(async () => new Response('fresh'));
    expect(await (await sw.respond('shell', get('/hives/h1', 'navigate'), self.caches, online)).text()).toBe('fresh');
    const offline = vi.fn(async () => {
      throw new TypeError('Failed to fetch');
    });
    const res = await sw.respond('shell', get('/hives/h1', 'navigate'), self.caches, offline);
    expect(await res.text()).toBe('cached /index.html');
    expect(await (await sw.respond('file', get('/icon.svg'), self.caches, offline)).text()).toBe('cached /icon.svg');
  });

  it('answers through respondWith only what it handles', () => {
    const { listeners } = load();
    for (const [request, handled] of [
      [get('/apiaries', 'navigate'), true],
      [get('/api/apiaries'), false],
      [{ method: 'POST', url: `${ORIGIN}/api/hives`, mode: 'cors' }, false],
    ] as const) {
      // The answer itself is not looked at here (it would need a real fetch).
      const respondWith = vi.fn((p: Promise<unknown>) => void p.catch(() => {}));
      listeners.fetch!({ request, respondWith });
      expect(respondWith.mock.calls.length, request.url).toBe(handled ? 1 : 0);
    }
  });
});
