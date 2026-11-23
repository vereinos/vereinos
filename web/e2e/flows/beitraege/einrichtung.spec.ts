import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { startsWith } from '../../src/i18n.ts';
import { openMenuEntry, signIn, t } from './steps.ts';

// The setup wizard through all five steps. The four projects share one
// module, so every project writes the same values: the defaults of the
// settings and the prefix TSV. The creditor is skipped ("Weiter" without
// one); saving it is a test of the page (setup.test.tsx). The flows
// mandat and einzug write it once meanwhile (ensureDebitSetup), so step 3
// and the summary show it saved or missing. A wrong prefix stays at its
// field before anything is sent. "Fertig" leads to the Sollliste with a
// message.
async function atStep(page: Page, step: number, key: string): Promise<void> {
  const heading = page.getByRole('heading', { level: 1, name: t(`setup.${key}.title`) });
  await expect(heading).toBeVisible();
  await expect(page.getByText(t('setup.step', { step, steps: 5 }), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('setup.later'), exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('setup.notNow'), exact: true })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/einrichten(\\?step=${step})?$`));
  if (step > 1) await expect(heading).toBeFocused();
}

test('Einrichtung', async ({ page, vos }) => {
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.setup');
  await atStep(page, 1, 'settings');
  await page.getByRole('radio', { name: new RegExp(`^${t('setup.settings.prorationName.MONTHS')}`) }).check();
  await page.getByLabel(t('setup.settings.lead'), { exact: true }).fill('2');
  await page.getByLabel(t('setup.settings.prenotice'), { exact: true }).fill('14');
  await vos.check('Einrichtung, Einstellungen');
  const next = page.getByRole('button', { name: t('action.next'), exact: true });
  await next.click();

  await atStep(page, 2, 'rates');
  await expect(page.getByText(t('setup.rates.feeType', { name: 'Tennis', department: 'Tennis' }), { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: t('setup.rates.edit'), exact: true })).toHaveAttribute('href', '/rates');
  await vos.check('Einrichtung, Beitragssätze');
  await next.click();

  await atStep(page, 3, 'creditor');
  await expect(page.getByText(t('setup.creditor.bundesbankTitle'), { exact: true })).toBeVisible();
  await expect(page.getByLabel(t('setup.creditor.id'), { exact: true }).or(page.getByRole('button', { name: t('setup.creditor.change'), exact: true }))).toBeVisible();
  await vos.check('Einrichtung, Gläubiger');
  await next.click();

  await atStep(page, 4, 'prefix');
  const prefix = page.getByLabel(t('setup.prefix.label'), { exact: true });
  await prefix.fill('tsv');
  await next.click();
  await expect(page.getByText(t('setup.prefix.invalid'), { exact: true })).toBeVisible();
  await expect(prefix).toHaveAttribute('aria-invalid', 'true');
  await expect(prefix).toBeFocused();
  await vos.check('Einrichtung, Kürzel falsch');
  await prefix.fill('TSV');
  await expect(page.getByText(t('setup.prefix.preview', { reference: 'TSV-1' }), { exact: true })).toBeVisible();
  await next.click();

  await atStep(page, 5, 'summary');
  const creditor = [t('setup.summary.missing.creditor'), t('setup.summary.done.creditor')];
  await expect(page.getByText(creditor[0]!, { exact: true }).or(page.getByText(creditor[1]!, { exact: true }))).toBeVisible();
  await expect(page.getByText(t('setup.summary.done.prefix'), { exact: true })).toBeVisible();
  await vos.check('Einrichtung, Zusammenfassung');
  await page.getByRole('button', { name: t('setup.finish'), exact: true }).click();
  await expect(page).toHaveURL(/\/$/);
  // Finished: done, or with what is missing (and that direct debits wait while the creditor is).
  const doneMissing = t('setup.closed.doneMissing', { missing: '' }).split(':')[0]!;
  const closed = page.getByRole('status').filter({ hasText: startsWith(t('setup.closed.done')) }).or(page.getByRole('status').filter({ hasText: startsWith(doneMissing) }));
  await expect(closed).toBeVisible();
  await vos.check('Einrichtung abgeschlossen');
});
