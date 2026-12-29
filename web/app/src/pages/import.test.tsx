import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { listPath, startMapping, type ListInfo } from '@/lib/list-import';
import { deskBody } from '@/test/desk';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, settingsButton, stubApi, unmountAll } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

const API = '/api/v1/club-import';
const DOGS = `${API}/lists/hunde/dogs`;
const PREVIEW = `POST ${DOGS}/preview`;
const SAVE = `POST ${DOGS}`;
const RIGHT = 'hunde.verwalten';
const HEADER = ['Chip', 'Vorname', 'Nachname', 'Notiz', 'Farbe'];
const MAPPING = { chip: 'Chip', 'holder.given_name': 'Vorname', 'holder.family_name': 'Nachname', note: 'Notiz' };

type Json = Record<string, unknown>;

const names = (de: string) => ({ de, en: `${de} (en)` });

function dogs(over: Json = {}): Json {
  return {
    module: 'hunde',
    module_name: names('Rettungshunde'),
    kind: 'dogs',
    name: names('Hunde'),
    right: RIGHT,
    after: [],
    unique: ['chip'],
    blocked: [],
    fields: [
      { key: 'chip', name: names('Chip'), description: names('Die Nummer im Heimtierausweis.'), type: 'text', required: true, max_length: 15, targets: ['chip'] },
      { key: 'holder', name: names('Halter'), type: 'member', required: true, targets: ['holder.number', 'holder.name', 'holder.given_name', 'holder.family_name'] },
      { key: 'born', name: names('Geboren'), type: 'date', required: false, targets: ['born'] },
      { key: 'note', name: names('Notiz'), type: 'text', required: false, max_length: 200, targets: ['note'] },
    ],
    members: { can_consent: false, consent: 'given', numbers: true, visible: true },
    ...over,
  };
}

const proofs = (over: Json = {}) =>
  dogs({ kind: 'proofs', name: names('Nachweise'), after: ['dogs'], members: undefined, fields: [dogs().fields as Json[]].flat().slice(0, 1), ...over });

function describedBody(over: Json = {}) {
  return {
    format: 'csv',
    sheets: [],
    sheet: 0,
    sep: ';',
    header: HEADER,
    mapping: MAPPING,
    missing: [],
    rows: 2,
    checked: false,
    new: 0,
    existing: 0,
    failed: 0,
    errors: [],
    warnings: [],
    sample: [{ line: 2, cells: ['111', 'Erika', 'Muster', 'brav', 'rot'], members: {} }],
    state: '',
    digest: '',
    ...over,
  };
}

const checkedBody = (over: Json = {}) =>
  describedBody({
    checked: true,
    new: 2,
    sample: [{ line: 2, cells: ['111', 'Erika', 'Muster', 'brav', 'rot'], members: { holder: 'Erika Muster' } }],
    state: 'state-0123456789',
    digest: 'd1',
    ...over,
  });

const error = (code: string, status: number) => () => jsonResponse({ error: code }, status);

/** The API with one list; forms are the uploads by route, in their order. */
function listApi({ lists = [dogs()], stored = null as unknown, check = [() => jsonResponse(checkedBody())], save = [() => jsonResponse({ created: 2, existing: 0 })] as (() => Response | Promise<Response>)[] } = {}) {
  const state = { lists, uploads: [] as { path: string; form: FormData }[], puts: [] as Json[], deletes: 0 };
  let checks = 0;
  let saves = 0;
  const next = (all: (() => Response | Promise<Response>)[], i: number) => all[Math.min(i, all.length - 1)]!();
  const routes: Record<string, (init?: RequestInit) => Response | Promise<Response>> = {
    [`GET ${API}/access`]: () => jsonResponse({ lists: state.lists.length > 0 }),
    [`GET ${API}/lists`]: () => jsonResponse({ lists: state.lists }),
    [`GET ${API}/wizard`]: () => jsonResponse(null),
    [`GET ${DOGS}/wizard`]: () => jsonResponse(stored),
    [`GET ${API}/lists/hunde/proofs/wizard`]: () => jsonResponse(null),
    [`PUT ${DOGS}/wizard`]: (init) => {
      state.puts.push(JSON.parse(String(init?.body)) as Json);
      return jsonResponse({});
    },
    [`DELETE ${DOGS}/wizard`]: () => {
      state.deletes++;
      return new Response(null, { status: 204 });
    },
    [PREVIEW]: (init) => {
      const form = init?.body as FormData;
      state.uploads.push({ path: 'preview', form });
      if (form.get('mapping') === null) return jsonResponse(describedBody({ sheets: form.get('sheet') === null ? [] : ['Eins', 'Zwei'], sheet: Number(form.get('sheet') ?? 0) }));
      return next(check, checks++);
    },
    [SAVE]: (init) => {
      state.uploads.push({ path: 'save', form: init?.body as FormData });
      return next(save, saves++);
    },
    'GET /api/v1/desk': () => jsonResponse(deskBody({ active: ['wizards'], sections: { today: [], new: [], tiles: [], wizards: [] } })),
  };
  return { state, routes };
}

