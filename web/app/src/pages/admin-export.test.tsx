import { describe, expect, it, vi } from 'vitest';
import {
  defaultChoice,
  downloadUrl,
  EXPORT_PATH,
  exportLang,
  exportQuery,
  localName,
  parseChoice,
  withKind,
  withRequiredColumns,
  type ExportChoice,
  type KindSpec,
} from '@/lib/club-export';
import { goTo } from '@/lib/reload';
import { deskBody } from '@/test/desk';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

const API = '/api/v1/club-export';
const WIZARD = `${API}/wizard`;
const CARD = 'article[data-source="core.export"]';

const HIVES_RIGHT = 'imkerei.staende.lesen';

/** GET /kinds of the core for an account with every right, with the right each needs. */
const LISTED: { right: string[]; kind: Record<string, unknown> }[] = [
  {
    right: ['core.members.read'],
    kind: {
      key: 'members',
      path: 'members',
      columns: ['given_name', 'family_name', 'joined_on', 'left_on', 'status', 'id'],
      preselected: ['given_name', 'family_name', 'status'],
      formats: ['xlsx', 'csv', 'json', 'vcard'],
      status: true,
      lang: true,
    },
  },
  {
    right: ['core.roles.read'],
    kind: {
      key: 'roles',
      path: 'roles',
      columns: ['id', 'name', 'builtin', 'rights'],
      preselected: ['name', 'rights'],
      formats: ['xlsx', 'csv', 'json'],
      status: false,
      lang: false,
    },
  },
  {
    right: ['core.roles.read', 'core.members.read'],
    kind: {
      key: 'role_assignments',
      path: 'role-assignments',
      columns: ['role_id', 'role_name', 'given_name', 'family_name', 'member_id', 'account_id'],
      preselected: ['role_name', 'given_name', 'family_name'],
      formats: ['xlsx', 'csv', 'json'],
      status: false,
      lang: false,
    },
  },
  {
    right: [],
    kind: {
      key: 'calendar',
      path: 'calendar',
      columns: ['start', 'end', 'all_day', 'title', 'location', 'description', 'url', 'source'],
      preselected: ['start', 'end', 'title', 'location'],
      formats: ['xlsx', 'csv', 'json', 'ics'],
      status: false,
      lang: true,
    },
  },
  {
    right: [HIVES_RIGHT],
    kind: {
      key: 'imkerei.hives',
      path: 'imkerei.hives',
      columns: ['apiary', 'name', 'status', 'installation_date', 'notes'],
      preselected: ['apiary', 'name', 'status'],
      formats: ['xlsx', 'csv', 'json'],
      status: false,
      lang: false,
      module: 'imkerei',
      module_name: { de: 'Imkerei', en: 'Beekeeping' },
      name: { de: 'Völkerliste', en: 'Hive list' },
      column_names: {
        apiary: { de: 'Stand', en: 'Apiary' },
        name: { de: 'Volk', en: 'Colony' },
        status: { de: 'Status', en: 'Status' },
        installation_date: { de: 'Einweiselung', en: 'Installation date' },
        notes: { de: 'Notizen', en: 'Notes' },
      },
      personal: ['notes'],
    },
  },
];

/** The kinds as the page reads them, by key. */
function spec(key: string): KindSpec {
  const k = LISTED.find((l) => l.kind.key === key)!.kind;
  const s: KindSpec = {
    key,
    path: k.path as string,
    columns: k.columns as string[],
    preselected: k.preselected as string[],
    formats: k.formats as KindSpec['formats'],
    status: k.status as boolean,
    lang: k.lang as boolean,
  };
  if (k.module) {
    s.module = {
      id: k.module as string,
      name: k.module_name as Record<string, string>,
      kindName: k.name as Record<string, string>,
      columnNames: k.column_names as Record<string, Record<string, string>>,
      personal: k.personal as string[],
    };
  }
  return s;
}
const ALL = LISTED.map((l) => spec(l.kind.key as string));

/** The desk entry of the source core.export, as the core builds it (clubexport/desk.go). */
function exportEntry(c: ExportChoice) {
  return {
    source: 'core.export',
    id: 'export',
    title: { key: 'export.title' },
    text: { key: 'export.text' },
    url: EXPORT_PATH,
    step: { done: c.step, total: 3 },
  };
}

/**
 * An in-memory export API with the desk that reads its state. fresh()
 * tells whether the session was confirmed; until then the check answers
 * 403 reauth_required.
 */
function exportApi(stored: ExportChoice | null = null) {
  let confirmed = false;
  const state = { stored, puts: [] as unknown[], deletes: 0, checks: [] as string[] };
  const routes = {
    [`GET ${WIZARD}`]: () => jsonResponse(state.stored),
    [`PUT ${WIZARD}`]: (init?: RequestInit) => {
      const body = JSON.parse(String(init?.body)) as ExportChoice;
      state.puts.push(body);
      state.stored = body;
      return jsonResponse(body);
    },
    [`DELETE ${WIZARD}`]: () => {
      state.deletes++;
      state.stored = null;
      return new Response(null, { status: 204 });
    },
    'GET /api/v1/desk': () =>
      jsonResponse(
        deskBody({
          active: ['wizards'],
          sections: { today: [], new: [], tiles: [], wizards: state.stored ? [exportEntry(state.stored)] : [] },
        }),
      ),
    'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
    'POST /api/v1/auth/reauth/finish': () => {
      confirmed = true;
      return jsonResponse({});
    },
  };
  return { state, routes, fresh: () => confirmed };
}

