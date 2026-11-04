import { expect, test } from '../../src/check.ts';
import { ROLE } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The roles: admin and the test role of the set-up, with the rights of
// each on its card.
const t = texts('app');

test('Rollen', async ({ page, vos }) => {
  await page.goto('/verwaltung/rollen');
  await expect(page.getByRole('heading', { level: 1, name: t('roles.list.title') })).toBeVisible();
  const admin = page.getByRole('region').filter({ has: page.getByText('admin', { exact: true }) });
  await expect(admin.getByText(t('roles.list.allRights'))).toBeVisible();
  await vos.check('Rollen');

  const role = page.getByRole('region', { name: ROLE.name });
  await role.scrollIntoViewIfNeeded();
  await expect(role.getByText(ROLE.id, { exact: true })).toBeVisible();
  for (const right of ROLE.rights) {
    await expect(role.getByRole('listitem').filter({ hasText: t(`roles.right.${right.replaceAll('.', '_')}`) })).toBeVisible();
  }
  await vos.check('Rechte der Testrolle');
});
