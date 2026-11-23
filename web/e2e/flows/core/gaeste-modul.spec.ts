import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import type { BrowserContext, Page, Route } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { api, CORE_DIR, pace, removeAuthenticator, savePasskey, usePasskey, withLock } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// A guest in a module (docs/konzept-gastkonten.md, sections 5 and 7): the
// waiting page sends the guest straight into its only module. There the
// top bar shows only the module, without "Verein", and the menu "Mein
// Gastzugang" and "Abmelden"; "Mein Gastzugang" leads back into the core,
// which lists the module under "Deine Apps"; /gast/abmelden has the button.
//
// One guest serves all four projects (its device session waits in
// CORE_DIR): the core allows a member 10 guest links a day, and core/gaeste
// and core/gaeste-messenger take 8 of them. So the flow does not sign the
// guest out; the vitest of /gast/abmelden checks that only the click does.
//
// The core of --core runs without vos-supervisor and without a module
// behind its route, so the flow plays the module side: GET /api/v1/topbar
// is the core's real answer for the guest (account.guest) with a test
// module with confirmed guest rights in place of the module list (which
// modules a guest gets is tested in Go, core/internal/access and topbar),
// and the module host serves a page with the real <vos-topbar> script of
// the core. Consent to guest rights: flow core/modul-gaeste.
const t = texts('app');
const bar = texts('topbar');

const CORE = 'http://localhost:8300';
const MODULE_URL = 'http://gaestetest-k7m2qx9a.localhost:8300/';
const MODULE = { id: 'gaestetest', name: { de: 'Testmodul', en: 'Test module' }, url: MODULE_URL };

const MODULE_PAGE = `<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Testmodul</title>
<script src="/sdk/topbar.v1.js" defer></script>
</head>
<body>
<vos-topbar current="${MODULE.id}" app-name="Testmodul"></vos-topbar>
<main><h1>Testmodul</h1><p>Hier sieht ein Gast, was ein Mitglied ihm freigegeben hat.</p></main>
</body>
</html>`;

type Cookies = Awaited<ReturnType<BrowserContext['cookies']>>;

/** Where the first project leaves the cookies of the guest for the others. */
const GUEST_FILE = path.join(CORE_DIR, 'guest-module.json');
const HELPER = 'Modulgast';

/**
 * The cookies of the guest's device session. The first project creates
 * the guest: an invitation through the API, accepted on a page of the core
 * without the administrator's cookie, as the phone of the guest does.
 * page shows a page of the core with the administrator's session and has
 * it again afterwards.
 */
async function guestCookies(page: Page): Promise<Cookies> {
  return withLock('guest-module', async () => {
    if (existsSync(GUEST_FILE)) return JSON.parse(readFileSync(GUEST_FILE, 'utf8')) as Cookies;
    await api(page, 'PUT', '/api/v1/club', { guests_enabled: true });
    const invite = await withLock('passkey-admin', async () => {
      const passkey = await usePasskey(page, 'admin');
      try {
        const issued = (await api(page, 'POST', '/api/v1/me/helpers/invites', { label: 'Modul' })) as { link: string };
        await savePasskey(passkey, 'admin');
        return issued;
      } finally {
        await removeAuthenticator(passkey);
      }
    });
    const admin = await page.context().cookies();
    await page.context().clearCookies();
    await pace(1);
    const status = await page.evaluate(
      async ({ token, name }) =>
        (
          await fetch('/api/v1/auth/guest-link/accept', {
            method: 'POST',
            headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
            body: JSON.stringify({ token, display_name: name }),
            credentials: 'same-origin',
          })
        ).status,
      { token: new URL(invite.link).hash.slice(1), name: HELPER },
    );
    if (status < 200 || status > 299) throw new Error(`guest-link/accept: HTTP ${status}`);
    const guest = await page.context().cookies();
    writeFileSync(GUEST_FILE, JSON.stringify(guest), { mode: 0o600 });
    await page.context().clearCookies();
    await page.context().addCookies(admin);
    return guest;
  });
}

