import { describe, expect, it, vi } from 'vitest';
import { jsonResponse } from '@/test/render';
import { ApiError } from './auth';
import {
  cancelLeave,
  changedFields,
  createMember,
  filterMembers,
  formatDate,
  getMember,
  leaveMember,
  listAllMembers,
  MAX_PAGES,
  PAGE_SIZE,
  sortMembers,
  today,
  updateMember,
  type Member,
} from './members';
import { apiProblem } from './use-api-error';

function api(id: number, family = 'Muster', given = 'Max') {
  return {
    id: `id-${id}`,
    given_name: given,
    family_name: family,
    joined_on: '2020-01-01',
    left_on: null,
    status: 'active',
  };
}

function member(family: string, given: string, id = family + given): Member {
  return { id, givenName: given, familyName: family, joinedOn: '2020-01-01', leftOn: null, status: 'active', details: {} };
}

function stubFetch(handler: (url: string, init?: RequestInit) => Response | Promise<Response>) {
  const mock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => handler(String(input), init));
  vi.stubGlobal('fetch', mock);
  return mock;
}

describe('listAllMembers', () => {
  it('reads pages until one is not full', async () => {
    const sizes = [500, 500, 12];
    const mock = stubFetch((url) => {
      const offset = Number(new URL(url, 'http://x').searchParams.get('offset'));
      const n = sizes[offset / PAGE_SIZE]!;
      return jsonResponse({ members: Array.from({ length: n }, (_, i) => api(offset + i)) });
    });
    const list = await listAllMembers();
    expect(mock.mock.calls.map(([u]) => u)).toEqual([
      '/api/v1/members?status=all&limit=500&offset=0',
      '/api/v1/members?status=all&limit=500&offset=500',
      '/api/v1/members?status=all&limit=500&offset=1000',
    ]);
    expect(list.members).toHaveLength(1012);
    expect(list.truncated).toBe(false);
    expect(mock.mock.calls[0]![1]).toMatchObject({ method: 'GET', credentials: 'same-origin' });
  });

  it('stops after 20 full pages and reports truncated', async () => {
    const mock = stubFetch(() => jsonResponse({ members: Array.from({ length: PAGE_SIZE }, (_, i) => api(i)) }));
    const list = await listAllMembers();
    expect(mock).toHaveBeenCalledTimes(MAX_PAGES);
    expect(list).toMatchObject({ truncated: true });
    expect(list.members).toHaveLength(10_000);
  });

  it('asks for the departments of today only when wanted', async () => {
    const mock = stubFetch(() => jsonResponse({ members: [{ ...api(1), departments: ['d1', 'd2'] }, { ...api(2), departments: [] }] }));
    const list = await listAllMembers(undefined, 'active', { departments: true });
    expect(mock.mock.calls.map(([u]) => u)).toEqual(['/api/v1/members?status=active&include=departments&limit=500&offset=0']);
    expect(list.members.map((m) => m.departments)).toEqual([['d1', 'd2'], []]);
  });

  it('needs one request for an empty register', async () => {
    const mock = stubFetch(() => jsonResponse({ members: [], limit: 500, offset: 0 }));
    expect(await listAllMembers()).toEqual({ members: [], truncated: false });
    expect(mock).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['no members array', { items: [] }],
    ['a member without name', { members: [{ ...api(1), family_name: undefined }] }],
    ['an unknown status', { members: [{ ...api(1), status: 'paused' }] }],
    ['a malformed date', { members: [{ ...api(1), joined_on: '1.1.2020' }] }],
    ['departments that are not strings', { members: [{ ...api(1), departments: [1] }] }],
  ])('rejects an answer with %s', async (_, body) => {
    stubFetch(() => jsonResponse(body));
    await expect(listAllMembers()).rejects.toMatchObject({ code: 'invalid_response' });
  });
});

describe('errors', () => {
  it('reports network failures, field errors and non-JSON answers as ApiError', async () => {
    stubFetch(() => Promise.reject(new TypeError('offline')));
    await expect(getMember('x')).rejects.toEqual(new ApiError(0, 'network'));

    stubFetch(() => jsonResponse({ error: 'invalid', fields: { family_name: 'invalid_chars' } }, 400));
    const err = await createMember({ givenName: 'A', familyName: '​', joinedOn: '2020-01-01' }).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 400, code: 'invalid', fields: { family_name: 'invalid_chars' } });

    stubFetch(() => new Response('<html>', { status: 502 }));
    await expect(getMember('x')).rejects.toMatchObject({ status: 502, code: 'http' });
  });

  it('says "aborted" when the caller cancels', async () => {
    const controller = new AbortController();
    stubFetch((_, init) => {
      controller.abort();
      return Promise.reject(init?.signal?.reason ?? new DOMException('aborted', 'AbortError'));
    });
    await expect(listAllMembers(controller.signal)).rejects.toMatchObject({ code: 'aborted' });
  });
});

describe('already aborted', () => {
  it('sends no request when the signal was aborted before the call', async () => {
    const controller = new AbortController();
    controller.abort();
    const mock = stubFetch(() => jsonResponse({ members: [] }));
    await expect(listAllMembers(controller.signal)).rejects.toMatchObject({ code: 'aborted' });
    expect(mock).not.toHaveBeenCalled();
  });

  it('stops between two pages when the caller cancels', async () => {
    const controller = new AbortController();
    const mock = stubFetch(() => {
      // The first, full page arrives; then the page unmounts before the next request.
      queueMicrotask(() => controller.abort());
      return jsonResponse({ members: Array.from({ length: PAGE_SIZE }, (_, i) => api(i)) });
    });
    await expect(listAllMembers(controller.signal)).rejects.toMatchObject({ code: 'aborted' });
    expect(mock).toHaveBeenCalledTimes(1);
  });
});

