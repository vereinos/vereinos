import type { Page } from '@playwright/test';
import { expect, test } from '../../src/check.ts';
import { texts } from '../../src/i18n.ts';

// The import into a list of a module: the choice what to import, the
// permission for the member identifier, two columns for one name, "what goes
// out", the errors of rows, the import, an unclear result and "Later", and
// the permission on the page of the module. The core of --core runs without
// vos-supervisor and without modules, so the test plays the core with
// page.route; module, members and table are made up.
const t = texts('app');

const LIST = '**/api/v1/club-import/lists/rettungshunde/dogs';
const SHA = 'c'.repeat(64);
const both = (de: string, en: string) => ({ de, en });
const MODULE = both('Rettungshunde', 'Rescue dogs');
const DOGS = both('Hunde', 'Dogs');
const HEADER = ['Rufname', 'Vorname', 'Nachname', 'Geboren', 'Bemerkung', 'Futter'];
const MAPPING = {
  call_name: 'Rufname',
  'handler.given_name': 'Vorname',
  'handler.family_name': 'Nachname',
  born_on: 'Geboren',
  note: 'Bemerkung',
};
const ROWS = [
  { line: 2, cells: ['Asta', 'Greta', 'Probe', '01.02.2020', 'ruhig', 'trocken'] },
  { line: 3, cells: ['Bero', 'Hans', 'Probe', '31.02.2021', '', 'nass'] },
];
const member = both('Hundeführer', 'Handler');
const FIELDS = [
  { key: 'call_name', name: both('Rufname', 'Call name'), description: both('So wird der Hund gerufen.', 'What the dog is called.'), type: 'text', required: true, max_length: 60, targets: ['call_name'] },
  { key: 'handler', name: member, type: 'member', required: true, targets: ['handler.number', 'handler.name', 'handler.given_name', 'handler.family_name'] },
  { key: 'born_on', name: both('Geburtstag', 'Birthday'), type: 'date', required: false, targets: ['born_on'] },
  { key: 'note', name: both('Notiz', 'Note'), type: 'text', required: false, max_length: 200, targets: ['note'] },
];

const file = (name: string) => ({
  name,
  mimeType: 'text/csv',
  buffer: Buffer.from([HEADER, ...ROWS.map((r) => r.cells)].map((r) => r.join(';')).join('\r\n')),
});

