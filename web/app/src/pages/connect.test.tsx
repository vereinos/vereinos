import { beforeEach, describe, expect, it, vi } from 'vitest';
import { goTo } from '@/lib/reload';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, SIGNED_IN, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

const PATH = '/verbinden?anfrage=abc';
const REQUEST = {
  client: { id: 'https://claude.ai/oauth/mcp.json', name: 'Claude', host: 'claude.ai' },
  redirect_uri: 'https://claude.ai/api/mcp/auth_callback',
  tools: ['club_info', 'member_statistics', 'whoami', 'unknown_tool'],
  allowed: true,
};
const BACK = 'https://claude.ai/api/mcp/auth_callback?code=c&iss=x&state=s';

function button(root: ParentNode, text: string) {
  const b = [...root.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function openDialog(): HTMLDialogElement {
  const d = [...document.querySelectorAll('dialog')].filter((e) => e.open).pop();
  if (!d) throw new Error('no open dialog');
  return d;
}

describe('consent page', () => {
  beforeEach(() => vi.mocked(goTo).mockClear());

  it('marks the tools of the core that give personal data', async () => {
    const withEvents = { ...REQUEST, tools: ['club_info', 'my_events', 'my_unread'], personal_tools: ['my_events'] };
    stubApi({ rights: rightsOnly('core.mcp.use'), routes: { 'GET /api/v1/mcp/requests/abc': () => jsonResponse(withEvents) } });
    const { container } = await renderApp({ path: PATH });
    await flush();
    const tools = [...container.querySelectorAll('#connect-tools ~ ul li')].map((li) => ({
      text: li.firstChild?.textContent,
      personal: li.querySelector('[data-personal]')?.textContent ?? null,
    }));
    expect(tools).toEqual([
      { text: 'Name des Vereins und Version von VereinOS', personal: null },
      { text: 'Deine Termine aus dem Kalender (Titel, Ort, Zeit), höchstens 31 Tage auf einmal', personal: 'Gibt personenbezogene Daten an die Anwendung weiter.' },
      { text: 'Anzahl deiner ungelesenen Benachrichtigungen und ungeöffneten Dokumente – nur Zahlen', personal: null },
    ]);
  });

  it('shows client, host, tools and the notice, and allows', async () => {
    const fetchMock = stubApi({
      rights: rightsOnly('core.mcp.use'),
      routes: {
        'GET /api/v1/mcp/requests/abc': () => jsonResponse(REQUEST),
        'POST /api/v1/mcp/requests/abc/approve': () => jsonResponse({ redirect: BACK }),
      },
    });
    const { container, text } = await renderApp({ path: PATH });
    await flush();
    expect(container.querySelector('h1')?.textContent).toBe('KI-Anwendung verbinden');
    expect(document.title).toBe('KI-Anwendung verbinden – VereinOS');
    expect(text()).toContain('„Claude“ möchte sich mit deinem Zugang verbinden.');
    expect(container.querySelector('[data-client-host]')?.textContent).toBe('claude.ai');
    const tools = [...container.querySelectorAll('li')].map((li) => li.textContent);
    // In a fixed order, unknown names left out.
    expect(tools).toEqual([
      'Name des Vereins und Version von VereinOS',
      'Dein Anzeigename und deine Rechte',
      'Anzahl der Mitglieder (aktiv, ausgetreten) – nur Zahlen, keine Namen',
    ]);
    expect(container.querySelector('[role="note"]')?.textContent).toContain('außerhalb der EU');
    expect(text()).toContain('Danach geht es zurück zu https://claude.ai/api/mcp/auth_callback');
    // No wizard: neither "Später" nor "Jetzt nicht".
    expect(text()).not.toContain('Später');

    await click(button(container, 'Erlauben'));
    await flush();
    expect(calls(fetchMock)).toContain('POST /api/v1/mcp/requests/abc/approve');
    expect(goTo).toHaveBeenCalledWith(BACK);
    expect(text()).toContain('Du wirst zur Anwendung zurückgeschickt …');
  });

  it('asks for a confirmation when the session is not fresh', async () => {
    let fresh = false;
    stubApi({
      status: { ...SIGNED_IN, account: { ...SIGNED_IN.account, factors: { passkeys: 1, totp: false } } },
      rights: rightsOnly('core.mcp.use'),
      routes: {
        'GET /api/v1/mcp/requests/abc': () => jsonResponse(REQUEST),
        'POST /api/v1/mcp/requests/abc/approve': () =>
          fresh ? jsonResponse({ redirect: BACK }) : jsonResponse({ error: 'reauth_required' }, 403),
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          fresh = true;
          return jsonResponse({});
        },
      },
    });
    stubWebAuthn();
    const { container } = await renderApp({ path: PATH });
    await flush();
    await click(button(container, 'Erlauben'));
    await flush();
    const reauth = openDialog();
    expect(reauth.querySelector('[data-reauth-detail]')?.textContent).toBe('Du verbindest die KI-Anwendung claude.ai mit deinem Zugang.');
    await click(button(reauth, 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(goTo).toHaveBeenCalledWith(BACK);
  });

  it('refuses and goes back to the application', async () => {
    const denied = 'https://claude.ai/api/mcp/auth_callback?error=access_denied&iss=x';
    const fetchMock = stubApi({
      rights: rightsOnly('core.mcp.use'),
      routes: {
        'GET /api/v1/mcp/requests/abc': () => jsonResponse(REQUEST),
        'POST /api/v1/mcp/requests/abc/deny': () => jsonResponse({ redirect: denied }),
      },
    });
    const { container } = await renderApp({ path: PATH });
    await flush();
    await click(button(container, 'Ablehnen'));
    await flush();
    expect(calls(fetchMock)).toContain('POST /api/v1/mcp/requests/abc/deny');
    expect(calls(fetchMock)).not.toContain('POST /api/v1/mcp/requests/abc/approve');
    expect(goTo).toHaveBeenCalledWith(denied);
  });

  it('explains instead of offering buttons without the right', async () => {
    stubApi({ routes: { 'GET /api/v1/mcp/requests/abc': () => jsonResponse({ ...REQUEST, allowed: false, name: '' }) } });
    const { container, text } = await renderApp({ path: PATH });
    await flush();
    expect(container.querySelector('[data-not-allowed]')?.textContent).toContain('Dein Zugang darf keine KI-Anwendungen verbinden');
    expect([...container.querySelectorAll('button')].map((b) => b.textContent)).not.toContain('Erlauben');
    expect(text()).toContain('KI-Anwendungen verbinden');
  });

  const WITH_MODULES = {
    ...REQUEST,
    module_tools: [
      { name: 'imkerei__count_hives', module: 'imkerei', module_name: { de: 'Imkerei', en: 'Beekeeping' }, title: { de: 'Völker zählen', en: 'Count hives' }, personal: false },
      { name: 'imkerei__list_hives', module: 'imkerei', module_name: { de: 'Imkerei', en: 'Beekeeping' }, title: { de: 'Völker auflisten', en: 'List hives' }, personal: true },
      { name: 'chat__count_rooms', module: 'chat', module_name: { de: 'Chat' }, title: { de: 'Räume zählen' }, personal: false },
      { name: 'broken', module: 'x', title: 'no texts', personal: false },
    ],
  };

  function groups(container: HTMLElement) {
    return [...container.querySelectorAll<HTMLElement>('[data-module-tools]')].map((g) => ({
      module: g.dataset.moduleTools,
      heading: g.querySelector('h3')?.textContent,
      tools: [...g.querySelectorAll('li')].map((li) => ({
        text: li.firstChild?.textContent,
        personal: li.querySelector('[data-personal]')?.textContent ?? null,
      })),
    }));
  }

  it('shows the tools of modules by module with the personal data hint', async () => {
    stubApi({ rights: rightsOnly('core.mcp.use'), routes: { 'GET /api/v1/mcp/requests/abc': () => jsonResponse(WITH_MODULES) } });
    const { container, text } = await renderApp({ path: PATH });
    await flush();
    expect(groups(container)).toEqual([
      {
        module: 'imkerei',
        heading: 'Aus dem Modul „Imkerei“',
        tools: [
          { text: 'Völker zählen', personal: null },
          { text: 'Völker auflisten', personal: 'Gibt personenbezogene Daten an die Anwendung weiter.' },
        ],
      },
      { module: 'chat', heading: 'Aus dem Modul „Chat“', tools: [{ text: 'Räume zählen', personal: null }] },
    ]);
    // The tools of the core stay first and apart.
    const firstList = container.querySelector('#connect-tools ~ ul');
    expect(firstList?.querySelectorAll('li')).toHaveLength(3);
    expect(text()).toContain('Bekommst du später weitere Rechte oder aktiviert oder aktualisiert die Administration Module');
  });

  it('shows the tools of modules in English, else in German', async () => {
    stubApi({ rights: rightsOnly('core.mcp.use'), routes: { 'GET /api/v1/mcp/requests/abc': () => jsonResponse(WITH_MODULES) } });
    const { container, text } = await renderApp({ path: PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    expect(groups(container)).toEqual([
      {
        module: 'imkerei',
        heading: 'From the module “Beekeeping”',
        tools: [
          { text: 'Count hives', personal: null },
          { text: 'List hives', personal: 'Passes personal data to the application.' },
        ],
      },
      { module: 'chat', heading: 'From the module “Chat”', tools: [{ text: 'Räume zählen', personal: null }] },
    ]);
    expect(text()).toContain('the application may read that too');
  });

  it('names a module without a name in plain words, not by its ID', async () => {
    const unnamed = { ...REQUEST, module_tools: [{ name: 'imk2__count_hives', module: 'imk2', title: { de: 'Völker zählen' }, personal: false }] };
    stubApi({ rights: rightsOnly('core.mcp.use'), routes: { 'GET /api/v1/mcp/requests/abc': () => jsonResponse(unnamed) } });
    const { container } = await renderApp({ path: PATH });
    await flush();
    expect(groups(container)).toEqual([{ module: 'imk2', heading: 'Aus einem weiteren Modul', tools: [{ text: 'Völker zählen', personal: null }] }]);
  });

  it('shows no module section without module tools', async () => {
    stubApi({ rights: rightsOnly('core.mcp.use'), routes: { 'GET /api/v1/mcp/requests/abc': () => jsonResponse(REQUEST) } });
    const { container } = await renderApp({ path: PATH });
    await flush();
    expect(container.querySelector('[data-module-tools]')).toBeNull();
  });

  it('names no client when the document has no name', async () => {
    stubApi({ routes: { 'GET /api/v1/mcp/requests/abc': () => jsonResponse({ ...REQUEST, client: { ...REQUEST.client, name: '' } }) } });
    const { text } = await renderApp({ path: PATH });
    await flush();
    expect(text()).toContain('Eine KI-Anwendung möchte sich mit deinem Zugang verbinden.');
  });

  it.each([
    ['an unknown request', PATH],
    ['no request', '/verbinden'],
  ])('says so for %s', async (_, path) => {
    stubApi();
    const { container, text } = await renderApp({ path });
    await flush();
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('Diese Anfrage gibt es nicht mehr.');
    expect(text()).not.toContain('Erlauben');
  });

  it('offers to try again when loading fails', async () => {
    let fail = true;
    stubApi({
      routes: {
        'GET /api/v1/mcp/requests/abc': () => (fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse(REQUEST)),
      },
    });
    const { container, text } = await renderApp({ path: PATH });
    await flush();
    expect(text()).toContain('Die Anfrage ließ sich nicht laden.');
    fail = false;
    await click(button(container, 'Erneut versuchen'));
    await flush();
    expect(container.querySelector('[data-client-host]')?.textContent).toBe('claude.ai');
  });
});
