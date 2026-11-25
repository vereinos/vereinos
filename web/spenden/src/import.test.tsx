import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { createI18n } from './i18n';
import { FakeServer, preview } from './test/fake-server';
import { button, click, eventually, flush, plain, question, renderApp, until } from './test/helpers';
import { FILE_CODES, ROW_CODES, WARNING_CODES } from './types';

const de = createI18n('de').t;
const CSV = 'Datum;Betrag;Zahlart;Mitgliedsnummer;Name\n01.03.2025;50;Überweisung;1001;\n01.04.2025;123,45;bar;;Hans Neu\n';
const B64 = btoa(unescape(encodeURIComponent(CSV)));

async function choose(app: { container: HTMLElement }, file: File) {
  const input = app.container.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, 'files', { configurable: true, value: [file] });
  await act(async () => {
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
}

async function previewOf(server: FakeServer, ok = true) {
  const app = await renderApp({ path: '/import' });
  await until(() => app.container.querySelector('input[type="file"]') !== null);
  await choose(app, new File([CSV], 'alt.csv', { type: 'text/csv' }));
  await click(await eventually(() => button(app.container, 'Vorschau anzeigen')));
  await until(() => server.callsTo('POST', '/api/imports/preview').length > 0 && (!ok || !app.text().includes('Vorschau anzeigen')));
  return app;
}

const take = (app: { container: HTMLElement }) => [...app.container.querySelectorAll('button')].find((b) => /übernehmen$/.test(b.textContent ?? ''))!;

describe('import', () => {
  it('sends no file over 1 MiB', async () => {
    const server = new FakeServer();
    const app = await renderApp({ path: '/import' });
    await until(() => app.container.querySelector('input[type="file"]') !== null);
    await choose(app, new File([new Uint8Array((1 << 20) + 1)], 'gross.csv'));
    await until(() => app.text().includes('Die Datei ist größer als 1 MiB.'));
    expect(app.text()).not.toContain('Vorschau anzeigen');
    expect(server.calls.filter((c) => c.method === 'POST')).toEqual([]);
  });

  it('shows the columns with the help, counts, rows and hints; asks both questions without an answer chosen', async () => {
    const server = new FakeServer();
    server.previews = [preview()];
    const app = await previewOf(server);
    expect(server.callsTo('POST', '/api/imports/preview')[0]!.body).toEqual({ file: B64 });
    expect(app.text()).toContain('Mitgliedsnummer');
    expect(app.container.querySelector('a[href="https://verein.example/hilfe/spenden#import-spalten"]')).not.toBeNull();
    expect(plain(app.text())).toContain('123,45 €');
    expect(app.text()).toContain('neuer Spender');
    expect(app.text()).toContain('Zeile 3: Neuer Spender ohne Anschrift – für eine Bestätigung später nachtragen.');
    const qc = question(app.container, de('import.question', { question: de('question.consideration') }));
    const qo = question(app.container, de('import.question', { question: de('question.member_obligation') }));
    expect([...qc.querySelectorAll('input:checked'), ...qo.querySelectorAll('input:checked')]).toHaveLength(0);
    expect(take(app).disabled).toBe(true);
    await click(qc.querySelectorAll('input')[1]);
    expect(take(app).disabled).toBe(true);
    await click(qo.querySelectorAll('input')[0]);
    expect(take(app).disabled).toBe(false);
    await click(take(app));
    await until(() => app.text().includes('Übernommen: 2 Zuwendungen, 1 neue Spender.'));
    expect(server.callsTo('POST', '/api/imports')[0]!.body).toEqual({ file: B64, digest: 'd1', answers: { consideration: false, member_obligation: true } });
    // The file is gone from the page: no question, no button, an empty input.
    expect(app.container.querySelector<HTMLInputElement>('input[type="file"]')!.value).toBe('');
    expect(take(app)).toBeUndefined();
    const kept = JSON.stringify([...app.client.getQueryCache().getAll().map((q) => q.state), ...app.client.getMutationCache().getAll().map((m) => m.state)]);
    expect(kept).not.toContain(B64);
  });

  it('asks the question on obligations only for member rows and nothing when every row answers', async () => {
    const server = new FakeServer();
    server.previews = [preview({ unanswered: { consideration: 1, member_obligation: 0 } })];
    const app = await previewOf(server);
    expect(app.text()).toContain(de('import.question', { question: de('question.consideration') }));
    expect(app.text()).not.toContain(de('question.member_obligation'));
    await click(question(app.container, de('import.question', { question: de('question.consideration') })).querySelectorAll('input')[0]);
    await click(take(app));
    await until(() => server.callsTo('POST', '/api/imports').length === 1);
    expect(server.callsTo('POST', '/api/imports')[0]!.body).toMatchObject({ answers: { consideration: true } });

    const none = new FakeServer();
    none.previews = [preview({ unanswered: { consideration: 0, member_obligation: 0 } })];
    const all = await previewOf(none);
    expect(all.text()).not.toContain(de('import.questionsTitle'));
    await click(take(all));
    await until(() => none.callsTo('POST', '/api/imports').length === 1);
    expect(none.callsTo('POST', '/api/imports')[0]!.body).toMatchObject({ answers: {} });
  });

  it('lists the errors with row, field and text, "… und n weitere", and does not take a file with errors', async () => {
    const server = new FakeServer();
    server.previews = [
      preview({
        errors: [
          { line: 2, field: 'amount', code: 'ambiguous_amount' },
          { line: 3, field: 'address', code: 'incomplete_address' },
        ],
        error_count: 102,
      }),
    ];
    const app = await previewOf(server);
    expect(app.text()).toContain('Zeile 2, Betrag: Betrag mehrdeutig (1.234): bitte 1234 oder 1,234 schreiben.');
    expect(app.text()).toContain('Zeile 3, Anschrift: Anschrift unvollständig');
    expect(app.text()).toContain('… und 100 weitere');
    expect(take(app).disabled).toBe(true);
  });

  it('a stale preview is made anew; already_imported, import_invalid and invalid_file say theirs', async () => {
    const server = new FakeServer();
    server.previews = [preview({ unanswered: { consideration: 0, member_obligation: 0 } }), preview({ digest: 'd2', unanswered: { consideration: 0, member_obligation: 0 } })];
    const app = await previewOf(server);
    server.failNext('POST', /^\/api\/imports$/, 409, 'preview_stale');
    await click(take(app));
    await until(() => server.callsTo('POST', '/api/imports/preview').length === 2);
    await until(() => app.text().includes(de('error.code.preview_stale')));
    await click(take(app));
    await until(() => server.callsTo('POST', '/api/imports').length === 2);
    expect(server.callsTo('POST', '/api/imports')[1]!.body).toMatchObject({ digest: 'd2' });

    const again = await previewOf(server);
    server.failNext('POST', /^\/api\/imports$/, 409, 'already_imported', { import_id: 'imp-7', created_at: '2026-11-20T09:00:00Z' });
    await click(take(again));
    await until(() => again.text().includes('Diese Datei ist schon übernommen (Import imp-7 am 20.11.2026'));

    const bad = await previewOf(server);
    server.failNext('POST', /^\/api\/imports$/, 422, 'import_invalid', { errors: [{ line: 4, field: 'date', code: 'in_future' }], error_count: 1 });
    await click(take(bad));
    await until(() => bad.text().includes('Zeile 4, Datum: Datum liegt in der Zukunft.'));
    expect(bad.text()).toContain(de('error.code.import_invalid'));

    const file = new FakeServer();
    file.failNext('POST', /preview/, 422, 'invalid_file', { code: 'unknown_column', line: 1 });
    const broken = await previewOf(file, false);
    await until(() => broken.text().includes('Die Datei lässt sich nicht übernehmen: Unbekannte Spalte oder Inhalt ohne Spaltenkopf. (Zeile 1)'));
  });

  it('offers a template and keeps only the latest file chosen', async () => {
    const server = new FakeServer();
    server.previews = [preview()];
    const app = await renderApp({ path: '/import' });
    await until(() => app.container.querySelector('input[type="file"]') !== null);
    const template = app.container.querySelector('a[href="/vorlage-spenden.csv"]');
    expect(template?.hasAttribute('download')).toBe(true);
    // The first file reads slowly; the second one is chosen meanwhile and wins.
    let release!: () => void;
    const slow = new File([CSV], 'alt.csv');
    const late = new Promise<void>((r) => (release = r));
    const buffer = slow.arrayBuffer.bind(slow);
    Object.defineProperty(slow, 'arrayBuffer', { value: async () => (await late, buffer()) });
    const first = choose(app, slow);
    await first;
    await choose(app, new File(['Datum;Betrag;Zahlart\n'], 'neu.csv'));
    release();
    await flush();
    await click(await eventually(() => button(app.container, 'Vorschau anzeigen')));
    await until(() => server.callsTo('POST', '/api/imports/preview').length === 1);
    expect(server.callsTo('POST', '/api/imports/preview')[0]!.body).toEqual({ file: btoa('Datum;Betrag;Zahlart\n') });
  });

  it('"Abbrechen" forgets the file and the preview', async () => {
    const server = new FakeServer();
    server.previews = [preview()];
    const app = await previewOf(server);
    await click(button(app.container, 'Abbrechen'));
    expect([...app.container.querySelectorAll('h2')].map((h) => h.textContent)).not.toContain(de('import.previewTitle'));
    expect(take(app)).toBeUndefined();
    expect(app.container.querySelector<HTMLInputElement>('input[type="file"]')!.value).toBe('');
  });

  it('has a text for every code of the file, of a row and of a hint in de and en', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng);
      for (const c of FILE_CODES) expect(i18n.exists(`import.file.${c}`), `${lng} ${c}`).toBe(true);
      for (const c of ROW_CODES) expect(i18n.exists(`import.row.${c}`), `${lng} ${c}`).toBe(true);
      for (const c of WARNING_CODES) expect(i18n.exists(`import.warning.${c}`), `${lng} ${c}`).toBe(true);
    }
  });
});
