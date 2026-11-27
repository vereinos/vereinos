import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect } from '../../src/check.ts';
import { accountLabel, BANK, menu, t } from '../finanzen/steps.ts';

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

/** The longest reason of a request to reopen (store.MaxReopenReason). */
export const MAX_REASON = 140;

/** The keys of the checklist of a closing (store.Check*), in its order. */
export const CHECKS = ['year_ended', 'previous_closed', 'restore_confirmed', 'chain_complete', 'counts_intact', 'cash_counted', 'no_drafts', 'carry_possible'];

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

/** The cookie of vos-testcore that names the person of a browser context. */
const PERSON_COOKIE = 'vos_testcore_person';

/**
 * Signs in again as a person of the test core: Ina or Ole, or Anna
 * without one. The cookies go first (the session of the module too), the
 * person cookie needs SameSite=None and Secure as in
 * flows/finanzen/teilkasse-lesen.spec.ts.
 */
export async function signInAs(page: Page, info: TestInfo, who?: { cookie: string }): Promise<void> {
  const context = page.context();
  await context.clearCookies();
  if (who) {
    const domain = new URL(String(info.project.use.baseURL)).hostname.split('.').slice(1).join('.');
    await context.addCookies([{ name: PERSON_COOKIE, value: who.cookie, domain, path: '/', sameSite: 'None', secure: true }]);
  }
  await signIn(page);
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
