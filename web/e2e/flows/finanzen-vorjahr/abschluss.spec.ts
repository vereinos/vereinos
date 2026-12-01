import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { accountLabel, BANK, expectHelp, plain, slot, status, t } from '../finanzen/steps.ts';
import { askToClose, check, closeButton, expectChecksMet, MAX_REASON, pastYears, show, signIn, STATEMENT, STATEMENT_SHOWN, stateOf } from './years.ts';

// The closing in the pass "Vorjahr" (docs/browserpruefung.md): the set-up
// (setup.ts) closed the year before last and left last year open with
// every point of its checklist met. The years come from GET /api/years.

// Last year, ready to close: the checklist met, K1 carried over from the
// closing before, "Jahr abschließen" free once the statement is typed, its
// dialog checked and cancelled. Changes nothing, but runs under the lock
// of last year (finanzen-vorjahr-y1): "Übertragskorrektur vormerken Y-1"
// (uebertrag.spec.ts) makes a conflict there for a while.
test('Abschluss bereit', async ({ page, vos }) => {
  test.setTimeout(300_000);
  await signIn(page);
  const { closed, open } = await pastYears(page);
  await withLock('finanzen-vorjahr-y1', async () => {
    await page.goto(`/accounts?year=${open}`);
    // B1 is carried over too: the text of K1 in its own row.
    const label = page.getByText(t('accounts.openingCarriedLabel', { code: BANK.code, year: open, prev: closed }), { exact: true });
    await expect(label).toHaveCount(1);
    const carried = page.locator('main tr, main li').filter({ has: label }).getByText(t('accounts.openingCarried', { prev: closed }), { exact: true });
    await expect(carried).toBeVisible();
    await expect(page.getByRole('button', { name: t('accounts.openingLabel', { code: BANK.code, year: open }), exact: true })).toHaveCount(0);
    await show(carried);
    await vos.check(`Konten ${open}, Anfangsbestand übernommen`);

    await page.goto(`/closing?year=${open}`);
    await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year: open }) })).toBeVisible();
    await expect(page.getByText(t('closing.stateOpen', { year: open }), { exact: true })).toBeVisible();
    await expectChecksMet(page);
    await expect(check(page, 'year_ended')).toContainText(t('closing.check.year_ended.title'));
    await expect(check(page, 'previous_closed')).toContainText(t('closing.check.previous_closed.title'));
    await expectHelp(page.locator('main'), 'pruefliste', t('closing.checks.help'), 'finanzen-abschluss');
    await show(check(page, 'previous_closed'));
    await vos.check(`Prüfliste ${open} erfüllt`);
    // No entry of the ledger inbox from last year waits (F8-v): met, without a sentence or a link.
    const inbox = check(page, 'inbox_clear');
    await expect(inbox).toContainText(t('closing.check.inbox_clear.title'));
    await expect(inbox.getByRole('link')).toHaveCount(0);
    await show(inbox);
    await vos.check(`Prüfliste ${open}, Eingangskorb erfüllt`);

    const dialog = await askToClose(page, open, STATEMENT.open);
    await vos.check(`Jahr ${open} abschließen, Bestätigung`);
    await dialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
    await expect(dialog).toBeHidden();
    await expect(closeButton(page, open)).toBeFocused();
    await expect(page.getByText(t('closing.stateOpen', { year: open }), { exact: true })).toBeVisible();
    expect(await stateOf(page, open)).toBe('OPEN');
    await show(closeButton(page, open));
    await vos.check(`Jahr ${open} abschließen abgebrochen`);
  });
});

