import { describe, expect, it } from 'vitest';
import {
  calls,
  click,
  expectForbidden,
  flush,
  jsonResponse,
  renderApp,
  rightsOnly,
  stubApi,
} from '@/test/render';
import { toOverview } from '@/lib/modules';

const PATH = '/verwaltung/module';
const API = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';

const IMKEREI = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 },
};
const KASSE = {
  id: 'kasse',
  name: { en: 'Till' },
  version: '2026.10.1',
  managed: true,
  installed_at: '2026-10-24T10:00:00Z',
  state: 'stopped',
  sign_in: false,
  disturbed: false,
  resources: { memory_limit_mb: 640, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
};
const TERMINE = {
  id: 'termine',
  name: {},
  version: '',
  managed: false,
  installed_at: null,
  state: 'unknown',
  sign_in: true,
  disturbed: false,
  resources: null,
};

/** A catalog entry of module id; ingress: it has a surface of its own. */
const entry = (id: string, ingress: boolean) => ({
  id,
  name: { en: id },
  version: '2026.10.1',
  database: 'sqlite',
  egress: false,
  ingress,
  resources: { memory_mb: 256, cpu: 0.5 },
  permissions: [],
  installed: true,
  publisher: 'vereinos',
  manifest_sha256: 'c'.repeat(64),
  installed_version: '2026.10.1',
  update_available: false,
  consent: [],
  image: `codeberg.org/oerm/vereinos-${id}`,
  ingress_path: ingress ? '/' : '',
  unsupported: [],
  previous: { version: '2026.10.1', image: `codeberg.org/oerm/vereinos-${id}`, egress: false, ingress_path: ingress ? '/' : '', permissions: [] },
});
const CATALOG_BODY = { modules: [entry('kasse', true), entry('imkerei', true)] };

const main = () => document.querySelector('main')!;
const card = (id: string) => main().querySelector<HTMLElement>(`article[data-module="${id}"]`);
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();

function setup(answers: (() => Response)[], rights?: unknown, catalog: () => Response = () => jsonResponse(CATALOG_BODY)) {
  let n = 0;
  return stubApi({
    rights,
    routes: { [API]: () => answers[Math.min(n++, answers.length - 1)]!(), [CATALOG]: catalog },
  });
}

async function open(language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path: PATH, settings: { scheme: 'system', language } });
  await flush();
  return app;
}

