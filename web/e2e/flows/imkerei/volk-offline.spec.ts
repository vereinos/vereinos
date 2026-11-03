import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

// Browser check of imkerei-formular-offline-521e: an apiary with two hives
// opened online keeps its hives on the device → network off → hive 1 from
// the snapshot, "Durchsicht erfassen" with a note and a feeding (built-in
// feed type) → the hive page says it waits → a quick check at hive 1 →
// chip "2 warten" → network on → the chip goes, hive 1 shows the
// inspection with the feeding and the quick check.
test('Volk ohne Netz', async ({ page, vos }, info) => {
  const n = names(info, 'Volk offline');
  const [first, second] = [1, 2].map((i) => `${n.hive} ${i}`) as [string, string];
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const chip = page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 2 })) });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  for (const hive of [first, second]) {
    await createHive(page, vos, hive);
    await crumbs.getByRole('link', { name: n.apiary }).click();
    await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  }

  // Online: the apiary page, loaded anew, keeps its hives on the device.
  const apiaryUrl = page.url();
  const apiaryId = new URL(apiaryUrl).pathname.split('/')[2]!;
  await page.goto(apiaryUrl);
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect
    .poll(() =>
      page.evaluate(
        (key) =>
          new Promise<boolean>((resolve) => {
            const open = indexedDB.open('imkerei-offline');
            open.onerror = () => resolve(false);
            open.onsuccess = () => {
              const db = open.result;
              const get = db.transaction('snapshots').objectStore('snapshots').get(key);
              get.onsuccess = () => {
                resolve(Array.isArray(get.result?.data) && get.result.data.length === 2);
                db.close();
              };
              get.onerror = () => resolve(false);
            };
          }),
        `hives:${apiaryId}`,
      ),
    )
    .toBe(true);

  // Without network: hive 1 from the snapshot.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await page.getByRole('link', { name: first, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: first })).toBeVisible();
  await expect(page.getByText(t('hive.offline.onlyOnline'))).toBeVisible();
  // "Geplante Durchsichten" shows from the plans on the device (2g-ii-d); the list of inspections does not.
  await expect(page.getByRole('heading', { name: t('inspection.listTitle'), exact: true })).toHaveCount(0);
  await vos.check('Ohne Netz: Volk 1');

  // "Durchsicht erfassen" with a note and a feeding.
  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await expect(page.getByText(t('offline.later'))).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill('Ohne Netz am Volk');
  await page.getByRole('button', { name: t('actionList.add'), exact: true }).click();
  const action = page.getByRole('dialog');
  await action.getByLabel(t('actionForm.type'), { exact: true }).selectOption('FEEDING');
  // The feed types of the apiary come from the device (feed:, 2g-ii-c-ii-a), so no hint that they failed.
  await expect(action.getByText(t('actionForm.feeding.ownFailed'))).toHaveCount(0);
  await action.getByLabel(t('actionForm.feeding.feedType'), { exact: true }).selectOption('SYRUP_3_2');
  await action.getByLabel(t('actionForm.feeding.amount'), { exact: true }).fill('2,5');
  await action.getByLabel(t('actionForm.feeding.unit'), { exact: true }).selectOption('l');
  await vos.check('Ohne Netz: Fütterung');
  await action.getByRole('button', { name: t('actionForm.apply'), exact: true }).click();
  await expect(action).toBeHidden();
  await vos.check('Ohne Netz: Durchsicht erfassen');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: first })).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: t('hive.offline.inspectionQueued', { name: first }) })).toBeVisible();
  await vos.check('Ohne Netz: Durchsicht wartet');

  // A quick check at hive 1.
  await page.getByRole('button', { name: t('quickCheck.open'), exact: true }).click();
  const quick = page.getByRole('dialog', { name: t('quickCheck.title', { name: first }) });
  await expect(quick).toBeVisible();
  await quick.getByLabel(t('quickCheck.note')).fill('Ohne Netz notiert');
  await quick.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(quick).toBeHidden();
  await expect(page.getByRole('status').filter({ hasText: t('hive.offline.quickCheckQueued', { name: first }) })).toBeVisible();
  await expect(chip).toBeVisible();
  await expect(page.getByRole('link', { name: t('hive.offline.waiting_other', { count: 2 }), exact: true })).toBeVisible();
  await vos.check('Ohne Netz: 2 warten');

  // Network back: both go, the chip goes, hive 1 shows them.
  await vos.offline(false);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  const inspections = page.getByRole('region', { name: t('inspection.listTitle') });
  await expect(inspections.getByRole('listitem')).toHaveCount(1, { timeout: 30_000 });
  await expect(page.getByRole('region', { name: t('actionList.hiveTitle') }).getByText(t('feedType.SYRUP_3_2'), { exact: false })).toBeVisible();
  await expect(page.getByRole('region', { name: t('quickCheck.listTitle') }).getByText('Ohne Netz notiert')).toBeVisible();
  await vos.check('Wieder mit Netz: Volk 1 mit Durchsicht und Schnellkontrolle');
});
