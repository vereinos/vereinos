import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { onPhone } from '../../src/desktop.ts';
import { texts } from '../../src/i18n.ts';

// The rail from 600px without labels (settings.rail, per device in
// localStorage): the toggle at the foot of the rail, the reload, and the
// way back through the profile menu. Below 600px there is neither toggle
// nor group in the menu. Changes nothing at the core; the choice lives in
// the context of the project.
const t = texts('app');
const top = texts('topbar');

/** The text of the label tooltip after a control: shown on hover, hidden from screen readers. */
const tooltipOf = (el: Locator) => el.locator('xpath=following-sibling::*[@role="tooltip"][1]');

const stored = (page: Page) =>
  page.evaluate(() => (JSON.parse(localStorage.getItem('vereinos.settings') ?? '{}') as { rail?: string }).rail);

test('Seitenleiste', async ({ page, vos }) => {
  await page.goto('/');
  const nav = page.getByRole('navigation', { name: t('nav.label') });
  await expect(nav).toBeVisible();
  const toggle = nav.getByRole('button', { name: t('nav.rail.toggle') });
  const menuButton = page.getByRole('button', { name: new RegExp(top('profileSettings')) });
  const railGroup = page.getByRole('group', { name: t('settings.rail.label') });

  if (onPhone()) {
    await expect(nav.getByRole('link', { name: t('nav.calendar') })).toBeVisible();
    await expect(toggle).toHaveCount(0);
    await menuButton.click();
    await expect(page.getByRole('group', { name: t('settings.scheme.label') })).toBeVisible();
    await expect(railGroup).toHaveCount(0);
    await vos.check('Profilmenü ohne Seitenleiste');
    return;
  }

  const width = () => nav.evaluate((n) => Math.round(n.getBoundingClientRect().width));
  // Inside the link: its label tooltip, a sibling, says the same.
  const label = nav.getByRole('link', { name: t('nav.calendar') }).getByText(t('nav.calendar'), { exact: true });
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(tooltipOf(toggle)).toHaveText(t('nav.rail.collapse'));
  await expect(tooltipOf(toggle)).toHaveAttribute('aria-hidden', 'true');
  await expect.poll(width).toBe(96);
  await expect(label).toBeInViewport();
  await vos.check('Mit Beschriftung');

  // Keyboard: Enter folds, Space unfolds; the focus stays on the toggle.
  await toggle.focus();
  await page.keyboard.press('Enter');
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(toggle).toBeFocused();
  await page.keyboard.press('Space');
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(toggle).toBeFocused();

  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(tooltipOf(toggle)).toHaveText(t('nav.rail.expand'));
  await expect(toggle).toBeFocused();
  await expect.poll(width).toBe(80);
  const calendar = nav.getByRole('link', { name: t('nav.calendar') });
  await expect(tooltipOf(calendar)).toHaveText(t('nav.calendar'));
  await calendar.hover();
  await expect(tooltipOf(calendar)).toBeVisible();
  await page.mouse.move(400, 400);
  await expect(tooltipOf(calendar)).toBeHidden();
  await expect(nav.getByRole('link', { name: t('nav.desk') })).toHaveAttribute('aria-current', 'page');
  // Kept for screen readers, not shown: clipped to one pixel.
  expect(await label.evaluate((el) => getComputedStyle(el).position)).toBe('absolute');
  expect(await stored(page)).toBe('icons');
  await vos.check('Nur Symbole');

  await page.reload();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect.poll(width).toBe(80);
  await expect(tooltipOf(nav.getByRole('link', { name: t('nav.calendar') }))).toHaveText(t('nav.calendar'));

  await menuButton.click();
  await expect(railGroup.getByRole('radio', { name: t('settings.rail.icons') })).toBeChecked();
  await railGroup.getByRole('radio', { name: t('settings.rail.labels') }).check();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await vos.check('Profilmenü mit Seitenleiste');
  await page.keyboard.press('Escape');
  await expect(railGroup).toBeHidden();
  await expect.poll(width).toBe(96);
  await expect(tooltipOf(nav.getByRole('link', { name: t('nav.calendar') }))).toHaveCount(0);
  expect(await stored(page)).toBe('labels');
  await vos.check('Wieder mit Beschriftung');
});