/** The core with one list; requests are the uploads, with whether they carry a mapping. */
async function play(page: Page, { allowed = false, origin = 'publisher' } = {}) {
  const core = { allowed, requests: [] as string[], errors: true, stored: false, save: 'ok' as 'ok' | 'unclear', saved: false };
  await page.route('**/api/v1/club-import/access', (route) => route.fulfill({ json: { lists: true } }));
  await page.route('**/api/v1/club-import/lists', (route) =>
    route.fulfill({
      json: {
        lists: [
          {
            module: 'rettungshunde',
            module_name: MODULE,
            kind: 'dogs',
            name: DOGS,
            description: both('Alle Hunde der Staffel mit ihren Hundeführern.', 'All dogs with their handlers.'),
            right: 'rettungshunde.verwalten',
            after: [],
            unique: ['call_name'],
            fields: FIELDS,
            blocked: core.allowed ? [] : [{ reason: 'consent_missing', right: 'core.modules.manage' }],
            members: { can_consent: true, consent: core.allowed ? 'given' : 'missing', numbers: true, visible: true },
          },
        ],
      },
    }),
  );
  await page.route('**/api/v1/modules', (route) =>
    route.fulfill({
      json: {
        supervisor: 'ok',
        modules: [
          {
            id: 'rettungshunde',
            name: MODULE,
            version: '2026.12.1',
            managed: true,
            installed_at: '2026-12-01T10:00:00Z',
            state: 'running',
            sign_in: true,
            disturbed: false,
            resources: { memory_limit_mb: 128, cpu_limit: 0.5, memory_used_bytes: 40 * 1024 * 1024, cpu_percent: 0.4 },
            update: '',
            publisher: 'hundestaffel',
            origin,
            import_consents: [
              {
                kind: 'dogs',
                name: DOGS,
                right: 'rettungshunde.verwalten',
                fields: FIELDS.map(({ key, name, type }) => ({ key, name, type })),
                shown_sha256: SHA,
                state: core.allowed ? 'given' : 'missing',
                granted_at: core.allowed ? '2026-12-28T10:00:00Z' : '',
              },
            ],
          },
        ],
      },
    }),
  );
  await page.route('**/api/v1/modules/catalog', (route) => route.fulfill({ json: { modules: [] } }));
  await page.route('**/api/v1/modules/jobs', (route) => route.fulfill({ json: { jobs: [] } }));
  await page.route('**/api/v1/modules/publishers/refresh', (route) => route.fulfill({ json: { results: {} } }));
  await page.route('**/api/v1/modules/publishers', (route) => route.fulfill({ json: { publishers: [] } }));
  await page.route('**/api/v1/modules/rettungshunde/import-consents/dogs', (route) => {
    core.allowed = route.request().method() === 'PUT';
    return route.fulfill({ status: 204 });
  });
  await page.route(`${LIST}/wizard`, (route) => {
    const method = route.request().method();
    if (method === 'GET') return route.fulfill({ json: core.stored ? { step: 2, sep: '', sheet: 0, mapping: MAPPING } : null });
    core.stored = method === 'PUT';
    return method === 'PUT' ? route.fulfill({ json: {} }) : route.fulfill({ status: 204 });
  });
  await page.route(`${LIST}/preview`, (route) => {
    const checked = (route.request().postData() ?? '').includes('name="mapping"');
    core.requests.push(checked ? 'check' : 'read');
    const failed = checked && core.errors;
    const sample = ROWS.map((r) => ({ ...r, members: checked ? { handler: `${r.cells[1]} ${r.cells[2]}` } : {} }));
    return route.fulfill({
      json: {
        format: 'csv',
        sheets: [],
        sheet: 0,
        sep: ';',
        header: HEADER,
        mapping: MAPPING,
        missing: [],
        rows: 2,
        checked,
        new: !checked || core.saved ? 0 : failed ? 1 : 2,
        existing: core.saved ? 2 : 0,
        failed: failed ? 1 : 0,
        errors: failed
          ? [
              { line: 3, field: 'handler', code: 'member_not_found', value: 'Hans Probe' },
              { line: 3, field: 'born_on', code: 'invalid_date', value: '31.02.2021' },
              { line: 3, field: 'call_name', code: 'module', value: 'Bero', message: both('Der Rufname ist schon vergeben.', 'This call name is taken.') },
            ]
          : [],
        warnings: [],
        sample,
        state: checked && !failed ? 'state-0123456789' : '',
        digest: checked && !failed ? 'd'.repeat(64) : '',
      },
    });
  });
  await page.route(LIST, (route) => {
    core.requests.push('save');
    core.saved = true;
    return core.save === 'ok' ? route.fulfill({ json: { created: 2, existing: 0 } }) : route.fulfill({ status: 504, json: { error: 'unclear' } });
  });
  return core;
}

const h1 = (page: Page, key: string) => expect(page.getByRole('heading', { level: 1, name: t(key) })).toBeVisible();
const next = (page: Page) => page.getByRole('button', { name: t('clubImport.next'), exact: true }).click();

test('Import in eine Liste', async ({ page, vos }) => {
  const core = await play(page);
  await page.goto('/verwaltung/import');
  await expect(page.locator('[data-import-choice]')).toBeVisible();
  await vos.check('Auswahl');

  await page.locator('[data-import-list="rettungshunde/dogs"]').getByRole('link', { name: t('listImport.choice.open') }).click();
  await expect(page.locator('[data-import-blocked]')).toBeVisible();
  await vos.check('Erlaubnis fehlt');

  await page.locator('[data-import-consent-read]').click();
  const consent = page.locator('[data-import-consent]');
  await expect(consent.locator('[data-import-consent-text]')).toBeVisible();
  await vos.check('Erlaubnis lesen');
  await consent.locator('[data-import-consent-check]').check();
  await page.locator('[data-import-consent-allow]').click();
  await expect(page.locator('[data-import-note]')).toBeVisible();
  await expect(page.locator('[data-import-blocked]')).toHaveCount(0);
  await vos.check('Datei');

  await page.getByLabel(t('clubImport.file.label')).setInputFiles(file('hunde.csv'));
  await next(page);
  await h1(page, 'clubImport.mapping.title');
  await expect(page.locator('select[name="vos-import-map-handler.given_name"]')).toHaveValue('Vorname');
  await expect(page.locator('select[name="vos-import-map-handler.family_name"]')).toHaveValue('Nachname');
  await vos.check('Spalten mit Vorname und Nachname');

  await next(page);
  await expect(page.locator('[data-import-out]')).toBeVisible();
  await expect(page.locator('[data-import-out-column]')).toHaveCount(4);
  await expect(page.locator('[data-import-out-warning]')).toBeVisible();
  await expect(page.locator('[data-import-stays]')).toContainText('Futter');
  expect(core.requests).toEqual(['read']);
  await vos.check('Das geht hinaus');
  await page.locator('[data-import-stays]').scrollIntoViewIfNeeded();
  await vos.look('Das bleibt hier');
  await page.locator('[data-import-send]').scrollIntoViewIfNeeded();
  await vos.look('Schicken und prüfen');

  await page.locator('[data-import-send]').click();
  await expect(page.locator('[data-import-errors]')).toBeVisible();
  await expect(page.locator('[data-import-save]')).toHaveCount(0);
  await vos.check('Vorschau mit Fehlern');

  core.errors = false;
  await page.getByRole('button', { name: t('listImport.preview.fixedFile') }).click();
  await page.getByLabel(t('clubImport.file.label')).setInputFiles(file('hunde-neu.csv'));
  await next(page);
  await next(page);
  await expect(page.locator('[data-import-out]')).toBeVisible();
  expect(core.requests).toEqual(['read', 'check', 'read']);
  await page.locator('[data-import-send]').click();
  await expect(page.locator('[data-import-save]')).toBeVisible();
  await vos.check('Vorschau ohne Fehler');

  await page.locator('[data-import-save]').click();
  await expect(page.locator('[data-import-result]')).toBeVisible();
  expect(core.requests).toEqual(['read', 'check', 'read', 'check', 'save']);
  await vos.check('Ergebnis');
});

