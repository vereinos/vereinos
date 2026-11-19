import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Administration → System on the core of the set-up: no backup yet, TLS
// off, no supervisor; the hint about the backup with Later and Not now,
// the checks and the error list.
const t = texts('app');

test('System', async ({ page, vos }) => {
  await page.goto('/verwaltung/system');
  await expect(page.getByRole('heading', { level: 1, name: t('system.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('system.checks') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('system.backupHint.title') })).toBeVisible();
  await expect(page.locator('[data-check="backup"]').getByText(t('system.code.backup_missing'))).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('system.events.title') })).toBeVisible();
  await vos.check('Systemzustand');
});
