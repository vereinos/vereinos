import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

// AK 11 of imkerei-offline-dda3: an apiary opened online → network off →
// in the round hive 1 saved and a quick check of hive 2 → chip "2 warten"
// → network on → the chip goes → inspection and quick check stand at the
// hives. Then reloading without network: the service worker answers with
// the app shell and the apiary list comes from the snapshot.
test('Ohne Netz', async ({ page, vos }, info) => {
  const n = names(info, 'Ohne Netz');
  const first = `${n.hive} 1`;
  const second = `${n.hive} 2`;
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  const chip = page.getByRole('link', { name: startsWith(t('queue.chip.waiting_other', { count: 2 })) });
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, first);
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await createHive(page, vos, second);
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();

  // The round, loaded online; then the network goes.
  await page.getByRole('button', { name: t('round.start'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('round.title', { name: n.apiary }) })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: first })).toBeVisible();
  await vos.offline(true);
  await expect(page.getByText(t('offline.banner'))).toBeVisible();
  const save = page.getByRole('button', { name: t('round.saveNext'), exact: true });
  await expect(save).toBeEnabled();
  await page.getByRole('button', { name: startsWith(t('round.queenSeen')) }).click();
  await vos.check('Ohne Netz: Runde');
  await save.click();
  await expect(page.getByRole('heading', { level: 2, name: second })).toBeVisible();
  await expect(page.getByText(t('round.savedOffline', { name: first }))).toBeVisible();

  // Hive 2: a quick check without network.
  await page.getByRole('button', { name: t('quickCheck.open'), exact: true }).click();
  const quick = page.getByRole('dialog', { name: t('quickCheck.title', { name: second }) });
  await expect(quick).toBeVisible();
  await quick.getByRole('button', { name: t('observation.additional.calm'), exact: true }).click();
  await quick.getByLabel(t('quickCheck.note')).fill('Ohne Netz notiert');
  await vos.check('Ohne Netz: Schnellkontrolle');
  await quick.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(quick).toBeHidden();
  await expect(chip).toBeVisible();
  await vos.check('Ohne Netz: 2 warten');

  // The queue page lists both.
  await chip.click();
  await expect(page.getByRole('heading', { level: 1, name: t('queue.title') })).toBeVisible();
  const list = page.getByRole('list', { name: t('queue.title') });
  await expect(list.getByRole('listitem')).toHaveCount(2);
  // The page itself shows no chip that leads to it.
  await expect(chip).toHaveCount(0);
  await vos.check('Warteschlange');

  // Network back: both go out.
  await vos.offline(false);
  await expect(page.getByText(t('queue.empty'))).toBeVisible({ timeout: 30_000 });
  await vos.check('Wieder mit Netz: übertragen');

  // Hive 1: the inspection; hive 2: the quick check.
  await page.goto('/apiaries');
  await page.getByRole('link', { name: n.apiary, exact: true }).click();
  await page.getByRole('link', { name: first, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: first })).toBeVisible();
  const inspections = page.getByRole('region', { name: t('inspection.listTitle') });
  await expect(inspections.getByRole('listitem')).toHaveCount(1);
  await expect(inspections.getByText(t('inspectionStatus.COMPLETED'), { exact: true })).toBeVisible();
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await page.getByRole('link', { name: second, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: second })).toBeVisible();
  const checks = page.getByRole('region', { name: t('quickCheck.listTitle') });
  await expect(checks.getByText('Ohne Netz notiert')).toBeVisible();
  await vos.check('Volk 2 mit Schnellkontrolle');

  // Reloading without network: the shell from the service worker, the
  // apiaries from the snapshot, no top bar needed.
  await page.goto('/apiaries');
  await expect(page.getByRole('heading', { level: 1, name: t('apiary.listTitle') })).toBeVisible();
  await page.evaluate(async () => {
    await navigator.serviceWorker.ready;
  });
  await page.reload();
  await expect.poll(() => page.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);
  await vos.offline(true);
  await page.reload();
  await expect(page.getByText(startsWith(t('offline.snapshot', { time: '\u0000' }).split('\u0000')[0]!))).toBeVisible();
  await expect(page.getByRole('link', { name: n.apiary, exact: true })).toBeVisible();
  await vos.check('Neu geladen ohne Netz');
  await page.getByRole('listitem').filter({ hasText: n.apiary }).getByRole('button', { name: t('round.start'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('round.title', { name: n.apiary }) })).toBeVisible();
  await vos.check('Runde ohne Netz nach Neuladen');
  await vos.offline(false);
});
