import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The calendar in week and month, and a club event from the dialog to
// deleting it again. The event is named after its project: the four
// projects run side by side on the same core.
const t = texts('app');

test('Kalender', async ({ page, vos }, info) => {
  const title = `Versammlung ${info.project.name}`;
  await page.goto('/kalender');
  await expect(page.getByRole('heading', { level: 1, name: t('calendar.title') })).toBeVisible();
  await expect(page.getByRole('button', { name: t('calendar.viewWeek'), exact: true })).toHaveAttribute('aria-pressed', 'true');
  await vos.check('Woche');

  await page.getByRole('button', { name: t('calendar.event.new'), exact: true }).first().click();
  const dialog = page.getByRole('dialog', { name: t('calendar.event.newTitle') });
  await expect(dialog.getByLabel(t('calendar.event.titleDe'), { exact: true })).toBeFocused();
  await dialog.getByLabel(t('calendar.event.titleDe'), { exact: true }).fill(title);
  await dialog.getByLabel(t('calendar.event.location'), { exact: true }).fill('Vereinsheim');
  await vos.check('Termin anlegen');
  await dialog.getByRole('button', { name: t('calendar.event.create'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText(t('calendar.event.created'))).toBeVisible();
  await expect(page.getByRole('button', { name: t('calendar.event.editLabel', { title }) })).toBeVisible();

  await page.goto('/kalender?ansicht=monat');
  await expect(page.getByRole('button', { name: t('calendar.viewMonth'), exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.locator('[data-month] button[data-date]').first()).toBeVisible();
  await expect(page.getByRole('button', { name: t('calendar.event.editLabel', { title }) })).toBeVisible();
  await vos.check('Monat');

  await page.getByRole('button', { name: t('calendar.event.deleteLabel', { title }) }).click();
  const confirm = page.getByRole('alertdialog', { name: t('calendar.event.deleteTitle') });
  await confirm.getByRole('button', { name: t('calendar.event.delete'), exact: true }).click();
  await expect(confirm).toBeHidden();
  await expect(page.getByRole('button', { name: t('calendar.event.editLabel', { title }) })).toHaveCount(0);
});
