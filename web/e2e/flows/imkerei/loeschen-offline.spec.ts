import type { Page } from '@playwright/test';
import { expect, type Vos, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t, upToDate } from './steps.ts';

/** How many entries the snapshot key holds in IndexedDB of page, -1 without it. */
function snapshotLength(page: Page, key: string): Promise<number> {
  return page.evaluate(
    (k) =>
      new Promise<number>((resolve) => {
        const open = indexedDB.open('imkerei-offline');
        open.onerror = () => resolve(-1);
        open.onsuccess = () => {
          const db = open.result;
          const get = db.transaction('snapshots').objectStore('snapshots').get(k);
          get.onsuccess = () => {
            resolve(Array.isArray(get.result?.data) ? get.result.data.length : -1);
            db.close();
          };
          get.onerror = () => resolve(-1);
        };
      }),
    key,
  );
}

const detailHeading = (page: Page) => page.getByRole('heading', { level: 1, name: upToDate('inspection.detailTitle') });

/** On the page of a hive: "Durchsicht erfassen" with notes; ends on the inspection. */
async function recordInspection(page: Page, vos: Vos, notes: string) {
  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill(notes);
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(detailHeading(page)).toBeVisible();
  await vos.check('Durchsicht erfasst');
}

/** On the page of an inspection: "Löschen", confirmed. */
async function deleteInspection(page: Page, check?: () => Promise<void>) {
  await page.getByRole('button', { name: t('action.delete'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('inspection.deleteTitle') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await check?.();
  await dialog.getByRole('button', { name: t('action.delete'), exact: true }).click();
  await expect(dialog).toBeHidden();
}

// Browser check of imkerei-loeschen-offline-8044: with network a hive with
// an inspection, the apiary page keeps it on the device → network off →
// hive, its latest inspections, the inspection → "Löschen", confirmed →
// "Wird gelöscht, sobald Netz da ist.", "wird gelöscht", "Nicht löschen",
// chip "1 wartet" → the hive marks it "wird gelöscht" → network on → the
// chip goes and the hive has no inspection on the server. The hive page
// is open while it goes, so no page asks for the deleted inspection (404).
test('Durchsicht ohne Netz löschen', async ({ page, vos }, info) => {
  const n = names(info, 'Loeschen offline');
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const oneWaits = page.getByRole('link', { name: startsWith(t('queue.chip.waiting_one', { count: 1 })) });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await recordInspection(page, vos, 'Doppelt erfasst');

  // The apiary page, with network, keeps the inspection and the hive on the device.
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  const apiaryId = new URL(page.url()).pathname.split('/')[2]!;
  await expect.poll(() => snapshotLength(page, `insp:${apiaryId}`)).toBe(1);
  await expect.poll(() => snapshotLength(page, `hives:${apiaryId}`)).toBe(1);

  // Without network: hive, its latest inspections, the inspection.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await page.getByRole('link', { name: n.hive, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  const list = page.getByRole('region', { name: t('inspection.listTitle') });
  await expect(list.getByRole('link', { name: /\d/ })).toHaveCount(1);
  await list.getByRole('link', { name: /\d/ }).first().click();
  await expect(detailHeading(page)).toBeVisible();
  await expect(page.getByText('Doppelt erfasst')).toBeVisible();

  await deleteInspection(page, () => vos.check('Ohne Netz: Löschdialog'));
  await expect(page.getByRole('status').filter({ hasText: t('inspection.offline.deleteQueued') })).toBeVisible();
  await expect(page.getByText(t('inspection.offline.deleting'), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('inspection.offline.undoDelete'), exact: true })).toBeEnabled();
  await expect(page.getByRole('button', { name: t('action.delete'), exact: true })).toBeDisabled();
  await expect(oneWaits).toBeVisible();
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Ohne Netz: Durchsicht wird gelöscht');

  // The hive marks it.
  await crumbs.getByRole('link', { name: n.hive }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(list.getByText(t('inspection.offline.deleting'), { exact: true })).toBeVisible();
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Ohne Netz: Volk mit Durchsicht, die gelöscht wird');

  // Network back: it goes; the server has no inspection of the hive.
  await vos.offline(false);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(list.getByText(t('inspection.empty'))).toBeVisible();
  await vos.check('Wieder mit Netz: Durchsicht gelöscht');
});

// A delete waits without network in a second browser context (unwatched:
// its 409 is expected, Chrome logs refused answers in the console) while
// the same inspection is changed here through the API; then the second
// one goes online, its queue shows the conflict, and "Server-Stand
// übernehmen" keeps the inspection.
test('Durchsicht ohne Netz löschen: Konflikt', async ({ page, vos, browser }, info) => {
  const n = names(info, 'Loeschen Konflikt');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await recordInspection(page, vos, 'Basis');
  const inspectionUrl = page.url();
  const inspectionId = new URL(inspectionUrl).pathname.split('/')[2]!;
  await page.getByRole('navigation', { name: t('nav.breadcrumbs') }).getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  const apiaryUrl = page.url();
  const apiaryId = new URL(apiaryUrl).pathname.split('/')[2]!;

  const other = await browser.newContext({
    baseURL: info.project.use.baseURL,
    locale: 'de-DE',
    timezoneId: 'Europe/Berlin',
    storageState: await page.context().storageState(),
  });
  try {
    const tab = await other.newPage();
    await tab.goto(apiaryUrl);
    await expect(tab.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
    await expect.poll(() => snapshotLength(tab, `insp:${apiaryId}`)).toBe(1);
    await expect.poll(() => snapshotLength(tab, `hives:${apiaryId}`)).toBe(1);
    await other.setOffline(true);
    await tab.getByRole('link', { name: n.hive, exact: true }).first().click();
    await tab.getByRole('region', { name: t('inspection.offline.recent') }).getByRole('link').first().click();
    await expect(tab.getByText('Basis')).toBeVisible();
    await deleteInspection(tab);
    await expect(tab.getByRole('status').filter({ hasText: t('inspection.offline.deleteQueued') })).toBeVisible();

    // Here, with network: the same inspection changes through the API.
    const changed = await page.evaluate(async (id) => {
      const r = await fetch(`/api/inspections/${id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ notes: 'Von hier' }),
      });
      return r.status;
    }, inspectionId);
    expect(changed).toBe(200);

    // The second context gets its network back: its delete is a conflict.
    await other.setOffline(false);
    const conflict = tab.getByRole('link', { name: startsWith(t('queue.chip.conflicts_one', { count: 1 })) });
    await expect(conflict).toBeVisible({ timeout: 30_000 });
    await conflict.click();
    await expect(tab.getByRole('heading', { level: 1, name: t('queue.title') })).toBeVisible();
    await expect(tab.getByText(t('queue.kind.inspection.delete'), { exact: true })).toBeVisible();
    await expect(tab.getByText(t('queue.reason.inspectionChanged'))).toBeVisible();
    await expect(tab.getByRole('button', { name: t('queue.deleteAnyway'), exact: true })).toBeVisible();
    await tab.getByRole('button', { name: t('queue.takeServer'), exact: true }).click();
    await expect(tab.getByText(t('queue.empty'))).toBeVisible({ timeout: 30_000 });
  } finally {
    await other.close();
  }
  await page.goto(inspectionUrl);
  await expect(detailHeading(page)).toBeVisible();
  await expect(page.getByText('Von hier')).toBeVisible();
  await vos.check('Die Durchsicht bleibt mit der Änderung von hier');
});
