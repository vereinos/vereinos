import { describe, expect, it, vi } from 'vitest';
import source from '../public/sw.js?raw';

const ORIGIN = 'https://finanzen.example';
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
    expect(load('b2').sw.CACHE).toBe('finanzen-b2');
  });

  it.each([
    ['/api/entries?account_id=a-1&year=2026', 'cors'],
    ['/api/drafts/d-1', 'cors'],
    ['/api/drafts', 'navigate'],
    ['/api/restore', 'cors'],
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
    expect(sw.strategy({ method: 'POST', url: `${ORIGIN}/book`, mode: 'navigate' }, ORIGIN)).toBeNull();
    expect(sw.strategy({ method: 'POST', url: `${ORIGIN}/logout`, mode: 'cors' }, ORIGIN)).toBeNull();
    expect(sw.strategy(get('/sdk/topbar.v1.js', 'no-cors', 'https://verein.example'), ORIGIN)).toBeNull();
    expect(sw.strategy(get('/api/v1/topbar', 'cors', 'https://verein.example'), ORIGIN)).toBeNull();
    expect(sw.strategy(get('/assets/index-abc.js', 'cors', 'https://evil.example'), ORIGIN)).toBeNull();
  });

  it('serves navigations as shell and build files from the cache', () => {
    const { sw } = load();
    expect(sw.strategy(get('/book', 'navigate'), ORIGIN)).toBe('shell');
    expect(sw.strategy(get('/', 'navigate'), ORIGIN)).toBe('shell');
    expect(sw.strategy(get('/assets/index-abc.js'), ORIGIN)).toBe('file');
    expect(sw.strategy(get('/icon.svg'), ORIGIN)).toBe('file');
    expect(sw.strategy(get('/assets/other.js'), ORIGIN)).toBeNull();
  });

  // Acceptance: no answer of /api/* ever goes into the cache, whatever the
  // request looks like: booking texts and amounts stay off the device.
  it('caches no answer of /api', async () => {
    const { sw, self, listeners } = load('b2');
    await sw.install(self.caches);
    for (const path of ['/api/entries?account_id=a-1&year=2026', '/api/entries/e-1', '/api/me', '/api/drafts', '/api/drafts/d-1', '/api/settings', '/api/restore', '/api/accounts?year=2026']) {
      for (const mode of ['cors', 'navigate', 'no-cors', 'same-origin']) {
        expect(sw.strategy(get(path, mode), ORIGIN), `${path} ${mode}`).toBeNull();
        const respondWith = vi.fn();
        listeners.fetch!({ request: get(path, mode), respondWith });
        expect(respondWith).not.toHaveBeenCalled();
      }
    }
    const cached = [...self.caches.store.values()].flatMap((c) => [...c.keys()]);
    expect(cached.filter((p) => p.startsWith('/api'))).toEqual([]);
  });

  // Bookings, reversals and drafts go by POST or PUT: the worker answers
  // none of them and keeps none.
  it('neither answers nor caches a POST, PUT or DELETE under /api', async () => {
    const { sw, self, listeners } = load('b2');
    await sw.install(self.caches);
    for (const path of ['/api/entries', '/api/entries/e-1/reverse', '/api/drafts', '/api/restore/ack']) {
      for (const [method, mode] of ['POST', 'PUT', 'DELETE'].flatMap((m) => ['cors', 'navigate', 'same-origin'].map((x) => [m, x] as const))) {
        const request = { method, url: ORIGIN + path, mode };
        expect(sw.strategy(request, ORIGIN), `${method} ${path} ${mode}`).toBeNull();
        const respondWith = vi.fn();
        listeners.fetch!({ request, respondWith });
        expect(respondWith).not.toHaveBeenCalled();
      }
    }
    const cached = [...self.caches.store.values()].flatMap((c) => [...c.keys()]);
    expect(cached.filter((p) => p.startsWith('/api'))).toEqual([]);
  });

  it('installs the shell only, in finanzen-<build>', async () => {
    const { self, listeners } = load('b2');
    let done: Promise<unknown> = Promise.resolve();
    listeners.install!({ waitUntil: (p: Promise<unknown>) => (done = p) });
    await done;
    expect([...self.caches.store.keys()]).toEqual(['finanzen-b2']);
    expect([...self.caches.store.get('finanzen-b2')!.keys()]).toEqual(FILES);
    expect(self.skipWaiting).toHaveBeenCalled();
  });

  it('keeps only the current cache on activate', async () => {
    const { sw, self, listeners } = load('b2');
    for (const name of ['finanzen-b1', 'finanzen-b2', 'finanzen-dev', 'someone-else']) await self.caches.open(name);
    expect(sw.stale(['finanzen-b1', 'finanzen-b2', 'other'], 'finanzen-b2')).toEqual(['finanzen-b1']);
    let done: Promise<unknown> = Promise.resolve();
    listeners.activate!({ waitUntil: (p: Promise<unknown>) => (done = p) });
    await done;
    expect((await self.caches.keys()).sort()).toEqual(['finanzen-b2', 'someone-else']);
    expect(self.clients.claim).toHaveBeenCalled();
  });

  it('navigations go to the network first, without network the shell answers', async () => {
    const { sw, self } = load('b2');
    await sw.install(self.caches);
    const online = vi.fn(async () => new Response('fresh'));
    expect(await (await sw.respond('shell', get('/book', 'navigate'), self.caches, online)).text()).toBe('fresh');
    const offline = vi.fn(async () => {
      throw new TypeError('Failed to fetch');
    });
    const res = await sw.respond('shell', get('/book', 'navigate'), self.caches, offline);
    expect(await res.text()).toBe('cached /index.html');
    expect(await (await sw.respond('file', get('/icon.svg'), self.caches, offline)).text()).toBe('cached /icon.svg');
  });

  it('answers through respondWith only what it handles', () => {
    const { listeners } = load();
    for (const [request, handled] of [
      [get('/book?draft=d-1', 'navigate'), true],
      [get('/api/entries?account_id=a-1&year=2026'), false],
      [{ method: 'POST', url: `${ORIGIN}/api/entries`, mode: 'cors' }, false],
      [{ method: 'PUT', url: `${ORIGIN}/api/drafts/d-1`, mode: 'navigate' }, false],
      [{ method: 'GET', url: `${ORIGIN}/api/drafts/d-1`, mode: 'navigate' }, false],
    ] as const) {
      // The answer itself is not looked at here (it would need a real fetch).
      const respondWith = vi.fn((p: Promise<unknown>) => void p.catch(() => {}));
      listeners.fetch!({ request, respondWith });
      expect(respondWith.mock.calls.length, request.url).toBe(handled ? 1 : 0);
    }
  });
});