describe('module overview', () => {
  it('shows each module as a compact card: name, state, short description, at most one hint, "Open"', async () => {
    setup([() => jsonResponse({ supervisor: 'ok', modules: [KASSE, IMKEREI, { ...TERMINE, url: 'javascript:alert(1)' }] })]);
    await open();
    expect(main().querySelector('h1')?.textContent).toBe('Module');
    expect(norm(main().querySelector('header p')?.textContent)).toBe('Hier fügst du Module für euren Verein hinzu und hältst sie aktuell.');
    // Sorted by the name in the language of the UI: Imkerei, termine, Till.
    expect([...main().querySelectorAll('article h2')].map((h) => h.textContent)).toEqual(['Imkerei', 'termine', 'Till']);

    const imk = card('imkerei')!;
    const chip = imk.querySelector('[data-state]')!;
    expect(chip.getAttribute('data-state')).toBe('running');
    expect(chip.textContent).toBe('läuft');
    expect(chip.querySelector('svg')).not.toBeNull();
    // The short description of an own module comes from the texts of the UI.
    expect(imk.querySelector('[data-summary]')?.textContent).toBe(
      'Bienenstände, Völker und Durchsichten festhalten – mit Aufgaben, Behandlungen und Honigverkauf.',
    );
    // The installed version is on the card; memory, CPU and date are on the page of the module.
    expect(imk.querySelector('[data-version]')?.textContent).toBe('Version 2026.10.0');
    expect(imk.querySelector('[data-memory], [data-cpu], [role="progressbar"]')).toBeNull();
    expect(imk.textContent?.replace('Version 2026.10.0', '')).not.toContain('2026');
    expect(imk.querySelector('[data-hint]')).toBeNull();
    // VereinOS needs no mark.
    expect(imk.querySelector('[data-third-party]')).toBeNull();
    const link = imk.querySelector('a[target="_blank"]:not([href^="/hilfe"])')!;
    expect(link.getAttribute('href')).toBe('https://imkerei-k7m2qx9a.verein.example/');
    expect(link.getAttribute('rel')).toBe('noopener noreferrer');
    expect(norm(link.textContent)).toBe('Öffnen (öffnet in neuem Tab)');

    const kasse = card('kasse')!;
    expect(kasse.querySelector('[data-state]')?.textContent).toBe('angehalten');
    // No text for a module of someone else: no line.
    expect(kasse.querySelector('[data-summary]')).toBeNull();
    expect(kasse.textContent).not.toContain('Öffnen');
    // Sign-in missing: text with a symbol and "Set up"; no restart, no commands.
    const missing = kasse.querySelector('[data-sign-in-missing]')!;
    expect(kasse.querySelectorAll('[data-hint]')).toHaveLength(1);
    expect(missing.textContent).toContain('Anmeldung nicht eingerichtet');
    expect(missing.querySelector('svg')).not.toBeNull();
    expect(norm(missing.querySelector('[data-set-up]')?.textContent)).toBe('Einrichten');
    expect(main().textContent).not.toContain('Neustart');
    expect(main().textContent).not.toContain('vos-core');
    expect(main().textContent).not.toContain('Supervisor');

    const termine = card('termine')!;
    expect(termine.querySelector('[data-state]')?.textContent).toBe('Zustand unbekannt');
    expect(termine.querySelector('[data-hint="unknown"]')?.textContent).toContain('Nicht über die Modulverwaltung installiert');
    // A javascript: address never becomes a link.
    expect(termine.querySelector('a[target="_blank"]:not([href^="/hilfe"])')).toBeNull();

    expect(main().querySelector('[data-banner]')).toBeNull();
    const help = [...main().querySelectorAll('a[href="/hilfe/module#zustaende"]')].at(-1)!;
    // A touch target of 48 px, not just the line of text.
    expect(help.className.split(' ')).toContain('min-h-12');
    expect(norm(main().querySelector('[role="status"]')?.textContent)).toMatch(/^Stand: \d{1,2}:\d{2} Uhr$/);
    // Refresh is an icon button; its tooltip says when the list was read.
    const refresh = main().querySelector('[data-refresh]')!;
    expect(refresh.getAttribute('aria-label')).toBe('Aktualisieren');
    const described = document.getElementById(refresh.getAttribute('aria-describedby')!)?.textContent;
    expect(described).toMatch(/^Lädt den Zustand der Module neu\. Letzter Stand: \d{1,2}:\d{2} Uhr\.$/);
  });

  it('points to the help instead of "Set up" without core.modules.manage', async () => {
    const mock = setup([() => jsonResponse({ supervisor: 'ok', modules: [KASSE] })], rightsOnly('core.system.read'));
    await open();
    expect(calls(mock)).not.toContain(CATALOG);
    const missing = card('kasse')!.querySelector('[data-sign-in-missing]')!;
    expect(missing.textContent).toContain('Anmeldung nicht eingerichtet');
    expect(missing.querySelector('[data-set-up]')).toBeNull();
    expect(missing.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module#nach-dem-installieren');
  });

  it('offers "Set up" only for a module whose catalog entry has a surface', async () => {
    const mock = setup(
      [() => jsonResponse({ supervisor: 'ok', modules: [KASSE, { ...IMKEREI, sign_in: false, url: undefined }] })],
      undefined,
      () => jsonResponse({ modules: [entry('kasse', true), entry('imkerei', false)] }),
    );
    await open();
    expect(calls(mock).filter((c) => c === CATALOG)).toHaveLength(1);
    expect(norm(card('kasse')!.querySelector('[data-set-up]')?.textContent)).toBe('Einrichten');
    expect(card('kasse')!.querySelector('a[href^="/hilfe"]')).toBeNull();
    // Without a surface "Set up" would do nothing: the help on the sign-in instead.
    const missing = card('imkerei')!.querySelector('[data-sign-in-missing]')!;
    expect(missing.querySelector('[data-set-up]')).toBeNull();
    const help = missing.querySelector('a')!;
    expect(help.getAttribute('href')).toBe('/hilfe/module#anmeldung');
    expect(norm(help.textContent)).toContain('Hilfe: Anmeldung einrichten');
  });

  it('keeps the help link, without an error, when the catalog cannot be read or lacks the module', async () => {
    setup([() => jsonResponse({ supervisor: 'ok', modules: [KASSE] })], undefined, () =>
      jsonResponse({ error: 'supervisor_unavailable' }, 503),
    );
    await open();
    let missing = card('kasse')!.querySelector('[data-sign-in-missing]')!;
    expect(missing.querySelector('[data-set-up]')).toBeNull();
    expect(missing.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module#nach-dem-installieren');
    expect(main().querySelector('[role="alert"]')).toBeNull();
    expect(main().querySelector('[data-refresh-failed]')).toBeNull();

    setup([() => jsonResponse({ supervisor: 'ok', modules: [KASSE] })], undefined, () =>
      jsonResponse({ modules: [entry('imkerei', true)] }),
    );
    const app = await open();
    missing = app.container.querySelector('article[data-module="kasse"] [data-sign-in-missing]')!;
    expect(missing.querySelector('[data-set-up]')).toBeNull();
    expect(missing.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module#nach-dem-installieren');
  });

  it('marks a disturbed module and a full memory', async () => {
    const full = { ...IMKEREI, disturbed: true, resources: { ...IMKEREI.resources, memory_used_bytes: 380 * 1024 * 1024 } };
    setup([() => jsonResponse({ supervisor: 'ok', modules: [full] })]);
    await open();
    const imk = card('imkerei')!;
    expect(imk.querySelector('[data-state]')?.textContent).toBe('gestört');
    expect(imk.querySelector('[data-hint="failing"]')?.textContent).toContain('Das Modul hat mehrmals nicht geantwortet.');
    await click(imk.querySelector('[data-menu]'));
    await click(imk.querySelector('[data-menu-item="details"]'));
    await flush();
    expect(main().querySelector('[data-technical] [role="progressbar"]')?.getAttribute('aria-valuenow')).toBe('99');
  });

  it('explains a supervisor that is not connected', async () => {
    setup([() => jsonResponse({ supervisor: 'off', modules: [TERMINE] })]);
    await open();
    const banner = main().querySelector('[data-banner="off"]')!;
    expect(banner.querySelector('h2')?.textContent).toBe('Modulverwaltung nicht verbunden');
    expect(banner.querySelector('a')?.getAttribute('href')).toBe('/hilfe/supervisor#pruefen');
    expect(card('termine')?.querySelector('[data-state]')?.textContent).toBe('Zustand unbekannt');
  });

  it('says when the state cannot be read right now', async () => {
    setup([() => jsonResponse({ supervisor: 'unavailable', modules: [] })]);
    await open();
    const banner = main().querySelector('[data-banner="unavailable"]')!;
    expect(banner.querySelector('h2')?.textContent).toBe('Zustand gerade nicht abrufbar');
    expect(main().querySelector('[data-empty]')?.textContent).toContain('Noch keine Module installiert.');
  });

  it('shows an empty state with help', async () => {
    setup([() => jsonResponse({ supervisor: 'ok', modules: [] })]);
    await open();
    const empty = main().querySelector('[data-empty]')!;
    expect(empty.textContent).toContain('Noch keine Module installiert.');
    expect(empty.querySelector('a')?.getAttribute('href')).toBe('/hilfe/supervisor#pruefen');
    // Adding is one tab away.
    await click(empty.querySelector('[data-to-add]'));
    expect(main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab')).toBe('add');
    expect(main().querySelector('[data-banner]')).toBeNull();
  });

  it('refreshes on request and keeps the list when that fails', async () => {
    const mock = setup([
      () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }),
      () => jsonResponse({ supervisor: 'ok', modules: [{ ...IMKEREI, state: 'stopped' }] }),
      () => jsonResponse({ error: 'internal' }, 500),
    ]);
    await open();
    expect(card('imkerei')?.querySelector('[data-state]')?.textContent).toBe('läuft');
    await click(main().querySelector('[data-refresh]'));
    await flush();
    expect(card('imkerei')?.querySelector('[data-state]')?.textContent).toBe('angehalten');
    await click(main().querySelector('[data-refresh]'));
    await flush();
    expect(main().querySelector('[data-refresh-failed]')?.textContent).toBe(
      'Aktualisieren hat nicht geklappt. Du siehst den Stand von vorher.',
    );
    expect(card('imkerei')?.querySelector('[data-state]')?.textContent).toBe('angehalten');
    expect(calls(mock).filter((c) => c === API)).toHaveLength(3);
  });

  it('offers to try again when the first load fails', async () => {
    setup([() => jsonResponse({ error: 'internal' }, 500), () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })]);
    await open();
    expect(main().querySelector('[role="alert"]')?.textContent).toContain('Die Module lassen sich gerade nicht laden.');
    await click([...main().querySelectorAll('button')].find((b) => b.textContent === 'Erneut versuchen')!);
    await flush();
    expect(card('imkerei')).not.toBeNull();
  });

  it('shows the missing right without asking the API', async () => {
    const mock = setup([() => jsonResponse({ supervisor: 'ok', modules: [] })], rightsOnly('core.club.write'));
    await open();
    expectForbidden(document.body as HTMLElement);
    expect(calls(mock)).not.toContain(API);
  });

  it('shows the missing right when the API answers 403', async () => {
    setup([() => jsonResponse({ error: 'forbidden' }, 403)]);
    await open();
    expectForbidden(document.body as HTMLElement);
  });

  it('is a tile on the start page of the administration, for core.system.read', async () => {
    setup([() => jsonResponse({ supervisor: 'ok', modules: [] })], rightsOnly('core.system.read'));
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    const tile = app.container.querySelector<HTMLAnchorElement>('main a[href="/verwaltung/module"]');
    expect(tile?.querySelector('.text-title-medium')?.textContent).toBe('Module');
    expect(tile?.textContent).toContain('Module für euren Verein hinzufügen und aktuell halten.');
  });

  it('has no tile without core.system.read', async () => {
    setup([() => jsonResponse({ supervisor: 'ok', modules: [] })], rightsOnly('core.members.read'));
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(app.container.querySelector('main a[href="/verwaltung/module"]')).toBeNull();
    expect(app.container.querySelector('main a[href="/verwaltung/personen"]')).not.toBeNull();
  });

  it('speaks English with locale numbers', async () => {
    setup([
      () =>
        jsonResponse({
          supervisor: 'ok',
          modules: [{ ...KASSE, state: 'running', resources: { ...KASSE.resources, memory_used_bytes: 1536 * 1024 * 1024, cpu_percent: 25 } }],
        }),
    ]);
    await open('en');
    const kasse = card('kasse')!;
    expect(kasse.querySelector('h2')?.textContent).toBe('Till');
    expect(kasse.querySelector('[data-state]')?.textContent).toBe('running');
    expect(kasse.textContent).toContain('Sign-in not set up');
    expect(kasse.textContent).toContain('Set up');
    await click(kasse.querySelector('[data-menu]'));
    await click(kasse.querySelector('[data-menu-item="details"]'));
    await flush();
    const tech = main().querySelector('[data-technical]')!;
    expect(norm(tech.querySelector('[data-tech="version"]')?.textContent)).toBe('Version2026.10.1');
    expect(norm(tech.querySelector('[data-tech="installed"]')?.textContent)).toBe('Installed onOctober 24, 2026');
    expect(norm(tech.querySelector('[data-memory]')?.textContent)).toBe('1,536 MB of 640 MB');
    expect(tech.querySelector('[role="progressbar"]')?.getAttribute('aria-valuenow')).toBe('100');
    expect(norm(tech.querySelector('[data-cpu]')?.textContent)).toBe('50% of 0.5 cores');
  });
});

