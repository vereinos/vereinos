import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { IMPORT_PATH, isLastRow, noAnswers, parseChoice, parsePreview, type Answers, type ImportChoice } from '@/lib/club-import';
import { MEMBERS_PATH } from '@/lib/members';
import { deskBody } from '@/test/desk';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi, unmountAll } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

const API = '/api/v1/club-import';
const WIZARD = `${API}/wizard`;
const CARD = 'article[data-source="core.import"]';
const HEADER = ['Vorname', 'Nachname', 'Eintritt', 'Bemerkung'];
const SUGGESTED = { given_name: 'Vorname', family_name: 'Nachname', joined_on: 'Eintritt' };

/** The desk entry of the source core.import, as the core builds it (clubimport/desk.go). */
function importEntry(c: ImportChoice) {
  return {
    source: 'core.import',
    id: 'import',
    title: { key: 'import.title' },
    text: { key: 'import.text' },
    url: IMPORT_PATH,
    step: { done: c.step, total: 3 },
  };
}

interface Sent {
  sep: string | null;
  sheet: string | null;
  mapping: unknown;
  digest: string | null;
  file: string;
}

async function sent(init?: RequestInit): Promise<Sent> {
  const form = init?.body as FormData;
  const mapping = form.get('mapping');
  const file = form.get('file') as File;
  return {
    sep: form.get('sep') as string | null,
    sheet: form.get('sheet') as string | null,
    mapping: typeof mapping === 'string' ? JSON.parse(mapping) : null,
    digest: form.get('digest') as string | null,
    file: file.name,
  };
}

/**
 * An in-memory import API with the desk that reads its state. errors are
 * the row errors the preview reports; the import answers 403
 * reauth_required until the session is confirmed.
 */
function importApi(stored: ImportChoice | null = null, errors: unknown[] = []) {
  let confirmed = false;
  const state = { stored, puts: [] as unknown[], deletes: 0, previews: [] as Sent[], imports: [] as Sent[] };
  const routes: Record<string, (init?: RequestInit) => Response | Promise<Response>> = {
    [`GET ${WIZARD}`]: () => jsonResponse(state.stored),
    [`PUT ${WIZARD}`]: (init?: RequestInit) => {
      const body = JSON.parse(String(init?.body)) as ImportChoice;
      state.puts.push(body);
      state.stored = body;
      return jsonResponse(body);
    },
    [`DELETE ${WIZARD}`]: () => {
      state.deletes++;
      state.stored = null;
      return new Response(null, { status: 204 });
    },
    [`POST ${API}/members/preview`]: async (init?: RequestInit) => {
      const s = await sent(init);
      state.previews.push(s);
      const mapping = (s.mapping as Record<string, string> | null) ?? SUGGESTED;
      if (Object.values(mapping).some((h) => !HEADER.includes(h))) {
        return jsonResponse({ error: 'invalid', fields: { given_name: 'unknown' } }, 400);
      }
      return jsonResponse({
        format: 'csv',
        sheets: [],
        sheet: 0,
        sep: ';',
        header: HEADER,
        mapping,
        missing: [],
        rows: 4,
        new: 4 - errors.length - 1,
        existing: 1,
        invalid: errors.length,
        errors,
        errors_truncated: false,
        sample: [
          ['Erika', 'Muster', '01.02.2020', ''],
          ['Max', 'Muster', '2021-03-04', 'Kassenwart'],
        ],
        digest: `d-${JSON.stringify(mapping).length}`,
      });
    },
    [`POST ${API}/members`]: async (init?: RequestInit) => {
      if (!confirmed) return jsonResponse({ error: 'reauth_required' }, 403);
      state.imports.push(await sent(init));
      state.stored = null;
      return jsonResponse({ created: 2, skipped: 1 });
    },
    'GET /api/v1/desk': () =>
      jsonResponse(
        deskBody({
          active: ['wizards'],
          sections: { today: [], new: [], tiles: [], wizards: state.stored ? [importEntry(state.stored)] : [] },
        }),
      ),
    'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
    'POST /api/v1/auth/reauth/finish': () => {
      confirmed = true;
      return jsonResponse({});
    },
  };
  return { state, routes };
}

function stub(api: ReturnType<typeof importApi>, rights = rightsOnly('core.members.read', 'core.members.write')) {
  return stubApi({ rights, routes: api.routes });
}

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b as HTMLElement;
}

const hasButton = (container: ParentNode, text: string) =>
  [...container.querySelectorAll('button, a')].some((e) => e.textContent?.trim() === text);
const heading = (c: HTMLElement) => c.querySelector('h1')?.textContent;
const progress = (c: HTMLElement) => c.querySelector('[aria-live="polite"]')?.textContent;
const message = (c: HTMLElement) => c.querySelector('[data-import-message]')?.textContent;
const openDialog = () => document.querySelector('dialog[open]') as HTMLDialogElement;
const csv = (name = 'mitglieder.csv') => new File(['Vorname;Nachname;Eintritt\nErika;Muster;01.02.2020\n'], name, { type: 'text/csv' });

