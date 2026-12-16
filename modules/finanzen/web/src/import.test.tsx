import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import readme from '../../../../modules/finanzen/README.md?raw';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n } from './i18n';
import { base64Of, isolate, PREVIEW_DELAY_MS } from './lib/import';
import { DRAFT_KEY_PATTERN, emptyDraft, type ImportDraft, saveDraft } from './lib/import-draft';
import { sha256Hex } from './lib/sha256';
import { IMPORT_ANSWER_CODES, IMPORT_FIELDS, IMPORT_FILE_CODES, IMPORT_ROW_CODES, RIGHT_BOOK, RIGHT_READ, RIGHT_SUB_CASH } from './types';
import { button, click, field, flush, plain, queryButton, renderApp, type, unmountAll } from './test/helpers';
import { ImportFake } from './test/import-fake';
import fehler from './test/kassenbuch-fehler.csv?raw';
import {
  addPattern,
  chooseFile,
  importServer,
  iso,
  line,
  mapSample,
  markAndAssign,
  next,
  openImport,
  pick,
  sample,
  SAMPLE_TARGETS,
  settle,
  typeBalances,
} from './test/import-steps';

afterEach(() => {
  vi.useRealTimers();
});

const bytes = (text: string) => new TextEncoder().encode(text);

/** The draft of the sample as the wizard leaves it after step 4, at step; more overrides parts. */
function sampleDraft(step: number, more: Partial<ImportDraft> = {}, text = sample): ImportDraft {
  const cat = (id: string, area: 'IDEELL' | 'VV' | 'ZB' | 'WGB') => ({ category_id: id, area });
  const areas: Record<string, 'IDEELL' | 'VV' | 'ZB' | 'WGB'> = { 'cat-fee': 'IDEELL', 'cat-misc': 'VV', 'cat-bar': 'WGB', 'cat-rent': 'ZB' };
  return {
    ...emptyDraft(),
    step,
    file_sha256: sha256Hex(bytes(text)),
    header_line: 2,
    amount_mode: 'split',
    columns: { date: 'Datum', text: 'Text', amount: '', income: 'Einnahme', expense: 'Ausgabe', account: 'Konto', category: 'Kategorie', doc_no: 'Beleg-Nr.' },
    accounts: [
      ['Bank', 'acc-bank'],
      ['Kasse', 'acc-cash'],
    ],
    categories: SAMPLE_TARGETS.map(([name, v]) => [name, v === 'transfer' ? { transfer: {} } : cat(v.slice(4), areas[v.slice(4)]!)]),
    patterns: [{ contains: 'Rücklastschrift', target: cat('cat-misc', 'VV') }],
    lines: [{ lines: [72], target: { skip: true } }],
    ...more,
  };
}

const previews = (fake: ImportFake) => fake.callsTo('POST', '/api/years/2025/imports/preview');
const draftOf = (year = 2025) => JSON.parse(window.sessionStorage.getItem(`finanzen.import.draft.${year}`) ?? 'null') as ImportDraft | null;

