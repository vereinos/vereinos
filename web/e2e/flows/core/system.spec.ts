import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Administration → System on the core of the set-up: no backup yet, TLS
// off, no supervisor; the hint about the backup with the assistant, Later
// and Not now, the checks and the error list.
const t = texts('app');

test('System', async ({ page, vos }) => {
  await page.goto('/verwaltung/system');
  await expect(page.getByRole('heading', { level: 1, name: t('system.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('system.checks') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('system.backupHint.title') })).toBeVisible();
  // The hint leads to the assistant of Administration → Backup.
  await expect(page.locator('[data-backup-hint]').getByRole('link', { name: t('system.backupHint.open') })).toHaveAttribute('href', '/verwaltung/backup');
  await expect(page.locator('[data-check="backup"]').getByText(t('system.code.backup_missing'))).toBeVisible();
  // A warning is amber, from the token of the theme (axe checks its contrast).
  await expect(page.locator('[data-check="backup"]')).toHaveAttribute('data-level', 'warn');
  const warning = await page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--md-sys-color-warning'));
  expect(warning).toMatch(/^#[0-9a-f]{6}$/);
  // Without backup-offsite.json the copy off-site is optional and fine.
  await expect(page.locator('[data-check="backup_offsite"][data-level="ok"]').getByText(t('system.code.offsite_off'))).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('system.events.title') })).toBeVisible();
  await vos.check('Systemzustand');
});
