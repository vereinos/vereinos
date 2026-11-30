import { expect, test } from '../../src/check.ts';
import { env } from '../../src/env.ts';
import { pageFetch } from '../../src/fetch.ts';
import { bar, GROUP, GROUP_TEST, menu, openMenuEntry, signIn, t } from './steps.ts';

// The donations in the menu group "Finanzen" (sdk/nav.md): the pages of the
// fixtures of the test core first (sdk/testdata/group: the anchor
// "finanzen" with "Kassenbuch" and "Kassenbericht", then "gruppentest"),
// then the one group page "Spenden" (module.json, "/" of the module), then
// the own entries; the own "/" ("Zuwendungen") gives way to "Spenden".
// That is more than five destinations, so the own entries are under "Mehr".
// The app grid shows the tile "Finanzen" in place of the donations.
const anchor = env.selftestURL.replace('//selftest-', '//finanzen-');
const groupTest = env.selftestURL.replace('//selftest-', '//gruppentest-');

test('Menügruppe', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  const warnings: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'warning' && msg.text().includes('menu group')) warnings.push(msg.text());
  });
  await signIn(page, vos);
  const me = await pageFetch(page, 'GET', '/api/me');
  expect(me.status).toBe(200);
  const self = (JSON.parse(me.text) as { self: boolean }).self;

  const nav = menu(page);
  await expect(page.getByRole('navigation', { name: GROUP, exact: true })).toHaveCount(1);
  await expect(nav).toHaveAccessibleName(GROUP);
  const links = nav.getByRole('link');
  const shown = ['Kassenbuch', 'Kassenbericht', GROUP_TEST, t('app.name')];
  await expect(links).toHaveText(shown);
  const hrefs = await links.evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href));
  expect(hrefs).toEqual([`${anchor}/group/`, `${anchor}/group/bericht`, `${groupTest}/group/`, `${env.moduleURL}/`]);
  await expect(nav.getByRole('link', { name: t('app.name'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(nav.locator('[aria-current]')).toHaveCount(1);
  await expect(nav.getByRole('link', { name: t('nav.donations'), exact: true })).toHaveCount(0);
  // The rail shows the name of the group, the bar keeps its room.
  await expect(nav.getByText(GROUP, { exact: true })).toHaveCount(phone ? 0 : 1);

  // The own entries under "Mehr", filtered by rights as before.
  const more = nav.getByRole('button', { name: bar('navMore') });
  await expect(more).toHaveCount(1);
  await more.click();
  const panel = page.getByRole('dialog', { name: bar('navMore') });
  await expect(panel).toBeVisible();
  const own = ['nav.donors', 'nav.receipts', 'nav.import', 'nav.settings', 'nav.setup', ...(self ? ['mine.nav'] : [])].map((k) => t(k));
  await expect(panel.getByRole('link')).toHaveText(own);
  await vos.check('Menü mit Gruppe, Mehr');
  await page.keyboard.press('Escape');
  await expect(panel).toBeHidden();
  await vos.check('Menü mit Gruppe');

  // The app grid: one tile "Finanzen", marked, no tile of the donations or the fixture.
  await page.getByRole('button', { name: bar('apps') }).click();
  const grid = page.getByRole('dialog', { name: bar('apps') });
  await expect(grid).toBeVisible();
  const tile = grid.getByRole('link', { name: GROUP, exact: true });
  await expect(tile).toHaveCount(1);
  await expect(tile).toHaveAttribute('aria-current', 'page');
  await expect(tile).toHaveAttribute('href', `${anchor}/group/`);
  await expect(grid.getByRole('link', { name: t('app.name'), exact: true })).toHaveCount(0);
  await expect(grid.getByRole('link', { name: GROUP_TEST, exact: true })).toHaveCount(0);
  await vos.check('Raster mit Gruppe');
  await page.keyboard.press('Escape');
  await expect(grid).toBeHidden();

  // An own page under "Mehr": the group stays in front, "Mehr" carries the
  // active indicator and its list marks the one entry.
  await openMenuEntry(page, 'nav.donors');
  await expect(page.getByRole('heading', { level: 1, name: t('donors.title') })).toBeVisible();
  await expect(links).toHaveText(shown);
  await expect(nav.locator('[aria-current]')).toHaveCount(0);
  await expect(more).toHaveAttribute('data-active', 'true');
  await more.click();
  await expect(panel.getByRole('link', { name: t('nav.donors'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(panel.locator('[aria-current]')).toHaveCount(1);
  await page.keyboard.press('Escape');
  await expect(panel).toBeHidden();
  await vos.check('Spender mit Gruppe');

  // Back through the group page "Spenden".
  await openMenuEntry(page, 'app.name');
  await expect(page.getByRole('heading', { level: 1, name: t('donations.title') })).toBeVisible();

  expect(warnings).toEqual([]);
});
