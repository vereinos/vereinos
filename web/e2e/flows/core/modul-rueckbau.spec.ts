import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// Going back to the previous version of a module on its page
// (/verwaltung/module/imkerei, section "Previous version"): after a
// succeeded update, for an unfinished one, and while its backup waits to
// be restored; the dialog with what is lost, progress and outcome. The
// core of --core runs without vos-supervisor, so the test plays the core
// like module-update.spec.ts: page.route answers the overview, the
// catalog, the jobs and the POST. The real CSP of the core page applies
// throughout.
const t = texts('app');

const JOB_ID = '0123456789abcdef0123456789abcdef';
const SINCE = '2026-11-12T09:00:00Z';
const UNTIL = '2026-11-19T09:02:00Z';
const COMPLETED = { kind: 'completed', version: '2026.10.0', with_data: true, since: SINCE, until: UNTIL };
const INTERRUPTED = { kind: 'interrupted', version: '2026.10.0', with_data: true, since: SINCE, until: '' };

const imkerei = (over: Record<string, unknown>) => ({
  id: 'imkerei',
  name: { de: 'Imkerei', en: 'Beekeeping' },
  version: '2026.11.0',
  managed: true,
  installed_at: '2026-10-23T10:00:00Z',
  state: 'running',
  sign_in: true,
  disturbed: false,
  resources: { memory_limit_mb: 384, cpu_limit: 1, memory_used_bytes: 120 * 1024 * 1024, cpu_percent: 3.2 },
  update: '',
  rollback: COMPLETED,
  ...over,
});

const rollbackJob = (state: 'running' | 'succeeded' | 'failed', code = '') => ({
  id: JOB_ID,
  action: 'rollback',
  module: 'imkerei',
  purge: false,
  state,
  code,
  started_at: new Date(Date.now() - 20_000).toISOString(),
  finished_at: state === 'running' ? null : '2026-11-13T09:01:00Z',
});

/** Plays the core for module m; until finished the job runs. */
async function playCore(page: Page, m: Record<string, unknown>) {
  const state = { started: false, finished: false, bodies: [] as unknown[] };
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({
      json: { supervisor: 'ok', modules: [state.finished ? imkerei({ version: '2026.10.0', rollback: null }) : imkerei(m)] },
    }),
  );
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [] } }));
  await page.route('**/api/v1/modules/jobs', (route) =>
    route.fulfill({ json: { jobs: state.started ? [rollbackJob(state.finished ? 'succeeded' : 'running')] : [] } }),
  );
  await page.route('**/api/v1/modules/imkerei/rollback', (route) => {
    state.bodies.push(route.request().postDataJSON());
    state.started = true;
    return route.fulfill({ status: 202, json: { job: rollbackJob('running') } });
  });
  return state;
}

const section = (page: Page) => page.locator('[data-section="previous"]');
const when = (iso: string, time: boolean) =>
  new Intl.DateTimeFormat('de', { dateStyle: 'long', ...(time ? { timeStyle: 'short' } : {}), timeZone: 'Europe/Berlin' }).format(new Date(iso));

test('Nach einem Update zurücksetzen', async ({ page, vos }) => {
  const core = await playCore(page, {});
  await page.goto('/verwaltung/module/imkerei');
  await desktopView(page, 'modules', { played: true });
  await expect(section(page).getByRole('heading', { level: 2, name: t('modules.rollback.title') })).toBeVisible();
  const button = section(page).getByRole('button', { name: t('modules.rollback.action', { version: '2026.10.0' }) });
  await expect(button).toBeVisible();
  await expect(section(page).getByText(t('modules.rollback.until', { date: when(UNTIL, true) }))).toBeVisible();
  await expect(section(page)).not.toContainText(/Schnappschuss|Digest/);
  await vos.check('Vorige Version');

  await button.click();
  const dialog = page.getByRole('dialog', { name: t('modules.rollback.dialog.title', { name: 'Imkerei', version: '2026.10.0' }) });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText(t('modules.rollback.dialog.loss', { when: when(SINCE, true) }))).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('modules.rollback.dialog.notNow') })).toBeVisible();
  await vos.check('Dialog zurücksetzen');

  await dialog.getByRole('button', { name: t('modules.rollback.dialog.confirm') }).click();
  await expect(dialog).toBeHidden();
  expect(core.bodies).toEqual([{ version: '2026.10.0' }]);
  const progress = page.getByRole('region', { name: t('modules.job.rollback', { name: 'Imkerei' }) });
  await expect(progress).toBeVisible();
  await expect(button).toHaveAttribute('aria-disabled', 'true');
  await vos.check('Fortschritt');

  core.finished = true;
  await expect(page.getByText(`${t('modules.job.rolledBackTo', { name: 'Imkerei', version: '2026.10.0' })} ${t('modules.job.erasedAgain')}`)).toBeVisible();
  await expect(section(page)).toHaveCount(0);
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Ergebnis');
});

test('Unterbrochenes Update zurücknehmen', async ({ page, vos }) => {
  await playCore(page, { update: 'updating', rollback: INTERRUPTED });
  await page.goto('/verwaltung/module');
  await desktopView(page, 'modules', { played: true });
  const hint = page.locator('[data-hint="unfinished"]');
  await expect(hint.getByRole('link', { name: t('modules.rollback.help') })).toHaveAttribute('href', '/hilfe/module#vorige-version');
  await vos.check('Karte mit abgebrochenem Update');
  await hint.getByRole('button', { name: t('modules.rollback.takeBack') }).click();
  await expect(page).toHaveURL(/\/verwaltung\/module\/imkerei$/);
  const button = section(page).getByRole('button', { name: t('modules.rollback.takeBack') });
  await expect(button).toBeVisible();
  await expect(section(page).getByText(t('modules.rollback.maybeRunning'))).toBeVisible();
  await button.click();
  const dialog = page.getByRole('dialog', { name: t('modules.rollback.dialog.titleTakeBack', { name: 'Imkerei' }) });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText(t('modules.rollback.dialog.dataBack', { name: 'Imkerei', when: when(SINCE, true) }))).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('modules.rollback.dialog.confirmTakeBack') })).toBeVisible();
  await vos.check('Dialog zurücknehmen');
  await dialog.getByRole('button', { name: t('modules.rollback.dialog.notNow') }).click();
  await expect(dialog).toBeHidden();
  await expect(button).toBeFocused();
});

test('Wiederherstellung ausstehend', async ({ page, vos }) => {
  await playCore(page, { update: 'restore_pending', rollback: null });
  await page.goto('/verwaltung/module/imkerei');
  await desktopView(page, 'modules', { played: true });
  await expect(section(page).getByText(t('modules.rollback.restorePending'))).toBeVisible();
  await expect(section(page).getByRole('button')).toHaveCount(0);
  await expect(section(page).getByRole('link', { name: t('modules.rollback.help') })).toHaveAttribute('href', '/hilfe/module#vorige-version');
  await vos.check('Wiederherstellung ausstehend');
});
