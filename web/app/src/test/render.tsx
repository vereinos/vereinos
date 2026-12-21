import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import type { InitOptions } from 'i18next';
import { afterEach, vi } from 'vitest';
import { App } from '@/app';
import { createI18n, type Language } from '@/i18n';
import { ACCOUNT_LANGUAGE_PATH } from '@/lib/account-language';
import { resetCoreVersion } from '@/lib/core-version';
import type { Settings } from '@/lib/settings';
import { SettingsProvider } from '@/lib/settings-context';

export interface Rendered {
  container: HTMLElement;
  root: Root;
  text: () => string;
}

const mounted: { root: Root; container: HTMLElement }[] = [];

/**
 * Unmounts every app rendered so far and removes its container: a test
 * that renders several apps one after the other keeps only one running
 * (docs/tests-unter-last.md).
 */
export function unmountAll() {
  for (const { root, container } of mounted.splice(0)) {
    act(() => root.unmount());
    container.remove();
  }
}
afterEach(unmountAll);

/** Minimal render helper on react-dom (no extra test library needed). */
export async function render(node: ReactNode): Promise<Rendered> {
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  mounted.push({ root, container });
  await act(async () => root.render(node));
  return { container, root, text: () => container.textContent ?? '' };
}

export function renderApp({
  path = '/',
  state,
  settings = { scheme: 'system', language: 'de' },
  i18nOptions,
}: {
  path?: string;
  /** Router state of the first entry, as a Link with state would give it. */
  state?: unknown;
  /** Without rail: labels. */
  settings?: Omit<Settings, 'rail'> & Partial<Pick<Settings, 'rail'>>;
  i18nOptions?: InitOptions;
} = {}) {
  const i18n = createI18n(settings.language as Language, i18nOptions);
  const url = new URL(path, 'http://test.invalid');
  const entry = state === undefined ? path : { pathname: url.pathname, search: url.search, hash: url.hash, state };
  return render(
    <I18nextProvider i18n={i18n}>
      <MemoryRouter initialEntries={[entry]}>
        <SettingsProvider initial={settings}>
          <App />
        </SettingsProvider>
      </MemoryRouter>
    </I18nextProvider>,
  );
}

/**
 * Renders the app once at path and removes it again, for beforeAll. The
 * first render in a test file is several times slower than the next ones
 * (cold JIT, first run of i18n and the components); under load that alone
 * can exceed the timeout of whichever test comes first.
 *
 * With ready, it renders until ready holds: for a lazy page, whose first
 * render waits for a dynamic import, so that no test depends on how long
 * that takes. The bound only stops a page that never gets ready; it is far
 * above what a slow import needs.
 */
export async function warmUp(path: string, rights: unknown = RIGHTS_ADMIN, ready?: (page: HTMLElement) => boolean) {
  stubApi({ rights });
  const app = await renderApp({ path });
  await flush();
  for (let i = 0; ready && !ready(app.container); i++) {
    if (i === 10_000) throw new Error(`warm-up of ${path} never got ready; page: ${app.text()}`);
    await flush();
  }
  unmountAll();
  // Drop the warm-up fetch stub so each test starts from its own stubApi().
  vi.unstubAllGlobals();
  // Forget the warm-up's version of the core, as a reload would.
  resetCoreVersion();
}

/**
 * Lets pending promises (e.g. the health request) settle inside act(). Under
 * fake timers a real setTimeout(0) would never fire, so it runs the due fake
 * timers instead.
 */
