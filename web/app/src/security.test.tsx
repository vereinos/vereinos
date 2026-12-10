import { act } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { groupSecret } from '@/components/totp-dialog';
import { goTo } from '@/lib/reload';
import { renderMembersApp } from '@/test/members';
import { calls, click, flush, jsonResponse, renderApp, SIGNED_IN, SIGNED_OUT, stubApi, settingsButton } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

const WITH_FACTORS = (passkeys: number, totp: boolean) => ({
  ...SIGNED_IN,
  account: { ...SIGNED_IN.account, factors: { passkeys, totp } },
});

const KEY_A: Record<string, unknown> = { id: 'a', name: '', created_at: '2026-10-01T08:00:00Z', last_used_at: null, synced: false };
const KEY_B: Record<string, unknown> = { id: 'b', name: 'Handy', created_at: '2026-10-02T08:00:00Z', last_used_at: '2026-10-20T08:00:00Z', synced: true };

function button(root: ParentNode, text: string) {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text || e.getAttribute('aria-label') === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

async function type(input: HTMLInputElement | null | undefined, value: string) {
  if (!input) throw new Error('input not found');
  await act(async () => {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
    setter.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

async function submit(form: HTMLFormElement | null | undefined) {
  if (!form) throw new Error('form not found');
  await act(async () => {
    form.requestSubmit();
  });
}

function body(init?: RequestInit) {
  return JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
}

describe('security page', () => {
  it('is reachable from the settings menu and focuses its heading', async () => {
    stubApi({ status: WITH_FACTORS(1, false), routes: { 'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }) } });
    const { container } = await renderApp();
    await flush();
    await click(settingsButton(container));
    const link = [...container.querySelectorAll('a')].find((a) => a.textContent === 'Sicherheit');
    expect(link?.getAttribute('href')).toBe('/konto/sicherheit');
    await click(link!);
    await flush();
    const h1 = container.querySelector('h1');
    expect(h1?.textContent).toBe('Sicherheit');
    expect(document.activeElement).toBe(h1);
    expect(document.title).toBe('Sicherheit – VereinOS');
  });

  it('lists, renames and removes passkeys', async () => {
    let keys = [KEY_A, KEY_B];
    const fetchMock = stubApi({
      status: WITH_FACTORS(2, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: keys }),
        'PATCH /api/v1/auth/passkeys/a': () => {
          keys = [{ ...KEY_A, name: 'Laptop' }, KEY_B];
          return jsonResponse({});
        },
        'DELETE /api/v1/auth/passkeys/b': () => {
          keys = keys.filter((k) => k.id !== 'b');
          return jsonResponse({});
        },
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    const text = container.textContent ?? '';
    expect(text).toContain('Passkey vom 01.10.2026');
    expect(text).toContain('Handy');
    expect(text).toContain('synchronisiert');
    expect(text).toContain('zuletzt genutzt am 20.10.2026');
    expect(text).toContain('noch nicht zum Anmelden genutzt');

    // Rename the first one.
    const rename = button(container, 'Passkey vom 01.10.2026 umbenennen');
    rename.focus();
    await click(rename);
    const dialog = openDialog();
    expect(document.activeElement).toBe(dialog.querySelector('h2'));
    expect(dialog.textContent).toContain('Kein Klarname nötig');
    await type(dialog.querySelector<HTMLInputElement>('input[name="name"]'), ' Laptop ');
    await submit(dialog.querySelector('form'));
    await flush();
    const patch = fetchMock.mock.calls.find(([u, i]) => u === '/api/v1/auth/passkeys/a' && i?.method === 'PATCH')?.[1];
    expect(body(patch)).toEqual({ name: 'Laptop' });
    expect(new Headers(patch?.headers).get('Content-Type')).toBe('application/json');
    expect(container.textContent).toContain('Laptop');
    expect(container.querySelector('[aria-live="polite"]')?.textContent).toBe('Der Passkey wurde umbenannt.');
    expect(document.activeElement).toBe(rename);

    // Remove the second one after confirming; its tooltip says what follows.
    const handy = button(container, 'Handy entfernen');
    const described = handy.getAttribute('aria-describedby')!.split(' ');
    expect(described.map((id) => document.getElementById(id)?.textContent)).toEqual([
      'Mit diesem Passkey kann sich danach niemand mehr anmelden.',
    ]);
    await click(handy);
    const confirm = openDialog();
    expect(confirm.textContent).toContain('„Handy“ kann danach nicht mehr');
    await click(button(confirm, 'Entfernen'));
    await flush();
    expect(calls(fetchMock)).toContain('DELETE /api/v1/auth/passkeys/b');
    expect(container.querySelector('[aria-live="polite"]')?.textContent).toBe('Der Passkey wurde entfernt.');
    expect(container.textContent).not.toContain('Handy');

    // The last one cannot be removed, and the page and its tooltip say why.
    const remove = button(container, 'Laptop entfernen');
    expect(remove.getAttribute('aria-disabled')).toBe('true');
    const reason = document.getElementById(remove.getAttribute('aria-describedby')!);
    expect(reason?.textContent).toContain('Den letzten Passkey kannst du nicht entfernen');
    const tip = remove.nextElementSibling as HTMLElement;
    expect(tip.getAttribute('role')).toBe('tooltip');
    expect(tip.getAttribute('aria-hidden')).toBe('true');
    expect(tip.textContent).toBe(reason?.textContent);
    await click(remove);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(calls(fetchMock)).not.toContain('DELETE /api/v1/auth/passkeys/a');
  });

  it('shows the server reason for an invalid name', async () => {
    stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_B] }),
        'PATCH /api/v1/auth/passkeys/b': () => jsonResponse({ error: 'invalid', fields: { name: 'too_long' } }, 400),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(container, 'Handy umbenennen'));
    const dialog = openDialog();
    await submit(dialog.querySelector('form'));
    await flush();
    const input = dialog.querySelector<HTMLInputElement>('input[name="name"]')!;
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(dialog.querySelector('[aria-live="assertive"]')?.textContent).toContain('höchstens 64 Zeichen');
  });

  it('adds a passkey', async () => {
    let keys = [KEY_A];
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: keys }),
        'POST /api/v1/auth/passkeys/begin': () => jsonResponse({ ceremony: 'c3', options: { challenge: 'n' } }),
        'POST /api/v1/auth/passkeys/finish': () => {
          keys = [KEY_A, { ...KEY_B, name: 'Laptop' }];
          return jsonResponse({});
        },
      },
    });
    const webauthn = stubWebAuthn();
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(container, 'Passkey hinzufügen'));
    const dialog = openDialog();
    await type(dialog.querySelector<HTMLInputElement>('input[name="name"]'), 'Laptop');
    await submit(dialog.querySelector('form'));
    await flush();
    expect(webauthn.create).toHaveBeenCalledWith({ publicKey: { parsed: { challenge: 'n' } }, signal: expect.any(AbortSignal) });
    const finish = fetchMock.mock.calls.find(([u]) => u === '/api/v1/auth/passkeys/finish')?.[1];
    expect(body(finish)).toEqual({ ceremony: 'c3', credential: { id: 'new-cred' }, name: 'Laptop' });
    expect(dialog.open).toBe(false);
    expect(container.textContent).toContain('Laptop');
    expect(button(container, 'Laptop entfernen').disabled).toBe(false);
  });

  it('shows a failed add inside the dialog', async () => {
    stubApi({
      status: WITH_FACTORS(20, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A, KEY_B] }),
        'POST /api/v1/auth/passkeys/begin': () => jsonResponse({ error: 'too_many_passkeys' }, 409),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(container, 'Passkey hinzufügen'));
    const dialog = openDialog();
    await submit(dialog.querySelector('form'));
    await flush();
    expect(dialog.open).toBe(true);
    expect(dialog.querySelector('[aria-live="assertive"]')?.textContent).toContain('Mehr als 20 Passkeys');
  });

  it('asks for a confirmation on 403 and repeats the action', async () => {
    let fresh = false;
    let deleted = 0;
    const fetchMock = stubApi({
      status: WITH_FACTORS(2, true),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: deleted ? [KEY_A] : [KEY_A, KEY_B] }),
        'DELETE /api/v1/auth/passkeys/b': () => {
          if (!fresh) return jsonResponse({ error: 'reauth_required' }, 403);
          deleted++;
          return jsonResponse({});
        },
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          fresh = true;
          return jsonResponse({});
        },
        'POST /api/v1/auth/reauth/totp': () => jsonResponse({ error: 'totp_invalid' }, 401),
      },
    });
    const webauthn = stubWebAuthn();
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(container, 'Handy entfernen'));
    await click(button(openDialog(), 'Entfernen'));
    await flush();

    const reauth = openDialog();
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    expect(reauth.textContent).toContain('Die Bestätigung gilt 10 Minuten.');
    expect(document.activeElement).toBe(reauth.querySelector('h2'));
    // With TOTP set up, a code works as well; a wrong one is announced.
    await type(reauth.querySelector<HTMLInputElement>('input[name="code"]'), '123456');
    await submit(reauth.querySelector('form'));
    await flush();
    expect(reauth.querySelector('[aria-live="assertive"]')?.textContent).toContain('Der Code stimmt nicht');
    expect(deleted).toBe(0);

    await click(button(reauth, 'Mit Passkey bestätigen'));
    await flush();
    expect(webauthn.get).toHaveBeenCalledWith({ publicKey: { parsed: { challenge: 'r' } }, signal: expect.any(AbortSignal) });
    expect(reauth.open).toBe(false);
    expect(deleted).toBe(1);
    expect(calls(fetchMock).filter((c) => c === 'DELETE /api/v1/auth/passkeys/b')).toHaveLength(2);
    expect(container.querySelector('[aria-live="polite"]')?.textContent).toBe('Der Passkey wurde entfernt.');
  });

  it('checks a code only once on a double click and words the lock neutrally', async () => {
    let answer: (r: Response) => void = () => {};
    const fetchMock = stubApi({
      status: WITH_FACTORS(2, true),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A, KEY_B] }),
        'DELETE /api/v1/auth/passkeys/b': () => jsonResponse({ error: 'reauth_required' }, 403),
        'POST /api/v1/auth/reauth/totp': () => new Promise<Response>((resolve) => (answer = resolve)),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(container, 'Handy entfernen'));
    await click(button(openDialog(), 'Entfernen'));
    await flush();

    const reauth = openDialog();
    await type(reauth.querySelector<HTMLInputElement>('input[name="code"]'), '123456');
    const confirm = button(reauth, 'Mit Code bestätigen');
    confirm.focus();
    // Two clicks before React renders again: the second must not send.
    await act(async () => {
      confirm.click();
      confirm.click();
    });
    expect(calls(fetchMock).filter((c) => c === 'POST /api/v1/auth/reauth/totp')).toHaveLength(1);
    expect(confirm.textContent).toBe('Wird geprüft …');
    expect(confirm.getAttribute('aria-disabled')).toBe('true');
    expect(confirm.disabled).toBe(false);
    expect(document.activeElement).toBe(confirm);
    expect(button(reauth, 'Mit Passkey bestätigen').getAttribute('aria-disabled')).toBe('true');
    expect(reauth.querySelector('[aria-live="polite"]')?.textContent).toBe('Wird geprüft …');
    await click(confirm);
    await click(button(reauth, 'Mit Passkey bestätigen'));
    expect(calls(fetchMock).filter((c) => c.startsWith('POST /api/v1/auth/reauth/'))).toHaveLength(1);

    // Too many tries at once can lock even a right code; the text says neither.
    await act(async () => answer(jsonResponse({ error: 'totp_locked' }, 429)));
    await flush();
    const message = reauth.querySelector('[aria-live="assertive"]')?.textContent;
    expect(message).toBe('Gerade gab es zu viele Versuche mit Codes. Bitte warte 15 Minuten oder bestätige mit deinem Passkey.');
    expect(message).not.toMatch(/falsch/i);
    expect(confirm.textContent).toBe('Mit Code bestätigen');
    expect(confirm.hasAttribute('aria-disabled')).toBe(false);
    expect(reauth.querySelector('[aria-live="polite"]')?.textContent).toBe('');
    expect(document.activeElement).toBe(confirm);
  });

  it('does nothing when the confirmation is cancelled', async () => {
    stubApi({
      status: WITH_FACTORS(2, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A, KEY_B] }),
        'DELETE /api/v1/auth/passkeys/b': () => jsonResponse({ error: 'reauth_required' }, 403),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(container, 'Handy entfernen'));
    await click(button(openDialog(), 'Entfernen'));
    await flush();
    const reauth = openDialog();
    expect(reauth.querySelector('input[name="code"]')).toBeNull(); // no TOTP, no code field
    await click(button(reauth, 'Abbrechen'));
    await flush();
    expect(reauth.open).toBe(false);
    expect(container.querySelector('[aria-live="assertive"]')?.textContent).toBe('');
    expect(container.textContent).toContain('Handy');
  });

  it('sets up an authenticator app in two steps', async () => {
    // 3 dark modules on a 21×21 grid: (0,0), (1,0) and (20,20).
    const bits = new Uint8Array(Math.ceil((21 * 21) / 8));
    bits[0] = 0b1100_0000;
    bits[Math.floor(440 / 8)]! |= 0x80 >> (440 % 8);
    const modules = btoa(String.fromCharCode(...bits));
    let status = WITH_FACTORS(1, false);
    let codeOK = false;
    const fetchMock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'POST /api/v1/auth/totp/begin': () =>
          jsonResponse({ ceremony: 't1', secret: 'JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP', uri: 'otpauth://totp/x', qr: { size: 21, modules } }),
        'POST /api/v1/auth/totp/finish': () => {
          if (!codeOK) return jsonResponse({ error: 'totp_invalid' }, 401);
          status = WITH_FACTORS(1, true);
          return jsonResponse({});
        },
      },
    });
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    expect(container.textContent).toContain('Nicht eingerichtet');
    await click(button(container, 'Einrichten'));
    await flush();

    const dialog = openDialog();
    const svg = dialog.querySelector('svg[role="img"]');
    expect(svg?.getAttribute('aria-label')).toBe('QR-Code zum Einrichten der Authenticator-App');
    expect(svg?.getAttribute('viewBox')).toBe('0 0 29 29');
    expect(svg?.querySelector('path')?.getAttribute('d')).toBe('M4 4h1v1h-1zM5 4h1v1h-1zM24 24h1v1h-1z');
    expect(svg?.querySelector('path')?.getAttribute('class')).toContain('fill-qr-fg');
    expect(dialog.textContent).toContain('Kann nicht scannen?');
    expect(dialog.textContent).toContain('JBSW Y3DP EHPK 3PXP JBSW Y3DP EHPK 3PXP');
    await click(button(dialog, 'Kopieren'));
    expect(writeText).toHaveBeenCalledWith('JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP');

    await click(button(dialog, 'Weiter'));
    const code = dialog.querySelector<HTMLInputElement>('input[name="code"]')!;
    expect(code.getAttribute('inputmode')).toBe('numeric');
    expect(code.getAttribute('autocomplete')).toBe('one-time-code');
    await type(code, '000000');
    await submit(dialog.querySelector('form'));
    await flush();
    expect(dialog.querySelector('[aria-live="assertive"]')?.textContent).toContain('Der Code stimmt nicht');
    expect(code.getAttribute('aria-invalid')).toBe('true');

    codeOK = true;
    await type(code, '123 456');
    await submit(dialog.querySelector('form'));
    await flush();
    const finish = fetchMock.mock.calls.filter(([u]) => u === '/api/v1/auth/totp/finish').pop()?.[1];
    expect(body(finish)).toEqual({ ceremony: 't1', code: '123 456' });
    expect(dialog.open).toBe(false);
    expect(container.textContent).toContain('Eingerichtet');
    expect(container.querySelector('[aria-live="polite"]')?.textContent).toBe('Die Authenticator-App ist eingerichtet.');
    delete (navigator as { clipboard?: unknown }).clipboard;
  });

  it('sends a setup code only once and asks to set up again when locked', async () => {
    let answer: (r: Response) => void = () => {};
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'POST /api/v1/auth/totp/begin': () =>
          jsonResponse({ ceremony: 't1', secret: 'AAAA', uri: 'otpauth://totp/x', qr: { size: 21, modules: '' } }),
        'POST /api/v1/auth/totp/finish': () => new Promise<Response>((resolve) => (answer = resolve)),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(container, 'Einrichten'));
    await flush();
    const dialog = openDialog();
    await click(button(dialog, 'Weiter'));
    await type(dialog.querySelector<HTMLInputElement>('input[name="code"]'), '123456');
    const confirm = button(dialog, 'Bestätigen');
    confirm.focus();
    await act(async () => {
      confirm.click();
      confirm.click();
    });
    expect(calls(fetchMock).filter((c) => c === 'POST /api/v1/auth/totp/finish')).toHaveLength(1);
    expect(confirm.textContent).toBe('Wird geprüft …');
    expect(confirm.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(confirm);
    expect(dialog.querySelector('[aria-live="polite"]')?.textContent).toBe('Wird geprüft …');

    await act(async () => answer(jsonResponse({ error: 'totp_locked' }, 429)));
    await flush();
    expect(dialog.querySelector('[aria-live="assertive"]')?.textContent).toBe(
      'Gerade gab es zu viele Versuche mit Codes. Bitte warte 15 Minuten und richte die App dann erneut ein.',
    );
    expect(confirm.textContent).toBe('Bestätigen');
    expect(document.activeElement).toBe(confirm);
  });

  it('can cancel the authenticator setup at every step', async () => {
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'POST /api/v1/auth/totp/begin': () =>
          jsonResponse({ ceremony: 't1', secret: 'AAAA', uri: 'otpauth://totp/x', qr: { size: 21, modules: '' } }),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    const setUp = button(container, 'Einrichten');
    setUp.focus();
    await click(setUp);
    await flush();
    await click(button(openDialog(), 'Weiter'));
    await click(button(openDialog(), 'Abbrechen'));
    expect([...document.querySelectorAll('dialog')].some((d) => d.open)).toBe(false);
    expect(calls(fetchMock)).not.toContain('POST /api/v1/auth/totp/finish');
    expect(document.activeElement).toBe(setUp);
  });

  it('removes the authenticator app', async () => {
    let status = WITH_FACTORS(1, true);
    const fetchMock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'DELETE /api/v1/auth/totp': () => {
          status = WITH_FACTORS(1, false);
          return jsonResponse({});
        },
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    const card = container.querySelector('section[aria-labelledby="totp-title"]')!;
    expect(card.textContent).toContain('Eingerichtet');
    await click(button(card, 'Entfernen'));
    await click(button(openDialog(), 'Entfernen'));
    await flush();
    expect(calls(fetchMock)).toContain('DELETE /api/v1/auth/totp');
    expect(container.textContent).toContain('Nicht eingerichtet');
  });

  it('creates a sign-in code for the command line after a confirmation and shows it once', async () => {
    let fresh = false;
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'POST /api/v1/auth/cli/code': () =>
          fresh
            ? jsonResponse({ code: 'cli-code-123', expires_at: '2026-10-23T10:05:00Z' }, 201)
            : jsonResponse({ error: 'reauth_required' }, 403),
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          fresh = true;
          return jsonResponse({});
        },
      },
    });
    stubWebAuthn();
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    expect(container.querySelector('#cli-title')?.textContent).toBe('Kommandozeile');

    await click(button(container, 'Anmeldecode erzeugen'));
    await flush();
    const reauth = openDialog();
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    expect(container.textContent).not.toContain('cli-code-123');
    await click(button(reauth, 'Mit Passkey bestätigen'));
    await flush();
    expect(calls(fetchMock).filter((c) => c === 'POST /api/v1/auth/cli/code')).toHaveLength(2);

    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Anmeldecode für die Kommandozeile');
    const input = dialog.querySelector<HTMLInputElement>('input[readonly]');
    expect(input?.value).toBe('cli-code-123');
    expect(input?.className).toContain('font-mono');
    expect(dialog.textContent).toContain('In vos login einfügen, gilt 5 Minuten und einmal.');
    expect(dialog.textContent).toContain('Gültig bis 23.10.2026');
    await click(button(dialog, 'Kopieren'));
    expect(writeText).toHaveBeenCalledWith('cli-code-123');
    expect(dialog.textContent).toContain('Code kopiert.');

    await click(button(dialog, 'Fertig'));
    await flush();
    expect(dialog.open).toBe(false);
    expect(document.body.innerHTML).not.toContain('cli-code-123');
  });

  it('shows the command line section in English', async () => {
    stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'POST /api/v1/auth/cli/code': () => jsonResponse({ code: 'cli-code-456', expires_at: '2026-10-23T10:05:00Z' }, 201),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit', settings: { scheme: 'system', language: 'en' } });
    await flush();
    expect(container.querySelector('#cli-title')?.textContent).toBe('Command line');
    await click(button(container, 'Create sign-in code'));
    await flush();
    const dialog = openDialog();
    expect(dialog.textContent).toContain('Paste it into vos login; it is valid for 5 minutes and once.');
    expect(dialog.textContent).toContain('Valid until');
    await click(button(dialog, 'Done'));
    expect(document.body.innerHTML).not.toContain('cli-code-456');
  });

  it('groups the secret in fours', () => {
    expect(groupSecret('ABCDEFGHIJ')).toBe('ABCD EFGH IJ');
  });
});

