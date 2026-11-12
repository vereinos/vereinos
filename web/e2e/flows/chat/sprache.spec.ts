import type { BrowserContext, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { bar, signIn, t } from './steps.ts';

// Account language (sdk/topbar.md): the browser is German (de-DE, as in
// playwright.config.ts); the test core takes the account language of the
// test person from its cookie, per browser context, so the four projects
// running side by side do not disturb one another. Without the cookie the
// chat and the bar stay German; with "en" the bar announces English and
// the chat follows it, the bar with it.
const LANGUAGE_COOKIE = 'vos-testcore-language';
const tEn = texts('chat', 'en');
const barEn = texts('topbar', 'en');

/** The host of the test core: the module host without its first label (chat-test2345.localhost → localhost). */
function coreHost(page: Page): string {
  return new URL(page.url()).hostname.split('.').slice(1).join('.');
}

/**
 * Sets the account language for this browser context. The bar asks the
 * core from the module host, a request of another site, so the cookie
 * needs SameSite=None and with it Secure; Chromium sends it to
 * http://localhost all the same. Given by domain, not by http:// URL:
 * with the URL Chromium drops a Secure cookie.
 */
async function accountLanguage(context: BrowserContext, domain: string, language: string): Promise<void> {
  await context.addCookies([{ name: LANGUAGE_COOKIE, value: language, domain, path: '/', sameSite: 'None', secure: true }]);
}

/** Opens the app grid of the bar and checks the tile of the core in its language. */
async function expectBar(page: Page, apps: string, core: string): Promise<void> {
  await page.getByRole('button', { name: apps, exact: true }).click();
  const grid = page.getByRole('dialog', { name: apps });
  await expect(grid.getByRole('link', { name: core })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(grid).toBeHidden();
}

test('Sprache', async ({ page, context, vos }) => {
  // Without an account language: German, as the browser.
  await signIn(page, vos);
  await expect(page.locator('html')).toHaveAttribute('lang', 'de');
  await expectBar(page, bar('apps'), bar('core'));

  // Account language English: the chat and the bar switch after loading.
  await accountLanguage(context, coreHost(page), 'en');
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: tEn('list.title') })).toBeVisible();
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await expect(page.getByRole('region', { name: tEn('list.title') }).getByRole('button', { name: tEn('list.new'), exact: true }).first()).toBeVisible();
  await expectBar(page, barEn('apps'), barEn('core'));
  await vos.check('Kontosprache Englisch');

  // The cookie gone: German again, nothing stayed behind in the module.
  await context.clearCookies({ name: LANGUAGE_COOKIE });
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('list.title') })).toBeVisible();
  await expect(page.locator('html')).toHaveAttribute('lang', 'de');
  await expectBar(page, bar('apps'), bar('core'));
});