describe('import wizard (F2b-ii)', () => {
  it('leads from the file to exactly one import with the mapping, the end balances and the digest of the last preview', async () => {
    const { fake } = importServer();
    const r = await openImport();
    expect(r.text()).toContain('Schritt 1 von 7');
    expect(r.text()).toContain('In Excel: Datei → Speichern unter → CSV (Trennzeichen-getrennt). Excel speichert nur das aktive Blatt.');
    expect(queryButton(r.container, 'Später')).toBeDefined();
    expect(queryButton(r.container, 'Jetzt nicht')).toBeDefined();
    await chooseFile(r.container, sample);
    await mapSample(r.container);
    await next(r.container); // to the preview
    expect(r.text()).toContain('Vorschau prüfen');
    expect(r.text()).toContain('Zeile 72 · Datum: Datum fehlt.');
    // "Weiter" never jumps over errors.
    await next(r.container);
    expect(r.text()).toContain('Schritt 5 von 7');
    expect(r.container.querySelector('[data-import-need]')?.textContent).toContain('Es gibt noch Fehler');
    await markAndAssign(r.container, [72], 'skip');
    expect(r.text()).not.toContain('Zeile 72 · Datum');
    expect(plain(line(r.container, 27).textContent ?? '')).toContain('Textmuster 1');
    await next(r.container); // to the balances
    expect(r.text()).toContain('Endbestände vergleichen');
    await typeBalances(r.container, fake);
    await next(r.container); // to the commit
    expect(r.text()).toContain('Vorläufiger Hinweis');
    const submit = button(r.container, '53 Buchungen übernehmen');
    expect(submit).toHaveProperty('disabled', false);
    await click(submit);
    await settle(1);
    const posts = fake.callsTo('POST', '/api/years/2025/imports');
    expect(posts).toHaveLength(1);
    const body = posts[0]!.body;
    expect(body.digest).toBe(fake.previews.at(-1).digest);
    expect(body.file).toBe(base64Of(bytes(sample)));
    expect(body.mapping.columns).toEqual({ date: 'Datum', text: 'Text', income: 'Einnahme', expense: 'Ausgabe', account: 'Konto', category: 'Kategorie', doc_no: 'Beleg-Nr.' });
    expect(body.mapping.header_line).toBe(2);
    expect(body.mapping.accounts).toEqual({ Bank: 'acc-bank', Kasse: 'acc-cash' });
    expect(Object.keys(body.mapping.categories)).toHaveLength(12);
    expect(body.mapping.categories.Umbuchung).toEqual({ transfer: {} });
    expect(body.mapping.categories.Miete).toEqual({ category_id: 'cat-rent', area: 'ZB' });
    expect(body.mapping.patterns).toEqual([{ contains: 'Rücklastschrift', target: { category_id: 'cat-misc', area: 'VV' } }]);
    expect(body.mapping.lines).toEqual([{ lines: [72], target: { skip: true } }]);
    expect(Object.keys(body.end_balances).sort()).toEqual(['acc-bank', 'acc-cash']);
    expect(r.text()).toContain('Übernommen: 53 Buchungen, davon 3 Umbuchungen');
    expect(button(r.container, 'Zum Kassenbuch 2025').getAttribute('href')).toBe('/?year=2025');
    // A finished import leaves no draft.
    expect(draftOf()).toBeNull();
  });

  describe('rights (AK 2)', () => {
    it('with lesen and buchen: the link on an open year and the wizard', async () => {
      importServer();
      const r = await renderApp({ path: '/?year=2025' });
      await settle(1);
      expect(button(r.container, 'Altbestand aus Excel übernehmen').getAttribute('href')).toBe('/import?year=2025');
      await click(button(r.container, 'Altbestand aus Excel übernehmen'));
      await settle(1);
      expect(r.path()).toBe('/import?year=2025');
      expect(r.container.querySelector('input[type="file"]')).not.toBeNull();
    });

    it.each([
      ['nur lesen', [RIGHT_READ], '„Buchen“ für die ganze Kasse', false],
      ['Teilkasse', [RIGHT_SUB_CASH], '„Kassenbuch, Konten und Auswertungen ansehen“', true],
      ['lesen mit Teilkasse', [RIGHT_READ, RIGHT_SUB_CASH], '„Buchen“ für die ganze Kasse', true],
    ])('%s: no link, /import explains the rights', async (_, rights, missing, sub) => {
      const { server, fake } = importServer(rights);
      server.subCash = ['acc-cash'];
      const ledger = await renderApp({ path: '/?year=2025' });
      await settle(1);
      expect(ledger.text()).toContain('Kassenbuch');
      expect(queryButton(ledger.container, 'Altbestand aus Excel übernehmen')).toBeUndefined();
      unmountAll();
      const r = await openImport();
      const card = r.container.querySelector('[data-import-no-right]');
      expect(card?.textContent).toContain('„Kassenbuch, Konten und Auswertungen ansehen“ und „Buchen“');
      expect(card?.textContent).toContain(`Dir fehlt: ${missing}`);
      expect(card?.textContent?.includes('Eine Teilkasse reicht nicht')).toBe(sub);
      expect(r.container.querySelector('input[type="file"]')).toBeNull();
      expect(button(r.container, 'Wer darf importieren?').getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-import#rechte');
      expect(fake.calls).toEqual([]);
    });

    it('with buchen alone the module asks for the right to read first, as on every page', async () => {
      const { fake } = importServer([RIGHT_BOOK]);
      const r = await openImport();
      expect(r.text()).toContain('Kassenbuch, Konten und Auswertungen ansehen');
      expect(r.container.querySelector('input[type="file"]')).toBeNull();
      expect(fake.calls).toEqual([]);
    });

    it('without an open year: a hint instead of the file field, and no link', async () => {
      const { server } = importServer();
      server.years = server.years.map((y) => ({ ...y, state: 'CLOSED' }));
      const ledger = await renderApp({ path: '/?year=2025' });
      await settle(1);
      expect(queryButton(ledger.container, 'Altbestand aus Excel übernehmen')).toBeUndefined();
      unmountAll();
      const r = await openImport();
      expect(r.text()).toContain('Kein offenes Jahr');
      expect(r.container.querySelector('input[type="file"]')).toBeNull();
    });
  });

  it('lists every error of the error file by line, field and translated code (AK 4)', async () => {
    const { fake } = importServer();
    saveDraft(2025, {
      ...sampleDraft(5, {}, fehler),
      header_line: 1,
      categories: [
        ['Spenden', { category_id: 'cat-misc', area: 'VV' }],
        ['Miete', { category_id: 'cat-rent', area: 'ZB' }],
        ['Bürobedarf', { category_id: 'cat-misc', area: 'VV' }],
        ['Zinsen', { category_id: 'cat-misc', area: 'VV' }],
      ],
      patterns: [],
      lines: [],
    });
    const r = await openImport();
    await chooseFile(r.container, fehler, 'kassenbuch-fehler.csv');
    expect(r.text()).toContain('Schritt 5 von 7');
    const want = [
      'Zeile 3 · Datum: Datum fehlt.',
      'Zeile 4 · Datum: Das Datum liegt nicht im gewählten Jahr.',
      'Zeile 5 · Ausgabe: Betrag nicht lesbar. Stimmt das Dezimalzeichen?',
      'Zeile 6 · Betrag: Einnahme und Ausgabe zugleich ausgefüllt.',
      'Zeile 7 · Konto: Konto unbekannt.',
      'Zeile 8 · Text: Die Zelle sieht aus wie eine Excel-Formel.',
      'Zeile 9 · Ziel: Kein Ziel.',
      'Zeile 10 · Datum: Datum fehlt.',
    ];
    for (const w of want) expect(r.text()).toContain(w);
    expect(fake.previews.at(-1).errors.filter((e: { line: number }) => e.line > 0)).toHaveLength(8);
    // "Nur Zeilen mit Fehlern" is on with errors: the good lines 2 and 11 are hidden until it is off.
    expect(r.container.querySelector('[data-import-line="2"]')).toBeNull();
    await click(field(r.container, 'Nur Zeilen mit Fehlern zeigen'));
    expect(r.container.querySelector('[data-import-line="2"]')).not.toBeNull();
  });

  it('keeps "Übernehmen" locked while the preview is not ready or the file is imported already', async () => {
    const { fake } = importServer();
    saveDraft(2025, sampleDraft(7, { ends: [['acc-bank', '1,00']] }));
    const r = await openImport();
    await chooseFile(r.container, sample);
    expect(r.text()).toContain('Schritt 7 von 7');
    expect(button(r.container, '53 Buchungen übernehmen')).toHaveProperty('disabled', true);
    expect(r.text()).toContain('Übernehmen geht erst, wenn die Vorschau keinen Fehler mehr hat');
    unmountAll();

    const after = fake.previews.at(-1).accounts as { account_id: string; balance_after_cents: number }[];
    const ends = after.map((a) => [a.account_id, String(a.balance_after_cents / 100).replace('.', ',')] as [string, string]);
    fake.imports.push({ id: 'imp-1', year: 2025, file_sha256: ImportFake.shaOf(base64Of(bytes(sample))), row_count: 70, entry_count: 53, skipped_count: 15, created_at: '2026-11-20T09:30:00Z' });
    saveDraft(2025, sampleDraft(7, { ends }));
    const again = await openImport();
    await chooseFile(again.container, sample);
    expect(again.text()).toContain('Diese Datei wurde am 20.11.2026, 10:30 schon in dieses Jahr übernommen.');
    expect(button(again.container, '53 Buchungen übernehmen')).toHaveProperty('disabled', true);
    expect(fake.callsTo('POST', '/api/years/2025/imports')).toEqual([]);
  });

  it('solves line 27 with the pattern "Rücklastschrift" and sends the patterns in their order (AK 5)', async () => {
    const { fake } = importServer();
    saveDraft(2025, sampleDraft(5, { patterns: [] }));
    const r = await openImport();
    await chooseFile(r.container, sample);
    expect(r.text()).toContain('Zeile 27 · Ziel: Diese Kategorie gilt nur für Einnahmen oder nur für Ausgaben. Gib der Zeile ein anderes Ziel: markieren oder Textmuster.');
    expect(r.text()).toContain('Die Zeilennummer ist die Zeile in deinem Excel');
    await click(button(r.container, 'Zurück'));
    expect(r.text()).toContain('Kategorien und Textmuster');
    await addPattern(r.container, 1, 'Kontoführung', 'cat:cat-misc');
    await addPattern(r.container, 2, 'Rücklastschrift', 'cat:cat-misc');
    await click(button(r.container, 'Muster 2 nach oben'));
    await settle();
    expect(previews(fake).at(-1)!.body.mapping.patterns.map((p: { contains: string }) => p.contains)).toEqual(['Rücklastschrift', 'Kontoführung']);
    await next(r.container);
    expect(r.text()).not.toContain('Zeile 27 ·');
    expect(plain(line(r.container, 27).textContent ?? '')).toContain('Sonstiges (Vermögensverwaltung) · Textmuster 1');
    // Marked lines become lines of the mapping, before patterns.
    await markAndAssign(r.container, [26, 27], 'cat:cat-rent');
    const last = previews(fake).at(-1)!.body.mapping;
    expect(last.lines).toEqual([
      { lines: [72], target: { skip: true } },
      { lines: [26, 27], target: { category_id: 'cat-rent', area: 'ZB' } },
    ]);
    expect(plain(line(r.container, 27).textContent ?? '')).toContain('markierte Zeile');
  });

  it('runs one preview for five quick changes, one call at a time, and never shows an older answer (AK 6)', async () => {
    const { fake } = importServer();
    saveDraft(2025, sampleDraft(6));
    const r = await openImport();
    await chooseFile(r.container, sample);
    expect(r.text()).toContain('Schritt 6 von 7');
    const before = previews(fake).length;
    const input = field(r.container, 'Endbestand laut Excel für K1');
    for (const v of ['1', '12', '123', '1234', '12345']) await type(input, v);
    await settle();
    expect(previews(fake)).toHaveLength(before + 1);
    expect(previews(fake).at(-1)!.body.end_balances['acc-bank']).toBe(1234500);

    // A slow answer for 1,00 and then 2,00: the call for 2,00 waits for the first, the first is not shown.
    const release = fake.holdNext();
    await type(input, '1,00');
    await act(async () => {
      await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS);
    });
    await type(input, '2,00');
    await act(async () => {
      await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS * 3);
    });
    expect(previews(fake)).toHaveLength(before + 2);
    release();
    await settle();
    expect(previews(fake)).toHaveLength(before + 3);
    expect(previews(fake).at(-1)!.body.end_balances['acc-bank']).toBe(200);
    const shown = r.container.querySelector('[data-import-difference="K1"]')?.textContent ?? '';
    const after = fake.previews.at(-1).accounts.find((a: { code: string }) => a.code === 'K1');
    expect(plain(shown)).toContain(plain(new Intl.NumberFormat('de', { style: 'currency', currency: 'EUR' }).format(Math.abs(200 - after.balance_after_cents) / 100)));
  });

  describe('answers (AK 7)', () => {
    it('429 import_busy: says how long it waits, tries again after Retry-After, stops after the third', async () => {
      const { fake } = importServer();
      const r = await openImport();
      for (let i = 0; i < 3; i++) fake.failNext('POST', /\/preview$/, 429, { error: 'import_busy' }, { 'Retry-After': '5' });
      await chooseFile(r.container, sample);
      // The first answer arrives after the delay, the second after 5 s more.
      expect(r.container.querySelector('[data-import-busy]')?.textContent).toBe('Gerade läuft ein anderer Import. Neuer Versuch in 5 Sekunden.');
      const n = previews(fake).length;
      await act(async () => {
        await vi.advanceTimersByTimeAsync(5000);
      });
      await flush();
      expect(previews(fake).length).toBe(n + 1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(5000);
      });
      await flush();
      expect(r.text()).toContain('auch nach drei Versuchen noch');
      const calls = previews(fake).length;
      await act(async () => {
        await vi.advanceTimersByTimeAsync(20_000);
      });
      expect(previews(fake).length).toBe(calls);
      await click(button(r.container, 'Erneut versuchen'));
      await settle();
      expect(r.text()).not.toContain('auch nach drei Versuchen noch');
      expect(previews(fake).length).toBeGreaterThan(calls);
    });

    async function atCommit() {
      const { server, fake } = importServer();
      saveDraft(2025, sampleDraft(6));
      const r = await openImport();
      await chooseFile(r.container, sample);
      await typeBalances(r.container, fake);
      await next(r.container);
      expect(r.text()).toContain('Schritt 7 von 7');
      return { server, fake, r };
    }

    it('409 preview_stale: says so, books nothing and runs a new preview', async () => {
      const { fake, r } = await atCommit();
      const n = previews(fake).length;
      fake.failNext('POST', /\/imports$/, 409, { error: 'preview_stale' });
      await click(button(r.container, '53 Buchungen übernehmen'));
      await settle();
      expect(r.text()).toContain('Seit der Vorschau hat sich etwas geändert. Nichts gebucht');
      expect(previews(fake).length).toBe(n + 1);
      expect(fake.imports).toEqual([]);
    });

    it('422 end_balance_mismatch: back to step 6 with the difference and direction of each account, a new preview, "Weiter" locked', async () => {
      const { server, fake, r } = await atCommit();
      const n = previews(fake).length;
      // Someone booked meanwhile: the opening of K1 is 1,00 lower, the preview of the step before is old.
      server.accounts = server.accounts.map((a) => (a.code === 'K1' ? { ...a, opening_cents: a.opening_cents! - 100 } : a));
      // The import answers at once, the preview after it waits.
      fake.holdNext()();
      const release = fake.holdNext();
      await click(button(r.container, '53 Buchungen übernehmen'));
      await flush();
      expect(r.text()).toContain('Schritt 6 von 7');
      expect(r.text()).toContain('Nichts gebucht: Ein Endbestand stimmt nicht.');
      expect(plain(r.container.querySelector('[data-import-difference="K1"]')?.textContent ?? '')).toContain('Die Kasse käme auf 1,00 € weniger als dein Excel.');
      expect(r.container.querySelector('[data-import-difference="K1"]')?.textContent).toContain('Stimmt der Anfangsbestand oben mit dem in deinem Excel überein?');
      expect(r.container.querySelector('[data-import-difference="B1"]')?.textContent).toBe('Stimmt genau.');
      // A new preview runs; until it answers "Weiter" does not go on.
      await settle(1);
      expect(previews(fake).length).toBe(n + 1);
      await click(button(r.container, 'Weiter'));
      expect(r.text()).toContain('Schritt 6 von 7');
      release();
      await settle();
      // The new preview has the difference too: still no way on.
      await next(r.container);
      expect(r.text()).toContain('Schritt 6 von 7');
      expect(r.container.querySelector('[data-import-need]')?.textContent).toContain('stimmt der Endbestand nicht');
      expect(fake.callsTo('POST', '/api/years/2025/imports')).toHaveLength(1);
    });

    it('422 import_invalid: back to the list, a new preview, "Weiter" locked until it answers', async () => {
      const { fake, r } = await atCommit();
      fake.failNext('POST', /\/imports$/, 422, { error: 'import_invalid', errors: [{ line: 27, field: 'target', code: 'category_direction' }], error_count: 1 });
      fake.holdNext()();
      const release = fake.holdNext();
      const n = previews(fake).length;
      await click(button(r.container, '53 Buchungen übernehmen'));
      await flush();
      expect(r.text()).toContain('Schritt 5 von 7');
      expect(r.text()).toContain('Zeile 27 · Ziel: Diese Kategorie gilt nur');
      await settle(1);
      expect(previews(fake).length).toBe(n + 1);
      await click(button(r.container, 'Weiter'));
      expect(r.text()).toContain('Schritt 5 von 7');
      release();
      await settle();
      // The new answer counts: here without errors, so it goes on.
      expect(r.text()).not.toContain('Zeile 27 · Ziel');
      await next(r.container);
      expect(r.text()).toContain('Schritt 6 von 7');
    });

    it('409 already_imported from the import: a new preview, "Übernehmen" locked', async () => {
      const { fake, r } = await atCommit();
      fake.imports.push({ id: 'imp-1', year: 2025, file_sha256: ImportFake.shaOf(base64Of(bytes(sample))), row_count: 70, entry_count: 53, skipped_count: 15, created_at: '2026-11-20T09:30:00Z' });
      await click(button(r.container, '53 Buchungen übernehmen'));
      await settle();
      expect(r.container.querySelector('[data-import-commit-error]')?.textContent).toBe('Diese Datei wurde am 20.11.2026, 10:30 schon in dieses Jahr übernommen.');
      expect(button(r.container, '53 Buchungen übernehmen')).toHaveProperty('disabled', true);
      expect(fake.callsTo('POST', '/api/years/2025/imports')).toHaveLength(1);
    });

    it('429 import_busy from the import: nothing booked, no try by itself, "Erneut versuchen" after the wait', async () => {
      const { fake, r } = await atCommit();
      fake.failNext('POST', /\/imports$/, 429, { error: 'import_busy' }, { 'Retry-After': '5' });
      await click(button(r.container, '53 Buchungen übernehmen'));
      await flush();
      const alert = r.container.querySelector('[data-import-commit-error]');
      expect(alert?.getAttribute('role')).toBe('alert');
      expect(alert?.textContent).toContain('Nichts gebucht: Gerade läuft ein anderer Import. Warte 5 Sekunden und tippe dann auf „Erneut versuchen“.');
      expect(alert?.textContent).not.toContain('Neuer Versuch');
      const again = button(alert!, 'Erneut versuchen');
      expect(again).toHaveProperty('disabled', true);
      expect(button(r.container, '53 Buchungen übernehmen')).toHaveProperty('disabled', true);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(5000);
      });
      await flush();
      expect(fake.callsTo('POST', '/api/years/2025/imports')).toHaveLength(1);
      expect(again).toHaveProperty('disabled', false);
      await click(again);
      await settle(1);
      expect(fake.callsTo('POST', '/api/years/2025/imports')).toHaveLength(2);
      expect(r.text()).toContain('Übernommen: 53 Buchungen');
    });

    it('409 already_imported, 503 import_timeout and 413 show their texts', async () => {
      const { fake, r } = await atCommit();
      for (const [status, body, text] of [
        [409, { error: 'already_imported', import_id: 'x', created_at: '2026-11-20T09:30:00Z' }, 'Diese Datei wurde am 20.11.2026, 10:30 schon in dieses Jahr übernommen.'],
        [503, { error: 'import_timeout' }, 'Nichts gebucht: Es hat zu lange gedauert. Teile große Dateien auf oder versuch es, wenn niemand sonst bucht.'],
        [413, { error: 'too_large' }, 'Die Datei ist zu groß.'],
      ] as const) {
        fake.failNext('POST', /\/imports$/, status, body);
        await click(button(r.container, '53 Buchungen übernehmen'));
        await flush();
        expect(r.container.querySelector('[data-import-commit-error]')?.textContent).toBe(text);
      }
      expect(fake.imports).toEqual([]);
    });

    it('invalid_file column_missing names the field and offers the columns of the file', async () => {
      const { fake } = importServer();
      saveDraft(2025, sampleDraft(2));
      const r = await openImport();
      fake.failNext('POST', /\/preview$/, 422, { error: 'invalid_file', code: 'column_missing', field: 'income', columns: ['Datum', 'Text', 'Haben'] });
      await chooseFile(r.container, sample);
      expect(r.text()).toContain('Schritt 2 von 7');
      // The columns the header lacks became none: the field says so and offers the columns of the file.
      const income = field<HTMLSelectElement>(r.container, 'Einnahme');
      expect(income.value).toBe('');
      expect(r.text()).toContain('Die Spalte für „Einnahme“ gibt es in dieser Datei nicht. Wähle eine andere oder „keine“.');
      // The next preview brings the header of the file itself.
      expect([...income.options].map((o) => o.textContent)).toContain(iso('Einnahme'));
      expect(field<HTMLSelectElement>(r.container, 'Datum').value).toBe('Datum');
    });

    it('invalid_file with a line', async () => {
      const { fake } = importServer();
      const r = await openImport();
      fake.failNext('POST', /\/preview$/, 422, { error: 'invalid_file', code: 'bad_quotes', line: 4 });
      await chooseFile(r.container, sample);
      expect(r.container.querySelector('[data-import-error]')?.textContent).toBe(
        'Die Datei passt nicht: Anführungszeichen stimmen nicht. Speichere in Excel neu als CSV (Trennzeichen-getrennt). (Zeile 4)',
      );
      expect(r.container.querySelector('[data-import-error]')?.getAttribute('role')).toBe('alert');
      // A file that does not fit does not pass by itself: no "Erneut versuchen".
      expect(queryButton(r.container.querySelector('[data-import-error]')!, 'Erneut versuchen')).toBeUndefined();
    });
  });

  it('shows the cells of the file as text only, isolated (AK 8)', async () => {
    const { fake } = importServer();
    const img = '<img src=x onerror=alert(1)>';
    const link = '=HYPERLINK("https://example.org","klick")';
    const rlo = '\u202Eabc';
    // As Excel writes a cell with quotes: inside quotes, each one doubled.
    const quoted = `"${link.replaceAll('"', '""')}"`;
    const csv = `Datum;Text;Betrag;${img};Kategorie\n01.02.2025;Probe;1,00;${quoted};${rlo}\n02.02.2025;Probe;2,00;Kasse;Spenden\n`;
    const r = await openImport();
    await chooseFile(r.container, csv, 'probe.csv');
    await next(r.container);
    expect([...r.container.querySelectorAll('bdi')].map((b) => b.textContent)).toContain(img);
    await pick(r.container, 'Konto', img);
    expect(field<HTMLSelectElement>(r.container, 'Konto').value).toBe(img);
    await next(r.container);
    expect(r.text()).toContain(link);
    expect(field(r.container, `Konto für ${iso(link)}`)).toBeDefined();
    await pick(r.container, `Konto für ${iso(link)}`, 'acc-bank');
    await pick(r.container, `Konto für ${iso('Kasse')}`, 'acc-cash');
    await next(r.container);
    const bdis = [...r.container.querySelectorAll('bdi')].map((b) => b.textContent);
    expect(bdis).toContain(rlo);
    // In a label the override goes: it would turn the words around it.
    expect(field(r.container, `Ziel für ${iso('abc')}`)).toBeDefined();
    expect(r.container.querySelectorAll('img')).toHaveLength(0);
    expect([...r.container.querySelectorAll('a')].some((a) => a.href.includes('example.org'))).toBe(false);
    expect(previews(fake).length).toBeGreaterThan(0);
  });

  describe('state (AK 9)', () => {
    it('"Später" keeps the mapping in this tab only, a reload asks for the file again and goes on at the step', async () => {
      importServer();
      const r = await openImport();
      await chooseFile(r.container, sample);
      await next(r.container);
      await next(r.container);
      await pick(r.container, `Konto für ${iso('Bank')}`, 'acc-bank');
      await click(button(r.container, 'Später'));
      await settle(1);
      expect(r.path()).toBe('/?year=2025');
      expect(r.text()).toContain('Dein Import ist gemerkt, solange dieser Tab offen bleibt.');
      const stored = window.sessionStorage.getItem('finanzen.import.draft.2025') ?? '';
      expect(Object.keys(window.sessionStorage).filter((k) => k.startsWith('finanzen.import'))).toEqual(['finanzen.import.draft.2025']);
      expect(Object.keys(window.sessionStorage).every((k) => !k.startsWith('finanzen.import') || DRAFT_KEY_PATTERN.test(k))).toBe(true);
      expect(window.localStorage.length).toBe(0);
      // Neither the file, nor texts or amounts of its rows.
      for (const s of [base64Of(bytes(sample)).slice(0, 40), 'Hallenmiete', 'Sammellastschrift', '1.860,00', '240,00', '7.042,55']) expect(stored).not.toContain(s);
      expect(draftOf()).toMatchObject({ step: 3, header_line: 2, accounts: [['Bank', 'acc-bank']] });
      unmountAll();

      // "Reload": a new page in the same tab.
      const again = await openImport();
      expect(again.container.querySelector('[data-import-resume]')?.textContent).toBe(
        'Die Datei musst du noch einmal wählen – der Browser behält sie nicht. Deine Zuordnung ist noch da.',
      );
      await chooseFile(again.container, sample);
      expect(again.text()).toContain('Schritt 3 von 7');
      expect(field<HTMLSelectElement>(again.container, `Konto für ${iso('Bank')}`).value).toBe('acc-bank');
    });

    it('another file drops the marked lines with a hint, the rest stays', async () => {
      importServer();
      saveDraft(2025, sampleDraft(5, { file_sha256: sha256Hex(bytes('other')) }));
      const r = await openImport();
      await chooseFile(r.container, sample);
      expect(r.text()).toContain('Das ist eine andere Datei. Die Ziele für einzeln markierte Zeilen sind deshalb weg, alles andere bleibt.');
      expect(r.text()).toContain('Schritt 1 von 7');
      expect(draftOf()).toMatchObject({ lines: [], accounts: [['Bank', 'acc-bank'], ['Kasse', 'acc-cash']], file_sha256: sha256Hex(bytes(sample)) });
    });

    it('"Jetzt nicht" deletes the draft', async () => {
      importServer();
      saveDraft(2025, sampleDraft(3));
      const r = await openImport();
      await click(button(r.container, 'Jetzt nicht'));
      await settle(1);
      expect(r.path()).toBe('/?year=2025');
      expect(r.text()).toContain('Der Import ist verworfen. Es wurde nichts gebucht.');
      expect(draftOf()).toBeNull();
    });

    it('checks a file above 1 MiB in the browser and sends nothing', async () => {
      const { fake } = importServer();
      const r = await openImport();
      await chooseFile(r.container, 'x'.repeat((1 << 20) + 1), 'gross.csv');
      expect(r.text()).toContain('Die Datei ist größer als 1 MB.');
      expect(previews(fake)).toEqual([]);
    });
  });

  it('shows the notice R16 as "Vorläufiger Hinweis" with the year, without a promise (AK 10)', async () => {
    const { fake } = importServer();
    saveDraft(2025, sampleDraft(6));
    const r = await openImport();
    await chooseFile(r.container, sample);
    await typeBalances(r.container, fake);
    await next(r.container);
    const notice = r.container.querySelector('[data-import-notice="r16"]')?.textContent ?? '';
    expect(notice).toContain('Vorläufiger Hinweis');
    expect(notice).toContain('Für 2025 bleibt dein Excel-Kassenbuch die Grundaufzeichnung');
    expect(notice).toContain('Die Kassenprüfung 2025 prüft am Original.');
    // Title above the text, not beside it (360 px).
    expect(r.container.querySelector('[data-import-notice="r16"]')?.className).toContain('flex-col');
    // Before the button: what was taken over cannot be deleted, with the way to correct.
    const final = r.container.querySelector('[data-import-final]');
    expect(final?.textContent).toContain('Übernommene Buchungen kannst du nicht löschen oder ändern, nur einzeln stornieren. Den ganzen Import zurücknehmen geht nicht.');
    expect(button(final!, 'Wie korrigiere ich?').getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-import#korrigieren');
    for (const source of [JSON.stringify(de.import), JSON.stringify(en.import)]) {
      expect(source).not.toMatch(/rechtssicher|GoBD|garantiert|legally (safe|compliant)|guarantee/i);
    }
  });
});

