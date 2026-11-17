import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The step "You in the club" of the club wizard and the navigation of the
// administration with the inbox. The wizard answers (page.route) at that
// step, so nothing before it is saved; "Next" is never clicked, so no
// member is created and the other flows keep their data.
const t = texts('app');

test('Einrichtung und Navigation', async ({ page, vos }) => {
  await page.route('**/api/v1/club/wizard', (route) =>
    route.request().method() === 'GET' ? route.fulfill({ json: { state: 'open', step: 2 } }) : route.continue(),
  );
  // The set-up links the administrator with a member (ADMIN_MEMBER); the
  // step shows its switch only for an account without one.
  await page.route('**/api/v1/auth/status', async (route) => {
    const response = await route.fetch();
    const json = (await response.json()) as { account?: { member?: boolean } };
    if (json.account) json.account.member = false;
    await route.fulfill({ response, json });
  });
  await page.goto('/verwaltung/verein/einrichten');
  await expect(page.getByRole('heading', { level: 1, name: t('clubWizard.member.title') })).toBeVisible();
  const toggle = page.getByRole('switch', { name: t('clubWizard.member.switch') });
  await expect(toggle).not.toBeChecked();
  await expect(page.getByRole('button', { name: t('clubWizard.later') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubWizard.notNow') })).toBeVisible();
  await vos.check('Du im Verein');

  await toggle.check();
  await expect(page.getByLabel(t('members.form.joinedOn'))).toHaveValue('');
  await expect(page.getByText(t('clubWizard.member.consequences'))).toBeVisible();
  await vos.check('Du im Verein, Schalter an');

  // Postfach is a destination of the administration and stays current on its subpages.
  await page.goto('/verwaltung/postfach/druckliste');
  const nav = page.getByRole('navigation', { name: t('nav.adminLabel') });
  await expect(nav.getByRole('link', { name: t('nav.inbox') })).toHaveAttribute('aria-current', 'page');
  // All seven on the rail; the bar below 600 px shows four and "More" with the other three.
  const wide = (page.viewportSize()?.width ?? 0) >= 600;
  await expect(nav.getByRole('link')).toHaveCount(wide ? 7 : 4);
  await vos.check('Navigation mit Postfach');
  if (wide) return;

  const more = nav.getByRole('button', { name: t('nav.more') });
  await more.click();
  await expect(more).toHaveAttribute('aria-expanded', 'true');
  for (const label of ['nav.accounts', 'nav.club', 'nav.roles']) {
    await expect(nav.getByRole('link', { name: t(label) })).toBeVisible();
  }
  await expect(nav.getByRole('link', { name: t('nav.accounts') })).toBeFocused();
  await vos.check('Navigation mit „Mehr“ offen');
  await page.keyboard.press('Escape');
  await expect(more).toHaveAttribute('aria-expanded', 'false');
  await expect(more).toBeFocused();
});