describe('toOverview', () => {
  it('takes a valid answer and maps unknown states to "unknown"', () => {
    const o = toOverview({ supervisor: 'ok', modules: [{ ...IMKEREI, state: 'hibernating' }] });
    expect(o.modules[0]).toMatchObject({ id: 'imkerei', state: 'unknown', signIn: true, url: IMKEREI.url });
    expect(o.modules[0]?.resources?.memoryUsedBytes).toBe(120 * 1024 * 1024);
  });

  it.each([
    ['supervisor', { supervisor: 'maybe', modules: [] }],
    ['modules', { supervisor: 'ok', modules: {} }],
    ['id', { supervisor: 'ok', modules: [{ ...IMKEREI, id: 7 }] }],
    ['name', { supervisor: 'ok', modules: [{ ...IMKEREI, name: { de: 1 } }] }],
    ['installed_at', { supervisor: 'ok', modules: [{ ...IMKEREI, installed_at: 'gestern' }] }],
    ['negative memory', { supervisor: 'ok', modules: [{ ...IMKEREI, resources: { ...IMKEREI.resources, memory_used_bytes: -1 } }] }],
    ['cpu as text', { supervisor: 'ok', modules: [{ ...IMKEREI, resources: { ...IMKEREI.resources, cpu_percent: '3' } }] }],
    ['no resources', { supervisor: 'ok', modules: [{ ...IMKEREI, resources: undefined }] }],
  ])('refuses a bad %s', (_, body) => {
    expect(() => toOverview(body)).toThrow();
  });
});

