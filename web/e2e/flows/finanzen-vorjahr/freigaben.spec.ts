import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { pageFetch } from '../../src/fetch.ts';
import { accountLabel, BANK, bookIt, input, openMenuEntry, plain, slot, status, t } from '../finanzen/steps.ts';
import { accountId, FOUR_EYES, OLE, pastYears, show, signIn, signInAs, statementField, STATEMENT, closeButton } from './years.ts';

// Four eyes in the pass "Vorjahr" (own database): the switch holds for the
// whole treasury, so in the first pass it would disturb the flows storno,
// teilkasse and festkasse. Under the lock FOUR_EYES, which reverseExpense
// in uebertrag.spec.ts takes too. Since F4d-ii switching off is itself an
// approval: Anna asks, Ole (finanzen.bestaetigen) agrees. Each test makes
// sure it is off before and after (fourEyesOff), also when a step failed
// or an earlier run was cut off.

// The test core takes every notification (202), so the requests answer
// notified true and GET /api/me approval_notice true: the surface says
// who gets a message, never "Sag ihr Bescheid" (F4d-v).
const notice = { notice: t('approvalNotice.sent') };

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

interface Pending {
  id: string;
  action: string;
  payload_sha256: string;
  mine: boolean;
}

/** The open approvals the person signed in sees (GET /api/approvals?state=PENDING). */
async function pendingOf(page: Page): Promise<Pending[]> {
  const r = await pageFetch(page, 'GET', '/api/approvals?state=PENDING');
  expect(r.status, 'reading the open approvals').toBe(200);
  return (JSON.parse(r.text) as { approvals: Pending[] | null }).approvals ?? [];
}

/**
 * Leaves the treasury as the other flows expect it, through the API: Anna
 * withdraws her own open approvals (a failed step may leave one), and if
 * four eyes is on she asks to switch it off and Ole agrees, as the
 * surface would. PUT needs small_business, and the default role goes as
 * null (the test core does not know it as a role). Ends signed in as Anna.
 */
async function fourEyesOff(page: Page, info: TestInfo): Promise<void> {
  await signInAs(page, info);
  for (const a of (await pendingOf(page)).filter((x) => x.mine)) {
    const r = await pageFetch(page, 'POST', `/api/approvals/${a.id}/cancel`, { confirm: true });
    expect(r.status, `withdrawing ${a.action}`).toBe(200);
  }
  const got = await pageFetch(page, 'GET', '/api/settings');
  expect(got.status, 'reading the settings').toBe(200);
  const s = JSON.parse(got.text) as { small_business: boolean; notify_role: string; four_eyes: boolean };
  if (!s.four_eyes) return;
  const r = await pageFetch(page, 'PUT', '/api/settings', {
    small_business: s.small_business,
    notify_role: s.notify_role === 'vorstand' ? null : s.notify_role,
    four_eyes: false,
  });
  expect(r.status, 'asking to switch four eyes off').toBe(202);
  const { approval } = JSON.parse(r.text) as { approval: Pending };
  await signInAs(page, info, OLE);
  const ok = await pageFetch(page, 'POST', `/api/approvals/${approval.id}/confirm`, { confirm: true, payload_sha256: approval.payload_sha256 });
  expect(ok.status, 'Ole agrees to switch it off').toBe(200);
  await signInAs(page, info);
  const after = await pageFetch(page, 'GET', '/api/settings');
  expect((JSON.parse(after.text) as { four_eyes: boolean }).four_eyes, 'four eyes off').toBe(false);
}

/** Switches four eyes on through the API as Anna (keeping the other settings). */
async function fourEyesOn(page: Page): Promise<void> {
  const got = await pageFetch(page, 'GET', '/api/settings');
  const s = JSON.parse(got.text) as { small_business: boolean; notify_role: string };
  const r = await pageFetch(page, 'PUT', '/api/settings', {
    small_business: s.small_business,
    notify_role: s.notify_role === 'vorstand' ? null : s.notify_role,
    four_eyes: true,
  });
  expect(r.status, 'switching four eyes on').toBe(200);
}