async function chooseFile(root: Element, file: File) {
  const input = root.querySelector<HTMLInputElement>('main input[type="file"]')!;
  await act(async () => {
    Object.defineProperty(input, 'files', { value: [file], configurable: true });
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function select(root: Element, field: string, value: string) {
  const el = root.querySelector<HTMLSelectElement>(`select[name="vos-import-map-${field}"]`)!;
  await act(async () => {
    el.value = value;
    el.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

/** Opens the wizard and goes to the mapping with a file. */
async function toMapping(api: ReturnType<typeof importApi>) {
  stub(api);
  const app = await renderApp({ path: IMPORT_PATH });
  await flush();
  await chooseFile(app.container, csv());
  await click(button(app.container, 'Weiter'));
  await flush();
  return app;
}

/** The error table: line, field, and the problem with the content of the row. */
function errorRows(root: ParentNode): (string | null | undefined)[][] {
  return [...root.querySelectorAll('[data-import-errors] tbody tr')].map((tr) => {
    const [field, ...problem] = [...tr.querySelectorAll('span')].map((s) => s.textContent);
    return [tr.querySelector('td')?.textContent, field, problem.join('')];
  });
}

describe('import wizard', () => {
  it('walks from the file through the suggested mapping to a preview without errors', async () => {
    const api = importApi();
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    expect(heading(app.container)).toBe('Datei wählen');
    expect(progress(app.container)).toBe('Schritt 1 von 3');
    expect(app.text()).toContain('Höchstens 2 MiB, 5000 Zeilen und 50 Spalten.');
    expect(app.text()).toContain('Hast du jemanden auf Antrag gelöscht, nimm ihn vorher aus der Datei.');
    expect(app.container.querySelector('[data-import-file]')?.getAttribute('role')).toBe('status');
    expect(app.container.querySelector('[data-import-file]')?.textContent).toBe('');
    expect(app.text()).toContain('speichert sie nicht');
    expect(app.container.querySelector<HTMLInputElement>('input[type="file"]')?.accept).toBe(
      '.csv,.xlsx,.ods,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.oasis.opendocument.spreadsheet',
    );
    expect(app.container.querySelector<HTMLInputElement>('input[name="vos-import-sep"]:checked')?.value).toBe('auto');
    for (const label of ['Weiter', 'Später', 'Jetzt nicht']) expect(button(app.container, label)).toBeTruthy();

    await chooseFile(app.container, csv());
    expect(app.container.querySelector('[data-import-file]')?.textContent).toBe('Gewählt: mitglieder.csv');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews).toEqual([{ sep: null, sheet: null, mapping: null, digest: null, file: 'mitglieder.csv' }]);
    expect(app.container.querySelector('[data-import-sheet]')).toBeNull();
    expect(heading(app.container)).toBe('Spalten zuordnen');
    expect(document.activeElement?.tagName).toBe('H1');
    const value = (f: string) => app.container.querySelector<HTMLSelectElement>(`select[name="vos-import-map-${f}"]`)?.value;
    expect([value('given_name'), value('family_name'), value('joined_on'), value('left_on'), value('status')]).toEqual([
      'Vorname',
      'Nachname',
      'Eintritt',
      '',
      '',
    ]);
    expect(app.container.querySelector('label[for="vos-import-map-given_name"]')?.textContent).toBe('Vorname (Pflichtfeld)');
    expect(app.container.querySelector('label[for="vos-import-map-left_on"]')?.textContent).toBe('Austrittsdatum');
    const sample = app.container.querySelector('[data-import-sample]')!;
    expect([...sample.querySelectorAll('th')].map((th) => th.textContent)).toEqual(HEADER);
    expect(sample.querySelectorAll('tbody tr')).toHaveLength(2);

    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews[1]?.mapping).toEqual(SUGGESTED);
    expect(heading(app.container)).toBe('Vorschau prüfen');
    expect(app.container.querySelector('[data-import-summary]')?.textContent).toBe(
      '4 Zeilen: 3 neu, 1 bereits vorhanden, 0 mit Fehlern',
    );
    expect(app.container.querySelector('[data-import-errors]')).toBeNull();
    expect(button(app.container, 'Importieren')).toBeTruthy();

    await click(button(app.container, 'Zurück'));
    expect(heading(app.container)).toBe('Spalten zuordnen');
  });

  it('takes an XLSX file without a separator', async () => {
    const api = importApi({ step: 1, sep: ',', sheet: 0, mapping: SUGGESTED });
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    expect(app.container.querySelectorAll('input[name="vos-import-sep"]')).toHaveLength(4);
    const xlsx = new File(['PK\x03\x04'], 'mitglieder.xlsx', { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });
    await chooseFile(app.container, xlsx);
    expect(app.container.querySelector('[data-import-file]')?.textContent).toBe('Gewählt: mitglieder.xlsx');
    expect(app.container.querySelector('main input[type="file"]')?.getAttribute('aria-invalid')).toBeNull();
    expect(app.container.querySelectorAll('input[name="vos-import-sep"]')).toHaveLength(0);
    expect([...app.container.querySelectorAll('legend')].map((l) => l.textContent)).not.toContain('Trennzeichen');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).toBe('Spalten zuordnen');
    expect(api.state.previews).toEqual([{ sep: null, sheet: '0', mapping: SUGGESTED, digest: null, file: 'mitglieder.xlsx' }]);
    // One sheet: nothing to choose.
    expect(app.container.querySelector('[data-import-sheet]')).toBeNull();

    await click(button(app.container, 'Zurück'));
    await chooseFile(app.container, csv());
    expect(app.container.querySelectorAll('input[name="vos-import-sep"]')).toHaveLength(4);
  });

  it('needs a CSV, XLSX or ODS file', async () => {
    const api = importApi();
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    await click(button(app.container, 'Weiter'));
    expect(app.text()).toContain('Wähle eine CSV-, XLSX- oder ODS-Datei.');
    await chooseFile(app.container, new File(['x'], 'mitglieder.xls'));
    expect(app.text()).toContain('Nur CSV-, XLSX- und ODS-Dateien (.csv, .xlsx, .ods) lassen sich importieren.');
    const input = app.container.querySelector('input[type="file"]')!;
    expect(input.getAttribute('aria-invalid')).toBe('true');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews).toHaveLength(0);
    expect(heading(app.container)).toBe('Datei wählen');
  });

  it('needs a column for every required field, each column once', async () => {
    const app = await toMapping(importApi());
    await select(app.container, 'family_name', '');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).toBe('Spalten zuordnen');
    expect(message(app.container)).toBe('Wähle eine Spalte für Vorname und Nachname.');
    expect(app.container.querySelector('select[name="vos-import-map-family_name"]')?.getAttribute('aria-invalid')).toBe('true');
    await select(app.container, 'family_name', 'Vorname');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(message(app.container)).toBe('Jede Spalte passt nur zu einem Feld.');
    await select(app.container, 'family_name', 'Nachname');
    await select(app.container, 'left_on', 'Bemerkung');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).toBe('Vorschau prüfen');
  });

  it('lists the errors with row, field and a readable text and offers no import', async () => {
    const errors = [
      { line: 3, field: 'joined_on', code: 'invalid_date', cells: ['Max', 'Muster', '31.02.2024', ''] },
      { line: 5, field: '', code: 'duplicate_in_file', cells: ['Erika', 'Muster', '01.02.2020', ''] },
      { line: 6, field: 'left_on', code: 'something_new', cells: ['Otto'] },
    ];
    const api = importApi(null, errors);
    const app = await toMapping(api);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(app.container.querySelector('[data-import-summary]')?.textContent).toBe(
      '4 Zeilen: 0 neu, 1 bereits vorhanden, 3 mit Fehlern',
    );
    const rows = errorRows(app.container);
    expect(rows).toEqual([
      ['3', 'Eintritt', 'Kein gültiges Datum (2024-03-01 oder 01.03.2024)Max · Muster · 31.02.2024'],
      ['5', 'ganze Zeile', 'Diese Person oder VereinOS-Kennung steht mehrmals in der DateiErika · Muster · 01.02.2020'],
      ['6', 'Austritt', 'Unbekannter FehlerOtto'],
    ]);
    expect(app.text()).toContain('Trennzeichen und Zuordnung bleiben dabei erhalten.');
    expect(hasButton(app.container, 'Importieren')).toBe(false);
    await click(button(app.container, 'Andere Datei wählen'));
    expect(heading(app.container)).toBe('Datei wählen');
    expect(app.container.querySelector('[data-import-file]')?.textContent).toBe('');
  });

  it('confirms before the import, stays when cancelled and shows the result', async () => {
    stubWebAuthn();
    const api = importApi();
    const app = await toMapping(api);
    await click(button(app.container, 'Weiter'));
    await flush();

    await click(button(app.container, 'Importieren'));
    await flush();
    expect(openDialog()).toBeTruthy();
    await click(button(openDialog(), 'Abbrechen'));
    await flush();
    expect(api.state.imports).toHaveLength(0);
    expect(heading(app.container)).toBe('Vorschau prüfen');
    expect(message(app.container)).toBe('');

    await click(button(app.container, 'Importieren'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(api.state.imports).toEqual([{ sep: null, sheet: null, mapping: SUGGESTED, digest: `d-${JSON.stringify(SUGGESTED).length}`, file: 'mitglieder.csv' }]);
    expect(heading(app.container)).toBe('Import abgeschlossen');
    expect(app.container.querySelector('[data-import-result] [role="status"]')?.textContent).toBe(
      '2 Mitglieder angelegt. 1 bereits vorhandenes oder unverändertes übersprungen.',
    );
    expect(button(app.container, 'Zur Mitgliederliste').getAttribute('href')).toBe(MEMBERS_PATH);
  });

  it('shows what the core says about a file it refuses', async () => {
    const api = importApi();
    api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: 'invalid_csv', fields: { line: '7' } }, 422);
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    await chooseFile(app.container, csv());
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).toBe('Datei wählen');
    expect(message(app.container)).toBe(
      'Die Datei lässt sich ab Zeile 7 nicht als CSV lesen. Prüfe Anführungszeichen und Trennzeichen.',
    );
    api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: 'too_many_rows' }, 422);
    stub(api);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(message(app.container)).toBe('Die Datei hat mehr als 5000 Zeilen. Teile sie auf mehrere Dateien auf.');
    api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: 'invalid_xlsx' }, 422);
    stub(api);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(message(app.container)).toContain('Die Datei lässt sich nicht als XLSX lesen.');
    for (const [code, text] of [
      ['invalid_ods', 'Die Datei lässt sich nicht als ODS lesen.'],
      ['ods_too_large', 'Die ODS-Datei enthält mehr Daten, als der Import liest.'],
    ]) {
      api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: code }, 422);
      stub(api);
      await click(button(app.container, 'Weiter'));
      await flush();
      expect(message(app.container)).toContain(text);
    }
  });

  it('names the ways around a sheet the core refuses', async () => {
    const api = importApi();
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    const hint =
      'Hat die Datei mehrere Tabellenblätter, liegt der Fehler vielleicht nur im gelesenen Blatt. Dann schiebe das gewünschte Blatt im Tabellenprogramm nach vorn oder importiere es mit „vos import members --file … --sheet N“.';
    await chooseFile(app.container, new File(['PK\x03\x04'], 'mitglieder.ods', { type: 'application/vnd.oasis.opendocument.spreadsheet' }));
    for (const [code, text] of [
      ['invalid_ods', 'Die Datei lässt sich nicht als ODS lesen.'],
      ['too_many_rows', 'Die Datei hat mehr als 5000 Zeilen.'],
      ['empty_file', ''],
    ]) {
      api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: code }, 422);
      stub(api);
      await click(button(app.container, 'Weiter'));
      await flush();
      expect(heading(app.container)).toBe('Datei wählen');
      expect(message(app.container)).toContain(text);
      expect(message(app.container)?.endsWith(` ${hint}`)).toBe(true);
    }
    // Not about the sheet read: no hint.
    api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: 'too_large' }, 413);
    stub(api);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(message(app.container)).not.toContain(hint);
    // A CSV file has no sheets.
    await chooseFile(app.container, csv());
    api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: 'too_many_rows' }, 422);
    stub(api);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(message(app.container)).not.toContain(hint);
  });

  it('"Later" stores separator and mapping without the file; "Continue" asks for the file again and keeps the mapping', async () => {
    const api = importApi();
    const app = await toMapping(api);
    await select(app.container, 'left_on', 'Bemerkung');
    await click(button(app.container, 'Später'));
    await flush();
    const stored = { step: 1, sep: '', sheet: 0, mapping: { ...SUGGESTED, left_on: 'Bemerkung' } };
    expect(api.state.puts).toEqual([stored]);
    expect(JSON.stringify(api.state.puts)).not.toContain('mitglieder.csv');

    const card = app.container.querySelector(CARD);
    expect(card?.textContent).toContain('Import fortsetzen');
    expect(card?.textContent).toContain('1 von 3 Schritten erledigt');
    const resume = button(card!, 'Weiter');
    expect(resume.getAttribute('href')).toBe(IMPORT_PATH);
    await click(resume);
    await flush();
    expect(heading(app.container)).toBe('Datei wählen');
    expect(app.text()).toContain('Wähle die Datei noch einmal. Trennzeichen, Tabellenblatt und Zuordnung sind gespeichert, die Datei nicht.');
    await chooseFile(app.container, csv());
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews.at(-1)?.mapping).toEqual(stored.mapping);
    expect(app.container.querySelector<HTMLSelectElement>('select[name="vos-import-map-left_on"]')?.value).toBe('Bemerkung');
  });

  it('falls back to the suggestion when the stored mapping does not fit the new file', async () => {
    const api = importApi({ step: 2, sep: ';', sheet: 0, mapping: { given_name: 'First name' } });
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    expect(app.container.querySelector<HTMLInputElement>('input[name="vos-import-sep"]:checked')?.value).toBe('semicolon');
    await chooseFile(app.container, csv());
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews.map((p) => p.mapping)).toEqual([{ given_name: 'First name' }, null]);
    expect(api.state.previews[0]?.sep).toBe(';');
    expect(heading(app.container)).toBe('Spalten zuordnen');
    expect(app.container.querySelector<HTMLSelectElement>('select[name="vos-import-map-given_name"]')?.value).toBe('Vorname');
  });

  it('"Not now" on the desk deletes the state, hides the card and says where the import is', async () => {
    const api = importApi({ step: 1, sep: '', sheet: 0, mapping: SUGGESTED });
    const mock = stub(api);
    const app = await renderApp();
    await flush();
    const card = app.container.querySelector(CARD)!;
    await click(button(card, 'Jetzt nicht'));
    await flush();
    expect(calls(mock)).toContain(`DELETE ${WIZARD}`);
    expect(app.container.querySelector(CARD)).toBeNull();
    const note = app.container.querySelector('p[role="status"]');
    expect(note?.textContent).toBe('Die Erinnerung ist ausgeblendet. Den Import findest du jederzeit unter „Verwaltung → Import“.');
  });

  it('"Not now" in the wizard deletes the state and goes to the administration with the import tile', async () => {
    const api = importApi({ step: 0, sep: '', sheet: 0, mapping: {} });
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    await click(button(app.container, 'Jetzt nicht'));
    await flush();
    expect(api.state.deletes).toBe(1);
    expect(heading(app.container)).toBe('Verwaltung');
    const tile = [...app.container.querySelectorAll<HTMLAnchorElement>('main a')].find((a) => a.getAttribute('href') === IMPORT_PATH);
    expect(tile?.textContent).toContain('Import');
  });

  it('shows the page only with core.members.write', async () => {
    const mock = stubApi({ rights: rightsOnly('core.members.read') });
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    expectForbidden(app.container);
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });

  it('reads only known states', () => {
    const c: ImportChoice = { step: 1, sep: '\t', sheet: 0, mapping: { given_name: 'Vorname' } };
    expect(parseChoice(c)).toEqual(c);
    expect(parseChoice({ ...c, mapping: { id: 'id' } })).toEqual({ ...c, mapping: { id: 'id' } });
    expect(parseChoice({ ...c, sheet: 63 })).toEqual({ ...c, sheet: 63 });
    // Saved before there was a sheet: the first.
    expect(parseChoice({ step: 1, sep: '\t', mapping: { given_name: 'Vorname' } })).toEqual(c);
    for (const bad of [
      null,
      [],
      { ...c, step: 4 },
      { ...c, sep: '|' },
      { ...c, sheet: 64 },
      { ...c, sheet: -1 },
      { ...c, sheet: 1.5 },
      { ...c, sheet: 'Aktive' },
      { ...c, mapping: null },
      { ...c, mapping: { birth_date: 'Geburtsdatum' } },
      { ...c, mapping: { given_name: '' } },
      { ...c, mapping: { given_name: 'x'.repeat(101) } },
    ]) {
      expect(parseChoice(bad)).toBeNull();
    }
  });
});

