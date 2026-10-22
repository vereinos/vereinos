import { describe, expect, it, vi } from 'vitest';
import { calls, click, flush, healthResponse, renderApp, stubApi } from '@/test/render';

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