/** The open card of an approval other than a reversal on /approvals, by its heading. */
function openCard(page: Page, title: string) {
  const open = page.locator('section').filter({ has: page.getByRole('heading', { level: 2, name: t('approvals.open'), exact: true }) });
  return open.getByRole('listitem').filter({ has: page.getByRole('heading', { level: 3, name: title, exact: true }) });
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
  await expect(dialog.getByText(t('reverse.fourEyes', notice), { exact: true })).toBeVisible();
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
  await expect(status(page, t('reverse.requested', { number, ...notice }))).toBeVisible();
}

/** Scrolls button into view inside dialog and checks it is there: at 360 px the buttons of a long question must stay in reach. */
async function reachable(dialog: Locator, button: Locator): Promise<void> {
  await button.scrollIntoViewIfNeeded();
  const [box, inner] = [await dialog.boundingBox(), await button.boundingBox()];
  expect(box && inner && inner.y >= box.y && inner.y + inner.height <= box.y + box.height, 'button inside the dialog').toBe(true);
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
      await fourEyesOff(page, info);
      // 1. Anna switches four eyes on under "Einrichten".
      await page.goto('/settings');
      const box = page.getByRole('region', { name: t('settings.fourEyes.title'), exact: true });
      await expect(box.getByText(t('settings.fourEyes.warning'), { exact: true })).toBeVisible();
      await box.getByRole('button', { name: t('settings.fourEyes.turnOn'), exact: true }).click();
      // The question says the consequence itself; switching on needs the tick first.
      const ask = page.getByRole('dialog', { name: t('settings.fourEyes.onTitle') });
      await expect(ask.getByText(t('settings.fourEyes.onConsequence'), { exact: true })).toBeVisible();
      const switchOn = ask.getByRole('button', { name: t('settings.fourEyes.onConfirm'), exact: true });
      await expect(switchOn).toBeDisabled();
      await ask.getByLabel(t('settings.fourEyes.onUnderstood'), { exact: true }).check();
      await expect(switchOn).toBeEnabled();
      await reachable(ask, switchOn);
      await vos.check('Einrichten, Einschalten mit Häkchen');
      await switchOn.click();
      await expect(ask).toBeHidden();
      await expect(status(page, t('settings.fourEyes.onDone'))).toBeVisible();
      await expect(box.getByRole('button', { name: t('settings.fourEyes.turnOff'), exact: true })).toBeVisible();
      await box.scrollIntoViewIfNeeded();
      await vos.check('Einrichten, Vier-Augen eingeschaltet');

      // 2. She books and asks for the reversal: nothing is reversed yet.
      const number = await income(page, `4${n},00`, `Freigabe-Probe ${n}`);
      await request(page, vos, account, year, number, 'Betrag falsch erfasst');
      // The test core took the notification: the message says who gets one, and so will every page after it.
      const me = await pageFetch(page, 'GET', '/api/me');
      expect((JSON.parse(me.text) as { approval_notice?: boolean }).approval_notice, 'approval_notice').toBe(true);
      await expect(page.getByText(t('ledger.mark.pending'), { exact: true }).first()).toBeVisible();
      // One line with the link "Zu den Freigaben": the message; the count waits until it is gone.
      await expect(page.getByText(t('ledger.waiting_one', { count: 1 }), { exact: true })).toHaveCount(0);
      await expect(page.getByRole('link', { name: t('ledger.toApprovals'), exact: true })).toHaveCount(1);
      await expect(page.getByRole('link', { name: t('ledger.toApprovalLabel', { number }), exact: true })).toBeVisible();
      expect((await entryOf(page, account, year, number))?.reversed_by_id).toBeNull();
      // At 360 px the message with "Zu den Freigaben" is above the fold after the dialog closed.
      await status(page, t('reverse.requested', { number, ...notice })).scrollIntoViewIfNeeded();
      await vos.check('Kassenbuch, Storno wartet auf Freigabe');

      // 3. On "Freigaben" her own: no "Bestätigen".
      await status(page, t('reverse.requested', { number, ...notice })).getByRole('link', { name: t('reverse.toApprovals'), exact: true }).click();
      await expect(page.getByRole('heading', { level: 1, name: t('approvals.title') })).toBeVisible();
      const mine = card(page, number);
      await expect(mine.getByText(t('approvals.mine'), { exact: true })).toBeVisible();
      await expect(mine.getByText(t('approvals.mineText', notice), { exact: true })).toBeVisible();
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

      // 7. Anna asks to switch it off: the question says a second person must agree; the card waits instead of the button.
      await page.goto('/settings');
      const again = page.getByRole('region', { name: t('settings.fourEyes.title'), exact: true });
      await again.getByRole('button', { name: t('settings.fourEyes.turnOff'), exact: true }).click();
      const off = page.getByRole('dialog', { name: t('settings.fourEyes.offTitle') });
      await expect(off.getByText(t('settings.fourEyes.offText', notice), { exact: true })).toBeVisible();
      await off.getByRole('button', { name: t('settings.fourEyes.requestOff'), exact: true }).click();
      await expect(off).toBeHidden();
      await expect(status(page, t('settings.fourEyes.offRequested', notice))).toBeVisible();
      const waitingOff = again.getByText(t('settings.fourEyes.waiting', notice), { exact: true });
      await expect(waitingOff).toBeVisible();
      await expect(again.getByRole('button', { name: t('settings.fourEyes.turnOff'), exact: true })).toHaveCount(0);
      await expect(again.getByText(t('settings.fourEyes.on'), { exact: true })).toBeVisible();
      await show(waitingOff);
      await vos.check('Einrichten, Ausschalten beantragt');

      // 8. Ole agrees on "Freigaben"; Anna finds it off.
      await signInAs(page, info, OLE);
      await page.goto('/approvals');
      const title = t('approvals.fourEyesOff.title');
      const offCard = openCard(page, title);
      const agree = offCard.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true });
      await expect(agree).toBeVisible();
      await expect(offCard.getByText(t('approvals.fourEyesOff.what'), { exact: true })).toBeVisible();
      await show(offCard);
      await vos.check('Freigaben, Vier-Augen ausschalten');
      await agree.click();
      const agreeDialog = page.getByRole('dialog', { name: t('approvals.fourEyesOff.confirmTitle') });
      const agreeButton = agreeDialog.getByRole('button', { name: t('approvals.fourEyesOff.confirmButton'), exact: true });
      await reachable(agreeDialog, agreeButton);
      await vos.check('Freigaben, Ausschalten bestätigen');
      await agreeButton.click();
      await expect(agreeDialog).toBeHidden();
      await expect(status(page, t('approvals.fourEyesOff.confirmDone'))).toBeVisible();
      await signInAs(page, info);
      await page.goto('/settings');
      await expect(page.getByRole('region', { name: t('settings.fourEyes.title'), exact: true }).getByRole('button', { name: t('settings.fourEyes.turnOn'), exact: true })).toBeVisible();
    } finally {
      await fourEyesOff(page, info);
    }
  });
});

