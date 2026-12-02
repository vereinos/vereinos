import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { accountLabel, BANK, CASH, menu, plain, t } from '../finanzen/steps.ts';

// The second pass of the treasury (docs/browserpruefung.md, "Vorjahr"):
// a fresh module database in which the set-up (setup.ts) opens the third
// year back, the year before last, last year and this year through the
// surface, books once in each of the past three, closes the first two and
// has the first one audited by Ina and Ole. What the set-up and the flows
// share.

/** The opening balance of K1 in the first year (the audited one), as typed. */
export const OPENING = '990,00';

/** The late entries of the set-up (made up, no names): an income on K1 in each past year. */
export const ENTRIES = {
  audited: { day: '09-10', amount: '10,00', text: 'Spende Vereinsfest' },
  closed: { day: '06-30', amount: '25,00', text: 'Spende Sommerfest' },
  open: { day: '03-15', amount: '15,00', text: 'Spende Frühjahrsputz' },
};

/** The bank balance of K1 on December 31st, as the statement says: of the audited, the closed and the open past year. */
export const STATEMENT = { audited: '1000,00', closed: '1025,00', open: '1040,00' };

/** The same as the closing record shows it. */
export const STATEMENT_SHOWN = { closed: '1.025,00 €' };

/**
 * The cash box B1 of the pass (CASH of flows/finanzen/steps.ts, kept as a
 * ledger), alive from the year before last on: its opening balances as
 * typed, the counts that hold them and the carry corrections. The opening
 * of last year is typed above the closing balance of the year before
 * last and counted, a conflict the closing of that year corrects (+30,00
 * € on January 1st of last year). The opening of this year is typed above
 * the closing balance of last year: no conflict until an expense would
 * take B1 below zero from the carry on (uebertrag.spec.ts).
 */
export const CASH_BOX = {
  opening: { closed: '50,00', open: '80,00', now: '150,00' },
  /** The pieces of a count (cents of a denomination: pieces) of 50,00 € and of 80,00 €. */
  pieces: { closed: { 5000: 1 }, open: { 5000: 1, 2000: 1, 1000: 1 } } as Record<'closed' | 'open', Record<number, number>>,
  /** The reason of the correction the set-up books with the closing of the year before last. */
  reason: 'Anfangsbestand vertippt',
  /** The expense that makes the conflict of last year for a while, and the reasons noted for it (made up, no names). */
  expense: { amount: '120,00', text: 'Material Probe', category: 'Verwaltung, Sonstiges' },
  noted: 'Anfangsbestand geschätzt',
  changed: 'Anfangsbestand vor der Zählung geschätzt',
  reversal: 'Probe aufgeräumt',
};

/** Amounts as the page shows them (formatCents of de, plain spaces). */
export const SHOWN = {
  carryClosed: { current: '80,00 €', carried: '50,00 €', diff: '30,00 €' },
  carryOpen: { current: '150,00 €', carried: '80,00 €', diff: '70,00 €' },
};

/** The ID of the account with code as GET /api/accounts has it (reading only). */
export async function accountId(page: Page, code: string): Promise<string> {
  const list = await page.evaluate(async () => ((await (await fetch('/api/accounts')).json()) as { accounts: { id: string; code: string }[] }).accounts);
  const id = list.find((a) => a.code === code)?.id;
  expect(id, `account ${code} in ${JSON.stringify(list.map((a) => a.code))}`).toBeTruthy();
  return id!;
}

/** Whether carry_possible of year is met, as GET /api/years/{year}/closing has it (reading only). */
export async function carryPossible(page: Page, year: number): Promise<boolean | undefined> {
  return page.evaluate(async (y) => {
    const c = (await (await fetch(`/api/years/${y}/closing`)).json()) as { checks?: { key: string; ok: boolean }[] };
    return c.checks?.find((it) => it.key === 'carry_possible')?.ok;
  }, year);
}

/** The carry corrections booked in year (by the closing of the year before) as GET /api/years/{year}/audit has them (reading only). */
export async function carryCorrections(page: Page, year: number): Promise<{ doc_no: string; account_id: string; amount_cents: number; reason: string }[]> {
  return page.evaluate(
    async (y) => ((await (await fetch(`/api/years/${y}/audit`)).json()) as { carry_corrections: { doc_no: string; account_id: string; amount_cents: number; reason: string }[] | null }).carry_corrections ?? [],
    year,
  );
}

