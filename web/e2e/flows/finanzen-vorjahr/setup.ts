import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, atStep, BANK, bookIt, confirmRestore, createAccount, input, menu, nextStep, openMenuEntry, plain, status, t } from '../finanzen/steps.ts';
import { askToClose, ENTRIES, expectChecksMet, INA, OLE, OPENING, signInAs, STATEMENT, years } from './years.ts';

// Set-up of the pass "Vorjahr" (project finanzen-vorjahr-setup, which its
// flows depend on; docs/browserpruefung.md): once per run, in the empty
// database of the restarted module, only through the surface as a person
// would. The first fiscal year is the third year back (OpenYear takes any
// year from 2000 as the first), then the year before last, last year and
// this one; K1 with an opening balance in the first year, no cash box (no
// count on December 31st needed), the template SPORT, "Fertig"; the
// restore confirmed (it needs K1 in this year), one late entry in each
// past year, the first year and the year before last closed, and the first
// year audited by Ina and Ole (two signatures). Afterwards last year is
// over, open and meets every point of its checklist; the year before last
// is the youngest closed one and has no audit.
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
  await page.getByRole('button', { name: t('accounts.openingLabel', { code: BANK.code, year: audited }), exact: true }).click();
  const opening = page.getByRole('dialog', { name: t('accounts.form.openingTitle', { code: BANK.code, year: audited }) });
  await opening.getByLabel(t('form.amount'), { exact: true }).fill(OPENING);
  await opening.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(opening).toBeHidden();
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain('990,00 €');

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

  // The first year and the year before last closed, from the list of years under "Einrichten".
  for (const [year, statement] of [
    [audited, STATEMENT.audited],
    [closed, STATEMENT.closed],
  ] as const) {
    await page.goto('/settings');
    await page.getByRole('link', { name: t('settings.years.closingLabel', { year }), exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/closing\\?year=${year}$`));
    await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year }) })).toBeVisible();
    await expectChecksMet(page);
    const dialog = await askToClose(page, year, statement);
    await vos.check(`Jahr ${year} abschließen, Bestätigung`);
    await dialog.getByRole('button', { name: t('closing.close.confirm', { year }), exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(status(page, t('closing.close.done', { year, next: year + 1 }))).toBeVisible();
    await expect(page.getByText(t('closing.stateClosed', { year }), { exact: true })).toBeVisible();
  }
  await expect
    .poll(async () => (await years(page)).map((y) => `${y.year} ${y.state}`).sort())
    .toEqual([`${audited} CLOSED`, `${closed} CLOSED`, `${open} OPEN`, `${now} OPEN`]);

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