// The closing of last year with four eyes: Anna asks for it on /closing,
// the year stays open; Ole sees the card with year, statements and
// corrections and declines, so the pass keeps its years (a confirmed
// closing is covered by the tests of the module). Under the lock of last
// year first, as uebertrag.spec.ts, then FOUR_EYES.
test('Abschluss mit Freigabe', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  await signIn(page);
  const { open } = await pastYears(page);
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
      try {
        await fourEyesOff(page, info);
        await fourEyesOn(page);

        // 1. Anna asks for the closing: the dialog names the second person, the page says it waits.
        await page.goto(`/closing?year=${open}`);
        await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year: open }) })).toBeVisible();
        await statementField(page, open).fill(STATEMENT.open);
        await expect(page.getByText(t('closing.bank.match'), { exact: true })).toBeVisible();
        await closeButton(page, open).click();
        const dialog = page.getByRole('dialog', { name: t('closing.close.confirmTitle', { year: open }) });
        await expect(dialog.getByText(t('closing.close.fourEyes', notice), { exact: true })).toBeVisible();
        await dialog.getByRole('button', { name: t('closing.close.request', { year: open }), exact: true }).click();
        await expect(dialog).toBeHidden();
        const asked = status(page, t('closing.close.requested', { year: open, ...notice }));
        await expect(asked).toBeVisible();
        await expect(asked.getByRole('link', { name: t('closing.close.toApprovals'), exact: true })).toBeVisible();
        await expect(page.getByText(t('closing.stateOpen', { year: open }), { exact: true })).toBeVisible();
        await show(asked);
        await vos.check(`Jahr ${open}, Abschluss beantragt`);

        // 2. Ole sees what he would confirm and declines.
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const title = t('approvals.closeYear.title', { year: open });
        const card = openCard(page, title);
        await expect(card).toHaveCount(1);
        const text = plain((await card.textContent()) ?? '');
        expect(text).toContain(`${t('approvals.closeYear.statements')}1`);
        await expect(card.getByText(t('approvals.closeYear.what', { year: open }), { exact: true })).toBeVisible();
        await show(card);
        await vos.check('Freigaben, Jahresabschluss');
        // The question before confirming lists every statement; its buttons stay in reach. Ole cancels it here.
        await card.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true }).click();
        const confirm = page.getByRole('dialog', { name: t('approvals.closeYear.confirmTitle', { year: open }) });
        await reachable(confirm, confirm.getByRole('button', { name: t('approvals.closeYear.confirmButton'), exact: true }));
        await vos.check('Freigaben, Jahresabschluss bestätigen');
        await confirm.getByRole('button', { name: t('action.cancel'), exact: true }).click();
        await expect(confirm).toBeHidden();
        await card.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.decline'), title }), exact: true }).click();
        const decline = page.getByRole('dialog', { name: t('approvals.closeYear.declineTitle') });
        await decline.getByRole('button', { name: t('approvals.decline'), exact: true }).click();
        await expect(decline).toBeHidden();
        await expect(status(page, t('approvals.closeYear.declineDone'))).toBeVisible();
      } finally {
        await fourEyesOff(page, info);
      }
    }),
  );
});

