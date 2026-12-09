import { act } from 'react';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, useLocation, useNavigate, type Location, type NavigateFunction } from 'react-router';
import { describe, expect, it } from 'vitest';
import { App } from '@/app';
import { createI18n } from '@/i18n';
import { AuthProvider, useAuth } from '@/lib/auth-context';
import { GrantsProvider, useGrants } from '@/lib/grants-context';
import { SettingsProvider } from '@/lib/settings-context';
import { apiMember, renderMembersApp, requests, rowNames, stubMembersApi, type } from '@/test/members';
import {
  calls,
  click,
  expectForbidden,
  flush,
  jsonResponse,
  ME_RIGHTS,
  NO_ACCOUNT,
  render,
  renderApp,
  RIGHTS_ADMIN,
  RIGHTS_NONE,
  rightsOnly,
  settingsButton,
  SIGNED_IN,
  SIGNED_OUT,
  stubApi,
} from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

const CORE = 'http://localhost:8300';

function topbar(admin: boolean) {
  return () =>
    jsonResponse({
      account: { displayName: 'Erika' },
      coreUrl: CORE,
      modules: [],
      ...(admin ? { admin: { url: `${CORE}/verwaltung` } } : {}),
      counters: {},
    });
}

const navLabels = (c: HTMLElement) => [...c.querySelectorAll('nav li')].map((li) => li.textContent);
const shadow = (c: HTMLElement) => c.querySelector('vos-topbar')!.shadowRoot!;

async function gridTiles(c: HTMLElement) {
  await click(shadow(c).querySelector('.grid-btn'));
  return [...shadow(c).querySelectorAll<HTMLAnchorElement>('.tile')];
}

/** Texts of the links in the settings menu, once opened. */
async function menuEntries(c: HTMLElement) {
  await click(settingsButton(c));
  const menu = c.querySelector<HTMLElement>('[role="dialog"]')!;
  return [...menu.querySelectorAll('a')].map((a) => a.textContent ?? '');
}

describe('an account without roles', () => {
  it('sees only desk and notifications, no "Verwaltung" in the grid or the menu', async () => {
    stubApi({ rights: RIGHTS_NONE, routes: { 'GET /api/v1/topbar': topbar(false) } });
    const app = await renderApp();
    await flush();
    expect(navLabels(app.container)).toEqual(['Schreibtisch', 'Kalender', 'Postfach', 'Benachrichtigungen']);
    const tiles = await gridTiles(app.container);
    expect(tiles.map((t) => t.querySelector('.tile-name')?.textContent)).toEqual(['Verein']);
    const entries = await menuEntries(app.container);
    for (const gone of ['Verwaltung', 'Verein einrichten', 'Domain und Zertifikate']) {
      expect(entries).not.toContain(gone);
    }
    expect(entries).toContain('Hilfe');
  });

  it.each(['/verwaltung', '/verwaltung/konten', '/mitglieder/abc', '/verwaltung/verein', '/verwaltung/verein/domain'])(
    'gets "Dafür fehlt dir die Berechtigung" on %s, without asking the API',
    async (path) => {
      const mock = stubApi({ rights: RIGHTS_NONE });
      const app = await renderApp({ path });
      await flush();
      expectForbidden(app.container);
      expect(document.title).toBe('Dafür fehlt dir die Berechtigung – VereinOS');
      expect(calls(mock).filter((c) => /\/api\/v1\/(accounts|members|roles|setup)/.test(c))).toEqual([]);
      // The administration keeps its own navigation, without targets the account may not use.
      expect(navLabels(app.container)).toEqual(['Übersicht']);
    },
  );

  it('the link of Forbidden leads to the desk', async () => {
    stubApi({ rights: RIGHTS_NONE });
    const app = await renderApp({ path: '/verwaltung/rollen' });
    await flush();
    await click(app.container.querySelector('main [data-forbidden] a'));
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Willkommen bei VereinOS');
    expect(navLabels(app.container)).toEqual(['Schreibtisch', 'Kalender', 'Postfach', 'Benachrichtigungen']);
  });
});

