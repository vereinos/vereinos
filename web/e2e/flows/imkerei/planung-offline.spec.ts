import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day, startsWith, todayPattern } from '../../src/i18n.ts';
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

/** Plans an inspection on the page of the hive; day empty keeps the suggestion. */
async function plan(page: Page, hive: string, when?: string, notes?: string) {
  const planned = page.getByRole('region', { name: t('planning.title') });
  await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('planning.planTitle', { name: hive }) });
  await expect(dialog).toBeVisible();
  if (when) await dialog.getByLabel(t('planning.field.day')).fill(when);
  if (notes) await dialog.getByLabel(t('planning.field.notes')).fill(notes);
  await dialog.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(dialog).toBeHidden();
}

/** On the form "Durchsicht erfassen" of a planned inspection: completed already, notes if given, save. */
async function recordPlanned(page: Page, notes?: string, check?: () => Promise<void>) {
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.recordTitle') })).toBeVisible();
  await expect(page.getByLabel(t('inspection.field.status'), { exact: true })).toHaveValue('COMPLETED');
  if (notes !== undefined) await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill(notes);
  await check?.();
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
}

// Browser check of imkerei-planen-offline-dfdd: with network an apiary with
// two hives, hive 1 planned for today, hive 2 for tomorrow → network off →
// the apiary shows hive 1 under "Heute" → hive 1 to the day after tomorrow,
// hive 2 cancelled and planned anew for today → chip "3 warten", the apiary
// shows hive 2 under "Heute" with "wartet" → network on → the chip goes
// and the server has the same.
test('Planung ohne Netz', async ({ page, vos }, info) => {
  const n = names(info, 'Planung offline');
  const [first, second] = [1, 2].map((i) => `${n.hive} ${i}`) as [string, string];
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  const planned = page.getByRole('region', { name: t('planning.title') });
  const due = page.getByRole('region', { name: t('planning.dueTitle') });
  const dueToday = due.getByRole('list', { name: t('planning.group.today') });
  const toApiary = async () => {
    await crumbs.getByRole('link', { name: n.apiary }).click();
    await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  };
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, first);
  await plan(page, first);
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toBeVisible();
  await toApiary();
  await createHive(page, vos, second);
  await plan(page, second, day(1));
  await expect(planned.getByRole('list', { name: t('planning.group.upcoming') })).toBeVisible();
  await toApiary();

  // With network the apiary page keeps its hives and plans on the device.
  const apiaryId = new URL(page.url()).pathname.split('/')[2]!;
  await expect.poll(() => snapshotLength(page, `plan:${apiaryId}`)).toBe(2);
  await expect.poll(() => snapshotLength(page, `hives:${apiaryId}`)).toBe(2);
  await expect(dueToday.getByRole('link', { name: first, exact: true })).toBeVisible();

  // Without network: hive 1 is due today; to the day after tomorrow.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await expect(dueToday.getByRole('link', { name: first, exact: true })).toBeVisible();
  // A plan kept with its updatedAt and without observations can be recorded without network (2g-ii-c-ii-b-ii).
  await expect(due.getByRole('link', { name: upToDate('planning.recordNamed', { name: first }) })).toBeVisible();
  await vos.check('Ohne Netz: Stand, heute fällig');
  await dueToday.getByRole('button', { name: upToDate('planning.rescheduleNamed', { name: first }) }).click();
  const move = page.getByRole('dialog', { name: upToDate('planning.rescheduleTitle', { name: first }) });
  await expect(move).toBeVisible();
  await expect(move.getByText(t('offline.later'))).toBeVisible();
  await move.getByLabel(t('planning.field.day')).fill(day(2));
  await vos.check('Ohne Netz: Verschieben');
  await move.getByRole('button', { name: t('planning.reschedule'), exact: true }).click();
  await expect(move).toBeHidden();
  await expect(page.getByRole('status').filter({ hasText: t('planning.queued.reschedule', { name: first }) })).toBeVisible();
  await expect(due.getByText(t('planning.nothingDue'))).toBeVisible();

  // Hive 2: cancel tomorrow's, plan today anew.
  await page.getByRole('link', { name: second, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: second })).toBeVisible();
  const upcoming = planned.getByRole('list', { name: t('planning.group.upcoming') });
  await upcoming.getByRole('button', { name: upToDate('planning.cancelNamed', { name: second }) }).click();
  const cancel = page.getByRole('dialog', { name: upToDate('planning.cancelTitle', { name: second }) });
  await expect(cancel).toBeVisible();
  await vos.check('Ohne Netz: Absagen');
  await cancel.getByRole('button', { name: t('planning.cancel'), exact: true }).click();
  await expect(cancel).toBeHidden();
  await expect(page.getByRole('status').filter({ hasText: t('planning.queued.cancel', { name: second }) })).toBeVisible();
  await expect(upcoming).toHaveCount(0);

  await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  const again = page.getByRole('dialog', { name: t('planning.planTitle', { name: second }) });
  await expect(again).toBeVisible();
  await expect(again.getByText(t('planning.suggestOffline'))).toBeVisible();
  await expect(again.getByLabel(t('planning.field.day'))).toHaveValue(todayPattern());
  await vos.check('Ohne Netz: Durchsicht planen');
  await again.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(again).toBeHidden();
  await expect(page.getByRole('status').filter({ hasText: t('planning.queued.plan', { name: second }) })).toBeVisible();
  await expect(planned.getByRole('list', { name: t('planning.group.today') }).getByText(t('planning.pending'), { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 3 })) })).toBeVisible();
  await vos.check('Ohne Netz: 3 warten');

  // The apiary: hive 2 today, waiting.
  await toApiary();
  await expect(dueToday.getByRole('link', { name: second, exact: true })).toBeVisible();
  await expect(dueToday.getByText(t('planning.pending'), { exact: true })).toBeVisible();
  await vos.check('Ohne Netz: Stand mit wartender Planung');

  // Network back: all three go, the page shows the server's plans.
  await vos.offline(false);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  await expect(dueToday.getByRole('link', { name: second, exact: true })).toBeVisible();
  await expect(dueToday.getByText(t('planning.pending'), { exact: true })).toHaveCount(0);
  await expect(due.getByRole('link', { name: first, exact: true })).toHaveCount(0);
  await vos.check('Wieder mit Netz: Stand');
  await page.getByRole('link', { name: second, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: second })).toBeVisible();
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toBeVisible();
  await expect(planned.getByRole('list', { name: t('planning.group.upcoming') })).toHaveCount(0);
  await expect(page.getByText(t('inspectionStatus.CANCELLED'), { exact: true })).toBeVisible();
  await toApiary();
  await page.getByRole('link', { name: first, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: first })).toBeVisible();
  await expect(planned.getByRole('list', { name: t('planning.group.upcoming') })).toBeVisible();
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toHaveCount(0);
  await vos.check('Wieder mit Netz: Volk 1 verschoben');
});

