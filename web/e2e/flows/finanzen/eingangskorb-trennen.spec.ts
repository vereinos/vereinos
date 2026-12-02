import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day } from '../../src/i18n.ts';
import { expectHelp, openMenuEntry, signIn, status, t } from './steps.ts';

// Disconnecting a source of the ledger inbox and connecting it again
// (F8-ii-d) with the test source "ehrenamt" of the test core, which no
// flow books or links (eingangskorb.spec.ts). Everything that changes it
// runs under the lock finanzen-inbox, and the finally block connects it
// again with the cutoff it had and fetches it: every other flow of the
// inbox, the reconciliation and the closing finds ehrenamt as before, also
// with four projects at once and on a second run. Under the lock: the card
// with "Quelle trennen"; the cards of sources that cannot be disconnected
// (booked; linked only) as the page shows them, from the real answer with
// those two marks set (page.route fulfils it, nothing is fetched through);
// the question with the number of the card, hint and buttons; a question
// whose number is one too many (the card answered with it) gets 409
// source_changed from the server and shows the real number, nothing
// disconnected; then disconnecting, the card "Getrennt seit …", its
// proposals under "Ignoriert" with "Quelle getrennt", the reconciliation
// of the year with ehrenamt "getrennt seit …" and the verdict saying why;
// last "Wieder anschließen" through the wizard at the cutoff with the
// cutoff so far, and fetching brings the proposals back under "Offen".

const HELP = 'finanzen-eingangskorb-trennen';
const NAME = 'Ehrenamt';

const sourceCard = (page: Page, module: string) => page.locator(`[data-inbox-source="${module}"]`);
const entries = (page: Page) => page.locator('[data-inbox-list] a').filter({ hasText: 'Ehrenamtspauschale Sammelauszahlung' });

interface Source {
  module: string;
  cutoff_on: string;
  cutoff_fixed: boolean;
  counts: Record<string, number> | null;
  disconnected_at: string | null;
}
interface Sources {
  sources: Source[];
  available: unknown[];
  cutoff_default: string;
}

/** A phone shot shows the screen centred on locator, a desktop shot the page from the top. */
async function checkAt(vos: { check: (name: string) => Promise<void> }, info: TestInfo, locator: Locator, name: string): Promise<void> {
  if (info.project.use.hasTouch) await locator.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  else await locator.page().evaluate(() => window.scrollTo(0, 0));
  await vos.check(name);
}

async function sources(page: Page): Promise<Sources> {
  const r = await pageFetch(page, 'GET', '/api/inbox/sources');
  expect(r.status, r.text).toBe(200);
  return JSON.parse(r.text) as Sources;
}

async function toInbox(page: Page): Promise<void> {
  await openMenuEntry(page, 'nav.inbox');
  await expect(page.getByRole('heading', { level: 1, name: t('inbox.title'), exact: true })).toBeVisible();
}

/** A plural text of the page: the e2e texts know no plural rules, so the key names its form (German). */
const counted = (key: string, count: number) => t(`${key}_${count === 1 ? 'one' : 'other'}`, { count });

/** Answers GET /api/inbox/sources with sources (nothing fetched through); reloads. */
async function showSources(page: Page, real: Sources, sources: Source[]): Promise<void> {
  await page.route('**/api/inbox/sources', (route) => (route.request().method() === 'GET' ? route.fulfill({ json: { ...real, sources } }) : route.fallback()));
  await page.reload();
  await expect(sourceCard(page, 'ehrenamt')).toBeVisible();
}

async function realSources(page: Page): Promise<void> {
  await page.unroute('**/api/inbox/sources');
  await page.reload();
  await expect(sourceCard(page, 'ehrenamt')).toBeVisible();
}

