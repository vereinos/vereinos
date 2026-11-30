import type { Locator, Page } from '@playwright/test';
import { expect, type Vos } from '../../src/check.ts';
import { plain, t } from './steps.ts';

// What the flows of the budget share: finanzen/haushalt in the first pass
// and finanzen-vorjahr/haushalt in the pass "Vorjahr".

/** The four areas; each project plans in its own, so the keys of the projects never meet. */
export const AREAS = ['IDEELL', 'VV', 'ZB', 'WGB'] as const;

/** Cents as the page shows them ("1.234,50 €"), with plain spaces. */
export function euro(cents: number): string {
  return plain(new Intl.NumberFormat('de', { style: 'currency', currency: 'EUR' }).format(cents / 100));
}

/** The number of the version the page shows, from its heading ("Version 3"). */
export async function shownVersion(page: Page): Promise<number> {
  const text = await page.locator('#budget-shown').innerText();
  const m = /(\d+)\s*$/.exec(text.trim());
  if (!m) throw new Error(`no version in "${text}"`);
  return Number(m[1]);
}

/** The block of an area in the version shown. */
export function areaBlock(page: Page, area: string): Locator {
  return page.locator(`[data-print-budget] [data-area="${area}"]`);
}

/** Adds a line in the open draft: category by name and key, the area of the project, the amount. */
export async function addLine(page: Page, name: string, key: string, area: string, amount: string): Promise<void> {
  await page.getByRole('button', { name: t('budget.line.add'), exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel(t('form.category'), { exact: true }).selectOption({ label: t('budget.form.categoryOption', { name, key }) });
  await dialog.getByLabel(t('budget.form.area'), { exact: true }).selectOption({ label: t(`area.name.${area}`) });
  await dialog.getByLabel(t('form.amount'), { exact: true }).fill(amount);
  await dialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(dialog).toBeHidden();
}

/** Enters the decision on the draft shown with body and an optional reference; the button stays locked until the box is ticked. */
export async function adopt(page: Page, vos: Vos, body: string, ref: string, shot?: string): Promise<void> {
  await page.getByRole('button', { name: t('budget.adopt.button'), exact: true }).click();
  const dialog = page.getByRole('dialog');
  const submit = dialog.getByRole('button', { name: t('budget.adopt.submit'), exact: true });
  await expect(submit).toBeDisabled();
  await dialog.getByRole('radio', { name: t(`budget.body.${body}`), exact: true }).check();
  if (ref) await dialog.getByLabel(t('budget.adopt.ref'), { exact: true }).fill(ref);
  await dialog.getByRole('checkbox').check();
  await expect(submit).toBeEnabled();
  if (shot) await vos.check(shot);
  await submit.click();
  await expect(dialog).toBeHidden();
}
