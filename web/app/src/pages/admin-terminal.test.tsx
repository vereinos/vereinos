import { act } from 'react';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { CONFIRM_HOLD_MS } from '@/components/terminal-confirm-dialog';
import { PHONE, setDevice } from '@/test/media';
import { stubWebAuthn } from '@/test/webauthn';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import {
  calls,
  click,
  expectForbidden,
  flush,
  jsonResponse,
  renderApp,
  rightsOnly,
  SIGNED_OUT,
  stubApi,
  type Rendered,
  warmUp,
} from '@/test/render';

const CHECK = 'GET /api/v1/terminal/check';
const T = de.admin.terminal;

/** The browser side of the WebSocket; the test plays the core. */
class FakeWebSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;
  static all: FakeWebSocket[] = [];

  readyState = FakeWebSocket.CONNECTING;
  binaryType = 'blob';
  sent: (string | Uint8Array)[] = [];
  closedWith: number | undefined;
  onopen: (() => void) | null = null;
  onmessage: ((ev: { data: unknown }) => void) | null = null;
  onclose: ((ev: { code: number }) => void) | null = null;
  onerror: (() => void) | null = null;

  constructor(readonly url: string) {
    FakeWebSocket.all.push(this);
  }

  send(data: string | Uint8Array) {
    this.sent.push(data);
  }

  close(code?: number) {
    this.closedWith = code;
    this.readyState = FakeWebSocket.CLOSED;
    queueMicrotask(() => this.onclose?.({ code: code ?? 1005 }));
  }

  // The core:
  async open() {
    await act(async () => {
      this.readyState = FakeWebSocket.OPEN;
      this.onopen?.();
    });
  }

  async output(text: string) {
    await act(async () => this.onmessage?.({ data: new TextEncoder().encode(text).buffer }));
  }

  async text(msg: unknown) {
    await act(async () => this.onmessage?.({ data: typeof msg === 'string' ? msg : JSON.stringify(msg) }));
  }

  async end(reason: string) {
    await act(async () => this.onmessage?.({ data: JSON.stringify({ type: 'end', reason }) }));
    await this.drop(1000);
  }

  async drop(code = 1006) {
    await act(async () => {
      this.readyState = FakeWebSocket.CLOSED;
      this.onclose?.({ code });
    });
  }

  /** What the browser sent as input, decoded; resize messages left out. */
  input(): string {
    return this.sent
      .filter((d): d is Uint8Array => typeof d !== 'string')
      .map((d) => new TextDecoder().decode(d))
      .join('');
  }
}

function stubSocket() {
  FakeWebSocket.all = [];
  vi.stubGlobal('WebSocket', FakeWebSocket);
}

type Routes = Record<string, (init?: RequestInit) => Response | Promise<Response>>;

const noContent = () => new Response(null, { status: 204 });
const error = (status: number, code: string) => () => jsonResponse({ error: code }, status);

async function until(app: Rendered, cond: () => boolean, what: string) {
  for (let i = 0; i < 50 && !cond(); i++) await flush();
  if (!cond()) throw new Error(`${what}; page: ${app.text()}`);
}

const phaseOf = (page: HTMLElement) => page.querySelector('[data-terminal-page]')?.getAttribute('data-terminal-page');
const phase = (app: Rendered) => phaseOf(app.container);
const status = (app: Rendered) => app.container.querySelector('[data-terminal-status]')?.textContent ?? '';
const button = (app: Rendered, name: string) =>
  [...app.container.querySelectorAll<HTMLElement>('button, a')].find((b) => b.textContent === name) ?? null;

async function openPage(check: () => Response | Promise<Response> = noContent, routes: Routes = {}) {
  stubSocket();
  const mock = stubApi({ routes: { [CHECK]: check, ...routes } });
  const app = await renderApp({ path: '/verwaltung/terminal' });
  await until(app, () => phase(app) === 'intro', 'no intro');
  return { app, mock };
}

/** Opens the terminal up to a connected WebSocket. */
async function connect(routes: Routes = {}) {
  const { app, mock } = await openPage(noContent, routes);
  await click(button(app, T.open));
  await until(app, () => FakeWebSocket.all.length === 1, 'no WebSocket');
  expect(phase(app)).toBe('connecting');
  const ws = FakeWebSocket.all[0]!;
  await ws.open();
  return { app, mock, ws };
}

// The page is a lazy chunk with xterm (app.tsx). Load it once before the
// first test: until() counts ticks, and a cold import under load takes
// more of them, so the first test saw only the loading text. warmUp waits
// until the page is there, which loads the chunk.
beforeAll(async () => {
  await warmUp('/verwaltung/terminal', undefined, (page) => phaseOf(page) === 'intro');
});