/** Answers the check of a download like the core; fresh decides. */
function checkRoute(api: ReturnType<typeof exportApi>) {
  return (url: string) => {
    api.state.checks.push(url);
    return api.fresh() ? new Response(null, { status: 204 }) : jsonResponse({ error: 'reauth_required' }, 403);
  };
}

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b as HTMLElement;
}

const heading = (c: HTMLElement) => c.querySelector('h1')?.textContent;
const progress = (c: HTMLElement) => c.querySelector('[aria-live="polite"]')?.textContent;
const checked = (c: HTMLElement, name: string) =>
  [...c.querySelectorAll<HTMLInputElement>(`input[name="${name}"]`)].filter((i) => i.checked).map((i) => i.value);
const input = (c: HTMLElement, name: string, value: string) =>
  c.querySelector<HTMLInputElement>(`input[name="${name}"][value="${value}"]`);
const formats = (c: HTMLElement) => [...c.querySelectorAll<HTMLInputElement>('input[name="vos-export-format"]')].map((i) => i.value);
const kinds = (c: HTMLElement) => [...c.querySelectorAll<HTMLInputElement>('input[name="vos-export-kind"]')].map((i) => i.value);
const openDialog = () => document.querySelector('dialog[open]') as HTMLDialogElement;

/**
 * Stubs fetch with the export API for an account with rights: GET /kinds
 * lists what they allow, like the core; the check of a download goes
 * through checkRoute. listed replaces the answer of GET /kinds.
 */
function stub(api: ReturnType<typeof exportApi>, rights = ['core.members.read'], listed?: () => Response) {
  const check = checkRoute(api);
  const kinds = () =>
    jsonResponse({ kinds: LISTED.filter((l) => l.right.every((r) => rights.includes(r))).map((l) => l.kind) });
  const mock = stubApi({ rights: rightsOnly(...rights), routes: { ...api.routes, [`GET ${API}/kinds`]: listed ?? kinds } });
  const inner = mock.getMockImplementation()!;
  mock.mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (/^\/api\/v1\/club-export\/[a-z.-]+\/check\?/.test(url)) return check(url);
    return inner(input, init);
  });
  return mock;
}