// An approval of a kind this surface does not know yet (a newer server):
// the card says so and offers no "Bestätigen". The list is a fixed answer
// (page.route, nothing reaches the server), so no lock is needed.
test('Unbekannte Freigabe', async ({ page, vos }) => {
  await signIn(page);
  const day = 24 * 60 * 60 * 1000;
  const approval = {
    id: '00000000-0000-4000-8000-00000000f4d2',
    action: 'OPEN_CASH',
    object_id: 'x',
    payload: { action: 'OPEN_CASH' },
    payload_sha256: '0'.repeat(64),
    state: 'PENDING',
    requested_at: new Date(Date.now() - day).toISOString(),
    expires_at: new Date(Date.now() + 6 * day).toISOString(),
    decided_at: null,
    mine: false,
  };
  await page.route('**/api/approvals', (route) => route.fulfill({ json: { approvals: [approval] } }));
  await page.goto('/approvals');
  const unknown = openCard(page, t('approvals.unknown.title'));
  await expect(unknown).toHaveCount(1);
  await expect(unknown.getByText(t('approvals.unknown.text'), { exact: true })).toBeVisible();
  await expect(unknown.getByText('OPEN_CASH', { exact: true })).toBeVisible();
  await expect(unknown.getByText(t('approvals.unknown.othersDecide'), { exact: true })).toBeVisible();
  await expect(unknown.getByRole('button')).toHaveCount(0);
  await show(unknown);
  await vos.check('Freigaben, unbekannte Freigabe');
});