describe('an account with only core.members.read', () => {
  it('sees overview, people and structure, the tiles people, departments and export, and the list loads', async () => {
    stubMembersApi({ members: [apiMember('Anna', 'Aktiv')], rights: rightsOnly('core.members.read') });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur']);
    expect(app.container.querySelector('h1')?.textContent).toBe('Verwaltung');
    const tiles = [...app.container.querySelectorAll<HTMLAnchorElement>('main ul a')];
    expect(tiles.map((a) => a.getAttribute('href'))).toEqual(['/verwaltung/personen', '/verwaltung/abteilungen', '/verwaltung/export']);
    expect(app.text()).not.toContain('noch nicht fertig eingerichtet');
    await click(tiles[0]!);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Personen');
    expect(rowNames(app.container)).toEqual(['Aktiv, Anna']);
  });

  it('the settings menu leads to the administration', async () => {
    stubApi({ rights: rightsOnly('core.members.read') });
    const app = await renderApp();
    await flush();
    const entries = await menuEntries(app.container);
    expect(entries).toContain('Verwaltung');
    expect(entries).not.toContain('Verein einrichten');
    expect(entries).not.toContain('Domain und Zertifikate');
  });

  it('a module right alone opens no administration', async () => {
    stubApi({ rights: RIGHTS_NONE, routes: { 'GET /api/v1/topbar': topbar(false) } });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expectForbidden(app.container);
  });
});

describe('admin', () => {
  it('sees all six targets, all three club links and the marked tile "Verwaltung"', async () => {
    stubApi({ rights: RIGHTS_ADMIN, routes: { 'GET /api/v1/topbar': topbar(true) } });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach', 'Verein', 'Funktionen']);
    expect(app.container.querySelector('nav')?.getAttribute('aria-label')).toBe('Navigation der Verwaltung');
    expect(app.container.querySelector('nav [aria-current="page"]')?.textContent).toBe('Übersicht');

    const bar = app.container.querySelector('vos-topbar')!;
    expect(bar.getAttribute('area')).toBe('verwaltung');
    expect(shadow(app.container).querySelector('.app-name')?.textContent).toBe('Verwaltung');
    const tiles = await gridTiles(app.container);
    expect(tiles.map((t) => t.querySelector('.tile-name')?.textContent)).toEqual(['Verein', 'Verwaltung']);
    expect(tiles[1]!.getAttribute('aria-current')).toBe('page');
    expect(tiles[0]!.hasAttribute('aria-current')).toBe(false);

    await click(app.container.querySelector('nav a[href="/verwaltung/verein"]'));
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Verein');
    const links = [...app.container.querySelectorAll('main ul a')].map((a) => a.getAttribute('href'));
    expect(links).toEqual(['/verwaltung/verein/einrichten', '/verwaltung/verein/e-mail', '/verwaltung/verein/angaben-mitglieder', '/verwaltung/verein/domain', '/verwaltung/verein/ki']);
  });

  it("in the members' area the bar names the club and marks its tile", async () => {
    stubApi({ rights: RIGHTS_ADMIN, routes: { 'GET /api/v1/topbar': topbar(true) } });
    const app = await renderApp({ path: '/' });
    await flush();
    expect(app.container.querySelector('vos-topbar')!.hasAttribute('area')).toBe(false);
    expect(shadow(app.container).querySelector('.app-name')?.textContent).toBe('Verein');
    const tiles = await gridTiles(app.container);
    expect(tiles[0]!.getAttribute('aria-current')).toBe('page');
    expect(tiles[1]!.getAttribute('href')).toBe(`${CORE}/verwaltung`);
    expect(navLabels(app.container)).toEqual(['Schreibtisch', 'Kalender', 'Postfach', 'Benachrichtigungen']);
  });
});

describe('the inbox in the navigation of the administration', () => {
  /** Labels of the entries the navigation bar below 600px shows. */
  const barLabels = (c: HTMLElement) =>
    [...c.querySelectorAll('nav li')].filter((li) => !li.classList.contains('max-medium:hidden')).map((li) => li.textContent);

  it('shows "Postfach" with core.inbox.manage, not without', async () => {
    stubApi({ rights: rightsOnly('core.inbox.manage'), routes: { 'GET /api/v1/inbox/admin/documents': () => jsonResponse({ items: [] }) } });
    let app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Postfach']);
    stubApi({ rights: rightsOnly('core.members.read') });
    app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).not.toContain('Postfach');
  });

  it('marks "Postfach" on its subpages', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/verwaltung/postfach/druckliste' });
    await flush();
    expect(app.container.querySelector('nav [aria-current="page"]')?.textContent).toBe('Postfach');
  });

  it('has six entries with every right, four of them and "Mehr" in the bar below 600px', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).toHaveLength(6);
    expect(barLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach']);
    expect(app.container.querySelector('nav [data-nav-more] button')?.textContent).toBe('Mehr');
  });
});

