import type { BrowserContext, Page, TestInfo } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, BANK, bookIt, expectHelp, input, kind, menu, openMenuEntry, signIn, slot, status, t } from './steps.ts';

// The test person of a browser context (vos-testcore PersonCookie): "lea"
// is Lea Lindner with the rights of -mixed-rights (finanzen.lesen and
// finanzen.teilkasse, no finanzen.buchen), holder of the role
// "abteilungskasse" beside Kai. The cookie needs SameSite=None and Secure,
// as in teilkasse.spec.ts.
const PERSON_COOKIE = 'vos_testcore_person';

const escapeRegExp = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

function coreHost(info: TestInfo): string {
  return new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
}

async function signInAsLea(context: BrowserContext, info: TestInfo): Promise<void> {
  await context.clearCookies();
  await context.addCookies([{ name: PERSON_COOKIE, value: 'lea', domain: coreHost(info), path: '/', sameSite: 'None', secure: true }]);
}

/** Anna makes sure the cash box L<slot> exists and belongs to the role "Abteilungskasse". */
async function assignBox(page: Page, vos: Vos, box: { code: string; name: string }): Promise<void> {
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
  await page.getByRole('button', { name: t('accounts.subCashAssignLabel', { code: box.code }), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('subCashDialog.title', { code: box.code }) });
  await dialog.getByRole('checkbox', { name: 'Abteilungskasse', exact: true }).check();
  const save = dialog.getByRole('button', { name: t('action.save'), exact: true });
  await save.scrollIntoViewIfNeeded();
  await save.click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('subCashDialog.saved', { code: box.code }))).toBeVisible();
}