describe('the terminal on a phone', () => {
  it('opens no session before the exception', async () => {
    setDevice(PHONE);
    const { app, mock } = await openPage(noContent, { 'POST /api/v1/auth/desktop-view': noContent });
    expect(app.text()).toContain(T.warning);
    expect(app.container.querySelectorAll('main [data-desktop-only="terminal"]')).toHaveLength(1);
    // One notice only: it carries the reason of the phone hint itself.
    expect(app.container.querySelector('main [data-terminal-mobile]')).toBeNull();
    expect(app.container.querySelector('main [data-desktop-only="terminal"]')?.textContent).toContain(de.desktopOnly.textTerminal);
    expect(app.text()).not.toContain(de.desktopOnly.text);
    expect(button(app, T.open)).toBeNull();
    expect(button(app, T.notNow)).not.toBeNull();

    await click(button(app, 'Trotzdem in der Desktop-Ansicht öffnen'));
    await act(async () => document.querySelector<HTMLDialogElement>('dialog[open]')!.querySelector('form')!.requestSubmit());
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/auth/desktop-view');
    expect(app.container.querySelector('main [data-desktop-only]')).toBeNull();
    expect(app.container.querySelector('main [data-terminal-mobile]')?.textContent).toBe(T.mobile);
    expect(calls(mock)).not.toContain(CHECK);
    await click(button(app, T.open));
    await until(app, () => FakeWebSocket.all.length === 1, 'no WebSocket');
  });

  it('does not cut off a running session when the window turns compact', async () => {
    const { app, ws } = await connect();
    await act(async () => setDevice(PHONE));
    expect(phase(app)).toBe('connected');
    expect(ws.closedWith).toBeUndefined();
    expect(app.container.querySelector('main [data-desktop-only]')).toBeNull();
    await ws.end('idle');
    expect(app.container.querySelectorAll('main [data-desktop-only="terminal"]')).toHaveLength(1);
    expect(button(app, T.reconnect)).toBeNull();
  });
});

