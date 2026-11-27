import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { accountLabel, BANK, expectHelp, plain, slot, status, t } from '../finanzen/steps.ts';
import { askToClose, check, closeButton, expectChecksMet, MAX_REASON, pastYears, show, signIn, STATEMENT, STATEMENT_SHOWN, stateOf } from './years.ts';

/** The element with the focus, for the annotations of a known finding. */
async function activeElement(page: Page): Promise<string> {
  return page.evaluate(() => {
    const el = document.activeElement;
    return el ? `${el.tagName.toLowerCase()} „${(el.textContent ?? '').trim().slice(0, 40)}“` : 'nichts';
  });
}

// The closing in the pass "Vorjahr" (docs/browserpruefung.md): the set-up
// (setup.ts) closed the year before last and left last year open with
// every point of its checklist met. The years come from GET /api/years.

// Last year, ready to close: the checklist met, K1 carried over from the
// closing before, "Jahr abschließen" free once the statement is typed, its
// dialog checked and cancelled. Changes nothing, so the projects run side
// by side.
test('Abschluss bereit', async ({ page, vos }) => {
  test.setTimeout(120_000);
  await signIn(page);
  const { closed, open } = await pastYears(page);

  await page.goto(`/accounts?year=${open}`);
  const carried = page.getByText(t('accounts.openingCarried', { prev: closed }), { exact: true });
  await expect(carried).toBeVisible();
  await expect(page.getByText(t('accounts.openingCarriedLabel', { code: BANK.code, year: open, prev: closed }), { exact: true })).toHaveCount(1);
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
    // Known finding of F10-i (docs/browserpruefung.md, "Vorjahr"): index.css
    // hides the bar and the menu on paper and asks for a light scheme, but
    // the bar and the menu keep display: block !important in their shadow
    // roots, and applyTheme sets color-scheme on the root element. The
    // screenshot shows it; the values go into the annotations of the test.
    const paper = await page.evaluate(() => ({
      scheme: getComputedStyle(document.documentElement).colorScheme,
      text: getComputedStyle(document.getElementById('main') ?? document.body).color,
      bar: getComputedStyle(document.querySelector('vos-topbar') ?? document.body).display,
      menu: getComputedStyle(document.querySelector('vos-nav') ?? document.body).display,
    }));
    test.info().annotations.push({ type: 'Druckansicht (Befund F10-i)', description: JSON.stringify(paper) });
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
    // Known finding of F10-i (docs/browserpruefung.md, "Vorjahr"): after a
    // click on "Antrag stellen" the focus stays on the button, the field
    // with the error does not get it (submitAsk in closing.tsx moves no
    // focus). Where it is goes into the annotations of the test.
    await ask.getByRole('button', { name: t('closing.reopen.submit'), exact: true }).click();
    await expect(reason).toHaveAttribute('aria-invalid', 'true');
    test.info().annotations.push({ type: 'Fokus nach leerem Grund (Befund F10-i)', description: await activeElement(page) });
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
    // Known finding of F10-i (docs/browserpruefung.md, "Vorjahr"): the focus
    // goes back to "Zurückziehen" while it still stands (useReturnFocus,
    // setTimeout 0), then the card goes with the reload and the focus is
    // lost, instead of falling back to the heading "Wiederöffnen".
    test.info().annotations.push({ type: 'Fokus nach dem Zurückziehen (Befund F10-i)', description: await activeElement(page) });
    const earlier = reopen.getByRole('listitem').filter({ hasText: text });
    await expect(earlier).toContainText(t('closing.reopen.stateName.WITHDRAWN'));
    await expect(reopen.getByRole('button', { name: t('closing.reopen.request'), exact: true })).toBeVisible();
    await expect(page.getByText(t('closing.stateClosed', { year: closed }), { exact: true })).toBeVisible();
    expect(await stateOf(page, closed)).toBe('CLOSED');
    await show(earlier);
    await vos.check('Antrag zurückgezogen');
  });
});
