import { act } from 'react';
import { MemoryRouter, useNavigate } from 'react-router';
import { describe, expect, it } from 'vitest';
import { calls, click, expectForbidden, flush, jsonResponse, render, renderApp, rightsOnly, stubApi, unmountAll } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { cardHint } from '@/components/module-card';
import { elapsed } from '@/components/module-job-bar';
import { toModule, type ModuleInfo } from '@/lib/modules';
import { useModuleTab } from '@/pages/admin-modules';

const PATH = '/verwaltung/module';
const OVERVIEW = 'GET /api/v1/modules';
const CATALOG = 'GET /api/v1/modules/catalog';
const JOBS = 'GET /api/v1/modules/jobs';

const IMKEREI = {
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  publisher: 'vereinos',
  origin: 'project',
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 },
};
const ACME = { ...IMKEREI, id: 'acme-lager', name: { de: 'Lager' }, url: null, installed_at: '2026-10-24T10:00:00Z' };

const entry = (id: string, over: Record<string, unknown> = {}) => ({
  id,
  name: { de: id === 'imkerei' ? 'Imkerei' : id === 'spenden' ? 'Spenden' : 'Lager' },
  version: '2026.10.0',
  database: 'postgres',
  egress: true,
  ingress: true,
  resources: { memory_mb: 384, cpu: 1 },
  permissions: ['core.members.read'],
  installed: true,
  publisher: 'vereinos',
  manifest_sha256: 'b'.repeat(64),
  installed_version: '2026.10.0',
  update_available: false,
  consent: [],
  image: `ghcr.io/vereinos/vereinos-${id}`,
  ingress_path: '/',
  unsupported: [],
  previous: { version: '2026.10.0', image: `ghcr.io/vereinos/vereinos-${id}`, egress: true, ingress_path: '/', permissions: ['core.members.read'] },
  role_hints: [
    { role: 'imker', name: { de: 'Imker' }, rights: ['imkerei.read'], right_names: {}, state: 'create', missing: ['imkerei.read'], role_name: '', role_rights: [], holders: 0, allowed: true, reason: '' },
  ],
  ...over,
});
const SPENDEN = entry('spenden', { installed: false, installed_version: '', previous: null, role_hints: [] });
const CATALOG_BODY = {
  modules: [
    entry('imkerei', { update_available: true, version: '2026.11.0', installed_version: '2026.10.0' }),
    entry('acme-lager', {
      publisher: 'acme',
      browser_origins: ['https://neu.example.org'],
      previous: {
        version: '2026.10.0',
        image: 'ghcr.io/vereinos/vereinos-acme-lager',
        egress: true,
        ingress_path: '/',
        permissions: ['core.members.read'],
        browser_origins: ['https://tiles.example.org', 'https://geo.example.org'],
      },
    }),
    SPENDEN,
  ],
};

const main = () => document.querySelector('main')!;
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const tabs = () => [...main().querySelectorAll<HTMLElement>('[role="tab"]')];
const selected = () => main().querySelector('[role="tab"][aria-selected="true"]')?.getAttribute('data-tab');

function setup(rights?: unknown, overview: unknown = { supervisor: 'ok', modules: [IMKEREI, ACME] }) {
  return stubApi({
    rights,
    routes: {
      [OVERVIEW]: () => jsonResponse(overview),
      [CATALOG]: () => jsonResponse(CATALOG_BODY),
      [JOBS]: () => jsonResponse({ jobs: [] }),
    },
  });
}

async function open(path = PATH, language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path, settings: { scheme: 'system', language } });
  await flush();
  await flush();
  return app;
}

async function key(el: Element, k: string) {
  await act(async () => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
  });
}