// The year before last, closed: its record on the screen and on paper,
// then a request to reopen it, made and withdrawn. A pending request
// blocks the next one, so the projects take turns (one lock for all).
test('Nachweis und Wiederöffnen', async ({ page, vos }, info) => {
  test.setTimeout(300_000);
  const n = slot(info);
  await signIn(page);
  const { closed } = await pastYears(page);
  const values = { year: closed, next: closed + 1 };
  await withLock('finanzen-vorjahr-y2', async () => {
    await page.goto(`/closing?year=${closed}`);
    await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year: closed }) })).toBeVisible();
    await expect(page.getByText(t('closing.stateClosed', { year: closed }), { exact: true })).toBeVisible();
    await expect(page.locator('[data-check]')).toHaveCount(0);

    // The record: one closing, K1 with its closing balance and the confirmed statement.
    const proof = page.getByRole('region', { name: t('closing.proof.title', { year: closed }) });
    const card = proof.getByRole('article');
    await expect(card).toHaveCount(1);
    await expect(card.getByRole('heading', { level: 3 })).toHaveText(new RegExp(`^${t('closing.proof.one', { at: 'AT' }).replace('AT', '.+')}$`));
    await expect(card.getByText(accountLabel(BANK), { exact: true })).toBeVisible();
    await expect.poll(async () => plain((await card.textContent()) ?? '')).toContain(`${t('closing.proof.closing')}${STATEMENT_SHOWN.closed}${t('closing.proof.statement')}${STATEMENT_SHOWN.closed}`);
    for (const key of ['closedAt', 'chainHead', 'entries', 'counts', 'countsHash']) {
      await expect(card.getByText(t(`closing.proof.${key}`), { exact: true })).toBeVisible();
    }
    await expectHelp(page.locator('header'), 'abschluss', t('help.link'), 'finanzen-abschluss');
    await expectHelp(proof, 'nachweis', t('closing.proof.help'), 'finanzen-abschluss');
    await expectHelp(page.locator('main'), 'wiederoeffnen', t('closing.reopen.help'), 'finanzen-abschluss');
    await expect(page.getByRole('link', { name: t('closing.audit.link'), exact: true })).toHaveAttribute('href', `/audit?year=${closed}`);
    await show(proof.getByRole('heading', { level: 2 }));
    await vos.check(`Abschlussnachweis ${closed}`);

    // On paper: the record, without the parts marked print:hidden.
    await page.emulateMedia({ media: 'print' });
    await expect(page.locator('[data-print-closing]')).toBeVisible();
    for (const hidden of [
      page.locator('#closing-year'),
      page.getByRole('button', { name: t('closing.proof.print'), exact: true }),
      page.getByRole('heading', { name: t('closing.reopen.title'), exact: true }),
      page.getByRole('heading', { name: t('closing.audit.title'), exact: true }),
      proof.getByRole('link', { name: t('closing.proof.help'), exact: true }),
    ]) {
      await expect(hidden).toBeHidden();
    }
    await page.evaluate(() => window.scrollTo(0, 0));
    await vos.check(`Druckansicht ${closed}`);
    await page.emulateMedia({ media: 'screen' });

    // A request to reopen: a reason is needed, no names.
    const reopen = page.getByRole('region', { name: t('closing.reopen.title') });
    await expect(reopen.getByRole('article')).toHaveCount(0);
    await reopen.getByRole('button', { name: t('closing.reopen.request'), exact: true }).click();
    const ask = page.getByRole('dialog', { name: t('closing.reopen.askTitle', values) });
    const reason = ask.getByLabel(t('closing.reopen.reason'), { exact: true });
    await expect(reason).toBeFocused();
    await expect(ask.getByText(t('closing.reopen.reasonHint'), { exact: true })).toBeVisible();
    await expect(ask.getByText(t('closing.reopen.counter', { n: 0, max: MAX_REASON }), { exact: true })).toBeVisible();
    // Enter in the empty field: the error stands at the field, which keeps the focus.
    await reason.press('Enter');
    await expect(reason).toHaveAttribute('aria-invalid', 'true');
    await expect(ask.getByText(t('closing.reopen.reasonMissing'), { exact: true })).toBeVisible();
    await expect(reason).toBeFocused();
    await ask.getByRole('button', { name: t('closing.reopen.submit'), exact: true }).click();
    await expect(reason).toHaveAttribute('aria-invalid', 'true');
    await vos.check('Wiederöffnen beantragen, Grund fehlt');
    const text = `Probe ${n}`;
    await reason.fill(text);
    await expect(ask.getByText(t('closing.reopen.counter', { n: text.length, max: MAX_REASON }), { exact: true })).toBeVisible();
    await ask.getByRole('button', { name: t('closing.reopen.submit'), exact: true }).click();
    await expect(ask).toBeHidden();
    await expect(status(page, t('closing.reopen.requested', values))).toBeVisible();
    const pending = reopen.getByRole('article', { name: t('closing.reopen.pendingTitle') });
    await expect(pending).toContainText(t('closing.reopen.stateName.PENDING'));
    await expect(pending).toContainText(text);
    await expect(pending.getByText(t('closing.reopen.mine'), { exact: true })).toBeVisible();
    await expect(reopen.getByRole('button', { name: t('closing.reopen.request'), exact: true })).toHaveCount(0);
    await show(pending);
    await vos.check('Offener Antrag');

    // Withdrawn by the person who made it: the year stays closed.
    await pending.getByRole('button', { name: t('closing.reopen.withdraw'), exact: true }).click();
    const withdraw = page.getByRole('dialog', { name: t('closing.reopen.withdrawTitle', values) });
    await expect(withdraw).toBeVisible();
    await expect.poll(() => withdraw.evaluate((d) => d.contains(document.activeElement))).toBe(true);
    await expect(withdraw.getByText(t('closing.reopen.withdrawText', values), { exact: true })).toBeVisible();
    await vos.check('Antrag zurückziehen, Bestätigung');
    await withdraw.getByRole('button', { name: t('closing.reopen.withdrawButton', values), exact: true }).click();
    await expect(withdraw).toBeHidden();
    await expect(status(page, t('closing.reopen.withdrawDone', values))).toBeVisible();
    await expect(reopen.getByRole('article')).toHaveCount(0);
    const earlier = reopen.getByRole('listitem').filter({ hasText: text });
    await expect(earlier).toContainText(t('closing.reopen.stateName.WITHDRAWN'));
    await expect(reopen.getByRole('button', { name: t('closing.reopen.request'), exact: true })).toBeVisible();
    await expect(page.getByText(t('closing.stateClosed', { year: closed }), { exact: true })).toBeVisible();
    expect(await stateOf(page, closed)).toBe('CLOSED');
    await show(earlier);
    await vos.check('Antrag zurückgezogen');
  });
});

