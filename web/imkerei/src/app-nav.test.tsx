import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { apiary, FakeServer, hive, inspection } from './test/fake-server';
import { button, click, flush, renderApp, type Rendered } from './test/helpers';
import { RIGHT_READ, RIGHT_WRITE } from './types';

const PRINT = 'imkerei.nachweise.drucken';

function nav(app: Rendered) {
  return app.container.querySelector('vos-nav');
}

/** The entries as the element gets them: label, href, symbol and whether active. */
function entries(app: Rendered) {
  return [...(nav(app)?.children ?? [])].map((a) => ({
    label: a.textContent,
    href: a.getAttribute('href'),
    icon: a.getAttribute('icon'),
    current: a.getAttribute('aria-current'),
  }));
}

function active(app: Rendered) {
  return [...(nav(app)?.querySelectorAll('a[aria-current="page"]') ?? [])].map((a) => a.textContent);
}

/** What <vos-nav> does on a plain click (sdk/nav.md): a cancelable event with the absolute href. */
async function choose(app: Rendered, href: string): Promise<CustomEvent> {
  const event = new CustomEvent('vos-nav-navigate', {
    bubbles: true,
    composed: true,
    cancelable: true,
    detail: { href: new URL(href, window.location.href).href },
  });
  await act(async () => {
    nav(app)!.dispatchEvent(event);
  });
  return event;
}

function seeded(): FakeServer {
  const server = new FakeServer().install();
  server.apiaries = [apiary()];
  server.hives = [hive()];
  server.inspections = [inspection()];
  return server;
}

