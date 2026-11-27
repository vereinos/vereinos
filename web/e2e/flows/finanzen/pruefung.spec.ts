import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { accountLabel, BANK, bookIt, expectHelp, input, menu, openMenuEntry, signIn, slot, t } from './steps.ts';

/** The sections of the audit page, in the order of the page. */
const SECTIONS = ['closing', 'chain', 'reversals', 'differences', 'late', 'reopenings', 'changes', 'imports'] as const;

// The audit of the running year, only reading: all four projects share
// one database, and the year is neither over nor closed, so no draft, no
// signature and no note come about here (vitest covers them with a fake
// API; the pass "Vorjahr", flows/finanzen-vorjahr, has a closed year, its
// audit is in "Später" of F10-i). Anna
// books an income on the bank account first, so that she certainly kept
// the books of the year (me.conflict): the page says why she cannot
// audit, offers no "Prüfentwurf anlegen" and still shows every section.
test('Kassenprüfung', async ({ page, vos }, info) => {
  test.setTimeout(120_000);
  const n = slot(info);
  const year = Number(day().slice(0, 4));
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.book');
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(`3${n},00`);
  await input(page, 'form.text').fill(`Prüfung-Probe ${n}`);
  await bookIt(page);

  await openMenuEntry(page, 'nav.overview');
  await page.getByRole('link', { name: t('overview.audit', { year }), exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/audit\\?year=${year}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('audit.titleYear', { year }) })).toBeVisible();
  await expect(menu(page).getByRole('link', { name: t('nav.overview'), exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(page.getByText(t('audit.intro'), { exact: true })).toBeVisible();
  await expect(page.locator('section[aria-labelledby="audit-steps"] ol li')).toHaveText(['one', 'two', 'three', 'four'].map((k) => t(`audit.steps.${k}`)));

  for (const id of SECTIONS) {
    const title = t(`audit.facts.${id}`);
    await expect(page.locator(`[data-section="${id}"] summary h3`)).toHaveText(new RegExp(`^${title} \\(\\d+\\)$`));
    await expect(page.locator(`[data-section="${id}"] summary svg[aria-hidden="true"]`)).toHaveCount(1);
  }
  await expect(page.getByText(t('audit.openYear', { year }), { exact: true })).toBeVisible();
  await expect(page.locator(`main a[href="/closing?year=${year}"]`)).toHaveText(t('audit.toClosing', { year }));
  const conflict = page.locator('[data-conflict]');
  await expect(conflict).toContainText(t('audit.conflict.short', { year }));
  await expect(page.getByRole('button', { name: t('audit.create.button'), exact: true })).toHaveCount(0);

  await expectHelp(page.locator('header'), 'pruefseite', t('help.link'), 'finanzen-pruefung');
  await expectHelp(page.locator('main'), 'pruefseite', t('audit.facts.help'), 'finanzen-pruefung');
  await expectHelp(conflict, 'befangen', t('audit.conflict.help'), 'finanzen-pruefung');
  await vos.check('Kassenprüfung, Jahr offen und befangen');

  await page.locator('[data-section="chain"] summary').click();
  await expect(page.locator('[data-section="chain"]')).toHaveAttribute('open', '');
  await vos.check('Kassenprüfung, Abschnitt aufgeklappt');
});