// The print view and the focus around a request to reopen, one test each
// (docs/browserpruefung.md, "Vorjahr").

/** The closing record of the closed year, as printed; gives the year. */
async function printView(page: Page): Promise<number> {
  await signIn(page);
  const { closed } = await pastYears(page);
  await page.goto(`/closing?year=${closed}`);
  await expect(page.getByText(t('closing.stateClosed', { year: closed }), { exact: true })).toBeVisible();
  await page.emulateMedia({ media: 'print' });
  await expect(page.locator('[data-print-closing]')).toBeVisible();
  await page.evaluate(() => window.scrollTo(0, 0));
  return closed;
}

// The bar and the menu hide themselves on paper (@media print in their
// shadow roots). The host of the menu has no box of its own (its rail or
// bar is fixed), so the check looks at the nav inside.
for (const [name, element] of [
  ['Leiste', 'vos-topbar'],
  ['Menü', 'vos-nav nav'],
] as const) {
  test(`Druckansicht ohne ${name}`, async ({ page }) => {
    await printView(page);
    await expect(page.locator(element)).toBeHidden({ timeout: 2_000 });
  });
}

// Without the rail on paper, nothing lies on the record.
test('Druckansicht ohne verdeckten Nachweis', async ({ page }) => {
  await printView(page);
  const covered = await page.locator('[data-print-closing]').evaluate((el) => {
    const r = el.getBoundingClientRect();
    const at = document.elementFromPoint(r.left + 2, r.top + 2);
    return !!at && !el.contains(at);
  });
  expect(covered, 'the top left corner of the record lies under another element').toBe(false);
});

// A link or a button is dead on paper: none shows on the sheet, the help
// link of the page heading neither.
test('Druckansicht ohne Link und Knopf', async ({ page }) => {
  await printView(page);
  // The help links come with the address of the core; only then does the count say something.
  await expect(page.locator('a[href$="/hilfe/finanzen-abschluss#abschluss"]')).toBeAttached();
  const visible = page.locator('a:visible, button:visible');
  await expect.poll(() => visible.evaluateAll((els) => els.map((el) => el.outerHTML.slice(0, 160)))).toEqual([]);
});

// The date of the printout shows on paper only, in the time zone of the browser.
test('Druckansicht mit Druckdatum', async ({ page }) => {
  await printView(page);
  const printed = page.locator('[data-printed-at]');
  await expect(printed).toBeVisible();
  await expect(printed).toContainText(t('closing.proof.printedAt', { at: '' }).trim());
  await page.emulateMedia({ media: 'screen' });
  await expect(printed).toBeHidden();
});

// The name of the club from the core (vos-testcore gives a fixed one) heads
// the sheet above the page heading on paper and is hidden on screen (K-S2).
test('Druckansicht mit Vereinsname', async ({ page }) => {
  const closed = await printView(page);
  const club = page.locator('[data-print-club]');
  await expect(club).toHaveText('Musterverein Testhausen e. V.');
  const heading = page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year: closed }), exact: true });
  const [name, title] = await Promise.all([club.boundingBox(), heading.boundingBox()]);
  expect(name && title && name.y + name.height <= title.y, 'the name stands above the heading').toBe(true);
  await page.emulateMedia({ media: 'screen' });
  await expect(club).toBeHidden();
});

