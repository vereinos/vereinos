import type { Page, Route } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// The setup wizard of a module (provides.setup, docs/schreibtisch.md): the
// card "Testmodul einrichten" among the open assistants of the desk, the
// button in the module overview and "Einstellungen jetzt vornehmen" after
// the install, each leading to the address of the module plus
// setup.path; without the right of the wizard (allowed: false) neither
// button nor link.
//
// The core of --core runs without vos-supervisor and without a module
// behind a route, so the flow plays the module like module-aktionen.spec.ts
// (overview, catalog, jobs and install by page.route) and
// gaeste-modul.spec.ts (the module host serves a page). The desk is the
// core's real answer with the card of the test module added, as the cache
// of the core (core/internal/modsetup, tested in Go) would give it. The
// test module exists in this flow only.
const t = texts('app');

const MODULE_URL = 'http://einrichttest-p4w8zq2c.localhost:8300/';
const SETUP_PATH = '/einrichten';
const SETUP_URL = MODULE_URL.replace(/\/$/, '') + SETUP_PATH;
const NAME = { de: 'Testmodul', en: 'Test module' };
const JOB_ID = 'fedcba9876543210fedcba9876543210';

const MODULE_PAGE = `<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Testmodul einrichten</title>
</head>
<body>
<main><h1>Testmodul einrichten</h1><p>Schritt 2 von 3: die Einstellungen des Moduls.</p></main>
</body>
</html>`;

const catalogEntry = (installed: boolean) => ({
  id: 'einrichttest',
  name: NAME,
  version: '2026.11.0',
  database: 'sqlite',
  egress: false,
  ingress: true,
  resources: { memory_mb: 64, cpu: 0.5 },
  permissions: [],
  installed,
  publisher: 'vereinos',
  manifest_sha256: 'c'.repeat(64),
  installed_version: installed ? '2026.11.0' : '',
  update_available: false,
  consent: [],
  image: 'codeberg.org/oerm/vereinos-einrichttest',
  ingress_path: '/',
  unsupported: [],
  previous: installed
    ? { version: '2026.11.0', image: 'codeberg.org/oerm/vereinos-einrichttest', egress: false, ingress_path: '/', permissions: [] }
    : null,
});
const installJob = (state: 'running' | 'succeeded') => ({
  id: JOB_ID,
  action: 'install',
  module: 'einrichttest',
  purge: false,
  state,
  code: '',
  // Fresh, so the bar shows a few seconds as in real use.
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: state === 'running' ? null : '2026-11-23T09:01:00Z',
});

/** Plays the module side of the overview; allowed is the right of the wizard. */
async function playModules(page: Page) {
  const state = { started: false, finished: false, allowed: true };
  const module = () => ({
    id: 'einrichttest',
    name: NAME,
    version: '2026.11.0',
    managed: true,
    installed_at: '2026-11-23T09:01:00Z',
    state: 'running',
    sign_in: true,
    disturbed: false,
    resources: { memory_limit_mb: 64, cpu_limit: 0.5, memory_used_bytes: 20 * 1024 * 1024, cpu_percent: 1 },
    update: '',
    setup: { state: 'open', url: state.allowed ? SETUP_URL : null, allowed: state.allowed },
  });
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({ json: { supervisor: 'ok', modules: state.finished ? [module()] : [] } }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [catalogEntry(state.finished)] } }));
  await page.route('**/api/v1/modules/jobs', (route) =>
    route.fulfill({ json: { jobs: state.started ? [installJob(state.finished ? 'succeeded' : 'running')] : [] } }),
  );
  await page.route('**/api/v1/modules/einrichttest/install', (route) => {
    state.started = true;
    return route.fulfill({ status: 202, json: { job: installJob('running') } });
  });
  return state;
}

/**
 * Adds the test module through the assistant in the tab "Add", closes it
 * while the job runs, waits for the finish above the tabs and goes back
 * to the installed modules.
 */
