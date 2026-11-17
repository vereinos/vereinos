import { describe, expect, it } from 'vitest';
import { accountDataPath } from '@/lib/accounts';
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

  it('names the guest and offers the panel of its account', async () => {
    const mock = stub();
    const app = await renderApp({ path: accountDataPath('g-1') });
    await flush();
    await flush();
    const main = app.container.querySelector('main')!;
    expect(main.querySelector('h1')?.textContent).toBe('Auskunft für Tom');
    // The name stays out of the browser history.
    expect(document.title).toBe('Auskunft für ein Konto – VereinOS');
    expect(main.textContent).toContain('Gast');
    expect(main.textContent).toContain('24 Stunden');
    expect(main.querySelector('[data-data-export]')?.textContent).toContain('Auskunft anfordern');
    expect(calls(mock)).toContain(`GET ${API}`);
    expect(main.querySelector('a[href="/verwaltung/konten"]')?.textContent).toBe('Zurück zu den Konten');
  });

  it('names no one without core.accounts.read', async () => {
    stub({ rights: rightsOnly('core.privacy.manage'), accounts: 403 });
    const app = await renderApp({ path: accountDataPath('g-1') });
    await flush();
    await flush();
    const main = app.container.querySelector('main')!;
    expect(main.querySelector('h1')?.textContent).toBe('Auskunft für ein Konto');
    expect(main.textContent).not.toContain('Tom');
    expect(main.querySelector('[data-data-export]')?.textContent).toContain('Auskunft anfordern');
  });
});
