import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { printWindow } from '../../src/printout.ts';
import { accountLabel, BANK, bookIt, CASH, input, kind, openMenuEntry, plain, slot, status, t } from '../finanzen/steps.ts';
import {
  accountId,
  askToClose,
  CASH_BOX,
  carryCorrections,
  carryPossible,
  check,
  ENTRIES,
  expectCarryCard,
  INA,
  pastYears,
  SHOWN,
  show,
  signIn,
  signInAs,
  STATEMENT,
  stateOf,
  textOf,
} from './years.ts';
import { known } from './known.ts';

// The carry correction in the pass "Vorjahr" (docs/browserpruefung.md):
// the set-up (setup.ts) closed the year before last with a correction of
// B1 (+30,00 € on January 1st of last year) and left last year ready to
// close, B1 opened by hand above its carry in this year.

const { knownBug } = known('Finanzen F4a-iv');

/** The lock of last year: "Abschluss bereit" must not see the conflict this flow makes for a while. */
const LOCK = 'finanzen-vorjahr-y1';

interface Left {
  doc_no: string;
  booked_on: string;
}

/** The expense text of B1 in year not yet reversed, as GET /api/entries has it (reading only). */
async function openExpense(page: Page, box: string, year: number, text: string): Promise<Left | undefined> {
  return page.evaluate(
    async ({ box, year, text }) => {
      const q = new URLSearchParams({ account_id: box, year: String(year) });
      const list = ((await (await fetch(`/api/entries?${q}`)).json()) as { entries: (Left & { text: string; reverses_id: string | null; reversed_by_id: string | null })[] }).entries;
      const e = list.find((x) => x.text === text && x.reverses_id === null && x.reversed_by_id === null);
      return e && { doc_no: e.doc_no, booked_on: e.booked_on };
    },
    { box, year, text },
  );
}

/**
 * Reverses the expense text of B1 in year, if it is there and not yet
 * reversed, on the cash book with its own day (not today: a run over
 * midnight stays clean), and waits until carry_possible of the year
 * before is met again.
 */
async function reverseExpense(page: Page, box: string, year: number, text: string): Promise<void> {
  const left = await openExpense(page, box, year, text);
  if (left) {
    await page.goto(`/?year=${year}&account=${encodeURIComponent(box)}`);
    await page.getByRole('button', { name: t('ledger.reverseLabel', { number: left.doc_no }), exact: true }).click();
    const dialog = page.getByRole('dialog', { name: t('reverse.title', { number: left.doc_no }) });
    await dialog.getByLabel(t('reverse.day'), { exact: true }).fill(left.booked_on);
    await dialog.getByLabel(t('reverse.reason'), { exact: true }).fill(CASH_BOX.reversal);
    await dialog.getByRole('button', { name: t('reverse.submit'), exact: true }).click();
    await expect(dialog).toBeHidden();
  }
  expect(await openExpense(page, box, year, text), `expense "${text}" left after cleaning up`).toBeUndefined();
  await expect.poll(() => carryPossible(page, year - 1), { timeout: 10_000 }).toBe(true);
}

/**
 * Runs body, then reverses the expense of B1 (reverseExpense), also when
 * body fails: else the conflict would stay and stop "Abschluss bereit" in
 * the other projects. A failing body keeps its own error: a failing
 * cleaning up after it is noted on the test (annotation "Aufräumen
 * gescheitert"), not thrown over it.
 */
async function withExpense(page: Page, info: TestInfo, box: string, year: number, text: string, body: () => Promise<void>): Promise<void> {
  try {
    await body();
  } catch (err) {
    await reverseExpense(page, box, year, text).catch((e: unknown) => info.annotations.push({ type: 'Aufräumen gescheitert', description: String(e) }));
    throw err;
  }
  await reverseExpense(page, box, year, text);
}

