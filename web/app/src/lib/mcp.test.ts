import { afterEach, describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { ApiError } from './auth';
import { approveRequest, getRequest, listConnections } from './mcp';

function stubFetch(answer: () => Response) {
  const mock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => answer());
  vi.stubGlobal('fetch', mock);
  return mock;
}

afterEach(() => vi.unstubAllGlobals());

const REQUEST = {
  client: { id: 'https://claude.ai/c.json', name: 'Claude', host: 'claude.ai' },
  redirect_uri: 'https://claude.ai/cb',
  tools: ['whoami', 'club_info'],
  allowed: true,
};

describe('getRequest', () => {
  it('reads the request, tools in the fixed order', async () => {
    const mock = stubFetch(() => jsonResponse(REQUEST));
    const r = await getRequest('a/b');
    expect(r).toEqual({ client: REQUEST.client, redirectUri: 'https://claude.ai/cb', tools: ['club_info', 'whoami'], allowed: true });
    expect(mock.mock.calls[0]?.[0]).toBe('/api/v1/mcp/requests/a%2Fb');
  });

  it.each([{}, { ...REQUEST, client: null }, { ...REQUEST, allowed: 'yes' }, { ...REQUEST, tools: [1] }, { ...REQUEST, redirect_uri: 2 }])(
    'refuses %j',
    async (body) => {
      stubFetch(() => jsonResponse(body));
      await expect(getRequest('x')).rejects.toBeInstanceOf(ApiError);
    },
  );
});

describe('approveRequest', () => {
  it.each(['javascript:alert(1)', 'data:text/html,x'])('never goes to %s', async (redirect) => {
    stubFetch(() => jsonResponse({ redirect }));
    await expect(approveRequest('x')).rejects.toBeInstanceOf(ApiError);
  });

  it('returns the address back', async () => {
    stubFetch(() => jsonResponse({ redirect: 'http://127.0.0.1:3000/cb?code=c' }));
    await expect(approveRequest('x')).resolves.toBe('http://127.0.0.1:3000/cb?code=c');
  });
});

describe('listConnections', () => {
  it('skips broken entries', async () => {
    stubFetch(() =>
      jsonResponse({
        connections: [
          { id: 'g', client_name: '', client_host: 'x.example', created_at: '2026-11-01T08:00:00Z', last_used_at: null },
          { id: 'h', client_name: 'Broken' },
        ],
      }),
    );
    const list = await listConnections();
    expect(list).toHaveLength(1);
    expect(list[0]?.clientHost).toBe('x.example');
    expect(list[0]?.lastUsedAt).toBeUndefined();
  });
});
