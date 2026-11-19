import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

/** Whether the snapshot key is on the device. */
function stored(page: Page, key: string): Promise<boolean> {
  return page.evaluate(
    (k) =>
      new Promise<boolean>((resolve) => {
        const open = indexedDB.open('imkerei-offline');
        open.onerror = () => resolve(false);
        open.onsuccess = () => {
          const db = open.result;
          const get = db.transaction('snapshots').objectStore('snapshots').get(k);
          get.onsuccess = () => {
            resolve(Array.isArray(get.result?.data) && get.result.data.length > 0);
            db.close();
          };
          get.onerror = () => resolve(false);
        };
      }),
    key,
  );
}

// Browser check of imkerei-offline-aktionen: an apiary with a hive opened
// online keeps its hives and treatment products on the device → network
// off → a feeding at the hive waits and shows as waiting → a harvest
// draft from the apiary waits, the list says so → network on → both go:
// the hive shows the feeding, the harvests the draft.
test('Aktionen und Ernte ohne Netz', async ({ page, vos }, info) => {
  const n = names(info, 'Aktionen offline');
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  const saveOffline = t('actionList.saveOffline');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();

  // Online: the apiary page, loaded anew, keeps its hives and treatment products on the device.
  const apiaryUrl = page.url();
  const apiaryId = new URL(apiaryUrl).pathname.split('/')[2]!;
  await page.goto(apiaryUrl);
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect.poll(() => stored(page, `hives:${apiaryId}`)).toBe(true);
  await expect.poll(() => stored(page, `treat:${apiaryId}`)).toBe(true);

  // Without network: a feeding at the hive.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await page.getByRole('link', { name: n.hive, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  const actions = page.getByRole('region', { name: t('actionList.hiveTitle') });
  await expect(actions.getByText(t('actionList.onlyOnline'))).toBeVisible();
  await actions.getByRole('button', { name: t('actionList.create'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('actionForm.createTitle') });
  await dialog.getByLabel(t('actionForm.type'), { exact: true }).selectOption('FEEDING');
  await dialog.getByLabel(t('actionForm.feeding.feedType'), { exact: true }).selectOption('SYRUP_3_2');
  await dialog.getByLabel(t('actionForm.feeding.amount'), { exact: true }).fill('2');
  await vos.check('Ohne Netz: Fütterung');
  await dialog.getByRole('button', { name: saveOffline, exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('status').filter({ hasText: startsWith(t('actionList.queued', { name: t('actionType.FEEDING') })) })).toBeVisible();
  const waiting = page.getByRole('list', { name: t('actionList.waitingTitle') });
  await expect(waiting.getByText(t('inspection.offline.pending'), { exact: true })).toBeVisible();
  await vos.check('Ohne Netz: Fütterung wartet');

  // A harvest draft from the apiary.
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await page.getByRole('button', { name: t('harvest.apiary.start'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('harvest.wizard.title') })).toBeVisible();
  await expect(page.getByText(t('harvest.wizard.offlineHint'))).toBeVisible();
  await page.getByLabel(n.hive, { exact: true }).check();
  await vos.check('Ohne Netz: Ernte, Völker');
  await page.getByRole('button', { name: t('harvest.wizard.next') }).click();
  await page.getByRole('button', { name: t('harvest.wizard.next') }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.wizard.step3.title') })).toBeFocused();
  await vos.check('Ohne Netz: Ernte, Datum');
  await page.getByRole('button', { name: t('harvest.wizard.submitOffline'), exact: true }).click();
  await expect(page.getByRole('status').filter({ hasText: t('harvest.list.queued') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.list.waiting'), exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 2 })) })).toBeVisible();
  await vos.check('Ohne Netz: Ernte wartet');

  // Network back: both go; the draft shows among the begun harvests.
  await vos.offline(false);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.list.waiting'), exact: true })).toHaveCount(0);
  await expect(page.getByRole('heading', { level: 2, name: t('harvest.list.open'), exact: true })).toBeVisible({ timeout: 30_000 });
  await vos.check('Wieder mit Netz: Ernte-Entwurf');
  await page.goto(apiaryUrl);
  await page.getByRole('link', { name: n.hive, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(page.getByRole('region', { name: t('actionList.hiveTitle') }).getByText(t('feedType.SYRUP_3_2'), { exact: false })).toBeVisible();
  await expect(page.getByRole('list', { name: t('actionList.waitingTitle') })).toHaveCount(0);
  await vos.check('Wieder mit Netz: Fütterung am Volk');
});
