import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { pageFetch } from '../../src/fetch.ts';
import { accountLabel, BANK, bookIt, input, openMenuEntry, plain, slot, status, t } from '../finanzen/steps.ts';
import { accountId, FOUR_EYES, OLE, pastYears, show, signIn, signInAs, statementField, STATEMENT, closeButton, VERA } from './years.ts';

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
  // Under the lock of last year first, as the other flows here, then FOUR_EYES.
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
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
        // Anna sets up: the notice that deciding needs the right to read (2026.11.72), until "Verstanden".
        const readNotice = page.locator('[data-read-notice]');
        await expect(readNotice.getByText(t('approvals.readNotice.title'), { exact: true })).toBeVisible();
        await show(readNotice);
        await vos.check('Freigaben, Hinweis Leserecht für Einrichtende');
        await readNotice.getByRole('button', { name: t('approvals.readNotice.ok'), exact: true }).click();
        await expect(readNotice).toHaveCount(0);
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
    }),
  );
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

/** Counts the till accountId today with exactly its balance (cents in 10-euro notes) and waits for the page "Gezählt". */
async function countTill(page: Page, accountId: string, tens: number): Promise<void> {
  await page.goto(`/count?account=${encodeURIComponent(accountId)}`);
  await expect(page.getByRole('heading', { level: 1, name: t('count.title') })).toBeVisible();
  await page.locator('#count-1000').fill(String(tens));
  await page.getByRole('button', { name: t('count.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('count.doneTitle') })).toBeVisible();
}

/** Whether the account with code is there and active (GET /api/accounts, reading only). */
async function boxState(page: Page, code: string): Promise<{ id: string; active: boolean } | undefined> {
  const r = await pageFetch(page, 'GET', '/api/accounts');
  expect(r.status, 'reading the accounts').toBe(200);
  return (JSON.parse(r.text) as { accounts: { id: string; code: string; active: boolean }[] }).accounts.find((a) => a.code === code);
}

// Opening and closing an event cash box with four eyes (F4d-viii): Anna
// asks to open one, Ole (finanzen.bestaetigen) confirms; Anna counts it
// and asks to close it, counts it again, so Ole's confirmation fails
// with cash_box_changed; she withdraws, asks anew from the cash book and
// Ole confirms: the box is inactive. Under the lock of last year first,
// as "Abschluss mit Freigabe" (a closing asked meanwhile would be an
// approval too), then FOUR_EYES; the code is the one the dialog
// suggests, the first free F<n>.
test('Festkasse mit Freigabe', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  await signIn(page);
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
      try {
        await fourEyesOff(page, info);
        await fourEyesOn(page);

        // 1. Anna asks to open: the dialog names the second person, nothing is created.
        await page.goto('/accounts');
        await expect(page.getByRole('heading', { level: 1, name: t('accounts.title') })).toBeVisible();
        await page.getByRole('button', { name: t('festkasse.open'), exact: true }).click();
        const dialog = page.getByRole('dialog', { name: t('festkasse.title') });
        const hint = dialog.getByText(t('festkasse.fourEyes', notice), { exact: true });
        await expect(hint).toBeVisible();
        // The start of the dialog (scrollTop 0) with the hint, before the fields push it out of sight at 360 px.
        await dialog.evaluate((d) => {
          for (const el of [d, ...d.querySelectorAll('*')]) if (el.scrollTop > 0) el.scrollTop = 0;
        });
        await expect(hint).toBeInViewport();
        await vos.check('Festkasse öffnen, Anfang mit Vier-Augen');
        const code = await dialog.getByLabel(t('accounts.form.code'), { exact: true }).inputValue();
        const name = `Freigabefest ${n}`;
        await dialog.getByLabel(t('festkasse.name'), { exact: true }).fill(name);
        await dialog.getByLabel(t('festkasse.from'), { exact: true }).selectOption({ label: accountLabel(BANK) });
        await dialog.getByLabel(t('festkasse.amount'), { exact: true }).fill('20');
        const requestOpen = dialog.getByRole('button', { name: t('festkasse.request'), exact: true });
        await reachable(dialog, requestOpen);
        await vos.check('Festkasse öffnen mit Vier-Augen');
        await requestOpen.click();
        await expect(dialog).toBeHidden();
        const asked = status(page, t('festkasse.requested', { code, ...notice }));
        await expect(asked).toBeVisible();
        await expect(asked.getByRole('link', { name: t('festkasse.toApprovals'), exact: true })).toBeVisible();
        expect(await boxState(page, code), 'no cash box yet').toBeUndefined();
        await show(asked);
        await vos.check('Festkasse öffnen beantragt');

        // 2. Her own card: no "Bestätigen".
        await asked.getByRole('link', { name: t('festkasse.toApprovals'), exact: true }).click();
        const openTitle = t('approvals.openCashBox.title', { code });
        const own = openCard(page, openTitle);
        await expect(own.getByText(t('approvals.openCashBox.mineText', notice), { exact: true })).toBeVisible();
        await expect(own.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: openTitle }), exact: true })).toHaveCount(0);
        await show(own);
        await vos.check('Freigaben, eigenes Öffnen einer Festkasse');

        // 3. Ole confirms what he sees: the box is there.
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const openIt = openCard(page, openTitle);
        expect(plain((await openIt.textContent()) ?? '')).toContain(`${t('approvals.openCashBox.name')}${name}`);
        const confirmOpen = openIt.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: openTitle }), exact: true });
        await expect(confirmOpen).toBeVisible();
        await show(openIt);
        await vos.check('Freigaben, Festkasse öffnen');
        await confirmOpen.click();
        const openDialog = page.getByRole('dialog', { name: t('approvals.openCashBox.confirmTitle', { code }) });
        const openButton = openDialog.getByRole('button', { name: t('approvals.openCashBox.confirmButton'), exact: true });
        await reachable(openDialog, openButton);
        await openButton.click();
        await expect(openDialog).toBeHidden();
        await expect(status(page, t('approvals.openCashBox.confirmDone', { code }))).toBeVisible();

        // 4. Anna counts the box and asks to close it: it stays active.
        await signInAs(page, info);
        const box = await boxState(page, code);
        expect(box?.active, 'cash box opened').toBe(true);
        await countTill(page, box!.id, 2);
        await page.getByRole('button', { name: t('closeBox.button'), exact: true }).click();
        const closeDialog = page.getByRole('dialog', { name: t('closeBox.title', { code }) });
        await expect(closeDialog.getByText(t('closeBox.fourEyes', notice), { exact: true })).toBeVisible();
        const requestClose = closeDialog.getByRole('button', { name: t('closeBox.request'), exact: true });
        await expect(requestClose).toBeEnabled();
        await reachable(closeDialog, requestClose);
        await vos.check('Kasse schließen mit Vier-Augen');
        await requestClose.click();
        await expect(closeDialog).toBeHidden();
        const closeAsked = status(page, t('closeBox.requested', { code, ...notice }));
        await expect(closeAsked).toBeVisible();
        await expect(closeAsked.getByRole('link', { name: t('closeBox.toApprovals'), exact: true })).toBeVisible();
        expect((await boxState(page, code))?.active, 'still open').toBe(true);

        // 5. A new count changes the box: Ole's confirmation fails and the approval stays open.
        await countTill(page, box!.id, 2);
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const closeTitle = t('approvals.closeCashBox.title', { code });
        const closeIt = openCard(page, closeTitle);
        const closeId = (await pendingOf(page)).find((a) => a.action === 'CLOSE_CASH_BOX')!.id;
        // The refusal is the point of this step.
        vos.expectAnswer(`/api/approvals/${closeId}/confirm`, 409);
        await show(closeIt);
        await vos.check('Freigaben, Kasse schließen');
        await closeIt.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: closeTitle }), exact: true }).click();
        const closeConfirm = page.getByRole('dialog', { name: t('approvals.closeCashBox.confirmTitle', { code }) });
        await closeConfirm.getByRole('button', { name: t('approvals.closeCashBox.confirmButton'), exact: true }).click();
        const changed = page.getByRole('alert').filter({ hasText: t('error.code.cash_box_changed_approvalCloseBox') });
        await expect(changed).toBeVisible();
        await show(changed);
        await vos.check('Freigaben, Kasse hat sich geändert');
        expect((await pendingOf(page)).some((a) => a.action === 'CLOSE_CASH_BOX'), 'still open').toBe(true);

        // 6. Anna withdraws and asks anew from the cash book of the box; Ole confirms.
        await signInAs(page, info);
        await page.goto('/approvals');
        const ownClose = openCard(page, closeTitle);
        await ownClose.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.withdraw'), title: closeTitle }), exact: true }).click();
        const withdraw = page.getByRole('dialog', { name: t('approvals.closeCashBox.withdrawTitle') });
        await withdraw.getByRole('button', { name: t('approvals.withdraw'), exact: true }).click();
        await expect(status(page, t('approvals.closeCashBox.withdrawDone'))).toBeVisible();
        await page.goto(`/?account=${encodeURIComponent(box!.id)}`);
        await page.getByText(t('closeBox.section'), { exact: true }).click();
        await page.getByRole('button', { name: t('closeBox.button'), exact: true }).click();
        const again = page.getByRole('dialog', { name: t('closeBox.title', { code }) });
        await again.getByRole('button', { name: t('closeBox.request'), exact: true }).click();
        await expect(again).toBeHidden();
        await expect(status(page, t('closeBox.requested', { code, ...notice }))).toBeVisible();
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        await openCard(page, closeTitle).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: closeTitle }), exact: true }).click();
        const finalConfirm = page.getByRole('dialog', { name: t('approvals.closeCashBox.confirmTitle', { code }) });
        await finalConfirm.getByRole('button', { name: t('approvals.closeCashBox.confirmButton'), exact: true }).click();
        await expect(finalConfirm).toBeHidden();
        await expect(status(page, t('approvals.closeCashBox.confirmDone', { code }))).toBeVisible();
        await signInAs(page, info);
        expect((await boxState(page, code))?.active, 'cash box closed').toBe(false);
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

