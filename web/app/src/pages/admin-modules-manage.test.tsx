import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi, unmountAll } from '@/test/render';
import { PHONE, setDevice } from '@/test/media';
import { type } from '@/test/members';
import { stubWebAuthn } from '@/test/webauthn';
import { toSummary } from '@/test/wizard';
import { JOB_CODES, removeModule, toCatalog, toJob, toJobs } from '@/lib/modules';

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
  url: 'https://imkerei-k7m2qx9a.verein.example/',
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 },
};
const KASSE_NEW = {
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.10.1',
  managed: true,
  installed_at: '2026-10-26T09:01:00Z',
  state: 'running',
  sign_in: false,
  disturbed: false,
  resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: null, cpu_percent: null },
};
const KASSE_READY = { ...KASSE_NEW, sign_in: true, url: 'https://kasse-abcdefgh.verein.example/' };
const KASSE_SHA = 'a'.repeat(64);
/** What install sends for kasse as CATALOG_BODY shows it. */
const KASSE_BINDING = { version: '2026.10.1', manifest_sha256: KASSE_SHA, publisher: 'acme' };
const CATALOG_BODY = {
  modules: [
    {
      id: 'kasse',
      name: { de: 'Vereinskasse', en: 'Till' },
      version: '2026.10.1',
      database: 'postgres',
      egress: true,
      ingress: true,
      resources: { memory_mb: 256, cpu: 0.5 },
      permissions: ['core.members.read', 'core.mail.send', 'kasse.unknown'],
      installed: false,
      publisher: 'acme',
      manifest_sha256: KASSE_SHA,
      installed_version: '',
      update_available: false,
      consent: [],
      image: 'ghcr.io/vereinos/vereinos-kasse',
      ingress_path: '/',
      unsupported: [],
      previous: null,
    },
    {
      id: 'imkerei',
      name: { de: 'Imkerei', en: 'Beekeeping' },
      version: '2026.10.0',
      database: 'sqlite',
      egress: false,
      ingress: true,
      resources: { memory_mb: 384, cpu: 1 },
      permissions: [],
      installed: true,
      publisher: 'vereinos',
      manifest_sha256: 'b'.repeat(64),
      installed_version: '2026.10.0',
      update_available: false,
      consent: [],
      image: 'ghcr.io/vereinos/vereinos-imkerei',
      ingress_path: '/',
      unsupported: [],
      previous: { version: '2026.10.0', image: 'ghcr.io/vereinos/vereinos-imkerei', egress: false, ingress_path: '/', permissions: [] },
    },
  ],
};

const job = (over: Record<string, unknown> = {}) => ({
  id: '0123456789abcdef0123456789abcdef',
  action: 'install',
  module: 'kasse',
  purge: false,
  state: 'running',
  code: '',
  started_at: '2026-10-26T09:00:00Z',
  finished_at: null,
  ...over,
});
const done = (over: Record<string, unknown> = {}) => job({ state: 'succeeded', finished_at: '2026-10-26T09:01:00Z', ...over });

const main = () => document.querySelector('main')!;
const card = (id: string) => main().querySelector<HTMLElement>(`article[data-module="${id}"]`);
const norm = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
const openDialog = () => [...document.querySelectorAll('dialog')].filter((d) => d.open).at(-1);
const button = (root: ParentNode, text: string) =>
  [...root.querySelectorAll('button')].find((b) => norm(b.textContent) === text);

type Answer = (init?: RequestInit) => Response | Promise<Response>;

/** Routes with a sequence of answers each; the last one repeats. */
function setup(routes: Record<string, Answer[]>, rights?: unknown) {
  const n: Record<string, number> = {};
  const handlers = Object.fromEntries(
    Object.entries(routes).map(([k, answers]) => [
      k,
      (init?: RequestInit) => {
        const i = n[k] ?? 0;
        n[k] = i + 1;
        return answers[Math.min(i, answers.length - 1)]!(init);
      },
    ]),
  );
  return stubApi({ rights, routes: handlers });
}

async function open(language: 'de' | 'en' = 'de', tab?: 'add' | 'updates') {
  const app = await renderApp({ path: tab ? `${PATH}?tab=${tab}` : PATH, settings: { scheme: 'system', language } });
  await flush();
  return app;
}

/** Lets the job poll fire once. */
async function tick() {
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
  await flush();
  await flush();
}

afterEach(() => {
  vi.useRealTimers();
});

/** The items of the menu of the card of id, by data-menu-item; the menu closes again. */
async function menuItems(id: string) {
  await click(card(id)?.querySelector('[data-menu]') ?? null);
  const items = [...(card(id)?.querySelectorAll('[role="menuitem"]') ?? [])].map((i) => i.getAttribute('data-menu-item'));
  await click(card(id)?.querySelector('[data-menu]') ?? null);
  return items;
}

describe('modules on a phone', () => {
  it('keep the list and the catalog, without buttons to change them', async () => {
    setDevice(PHONE);
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] })],
      [CATALOG]: [() => jsonResponse({ modules: CATALOG_BODY.modules.map((m) => (m.id === 'imkerei' ? { ...m, update_available: true, version: '2026.11.0' } : m)) })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
    });
    await open();
    // One short line instead of the big box, with the way to the exception.
    expect(main().querySelectorAll('[data-desktop-only="modules"]')).toHaveLength(1);
    const line = main().querySelector('[data-desktop-only-line]')!;
    expect(norm(line.querySelector('p')?.textContent)).toBe('Ändern geht hier nur am Computer.');
    expect(norm(line.querySelector('button')?.textContent)).toBe('Trotzdem in der Desktop-Ansicht öffnen');
    expect(card('imkerei')?.textContent).toContain('Imkerei');
    expect(card('kasse')?.textContent).toContain('Vereinskasse');
    expect(main().querySelector('[data-set-up], [data-update]')).toBeNull();
    // Said in place of the buttons.
    expect(card('kasse')?.querySelector('[data-phone-note]')?.textContent).toBe('Ändern geht am Computer.');
    expect(card('imkerei')?.querySelector('[data-phone-note]')?.textContent).toBe('Ändern geht am Computer.');
    expect(await menuItems('imkerei')).toEqual(['details']);
    expect(calls(mock).filter((c) => !c.startsWith('GET'))).toEqual([]);
  });
});

