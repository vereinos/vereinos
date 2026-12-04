import { afterEach, describe, expect, it, vi } from 'vitest';
import { button, click, plain, queryButton } from './test/helpers';
import { chooseFile, importServer, line, mapSample, markAndAssign, next, openImport, sample, settle, typeBalances } from './test/import-steps';

afterEach(() => {
  vi.useRealTimers();
});

describe('import wizard (F2b-ii)', () => {
  it('leads from the file to exactly one import with the mapping, the end balances and the digest of the last preview', async () => {
    const { fake } = importServer();
    const r = await openImport();
    expect(r.text()).toContain('Schritt 1 von 7');
    expect(r.text()).toContain('In Excel: Datei → Speichern unter → CSV (Trennzeichen-getrennt). Excel speichert nur das aktive Blatt.');
    await chooseFile(r.container, sample);
    await mapSample(r.container);
    await next(r.container); // to the preview
    expect(r.text()).toContain('Vorschau prüfen');
    expect(r.text()).toContain('Zeile 72 · Datum: Datum fehlt.');
    await markAndAssign(r.container, [72], 'skip');
    expect(r.text()).not.toContain('Zeile 72 · Datum');
    expect(plain(line(r.container, 27).textContent ?? '')).toContain('Textmuster 1');
    await next(r.container); // to the balances
    expect(r.text()).toContain('Endbestände vergleichen');
    await typeBalances(r.container, fake);
    await next(r.container); // to the commit
    expect(r.text()).toContain('Vorläufiger Hinweis');
    const submit = button(r.container, '53 Buchungen übernehmen');
    expect(submit).not.toHaveProperty('disabled', true);
    await click(submit);
    await settle(1);
    const posts = fake.callsTo('POST', '/api/years/2025/imports');
    expect(posts).toHaveLength(1);
    const body = posts[0]!.body;
    const last = fake.previews.at(-1);
    expect(body.digest).toBe(last.digest);
    expect(body.mapping.columns).toEqual({ date: 'Datum', text: 'Text', income: 'Einnahme', expense: 'Ausgabe', account: 'Konto', category: 'Kategorie', doc_no: 'Beleg-Nr.' });
    expect(body.mapping.header_line).toBe(2);
    expect(body.mapping.accounts).toEqual({ Bank: 'acc-bank', Kasse: 'acc-cash' });
    expect(body.mapping.categories.Umbuchung).toEqual({ transfer: {} });
    expect(body.mapping.patterns).toEqual([{ contains: 'Rücklastschrift', target: { category_id: 'cat-misc', area: 'VV' } }]);
    expect(body.mapping.lines).toEqual([{ lines: [72], target: { skip: true } }]);
    expect(Object.keys(body.end_balances).sort()).toEqual(['acc-bank', 'acc-cash']);
    expect(r.text()).toContain('Übernommen: 53 Buchungen, davon 3 Umbuchungen');
    expect(queryButton(r.container, 'Zum Kassenbuch 2025')).toBeDefined();
  });
});