/** Notes the correction in the open dialog: reason and tick, then "Vormerken". */
async function note(dialog: Locator, reason: string, amount: string, next: number): Promise<void> {
  await dialog.getByLabel(t('closing.carry.reason'), { exact: true }).fill(reason);
  await dialog.getByRole('checkbox', { name: t('closing.carry.confirm', { amount, next }) }).check();
  await dialog.getByRole('button', { name: t('closing.carry.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
}

// Last year in conflict for a while: Anna books an expense on B1 today,
// which from the carry on would take B1 below zero. The correction is
// noted, changed, removed and noted again, the closing asked and
// cancelled; the expense is reversed afterwards, also when a step fails.
test('Übertragskorrektur vormerken Y-1', async ({ page, vos }, info) => {
  test.setTimeout(300_000);
  const n = slot(info);
  await signIn(page);
  const { open } = await pastYears(page);
  const now = open + 1;
  const box = await accountId(page, CASH.code);
  const text = `${CASH_BOX.expense.text} ${n}`;
  const label = accountLabel(CASH);
  const amount = SHOWN.carryOpen.diff;
  await withLock(LOCK, async () => {
    expect(await carryPossible(page, open), `carry_possible of ${open} before`).toBe(true);
    await withExpense(page, info, box, now, text, async () => {
      // 1. The expense, today.
      await openMenuEntry(page, 'nav.book');
      await kind(page, 'OUT');
      await input(page, 'form.account').selectOption({ label });
      await input(page, 'form.category').selectOption({ label: CASH_BOX.expense.category });
      await input(page, 'form.amount').fill(CASH_BOX.expense.amount);
      await input(page, 'form.text').fill(text);
      expect(await input(page, 'form.day').inputValue()).toMatch(new RegExp(`^${now}-`));
      const [number] = await bookIt(page);
      expect(number).toMatch(new RegExp(`^${CASH.code}-${now}-\\d{4}$`));

      // 2. The checklist of last year: carry_possible red, the correction possible; the card of B1.
      await page.goto(`/closing?year=${open}`);
      await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year: open }) })).toBeVisible();
      const point = check(page, 'carry_possible');
      await expect(point).toContainText(t('closing.check.carry_possible.title', { year: open, next: now }));
      await expect(point.getByText(t('closing.checks.failed'), { exact: true })).toBeVisible();
      await expect(point.getByText(t('closing.check.carry_possible.hintCorrectable', { year: open, next: now }), { exact: true })).toBeVisible();
      await expect(point.getByRole('listitem').filter({ hasText: label })).toHaveCount(1);
      await show(point);
      await vos.check(`Prüfliste ${open}, Übertrag rot`);
      const card = page.locator(`[data-carry="${box}"]`);
      await expectCarryCard(card, open, SHOWN.carryOpen);
      await expect(card.getByText(t('closing.carry.open'), { exact: true })).toBeVisible();
      await show(card);
      await vos.check(`Übertragskorrektur ${open}, Karte B1`);

      // 3. The dialog: without reason and tick both fields say so, the focus at the reason.
      const noteButton = card.getByRole('button', { name: t('closing.carry.note'), exact: true });
      await noteButton.click();
      const dialog = page.getByRole('dialog', { name: t('closing.carry.dialogTitle', { account: label }) });
      await expect(dialog).toBeVisible();
      await expect.poll(() => textOf(dialog)).toContain(plain(t('closing.carry.directionIn', { next: now, amount, carried: SHOWN.carryOpen.carried })));
      await expect(dialog.getByLabel(t('area.chip'), { exact: true })).toHaveValue('IDEELL');
      const reason = dialog.getByLabel(t('closing.carry.reason'), { exact: true });
      const tick = dialog.getByRole('checkbox', { name: t('closing.carry.confirm', { amount, next: now }) });
      await expect(reason).toHaveValue('');
      await expect(tick).not.toBeChecked();
      await dialog.getByRole('button', { name: t('closing.carry.save'), exact: true }).click();
      await expect(reason).toHaveAttribute('aria-invalid', 'true');
      await expect(tick).toHaveAttribute('aria-invalid', 'true');
      await expect(dialog.getByText(t('closing.carry.reasonMissing'), { exact: true })).toBeVisible();
      await expect(dialog.getByText(t('closing.carry.confirmMissing'), { exact: true })).toBeVisible();
      await expect(reason).toBeFocused();
      await vos.check('Übertragskorrektur, Grund und Häkchen fehlen');

      // 4. "Abbrechen" notes nothing; the focus goes back to the button.
      await dialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
      await expect(dialog).toBeHidden();
      await expect(card.getByText(t('closing.carry.open'), { exact: true })).toBeVisible();
      await expect(noteButton).toBeFocused();
      await show(card);
      await vos.check('Übertragskorrektur abgebrochen');

      // 5. Noted: area and reason on the card, the focus on its button ("Vormerkung ändern…").
      await noteButton.click();
      await note(dialog, CASH_BOX.noted, amount, now);
      const change = card.getByRole('button', { name: t('closing.carry.change'), exact: true });
      await expect(card.getByText(t('closing.carry.noted', { area: t('area.name.IDEELL') }), { exact: true })).toBeVisible();
      await expect(card.getByText(t('closing.carry.notedReason', { reason: CASH_BOX.noted }), { exact: true })).toBeVisible();
      await expect(change).toBeFocused();
      await show(card);
      await vos.check('Übertragskorrektur vorgemerkt');

      // 6. Changed: the dialog keeps reason and tick, the new reason shows.
      await change.click();
      await expect(reason).toHaveValue(CASH_BOX.noted);
      await expect(tick).toBeChecked();
      await reason.fill(CASH_BOX.changed);
      await dialog.getByRole('button', { name: t('closing.carry.save'), exact: true }).click();
      await expect(dialog).toBeHidden();
      await expect(card.getByText(t('closing.carry.notedReason', { reason: CASH_BOX.changed }), { exact: true })).toBeVisible();
      await expect(change).toBeFocused();
      await show(card);
      await vos.check('Vormerkung geändert');

      // 7. Removed: the card says so, the focus on "Übertragskorrektur vormerken…".
      await card.getByRole('button', { name: t('closing.carry.remove'), exact: true }).click();
      await expect(status(page, t('closing.carry.removed'))).toBeVisible();
      await expect(card.getByText(t('closing.carry.open'), { exact: true })).toBeVisible();
      await expect(noteButton).toBeFocused();
      await show(card);
      await vos.check('Vormerkung entfernt');

      // 8. Noted again and the statement of K1: the closing names B1, 70,00 € and January 1st; cancelled.
      await noteButton.click();
      await note(dialog, CASH_BOX.noted, amount, now);
      const ask = await askToClose(page, open, STATEMENT.open);
      await expect.poll(() => textOf(ask)).toContain(plain(t('closing.close.carryIn', { account: label, amount, next: now })));
      await vos.check(`Jahr ${open} abschließen mit Übertragskorrektur, Bestätigung`);
      await ask.getByRole('button', { name: t('action.cancel'), exact: true }).click();
      await expect(ask).toBeHidden();
      expect(await stateOf(page, open)).toBe('OPEN');
    });
  });
});