describe('installing a module', () => {
  it('has no "Add" without core.modules.manage or without a connected supervisor', async () => {
    // Several apps one after the other, each unmounted before the next opens.
    const add = (app: { container: HTMLElement }) => app.container.querySelector('main [data-add]');
    let mock = setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })] }, rightsOnly('core.system.read'));
    let app = await open('de', 'add');
    expect(add(app)).toBeNull();
    expect(app.container.querySelector('[data-catalog-none="right"]')).not.toBeNull();
    // No menu "Back up all modules …" in the head either.
    expect(app.container.querySelector('[data-menu="page"]')).toBeNull();
    expect(calls(mock)).not.toContain(JOBS);

    unmountAll();
    mock = setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'off', modules: [IMKEREI] })] });
    app = await open('de', 'add');
    expect(add(app)).toBeNull();
    expect(app.container.querySelector('[data-catalog-none="supervisor"]')).not.toBeNull();
    await click(main().querySelector('[data-tab="installed"]'));
    expect(await menuItems('imkerei')).toEqual(['details']);
    expect(calls(mock)).not.toContain(JOBS);

    unmountAll();
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'unavailable', modules: [] })] });
    app = await open('de', 'add');
    expect(add(app)).toBeNull();

    unmountAll();
    // core.modules.manage alone opens the page and offers it.
    setup(
      {
        [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
        [JOBS]: [() => jsonResponse({ jobs: [] })],
        [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      },
      rightsOnly('core.modules.manage'),
    );
    app = await open('de', 'add');
    expect(norm(add(app)?.textContent)).toBe('Hinzufügen');
    await click(main().querySelector('[data-tab="installed"]'));
    expect(await menuItems('imkerei')).toEqual(['details', 'backup', 'stop', 'remove']);
  });

  it('lists the catalog, installs with progress and loads the list again', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    let posted: RequestInit | undefined;
    const mock = setup({
      [OVERVIEW]: [
        () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }),
        () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_READY] }),
      ],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [job()] }), () => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          posted = init;
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open('de', 'add');
    // Only modules that are not installed.
    expect([...main().querySelectorAll('article[data-catalog] h2')].map((h) => h.textContent)).toEqual(['Vereinskasse']);
    const entry = main().querySelector('[data-catalog="kasse"]')!;
    const details = entry.querySelector('[data-catalog-details]')!;
    expect(norm(details.textContent)).toContain('Version 2026.10.1');
    expect(norm(details.querySelector('[data-limits]')?.textContent)).toBe('Speicher bis 256 MB · Rechenzeit bis 0,5 Kerne');
    expect(details.textContent).toContain('Eigene Datenbank (PostgreSQL)');
    expect(norm(details.querySelector('[data-egress]')?.textContent)).toBe('Darf ins Internet und ins eigene Netz');
    await click(entry.querySelector('[data-add]'));
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Vereinskasse hinzufügen');
    // Without suggested roles the assistant has two steps; the focus is on the heading of the step.
    expect(dialog.querySelector('[data-wizard-step]')?.textContent).toBe('Schritt 1 von 2');
    expect(document.activeElement).toBe(dialog.querySelector('[data-wizard-heading="may"]'));
    expect(document.activeElement?.textContent).toBe('Was Vereinskasse darf');
    // In everyday words; the IDs only under "Details".
    expect([...dialog.querySelectorAll('[data-permissions] li')].map((li) => li.textContent)).toEqual([
      'Mitglieder lesen',
      'E-Mails senden',
      'Ein weiteres Recht (unter „Details“)',
    ]);
    const ids = dialog.querySelector('[data-wizard-details]')!;
    expect([...dialog.querySelectorAll('code')].every((c) => ids.contains(c))).toBe(true);
    expect(ids.textContent).toContain('kasse.unknown');
    expect(dialog.querySelector('a[href="/hilfe/module#installieren"]')).not.toBeNull();
    expect(dialog.querySelector('[data-install]')).toBeNull();

    await toSummary();
    expect(dialog.querySelector('[data-wizard-step]')?.textContent).toBe('Schritt 2 von 2');
    expect(document.activeElement).toBe(dialog.querySelector('[data-wizard-heading="summary"]'));
    expect(norm(dialog.querySelector('[data-wizard-summary]')?.textContent)).toContain(
      'Das Hinzufügen dauert meist 1–2 Minuten, du kannst die Seite dabei verlassen.',
    );
    await click(dialog.querySelector('[data-install]'));
    await flush();
    // The version and manifest shown, so the job runs with exactly those.
    expect(JSON.parse(String(posted?.body))).toEqual(KASSE_BINDING);
    // The assistant shows the progress; "Close" leaves it to the bar.
    expect(openDialog()?.querySelector('[data-job-progress]')?.textContent).toContain('meist 1–2 Minuten');
    expect(document.activeElement).toBe(dialog.querySelector('[data-wizard-heading="running"]'));
    await click(openDialog()!.querySelector('[data-wizard-close]'));
    expect(openDialog()).toBeUndefined();
    const progress = main().querySelector('[data-job="running"]')!;
    expect(progress.textContent).toContain('Vereinskasse wird hinzugefügt …');
    // The job of the fixture started weeks ago: only "over n hours".
    expect(norm(progress.querySelector('[data-elapsed]')?.textContent)).toMatch(/^· seit über \d+ Stunden$/);
    expect(progress.textContent).toContain('meist 1–2 Minuten');
    expect(progress.getAttribute('aria-label')).toBe('Vereinskasse wird hinzugefügt …');
    // The bar stands above the tabs.
    expect(progress.compareDocumentPosition(main().querySelector('[role="tablist"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // No second job while one runs: "Add" says why it waits.
    const addButton = main().querySelector('[data-add="kasse"]')!;
    expect(addButton.getAttribute('aria-disabled')).toBe('true');
    expect(main().querySelector(`#${CSS.escape(addButton.getAttribute('aria-describedby')!)}`)?.textContent).toBe(
      'Während ein Vorgang läuft, lässt sich kein weiteres Modul hinzufügen.',
    );
    await click(addButton);
    expect(openDialog()).toBeUndefined();
    await click(main().querySelector('[data-tab="installed"]'));
    await click(card('imkerei')!.querySelector('[data-menu]'));
    const backup = card('imkerei')!.querySelector('[data-menu-item="backup"]')!;
    expect(backup.getAttribute('aria-disabled')).toBe('true');
    expect(backup.textContent).toContain('Gerade läuft ein Vorgang.');
    await click(card('imkerei')!.querySelector('[data-menu]'));

    await tick(); // still running
    expect(main().querySelector('[data-job]')).not.toBeNull();
    expect(calls(mock).filter((c) => c === OVERVIEW)).toHaveLength(1);
    await tick(); // done
    expect(main().querySelector('[data-job]')).toBeNull();
    // Closed meanwhile: the finish stands above the tabs, its heading with the focus.
    const outcome = main().querySelector('[data-finish-section]')!;
    expect(outcome.querySelector('h2')?.textContent).toBe('Vereinskasse ist bereit.');
    expect(document.activeElement).toBe(outcome.querySelector('h2'));
    expect(outcome.closest('[aria-live="polite"]')).not.toBeNull();
    expect(main().querySelector('[data-outcome]')).toBeNull();
    expect(calls(mock).filter((c) => c === OVERVIEW)).toHaveLength(2);
    // The new module opens at once, without a restart of the core.
    expect(card('kasse')?.querySelector('a[href="https://kasse-abcdefgh.verein.example/"]')).not.toBeNull();
    expect(card('kasse')?.querySelector('[data-sign-in-missing]')).toBeNull();
    await tick();
    expect(calls(mock).filter((c) => c === JOBS)).toHaveLength(3);
  });

  it('asks for a confirmation when the core wants a fresh one', async () => {
    let n = 0;
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'POST /api/v1/modules/kasse/install': [
        () => (n++ === 0 ? jsonResponse({ error: 'reauth_required' }, 403) : jsonResponse({ job: job() }, 202)),
      ],
    });
    await open('de', 'add');
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    await click(openDialog()!.querySelector('[data-install]'));
    await flush();
    const reauth = openDialog()!;
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    // Cancelled: nothing runs, no error text.
    await click(button(reauth, 'Abbrechen')!);
    await flush();
    const add = openDialog()!;
    expect(add.querySelector('h2')?.textContent).toBe('Vereinskasse hinzufügen');
    expect(add.querySelector('[data-install-error]')?.textContent).toBe('');
    expect(main().querySelector('[data-job]')).toBeNull();
    expect(calls(mock).filter((c) => c === 'POST /api/v1/modules/kasse/install')).toHaveLength(1);
  });

  it('explains a busy module management and a missing catalog entry', async () => {
    const answers = [() => jsonResponse({ error: 'busy' }, 409), () => jsonResponse({ error: 'not_in_catalog' }, 404)];
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'POST /api/v1/modules/kasse/install': answers,
    });
    await open('de', 'add');
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    await click(openDialog()!.querySelector('[data-install]'));
    await flush();
    const error = openDialog()!.querySelector<HTMLElement>('[data-install-error]')!;
    expect(error.textContent).toBe('Die Modulverwaltung arbeitet gerade an einem anderen Modul. Warte, bis sie fertig ist.');
    // Below the row with "Abbrechen", as on the module cards.
    const cancel = button(openDialog()!, 'Abbrechen')!;
    expect(cancel.compareDocumentPosition(error) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(error.getAttribute('aria-live')).toBe('assertive');
    await click(openDialog()!.querySelector('[data-install]'));
    await flush();
    expect(openDialog()?.querySelector('[data-install-error]')?.textContent).toBe('Dieses Modul steht nicht mehr im Katalog.');
  });

  it('loads the catalog again when it changed meanwhile, keeps the list and focus, and installs what it shows then', async () => {
    const NEWER_SHA = 'd'.repeat(64);
    const newer = { modules: [{ ...CATALOG_BODY.modules[0], version: '2026.10.2', manifest_sha256: NEWER_SHA }, CATALOG_BODY.modules[1]] };
    const bodies: unknown[] = [];
    let answerNewer: () => void = () => {};
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      // The page reads the catalog, then again after catalog_differs (held back).
      [CATALOG]: [() => jsonResponse(CATALOG_BODY), () => new Promise<Response>((resolve) => (answerNewer = () => resolve(jsonResponse(newer))))],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ error: 'catalog_differs' }, 409);
        },
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open('de', 'add');
    const version = () => norm(main().querySelector('[data-catalog="kasse"] [data-catalog-details]')?.textContent);
    expect(version()).toContain('Version 2026.10.1');
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    const dialog = openDialog()!;
    const installButton = dialog.querySelector<HTMLElement>('[data-install]')!;
    installButton.focus();
    await click(installButton);
    await flush();
    const error = dialog.querySelector<HTMLElement>('[data-install-error]')!;
    expect(error.textContent).toBe(
      'Der Katalog hat sich inzwischen geändert. Die Angaben sind neu geladen. Prüfe sie und versuche es noch einmal.',
    );
    // While the catalog is read again, the dialog stays and its button waits.
    expect(calls(mock).filter((c) => c === CATALOG)).toHaveLength(2);
    expect(dialog.querySelector('[data-install-consent="kasse"]')).not.toBeNull();
    expect(norm(installButton.textContent)).toBe('Wird geprüft …');
    expect(installButton.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(installButton);
    await click(installButton);
    expect(calls(mock).filter((c) => c === 'POST /api/v1/modules/kasse/install')).toHaveLength(1);

    await act(async () => answerNewer());
    await flush();
    expect(version()).toContain('Version 2026.10.2');
    expect(document.activeElement).toBe(installButton);
    expect(installButton.getAttribute('aria-disabled')).toBeNull();
    expect(installButton.getAttribute('aria-describedby')?.split(' ')).toContain(error.id);
    await click(installButton);
    await flush();
    expect(bodies).toEqual([KASSE_BINDING, { version: '2026.10.2', manifest_sha256: NEWER_SHA, publisher: 'acme' }]);
    expect(main().querySelector('[data-job="running"]')).not.toBeNull();
  });

  it('moves the focus to the error when the entry left the catalog meanwhile', async () => {
    const gone = { modules: [CATALOG_BODY.modules[1]] };
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY), () => jsonResponse(gone)],
      'POST /api/v1/modules/kasse/install': [() => jsonResponse({ error: 'catalog_differs' }, 409)],
    });
    await open('de', 'add');
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    const dialog = openDialog()!;
    const installButton = dialog.querySelector<HTMLElement>('[data-install]')!;
    installButton.focus();
    await click(installButton);
    await flush();
    expect(dialog.querySelector('[data-install]')).toBeNull();
    expect(dialog.querySelector('h2')?.textContent).toBe('Vereinskasse hinzufügen');
    expect(document.activeElement).toBe(dialog.querySelector('[data-install-error]'));
  });

  it('shows a job that runs already after a reload with the name from the catalog, and its failure in everyday words', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      [JOBS]: [
        () => jsonResponse({ jobs: [job(), done({ id: 'f'.repeat(32), module: 'imkerei' })] }),
        () => jsonResponse({ jobs: [job({ state: 'failed', code: 'pull_failed', finished_at: '2026-10-26T09:01:00Z' })] }),
      ],
    });
    await open();
    await flush();
    // Not installed yet: the catalog names it, not the ID.
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Vereinskasse wird hinzugefügt …');
    await tick();
    const outcome = main().querySelector('[data-outcome="failed"]')!;
    expect(norm(outcome.querySelector('p')?.textContent)).toBe(
      'Vereinskasse ließ sich nicht hinzufügen. Das Modul ließ sich nicht herunterladen. Prüfe die Internetverbindung des Servers.',
    );
    expect(outcome.querySelector('svg')).not.toBeNull();
    // "Try again" opens the assistant for the same module at its first step.
    expect(norm(outcome.querySelector('[data-retry]')?.textContent)).toBe('Nochmal versuchen');
    await click(outcome.querySelector('[data-retry]'));
    await flush();
    expect(openDialog()?.querySelector('h2')?.textContent).toBe('Vereinskasse hinzufügen');
    expect(openDialog()?.querySelector('[data-wizard-step]')?.textContent).toBe('Schritt 1 von 2');
    expect(main().querySelector('[data-outcome]')).toBeNull();
  });

  it('keeps the ID only without the catalog, and marks the card of the module the job works on', async () => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [CATALOG]: [() => jsonResponse({ error: 'supervisor_unavailable' }, 503)],
      [JOBS]: [() => jsonResponse({ jobs: [job(), job({ id: 'e'.repeat(32), action: 'backup', module: 'imkerei' })] })],
    });
    await open();
    await flush();
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('kasse wird hinzugefügt …');

    unmountAll();
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      [JOBS]: [() => jsonResponse({ jobs: [job({ action: 'backup', module: 'imkerei', started_at: new Date(Date.now() - 75_000).toISOString() })] })],
    });
    await open();
    await flush();
    const bar = main().querySelector('[data-job="running"]')!;
    expect(bar.textContent).toContain('Imkerei wird gesichert …');
    expect(norm(bar.querySelector('[data-elapsed]')?.textContent)).toMatch(/^· seit 1:1\d$/);
    // A backup is quick: no "usually 1–2 minutes".
    expect(bar.textContent).not.toContain('meist');
    expect(card('imkerei')?.querySelector('[data-card-job="backup"]')?.textContent).toBe('Wird gerade gesichert …');
  });

  it('says that a version is missing, not that the internet connection is', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [
        () => jsonResponse({ jobs: [job()] }),
        () => jsonResponse({ jobs: [job({ state: 'failed', code: 'image_not_found', finished_at: '2026-10-26T09:01:00Z' })] }),
      ],
    });
    await open();
    await flush();
    await tick();
    const text = norm(main().querySelector('[data-outcome="failed"]')?.textContent);
    expect(text).toContain('kasse ließ sich nicht hinzufügen. Diese Version des Moduls gibt es (noch) nicht zum Herunterladen.');
    expect(text).not.toContain('Prüfe die Internetverbindung');
  });
});

