import { expect, test } from '../../src/check.ts';
import { env } from '../../src/env.ts';
import { bar, GROUP, GROUP_TEST, menu, openMenuEntry, signIn, t } from './steps.ts';

// The treasury in the menu group "Finanzen" (sdk/nav.md): its one group
// page "Kassenbuch" (module.json) first, then the page of the fixture
// "gruppentest" the test core serves with every module, then the own
// entries; the own "/" gives way to the group page. With six destinations
// the inbox and the setup go under "Mehr" (sdk/nav.md). Two modules in the
// group: the app grid shows the tile "Finanzen" in place of the treasury.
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
  const entries = [t('nav.ledger'), GROUP_TEST, t('nav.book'), t('nav.overview')];
  await expect(links).toHaveText(entries);
  const hrefs = await links.evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href));
  expect(hrefs).toEqual([`${env.moduleURL}/`, `${groupTest}/group/`, `${env.moduleURL}/book`, `${env.moduleURL}/overview`]);
  await expect(nav.getByRole('link', { name: t('nav.ledger'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(nav.locator('[aria-current]')).toHaveCount(1);
  const more = nav.getByRole('button', { name: bar('navMore') });
  await expect(more).toHaveCount(1);
  await more.click();
  const panel = page.getByRole('dialog', { name: bar('navMore') });
  await expect(panel.getByRole('link')).toHaveText([t('nav.inbox'), t('nav.setup')]);
  await page.keyboard.press('Escape');
  await expect(panel).toBeHidden();
  // The rail shows the name of the group, the bar keeps its room.
  await expect(nav.getByText(GROUP, { exact: true })).toHaveCount(phone ? 0 : 1);
  await vos.check('Menü mit Gruppe');

  // The app grid: one tile "Finanzen", marked, no tile of the treasury or the fixture.
  await page.getByRole('button', { name: bar('apps') }).click();
  const grid = page.getByRole('dialog', { name: bar('apps') });
  await expect(grid).toBeVisible();
  const tile = grid.getByRole('link', { name: GROUP, exact: true });
  await expect(tile).toHaveCount(1);
  await expect(tile).toHaveAttribute('aria-current', 'page');
  await expect(tile).toHaveAttribute('href', `${env.moduleURL}/`);
  await expect(grid.getByRole('link', { name: t('app.name'), exact: true })).toHaveCount(0);
  await expect(grid.getByRole('link', { name: GROUP_TEST, exact: true })).toHaveCount(0);
  await vos.check('Raster mit Gruppe');
  await page.keyboard.press('Escape');
  await expect(grid).toBeHidden();

  // An own page: the group stays in front, the own entry is active.
  await openMenuEntry(page, 'nav.book');
  await expect(links).toHaveText(entries);
  await expect(nav.locator('[aria-current]')).toHaveCount(1);
  await vos.check('Buchen mit Gruppe');

  expect(warnings).toEqual([]);
});
