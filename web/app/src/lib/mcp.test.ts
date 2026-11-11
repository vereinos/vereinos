import { afterEach, describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { ApiError } from './auth';
import { approveRequest, getRequest, listConnections, localText } from './mcp';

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
    expect(r).toEqual({
      client: REQUEST.client,
      redirectUri: 'https://claude.ai/cb',
      tools: ['club_info', 'whoami'],
      personalTools: [],
      moduleTools: [],
      allowed: true,
    });
    expect(mock.mock.calls[0]?.[0]).toBe('/api/v1/mcp/requests/a%2Fb');
  });

  it('groups the tools of modules and skips broken ones', async () => {
    const tool = (name: string, module: string, personal = false) => ({
      name: `${module}__${name}`,
      module,
      module_name: { de: module.toUpperCase(), en: module },
      title: { de: `${name} de`, en: `${name} en` },
      personal,
    });
    stubFetch(() =>
      jsonResponse({
        ...REQUEST,
        module_tools: [
          tool('a', 'imkerei'),
          tool('b', 'chat', true),
          tool('c', 'imkerei', true),
          { name: 'x__y', module: 'x', title: {}, personal: false },
          { name: 'x__z', module: 'x', title: { en: 'Z' }, personal: 'no' },
          'broken',
        ],
      }),
    );
    const r = await getRequest('a');
    expect(r.moduleTools.map((g) => [g.module, g.moduleName, g.tools.map((t) => [t.name, t.title.en, t.personal])])).toEqual([
      ['imkerei', { de: 'IMKEREI', en: 'imkerei' }, [['imkerei__a', 'a en', false], ['imkerei__c', 'c en', true]]],
      ['chat', { de: 'CHAT', en: 'chat' }, [['chat__b', 'b en', true]]],
    ]);
  });

  it('reads which tools of the core give personal data', async () => {
    stubFetch(() =>
      jsonResponse({
        ...REQUEST,
        tools: ['my_unread', 'my_events', 'club_info'],
        personal_tools: ['my_events', 'whoami', 'unknown_tool', 3],
      }),
    );
    const r = await getRequest('a');
    expect(r.tools).toEqual(['club_info', 'my_events', 'my_unread']);
    expect(r.personalTools).toEqual(['my_events']);
  });

  it.each([undefined, null, 'my_events'])('takes personal_tools %j as none', async (personal) => {
    stubFetch(() => jsonResponse({ ...REQUEST, tools: ['my_events'], personal_tools: personal }));
    expect((await getRequest('a')).personalTools).toEqual([]);
  });

  it('takes no module tools from a core that sends none', async () => {
    stubFetch(() => jsonResponse(REQUEST));
    expect((await getRequest('a')).moduleTools).toEqual([]);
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

describe('localText', () => {
  it.each([
    [{ de: 'Völker', en: 'Hives' }, 'de', 'Völker'],
    [{ de: 'Völker', en: 'Hives' }, 'de-AT', 'Völker'],
    [{ de: 'Völker', en: 'Hives' }, 'en', 'Hives'],
    [{ de: 'Völker', en: 'Hives' }, 'fr', 'Hives'],
    [{ de: 'Völker' }, 'en', 'Völker'],
    [{ en: 'Hives' }, 'de', 'Hives'],
    [{}, 'de', 'fallback'],
  ])('%j in %s is %s', (texts, language, want) => {
    expect(localText(texts, language, 'fallback')).toBe(want);
  });
});
