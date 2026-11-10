import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi, unmountAll } from '@/test/render';
import { type } from '@/test/members';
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

type Answer = (init?: RequestInit) => Response;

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

async function open(language: 'de' | 'en' = 'de') {
  const app = await renderApp({ path: PATH, settings: { scheme: 'system', language } });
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

describe('installing a module', () => {
  it('has no "Add module" without core.modules.manage or without a connected supervisor', async () => {
    // Several apps one after the other, each unmounted before the next opens.
    const add = (app: { container: HTMLElement }) => app.container.querySelector('main [data-add]');
    let mock = setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })] }, rightsOnly('core.system.read'));
    let app = await open();
    expect(add(app)).toBeNull();
    expect(app.container.querySelector('article[data-module="imkerei"] [data-menu]')).toBeNull();
    expect(calls(mock)).not.toContain(JOBS);

    unmountAll();
    mock = setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'off', modules: [IMKEREI] })] });
    app = await open();
    expect(add(app)).toBeNull();
    expect(app.container.querySelector('[data-menu]')).toBeNull();
    expect(calls(mock)).not.toContain(JOBS);

    unmountAll();
    setup({ [OVERVIEW]: [() => jsonResponse({ supervisor: 'unavailable', modules: [] })] });
    app = await open();
    expect(add(app)).toBeNull();

    unmountAll();
    // core.modules.manage alone opens the page and offers it.
    setup(
      { [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })], [JOBS]: [() => jsonResponse({ jobs: [] })] },
      rightsOnly('core.modules.manage'),
    );
    app = await open();
    expect(norm(add(app)?.textContent)).toBe('Modul hinzufügen');
    expect(app.container.querySelector('article[data-module="imkerei"] [data-menu]')).not.toBeNull();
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
    await open();
    await click(main().querySelector('[data-add]'));
    await flush();
    const dialog = openDialog()!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Modul hinzufügen');
    // Only modules that are not installed.
    expect([...dialog.querySelectorAll('article h3')].map((h) => h.textContent)).toEqual(['Vereinskasse']);
    const entry = dialog.querySelector('[data-catalog="kasse"]')!;
    expect(norm(entry.textContent)).toContain('Version 2026.10.1');
    expect(norm(entry.querySelector('[data-limits]')?.textContent)).toBe('Speicher bis 256 MB · Rechenzeit bis 0,5 Kerne');
    expect(entry.textContent).toContain('Eigene Datenbank (PostgreSQL)');
    expect(norm(entry.querySelector('[data-egress]')?.textContent)).toBe('Braucht Internet');
    expect([...entry.querySelectorAll('[data-permissions] li')].map((li) => li.textContent)).toEqual([
      'Mitglieder lesen',
      'E-Mails senden',
      'kasse.unknown',
    ]);
    expect(dialog.querySelector('a[href="/hilfe/module#installieren"]')).not.toBeNull();

    await click(button(entry, 'Installieren')!);
    await flush();
    expect(posted?.body).toBeUndefined();
    expect(openDialog()).toBeUndefined();
    const progress = main().querySelector('[data-job="running"]')!;
    expect(progress.textContent).toContain('Vereinskasse wird installiert …');
    const bar = progress.querySelector('[role="progressbar"]')!;
    expect(bar.getAttribute('aria-label')).toBe('Vereinskasse wird installiert …');
    expect(bar.hasAttribute('aria-valuenow')).toBe(false);
    // No second job while one runs.
    expect(main().querySelector('[data-add]')).toBeNull();
    expect(card('imkerei')?.querySelector('[data-menu]')).toBeNull();

    await tick(); // still running
    expect(main().querySelector('[data-job]')).not.toBeNull();
    expect(calls(mock).filter((c) => c === OVERVIEW)).toHaveLength(1);
    await tick(); // done
    expect(main().querySelector('[data-job]')).toBeNull();
    const outcome = main().querySelector('[data-outcome="succeeded"]')!;
    expect(outcome.textContent).toContain('Vereinskasse ist installiert.');
    expect(outcome.closest('[aria-live="polite"]')).not.toBeNull();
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
    await open();
    await click(main().querySelector('[data-add]'));
    await flush();
    await click(button(openDialog()!, 'Installieren')!);
    await flush();
    const reauth = openDialog()!;
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    // Cancelled: nothing runs, no error text.
    await click(button(reauth, 'Abbrechen')!);
    await flush();
    const add = openDialog()!;
    expect(add.querySelector('h2')?.textContent).toBe('Modul hinzufügen');
    expect(add.querySelector('[data-install-error]')?.textContent).toBe('');
    expect(main().querySelector('[data-job]')).toBeNull();
    expect(calls(mock).filter((c) => c === 'POST /api/v1/modules/kasse/install')).toHaveLength(1);
  });

  it('explains a busy supervisor and a missing catalog entry', async () => {
    const answers = [() => jsonResponse({ error: 'busy' }, 409), () => jsonResponse({ error: 'not_in_catalog' }, 404)];
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'POST /api/v1/modules/kasse/install': answers,
    });
    await open();
    await click(main().querySelector('[data-add]'));
    await flush();
    await click(button(openDialog()!, 'Installieren')!);
    await flush();
    expect(openDialog()?.querySelector('[data-install-error]')?.textContent).toBe(
      'Der Supervisor arbeitet gerade an einem anderen Modul. Warte, bis er fertig ist.',
    );
    await click(button(openDialog()!, 'Installieren')!);
    await flush();
    expect(openDialog()?.querySelector('[data-install-error]')?.textContent).toBe('Dieses Modul steht nicht mehr im Katalog.');
  });

  it('shows a job that runs already after a reload, and its failure in everyday words', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [
        () => jsonResponse({ jobs: [job(), done({ id: 'f'.repeat(32), module: 'imkerei' })] }),
        () => jsonResponse({ jobs: [job({ state: 'failed', code: 'pull_failed', finished_at: '2026-10-26T09:01:00Z' })] }),
      ],
    });
    await open();
    await flush();
    // The name is not known yet: the ID stands in.
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('kasse wird installiert …');
    await tick();
    const outcome = main().querySelector('[data-outcome="failed"]')!;
    expect(norm(outcome.textContent)).toBe(
      'kasse ließ sich nicht installieren. Das Modul ließ sich nicht herunterladen. Prüfe die Internetverbindung des Servers.',
    );
    expect(outcome.querySelector('svg')).not.toBeNull();
    await click(outcome.querySelector('button[aria-label="Ausblenden"]'));
    expect(main().querySelector('[data-outcome]')).toBeNull();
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
    expect(text).toContain('kasse ließ sich nicht installieren. Diese Version des Moduls gibt es (noch) nicht zum Herunterladen.');
    expect(text).not.toContain('Prüfe die Internetverbindung');
  });
});

