import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

// W1: varroa counts. The dialog on the hive page with the result against
// the threshold of the month, a second count through the API so the
// course shows, and the page of the thresholds with its months and the
// hint to check the defaults (as far as this person has not saved them in
// another project of the run already).
test('Varroa', async ({ page, vos }, info) => {
  const n = names(info, 'Varroa');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  const hiveId = new URL(page.url()).pathname.split('/').pop()!;

  const section = page.getByRole('region', { name: t('varroa.title'), exact: true });
  await expect(section.getByText(t('varroa.empty'), { exact: true })).toBeVisible();
  await section.getByRole('button', { name: t('varroa.count'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('varroa.dialogTitle', { name: n.hive }) });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('varroa.methods.NATURAL_FALL'), exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(dialog.getByLabel(t('varroa.days'), { exact: true })).toHaveValue('3');
  await dialog.getByLabel(t('varroa.mites'), { exact: true }).fill('21');
  await expect(dialog.getByText(t('varroa.perDay', { value: '7' }), { exact: true })).toBeVisible();
  await vos.check('Varroa-Zählung erfassen');
  await dialog.getByRole('button', { name: t('varroa.methods.SUGAR_ROLL'), exact: true }).click();
  await expect(dialog.getByLabel(t('varroa.grams'), { exact: true })).toBeVisible();
  await vos.check('Varroa-Zählung Puderzuckerprobe');
  await dialog.getByRole('button', { name: t('varroa.methods.NATURAL_FALL'), exact: true }).click();
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(section.getByText(t('varroa.saved', { name: n.hive }), { exact: true })).toBeVisible();

  // A second count ten days earlier: the course needs two.
  const earlier = new Date(Date.now() - 10 * 24 * 60 * 60 * 1000);
  const day = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const board = new Date(earlier.getTime() - 3 * 24 * 60 * 60 * 1000);
  const status = await page.evaluate(
    async (body) => (await fetch('/api/varroa-counts', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })).status,
    { id: crypto.randomUUID(), hiveId, method: 'NATURAL_FALL', date: day(earlier), boardInsertedAt: day(board), mites: 6 },
  );
  expect(status).toBe(201);
  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(section.getByRole('img', { name: startsWith(`${t('varroa.chartTitle')} `) })).toBeVisible();
  await expect(section.getByRole('list', { name: t('varroa.listTitle') }).getByRole('listitem')).toHaveCount(2);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await vos.check('Volk mit Varroa-Verlauf');

  await page.goto('/varroa-thresholds');
  await expect(page.getByRole('heading', { level: 1, name: t('varroa.thresholds.title') })).toBeVisible();
  await expect(page.getByLabel(t('varroa.thresholds.fallNamed', { month: 'Juli' }), { exact: true })).toBeVisible();
  await vos.check('Varroa-Schwellen');
  await page.getByRole('button', { name: t('varroa.thresholds.save'), exact: true }).click();
  await expect(page.getByText(t('varroa.thresholds.saved'), { exact: true })).toBeVisible();
  await expect(page.getByText(t('varroa.thresholds.unconfirmed'), { exact: true })).toHaveCount(0);
  await vos.check('Varroa-Schwellen gespeichert');
});