describe('module overview translations', () => {
  for (const language of ['de', 'en'] as const) {
    it(`renders every text in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      const states = ['running', 'starting', 'stopped', 'failing', 'unknown'].map((state, i) => ({
        ...IMKEREI,
        id: `m${i}`,
        state,
        sign_in: i % 2 === 0,
        disturbed: i === 4,
      }));
      setup(
        [
          () => jsonResponse({ supervisor: 'ok', modules: [...states, KASSE, { ...TERMINE, id: 'solo' }] }),
          () => jsonResponse({ error: 'internal' }, 500),
        ],
        undefined,
        () => jsonResponse({ modules: [entry('kasse', true), entry('m1', false)] }),
      );
      const ok = await renderApp({ path: PATH, settings, i18nOptions });
      await flush();
      await click(ok.container.querySelector('[data-refresh]'));
      await flush();
      setup([() => jsonResponse({ supervisor: 'off', modules: [] })]);
      await renderApp({ path: PATH, settings, i18nOptions });
      await flush();
      setup([() => jsonResponse({ supervisor: 'unavailable', modules: [TERMINE] })]);
      await renderApp({ path: PATH, settings, i18nOptions });
      await flush();
      setup([() => jsonResponse({ error: 'internal' }, 500)]);
      const failed = await renderApp({ path: PATH, settings, i18nOptions });
      await flush();
      setup([() => jsonResponse({ supervisor: 'ok', modules: [] })], rightsOnly('core.system.read'));
      await renderApp({ path: '/verwaltung', settings, i18nOptions });
      await flush();

      expect(missing).toEqual([]);
      expect(ok.text()).toContain(language === 'de' ? 'gestört' : 'disturbed');
      expect(failed.text()).toContain(language === 'de' ? 'Die Module lassen sich' : 'The modules cannot be loaded');
    });
  }
});