const SHEETS = ['Aktive', '', 'Ausgetreten'];
const SHEET_HEADERS = [HEADER, ['A'], ['Name', 'Vorname', 'Seit']];

/** The import API for an ODS file with three sheets; the header and the suggestion follow the sheet. */
function sheetApi(stored: ImportChoice | null = null) {
  const api = importApi(stored, []);
  const plain = api.routes[`POST ${API}/members/preview`]!;
  api.routes[`POST ${API}/members/preview`] = async (init?: RequestInit) => {
    const sheet = Number((init?.body as FormData).get('sheet') ?? 0);
    if (sheet >= SHEETS.length) {
      const s = await sent(init);
      api.state.previews.push(s);
      return jsonResponse({ error: 'invalid_sheet', fields: { sheet: 'unknown' } }, 422);
    }
    if (sheet !== 2) {
      const body = (await (await plain(init)).json()) as Record<string, unknown>;
      return jsonResponse({ ...body, format: 'ods', sheets: SHEETS, sheet, sep: '' });
    }
    const s = await sent(init);
    api.state.previews.push(s);
    const mapping = (s.mapping as Record<string, string> | null) ?? { given_name: 'Vorname', family_name: 'Name', joined_on: 'Seit' };
    return jsonResponse({
      format: 'ods',
      sheets: SHEETS,
      sheet,
      sep: '',
      header: SHEET_HEADERS[2],
      mapping,
      missing: [],
      rows: 1,
      new: 1,
      existing: 0,
      invalid: 0,
      errors: [],
      sample: [['Muster', 'Erika', '2020-02-01']],
      digest: 'd-sheet-2',
    });
  };
  return api;
}

const ods = () => new File(['PK\x03\x04'], 'mitglieder.ods', { type: 'application/vnd.oasis.opendocument.spreadsheet' });
const sheetSelect = (c: HTMLElement) => c.querySelector<HTMLSelectElement>('select[data-import-sheet]');

