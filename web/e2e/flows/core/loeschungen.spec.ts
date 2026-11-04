import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The erasure protocol with the open erasure of the set-up: the account
// of the member erased on request waits for its module part.
const t = texts('app');

test('Löschungen', async ({ page, vos }) => {
  await page.goto('/verwaltung/loeschungen');
  await expect(page.getByRole('heading', { level: 1, name: t('erasures.title') })).toBeVisible();
  const open = page.getByRole('region', { name: /^Offen \(\d+\)$/ });
  await expect(open).toBeVisible();
  await expect(open.getByRole('listitem').first()).toBeVisible();
  await expect(open.getByText(t('erasures.reason.request')).first()).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: t('erasures.history.title') })).toBeVisible();
  await vos.check('Löschprotokoll');
});
