import { expect, test } from '../../src/check.ts';
import { day, startsWith } from '../../src/i18n.ts';
import {
  COLLECT_TIMEOUT,
  collectTurn,
  createMandate,
  createRate,
  ensureDebitSetup,
  expectHelp,
  member,
  openMenuEntry,
  restoreLocked,
  runCharges,
  signIn,
  slot,
  t,
  testIBAN,
} from './steps.ts';

// A collection from the restore to "submitted". Each project charges a
// year of its own from 2017 to 2020 for "Erwachsene" (10,00 €, before the
// years of the flow sollstellung; a yearly rate never charges the months
// of the flows guthaben and zahlung), then takes its turn (collectTurn): confirms the
// restore marker of scripts/browsercheck if it still locks (only the
// first turn finds it), gives its member of the first four a mandate,
// previews the earliest day with that mandate among the debits and a
// note that its pre-notification is missing (which blocks nothing), creates
// the collection, downloads the file, notes it as submitted and then as
// rejected by the bank; the audit page then names the new mandate.
// Booking waits for the collection day, which lies ahead here; vitest
// covers it.
test('Einzug', async ({ page, vos }, info) => {
  test.setTimeout(COLLECT_TIMEOUT);
  const n = slot(info);
  const m = member(n);
  const year = String(2017 + n);
  await signIn(page, vos);
  await createRate(page, 'Erwachsene', 'YEAR', `${year}-01`, '10', 10);
  await runCharges(page, year);

  await collectTurn(async () => {
    await ensureDebitSetup(page);
    await openMenuEntry(page, 'nav.collections');
    await expect(page.getByRole('heading', { level: 1, name: t('collections.title') })).toBeVisible();
    await expectHelp(page, 'einzug', 'beitraege-einzug');
    const banner = page.getByRole('region', { name: t('restore.title') });
    if (await restoreLocked(page)) {
      await expect(banner).toBeVisible();
      await vos.check('Einzug, Wiederherstellung');
      await banner.getByRole('button', { name: t('restore.confirm'), exact: true }).click();
      const ack = page.getByRole('dialog', { name: t('restore.dialogTitle') });
      const send = ack.getByRole('button', { name: t('restore.send'), exact: true });
      await expect(send).toBeDisabled();
      await ack.getByRole('checkbox').check();
      await vos.check('Wiederherstellung bestätigen');
      await send.click();
      await expect(ack).toBeHidden();
    }
    await expect(banner).toHaveCount(0);
    await vos.check('Einzüge');

    await openMenuEntry(page, 'nav.mandates');
    const reference = await createMandate(page, m, testIBAN(200 + n), day(-7));

    await openMenuEntry(page, 'nav.collections');
    await page.getByRole('link', { name: t('collections.new'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('collections.newTitle') })).toBeVisible();
    const preview = page.getByRole('region', { name: startsWith(t('collections.previewTitle', { day: '' })) });
    await expect(preview).toContainText(t('collections.debits'));
    await expect(preview).toContainText(`${reference} (`);
    // The new mandate has no pre-notification yet: a note with a link to it, which blocks nothing.
    await expect(preview.getByRole('heading', { level: 3, name: t('collect.prenoticeTitle') })).toBeVisible();
    await expect(preview).toContainText(t('collect.prenoticeText'));
    await expect(preview.getByRole('link', { name: reference, exact: true })).toHaveAttribute('href', /^\/mandate\?id=/);
    const box = preview.getByRole('checkbox', { name: t('collections.creditorChecked') });
    if ((await box.count()) > 0) {
      await expect(preview.getByRole('button', { name: t('collections.create'), exact: true })).toBeDisabled();
      await box.check();
    }
    await vos.check('Vorschau des Einzugs');
    await preview.getByRole('button', { name: t('collections.create'), exact: true }).click();
    const confirm = page.getByRole('dialog', { name: t('collections.confirmTitle') });
    await expect(confirm.getByRole('button', { name: t('action.cancel'), exact: true })).toBeFocused();
    await vos.check('Einzug bestätigen');
    await confirm.getByRole('button', { name: t('collections.confirm'), exact: true }).click();
    await expect(page).toHaveURL(/\/collection\?id=/);
    await expect(page.getByRole('status').filter({ hasText: t('collections.created') })).toBeVisible();
    await expect(page.getByText(t('collections.compareHash'), { exact: true })).toBeVisible();
    await vos.check('Einzug angelegt');

    // The file: after the question, as lastschrift-<day>.xml, then the checksum.
    await page.getByRole('button', { name: t('collection.download'), exact: true }).click();
    const file = page.getByRole('dialog', { name: t('collection.fileTitle') });
    const download = page.waitForEvent('download');
    await file.getByRole('button', { name: t('collection.fileConfirm'), exact: true }).click();
    const saved = await download;
    expect(saved.suggestedFilename()).toMatch(/^lastschrift-\d{4}-\d{2}-\d{2}\.xml$/);
    await saved.delete();
    await expect(page.getByRole('status').filter({ hasText: saved.suggestedFilename() })).toContainText(t('collections.compareHash'));
    await vos.check('Datei heruntergeladen');

    await page.getByRole('button', { name: t('collection.submit'), exact: true }).click();
    const submit = page.getByRole('dialog', { name: t('collection.submitTitle') });
    await vos.check('Eingereicht, Rückfrage');
    await submit.getByRole('button', { name: t('collection.submitConfirm'), exact: true }).click();
    await expect(submit).toBeHidden();
    await expect(page.getByRole('status').filter({ hasText: t('collection.submittedDone') })).toBeVisible();
    await expect(page.getByRole('button', { name: t('collection.download'), exact: true })).toHaveCount(0);
    const book = page.getByRole('button', { name: t('collection.book'), exact: true });
    await expect(book).toBeDisabled();
    await expect(book).toHaveAccessibleDescription(new RegExp(`^${t('collection.bookFrom', { day: '.+' })}$`));
    await vos.check('Einzug eingereicht');

    // Rejected by the bank: only with the box.
    await page.getByRole('button', { name: t('collection.reject'), exact: true }).click();
    const reject = page.getByRole('dialog', { name: t('collection.rejectTitle') });
    const checked = reject.getByRole('checkbox', { name: t('collection.rejectChecked') });
    await expect(checked).toBeFocused();
    const send = reject.getByRole('button', { name: t('collection.rejectConfirm'), exact: true });
    await expect(send).toBeDisabled();
    await vos.check('Zurückweisen, Rückfrage');
    await checked.check();
    await send.click();
    await expect(reject).toBeHidden();
    await expect(page.getByRole('status').filter({ hasText: t('collection.rejectDone') })).toBeVisible();
    await expect(page.getByText(t('collection.rejectedHint'), { exact: true })).toBeVisible();
    await expect(page.getByText(t('collections.state.REJECTED'), { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: t('collection.reject'), exact: true })).toHaveCount(0);
    await vos.check('Einzug zurückgewiesen');

    // The audit page names the new mandate; since yesterday, as other turns may have left a collection after it.
    await openMenuEntry(page, 'nav.collections');
    await page.getByRole('link', { name: t('audit.title'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('audit.title') })).toBeVisible();
    await expectHelp(page, 'kassenpruefung', 'beitraege-einzug');
    await page.getByLabel(t('audit.sinceLabel'), { exact: true }).fill(day(-1));
    const created = page
      .locator('tr, li')
      .filter({ has: page.getByRole('link', { name: reference, exact: true }) })
      .filter({ hasText: t('audit.detail.CREATED') });
    await expect(created.first()).toBeVisible();
    await expect(created.first().getByRole('link', { name: reference, exact: true })).toHaveAttribute('href', /^\/mandate\?id=/);
    await vos.check('Kassenprüfung');
  });
});
