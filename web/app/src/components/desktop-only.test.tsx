import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { AuthProvider, useAuth } from '@/lib/auth-context';
import { isPhone, PHONE_QUERY } from '@/lib/desktop-only';
import { useDesktopOnly } from '@/components/desktop-only';
import { PHONE, setDevice } from '@/test/media';
import { renderMembersApp, requests, stubMembersApi } from '@/test/members';
import { calls, click, flush, jsonResponse, render, renderApp, stubApi } from '@/test/render';
import { ADMIN, KASSE, rolesApi } from '@/test/roles';

const ME = 'acc-1';
const KEY = 'vos.desktopView.roles';

describe('the rule', () => {
  it.each([
    ['a phone upright', { width: 360, height: 780, coarse: true }, true],
    ['a phone sideways', { width: 900, height: 400, coarse: true }, true],
    ['a tablet sideways', { width: 1024, height: 768, coarse: true }, false],
    ['a tablet upright', { width: 768, height: 1024, coarse: true }, false],
    ['a narrow window with a mouse', { width: 500, height: 800, coarse: false }, false],
    ['a computer', { width: 1280, height: 800, coarse: false }, false],
  ])('%s is %s', (_, device, phone) => {
    setDevice(device);
    expect(isPhone()).toBe(phone);
  });

  it('is read again when the device turns', async () => {
    // Counts how often the rule is read, also when its answer stays.
    let reads = 0;
    const matchMedia = window.matchMedia.bind(window);
    vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => {
      const list = matchMedia(query);
      return {
        ...list,
        get matches() {
          if (query === PHONE_QUERY) reads++;
          return list.matches;
        },
      } as MediaQueryList;
    });
    function Probe() {
      const { blocked } = useDesktopOnly('roles');
      return <p>{blocked ? 'blocked' : 'free'}</p>;
    }
    stubApi();
    setDevice({ width: 1024, height: 768, coarse: true });
    const app = await render(
      <AuthProvider>
        <Probe />
      </AuthProvider>,
    );
    await flush();
    expect(app.text()).toBe('free');
    // A phone sideways turned upright stays blocked; a tablet does not.
    await act(async () => setDevice({ width: 900, height: 400, coarse: true }));
    expect(app.text()).toBe('blocked');
    const before = reads;
    await act(async () => setDevice({ width: 400, height: 900, coarse: true }));
    expect(reads).toBeGreaterThan(before);
    expect(app.text()).toBe('blocked');
    await act(async () => setDevice({ width: 768, height: 1024, coarse: true }));
    expect(app.text()).toBe('free');
  });
});

/** The roles page on a phone; desktop-view answers status (204 by default). */
async function openRoles(status = 204) {
  setDevice(PHONE);
  const api = rolesApi({ roles: [ADMIN, KASSE], held: { admin: [ME] } });
  const answers = { status };
  const { mock } = stubMembersApi({
    override: (method, url, init) => {
      if (method === 'POST' && url === '/api/v1/auth/desktop-view') {
        return answers.status === 204 ? new Response(null, { status: 204 }) : jsonResponse({ error: 'internal' }, answers.status);
      }
      return api.handle(method, url, init);
    },
  });
  const app = await renderMembersApp({ path: '/verwaltung/rollen' });
  await flush();
  return { mock, app, answers };
}

const notice = () => document.querySelector<HTMLElement>('main [data-desktop-only="roles"]');
const mainButtons = () => [...document.querySelectorAll('main button')].map((b) => b.textContent?.trim());
const createLink = () => [...document.querySelectorAll('main a')].find((a) => a.textContent === 'Eigene Funktion anlegen');
const desktopViews = (mock: ReturnType<typeof stubMembersApi>['mock']) =>
  mock.mock.calls.filter(([url, init]) => String(url) === '/api/v1/auth/desktop-view' && init?.method === 'POST').map(([, init]) => JSON.parse(String(init?.body)));

function button(root: ParentNode, text: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].find((e) => e.open);
  if (!d) throw new Error('no open dialog');
  return d;
}