describe('while the rights load or fail', () => {
  it('shows only targets without a right before the answer', async () => {
    let answer: (r: Response) => void = () => {};
    stubApi({ routes: { [`GET ${ME_RIGHTS}`]: () => new Promise<Response>((r) => (answer = r)) } });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).toEqual(['Übersicht']);
    expect(app.container.querySelector('main [role="status"]')?.textContent).toBe('Wird geladen …');
    await act(async () => answer(jsonResponse(RIGHTS_ADMIN)));
    await flush();
    expect(navLabels(app.container)).toHaveLength(6);
  });

  it('lets the API decide when the rights cannot be loaded', async () => {
    stubMembersApi({
      members: [apiMember('Berta', 'Bauer')],
      override: (_, url) => (url === ME_RIGHTS ? jsonResponse({ error: 'internal' }, 500) : undefined),
    });
    const app = await renderApp({ path: '/verwaltung/personen' });
    await flush();
    expect(rowNames(app.container)).toEqual(['Bauer, Berta']);
    expect(navLabels(app.container)).toEqual(['Übersicht']);
  });

  it('shows Forbidden when the API answers 403 forbidden on loading, though the rights said yes', async () => {
    stubMembersApi({
      override: (_, url) => (url.startsWith('/api/v1/members') ? jsonResponse({ error: 'forbidden' }, 403) : undefined),
    });
    const app = await renderApp({ path: '/verwaltung/personen' });
    await flush();
    expectForbidden(app.container);
  });

  it('offers "Erneut versuchen" on the start page when the rights fail, and loads them again', async () => {
    let fail = true;
    const mock = stubApi({
      routes: {
        [`GET ${ME_RIGHTS}`]: () => (fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse(RIGHTS_ADMIN)),
      },
    });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(app.container.querySelector('main [role="alert"]')?.textContent).toBe(
      'Deine Rechte konnten nicht geladen werden. Bitte prüfe die Verbindung und versuche es erneut.',
    );
    expect(app.container.querySelectorAll('main ul a')).toHaveLength(0);
    const retry = [...app.container.querySelectorAll('main button')].find((b) => b.textContent === 'Erneut versuchen');
    const asked = () => calls(mock).filter((c) => c === `GET ${ME_RIGHTS}`).length;
    const before = asked();

    // Fails again: the message stays.
    await click(retry ?? null);
    await flush();
    expect(asked()).toBe(before + 1);
    expect(app.container.querySelector('main [role="alert"]')).not.toBeNull();

    fail = false;
    await click([...app.container.querySelectorAll('main button')].find((b) => b.textContent === 'Erneut versuchen') ?? null);
    await flush();
    expect(app.container.querySelector('main [role="alert"]')).toBeNull();
    // Seven areas of the navigation (members, departments and groups under "Struktur", inbox, accounts, club, roles) and the tiles modules, backup, erasures, record of processing, export, club mail, import, system, terminal and transport.
    expect(app.container.querySelectorAll('main ul a')).toHaveLength(17);
    expect(navLabels(app.container)).toHaveLength(6);
  });

  it('says it in English', async () => {
    stubApi({ routes: { [`GET ${ME_RIGHTS}`]: () => jsonResponse({ error: 'internal' }, 500) } });
    const app = await renderApp({ path: '/verwaltung', settings: { scheme: 'system', language: 'en' } });
    await flush();
    expect(app.container.querySelector('main [role="alert"]')?.textContent).toBe(
      'Your rights could not be loaded. Please check the connection and try again.',
    );
    expect([...app.container.querySelectorAll('main button')].map((b) => b.textContent)).toContain('Try again');
    expect(app.container.querySelector('main a[href="/"]')?.textContent).toBe('Go to the desk');
  });

  it('explains an empty start page and offers to load the rights again', async () => {
    stubApi({ rights: rightsOnly('core.accounts.invite') });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Verwaltung');
    expect(app.container.querySelector('main [role="alert"]')?.textContent).toContain('Für dich gibt es hier gerade keinen Bereich');
    expect([...app.container.querySelectorAll('main button')].map((b) => b.textContent)).toContain('Erneut versuchen');
  });

  it('loads the rights again when the window becomes visible, and keeps them if that fails', async () => {
    let rights: unknown = rightsOnly('core.members.read');
    let fail = false;
    stubMembersApi({
      override: (_, url) =>
        url === ME_RIGHTS ? (fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse(rights)) : undefined,
    });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur']);

    const visible = async () => {
      await act(async () => document.dispatchEvent(new Event('visibilitychange')));
      await flush();
    };
    rights = RIGHTS_ADMIN;
    await visible();
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach', 'Verein', 'Funktionen']);

    fail = true;
    await visible();
    expect(navLabels(app.container)).toHaveLength(6);
    expect(app.container.querySelector('main [role="alert"]')).toBeNull();
  });

  it('loads the rights again after a 403 and then follows them, without asking on and on', async () => {
    let rights: unknown = RIGHTS_ADMIN;
    const { mock } = stubMembersApi({
      override: (_, url) => {
        if (url === ME_RIGHTS) return jsonResponse(rights);
        if (url.startsWith('/api/v1/members')) {
          // The role was taken away meanwhile.
          rights = rightsOnly('core.roles.read');
          return jsonResponse({ error: 'forbidden' }, 403);
        }
        return undefined;
      },
    });
    const app = await renderApp({ path: '/verwaltung/personen' });
    await flush();
    await flush();
    expectForbidden(app.container);
    expect(navLabels(app.container)).toEqual(['Übersicht', 'Funktionen']);
    // On start, for the Forbidden of the page, for the one of the guard; then it rests.
    const asked = () => requests(mock).filter((c) => c === `GET ${ME_RIGHTS}`).length;
    expect(asked()).toBe(3);
    await flush();
    expect(asked()).toBe(3);
  });

  it('asks only once more after a 403 while the rights cannot be loaded', async () => {
    const { mock } = stubMembersApi({
      override: (_, url) => {
        if (url === ME_RIGHTS) return jsonResponse({ error: 'internal' }, 500);
        if (url.startsWith('/api/v1/members')) return jsonResponse({ error: 'forbidden' }, 403);
        return undefined;
      },
    });
    const app = await renderApp({ path: '/verwaltung/personen' });
    await flush();
    await flush();
    expectForbidden(app.container);
    expect(requests(mock).filter((c) => c === `GET ${ME_RIGHTS}`)).toHaveLength(2);
  });
});