describe('publisher of a module', () => {
  // kasse comes from acme, leer from VereinOS; both are not installed.
  const LEER_ENTRY = { ...CATALOG_BODY.modules[0], id: 'leer', name: { de: 'Leer', en: 'Empty' }, publisher: 'vereinos' };

  async function openAdd(language: 'de' | 'en' = 'de') {
    let posted: RequestInit | undefined;
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [...CATALOG_BODY.modules, LEER_ENTRY] })],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          posted = init;
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open(language, 'add');
    return { posted: () => posted };
  }

  /** Opens the consent of id and returns its dialog. */
  async function consent(id: string) {
    await click(main().querySelector(`[data-add="${id}"]`));
    await flush();
    return openDialog()!;
  }

  it('names the publisher in the catalog and warns before the rights of a module not from VereinOS', async () => {
    const { posted } = await openAdd();
    // On the cards of the catalog: who publishes it, VereinOS with a tick.
    expect(norm(main().querySelector('[data-catalog="kasse"] [data-publisher]')?.textContent)).toBe('Herausgeber: acme Nicht von VereinOS');
    expect(norm(main().querySelector('[data-catalog="leer"] [data-publisher]')?.textContent)).toBe('Von VereinOS');
    const leer = await consent('leer');
    expect(norm(leer.querySelector('[data-publisher]')?.textContent)).toBe('Herausgeber: VereinOS');
    expect(leer.querySelector('[data-third-party]')).toBeNull();
    expect(leer.querySelector('[data-third-party-warning]')).toBeNull();
    await click(button(leer, 'Abbrechen')!);
    await flush();

    const kasse = await consent('kasse');
    expect(norm(kasse.querySelector('[data-publisher]')?.textContent)).toBe('Herausgeber: acme Nicht von VereinOS');
    const warning = kasse.querySelector<HTMLElement>('[data-third-party-warning]')!;
    expect(norm(warning.textContent)).toContain('Nicht von VereinOS');
    expect(norm(warning.textContent)).toContain('Dieses Modul stammt nicht von VereinOS, sondern von acme. VereinOS hat es nicht geprüft.');
    // Text and icon, not only a colour; no button to dismiss it.
    expect(warning.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
    expect(warning.querySelector('button')).toBeNull();
    expect(warning.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module-anbieter#nicht-von-vereinos');
    // Above the rights.
    const rights = kasse.querySelector('[data-permissions]')!;
    expect(warning.compareDocumentPosition(rights) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    await toSummary();
    await click(kasse.querySelector('[data-install]'));
    await flush();
    expect(JSON.parse(String(posted()?.body))).toEqual({ version: '2026.10.1', manifest_sha256: KASSE_SHA, publisher: 'acme' });
  });

  it('warns in English too', async () => {
    await openAdd('en');
    expect(norm(main().querySelector('[data-catalog="leer"] [data-publisher]')?.textContent)).toBe('From VereinOS');
    const dialog = await consent('kasse');
    const warning = dialog.querySelector('[data-third-party-warning]');
    expect(norm(warning?.textContent)).toContain('This module does not come from VereinOS but from acme.');
    expect(dialog.querySelector('h2')?.textContent).toBe('Add Till');
  });

  it('marks an installed module not from VereinOS on its card and names the publisher on its page', async () => {
    const catalog = { modules: [{ ...CATALOG_BODY.modules[0], installed: true, installed_version: '2026.10.1',
      previous: { ...CATALOG_BODY.modules[1]!.previous, version: '2026.10.1' } }, CATALOG_BODY.modules[1]] };
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_READY] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(catalog)],
    });
    await open();
    expect(norm(card('kasse')?.querySelector('[data-third-party]')?.textContent)).toBe('Nicht von VereinOS');
    expect(card('imkerei')?.querySelector('[data-third-party]')).toBeNull();
    // Installed cards have no warning; that belongs to installing and updating.
    expect(main().querySelector('[data-third-party-warning]')).toBeNull();
    await click(card('kasse')!.querySelector('[data-menu]'));
    await click(card('kasse')!.querySelector('[data-menu-item="details"]'));
    await flush();
    expect(norm(main().querySelector('[data-tech="publisher"] dd')?.textContent)).toBe('acme');
  });

  it('says so when the catalog has no entry for an installed module', async () => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [CATALOG_BODY.modules[0]] })],
    });
    await open();
    expect(card('imkerei')?.querySelector('[data-third-party]')).toBeNull();
    await click(card('imkerei')!.querySelector('[data-menu]'));
    await click(card('imkerei')!.querySelector('[data-menu-item="details"]'));
    await flush();
    expect(norm(main().querySelector('[data-tech="publisher"] dd')?.textContent)).toBe('Steht nicht im Katalog');
  });

  it.each([
    ['manual', 'Unbekannt (von Hand am Server installiert)'],
    ['unknown', 'Nicht bekannt (wird beim nächsten Update aus dem Katalog geprüft)'],
    ['project', 'VereinOS'],
  ])('does not call an installed module of origin %s one of VereinOS without proof', async (origin, want) => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [{ ...IMKEREI, publisher: 'vereinos', origin }] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
    });
    await open();
    await click(card('imkerei')!.querySelector('[data-menu]'));
    await click(card('imkerei')!.querySelector('[data-menu-item="details"]'));
    await flush();
    expect(norm(main().querySelector('[data-tech="publisher"] dd')?.textContent)).toBe(want);
  });

  it('sends the origin it showed and shows the text for the new one when it changed', async () => {
    const asks = { publisher: 'vereinos', capabilities: { requested: ['offline'], granted: [], effective: [] } };
    const bodies: unknown[] = [];
    let origin = 'project';
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [{ ...IMKEREI, ...asks, origin }] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'PUT /api/v1/modules/imkerei/capabilities/offline': [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          origin = 'manual';
          return jsonResponse({ error: 'origin_differs' }, 409);
        },
      ],
    });
    await open();
    await click(card('imkerei')!.querySelector('[data-menu]'));
    await click(card('imkerei')!.querySelector('[data-menu-item="details"]'));
    await flush();
    await click(main().querySelector('[data-capability-action="allow"]'));
    expect(openDialog()?.querySelector('[data-capability-check]')).toBeNull();
    await click(openDialog()!.querySelector('[data-capability-allow]'));
    await flush();
    await flush();
    expect(bodies).toEqual([{ publisher: 'vereinos', origin: 'project' }]);
    const dialog = openDialog()!;
    expect(norm(dialog.querySelector('[data-capability-text]')?.textContent)).toContain('Imkerei wurde von Hand am Server installiert.');
    expect(norm(dialog.querySelector('[data-capability-error]')?.textContent)).toContain('Die Herkunft des Moduls hat sich inzwischen geändert.');
    expect(dialog.querySelector('[data-capability-allow]')?.getAttribute('aria-disabled')).toBe('true');
  });

  it('explains publisher_differs in both languages, with the help', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const failed = job({ state: 'failed', code: 'publisher_differs', finished_at: '2026-10-26T09:01:00Z' });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [job()] }), () => jsonResponse({ jobs: [failed] })],
    });
    await open();
    await flush();
    await tick();
    const outcome = main().querySelector('[data-outcome="failed"]');
    expect(norm(outcome?.textContent)).toContain('Das Modul oder seine behaltenen Daten gehören zu einem anderen Herausgeber als dem im Katalog.');
    expect(outcome?.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module-anbieter#wechsel');
    vi.useRealTimers();

    unmountAll();
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [job()] }), () => jsonResponse({ jobs: [failed] })],
    });
    await open('en');
    await flush();
    await tick();
    expect(norm(main().querySelector('[data-outcome="failed"]')?.textContent)).toContain(
      'The module or its kept data belong to another publisher than the one in the catalog.',
    );
  });
});