const stub = (api: Pick<ReturnType<typeof listApi>, 'routes'>, ...rights: string[]) =>
  stubApi({ rights: rightsOnly(...(rights.length > 0 ? rights : [RIGHT])), routes: api.routes });

function button(root: ParentNode, text: string): HTMLElement {
  const b = [...root.querySelectorAll<HTMLElement>('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${root.textContent}`);
  return b;
}
const has = (root: ParentNode, text: string) => [...root.querySelectorAll('button, a')].some((e) => e.textContent?.trim() === text);
const heading = (c: HTMLElement) => c.querySelector('h1')?.textContent;
const message = (c: HTMLElement) => c.querySelector('[data-import-message]')?.textContent;
const SEND = 'An „Rettungshunde“ schicken und prüfen';

async function press(root: ParentNode, text: string) {
  await click(button(root, text));
  await flush();
  await flush();
}

async function chooseFile(root: Element, name = 'hunde.csv') {
  const input = root.querySelector<HTMLInputElement>('main input[type="file"]')!;
  await act(async () => {
    Object.defineProperty(input, 'files', { value: [new File(['x'], name)], configurable: true });
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function select(root: Element, name: string, value: string) {
  const el = root.querySelector<HTMLSelectElement>(`select[name="${name}"]`)!;
  await act(async () => {
    el.value = value;
    el.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
}

async function open(api: ReturnType<typeof listApi>, ...rights: string[]) {
  stub(api, ...rights);
  const app = await renderApp({ path: listPath('hunde', 'dogs') });
  await flush();
  await flush();
  return app.container;
}

/** Up to "what goes out". */
async function toOut(api: ReturnType<typeof listApi>, name?: string) {
  const c = await open(api);
  await chooseFile(c, name);
  await press(c, 'Weiter');
  await press(c, 'Weiter');
  return c;
}

async function toPreview(api: ReturnType<typeof listApi>) {
  const c = await toOut(api);
  await press(c, SEND);
  return c;
}

const uploads = (api: ReturnType<typeof listApi>) => api.state.uploads.map((u) => `${u.path}${u.form.get('mapping') === null ? '' : ' mapping'}`);

describe('import page: what to import', () => {
  it('opens the member import at once without lists', async () => {
    const mock = stub(listApi({ lists: [] }), 'core.members.read', 'core.members.write');
    const app = await renderApp({ path: '/verwaltung/import' });
    await flush();
    await flush();
    expect(app.container.querySelector('[data-import-wizard]')).toBeTruthy();
    expect(calls(mock)).not.toContain(`GET ${API}/lists`);
  });

  it('asks for whoever may do both, and leads to each', async () => {
    stub(listApi({ lists: [dogs(), proofs()] }), 'core.members.read', 'core.members.write', RIGHT);
    const app = await renderApp({ path: '/verwaltung/import' });
    await flush();
    await flush();
    expect(heading(app.container)).toBe('Was willst du einlesen?');
    expect([...app.container.querySelectorAll('main h2')].map((h) => h.textContent)).toEqual(['Mitglieder', 'Hunde', 'Nachweise']);
    await click(app.container.querySelector('[data-import-members]'));
    await flush();
    await flush();
    expect(app.container.querySelector('[data-import-wizard]')).toBeTruthy();
  });

  it('with the right of one list opens tile, menu and that list without a question, and no member import', async () => {
    const api = listApi();
    const mock = stub(api);
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    await flush();
    expect([...app.container.querySelectorAll<HTMLAnchorElement>('main ul a')].map((a) => a.getAttribute('href'))).toEqual(['/verwaltung/import']);
    await click(app.container.querySelector('main ul a'));
    await flush();
    await flush();
    expect(app.container.querySelector('[data-list-wizard="hunde/dogs"]')).toBeTruthy();
    expect(heading(app.container)).toBe('Datei wählen');
    expect(calls(mock).filter((x) => x === `GET ${API}/access`)).toHaveLength(1);
    await click(settingsButton(app.container));
    expect(app.container.querySelector('[role="dialog"]')?.textContent).toContain('Verwaltung');
    unmountAll();

    stub(api);
    const direct = await renderApp({ path: '/verwaltung/import?liste=mitglieder' });
    await flush();
    await flush();
    expectForbidden(direct.container);
  });

  it('is closed without the right of a list, or when nobody can tell', async () => {
    for (const access of [() => jsonResponse({ lists: false }), error('internal', 500)]) {
      const api = listApi();
      api.routes[`GET ${API}/access`] = access;
      stub(api, 'kasse.lesen');
      for (const path of ['/verwaltung/import', '/verwaltung']) {
        const app = await renderApp({ path });
        await flush();
        await flush();
        expectForbidden(app.container);
        unmountAll();
      }
    }
  });

  it('says that it waits, that the lists cannot be loaded and that a list is gone', async () => {
    const api = listApi();
    let answer = (_: Response) => {};
    api.routes[`GET ${API}/lists`] = () => new Promise((resolve) => (answer = resolve));
    const c = await open(api);
    expect(c.querySelector('[data-import-waiting]')?.textContent).toContain('bis zu 15 Sekunden');
    await act(async () => answer(jsonResponse({ error: 'internal' }, 500)));
    await flush();
    expect(c.querySelector('[role="alert"]')?.textContent).toContain('lassen sich gerade nicht laden');
    api.routes[`GET ${API}/lists`] = () => jsonResponse({ lists: [] });
    await press(c, 'Erneut versuchen');
    expect(c.querySelector('[data-import-gone]')?.textContent).toContain('Vielleicht läuft das Modul nicht');
  });
});

describe('list wizard: before the file', () => {
  it('offers the template and says what is best imported first', async () => {
    const api = listApi({ lists: [dogs(), proofs()] });
    stub(api);
    const app = await renderApp({ path: listPath('hunde', 'proofs') });
    await flush();
    await flush();
    expect(app.container.querySelector('[data-import-after]')?.textContent).toBe('Lies am besten zuerst „Hunde“ ein.');
    expect(app.container.querySelector('[data-import-template]')?.getAttribute('href')).toBe(`${API}/lists/hunde/proofs/template?lang=de`);
  });

  it('names what is missing and who can help, sends no file, and "Later" and "Not now" still work', async () => {
    const api = listApi({
      lists: [dogs({ blocked: [{ reason: 'members_read_missing', right: 'core.roles.write' }, { reason: 'consent_missing', right: 'core.modules.manage' }], members: { can_consent: false, consent: 'missing', numbers: true, visible: null } })],
    });
    const c = await open(api);
    const box = c.querySelector('[data-import-blocked]')!;
    expect(box.textContent).toContain('Dir fehlt das Recht, Mitglieder zu sehen.');
    expect(box.textContent).toContain('eine Person, die bei euch Module verwaltet');
    expect(box.textContent).toContain('War das schon erlaubt?');
    expect(box.querySelector('button')).toBeNull();
    await chooseFile(c);
    await press(c, 'Weiter');
    expect(message(c)).toContain('Es fehlt noch etwas');
    expect(api.state.uploads).toEqual([]);
    for (const b of ['Zurück', 'Weiter', 'Später', 'Jetzt nicht']) expect(has(c, b), b).toBe(true);
    await press(c, 'Später');
    expect(api.state.puts).toEqual([{ step: 0, sep: '', sheet: 0, mapping: {} }]);
  });

  it('says that members come first when none is visible', async () => {
    const lists = [dogs({ members: { can_consent: false, consent: 'given', numbers: true, visible: false } })];
    const c = await open(listApi({ lists }));
    expect(c.querySelector('[data-import-no-members]')?.textContent).toContain('Bitte die Person, die eure Mitgliederliste pflegt');
    unmountAll();
    const both = await open(listApi({ lists }), RIGHT, 'core.members.read', 'core.members.write');
    expect(both.querySelector('[data-import-no-members]')?.textContent).toContain('Lies zuerst die Mitglieder ein.');
    expect(both.querySelector('[data-import-no-members] a')?.getAttribute('href')).toBe('/verwaltung/import?liste=mitglieder');
  });
});

describe('list wizard: what goes out', () => {
  it('sends no mapping before "send and check", also after another file and going back', async () => {
    const api = listApi();
    const c = await toOut(api);
    expect(heading(c)).toBe('Das geht hinaus');
    expect(uploads(api)).toEqual(['preview']);
    await press(c, 'Zurück');
    await press(c, 'Zurück');
    await chooseFile(c, 'andere.csv');
    await press(c, 'Weiter');
    await press(c, 'Weiter');
    expect(uploads(api)).toEqual(['preview', 'preview']);
    await press(c, SEND);
    expect(uploads(api)).toEqual(['preview', 'preview', 'preview mapping']);
    expect(JSON.parse(String(api.state.uploads[2]!.form.get('mapping')))).toEqual(MAPPING);

    // Another mapping after the preview leads back through the same step.
    await press(c, 'Zurück');
    await press(c, 'Zurück');
    await select(c, 'vos-import-map-note', '');
    await press(c, 'Weiter');
    expect(heading(c)).toBe('Das geht hinaus');
    expect(c.querySelector('[data-import-out-column="Notiz"]')).toBeNull();
    expect(uploads(api)).toHaveLength(3);
  });

  it('applies the columns remembered by "Later" without sending them', async () => {
    const api = listApi({ stored: { step: 3, sep: ';', sheet: 0, mapping: { chip: 'Farbe', 'holder.given_name': 'Vorname', 'holder.family_name': 'Nachname' } } });
    const c = await toOut(api);
    expect(uploads(api)).toEqual(['preview']);
    expect(api.state.uploads[0]!.form.get('sep')).toBe(';');
    expect([...c.querySelectorAll('[data-import-out-column]')].map((e) => e.getAttribute('data-import-out-column'))).toEqual(['Vorname', 'Nachname', 'Farbe']);
  });

  it('sends no mapping for another sheet', async () => {
    const api = listApi();
    const c = await open(api);
    await chooseFile(c, 'hunde.xlsx');
    await press(c, 'Weiter');
    await select(c, 'vos-import-sheet', '1');
    await press(c, 'Weiter');
    expect(heading(c)).toBe('Das geht hinaus');
    expect(uploads(api)).toEqual(['preview', 'preview']);
    expect(api.state.uploads.map((u) => u.form.get('sheet'))).toEqual(['0', '1']);
  });

  it('names exactly the mapped columns and marks the text columns', async () => {
    const c = await toOut(listApi());
    const out = c.querySelector('[data-import-out]')!;
    expect([...out.querySelectorAll('[data-import-out-column]')].map((e) => [e.getAttribute('data-import-out-column'), e.querySelector('[data-import-out-text]') !== null])).toEqual([
      ['Chip', true],
      ['Vorname', false],
      ['Nachname', false],
      ['Notiz', true],
    ]);
    expect(out.querySelector('[data-import-out-warning]')?.textContent).toContain(
      'Diese Spalten gehen so hinaus, wie sie in der Tabelle stehen. Darin dürfen keine Angaben zu Einsätzen oder gesuchten Personen stehen.',
    );
    expect(out.querySelector('[data-import-out-column="Vorname"]')?.textContent).toBe('Spalte „Vorname“ für das Feld „Halter“Nur eine Kennung, weder Name noch Mitgliedsnummer.');
    expect(out.textContent).toContain('die Nummern der Zeilen, deine eigene Kennung und deine Rechte in diesem Modul');
    expect([...c.querySelectorAll('[data-import-stays] li')].map((e) => e.textContent)).toEqual(['Farbe']);
  });

  it('leaves out the reminder without a text column', async () => {
    const lists = [dogs({ fields: (dogs().fields as Json[]).slice(1, 3) })];
    const c = await toOut(listApi({ lists }));
    expect(c.querySelectorAll('[data-import-out-column]')).toHaveLength(2);
    expect(c.querySelector('[data-import-out-warning]')).toBeNull();
  });
});

describe('list wizard: columns', () => {
  it('stops at a mapping the core would refuse', async () => {
    const api = listApi();
    const c = await open(api);
    await chooseFile(c);
    await press(c, 'Weiter');
    expect(c.querySelector('label[for="vos-import-map-holder.given_name"]')?.textContent).toBe('Halter: Vorname');
    expect(c.textContent).toContain('Die Nummer im Heimtierausweis.');
    for (const [set, want] of [
      [{ 'holder.family_name': '' }, 'Für „Halter“ fehlt noch die Spalte mit dem Nachnamen.'],
      [{ 'holder.given_name': '' }, 'Wähle für „Halter“ die Spalte mit der Mitgliedsnummer, die Spalten mit Vorname und Nachname oder die mit dem ganzen Namen.'],
      [{ 'holder.name': 'Farbe', 'holder.family_name': 'Nachname' }, 'Wähle für „Halter“ entweder den ganzen Namen oder Vorname und Nachname, nicht beides.'],
      [{ 'holder.family_name': '', chip: '' }, 'Wähle eine Spalte für „Chip“.'],
      [{ chip: 'Farbe' }, 'Jede Spalte passt nur zu einem Feld.'],
    ] as const) {
      for (const [k, v] of Object.entries(set)) await select(c, `vos-import-map-${k}`, v);
      await press(c, 'Weiter');
      expect(message(c)).toBe(want);
      expect(heading(c)).toBe('Spalten zuordnen');
    }
    // "Later" keeps a column once: the core refuses it twice.
    await press(c, 'Später');
    expect((api.state.puts[0] as { mapping: Json }).mapping).toEqual({ note: 'Notiz', 'holder.name': 'Farbe' });
  });

  it('offers no membership number while the club has none', async () => {
    const c = await open(listApi({ lists: [dogs({ members: { can_consent: false, consent: 'given', numbers: false, visible: true } })] }));
    await chooseFile(c);
    await press(c, 'Weiter');
    expect(c.querySelector('select[name="vos-import-map-holder.number"]')).toBeNull();
  });

  it('completes what fits of a remembered mapping by the suggestion', () => {
    const list = { fields: [
      { key: 'chip', type: 'text', targets: ['chip'] },
      { key: 'holder', type: 'member', targets: ['holder.number', 'holder.name', 'holder.given_name', 'holder.family_name'] },
    ], members: { numbers: true } } as unknown as ListInfo;
    const p = { header: HEADER, mapping: { ...MAPPING } } as unknown as Parameters<typeof startMapping>[2];
    expect(startMapping(list, {}, p)).toEqual({ chip: 'Chip', 'holder.given_name': 'Vorname', 'holder.family_name': 'Nachname' });
    expect(startMapping(list, { chip: 'Farbe' }, p)).toEqual({ chip: 'Farbe' });
    expect(startMapping(list, { chip: 'Weg', 'holder.name': 'Nachname', gone: 'Chip' }, p)).toEqual({ chip: 'Chip', 'holder.name': 'Nachname' });
  });
});

describe('list wizard: preview', () => {
  it('shows counts, errors with what to do, hints and the member found', async () => {
    const row = (line: number, field: string, code: string, value = '', message?: Json) => ({ line, field, code, value, message });
    const c = await toPreview(
      listApi({
        check: [
          () =>
            jsonResponse(
              checkedBody({
                new: 1,
                existing: 1,
                failed: 9,
                digest: '',
                state: '',
                errors: [
                  row(3, 'holder.number', 'member_not_found', '12'),
                  row(4, 'holder.number', 'member_not_found', 'A-12'),
                  row(5, 'holder', 'member_not_found', 'Eva Muster'),
                  row(6, 'holder', 'member_ambiguous', 'Max Muster'),
                  row(7, 'holder.given_name', 'required'),
                  row(8, 'holder', 'required'),
                  row(9, 'born', 'invalid_date', '31.02.2024'),
                  row(10, 'chip', 'too_long', 'x'),
                  row(11, '', 'duplicate_row'),
                  row(12, 'chip', 'module', 'x', { de: 'Dieser Chip gehört <b>niemandem</b>.' }),
                  row(13, 'chip', 'something_new', 'x'),
                  row(14, 'chip', 'required'),
                ],
                warnings: [row(2, 'holder', 'name_differs', 'Max Muster')],
              }),
            ),
        ],
      }),
    );
    expect(c.querySelector('[data-import-summary]')?.textContent).toBe('2 Zeilen: 1 neu, 1 bereits vorhanden, 9 mit Fehlern');
    expect([...c.querySelectorAll('[data-import-errors] li')].map((e) => e.textContent)).toEqual([
      'Zeile 3, Halter: Mitgliedsnummer 12 nicht gefunden. Steht sie in eurer Mitgliederliste mit Nullen davor, etwa 0012? Excel lässt sie weg. Trage sie als Text ein oder ordne statt der Nummer den Namen zu.',
      'Zeile 4, Halter: Mitgliedsnummer A-12 nicht gefunden. Vergleiche sie mit eurer Mitgliederliste oder ordne statt der Nummer den Namen zu.',
      'Zeile 5, Halter: „Eva Muster“ nicht gefunden. Schreib den Namen genau wie in eurer Mitgliederliste. Ausgetretene Mitglieder und solche, die du nicht sehen darfst, findet der Import nicht.',
      'Zeile 6, Halter: „Max Muster“ gibt es in eurer Mitgliederliste mehrmals. Trage in dieser Zeile die Mitgliedsnummer ein oder lass die Zeile weg.',
      'Zeile 7, Halter: Der Vorname fehlt. Trage ihn in der Tabelle ein.',
      'Zeile 8, Halter: Hier fehlt das Mitglied. Trage die Mitgliedsnummer oder den Namen ein.',
      'Zeile 9, Geboren: „31.02.2024“ ist kein Datum. Schreib es wie 01.03.2024 oder 2024-03-01.',
      'Zeile 10, Chip: Der Text ist zu lang. Kürze ihn auf höchstens 15 Zeichen.',
      'Zeile 11: Das steht weiter oben schon einmal. Lösche eine der beiden Zeilen.',
      'Zeile 12, Chip: „Rettungshunde“ meldet: Dieser Chip gehört <b>niemandem</b>.',
      'Zeile 13, Chip: Mit dieser Zeile stimmt etwas nicht. Vergleiche sie mit den anderen Zeilen.',
      'Zeile 14, Chip: Hier fehlt etwas. Trage es in der Tabelle ein.',
    ]);
    expect(c.querySelector('[data-import-warnings]')?.textContent).toContain('Es gilt die Nummer.');
    expect([...c.querySelectorAll('[data-import-sample] tbody td')].map((e) => e.textContent)).toEqual(['2', '111', 'Erika Muster', 'brav']);
    expect(has(c, 'Einlesen')).toBe(false);
    expect(has(c, 'Andere Datei wählen')).toBe(true);
  });

  it('offers no import when everything is there', async () => {
    const c = await toPreview(listApi({ check: [() => jsonResponse(checkedBody({ new: 0, existing: 2 }))] }));
    expect(c.textContent).toContain('Alles ist schon da.');
    expect(has(c, 'Einlesen')).toBe(false);
  });

  it('imports after a fresh confirmation', async () => {
    stubWebAuthn();
    let confirmed = false;
    const api = listApi({ save: [() => (confirmed ? jsonResponse({ created: 2, existing: 1 }) : jsonResponse({ error: 'reauth_required' }, 403))] });
    api.routes['POST /api/v1/auth/reauth/begin'] = () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } });
    api.routes['POST /api/v1/auth/reauth/finish'] = () => {
      confirmed = true;
      return jsonResponse({});
    };
    const c = await toPreview(api);
    await press(c, 'Einlesen');
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain('Dieser Import legt 2 Einträge in „Rettungshunde“ an.');
    await press(dialog, 'Mit Passkey bestätigen');
    await flush();
    expect(c.querySelector('[data-import-result] [role="status"]')?.textContent).toBe('2 Einträge in „Rettungshunde“ angelegt. 1 war schon da.');
    const form = api.state.uploads.at(-1)!.form;
    expect([form.get('digest'), form.get('state'), JSON.parse(String(form.get('mapping')))]).toEqual(['d1', 'state-0123456789', MAPPING]);
  });
});

describe('list wizard: answers of the save', () => {
  const saves = (api: ReturnType<typeof listApi>) => uploads(api).filter((u) => u.startsWith('save')).length;

  it.each([
    ['unclear', error('unclear', 504)],
    ['a broken connection', () => Promise.reject(new TypeError('failed to fetch'))],
    ['a proxy without an answer of the core', () => new Response('<html>', { status: 502 })],
    ['an answer cut off', () => new Response('{"crea', { status: 200 })],
  ])('after %s saves nothing again by itself and checks again only on request', async (_, answer) => {
    const api = listApi({ save: [answer], check: [() => jsonResponse(checkedBody()), () => jsonResponse(checkedBody({ new: 0, existing: 2 }))] });
    const c = await toPreview(api);
    await press(c, 'Einlesen');
    expect(heading(c)).toBe('Unklar, ob gespeichert');
    expect(document.activeElement?.tagName).toBe('H1');
    expect(c.querySelector('[data-import-intro]')?.textContent).toBe('Wir wissen nicht, ob alles gespeichert ist. Warte eine Minute und prüfe neu. Doppelt angelegt wird nichts.');
    expect(has(c, 'Einlesen')).toBe(false);
    expect(uploads(api)).toEqual(['preview', 'preview mapping', 'save mapping']);
    await press(c, 'Neu prüfen');
    expect(c.querySelector('[data-import-result]')?.textContent).toContain('Alles ist schon da.');
    expect(saves(api)).toBe(1);
    expect(api.state.deletes).toBe(1);
  });

  it('after unclear says when nothing was saved, and a failed check stays unclear', async () => {
    const api = listApi({
      save: [error('unclear', 504)],
      check: [() => jsonResponse(checkedBody()), error('module_unavailable', 502), () => jsonResponse(checkedBody())],
    });
    const c = await toPreview(api);
    await press(c, 'Einlesen');
    await press(c, 'Neu prüfen');
    expect(heading(c)).toBe('Unklar, ob gespeichert');
    expect(message(c)).toContain('antwortet nicht');
    await press(c, 'Neu prüfen');
    expect(c.querySelector('[data-import-recheck]')?.textContent).toBe('Es wurde nichts gespeichert, du kannst noch einmal einlesen.');
    expect(has(c, 'Einlesen')).toBe(true);
    expect(saves(api)).toBe(1);
  });

  it.each([
    ['busy', 409, 'Warte eine Minute und klick noch einmal.'],
    ['module_unavailable', 502, 'Es wurde nichts gespeichert. Versuch es in ein paar Minuten noch einmal.'],
    ['too_large_for_module', 422, 'Teile die Tabelle in zwei Dateien'],
    ['not_found', 404, 'Vielleicht läuft „Rettungshunde“ nicht.'],
  ])('%s stays at the preview with the next step', async (code, status, want) => {
    const api = listApi({ save: [error(code, status)] });
    const c = await toPreview(api);
    await press(c, 'Einlesen');
    expect(message(c)).toContain(want);
    expect(has(c, 'Einlesen')).toBe(true);
    expect(uploads(api)).toEqual(['preview', 'preview mapping', 'save mapping']);
  });

  it('changed leads back to what goes out and sends nothing', async () => {
    const api = listApi({ save: [error('changed', 409)] });
    const c = await toPreview(api);
    await press(c, 'Einlesen');
    expect(heading(c)).toBe('Das geht hinaus');
    expect(message(c)).toContain('Seit der Prüfung hat sich etwas geändert');
    expect(uploads(api)).toEqual(['preview', 'preview mapping', 'save mapping']);
  });

  it('changed with other fields, and a consent that no longer counts, start at the file again', async () => {
    const api = listApi({ save: [error('changed', 409)] });
    const c = await toPreview(api);
    api.state.lists = [dogs({ fields: (dogs().fields as Json[]).slice(0, 2) })];
    await press(c, 'Einlesen');
    expect(heading(c)).toBe('Datei wählen');
    unmountAll();

    const gone = listApi({ check: [error('consent_missing', 409)] });
    const d = await toOut(gone);
    gone.state.lists = [dogs({ blocked: [{ reason: 'consent_missing', right: 'core.modules.manage' }], members: { can_consent: false, consent: 'changed', numbers: true, visible: true } })];
    await press(d, SEND);
    expect(heading(d)).toBe('Datei wählen');
    expect(message(d)).toContain('Die Erlaubnis für diese Liste gilt gerade nicht.');
    expect(d.querySelector('[data-import-blocked]')?.textContent).toContain('Die Liste hat sich geändert, bitte lies den Text noch einmal.');
  });
});

describe('list wizard: consent', () => {
  const module = (over: Json = {}) => ({
    id: 'hunde',
    name: names('Rettungshunde'),
    version: '1',
    managed: true,
    installed_at: null,
    state: 'running',
    sign_in: true,
    disturbed: false,
    resources: null,
    publisher: 'acme',
    origin: 'publisher',
    import_consents: [{ kind: 'dogs', name: names('Hunde'), right: RIGHT, fields: [{ key: 'holder', name: names('Halter'), type: 'member' }], shown_sha256: 'a'.repeat(64), state: 'missing', granted_at: '' }],
    ...over,
  });

  it('whoever may consent does it in the wizard and goes on', async () => {
    const api = listApi({ lists: [dogs({ blocked: [{ reason: 'consent_missing', right: 'core.modules.manage' }], members: { can_consent: true, consent: 'missing', numbers: true, visible: true } })] });
    const bodies: Json[] = [];
    api.routes['GET /api/v1/modules'] = () => jsonResponse({ supervisor: 'ok', modules: [module()] });
    api.routes['PUT /api/v1/modules/hunde/import-consents/dogs'] = (init) => {
      bodies.push(JSON.parse(String(init?.body)) as Json);
      api.state.lists = [dogs()];
      return new Response(null, { status: 204 });
    };
    const c = await open(api, RIGHT, 'core.modules.manage');
    await press(c, 'Lesen und erlauben');
    const dialog = document.querySelector('dialog[open]')!;
    await press(dialog, 'Erlauben');
    expect(bodies).toEqual([]);
    await click(dialog.querySelector('[data-import-consent-check]'));
    await press(dialog, 'Erlauben');
    await flush();
    expect(bodies).toEqual([{ publisher: 'acme', origin: 'publisher', shown_sha256: 'a'.repeat(64) }]);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(c.querySelector('[data-import-blocked]')).toBeNull();
    expect(c.querySelector('[data-import-note]')?.textContent).toBe('Erlaubt. Die Liste „Hunde“ lässt sich jetzt einlesen.');
    expect(document.activeElement).toBe(c.querySelector('[data-import-note]'));
  });
});

describe('desk card of a list', () => {
  it('"Not now" forgets the state of that list only', async () => {
    const api = listApi();
    const card = { source: 'core.import', id: 'list-0123456789abcdef', title: { byLang: { de: 'Liste „Hunde“ einlesen' } }, url: listPath('hunde', 'dogs'), step: { done: 2, total: 4 } };
    api.routes['GET /api/v1/desk'] = () => jsonResponse(deskBody({ active: ['wizards'], sections: { today: [], new: [], tiles: [], wizards: [card] } }));
    const mock = stub(api);
    const app = await renderApp({ path: '/' });
    await flush();
    await flush();
    const el = app.container.querySelector('article[data-source="core.import"]')!;
    expect(button(el, 'Weiter').getAttribute('href')).toBe('/verwaltung/import?modul=hunde&liste=dogs');
    await press(el, 'Jetzt nicht');
    expect(calls(mock).filter((x) => x.startsWith('DELETE'))).toEqual([`DELETE ${DOGS}/wizard`]);
    expect(app.container.querySelector('article[data-source="core.import"]')).toBeNull();
  });
});
