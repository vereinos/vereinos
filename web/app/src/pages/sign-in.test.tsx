import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { renderMembersApp, type } from '@/test/members';
import { calls, click, flush, jsonResponse, renderApp, SIGNED_IN, SIGNED_OUT, stubApi, unmountAll } from '@/test/render';
import { notAllowed, stubWebAuthn } from '@/test/webauthn';
import { wrapButtonClass } from '@/components/wrap-button';
import { goTo } from '@/lib/reload';
import { CONTINUE_KEY, CONTINUE_WINDOW_MS, claimContinue } from '@/lib/continue-guard';
import { continuePath } from '@/pages/sign-in';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

const AUTHORIZE = '/oidc/authorize?client_id=imkerei&state=s%201';

function signInRoutes() {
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
  stubWebAuthn();
  return fetchMock;
}

function signInButton(container: HTMLElement) {
  const b = [...container.querySelectorAll('button')].find((e) => e.textContent?.includes('Mit Passkey anmelden'));
  if (!b) throw new Error('no sign-in button');
  return b;
}

function buttonByText(root: ParentNode, text: string) {
  return [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
}

function requestBody(init?: RequestInit) {
  return JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
}

async function submitForm(form: HTMLFormElement | null | undefined) {
  if (!form) throw new Error('form not found');
  await act(async () => {
    form.requestSubmit();
  });
}

describe('continuePath', () => {
  it.each([
    [AUTHORIZE, AUTHORIZE],
    ['/oidc/authorize?', '/oidc/authorize?'],
    ['https://evil.example', undefined],
    ['//evil', undefined],
    ['//evil.example/oidc/authorize?x', undefined],
    ['/oidc/authorize', undefined],
    ['/mcp/oauth/authorize?client_id=https%3A%2F%2Fclaude.ai%2Fc.json', '/mcp/oauth/authorize?client_id=https%3A%2F%2Fclaude.ai%2Fc.json'],
    ['/mcp/oauth/authorize', undefined],
    ['/mcp/oauth/token?x', undefined],
    ['//evil.example/mcp/oauth/authorize?x', undefined],
    ['/oidc/token?x', undefined],
    ['/mitglieder', undefined],
    [null, undefined],
  ])('%s → %s', (weiter, want) => {
    expect(continuePath(weiter)).toBe(want);
  });
});

describe('sign-in for a module', () => {
  beforeEach(() => vi.mocked(goTo).mockClear());

  it('follows weiter to the OIDC authorize endpoint after signing in', async () => {
    signInRoutes();
    const { container } = await renderApp({ path: `/anmelden?weiter=${encodeURIComponent(AUTHORIZE)}` });
    await flush();
    await click(signInButton(container));
    await flush();
    expect(goTo).toHaveBeenCalledExactlyOnceWith(AUTHORIZE);
  });

  it.each(['https://evil.example', '//evil', '/mitglieder'])('ignores weiter=%s', async (weiter) => {
    signInRoutes();
    const { container } = await renderApp({ path: `/anmelden?weiter=${encodeURIComponent(weiter)}` });
    await flush();
    await click(signInButton(container));
    await flush();
    expect(goTo).not.toHaveBeenCalled();
    expect(container.querySelector('h1')?.textContent).toBe('Willkommen bei VereinOS');
  });

  it('keeps the query when the gate sends to /anmelden', async () => {
    signInRoutes();
    const { container } = await renderApp({ path: `/mitglieder?weiter=${encodeURIComponent(AUTHORIZE)}` });
    await flush();
    await click(signInButton(container));
    await flush();
    expect(goTo).toHaveBeenCalledExactlyOnceWith(AUTHORIZE);
  });
});

const ENFORCED = {
  ...SIGNED_IN,
  account: { ...SIGNED_IN.account, factors: { passkeys: 0, totp: false } },
  second_factor: { required: true, enforced: true, logins_left: 0, notice: true },
};

describe('sign-in for a module with a session', () => {
  beforeEach(() => vi.mocked(goTo).mockClear());

  async function open(weiter: string) {
    return renderApp({ path: `/anmelden?weiter=${encodeURIComponent(weiter)}` });
  }

  it('follows weiter at once', async () => {
    stubApi({ status: SIGNED_IN });
    const { container } = await open(AUTHORIZE);
    await flush();
    expect(goTo).toHaveBeenCalledExactlyOnceWith(AUTHORIZE);
    expect(container.querySelector('h1')?.textContent).toBe('Du bist angemeldet');
    expect(container.querySelector('[role="status"]')?.textContent).toBe('Es geht weiter zum Modul …');
    expect(buttonByText(container, 'Weiter zum Modul')).toBeUndefined();
  });

  it.each(['https://evil.example', '//evil.example/oidc/authorize?x', '/verwaltung'])(
    'goes to the home page for weiter=%s',
    async (weiter) => {
      stubApi({ status: SIGNED_IN });
      const { container } = await open(weiter);
      await flush();
      expect(goTo).not.toHaveBeenCalled();
      expect(container.querySelector('h1')?.textContent).toBe('Willkommen bei VereinOS');
    },
  );

  it('offers a button instead of a second jump to the same target', async () => {
    stubApi({ status: SIGNED_IN });
    await open(AUTHORIZE);
    await flush();
    expect(goTo).toHaveBeenCalledOnce();
    unmountAll();

    const { container } = await open(AUTHORIZE);
    await flush();
    expect(goTo).toHaveBeenCalledOnce();
    expect(container.querySelector('[role="status"]')?.textContent).toContain('nicht von selbst weitergegangen');
    const go = buttonByText(container, 'Weiter zum Modul');
    expect(go?.className).toContain(wrapButtonClass);
    await click(go!);
    expect(goTo).toHaveBeenCalledTimes(2);
    expect(goTo).toHaveBeenLastCalledWith(AUTHORIZE);

    await click(buttonByText(container, 'Zur Startseite')!);
    await flush();
    expect(container.querySelector('h1')?.textContent).toBe('Willkommen bei VereinOS');
  });

  it('does not set up a second factor first', async () => {
    stubApi({ status: ENFORCED });
    const { container } = await open(AUTHORIZE);
    await flush();
    expect(goTo).not.toHaveBeenCalled();
    expect(container.querySelector('h1')?.textContent).toBe('Zweiten Faktor einrichten');
  });
});

describe('claimContinue', () => {
  const T = 1_000_000;

  it('allows one jump per target within the window', () => {
    expect(claimContinue('/oidc/authorize?a', T)).toBe(true);
    expect(claimContinue('/oidc/authorize?a', T + 1)).toBe(false);
    expect(claimContinue('/oidc/authorize?a', T + CONTINUE_WINDOW_MS)).toBe(true);
    expect(claimContinue('/oidc/authorize?b', T + CONTINUE_WINDOW_MS + 1)).toBe(true);
  });

  it.each(['{', 'null', '{"target":"/oidc/authorize?a","at":"x"}'])('treats %s as no jump', (raw) => {
    window.sessionStorage.setItem(CONTINUE_KEY, raw);
    expect(claimContinue('/oidc/authorize?a', T)).toBe(true);
  });

  it('does not jump on its own without sessionStorage', () => {
    vi.spyOn(window, 'sessionStorage', 'get').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError');
    });
    expect(claimContinue('/oidc/authorize?a', T)).toBe(false);
  });
});

