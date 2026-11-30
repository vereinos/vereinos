import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day, startsWith } from '../../src/i18n.ts';
import { confirmRestore, expectHelp, giveAs, member, openMenuEntry, signIn, slot, status, t } from './steps.ts';

/** Clicks and returns the window the click opens (a page as blob: URL). */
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

/** An external donor with an address and donations by transfer, entered through the API as the dialogs would. */
async function giveExternal(page: Page, name: string, postcode: string, donations: [string, number][]): Promise<void> {
  const failed = await page.evaluate(
    async ({ name, postcode, donations }) => {
      // Read every answer to the end: an unread body keeps the request open,
      // and every later check would wait for network idle until its time runs out.
      const json = { 'Content-Type': 'application/json' };
      const address = { street: 'Lindenweg 9', postcode, city: 'Chemnitz', country: null };
      const d = await fetch('/api/donors', { method: 'POST', headers: json, body: JSON.stringify({ name, address }) });
      if (!d.ok) {
        await d.text();
        return `donor ${d.status}`;
      }
      const donor = ((await d.json()) as { id: string }).id;
      for (const [day, cents] of donations) {
        const r = await fetch('/api/donations', {
          method: 'POST',
          headers: json,
          body: JSON.stringify({ donor_id: donor, received_on: day, amount_cents: cents, method: 'TRANSFER', earmark: null, consideration: false }),
        });
        await r.text();
        if (!r.ok) return `donation ${r.status}`;
      }
      return '';
    },
    { name, postcode, donations },
  );
  if (failed) throw new Error(`giveExternal: ${failed}`);
}