/** The reconciliation of year as the audit page shows it as it opens, waiting out a busy server (as pruefung.spec.ts). */
async function reconcile(page: Page, year: number): Promise<Locator> {
  const section = page.locator('#abstimmung');
  const reconciled = () => page.waitForResponse((r) => new URL(r.url()).pathname === `/api/years/${year}/audit/reconciliation`);
  for (let round = 0; round < 4; round++) {
    const first = reconciled();
    if (round === 0) {
      await openMenuEntry(page, 'nav.overview');
      await page.getByRole('link', { name: t('overview.audit', { year }), exact: true }).click();
    } else await section.getByRole('button', { name: t('reconciliation.again'), exact: true }).click();
    let response = await first;
    if (response.status() === 429) response = await reconciled();
    if (response.status() !== 429) {
      expect(response.status()).toBe(200);
      await expect(section.locator('[data-reconcile-source="ehrenamt"] [data-reconcile-state]')).toBeVisible();
      return section;
    }
    await page.waitForTimeout(Number(response.headers()['retry-after'] ?? '1') * 1_000);
  }
  throw new Error('the reconciliation stayed busy');
}

test('Quelle trennen und wieder anschließen', async ({ page, vos }, info) => {
  const year = Number(day().slice(0, 4));
  // The question with one too many: the server answers what it has.
  vos.expectAnswer('/api/inbox/sources/ehrenamt/disconnect', 409);
  // Another project reconciling at the same moment: the page waits.
  vos.expectAnswer(`/api/years/${year}/audit/reconciliation`, 429);
  await signIn(page, vos);

  await withLock('finanzen-inbox', async () => {
    await toInbox(page);
    let real = await sources(page);
    if (!real.sources.some((s) => s.module === 'ehrenamt')) {
      const connected = await pageFetch(page, 'POST', '/api/inbox/sources', { module: 'ehrenamt', cutoff_on: real.cutoff_default });
      expect(connected.status, connected.text).toBe(201);
      const fetched = await pageFetch(page, 'POST', '/api/inbox/fetch', { module: 'ehrenamt' });
      expect(fetched.status, fetched.text).toBe(200);
      real = await sources(page);
    }
    const before = real.sources.find((s) => s.module === 'ehrenamt')!;
    // Left disconnected by a run that broke off: put it back first.
    if (before.disconnected_at) await reconnect(page, before.cutoff_on);
    const cutoff = before.cutoff_on;
    try {
      await page.reload();
      const card = sourceCard(page, 'ehrenamt');
      const open = Number(await card.locator('[data-inbox-open]').textContent());
      const button = card.getByRole('button', { name: t('inbox.disconnect.openLabel', { name: NAME }), exact: true });
      await expect(button).toBeVisible();
      await checkAt(vos, info, button, 'Karte mit Quelle trennen');

      // Sources that cannot be disconnected say why and what to do next:
      // spenden booked, beitraege linked only – shown beside ehrenamt as
      // the page would show them, whether other flows connected them yet
      // or not.
      real = await sources(page);
      const volunteer = real.sources.find((s) => s.module === 'ehrenamt')!;
      const like = (module: string, de: string, en: string, counts: Record<string, number>): Source =>
        ({ ...volunteer, module, name: { de, en }, kinds: [], reachable: true, last_error: null, failing_since: null, failures: 0, cutoff_fixed: true, counts }) as Source;
      await showSources(page, real, [volunteer, like('spenden', 'Spenden', 'Donations', { BOOKED: 1, NEW: 1 }), like('beitraege', 'Beiträge', 'Fees', { MATCHED: 1 })]);
      const linked = sourceCard(page, 'beitraege').locator('[data-inbox-disconnect-blocked="linked"]');
      await expect(linked.getByText(t('inbox.disconnect.blocked'), { exact: true })).toBeVisible();
      await expect(linked.getByText(t('inbox.disconnect.blockedLinked'), { exact: true })).toBeVisible();
      await expect(linked.getByRole('link', { name: t('inbox.disconnect.toLinked'), exact: true })).toHaveAttribute('href', '/inbox?source=beitraege&state=MATCHED');
      await expectHelp(linked, 'nicht-moeglich', t('inbox.disconnect.whyNot'), HELP);
      await checkAt(vos, info, linked, 'Trennen geht nicht, nur verknüpft');
      const booked = sourceCard(page, 'spenden').locator('[data-inbox-disconnect-blocked="booked"]');
      await expect(booked.getByText(t('inbox.disconnect.blockedBooked'), { exact: true })).toBeVisible();
      await expect(sourceCard(page, 'spenden').getByRole('button', { name: t('inbox.disconnect.openLabel', { name: 'Spenden' }) })).toHaveCount(0);
      await checkAt(vos, info, booked, 'Trennen geht nicht, gebucht');

      // The question names the number of the card, with hint and buttons; cancelling changes nothing.
      await realSources(page);
      await card.getByRole('button', { name: t('inbox.disconnect.openLabel', { name: NAME }), exact: true }).click();
      const ask = page.getByRole('dialog', { name: t('inbox.disconnect.askTitle', { name: NAME }) });
      const asked = open === 0 ? t('inbox.disconnect.askNone') : counted('inbox.disconnect.ask', open);
      await expect(ask.getByText(asked, { exact: true })).toBeVisible();
      const after = ask.getByText(t('inbox.disconnect.after'), { exact: true });
      await expect(after).toBeVisible();
      await expectHelp(ask, 'trennen', t('inbox.disconnect.help'), HELP);
      await checkAt(vos, info, after, 'Rückfrage Trennen mit Zahl, Hinweis');
      const confirm = ask.getByRole('button', { name: t('inbox.disconnect.confirm'), exact: true });
      await expect(ask.getByRole('button', { name: t('action.cancel'), exact: true })).toBeVisible();
      await checkAt(vos, info, confirm, 'Rückfrage Trennen mit Zahl, Knöpfe');
      await ask.getByRole('button', { name: t('action.cancel'), exact: true }).click();
      await expect(ask).toBeHidden();

      // One too many on the card: the server refuses, the question shows its number.
      real = await sources(page);
      await showSources(
        page,
        real,
        real.sources.map((s) => (s.module === 'ehrenamt' ? { ...s, counts: { ...s.counts, NEW: open + 1 } } : s)),
      );
      await card.getByRole('button', { name: t('inbox.disconnect.openLabel', { name: NAME }), exact: true }).click();
      await expect(ask.getByText(counted('inbox.disconnect.ask', open + 1), { exact: true })).toBeVisible();
      const refused = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/sources/ehrenamt/disconnect');
      await confirm.click();
      expect((await refused).status()).toBe(409);
      const changed = ask.locator('[data-inbox-disconnect-changed]');
      await expect(changed).toHaveText(counted('inbox.disconnect.changed', open));
      await expect(ask.getByText(asked, { exact: true })).toBeVisible();
      await checkAt(vos, info, changed, 'Rückfrage Trennen, Zahl geändert');
      expect((await sources(page)).sources.find((s) => s.module === 'ehrenamt')!.disconnected_at).toBeNull();
      await page.unroute('**/api/inbox/sources');

      // Disconnecting with the number it shows now.
      const disconnected = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/sources/ehrenamt/disconnect');
      await confirm.click();
      expect((await disconnected).status()).toBe(200);
      await expect(status(page, t('inbox.disconnect.done', { name: NAME }))).toBeVisible();
      await expect(ask).toBeHidden();
      const since = card.locator('[data-inbox-disconnected-since]');
      await expect(since).toContainText(t('inbox.disconnected.since', { date: '' }).trim());
      await expect(card.getByText(t('inbox.disconnected.meaning'), { exact: true })).toBeVisible();
      await expect(card.getByRole('button', { name: t('inbox.sources.fetchLabel', { name: NAME }) })).toHaveCount(0);
      await expect(card.getByRole('button', { name: t('inbox.cutoff.openLabel', { name: NAME }) })).toHaveCount(0);
      const again = card.getByRole('button', { name: t('inbox.disconnected.reconnectLabel', { name: NAME }), exact: true });
      await expect(again).toBeVisible();
      await expectHelp(card, 'wieder-anschliessen', t('inbox.disconnected.help'), HELP);
      await checkAt(vos, info, again, 'Getrennte Quelle mit Wieder anschließen');

      // Its proposals under "Ignoriert", with the reason.
      await card.getByRole('link', { name: t('inbox.sources.showLabel', { name: NAME }), exact: true }).click();
      await expect(page).toHaveURL(/\/inbox\?source=ehrenamt&state=IGNORED$/);
      await expect(entries(page).filter({ hasText: t('inbox.reason.disconnected') })).toHaveCount(open);
      if (open > 0) await checkAt(vos, info, entries(page).first(), 'Vorschläge der getrennten Quelle unter Ignoriert');

      // The reconciliation: not asked, "getrennt seit …", the verdict says why.
      const section = await reconcile(page, year);
      const volunteers = section.locator('[data-reconcile-source="ehrenamt"]');
      await expect(volunteers.locator('[data-reconcile-state]')).toContainText(t('reconciliation.state.disconnected', { date: '' }).trim());
      await expect(volunteers.locator('[data-reconcile-todo]')).toContainText(t('reconciliation.todo.disconnected'));
      const verdict = section.locator('[data-reconcile-verdict]');
      await expect(verdict).not.toContainText('passen zusammen');
      // Only ehrenamt keeps it from "passt": its own sentence, not "did not answer"; otherwise beside the other reason.
      const said = (await verdict.textContent()) ?? '';
      if (said.includes(t('reconciliation.onlyDisconnected'))) expect(said).not.toContain(t('reconciliation.verdict.incomplete'));
      else expect(said).toContain(t('reconciliation.disconnected'));
      await checkAt(vos, info, volunteers, 'Abstimmung mit getrennter Quelle');
      await checkAt(vos, info, verdict, 'Abstimmung, Urteil mit getrennter Quelle');

      // "Wieder anschließen": the wizard at the cutoff with the cutoff so far.
      await toInbox(page);
      await sourceCard(page, 'ehrenamt').getByRole('button', { name: t('inbox.disconnected.reconnectLabel', { name: NAME }), exact: true }).click();
      const step = page.getByRole('heading', { level: 2, name: t('inbox.wizard.cutoff.title'), exact: true });
      await expect(step).toBeVisible();
      await expect(page.getByLabel(t('inbox.wizard.cutoff.label'), { exact: true })).toHaveValue(cutoff);
      const back = page.getByText(t('inbox.wizard.cutoff.reconnect'), { exact: true });
      await expect(back).toBeVisible();
      // Connecting again always works: the rule of changing the cutoff is not said at this step.
      await expect(page.getByText(t('inbox.wizard.cutoff.fixed'), { exact: true })).toHaveCount(0);
      await expect(page.getByRole('button', { name: t('inbox.wizard.later'), exact: true })).toBeVisible();
      await expect(page.getByRole('button', { name: t('inbox.wizard.notNow'), exact: true })).toBeVisible();
      await checkAt(vos, info, back, 'Wieder anschließen, Schritt Stichtag');
      await page.getByRole('button', { name: t('action.next'), exact: true }).click();
      await page.getByRole('button', { name: t('inbox.wizard.connect'), exact: true }).click();
      const done = status(page, t('inbox.wizard.done', { name: NAME }));
      await expect(done).toBeVisible();
      const fetched = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/inbox/fetch');
      await done.getByRole('button', { name: t('inbox.wizard.fetchNow'), exact: true }).click();
      expect((await fetched).status()).toBe(200);
      await expect(status(page, t('inbox.fetch.title'))).toBeVisible();
      await expect(sourceCard(page, 'ehrenamt').locator('[data-inbox-open]')).toHaveText(String(open));
      await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('ehrenamt');
      await expect(page).toHaveURL(/\/inbox\?source=ehrenamt$/);
      await expect(entries(page)).toHaveCount(open);
      await page.getByLabel(t('inbox.list.source'), { exact: true }).selectOption('');
    } finally {
      await page.unroute('**/api/inbox/sources');
      const now = (await sources(page)).sources.find((s) => s.module === 'ehrenamt');
      if (now?.disconnected_at) await reconnect(page, cutoff);
    }
  });
});

/** Connects ehrenamt again with cutoff and fetches it, through the API (the way back of the finally block). */
async function reconnect(page: Page, cutoff: string): Promise<void> {
  const r = await pageFetch(page, 'POST', '/api/inbox/sources', { module: 'ehrenamt', cutoff_on: cutoff });
  expect(r.status, r.text).toBe(201);
  const f = await pageFetch(page, 'POST', '/api/inbox/fetch', { module: 'ehrenamt' });
  expect(f.status, f.text).toBe(200);
}
