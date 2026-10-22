import { describe, expect, it, vi } from 'vitest';
import { click, flush, healthResponse, renderApp } from '@/test/render';

describe('home page', () => {
  it('shows a loading state, then the core version', async () => {
    let respond: (r: Response) => void = () => {};
    const fetchMock = vi.fn(() => new Promise<Response>((resolve) => (respond = resolve)));
    vi.stubGlobal('fetch', fetchMock);

    const app = await renderApp();
    expect(app.text()).toContain('Zustand wird geladen');
    expect(fetchMock).toHaveBeenCalledWith('/vos/health', expect.anything());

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
    const fetchMock = vi
      .fn<() => Promise<Response>>()
      .mockImplementationOnce(first)
      .mockResolvedValue(healthResponse({ status: 'ok', version: 'v2' }));
    vi.stubGlobal('fetch', fetchMock);

    const app = await renderApp();
    await flush();
    expect(app.text()).toContain('Kern nicht erreichbar – bitte später erneut versuchen.');

    const retry = [...app.container.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Erneut versuchen'),
    );
    await click(retry ?? null);
    await flush();
    expect(app.text()).toContain('Version v2');
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});
