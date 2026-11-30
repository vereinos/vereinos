import { expect, test } from '../../src/check.ts';
import { env } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// The menu group "Finanzen" (sdk/topbar.md, sdk/nav.md) on the test page of
// the test core (core/cmd/vos-testcore/group.go): the modules "finanzen"
// (anchor, two pages) and "gruppentest" (one page) of sdk/testdata/group.
// The page runs on the host of "gruppentest"; its own link "Gruppentest" has the
// address of the group page "Gruppentest" and gives way to it. With the real
// "finanzen" under test (--module finanzen), its manifest takes the place of
// the fixture: one anchor page "Kassenbuch" at "/" of the module.
const t = texts('topbar');
const host = env.selftestURL.replace('//selftest-', '//gruppentest-');
const realAnchor = env.module === 'finanzen';
const anchor = realAnchor ? env.moduleURL : env.selftestURL.replace('//selftest-', '//finanzen-');
const anchorPages = realAnchor ? { Kassenbuch: `${anchor}/` } : { Kassenbuch: `${anchor}/group/`, Kassenbericht: `${anchor}/group/bericht` };
// A module under test that is in the group itself adds its pages; after the
// anchor the core sorts the modules by their name in lower case, so
// "Beiträge" comes before "Gruppentest" and "Spenden" after it.
const memberPages: Record<string, { name: string; pages: Record<string, string> }> = {
  beitraege: { name: 'Beiträge', pages: { Beiträge: `${env.moduleURL}/` } },
  spenden: { name: 'Spenden', pages: { Spenden: `${env.moduleURL}/` } },
};
const groupTest = { name: 'Gruppentest', pages: { Gruppentest: `${host}/group/` } };
const own = memberPages[env.module];
const members = (own ? [own, groupTest] : [groupTest]).sort((a, b) => (a.name.toLowerCase() < b.name.toLowerCase() ? -1 : 1));
const groupPages: Record<string, string> = Object.assign({ ...anchorPages }, ...members.map((m) => m.pages));
const labels = [...Object.keys(groupPages), 'Notizen'];

test('Menügruppe', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  await page.goto(`${host}/group/`);
  // The menu of a group is named after it; the rail shows the name, the
  // bar keeps its room for the entries.
  const nav = page.getByRole('navigation', { name: 'Finanzen', exact: true });
  await expect(nav).toBeVisible();
  await expect(nav.getByText('Finanzen', { exact: true })).toHaveCount(phone ? 0 : 1);
  const links = nav.getByRole('link');
  // The pages of the group first, the anchor first, then the own links.
  await expect(links).toHaveText(labels);
  const hrefs = await links.evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href));
  expect(hrefs).toEqual([...Object.values(groupPages), `${host}/group/notizen`]);
  await expect(nav.getByRole('link', { name: 'Gruppentest' })).toHaveAttribute('aria-current', 'page');
  await expect(nav.locator('[aria-current]')).toHaveCount(1);
  // At most five entries: no "More" (only from six on).
  await expect(nav.getByRole('button', { name: t('navMore') })).toHaveCount(0);

  const viewport = page.viewportSize()!;
  const box = (await nav.boundingBox())!;
  if (phone) {
    expect(Math.round(box.y + box.height)).toBe(viewport.height);
    expect(Math.round(box.width)).toBe(viewport.width);
  } else {
    expect(Math.round(box.x)).toBe(0);
    expect(Math.round(box.width)).toBe(80);
  }
  await vos.check('Menü mit Gruppe');

  // The app grid: one tile "Finanzen", marked, no tiles of its modules.
  const grid = page.getByRole('dialog', { name: t('apps') });
  await page.getByRole('button', { name: t('apps') }).click();
  await expect(grid).toBeVisible();
  const tile = grid.getByRole('link', { name: 'Finanzen', exact: true });
  await expect(tile).toHaveCount(1);
  await expect(tile).toHaveAttribute('aria-current', 'page');
  await expect(tile).toHaveAttribute('href', anchorPages.Kassenbuch);
  await expect(grid.getByRole('link', { name: 'Gruppentest', exact: true })).toHaveCount(0);
  await expect(grid.locator(`a[href="${host}/"]`)).toHaveCount(0);
  await vos.check('Raster mit Gruppe');
  await page.keyboard.press('Escape');
  await expect(grid).toBeHidden();

  // An own link loads as before; the group stays in front.
  await nav.getByRole('link', { name: 'Notizen' }).click();
  await expect(page).toHaveURL(`${host}/group/notizen`);
  await expect(page.getByRole('heading', { level: 1, name: 'Notizen' })).toBeVisible();
  await expect(links).toHaveText(labels);
  await expect(nav.getByRole('link', { name: 'Notizen' })).toHaveAttribute('aria-current', 'page');
  await expect(nav.getByRole('link', { name: 'Gruppentest' })).not.toHaveAttribute('aria-current', 'page');
  await vos.check('Eigene Seite');

  // A page of the group on another host: no own link marks it, the menu
  // finds it by its address. The real "finanzen" has no such page; its
  // menu is the flow finanzen/gruppe.
  if (realAnchor) return;
  await nav.getByRole('link', { name: 'Kassenbericht' }).click();
  await expect(page).toHaveURL(`${anchor}/group/bericht`);
  await expect(page.getByRole('heading', { level: 1, name: 'Kassenbericht' })).toBeVisible();
  await expect(links).toHaveText(labels);
  await expect(nav.getByRole('link', { name: 'Kassenbericht' })).toHaveAttribute('aria-current', 'page');
  await expect(nav.locator('[aria-current]')).toHaveCount(1);
  await vos.check('Gruppenseite ohne eigenen Link');
});