// A cancel waits without network in a second tab (its own browser
// context, unwatched: its 409 is expected) while the same inspection is
// recorded here with network; then the second one goes online and its
// queue says the inspection is completed by now.
test('Planung ohne Netz: Konflikt', async ({ page, vos, browser }, info) => {
  const n = names(info, 'Planung Konflikt');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  const hiveUrl = page.url();
  await plan(page, n.hive);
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
    await expect.poll(() => snapshotLength(tab, `plan:${apiaryId}`)).toBe(1);
    await other.setOffline(true);
    const today = tab.getByRole('region', { name: t('planning.dueTitle') }).getByRole('list', { name: t('planning.group.today') });
    await today.getByRole('button', { name: upToDate('planning.cancelNamed', { name: n.hive }) }).click();
    await tab.getByRole('dialog').getByRole('button', { name: t('planning.cancel'), exact: true }).click();
    await expect(tab.getByRole('status').filter({ hasText: t('planning.queued.cancel', { name: n.hive }) })).toBeVisible();

    // Here, with network: the planned inspection is recorded.
    await page.goto(hiveUrl);
    const planned = page.getByRole('region', { name: t('planning.title') });
    await planned.getByRole('link', { name: upToDate('planning.recordNamed', { name: n.hive }) }).click();
    await recordPlanned(page, undefined, () => vos.check('Mit Netz erfassen'));
    await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();

    // The second tab gets its network back: the cancel is a conflict.
    await other.setOffline(false);
    const conflict = tab.getByRole('link', { name: startsWith(t('queue.chip.conflicts_one', { count: 1 })) });
    await expect(conflict).toBeVisible({ timeout: 30_000 });
    await conflict.click();
    await expect(tab.getByRole('heading', { level: 1, name: t('queue.title') })).toBeVisible();
    await expect(tab.getByText(t('queue.reason.planClosed'))).toBeVisible();
    await expect(tab.getByText(t('queue.kind.plan.cancel'))).toBeVisible();
  } finally {
    await other.close();
  }
  await page.goto(hiveUrl);
  await expect(page.getByText(t('inspectionStatus.COMPLETED'), { exact: true }).first()).toBeVisible();
  await vos.check('Erledigt, nicht abgesagt');
});

