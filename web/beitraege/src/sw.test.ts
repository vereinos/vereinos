import { describe, expect, it, vi } from 'vitest';
import source from '../public/sw.js?raw';

const ORIGIN = 'https://beitraege.example';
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
    expect(load('b2').sw.CACHE).toBe('beitraege-b2');
  });

  it.each([
    ['/api/open-items', 'cors'],
    ['/api/charge-history?member=m&fee_type_id=f&period=2027', 'cors'],
    ['/api/members', 'cors'],
    ['/api/members', 'navigate'],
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
    expect(sw.strategy({ method: 'POST', url: `${ORIGIN}/rates`, mode: 'navigate' }, ORIGIN)).toBeNull();
    expect(sw.strategy({ method: 'POST', url: `${ORIGIN}/logout`, mode: 'cors' }, ORIGIN)).toBeNull();
    expect(sw.strategy(get('/sdk/topbar.v1.js', 'no-cors', 'https://verein.example'), ORIGIN)).toBeNull();
    expect(sw.strategy(get('/api/v1/topbar', 'cors', 'https://verein.example'), ORIGIN)).toBeNull();
    expect(sw.strategy(get('/assets/index-abc.js', 'cors', 'https://evil.example'), ORIGIN)).toBeNull();
  });

  it('serves navigations as shell and build files from the cache', () => {
    const { sw } = load();
    expect(sw.strategy(get('/payers', 'navigate'), ORIGIN)).toBe('shell');
    expect(sw.strategy(get('/', 'navigate'), ORIGIN)).toBe('shell');
    expect(sw.strategy(get('/assets/index-abc.js'), ORIGIN)).toBe('file');
    expect(sw.strategy(get('/icon.svg'), ORIGIN)).toBe('file');
    expect(sw.strategy(get('/assets/other.js'), ORIGIN)).toBeNull();
  });

  // Acceptance: no answer of /api/* ever goes into the cache, whatever the
  // request looks like: the names and amounts stay off the device.
  it('caches no answer of /api', async () => {
    const { sw, self, listeners } = load('b2');
    await sw.install(self.caches);
    for (const path of ['/api/members', '/api/open-items?within=2027', '/api/me', '/api/fee-types', '/api/charge-history?member=m&fee_type_id=f&period=2027']) {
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

  // The file for the bank, the full IBAN and the pages to print come by
  // POST: the worker answers none of them and keeps none.
  it('neither answers nor caches a POST under /api', async () => {
    const { sw, self, listeners } = load('b2');
    await sw.install(self.caches);
    for (const path of ['/api/collections/coll-1/file', '/api/mandates/m-1/iban', '/api/mandates/m-1/form', '/api/mandates/m-1/holder-report', '/api/collections']) {
      for (const mode of ['cors', 'navigate', 'same-origin']) {
        const request = { method: 'POST', url: ORIGIN + path, mode };
        expect(sw.strategy(request, ORIGIN), `${path} ${mode}`).toBeNull();
        const respondWith = vi.fn();
        listeners.fetch!({ request, respondWith });
        expect(respondWith).not.toHaveBeenCalled();
      }
    }
    const cached = [...self.caches.store.values()].flatMap((c) => [...c.keys()]);
    expect(cached.filter((p) => p.startsWith('/api'))).toEqual([]);
  });

  it('installs the shell only, in beitraege-<build>', async () => {
    const { self, listeners } = load('b2');
    let done: Promise<unknown> = Promise.resolve();
    listeners.install!({ waitUntil: (p: Promise<unknown>) => (done = p) });
    await done;
    expect([...self.caches.store.keys()]).toEqual(['beitraege-b2']);
    expect([...self.caches.store.get('beitraege-b2')!.keys()]).toEqual(FILES);
    expect(self.skipWaiting).toHaveBeenCalled();
  });

  it('keeps only the current cache on activate', async () => {
    const { sw, self, listeners } = load('b2');
    for (const name of ['beitraege-b1', 'beitraege-b2', 'beitraege-dev', 'someone-else']) await self.caches.open(name);
    expect(sw.stale(['beitraege-b1', 'beitraege-b2', 'other'], 'beitraege-b2')).toEqual(['beitraege-b1']);
    let done: Promise<unknown> = Promise.resolve();
    listeners.activate!({ waitUntil: (p: Promise<unknown>) => (done = p) });
    await done;
    expect((await self.caches.keys()).sort()).toEqual(['beitraege-b2', 'someone-else']);
    expect(self.clients.claim).toHaveBeenCalled();
  });

  it('navigations go to the network first, without network the shell answers', async () => {
    const { sw, self } = load('b2');
    await sw.install(self.caches);
    const online = vi.fn(async () => new Response('fresh'));
    expect(await (await sw.respond('shell', get('/reductions', 'navigate'), self.caches, online)).text()).toBe('fresh');
    const offline = vi.fn(async () => {
      throw new TypeError('Failed to fetch');
    });
    const res = await sw.respond('shell', get('/reductions', 'navigate'), self.caches, offline);
    expect(await res.text()).toBe('cached /index.html');
    expect(await (await sw.respond('file', get('/icon.svg'), self.caches, offline)).text()).toBe('cached /icon.svg');
  });

  it('answers through respondWith only what it handles', () => {
    const { listeners } = load();
    for (const [request, handled] of [
      [get('/rates', 'navigate'), true],
      [get('/api/members'), false],
      [{ method: 'POST', url: `${ORIGIN}/api/charge-runs`, mode: 'cors' }, false],
      [{ method: 'POST', url: `${ORIGIN}/api/collections/coll-1/file`, mode: 'cors' }, false],
      [{ method: 'POST', url: `${ORIGIN}/api/mandates/m-1/form`, mode: 'cors' }, false],
    ] as const) {
      // The answer itself is not looked at here (it would need a real fetch).
      const respondWith = vi.fn((p: Promise<unknown>) => void p.catch(() => {}));
      listeners.fetch!({ request, respondWith });
      expect(respondWith.mock.calls.length, request.url).toBe(handled ? 1 : 0);
    }
  });
});
