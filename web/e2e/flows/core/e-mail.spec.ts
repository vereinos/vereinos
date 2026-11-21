import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Administration → Club → E-mail (docs/e-mail.md): the form of the
// mailbox with the pace under "Advanced". The flow saves nothing.
const t = texts('app');

test('E-Mail-Einstellungen', async ({ page, vos }) => {
  await page.goto('/verwaltung/verein/e-mail');
  await expect(page.getByRole('heading', { level: 1, name: t('mail.title') })).toBeVisible();
  await vos.check('Formular');
  await page.locator('details[data-advanced] summary').click();
  await expect(page.getByLabel(t('mail.advanced.perMinute'))).toBeVisible();
  await vos.check('Erweitert');
});
