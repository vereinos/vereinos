import { describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import {
  cacheColor,
  CLUB_STORAGE_KEY,
  getClub,
  getWizard,
  loadCachedColor,
  saveClub,
  saveWizard,
  wizardPending,
} from './club';

function stubFetch(handler: (url: string, init?: RequestInit) => Response) {
  const mock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => handler(String(input), init));
  vi.stubGlobal('fetch', mock);
  return mock;
}

describe('club API', () => {
  it('reads name and colour and checks the answer', async () => {
    const mock = stubFetch(() => jsonResponse({ name: 'TSV', color: '#1e6b52' }));
    expect(await getClub()).toEqual({ name: 'TSV', color: '#1e6b52' });
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/club');
    stubFetch(() => jsonResponse({ name: '', color: null }));
    expect(await getClub()).toEqual({ name: '', color: null });

    for (const bad of [{ name: 1, color: null }, { name: 'x', color: 'red' }, { name: 'x', color: '#ABCDEF' }, { name: 'x' }, {}]) {
      stubFetch(() => jsonResponse(bad));
      await expect(getClub(), JSON.stringify(bad)).rejects.toMatchObject({ code: 'invalid_response' });
    }
  });

  it('saves with PUT and passes field errors on', async () => {
    const mock = stubFetch((_, init) => jsonResponse(JSON.parse(String(init?.body))));
    expect(await saveClub({ name: 'TSV', color: null })).toEqual({ name: 'TSV', color: null });
    expect(mock.mock.calls[0]![1]).toMatchObject({ method: 'PUT', body: '{"name":"TSV","color":null}' });

    stubFetch(() => jsonResponse({ error: 'invalid', fields: { name: 'too_long' } }, 400));
    await expect(saveClub({ name: 'x', color: null })).rejects.toMatchObject({ status: 400, fields: { name: 'too_long' } });
  });

  it('reads and writes the wizard state', async () => {
    const mock = stubFetch((_, init) =>
      init?.method === 'PUT' ? jsonResponse(JSON.parse(String(init.body))) : jsonResponse({ state: 'later', step: 1 }),
    );
    expect(await getWizard()).toEqual({ state: 'later', step: 1 });
    expect(await saveWizard({ state: 'done', step: 2 })).toEqual({ state: 'done', step: 2 });
    expect(mock.mock.calls.map(([u, i]) => `${i?.method} ${String(u)} ${String(i?.body ?? '')}`)).toEqual([
      'GET /api/v1/club/wizard ',
      'PUT /api/v1/club/wizard {"state":"done","step":2}',
    ]);

    for (const bad of [{ state: 'closed', step: 0 }, { state: 'open', step: 4 }, { state: 'open', step: 1.5 }, { state: 'open' }]) {
      stubFetch(() => jsonResponse(bad));
      await expect(getWizard(), JSON.stringify(bad)).rejects.toMatchObject({ code: 'invalid_response' });
    }
    stubFetch(() => jsonResponse({ error: 'forbidden' }, 403));
    await expect(getWizard()).rejects.toMatchObject({ status: 403 });
  });

  it.each([
    ['open', true],
    ['later', true],
    ['dismissed', false],
    ['done', false],
  ] as const)('wizardPending(%s) = %s', (state, want) => {
    expect(wizardPending({ state, step: 0 })).toBe(want);
  });
});

describe('cached colour', () => {
  it('keeps only a valid colour', () => {
    expect(loadCachedColor()).toBeNull();
    cacheColor('#aa3355');
    expect(window.localStorage.getItem(CLUB_STORAGE_KEY)).toBe('{"color":"#aa3355"}');
    expect(loadCachedColor()).toBe('#aa3355');
    cacheColor(null);
    expect(loadCachedColor()).toBeNull();
    for (const raw of ['{"color":"red"}', '{"color":"#aa3355;x"}', 'kaputt', '[]', 'null']) {
      window.localStorage.setItem(CLUB_STORAGE_KEY, raw);
      expect(loadCachedColor(), raw).toBeNull();
    }
  });

  it('survives a blocked storage', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    expect(() => cacheColor('#aa3355')).not.toThrow();
    expect(loadCachedColor()).toBeNull();
  });
});
