import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { ensureReceiptSetup, expectHelp, giveAs, member, menu, openMenuEntry, plain, restorePending, restoreTurn, signIn, slot, status, t } from './steps.ts';

/** Clicks and returns the window the click opens (a page of a receipt as blob: URL). */
async function popupOf(page: Page, click: () => Promise<void>): Promise<Page> {
  const popup = page.waitForEvent('popup');
  await click();
  return popup;
}

/** Waits for the page in the new window, checks that it has no way back and that it says text, and closes it. */
async function expectPrintout(win: Page, text: string): Promise<void> {
  await win.waitForURL(/^blob:/);
  await win.waitForLoadState('load');
  expect(await win.evaluate(() => window.opener)).toBeNull();
  await expect(win.locator('body')).toContainText(text);
  await win.close();
}

/** The address by hand in the dialog to issue, after 409 address_missing for a member. */
async function enterAddress(dialog: Locator, street: string): Promise<void> {
  const first = dialog.getByLabel(t('donors.form.street'), { exact: true });
  await expect(first).toBeFocused();
  await expect(dialog.getByLabel(t('donors.form.country'), { exact: true })).toHaveValue('DE');
  await first.fill(street);
  await dialog.getByLabel(t('donors.form.postcode'), { exact: true }).fill('09113');
  await dialog.getByLabel(t('donors.form.city'), { exact: true }).fill('Chemnitz');
}

/** Ticks both boxes of step 2 and issues; returns the number of the message. */
async function issue(page: Page, dialog: Locator): Promise<string> {
  await dialog.getByRole('checkbox', { name: t('issue.liability') }).check();
  await dialog.getByRole('checkbox', { name: t('issue.checked') }).check();
  const win = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.submit'), exact: true }).click());
  await expectPrintout(win, 'Nr. ');
  await expect(dialog).toBeHidden();
  const [head] = t('issue.done', { number: '§' }).split('§');
  const done = status(page, head!);
  await expect(done).toBeVisible();
  const number = /\d{4}-\d{4}/.exec((await done.textContent()) ?? '')?.[0];
  expect(number).toBeTruthy();
  return number!;
}