const PROVIDERS = [
  { id: 'google', name: 'Google' },
  { id: 'microsoft', name: 'Microsoft' },
];

describe('sign-in with an external provider', () => {
  beforeEach(() => vi.mocked(goTo).mockClear());

  it('shows one button per provider and leaves for the URL from the API', async () => {
    const mock = stubApi({
      status: SIGNED_OUT,
      routes: {
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'POST /api/v1/auth/external/begin': () => jsonResponse({ url: 'https://accounts.example/auth?state=s' }),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    const google = buttonByText(container, 'Mit Google anmelden');
    expect(google).toBeDefined();
    expect(buttonByText(container, 'Mit Microsoft anmelden')).toBeDefined();
    // The own way comes first.
    const all = [...container.querySelectorAll('button')];
    expect(all.indexOf(signInButton(container))).toBeLessThan(all.indexOf(google!));

    await click(google!);
    await flush();
    const begin = mock.mock.calls.find(([u]) => u === '/api/v1/auth/external/begin');
    expect(begin?.[1]?.method).toBe('POST');
    expect(requestBody(begin?.[1])).toEqual({ provider: 'google', purpose: 'login' });
    expect(goTo).toHaveBeenCalledExactlyOnceWith('https://accounts.example/auth?state=s');
  });

  it.each([
    ['an empty list', () => jsonResponse([])],
    ['a failed request', () => jsonResponse({ error: 'internal' }, 500)],
    ['no network', () => Promise.reject(new TypeError('offline'))],
  ])('has no section and no message with %s', async (_, providers) => {
    stubApi({ status: SIGNED_OUT, routes: { 'GET /api/v1/auth/external/providers': providers } });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    expect(container.querySelectorAll('button')).toHaveLength(1);
    expect(container.textContent).not.toContain('Ohne Passkey anmelden');
    expect(container.querySelector('[aria-live="assertive"]')?.textContent).toBe('');
  });

  it.each([
    [404, { error: 'not_found' }, 'nicht eingeschaltet'],
    [502, { error: 'provider_unavailable' }, 'antwortet gerade nicht'],
  ])('explains a refused start (%i)', async (status, answer, text) => {
    stubApi({
      status: SIGNED_OUT,
      routes: {
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'POST /api/v1/auth/external/begin': () => jsonResponse(answer, status),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    await click(buttonByText(container, 'Mit Google anmelden')!);
    await flush();
    expect(container.querySelector('[aria-live="assertive"]')?.textContent).toContain(text);
    expect(goTo).not.toHaveBeenCalled();
  });

  it.each(['javascript:alert(1)', '', 42])('never follows an odd URL (%j)', async (url) => {
    stubApi({
      status: SIGNED_OUT,
      routes: {
        'GET /api/v1/auth/external/providers': () => jsonResponse(PROVIDERS),
        'POST /api/v1/auth/external/begin': () => jsonResponse({ url }),
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    await click(buttonByText(container, 'Mit Google anmelden')!);
    await flush();
    expect(goTo).not.toHaveBeenCalled();
    expect(container.querySelector('[aria-live="assertive"]')?.textContent).toContain('schiefgelaufen');
  });
});

describe('errors after the provider', () => {
  it.each([
    ['external_failed', 'hat nicht geklappt oder wurde abgebrochen'],
    [
      'external_unknown',
      'Diesen Zugang kennen wir nicht. Nutze deine Einladung oder melde dich mit Passkey an. Bei Fragen hilft der Vorstand.',
    ],
    ['external_in_use', 'gehört schon zu einem anderen Zugang'],
    ['invalid_token', 'Dieser Einladungslink gilt nicht'],
    ['<b>gibt-es-nicht</b>', 'Etwas ist schiefgelaufen'],
  ])('?fehler=%s shows its text and leaves the address', async (code, text) => {
    stubApi({ status: SIGNED_OUT });
    stubWebAuthn();
    const app = await renderMembersApp({ path: `/anmelden?fehler=${encodeURIComponent(code)}&weiter=x` });
    await flush();
    const live = app.container.querySelector('[aria-live="assertive"]');
    expect(live?.textContent).toContain(text);
    expect(live?.textContent).not.toContain('gibt-es-nicht');
    expect(app.current().pathname).toBe('/anmelden');
    expect(app.current().search).toBe('?weiter=x');
  });
});

const CEREMONY_PATH = '/anmelden?schritt=zweiter-faktor#cer-1';

function secondRoutes({
  begin = () => jsonResponse({ ceremony: 'cer-2', options: { challenge: 'x' }, totp: true }),
  finish,
}: {
  begin?: () => Response;
  finish: (init?: RequestInit) => Response;
}) {
  let status: unknown = SIGNED_OUT;
  return stubApi({
    routes: {
      'GET /api/v1/auth/status': () => jsonResponse(status),
      'POST /api/v1/auth/external/second/begin': begin,
      'POST /api/v1/auth/external/second/finish': (init) => {
        const res = finish(init);
        if (res.ok) status = SIGNED_IN;
        return res;
      },
    },
  });
}

describe('second step after the provider', () => {
  afterEach(() => window.history.replaceState(null, '', '/'));

  it('removes the ceremony from the address and signs in with a code', async () => {
    window.history.replaceState(null, '', CEREMONY_PATH);
    const mock = secondRoutes({
      finish: (init) =>
        requestBody(init).code === '123456'
          ? jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } })
          : jsonResponse({ error: 'totp_invalid' }, 401),
    });
    stubWebAuthn();
    const app = await renderMembersApp({ path: CEREMONY_PATH });
    await flush();
    expect(window.location.hash).toBe('');
    expect(app.container.querySelector('h1')?.textContent).toBe('Anmeldung bestätigen');
    const begin = mock.mock.calls.find(([u]) => u === '/api/v1/auth/external/second/begin');
    expect(requestBody(begin?.[1])).toEqual({ ceremony: 'cer-1' });

    const input = app.container.querySelector<HTMLInputElement>('input[name="code"]');
    await type(input, '000000');
    await submitForm(app.container.querySelector('form'));
    await flush();
    expect(input?.getAttribute('aria-invalid')).toBe('true');
    expect(app.text()).toContain('Der Code stimmt nicht');

    await type(input, '123456');
    await submitForm(app.container.querySelector('form'));
    await flush();
    const finishes = mock.mock.calls.filter(([u]) => u === '/api/v1/auth/external/second/finish');
    expect(requestBody(finishes.at(-1)?.[1])).toEqual({ ceremony: 'cer-2', code: '123456' });
    expect(app.current().pathname).toBe('/');
    expect(calls(mock).join('\n')).not.toContain('#cer-1');
  });

  it.each([
    [401, 'totp_replay', 'schon verwendet', false],
    [429, 'totp_locked', 'Bitte warte eine Weile und melde dich dann erneut an. Oder bestätige jetzt mit deinem Passkey.', false],
    [401, 'ceremony_expired', 'Die Anmeldung ist abgelaufen', true],
  ])('explains %i %s', async (status, error, text, ended) => {
    window.history.replaceState(null, '', CEREMONY_PATH);
    secondRoutes({ finish: () => jsonResponse({ error }, status) });
    stubWebAuthn();
    const app = await renderMembersApp({ path: CEREMONY_PATH });
    await flush();
    await type(app.container.querySelector('input[name="code"]'), '123456');
    await submitForm(app.container.querySelector('form'));
    await flush();
    expect(app.text()).toContain(text);
    const again = buttonByText(app.container, 'Erneut anmelden');
    expect(again !== undefined).toBe(ended);
    if (again) {
      await click(again);
      await flush();
      expect(app.current().search).toBe('');
      expect(signInButton(app.container)).toBeDefined();
    }
  });

  it('offers to sign in again when the ceremony expired before', async () => {
    window.history.replaceState(null, '', CEREMONY_PATH);
    secondRoutes({ begin: () => jsonResponse({ error: 'ceremony_expired' }, 401), finish: () => jsonResponse({}) });
    stubWebAuthn();
    const app = await renderMembersApp({ path: CEREMONY_PATH });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('5 Minuten');
    expect(buttonByText(app.container, 'Erneut anmelden')).toBeDefined();
    expect(app.container.querySelector('input[name="code"]')).toBeNull();
  });

  it.each([
    ['900', true, 'Bitte warte 15 Minuten und melde dich dann erneut an. Oder bestätige jetzt mit deinem Passkey.'],
    ['60', false, 'Bitte warte 1 Minute und melde dich dann erneut an.'],
  ])('takes the lock of the codes from Retry-After %s', async (retryAfter, passkey, text) => {
    window.history.replaceState(null, '', CEREMONY_PATH);
    secondRoutes({
      begin: () => jsonResponse({ ceremony: 'cer-2', options: passkey ? { challenge: 'x' } : null, totp: true }),
      finish: () =>
        new Response(JSON.stringify({ error: 'totp_locked' }), {
          status: 429,
          headers: { 'Content-Type': 'application/json', 'Retry-After': retryAfter },
        }),
    });
    stubWebAuthn();
    const app = await renderMembersApp({ path: CEREMONY_PATH });
    await flush();
    await type(app.container.querySelector('input[name="code"]'), '123456');
    await submitForm(app.container.querySelector('form'));
    await flush();
    expect(app.text()).toContain(text);
    if (!passkey) expect(app.text()).not.toContain('Oder bestätige');
  });

  it('lets a cancelled passkey prompt be tried again', async () => {
    window.history.replaceState(null, '', CEREMONY_PATH);
    const mock = secondRoutes({
      begin: () => jsonResponse({ ceremony: 'cer-2', options: { challenge: 'x' }, totp: false }),
      finish: () => jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } }),
    });
    const webauthn = stubWebAuthn();
    webauthn.get.mockRejectedValueOnce(notAllowed());
    const app = await renderMembersApp({ path: CEREMONY_PATH });
    await flush();
    await click(buttonByText(app.container, 'Mit Passkey bestätigen')!);
    await flush();
    expect(app.text()).toContain('Die Passkey-Abfrage wurde abgebrochen');
    expect(buttonByText(app.container, 'Erneut anmelden')).toBeUndefined();
    expect(calls(mock)).not.toContain('POST /api/v1/auth/external/second/finish');

    await click(buttonByText(app.container, 'Mit Passkey bestätigen')!);
    await flush();
    expect(webauthn.get).toHaveBeenCalledTimes(2);
    expect(calls(mock)).toContain('POST /api/v1/auth/external/second/finish');
    expect(app.current().pathname).toBe('/');
  });

  it('lets all its buttons wrap on narrow screens', async () => {
    window.history.replaceState(null, '', CEREMONY_PATH);
    secondRoutes({ finish: () => jsonResponse({ error: 'ceremony_expired' }, 401) });
    stubWebAuthn();
    const app = await renderMembersApp({ path: CEREMONY_PATH });
    await flush();
    for (const text of ['Mit Passkey bestätigen', 'Mit Code bestätigen', 'Abbrechen']) {
      expect(buttonByText(app.container, text)?.className).toContain(wrapButtonClass);
    }
    await type(app.container.querySelector('input[name="code"]'), '123456');
    await submitForm(app.container.querySelector('form'));
    await flush();
    expect(buttonByText(app.container, 'Erneut anmelden')?.className).toContain(wrapButtonClass);
  });

  it('confirms with a passkey from the options', async () => {
    window.history.replaceState(null, '', CEREMONY_PATH);
    const mock = secondRoutes({
      begin: () => jsonResponse({ ceremony: 'cer-2', options: { challenge: 'x' }, totp: false }),
      finish: () => jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } }),
    });
    const webauthn = stubWebAuthn();
    const app = await renderMembersApp({ path: CEREMONY_PATH });
    await flush();
    expect(app.container.querySelector('input[name="code"]')).toBeNull();
    await click(buttonByText(app.container, 'Mit Passkey bestätigen')!);
    await flush();
    expect(webauthn.PublicKeyCredential.parseRequestOptionsFromJSON).toHaveBeenCalledWith({ challenge: 'x' });
    expect(webauthn.get).toHaveBeenCalled();
    const finish = mock.mock.calls.find(([u]) => u === '/api/v1/auth/external/second/finish');
    expect(requestBody(finish?.[1])).toEqual({ ceremony: 'cer-2', credential: { id: 'cred' } });
    expect(app.current().pathname).toBe('/');
  });
});