// Browser check of imkerei-planung-erfassen-offline-9f6c and 0889: with
// network an inspection with strength and a hive planned for today with a
// note, the apiary page keeps both on the device → network off → the hive:
// "Durchsicht erfassen" opens the form completed, with the note and the
// strength carried, saved (waits) → the card suggests today + 7, "Planen"
// waits → planned anew with a note → network on → the chip goes; without
// a reload the hive shows the completed inspections and both plans.
test('Geplante Durchsicht ohne Netz erfassen', async ({ page, vos }, info) => {
  const n = names(info, 'Planung erfassen');
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  const planned = page.getByRole('region', { name: t('planning.title') });
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await page.getByLabel(t('observation.strength'), { exact: true }).fill('8');
  await page.getByLabel(t('observation.queenSeen'), { exact: true }).selectOption('yes');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: upToDate('inspection.detailTitle') })).toBeVisible();
  await crumbs.getByRole('link', { name: n.hive }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await plan(page, n.hive, day(0), 'Weiselzelle prüfen');
  await expect(planned.getByText('Weiselzelle prüfen')).toBeVisible();
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  const apiaryId = new URL(page.url()).pathname.split('/')[2]!;
  await expect.poll(() => snapshotLength(page, `plan:${apiaryId}`)).toBe(1);
  await expect.poll(() => snapshotLength(page, `hives:${apiaryId}`)).toBe(1);
  await expect.poll(() => snapshotLength(page, `insp:${apiaryId}`)).toBe(1);

  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await page.getByRole('link', { name: n.hive, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(planned.getByText('Weiselzelle prüfen')).toBeVisible();
  const record = planned.getByRole('link', { name: upToDate('planning.recordNamed', { name: n.hive }) });
  await expect(record).toBeVisible();
  await vos.check('Ohne Netz: Planung mit Notiz und Erfassen');
  await record.click();
  await expect(page.getByLabel(t('inspection.field.notes'), { exact: true })).toHaveValue('Weiselzelle prüfen');
  await expect(page.getByLabel(t('inspection.field.date'), { exact: true })).toHaveValue(todayPattern());
  await expect(page.getByLabel(t('observation.strength'), { exact: true })).toHaveValue('8');
  await expect(page.getByLabel(t('observation.queenSeen'), { exact: true })).toHaveValue('');
  await recordPlanned(page, undefined, async () => {
    await expect(page.getByText(t('offline.later'))).toBeVisible();
    await vos.check('Ohne Netz: geplante Durchsicht erfassen');
  });
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: t('hive.offline.inspectionQueued', { name: n.hive }) })).toBeVisible();
  await expect(planned.getByRole('link', { name: upToDate('planning.recordNamed', { name: n.hive }) })).toHaveCount(0);

  // The card: today + 7 (the frequency of a new hive, from hives:), "Planen" waits.
  const next = page.getByRole('region', { name: t('planNext.title') });
  await expect(next).toBeVisible();
  await expect(next.getByLabel(t('planning.field.day'))).toHaveValue(day(7));
  await expect(next.getByText(t('offline.later'))).toBeVisible();
  await vos.check('Ohne Netz: nächste Durchsicht vorgeschlagen');
  await next.getByRole('button', { name: t('planNext.plan'), exact: true }).click();
  await expect(next).toBeHidden();
  await expect(page.getByRole('status').filter({ hasText: t('planning.queued.plan', { name: n.hive }) })).toBeVisible();

  await plan(page, n.hive, day(3), 'Honigraum aufsetzen');
  await expect(planned.getByText('Honigraum aufsetzen')).toBeVisible();
  await expect(planned.getByRole('list', { name: t('planning.group.upcoming') }).getByRole('listitem')).toHaveCount(2);
  await expect(page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 3 })) })).toBeVisible();
  await vos.check('Ohne Netz: erfasst und neu geplant');

  // Network back: all go; the hive shows the server's state without a reload.
  await vos.offline(false);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  const upcoming = planned.getByRole('list', { name: t('planning.group.upcoming') });
  await expect(upcoming.getByText('Honigraum aufsetzen')).toBeVisible();
  await expect(upcoming.getByRole('listitem')).toHaveCount(2);
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toHaveCount(0);
  const done = page.getByRole('region', { name: t('inspection.listTitle') }).getByText(t('inspectionStatus.COMPLETED'), { exact: true });
  await expect(done).toHaveCount(2);
  await vos.check('Wieder mit Netz: erledigt und neu geplant');
});