describe('removing a module', () => {
  async function openRemove(
    post: Answer = () => jsonResponse({ job: job({ action: 'remove', module: 'imkerei' }) }, 202),
    permissions: string[] = [],
  ) {
    const imkerei = CATALOG_BODY.modules[1]!;
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [{ ...imkerei, previous: { ...imkerei.previous, permissions } }] })],
      'POST /api/v1/modules/imkerei/remove': [post],
    });
    await open();
    const menuButton = card('imkerei')!.querySelector<HTMLButtonElement>('[data-menu]')!;
    expect(menuButton.getAttribute('aria-label')).toBe('Weitere Aktionen für Imkerei');
    expect(menuButton.getAttribute('aria-expanded')).toBe('false');
    await click(menuButton);
    expect(menuButton.getAttribute('aria-expanded')).toBe('true');
    expect(document.activeElement).toBe(card('imkerei')!.querySelector('[role="menu"] [role="menuitem"]'));
    await click(card('imkerei')!.querySelector('[data-menu-item="remove"]'));
    await flush();
    return { mock, dialog: openDialog()! };
  }

  it('keeps the data by default and deletes it only after typing the exact ID', async () => {
    let body: unknown;
    const { dialog } = await openRemove((init) => {
      body = JSON.parse(String(init?.body));
      return jsonResponse({ job: job({ action: 'remove', module: 'imkerei', purge: true }) }, 202);
    });
    expect(dialog.querySelector('h2')?.textContent).toBe('Imkerei entfernen');
    // A module without core.mail.send has no mail that could wait.
    expect(dialog.querySelector('[data-remove-mail]')).toBeNull();
    const keep = dialog.querySelector<HTMLInputElement>('[data-keep]')!;
    const purge = dialog.querySelector<HTMLInputElement>('[data-purge]')!;
    expect(keep.checked).toBe(true);
    expect(purge.checked).toBe(false);
    const submit = () => dialog.querySelector('[data-remove-submit]')!;
    expect(submit().hasAttribute('aria-disabled')).toBe(false);
    expect(dialog.querySelector('[data-purge-warning]')).toBeNull();

    await click(purge);
    const warning = dialog.querySelector('[data-purge-warning]')!;
    expect(warning.className).toContain('bg-error-container');
    expect(warning.querySelector('svg')).not.toBeNull();
    expect(warning.textContent).toContain('lässt sich nicht rückgängig machen');
    const input = warning.querySelector('input')!;
    expect(warning.querySelector('label')?.textContent).toBe('Modul-ID zum Bestätigen eintippen: imkerei');
    expect(submit().getAttribute('aria-disabled')).toBe('true');
    expect(norm(submit().textContent)).toBe('Entfernen und Daten löschen');
    // A click while disabled does nothing.
    await click(submit());
    expect(body).toBeUndefined();
    await type(input, 'Imkerei');
    expect(submit().getAttribute('aria-disabled')).toBe('true');
    await type(input, 'imkerei ');
    expect(submit().getAttribute('aria-disabled')).toBe('true');
    await type(input, 'imkerei');
    expect(submit().hasAttribute('aria-disabled')).toBe(false);
    await click(submit());
    await flush();
    expect(body).toEqual({ purge: true, confirm: 'imkerei' });
    expect(openDialog()).toBeUndefined();
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Imkerei wird entfernt …');
  });

  it('says that waiting mails of a module with core.mail.send are not sent any more', async () => {
    const { dialog } = await openRemove(undefined, ['core.mail.send']);
    const hint = dialog.querySelector('[data-remove-mail]');
    expect(norm(hint?.textContent)).toBe('Noch wartende E-Mails dieses Moduls werden nicht mehr gesendet.');
    // A hint, not a warning: no colour of an error.
    expect(hint?.className).not.toMatch(/error/);
  });

  it('removes without the data, and sign-in and address go with it', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    let body: unknown;
    const removeJob = job({ action: 'remove', module: 'imkerei' });
    const mock = setup({
      [OVERVIEW]: [
        () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] }),
        () => jsonResponse({ supervisor: 'ok', modules: [] }),
      ],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [{ ...removeJob, state: 'succeeded', finished_at: '2026-10-26T09:01:00Z' }] })],
      'POST /api/v1/modules/imkerei/remove': [
        (init) => {
          body = JSON.parse(String(init?.body));
          return jsonResponse({ job: removeJob }, 202);
        },
      ],
    });
    await open();
    await click(card('imkerei')!.querySelector('[data-menu]'));
    await click(card('imkerei')!.querySelector('[data-menu-item="remove"]'));
    await flush();
    await click(openDialog()!.querySelector('[data-remove-submit]'));
    await flush();
    expect(body).toEqual({ purge: false });
    await tick();
    const outcome = main().querySelector('[data-outcome="succeeded"]')!;
    expect(outcome.textContent).toContain('Imkerei ist entfernt. Seine Daten sind noch da.');
    expect(outcome.textContent).not.toContain('Anmeldung');
    expect(outcome.querySelector('a')).toBeNull();
    expect(calls(mock).filter((c) => c === OVERVIEW)).toHaveLength(2);
  });

  it('sets up the sign-in of a module with "Set up", after a confirmation', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    let n = 0;
    const bodies: unknown[] = [];
    const mock = setup({
      [OVERVIEW]: [
        () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] }),
        () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_READY] }),
      ],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          n++;
          bodies.push(JSON.parse(String(init?.body)));
          if (n === 1) return jsonResponse({ error: 'reauth_required' }, 403);
          if (n === 2) return jsonResponse({ error: 'busy' }, 409);
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open();
    expect(card('imkerei')?.querySelector('[data-set-up]')).toBeNull();
    const setUp = () => card('kasse')!.querySelector<HTMLButtonElement>('[data-set-up]')!;
    expect(setUp().getAttribute('aria-describedby')).toBe(card('kasse')!.querySelector('h2')!.id);
    expect(card('kasse')!.textContent).toContain('startet es dafür neu');

    // A stale session: the confirmation dialog; cancelled, nothing runs.
    await click(setUp());
    await flush();
    const reauth = openDialog()!;
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(reauth, 'Abbrechen')!);
    await flush();
    expect(card('kasse')!.querySelector('[data-set-up-error]')?.textContent).toBe('');
    expect(main().querySelector('[data-job]')).toBeNull();

    // Busy: said on the card.
    await click(setUp());
    await flush();
    expect(card('kasse')!.querySelector('[data-set-up-error]')?.textContent).toBe(
      'Die Modulverwaltung arbeitet gerade an einem anderen Modul. Warte, bis sie fertig ist.',
    );

    await click(setUp());
    await flush();
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Vereinskasse wird hinzugefügt …');
    expect(card('kasse')?.querySelector('[data-set-up]')).toBeNull();
    await tick();
    expect(main().querySelector('[data-outcome="succeeded"]')?.textContent).toContain('Vereinskasse ist hinzugefügt.');
    expect(card('kasse')?.querySelector('[data-sign-in-missing]')).toBeNull();
    expect(card('kasse')?.querySelector('a[href="https://kasse-abcdefgh.verein.example/"]')).not.toBeNull();
    expect(calls(mock).filter((c) => c === 'POST /api/v1/modules/kasse/install')).toHaveLength(3);
    // "Set up" installs the catalog entry the page knows.
    expect(bodies.at(-1)).toEqual(KASSE_BINDING);
  });

  it('reads the catalog again when "Set up" finds it changed, and then sets up what it shows', async () => {
    const NEWER_SHA = 'e'.repeat(64);
    const newer = { modules: [{ ...CATALOG_BODY.modules[0], version: '2026.10.2', manifest_sha256: NEWER_SHA }, CATALOG_BODY.modules[1]] };
    const bodies: unknown[] = [];
    let answerNewer: () => void = () => {};
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [
        () => jsonResponse(CATALOG_BODY),
        () => new Promise<Response>((resolve) => (answerNewer = () => resolve(jsonResponse(newer)))),
      ],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ error: 'catalog_differs' }, 409);
        },
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open();
    const setUp = () => card('kasse')!.querySelector<HTMLButtonElement>('[data-set-up]')!;
    await click(setUp());
    await flush();
    // While the catalog is read again, "Set up" waits and a second click sends nothing.
    expect(calls(mock).filter((c) => c === CATALOG)).toHaveLength(2);
    expect(setUp().getAttribute('aria-disabled')).toBe('true');
    expect(norm(setUp().textContent)).toBe('Wird geprüft …');
    await click(setUp());
    expect(calls(mock).filter((c) => c === 'POST /api/v1/modules/kasse/install')).toHaveLength(1);
    await act(async () => answerNewer());
    await flush();
    const error = card('kasse')!.querySelector<HTMLElement>('[data-set-up-error]')!;
    expect(error.textContent).toBe(
      'Der Katalog hat sich inzwischen geändert. Die Angaben sind neu geladen. Prüfe sie und versuche es noch einmal.',
    );
    expect(setUp().getAttribute('aria-describedby')?.split(' ')).toContain(error.id);
    await click(setUp());
    await flush();
    expect(bodies).toEqual([KASSE_BINDING, { version: '2026.10.2', manifest_sha256: NEWER_SHA, publisher: 'acme' }]);
    expect(main().querySelector('[data-job="running"]')).not.toBeNull();
  });

  it('keeps the error of "Set up" and moves the focus to it when the entry left the catalog meanwhile', async () => {
    const gone = { modules: [CATALOG_BODY.modules[1]] };
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY), () => jsonResponse(gone)],
      'POST /api/v1/modules/kasse/install': [() => jsonResponse({ error: 'catalog_differs' }, 409)],
    });
    await open();
    const setUp = card('kasse')!.querySelector<HTMLButtonElement>('[data-set-up]')!;
    setUp.focus();
    await click(setUp);
    await flush();
    expect(card('kasse')!.querySelector('[data-set-up]')).toBeNull();
    const error = card('kasse')!.querySelector<HTMLElement>('[data-set-up-error]')!;
    expect(error.textContent).toBe(
      'Der Katalog hat sich inzwischen geändert. Die Angaben sind neu geladen. Prüfe sie und versuche es noch einmal.',
    );
    expect(document.activeElement).toBe(error);
  });

  it('closes the menu with Escape and gives the focus back', async () => {
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })], [JOBS]: [() => jsonResponse({ jobs: [] })] });
    await open();
    const menuButton = card('imkerei')!.querySelector<HTMLButtonElement>('[data-menu]')!;
    await click(menuButton);
    const item = card('imkerei')!.querySelector('[role="menuitem"]')!;
    await act(async () => {
      item.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    });
    expect(card('imkerei')!.querySelector('[role="menu"]')).toBeNull();
    expect(document.activeElement).toBe(menuButton);
  });

  it('shows a confirmation that does not match below the buttons, describing "Entfernen"', async () => {
    const { dialog } = await openRemove(() => jsonResponse({ error: 'confirm_mismatch' }, 400));
    const submit = dialog.querySelector<HTMLElement>('[data-remove-submit]')!;
    expect(submit.getAttribute('aria-describedby')).toBeNull();
    submit.focus();
    await click(submit);
    await flush();
    const error = dialog.querySelector<HTMLElement>('[data-remove-error]')!;
    expect(error.textContent).toBe('Die Modul-ID stimmt nicht.');
    expect(submit.compareDocumentPosition(error) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(error.id).not.toBe('');
    expect(error.tabIndex).toBe(-1);
    expect(error.getAttribute('aria-live')).toBe('assertive');
    expect(error.getAttribute('aria-atomic')).toBe('true');
    expect(submit.getAttribute('aria-describedby')?.split(' ')).toContain(error.id);
    expect(document.activeElement).toBe(submit);
  });
});