describe('tabs of the module page', () => {
  it('has four tabs with counts and a badge for updates; ?tab= picks one, an unknown value the first', async () => {
    setup();
    await open();
    expect(main().querySelector('[role="tablist"]')).not.toBeNull();
    expect(tabs().map((t) => norm(t.textContent))).toEqual(['Installiert (2)', 'Hinzufügen (1)', 'Updates 1', 'Anbieter']);
    const badge = tabs()[2]!.querySelector('[data-updates-badge]')!;
    expect(badge.textContent).toBe('1');
    expect(badge.getAttribute('aria-hidden')).toBe('true');
    expect(tabs()[2]!.getAttribute('aria-label')).toBe('Updates, 1 verfügbar');
    expect(selected()).toBe('installed');
    // One tab stop; the panel is labelled by its tab.
    expect(tabs().map((t) => t.tabIndex)).toEqual([0, -1, -1, -1]);
    const panel = main().querySelector('[role="tabpanel"]')!;
    expect(panel.getAttribute('aria-labelledby')).toBe(tabs()[0]!.id);
    expect(tabs()[0]!.getAttribute('aria-controls')).toBe(panel.id);

    unmountAll();
    setup();
    await open(`${PATH}?tab=updates`);
    expect(selected()).toBe('updates');
    unmountAll();
    setup();
    await open(`${PATH}?tab=reiter`);
    expect(selected()).toBe('installed');
    expect(main().querySelector('article[data-module="imkerei"]')).not.toBeNull();
  });

  it('moves with the arrow keys, Home and End, around the ends, and takes the focus along', async () => {
    setup();
    await open();
    tabs()[0]!.focus();
    await key(tabs()[0]!, 'ArrowRight');
    expect(selected()).toBe('add');
    expect(document.activeElement).toBe(tabs()[1]);
    expect(main().querySelector('[data-catalog="spenden"]')).not.toBeNull();
    await key(tabs()[1]!, 'ArrowRight');
    expect(selected()).toBe('updates');
    await key(tabs()[2]!, 'ArrowRight');
    expect(selected()).toBe('publishers');
    await key(tabs()[3]!, 'ArrowRight');
    expect(selected()).toBe('installed');
    await key(tabs()[0]!, 'ArrowLeft');
    expect(selected()).toBe('publishers');
    await key(tabs()[3]!, 'Home');
    expect(selected()).toBe('installed');
    await key(tabs()[0]!, 'End');
    expect(selected()).toBe('publishers');
  });

  it('keeps the tab in the address, so Back brings the previous one back', async () => {
    function Probe() {
      const [tab, select] = useModuleTab();
      const navigate = useNavigate();
      return (
        <>
          <span data-probe="">{tab}</span>
          <button type="button" data-select="" onClick={() => select('updates')} />
          <button type="button" data-back="" onClick={() => void navigate(-1)} />
        </>
      );
    }
    const app = await render(
      <MemoryRouter initialEntries={['/verwaltung/module?tab=add']}>
        <Probe />
      </MemoryRouter>,
    );
    const probe = () => app.container.querySelector('[data-probe]')?.textContent;
    expect(probe()).toBe('add');
    await click(app.container.querySelector('[data-select]'));
    expect(probe()).toBe('updates');
    await click(app.container.querySelector('[data-back]'));
    expect(probe()).toBe('add');
  });

  it('lists the updates with "View" and says when everything is up to date', async () => {
    setup();
    await open(`${PATH}?tab=updates`);
    const item = main().querySelector('[data-update-item="imkerei"]')!;
    expect(norm(item.textContent)).toContain('Version 2026.10.0 → 2026.11.0');
    await click(item.querySelector('[data-update-view]'));
    await flush();
    const dialog = [...document.querySelectorAll('dialog')].find((d) => d.open)!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Imkerei aktualisieren');
    // "Not now" puts it aside, folded away.
    await click([...dialog.querySelectorAll('button')].find((b) => norm(b.textContent) === 'Jetzt nicht')!);
    await flush();
    expect(main().querySelector('[data-updates-none]')?.textContent).toBe('Alles ist aktuell.');
    const aside = main().querySelector<HTMLDetailsElement>('details[data-put-aside]')!;
    expect(aside.open).toBe(false);
    expect(norm(aside.querySelector('summary')?.textContent)).toBe('Zurückgestellt (1)');
    expect(aside.querySelector('[data-update-item="imkerei"]')).not.toBeNull();
    expect(document.activeElement).toBe(aside.querySelector('summary'));
    expect(norm(tabs()[2]!.textContent)).toBe('Updates');
    expect(tabs()[2]!.querySelector('[data-updates-badge]')).toBeNull();
    expect(tabs()[2]!.hasAttribute('aria-label')).toBe(false);
    localStorage.clear();
  });

  it('shows the catalog in the tab "Add" with short description, trust and details to fold out', async () => {
    setup();
    await open(`${PATH}?tab=add`);
    const card = main().querySelector('[data-catalog="spenden"]')!;
    expect(card.querySelector('h2')?.textContent).toBe('Spenden');
    expect(card.querySelector('[data-summary]')?.textContent).toBe(
      'Spenden an den Verein erfassen und Zuwendungsbestätigungen für das Finanzamt ausstellen.',
    );
    expect(norm(card.querySelector('[data-publisher="vereinos"]')?.textContent)).toBe('Von VereinOS');
    expect(norm(card.querySelector('[data-add]')?.textContent)).toBe('Hinzufügen');
    const details = card.querySelector<HTMLDetailsElement>('details[data-catalog-details]')!;
    expect(details.open).toBe(false);
    expect(norm(details.textContent)).toContain('Eigene Datenbank (PostgreSQL)');
    expect(norm(details.textContent)).toContain('Darf ins Internet und ins eigene Netz');
  });

  describe('newer versions that need a newer VereinOS', () => {
    const upToDate = { modules: [entry('imkerei')] };
    const showUpdates = async (tooNew: unknown[], { language = 'de' as 'de' | 'en', body = upToDate as object, installed = IMKEREI as object } = {}) => {
      stubApi({
        routes: {
          [OVERVIEW]: () => jsonResponse({ supervisor: 'ok', modules: [installed].flat() }),
          [CATALOG]: () => jsonResponse({ ...body, too_new: tooNew }),
          [JOBS]: () => jsonResponse({ jobs: [] }),
        },
      });
      await open(`${PATH}?tab=updates`, language);
      return [...main().querySelectorAll('[data-update-too-new]')];
    };
    const newer = { id: 'imkerei', version: '2027.4.0', publisher: 'vereinos' };

    it.each([
      ['de', 'Für Imkerei gibt es Version 2027.4.0. Sie braucht eine neuere Version von VereinOS.', 'So aktualisierst du VereinOS'],
      ['en', 'Version 2027.4.0 of Beekeeping is available. It needs a newer version of VereinOS.', 'How to update VereinOS'],
    ] as const)('names an installed module with the way to update VereinOS (%s)', async (language, text, link) => {
      const named = { modules: [entry('imkerei', { name: { de: 'Imkerei', en: 'Beekeeping' } })] };
      const rows = await showUpdates([{ ...newer, version: '2027.1.0' }, newer], { language, body: named });
      expect(rows).toHaveLength(1);
      expect(rows[0]!.textContent).toBe(text);
      expect(main().querySelector('a[href="/hilfe/kern-update#einzelner-server"]')?.textContent).toContain(link);
      expect(main().querySelector('[data-updates-none]')).toBeNull();
      expect(tabs()[2]!.querySelector('[data-updates-badge]')).toBeNull();
    });

    it.each([
      ['a module that is not installed', { ...newer, id: 'zukunft' }],
      ['another publisher', { ...newer, publisher: 'acme' }],
      ['the installed version', { ...newer, version: IMKEREI.version }],
      ['an older version', { ...newer, version: '2026.9.0' }],
    ])('says nothing about %s', async (_, m) => {
      expect(await showUpdates([m])).toHaveLength(0);
      expect(main().querySelector('[data-updates-none]')?.textContent).toBe('Alles ist aktuell.');
    });

    it('says nothing about a module without a publisher', async () => {
      const byHand = { ...IMKEREI, publisher: '' };
      expect(await showUpdates([{ ...newer, publisher: '' }], { installed: byHand })).toHaveLength(0);
    });

    it('links once to the way to update VereinOS below several modules', async () => {
      const chat = { ...IMKEREI, id: 'chat' };
      expect(await showUpdates([newer, { ...newer, id: 'chat' }], { installed: [IMKEREI, chat] })).toHaveLength(2);
      expect(main().querySelectorAll('a[href="/hilfe/kern-update#einzelner-server"]')).toHaveLength(1);
    });

    it('stands next to an update that can be installed now', async () => {
      expect(await showUpdates([newer], { body: CATALOG_BODY })).toHaveLength(1);
      expect(main().querySelector('[data-update-item="imkerei"]')).not.toBeNull();
    });
  });

  it('lets a phone read the catalog and the updates, with a short sentence instead of the buttons', async () => {
    setDevice(PHONE);
    const mock = setup();
    await open(`${PATH}?tab=add`);
    expect(main().querySelectorAll('[data-desktop-only="modules"]')).toHaveLength(1);
    expect(main().querySelector('[data-desktop-only-line]')).not.toBeNull();
    expect(main().querySelector('section[data-desktop-only]')).toBeNull();
    const card = main().querySelector('[data-catalog="spenden"]')!;
    expect(card.querySelector('[data-add]')).toBeNull();
    expect(card.querySelector('[data-phone-note]')?.textContent).toBe('Hinzufügen geht am Computer.');
    await click(tabs()[2]!);
    expect(main().querySelector('[data-update-item="imkerei"]')).not.toBeNull();
    expect(main().querySelector('[data-update-view]')).toBeNull();
    expect(main().querySelector('[data-phone-note]')?.textContent).toBe('Aktualisieren geht am Computer.');
    await click(tabs()[0]!);
    const imk = main().querySelector('article[data-module="imkerei"]')!;
    expect(imk.querySelector('[data-update]')).toBeNull();
    // Details only; the care waits for a computer.
    await click(imk.querySelector('[data-menu]'));
    expect([...imk.querySelectorAll('[role="menuitem"]')].map((i) => i.getAttribute('data-menu-item'))).toEqual(['details']);
    expect(calls(mock).filter((c) => !c.startsWith('GET'))).toEqual([]);
  });

  it('says why the catalog is missing without the right', async () => {
    const mock = setup(rightsOnly('core.system.read'));
    await open(`${PATH}?tab=add`);
    expect(main().querySelector('[data-catalog-none="right"]')).not.toBeNull();
    expect(calls(mock)).not.toContain(CATALOG);
    expect(norm(tabs()[1]!.textContent)).toBe('Hinzufügen');
  });
});

