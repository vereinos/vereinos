import type { Page, Route } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { day, startsWith } from '../../src/i18n.ts';
import { answer, expectHelp, openMenuEntry, signIn, status, t } from './steps.ts';

// The settings: club data (every project writes the same values), the
// backup box (the first project ticks it, the others see the date), a
// notice of the tax office per project; then the banner "missing" is gone.
// Then the setup wizard (S4b-iii) from the menu through all five steps:
// everything is done by then, so "Weiter" saves the same club data again
// and "Fertig" leads to the donations with the message of a complete setup.
// On the way a refused save in step 2 shows the way back to the club data.

async function atStep(page: Page, step: number, key: string): Promise<void> {
  const heading = page.getByRole('heading', { level: 1, name: t(`setup.${key}.title`) });
  await expect(heading).toBeVisible();
  await expect(page.getByText(t('setup.step', { step, steps: 5 }), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('setup.later'), exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('setup.notNow'), exact: true })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/setup(\\?step=${step})?$`));
  if (step > 1) await expect(heading).toBeFocused();
}

test('Einrichtung', async ({ page, vos }) => {
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.settings');
  await expect(page.getByRole('heading', { level: 1, name: t('settings.title') })).toBeVisible();
  await expectHelp(page.locator('header'), 'einstellungen');
  await expect(page.getByRole('link', { name: t('settings.wizard'), exact: true })).toHaveAttribute('href', '/setup');
  await vos.check('Einstellungen');

  const club = page.locator('form', { has: page.getByRole('heading', { name: t('settings.club.title') }) });
  await club.getByLabel(t('settings.club.name'), { exact: true }).fill('TSV Musterstadt e. V.');
  await club.getByLabel(t('settings.club.street'), { exact: true }).fill('Sportweg 1');
  await club.getByLabel(t('settings.club.postcode'), { exact: true }).fill('09111');
  await club.getByLabel(t('settings.club.city'), { exact: true }).fill('Chemnitz');
  await club.getByLabel(t('settings.club.taxOffice'), { exact: true }).fill('Chemnitz-Süd');
  await club.getByLabel(t('settings.club.taxNumber'), { exact: true }).fill('215/123/45678');
  await club.getByLabel(t('settings.club.signer'), { exact: true }).fill('Kassenwartin Muster');
  await expect(club.getByLabel(t('settings.club.role'), { exact: true })).toHaveAttribute('placeholder', 'vorstand');
  await answer(club, t('question.fee_clause'), true);
  // S5-ii: the mail to members is off from the start and saved with the club data; no project switches it on.
  await expect(club.getByRole('switch', { name: t('settings.memberMail.label') })).not.toBeChecked();
  await expect(club.getByText(t('settings.memberMail.hint'), { exact: true })).toBeVisible();
  await expect(club.getByText(t('settings.memberMail.requires'), { exact: true })).toBeVisible();
  await expect(club.getByRole('link', { name: t('settings.memberMail.help'), exact: true })).toHaveAttribute('href', /\/hilfe\/spenden-mail$/);
  await expect(club.getByRole('link', { name: t('settings.memberMail.mailHelp'), exact: true })).toHaveAttribute('href', /\/hilfe\/e-mail$/);
  await vos.check('Vereinsdaten ausgefüllt');
  await club.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(status(page, t('settings.club.saved'))).toBeVisible();
  // The test core calls the club otherwise (ClubName in core/cmd/vos-testcore/register.go): a hint, the field stays.
  await expect(club.getByText(t('settings.club.coreNameDiffers', { name: 'Musterverein Testhausen e. V.' }), { exact: true })).toBeVisible();
  await expect(club.getByLabel(t('settings.club.name'), { exact: true })).toHaveValue('TSV Musterstadt e. V.');
  await vos.check('Vereinsname weicht vom Kern ab');

  // The backup: ticked here or by another project meanwhile.
  const box = page.getByRole('checkbox', { name: t('settings.backup.label') });
  if (await box.isVisible()) {
    await expect(page.getByText(t('settings.backup.hint'), { exact: true })).toBeVisible();
    await box.click();
  }
  await expect(page.getByText(startsWith(t('settings.backup.confirmed', { at: '§' }).split('§')[0]!))).toBeVisible();
  await vos.check('Sicherung bestätigt');

  await page.getByRole('button', { name: t('exemptions.create'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('exemptions.createTitle') });
  await dialog.getByLabel(t('exemptions.form.kind'), { exact: true }).selectOption('FREISTELLUNG');
  await dialog.getByLabel(t('exemptions.form.office'), { exact: true }).fill('Chemnitz-Süd');
  await dialog.getByLabel(t('exemptions.form.issued'), { exact: true }).fill(day(1));
  await dialog.getByLabel(t('exemptions.form.period'), { exact: true }).fill(String(Number(day().slice(0, 4)) - 2));
  await dialog.getByLabel(t('exemptions.form.purposes'), { exact: true }).fill('des Sports\nder Jugendhilfe');
  await dialog.getByRole('button', { name: t('exemptions.createSubmit'), exact: true }).click();
  // A day in the future stays at its field.
  await expect(dialog.getByLabel(t('exemptions.form.issued'), { exact: true })).toHaveAttribute('aria-invalid', 'true');
  await vos.check('Bescheid, Datum in der Zukunft');
  await dialog.getByLabel(t('exemptions.form.issued'), { exact: true }).fill(day(-30));
  await dialog.getByRole('button', { name: t('exemptions.createSubmit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('exemptions.created'))).toBeVisible();
  await expect(page.getByText(t('banner.exemption.missing'), { exact: true })).toHaveCount(0);
  await expect(page.getByText(startsWith(t('exemptions.validUntil', { date: '§' }).split('§')[0]!))).toBeVisible();
  await vos.check('Bescheid eingetragen, Frist');

  await openMenuEntry(page, 'app.name');
  await expect(page.getByText(t('banner.exemption.missing'), { exact: true })).toHaveCount(0);
  await vos.check('Zuwendungen ohne Fristbanner');

  await openMenuEntry(page, 'nav.setup');
  await atStep(page, 1, 'club');
  await expect(page.getByLabel(t('settings.club.name'), { exact: true })).toHaveValue('TSV Musterstadt e. V.');
  await vos.check('Einrichtung, Vereinsdaten');
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await atStep(page, 2, 'fee');
  await expect(page.getByRole('group', { name: t('question.fee_clause') }).getByRole('radio', { name: t('answer.yes') })).toBeChecked();
  await vos.check('Einrichtung, Mitgliedsbeitrag');

  // Club data the module refuses (as in a step opened without them): the
  // error of step 2 leads back to step 1. The answer is put back before,
  // so nothing else changes.
  vos.expectAnswer('/api/settings', 400);
  const refuse = (route: Route) =>
    route.request().method() === 'PUT' ? route.fulfill({ status: 400, json: { error: 'invalid', field: 'club_name' } }) : route.fallback();
  await page.route('**/api/settings', refuse);
  const fee = page.getByRole('group', { name: t('question.fee_clause') });
  await fee.getByRole('radio', { name: t('answer.no') }).check();
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  const needed = page.getByRole('alert').filter({ hasText: t('setup.club.needed') });
  await expect(needed).toBeVisible();
  await expect(page).toHaveURL(/\/setup\?step=2$/);
  await vos.check('Einrichtung, Mitgliedsbeitrag ohne Vereinsdaten');
  await page.unroute('**/api/settings', refuse);
  await fee.getByRole('radio', { name: t('answer.yes') }).check();
  await needed.getByRole('button', { name: t('setup.club.goTo'), exact: true }).click();
  await atStep(page, 1, 'club');
  await expect(needed).toHaveCount(0);
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await atStep(page, 2, 'fee');
  await expect(fee.getByRole('radio', { name: t('answer.yes') })).toBeChecked();

  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await atStep(page, 3, 'backup');
  await expect(page.getByText(startsWith(t('settings.backup.confirmed', { at: '§' }).split('§')[0]!))).toBeVisible();
  await vos.check('Einrichtung, Sicherung');
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await atStep(page, 4, 'exemption');
  await expect(page.getByText(t('setup.exemption.done'), { exact: true })).toBeVisible();
  await expect(page.getByText(t('issue.liability'), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('exemptions.create'), exact: true })).toBeVisible();
  await vos.check('Einrichtung, Bescheid');
  await page.getByRole('button', { name: t('action.next'), exact: true }).click();
  await atStep(page, 5, 'summary');
  await expect(page.getByText(t('setup.summary.complete'), { exact: true })).toBeVisible();
  await vos.check('Einrichtung, Zusammenfassung');
  await page.getByRole('button', { name: t('setup.finish'), exact: true }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(status(page, t('setup.closed.done'))).toBeVisible();
  await vos.check('Einrichtung abgeschlossen');
});
