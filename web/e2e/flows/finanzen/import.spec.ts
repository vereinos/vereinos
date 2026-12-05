import type { Locator, Page } from '@playwright/test';
import { expect, test, type Vos } from '../../src/check.ts';
import { withLock } from '../../src/core.ts';
import { pageFetch } from '../../src/fetch.ts';
import { day } from '../../src/i18n.ts';
import { BANK, plain, signIn, slot, status, t } from './steps.ts';

// The import of old records (F2b-ii) through the wizard, previews only:
// nothing is ever taken over, so the shared database stays as it is
// (checked through the API at the end). Under the lock finanzen-import,
// so the four projects never meet as "another import is running" (429).
test('Import Altbestand', async ({ page, vos }, info) => {
  test.setTimeout(240_000);
  const n = slot(info);
  const year = Number(day().slice(0, 4));
  const [y, m, d] = day().split('-');
  const today = `${d}.${m}.${y}`;
  // UTF-8, header in line 1, only K1 ("Giro"): line 4 a sum without a date, line 5 an expense
  // on an income category, line 6 a formula; all on today.
  const csv = [
    'Datum;Text;Betrag;Konto;Kategorie',
    `${today};Import-Probe ${n} Spende;12,50;Giro;Spenden`,
    `${today};Import-Probe ${n} Versicherung;-3,40;Giro;Versicherung`,
    ';Summe;9,10;;',
    `${today};Import-Probe ${n} Rückzahlung;-1,00;Giro;Spenden`,
    `${today};=SUMME(C2:C3);1,00;Giro;Spenden`,
    '',
  ].join('\r\n');
  await signIn(page, vos);

  await withLock('finanzen-import', async () => {
    const before = await imports(page, year);
    const link = page.getByRole('link', { name: t('import.entry'), exact: true });
    await expect(link).toBeVisible();
    await link.click();
    await expect(page).toHaveURL(new RegExp(`/import\\?year=${year}$`));
    await atStep(page, 1, 'file');
    await expect(page.getByText(t('import.file.excel'), { exact: true })).toBeVisible();
    // The first preview asks with columns no file has, for the header: 422 column_missing on purpose.
    vos.expectAnswer(`/api/years/${year}/imports/preview`, 422);
    await page.getByLabel(t('import.file.label'), { exact: true }).setInputFiles({ name: `kassenbuch-${n}.csv`, mimeType: 'text/csv', buffer: Buffer.from(csv, 'utf8') });
    await expect(page.getByText(t('import.file.chosen', { name: `⁨kassenbuch-${n}.csv⁩` }), { exact: true })).toBeVisible();
    await shot(page, vos, 'Import 1: Datei gewählt');

    await nextStep(page, 2, 'columns');
    await expect(field(page, 'import.field.date')).toHaveValue('Datum');
    await expect(field(page, 'import.field.amount')).toHaveValue('Betrag');
    await expect(field(page, 'import.field.account')).toHaveValue('Konto');
    await shot(page, vos, 'Import 2: Spalten vorgeschlagen');

    await nextStep(page, 3, 'accounts');
    await wizard(page).getByLabel(t('import.accounts.for', { value: '⁨Giro⁩' }), { exact: true }).selectOption({ label: t('ledger.accountChip', BANK) });
    await shot(page, vos, 'Import 3: Konten');

    await nextStep(page, 4, 'categories');
    await target(page, '⁨Spenden⁩', t('import.target.category.IN', { name: 'Spenden' }));
    await target(page, '⁨Versicherung⁩', t('import.target.category.OUT', { name: 'Versicherungen' }));
    await shot(page, vos, 'Import 4: Kategorien');

    // The preview names every error by line, field and text.
    await nextStep(page, 5, 'preview');
    const errorLine = (line: number, field: string, code: string) => t('import.preview.errorLine', { line, field: t(`import.field.${field}`), code: t(`import.code.${code}`) });
    for (const e of [errorLine(4, 'date', 'date_missing'), errorLine(6, 'text', 'formula'), errorLine(5, 'target', 'category_direction')]) {
      await expect(wizard(page).getByText(e, { exact: true })).toBeVisible();
    }
    await shot(page, vos, 'Import 5: Vorschau mit Fehlern');

    // Corrected: a pattern for line 5, then lines 4 and 6 skipped together.
    await page.getByRole('button', { name: t('action.back'), exact: true }).click();
    await atStep(page, 4, 'categories');
    await page.getByRole('button', { name: t('import.patterns.add'), exact: true }).click();
    await wizard(page).getByLabel(t('import.patterns.contains', { n: 1 }), { exact: true }).fill('Rückzahlung');
    await target(page, t('import.patterns.name', { n: 1 }), t('import.target.category.OUT', { name: 'Versicherungen' }));
    await nextStep(page, 5, 'preview');
    await expect(wizard(page).getByText(errorLine(5, 'target', 'category_direction'), { exact: true })).toHaveCount(0);
    for (const line of [4, 6]) await wizard(page).locator(`[data-import-line="${line}"]`).getByRole('checkbox').check();
    await target(page, t('import.preview.markedName'), t('import.target.skip'));
    await shot(page, vos, 'Import 5: Zeilen markiert');
    await wizard(page).getByRole('button', { name: t('import.preview.assign_other', { count: 2 }), exact: true }).click();
    await expect(wizard(page).getByText(t('import.preview.noErrors'), { exact: true }).or(wizard(page).locator('[data-import-line="2"]'))).toBeVisible();
    await expect(wizard(page).getByText(errorLine(4, 'date', 'date_missing'), { exact: true })).toHaveCount(0);

    // A wrong closing balance shows its difference and keeps the step.
    await nextStep(page, 6, 'balances');
    const balance = wizard(page).getByLabel(t('import.balances.stated', { code: BANK.code }), { exact: true });
    await balance.fill('0,01');
    const difference = wizard(page).locator(`[data-import-difference="${BANK.code}"]`);
    // "Die Kasse käme auf … mehr/weniger als dein Excel", with what to check.
    await expect(difference).toContainText(t('import.balances.differenceMore', { amount: '§' }).split('§')[0]!);
    await expect(difference).toContainText(t('import.balances.check.opening'));
    await shot(page, vos, 'Import 6: Endbestand mit Differenz');
    await page.getByRole('button', { name: t('action.next'), exact: true }).click();
    await expect(wizard(page).locator('[data-import-need]')).toHaveText(t('import.need.difference'));
    await atStep(page, 6, 'balances', false);

    // The balance after as the preview has it; other projects book on K1 meanwhile, so it may take a second try.
    await expect(async () => {
      const after = await wizard(page).locator(`[data-import-account="${BANK.code}"] dd`).nth(4).textContent();
      await balance.fill(plain(after ?? '').replace(/[^\d,−-]/g, '').replace('−', '-'));
      await expect(difference).toHaveText(t('import.balances.match'), { timeout: 5_000 });
    }).toPass({ timeout: 60_000 });
    await nextStep(page, 7, 'commit');
    const notice = wizard(page).locator('[data-import-notice="r16"]');
    await expect(notice).toContainText(t('import.commit.noticeTitle'));
    await expect(notice).toContainText(t('import.commit.notice', { year }));
    await expect(page.getByRole('button', { name: t('import.commit.submit_other', { count: 3 }), exact: true })).toBeVisible();
    await expect(wizard(page).locator('[data-import-final]')).toContainText(t('import.commit.final'));
    await shot(page, vos, 'Import 7: Übernehmen mit Hinweis');
    // The notice R16 itself: title above the text, also at 360 px.
    await notice.scrollIntoViewIfNeeded();
    await vos.check('Import 7: Vorläufiger Hinweis');

    // "Später": back to the cash book; the file has to be chosen again, after a reload too.
    await page.getByRole('button', { name: t('import.wizard.later'), exact: true }).click();
    await expect(page.getByRole('heading', { level: 1, name: t('ledger.title') })).toBeVisible();
    await expect(status(page, t('import.closed.later'))).toBeVisible();
    await vos.check('Import später, Kassenbuch');
    await page.getByRole('link', { name: t('import.entry'), exact: true }).click();
    await page.reload();
    await atStep(page, 1, 'file', false);
    await expect(wizard(page).getByText(t('import.resume.chooseAgain'), { exact: true })).toBeVisible();
    await shot(page, vos, 'Import nach Neuladen: Datei erneut wählen');

    // "Jetzt nicht" discards the draft.
    await page.getByRole('button', { name: t('import.wizard.notNow'), exact: true }).click();
    await expect(status(page, t('import.closed.notNow'))).toBeVisible();
    expect(await page.evaluate(() => Object.keys(sessionStorage).filter((k) => k.startsWith('finanzen.import')))).toEqual([]);
    await vos.check('Import verworfen, Kassenbuch');

    // Previews only: no import, no entry of the file.
    expect(await imports(page, year)).toEqual(before);
    expect(await entryTexts(page, year)).not.toContainEqual(expect.stringContaining(`Import-Probe ${n}`));
  });
});