async function submit(dialog: HTMLDialogElement) {
  await act(async () => {
    dialog.querySelector('form')!.requestSubmit();
  });
  await flush();
}

describe('the notice', () => {
  it('shows once with a help link and a button of 48 px, without writing buttons', async () => {
    await openRoles();
    const n = notice();
    expect(document.querySelectorAll('main [data-desktop-only]')).toHaveLength(1);
    expect(n?.querySelector('h2')?.textContent).toBe('Bitte am Computer erledigen');
    expect(n?.textContent).toContain('Ansehen kannst du hier weiterhin alles.');
    expect(n?.querySelector('a[href="/hilfe/am-computer"]')?.textContent).toContain('Warum nur am Computer?');
    const open = button(n!, 'Trotzdem in der Desktop-Ansicht öffnen');
    expect(open.className).toContain('min-h-12');
    expect(mainButtons()).toEqual(['Trotzdem in der Desktop-Ansicht öffnen']);
    expect(createLink()).toBeUndefined();
    // The roles stay readable.
    expect(document.querySelector('main')?.textContent).toContain('Kassenwart');
  });

  it('asks first and does nothing on cancel', async () => {
    const { mock } = await openRoles();
    await click(button(notice()!, 'Trotzdem in der Desktop-Ansicht öffnen'));
    const dialog = openDialog();
    expect(dialog.getAttribute('role')).toBe('alertdialog');
    expect(dialog.textContent).toContain('Das wird im Prüfprotokoll vermerkt.');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog, 'Abbrechen'));
    expect(desktopViews(mock)).toEqual([]);
    expect(notice()).not.toBeNull();
  });
});

describe('the exception', () => {
  it('calls the core with the area and unlocks only after its answer', async () => {
    const { mock } = await openRoles();
    await click(button(notice()!, 'Trotzdem in der Desktop-Ansicht öffnen'));
    expect(sessionStorage.getItem(KEY)).toBeNull();
    await submit(openDialog());
    expect(desktopViews(mock)).toEqual([{ area: 'roles' }]);
    expect(sessionStorage.getItem(KEY)).toBe(ME);
    expect(notice()).toBeNull();
    expect(createLink()).toBeDefined();
    expect(mainButtons()).toContain('Funktion anpassen');
    expect(document.activeElement?.tagName).toBe('H1');
  });

  it('stays locked with a message and offers to try again', async () => {
    const { mock, answers } = await openRoles(500);
    await click(button(notice()!, 'Trotzdem in der Desktop-Ansicht öffnen'));
    await submit(openDialog());
    expect(sessionStorage.getItem(KEY)).toBeNull();
    expect(notice()?.querySelector('[data-desktop-only-error]')?.textContent).toContain('Die Seite bleibt gesperrt');
    expect(createLink()).toBeUndefined();
    expect(document.querySelector('dialog[open]')).toBeNull();

    answers.status = 204;
    await click(button(notice()!, 'Erneut versuchen'));
    await flush();
    expect(desktopViews(mock)).toHaveLength(2);
    expect(notice()).toBeNull();
    expect(createLink()).toBeDefined();
  });

  it('names too many tries', async () => {
    await openRoles(429);
    await click(button(notice()!, 'Trotzdem in der Desktop-Ansicht öffnen'));
    await submit(openDialog());
    expect(notice()?.textContent).toContain('zu oft geöffnet');
  });

  it('does not count for another account', async () => {
    sessionStorage.setItem(KEY, 'acc-other');
    const { mock } = await openRoles();
    expect(notice()).not.toBeNull();
    expect(createLink()).toBeUndefined();
    expect(requests(mock).some((r) => r.includes('desktop-view'))).toBe(false);
  });

  it('holds on the own account without asking again', async () => {
    sessionStorage.setItem(KEY, ME);
    await openRoles();
    expect(notice()).toBeNull();
    expect(createLink()).toBeDefined();
  });

  it('ends when signing out, as do the drafts of "Anbieter hinzufügen", "Person einrichten" and "Funktion und Zugang ändern"', async () => {
    sessionStorage.setItem(KEY, ME);
    sessionStorage.setItem('vos.personWizard', '{"givenName":"Anna"}');
    sessionStorage.setItem('vos.personChange', '{"memberId":"m1"}');
    localStorage.setItem('vos.modulePublishers.draft', '{"account":"acc-1"}');
    sessionStorage.setItem('vos.desktopView.modules', ME);
    sessionStorage.setItem('other', 'stays');
    stubApi({ routes: { 'POST /api/v1/auth/logout': () => jsonResponse({}) } });
    function SignOut() {
      const { signOut } = useAuth();
      return (
        <button type="button" onClick={() => void signOut()}>
          out
        </button>
      );
    }
    const app = await render(
      <AuthProvider>
        <SignOut />
      </AuthProvider>,
    );
    await flush();
    await click(app.container.querySelector('button'));
    await flush();
    expect(sessionStorage.getItem(KEY)).toBeNull();
    expect(sessionStorage.getItem('vos.desktopView.modules')).toBeNull();
    expect(sessionStorage.getItem('vos.personWizard')).toBeNull();
    expect(sessionStorage.getItem('vos.personChange')).toBeNull();
    expect(sessionStorage.getItem('other')).toBe('stays');
    expect(localStorage.getItem('vos.modulePublishers.draft')).toBeNull();
  });
});

