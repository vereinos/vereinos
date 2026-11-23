import { act } from 'react';
import { afterEach, beforeAll, describe, expect, it } from 'vitest';
import { BACKUP_PATH } from '@/lib/backup';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, stubApi, warmUp } from '@/test/render';

// The assistant "Kopie außer Haus" on Administration → Backup (docs/backup.md).
const API = '/api/v1/system/backup';
const URL_ = 'https://cloud.example.org/remote.php/dav/files/verein/vereinos-backups/';
const PASSWORD = 'Uniq-Pa55-wizard';

const offsite = (over: Record<string, unknown> = {}) => ({
  configured: false,
  last_run: null,
  result: '',
  code: '',
  last_ok: null,
  unreadable: false,
  target: null,
  locked: false,
  setup: null,
  ...over,
});
const report = (o: Record<string, unknown> = {}) => ({
  level: 'ok',
  key: 'ok',
  supervisor: 'ok',
  grace: false,
  parts: [{ part: 'core', last_ok: '2026-11-19T03:15:00Z', last_run: '2026-11-19T03:15:00Z', result: 'ok', code: '', age_hours: 5, warning: false }],
  offsite: offsite(o),
});
const SET_UP = { configured: true, target: { host: 'cloud.example.org', keep_days: 30 } };

const main = () => document.querySelector('main')!;
const section = () => main().querySelector('[data-offsite]')!;
function button(root: ParentNode, text: string): HTMLElement {
  const b = [...root.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${root.textContent}`);
  return b as HTMLElement;
}
function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].find((e) => e.open);
  if (!d) throw new Error('no open dialog');
  return d;
}
async function settle() {
  for (let i = 0; i < 4; i++) await flush();
}
async function type(field: HTMLInputElement, value: string) {
  await act(async () => {
    const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
    set.call(field, value);
    field.dispatchEvent(new Event('input', { bubbles: true }));
  });
}
const input = (name: string) => openDialog().querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
async function submit() {
  await act(async () => openDialog().querySelector('form')!.requestSubmit());
}

/** Every value in localStorage and sessionStorage. */
function stored(): string {
  const out: string[] = [];
  for (const s of [window.localStorage, window.sessionStorage]) {
    for (let i = 0; i < s.length; i++) out.push(`${s.key(i)}=${s.getItem(s.key(i)!)}`);
  }
  return out.join('\n');
}

/** Opens the assistant and fills the target and the access. */
async function toTest(url = URL_) {
  await click(section().querySelector('[data-offsite-setup], [data-offsite-change]'));
  await type(input('offsite-url'), url);
  await submit();
  await type(input('offsite-user'), 'verein');
  await type(input('offsite-password'), PASSWORD);
  await submit();
}

beforeAll(async () => {
  stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(report()) } });
  await warmUp(BACKUP_PATH);
});

afterEach(() => {
  window.localStorage.clear();
  window.sessionStorage.clear();
});

describe('off-site assistant', () => {
  it('goes target → access → test → save, saving only after a test that worked', async () => {
    let state = report();
    const bodies: Record<string, unknown>[] = [];
    let tests = 0;
    const mock = stubApi({
      rights: rightsOnly('core.modules.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse(state),
        [`POST ${API}/offsite/test`]: (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          tests++;
          return jsonResponse({ code: tests === 1 ? 'auth' : 'ok' });
        },
        [`POST ${API}/offsite`]: (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          state = report({ ...SET_UP, setup: { id: 'r1', state: 'ok', code: 'ok' } });
          return jsonResponse({ id: 'r1' }, 202);
        },
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section().textContent).toContain('Richte die Kopie jetzt ein');

    await click(section().querySelector('[data-offsite-setup]'));
    let dialog = openDialog();
    expect(dialog.textContent).toContain('Kopie außer Haus: Ziel');
    expect(dialog.textContent).toContain('Nextcloud');
    expect(button(dialog, 'Später')).toBeTruthy();
    expect(button(dialog, 'Jetzt nicht')).toBeTruthy();
    // http:// is refused at once.
    await type(input('offsite-url'), 'http://cloud.example.org/');
    await submit();
    expect(openDialog().textContent).toContain('muss mit https:// beginnen');
    await type(input('offsite-url'), URL_);
    await submit();

    dialog = openDialog();
    expect(dialog.textContent).toContain('Kopie außer Haus: Zugang');
    expect(input('offsite-password').type).toBe('password');
    expect(input('offsite-password').autocomplete).toBe('new-password');
    expect(input('offsite-user').autocomplete).toBe('username');
    await submit();
    expect(openDialog().textContent).toContain('Gib Benutzer und Passwort ein');
    await type(input('offsite-user'), 'verein');
    await type(input('offsite-password'), PASSWORD);
    await submit();

    dialog = openDialog();
    expect(dialog.textContent).toContain('Verbindung testen');
    const save = dialog.querySelector('[data-offsite-save]')!;
    expect(save.getAttribute('aria-disabled')).toBe('true');
    await click(save);
    expect(calls(mock).some((c) => c.startsWith(`POST ${API}/offsite `) || c === `POST ${API}/offsite`)).toBe(false);
    // Retention: 30 days, folded in.
    expect(dialog.querySelector('details')?.open).toBe(false);
    expect(dialog.querySelector('summary')?.textContent).toBe('Aufbewahrung: 30 Tage');

    // A failed test names what to do.
    await click(dialog.querySelector('[data-offsite-run-test]'));
    await settle();
    expect(openDialog().querySelector('[data-offsite-problem="auth"]')?.textContent).toContain('Prüfe Benutzer und Passwort');
    expect(save.getAttribute('aria-disabled')).toBe('true');
    await click(openDialog().querySelector('[data-offsite-run-test]'));
    await settle();
    expect(openDialog().querySelector('[data-offsite-test="ok"]')?.textContent).toContain('Die Verbindung klappt');
    expect(openDialog().querySelector('[data-offsite-save]')!.hasAttribute('aria-disabled')).toBe(false);
    expect(bodies[0]).toEqual({ url: URL_, user: 'verein', password: PASSWORD });
    // A wrong retention opens the folded part, so its error is seen.
    await type(input('offsite-keep-days'), '0');
    await click(openDialog().querySelector('[data-offsite-save]'));
    expect(openDialog().querySelector<HTMLDetailsElement>('[data-offsite-keep]')?.open).toBe(true);
    expect(openDialog().querySelector('[data-offsite-keep]')?.textContent).toContain('von 1 bis');
    await type(input('offsite-keep-days'), '30');

    await click(openDialog().querySelector('[data-offsite-save]'));
    await settle();
    expect(bodies[2]).toEqual({ url: URL_, user: 'verein', password: PASSWORD, keep_days: 30, replace: false });
    expect(openDialog().querySelector('[data-offsite-saving="done"]')?.textContent).toContain('Gespeichert');
    expect(stored()).not.toContain(PASSWORD);
    await click(button(openDialog(), 'Fertig'));
    await settle();
    expect(section().querySelector('[data-offsite-target]')?.textContent).toBe('Ziel: cloud.example.org. Kopien dort bleiben 30 Tage.');
    expect(section().querySelector('[data-offsite-target]')?.classList.contains('wrap-anywhere')).toBe(true);
    expect(section().querySelector('[data-offsite-password-note]')?.textContent).toBe('');
  });

  it('asks for a new test after a change of the entries', async () => {
    stubApi({
      rights: rightsOnly('core.modules.manage'),
      routes: { [`GET ${API}`]: () => jsonResponse(report()), [`POST ${API}/offsite/test`]: () => jsonResponse({ code: 'ok' }) },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await toTest();
    await click(openDialog().querySelector('[data-offsite-run-test]'));
    await settle();
    expect(openDialog().querySelector('[data-offsite-save]')!.hasAttribute('aria-disabled')).toBe(false);
    await click(button(openDialog(), 'Zurück'));
    await type(input('offsite-password'), 'other');
    await submit();
    expect(openDialog().querySelector('[data-offsite-save]')!.getAttribute('aria-disabled')).toBe('true');
  });

  it('names the codes of a test and of the root service with a hint', async () => {
    let code = 'address_refused';
    let saveAnswer: () => Response = () => jsonResponse({ id: 'r2' }, 202);
    let state = report();
    stubApi({
      rights: rightsOnly('core.modules.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse(state),
        [`POST ${API}/offsite/test`]: () => (code === 'rate_limited' ? jsonResponse({ error: 'rate_limited' }, 429) : jsonResponse({ code })),
        [`POST ${API}/offsite`]: () => saveAnswer(),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await toTest('https://127.0.0.1/x/');
    for (const [c, text] of [
      ['address_refused', 'auf den Server selbst'],
      ['not_found', 'Lege ihn auf dem Speicher an'],
      ['rate_limited', 'Warte eine Minute'],
      ['something_new', 'Das hat nicht geklappt'],
    ] as const) {
      code = c;
      await click(openDialog().querySelector('[data-offsite-run-test]'));
      await settle();
      expect(openDialog().textContent).toContain(text);
    }
    // The test before saving fails on the server: back to the test.
    code = 'ok';
    await click(openDialog().querySelector('[data-offsite-run-test]'));
    await settle();
    saveAnswer = () => jsonResponse({ error: 'tls' }, 422);
    await click(openDialog().querySelector('[data-offsite-save]'));
    await settle();
    expect(openDialog().querySelector('[data-offsite-problem="tls"]')?.textContent).toContain('Zertifikat');
    // The root service refuses: locked.
    code = 'ok';
    await click(openDialog().querySelector('[data-offsite-run-test]'));
    await settle();
    saveAnswer = () => {
      state = report({ setup: { id: 'r3', state: 'failed', code: 'locked' } });
      return jsonResponse({ id: 'r3' }, 202);
    };
    await click(openDialog().querySelector('[data-offsite-save]'));
    await settle();
    expect(openDialog().querySelector('[data-offsite-problem="locked"]')?.textContent).toContain('nur im Terminal');
  });

  it('keeps the entries but never the password with "Later", and hides the hint with "Not now"', async () => {
    stubApi({ rights: rightsOnly('core.modules.manage'), routes: { [`GET ${API}`]: () => jsonResponse(report()) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    // "Later" before a password was entered says nothing about it.
    await click(section().querySelector('[data-offsite-setup]'));
    await click(button(openDialog(), 'Später'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(section().querySelector('[data-offsite-password-note]')?.textContent).toBe('');
    await toTest();
    await click(button(openDialog(), 'Später'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(stored()).toContain('vereinos-backups');
    expect(stored()).not.toContain(PASSWORD);
    // The section says once that the password is gone.
    const note = section().querySelector('[data-offsite-password-note]');
    expect(note?.textContent).toBe('Das Passwort musst du beim nächsten Mal neu eingeben.');
    expect(note?.querySelector('button')).toBeNull();
    // Again: the address and the user are there, the password is empty.
    await click(section().querySelector('[data-offsite-setup]'));
    expect(input('offsite-url').value).toBe(URL_);
    await submit();
    expect(input('offsite-user').value).toBe('verein');
    expect(input('offsite-password').value).toBe('');
    expect(section().querySelector('[data-offsite-password-note]')?.textContent).toBe('');
    await click(button(openDialog(), 'Zurück'));
    await click(button(openDialog(), 'Jetzt nicht'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(stored()).toContain('vos.offsiteHint.dismissed=1');
    expect(section().textContent).toContain('Noch keine Kopie außer Haus eingerichtet.');
    expect(section().textContent).not.toContain('Richte die Kopie jetzt ein');
    // The assistant stays reachable.
    expect(section().querySelector('[data-offsite-setup]')).not.toBeNull();
  });
});

describe('off-site copy set up', () => {
  it('shows host and retention; "Change target" asks for everything again', async () => {
    window.sessionStorage.setItem('vos.offsiteDraft', JSON.stringify({ url: 'https://old.example/', user: 'old', keepDays: 9 }));
    const bodies: unknown[] = [];
    stubApi({
      rights: rightsOnly('core.modules.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse(report(SET_UP)),
        [`POST ${API}/offsite/test`]: () => jsonResponse({ code: 'ok' }),
        [`POST ${API}/offsite`]: (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ error: 'pending' }, 409);
        },
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section().textContent).toContain('cloud.example.org');
    expect(section().querySelector('[data-offsite-setup]')).toBeNull();
    await click(section().querySelector('[data-offsite-change]'));
    expect(openDialog().textContent).toContain('Ziel ändern');
    expect(input('offsite-url').value).toBe('');
    expect(() => button(openDialog(), 'Jetzt nicht')).toThrow();
    await type(input('offsite-url'), URL_);
    await submit();
    expect(input('offsite-user').value).toBe('');
    expect(input('offsite-password').value).toBe('');
    expect(input('offsite-password').autocomplete).toBe('new-password');
    await type(input('offsite-user'), 'verein');
    await type(input('offsite-password'), PASSWORD);
    await submit();
    await click(openDialog().querySelector('[data-offsite-run-test]'));
    await settle();
    await click(openDialog().querySelector('[data-offsite-save]'));
    await settle();
    expect(bodies[0]).toMatchObject({ replace: true });
    expect(openDialog().querySelector('[data-offsite-problem="pending"]')).not.toBeNull();
  });

  it('switches off only after a question', async () => {
    let state = report(SET_UP);
    const mock = stubApi({
      rights: rightsOnly('core.modules.manage'),
      routes: {
        [`GET ${API}`]: () => jsonResponse(state),
        [`POST ${API}/offsite/off`]: () => {
          state = report({ setup: { id: 'o1', state: 'ok', code: 'ok' } });
          return jsonResponse({ id: 'o1' }, 202);
        },
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section().querySelector('[data-offsite-off]'));
    const dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.textContent).toContain('bleibt dort');
    await click(button(dialog, 'Abbrechen'));
    expect(calls(mock)).not.toContain(`POST ${API}/offsite/off`);
    await click(section().querySelector('[data-offsite-off]'));
    await click(openDialog().querySelector('[data-offsite-off-confirm]'));
    await settle();
    expect(calls(mock)).toContain(`POST ${API}/offsite/off`);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(section().getAttribute('data-offsite')).toBe('off');
  });

  it('shows only the note about the lock when the server is locked', async () => {
    stubApi({ rights: rightsOnly('core.modules.manage'), routes: { [`GET ${API}`]: () => jsonResponse(report({ ...SET_UP, locked: true })) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section().querySelector('[data-offsite-locked]')?.textContent).toContain('gesperrt');
    expect(section().querySelector('[data-offsite-change], [data-offsite-off], [data-offsite-setup]')).toBeNull();
  });

  it('offers nothing to whoever only reads', async () => {
    stubApi({ rights: rightsOnly('core.system.read'), routes: { [`GET ${API}`]: () => jsonResponse(report(SET_UP)) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section().textContent).toContain('cloud.example.org');
    expect(section().querySelector('[data-offsite-change], [data-offsite-off], [data-offsite-setup]')).toBeNull();
  });
});
