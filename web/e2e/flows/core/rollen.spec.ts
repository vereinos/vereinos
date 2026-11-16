import { expect, test } from '../../src/check.ts';
import { ROLE } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The roles: admin and the test role of the set-up, with the rights of
// each on its card, then the role editor (create, edit the rights of the
// test role) and the question before deleting. Nothing is saved: the four
// projects run side by side on the same core.
const t = texts('app');

test('Rollen', async ({ page, vos }) => {
  await page.goto('/verwaltung/rollen');
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeVisible();
  const admin = page.getByRole('region').filter({ has: page.getByText('admin', { exact: true }) });
  await expect(admin.getByText(t('roles.list.allRights'))).toBeVisible();
  await expect(admin.getByRole('button')).toHaveCount(0);
  await vos.check('Rollen');

  const role = page.getByRole('region', { name: ROLE.name });
  await role.scrollIntoViewIfNeeded();
  await expect(role.getByText(ROLE.id, { exact: true })).toBeVisible();
  for (const right of ROLE.rights) {
    await expect(role.getByRole('listitem').filter({ hasText: t(`roles.right.${right.replaceAll('.', '_')}`) })).toBeVisible();
  }
  await vos.check('Rechte der Testrolle');
});

test('Rollen-Editor', async ({ page, vos }) => {
  await page.goto('/verwaltung/rollen');
  await page.getByRole('button', { name: t('roles.list.create') }).click();
  const create = page.getByRole('dialog', { name: t('roles.editor.createTitle') });
  await create.getByLabel(t('roles.editor.name'), { exact: true }).fill('Übungsleitung Jugend');
  await expect(create.getByLabel(t('roles.editor.id'), { exact: true })).toHaveValue('uebungsleitung-jugend');
  // The module of the set-up names its rights.
  await expect(create.locator('details[data-right-group="imkerei"] summary')).toContainText('Imkerei');
  await expect(create.getByRole('checkbox', { name: 'Stände und Völker ansehen' })).toBeEnabled();
  await vos.check('Rolle anlegen');
  await create.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(create).toBeHidden();

  const role = page.getByRole('region', { name: ROLE.name });
  await role.getByRole('button', { name: t('roles.list.editLabel', { role: ROLE.name }) }).click();
  const edit = page.getByRole('dialog', { name: t('roles.editor.editTitle', { name: ROLE.name }) });
  for (const right of ROLE.rights) await expect(edit.locator(`input[value="${right}"]`)).toBeChecked();
  await vos.check('Rechte bearbeiten');
  await edit.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(edit).toBeHidden();

  await role.getByRole('button', { name: t('roles.list.deleteLabel', { role: ROLE.name }) }).click();
  const ask = page.getByRole('alertdialog', { name: t('roles.delete.title') });
  await expect(ask.getByRole('button', { name: t('departments.dialog.cancel') })).toBeFocused();
  await expect(ask.getByText(t('roles.delete.none'))).toBeVisible();
  await vos.check('Rolle löschen');
  await ask.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(ask).toBeHidden();
});