test('Import in eine Liste: Unklar und Später', async ({ page, vos }) => {
  const core = await play(page, { allowed: true });
  core.errors = false;
  core.save = 'unclear';
  vos.expectAnswer('/api/v1/club-import/lists/rettungshunde/dogs', 504);
  const path = '/verwaltung/import?modul=rettungshunde&liste=dogs';
  await page.goto(path);
  await page.getByLabel(t('clubImport.file.label')).setInputFiles(file('hunde.csv'));
  await next(page);
  await next(page);
  await expect(page.locator('[data-import-out]')).toBeVisible();
  await page.getByRole('button', { name: t('clubImport.later'), exact: true }).click();
  await expect(page).toHaveURL(/\/$/);

  // The columns are remembered; the module still gets nothing on its own.
  await page.goto(path);
  await expect(page.locator('[data-list-wizard]')).toBeVisible();
  await vos.check('Weitermachen nach Später');
  await page.getByLabel(t('clubImport.file.label')).setInputFiles(file('hunde.csv'));
  await next(page);
  await next(page);
  await expect(page.locator('[data-import-out]')).toBeVisible();
  expect(core.requests).toEqual(['read', 'read']);
  await page.locator('[data-import-send]').click();
  const recheck = page.locator('[data-import-recheck-button]');
  await page.locator('[data-import-save]').click();
  await expect(recheck).toBeVisible();
  await vos.check('Unklar, ob gespeichert');
  await recheck.click();
  await expect(page.locator('[data-import-result]')).toBeVisible();
  expect(core.requests).toEqual(['read', 'read', 'check', 'save', 'check']);
  await vos.check('Alles ist schon da');
});

test('Erlaubnis auf der Seite des Moduls', async ({ page, vos }) => {
  await play(page, { allowed: true });
  await page.goto('/verwaltung/module/rettungshunde');
  const entry = page.locator('[data-import-consent-list="dogs"]');
  await expect(entry).toHaveAttribute('data-import-consent-state', 'given');
  await vos.check('Erlaubt');
  await entry.locator('[data-import-consent-action="withdraw"]').scrollIntoViewIfNeeded();
  await vos.look('Erlaubt, Knopf');
  await entry.locator('[data-import-consent-action="withdraw"]').click();
  const confirm = page.locator('[data-import-consent-withdraw]');
  await expect(confirm).toBeVisible();
  await vos.check('Zurücknehmen');
  await confirm.click();
  await expect(entry).toHaveAttribute('data-import-consent-state', 'missing');
  await expect(page.locator('[data-import-consent-done]')).toBeVisible();
});

test('Erlaubnis für ein von Hand installiertes Modul', async ({ page, vos }) => {
  await play(page, { origin: 'manual' });
  await page.goto('/verwaltung/module/rettungshunde');
  const entry = page.locator('[data-import-consent-list="dogs"]');
  await entry.locator('[data-import-consent-action="allow"]').click();
  const consent = page.locator('[data-import-consent-origin="manual"]');
  await expect(consent.locator('[data-import-consent-text]')).toBeVisible();
  await vos.check('Herkunft nicht prüfbar');
  await consent.locator('[data-import-consent-check]').check();
  await page.locator('[data-import-consent-allow]').click();
  await expect(entry).toHaveAttribute('data-import-consent-state', 'given');
  await expect(page.locator('[data-import-consent-done]')).toBeFocused();
  await vos.look('Nach dem Erlauben');
});