/** Scrolls the dialog to its start, where the note of four eyes stands, and checks the note is in sight. */
async function atStart(dialog: Locator, hint: Locator): Promise<void> {
  await expect(hint).toBeVisible();
  await dialog.evaluate((d) => {
    for (const el of [d, ...d.querySelectorAll('*')]) if (el.scrollTop > 0) el.scrollTop = 0;
  });
  await expect(hint).toBeInViewport();
}

// Changes of an account with four eyes (F4d-vi): Anna asks to deactivate a
// cash box; an entry on it before Ole confirms makes his confirmation fail
// with account_changed, so he declines. Anna asks to create a bank account,
// Ole confirms; she asks to deactivate the box again, Ole confirms. The box
// is created through the API before four eyes goes on. Locks as
// "Festkasse mit Freigabe": last year first, then FOUR_EYES.
test('Kontoänderungen mit Freigabe', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  const box = `D${n}`;
  const bank = `E${n}`;
  await signIn(page);
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
      try {
        await fourEyesOff(page, info);
        const made = await pageFetch(page, 'POST', '/api/accounts', { code: box, name: `Kasse Freigabe ${n}`, kind: 'CASH', cash_mode: 'LEDGER' });
        expect(made.status, 'creating the cash box').toBe(201);
        const boxId = (JSON.parse(made.text) as { id: string }).id;
        await fourEyesOn(page);

        // 1. Anna asks to deactivate the box: the note stands at the start, the button is no red one.
        await page.goto('/accounts');
        await page.getByRole('button', { name: t('accounts.editLabel', { code: box }), exact: true }).click();
        await page.getByRole('dialog', { name: t('accounts.form.editTitle', { code: box }) }).getByRole('button', { name: t('action.deactivate'), exact: true }).click();
        const ask = page.getByRole('dialog', { name: t('accountChange.deactivateTitle', { code: box }) });
        await atStart(ask, ask.getByText(t('accountChange.hint.deactivate', notice), { exact: true }));
        await vos.check('Deaktivieren beantragen');
        await ask.getByRole('button', { name: t('accountChange.request.deactivate'), exact: true }).click();
        await expect(ask).toBeHidden();
        await expect(status(page, t('accountChange.requested.ACTIVE', { code: box, ...notice }))).toBeVisible();
        expect((await boxState(page, box))?.active, 'still active').toBe(true);

        // 2. Her own card: "ja → nein", no "Bestätigen".
        await page.goto('/approvals');
        const offTitle = t('accountChange.card.title', { code: box, field: t('accountChange.card.field.ACTIVE') });
        const own = openCard(page, offTitle);
        expect(plain((await own.textContent()) ?? '')).toContain(`${t('accountChange.card.active')}${t('accountChange.card.change', { before: t('accountChange.card.yes'), after: t('accountChange.card.no') })}`);
        await expect(own.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: offTitle }), exact: true })).toHaveCount(0);
        await show(own);
        await vos.check('Freigaben, eigene Kontoänderung');

        // 3. Money goes into the box: Ole's confirmation fails, he declines.
        const kId = await accountId(page, BANK.code);
        const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Berlin' }).format(new Date());
        const moved = await pageFetch(page, 'POST', '/api/entries', { kind: 'TRANSFER', account_id: kId, to_account_id: boxId, booked_on: today, text: 'Wechselgeld Probe', amount_cents: 1000 });
        expect(moved.status, 'booking into the box').toBe(201);
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const foreign = openCard(page, offTitle);
        const offId = (await pendingOf(page)).find((a) => a.action === 'ACCOUNT_CHANGE')!.id;
        await show(foreign);
        await vos.check('Freigaben, Kontoänderung einer anderen Person');
        // The refusal is the point of this step.
        vos.expectAnswer(`/api/approvals/${offId}/confirm`, 409);
        await foreign.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: offTitle }), exact: true }).click();
        const confirmOff = page.getByRole('dialog', { name: t('accountChange.card.confirmTitle', { code: box }) });
        await confirmOff.getByRole('button', { name: t('accountChange.card.confirmButton'), exact: true }).click();
        const changed = page.getByRole('alert').filter({ hasText: t('error.code.account_changed_approvalAccount') });
        await expect(changed).toBeVisible();
        await show(changed);
        await vos.check('Freigaben, Konto hat sich geändert');
        await openCard(page, offTitle).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.decline'), title: offTitle }), exact: true }).click();
        const decline = page.getByRole('dialog', { name: t('accountChange.card.declineTitle') });
        await decline.getByRole('button', { name: t('approvals.decline'), exact: true }).click();
        await expect(status(page, t('accountChange.card.declineDone'))).toBeVisible();

        // 4. Anna asks for a new bank account; Ole confirms it.
        await signInAs(page, info);
        await page.goto('/accounts');
        await page.getByRole('button', { name: t('accounts.create'), exact: true }).click();
        const create = page.getByRole('dialog', { name: t('accounts.form.createTitle') });
        await atStart(create, create.getByText(t('accountChange.hint.create', notice), { exact: true }));
        await vos.check('Konto anlegen mit Vier-Augen');
        await create.getByLabel(t('accounts.form.code'), { exact: true }).fill(bank);
        await create.getByLabel(t('accounts.form.name'), { exact: true }).fill(`Tagesgeld ${n}`);
        await create.getByRole('radio', { name: t('accounts.kind.BANK'), exact: true }).check();
        const requestCreate = create.getByRole('button', { name: t('accountChange.request.create'), exact: true });
        await reachable(create, requestCreate);
        await vos.check('Konto anlegen mit Vier-Augen, Knöpfe');
        await requestCreate.click();
        await expect(create).toBeHidden();
        const asked = status(page, t('accountChange.requested.CREATE', { code: bank, ...notice }));
        await expect(asked).toBeVisible();
        await expect(asked.getByRole('link', { name: t('festkasse.toApprovals'), exact: true })).toBeVisible();
        expect(await boxState(page, bank), 'no account yet').toBeUndefined();
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const createTitle = t('accountChange.card.title', { code: bank, field: t('accountChange.card.field.CREATE') });
        await openCard(page, createTitle).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: createTitle }), exact: true }).click();
        const confirmCreate = page.getByRole('dialog', { name: t('accountChange.card.confirmTitle', { code: bank }) });
        await confirmCreate.getByRole('button', { name: t('accountChange.card.confirmButton'), exact: true }).click();
        await expect(status(page, t('accountChange.card.confirmDone', { code: bank }))).toBeVisible();

        // 5. Anna asks again to deactivate the box (the balance as it is now); Ole confirms.
        await signInAs(page, info);
        expect((await boxState(page, bank))?.active, 'account created').toBe(true);
        const again = await pageFetch(page, 'PATCH', `/api/accounts/${boxId}`, { active: false });
        expect(again.status, 'asking again to deactivate').toBe(202);
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        await openCard(page, offTitle).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title: offTitle }), exact: true }).click();
        const finalOff = page.getByRole('dialog', { name: t('accountChange.card.confirmTitle', { code: box }) });
        await finalOff.getByRole('button', { name: t('accountChange.card.confirmButton'), exact: true }).click();
        await expect(status(page, t('accountChange.card.confirmDone', { code: box }))).toBeVisible();
        await signInAs(page, info);
        expect((await boxState(page, box))?.active, 'box deactivated').toBe(false);
      } finally {
        await fourEyesOff(page, info);
      }
    }),
  );
});