describe('the terminal page', () => {
  it('links its help before the session opens', async () => {
    const { app } = await openPage();
    expect(app.container.querySelector('main a[href="/hilfe/terminal"]')?.textContent).toContain(T.help);
  });

  it('runs intro → checking → connecting → connected → ended', async () => {
    let answer: (r: Response) => void = () => {};
    const { app } = await openPage(() => new Promise<Response>((resolve) => (answer = resolve)));
    expect(app.text()).toContain(T.warning);
    expect(app.text()).toContain(T.limitDuration);
    expect(button(app, T.notNow)?.getAttribute('href')).toBe('/verwaltung');

    await click(button(app, T.open));
    expect(phase(app)).toBe('checking');
    expect(FakeWebSocket.all).toHaveLength(0);
    await act(async () => answer(noContent()));
    await until(app, () => phase(app) === 'connecting', 'not connecting');
    expect(status(app)).toBe(T.connecting);

    const ws = FakeWebSocket.all[0]!;
    expect(ws.url).toBe(`ws://${window.location.host}/api/v1/terminal`);
    expect(ws.binaryType).toBe('arraybuffer');
    await ws.open();
    expect(phase(app)).toBe('connected');
    expect(document.activeElement?.classList.contains('xterm-helper-textarea')).toBe(true);
    await ws.output('hello from the shell');
    expect(app.container.querySelector('[data-terminal]')?.getAttribute('aria-label')).toBe(T.label);

    await ws.end('idle');
    expect(phase(app)).toBe('ended');
    expect(status(app)).toBe(T.end.idle);
    expect(button(app, T.reconnect)).not.toBeNull();
    expect(button(app, T.stop)).toBeNull();
  });

  it.each([
    ['idle', T.end.idle],
    ['max_duration', T.end.max_duration],
    ['session_ended', T.end.session_ended],
    ['account_locked', T.end.account_locked],
    ['right_revoked', T.end.right_revoked],
    ['shutdown', T.end.shutdown],
    ['exit', T.end.closed],
    ['closed', T.end.closed],
  ])('explains the end %s', async (reason, text) => {
    const { app, ws } = await connect();
    await ws.end(reason);
    expect(phase(app)).toBe('ended');
    expect(status(app)).toBe(text);
  });

  it.each(['invalid', 'client_gone', 'start_failed', 'something new'])('shows an error for the end %s', async (reason) => {
    const { app, ws } = await connect();
    await ws.end(reason);
    expect(phase(app)).toBe('error');
    expect(status(app)).toBe(T.error);
  });

  it('shows an error when the connection drops without an end message', async () => {
    const { app, ws } = await connect();
    await ws.drop();
    expect(phase(app)).toBe('error');
    expect(button(app, T.reconnect)).not.toBeNull();
  });

  it('reads the sign-in again after session_ended, so the guard sends to the sign-in', async () => {
    const { app, mock, ws } = await connect();
    const before = calls(mock).filter((c) => c === 'GET /api/v1/auth/status').length;
    mock.mockImplementation(async () => jsonResponse(SIGNED_OUT));
    await ws.end('session_ended');
    await flush();
    expect(calls(mock).filter((c) => c === 'GET /api/v1/auth/status').length).toBe(before + 1);
    await until(app, () => app.text().includes(de.auth.signIn.title), 'no sign-in page');
  });

  it('ends with 1000 on "Beenden" and connects again from the check', async () => {
    const { app, mock, ws } = await connect();
    const tip = document.getElementById(button(app, T.stop)!.getAttribute('aria-describedby')!);
    expect(tip?.textContent).toBe(de.hint.terminal.stop);
    await click(button(app, T.stop));
    await flush();
    expect(ws.closedWith).toBe(1000);
    expect(phase(app)).toBe('ended');
    expect(status(app)).toBe(T.end.closed);

    const checks = calls(mock).filter((c) => c === CHECK).length;
    await click(button(app, T.reconnect));
    await until(app, () => FakeWebSocket.all.length === 2, 'no second WebSocket');
    expect(calls(mock).filter((c) => c === CHECK).length).toBe(checks + 1);
  });

  it('shows already_open on 409 terminal_open and lets reconnect', async () => {
    const { app } = await openPage(error(409, 'terminal_open'));
    await click(button(app, T.open));
    await until(app, () => phase(app) === 'already_open', 'not already_open');
    expect(status(app)).toBe(T.alreadyOpen);
    expect(button(app, T.reconnect)).not.toBeNull();
    expect(FakeWebSocket.all).toHaveLength(0);
  });

  it('shows unavailable on 503 supervisor_off', async () => {
    const { app } = await openPage(error(503, 'supervisor_off'));
    await click(button(app, T.open));
    await until(app, () => phase(app) === 'unavailable', 'not unavailable');
    expect(status(app)).toBe(T.unavailable);
    expect(button(app, T.reconnect)).toBeNull();
    expect(button(app, T.toAdmin)?.getAttribute('href')).toBe('/verwaltung');
    expect(FakeWebSocket.all).toHaveLength(0);
  });

  it('shows Forbidden when the check answers 403 forbidden', async () => {
    const { app } = await openPage(error(403, 'forbidden'));
    await click(button(app, T.open));
    await until(app, () => app.container.querySelector('[data-forbidden]') !== null, 'no Forbidden');
    expectForbidden(app.container);
  });

  it('asks for a confirmation on reauth_required; cancelling goes back to the intro', async () => {
    const { app, mock } = await openPage(error(403, 'reauth_required'));
    await click(button(app, T.open));
    await until(app, () => phase(app) === 'reauth', 'not reauth');
    const dialog = document.querySelector('dialog[open]');
    expect(dialog?.textContent).toContain(de.auth.security.reauth.title);
    expect(dialog?.textContent).toContain(T.reauth);
    await click([...dialog!.querySelectorAll('button')].find((b) => b.textContent === de.auth.cancel) ?? null);
    await until(app, () => phase(app) === 'intro', 'not back at the intro');
    expect(FakeWebSocket.all).toHaveLength(0);
    expect(calls(mock).filter((c) => c === CHECK)).toHaveLength(1);
  });

  it('checks once more when the upgrade fails after a yes, to show why', async () => {
    let n = 0;
    const { app } = await openPage(() => (n++ === 0 ? noContent() : error(409, 'terminal_open')()));
    await click(button(app, T.open));
    await until(app, () => FakeWebSocket.all.length === 1, 'no WebSocket');
    await FakeWebSocket.all[0]!.drop();
    await until(app, () => phase(app) === 'already_open', 'not already_open');
    expect(FakeWebSocket.all).toHaveLength(1);
  });

  it('gives up after one more check that still says yes', async () => {
    const { app } = await openPage();
    await click(button(app, T.open));
    await until(app, () => FakeWebSocket.all.length === 1, 'no WebSocket');
    await FakeWebSocket.all[0]!.drop();
    await until(app, () => phase(app) === 'error', 'no error');
    expect(FakeWebSocket.all).toHaveLength(1);
  });

  it('passes Tab to the shell and leaves the terminal with Esc and then Tab', async () => {
    const { app, ws } = await connect();
    const textarea = app.container.querySelector<HTMLTextAreaElement>('[data-terminal] textarea')!;
    const press = async (key: string, init: KeyboardEventInit = {}) =>
      act(async () => {
        textarea.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }));
      });
    textarea.focus();

    await press('Tab', { keyCode: 9 });
    expect(ws.input()).toBe('\t');
    expect(document.activeElement).toBe(textarea);

    await press('Escape', { keyCode: 27 });
    await press('Tab', { keyCode: 9 });
    // The Esc reaches the shell, the Tab after it does not.
    expect(ws.input()).toBe('\t\x1b');
    expect(document.activeElement).toBe(button(app, T.stop));

    textarea.focus();
    await press('Escape', { keyCode: 27 });
    await press('Tab', { keyCode: 9, shiftKey: true });
    expect(document.activeElement?.closest('label')?.textContent).toBe(T.screenReader);
    expect(ws.input()).toBe('\t\x1b\x1b');
  });

  it('has a skip link between the switch and the terminal that jumps to "Beenden"', async () => {
    const { app } = await connect();
    const skip = button(app, T.skip)!;
    expect(skip.tagName).toBe('A');
    expect(skip.tabIndex).toBe(0);
    const toggle = [...app.container.querySelectorAll('label')].find((l) => l.textContent === T.screenReader)!.querySelector('input')!;
    const textarea = app.container.querySelector('[data-terminal] textarea')!;
    // In the tab order: switch, skip link, terminal.
    expect(toggle.compareDocumentPosition(skip) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(skip.compareDocumentPosition(textarea) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    // Visible with the focus only, then 48 px high.
    expect(skip.className).toContain('sr-only');
    expect(skip.className).toContain('focus:not-sr-only');
    expect(skip.className).toContain('focus:min-h-12');
    skip.focus();
    // Enter on a link is its click; the address stays as it is.
    const before = window.location.href;
    await click(skip);
    expect(document.activeElement).toBe(button(app, T.stop));
    expect(window.location.href).toBe(before);
  });

  it('jumps past the terminal to its end mark when no session runs', async () => {
    const { app, ws } = await connect();
    await ws.end('idle');
    expect(phase(app)).toBe('ended');
    expect(button(app, T.stop)).toBeNull();
    await click(button(app, T.skip));
    const mark = app.container.querySelector<HTMLElement>('[data-terminal-after]')!;
    expect(mark.tabIndex).toBe(-1);
    expect(document.activeElement).toBe(mark);
    // Named by its visible text, shown with a focus ring once focused.
    expect(mark.textContent).toBe(T.endMark);
    expect(mark.className).toContain('focus:not-sr-only');
    expect(mark.className).toContain('focus:outline-ring');
    const textarea = app.container.querySelector('[data-terminal] textarea')!;
    expect(textarea.compareDocumentPosition(mark) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('has the skip link and the end mark in German and English', () => {
    expect(de.admin.terminal.skip).toBe('Terminal überspringen');
    expect(en.admin.terminal.skip).toBe('Skip terminal');
    expect(de.admin.terminal.endMark).toBe('Ende des Terminals');
    expect(en.admin.terminal.endMark).toBe('End of the terminal');
  });

  it('sends the size as resize message once connected', async () => {
    // jsdom lays nothing out: a box of 814 × 408 px and cells of 8 × 17 px.
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(814);
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(408);
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 32 * 8, 17));
    const { ws } = await connect();
    expect(ws.sent).toEqual([JSON.stringify({ type: 'resize', rows: 24, cols: 100 })]);
  });

  it('switches the screen reader mode without storing it', async () => {
    const { app } = await connect();
    const toggle = [...app.container.querySelectorAll('label')].find((l) => l.textContent === T.screenReader)!.querySelector('input')!;
    await click(toggle);
    expect(toggle.checked).toBe(true);
    await until(app, () => app.container.querySelector('.xterm-accessibility') !== null, 'no accessibility tree');
    expect(window.localStorage.length).toBe(0);
  });
});

describe('the right core.terminal.use', () => {
  it('shows Forbidden on the route without it and never asks the core', async () => {
    stubSocket();
    const mock = stubApi({ rights: rightsOnly('core.members.read') });
    const app = await renderApp({ path: '/verwaltung/terminal' });
    await flush();
    expectForbidden(app.container);
    expect(calls(mock)).not.toContain(CHECK);
  });

  it.each([
    ['without it', rightsOnly('core.members.read'), false],
    ['with it', rightsOnly('core.terminal.use'), true],
  ])('the administration links to the terminal only %s', async (_, rights, shown) => {
    stubApi({ rights });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    await flush();
    const link = app.container.querySelector('main a[href="/verwaltung/terminal"]');
    expect(link !== null).toBe(shown);
    if (shown) expect(link?.textContent).toContain(de.nav.terminal);
  });
});

const ID = '0123456789abcdef0123456789abcdef';
const CONFIRM = `POST /api/v1/terminal/confirmations/${ID}`;
const REJECT = `DELETE /api/v1/terminal/confirmations/${ID}`;
const C = T.confirm;
const request = (over: Record<string, unknown> = {}) => ({
  type: 'confirm',
  id: ID,
  action: 'stop',
  module: 'imkerei',
  all: false,
  expires_at: '2026-11-10T14:32:00Z',
  ...over,
});
const confirmDialog = () => document.querySelector<HTMLDialogElement>('dialog[open][role="alertdialog"]');
const inDialog = (name: string) =>
  [...(confirmDialog()?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => b.textContent === name) ?? null;
const outcome = (app: Rendered) => app.container.querySelector('[data-terminal-confirm-outcome]')?.textContent ?? '';
/** Lets ms of fake time pass, by default until "Bestätigen" is released after the dialog opened or changed. */
const passHold = (ms = CONFIRM_HOLD_MS) => act(() => vi.advanceTimersByTimeAsync(ms));
const terminalFocused = () => document.activeElement?.classList.contains('xterm-helper-textarea') === true;

describe('a request of the shell', () => {
  // Fake time for the hold of "Bestätigen": waiting for it for real made the
  // block take seconds and run into the test timeout under load.
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('shows the action and the module, with the focus on "Ablehnen"', async () => {
    const { ws } = await connect();
    await ws.text(request());
    const dialog = confirmDialog();
    expect(dialog).not.toBeNull();
    expect(dialog?.querySelector('h2')?.textContent).toBe(C.title);
    expect(dialog?.querySelector('[data-confirm-action]')?.textContent).toBe('Modul imkerei anhalten');
    expect(dialog?.textContent).toContain(C.until.replace('{{time}}', new Intl.DateTimeFormat('de', { timeStyle: 'short' }).format(new Date('2026-11-10T14:32:00Z'))));
    expect(document.activeElement).toBe(inDialog(C.reject));
  });

  it.each([
    [{ action: 'start' }, 'Modul imkerei starten'],
    [{ action: 'backup' }, 'Modul imkerei sichern'],
    [{ action: 'backup', module: '', all: true }, 'Alle Module sichern'],
  ])('names the action %j', async (over, text) => {
    const { ws } = await connect();
    await ws.text(request(over));
    expect(confirmDialog()?.querySelector('[data-confirm-action]')?.textContent).toBe(text);
  });

  it('lists the module updates of a transport and confirms exactly its plan', async () => {
    const PLAN = 'ab'.repeat(32);
    const bodies: unknown[] = [];
    const { ws } = await connect({
      [CONFIRM]: (init) => {
        bodies.push(JSON.parse(String(init?.body)));
        return jsonResponse({ job: { id: 'j' } }, 202);
      },
    });
    await ws.text(
      request({
        action: 'transport',
        module: '',
        plan_id: PLAN,
        with_departments: false,
        structure: [],
        steps: [
          { module: 'imkerei', from: '2026.10.0', to: '2026.11.0' },
          { module: 'kasse', from: '2026.10.1', to: '2026.11.0' },
        ],
        roles: [],
      }),
    );
    const dialog = confirmDialog();
    expect(dialog?.querySelector('[data-confirm-action]')?.textContent).toBe(C.action.transport);
    const items = [...(dialog?.querySelectorAll('[data-confirm-steps] li') ?? [])].map((li) => li.textContent);
    expect(items).toEqual(['Modul imkerei: 2026.10.0 → 2026.11.0', 'Modul kasse: 2026.10.1 → 2026.11.0']);
    const list = dialog?.querySelector('[data-confirm-steps]');
    const label = list?.getAttribute('aria-labelledby');
    expect(label && document.getElementById(label)?.textContent).toBe(C.action.transport);
    expect(dialog?.textContent).toContain(C.transport.backup);
    expect(document.activeElement).toBe(inDialog(C.reject));
    await passHold();
    await click(inDialog(C.confirm));
    expect(bodies).toEqual([{ action: 'transport', module: '', all: false, plan_id: PLAN }]);
  });

  it('lists the role steps of a transport with the rights that go and the number of accounts', async () => {
    const { ws } = await connect();
    await ws.text(
      request({
        action: 'transport',
        module: '',
        plan_id: 'ab'.repeat(32),
        with_departments: false,
        structure: [],
        steps: [],
        roles: [
          { kind: 'role_create', role: 'kasse', name: 'Kasse\u202e', add: ['core.members.read'], remove: [] },
          { kind: 'role_update', role: 'imker', name: '', add: [], remove: ['imkerei.staende.schreiben'], holders: 2 },
        ],
      }),
    );
    const dialog = confirmDialog()!;
    const roles = [...dialog.querySelectorAll('[data-transport-roles] > li')];
    expect(roles.map((li) => li.getAttribute('data-role'))).toEqual(['kasse', 'imker']);
    expect(roles[0]!.textContent).toContain('„Kasse\\u202e“');
    expect(roles[0]!.textContent).not.toContain('\u202e');
    const lost = roles[1]!.querySelector('[data-role-remove]');
    expect(lost?.textContent).toContain('imkerei.staende.schreiben');
    expect(lost?.textContent).toContain('(2 Personen)');
    expect(dialog.querySelector('[data-confirm-steps]')).toBeNull();
  });

  it('says when the roles were applied but the module updates did not start', async () => {
    const { ws } = await connect({ [CONFIRM]: () => jsonResponse({ error: 'roles_applied_only' }, 409) });
    await ws.text(request({ action: 'transport', module: '', plan_id: 'ab'.repeat(32), with_departments: false, structure: [], steps: [], roles: [
      { kind: 'role_create', role: 'kasse', name: 'Kasse', add: [], remove: [] },
    ] }));
    await passHold();
    await click(inDialog(C.confirm));
    expect(confirmDialog()?.querySelector('[data-confirm-problem]')?.textContent).toBe(C.problem.rolesAppliedOnly);
  });

  it('lists the structure steps with their reach and confirms only when every box is ticked', async () => {
    const PLAN = 'ab'.repeat(32);
    const bodies: unknown[] = [];
    const { ws } = await connect({
      [CONFIRM]: (init) => {
        bodies.push(JSON.parse(String(init?.body)));
        return jsonResponse({ job: null }, 202);
      },
    });
    const bind = { kind: 'role_group_bind', department: '', fee_type: '', group: 'fb', parent: '', group_kind: '', role: 'imker', name: '', rule: null };
    await ws.text(
      request({
        action: 'transport',
        module: '',
        plan_id: PLAN,
        with_departments: true,
        steps: [],
        roles: [],
        structure: [
          { ...bind, kind: 'group_create', role: '', name: 'Fußball\u202e', group_kind: 'rule', rule: [{ department: 'fussball', subtree: true, fee_type: '' }], sensitive: [] },
          { ...bind, reach: 3, confirm: 'imker@fb', sensitive: ['core.roles.write'] },
          { ...bind, kind: 'group_update', role: '', group: 'aktive', reach: 0, confirm: 'group:aktive', sensitive: [] },
        ],
      }),
    );
    const dialog = confirmDialog()!;
    const section = dialog.querySelector('[data-confirm-structure]')!;
    expect(section.textContent).toContain(C.transport.withDepartments);
    const items = [...section.querySelectorAll('[data-transport-structure] > li')];
    expect(items[0]!.textContent).toContain('„Fußball\\u202e“');
    expect(items[0]!.textContent).toContain('fussball mit Unterabteilungen');
    expect(items[1]!.querySelector('[data-structure-warning]')?.textContent).toContain(de.roles.rightShort.core_roles_write);
    const boxes = [...section.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    expect(boxes.map((b) => b.closest('label')!.textContent)).toEqual(['Wirkt für 3 Personen – bestätigt', 'Wirkt noch für niemanden – bestätigt']);
    await passHold();
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBe('true');
    await click(inDialog(C.confirm));
    expect(bodies).toEqual([]);
    await click(boxes[0]!);
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBe('true');
    await click(boxes[1]!);
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBeNull();
    await click(inDialog(C.confirm));
    expect(bodies).toEqual([
      { action: 'transport', module: '', all: false, plan_id: PLAN, confirm_structure: true, confirm_reach: { 'imker@fb': 3, 'group:aktive': 0 } },
    ]);
  });

  it('says when the numbers changed since the request', async () => {
    const { ws } = await connect({ [CONFIRM]: () => jsonResponse({ error: 'confirmation_required' }, 409) });
    await ws.text(request({ action: 'transport', module: '', plan_id: 'ab'.repeat(32), with_departments: false, steps: [], roles: [], structure: [
      { kind: 'role_group_bind', department: '', fee_type: '', group: 'fb', parent: '', group_kind: '', role: 'imker', name: '', rule: null, sensitive: [], reach: 1, confirm: 'imker@fb' },
    ] }));
    await passHold();
    await click(confirmDialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!);
    await click(inDialog(C.confirm));
    expect(confirmDialog()?.querySelector('[data-confirm-problem]')?.textContent).toBe(C.problem.confirmationRequired);
  });

  it('confirms with the stored action; confirm_closed closes it and the focus goes back to the terminal', async () => {
    let answer: (r: Response) => void = () => {};
    const bodies: unknown[] = [];
    const { app, mock, ws } = await connect({
      [CONFIRM]: (init) => {
        bodies.push(JSON.parse(String(init?.body)));
        return new Promise<Response>((resolve) => (answer = resolve));
      },
    });
    await ws.text(request());
    await passHold();
    const confirm = inDialog(C.confirm)!;
    await click(confirm);
    expect(bodies).toEqual([{ action: 'stop', module: 'imkerei', all: false }]);
    // While it waits, the button is disabled and a second click sends nothing.
    expect(confirmDialog()?.querySelector('button[aria-disabled="true"]')).not.toBeNull();
    await click(confirmDialog()!.querySelector('button[aria-disabled="true"]'));
    expect(calls(mock).filter((c) => c === CONFIRM)).toHaveLength(1);
    await act(async () => answer(jsonResponse({ job: { id: 'j' } }, 202)));
    await ws.text({ type: 'confirm_closed', id: ID, state: 'confirmed' });
    await flush();
    expect(confirmDialog()).toBeNull();
    expect(outcome(app)).toBe(C.outcome.confirmed);
    expect(terminalFocused()).toBe(true);
    expect(phase(app)).toBe('connected');
  });

  it('asks for a fresh confirmation on reauth_required and then tries once more', async () => {
    stubWebAuthn();
    let n = 0;
    const { mock, ws } = await connect({
      [CONFIRM]: () => (n++ === 0 ? jsonResponse({ error: 'reauth_required' }, 403) : jsonResponse({ job: { id: 'j' } }, 202)),
      'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
      'POST /api/v1/auth/reauth/finish': () => jsonResponse({}),
    });
    await ws.text(request());
    await passHold();
    await click(inDialog(C.confirm));
    await flush();
    const reauth = [...document.querySelectorAll('dialog[open]')].find((d) => d.getAttribute('role') !== 'alertdialog');
    expect(reauth?.textContent).toContain(de.auth.security.reauth.title);
    expect(reauth?.textContent).toContain(C.reauth);
    await click([...reauth!.querySelectorAll('button')].find((b) => b.textContent?.includes(de.auth.security.reauth.passkey)) ?? null);
    await flush();
    await flush();
    expect(calls(mock).filter((c) => c === CONFIRM)).toHaveLength(2);
  });

  it.each([
    ['Ablehnen', async () => click(inDialog(C.reject))],
    [
      'Escape',
      async () =>
        act(async () => {
          confirmDialog()!.dispatchEvent(new Event('cancel', { cancelable: true }));
        }),
    ],
  ])('rejects with %s', async (_, reject) => {
    const { app, mock, ws } = await connect({ [REJECT]: () => new Response(null, { status: 204 }) });
    await ws.text(request());
    await reject();
    await flush();
    expect(calls(mock)).toContain(REJECT);
    expect(calls(mock)).not.toContain(CONFIRM);
    expect(confirmDialog()).toBeNull();
    expect(outcome(app)).toBe(C.outcome.rejected);
    expect(terminalFocused()).toBe(true);
  });

  it.each([
    [409, 'confirmation_closed', C.problem.closed],
    [409, 'busy', C.problem.busy],
    [409, 'plan_changed', C.problem.planChanged],
  ])('explains %i %s in the dialog only', async (status, code, text) => {
    const { app, ws } = await connect({ [CONFIRM]: () => jsonResponse({ error: code }, status) });
    await ws.text(request());
    await passHold();
    await click(inDialog(C.confirm));
    await flush();
    expect(confirmDialog()?.querySelector('[data-confirm-problem]')?.textContent).toBe(text);
    expect(outcome(app)).toBe('');
    expect(document.body.textContent?.split(text)).toHaveLength(2);
  });

  it('closes on 410 and says "expired" once, in the status of the page after the dialog closed', async () => {
    const { app, ws } = await connect({ [CONFIRM]: () => jsonResponse({ error: 'confirmation_expired' }, 410) });
    await ws.text(request());
    await passHold();
    const region = app.container.querySelector<HTMLElement>('[data-terminal-confirm-outcome]')!;
    expect(region.getAttribute('role')).toBe('status');
    // Filled only after the modal dialog closed, which makes the page inert while open.
    const atClose: string[] = [];
    const close = HTMLDialogElement.prototype.close;
    vi.spyOn(HTMLDialogElement.prototype, 'close').mockImplementation(function (this: HTMLDialogElement) {
      atClose.push(region.textContent ?? '');
      close.call(this);
    });
    await click(inDialog(C.confirm));
    await flush();
    expect(atClose).toEqual(['']);
    expect(confirmDialog()).toBeNull();
    expect(region.closest('[inert]')).toBeNull();
    expect(outcome(app)).toBe(C.outcome.expired);
    expect(document.body.textContent?.match(/abgelaufen/g)).toHaveLength(1);
  });

  it('empties the status when the next request opens, so the same outcome is read out again', async () => {
    const { app, ws } = await connect({ [REJECT]: () => new Response(null, { status: 204 }) });
    await ws.text(request());
    await click(inDialog(C.reject));
    await flush();
    expect(outcome(app)).toBe(C.outcome.rejected);
    await ws.text(request());
    expect(confirmDialog()).not.toBeNull();
    expect(outcome(app)).toBe('');
    await click(inDialog(C.reject));
    await flush();
    expect(confirmDialog()).toBeNull();
    expect(outcome(app)).toBe(C.outcome.rejected);
  });

  it('holds "Bestätigen" for a moment after it opens and after its content changes', async () => {
    const { mock, ws } = await connect({ [CONFIRM]: () => jsonResponse({ job: { id: 'j' } }, 202) });
    await ws.text(request({ action: 'backup' }));
    await flush();
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBe('true');
    await click(inDialog(C.confirm));
    expect(calls(mock)).not.toContain(CONFIRM);
    // Held up to the last millisecond, released right after.
    await passHold(CONFIRM_HOLD_MS - 1);
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBe('true');
    await click(inDialog(C.confirm));
    expect(calls(mock)).not.toContain(CONFIRM);
    await passHold(1);
    expect(inDialog(C.confirm)?.hasAttribute('aria-disabled')).toBe(false);
    // The shell swaps its request: the button is held again, without the dialog closing.
    await ws.text(request({ action: 'stop' }));
    expect(confirmDialog()?.querySelector('[data-confirm-action]')?.textContent).toBe('Modul imkerei anhalten');
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBe('true');
    await click(inDialog(C.confirm));
    expect(calls(mock)).not.toContain(CONFIRM);
    // The hold starts anew with the swap.
    await passHold(CONFIRM_HOLD_MS - 1);
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBe('true');
    // Closed and opened again: held as well.
    await ws.text({ type: 'confirm_closed', id: ID, state: 'cancelled' });
    await flush();
    await ws.text(request({ id: 'e'.repeat(32), action: 'stop' }));
    expect(inDialog(C.confirm)?.getAttribute('aria-disabled')).toBe('true');
    await passHold();
    await click(inDialog(C.confirm));
    expect(calls(mock)).toContain(`POST /api/v1/terminal/confirmations/${'e'.repeat(32)}`);
  });

  it('closes on confirm_closed of the shell, e.g. Ctrl-C, and ignores one of another request', async () => {
    const { app, ws } = await connect();
    await ws.text(request());
    await ws.text({ type: 'confirm_closed', id: 'f'.repeat(32), state: 'cancelled' });
    expect(confirmDialog()).not.toBeNull();
    await ws.text({ type: 'confirm_closed', id: ID, state: 'cancelled' });
    await flush();
    expect(confirmDialog()).toBeNull();
    expect(outcome(app)).toBe(C.outcome.cancelled);
  });

  it.each([
    ['broken JSON', '{"type":"confirm",'],
    ['an unknown type', JSON.stringify({ type: 'paste', text: 'rm -rf /' })],
    ['an unknown action', JSON.stringify(request({ action: 'remove' }))],
    ['an extra field', JSON.stringify(request({ command: 'x' }))],
  ])('ignores %s without ending the terminal', async (_, text) => {
    const { app, ws } = await connect();
    await ws.text(text);
    expect(confirmDialog()).toBeNull();
    expect(phase(app)).toBe('connected');
    await ws.output('still here');
    expect(phase(app)).toBe('connected');
  });

  it('drops the dialog when the terminal ends', async () => {
    const { app, ws } = await connect();
    await ws.text(request());
    await ws.end('idle');
    expect(confirmDialog()).toBeNull();
    expect(phase(app)).toBe('ended');
  });
});
