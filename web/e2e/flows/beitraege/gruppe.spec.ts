import { expect, test } from '../../src/check.ts';
import { env } from '../../src/env.ts';
import { bar, GROUP, GROUP_TEST, menu, openMenuEntry, signIn, t } from './steps.ts';

// The fees in the menu group "Finanzen" (sdk/nav.md): the core puts the
// anchor first (the fixture "finanzen" of the test core, two pages), then
// the modules by name, "Beiträge" (module.json, the own "/") before the
// fixture "gruppentest"; the own entries follow, from the fifth on under
// "Mehr". The own "/" gives way to the group page "Beiträge". The app grid
// shows the tile "Finanzen" in place of the fees.
const anchor = env.selftestURL.replace('//selftest-', '//finanzen-');
const groupTest = env.selftestURL.replace('//selftest-', '//gruppentest-');

test('Menügruppe', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  const warnings: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'warning' && msg.text().includes('menu group')) warnings.push(msg.text());
  });
  await signIn(page, vos);

  const nav = menu(page);
  await expect(page.getByRole('navigation', { name: GROUP, exact: true })).toHaveCount(1);
  await expect(nav).toHaveAccessibleName(GROUP);
  const links = nav.getByRole('link');
  const entries = ['Kassenbuch', 'Kassenbericht', t('nav.group'), GROUP_TEST];
  await expect(links).toHaveText(entries);
  const hrefs = await links.evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href));
  expect(hrefs).toEqual([`${anchor}/group/`, `${anchor}/group/bericht`, `${env.moduleURL}/`, `${groupTest}/group/`]);
  await expect(nav.getByRole('link', { name: t('nav.group'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(nav.locator('[aria-current]')).toHaveCount(1);
  await expect(nav.getByRole('link', { name: t('nav.charges'), exact: true })).toHaveCount(0);
  // The rail shows the name of the group, the bar keeps its room.
  await expect(nav.getByText(GROUP, { exact: true })).toHaveCount(phone ? 0 : 1);
  await vos.check('Menü mit Gruppe');

  // The own entries under "Mehr", without "Sollliste".
  await nav.getByRole('button', { name: bar('navMore') }).click();
  const more = page.getByRole('dialog', { name: bar('navMore') });
  const own = ['nav.collections', 'nav.mandates', 'nav.payers', 'nav.rates', 'nav.reductions', 'nav.setup'].map((k) => t(k));
  await expect(more.getByRole('link')).toHaveText(own);
  await vos.check('Mehr mit Gruppe');
  await page.keyboard.press('Escape');
  await expect(more).toBeHidden();

  // The app grid: one tile "Finanzen", marked, no tile of the fees or the fixture.
  await page.getByRole('button', { name: bar('apps') }).click();
  const grid = page.getByRole('dialog', { name: bar('apps') });
  await expect(grid).toBeVisible();
  const tile = grid.getByRole('link', { name: GROUP, exact: true });
  await expect(tile).toHaveCount(1);
  await expect(tile).toHaveAttribute('aria-current', 'page');
  await expect(grid.getByRole('link', { name: t('app.name'), exact: true })).toHaveCount(0);
  await expect(grid.getByRole('link', { name: GROUP_TEST, exact: true })).toHaveCount(0);
  await vos.check('Raster mit Gruppe');
  await page.keyboard.press('Escape');
  await expect(grid).toBeHidden();

  // A page below the fee list: "Beiträge" stays active.
  await page.goto('/report');
  await expect(nav).toHaveAccessibleName(GROUP);
  await expect(nav.getByRole('link', { name: t('nav.group'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(nav.locator('[aria-current]')).toHaveCount(1);

  // An own page under "Mehr": the group stays in front, no link of the bar is active.
  await openMenuEntry(page, 'nav.collections');
  await expect(links).toHaveText(entries);
  await expect(nav.locator('[aria-current]')).toHaveCount(0);
  await vos.check('Einzug mit Gruppe');

  // A group page on another host loads that page.
  await nav.getByRole('link', { name: GROUP_TEST, exact: true }).click();
  await expect(page).toHaveURL(`${groupTest}/group/`);
  await expect(page.getByRole('heading', { level: 1, name: GROUP_TEST })).toBeVisible();

  expect(warnings).toEqual([]);
});