async function install(page: Page, state: { finished: boolean }) {
  await page.getByRole('tab', { name: startsWith(t('modules.tabs.addPlain')) }).click();
  await page.getByRole('article', { name: 'Testmodul' }).getByRole('button', { name: t('modules.catalog.add') }).click();
  const dialog = page.getByRole('dialog', { name: t('modules.catalog.dialogTitle', { name: 'Testmodul' }) });
  await dialog.getByRole('button', { name: t('modules.wizard.next') }).click();
  await dialog.locator('button[data-install]').click();
  await dialog.getByRole('button', { name: t('modules.wizard.close') }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('region', { name: t('modules.job.install', { name: 'Testmodul' }) })).toBeVisible();
  state.finished = true;
  const outcome = page.locator('[data-finish-section]');
  await expect(outcome.getByRole('heading', { level: 2 })).toHaveText(t('modules.finish.ready', { name: 'Testmodul' }));
  await page.locator('[role="tab"][data-tab="installed"]').click();
  return outcome;
}

test('Assistent eines Moduls einrichten', async ({ page, vos }) => {
  // The desk: the real answer of the core with the card of the test module.
  // The desk asks with ?tz=…, which a glob without the query misses.
  await page.route((url) => url.pathname === '/api/v1/desk', async (route: Route) => {
    const real = await route.fetch();
    if (!real.ok()) return route.fulfill({ response: real });
    const body = (await real.json()) as { active: string[]; sections: Record<string, unknown[]> };
    const card = {
      source: 'core.modsetup',
      id: 'einrichttest',
      title: { byLang: { de: 'Testmodul einrichten', en: 'Set up Test module' } },
      url: SETUP_URL,
      step: { done: 1, total: 3 },
    };
    const active = body.active.includes('wizards') ? body.active : [...body.active, 'wizards'];
    return route.fulfill({ response: real, json: { ...body, active, sections: { ...body.sections, wizards: [...(body.sections.wizards ?? []), card] } } });
  });
  await page.route(`${MODULE_URL}**`, (route) => route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: MODULE_PAGE }));

  await page.goto('/');
  const wizards = page.getByRole('region', { name: t('desk.wizards.title') });
  const card = wizards.getByRole('article', { name: 'Testmodul einrichten' });
  await expect(card).toBeVisible();
  await expect(card.getByText(t('desk.wizards.progress', { done: 1, total: 3 }))).toBeVisible();
  const next = card.getByRole('link', { name: t('desk.wizards.continue') });
  await expect(next).toHaveAttribute('href', SETUP_URL);
  await card.scrollIntoViewIfNeeded();
  await vos.check('Schreibtisch: Karte des Moduls');

  await next.click();
  await expect(page).toHaveURL(SETUP_URL);
  await expect(page.getByRole('heading', { level: 1, name: 'Testmodul einrichten' })).toBeVisible();
  await vos.check('Assistent im Modul');

  // The module overview: install, then "Einstellungen jetzt vornehmen" and the button of the card.
  const modules = await playModules(page);
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(page.getByRole('heading', { level: 1, name: t('modules.title') })).toBeVisible();
  const outcome = await install(page, modules);
  const now = outcome.getByRole('link', { name: t('modules.setup.now') });
  await expect(now).toHaveAttribute('href', SETUP_URL);
  await expect(outcome.getByText(t('modules.setup.needed', { name: 'Testmodul' }))).toBeVisible();
  const moduleCard = page.getByRole('article', { name: 'Testmodul' });
  const start = moduleCard.getByRole('link', { name: t('modules.setup.button') });
  await expect(moduleCard.locator('[data-hint="setup"]')).toHaveText(t('modules.hint.setupOpen'));
  await expect(start).toHaveAttribute('href', SETUP_URL);
  await vos.check('Nach dem Installieren');

  // Without the right of the wizard: no button, no link.
  modules.started = false;
  modules.finished = false;
  modules.allowed = false;
  // The exception of a phone for this area holds for the tab, also after a reload.
  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: t('modules.title') })).toBeVisible();
  const without = await install(page, modules);
  await expect(moduleCard).toBeVisible();
  await expect(without.locator('[data-setup-now]')).toHaveCount(0);
  await expect(without.getByRole('link')).toHaveCount(0);
  await expect(moduleCard.locator('[data-setup]')).toHaveCount(0);
  await expect(moduleCard.getByRole('link', { name: t('modules.setup.button') })).toHaveCount(0);
  await vos.check('Ohne Recht');
});
