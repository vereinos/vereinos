import { expect, test } from '../../src/check.ts';
import { accountLabel, BANK, bookIt, expectHelp, input, openMenuEntry, plain, signIn, slot, status, t } from './steps.ts';

// An income on the bank account, then reversed on the cash book: without
// a reason the dialog stays at the field; afterwards the original shows
// "storniert" and the reversal "Storno von …", neither has a button.
test('Storno', async ({ page, vos }, info) => {
  const n = slot(info);
  await signIn(page, vos);
  await openMenuEntry(page, 'nav.book');
  await input(page, 'form.account').selectOption({ label: accountLabel(BANK) });
  await input(page, 'form.category').selectOption({ label: 'Spenden' });
  await input(page, 'form.amount').fill(`3${n},00`);
  await input(page, 'form.text').fill(`Storno-Probe ${n}`);
  const [original] = await bookIt(page);
  await page.getByRole('link', { name: t('book.toLedger'), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
  await expect(page.getByText(original!, { exact: true })).toBeVisible();
  await vos.check('Kassenbuch mit Buchungen');

  await page.getByRole('button', { name: t('ledger.reverseLabel', { number: original! }), exact: true }).click();
  const dialog = page.getByRole('dialog', { name: t('reverse.title', { number: original! }) });
  await expectHelp(dialog, 'storno', t('reverse.help'));
  await dialog.getByRole('button', { name: t('reverse.submit'), exact: true }).click();
  const reason = dialog.getByLabel(t('reverse.reason'), { exact: true });
  await expect(reason).toHaveAttribute('aria-invalid', 'true');
  await expect(reason).toBeFocused();
  await vos.check('Storno, Grund fehlt');
  await reason.fill('Betrag falsch erfasst');
  await dialog.getByRole('button', { name: t('reverse.submit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  const [head] = t('reverse.done', { numbers: '§' }).split('§');
  await expect(status(page, head!)).toBeVisible();
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain(t('ledger.mark.reversalOf', { number: original! }));
  await expect(page.getByRole('button', { name: t('ledger.reverseLabel', { number: original! }), exact: true })).toHaveCount(0);
  await vos.check('Storniert');
});