describe('export wizard', () => {
  it('starts with the smallest choice, ";" in German, and walks through the steps', async () => {
    const api = exportApi();
    stub(api);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(heading(app.container)).toBe('Was möchtest du exportieren?');
    expect(progress(app.container)).toBe('Schritt 1 von 3');
    expect(checked(app.container, 'vos-export-kind')).toEqual(['members']);
    for (const label of ['Weiter', 'Später', 'Jetzt nicht']) expect(button(app.container, label)).toBeTruthy();

    await click(button(app.container, 'Weiter'));
    expect(heading(app.container)).toBe('Spalten und Filter wählen');
    expect(document.activeElement?.tagName).toBe('H1');
    expect(checked(app.container, 'vos-export-column')).toEqual(['given_name', 'family_name', 'status']);
    expect(checked(app.container, 'vos-export-status')).toEqual(['active']);
    expect(app.text()).toContain('Jede Spalte enthält personenbezogene Daten.');
    expect(app.text()).toContain('Für vCard zählt die Auswahl nicht');

    await click(button(app.container, 'Weiter'));
    expect(heading(app.container)).toBe('Format wählen und herunterladen');
    expect(checked(app.container, 'vos-export-format')).toEqual(['xlsx']);
    expect(formats(app.container)).toEqual(['xlsx', 'csv', 'json', 'vcard']);
    expect(app.text()).toContain('für Excel und LibreOffice');
    expect(app.container.querySelector('input[name="vos-export-sep"]')).toBeNull();
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Vorname, Nachname und Status. Status aktiv, Format XLSX');

    await click(input(app.container, 'vos-export-format', 'csv'));
    expect(checked(app.container, 'vos-export-sep')).toEqual([';']);
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Vorname, Nachname und Status. Status aktiv, Format CSV');

    await click(input(app.container, 'vos-export-format', 'vcard'));
    expect(app.container.querySelector('input[name="vos-export-sep"]')).toBeNull();
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Nur Namen, Status aktiv, Format vCard');

    await click(button(app.container, 'Zurück'));
    expect(heading(app.container)).toBe('Spalten und Filter wählen');
  });

  it('chooses "," in English', async () => {
    expect(defaultChoice('en', spec('members')).sep).toBe(',');
    expect(defaultChoice('de-AT', spec('members')).sep).toBe(';');
  });

  it('needs at least one column', async () => {
    const api = exportApi({ ...defaultChoice('de', spec('members')), step: 1, columns: ['given_name'] });
    stub(api);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(input(app.container, 'vos-export-column', 'given_name'));
    await click(button(app.container, 'Weiter'));
    expect(heading(app.container)).toBe('Spalten und Filter wählen');
    expect(app.container.querySelector('[data-export-message]')?.textContent).toBe('Wähle mindestens eine Spalte.');
    const fieldset = app.container.querySelector('input[name="vos-export-column"]')!.closest('fieldset')!;
    const described = fieldset
      .getAttribute('aria-describedby')!
      .split(' ')
      .map((id) => document.getElementById(id)?.textContent);
    expect(described).toContain('Wähle mindestens eine Spalte.');
    await click(input(app.container, 'vos-export-column', 'id'));
    await click(button(app.container, 'Weiter'));
    expect(heading(app.container)).toBe('Format wählen und herunterladen');
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: VereinOS-Kennung. Status aktiv, Format XLSX');
  });

  it('"Later" stores the choice, the desk shows the card and "Continue" opens step and choice again', async () => {
    const api = exportApi();
    stub(api);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(button(app.container, 'Weiter'));
    await click(input(app.container, 'vos-export-column', 'id'));
    await click(input(app.container, 'vos-export-status', 'all'));
    await click(button(app.container, 'Später'));
    await flush();

    const stored = {
      kind: 'members',
      step: 1,
      columns: ['given_name', 'family_name', 'status', 'id'],
      status: 'all',
      format: 'xlsx',
      sep: ';',
    };
    expect(api.state.puts).toEqual([stored]);
    const card = app.container.querySelector(CARD);
    expect(card?.textContent).toContain('Export fortsetzen');
    expect(card?.textContent).toContain('1 von 3 Schritten erledigt');
    const resume = button(card!, 'Weiter');
    expect(resume.getAttribute('href')).toBe(EXPORT_PATH);
    await click(resume);
    await flush();
    expect(heading(app.container)).toBe('Spalten und Filter wählen');
    expect(checked(app.container, 'vos-export-column')).toEqual(['given_name', 'family_name', 'status', 'id']);
    expect(checked(app.container, 'vos-export-status')).toEqual(['all']);
  });

  it('"Not now" on the desk deletes the state, hides the card and says where the export is', async () => {
    const api = exportApi({ ...defaultChoice('de', spec('members')), step: 2 });
    const mock = stub(api);
    const app = await renderApp();
    await flush();
    const card = app.container.querySelector(CARD)!;
    await click(button(card, 'Jetzt nicht'));
    await flush();
    expect(calls(mock)).toContain(`DELETE ${WIZARD}`);
    expect(api.state.stored).toBeNull();
    expect(app.container.querySelector(CARD)).toBeNull();
    const note = app.container.querySelector('p[role="status"]');
    expect(note?.textContent).toBe(
      'Die Erinnerung ist ausgeblendet. Den Export findest du jederzeit unter „Verwaltung → Export“.',
    );
    expect(document.activeElement).toBe(note);

    const again = await renderApp();
    await flush();
    expect(again.container.querySelector(CARD)).toBeNull();
  });

  it('"Not now" in the wizard deletes the state and goes to the administration', async () => {
    const api = exportApi({ ...defaultChoice('de', spec('members')), step: 1 });
    stub(api, ['core.members.read']);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(button(app.container, 'Jetzt nicht'));
    await flush();
    expect(api.state.deletes).toBe(1);
    expect(heading(app.container)).toBe('Verwaltung');
    const tile = [...app.container.querySelectorAll<HTMLAnchorElement>('main a')].find(
      (a) => a.getAttribute('href') === EXPORT_PATH,
    );
    expect(tile?.textContent).toContain('Export');
  });

  it('confirms before the download, leaves the wizard when cancelled and deletes the state after the download', async () => {
    stubWebAuthn();
    vi.mocked(goTo).mockClear();
    const choice: ExportChoice = {
      kind: 'members',
      step: 2,
      columns: ['family_name', 'given_name'],
      status: 'left',
      format: 'csv',
      sep: ';',
    };
    const api = exportApi(choice);
    stub(api);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(heading(app.container)).toBe('Format wählen und herunterladen');

    await click(button(app.container, 'Herunterladen'));
    await flush();
    await click(button(openDialog(), 'Abbrechen'));
    await flush();
    expect(goTo).not.toHaveBeenCalled();
    expect(api.state.deletes).toBe(0);
    expect(heading(app.container)).toBe('Format wählen und herunterladen');
    expect(app.container.querySelector('[data-export-message]')?.textContent).toBe('');

    await click(button(app.container, 'Herunterladen'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    const url = `${API}/members?format=csv&columns=given_name%2Cfamily_name&status=left&lang=de&sep=%3B`;
    expect(api.state.checks).toEqual([
      url.replace('/members?', '/members/check?'),
      url.replace('/members?', '/members/check?'),
      url.replace('/members?', '/members/check?'),
    ]);
    expect(goTo).toHaveBeenCalledWith(url);
    expect(api.state.deletes).toBe(1);
    expect(app.text()).toContain('Die Datei wird heruntergeladen.');
  });

  it('shows the page only with core.members.read or core.roles.read', async () => {
    const mock = stubApi({ rights: rightsOnly('core.accounts.read') });
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expectForbidden(app.container);
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });

  it('builds the query and reads only known states', () => {
    const c: ExportChoice = { kind: 'members', step: 0, columns: ['id', 'given_name'], status: 'all', format: 'vcard', sep: ';' };
    const members = spec('members');
    expect(exportQuery(c, members, 'de')).toBe('format=vcard&columns=given_name%2Cid&status=all&lang=de');
    expect(downloadUrl({ ...c, format: 'csv' }, members, 'de')).toBe(`${API}/members?format=csv&columns=given_name%2Cid&status=all&lang=de&sep=%3B`);
    expect(parseChoice({ ...c }, ALL)).toEqual(c);
    // A kind the core no longer lists starts afresh.
    expect(parseChoice({ ...c }, [spec('calendar')])).toBeNull();
    for (const bad of [
      null,
      [],
      { ...c, kind: 'roles' },
      { ...c, step: 3 },
      { ...c, columns: ['email'] },
      { ...c, columns: ['id', 'id'] },
      { ...c, format: 'xls' },
      { ...c, kind: 'roles', columns: ['name'], format: 'vcard' },
      { ...c, kind: 'role_assignments', columns: ['rights'] },
      { ...c, sep: '|' },
      { ...c, kind: 'imkerei.list' },
      { ...c, kind: 'imkerei.hives', columns: ['given_name'], format: 'xlsx' },
    ]) {
      expect(parseChoice(bad, ALL)).toBeNull();
    }
  });

  it('offers in step 1 the kinds the core lists for the account', async () => {
    const cases: [string[], string[]][] = [
      [['core.members.read'], ['members', 'calendar']],
      [['core.roles.read'], ['roles', 'calendar']],
      [['core.members.read', 'core.roles.read'], ['members', 'roles', 'role_assignments', 'calendar']],
      [['core.members.read', HIVES_RIGHT], ['members', 'calendar', 'imkerei.hives']],
    ];
    for (const [rights, want] of cases) {
      const mock = stub(exportApi(), rights);
      const app = await renderApp({ path: EXPORT_PATH });
      await flush();
      expect(calls(mock)).toContain(`GET ${API}/kinds`);
      expect(kinds(app.container)).toEqual(want);
      expect(checked(app.container, 'vos-export-kind')).toEqual([want[0]]);
    }
  });

  it('shows the error with "Try again" when the kinds do not load', async () => {
    let fail = true;
    stub(exportApi(), ['core.members.read'], () =>
      fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse({ kinds: [LISTED[0]!.kind] }),
    );
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Der Export lässt sich gerade nicht laden.');
    fail = false;
    await click(button(app.container, 'Erneut versuchen'));
    await flush();
    expect(kinds(app.container)).toEqual(['members']);
  });

  it('starts afresh when the stored kind is no longer allowed', async () => {
    const stored = { ...withKind(defaultChoice('de', spec('members')), spec('role_assignments')), step: 2 };
    stub(exportApi(stored), ['core.roles.read']);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(heading(app.container)).toBe('Was möchtest du exportieren?');
    expect(checked(app.container, 'vos-export-kind')).toEqual(['roles']);
  });

  it('exports role assignments: personal-data hint, no status filter, no vCard', async () => {
    stubWebAuthn();
    vi.mocked(goTo).mockClear();
    const api = exportApi();
    stub(api, ['core.members.read', 'core.roles.read']);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(input(app.container, 'vos-export-kind', 'role_assignments')!);
    expect(checked(app.container, 'vos-export-kind')).toEqual(['role_assignments']);
    expect(app.text()).toContain('Wer welche Funktion hat, mit Vor- und Nachnamen.');

    await click(button(app.container, 'Weiter'));
    expect(checked(app.container, 'vos-export-column')).toEqual(['role_name', 'given_name', 'family_name']);
    expect([...app.container.querySelectorAll<HTMLInputElement>('input[name="vos-export-column"]')].map((i) => i.value)).toEqual([
      'role_id',
      'role_name',
      'given_name',
      'family_name',
      'member_id',
      'account_id',
    ]);
    expect(app.text()).toContain('Funktionszuordnungen sind personenbezogene Daten');
    expect(app.container.querySelector('input[name="vos-export-status"]')).toBeNull();

    await click(button(app.container, 'Weiter'));
    expect(formats(app.container)).toEqual(['xlsx', 'csv', 'json']);
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Funktion, Vorname und Nachname. Format XLSX');

    await click(button(app.container, 'Herunterladen'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    const url = `${API}/role-assignments?format=xlsx&columns=role_name%2Cgiven_name%2Cfamily_name`;
    expect(api.state.checks.at(-1)).toBe(url.replace('?', '/check?'));
    expect(goTo).toHaveBeenCalledWith(url);
  });

  it('exports department memberships with a filter by their own status', async () => {
    const api = exportApi();
    stub(api, ['core.members.read'], () =>
      jsonResponse({
        kinds: [
          {
            key: 'department_memberships',
            path: 'department-memberships',
            columns: ['member_id', 'given_name', 'family_name', 'department', 'path', 'fee_type', 'started_on', 'ended_on', 'status'],
            preselected: ['given_name', 'family_name', 'path', 'fee_type', 'started_on', 'ended_on'],
            formats: ['xlsx', 'csv', 'json'],
            status: true,
            lang: false,
          },
        ],
      }),
    );
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(app.text()).toContain('Wer in welcher Abteilung ist oder war, mit Beitragsart, Beginn und Ende.');
    await click(button(app.container, 'Weiter'));
    expect(app.text()).toContain('Zugehörigkeiten sind personenbezogene Daten und können Gesundheit andeuten');
    expect(app.text()).toContain('Welche Zugehörigkeiten?');
    const status = [...app.container.querySelectorAll<HTMLInputElement>('input[name="vos-export-status"]')];
    expect(status.map((i) => i.closest('label')?.textContent)).toEqual(['Nur heute wirksame', 'Nur beendete', 'Alle, auch künftige']);
    await click(input(app.container, 'vos-export-status', 'all')!);
    await click(button(app.container, 'Weiter'));
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe(
      'Spalten: Vorname, Nachname, Pfad, Beitragsart, Beginn und Ende. Status alle, Format XLSX',
    );
  });

  it('offers groups and group members with their names, hints and columns, and the rule in the language of the interface', async () => {
    const api = exportApi();
    stub(api, ['core.members.read', 'core.groups.read'], () =>
      jsonResponse({
        kinds: [
          {
            key: 'groups',
            path: 'groups',
            columns: ['id', 'key', 'name', 'kind', 'rule', 'count'],
            preselected: ['name', 'kind', 'count'],
            formats: ['xlsx', 'csv', 'json'],
            status: false,
            lang: true,
          },
          {
            key: 'group_members',
            path: 'group-members',
            columns: ['group_id', 'group_key', 'group', 'source', 'member_id', 'given_name', 'family_name', 'added_at'],
            preselected: ['group', 'given_name', 'family_name', 'source'],
            formats: ['xlsx', 'csv', 'json'],
            status: false,
            lang: false,
          },
        ],
      }),
    );
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(app.text()).toContain('Jede Gruppe mit Art, Regel und der Zahl ihrer Mitglieder heute.');
    expect(app.text()).toContain('Wer heute in welcher Gruppe ist, von Hand oder aus Regel.');
    await click(button(app.container, 'Weiter'));
    expect(app.text()).toContain('Gruppen nennen keine Personen.');
    expect(app.text()).toContain('Regel (Abteilungen und Beitragsarten)');
    expect(app.container.querySelector('input[name="vos-export-status"]')).toBeNull();
    await click(button(app.container, 'Weiter'));
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Name, Art und Mitglieder. Format XLSX');
    const groups: KindSpec = { key: 'groups', path: 'groups', columns: ['name', 'rule'], preselected: ['name'], formats: ['csv'], status: false, lang: true };
    expect(downloadUrl({ ...defaultChoice('de'), kind: 'groups', columns: ['name', 'rule'], format: 'csv' }, groups, 'en')).toBe(
      `${API}/groups?format=csv&columns=name%2Crule&lang=en&sep=%3B`,
    );

    await click(button(app.container, 'Zurück'));
    await click(button(app.container, 'Zurück'));
    await click(input(app.container, 'vos-export-kind', 'group_members')!);
    await click(button(app.container, 'Weiter'));
    expect(app.text()).toContain('Gruppenmitglieder sind personenbezogene Daten und können über den Namen der Gruppe Gesundheit andeuten');
    expect(checked(app.container, 'vos-export-column')).toEqual(['group', 'source', 'given_name', 'family_name']);
  });

  it('switching the kind takes its preselection and leaves vCard for XLSX', async () => {
    const api = exportApi({ ...defaultChoice('de', spec('members')), format: 'vcard' });
    stub(api, ['core.members.read', 'core.roles.read']);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(input(app.container, 'vos-export-kind', 'roles')!);
    await click(button(app.container, 'Weiter'));
    expect(checked(app.container, 'vos-export-column')).toEqual(['name', 'rights']);
    expect(app.text()).toContain('Funktionen und Rechte nennen keine Personen.');
    await click(button(app.container, 'Weiter'));
    expect(checked(app.container, 'vos-export-format')).toEqual(['xlsx']);
    expect(app.container.querySelector('input[name="vos-export-format"][value="vcard"]')).toBeNull();

    await click(input(app.container, 'vos-export-format', 'csv')!);
    await click(button(app.container, 'Später'));
    await flush();
    expect(api.state.puts).toEqual([{ kind: 'roles', step: 2, columns: ['name', 'rights'], status: 'active', format: 'csv', sep: ';' }]);
  });

  it('builds the queries of roles and role assignments', () => {
    const members = spec('members');
    const roles = { ...withKind(defaultChoice('de', members), spec('roles')), columns: ['rights', 'id'], format: 'csv' as const };
    expect(downloadUrl(roles, spec('roles'), 'de')).toBe(`${API}/roles?format=csv&columns=id%2Crights&sep=%3B`);
    const ra = withKind(defaultChoice('en', members), spec('role_assignments'));
    expect(exportQuery(ra, spec('role_assignments'), 'en')).toBe('format=xlsx&columns=role_name%2Cgiven_name%2Cfamily_name');
    expect(parseChoice({ ...ra }, ALL)).toEqual(ra);
    expect(withKind({ ...defaultChoice('de', members), format: 'json' }, spec('roles')).format).toBe('json');
  });
  it('exports club events: offered without further rights, iCalendar only there, texts in the language of the interface', async () => {
    stubWebAuthn();
    vi.mocked(goTo).mockClear();
    const api = exportApi();
    stub(api, ['core.members.read']);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(kinds(app.container)).toEqual(['members', 'calendar']);
    expect(formats(app.container)).toEqual([]);
    await click(input(app.container, 'vos-export-kind', 'calendar')!);
    expect(app.text()).toContain('Vereinstermine');
    expect(app.text()).toContain('Die Termine für alle aus dem Vereinskalender');
    for (const label of ['Weiter', 'Später', 'Jetzt nicht']) expect(button(app.container, label)).toBeTruthy();

    await click(button(app.container, 'Weiter'));
    expect(checked(app.container, 'vos-export-column')).toEqual(['start', 'end', 'title', 'location']);
    expect(app.text()).toContain('Titel, Orte und Beschreibungen können Namen enthalten');
    expect(app.container.querySelector('input[name="vos-export-status"]')).toBeNull();
    // Without the title iCalendar takes it back on the way to the format.
    await click(input(app.container, 'vos-export-column', 'title')!);
    await click(input(app.container, 'vos-export-column', 'all_day')!);
    await click(button(app.container, 'Weiter'));
    expect(formats(app.container)).toEqual(['xlsx', 'csv', 'json', 'ics']);
    expect(app.text()).toContain('für Kalender-Apps');
    await click(input(app.container, 'vos-export-format', 'ics')!);
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Beginn, Ende, Titel und Ort. Format iCalendar (.ics)');
    for (const label of ['Zurück', 'Herunterladen', 'Später', 'Jetzt nicht']) expect(button(app.container, label)).toBeTruthy();

    await click(button(app.container, 'Herunterladen'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    const url = `${API}/calendar?format=ics&columns=start%2Cend%2Call_day%2Ctitle%2Clocation&lang=de`;
    expect(api.state.checks.at(-1)).toBe(url.replace('?', '/check?'));
    expect(goTo).toHaveBeenCalledWith(url);
  });

  it('keeps vCard for members and iCalendar for club events', async () => {
    const api = exportApi({ ...withKind(defaultChoice('de', spec('members')), spec('calendar')), format: 'ics' });
    stub(api, ['core.members.read']);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(input(app.container, 'vos-export-kind', 'members')!);
    await click(button(app.container, 'Weiter'));
    await click(button(app.container, 'Weiter'));
    expect(formats(app.container)).toEqual(['xlsx', 'csv', 'json', 'vcard']);
    expect(checked(app.container, 'vos-export-format')).toEqual(['xlsx']);
  });

  it('builds the query of club events', () => {
    const calendar = spec('calendar');
    const cal = withKind(defaultChoice('de', spec('members')), calendar);
    expect(exportQuery(cal, calendar, 'de')).toBe('format=xlsx&columns=start%2Cend%2Ctitle%2Clocation&lang=de');
    expect(exportQuery({ ...cal, format: 'csv' }, calendar, 'en-GB')).toBe(
      'format=csv&columns=start%2Cend%2Ctitle%2Clocation&lang=en&sep=%3B',
    );
    expect(exportLang('fr')).toBe('en');
    expect(exportLang('de-AT')).toBe('de');
    expect(withRequiredColumns({ ...cal, columns: ['location'], format: 'ics' }, calendar).columns).toEqual([
      'start',
      'end',
      'title',
      'location',
    ]);
    expect(withRequiredColumns({ ...cal, columns: ['location'], format: 'csv' }, calendar).columns).toEqual(['location']);
    expect(parseChoice({ ...cal, format: 'ics' }, ALL)).toEqual({ ...cal, format: 'ics' });
    expect(parseChoice({ ...cal, format: 'vcard' }, ALL)).toBeNull();
    expect(parseChoice({ ...defaultChoice('de', spec('members')), format: 'ics' }, ALL)).toBeNull();
  });
  it('offers the hive list of the beekeeping module with names and columns of its manifest', async () => {
    stubWebAuthn();
    vi.mocked(goTo).mockClear();
    const api = exportApi();
    stub(api, ['core.members.read', HIVES_RIGHT]);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(input(app.container, 'vos-export-kind', 'imkerei.hives')!);
    const option = input(app.container, 'vos-export-kind', 'imkerei.hives')!.closest('label')!;
    expect(option.textContent).toBe('VölkerlisteAus dem Modul Imkerei');

    await click(button(app.container, 'Weiter'));
    const labels = [...app.container.querySelectorAll<HTMLInputElement>('input[name="vos-export-column"]')].map((i) => [
      i.value,
      i.closest('label')!.textContent,
    ]);
    expect(labels).toEqual([
      ['apiary', 'Stand'],
      ['name', 'Volk'],
      ['status', 'Status'],
      ['installation_date', 'Einweiselung'],
      ['notes', 'Notizenpersonenbezogen'],
    ]);
    expect(app.container.querySelectorAll('[data-export-personal]')).toHaveLength(1);
    expect(checked(app.container, 'vos-export-column')).toEqual(['apiary', 'name', 'status']);
    expect(app.text()).toContain('Es kommen nur die Einträge, die du im Modul Imkerei auch siehst.');
    expect(app.container.querySelector('input[name="vos-export-status"]')).toBeNull();
    const hint = () => app.container.querySelector('[data-export-personal-hint]')?.textContent;
    expect(hint()).toBe('');
    await click(input(app.container, 'vos-export-column', 'notes')!);
    expect(hint()).toBe('Die Spalte „Notizen“ kann Angaben zu Personen enthalten. Nimm sie nur, wenn du sie brauchst.');
    await click(input(app.container, 'vos-export-column', 'notes')!);
    expect(hint()).toBe('');
    await click(input(app.container, 'vos-export-column', 'notes')!);

    await click(button(app.container, 'Weiter'));
    expect(formats(app.container)).toEqual(['xlsx', 'csv', 'json']);
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Stand, Volk, Status und Notizen. Format XLSX');
    await click(input(app.container, 'vos-export-format', 'csv')!);
    await click(button(app.container, 'Herunterladen'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    const url = `${API}/imkerei.hives?format=csv&columns=apiary%2Cname%2Cstatus%2Cnotes&sep=%3B`;
    expect(api.state.checks.at(-1)).toBe(url.replace('?', '/check?'));
    expect(goTo).toHaveBeenCalledWith(url);
  });

  it('names a module kind in English, else German, else by its key', async () => {
    const hives = LISTED.at(-1)!.kind;
    const halfNamed = {
      ...hives,
      key: 'imkerei.half',
      path: 'imkerei.half',
      module_name: { de: 'Imkerei' },
      name: { de: 'Bestandsbuch' },
      column_names: { apiary: { de: 'Stand' }, name: {} },
      columns: ['apiary', 'name'],
      preselected: ['apiary'],
      personal: [],
    };
    stub(exportApi(), ['core.members.read', HIVES_RIGHT], () => jsonResponse({ kinds: [hives, halfNamed] }));
    const app = await renderApp({ path: EXPORT_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    const option = (k: string) => input(app.container, 'vos-export-kind', k)!.closest('label')!.textContent;
    expect(option('imkerei.hives')).toBe('Hive listFrom the module Beekeeping');
    expect(option('imkerei.half')).toBe('BestandsbuchFrom the module Imkerei');
    await click(button(app.container, 'Next'));
    const labels = () =>
      [...app.container.querySelectorAll<HTMLInputElement>('input[name="vos-export-column"]')].map((i) => i.closest('label')!.textContent);
    expect(labels()).toEqual(['Apiary', 'Colony', 'Status', 'Installation date', 'Notespersonal data']);
    await click(input(app.container, 'vos-export-column', 'notes')!);
    expect(app.container.querySelector('[data-export-personal-hint]')?.textContent).toBe(
      'The column “Notes” may contain details about people. Only include it if you need it.',
    );
    await click(button(app.container, 'Back'));
    await click(input(app.container, 'vos-export-kind', 'imkerei.half')!);
    await click(button(app.container, 'Next'));
    expect(labels()).toEqual(['Stand', 'name']);
    expect(app.container.querySelector('[data-export-personal-hint]')).toBeNull();

    expect(localName({ de: 'Stand', en: 'Apiary' }, 'fr', 'k')).toBe('Apiary');
    expect(localName({ de: 'Stand', en: 'Apiary' }, 'de-AT', 'k')).toBe('Stand');
    expect(localName({ de: 'Stand' }, 'en', 'k')).toBe('Stand');
    expect(localName({}, 'de', 'k')).toBe('k');
  });

  it('restores a stored state with the hive list, and starts afresh when its kind is gone', async () => {
    const stored: ExportChoice = {
      kind: 'imkerei.hives',
      step: 1,
      columns: ['name', 'notes'],
      status: 'active',
      format: 'json',
      sep: ';',
    };
    stub(exportApi(stored), ['core.members.read', HIVES_RIGHT]);
    let app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(heading(app.container)).toBe('Spalten und Filter wählen');
    expect(checked(app.container, 'vos-export-column')).toEqual(['name', 'notes']);
    expect(app.container.querySelector('[data-export-personal-hint]')?.textContent).toContain('„Notizen“');

    // Without the right of the module the core no longer lists the kind.
    stub(exportApi(stored), ['core.members.read']);
    app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(heading(app.container)).toBe('Was möchtest du exportieren?');
    expect(kinds(app.container)).toEqual(['members', 'calendar']);
    expect(checked(app.container, 'vos-export-kind')).toEqual(['members']);
  });

  it('"Later" stores a module kind like a kind of the core', async () => {
    const api = exportApi();
    stub(api, ['core.members.read', HIVES_RIGHT]);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expect(kinds(app.container)).toEqual(['members', 'calendar', 'imkerei.hives']);
    await click(input(app.container, 'vos-export-kind', 'imkerei.hives')!);
    await click(button(app.container, 'Weiter'));
    await click(input(app.container, 'vos-export-column', 'installation_date')!);
    await click(button(app.container, 'Später'));
    await flush();
    expect(api.state.puts).toEqual([
      { kind: 'imkerei.hives', step: 1, columns: ['apiary', 'name', 'status', 'installation_date'], status: 'active', format: 'xlsx', sep: ';' },
    ]);
  });

  it('says when the module cannot be reached', async () => {
    const api = exportApi({ kind: 'imkerei.hives', step: 2, columns: ['name'], status: 'active', format: 'xlsx', sep: ';' });
    const mock = stub(api, ['core.members.read', HIVES_RIGHT]);
    const inner = mock.getMockImplementation()!;
    mock.mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) =>
      String(input).includes('/check?') ? jsonResponse({ error: 'module_unavailable' }, 502) : inner(input, init),
    );
    vi.mocked(goTo).mockClear();
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(button(app.container, 'Herunterladen'));
    await flush();
    expect(app.container.querySelector('[data-export-message]')?.textContent).toBe(
      'Das Modul ist gerade nicht erreichbar. Versuche es später noch einmal.',
    );
    expect(goTo).not.toHaveBeenCalled();
  });
});

describe('contact data in the export', () => {
  const withContacts = () => {
    const kind = LISTED[0]!.kind;
    return jsonResponse({
      kinds: [{ ...kind, columns: ['given_name', 'family_name', 'joined_on', 'left_on', 'status', 'email', 'phone', 'id'] }],
    });
  };
  const note = (c: HTMLElement) => c.querySelector('[data-export-contacts]');

  it('is not preselected and brings a note before the download, but not for a vCard', async () => {
    stub(exportApi(), undefined, withContacts);
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    await click(button(app.container, 'Weiter'));
    expect(checked(app.container, 'vos-export-column')).toEqual(['given_name', 'family_name', 'status']);
    await click(button(app.container, 'Weiter'));
    expect(note(app.container)).toBeNull();
    await click(button(app.container, 'Zurück'));
    await click(input(app.container, 'vos-export-column', 'email')!);
    await click(button(app.container, 'Weiter'));
    expect(note(app.container)?.textContent).toContain('Die Datei enthält Kontaktdaten deiner Mitglieder (E-Mail). Bewahre sie sicher auf');
    expect(note(app.container)!.compareDocumentPosition(button(app.container, 'Herunterladen')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await click(input(app.container, 'vos-export-format', 'vcard')!);
    expect(note(app.container)).toBeNull();
  });

  it('starts from the import with id, names, joining date and the details that are turned on', async () => {
    stub(exportApi(), undefined, withContacts);
    const app = await renderApp({ path: `${EXPORT_PATH}?auswahl=kontaktdaten` });
    await flush();
    expect(heading(app.container)).toBe('Spalten und Filter wählen');
    expect(checked(app.container, 'vos-export-column')).toEqual(['given_name', 'family_name', 'joined_on', 'email', 'phone', 'id']);
  });

  it('ticks the columns for a purpose and goes to "own choice" with a change by hand', async () => {
    stub(exportApi(), undefined, withContacts);
    const app = await renderApp({ path: EXPORT_PATH });
    const c = app.container;
    await flush();
    await click(button(c, 'Weiter'));
    const purpose = () => checked(c, 'vos-export-purpose');
    const columns = () => checked(c, 'vos-export-column');
    expect(purpose()).toEqual(['view']);
    await click(input(c, 'vos-export-purpose', 'import')!);
    expect(purpose()).toEqual(['import']);
    expect(columns()).toEqual(['given_name', 'family_name', 'joined_on', 'email', 'phone', 'id']);
    await click(input(c, 'vos-export-column', 'phone')!);
    expect(purpose()).toEqual(['own']);
    await click(input(c, 'vos-export-purpose', 'view')!);
    expect(columns()).toEqual(['given_name', 'family_name', 'status']);
    // The choice holds although the columns are still those of the list.
    await click(input(c, 'vos-export-purpose', 'own')!);
    expect(purpose()).toEqual(['own']);
    expect(columns()).toEqual(['given_name', 'family_name', 'status']);
  });

  it('says that only XLSX and CSV can be imported again', async () => {
    stub(exportApi(), undefined, withContacts);
    const app = await renderApp({ path: `${EXPORT_PATH}?auswahl=kontaktdaten` });
    const c = app.container;
    await flush();
    expect(checked(c, 'vos-export-purpose')).toEqual(['import']);
    await click(button(c, 'Weiter'));
    const note = () => c.querySelector('[data-export-no-import]')?.textContent;
    for (const [format, text] of [
      ['xlsx', ''],
      ['csv', ''],
      ['json', 'Eine JSON-Datei lässt sich nicht wieder einlesen. Wähle dafür XLSX oder CSV.'],
      ['vcard', 'Eine vCard-Datei lässt sich nicht wieder einlesen. Wähle dafür XLSX oder CSV.'],
    ]) {
      await click(input(c, 'vos-export-format', format!)!);
      expect(note()).toBe(text);
    }
  });

  it('drops a stored detail that has been turned off', () => {
    const c = { ...defaultChoice('de', spec('members')), columns: ['given_name', 'email'] };
    expect(parseChoice(c, ALL)?.columns).toEqual(['given_name']);
    expect(parseChoice({ ...c, columns: ['email'] }, ALL)).toBeNull();
    expect(parseChoice({ ...c, columns: ['given_name', 'shoe_size'] }, ALL)).toBeNull();
  });
});
