import { expect, test } from '../../src/check.ts';
import { createApiary, createHive, names, signIn, t, upToDate } from './steps.ts';

// AK 8/10 of fc01 without "Installieren": sign in, top bar, apiary → hive →
// inspection created, viewed, edited and deleted (delete dialog: focus,
// Escape).
test('Grundablauf', async ({ page, vos }, info) => {
  const n = names(info, 'Grundablauf');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill('Ruhig, viel Pollen');
  await vos.check('Durchsicht erfassen');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  const detail = page.getByRole('heading', { level: 1, name: upToDate('inspection.detailTitle') });
  await expect(detail).toBeVisible();
  await expect(page.getByText('Ruhig, viel Pollen')).toBeVisible();
  await vos.check('Durchsicht ansehen');

  await page.getByRole('link', { name: t('action.edit'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.editTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill('Ruhig, viel Pollen, Weiselzelle');
  await vos.check('Durchsicht bearbeiten');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(detail).toBeVisible();
  await expect(page.getByText('Ruhig, viel Pollen, Weiselzelle')).toBeVisible();
  await vos.check('Durchsicht geändert');

  const del = page.getByRole('button', { name: t('action.delete'), exact: true });
  await del.click();
  const dialog = page.getByRole('dialog', { name: t('inspection.deleteTitle') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await vos.check('Löschdialog');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(del).toBeFocused();
  await del.click();
  await expect(dialog).toBeVisible();
  await dialog.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(page.getByText(t('inspection.empty'))).toBeVisible();
  await vos.check('Volk ohne Durchsicht');
});
