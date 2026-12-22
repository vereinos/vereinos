import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, useLocation, useNavigate } from 'react-router';
import { beforeAll, describe, expect, it } from 'vitest';
import { App } from '@/app';
import { activeOrigin, originsOf } from '@/components/module-origin-filter';
import { createI18n } from '@/i18n';
import { SettingsProvider } from '@/lib/settings-context';
import { click, jsonResponse, render, stubApi, until, warmUp } from '@/test/render';

const PATH = '/verwaltung/module';

const module = (id: string, over: Record<string, unknown> = {}) => ({
  id,
  name: { de: id },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: null,
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 0, cpu_percent: 0 },
  ...over,
});

const entry = (id: string, publisher: string, installed: boolean) => ({
  id,
  name: { de: id },
  version: '2026.10.0',
  database: '',
  egress: false,
  ingress: false,
  resources: { memory_mb: 128, cpu: 0.5 },
  permissions: [],
  installed,
  publisher,
  manifest_sha256: 'b'.repeat(64),
  installed_version: installed ? '2026.10.0' : '',
  update_available: false,
  consent: [],
  image: `ghcr.io/vereinos/vereinos-${id}`,
  ingress_path: '/',
  unsupported: [],
  previous: installed
    ? { version: '2026.10.0', image: `ghcr.io/vereinos/vereinos-${id}`, egress: false, ingress_path: '/', permissions: [] }
    : null,
  role_hints: [],
});

// Installed: two from VereinOS, one from acme; "ohne" is managed but not in
// the catalog, "hand" is not managed: both have no known origin.
const PROJECT = { publisher: 'vereinos', origin: 'project' };
const INSTALLED = [module('imkerei', PROJECT), module('kasse', PROJECT), module('acme-lager', { publisher: 'acme', origin: 'publisher' }), module('ohne'), module('hand', { managed: false })];
const CATALOG = [
  entry('imkerei', 'vereinos', true),
  entry('kasse', 'vereinos', true),
  entry('acme-lager', 'acme', true),
  entry('spenden', 'vereinos', false),
  entry('termine', 'vereinos', false),
  entry('acme-boot', 'acme', false),
  entry('zebra-tafel', 'zebra', false),
];

function setup(modules: unknown[] = INSTALLED, catalog: unknown[] = CATALOG) {
  return stubApi({
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules }),
      'GET /api/v1/modules/catalog': () => jsonResponse({ modules: catalog }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
    },
  });
}

function Probe() {
  const location = useLocation();
  const navigate = useNavigate();
  return (
    <>
      <span data-location="">{location.search}</span>
      <button type="button" data-back="" onClick={() => void navigate(-1)} />
    </>
  );
}

async function open(search = '') {
  const app = await render(
    <I18nextProvider i18n={createI18n('de')}>
      <MemoryRouter initialEntries={[PATH + search]}>
        <SettingsProvider initial={{ scheme: 'system', language: 'de' }}>
          <App />
          <Probe />
        </SettingsProvider>
      </MemoryRouter>
    </I18nextProvider>,
  );
  await until(() => document.querySelector('main [data-catalog-state="ready"] [role="tab"]') !== null);
  return app;
}

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const search = () => document.querySelector('[data-location]')?.textContent;
const group = () => main().querySelector('[role="group"][data-origin-filter]');
const chips = () => [...main().querySelectorAll<HTMLButtonElement>('[data-origin-filter] button')];
const chip = (name: string) => chips().find((c) => norm(c.textContent) === name)!;
const pressed = () => chips().filter((c) => c.getAttribute('aria-pressed') === 'true').map((c) => norm(c.textContent));
const cards = () => [...main().querySelectorAll('article[data-module]')].map((a) => a.getAttribute('data-module'));
const catalogCards = () => [...main().querySelectorAll('article[data-catalog]')].map((a) => a.getAttribute('data-catalog'));
const count = () => norm(main().querySelector('[data-origin-count]')?.textContent);
const tab = (key: string) => main().querySelector<HTMLElement>(`[role="tab"][data-tab="${key}"]`)!;

