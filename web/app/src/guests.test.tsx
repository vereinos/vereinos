import { act } from 'react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { GUEST_APP_KEY, INVITE_WIZARD_KEY, PASSKEY_WIZARD_KEY } from '@/lib/guests';
import { replacePage } from '@/lib/reload';
import { renderMembersApp, type } from '@/test/members';
import { click, flush, jsonResponse, RIGHTS_ADMIN, RIGHTS_NONE, rightsOnly, SIGNED_IN, SIGNED_OUT, warmUp } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

// The waiting page leaves the app for a module; the tests only record it.
vi.mock('@/lib/reload', async (original) => ({ ...(await original<typeof import('@/lib/reload')>()), replacePage: vi.fn() }));

// The pages of guests and "My helpers" (docs/konzept-gastkonten.md,
// job gastkonten-2): guest state, /gast with peek and accept, the waiting
// page, "My guest access", the helpers of a member, the switch and the
// accounts of the administration.

type Answer = (init?: RequestInit) => Response | Promise<Response>;

/**
 * The core endpoints a guest reaches (auth.GuestRoutes in
 * core/internal/auth/guests.go), plus the public ones every page may ask
 * (status, club, the guest link itself). Patterns with {id} match one
 * path segment.
 */
const GUEST_ALLOWED = [
  'POST /api/v1/auth/logout',
  'POST /api/v1/auth/logout-all',
  'GET /api/v1/auth/sessions',
  'DELETE /api/v1/auth/sessions/{id}',
  'GET /api/v1/auth/passkeys',
  'POST /api/v1/auth/passkeys/begin',
  'POST /api/v1/auth/passkeys/finish',
  'PATCH /api/v1/auth/passkeys/{id}',
  'DELETE /api/v1/auth/passkeys/{id}',
  'POST /api/v1/auth/reauth/begin',
  'POST /api/v1/auth/reauth/finish',
  'GET /api/v1/me',
  'PATCH /api/v1/me',
  'GET /api/v1/me/language',
  'PUT /api/v1/me/language',
  'POST /api/v1/data-export',
  'GET /api/v1/data-export',
  'DELETE /api/v1/data-export',
  'GET /api/v1/data-export/download',
  'GET /api/v1/me/hosts',
  'POST /api/v1/me/hosts',
  'DELETE /api/v1/me/hosts/{id}',
  'GET /api/v1/topbar',
  // Public, no session needed.
  'GET /api/v1/auth/status',
  'GET /api/v1/club',
  'POST /api/v1/auth/guest-link/peek',
  'POST /api/v1/auth/guest-link/accept',
];

function allowed(method: string, path: string): boolean {
  return GUEST_ALLOWED.some((entry) => {
    const [m, pattern] = entry.split(' ') as [string, string];
    const re = new RegExp(`^${pattern.replace(/\{id\}/g, '[^/]+')}$`);
    return m === method && re.test(path);
  });
}

const ME_GUEST = { id: 'g-1', display_name: 'Tom', kind: 'guest', member: false, language: null };
const NOW = new Date().toISOString();
const HOSTS = [
  { id: 'm-2', name: 'Hans', since: '2026-05-04T10:00:00Z' },
  { id: 'm-1', name: 'Erika', since: '2026-05-03T10:00:00Z' },
];
const MEMBER = { ...SIGNED_IN, account: { ...SIGNED_IN.account, member: true, factors: { passkeys: 1, totp: false } } };

interface Stub {
  mock: ReturnType<typeof vi.fn>;
  /** Requests outside GUEST_ALLOWED, as "METHOD path". */
  unexpected: string[];
  /** All requests as "METHOD path". */
  calls: () => string[];
  body: (method: string, path: string, n?: number) => Record<string, unknown> | undefined;
}

/**
 * A fetch stub by "METHOD path" (path without query). guestOnly: a request
 * outside GUEST_ALLOWED is recorded and answered 500, so the test sees it.
 */
function stub(routes: Record<string, Answer>, { guestOnly = false, status = SIGNED_OUT as unknown, rights = RIGHTS_ADMIN as unknown } = {}): Stub {
  const unexpected: string[] = [];
  const mock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? 'GET';
    const path = url.split('?')[0]!;
    if (guestOnly && !allowed(method, path)) {
      unexpected.push(`${method} ${path}`);
      return jsonResponse({ error: 'internal' }, 500);
    }
    const route = routes[`${method} ${path}`];
    if (route) return route(init);
    if (path === '/api/v1/auth/status') return jsonResponse(status);
    if (path === '/api/v1/club' && method === 'GET') return jsonResponse({ name: 'Imkerverein Lindenblüte', color: null, guests_enabled: true });
    if (path === '/api/v1/me/rights') return jsonResponse(rights);
    if (path === '/api/v1/me/language' && method === 'PUT') return new Response(null, { status: 204 });
    if (path === '/vos/health') return jsonResponse({ status: 'ok', version: 'v' });
    return jsonResponse({ error: 'not_found' }, 404);
  });
  vi.stubGlobal('fetch', mock);
  const calls = () => mock.mock.calls.map(([u, i]) => `${(i as RequestInit | undefined)?.method ?? 'GET'} ${String(u)}`);
  const body = (method: string, path: string, n = 0) => {
    const found = mock.mock.calls.filter(([u, i]) => String(u) === path && ((i as RequestInit | undefined)?.method ?? 'GET') === method)[n];
    return found ? (JSON.parse(String((found[1] as RequestInit).body ?? '{}')) as Record<string, unknown>) : undefined;
  };
  return { mock, unexpected, calls, body };
}

/** Routes of a signed-in guest: me, hosts, passkeys, sessions. */
function guestRoutes(more: Record<string, Answer> = {}, hosts = HOSTS): Record<string, Answer> {
  return {
    'GET /api/v1/me': () => jsonResponse(ME_GUEST),
    'GET /api/v1/me/hosts': () => jsonResponse({ hosts }),
    'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [] }),
    'GET /api/v1/auth/sessions': () =>
      jsonResponse({ sessions: [{ id: 's1', current: true, created_at: NOW, last_seen_at: NOW, expires_at: NOW }] }),
    'GET /api/v1/data-export': () => jsonResponse(null),
    ...more,
  };
}

