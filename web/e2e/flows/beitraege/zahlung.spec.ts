import { expect, test } from '../../src/check.ts';
import { createRate, expectHelp, mainText, member, openItem, plain, runCharges, signIn, slot, t } from './steps.ts';

// Payment, correction and cancellation of one item: each project gives
// "Jugend" a quarterly rate of 30,00 € from the first month of its own
// quarter of 2026 (so no other flow's rate is the one of that quarter;
// the flow guthaben uses "Tennis" in 2027, sollstellung 2022 to 2025),
// runs that quarter and takes its own member of the last four. A payment
// of 10,00 €, a correction of the charge to 25,00 €, then the cancellation
// of the new revision: the 10,00 € paid are credit.
test('Zahlung', async ({ page, vos }, info) => {
  const n = slot(info);
  const m = member(12 + n);
  const period = `2026-Q${n + 1}`;
  await signIn(page, vos);
  await createRate(page, 'Jugend', 'QUARTER', `2026-${String(1 + 3 * n).padStart(2, '0')}`, '30', 14);
  await runCharges(page, period);
  await openItem(page, m);
  await expectHelp(page, 'zahlungen');
  await expect.poll(() => mainText(page)).toContain(`${t('charges.col.balance')}30,00 €`);
  await expect(page.getByText(t('item.noPayment'), { exact: true })).toBeVisible();
  await vos.check('Posten ohne Zahlung');

  // Payment: the open amount is filled in, the question sums it up.
  await page.getByRole('button', { name: t('pay.open'), exact: true }).click();
  const pay = page.getByRole('dialog', { name: t('pay.title') });
  await expect(pay.getByLabel(t('pay.amount'), { exact: true })).toHaveValue('30,00');
  await pay.getByLabel(t('pay.amount'), { exact: true }).fill('10');
  await pay.getByLabel(t('pay.note'), { exact: true }).fill('Kasse Sommerfest');
  await vos.check('Zahlung erfassen');
  await pay.getByRole('button', { name: t('action.next'), exact: true }).click();
  await expect.poll(async () => plain((await pay.textContent()) ?? '')).toContain(`Zahlung 10,00 € ${t('pay.methodPhrase.TRANSFER')} am`);
  await vos.check('Zahlung bestätigen');
  await pay.getByRole('button', { name: t('pay.confirm'), exact: true }).click();
  await expect(pay).toBeHidden();
  await expect.poll(() => mainText(page)).toContain(`${t('charges.col.balance')}20,00 €`);
  await expect(page.getByText('Kasse Sommerfest', { exact: true })).toBeVisible();
  await vos.check('Zahlung erfasst');

  // Correction to 25,00 €: a cancellation and revision 2.
  await page.getByRole('button', { name: t('correct.openLabel', { revision: 1 }), exact: true }).click();
  const correct = page.getByRole('dialog', { name: t('correct.title') });
  await correct.getByLabel(t('correct.amount'), { exact: true }).fill('25');
  await correct.getByRole('button', { name: t('action.next'), exact: true }).click();
  await vos.check('Korrektur bestätigen');
  await correct.getByRole('button', { name: t('correct.confirm'), exact: true }).click();
  await expect(correct).toBeHidden();
  await expect(page.getByRole('heading', { level: 3, name: t('item.revision', { revision: 2 }) })).toBeVisible();
  await expect(page.getByRole('heading', { level: 3, name: t('item.cancellation', { revision: 1 }) })).toBeVisible();
  await expect.poll(() => mainText(page)).toContain(`${t('charges.col.balance')}15,00 €`);
  await expect(page.getByRole('button', { name: t('correct.openLabel', { revision: 1 }), exact: true })).toHaveCount(0);
  await vos.check('Korrigiert');

  // Cancel revision 2: what was paid is credit.
  await page.getByRole('button', { name: t('cancel.openLabel', { revision: 2 }), exact: true }).click();
  const cancel = page.getByRole('dialog', { name: t('cancel.title') });
  await expect(cancel.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
  await vos.check('Storno bestätigen');
  await cancel.getByRole('button', { name: t('cancel.confirm'), exact: true }).click();
  await expect(cancel).toBeHidden();
  await expect(page.getByRole('heading', { level: 3, name: t('item.cancellation', { revision: 2 }) })).toBeVisible();
  await expect.poll(() => mainText(page)).toContain(t('item.credit', { amount: '10,00 €' }));
  await expect(page.getByRole('button', { name: t('pay.open'), exact: true })).toHaveCount(0);
  await vos.check('Storniert, Guthaben');
});
