import { beforeEach, describe, expect, it, vi } from 'vitest';
import { goTo } from '@/lib/navigate';
import { KEYS } from '@/lib/renew';
import { button, click, FakeEventSource, flush, json, message, renderApp, stubApi, type, webStorage } from './test/helpers';
import { setVisibility } from './test/setup';

vi.mock('@/lib/navigate', () => ({ goTo: vi.fn() }));

beforeEach(() => {
  vi.mocked(goTo).mockClear();
});

const field = (c: HTMLElement) => c.querySelector('textarea') as HTMLTextAreaElement;

/** A session that ends: every call after `expire()` answers 401. */
function expiring() {
  let expired = false;
  const deny = () => json({ error: 'not_signed_in' }, 401);
  const mock = stubApi({
    'GET /api/v1/me': () => (expired ? deny() : json({ subject: 'sub-me', name: 'Erika', core_url: '' })),
    'POST /api/v1/conversations/1/messages': () => deny(),
    'GET /api/v1/conversations/1/messages': () =>
      expired ? deny() : json({ messages: [message({ id: 1, body: 'Geheimer Text von Max' })] }),
  });
  return { mock, expire: () => (expired = true) };
}

describe('silent renewal', () => {
  it('401 with a visible tab goes to /login?silent=1 and keeps route and draft', async () => {
    const s = expiring();
    const { container } = await renderApp({ path: '/c/1' });
    s.expire();
    await type(field(container), 'Mein Entwurf');
    await click(container.querySelector('button[type="submit"]'));
    expect(goTo).toHaveBeenCalledWith('/login?silent=1');
    expect(window.sessionStorage.getItem(KEYS.route)).toBe('/c/1');
    expect(JSON.parse(window.sessionStorage.getItem(KEYS.draft) ?? '{}')).toEqual({
      subject: 'sub-me',
      conversation: 1,
      text: 'Mein Entwurf',
    });
    expect(FakeEventSource.latest().closed).toBe(true);
  });

  it('with a hidden tab only after visibilitychange', async () => {
    const s = expiring();
    await renderApp({ path: '/' });
    setVisibility('hidden');
    s.expire();
    await FakeEventSource.latest().fail();
    expect(goTo).not.toHaveBeenCalled();
    setVisibility('visible');
    await flush();
    expect(goTo).toHaveBeenCalledTimes(1);
    expect(goTo).toHaveBeenCalledWith('/login?silent=1');
  });

  it('after the return route and draft come back, and sessionStorage holds neither', async () => {
    window.sessionStorage.setItem(KEYS.attempt, String(Date.now()));
    window.sessionStorage.setItem(KEYS.route, '/c/1');
    window.sessionStorage.setItem(KEYS.draft, JSON.stringify({ subject: 'sub-me', conversation: 1, text: 'Mein Entwurf' }));
    stubApi();
    const r = await renderApp({ path: '/' });
    expect(r.path()).toBe('/c/1');
    expect(field(r.container).value).toBe('Mein Entwurf');
    expect(window.sessionStorage.getItem(KEYS.route)).toBeNull();
    expect(window.sessionStorage.getItem(KEYS.draft)).toBeNull();
    // Only the time of the attempt stays (loop guard), no text.
    expect(webStorage()).toEqual([`${KEYS.attempt}=${window.sessionStorage.getItem(KEYS.attempt)}`]);
  });

  it('a draft of another account is dropped, not shown', async () => {
    window.sessionStorage.setItem(KEYS.route, '/c/1');
    window.sessionStorage.setItem(KEYS.draft, JSON.stringify({ subject: 'sub-other', conversation: 1, text: 'Fremder Entwurf' }));
    stubApi();
    const r = await renderApp({ path: '/' });
    expect(r.path()).toBe('/c/1');
    expect(field(r.container).value).toBe('');
    expect(window.sessionStorage.getItem(KEYS.draft)).toBeNull();
    expect(r.store.draft(1)).toBe('');
  });

  it('a draft is not shown when /me answers 401', async () => {
    window.sessionStorage.setItem(KEYS.attempt, String(Date.now() - 60_000));
    window.sessionStorage.setItem(KEYS.draft, JSON.stringify({ subject: 'sub-me', conversation: 1, text: 'Mein Entwurf' }));
    stubApi({ 'GET /api/v1/me': () => json({ error: 'not_signed_in' }, 401) });
    const r = await renderApp({ path: '/c/1' });
    expect(r.container.querySelector('textarea')).toBeNull();
    expect(r.store.draft(1)).toBe('');
    expect(window.sessionStorage.getItem(KEYS.draft)).toBeNull();
  });

  it('a draft in the old form without subject is dropped', async () => {
    window.sessionStorage.setItem(KEYS.route, '/c/1');
    window.sessionStorage.setItem(KEYS.draft, JSON.stringify({ conversation: 1, text: 'Alter Entwurf' }));
    stubApi();
    const r = await renderApp({ path: '/' });
    expect(r.path()).toBe('/c/1');
    expect(field(r.container).value).toBe('');
    expect(window.sessionStorage.getItem(KEYS.draft)).toBeNull();
  });

  it('an old attempt is forgotten, so sessionStorage is empty', async () => {
    window.sessionStorage.setItem(KEYS.attempt, String(Date.now() - 3 * 60_000));
    stubApi();
    await renderApp();
    expect(webStorage()).toEqual([]);
  });

  it('a route from outside the app is not taken', async () => {
    window.sessionStorage.setItem(KEYS.route, '//evil.example/x');
    stubApi();
    const r = await renderApp({ path: '/' });
    expect(r.path()).toBe('/');
  });

  it('a second 401 within 2 minutes shows "Sitzung abgelaufen"', async () => {
    window.sessionStorage.setItem(KEYS.attempt, String(Date.now() - 60_000));
    stubApi({ 'GET /api/v1/me': () => json({ error: 'not_signed_in' }, 401) });
    const r = await renderApp({ path: '/c/1' });
    expect(goTo).not.toHaveBeenCalled();
    expect(r.container.querySelector('h1')?.textContent).toBe('Sitzung abgelaufen');
    const link = r.container.querySelector('main a');
    expect(link?.getAttribute('href')).toBe('/login');
    expect(link?.textContent).toBe('Anmelden');
  });

  it('after signing out there is no renewal', async () => {
    window.localStorage.setItem(KEYS.signedOut, '1');
    stubApi({ 'GET /api/v1/me': () => json({ error: 'not_signed_in' }, 401) });
    const r = await renderApp();
    expect(goTo).not.toHaveBeenCalled();
    expect(r.text()).toContain('Abgemeldet aus dem Chat. Im Verein bist du weiter angemeldet.');
    expect(r.container.querySelector('main a')?.textContent).toBe('Wieder anmelden');
  });

  it('web storage never holds a message or a name', async () => {
    const s = expiring();
    const { container } = await renderApp({ path: '/c/1' });
    await type(field(container), 'Entwurf');
    expect(container.textContent).toContain('Geheimer Text von Max');
    const stored = webStorage().join('\n');
    expect(stored).not.toMatch(/Geheimer|Entwurf|Erika|Max|Zoë|Anna/);
    s.expire();
  });
});

