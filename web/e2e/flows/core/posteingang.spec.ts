import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';
import { expectPaper } from './print.ts';

// Administration → Inbox → "Deliver document" (docs/postfach.md): the wizard
// up to step 3 with "More options" open and the retention select. The flow
// delivers nothing and leaves with "Not now".
const t = texts('app');
const w = (key: string, o?: Record<string, string | number>) => t(`inboxAdmin.deliverWizard.${key}`, o);
const step = (n: number) => w('step', { step: n, title: w(`steps.${n}`) });

test('Postfach: Dokument zustellen', async ({ page, vos }) => {
  await page.goto('/verwaltung/postfach/zustellen');
  await expect(page.getByRole('heading', { level: 1, name: w('title') })).toBeVisible();
  await expect(page.getByRole('heading', { level: 2, name: step(1) })).toBeVisible();
  await vos.check('PDF wählen');

  await page.getByLabel(w('file.label')).setInputFiles({
    name: 'einladung.pdf',
    mimeType: 'application/pdf',
    buffer: Buffer.from('%PDF-1.4\n%%EOF\n'),
  });
  await expect(page.getByText(w('file.chosen', { name: 'einladung.pdf' }))).toBeVisible();
  await page.getByRole('button', { name: w('next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 2, name: step(2) })).toBeVisible();
  await page.getByLabel(w('titleLabel'), { exact: true }).fill('Einladung Mitgliederversammlung');
  await page.getByRole('button', { name: w('next'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 2, name: step(3) })).toBeVisible();

  await page.getByText(w('more'), { exact: true }).click();
  const retain = page.getByLabel(w('retainLabel'), { exact: true });
  await expect(retain).toBeVisible();
  await expect(retain).toHaveValue('3');
  await retain.selectOption('10');
  await expect(retain).toHaveValue('10');
  await vos.check('Aufbewahrung');

  await page.getByRole('button', { name: w('notNow'), exact: true }).click();
  await expect(page).toHaveURL(/\/verwaltung\/postfach$/);
});

test('Postfach: Druckliste auf Papier', async ({ page, vos }) => {
  await page.goto('/verwaltung/postfach/druckliste');
  await expect(page.getByRole('heading', { level: 1, name: t('inboxAdmin.printList.title') })).toBeVisible();
  await expectPaper(page, page.locator('[data-print-list]'), async () => {
    await expect(page.getByText(t('inboxAdmin.printList.intro'), { exact: true })).toBeHidden();
    await page.evaluate(() => window.scrollTo(0, 0));
    await vos.check('Druckliste auf Papier');
  });
});
