import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// Administration → Club → E-mail (docs/e-mail.md): the form of the
// mailbox with the pace under "Advanced" and its presets. The flow saves
// nothing.
const t = texts('app');

test('E-Mail-Einstellungen', async ({ page, vos }) => {
  await page.goto('/verwaltung/verein/e-mail');
  await expect(page.getByRole('heading', { level: 1, name: t('mail.title') })).toBeVisible();
  await vos.check('Formular');
  await page.locator('details[data-advanced] summary').click();
  await expect(page.getByLabel(t('mail.advanced.perMinute'))).toBeVisible();
  const preset = page.getByLabel(t('mail.advanced.preset.label'), { exact: true });
  await expect(preset).toBeVisible();
  await expect(page.getByText(t('mail.advanced.preset.hint'))).toBeVisible();
  await vos.check('Erweitert');
  // A preset fills both numbers; nothing is saved.
  await preset.selectOption('freemail');
  await expect(page.getByLabel(t('mail.advanced.perMinute'))).toHaveValue('5');
  await expect(page.getByLabel(t('mail.advanced.perHour'))).toHaveValue('20');
  await vos.check('Vorlage Freemail');
});
