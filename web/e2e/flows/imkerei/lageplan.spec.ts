import type { Locator, Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, openMenuEntry, signIn, t } from './steps.ts';

/** "Ohne Netz – Stand vom …" up to its time. */
const snapshotHint = startsWith(t('offline.snapshot', { time: '\u0000' }).split('\u0000')[0]!);

/** The places in hives:<apiaryId> on the device, by hive name; null without the snapshot. */
function storedPlaces(page: Page, key: string): Promise<Record<string, [unknown, unknown]> | null> {
  return page.evaluate(
    (k) =>
      new Promise<Record<string, [unknown, unknown]> | null>((resolve) => {
        const open = indexedDB.open('imkerei-offline');
        open.onerror = () => resolve(null);
        open.onsuccess = () => {
          const db = open.result;
          const get = db.transaction('snapshots').objectStore('snapshots').get(k);
          get.onsuccess = () => {
            const data = get.result?.data as { name: string; positionRow?: unknown; positionCol?: unknown }[] | undefined;
            resolve(data ? Object.fromEntries(data.map((h) => [h.name, [h.positionRow, h.positionCol]])) : null);
            db.close();
          };
          get.onerror = () => resolve(null);
        };
      }),
    key,
  );
}

/** Sets the place of a hive through the API (stored values, from 0). */
async function placeByApi(page: Page, hiveId: string, row: number, col: number) {
  const status = await page.evaluate(
    async ({ hiveId, row, col }) =>
      (
        await fetch(`/api/hives/${hiveId}`, {
          method: 'PATCH',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ positionRow: row, positionCol: col }),
        })
      ).status,
    { hiveId, row, col },
  );
  expect(status).toBe(200);
}

/** A tile is a link at least 48 × 48 px. */
async function box(tile: Locator) {
  const b = await tile.boundingBox();
  expect(b).not.toBeNull();
  expect(b!.width).toBeGreaterThanOrEqual(48);
  expect(b!.height).toBeGreaterThanOrEqual(48);
  return b!;
}

// 2f-iii: the layout of the hives at an apiary. Three hives; hive 1 gets
// row 1 / place 2 in the form by keyboard only, hive 2 the place left of it
// through the API, hive 3 none → "Lageplan": hive 2 left of hive 1, hive 3
// under "Ohne Platz" → hive 3 on the place of hive 1: "2 Völker auf diesem
// Platz" → network off (no reload): the layout from hives:<apiaryId>.
test('Lageplan', async ({ page, vos }, info) => {
  const n = names(info, 'Lageplan');
  const [first, second, third] = [1, 2, 3].map((i) => `${n.hive} ${i}`) as [string, string, string];
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const ids: string[] = [];
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  const apiaryUrl = page.url();
  const apiaryId = new URL(apiaryUrl).pathname.split('/')[2]!;
  for (const hive of [first, second, third]) {
    await createHive(page, vos, hive);
    ids.push(new URL(page.url()).pathname.split('/').pop()!);
    await crumbs.getByRole('link', { name: n.apiary }).click();
    await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  }

  // Hive 1: row 1, place 2, by keyboard only (Tab, typing, Enter).
  await page.goto(`/hives/${ids[0]}/edit`);
  await expect(page.getByRole('heading', { level: 1, name: t('hive.editTitle') })).toBeVisible();
  const row = page.getByLabel(t('hive.field.positionRow'), { exact: true });
  const col = page.getByLabel(t('hive.field.positionCol'), { exact: true });
  await expect(page.getByText(t('hive.field.positionHint'))).toBeVisible();
  await page.getByLabel(t('hive.field.name'), { exact: true }).focus();
  for (let i = 0; i < 12 && !(await row.evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab');
  await expect(row).toBeFocused();
  await vos.check('Volk bearbeiten: Reihe und Platz');
  await page.keyboard.type('1');
  await page.keyboard.press('Tab');
  await expect(col).toBeFocused();
  await page.keyboard.type('2');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: first })).toBeVisible();
  await expect(page.getByText(t('layout.position', { row: 1, col: 2 }))).toBeVisible();
  await vos.check('Volk mit Platz');

  // Hive 2 through the API on the place left of hive 1, hive 3 without a place.
  await placeByApi(page, ids[1]!, 0, 0);

  await page.goto(apiaryUrl);
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  const list = page.getByRole('button', { name: t('layout.view.list'), exact: true });
  const plan = page.getByRole('button', { name: t('layout.view.plan'), exact: true });
  await expect(list).toHaveAttribute('aria-pressed', 'true');
  await plan.click();
  await expect(page).toHaveURL(/[?&]view=plan\b/);
  await expect(plan).toHaveAttribute('aria-pressed', 'true');
  const grid = page.getByRole('region', { name: t('layout.title') });
  await expect(grid).toHaveAccessibleDescription(t('layout.scrollHint'));
  const tile = (name: string) => grid.getByRole('link', { name: startsWith(name) });
  await expect(tile(first)).toBeVisible();
  const [left, right] = [await box(tile(second)), await box(tile(first))];
  expect(left.x + left.width).toBeLessThanOrEqual(right.x);
  expect(Math.abs(left.y - right.y)).toBeLessThan(1);
  await expect(tile(third)).toHaveCount(0);
  const without = page.getByRole('region', { name: t('layout.unplaced') });
  await expect(without.getByRole('link', { name: third, exact: true })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await vos.check('Lageplan');

  // Hive 3 on the place of hive 1: both stay, with the number as text.
  await placeByApi(page, ids[2]!, 0, 1);
  await page.reload();
  await expect(grid.getByText(t('layout.shared_other', { count: 2 }), { exact: true })).toBeVisible();
  await box(tile(third));
  await expect(without).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await vos.check('Lageplan: zwei Völker auf einem Platz');

  // The reload kept the places on the device; another page loaded anew drops the apiary from the page's cache.
  await expect.poll(() => storedPlaces(page, `hives:${apiaryId}`)).toEqual({ [first]: [0, 1], [second]: [0, 0], [third]: [0, 1] });
  await page.goto('/hives');
  await expect(page.getByRole('heading', { level: 1, name: t('hive.allTitle') })).toBeVisible();

  // Without network (no reload): the apiary from the snapshot, the layout from hives:.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await openMenuEntry(page, 'nav.apiaries');
  await page.getByRole('link', { name: n.apiary, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  // Only the page from the snapshot says when it was stored.
  await expect(page.getByText(snapshotHint)).toBeVisible();
  await plan.click();
  await expect(grid.getByText(t('layout.shared_other', { count: 2 }), { exact: true })).toBeVisible();
  const [offLeft, offRight] = [await box(tile(second)), await box(tile(first))];
  expect(offLeft.x + offLeft.width).toBeLessThanOrEqual(offRight.x);
  await expect(page.getByRole('link', { name: t('action.edit'), exact: true })).toHaveCount(0);
  await vos.check('Ohne Netz: Lageplan aus dem Schnappschuss');
  await vos.offline(false);
});
