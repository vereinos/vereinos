import { expect, test } from '../../src/check.ts';
import { MEMBERS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The member list with the three members of the set-up, one member page
// with its fields, and back.
const t = texts('app');

test('Mitglieder', async ({ page, vos }) => {
  await page.goto('/verwaltung/mitglieder');
  await expect(page.getByRole('heading', { level: 1, name: t('members.list.title') })).toBeVisible();
  const list = page.getByRole('list', { name: t('members.list.title') });
  for (const m of MEMBERS) {
    await expect(list.getByRole('link', { name: t('members.list.name', { family: m.family_name, given: m.given_name }) })).toBeVisible();
  }
  await vos.check('Liste');

  const anna = MEMBERS[0]!;
  await list.getByRole('link', { name: t('members.list.name', { family: anna.family_name, given: anna.given_name }) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('members.edit.title') })).toBeVisible();
  await expect(page.getByLabel(t('members.form.givenName'))).toHaveValue(anna.given_name);
  await expect(page.getByLabel(t('members.form.familyName'))).toHaveValue(anna.family_name);
  await expect(page.getByLabel(t('members.form.joinedOn'))).toHaveValue(anna.joined_on);
  await vos.check('Mitgliedsseite');

  await page.goBack();
  await expect(page).toHaveURL(/\/verwaltung\/mitglieder$/);
  await expect(page.getByRole('heading', { level: 1, name: t('members.list.title') })).toBeVisible();
  await vos.check('Zurück zur Liste');
});
