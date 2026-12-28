import { readFile } from 'node:fs/promises';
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
// (LAST_FLOW in src/flow.ts), one view after the other. For the same reason
// it holds what else needs a real import: a list of 100 people whose
// contact data stays out, and two people of the same name on the way
// through the export and back.
const t = texts('app');

const DETAILS = ['member_number', 'email', 'phone', 'street', 'postal_code', 'city', 'country'];

/** The list of 100 names is the last part of the page, and no list above it shows more than five entries. */
async function expectListLast(page: Page): Promise<void> {
  const found = await page.locator('[data-import-contact-rows]').evaluate((list) => {
    const main = list.closest('main')!;
    const top = list.closest('section')!.getBoundingClientRect().top;
    const visible = (el: Element) => el.checkVisibility();
    return {
      rows: list.querySelectorAll('li').length,
      buttonsBelow: [...main.querySelectorAll('button, a')].filter((b) => visible(b) && b.getBoundingClientRect().bottom > top).map((b) => b.textContent),
      longAbove: [...main.querySelectorAll('ul')].filter((ul) => ul !== list && [...ul.children].filter(visible).length > 5).length,
    };
  });
  expect(found).toEqual({ rows: 100, buttonsBelow: [], longAbove: 0 });
}

const turnedOn = async (page: Page) => ((await api(page, 'GET', '/api/v1/members/fields')) as { fields: string[] }).fields;

test('Import schaltet Angaben ein', async ({ page, vos }) => {
  // Up to three other views first.
  test.setTimeout(700_000);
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

    // 100 people without the details: the names come after everything else.
    const hundred = Array.from({ length: 100 }, (_, i) => `Mila;Hundert ${view} ${i + 1};2020-01-01;mila${i + 1}@example.org`);
    const upload = async (name: string, buffer: Buffer) => {
      await page.goto('/verwaltung/import');
      await page.getByLabel(t('clubImport.file.label')).setInputFiles({ name, mimeType: 'text/csv', buffer });
      await next.click();
      await expect(page.getByRole('heading', { level: 1, name: t('clubImport.mapping.title') })).toBeVisible();
      await next.click();
    };
    const lookAt = async (name: string, selector: string, block: 'start' | 'end') => {
      if (!test.info().project.use.hasTouch) return;
      await page.locator(selector).evaluate((el, b) => el.scrollIntoView({ block: b }), block);
      await vos.look(name);
    };
    await upload('hundert.csv', Buffer.from(['Vorname;Nachname;Eintritt;E-Mail', ...hundred, ''].join('\r\n')));
    await question.getByRole('radio', { name: t('clubImport.questions.enable.no') }).check();
    await next.click();
    await expect(page.getByRole('heading', { level: 1, name: t('clubImport.preview.title') })).toBeVisible();
    await expectListLast(page);
    await vos.check('Hundert Namen Vorschau');
    await lookAt('Hundert Namen Vorschau Hinweis', '[data-import-without-contacts]', 'start');
    await lookAt('Hundert Namen Vorschau Liste', '[data-import-contact-rows]', 'start');
    const hundredDone = page.locator('[data-import-done-contacts]');
    await withFreshConfirmation(page, () => page.getByRole('button', { name: t('clubImport.import'), exact: true }).click(), hundredDone);
    await expectListLast(page);
    await vos.check('Hundert Namen Ergebnis');
    await lookAt('Hundert Namen Ergebnis Liste', '[data-import-contact-rows]', 'start');
    expect(await turnedOn(page), 'after an import without the details').toEqual([]);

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
    await expect(page.locator('[data-import-contact-rows]')).toContainText(`${clara.given_name} ${clara.family_name}`);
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

    // Two people with the same name and joining date, both taken over.
    const twin = `Zwilling ${view}`;
    const twins = ['senior', 'junior'].map((n) => `Karl;${twin};2019-05-01;karl.${n}@example.org`);
    await upload('zwei.csv', Buffer.from(['Vorname;Nachname;Eintritt;E-Mail', ...twins, ''].join('\r\n')));
    await page.getByRole('radio', { name: t('clubImport.questions.duplicates.distinctBoth') }).check();
    await next.click();
    const result = page.locator('[data-import-result] [role="status"]');
    await withFreshConfirmation(page, () => page.getByRole('button', { name: t('clubImport.import'), exact: true }).click(), result);
    await expect(result).toContainText(t('clubImport.done.created_other', { count: 2 }));
    const both = async () => {
      const all = (await api(page, 'GET', '/api/v1/members?status=all&limit=500')) as { members: Record<string, unknown>[] };
      return all.members.filter((m) => m.family_name === twin).map((m) => `${m.joined_on} ${m.email}`).sort();
    };
    expect(await both()).toEqual(['2019-05-01 karl.junior@example.org', '2019-05-01 karl.senior@example.org']);

    // Exported through the menu and read in again: nobody is asked about, nothing changes.
    await page.goto('/verwaltung');
    await page.locator('main a[href="/verwaltung/export"]').first().click();
    const exportNext = page.getByRole('button', { name: t('clubExport.next'), exact: true });
    await exportNext.click();
    await page.locator('input[name="vos-export-purpose"][value="import"]').check();
    await exportNext.click();
    await page.locator('input[name="vos-export-format"][value="csv"]').check();
    const download = page.waitForEvent('download');
    await withFreshConfirmation(page, () => page.getByRole('button', { name: t('clubExport.download') }).click(), page.getByText(t('clubExport.started')));
    const exported = (await readFile(await (await download).path())).toString('utf8');
    expect(exported.split('\r\n')[0]).toBe('\ufeffVorname;Nachname;Eintritt;Mitgliedsnummer;E-Mail;Telefon;Straße;Postleitzahl;Ort;Land;VereinOS-Kennung');
    await upload('export.csv', Buffer.from(exported));
    await expect(page.locator('[data-import-summary]')).toContainText(t('clubImport.preview.part.updated', { count: 0 }));
    await expect(page.locator('[data-import-summary]')).toContainText(t('clubImport.preview.part.new', { count: 0 }));
    await expect(page.getByText(t('clubImport.preview.nothing'))).toBeVisible();
    await vos.check('Export wieder eingelesen');

    // A new address changes only the one of them.
    await upload('export.csv', Buffer.from(exported.replaceAll('karl.junior@example.org', 'karl@example.org').split('\r\n').filter((l, i) => i === 0 || l.includes(twin)).join('\r\n')));
    await expect(page.locator('[data-import-changes] tbody tr')).toHaveCount(1);
    await expect(page.locator('[data-import-summary]')).toContainText(t('clubImport.preview.part.unchanged', { count: 1 }));
    await vos.check('Export mit einer Änderung');
  });
});
