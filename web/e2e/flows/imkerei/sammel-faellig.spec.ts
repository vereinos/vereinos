import type { Page } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, openMenuEntry, signIn, t, upToDate } from './steps.ts';

/** Which of the snapshot keys IndexedDB of page holds. */
function snapshots(page: Page, keys: string[]): Promise<number> {
  return page.evaluate(
    (wanted) =>
      new Promise<number>((resolve) => {
        const open = indexedDB.open('imkerei-offline');
        open.onerror = () => resolve(0);
        open.onsuccess = () => {
          const db = open.result;
          const all = db.transaction('snapshots').objectStore('snapshots').getAllKeys();
          all.onsuccess = () => {
            resolve(all.result.filter((k) => wanted.includes(String(k))).length);
            db.close();
          };
          all.onerror = () => resolve(0);
        };
      }),
    keys,
  );
}

/** An apiary with two hives, hive 1 planned for today (no inspection yet, so the suggestion is today); ends at the apiary. */
async function apiaryWithPlan(page: Page, vos: Vos, apiary: string, first: string, second: string) {
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const toApiary = async () => {
    await crumbs.getByRole('link', { name: apiary }).click();
    await expect(page.getByRole('heading', { level: 1, name: apiary })).toBeVisible();
  };
  await signIn(page, vos);
  await createApiary(page, vos, apiary);
  await createHive(page, vos, first);
  const planned = page.getByRole('region', { name: t('planning.title') });
  await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  const plan = page.getByRole('dialog', { name: t('planning.planTitle', { name: first }) });
  await expect(plan.getByText(t('planning.suggestNone'))).toBeVisible();
  await plan.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(plan).toBeHidden();
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toBeVisible();
  await toApiary();
  await createHive(page, vos, second);
  await toApiary();
}

/**
 * "Geplante Durchsicht … damit erledigen": with its day once the plan is
 * known on the page (from the module or still in its cache), without it else.
 */
const completePlanned = () =>
  new RegExp(`${upToDate('batch.completePlanned').source}|${startsWith(t('batch.completePlannedOffline')).source}$`);

const startToday = () => t('planning.batchFromGroup', { group: t('planning.group.today') });

/** On the new batch inspection: hive 1 ticked, hive 2 not, with the note on the preselection. */
async function expectPreselected(page: Page, first: string, second: string) {
  await expect(page.getByRole('heading', { level: 1, name: t('batch.newTitle') })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: first, exact: true })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: second, exact: true })).not.toBeChecked();
  await expect(page.getByText(t('batch.preselectedDue'))).toBeVisible();
}

/**
 * The hive has the inspection of the batch and its plan, called off with
 * its badge, and no open plan; starts and ends at the apiary.
 */
async function expectInspected(page: Page, apiary: string, hive: string) {
  await page.getByRole('link', { name: hive, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: hive })).toBeVisible();
  const inspections = page.getByRole('region', { name: t('inspection.listTitle') });
  const cancelled = t('inspectionStatus.CANCELLED');
  await expect(inspections.getByRole('listitem')).toHaveCount(2);
  await expect(inspections.getByRole('listitem').filter({ hasText: cancelled })).toHaveCount(1);
  await expect(page.getByRole('region', { name: t('planning.title') }).getByText(t('planning.none'))).toBeVisible();
  await page.getByRole('navigation', { name: t('nav.breadcrumbs') }).getByRole('link', { name: apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: apiary })).toBeVisible();
}

