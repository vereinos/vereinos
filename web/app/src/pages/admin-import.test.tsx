import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { IMPORT_PATH, parseChoice, type ImportChoice } from '@/lib/club-import';
import { MEMBERS_PATH } from '@/lib/members';
import { deskBody } from '@/test/desk';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';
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
  const routes = {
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
    expect(app.container.querySelector<HTMLInputElement>('input[type="file"]')?.accept).toBe('.csv,text/csv');
    expect(app.container.querySelector<HTMLInputElement>('input[name="vos-import-sep"]:checked')?.value).toBe('auto');
    for (const label of ['Weiter', 'Später', 'Jetzt nicht']) expect(button(app.container, label)).toBeTruthy();

    await chooseFile(app.container, csv());
    expect(app.container.querySelector('[data-import-file]')?.textContent).toBe('Gewählt: mitglieder.csv');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews).toEqual([{ sep: null, mapping: null, digest: null, file: 'mitglieder.csv' }]);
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

  it('needs a CSV file', async () => {
    const api = importApi();
    stub(api);
    const app = await renderApp({ path: IMPORT_PATH });
    await flush();
    await click(button(app.container, 'Weiter'));
    expect(app.text()).toContain('Wähle eine CSV-Datei.');
    await chooseFile(app.container, new File(['x'], 'mitglieder.xlsx'));
    expect(app.text()).toContain('Nur CSV-Dateien (.csv) lassen sich importieren.');
    const input = app.container.querySelector('input[type="file"]')!;
    expect(input.getAttribute('aria-invalid')).toBe('true');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews).toHaveLength(0);
    expect(heading(app.container)).toBe('Datei wählen');
  });

  it('needs a column for every required field, each column once', async () => {
    const app = await toMapping(importApi());
    await select(app.container, 'joined_on', '');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(heading(app.container)).toBe('Spalten zuordnen');
    expect(message(app.container)).toBe('Wähle eine Spalte für Vorname, Nachname und Eintrittsdatum.');
    expect(app.container.querySelector('select[name="vos-import-map-joined_on"]')?.getAttribute('aria-invalid')).toBe('true');
    await select(app.container, 'joined_on', 'Vorname');
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(message(app.container)).toBe('Jede Spalte passt nur zu einem Feld.');
    await select(app.container, 'joined_on', 'Eintritt');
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
    const rows = [...app.container.querySelectorAll('[data-import-errors] tbody tr')].map((tr) =>
      [...tr.querySelectorAll('td')].map((td) => td.textContent),
    );
    expect(rows).toEqual([
      ['3', 'Eintritt', 'Kein gültiges Datum (2024-03-01 oder 01.03.2024)Max · Muster · 31.02.2024'],
      ['5', 'ganze Zeile', 'Diese Person steht mehrmals in der DateiErika · Muster · 01.02.2020'],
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
    expect(api.state.imports).toEqual([{ sep: null, mapping: SUGGESTED, digest: `d-${JSON.stringify(SUGGESTED).length}`, file: 'mitglieder.csv' }]);
    expect(heading(app.container)).toBe('Import abgeschlossen');
    expect(app.container.querySelector('[data-import-result] [role="status"]')?.textContent).toBe(
      '2 Mitglieder angelegt. 1 bereits vorhandenes übersprungen.',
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
  });

  it('"Later" stores separator and mapping without the file; "Continue" asks for the file again and keeps the mapping', async () => {
    const api = importApi();
    const app = await toMapping(api);
    await select(app.container, 'left_on', 'Bemerkung');
    await click(button(app.container, 'Später'));
    await flush();
    const stored = { step: 1, sep: '', mapping: { ...SUGGESTED, left_on: 'Bemerkung' } };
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
    expect(app.text()).toContain('Wähle die Datei noch einmal. Trennzeichen und Zuordnung sind gespeichert, die Datei nicht.');
    await chooseFile(app.container, csv());
    await click(button(app.container, 'Weiter'));
    await flush();
    expect(api.state.previews.at(-1)?.mapping).toEqual(stored.mapping);
    expect(app.container.querySelector<HTMLSelectElement>('select[name="vos-import-map-left_on"]')?.value).toBe('Bemerkung');
  });

  it('falls back to the suggestion when the stored mapping does not fit the new file', async () => {
    const api = importApi({ step: 2, sep: ';', mapping: { given_name: 'First name' } });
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
    const api = importApi({ step: 1, sep: '', mapping: SUGGESTED });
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
    const api = importApi({ step: 0, sep: '', mapping: {} });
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
    const c: ImportChoice = { step: 1, sep: '\t', mapping: { given_name: 'Vorname' } };
    expect(parseChoice(c)).toEqual(c);
    for (const bad of [
      null,
      [],
      { ...c, step: 3 },
      { ...c, sep: '|' },
      { ...c, mapping: null },
      { ...c, mapping: { id: 'ID' } },
      { ...c, mapping: { given_name: '' } },
      { ...c, mapping: { given_name: 'x'.repeat(101) } },
    ]) {
      expect(parseChoice(bad)).toBeNull();
    }
  });
});
