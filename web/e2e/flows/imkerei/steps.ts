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

/** An entry of the module menu. */
export function menuEntry(page: Page, key: string): Locator {
  return menu(page).getByRole('link', { name: t(key), exact: true });
}

/** Signs the test person in (the test core asks nothing) and checks the top bar. */
export async function signIn(page: Page, vos: Vos): Promise<void> {
  await page.goto('/login');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.listTitle') })).toBeVisible();
  await expect(page.getByRole('button', { name: bar('apps') })).toBeVisible();
  await vos.check('Angemeldet, Stände mit Leiste');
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
