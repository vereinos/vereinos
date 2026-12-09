import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { goTo } from '@/lib/reload';
import { renderMembersApp, type } from '@/test/members';
import { calls, click, flush, jsonResponse, SIGNED_IN, SIGNED_OUT, stubApi } from '@/test/render';
import { notAllowed, stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

async function submit(form: HTMLFormElement | null | undefined) {
  if (!form) throw new Error('form not found');
  await act(async () => {
    form.requestSubmit();
  });
}

function body(init?: RequestInit) {
  return JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
}

const NEW_ACCOUNT = { ...SIGNED_IN, account: { id: 'acc-2', display_name: 'Kasse', factors: { passkeys: 1, totp: false } } };

afterEach(() => window.history.replaceState(null, '', '/'));

describe('invitation page', () => {
  it('takes the token from the fragment, creates a passkey and welcomes on the security page once', async () => {
    window.history.replaceState(null, '', '/einladung#tok-inv');
    const replace = vi.spyOn(window.history, 'replaceState');
    let status: unknown = SIGNED_OUT;
    const mock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'GET /api/v1/auth/passkeys': () =>
          jsonResponse({ passkeys: [{ id: 'k', name: '', created_at: '2026-10-22T08:00:00Z', synced: true }] }),
        'POST /api/v1/auth/invite/begin': () => jsonResponse({ ceremony: 'c1', options: { challenge: 'x' } }),
        'POST /api/v1/auth/invite/finish': () => {
          status = NEW_ACCOUNT;
          return jsonResponse({ account: { id: 'acc-2', display_name: 'Kasse' }, expires_at: '2026-10-22T21:00:00Z' });
        },
      },
    });
    const webauthn = stubWebAuthn();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    expect(replace).toHaveBeenCalled();
    expect(window.location.hash).toBe('');
    expect(window.location.pathname).toBe('/einladung');
    const h1 = app.container.querySelector('h1');
    expect(h1?.textContent).toBe('Einladung annehmen');
    expect(document.activeElement).toBe(h1);
    expect(app.text()).toContain('Pseudonym ist erlaubt');

    await type(app.container.querySelector('input[name="display_name"]'), ' Kasse ');
    await submit(app.container.querySelector('form'));
    await flush();
    const begin = mock.mock.calls.find(([u]) => u === '/api/v1/auth/invite/begin');
    expect(body(begin?.[1])).toEqual({ token: 'tok-inv', display_name: 'Kasse' });
    expect(webauthn.create).toHaveBeenCalled();
    const finish = mock.mock.calls.find(([u]) => u === '/api/v1/auth/invite/finish');
    expect(body(finish?.[1])).toEqual({ ceremony: 'c1', credential: { id: 'new-cred' } });

    expect(app.container.querySelector('h1')?.textContent).toBe('Sicherheit');
    expect(app.current().pathname).toBe('/konto/sicherheit');
    const note = app.container.querySelector('[role="note"]');
    expect(note?.textContent).toContain('Willkommen bei VereinOS');
    expect(note?.textContent).toContain('zweiten Passkey');
    // Shown once: the history entry no longer asks for it.
    expect(app.current().state).toBeNull();
    expect(calls(mock).join('\n')).not.toContain('tok-inv');
  });

  it('says the link is not valid when the core refuses it', async () => {
    window.history.replaceState(null, '', '/einladung#old');
    stubApi({
      status: SIGNED_OUT,
      routes: { 'POST /api/v1/auth/invite/begin': () => jsonResponse({ error: 'invalid_token' }, 401) },
    });
    stubWebAuthn();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    await type(app.container.querySelector('input[name="display_name"]'), 'Kasse');
    await submit(app.container.querySelector('form'));
    await flush();
    const alert = app.container.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('Dieser Einladungslink gilt nicht (mehr)');
    expect(alert?.textContent).toContain('um einen neuen Link');
    expect(app.container.querySelector('form')).toBeNull();
  });

  it('explains a refused invitation whose roles changed and keeps the form', async () => {
    window.history.replaceState(null, '', '/einladung#tok');
    stubApi({
      status: SIGNED_OUT,
      routes: {
        'POST /api/v1/auth/invite/begin': () => jsonResponse({ ceremony: 'c1', options: { challenge: 'x' } }),
        'POST /api/v1/auth/invite/finish': () => jsonResponse({ error: 'invite_rights_changed' }, 409),
      },
    });
    stubWebAuthn();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    await type(app.container.querySelector('input[name="display_name"]'), 'Kasse');
    await submit(app.container.querySelector('form'));
    await flush();
    expect(app.text()).toContain('Bitte frag in deinem Verein nach einer neuen Einladung');
    expect(app.text()).toContain('Ein Zugang wurde nicht eingerichtet');
    expect(app.text()).not.toContain('invite_rights_changed');
  });

  it('says so right away without a token', async () => {
    window.history.replaceState(null, '', '/einladung');
    stubApi({ status: SIGNED_OUT });
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toContain('Dieser Einladungslink gilt nicht');
    expect(app.container.querySelector('form')).toBeNull();
  });

  it('asks for a display name before the passkey prompt and lets the prompt be cancelled', async () => {
    window.history.replaceState(null, '', '/einladung#tok');
    const mock = stubApi({
      status: SIGNED_OUT,
      routes: { 'POST /api/v1/auth/invite/begin': () => jsonResponse({ ceremony: 'c1', options: {} }) },
    });
    const webauthn = stubWebAuthn();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    await submit(app.container.querySelector('form'));
    const input = app.container.querySelector<HTMLInputElement>('input[name="display_name"]')!;
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(app.text()).toContain('Bitte gib einen Anzeigenamen ein.');
    expect(calls(mock).some((c) => c.includes('/invite/'))).toBe(false);

    // The passkey prompt waits until it is cancelled.
    webauthn.create.mockImplementation(
      (opts: CredentialCreationOptions) =>
        new Promise((_, reject) => opts.signal?.addEventListener('abort', () => reject(notAllowed()))),
    );
    await type(input, 'Kasse');
    await submit(app.container.querySelector('form'));
    await flush();
    const cancel = [...app.container.querySelectorAll('button')].find((b) => b.textContent === 'Abbrechen');
    expect(cancel).toBeDefined();
    await click(cancel!);
    await flush();
    expect(app.text()).toContain('abgebrochen');
    expect(app.current().pathname).toBe('/einladung');
  });

  it('asks whoever is signed in to sign out first', async () => {
    window.history.replaceState(null, '', '/einladung#tok');
    let status: unknown = SIGNED_IN;
    const mock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/logout': () => {
          status = SIGNED_OUT;
          return jsonResponse({});
        },
      },
    });
    stubWebAuthn();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    expect(app.text()).toContain('als Erika angemeldet');
    expect(app.container.querySelector('form')).toBeNull();
    const signOut = [...app.container.querySelectorAll('button')].find((b) => b.textContent === 'Erst abmelden');
    await click(signOut!);
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/auth/logout');
    // The token from the fragment is still there for the form.
    expect(app.container.querySelector('input[name="display_name"]')).not.toBeNull();
    expect(app.current().pathname).toBe('/einladung');
  });
});

