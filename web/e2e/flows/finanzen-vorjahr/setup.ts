import type { Page } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, atStep, BANK, bookIt, CASH, confirmRestore, createAccount, input, menu, nextStep, openMenuEntry, plain, status, t } from '../finanzen/steps.ts';
import { accountId, askToClose, CASH_BOX, carryCorrections, check, CHECKS, closeButton, ENTRIES, expectCarryCard, expectChecksMet, INA, OLE, OPENING, SHOWN, signInAs, show, STATEMENT, textOf, years } from './years.ts';

// Set-up of the pass "Vorjahr" (project finanzen-vorjahr-setup, which its
// flows depend on; docs/browserpruefung.md): once per run, in the empty
// database of the restarted module, only through the surface as a person
// would. The first fiscal year is the third year back (OpenYear takes any
// year from 2000 as the first), then the year before last, last year and
// this one; K1 with an opening balance in the first year, the template
// SPORT, "Fertig"; the restore confirmed (it needs K1 in this year), one
// late entry in each past year, the first year closed. Then the cash box
// B1 from the year before last on, its opening of last year typed above
// the carry and counted, which the closing of the year before last
// corrects (CASH_BOX in years.ts). Last the first year audited by Ina and
// Ole (two signatures). Afterwards last year is over, open and meets
// every point of its checklist; the year before last is the youngest
// closed one and has no audit.
test('Vorjahr aufbauen', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  // The only use of the clock: which years to open. The flows read them back from GET /api/years.
  const now = Number(day().slice(0, 4));
  const audited = now - 3;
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
  await first.fill(String(audited));
  await page.getByRole('button', { name: t('settings.years.openFirst'), exact: true }).click();
  const askFirst = page.getByRole('dialog', { name: t('settings.years.confirmTitle', { year: audited }) });
  await askFirst.getByRole('button', { name: t('settings.years.confirm', { year: audited }), exact: true }).click();
  await expect(page.getByText(t('setup.fiscal_year.done', { year: audited }), { exact: true })).toBeVisible();
  await vos.check(`Assistent, erstes Jahr ${audited}`);

  // The wizard offers no next year while one is open: the next ones under "Einrichten".
  await page.goto('/settings');
  for (const year of [closed, open, now]) {
    await page.getByRole('button', { name: t('settings.years.openNext', { year }), exact: true }).click();
    const ask = page.getByRole('dialog', { name: t('settings.years.confirmTitle', { year }) });
    await ask.getByRole('button', { name: t('settings.years.confirm', { year }), exact: true }).click();
    await expect(ask).toBeHidden();
    await expect(status(page, t('settings.years.opened', { year }))).toBeVisible();
  }
  await expect.poll(async () => (await years(page)).map((y) => `${y.year} ${y.state}`).sort()).toEqual([audited, closed, open, now].map((y) => `${y} OPEN`));
  await vos.check('Einrichten, vier Jahre offen');

  // K1 and its opening balance in the first year; the closing carries it on.
  await page.goto(`/accounts?year=${audited}`);
  await createAccount(page, BANK);
  await setOpening(page, BANK, audited, OPENING);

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
    [audited, ENTRIES.audited],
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
    if (year !== open) await page.getByRole('button', { name: t('book.next'), exact: true }).click();
  }

  // The first year closed, from the list of years under "Einrichten".
  await openClosing(page, audited);
  await expectChecksMet(page);
  await closeYear(page, vos, audited, STATEMENT.audited);

  // B1 from the year before last on: 50,00 € counted on December 31st;
  // last year opened by hand with 80,00 € and counted on January 2nd.
  await page.goto(`/accounts?year=${closed}`);
  await createAccount(page, CASH);
  await setOpening(page, CASH, closed, CASH_BOX.opening.closed);
  const box = await accountId(page, CASH.code);
  await count(page, vos, box, `${closed}-12-31`, CASH_BOX.pieces.closed);
  await page.goto(`/accounts?year=${open}`);
  await setOpening(page, CASH, open, CASH_BOX.opening.open);
  await count(page, vos, box, `${open}-01-02`, CASH_BOX.pieces.open);

  // The year before last: carry_possible red for B1, the correction noted and closed with it.
  await openClosing(page, closed);
  await expect(page.locator('[data-check]')).toHaveCount(CHECKS.length);
  for (const key of CHECKS.filter((k) => k !== 'carry_possible')) {
    await expect(check(page, key).getByText(t('closing.checks.ok'), { exact: true })).toBeVisible();
  }
  const carryCheck = check(page, 'carry_possible');
  await expect(carryCheck.getByText(t('closing.checks.failed'), { exact: true })).toBeVisible();
  await expect(carryCheck.getByText(t('closing.check.carry_possible.hintCorrectable', { year: closed, next: open }), { exact: true })).toBeVisible();
  const card = page.locator(`[data-carry="${box}"]`);
  await expectCarryCard(card, closed, SHOWN.carryClosed);
  await expect(card.getByText(t('closing.carry.open'), { exact: true })).toBeVisible();
  await show(card);
  await vos.check(`Übertragskorrektur ${closed}, Karte B1`);
  await card.getByRole('button', { name: t('closing.carry.note'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('closing.carry.dialogTitle', { account: accountLabel(CASH) }) });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel(t('area.chip'), { exact: true })).toHaveValue('IDEELL');
  await dialog.getByLabel(t('closing.carry.reason'), { exact: true }).fill(CASH_BOX.reason);
  await dialog.getByRole('checkbox', { name: t('closing.carry.confirm', { amount: SHOWN.carryClosed.diff, next: open }) }).check();
  await vos.check(`Übertragskorrektur ${closed} vormerken`);
  await dialog.getByRole('button', { name: t('closing.carry.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(card.getByText(t('closing.carry.noted', { area: t('area.name.IDEELL') }), { exact: true })).toBeVisible();
  await expect(card.getByText(t('closing.carry.notedReason', { reason: CASH_BOX.reason }), { exact: true })).toBeVisible();
  const ask = await askToClose(page, closed, STATEMENT.closed);
  await expect.poll(() => textOf(ask)).toContain(plain(t('closing.close.carryIn', { account: accountLabel(CASH), amount: SHOWN.carryClosed.diff, next: open })));
  await vos.check(`Jahr ${closed} abschließen mit Übertragskorrektur, Bestätigung`);
  await ask.getByRole('button', { name: t('closing.close.confirm', { year: closed }), exact: true }).click();
  await expect(ask).toBeHidden();
  await expect(status(page, t('closing.close.doneCarry', { year: closed, next: open }))).toBeVisible();
  await expect(page.getByText(t('closing.stateClosed', { year: closed }), { exact: true })).toBeVisible();
  const soon = status(page, t('closing.carry.countTitle'));
  await expect(soon).toContainText(t('closing.carry.countText', { next: open }));
  await expect(soon.getByRole('link', { name: t('closing.carry.countLink', { account: accountLabel(CASH) }), exact: true })).toHaveAttribute('href', `/count?account=${encodeURIComponent(box)}`);
  await vos.check(`Jahr ${closed} abgeschlossen, Kasse bald zählen`);
  await expect
    .poll(async () => (await years(page)).map((y) => `${y.year} ${y.state}`).sort())
    .toEqual([`${audited} CLOSED`, `${closed} CLOSED`, `${open} OPEN`, `${now} OPEN`]);
  const corrections = await carryCorrections(page, open);
  expect(corrections, `carry corrections on January 1st ${open}`).toEqual([expect.objectContaining({ account_id: box, amount_cents: 3000 })]);

  // Last year stays ready to close: B1 counted on December 31st; this
  // year opened by hand above it, no conflict while B1 is neither counted
  // in it nor below zero.
  await count(page, vos, box, `${open}-12-31`, CASH_BOX.pieces.open);
  await page.goto(`/accounts?year=${now}`);
  await setOpening(page, CASH, now, CASH_BOX.opening.now);
  await openClosing(page, open);
  await expectChecksMet(page);
  await expect(closeButton(page, open)).toBeDisabled();

  // The audit of the first year: Ina lays the draft down and signs, Ole signs last; the note stands.
  const values = { year: audited };
  await signInAs(page, info, INA);
  await page.goto(`/audit?year=${audited}`);
  await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', values) })).toBeVisible();
  await page.getByRole('radio', { name: t('audit.resultChoice.CLEAN'), exact: true }).check();
  await page.getByRole('radio', { name: t('audit.dischargeChoice.YES'), exact: true }).check();
  await expect(page.getByLabel(t('audit.form.auditors'), { exact: true })).toHaveValue('2');
  await page.getByRole('button', { name: t('audit.create.button'), exact: true }).click();
  const create = page.getByRole('dialog', { name: t('audit.create.confirmTitle', values) });
  await create.getByRole('button', { name: t('audit.create.confirm'), exact: true }).click();
  await expect(create).toBeHidden();
  await expect(page.getByRole('heading', { level: 2, name: t('audit.draft.title', values) })).toBeVisible();
  for (const who of [INA, OLE]) {
    if (who === OLE) {
      await signInAs(page, info, OLE);
      await page.goto(`/audit?year=${audited}`);
    }
    await page.getByRole('button', { name: t('audit.sign.button'), exact: true }).click();
    const sign = page.getByRole('dialog', { name: t('audit.sign.title', values) });
    await expect(sign).toBeVisible();
    if (who === OLE) {
      await expect(sign.getByText(t('audit.sign.last', values), { exact: true })).toBeVisible();
      await expect(sign.getByText(t('audit.sign.rights', { rights: t('audit.right.bestaetigen') }), { exact: true })).toBeVisible();
      await sign.getByLabel(t('audit.sign.name'), { exact: true }).fill(who.name);
      await vos.check(`Prüfentwurf ${audited}, letzte Unterschrift`);
    } else {
      await sign.getByLabel(t('audit.sign.name'), { exact: true }).fill(who.name);
    }
    await sign.getByRole('button', { name: t('audit.sign.confirm'), exact: true }).click();
    await expect(sign).toBeHidden();
  }
  await expect(status(page, t('audit.sign.doneLast', values))).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('audit.note.title', values) })).toBeVisible();
  await vos.check(`Prüfvermerk ${audited} eingetragen`);
});

