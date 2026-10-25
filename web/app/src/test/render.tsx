import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import type { InitOptions } from 'i18next';
import { afterEach, vi } from 'vitest';
import { App } from '@/app';
import { createI18n, type Language } from '@/i18n';
import type { Settings } from '@/lib/settings';
import { SettingsProvider } from '@/lib/settings-context';

export interface Rendered {
  container: HTMLElement;
  root: Root;
  text: () => string;
}

const mounted: Root[] = [];
afterEach(() => {
  for (const root of mounted.splice(0)) act(() => root.unmount());
});

/** Minimal render helper on react-dom (no extra test library needed). */
export async function render(node: ReactNode): Promise<Rendered> {
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  mounted.push(root);
  await act(async () => root.render(node));
  return { container, root, text: () => container.textContent ?? '' };
}

export function renderApp({
  path = '/',
  settings = { scheme: 'system', language: 'de' },
  i18nOptions,
}: {
  path?: string;
  settings?: Settings;
  i18nOptions?: InitOptions;
} = {}) {
  const i18n = createI18n(settings.language as Language, i18nOptions);
  return render(
    <I18nextProvider i18n={i18n}>
      <MemoryRouter initialEntries={[path]}>
        <SettingsProvider initial={settings}>
          <App />
        </SettingsProvider>
      </MemoryRouter>
    </I18nextProvider>,
  );
}

/** Lets pending promises (e.g. the health request) settle inside act(). */
export async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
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
export const NO_ACCOUNT = { setup_required: true, authenticated: false };

type Handler = (init?: RequestInit) => Response | Promise<Response>;

/**
 * Stubs fetch by path. GET /api/v1/auth/status answers `status` unless a
 * route for it is given; /vos/health answers `health`; other paths 404.
 */
export function stubApi({
  status = SIGNED_IN,
  health = { status: 'ok', version: 'v' },
  routes = {},
}: {
  status?: unknown;
  health?: unknown;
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
    return jsonResponse({ error: 'not_found' }, 404);
  });
  vi.stubGlobal('fetch', mock);
  return mock;
}

/** Calls of the fetch mock as "METHOD path". */
export function calls(mock: ReturnType<typeof stubApi>): string[] {
  return mock.mock.calls.map(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}`);
}

/**
 * The profile button of the top bar, which opens the settings menu. It lives
 * in the shadow root of <vos-topbar>.
 */
export function settingsButton(container: ParentNode): HTMLButtonElement | null {
  return container.querySelector('vos-topbar')?.shadowRoot?.querySelector<HTMLButtonElement>('.profile-btn') ?? null;
}
