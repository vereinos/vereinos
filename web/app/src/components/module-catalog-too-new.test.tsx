import { describe, expect, it } from 'vitest';
import { flush, jsonResponse, renderApp, stubApi } from '@/test/render';
import { toTooNew } from '@/lib/modules';

const chat = {
  id: 'chat',
  name: { de: 'Chat', en: 'Chat' },
  version: '2026.11.8',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: [],
  installed: false,
  publisher: 'vereinos',
  manifest_sha256: 'c'.repeat(64),
  installed_version: '',
  update_available: false,
  consent: [],
  image: 'ghcr.io/vereinos/vereinos-chat',
  ingress_path: '/',
  unsupported: [],
  previous: null,
  role_hints: [],
  guest_rights: [],
  guest_right_names: {},
};

const TOO_NEW = [
  { id: 'zukunft', version: '2027.4.0', publisher: 'acme' },
  { id: 'funk', version: '2027.4.1', publisher: 'vereinos' },
];

async function open(language: 'de' | 'en', tooNew?: unknown, { modules = [chat], query = '', installed = [] as object[] } = {}) {
  stubApi({
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules: installed }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
      'GET /api/v1/modules/catalog': () => jsonResponse({ modules, ...(tooNew === undefined ? {} : { too_new: tooNew }) }),
    },
  });
  await renderApp({ path: '/verwaltung/module?tab=add' + query, settings: { scheme: 'system', language } });
  await flush();
  await flush();
  return document.querySelector('main')!;
}

const updateLink = (main: Element) => main.querySelector('[data-too-new-list] a[href="/hilfe/kern-update#einzelner-server"]')?.textContent;
const lines = (main: Element) => [...main.querySelectorAll('[data-too-new]')].map((li) => li.textContent);

describe('catalog entries that need a newer VereinOS', () => {
  it('get one line each in German', async () => {
    const main = await open('de', TOO_NEW);
    expect(lines(main)).toEqual([
      'zukunft 2027.4.0 von acme: Braucht eine neuere Version von VereinOS.',
      'funk 2027.4.1: Braucht eine neuere Version von VereinOS.',
    ]);
    expect(main.querySelector('[data-too-new-hint]')?.textContent).toBe(
      'Unter „Verwaltung → System“ siehst du, ob es ein Update für VereinOS gibt. Nach dem Update kannst du diese Module hinzufügen oder aktualisieren.',
    );
    expect(updateLink(main)).toContain('So aktualisierst du VereinOS');
    expect(main.querySelector('[data-catalog="chat"]')).not.toBeNull();
    expect(main.querySelector('[data-catalog="zukunft"]')).toBeNull();
    expect(main.querySelector('[data-add="zukunft"]')).toBeNull();
  });

  it('get one line each in English', async () => {
    const main = await open('en', TOO_NEW);
    expect(lines(main)).toEqual([
      'zukunft 2027.4.0 from acme: Needs a newer version of VereinOS.',
      'funk 2027.4.1: Needs a newer version of VereinOS.',
    ]);
    expect(main.querySelector('[data-too-new-hint]')?.textContent).toBe(
      '“Administration → System” shows whether there is an update for VereinOS. After the update you can add or update these modules.',
    );
    expect(updateLink(main)).toContain('How to update VereinOS');
  });

  it.each([
    ['de', 'Imkerei 2027.4.0: Braucht eine neuere Version von VereinOS.'],
    ['en', 'Beekeeping 2027.4.0: Needs a newer version of VereinOS.'],
  ] as const)('name an installed module, but not one of another publisher (%s)', async (language, line) => {
    const imkerei = {
      id: 'imkerei',
      name: { de: 'Imkerei', en: 'Beekeeping' },
      version: '2026.12.1',
      managed: true,
      publisher: 'vereinos',
      installed_at: '2026-10-23T10:00:00Z',
      state: 'running',
      sign_in: true,
      url: null,
      disturbed: false,
      resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 0, cpu_percent: 0 },
    };
    const tooNew = ['vereinos', 'acme'].map((publisher) => ({ id: 'imkerei', version: '2027.4.0', publisher }));
    const main = await open(language, tooNew, { installed: [imkerei] });
    expect(lines(main)[0]).toBe(line);
    expect(lines(main)[1]).toMatch(/^imkerei 2027\.4\.0 (von|from) acme:/);
  });

  it('do not let "all installed" stand above them', async () => {
    const main = await open('de', TOO_NEW, { modules: [] });
    expect(main.querySelector('[data-catalog-empty]')?.textContent).toBe('Zurzeit gibt es kein weiteres Modul zum Hinzufügen.');
    expect(lines(main)).toHaveLength(2);
  });

  it('leave "all installed" as it is without them', async () => {
    const without = await open('de', [], { modules: [] });
    expect(without.querySelector('[data-catalog-empty]')?.textContent).toBe('Alle Module aus dem Katalog sind schon installiert.');
  });

  it('follow the filter by publisher', async () => {
    const lager = { ...chat, id: 'lager', name: { de: 'Lager', en: 'Storage' }, publisher: 'acme' };
    const main = await open('de', TOO_NEW, { modules: [chat, lager], query: '&from=acme' });
    expect(lines(main)).toEqual(['zukunft 2027.4.0 von acme: Braucht eine neuere Version von VereinOS.']);
  });

  it.each(['de', 'en'] as const)('are not there with an older core, which sends none (%s)', async (language) => {
    const main = await open(language);
    expect(main.querySelector('[data-too-new-list]')).toBeNull();
    expect(main.querySelector('a[href^="/hilfe/kern-update"]')).toBeNull();
    expect(main.querySelector('[data-catalog="chat"]')).not.toBeNull();
  });
});

describe('toTooNew', () => {
  it('leaves out malformed entries', () => {
    expect(
      toTooNew({
        too_new: [
          ...TOO_NEW,
          { id: 'x', version: '1', publisher: 'vereinos-beta' },
          { id: 3, version: '2027.4.0', publisher: 'acme' },
          null,
        ],
      }),
    ).toEqual(TOO_NEW);
    expect(toTooNew({ modules: [] })).toEqual([]);
    expect(toTooNew({ too_new: {} })).toEqual([]);
  });
});
