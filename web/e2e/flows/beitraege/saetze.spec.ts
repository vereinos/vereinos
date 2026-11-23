import { expect, test } from '../../src/check.ts';
import { expectHelp, openMenuEntry, plain, signIn, slot, t } from './steps.ts';

// Fee rates: create a quarterly rate for "Jugend" from a month of 2028
// (one per project, so the projects never meet: a fee type has one rate
// per month), a second one for the same month is refused (409 conflict,
// the dialog stays open), change the amount, delete it with the
// question. 2028 lies after the years of the flow sollstellung.
const MONTHS = ['Januar', 'Februar', 'März', 'April'];

test('Sätze', async ({ page, vos }, info) => {
  const n = slot(info);
  const month = `2028-0${n + 1}`;
  const monthName = `${MONTHS[n]} 2028`;
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.rates');
  await expect(page.getByRole('heading', { level: 1, name: t('rates.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: 'Hauptverein' })).toBeVisible();
  await expectHelp(page, 'saetze');
  await vos.check('Beitragssätze');

  const fill = async (amount: string) => {
    await page.getByRole('button', { name: t('rates.createFor', { feeType: 'Jugend' }), exact: true }).click();
    const dialog = page.getByRole('dialog', { name: t('rates.createTitle', { feeType: 'Jugend' }) });
    await dialog.getByLabel(t('rates.field.amount'), { exact: true }).fill(amount);
    await dialog.getByLabel(t('rates.field.kind'), { exact: true }).selectOption('QUARTER');
    await dialog.getByLabel(t('rates.field.validFrom'), { exact: true }).fill(month);
    await dialog.getByLabel(t('rates.field.dueDays'), { exact: true }).fill('14');
    return dialog;
  };

  // An amount with more than cents stays at the field.
  let dialog = await fill('7,505');
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog.getByText(t('form.amountInvalid'), { exact: true })).toBeVisible();
  await vos.check('Satz anlegen, Betrag falsch');
  await dialog.getByLabel(t('rates.field.amount'), { exact: true }).fill('7,5');
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
  const rate = (amount: string) =>
    t('rates.from', { month: monthName, rate: t('rates.rate', { amount, kind: t('rates.kindName.QUARTER'), days: 14 }) });
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain(rate('7,50 €'));

  // The same month again: 409 conflict, explained in the dialog.
  vos.expectAnswer('/api/fee-rates', 409);
  dialog = await fill('9');
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog.getByText(t('error.rateConflict'), { exact: true })).toBeVisible();
  await vos.check('Satz anlegen, Monat schon belegt');
  await dialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(dialog).toBeHidden();

  // Change the amount.
  await page.getByRole('button', { name: t('rates.editLabel', { feeType: 'Jugend', month: monthName }), exact: true }).click();
  const edit = page.getByRole('dialog', { name: t('rates.editTitle', { feeType: 'Jugend' }) });
  await expect(edit.getByLabel(t('rates.field.amount'), { exact: true })).toHaveValue('7,50');
  await edit.getByLabel(t('rates.field.amount'), { exact: true }).fill('8');
  await edit.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(edit).toBeHidden();
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain(rate('8,00 €'));
  await vos.check('Satz geändert');

  // Delete it.
  await page.getByRole('button', { name: t('rates.deleteLabel', { feeType: 'Jugend', month: monthName }), exact: true }).click();
  const remove = page.getByRole('dialog', { name: t('rates.deleteTitle', { feeType: 'Jugend' }) });
  await expect(remove.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await vos.check('Satz löschen');
  await remove.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(remove).toBeHidden();
  await expect(page.getByRole('button', { name: t('rates.deleteLabel', { feeType: 'Jugend', month: monthName }), exact: true })).toHaveCount(0);
});
