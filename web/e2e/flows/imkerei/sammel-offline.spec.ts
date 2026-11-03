import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

// Browser check of imkerei-sammel-offline-ui-706d: an apiary with three
// hives; "Sammel-Durchsicht" opened online keeps round and hives on the
// device → network off → create and start, hive 1 saved with the form,
// hive 2 "Jetzt nicht", hive 3 left out, hive 2 saved → the end, chip
// "6 warten" → network on → the offline note and the chip go without a
// reload, no open batch at the apiary,
// hives 1 and 2 each have an inspection.
test('Sammel-Durchsicht ohne Netz', async ({ page, vos }, info) => {
  const n = names(info, 'Sammel offline');
  const [first, second, third] = [1, 2, 3].map((i) => `${n.hive} ${i}`) as [string, string, string];
  const hives = [first, second, third];
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const chip = page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 6 })) });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  const hiveHeading = (name: string) => page.getByRole('heading', { level: 2, name, exact: true });
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  for (const hive of hives) {
    await createHive(page, vos, hive);
    await crumbs.getByRole('link', { name: n.apiary }).click();
    await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  }

  // Online: "Sammel-Durchsicht" keeps the round and the hives on the device.
  await page.getByRole('button', { name: t('batch.start'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('batch.newTitle') })).toBeVisible();
  const apiaryId = new URL(page.url()).pathname.split('/')[2]!;
  await expect
    .poll(() =>
      page.evaluate(
        (keys) =>
          new Promise<number>((resolve) => {
            const open = indexedDB.open('imkerei-offline');
            open.onerror = () => resolve(0);
            open.onsuccess = () => {
              const db = open.result;
              const all = db.transaction('snapshots').objectStore('snapshots').getAllKeys();
              all.onsuccess = () => {
                resolve(all.result.filter((k) => keys.includes(String(k))).length);
                db.close();
              };
            };
          }),
        [`round:${apiaryId}`, `hives:${apiaryId}`],
      ),
    )
    .toBe(2);
  for (const hive of hives) await expect(page.getByRole('checkbox', { name: hive, exact: true })).toBeChecked();

  // Without network: create and start.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await expect(page.getByText(t('offline.later'))).toBeVisible();
  const create = page.getByRole('button', { name: t('batch.create'), exact: true });
  await expect(create).toBeEnabled();
  await vos.check('Ohne Netz: Sammel-Durchsicht anlegen');
  await create.click();
  await expect(hiveHeading(first)).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: t('batch.position', { position: 1, total: 3 }) })).toBeVisible();
  await vos.check('Ohne Netz: Volk 1');

  // Hive 1 with the full form.
  await page.getByLabel(t('inspection.field.notes')).fill('Ohne Netz durchgesehen');
  await page.getByRole('button', { name: t('batch.saveNext'), exact: true }).click();
  await expect(hiveHeading(second)).toBeVisible();
  await expect(page.getByText(t('batch.savedOffline', { name: first }))).toBeVisible();
  await vos.check('Ohne Netz: Volk 1 gespeichert');

  // Hive 2: not now; hive 3: left out.
  await page.getByRole('button', { name: t('batch.notNow'), exact: true }).click();
  await expect(hiveHeading(third)).toBeVisible();
  await page.getByRole('button', { name: t('batch.leaveOut'), exact: true }).click();
  const leaveOut = page.getByRole('dialog', { name: t('batch.leaveOutTitle', { name: third }) });
  await expect(leaveOut).toBeVisible();
  await vos.check('Ohne Netz: Volk 3 auslassen');
  await leaveOut.getByRole('button', { name: t('batch.leaveOutConfirm'), exact: true }).click();
  await expect(leaveOut).toBeHidden();

  // Hive 2 again, saved: the end.
  await expect(hiveHeading(second)).toBeVisible();
  await page.getByRole('button', { name: t('batch.saveNext'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('batch.finished') })).toBeVisible();
  await expect(page.getByText(startsWith(t('batch.finishedText_other', { done: 2, left: 1, count: 0 }).replace(/ 0 .*$/, '')))).toBeVisible();
  await expect(chip).toBeVisible();
  await vos.check('Ohne Netz: fertig, 6 warten');

  // Network back: the note on the missing connection goes without a reload, the steps go, the chip goes.
  await vos.offline(false);
  await expect(page.getByText(t('offline.banner'))).toHaveCount(0);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  await vos.check('Wieder mit Netz: übertragen');

  // Nothing open at the apiary any more.
  await page.getByRole('link', { name: t('batch.back'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect(page.getByRole('button', { name: t('batch.start'), exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: t('batch.listTitle') })).toHaveCount(0);
  await vos.check('Stand ohne offene Sammel-Durchsicht');

  // Hives 1 and 2 have an inspection, hive 3 none.
  for (const [hive, count] of [
    [first, 1],
    [second, 1],
    [third, 0],
  ] as const) {
    await page.getByRole('link', { name: hive, exact: true }).first().click();
    await expect(page.getByRole('heading', { level: 1, name: hive })).toBeVisible();
    const inspections = page.getByRole('region', { name: t('inspection.listTitle') });
    await expect(inspections.getByRole('listitem')).toHaveCount(count);
    await crumbs.getByRole('link', { name: n.apiary }).click();
    await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  }
  await vos.check('Volk 1 und 2 mit Durchsicht');
});
