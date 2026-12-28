import { expect, test } from '../../src/check.ts';
import { MEMBERS, api } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';
import { ODS_MEDIA_TYPE, ods } from '../../src/ods.ts';

// The import wizard through its steps up to the preview, with a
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

// A list with contact data as a spreadsheet leaves it: no joining dates,
// zeros dropped, a person twice. It runs through every question to the
// preview with its warnings, then the preview of an exported list with
// other contact data. Nothing is imported. The set-up turned every detail
// on; a club where they are off: core/import-einschalten.
test('Import mit Kontaktdaten', async ({ page, vos }) => {
  // A phone shows only a part of a step, so its screenshots go part by part.
  const parts = async (step: string, selectors: Record<string, string>) => {
    if (!test.info().project.use.hasTouch) return;
    for (const [name, selector] of Object.entries(selectors)) {
      await page.locator(selector).evaluate((el) => el.scrollIntoView({ block: 'start' }));
      await vos.look(`${step} ${name}`);
    }
  };
  const [anna, , clara] = MEMBERS;
  const list = ods({
    Mitglieder: [
      ['Mitgliedsnr.', 'Vorname', 'Nachname', 'Eintritt', 'E-Mail', 'Telefon', 'Straße', 'PLZ', 'Ort', 'Land'],
      [101, 'Emil', 'Erfunden', '', 'emil@example.org', '371 5550101', 'Lindenweg 3', 1067, 'Dresden', ''],
      [102, 'Emil', 'Erfunden', '', '', '371 5550102', 'Lindenweg 3', 1067, 'Dresden', ''],
      [103, 'Frieda', 'Erfunden', '2022-05-06', 'frieda@example.org', '+49 371 5550103', 'Am Markt 7', 9111, 'Chemnitz', 'Deutschland'],
      [104, 'Gerd', 'Erfunden', '', '', '49 371 5550104', 'Lindenweg 5, 09111 Chemnitz', '', '', ''],
      [105, anna!.given_name, anna!.family_name, '', '', '', '', '', '', ''],
      ['', clara!.given_name, clara!.family_name, clara!.joined_on, 'clara@example.org', '', '', '', '', ''],
    ],
  });
  await page.goto('/verwaltung/import');
  await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'mitglieder.ods', mimeType: ODS_MEDIA_TYPE, buffer: list });
  const next = page.getByRole('button', { name: t('clubImport.next'), exact: true });
  await vos.check('Kontaktdaten 1 Datei');
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
  await expect(page.getByRole('combobox', { name: t('memberFields.label.postal_code') })).toHaveValue('PLZ');
  await expect(page.getByRole('combobox', { name: t('memberFields.label.member_number') })).toHaveValue('Mitgliedsnr.');
  await vos.check('Kontaktdaten 2 Spalten');
  await next.click();

  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.questions.title') })).toBeVisible();
  const question = (key: string) => page.locator(`[data-import-question="${key}"]`);
  await expect(page.locator('[data-import-question] input:checked')).toHaveCount(0);
  await expect(question('enable')).toHaveCount(0);
  await expect(question('duplicates')).toHaveCount(0);
  await expect(question('postal_code')).toContainText(t('clubImport.questions.example', { from: '1067', to: '01067' }));
  await expect(question('phone')).toContainText(t('clubImport.questions.example', { from: '371 5550101', to: '0371 5550101' }));
  await vos.check('Kontaktdaten 3 Rückfragen');
  await parts('Kontaktdaten 3', {
    Datum: '[data-import-question="joined_on"]',
    Postleitzahl: '[data-import-question="postal_code"]',
    Telefon: '[data-import-question="phone"]',
  });
  await next.click();
  await expect(page.locator('[data-import-message]')).toHaveText(t('clubImport.questions.missing.message'));
  await expect(question('joined_on')).toBeFocused();
  await vos.check('Kontaktdaten 3 ohne Antwort');

  await page.getByLabel(t('clubImport.questions.joinedOn.label')).fill('2020-01-01');
  await question('postal_code').getByRole('radio', { name: t('clubImport.questions.postalCode.no') }).check();
  await question('phone').getByRole('radio', { name: t('clubImport.questions.yes') }).check();
  await next.click();
  await expect(question('duplicates')).toBeFocused();
  await expect(question('duplicates')).toContainText(
    t('clubImport.questions.duplicates.detail', { field: t('clubImport.fieldShort.email'), value: 'emil@example.org' }),
  );
  await vos.check('Kontaktdaten 4 Doppelte');
  await parts('Kontaktdaten 4', { Doppelte: '[data-import-question="duplicates"]' });

  // With the keyboard: the second row is the same person.
  const second = page.locator('[data-import-duplicate="3"]');
  await second.getByRole('radio', { name: t('clubImport.questions.duplicates.own') }).check();
  await expect(second.getByLabel(t('clubImport.questions.duplicates.ownDate', { line: 3 }))).toBeVisible();
  await vos.check('Kontaktdaten 4 eigenes Datum');
  await second.getByRole('radio', { name: t('clubImport.questions.duplicates.own') }).press('ArrowDown');
  await expect(second.getByRole('radio', { name: t('clubImport.questions.duplicates.omit') })).toBeChecked();
  await expect(page.locator('[data-import-duplicate="2"]').getByRole('radio', { name: t('clubImport.questions.duplicates.omit') })).toBeDisabled();
  await vos.check('Kontaktdaten 4 beantwortet');
  await next.click();

  // Without the zeros the postal codes are errors.
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.preview.title') })).toBeVisible();
  await expect(page.locator('[data-import-errors] tbody tr')).toHaveCount(2);
  await expect(page.getByRole('button', { name: t('clubImport.import'), exact: true })).toHaveCount(0);
  await vos.check('Kontaktdaten 5 Vorschau mit Fehlern');
  await parts('Kontaktdaten 5', { Fehler: '[data-import-errors]' });
  await page.getByRole('button', { name: t('clubImport.back') }).click();
  await question('postal_code').getByRole('radio', { name: t('clubImport.questions.yes') }).check();
  await next.click();

  await expect(page.locator('[data-import-summary]')).toContainText(t('clubImport.preview.part.omitted', { count: 1 }));
  await expect(page.locator('[data-import-errors]')).toHaveCount(0);
  await expect(page.locator('[data-import-name-warnings]')).toContainText(`${anna!.given_name} ${anna!.family_name}`);
  await expect(page.locator('[data-import-without-contacts] h2')).toHaveText(t('clubImport.preview.contacts.title_one', { count: 1 }));
  await expect(page.locator('[data-import-contact-rows] li')).toHaveText([
    t('clubImport.contactRows.row', { line: 7, name: `${clara!.given_name} ${clara!.family_name}` }),
  ]);
  await expect(page.locator('[data-import-phones]')).toContainText('49 371 5550104');
  await expect(page.locator('[data-import-number-hint]')).toBeVisible();
  await expect(page.locator('[data-import-combined]')).toBeVisible();
  await expect(page.getByRole('button', { name: t('clubImport.import'), exact: true })).toBeVisible();
  await vos.check('Kontaktdaten 5 Vorschau mit Warnungen');
  await parts('Kontaktdaten 5', {
    Namen: '[data-import-name-warnings]',
    'Ohne Kontaktdaten': '[data-import-without-contacts]',
    Prüfen: '[data-import-check]',
  });

  // This notice does not leave the wizard: its way to the export is on the
  // page after the import (core/import-einschalten).
  const links = page.locator('[data-import-without-contacts]').getByRole('link');
  await expect(links).toHaveText([t('clubImport.contactRows.link')]);
  await expect(links).toHaveAttribute('href', /^#/);

  // An exported list with other contact data for a member: the changes.
  const all = (await api(page, 'GET', '/api/v1/members?status=all&limit=500')) as { members: { id: string; given_name: string; family_name: string }[] };
  const id = all.members.find((m) => m.given_name === anna!.given_name && m.family_name === anna!.family_name)!.id;
  const edited = ['id;Vorname;Nachname;Mitgliedsnummer;E-Mail;Postleitzahl', `${id};;;4711;anna.beispiel-neue-adresse@example.org;09112`, ''].join('\r\n');
  await expect(page.getByRole('button', { name: t('clubImport.otherFile') })).toBeVisible();
  await page.goto('/verwaltung/import');
  await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'export.csv', mimeType: 'text/csv', buffer: Buffer.from(edited) });
  await next.click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
  await expect(page.getByRole('combobox', { name: t('memberFields.label.member_number') })).toHaveValue('Mitgliedsnummer');
  await next.click();
  await expect(page.locator('[data-import-changes] tbody tr')).toHaveCount(3);
  await expect(page.locator('[data-import-changes]')).toContainText('4711');
  await vos.check('Kontaktdaten 6 Vorschau Änderungen');
  await parts('Kontaktdaten 6', { Änderungen: '[data-import-changes]' });
});

