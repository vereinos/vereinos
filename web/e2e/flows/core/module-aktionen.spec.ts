import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { desktopView, onPhone } from '../../src/desktop.ts';

// Start, stop and back up from the card menu of the module overview
// (/verwaltung/module) and on the page of a module (/verwaltung/module/<id>).
// The core of --core runs without vos-supervisor, so the test plays the
// core like terminal.spec.ts: page.route answers the overview (supervisor
// connected, a running SQLite module and one locked by an unfinished
// update), the catalog, the jobs and the POSTs. The real CSP of the core
// page applies throughout. The 409 answers are wanted (vos.expectAnswer).
const t = texts('app');

const JOB_ID = '0123456789abcdef0123456789abcdef';
const resources = { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 };
const imkerei = (state: string) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state,
  sign_in: true,
  disturbed: false,
  resources: state === 'running' ? resources : { ...resources, memory_used_bytes: 0, cpu_percent: 0 },
  update: '',
});
const kasse = {
  id: 'kasse',
  name: { de: 'Vereinskasse', en: 'Till' },
  version: '2026.10.1',
  managed: true,
  installed_at: '2026-10-26T09:01:00Z',
  state: 'stopped',
  sign_in: true,
  disturbed: false,
  resources: { memory_limit_mb: 256, cpu_limit: 0.5, memory_used_bytes: 0, cpu_percent: 0 },
  update: 'restore_pending',
};
const catalogEntry = (id: string, name: Record<string, string>, database: string, publisher = 'vereinos') => ({
  id,
  name,
  version: '2026.10.0',
  database,
  egress: false,
  ingress: false,
  resources: { memory_mb: 256, cpu: 0.5 },
  permissions: [],
  installed: true,
  publisher,
  manifest_sha256: '0'.repeat(64),
  installed_version: '2026.10.0',
  update_available: false,
  consent: [],
  image: `codeberg.org/oerm/vereinos-${id}`,
  ingress_path: '',
  unsupported: [],
  previous: { version: '2026.10.0', image: `codeberg.org/oerm/vereinos-${id}`, egress: false, ingress_path: '', permissions: [] },
});
const RIDES_HINT = {
  role: 'mitfahren-fahrten',
  name: { de: 'Fahrten anbieten', en: 'Offer rides' },
  rights: ['mitfahren.fahrten'],
  right_names: { 'mitfahren.fahrten': { de: 'Fahrten anbieten', en: 'Offer rides' } },
  state: 'create',
  missing: ['mitfahren.fahrten'],
  role_name: '',
  role_rights: [],
  holders: 0,
  allowed: true,
  reason: '',
};
const INSTALL_ID = 'fedcba9876543210fedcba9876543210';
const installJob = (state: 'running' | 'succeeded') => ({
  id: INSTALL_ID,
  action: 'install',
  module: 'mitfahren',
  purge: false,
  state,
  code: '',
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: state === 'running' ? null : '2026-11-11T09:01:00Z',
});
const mitfahren = {
  id: 'mitfahren',
  name: { de: 'Mitfahrbörse', en: 'Ride sharing' },
  version: '2026.10.0',
  managed: true,
  installed_at: '2026-11-11T09:01:00Z',
  state: 'running',
  sign_in: true,
  url: 'http://mitfahren-q8z3k1wd.localhost:8300/',
  disturbed: false,
  resources,
  update: '',
  // Set up already: one step done of three on the card.
  setup: { state: 'done', url: 'http://mitfahren-q8z3k1wd.localhost:8300/einrichten', allowed: true },
};
const stopJob = (state: 'running' | 'succeeded') => ({
  id: JOB_ID,
  action: 'stop',
  module: 'imkerei',
  purge: false,
  state,
  code: '',
  // Fresh, so the bar shows a few seconds as in real use.
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: state === 'running' ? null : '2026-11-11T09:00:20Z',
});

