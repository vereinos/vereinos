import { afterEach, describe, expect, it, vi } from 'vitest';
import { goTo } from './lib/navigate';
import { FakeServer } from './test/fake-server';
import { renderApp, until } from './test/helpers';

/** The page as the browser has it; the app itself runs in a MemoryRouter. */
function at(path: string) {
  window.history.replaceState(null, '', path);
}

afterEach(() => at('/'));

describe('sign-in after a 401', () => {
  it.each([
    ['/donor?id=x', '/login?next=%2Fdonor%3Fid%3Dx'],
    ['/mine', '/login?next=%2Fmine'],
    ['/', '/login'],
  ])('at %s goes to %s', async (path, want) => {
    const server = new FakeServer();
    server.failNext('GET', /^\/api\/me$/, 401);
    at(path);
    await renderApp({ path });
    await until(() => vi.mocked(goTo).mock.calls.length > 0);
    expect(vi.mocked(goTo).mock.calls).toEqual([[want]]);
  });

  it('the link to sign in by hand comes back to the page, too', async () => {
    const server = new FakeServer();
    window.sessionStorage.setItem('spenden.sign-in', String(Date.now()));
    server.failNext('GET', /^\/api\/me$/, 401);
    at('/run?year=2025');
    const app = await renderApp({ path: '/run?year=2025' });
    await until(() => app.container.querySelector('a[href^="/login"]') !== null);
    expect(app.container.querySelector('a[href^="/login"]')?.getAttribute('href')).toBe('/login?next=%2Frun%3Fyear%3D2025');
    expect(goTo).not.toHaveBeenCalled();
  });
});