// Two people with the same name and joining date in the file, and a list
// of members with other joining dates: the choice and the confirmation, up
// to the button. Nothing is imported; core/import-einschalten does that.
test('Import gleicher Namen', async ({ page, vos }) => {
  const next = page.getByRole('button', { name: t('clubImport.next'), exact: true });
  const open = async (lines: string[]) => {
    await page.goto('/verwaltung/import');
    const buffer = Buffer.from(['Vorname;Nachname;Eintritt;E-Mail', ...lines, ''].join('\r\n'));
    await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'mitglieder.csv', mimeType: 'text/csv', buffer });
    await next.click();
    await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
    await next.click();
  };
  const look = async (name: string, selector: string) => {
    if (!test.info().project.use.hasTouch) return;
    await page.locator(selector).evaluate((el) => el.scrollIntoView({ block: 'end' }));
    await vos.look(name);
  };

  await open(['Karl;Erfunden;2019-05-01;karl.senior@example.org', 'Karl;Erfunden;2019-05-01;karl.junior@example.org']);
  const set = page.locator('[data-import-duplicate-set="2"]');
  const distinct = set.getByRole('radio', { name: t('clubImport.questions.duplicates.distinctBoth') });
  await expect(distinct).not.toBeChecked();
  await vos.check('Gleiche Namen Frage');
  await look('Gleiche Namen Auswahl', '[data-import-duplicate-set="2"]');
  // With the keyboard, taken back, and chosen again.
  await distinct.press('Space');
  await expect(distinct).toBeChecked();
  await set.getByRole('button', { name: t('clubImport.questions.duplicates.reset') }).press('Enter');
  await expect(distinct).not.toBeChecked();
  await expect(distinct).toBeFocused();
  await distinct.press('Space');
  await vos.check('Gleiche Namen beantwortet');
  await look('Gleiche Namen gewählt', '[data-import-duplicate-set="2"]');
  await next.click();
  await expect(page.locator('[data-import-summary]')).toContainText(t('clubImport.preview.part.new', { count: 2 }));
  await expect(page.getByRole('button', { name: t('clubImport.import'), exact: true })).toBeVisible();
  await vos.check('Gleiche Namen Vorschau');

  // One of the two is in the member list already: the way out is in the error.
  const known = MEMBERS[0]!;
  await open(['alt', 'neu'].map((n) => `${known.given_name};${known.family_name};${known.joined_on};${n}@example.org`));
  await page.getByRole('radio', { name: t('clubImport.questions.duplicates.distinctBoth') }).check();
  await next.click();
  await expect(page.locator('[data-import-errors] tbody tr')).toHaveCount(2);
  await expect(page.locator('[data-import-errors]')).toContainText(t('clubImport.code.namesake_in_register'));
  await vos.check('Gleiche Namen einer schon da');
  await look('Gleiche Namen einer schon da Fehler', '[data-import-errors]');

  await open(MEMBERS.map((m) => `${m.given_name};${m.family_name};2001-01-01;`));
  const confirm = page.getByRole('checkbox', { name: t('clubImport.confirmNames.label_other', { count: MEMBERS.length }) });
  await expect(confirm).not.toBeChecked();
  await expect(page.locator('[data-import-confirm-names]').getByRole('link', { name: t('clubImport.contactSteps.toExport') })).toHaveAttribute('href', /auswahl=kontaktdaten$/);
  await vos.check('Bekannte Namen Vorschau');
  await look('Bekannte Namen Bestätigung', '[data-import-confirm-names]');
  await page.getByRole('button', { name: t('clubImport.import'), exact: true }).click();
  await expect(confirm).toBeFocused();
  await expect(confirm).toHaveAccessibleDescription(new RegExp(t('clubImport.confirmNames.required')));
  await vos.check('Bekannte Namen ohne Häkchen');
  await look('Bekannte Namen Fehler', '[data-import-confirm-names]');
  await confirm.press('Space');
  await expect(page.getByText(t('clubImport.confirmNames.required'))).toHaveCount(0);
  await vos.check('Bekannte Namen bestätigt');
});
