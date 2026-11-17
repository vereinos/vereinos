import { expect, test } from '../../src/check.ts';
import { DEPARTMENTS, MEMBERS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The member list with the members of the set-up and its department
// filter, one member page with its fields and departments and the dialog
// "Abteilung hinzufügen", and back. Nothing is changed.
const t = texts('app');

test('Mitglieder', async ({ page, vos }) => {
  await page.goto('/verwaltung/mitglieder');
  await expect(page.getByRole('heading', { level: 1, name: t('members.list.title') })).toBeVisible();
  const list = page.getByRole('list', { name: t('members.list.title') });
  for (const m of MEMBERS) {
    await expect(list.getByRole('link', { name: t('members.list.name', { family: m.family_name, given: m.given_name }) })).toBeVisible();
  }
  await vos.check('Liste');

  await page.getByLabel(t('departments.filter.label'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.name });
  const anna0 = MEMBERS[0]!;
  await expect(list.getByRole('link')).toHaveCount(1);
  await expect(list.getByRole('link', { name: t('members.list.name', { family: anna0.family_name, given: anna0.given_name }) })).toBeVisible();
  await expect(page.getByLabel(t('departments.filter.subtree'))).toBeChecked();
  await vos.check('Filter Abteilung');
  await page.getByLabel(t('departments.filter.label'), { exact: true }).selectOption({ label: t('departments.filter.all') });
  // The three members and the administrator's own (ADMIN_MEMBER).
  await expect(list.getByRole('link')).toHaveCount(MEMBERS.length + 1);

  const anna = MEMBERS[0]!;
  await list.getByRole('link', { name: t('members.list.name', { family: anna.family_name, given: anna.given_name }) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('members.edit.title') })).toBeVisible();
  await expect(page.getByLabel(t('members.form.givenName'))).toHaveValue(anna.given_name);
  await expect(page.getByLabel(t('members.form.familyName'))).toHaveValue(anna.family_name);
  await expect(page.getByLabel(t('members.form.joinedOn'))).toHaveValue(anna.joined_on);
  const departments = page.getByRole('region', { name: t('departments.member.title') });
  await expect(departments.getByRole('heading', { level: 3, name: DEPARTMENTS[0]!.name })).toBeVisible();
  await expect(departments.getByText(t('departments.member.fee', { fee: DEPARTMENTS[0]!.fees[0]! }), { exact: false })).toBeVisible();
  await vos.check('Mitgliedsseite');

  await departments.getByRole('button', { name: t('departments.member.add') }).click();
  const dialog = page.getByRole('dialog', { name: t('departments.member.addTitle') });
  await dialog.getByLabel(t('departments.member.department'), { exact: true }).selectOption({ label: DEPARTMENTS[0]!.name });
  await expect(dialog.getByLabel(t('departments.member.feeType'))).toBeVisible();
  await vos.check('Abteilung hinzufügen');
  await dialog.getByRole('button', { name: t('departments.dialog.cancel') }).click();
  await expect(dialog).toBeHidden();

  await page.goBack();
  await expect(page).toHaveURL(/\/verwaltung\/mitglieder$/);
  await expect(page.getByRole('heading', { level: 1, name: t('members.list.title') })).toBeVisible();
  await vos.check('Zurück zur Liste');
});
