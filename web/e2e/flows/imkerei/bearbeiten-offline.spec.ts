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

/** On the page of a hive: "Durchsicht erfassen" with notes and, with feed, a feeding of that own feed type; ends on the inspection. */
async function recordInspection(page: Page, vos: Vos, notes: string, feed?: string) {
  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill(notes);
  if (feed) {
    await page.getByRole('button', { name: t('actionList.add'), exact: true }).click();
    const action = page.getByRole('dialog');
    await action.getByLabel(t('actionForm.type'), { exact: true }).selectOption('FEEDING');
    await action.getByLabel(t('actionForm.feeding.feedType'), { exact: true }).selectOption({ label: feed });
    await action.getByLabel(t('actionForm.feeding.amount'), { exact: true }).fill('2');
    await action.getByLabel(t('actionForm.feeding.unit'), { exact: true }).selectOption('l');
    await vos.check('Fütterung mit eigener Sorte');
    await action.getByRole('button', { name: t('actionForm.apply'), exact: true }).click();
    await expect(action).toBeHidden();
  }
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(detailHeading(page)).toBeVisible();
}

/** On the page of an inspection: "Bearbeiten", new notes, "Speichern"; ends on the inspection. */
async function editNotes(page: Page, notes: string, check?: () => Promise<void>) {
  await page.getByRole('link', { name: t('action.edit'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.editTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill(notes);
  await check?.();
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(detailHeading(page)).toBeVisible();
}

// Browser check of imkerei-bearbeiten-offline-ae6d: with network a hive
// with an inspection (notes, a feeding of an own feed type), the apiary
// page keeps it on the device → network off → hive (its list from the device),
// the inspection, "Bearbeiten" → new notes ("Änderung ohne Netz
// gespeichert", chip "1 wartet") → a second edit, still "1 wartet" →
// network on → the chip goes, the server has the second notes and the
// feeding as it was.
test('Durchsicht ohne Netz bearbeiten', async ({ page, vos }, info) => {
  const n = names(info, 'Bearbeiten offline');
  const feed = `Sirup ${info.project.name} ${Date.now() % 1_000_000}`;
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const oneWaits = page.getByRole('link', { name: startsWith(t('queue.chip.waiting_one', { count: 1 })) });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  await signIn(page, vos);

  // An own feed type.
  await page.goto('/feed-types');
  await expect(page.getByRole('heading', { level: 1, name: t('feedTypes.title') })).toBeVisible();
  await page.getByRole('button', { name: t('feedTypes.create'), exact: true }).click();
  const create = page.getByRole('dialog', { name: t('feedTypes.createTitle') });
  await expect(create).toBeVisible();
  await create.getByLabel(t('feedTypes.field.label'), { exact: true }).fill(feed);
  await create.getByLabel(t('feedTypes.field.sugarContent'), { exact: true }).fill('70');
  await create.getByLabel(t('feedTypes.field.density'), { exact: true }).fill('1,3');
  await vos.check('Futtersorte anlegen');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();

  await page.goto('/apiaries');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.listTitle') })).toBeVisible();
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await recordInspection(page, vos, 'Erste Notiz', feed);

  // The apiary page, with network, keeps the inspection and the feed types on the device.
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  const apiaryId = new URL(page.url()).pathname.split('/')[2]!;
  await expect.poll(() => snapshotLength(page, `insp:${apiaryId}`)).toBe(1);
  await expect.poll(() => snapshotLength(page, `feed:${apiaryId}`)).toBeGreaterThan(0);
  await expect.poll(() => snapshotLength(page, `hives:${apiaryId}`)).toBe(1);

  // Without network: hive, its latest inspections, the inspection.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await page.getByRole('link', { name: n.hive, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  // The hive page loaded before keeps its place; its list of inspections comes from the device.
  const recent = page.getByRole('region', { name: t('inspection.listTitle') });
  await expect(recent.getByText(t('inspection.offline.recentHint'))).toBeVisible();
  await expect(recent.getByRole('link', { name: /\d/ })).toHaveCount(1);
  // The click scrolled the page; at the top the sticky bar covers no breadcrumb.
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Ohne Netz: Volk mit letzten Durchsichten');
  await recent.getByRole('link', { name: /\d/ }).first().click();
  await expect(detailHeading(page)).toBeVisible();
  await expect(page.getByText('Erste Notiz')).toBeVisible();
  await expect(page.getByText(feed, { exact: false })).toBeVisible();
  // Deleting works without network too (imkerei-loeschen-offline-8044).
  await expect(page.getByRole('button', { name: t('action.delete'), exact: true })).toBeEnabled();
  await vos.check('Ohne Netz: Durchsicht');

  // First edit.
  await editNotes(page, 'Zweite Notiz', async () => {
    await expect(page.getByText(t('offline.later'))).toBeVisible();
    await vos.check('Ohne Netz: Durchsicht bearbeiten');
  });
  await expect(page.getByRole('status').filter({ hasText: t('inspection.offline.editQueued') })).toBeVisible();
  await expect(page.getByText('Zweite Notiz')).toBeVisible();
  await expect(page.getByText(t('inspection.offline.pending'), { exact: true })).toBeVisible();
  await expect(oneWaits).toBeVisible();
  await vos.check('Ohne Netz: Änderung wartet');

  // Second edit: it replaces the first one.
  await editNotes(page, 'Dritte Notiz');
  await expect(page.getByText('Dritte Notiz')).toBeVisible();
  await expect(oneWaits).toBeVisible();
  await vos.check('Ohne Netz: zweite Änderung, weiter 1 wartet');

  // Network back: it goes; the server has the last notes and the feeding as it was.
  await vos.offline(false);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  await page.reload();
  await expect(detailHeading(page)).toBeVisible();
  await expect(page.getByText('Dritte Notiz')).toBeVisible();
  await expect(page.getByText(feed, { exact: false })).toBeVisible();
  await expect(page.getByText(t('inspection.offline.pending'), { exact: true })).toHaveCount(0);
  await vos.check('Wieder mit Netz: Durchsicht mit der letzten Änderung');
});

// An edit waits without network in a second browser context (unwatched:
// its 409 is expected, Chrome logs refused answers in the console) while
// the same inspection is changed here with network; then the second one
// goes online, its queue shows the conflict, and "Meine Änderung anwenden"
// puts its notes on the server.
test('Durchsicht ohne Netz bearbeiten: Konflikt', async ({ page, vos, browser }, info) => {
  const n = names(info, 'Bearbeiten Konflikt');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  await recordInspection(page, vos, 'Basis');
  const inspectionUrl = page.url();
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
    await editNotes(tab, 'Vom zweiten Gerät');
    await expect(tab.getByRole('status').filter({ hasText: t('inspection.offline.editQueued') })).toBeVisible();

    // Here, with network: the same inspection changes.
    await page.goto(inspectionUrl);
    await expect(detailHeading(page)).toBeVisible();
    await editNotes(page, 'Von hier');
    await expect(page.getByText('Von hier')).toBeVisible();

    // The second context gets its network back: its edit is a conflict.
    await other.setOffline(false);
    const conflict = tab.getByRole('link', { name: startsWith(t('queue.chip.conflicts_one', { count: 1 })) });
    await expect(conflict).toBeVisible({ timeout: 30_000 });
    await conflict.click();
    await expect(tab.getByRole('heading', { level: 1, name: t('queue.title') })).toBeVisible();
    await expect(tab.getByText(t('queue.reason.inspectionChanged'))).toBeVisible();
    await expect(tab.getByText(t('queue.kind.inspection.edit'))).toBeVisible();
    await expect(tab.getByRole('button', { name: t('queue.takeServer'), exact: true })).toBeVisible();
    await tab.getByRole('button', { name: t('queue.applyMine'), exact: true }).click();
    const apply = tab.getByRole('dialog', { name: t('queue.applyTitle') });
    await expect(apply).toBeVisible();
    await expect(apply.getByText(t('queue.applyText', { fields: t('queue.field.notes') }))).toBeVisible();
    await apply.getByRole('button', { name: t('queue.apply'), exact: true }).click();
    await expect(tab.getByText(t('queue.empty'))).toBeVisible({ timeout: 30_000 });
  } finally {
    await other.close();
  }
  await page.reload();
  await expect(detailHeading(page)).toBeVisible();
  await expect(page.getByText('Vom zweiten Gerät')).toBeVisible();
  await vos.check('Die Änderung des zweiten Geräts steht auf dem Server');
});

// Browser check of imkerei-bearbeiten-offline-b-bf45: with network a hive,
// the apiary page keeps it on the device → network off → "Durchsicht
// erfassen" with notes A (waits in the queue) → the hive lists it under its
// latest inspections with "wartet" → the inspection says "Noch nicht
// übertragen", with "Löschen" → "Bearbeiten" → notes B, still "1 wartet"
// → network on → the server has exactly one inspection, with notes B.
test('Wartende neue Durchsicht ohne Netz bearbeiten', async ({ page, vos }, info) => {
  const n = names(info, 'Neue offline');
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const oneWaits = page.getByRole('link', { name: startsWith(t('queue.chip.waiting_one', { count: 1 })) });
  const anyChip = page.locator('[aria-live="polite"] a[href="/queue"]');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  // The apiary page, with network, keeps the hive on the device.
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  const apiaryId = new URL(page.url()).pathname.split('/')[2]!;
  await expect.poll(() => snapshotLength(page, `hives:${apiaryId}`)).toBe(1);

  // Without network: a new inspection with notes A waits.
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  await page.getByRole('link', { name: n.hive, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await page.getByRole('link', { name: t('inspection.create'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.createTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill('Notiz A');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  await expect(oneWaits).toBeVisible();

  // The hive lists it with "wartet"; it opens from the device.
  const unsent = page.getByRole('listitem').filter({ hasText: t('inspection.offline.pending') });
  await expect(unsent).toHaveCount(1);
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Ohne Netz: Volk mit wartender neuer Durchsicht');
  await unsent.getByRole('link').click();
  await expect(detailHeading(page)).toBeVisible();
  await expect(page.getByText('Notiz A')).toBeVisible();
  await expect(page.getByText(t('inspection.offline.unsent'))).toBeVisible();
  // Deleting works without network too (imkerei-loeschen-offline-8044).
  await expect(page.getByRole('button', { name: t('action.delete'), exact: true })).toBeEnabled();
  await vos.check('Ohne Netz: wartende neue Durchsicht');

  // The edit replaces what waits.
  await editNotes(page, 'Notiz B', async () => {
    await expect(page.getByText(t('offline.later'))).toBeVisible();
    await vos.check('Ohne Netz: wartende neue Durchsicht bearbeiten');
  });
  await expect(page.getByRole('status').filter({ hasText: t('inspection.offline.editQueued') })).toBeVisible();
  await expect(page.getByText('Notiz B')).toBeVisible();
  await expect(oneWaits).toBeVisible();
  await vos.check('Ohne Netz: Änderung der neuen Durchsicht, weiter 1 wartet');

  // Network back: one POST with notes B.
  await vos.offline(false);
  await expect(anyChip).toHaveCount(0, { timeout: 30_000 });
  await page.reload();
  await expect(detailHeading(page)).toBeVisible();
  await expect(page.getByText('Notiz B')).toBeVisible();
  await expect(page.getByText(t('inspection.offline.unsent'))).toHaveCount(0);
  await crumbs.getByRole('link', { name: n.hive }).click();
  const list = page.getByRole('region', { name: t('inspection.listTitle') });
  await expect(list.getByRole('link', { name: /\d/ })).toHaveCount(1);
  await vos.check('Wieder mit Netz: genau eine Durchsicht mit Notiz B');
});
