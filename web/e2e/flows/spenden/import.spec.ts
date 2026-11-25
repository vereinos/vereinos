import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { answer, expectHelp, member, openMenuEntry, signIn, slot, status, t } from './steps.ts';

/**
 * A made-up CSV file of the project: a member of the register (by number)
 * and a new external. amount is the amount of the external's row, so a
 * wrong one gives a row error.
 */
function csv(n: number, amount: string): Buffer {
  const m = member(8 + n);
  const rows = [
    'Datum;Betrag;Zahlart;Mitgliedsnummer;Name;Straße;PLZ;Ort',
    `${day(-40 - n)};${30 + n},00;Überweisung;${m.number};;;;`,
    `${day(-50 - n)};${amount};bar;;Import Beispiel ${n + 1};Ahornweg ${n + 1};0912${n};Chemnitz`,
  ];
  return Buffer.from(rows.join('\n') + '\n', 'utf8');
}

// The import: the table of the columns with its help, a file with an
// error (preview with row, field and text, "Übernehmen" off), the
// corrected file, the two questions for the rows without their own
// answer, then taking it.
test('Import', async ({ page, vos }, info) => {
  const n = slot(info);
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.import');
  await expect(page.getByRole('heading', { level: 1, name: t('import.title') })).toBeVisible();
  await expectHelp(page.locator('header'), 'import');
  await expectHelp(page.locator('main'), 'import-spalten', t('import.columnsHelp'));
  await vos.check('Import, Spalten');

  const file = page.getByLabel(t('import.file.label'), { exact: true });
  await file.setInputFiles({ name: `alt-${n}.csv`, mimeType: 'text/csv', buffer: csv(n, '1.234') });
  await page.getByRole('button', { name: t('import.preview'), exact: true }).click();
  await expect(page.getByText(t('import.errorLine', { line: 3, field: t('import.field.amount'), text: t('import.row.ambiguous_amount') }), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('import.take_other', { count: 2 }), exact: true })).toBeDisabled();
  await vos.check('Import, Vorschau mit Fehler');

  await file.setInputFiles({ name: `alt-${n}.csv`, mimeType: 'text/csv', buffer: csv(n, `${40 + n},00`) });
  await page.getByRole('button', { name: t('import.preview'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('import.previewTitle') })).toBeVisible();
  await expect(page.getByText(t('import.warningLine', { line: 3, text: t('import.warning.no_address') }))).toHaveCount(0);
  const questions = page.locator('section', { has: page.getByRole('heading', { name: t('import.questionsTitle') }) });
  const take = page.getByRole('button', { name: t('import.take_other', { count: 2 }), exact: true });
  await expect(take).toBeDisabled();
  await expect(questions.getByRole('radio', { checked: true })).toHaveCount(0);
  await vos.check('Import, Vorschau mit Fragen');
  await answer(questions, t('import.question', { question: t('question.consideration') }), false);
  await answer(questions, t('import.question', { question: t('question.member_obligation') }), false);
  await expect(take).toBeEnabled();
  await take.click();
  await expect(status(page, t('import.done', { donations: 2, donors: '§' }).split('§')[0]!)).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('import.previewTitle') })).toHaveCount(0);
  await vos.check('Import übernommen');
});
