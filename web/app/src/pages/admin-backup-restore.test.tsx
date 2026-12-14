import { act } from 'react';
import { afterEach, beforeAll, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { BACKUP_PATH } from '@/lib/backup';
import { goTo } from '@/lib/reload';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';
import { calls, click, flush, jsonResponse, renderApp, RIGHTS_ADMIN, rightsOnly, stubApi, unmountAll, warmUp } from '@/test/render';

vi.mock('@/lib/reload', async (original) => ({ ...(await original<typeof import('@/lib/reload')>()), goTo: vi.fn() }));

const API = '/api/v1/system/backup';
const RESTORE = `${API}/restore`;
const IDENTITY = 'AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQX7K2';
const REPORT = { level: 'ok', key: 'ok', supervisor: 'ok', grace: false, parts: [] };
const ID = 'a1b2c3d4e5f60718';
const BACKUPS = [
  { name: 'core-2026-12-01T03-15-00Z.tar.age', created_at: '2026-12-01T03:15:00Z', size: 12_500_000, checksum: true },
  { name: 'core-2026-12-09T03-15-00Z.tar.age', created_at: '2026-12-09T03:15:00Z', size: 13_000_000, checksum: false },
];
const OLDEST = BACKUPS[0]!.name;

const preview = (over: Record<string, unknown> = {}) => ({
  created_at: '2026-12-01T03:15:00Z',
  program_version: '2026.11.12',
  schema_version: 41,
  current_program_version: '2026.12.4',
  current_schema_version: 43,
  club_name: 'Imkerverein Musterstadt',
  members: 120,
  accounts: 1,
  inbox_documents: 7,
  same_installation: true,
  club_name_required: false,
  you_exist: true,
  can_sign_in: true,
  pre_backup: 'ok',
  ...over,
});
const session = (state: string, over: Record<string, unknown> = {}) => ({
  id: ID,
  state,
  source: 'local',
  name: OLDEST,
  progress: { done: 0, total: 12_500_000 },
  ...over,
});
const status = (over: Record<string, unknown> = {}) => ({
  available: true,
  upload_max: 4096 * 1024 * 1024,
  pre_backup: 'ok',
  backups: BACKUPS,
  session: null,
  run: null,
  result: null,
  ...over,
});

const main = () => document.querySelector('main')!;
const section = () => main().querySelector<HTMLElement>('[data-restore-section]');
/** The place under the heading of the page where a result nobody confirmed stands. */
const top = () => main().querySelector<HTMLElement>('[data-restore-result-slot]');
function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].find((e) => e.open);
  if (!d) throw new Error('no open dialog');
  return d;
}
function button(root: ParentNode, text: string): HTMLElement {
  const b = [...root.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${root.textContent}`);
  return b as HTMLElement;
}
const view = () => openDialog().querySelector('[data-restore-view]')?.getAttribute('data-restore-view');
async function settle() {
  await flush();
  await flush();
  await flush();
}
async function type(field: HTMLInputElement | HTMLTextAreaElement, value: string) {
  await act(async () => {
    const proto = field instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(field, value);
    field.dispatchEvent(new Event('input', { bubbles: true }));
  });
}
async function submit(form: HTMLFormElement | null) {
  if (!form) throw new Error('no form');
  await act(async () => form.requestSubmit());
  await settle();
}
async function chooseFile(input: HTMLInputElement, file: File) {
  await act(async () => {
    Object.defineProperty(input, 'files', { configurable: true, value: [file] });
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await settle();
}
/** Lets the polling of the page run once. */
async function tick() {
  await act(async () => vi.advanceTimersByTime(2_000));
  await settle();
}
/** Every value in localStorage and sessionStorage. */
function stored(): string {
  const out: string[] = [];
  for (const s of [window.localStorage, window.sessionStorage]) {
    for (let i = 0; i < s.length; i++) out.push(`${s.key(i)}=${s.getItem(s.key(i)!)}`);
  }
  return out.join('\n');
}

/**
 * A server for the restore: GET answers state (changed by the test),
 * the other routes record their bodies.
 */
function server(initial: Record<string, unknown> = status(), extra: Record<string, (init?: RequestInit) => Response> = {}, rights: unknown = RIGHTS_ADMIN) {
  const state = { current: initial as Record<string, unknown>, get: (): Response => jsonResponse(state.current) };
  const bodies: { prepare: unknown[]; apply: unknown[] } = { prepare: [], apply: [] };
  const mock = stubApi({
    rights,
    routes: {
      [`GET ${API}`]: () => jsonResponse(REPORT),
      [`GET ${RESTORE}`]: () => state.get(),
      [`DELETE ${RESTORE}`]: () => {
        state.current = { ...state.current, session: null };
        return new Response(null, { status: 204 });
      },
      [`POST ${RESTORE}/prepare`]: (init) => {
        bodies.prepare.push(JSON.parse(String(init?.body)));
        state.current = { ...state.current, session: session('preparing', { progress: { done: 4_000_000, total: 12_500_000 } }) };
        return jsonResponse({ id: ID }, 202);
      },
      [`POST ${RESTORE}/apply`]: (init) => {
        bodies.apply.push(JSON.parse(String(init?.body)));
        state.current = { ...state.current, session: { ...(state.current.session as object), state: 'requested', code: '' } };
        return jsonResponse({ id: ID }, 202);
      },
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => jsonResponse({}),
      ...extra,
    },
  });
  return { state, bodies, mock };
}

/** A stand-in for XMLHttpRequest: the test drives progress and the answer; sent collects the bodies. */
class FakeXHR {
  static last: FakeXHR;
  static sent: Blob[] = [];
  upload: { onprogress: ((e: { loaded: number; total: number; lengthComputable: boolean }) => void) | null } = { onprogress: null };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onabort: (() => void) | null = null;
  status = 0;
  responseText = '';
  withCredentials = false;
  headers: Record<string, string> = {};
  url = '';
  aborted = false;
  open(_: string, url: string) {
    this.url = url;
  }
  setRequestHeader(k: string, v: string) {
    this.headers[k] = v;
  }
  send(body: Blob) {
    FakeXHR.sent.push(body);
    FakeXHR.last = this;
  }
  abort() {
    this.aborted = true;
    this.onabort?.();
  }
}
function stubXHR(): Blob[] {
  FakeXHR.sent = [];
  vi.stubGlobal('XMLHttpRequest', FakeXHR);
  return FakeXHR.sent;
}

/** Opens the assistant and starts the upload of a file of 2 MB. */
async function startUpload() {
  await click(section()!.querySelector('[data-restore-start]'));
  await click(button(openDialog(), 'Weiter'));
  await click(openDialog().querySelector('[data-restore-upload-option] input'));
  await chooseFile(openDialog().querySelector('[data-restore-file]')!, new File([new Uint8Array(2_000_000)], 'vereinos-core.tar.age'));
  await submit(openDialog().querySelector('form'));
  expect(view()).toBe('upload');
  return FakeXHR.last;
}

/** Ends the upload of xhr with the answer of the server. */
async function finishUpload(xhr: FakeXHR) {
  await act(async () => {
    xhr.status = 201;
    xhr.responseText = JSON.stringify({ id: ID });
    xhr.onload?.();
  });
  await settle();
}

beforeAll(async () => {
  stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(REPORT), [`GET ${RESTORE}`]: () => jsonResponse(status()) } });
  await warmUp(BACKUP_PATH);
});

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  onTestFinished(() => void vi.useRealTimers());
  vi.mocked(goTo).mockClear();
});

afterEach(() => {
  window.localStorage.clear();
  window.sessionStorage.clear();
});

/** Opens the page and the assistant, and goes to the identity of the oldest backup on the server. */
async function toIdentity() {
  await renderApp({ path: BACKUP_PATH });
  await settle();
  await click(section()!.querySelector('[data-restore-start]'));
  expect(view()).toBe('intro');
  await click(button(openDialog(), 'Weiter'));
  expect(view()).toBe('source');
  await click(openDialog().querySelector(`[data-restore-backup="${OLDEST}"] input`));
  await submit(openDialog().querySelector('form'));
  expect(view()).toBe('identity');
}

describe('restore section', () => {
  it('needs both the management of modules and of accounts', async () => {
    const { mock } = server(status(), {}, rightsOnly('core.modules.manage', 'core.system.read'));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()).toBeNull();
    expect(calls(mock)).not.toContain(`GET ${RESTORE}`);
  });

  it('stays away on a core without the restore', async () => {
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse(REPORT) } });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()).toBeNull();
    expect(main().querySelector('[role="alert"]')).toBeNull();
  });

  it('on a phone says it waits for a computer', async () => {
    setDevice(PHONE);
    server();
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()?.querySelector('[data-restore-desktop-only]')?.textContent).toContain('Die Wiederherstellung geht nur am Computer');
    expect(section()?.querySelector('[data-desktop-only-line]')?.textContent).toContain('Computer');
    expect(section()?.querySelector('[data-restore-start]')).toBeNull();
  });

  it('explains what it does and how it differs from importing data', async () => {
    server();
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(section()?.querySelector('h2')?.textContent).toBe('Wiederherstellen');
    await click(section()!.querySelector('[data-restore-start]'));
    const d = openDialog();
    expect(d.textContent).toContain('Alles, was seit dem Backup geändert wurde, geht verloren');
    expect(d.textContent).toContain('Module behalten ihre Daten');
    expect(d.querySelector('[data-restore-import] a')?.getAttribute('href')).toBe('/verwaltung/import');
    expect(button(d, 'Später')).toBeTruthy();
    expect(button(d, 'Jetzt nicht')).toBeTruthy();
  });

  it('checks a backup of the server, shows the preview, confirms with the passkey and follows the restore to the sign-in', async () => {
    stubWebAuthn();
    const srv = server();
    await toIdentity();
    const d = openDialog();
    // The list: newest first, with size and checksum.
    const field = d.querySelector<HTMLTextAreaElement>('textarea')!;
    expect(field.getAttribute('autocomplete')).toBe('off');
    expect(field.getAttribute('spellcheck')).toBe('false');
    await type(field, IDENTITY);
    await submit(d.querySelector('form'));
    expect(srv.bodies.prepare).toEqual([{ source: 'local', name: OLDEST, identity: IDENTITY }]);
    // The identity is gone from the page and was never stored.
    expect(document.body.innerHTML).not.toContain(IDENTITY);
    expect(stored()).not.toContain('AGE-SECRET-KEY');
    expect(view()).toBe('checking');
    expect(openDialog().querySelector('[data-restore-bar]')?.textContent).toContain('4 MB von 12,5 MB geprüft');

    srv.state.current = status({ session: session('ready', { preview: preview() }) });
    await tick();
    expect(view()).toBe('preview');
    const p = openDialog().querySelector('[data-restore-preview]')!;
    expect(p.querySelector('[data-restore-created]')?.textContent).toMatch(/01\.12\.2026.*\(vor \d+ Tagen\)/);
    expect(p.querySelector('[data-restore-versions]')?.textContent).toBe('im Backup 2026.11.12 (Datenstand 41), jetzt 2026.12.4 (Datenstand 43)');
    expect(p.querySelector('[data-restore-counts]')?.textContent).toBe('120 Mitglieder, 1 Zugang und 7 Dokumente im Postfach');
    expect(p.querySelector('[data-restore-warning]')?.textContent).toContain('Alles seit 01.12.2026');
    expect(p.querySelector('[data-restore-pre-backup="ok"]')).not.toBeNull();
    expect(p.querySelector('[data-restore-you="yes"]')).not.toBeNull();
    expect(p.querySelector('[data-restore-club-name]')).toBeNull();

    await submit(p as HTMLFormElement);
    // Always a fresh confirmation first.
    expect(srv.bodies.apply).toEqual([]);
    expect(document.body.textContent).toContain('Backup vom 01.12.2026');
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    expect(srv.bodies.apply).toEqual([{ id: ID }]);
    expect(view()).toBe('progress');
    expect(openDialog().querySelector('[data-restore-progress]')?.getAttribute('data-restore-progress')).toBe('waiting');

    srv.state.current = status({ session: session('running'), run: { id: ID, phase: 'restoring' } });
    await tick();
    const steps = () => [...openDialog().querySelectorAll('[data-restore-steps] li')].map((li) => `${li.getAttribute('data-step')}=${li.getAttribute('data-state')}`);
    expect(steps()).toEqual(['pre_backup=done', 'stop=done', 'restore=current', 'start=pending', 'health=pending']);

    // The core restarts: the page asks /vos/health until it answers.
    srv.state.get = () => {
      throw new TypeError('connection refused');
    };
    let healthy = false;
    const health = vi.fn(() => (healthy ? jsonResponse({ status: 'ok', version: 'v' }) : jsonResponse({}, 503)));
    const fetchMock = vi.mocked(fetch);
    const inner = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) => (String(input) === '/vos/health' ? health() : inner(input, init)));
    await tick();
    expect(openDialog().querySelector('[data-restore-progress]')?.getAttribute('data-restore-progress')).toBe('restarting');
    expect(openDialog().textContent).toContain('VereinOS startet neu');
    await tick();
    expect(health).toHaveBeenCalled();
    expect(goTo).not.toHaveBeenCalled();

    // Back with the backup: the sessions are gone. The page stays and offers the sign-in.
    healthy = true;
    srv.state.get = () => jsonResponse({ error: 'unauthenticated' }, 401);
    await tick();
    await settle();
    expect(goTo).not.toHaveBeenCalled();
    expect(view()).toBe('signIn');
    const note = openDialog().querySelector('[data-restore-sign-in]')!;
    expect(note.querySelector('[role="status"]')?.textContent).toBe(
      'Fertig, das Backup ist eingespielt. Du musst dich neu anmelden.Danach siehst du auf der Seite Backup das Ergebnis und was du jetzt prüfen solltest.',
    );
    expect(note.querySelector('.text-title-medium')?.textContent).toBe('Fertig, das Backup ist eingespielt. Du musst dich neu anmelden.');
    expect(document.activeElement).toBe(button(note, 'Zur Anmeldung'));
    expect(button(openDialog(), 'Zur Anmeldung')).toBeTruthy();
    expect([...openDialog().querySelectorAll('button')].map((b) => b.textContent)).not.toContain('Später');
    // Only the mark goes to sessionStorage; the sign-in then leads back here.
    expect(window.sessionStorage.getItem('vos.backupRestore.return')).toBe('1');
    expect(stored()).toBe('vos.backupRestore.return=1');
    // The page asks no more.
    const asked = calls(srv.mock).length;
    await tick();
    expect(calls(srv.mock).length).toBe(asked);

    // Escape closes the dialog: the page says the same and offers the same button.
    await act(async () => openDialog().dispatchEvent(new Event('cancel', { cancelable: true })));
    expect([...document.querySelectorAll('dialog')].some((e) => e.open)).toBe(false);
    const onPage = section()!.querySelector('[data-restore-sign-in]')!;
    expect(onPage.textContent).toContain('Fertig, das Backup ist eingespielt');
    expect(section()!.querySelector('[data-restore-show]')).toBeNull();
    expect(document.activeElement).toBe(button(onPage, 'Zur Anmeldung'));
    await click(button(onPage, 'Zur Anmeldung'));
    expect(goTo).toHaveBeenCalledWith('/anmelden');
  });

  it('"Later" keeps the checked session, the page offers to continue; "Not now" discards it', async () => {
    const srv = server(status({ session: session('ready', { preview: preview() }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const card = section()!.querySelector('[data-restore-prepared="ready"]')!;
    expect(card.textContent).toContain('Wiederherstellung vorbereitet');
    await click(card.querySelector('[data-restore-continue]'));
    expect(view()).toBe('preview');
    await click(openDialog().querySelector('[data-restore-later]'));
    expect([...document.querySelectorAll('dialog')].some((e) => e.open)).toBe(false);
    expect(calls(srv.mock)).not.toContain(`DELETE ${RESTORE}`);
    expect(section()!.querySelector('[data-restore-prepared]')).not.toBeNull();

    await click(section()!.querySelector('[data-restore-continue]'));
    await click(openDialog().querySelector('[data-restore-not-now]'));
    await settle();
    expect(calls(srv.mock)).toContain(`DELETE ${RESTORE}`);
    expect(section()!.querySelector('[data-restore-prepared]')).toBeNull();
    expect(section()!.querySelector('[data-restore-start]')).not.toBeNull();
  });

  for (const tc of [
    { code: 'no_identity_match', step: 'identity', text: 'Diese Identität passt nicht zu diesem Backup', help: '' },
    { code: 'corrupt', step: 'source', text: 'Das Backup ist beschädigt', help: '' },
    { code: 'not_core', step: 'source', text: 'Backup eines Moduls', help: '' },
    { code: 'schema_too_new', step: 'source', text: 'Aktualisiere VereinOS zuerst', help: '/hilfe/kern-update' },
    { code: 'other_installation', step: 'source', text: 'von einem anderen Server', help: '/hilfe/backup-wiederherstellen#probleme' },
  ]) {
    it(`a check that ends with ${tc.code} names it and goes back to ${tc.step}`, async () => {
      const srv = server();
      await toIdentity();
      await type(openDialog().querySelector('textarea')!, IDENTITY);
      await submit(openDialog().querySelector('form'));
      expect(view()).toBe('checking');
      srv.state.current = status({ session: session('failed', { code: tc.code }) });
      await tick();
      expect(view()).toBe(tc.step);
      expect(openDialog().querySelector('[data-restore-problem]')?.textContent).toContain(tc.text);
      // The help of the problem: its own page where the text promises it.
      const help = openDialog().querySelector('[data-restore-problem]')!.parentElement!.querySelector('a');
      expect(help?.getAttribute('href') ?? '').toBe(tc.help);
    });
  }

  it('refuses what is no identity before sending it', async () => {
    const srv = server();
    await toIdentity();
    await submit(openDialog().querySelector('form'));
    expect(openDialog().textContent).toContain('Füge zuerst die Identität ein');
    await type(openDialog().querySelector('textarea')!, 'mein passwort');
    await submit(openDialog().querySelector('form'));
    expect(openDialog().textContent).toContain('Das sieht nicht nach einer Identität aus');
    expect(srv.bodies.prepare).toEqual([]);
  });

  it('a backup of another installation on a fresh core needs the name of the club', async () => {
    stubWebAuthn();
    let accepted = false;
    const srv = server(status({ session: session('ready', { preview: preview({ same_installation: false, club_name_required: true }) }) }), {
      [`POST ${RESTORE}/apply`]: (init) => {
        const body = JSON.parse(String(init?.body)) as { club_name?: string };
        srv.bodies.apply.push(body);
        if (body.club_name !== 'Imkerverein Musterstadt') return jsonResponse({ error: 'club_name_mismatch' }, 422);
        accepted = true;
        return jsonResponse({ id: ID }, 202);
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-continue]'));
    const p = openDialog().querySelector<HTMLFormElement>('[data-restore-preview]')!;
    expect(p.querySelector('[data-restore-other]')).not.toBeNull();
    await submit(p);
    expect(p.textContent).toContain('Tippe zuerst den Namen des Vereins ab');
    expect(srv.bodies.apply).toEqual([]);
    await type(p.querySelector('[data-restore-club-name]')!, 'Kegelclub');
    await submit(p);
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    expect(p.textContent).toContain('Der Name stimmt nicht mit dem im Backup überein');
    await type(p.querySelector('[data-restore-club-name]')!, 'Imkerverein Musterstadt');
    await submit(p);
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    expect(accepted).toBe(true);
    expect(srv.bodies.apply.at(-1)).toEqual({ id: ID, club_name: 'Imkerverein Musterstadt' });
  });

  it('locks the restore when nobody in the backup could sign in', async () => {
    const srv = server(status({ session: session('ready', { preview: preview({ can_sign_in: false }) }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-continue]'));
    const apply = openDialog().querySelector('[data-restore-apply]')!;
    expect(apply.getAttribute('aria-disabled')).toBe('true');
    expect(openDialog().querySelector('[data-restore-nobody]')?.textContent).toContain('niemand Administration');
    await submit(openDialog().querySelector('[data-restore-preview]'));
    expect(srv.bodies.apply).toEqual([]);
    expect(document.body.textContent).not.toContain('Mit Passkey bestätigen');
  });

  it('says so when the server lacks vos-upgrade and nobody takes the order', async () => {
    stubWebAuthn();
    const srv = server(status({ available: false, pre_backup: 'off', session: session('ready', { preview: preview({ pre_backup: 'off', you_exist: false }) }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-continue]'));
    const d = openDialog();
    expect(d.querySelector('[data-restore-unavailable]')).not.toBeNull();
    expect(d.querySelector('[data-restore-pre-backup="off"]')?.textContent).toContain('kein Backup');
    expect(d.querySelector('[data-restore-you="no"]')).not.toBeNull();
    await submit(d.querySelector('[data-restore-preview]'));
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    expect(view()).toBe('progress');
    expect(d.querySelector('[data-step="pre_backup"]')?.getAttribute('data-state')).toBe('skipped');
    await tick();
    srv.state.current = status({ available: false, session: session('ready', { code: 'not_taken', preview: preview() }) });
    await tick();
    expect(view()).toBe('preview');
    expect(d.querySelector('[data-restore-problem]')?.textContent).toContain('Der Server hat den Auftrag nicht übernommen');
  });

  it('uploads a file with its progress, then asks for the identity', async () => {
    const sent = stubXHR();
    const srv = server();
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-start]'));
    await click(button(openDialog(), 'Weiter'));
    await click(openDialog().querySelector('[data-restore-upload-option] input'));
    await submit(openDialog().querySelector('form'));
    expect(openDialog().querySelector('[data-restore-problem]')?.textContent).toContain('Wähle zuerst eine Datei');
    const file = new File([new Uint8Array(2_000_000)], 'vereinos-core.tar.age');
    await chooseFile(openDialog().querySelector('[data-restore-file]')!, file);
    await submit(openDialog().querySelector('form'));
    expect(view()).toBe('upload');
    const xhr = FakeXHR.last;
    expect(xhr.url).toBe(`${RESTORE}/upload`);
    expect(xhr.headers['Content-Type']).toBe('application/octet-stream');
    expect(sent).toEqual([file]);
    await act(async () => xhr.upload.onprogress?.({ loaded: 1_000_000, total: 2_000_000, lengthComputable: true }));
    expect(openDialog().querySelector('[data-restore-bar]')?.textContent).toContain('1 MB von 2 MB hochgeladen');
    srv.state.current = status({ session: session('uploaded', { source: 'upload', name: '' }) });
    await act(async () => {
      xhr.status = 201;
      xhr.responseText = JSON.stringify({ id: ID });
      xhr.onload?.();
    });
    await settle();
    expect(view()).toBe('identity');
    await type(openDialog().querySelector('textarea')!, IDENTITY);
    await submit(openDialog().querySelector('form'));
    expect(srv.bodies.prepare).toEqual([{ source: 'upload', identity: IDENTITY }]);
  });

  it('refuses a file larger than the server takes before uploading it', async () => {
    server(status({ upload_max: 1_000_000 }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-start]'));
    await click(button(openDialog(), 'Weiter'));
    await click(openDialog().querySelector('[data-restore-upload-option] input'));
    await chooseFile(openDialog().querySelector('[data-restore-file]')!, new File([new Uint8Array(2_000_000)], 'x.tar.age'));
    await submit(openDialog().querySelector('form'));
    expect(view()).toBe('source');
    expect(openDialog().querySelector('[data-restore-problem]')?.getAttribute('data-restore-problem')).toBe('too_large');
  });

  it('shows the result of the last restore with reason, log and "Got it"', async () => {
    const result = {
      id: ID,
      outcome: 'rolled_back',
      code: 'health_timeout',
      step: 'health',
      started_at: '2026-12-10T10:00:00Z',
      finished_at: new Date().toISOString(),
      replays: 2,
      log: 'step health: timeout',
    };
    server(status({ result }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const card = top()!.querySelector('[data-restore-result="rolled_back"]')!;
    expect(card.textContent).toContain('Wiederherstellung zurückgenommen');
    expect(card.querySelector('[data-restore-reason]')?.textContent).toBe('Grund: VereinOS lief nach dem Start nicht richtig. (bei: Prüfen)');
    expect(card.querySelector('[data-restore-erasures]')?.textContent).toContain('2 Löschungen');
    expect(card.querySelector('[data-restore-log] pre')?.textContent).toBe('step health: timeout');
    expect(card.querySelector('[data-restore-log-download]')).not.toBeNull();
    await click(card.querySelector('[data-restore-ack]'));
    expect(main().querySelector('[data-restore-result]')).toBeNull();
    expect(stored()).toBe(`vos.backupRestore.seen=${ID}`);
    expect(document.activeElement).toBe(main().querySelector('h1'));
  });

  it('puts a result nobody confirmed at the top, before the banner, highlighted and with the focus', async () => {
    const result = { id: ID, outcome: 'restored', code: '', step: '', started_at: '', finished_at: new Date().toISOString(), replays: 1, log: 'ok' };
    server(status({ result }), { [`GET ${API}`]: () => jsonResponse({ ...REPORT, level: 'off', key: 'missing' }) });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const card = top()!.querySelector<HTMLElement>('[data-restore-result="restored"]')!;
    const banner = main().querySelector('[data-backup-banner]')!;
    expect(card.compareDocumentPosition(banner) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(main().querySelector('header')!.compareDocumentPosition(card) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(section()!.querySelector('[data-restore-result]')).toBeNull();
    expect(card.className).toContain('outline-primary');
    expect(document.activeElement).toBe(card.querySelector('h3'));
    expect(card.querySelector('h3')?.getAttribute('tabindex')).toBe('-1');
    // What to check now, with the way to the people; the line about the erasures stays.
    const checks = [...card.querySelectorAll('[data-restore-check] li')].map((li) => li.getAttribute('data-restore-check-item'));
    expect(checks).toEqual(['access', 'missing', 'documents']);
    expect(card.querySelector('[data-restore-check]')?.textContent).toContain('Gesperrte Zugänge sind wieder offen');
    expect(card.querySelector('[data-restore-check] a')?.getAttribute('href')).toBe('/verwaltung/personen');
    expect(card.querySelector('[data-restore-erasures]')?.textContent).toContain('1 Löschung');
    await click(card.querySelector('[data-restore-ack]'));
    expect(main().querySelector('[data-restore-result]')).toBeNull();
    expect(document.activeElement).toBe(main().querySelector('h1'));
  });

  it('puts the result at the top on a phone as well', async () => {
    setDevice(PHONE);
    const result = { id: ID, outcome: 'refused', code: 'busy', step: '', started_at: '', finished_at: new Date().toISOString(), replays: -1, log: '' };
    server(status({ result }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(top()!.querySelector('[data-restore-result="refused"]')).not.toBeNull();
  });

  it('keeps the texts of a result that changed nothing or failed', async () => {
    const texts: Record<string, string[]> = {};
    for (const outcome of ['refused', 'rolled_back', 'rollback_failed']) {
      const result = { id: `${ID}-${outcome}`, outcome, code: '', step: '', started_at: '', finished_at: new Date().toISOString(), replays: -1, log: '' };
      server(status({ result }));
      await renderApp({ path: BACKUP_PATH });
      await settle();
      const card = top()!.querySelector(`[data-restore-result="${outcome}"]`)!;
      expect(card.querySelector('[data-restore-check]')).toBeNull();
      texts[outcome] = [card.querySelector('h3')!.textContent!, card.querySelector('h3 + p')!.textContent!];
      expect(card.className).toContain(outcome === 'refused' ? 'outline-primary' : 'outline-error');
      unmountAll();
    }
    expect(texts).toMatchInlineSnapshot(`
      {
        "refused": [
          "Wiederherstellung abgelehnt, nichts geändert",
          "Der Server hat die Wiederherstellung abgelehnt. Es hat sich nichts geändert.",
        ],
        "rollback_failed": [
          "Wiederherstellung gescheitert – VereinOS braucht Hilfe",
          "Die Wiederherstellung ist gescheitert, und VereinOS konnte nicht von selbst zum vorigen Stand zurückkehren. VereinOS ist deshalb vielleicht nicht erreichbar. So geht es weiter:",
        ],
        "rolled_back": [
          "Wiederherstellung zurückgenommen",
          "Die Wiederherstellung ist gescheitert. VereinOS ist von selbst zum vorigen Stand zurückgekehrt; es hat sich nichts geändert.",
        ],
      }
    `);
  });

  it('names a failed rollback with its step', async () => {
    const result = { id: ID, outcome: 'rollback_failed', code: 'rollback_start', step: 'rollback', started_at: '', finished_at: '', replays: -1, log: '' };
    server(status({ result }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const card = top()!.querySelector('[data-restore-result="rollback_failed"]')!;
    expect(card.querySelector('[data-restore-reason]')?.textContent).toBe('Grund: Das Zurückkehren zum vorigen Stand scheiterte beim Schritt „Starten“.');
    expect(card.textContent).toContain('Es gibt kein Protokoll dazu');
  });

  it('shows a restore under way with its progress', async () => {
    server(status({ session: session('running'), run: { id: ID, phase: 'stopping' } }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-show]'));
    expect(view()).toBe('progress');
    expect(openDialog().querySelector('[data-step="stop"]')?.getAttribute('data-state')).toBe('current');
  });
  it('shows the same refusal of an uploaded backup twice in a row', async () => {
    stubXHR();
    const refused = () => status({ session: session('uploaded', { source: 'upload', name: '', code: 'no_identity_match' }) });
    const srv = server(status(), {
      [`POST ${RESTORE}/prepare`]: (init) => {
        srv.bodies.prepare.push(JSON.parse(String(init?.body)));
        // The core refuses within milliseconds: the page never sees "preparing".
        srv.state.current = refused();
        return jsonResponse({ id: ID }, 202);
      },
    });
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const xhr = await startUpload();
    srv.state.current = status({ session: session('uploaded', { source: 'upload', name: '' }) });
    await finishUpload(xhr);
    for (const round of [1, 2]) {
      expect(view()).toBe('identity');
      await type(openDialog().querySelector('textarea')!, IDENTITY);
      await submit(openDialog().querySelector('form'));
      expect(srv.bodies.prepare).toHaveLength(round);
      expect(openDialog().querySelector('[data-restore-problem]')?.textContent, `round ${round}`).toContain('Diese Identität passt nicht');
    }
  });

  it('ends the upload when the page goes away', async () => {
    stubXHR();
    server();
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const xhr = await startUpload();
    expect(xhr.aborted).toBe(false);
    unmountAll();
    expect(xhr.aborted).toBe(true);
  });

  it('"Cancel" stops the upload and ends the session; "Later" while uploading says why it stays', async () => {
    stubXHR();
    const srv = server();
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const xhr = await startUpload();
    await act(async () => openDialog().dispatchEvent(new Event('cancel', { cancelable: true })));
    expect(view()).toBe('upload');
    expect(openDialog().querySelector('[data-restore-upload-note]')?.textContent).toContain('Der Upload läuft noch');
    expect(document.activeElement).toBe(openDialog().querySelector('[data-restore-stop]'));
    await click(openDialog().querySelector('[data-restore-stop]'));
    await settle();
    expect(xhr.aborted).toBe(true);
    expect(calls(srv.mock)).toContain(`DELETE ${RESTORE}`);
    expect(view()).toBe('source');
  });

  it('names the current step in the status line and shows no server command when the core stays away', async () => {
    stubWebAuthn();
    const srv = server(status({ session: session('ready', { preview: preview() }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-continue]'));
    await submit(openDialog().querySelector('[data-restore-preview]'));
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    srv.state.current = status({ session: session('running'), run: { id: ID, phase: 'restoring' } });
    await tick();
    expect(openDialog().querySelector('[data-restore-status]')?.textContent).toBe('Die Wiederherstellung läuft … Schritt 3 von 5: Daten ersetzen.');
    srv.state.get = () => {
      throw new TypeError('connection refused');
    };
    const fetchMock = vi.mocked(fetch);
    const inner = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) => (String(input) === '/vos/health' ? jsonResponse({}, 503) : inner(input, init)));
    const now = Date.now();
    await tick();
    const later = vi.spyOn(Date, 'now').mockReturnValue(now + 11 * 60 * 1000);
    onTestFinished(() => later.mockRestore());
    await tick();
    const box = openDialog().querySelector('[data-restore-progress="lost"]')!;
    expect(box.textContent).toContain('Bitte sag der Person Bescheid, die den Server betreut');
    expect(openDialog().textContent).not.toMatch(/sudo|journalctl/);
    expect(box.querySelector('a[href="/hilfe/backup-wiederherstellen#probleme"]')).not.toBeNull();
  });

  it('shows a rolled back restore in the assistant when the page stays signed in', async () => {
    stubWebAuthn();
    const srv = server(status({ session: session('ready', { preview: preview() }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-continue]'));
    await submit(openDialog().querySelector('[data-restore-preview]'));
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    srv.state.current = status({
      result: { id: ID, outcome: 'rolled_back', code: 'restore_failed', step: 'restore', started_at: '', finished_at: new Date().toISOString(), replays: 0, log: 'x' },
    });
    await tick();
    expect(view()).toBe('result');
    expect(openDialog().querySelector('[data-restore-result="rolled_back"]')?.textContent).toContain('es hat sich nichts geändert');
    await click(openDialog().querySelector('[data-restore-ack]'));
    expect([...document.querySelectorAll('dialog')].some((e) => e.open)).toBe(false);
    expect(main().querySelector('[data-restore-result]')).toBeNull();
    expect(goTo).not.toHaveBeenCalled();
  });

  it('follows a restore under way after a reload to its result in the assistant', async () => {
    const srv = server(status({ session: session('requested') }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-show]'));
    expect(view()).toBe('progress');
    srv.state.current = status({
      result: { id: ID, outcome: 'rolled_back', code: 'restore_failed', step: 'restore', started_at: '', finished_at: new Date().toISOString(), replays: 0, log: 'x' },
    });
    await tick();
    expect(view()).toBe('result');
    await act(async () => openDialog().dispatchEvent(new Event('cancel', { cancelable: true })));
    expect(top()!.querySelector('[data-restore-result="rolled_back"]')).not.toBeNull();
    expect(section()!.querySelector('[data-restore-running]')).toBeNull();
  });

  it('closing the result of a rolled back restore puts it at the top in the colour of an error', async () => {
    stubWebAuthn();
    const srv = server(status({ session: session('ready', { preview: preview() }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-continue]'));
    await submit(openDialog().querySelector('[data-restore-preview]'));
    await click(button(document.body, 'Mit Passkey bestätigen'));
    await settle();
    srv.state.current = status({
      result: { id: ID, outcome: 'rolled_back', code: 'restore_failed', step: 'restore', started_at: '', finished_at: new Date().toISOString(), replays: 0, log: 'x' },
    });
    await tick();
    expect(view()).toBe('result');
    expect(top()!.querySelector('[data-restore-result]')).toBeNull();
    await act(async () => openDialog().dispatchEvent(new Event('cancel', { cancelable: true })));
    const card = top()!.querySelector<HTMLElement>('[data-restore-result="rolled_back"]')!;
    expect(card.className).toContain('outline-error');
    expect(document.activeElement).toBe(card.querySelector('h3'));
    expect(window.sessionStorage.getItem('vos.backupRestore.return')).toBeNull();
  });

  it('after a failed way back puts the next steps and the download of the log first', async () => {
    const result = { id: ID, outcome: 'rollback_failed', code: 'rollback_restore', step: 'rollback', started_at: '', finished_at: '', replays: -1, log: 'log' };
    server(status({ result }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    const card = top()!.querySelector('[data-restore-result="rollback_failed"]')!;
    expect(card.querySelector('[data-restore-next-steps]')?.textContent).toContain('Lade das Protokoll herunter');
    expect(card.querySelector('[data-restore-log-download]')?.className).not.toContain('border');
  });

  it('explains a version and keeps the numbers as details; a backup of another server gets its own warning', async () => {
    server(status({ session: session('ready', { preview: preview({ same_installation: false }) }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-continue]'));
    const p = openDialog().querySelector('[data-restore-preview]')!;
    expect(p.querySelector('[data-restore-version="older"]')?.textContent).toContain('Das ist in Ordnung');
    expect(p.querySelector('details [data-restore-versions]')).not.toBeNull();
    expect(p.querySelector('[data-restore-other]')?.closest('ul')).toBeNull();
    expect(p.querySelector('[data-restore-other]')?.textContent).toContain('Backup von einem anderen Server');
  });

  it('explains the identity and where to find it', async () => {
    server();
    await toIdentity();
    const d = openDialog();
    expect(d.textContent).toContain('Die Identität ist der geheime Schlüssel');
    expect(d.textContent).toContain('Passwortmanager');
    expect(d.querySelector('[data-restore-identity-lost]')?.textContent).toContain('Identität verloren?');
    expect(d.querySelector('a[href="/hilfe/backup-wiederherstellen#identitaet"]')).not.toBeNull();
  });

  it('points to the update of VereinOS for a backup of a newer version', async () => {
    server(status({ session: session('failed', { code: 'schema_too_new' }) }));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    await click(section()!.querySelector('[data-restore-start]'));
    expect(view()).toBe('source');
    expect(openDialog().querySelector('[data-restore-problem]')?.textContent).toContain('Aktualisiere VereinOS zuerst');
    const link = openDialog().querySelector('a[href="/hilfe/kern-update"]');
    expect(link?.textContent).toContain('So wird VereinOS aktualisiert');
  });

  it('tells who may manage modules but not accounts why there is no restore', async () => {
    server(status(), {}, rightsOnly('core.modules.manage', 'core.system.read'));
    await renderApp({ path: BACKUP_PATH });
    await settle();
    expect(main().querySelector('[data-restore-rights]')?.textContent).toContain('Module und Zugänge verwalten');
  });
});
