import { afterEach, describe, expect, it } from 'vitest';
import { calls, flush, jsonResponse, renderApp, rightsOnly, stubApi, unmountAll, until } from '@/test/render';

// "Open" on the module page and the detail page while the page of a module
// added a few minutes ago waits for its certificate (catalog address_wait).
const API = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const ADDRESS = 'GET /api/v1/modules/kasse/address';
const URL = 'https://kasse-abcdefgh.verein.example/';

const kasse = (installedAt: string) => ({
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.12.0',
  managed: true,
  installed_at: installedAt,
  state: 'running',
  sign_in: true,
  url: URL,
  disturbed: false,
  resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
});

const entry = {
  id: 'kasse',
  name: { en: 'Till' },
  version: '2026.12.0',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 256, cpu: 0.5 },
  permissions: [],
  installed: true,
  publisher: 'vereinos',
  manifest_sha256: 'c'.repeat(64),
  installed_version: '2026.12.0',
  update_available: false,
  consent: [],
  image: 'ghcr.io/vereinos/vereinos-kasse',
  ingress_path: '/',
  unsupported: [],
  previous: { version: '2026.12.0', image: 'ghcr.io/vereinos/vereinos-kasse', egress: false, ingress_path: '/', permissions: [] },
};

function setup(installedAt: string, rights?: unknown) {
  return stubApi({
    rights,
    routes: {
      [API]: () => jsonResponse({ supervisor: 'ok', modules: [kasse(installedAt)] }),
      [CATALOG]: () => jsonResponse({ modules: [entry], too_new: [], address_wait: true }),
      [ADDRESS]: () => jsonResponse({ tls: 'acme', state: 'waiting' }),
    },
  });
}

const main = () => document.querySelector('main')!;
const openButton = () => document.querySelector('main')?.querySelector<HTMLElement>('[data-open]') ?? null;
const asked = (mock: ReturnType<typeof stubApi>) => calls(mock).filter((c) => c === ADDRESS).length;

async function show(path: string) {
  await renderApp({ path });
  await flush();
  await until(() => openButton() !== null);
}

afterEach(unmountAll);

describe('"Open" while the page of a new module waits for its certificate', () => {
  it.each([
    ['the card', '/verwaltung/module'],
    ['the detail page', '/verwaltung/module/kasse'],
  ])('blocks it on %s once the catalog says address_wait', async (_, path) => {
    const mock = setup(new Date().toISOString());
    await show(path);
    await until(() => openButton()?.getAttribute('aria-disabled') === 'true');
    expect(openButton()!.hasAttribute('href')).toBe(false);
    expect(main().querySelector('[data-address-locked]')?.textContent).toBe('Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten.');
    expect(asked(mock)).toBe(1);
  });

  it('neither asks nor blocks without core.modules.manage: no catalog, no address_wait', async () => {
    const mock = setup(new Date().toISOString(), rightsOnly('core.system.read'));
    await show('/verwaltung/module');
    await flush();
    expect(calls(mock)).not.toContain(CATALOG);
    expect(asked(mock)).toBe(0);
    expect(openButton()!.getAttribute('href')).toBe(URL);
    expect(main().querySelector('[data-address-locked]')).toBeNull();
  });

  it('neither asks nor blocks for a module added long ago', async () => {
    const mock = setup('2026-10-23T10:00:00Z');
    await show('/verwaltung/module');
    await until(() => calls(mock).includes(CATALOG));
    await flush();
    expect(asked(mock)).toBe(0);
    expect(openButton()!.getAttribute('href')).toBe(URL);
  });
});
