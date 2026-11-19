import type { Locator, Page, TestInfo } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';

/** Texts of the surface and of the top bar. */
export const t = texts('imkerei');
export const bar = texts('topbar');

/** Names unique per flow and project: all runs share one database. */
export function names(info: TestInfo, flow: string) {
  const suffix = `${flow} ${info.project.name}`;
  return { apiary: `Stand ${suffix}`, hive: `Volk ${suffix}` };
}

/** The module menu <vos-nav> (sdk/nav.md), as the person sees it. */
export function menu(page: Page): Locator {
  return page.getByRole('navigation', { name: t('app.name') });
}

/** An entry of the module menu, as long as it is not under "Mehr". */
export function menuEntry(page: Page, key: string): Locator {
  return menu(page).getByRole('link', { name: t(key), exact: true });
}

/** "Mehr" of the module menu: with more than five entries it holds all but the first four (sdk/nav.md). */
export function moreButton(page: Page): Locator {
  return menu(page).getByRole('button', { name: bar('navMore') });
}

/**
 * Opens an entry of the module menu, through "Mehr" when it is there. The
 * test person may sell and print, so Ernten, Honig, Verkauf, Futtersorten,
 * Jahresbilanz and Bestandsbuch are under "Mehr".
 */
export async function openMenuEntry(page: Page, key: string): Promise<void> {
  await expect(menu(page)).toBeVisible();
  const entry = menuEntry(page, key);
  if (await entry.isVisible()) {
    await entry.click();
    return;
  }
  await moreButton(page).click();
  await page.getByRole('dialog', { name: bar('navMore') }).getByRole('link', { name: t(key), exact: true }).click();
}

/** The entry is the active one: marked itself, or under "Mehr", which then carries the mark. */
export async function expectMenuActive(page: Page, key: string): Promise<void> {
  await expect(menu(page)).toBeVisible();
  const entry = menuEntry(page, key);
  if (await entry.isVisible()) await expect(entry).toHaveAttribute('aria-current', 'page');
  else await expect(moreButton(page)).toHaveAttribute('data-active', 'true');
}

/**
 * Signs the test person in (the test core asks nothing), checks the top bar
 * on the overview and opens the apiaries from the menu, where the flows
 * begin.
 */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('overview.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await vos.check('Angemeldet, Übersicht mit Leiste');
  await openMenuEntry(page, 'nav.apiaries');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.listTitle') })).toBeVisible();
}

/** Creates an apiary from the list and ends on its page. */
export async function createApiary(page: Page, vos: Vos, name: string): Promise<void> {
  // "Ersten Stand anlegen" while the list is empty, else "Stand anlegen".
  const create = new RegExp(`^(${t('apiary.create')}|${t('apiary.createFirst')})$`);
  await page.getByRole('link', { name: create }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.createTitle') })).toBeVisible();
  await page.getByLabel(t('apiary.field.name'), { exact: true }).fill(name);
  await page.getByLabel(t('apiary.field.location'), { exact: true }).fill('Obstwiese am Bach');
  await vos.check('Stand anlegen');
  await page.getByRole('button', { name: t('action.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
  await vos.check('Stand');
}

/** Creates a hive on the page of its apiary and ends on the page of the hive. */
export async function createHive(page: Page, vos: Vos, name: string): Promise<void> {
  await page.getByRole('link', { name: t('hive.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('hive.createTitle') })).toBeVisible();
  await page.getByLabel(t('hive.field.name'), { exact: true }).fill(name);
  await vos.check('Volk anlegen');
  await page.getByRole('button', { name: t('action.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
  await vos.check('Volk');
}

/** A RegExp for a text up to its {{date}}, for names that carry a date. */
export function upToDate(key: string, vars: Record<string, string> = {}): RegExp {
  return startsWith(t(key, { ...vars, date: '\u0000' }).split('\u0000')[0] ?? '');
}
