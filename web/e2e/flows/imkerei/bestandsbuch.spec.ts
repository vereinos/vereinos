import { expect, test } from '../../src/check.ts';
import { menuEntry, signIn, t } from './steps.ts';

// 2d-iii: the medicine record from the menu. Year, links to print view and
// CSV of the server, the keeper data form. All projects share one test
// person and so one row of keeper data: every run saves the same values.
const NAME = 'Anna Imkerin';
const ADDRESS = ['Am Bienenhang 3', '09111 Chemnitz'];
const REG = 'DE-14-522-00123';

test('Bestandsbuch', async ({ page, vos }) => {
  await signIn(page, vos);
  const year = new Date().getUTCFullYear();

  await menuEntry(page, 'nav.medicineRecords').click();
  await expect(page.getByRole('heading', { level: 1, name: t('medicineRecords.title') })).toBeVisible();
  await expect(menuEntry(page, 'nav.medicineRecords')).toHaveAttribute('aria-current', 'page');
  const select = page.getByLabel(t('medicineRecords.year'), { exact: true });
  await expect(select).toHaveValue(String(year));
  const print = page.getByRole('link', { name: t('medicineRecords.print'), exact: true });
  const csv = page.getByRole('link', { name: t('medicineRecords.csv'), exact: true });
  for (const link of [print, csv]) {
    const box = (await link.boundingBox())!;
    expect(box.height).toBeGreaterThanOrEqual(48);
  }
  await vos.check('Bestandsbuch');

  await select.selectOption(String(year - 1));
  await expect(print).toHaveAttribute('href', `/api/inventory/medicine-records/${year - 1}/print`);
  await expect(print).toHaveAttribute('target', '_blank');
  await expect(csv).toHaveAttribute('href', `/api/inventory/medicine-records/${year - 1}/csv`);
  await expect(csv).toHaveAttribute('download', '');
  // The CSV comes from the server as a file; asked from the page (its session) instead of downloaded.
  const file = await page.evaluate(async (path) => {
    const r = await fetch(path, { credentials: 'same-origin' });
    return { status: r.status, type: r.headers.get('Content-Type') ?? '' };
  }, `/api/inventory/medicine-records/${year - 1}/csv`);
  expect(file.status).toBe(200);
  expect(file.type).toContain('text/csv');

  // The print view opens in a new tab with the page of the server, not the app.
  const [tab] = await Promise.all([page.waitForEvent('popup'), print.click()]);
  await tab.waitForLoadState();
  expect(new URL(tab.url()).pathname).toBe(`/api/inventory/medicine-records/${year - 1}/print`);
  await expect(tab.locator('#root')).toHaveCount(0);
  await expect(tab.getByRole('heading', { level: 1 })).toContainText(String(year - 1));
  await tab.close();

  await page.getByRole('link', { name: t('medicineRecords.keeper.edit'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('keeperProfile.title') })).toBeVisible();
  await page.getByLabel(t('keeperProfile.field.name'), { exact: true }).fill(NAME);
  await page.getByLabel(t('keeperProfile.field.address'), { exact: true }).fill(ADDRESS.join('\n'));
  await page.getByLabel(t('keeperProfile.field.registrationNumber'), { exact: true }).fill(REG);
  await vos.check('Betriebsdaten bearbeiten');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();

  await expect(page.getByRole('heading', { level: 1, name: t('medicineRecords.title') })).toBeVisible();
  const keeper = page.getByRole('region', { name: t('medicineRecords.keeper.title') });
  await expect(keeper.getByText(NAME, { exact: true })).toBeVisible();
  await expect(keeper.getByText(REG, { exact: true })).toBeVisible();
  for (const line of ADDRESS) await expect(keeper.getByText(line)).toBeVisible();
  await vos.check('Bestandsbuch mit Betriebsdaten');
});