describe('a new sign-in in the same tab', () => {
  it('drops the drafts of "Person einrichten" and "Funktion und Zugang ändern" a session left without signing out', async () => {
    sessionStorage.setItem('vos.personWizard', '{"givenName":"Anna"}');
    sessionStorage.setItem('vos.personChange', '{"memberId":"m1"}');
    const answer = { setup_required: false, authenticated: false };
    stubApi({ routes: { 'GET /api/v1/auth/status': () => jsonResponse(answer) } });
    let refresh: () => Promise<void> = async () => {};
    function Refresh() {
      refresh = useAuth().refresh;
      return null;
    }
    await render(
      <AuthProvider>
        <Refresh />
      </AuthProvider>,
    );
    await flush();
    expect(sessionStorage.getItem('vos.personWizard')).not.toBeNull();
    answer.authenticated = true;
    await act(() => refresh());
    expect(sessionStorage.getItem('vos.personWizard')).toBeNull();
    expect(sessionStorage.getItem('vos.personChange')).toBeNull();
  });
});

describe('pages without a test file of their own', () => {
  it('domain: the notice instead of the setup, which asks the core nothing', async () => {
    setDevice(PHONE);
    const mock = stubApi();
    const app = await renderApp({ path: '/verwaltung/verein/domain' });
    await flush();
    expect(app.container.querySelector('main h1')?.textContent).toBe('Domain und Zertifikate');
    expect(app.container.querySelectorAll('main [data-desktop-only="domain"]')).toHaveLength(1);
    expect(mainButtons()).toEqual(['Trotzdem in der Desktop-Ansicht öffnen']);
    expect(calls(mock).filter((c) => c.includes('/setup/domain'))).toEqual([]);
  });

  it('club: the notice instead of the switch for guests, the other areas stay', async () => {
    setDevice(PHONE);
    const mock = stubApi({ routes: { 'GET /api/v1/club': () => jsonResponse({ name: 'V', color: null, guests_enabled: true }) } });
    const app = await renderApp({ path: '/verwaltung/verein' });
    await flush();
    expect(app.container.querySelectorAll('main [data-desktop-only="club"]')).toHaveLength(1);
    // "My helpers" links to #gaeste; the target holds the notice while locked.
    expect(app.container.querySelector('main #gaeste [data-desktop-only="club"]')).not.toBeNull();
    expect(app.container.querySelector('main input[role="switch"]')).toBeNull();
    expect(app.container.querySelector('main a[href="/verwaltung/verein/domain"]')).not.toBeNull();
    expect(app.container.querySelector('main a[href="/verwaltung/verein/e-mail"]')).not.toBeNull();
    expect(calls(mock).filter((c) => !c.startsWith('GET'))).toEqual([]);
  });
});