describe('starting, stopping and backing up', () => {
  // imkerei runs (SQLite), kasse is stopped (PostgreSQL), leer has no data of its own.
  const KASSE_STOPPED = { ...KASSE_READY, state: 'stopped', resources: { ...KASSE_READY.resources, memory_used_bytes: 0, cpu_percent: 0 } };
  const LEER = { ...IMKEREI, id: 'leer', name: { de: 'Leer', en: 'Empty' }, url: undefined };
  const TERMINE = { id: 'termine', name: {}, version: '', managed: false, installed_at: null, state: 'unknown', sign_in: true, disturbed: false, resources: null };
  const ACTIONS_CATALOG = {
    modules: [
      {
        ...CATALOG_BODY.modules[0],
        installed: true,
        installed_version: '2026.10.1',
        previous: { ...CATALOG_BODY.modules[1]!.previous, version: '2026.10.1', image: 'ghcr.io/vereinos/vereinos-kasse' },
      },
      CATALOG_BODY.modules[1],
      { ...CATALOG_BODY.modules[1], id: 'leer', name: { de: 'Leer', en: 'Empty' }, database: '' },
    ],
  };
  const MODULES = [IMKEREI, KASSE_STOPPED, LEER, TERMINE];
  /** The page of module id, below the module page. */
  const page = (id: string) => main().querySelector<HTMLElement>(`[data-module-detail="${id}"]`);
  const action = (id: string, name: string) => page(id)?.querySelector<HTMLButtonElement>(`[data-action="${name}"]`) ?? null;
  const posts = (mock: ReturnType<typeof setup>) => calls(mock).filter((c) => c.startsWith('POST /api/v1/modules'));
  const ok = (over: Record<string, unknown>) => () => jsonResponse({ job: job(over) }, 202);

  function routes(over: Record<string, Answer[]> = {}, modules: unknown[] = MODULES) {
    return {
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(ACTIONS_CATALOG)],
      ...over,
    };
  }

  /** Opens the page of module id. */
  async function openPage(id: string, language: 'de' | 'en' = 'de') {
    const app = await renderApp({ path: `${PATH}/${id}`, settings: { scheme: 'system', language } });
    await flush();
    await flush();
    return app;
  }

  it('offers the action the state allows, and only with the right and a connected supervisor', async () => {
    setup(routes());
    await openPage('imkerei');
    expect(action('imkerei', 'stop')?.textContent).toBe('Anhalten');
    expect(action('imkerei', 'backup')?.textContent).toBe('Sichern');
    expect(action('imkerei', 'remove')?.textContent).toBe('Entfernen');
    expect(action('imkerei', 'start')).toBeNull();
    expect(page('imkerei')?.querySelector('[role="group"]')?.getAttribute('aria-label')).toBe('Aktionen für Imkerei');
    // The page is reached from the card's menu, and the way back is a link.
    expect(main().querySelector('a[data-back]')?.getAttribute('href')).toBe(PATH);

    unmountAll();
    setup(routes());
    await openPage('kasse');
    expect(action('kasse', 'start')?.textContent).toBe('Starten');
    expect(action('kasse', 'stop')).toBeNull();
    expect(action('kasse', 'backup')).not.toBeNull();

    unmountAll();
    setup(routes());
    await openPage('leer');
    // No data of its own: nothing to back up.
    expect(action('leer', 'stop')).not.toBeNull();
    expect(action('leer', 'backup')).toBeNull();

    unmountAll();
    setup(routes());
    await openPage('termine');
    // Not run by the module management: no care.
    expect(main().querySelector('[data-actions]')).toBeNull();
    expect(main().querySelector('[data-unmanaged]')?.textContent).toBe('Nicht über die Modulverwaltung installiert.');

    unmountAll();
    setup(routes(), rightsOnly('core.system.read'));
    await openPage('imkerei');
    expect(main().querySelector('[data-actions]')).toBeNull();

    unmountAll();
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'off', modules: MODULES })] });
    await openPage('imkerei');
    expect(main().querySelector('[data-actions]')).toBeNull();
  });

  it('runs the actions of the card menu as on the page of the module', async () => {
    const backupBodies: unknown[] = [];
    const mock = setup(
      routes({
        'POST /api/v1/modules/kasse/start': [ok({ action: 'start', module: 'kasse' })],
        'POST /api/v1/modules/backups': [(init) => (backupBodies.push(JSON.parse(String(init?.body))), ok({ action: 'backup', module: 'imkerei' })())],
      }),
    );
    await open();
    expect(await menuItems('kasse')).toEqual(['details', 'backup', 'start', 'remove']);
    expect(await menuItems('leer')).toEqual(['details', 'stop', 'remove']);
    expect(await menuItems('termine')).toEqual(['details']);
    // SQLite asks first.
    await click(card('imkerei')!.querySelector('[data-menu]'));
    await click(card('imkerei')!.querySelector('[data-menu-item="backup"]'));
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Imkerei sichern?');
    await click(dialog.querySelector('[data-action-submit]'));
    await flush();
    expect(backupBodies).toEqual([{ module: 'imkerei' }]);
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Imkerei wird gesichert …');
    expect(card('imkerei')?.querySelector('[data-card-job]')?.textContent).toBe('Wird gerade gesichert …');
    expect(posts(mock)).toEqual(['POST /api/v1/modules/backups']);
  });

  it('shows the error of a menu action on its card', async () => {
    setup(routes({ 'POST /api/v1/modules/kasse/start': [() => jsonResponse({ error: 'busy' }, 409)] }));
    await open();
    await click(card('kasse')!.querySelector('[data-menu]'));
    await click(card('kasse')!.querySelector('[data-menu-item="start"]'));
    await flush();
    const error = card('kasse')!.querySelector('[data-action-error]')!;
    expect(error.textContent).toBe('Die Modulverwaltung arbeitet gerade an einem anderen Modul. Warte, bis sie fertig ist.');
    expect(error.getAttribute('aria-live')).toBe('assertive');
    expect(card('imkerei')!.querySelector('[data-action-error]')?.textContent).toBe('');
  });

  it('clears the error of a card with the next action of its menu', async () => {
    setup(routes({ 'POST /api/v1/modules/kasse/start': [() => jsonResponse({ error: 'busy' }, 409)] }));
    await open();
    await click(card('kasse')!.querySelector('[data-menu]'));
    await click(card('kasse')!.querySelector('[data-menu-item="start"]'));
    await flush();
    expect(card('kasse')!.querySelector('[data-action-error]')?.textContent).not.toBe('');
    await click(card('kasse')!.querySelector('[data-menu]'));
    await click(card('kasse')!.querySelector('[data-menu-item="remove"]'));
    await flush();
    expect(card('kasse')!.querySelector('[data-action-error]')?.textContent).toBe('');
  });

  it('points to the page Backup for "Back up all modules"', async () => {
    setup(routes());
    await open();
    const menu = main().querySelector<HTMLElement>('[data-menu="page"]')!;
    expect(menu.getAttribute('aria-label')).toBe('Weitere Aktionen');
    await click(menu);
    const item = main().querySelector('[data-menu-item="backup-all"]')!;
    expect(norm(item.textContent)).toBe('Alle Module sichern …');
    expect(main().querySelector('[data-backup-all]')).toBeNull();
    await click(item);
    await flush();
    expect(main().querySelector('h1')?.textContent).toBe('Backup');
  });

  it('keeps "Back up" without the catalog and then asks nothing', async () => {
    const mock = setup(routes({ [CATALOG]: [() => jsonResponse({ error: 'supervisor_unavailable' }, 503)], 'POST /api/v1/modules/backups': [ok({ action: 'backup', module: 'imkerei' })] }));
    await openPage('imkerei');
    await click(action('imkerei', 'backup'));
    await flush();
    expect(openDialog()).toBeUndefined();
    expect(posts(mock)).toEqual(['POST /api/v1/modules/backups']);
  });

  it('asks before stopping, stops and shows progress and outcome', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const stopJob = { action: 'stop', module: 'imkerei' };
    const mock = setup(
      routes({
        [OVERVIEW]: [
          () => jsonResponse({ supervisor: 'ok', modules: MODULES }),
          () => jsonResponse({ supervisor: 'ok', modules: [{ ...IMKEREI, state: 'stopped' }, KASSE_STOPPED, LEER, TERMINE] }),
        ],
        [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done(stopJob)] })],
        'POST /api/v1/modules/imkerei/stop': [ok(stopJob)],
      }),
    );
    await openPage('imkerei');
    const stop = action('imkerei', 'stop')!;
    stop.focus();
    await click(stop);
    await flush();
    let dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Imkerei anhalten?');
    expect(dialog.textContent).toContain('Imkerei ist danach für Mitglieder nicht erreichbar, bis du es wieder startest.');
    expect(dialog.querySelector('a[href="/hilfe/module#starten-anhalten"]')).not.toBeNull();
    await click(button(dialog, 'Abbrechen')!);
    await flush();
    expect(openDialog()).toBeUndefined();
    expect(posts(mock)).toEqual([]);
    expect(document.activeElement).toBe(stop);

    await click(stop);
    await flush();
    dialog = openDialog()!;
    await click(dialog.querySelector('[data-action-submit]'));
    await flush();
    expect(posts(mock)).toEqual(['POST /api/v1/modules/imkerei/stop']);
    expect(openDialog()).toBeUndefined();
    const progress = main().querySelector<HTMLElement>('[data-job="running"]')!;
    expect(progress.textContent).toContain('Imkerei wird angehalten …');
    expect(document.activeElement).toBe(progress);
    expect(page('imkerei')?.querySelector('[data-card-job="stop"]')?.textContent).toBe('Wird gerade angehalten …');
    await tick();
    expect(main().querySelector('[data-outcome="succeeded"]')?.textContent).toContain('Imkerei ist angehalten.');
    expect(calls(mock).filter((c) => c === OVERVIEW)).toHaveLength(2);
    expect(action('imkerei', 'start')).not.toBeNull();
  });

  it('starts and backs up a PostgreSQL module at once and asks for SQLite', async () => {
    let backupBodies: unknown[] = [];
    const mock = setup(routes({ 'POST /api/v1/modules/kasse/start': [ok({ action: 'start', module: 'kasse' })] }));
    await openPage('kasse');
    await click(action('kasse', 'start'));
    await flush();
    expect(openDialog()).toBeUndefined();
    expect(posts(mock)).toEqual(['POST /api/v1/modules/kasse/start']);
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Vereinskasse wird gestartet …');

    unmountAll();
    backupBodies = [];
    setup(routes({ 'POST /api/v1/modules/backups': [(init) => (backupBodies.push(JSON.parse(String(init?.body))), ok({ action: 'backup', module: 'kasse' })())] }));
    await openPage('kasse');
    await click(action('kasse', 'backup'));
    await flush();
    expect(openDialog()).toBeUndefined();
    expect(backupBodies).toEqual([{ module: 'kasse' }]);
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Vereinskasse wird gesichert …');

    unmountAll();
    backupBodies = [];
    setup(routes({ 'POST /api/v1/modules/backups': [(init) => (backupBodies.push(JSON.parse(String(init?.body))), ok({ action: 'backup', module: 'imkerei' })())] }));
    await openPage('imkerei');
    await click(action('imkerei', 'backup'));
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Imkerei sichern?');
    expect(dialog.textContent).toContain('während der Sicherung kurz nicht erreichbar');
    expect(backupBodies).toEqual([]);
    await click(dialog.querySelector('[data-action-submit]'));
    await flush();
    expect(backupBodies).toEqual([{ module: 'imkerei' }]);
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Imkerei wird gesichert …');
  });

  it('asks for a confirmation when the core wants a fresh one and then repeats the call once', async () => {
    stubWebAuthn();
    let n = 0;
    const mock = setup(
      routes({
        'POST /api/v1/modules/kasse/start': [
          () => (n++ === 0 ? jsonResponse({ error: 'reauth_required' }, 403) : jsonResponse({ job: job({ action: 'start', module: 'kasse' }) }, 202)),
        ],
        'POST /api/v1/auth/reauth/begin': [() => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } })],
        'POST /api/v1/auth/reauth/finish': [() => jsonResponse({})],
      }),
    );
    await openPage('kasse');
    await click(action('kasse', 'start'));
    await flush();
    const reauth = openDialog()!;
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(reauth, 'Mit Passkey bestätigen')!);
    await flush();
    await flush();
    expect(calls(mock).filter((c) => c === 'POST /api/v1/modules/kasse/start')).toHaveLength(2);
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Vereinskasse wird gestartet …');
  });

  it('locks start and back up amid an update, with the reason, but lets the module be stopped', async () => {
    let mock = setup(routes({}, [{ ...IMKEREI, update: 'restore_pending' }, { ...KASSE_STOPPED, update: 'updating' }]));
    await openPage('kasse');
    const start = action('kasse', 'start')!;
    expect(start.getAttribute('aria-disabled')).toBe('true');
    expect(page('kasse')!.querySelector('[data-locked="updating"]')?.textContent).toContain('Ein Update ist nicht abgeschlossen');
    await click(start);
    await flush();
    expect(posts(mock)).toEqual([]);

    unmountAll();
    mock = setup(
      routes(
        { 'POST /api/v1/modules/imkerei/stop': [ok({ action: 'stop', module: 'imkerei' })] },
        [{ ...IMKEREI, update: 'restore_pending' }, { ...KASSE_STOPPED, update: 'updating' }],
      ),
    );
    await openPage('imkerei');
    const reason = page('imkerei')!.querySelector('[data-actions] [data-locked="restorePending"] p')!;
    expect(reason.textContent).toContain('wartet auf die Wiederherstellung seines Backups');
    expect(page('imkerei')!.querySelector('[data-actions] [data-locked] a[href="/hilfe/module#starten-anhalten"]')).not.toBeNull();
    // The card says it too, as its hint.
    expect(page('imkerei')!.querySelector('[data-hint="unfinished"]')?.textContent).toContain('wartet auf die Wiederherstellung');
    const backup = action('imkerei', 'backup')!;
    expect(backup.getAttribute('aria-disabled')).toBe('true');
    expect(backup.hasAttribute('disabled')).toBe(false);
    expect(backup.getAttribute('aria-describedby')?.split(' ')).toContain(reason.id);
    await click(backup);
    await flush();
    expect(openDialog()).toBeUndefined();
    expect(posts(mock)).toEqual([]);

    // Locked with a reason: the tooltip shows that reason, hidden from screen readers.
    expect(backup.nextElementSibling?.getAttribute('role')).toBe('tooltip');
    expect(backup.nextElementSibling?.getAttribute('aria-hidden')).toBe('true');
    expect(backup.nextElementSibling?.textContent).toBe(reason.textContent);
    const stop = action('imkerei', 'stop')!;
    expect(stop.hasAttribute('aria-disabled')).toBe(false);
    expect(stop.hasAttribute('aria-describedby')).toBe(false);
    // Removing is not locked amid an update: its tooltip says what follows.
    const remove = action('imkerei', 'remove')!;
    const removeIds = remove.getAttribute('aria-describedby')?.split(' ') ?? [];
    expect(removeIds.map((id) => document.getElementById(id)?.textContent)).toEqual([
      'Nimmt das Modul vom Server. Ob seine Daten bleiben, wählst du danach.',
    ]);
    await click(stop);
    await flush();
    await click(openDialog()!.querySelector('[data-action-submit]'));
    await flush();
    expect(posts(mock)).toEqual(['POST /api/v1/modules/imkerei/stop']);

    // While a job runs, every button is locked with the job as reason.
    for (const b of [action('imkerei', 'stop')!, action('imkerei', 'backup')!, action('imkerei', 'remove')!]) {
      expect(b.getAttribute('aria-disabled')).toBe('true');
      const ids = b.getAttribute('aria-describedby')?.split(' ') ?? [];
      expect(ids.map((id) => document.getElementById(id)?.textContent)).toEqual(['Gerade läuft ein Vorgang. Warte, bis er fertig ist.']);
      expect(b.nextElementSibling?.textContent).toBe('Gerade läuft ein Vorgang. Warte, bis er fertig ist.');
    }
    await click(action('imkerei', 'stop'));
    await click(action('imkerei', 'remove'));
    await flush();
    expect(openDialog()).toBeUndefined();
    expect(posts(mock)).toHaveLength(1);
  });

  it('says a busy module management below the buttons and keeps the page', async () => {
    setup(routes({ 'POST /api/v1/modules/kasse/start': [() => jsonResponse({ error: 'busy' }, 409)] }));
    await openPage('kasse');
    await click(action('kasse', 'start'));
    await flush();
    const error = page('kasse')!.querySelector('[data-actions] [data-action-error]')!;
    expect(error.textContent).toBe('Die Modulverwaltung arbeitet gerade an einem anderen Modul. Warte, bis sie fertig ist.');
    expect(error.getAttribute('aria-live')).toBe('assertive');
    expect(main().querySelector('[data-job]')).toBeNull();
    expect(action('kasse', 'start')?.hasAttribute('aria-disabled')).toBe(false);
  });

  it.each([
    ['start', 'kasse', 'POST /api/v1/modules/kasse/start', 'Starten'],
    ['backup', 'kasse', 'POST /api/v1/modules/backups', 'Sichern'],
  ])('shows that "%s" checks while the answer is open, and sends one click only', async (name, id, route, label) => {
    let answer: (r: Response) => void = () => {};
    const mock = setup(routes({ [route]: [() => new Promise<Response>((resolve) => (answer = resolve))] }));
    await openPage(id);
    const clicked = action(id, name)!;
    await click(clicked);
    expect(norm(clicked.textContent)).toBe('Wird geprüft …');
    const row = [...page(id)!.querySelectorAll('[data-actions] [role="group"] button')];
    expect(row.length).toBeGreaterThan(1);
    for (const b of row) {
      expect(b.getAttribute('aria-disabled')).toBe('true');
      expect(b.classList.contains('opacity-38')).toBe(false);
    }
    for (const b of row) await click(b);
    expect(posts(mock)).toEqual([route]);
    await act(async () => answer(jsonResponse({ error: 'busy' }, 409)));
    await flush();
    expect(norm(action(id, name)?.textContent)).toBe(label);
    expect(action(id, name)?.hasAttribute('aria-disabled')).toBe(false);
  });

  it('closes the question when the job fails and shows the error below the buttons that asked', async () => {
    setup(routes({ 'POST /api/v1/modules/backups': [() => jsonResponse({ error: 'busy' }, 409)] }));
    await openPage('imkerei');
    const backup = action('imkerei', 'backup')!;
    backup.focus();
    await click(backup);
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('[data-question="backup"]')).not.toBeNull();
    expect(dialog.querySelector('[data-action-error]')).toBeNull();
    await click(dialog.querySelector('[data-action-submit]'));
    await flush();
    expect(openDialog()).toBeUndefined();
    const error = page('imkerei')!.querySelector('[data-actions] [data-action-error]')!;
    expect(error.textContent).toBe('Die Modulverwaltung arbeitet gerade an einem anderen Modul. Warte, bis sie fertig ist.');
    expect(error.getAttribute('aria-live')).toBe('assertive');
    expect(document.activeElement).toBe(backup);
  });

  it('keeps the question open without an error when the confirmation is cancelled', async () => {
    stubWebAuthn();
    const mock = setup(routes({ 'POST /api/v1/modules/imkerei/stop': [() => jsonResponse({ error: 'reauth_required' }, 403)] }));
    await openPage('imkerei');
    await click(action('imkerei', 'stop'));
    await flush();
    const question = openDialog()!;
    await click(question.querySelector('[data-action-submit]'));
    await flush();
    const reauth = openDialog()!;
    expect(reauth).not.toBe(question);
    await click(button(reauth, 'Abbrechen')!);
    await flush();
    expect(openDialog()).toBe(question);
    expect(question.querySelector('[data-question="stop"]')).not.toBeNull();
    expect(norm(question.querySelector('[data-action-submit]')?.textContent)).toBe('Anhalten');
    for (const e of document.querySelectorAll('[data-action-error]')) expect(e.textContent).toBe('');
    expect(posts(mock)).toEqual(['POST /api/v1/modules/imkerei/stop']);
  });

  it('explains a backup without key, with the command folded away for the server, and links to the help', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const backupJob = { action: 'backup', module: 'kasse' };
    setup(
      routes({
        [JOBS]: [
          () => jsonResponse({ jobs: [] }),
          () => jsonResponse({ jobs: [job({ ...backupJob, state: 'failed', code: 'no_recipients', finished_at: '2026-10-26T09:01:00Z' })] }),
        ],
        'POST /api/v1/modules/backups': [ok(backupJob)],
      }),
    );
    await openPage('kasse');
    await click(action('kasse', 'backup'));
    await flush();
    await tick();
    const outcome = main().querySelector('[data-outcome="failed"]')!;
    expect(norm(outcome.querySelector('p')?.textContent)).toBe(
      'Vereinskasse ließ sich nicht sichern. Für Sicherungen fehlt der Schlüssel. Die Person, die den Server betreut, legt ihn einmalig an.',
    );
    const server = outcome.querySelector<HTMLDetailsElement>('details[data-server-details="no_recipients"]')!;
    expect(server.open).toBe(false);
    expect(norm(server.querySelector('summary')?.textContent)).toBe('Für die Person, die den Server betreut');
    expect(norm(server.querySelector('p')?.textContent)).toBe('Schlüssel einmalig anlegen: sudo vos-core backup keygen');
    expect(outcome.querySelector('a[href="/hilfe/backup#schluessel"]')?.textContent).toContain('So wird der Schlüssel angelegt');
  });
});

