import { expect, test } from '../../src/check.ts';
import { createRate, expectHelp, mainText, member, openItem, plain, runCharges, signIn, slot, t } from './steps.ts';

// Credit: each project gives "Tennis" a monthly rate of 20,00 € from two
// months of 2027 of its own (January and February for the first project,
// March and April for the second …), runs both months and takes its own
// member of the fifth to eighth. The first month is paid in full and
// cancelled: 20,00 € credit. 5,00 € of it go to the second month, the
// rest is refunded.
const MONTHS = ['Januar', 'Februar', 'März', 'April', 'Mai', 'Juni', 'Juli', 'August'];

test('Guthaben', async ({ page, vos }, info) => {
  const n = slot(info);
  const m = member(4 + n);
  const [first, second] = [2 * n + 1, 2 * n + 2].map((x) => `2027-${String(x).padStart(2, '0')}`) as [string, string];
  await signIn(page, vos);
  await createRate(page, 'Tennis', 'MONTH', first, '20', 10);
  await createRate(page, 'Tennis', 'MONTH', second, '20', 10);
  await runCharges(page, second);
  await runCharges(page, first);
  await openItem(page, m);

  // Paid in full, then cancelled: credit.
  await page.getByRole('button', { name: t('pay.open'), exact: true }).click();
  const pay = page.getByRole('dialog', { name: t('pay.title') });
  await pay.getByLabel(t('pay.method'), { exact: true }).selectOption('CASH');
  await pay.getByRole('button', { name: t('action.next'), exact: true }).click();
  await pay.getByRole('button', { name: t('pay.confirm'), exact: true }).click();
  await expect(pay).toBeHidden();
  await expect.poll(() => mainText(page)).toContain(`${t('charges.col.balance')}0,00 €`);
  await page.getByRole('button', { name: t('cancel.openLabel', { revision: 1 }), exact: true }).click();
  const cancel = page.getByRole('dialog', { name: t('cancel.title') });
  await cancel.getByRole('button', { name: t('cancel.confirm'), exact: true }).click();
  await expect(cancel).toBeHidden();
  await expect.poll(() => mainText(page)).toContain(t('item.credit', { amount: '20,00 €' }));
  await expectHelp(page, 'zahlungen');
  // The click on the cancel button scrolled the page at 360 px; axe would
  // count the breadcrumb under the sticky top bar as a too small target.
  await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check('Guthaben');

  // Offset 5,00 € to the second month: only open items of the member are offered.
  await page.getByRole('button', { name: t('offset.open'), exact: true }).click();
  const offset = page.getByRole('dialog', { name: t('offset.title') });
  const target = offset.getByLabel(t('offset.target'), { exact: true });
  await expect(target).toBeVisible();
  const option = target.locator('option', { hasText: `Tennis ${MONTHS[2 * n + 1]} 2027` });
  await target.selectOption((await option.getAttribute('value')) ?? '');
  await expect(offset.getByLabel(t('offset.amount'), { exact: true })).toHaveValue('20,00');
  await offset.getByLabel(t('offset.amount'), { exact: true }).fill('5');
  await vos.check('Verrechnen');
  await offset.getByRole('button', { name: t('action.next'), exact: true }).click();
  await expect.poll(async () => plain((await offset.textContent()) ?? '')).toContain('5,00 € Guthaben von');
  await vos.check('Verrechnen bestätigen');
  await offset.getByRole('button', { name: t('offset.confirm'), exact: true }).click();
  await expect(offset).toBeHidden();
  await expect.poll(() => mainText(page)).toContain(t('item.credit', { amount: '15,00 €' }));
  await expect(page.getByText(new RegExp(`^${t('method.OFFSET')}, `)).first()).toBeVisible();

  // Refund the rest: at most the credit, filled in.
  await page.getByRole('button', { name: t('refund.open'), exact: true }).click();
  const refund = page.getByRole('dialog', { name: t('refund.title') });
  await expect(refund.getByLabel(t('refund.amount'), { exact: true })).toHaveValue('15,00');
  await vos.check('Erstatten');
  await refund.getByRole('button', { name: t('action.next'), exact: true }).click();
  await refund.getByRole('button', { name: t('refund.confirm'), exact: true }).click();
  await expect(refund).toBeHidden();
  await expect.poll(() => mainText(page)).toContain(`${t('charges.col.balance')}0,00 €`);
  await expect(page.getByRole('button', { name: t('refund.open'), exact: true })).toHaveCount(0);
  await vos.check('Erstattet');
});
