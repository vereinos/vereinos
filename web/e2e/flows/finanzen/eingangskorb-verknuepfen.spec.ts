import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { env } from '../../src/env.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day as today } from '../../src/i18n.ts';
import { accountLabel, BANK, bookIt, expectHelp, input, kind, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// Linking and the guided reversal of the ledger inbox (F8-iii-b) with the
// source "spenden" of the test core (core/cmd/vos-testcore/ledger.go).
// POST /testcore/ledger/advance of the test core appends the rows of this
// project's slot: step 1 G (to be changed), R (to be reversed), L (the
// amount of a booking by hand near its day) and S (the amount of one 20
// days later, found only by searching); step 2 the new revision of G and
// the reversal of R. The first test books G and R as proposed, books L
// and S by hand, links L through "Schon gebucht?" and S through the
// search – the first try of S answers entry_linked (fulfilled by the
// flow: the four projects share one database, and nothing else would
// link the same entry meanwhile). The second test reverses G and books
// its new revision, reverses R and links its reversal. Four eyes is off
// in the shared database: waiting for an approval is checked in vitest
// (inbox-link.test.tsx). Calls of the test core go from the runner
// (page.request), every fetch of the inbox under the lock finanzen-inbox
// (one fetch at a time). On a phone each dialog and step is shot with its
// hint and with its buttons. The sentence that a first link fixes the
// cutoff shows only while nothing of a source is booked or linked; spenden
// is fixed early by any project, so the question is shown once more for
// "ehrenamt", whose cutoff nobody fixes (eingangskorb.spec.ts): a payout
// booked by hand today is found by the search, asked and cancelled, then
// reversed (firstLinkQuestion says why). Removing a link (F8-ii-e): the
// first test removes the link of L and links it again under the lock, so
// nothing after it sees L moved; step 2 also brings a second revision of
// L, so the second test shows the reason instead of the button and
// ignores that revision ("ändert nichts", the amount is the same).

test.describe.configure({ mode: 'serial' });

const LINK_HELP = 'finanzen-eingangskorb-verknuepfen';

/** The texts and amounts of the rows of slot s, as the test core makes them (LedgerMatchText, LedgerMatchCents). */
const rowText = (s: number, row: string) => `Spenden-Abgleich ${String.fromCharCode(65 + s)}${row}`;
const rowCents = (s: number, row: string) => 50_000 + 1_000 * ('GRLS'.indexOf(row) + 1) + 10 * s + 3;
const euro = (cents: number) => `${Math.floor(cents / 100)},${String(cents % 100).padStart(2, '0')}`;
/** The text of the booking by hand for row of slot s. */
const byHand = (s: number, row: string) => `Abgleich von Hand ${row} ${s}`;

/** iso moved by days. */
function addDays(iso: string, days: number): string {
  const [y, m, d] = iso.split('-').map(Number) as [number, number, number];
  return new Date(Date.UTC(y, m - 1, d + days)).toISOString().slice(0, 10);
}

/** The row of the list with text; a string matches the first revision only, not "… neu" or "… Storno". */
const row = (page: Page, text: string | RegExp) =>
  page.locator('[data-inbox-list] a').filter({ hasText: typeof text === 'string' ? new RegExp(`${text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?! neu| Storno)`) : text });
const sourceCard = (page: Page, module: string) => page.locator(`[data-inbox-source="${module}"]`);

/**
 * As in eingangskorb.spec.ts: a phone shot shows one screen, so it scrolls
 * there – to the middle, clear of the bar at the bottom –; a desktop shot
 * the page from the top.
 */
async function checkAt(vos: { check: (name: string) => Promise<void> }, info: TestInfo, locator: Locator, name: string): Promise<void> {
  if (info.project.use.hasTouch) await locator.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  else await locator.page().evaluate(() => window.scrollTo(0, 0));
  await vos.check(name);
}

/** Appends step of slot s to the feed of spenden (the test core, never the real core). */
async function advance(page: Page, s: number, step: 1 | 2): Promise<void> {
  const core = `http://localhost:${new URL(env.moduleURL).port}`;
  const r = await page.request.post(`${core}/testcore/ledger/advance`, { data: { slot: s, step } });
  expect(r.status()).toBe(200);
}

/** Opens the inbox filtered to spenden. */
async function toInbox(page: Page): Promise<void> {
  await openMenuEntry(page, 'nav.inbox');
  await expect(page.getByRole('heading', { level: 1, name: t('inbox.title'), exact: true })).toBeVisible();
}

/** Under the lock: connects spenden if no project did yet, advances the slot and fetches spenden. */
async function deliver(page: Page, s: number, step: 1 | 2): Promise<void> {
  await withLock('finanzen-inbox', async () => {
    await toInbox(page);
    if ((await sourceCard(page, 'spenden').count()) === 0) {
      if (!(await page.locator('[data-setup-wizard]').isVisible())) await page.getByRole('button', { name: t('inbox.connect'), exact: true }).first().click();
      await page.getByRole('radio', { name: 'Spenden', exact: true }).check();
      for (let i = 0; i < 2; i++) await page.getByRole('button', { name: t('action.next'), exact: true }).click();
      await page.getByRole('button', { name: t('inbox.wizard.connect'), exact: true }).click();
      await expect(status(page, t('inbox.wizard.done', { name: 'Spenden' }))).toBeVisible();
    }
    await advance(page, s, step);
    const fetched = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/fetch');
    await sourceCard(page, 'spenden').getByRole('button', { name: t('inbox.sources.fetchLabel', { name: 'Spenden' }), exact: true }).click();
    await fetched;
    await expect(status(page, t('inbox.fetch.title'))).toBeVisible();
  });
  await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('spenden');
  await expect(page).toHaveURL(/\/inbox\?source=spenden$/);
}

/** Opens the proposal with text (as row) from the list of spenden. */
async function openRow(page: Page, text: string | RegExp): Promise<void> {
  await row(page, text).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inbox.entry.title'), exact: true })).toBeVisible();
}

/** Books the open proposal on the bank as proposed; back in the list. */
async function bookProposal(page: Page): Promise<void> {
  await input(page, 'inbox.book.account').selectOption({ label: accountLabel(BANK) });
  await page.getByRole('button', { name: t('inbox.book.submit'), exact: true }).click();
  const [head] = t('inbox.book.done', { docNo: '§' }).split('§');
  await expect(status(page, head!)).toBeVisible();
}

/** Books cents on day on the bank by hand with text (an income, out: an expense); next: from the page "Gebucht" of the booking before. */
async function bookByHand(page: Page, cents: number, day: string, text: string, next = false, out = false): Promise<void> {
  if (next) await page.getByRole('button', { name: t('book.next'), exact: true }).click();
  else await openMenuEntry(page, 'nav.book');
  if (out) await kind(page, 'OUT');
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.category').selectOption({ label: out ? 'Versicherungen' : 'Spenden' });
  await input(page, 'form.amount').fill(euro(cents));
  await input(page, 'form.day').fill(day);
  await input(page, 'form.text').fill(text);
  await bookIt(page);
}

/** The question before a link: hints first and its buttons (two shots on a phone), then "Verknüpfen"; back in the list with the number. */
async function confirmLink(page: Page, vos: { check: (name: string) => Promise<void> }, info: TestInfo, name: string): Promise<void> {
  const ask = page.getByRole('dialog', { name: t('inbox.link.askTitle') });
  const hints = ask.locator('[data-inbox-link-hints]');
  const [final] = t('inbox.link.final', { docNo: '§' }).split('§');
  await expect(hints).toContainText(final!.trim());
  await expectHelp(hints, 'verknuepfen', t('inbox.link.help'), LINK_HELP);
  await checkAt(vos, info, hints, `${name}, Hinweis`);
  const confirm = ask.getByRole('button', { name: t('inbox.link.confirm'), exact: true });
  await expect(ask.getByRole('button', { name: t('action.cancel'), exact: true })).toBeVisible();
  await checkAt(vos, info, confirm, `${name}, Knöpfe`);
  await confirm.click();
  const [head] = t('inbox.link.done', { docNo: '§' }).split('§');
  await expect(status(page, head!.trim())).toBeVisible();
  await expect(page).toHaveURL(/\/inbox\?source=spenden$/);
}

/**
 * The question before the first link of a source, with the sentence on the
 * cutoff: ehrenamt (connected and fetched here if no project did yet, as
 * eingangskorb.spec.ts does), its first payout of 240,00 €, the search
 * finds the payout booked by hand; asked, shot and cancelled under the
 * lock, so nothing of ehrenamt gets linked and no project sees it moved.
 * The booking by hand is made and reversed under the same lock: on January
 * 1st to 4th the test core puts both payouts on January 1st (never before
 * it), so any day of this year up to today lies within the DuplicateDays
 * (±3) of the payout, and the booking would show as a possible double
 * booking of ehrenamt to eingangskorb.spec.ts. A reversed entry is never a
 * candidate, so no other flow sees it on any day of the year.
 */
async function firstLinkQuestion(page: Page, vos: { check: (name: string) => Promise<void> }, info: TestInfo, n: number): Promise<void> {
  const text = byHand(n, 'E');
  await withLock('finanzen-inbox', async () => {
    const booked = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/entries' && r.request().method() === 'POST');
    await bookByHand(page, 24_000, today(), text, false, true);
    const entry = ((await (await booked).json()) as { entries: { id: string }[] }).entries[0]!.id;
    try {
      await linkQuestion(page, vos, info, text);
    } finally {
      const r = await pageFetch(page, 'POST', `/api/entries/${entry}/reverse`, { booked_on: today(), reason: `${text} zurück` });
      expect(r.status).toBe(201);
    }
  });
}

/** Connects and fetches ehrenamt if needed, finds the booking with text for its first payout, asks and cancels. */
async function linkQuestion(page: Page, vos: { check: (name: string) => Promise<void> }, info: TestInfo, text: string): Promise<void> {
  await toInbox(page);
  if ((await sourceCard(page, 'ehrenamt').count()) === 0) {
    if (!(await page.locator('[data-setup-wizard]').isVisible())) await page.getByRole('button', { name: t('inbox.connect'), exact: true }).first().click();
    await page.getByRole('radio', { name: 'Ehrenamt', exact: true }).check();
    for (let i = 0; i < 2; i++) await page.getByRole('button', { name: t('action.next'), exact: true }).click();
    await page.getByRole('button', { name: t('inbox.wizard.connect'), exact: true }).click();
    await expect(status(page, t('inbox.wizard.done', { name: 'Ehrenamt' }))).toBeVisible();
    const fetched = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/fetch');
    await sourceCard(page, 'ehrenamt').getByRole('button', { name: t('inbox.sources.fetchLabel', { name: 'Ehrenamt' }), exact: true }).click();
    await fetched;
    await expect(status(page, t('inbox.fetch.title'))).toBeVisible();
  }
  await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('ehrenamt');
  await expect(page).toHaveURL(/\/inbox\?source=ehrenamt$/);
  await openRow(page, 'Ehrenamtspauschale Sammelauszahlung 1');
  const section = page.locator('[data-inbox-link]');
  await section.getByRole('button', { name: t('inbox.link.search'), exact: true }).click();
  const search = page.getByRole('dialog', { name: t('inbox.link.searchTitle') });
  await search.getByLabel(t('inbox.link.text'), { exact: true }).fill(text);
  await search.getByRole('button', { name: t('inbox.link.find'), exact: true }).click();
  const hit = search.locator('[data-inbox-results] [data-inbox-candidate]').filter({ hasText: text });
  await hit.getByRole('button').click();
  const ask = page.getByRole('dialog', { name: t('inbox.link.askTitle') });
  const hints = ask.locator('[data-inbox-link-hints]');
  await expect(hints.getByText(t('inbox.link.cutoff'), { exact: true })).toBeVisible();
  await expect(hints.getByRole('link', { name: t('inbox.book.checkCutoff'), exact: true })).toHaveAttribute('href', /\/inbox#quelle-ehrenamt$/);
  await checkAt(vos, info, hints, 'Verknüpfen-Bestätigung vor der ersten Verknüpfung, Hinweis mit Stichtag');
  await checkAt(vos, info, ask.getByRole('button', { name: t('inbox.link.confirm'), exact: true }), 'Verknüpfen-Bestätigung vor der ersten Verknüpfung, Knöpfe');
  await ask.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(ask).toBeHidden();
  await expect(page.getByRole('button', { name: t('inbox.book.submit'), exact: true })).toBeVisible();
}

/**
 * Removes the link of L of slot n (the list filtered to spenden) and links
 * it again with the same booking by hand, under the lock finanzen-inbox:
 * the section with its button, the question (note first, then the
 * buttons, "Lösen" not red), the proposal open again with "Schon
 * gebucht?" offering the booking; then the list as before.
 */
async function unlinkAndLinkAgain(page: Page, vos: { check: (name: string) => Promise<void> }, info: TestInfo, n: number): Promise<void> {
  await withLock('finanzen-inbox', async () => {
    await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption('MATCHED');
    await openRow(page, rowText(n, 'L'));
    const unlink = page.locator('[data-inbox-unlink]');
    await expect(unlink.getByRole('heading', { level: 2, name: t('inbox.unlink.title'), exact: true })).toBeVisible();
    await expectHelp(unlink, 'loesen', t('inbox.unlink.help'), LINK_HELP);
    const open = unlink.getByRole('button', { name: t('inbox.unlink.open'), exact: true });
    await expect(open).toBeEnabled();
    await expect(unlink).toContainText(t('inbox.unlink.hint', { docNo: '§' }).split('§')[0]!.trim());
    await checkAt(vos, info, open, 'Verknüpfter Vorschlag mit Verknüpfung lösen');
    await open.click();
    const ask = page.getByRole('dialog', { name: t('inbox.unlink.askTitle') });
    const lead = ask.locator('[data-inbox-unlink-lead]');
    await expect(lead).toHaveText(t('inbox.unlink.lead'));
    await expect(ask).toContainText(t('inbox.unlink.ask', { docNo: '§' }).split('§')[0]!.trim());
    await expectHelp(ask, 'loesen', t('inbox.unlink.help'), LINK_HELP);
    await checkAt(vos, info, lead, 'Verknüpfung lösen, Rückfrage, Hinweis');
    const confirm = ask.getByRole('button', { name: t('inbox.unlink.confirm'), exact: true });
    await expect(ask.getByRole('button', { name: t('action.cancel'), exact: true })).toBeVisible();
    await checkAt(vos, info, confirm, 'Verknüpfung lösen, Rückfrage, Knöpfe');
    await confirm.click();
    const done = page.getByText(t('inbox.unlink.done'), { exact: true });
    await expect(done).toBeVisible();
    await expect(unlink).toHaveCount(0);
    const card = page.locator('[data-inbox-link] [data-inbox-candidate]').filter({ hasText: byHand(n, 'L') });
    await expect(card).toBeVisible();
    await expect(page.getByRole('button', { name: t('inbox.book.submit'), exact: true })).toBeVisible();
    await checkAt(vos, info, done, 'Nach dem Lösen, Vorschlag wieder offen');
    await card.getByRole('button').click();
    await page.getByRole('dialog', { name: t('inbox.link.askTitle') }).getByRole('button', { name: t('inbox.link.confirm'), exact: true }).click();
    await expect(status(page, t('inbox.link.done', { docNo: '§' }).split('§')[0]!.trim())).toBeVisible();
  });
  await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption('NEW');
  await expect(page).toHaveURL(/\/inbox\?source=spenden$/);
  await expect(row(page, rowText(n, 'L'))).toHaveCount(0);
}

test('Verknüpfen', async ({ page, vos }, info) => {
  const n = slot(info);
  await signIn(page, vos);
  await firstLinkQuestion(page, vos, info, n);
  await deliver(page, n, 1);

  // G and R are booked as proposed: the source changes or reverses them later.
  for (const r of ['G', 'R']) {
    await openRow(page, rowText(n, r));
    await bookProposal(page);
  }

  // L and S are booked by hand already: L near its day, S 20 days after it.
  await openRow(page, rowText(n, 'L'));
  const dayL = await input(page, 'inbox.book.day').inputValue();
  await page.goBack();
  await openRow(page, rowText(n, 'S'));
  const dayS = await input(page, 'inbox.book.day').inputValue();
  const handS = [addDays(dayS, 20), today()].sort()[0]!;
  await bookByHand(page, rowCents(n, 'L'), dayL, byHand(n, 'L'));
  await bookByHand(page, rowCents(n, 'S'), handS, byHand(n, 'S'), true);

  // L: "Schon gebucht?" shows the booking by hand above the form.
  await toInbox(page);
  await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('spenden');
  await openRow(page, rowText(n, 'L'));
  const section = page.locator('[data-inbox-link]');
  await expect(section.getByRole('heading', { level: 2, name: t('inbox.link.title'), exact: true })).toBeVisible();
  await expectHelp(section, 'verknuepfen', t('inbox.link.help'), LINK_HELP);
  const card = section.locator('[data-inbox-candidate]').filter({ hasText: byHand(n, 'L') });
  await expect(card).toBeVisible();
  await expect.poll(async () => plain((await card.textContent()) ?? '')).toContain(`${euro(rowCents(n, 'L'))} €`);
  await expect(card.getByRole('link', { name: /im Kassenbuch$/ })).toBeVisible();
  await expect(section.getByRole('button', { name: t('inbox.link.search'), exact: true })).toBeVisible();
  await checkAt(vos, info, section.getByText(t('inbox.link.intro'), { exact: true }), 'Schon gebucht? mit Kandidaten, Hinweis');
  await checkAt(vos, info, card.getByRole('button'), 'Schon gebucht? mit Kandidaten, Knöpfe');
  await card.getByRole('button').click();
  await confirmLink(page, vos, info, 'Verknüpfen-Bestätigung');
  await expect(row(page, rowText(n, 'L'))).toHaveCount(0);
  await unlinkAndLinkAgain(page, vos, info, n);

  // S: nothing near its day; the search finds the booking by hand.
  await openRow(page, rowText(n, 'S'));
  const proposalPath = new URL(page.url()).pathname;
  await expect(section.getByText(t('inbox.link.none'), { exact: true })).toBeVisible();
  await section.getByRole('button', { name: t('inbox.link.search'), exact: true }).click();
  const search = page.getByRole('dialog', { name: t('inbox.link.searchTitle') });
  const hint = search.locator('[data-inbox-search-hint]');
  await expect(hint).toContainText(plain(t('inbox.link.searchHint', { amount: '§' })).split('§')[0]!.trim());
  await expectHelp(hint, 'suche', t('inbox.link.help'), LINK_HELP);
  await expect(search.getByLabel(t('inbox.link.from'), { exact: true })).toHaveValue(addDays(dayS, -30));
  await expect(search.getByLabel(t('inbox.link.to'), { exact: true })).toHaveValue(addDays(dayS, 60));
  const hit = search.locator('[data-inbox-results] [data-inbox-candidate]').filter({ hasText: byHand(n, 'S') });
  await expect(hit).toBeVisible();
  await checkAt(vos, info, hint, 'Suchdialog, Hinweis');
  await checkAt(vos, info, hit.getByRole('button'), 'Suchdialog, Knöpfe');
  await search.getByLabel(t('inbox.link.text'), { exact: true }).fill('gibt es nicht');
  await search.getByRole('button', { name: t('inbox.link.find'), exact: true }).click();
  const empty = search.locator('[data-inbox-search-empty]');
  await expect(empty.getByText(t('inbox.link.emptyNext'), { exact: true })).toBeVisible();
  await checkAt(vos, info, empty, 'Suchdialog ohne Treffer mit nächstem Schritt');
  await search.getByLabel(t('inbox.link.text'), { exact: true }).fill(byHand(n, 'S'));
  await search.getByRole('button', { name: t('inbox.link.find'), exact: true }).click();
  await expect(hit).toBeVisible();

  // The first try answers entry_linked: the question closes, the page says why beside the cards and loads anew.
  const matchPath = `/api/inbox/${proposalPath.split('/').at(-1)}/match`;
  vos.expectAnswer(matchPath, 409);
  await page.route(`**${matchPath}`, (route) => route.fulfill({ status: 409, json: { error: 'entry_linked' } }), { times: 1 });
  await hit.getByRole('button').click();
  const reloaded = page.waitForResponse((r) => new URL(r.url()).pathname === proposalPath.replace('/inbox/', '/api/inbox/'));
  await page.getByRole('dialog', { name: t('inbox.link.askTitle') }).getByRole('button', { name: t('inbox.link.confirm'), exact: true }).click();
  const refused = section.getByRole('alert');
  await expect(refused).toHaveText(t('inbox.error.entry_linked'));
  await reloaded;
  await expect(page.getByRole('dialog', { name: t('inbox.link.askTitle') })).toBeHidden();
  await checkAt(vos, info, refused, 'Fehler entry_linked');
  await page.unroute(`**${matchPath}`);
  await section.getByRole('button', { name: t('inbox.link.search'), exact: true }).click();
  await expect(hit).toBeVisible();
  await hit.getByRole('button').click();
  await confirmLink(page, vos, info, 'Verknüpfen aus der Suche');
  await expect(row(page, rowText(n, 'S'))).toHaveCount(0);
});

test('Geführtes Storno', async ({ page, vos }, info) => {
  const n = slot(info);
  await signIn(page, vos);
  await deliver(page, n, 2);

  // L changed in the source while linked: the reason stands instead of the button, with the next step and a
  // link to the new revision under "Offen", whose page leads through the steps; that revision is ignored.
  await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption('MATCHED');
  await openRow(page, rowText(n, 'L'));
  const why = page.locator('[data-inbox-unlink] [data-inbox-unlink-why="newer_rev"]');
  await expect(why).toContainText(`${t('inbox.unlink.why.newer_rev')} ${t('inbox.unlink.next.newer_rev')}`);
  await expect(page.getByRole('button', { name: t('inbox.unlink.open'), exact: true })).toHaveCount(0);
  await expectHelp(why, 'geaendert', t('inbox.unlink.helpWhy.newer_rev'), LINK_HELP);
  const toNew = why.getByRole('link', { name: t('inbox.unlink.to.newer_rev'), exact: true });
  await expect(toNew).toHaveAttribute('href', /\/inbox\/\d+$/);
  await checkAt(vos, info, why, 'Verknüpfung lösen nicht möglich, Grund mit nächstem Schritt');
  await toNew.click();
  await expect(page.locator('[data-inbox-steps="changed"]')).toBeVisible();
  await page.goBack();
  await expect(why).toBeVisible();
  await page.goBack();
  await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption('NEW');
  await expect(page).toHaveURL(/\/inbox\?source=spenden$/);
  await openRow(page, `${rowText(n, 'L')} neu`);
  await page.getByRole('button', { name: t('inbox.ignore.open'), exact: true }).click();
  const ignore = page.getByRole('dialog', { name: t('inbox.ignore.title') });
  await ignore.getByRole('radio', { name: t('inbox.reason.no_change'), exact: true }).check();
  await ignore.getByRole('button', { name: t('inbox.ignore.submit'), exact: true }).click();
  await expect(status(page, t('inbox.ignore.done'))).toBeVisible();
  await expect(row(page, `${rowText(n, 'L')} neu`)).toHaveCount(0);

  // G changed in the source: step 1 reverses the booking, then the form books the new state.
  await openRow(page, `${rowText(n, 'G')} neu`);
  const steps = page.locator('[data-inbox-steps="changed"]');
  await expect(steps.getByRole('heading', { level: 2, name: t('inbox.steps.title.changed'), exact: true })).toBeVisible();
  await expectHelp(steps, 'geaendert', t('inbox.steps.help'), LINK_HELP);
  const one = steps.locator('[data-inbox-step="1"]');
  await expect(one).toHaveAttribute('data-state', 'open');
  await expect(steps.locator('[data-inbox-step="2"]')).toHaveAttribute('data-state', 'locked');
  await expect(page.getByRole('button', { name: t('inbox.book.submit'), exact: true })).toHaveCount(0);
  await expect(page.locator('[data-inbox-link]')).toHaveCount(0);
  await expect(page.getByRole('link', { name: t('inbox.steps.later'), exact: true })).toBeVisible();
  await checkAt(vos, info, steps.getByText(t('inbox.steps.intro.changed'), { exact: true }), 'Schritt 1, Storno nötig, Hinweis');
  await checkAt(vos, info, one.getByRole('button', { name: t('inbox.steps.reverse'), exact: true }), 'Schritt 1, Storno nötig, Knöpfe');
  await one.getByRole('button', { name: t('inbox.steps.reverse'), exact: true }).click();
  const reverse = page.getByRole('dialog', { name: /stornieren$/ });
  await expect(reverse.getByLabel(t('reverse.reason'), { exact: true })).toHaveValue(t('inbox.steps.reasonChanged', { source: 'Spenden' }));
  await checkAt(vos, info, reverse.getByRole('button', { name: t('reverse.submit'), exact: true }), 'Storno mit vorbelegtem Grund');
  await reverse.getByRole('button', { name: t('reverse.submit'), exact: true }).click();
  await expect(one).toHaveAttribute('data-state', 'done');
  await expect(steps.locator('[data-inbox-step="2"]')).toHaveAttribute('data-state', 'open');
  const [reversedHead] = t('inbox.steps.reversed', { docNo: '§' }).split('§');
  await expect(steps.getByRole('status').filter({ hasText: reversedHead!.trim() })).toBeVisible();
  const submit = page.getByRole('button', { name: t('inbox.book.submit'), exact: true });
  await expect(submit).toBeVisible();
  await checkAt(vos, info, steps.locator('[data-inbox-step="2"]'), 'Nach dem Storno, Schritt 2');
  await checkAt(vos, info, submit, 'Nach dem Storno, Formular Buchen');
  await bookProposal(page);
  await expect(row(page, `${rowText(n, 'G')} neu`)).toHaveCount(0);

  // R reversed in the source: step 1 reverses the booking, step 2 links the reversal.
  await openRow(page, `${rowText(n, 'R')} Storno`);
  const rev = page.locator('[data-inbox-steps="reversed"]');
  await expect(rev.getByRole('heading', { level: 2, name: t('inbox.steps.title.reversed'), exact: true })).toBeVisible();
  await expectHelp(rev, 'storno', t('inbox.steps.help'), LINK_HELP);
  await rev.locator('[data-inbox-step="1"]').getByRole('button', { name: t('inbox.steps.reverse'), exact: true }).click();
  const reverseR = page.getByRole('dialog', { name: /stornieren$/ });
  await expect(reverseR.getByLabel(t('reverse.reason'), { exact: true })).toHaveValue(t('inbox.steps.reasonReversed', { source: 'Spenden' }));
  await reverseR.getByRole('button', { name: t('reverse.submit'), exact: true }).click();
  const two = rev.locator('[data-inbox-step="2"]');
  await expect(two).toHaveAttribute('data-state', 'open');
  await expect(two.getByRole('heading', { level: 3, name: t('inbox.steps.linkTitle'), exact: true })).toBeVisible();
  const reversal = two.locator('[data-inbox-candidate]');
  await expect(reversal.getByRole('button')).toBeVisible();
  await expect(page.getByRole('button', { name: t('inbox.book.submit'), exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: t('inbox.ignore.open'), exact: true })).toBeVisible();
  const explained = two.locator('[data-inbox-step-link-text]');
  await expect(explained).toHaveText(t('inbox.steps.linkOpen', { docNo: (await reversal.getAttribute('data-inbox-candidate'))! }));
  await checkAt(vos, info, explained, 'Mit dem Storno verknüpfen, Hinweis mit Erklärung der zwei Stornos');
  await checkAt(vos, info, reversal.getByRole('button'), 'Mit dem Storno verknüpfen, Knöpfe');
  await reversal.getByRole('button').click();
  await confirmLink(page, vos, info, 'Storno verknüpfen');
  await expect(row(page, `${rowText(n, 'R')} Storno`)).toHaveCount(0);
});
