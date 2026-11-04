import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The record of processing activities: the processings of the core and the
// measures (TOM). The flow neither prints nor downloads.
const t = texts('app');

test('Verarbeitungsverzeichnis', async ({ page, vos }) => {
  await page.goto('/verwaltung/verarbeitungsverzeichnis');
  await expect(page.getByRole('heading', { level: 1, name: t('records.title') })).toBeVisible();
  const core = page.getByRole('region', { name: t('records.core'), exact: true });
  await expect(core.getByRole('listitem').first()).toBeVisible();
  await expect(page.getByRole('region', { name: t('records.toms.title'), exact: true })).toBeVisible();
  await vos.check('Verarbeitungsverzeichnis');
});