describe('invitation with an external provider', () => {
  beforeEach(() => vi.mocked(goTo).mockClear());

  function externalRoutes() {
    return stubApi({
      status: SIGNED_OUT,
      routes: {
        'GET /api/v1/auth/external/providers': () => jsonResponse([{ id: 'google', name: 'Google' }]),
        'POST /api/v1/auth/external/begin': () => jsonResponse({ url: 'https://accounts.example/auth' }),
      },
    });
  }

  function acceptWith(root: ParentNode, name: string) {
    const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === `Mit ${name} annehmen`);
    if (!b) throw new Error(`no button for ${name}`);
    return b;
  }

  it('sends purpose invite with the token and the display name', async () => {
    window.history.replaceState(null, '', '/einladung#tok-inv');
    const mock = externalRoutes();
    stubWebAuthn();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    await type(app.container.querySelector('input[name="display_name"]'), ' Kasse ');
    await click(acceptWith(app.container, 'Google'));
    await flush();
    const begin = mock.mock.calls.find(([u]) => u === '/api/v1/auth/external/begin');
    expect(body(begin?.[1])).toEqual({
      provider: 'google',
      purpose: 'invite',
      invite_token: 'tok-inv',
      display_name: 'Kasse',
    });
    expect(goTo).toHaveBeenCalledExactlyOnceWith('https://accounts.example/auth');
  });

  it('asks for the display name first and sends nothing', async () => {
    window.history.replaceState(null, '', '/einladung#tok-inv');
    const mock = externalRoutes();
    stubWebAuthn();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    await click(acceptWith(app.container, 'Google'));
    await flush();
    const input = app.container.querySelector<HTMLInputElement>('input[name="display_name"]')!;
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(app.text()).toContain('Bitte gib einen Anzeigenamen ein.');
    expect(calls(mock).some((c) => c.includes('/external/begin'))).toBe(false);
    expect(goTo).not.toHaveBeenCalled();
  });

  it('works without passkey support in the browser', async () => {
    window.history.replaceState(null, '', '/einladung#tok-inv');
    externalRoutes();
    const app = await renderMembersApp({ path: '/einladung' });
    await flush();
    expect(app.text()).toContain('unterstützt Passkeys nicht');
    await type(app.container.querySelector('input[name="display_name"]'), 'Kasse');
    await click(acceptWith(app.container, 'Google'));
    await flush();
    expect(goTo).toHaveBeenCalledOnce();
  });
});
