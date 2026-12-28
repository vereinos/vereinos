import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { MEMBERS, api, withFreshConfirmation, withLock, withPasskey } from '../../src/core.ts';
import { viewOf } from '../../src/flow.ts';
import { texts } from '../../src/i18n.ts';
import { ODS_MEDIA_TYPE, ods } from '../../src/ods.ts';

// The import into a club whose details of the members are really turned
// off: nothing here is played. Stopping in the preview leaves them off, the
// import turns them on together with the people. It turns details off for
// the whole club and creates members, so it runs after every other flow
// (LAST_FLOW in src/flow.ts), one view after the other.
const t = texts('app');

const DETAILS = ['member_number', 'email', 'phone', 'street', 'postal_code', 'city', 'country'];

const turnedOn = async (page: Page) => ((await api(page, 'GET', '/api/v1/members/fields')) as { fields: string[] }).fields;

test('Import schaltet Angaben ein', async ({ page, vos }) => {
  // Up to three other views first.
  test.setTimeout(400_000);
  await withLock('member-fields', async () => {
    const view = viewOf(test.info().project.name);
    const clara = MEMBERS[2]!;
    const list = ods({
      Mitglieder: [
        ['Mitgliedsnr.', 'Vorname', 'Nachname', 'Eintritt', 'E-Mail', 'Telefon', 'Straße', 'PLZ', 'Ort', 'Land'],
        [`E-${view}`, 'Nele', `Neu ${view}`, '2020-01-01', 'nele@example.org', '0371 5550201', 'Lindenweg 3', '01067', 'Dresden', 'Deutschland'],
        ['', 'Ole', `Neu ${view}`, '2021-02-03', '', '', '', '', '', ''],
        ['', clara.given_name, clara.family_name, clara.joined_on, 'clara@example.org', '', '', '', '', ''],
      ],
    });
    const next = page.getByRole('button', { name: t('clubImport.next'), exact: true });
    const question = page.locator('[data-import-question="enable"]');
    const toQuestion = async () => {
      await page.goto('/verwaltung/import');
      await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name: 'mitglieder.ods', mimeType: ODS_MEDIA_TYPE, buffer: list });
      await next.click();
      await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
      await next.click();
      await expect(question).toBeVisible();
      await expect(page.locator('[data-import-question] input:checked')).toHaveCount(0);
    };
    const toPreview = async () => {
      await question.getByRole('radio', { name: t('clubImport.questions.enable.yes') }).check();
      await next.click();
      await expect(page.locator('[data-import-enabling]')).toBeVisible();
    };

    await page.goto('/verwaltung');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    // Turning off erases values, so the core asks for the passkey.
    await withPasskey(page, () => api(page, 'PUT', '/api/v1/members/fields', { fields: [] }));
    expect(await turnedOn(page)).toEqual([]);

    // Without an answer the question takes the focus.
    await toQuestion();
    await vos.check('Einschalten');
    await next.click();
    await expect(page.locator('[data-import-message]')).toHaveText(t('clubImport.questions.missing.message'));
    await expect(question).toBeFocused();
    await vos.check('Einschalten ohne Antwort');

    // Stopped in the preview: nothing is turned on.
    await toPreview();
    await expect(page.locator('[data-import-enabling]')).toContainText(t('memberFields.label.postal_code'));
    await vos.check('Vorschau schaltet ein');
    await page.goto('/verwaltung');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    expect(await turnedOn(page), 'after stopping in the preview').toEqual([]);

    // Imported: the details are on and the new person has theirs.
    await toQuestion();
    await toPreview();
    expect(await turnedOn(page), 'before the import').toEqual([]);
    const contacts = page.locator('[data-import-done-contacts]');
    await withFreshConfirmation(page, () => page.getByRole('button', { name: t('clubImport.import'), exact: true }).click(), contacts);
    await expect(page.locator('[data-import-result] [role="status"]')).toContainText(t('clubImport.done.created_other', { count: 2 }));
    expect(await turnedOn(page), 'after the import').toEqual(DETAILS);
    const { members } = (await api(page, 'GET', '/api/v1/members?status=all&limit=500')) as { members: Record<string, unknown>[] };
    expect(members.find((m) => m.given_name === 'Nele' && m.family_name === `Neu ${view}`)).toMatchObject({
      member_number: `E-${view}`,
      email: 'nele@example.org',
      postal_code: '01067',
      country: 'DE',
    });
    // Clara was in the register already, so her email stayed out.
    await expect(contacts).toContainText(t('clubImport.done.contacts_one', { count: 1 }));
    await expect(contacts.locator('[data-import-contact-rows]')).toContainText(`${clara.given_name} ${clara.family_name}`);
    await vos.check('Ergebnis mit Weg zum Export');

    await contacts.getByRole('link', { name: t('clubImport.contactSteps.toExport') }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('clubExport.columns.title') })).toBeVisible();
    for (const c of ['id', 'given_name', 'joined_on', 'email', 'postal_code']) {
      await expect(page.locator(`input[name="vos-export-column"][value="${c}"]`)).toBeChecked();
    }
    await vos.check('Export Spalten');
    await page.getByRole('button', { name: t('clubExport.next'), exact: true }).click();
    const note = page.locator('[data-export-contacts]');
    await expect(note).toBeVisible();
    await vos.check('Export mit Hinweis');
    if (test.info().project.use.hasTouch) {
      await note.evaluate((el) => el.scrollIntoView({ block: 'start' }));
      await vos.look('Export Hinweis');
    }
  });
});
