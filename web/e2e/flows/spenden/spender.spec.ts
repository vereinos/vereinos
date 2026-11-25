import { expect, test } from '../../src/check.ts';
import { expectHelp, member, openMenuEntry, pickMember, signIn, slot, status, t } from './steps.ts';

// Donors: a member of the register (its own per project), then an
// external with a made-up address; its page shows postcode and place,
// the full address only in the dialog after the notice on logging.
test('Spender', async ({ page, vos }, info) => {
  const n = slot(info);
  const m = member(n);
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.donors');
  await expect(page.getByRole('heading', { level: 1, name: t('donors.title') })).toBeVisible();
  await expectHelp(page.locator('header'), 'spender');
  await vos.check('Spender');

  await page.getByRole('button', { name: t('donors.create'), exact: true }).click();
  let dialog = page.getByRole('dialog', { name: t('donors.createTitle') });
  await pickMember(dialog, m);
  await vos.check('Spender anlegen, Mitglied');
  await dialog.getByRole('button', { name: t('donors.createSubmit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  // New, or (a second run on the same module) the donor that is there.
  await expect(status(page, t('donors.created')).or(status(page, t('donors.exists')))).toBeVisible();

  await openMenuEntry(page, 'nav.donors');
  const name = `Erika Beispiel ${n + 1}`;
  await page.getByRole('button', { name: t('donors.create'), exact: true }).click();
  dialog = page.getByRole('dialog', { name: t('donors.createTitle') });
  await dialog.getByRole('radio', { name: t('donors.kind.external'), exact: true }).check();
  await dialog.getByLabel(t('donors.form.name'), { exact: true }).fill(name);
  await dialog.getByLabel(t('donors.form.street'), { exact: true }).fill(`Lindenweg ${n + 1}`);
  await dialog.getByLabel(t('donors.form.city'), { exact: true }).fill('Chemnitz');
  await dialog.getByRole('button', { name: t('donors.createSubmit'), exact: true }).click();
  // Without postcode nothing goes out.
  await expect(dialog.getByLabel(t('donors.form.postcode'), { exact: true })).toHaveAttribute('aria-invalid', 'true');
  await vos.check('Spender anlegen, Anschrift unvollständig');
  await dialog.getByLabel(t('donors.form.postcode'), { exact: true }).fill(`0911${n}`);
  await dialog.getByRole('button', { name: t('donors.createSubmit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('donors.created'))).toBeVisible();

  await page.getByLabel(t('donors.searchList'), { exact: true }).fill(name);
  await expect(page.getByText(`0911${n} Chemnitz`).first()).toBeVisible();
  await expect(page.locator('main')).not.toContainText(`Lindenweg ${n + 1}`);
  await vos.check('Spenderliste mit Suche');
  await page.getByRole('link', { name, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();

  await page.getByRole('button', { name: t('donor.showAddress'), exact: true }).click();
  const shown = page.getByRole('dialog', { name: t('donor.addressTitle') });
  await expect(shown.getByText(t('donor.addressLogged'), { exact: true })).toBeVisible();
  await vos.check('Anschrift anzeigen, Hinweis');
  await shown.getByRole('button', { name: t('donor.addressConfirm'), exact: true }).click();
  await expect(shown.getByText(`Lindenweg ${n + 1}`, { exact: true })).toBeVisible();
  await vos.check('Anschrift angezeigt');
  await shown.getByRole('button', { name: t('action.close'), exact: true }).click();
  await expect(shown).toBeHidden();
  await expect(page.locator('body')).not.toContainText(`Lindenweg ${n + 1}`);
});
