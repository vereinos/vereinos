import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The import wizard through its three steps up to the preview. The flow
// neither imports (other flows count the members) nor stores the wizard
// ("Later" would put a card on the desk of the other views); the preview
// stores nothing.
const t = texts('app');

const file = [
  'Vorname;Nachname;Eintritt;Austritt;Bemerkung',
  'Greta;Probe;01.02.2020;;Kassenwartin',
  'Hans;Probe;2021-03-04;;',
  'Ida;Probe;31.02.2024;;',
  '',
].join('\r\n');

test('Import', async ({ page, vos }) => {
  await page.goto('/verwaltung/import');
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.file.title') })).toBeVisible();
  await expect(page.getByRole('radio', { name: t('clubImport.sep.auto') })).toBeChecked();
  await vos.check('Datei');

  await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'mitglieder.csv', mimeType: 'text/csv', buffer: Buffer.from(file) });
  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
  await expect(page.getByRole('combobox', { name: new RegExp(`^${t('clubImport.field.given_name')}`) })).toHaveValue('Vorname');
  await expect(page.getByRole('combobox', { name: new RegExp(`^${t('clubImport.field.left_on')}`) })).toHaveValue('Austritt');
  await expect(page.getByRole('heading', { level: 2, name: t('clubImport.mapping.sampleTitle') })).toBeVisible();
  await vos.check('Zuordnung');

  await page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.preview.title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('clubImport.preview.errorsTitle') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubImport.otherFile') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubImport.import'), exact: true })).toHaveCount(0);
  await vos.check('Vorschau');
});
