import { expect, test } from '../../src/check.ts';
import { env } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// The module menu <vos-nav> (sdk/nav.md) on the menu test page of the test
// core (core/cmd/vos-testcore/selftest.go): six entries, so four and "More";
// "Karte" is taken over by the page script without loading.
const t = texts('topbar');
const page0 = `${env.selftestURL}/nav/`;

test('Modul-Menü', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  await page.goto(page0);
  const nav = page.getByRole('navigation', { name: t('navLabel') });
  await expect(nav).toBeVisible();
  await expect(nav.getByRole('link')).toHaveCount(4);
  const more = nav.getByRole('button', { name: t('navMore') });
  await expect(more).toHaveAttribute('aria-expanded', 'false');
  await expect(nav.getByRole('link', { name: 'Übersicht' })).toHaveAttribute('aria-current', 'page');
  await vos.check('Menü');

  const viewport = page.viewportSize()!;
  const box = (await nav.boundingBox())!;
  const bar = (await page.locator('vos-topbar').boundingBox())!;
  if (phone) {
    // Navigation bar at the bottom, the whole width.
    expect(Math.round(box.y + box.height)).toBe(viewport.height);
    expect(Math.round(box.width)).toBe(viewport.width);
    expect(Math.round(box.height)).toBeGreaterThanOrEqual(80);
  } else {
    // Navigation rail on the left, below the top bar.
    expect(Math.round(box.x)).toBe(0);
    expect(Math.round(box.width)).toBe(80);
    expect(box.y).toBeGreaterThanOrEqual(bar.y + bar.height - 0.5);
    // The top bar keeps the whole width above the rail.
    expect(Math.round(bar.x)).toBe(0);
    expect(Math.round(bar.width)).toBe(viewport.width);
    const h1 = (await page.getByRole('heading', { level: 1 }).boundingBox())!;
    expect(h1.x).toBeGreaterThanOrEqual(80);
  }

  // The last paragraph is not hidden behind the bar.
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  const last = page.locator('#last');
  await expect(last).toBeInViewport();
  const lastBox = (await last.boundingBox())!;
  const navNow = (await nav.boundingBox())!;
  if (phone) expect(lastBox.y + lastBox.height).toBeLessThanOrEqual(navNow.y + 0.5);
  else expect(lastBox.x).toBeGreaterThanOrEqual(navNow.x + navNow.width);
  await vos.check('Ende der Seite');
  await page.evaluate(() => window.scrollTo(0, 0));

  // "More": opens with its first link focused, Escape closes and returns the focus.
  await more.click();
  const dialog = page.getByRole('dialog', { name: t('navMore') });
  await expect(dialog).toBeVisible();
  const rows = dialog.getByRole('link');
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toBeFocused();
  if (phone) {
    // A modal sheet: Tab stays inside.
    await page.keyboard.press('Tab');
    await expect(rows.nth(1)).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(dialog.getByRole('button', { name: t('navClose') })).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(rows.first()).toBeFocused();
  }
  await vos.check('Mehr offen');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(more).toBeFocused();

  // The page cancels vos-nav-navigate for "Karte": no reload.
  await page.evaluate(() => {
    (window as unknown as { vosStay: boolean }).vosStay = true;
  });
  await nav.getByRole('link', { name: 'Karte' }).click();
  await expect(page).toHaveURL(/\/nav\/karte$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Karte' })).toBeVisible();
  await expect(nav.getByRole('link', { name: 'Karte' })).toHaveAttribute('aria-current', 'page');
  await expect(nav.getByRole('link', { name: 'Übersicht' })).not.toHaveAttribute('aria-current', 'page');
  expect(await page.evaluate(() => (window as unknown as { vosStay?: boolean }).vosStay)).toBe(true);
  await vos.check('Ohne Neuladen');

  // An entry in "More" loads normally; "More" then carries the indicator.
  await more.click();
  await dialog.getByRole('link', { name: 'Einstellungen' }).click();
  await expect(page).toHaveURL(/\/nav\/einstellungen$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Einstellungen' })).toBeVisible();
  await expect(more).toHaveAttribute('data-active', 'true');
  await vos.check('Aktiv in Mehr');
});