describe('sign out', () => {
  it('closes the stream, signs out and blocks renewal in every tab', async () => {
    const mock = stubApi();
    const r = await renderApp();
    const es = FakeEventSource.latest();
    await click(button(r.container, 'Weitere Optionen'));
    const item = r.container.querySelector('[role="menuitem"]');
    expect(item?.textContent).toBe('Abmelden');
    await click(item);
    expect(es.closed).toBe(true);
    expect(mock.mock.calls.some(([u, i]) => u === '/logout' && i?.method === 'POST')).toBe(true);
    expect(window.localStorage.getItem(KEYS.signedOut)).toBe('1');
    expect(r.text()).toContain('Abgemeldet aus dem Chat. Im Verein bist du weiter angemeldet.');
    expect(r.container.querySelector('main a')?.getAttribute('href')).toBe('/login');
  });

  it.each([
    ['500', () => json({ error: 'internal' }, 500)],
    ['a network error', () => Promise.reject(new TypeError('Failed to fetch'))],
  ])('after %s the page says the session may stay valid, and "Erneut versuchen" repeats only the logout', async (_, fail) => {
    let answer: () => Response | Promise<Response> = fail;
    const mock = stubApi({ 'POST /logout': () => answer() });
    const r = await renderApp();
    await click(button(r.container, 'Weitere Optionen'));
    await click(r.container.querySelector('[role="menuitem"]'));
    expect(r.text()).toContain('Abgemeldet aus dem Chat');
    const alert = r.container.querySelector('[role="alert"]');
    expect(alert?.textContent).toBe(
      'Die Abmeldung hat nicht geklappt. Auf diesem Gerät kann die Sitzung noch bis zu einer Stunde gültig bleiben.',
    );
    const before = mock.mock.calls.length;
    answer = () => json(null, 204);
    await click(button(r.container, 'Erneut versuchen'));
    const after = mock.mock.calls.slice(before).map(([u, i]) => `${i?.method ?? 'GET'} ${String(u)}`);
    expect(after).toEqual(['POST /logout']);
    expect(r.container.querySelector('[role="alert"]')).toBeNull();
    expect(r.text()).toContain('Abgemeldet aus dem Chat');
  });

  it('a failed retry keeps the notice', async () => {
    stubApi({ 'POST /logout': () => json({ error: 'internal' }, 500) });
    const r = await renderApp();
    await click(button(r.container, 'Weitere Optionen'));
    await click(r.container.querySelector('[role="menuitem"]'));
    await click(button(r.container, 'Erneut versuchen'));
    expect(r.container.querySelector('[role="alert"]')).not.toBeNull();
  });

  it('"Erneut versuchen" shows that it is busy while the logout runs', async () => {
    let release: (r: Response) => void = () => {};
    let calls = 0;
    stubApi({
      'POST /logout': () => {
        calls++;
        if (calls === 1) return json({ error: 'internal' }, 500);
        return new Promise<Response>((resolve) => (release = resolve));
      },
    });
    const r = await renderApp();
    await click(button(r.container, 'Weitere Optionen'));
    await click(r.container.querySelector('[role="menuitem"]'));
    const retry = button(r.container, 'Erneut versuchen');
    expect(retry.getAttribute('aria-busy')).toBe('false');
    retry.focus();
    await click(retry);
    expect(retry.textContent).toBe('Wird erneut versucht …');
    expect(retry.getAttribute('aria-busy')).toBe('true');
    expect(retry.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(retry);
    await click(retry);
    expect(calls).toBe(2);
    release(json(null, 204));
    await flush();
    expect(r.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('a successful logout shows no notice', async () => {
    stubApi();
    const r = await renderApp();
    await click(button(r.container, 'Weitere Optionen'));
    await click(r.container.querySelector('[role="menuitem"]'));
    expect(r.text()).toContain('Abgemeldet aus dem Chat');
    expect(r.container.querySelector('[role="alert"]')).toBeNull();
    expect(r.text()).not.toContain('Erneut versuchen');
  });

  it('another tab follows at once', async () => {
    stubApi();
    const r = await renderApp();
    window.localStorage.setItem(KEYS.signedOut, '1');
    window.dispatchEvent(new StorageEvent('storage', { key: KEYS.signedOut, newValue: '1' }));
    await flush();
    expect(FakeEventSource.latest().closed).toBe(true);
    expect(r.text()).toContain('Abgemeldet aus dem Chat');
  });

  it('a successful /me ends the signed-out state', async () => {
    window.localStorage.setItem(KEYS.signedOut, '1');
    stubApi();
    await renderApp();
    expect(window.localStorage.getItem(KEYS.signedOut)).toBeNull();
  });
});