describe('import wizard after review (F2b-ii, round 2)', () => {
  const emptyAccounts = 'Datum;Text;Betrag;Konto\n01.02.2025;Probe;1,00;\n02.02.2025;Probe 2;-2,00;\n';

  it('never books on a placeholder: a column account empty in every row asks for one account', async () => {
    const { fake } = importServer();
    const r = await openImport();
    await chooseFile(r.container, emptyAccounts, 'leer.csv');
    await next(r.container); // to the columns: "Konto" is suggested
    expect(field<HTMLSelectElement>(r.container, 'Konto').value).toBe('Konto');
    await next(r.container);
    expect(r.text()).toContain('Schritt 3 von 7');
    expect(r.container.querySelector('[data-import-accounts-empty]')?.textContent).toContain('ist in jeder Zeile leer');
    await next(r.container);
    expect(r.text()).toContain('Schritt 3 von 7');
    expect(r.container.querySelector('[data-import-need]')?.textContent).toContain('Die Kontospalte ist in jeder Zeile leer.');
    expect(fake.callsTo('POST', '/api/years/2025/imports')).toEqual([]);
  });

  it('never jumps past the accounts to the step of the draft without a real account', async () => {
    const { fake } = importServer();
    const columns = { ...emptyDraft().columns, date: 'Datum', text: 'Text', amount: 'Betrag', account: 'Konto' };
    saveDraft(2025, { ...emptyDraft(), step: 7, file_sha256: sha256Hex(bytes(emptyAccounts)), columns, ends: [['acc-bank', '-1,00']] });
    const r = await openImport();
    await chooseFile(r.container, emptyAccounts, 'leer.csv');
    expect(r.text()).toContain('Schritt 3 von 7');
    expect(r.container.querySelector('[data-import-need]')?.textContent).toContain('Die Kontospalte ist in jeder Zeile leer.');
    expect(fake.callsTo('POST', '/api/years/2025/imports')).toEqual([]);
  });

  it('keeps the step of the draft while no file is chosen: opened twice, "Später", then the same file', async () => {
    importServer();
    saveDraft(2025, sampleDraft(5));
    await openImport();
    unmountAll();
    const second = await openImport();
    await click(button(second.container, 'Später'));
    await settle(1);
    unmountAll();
    expect(draftOf()?.step).toBe(5);
    const r = await openImport();
    await chooseFile(r.container, sample);
    expect(r.text()).toContain('Schritt 5 von 7');
  });

  it('"Später" before a file leaves no hint that a mapping is there', async () => {
    importServer();
    const r = await openImport();
    await click(button(r.container, 'Später'));
    await settle(1);
    unmountAll();
    const again = await openImport();
    expect(again.container.querySelector('[data-import-resume]')).toBeNull();
  });

  it('still searches the header line after "Später" before a file', async () => {
    importServer();
    const r = await openImport();
    await click(button(r.container, 'Später'));
    await settle(1);
    unmountAll();
    const again = await openImport();
    await chooseFile(again.container, sample);
    expect(draftOf()?.header_line).toBe(2);
  });

  it('searches the header line again for the first file after another one', async () => {
    importServer();
    const r = await openImport();
    await chooseFile(r.container, sample);
    expect(draftOf()?.header_line).toBe(2);
    await chooseFile(r.container, 'Datum;Text;Betrag\n01.02.2025;Probe;1,00\n', 'andere.csv');
    expect(draftOf()?.header_line).toBe(1);
    await chooseFile(r.container, sample);
    expect(draftOf()?.header_line).toBe(2);
  });

  it('another file without a column of the draft: draft and field agree, "keine" stays, case takes the file', async () => {
    const { fake } = importServer();
    const csv = 'Datum;Text;Betrag;Kategorie\n01.02.2025;Probe;1,00;Spenden\n';
    const columns = { ...emptyDraft().columns, date: 'Datum', text: 'Text', amount: 'Betrag', category: 'kategorie', doc_no: 'Beleg-Nr.' };
    saveDraft(2025, { ...emptyDraft(), step: 2, file_sha256: sha256Hex(bytes('other')), columns });
    const r = await openImport();
    await chooseFile(r.container, csv, 'neu.csv');
    expect(r.text()).toContain('Prüf die Spalten und später die Endbestände.');
    await next(r.container);
    expect(field<HTMLSelectElement>(r.container, 'Belegnummer').value).toBe('');
    expect(r.text()).toContain('Die Spalte für „Belegnummer“ gibt es in dieser Datei nicht. Wähle eine andere oder „keine“.');
    expect(field<HTMLSelectElement>(r.container, 'Kategorie').value).toBe('Kategorie');
    expect(draftOf()?.columns).toMatchObject({ doc_no: '', category: 'Kategorie' });
    expect(previews(fake).at(-1)!.body.mapping.columns).toEqual({ date: 'Datum', text: 'Text', amount: 'Betrag', category: 'Kategorie' });
    expect(r.container.querySelector('[data-import-error]')).toBeNull();
  });

  it('without a header found in lines 1 to 5 takes the line that looks most like one, never cells of the data', async () => {
    importServer();
    const csv = `Datum;Vorgang;Betrag\n${[1, 2, 3, 4, 5, 6].map((d) => `0${d}.02.2025;Probe ${d};1,00`).join('\n')}\n`;
    const r = await openImport();
    await chooseFile(r.container, csv, 'vorgang.csv', 12);
    await next(r.container);
    const headerLine = field(r.container, 'Zeile mit den Spaltenköpfen');
    expect(headerLine.value).toBe('1');
    const found = r.container.querySelector('[data-import-columns]')?.textContent ?? '';
    expect(found).toContain('Vorgang');
    expect(found).not.toContain('Probe');
    expect(field<HTMLSelectElement>(r.container, 'Datum').value).toBe('Datum');
    // The field may be empty while typing.
    await type(headerLine, '');
    expect(headerLine.value).toBe('');
    expect(draftOf()?.header_line).toBe(1);
    await type(headerLine, '2');
    await settle(1);
    expect(draftOf()?.header_line).toBe(2);
  });

  it('drops the error of the probe at once: no old error while the suggested columns are checked', async () => {
    importServer();
    const r = await openImport();
    await chooseFile(r.container, sample, 'kassenbuch-2025.csv', 0);
    // The probe answers column_missing on purpose, the suggestions follow at once.
    for (let i = 0; i < 4; i++) {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(PREVIEW_DELAY_MS / 2);
      });
      await flush();
      expect(r.container.querySelector('[data-import-error]')).toBeNull();
    }
  });

  it('keeps the list of step 5 while the new preview runs: filter, focus on the heading, the result announced', async () => {
    importServer();
    saveDraft(2025, sampleDraft(5, { patterns: [] }));
    const r = await openImport();
    await chooseFile(r.container, sample);
    await click(field(r.container, 'Nur Zeilen mit Fehlern zeigen'));
    await click(line(r.container, 26).querySelector('input[type="checkbox"]'));
    await pick(r.container, 'Ziel für markierte Zeilen', 'cat:cat-rent');
    await click(button(r.container, 'Ziel für 1 Zeile festlegen'));
    expect(r.container.querySelector('[data-import-recount]')).not.toBeNull();
    expect(r.container.querySelector('[data-import-line="26"]')).not.toBeNull();
    expect(field<HTMLInputElement>(r.container, 'Nur Zeilen mit Fehlern zeigen').checked).toBe(false);
    expect(document.activeElement?.id).toBe('import-marked');
    expect(r.container.querySelector('[data-import-said]')?.textContent).toBe('Ziel für 1 Zeile festgelegt. Die Vorschau wird neu berechnet.');
    await settle();
    expect(r.container.querySelector('[data-import-recount]')).toBeNull();
    expect(button(r.container, 'Erst Zeilen markieren')).toHaveProperty('disabled', true);
  });

  it.each([
    [500, { error: 'internal' }],
    [503, { error: 'import_timeout' }],
  ])('offers "Erneut versuchen" after %s of the preview', async (status, body) => {
    const { fake } = importServer();
    saveDraft(2025, sampleDraft(5));
    const r = await openImport();
    fake.failNext('POST', /\/preview$/, status, body);
    await chooseFile(r.container, sample);
    const alert = r.container.querySelector('[data-import-error]');
    expect(alert?.getAttribute('role')).toBe('alert');
    const n = previews(fake).length;
    await click(button(alert!, 'Erneut versuchen'));
    await settle();
    expect(previews(fake).length).toBe(n + 1);
    expect(r.container.querySelector('[data-import-error]')).toBeNull();
    expect(r.container.querySelector('[data-import-line="27"]')).not.toBeNull();
  });

  it('takes an end balance with thousands points as Excel shows it, and only groups of three', async () => {
    const { fake } = importServer();
    saveDraft(2025, sampleDraft(6));
    const r = await openImport();
    await chooseFile(r.container, sample);
    const input = field(r.container, 'Endbestand laut Excel für K1');
    await type(input, '1.234,56');
    await settle();
    expect(previews(fake).at(-1)!.body.end_balances['acc-bank']).toBe(123456);
    await type(input, '1.23');
    await settle();
    expect(previews(fake).at(-1)!.body.end_balances['acc-bank']).not.toBe(123000);
  });

  it('asks no more previews after the page is left, even when a 429 answers late', async () => {
    const { fake } = importServer();
    const r = await openImport();
    fake.failNext('POST', /\/preview$/, 429, { error: 'import_busy' }, { 'Retry-After': '5' });
    const release = fake.holdNext();
    await chooseFile(r.container, sample, 'kassenbuch-2025.csv', 1);
    expect(previews(fake)).toHaveLength(1);
    unmountAll();
    release();
    await flush();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(20_000);
    });
    expect(previews(fake)).toHaveLength(1);
    expect(r.container.textContent).toBe('');
  });

  it('isolates a cell without its own bidi controls', () => {
    expect(isolate('a⁩‮b‪⁦c')).toBe(iso('abc'));
  });
});

