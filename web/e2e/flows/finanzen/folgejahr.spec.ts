import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { openMenuEntry, signIn, t } from './steps.ts';

// The budget of the next year before it is opened (decided 2026-11-30):
// the year after the only fiscal year of this pass stands in the choice
// of the year as "… (noch nicht eröffnet)", is not chosen unasked, and
// once chosen shows the note and the offer to draw up the plan, but no
// link into that year. Only reads: the plan of the next year stays as it
// is for every project.
test('Haushaltsplan Folgejahr', async ({ page, vos }) => {
  const year = Number(day().slice(0, 4));
  const next = year + 1;
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.overview');
  await page.getByRole('link', { name: t('overview.budget', { year }), exact: true }).click();
  const choice = page.getByLabel(t('budget.year'), { exact: true });
  await expect(choice).toHaveValue(String(year));
  await expect(choice.locator('option').first()).toHaveText(t('budget.yearNotOpened', { year: next }));
  await expect(page.getByText(t('budget.notOpenedNote', { year: next }), { exact: true })).toHaveCount(0);

  await choice.selectOption(String(next));
  await expect(page).toHaveURL(new RegExp(`/budget\\?year=${next}$`));
  await expect(page.getByRole('heading', { level: 1, name: t('budget.titleYear', { year: next }) })).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: t('budget.notOpenedNote', { year: next }) })).toBeVisible();
  // Empty, or drawn up meanwhile by hand on this server: either way the plan of the next year.
  const offer = page
    .getByRole('button', { name: t('budget.create.button'), exact: true })
    .or(page.getByRole('button', { name: t('budget.copy.button', { prev: year }), exact: true }))
    .or(page.getByRole('heading', { level: 2, name: t('budget.versions'), exact: true }));
  await expect(offer.first()).toBeVisible();
  const intoNext = await page.locator('main a').evaluateAll(
    (as, y) => as.map((a) => a.getAttribute('href') ?? '').filter((h) => h.includes(String(y)) && !h.startsWith('/budget')),
    next,
  );
  expect(intoNext).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0);
  await vos.check('Haushaltsplan Folgejahr');
});
