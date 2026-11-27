import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { expectHelp, menu, openMenuEntry, signIn, t } from './steps.ts';

// The closing of the running year, only reading: all four projects share
// one database and the year is not over yet, so nothing is closed here
// (closing, its record, the print view and a request to reopen run in the
// pass "Vorjahr" with a database of its own, flows/finanzen-vorjahr). The page
// is reached from the overview, says "year_ended" is not met with the day
// it will be, keeps "Jahr abschließen" locked with the reason beside it
// and links every section of its help.
test('Jahresabschluss', async ({ page, vos }) => {
  test.setTimeout(120_000);
  const year = Number(day().slice(0, 4));
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.overview');
  await page.getByRole('link', { name: t('overview.closingLabel', { year }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/closing\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('closing.titleYear', { year }) })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toHaveAttribute('aria-current', 'page');

  const ended = page.locator('[data-check="year_ended"]');
  await expect(ended).toContainText(t('closing.checks.failed'));
  await expect(ended).toContainText(t('closing.check.year_ended.title'));
  const close = page.getByRole('button', { name: t('closing.close.button', { year }), exact: true });
  await expect(close).toBeDisabled();
  await expect(page.locator('#closing-why')).toHaveText(t('closing.close.whyChecks'));

  await expectHelp(page.locator('header'), 'abschluss', t('help.link'), 'finanzen-abschluss');
  await expectHelp(page.locator('main'), 'pruefliste', t('closing.checks.help'), 'finanzen-abschluss');
  await expectHelp(page.locator('main'), 'bankbestand', t('closing.bank.help'), 'finanzen-abschluss');
  await vos.check('Jahresabschluss offen');
});
