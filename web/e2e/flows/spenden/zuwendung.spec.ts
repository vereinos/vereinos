import { expect, test } from '../../src/check.ts';
import { answer, expectHelp, member, pickMember, plain, signIn, slot, status, t } from './steps.ts';

// A donation of a member with both questions of R11 (no answer chosen
// beforehand; unanswered, nothing goes out), entered with a new donor on
// the way, then cancelled on the page of the donor.
test('Zuwendung', async ({ page, vos }, info) => {
  const n = slot(info);
  const m = member(4 + n);
  const amount = `${20 + n},50`;
  await signIn(page, vos);
  await expectHelp(page.locator('header'), 'zuwendungen');

  await page.getByRole('button', { name: t('donations.enter'), exact: true }).click();
  let dialog = page.getByRole('dialog', { name: t('donation.title') });
  await dialog.getByRole('button', { name: t('donation.newDonor'), exact: true }).click();
  const donor = page.getByRole('dialog', { name: t('donors.createTitle') });
  await pickMember(donor, m);
  await donor.getByRole('button', { name: t('donors.createSubmit'), exact: true }).click();
  dialog = page.getByRole('dialog', { name: t('donation.title') });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel(t('donation.form.donor'), { exact: true })).not.toHaveValue('');
  const kind = dialog.getByRole('group', { name: t('donation.form.kind') });
  await expect(kind.getByRole('radio', { checked: true })).toHaveCount(0);
  await kind.getByRole('radio', { name: t('donation.kind.MONEY'), exact: true }).check();

  await dialog.getByLabel(t('donation.form.amount'), { exact: true }).fill(amount);
  await dialog.getByLabel(t('donation.form.method'), { exact: true }).selectOption('BANK_DEPOSIT');
  await dialog.getByLabel(t('donation.form.earmark'), { exact: true }).fill('Jugendarbeit');
  const cons = dialog.getByRole('group', { name: t('question.consideration') });
  const obl = dialog.getByRole('group', { name: t('question.member_obligation') });
  await expect(cons.getByRole('radio', { checked: true })).toHaveCount(0);
  await expect(obl.getByRole('radio', { checked: true })).toHaveCount(0);
  await dialog.getByRole('button', { name: t('donation.submit'), exact: true }).click();
  await expect(cons).toHaveAttribute('aria-invalid', 'true');
  await expect(dialog.getByText(t('donation.final'), { exact: true })).toBeVisible();
  await vos.check('Zuwendung, Fragen unbeantwortet');
  await answer(dialog, t('question.consideration'), false);
  await answer(dialog, t('question.member_obligation'), false);
  await dialog.getByRole('button', { name: t('donation.submit'), exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(status(page, t('donations.entered'))).toBeVisible();
  await vos.check('Zuwendung erfasst');

  // On the page of the donor: only its donations.
  await page.getByRole('link', { name: m.name, exact: true }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: m.name })).toBeVisible();
  await expect.poll(async () => plain((await page.locator('main').textContent()) ?? '')).toContain(`${amount} €`);
  await page.getByRole('button', { name: new RegExp(`${amount}.€ stornieren$`) }).first().click();
  const cancel = page.getByRole('dialog', { name: t('donations.cancelTitle') });
  await cancel.getByRole('button', { name: t('donations.cancelSubmit'), exact: true }).click();
  await expect(cancel.getByText(t('donations.cancelReasonMissing'), { exact: true })).toBeVisible();
  await vos.check('Storno, Grund fehlt');
  await cancel.getByRole('radio', { name: t('cancelReason.ENTRY_ERROR'), exact: true }).check();
  await cancel.getByRole('button', { name: t('donations.cancelSubmit'), exact: true }).click();
  await expect(cancel).toBeHidden();
  await expect(status(page, t('donations.cancelled'))).toBeVisible();
  await expect(page.getByText(t('donations.state.cancellation', { reason: t('cancelReason.ENTRY_ERROR') })).first()).toBeVisible();
  await expect(page.getByText(t('donations.state.cancelled'), { exact: true }).first()).toBeVisible();
  await expect(page.getByRole('button', { name: new RegExp(`${amount}.€ stornieren$`) })).toHaveCount(0);
  await vos.check('Zuwendung storniert');
});