function button(root: HTMLElement, name: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button')].find((x) => x.textContent?.trim() === name);
  if (!b) throw new Error(`no button "${name}" in: ${root.textContent}`);
  return b;
}

function maybeButton(root: HTMLElement, name: string): HTMLButtonElement | undefined {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find((x) => x.textContent?.trim() === name);
}

/** The open dialog (the native <dialog> with open). */
function openDialog(): HTMLElement {
  const d = document.querySelector<HTMLElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

async function submit(form: HTMLFormElement | null | undefined) {
  if (!form) throw new Error('form not found');
  await act(async () => form.requestSubmit());
}

beforeAll(() => warmUp('/'));

afterEach(() => {
  window.history.replaceState(null, '', '/');
  vi.mocked(replacePage).mockClear();
  window.localStorage.removeItem(GUEST_APP_KEY);
});

describe('guest state', () => {
  it.each(['/', '/verwaltung', '/konto/sicherheit'])('sends a guest from %s to the waiting page, without the shell', async (path) => {
    const api = stub(guestRoutes({}, [HOSTS[1]!]), { guestOnly: true });
    const app = await renderMembersApp({ path });
    await flush();
    await flush();
    expect(app.current().pathname).toBe('/gast/start');
    expect(app.container.querySelector('vos-topbar')).toBeNull();
    expect(app.container.querySelector('nav')).toBeNull();
    expect(app.container.querySelector('h1')?.textContent).toBe('Noch nichts freigegeben');
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
    expect(app.text()).toContain('Erika gibt dir in einem Modul wie der Imkerei etwas frei.');
    expect(app.text()).toContain('Mein Gastzugang');
    expect(api.unexpected).toEqual([]);
  });

  it('says "your hosts" when there is more than one', async () => {
    stub(guestRoutes(), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/start' });
    await flush();
    expect(app.text()).toContain('Deine Gastgeber geben dir');
    expect(app.text()).not.toContain('Erika');
  });

  it('counts the browser as signed out when GET /me fails', async () => {
    stub({ 'GET /api/v1/me': () => jsonResponse({ error: 'unauthenticated' }, 401) });
    const app = await renderMembersApp({ path: '/' });
    await flush();
    expect(app.current().pathname).toBe('/anmelden');
  });

  it('sends a member away from the pages of guests', async () => {
    stub({}, { status: MEMBER });
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    expect(app.current().pathname).toBe('/');
  });

  it('opens "My guest access" from the menu "Sign out" of the header', async () => {
    stub(guestRoutes(), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/start' });
    await flush();
    const menu = app.container.querySelector<HTMLButtonElement>('header button[aria-expanded]');
    expect(menu?.textContent).toContain('Abmelden');
    expect(menu?.getAttribute('aria-expanded')).toBe('false');
    await click(menu);
    expect(menu?.getAttribute('aria-expanded')).toBe('true');
    const link = app.container.querySelector<HTMLAnchorElement>('[data-guest-menu] a');
    expect(link?.textContent).toBe('Mein Gastzugang');
    await click(link);
    await flush();
    expect(app.current().pathname).toBe('/gast/zugang');
    expect(app.container.querySelector('h1')?.textContent).toBe('Mein Gastzugang');
  });
});

const IMKEREI = { id: 'imkerei', name: { de: 'Imkerei', en: 'Beekeeping' }, url: 'https://imkerei-k7m2qx9a.verein.example/' };
const GARTEN = { id: 'garten', name: { de: 'Garten', en: 'Garden' }, url: 'https://garten-abcdefgh.verein.example/' };

/** GET /api/v1/topbar of a guest with modules. */
function topbar(modules: unknown[]): Record<string, Answer> {
  return {
    'GET /api/v1/topbar': () =>
      jsonResponse({ account: { displayName: 'Tom', guest: true }, coreUrl: 'http://localhost:3000', modules, counters: {} }),
  };
}

describe('into the module', () => {
  it('goes straight into the only module, replacing the waiting page', async () => {
    const api = stub(guestRoutes(topbar([IMKEREI])), { guestOnly: true });
    await renderMembersApp({ path: '/' });
    await flush();
    await flush();
    expect(replacePage).toHaveBeenCalledTimes(1);
    expect(replacePage).toHaveBeenCalledWith(IMKEREI.url);
    expect(api.calls()).toContain('GET /api/v1/topbar');
    expect(api.unexpected).toEqual([]);
  });

  it('goes to the module chosen last when it is still there', async () => {
    window.localStorage.setItem(GUEST_APP_KEY, JSON.stringify({ account: 'g-1', app: 'garten' }));
    stub(guestRoutes(topbar([IMKEREI, GARTEN])), { guestOnly: true });
    await renderMembersApp({ path: '/gast/start' });
    await flush();
    await flush();
    expect(replacePage).toHaveBeenCalledWith(GARTEN.url);
  });

  it.each([
    ['nothing chosen', null],
    ['chosen by another account', { account: 'g-2', app: 'garten' }],
    ['chosen module gone', { account: 'g-1', app: 'kasse' }],
  ])('lists "Your apps" with %s; a click remembers the choice', async (_name, saved) => {
    if (saved) window.localStorage.setItem(GUEST_APP_KEY, JSON.stringify(saved));
    const api = stub(guestRoutes(topbar([IMKEREI, GARTEN])), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/start' });
    await flush();
    await flush();
    expect(replacePage).not.toHaveBeenCalled();
    expect(app.container.querySelector('h1')?.textContent).toBe('Deine Apps');
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
    const links = [...app.container.querySelectorAll<HTMLAnchorElement>('main ul a')];
    expect(links.map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['Garten', GARTEN.url],
      ['Imkerei', IMKEREI.url],
    ]);
    // jsdom does not leave the page; the link still runs its handler.
    const stay = (e: Event) => e.preventDefault();
    window.addEventListener('click', stay);
    try {
      await click(links[1]!);
    } finally {
      window.removeEventListener('click', stay);
    }
    expect(JSON.parse(window.localStorage.getItem(GUEST_APP_KEY) ?? 'null')).toEqual({ account: 'g-1', app: 'imkerei' });
    expect(app.text()).toContain('Mein Gastzugang');
    expect(api.unexpected).toEqual([]);
  });

  it.each([
    ['no module', () => jsonResponse({ account: { displayName: 'Tom', guest: true }, coreUrl: 'http://localhost:3000', modules: [], counters: {} })],
    ['an error', () => jsonResponse({ error: 'internal' }, 500)],
    ['an answer that does not fit', () => jsonResponse({ modules: [IMKEREI] })],
  ])('keeps the waiting page with %s', async (_name, answer) => {
    const api = stub(guestRoutes({ 'GET /api/v1/topbar': answer }, [HOSTS[1]!]), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/start' });
    await flush();
    await flush();
    expect(replacePage).not.toHaveBeenCalled();
    expect(app.container.querySelector('h1')?.textContent).toBe('Noch nichts freigegeben');
    expect(app.text()).toContain('Erika gibt dir in einem Modul wie der Imkerei etwas frei.');
    expect(api.unexpected).toEqual([]);
  });

  it('never follows a javascript: or relative address', async () => {
    const evil = [
      { id: 'boese', name: { de: 'Böse' }, url: 'javascript:alert(1)' },
      { id: 'relativ', name: { de: 'Relativ' }, url: '/verwaltung' },
    ];
    window.localStorage.setItem(GUEST_APP_KEY, JSON.stringify({ account: 'g-1', app: 'boese' }));
    stub(guestRoutes(topbar(evil)), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/start' });
    await flush();
    await flush();
    expect(replacePage).not.toHaveBeenCalled();
    expect(app.container.querySelector('h1')?.textContent).toBe('Noch nichts freigegeben');
    expect(app.container.innerHTML).not.toContain('javascript:');

    stub(guestRoutes(topbar([...evil, IMKEREI])), { guestOnly: true });
    await renderMembersApp({ path: '/gast/start' });
    await flush();
    await flush();
    expect(replacePage).toHaveBeenCalledWith(IMKEREI.url);
  });

  it('lists the apps in "My guest access" with the same links', async () => {
    const api = stub(guestRoutes(topbar([IMKEREI])), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    await flush();
    expect(replacePage).not.toHaveBeenCalled();
    const section = app.container.querySelector('section[aria-labelledby="guest-apps-title"]');
    expect(section?.querySelector('h2')?.textContent).toBe('Deine Apps');
    expect([...(section?.querySelectorAll('a') ?? [])].map((a) => a.getAttribute('href'))).toEqual([IMKEREI.url]);
    expect(api.unexpected).toEqual([]);
  });

  it('says in "My guest access" when nothing is shared', async () => {
    stub(guestRoutes(topbar([])), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    await flush();
    expect(app.container.querySelector('section[aria-labelledby="guest-apps-title"]')?.textContent).toContain('Noch nichts freigegeben.');
  });
});

describe('/gast/abmelden', () => {
  it('signs out only after the click on the button', async () => {
    const api = stub(guestRoutes({ 'POST /api/v1/auth/logout': () => new Response(null, { status: 204 }) }), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/abmelden' });
    await flush();
    expect(app.current().pathname).toBe('/gast/abmelden');
    expect(app.container.querySelector('h1')?.textContent).toBe('Abmelden');
    // The core cannot see the queues of the modules: a general hint, no module named.
    expect(app.container.querySelector('main p.text-on-surface-variant')?.textContent).toBe(
      'Einträge, die in einem Modul noch auf diesem Gerät warten (zum Beispiel ohne Netz erfasst), werden erst bei deiner nächsten Anmeldung auf diesem Gerät gesendet. Öffne das Modul vorher mit Netz, damit sie jetzt rausgehen.',
    );
    expect(api.calls().filter((c) => c.includes('logout'))).toEqual([]);
    const back = [...app.container.querySelectorAll<HTMLAnchorElement>('main a')].find((a) => a.textContent === 'Zurück zu Mein Gastzugang');
    expect(back?.getAttribute('href')).toBe('/gast/zugang');
    await click(button(app.container.querySelector('main')!, 'Abmelden'));
    await flush();
    expect(api.calls().filter((c) => c.includes('logout'))).toEqual(['POST /api/v1/auth/logout']);
    expect(api.unexpected).toEqual([]);
  });

  it('sends a member away', async () => {
    stub({}, { status: MEMBER });
    const app = await renderMembersApp({ path: '/gast/abmelden' });
    await flush();
    expect(app.current().pathname).toBe('/');
  });
});

/** The routes of /gast for a link that peek describes. */
function linkRoutes(peek: Record<string, unknown>, more: Record<string, Answer> = {}): Record<string, Answer> {
  return {
    'POST /api/v1/auth/guest-link/peek': () => jsonResponse({ club: 'Imkerverein Lindenblüte', host: 'Erika', in_app: false, ...peek }),
    ...more,
  };
}

describe('/gast', () => {
  it('peeks first, accepts only on the click and only once, without the token in the address', async () => {
    window.history.replaceState(null, '', '/gast#tok-1');
    let guest = false;
    const api = stub(
      linkRoutes(
        { kind: 'invite' },
        {
          ...guestRoutes(),
          'GET /api/v1/me': () => (guest ? jsonResponse(ME_GUEST) : jsonResponse({ error: 'unauthenticated' }, 401)),
          'POST /api/v1/auth/guest-link/accept': () => {
            guest = true;
            return jsonResponse({ account: { id: 'g-1', display_name: 'Tom' }, expires_at: NOW });
          },
        },
      ),
      { guestOnly: true },
    );
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    expect(window.location.hash).toBe('');
    expect(api.calls()).toContain('POST /api/v1/auth/guest-link/peek');
    expect(api.calls()).not.toContain('POST /api/v1/auth/guest-link/accept');
    expect(api.body('POST', '/api/v1/auth/guest-link/peek')).toEqual({ token: 'tok-1' });
    expect(app.container.querySelector('h1')?.textContent).toBe('Einladung von Erika');
    expect(document.title).not.toContain('Erika');

    await type(app.container.querySelector('input[name="display_name"]'), ' Tom ');
    const form = app.container.querySelector('form');
    await act(async () => {
      form?.requestSubmit();
      form?.requestSubmit();
    });
    await flush();
    await flush();
    const accepts = api.calls().filter((c) => c === 'POST /api/v1/auth/guest-link/accept');
    expect(accepts).toHaveLength(1);
    expect(api.calls().indexOf('POST /api/v1/auth/guest-link/peek')).toBeLessThan(api.calls().indexOf('POST /api/v1/auth/guest-link/accept'));
    expect(api.body('POST', '/api/v1/auth/guest-link/accept')).toEqual({ token: 'tok-1', display_name: 'Tom' });
    // No WebAuthn in jsdom: no passkey assistant, straight to the waiting page.
    expect(app.current().pathname).toBe('/gast/start');
    expect(app.current().hash).toBe('');
    expect(api.calls().join('\n')).not.toContain('tok-1');
    expect(api.unexpected).toEqual([]);
  });

  it('asks for a name before anything goes out', async () => {
    window.history.replaceState(null, '', '/gast#tok-2');
    const api = stub(linkRoutes({ kind: 'invite' }));
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    await submit(app.container.querySelector('form'));
    expect(app.text()).toContain('Bitte gib einen Anzeigenamen ein.');
    expect(api.calls()).not.toContain('POST /api/v1/auth/guest-link/accept');
  });

  it.each([
    [true, 'shows "Open in the browser" first, and one can go on'],
    [false, 'shows no card outside a messenger'],
  ])('in_app %s: %s', async (inApp) => {
    window.history.replaceState(null, '', '/gast#tok-3');
    stub(linkRoutes({ kind: 'invite', in_app: inApp }));
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    const h1 = () => app.container.querySelector('h1')?.textContent;
    if (inApp) {
      expect(h1()).toBe('Im Browser öffnen');
      expect(maybeButton(app.container, 'Annehmen')).toBeUndefined();
      expect(app.text()).toContain('„Im Browser öffnen“');
      const write = vi.fn(async (_: string) => {});
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: write } });
      await click(button(app.container, 'Link kopieren'));
      expect(write).toHaveBeenCalledWith(`${window.location.origin}/gast#tok-3`);
      expect(window.location.hash).toBe('');
      await click(button(app.container, 'Trotzdem hier weiter'));
      expect(document.activeElement).toBe(app.container.querySelector('h1'));
    }
    expect(h1()).toBe('Einladung von Erika');
    expect(button(app.container, 'Annehmen')).toBeTruthy();
  });

  it.each([
    ['de', 'Annehmen', ['Android · Chrome', 'Module', '7 Tage', '24 Stunden', '90 Tage', '180 Tage', 'Unter 16 Jahren']],
    ['en', 'Accept', ['Android · Chrome', 'Modules', '7 days', '24 hours', '90 days', '180 days', 'Under 16']],
  ] as const)('shows the privacy notice before "Accept" (%s)', async (language, accept, texts) => {
    window.history.replaceState(null, '', '/gast#tok-4');
    stub(linkRoutes({ kind: 'invite' }));
    const app = await renderMembersApp({ path: '/gast', language });
    await flush();
    const notice = app.container.querySelector<HTMLElement>('section[aria-labelledby="guest-privacy-title"]');
    expect(notice).not.toBeNull();
    // The short version is visible, not inside the closed <details>.
    const visible = [...notice!.querySelectorAll(':scope > p')].map((p) => p.textContent).join(' ');
    for (const text of texts) expect(visible).toContain(text);
    expect(notice!.querySelector('a')?.getAttribute('href')).toBe('/hilfe/gaeste#datenschutz');
    const submitButton = button(app.container, accept);
    expect(notice!.compareDocumentPosition(submitButton) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it.each([
    ['Später', 'later'],
    ['Jetzt nicht', 'notNow'],
  ])('offers a passkey after accepting; "%s" leads to the waiting page', async (choice, stored) => {
    window.history.replaceState(null, '', '/gast#tok-5');
    stubWebAuthn();
    let guest = false;
    stub(
      linkRoutes(
        { kind: 'invite' },
        {
          ...guestRoutes(),
          'GET /api/v1/me': () => (guest ? jsonResponse(ME_GUEST) : jsonResponse({ error: 'unauthenticated' }, 401)),
          'POST /api/v1/auth/guest-link/accept': () => {
            guest = true;
            return jsonResponse({ account: { id: 'g-1', display_name: 'Tom' }, expires_at: NOW });
          },
        },
      ),
    );
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    await type(app.container.querySelector('input[name="display_name"]'), 'Tom');
    await submit(app.container.querySelector('form'));
    await flush();
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Passkey einrichten?');
    expect(maybeButton(dialog, 'Später')).toBeTruthy();
    expect(maybeButton(dialog, 'Jetzt nicht')).toBeTruthy();
    await click(button(dialog, choice));
    await flush();
    expect(app.current().pathname).toBe('/gast/start');
    expect(JSON.parse(window.localStorage.getItem(PASSKEY_WIZARD_KEY) ?? 'null')).toEqual({ account: 'g-1', choice: stored });
    // "Later" reminds on the waiting page while a passkey can still be added.
    const reminder = app.container.querySelector('section[aria-labelledby="guest-passkey-reminder"]');
    expect(reminder !== null).toBe(stored === 'later');
  });

  it('accepts as the signed-in member with a fresh confirmation', async () => {
    window.history.replaceState(null, '', '/gast#tok-6');
    stubWebAuthn();
    let confirmed = false;
    const api = stub(
      linkRoutes(
        { kind: 'invite' },
        {
          'POST /api/v1/me/hosts': () =>
            confirmed
              ? jsonResponse({ id: 'm-1', name: 'Erika', since: NOW }, 201)
              : jsonResponse({ error: 'reauth_required' }, 403),
          'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'c', options: { challenge: 'x' } }),
          'POST /api/v1/auth/reauth/finish': () => {
            confirmed = true;
            return jsonResponse({});
          },
        },
      ),
      { status: { ...MEMBER, account: { ...MEMBER.account, display_name: 'Klaus' } } },
    );
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    expect(app.container.querySelector('input[name="display_name"]')).toBeNull();
    await click(button(app.container, 'Annehmen als Klaus'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(api.calls().filter((c) => c === 'POST /api/v1/me/hosts')).toHaveLength(2);
    expect(api.body('POST', '/api/v1/me/hosts', 1)).toEqual({ token: 'tok-6' });
    expect(app.container.querySelector('h1')?.textContent).toBe('Angenommen');
    expect(app.text()).toContain('Du hilfst jetzt Erika.');
  });

  it('"New guest account" signs out first and then asks for a name', async () => {
    window.history.replaceState(null, '', '/gast#tok-7');
    const api = stub(linkRoutes({ kind: 'invite' }, { 'POST /api/v1/auth/logout': () => jsonResponse({}) }), {
      status: MEMBER,
    });
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    await click(button(app.container, 'Neues Gastkonto'));
    await flush();
    expect(api.calls()).toContain('POST /api/v1/auth/logout');
    expect(api.calls()).not.toContain('POST /api/v1/me/hosts');
    expect(api.calls()).not.toContain('POST /api/v1/auth/guest-link/accept');
    expect(app.container.querySelector('input[name="display_name"]')).not.toBeNull();
  });

  it('names the guest of a sign-in link and warns; a used link says so', async () => {
    window.history.replaceState(null, '', '/gast#tok-8');
    const api = stub(
      linkRoutes(
        { kind: 'signin', guest: 'Tom' },
        { 'POST /api/v1/auth/guest-link/accept': () => jsonResponse({ error: 'invalid_token' }, 401) },
      ),
    );
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Als Tom anmelden');
    expect(app.text()).toContain('alle anderen Geräte abgemeldet');
    expect(app.text()).toContain('Passkeys');
    await click(button(app.container, 'Als Tom anmelden'));
    await flush();
    expect(api.body('POST', '/api/v1/auth/guest-link/accept')).toEqual({ token: 'tok-8' });
    expect(app.text()).toContain('Link ungültig oder schon benutzt');
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
  });

  it.each([
    ['guests_disabled', 'nicht zugelassen'],
    ['self', 'dein eigener Link'],
    ['exists', 'hilfst dieser Person schon'],
    ['limit', 'Grenze ist erreicht'],
  ])('explains %s', async (code, text) => {
    window.history.replaceState(null, '', '/gast#tok-9');
    stub(linkRoutes({ kind: 'invite' }, { 'POST /api/v1/me/hosts': () => jsonResponse({ error: code }, 409) }), { status: MEMBER });
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    await click(button(app.container, 'Annehmen als Erika'));
    await flush();
    expect(app.text()).toContain(text);
  });

  it('says an unknown link is not valid without accepting anything', async () => {
    window.history.replaceState(null, '', '/gast#alt');
    const api = stub({ 'POST /api/v1/auth/guest-link/peek': () => jsonResponse({ error: 'invalid_token' }, 401) });
    const app = await renderMembersApp({ path: '/gast' });
    await flush();
    expect(app.text()).toContain('Link ungültig oder schon benutzt – bitte deinen Gastgeber um einen neuen Link');
    expect(api.calls()).not.toContain('POST /api/v1/auth/guest-link/accept');
  });
});

describe('My guest access', () => {
  it('changes name and language, leaves a host and requests the access report', async () => {
    const hosts = [...HOSTS];
    const api = stub(
      guestRoutes({
        'PATCH /api/v1/me': () => jsonResponse({ ...ME_GUEST, display_name: 'Tommy' }),
        'GET /api/v1/me/hosts': () => jsonResponse({ hosts }),
        'DELETE /api/v1/me/hosts/m-2': () => {
          hosts.splice(0, 1);
          return new Response(null, { status: 204 });
        },
        'POST /api/v1/data-export': () => jsonResponse({ status: 'queued', created_at: NOW, parts: [] }, 202),
      }),
      { guestOnly: true },
    );
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    await flush();

    const nameInput = app.container.querySelector<HTMLInputElement>('input[name="display_name"]');
    expect(nameInput?.value).toBe('Tom');
    await type(nameInput, 'Tommy');
    await submit(nameInput?.form);
    await flush();
    expect(api.body('PATCH', '/api/v1/me')).toEqual({ display_name: 'Tommy' });
    expect(app.text()).toContain('Name gespeichert.');

    await click(app.container.querySelector('input[name="guest-language"][value="en"]'));
    await flush();
    expect(api.body('PUT', '/api/v1/me/language')).toEqual({ language: 'en' });
    expect(app.container.querySelector('h1')?.textContent).toBe('My guest access');

    // Two hosts: leaving one says nothing about locking.
    await click(app.container.querySelector('button[aria-label="Leave Hans"]'));
    expect(openDialog().textContent).not.toContain('locked');
    await click(button(openDialog(), 'Leave'));
    await flush();
    expect(api.calls()).toContain('DELETE /api/v1/me/hosts/m-2');
    // The last host: the dialog warns.
    await click(app.container.querySelector('button[aria-label="Leave Erika"]'));
    expect(openDialog().textContent).toContain('Your account will be locked and deleted after 7 days.');
    await click(button(openDialog(), 'Cancel'));

    await click(button(app.container, 'Request report'));
    await flush();
    expect(api.calls()).toContain('POST /api/v1/data-export');
    expect(api.unexpected).toEqual([]);
  });

  it('offers "Add passkey" only in the window after a link', async () => {
    stubWebAuthn();
    const old = new Date(Date.now() - 3600_000).toISOString();
    stub(
      guestRoutes({
        'GET /api/v1/auth/sessions': () =>
          jsonResponse({ sessions: [{ id: 's1', current: true, created_at: old, last_seen_at: NOW, expires_at: NOW }] }),
      }),
      { guestOnly: true },
    );
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    expect(maybeButton(app.container, 'Passkey hinzufügen')).toBeUndefined();
    expect(app.text()).toContain('geht nur direkt nach dem Öffnen eines Links');
  });

  it('adds a passkey right after a link', async () => {
    const webauthn = stubWebAuthn();
    const api = stub(
      guestRoutes({
        'POST /api/v1/auth/passkeys/begin': () => jsonResponse({ ceremony: 'c', options: { challenge: 'x' } }),
        'POST /api/v1/auth/passkeys/finish': () => jsonResponse({}),
      }),
      { guestOnly: true },
    );
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    await click(button(app.container, 'Passkey hinzufügen'));
    await submit(openDialog().querySelector('form'));
    await flush();
    expect(webauthn.create).toHaveBeenCalled();
    expect(api.calls()).toContain('POST /api/v1/auth/passkeys/finish');
    expect(api.unexpected).toEqual([]);
  });
});

describe('My guest access: passkey', () => {
  afterEach(() => window.localStorage.removeItem(PASSKEY_WIZARD_KEY));

  it('reminds after "Later" at the top; "Not now" hides it for good', async () => {
    stubWebAuthn();
    window.localStorage.setItem(PASSKEY_WIZARD_KEY, JSON.stringify({ account: 'g-1', choice: 'later' }));
    const api = stub(guestRoutes(), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    const reminder = app.container.querySelector<HTMLElement>('section[aria-labelledby="guest-passkey-reminder"]');
    expect(reminder).not.toBeNull();
    // At the top: before the first card of the page.
    const apps = app.container.querySelector('section[aria-labelledby="guest-apps-title"]')!;
    expect(reminder!.compareDocumentPosition(apps) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(button(reminder!, 'Passkey einrichten').className).toContain('min-h-12');
    await click(button(reminder!, 'Jetzt nicht'));
    expect(app.container.querySelector('section[aria-labelledby="guest-passkey-reminder"]')).toBeNull();
    expect(JSON.parse(window.localStorage.getItem(PASSKEY_WIZARD_KEY) ?? 'null')).toEqual({ account: 'g-1', choice: 'notNow' });
    expect(api.unexpected).toEqual([]);
  });

  it('"Set up passkey" opens the assistant with "Later" and "Not now"', async () => {
    stubWebAuthn();
    window.localStorage.setItem(PASSKEY_WIZARD_KEY, JSON.stringify({ account: 'g-1', choice: 'later' }));
    stub(guestRoutes(), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    const reminder = app.container.querySelector<HTMLElement>('section[aria-labelledby="guest-passkey-reminder"]')!;
    await click(button(reminder, 'Passkey einrichten'));
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Passkey einrichten?');
    expect(maybeButton(dialog, 'Später')).toBeTruthy();
    expect(maybeButton(dialog, 'Jetzt nicht')).toBeTruthy();
  });

  it.each([
    ['without "Later"', null, []],
    ['with a passkey', 'later', [{ id: 'p1', name: 'Handy', created_at: NOW }]],
  ])('shows no reminder %s', async (_, choice, passkeys) => {
    stubWebAuthn();
    if (choice) window.localStorage.setItem(PASSKEY_WIZARD_KEY, JSON.stringify({ account: 'g-1', choice }));
    stub(guestRoutes({ 'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys }) }), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    expect(app.container.querySelector('section[aria-labelledby="guest-passkey-reminder"]')).toBeNull();
  });

  it('explains why before "Add passkey"', async () => {
    stubWebAuthn();
    stub(guestRoutes(), { guestOnly: true });
    const app = await renderMembersApp({ path: '/gast/zugang' });
    await flush();
    const section = app.container.querySelector<HTMLElement>('section[aria-labelledby="guest-passkeys-title"]')!;
    const text = section.textContent ?? '';
    expect(text).toContain('ohne neuen Link');
    expect(text.indexOf('ohne neuen Link')).toBeLessThan(text.indexOf('Passkey hinzufügen'));
  });
});

/** A guest helper as GET /me/helpers sends it. */
function guestHelper(id: string, name: string, more: Record<string, unknown> = {}) {
  return {
    id,
    name,
    note: '',
    kind: 'guest',
    since: '2026-05-03T10:00:00Z',
    devices: [{ name: 'Android · Chrome', since: '2026-05-03T10:00:00Z' }],
    passkey: false,
    primary: true,
    ...more,
  };
}

const HELPERS = {
  helpers: [
    guestHelper('g-1', 'Tom', { note: 'Schwager Tom', link: { expires_at: '2026-05-05T10:00:00Z' } }),
    guestHelper('g-2', 'Uwe', { primary: false, primary_host: 'Hans', devices: [], passkey: true }),
    { id: 'a-3', name: 'Clara', note: '', kind: 'regular', since: '2026-05-01T10:00:00Z' },
  ],
  invites: [{ id: 'i-1', label: 'Nachbarin', expires_at: '2026-05-10T10:00:00Z' }],
};

const ISSUED = {
  id: 'i-2',
  expires_at: '2026-05-10T10:00:00Z',
  link: 'http://localhost/gast#neu',
  qr: { size: 21, modules: btoa('x'.repeat(56)) },
};

describe('My helpers', () => {
  function helperRoutes(more: Record<string, Answer> = {}): Record<string, Answer> {
    return { 'GET /api/v1/me/helpers': () => jsonResponse(HELPERS), ...more };
  }

  it('lists guests with devices, passkey and open link; "Send a new link" only as primary host', async () => {
    stub(helperRoutes(), { status: MEMBER });
    const app = await renderMembersApp({ path: '/konto/helfer' });
    await flush();
    const text = app.text();
    expect(app.container.querySelector('h1')?.textContent).toBe('Meine Helfer');
    expect(text).toContain('Notiz: Schwager Tom');
    expect(text).toContain('Android · Chrome, seit');
    expect(text).toContain('Kein Gerät angemeldet');
    expect(text).toContain('Passkey eingerichtet: nein');
    expect(text).toContain('Passkey eingerichtet: ja');
    expect(text).toContain('Offener Anmeldelink bis');
    expect(text).toContain('Einen neuen Link sendet Hans.');
    expect(app.container.querySelector('button[aria-label="Neuen Link senden an Tom"]')).not.toBeNull();
    expect(app.container.querySelector('button[aria-label="Neuen Link senden an Uwe"]')).toBeNull();
    // A member as helper: no reset, but "End access".
    expect(app.container.querySelector('button[aria-label="Zugang zurücksetzen für Clara"]')).toBeNull();
    expect(app.container.querySelector('button[aria-label="Zugang beenden für Clara"]')).not.toBeNull();
    expect(text).toContain('Nachbarin');
    expect(maybeButton(app.container, 'Helfer einladen')).toBeTruthy();
  });

  it.each([
    ['without the right', RIGHTS_NONE, true],
    ['while guests are off', RIGHTS_ADMIN, false],
  ])('hides "Invite" and "Send a new link" %s', async (_, rights, enabled) => {
    stub(helperRoutes({ 'GET /api/v1/club': () => jsonResponse({ name: 'V', color: null, guests_enabled: enabled }) }), {
      status: MEMBER,
      rights,
    });
    const app = await renderMembersApp({ path: '/konto/helfer' });
    await flush();
    expect(maybeButton(app.container, 'Helfer einladen')).toBeUndefined();
    expect(app.container.querySelector('button[aria-label^="Neuen Link senden an"]')).toBeNull();
    expect(app.text()).toContain(enabled ? 'Helfer einladen darf' : 'noch nicht zugelassen');
  });

  it('leads an account with core.club.write to the switch while guests are off', async () => {
    stub(helperRoutes({ 'GET /api/v1/club': () => jsonResponse({ name: 'V', color: null, guests_enabled: false }) }), {
      status: MEMBER,
      rights: rightsOnly('core.guests.invite', 'core.club.write'),
    });
    const app = await renderMembersApp({ path: '/konto/helfer' });
    await flush();
    expect(app.text()).toContain('Du kannst sie unter Verwaltung → Verein einschalten.');
    const link = [...app.container.querySelectorAll<HTMLAnchorElement>('main a')].find((a) => a.textContent === 'Gäste zulassen');
    expect(link?.getAttribute('href')).toBe('/verwaltung/verein#gaeste');
    expect(link?.className).toContain('min-h-12');
    await click(link ?? null);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Verein');
    expect(app.container.querySelector('main #gaeste input[role="switch"]')).not.toBeNull();
  });

  it('names where guests are allowed without a link for an account without core.club.write', async () => {
    stub(helperRoutes({ 'GET /api/v1/club': () => jsonResponse({ name: 'V', color: null, guests_enabled: false }) }), {
      status: MEMBER,
      rights: rightsOnly('core.guests.invite'),
    });
    const app = await renderMembersApp({ path: '/konto/helfer' });
    await flush();
    expect(app.text()).toContain('Verwaltung → Verein → Gäste zulassen');
    expect(app.text()).toContain('Frag eine Person mit Administration.');
    expect(app.container.querySelector('main a[href^="/verwaltung/verein"]')).toBeNull();
  });

  it.each([
    ['Zugang zurücksetzen für Tom', 'Zurücksetzen', 'POST /api/v1/me/helpers/g-1/reset'],
    ['Zugang beenden für Tom', 'Zugang beenden', 'DELETE /api/v1/me/helpers/g-1'],
  ])('"%s" asks first and loads the list again', async (label, confirm, request) => {
    const api = stub(
      helperRoutes({
        'POST /api/v1/me/helpers/g-1/reset': () => jsonResponse({ sessions: 1, passkeys: 0 }),
        'DELETE /api/v1/me/helpers/g-1': () => new Response(null, { status: 204 }),
      }),
      { status: MEMBER },
    );
    const app = await renderMembersApp({ path: '/konto/helfer' });
    await flush();
    await click(app.container.querySelector(`button[aria-label="${label}"]`));
    expect(api.calls()).not.toContain(request);
    await click(button(openDialog(), confirm));
    await flush();
    expect(api.calls()).toContain(request);
    expect(api.calls().filter((c) => c === 'GET /api/v1/me/helpers')).toHaveLength(2);
  });

  it('remembers "Later" of the assistant, which the desk then shows', async () => {
    stub(helperRoutes(), { status: MEMBER });
    const app = await renderMembersApp({ path: '/konto/helfer' });
    await flush();
    await click(button(app.container, 'Helfer einladen'));
    expect(openDialog().querySelector('h2')?.textContent).toBe('Helfer einladen');
    await click(button(openDialog(), 'Später'));
    expect(JSON.parse(window.localStorage.getItem(INVITE_WIZARD_KEY) ?? 'null')).toEqual({ account: 'acc-1', choice: 'later' });
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  describe('link step', () => {
    async function invite(share?: (data: ShareData) => Promise<void>, more: Record<string, Answer> = {}) {
      Object.defineProperty(navigator, 'share', { configurable: true, value: share });
      const write = vi.fn(async (_: string) => {});
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: write } });
      const api = stub(helperRoutes({ 'POST /api/v1/me/helpers/invites': () => jsonResponse(ISSUED, 201), ...more }), { status: MEMBER });
      const app = await renderMembersApp({ path: '/konto/helfer' });
      await flush();
      await click(button(app.container, 'Helfer einladen'));
      await click(button(openDialog(), 'Weiter'));
      expect(document.activeElement).toBe(openDialog().querySelector('h2'));
      await type(openDialog().querySelector('input[name="label"]'), 'Schwager Tom');
      await submit(openDialog().querySelector('form'));
      await flush();
      expect(api.body('POST', '/api/v1/me/helpers/invites')).toEqual({ label: 'Schwager Tom' });
      expect(openDialog().querySelector('h2')?.textContent).toBe('Link teilen');
      return { app, write };
    }

    afterEach(() => {
      delete (navigator as { share?: unknown }).share;
      delete (navigator as { clipboard?: unknown }).clipboard;
    });

    it('shares the link through the share sheet; closing it is no error', async () => {
      const share = vi.fn(async (_: ShareData) => {
        throw new DOMException('closed', 'AbortError');
      });
      await invite(share);
      const dialog = openDialog();
      await click(button(dialog, 'Teilen'));
      expect(share).toHaveBeenCalledWith({
        url: ISSUED.link,
        text: 'Erika lädt dich ein, bei Imkerverein Lindenblüte mitzuhelfen. Tippe auf den Link und dann auf „Annehmen“.',
      });
      expect(dialog.querySelector('.text-error')?.textContent ?? '').toBe('');
      expect(button(dialog, 'Kopieren').className).toContain('border');
      expect(dialog.textContent).toContain('Gilt 7 Tage');
      expect(dialog.querySelector('svg[role="img"]')).not.toBeNull();
    });

    it('leaves the club out of the text while it has no name', async () => {
      const share = vi.fn(async (_: ShareData) => {});
      await invite(share, { 'GET /api/v1/club': () => jsonResponse({ name: ' ', color: null, guests_enabled: true }) });
      await click(button(openDialog(), 'Teilen'));
      expect(share).toHaveBeenCalledWith({
        url: ISSUED.link,
        text: 'Erika lädt dich ein mitzuhelfen. Tippe auf den Link und dann auf „Annehmen“.',
      });
    });

    it('names host and club in the text of a new sign-in link', async () => {
      const share = vi.fn(async (_: ShareData) => {});
      Object.defineProperty(navigator, 'share', { configurable: true, value: share });
      stub(helperRoutes({ 'POST /api/v1/me/helpers/g-1/link': () => jsonResponse(ISSUED, 201) }), { status: MEMBER });
      const app = await renderMembersApp({ path: '/konto/helfer' });
      await flush();
      await click(app.container.querySelector('button[aria-label="Neuen Link senden an Tom"]'));
      await flush();
      await click(button(openDialog(), 'Teilen'));
      expect(share).toHaveBeenCalledWith({
        url: ISSUED.link,
        text: 'Dein neuer Anmeldelink für Imkerverein Lindenblüte von Erika. Tippe darauf, um dich anzumelden.',
      });
    });

    it('copies as the main button without the share sheet', async () => {
      const { write } = await invite(undefined);
      const dialog = openDialog();
      expect(maybeButton(dialog, 'Teilen')).toBeUndefined();
      const copy = button(dialog, 'Kopieren');
      expect(copy.className).toContain('bg-primary');
      await click(copy);
      expect(write).toHaveBeenCalledWith(ISSUED.link);
      expect(dialog.textContent).toContain('Kopiert.');
      await click(button(dialog, 'Fertig'));
      expect(document.body.textContent).not.toContain(ISSUED.link);
    });
  });

  it('is in the settings menu only for an account with a member', async () => {
    stub(helperRoutes(), { status: MEMBER });
    const app = await renderMembersApp({ path: '/' });
    await flush();
    expect(app.container.querySelector('a[href="/konto/helfer"]')).not.toBeNull();
    app.root.unmount();
    stub(helperRoutes());
    const other = await renderMembersApp({ path: '/' });
    await flush();
    expect(other.container.querySelector('a[href="/konto/helfer"]')).toBeNull();
  });
});

describe('administration', () => {
  it('switches guests on and shows the state after loading again', async () => {
    let enabled = false;
    const api = stub({
      'GET /api/v1/club': () => jsonResponse({ name: 'V', color: null, guests_enabled: enabled }),
      'PUT /api/v1/club': (init) => {
        enabled = (JSON.parse(String(init?.body)) as { guests_enabled: boolean }).guests_enabled;
        return jsonResponse({ name: 'V', color: null, guests_enabled: enabled });
      },
    }, { status: SIGNED_IN });
    const app = await renderMembersApp({ path: '/verwaltung/verein' });
    await flush();
    const toggle = app.container.querySelector<HTMLInputElement>('input[role="switch"]');
    expect(toggle?.checked).toBe(false);
    expect(app.text()).toContain('Gäste zulassen');
    expect(app.text()).toContain('Auskunft und Löschung je Gast erledigt die Verwaltung unter „Personen → Weitere Zugänge“.');
    expect(app.text()).not.toContain('späteren Version');
    await click(toggle);
    await flush();
    expect(api.body('PUT', '/api/v1/club')).toEqual({ guests_enabled: true });
    expect(app.text()).toContain('Gäste sind zugelassen.');
    app.root.unmount();
    const again = await renderMembersApp({ path: '/verwaltung/verein' });
    await flush();
    expect(again.container.querySelector<HTMLInputElement>('input[role="switch"]')?.checked).toBe(true);
  });

  it('marks guests in the accounts with their hosts and "guest without host"', async () => {
    const base = {
      created_at: '2026-05-03T10:00:00Z',
      member_id: null,
      status: 'active',
      disabled_at: null,
      disabled_reason: null,
      locked_roles: [],
      member_left_on: null,
    };
    stub({
      'GET /api/v1/accounts': () =>
        jsonResponse({
          accounts: [
            { ...base, id: 'g-1', display_name: 'Tom', kind: 'guest', host_count: 2 },
            { ...base, id: 'g-2', display_name: 'Uwe', kind: 'guest', host_count: 0, status: 'disabled', disabled_at: NOW, disabled_reason: 'member_left' },
          ],
        }),
      'GET /api/v1/accounts/invites': () => jsonResponse({ invites: [] }),
      'GET /api/v1/members': () => jsonResponse({ members: [], limit: 100, offset: 0 }),
    }, { status: SIGNED_IN });
    const app = await renderMembersApp({ path: '/verwaltung/konten' });
    await flush();
    const text = app.text();
    expect(text).toContain('Gast');
    expect(text).toContain('2 Gastgeber');
    expect(text).toContain('Gast ohne Gastgeber');
    expect(text).not.toContain('Mitglied ausgetreten');
  });
});
