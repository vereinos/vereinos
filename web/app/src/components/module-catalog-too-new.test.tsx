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

async function open(language: 'de' | 'en', tooNew?: unknown) {
  stubApi({
    routes: {
      'GET /api/v1/modules': () => jsonResponse({ supervisor: 'ok', modules: [] }),
      'GET /api/v1/modules/jobs': () => jsonResponse({ jobs: [] }),
      'GET /api/v1/modules/catalog': () => jsonResponse({ modules: [chat], ...(tooNew === undefined ? {} : { too_new: tooNew }) }),
    },
  });
  await renderApp({ path: '/verwaltung/module?tab=add', settings: { scheme: 'system', language } });
  await flush();
  await flush();
  return document.querySelector('main')!;
}

const lines = (main: Element) => [...main.querySelectorAll('[data-too-new]')].map((li) => li.textContent);

describe('catalog entries that need a newer VereinOS', () => {
  it('get one line each in German', async () => {
    const main = await open('de', TOO_NEW);
    expect(lines(main)).toEqual([
      'zukunft 2027.4.0: Braucht eine neuere Version von VereinOS.',
      'funk 2027.4.1: Braucht eine neuere Version von VereinOS.',
    ]);
    expect(main.querySelector('[data-catalog="chat"]')).not.toBeNull();
    expect(main.querySelector('[data-catalog="zukunft"]')).toBeNull();
    expect(main.querySelector('[data-add="zukunft"]')).toBeNull();
  });

  it('get one line each in English', async () => {
    const main = await open('en', TOO_NEW);
    expect(lines(main)).toEqual([
      'zukunft 2027.4.0: Needs a newer version of VereinOS.',
      'funk 2027.4.1: Needs a newer version of VereinOS.',
    ]);
  });

  it('are not there with an older core, which sends none', async () => {
    const main = await open('de');
    expect(main.querySelector('[data-too-new-list]')).toBeNull();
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