// Browser check of imkerei-sammel-aus-faellig-4afb: hive 1 planned for
// today → at the apiary "Sammel-Durchsicht starten" under "Heute" → hive 1
// ticked, hive 2 not → start, hive 1 saved with "geplante Durchsicht
// erledigen" → nothing due at the apiary, hive 1 has an inspection.
test('Sammel-Durchsicht aus „Heute“', async ({ page, vos }, info) => {
  const n = names(info, 'Sammel faellig');
  const [first, second] = [1, 2].map((i) => `${n.hive} ${i}`) as [string, string];
  await apiaryWithPlan(page, vos, n.apiary, first, second);

  const due = page.getByRole('region', { name: t('planning.dueTitle') });
  const start = due.getByRole('link', { name: startToday(), exact: true });
  await expect(start).toBeVisible();
  await expect(start).toHaveText(t('planning.batchStart'));
  expect((await start.boundingBox())!.height).toBeGreaterThanOrEqual(48);
  await vos.check('Stand: Sammel-Durchsicht an „Heute“');
  await start.click();
  await expectPreselected(page, first, second);
  await vos.check('Vorauswahl der fälligen Völker');

  await page.getByRole('button', { name: t('batch.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 2, name: first, exact: true })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: upToDate('batch.completePlanned') })).toBeChecked();
  await vos.check('Volk 1 mit geplanter Durchsicht');
  await page.getByRole('button', { name: t('batch.saveNext'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('batch.finished') })).toBeVisible();

  await page.getByRole('link', { name: t('batch.back'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect(due.getByText(t('planning.nothingDue'))).toBeVisible();
  await expect(due.getByRole('link', { name: startToday() })).toHaveCount(0);
  await vos.check('Stand: nichts mehr fällig');
  await expectInspected(page, n.apiary, first);
});

// Second part: the same from the overview without network. The apiary and
// its batch inspection opened with network keep plans, hives and round on
// the device → overview → network off → "Sammel-Durchsicht starten" under
// "Heute" at this apiary → start, hive 1 saved → chip "4 warten" → network
// on → the chip goes, the plan is completed.
test('Sammel-Durchsicht aus der Übersicht ohne Netz', async ({ page, vos }, info) => {
  const n = names(info, 'Sammel faellig offline');
  const [first, second] = [1, 2].map((i) => `${n.hive} ${i}`) as [string, string];
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  await apiaryWithPlan(page, vos, n.apiary, first, second);
  const apiaryId = new URL(page.url()).pathname.split('/')[2]!;

  // With network: the batch inspection keeps the round, the apiary its hives and plans.
  await page.getByRole('region', { name: t('planning.dueTitle') }).getByRole('link', { name: startToday(), exact: true }).click();
  await expectPreselected(page, first, second);
  await expect.poll(() => snapshots(page, [`round:${apiaryId}`, `hives:${apiaryId}`, `plan:${apiaryId}`])).toBe(3);
  await page.getByRole('link', { name: t('action.cancel'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();

  // The overview with network keeps the apiary list on the device; then network off.
  await openMenuEntry(page, 'nav.overview');
  await expect(page.getByRole('heading', { level: 1, name: t('overview.title') })).toBeVisible();
  const here = page.getByRole('region', { name: t('planning.dueTitle') }).getByRole('region', { name: n.apiary, exact: true });
  await expect(here.getByRole('link', { name: startToday(), exact: true })).toBeVisible();
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  const start = here.getByRole('link', { name: startToday(), exact: true });
  await expect(start).toBeVisible();
  await vos.check('Ohne Netz: Übersicht mit Sammel-Durchsicht');
  await start.click();
  await expectPreselected(page, first, second);
  await vos.check('Ohne Netz: Vorauswahl');

  await page.getByRole('button', { name: t('batch.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 2, name: first, exact: true })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: completePlanned() })).toBeChecked();
  await page.getByRole('button', { name: t('batch.saveNext'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('batch.finished') })).toBeVisible();
  await expect(page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 4 })) })).toBeVisible();
  await vos.check('Ohne Netz: fertig, 4 warten');

  await vos.offline(false);
  await expect(page.getByText(t('offline.banner'))).toHaveCount(0);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  await page.getByRole('link', { name: t('batch.back'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect(page.getByRole('region', { name: t('planning.dueTitle') }).getByText(t('planning.nothingDue'))).toBeVisible();
  await vos.check('Wieder mit Netz: Planung erledigt');
  await expectInspected(page, n.apiary, first);
});
