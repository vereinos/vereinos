import { expect, test } from '../../src/check.ts';
import { day } from '../../src/i18n.ts';
import { COLLECT_TIMEOUT, collectTurn, createMandate, ensureDebitSetup, expectHelp, member, openMenuEntry, signIn, slot, t, testIBAN } from './steps.ts';

// A mandate from creation to revocation, in a turn of its own (collectTurn):
// each project creates one for its member of the first four, changes the
// name of the account holder, prints the form (first with the creditor
// missing, played by page.route, then for real: a page of its own in a
// window without opener, formatted by its style under the CSP of the
// module), revokes it and finds it in the list of all mandates.
test('Mandat', async ({ page, vos }, info) => {
  test.setTimeout(COLLECT_TIMEOUT);
  const n = slot(info);
  const m = member(n);
  await signIn(page, vos);
  await collectTurn(async () => {
    await ensureDebitSetup(page);
    await openMenuEntry(page, 'nav.mandates');
    await expect(page.getByRole('heading', { level: 1, name: t('mandates.title') })).toBeVisible();
    await expectHelp(page, 'mandate', 'beitraege-einzug');
    await vos.check('Mandate');

    const reference = await createMandate(page, m, testIBAN(100 + n), day(-7));
    await expect(page.getByRole('status').filter({ hasText: t('mandates.created') })).toBeVisible();
    await expect(page.getByText(t('mandate.noMember'))).toHaveCount(0);
    await expectHelp(page, 'mandate', 'beitraege-einzug');
    await vos.check('Mandat angelegt');

    // A new name: the question sums it up.
    await page.getByRole('button', { name: t('mandate.change'), exact: true }).click();
    const change = page.getByRole('dialog', { name: t('mandate.changeTitle', { reference }) });
    await change.getByLabel(t('mandates.form.name'), { exact: true }).fill(`${m.name} Konto`);
    await change.getByRole('button', { name: t('action.next'), exact: true }).click();
    await expect(change.getByText(t('mandate.changeName', { from: m.name, to: `${m.name} Konto` }), { exact: false })).toBeVisible();
    await vos.check('Mandat ändern, Rückfrage');
    await change.getByRole('button', { name: t('mandate.changeConfirm'), exact: true }).click();
    await expect(change).toBeHidden();
    await expect(page.getByRole('status').filter({ hasText: t('mandate.changed') })).toBeVisible();

    // Without creditor (as the server would answer): the way to step 3.
    const form = `/api/mandates/${new URL(page.url()).searchParams.get('id')}/form`;
    vos.expectAnswer(form, 409);
    await page.route(`**${form}`, (r) => r.fulfill({ status: 409, contentType: 'application/json', body: '{"error":"creditor_missing"}' }), { times: 1 });
    const blank = page.waitForEvent('popup');
    await page.getByRole('button', { name: t('mandate.printForm'), exact: true }).click();
    const empty = await blank;
    await expect.poll(() => empty.isClosed()).toBe(true);
    const missing = page.getByRole('status').filter({ hasText: t('error.creditorMissing') });
    await expect(missing).toBeVisible();
    await expect(missing.getByRole('link', { name: t('collect.toCreditor') })).toHaveAttribute('href', '/einrichten?step=3');
    await vos.check('Formular ohne Gläubiger');

    // The form for real, in English: a page of its own, formatted, without a way back.
    await page.getByLabel(t('mandate.printLang'), { exact: true }).selectOption('en');
    const popup = page.waitForEvent('popup');
    await page.getByRole('button', { name: t('mandate.printForm'), exact: true }).click();
    const printout = await popup;
    await printout.waitForURL(/^blob:/);
    await printout.waitForLoadState('load');
    await expect(printout.getByRole('heading', { level: 1 })).toBeVisible();
    expect(await printout.evaluate(() => getComputedStyle(document.body).maxWidth)).toBe('768px');
    expect(await printout.evaluate(() => window.opener)).toBeNull();
    await expect(printout.locator('body')).toContainText(reference);
    await printout.close();
    await vos.check('Formular gedruckt');

    // Revoked as of today: no more steps but the report.
    await page.getByRole('button', { name: t('mandate.revoke'), exact: true }).click();
    const revoke = page.getByRole('dialog', { name: t('mandate.revokeTitle', { reference }) });
    await vos.check('Widerrufen, Tag');
    await revoke.getByRole('button', { name: t('action.next'), exact: true }).click();
    await revoke.getByRole('button', { name: t('mandate.revokeConfirm'), exact: true }).click();
    await expect(revoke).toBeHidden();
    await expect(page.getByRole('status').filter({ hasText: t('mandate.revoked') })).toBeVisible();
    await expect(page.getByRole('button', { name: t('mandate.change'), exact: true })).toHaveCount(0);
    await expect(page.getByRole('button', { name: t('mandate.printReport'), exact: true })).toBeVisible();
    await vos.check('Mandat widerrufen');

    // The list with the ended ones: the day of signature in the table only
    // from 1024 px (from 840 to 1023 px it would crowd the table), in the cards always.
    await openMenuEntry(page, 'nav.mandates');
    await page.getByLabel(t('mandates.filter'), { exact: true }).selectOption('all');
    await expect(page.getByRole('link', { name: reference, exact: true })).toBeVisible();
    const size = page.viewportSize()!;
    if (size.width < 840) {
      const card = page.getByRole('listitem').filter({ has: page.getByRole('link', { name: reference, exact: true }) });
      await expect(card.getByText(t('mandates.col.signed'), { exact: true })).toBeVisible();
    } else {
      const signed = page.getByRole('columnheader', { name: t('mandates.col.signed'), exact: true });
      await page.setViewportSize({ width: 900, height: size.height });
      await expect(signed).toBeHidden();
      await vos.check('Mandate bei 900 px');
      await page.setViewportSize({ width: 1280, height: size.height });
      await expect(signed).toBeVisible();
      await page.setViewportSize(size);
    }
  });
});
