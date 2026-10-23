import { beforeEach, describe, expect, it, vi } from 'vitest';
import { click, flush, jsonResponse, renderApp, SIGNED_IN, SIGNED_OUT, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';
import { goTo } from '@/lib/reload';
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

describe('continuePath', () => {
  it.each([
    [AUTHORIZE, AUTHORIZE],
    ['/oidc/authorize?', '/oidc/authorize?'],
    ['https://evil.example', undefined],
    ['//evil', undefined],
    ['//evil.example/oidc/authorize?x', undefined],
    ['/oidc/authorize', undefined],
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