// Only reading, side by side: the correction of the set-up in the cash
// book, the overview, the cash report and on the audit pages.
test('Übertragskorrektur Y-1 sichtbar', async ({ page, vos }, info) => {
  test.setTimeout(180_000);
  await signIn(page);
  const { closed, open } = await pastYears(page);
  const box = await accountId(page, CASH.code);
  const bank = await accountId(page, BANK.code);
  const corrections = await carryCorrections(page, open);
  expect(corrections).toEqual([expect.objectContaining({ account_id: box, amount_cents: 3000, reason: CASH_BOX.reason })]);
  const docNo = corrections[0]!.doc_no;
  const wide = !info.project.use.hasTouch;

  // The cash book of B1: the chip, the reason, no "Stornieren"; a table at the desktop, cards on the phone.
  await page.goto(`/?year=${open}&account=${encodeURIComponent(box)}`);
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(page.locator('main table')).toHaveCount(wide ? 1 : 0);
  const entry = (text: string) => page.locator(wide ? 'main tbody tr' : 'main li').filter({ hasText: text });
  const row = entry(docNo);
  await expect(row).toHaveCount(1);
  await expect(row.getByText(t('ledger.mark.carry'), { exact: true })).toBeVisible();
  await expect(row.getByText(t('ledger.carryReason', { year: closed, reason: CASH_BOX.reason }), { exact: true })).toBeVisible();
  await expect(row.getByRole('button')).toHaveCount(0);
  await expect(page.getByRole('button', { name: t('ledger.reverseLabel', { number: docNo }), exact: true })).toHaveCount(0);
  await show(row);
  await vos.check(`Kassenbuch ${open} B1, Übertragskorrektur`);

  // The counter-check: the late entry of K1 in the same year has "Stornieren".
  await page.goto(`/?year=${open}&account=${encodeURIComponent(bank)}`);
  const late = entry(ENTRIES.open.text);
  await expect(late).toHaveCount(1);
  await expect(late.getByRole('button', { name: new RegExp(`^${t('ledger.reverseLabel', { number: '§' }).split('§')[0]}`) })).toBeVisible();

  // The overview and the cash report with the sentence of R4-y.
  await page.goto(`/overview?year=${open}`);
  const carryNote = page.locator('[data-carry-note]');
  await expect(carryNote.getByText(t('overview.carry.note'), { exact: true })).toBeVisible();
  await expect.poll(() => textOf(carryNote)).toContain(plain(t('overview.carry.item', { account: accountLabel(CASH), docNo, amount: SHOWN.carryClosed.diff })));
  await show(carryNote);
  await vos.check(`Jahresübersicht ${open}, Übertragskorrektur`);
  const report = await printWindow(page, vos, () => page.getByRole('button', { name: t('overview.report'), exact: true }).click(), 'Druckfenster Kassenbericht');
  expect(report).toContain(t('overview.carry.note'));
  expect(report).toContain(docNo);
  await expect(status(page, t('overview.printed'))).toBeVisible();

  // Ina on the audit page of last year: the section, open, with B1, the amount and the reason.
  await signInAs(page, info, INA);
  await page.goto(`/audit?year=${open}`);
  await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', { year: open }) })).toBeVisible();
  const carry = page.locator('[data-section="carry"]');
  await expect(carry.locator('summary h3')).toHaveText(t('audit.facts.heading', { title: t('audit.facts.carry'), count: 1 }));
  await carry.locator('summary').click();
  await expect(carry).toHaveAttribute('open', '');
  for (const part of [
    `${t('audit.facts.docNo')}${docNo}`,
    `${t('audit.facts.account')}${accountLabel(CASH)}`,
    `${t('audit.facts.carryClosing')}${closed}`,
    `${t('audit.facts.carryFrom')}${SHOWN.carryClosed.current}`,
    `${t('audit.facts.carryTo')}${SHOWN.carryClosed.carried}`,
    `${t('audit.facts.amount')}${SHOWN.carryClosed.diff}`,
    CASH_BOX.reason,
  ]) {
    await expect.poll(() => textOf(carry)).toContain(part);
  }
  await show(carry);
  await vos.check(`Ina: Prüfseite ${open}, Übertragskorrekturen`);

  // The year before last names the correction in its closing.
  await page.goto(`/audit?year=${closed}`);
  await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', { year: closed }) })).toBeVisible();
  const closing = page.locator('[data-section="closing"]');
  await closing.locator('summary').click();
  await expect(closing).toHaveAttribute('open', '');
  await expect.poll(() => textOf(closing)).toContain(`${t('audit.facts.carryDocNos', { next: open })}${docNo}`);
  await show(closing);
  await vos.check(`Ina: Prüfseite ${closed}, Abschluss mit Übertragskorrektur`);
});

// At 360 px the cash report with the correction fits its window.
test('Kassenbericht Y-1 ohne Überlauf', async ({ page, vos }, info) => {
  await signIn(page);
  const { open } = await pastYears(page);
  await page.goto(`/overview?year=${open}`);
  await expect(page.locator('[data-carry-note]')).toBeVisible();
  let size = { scroll: 0, width: 0 };
  const text = await printWindow(page, vos, () => page.getByRole('button', { name: t('overview.report'), exact: true }).click(), 'Kassenbericht, Breite', async (win) => {
    size = await win.evaluate(() => ({ scroll: document.documentElement.scrollWidth, width: document.documentElement.clientWidth }));
  });
  expect(text).toContain(t('overview.carry.note'));
  expect(size.width).toBeGreaterThan(0);
  knownBug('der Kassenbericht ist bei 360 px breiter als das Fenster (Tabelle „Bestände der Konten“, Konto und Art Buchstabe für Buchstabe umbrochen)', !!info.project.use.hasTouch);
  expect(size.scroll, `scrollWidth ${size.scroll} px > ${size.width} px`).toBeLessThanOrEqual(size.width);
});
