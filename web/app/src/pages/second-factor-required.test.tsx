import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { wrapButtonClass } from '@/components/wrap-button';
import { NOTICE_KEY } from '@/lib/second-factor-notice';
import { renderMembersApp } from '@/test/members';
import { calls, click, flush, jsonResponse, renderApp, SIGNED_IN, SIGNED_OUT, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

const ENFORCED = {
  ...SIGNED_IN,
  account: { ...SIGNED_IN.account, factors: { passkeys: 0, totp: false } },
  second_factor: { required: true, enforced: true, logins_left: 0, notice: true },
};
const WITH_PASSKEY = {
  ...SIGNED_IN,
  account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } },
  second_factor: { required: false, enforced: false, logins_left: 0, notice: false },
};

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

function button(root: ParentNode, text: string) {
  return [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
}

describe('enforced second factor', () => {
  it('shows only the setup page, also for /mitglieder', async () => {
    const mock = stubApi({ status: ENFORCED });
    const { container } = await renderApp({ path: '/verwaltung/mitglieder' });
    await flush();
    expect(container.querySelector('h1')?.textContent).toBe('Zweiten Faktor einrichten');
    expect(document.activeElement).toBe(container.querySelector('h1'));
    expect(container.querySelector('nav')).toBeNull();
    expect(button(container, 'Passkey einrichten')).toBeDefined();
    expect(button(container, 'Authenticator-App einrichten')).toBeDefined();
    expect(button(container, 'Abmelden')).toBeDefined();
    expect(button(container, 'Später')).toBeUndefined();
    expect(button(container, 'Jetzt nicht')).toBeUndefined();
    expect(container.querySelectorAll('button')).toHaveLength(3);
    // Long translations wrap inside the buttons at 360 px.
    for (const b of container.querySelectorAll('button')) expect(b.className).toContain(wrapButtonClass);
    // The terms are explained, and why the passkey comes first.
    expect(container.textContent).toContain('Ein zweiter Faktor ist ein zusätzlicher Schutz');
    expect(container.textContent).toContain('Wir empfehlen den Passkey');
    // The members page did not load behind it.
    expect(calls(mock).some((c) => c.includes('/api/v1/members'))).toBe(false);
  });

  it('shows the app after a passkey is set up', async () => {
    let status: unknown = ENFORCED;
    stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/passkeys/begin': () => jsonResponse({ ceremony: 'p1', options: { challenge: 'x' } }),
        'POST /api/v1/auth/passkeys/finish': () => {
          status = WITH_PASSKEY;
          return jsonResponse({});
        },
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: '/' });
    await flush();
    await click(button(container, 'Passkey einrichten')!);
    await act(async () => {
      openDialog().querySelector('form')!.requestSubmit();
    });
    await flush();
    expect(container.querySelector('nav')).not.toBeNull();
    expect(container.querySelector('h1')?.textContent).not.toBe('Zweiten Faktor einrichten');
  });

  it('asks to sign out and in again when the 10 minutes are over', async () => {
    stubApi({
      status: ENFORCED,
      routes: { 'POST /api/v1/auth/totp/begin': () => jsonResponse({ error: 'reauth_required' }, 403) },
    });
    const { container } = await renderApp({ path: '/' });
    await flush();
    await click(button(container, 'Authenticator-App einrichten')!);
    await flush();
    expect(container.querySelector('[aria-live="assertive"]')?.textContent).toBe(
      'Bitte melde dich ab und erneut an, dann kannst du weitermachen.',
    );
  });

  it('signs out and forgets the notice choice', async () => {
    let status: unknown = ENFORCED;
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
    window.localStorage.setItem(NOTICE_KEY, JSON.stringify({ account: 'acc-1', loginsLeft: 1, choice: 'later' }));
    const { container } = await renderApp({ path: '/' });
    await flush();
    await click(button(container, 'Abmelden')!);
    await flush();
    expect(calls(mock)).toContain('POST /api/v1/auth/logout');
    expect(window.localStorage.getItem(NOTICE_KEY)).toBeNull();
    expect(button(container, 'Mit Passkey anmelden')).toBeDefined();
  });

  it('follows a 403 second_factor_required from any request', async () => {
    let status: unknown = SIGNED_IN;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url === '/api/v1/auth/status') return jsonResponse(status);
        if (url.startsWith('/api/v1/members')) {
          status = ENFORCED;
          return jsonResponse({ error: 'second_factor_required' }, 403);
        }
        return jsonResponse({ error: 'not_found' }, 404);
      }),
    );
    const app = await renderMembersApp({ path: '/verwaltung/mitglieder' });
    await flush();
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Zweiten Faktor einrichten');
    expect(app.container.querySelector('nav')).toBeNull();
  });
});
