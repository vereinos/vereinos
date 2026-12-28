import { expect, test } from '../../src/check.ts';
import { request, withLock } from '../../src/core.ts';
import { texts } from '../../src/i18n.ts';

// The export wizard through its three steps for the member list, then
// the columns and formats of the role assignments, of the club events and
// of the hive list and the medicine record of the beekeeping module, whose
// route scripts/browsercheck set without a running module: their kinds are
// listed, nothing is downloaded.
// "Later" and "Not now" run once with the hive list; the wizard state
// belongs to the account, so the views take turns (lock export-wizard) and
// no card stays for the desk of other flows.
const t = texts('app');
/** Matches an accessible name that starts with text, taken literally. */
const startsWith = (text: string) => new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`);

/** A module kind as GET /api/v1/club-export/kinds lists it. */
interface ModuleKind {
  key: string;
  name: Record<string, string>;
  module_name: Record<string, string>;
  column_names: Record<string, Record<string, string>>;
  columns: string[];
  preselected: string[];
  personal: string[];
  formats: string[];
}

test('Export', async ({ page, vos }) => {
  await withLock('export-wizard', async () => {
    await page.goto('/verwaltung/export');
    await expect(page.getByRole('heading', { level: 1, name: t('clubExport.kind.title') })).toBeVisible();
    await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.kind.members')}`) })).toBeChecked();
    await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.kind.role_assignments')}`) })).not.toBeChecked();
    await vos.check('Datenart');

    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('clubExport.columns.title') })).toBeVisible();
    await expect(page.getByRole('checkbox', { name: t('clubExport.column.members.given_name') })).toBeChecked();
    await expect(page.getByRole('checkbox', { name: t('clubExport.column.members.id') })).not.toBeChecked();
    const purpose = (p: string) => page.getByRole('radio', { name: startsWith(t(`clubExport.purpose.${p}.label`)) });
    await expect(purpose('view')).toBeChecked();
    await vos.check('Spalten und Filter');

    // For importing again: the columns come with the choice, JSON gets a hint.
    await purpose('import').check();
    await expect(page.getByRole('checkbox', { name: t('clubExport.column.members.id') })).toBeChecked();
    await expect(page.getByRole('checkbox', { name: t('clubExport.column.members.email') })).toBeChecked();
    await vos.check('Zum erneuten Einlesen');
    await page.getByRole('checkbox', { name: t('clubExport.column.members.email') }).uncheck();
    await expect(purpose('own')).toBeChecked();
    await purpose('import').check();
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    await page.getByRole('radio', { name: startsWith(t('clubExport.format.json.label')) }).check();
    await expect(page.locator('[data-export-no-import]')).toHaveText(t('clubExport.purpose.noImport', { format: 'JSON' }));
    await vos.check('Format ohne erneutes Einlesen');
    await page.getByRole('radio', { name: startsWith(t('clubExport.format.xlsx.label')) }).check();
    await expect(page.locator('[data-export-no-import]')).toHaveText('');
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await purpose('view').check();

    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('clubExport.format.title') })).toBeVisible();
    await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.format.xlsx.label')}`) })).toBeChecked();
    await expect(page.getByRole('heading', { level: 2, name: t('clubExport.summaryTitle') })).toBeVisible();
    await vos.check('Format');

    // Role assignments: no status filter, no vCard.
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await page.getByRole('radio', { name: new RegExp(`^${t('clubExport.kind.role_assignments')}`) }).check();
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    await expect(page.getByRole('checkbox', { name: t('clubExport.column.role_assignments.role_name'), exact: true })).toBeChecked();
    await expect(page.getByRole('radio', { name: t('clubExport.status.all') })).toHaveCount(0);
    await vos.check('Spalten der Rollenzuordnungen');
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.format.vcard.label')}`) })).toHaveCount(0);
    await expect(page.getByRole('radio', { name: startsWith(t('clubExport.format.ics.label')) })).toHaveCount(0);

    // Club events: privacy hint in step 2, iCalendar only there.
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await page.getByRole('radio', { name: new RegExp(`^${t('clubExport.kind.calendar')}`) }).check();
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    await expect(page.getByRole('checkbox', { name: t('clubExport.column.calendar.title'), exact: true })).toBeChecked();
    await expect(page.getByText(t('clubExport.columns.hint.calendar'))).toBeVisible();
    await vos.check('Spalten der Vereinstermine');
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    await page.getByRole('radio', { name: startsWith(t('clubExport.format.ics.label')) }).check();
    await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.format.vcard.label')}`) })).toHaveCount(0);
    await vos.check('Format der Vereinstermine');

    // The hive list: names and columns from the manifest of the module.
    const listed = (await request(page, 'GET', '/api/v1/club-export/kinds')).body as { kinds: ModuleKind[] };
    const hives = listed.kinds.find((k) => k.key === 'imkerei.hives');
    expect(hives, 'imkerei.hives in GET /kinds').toBeDefined();
    const kind = hives!;
    const column = (c: string) => kind.column_names[c]!.de!;
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await page.getByRole('radio', { name: startsWith(kind.name.de!) }).check();
    // The option itself carries the module name; the medicine record has the same.
    const option = (name: string) => page.locator('label', { has: page.getByRole('radio', { name: startsWith(name) }) });
    await expect(option(kind.name.de!).getByText(t('clubExport.kind.moduleHint', { module: kind.module_name.de! }))).toBeVisible();
    await vos.check('Datenart Völkerliste');
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    for (const c of kind.columns) {
      const box = page.getByRole('checkbox', { name: startsWith(column(c)) });
      if (kind.preselected.includes(c)) await expect(box).toBeChecked();
      else await expect(box).not.toBeChecked();
    }
    expect(kind.personal).toEqual(['notes']);
    await expect(page.getByText(t('clubExport.columns.personal'), { exact: true })).toHaveCount(1);
    await expect(page.getByRole('radio', { name: t('clubExport.status.all') })).toHaveCount(0);
    const personalHint = t('clubExport.columns.personalHint_one', { columns: t('clubExport.columns.quoted', { name: column('notes') }) });
    await expect(page.getByText(personalHint)).toHaveCount(0);
    await page.getByRole('checkbox', { name: startsWith(column('notes')) }).check();
    await expect(page.getByText(personalHint)).toBeVisible();
    await vos.check('Spalten der Völkerliste');
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    const formats = page.locator('input[name="vos-export-format"]');
    await expect(formats).toHaveCount(3);
    for (const f of ['xlsx', 'csv', 'json']) {
      await expect(page.getByRole('radio', { name: startsWith(t(`clubExport.format.${f}.label`)) })).toBeVisible();
    }
    await vos.check('Format der Völkerliste');

    // "Later" keeps the hive list with its columns; "Not now" forgets it.
    await page.getByRole('button', { name: t('clubExport.later'), exact: true }).click();
    await expect(page).toHaveURL(/\/$/);
    await page.goto('/verwaltung/export');
    await expect(page.getByRole('heading', { level: 1, name: t('clubExport.format.title') })).toBeVisible();
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await expect(page.getByRole('checkbox', { name: startsWith(column('notes')) })).toBeChecked();
    await expect(page.getByText(personalHint)).toBeVisible();
    await page.getByRole('button', { name: t('clubExport.back'), exact: true }).click();
    await expect(page.getByRole('radio', { name: startsWith(kind.name.de!) })).toBeChecked();
    await page.getByRole('button', { name: t('clubExport.notNow'), exact: true }).click();
    await expect(page).toHaveURL(/\/verwaltung$/);
    expect((await request(page, 'GET', '/api/v1/club-export/wizard')).body).toBeNull();

    // The medicine record: its preselection, supplier and administered by
    // marked as personal, with the hint once both are ticked.
    const book = listed.kinds.find((k) => k.key === 'imkerei.medicine_records');
    expect(book, 'imkerei.medicine_records in GET /kinds').toBeDefined();
    const records = book!;
    const recordColumn = (c: string) => records.column_names[c]!.de!;
    await page.goto('/verwaltung/export');
    await page.getByRole('radio', { name: startsWith(records.name.de!) }).check();
    await expect(page.getByRole('radio', { name: startsWith(records.name.de!) })).toBeChecked();
    await expect(option(records.name.de!).getByText(t('clubExport.kind.moduleHint', { module: records.module_name.de! }))).toBeVisible();
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    for (const c of records.columns) {
      const box = page.getByRole('checkbox', { name: startsWith(recordColumn(c)) });
      if (records.preselected.includes(c)) await expect(box).toBeChecked();
      else await expect(box).not.toBeChecked();
    }
    expect(records.personal).toEqual(['supplier', 'administered_by']);
    for (const c of records.personal) {
      await expect(page.getByRole('checkbox', { name: `${recordColumn(c)} ${t('clubExport.columns.personal')}` })).toBeVisible();
    }
    await expect(page.getByText(t('clubExport.columns.personal'), { exact: true })).toHaveCount(2);
    for (const c of records.personal) await page.getByRole('checkbox', { name: startsWith(recordColumn(c)) }).check();
    const quoted = records.personal.map((c) => t('clubExport.columns.quoted', { name: recordColumn(c) }));
    await expect(
      page.getByText(t('clubExport.columns.personalHint_other', { columns: new Intl.ListFormat('de', { type: 'conjunction' }).format(quoted) })),
    ).toBeVisible();
    await vos.check('Spalten des Bestandsbuchs');
    await page.getByRole('button', { name: t('clubExport.notNow'), exact: true }).click();
    await expect(page).toHaveURL(/\/verwaltung$/);
  });
});