describe('the way back to the desk', () => {
  it('the start page of the administration links to the desk, beside the six targets', async () => {
    stubApi();
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(navLabels(app.container)).toHaveLength(6);
    const link = app.container.querySelector<HTMLAnchorElement>('main a[href="/"]');
    expect(link?.textContent).toBe('Zum Schreibtisch');
    await click(link);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Willkommen bei VereinOS');
    expect(navLabels(app.container)).toEqual(['Schreibtisch', 'Kalender', 'Postfach', 'Benachrichtigungen']);
  });
});

describe('old paths', () => {
  function renderAt(entries: string[]) {
    const seen: Location[] = [];
    const nav: { go?: NavigateFunction } = {};
    function Spy() {
      const location = useLocation();
      nav.go = useNavigate();
      if (seen[seen.length - 1] !== location) seen.push(location);
      return null;
    }
    return render(
      <I18nextProvider i18n={createI18n('de')}>
        <MemoryRouter initialEntries={entries} initialIndex={entries.length - 1}>
          <SettingsProvider initial={{ scheme: 'system', language: 'de' }}>
            <App />
            <Spy />
          </SettingsProvider>
        </MemoryRouter>
      </I18nextProvider>,
    ).then((r) => ({ ...r, seen, nav, at: () => seen[seen.length - 1]! }));
  }
  const where = (l: Location) => `${l.pathname}${l.search}${l.hash}`;

  it.each([
    ['/mitglieder', '/verwaltung/personen'],
    ['/mitglieder/abc?status=left', '/verwaltung/personen/abc?status=left'],
    ['/mitglieder/neu', '/verwaltung/personen/neu'],
    ['/verwaltung/mitglieder', '/verwaltung/personen'],
    ['/verwaltung/mitglieder/abc?x=1#a', '/verwaltung/personen/abc?x=1#a'],
    ['/verwaltung/mitglieder/neu', '/verwaltung/personen/neu'],
    ['/verwaltung/mitglieder?abteilung=d1&unter=0', '/verwaltung/personen?abteilung=d1&unter=0'],
    ['/konten?x=1#einladungen', '/verwaltung/konten?x=1#einladungen'],
    ['/rollen', '/verwaltung/rollen'],
    ['/verein/einrichten', '/verwaltung/verein/einrichten'],
    ['/einstellungen/domain?a=b', '/verwaltung/verein/domain?a=b'],
  ])('%s → %s, and "Back" does not return to the old path', async (old, now) => {
    stubMembersApi();
    const app = await renderAt(['/benachrichtigungen', old]);
    await flush();
    expect(where(app.at())).toBe(now);
    await act(async () => {
      await app.nav.go!(-1);
    });
    await flush();
    expect(app.at().pathname).toBe('/benachrichtigungen');
  });

  it('keeps /verwaltung/konten as the address of "Weitere Zugänge"', async () => {
    stubMembersApi({ override: (_, url) => (url === '/api/v1/accounts' ? jsonResponse({ accounts: [] }) : undefined) });
    const app = await renderAt(['/verwaltung/konten']);
    await flush();
    expect(app.at().pathname).toBe('/verwaltung/konten');
    expect(app.container.querySelector('h1')?.textContent).toBe('Weitere Zugänge');
  });

  it('keeps notification settings where they are', async () => {
    stubApi();
    const app = await renderAt(['/einstellungen/benachrichtigungen']);
    await flush();
    expect(app.at().pathname).toBe('/einstellungen/benachrichtigungen');
  });
});