describe('import texts', () => {
  /** The codes in backticks of the README section "Import Altbestand" after label, up to the next bold label. */
  function codes(label: string): string[] {
    const section = readme.slice(readme.indexOf('### Import Altbestand'), readme.indexOf('### Prüfprotokoll'));
    const at = section.indexOf(label);
    expect(at, label).toBeGreaterThan(0);
    const rest = section.slice(at + label.length);
    const end = rest.search(/\*\*[A-ZÄÖÜ]|Felder:/);
    return [...rest.slice(0, end < 0 ? undefined : end).matchAll(/`([a-z_]+)`/g)].map((m) => m[1]!).filter((c) => c !== 'error');
  }

  it('name every code of the README in de and en', () => {
    const rows = [...codes('**Codes der Zeilen**'), ...codes('**Codes der Konten**'), ...codes('**Datei als Ganzes**')].filter((c) => c !== 'file');
    const answers = codes('**Antwortcodes**');
    const fileCodes = [...readme.matchAll(/`(file_empty|[a-z_]+)`/g)].map((m) => m[1]!).filter((c) => (IMPORT_FILE_CODES as readonly string[]).includes(c));
    const fields = codes('Felder:');
    expect(rows.length).toBeGreaterThan(25);
    expect(answers).toHaveLength(10);
    expect(fields).toHaveLength(12);
    expect(new Set(rows)).toEqual(new Set(IMPORT_ROW_CODES));
    expect(new Set(answers)).toEqual(new Set(IMPORT_ANSWER_CODES));
    expect(new Set(fields)).toEqual(new Set(IMPORT_FIELDS));
    const fileSection = readme.slice(readme.indexOf('**Dateifehler**'), readme.indexOf('**Codes der Zeilen**'));
    expect(new Set([...fileSection.matchAll(/`([a-z_]+)`/g)].map((m) => m[1]!).filter((c) => !['invalid_file', 'code', 'line', 'field', 'columns'].includes(c)))).toEqual(
      new Set(IMPORT_FILE_CODES),
    );
    expect(fileCodes.length).toBeGreaterThan(0);
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      for (const c of rows) expect(i18n.exists(`import.code.${c}`), `${lng} ${c}`).toBe(true);
      for (const c of answers) expect(i18n.exists(`import.answer.${c}`) || i18n.exists(`import.answer.${c}_other`), `${lng} ${c}`).toBe(true);
      for (const c of IMPORT_FILE_CODES) expect(i18n.exists(`import.fileCode.${c}`), `${lng} ${c}`).toBe(true);
      for (const f of fields) expect(i18n.exists(`import.field.${f}`), `${lng} ${f}`).toBe(true);
    }
  });

  it('say "System", never "Kern", and stay short in the steps', () => {
    for (const source of [JSON.stringify(de.import), JSON.stringify(en.import)]) expect(source).not.toMatch(/\bKern\b|\bcore\b/i);
  });

  // The balance after counts every entry of the year booked already (store.importAccounts): the stated one needs those not in the Excel.
  it('ask to add what is booked already but not in the Excel, and name the next step of day_counted', () => {
    for (const [b, plus, minus] of [
      [de.import.balances, 'Einnahmen plus', 'Ausgaben minus'],
      [en.import.balances, 'plus income', 'minus expenses'],
    ] as const) {
      for (const s of [b.statedHint, b.check.booked]) expect(s).toContain(`${plus}, ${minus}`);
      expect(b.check.booked).toMatch(/doppelt|twice/);
    }
    expect(de.import.code.day_counted).toContain('von Hand');
    expect(en.import.code.day_counted).toContain('by hand');
    // A skipped line is in the Excel closing balance but not in the treasury: it comes out of the stated one.
    expect(de.import.code.day_counted).toContain('aus dem Endbestand heraus (Einnahme abziehen, Ausgabe dazurechnen)');
    expect(en.import.code.day_counted).toContain('out of the closing balance (subtract income, add expenses)');
  });

  it('sha256Hex is SHA-256', () => {
    expect(sha256Hex(bytes('abc'))).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
    expect(sha256Hex(bytes(''))).toBe('e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855');
    expect(sha256Hex(bytes('a'.repeat(1000)))).toBe('41edece42d63e8d9bf515a9ba6932e1c20cbc9f5a5d134645adb5db1b9737ea3');
  });
});