describe('removeModule', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('sends the typed confirmation unchanged, never the ID', async () => {
    const bodies: unknown[] = [];
    stubApi({
      routes: {
        'POST /api/v1/modules/imkerei/remove': (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ error: 'confirm_mismatch' }, 400);
        },
      },
    });
    await expect(removeModule('imkerei', true, 'Imkerei ')).rejects.toThrow();
    await expect(removeModule('imkerei', true)).rejects.toThrow();
    await expect(removeModule('imkerei', false, 'imkerei')).rejects.toThrow();
    expect(bodies).toEqual([{ purge: true, confirm: 'Imkerei ' }, { purge: true, confirm: '' }, { purge: false }]);
  });
});

describe('module job answers', () => {
  it('maps unknown codes to "failed" and refuses broken answers', () => {
    expect(toJob(job({ state: 'failed', code: 'exploded', finished_at: '2026-10-26T09:01:00Z' })).code).toBe('failed');
    expect(toJob(job()).code).toBeNull();
    expect(toJobs({ jobs: [job()] })).toHaveLength(1);
    expect(() => toJobs({ jobs: {} })).toThrow();
    expect(() => toJob(job({ action: 'migrate' }))).toThrow();
    // An update is read like any job.
    expect(toJob(job({ action: 'update', state: 'failed', code: 'consent_required', finished_at: '2026-10-26T09:01:00Z' }))).toMatchObject({
      action: 'update',
      code: 'consent_required',
    });
    expect(toJobs({ jobs: [job({ action: 'update' })] })).toHaveLength(1);
    expect(() => toJob(job({ all: 'yes' }))).toThrow();
    // Jobs started in the web terminal (start, stop, backup) show too.
    expect(toJob(job({ action: 'backup', module: '', all: true }))).toMatchObject({ action: 'backup', module: '', all: true });
    expect(toJob(job({ action: 'stop' }))).toMatchObject({ action: 'stop', all: false });
    expect(() => toJob(job({ state: 'done' }))).toThrow();
    expect(toCatalog(CATALOG_BODY)[0]).toMatchObject({ id: 'kasse', memoryMB: 256, cpu: 0.5, egress: true, database: 'postgres' });
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], database: 'mysql' }] })).toThrow();
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], permissions: 'core.members.read' }] })).toThrow();
    expect(toCatalog(CATALOG_BODY)[1]).toMatchObject({
      manifestSha256: 'b'.repeat(64),
      installedVersion: '2026.10.0',
      updateAvailable: false,
      consent: [],
    });
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], manifest_sha256: undefined }] })).toThrow();
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], manifest_sha256: 'A'.repeat(64) }] })).toThrow();
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], update_available: 'yes' }] })).toThrow();
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], consent: 'permissions' }] })).toThrow();
  });
});