describe('sign-in under another address', () => {
  const note = (root: ParentNode) =>
    [...root.querySelectorAll('[role="note"]')].find((e) => e.textContent?.includes('anderen Adresse'));

  it('points to public_origin with the current path', async () => {
    stubApi({ status: { ...SIGNED_OUT, public_origin: 'http://verein.localhost:8300' } });
    stubWebAuthn();
    const { container } = await renderApp({ path: `/anmelden?weiter=${encodeURIComponent(AUTHORIZE)}` });
    await flush();
    const hint = note(container);
    expect(hint?.textContent).toContain('nur unter http://verein.localhost:8300');
    expect(hint?.querySelector('a')?.getAttribute('href')).toBe(
      `http://verein.localhost:8300/anmelden?weiter=${encodeURIComponent(AUTHORIZE)}`,
    );
    // Above the sign-in button.
    const all = [...container.querySelectorAll('[role="note"], button')];
    expect(all.indexOf(hint!)).toBeLessThan(all.indexOf(signInButton(container)));
  });

  it.each([
    ['the same origin', () => window.location.origin],
    ['no public_origin', () => undefined],
  ])('shows no hint with %s', async (_, origin) => {
    stubApi({ status: { ...SIGNED_OUT, public_origin: origin() } });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    expect(note(container)).toBeUndefined();
    expect(container.querySelector('a[href^="http://verein"]')).toBeNull();
  });
});

describe('logo on the sign-in page', () => {
  it('shows the logo of VereinOS right before the name, as decoration', async () => {
    signInRoutes();
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    const img = container.querySelector('main img');
    expect(img?.getAttribute('src')).toBe('/icon.svg');
    expect(img?.getAttribute('alt')).toBe('');
    expect(img?.parentElement?.textContent).toBe('VereinOS');
    expect(img?.parentElement?.firstElementChild).toBe(img);
  });
});