function wizard(page: Page): Locator {
  return page.locator('[data-setup-wizard]');
}

function field(page: Page, key: string): Locator {
  return wizard(page).getByLabel(t(key), { exact: true });
}

/** The wizard shows step of 7 with the title of name, "Später" and "Jetzt nicht", the focus on the title after a change of step. */
async function atStep(page: Page, step: number, name: string, focused = step > 1): Promise<void> {
  const heading = page.getByRole('heading', { level: 2, name: t(`import.step.${name}.title`), exact: true });
  await expect(heading).toBeVisible();
  await expect(page.getByText(t('import.wizard.step', { step, steps: 7 }), { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('import.wizard.later'), exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: t('import.wizard.notNow'), exact: true })).toBeVisible();
  if (focused) await expect(heading).toBeFocused();
}

async function nextStep(page: Page, step: number, name: string): Promise<void> {
  // A preview may still run: "Weiter" then says to wait a moment, a second click goes on.
  await expect(async () => {
    await page.getByRole('button', { name: t('action.next'), exact: true }).click();
    await expect(page.getByText(t('import.wizard.step', { step, steps: 7 }), { exact: true })).toBeVisible({ timeout: 3_000 });
  }).toPass({ timeout: 30_000 });
  await atStep(page, step, name);
}

