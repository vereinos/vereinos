import { act } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { goTo } from '@/lib/navigate';
import { PRESENCE_INTERVAL } from '@/lib/chat';
import { advance, calls, json, renderApp, stubApi } from './test/helpers';
import { setVisibility } from './test/setup';

vi.mock('@/lib/navigate', () => ({ goTo: vi.fn() }));

beforeEach(() => {
  vi.mocked(goTo).mockClear();
});

const PRESENCE = 'POST /api/v1/presence';

function presence(mock: ReturnType<typeof stubApi>): number {
  return calls(mock, true).filter((c) => c === PRESENCE).length;
}

describe('signs of life', () => {
  it('a visible tab sends POST /presence at once and every 25 s, a hidden one nothing', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] });
    const mock = stubApi();
    await renderApp();
    expect(PRESENCE_INTERVAL).toBe(25_000);
    expect(presence(mock)).toBe(1);
    const sent = mock.mock.calls.find(([url]) => String(url) === '/api/v1/presence')?.[1];
    expect(sent?.body).toBe('{}');
    expect(new Headers(sent?.headers).get('Content-Type')).toBe('application/json');

    await advance(PRESENCE_INTERVAL - 1);
    expect(presence(mock)).toBe(1);
    await advance(1);
    expect(presence(mock)).toBe(2);
    await advance(PRESENCE_INTERVAL);
    expect(presence(mock)).toBe(3);

    setVisibility('hidden');
    await advance(5 * PRESENCE_INTERVAL);
    expect(presence(mock)).toBe(3);

    // Visible again: one at once, then every 25 s.
    setVisibility('visible');
    await advance(0);
    expect(presence(mock)).toBe(4);
    await advance(PRESENCE_INTERVAL);
    expect(presence(mock)).toBe(5);
  });

  it('a tab that starts hidden sends nothing until it is visible', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] });
    setVisibility('hidden');
    const mock = stubApi();
    await renderApp();
    await advance(2 * PRESENCE_INTERVAL);
    expect(presence(mock)).toBe(0);
    setVisibility('visible');
    await advance(0);
    expect(presence(mock)).toBe(1);
  });

  it('a failure shows nothing and the next one goes out as usual', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] });
    let status = 503;
    const mock = stubApi({ [PRESENCE]: () => json({ error: 'unavailable' }, status) });
    const r = await renderApp();
    const before = r.text();
    expect(presence(mock)).toBe(1);
    expect(r.container.querySelector('[role="alert"]')).toBeNull();
    status = 204;
    await advance(PRESENCE_INTERVAL);
    expect(presence(mock)).toBe(2);
    expect(r.text()).toBe(before);
    expect(goTo).not.toHaveBeenCalled();
  });

  it('401 goes to the silent renewal and stops the signs of life', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] });
    const mock = stubApi({ [PRESENCE]: () => json({ error: 'not_signed_in' }, 401) });
    await renderApp();
    expect(goTo).toHaveBeenCalledWith('/login?silent=1');
    await advance(2 * PRESENCE_INTERVAL);
    expect(presence(mock)).toBe(1);
  });

  it('signing out stops the signs of life', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] });
    const mock = stubApi();
    const r = await renderApp();
    await act(() => r.store.logout());
    await advance(2 * PRESENCE_INTERVAL);
    expect(presence(mock)).toBe(1);
  });
});