/** The text of target with the spaces of Intl as plain ones, for toContain. */
export async function textOf(target: Locator): Promise<string> {
  return plain((await target.textContent()) ?? '');
}

/**
 * The card of B1 under "Übertragskorrektur" on /closing?year=<year>: the
 * opening balance of the next year now, the carry, the difference and the
 * direction (always an income in the pass).
 */
export async function expectCarryCard(card: Locator, year: number, shown: { current: string; carried: string; diff: string }): Promise<void> {
  const next = year + 1;
  await expect(card.getByRole('heading', { level: 3, name: accountLabel(CASH), exact: true })).toBeVisible();
  for (const part of [
    `${t('closing.carry.current', { next })}${shown.current}`,
    `${t('closing.carry.carried', { year })}${shown.carried}`,
    `${t('closing.carry.difference')}${shown.diff}`,
    plain(t('closing.carry.directionIn', { year, next, amount: shown.diff, carried: shown.carried })),
  ]) {
    await expect.poll(() => textOf(card)).toContain(part);
  }
}

/** The longest reason of a request to reopen (store.MaxReopenReason). */
export const MAX_REASON = 140;

/** The keys of the checklist of a closing (store.Check*), in its order. */
export const CHECKS = ['year_ended', 'previous_closed', 'restore_confirmed', 'chain_complete', 'counts_intact', 'cash_counted', 'no_drafts', 'inbox_clear', 'carry_possible'];

interface Year {
  year: number;
  state: string;
}

/** The fiscal years as GET /api/years has them (reading only). */
export async function years(page: Page): Promise<Year[]> {
  return page.evaluate(async () => (await (await fetch('/api/years')).json()) as { year: number; state: string }[]);
}

/**
 * The closed year and the open year after it, from GET /api/years and not
 * from the clock: a run over midnight of December 31st still finds the
 * years the set-up built.
 */
export async function pastYears(page: Page): Promise<{ closed: number; open: number }> {
  const list = await years(page);
  const closed = Math.max(...list.filter((y) => y.state === 'CLOSED').map((y) => y.year));
  expect(Number.isFinite(closed), `no closed year in ${JSON.stringify(list)}`).toBe(true);
  expect(list.find((y) => y.year === closed + 1)?.state, `year after ${closed} in ${JSON.stringify(list)}`).toBe('OPEN');
  return { closed, open: closed + 1 };
}

/** The state of year (OPEN, CLOSED) as GET /api/years has it. */
export async function stateOf(page: Page, year: number): Promise<string | undefined> {
  return (await years(page)).find((y) => y.year === year)?.state;
}

/** Signs the test person in: the cash book, the restore confirmed by the set-up. */
export async function signIn(page: Page): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(menu(page)).toBeVisible();
  await expect(page.getByRole('region', { name: t('restore.title') })).toHaveCount(0);
}

/** One point of the checklist on /closing. */
export function check(page: Page, key: string): Locator {
  return page.locator(`[data-check="${key}"]`);
}

/** Every point of the checklist of the open year on /closing says "erfüllt". */
export async function expectChecksMet(page: Page): Promise<void> {
  await expect(page.locator('[data-check]')).toHaveCount(CHECKS.length);
  for (const key of CHECKS) {
    await expect(check(page, key).getByText(t('closing.checks.ok'), { exact: true })).toBeVisible();
    await expect(check(page, key).getByText(t('closing.checks.failed'), { exact: true })).toHaveCount(0);
  }
}

/** The field of the bank statement of K1 on December 31st of year. */
export function statementField(page: Page, year: number): Locator {
  const name = t('closing.bank.statement', { year }) + t('closing.bank.statementOf', { account: accountLabel(BANK) });
  return page.getByLabel(name, { exact: true });
}

/** "Jahr {year} abschließen" on /closing. */
export function closeButton(page: Page, year: number): Locator {
  return page.getByRole('button', { name: t('closing.close.button', { year }), exact: true });
}

