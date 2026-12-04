import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day } from '../../src/i18n.ts';
import { restOf } from '../../src/retry-after.ts';
import { accountLabel, BANK, bookIt, expectHelp, input, menu, openMenuEntry, signIn, slot, t } from './steps.ts';

/** The sections of the audit page, in the order of the page. */
const SECTIONS = ['closing', 'chain', 'reversals', 'differences', 'hints', 'late', 'reopenings', 'changes', 'imports'] as const;

// The audit of the running year, only reading: all four projects share
// one database, and the year is neither over nor closed, so no draft, no
// signature and no note come about here (vitest covers them with a fake
// API; the pass "Vorjahr", flows/finanzen-vorjahr, has a closed year, its
// audit is in "Später" of F10-i). Anna
// books an income on the bank account first, so that she certainly kept
// the books of the year (me.conflict): the page says why she cannot
// audit, offers no "Prüfentwurf anlegen" and still shows every section.
test('Kassenprüfung', async ({ page, vos }, info) => {
  test.setTimeout(120_000);
  const n = slot(info);
  const year = Number(day().slice(0, 4));
  // The audit page reconciles with the sources as it opens; another
  // project doing the same at that moment makes it 429 (one at a time),
  // which the page waits out on its own. Chromium still logs the answer.
  vos.expectAnswer(`/api/years/${year}/audit/reconciliation`, 429);
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.book');
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(`3${n},00`);
  await input(page, 'form.text').fill(`Prüfung-Probe ${n}`);
  await bookIt(page);

  await openMenuEntry(page, 'nav.overview');
  await page.getByRole('link', { name: t('overview.audit', { year }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/audit\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', { year }) })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(page.getByText(t('audit.intro'), { exact: true })).toBeVisible();
  await expect(page.locator('section[aria-labelledby="audit-steps"] ol li')).toHaveText(['one', 'two', 'three', 'four'].map((k) => t(`audit.steps.${k}`)));

  for (const id of SECTIONS) {
    const title = t(`audit.facts.${id}`);
    await expect(page.locator(`[data-section="${id}"] summary h3`)).toHaveText(new RegExp(`^${title} \\(\\d+\\)$`));
    await expect(page.locator(`[data-section="${id}"] summary svg[aria-hidden="true"]`)).toHaveCount(1);
  }
  await expect(page.getByText(t('audit.openYear', { year }), { exact: true })).toBeVisible();
  await expect(page.locator(`main a[href="/closing?year=${year}"]`)).toHaveText(t('audit.toClosing', { year }));
  const conflict = page.locator('[data-conflict]');
  await expect(conflict).toContainText(t('audit.conflict.short', { year }));
  await expect(page.getByRole('button', { name: t('audit.create.button'), exact: true })).toHaveCount(0);

  await expectHelp(page.locator('header'), 'pruefseite', t('help.link'), 'finanzen-pruefung');
  await expectHelp(page.locator('main'), 'pruefseite', t('audit.facts.help'), 'finanzen-pruefung');
  await expectHelp(conflict, 'befangen', t('audit.conflict.help'), 'finanzen-pruefung');
  await vos.check('Kassenprüfung, Jahr offen und befangen');

  await page.locator('[data-section="chain"] summary').click();
  await expect(page.locator('[data-section="chain"]')).toHaveAttribute('open', '');
  await vos.check('Kassenprüfung, Abschnitt aufgeklappt');

  await reconciliation(page, vos, info, year);
});

/** A phone shows the screen centred on locator, a desktop the page from the top. */
async function checkAt(vos: { check: (name: string) => Promise<void> }, info: TestInfo, locator: Locator, name: string): Promise<void> {
  if (info.project.use.hasTouch) await locator.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  else await locator.page().evaluate(() => window.scrollTo(0, 0));
  await vos.check(name);
}

/**
 * The reconciliation of the page from the start. While another one runs,
 * or one of the same account just ended (a rest of 5 s), the server says
 * 429: the page waits it out once on its own ("gleich geht es weiter"),
 * after a second 429 it says so; then the flow waits out the Retry-After
 * of that answer, counted from when it came, and "Erneut abgleichen" asks
 * again, as long as the test has time.
 */
async function reconcileNow(page: Page, year: number): Promise<void> {
  const section = page.locator('#abstimmung');
  const reconciled = async () => {
    const r = await page.waitForResponse((r) => new URL(r.url()).pathname === `/api/years/${year}/audit/reconciliation`);
    return { r, at: Date.now() };
  };
  for (let round = 0; ; round++) {
    const first = reconciled();
    if (round === 0) await page.reload();
    else await section.getByRole('button', { name: t('reconciliation.again'), exact: true }).click();
    let answer = await first;
    if (answer.r.status() === 429) {
      const retried = reconciled();
      await expect(section.locator('[data-reconcile-status]')).toHaveText(t('reconciliation.waiting'));
      await expect(section.locator('[role="alert"]')).toHaveCount(0);
      answer = await retried;
    }
    if (answer.r.status() !== 429) {
      expect(answer.r.status()).toBe(200);
      return;
    }
    await expect(section.locator('[data-reconcile-error="busy"]')).toHaveText(t('reconciliation.busy'));
    await page.waitForTimeout(restOf({ retryAfter: answer.r.headers()['retry-after'], at: answer.at }));
  }
}

/**
 * The reconciliation with the made-up sources of the test core (F8-iv):
 * under the lock of the ledger inbox the three are connected if no flow
 * did so yet and fetched, then reconciled once more. spenden matches,
 * ehrenamt lists one ID more than the treasury fetched ("fehlt in der
 * Kasse: 1"), beitraege answers 503 ("nicht erreichbar"); so the verdict
 * is never "passen zusammen".
 */
async function reconciliation(page: Page, vos: { check: (name: string) => Promise<void> }, info: TestInfo, year: number): Promise<void> {
  await withLock('finanzen-inbox', async () => {
    const known = JSON.parse((await pageFetch(page, 'GET', '/api/inbox/sources')).text) as { sources: { module: string }[]; cutoff_default: string };
    for (const module of ['spenden', 'beitraege', 'ehrenamt']) {
      if (known.sources.some((s) => s.module === module)) continue;
      const connected = await pageFetch(page, 'POST', '/api/inbox/sources', { module, cutoff_on: known.cutoff_default });
      expect(connected.status, connected.text).toBe(201);
    }
    const fetched = await pageFetch(page, 'POST', '/api/inbox/fetch', {});
    expect(fetched.status, fetched.text).toBe(200);
    await reconcileNow(page, year);
  });
  const section = page.locator('#abstimmung');
  await expect(section.getByRole('heading', { level: 2, name: t('reconciliation.title'), exact: true })).toBeVisible();
  await expectHelp(section, 'abstimmung', t('reconciliation.help'), 'finanzen-abstimmung');
  const verdict = section.locator('[data-reconcile-verdict]');
  // beitraege did not answer: the verdict says so beside the deviation.
  await expect(verdict).toHaveText(`${t('reconciliation.verdict.deviations')} ${t('reconciliation.alsoIncomplete')}`);
  await expect(verdict).not.toContainText('passen zusammen');
  await expect(section.locator('[data-reconcile-status]')).toHaveAttribute('role', 'status');
  const note = section.locator('[data-reconcile-note]');
  await expect(note).toContainText(t('reconciliation.kept'));
  await expect(note).toContainText(t('reconciliation.checkedAt', { time: '' }).trim());
  // The running year is open: no "Ergebnis festhalten", a sentence why (F8-iv-b; recording itself: flows/finanzen-vorjahr/pruefung.spec.ts).
  const record = section.locator('[data-reconcile-record]');
  await expect(record.locator('[data-record-locked="open"]')).toHaveText(t('reconciliation.record.locked.open'));
  await expect(record.getByRole('button', { name: t('reconciliation.record.button'), exact: true })).toHaveCount(0);
  const donations = section.locator('[data-reconcile-source="spenden"]');
  await expect(donations.locator('[data-reconcile-state]')).toHaveText(t('reconciliation.state.complete'));
  await expect(donations.locator('[data-group="missing_in_cash"] [data-count]')).toHaveText('0');
  await expect(donations.locator('[data-group="gone"] [data-count]')).toHaveText('0');
  // A check only where nothing stands out: other flows (also linking and
  // the guided reversal) book, match and supersede proposals of spenden,
  // so open ones may be there or not; gone or missing never.
  const open = (await donations.locator('[data-group="open"], [data-group="not_fetched"]').count()) > 0;
  await expect(donations.locator('[data-reconcile-finding]')).toHaveAttribute('data-reconcile-finding', open ? 'pending' : 'clean');
  await expect(donations.locator('svg[data-icon="check"]')).toHaveCount(open ? 0 : 1);
  const volunteers = section.locator('[data-reconcile-source="ehrenamt"]');
  await expect(volunteers.locator('[data-group="missing_in_cash"] dt')).toHaveText(t('reconciliation.group.missing_in_cash'));
  await expect(volunteers.locator('[data-group="missing_in_cash"] [data-count]')).toHaveText('1');
  await expect(volunteers.locator('[data-reconcile-finding]')).toHaveAttribute('data-reconcile-finding', 'deviation');
  await expect(volunteers.locator('svg[data-icon="check"]')).toHaveCount(0);
  await expect(volunteers.locator('[data-reconcile-hint="missing_in_cash"]')).toContainText(t('reconciliation.hint.missing_in_cash'));
  const fees = section.locator('[data-reconcile-source="beitraege"]');
  await expect(fees.locator('[data-reconcile-state]')).toHaveText(t('reconciliation.state.unavailable'));
  await expect(fees.locator('[data-reconcile-todo]')).toHaveText(`${t('reconciliation.notChecked')} ${t('reconciliation.todo.unavailable')}`);
  await expect(fees.locator('.text-error')).toHaveCount(0);
  await expect(section.getByRole('button', { name: t('reconciliation.again'), exact: true })).toBeEnabled();
  if (!info.project.use.hasTouch) {
    await checkAt(vos, info, section, 'Abstimmung mit den Quellen');
    return;
  }
  await checkAt(vos, info, verdict, 'Abstimmung, Gesamturteil');
  await checkAt(vos, info, note, 'Abstimmung, nur festgehalten im Prüfbericht');
  await checkAt(vos, info, record, 'Abstimmung, Festhalten erst nach dem Abschluss');
  await checkAt(vos, info, donations, open ? 'Abstimmung, Spenden noch offen' : 'Abstimmung, Spenden passt');
  await checkAt(vos, info, volunteers.locator('[data-reconcile-finding]'), 'Abstimmung, Ehrenamt weicht ab');
  await checkAt(vos, info, volunteers.locator('[data-reconcile-hint="missing_in_cash"]'), 'Abstimmung, Ehrenamt fehlt in der Kasse');
  await checkAt(vos, info, fees, 'Abstimmung, Beiträge nicht erreichbar');
}
