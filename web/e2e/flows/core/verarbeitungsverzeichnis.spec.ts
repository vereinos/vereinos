import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { expectPaper } from './print.ts';

// The record of processing activities: the processings of the core with the
// details of vos-records.v2 and the measures (TOM). The flow neither prints
// (it only emulates print media) nor downloads.
const t = texts('app');

test('Verarbeitungsverzeichnis', async ({ page, vos }) => {
  await page.goto('/verwaltung/verarbeitungsverzeichnis');
  await expect(page.getByRole('heading', { level: 1, name: t('records.title') })).toBeVisible();
  const core = page.getByRole('region', { name: t('records.core'), exact: true });
  await expect(core.getByRole('listitem').first()).toBeVisible();
  // The core is in v2: web push names its transfer to a third country.
  const push = core.locator('[data-record="push_subscriptions"]');
  const transfers = push.getByRole('term').filter({ hasText: new RegExp(`^${t('records.field.transfers')}$`) });
  await expect(transfers).toBeVisible();
  await expect(transfers.locator('xpath=following-sibling::dd[1]')).toHaveText(/\S/);
  // The printout keeps the rows of v2, without bars, dark on light.
  await expectPaper(page, page.locator('[data-print-records]'), () => expect(transfers).toBeVisible());
  await expect(page.getByRole('region', { name: t('records.toms.title'), exact: true })).toBeVisible();
  await vos.check('Verarbeitungsverzeichnis');
});
