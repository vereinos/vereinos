import type { Page } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { pageFetch } from '../../src/fetch.ts';
import { accountLabel, BANK, bookIt, input, openMenuEntry, plain, slot, status, t } from '../finanzen/steps.ts';
import { accountId, FOUR_EYES, OLE, pastYears, signIn, signInAs } from './years.ts';

// Four eyes in the pass "Vorjahr" (own database): the switch holds for the
// whole treasury, so in the first pass it would disturb the flows storno,
// teilkasse and festkasse. Under the lock FOUR_EYES, which reverseExpense
// in uebertrag.spec.ts takes too; Anna switches it off at the end, and
// finally makes sure it is off even when a step failed.

interface Shown {
  id: string;
  reversed_by_id: string | null;
}

/** The entry doc_no of K1 in year as GET /api/entries has it (reading only). */
async function entryOf(page: Page, account: string, year: number, docNo: string): Promise<Shown | undefined> {
  const q = new URLSearchParams({ account_id: account, year: String(year) });
  const r = await pageFetch(page, 'GET', `/api/entries?${q}`);
  expect(r.status, 'reading the entries').toBe(200);
  const e = (JSON.parse(r.text) as { entries: (Shown & { doc_no: string })[] }).entries.find((x) => x.doc_no === docNo);
  return e && { id: e.id, reversed_by_id: e.reversed_by_id };
}

/**
 * Switches four eyes off through the API as the person signed in
 * (finanzen.einrichten), keeping the other settings: PUT needs
 * small_business, and the default role goes as null (the test core does
 * not know it as a role).
 */
async function switchOff(page: Page): Promise<void> {
  const got = await pageFetch(page, 'GET', '/api/settings');
  expect(got.status, 'reading the settings').toBe(200);
  const s = JSON.parse(got.text) as { small_business: boolean; notify_role: string; four_eyes: boolean };
  if (!s.four_eyes) return;
  const r = await pageFetch(page, 'PUT', '/api/settings', {
    small_business: s.small_business,
    notify_role: s.notify_role === 'vorstand' ? null : s.notify_role,
    four_eyes: false,
  });
  expect(r.status, 'switching four eyes off').toBe(200);
}

/** Books an income on K1 today and returns its number. */
async function income(page: Page, amount: string, text: string): Promise<string> {
  await openMenuEntry(page, 'nav.book');
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(amount);
  await input(page, 'form.text').fill(text);
  const [number] = await bookIt(page);
  return number!;
}

/** Asks for the reversal of number on the cash book of K1 in year; the dialog says a second person must confirm. */
async function request(page: Page, vos: Vos | null, account: string, year: number, number: string, reason: string): Promise<void> {
  await page.goto(`/?account=${encodeURIComponent(account)}&year=${year}`);
  await page.getByRole('button', { name: t('ledger.reverseLabel', { number }), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('reverse.title', { number }) });
  await expect(dialog.getByText(t('reverse.fourEyes'), { exact: true })).toBeVisible();
  await dialog.getByLabel(t('reverse.reason'), { exact: true }).fill(reason);
  if (vos) {
    // At 360 px the button "Storno beantragen" must show without scrolling in the dialog.
    const button = dialog.getByRole('button', { name: t('reverse.request'), exact: true });
    const [box, inner] = [await dialog.boundingBox(), await button.boundingBox()];
    expect(box && inner && inner.y + inner.height <= box.y + box.height, 'button inside the dialog').toBe(true);
    await vos.check('Storno-Dialog mit Vier-Augen');
  }
  await dialog.getByRole('button', { name: t('reverse.request'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('reverse.requested', { number }))).toBeVisible();
}

/** The card of the approval of number on /approvals. */
function card(page: Page, number: string) {
  return page.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 3, name: t('approvals.cardTitle', { number }), exact: true }) });
}