describe('recovery page', () => {
  it('reads the token from the fragment, removes it and creates a passkey', async () => {
    window.history.replaceState(null, '', '/wiederherstellen#tok-123');
    const replace = vi.spyOn(window.history, 'replaceState');
    let status: unknown = SIGNED_OUT;
    const fetchMock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A, KEY_B] }),
        'POST /api/v1/auth/recover/begin': () => jsonResponse({ ceremony: 'v1', options: { challenge: 'v' } }),
        'POST /api/v1/auth/recover/finish': () => {
          status = WITH_FACTORS(2, false);
          return jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } });
        },
      },
    });
    const webauthn = stubWebAuthn();
    const { container } = await renderApp({ path: '/wiederherstellen' });
    await flush();
    expect(replace).toHaveBeenCalled();
    expect(window.location.hash).toBe('');
    expect(window.location.pathname).toBe('/wiederherstellen');
    expect(container.querySelector('h1')?.textContent).toBe('Zugang wiederherstellen');
    expect(document.activeElement).toBe(container.querySelector('h1'));

    await type(container.querySelector<HTMLInputElement>('input[name="name"]'), 'Neu');
    await submit(container.querySelector('form'));
    await flush();
    expect(body(fetchMock.mock.calls.find(([u]) => u === '/api/v1/auth/recover/begin')?.[1])).toEqual({ token: 'tok-123' });
    expect(webauthn.create).toHaveBeenCalled();
    expect(body(fetchMock.mock.calls.find(([u]) => u === '/api/v1/auth/recover/finish')?.[1])).toEqual({
      ceremony: 'v1',
      credential: { id: 'new-cred' },
      name: 'Neu',
    });
    expect(container.querySelector('h1')?.textContent).toBe('Sicherheit');
    expect(container.querySelector('[role="note"]')?.textContent).toContain('Entferne jeden Passkey, den du verloren hast');
    window.history.replaceState(null, '', '/');
  });

  it('shows the command for a new link when the link is not valid', async () => {
    window.history.replaceState(null, '', '/wiederherstellen#old');
    stubApi({
      status: SIGNED_OUT,
      routes: { 'POST /api/v1/auth/recover/begin': () => jsonResponse({ error: 'invalid_token' }, 401) },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/wiederherstellen' });
    await flush();
    await submit(container.querySelector('form'));
    await flush();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('Dieser Link gilt nicht');
    expect(container.querySelector('code')?.textContent).toBe('vos-core recover');
    window.history.replaceState(null, '', '/');
  });

  it('says so right away without a token', async () => {
    window.history.replaceState(null, '', '/wiederherstellen');
    stubApi({ status: SIGNED_IN });
    const { container } = await renderApp({ path: '/wiederherstellen' });
    await flush();
    expect(container.querySelector('code')?.textContent).toBe('vos-core recover');
    expect(container.querySelector('form')).toBeNull();
    window.history.replaceState(null, '', '/');
  });
});