/** A pattern for a text of key whose year is any year. */
function anyYear(key: string, values: Record<string, string>): RegExp {
  const text = t(key, { ...values, year: '§Y§' }).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return new RegExp(`^${text.replace('§Y§', '\\d{4}')}$`);
}

/** Photographs a dialog of an account under four eyes: its start with the note, then its end with the buttons; then cancels it. */
async function photograph(vos: Vos, dialog: Locator, hint: string, button: string, name: string): Promise<void> {
  await atStart(dialog, dialog.getByText(hint, { exact: true }));
  await vos.check(`${name}, Anfang`);
  const request = dialog.getByRole('button', { name: button, exact: true });
  await reachable(dialog, request);
  const cancel = dialog.getByRole('button', { name: t('action.cancel'), exact: true });
  await expect(cancel).toBeInViewport();
  await vos.check(`${name}, Knöpfe`);
  await cancel.click();
  await expect(dialog).toBeHidden();
}

// Every dialog of an account under four eyes at its start (the note) and
// its end (the buttons), for the photos at 360 px (UI review F4d-vi round
// 1): cash mode, opening balance, roles, deactivating and reactivating.
// Nothing is requested but the reactivation of an account deactivated
// before four eyes went on; fourEyesOff withdraws it. Same locks as above.
test('Kontodialoge mit Vier-Augen', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  const box = `G${n}`;
  const old = `H${n}`;
  await signIn(page);
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
      try {
        await fourEyesOff(page, info);
        for (const code of [box, old]) {
          const made = await pageFetch(page, 'POST', '/api/accounts', { code, name: `Kasse Dialog ${n}`, kind: 'CASH', cash_mode: 'LEDGER' });
          expect(made.status, `creating ${code}`).toBe(201);
        }
        const oldId = await accountId(page, old);
        const off = await pageFetch(page, 'PATCH', `/api/accounts/${oldId}`, { active: false });
        expect(off.status, 'deactivating the old box').toBe(200);
        await fourEyesOn(page);
        await page.goto('/accounts');

        // Cash mode, with a new name: "Speichern, Kassenart beantragen".
        await page.getByRole('button', { name: t('accounts.editLabel', { code: box }), exact: true }).click();
        const edit = page.getByRole('dialog', { name: t('accounts.form.editTitle', { code: box }) });
        await edit.getByLabel(t('accounts.form.name'), { exact: true }).fill(`Kasse Dialog ${n} neu`);
        await edit.getByRole('radio', { name: t('accounts.cashMode.OPEN_TILL'), exact: true }).check();
        await photograph(vos, edit, t('accountChange.hint.edit'), t('accountChange.request.saveAndRequest'), 'Kassenart beantragen');

        await page.getByRole('button', { name: anyYear('accounts.openingLabel', { code: box }) }).click();
        const opening = page.getByRole('dialog', { name: anyYear('accounts.form.openingTitle', { code: box }) });
        await opening.getByLabel(t('form.amount'), { exact: true }).fill('20');
        await photograph(vos, opening, t('accountChange.hint.opening', notice), t('accountChange.request.opening'), 'Anfangsbestand beantragen');

        await page.getByRole('button', { name: t('accounts.subCashAssignLabel', { code: box }), exact: true }).click();
        const roles = page.getByRole('dialog', { name: t('subCashDialog.title', { code: box }) });
        await photograph(vos, roles, t('accountChange.hint.subCash', notice), t('accountChange.request.subCash'), 'Rollen zuordnen beantragen');

        await page.getByRole('button', { name: t('accounts.editLabel', { code: box }), exact: true }).click();
        await page.getByRole('dialog', { name: t('accounts.form.editTitle', { code: box }) }).getByRole('button', { name: t('action.deactivate'), exact: true }).click();
        const deactivate = page.getByRole('dialog', { name: t('accountChange.deactivateTitle', { code: box }) });
        await expect(deactivate.getByText(t('accounts.deactivateTextFourEyes'), { exact: true })).toBeVisible();
        await photograph(vos, deactivate, t('accountChange.hint.deactivate', notice), t('accountChange.request.deactivate'), 'Deaktivieren beantragen');

        // Reactivating the old box is a request as well; the card says "nein → ja".
        await page.getByRole('button', { name: t('accounts.editLabel', { code: old }), exact: true }).click();
        await page.getByRole('dialog', { name: t('accounts.form.editTitle', { code: old }) }).getByRole('button', { name: t('action.reactivate'), exact: true }).click();
        const reactivate = page.getByRole('dialog', { name: t('accountChange.reactivateTitle', { code: old }) });
        await atStart(reactivate, reactivate.getByText(t('accountChange.hint.reactivate', notice), { exact: true }));
        await vos.check('Wieder aktivieren beantragen, Anfang');
        const requestOn = reactivate.getByRole('button', { name: t('accountChange.request.reactivate'), exact: true });
        await reachable(reactivate, requestOn);
        await vos.check('Wieder aktivieren beantragen, Knöpfe');
        await requestOn.click();
        await expect(reactivate).toBeHidden();
        await expect(status(page, t('accountChange.requested.REACTIVATE', { code: old, ...notice }))).toBeVisible();
        expect((await boxState(page, old))?.active, 'still inactive').toBe(false);
        await page.goto('/approvals');
        const onTitle = t('accountChange.card.title', { code: old, field: t('accountChange.card.field.REACTIVATE') });
        const own = openCard(page, onTitle);
        expect(plain((await own.textContent()) ?? '')).toContain(`${t('accountChange.card.active')}${t('accountChange.card.change', { before: t('accountChange.card.no'), after: t('accountChange.card.yes') })}`);
        await show(own);
        await vos.check('Freigaben, Wieder aktivieren');
      } finally {
        await fourEyesOff(page, info);
      }
    }),
  );
});