// Lea reads the whole cash book: K1 with its entries but without
// "Buchen", with the note that she does not keep it; on her cash box
// L<slot> (not S<slot>: the flow teilkasse creates that one at the same
// time, and two creations of one code clash) she books an income, and the target of a transfer never offers
// K1; the overview stays open to her. Without an account in the address
// the cash book opens one of her cash boxes (up to four L<n>: the
// projects share the role), each chip of hers marked "deine".
// Transfers (F3c-iv): Anna also gives her U<slot> and books K1 → L<slot>;
// Lea books L<slot> → U<slot>. On L<slot> the transfer with U<slot> has
// "Stornieren", the one from K1 a note with "Warum?" instead (scrolled
// into view, so the screenshot at 360 px shows its card).
test('Teilkasse mit Kassenbuch ansehen', async ({ page, context, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const box = { code: `L${n}`, name: `Lesekasse ${n}` };
  const other = { code: `U${n}`, name: `Umbuchkasse ${n}` };
  await assignBox(page, vos, box);
  await assignBox(page, vos, other);
  const fromBank = `Von der Bank ${n}`;
  const toOther = `An die Umbuchkasse ${n}`;
  await page.goto('/book');
  await kind(page, 'TRANSFER');
  await input(page, 'form.fromAccount').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.toAccount').selectOption({ label: accountLabel(box) });
  await input(page, 'form.amount').fill(`2${n},00`);
  await input(page, 'form.text').fill(fromBank);
  const bankNumbers = await bookIt(page);
  expect(bankNumbers).toHaveLength(2);
  const fromBankNo = bankNumbers.find((no) => no.startsWith(`${box.code}-`))!;
  expect(fromBankNo).toBeDefined();

  await signInAsLea(context, info);
  await page.goto(`/login`);
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(page.getByText(t('subCash.mixedNote'), { exact: true })).toBeVisible();
  await expectHelp(page.locator('header'), 'mit-lesen', t('help.link'), 'finanzen-teilkasse');
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toBeVisible();
  const ownChip = page.getByRole('button', { name: new RegExp(`^${escapeRegExp(accountLabel(box))}\\s*,\\s*${t('subCash.ownMark')}$`) });
  await expect(ownChip).toContainText(t('subCash.ownMark'));
  await expect(page.locator('[aria-pressed="true"]')).toContainText(t('subCash.ownMark'));
  await expect(page.getByText(t('subCash.readOnly'), { exact: true })).toHaveCount(0);
  await expect(page.locator('main').getByRole('link', { name: t('ledger.book'), exact: true })).toBeVisible();

  await page.getByRole('button', { name: accountLabel(BANK), exact: true }).click();
  await expect(page.getByRole('button', { name: accountLabel(BANK), exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('button', { name: accountLabel(BANK), exact: true })).not.toContainText(t('subCash.ownMark'));
  await expect(page.getByText(t('subCash.readOnly'), { exact: true })).toBeVisible();
  await expectHelp(page.locator('main'), 'mit-lesen', t('subCash.readOnlyHelp'), 'finanzen-teilkasse');
  await expect(page.locator('main').getByRole('link', { name: t('ledger.book'), exact: true })).toHaveCount(0);
  await expect(page.locator('main').getByRole('button', { name: /stornieren$/ })).toHaveCount(0);
  await vos.check('Lea: K1 nur lesen');

  await ownChip.click();
  await expect(page.getByText(t('subCash.readOnly'), { exact: true })).toHaveCount(0);
  await page.locator('main').getByRole('link', { name: t('ledger.book'), exact: true }).click();
  await expect(input(page, 'form.account')).toHaveValue(/.+/);
  await expect(input(page, 'form.account').locator('option', { hasText: accountLabel(BANK) })).toHaveCount(0);
  await kind(page, 'TRANSFER');
  await expect(input(page, 'form.toAccount').locator('option', { hasText: accountLabel(BANK) })).toHaveCount(0);
  await kind(page, 'IN');
  await input(page, 'form.account').selectOption({ label: accountLabel(box) });
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(`5${n},00`);
  await input(page, 'form.text').fill(`Teilkasse lesend ${n}`);
  await vos.check('Lea: Buchen auf der eigenen Kasse');
  const [number] = await bookIt(page);
  expect(number).toMatch(new RegExp(`^${box.code}-\\d{4}-\\d{4}$`));
  await vos.check('Lea: gebucht');

  await page.getByRole('button', { name: t('book.next'), exact: true }).click();
  await kind(page, 'TRANSFER');
  await input(page, 'form.fromAccount').selectOption({ label: accountLabel(box) });
  await input(page, 'form.toAccount').selectOption({ label: accountLabel(other) });
  await input(page, 'form.amount').fill('1,00');
  await input(page, 'form.text').fill(toOther);
  expect(await bookIt(page)).toHaveLength(2);

  await openMenuEntry(page, 'nav.ledger');
  await ownChip.click();
  await expect(ownChip).toHaveAttribute('aria-pressed', 'true');
  const entry = (text: string) => page.locator('main').locator('tr, li').filter({ hasText: text }).last();
  await expect(entry(toOther).getByRole('button', { name: /stornieren$/ })).toBeVisible();
  await expect(entry(toOther).getByText(t('ledger.reversePairForeign'), { exact: true })).toHaveCount(0);
  await expect(entry(fromBank).getByRole('button', { name: /stornieren$/ })).toHaveCount(0);
  await expect(entry(fromBank).getByText(t('ledger.reversePairForeign'), { exact: true })).toBeVisible();
  await expectHelp(entry(fromBank), 'umbuchung', t('ledger.reversePairWhyLabel', { number: fromBankNo }), 'finanzen-teilkasse');
  await entry(fromBank).scrollIntoViewIfNeeded();
  await vos.check('Lea: Umbuchungen auf der eigenen Kasse');

  await openMenuEntry(page, 'nav.overview');
  await expect(page.getByRole('heading', { level: 1, name: t('overview.title') })).toBeVisible();
  await expect(page.getByText(t('noAccess.title'), { exact: true })).toHaveCount(0);
  await vos.check('Lea: Übersicht');

  // The reserves of the year (F6-ii): she reads them and may print, but changes nothing (finanzen.abschliessen).
  const year = Number(day().slice(0, 4));
  await page.getByRole('link', { name: t('overview.reserves', { year }), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('reserves.titleYear', { year }) })).toBeVisible();
  await expect(page.getByText(t('reserves.fixed'), { exact: true })).toBeVisible();
  await expect(page.locator('main').getByRole('button', { name: t('reserves.print'), exact: true })).toBeVisible();
  await expect(page.locator('main').getByRole('button', { name: t('reserves.create.button'), exact: true })).toHaveCount(0);
  await expect(page.locator('main').getByRole('button', { name: /^(Zuführung|Auflösung|Gegeneintrag|Rücklage .* löschen)/ })).toHaveCount(0);
  await vos.check('Lea: Rücklagen lesend');

  // The history of a reserve (F6-iii): open to her with finanzen.lesen, without a button to change it.
  await page.goto('/reserves/00000000-0000-4000-8000-000000000000');
  await expect(page.getByText(t('reserve.notFound'), { exact: true })).toBeVisible();
  await page.goto(`/reserves?year=${year}`);
  await expect(page.locator('[data-reserves-total]')).toBeVisible();
  const names = page.locator('[data-reserve] h3 a');
  if ((await names.count()) > 0) {
    await names.first().click();
    await expect(page.getByRole('heading', { level: 1, name: t('reserve.title') })).toBeVisible();
    await expect(page.locator('main').getByRole('button', { name: /^(Zuführung|Auflösung|Gegeneintrag|Rücklage .* löschen)/ })).toHaveCount(0);
    await expect(page.locator('main').getByRole('button', { name: t('reserves.print'), exact: true })).toBeVisible();
  }
});