/**
 * Types the bank statement of K1 as the book has it, after which "Jahr
 * abschließen" is free, and opens the dialog: its title, the focus inside,
 * what the closing locks and carries.
 */
export async function askToClose(page: Page, year: number, statement: string): Promise<Locator> {
  const button = closeButton(page, year);
  await expect(button).toBeDisabled();
  await expect(page.locator('#closing-why')).toHaveText(t('closing.close.whyBank'));
  await statementField(page, year).fill(statement);
  await expect(page.getByText(t('closing.bank.match'), { exact: true })).toBeVisible();
  await expect(button).toBeEnabled();
  await expect(page.locator('#closing-why')).toHaveCount(0);
  await button.click();
  const dialog = page.getByRole('dialog', { name: t('closing.close.confirmTitle', { year }) });
  await expect(dialog).toBeVisible();
  await expect.poll(() => dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true);
  await expect(dialog.getByText(t('closing.close.carry', { next: year + 1 }), { exact: true })).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('closing.close.confirm', { year }), exact: true })).toBeEnabled();
  return dialog;
}

/**
 * Scrolls target to the middle of the window before a check: at 360 px the
 * screenshot holds only the window, and the sticky bar and the menu below
 * would cover a part scrolled only to the edge.
 */
export async function show(target: Locator): Promise<void> {
  await target.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }));
}

/** The made-up auditors of the pass (vos-testcore -auditor-rights, -co-auditor-rights): cookie and name. */
export const INA = { cookie: 'ina', name: 'Ina Innig' };
export const OLE = { cookie: 'ole', name: 'Ole Ortmann' };
/** Vera may confirm but not read (vos-testcore -confirm-rights finanzen.bestaetigen): every page of the treasury is the page of the missing right. */
export const VERA = { cookie: 'vera', name: 'Vera Vogt', withoutRead: true };

/**
 * The lock of the switch of four eyes (freigaben.spec.ts): it holds for the
 * whole treasury, so whoever reverses while it is on would get an approval.
 */
export const FOUR_EYES = 'finanzen-vier-augen';

/** The cookie of vos-testcore that names the person of a browser context. */
const PERSON_COOKIE = 'vos_testcore_person';

/**
 * Signs in again as a person of the test core: Ina, Ole or Vera, or Anna
 * without one. The cookies go first (the session of the module too), the
 * person cookie needs SameSite=None and Secure as in
 * flows/finanzen/teilkasse-lesen.spec.ts. A person withoutRead lands on
 * the page of the missing right instead of the cash book.
 */
export async function signInAs(page: Page, info: TestInfo, who?: { cookie: string; withoutRead?: boolean }): Promise<void> {
  const context = page.context();
  await context.clearCookies();
  if (who) {
    const domain = new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
    await context.addCookies([{ name: PERSON_COOKIE, value: who.cookie, domain, path: '/', sameSite: 'None', secure: true }]);
  }
  if (!who?.withoutRead) return signIn(page);
  await page.goto('/login');
  await expect(page.locator('section[data-missing-read]')).toBeVisible();
}

/** The audit page of year as GET /api/years/{year}/audit has it: the open draft and the note. */
export async function auditOf(page: Page, year: number): Promise<{ draft: { signatures: unknown[] | null } | null; audit: unknown }> {
  return page.evaluate(async (y) => (await (await fetch(`/api/years/${y}/audit`)).json()) as { draft: { signatures: unknown[] | null } | null; audit: unknown }, year);
}

/** The audited year: the oldest closed one, before the one pastYears names. */
export async function auditedYear(page: Page): Promise<number> {
  const { closed } = await pastYears(page);
  expect(await stateOf(page, closed - 1), `year before ${closed}`).toBe('CLOSED');
  return closed - 1;
}

/**
 * The audit page reconciles with the sources as it opens (F8-iv): one at a
 * time for all, and the same account not again within 5 s of its last
 * one. The page keeps a result for a minute and waits a 429 out once on
 * its own, but a reconciliation of another project running at that moment
 * still answers 429 first, and Chromium logs it.
 */
export function allowBusyReconciliation(vos: Vos, ...years: number[]): void {
  for (const year of years) vos.expectAnswer(`/api/years/${year}/audit/reconciliation`, 429);
}
