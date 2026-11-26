import { day, startsWith } from '../../src/i18n.ts';
import { expect, test } from '../../src/check.ts';
import { atStep, BANK, expectHelp, menu, nextStep, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// The setup on its pages: the fiscal years and the settings on /settings,
// an account of its own per project (code from the slot) with an opening
// balance below zero, a category created and deactivated, and a cost
// centre without a department. All projects share one module, so each
// takes its own code and names. Then the setup wizard (F2a-iii) from the
// button on /settings through all five steps: everything is set up by
// then (setupByWizard), so "Weiter" saves the settings again and "Fertig"
// leads to the cash book with its message.
/** The help page of the setup. */
const SETUP_HELP = 'finanzen-einrichten';

test('Einrichtung', async ({ page, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const year = Number(day().slice(0, 4));
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.setup');
  await expect(page.getByRole('heading', { level: 1, name: t('settings.title') })).toBeVisible();
  await expectHelp(page.locator('header'), '', t('help.link'), SETUP_HELP);
  await expect(page.getByText(t('settings.subtitle'), { exact: true })).toBeVisible();

  // The fiscal years: the year of today is open (setupByWizard).
  const years = page.getByRole('region', { name: t('settings.years.title') });
  await expect(years.getByText(String(year), { exact: true })).toBeVisible();
  await expectHelp(years, 'geschaeftsjahr', t('help.link'), SETUP_HELP);

  // The settings as they are: small business, the default role.
  const settings = page.getByRole('form', { name: t('settings.form.title') });
  await expectHelp(settings, 'einstellungen', t('help.link'), SETUP_HELP);
  await settings.getByRole('group', { name: t('settings.form.smallBusiness') }).getByRole('radio', { name: t('answer.yes'), exact: true }).check();
  const role = settings.getByLabel(t('settings.form.role'), { exact: true });
  await expect(role).toHaveAttribute('placeholder', 'vorstand');
  await role.fill('');
  await settings.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(status(page, t('settings.form.saved'))).toBeVisible();
  await vos.check('Einrichten');

  // An account of its own with an opening balance below zero.
  const code = `E${n}`;
  const name = `Probekonto ${n}`;
  await page.getByRole('link', { name: startsWith(t('settings.cards.accounts')) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('accounts.title') })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.setup'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expectHelp(page.locator('header'), 'konten', t('help.link'), SETUP_HELP);
  const create = page.getByRole('button', { name: t('accounts.create'), exact: true });
  await create.click();
  const dialog = page.getByRole('dialog', { name: t('accounts.form.createTitle') });
  await dialog.getByLabel(t('accounts.form.code'), { exact: true }).fill(code);
  await dialog.getByLabel(t('accounts.form.name'), { exact: true }).fill(name);
  await dialog.getByRole('radio', { name: t('accounts.kind.CASH'), exact: true }).check();
  await dialog.getByRole('button', { name: t('accounts.form.create'), exact: true }).click();
  const mode = dialog.getByRole('group', { name: t('accounts.form.cashMode') });
  await expect(mode).toHaveAttribute('aria-invalid', 'true');
  await expect(mode.getByRole('radio', { name: t('accounts.cashMode.LEDGER'), exact: true })).toBeFocused();
  await vos.check('Konto anlegen, Modus der Barkasse fehlt');
  await dialog.getByRole('radio', { name: t('accounts.kind.BANK'), exact: true }).check();
  await dialog.getByLabel(t('accounts.form.iban'), { exact: true }).fill('0815');
  await dialog.getByRole('button', { name: t('accounts.form.create'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('accounts.created', { code }))).toBeVisible();
  await expect(create).toBeFocused();

  const opening = page.getByRole('button', { name: t('accounts.openingLabel', { code, year }), exact: true });
  await opening.click();
  const openingDialog = page.getByRole('dialog', { name: t('accounts.form.openingTitle', { code, year }) });
  await expectHelp(openingDialog, 'anfangsbestand', t('accounts.form.openingHelp'), SETUP_HELP);
  const amount = openingDialog.getByLabel(t('form.amount'), { exact: true });
  // A bank account: the full keyboard, since the decimal keypad of iOS has no minus.
  await expect(amount).toHaveAttribute('inputmode', 'text');
  await amount.fill('-12,50');
  await vos.check('Anfangsbestand');
  await openingDialog.getByRole('button', { name: t('action.save'), exact: true }).click();
  await expect(openingDialog).toBeHidden();
  await expect(opening).toBeFocused();
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain('\u221212,50 € (überzogen)');
  await vos.check('Konten mit Anfangsbestand');

  // A category of its own, then deactivated after a question.
  await openMenuEntry(page, 'nav.setup');
  await page.getByRole('link', { name: startsWith(t('settings.cards.categories')) }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('categories.title') })).toBeVisible();
  await expectHelp(page.locator('header'), 'kategorien', t('help.link'), SETUP_HELP);
  await expect(page.getByText(t('categories.template.applied', { name: t('categories.template.name.SPORT') }), { exact: true })).toBeVisible();
  const category = `Probe ${n}`;
  await page.getByRole('button', { name: t('categories.create'), exact: true }).click();
  const catDialog = page.getByRole('dialog', { name: t('categories.form.createTitle') });
  await catDialog.getByLabel(t('categories.form.nameDe'), { exact: true }).fill(category);
  await catDialog.getByLabel(t('categories.form.key'), { exact: true }).fill(`probe_${n}`);
  await catDialog.getByRole('radio', { name: t('categories.directionName.IN'), exact: true }).check();
  await expect(catDialog.getByRole('checkbox', { name: t('categories.form.sport'), exact: true })).toBeVisible();
  await catDialog.getByRole('radio', { name: t('categories.directionName.OUT'), exact: true }).check();
  await expect(catDialog.getByRole('checkbox', { name: t('categories.form.sport'), exact: true })).toHaveCount(0);
  await catDialog.getByLabel(t('categories.form.area'), { exact: true }).selectOption('IDEELL');
  await vos.check('Kategorie anlegen');
  await catDialog.getByRole('button', { name: t('categories.form.create'), exact: true }).click();
  await expect(catDialog).toBeHidden();
  await expect(status(page, t('categories.created', { name: category }))).toBeVisible();
  const edit = page.getByRole('button', { name: t('categories.editLabel', { name: category }), exact: true });
  await edit.click();
  await page
    .getByRole('dialog', { name: t('categories.form.editTitle', { name: category }) })
    .getByRole('button', { name: t('action.deactivate'), exact: true })
    .click();
  const question = page.getByRole('dialog', { name: t('categories.deactivateTitle', { name: category }) });
  await vos.check('Kategorie deaktivieren, Rückfrage');
  await question.getByRole('button', { name: t('action.deactivate'), exact: true }).click();
  await expect(question).toBeHidden();
  await expect(status(page, t('categories.deactivated', { name: category }))).toBeVisible();
  await expect(edit).toHaveCount(0);

  // A cost centre without a department.
  const costCenter = `Vorhaben ${n}`;
  await expectHelp(page.getByRole('region', { name: t('costCenters.title') }), 'kostenstellen', t('help.link'), SETUP_HELP);
  await page.getByRole('button', { name: t('costCenters.create'), exact: true }).click();
  const ccDialog = page.getByRole('dialog', { name: t('costCenters.form.createTitle') });
  const department = ccDialog.getByLabel(t('costCenters.form.department'), { exact: true });
  await expect(department).toBeEnabled();
  await expect(department).toHaveValue('');
  await ccDialog.getByLabel(t('costCenters.form.name'), { exact: true }).fill(costCenter);
  await vos.check('Kostenstelle anlegen');
  await ccDialog.getByRole('button', { name: t('costCenters.form.create'), exact: true }).click();
  await expect(ccDialog).toBeHidden();
  await expect(status(page, t('costCenters.created', { name: costCenter }))).toBeVisible();
  await expect(page.getByText(costCenter, { exact: true })).toBeVisible();
  await vos.check('Kategorien und Kostenstellen');

  // The setup wizard, every step.
  await openMenuEntry(page, 'nav.setup');
  await page.getByRole('link', { name: t('settings.wizard'), exact: true }).click();
  // Without ?step the wizard resumes at the first open step (here mostly the summary); then step by step from 1.
  await expect(page).toHaveURL(/\/setup$/);
  await expect(page.locator('[data-setup-wizard]')).toBeVisible();
  await page.goto('/setup?step=1');
  await atStep(page, 1, 'fiscal_year', false);
  const intro = page.locator('[data-setup-intro]');
  await expect(menu(page).getByRole('link', { name: t('nav.setup'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(page.getByText(t('setup.hint'), { exact: true })).toBeVisible();
  await expectHelp(intro, 'geschaeftsjahr', t('help.link'), SETUP_HELP);
  await expect(page.getByText(t('setup.fiscal_year.done', { year }), { exact: true })).toBeVisible();
  await vos.check('Assistent, Geschäftsjahr');

  await nextStep(page, 2, 'accounts');
  await expectHelp(intro, 'konten', t('help.link'), SETUP_HELP);
  // The account of this project is not booked: its opening balance can still change.
  await expect(page.getByRole('button', { name: t('accounts.openingLabel', { code, year }), exact: true })).toBeVisible();
  // K1 is booked by the other flows by now (or soon): either its note or its button.
  await expect(
    page.getByRole('button', { name: t('accounts.openingLabel', { code: BANK.code, year }), exact: true }).or(page.getByText(t('accounts.openingLocked'), { exact: true }).first()),
  ).toBeVisible();
  await expect(page.getByRole('button', { name: t('accounts.create'), exact: true })).toBeVisible();
  await vos.check('Assistent, Konten');

  await nextStep(page, 3, 'categories');
  await expectHelp(intro, 'kategorien', t('help.link'), SETUP_HELP);
  await expect(page.getByRole('link', { name: t('setup.categories.toList'), exact: true })).toHaveAttribute('href', '/categories?from=setup');
  await page.getByText(t('setup.categories.costCenters'), { exact: true }).click();
  await expect(page.getByText(costCenter, { exact: true })).toBeVisible();
  await vos.check('Assistent, Kategorien mit Kostenstellen');

  await nextStep(page, 4, 'settings');
  await expectHelp(intro, 'einstellungen', t('help.link'), SETUP_HELP);
  await expect(page.getByLabel(t('settings.form.role'), { exact: true })).toHaveAttribute('placeholder', 'vorstand');
  await vos.check('Assistent, Einstellungen');

  // "Weiter" saves the settings.
  await nextStep(page, 5, 'summary');
  await expectHelp(intro, 'assistent', t('help.link'), SETUP_HELP);
  await expect(page.getByRole('button', { name: t('setup.summary.goLabel', { step: t('setup.settings.title') }), exact: true })).toBeVisible();
  await vos.check('Assistent, Zusammenfassung');
  await page.getByRole('button', { name: t('setup.finish'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  // Another project may have an account of its own without an opening balance just now.
  const missingPrefix = t('setup.closed.doneMissing', { missing: '§' }).split('§')[0]!;
  await expect(status(page, t('setup.closed.done')).or(page.getByRole('status').filter({ hasText: startsWith(missingPrefix) }))).toBeVisible();
  await vos.check('Kassenbuch nach dem Assistenten');
});
