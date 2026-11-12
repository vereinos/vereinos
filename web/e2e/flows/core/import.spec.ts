import { expect, test } from '../../src/check.ts';
import { MEMBERS, api } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';
import { ODS_MEDIA_TYPE, ods } from '../../src/ods.ts';

// The import wizard through its three steps up to the preview, with a
// look at the first step for an XLSX file, then the preview of a file
// with the id of a member, which lists its changes, and last an ODS file
// with two sheets: the choice of the sheet and the preview of the second.
// The flow
// neither imports (other flows count the members) nor stores the wizard
// ("Later" would put a card on the desk of the other views); the preview
// stores nothing. The core of the run has no AI set up, so the AI status
// and the suggestion are answered here (page.route): no AI service is
// reached.
const t = texts('app');

const file = [
  'Vorname;Nachname;Eintritt;Austritt;Bemerkung',
  'Greta;Probe;01.02.2020;;Kassenwartin',
  'Hans;Probe;2021-03-04;;',
  'Ida;Probe;31.02.2024;;',
  '',
].join('\r\n');

test('Import', async ({ page, vos }) => {
  await page.route('**/api/v1/club-import/suggestion', (route) =>
    route.fulfill({ json: { available: true, recipient: 'Mistral AI SAS', host: 'api.mistral.ai', country: 'FR', third_country: false } }),
  );
  await page.route('**/api/v1/club-import/members/suggestion', (route) =>
    route.fulfill({ json: { mapping: { given_name: 'Vorname', left_on: 'Austritt' } } }),
  );
  await page.goto('/verwaltung/import');
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.file.title') })).toBeVisible();
  await expect(page.getByRole('radio', { name: t('clubImport.sep.auto') })).toBeChecked();
  await vos.check('Datei');

  // An XLSX file has no separator; the flow goes on with the CSV file.
  await page.getByLabel(t('clubImport.file.label')).setInputFiles({
    name: 'mitglieder.xlsx',
    mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    buffer: Buffer.from('PK\x03\x04'),
  });
  await expect(page.getByText(t('clubImport.file.chosen', { name: 'mitglieder.xlsx' }))).toBeVisible();
  await expect(page.getByRole('radio', { name: t('clubImport.sep.auto') })).toHaveCount(0);
  await vos.check('Datei XLSX');

  await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'mitglieder.csv', mimeType: 'text/csv', buffer: Buffer.from(file) });
  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
  await expect(page.getByRole('combobox', { name: new RegExp(`^${t('clubImport.field.given_name')}`) })).toHaveValue('Vorname');
  await expect(page.getByRole('combobox', { name: new RegExp(`^${t('clubImport.field.left_on')}`) })).toHaveValue('Austritt');
  await expect(page.getByRole('heading', { level: 2, name: t('clubImport.mapping.sampleTitle') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('clubImport.ai.title') })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: t('clubImport.ai.headerConfirmed') })).not.toBeChecked();
  await page.getByRole('checkbox', { name: t('clubImport.ai.headerConfirmed') }).check();
  await page.getByRole('button', { name: t('clubImport.ai.suggest') }).click();
  await expect(page.getByText(t('clubImport.ai.suggested'), { exact: true })).toHaveCount(2);
  await vos.check('Zuordnung');

  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.preview.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('clubImport.preview.errorsTitle') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubImport.otherFile') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubImport.import'), exact: true })).toHaveCount(0);
  await vos.check('Vorschau');

  // A corrected list with the same columns and an ID column: the given
  // name of a member of the set-up, found by its id. The mapping of the
  // first file stays, so the ID column is chosen by hand. Only the preview
  // runs; nothing is changed.
  const anna = MEMBERS[0]!;
  const list = (await api(page, 'GET', '/api/v1/members?status=all&limit=500')) as {
    members: { id: string; given_name: string; family_name: string }[];
  };
  const id = list.members.find((m) => m.given_name === anna.given_name && m.family_name === anna.family_name)!.id;
  const corrected = ['Vorname;Nachname;Eintritt;Austritt;Bemerkung;ID', `Annabell;${anna.family_name};${anna.joined_on};;;${id}`, ''].join('\r\n');
  await page.getByRole('button', { name: t('clubImport.otherFile') }).click();
  await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'export.csv', mimeType: 'text/csv', buffer: Buffer.from(corrected) });
  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
  const idField = page.getByRole('combobox', { name: t('clubImport.field.id') });
  await expect(idField).toHaveValue('');
  await idField.selectOption('ID');
  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.preview.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('clubImport.preview.changesTitle') })).toBeVisible();
  await expect(page.getByRole('cell', { name: 'Annabell' })).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubImport.import'), exact: true })).toBeVisible();
  await vos.check('Vorschau Änderungen');

  // An ODS file of LibreOffice with two sheets. The first has the columns
  // of the mapping so far, so it applies; the second is suggested anew.
  await page.getByRole('button', { name: t('clubImport.back') }).click();
  await page.getByRole('button', { name: t('clubImport.back') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.file.title') })).toBeVisible();
  const workbook = ods({
    Aktive: [
      ['Vorname', 'Nachname', 'Eintritt', 'Austritt', 'ID'],
      ['Jola', 'Probe', '2022-05-06', '', ''],
    ],
    Ausgetreten: [
      ['Rufname', 'Zuname', 'Beitritt', 'Austritt'],
      ['Kai', 'Probe', '2019-01-02', '2024-12-31'],
      ['Lene', 'Probe', '2020-03-04', '2025-06-30'],
    ],
  });
  await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'mitglieder.ods', mimeType: ODS_MEDIA_TYPE, buffer: workbook });
  await expect(page.getByRole('radio', { name: t('clubImport.sep.auto') })).toHaveCount(0);
  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
  const sheet = page.getByRole('combobox', { name: t('clubImport.sheet.label') });
  await expect(sheet).toHaveValue('0');
  await expect(sheet.getByRole('option')).toHaveText(['Aktive', 'Ausgetreten']);
  await expect(page.getByRole('cell', { name: 'Jola' })).toBeVisible();
  await vos.check('Zuordnung ODS');

  await sheet.selectOption({ label: 'Ausgetreten' });
  await expect(page.getByRole('cell', { name: 'Lene' })).toBeVisible();
  await expect(page.getByRole('combobox', { name: new RegExp(`^${t('clubImport.field.given_name')}`) })).toHaveValue('Rufname');
  await expect(page.getByRole('combobox', { name: new RegExp(`^${t('clubImport.field.joined_on')}`) })).toHaveValue('Beitritt');
  await expect(page.getByRole('checkbox', { name: t('clubImport.ai.headerConfirmed') })).not.toBeChecked();
  await vos.check('Zuordnung ODS Blatt 2');
  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.preview.title') })).toBeVisible();
  await expect(page.locator('[data-import-summary]')).toContainText(
    t('clubImport.preview.summary_other', { count: 2, parts: t('clubImport.preview.part.new', { count: 2 }) }),
  );
  await vos.check('Vorschau ODS');
});
