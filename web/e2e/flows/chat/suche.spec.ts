import { expect, test } from '../../src/check.ts';
import { message, PARTNER, signIn, t } from './steps.ts';

// Search (part 3c): write a message to Bernd, find it with the magnifier
// above the list, open the hit by keyboard and land on the highlighted
// message; "/" opens the search again, an unknown word finds nothing.
// Each project searches for the words of its own message (project name
// included), so the four projects running side by side do not disturb
// one another.
test('Suche', async ({ page, vos }, info) => {
  const phone = !!info.project.use.isMobile;
  const text = `${message(info, 'Suche')} Wabenputz`;
  await signIn(page, vos);

  await page.getByRole('region', { name: t('list.title') }).getByRole('button', { name: t('list.new'), exact: true }).first().click();
  await page.getByRole('button', { name: t('newConversation.start', { name: PARTNER }), exact: true }).click();
  await expect(page).toHaveURL(/\/c\/\d+$/);
  await page.getByLabel(t('composer.label'), { exact: true }).fill(text);
  await page.getByRole('button', { name: t('composer.send'), exact: true }).click();
  const log = page.getByRole('log', { name: t('history.log') });
  await expect(log.locator('[data-own]').filter({ has: page.getByText(text, { exact: true }) })).toHaveCount(1);

  if (phone) await page.getByRole('button', { name: t('history.back'), exact: true }).click();
  await page.getByRole('button', { name: t('search.open'), exact: true }).click();
  await expect(page).toHaveURL(/\/suche$/);
  const field = page.getByLabel(t('search.label'), { exact: true });
  await expect(field).toBeFocused();
  await expect(page.getByText(t('search.emptyTitle'), { exact: true })).toBeVisible();
  await vos.check('Suche leer');

  await field.fill(`wabenputz ${info.project.name}`);
  const results = page.getByRole('list', { name: t('search.results') });
  const hit = results.getByRole('link').filter({ hasText: 'Wabenputz' }).first();
  await expect(hit).toBeVisible();
  await expect(hit.locator('mark').first()).toBeVisible();
  await expect(page).toHaveURL(/\/suche\?q=wabenputz/);
  await vos.check('Suche mit Treffer');

  await field.press('ArrowDown');
  await expect(results.getByRole('link').first()).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/\/c\/\d+\?m=\d+$/);
  const found = log.locator('[data-highlight]');
  await expect(found).toHaveCount(1);
  await expect(found).toContainText('Wabenputz');
  await expect(found).toBeFocused();
  await vos.check('Sprung zur Nachricht');

  // "/" outside a field opens the search again.
  await page.keyboard.press('/');
  await expect(page).toHaveURL(/\/suche$/);
  await expect(field).toBeFocused();
  await field.fill('zzqxjwv');
  await expect(page.getByText(t('search.none'), { exact: true })).toBeVisible();
  await vos.check('Suche ohne Treffer');
  await field.press('Escape');
  await expect(field).toHaveValue('');
  await field.press('Escape');
  await expect(page).toHaveURL(/\/$/);
});