describe('module menu', () => {
  it('names the app and has the eight entries in their order', async () => {
    seeded();
    const app = await renderApp({ path: '/apiaries' });
    expect(nav(app)?.getAttribute('label')).toBe('Imkerei');
    expect(nav(app)?.getAttribute('lang')).toBe('de');
    expect(entries(app)).toEqual([
      { label: 'Übersicht', href: '/', icon: 'home', current: null },
      { label: 'Stände', href: '/apiaries', icon: 'map', current: 'page' },
      { label: 'Völker', href: '/hives', icon: 'list', current: null },
      { label: 'Lager', href: '/inventory', icon: 'inventory', current: null },
      { label: 'Ernten', href: '/harvests', icon: 'chart', current: null },
      { label: 'Honig', href: '/honey', icon: 'drop', current: null },
      { label: 'Futtersorten', href: '/feed-types', icon: 'drop', current: null },
      { label: 'Jahreszahlen', href: '/year-report', icon: 'chart', current: null },
    ]);
  });

  it('speaks English', async () => {
    seeded();
    const app = await renderApp({ path: '/apiaries', language: 'en' });
    expect(nav(app)?.getAttribute('lang')).toBe('en');
    expect(entries(app).map((e) => e.label)).toEqual(['Overview', 'Apiaries', 'Hives', 'Stock', 'Harvests', 'Honey', 'Feed types', 'Year report']);
  });

  it.each([
    ['read and write', [RIGHT_READ, RIGHT_WRITE], ['Übersicht', 'Stände', 'Völker', 'Lager', 'Ernten', 'Honig', 'Futtersorten', 'Jahreszahlen']],
    ['read only', [RIGHT_READ], ['Übersicht', 'Stände', 'Völker', 'Lager', 'Ernten', 'Futtersorten', 'Jahreszahlen']],
    ['read and print', [RIGHT_READ, PRINT], ['Übersicht', 'Stände', 'Völker', 'Lager', 'Ernten', 'Futtersorten', 'Jahreszahlen', 'Bestandsbuch']],
    ['print without the right to read', [RIGHT_WRITE, PRINT], ['Honig', 'Bestandsbuch']],
    ['no rights', [], []],
  ])('entries follow the rights: %s', async (_, rights, want) => {
    const server = seeded();
    server.me = { ...server.me, rights };
    const app = await renderApp({ path: '/apiaries' });
    expect(nav(app)).not.toBeNull();
    expect(entries(app).map((e) => e.label)).toEqual(want);
  });

  it.each([
    ['/', ['Übersicht']],
    ['/apiaries', ['Stände']],
    ['/apiaries/a1', ['Stände']],
    ['/hives', ['Völker']],
    ['/hives/h1', ['Völker']],
    ['/hives/h1/boxes', ['Völker']],
    ['/inspections/i1', ['Völker']],
    ['/feed-types', ['Futtersorten']],
    ['/inventory', ['Lager']],
    ['/treatment-products', ['Lager']],
    ['/harvests', ['Ernten']],
    ['/harvests/x', ['Ernten']],
    ['/apiaries/a1/harvests/new', ['Ernten']],
    ['/honey', ['Honig']],
    ['/honey/lots/l1', ['Honig']],
    ['/honey/jar-types', ['Honig']],
    ['/somewhere', []],
  ])('on %s the active entry is %j', async (path, want) => {
    seeded();
    const app = await renderApp({ path });
    expect(active(app)).toEqual(want);
  });

  it.each(['/medicine-records', '/medicine-records/keeper-profile'])('on %s the medicine record is active', async (path) => {
    const server = seeded();
    server.me = { ...server.me, rights: [RIGHT_READ, PRINT] };
    const app = await renderApp({ path });
    expect(active(app)).toEqual(['Bestandsbuch']);
    expect(entries(app).at(-1)).toEqual({ label: 'Bestandsbuch', href: '/medicine-records', icon: 'description', current: 'page' });
  });

  it('follows the route when it changes', async () => {
    seeded();
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(active(app)).toEqual(['Stände']);
    await click(button(app.container, 'Volk 1'));
    expect(app.path()).toBe('/hives/h1');
    expect(active(app)).toEqual(['Völker']);
  });

  it('moves through the router without loading the page again', async () => {
    const server = seeded();
    const app = await renderApp({ path: '/apiaries' });
    const event = await choose(app, '/hives');
    expect(event.defaultPrevented).toBe(true);
    expect(app.path()).toBe('/hives');
    await flush();
    expect(active(app)).toEqual(['Völker']);
    expect(document.title).toBe('Völker – Imkerei');

    await choose(app, '/feed-types?x=1');
    expect(app.path()).toBe('/feed-types?x=1');
    await choose(app, '/apiaries');
    expect(app.path()).toBe('/apiaries');
    // The cache stayed: /api/me and the apiaries were asked once only.
    const calls = server.calls();
    expect(calls.filter((c) => c === 'GET /api/me')).toHaveLength(1);
    expect(calls.filter((c) => c === 'GET /api/apiaries')).toHaveLength(1);
  });

  it('leaves links to another origin to the browser', async () => {
    seeded();
    const app = await renderApp({ path: '/apiaries' });
    const event = new CustomEvent('vos-nav-navigate', {
      bubbles: true,
      cancelable: true,
      detail: { href: 'https://elsewhere.example/hives' },
    });
    await act(async () => {
      nav(app)!.dispatchEvent(event);
    });
    expect(event.defaultPrevented).toBe(false);
    expect(app.path()).toBe('/apiaries');
  });

  it('loads its script from the core address of /api/me, once', async () => {
    seeded();
    const app = await renderApp({ path: '/apiaries' });
    await choose(app, '/feed-types');
    const scripts = document.head.querySelectorAll('script[data-vos-nav]');
    expect(scripts).toHaveLength(1);
    expect(scripts[0]?.getAttribute('src')).toBe('https://verein.example/sdk/nav.v1.js');
  });

  it('loads no script for an unusable core address, the entries stay', async () => {
    const server = seeded();
    server.me = { ...server.me, coreUrl: 'javascript:alert(1)' };
    const app = await renderApp({ path: '/apiaries' });
    expect(document.head.querySelector('script[data-vos-nav]')).toBeNull();
    expect(entries(app)).toHaveLength(8);
  });

  it('is not there while /api/me loads', async () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>(() => {})));
    const app = await renderApp({ path: '/apiaries' });
    expect(nav(app)).toBeNull();
    expect(document.head.querySelector('script[data-vos-nav]')).toBeNull();
  });

  it.each([
    ['an error', 500],
    ['a 401', 401],
  ])('is not there after %s of /api/me', async (_, status) => {
    const server = seeded();
    server.fail['GET /api/me'] = status;
    const app = await renderApp({ path: '/apiaries' });
    expect(nav(app)).toBeNull();
  });

  it('is not there when the sign-in is blocked', async () => {
    window.sessionStorage.setItem('imkerei.sign-in', String(Date.now() - 5_000));
    const server = seeded();
    server.fail['*'] = 401;
    const app = await renderApp({ path: '/apiaries' });
    expect(app.text()).toContain('Anmeldung nicht möglich');
    expect(nav(app)).toBeNull();
  });

  it('comes after the skip link and the top bar, before the content', async () => {
    seeded();
    const app = await renderApp({ path: '/apiaries' });
    const order = [...app.container.querySelectorAll('a[href="#main"], vos-topbar, vos-nav, main')].map((e) => e.localName);
    expect(order).toEqual(['a', 'vos-topbar', 'vos-nav', 'main']);
  });

  it('has a skip link that is hidden without padding and 48 px high with the focus', async () => {
    seeded();
    const app = await renderApp({ path: '/apiaries' });
    const classes = app.container.querySelector('a[href="#main"]')!.className.split(' ');
    expect(classes).toEqual(expect.arrayContaining(['sr-only', 'focus:not-sr-only', 'focus:inline-flex', 'focus:min-h-12', 'focus:items-center']));
    // Padding outside the focus would win over sr-only and leave a box of 32 × 24 px.
    expect(classes.filter((c) => /^p[xy]?-/.test(c))).toEqual([]);
  });
});
