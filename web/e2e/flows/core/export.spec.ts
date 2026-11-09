import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The export wizard through its three steps. The flow neither stores the
// wizard ("Later" would put a card on the desk of the other views) nor
// downloads.
const t = texts('app');

test('Export', async ({ page, vos }) => {
  await page.goto('/verwaltung/export');
  await expect(page.getByRole('heading', { level: 1, name: t('clubExport.kind.title') })).toBeVisible();
  await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.kind.members')}`) })).toBeChecked();
  await vos.check('Datenart');

  await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubExport.columns.title') })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: t('clubExport.column.given_name') })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: t('clubExport.column.id') })).not.toBeChecked();
  await vos.check('Spalten und Filter');

  await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubExport.format.title') })).toBeVisible();
  await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.format.csv.label')}`) })).toBeChecked();
  await expect(page.getByRole('heading', { level: 2, name: t('clubExport.summaryTitle') })).toBeVisible();
  await vos.check('Format');
});
