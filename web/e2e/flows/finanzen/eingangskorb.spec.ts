import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day as today } from '../../src/i18n.ts';
import { accountLabel, BANK, bookIt, expectHelp, expectMenuCurrent, input, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// The ledger inbox (F8-iii, F8-ii-b) with the made-up sources of the test
// core (core/cmd/vos-testcore/ledger.go): "spenden" with three entries per
// slot and one two years back, "beitraege" listed as not reachable and
// answering 503, "ehrenamt" with two entries nobody books. Each project
// first sees the empty state with the wizard (the list of connected
// sources emptied for this one view), then, under a lock and once for all,
// the sources are connected for real; each project fetches under the same
// lock and moves the cutoff of "ehrenamt" to December 31st and back
// (asked with the numbers each time; its cutoff never gets fixed, so every
// project sees the same), finds its two entries under "Ignoriert" before
// the cutoff and then under "Offen" again, where the page of one warns
// before the first booking of the source, books the first entry of its slot – after which
// the card of "spenden" says why its cutoff is fixed –, meets the double
// booking of the second (booked by hand before) and ignores it, finds the
// old entry under "Ignoriert" with the hint on the cutoff, takes back the
// ignore of its own entry and ignores it again; then the hint line on the
// overview and the cash book leads back. The four projects share one
// database: each takes the entries of its slot. On a phone a screenshot
// shows the screen only, so the flow scrolls to what it shows. "Stichtag
// der Testquelle spenden früher setzen" of the spec cannot run here: the
// entry two years back lies before every open year, and any project's
// booking fixes the cutoff of spenden for the others.

/** The text and amount of entry i (from 0) of slot s, as the test core makes them. */
const entryText = (s: number, i: number) => `Spenden-Tagessumme Sammelbox ${String.fromCharCode(65 + s)}${i + 1}`;
const entryCents = (s: number, i: number) => 10_000 * (i + 1) + 1_111 * (s + 1) + 7;
const euro = (cents: number) => `${Math.floor(cents / 100)},${String(cents % 100).padStart(2, '0')}`;

const INBOX_HELP = 'finanzen-eingangskorb';
const DECIDE_HELP = 'finanzen-eingangskorb-entscheiden';

/** The card of a source by its module. */
const sourceCard = (page: Page, module: string) => page.locator(`[data-inbox-source="${module}"]`);

/** The row of the list with text. */
const row = (page: Page, text: string) => page.locator('[data-inbox-list] a').filter({ hasText: text });

/**
 * Checks the page at locator: a phone shows one screen only, so it scrolls
 * there first; a desktop shot shows the whole page from the top (scrolled,
 * for example by a click further down, the fixed bar would stand in its
 * middle).
 */
async function checkAt(vos: { check: (name: string) => Promise<void> }, info: TestInfo, locator: Locator, name: string): Promise<void> {
  if (info.project.use.hasTouch) await locator.scrollIntoViewIfNeeded();
  else await locator.page().evaluate(() => window.scrollTo(0, 0));
  await vos.check(name);
}

/** A day as the page shows it (formatDay in German). */
const shown = (iso: string) => {
  const [y, m, d] = iso.split('-').map(Number) as [number, number, number];
  return new Intl.DateTimeFormat('de', { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(Date.UTC(y, m - 1, d)));
};

/**
 * Changes the cutoff of "ehrenamt" to day: the dialog with its hint first
 * and its buttons, the question with what it does (line), then the
 * result. name tells the shots apart.
 */
async function changeCutoff(page: Page, vos: { check: (name: string) => Promise<void> }, info: TestInfo, day: string, line: string, name: string): Promise<void> {
  await sourceCard(page, 'ehrenamt').getByRole('button', { name: t('inbox.cutoff.openLabel', { name: 'Ehrenamt' }), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('inbox.cutoff.title', { name: 'Ehrenamt' }) });
  const intro = dialog.getByText(t('inbox.cutoff.intro', { name: 'Ehrenamt' }), { exact: true });
  await expect(intro).toBeVisible();
  await expectHelp(dialog, 'stichtag', t('inbox.cutoff.help'), INBOX_HELP);
  await expect(dialog.getByText(t('inbox.cutoff.effect'), { exact: true })).toBeVisible();
  await dialog.getByLabel(t('inbox.cutoff.label'), { exact: true }).fill(day);
  await checkAt(vos, info, intro, `Stichtag ändern ${name}, Hinweis`);
  const next = dialog.getByRole('button', { name: t('inbox.cutoff.next'), exact: true });
  await checkAt(vos, info, next, `Stichtag ändern ${name}, Knöpfe`);
  const previewed = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/sources/ehrenamt/cutoff');
  await next.click();
  await previewed;
  const ask = page.getByRole('dialog', { name: t('inbox.cutoff.askTitle', { day: shown(day) }) });
  await expect(ask.getByText(line, { exact: true })).toBeVisible();
  await expect(ask.getByText(t('inbox.cutoff.askText', { name: 'Ehrenamt' }), { exact: true })).toBeVisible();
  const again = ask.getByText(t('inbox.cutoff.again', { name: 'Ehrenamt' }), { exact: true });
  await expect(again).toBeVisible();
  await checkAt(vos, info, again, `Rückfrage Stichtag ${name} mit Zahlen`);
  await ask.getByRole('button', { name: t('inbox.cutoff.confirm'), exact: true }).click();
  const done = status(page, t('inbox.cutoff.done', { name: 'Ehrenamt', day: shown(day) }));
  await expect(done).toBeVisible();
  await expect(done).toContainText(t('inbox.cutoff.doneFetch', { name: 'Ehrenamt' }));
  const fetchNow = done.getByRole('button', { name: t('inbox.sources.fetchLabel', { name: 'Ehrenamt' }), exact: true });
  await expect(fetchNow).toBeVisible();
  await checkAt(vos, info, done, `Stichtag ${name} geändert, mit Jetzt abholen`);
  await expect(sourceCard(page, 'ehrenamt').getByText(shown(day), { exact: true })).toBeVisible();
}

/** The two entries of ehrenamt in the list under state (NEW or IGNORED); the filters back to all afterwards. */
async function ehrenamtList(page: Page, vos: { check: (name: string) => Promise<void> }, info: TestInfo, state: 'NEW' | 'IGNORED', name: string): Promise<void> {
  const other = state === 'NEW' ? 'IGNORED' : 'NEW';
  const entries = row(page, 'Ehrenamtspauschale Sammelauszahlung');
  const listed = page.waitForResponse((r) => {
    const u = new URL(r.url());
    return u.pathname === '/api/inbox' && u.searchParams.get('source') === 'ehrenamt' && u.searchParams.get('state') === other;
  });
  await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('ehrenamt');
  await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption(other);
  await listed;
  await expect(page.locator('[data-inbox-list]').or(page.getByText(t('inbox.empty.noMatch'), { exact: true }))).toBeVisible();
  await expect(entries).toHaveCount(0);
  await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption(state);
  await expect(page).toHaveURL(state === 'NEW' ? /\/inbox\?source=ehrenamt$/ : /\/inbox\?source=ehrenamt&state=IGNORED$/);
  await expect(entries).toHaveCount(2);
  if (state === 'IGNORED') for (const e of await entries.all()) await expect(e).toContainText(t('inbox.reason.before_cutoff'));
  await checkAt(vos, info, entries.first(), name);
}

/** The cutoff of ehrenamt as the server has it. */
async function ehrenamtCutoff(page: Page): Promise<string> {
  const got = await pageFetch(page, 'GET', '/api/inbox/sources');
  expect(got.status, got.text).toBe(200);
  const cutoff = (JSON.parse(got.text) as { sources: { module: string; cutoff_on: string }[] }).sources.find((s) => s.module === 'ehrenamt')?.cutoff_on;
  if (!cutoff) throw new Error('ehrenamt is not connected');
  return cutoff;
}

/**
 * Runs steps, which change the cutoff of ehrenamt, and puts the cutoff
 * back to before when they stop with an error (in finally, still under the
 * lock). A failure of putting it back is reported beside the error of the
 * steps, never instead of it. Does not help when the test itself runs out
 * of time: then the page is gone before finally runs.
 */
async function restoringCutoff(page: Page, before: string, steps: () => Promise<void>): Promise<void> {
  let failed = true;
  try {
    await steps();
    failed = false;
  } finally {
    if (failed) {
      try {
        if ((await ehrenamtCutoff(page)) !== before) {
          const back = await pageFetch(page, 'POST', '/api/inbox/sources/ehrenamt/cutoff', { cutoff_on: before, preview: false });
          if (back.status !== 200) throw new Error(`${back.status} ${back.text}`);
        }
      } catch (e) {
        console.error(`the cutoff of ehrenamt could not be put back to ${before}:`, e);
      }
    }
  }
}

/** Back to the list of every source and state. */
async function allSources(page: Page): Promise<void> {
  await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption('NEW');
  await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('');
  await expect(page).toHaveURL(/\/inbox$/);
}

/** The wizard as a heading of its step. */
const wizardStep = (page: Page, key: string) => page.getByRole('heading', { level: 2, name: t(`inbox.wizard.${key}.title`), exact: true });

/** Connects module through the wizard if it is not connected yet, then fetches it with "Jetzt abholen" of the message. */
async function connect(page: Page, module: string, name: string): Promise<void> {
  if ((await sourceCard(page, module).count()) > 0) return;
  if (!(await wizardStep(page, 'source').isVisible())) await page.getByRole('button', { name: t('inbox.connect'), exact: true }).first().click();
  await expect(wizardStep(page, 'source')).toBeVisible();
  await page.getByRole('radio', { name, exact: true }).check();
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await expect(wizardStep(page, 'cutoff')).toBeVisible();
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await expect(wizardStep(page, 'check')).toBeVisible();
  await page.getByRole('button', { name: t('inbox.wizard.connect'), exact: true }).click();
  const done = status(page, t('inbox.wizard.done', { name }));
  await expect(done).toBeVisible();
  const fetched = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/fetch');
  await done.getByRole('button', { name: t('inbox.wizard.fetchNow'), exact: true }).click();
  await fetched;
  await expect(status(page, t('inbox.fetch.title'))).toBeVisible();
  await expect(sourceCard(page, module)).toBeVisible();
}

test('Eingangskorb', async ({ page, vos }, info) => {
  const n = slot(info);
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.inbox');
  await expect(page.getByRole('heading', { level: 1, name: t('inbox.title'), exact: true })).toBeVisible();
  await expectMenuCurrent(page, 'nav.inbox');
  await expectHelp(page.locator('header'), 'quellen', t('inbox.help'), INBOX_HELP);

  // The empty state as a treasury without a source shows it: only the
  // connected sources of this one answer are emptied, every source of the
  // core is offered. Nothing is sent from here ("Später", "Jetzt nicht").
  const real = JSON.parse((await pageFetch(page, 'GET', '/api/inbox/sources')).text) as {
    sources: { module: string; name: unknown; kinds: unknown; reachable: boolean | null }[];
    available: { module: string }[];
    cutoff_default: string;
  };
  const offered = [...real.available, ...real.sources.map((s) => ({ module: s.module, name: s.name, kinds: s.kinds, reachable: s.reachable ?? true }))];
  await page.route('**/api/inbox/sources', (route) => route.fulfill({ json: { ...real, sources: [], available: offered } }));
  await page.reload();
  await expect(wizardStep(page, 'source')).toBeVisible();
  await expect(page.getByRole('button', { name: t('inbox.wizard.later'), exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('inbox.wizard.notNow'), exact: true })).toBeVisible();
  await expect(page.getByText(t('inbox.wizard.source.unreachable'))).toBeVisible();
  await expect(page.getByText(t('inbox.subtitle'), { exact: true })).toBeVisible();
  await vos.check('Leerer Eingangskorb mit Assistent');
  await checkAt(vos, info, page.getByText(t('inbox.wizard.hint'), { exact: true }), 'Leerer Eingangskorb, Knöpfe des Assistenten');
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await expect(page.getByText(t('inbox.wizard.source.need'), { exact: true })).toBeVisible();
  await page.getByRole('radio', { name: 'Spenden', exact: true }).check();
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await expect(wizardStep(page, 'cutoff')).toBeFocused();
  await expect(page.getByLabel(t('inbox.wizard.cutoff.label'), { exact: true })).toHaveValue(real.cutoff_default);
  await expectHelp(page.locator('[data-setup-wizard]'), 'stichtag', t('inbox.wizard.cutoff.help'), INBOX_HELP);
  await expect(page.getByText(t('inbox.wizard.cutoff.fixed'), { exact: true })).toBeVisible();
  await vos.check('Assistent, Schritt Stichtag');
  await checkAt(vos, info, page.getByText(t('inbox.wizard.hint'), { exact: true }), 'Assistent, Schritt Stichtag mit Knöpfen');
  // "Später" keeps the source and the day; "Weitermachen" goes on there.
  await page.getByRole('button', { name: t('inbox.wizard.later'), exact: true }).click();
  const later = page.locator('[data-inbox-hint="later"]');
  await expect(later.getByText(t('inbox.later.textSource', { name: 'Spenden' }), { exact: true })).toBeVisible();
  await vos.check('Hinweis nach Später');
  await later.getByRole('button', { name: t('inbox.later.resume'), exact: true }).click();
  await expect(wizardStep(page, 'cutoff')).toBeVisible();
  await expect(page.getByLabel(t('inbox.wizard.cutoff.label'), { exact: true })).toHaveValue(real.cutoff_default);
  // "Jetzt nicht" hides the hint; the header keeps "Quelle anschließen".
  await page.getByRole('button', { name: t('inbox.wizard.notNow'), exact: true }).click();
  await expect(page.locator('[data-inbox-hint="line"]')).toHaveText(t('inbox.empty.line'));
  await expect(later).toHaveCount(0);
  await expect(page.locator('header').getByRole('button', { name: t('inbox.connect'), exact: true })).toBeVisible();
  await page.unroute('**/api/inbox/sources');
  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: t('inbox.title'), exact: true })).toBeVisible();

  // Connect once for all, then each project fetches in its turn: only one
  // fetch runs at a time (409 fetch_running otherwise).
  await withLock('finanzen-inbox', async () => {
    await page.reload();
    await expect(page.getByRole('heading', { level: 1, name: t('inbox.title'), exact: true })).toBeVisible();
    await connect(page, 'spenden', 'Spenden');
    await connect(page, 'beitraege', 'Beiträge');
    await connect(page, 'ehrenamt', 'Ehrenamt');
    const fetched = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/fetch');
    await page.getByRole('button', { name: t('inbox.fetchAll'), exact: true }).click();
    await fetched;
    await expect(status(page, t('inbox.fetch.title'))).toBeVisible();
    await expect(page.getByRole('button', { name: t('inbox.fetchAll'), exact: true })).toBeEnabled();
    await expect(status(page, t('inbox.fetch.error.unavailable', { name: 'Beiträge' }))).toBeVisible();

    // The cutoff of ehrenamt later and back: both of its entries leave the
    // list, then come back. Each project leaves it at January 1st; one that
    // stops in between puts it back as it found it, else the next project's
    // dialog would find the cutoff at December 31st already, send nothing
    // ("same day") and wait in vain, and eingangskorb-verknuepfen would
    // find no proposal of ehrenamt.
    const year = today().slice(0, 4);
    const before = await ehrenamtCutoff(page);
    await restoringCutoff(page, before, async () => {
      await changeCutoff(page, vos, info, `${year}-12-31`, t('inbox.cutoff.ignored_other', { count: 2 }), 'später');
      await ehrenamtList(page, vos, info, 'IGNORED', 'Ehrenamt nach Stichtag später, unter Ignoriert');
      await allSources(page);
      await changeCutoff(page, vos, info, `${year}-01-01`, t('inbox.cutoff.reopened_other', { count: 2 }), 'früher');
      await ehrenamtList(page, vos, info, 'NEW', 'Ehrenamt nach Stichtag früher, unter Offen');
    });

    // Nothing of ehrenamt is booked: the page of an entry says beforehand
    // that the first booking fixes the cutoff, with a link to the source.
    await row(page, 'Ehrenamtspauschale Sammelauszahlung 1').click();
    const first = page.locator('[data-inbox-first-booking]');
    await expect(first.getByText(t('inbox.link.cutoff'), { exact: true })).toBeVisible();
    await expect(first.getByRole('link', { name: t('inbox.book.checkCutoff'), exact: true })).toHaveAttribute('href', /\/inbox#quelle-ehrenamt$/);
    await expect(page.getByRole('button', { name: t('inbox.book.submit'), exact: true })).toBeEnabled();
    await checkAt(vos, info, first, 'Vorschlag mit Hinweis vor der ersten Buchung');
    await page.goBack();
    await allSources(page);
  });
  const fees = sourceCard(page, 'beitraege');
  await expect(fees.getByText(t('inbox.source.error.unavailable'), { exact: false })).toBeVisible();
  await expect(fees.getByText(t('inbox.source.todo.unavailable'), { exact: true })).toBeVisible();
  await expectHelp(fees, 'stoerungen', t('inbox.sources.help'), INBOX_HELP);
  await expect(sourceCard(page, 'spenden').getByText(t('inbox.source.error.unavailable'))).toHaveCount(0);
  await checkAt(vos, info, fees, 'Quellen, Beiträge nicht erreichbar');

  // The list of this slot: filtered to the source, the filters in the address.
  await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('spenden');
  await expect(page).toHaveURL(/\/inbox\?source=spenden$/);
  const [a, b] = [entryText(n, 0), entryText(n, 1)];
  await expect(row(page, a)).toBeVisible();
  await expect(row(page, b)).toBeVisible();
  await expect.poll(async () => plain((await row(page, a).textContent()) ?? '')).toContain(`+ ${euro(entryCents(n, 0))} €`);
  await page.reload();
  await expect(page.getByLabel(t('inbox.list.source'), { exact: true })).toHaveValue('spenden');
  await expect(row(page, a)).toBeVisible();
  await checkAt(vos, info, page.getByRole('heading', { level: 2, name: t('inbox.list.title'), exact: true }), 'Vorschläge, gefiltert nach Spenden');
  await checkAt(vos, info, row(page, b), 'Vorschläge, Liste');

  // Book the first entry of the slot with the suggestion.
  await row(page, a).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inbox.entry.title'), exact: true })).toBeVisible();
  await expectHelp(page.locator('header'), '', t('inbox.entry.help'), DECIDE_HELP);
  await expect(input(page, 'inbox.book.text')).toHaveValue(a);
  await expect(input(page, 'inbox.book.category')).not.toHaveValue('');
  await expect(page.getByText(t('inbox.entry.hintsText'), { exact: true })).toBeVisible();
  await input(page, 'inbox.book.account').selectOption({ label: accountLabel(BANK) });
  await vos.check('Vorschlag oben');
  await checkAt(vos, info, page.locator('[data-inbox-actions]'), 'Vorschlag unten mit Buchen und Ignorieren');
  await page.getByRole('button', { name: t('inbox.book.submit'), exact: true }).click();
  const [head] = t('inbox.book.done', { docNo: '§' }).split('§');
  await expect(status(page, head!)).toBeVisible();
  await expect(page).toHaveURL(/\/inbox\?source=spenden$/);
  await expect(row(page, a)).toHaveCount(0);

  // Booked once, the cutoff of spenden is fixed: the card says why.
  const donations = sourceCard(page, 'spenden');
  await expect(donations.getByText(t('inbox.cutoff.fixed'), { exact: true })).toBeVisible();
  await expect(donations.getByRole('button', { name: t('inbox.cutoff.openLabel', { name: 'Spenden' }) })).toHaveCount(0);
  await checkAt(vos, info, donations.getByText(t('inbox.cutoff.fixed'), { exact: true }), 'Quelle mit festem Stichtag');

  // The second entry was booked by hand already: booking it asks first.
  await row(page, b).click();
  const day = await input(page, 'inbox.book.day').inputValue();
  await openMenuEntry(page, 'nav.book');
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(euro(entryCents(n, 1)));
  await input(page, 'form.day').fill(day);
  await input(page, 'form.text').fill(`Spendenbox von Hand ${n}`);
  await bookIt(page);
  await openMenuEntry(page, 'nav.inbox');
  await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('spenden');
  await row(page, b).click();
  await expect(page.getByText(t('inbox.book.duplicateHint'), { exact: true })).toBeVisible();
  await input(page, 'inbox.book.account').selectOption({ label: accountLabel(BANK) });
  await page.getByRole('button', { name: t('inbox.book.submit'), exact: true }).click();
  const duplicate = page.getByRole('dialog', { name: t('inbox.duplicate.title') });
  await expect(duplicate).toBeVisible();
  await expect(duplicate.getByText(accountLabel(BANK), { exact: true }).first()).toBeVisible();
  await expect(duplicate.getByText(t('inbox.duplicate.text'), { exact: true })).toBeVisible();
  await expect(duplicate.getByText(`Spendenbox von Hand ${n}`, { exact: true })).toBeVisible();
  await expect(duplicate.getByRole('link', { name: /im Kassenbuch$/ }).first()).toBeVisible();
  await expectHelp(duplicate, 'doppelbuchung', t('inbox.duplicate.help'), DECIDE_HELP);
  await checkAt(vos, info, duplicate, 'Buchen, mögliche Doppelbuchung');
  await duplicate.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(duplicate).toBeHidden();

  // So it is ignored as booked by hand.
  await page.getByRole('button', { name: t('inbox.ignore.open'), exact: true }).click();
  const ignore = page.getByRole('dialog', { name: t('inbox.ignore.title') });
  await expect(ignore.getByRole('radio')).toHaveCount(4);
  for (const radio of await ignore.getByRole('radio').all()) await expect(radio).not.toBeChecked();
  await expect(ignore.getByRole('button', { name: t('inbox.ignore.submit'), exact: true })).toBeDisabled();
  await expect(ignore.getByText(t('inbox.ignore.final'), { exact: true })).toBeVisible();
  await expectHelp(ignore, 'ignorieren', t('inbox.ignore.help'), DECIDE_HELP);
  await checkAt(vos, info, ignore, 'Ignorieren ohne Vorauswahl');
  await ignore.getByRole('radio', { name: t('inbox.reason.booked_by_hand'), exact: true }).check();
  await expect(ignore.getByRole('button', { name: t('inbox.ignore.submit'), exact: true })).toBeEnabled();
  await ignore.getByRole('button', { name: t('inbox.ignore.submit'), exact: true }).click();
  await expect(status(page, t('inbox.ignore.done'))).toBeVisible();

  // Under "Ignoriert": the entry two years back before the cutoff, and the own one.
  await page.getByLabel(t('inbox.list.state'), { exact: true }).selectOption('IGNORED');
  await expect(page).toHaveURL(/\/inbox\?source=spenden&state=IGNORED$/);
  await expect(row(page, 'Spenden-Tagessumme Altbestand')).toContainText(t('inbox.reason.before_cutoff'));
  await expect(row(page, b)).toContainText(t('inbox.reason.booked_by_hand'));
  await checkAt(vos, info, row(page, b), 'Ignorierte Vorschläge');

  // The old entry says why it is not proposed: before the cutoff, which is fixed by now.
  await row(page, 'Spenden-Tagessumme Altbestand').click();
  const before = page.locator('[data-inbox-before-cutoff]');
  await expect(before.getByText(t('inbox.reopen.beforeCutoffFixed'), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('inbox.reopen.open'), exact: true })).toHaveCount(0);
  await expectHelp(before, 'stichtag', t('inbox.cutoff.help'), INBOX_HELP);
  await checkAt(vos, info, before, 'Vorschlag vor dem Stichtag mit Hinweis');
  await page.goBack();

  // The own ignore is taken back after a question, then ignored again.
  await row(page, b).click();
  const reopen = page.locator('[data-inbox-reopen]');
  await expect(reopen.getByText(t('inbox.reopen.hint'), { exact: true })).toBeVisible();
  await expectHelp(reopen, 'zuruecknehmen', t('inbox.reopen.help'), DECIDE_HELP);
  await checkAt(vos, info, reopen, 'Ignorierter Vorschlag mit Zurücknehmen');
  await reopen.getByRole('button', { name: t('inbox.reopen.open'), exact: true }).click();
  const ask = page.getByRole('dialog', { name: t('inbox.reopen.askTitle') });
  await expect(ask.getByText(t('inbox.reopen.ask'), { exact: true })).toBeVisible();
  await checkAt(vos, info, ask.getByText(t('inbox.reopen.ask'), { exact: true }), 'Zurücknehmen, Rückfrage');
  await ask.getByRole('button', { name: t('inbox.reopen.confirm'), exact: true }).click();
  await expect(status(page, t('inbox.reopen.done'))).toBeVisible();
  await expect(page.getByRole('button', { name: t('inbox.book.submit'), exact: true })).toBeVisible();
  await page.getByRole('button', { name: t('inbox.ignore.open'), exact: true }).click();
  const again = page.getByRole('dialog', { name: t('inbox.ignore.title') });
  await again.getByRole('radio', { name: t('inbox.reason.booked_by_hand'), exact: true }).check();
  await again.getByRole('button', { name: t('inbox.ignore.submit'), exact: true }).click();
  await expect(status(page, t('inbox.ignore.done'))).toBeVisible();

  // The third entry of the slot is still open: overview and cash book say so and lead here.
  for (const [key, name] of [
    ['nav.overview', 'Hinweiszeile auf der Übersicht'],
    ['nav.ledger', 'Hinweiszeile im Kassenbuch'],
  ] as const) {
    await openMenuEntry(page, key);
    const notice = page.locator('[data-inbox-notice]');
    await expect(notice).toBeVisible();
    await checkAt(vos, info, notice, name);
  }
  await page.locator('[data-inbox-notice]').getByRole('link', { name: t('inbox.notice.link'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inbox.title'), exact: true })).toBeVisible();
  await expectMenuCurrent(page, 'nav.inbox');
});
