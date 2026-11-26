import type { BrowserContext, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { env } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// "Für mich" (sdk/topbar.md, provides.self_service) with the fixture
// "meinbereich" of the test core (sdk/testdata/selfservice,
// core/cmd/vos-testcore/selfservice.go): a module with a right nobody
// holds and a page for every member. Ida, a member without any right,
// finds the page in the app grid under "Für mich" and opens it; the module
// itself stays out of the grid. The guest Tom sees no "Für mich".
const t = texts('topbar');
const PERSON_COOKIE = 'vos_testcore_person';
const host = env.selftestURL.replace('//selftest-', '//meinbereich-');
const PAGE = 'Mein Bereich';

/** The host of the test core: the module host without its first label. */
function coreHost(info: TestInfo): string {
  return new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
}

// Like imkerei/gast-handy: the bar asks the core from another host, so the
// cookie needs SameSite=None and with it Secure.
async function signInAs(context: BrowserContext, info: TestInfo, person: 'ida' | 'tom'): Promise<void> {
  await context.clearCookies();
  await context.addCookies([{ name: PERSON_COOKIE, value: person, domain: coreHost(info), path: '/', sameSite: 'None', secure: true }]);
}

test('Für mich', async ({ page, context, vos }, info) => {
  await signInAs(context, info, 'ida');
  await page.goto(`${env.selftestURL}/nav/`);
  await page.getByRole('button', { name: t('apps') }).click();
  const grid = page.getByRole('dialog', { name: t('apps') });
  await expect(grid).toBeVisible();
  const forMe = grid.getByRole('list', { name: t('forMe') });
  await expect(grid.getByRole('heading', { level: 3, name: t('forMe') })).toBeVisible();
  const link = forMe.getByRole('link', { name: PAGE, exact: true });
  await expect(link).toHaveAttribute('href', `${host}/selfservice/`);
  // Only a link: the module itself is not among the apps.
  await expect(grid.getByRole('link', { name: 'Mein Bereich (Test)' })).toHaveCount(0);
  await vos.check('Raster mit „Für mich“');

  await link.click();
  await expect(page).toHaveURL(`${host}/selfservice/`);
  await expect(page.getByRole('heading', { level: 1, name: PAGE })).toBeVisible();
  await vos.check('Seite für Mitglieder');

  // On its page the entry is the marked one.
  await page.getByRole('button', { name: t('apps') }).click();
  await expect(forMe.getByRole('link', { name: PAGE, exact: true })).toHaveAttribute('aria-current', 'page');
  await vos.check('Raster auf der Seite');
  await page.keyboard.press('Escape');
  await expect(grid).toBeHidden();

  // A guest gets no "Für mich".
  await signInAs(context, info, 'tom');
  await page.goto(`${env.selftestURL}/nav/`);
  await page.getByRole('button', { name: t('apps') }).click();
  await expect(grid).toBeVisible();
  await expect(grid.getByRole('heading', { name: t('forMe') })).toHaveCount(0);
  await expect(grid.getByRole('link', { name: PAGE })).toHaveCount(0);
});
