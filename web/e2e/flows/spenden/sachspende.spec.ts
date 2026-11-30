import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { answer, confirmRestore, plain, signIn, slot, status, t } from './steps.ts';

/** Clicks and returns the window the click opens (a page of a receipt as blob: URL). */
async function popupOf(page: Page, click: () => Promise<void>): Promise<Page> {
  const popup = page.waitForEvent('popup');
  await click();
  return popup;
}

/** Waits for the page in the new window, checks that it has no way back and that it says text, and closes it. */
async function expectPrintout(win: Page, text: string): Promise<void> {
  await win.waitForURL(/^blob:/);
  await win.waitForLoadState('load');
  expect(await win.evaluate(() => window.opener)).toBeNull();
  await expect(win.locator('body')).toContainText(text);
  await win.close();
}

/** An external donor with an address of its own, entered through the API as the dialog would; returns its ID. */
async function externalDonor(page: Page, name: string, postcode: string): Promise<string> {
  const out = await page.evaluate(
    async ({ name, postcode }) => {
      const r = await fetch('/api/donors', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name, address: { street: 'Gartenweg 3', postcode, city: 'Chemnitz', country: null } }),
      });
      // Read on the error path too: an unread body keeps the request open,
      // and every later check would wait for network idle until its time runs out.
      if (!r.ok) {
        await r.text();
        return { error: `donor ${r.status}` };
      }
      return { id: ((await r.json()) as { id: string }).id };
    },
    { name, postcode },
  );
  if ('error' in out) throw new Error(`externalDonor: ${out.error}`);
  return out.id!;
}

// A gift in kind of an external donor (its own per project), entered in
// the dialog "Zuwendung erfassen" with kind "Sache": nothing chosen
// beforehand, unanswered nothing goes out and the focus is on the first
// question; the notices of business assets, of less than a year and of
// missing documents at their questions; a value above the purchase price
// stays at the value. Saved, the list says "Sache" with the description,
// and the receipt over a gift in kind is issued in the usual dialog.
test('Sachspende', async ({ page, vos }, info) => {
  test.setTimeout(180_000);
  const n = slot(info);
  const name = `Sachspende Extern ${n + 1}`;
  const item = `Rasenmäher ${n + 1}`;
  await signIn(page, vos);
  await confirmRestore(page, vos);
  const donor = await externalDonor(page, name, `0913${n}`);
  await page.goto(`/donor?id=${donor}`);
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();

  await page.getByRole('button', { name: t('donations.enter'), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('donation.title') });
  await expect(dialog.getByLabel(t('donation.form.donor'), { exact: true })).toHaveValue(donor);
  const kind = dialog.getByRole('group', { name: t('donation.form.kind') });
  await expect(kind.getByRole('radio', { checked: true })).toHaveCount(0);
  await kind.getByRole('radio', { name: t('donation.kind.IN_KIND'), exact: true }).check();
  await expect(dialog.getByLabel(t('donation.form.method'), { exact: true })).toHaveCount(0);
  await expect(dialog.getByRole('link', { name: t('inKind.help'), exact: true })).toHaveAttribute('href', /\/hilfe\/spenden-sachspende$/);

  const business = dialog.getByRole('group', { name: t('inKind.business') });
  await dialog.getByRole('button', { name: t('donation.submit'), exact: true }).click();
  await expect(business).toHaveAttribute('aria-invalid', 'true');
  await expect(business.getByRole('radio').first()).toBeFocused();
  await expect(dialog.getByRole('checkbox', { name: t('inKind.notService') })).toHaveAttribute('aria-invalid', 'true');
  await expect(dialog.getByLabel(t('inKind.description'), { exact: true })).toHaveAttribute('aria-invalid', 'true');
  await vos.check('Sachspende, Pflichtangaben fehlen');

  await answer(dialog, t('inKind.business'), true);
  await expect(business.getByText(t('inKind.businessNotice'), { exact: true })).toBeVisible();
  await answer(dialog, t('inKind.documents'), false);
  await expect(dialog.getByText(t('inKind.documentsNotice'), { exact: true })).toBeVisible();
  await vos.check('Sachspende, Hinweise Betriebsvermögen und Unterlagen');
  await answer(dialog, t('inKind.business'), false);
  await expect(business.getByText(t('inKind.businessNotice'), { exact: true })).toHaveCount(0);
  await answer(dialog, t('inKind.documents'), true);

  await dialog.getByRole('checkbox', { name: t('inKind.notService') }).check();
  await dialog.getByLabel(t('inKind.description'), { exact: true }).fill(item);
  await dialog.getByLabel(t('inKind.age'), { exact: true }).fill('8 Monate');
  await dialog.getByLabel(t('inKind.condition'), { exact: true }).fill('gebraucht, voll funktionsfähig');
  await answer(dialog, t('inKind.underYear'), true);
  await expect(dialog.getByText(t('inKind.underYearNotice'), { exact: true })).toBeVisible();
  await dialog.getByLabel(t('inKind.price'), { exact: true }).fill('100');
  const value = dialog.getByLabel(t('donation.form.value'), { exact: true });
  await value.fill('150');
  await dialog.getByLabel(t('inKind.basis'), { exact: true }).selectOption('INVOICE');
  await answer(dialog, t('question.consideration'), false);
  await dialog.getByRole('button', { name: t('donation.submit'), exact: true }).click();
  await expect(value).toHaveAttribute('aria-invalid', 'true');
  await expect(value).toBeFocused();
  await expect(dialog.getByText(t('error.code.value_above_cost'), { exact: true })).toBeVisible();
  await vos.check('Sachspende, Wert über dem Kaufpreis');
  await value.fill(`${90 + n}`);
  await dialog.getByRole('button', { name: t('donation.submit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('donations.entered'))).toBeVisible();
  await expect(page.getByText(t('donations.inKind', { description: item }), { exact: true }).first()).toBeVisible();
  await vos.check('Sachspende erfasst');

  // The receipt over a gift in kind, in the usual two steps.
  await page.getByRole('button', { name: new RegExp(`^${t('donations.issue')} .* über ${90 + n},00.€$`) }).click();
  const issue = page.getByRole('dialog', { name: t('issue.titleInKind') });
  await expect.poll(async () => plain((await issue.textContent()) ?? '')).toContain(`${90 + n},00 €: ${item}`);
  await vos.check('Bestätigung über Sachzuwendung, Vorschau');
  let win = await popupOf(page, () => issue.getByRole('button', { name: t('issue.preview'), exact: true }).click());
  await expectPrintout(win, item);
  await expect(issue.getByText(t('issue.stepIssue'), { exact: true })).toBeVisible();
  await issue.getByRole('checkbox', { name: t('issue.liability') }).check();
  await issue.getByRole('checkbox', { name: t('issue.checked') }).check();
  win = await popupOf(page, () => issue.getByRole('button', { name: t('issue.submit'), exact: true }).click());
  await expectPrintout(win, 'Nr. ');
  await expect(issue).toBeHidden();
  const [head] = t('issue.done', { number: '§' }).split('§');
  await expect(status(page, head!)).toBeVisible();
  await expect(page.getByText(t('receiptKind.SINGLE_IN_KIND'), { exact: true }).first()).toBeVisible();
  await vos.check('Bestätigung über Sachzuwendung ausgestellt');
});
