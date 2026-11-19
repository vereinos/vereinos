import { expect, test } from '../../src/check.ts';
import { createApiary, createHive, names, signIn, t } from './steps.ts';

// W4: the queen of a hive. A hive without queen → "Königin eintragen":
// step 1 (year with live colour, marked), step 2 (date, line, summary) →
// the section shows colour as dot and text and the history → the
// inspection form shows the hint beside "Königin gesehen" → "Umweiseln"
// opens the assistant with the previous queen named.
test('Königin', async ({ page, vos }, info) => {
  const n = names(info, 'Königin');
  await signIn(page, vos);
  await createApiary(page, vos, n.apiary);
  await createHive(page, vos, n.hive);
  const hiveUrl = new URL(page.url()).pathname;
  const section = page.locator('section', { has: page.getByRole('heading', { level: 2, name: t('queen.title'), exact: true }) });
  await expect(section.getByText(t('queen.none'))).toBeVisible();
  await vos.check('Volk ohne Königin');

  await section.getByRole('link', { name: t('queen.add') }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('queen.form.titleNew') })).toBeVisible();
  await page.getByLabel(t('queen.form.year'), { exact: true }).fill('2025');
  await expect(page.getByText(t('queen.form.yearColorLive', { color: t('queen.color.BLUE') }))).toBeVisible();
  await page.getByLabel(t('queen.form.marked'), { exact: true }).check();
  await expect(page.getByText(t('queen.form.colorLive', { color: t('queen.color.BLUE') }))).toBeVisible();
  await vos.check('Königin eintragen: Schritt 1');
  await page.getByRole('button', { name: t('queen.form.next') }).click();
  await expect(page.getByRole('heading', { level: 2, name: t('queen.form.step2') })).toBeFocused();
  await page.getByLabel(t('queen.form.line'), { exact: true }).fill('Carnica');
  await vos.check('Königin eintragen: Schritt 2');
  await page.getByRole('button', { name: t('queen.form.save') }).click();

  await expect(page).toHaveURL(new RegExp(`${hiveUrl}$`));
  await expect(section.getByText(t('queen.color.BLUE')).first()).toBeVisible();
  await expect(section.getByText(t('queen.history.event.INSTALL'))).toBeVisible();
  await vos.check('Volk mit Königin');

  await page.goto(`${hiveUrl}/inspections/create`);
  await expect(page.getByTestId('queen-hint')).toContainText(
    t('queen.hint.markedColor', { color: t('queen.colorLower.BLUE'), year: '2025' }),
  );
  await vos.check('Durchsicht mit Hinweis zur Königin');

  await page.goto(`${hiveUrl}/queen`);
  await expect(page.getByRole('heading', { level: 1, name: t('queen.form.titleRequeen') })).toBeVisible();
  await vos.check('Umweiseln');
});