/** The opening balance of account in year, typed in its dialog on /accounts?year=<year> (the page open). */
async function setOpening(page: Page, account: typeof BANK | typeof CASH, year: number, amount: string): Promise<void> {
  await page.getByRole('button', { name: t('accounts.openingLabel', { code: account.code, year }), exact: true }).click();
  const opening = page.getByRole('dialog', { name: t('accounts.form.openingTitle', { code: account.code, year }) });
  await opening.getByLabel(t('form.amount'), { exact: true }).fill(amount);
  await opening.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(opening).toBeHidden();
  await expect.poll(() => textOf(page.locator('main'))).toContain(`${amount} €`);
}

/**
 * Counts the cash box id on day (a past day of an open year, through the
 * field of /count) with pieces, as much as the cash book says: saved
 * without an entry.
 */
async function count(page: Page, vos: Vos, id: string, day: string, pieces: Record<number, number>): Promise<void> {
  await page.goto(`/count?account=${encodeURIComponent(id)}`);
  await expect(page.getByRole('heading', { level: 1, name: t('count.title') })).toBeVisible();
  await page.getByLabel(t('count.day'), { exact: true }).fill(day);
  for (const [cents, n] of Object.entries(pieces)) await page.locator(`#count-${cents}`).fill(String(n));
  const result = page.getByRole('region', { name: t('count.result') });
  await expect.poll(() => textOf(result)).toContain(`${t('count.diff')}${t('count.even', { amount: '0,00 €' })}`);
  await vos.check(`Kasse B1 zählen am ${day}`);
  await page.getByRole('button', { name: t('count.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('count.doneTitle') })).toBeVisible();
  await expect(page.getByText(t('count.noEntry'), { exact: true })).toBeVisible();
}

/** The closing of year, from the list of years under "Einrichten". */
async function openClosing(page: Page, year: number): Promise<void> {
  await page.goto('/settings');
  await page.getByRole('link', { name: t('settings.years.closingLabel', { year }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/closing\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year }) })).toBeVisible();
}

/** Closes year on its /closing with the bank statement of K1 (no carry correction). */
async function closeYear(page: Page, vos: Vos, year: number, statement: string): Promise<void> {
  const dialog = await askToClose(page, year, statement);
  await vos.check(`Jahr ${year} abschließen, Bestätigung`);
  await dialog.getByRole('button', { name: t('closing.close.confirm', { year }), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('closing.close.done', { year, next: year + 1 }))).toBeVisible();
  await expect(page.getByText(t('closing.stateClosed', { year }), { exact: true })).toBeVisible();
}