describe('sign-in with other services', () => {
  beforeEach(() => vi.mocked(goTo).mockClear());

  const GOOGLE = { provider: 'google', name: 'Google', created_at: '2026-10-03T08:00:00Z', last_used_at: '2026-10-21T08:00:00Z' };
  const PROVIDERS = [
    { id: 'google', name: 'Google' },
    { id: 'microsoft', name: 'Microsoft' },
  ];

  function card(root: ParentNode) {
    return root.querySelector('section[aria-labelledby="external-title"]');
  }

  it('lists the links and unlinks one after confirming', async () => {
    let linked = [GOOGLE];
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'GET /api/v1/auth/external/identities': () => jsonResponse({ identities: linked }),
        'DELETE /api/v1/auth/external/identities/google': () => {
          linked = [];
          return jsonResponse({});
        },
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    const section = card(container)!;
    expect(section.querySelector('h2')?.textContent).toBe('Anmelden mit anderen Diensten');
    expect(section.textContent).toContain('Google');
    expect(section.textContent).toContain('Verknüpft am 03.10.2026');
    expect(section.textContent).toContain('zuletzt genutzt am 21.10.2026');
    // Only the providers that are not linked yet can be linked.
    expect(() => button(section, 'Mit Google verknüpfen')).toThrow();
    button(section, 'Mit Microsoft verknüpfen');

    await click(button(section, 'Verknüpfung mit Google lösen'));
    const confirm = openDialog();
    expect(confirm.querySelector('h2')?.textContent).toBe('Verknüpfung lösen?');
    expect(calls(fetchMock)).not.toContain('DELETE /api/v1/auth/external/identities/google');
    await click(button(confirm, 'Lösen'));
    await flush();
    expect(calls(fetchMock)).toContain('DELETE /api/v1/auth/external/identities/google');
    expect(container.querySelector('[aria-live="polite"]')?.textContent).toBe('Die Verknüpfung wurde gelöst.');
    expect(card(container)?.textContent).toContain('Noch nicht verknüpft');
    button(card(container)!, 'Mit Google verknüpfen');
  });

  it('explains why the last way to sign in stays', async () => {
    stubApi({
      status: WITH_FACTORS(0, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [] }),
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'GET /api/v1/auth/external/identities': () => jsonResponse({ identities: [GOOGLE] }),
        'DELETE /api/v1/auth/external/identities/google': () => jsonResponse({ error: 'last_sign_in' }, 409),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(card(container)!, 'Verknüpfung mit Google lösen'));
    await click(button(openDialog(), 'Lösen'));
    await flush();
    expect(container.querySelector('main [aria-live="assertive"]')?.textContent).toContain('Lege zuerst einen Passkey an');
    expect(card(container)?.textContent).toContain('Google');
  });

  it('asks for a confirmation on 403 and unlinks after it', async () => {
    let fresh = false;
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'GET /api/v1/auth/external/identities': () => jsonResponse({ identities: fresh ? [] : [GOOGLE] }),
        'DELETE /api/v1/auth/external/identities/google': () =>
          fresh ? jsonResponse({}) : jsonResponse({ error: 'reauth_required' }, 403),
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          fresh = true;
          return jsonResponse({});
        },
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(card(container)!, 'Verknüpfung mit Google lösen'));
    await click(button(openDialog(), 'Lösen'));
    await flush();
    const reauth = openDialog();
    expect(reauth.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(reauth, 'Mit Passkey bestätigen'));
    await flush();
    expect(calls(fetchMock).filter((c) => c === 'DELETE /api/v1/auth/external/identities/google')).toHaveLength(2);
    expect(container.querySelector('[aria-live="polite"]')?.textContent).toBe('Die Verknüpfung wurde gelöst.');
  });

  it('links a provider with purpose link, after a confirmation if needed', async () => {
    let fresh = false;
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'GET /api/v1/auth/external/identities': () => jsonResponse({ identities: [] }),
        'POST /api/v1/auth/external/begin': () =>
          fresh ? jsonResponse({ url: 'https://login.example/authorize' }) : jsonResponse({ error: 'reauth_required' }, 403),
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          fresh = true;
          return jsonResponse({});
        },
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(card(container)!, 'Mit Microsoft verknüpfen'));
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    const begins = fetchMock.mock.calls.filter(([u]) => u === '/api/v1/auth/external/begin');
    expect(begins).toHaveLength(2);
    expect(body(begins[1]?.[1])).toEqual({ provider: 'microsoft', purpose: 'link' });
    expect(goTo).toHaveBeenCalledExactlyOnceWith('https://login.example/authorize');
  });

  it('is missing without enabled providers and links', async () => {
    stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'GET /api/v1/auth/external/providers': () => jsonResponse([]),
        'GET /api/v1/auth/external/identities': () => jsonResponse({ identities: [] }),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    expect(container.querySelector('h1')?.textContent).toBe('Sicherheit');
    expect(card(container)).toBeNull();
    expect(container.textContent).not.toContain('Anmelden mit anderen Diensten');
  });

  it.each([
    ['external_failed', 'hat nicht geklappt'],
    ['external_in_use', 'gehört schon zu einem anderen Zugang'],
    ['external_exists', 'schon verknüpft'],
  ])('shows ?fehler=%s and removes it', async (code, text) => {
    stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'GET /api/v1/auth/external/identities': () => jsonResponse({ identities: [] }),
      },
    });
    const app = await renderMembersApp({ path: `/konto/sicherheit?fehler=${code}` });
    await flush();
    expect(app.container.querySelector('main [aria-live="assertive"]')?.textContent).toContain(text);
    expect(app.current().pathname).toBe('/konto/sicherheit');
    expect(app.current().search).toBe('');
  });

  it('sends /sicherheit from the core on to the security page with the error', async () => {
    stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }),
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'GET /api/v1/auth/external/identities': () => jsonResponse({ identities: [GOOGLE] }),
      },
    });
    const app = await renderMembersApp({ path: '/sicherheit?fehler=external_in_use' });
    await flush();
    expect(app.current().pathname).toBe('/konto/sicherheit');
    expect(app.container.querySelector('h1')?.textContent).toBe('Sicherheit');
    expect(app.container.querySelector('main [aria-live="assertive"]')?.textContent).toContain(
      'gehört schon zu einem anderen Zugang',
    );
    expect(app.current().search).toBe('');
  });
});

