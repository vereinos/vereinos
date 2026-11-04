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
  // Without modules there is no tile, only the hint where they come from.
  await expect(page.getByText(t('desk.tiles.empty'))).toBeVisible();
  await vos.check('Schreibtisch');

  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect(nav).toBeInViewport();
  await vos.check('Ende der Seite');
});
