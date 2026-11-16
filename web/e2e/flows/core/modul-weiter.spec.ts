import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The sign-in page of a module with a session that just came back from
// the jump to /oidc/authorize: the hint with "Continue to the module"
// instead of a loop. The flow sets the marker of that jump itself, so it
// never leaves for the authorize endpoint (no client is registered).
const t = texts('app');
const AUTHORIZE = '/oidc/authorize?client_id=browsercheck&state=s';

test('Modul-Anmeldung mit Sitzung', async ({ page, vos }) => {
  await page.addInitScript((target) => {
    window.sessionStorage.setItem('vereinos.continueModule', JSON.stringify({ target, at: Date.now() }));
  }, AUTHORIZE);
  await page.goto(`/anmelden?weiter=${encodeURIComponent(AUTHORIZE)}`);
  await expect(page.getByRole('heading', { level: 1, name: t('auth.continue.title') })).toBeVisible();
  await expect(page.getByRole('status')).toHaveText(t('auth.continue.stuck'));
  await expect(page.getByRole('button', { name: t('auth.continue.submit') })).toBeVisible();
  await vos.check('Hinweis statt Schleife');

  await page.getByRole('button', { name: t('auth.continue.home') }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole('navigation', { name: t('nav.label') })).toBeVisible();
  await vos.check('Startseite');
});