// Room to sign by hand below the last sentence of the record, on paper only;
// both fields fit beside each other at 360 px.
test('Druckansicht mit Unterschriftszeile', async ({ page, vos }) => {
  await printView(page);
  const sign = page.locator('[data-print-sign]');
  await expect(sign).toBeVisible();
  await expect(sign.getByText(t('closing.proof.signPlace'), { exact: true })).toBeVisible();
  await expect(sign.getByText(t('closing.proof.sign'), { exact: true })).toBeVisible();
  const explain = page.locator('[data-print-closing]').getByText(t('closing.proof.explain'), { exact: true });
  const [line, above] = await Promise.all([sign.boundingBox(), explain.boundingBox()]);
  expect(line && above && above.y + above.height <= line.y, 'the line stands below the last sentence').toBe(true);
  const width = await page.evaluate(() => document.documentElement.clientWidth);
  expect(line && line.x >= 0 && line.x + line.width <= width, 'the line fits the sheet').toBe(true);
  await sign.scrollIntoViewIfNeeded();
  await vos.check('Druckansicht Unterschriftszeile');
  await page.emulateMedia({ media: 'screen' });
  await expect(sign).toBeHidden();
});

// applyTheme sets color-scheme inline on the root element; on paper the
// !important of index.css beats it, on screen the theme stays.
test('Druckansicht hell', async ({ page }) => {
  const scheme = () => page.evaluate(() => getComputedStyle(document.documentElement).colorScheme);
  await printView(page);
  expect(await scheme()).toBe('light');
  await page.emulateMedia({ media: 'screen' });
  expect(await scheme()).toBe(test.info().project.use.colorScheme === 'dark' ? 'dark' : 'light');
});

/** The section "Wiederöffnen" of the closed year; a pending request blocks the next one, hence the lock. */
async function reopenSection(page: Page): Promise<{ closed: number; reopen: Locator }> {
  await signIn(page);
  const { closed } = await pastYears(page);
  await page.goto(`/closing?year=${closed}`);
  const reopen = page.getByRole('region', { name: t('closing.reopen.title') });
  await expect(reopen.getByRole('button', { name: t('closing.reopen.request'), exact: true })).toBeVisible();
  return { closed, reopen };
}

// A click on "Antrag stellen" without a reason sends the focus to the field.
test('Wiederöffnen: Fokus am Grund nach Klick ohne Grund', async ({ page }) => {
  await withLock('finanzen-vorjahr-y2', async () => {
    const { closed, reopen } = await reopenSection(page);
    await reopen.getByRole('button', { name: t('closing.reopen.request'), exact: true }).click();
    const ask = page.getByRole('dialog', { name: t('closing.reopen.askTitle', { year: closed, next: closed + 1 }) });
    const reason = ask.getByLabel(t('closing.reopen.reason'), { exact: true });
    await expect(reason).toBeFocused();
    await ask.getByRole('button', { name: t('closing.reopen.submit'), exact: true }).click();
    await expect(reason).toHaveAttribute('aria-invalid', 'true');
    await expect(reason).toBeFocused({ timeout: 2_000 });
  });
});

// "Zurückziehen" goes with the reload; the focus falls back to the heading.
test('Wiederöffnen: Fokus nach dem Zurückziehen', async ({ page }, info) => {
  await withLock('finanzen-vorjahr-y2', async () => {
    const { closed, reopen } = await reopenSection(page);
    const values = { year: closed, next: closed + 1 };
    await reopen.getByRole('button', { name: t('closing.reopen.request'), exact: true }).click();
    const ask = page.getByRole('dialog', { name: t('closing.reopen.askTitle', values) });
    await ask.getByLabel(t('closing.reopen.reason'), { exact: true }).fill(`Fokus ${slot(info)}`);
    await ask.getByRole('button', { name: t('closing.reopen.submit'), exact: true }).click();
    const pending = reopen.getByRole('article', { name: t('closing.reopen.pendingTitle') });
    await pending.getByRole('button', { name: t('closing.reopen.withdraw'), exact: true }).click();
    const withdraw = page.getByRole('dialog', { name: t('closing.reopen.withdrawTitle', values) });
    await withdraw.getByRole('button', { name: t('closing.reopen.withdrawButton', values), exact: true }).click();
    await expect(status(page, t('closing.reopen.withdrawDone', values))).toBeVisible();
    await expect(reopen.getByRole('article')).toHaveCount(0);
    await expect(page.getByRole('heading', { level: 2, name: t('closing.reopen.title'), exact: true })).toBeFocused({ timeout: 2_000 });
  });
});