/** Counts the ledger box accountId with one 10-euro note and one 5-euro note and a reason; the note of four eyes stands right above "Zählung beantragen". */
async function countShort(page: Page, accountId: string): Promise<Locator> {
  await page.goto(`/count?account=${encodeURIComponent(accountId)}`);
  await expect(page.getByRole('heading', { level: 1, name: t('count.title') })).toBeVisible();
  await page.locator('#count-1000').fill('1');
  await page.locator('#count-500').fill('1');
  await page.getByLabel(t('count.reason'), { exact: true }).fill('Wechselgeld falsch herausgegeben');
  const category = page.getByLabel(t('form.category'), { exact: true });
  if (!(await category.inputValue())) await category.selectOption({ index: 1 });
  const request = page.getByRole('button', { name: t('countApproval.request'), exact: true });
  await expect(request).toBeVisible();
  await expect(page.getByRole('button', { name: t('count.save'), exact: true })).toHaveCount(0);
  return request;
}

/** Whether the middle of el is el itself on the screen, not the sticky bar or the menu over it. */
async function uncovered(el: Locator): Promise<boolean> {
  return el.evaluate((node) => {
    const r = node.getBoundingClientRect();
    return node.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
  });
}

/** The counts of accountId in the year of today (GET …/counts, reading only). */
async function countsOf(page: Page, accountId: string): Promise<{ diff_cents: number; entry: { doc_no: string } | null }[]> {
  const year = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Berlin', year: 'numeric' }).format(new Date());
  const r = await pageFetch(page, 'GET', `/api/accounts/${accountId}/counts?year=${year}`);
  expect(r.status, 'reading the counts').toBe(200);
  return (JSON.parse(r.text) as { counts: { diff_cents: number; entry: { doc_no: string } | null }[] }).counts;
}