/** Chooses the target of name: the option with label. */
async function target(page: Page, name: string, label: string): Promise<void> {
  await wizard(page).getByLabel(t('import.target.label', { name }), { exact: true }).selectOption({ label });
}

/**
 * The check of a step: on a phone the hint of the wizard and the buttons
 * "Später"/"Jetzt nicht" in the picture, on the desktop the page from the top.
 */
async function shot(page: Page, vos: Vos, name: string): Promise<void> {
  const phone = (page.viewportSize()?.width ?? 0) < 600;
  if (phone) await wizard(page).locator('p').last().scrollIntoViewIfNeeded();
  else await page.evaluate(() => window.scrollTo(0, 0));
  await vos.check(name);
}

async function imports(page: Page, year: number): Promise<unknown> {
  const r = await pageFetch(page, 'GET', `/api/years/${year}/imports`);
  expect(r.status).toBe(200);
  return (JSON.parse(r.text) as { imports: unknown[] | null }).imports ?? [];
}

/** Every text of the entries of K1 in year, page by page. */
async function entryTexts(page: Page, year: number): Promise<string[]> {
  const accounts = JSON.parse((await pageFetch(page, 'GET', '/api/accounts')).text) as { accounts: { id: string; code: string }[] };
  const k1 = accounts.accounts.find((a) => a.code === BANK.code)!;
  const texts: string[] = [];
  let after: number | undefined;
  for (;;) {
    const q = new URLSearchParams({ account_id: k1.id, year: String(year), limit: '500', ...(after !== undefined ? { after: String(after) } : {}) });
    const r = await pageFetch(page, 'GET', `/api/entries?${q}`);
    expect(r.status).toBe(200);
    const body = JSON.parse(r.text) as { entries: { number: number; text: string }[]; more: boolean };
    texts.push(...body.entries.map((e) => e.text));
    if (!body.more || body.entries.length === 0) return texts;
    after = body.entries.at(-1)!.number;
  }
}