test('Freigaben mit zweiter Person', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  await signIn(page);
  const { open } = await pastYears(page);
  const year = open + 1;
  const account = await accountId(page, BANK.code);
  await withLock(FOUR_EYES, async () => {
    try {
      // 1. Anna switches four eyes on under "Einrichten".
      await page.goto('/settings');
      const box = page.getByRole('region', { name: t('settings.fourEyes.title'), exact: true });
      await expect(box.getByText(t('settings.fourEyes.warning'), { exact: true })).toBeVisible();
      await box.getByRole('button', { name: t('settings.fourEyes.turnOn'), exact: true }).click();
      const ask = page.getByRole('dialog', { name: t('settings.fourEyes.onTitle') });
      await ask.getByRole('button', { name: t('settings.fourEyes.turnOn'), exact: true }).click();
      await expect(ask).toBeHidden();
      await expect(status(page, t('settings.fourEyes.onDone'))).toBeVisible();
      await expect(box.getByRole('button', { name: t('settings.fourEyes.turnOff'), exact: true })).toBeVisible();
      await box.scrollIntoViewIfNeeded();
      await vos.check('Einrichten, Vier-Augen eingeschaltet');

      // 2. She books and asks for the reversal: nothing is reversed yet.
      const number = await income(page, `4${n},00`, `Freigabe-Probe ${n}`);
      await request(page, vos, account, year, number, 'Betrag falsch erfasst');
      await expect(page.getByText(t('ledger.mark.pending'), { exact: true }).first()).toBeVisible();
      // One line with the link "Zu den Freigaben": the message; the count waits until it is gone.
      await expect(page.getByText(t('ledger.waiting_one', { count: 1 }), { exact: true })).toHaveCount(0);
      await expect(page.getByRole('link', { name: t('ledger.toApprovals'), exact: true })).toHaveCount(1);
      await expect(page.getByRole('link', { name: t('ledger.toApprovalLabel', { number }), exact: true })).toBeVisible();
      expect((await entryOf(page, account, year, number))?.reversed_by_id).toBeNull();
      await vos.check('Kassenbuch, Storno wartet auf Freigabe');

      // 3. On "Freigaben" her own: no "Bestätigen".
      await status(page, t('reverse.requested', { number })).getByRole('link', { name: t('reverse.toApprovals'), exact: true }).click();
      await expect(page.getByRole('heading', { level: 1, name: t('approvals.title') })).toBeVisible();
      const mine = card(page, number);
      await expect(mine.getByText(t('approvals.mine'), { exact: true })).toBeVisible();
      await expect(mine.getByText(t('approvals.mineText'), { exact: true })).toBeVisible();
      await expect(mine.getByRole('button', { name: t('approvals.confirmLabel', { number }), exact: true })).toHaveCount(0);
      await vos.check('Freigaben, eigener Antrag offen');

      // 4. Ole (finanzen.bestaetigen without finanzen.buchen) confirms exactly what he sees.
      await signInAs(page, info, OLE);
      await page.goto('/approvals');
      const other = card(page, number);
      await expect(other.getByText(t('approvals.mine'), { exact: true })).toHaveCount(0);
      await other.getByRole('button', { name: t('approvals.confirmLabel', { number }), exact: true }).click();
      const confirm = page.getByRole('dialog', { name: t('approvals.confirmTitle') });
      await expect(confirm.getByText('Betrag falsch erfasst', { exact: true })).toBeVisible();
      await vos.check('Freigaben, Bestätigen-Dialog');
      await confirm.getByRole('button', { name: t('approvals.confirmButton'), exact: true }).click();
      await expect(confirm).toBeHidden();
      await expect(status(page, t('approvals.confirmDone'))).toBeVisible();
      await expect(card(page, number).getByText(t('approvals.stateName.CONFIRMED'), { exact: true })).toBeVisible();
      await vos.check('Freigaben, erledigt');

      // 5. Anna sees the reversal in the cash book.
      await signInAs(page, info);
      await page.goto(`/?account=${encodeURIComponent(account)}&year=${year}`);
      await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain(t('ledger.mark.reversalOf', { number }));
      expect((await entryOf(page, account, year, number))?.reversed_by_id).not.toBeNull();

      // 6. A second request, withdrawn by Anna herself.
      const second = await income(page, `5${n},00`, `Freigabe-Rückzug ${n}`);
      await request(page, null, account, year, second, 'Doch richtig');
      // Opened anew the cash book counts what waits.
      await page.reload();
      const waiting = status(page, t('ledger.waiting_one', { count: 1 }));
      await expect(waiting).toBeVisible();
      await waiting.scrollIntoViewIfNeeded();
      await vos.check('Kassenbuch, 1 Freigabe wartet');
      await waiting.getByRole('link', { name: t('ledger.toApprovals'), exact: true }).click();
      await expect(page.getByRole('heading', { level: 1, name: t('approvals.title') })).toBeVisible();
      const withdrawButton = card(page, second).getByRole('button', { name: t('approvals.withdrawLabel', { number: second }), exact: true });
      // Centred: at 360 px "if needed" may leave it under the bottom navigation.
      await expect(page.getByText(t('approvals.entryLoading'), { exact: true })).toHaveCount(0);
      await withdrawButton.evaluate((el) => el.scrollIntoView({ block: 'center' }));
      await vos.check('Freigaben, Zurückziehen beim eigenen Antrag');
      await withdrawButton.click();
      const withdraw = page.getByRole('dialog', { name: t('approvals.withdrawTitle') });
      await withdraw.getByRole('button', { name: t('approvals.withdraw'), exact: true }).click();
      await expect(withdraw).toBeHidden();
      await expect(status(page, t('approvals.withdrawDone'))).toBeVisible();
      await expect(card(page, second).getByText(t('approvals.stateName.WITHDRAWN'), { exact: true })).toBeVisible();
      expect((await entryOf(page, account, year, second))?.reversed_by_id).toBeNull();

      // 7. Anna switches it off again; the question says open approvals stay.
      await page.goto('/settings');
      const again = page.getByRole('region', { name: t('settings.fourEyes.title'), exact: true });
      await again.getByRole('button', { name: t('settings.fourEyes.turnOff'), exact: true }).click();
      const off = page.getByRole('dialog', { name: t('settings.fourEyes.offTitle') });
      await expect(off.getByText(t('settings.fourEyes.offText'), { exact: true })).toBeVisible();
      await off.getByRole('button', { name: t('settings.fourEyes.turnOff'), exact: true }).click();
      await expect(off).toBeHidden();
      await expect(status(page, t('settings.fourEyes.offDone'))).toBeVisible();
      await expect(again.getByRole('button', { name: t('settings.fourEyes.turnOn'), exact: true })).toBeVisible();
    } finally {
      await signInAs(page, info);
      await switchOff(page);
    }
  });
});
