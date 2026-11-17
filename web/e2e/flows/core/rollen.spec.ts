import { expect, test } from '../../src/check.ts';
import { ROLE } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';
import { desktopView } from '../../src/desktop.ts';

// The roles: admin and the test role of the set-up, with the rights of
// each on its card, then the role editor page (create in three steps,
// edit the test role) and the question before deleting. Nothing is
// saved: the four projects run side by side on the same core.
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
    await expect(role.getByRole('listitem').filter({ hasText: t(`roles.rightShort.${right.replaceAll('.', '_')}`) })).toBeVisible();
  }
  await vos.check('Rechte der Testrolle');
});

test('Rollen-Editor', async ({ page, vos }) => {
  await page.goto('/verwaltung/rollen');
  await desktopView(page, 'roles');
  await page.getByRole('link', { name: t('roles.list.create') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('roles.editor.createTitle') })).toBeVisible();
  await page.getByLabel(t('roles.editor.name'), { exact: true }).fill('Übungsleitung Jugend');
  await expect(page.getByLabel(t('roles.editor.id'), { exact: true })).toHaveValue('uebungsleitung-jugend');
  await vos.check('Rolle anlegen: Name');
  await page.getByRole('button', { name: t('roles.editor.next') }).click();

  // The groups are folded; the module of the set-up names its rights.
  const core = page.locator('[data-right-group="core"] h3 button');
  const imkerei = page.locator('[data-right-group="imkerei"] h3 button');
  await expect(core).toHaveAttribute('aria-expanded', 'false');
  await expect(imkerei).toContainText('Imkerei');
  await vos.check('Rolle anlegen: Rechte zugeklappt');
  await core.click();
  await imkerei.click();
  await page.getByRole('checkbox', { name: t('roles.rightShort.core_members_write') }).check();
  await expect(page.getByRole('checkbox', { name: t('roles.rightShort.core_members_read') })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: 'Stände und Völker ansehen' })).toBeEnabled();
  await vos.check('Rolle anlegen: Rechte');
  // Taking it away asks first: the box stays ticked until the answer.
  await page.getByRole('checkbox', { name: t('roles.rightShort.core_members_read') }).click();
  const deps = page.getByRole('alertdialog', { name: t('roles.editor.dependents.title') });
  await expect(deps).toContainText(t('roles.rightShort.core_members_write'));
  await vos.check('Abhängige Rechte');
  await deps.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await page.getByRole('button', { name: t('roles.editor.next') }).click();
  await expect(page.locator('[data-role-summary] [data-auto]')).toHaveCount(1);
  await vos.check('Rolle anlegen: Zusammenfassung');
  await page.getByRole('button', { name: t('roles.editor.cancel') }).click();
  const discard = page.getByRole('alertdialog', { name: t('roles.editor.discard.title') });
  await discard.getByRole('button', { name: t('roles.editor.discard.confirm') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeVisible();

  const role = page.getByRole('region', { name: ROLE.name });
  await role.getByRole('button', { name: t('roles.list.editLabel', { role: ROLE.name }) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('roles.editor.editTitle', { name: ROLE.name }) })).toBeVisible();
  await page.getByRole('button', { name: t('roles.editor.next') }).click();
  await page.locator('[data-right-group="core"] h3 button').click();
  for (const right of ROLE.rights) await expect(page.locator(`input[value="${right}"]`)).toBeChecked();
  await vos.check('Rechte bearbeiten');
  await page.getByRole('button', { name: t('roles.editor.cancel') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeVisible();

  await role.getByRole('button', { name: t('roles.list.deleteLabel', { role: ROLE.name }) }).click();
  const ask = page.getByRole('alertdialog', { name: t('roles.delete.title') });
  await expect(ask.getByRole('button', { name: t('departments.dialog.cancel') })).toBeFocused();
  await expect(ask.getByText(t('roles.delete.none'))).toBeVisible();
  await vos.check('Rolle löschen');
  await ask.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(ask).toBeHidden();
});
