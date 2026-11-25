import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { VIEWS } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

/** Texts of the surface and of the top bar. */
export const t = texts('spenden');
export const bar = texts('topbar');

// The made-up register of the test core (core/cmd/vos-testcore/register.go),
// in the order of the member numbers 1001…
const NAMES = [
  ['Ida', 'Apfel'], ['Jonas', 'Birnbaum'], ['Karla', 'Kirsch'], ['Lukas', 'Pflaume'],
  ['Mia', 'Quitte'], ['Noah', 'Holunder'], ['Olga', 'Hagebutte'], ['Paul', 'Mispel'],
  ['Rosa', 'Schlehe'], ['Sven', 'Eberesche'], ['Tilda', 'Walnuss'], ['Udo', 'Haselnuss'],
  ['Vera', 'Kastanie'], ['Willi', 'Linde'], ['Xenia', 'Ahorn'], ['Yusuf', 'Eiche'],
] as const;

export interface RegisterMember {
  family: string;
  name: string;
  number: string;
}

/** Member i of the register of the test core (0-based). */
export function member(i: number): RegisterMember {
  const [given, family] = NAMES[i]!;
  return { family, name: `${given} ${family}`, number: String(1001 + i) };
}

/**
 * The slot of a project, 0 to 3: all four projects share one module and
 * one database, so each takes its own members, names and amounts.
 */
export function slot(info: TestInfo): number {
  return Math.max(0, (VIEWS as readonly string[]).indexOf(info.project.name));
}

/** Text with the spaces of Intl (no-break spaces in "12,50 €") as plain ones. */
export function plain(s: string): string {
  return s.replace(/\s/g, ' ');
}

/** The module menu <vos-nav> (sdk/nav.md). */
export function menu(page: Page): Locator {
  return page.getByRole('navigation', { name: t('app.name') });
}

/** Opens an entry of the module menu (four entries: all in the bar). */
export async function openMenuEntry(page: Page, key: string): Promise<void> {
  const entry = menu(page).getByRole('link', { name: t(key), exact: true });
  await entry.click();
  await expect(entry).toHaveAttribute('aria-current', 'page');
}

/** Signs the test person in and checks the donations with the top bar, where the flows begin. */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('donations.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await expect(menu(page)).toBeVisible();
  await vos.check('Angemeldet, Zuwendungen mit Leiste');
}

/** The help link of the page points at its section of /hilfe/spenden. */
export async function expectHelp(scope: Page | Locator, section: string, name = t('help.link')): Promise<void> {
  const help = scope.getByRole('link', { name, exact: true });
  await expect(help).toHaveAttribute('href', new RegExp(`/hilfe/spenden#${section}$`));
  await expect(help).toHaveAttribute('target', '_blank');
}

/** Picks member in the dialog "Spender anlegen". */
export async function pickMember(dialog: Locator, m: RegisterMember): Promise<void> {
  await dialog.getByRole('radio', { name: t('donors.kind.member'), exact: true }).check();
  await dialog.getByLabel(t('member.search'), { exact: true }).fill(m.family);
  await dialog.getByLabel(t('donors.form.member'), { exact: true }).selectOption({ label: t('member.withNumber', { name: m.name, number: m.number }) });
}

/** The status line of the page with text. */
export function status(page: Page, text: string): Locator {
  return page.getByRole('status').filter({ hasText: text });
}

/** Answers a question of R11 with yes or no. */
export async function answer(scope: Locator, question: string, yes: boolean): Promise<void> {
  await scope.getByRole('group', { name: question }).getByRole('radio', { name: t(yes ? 'answer.yes' : 'answer.no'), exact: true }).check();
}