// One app per test: rendering every end state in one test kept all earlier
// apps (with their job poll) mounted until afterEach and took over 5 s under load.
describe.each(['de', 'en'] as const)('module management translations in %s', (language) => {
  let missing: string[];
  const i18nOptions = {
    fallbackLng: false as const,
    parseMissingKeyHandler: (key: string) => {
      missing.push(key);
      return key;
    },
  };
  beforeEach(() => {
    missing = [];
  });

  it('knows image_not_found', () => {
    expect(JOB_CODES).toContain('image_not_found');
  });

  const codes: readonly string[] = JOB_CODES;
  const ends = [
    ...codes.map((code, i) => ({
      name: `failed with ${code}`,
      end: job({ id: String(i).padStart(32, '0'), state: 'failed', code, finished_at: '2026-10-26T09:01:00Z', action: i % 2 ? 'remove' : 'install' }),
    })),
    { name: 'installed', end: done() },
    { name: 'removed', end: done({ action: 'remove' }) },
    { name: 'removed with its data', end: done({ action: 'remove', purge: true }) },
    { name: 'started', end: done({ action: 'start' }) },
    { name: 'stopped', end: done({ action: 'stop' }) },
    { name: 'backed up', end: done({ action: 'backup' }) },
    { name: 'updated', end: done({ action: 'update' }) },
    { name: 'update failed', end: job({ action: 'update', state: 'failed', code: 'consent_required', finished_at: '2026-10-26T09:01:00Z' }) },
    { name: 'all backed up', end: done({ action: 'backup', module: '', all: true }) },
    ...['start', 'stop', 'backup'].map((action) => ({
      name: `${action} failed`,
      end: job({ action, state: 'failed', code: 'updating', finished_at: '2026-10-26T09:01:00Z' }),
    })),
    {
      name: 'backup of all failed',
      end: job({ action: 'backup', module: '', all: true, state: 'failed', code: 'failed', finished_at: '2026-10-26T09:01:00Z' }),
    },
  ];
  it.each(ends)('renders the progress and the outcome "$name" without missing keys', async ({ end }) => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] })],
      [JOBS]: [() => jsonResponse({ jobs: [{ ...end, state: 'running', code: '', finished_at: null }] }), () => jsonResponse({ jobs: [end] })],
    });
    const app = await renderApp({ path: PATH, settings: { scheme: 'system', language }, i18nOptions });
    await flush();
    await flush();
    await tick();
    expect(app.container.querySelector('[data-outcome]')).not.toBeNull();
    expect(missing).toEqual([]);
  });

  it('renders the module actions, their questions and locks without missing keys', async () => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [{ ...IMKEREI, update: 'restore_pending' }, { ...KASSE_NEW, state: 'stopped', update: 'updating' }] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
    });
    const app = await renderApp({ path: PATH, settings: { scheme: 'system', language }, i18nOptions });
    await flush();
    for (const id of ['imkerei', 'kasse']) {
      await click(app.container.querySelector(`[data-module="${id}"] [data-menu]`));
      expect(app.container.querySelectorAll('[data-menu-item][aria-disabled="true"]').length).toBeGreaterThan(0);
      await click(app.container.querySelector(`[data-module="${id}"] [data-menu]`));
    }
    await click(app.container.querySelector('[data-menu="page"]'));
    expect(app.container.querySelector('[data-menu-item="backup-all"]')).not.toBeNull();
    unmountAll();
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [{ ...IMKEREI, update: 'restore_pending' }] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
    });
    const page = await renderApp({ path: `${PATH}/imkerei`, settings: { scheme: 'system', language }, i18nOptions });
    await flush();
    expect(page.container.querySelector('[data-actions] [data-locked]')).not.toBeNull();
    await click(page.container.querySelector('[data-action="stop"]'));
    await flush();
    expect(openDialog()?.querySelector('[data-question="stop"]')).not.toBeNull();
    await click(button(openDialog()!, language === 'de' ? 'Abbrechen' : 'Cancel')!);
    expect(missing).toEqual([]);
  });

  it('renders the question before backing up an SQLite module without missing keys', async () => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
    });
    const app = await renderApp({ path: `${PATH}/imkerei`, settings: { scheme: 'system', language }, i18nOptions });
    await flush();
    await click(app.container.querySelector('[data-action="backup"]'));
    await flush();
    expect(openDialog()?.querySelector('[data-question="backup"]')).not.toBeNull();
    expect(missing).toEqual([]);
  });

  it('renders the dialogs and their errors without missing keys', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [...CATALOG_BODY.modules, { ...CATALOG_BODY.modules[0], id: 'leer', database: '', permissions: [] }] })],
      'POST /api/v1/modules/kasse/install': [() => jsonResponse({ error: 'supervisor_unavailable' }, 503)],
      'POST /api/v1/modules/imkerei/remove': [() => jsonResponse({ error: 'internal' }, 500)],
    });
    const app = await renderApp({ path: `${PATH}?tab=add`, settings: { scheme: 'system', language }, i18nOptions });
    await flush();
    await click(app.container.querySelector('[data-add="kasse"]'));
    await flush();
    await toSummary();
    await click(openDialog()!.querySelector('[data-install]'));
    await flush();
    expect(openDialog()?.querySelector('[data-install-error]')?.textContent).not.toBe('');
    await click(button(openDialog()!, language === 'de' ? 'Abbrechen' : 'Cancel')!);
    await click(app.container.querySelector('[data-tab="installed"]'));
    await click(app.container.querySelector('[data-module="imkerei"] [data-menu]'));
    await click(app.container.querySelector('[data-menu-item="remove"]'));
    await flush();
    await click(openDialog()!.querySelector('[data-purge]'));
    await type(openDialog()!.querySelector('[data-purge-warning] input'), 'imkerei');
    await click(openDialog()!.querySelector('[data-remove-submit]'));
    await flush();
    expect(openDialog()?.querySelector('[data-remove-error]')?.textContent).not.toBe('');
    expect(missing).toEqual([]);
  });
});