// A count with a difference under four eyes (F4d-vii): Anna counts a
// ledger box short and asks; money moves before Ole confirms, so his
// confirmation fails with count_changed and he declines. Anna counts
// again and asks anew, Ole confirms in his own session: count and
// difference entry are in the cash book. The box gets its money through
// the API before four eyes goes on. Locks as "Festkasse mit Freigabe".
test('Zählung mit Differenz mit Freigabe', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  const box = `Z${n}`;
  await signIn(page);
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
      try {
        await fourEyesOff(page, info);
        const made = await pageFetch(page, 'POST', '/api/accounts', { code: box, name: `Kasse Zählung ${n}`, kind: 'CASH', cash_mode: 'LEDGER' });
        expect(made.status, 'creating the cash box').toBe(201);
        const boxId = (JSON.parse(made.text) as { id: string }).id;
        const kId = await accountId(page, BANK.code);
        const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Berlin' }).format(new Date());
        const moved = await pageFetch(page, 'POST', '/api/entries', { kind: 'TRANSFER', account_id: kId, to_account_id: boxId, booked_on: today, text: 'Wechselgeld Zählprobe', amount_cents: 2000 });
        expect(moved.status, 'booking into the box').toBe(201);
        await fourEyesOn(page);

        // 1. Anna counts 15 € of 20 €: the note right above "Zählung beantragen", nothing is saved.
        const request = await countShort(page, boxId);
        const hint = page.getByText(t('countApproval.hint', notice), { exact: true });
        await expect(hint).toBeVisible();
        // Note and button together in the picture, above the sticky result bar and the menu.
        await show(request);
        await expect(hint).toBeInViewport({ ratio: 1 });
        for (const el of [hint, request]) expect(await uncovered(el), 'not covered').toBe(true);
        await vos.check('Zählung mit Differenz, Hinweis und Knopf');
        await request.click();
        const asked = status(page, t('countApproval.requested', { code: box, ...notice }));
        await expect(asked).toBeVisible();
        await expect(asked.getByText(t('countApproval.notCounted'), { exact: true })).toBeVisible();
        await expect(asked.getByText(t('countApproval.keep'), { exact: true })).toBeVisible();
        await expect(asked.getByText(t('countApproval.next.sent'), { exact: true })).toBeVisible();
        await expect(asked.getByRole('link', { name: t('countApproval.toApprovals'), exact: true })).toBeVisible();
        await expect(page.getByRole('button', { name: t('count.printRecord'), exact: true })).toHaveCount(0);
        expect(await countsOf(page, boxId), 'no count yet').toEqual([]);
        await show(asked);
        await vos.check('Zählung mit Differenz beantragt');

        // 2. Her own card: no "Bestätigen".
        await asked.getByRole('link', { name: t('countApproval.toApprovals'), exact: true }).click();
        const title = t('countApproval.card.title', { code: box });
        const own = openCard(page, title);
        await expect(own.getByText(t('countApproval.card.mineText', notice), { exact: true })).toBeVisible();
        await expect(own.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true })).toHaveCount(0);
        await show(own);
        await vos.check('Freigaben, eigene Zählung mit Differenz');

        // 3. Money leaves the box before Ole confirms: his confirmation fails, he declines.
        const out = await pageFetch(page, 'POST', '/api/entries', { kind: 'TRANSFER', account_id: boxId, to_account_id: kId, booked_on: today, text: 'Einzahlung Zählprobe', amount_cents: 200 });
        expect(out.status, 'booking out of the box').toBe(201);
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const foreign = openCard(page, title);
        expect(plain((await foreign.textContent()) ?? '')).toContain(`${t('count.reason')}Wechselgeld falsch herausgegeben`);
        const confirmIt = foreign.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true });
        await expect(confirmIt).toBeVisible();
        await show(foreign);
        await vos.check('Freigaben, Zählung mit Differenz einer anderen Person');
        const countId = (await pendingOf(page)).find((a) => a.action === 'COUNT_DIFFERENCE')!.id;
        // The refusal is the point of this step.
        vos.expectAnswer(`/api/approvals/${countId}/confirm`, 409);
        await confirmIt.click();
        const confirm = page.getByRole('dialog', { name: t('countApproval.card.confirmTitle', { code: box }) });
        // The dialog shows the pieces to compare with the money right after the difference: its start, then its end with the buttons.
        const pieces = confirm.getByText(t('countApproval.card.pieces'), { exact: true });
        await atStart(confirm, confirm.getByText(t('countApproval.card.confirmText'), { exact: true }));
        await vos.check('Freigaben, Zählung bestätigen, Anfang');
        await pieces.scrollIntoViewIfNeeded();
        await expect(pieces).toBeVisible();
        const book = confirm.getByRole('button', { name: t('countApproval.card.confirmButton'), exact: true });
        await reachable(confirm, book);
        await expect(confirm.getByRole('link', { name: t('countApproval.card.dialogHelp') })).toBeVisible();
        await vos.check('Freigaben, Zählung bestätigen, Ende');
        await book.click();
        const changed = page.getByRole('alert').filter({ hasText: t('error.code.count_changed_approvalCount') });
        await expect(changed).toBeVisible();
        await show(changed);
        await vos.check('Freigaben, Zählung hat sich geändert');
        expect((await pendingOf(page)).some((a) => a.action === 'COUNT_DIFFERENCE'), 'still open').toBe(true);
        await openCard(page, title).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.decline'), title }), exact: true }).click();
        const decline = page.getByRole('dialog', { name: t('countApproval.card.declineTitle') });
        await decline.getByRole('button', { name: t('approvals.decline'), exact: true }).click();
        await expect(status(page, t('countApproval.card.declineDone'))).toBeVisible();

        // 4. Anna counts again and asks anew; Ole confirms in his own session.
        await signInAs(page, info);
        expect(await countsOf(page, boxId), 'declined: no count').toEqual([]);
        await (await countShort(page, boxId)).click();
        await expect(status(page, t('countApproval.requested', { code: box, ...notice }))).toBeVisible();
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        await openCard(page, title).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true }).click();
        const final = page.getByRole('dialog', { name: t('countApproval.card.confirmTitle', { code: box }) });
        await final.getByRole('button', { name: t('countApproval.card.confirmButton'), exact: true }).click();
        await expect(final).toBeHidden();
        await expect(status(page, t('countApproval.card.confirmDone', { code: box }))).toBeVisible();

        // 5. Count and difference entry are in the cash book, as Anna's.
        await signInAs(page, info);
        const counts = await countsOf(page, boxId);
        expect(counts.map((c) => c.diff_cents), 'one count with the shortfall').toEqual([-300]);
        await page.goto(`/?account=${encodeURIComponent(boxId)}`);
        await expect.poll(async () => (await page.locator('main').textContent()) ?? '').toContain(counts[0]!.entry!.doc_no);
        await expect(page.getByText(/Kassendifferenz Zählung/).first()).toBeVisible();
      } finally {
        await fourEyesOff(page, info);
      }
    }),
  );
});