async function chooseSheet(root: HTMLElement, index: number) {
  const el = sheetSelect(root)!;
  await act(async () => {
    el.value = String(index);
    el.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
}

describe('sheets in the import wizard', () => {
  it('takes an ODS file without a separator and offers its sheets above the mapping', async () => {
    const api = sheetApi();
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    expect(app.text()).toContain('ODS und XLSX: Hat die Datei mehrere Tabellenblätter, wählst du das Blatt im nächsten Schritt.');
    await chooseFile(app.container, ods());
    expect(app.container.querySelectorAll('input[name="vos-import-sep"]')).toHaveLength(0);
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).toBe('Spalten zuordnen');
    expect(api.state.previews).toEqual([{ sep: null, sheet: '0', mapping: null, digest: null, file: 'mitglieder.ods' }]);
    const sel = sheetSelect(app.container)!;
    expect(sel.labels?.[0]?.textContent).toBe('Tabellenblatt');
    expect([...sel.options].map((o) => o.textContent)).toEqual(['Aktive', 'Blatt 2', 'Ausgetreten']);
    expect(sel.value).toBe('0');
    expect(document.getElementById(sel.getAttribute('aria-describedby')!)?.textContent).toContain('schlägt VereinOS die Zuordnung');
    // The choice comes first in the step.
    const fields = app.container.querySelector('select[name="vos-import-map-given_name"]')!;
    expect(sel.compareDocumentPosition(fields) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('reads another sheet with a new suggestion and checks, imports and stores that sheet', async () => {
    const api = sheetApi();
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    await chooseFile(app.container, ods());
    await click(button(app.container, 'Weiter'));
    await flush();
    await select(app.container, 'left_on', 'Bemerkung');

    await chooseSheet(app.container, 2);
    expect(api.state.previews.at(-1)).toEqual({ sep: null, sheet: '2', mapping: null, digest: null, file: 'mitglieder.ods' });
    expect(sheetSelect(app.container)?.value).toBe('2');
    expect(allMapped(app.container)).toEqual(['Vorname', 'Name', 'Seit', '', '']);
    expect([...app.container.querySelectorAll('[data-import-sample] th')].map((th) => th.textContent)).toEqual(SHEET_HEADERS[2]);

    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews.at(-1)?.sheet).toBe('2');

    await click(button(app.container, 'Später'));
    await flush();
    expect(api.state.puts).toEqual([{ step: 3, sep: '', sheet: 2, mapping: { given_name: 'Vorname', family_name: 'Name', joined_on: 'Seit' } }]);
    for (const name of SHEETS.filter(Boolean)) expect(JSON.stringify(api.state.puts)).not.toContain(name);
  });

  it('keeps the sheet when the other one cannot be read', async () => {
    const api = sheetApi();
    const app = await toMappingWith(api, ods());
    api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: 'empty_file' }, 422);
    stub(api);
    await chooseSheet(app.container, 1);
    expect(message(app.container)).toBe('Die Datei ist leer.');
    expect(sheetSelect(app.container)?.value).toBe('0');
    expect(allMapped(app.container)).toEqual(['Vorname', 'Nachname', 'Eintritt', '', '']);
  });

  it('continues with the stored sheet, or with the first if the new file has fewer', async () => {
    for (const [stored, want] of [
      [2, ['2']],
      [5, ['5', '0']],
    ] as const) {
      const api = sheetApi({ step: 1, sep: '', sheet: stored, mapping: {} });
      stub(api);
      const app = await renderApp({ path: IMPORT_PATH });
      await flush();
      await chooseFile(app.container, ods());
      await click(button(app.container, 'Weiter'));
      await flush();
      expect(api.state.previews.map((p) => p.sheet)).toEqual(want);
      expect(heading(app.container)).toBe('Spalten zuordnen');
      expect(sheetSelect(app.container)?.value).toBe(want.at(-1));
      unmountAll();
    }
  });

  it('asks for the header confirmation again on another sheet and sends the sheet to the AI', async () => {
    const api = sheetApi();
    const requests: FormData[] = [];
    api.routes[STATUS] = () => jsonResponse(AVAILABLE);
    api.routes[SUGGEST] = async (init?: RequestInit) => {
      requests.push(init?.body as FormData);
      return jsonResponse({ mapping: {} });
    };
    const app = await toMappingWith(api, ods());
    const box = () => aiSection(app.container)!.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    await click(box());
    expect(box().checked).toBe(true);
    await chooseSheet(app.container, 2);
    expect(box().checked).toBe(false);
    await click(button(app.container, 'Vorschlag holen'));
    await flush();
    expect(requests[0]?.get('sheet')).toBe('2');
    expect(requests[0]?.get('header_confirmed')).toBeNull();
  });
});

/** Opens the wizard and goes to the mapping with file. */
async function toMappingWith(api: ReturnType<typeof importApi>, file: File) {
  stub(api);
  const app = await renderApp({ path: IMPORT_PATH });
  await flush();
  await chooseFile(app.container, file);
  await click(button(app.container, 'Weiter'));
  await flush();
  return app;
}

/** A preview of an exported file with ids: one unknown id, changes and no errors. */
const UPDATE_PREVIEW = {
  sep: ';',
  header: ['given_name', 'family_name', 'joined_on', 'left_on', 'id'],
  mapping: { given_name: 'given_name', family_name: 'family_name', joined_on: 'joined_on', left_on: 'left_on', id: 'id' },
  missing: [],
  rows: 120,
  new: 10,
  unknown_id: 2,
  updated: 25,
  unchanged: 83,
  existing: 0,
  invalid: 2,
  errors: [
    { line: 7, field: 'left_on', code: 'already_left', cells: ['Ida'] },
    { line: 9, field: 'id', code: 'invalid_id', cells: ['Otto'] },
  ],
  errors_truncated: false,
  changes: [
    { line: 3, field: 'given_name', old: 'Erika', new: 'Erica' },
    { line: 4, field: 'left_on', old: '', new: '2026-12-31' },
  ],
  changes_truncated: true,
  sample: [],
  digest: 'd-update',
};

describe('updates in the import wizard', () => {
  async function toPreview(preview: Record<string, unknown>, result: Record<string, number> = { created: 0, updated: 25, skipped: 83 }) {
    stubWebAuthn();
    const api = importApi();
    api.routes[`POST ${API}/members/preview`] = async (init?: RequestInit) => {
      api.state.previews.push(await sent(init));
      return jsonResponse(preview);
    };
    const imported = api.routes[`POST ${API}/members`]!;
    api.routes[`POST ${API}/members`] = async (init?: RequestInit) => {
      const res = await imported(init);
      return res.status === 200 ? jsonResponse(result) : res;
    };
    const app = await toMapping(api);
    await click(button(app.container, 'Weiter'));
    await flush();
    return { api, app };
  }

  it('maps the id column of an export', async () => {
    const { app } = await toPreview(UPDATE_PREVIEW);
    await click(button(app.container, 'Zurück'));
    expect(app.container.querySelector('label[for="vos-import-map-id"]')?.textContent).toBe('VereinOS-Kennung (aus dem Export)');
    expect(mapped(app.container, 'id')).toBe('id');
    expect(app.container.querySelector('select[name="vos-import-map-id"]')?.getAttribute('aria-describedby')).toBe('vos-import-map-id-hint');
    expect(app.text()).toContain('Leere Zellen ändern nichts.');
  });

  it('sums up new, changed and unchanged rows and lists the changes', async () => {
    const { app } = await toPreview(UPDATE_PREVIEW);
    expect(app.container.querySelector('[data-import-summary]')?.textContent).toBe(
      '120 Zeilen: 10 neu (davon 2 mit unbekannter VereinOS-Kennung), 25 geändert, 83 unverändert, 2 mit Fehlern',
    );
    expect(app.container.querySelector('[data-import-unknown-id]')?.textContent).toContain('vielleicht auf eigenen Antrag');
    const table = app.container.querySelector('[data-import-changes]')!;
    expect([...table.querySelectorAll('th')].map((th) => th.textContent)).toEqual(['Zeile', 'Feld und Änderung']);
    expect([...table.querySelectorAll('tbody tr')].map((tr) => [...tr.querySelectorAll('td')].map((td) => td.textContent))).toEqual([
      ['3', 'VornameBisher: ErikaNeu: Erica'],
      ['4', 'AustrittBisher: (leer)Neu: 2026-12-31'],
    ]);
    expect(app.text()).toContain('Es werden nur die ersten 100 Änderungen gezeigt; übernommen werden alle.');
    const errors = errorRows(app.container).map((r) => r[2]);
    expect(errors).toEqual(['Ein Austritt lässt sich nicht ändern; bei Rückkehr neu aufnehmenIda', 'Keine gültige VereinOS-KennungOtto']);
    expect(hasButton(app.container, 'Importieren')).toBe(false);
  });

  it('imports when there are only changes, with the numbers in the confirmation', async () => {
    const preview = { ...UPDATE_PREVIEW, new: 0, unknown_id: 0, invalid: 0, errors: [], changes_truncated: false };
    const { api, app } = await toPreview(preview);
    expect(app.container.querySelector('[data-import-summary]')?.textContent).toBe('120 Zeilen: 0 neu, 25 geändert, 83 unverändert, 0 mit Fehlern');
    expect(app.container.querySelector('[data-import-unknown-id]')).toBeNull();
    await click(button(app.container, 'Importieren'));
    await flush();
    expect(openDialog().querySelector('[data-reauth-detail]')?.textContent).toBe('Dieser Import: 0 neu, 25 geändert.');
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(api.state.imports).toHaveLength(1);
    expect(app.container.querySelector('[data-import-result] [role="status"]')?.textContent).toBe(
      '0 Mitglieder angelegt. 25 Mitglieder geändert. 83 bereits vorhandene oder unveränderte übersprungen.',
    );
  });

  it('imports department memberships of known members and names the department errors', async () => {
    const withErrors = {
      ...UPDATE_PREVIEW,
      new: 0,
      unknown_id: 0,
      updated: 0,
      unchanged: 118,
      departments: 2,
      changes: [],
      errors: [
        { line: 5, field: 'department', code: 'ambiguous_department', cells: ['Ida', 'Jugend'] },
        { line: 6, field: 'fee_type', code: 'unknown_fee_type', cells: ['Otto', 'Senioren'] },
        { line: 7, field: 'department', code: 'ambiguous_member', cells: ['Max', 'Turnen'] },
      ],
    };
    let { app } = await toPreview(withErrors);
    const errors = errorRows(app.container);
    expect(errors).toEqual([
      ['5', 'Abteilung', 'Mehrere Abteilungen heißen so; gib den Pfad an, etwa „Fußball / Jugend“Ida · Jugend'],
      ['6', 'Beitragsart', 'Diese Beitragsart gibt es in der Abteilung nichtOtto · Senioren'],
      [
        '7',
        'Abteilung',
        'Mehrere Mitglieder haben diesen Namen und Eintritt; trag die Abteilung in der Mitgliederliste ein oder ergänze die Spalte „VereinOS-Kennung“ (in älteren Dateien „id“)Max · Turnen',
      ],
    ]);
    app.root.unmount();

    ({ app } = await toPreview({ ...withErrors, invalid: 0, errors: [] }, { created: 0, updated: 0, skipped: 120, departments: 2 }));
    expect(app.container.querySelector('[data-import-summary]')?.textContent).toBe(
      '120 Zeilen: 0 neu, 0 geändert, 118 unverändert, 2 neue Abteilungszugehörigkeiten, 0 mit Fehlern',
    );
    await click(button(app.container, 'Importieren'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(app.container.querySelector('[data-import-result] [role="status"]')?.textContent).toBe(
      '0 Mitglieder angelegt. 120 bereits vorhandene oder unveränderte übersprungen. 2 Abteilungszugehörigkeiten eingetragen.',
    );
  });

  it('offers no import when nothing is new or changed', async () => {
    const preview = { ...UPDATE_PREVIEW, new: 0, unknown_id: 0, updated: 0, unchanged: 120, invalid: 0, errors: [], changes: [] };
    const { app } = await toPreview(preview);
    expect(app.text()).toContain('In der Datei ist niemand neu und nichts geändert.');
    expect(app.container.querySelector('[data-import-changes]')).toBeNull();
    expect(hasButton(app.container, 'Importieren')).toBe(false);
  });

  it('explains a refused leaving', async () => {
    const preview = { ...UPDATE_PREVIEW, new: 0, unknown_id: 0, invalid: 0, errors: [] };
    for (const [status, code, text] of [
      [409, 'last_admin', 'Ein Austritt in der Datei betrifft die letzte Person, die den Verein verwaltet. Nichts wurde importiert.'],
      [403, 'forbidden', 'Ein Austritt in der Datei betrifft eine Person mit Funktionen, die du nicht entziehen darfst'],
    ] as const) {
      const { api, app } = await toPreview(preview);
      api.routes[`POST ${API}/members`] = () => jsonResponse({ error: code }, status);
      stub(api);
      await click(button(app.container, 'Importieren'));
      await flush();
      expect(message(app.container)).toContain(text);
      expect(heading(app.container)).toBe('Vorschau prüfen');
      unmountAll();
    }
  });
});

const STATUS = `GET ${API}/suggestion`;
const SUGGEST = `POST ${API}/members/suggestion`;
const AVAILABLE = { available: true, recipient: 'Mistral AI SAS', host: 'api.mistral.ai', country: 'FR', third_country: false };

/** The import API with the AI suggestion: status and an answer per request. */
function aiApi(status: unknown, answer: (form: FormData) => Response | Promise<Response>) {
  const api = importApi();
  const requests: FormData[] = [];
  api.routes[STATUS] = () => jsonResponse(status);
  api.routes[SUGGEST] = async (init?: RequestInit) => {
    const form = init?.body as FormData;
    requests.push(form);
    return answer(form);
  };
  return { api, requests };
}

const aiSection = (c: HTMLElement) => c.querySelector('[data-import-ai]');
const mapped = (c: HTMLElement, f: string) => c.querySelector<HTMLSelectElement>(`select[name="vos-import-map-${f}"]`)?.value;
const marked = (c: HTMLElement) =>
  [...c.querySelectorAll('[data-import-ai-suggested]')].map((p) => p.id.replace(/^vos-import-map-(.*)-ai$/, '$1'));

function allMapped(c: HTMLElement) {
  return ['given_name', 'family_name', 'joined_on', 'left_on', 'status'].map((f) => mapped(c, f));
}

describe('AI suggestion in the import wizard', () => {
  it('shows neither button nor hint without the AI and never calls it', async () => {
    for (const status of [{ available: false, recipient: '', host: '', country: '', third_country: false }, null]) {
      const { api, requests } = aiApi(status, () => jsonResponse({ mapping: {} }));
      if (status === null) delete api.routes[STATUS];
      const app = await toMapping(api);
      expect(heading(app.container)).toBe('Spalten zuordnen');
      expect(aiSection(app.container)).toBeNull();
      expect(hasButton(app.container, 'Vorschlag holen')).toBe(false);
      expect(app.text()).not.toContain('Beispielwerten');
      expect(requests).toHaveLength(0);
      unmountAll();
    }
  });

  it('asks only on the button, fills only the named fields and marks them until changed', async () => {
    const { api, requests } = aiApi(AVAILABLE, () => jsonResponse({ mapping: { given_name: 'Vorname', status: 'Bemerkung', left_on: 'Erfunden' } }));
    const app = await toMapping(api);
    const section = aiSection(app.container)!;
    expect(section.textContent).toContain(
      'Es werden nur Spaltenüberschriften und die Form von höchstens 5 Beispielwerten an Mistral AI SAS (api.mistral.ai, Frankreich) gesendet, keine Werte; Namen von Mitgliedern werden ersetzt.',
    );
    const box = section.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    expect(box.checked).toBe(false);
    expect(box.closest('label')?.textContent).toBe('Die erste Zeile enthält Spaltenüberschriften');
    expect(section.textContent).toContain('Hakst du das an, gehen Überschriften lesbar an die KI');
    expect(requests).toHaveLength(0);
    expect(marked(app.container)).toEqual([]);

    await click(button(app.container, 'Vorschlag holen'));
    await flush();
    expect(requests).toHaveLength(1);
    expect(requests[0]!.get('header_confirmed')).toBeNull();
    expect((requests[0]!.get('file') as File).name).toBe('mitglieder.csv');
    expect(requests[0]!.get('mapping')).toBeNull();
    // Only the named fields with a header of the file; the rest stays.
    expect([mapped(app.container, 'given_name'), mapped(app.container, 'family_name'), mapped(app.container, 'joined_on')]).toEqual([
      'Vorname',
      'Nachname',
      'Eintritt',
    ]);
    expect(mapped(app.container, 'status')).toBe('Bemerkung');
    expect(mapped(app.container, 'left_on')).toBe('');
    expect(marked(app.container)).toEqual(['given_name', 'status']);
    expect(app.container.querySelector('[data-import-ai-suggested]')?.textContent).toBe('Vorschlag der KI');
    expect(app.container.querySelector('select[name="vos-import-map-status"]')?.getAttribute('aria-describedby')).toBe(
      'vos-import-map-status-ai',
    );

    await select(app.container, 'status', '');
    expect(marked(app.container)).toEqual(['given_name']);
    // Nothing is stored or imported by the suggestion.
    expect(api.state.puts).toHaveLength(0);
    expect(api.state.imports).toHaveLength(0);

    await act(async () => {
      box.click();
    });
    await click(button(app.container, 'Vorschlag holen'));
    await flush();
    expect(requests[1]!.get('header_confirmed')).toBe('true');
    // Confirmed as before: "Next" shows the preview with the mapping.
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).toBe('Vorschau prüfen');
    expect(api.state.previews.at(-1)?.mapping).toEqual({ ...SUGGESTED, status: 'Bemerkung' });
  });

  it('names the own network and a third country', async () => {
    const { api } = aiApi({ available: true, recipient: '', host: '192.168.1.20:8080', country: 'local', third_country: false }, () =>
      jsonResponse({ mapping: {} }),
    );
    const app = await toMapping(api);
    expect(aiSection(app.container)?.textContent).toContain('an 192.168.1.20:8080 (192.168.1.20:8080, eigenes Netz) gesendet');
    unmountAll();
    const other = aiApi({ ...AVAILABLE, country: 'US', third_country: true }, () => jsonResponse({ mapping: {} }));
    const app2 = await toMapping(other.api);
    expect(aiSection(app2.container)?.textContent).toContain('Das Land liegt außerhalb von EU und EWR.');
  });

  it('shows a translated text for each error and leaves the mapping as it was', async () => {
    const texts: Record<string, [number, string]> = {
      ai_unavailable: [409, 'Die KI ist gerade nicht eingerichtet oder nicht für den Import freigegeben. Ordne die Spalten selbst zu.'],
      ai_busy: [503, 'Die KI ist gerade ausgelastet. Versuche es gleich noch einmal oder ordne die Spalten selbst zu.'],
      ai_timeout: [504, 'Die KI hat nicht rechtzeitig geantwortet. Versuche es noch einmal oder ordne die Spalten selbst zu.'],
      ai_failed: [502, 'Die KI hat keinen brauchbaren Vorschlag geliefert. Ordne die Spalten selbst zu.'],
    };
    let code = 'ai_unavailable';
    const { api } = aiApi(AVAILABLE, () => jsonResponse({ error: code }, texts[code]![0]));
    const app = await toMapping(api);
    await select(app.container, 'left_on', 'Bemerkung');
    for (code of Object.keys(texts)) {
      await click(button(app.container, 'Vorschlag holen'));
      await flush();
      expect(message(app.container)).toBe(texts[code]![1]);
      expect(allMapped(app.container)).toEqual(['Vorname', 'Nachname', 'Eintritt', 'Bemerkung', '']);
      expect(marked(app.container)).toEqual([]);
    }
  });

  it('tells calmly, not as an error, when the AI found no column', async () => {
    const { api } = aiApi(AVAILABLE, () => jsonResponse({ mapping: {} }));
    const app = await toMapping(api);
    await click(button(app.container, 'Vorschlag holen'));
    await flush();
    const note = app.container.querySelector('[data-import-ai-note]')!;
    expect(note.textContent).toBe('Die KI hat keine passende Spalte gefunden. Die Zuordnung bleibt, wie sie ist.');
    expect(note.getAttribute('aria-live')).toBe('polite');
    expect(note.className).not.toContain('text-error');
    expect(message(app.container)).toBe('');
    expect(allMapped(app.container)).toEqual(['Vorname', 'Nachname', 'Eintritt', '', '']);
    // The next action clears the note.
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(app.container.querySelector('[data-import-ai-note]')).toBeNull();
  });

  it('opens the mapping only once the AI status is known', async () => {
    let answer!: (r: Response) => void;
    const { api } = aiApi(AVAILABLE, () => jsonResponse({ mapping: {} }));
    api.routes[STATUS] = () => new Promise<Response>((resolve) => (answer = resolve));
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    await chooseFile(app.container, csv());
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).not.toBe('Spalten zuordnen');
    await act(async () => answer(jsonResponse(AVAILABLE)));
    await flush();
    expect(heading(app.container)).toBe('Spalten zuordnen');
    expect(aiSection(app.container)).not.toBeNull();
  });

  it('locks the button while the AI is asked', async () => {
    let answer!: (r: Response) => void;
    const { api, requests } = aiApi(AVAILABLE, () => new Promise<Response>((resolve) => (answer = resolve)));
    const app = await toMapping(api);
    await click(button(app.container, 'Vorschlag holen'));
    const busy = button(app.container, 'Vorschlag wird geholt …');
    expect(busy.getAttribute('aria-disabled')).toBe('true');
    expect(busy.getAttribute('aria-busy')).toBe('true');
    await click(busy);
    expect(requests).toHaveLength(1);
    await act(async () => answer(jsonResponse({ mapping: { family_name: 'Bemerkung' } })));
    await flush();
    expect(button(app.container, 'Vorschlag holen').getAttribute('aria-disabled')).toBeNull();
    expect(mapped(app.container, 'family_name')).toBe('Bemerkung');
  });
});

/** Invented people; the answers of this small core follow from options and the fields turned on. */
const CONTACT_MAPPING = { given_name: 'Vorname', family_name: 'Nachname', phone: 'Telefon', postal_code: 'PLZ' };

interface Options {
  enable?: string[];
  joined_on?: string;
  fill_postal?: boolean;
  fill_phone?: boolean;
  rows?: Record<string, { joined_on?: string; omit?: boolean; distinct?: boolean }>;
}

function contactApi(on: string[] = [], extra: Record<string, unknown> = {}) {
  const api = importApi();
  const state = { enabled: on, options: [] as (Options | null)[] };
  const plain = api.routes[`POST ${API}/members`]!;
  const read = (init?: RequestInit) => {
    const raw = (init?.body as FormData).get('options');
    const o = raw === null ? null : (JSON.parse(String(raw)) as Options);
    state.options.push(o);
    return o ?? {};
  };
  api.routes[`POST ${API}/members`] = async (init?: RequestInit) => {
    const res = await plain(init);
    if (res.status === 200) state.enabled = [...state.enabled, ...(read(init).enable ?? [])];
    return res;
  };
  api.routes[`POST ${API}/members/preview`] = async (init?: RequestInit) => {
    const o = read(init);
    const has = (f: string) => state.enabled.includes(f) || o.enable?.includes(f) === true;
    const disabled = ['phone', 'postal_code'].filter((f) => !state.enabled.includes(f));
    const row = (line: number) => {
      const a = o.rows?.[line];
      return { line, group: 1, name: 'Erika Muster', joined_on: a?.joined_on ?? o.joined_on, base_joined_on: o.joined_on, shared: true, omitted: a?.omit === true, details: { email: line === 2 ? 'erika@example.org' : '', city: `Ort ${line}` } };
    };
    const rows = [row(2), row(3)];
    const solved = rows.some((r) => r.omitted) || rows[0]!.joined_on !== rows[1]!.joined_on || rows.every((r) => o.rows?.[r.line]?.distinct);
    const omitted = rows.filter((r) => r.omitted).length;
    const errors = [
      ...(o.joined_on && !solved ? [{ line: 3, field: '', code: 'duplicate_in_file', cells: ['Erika', 'Muster'] }] : []),
      ...(has('postal_code') && !o.fill_postal ? [{ line: 4, field: 'postal_code', code: 'postal_code_four_digits', cells: ['Max'] }] : []),
    ];
    return jsonResponse({
      format: 'csv',
      sheets: [],
      sheet: 0,
      sep: ';',
      header: ['Vorname', 'Nachname', 'Telefon', 'PLZ'],
      mapping: CONTACT_MAPPING,
      missing: [],
      rows: 3,
      new: 3 - omitted - errors.length,
      existing: 0,
      invalid: errors.length,
      omitted,
      errors,
      sample: [],
      disabled,
      enabling: disabled.filter(has),
      without_contacts: has('phone') ? 0 : 3,
      contact_rows: has('phone') ? [] : [{ line: 2, name: 'Erika Muster' }, { line: 4, name: '' }],
      contact_rows_truncated: !has('phone'),
      questions: {
        joined_on: { count: 3, examples: [] },
        postal_code: has('postal_code') ? { count: 1, examples: [{ from: '1067', to: '01067' }] } : null,
        phone: has('phone') ? { count: 2, examples: [{ from: '371 000', to: '0371 000' }] } : null,
      },
      duplicates: o.joined_on ? rows.map((r) => ({ ...r, open: !solved && !r.omitted })) : [],
      digest: 'd-contacts',
      ...extra,
    });
  };
  return { api, state };
}

const CLUB_RIGHTS = ['core.members.read', 'core.members.write', 'core.club.write'];

/** Opens the wizard, takes a file and goes on from the mapping. */
async function toQuestions(api: ReturnType<typeof importApi>, rights = CLUB_RIGHTS) {
  stub(api, rightsOnly(...rights));
  const app = await renderApp({ path: IMPORT_PATH });
  await flush();
  await chooseFile(app.container, csv());
  await next(app.container);
  await next(app.container);
  return app;
}

async function next(c: HTMLElement) {
  await click(button(c, 'Weiter'));
  await flush();
}

const asked = (c: HTMLElement) => [...c.querySelectorAll('[data-import-question]')].map((e) => e.getAttribute('data-import-question'));
const radio = (c: HTMLElement, name: string, value: string) => c.querySelector<HTMLInputElement>(`input[name="${name}"][value="${value}"]`)!;
const answerYes = (c: HTMLElement, key: string, yes = true) => click(radio(c, `vos-import-question-${key}`, yes ? 'yes' : 'no'));

async function setDate(c: HTMLElement, name: string, value: string) {
  const el = c.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  });
}
const COMMON = 'vos-import-question-joined_on-date';
const follows = (a: Element, b: Element) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