// A planned inspection is recorded without network in a second context
// (unwatched: its 409 is expected) while the same plan is completed here
// with network on the same day; online, its queue shows the conflict and
// "Neu erfassen" saves its input as a second inspection.
test('Geplante Durchsicht ohne Netz erfassen: Konflikt', async ({ page, vos, browser }, info) => {
  const n = names(info, 'Erfassen Konflikt');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  const hiveUrl = page.url();
  await plan(page, n.hive, day(0));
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
    await expect.poll(() => snapshotLength(tab, `plan:${apiaryId}`)).toBe(1);
    await expect.poll(() => snapshotLength(tab, `hives:${apiaryId}`)).toBe(1);
    await other.setOffline(true);
    await tab.getByRole('link', { name: n.hive, exact: true }).first().click();
    await expect(tab.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
    await tab
      .getByRole('region', { name: t('planning.title') })
      .getByRole('link', { name: upToDate('planning.recordNamed', { name: n.hive }) })
      .click();
    await recordPlanned(tab, 'Vom zweiten Gerät');
    await expect(tab.getByRole('status').filter({ hasText: t('hive.offline.inspectionQueued', { name: n.hive }) })).toBeVisible();

    // Here, with network: the same plan is completed, same day, other notes.
    await page.goto(hiveUrl);
    await page
      .getByRole('region', { name: t('planning.title') })
      .getByRole('link', { name: upToDate('planning.recordNamed', { name: n.hive }) })
      .click();
    await recordPlanned(page, 'Von hier');
    await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();

    // The second context gets its network back: the recording is a conflict, not swallowed.
    await other.setOffline(false);
    const conflict = tab.getByRole('link', { name: startsWith(t('queue.chip.conflicts_one', { count: 1 })) });
    await expect(conflict).toBeVisible({ timeout: 30_000 });
    await conflict.click();
    await expect(tab.getByRole('heading', { level: 1, name: t('queue.title') })).toBeVisible();
    await expect(tab.getByText(t('queue.reason.planChanged'))).toBeVisible();
    await expect(tab.getByText(t('queue.kind.plan.record'))).toBeVisible();
    await tab.getByRole('button', { name: t('queue.again'), exact: true }).click();
    await expect(tab.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
    await expect(tab.getByLabel(t('inspection.field.notes'), { exact: true })).toHaveValue('Vom zweiten Gerät');
    await tab.getByRole('button', { name: t('action.save'), exact: true }).click();
    await expect(tab.getByRole('heading', { level: 1, name: upToDate('inspection.detailTitle') })).toBeVisible();
    await expect(tab.getByText('Vom zweiten Gerät')).toBeVisible();
    await tab.goto('/queue');
    await expect(tab.getByText(t('queue.empty'))).toBeVisible();
  } finally {
    await other.close();
  }
  await page.goto(hiveUrl);
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(page.getByRole('region', { name: t('inspection.listTitle') }).getByText(t('inspectionStatus.COMPLETED'), { exact: true })).toHaveCount(2);
  await vos.check('Zwei erledigte Durchsichten');
});