describe('origin filter of the module page', () => {
  beforeAll(() => warmUp(PATH));
  it('filters "Installed" by origin through ?from=, with a count; "All" removes from', async () => {
    setup();
    await open();
    expect(group()?.getAttribute('aria-label')).toBe('Herkunft');
    expect(chips().map((c) => norm(c.textContent))).toEqual(['Alle', 'VereinOS', 'acme']);
    expect(chips().every((c) => c.type === 'button' && c.hasAttribute('aria-pressed'))).toBe(true);
    expect(pressed()).toEqual(['Alle']);
    expect(main().querySelector('[data-origin-count]')).toBeNull();
    expect(cards()).toHaveLength(5);

    await click(chip('acme'));
    expect(search()).toBe('?tab=installed&from=acme');
    expect(cards()).toEqual(['acme-lager']);
    expect(pressed()).toEqual(['acme']);
    expect(count()).toBe('1 von 5 Modulen');
    // The count in the tab stays unfiltered.
    expect(norm(tab('installed').textContent)).toBe('Installiert (5)');

    await click(chip('VereinOS'));
    expect(search()).toBe('?tab=installed&from=vereinos');
    expect(cards().sort()).toEqual(['imkerei', 'kasse']);
    expect(count()).toBe('2 von 5 Modulen');

    await click(chip('Alle'));
    expect(search()).toBe('?tab=installed');
    // Without a known origin a module shows under "All" only.
    expect(cards()).toContain('ohne');
    expect(cards()).toContain('hand');
    expect(main().querySelector('[data-origin-count]')).toBeNull();
  });

  it.each(['manual', 'unknown'])('does not list a module of origin %s under VereinOS', async (origin) => {
    setup([module('imkerei', PROJECT), module('kasse', { publisher: 'vereinos', origin }), module('acme-lager', { publisher: 'acme', origin: 'publisher' })]);
    await open();
    expect(cards()).toHaveLength(3);
    await click(chip('VereinOS'));
    expect(cards()).toEqual(['imkerei']);
  });

  it('filters the catalog in "Add" with its own origins; the tab count stays unfiltered', async () => {
    setup();
    await open('?tab=add');
    expect(chips().map((c) => norm(c.textContent))).toEqual(['Alle', 'VereinOS', 'acme', 'zebra']);
    await click(chip('acme'));
    expect(search()).toBe('?tab=add&from=acme');
    expect(catalogCards()).toEqual(['acme-boot']);
    expect(count()).toBe('1 von 4 Modulen');
    expect(norm(tab('add').textContent)).toBe('Hinzufügen (4)');
    await click(chip('Alle'));
    expect(search()).toBe('?tab=add');
    expect(catalogCards()).toHaveLength(4);
  });

  it('opens filtered from the address', async () => {
    setup();
    await open('?tab=add&from=acme');
    expect(pressed()).toEqual(['acme']);
    expect(catalogCards()).toEqual(['acme-boot']);
  });

  it.each([
    ['an unknown publisher', '?tab=add&from=unbekannt'],
    ['no publisher name', '?tab=add&from=VEREINOS'],
    ['a publisher without modules in the tab', '?tab=installed&from=zebra'],
  ])('shows everything with "All" for %s and leaves the address alone', async (_, query) => {
    setup();
    await open(query);
    expect(pressed()).toEqual(['Alle']);
    expect(main().querySelector('[data-origin-count]')).toBeNull();
    expect(search()).toBe(query);
  });

  it('ignores from in "Updates"', async () => {
    setup();
    await open('?tab=updates&from=acme');
    expect(group()).toBeNull();
    expect(main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab')).toBe('updates');
  });

  it('shows no chips with a single origin; an unknown origin does not count', async () => {
    setup(
      [module('imkerei'), module('ohne')],
      [entry('imkerei', 'vereinos', true), entry('spenden', 'vereinos', false)],
    );
    await open('?from=vereinos');
    expect(group()).toBeNull();
    expect(cards()).toHaveLength(2);
    await click(tab('add'));
    expect(group()).toBeNull();
  });

  it('adds nothing to the history when "All" is chosen again', async () => {
    setup();
    await open('?tab=add');
    await click(chip('acme'));
    await click(chip('Alle'));
    await click(chip('Alle'));
    expect(search()).toBe('?tab=add');
    await click(document.querySelector('[data-back]'));
    expect(search()).toBe('?tab=add&from=acme');
  });

  it('drops the filter with a change of tab and brings it back with Back', async () => {
    setup();
    await open();
    await click(chip('acme'));
    await click(tab('add'));
    expect(search()).toBe('?tab=add');
    expect(pressed()).toEqual(['Alle']);
    await click(document.querySelector('[data-back]'));
    expect(search()).toBe('?tab=installed&from=acme');
    expect(pressed()).toEqual(['acme']);
    expect(cards()).toEqual(['acme-lager']);
    await click(document.querySelector('[data-back]'));
    expect(search()).toBe('');
    expect(pressed()).toEqual(['Alle']);
  });
});

describe('originsOf and activeOrigin', () => {
  it('puts VereinOS first, the others by name, each once, without unknown ones', () => {
    expect(originsOf(['zebra', null, 'acme', 'vereinos', undefined, 'acme', 'VEREINOS', 'vereinos-x'])).toEqual(['vereinos', 'acme', 'zebra']);
  });
  it.each<[string | null, string[], string | null]>([
    ['acme', ['vereinos', 'acme'], 'acme'],
    ['zebra', ['vereinos', 'acme'], null],
    [null, ['vereinos', 'acme'], null],
    ['vereinos', ['vereinos'], null],
  ])('%s among %j is %s', (asked, origins, want) => {
    expect(activeOrigin(asked, origins)).toBe(want);
  });
});
