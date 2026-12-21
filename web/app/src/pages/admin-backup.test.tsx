import { act } from 'react';
import { afterEach, beforeAll, describe, expect, it, onTestFinished, vi } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { BACKUP_PATH, identityFile, identityFileName, keyTail, offsiteView, reminderDismissed } from '@/lib/backup';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';
import { calls, click, expectForbidden, flush, jsonResponse, renderApp, rightsOnly, stubApi, warmUp } from '@/test/render';

const API = '/api/v1/system/backup';
const IDENTITY = 'AGE-SECRET-KEY-PQ-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQX7K2';
const PAIR = { identity: IDENTITY, recipient: 'age1pq1' + 'q'.repeat(60), created: '2026-11-19T10:00:00Z' };

const part = (p: string, over: Record<string, unknown> = {}) => ({
  part: p,
  last_ok: '2026-11-19T03:15:00Z',
  last_run: '2026-11-19T03:15:00Z',
  result: 'ok',
  code: '',
  age_hours: 5,
  warning: false,
  ...over,
});
const report = (over: Record<string, unknown> = {}) => ({ level: 'ok', key: 'ok', supervisor: 'ok', grace: false, parts: [part('core'), part('imkerei')], ...over });
const OFF = report({
  level: 'off',
  key: 'missing',
  parts: [part('core', { last_ok: null, last_run: null, result: '', age_hours: null })],
});

const main = () => document.querySelector('main')!;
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
  await flush();
  await flush();
  await flush();
}

/** Every value in localStorage and sessionStorage. */
function stored(): string[] {
  const out: string[] = [];
  for (const s of [window.localStorage, window.sessionStorage]) {
    for (let i = 0; i < s.length; i++) out.push(`${s.key(i)}=${s.getItem(s.key(i)!)}`);
  }
  return out;
}

beforeAll(async () => {
  stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(report()) } });
  await warmUp(BACKUP_PATH);
});

afterEach(() => {
  window.localStorage.clear();
  window.sessionStorage.clear();
});

/** Opens the assistant and goes to the step "Enter the key" with the identity confirmed. */
async function toInstall() {
  await click(button(main(), 'Backup einrichten'));
  await click(button(openDialog(), 'Weiter'));
  await click(openDialog().querySelector('[data-backup-generate]'));
  await settle();
  await click(button(openDialog(), 'Weiter'));
  const dialog = openDialog();
  const field = dialog.querySelector('input')!;
  await act(async () => {
    const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
    set.call(field, keyTail(IDENTITY));
    field.dispatchEvent(new Event('input', { bubbles: true }));
  });
  await act(async () => dialog.querySelector('form')!.requestSubmit());
}