describe('connected AI applications', () => {
  const CONN = {
    id: 'g1',
    client_id: 'https://claude.ai/oauth/mcp.json',
    client_name: 'Claude',
    client_host: 'claude.ai',
    created_at: '2026-11-01T08:00:00Z',
    last_used_at: '2026-11-09T08:00:00Z',
    calls: 4,
  };
  const passkeys = { 'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }) };

  function section(container: HTMLElement) {
    return container.querySelector<HTMLElement>('section[aria-labelledby="mcp-title"]');
  }

  it('lists the connections and disconnects one after asking', async () => {
    let list = [CONN];
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      rights: { admin: false, rights: ['core.mcp.use'] },
      routes: {
        ...passkeys,
        'GET /api/v1/me/mcp/connections': () => jsonResponse({ connections: list }),
        'DELETE /api/v1/me/mcp/connections/g1': () => {
          list = [];
          return new Response(null, { status: 204 });
        },
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    const box = section(container)!;
    expect(box.querySelector('h2')?.textContent).toBe('Verbundene KI-Anwendungen');
    expect(box.textContent).toContain('Claude');
    expect(box.textContent).toContain('claude.ai');
    expect(box.textContent).toContain('Verbunden seit');
    expect(box.textContent).toContain('zuletzt genutzt am');
    await click(button(box, 'Claude trennen'));
    const dialog = openDialog();
    expect(dialog.textContent).toContain('„Claude“ (claude.ai) verliert sofort den Zugang.');
    expect(calls(fetchMock)).not.toContain('DELETE /api/v1/me/mcp/connections/g1');
    await click(button(dialog, 'Trennen'));
    await flush();
    expect(calls(fetchMock)).toContain('DELETE /api/v1/me/mcp/connections/g1');
    expect(section(container)!.textContent).toContain('„Claude“ ist getrennt.');
    expect(section(container)!.textContent).toContain('Noch keine KI-Anwendung verbunden.');
  });

  it('points to the help while nothing is connected', async () => {
    stubApi({
      status: WITH_FACTORS(1, false),
      rights: { admin: false, rights: ['core.mcp.use'] },
      routes: { ...passkeys, 'GET /api/v1/me/mcp/connections': () => jsonResponse({ connections: [] }) },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    const link = section(container)?.querySelector('a');
    expect(link?.getAttribute('href')).toBe('/hilfe/ki-anwendungen');
    expect(link?.textContent).toContain('So verbindest du eine KI-Anwendung');
  });

  it.each([
    ['without the right', { admin: false, rights: [] }],
    // Admin does not hold core.mcp.use by itself.
    ['as admin', { admin: true, rights: ['core.members.read'] }],
  ])('is missing %s and without connections', async (_, rights) => {
    stubApi({
      status: WITH_FACTORS(1, false),
      rights,
      routes: { ...passkeys, 'GET /api/v1/me/mcp/connections': () => jsonResponse({ connections: [] }) },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    expect(section(container)).toBeNull();
  });

  it('still shows a connection after the right is gone, so it can be ended', async () => {
    stubApi({
      status: WITH_FACTORS(1, false),
      rights: { admin: false, rights: [] },
      routes: { ...passkeys, 'GET /api/v1/me/mcp/connections': () => jsonResponse({ connections: [{ ...CONN, last_used_at: null }] }) },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    expect(section(container)?.textContent).toContain('noch nicht genutzt');
  });
});

describe('devices', () => {
  const PHONE = {
    id: 's1',
    device_name: 'Android · Chrome',
    remember: true,
    current: true,
    created_at: '2026-11-01T08:00:00Z',
    last_seen_at: '2026-11-16T08:00:00Z',
    expires_at: '2027-02-14T08:00:00Z',
  };
  const LAPTOP = {
    id: 's2',
    device_name: '',
    remember: false,
    current: false,
    created_at: '2026-11-16T07:00:00Z',
    last_seen_at: '2026-11-16T07:30:00Z',
    expires_at: '2026-11-16T09:30:00Z',
  };
  const passkeys = { 'GET /api/v1/auth/passkeys': () => jsonResponse({ passkeys: [KEY_A] }) };

  function section(container: HTMLElement) {
    return container.querySelector<HTMLElement>('section[aria-labelledby="devices-title"]')!;
  }

  it('lists the devices and signs another one out', async () => {
    let list = [PHONE, LAPTOP];
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        ...passkeys,
        'GET /api/v1/auth/sessions': () => jsonResponse({ sessions: list }),
        'DELETE /api/v1/auth/sessions/s2': () => {
          list = [PHONE];
          return jsonResponse({});
        },
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    const box = section(container);
    expect(box.querySelector('h2')?.textContent).toBe('Geräte');
    const [phone, laptop] = [...box.querySelectorAll('li')].map((li) => li.textContent ?? '');
    expect(box.querySelectorAll('li')).toHaveLength(2);
    expect(phone).toContain('Android · Chrome');
    expect(phone).toContain('dieses Gerät');
    expect(phone).toContain('bleibt angemeldet');
    expect(phone).toContain('Zuletzt genutzt: 16.11.2026');
    expect(phone).toContain('Angemeldet bis 14.02.2027');
    expect(laptop).toContain('Unbekanntes Gerät');
    expect(laptop).not.toContain('dieses Gerät');
    expect(laptop).not.toContain('bleibt angemeldet');

    await click(button(box, 'Unbekanntes Gerät abmelden'));
    await flush();
    expect(calls(fetchMock)).toContain('DELETE /api/v1/auth/sessions/s2');
    expect(section(container).querySelectorAll('li')).toHaveLength(1);
    expect(section(container).textContent).toContain('Das Gerät wurde abgemeldet.');
    expect(section(container).querySelector('a')?.getAttribute('href')).toBe('/hilfe/angemeldet-bleiben#geraete');
  });

  it('asks before signing out everywhere and ends at the sign-in page', async () => {
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        ...passkeys,
        'GET /api/v1/auth/sessions': () => jsonResponse({ sessions: [PHONE, LAPTOP] }),
        'POST /api/v1/auth/logout-all': () => jsonResponse({}),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(section(container), 'Überall abmelden'));
    const dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.textContent).toContain('auf allen Geräten, auch auf diesem');
    expect(calls(fetchMock)).not.toContain('POST /api/v1/auth/logout-all');
    await click(button(dialog, 'Überall abmelden'));
    await flush();
    expect(calls(fetchMock)).toContain('POST /api/v1/auth/logout-all');
    expect(container.querySelector('h1')?.textContent).toBe('Anmelden');
  });

  it('asks before signing out this device', async () => {
    const fetchMock = stubApi({
      status: WITH_FACTORS(1, false),
      routes: {
        ...passkeys,
        'GET /api/v1/auth/sessions': () => jsonResponse({ sessions: [PHONE] }),
        'POST /api/v1/auth/logout': () => jsonResponse({}),
      },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    await click(button(section(container), 'Android · Chrome (dieses Gerät) abmelden'));
    const dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.textContent).toContain('Dieses Gerät abmelden?');
    await click(button(dialog, 'Abbrechen'));
    expect(calls(fetchMock)).not.toContain('POST /api/v1/auth/logout');
    await click(button(section(container), 'Android · Chrome (dieses Gerät) abmelden'));
    await click(button(openDialog(), 'Abmelden'));
    await flush();
    expect(calls(fetchMock)).toContain('POST /api/v1/auth/logout');
    expect(container.querySelector('h1')?.textContent).toBe('Anmelden');
  });

  it('says so when no device is listed', async () => {
    stubApi({
      status: WITH_FACTORS(1, false),
      routes: { ...passkeys, 'GET /api/v1/auth/sessions': () => jsonResponse({ sessions: [] }) },
    });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    expect(section(container).querySelector('ul')).toBeNull();
    expect(section(container).textContent).toContain('Gerade ist kein Gerät angemeldet.');
  });

  it('offers a retry when the list does not load', async () => {
    stubApi({ status: WITH_FACTORS(1, false), routes: { ...passkeys } });
    const { container } = await renderApp({ path: '/konto/sicherheit' });
    await flush();
    expect(section(container).querySelector('[role="alert"]')?.textContent).toBe('Die Geräte konnten nicht geladen werden.');
  });
});
