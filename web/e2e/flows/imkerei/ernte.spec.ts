import { expect, test } from '../../src/check.ts';
import { createApiary, createHive, names, signIn, t, upToDate } from './steps.ts';

// 3a-ii: a harvest in the surface. An apiary with two hives, the first
// treated today with CheckMite+ (42 days withdrawal period) → "Ernte
// starten" at the apiary → both hives, one frame each → "Ernte anlegen" →
// the withdrawal warning above all else → total weight 12,4 kg, shared
// 6,2 kg each → water content 19,0 with the rating of the server → finish
// after the dialog → the harvest at the hive → reopen.
test('Ernte', async ({ page, vos }, info) => {
  const n = names(info, 'Ernte');
  const second = `${n.hive} B`;
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  await page.getByRole('button', { name: t('actionList.create'), exact: true }).click();
  const action = page.getByRole('dialog', { name: t('actionForm.createTitle') });
  await action.getByLabel(t('actionForm.type'), { exact: true }).selectOption('TREATMENT');
  await action.getByLabel(t('actionForm.treatment.product'), { exact: true }).selectOption({ label: 'CheckMite+' });
  await action.getByLabel(t('actionForm.treatment.amount'), { exact: true }).fill('2');
  await action.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(action).toBeHidden();

  await page.getByRole('link', { name: n.apiary, exact: true }).click();
  await createHive(page, vos, second);
  await page.getByRole('link', { name: n.apiary, exact: true }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.apiary.title'), exact: true })).toBeVisible();
  await expect(page.getByText(t('harvest.apiary.empty'), { exact: true })).toBeVisible();
  await vos.check('Stand mit Ernten');

  await page.getByRole('button', { name: t('harvest.apiary.start'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('harvest.wizard.title') })).toBeVisible();
  // New hives have no honey box: nothing is picked, "Weiter" says why it is off.
  await expect(page.getByRole('button', { name: t('harvest.wizard.next') })).toBeDisabled();
  await page.getByLabel(n.hive, { exact: true }).check();
  await page.getByLabel(second, { exact: true }).check();
  await vos.check('Ernte: Völker');
  await page.getByRole('button', { name: t('harvest.wizard.next') }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.wizard.step2.title') })).toBeFocused();
  await expect(page.getByLabel(t('harvest.wizard.step2.frames', { name: n.hive }), { exact: true })).toHaveValue('1');
  await vos.check('Ernte: Waben');
  await page.getByRole('button', { name: t('harvest.wizard.next') }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.wizard.step3.title') })).toBeFocused();
  await page.getByLabel(t('harvest.field.honeyType'), { exact: true }).fill('Linde');
  await vos.check('Ernte: Datum und Sorte');
  await page.getByRole('button', { name: t('harvest.wizard.submit'), exact: true }).click();

  await expect(page.getByRole('heading', { level: 1, name: upToDate('harvest.detail.title') })).toBeVisible();
  const conflicts = page.getByRole('heading', { level: 2, name: t('harvest.conflicts.title') });
  await expect(conflicts).toBeVisible();
  await expect(page.getByText(t('harvest.conflicts.product', { product: 'CheckMite+' }), { exact: true })).toBeVisible();

  await page.getByLabel(t('harvest.weight.total'), { exact: true }).fill('12,4');
  await page.getByRole('button', { name: t('harvest.weight.save'), exact: true }).click();
  const share = page.getByRole('region', { name: t('harvest.weight.distribution') });
  await expect(share.getByRole('cell', { name: '6,2 kg' })).toHaveCount(2);
  await page.getByLabel(t('harvest.field.water'), { exact: true }).fill('19,0');
  await page.getByRole('button', { name: t('harvest.details.save'), exact: true }).click();
  await expect(page.getByText(t('harvest.water.aboveQualityMark'), { exact: true })).toBeVisible();
  // The page fits the width; only the table of the shares may scroll in its region.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await vos.check('Ernte mit Gewicht und Wartezeit');

  await page.getByRole('button', { name: t('harvest.actions.finalize'), exact: true }).click();
  const confirm = page.getByRole('dialog', { name: t('harvest.actions.confirmTitle') });
  await expect(confirm.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await vos.check('Trotzdem abschließen?');
  await confirm.getByRole('button', { name: t('harvest.actions.confirm'), exact: true }).click();
  await expect(confirm).toBeHidden();
  await expect(page.getByRole('button', { name: t('harvest.actions.reopen'), exact: true })).toBeVisible();
  await expect(page.getByText(t('harvest.status.COMPLETED'), { exact: true })).toBeVisible();
  await vos.check('Ernte abgeschlossen');

  await share.getByRole('link', { name: n.hive, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.hive.title'), exact: true })).toBeVisible();
  await expect(page.getByText(t('harvest.hive.changeAtHarvest'), { exact: true })).toBeVisible();
  await vos.check('Volk mit Ernte');

  await page.getByRole('link', { name: upToDate('harvest.hive.toHarvestNamed') }).click();
  await expect(page.getByRole('heading', { level: 1, name: upToDate('harvest.detail.title') })).toBeVisible();
  await page.getByRole('button', { name: t('harvest.actions.reopen'), exact: true }).click();
  await expect(page.getByRole('button', { name: t('harvest.actions.finalize'), exact: true })).toBeVisible();
  await vos.check('Ernte wiedereröffnet');
});
