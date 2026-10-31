import { expect, test } from '../../src/check.ts';
import { day, startsWith, todayPattern } from '../../src/i18n.ts';
import { createApiary, createHive, names, signIn, t, upToDate } from './steps.ts';

// AK 9 of 57c4: frequency 3 → plan an inspection (the suggestion is right)
// → "Heute" at the apiary → reschedule → call off → record one.
test('Planung', async ({ page, vos }, info) => {
  const n = names(info, 'Planung');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);

  const planned = page.getByRole('region', { name: t('planning.title') });
  await expect(planned.getByText(t('planning.none'))).toBeVisible();

  // How often: 3 days.
  await page.getByRole('button', { name: startsWith(t('planning.changeFrequency')) }).click();
  const often = page.getByRole('dialog', { name: t('planning.frequencyTitle', { name: n.hive }) });
  await expect(often).toBeVisible();
  await often.getByLabel(t('planning.field.frequency')).fill('3');
  await vos.check('Häufigkeit');
  await often.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(often).toBeHidden();
  await expect(page.getByText(t('planning.frequency_other', { count: 3 }), { exact: true })).toBeVisible();

  // Plan: no inspection yet, so the suggestion is today.
  await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  const plan = page.getByRole('dialog', { name: t('planning.planTitle', { name: n.hive }) });
  await expect(plan).toBeVisible();
  await expect(plan.getByText(t('planning.suggestNone'))).toBeVisible();
  await expect(plan.getByLabel(t('planning.field.day'))).toHaveValue(todayPattern());
  await vos.check('Durchsicht planen');
  await plan.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(plan).toBeHidden();
  await expect(planned.getByRole('list', { name: t('planning.group.today') })).toBeVisible();
  await vos.check('Geplant für heute');

  // At the apiary: due today.
  await page.getByRole('navigation', { name: t('nav.breadcrumbs') }).getByRole('link', { name: n.apiary }).click();
  await expect(page.getByRole('heading', { level: 1, name: n.apiary })).toBeVisible();
  const due = page.getByRole('region', { name: t('planning.dueTitle') });
  const today = due.getByRole('list', { name: t('planning.group.today') });
  await expect(today.getByRole('link', { name: n.hive, exact: true })).toBeVisible();
  await vos.check('Stand: heute fällig');

  // Reschedule to the day after tomorrow, from the apiary.
  await today.getByRole('button', { name: upToDate('planning.rescheduleNamed', { name: n.hive }) }).click();
  const move = page.getByRole('dialog', { name: upToDate('planning.rescheduleTitle', { name: n.hive }) });
  await expect(move).toBeVisible();
  await move.getByLabel(t('planning.field.day')).fill(day(2));
  await vos.check('Verschieben');
  await move.getByRole('button', { name: t('planning.reschedule'), exact: true }).click();
  await expect(move).toBeHidden();
  await expect(due.getByText(t('planning.nothingDue'))).toBeVisible();
  await vos.check('Stand: nichts fällig');

  // Call off, on the page of the hive.
  await page.getByRole('link', { name: n.hive }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: n.hive })).toBeVisible();
  const upcoming = planned.getByRole('list', { name: t('planning.group.upcoming') });
  await expect(upcoming).toBeVisible();
  await upcoming.getByRole('button', { name: upToDate('planning.cancelNamed', { name: n.hive }) }).click();
  const cancel = page.getByRole('dialog', { name: upToDate('planning.cancelTitle', { name: n.hive }) });
  await expect(cancel).toBeVisible();
  await vos.check('Absagen');
  await cancel.getByRole('button', { name: t('planning.cancel'), exact: true }).click();
  await expect(cancel).toBeHidden();
  await expect(planned.getByText(t('planning.none'))).toBeVisible();
  await expect(page.getByText(t('inspectionStatus.CANCELLED'), { exact: true })).toBeVisible();
  await vos.check('Abgesagt');

  // Plan again and record it from its row.
  await planned.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(plan).toBeVisible();
  await plan.getByRole('button', { name: t('planning.plan'), exact: true }).click();
  await expect(plan).toBeHidden();
  await planned.getByRole('link', { name: upToDate('planning.recordNamed', { name: n.hive }) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('inspection.editTitle') })).toBeVisible();
  await page.getByLabel(t('inspection.field.notes'), { exact: true }).fill('Planmäßig durchgesehen');
  await vos.check('Geplante Durchsicht erfassen');
  await page.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: upToDate('inspection.detailTitle') })).toBeVisible();
  await expect(page.getByText('Planmäßig durchgesehen')).toBeVisible();
  await vos.check('Durchsicht erfasst');
});
