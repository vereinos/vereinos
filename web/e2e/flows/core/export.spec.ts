import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The export wizard through its three steps for the member list, then
// the columns and formats of the role assignments and of the club events. The flow neither stores the
// wizard ("Later" would put a card on the desk of the other views) nor
// downloads.
const t = texts('app');
/** Matches an accessible name that starts with text, taken literally. */
const startsWith = (text: string) => new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`);

test('Export', async ({ page, vos }) => {
  await page.goto('/verwaltung/export');
  await expect(page.getByRole('heading', { level: 1, name: t('clubExport.kind.title') })).toBeVisible();
  await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.kind.members')}`) })).toBeChecked();
  await expect(page.getByRole('radio', { name: new RegExp(`^${t('clubExport.kind.role_assignments')}`) })).not.toBeChecked();
  await vos.check('Datenart');

  await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('clubExport.columns.title') })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: t('clubExport.column.members.given_name') })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: t('clubExport.column.members.id') })).not.toBeChecked();
  await vos.check('Spalten und Filter');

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
});
