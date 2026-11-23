import { createHash } from 'node:crypto';
import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { VIEWS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

/** Texts of the surface and of the top bar. */
export const t = texts('beitraege');
export const bar = texts('topbar');

// The made-up register of the test core (core/cmd/vos-testcore/register.go),
// in the order of the member numbers 1001…: the first twelve pay
// "Erwachsene", the last four "Jugend", the fifth to eighth "Tennis" too.
const NAMES = [
  ['Ida', 'Apfel'], ['Jonas', 'Birnbaum'], ['Karla', 'Kirsch'], ['Lukas', 'Pflaume'],
  ['Mia', 'Quitte'], ['Noah', 'Holunder'], ['Olga', 'Hagebutte'], ['Paul', 'Mispel'],
  ['Rosa', 'Schlehe'], ['Sven', 'Eberesche'], ['Tilda', 'Walnuss'], ['Udo', 'Haselnuss'],
  ['Vera', 'Kastanie'], ['Willi', 'Linde'], ['Xenia', 'Ahorn'], ['Yusuf', 'Eiche'],
] as const;

export interface RegisterMember {
  given: string;
  family: string;
  name: string;
  number: string;
  /** The pseudonym the test core gives the member. */
  pseudonym: string;
}

/** Member i of the register of the test core (0-based). */
export function member(i: number): RegisterMember {
  const [given, family] = NAMES[i]!;
  const pseudonym = createHash('sha256').update(`vos-testcore member ${i}`).digest('base64url');
  return { given, family, name: `${given} ${family}`, number: String(1001 + i), pseudonym };
}

/**
 * The slot of a project, 0 to 3: all four projects share one module and
 * one database, so each takes its own members, months and years.
 */
export function slot(info: TestInfo): number {
  return Math.max(0, (VIEWS as readonly string[]).indexOf(info.project.name));
}

/** Text with the spaces of Intl (no-break spaces in "1.440,00 €") as plain ones. */
export function plain(s: string): string {
  return s.replace(/\s/g, ' ');
}

/** The module menu <vos-nav> (sdk/nav.md). */
export function menu(page: Page): Locator {
  return page.getByRole('navigation', { name: t('app.name') });
}

/** Opens an entry of the module menu (five entries: never under "Mehr"). */
export async function openMenuEntry(page: Page, key: string): Promise<void> {
  const entry = menu(page).getByRole('link', { name: t(key), exact: true });
  await entry.click();
  await expect(entry).toHaveAttribute('aria-current', 'page');
}

/** Signs the test person in (the test core asks nothing) and checks the Sollliste with the top bar, where the flows begin. */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('charges.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await expect(menu(page)).toBeVisible();
  await vos.check('Angemeldet, Sollliste mit Leiste');
}

/** The help link of the page points at its section at the core. */
export async function expectHelp(page: Page, section: string): Promise<void> {
  const help = page.getByRole('link', { name: t('help.link'), exact: true });
  await expect(help).toHaveAttribute('href', new RegExp(`/hilfe/beitraege#${section}$`));
  await expect(help).toHaveAttribute('target', '_blank');
}

/** Picks member in a member picker: search by family name, then the entry with the number. */
export async function pickMember(scope: Locator, label: string, m: RegisterMember): Promise<void> {
  await scope.getByLabel(t('member.search'), { exact: true }).fill(m.family);
  await scope.getByLabel(label, { exact: true }).selectOption({ label: t('member.withNumber', { name: m.name, number: m.number }) });
}

/** Creates a rate for feeType from month (YYYY-MM) in the dialog of the page Sätze. */
export async function createRate(page: Page, feeType: string, kind: 'QUARTER' | 'MONTH', month: string, amount: string, days: number): Promise<void> {
  await openMenuEntry(page, 'nav.rates');
  await page.getByRole('button', { name: t('rates.createFor', { feeType }), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('rates.createTitle', { feeType }) });
  await dialog.getByLabel(t('rates.field.amount'), { exact: true }).fill(amount);
  await dialog.getByLabel(t('rates.field.kind'), { exact: true }).selectOption(kind);
  await dialog.getByLabel(t('rates.field.validFrom'), { exact: true }).fill(month);
  await dialog.getByLabel(t('rates.field.dueDays'), { exact: true }).fill(String(days));
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
}

/** Runs the charges of period (2026-Q2, 2027-03) from preview to confirmation; ends on the Sollliste of the period. */
export async function runCharges(page: Page, period: string): Promise<void> {
  await page.goto(`/charge-run?period=${period}`);
  await page.getByRole('button', { name: t('run.preview'), exact: true }).click();
  await page.getByRole('button', { name: t('run.create'), exact: true }).click();
  const confirm = page.getByRole('dialog', { name: t('run.confirmTitle') });
  await confirm.getByRole('button', { name: t('run.confirm'), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/\\?period=${period}$`));
}

/** From the Sollliste of a period, filtered by m, to the page of the item of m. */
export async function openItem(page: Page, m: RegisterMember): Promise<void> {
  await pickMember(page.locator('main'), t('charges.member'), m);
  await page.getByRole('link', { name: m.name, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: m.name })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('item.history') })).toBeVisible();
}

/** The text of the main part of the page, with plain spaces. */
export async function mainText(page: Page): Promise<string> {
  return plain((await page.locator('main').textContent()) ?? '');
}
