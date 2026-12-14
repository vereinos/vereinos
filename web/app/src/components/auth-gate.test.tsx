import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { renderMembersApp } from '@/test/members';
import { click, flush, jsonResponse, SIGNED_IN, SIGNED_OUT, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';
import { BACKUP_PATH } from '@/lib/backup';
import { markReturnToBackup } from '@/lib/backup-restore';
import { goTo } from '@/lib/reload';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

const RETURN_KEY = 'vos.backupRestore.return';
const AUTHORIZE = '/oidc/authorize?client_id=imkerei&state=s%201';

/** A core that signs in with the passkey; the session exists only afterwards. */
function signInRoutes() {
  let status: unknown = SIGNED_OUT;
  stubApi({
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
}

async function signIn(container: HTMLElement) {
  await flush();
  const b = [...container.querySelectorAll('button')].find((e) => e.textContent?.includes('Mit Passkey anmelden'));
  if (!b) throw new Error('no sign-in button');
  await click(b);
  await flush();
  await flush();
}

beforeEach(() => vi.mocked(goTo).mockClear());
afterEach(() => window.sessionStorage.clear());

describe('the sign-in after a restore', () => {
  it('leads back to the Backup page and clears the mark', async () => {
    signInRoutes();
    markReturnToBackup();
    const app = await renderMembersApp({ path: '/anmelden' });
    await signIn(app.container);
    expect(app.current().pathname).toBe(BACKUP_PATH);
    expect(window.sessionStorage.getItem(RETURN_KEY)).toBeNull();
  });

  it('leads back with a session the page did not know of yet', async () => {
    stubApi({ status: SIGNED_IN });
    markReturnToBackup();
    const app = await renderMembersApp({ path: '/anmelden' });
    await flush();
    expect(app.current().pathname).toBe(BACKUP_PATH);
    expect(window.sessionStorage.getItem(RETURN_KEY)).toBeNull();
  });

  it('goes to the start page without the mark', async () => {
    signInRoutes();
    const app = await renderMembersApp({ path: '/anmelden' });
    await signIn(app.container);
    expect(app.current().pathname).toBe('/');
  });

  it('follows weiter of a module before the mark', async () => {
    signInRoutes();
    markReturnToBackup();
    const app = await renderMembersApp({ path: `/anmelden?weiter=${encodeURIComponent(AUTHORIZE)}` });
    await signIn(app.container);
    expect(goTo).toHaveBeenCalledExactlyOnceWith(AUTHORIZE);
    expect(app.current().pathname).not.toBe(BACKUP_PATH);
  });

  it('keeps nothing but the mark', () => {
    markReturnToBackup();
    expect(window.sessionStorage.length).toBe(1);
    expect(window.sessionStorage.getItem(RETURN_KEY)).toBe('1');
  });
});
