import { describe, expect, it } from 'vitest';
import { click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';

const PATH = '/verwaltung/module';
const SHA = 'b'.repeat(64);

const entry = (over: Record<string, unknown> = {}) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.12.0',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: ['core.members.read'],
  installed: false,
  publisher: 'vereinos',
  manifest_sha256: SHA,
  installed_version: '',
  update_available: false,
  consent: [],
  image: 'ghcr.io/vereinos/vereinos-imkerei',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: [],
  browser_origins: ['https://tile.openstreetmap.org', 'https://nominatim.openstreetmap.org'],
  ...over,
});

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const openDialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).at(-1);

async function openAdd(language: 'de' | 'en', modules: unknown[]) {
  stubApi({
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules: [] }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
      'GET /api/v1/modules/catalog': () => jsonResponse({ modules }),
    },
  });
  await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language } });
  await flush();
  await click(main().querySelector('[data-add]'));
  await flush();
  return openDialog()!;
}

describe('network access and browser origins when adding a module', () => {
  it('names the origins with what they learn, before the consent', async () => {
    const dialog = await openAdd('de', [entry()]);
    const step = dialog.querySelector('[data-install-consent="imkerei"]')!;
    expect(norm(step.querySelector('[data-origins="install"]')?.previousElementSibling?.textContent)).toBe(
      'Die Oberfläche lädt im Browser Inhalte von:',
    );
    const codes = [...step.querySelectorAll('[data-origins="install"] code')];
    expect(codes.map((c) => c.textContent)).toEqual(['https://tile.openstreetmap.org', 'https://nominatim.openstreetmap.org']);
    // Addresses to agree to: text, untranslated, never links.
    expect(codes.every((c) => c.getAttribute('translate') === 'no')).toBe(true);
    expect(step.querySelector('[data-origins="install"] a')).toBeNull();
    expect(norm(step.querySelector('[data-origins-privacy]')?.textContent)).toBe(
      'Diese Adressen erfahren dabei etwas über die Nutzer, etwa die IP-Adresse oder Suchbegriffe.',
    );
    // No line for network access the module does not have.
    expect(step.querySelector('[data-wizard-egress]')).toBeNull();
  });

  it('names network access, and no origins for a module without', async () => {
    const dialog = await openAdd('en', [entry({ egress: true, browser_origins: [] })]);
    const step = dialog.querySelector('[data-install-consent="imkerei"]')!;
    expect(norm(step.querySelector('[data-wizard-egress]')?.textContent)).toBe('May reach the internet and your own network.');
    expect(step.querySelector('[data-origins]')).toBeNull();
    expect(step.querySelector('[data-origins-privacy]')).toBeNull();
  });
});

const INSTALLED = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.7',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 64, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
  update: '',
};

const installed = (previous: Record<string, unknown>) =>
  entry({
    installed: true,
    installed_version: '2026.11.7',
    previous: { version: '2026.11.7', egress: false, ingress_path: '/', permissions: ['core.members.read'], ...previous },
  });

async function openDetail(catalogEntry: unknown) {
  stubApi({
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules: [INSTALLED] }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
      'GET /api/v1/modules/catalog': () => jsonResponse({ modules: [catalogEntry] }),
    },
  });
  await renderApp({ path: `${PATH}/imkerei`, settings: { scheme: 'system', language: 'de' } });
  await flush();
  return main().querySelector('details[data-technical]')!;
}

describe('network access and browser origins on the page of a module', () => {
  it('says that only the program on the server has no network, and names the origins of the installed version', async () => {
    const tech = await openDetail(installed({ image: 'ghcr.io/vereinos/vereinos-imkerei', browser_origins: ['https://tile.openstreetmap.org'] }));
    expect(norm(tech.querySelector('[data-tech="egress"] dd')?.textContent)).toBe(
      'Das Programm auf dem Server darf weder ins Internet noch ins eigene Netz',
    );
    expect([...tech.querySelectorAll('[data-tech="browser-origins"] code')].map((c) => c.textContent)).toEqual(['https://tile.openstreetmap.org']);
  });

  it('leaves the origins out when the manifest of the installed version is unknown', async () => {
    const tech = await openDetail(installed({ image: '' }));
    expect(tech.querySelector('[data-tech="egress"]')).not.toBeNull();
    expect(tech.querySelector('[data-tech="browser-origins"]')).toBeNull();
  });
});