export async function flush() {
  await act(async () => {
    if (vi.isFakeTimers()) await vi.advanceTimersByTimeAsync(0);
    else await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

/**
 * Flushes until cond holds, for steps whose number of rounds varies under
 * load (docs/tests-unter-last.md). Throws after timeout ms, measured with
 * performance.now(): Date.now() stands still in tests that fake Date.
 */
export async function until(cond: () => boolean | Promise<boolean>, { timeout = 5000 }: { timeout?: number } = {}) {
  const end = performance.now() + timeout;
  while (!(await cond())) {
    if (performance.now() > end) throw new Error(`condition not met within ${timeout} ms`);
    await flush();
  }
}

/**
 * Calls get until it no longer throws and returns its result, as in
 * eventually(() => need(dialog(), 'dialog')). After timeout ms the last
 * error of get is thrown.
 */
export async function eventually<T>(get: () => T, { timeout = 5000 }: { timeout?: number } = {}): Promise<T> {
  const end = performance.now() + timeout;
  for (;;) {
    try {
      return get();
    } catch (e) {
      if (performance.now() > end) throw e;
    }
    await flush();
  }
}

/** value, or an error naming what is missing: for eventually(). */
export function need<T>(value: T | null | undefined, what: string): T {
  if (value === null || value === undefined) throw new Error(`no ${what}`);
  return value;
}

export async function click(el: Element | null) {
  if (!el) throw new Error('element not found');
  await act(async () => {
    (el as HTMLElement).click();
  });
}

/** fetch stub for GET /vos/health */
export function healthResponse(body: unknown, status = 200): Response {
  return jsonResponse(body, status);
}

export function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

export const SIGNED_IN = {
  setup_required: false,
  authenticated: true,
  account: { id: 'acc-1', display_name: 'Erika' },
  expires_at: '2026-10-22T21:00:00Z',
};
export const SIGNED_OUT = { setup_required: false, authenticated: false };

/** Answers of GET /api/v1/me/rights. Tests sign in as admin unless they say otherwise. */
export const RIGHTS_ADMIN = {
  admin: true,
  rights: [
    'core.accounts.invite',
    'core.accounts.manage',
    'core.accounts.read',
    'core.ai.manage',
    'core.club.write',
    'core.departments.write',
    'core.groups.read',
    'core.groups.write',
    'core.inbox.manage',
    'core.mail.broadcast',
    'core.mail.mandatory',
    'core.members.birthdate',
    'core.members.read',
    'core.members.write',
    'core.modules.manage',
    'core.privacy.manage',
    'core.roles.read',
    'core.roles.write',
    'core.system.read',
    'core.terminal.use',
    'core.transport.apply',
  ],
};
export const RIGHTS_NONE = { admin: false, rights: [] as string[] };
export const rightsOnly = (...rights: string[]) => ({ admin: false, rights });
export const ME_RIGHTS = '/api/v1/me/rights';
export const NO_ACCOUNT = { setup_required: true, authenticated: false };

type Handler = (init?: RequestInit) => Response | Promise<Response>;

/**
 * Stubs fetch by path. GET /api/v1/auth/status answers `status` unless a
 * route for it is given; /vos/health answers `health`; GET /api/v1/me/rights
 * answers `rights` (admin by default); PUT /api/v1/me/language takes any
 * language (204); other paths 404.
 */
export function stubApi({
  status = SIGNED_IN,
  health = { status: 'ok', version: 'v' },
  rights = RIGHTS_ADMIN,
  routes = {},
}: {
  status?: unknown;
  health?: unknown;
  rights?: unknown;
  routes?: Record<string, Handler>;
} = {}) {
  const mock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.pathname : input.url;
    const method = init?.method ?? 'GET';
    // A route without a query also answers the path with one (e.g. GET /api/v1/desk?tz=…).
    const route = routes[`${method} ${url}`] ?? routes[`${method} ${url.split('?')[0]}`];
    if (route) return route(init);
    if (url === '/api/v1/auth/status') return jsonResponse(status);
    if (url === '/vos/health') return jsonResponse(health);
    if (url === ME_RIGHTS && method === 'GET') return jsonResponse(rights);
    if (url === ACCOUNT_LANGUAGE_PATH && method === 'PUT') return new Response(null, { status: 204 });
    return jsonResponse({ error: 'not_found' }, 404);
  });
  vi.stubGlobal('fetch', mock);
  return mock;
}

/** Calls the pages make quietly on their own; calls leaves them out. */
export const BACKGROUND_CALLS: readonly string[] = ['POST /api/v1/modules/publishers/refresh'];

/** Calls of the fetch mock as "METHOD path", without BACKGROUND_CALLS (allCalls has them). */
export function calls(mock: ReturnType<typeof stubApi>): string[] {
  return allCalls(mock).filter((c) => !BACKGROUND_CALLS.includes(c));
}

/** Every call of the fetch mock as "METHOD path". */
export function allCalls(mock: ReturnType<typeof stubApi>): string[] {
  return mock.mock.calls.map(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}`);
}

/**
 * The profile button of the top bar, which opens the settings menu. It lives
 * in the shadow root of <vos-topbar>.
 */
export function settingsButton(container: ParentNode): HTMLButtonElement | null {
  return container.querySelector('vos-topbar')?.shadowRoot?.querySelector<HTMLButtonElement>('.profile-btn') ?? null;
}

/**
 * Asserts the page "Dafür fehlt dir die Berechtigung" (Forbidden): its
 * heading has the focus, it links to the desk and uses no error colours.
 */
export function expectForbidden(container: HTMLElement) {
  const box = container.querySelector<HTMLElement>('main [data-forbidden]');
  if (!box) throw new Error(`no Forbidden page in: ${container.textContent}`);
  const h1 = box.querySelector('h1');
  if (h1?.textContent !== 'Dafür fehlt dir die Berechtigung') throw new Error(`heading: ${h1?.textContent}`);
  if (document.activeElement !== h1) throw new Error('the heading has no focus');
  if (!box.textContent?.includes('Frag eine Person mit Administration, die die Funktionen vergibt.')) throw new Error('text missing');
  const link = box.querySelector('a');
  if (link?.getAttribute('href') !== '/' || link.textContent !== 'Zum Schreibtisch') throw new Error('no link to the desk');
  if (/error/.test(box.innerHTML)) throw new Error('error colours');
}

/**
 * The texts under root that are one of the IDs but stand outside a closed
 * "Details": IDs of rights and roles are never the main text.
 */
export function idsOutsideDetails(root: Node, ids: readonly string[]): string[] {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const out: string[] = [];
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const text = n.textContent?.trim() ?? '';
    if (!ids.includes(text)) continue;
    const details = n.parentElement?.closest('details');
    if (!details || details.open) out.push(text);
  }
  return out;
}