describe('a module that reads postal addresses', () => {
  const addressCatalog = (over: Record<string, unknown> = {}) => ({
    modules: [
      {
        ...CATALOG_BODY.modules[0],
        permissions: ['core.register.read', 'core.register.address'],
        ...over,
      },
    ],
  });

  async function addDialog(catalog: unknown, posted: unknown[], language: 'de' | 'en' = 'de') {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(catalog)],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          posted.push(JSON.parse(String(init?.body)));
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open(language, 'add');
    await click(main().querySelector('[data-add="kasse"]'));
    await flush();
    return openDialog()!;
  }

  it('installs only after the tick of its own, and sends it', async () => {
    const posted: unknown[] = [];
    const entry = await addDialog(addressCatalog(), posted);
    const box = entry.querySelector<HTMLElement>('[data-address-consent]')!;
    expect(norm(box.querySelector('p')?.textContent)).toBe(
      'Anschriften von Mitgliedern lesen: Straße, PLZ, Ort und Land einzelner Mitglieder, wenn das Modul einen Beleg ausstellt (etwa eine Zuwendungsbestätigung). Jeder Abruf wird mit Anzahl im Prüfprotokoll festgehalten.',
    );
    expect(norm(box.querySelector('label')?.textContent)).toBe('Ich erlaube diesem Modul, Anschriften von Mitgliedern zu lesen.');
    // Below the list of rights, which does not repeat it.
    const list = entry.querySelector('[data-permissions]')!;
    expect([...list.querySelectorAll('li')].map((li) => li.textContent)).toEqual([
      'Mitgliederregister lesen: Namen, Ein-/Austritt und Mitgliedsnummer aller Mitglieder',
    ]);
    expect(list.compareDocumentPosition(box) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // "Next" waits for the tick, with the reason.
    const next = entry.querySelector<HTMLElement>('[data-wizard-next]')!;
    expect(next.getAttribute('aria-disabled')).toBe('true');
    const waiting = entry.querySelector<HTMLElement>('[data-address-consent-waiting]')!;
    expect(waiting.textContent).toBe('Bitte zuerst das Häkchen setzen.');
    expect(next.getAttribute('aria-describedby')?.split(' ')).toContain(waiting.id);
    expect(box.querySelector('a')?.getAttribute('href')).toBe('/hilfe/module#installieren');
    await click(next);
    await flush();
    expect(entry.querySelector('[data-wizard-step]')?.textContent).toBe('Schritt 1 von 2');
    expect(entry.querySelector('[data-install]')).toBeNull();

    const check = box.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    expect(check.checked).toBe(false);
    await click(check);
    expect(next.hasAttribute('aria-disabled')).toBe(false);
    expect(entry.querySelector('[data-address-consent-waiting]')).toBeNull();
    await toSummary();
    // The summary names it.
    expect(entry.querySelector('[data-wizard-address]')?.textContent).toBe('Das Modul darf Anschriften lesen');
    // Back to the first step: the tick is still set.
    await click(entry.querySelector('[data-wizard-back]'));
    expect(entry.querySelector<HTMLInputElement>('[data-address-consent-check]')?.checked).toBe(true);
    await toSummary();
    await click(button(entry, 'Hinzufügen')!);
    await flush();
    expect(posted).toEqual([{ ...KASSE_BINDING, address_consent: true }]);
  });

  it('asks nothing when the module may read addresses already, or does not want to', async () => {
    let posted: unknown[] = [];
    let entry = await addDialog(addressCatalog({ address_consented: true }), posted);
    expect(entry.querySelector('[data-address-consent]')).toBeNull();
    await toSummary();
    expect(entry.querySelector('[data-wizard-address]')).toBeNull();
    await click(button(entry, 'Hinzufügen')!);
    await flush();
    expect(posted).toEqual([KASSE_BINDING]);

    unmountAll();
    posted = [];
    entry = await addDialog(CATALOG_BODY, posted);
    expect(entry.querySelector('[data-address-consent]')).toBeNull();
  });

  it('has the texts in English', async () => {
    const entry = await addDialog(addressCatalog(), [], 'en');
    const box = entry.querySelector('[data-address-consent]')!;
    expect(norm(box.querySelector('p')?.textContent)).toBe(
      'Read postal addresses of members: street, postal code, city and country of single members when the module issues a document (such as a donation receipt). Every call is recorded with its count in the audit log.',
    );
    expect(norm(box.querySelector('label')?.textContent)).toBe('I allow this module to read postal addresses of members.');
  });

  it('"Set up" shows the tick for a module without consent and sends it', async () => {
    const bodies: unknown[] = [];
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(addressCatalog())],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open();
    const kasse = card('kasse')!;
    const box = kasse.querySelector<HTMLElement>('[data-address-consent]')!;
    expect(box).not.toBeNull();
    const setUp = kasse.querySelector<HTMLButtonElement>('[data-set-up]')!;
    expect(setUp.getAttribute('aria-disabled')).toBe('true');
    const waiting = kasse.querySelector<HTMLElement>('[data-address-consent-waiting]')!;
    expect(setUp.getAttribute('aria-describedby')?.split(' ')).toContain(waiting.id);
    await click(setUp);
    await flush();
    expect(bodies).toEqual([]);
    await click(box.querySelector('input[type="checkbox"]'));
    expect(setUp.hasAttribute('aria-disabled')).toBe(false);
    await click(setUp);
    await flush();
    expect(bodies).toEqual([{ ...KASSE_BINDING, address_consent: true }]);
  });

  it('"Set up" asks nothing when the module has the consent', async () => {
    const bodies: unknown[] = [];
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(addressCatalog({ address_consented: true }))],
      'POST /api/v1/modules/kasse/install': [
        (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ job: job() }, 202);
        },
      ],
    });
    await open();
    expect(card('kasse')!.querySelector('[data-address-consent]')).toBeNull();
    await click(card('kasse')!.querySelector('[data-set-up]'));
    await flush();
    expect(bodies).toEqual([KASSE_BINDING]);
  });

  it('explains consent_required', async () => {
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'POST /api/v1/modules/kasse/install': [() => jsonResponse({ error: 'consent_required' }, 409)],
    });
    await open('de', 'add');
    await click(main().querySelector('[data-add]'));
    await flush();
    await toSummary();
    await click(button(openDialog()!, 'Hinzufügen')!);
    await flush();
    const text = openDialog()?.querySelector('[data-install-error]')?.textContent;
    expect(text).toContain('Ohne deine Zustimmung läuft es weiter, nur ohne Anschriften.');
    expect(text).not.toContain('Entfernen');
  });
});
