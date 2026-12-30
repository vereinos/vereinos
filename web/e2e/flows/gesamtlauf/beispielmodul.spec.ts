import { appendFileSync, existsSync, readFileSync, readdirSync, renameSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { ADMIN, api, authenticator, pace, removeAuthenticator, request, savePasskey, withFreshConfirmation } from '../../src/core.ts';
import { env } from '../../src/env.ts';
import { texts } from '../../src/i18n.ts';

// The import assistant from end to end (scripts/gesamtlauf): the real core,
// the real supervisor and the example module (templates/module), nothing
// played with page.route. After each step the test asks the script for a
// copy of the volume of the module and looks into that, not into what the
// module says about itself. All people are made up; their names occur
// nowhere else, so a search for them is conclusive.
const t = texts('app');

/** The folder shared with scripts/gesamtlauf; it goes with the run. */
const EXCHANGE = process.env.VOS_E2E_EXCHANGE ?? '/exchange';
const MODULE = 'beispiel';
const LIST = `/api/v1/club-import/lists/${MODULE}/loans`;
const WIZARD = `/verwaltung/import?modul=${MODULE}&liste=loans`;

const ANNA = { given_name: 'Quirinhilde', family_name: 'Nebelthau', joined_on: '2019-03-01', member_number: 'MGX-70431' };
const BERT = { given_name: 'Ottokarius', family_name: 'Windbruch', joined_on: '2021-09-15', member_number: 'MGX-70977' };
const ITEMS = { 'LEIH-5501': 'Klappzelt Nordkapwind', 'LEIH-5502': 'Beamer Suedkapwind', 'LEIH-5503': 'Leiter Westkapwind' };
const STAYS = 'Hagebuttenvermerk';
const HEADER = ['Inventarnummer', 'Gegenstand', 'Ausgeliehen von', 'Mitgliedsnummer', 'Ausgeliehen am', 'Bemerkung'];
// The second row names its member only by number.
const ROWS = [
  ['LEIH-5501', ITEMS['LEIH-5501'], `${ANNA.given_name} ${ANNA.family_name}`, '', '01.05.2026', STAYS],
  ['LEIH-5502', ITEMS['LEIH-5502'], '', BERT.member_number, '02.05.2026', STAYS],
  ['LEIH-5503', ITEMS['LEIH-5503'], `${ANNA.given_name} ${ANNA.family_name}`, '', '', STAYS],
];
const CSV = [HEADER, ...ROWS].map((r) => r.join(';')).join('\r\n');
const MAPPING = { item_no: 'Inventarnummer', item: 'Gegenstand', 'borrower.name': 'Ausgeliehen von', 'borrower.number': 'Mitgliedsnummer', lent_on: 'Ausgeliehen am' };
const file = { name: 'leihgaben.csv', mimeType: 'text/csv', buffer: Buffer.from(CSV) };

/** What must never reach the module: names, numbers and the column that is not mapped. */
const PRIVATE = [...[ANNA, BERT].flatMap((m) => [m.given_name, m.family_name, m.member_number]), STAYS];

interface Loan {
  item: string;
  member: string;
  lent_on?: string;
}

/** A copy of the volume of the module: every file with its bytes. */
interface Volume {
  files: Map<string, Buffer>;
  loans: Record<string, Loan>;
}

let copies = 0;

/** Has scripts/gesamtlauf copy the volume of the module, and reads the copy. */
async function volume(): Promise<Volume> {
  const n = ++copies;
  const dir = path.join(EXCHANGE, `volume-${n}`);
  writeFileSync(path.join(EXCHANGE, 'ask.new'), String(n));
  renameSync(path.join(EXCHANGE, 'ask.new'), path.join(EXCHANGE, 'ask'));
  await expect.poll(() => existsSync(`${dir}.done`) || existsSync(`${dir}.failed`), { timeout: 60_000 }).toBe(true);
  expect(existsSync(`${dir}.done`), `copy ${n} of the volume`).toBe(true);
  const files = new Map<string, Buffer>();
  for (const e of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (e.isFile()) files.set(path.relative(dir, path.join(e.parentPath, e.name)), readFileSync(path.join(e.parentPath, e.name)));
  }
  const raw = files.get('loans.json');
  const v = { files, loans: raw ? (JSON.parse(raw.toString()) as Record<string, Loan>) : {} };
  // At every look, not only at the end: it must never have been there.
  for (const word of PRIVATE) expect(holds(v, word), `private word ${PRIVATE.indexOf(word)} in copy ${n} of the volume`).toBe(false);
  return v;
}

/** Whether a file of v, or its name, holds word, whatever its case. */
function holds(v: Volume, word: string): boolean {
  return [...v.files].some(([name, data]) => `${name}\n${data.toString('latin1')}`.toLowerCase().includes(word.toLowerCase()));
}

const bytes = (v: Volume) => [...v.files].map(([name, data]) => `${name} ${data.toString('base64')}`).sort();

/** Notes a proven step for the report: counts only, never a name or an identifier. */
function proven(step: string, detail: string): void {
  appendFileSync(path.join(EXCHANGE, 'steps'), `${step}\t${detail}\n`);
}

const next = (page: Page) => page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();

/** The page of the list says what is missing and does not take a file. */
async function expectBlocked(page: Page): Promise<void> {
  await page.goto(WIZARD);
  await expect(page.locator('[data-import-blocked]')).toBeVisible();
  await page.getByLabel(t('clubImport.file.label')).setInputFiles(file);
  await next(page);
  await expect(page.locator('[data-import-message]')).toHaveText(t('listImport.blocked.first'));
  await expect(page.locator('select[name^="vos-import-map-"]')).toHaveCount(0);
}

/** Opens the list and goes with the file to the step "Das geht hinaus". */
async function toOut(page: Page): Promise<void> {
  await page.goto(WIZARD);
  await page.getByLabel(t('clubImport.file.label')).setInputFiles(file);
  await next(page);
  await expect(page.locator('select[name="vos-import-map-borrower.number"]')).toHaveValue('Mitgliedsnummer');
  await next(page);
  await expect(page.locator('[data-import-out]')).toBeVisible();
  await expect(page.locator('[data-import-stays]')).toContainText('Bemerkung');
}

const summary = (created: number, existing: number) =>
  t('clubImport.preview.summary_other', {
    count: ROWS.length,
    parts: [
      t('clubImport.preview.part.new', { count: created }),
      t('clubImport.preview.part.existing', { count: existing }),
      t('clubImport.preview.part.invalid', { count: 0 }),
    ].join(', '),
  });

/** The preview with a mapping, the one call that sends the rows to the module, from inside the page. */
async function preview(page: Page): Promise<{ status: number; error?: string }> {
  return page.evaluate(
    async ({ url, csv, mapping }) => {
      const form = new FormData();
      form.append('mapping', mapping);
      form.append('file', new File([csv], 'leihgaben.csv', { type: 'text/csv' }));
      const res = await fetch(url, { method: 'POST', body: form, credentials: 'same-origin' });
      const body = (await res.json()) as { error?: string };
      return { status: res.status, error: body.error };
    },
    { url: `${LIST}/preview`, csv: CSV, mapping: JSON.stringify(MAPPING) },
  );
}

async function setUp(page: Page): Promise<{ anna: string }> {
  expect(env.setupCode, 'VOS_E2E_SETUP_CODE is missing').not.toBe('');
  const admin = await authenticator(page);
  await page.goto('/');
  await page.getByLabel(t('auth.setup.codeLabel')).fill(env.setupCode);
  await page.getByLabel(t('auth.setup.nameLabel')).fill(ADMIN);
  await pace(2);
  await page.getByRole('button', { name: t('auth.setup.submit') }).click();
  await expect
    .poll(async () => ((await request(page, 'GET', '/api/v1/auth/status')).body as { authenticated?: boolean }).authenticated)
    .toBe(true);
  await api(page, 'PUT', '/api/v1/members/fields', { fields: ['member_number'] });
  const ids: string[] = [];
  for (const m of [ANNA, BERT]) ids.push(((await api(page, 'POST', '/api/v1/members', m)) as { id: string }).id);

  // The core has the supervisor install the module, as its page does.
  const { modules } = (await api(page, 'GET', '/api/v1/modules/catalog')) as { modules: { id: string; version: string; manifest_sha256: string; publisher: string }[] };
  const entry = modules.find((m) => m.id === MODULE)!;
  expect(entry, 'the module in the catalog').toBeTruthy();
  await api(page, 'POST', `/api/v1/modules/${MODULE}/install`, { version: entry.version, manifest_sha256: entry.manifest_sha256, publisher: entry.publisher });
  await expect
    .poll(
      async () => {
        const o = (await api(page, 'GET', '/api/v1/modules')) as { modules: { id: string; state: string; managed: boolean }[] };
        const l = (await api(page, 'GET', '/api/v1/club-import/lists')) as { lists: { module: string }[] };
        return `${o.modules.find((m) => m.id === MODULE)?.state} ${l.lists.some((x) => x.module === MODULE)}`;
      },
      { timeout: 90_000 },
    )
    .toBe('running true');
  await savePasskey(admin, 'admin');
  await removeAuthenticator(admin);
  return { anna: ids[0]! };
}

test('Gesamtlauf mit dem Beispielmodul', async ({ page }) => {
  const { anna } = await setUp(page);

  await test.step('zustimmen', async () => {
    await expectBlocked(page);
    expect(await preview(page), 'preview before the consent').toEqual({ status: 409, error: 'consent_missing' });
    expect(Object.keys((await volume()).loans)).toHaveLength(0);
    await page.locator('[data-import-consent-read]').click();
    const consent = page.locator('[data-import-consent]');
    await expect(consent.locator('[data-import-consent-text]')).toBeVisible();
    await consent.locator('[data-import-consent-check]').check();
    await withFreshConfirmation(page, () => page.locator('[data-import-consent-allow]').click(), page.locator('[data-import-note]').filter({ hasText: /./ }));
    await expect(page.locator('[data-import-blocked]')).toHaveCount(0);
    expect(Object.keys((await volume()).loans), 'after the consent').toHaveLength(0);
    proven('zustimmen', 'vorher gesperrt (409), Modul leer; danach geht es weiter');
  });

  const saved = await test.step('einlesen', async () => {
    await toOut(page);
    await page.locator('[data-import-send]').click();
    await expect(page.locator('[data-import-summary]')).toHaveText(summary(3, 0));
    expect(Object.keys((await volume()).loans), 'after the preview').toHaveLength(0);
    await withFreshConfirmation(page, () => page.locator('[data-import-save]').click(), page.locator('[data-import-result]'));
    const v = await volume();
    expect(Object.keys(v.loans).sort()).toEqual(Object.keys(ITEMS));
    for (const [no, item] of Object.entries(ITEMS)) expect(v.loans[no]!.item).toBe(item);
    const members = Object.values(v.loans).map((l) => l.member);
    expect(new Set(members).size, 'members').toBe(2);
    expect(v.loans['LEIH-5501']!.member === v.loans['LEIH-5503']!.member, 'the same member twice').toBe(true);
    expect(members.every((m) => m.length >= 16), 'pseudonyms').toBe(true);
    expect(v.loans['LEIH-5501']!.lent_on).toBe('2026-05-01');
    // What the logs must not hold (scripts/gesamtlauf searches them).
    writeFileSync(path.join(EXCHANGE, 'words'), [...PRIVATE, ...Object.values(ITEMS), ...Object.keys(ITEMS), ...new Set(members)].join('\n') + '\n');
    proven('einlesen', '3 Zeilen, 2 Mitglieder, 1 Zuordnung nur per Nummer; danach 3 Einträge');
    return v;
  });
  const annaSub = saved.loans['LEIH-5501']!.member;

  await test.step('erneut', async () => {
    await toOut(page);
    await page.locator('[data-import-send]').click();
    await expect(page.locator('[data-import-summary]')).toHaveText(summary(0, 3));
    await expect(page.locator('[data-import-save]')).toHaveCount(0);
    expect(bytes(await volume()), 'the volume is the same, byte by byte').toEqual(bytes(saved));
    proven('erneut', '0 neu, 3 vorhanden, kein Knopf „Einlesen“, Bestand bytegleich');
  });

  await test.step('zuruecknehmen', async () => {
    await page.goto(`/verwaltung/module/${MODULE}`);
    const entry = page.locator('[data-import-consent-list="loans"]');
    await expect(entry).toHaveAttribute('data-import-consent-state', 'given');
    await entry.locator('[data-import-consent-action="withdraw"]').click();
    await withFreshConfirmation(page, () => page.locator('[data-import-consent-withdraw]').click(), page.locator('[data-import-consent-list="loans"][data-import-consent-state="missing"]'));
    await expectBlocked(page);
    expect(await preview(page), 'preview after the withdrawal').toEqual({ status: 409, error: 'consent_missing' });
    expect(bytes(await volume()), 'the volume stays').toEqual(bytes(saved));
    proven('zuruecknehmen', 'wieder gesperrt, Vorschau mit Zuordnung 409 consent_missing, Bestand bleibt (3 Einträge)');
  });

  await test.step('loeschen', async () => {
    await page.goto(`/verwaltung/personen/${anna}`);
    await page.getByRole('button', { name: t('members.erase.start') }).click();
    await expect(page.locator('[data-erase-goes]')).toContainText(MODULE);
    const gone = page.getByRole('button', { name: t('members.erase.start') });
    await withFreshConfirmation(page, () => page.getByRole('button', { name: t('members.erase.confirm'), exact: true }).click(), gone, () => expect(gone).toHaveCount(0));
    interface Protocol {
      open_total: number;
      history: { action: string; target?: { id: string }; details?: Record<string, string> }[];
    }
    const protocol = async () => (await api(page, 'GET', '/api/v1/erasures?limit=50')) as Protocol;
    await expect.poll(async () => (await protocol()).open_total, { timeout: 90_000 }).toBe(0);
    const mine = (await protocol()).history.filter((h) => h.target?.id === anna).map((h) => `${h.action} ${h.details?.part ?? ''}`.trim());
    expect(mine).toContain(`erasure.part ${MODULE}`);
    expect(mine).toContain('erasure.done');
    await page.goto('/verwaltung/loeschungen');
    await expect(page.getByRole('heading', { level: 1, name: t('erasures.title') })).toBeVisible();
    const v = await volume();
    expect(holds(v, annaSub), 'the pseudonym of the erased member in the volume').toBe(false);
    for (const no of ['LEIH-5501', 'LEIH-5503'] as const) {
      expect(holds(v, no) || holds(v, ITEMS[no]), 'an entry of the erased member in the volume').toBe(false);
    }
    expect(v.loans).toEqual({ 'LEIH-5502': saved.loans['LEIH-5502'] });
    proven('loeschen', 'im Löschprotokoll abgeschlossen; 2 Einträge und Pseudonym weg, 1 Eintrag des anderen unverändert');
    // The search of volume() finds what is there, so what it did not find was not.
    for (const item of Object.values(ITEMS)) expect(holds(saved, item), 'cross-check: an item in the volume').toBe(true);
    proven('volume', `${copies} Kopien des Volumes ohne Namen, Mitgliedsnummer und nicht zugeordnete Spalte (${PRIVATE.length} Suchwörter); Gegenprobe: 3 Gegenstände gefunden`);
  });
});