// The year-end run of a year of its own per project (three to six years
// back: no other flow enters donations there): a member without address
// (the test core knows none) entered by hand, an external with its
// address; then printing the one block, a simplified proof with its
// duplicate, and the list of numbers with its print. The member is the
// one of the flow spender, which enters no donations.
test('Jahreslauf', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  const m = member(n);
  const year = Number(day().slice(0, 4)) - 3 - n;
  const external = `Jahreslauf Extern ${n + 1}`;
  await signIn(page, vos);
  await confirmRestore(page, vos);
  const donor = await giveAs(page, m, [
    [`${year}-05-0${n + 1}`, 3000 + n],
    [`${year}-06-0${n + 1}`, 4000 + n],
  ]);
  await giveExternal(page, external, `0912${n}`, [[`${year}-07-0${n + 1}`, 5000 + n]]);

  // Step 1: the preview of the year, the address of the member by hand.
  await page.getByRole('link', { name: t('receipts.run'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('run.title') })).toBeVisible();
  await expectHelp(page.locator('header'), 'jahreslauf', t('help.link'), 'spenden-bestaetigungen');
  await page.getByLabel(t('run.year'), { exact: true }).selectOption(String(year));
  await page.getByRole('button', { name: t('run.preview'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 3, name: `${t('run.ready')} (1)` })).toBeVisible();
  await expect(page.getByRole('heading', { level: 3, name: `${t('run.missing')} (1)` })).toBeVisible();
  const toggle = page.getByRole('button', { name: new RegExp(m.name) });
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await vos.check('Jahreslauf, Vorschau');
  await toggle.click();
  const entry = page.getByRole('listitem').filter({ has: toggle });
  await expect(entry.getByLabel(t('donors.form.country'), { exact: true })).toHaveValue('DE');
  await entry.getByLabel(t('donors.form.street'), { exact: true }).fill(`Am Hang ${n + 1}`);
  await entry.getByLabel(t('donors.form.postcode'), { exact: true }).fill('09113');
  await entry.getByLabel(t('donors.form.city'), { exact: true }).fill('Chemnitz');
  await vos.check('Jahreslauf, Anschrift nachgetragen');
  await page.getByRole('button', { name: t('run.next'), exact: true }).click();

  // Step 2: both boxes, then the run.
  const step2 = page.getByRole('heading', { level: 2, name: t('run.step2') });
  await expect(step2).toBeFocused();
  await page.getByRole('button', { name: t('run.submit'), exact: true }).click();
  await expect(page.getByRole('checkbox', { name: t('issue.liability') })).toHaveAttribute('aria-invalid', 'true');
  await page.getByRole('checkbox', { name: t('issue.liability') }).check();
  await page.getByRole('checkbox', { name: t('issue.checked') }).check();
  await vos.check('Jahreslauf, Ausstellen');
  await page.getByRole('button', { name: t('run.submit'), exact: true }).click();

  // Step 3: two issued, one block to print.
  await expect(page.getByRole('heading', { level: 2, name: t('run.step3') })).toBeFocused();
  await expect(status(page, t('run.issued_other', { count: 2 }))).toBeVisible();
  const block = page.getByRole('button', { name: startsWith(t('run.printBlock', { from: '§', to: '', count: '' }).split('§')[0]!) });
  await expect(block).toHaveCount(1);
  const numbers = [...((await block.textContent()) ?? '').matchAll(/\d{4}-\d{4}/g)].map((x) => x[0]);
  expect(numbers).toHaveLength(2);
  await vos.check('Jahreslauf, Ergebnis');
  const win = await popupOf(page, () => block.click());
  await expectPrintout(win, `Nr. ${numbers[0]}`);
  await expect(page.getByText(t('run.printed'), { exact: true })).toBeVisible();

  // A simplified proof of a further donation, then its duplicate.
  await page.evaluate(
    async ({ donor, day, cents }) => {
      const r = await fetch('/api/donations', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ donor_id: donor, received_on: day, amount_cents: cents, method: 'TRANSFER', earmark: null, consideration: false, member_obligation: false }),
      });
      // Read every answer to the end: an unread body keeps the request open,
      // and every later check would wait for network idle until its time runs out.
      await r.text();
    },
    { donor, day: `${year}-08-0${n + 1}`, cents: 2500 + n },
  );
  await page.goto(`/donor?id=${donor}`);
  await expect(page.getByRole('heading', { level: 1, name: m.name })).toBeVisible();
  await page.getByRole('button', { name: new RegExp(`^${t('donations.prove')} .* über 25,0${n}.€$`) }).click();
  const dialog = page.getByRole('dialog', { name: t('proof.title') });
  await expect(dialog).toContainText(t('proof.explain'));
  await vos.check('Nachweis, Vorschau');
  let proofWin = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expectPrintout(proofWin, 'Vorschau');
  await expect(dialog.getByText(t('proof.stepIssue'), { exact: true })).toBeVisible();
  await dialog.getByRole('checkbox', { name: t('issue.checked') }).check();
  await vos.check('Nachweis, Ausstellen');
  proofWin = await popupOf(page, () => dialog.getByRole('button', { name: t('issue.submit'), exact: true }).click());
  await expectPrintout(proofWin, 'Prüfwert');
  await expect(dialog).toBeHidden();
  await expect(status(page, t('proof.done'))).toBeVisible();
  await expect(page.getByText(t('donations.state.proven'), { exact: true }).first()).toBeVisible();
  await page.getByRole('button', { name: new RegExp(`^${t('donations.reprintProof')} .* über 25,0${n}.€$`) }).click();
  const reprint = page.getByRole('dialog', { name: t('proof.reprintTitle') });
  await vos.check('Nachweis, Zweitschrift');
  proofWin = await popupOf(page, () => reprint.getByRole('button', { name: t('proof.reprintConfirm'), exact: true }).click());
  await expectPrintout(proofWin, 'Zweitschrift');
  await expect(status(page, t('proof.reprintDone'))).toBeVisible();

  // The list of numbers of this year, with the numbers of the run, and its print.
  await openMenuEntry(page, 'nav.receipts');
  await page.getByRole('link', { name: t('receipts.numbers'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('numbers.title') })).toBeVisible();
  await expectHelp(page.locator('header'), 'nummernliste', t('help.link'), 'spenden-bestaetigungen');
  for (const number of numbers) await expect(page.getByText(number, { exact: true }).first()).toBeVisible();
  await vos.check('Nummernliste');
  const list = await popupOf(page, () => page.getByRole('button', { name: t('numbers.print'), exact: true }).click());
  await expectPrintout(list, 'Nummernliste der Zuwendungsbestätigungen');
  await expect(status(page, t('numbers.done'))).toBeVisible();
});
