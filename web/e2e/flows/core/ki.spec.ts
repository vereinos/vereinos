import { expect, test } from '../../src/check.ts';
import { startsWith, texts } from '../../src/i18n.ts';

// The setup of the AI provider: the empty form, a provider in a third
// country with its safeguard and the note on Art. 28 GDPR. The flow saves
// nothing and tests no connection: no AI service is reached, and the
// record of processing activities of the other flows stays as it is.
const t = texts('app');

test('KI', async ({ page, vos }) => {
  await page.goto('/verwaltung/verein');
  await page.getByRole('link', { name: startsWith(t('ai.menu')) }).click();
  await expect(page).toHaveURL(/\/verwaltung\/verein\/ki$/);
  await expect(page.getByRole('heading', { level: 1, name: t('ai.title') })).toBeVisible();
  await expect(page.getByText(t('ai.empty'))).toBeVisible();
  await expect(page.getByLabel(t('ai.apiKey'))).toHaveValue('');
  await expect(page.getByRole('checkbox', { name: t('ai.task.import.mapping') })).toBeChecked();
  await expect(page.getByRole('button', { name: t('ai.test.send') })).toHaveCount(0);
  await vos.check('Leer');

  await page.getByLabel(t('ai.location')).selectOption('provider');
  await page.getByLabel(t('ai.country')).selectOption('US');
  await expect(page.getByText(t('ai.thirdCountry'))).toBeVisible();
  await expect(page.getByLabel(t('ai.safeguard'))).toBeVisible();
  await expect(page.getByText(t('ai.processorContractHint'))).toBeVisible();
  await vos.check('Anbieter im Drittland');

  await page.getByLabel(t('ai.country')).selectOption('DE');
  await expect(page.getByLabel(t('ai.safeguard'))).toHaveCount(0);
  await page.getByRole('checkbox', { name: t('ai.processorContract') }).check();
  await expect(page.getByText(t('ai.processorContractHint'))).toHaveCount(0);
});
