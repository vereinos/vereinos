import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { member, signIn, slot, t } from './steps.ts';

// The return dialog of a booked collection whose item collected the
// charges of two members: the dialog offers exactly those two for the
// bank fee, whoever pays through the mandate today, without loading the
// mandates. Booking waits for the collection day, which a run of the
// check never reaches, so the page plays the detail of one booked
// collection with page.route; nothing is sent ("Abbrechen").
test('Rücklastschrift', async ({ page, vos }, info) => {
  const n = slot(info);
  const id = `e2e-booked-${n}`;
  const first = member(n);
  const second = member(4 + n);
  const members = [first.pseudonym, second.pseudonym].sort();
  const collection = {
    id,
    collection_date: day(-3),
    state: 'BOOKED',
    nb_of_txs: 1,
    ctrl_sum_cents: 2000,
    creditor_iban: '••••2051',
    file_sha256_prefix: '9f86d081884c',
    file_sha256_hint: 'collections.compareHash',
    created_at: `${day(-7)}T09:00:00Z`,
    state_at: `${day(-3)}T09:00:00Z`,
    booked_cents: 2000,
    items: [{ id: `${id}-item`, mandate_reference: `E2E-${n}`, iban: '••••3000', amount_cents: 2000, members }],
  };
  await signIn(page, vos);
  await page.route(`**/api/collections/${id}`, (route) =>
    route.request().method() === 'GET' ? route.fulfill({ json: collection }) : route.abort(),
  );
  await page.goto(`/collection?id=${id}`);
  const open = page.getByRole('button', { name: t('returns.openLabel', { reference: `E2E-${n}` }), exact: true });
  await expect(open).toBeVisible();
  await open.click();
  const dialog = page.getByRole('dialog', { name: t('returns.title') });
  await dialog.getByLabel(t('returns.reasonLabel'), { exact: true }).selectOption('AM04');
  await dialog.getByLabel(t('returns.feeAmount'), { exact: true }).fill('3,50');
  await dialog.getByRole('checkbox', { name: t('returns.feeActual'), exact: true }).check();
  const pick = dialog.getByRole('group', { name: t('returns.feeMember'), exact: true });
  await expect(pick.getByRole('radio')).toHaveCount(2);
  await expect(pick.getByRole('radio', { name: first.name, exact: true })).toBeVisible();
  await expect(pick.getByRole('radio', { name: second.name, exact: true })).toBeVisible();
  const send = dialog.getByRole('button', { name: t('returns.send'), exact: true });
  await expect(send).toBeDisabled();
  await pick.getByRole('radio', { name: second.name, exact: true }).check();
  await expect(send).toBeEnabled();
  await vos.check('Rücklastschrift, Gebühr mit Mitgliederauswahl');
  await dialog.getByRole('button', { name: t('action.cancel'), exact: true }).click();
  await expect(dialog).toBeHidden();
});