describe('hint line of a card', () => {
  const base = toModule(IMKEREI);
  const m = (over: Partial<ModuleInfo>): ModuleInfo => ({ ...base, ...over });
  it.each<[string, ModuleInfo, boolean, ReturnType<typeof cardHint>]>([
    ['nothing to do', m({}), false, null],
    ['disturbed before all', m({ disturbed: true, signIn: false, update: 'updating' }), true, 'failing'],
    ['failing', m({ state: 'failing' }), false, 'failing'],
    ['state unknown before sign-in', m({ state: 'unknown', signIn: false }), true, 'unknown'],
    ['sign-in before update', m({ signIn: false }), true, 'signIn'],
    ['update before settings', m({ setup: { state: 'open', url: '/x', allowed: true } }), true, 'update'],
    ['settings open', m({ setup: { state: 'open', url: '/x', allowed: true } }), false, 'setup'],
    ['settings later', m({ setup: { state: 'later', url: '/x', allowed: true } }), false, 'setup'],
    ['settings done', m({ setup: { state: 'done', url: '/x', allowed: true } }), false, null],
    ['settings before unfinished update', m({ setup: { state: 'later', url: '/x', allowed: true }, update: 'updating' }), false, 'setup'],
    ['unfinished update', m({ update: 'updating' }), false, 'unfinished'],
    ['restore pending', m({ update: 'restore_pending' }), false, 'unfinished'],
    ['starting needs nothing', m({ state: 'starting' }), false, null],
  ])('%s', (_, module, offer, want) => {
    expect(cardHint(module, offer)).toBe(want);
  });

  it('shows at most one hint, with "To the update" for an offer', async () => {
    setup(undefined, { supervisor: 'ok', modules: [{ ...IMKEREI, setup: { state: 'open', url: 'https://verein.example/m/imkerei/setup', allowed: true } }] });
    await open();
    const card = main().querySelector('article[data-module="imkerei"]')!;
    expect([...card.querySelectorAll('[data-hint]')].map((h) => h.getAttribute('data-hint'))).toEqual(['update']);
    expect(norm(card.querySelector('[data-hint="update"]')?.textContent)).toContain('Update auf 2026.11.0 verfügbar');
    expect(norm(card.querySelector('[data-update]')?.textContent)).toBe('Zum Update');
    // "Settings" stays a button of its own.
    expect(norm(card.querySelector('a[data-setup="open"]')?.textContent)).toBe('Einstellungen');
  });

  it('marks a module not from VereinOS and offers Details, Back up, Stop, Update and Remove in the menu', async () => {
    setup();
    await open();
    const acme = main().querySelector('article[data-module="acme-lager"]')!;
    expect(norm(acme.querySelector('[data-third-party]')?.textContent)).toBe('Nicht von VereinOS');
    expect(main().querySelector('article[data-module="imkerei"] [data-third-party]')).toBeNull();
    const imk = main().querySelector('article[data-module="imkerei"]')!;
    // The name leads to the page of the module as well.
    const name = imk.querySelector('h2 a[data-detail-link]')!;
    expect(name.textContent).toBe('Imkerei');
    expect(name.getAttribute('href')).toBe(`${PATH}/imkerei`);
    expect(imk.getAttribute('aria-labelledby')).toBe(imk.querySelector('h2')?.id);
    await click(imk.querySelector('[data-menu]'));
    expect([...imk.querySelectorAll('[role="menuitem"]')].map((i) => norm(i.textContent))).toEqual([
      'Details',
      'Sichern',
      'Anhalten',
      'Auf 2026.11.0 aktualisieren',
      'Entfernen',
    ]);
  });
});

