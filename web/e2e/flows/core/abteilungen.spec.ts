import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The departments of the set-up as a tree, the menu of a department, the
// dialog "Verschieben" and the first two steps of the assistant. Nothing
// is changed: the four projects run side by side on the same core.
const t = texts('app');

test('Abteilungen', async ({ page, vos }) => {
  const football = DEPARTMENTS[0]!;
  await page.goto('/verwaltung/abteilungen');
  await expect(page.getByRole('heading', { level: 1, name: t('departments.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: football.name })).toBeVisible();
  await expect(page.getByRole('heading', { level: 3, name: football.children[0]!.name })).toBeVisible();
  for (const fee of football.fees) {
    await expect(page.getByRole('button', { name: t('departments.feeTypeEdit', { name: fee }) })).toBeVisible();
  }
  await vos.check('Baum');

  await page.getByRole('button', { name: t('departments.menuFor', { name: football.name }) }).click();
  const menu = page.getByRole('menu', { name: t('departments.menuFor', { name: football.name }) });
  await expect(menu.getByRole('menuitem', { name: new RegExp(t('departments.action.delete')) })).toHaveAttribute('aria-disabled', 'true');
  await vos.check('Menü einer Abteilung');

  await menu.getByRole('menuitem', { name: t('departments.action.move') }).click();
  const dialog = page.getByRole('dialog', { name: t('departments.dialog.move', { name: football.name }) });
  await expect(dialog.getByRole('radio', { name: new RegExp(`^${DEPARTMENTS[1]!.name}`) })).toBeEnabled();
  await expect(dialog.getByRole('radio', { name: new RegExp(`^${t('departments.dialog.top')}`) })).toBeDisabled();
  await vos.check('Verschieben');
  await dialog.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(dialog).toBeHidden();
});

test('Assistent Abteilungen einrichten', async ({ page, vos }) => {
  await page.goto('/verwaltung/abteilungen');
  await page.getByRole('button', { name: t('departments.pageMenu') }).click();
  await page.getByRole('menuitem', { name: t('departments.startWizard') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('departmentsWizard.ask.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('departmentsWizard.later') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('departmentsWizard.notNow') })).toBeVisible();
  await vos.check('Frage');

  await page.getByRole('button', { name: t('departmentsWizard.ask.yes') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('departmentsWizard.departments.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('departmentsWizard.departments.wholeClubTitle') })).toBeVisible();
  await vos.check('Abteilungen eintragen');
});
