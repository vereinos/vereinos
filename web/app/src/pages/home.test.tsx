import { describe, expect, it, vi } from 'vitest';
import { MEMBERS_PATH } from '@/lib/members';
import { noticeTarget } from './home';
import { calls, click, flush, healthResponse, jsonResponse, renderApp, rightsOnly, stubApi } from '@/test/render';

describe('home page', () => {
  it('shows a loading state, then the core version', async () => {
    let respond: (r: Response) => void = () => {};
    const fetchMock = stubApi({
      routes: { 'GET /vos/health': () => new Promise<Response>((resolve) => (respond = resolve)) },
    });

    const app = await renderApp();
    await flush();
    expect(app.text()).toContain('Zustand wird geladen');
    expect(calls(fetchMock)).toContain('GET /vos/health');

    respond(healthResponse({ status: 'ok', version: '2026.10.1' }));
    await flush();
    expect(app.text()).toContain('Der Kern läuft (Version 2026.10.1).');
  });

  it.each([
    ['network error', () => Promise.reject(new TypeError('offline'))],
    ['server error', () => Promise.resolve(healthResponse({ status: 'ok', version: 'x' }, 500))],
    ['unexpected body', () => Promise.resolve(healthResponse({ status: 'down' }))],
    ['no json', () => Promise.resolve(new Response('<html>', { status: 200 }))],
  ])('shows an error on %s and can retry', async (_, first) => {
    const health = vi
      .fn<() => Promise<Response>>()
      .mockImplementationOnce(first)
      .mockResolvedValue(healthResponse({ status: 'ok', version: 'v2' }));
    stubApi({ routes: { 'GET /vos/health': health } });

    const app = await renderApp();
    await flush();
    expect(app.text()).toContain('Kern nicht erreichbar – bitte später erneut versuchen.');

    const retry = [...app.container.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Erneut versuchen'),
    );
    await click(retry ?? null);
    await flush();
    expect(app.text()).toContain('Version v2');
    expect(health).toHaveBeenCalledTimes(2);
  });
});

describe('home page notices', () => {
  const notice = (reason: string) => () =>
    jsonResponse({ notices: [{ id: 'last_admin_left', account_id: 'acc-1', reason }] });

  it.each([
    ['de', 'member_left', 'gehört zu einem Mitglied, das ausgetreten ist oder austreten wird', 'Zu den Personen'],
    ['de', 'member_erased', 'gib einer anderen Person die Funktion Administration. Danach wird dieser Zugang gesperrt und gelöscht', 'Zu den Personen'],
    ['en', 'member_left', 'belongs to a member who has left or is leaving', 'Go to people'],
    ['en', 'member_erased', 'give another person the administration role. This account will then be locked and deleted', 'Go to people'],
  ] as const)('shows the %s text for %s with a link to the list of people', async (language, reason, text, link) => {
    stubApi({ routes: { 'GET /api/v1/accounts/notices': notice(reason) } });
    const app = await renderApp({ settings: { scheme: 'system', language } });
    await flush();
    const alert = app.container.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain(text);
    expect(alert?.textContent).toContain(language === 'de' ? 'gib einer anderen Person die Funktion Administration' : 'give another person the administration role');
    const a = alert?.querySelector('a');
    expect(a?.textContent).toBe(link);
    expect(a?.getAttribute('href')).toBe(reason === 'member_left' ? `${MEMBERS_PATH}?funktion=admin&status=all` : MEMBERS_PATH);
    // Button-sized target (48 px) and focus ring from @vereinos/ui, not a bare text link.
    expect(a?.className).toContain('min-h-12');
    expect(a?.className).toContain('focus-visible:outline-offset-2');
    // Above the core status.
    const status = app.container.querySelector('section[aria-labelledby="core-status-title"]');
    expect(alert && status && alert.compareDocumentPosition(status) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it.each([
    ['no notice', () => jsonResponse({ notices: [] })],
    ['403', () => jsonResponse({ error: 'forbidden' }, 403)],
    ['401', () => jsonResponse({ error: 'unauthenticated' }, 401)],
    ['network error', () => Promise.reject(new TypeError('offline'))],
  ])('shows nothing on %s', async (_, answer) => {
    const fetchMock = stubApi({ routes: { 'GET /api/v1/accounts/notices': answer } });
    const app = await renderApp();
    await flush();
    expect(calls(fetchMock)).toContain('GET /api/v1/accounts/notices');
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
    expect(app.text()).not.toContain('Zu den Personen');
    expect(app.text()).toContain('Der Kern läuft');
  });

  it.each([
    [['member_left'], `${MEMBERS_PATH}?funktion=admin&status=all`],
    [['member_erased', 'member_left'], `${MEMBERS_PATH}?funktion=admin&status=all`],
    [['member_erased'], MEMBERS_PATH],
  ] as const)('leads for %j to %s', (reasons, target) => {
    expect(noticeTarget(reasons.map((reason) => ({ id: 'last_admin_left', accountId: 'a', reason })))).toBe(target);
  });

  it('does not ask without the right to read accounts', async () => {
    const fetchMock = stubApi({ rights: rightsOnly('core.members.read'), routes: { 'GET /api/v1/accounts/notices': notice('member_left') } });
    const app = await renderApp();
    await flush();
    expect(calls(fetchMock)).not.toContain('GET /api/v1/accounts/notices');
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });
});