test('Gäste im Modul', async ({ page, vos }) => {
  // The shell of the administrator asks for the club wizard only once its
  // rights are known, well after the heading shows. Swapping the cookies
  // before that answer sent the request with the guest's cookie (401).
  const wizard = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/v1/club/wizard');
  await page.goto('/konto/helfer');
  await expect(page.getByRole('heading', { level: 1, name: t('helpers.title') })).toBeVisible();
  expect((await wizard).ok()).toBe(true);
  const guest = await guestCookies(page);

  // The module side, played (see above). A page fulfilled by Playwright
  // counts as public to Chromium, which blocks its requests to localhost
  // (Private Network Access); so the module host itself answers script and
  // bar data, fetched from the core with the cookies of the context.
  const topbar = async (route: Route) => {
    const real = await page.request.get(`${CORE}/api/v1/topbar`);
    const body = (await real.json()) as Record<string, unknown>;
    await route.fulfill({ status: real.status(), json: real.ok() ? { ...body, modules: [MODULE] } : body });
  };
  await page.route(`${CORE}/api/v1/topbar`, topbar);
  await page.route(`${MODULE_URL}**`, async (route) => {
    const { pathname } = new URL(route.request().url());
    if (pathname === '/api/v1/topbar') return topbar(route);
    if (pathname === '/sdk/topbar.v1.js') {
      const script = await page.request.get(`${CORE}/sdk/topbar.v1.js`);
      return route.fulfill({ status: script.status(), contentType: 'text/javascript; charset=utf-8', body: await script.body() });
    }
    return route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: MODULE_PAGE });
  });

  // The phone of the guest: its cookie instead of the administrator's,
  // with no page of the administrator left that could still ask the core.
  await page.goto('about:blank');
  await page.context().clearCookies();
  await page.context().addCookies(guest);
  await page.goto('/gast/start');

  // Straight into the only module.
  await expect(page).toHaveURL(MODULE_URL);
  await expect(page.getByRole('heading', { level: 1, name: 'Testmodul' })).toBeVisible();
  const grid = page.getByRole('button', { name: bar('apps') });
  await expect(grid).toBeVisible();
  await expect(page.getByRole('link', { name: bar('notifications') })).toHaveCount(0);
  await vos.check('Im Modul');

  await grid.click();
  const apps = page.getByRole('dialog', { name: bar('apps') });
  await expect(apps.getByRole('link', { name: 'Testmodul' })).toBeVisible();
  await expect(apps.getByRole('link', { name: bar('core') })).toHaveCount(0);
  await expect(apps.getByRole('link', { name: bar('admin') })).toHaveCount(0);
  await vos.check('Apps des Gasts');
  await page.keyboard.press('Escape');

  await page.getByRole('button', { name: new RegExp(HELPER) }).click();
  const menu = page.getByRole('dialog', { name: HELPER });
  await expect(menu.getByRole('link')).toHaveText([bar('guestAccess'), bar('signOut')]);
  await expect(menu.getByRole('link', { name: bar('signOut') })).toHaveAttribute('href', `${CORE}/gast/abmelden`);
  await vos.check('Menü des Gasts');

  // "Mein Gastzugang" leads back into the core.
  await menu.getByRole('link', { name: bar('guestAccess') }).click();
  await expect(page).toHaveURL(`${CORE}/gast/zugang`);
  await expect(page.getByRole('heading', { level: 1, name: t('guestAccess.title') })).toBeVisible();
  const mine = page.getByRole('region', { name: t('guestAccess.apps.title') });
  await expect(mine.getByRole('link', { name: 'Testmodul' })).toHaveAttribute('href', MODULE_URL);
  await mine.scrollIntoViewIfNeeded();
  await vos.check('Mein Gastzugang mit Apps');

  // The page of "Abmelden": signing out needs the click there (not done, see above).
  await page.goto('/gast/abmelden');
  await expect(page.getByRole('heading', { level: 1, name: t('guestSignOut.title') })).toBeFocused();
  await expect(page.getByRole('main').getByRole('button', { name: t('auth.account.signOut') })).toBeVisible();
  await expect(page.getByRole('link', { name: t('guestSignOut.back') })).toHaveAttribute('href', '/gast/zugang');
  await vos.check('Abmelden');
});