describe('backup page', () => {
  it('shows each part with its state and age, without a banner when all is well', async () => {
    stubApi({
      rights: rightsOnly('core.system.read'),
      routes: {
        [`GET ${API}`]: () =>
          jsonResponse(report({ parts: [part('core', { age_hours: 0 }), part('chor', { age_hours: 50 }), part('kasse', { last_ok: null, last_run: null, result: '', age_hours: null })] })),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(document.querySelector('h1')?.textContent).toBe('Backup');
    expect(main().querySelector('[data-backup-level="ok"]')?.textContent).toContain('Backups sind aktuell');
    expect(main().querySelector('[data-backup-banner]')).toBeNull();
    const row = (p: string) => main().querySelector(`[data-backup-part="${p}"]`)!;
    expect(row('core').textContent).toContain('Kern');
    expect(row('core').textContent).toContain('OK');
    expect(row('core').textContent).toContain('unter 1 Stunde');
    expect(row('chor').textContent).toContain('2 Tage');
    expect(row('kasse').textContent).toContain('Noch keins');
    expect(main().querySelector('a[href="/hilfe/backup"]')).not.toBeNull();
    // Reading only: nothing to set up.
    expect(main().querySelector('[data-backup-setup]')).toBeNull();
  });

  it('warns with a banner and names the failed run', async () => {
    stubApi({
      rights: rightsOnly('core.system.read'),
      routes: {
        [`GET ${API}`]: () =>
          jsonResponse(report({ level: 'warning', parts: [part('core', { result: 'failed', code: 'locked', warning: true, age_hours: 49 }), part('imkerei', { result: 'failed', code: 'something_new', warning: true })] })),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const banner = main().querySelector('[data-backup-banner="warning"]');
    expect(banner?.textContent).toContain('Ein Backup fehlt');
    expect(banner?.textContent).toContain('48 Stunden');
    expect(main().querySelector('[data-backup-part="core"]')?.textContent).toContain('Fehler: lief schon');
    expect(main().querySelector('[data-backup-part="core"]')?.textContent).toContain('2 Tage');
    expect(main().querySelector('[data-backup-part="imkerei"]')?.textContent).toContain('Fehler: Grund steht im Protokoll des Servers');
    expect(main().querySelector('a[href$="#stand"]')?.textContent).toContain('Wo das Protokoll des Servers steht');
    expect(main().querySelector('[data-backup-level="warning"] svg')?.getAttribute('class')).toContain('text-error');
  });

  it('shows the banner while backups are off; an unusable key file needs the server, not the assistant', async () => {
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse({ ...OFF, key: 'unreadable' }) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const banner = main().querySelector('[data-backup-banner="off"]');
    expect(banner?.textContent).toContain('Backups sind aus');
    expect(banner?.textContent).toContain('sudo chmod 644');
    expect(main().querySelector('[data-backup-setup]')).toBeNull();
  });

  it('sets up the key: the identity stays in the assistant, the last 4 characters confirm it, then the core takes the public key', async () => {
    let installed = false;
    const mock = stubApi({
      routes: {
        [`GET ${API}`]: () => jsonResponse(installed ? report({ grace: true }) : OFF),
        [`POST ${API}/keygen`]: () => jsonResponse(PAIR),
        [`POST ${API}/recipient`]: () => {
          installed = true;
          return jsonResponse({}, 202);
        },
      },
    });
    const print = vi.fn();
    vi.stubGlobal('print', print);
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(button(main(), 'Backup einrichten'));
    let dialog = openDialog();
    expect(dialog.textContent).toContain('Jetzt nicht');
    expect(dialog.textContent).toContain('Später');
    await click(button(dialog, 'Weiter'));
    await click(dialog.querySelector('[data-backup-generate]'));
    await settle();
    dialog = openDialog();
    expect(dialog.querySelector('[data-backup-identity]')?.textContent).toBe(IDENTITY);
    expect(dialog.querySelector('[data-backup-warning]')?.textContent).toContain('verloren, wenn du dieses Fenster schließt');
    expect(dialog.querySelector('[data-backup-key-next]')?.textContent).toContain('erst dann gilt die Identität als gesichert');
    expect(dialog.querySelector('[role="alert"]')).toBeNull();
    expect(dialog.querySelector('[data-backup-later]')?.textContent).toBe('Später');
    // The print view holds the key line only, outside the page.
    const sheet = document.body.querySelector(':scope > [data-print-backup-key]');
    expect(sheet?.textContent).toContain(IDENTITY);
    expect(sheet?.textContent).not.toContain(PAIR.recipient);
    expect(sheet?.textContent).toContain(`Server: ${window.location.host}`);
    await click(button(dialog, 'Drucken'));
    expect(print).toHaveBeenCalledOnce();
    expect(stored().some((s) => s.includes('AGE-SECRET'))).toBe(false);

    await click(button(dialog, 'Weiter'));
    expect(dialog.querySelector('[data-backup-later]')).not.toBeNull();
    const field = dialog.querySelector('input')!;
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(field, 'abcd');
      field.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => dialog.querySelector('form')!.requestSubmit());
    expect(dialog.textContent).toContain('Die Zeichen passen nicht');
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(field, keyTail(IDENTITY).toLowerCase());
      field.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => dialog.querySelector('form')!.requestSubmit());
    expect(calls(mock).some((c) => c === `POST ${API}/recipient`)).toBe(false);

    await click(dialog.querySelector('[data-backup-enter]'));
    await settle();
    await settle();
    const body = mock.mock.calls.find(([url, init]) => String(url) === `${API}/recipient` && init?.method === 'POST')?.[1]?.body;
    expect(JSON.parse(String(body))).toEqual({ recipient: PAIR.recipient });
    expect(dialog.querySelector('[data-backup-install="done"]')?.textContent).toContain('Fertig');
    expect(dialog.textContent).not.toContain(IDENTITY);
    expect(stored().some((s) => s.includes('AGE-SECRET'))).toBe(false);
    await click(button(dialog, 'Fertig'));
    await settle();
    expect(main().querySelector('[data-backup-banner]')).toBeNull();
    expect(document.querySelector('[data-print-backup-key]')).toBeNull();
  });

  it('sends nothing when the assistant closes before "Enter", and drops the identity', async () => {
    const mock = stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(OFF), [`POST ${API}/keygen`]: () => jsonResponse(PAIR) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(button(main(), 'Backup einrichten'));
    await click(button(openDialog(), 'Weiter'));
    await click(openDialog().querySelector('[data-backup-generate]'));
    await settle();
    // Escape with an identity neither saved nor printed asks first; "Back" keeps it.
    await act(async () => {
      openDialog().dispatchEvent(new Event('cancel', { cancelable: true }));
    });
    expect(openDialog().textContent).toContain('Identität verwerfen?');
    await click(button(openDialog(), 'Zurück zur Identität'));
    expect(openDialog().querySelector('[data-backup-identity]')?.textContent).toBe(IDENTITY);
    // "Later" asks as well; "Discard and close" closes.
    await click(openDialog().querySelector('[data-backup-later]'));
    await click(openDialog().querySelector('[data-backup-discard]'));
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
    expect(document.body.textContent).not.toContain(IDENTITY);
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toEqual([`POST ${API}/keygen`]);
    // Opened again, it starts from the beginning without the old key.
    await click(button(main(), 'Backup einrichten'));
    expect(openDialog().textContent).not.toContain(IDENTITY);
  });

  it('asks on "Later" after saving and printing, and closes at once once the 4 characters are confirmed', async () => {
    const mock = stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(OFF), [`POST ${API}/keygen`]: () => jsonResponse(PAIR) } });
    const createObjectURL = vi.fn(() => 'blob:x');
    const before = { createObjectURL: URL.createObjectURL, revokeObjectURL: URL.revokeObjectURL };
    Object.assign(URL, { createObjectURL, revokeObjectURL: vi.fn() });
    vi.stubGlobal('print', vi.fn());
    onTestFinished(() => {
      Object.assign(URL, before);
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(button(main(), 'Backup einrichten'));
    await click(button(openDialog(), 'Weiter'));
    expect(openDialog().querySelector('[data-backup-later]')).not.toBeNull();
    await click(openDialog().querySelector('[data-backup-generate]'));
    await settle();
    await click(button(openDialog(), 'Als Datei speichern'));
    await click(button(openDialog(), 'Drucken'));
    expect(createObjectURL).toHaveBeenCalledOnce();
    // Saved and printed, but not confirmed: "Later" still asks.
    await click(openDialog().querySelector('[data-backup-later]'));
    expect(openDialog().textContent).toContain('Identität verwerfen?');
    expect(openDialog().textContent).toContain('noch nicht bestätigt');
    await click(button(openDialog(), 'Zurück zur Identität'));
    // Confirmed: "Later" closes at once.
    await click(button(openDialog(), 'Weiter'));
    const dialog = openDialog();
    const field = dialog.querySelector('input')!;
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
      set.call(field, keyTail(IDENTITY));
      field.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => dialog.querySelector('form')!.requestSubmit());
    await click(openDialog().querySelector('[data-backup-later]'));
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toEqual([`POST ${API}/keygen`]);
  });

  it('"Copy" puts exactly the identity on the clipboard and says so; a refusal says how to copy by hand', async () => {
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(OFF), [`POST ${API}/keygen`]: () => jsonResponse(PAIR) } });
    const writeText = vi.fn().mockResolvedValueOnce(undefined).mockRejectedValueOnce(new Error('denied'));
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
    onTestFinished(() => {
      delete (navigator as { clipboard?: unknown }).clipboard;
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(button(main(), 'Backup einrichten'));
    await click(button(openDialog(), 'Weiter'));
    await click(openDialog().querySelector('[data-backup-generate]'));
    await settle();
    const dialog = openDialog();
    const status = dialog.querySelector('[data-copy-status]')!;
    expect(status.getAttribute('role')).toBe('status');
    expect(status.getAttribute('aria-live')).toBeNull();
    expect(dialog.querySelector('[data-backup-copy]')?.getAttribute('type')).toBe('button');
    expect(writeText).not.toHaveBeenCalled();
    await click(button(dialog, 'Kopieren'));
    await settle();
    expect(writeText).toHaveBeenCalledExactlyOnceWith(IDENTITY);
    expect(status.textContent).toBe('Schlüssel kopiert. Füge ihn jetzt in den Passwortmanager ein.');
    await click(button(dialog, 'Kopieren'));
    await settle();
    expect(status.textContent).toBe('Kopieren ging nicht. Markiere den Schlüssel und kopiere ihn selbst.');
    expect(stored().some((s) => s.includes('AGE-SECRET'))).toBe(false);
  });

  it('"Not now" of the assistant hides the reminder on the start page', async () => {
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(OFF) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(reminderDismissed()).toBe(false);
    await click(button(main(), 'Backup einrichten'));
    await click(button(openDialog(), 'Jetzt nicht'));
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
    expect(reminderDismissed()).toBe(true);
  });

  for (const tc of [
    { name: 'a short failure: only "Enter" again, no command', status: 500, code: 'failed', problem: 'failed', command: false, action: 'Eintragen' },
    { name: 'a refused key: "Start again"', status: 400, code: 'invalid_recipient', problem: 'invalid', command: false, action: 'Neu beginnen' },
    { name: 'a key already there: "Reload the page"', status: 409, code: 'key_exists', problem: 'keyExists', command: false, action: 'Seite neu laden' },
  ]) {
    it(`entering the key, ${tc.name}`, async () => {
      stubApi({
        routes: {
          [`GET ${API}`]: () => jsonResponse(OFF),
          [`POST ${API}/keygen`]: () => jsonResponse(PAIR),
          [`POST ${API}/recipient`]: () => jsonResponse({ error: tc.code }, tc.status),
        },
      });
      await renderApp({ path: BACKUP_PATH });
      await settle();
      await toInstall();
      const dialog = openDialog();
      await click(dialog.querySelector('[data-backup-enter]'));
      await settle();
      expect(dialog.querySelector('[data-backup-problem]')?.getAttribute('data-backup-problem')).toBe(tc.problem);
      expect(dialog.textContent?.includes('sudo vos-core backup keygen')).toBe(tc.command);
      expect(button(dialog, tc.action)).toBeTruthy();
      expect(dialog.querySelector('[data-backup-later]')).not.toBeNull();
      if (tc.problem === 'invalid') {
        await click(button(dialog, 'Neu beginnen'));
        expect(openDialog().querySelector('[data-backup-generate]')).not.toBeNull();
        expect(openDialog().textContent).not.toContain(IDENTITY);
      }
    });
  }

  it('entering the key, after the time is up: the command, what it means and the help', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      stubApi({
        routes: {
          [`GET ${API}`]: () => jsonResponse(OFF),
          [`POST ${API}/keygen`]: () => jsonResponse(PAIR),
          [`POST ${API}/recipient`]: () => jsonResponse({}, 202),
        },
      });
      await renderApp({ path: BACKUP_PATH });
      await settle();
      await toInstall();
      const dialog = openDialog();
      await click(dialog.querySelector('[data-backup-enter]'));
      await act(async () => {
        await vi.advanceTimersByTimeAsync(31_000);
      });
      await settle();
      expect(dialog.querySelector('[data-backup-problem]')?.getAttribute('data-backup-problem')).toBe('timeout');
      expect(dialog.textContent).toContain('sudo vos-core backup keygen');
      expect(dialog.textContent).toContain('Nur diese neue gilt dann');
      expect(dialog.querySelector('a[href$="#schluessel"]')).not.toBeNull();
      expect(button(dialog, 'Seite neu laden')).toBeTruthy();
      expect(dialog.querySelector('[data-backup-enter]')).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it('on a phone reads freely but locks "Set up"', async () => {
    setDevice(PHONE);
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(OFF) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(main().querySelector('[data-desktop-only="backup"]')?.textContent).toContain('Bitte am Computer erledigen');
    expect(main().querySelector('[data-backup-banner="off"]')).not.toBeNull();
    expect(main().querySelector('[data-backup-part="core"]')).not.toBeNull();
    expect(main().querySelector('[data-backup-setup]')).toBeNull();
  });

  it('is forbidden without core.system.read or core.modules.manage', async () => {
    const mock = stubApi({ rights: rightsOnly('core.members.read') });
    const app = await renderApp({ path: BACKUP_PATH });
    await settle();
    expectForbidden(app.container);
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });

  for (const language of SOURCE_LANGUAGES) {
    it(`renders every step in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      stubApi({ routes: { [`GET ${API}`]: () => jsonResponse({ ...OFF, parts: [...OFF.parts, part('chor', { result: 'failed', code: 'no_recipients', warning: true })] }), [`POST ${API}/keygen`]: () => jsonResponse(PAIR) } });
      await renderApp({
        path: BACKUP_PATH,
        settings: { scheme: 'system', language },
        i18nOptions: {
          fallbackLng: false,
          parseMissingKeyHandler: (key: string) => {
            missing.push(key);
            return key;
          },
        },
      });
      await settle();
      await click(main().querySelector('[data-backup-setup]'));
      await click(openDialog().querySelectorAll('button')[2]!);
      await click(openDialog().querySelector('[data-backup-generate]'));
      await settle();
      expect(missing).toEqual([]);
    });
  }
});

describe('backing up all modules on the backup page', () => {
  const JOBS = 'GET /api/v1/modules/jobs';
  const BACKUPS = 'POST /api/v1/modules/backups';
  const allJob = (over: Record<string, unknown> = {}) => ({
    id: 'a'.repeat(32),
    action: 'backup',
    module: '',
    all: true,
    purge: false,
    state: 'running',
    code: '',
    started_at: '2026-11-19T10:00:00Z',
    finished_at: null,
    ...over,
  });
  const section = () => main().querySelector<HTMLElement>('[data-backup-all-section]');
  const backupAll = () => section()!.querySelector<HTMLElement>('[data-backup-all]')!;

  it('asks first, then confirms with the passkey, shows the run and its outcome and reads the report again', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    onTestFinished(() => void vi.useRealTimers());
    stubWebAuthn();
    let jobsRead = 0;
    let started = 0;
    const bodies: unknown[] = [];
    const mock = stubApi({
      routes: {
        [`GET ${API}`]: () => jsonResponse(report()),
        [JOBS]: () => jsonResponse({ jobs: jobsRead++ === 0 ? [] : [allJob({ state: 'succeeded', finished_at: '2026-11-19T10:01:00Z' })] }),
        [BACKUPS]: (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return started++ === 0 ? jsonResponse({ error: 'reauth_required' }, 403) : jsonResponse({ job: allJob() }, 202);
        },
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => jsonResponse({}),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()?.querySelector('h2')?.textContent).toBe('Alle Module sichern');
    expect(backupAll().hasAttribute('aria-disabled')).toBe(false);
    await click(backupAll());
    const question = openDialog();
    expect(question.querySelector('[data-question="backupAll"]')).not.toBeNull();
    expect(question.textContent).toContain('kurz nicht erreichbar');
    expect(bodies).toEqual([]);
    await click(question.querySelector('[data-action-submit]'));
    await settle();
    // The confirmation opens above the question.
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    expect(bodies).toEqual([{ all: true }, { all: true }]);
    expect(section()!.querySelector('[data-job="running"]')?.textContent).toContain('Alle Module werden gesichert');
    expect(backupAll().getAttribute('aria-disabled')).toBe('true');
    const before = calls(mock).filter((c) => c === `GET ${API}`).length;
    await act(async () => vi.advanceTimersByTime(2000));
    await settle();
    expect(section()!.querySelector('[data-job]')).toBeNull();
    expect(section()!.querySelector('[data-outcome="succeeded"]')).not.toBeNull();
    expect(calls(mock).filter((c) => c === `GET ${API}`).length).toBeGreaterThan(before);
  });

  it('shows the error below the button when the module management refuses', async () => {
    stubApi({
      routes: {
        [`GET ${API}`]: () => jsonResponse(report()),
        [JOBS]: () => jsonResponse({ jobs: [] }),
        [BACKUPS]: () => jsonResponse({ error: 'busy' }, 409),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(backupAll());
    await click(openDialog().querySelector('[data-action-submit]'));
    await settle();
    expect(section()!.querySelector('[data-action-error="all"]')?.textContent).toBe(
      'Die Modulverwaltung arbeitet gerade an einem anderen Modul. Warte, bis sie fertig ist.',
    );
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
  });

  it.each([
    ['job', () => jsonResponse({ jobs: [allJob({ action: 'update', module: 'imkerei', all: undefined })] }), 'Gerade läuft ein Vorgang der Modulverwaltung. Sobald er fertig ist, geht es hier weiter.'],
    ['off', () => jsonResponse({ error: 'supervisor_unavailable' }, 503), 'Die Modulverwaltung ist gerade nicht erreichbar.'],
  ] as const)('locks the button with a sentence: %s', async (reason, jobs, text) => {
    const mock = stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(report()), [JOBS]: jobs } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const why = section()!.querySelector<HTMLElement>(`[data-locked="${reason}"]`)!;
    expect(why.textContent).toBe(text);
    expect(backupAll().getAttribute('aria-disabled')).toBe('true');
    expect(backupAll().getAttribute('aria-describedby')).toBe(why.id);
    await click(backupAll());
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
    expect(calls(mock)).not.toContain(BACKUPS);
  });

  it('reads the jobs again with the report, so a failed first read does not lock for good', async () => {
    let reads = 0;
    stubApi({
      routes: {
        [`GET ${API}`]: () => jsonResponse(report()),
        [JOBS]: () => (reads++ === 0 ? jsonResponse({ error: 'supervisor_unavailable' }, 503) : jsonResponse({ jobs: [] })),
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()!.querySelector('[data-locked="off"]')).not.toBeNull();
    await click(button(main(), 'Aktualisieren'));
    await settle();
    expect(reads).toBe(2);
    expect(section()!.querySelector('[data-locked]')).toBeNull();
    expect(backupAll().hasAttribute('aria-disabled')).toBe(false);
  });

  it('locks the button on a phone', async () => {
    setDevice(PHONE);
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(report()), [JOBS]: () => jsonResponse({ jobs: [] }) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()!.querySelector('[data-locked="phone"]')?.textContent).toBe('Sichern geht am Computer.');
    expect(backupAll().getAttribute('aria-disabled')).toBe('true');
  });

  it('is missing without core.modules.manage and without any module', async () => {
    stubApi({ rights: rightsOnly('core.system.read'), routes: { [`GET ${API}`]: () => jsonResponse(report()) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(main().querySelector('[data-backup-part="imkerei"]')).not.toBeNull();
    expect(section()).toBeNull();

    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(report({ parts: [part('core')] })), [JOBS]: () => jsonResponse({ jobs: [] }) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()).toBeNull();
  });
});

describe('backup reminder on the start page', () => {
  it('offers the assistant while backups are off, until "Not now"', async () => {
    stubApi({ rights: rightsOnly('core.modules.manage'), routes: { [`GET ${API}`]: () => jsonResponse(OFF) } });
    await renderApp({ path: '/verwaltung' });
    await settle();
    const card = main().querySelector('[data-backup-reminder]');
    expect(card?.textContent).toContain('Noch keine Backups');
    expect(card?.querySelector(`a[href="${BACKUP_PATH}"]`)?.textContent).toBe('Backup einrichten');
    expect(main().querySelector(`a[href="${BACKUP_PATH}"][class]`)).not.toBeNull();
    await click(button(card!, 'Jetzt nicht'));
    expect(main().querySelector('[data-backup-reminder]')).toBeNull();
    expect(stored()).toContain('vos.backupReminder.dismissed=1');
  });

  it('shows no card when backups run', async () => {
    stubApi({ rights: rightsOnly('core.modules.manage'), routes: { [`GET ${API}`]: () => jsonResponse(report()) } });
    await renderApp({ path: '/verwaltung' });
    await settle();
    expect(main().querySelector('[data-backup-reminder]')).toBeNull();
    // The tile is there for whoever may read the state.
    expect(main().querySelector(`a[href="${BACKUP_PATH}"]`)?.textContent).toContain('Backup');
  });
});

describe('off-site copy', () => {
  const ago = (hours: number) => new Date(Date.now() - hours * 3_600_000).toISOString();
  const offsite = (over: Record<string, unknown> = {}) => ({ configured: true, last_run: null, result: '', code: '', last_ok: null, unreadable: false, ...over });
  const cases: { name: string; offsite: ReturnType<typeof offsite>; view: string; text: string[]; journal: boolean }[] = [
    { name: 'not set up', offsite: offsite({ configured: false }), view: 'off', text: ['Noch keine Kopie außer Haus', 'Einrichten kann, wer die Module verwaltet', 'So richtest du die Kopie außer Haus ein'], journal: false },
    { name: 'status unreadable', offsite: offsite({ unreadable: true }), view: 'unknown', text: ['lässt sich gerade nicht lesen'], journal: false },
    { name: 'set up, no run yet', offsite: offsite(), view: 'pending', text: ['zwischen 5 und 6 Uhr'], journal: false },
    {
      name: 'failed after a success',
      offsite: offsite({ last_run: ago(2), result: 'failed', code: 'auth', last_ok: ago(26) }),
      view: 'failed',
      text: ['Die letzte Übertragung ist fehlgeschlagen: Der Speicher hat die Anmeldung abgelehnt', 'vor 26 Stunden'],
      journal: true,
    },
    {
      name: 'failed on a name taken on the target',
      offsite: offsite({ last_run: ago(2), result: 'failed', code: 'remote_conflict', last_ok: ago(26) }),
      view: 'failed',
      text: ['Der Server ersetzt es nicht', 'Lass prüfen'],
      journal: true,
    },
    { name: 'failed, never succeeded, unknown code', offsite: offsite({ last_run: ago(2), result: 'failed', code: 'new_code' }), view: 'failed', text: ['Der Grund steht im Protokoll des Servers'], journal: true },
    { name: 'older than 48 hours', offsite: offsite({ last_run: ago(72), result: 'ok', last_ok: ago(72) }), view: 'stale', text: ['vor 3 Tagen', 'Die letzte gelungene Übertragung ist zu alt'], journal: true },
    { name: 'fresh', offsite: offsite({ last_run: ago(6), result: 'ok', last_ok: ago(6) }), view: 'ok', text: ['Letzte gelungene Übertragung: vor 6 Stunden'], journal: false },
  ];
  for (const c of cases) {
    it(`shows the state: ${c.name}`, async () => {
      stubApi({ rights: rightsOnly('core.system.read'), routes: { [`GET ${API}`]: () => jsonResponse(report({ offsite: c.offsite })) } });
      await renderApp({ path: BACKUP_PATH });
      await settle();
      const section = main().querySelector('[data-offsite]');
      expect(section?.getAttribute('data-offsite')).toBe(c.view);
      expect(section?.querySelector('h2')?.textContent).toBe('Kopie außer Haus');
      for (const text of c.text) expect(section?.textContent).toContain(text);
      expect(section?.textContent?.includes('sudo journalctl -u vos-backup-offsite')).toBe(c.journal);
      expect(section?.querySelector('a[href="/hilfe/backup-ausser-haus"]')).not.toBeNull();
      // The level of the backups stays as it is.
      expect(main().querySelector('[data-backup-level="ok"]')).not.toBeNull();
    });
  }

  it('judges an older core as unknown and a failure before the last success as history', () => {
    expect(offsiteView(undefined, Date.now())).toBe('unknown');
    expect(offsiteView({ configured: true, last_run: '2026-11-19T05:00:00Z', result: 'failed', code: 'auth', last_ok: '2026-11-19T05:10:00Z', unreadable: false }, Date.parse('2026-11-19T06:00:00Z'))).toBe('ok');
  });
});

describe('identity file', () => {
  it('has the date in its name and the key with a comment', () => {
    expect(identityFileName(PAIR.created)).toBe('vereinos-backup-identitaet-2026-11-19.txt');
    expect(identityFile(PAIR)).toBe(`# VereinOS backup identity, created: 2026-11-19T10:00:00Z\n${IDENTITY}\n`);
    expect(identityFile(PAIR, 'verein.example:8300')).toBe(`# VereinOS backup identity, created: 2026-11-19T10:00:00Z\n# server: verein.example:8300\n${IDENTITY}\n`);
  });
});