describe('GrantsProvider', () => {
  it('loads the rights again on signing in, signing out and another account', async () => {
    let status: unknown = SIGNED_IN;
    const mock = stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        [`GET ${ME_RIGHTS}`]: () => jsonResponse(rightsOnly('core.roles.read')),
      },
    });
    let refresh: () => Promise<void> = async () => {};
    function Probe() {
      const grants = useGrants();
      refresh = useAuth().refresh;
      return <p id="probe">{grants.state === 'ready' ? [...grants.grants.rights].join(',') : grants.state}</p>;
    }
    const app = await render(
      <AuthProvider>
        <GrantsProvider>
          <Probe />
        </GrantsProvider>
      </AuthProvider>,
    );
    await flush();
    const probe = () => app.container.querySelector('#probe')?.textContent;
    const asked = () => calls(mock).filter((c) => c === `GET ${ME_RIGHTS}`).length;
    expect(probe()).toBe('core.roles.read');
    expect(asked()).toBe(1);

    await act(() => refresh());
    expect(asked()).toBe(1);

    status = SIGNED_OUT;
    await act(() => refresh());
    expect(probe()).toBe('loading');

    status = SIGNED_IN;
    await act(() => refresh());
    await flush();
    expect(asked()).toBe(2);

    status = { ...SIGNED_IN, account: { id: 'acc-2', display_name: 'Klaus' } };
    await act(() => refresh());
    await flush();
    expect(asked()).toBe(3);
    expect(probe()).toBe('core.roles.read');
  });
});

describe('first setup', () => {
  it('sends the first admin on to /verwaltung/verein/einrichten', async () => {
    let status: unknown = NO_ACCOUNT;
    stubApi({
      routes: {
        'GET /api/v1/auth/status': () => jsonResponse(status),
        'POST /api/v1/auth/setup/begin': () => jsonResponse({ ceremony: 'c1', options: { challenge: 'a' } }),
        'POST /api/v1/auth/setup/finish': () => {
          status = SIGNED_IN;
          return jsonResponse({ account: { id: 'acc-1', display_name: 'Erika' } });
        },
        'GET /api/v1/club/wizard': () => jsonResponse({ state: 'open', step: 0 }),
        'GET /api/v1/club': () => jsonResponse({ name: '', color: null }),
      },
    });
    stubWebAuthn();
    const app = await renderMembersApp({ path: '/einrichten' });
    await flush();
    await type(app.container.querySelector('input[name="code"]'), 'abcde-fghij-klmno-pqrst');
    await type(app.container.querySelector('input[name="display_name"]'), 'Erika');
    await click([...app.container.querySelectorAll('button')].find((b) => b.textContent === 'Passkey erstellen') ?? null);
    await flush();
    expect(app.current().pathname).toBe('/verwaltung/verein/einrichten');
    expect(app.container.querySelector('h1')?.textContent).toBe('Sprache wählen');
  });
});
