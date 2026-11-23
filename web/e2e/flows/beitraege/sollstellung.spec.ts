import { expect, test } from '../../src/check.ts';
import { expectHelp, member, openMenuEntry, plain, signIn, slot, t } from './steps.ts';

// The charge run: a yearly rate for "Erwachsene" from January of the
// year of the project (2022 to 2025, one per project: all share one
// module), the Sollstellung of that year from the Sollliste: preview with
// count, sum, sum per department and the hint about the fee types without
// a rate (Jugend, Tennis: the flow saetze sets rates only from 2028), the
// confirmation with count and sum, then the Sollliste of the year with
// the twelve charges. The hint about payers is not counted: the flow
// zahler changes payers meanwhile.
test('Sollstellung', async ({ page, vos }, info) => {
  const year = 2022 + slot(info);
  await signIn(page, vos);
  await expectHelp(page, 'sollstellung');

  // The rate the run needs.
  await openMenuEntry(page, 'nav.rates');
  await page.getByRole('button', { name: t('rates.createFor', { feeType: 'Erwachsene' }), exact: true }).click();
  const create = page.getByRole('dialog', { name: t('rates.createTitle', { feeType: 'Erwachsene' }) });
  await create.getByLabel(t('rates.field.amount'), { exact: true }).fill('120');
  await create.getByLabel(t('rates.field.kind'), { exact: true }).selectOption('YEAR');
  await create.getByLabel(t('rates.field.validFrom'), { exact: true }).fill(`${year}-01`);
  await create.getByLabel(t('rates.field.dueDays'), { exact: true }).fill('30');
  await create.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(create).toBeHidden();

  // Sollliste → Sollstellung for the year.
  await openMenuEntry(page, 'nav.charges');
  await page.getByRole('link', { name: t('charges.run'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('run.title') })).toBeVisible();
  await expectHelp(page, 'sollstellung');
  await page.getByLabel(t('period.kind'), { exact: true }).selectOption('YEAR');
  await page.getByLabel(t('period.year'), { exact: true }).selectOption(String(year));
  await vos.check('Sollstellung, Zeitraum');
  await page.getByRole('button', { name: t('run.preview'), exact: true }).click();
  const preview = page.getByRole('region', { name: t('run.step2', { period: String(year) }) });
  await expect(preview).toBeVisible();
  const text = async () => plain((await preview.textContent()) ?? '');
  await expect.poll(text).toContain(`${t('run.count')}12`);
  await expect.poll(text).toContain(`${t('run.total')}1.440,00 €`);
  await expect.poll(text).toContain(`Hauptverein${t('run.departmentSum_other', { count: 12, total: '1.440,00 €' })}`);
  await expect.poll(text).toContain(t('hint.fee_type_without_rate_other', { count: 8 }));
  await expect.poll(text).toContain(t('run.feeTypes', { names: 'Jugend, Tennis' }));
  await expect.poll(text).toContain(member(4).name);
  await vos.check('Vorschau');

  // Confirm: count and sum in the question, the focus on "Abbrechen".
  await preview.getByRole('button', { name: t('run.create'), exact: true }).click();
  const confirm = page.getByRole('dialog', { name: t('run.confirmTitle') });
  await expect(confirm).toBeVisible();
  await expect
    .poll(async () => plain((await confirm.textContent()) ?? ''))
    .toContain(t('run.confirmText_other', { period: String(year), count: 12, total: '1.440,00 €' }));
  await expect(confirm.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await vos.check('Bestätigen');
  await confirm.getByRole('button', { name: t('run.confirm'), exact: true }).click();

  // The Sollliste of the year.
  await expect(page).toHaveURL(new RegExp(`/\\?period=${year}$`));
  await expect(page.getByText(t('run.created_other', { count: 12 }), { exact: true })).toBeVisible();
  await expect(page.getByText(t('charges.count_other', { count: 12 }), { exact: true })).toBeVisible();
  await expect(page.getByText(member(0).name, { exact: true })).toBeVisible();
  await expect(page.getByText(member(12).name, { exact: true })).toHaveCount(0);
  await vos.check('Sollliste nach der Sollstellung');

  // Filtered by the department without a rate: nothing, and it says so.
  await page.getByLabel(t('charges.department'), { exact: true }).selectOption({ label: 'Tennis' });
  await expect(page.getByText(t('charges.empty', { period: String(year) }), { exact: true })).toBeVisible();
  await vos.check('Sollliste, Abteilung ohne Posten');
});
