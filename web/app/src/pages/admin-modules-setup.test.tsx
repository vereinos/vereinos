import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { toModule } from '@/lib/modules';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';
const WIZARD = 'https://beitraege-abcdefgh.verein.example/einrichten';

const BEITRAEGE = {
  id: 'beitraege',
  name: { de: 'Beiträge', en: 'Fees' },
  version: '2026.11.3',
  managed: true,
  installed_at: '2026-11-20T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://beitraege-abcdefgh.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
};
const withSetup = (setup: unknown) => ({ ...BEITRAEGE, setup });

const main = () => document.querySelector('main')!;
const card = () => main().querySelector<HTMLElement>('article[data-module="beitraege"]')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();

async function open(language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path: PATH, settings: { scheme: 'system', language } });
  await flush();
  return app;
}

afterEach(() => {
  vi.useRealTimers();
});

describe('setup wizards in the module overview', () => {
  it.each([
    ['open', 'Einstellungen vornehmen'],
    ['later', 'Einstellungen fortsetzen'],
    ['dismissed', 'Einstellungen vornehmen'],
  ])('shows the button for %s', async (state, text) => {
    stubApi({ routes: { [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [withSetup({ state, url: WIZARD, allowed: true })] }) } });
    await open();
    const link = card().querySelector<HTMLAnchorElement>('a[data-setup]')!;
    expect(norm(link.textContent)).toBe(text);
    expect(link.getAttribute('href')).toBe(WIZARD);
    expect(link.getAttribute('data-setup')).toBe(state);
    expect(link.getAttribute('aria-describedby')).toBe(card().getAttribute('aria-labelledby'));
  });

  it('notes a finished setup', async () => {
    stubApi({ routes: { [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [withSetup({ state: 'done', url: WIZARD, allowed: true })] }) } });
    await open();
    expect(card().querySelector('a[data-setup]')).toBeNull();
    expect(norm(card().querySelector('[data-setup="done"]')?.textContent)).toBe('Eingerichtet');
  });

  it.each([
    ['while the state is unknown', withSetup({ state: 'unknown', url: WIZARD, allowed: true })],
    ['without a setup', BEITRAEGE],
  ])('shows nothing %s', async (_, m) => {
    stubApi({ routes: { [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [m] }) } });
    await open();
    expect(card().querySelector('[data-setup]')).toBeNull();
    expect(card().textContent).not.toContain('Einstellungen');
  });

  it('has no link without the right of the wizard', async () => {
    stubApi({ routes: { [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [withSetup({ state: 'open', allowed: false })] }) } });
    await open();
    expect(card().querySelector('[data-setup]')).toBeNull();
    expect(card().textContent).not.toContain('Einstellungen');
  });

  it('speaks English', async () => {
    stubApi({ routes: { [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [withSetup({ state: 'later', url: WIZARD, allowed: true })] }) } });
    await open('en');
    expect(norm(card().querySelector('a[data-setup]')?.textContent)).toBe('Continue settings');
  });
});

describe('toModule with setup', () => {
  it('reads state, address and right, and drops an address without the right', () => {
    expect(toModule(withSetup({ state: 'open', url: WIZARD, allowed: true })).setup).toEqual({ state: 'open', url: WIZARD, allowed: true });
    expect(toModule(withSetup({ state: 'open', url: WIZARD, allowed: false })).setup).toEqual({ state: 'open', url: null, allowed: false });
    expect(toModule(withSetup({ state: 'paused', allowed: true })).setup).toEqual({ state: 'unknown', url: null, allowed: true });
    expect(toModule(withSetup({ state: 'open', url: 'javascript:alert(1)', allowed: true })).setup?.url).toBeNull();
    expect(toModule(BEITRAEGE).setup).toBeUndefined();
    expect(() => toModule(withSetup({ state: 'open' }))).toThrow();
  });
});

const job = (state: string) => ({
  id: '0123456789abcdef0123456789abcdef',
  action: 'install',
  module: 'beitraege',
  purge: false,
  state,
  code: '',
  started_at: '2026-11-23T09:00:00Z',
  finished_at: state === 'running' ? null : '2026-11-23T09:01:00Z',
});

/** After the install succeeded: the list as given, the outcome with or without "Configure settings now". */
async function installed(after: unknown) {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  let overview = 0;
  let jobs = 0;
  stubApi({
    routes: {
      [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: overview++ === 0 ? [] : [after] }),
      [JOBS]: () => jsonResponse({ jobs: [job(jobs++ === 0 ? 'running' : 'succeeded')] }),
      [CATALOG]: () => jsonResponse({ modules: [] }),
    },
  });
  await open();
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
  await flush();
  await flush();
  const outcome = main().querySelector('[data-outcome="succeeded"]');
  expect(outcome?.textContent).toContain('Beiträge ist installiert.');
  return outcome!;
}

describe('"Configure settings now" after adding a module', () => {
  it.each([
    ['open', 'Beiträge braucht noch ein paar Einstellungen'],
    ['unknown', 'Beiträge hat einen Assistenten für seine Einstellungen. Direkt nach dem Hinzufügen kann es ein paar Sekunden dauern'],
  ])('shows the link with a setup and its right (%s)', async (state, text) => {
    const outcome = await installed(withSetup({ state, url: WIZARD, allowed: true }));
    const now = outcome.querySelector('[data-setup-now]')!;
    expect(norm(now.textContent)).toContain(text);
    expect(now.querySelector('a')?.getAttribute('href')).toBe(WIZARD);
    expect(norm(now.querySelector('a')?.textContent)).toBe('Einstellungen jetzt vornehmen');
  });

  it.each([
    ['without setup', BEITRAEGE],
    ['without the right', withSetup({ state: 'open', allowed: false })],
    ['when it is done', withSetup({ state: 'done', url: WIZARD, allowed: true })],
  ])('has no link %s', async (_, after) => {
    const outcome = await installed(after);
    expect(outcome.querySelector('[data-setup-now]')).toBeNull();
  });
});
