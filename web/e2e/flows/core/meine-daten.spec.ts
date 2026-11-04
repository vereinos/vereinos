import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// "My data": the page and its action for the access report. The flow
// does not ask for the report: that would change what the other views see.
const t = texts('app');

test('Meine Daten', async ({ page, vos }) => {
  await page.goto('/konto/meine-daten');
  await expect(page.getByRole('heading', { level: 1, name: t('dataExport.page.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('dataExport.page.section') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('dataExport.request') })).toBeVisible();
  await vos.check('Meine Daten');
});