describe('questions in the import wizard', () => {
  it('asks each once, shows what an answer raises in the same step and imports with the answers', async () => {
    stubWebAuthn();
    const { api, state } = contactApi();
    const app = await toQuestions(api);
    const c = app.container;
    expect(heading(c)).toBe('Rückfragen beantworten');
    expect(progress(c)).toBe('Schritt 3 von 4');
    expect(asked(c)).toEqual(['enable', 'joined_on']);
    expect(c.querySelectorAll('[data-import-question] input:checked')).toHaveLength(0);
    for (const label of ['Zurück', 'Später', 'Jetzt nicht']) expect(button(c, label)).toBeTruthy();
    // Purpose and retention of each detail.
    const enable = c.querySelector('[data-import-question="enable"]')!;
    expect(enable.querySelectorAll('li')).toHaveLength(2);
    expect(enable.textContent).toContain('Um Mitglieder bei kurzfristigen Änderungen zu erreichen.');
    expect(enable.textContent?.match(/Frist:/g)).toHaveLength(1);
    expect(enable.textContent).toContain('Eingeschaltet wird erst beim Import.');

    // Nothing goes on without an answer.
    await next(c);
    expect(message(c)).toBe('Bitte beantworte zuerst die markierten Fragen.');
    expect(document.activeElement?.id).toBe('vos-import-question-enable');
    // The section that takes the focus says what is missing.
    expect(document.getElementById(enable.getAttribute('aria-describedby')!)?.textContent).toBe('Wähle, ob die Angaben eingeschaltet werden.');

    await answerYes(c, 'enable');
    await setDate(c, COMMON, '2020-01-01');
    await next(c);
    expect(state.enabled).toEqual([]);
    expect(heading(c)).toBe('Rückfragen beantworten');
    // The answer stays, so it can change.
    expect(asked(c)).toEqual(['enable', 'joined_on', 'duplicates', 'postal_code', 'phone']);
    expect(radio(c, 'vos-import-question-enable', 'yes').checked).toBe(true);
    expect(c.querySelector('[data-import-questions-note]')?.textContent).toBe('Danke! 3 Fragen sind noch offen.');
    expect(document.activeElement?.id).toBe('vos-import-question-duplicates');
    expect([...c.querySelectorAll('[data-import-examples] li')].map((li) => li.textContent)).toEqual(['1067 → 01067', '371 000 → 0371 000']);
    expect(c.querySelectorAll('[data-import-question] input:checked')).toHaveLength(1);
    // The line and what tells the rows apart, also an empty cell.
    const duplicate = c.querySelector('[data-import-duplicate="3"]')!;
    expect(duplicate.querySelector('legend')?.textContent).toContain('Zeile 3: Erika Muster');
    expect([...duplicate.querySelectorAll('[data-import-duplicate-details] li')].map((li) => li.textContent)).toEqual(['E-Mail: (leer)', 'Ort: Ort 3']);
    // Read with the choices of the row.
    expect(document.getElementById(duplicate.getAttribute('aria-describedby')!)).toBe(duplicate.querySelector('[data-import-duplicate-details]'));

    await click(radio(c, 'vos-import-row-3', 'omit'));
    // One row of the person stays.
    expect(radio(c, 'vos-import-row-2', 'omit').disabled).toBe(true);
    // The button to clear the choice goes; the focus stays in the row.
    await click(button(duplicate, 'Auswahl aufheben'));
    expect(document.activeElement).toBe(radio(c, 'vos-import-row-3', 'own'));
    expect(duplicate.querySelectorAll('input:checked')).toHaveLength(0);
    await click(radio(c, 'vos-import-row-3', 'omit'));
    await answerYes(c, 'postal_code');
    await answerYes(c, 'phone', false);
    await next(c);
    expect(heading(c)).toBe('Vorschau prüfen');
    expect(progress(c)).toBe('Schritt 4 von 4');
    expect(c.querySelector('[data-import-summary]')?.textContent).toBe('3 Zeilen: 2 neu, 1 weggelassen, 0 mit Fehlern');
    expect(c.querySelector('[data-import-enabling]')?.textContent).toBe('Der Import schaltet für den ganzen Verein ein: Telefon und Postleitzahl.');
    expect(state.enabled).toEqual([]);
    const want = { enable: ['phone', 'postal_code'], joined_on: '2020-01-01', fill_postal: true, fill_phone: false, rows: { 3: { omit: true } } };
    expect(state.options.at(-1)).toEqual(want);

    await click(button(c, 'Importieren'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(heading(c)).toBe('Import abgeschlossen');
    expect(state.options.at(-1)).toEqual(want);
    expect(state.enabled).toEqual(['phone', 'postal_code']);
    // No contact data stayed out, so nothing to add.
    expect(c.querySelector('[data-import-done-contacts]')).toBeNull();
  });

  it('gives a duplicate row its own date, needs that date and keeps it with another common date', async () => {
    const { api, state } = contactApi(['phone', 'postal_code']);
    const app = await toQuestions(api);
    const c = app.container;
    expect(asked(c)).toEqual(['joined_on', 'postal_code', 'phone']);
    await setDate(c, COMMON, '2020-01-01');
    await answerYes(c, 'postal_code');
    await answerYes(c, 'phone');
    await next(c);
    await click(radio(c, 'vos-import-row-3', 'own'));
    await next(c);
    expect(c.textContent).toContain('Trag das eigene Datum ein oder hebe die Auswahl auf.');
    await setDate(c, 'vos-import-row-3-date', '2021-02-03');
    await next(c);
    expect(heading(c)).toBe('Vorschau prüfen');
    expect(state.options.at(-1)?.rows).toEqual({ 3: { joined_on: '2021-02-03' } });

    await click(button(c, 'Zurück'));
    expect(heading(c)).toBe('Rückfragen beantworten');
    expect(radio(c, 'vos-import-question-phone', 'yes').checked).toBe(true);
    await setDate(c, COMMON, '2019-01-01');
    // The list stays, with the new date for the row without its own.
    expect(asked(c)).toContain('duplicates');
    expect(c.querySelector('[data-import-duplicate="2"] legend')?.textContent).toContain('2019');
    expect(c.querySelector('[data-import-duplicate="3"] legend')?.textContent).toContain('2021');
    await next(c);
    expect(heading(c)).toBe('Vorschau prüfen');
    expect(state.options.at(-1)).toEqual({ joined_on: '2019-01-01', fill_postal: true, fill_phone: true, rows: { 3: { joined_on: '2021-02-03' } } });
  });

  it('goes on with duplicate rows and postal codes left as they are; the preview names them', async () => {
    const { api } = contactApi(['phone', 'postal_code']);
    const app = await toQuestions(api);
    const c = app.container;
    await setDate(c, COMMON, '2020-01-01');
    await answerYes(c, 'postal_code', false);
    await answerYes(c, 'phone', false);
    await next(c);
    await next(c);
    expect(heading(c)).toBe('Vorschau prüfen');
    const rows = [...c.querySelectorAll('[data-import-errors] tbody tr')].map((tr) => tr.textContent);
    expect(rows[0]).toContain('steht mehrmals in der Datei');
    expect(rows[1]).toContain('Postleitzahl');
    expect(rows[1]).toContain('lass die führende Null ergänzen');
    expect(hasButton(c, 'Importieren')).toBe(false);
    // Another answer helps, so "Back" is the main button: a new file drops the answers.
    const back = c.querySelector('[data-import-errors-back]')!;
    expect(back.textContent).toMatch(/^Klick zuerst auf „Zurück“/);
    // The file comes second, and only for what is left.
    expect(back.nextElementSibling?.textContent).toMatch(/^Die übrigen Zeilen .* wählst die Datei noch einmal;/);
    expect(c.textContent).not.toContain('Korrigiere diese Zeilen');
    expect(button(c, 'Zurück').classList.contains('bg-primary')).toBe(true);
    expect(button(c, 'Andere Datei wählen').classList.contains('bg-primary')).toBe(false);
  });

  it('skips the details without a yes, names the easy way first and shows the export after the import', async () => {
    stubWebAuthn();
    const { api, state } = contactApi();
    const app = await toQuestions(api);
    const c = app.container;
    await answerYes(c, 'enable', false);
    await setDate(c, COMMON, '2020-01-01');
    await next(c);
    await click(radio(c, 'vos-import-row-3', 'omit'));
    await next(c);
    const box = c.querySelector('[data-import-without-contacts]')!;
    expect(box.querySelector('h2')?.textContent).toBe('Bei 3 Zeilen bleiben Kontaktdaten draußen');
    expect(box.textContent).toContain('Telefon und Postleitzahl sind im Verein ausgeschaltet');
    expect(box.textContent).toContain('klick auf „Zurück“ und wähle „Ja, für den ganzen Verein einschalten“');
    expect(box.textContent).not.toContain('in der Mitgliederliste steht');
    expect(box.textContent).toContain('Die Schritte dazu zeigen wir dir nach dem Import.');
    // For whom it is, at most the first 100.
    expect(box.querySelector('[data-import-contact-rows]')).toBeNull();
    const list = c.querySelector('[data-import-contact-rows]')!;
    expect([...list.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['Zeile 2: Erika Muster', 'Zeile 4']);
    const part = list.closest('section')!;
    expect(part.textContent).toContain('Es werden nur die ersten 100 gezeigt.');
    expect(document.getElementById(part.getAttribute('aria-labelledby')!)?.tagName).toBe('H2');
    // At the very end, behind every button.
    expect([...c.querySelectorAll('main button')].every((b) => follows(b, list))).toBe(true);
    // Nothing in the preview leaves the wizard, file and answers would be gone: the only link goes to the list.
    expect([...box.querySelectorAll('a, button')].map((a) => a.getAttribute('href'))).toEqual([`#${part.id}`]);

    await click(button(c, 'Importieren'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(state.enabled).toEqual([]);
    expect(state.options.at(-1)).toEqual({ joined_on: '2020-01-01', rows: { 3: { omit: true } } });
    const done = c.querySelector('[data-import-done-contacts]')!;
    expect(done.textContent).toContain('Bei 3 Zeilen wurden Kontaktdaten nicht übernommen.');
    const doneRows = c.querySelector('[data-import-contact-rows]')!;
    expect([...doneRows.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['Zeile 2: Erika Muster', 'Zeile 4']);
    expect(follows(button(c, 'Zur Mitgliederliste'), doneRows)).toBe(true);
    expect([...done.querySelectorAll('[data-import-contact-steps] li')].map((li) => li.textContent)).toEqual([
      'Lass die Angaben einschalten: Verwaltung → Verein → Angaben zu Mitgliedern.',
      'Exportiere die Mitgliederliste: Verwaltung → Export, Auswahl „Zum Bearbeiten und erneuten Einlesen“.',
      'Ergänze die Angaben in der Export-Datei. Die Spalte „VereinOS-Kennung“ (in älteren Dateien „id“) lässt du unverändert.',
      'Lies die Datei hier wieder ein.',
    ]);
    const toExport = button(done, 'Zum Export');
    expect(toExport.getAttribute('href')).toBe('/verwaltung/export?auswahl=kontaktdaten');
  });

  it('shows the steps in the preview without a link when there is nothing to import', async () => {
    const { api } = contactApi(['phone', 'postal_code'], {
      questions: {},
      new: 0,
      existing: 3,
      invalid: 0,
      errors: [],
      without_contacts: 3,
      existing_contacts: 3,
      contact_rows: [2, 3, 4].map((line) => ({ line, name: `Person ${line}` })),
      existing_disabled: [],
    });
    const app = await toQuestions(api);
    const box = app.container.querySelector('[data-import-without-contacts]')!;
    expect(box.textContent).toContain('3 Zeilen gehören zu Personen, die schon in der Mitgliederliste stehen.');
    expect([...app.container.querySelectorAll('[data-import-contact-rows] li')].map((li) => li.textContent)).toEqual(['Zeile 2: Person 2', 'Zeile 3: Person 3', 'Zeile 4: Person 4']);
    expect([...box.querySelectorAll('[data-import-contact-steps] li')].map((li) => li.textContent)[0]).toBe('Exportiere die Mitgliederliste: Verwaltung → Export, Auswahl „Zum Bearbeiten und erneuten Einlesen“.');
    expect(box.querySelectorAll('button')).toHaveLength(0);
  });

  it('says who may turn details on without core.club.write, and when the core refuses it', async () => {
    const { api, state } = contactApi([], { questions: {} });
    let app = await toQuestions(api, ['core.members.read', 'core.members.write']);
    expect(app.container.querySelector('[data-import-enable-forbidden]')?.textContent).toContain('„Verein einrichten“');
    expect(app.container.querySelectorAll('[data-import-question="enable"] input')).toHaveLength(0);
    await next(app.container);
    expect(heading(app.container)).toBe('Vorschau prüfen');
    expect(app.container.querySelector('[data-import-without-contacts]')?.textContent).toContain('klick auf „Später“');
    expect(state.options.every((o) => o === null)).toBe(true);
    unmountAll();

    const preview = api.routes[`POST ${API}/members/preview`]!;
    api.routes[`POST ${API}/members/preview`] = (init?: RequestInit) =>
      String((init?.body as FormData).get('options')).includes('enable')
        ? jsonResponse({ error: 'forbidden', rights: ['core.club.write'] }, 403)
        : preview(init);
    app = await toQuestions(api);
    await answerYes(app.container, 'enable');
    await next(app.container);
    expect(heading(app.container)).toBe('Rückfragen beantworten');
    expect(app.container.querySelector('[data-import-enable-forbidden]')).toBeTruthy();
    await next(app.container);
    expect(heading(app.container)).toBe('Vorschau prüfen');
  });

  it('goes back to the question when the core refuses to turn details on with the import', async () => {
    const { api, state } = contactApi([], { questions: {}, duplicates: [], errors: [], invalid: 0, new: 3 });
    const app = await toQuestions(api);
    const c = app.container;
    await answerYes(c, 'enable');
    await next(c);
    api.routes[`POST ${API}/members`] = () => jsonResponse({ error: 'forbidden', rights: ['core.club.write'] }, 403);
    stub(api, rightsOnly(...CLUB_RIGHTS));
    await click(button(c, 'Importieren'));
    await flush();
    expect(heading(c)).toBe('Rückfragen beantworten');
    expect(c.querySelector('[data-import-questions-note]')?.textContent).toBe('Einschalten darfst du nicht mehr. Nichts wurde importiert oder eingeschaltet.');
    expect(c.querySelector('[data-import-enable-forbidden]')).toBeTruthy();
    await next(c);
    expect(heading(c)).toBe('Vorschau prüfen');
    expect(state.options.at(-1)).toBeNull();
  });

  it('keeps one row of each person, as the core counts them', () => {
    const row = (line: number, more = false) => ({ line, group: 1, name: 'Erika', joined_on: '2020-01-01', base_joined_on: '2020-01-01', shared: line === 2, more });
    const answers = (rows: Answers['rows']): Answers => ({ ...noAnswers(), joinedOn: '2020-01-01', rows });
    // A date of the file and the common one are the same person.
    const p = parsePreview({ digest: 'd', duplicates: [row(2), row(3)] });
    expect(isLastRow(p, answers({}), p.duplicates[1]!)).toBe(false);
    expect(isLastRow(p, answers({ 2: { omit: true } }), p.duplicates[1]!)).toBe(true);
    // Rows beyond the list stay, so the only listed one may go.
    const cut = parsePreview({ digest: 'd', duplicates: [row(2, true)] });
    expect(isLastRow(cut, answers({}), cut.duplicates[0]!)).toBe(false);
  });

  it('forgets the answers with another mapping and stores none of them', async () => {
    const { api, state } = contactApi(['phone', 'postal_code']);
    const app = await toQuestions(api);
    const c = app.container;
    await setDate(c, COMMON, '2020-01-01');
    await click(button(c, 'Zurück'));
    expect(heading(c)).toBe('Spalten zuordnen');
    await select(c, 'phone', '');
    await next(c);
    expect(state.options.at(-1)).toBeNull();
    expect(c.querySelector<HTMLInputElement>(`input[name="${COMMON}"]`)?.value).toBe('');
    await setDate(c, COMMON, '2020-01-01');
    await click(button(c, 'Später'));
    await flush();
    expect(api.state.puts).toEqual([{ step: 2, sep: '', sheet: 0, mapping: { given_name: 'Vorname', family_name: 'Nachname', postal_code: 'PLZ' } }]);
  });

  it('starts over with the rows when the core refuses the answers', async () => {
    const { api } = contactApi(['phone', 'postal_code']);
    const app = await toQuestions(api);
    const c = app.container;
    await setDate(c, COMMON, '2020-01-01');
    await answerYes(c, 'postal_code');
    await answerYes(c, 'phone');
    await next(c);
    await click(radio(c, 'vos-import-row-3', 'omit'));
    api.routes[`POST ${API}/members/preview`] = async () => jsonResponse({ error: 'invalid', fields: { options: 'invalid' } }, 400);
    stub(api, rightsOnly(...CLUB_RIGHTS));
    await next(c);
    expect(heading(c)).toBe('Rückfragen beantworten');
    expect(message(c)).toContain('Eine Antwort passt nicht mehr zur Datei.');
    expect(radio(c, 'vos-import-row-3', 'omit').checked).toBe(false);
  });
});

/** Duplicate rows as the core lists them; date null is the common date. */
function duplicatesOf(...rows: { line: number; group?: number; date?: string | null }[]) {
  return rows.map(({ line, group = 1, date = '2019-05-01' }) => ({
    line,
    group,
    name: `Max Muster ${group}`,
    joined_on: date ?? '2020-01-01',
    base_joined_on: date ?? '2020-01-01',
    details: {},
    shared: date === null,
    open: true,
  }));
}

describe('different people of the same name in the import wizard', () => {
  const DISTINCT = 'Sind verschiedene Personen, beide übernehmen';
  const chosen = (c: HTMLElement, set: number) => radio(c, `vos-import-set-${set}`, 'distinct');

  it('takes over both rows of a set, only the rows shown, and can be cleared', async () => {
    const { api, state } = contactApi(['phone', 'postal_code'], {
      questions: {},
      duplicates: duplicatesOf({ line: 2 }, { line: 3 }, { line: 4, group: 2 }, { line: 5, group: 2 }, { line: 6, group: 2 }),
    });
    const app = await toQuestions(api);
    const c = app.container;
    expect(c.querySelectorAll('[data-import-question="duplicates"] input:checked')).toHaveLength(0);
    expect(c.querySelector('[data-import-duplicate-set="2"]')?.textContent).toContain(DISTINCT);
    expect(c.querySelector('[data-import-duplicate-set="4"]')?.textContent).toContain('Sind verschiedene Personen, alle übernehmen');
    // Dates of the file need no change of the file any more.
    expect(c.textContent).not.toContain('ändere eines der Daten dort');

    // One left out: only the two others are different people.
    await click(radio(c, 'vos-import-row-5', 'omit'));
    await click(chosen(c, 4));
    await click(chosen(c, 2));
    await next(c);
    expect(state.options.at(-1)?.rows).toEqual({ 2: { distinct: true }, 3: { distinct: true }, 4: { distinct: true }, 5: { omit: true }, 6: { distinct: true } });

    await click(button(c, 'Zurück'));
    const set = c.querySelector('[data-import-duplicate-set="2"]')!;
    await click(button(set, 'Auswahl aufheben'));
    expect(document.activeElement).toBe(chosen(c, 2));
    expect(chosen(c, 2).checked).toBe(false);
    // Another answer to a row of a set takes the choice back, for this set only.
    await click(chosen(c, 2));
    await click(button(c.querySelector('[data-import-duplicate="5"]')!, 'Auswahl aufheben'));
    expect(chosen(c, 4).checked).toBe(false);
    expect(chosen(c, 2).checked).toBe(true);
    await next(c);
    expect(state.options.at(-1)?.rows).toEqual({ 2: { distinct: true }, 3: { distinct: true } });
  });

  it('keeps list, answers and focus while the common date changes, but drops the answers of mixed names', async () => {
    const { api, state } = contactApi(['phone', 'postal_code'], {
      questions: { joined_on: { count: 3, examples: [] } },
      duplicates: duplicatesOf({ line: 2, date: null }, { line: 3, date: null }, { line: 4, group: 2 }, { line: 5, group: 2 }, { line: 6, group: 3, date: null }, { line: 7, group: 3, date: '2020-01-01' }),
    });
    const app = await toQuestions(api);
    const c = app.container;
    await setDate(c, COMMON, '2020-01-01');
    await click(chosen(c, 2));
    await click(chosen(c, 4));
    await click(chosen(c, 6));
    const field = c.querySelector<HTMLInputElement>(`input[name="${COMMON}"]`)!;
    field.focus();
    const dropped = () => c.querySelector('[data-import-answers-dropped]')?.textContent;
    expect(dropped()).toBe('');
    // A date being typed is empty in between.
    for (const date of ['', '2018-07-01']) {
      await setDate(c, COMMON, date);
      expect(asked(c)).toContain('duplicates');
      expect(document.activeElement).toBe(field);
      expect([2, 4].map((n) => chosen(c, n).checked)).toEqual([true, true]);
    }
    expect(dropped()).toContain('Mit dem neuen Datum passen einzelne Antworten');
    expect(c.querySelector('[data-import-duplicate="2"] legend')?.textContent).toContain('2018');
    expect(c.querySelector('[data-import-duplicate="4"] legend')?.textContent).toContain('2019');
    await next(c);
    expect(state.options.at(-1)).toEqual({
      joined_on: '2018-07-01',
      rows: { 2: { distinct: true }, 3: { distinct: true }, 4: { distinct: true }, 5: { distinct: true } },
    });
    // The core still finds rows of the mixed name open: they come once more before the preview.
    expect(heading(c)).toBe('Rückfragen beantworten');
  });

  it('sends an own date together with "different people"', async () => {
    const { api, state } = contactApi(['phone', 'postal_code'], {
      questions: { joined_on: { count: 2, examples: [] } },
      duplicates: duplicatesOf({ line: 2, date: null }, { line: 3, date: null }),
    });
    const app = await toQuestions(api);
    const c = app.container;
    await setDate(c, COMMON, '2020-01-01');
    for (const line of [2, 3]) {
      await click(radio(c, `vos-import-row-${line}`, 'own'));
      await setDate(c, `vos-import-row-${line}-date`, '2021-01-01');
    }
    await click(chosen(c, 2));
    await next(c);
    expect(state.options.at(-1)?.rows).toEqual({ 2: { joined_on: '2021-01-01', distinct: true }, 3: { joined_on: '2021-01-01', distinct: true } });
  });

  it('names every step when only a part of them is in the register, and the way back', async () => {
    const { api } = contactApi(['phone', 'postal_code'], {
      questions: {},
      duplicates: duplicatesOf({ line: 2 }, { line: 3 }).map((d) => ({ ...d, open: false })),
      errors: [{ line: 2, field: '', code: 'namesake_in_register', cells: ['Max', 'Muster'] }],
      invalid: 1,
    });
    const app = await toQuestions(api);
    await next(app.container);
    const text = errorRows(app.container)[0]![2];
    expect(text).toContain('lass die Zeilen aller weg, die dort fehlen');
    expect(text).toContain('Bleiben mehrere, wähle wieder „Sind verschiedene Personen“');
    expect(text).toContain('Leg die Fehlenden nach dem Import unter Verwaltung → Personen an, oder gleich, wenn sonst nichts zu importieren ist');
    expect(app.container.querySelector('[data-import-errors-back]')).toBeTruthy();
  });
});

describe('many names of the register in the import preview', () => {
  const NAMES = Array.from({ length: 7 }, (_, i) => ({ line: i + 2, name: `Person ${i}`, joined_on: '2020-01-01', register_joined_on: '2019-01-01' }));

  it('imports only once the number is confirmed, and asks again for every new preview', async () => {
    stubWebAuthn();
    const { api } = contactApi(['phone', 'postal_code'], {
      questions: {},
      new: 7,
      invalid: 0,
      errors: [],
      name_warnings: NAMES,
      name_matches: 7,
      confirm_names: 7,
    });
    const imports: (string | null)[] = [];
    const plain = api.routes[`POST ${API}/members`]!;
    api.routes[`POST ${API}/members`] = (init?: RequestInit) => {
      imports.push((init?.body as FormData).get('confirm_names') as string | null);
      return plain(init);
    };
    const app = await toQuestions(api);
    const c = app.container;
    const box = () => c.querySelector<HTMLInputElement>('input[name="vos-import-confirm-names"]')!;
    expect(box().checked).toBe(false);
    expect(box().closest('label')?.textContent).toBe(
      'Ja, 7 Personen als neue Mitglieder anlegen, obwohl ihre Namen schon in der Mitgliederliste stehen.',
    );
    expect(c.querySelector('[data-import-confirm-names]')?.textContent).toContain('Trag deine Änderungen in die neue Datei ein und lies sie hier ein.');
    expect(button(c.querySelector('[data-import-confirm-names]')!, 'Zum Export').getAttribute('href')).toBe('/verwaltung/export?auswahl=kontaktdaten');
    expect(follows(box(), button(c, 'Importieren'))).toBe(true);

    await click(button(c, 'Importieren'));
    await flush();
    expect(imports).toEqual([]);
    expect(document.activeElement).toBe(box());
    expect(box().getAttribute('aria-invalid')).toBe('true');
    const described = box().getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)?.textContent);
    expect(described[0]).toContain('Setz hier das Häkchen');
    // Every attempt leads back to the checkbox.
    box().blur();
    await click(button(c, 'Importieren'));
    await flush();
    expect(document.activeElement).toBe(box());
    expect(imports).toEqual([]);

    await click(box());
    expect(box().getAttribute('aria-invalid')).toBeNull();
    // Back and forth is a new preview.
    await click(button(c, 'Zurück'));
    await next(c);
    expect(box().checked).toBe(false);
    await click(box());
    await click(button(c, 'Importieren'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(heading(c)).toBe('Import abgeschlossen');
    expect(imports.at(-1)).toBe('7');
  });

  it('shows five names and numbers and folds the rest', async () => {
    const { api } = contactApi(['phone', 'postal_code'], {
      questions: {},
      new: 7,
      invalid: 0,
      errors: [],
      name_warnings: NAMES,
      check_phones: NAMES.map((n) => ({ line: n.line, phone: `49 ${n.line}` })),
    });
    const app = await toQuestions(api);
    // Few enough for the core: nothing to confirm.
    expect(app.container.querySelector('[data-import-confirm-names]')).toBeNull();
    for (const part of ['name-warnings', 'phones']) {
      const box = app.container.querySelector(`[data-import-${part}]`)!;
      const details = box.querySelector('details')!;
      expect(details.open).toBe(false);
      expect(details.querySelector('summary')?.textContent).toBe('Alle 7 anzeigen');
      expect(box.querySelectorAll('li')).toHaveLength(7);
      expect(details.querySelectorAll('li')).toHaveLength(2);
    }
  });
});

describe('warnings in the import preview', () => {
  it('shows people with another joining date, damaged numbers and addresses in one cell before "Import"', async () => {
    const { api } = contactApi(['phone', 'postal_code'], {
      questions: {},
      new: 3,
      invalid: 0,
      errors: [],
      name_warnings: [{ line: 4, name: 'Max Muster', joined_on: '2020-01-01', register_joined_on: '2015-06-07' }],
      check_phones: [{ line: 3, phone: '49 371 000' }],
      number_hint: true,
      combined_address: 2,
    });
    const app = await toQuestions(api);
    const c = app.container;
    // Nothing to ask: one step less.
    expect(heading(c)).toBe('Vorschau prüfen');
    expect(progress(c)).toBe('Schritt 3 von 3');
    const names = c.querySelector('[data-import-name-warnings]')!;
    expect(names.querySelector('li')?.textContent).toMatch(/^Zeile 4: Max Muster, .*2020.*2015$/);
    expect(names.compareDocumentPosition(button(c, 'Importieren')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(c.querySelector('[data-import-phones] li')?.textContent).toBe('Zeile 3: 49 371 000');
    expect(c.querySelectorAll('[data-import-number-hint]')).toHaveLength(1);
    expect(c.querySelector('[data-import-combined]')?.textContent).toContain('In 2 Zeilen stehen Postleitzahl und Ort in einer Zelle.');
    // To correct the file there is a way to choose it again.
    expect(button(c, 'Andere Datei wählen').classList.contains('bg-primary')).toBe(false);
    await click(button(c, 'Zurück'));
    expect(heading(c)).toBe('Spalten zuordnen');
  });

  it('has a text for every code of contact data', async () => {
    const codes: [string, string, string][] = [
      ['member_number', 'taken', 'Diese Nummer hat schon ein anderes Mitglied.'],
      ['member_number', 'duplicate_in_file', 'Diese Mitgliedsnummer steht mehrmals in der Datei'],
      ['country', 'invalid', 'Dieses Land kennt VereinOS nicht.'],
      ['email', 'invalid', 'Keine gültige E-Mail-Adresse'],
      ['email', 'too_long', 'Höchstens 254 Zeichen.'],
      ['street', 'cell_too_long', 'Zelle länger als 200 Zeichen'],
      ['joined_on', 'before_birth', 'vor dem Geburtsdatum'],
      ['joined_on', 'birth_date_hidden', 'wer das Geburtsdatum sehen darf'],
      ['email', 'disabled', 'ausgeschaltet'],
    ];
    const errors = codes.map(([field, code], i) => ({ line: i + 2, field, code, cells: [] }));
    const { api } = contactApi(['phone', 'postal_code'], { questions: {}, errors, invalid: errors.length });
    const app = await toQuestions(api);
    const texts = errorRows(app.container).map((r) => r[2]);
    expect(texts).toHaveLength(codes.length);
    codes.forEach(([, , text], i) => expect(texts[i]).toContain(text));
  });
});
