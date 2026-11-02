import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

// AK 9 of imkerei-am-stand-94f0: an apiary with two hives, hive 1 planned
// for today → "Runde starten" → hive 1 with tiles and steppers saved →
// hive 2 quick check, then "Jetzt nicht" → "1 von 2" → the planned
// inspection is completed (no second one), the quick check stands at hive 2.
// AK 8 of imkerei-sammel-durchsicht-64b6: at the same apiary a batch
// inspection with hive 2 moved up → hive 2 "Jetzt nicht" → hive 1 saved →
// hive 2 saved → "2 durchgesehen", no open batch left at the apiary.
test('Am Stand', async ({ page, vos }, info) => {
  const n = names(info, 'Am Stand');
  const first = `${n.hive} 1`;
  const second = `${n.hive} 2`;
  const crumbs = page.getByRole('navigation', { name: t('nav.breadcrumbs') });
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, first);

  // Plan hive 1 for today (no inspection yet, so the suggestion is today).
  const planned = page.getByRole('region', { name: t('planning.title') });
  await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  const plan = page.getByRole('dialog', { name: t('planning.planTitle', { name: first }) });
  await expect(plan).toBeVisible();
  await plan.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(plan).toBeHidden();
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toBeVisible();

  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await createHive(page, vos, second);
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();

  // The round, hive 1.
  const start = page.getByRole('button', { name: t('round.start'), exact: true });
  const box = (await start.boundingBox())!;
  expect(box.height).toBeGreaterThanOrEqual(48);
  await start.click();
  await expect(page.getByRole('heading', { level: 1, name: t('round.title', { name: n.apiary }) })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: first })).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: t('round.progress', { current: 1, total: 2, done: 0 }) })).toBeVisible();
  const queen = page.getByRole('button', { name: startsWith(t('round.queenSeen')) });
  expect((await queen.boundingBox())!.height).toBeGreaterThanOrEqual(76);
  await vos.check('Runde: Volk 1');
  await queen.click();
  await expect(queen).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('button', { name: startsWith(t('round.eggs')) }).click();
  const more = page.getByRole('button', { name: t('round.frames.more', { label: t('round.frames.brood') }) });
  expect((await more.boundingBox())!.height).toBeGreaterThanOrEqual(48);
  await more.click();
  await more.click();
  await page.getByRole('button', { name: t('round.frames.more', { label: t('round.frames.stores') }) }).click();
  await expect(page.getByRole('group', { name: t('round.frames.brood') }).getByRole('status')).toHaveText('2');
  await vos.check('Runde: Volk 1 erfasst');
  await page.getByRole('button', { name: t('round.saveNext'), exact: true }).click();

  // Hive 2: a quick check, then not now.
  await expect(page.getByRole('heading', { level: 2, name: second })).toBeVisible();
  await expect(page.getByText(t('round.saved', { name: first }))).toBeVisible();
  await page.getByRole('button', { name: t('quickCheck.open'), exact: true }).click();
  const quick = page.getByRole('dialog', { name: t('quickCheck.title', { name: second }) });
  await expect(quick).toBeVisible();
  const save = quick.getByRole('button', { name: t('action.save'), exact: true });
  await expect(save).toBeDisabled();
  await quick.getByRole('button', { name: t('observation.additional.calm'), exact: true }).click();
  await quick.getByLabel(t('quickCheck.note')).fill('Flugloch verengt');
  await expect(save).toBeEnabled();
  await vos.check('Schnellkontrolle');
  await save.click();
  await expect(quick).toBeHidden();
  await page.getByRole('button', { name: t('round.notNow'), exact: true }).click();

  // The end: one of two.
  await expect(page.getByRole('heading', { level: 1, name: t('round.finished') })).toBeVisible();
  await expect(page.getByText(startsWith(t('round.finishedText_other', { done: 1, total: 2, count: 0 }).replace(/ 0 .*$/, '')))).toBeVisible();
  await vos.check('Runde fertig');
  await page.getByRole('link', { name: t('round.back'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();

  // Hive 1: the planned inspection is completed, there is no second one.
  await page.getByRole('link', { name: first, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: first })).toBeVisible();
  await expect(planned.getByText(t('planning.none'))).toBeVisible();
  const inspections = page.getByRole('region', { name: t('inspection.listTitle') });
  await expect(inspections.getByRole('listitem')).toHaveCount(1);
  await expect(inspections.getByText(t('inspectionStatus.COMPLETED'), { exact: true })).toBeVisible();
  await vos.check('Volk 1 nach der Runde');

  // Hive 2: the quick check.
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await page.getByRole('link', { name: second, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: second })).toBeVisible();
  const checks = page.getByRole('region', { name: t('quickCheck.listTitle') });
  await expect(checks.getByText('Flugloch verengt')).toBeVisible();
  await expect(checks.getByText(t('observation.additional.calm'), { exact: true })).toBeVisible();
  await vos.check('Volk 2 mit Schnellkontrolle');

  // The batch inspection: hive 2 first.
  await crumbs.getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect(page.getByText(startsWith(t('batch.roundOrBatch').slice(0, 40)))).toBeVisible();
  const batchStart = page.getByRole('button', { name: t('batch.start'), exact: true });
  expect((await batchStart.boundingBox())!.height).toBeGreaterThanOrEqual(48);
  await batchStart.click();
  await expect(page.getByRole('heading', { level: 1, name: t('batch.newTitle') })).toBeVisible();
  const up = page.getByRole('button', { name: t('batch.up', { name: second }), exact: true });
  expect((await up.boundingBox())!.height).toBeGreaterThanOrEqual(48);
  await up.click();
  await expect(page.getByRole('listitem').filter({ hasText: second }).getByRole('button', { name: t('batch.up', { name: second }) })).toBeDisabled();
  await vos.check('Sammel-Durchsicht anlegen');
  await page.getByRole('button', { name: t('batch.create'), exact: true }).click();

  const hiveHeading = (name: string) => page.getByRole('heading', { level: 2, name, exact: true });
  const status = page.getByRole('status').filter({ hasText: t('batch.position', { position: 1, total: 2 }) });
  await expect(hiveHeading(second)).toBeVisible();
  await expect(status).toBeVisible();
  await vos.check('Sammel-Durchsicht: Volk 2');
  await page.getByRole('button', { name: t('batch.notNow'), exact: true }).click();

  // Hive 1, inspected today already by the round: the hint, the form stays.
  await expect(hiveHeading(first)).toBeVisible();
  await expect(page.getByText(t('round.doneEarlier'))).toBeVisible();
  await page.getByLabel(t('inspection.field.notes')).fill('Sammel-Durchsicht');
  await page.getByRole('button', { name: t('batch.saveNext'), exact: true }).click();
  await expect(hiveHeading(second)).toBeVisible();
  await expect(page.getByText(t('batch.saved', { name: first }))).toBeVisible();
  await page.getByRole('button', { name: t('batch.saveNext'), exact: true }).click();

  // The end: two inspected, nothing open at the apiary any more.
  await expect(page.getByRole('heading', { level: 1, name: t('batch.finished') })).toBeVisible();
  await expect(
    page.getByText(startsWith(t('batch.finishedText_other', { done: 2, left: 0, count: 0 }).replace(/ 0 .*$/, ''))),
  ).toBeVisible();
  await vos.check('Sammel-Durchsicht fertig');
  await page.getByRole('link', { name: t('batch.back'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  await expect(page.getByRole('button', { name: t('batch.start'), exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: t('batch.listTitle') })).toHaveCount(0);
});
