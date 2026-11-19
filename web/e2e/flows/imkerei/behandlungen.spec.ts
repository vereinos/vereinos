import { expect, test } from '../../src/check.ts';
import { createApiary, createHive, names, openMenuEntry, signIn, t } from './steps.ts';

// 2d-i: an own treatment product on its page (a taken name, 409, is in the
// unit tests: Chrome logs the refused answer in the console), then a
// treatment at the hive with it: groups of the choice, unit of the product,
// withdrawal period with its end, the hint of a missing lot, lot in the list
// (2,5 ml as entered, not the 3 ml the module rounds it to); a new lot keeps
// the 2,5 ml in the dialog; "Anderes Mittel" with the hint of an unknown
// withdrawal period in the dialog of an inspection.
test('Behandlungen', async ({ page, vos }, info) => {
  const n = names(info, 'Behandlungen');
  // All runs share one database: the name of a product is unique per person.
  const product = `Oxalsäure ${info.project.name}`;
  await signIn(page, vos);

  // The own products are reached from the stock (menu entry "Lager").
  await openMenuEntry(page, 'nav.inventory');
  await page.getByRole('link', { name: t('inventory.manageProducts'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('treatmentProducts.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('treatmentProducts.builtinTitle') })).toBeVisible();
  await vos.check('Behandlungsmittel');

  await page.getByRole('button', { name: t('treatmentProducts.create'), exact: true }).click();
  const create = page.getByRole('dialog', { name: t('treatmentProducts.createTitle') });
  await expect(create).toBeVisible();
  await create.getByLabel(t('treatmentProducts.field.name'), { exact: true }).fill(product);
  await create.getByLabel(t('treatmentProducts.field.applicationMethod'), { exact: true }).selectOption('TRICKLE');
  await create.getByLabel(t('treatmentProducts.field.withdrawal'), { exact: true }).fill('7');
  await vos.check('Mittel anlegen');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();
  await expect(page.getByText(product, { exact: true })).toBeVisible();

  await openMenuEntry(page, 'nav.apiaries');
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  // A treatment alone, with the own product.
  await page.getByRole('button', { name: t('actionList.create'), exact: true }).click();
  const action = page.getByRole('dialog', { name: t('actionForm.createTitle') });
  await action.getByLabel(t('actionForm.type'), { exact: true }).selectOption('TREATMENT');
  const choice = action.getByLabel(t('actionForm.treatment.product'), { exact: true });
  await expect(choice.locator('optgroup')).toHaveCount(2);
  await choice.selectOption({ label: product });
  await expect(action.getByLabel(t('actionForm.treatment.unit'), { exact: true })).toHaveValue('ml');
  await expect(action.getByText(/^Wartezeit: 7 Tage, bis /)).toBeVisible();
  await action.getByLabel(t('actionForm.treatment.amount'), { exact: true }).fill('2,5');
  await expect(action.getByText(t('actionForm.treatment.lotMissing'), { exact: true })).toBeVisible();
  await action.getByLabel(t('actionForm.treatment.lot'), { exact: true }).fill('AB12');
  await expect(action.getByText(t('actionForm.treatment.lotMissing'), { exact: true })).toBeHidden();
  await vos.check('Behandlung erfassen');
  await action.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(action).toBeHidden();
  await expect(page.getByText(`2,5 ml ${product} Ch.-B. AB12`)).toBeVisible();
  await vos.check('Volk mit Behandlung');

  // Only a new lot: the dialog starts from 2.5 ml, and so it stays.
  const amount = (d: typeof action) => d.getByLabel(t('actionForm.treatment.amount'), { exact: true });
  const edit = (lot: string) => page.getByRole('button', { name: t('actionList.edit', { name: `Behandlung 2,5 ml ${product} Ch.-B. ${lot}` }), exact: true });
  await edit('AB12').click();
  const change = page.getByRole('dialog', { name: t('actionForm.editTitle') });
  await expect(amount(change)).toHaveValue('2,5');
  await change.getByLabel(t('actionForm.treatment.lot'), { exact: true }).fill('AB13');
  await change.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(change).toBeHidden();
  await edit('AB13').click();
  await expect(amount(change)).toHaveValue('2,5');
  await change.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(change).toBeHidden();

  // At an inspection: "Anderes Mittel" with a free name.
  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await page.getByRole('button', { name: t('actionList.add'), exact: true }).click();
  const added = page.getByRole('dialog');
  await added.getByLabel(t('actionForm.type'), { exact: true }).selectOption('TREATMENT');
  await added.getByLabel(t('actionForm.treatment.product'), { exact: true }).selectOption('__OTHER__');
  await expect(added.getByText(t('actionForm.treatment.withdrawalUnknown'), { exact: true })).toBeVisible();
  await added.getByLabel(t('actionForm.treatment.productName'), { exact: true }).fill('Milchsäure 15 %');
  await added.getByLabel(t('actionForm.treatment.duration'), { exact: true }).fill('2 Wochen');
  await vos.check('Behandlung an der Durchsicht');
  await added.getByRole('button', { name: t('actionForm.apply'), exact: true }).click();
  await expect(added).toBeHidden();
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(page.getByText('Milchsäure 15 %')).toBeVisible();
  await vos.check('Durchsicht mit Behandlung');
});
