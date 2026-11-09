import { describe, expect, it, vi } from 'vitest';
import { defaultChoice, downloadUrl, EXPORT_PATH, exportQuery, parseChoice, type ExportChoice } from '@/lib/club-export';
import { goTo } from '@/lib/reload';
import { deskBody } from '@/test/desk';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

const API = '/api/v1/club-export';
const WIZARD = `${API}/wizard`;
const CARD = 'article[data-source="core.export"]';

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
const openDialog = () => document.querySelector('dialog[open]') as HTMLDialogElement;

/** Stubs fetch with the export API; the check of a download goes through checkRoute. */
function stub(api: ReturnType<typeof exportApi>, rights = rightsOnly('core.members.read')) {
  const check = checkRoute(api);
  const mock = stubApi({ rights, routes: api.routes });
  const inner = mock.getMockImplementation()!;
  mock.mockImplementation(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    if (url.startsWith(`${API}/members/check?`)) return check(url);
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
    expect(checked(app.container, 'vos-export-format')).toEqual(['csv']);
    expect(checked(app.container, 'vos-export-sep')).toEqual([';']);
    expect(app.text()).toContain('für Tabellenkalkulation wie Excel oder LibreOffice');
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Vorname, Nachname und Status. Status aktiv, Format CSV');

    await click(input(app.container, 'vos-export-format', 'vcard'));
    expect(app.container.querySelector('input[name="vos-export-sep"]')).toBeNull();
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Nur Namen, Status aktiv, Format vCard');

    await click(button(app.container, 'Zurück'));
    expect(heading(app.container)).toBe('Spalten und Filter wählen');
  });

  it('chooses "," in English', async () => {
    expect(defaultChoice('en').sep).toBe(',');
    expect(defaultChoice('de-AT').sep).toBe(';');
  });

  it('needs at least one column', async () => {
    const api = exportApi({ ...defaultChoice('de'), step: 1, columns: ['given_name'] });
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
    expect(app.container.querySelector('[data-export-summary]')?.textContent).toBe('Spalten: Mitglieds-ID. Status aktiv, Format CSV');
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
      format: 'csv',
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
    const api = exportApi({ ...defaultChoice('de'), step: 2 });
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
    const api = exportApi({ ...defaultChoice('de'), step: 1 });
    stub(api, rightsOnly('core.members.read'));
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
    const url = `${API}/members?format=csv&columns=given_name%2Cfamily_name&status=left&sep=%3B`;
    expect(api.state.checks).toEqual([
      url.replace('/members?', '/members/check?'),
      url.replace('/members?', '/members/check?'),
      url.replace('/members?', '/members/check?'),
    ]);
    expect(goTo).toHaveBeenCalledWith(url);
    expect(api.state.deletes).toBe(1);
    expect(app.text()).toContain('Die Datei wird heruntergeladen.');
  });

  it('shows the page only with core.members.read', async () => {
    const mock = stubApi({ rights: rightsOnly('core.accounts.read') });
    const app = await renderApp({ path: EXPORT_PATH });
    await flush();
    expectForbidden(app.container);
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });

  it('builds the query and reads only known states', () => {
    const c: ExportChoice = { kind: 'members', step: 0, columns: ['id', 'given_name'], status: 'all', format: 'vcard', sep: ';' };
    expect(exportQuery(c)).toBe('format=vcard&columns=given_name%2Cid&status=all');
    expect(downloadUrl({ ...c, format: 'csv' })).toBe(`${API}/members?format=csv&columns=given_name%2Cid&status=all&sep=%3B`);
    expect(parseChoice({ ...c })).toEqual(c);
    for (const bad of [
      null,
      [],
      { ...c, kind: 'roles' },
      { ...c, step: 3 },
      { ...c, columns: ['email'] },
      { ...c, columns: ['id', 'id'] },
      { ...c, format: 'xlsx' },
      { ...c, sep: '|' },
    ]) {
      expect(parseChoice(bad)).toBeNull();
    }
  });
});