describe('writes', () => {
  it('creates, patches only the given fields and records leaving', async () => {
    const mock = stubFetch(() => jsonResponse({ ...api(1), left_on: '2026-12-31', erase_after: '2036-12-31' }));
    await createMember({ givenName: 'Ada', familyName: 'Lovelace', joinedOn: '2020-01-01' });
    await updateMember('id-1', { familyName: 'Byron' });
    const left = await leaveMember('id-1', '2026-12-31');

    const sent = mock.mock.calls.map(([url, init]) => [init?.method, url, JSON.parse(String(init?.body))]);
    expect(sent).toEqual([
      ['POST', '/api/v1/members', { given_name: 'Ada', family_name: 'Lovelace', joined_on: '2020-01-01' }],
      ['PATCH', '/api/v1/members/id-1', { family_name: 'Byron' }],
      ['POST', '/api/v1/members/id-1/leave', { left_on: '2026-12-31' }],
    ]);
    expect(new Headers(mock.mock.calls[1]![1]?.headers).get('Content-Type')).toBe('application/json');
    expect(left).toMatchObject({ leftOn: '2026-12-31', eraseAfter: '2036-12-31' });
  });

  it('cancels a leaving with DELETE and reads the member without date', async () => {
    const mock = stubFetch(() => jsonResponse(api(1)));
    const m = await cancelLeave('id 1/x');
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/members/id%201%2Fx/leave');
    expect(mock.mock.calls[0]![1]?.method).toBe('DELETE');
    expect(mock.mock.calls[0]![1]?.body).toBeUndefined();
    expect(m).toMatchObject({ leftOn: null, status: 'active' });
  });

  it('passes on member_left when the leaving has taken effect', async () => {
    stubFetch(() => jsonResponse({ error: 'member_left' }, 409));
    await expect(cancelLeave('id-1')).rejects.toMatchObject({ status: 409, code: 'member_left' });
  });

  it('changedFields keeps only what differs', () => {
    const m = member('Muster', 'Max');
    expect(changedFields(m, { givenName: 'Max', familyName: 'Muster', joinedOn: '2020-01-01' })).toEqual({});
    expect(changedFields(m, { givenName: 'Moritz', familyName: 'Muster', joinedOn: '2021-02-03' })).toEqual({
      givenName: 'Moritz',
      joinedOn: '2021-02-03',
    });
  });
});

describe('sortMembers', () => {
  const names = (ms: Member[]) => ms.map((m) => `${m.familyName}, ${m.givenName}`);

  it('sorts umlauts with their base letter, then by given name and id', () => {
    const list = [
      member('Zander', 'Zoe'),
      member('Özdemir', 'Aylin'),
      member('Pohl', 'Paul'),
      member('Oberhuber', 'Otto'),
      member('ärztin', 'Anna'),
      member('Becker', 'Bea', 'b'),
      member('Becker', 'Bea', 'a'),
      member('Becker', 'Anton'),
    ];
    for (const language of ['de', 'en']) {
      const sorted = sortMembers(list, language);
      expect(names(sorted)).toEqual([
        'ärztin, Anna',
        'Becker, Anton',
        'Becker, Bea',
        'Becker, Bea',
        'Oberhuber, Otto',
        'Özdemir, Aylin',
        'Pohl, Paul',
        'Zander, Zoe',
      ]);
      expect(sorted.filter((m) => m.familyName === 'Becker' && m.givenName === 'Bea').map((m) => m.id)).toEqual([
        'a',
        'b',
      ]);
    }
  });

  it('sorts numbers by value and does not change its input', () => {
    const list = [member('Team 10', 'A'), member('Team 9', 'A')];
    expect(names(sortMembers(list, 'de'))).toEqual(['Team 9, A', 'Team 10, A']);
    expect(names(list)).toEqual(['Team 10, A', 'Team 9, A']);
  });

  it('filters by status', () => {
    const left = { ...member('A', 'B'), status: 'left' as const, leftOn: '2025-01-01' };
    const list = [member('C', 'D'), left];
    expect(filterMembers(list, 'left')).toEqual([left]);
    expect(filterMembers(list, 'active')).toHaveLength(1);
    expect(filterMembers(list, 'all')).toHaveLength(2);
  });
});

describe('dates', () => {
  it('formats the calendar day without shifting it', () => {
    expect(formatDate('2026-01-01', 'de')).toBe('01.01.2026');
    expect(formatDate('2025-12-31', 'en')).toBe('Dec 31, 2025');
  });

  it('today is the local calendar day', () => {
    expect(today(new Date(2026, 0, 5, 23, 59))).toBe('2026-01-05');
  });
});

describe('apiProblem', () => {
  it.each([
    [new ApiError(401, 'unauthenticated'), 'unauthenticated'],
    [new ApiError(403, 'forbidden'), 'forbidden'],
    [new ApiError(404, 'not_found'), 'notFound'],
    [new ApiError(400, 'invalid', { family_name: 'required' }), 'invalid'],
    [new ApiError(400, 'invalid_body'), 'error'],
    [new ApiError(413, 'too_large'), 'error'],
    [new ApiError(415, 'unsupported_media_type'), 'error'],
    [new ApiError(500, 'internal'), 'error'],
    [new ApiError(0, 'network'), 'error'],
    [new ApiError(200, 'invalid_response'), 'error'],
    [new TypeError('x'), 'error'],
  ])('%o → %s', (err, want) => {
    expect(apiProblem(err)).toBe(want);
  });
});