describe('removing a module', () => {
  async function openRemove(post: Answer = () => jsonResponse({ job: job({ action: 'remove', module: 'imkerei' }) }, 202)) {
    const mock = setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      'POST /api/v1/modules/imkerei/remove': [post],
    });
    await open();
    const menuButton = card('imkerei')!.querySelector<HTMLButtonElement>('[data-menu]')!;
    expect(menuButton.getAttribute('aria-label')).toBe('Weitere Aktionen für Imkerei');
    expect(menuButton.getAttribute('aria-expanded')).toBe('false');
    await click(menuButton);
    expect(menuButton.getAttribute('aria-expanded')).toBe('true');
    const item = card('imkerei')!.querySelector('[role="menu"] [role="menuitem"]')!;
    expect(document.activeElement).toBe(item);
    await click(item);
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
    await click(card('imkerei')!.querySelector('[role="menuitem"]'));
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
    const mock = setup({
      [OVERVIEW]: [
        () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_NEW] }),
        () => jsonResponse({ supervisor: 'ok', modules: [IMKEREI, KASSE_READY] }),
      ],
      [JOBS]: [() => jsonResponse({ jobs: [] }), () => jsonResponse({ jobs: [done()] })],
      [CATALOG]: [() => jsonResponse(CATALOG_BODY)],
      'POST /api/v1/modules/kasse/install': [
        () => {
          n++;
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
      'Der Supervisor arbeitet gerade an einem anderen Modul. Warte, bis er fertig ist.',
    );

    await click(setUp());
    await flush();
    expect(main().querySelector('[data-job="running"]')?.textContent).toContain('Vereinskasse wird installiert …');
    expect(card('kasse')?.querySelector('[data-set-up]')).toBeNull();
    await tick();
    expect(main().querySelector('[data-outcome="succeeded"]')?.textContent).toContain('Vereinskasse ist installiert.');
    expect(card('kasse')?.querySelector('[data-sign-in-missing]')).toBeNull();
    expect(card('kasse')?.querySelector('a[href="https://kasse-abcdefgh.verein.example/"]')).not.toBeNull();
    expect(calls(mock).filter((c) => c === 'POST /api/v1/modules/kasse/install')).toHaveLength(3);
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

  it('shows a confirmation that does not match', async () => {
    const { dialog } = await openRemove(() => jsonResponse({ error: 'confirm_mismatch' }, 400));
    await click(dialog.querySelector('[data-remove-submit]'));
    await flush();
    expect(dialog.querySelector('[data-remove-error]')?.textContent).toBe('Die Modul-ID stimmt nicht.');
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
    expect(() => toJob(job({ action: 'update' }))).toThrow();
    expect(() => toJob(job({ all: 'yes' }))).toThrow();
    // Jobs started in the web terminal (start, stop, backup) show too.
    expect(toJob(job({ action: 'backup', module: '', all: true }))).toMatchObject({ action: 'backup', module: '', all: true });
    expect(toJob(job({ action: 'stop' }))).toMatchObject({ action: 'stop', all: false });
    expect(() => toJob(job({ state: 'done' }))).toThrow();
    expect(toCatalog(CATALOG_BODY)[0]).toMatchObject({ id: 'kasse', memoryMB: 256, cpu: 0.5, egress: true, database: 'postgres' });
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], database: 'mysql' }] })).toThrow();
    expect(() => toCatalog({ modules: [{ ...CATALOG_BODY.modules[0], permissions: 'core.members.read' }] })).toThrow();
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

  it('renders the dialogs and their errors without missing keys', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    setup({
      [OVERVIEW]: [() => jsonResponse({ supervisor: 'ok', modules: [IMKEREI] })],
      [JOBS]: [() => jsonResponse({ jobs: [] })],
      [CATALOG]: [() => jsonResponse({ modules: [...CATALOG_BODY.modules, { ...CATALOG_BODY.modules[0], id: 'leer', database: '', permissions: [] }] })],
      'POST /api/v1/modules/kasse/install': [() => jsonResponse({ error: 'supervisor_unavailable' }, 503)],
      'POST /api/v1/modules/imkerei/remove': [() => jsonResponse({ error: 'internal' }, 500)],
    });
    const app = await renderApp({ path: PATH, settings: { scheme: 'system', language }, i18nOptions });
    await flush();
    await click(app.container.querySelector('[data-add]'));
    await flush();
    await click(openDialog()!.querySelector('[data-catalog="kasse"] button'));
    await flush();
    expect(openDialog()?.querySelector('[data-install-error]')?.textContent).not.toBe('');
    await click(button(openDialog()!, language === 'de' ? 'Abbrechen' : 'Cancel')!);
    await click(app.container.querySelector('[data-menu]'));
    await click(app.container.querySelector('[role="menuitem"]'));
    await flush();
    await click(openDialog()!.querySelector('[data-purge]'));
    await type(openDialog()!.querySelector('[data-purge-warning] input'), 'imkerei');
    await click(openDialog()!.querySelector('[data-remove-submit]'));
    await flush();
    expect(openDialog()?.querySelector('[data-remove-error]')?.textContent).not.toBe('');
    expect(missing).toEqual([]);
  });
});