describe('page of a module', () => {
  it('shows head, what it may do, roles, care and the technical details closed', async () => {
    setup();
    await open(`${PATH}/imkerei`);
    expect(main().querySelector('h1')?.textContent).toBe('Imkerei');
    expect(main().querySelector('a[data-back]')?.getAttribute('href')).toBe(PATH);
    expect(norm(main().querySelector('a[data-back]')?.textContent)).toBe('Module');
    const page = main().querySelector('[data-module-detail="imkerei"]')!;
    // Named by its h1 alone; the refresh button stands in the head beside it.
    expect(page.getAttribute('aria-labelledby')).toBe(main().querySelector('h1')?.id);
    expect(page.querySelector('header button[data-refresh]')?.getAttribute('aria-label')).toBe('Aktualisieren');
    expect(page.querySelector('[data-state]')?.textContent).toBe('läuft');
    expect(page.querySelector('[data-summary]')).not.toBeNull();
    expect(norm(page.querySelector('[data-section="may"] [data-permissions]')?.textContent)).toBe('Mitglieder lesen');
    // The heading says it already: no "May in VereinOS:" below it.
    expect(page.querySelector('[data-section="may"]')?.textContent).not.toContain('Darf in VereinOS');
    const roles = page.querySelector('[data-section="roles"]')!;
    expect(norm(roles.querySelector('li')?.textContent)).toBe('Imker');
    expect(roles.querySelector('a[data-to-roles]')?.getAttribute('href')).toBe('/verwaltung/rollen');
    expect(page.querySelector('[data-section="care"] [data-action="backup"]')).not.toBeNull();
    expect(page.querySelector('[data-section="care"] [data-action="stop"]')).not.toBeNull();
    expect(page.querySelector('[data-section="care"] [data-action="remove"]')).not.toBeNull();

    const tech = page.querySelector<HTMLDetailsElement>('details[data-technical]')!;
    expect(tech.open).toBe(false);
    expect(norm(tech.querySelector('summary')?.textContent)).toBe('Technische Angaben');
    const row = (k: string) => norm(tech.querySelector(`[data-tech="${k}"] dd`)?.textContent);
    expect(row('version')).toBe('2026.10.0');
    expect(row('installed')).toBe('23. Oktober 2026');
    expect(row('publisher')).toBe('VereinOS');
    expect(row('database')).toBe('Eigene Datenbank (PostgreSQL)');
    expect(row('egress')).toBe('Darf ins Internet und ins eigene Netz');
    // An older core names no browser origins.
    expect(row('browser-origins')).toBe('Nur von VereinOS und vom Modul selbst');
    expect(norm(tech.querySelector('[data-memory]')?.textContent)).toBe('120 MB von 384 MB');
    expect(norm(tech.querySelector('[data-cpu]')?.textContent)).toBe('3 % von 1 Kern');
  });

  it('names the publisher of a module not from VereinOS', async () => {
    setup();
    await open(`${PATH}/acme-lager`);
    const tech = main().querySelector('[data-technical]')!;
    expect(norm(tech.querySelector('[data-tech="publisher"] dd')?.textContent)).toBe('acme');
    // What the installed version loads in the browser, not the catalog version.
    expect([...tech.querySelectorAll('[data-tech="browser-origins"] dd code')].map((c) => c.textContent)).toEqual([
      'https://tiles.example.org',
      'https://geo.example.org',
    ]);
    expect(tech.querySelector('[data-tech="browser-origins"] dt')?.textContent).toBe('Lädt im Browser von');
    expect(norm(tech.querySelector('[data-tech="egress"] dd')?.textContent)).toBe('Darf ins Internet und ins eigene Netz');
    expect(main().querySelector('[data-module-detail] [data-third-party]')).not.toBeNull();
  });

  it('says "Module not found" for an unknown ID, with the way back', async () => {
    setup();
    await open(`${PATH}/gibt-es-nicht`);
    expect(main().querySelector('h1')?.textContent).toBe('Modul nicht gefunden');
    expect(main().querySelector('[data-not-found] a')?.getAttribute('href')).toBe(PATH);
  });

  it('is locked like the module page without the right', async () => {
    const mock = setup(rightsOnly('core.club.write'));
    await open(`${PATH}/imkerei`);
    expectForbidden(document.body as HTMLElement);
    expect(calls(mock)).not.toContain(OVERVIEW);
  });

  it('shows no care without core.modules.manage', async () => {
    setup(rightsOnly('core.system.read'));
    await open(`${PATH}/imkerei`);
    expect(main().querySelector('h1')?.textContent).toBe('Imkerei');
    expect(main().querySelector('[data-section="care"]')).toBeNull();
    expect(main().querySelector('[data-technical]')).not.toBeNull();
  });
});

describe('elapsed', () => {
  const start = '2026-12-07T10:00:00Z';
  const at = (seconds: number) => Date.parse(start) + seconds * 1000;
  it.each([
    [0, '0:00'],
    [9, '0:09'],
    [75, '1:15'],
    [3599, '59:59'],
    [3600, null],
    [625 * 3600, null],
    // The server clock may run ahead.
    [-30, '0:00'],
  ])('after %i s says %s', (seconds, want) => {
    expect(elapsed(start, at(seconds))).toBe(want);
  });
  it('counts from zero without a readable start', () => {
    expect(elapsed('', at(10))).toBe('0:00');
  });
});
