import type { BrowserContext, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, BANK, bookIt, CASH, expectHelp, GROUP_TEST, input, menu, openMenuEntry, signIn, slot, status, t } from './steps.ts';

// The test person of a browser context (vos-testcore PersonCookie): "kai"
// is Kai Kassierer with the rights of -partial-rights (finanzen.teilkasse)
// and the only holder of the role "abteilungskasse". As for Ida of
// spenden/mine the cookie needs SameSite=None and Secure: the module asks
// the core from its own host.
const PERSON_COOKIE = 'vos_testcore_person';

/** The host of the test core: the module host without its first label. */
function coreHost(info: TestInfo): string {
  return new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
}

async function signInAsKai(context: BrowserContext, info: TestInfo): Promise<void> {
  await context.clearCookies();
  await context.addCookies([{ name: PERSON_COOKIE, value: 'kai', domain: coreHost(info), path: '/', sameSite: 'None', secure: true }]);
}

// Anna creates a cash box of her own (S<slot>) and assigns it on
// /accounts to the role "Abteilungskasse"; then Kai signs in with
// finanzen.teilkasse only: the cash book offers the cash boxes of that
// role (the four projects share the role, so up to four S<n>), never K1
// or B1; the menu has no overview and no setup; a booking on his cash box
// goes through; /overview says why it is closed and leads back to the
// cash book.
test('Teilkasse', async ({ page, context, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const box = { code: `S${n}`, name: `Abteilungskasse ${n}` };
  await signIn(page, vos);

  await page.goto('/accounts');
  await expect(page.getByRole('heading', { level: 1, name: t('accounts.title') })).toBeVisible();
  if ((await page.getByText(box.code, { exact: true }).count()) === 0) {
    await page.getByRole('button', { name: t('accounts.create'), exact: true }).click();
    const dialog = page.getByRole('dialog', { name: t('accounts.form.createTitle') });
    await dialog.getByLabel(t('accounts.form.code'), { exact: true }).fill(box.code);
    await dialog.getByLabel(t('accounts.form.name'), { exact: true }).fill(box.name);
    await dialog.getByRole('radio', { name: t('accounts.kind.CASH'), exact: true }).check();
    await dialog.getByRole('radio', { name: t('accounts.cashMode.LEDGER'), exact: true }).check();
    await dialog.getByRole('button', { name: t('accounts.form.create'), exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(status(page, t('accounts.created', { code: box.code }))).toBeVisible();
  }
  await expectHelp(page.locator('main'), 'teilkassen', t('accounts.subCashHelp'), 'finanzen-einrichten');
  await page.getByRole('button', { name: t('accounts.subCashAssignLabel', { code: box.code }), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('subCashDialog.title', { code: box.code }) });
  await expect(dialog.getByText(t('subCashDialog.hint'), { exact: true })).toBeVisible();
  await expect(dialog.getByRole('listitem')).toHaveText([t('subCashDialog.step1'), t('subCashDialog.step2'), t('subCashDialog.step3')]);
  await expect(dialog.getByRole('link', { name: t('subCashDialog.rolesLink'), exact: true })).toHaveAttribute('href', /\/verwaltung\/rollen$/);
  await expectHelp(dialog, 'teilkassen', t('subCashDialog.help'), 'finanzen-einrichten');
  const role = dialog.getByRole('checkbox', { name: 'Abteilungskasse', exact: true });
  await expect(role).toBeVisible();
  await vos.check('Zuordnungsdialog offen');
  // On a phone the dialog fills the screen and scrolls: "Speichern" stays reachable.
  const save = dialog.getByRole('button', { name: t('action.save'), exact: true });
  await save.scrollIntoViewIfNeeded();
  await expect(save).toBeInViewport();
  await role.check();
  await vos.check('Rollen zuordnen');
  await save.click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('subCashDialog.saved', { code: box.code }))).toBeVisible();
  const row = page.locator('main li, main tr').filter({ has: page.getByRole('button', { name: t('accounts.subCashAssignLabel', { code: box.code }), exact: true }) });
  await expect(row.getByText(t('accounts.subCash', { roles: 'Abteilungskasse' }), { exact: true }).or(row.getByRole('cell', { name: 'Abteilungskasse', exact: true }))).toBeVisible();
  await vos.check('Konten mit Teilkasse');

  await signInAsKai(context, info);
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(page.getByText(t('subCash.ledgerNote'), { exact: true })).toBeVisible();
  await expectHelp(page.locator('header'), 'kassenbuch', t('help.link'), 'finanzen-teilkasse');
  await expect(page.getByRole('button', { name: accountLabel(box), exact: true })).toBeVisible();
  for (const other of [BANK, CASH]) await expect(page.getByRole('button', { name: accountLabel(other), exact: true })).toHaveCount(0);
  // The group menu without locked entries: the pages of the group, then "Buchen".
  await expect(menu(page).getByRole('link')).toHaveText([t('nav.ledger'), GROUP_TEST, t('nav.book')]);
  await vos.check('Kai: Kassenbuch der Teilkasse');

  await openMenuEntry(page, 'nav.book');
  await input(page, 'form.account').selectOption({ label: accountLabel(box) });
  await expect(input(page, 'form.account').locator('option', { hasText: accountLabel(BANK) })).toHaveCount(0);
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(`4${n},00`);
  await input(page, 'form.text').fill(`Teilkasse ${n}`);
  const [number] = await bookIt(page);
  expect(number).toMatch(new RegExp(`^${box.code}-\\d{4}-\\d{4}$`));
  await vos.check('Kai: gebucht');

  await page.goto('/overview');
  await expect(page.getByRole('heading', { level: 1, name: t('noAccess.title') })).toBeVisible();
  await expect(page.getByText(t('subCash.noAccess'), { exact: true })).toBeVisible();
  await expectHelp(page.locator('main'), 'was-fehlt', t('subCash.help'), 'finanzen-teilkasse');
  await vos.check('Kai: Kein Zugriff');
  // The reserves show figures of the whole club: closed too, without a call (F6-ii).
  await page.goto('/reserves');
  await expect(page.getByRole('heading', { level: 1, name: t('noAccess.title') })).toBeVisible();
  await expect(page.getByText(t('subCash.noAccess'), { exact: true })).toBeVisible();
  // The history of a reserve and the CSV of the reserves likewise (F6-iii): the page closed, the server answers 403.
  await page.goto('/reserves/00000000-0000-4000-8000-000000000000');
  await expect(page.getByRole('heading', { level: 1, name: t('noAccess.title') })).toBeVisible();
  await expect(page.getByText(t('subCash.noAccess'), { exact: true })).toBeVisible();
  const year = Number(day().slice(0, 4));
  expect((await pageFetch(page, 'GET', `/api/years/${year}/reserves.csv`)).status).toBe(403);
  expect((await pageFetch(page, 'GET', '/api/reserves/00000000-0000-4000-8000-000000000000')).status).toBe(403);
  await page.locator('main').getByRole('link', { name: t('nav.toLedger'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
});
