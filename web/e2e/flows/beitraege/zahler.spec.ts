import { expect, test } from '../../src/check.ts';
import { expectHelp, member, openMenuEntry, pickMember, signIn, slot, t } from './steps.ts';

// Payers: in a pair of members of its own (fifth to twelfth of the
// register, two per project) the first pays for the second by direct
// debit; the first may then not get a payer of its own (409 payer_chain,
// explained in the dialog); the row of the second goes again.
test('Zahler', async ({ page, vos }, info) => {
  const payer = member(4 + 2 * slot(info));
  const child = member(5 + 2 * slot(info));
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.payers');
  await expect(page.getByRole('heading', { level: 1, name: t('payers.title') })).toBeVisible();
  await expectHelp(page, 'zahler');
  await vos.check('Zahler');

  const search = page.getByLabel(t('member.searchList'), { exact: true });
  await search.fill(child.family);
  await expect(page.getByText(child.name, { exact: true })).toBeVisible();
  await expect(page.getByText(member(0).name, { exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: t('payers.editLabel', { name: child.name }), exact: true }).click();
  let dialog = page.getByRole('dialog', { name: t('payers.editTitle', { name: child.name }) });
  await pickMember(dialog, t('payers.field.payer'), payer);
  await dialog.getByLabel(t('payers.field.method'), { exact: true }).selectOption('DEBIT');
  await vos.check('Zahler bearbeiten');
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText(t('payers.method.DEBIT')).first()).toBeVisible();
  await expect(page.getByText(new RegExp(payer.name)).first()).toBeVisible();
  await vos.check('Zahler gespeichert');

  // The payer may not get a payer: no chains.
  await search.fill(payer.family);
  await page.getByRole('button', { name: t('payers.editLabel', { name: payer.name }), exact: true }).click();
  dialog = page.getByRole('dialog', { name: t('payers.editTitle', { name: payer.name }) });
  await pickMember(dialog, t('payers.field.payer'), child);
  vos.expectAnswer(`/api/payers/${payer.pseudonym}`, 409);
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog.getByText(t('error.payerChain'), { exact: true })).toBeVisible();
  await vos.check('Keine Ketten');
  await dialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(dialog).toBeHidden();

  // The entry of the second goes again.
  await search.fill(child.family);
  await page.getByRole('button', { name: t('payers.editLabel', { name: child.name }), exact: true }).click();
  dialog = page.getByRole('dialog', { name: t('payers.editTitle', { name: child.name }) });
  await dialog.getByRole('button', { name: t('payers.removeRow'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText(t('payers.noRow'), { exact: true })).toBeVisible();
});
