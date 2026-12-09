import { describe, expect, it } from 'vitest';
import { accountDataPath, accountDataState } from '@/lib/accounts';
import { calls, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';

const API = '/api/v1/data-export/accounts/g-1';
const TOM = {
  id: 'g-1',
  display_name: 'Tom',
  created_at: '2026-10-01T08:00:00Z',
  member_id: null,
  status: 'disabled',
  disabled_at: '2026-11-10T08:00:00Z',
  disabled_reason: 'member_left',
  locked_roles: [],
  kind: 'guest',
  host_count: 0,
};

function stub({ rights, accounts = 200 }: { rights?: unknown; accounts?: number } = {}) {
  return stubApi({
    rights,
    routes: {
      'GET /api/v1/accounts': () => (accounts === 200 ? jsonResponse({ accounts: [TOM] }) : jsonResponse({ error: 'forbidden' }, accounts)),
      [`GET ${API}`]: () => jsonResponse(null),
    },
  });
}

describe('access report of an account', () => {
  it('has its path under the accounts', () => {
    expect(accountDataPath('g 1')).toBe('/verwaltung/konten/g%201/auskunft');
  });

  it('shows Forbidden without core.privacy.manage and asks nothing', async () => {
    const mock = stub({ rights: rightsOnly('core.accounts.read', 'core.accounts.manage') });
    const app = await renderApp({ path: accountDataPath('g-1') });
    await flush();
    expectForbidden(app.container);
    expect(calls(mock).filter((c) => c.includes('/data-export'))).toEqual([]);
  });

  it('names the guest from the router state and loads no list of accounts', async () => {
    const mock = stub();
    const app = await renderApp({ path: accountDataPath('g-1'), state: accountDataState({ displayName: 'Tom', kind: 'guest' }) });
    await flush();
    await flush();
    const main = app.container.querySelector('main')!;
    expect(main.querySelector('h1')?.textContent).toBe('Auskunft für Tom');
    // The name stays out of the browser history and the URL.
    expect(document.title).toBe('Auskunft für einen Zugang – VereinOS');
    expect(main.textContent).toContain('Gast');
    expect(main.textContent).toContain('24 Stunden');
    expect(main.querySelector('[data-data-export]')?.textContent).toContain('Auskunft anfordern');
    expect(calls(mock)).toContain(`GET ${API}`);
    expect(calls(mock)).not.toContain('GET /api/v1/accounts');
    expect(main.querySelector('a[href="/verwaltung/konten"]')?.textContent).toBe('Zurück zu den Zugängen');
  });

  it('has one heading with "Auskunft", which names the section', async () => {
    stub();
    const app = await renderApp({ path: accountDataPath('g-1'), state: accountDataState({ displayName: 'Tom', kind: 'guest' }) });
    await flush();
    const main = app.container.querySelector('main')!;
    const headings = [...main.querySelectorAll('h1, h2, h3')].filter((h) => h.textContent?.includes('Auskunft'));
    expect(headings).toHaveLength(1);
    const section = main.querySelector('[data-account-data]')!;
    expect(section.getAttribute('aria-labelledby')).toBe(headings[0]!.id);
  });

  it.each([
    ['without state, e.g. after a reload', undefined],
    ['with a strange state', { name: 42, kind: 'guest' }],
  ])('names no one %s and loads no list of accounts', async (_, state) => {
    const mock = stub();
    const app = await renderApp({ path: accountDataPath('g-1'), state });
    await flush();
    await flush();
    const main = app.container.querySelector('main')!;
    expect(main.querySelector('h1')?.textContent).toBe('Auskunft für einen Zugang');
    expect(main.textContent).not.toContain('Tom');
    expect(main.textContent).not.toContain('Gast');
    expect(main.querySelector('[data-data-export]')?.textContent).toContain('Auskunft anfordern');
    expect(calls(mock)).not.toContain('GET /api/v1/accounts');
  });
});
