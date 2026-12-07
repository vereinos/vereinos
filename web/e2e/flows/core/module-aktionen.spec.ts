import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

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
  // Holds the answer to "Start" until the flow has seen the button wait.
  let releaseStart: (() => void) | undefined;
  const posts: string[] = [];
  vos.expectAnswer('/api/v1/modules/imkerei/stop', 409);
  vos.expectAnswer('/api/v1/modules/imkerei/start', 409);
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({ json: { supervisor: 'ok', modules: [imkerei(finished ? 'stopped' : 'running'), kasse] } }),
  );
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
            installed: false,
            installed_version: '',
            previous: null,
          },
        ],
      },
    }),
  );
  await page.route('**/api/v1/modules/jobs', (route) =>
    route.fulfill({ json: { jobs: stopped ? [stopJob(finished ? 'succeeded' : 'running')] : [] } }),
  );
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
