import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, atStep, BANK, bookIt, confirmRestore, createAccount, input, menu, nextStep, openMenuEntry, plain, status, t } from '../finanzen/steps.ts';
import { askToClose, ENTRIES, expectChecksMet, OPENING, STATEMENT, years } from './years.ts';

// Set-up of the pass "Vorjahr" (project finanzen-vorjahr-setup, which its
// flows depend on; docs/browserpruefung.md): once per run, in the empty
// database of the restarted module, only through the surface as a person
// would. The first fiscal year is the year before last (OpenYear takes any
// year from 2000 as the first), then last year and this one; K1 with an
// opening balance in the year before last, no cash box (no count on
// December 31st needed), the template SPORT, "Fertig"; the restore
// confirmed (it needs K1 in this year), one late entry in each past year,
// and the year before last closed. Afterwards last year is over, open and
// meets every point of its checklist.
test('Vorjahr aufbauen', async ({ page, vos }) => {
  test.setTimeout(240_000);
  // The only use of the clock: which years to open. The flows read them back from GET /api/years.
  const now = Number(day().slice(0, 4));
  const closed = now - 2;
  const open = now - 1;

  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(menu(page)).toBeVisible();
  expect(await years(page), 'the pass needs an empty database').toEqual([]);

  // The first year in the wizard, typed instead of the suggested one.
  await page.goto('/setup?step=1');
  await atStep(page, 1, 'fiscal_year', false);
  const first = page.getByLabel(t('settings.years.first'), { exact: true });
  await expect(first).toHaveValue(String(now));
  await first.fill(String(closed));
  await page.getByRole('button', { name: t('settings.years.openFirst'), exact: true }).click();
  const askFirst = page.getByRole('dialog', { name: t('settings.years.confirmTitle', { year: closed }) });
  await askFirst.getByRole('button', { name: t('settings.years.confirm', { year: closed }), exact: true }).click();
  await expect(page.getByText(t('setup.fiscal_year.done', { year: closed }), { exact: true })).toBeVisible();
  await vos.check(`Assistent, erstes Jahr ${closed}`);

  // The wizard offers no next year while one is open: the next ones under "Einrichten".
  await page.goto('/settings');
  for (const year of [open, now]) {
    await page.getByRole('button', { name: t('settings.years.openNext', { year }), exact: true }).click();
    const ask = page.getByRole('dialog', { name: t('settings.years.confirmTitle', { year }) });
    await ask.getByRole('button', { name: t('settings.years.confirm', { year }), exact: true }).click();
    await expect(ask).toBeHidden();
    await expect(status(page, t('settings.years.opened', { year }))).toBeVisible();
  }
  await expect.poll(async () => (await years(page)).map((y) => `${y.year} ${y.state}`).sort()).toEqual([closed, open, now].map((y) => `${y} OPEN`));
  await vos.check('Einrichten, drei Jahre offen');

  // K1 and its opening balance in the year before last.
  await page.goto(`/accounts?year=${closed}`);
  await createAccount(page, BANK);
  await page.getByRole('button', { name: t('accounts.openingLabel', { code: BANK.code, year: closed }), exact: true }).click();
  const opening = page.getByRole('dialog', { name: t('accounts.form.openingTitle', { code: BANK.code, year: closed }) });
  await opening.getByLabel(t('form.amount'), { exact: true }).fill(OPENING);
  await opening.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(opening).toBeHidden();
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain('1.000,00 €');

  // The template SPORT, the settings, "Fertig".
  await page.goto('/setup?step=3');
  await atStep(page, 3, 'categories', false);
  await page.getByRole('radio', { name: t('categories.template.name.SPORT'), exact: true }).check();
  await page.getByRole('button', { name: t('categories.template.submit'), exact: true }).click();
  await expect(page.getByText(t('categories.template.applied', { name: t('categories.template.name.SPORT') }), { exact: true })).toBeVisible();
  await page.goto('/setup?step=4');
  await atStep(page, 4, 'settings', false);
  await nextStep(page, 5, 'summary');
  await page.getByRole('button', { name: t('setup.finish'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();

  // The restore marker of scripts/browsercheck locks booking.
  await confirmRestore(page, vos);

  // One late entry in each past year.
  await openMenuEntry(page, 'nav.book');
  for (const [year, e] of [
    [closed, ENTRIES.closed],
    [open, ENTRIES.open],
  ] as const) {
    await input(page, 'form.day').fill(`${year}-${e.day}`);
    await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
    await input(page, 'form.category').selectOption({ label: 'Spenden' });
    await input(page, 'form.amount').fill(e.amount);
    await input(page, 'form.text').fill(e.text);
    const [number] = await bookIt(page);
    expect(number).toMatch(new RegExp(`^${BANK.code}-${year}-\\d{4}$`));
    if (year === closed) await page.getByRole('button', { name: t('book.next'), exact: true }).click();
  }

  // The year before last closed, from the list of years under "Einrichten".
  await page.goto('/settings');
  await page.getByRole('link', { name: t('settings.years.closingLabel', { year: closed }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/closing\\?year=${closed}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year: closed }) })).toBeVisible();
  await expectChecksMet(page);
  const dialog = await askToClose(page, closed, STATEMENT.closed);
  await vos.check(`Jahr ${closed} abschließen, Bestätigung`);
  await dialog.getByRole('button', { name: t('closing.close.confirm', { year: closed }), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('closing.close.done', { year: closed, next: open }))).toBeVisible();
  await expect(page.getByText(t('closing.stateClosed', { year: closed }), { exact: true })).toBeVisible();
  await expect.poll(async () => (await years(page)).map((y) => `${y.year} ${y.state}`).sort()).toEqual([`${closed} CLOSED`, `${open} OPEN`, `${now} OPEN`]);
});
