import { describe, expect, it } from 'vitest';
import {
  calls,
  click,
  flush,
  jsonResponse,
  NO_ACCOUNT,
  renderApp,
  SIGNED_IN,
  SIGNED_OUT,
  stubApi,
  settingsButton,
} from '@/test/render';
import { notAllowed, stubWebAuthn } from '@/test/webauthn';
import { act } from 'react';

function heading(container: HTMLElement) {
  return container.querySelector('h1');
}

function liveText(container: HTMLElement) {
  return [...container.querySelectorAll('[aria-live="assertive"]')].map((e) => e.textContent).join(' ');
}

function button(container: HTMLElement, text: string) {
  const b = [...container.querySelectorAll('button')].find((e) => e.textContent?.includes(text));
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

async function type(input: HTMLInputElement | null, value: string) {
  if (!input) throw new Error('input not found');
  await act(async () => {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
    setter.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

function body(init?: RequestInit) {
  return JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
}

describe('auth guard', () => {
  it('sends to /einrichten while there is no account, and focuses the heading', async () => {
    stubApi({ status: NO_ACCOUNT });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/verwaltung/mitglieder' });
    await flush();
    expect(heading(container)?.textContent).toBe('VereinOS einrichten');
    expect(document.activeElement).toBe(heading(container));
    expect(container.querySelector('nav')).toBeNull();
    const code = container.querySelector<HTMLInputElement>('input[name="code"]');
    expect(code?.getAttribute('autocomplete')).toBe('one-time-code');
    expect(document.title).toBe('VereinOS einrichten – VereinOS');
  });

  it('sends to /anmelden without a session', async () => {
    stubApi({ status: SIGNED_OUT });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/' });
    await flush();
    expect(heading(container)?.textContent).toBe('Anmelden');
    expect(document.activeElement).toBe(heading(container));
    expect(button(container, 'Mit Passkey anmelden').disabled).toBe(false);
  });

  it('leaves the sign-in page once signed in', async () => {
    stubApi({ status: SIGNED_IN });
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    expect(heading(container)?.textContent).toBe('Willkommen bei VereinOS');
  });

  it('shows an error with retry when the status cannot be read', async () => {
    let fail = true;
    stubApi({
      routes: {
        'GET /api/v1/auth/status': () =>
          fail ? Promise.reject(new TypeError('offline')) : jsonResponse(SIGNED_IN),
      },
    });
    const { container } = await renderApp();
    await flush();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('Der Kern antwortet gerade nicht');
    fail = false;
    await click(button(container, 'Erneut versuchen'));
    await flush();
    expect(heading(container)?.textContent).toBe('Willkommen bei VereinOS');
  });
});

describe('setup page', () => {
  it('creates the passkey and opens the app', async () => {
    let status: unknown = NO_ACCOUNT;
    const options = { challenge: 'abc', rp: { id: 'localhost' } };
    const fetchMock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/setup/begin': () => jsonResponse({ ceremony: 'c1', options }),
        'POST /api/v1/auth/setup/finish': () => {
          status = SIGNED_IN;
          return jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } });
        },
      },
    });
    const webauthn = stubWebAuthn();
    const { container } = await renderApp({ path: '/einrichten' });
    await flush();

    await type(container.querySelector('input[name="code"]'), 'abcde-fghij-klmno-pqrst');
    await type(container.querySelector('input[name="display_name"]'), 'Erika');
    await click(button(container, 'Passkey erstellen'));
    await flush();

    expect(body(fetchMock.mock.calls.find(([u]) => u === '/api/v1/auth/setup/begin')?.[1])).toEqual({
      code: 'abcde-fghij-klmno-pqrst',
      display_name: 'Erika',
    });
    expect(webauthn.PublicKeyCredential.parseCreationOptionsFromJSON).toHaveBeenCalledWith(options);
    expect(webauthn.create).toHaveBeenCalledWith({ publicKey: { parsed: options }, signal: expect.any(AbortSignal) });
    const finish = fetchMock.mock.calls.find(([u]) => u === '/api/v1/auth/setup/finish')?.[1];
    expect(body(finish)).toEqual({ ceremony: 'c1', credential: { id: 'new-cred' } });
    expect(new Headers(finish?.headers).get('Content-Type')).toBe('application/json');
    // On to the club wizard (here without its API, so it says it failed).
    expect(heading(container)?.textContent).toBe('Verein einrichten');
  });

  it('checks the fields before asking the core', async () => {
    const fetchMock = stubApi({ status: NO_ACCOUNT });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/einrichten' });
    await flush();
    await click(button(container, 'Passkey erstellen'));
    expect(liveText(container)).toContain('Bitte prüfe die markierten Felder.');
    const code = container.querySelector<HTMLInputElement>('input[name="code"]')!;
    expect(code.getAttribute('aria-invalid')).toBe('true');
    expect(document.getElementById(code.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Bitte gib den Einmal-Code ein.',
    );
    expect(calls(fetchMock)).not.toContain('POST /api/v1/auth/setup/begin');
  });

  it('announces a wrong code and keeps the form usable', async () => {
    stubApi({
      status: NO_ACCOUNT,
      routes: { 'POST /api/v1/auth/setup/begin': () => jsonResponse({ error: 'invalid_code' }, 401) },
    });
    const webauthn = stubWebAuthn();
    const { container } = await renderApp({ path: '/einrichten' });
    await flush();
    await type(container.querySelector('input[name="code"]'), 'falsch');
    await type(container.querySelector('input[name="display_name"]'), 'Erika');
    await click(button(container, 'Passkey erstellen'));
    await flush();
    expect(liveText(container)).toContain('Der Einmal-Code stimmt nicht');
    expect(container.querySelector('input[name="code"]')?.getAttribute('aria-invalid')).toBe('true');
    expect(webauthn.create).not.toHaveBeenCalled();
    expect(button(container, 'Passkey erstellen').getAttribute('aria-disabled')).toBeNull();
  });

  it('shows the server reason for an invalid display name', async () => {
    stubApi({
      status: NO_ACCOUNT,
      routes: {
        'POST /api/v1/auth/setup/begin': () =>
          jsonResponse({ error: 'invalid', fields: { display_name: 'too_long' } }, 400),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/einrichten' });
    await flush();
    await type(container.querySelector('input[name="code"]'), 'code');
    await type(container.querySelector('input[name="display_name"]'), 'Erika');
    await click(button(container, 'Passkey erstellen'));
    await flush();
    expect(container.textContent).toContain('höchstens 64 Zeichen lang sein');
  });

  it('explains a cancelled passkey prompt', async () => {
    stubApi({
      status: NO_ACCOUNT,
      routes: { 'POST /api/v1/auth/setup/begin': () => jsonResponse({ ceremony: 'c1', options: {} }) },
    });
    const webauthn = stubWebAuthn();
    webauthn.create.mockRejectedValueOnce(notAllowed());
    const { container } = await renderApp({ path: '/einrichten' });
    await flush();
    await type(container.querySelector('input[name="code"]'), 'code');
    await type(container.querySelector('input[name="display_name"]'), 'Erika');
    await click(button(container, 'Passkey erstellen'));
    await flush();
    expect(liveText(container)).toContain('Die Passkey-Abfrage wurde abgebrochen');
  });

  it('says so when the browser lacks passkey support', async () => {
    stubApi({ status: NO_ACCOUNT });
    const { container } = await renderApp({ path: '/einrichten' });
    await flush();
    expect(container.querySelector('[role="note"]')?.textContent).toContain('unterstützt Passkeys nicht');
    expect(button(container, 'Passkey erstellen').disabled).toBe(true);
  });
});

describe('sign-in page', () => {
  it('signs in with a passkey', async () => {
    let status: unknown = SIGNED_OUT;
    const fetchMock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/login/begin': () => jsonResponse({ ceremony: 'c2', options: { challenge: 'x' } }),
        'POST /api/v1/auth/login/finish': () => {
          status = SIGNED_IN;
          return jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } });
        },
      },
    });
    const webauthn = stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    await click(button(container, 'Mit Passkey anmelden'));
    await flush();
    expect(webauthn.get).toHaveBeenCalledWith({
      publicKey: { parsed: { challenge: 'x' } },
      signal: expect.any(AbortSignal),
    });
    const finish = fetchMock.mock.calls.find(([u]) => u === '/api/v1/auth/login/finish')?.[1];
    // "Stay signed in on this device" is on by default.
    expect(body(finish)).toEqual({ ceremony: 'c2', credential: { id: 'cred' }, remember: true });
    expect(heading(container)?.textContent).toBe('Willkommen bei VereinOS');
  });

  it('offers to stay signed in, ticked, with a hint for own devices', async () => {
    const fetchMock = stubApi({
      status: SIGNED_OUT,
      routes: {
        'POST /api/v1/auth/login/begin': () => jsonResponse({ ceremony: 'c2', options: { challenge: 'x' } }),
        'POST /api/v1/auth/login/finish': () => jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } }),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    const box = container.querySelector<HTMLInputElement>('input[type="checkbox"][name="remember"]');
    expect(box?.checked).toBe(true);
    expect(box?.closest('label')?.textContent).toBe('Auf diesem Gerät angemeldet bleiben');
    const hint = document.getElementById(box?.getAttribute('aria-describedby') ?? '');
    expect(hint?.textContent).toContain('Nur auf eigenen Geräten');
    const help = [...container.querySelectorAll('a')].find((a) => a.getAttribute('href') === '/hilfe/angemeldet-bleiben#eigene-geraete');
    expect(help?.getAttribute('target')).toBe('_blank');

    await click(box!);
    expect(box?.checked).toBe(false);
    await click(button(container, 'Mit Passkey anmelden'));
    await flush();
    const finish = fetchMock.mock.calls.find(([u]) => u === '/api/v1/auth/login/finish')?.[1];
    expect(body(finish)).toEqual({ ceremony: 'c2', credential: { id: 'cred' }, remember: false });
  });

  it('keeps the button usable after a cancelled prompt', async () => {
    stubApi({
      status: SIGNED_OUT,
      routes: { 'POST /api/v1/auth/login/begin': () => jsonResponse({ ceremony: 'c2', options: {} }) },
    });
    const webauthn = stubWebAuthn();
    webauthn.get.mockRejectedValueOnce(notAllowed());
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    const signIn = button(container, 'Mit Passkey anmelden');
    signIn.focus();
    await click(signIn);
    await flush();
    expect(liveText(container)).toContain('Die Passkey-Abfrage wurde abgebrochen');
    expect(signIn.disabled).toBe(false);
    expect(signIn.getAttribute('aria-disabled')).toBeNull();
    expect(document.activeElement).toBe(signIn);

    await click(signIn);
    await flush();
    expect(webauthn.get).toHaveBeenCalledTimes(2);
  });

  it('can cancel a passkey prompt that does not answer', async () => {
    stubApi({
      status: SIGNED_OUT,
      routes: { 'POST /api/v1/auth/login/begin': () => jsonResponse({ ceremony: 'c2', options: {} }) },
    });
    const webauthn = stubWebAuthn();
    webauthn.get.mockImplementationOnce(
      ({ signal }) =>
        new Promise((_, reject) =>
          signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError'))),
        ),
    );
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    await click(button(container, 'Mit Passkey anmelden'));
    await flush();
    // The status line announces the cancel button that has just appeared.
    const status = container.querySelector('[aria-live="polite"]');
    expect(status?.textContent).toContain('Bitte folge den Anweisungen deines Geräts');
    expect(status?.textContent).toContain('„Abbrechen“');
    await click(button(container, 'Abbrechen'));
    await flush();
    expect(liveText(container)).toContain('Die Passkey-Abfrage wurde abgebrochen');
    expect([...container.querySelectorAll('button')].some((b) => b.textContent === 'Abbrechen')).toBe(false);
    expect(document.activeElement).toBe(button(container, 'Mit Passkey anmelden'));
  });

  it('announces a failed sign-in and too many attempts', async () => {
    let answer = jsonResponse({ error: 'login_failed' }, 401);
    stubApi({
      status: SIGNED_OUT,
      routes: {
        'POST /api/v1/auth/login/begin': () => jsonResponse({ ceremony: 'c2', options: {} }),
        'POST /api/v1/auth/login/finish': () => answer,
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    await click(button(container, 'Mit Passkey anmelden'));
    await flush();
    expect(liveText(container)).toContain('Die Anmeldung hat nicht geklappt');
    // Same text for a locked and an unknown account: nothing to tell them apart.
    expect(liveText(container)).toContain(
      'Wenn dein Zugang gesperrt wurde oder du ausgetreten bist, wende dich bitte an den Vorstand.',
    );
    answer = jsonResponse({ error: 'too_many_requests' }, 429);
    await click(button(container, 'Mit Passkey anmelden'));
    await flush();
    expect(liveText(container)).toContain('Zu viele Versuche');
  });
});

describe('sign out', () => {
  it.each([
    ['Abmelden', 'POST /api/v1/auth/logout'],
    ['Überall abmelden', 'POST /api/v1/auth/logout-all'],
  ])('"%s" ends the session and returns to /anmelden', async (label, request) => {
    const fetchMock = stubApi({
      routes: {
        'POST /api/v1/auth/logout': () => jsonResponse({}),
        'POST /api/v1/auth/logout-all': () => jsonResponse({}),
      },
    });
    const { container } = await renderApp();
    await flush();
    await click(settingsButton(container));
    expect(container.textContent).toContain('Angemeldet als Erika');
    await click(button(container, label));
    await flush();
    expect(calls(fetchMock)).toContain(request);
    expect(heading(container)?.textContent).toBe('Anmelden');
  });

  it('reports a failed sign-out in the menu', async () => {
    stubApi({ routes: { 'POST /api/v1/auth/logout': () => Promise.reject(new TypeError('offline')) } });
    const { container } = await renderApp();
    await flush();
    await click(settingsButton(container));
    await click(button(container, 'Abmelden'));
    await flush();
    expect(liveText(container)).toContain('VereinOS ist gerade nicht erreichbar');
    expect(container.querySelector('nav')).not.toBeNull();
  });
});
