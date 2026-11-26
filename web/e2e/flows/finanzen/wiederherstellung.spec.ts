import { expect, test } from '../../src/check.ts';
import { expectHelp, menu, signIn, t } from './steps.ts';

// The restore marker of scripts/browsercheck locks booking: the first
// project to come confirms the next numbers in the dialog (a value under
// the suggestion and a missing tick stay at their field), the others find
// it done. Afterwards no banner, and booking is open.
test('Wiederherstellung', async ({ page, vos }) => {
  await signIn(page, vos);
  await expectHelp(page.locator('header'), 'kassenbuch');
  await expect(page.getByRole('region', { name: t('restore.title') })).toHaveCount(0);
  await menu(page).getByRole('link', { name: t('nav.book'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('book.title') })).toBeVisible();
  await expect(page.getByText(t('book.locked'), { exact: true })).toHaveCount(0);
  await expect(page.locator('main form').getByRole('button', { name: t('book.submit'), exact: true })).toBeEnabled();
  await vos.check('Buchen nach der Bestätigung');
});
