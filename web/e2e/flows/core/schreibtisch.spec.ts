import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The desk (/) of the administrator: tiles and the navigation, as a bar
// at the bottom on the phone and as a rail on the desktop.
const t = texts('app');

test('Schreibtisch', async ({ page, vos }) => {
  await page.goto('/');
  const nav = page.getByRole('navigation', { name: t('nav.label') });
  await expect(nav).toBeVisible();
  await expect(nav.getByRole('link', { name: t('nav.desk') })).toHaveAttribute('aria-current', 'page');
  await expect(page.getByRole('heading', { name: t('desk.tiles.title') })).toBeVisible();
  // The module route of scripts/browsercheck counts as an installed module
  // (its container never runs), so there is a tile instead of the hint
  // "no modules".
  await expect(page.getByText(t('desk.tiles.empty'))).toHaveCount(0);
  await vos.check('Schreibtisch');

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect(nav).toBeInViewport();
  await vos.check('Ende der Seite');
});