test('Module starten, anhalten und sichern', async ({ page, vos }) => {
  let stopBusy = true;
  let stopped = false;
  let finished = false;
  // Adding the module of acme: none, running, done.
  let adding: 'none' | 'running' | 'done' = 'none';
  // Holds the answer to "Start" until the flow has seen the button wait.
  let releaseStart: (() => void) | undefined;
  const posts: string[] = [];
  vos.expectAnswer('/api/v1/modules/imkerei/stop', 409);
  vos.expectAnswer('/api/v1/modules/imkerei/start', 409);
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({
      json: { supervisor: 'ok', modules: [imkerei(finished ? 'stopped' : 'running'), kasse, ...(adding === 'done' ? [mitfahren] : [])] },
    }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) =>
    route.fulfill({
      json: {
        modules: [
          // Installed with core.mail.send: "Remove" says its waiting mails go no more.
          (() => {
            const e = catalogEntry('imkerei', { de: 'Imkerei', en: 'Beekeeping' }, 'sqlite');
            return { ...e, permissions: ['core.mail.send'], previous: { ...e.previous, permissions: ['core.mail.send'] } };
          })(),
          catalogEntry('kasse', { de: 'Vereinskasse', en: 'Till' }, 'postgres', 'acme'),
          // Not installed, from another publisher: "Add module" warns before its rights.
          {
            ...catalogEntry('mitfahren', { de: 'Mitfahrbörse', en: 'Ride sharing' }, 'sqlite', 'acme'),
            permissions: ['core.members.read'],
            // One suggested role: after the install the roles are a next step on the card.
            role_hints: [RIDES_HINT],
            ingress: true,
            ingress_path: '/',
            installed: adding === 'done',
            installed_version: '',
            previous: null,
          },
        ],
      },
    }),
  );
  await page.route('**/api/v1/modules/jobs', (route) =>
    route.fulfill({
      json: {
        jobs: [
          ...(adding === 'none' ? [] : [installJob(adding === 'done' ? 'succeeded' : 'running')]),
          ...(stopped ? [stopJob(finished ? 'succeeded' : 'running')] : []),
        ],
      },
    }),
  );
  await page.route('**/api/v1/modules/mitfahren/install', (route) => {
    posts.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`);
    adding = 'running';
    return route.fulfill({ status: 202, json: { job: installJob('running') } });
  });
  await page.route('**/api/v1/modules/mitfahren/role-hints', (route) => {
    posts.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`);
    return route.fulfill({ status: 204 });
  });
  await page.route('**/api/v1/roles/mitfahren-fahrten/principals', (route) => route.fulfill({ json: { principals: [] } }));
  await page.route('**/api/v1/roles/mitfahren-fahrten/groups', (route) => route.fulfill({ json: { groups: [] } }));
  await page.route('**/api/v1/modules/*/start', async (route) => {
    posts.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`);
    await new Promise<void>((resolve) => (releaseStart = resolve));
    return route.fulfill({ status: 409, json: { error: 'busy' } });
  });
  await page.route('**/api/v1/modules/imkerei/stop', (route) => {
    posts.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`);
    if (stopBusy) return route.fulfill({ status: 409, json: { error: 'busy' } });
    stopped = true;
    return route.fulfill({ status: 202, json: { job: stopJob('running') } });
  });

  if (onPhone()) {
    // On a phone the catalog stays readable; a sentence stands in place of "Add".
    await page.goto('/verwaltung/module?tab=add');
    const phoneEntry = page.getByRole('article', { name: 'Mitfahrbörse' });
    await expect(phoneEntry.locator('[data-phone-note]')).toHaveText(t('modules.phone.add'));
    await expect(phoneEntry.getByRole('button', { name: t('modules.catalog.add') })).toHaveCount(0);
    await vos.check('Handy: Hinzufügen geht am Computer');
  }
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  await expect(page.getByRole('heading', { level: 1, name: t('modules.title') })).toBeVisible();
  const imkereiCard = page.getByRole('article', { name: 'Imkerei' });
  const kasseCard = page.getByRole('article', { name: 'Vereinskasse' });
  const imkereiMenu = imkereiCard.getByRole('button', { name: t('modules.menu', { name: 'Imkerei' }) });
  // The module waits for its backup to be restored: the card says so in its one hint line.
  await expect(kasseCard.locator('[data-hint="unfinished"]')).toContainText(t('modules.locked.restorePending'));
  // A module not from VereinOS is marked with text and icon.
  await expect(kasseCard.locator('[data-third-party]')).toHaveText(t('modules.publisher.third'));
  await expect(imkereiCard.locator('[data-third-party]')).toHaveCount(0);
  // "Back up all modules" moved to the page Backup; the page menu leads there.
  await expect(page.locator('[data-backup-all]')).toHaveCount(0);
  await page.getByRole('button', { name: t('modules.pageMenu'), exact: true }).click();
  await expect(page.getByRole('menuitem', { name: t('modules.backupAllLink') })).toBeVisible();
  await page.keyboard.press('Escape');
  await vos.check('Übersicht');

  // The menu of a locked card keeps start and back up, disabled, with the reason.
  await kasseCard.getByRole('button', { name: t('modules.menu', { name: 'Vereinskasse' }) }).click();
  const lockedStart = kasseCard.locator('[data-menu-item="start"]');
  await expect(lockedStart).toHaveAttribute('aria-disabled', 'true');
  await expect(lockedStart).toContainText(t('modules.locked.restorePending'));
  await lockedStart.click({ force: true });
  expect(posts, 'a locked item sends nothing').toEqual([]);
  // No vos.check while the menu is open: it lies over the help link below
  // the cards, which axe then counts as a too small target.
  await page.keyboard.press('Escape');

  await imkereiMenu.click();
  await expect(imkereiCard.locator('[data-menu-item]')).toHaveCount(4);
  await imkereiCard.locator('[data-menu-item="stop"]').click();
  const dialog = page.getByRole('dialog', { name: t('modules.stopDialog.title', { name: 'Imkerei' }) });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText(t('modules.stopDialog.text', { name: 'Imkerei' }))).toBeVisible();
  await vos.check('Rückfrage');

  await dialog.getByRole('button', { name: t('auth.cancel') }).click();
  await expect(dialog).toBeHidden();
  await expect(imkereiMenu).toBeFocused();
  expect(posts).toEqual([]);

  // The module management is busy: the question closes, the error stands on the card.
  await imkereiMenu.click();
  await imkereiCard.locator('[data-menu-item="stop"]').click();
  await dialog.getByRole('button', { name: t('modules.stopDialog.confirm') }).click();
  await expect(dialog).toBeHidden();
  const error = imkereiCard.locator('[data-action-error]');
  await expect(error).toHaveText(t('modules.errors.busy'));
  await vos.check('Fehler nach Rückfrage');

  stopBusy = false;
  await imkereiMenu.click();
  await imkereiCard.locator('[data-menu-item="stop"]').click();
  await expect(error).toBeEmpty();
  await dialog.getByRole('button', { name: t('modules.stopDialog.confirm') }).click();
  await expect(dialog).toBeHidden();
  expect(posts).toEqual(['POST /api/v1/modules/imkerei/stop', 'POST /api/v1/modules/imkerei/stop']);
  const progress = page.getByRole('region', { name: t('modules.job.stop', { name: 'Imkerei' }) });
  await expect(progress).toBeVisible();
  await expect(progress).toBeFocused();
  await expect(progress.locator('[data-elapsed]')).toBeVisible();
  await expect(imkereiCard.locator('[data-card-job="stop"]')).toHaveText(t('modules.job.card.stop'));
  await imkereiMenu.click();
  await expect(imkereiCard.locator('[data-menu-item="remove"]')).toContainText(t('modules.locked.job'));
  await page.keyboard.press('Escape');
  await vos.check('Fortschritt');

  finished = true;
  await expect(page.getByText(t('modules.job.stopped', { name: 'Imkerei' }))).toBeVisible();
  await vos.check('Ergebnis');

  // The page of the module, from "Details" in the menu.
  await imkereiMenu.click();
  await imkereiCard.locator('[data-menu-item="details"]').click();
  await expect(page).toHaveURL(/\/verwaltung\/module\/imkerei$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Imkerei' })).toBeVisible();
  const technical = page.locator('details[data-technical]');
  await expect(technical).not.toHaveAttribute('open', '');
  const care = page.getByRole('group', { name: t('modules.actions.label', { name: 'Imkerei' }) });
  const startImkerei = care.locator('[data-action="start"]');
  await expect(startImkerei).toHaveText(t('modules.actions.start'));
  await vos.check('Detailseite');

  // Between the click and the answer the button shows that it checks, and
  // the row waits. No vos.check here: it waits for the network to be idle.
  await startImkerei.click();
  await expect(startImkerei).toHaveText(t('auth.security.checking'));
  for (const b of await care.getByRole('button').all()) {
    await expect(b).toHaveAttribute('aria-disabled', 'true');
  }
  await startImkerei.click({ force: true });
  await expect.poll(() => releaseStart !== undefined).toBe(true);
  expect(posts.filter((p) => p.endsWith('/start')), 'a waiting button sends nothing').toEqual(['POST /api/v1/modules/imkerei/start']);
  releaseStart!();
  await expect(page.locator('[data-actions] [data-action-error]')).toHaveText(t('modules.errors.busy'));
  await expect(startImkerei).toHaveText(t('modules.actions.start'));
  await vos.check('Wartet: Fehler unter den Knöpfen');

  // "Remove" of a module that may send mail: a hint (no warning colour) on
  // its waiting mails. Cancelled, nothing is removed.
  await care.locator('[data-action="remove"]').click();
  const remove = page.getByRole('dialog', { name: t('modules.remove.title', { name: 'Imkerei' }) });
  await expect(remove.locator('[data-remove-mail]')).toHaveText(t('modules.remove.mail'));
  await vos.check('Entfernen: wartende E-Mails');
  await remove.getByRole('button', { name: t('auth.cancel') }).click();
  await expect(remove).toBeHidden();

  // The tab "Add": the module of acme carries the warning above its rights; Cancel sends nothing.
  await page.locator('a[data-back]').click();
  await page.getByRole('tab', { name: startsWith(t('modules.tabs.addPlain')) }).click();
  await expect(page).toHaveURL(/\?tab=add$/);
  const entry = page.getByRole('article', { name: 'Mitfahrbörse' });
  await vos.check('Katalog');
  await entry.getByRole('button', { name: t('modules.catalog.add') }).click();
  const add = page.getByRole('dialog', { name: t('modules.catalog.dialogTitle', { name: 'Mitfahrbörse' }) });
  // The assistant: step 1 of 3 (with a suggested role), the focus on the heading of the step.
  await expect(add.locator('[data-wizard-step]')).toHaveText(t('modules.wizard.step', { n: 1, m: 3 }));
  await expect(add.getByRole('heading', { name: t('modules.wizard.may', { name: 'Mitfahrbörse' }) })).toBeFocused();
  const warning = add.locator('[data-third-party-warning]');
  await expect(warning).toContainText(t('modules.publisher.warning', { name: 'acme' }));
  await expect(warning.getByRole('link', { name: startsWith(t('modules.publisher.help')) })).toHaveAttribute(
    'href',
    '/hilfe/module-anbieter#nicht-von-vereinos',
  );
  await vos.check('Modul eines anderen Anbieters');
  await add.getByRole('button', { name: t('auth.cancel') }).click();
  await expect(add).toBeHidden();
  expect(posts.filter((p) => p.endsWith('/install')), 'cancel installs nothing').toEqual([]);

  // Through the assistant: the summary, the progress in it, the finish with its next steps.
  await entry.getByRole('button', { name: t('modules.catalog.add') }).click();
  await add.getByRole('button', { name: t('modules.wizard.next') }).click();
  await expect(add.getByRole('heading', { name: t('modules.wizard.roles') })).toBeFocused();
  await expect(add.getByRole('checkbox', { name: /Fahrten anbieten/ })).toBeChecked();
  await add.getByRole('button', { name: t('modules.wizard.next') }).click();
  const summary = add.getByRole('heading', { name: t('modules.wizard.summary') });
  await expect(summary).toBeFocused();
  await expect(add.locator('[data-wizard-step]')).toHaveText(t('modules.wizard.step', { n: 3, m: 3 }));
  await expect(add.getByText(t('modules.wizard.duration'))).toBeVisible();
  await vos.check('Assistent: Zusammenfassung');
  await add.locator('button[data-install]').click();
  await expect(add.getByRole('heading', { name: t('modules.wizard.running', { name: 'Mitfahrbörse' }) })).toBeFocused();
  await expect(add.locator('[data-progress-step][aria-current="step"]')).toHaveText(t('modules.wizard.progress.adding'));
  await expect(add.locator('[data-progress-step="roles"]')).toContainText(t('modules.wizard.progress.roles'));
  await expect(add.locator('[data-wizard-then]')).toHaveText(t('modules.wizard.then'));
  await expect(add.locator('[data-job-progress]')).toBeVisible();
  await expect(add.locator('[data-job-progress] [data-elapsed]')).toBeVisible();
  await expect(add.getByText(t('modules.job.usually'), { exact: false })).toBeVisible();
  await vos.check('Assistent: Fortschritt');
  adding = 'done';
  const ready = add.getByRole('heading', { name: t('modules.finish.ready', { name: 'Mitfahrbörse' }) });
  await expect(ready).toBeFocused();
  const steps = add.locator('[data-next-steps]');
  await expect(steps.locator('[data-next-step="roles"]')).toHaveAttribute('data-done', 'false');
  await expect(steps.locator('[data-next-step="open"]')).toContainText(t('modules.finish.steps.open'));
  await expect.poll(() => posts.filter((p) => p.endsWith('/role-hints')).length, { message: 'the role is taken over once' }).toBe(1);
  await vos.check('Abschluss mit nächsten Schritten');
  await add.getByRole('button', { name: t('modules.finish.later') }).click();
  await expect(add).toBeHidden();
  // The new card on top of "Installed", highlighted, with its next steps as hint (settings done, roles and "Open" left).
  const newCard = page.locator('article[data-module]').first();
  await expect(newCard).toHaveAttribute('data-module', 'mitfahren');
  await expect(newCard).toHaveAttribute('data-fresh', 'true');
  await expect(newCard.locator('[data-detail-link]')).toBeFocused();
  await expect(newCard.locator('[data-hint="nextSteps"]')).toHaveText(t('modules.finish.cardHint', { done: 1, total: 3 }));
  await vos.check('Neue Karte mit nächsten Schritten');
  await newCard.locator('[data-next-steps-open]').click();
  const again = page.getByRole('dialog', { name: t('modules.finish.dialogTitle', { name: 'Mitfahrbörse' }) });
  await expect(again.locator('[data-next-step="open"]')).toBeVisible();
  await vos.check('Nächste Schritte erneut');
  await again.getByRole('button', { name: t('modules.finish.notNow') }).click();
  await expect(again).toBeHidden();
  await expect(newCard.locator('[data-hint="nextSteps"]')).toHaveCount(0);

  // The help of the locked card leads to the section.
  await page.locator('[role="tab"][data-tab="installed"]').click();
  const help = kasseCard.getByRole('link', { name: startsWith(t('modules.actions.help')) });
  await expect(help).toHaveAttribute('href', '/hilfe/module#starten-anhalten');
  await page.goto('/hilfe/module#starten-anhalten');
  await expect(page.locator('h2#starten-anhalten')).toBeVisible();
  await expect(page.locator('h2#starten-anhalten + p')).toBeVisible();
  await vos.check('Hilfe');

  await page.goto('/hilfe/module-anbieter#nicht-von-vereinos');
  await expect(page.locator('h2#nicht-von-vereinos')).toBeVisible();
  await vos.check('Hilfe: Module anderer Anbieter');
});