/** The role for notifications as GET /api/settings shows it ("vorstand" for the default). */
async function notifyRole(page: Page): Promise<string> {
  const got = await pageFetch(page, 'GET', '/api/settings');
  expect(got.status, 'reading the settings').toBe(200);
  return (JSON.parse(got.text) as { notify_role: string }).notify_role;
}

/** Puts the settings as Anna with role as notify_role (the default as null), four_eyes as given; returns the answer. */
async function putRole(page: Page, role: string, fourEyes?: boolean) {
  const got = await pageFetch(page, 'GET', '/api/settings');
  const s = JSON.parse(got.text) as { small_business: boolean };
  return pageFetch(page, 'PUT', '/api/settings', { small_business: s.small_business, notify_role: role === 'vorstand' ? null : role, ...(fourEyes === undefined ? {} : { four_eyes: fourEyes }) });
}

// The role for notifications under four eyes (F4d-ix): Anna asks for the
// role "kasse" (a role of the test core) on "Einrichten"; meanwhile the
// role is set otherwise (four eyes off and on again through the API), so
// Ole's confirmation fails with setting_changed and he declines. Anna
// asks anew in the setup wizard, Ole confirms in his own session, and
// "Einrichten" shows the new role. At the end the role goes back to what it was, so that the
// other flows (the sentence about the message) run unchanged. Locks as
// "Festkasse mit Freigabe".
test('Rolle für Benachrichtigungen mit Freigabe', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  // The message about a request of the role names the current role (the test core takes every message).
  const roleNotice = { notice: t('settingChange.notice.sent') };
  await signIn(page);
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
      let before = 'vorstand';
      try {
        await fourEyesOff(page, info);
        before = await notifyRole(page);
        const start = before === 'kasse' ? 'trainer' : before;
        if (start !== before) expect((await putRole(page, start)).status, 'a role other than the new one').toBe(200);
        await fourEyesOn(page);

        // 1. Anna names another role: the note at the field, "Speichern und Rolle beantragen", not red.
        await page.goto('/settings');
        const form = page.getByRole('form', { name: t('settings.form.title') });
        const hint = form.getByText(t('settingChange.hint'), { exact: true });
        await expect(hint).toBeVisible();
        const role = form.getByLabel(t('settings.form.role'), { exact: true });
        await role.fill('kasse');
        const request = form.getByRole('button', { name: t('settingChange.request'), exact: true });
        await expect(request).toBeVisible();
        await expect(form.getByRole('button', { name: t('action.save'), exact: true })).toHaveCount(0);
        expect(await request.getAttribute('class'), 'not red').not.toContain('destructive');
        // Note and button together in the picture; centred on the note, the yes/no above stays clear of the top bar.
        await show(hint);
        for (const el of [hint, request]) await expect(el).toBeInViewport({ ratio: 1 });
        await vos.check('Einstellungen, Rolle beantragen');
        await request.click();
        const asked = status(page, t('settingChange.requested', roleNotice));
        await expect(asked).toBeVisible();
        await expect(asked.getByRole('link', { name: t('settingChange.toApprovals'), exact: true })).toBeVisible();
        // The message takes the focus, so it is in view above the form.
        await expect(asked).toBeFocused();
        await expect(asked).toBeInViewport();
        // The field shows the role in force again.
        await expect(role).toHaveValue(start === 'vorstand' ? '' : start);
        expect(await notifyRole(page), 'role unchanged').toBe(start);
        await show(asked);
        await vos.check('Einstellungen, Rolle beantragt');

        // 2. Her own card: old → new, no "Bestätigen".
        await asked.getByRole('link', { name: t('settingChange.toApprovals'), exact: true }).click();
        const title = t('settingChange.card.title');
        const change = (from: string) =>
          `${t('settingChange.card.role')}${t('settingChange.card.change', { before: from === 'vorstand' ? t('settingChange.card.default', { role: 'vorstand' }) : from, after: 'kasse' })}`;
        const own = openCard(page, title);
        await expect(own.getByText(t('settingChange.card.mineText', roleNotice), { exact: true })).toBeVisible();
        expect(plain((await own.textContent()) ?? '')).toContain(change(start));
        await expect(own.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true })).toHaveCount(0);
        await show(own);
        await vos.check('Freigaben, eigene Rolle für Benachrichtigungen');

        // 3. Meanwhile the role is set otherwise: four eyes off (Ole agrees), "trainer" or the default, on again.
        const off = await putRole(page, start, false);
        expect(off.status, 'asking to switch four eyes off').toBe(202);
        const offApproval = (JSON.parse(off.text) as { approval: Pending }).approval;
        await signInAs(page, info, OLE);
        const agreed = await pageFetch(page, 'POST', `/api/approvals/${offApproval.id}/confirm`, { confirm: true, payload_sha256: offApproval.payload_sha256 });
        expect(agreed.status, 'Ole agrees to switch it off').toBe(200);
        await signInAs(page, info);
        const other = start === 'trainer' ? 'vorstand' : 'trainer';
        expect((await putRole(page, other)).status, 'another role while four eyes is off').toBe(200);
        await fourEyesOn(page);

        // 4. Ole sees the request of another person, confirms, and is told it changed; he declines.
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const foreign = openCard(page, title);
        await expect(foreign.getByText(t('settingChange.card.what'), { exact: true })).toBeVisible();
        const confirmIt = foreign.getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true });
        await expect(confirmIt).toBeVisible();
        await show(foreign);
        await vos.check('Freigaben, Rolle für Benachrichtigungen einer anderen Person');
        const roleId = (await pendingOf(page)).find((a) => a.action === 'SETTING_CHANGE')!.id;
        // The refusal is the point of this step.
        vos.expectAnswer(`/api/approvals/${roleId}/confirm`, 409);
        await confirmIt.click();
        const confirm = page.getByRole('dialog', { name: t('settingChange.card.confirmTitle') });
        expect(plain((await confirm.textContent()) ?? '')).toContain(change(start));
        // The card said what is confirmed; the dialog does not say it twice.
        await expect(confirm.getByText(t('settingChange.card.what'), { exact: true })).toHaveCount(0);
        const take = confirm.getByRole('button', { name: t('settingChange.card.confirmButton'), exact: true });
        await reachable(confirm, take);
        await vos.check('Freigaben, Rolle bestätigen');
        await take.click();
        const changed = page.getByRole('alert').filter({ hasText: t('error.code.setting_changed_approvalSetting') });
        await expect(changed).toBeVisible();
        await show(changed);
        await vos.check('Freigaben, Rolle hat sich geändert');
        expect((await pendingOf(page)).some((a) => a.action === 'SETTING_CHANGE'), 'still open').toBe(true);
        await openCard(page, title).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.decline'), title }), exact: true }).click();
        const decline = page.getByRole('dialog', { name: t('settingChange.card.declineTitle') });
        await decline.getByRole('button', { name: t('approvals.decline'), exact: true }).click();
        await expect(status(page, t('settingChange.card.declineDone'))).toBeVisible();

        // 5. Anna asks anew in the setup wizard: the summary follows with the waiting message; Ole confirms
        // in his own session; "Einrichten" shows the new role.
        await signInAs(page, info);
        await page.goto('/setup?step=4');
        await expect(page.getByRole('heading', { level: 1, name: t('setup.settings.title'), exact: true })).toBeVisible();
        await page.getByRole('form', { name: t('settings.form.title') }).getByLabel(t('settings.form.role'), { exact: true }).fill('kasse');
        await page.getByRole('button', { name: t('action.next'), exact: true }).click();
        await expect(page.getByRole('heading', { level: 1, name: t('setup.summary.title'), exact: true })).toBeVisible();
        const wizardAsked = status(page, t('settingChange.requested', roleNotice));
        await expect(wizardAsked).toBeVisible();
        await expect(wizardAsked.getByText(t('settingChange.setupGoOn'), { exact: true })).toBeVisible();
        await expect(page.getByRole('button', { name: t('setup.finish'), exact: true })).toBeEnabled();
        await show(wizardAsked);
        await vos.check('Einrichtungs-Assistent, Rolle beantragt');
        expect((await pendingOf(page)).filter((a) => a.action === 'SETTING_CHANGE' && a.mine), 'asked anew').toHaveLength(1);
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        await openCard(page, title).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true }).click();
        const final = page.getByRole('dialog', { name: t('settingChange.card.confirmTitle') });
        await final.getByRole('button', { name: t('settingChange.card.confirmButton'), exact: true }).click();
        await expect(final).toBeHidden();
        await expect(status(page, t('settingChange.card.confirmDone'))).toBeVisible();
        await signInAs(page, info);
        await page.goto('/settings');
        await expect(page.getByRole('form', { name: t('settings.form.title') }).getByLabel(t('settings.form.role'), { exact: true })).toHaveValue('kasse');
      } finally {
        // Back as it was: fourEyesOff withdraws Anna's open requests first, an open SETTING_CHANGE of a
        // failed run among them (else the next run would end in 409 approval_pending), then four eyes
        // off, then the role of before at once.
        await fourEyesOff(page, info);
        expect((await putRole(page, before)).status, 'the role of before').toBe(200);
      }
    }),
  );
});