// Receipts of a member in four turns: confirm the numbers after the
// restore marker of scripts/browsercheck (only the first project finds
// it), a single receipt with the address by hand (the test core knows no
// addresses: 409 address_missing), a collective receipt of last year, a
// duplicate from the list, then revoke and replace the single one.
test('Bestätigung', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  const m = member(12 + n);
  const year = Number(day().slice(0, 4));
  const cents = 4100 + n * 100;
  const amount = `${41 + n},00`;
  vos.expectAnswer('/api/receipts/preview', 409);
  vos.expectAnswer('/api/receipts/collective/preview', 409);
  await signIn(page, vos);
  await expect(menu(page).getByRole('link', { name: t('nav.receipts'), exact: true })).toBeVisible();

  await restoreTurn(async () => {
    await ensureReceiptSetup(page);
    await openMenuEntry(page, 'nav.receipts');
    await expect(page.getByRole('heading', { level: 1, name: t('receipts.title') })).toBeVisible();
    await expectHelp(page.locator('header'), 'ausstellen', t('help.link'), 'spenden-bestaetigungen');
    const banner = page.getByRole('region', { name: t('restore.title') });
    if (await restorePending(page)) {
      await expect(banner).toBeVisible();
      await expect(page.getByText(t('lock.restore'), { exact: true })).toBeVisible();
      await vos.check('Bestätigungen, Wiederherstellung');
      await banner.getByRole('button', { name: t('restore.confirm'), exact: true }).click();
      const ack = page.getByRole('dialog', { name: t('restore.dialogTitle') });
      const field = ack.getByLabel(t('restore.field', { year }), { exact: true });
      await expect(field).toHaveValue('0');
      await vos.check('Nummern bestätigen');
      await ack.getByRole('button', { name: t('restore.send'), exact: true }).click();
      await expect(ack).toBeHidden();
      await expect(status(page, t('restore.done'))).toBeVisible();
    }
    await expect(banner).toHaveCount(0);
  });

  const donor = await giveAs(page, m, [
    [day(), cents],
    [`${year - 1}-06-0${n + 1}`, 1000 + n],
    [`${year - 1}-07-0${n + 1}`, 2000 + n],
  ]);
  await page.goto(`/donor?id=${donor}`);
  await expect(page.getByRole('heading', { level: 1, name: m.name })).toBeVisible();

  // A single receipt: the preview asks for the address by hand, then step 2.
  await page.getByRole('button', { name: new RegExp(`^${t('donations.issue')} .* über ${amount}.€$`) }).click();
  let dialog = page.getByRole('dialog', { name: t('issue.titleSingle') });
  await expect(dialog.getByText(t('issue.stepPreview'), { exact: true })).toBeVisible();
  await vos.check('Bestätigung, Vorschau');
  let blank = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expect.poll(() => blank.isClosed()).toBe(true);
  await enterAddress(dialog, `Am Hang ${n + 1}`);
  await vos.check('Bestätigung, Anschrift von Hand');
  let win = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expectPrintout(win, 'Vorschau');
  await expect(dialog.getByText(t('issue.stepIssue'), { exact: true })).toBeVisible();
  await expect(dialog.getByText(t('issue.liability'), { exact: true })).toBeVisible();
  await dialog.getByRole('button', { name: t('issue.submit'), exact: true }).click();
  await expect(dialog.getByRole('checkbox', { name: t('issue.liability') })).toHaveAttribute('aria-invalid', 'true');
  await vos.check('Bestätigung, Häkchen fehlen');
  const single = await issue(page, dialog);
  await expect(page.getByText(t('donations.state.receipted', { number: single }), { exact: true })).toBeVisible();
  await vos.check('Bestätigung ausgestellt');

  // The collective receipt of last year.
  await page.getByLabel(t('donor.collectiveYear'), { exact: true }).selectOption(String(year - 1));
  await page.getByRole('button', { name: t('donor.collectiveIssue'), exact: true }).click();
  dialog = page.getByRole('dialog', { name: t('issue.titleCollective') });
  await expect(dialog).toContainText(t('issue.collective', { year: year - 1 }));
  blank = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expect.poll(() => blank.isClosed()).toBe(true);
  await enterAddress(dialog, `Am Hang ${n + 1}`);
  win = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expectPrintout(win, 'Vorschau');
  await vos.check('Sammelbestätigung, Schritt 2');
  const collective = await issue(page, dialog);
  await expect(page.getByText(t('receiptKind.COLLECTIVE'), { exact: true }).first()).toBeVisible();
  await expect(page.getByLabel(t('donor.collectiveYear'), { exact: true })).toHaveCount(0);
  expect(collective).not.toBe(single);

  // A duplicate from the list of the year.
  await openMenuEntry(page, 'nav.receipts');
  await expect(page.getByText(single, { exact: true })).toBeVisible();
  await vos.check('Bestätigungen des Jahres');
  await page.getByRole('button', { name: t('receipts.printLabel', { number: single }), exact: true }).click();
  const print = page.getByRole('dialog', { name: t('print.title_one') });
  await expect(print).toContainText('Zweitschrift');
  await vos.check('Drucken, Rückfrage');
  win = await popupOf(page, () => print.getByRole('button', { name: t('print.confirm'), exact: true }).click());
  await expectPrintout(win, 'Zweitschrift');
  await expect(status(page, t('print.done_one'))).toBeVisible();

  // Revoke the single one and replace it.
  await page.getByRole('button', { name: t('receipts.revokeLabel', { number: single }), exact: true }).click();
  const revoke = page.getByRole('dialog', { name: t('revoke.title', { number: single }) });
  await revoke.getByRole('button', { name: t('revoke.submit'), exact: true }).click();
  await expect(revoke.getByLabel(t('revoke.reason'), { exact: true })).toHaveAttribute('aria-invalid', 'true');
  await vos.check('Widerruf, Grund fehlt');
  await revoke.getByLabel(t('revoke.reason'), { exact: true }).fill('Betrag falsch erfasst');
  await revoke.getByRole('checkbox', { name: t('revoke.box', { number: single }) }).check();
  await revoke.getByRole('button', { name: t('revoke.submit'), exact: true }).click();
  await expect(revoke).toBeHidden();
  await expect(status(page, t('hint.reclaim_original'))).toBeVisible();
  await vos.check('Widerrufen');

  await page.getByRole('button', { name: t('receipts.replaceLabel', { number: single }), exact: true }).click();
  dialog = page.getByRole('dialog', { name: t('issue.titleReplace', { number: single }) });
  await dialog.getByLabel(t('issue.donation'), { exact: true }).selectOption({ index: 1 });
  await vos.check('Ersatz, Auswahl');
  await dialog.getByRole('button', { name: t('issue.next'), exact: true }).click();
  blank = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expect.poll(() => blank.isClosed()).toBe(true);
  await enterAddress(dialog, `Am Hang ${n + 1}`);
  win = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expectPrintout(win, 'ersetzt');
  const replacement = await issue(page, dialog);
  await expect(page.getByRole('button', { name: t('receipts.replaceLabel', { number: single }), exact: true })).toHaveCount(0);
  await expect(page.getByText(replacement, { exact: true })).toBeVisible();
  expect(plain((await page.locator('main').textContent()) ?? '')).toContain(t('receiptState.REPLACED'));
  await vos.check('Ersatz ausgestellt');
});
