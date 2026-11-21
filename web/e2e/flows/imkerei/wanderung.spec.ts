import { expect, test } from '../../src/check.ts';
import { createApiary, createHive, expectMenuActive, names, openMenuEntry, signIn, t } from './steps.ts';

// W5: a hive moves from one apiary to another with the dialog "Umsetzen",
// the history shows the move and undoes it at once; two hives move together
// from the page of the apiary; the year report from the menu with print
// view and CSV of the server, a card per hive on a phone.
test('Wanderung und Jahresbilanz', async ({ page, vos }, info) => {
  const n = names(info, 'Wanderung');
  const target = `${n.apiary} Heide`;
  const second = `${n.hive} B`;
  await signIn(page, vos);
  await createApiary(page, vos, target);
  await page.getByRole('link', { name: t('nav.apiaries'), exact: true }).first().click();
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  await page.getByRole('button', { name: t('move.button'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('move.titleOne', { name: n.hive }) });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('action.cancel'), exact: true })).toBeVisible();
  await dialog.getByLabel(t('move.to'), { exact: true }).selectOption({ label: target });
  await dialog.getByLabel(t('move.notes'), { exact: true }).fill('Raps');
  await vos.check('Umsetzen');
  await dialog.getByRole('button', { name: t('move.submit'), exact: true }).click();
  await expect(dialog).toBeHidden();

  const route = t('move.route', { from: n.apiary, to: target });
  const history = page.getByRole('region', { name: t('actionList.hiveTitle') });
  await expect(history.getByText(route, { exact: true })).toBeVisible();
  await expect(history.getByText(t('move.action'), { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: target, exact: true })).toBeVisible();
  await vos.check('Volk mit Umzug');

  await history.getByRole('button', { name: t('move.undo.named', { route }), exact: true }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(history.getByRole('status')).toHaveText(t('move.undo.done', { hive: n.hive, apiary: n.apiary }));
  await expect(history.getByText(route, { exact: true })).toHaveCount(0);
  await vos.check('Umzug rückgängig gemacht');

  // The hint in the form of the hive leads to the dialog.
  await page.getByRole('link', { name: t('action.edit'), exact: true }).first().click();
  await page.getByRole('link', { name: t('move.formLink'), exact: true }).click();
  const fromForm = page.getByRole('dialog', { name: t('move.titleOne', { name: n.hive }) });
  await expect(fromForm).toBeVisible();
  await fromForm.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(fromForm).toBeHidden();

  await page.getByRole('link', { name: n.apiary, exact: true }).click();
  await createHive(page, vos, second);
  await page.getByRole('link', { name: n.apiary, exact: true }).click();
  await page.getByRole('button', { name: t('move.buttonMany'), exact: true }).click();
  const many = page.getByRole('dialog', { name: t('move.titleMany') });
  await many.getByLabel(n.hive, { exact: true }).check();
  await many.getByLabel(second, { exact: true }).check();
  await many.getByLabel(t('move.to'), { exact: true }).selectOption({ label: target });
  await vos.check('Völker umsetzen');
  await many.getByRole('button', { name: t('move.submit'), exact: true }).click();
  await expect(many).toBeHidden();
  await expect(page.getByText(t('hive.empty'), { exact: true })).toBeVisible();

  await openMenuEntry(page, 'nav.yearReport');
  await expect(page.getByRole('heading', { level: 1, name: t('yearReport.title') })).toBeVisible();
  await expectMenuActive(page, 'nav.yearReport');
  await expect(page.getByRole('heading', { level: 2, name: t('yearReport.total'), exact: true })).toBeVisible();
  // Below md a card per hive, from md the table.
  if (page.viewportSize()!.width < 768) {
    await expect(page.getByRole('heading', { level: 3, name: second, exact: true })).toBeVisible();
    await expect(page.getByRole('row', { name: new RegExp(`^${second} ${target}`) })).toBeHidden();
  } else {
    await expect(page.getByRole('row', { name: new RegExp(`^${second} ${target}`) })).toBeVisible();
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await vos.check('Jahresbilanz');

  const year = new Date().getFullYear();
  await page.getByLabel(t('yearReport.basis'), { exact: true }).selectOption('beeyear');
  const print = page.getByRole('link', { name: t('yearReport.print'), exact: true });
  const csv = page.getByRole('link', { name: t('yearReport.csv'), exact: true });
  await expect(print).toHaveAttribute('href', `/api/reports/year/print?basis=beeyear&year=${year}`);
  await expect(csv).toHaveAttribute('download', '');
  await vos.check('Jahresbilanz Bienenjahr');
  const file = await page.evaluate(async (path) => {
    const r = await fetch(path, { credentials: 'same-origin' });
    return { status: r.status, type: r.headers.get('Content-Type') ?? '' };
  }, `/api/reports/year/csv?basis=beeyear&year=${year}`);
  expect(file.status).toBe(200);
  expect(file.type).toContain('text/csv');

  const [tab] = await Promise.all([page.waitForEvent('popup'), print.click()]);
  await tab.waitForLoadState();
  expect(new URL(tab.url()).pathname).toBe('/api/reports/year/print');
  await expect(tab.locator('#root')).toHaveCount(0);
  await expect(tab.getByRole('heading', { level: 1 })).toContainText(String(year));
  // The print preview: the hint for the screen goes, the tables stay.
  await tab.emulateMedia({ media: 'print', colorScheme: 'light' });
  await expect(tab.getByRole('note')).toBeHidden();
  await expect(tab.getByRole('table').first()).toBeVisible();
  await tab.close();
});