// 2026.11.72: deciding needs finanzen.lesen. Anna asks for a reversal and
// to switch four eyes off; Ole (lesen, bestaetigen) sees "Bestätigen" red
// only for the reversal; Vera (bestaetigen without lesen) gets the page
// of the missing right on every route, and a direct confirmation is 403
// read_required. Nothing is decided: fourEyesOff withdraws Anna's
// requests and switches off. Under the lock of last year first, then
// FOUR_EYES.
test('Freigaben ohne Leserecht', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  await signIn(page);
  const { open } = await pastYears(page);
  const year = open + 1;
  const account = await accountId(page, BANK.code);
  await withLock('finanzen-vorjahr-y1', () =>
    withLock(FOUR_EYES, async () => {
      try {
        await fourEyesOff(page, info);
        await fourEyesOn(page);
        const number = await income(page, `6${n},00`, `Leserecht-Probe ${n}`);
        await request(page, null, account, year, number, 'Doppelt erfasst');
        const got = await pageFetch(page, 'GET', '/api/settings');
        const settings = JSON.parse(got.text) as { small_business: boolean; notify_role: string };
        const asked = await pageFetch(page, 'PUT', '/api/settings', {
          small_business: settings.small_business,
          notify_role: settings.notify_role === 'vorstand' ? null : settings.notify_role,
          four_eyes: false,
        });
        expect(asked.status, 'asking to switch four eyes off').toBe(202);
        const reversal = (await pendingOf(page)).find((a) => a.action === 'REVERSE');
        expect(reversal, 'the open reversal').toBeDefined();

        // 1. Ole: the dialog of switching off has the usual button, that of the reversal the red one.
        await signInAs(page, info, OLE);
        await page.goto('/approvals');
        const title = t('approvals.fourEyesOff.title');
        await openCard(page, title).getByRole('button', { name: t('approvals.decideLabel', { verb: t('approvals.confirm'), title }), exact: true }).click();
        const plainDialog = page.getByRole('dialog', { name: t('approvals.fourEyesOff.confirmTitle') });
        const plainButton = plainDialog.getByRole('button', { name: t('approvals.fourEyesOff.confirmButton'), exact: true });
        await expect(plainButton).toHaveClass(/bg-primary/);
        await reachable(plainDialog, plainButton);
        await vos.check('Freigaben, Dialog mit normalem Knopf');
        await plainDialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
        await expect(plainDialog).toBeHidden();
        await expect(page.getByText(t('approvals.entryLoading'), { exact: true })).toHaveCount(0);
        await card(page, number).getByRole('button', { name: t('approvals.confirmLabel', { number }), exact: true }).click();
        const redDialog = page.getByRole('dialog', { name: t('approvals.confirmTitle') });
        const redButton = redDialog.getByRole('button', { name: t('approvals.confirmButton'), exact: true });
        await expect(redButton).toHaveClass(/bg-destructive/);
        await reachable(redDialog, redButton);
        await vos.check('Freigaben, Dialog mit rotem Knopf (Storno)');
        await redDialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
        await expect(redDialog).toBeHidden();

        // 2. Vera: what waits, which right is missing, who gives it; nothing to decide.
        await signInAs(page, info, VERA);
        for (const path of ['/approvals', '/']) {
          await page.goto(path);
          const missing = page.locator('section[data-missing-read]');
          await expect(missing.getByRole('heading', { level: 1, name: t('missingRead.title'), exact: true })).toBeVisible();
          await expect(missing.locator('[data-missing-read="counts"]')).toHaveText(
            [t('missingRead.action.REVERSE_one', { count: 1 }), t('missingRead.action.FOUR_EYES_OFF_one', { count: 1 })].join(', '),
          );
          await expect(missing.getByText(t('missingRead.text', { right: t('missingRead.right') }), { exact: true })).toBeVisible();
          await expect(page.getByRole('button', { name: t('approvals.confirm'), exact: true })).toHaveCount(0);
          await expect(page.getByRole('button', { name: t('approvals.decline'), exact: true })).toHaveCount(0);
          await expect(missing.getByRole('link', { name: t('missingRead.toDesk'), exact: true })).toBeVisible();
        }
        await vos.check('Freigaben ohne Leserecht');
        vos.expectAnswer(`/api/approvals/${reversal!.id}/confirm`, 403);
        const refused = await pageFetch(page, 'POST', `/api/approvals/${reversal!.id}/confirm`, { confirm: true, payload_sha256: reversal!.payload_sha256 });
        expect(refused.status, 'Vera confirms directly').toBe(403);
        expect(JSON.parse(refused.text), 'the code').toEqual({ error: 'read_required' });
        await signInAs(page, info);
        expect((await entryOf(page, account, year, number))?.reversed_by_id, 'nothing reversed').toBeNull();
      } finally {
        await fourEyesOff(page, info);
      }
    }),
  );
});
