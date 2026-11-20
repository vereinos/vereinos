import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The link in a club mail (docs/e-mail.md, "Rundmail"): /abmelden without
// signing in. The token is not a real one; the core answers 204 for any
// token, so the click changes nothing and every project can run it.
const t = texts('app');

test.use({ storageState: { cookies: [], origins: [] }, trace: 'off' });

test('Abmelden', async ({ page, vos }) => {
  vos.expectAnswer('/api/v1/me', 401);
  await page.goto('/abmelden#browsercheck-not-a-real-token');
  await expect(page.getByRole('heading', { level: 1, name: t('unsubscribe.title') })).toBeVisible();
  await expect(page).toHaveURL(/\/abmelden$/);
  const button = page.getByRole('button', { name: t('unsubscribe.confirm') });
  await expect(button).toBeVisible();
  await vos.check('Frage');
  await button.click();
  await expect(page.locator('[data-done]')).toBeVisible();
  await vos.check('Erledigt');
});
