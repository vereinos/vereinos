import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { pace, request, withPasskey } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The end of a restore in the browser (help docs/hilfe/de/backup-wiederherstellen.md,
// step 6): the core comes back with the backup and has ended all sessions.
// The container lacks vos-upgrade (see backup-wiederherstellen.spec.ts), so
// page.route plays GET /api/v1/system/backup/restore: a restore under way,
// then 401 once the own session is really signed out, then the result.
// Everything else is the real core: sign-out, sign-in with the passkey of
// the set-up, the Backup page and the overview of the administration.
//
// Like core/anmelden in a fresh context, signing in under the lock
// passkey-admin (withPasskey). No trace: the passkey goes in through CDP.
const t = texts('app');

test.use({ storageState: { cookies: [], origins: [] }, trace: 'off' });

const API = '/api/v1/system/backup/restore';
const RESTORED = '0123456789abcdef';
const ROLLED_BACK = 'fedcba9876543210';

const statusOf = (over: Record<string, unknown>) => ({
  available: true,
  upload_max: 0,
  pre_backup: 'off',
  backups: [],
  session: null,
  run: null,
  result: null,
  ...over,
});
const requested = (id: string) => statusOf({ session: { id, state: 'requested', source: 'local', name: 'core.tar.age', progress: { done: 0, total: 0 } } });
const result = (id: string, outcome: string, code = '') =>
  statusOf({
    result: { id, outcome, code, step: code ? 'restore' : '', started_at: new Date().toISOString(), finished_at: new Date().toISOString(), replays: 0, log: 'step restore' },
  });

/** Signs in on the sign-in page with the passkey of the set-up and waits for url. */
async function signIn(page: Page, url: RegExp) {
  await withPasskey(page, async () => {
    await pace(2);
    await page.getByRole('button', { name: t('auth.signIn.submit') }).click();
    await expect(page).toHaveURL(url);
  });
}

/** Whether a comes before b in the page. */
async function before(page: Page, a: string, b: string): Promise<boolean> {
  return page.evaluate(
    ([a, b]) => {
      const x = document.querySelector(a!);
      const y = document.querySelector(b!);
      return x !== null && y !== null && (x.compareDocumentPosition(y) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
    },
    [a, b],
  );
}

test('Backup wiederherstellen: Ende', async ({ page, vos }) => {
  // Two sign-ins per view, each waiting for the passkey lock of the others.
  test.setTimeout(300_000);
  // Signed out, the app asks GET /api/v1/me whether a guest is signed in.
  vos.expectAnswer('/api/v1/me', 401);
  // The played answer once the sessions are gone.
  vos.expectAnswer(API, 401);
  let play: { status: number; body: unknown } = { status: 200, body: requested(RESTORED) };
  await page.route(`**${API}`, (route) => (route.request().method() === 'GET' ? route.fulfill({ status: play.status, json: play.body }) : route.continue()));

  await page.goto('/anmelden');
  await signIn(page, /\/$/);

  // A restore under way, followed in the assistant.
  await page.goto('/verwaltung/backup');
  await page.locator('[data-restore-show]').click();
  const progress = page.getByRole('dialog', { name: t('backup.restore.title.progress') });
  await expect(progress.locator('[data-restore-progress]')).toBeVisible();

  // The core is back with the backup: the own session is gone for real.
  await pace(1);
  const out = await request(page, 'POST', '/api/v1/auth/logout', {});
  expect(out.status, 'POST /api/v1/auth/logout').toBeLessThan(300);
  play = { status: 401, body: { error: 'unauthenticated' } };

  const signInView = page.getByRole('dialog', { name: t('backup.restore.title.signIn') });
  const note = signInView.locator('[data-restore-sign-in]');
  await expect(note.getByRole('status')).toContainText(t('backup.restore.progress.signIn'));
  await expect(note.getByRole('status')).toContainText(t('backup.restore.progress.signInNext'));
  const toSignIn = note.getByRole('button', { name: t('backup.restore.progress.toSignIn') });
  await expect(toSignIn).toBeFocused();
  await expect(signInView.getByRole('button', { name: t('backup.restore.later') })).toHaveCount(0);
  // The note stays: no jump to the sign-in.
  await page.waitForTimeout(5_000);
  await expect(note).toBeVisible();
  await expect(page).toHaveURL(/\/verwaltung\/backup$/);
  await vos.check('Anmeldehinweis');

  // The sign-in leads back to the Backup page, the result at the top.
  play = { status: 200, body: result(RESTORED, 'restored') };
  await toSignIn.click();
  await expect(page).toHaveURL(/\/anmelden$/);
  await signIn(page, /\/verwaltung\/backup$/);
  expect(await page.evaluate(() => window.sessionStorage.getItem('vos.backupRestore.return')), 'the mark is gone').toBeNull();
  const card = page.locator('[data-restore-result-slot] [data-restore-result="restored"]');
  await expect(card).toBeVisible();
  await expect(card.getByRole('heading', { level: 3 })).toBeFocused();
  await expect(card).toBeInViewport();
  await expect(card).toHaveClass(/outline-primary/);
  expect(await before(page, '[data-restore-result-slot] [data-restore-result]', '[data-backup-level]'), 'the card before the state of the backups').toBe(true);
  if ((await page.locator('[data-backup-banner]').count()) > 0) {
    expect(await before(page, '[data-restore-result-slot] [data-restore-result]', '[data-backup-banner]'), 'the card before the banner').toBe(true);
  }
  await expect(card.locator('[data-restore-check] li')).toHaveCount(3);
  await expect(card.getByRole('link', { name: t('backup.restore.outcome.restored.toPeople') })).toHaveAttribute('href', '/verwaltung/personen');
  await vos.check('Ergebnis oben');

  // The overview of the administration has a line until "Got it".
  await page.goto('/verwaltung');
  const line = page.locator('main [data-restore-pending="restored"]');
  await expect(line).toHaveText(t('admin.home.restoreDone'));
  await vos.check('Zeile in der Übersicht');
  await line.getByRole('link').click();
  await expect(page).toHaveURL(/\/verwaltung\/backup$/);
  await expect(card).toBeVisible();
  await card.getByRole('button', { name: t('backup.restore.ack') }).click();
  await expect(card).toHaveCount(0);
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused();
  await page.goto('/verwaltung');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expect(page.locator('main [data-restore-pending]')).toHaveCount(0);

  // The way back, without 401: the result in the assistant as before, then at the top.
  play = { status: 200, body: requested(ROLLED_BACK) };
  await page.goto('/verwaltung/backup');
  await page.locator('[data-restore-show]').click();
  await expect(progress.locator('[data-restore-progress]')).toBeVisible();
  play = { status: 200, body: result(ROLLED_BACK, 'rolled_back', 'restore_failed') };
  const inDialog = page.getByRole('dialog', { name: t('backup.restore.title.result') }).locator('[data-restore-result="rolled_back"]');
  await expect(inDialog).toBeVisible();
  await vos.check('Rückweg: Ergebnis im Assistenten');
  await page.keyboard.press('Escape');
  const failed = page.locator('[data-restore-result-slot] [data-restore-result="rolled_back"]');
  await expect(failed).toBeVisible();
  await expect(failed).toHaveClass(/outline-error/);
  await expect(failed.getByRole('heading', { level: 3 })).toBeFocused();
  await expect(page.locator('[data-restore-running]')).toHaveCount(0);
  await vos.check('Rückweg: Ergebnis oben');
  await failed.getByRole('button', { name: t('backup.restore.ack') }).click();
  await expect(failed).toHaveCount(0);
});
